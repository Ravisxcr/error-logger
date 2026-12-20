package store

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"
)

// TrendBuckets is the number of hourly buckets in Issue.Trend.
const TrendBuckets = 24

// ProjectSummary aggregates one project's issues.
type ProjectSummary struct {
	ProjectID    string         `json:"projectId"`
	Name         string         `json:"name"`
	Platform     string         `json:"platform,omitempty"`
	Issues       int            `json:"issues"`
	Unresolved   int            `json:"unresolved"`
	Events       int            `json:"events"`
	LastSeen     time.Time      `json:"lastSeen"`
	Levels       map[string]int `json:"levels"` // unresolved issue count per level
	Trend        []int          `json:"trend"`  // hourly occurrences, last 24h
	Environments []string       `json:"environments"`
}

// Projects returns one summary per project with issues, most recently active first.
func (s *Store) Projects(ctx context.Context) ([]ProjectSummary, error) {
	db := s.db.WithContext(ctx)
	var projects []Project
	if err := db.Find(&projects).Error; err != nil {
		return nil, err
	}
	var groups []Group
	if err := db.Select("id", "project_id", "level", "status", "times_seen", "last_seen").Find(&groups).Error; err != nil {
		return nil, err
	}

	byID := map[int64]*ProjectSummary{}
	for _, p := range projects {
		byID[p.ID] = &ProjectSummary{ProjectID: p.Slug, Name: p.Name, Platform: p.Platform,
			Levels: map[string]int{}, Trend: make([]int, TrendBuckets), Environments: []string{}}
	}
	for _, g := range groups {
		p := byID[g.ProjectID]
		if p == nil {
			continue
		}
		p.Issues++
		p.Events += g.TimesSeen
		if g.Status == StatusUnresolved {
			p.Unresolved++
			p.Levels[levelName(g.Level)]++
		}
		if g.LastSeen.After(p.LastSeen) {
			p.LastSeen = g.LastSeen
		}
	}

	var envs []struct {
		ProjectID int64
		Name      string
	}
	if err := db.Model(&EnvironmentProject{}).Select("sentry_environmentproject.project_id, sentry_environment.name").
		Joins("JOIN sentry_environment ON sentry_environment.id = sentry_environmentproject.environment_id").
		Order("sentry_environment.name").Scan(&envs).Error; err != nil {
		return nil, err
	}
	for _, e := range envs {
		if p := byID[e.ProjectID]; p != nil {
			p.Environments = append(p.Environments, e.Name)
		}
	}

	start := trendStart(time.Now())
	var rows []struct {
		ProjectID int64
		Datetime  time.Time
	}
	if err := db.Model(&Event{}).Select("project_id", "datetime").Where("datetime >= ?", start).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		if p := byID[r.ProjectID]; p != nil {
			bucketInto(p.Trend, start, r.Datetime)
		}
	}

	// Every project that has sent anything is listed, including ones that so
	// far only sent sessions or client reports.
	out := make([]ProjectSummary, 0, len(byID))
	for _, p := range projects {
		sum := byID[p.ID]
		if sum.LastSeen.IsZero() && p.FirstEvent != nil {
			sum.LastSeen = *p.FirstEvent
		}
		out = append(out, *sum)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].LastSeen.After(out[j].LastSeen) })
	return out, nil
}

// Filter narrows an issue listing. Empty fields match everything.
type Filter struct {
	Query       string // case-insensitive substring of title, culprit or short ID
	Level       string
	Kind        string // "event" or "transaction"
	Status      string // "unresolved", "resolved" or "ignored"
	Environment string
}

// Issues lists a project's issues, most recently seen first.
func (s *Store) Issues(ctx context.Context, projectSlug string, f Filter) ([]Issue, error) {
	db := s.db.WithContext(ctx)
	var project Project
	if err := db.Where("slug = ?", projectSlug).Take(&project).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return []Issue{}, nil
		}
		return nil, err
	}

	q := db.Model(&Group{}).Preload("FirstRelease").Where("project_id = ?", project.ID)
	if f.Query != "" {
		like := "%" + escapeLike(f.Query) + "%"
		clause := `message LIKE ? ESCAPE '\' OR culprit LIKE ? ESCAPE '\'`
		args := []any{like, like}
		if short, ok := parseShortID(project.Slug, f.Query); ok {
			clause += " OR short_id = ?"
			args = append(args, short)
		}
		q = q.Where(clause, args...)
	}
	if f.Level != "" {
		q = q.Where("level = ?", levelValue(f.Level))
	}
	switch f.Kind {
	case "event":
		q = q.Where("type = ?", GroupTypeError)
	case "transaction":
		q = q.Where("type = ?", GroupTypeTransaction)
	}
	switch f.Status {
	case "unresolved":
		q = q.Where("status = ?", StatusUnresolved)
	case "resolved":
		q = q.Where("status = ?", StatusResolved)
	case "ignored":
		q = q.Where("status = ?", StatusIgnored)
	}
	if f.Environment != "" {
		q = q.Where("id IN (?)", db.Model(&GroupEnvironment{}).Select("group_id").
			Joins("JOIN sentry_environment ON sentry_environment.id = sentry_groupenvironment.environment_id").
			Where("sentry_environment.name = ?", f.Environment))
	}

	var groups []Group
	if err := q.Order("last_seen DESC, id DESC").Find(&groups).Error; err != nil {
		return nil, err
	}
	issues := make([]Issue, len(groups))
	for i := range groups {
		groups[i].Project = &project
		issues[i] = toIssue(groups[i])
	}
	return issues, s.attachStats(ctx, issues, time.Now())
}

// EventRef identifies one stored occurrence.
type EventRef struct {
	ID         string    `json:"id"`
	ReceivedAt time.Time `json:"receivedAt"`
}

// TagSummary is one tag's value distribution within an issue.
type TagSummary struct {
	Key         string          `json:"key"`
	TotalValues int             `json:"totalValues"`
	UniqueCount int             `json:"uniqueValues"`
	TopValues   []TagValueCount `json:"topValues"`
}

type TagValueCount struct {
	Value     string    `json:"value"`
	Count     int       `json:"count"`
	FirstSeen time.Time `json:"firstSeen"`
	LastSeen  time.Time `json:"lastSeen"`
}

// ActivityItem is one entry of an issue's timeline.
type ActivityItem struct {
	Type     string         `json:"type"`
	Datetime time.Time      `json:"datetime"`
	Data     map[string]any `json:"data,omitempty"`
}

// IssueDetail is an issue plus one selected occurrence, its history, tag
// distributions, releases, environments and activity.
type IssueDetail struct {
	Issue        Issue           `json:"issue"`
	EventID      string          `json:"eventId"`
	ReceivedAt   time.Time       `json:"receivedAt"`
	Event        json.RawMessage `json:"event"`
	Attachments  []AttachmentRef `json:"attachments"` // of the selected event
	UserReports  []Feedback      `json:"userReports"` // for the whole issue
	Occurrences  []EventRef      `json:"occurrences"`
	Tags         []TagSummary    `json:"tags"`
	Activity     []ActivityItem  `json:"activity"`
	LastRelease  string          `json:"lastRelease,omitempty"`
	Environments []string        `json:"environments"`
}

// Issue loads an issue with the given occurrence (the latest when eventID is empty).
func (s *Store) Issue(ctx context.Context, id, eventID string) (IssueDetail, error) {
	db := s.db.WithContext(ctx)
	var g Group
	if err := db.Preload("Project").Preload("FirstRelease").Take(&g, parseID(id)).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return IssueDetail{}, ErrNotFound
		}
		return IssueDetail{}, err
	}
	issues := []Issue{toIssue(g)}
	if err := s.attachStats(ctx, issues, time.Now()); err != nil {
		return IssueDetail{}, err
	}
	d := IssueDetail{Issue: issues[0], Occurrences: []EventRef{}, Tags: []TagSummary{}, Activity: []ActivityItem{}, Environments: []string{}}

	var ev Event
	q := db.Where("group_id = ?", g.ID)
	if eventID != "" {
		q = q.Where("event_id = ?", eventID)
	}
	if err := q.Order("datetime DESC, id DESC").Take(&ev).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return IssueDetail{}, ErrNotFound
		}
		return IssueDetail{}, err
	}
	d.EventID, d.ReceivedAt, d.Event = ev.EventID, ev.Datetime, json.RawMessage("null")
	if ev.Data != nil {
		d.Event = json.RawMessage(*ev.Data)
	}
	var err error
	if d.Attachments, err = s.attachments(db, g.ProjectID, ev.EventID); err != nil {
		return IssueDetail{}, err
	}
	if d.UserReports, err = s.feedback(db.Where("group_id = ?", g.ID), g.Project); err != nil {
		return IssueDetail{}, err
	}

	var refs []Event
	if err := db.Select("event_id", "datetime").Where("group_id = ?", g.ID).Order("datetime DESC, id DESC").Find(&refs).Error; err != nil {
		return IssueDetail{}, err
	}
	for _, r := range refs {
		d.Occurrences = append(d.Occurrences, EventRef{ID: r.EventID, ReceivedAt: r.Datetime})
	}

	if d.Tags, err = s.tags(db, g.ID); err != nil {
		return IssueDetail{}, err
	}

	var acts []Activity
	if err := db.Where("group_id = ?", g.ID).Order("datetime DESC, id DESC").Limit(50).Find(&acts).Error; err != nil {
		return IssueDetail{}, err
	}
	for _, a := range acts {
		d.Activity = append(d.Activity, ActivityItem{Type: activityName(a.Type), Datetime: a.Datetime, Data: a.Data})
	}

	var last GroupRelease
	if err := db.Preload("Release").Where("group_id = ?", g.ID).Order("last_seen DESC").Take(&last).Error; err == nil && last.Release != nil {
		d.LastRelease = last.Release.Version
	}
	if err := db.Model(&GroupEnvironment{}).
		Joins("JOIN sentry_environment ON sentry_environment.id = sentry_groupenvironment.environment_id").
		Where("sentry_groupenvironment.group_id = ?", g.ID).Order("sentry_environment.name").
		Pluck("sentry_environment.name", &d.Environments).Error; err != nil {
		return IssueDetail{}, err
	}
	return d, nil
}

func (s *Store) tags(db *gorm.DB, groupID int64) ([]TagSummary, error) {
	var rows []GroupTagValue
	if err := db.Where("group_id = ?", groupID).Order("key, times_seen DESC, value").Find(&rows).Error; err != nil {
		return nil, err
	}
	var out []TagSummary
	idx := map[string]int{}
	for _, r := range rows {
		i, ok := idx[r.Key]
		if !ok {
			i = len(out)
			idx[r.Key] = i
			out = append(out, TagSummary{Key: r.Key})
		}
		t := &out[i]
		t.TotalValues += r.TimesSeen
		t.UniqueCount++
		if len(t.TopValues) < 5 {
			t.TopValues = append(t.TopValues, TagValueCount{Value: r.Value, Count: r.TimesSeen, FirstSeen: r.FirstSeen, LastSeen: r.LastSeen})
		}
	}
	if out == nil {
		out = []TagSummary{}
	}
	return out, nil
}

// attachStats fills Users and Trend from the retained occurrences.
func (s *Store) attachStats(ctx context.Context, issues []Issue, now time.Time) error {
	if len(issues) == 0 {
		return nil
	}
	db := s.db.WithContext(ctx)
	ids := make([]int64, len(issues))
	index := make(map[int64]int, len(issues))
	for i := range issues {
		issues[i].Trend = make([]int, TrendBuckets)
		ids[i] = parseID(issues[i].ID)
		index[ids[i]] = i
	}
	start := trendStart(now)
	var rows []struct {
		GroupID  int64
		Datetime time.Time
	}
	if err := db.Model(&Event{}).Select("group_id", "datetime").Where("group_id IN ? AND datetime >= ?", ids, start).Scan(&rows).Error; err != nil {
		return err
	}
	for _, r := range rows {
		bucketInto(issues[index[r.GroupID]].Trend, start, r.Datetime)
	}
	var users []struct {
		GroupID int64
		N       int
	}
	if err := db.Model(&Event{}).Select("group_id, COUNT(DISTINCT event_user_id) AS n").
		Where("group_id IN ?", ids).Group("group_id").Scan(&users).Error; err != nil {
		return err
	}
	for _, u := range users {
		issues[index[u.GroupID]].Users = u.N
	}
	return nil
}

func trendStart(now time.Time) time.Time {
	return now.UTC().Truncate(time.Hour).Add(-(TrendBuckets - 1) * time.Hour)
}

func bucketInto(trend []int, start, t time.Time) {
	if b := int(t.Sub(start) / time.Hour); b >= 0 && b < len(trend) {
		trend[b]++
	}
}

func activityName(t int) string {
	return map[int]string{
		ActivitySetResolved: "set_resolved", ActivitySetUnresolved: "set_unresolved", ActivitySetIgnored: "set_ignored",
		ActivitySetRegression: "set_regression", ActivityFirstSeen: "first_seen",
	}[t]
}

// parseShortID matches "<PROJECT>-<base32>" or a bare base32 suffix.
func parseShortID(slug, q string) (int64, bool) {
	q = strings.ToUpper(strings.TrimSpace(q))
	q = strings.TrimPrefix(q, strings.ToUpper(slug)+"-")
	if q == "" || len(q) > 12 {
		return 0, false
	}
	const alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
	var n int64
	for _, c := range q {
		i := strings.IndexRune(alphabet, c)
		if i < 0 {
			return 0, false
		}
		n = n*32 + int64(i)
	}
	return n, true
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
