package store

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
)

// ReleaseHealth is one release's session health, as on Sentry's Releases page.
type ReleaseHealth struct {
	Version           string     `json:"version"`
	DateCreated       time.Time  `json:"dateCreated"`
	NewIssues         int        `json:"newIssues"`
	Sessions          int64      `json:"sessions"`
	Healthy           int64      `json:"healthy"`
	Errored           int64      `json:"errored"` // errored but not crashed or abnormal
	Abnormal          int64      `json:"abnormal"`
	Crashed           int64      `json:"crashed"`
	Users             int64      `json:"users"`
	CrashedUsers      int64      `json:"crashedUsers"`
	CrashFreeSessions *float64   `json:"crashFreeSessions,omitempty"` // percent; nil without sessions
	CrashFreeUsers    *float64   `json:"crashFreeUsers,omitempty"`
	LastSessionAt     *time.Time `json:"lastSessionAt,omitempty"`
}

// Releases lists a project's releases with their session health, optionally
// for one environment, most recently active first.
func (s *Store) Releases(ctx context.Context, projectSlug, environment string) ([]ReleaseHealth, error) {
	db := s.db.WithContext(ctx)
	project, err := s.projectBySlug(db, projectSlug)
	if err != nil || project == nil {
		return []ReleaseHealth{}, err
	}

	var rels []struct {
		Version   string
		DateAdded time.Time
		NewGroups int
	}
	if err := db.Model(&ReleaseProject{}).
		Select("sentry_release.version, sentry_release.date_added, sentry_release_project.new_groups").
		Joins("JOIN sentry_release ON sentry_release.id = sentry_release_project.release_id").
		Where("sentry_release_project.project_id = ?", project.ID).Scan(&rels).Error; err != nil {
		return nil, err
	}
	byVersion := map[string]*ReleaseHealth{}
	out := make([]*ReleaseHealth, 0, len(rels))
	for _, r := range rels {
		h := &ReleaseHealth{Version: r.Version, DateCreated: r.DateAdded, NewIssues: r.NewGroups}
		byVersion[r.Version] = h
		out = append(out, h)
	}
	get := func(v string) *ReleaseHealth {
		if h := byVersion[v]; h != nil {
			return h
		}
		h := &ReleaseHealth{Version: v}
		byVersion[v] = h
		out = append(out, h)
		return h
	}
	seen := func(h *ReleaseHealth, raw any) {
		if t := dbTime(raw); !t.IsZero() && (h.LastSessionAt == nil || t.After(*h.LastSessionAt)) {
			h.LastSessionAt = &t
		}
	}

	raw := db.Model(&SessionState{}).Select(`release,
		COUNT(*) AS total,
		SUM(CASE WHEN status = 'crashed' THEN 1 ELSE 0 END) AS crashed,
		SUM(CASE WHEN status = 'abnormal' THEN 1 ELSE 0 END) AS abnormal,
		SUM(CASE WHEN status NOT IN ('crashed', 'abnormal') AND (status = 'errored' OR errors > 0) THEN 1 ELSE 0 END) AS errored,
		COUNT(DISTINCT NULLIF(distinct_id, '')) AS users,
		COUNT(DISTINCT CASE WHEN status = 'crashed' AND distinct_id <> '' THEN distinct_id END) AS crashed_users,
		MAX(updated) AS last`).Where("project_id = ?", project.ID)
	if environment != "" {
		raw = raw.Where("environment = ?", environment)
	}
	var single []struct {
		Release                                  string
		Total, Crashed, Abnormal, Errored, Users int64
		CrashedUsers                             int64
		Last                                     string
	}
	if err := raw.Group("release").Scan(&single).Error; err != nil {
		return nil, err
	}
	for _, r := range single {
		h := get(r.Release)
		h.Sessions += r.Total
		h.Crashed += r.Crashed
		h.Abnormal += r.Abnormal
		h.Errored += r.Errored
		h.Users += r.Users
		h.CrashedUsers += r.CrashedUsers
		seen(h, r.Last)
	}

	agg := db.Model(&SessionBucket{}).Select(`release,
		SUM(exited) AS exited, SUM(errored) AS errored, SUM(abnormal) AS abnormal, SUM(crashed) AS crashed,
		MAX(bucket) AS last`).Where("project_id = ?", project.ID)
	if environment != "" {
		agg = agg.Where("environment = ?", environment)
	}
	var buckets []struct {
		Release                            string
		Exited, Errored, Abnormal, Crashed int64
		Last                               string
	}
	if err := agg.Group("release").Scan(&buckets).Error; err != nil {
		return nil, err
	}
	for _, b := range buckets {
		h := get(b.Release)
		h.Sessions += b.Exited + b.Errored + b.Abnormal + b.Crashed
		h.Crashed += b.Crashed
		h.Abnormal += b.Abnormal
		h.Errored += b.Errored
		seen(h, b.Last)
	}

	result := make([]ReleaseHealth, 0, len(out))
	for _, h := range out {
		h.Healthy = h.Sessions - h.Errored - h.Abnormal - h.Crashed
		if h.Sessions > 0 {
			h.CrashFreeSessions = percent(h.Sessions-h.Crashed, h.Sessions)
		}
		if h.Users > 0 {
			h.CrashFreeUsers = percent(h.Users-h.CrashedUsers, h.Users)
		}
		result = append(result, *h)
	}
	sort.SliceStable(result, func(i, j int) bool {
		a, b := result[i], result[j]
		if (a.LastSessionAt == nil) != (b.LastSessionAt == nil) {
			return a.LastSessionAt != nil
		}
		if a.LastSessionAt != nil && !a.LastSessionAt.Equal(*b.LastSessionAt) {
			return a.LastSessionAt.After(*b.LastSessionAt)
		}
		return a.DateCreated.After(b.DateCreated)
	})
	return result, nil
}

func percent(n, total int64) *float64 {
	p := float64(n) / float64(total) * 100
	return &p
}

// OutcomeStats summarises a project's outcomes, as on Sentry's Stats page.
type OutcomeStats struct {
	Since      time.Time               `json:"since"`
	Categories []CategoryOutcomes      `json:"categories"`
	Reasons    []OutcomeReason         `json:"reasons"`
	Series     map[string][]OutcomeDay `json:"series"` // per category, one point per day, oldest first
}

type CategoryOutcomes struct {
	Category      string `json:"category"`
	Total         int64  `json:"total"`
	Accepted      int64  `json:"accepted"`
	Filtered      int64  `json:"filtered"`
	RateLimited   int64  `json:"rateLimited"`
	Invalid       int64  `json:"invalid"`
	ClientDiscard int64  `json:"clientDiscard"`
}

type OutcomeReason struct {
	Outcome  string    `json:"outcome"`
	Category string    `json:"category"`
	Reason   string    `json:"reason"`
	Quantity int64     `json:"quantity"`
	LastSeen time.Time `json:"lastSeen"`
}

type OutcomeDay struct {
	Date     time.Time `json:"date"`
	Accepted int64     `json:"accepted"`
	Dropped  int64     `json:"dropped"`
}

// Stats returns a project's outcomes over the last days days (1-90).
func (s *Store) Stats(ctx context.Context, projectSlug string, days int) (OutcomeStats, error) {
	if days <= 0 || days > 90 {
		days = 30
	}
	now := time.Now().UTC()
	since := now.Truncate(24*time.Hour).AddDate(0, 0, -(days - 1))
	st := OutcomeStats{Since: since, Categories: []CategoryOutcomes{}, Reasons: []OutcomeReason{}, Series: map[string][]OutcomeDay{}}
	db := s.db.WithContext(ctx)
	project, err := s.projectBySlug(db, projectSlug)
	if err != nil || project == nil {
		return st, err
	}
	var rows []OutcomeBucket
	if err := db.Where("project_id = ? AND bucket >= ?", project.ID, since).Order("bucket").Find(&rows).Error; err != nil {
		return st, err
	}

	cats := map[string]*CategoryOutcomes{}
	reasons := map[[3]string]*OutcomeReason{}
	for _, r := range rows {
		c := cats[r.Category]
		if c == nil {
			c = &CategoryOutcomes{Category: r.Category}
			cats[r.Category] = c
			series := make([]OutcomeDay, days)
			for i := range series {
				series[i].Date = since.AddDate(0, 0, i)
			}
			st.Series[r.Category] = series
		}
		c.Total += r.Quantity
		switch r.Outcome {
		case OutcomeAccepted:
			c.Accepted += r.Quantity
		case OutcomeFiltered:
			c.Filtered += r.Quantity
		case OutcomeRateLimited:
			c.RateLimited += r.Quantity
		case OutcomeInvalid, OutcomeAbuse:
			c.Invalid += r.Quantity
		case OutcomeClientDiscard:
			c.ClientDiscard += r.Quantity
		}
		if day := int(r.Bucket.Sub(since) / (24 * time.Hour)); day >= 0 && day < days {
			if r.Outcome == OutcomeAccepted {
				st.Series[r.Category][day].Accepted += r.Quantity
			} else {
				st.Series[r.Category][day].Dropped += r.Quantity
			}
		}
		if r.Outcome != OutcomeAccepted {
			key := [3]string{outcomeName(r.Outcome), r.Category, r.Reason}
			o := reasons[key]
			if o == nil {
				o = &OutcomeReason{Outcome: key[0], Category: r.Category, Reason: r.Reason}
				reasons[key] = o
			}
			o.Quantity += r.Quantity
			if r.Bucket.After(o.LastSeen) {
				o.LastSeen = r.Bucket
			}
		}
	}
	for _, c := range cats {
		st.Categories = append(st.Categories, *c)
	}
	sort.Slice(st.Categories, func(i, j int) bool {
		return categoryRank(st.Categories[i].Category) < categoryRank(st.Categories[j].Category) ||
			categoryRank(st.Categories[i].Category) == categoryRank(st.Categories[j].Category) &&
				st.Categories[i].Category < st.Categories[j].Category
	})
	for _, o := range reasons {
		st.Reasons = append(st.Reasons, *o)
	}
	sort.Slice(st.Reasons, func(i, j int) bool { return st.Reasons[i].Quantity > st.Reasons[j].Quantity })
	return st, nil
}

// categoryRank orders categories like Sentry's Stats page.
func categoryRank(c string) int {
	for i, name := range []string{"error", "transaction", "attachment", "session", "user_report_v2", "profile", "replay", "span", "monitor", "log_item"} {
		if c == name {
			return i
		}
	}
	return 99
}

func outcomeName(o int) string {
	switch o {
	case OutcomeAccepted:
		return "accepted"
	case OutcomeFiltered:
		return "filtered"
	case OutcomeRateLimited:
		return "rate_limited"
	case OutcomeInvalid:
		return "invalid"
	case OutcomeAbuse:
		return "abuse"
	case OutcomeClientDiscard:
		return "client_discard"
	default:
		return strconv.Itoa(o)
	}
}

// Feedback is the API view of a UserReport.
type Feedback struct {
	ID        string         `json:"id"`
	EventID   string         `json:"eventId,omitempty"`
	Name      string         `json:"name,omitempty"`
	Email     string         `json:"email,omitempty"`
	Comments  string         `json:"comments"`
	DateAdded time.Time      `json:"dateAdded"`
	Issue     *FeedbackIssue `json:"issue,omitempty"`
}

type FeedbackIssue struct {
	ID      string `json:"id"`
	ShortID string `json:"shortId"`
	Title   string `json:"title"`
}

// FeedbackList lists a project's user feedback, newest first.
func (s *Store) FeedbackList(ctx context.Context, projectSlug string) ([]Feedback, error) {
	db := s.db.WithContext(ctx)
	project, err := s.projectBySlug(db, projectSlug)
	if err != nil || project == nil {
		return []Feedback{}, err
	}
	return s.feedback(db.Where("project_id = ?", project.ID), project)
}

func (s *Store) feedback(q *gorm.DB, project *Project) ([]Feedback, error) {
	var rows []UserReport
	if err := q.Preload("Group").Order("date_added DESC, id DESC").Limit(500).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]Feedback, 0, len(rows))
	for _, r := range rows {
		f := Feedback{ID: strconv.FormatInt(r.ID, 10), EventID: r.EventID, Name: r.Name, Email: r.Email,
			Comments: r.Comments, DateAdded: r.DateAdded}
		if r.Group != nil {
			r.Group.Project = project
			i := toIssue(*r.Group)
			f.Issue = &FeedbackIssue{ID: i.ID, ShortID: i.ShortID, Title: i.Title}
		}
		out = append(out, f)
	}
	return out, nil
}

// AttachmentRef describes a stored attachment without its bytes.
type AttachmentRef struct {
	ID          string    `json:"id"`
	EventID     string    `json:"eventId"`
	Type        string    `json:"type"`
	Name        string    `json:"name"`
	ContentType string    `json:"contentType,omitempty"`
	Size        int64     `json:"size"`
	DateAdded   time.Time `json:"dateAdded"`
}

func (s *Store) attachments(db *gorm.DB, projectID int64, eventID string) ([]AttachmentRef, error) {
	var rows []EventAttachment
	if err := db.Omit("data").Where("project_id = ? AND event_id = ?", projectID, eventID).Order("id").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]AttachmentRef, 0, len(rows))
	for _, r := range rows {
		out = append(out, AttachmentRef{ID: strconv.FormatInt(r.ID, 10), EventID: r.EventID, Type: r.Type, Name: r.Name,
			ContentType: r.ContentType, Size: r.Size, DateAdded: r.DateAdded})
	}
	return out, nil
}

// Attachment loads one attachment, bytes included.
func (s *Store) Attachment(ctx context.Context, id string) (EventAttachment, error) {
	var a EventAttachment
	err := s.db.WithContext(ctx).Take(&a, parseID(id)).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return a, ErrNotFound
	}
	return a, err
}

func (s *Store) projectBySlug(db *gorm.DB, slug string) (*Project, error) {
	var p Project
	if err := db.Where("slug = ?", slug).Take(&p).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &p, nil
}

// dbTime reads a timestamp from an aggregate column, which SQLite returns
// as text rather than a typed time.
func dbTime(v any) time.Time {
	switch t := v.(type) {
	case time.Time:
		return t
	case []byte:
		return dbTime(string(t))
	case string:
		for _, layout := range []string{"2006-01-02 15:04:05.999999999-07:00", time.RFC3339Nano, "2006-01-02 15:04:05.999999999", "2006-01-02 15:04:05"} {
			if parsed, err := time.Parse(layout, strings.TrimSpace(t)); err == nil {
				return parsed
			}
		}
	}
	return time.Time{}
}
