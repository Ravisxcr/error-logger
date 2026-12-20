package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/ravisxcr/error-logger/internal/sentry"
)

// How long release-health sessions and outcomes are kept (Sentry's default
// retention is 90 days).
const statsRetention = 90 * 24 * time.Hour

// Batch carries an envelope's items that are not events: they never become
// issues. Sentry routes each to its own feature: attachments and user reports
// are linked to their event, sessions feed Release Health and outcomes feed
// the Stats page.
type Batch struct {
	ProjectID         string // the DSN project ID (Project.Slug)
	ReceivedAt        time.Time
	Attachments       []Attachment
	UserReports       []sentry.UserReport
	Sessions          []sentry.SessionUpdate
	SessionAggregates []sentry.SessionAggregates
	Outcomes          []Outcome
}

// Attachment is one "attachment" item.
type Attachment struct {
	EventID     string
	Type        string
	Name        string
	ContentType string
	Data        []byte
}

// Outcome records what happened to some quantity of one data category.
type Outcome struct {
	Outcome   int
	Category  string // error, transaction, attachment (bytes), session, ...
	Reason    string
	Quantity  int64
	Timestamp time.Time // zero means ReceivedAt
}

// Empty reports whether the batch has nothing to store.
func (b *Batch) Empty() bool {
	return len(b.Attachments) == 0 && len(b.UserReports) == 0 && len(b.Sessions) == 0 &&
		len(b.SessionAggregates) == 0 && len(b.Outcomes) == 0
}

// RecordBatch stores a Batch in one transaction.
func (s *Store) RecordBatch(ctx context.Context, b Batch) error {
	if b.Empty() {
		return nil
	}
	if b.ReceivedAt.IsZero() {
		b.ReceivedAt = time.Now()
	}
	now := b.ReceivedAt.UTC()
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		project, err := s.project(tx, b.ProjectID, "", now)
		if err != nil {
			return err
		}
		for _, a := range b.Attachments {
			if err := recordAttachment(tx, project.ID, a, now); err != nil {
				return err
			}
		}
		for _, r := range b.UserReports {
			if err := recordUserReport(tx, project.ID, r, now); err != nil {
				return err
			}
		}
		for _, u := range b.Sessions {
			if err := s.recordSession(tx, project.ID, u, now); err != nil {
				return err
			}
		}
		for _, agg := range b.SessionAggregates {
			if err := s.recordSessionAggregates(tx, project.ID, agg, now); err != nil {
				return err
			}
		}
		for _, o := range b.Outcomes {
			if err := recordOutcome(tx, project.ID, o, now); err != nil {
				return err
			}
		}
		if err := prune(tx, project.ID, now); err != nil {
			return err
		}
		return bumpRevision(tx)
	})
}

func recordAttachment(tx *gorm.DB, projectID int64, a Attachment, now time.Time) error {
	row := EventAttachment{
		ProjectID: projectID, EventID: a.EventID, Type: a.Type, Name: a.Name, ContentType: a.ContentType,
		Size: int64(len(a.Data)), Data: a.Data, DateAdded: now,
	}
	if row.Type == "" {
		row.Type = "event.attachment"
	}
	if row.Name == "" {
		row.Name = "attachment"
	}
	row.GroupID = groupOf(tx, projectID, a.EventID)
	return tx.Create(&row).Error
}

func recordUserReport(tx *gorm.DB, projectID int64, r sentry.UserReport, now time.Time) error {
	row := UserReport{
		ProjectID: projectID, EventID: r.EventID, Name: truncate(r.Name, 128), Email: truncate(r.Email, 75),
		Comments: r.Comments, DateAdded: now,
	}
	if r.EventID != "" {
		row.GroupID = groupOf(tx, projectID, r.EventID)
	}
	return tx.Create(&row).Error
}

// groupOf finds the issue a stored event belongs to.
func groupOf(tx *gorm.DB, projectID int64, eventID string) *int64 {
	if eventID == "" {
		return nil
	}
	var ev Event
	if err := tx.Select("group_id").Where("project_id = ? AND event_id = ?", projectID, eventID).Take(&ev).Error; err != nil {
		return nil
	}
	return &ev.GroupID
}

// linkToGroup attaches attachments and user reports that arrived before
// their event to the event's issue.
func linkToGroup(tx *gorm.DB, projectID int64, eventID string, groupID int64) error {
	for _, m := range []any{&EventAttachment{}, &UserReport{}} {
		if err := tx.Model(m).Where("project_id = ? AND event_id = ? AND group_id IS NULL", projectID, eventID).
			Update("group_id", groupID).Error; err != nil {
			return err
		}
	}
	return nil
}

// Session statuses (https://develop.sentry.dev/sdk/sessions/).
var sessionStatuses = map[string]bool{"ok": true, "exited": true, "crashed": true, "abnormal": true, "errored": true}

// terminal statuses end a session; later updates can't change them.
func terminal(status string) bool {
	return status == "exited" || status == "crashed" || status == "abnormal"
}

// ErrInvalidSession is returned for session updates Sentry would reject.
var ErrInvalidSession = errors.New("invalid session")

// ValidateSession reports why Sentry would reject a session update, if it would.
func ValidateSession(u sentry.SessionUpdate) error {
	switch {
	case u.SID == "":
		return fmt.Errorf("%w: missing sid", ErrInvalidSession)
	case strings.TrimSpace(u.Attrs.Release) == "":
		return fmt.Errorf("%w: missing release", ErrInvalidSession)
	case u.Status != "" && !sessionStatuses[u.Status]:
		return fmt.Errorf("%w: unknown status %q", ErrInvalidSession, u.Status)
	}
	return nil
}

func (s *Store) recordSession(tx *gorm.DB, projectID int64, u sentry.SessionUpdate, now time.Time) error {
	if ValidateSession(u) != nil {
		return nil
	}
	status := u.Status
	if status == "" {
		status = "ok"
	}
	started, updated := u.StartedAt(), u.UpdatedAt()
	if started.IsZero() {
		started = now
	}
	if updated.IsZero() {
		updated = now
	}
	if _, err := s.release(tx, projectID, u.Attrs.Release); err != nil {
		return err
	}

	var cur SessionState
	err := tx.Where("project_id = ? AND sid = ?", projectID, u.SID).Take(&cur).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return tx.Create(&SessionState{
			ProjectID: projectID, SID: truncate(u.SID, 64), DistinctID: truncate(u.DID, 128),
			Release: truncate(u.Attrs.Release, 250), Environment: truncate(u.Attrs.Environment, 64),
			Status: status, Errors: u.Errors, Started: started.UTC(), Updated: updated.UTC(),
		}).Error
	case err != nil:
		return err
	}
	// Ignore stale or out-of-order updates and anything after the session ended.
	if terminal(cur.Status) || updated.Before(cur.Updated) {
		return nil
	}
	updates := map[string]any{"status": status, "updated": updated.UTC()}
	if u.Errors > cur.Errors {
		updates["errors"] = u.Errors
	}
	if u.DID != "" && cur.DistinctID == "" {
		updates["distinct_id"] = truncate(u.DID, 128)
	}
	return tx.Model(&cur).Updates(updates).Error
}

func (s *Store) recordSessionAggregates(tx *gorm.DB, projectID int64, agg sentry.SessionAggregates, now time.Time) error {
	release := strings.TrimSpace(agg.Attrs.Release)
	if release == "" {
		return nil
	}
	if _, err := s.release(tx, projectID, release); err != nil {
		return err
	}
	for _, a := range agg.Aggregates {
		started := sentry.ParseTime(a.Started)
		if started.IsZero() {
			started = now
		}
		row := SessionBucket{
			ProjectID: projectID, Release: truncate(release, 250), Environment: truncate(agg.Attrs.Environment, 64),
			Bucket: started.UTC().Truncate(time.Hour), Exited: a.Exited, Errored: a.Errored, Abnormal: a.Abnormal, Crashed: a.Crashed,
		}
		if err := tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "project_id"}, {Name: "release"}, {Name: "environment"}, {Name: "bucket"}},
			DoUpdates: clause.Assignments(map[string]any{
				"exited":   gorm.Expr("exited + ?", a.Exited),
				"errored":  gorm.Expr("errored + ?", a.Errored),
				"abnormal": gorm.Expr("abnormal + ?", a.Abnormal),
				"crashed":  gorm.Expr("crashed + ?", a.Crashed),
			}),
		}).Create(&row).Error; err != nil {
			return err
		}
	}
	return nil
}

func recordOutcome(tx *gorm.DB, projectID int64, o Outcome, now time.Time) error {
	if o.Quantity <= 0 {
		return nil
	}
	// Client reports carry their own timestamp; one that is missing, in the
	// future or past retention (a skewed device clock) counts as now.
	ts := o.Timestamp
	if ts.IsZero() || ts.After(now.Add(time.Hour)) || ts.Before(now.Add(-statsRetention)) {
		ts = now
	}
	row := OutcomeBucket{
		ProjectID: projectID, Bucket: ts.UTC().Truncate(time.Hour), Outcome: o.Outcome,
		Category: truncate(o.Category, 32), Reason: truncate(o.Reason, 64), Quantity: o.Quantity, TimesSeen: 1,
	}
	return tx.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "project_id"}, {Name: "bucket"}, {Name: "outcome"}, {Name: "category"}, {Name: "reason"}},
		DoUpdates: clause.Assignments(map[string]any{
			"quantity":   gorm.Expr("quantity + ?", o.Quantity),
			"times_seen": gorm.Expr("times_seen + 1"),
		}),
	}).Create(&row).Error
}

// prune drops session and outcome data past the retention window.
func prune(tx *gorm.DB, projectID int64, now time.Time) error {
	cutoff := now.Add(-statsRetention)
	if err := tx.Where("project_id = ? AND updated < ?", projectID, cutoff).Delete(&SessionState{}).Error; err != nil {
		return err
	}
	if err := tx.Where("project_id = ? AND bucket < ?", projectID, cutoff).Delete(&SessionBucket{}).Error; err != nil {
		return err
	}
	return tx.Where("project_id = ? AND bucket < ?", projectID, cutoff).Delete(&OutcomeBucket{}).Error
}

// DataCategory maps an envelope item type to the data category its outcomes
// are counted in (relay-base-schema DataCategory names).
func DataCategory(itemType string) string {
	switch itemType {
	case "event", "":
		return "error"
	case "transaction":
		return "transaction"
	case "security":
		return "security"
	case "attachment":
		return "attachment"
	case "session", "sessions":
		return "session"
	case "user_report", "feedback":
		return "user_report_v2"
	case "profile":
		return "profile"
	case "profile_chunk":
		return "profile_chunk"
	case "replay_event", "replay_recording", "replay_video":
		return "replay"
	case "check_in":
		return "monitor"
	case "span", "otel_span":
		return "span"
	case "log", "otel_log":
		return "log_item"
	case "statsd", "metric_buckets", "metric_meta":
		return "metric_bucket"
	default:
		return itemType
	}
}
