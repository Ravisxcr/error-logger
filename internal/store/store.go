// Package store persists captured Sentry events with GORM, using a schema
// modelled on Sentry's own (see models.go): issues are sentry_groupedmessage
// rows found through sentry_grouphash, occurrences are sentry_message rows,
// and users, tags, releases, environments and activity have Sentry's tables.
//
// SQLite (pure Go, no CGO) is used because Next.js runs each Go route as its
// own process in development, so state must live where every process can see
// it. A revision counter in sentry_option lets the live-update stream notice
// writes made by any process.
package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"

	"github.com/ravisxcr/error-logger/internal/sentry"
)

// ErrNotFound is returned when an issue or event does not exist.
var ErrNotFound = errors.New("not found")

// Options tunes retention.
type Options struct {
	// MaxIssues is how many issues are retained; the least recently seen are
	// evicted first. Zero means 1000.
	MaxIssues int
	// MaxEventsPerIssue caps the stored occurrences per issue. Zero means 100.
	MaxEventsPerIssue int
}

type Store struct {
	db   *gorm.DB
	opts Options
}

// Open opens (creating and migrating if needed) dataDir/error-logger.db.
func Open(dataDir string, opts Options) (*Store, error) {
	if opts.MaxIssues <= 0 {
		opts.MaxIssues = 1000
	}
	if opts.MaxEventsPerIssue <= 0 {
		opts.MaxEventsPerIssue = 100
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	dsn := filepath.ToSlash(filepath.Join(dataDir, "error-logger.db")) +
		"?_pragma=journal_mode(DELETE)&_pragma=busy_timeout(10000)&_pragma=foreign_keys(ON)&_txlock=immediate"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
		// Store UTC so text timestamps sort chronologically.
		NowFunc:                func() time.Time { return time.Now().UTC() },
		TranslateError:         true,
		SkipDefaultTransaction: true,
	})
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	s := &Store{db: db, opts: opts}
	if err := s.migrate(); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	sqlDB, err := s.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

func (s *Store) migrate() error {
	legacy := s.db.Migrator().HasTable("issues")
	if err := s.db.AutoMigrate(allModels()...); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	if err := s.db.Clauses(clause.OnConflict{DoNothing: true}).
		Create(&Option{Key: revisionKey, LastUpdated: time.Now().UTC()}).Error; err != nil {
		return fmt.Errorf("seed options: %w", err)
	}
	// Older versions turned every envelope item type into an issue; Sentry
	// doesn't, and those rows carried no payload, so they're dropped.
	if err := s.db.Where("type = ?", groupTypeLegacyOther).Delete(&Group{}).Error; err != nil {
		return fmt.Errorf("remove non-event issues: %w", err)
	}
	if legacy {
		return s.importLegacy()
	}
	return nil
}

// Occurrence is one incoming item to record.
type Occurrence struct {
	ProjectID  string // the DSN project ID (Project.Slug)
	PublicKey  string // the DSN public key, when known
	Kind       string // "event" or "transaction"
	EventID    string
	ReceivedAt time.Time
	Event      *sentry.Event // required
}

// ErrNoEvent is returned by Record for an occurrence without an event payload.
var ErrNoEvent = errors.New("occurrence has no event payload")

// Issue is the API view of a Group.
type Issue struct {
	ID            string    `json:"id"`
	ShortID       string    `json:"shortId"`
	ProjectID     string    `json:"projectId"`
	Kind          string    `json:"kind"`
	Level         string    `json:"level"`
	Status        string    `json:"status"`
	Substatus     string    `json:"substatus,omitempty"`
	Title         string    `json:"title"`
	Culprit       string    `json:"culprit,omitempty"`
	Platform      string    `json:"platform,omitempty"`
	Logger        string    `json:"logger,omitempty"`
	Environment   string    `json:"environment,omitempty"`
	Release       string    `json:"release,omitempty"`
	FirstRelease  string    `json:"firstRelease,omitempty"`
	Handled       *bool     `json:"handled,omitempty"`
	Count         int       `json:"count"`
	Users         int       `json:"users"`
	FirstSeen     time.Time `json:"firstSeen"`
	LastSeen      time.Time `json:"lastSeen"`
	LatestEventID string    `json:"latestEventId"`
	Trend         []int     `json:"trend"` // hourly occurrences, last 24h, oldest first
}

// Record stores an occurrence the way Sentry's ingest pipeline does: compute
// the grouping hash, find or create the issue, store the event, then update
// users, tags, releases, environments and activity. Re-sent events (same
// event ID within a project) are acknowledged without being counted twice.
func (s *Store) Record(ctx context.Context, occ Occurrence) (Issue, bool, error) {
	if occ.Event == nil {
		return Issue{}, false, ErrNoEvent
	}
	if occ.ReceivedAt.IsZero() {
		occ.ReceivedAt = time.Now()
	}
	now := occ.ReceivedAt.UTC()
	d := describe(occ)
	b, err := json.Marshal(occ.Event)
	if err != nil {
		return Issue{}, false, fmt.Errorf("marshal event: %w", err)
	}
	payload := string(b)

	var group Group
	isNew := false
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		project, err := s.project(tx, occ.ProjectID, d.platform, now)
		if err != nil {
			return err
		}
		if occ.PublicKey != "" {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&ProjectKey{
				ProjectID: project.ID, PublicKey: occ.PublicKey, Label: "Default", DateAdded: now,
			}).Error; err != nil {
				return err
			}
		}

		// Duplicate delivery (SDK retry) of an event we already have.
		var existing Event
		err = tx.Select("group_id").Where("project_id = ? AND event_id = ?", project.ID, occ.EventID).Take(&existing).Error
		if err == nil {
			return tx.Preload("Project").Preload("FirstRelease").Take(&group, existing.GroupID).Error
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		release, err := s.release(tx, project.ID, d.release)
		if err != nil {
			return err
		}
		env, err := s.environment(tx, project.ID, d.environment)
		if err != nil {
			return err
		}
		user, err := s.eventUser(tx, project.ID, occ.Event, now)
		if err != nil {
			return err
		}

		hash := groupHash(d, occ)
		var gh GroupHash
		err = tx.Where("project_id = ? AND hash = ?", project.ID, hash).Take(&gh).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			isNew = true
			if group, err = s.createGroup(tx, project, d, release, now, occ.EventID); err != nil {
				return err
			}
			if err := tx.Create(&GroupHash{ProjectID: project.ID, Hash: hash, GroupID: group.ID, DateAdded: now}).Error; err != nil {
				return err
			}
		case err != nil:
			return err
		default:
			if err := tx.Take(&group, gh.GroupID).Error; err != nil {
				return err
			}
			if err := s.updateGroup(tx, &group, d, now, occ.EventID); err != nil {
				return err
			}
		}

		ev := Event{
			GroupID: group.ID, EventID: occ.EventID, ProjectID: project.ID, Message: d.title,
			Platform: d.platform, Datetime: now, Data: &payload,
		}
		if user != nil {
			ev.EventUserID = &user.ID
		}
		if err := tx.Create(&ev).Error; err != nil {
			return fmt.Errorf("insert event: %w", err)
		}
		// Attachments and user reports may arrive before their event.
		if err := linkToGroup(tx, project.ID, occ.EventID, group.ID); err != nil {
			return err
		}

		if err := s.recordTags(tx, &group, eventTags(occ.Event, d, user), now); err != nil {
			return err
		}
		if err := s.recordReleaseEnv(tx, &group, release, env, d.environment, now); err != nil {
			return err
		}
		if err := s.retain(tx, group.ID, isNew); err != nil {
			return err
		}
		if err := bumpRevision(tx); err != nil {
			return err
		}
		return tx.Preload("Project").Preload("FirstRelease").Take(&group, group.ID).Error
	})
	if err != nil {
		return Issue{}, false, err
	}
	issue := toIssue(group)
	issues := []Issue{issue}
	if err := s.attachStats(ctx, issues, time.Now()); err != nil {
		return Issue{}, false, err
	}
	return issues[0], isNew, nil
}

func (s *Store) project(tx *gorm.DB, slug, platform string, now time.Time) (Project, error) {
	p := Project{Slug: slug, Name: "Project " + slug, Platform: platform, FirstEvent: &now, DateAdded: now}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&p).Error; err != nil {
		return p, err
	}
	if err := tx.Where("slug = ?", slug).Take(&p).Error; err != nil {
		return p, err
	}
	if p.Platform == "" && platform != "" {
		p.Platform = platform
		if err := tx.Model(&p).Update("platform", platform).Error; err != nil {
			return p, err
		}
	}
	return p, nil
}

func (s *Store) release(tx *gorm.DB, projectID int64, version string) (*Release, error) {
	if version == "" {
		return nil, nil
	}
	r := Release{Version: version, DateAdded: time.Now().UTC()}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&r).Error; err != nil {
		return nil, err
	}
	if err := tx.Where("version = ?", version).Take(&r).Error; err != nil {
		return nil, err
	}
	err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&ReleaseProject{ProjectID: projectID, ReleaseID: r.ID}).Error
	return &r, err
}

func (s *Store) environment(tx *gorm.DB, projectID int64, name string) (*Environment, error) {
	if name == "" {
		return nil, nil
	}
	e := Environment{Name: name, DateAdded: time.Now().UTC()}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&e).Error; err != nil {
		return nil, err
	}
	if err := tx.Where("name = ?", name).Take(&e).Error; err != nil {
		return nil, err
	}
	err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&EnvironmentProject{ProjectID: projectID, EnvironmentID: e.ID}).Error
	return &e, err
}

func (s *Store) eventUser(tx *gorm.DB, projectID int64, ev *sentry.Event, now time.Time) (*EventUser, error) {
	u := newEventUser(projectID, ev, now)
	if u == nil {
		return nil, nil
	}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(u).Error; err != nil {
		return nil, err
	}
	err := tx.Where("project_id = ? AND hash = ?", projectID, u.Hash).Take(u).Error
	return u, err
}

func (s *Store) createGroup(tx *gorm.DB, project Project, d description, release *Release, now time.Time, eventID string) (Group, error) {
	var counter ProjectCounter
	if err := tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "project_id"}},
		DoUpdates: clause.Assignments(map[string]any{"value": gorm.Expr("value + 1")}),
	}).Create(&ProjectCounter{ProjectID: project.ID, Value: 1}).Error; err != nil {
		return Group{}, err
	}
	if err := tx.Where("project_id = ?", project.ID).Take(&counter).Error; err != nil {
		return Group{}, err
	}
	g := Group{
		ProjectID: project.ID, Logger: d.logger, Level: d.level, Message: d.title, Culprit: truncate(d.culprit, 200),
		Platform: d.platform, Status: StatusUnresolved, Substatus: SubstatusNew, TimesSeen: 1,
		FirstSeen: now, LastSeen: now, ActiveAt: &now, ShortID: counter.Value, Type: d.groupType,
		Data: GroupData{Metadata: d.metadata(eventID)},
	}
	if release != nil {
		g.FirstReleaseID = &release.ID
		if err := tx.Model(&ReleaseProject{}).Where("project_id = ? AND release_id = ?", project.ID, release.ID).
			Update("new_groups", gorm.Expr("new_groups + 1")).Error; err != nil {
			return g, err
		}
	}
	if err := tx.Create(&g).Error; err != nil {
		return g, fmt.Errorf("create group: %w", err)
	}
	return g, tx.Create(&Activity{ProjectID: project.ID, GroupID: g.ID, Type: ActivityFirstSeen, Datetime: now}).Error
}

func (s *Store) updateGroup(tx *gorm.DB, g *Group, d description, now time.Time, eventID string) error {
	updates := map[string]any{
		"times_seen": gorm.Expr("times_seen + 1"),
		"level":      d.level,
		"message":    d.title,
		"culprit":    truncate(d.culprit, 200),
		"platform":   d.platform,
		"data":       GroupData{Metadata: d.metadata(eventID)},
	}
	if now.After(g.LastSeen) {
		updates["last_seen"] = now
	}
	switch {
	case g.Status == StatusResolved:
		// A resolved issue that happens again has regressed.
		updates["status"] = StatusUnresolved
		updates["substatus"] = SubstatusRegressed
		updates["resolved_at"] = nil
		updates["active_at"] = now
		if err := tx.Create(&Activity{ProjectID: g.ProjectID, GroupID: g.ID, Type: ActivitySetRegression, Datetime: now,
			Data: map[string]any{"event_id": eventID}}).Error; err != nil {
			return err
		}
	case g.Status == StatusUnresolved && g.Substatus == SubstatusNew && now.Sub(g.FirstSeen) > 7*24*time.Hour:
		updates["substatus"] = SubstatusOngoing
	}
	return tx.Model(g).Updates(updates).Error
}

func (s *Store) recordTags(tx *gorm.DB, g *Group, tags map[string]string, now time.Time) error {
	for k, v := range tags {
		if k == "" || v == "" {
			continue
		}
		row := GroupTagValue{ProjectID: g.ProjectID, GroupID: g.ID, Key: truncate(k, 32), Value: truncate(v, 200),
			TimesSeen: 1, FirstSeen: now, LastSeen: now}
		if err := tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "group_id"}, {Name: "key"}, {Name: "value"}},
			DoUpdates: clause.Assignments(map[string]any{
				"times_seen": gorm.Expr("times_seen + 1"),
				"last_seen":  now,
			}),
		}).Create(&row).Error; err != nil {
			return fmt.Errorf("tag %s: %w", k, err)
		}
	}
	return nil
}

func (s *Store) recordReleaseEnv(tx *gorm.DB, g *Group, release *Release, env *Environment, envName string, now time.Time) error {
	if release != nil {
		if err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "group_id"}, {Name: "release_id"}, {Name: "environment"}},
			DoUpdates: clause.Assignments(map[string]any{"last_seen": now}),
		}).Create(&GroupRelease{ProjectID: g.ProjectID, GroupID: g.ID, ReleaseID: release.ID, Environment: envName,
			FirstSeen: now, LastSeen: now}).Error; err != nil {
			return err
		}
	}
	if env != nil {
		ge := GroupEnvironment{GroupID: g.ID, EnvironmentID: env.ID}
		if release != nil {
			ge.FirstReleaseID = &release.ID
		}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&ge).Error; err != nil {
			return err
		}
	}
	return nil
}

// retain trims an issue's stored occurrences and, when an issue was created,
// evicts the least recently seen issues beyond the limit.
func (s *Store) retain(tx *gorm.DB, groupID int64, isNew bool) error {
	keep := tx.Model(&Event{}).Select("id").Where("group_id = ?", groupID).
		Order("datetime DESC, id DESC").Limit(s.opts.MaxEventsPerIssue)
	if err := tx.Where("group_id = ? AND id NOT IN (?)", groupID, keep).Delete(&Event{}).Error; err != nil {
		return fmt.Errorf("trim events: %w", err)
	}
	// Attachments go with their event; user reports are kept, as in Sentry.
	if err := tx.Where("group_id = ? AND event_id NOT IN (?)", groupID,
		tx.Model(&Event{}).Select("event_id").Where("group_id = ?", groupID)).Delete(&EventAttachment{}).Error; err != nil {
		return fmt.Errorf("trim attachments: %w", err)
	}
	if !isNew {
		return nil
	}
	stale := tx.Model(&Group{}).Select("id").Order("last_seen DESC, id DESC").Limit(-1).Offset(s.opts.MaxIssues)
	if err := tx.Where("id IN (?)", stale).Delete(&Group{}).Error; err != nil {
		return fmt.Errorf("evict issues: %w", err)
	}
	return nil
}

// Revision returns a number that increases on every write.
func (s *Store) Revision(ctx context.Context) (int64, error) {
	var o Option
	err := s.db.WithContext(ctx).Where("key = ?", revisionKey).Take(&o).Error
	return o.Value, err
}

func bumpRevision(tx *gorm.DB) error {
	return tx.Model(&Option{}).Where("key = ?", revisionKey).
		Updates(map[string]any{"value": gorm.Expr("value + 1"), "last_updated": time.Now().UTC()}).Error
}

func toIssue(g Group) Issue {
	md := g.Data.Metadata
	i := Issue{
		ID: strconv.FormatInt(g.ID, 10), Kind: md.Kind, Level: levelName(g.Level), Status: statusName(g.Status),
		Substatus: substatusName(g.Substatus), Title: md.Title, Culprit: g.Culprit, Platform: g.Platform,
		Logger: g.Logger, Environment: md.Environment, Release: md.Release, Handled: md.Handled,
		Count: g.TimesSeen, FirstSeen: g.FirstSeen, LastSeen: g.LastSeen, LatestEventID: md.LatestEventID,
	}
	if i.Title == "" {
		i.Title = g.Message
	}
	if g.Project != nil {
		i.ProjectID = g.Project.Slug
		i.ShortID = strings.ToUpper(g.Project.Slug) + "-" + base32Encode(g.ShortID)
	}
	if g.FirstRelease != nil {
		i.FirstRelease = g.FirstRelease.Version
	}
	return i
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// parseID converts an API issue ID; malformed IDs simply match nothing.
func parseID(id string) int64 {
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return -1
	}
	return n
}
