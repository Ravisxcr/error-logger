package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "github.com/glebarez/go-sqlite"

	"github.com/ravisxcr/error-logger/internal/sentry"
)

var ctx = context.Background()

func openTest(t *testing.T, opts Options) *Store {
	t.Helper()
	s, err := Open(t.TempDir(), opts)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func excEvent(id, value string) *sentry.Event {
	handled := false
	return &sentry.Event{
		EventID: id, Level: "error", Platform: "python", Environment: "prod", Release: "app@1.0",
		Tags: sentry.TagSet{"region": "eu"},
		Exception: &sentry.ExceptionContainer{Values: []sentry.Exception{{
			Type: "ValueError", Value: value,
			Mechanism:  &sentry.Mechanism{Handled: &handled},
			Stacktrace: &sentry.Stacktrace{Frames: []sentry.Frame{{Module: "app.main", Function: "run", InApp: true}}},
		}}},
	}
}

func record(t *testing.T, s *Store, occ Occurrence) (Issue, bool) {
	t.Helper()
	issue, isNew, err := s.Record(ctx, occ)
	if err != nil {
		t.Fatalf("record %s: %v", occ.EventID, err)
	}
	return issue, isNew
}

func TestRecord_GroupsCountsAndShortIDs(t *testing.T) {
	s := openTest(t, Options{})
	first, isNew := record(t, s, Occurrence{ProjectID: "web", PublicKey: "public", Kind: "event", EventID: "e1", Event: excEvent("e1", "a")})
	if !isNew || first.Count != 1 || first.ShortID != "WEB-1" || first.Status != "unresolved" || first.Substatus != "new" {
		t.Fatalf("first: %+v", first)
	}
	if first.Culprit != "app.main in run" || first.Handled == nil || *first.Handled || first.FirstRelease != "app@1.0" {
		t.Errorf("describe: %+v", first)
	}

	second, isNew := record(t, s, Occurrence{ProjectID: "web", Kind: "event", EventID: "e2", Event: excEvent("e2", "b")})
	if isNew || second.Count != 2 || second.ID != first.ID || second.Title != "ValueError: b" {
		t.Fatalf("second: %+v", second)
	}

	other, isNew := record(t, s, Occurrence{ProjectID: "api", Kind: "event", EventID: "e3", Event: excEvent("e3", "a")})
	if !isNew || other.ShortID != "API-1" {
		t.Errorf("groups must be isolated per project: %+v", other)
	}
	// Event IDs are unique per project, as in Sentry.
	again, isNew := record(t, s, Occurrence{ProjectID: "web", Kind: "event", EventID: "e2", Event: excEvent("e2", "b")})
	if isNew || again.Count != 2 {
		t.Fatalf("retry double counted: %+v", again)
	}

	var keys int64
	s.db.Model(&ProjectKey{}).Count(&keys)
	if keys != 1 {
		t.Errorf("project keys = %d", keys)
	}
}

func TestStatusLifecycleAndRegression(t *testing.T) {
	s := openTest(t, Options{})
	issue, _ := record(t, s, Occurrence{ProjectID: "1", Kind: "event", EventID: "e1", Event: excEvent("e1", "x")})

	if n, err := s.UpdateStatus(ctx, []string{issue.ID}, "resolved"); err != nil || n != 1 {
		t.Fatalf("resolve: %d %v", n, err)
	}
	if got, _ := s.Issues(ctx, "1", Filter{Status: "unresolved"}); len(got) != 0 {
		t.Fatalf("resolved issue still listed as unresolved")
	}
	if _, err := s.UpdateStatus(ctx, []string{issue.ID}, "bogus"); !errors.Is(err, ErrInvalidStatus) {
		t.Errorf("invalid status: %v", err)
	}

	regressed, _ := record(t, s, Occurrence{ProjectID: "1", Kind: "event", EventID: "e2", Event: excEvent("e2", "x")})
	if regressed.Status != "unresolved" || regressed.Substatus != "regressed" {
		t.Fatalf("expected regression, got %s/%s", regressed.Status, regressed.Substatus)
	}
	d, err := s.Issue(ctx, issue.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	var types []string
	for _, a := range d.Activity {
		types = append(types, a.Type)
	}
	want := []string{"set_regression", "set_resolved", "first_seen"}
	if len(types) != 3 || types[0] != want[0] || types[1] != want[1] || types[2] != want[2] {
		t.Errorf("activity = %v, want %v", types, want)
	}

	s.UpdateStatus(ctx, []string{issue.ID}, "ignored")
	record(t, s, Occurrence{ProjectID: "1", Kind: "event", EventID: "e3", Event: excEvent("e3", "x")})
	if got, _ := s.Issues(ctx, "1", Filter{Status: "ignored"}); len(got) != 1 {
		t.Errorf("ignored issues stay ignored when they recur")
	}
}

func TestTagsUsersReleases(t *testing.T) {
	s := openTest(t, Options{})
	var id string
	for i, email := range []string{"a@x.io", "b@x.io", "a@x.io", ""} {
		ev := excEvent("", "x")
		if email != "" {
			ev.User = &sentry.User{Email: email}
		}
		if i == 3 {
			ev.Release = "app@2.0"
			ev.Environment = "staging"
		}
		eid := string(rune('a' + i))
		issue, _ := record(t, s, Occurrence{ProjectID: "1", Kind: "event", EventID: eid, Event: ev})
		id = issue.ID
	}
	d, err := s.Issue(ctx, id, "")
	if err != nil {
		t.Fatal(err)
	}
	if d.Issue.Users != 2 || d.Issue.FirstRelease != "app@1.0" || d.LastRelease != "app@2.0" {
		t.Errorf("users=%d first=%q last=%q", d.Issue.Users, d.Issue.FirstRelease, d.LastRelease)
	}
	if len(d.Environments) != 2 || d.Environments[0] != "prod" {
		t.Errorf("environments = %v", d.Environments)
	}
	tags := map[string]TagSummary{}
	for _, tg := range d.Tags {
		tags[tg.Key] = tg
	}
	if r := tags["region"]; r.TotalValues != 4 || r.TopValues[0].Value != "eu" {
		t.Errorf("region tag = %+v", r)
	}
	if u := tags["user"]; u.UniqueCount != 2 || u.TopValues[0].Value != "email:a@x.io" || u.TopValues[0].Count != 2 {
		t.Errorf("user tag = %+v", u)
	}
	if env := tags["environment"]; env.UniqueCount != 2 {
		t.Errorf("environment tag = %+v", env)
	}
	if got, _ := s.Issues(ctx, "1", Filter{Environment: "staging"}); len(got) != 1 {
		t.Errorf("environment filter: %d", len(got))
	}
	if got, _ := s.Issues(ctx, "1", Filter{Environment: "nope"}); len(got) != 0 {
		t.Errorf("environment filter (missing): %d", len(got))
	}
	sum := 0
	for _, n := range d.Issue.Trend {
		sum += n
	}
	if len(d.Issue.Trend) != TrendBuckets || sum != 4 {
		t.Errorf("trend = %v", d.Issue.Trend)
	}
}

func TestHistoryRetentionAndFilters(t *testing.T) {
	s := openTest(t, Options{MaxEventsPerIssue: 2, MaxIssues: 2})
	base := time.Now()
	var id string
	for i, eid := range []string{"e1", "e2", "e3"} {
		issue, _ := record(t, s, Occurrence{ProjectID: "p", Kind: "event", EventID: eid, ReceivedAt: base.Add(time.Duration(i) * time.Second), Event: excEvent(eid, eid)})
		id = issue.ID
	}
	d, err := s.Issue(ctx, id, "")
	if err != nil || d.EventID != "e3" || d.Issue.Count != 3 || len(d.Occurrences) != 2 {
		t.Fatalf("detail: %+v %v", d, err)
	}
	var ev sentry.Event
	if err := json.Unmarshal(d.Event, &ev); err != nil || ev.EventID != "e3" {
		t.Fatalf("payload: %v %v", ev.EventID, err)
	}
	if _, err := s.Issue(ctx, id, "e1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("trimmed occurrence should be gone, got %v", err)
	}

	for i, m := range []string{"alpha 100%", "beta"} {
		record(t, s, Occurrence{ProjectID: "p", Kind: "event", EventID: m, ReceivedAt: base.Add(time.Duration(10+i) * time.Second),
			Event: &sentry.Event{Level: "warning", Message: &sentry.Message{Formatted: m}}})
	}
	all, _ := s.Issues(ctx, "p", Filter{})
	if len(all) != 2 || all[0].Title != "beta" {
		t.Fatalf("eviction: %+v", all)
	}
	if got, _ := s.Issues(ctx, "p", Filter{Query: "BET"}); len(got) != 1 {
		t.Errorf("query filter: %d", len(got))
	}
	if got, _ := s.Issues(ctx, "p", Filter{Query: "%"}); len(got) != 1 || got[0].Title != "alpha 100%" {
		t.Errorf("%% must match literally: %+v", got)
	}
	if got, _ := s.Issues(ctx, "p", Filter{Query: "_"}); len(got) != 0 {
		t.Errorf("_ must not act as a wildcard: %d", len(got))
	}
	if got, _ := s.Issues(ctx, "p", Filter{Query: all[0].ShortID}); len(got) != 1 || got[0].ID != all[0].ID {
		t.Errorf("short ID search: %+v", got)
	}
	if got, _ := s.Issues(ctx, "p", Filter{Level: "error"}); len(got) != 0 {
		t.Errorf("level filter: %d", len(got))
	}
	if got, _ := s.Issues(ctx, "missing", Filter{}); got == nil || len(got) != 0 {
		t.Errorf("unknown project should list nothing: %v", got)
	}
}

func TestRecordRequiresEvent(t *testing.T) {
	s := openTest(t, Options{})
	if _, _, err := s.Record(ctx, Occurrence{ProjectID: "1", Kind: "session", EventID: "s1"}); err != ErrNoEvent {
		t.Fatalf("err = %v, want ErrNoEvent", err)
	}
}

func TestLegacyNonEventIssuesRemovedOnOpen(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	record(t, s, Occurrence{ProjectID: "1", Kind: "event", EventID: "e1", Event: excEvent("e1", "x")})
	var p Project
	s.db.Take(&p)
	s.db.Create(&Group{ProjectID: p.ID, Message: "client_report", Type: groupTypeLegacyOther, ShortID: 99,
		FirstSeen: time.Now(), LastSeen: time.Now()})
	s.Close()

	s, err = Open(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	issues, _ := s.Issues(ctx, "1", Filter{})
	if len(issues) != 1 || issues[0].Kind != "event" {
		t.Fatalf("issues = %+v", issues)
	}
}

func TestAttachmentsAndFeedbackLinkToEvent(t *testing.T) {
	s := openTest(t, Options{})
	// Arrives before its event, then gets linked when the event is stored.
	if err := s.RecordBatch(ctx, Batch{ProjectID: "1",
		Attachments: []Attachment{{EventID: "e1", Name: "log.txt", ContentType: "text/plain", Data: []byte("hello")}},
		UserReports: []sentry.UserReport{{EventID: "e1", Name: "Ann", Comments: "it broke"}},
	}); err != nil {
		t.Fatal(err)
	}
	issue, _ := record(t, s, Occurrence{ProjectID: "1", Kind: "event", EventID: "e1", Event: excEvent("e1", "x")})

	d, err := s.Issue(ctx, issue.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Attachments) != 1 || d.Attachments[0].Name != "log.txt" || d.Attachments[0].Size != 5 {
		t.Fatalf("attachments = %+v", d.Attachments)
	}
	if len(d.UserReports) != 1 || d.UserReports[0].Comments != "it broke" || d.UserReports[0].Issue == nil {
		t.Fatalf("user reports = %+v", d.UserReports)
	}
	a, err := s.Attachment(ctx, d.Attachments[0].ID)
	if err != nil || string(a.Data) != "hello" {
		t.Fatalf("attachment = %q, %v", a.Data, err)
	}
	fb, _ := s.FeedbackList(ctx, "1")
	if len(fb) != 1 || fb[0].Issue == nil || fb[0].Issue.ID != issue.ID {
		t.Fatalf("feedback = %+v", fb)
	}
	if issues, _ := s.Issues(ctx, "1", Filter{}); len(issues) != 1 {
		t.Errorf("attachments and feedback must not create issues: %+v", issues)
	}

	// Deleting the issue takes its attachments with it.
	s.DeleteIssues(ctx, []string{issue.ID})
	var n int64
	s.db.Model(&EventAttachment{}).Count(&n)
	if n != 0 {
		t.Errorf("%d attachments left after deleting their issue", n)
	}
}

func TestReleaseHealth(t *testing.T) {
	s := openTest(t, Options{})
	t0 := time.Now().Add(-time.Minute)
	ts := func(d time.Duration) json.RawMessage { return json.RawMessage(`"` + t0.Add(d).UTC().Format(time.RFC3339Nano) + `"`) }
	attrs := sentry.SessionAttrs{Release: "app@1.0", Environment: "production"}
	updates := []sentry.SessionUpdate{
		{SID: "a", DID: "u1", Init: true, Status: "ok", Timestamp: ts(0), Attrs: attrs},
		{SID: "a", DID: "u1", Status: "exited", Timestamp: ts(time.Second), Attrs: attrs},
		{SID: "a", DID: "u1", Status: "crashed", Timestamp: ts(2 * time.Second), Attrs: attrs}, // after exit: ignored
		{SID: "b", DID: "u2", Init: true, Status: "ok", Timestamp: ts(0), Attrs: attrs},
		{SID: "b", DID: "u2", Status: "crashed", Errors: 1, Timestamp: ts(time.Second), Attrs: attrs},
		{SID: "c", DID: "u1", Init: true, Status: "ok", Errors: 2, Timestamp: ts(0), Attrs: attrs},
		{SID: "d", Init: true, Status: "ok", Attrs: sentry.SessionAttrs{Release: "app@1.0", Environment: "staging"}},
	}
	aggs := []sentry.SessionAggregates{{Attrs: attrs, Aggregates: []sentry.SessionAggregate{{Started: ts(0), Exited: 6, Crashed: 1}}}}
	if err := s.RecordBatch(ctx, Batch{ProjectID: "1", Sessions: updates, SessionAggregates: aggs}); err != nil {
		t.Fatal(err)
	}
	rel, err := s.Releases(ctx, "1", "production")
	if err != nil || len(rel) != 1 {
		t.Fatalf("releases = %+v, %v", rel, err)
	}
	r := rel[0]
	// 3 individual sessions (a exited, b crashed, c errored) + 7 aggregated (6 exited, 1 crashed).
	if r.Version != "app@1.0" || r.Sessions != 10 || r.Crashed != 2 || r.Errored != 1 || r.Healthy != 7 {
		t.Fatalf("health = %+v", r)
	}
	if r.CrashFreeSessions == nil || *r.CrashFreeSessions != 80 {
		t.Errorf("crash-free sessions = %v", r.CrashFreeSessions)
	}
	if r.Users != 2 || r.CrashedUsers != 1 || r.CrashFreeUsers == nil || *r.CrashFreeUsers != 50 {
		t.Errorf("users = %d crashed = %d crash-free = %v", r.Users, r.CrashedUsers, r.CrashFreeUsers)
	}
	if r.LastSessionAt == nil {
		t.Error("last session time missing")
	}
	all, _ := s.Releases(ctx, "1", "")
	if all[0].Sessions != 11 {
		t.Errorf("all environments: %d sessions", all[0].Sessions)
	}
	if projects, _ := s.Projects(ctx); len(projects) != 1 || projects[0].Issues != 0 {
		t.Errorf("a project with only sessions should be listed: %+v", projects)
	}
}

func TestOutcomeStats(t *testing.T) {
	s := openTest(t, Options{})
	b := Batch{ProjectID: "1", Outcomes: []Outcome{
		{Outcome: OutcomeAccepted, Category: "error", Quantity: 1},
		{Outcome: OutcomeAccepted, Category: "error", Quantity: 1},
		{Outcome: OutcomeInvalid, Category: "error", Reason: "invalid_json", Quantity: 1},
		{Outcome: OutcomeClientDiscard, Category: "error", Reason: "before_send", Quantity: 3},
		{Outcome: OutcomeClientDiscard, Category: "transaction", Reason: "sample_rate", Quantity: 5},
	}}
	if err := s.RecordBatch(ctx, b); err != nil {
		t.Fatal(err)
	}
	st, err := s.Stats(ctx, "1", 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Categories) != 2 || st.Categories[0].Category != "error" {
		t.Fatalf("categories = %+v", st.Categories)
	}
	e := st.Categories[0]
	if e.Accepted != 2 || e.Invalid != 1 || e.ClientDiscard != 3 || e.Total != 6 {
		t.Errorf("error outcomes = %+v", e)
	}
	if len(st.Reasons) != 3 || st.Reasons[0].Reason != "sample_rate" || st.Reasons[0].Quantity != 5 {
		t.Errorf("reasons = %+v", st.Reasons)
	}
	series := st.Series["error"]
	if len(series) != 7 || series[6].Accepted != 2 || series[6].Dropped != 4 {
		t.Errorf("series = %+v", series)
	}
}

func TestDeleteCascadesAndRevision(t *testing.T) {
	s := openTest(t, Options{})
	r0, _ := s.Revision(ctx)
	a, _ := record(t, s, Occurrence{ProjectID: "a", Kind: "event", EventID: "e1", Event: excEvent("e1", "x")})
	record(t, s, Occurrence{ProjectID: "b", Kind: "event", EventID: "e2", ReceivedAt: time.Now().Add(time.Second), Event: excEvent("e2", "x")})
	if r1, _ := s.Revision(ctx); r1 != r0+2 {
		t.Errorf("revision %d -> %d", r0, r1)
	}

	projects, _ := s.Projects(ctx)
	if len(projects) != 2 || projects[0].ProjectID != "b" || projects[0].Levels["error"] != 1 || projects[0].Platform != "python" || len(projects[0].Environments) != 1 {
		t.Fatalf("projects: %+v", projects)
	}
	if n, err := s.DeleteIssues(ctx, []string{a.ID}); err != nil || n != 1 {
		t.Fatalf("delete issue: %d %v", n, err)
	}
	if n, err := s.DeleteProjects(ctx, []string{"b"}); err != nil || n != 1 {
		t.Fatalf("delete project: %d %v", n, err)
	}
	for _, m := range []any{&Group{}, &Event{}, &GroupHash{}, &GroupTagValue{}, &Activity{}, &GroupRelease{}} {
		var n int64
		s.db.Model(m).Count(&n)
		if n != 0 {
			t.Errorf("%T: %d rows left after deletes", m, n)
		}
	}
}

func TestImportsLegacySchema(t *testing.T) {
	dir := t.TempDir()
	raw, err := sql.Open("sqlite", filepath.Join(dir, "error-logger.db"))
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(excEvent("old1", "legacy"))
	for _, stmt := range []string{
		`CREATE TABLE issues (id TEXT PRIMARY KEY, project_id TEXT, kind TEXT)`,
		`CREATE TABLE events (id TEXT PRIMARY KEY, issue_id TEXT, received_at INTEGER, payload TEXT)`,
		`CREATE TABLE meta (key TEXT PRIMARY KEY, value INTEGER)`,
		`INSERT INTO issues VALUES ('old1', '7', 'event')`,
		`INSERT INTO events VALUES ('old1', 'old1', 1700000000000, '` + string(payload) + `')`,
		`INSERT INTO events VALUES ('old2', 'old1', 1700000001000, '` + string(payload) + `')`,
	} {
		if _, err := raw.Exec(stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	raw.Close()

	s, err := Open(dir, Options{})
	if err != nil {
		t.Fatalf("open with legacy data: %v", err)
	}
	defer s.Close()
	issues, _ := s.Issues(ctx, "7", Filter{})
	if len(issues) != 1 || issues[0].Count != 2 || issues[0].Title != "ValueError: legacy" {
		t.Fatalf("imported issues = %+v", issues)
	}
	if s.db.Migrator().HasTable("issues") {
		t.Error("legacy tables should be dropped")
	}
}

func TestBase32MatchesSentry(t *testing.T) {
	for n, want := range map[int64]string{1: "1", 31: "Z", 32: "10", 1000: "Z8"} {
		if got := base32Encode(n); got != want {
			t.Errorf("base32(%d) = %s, want %s", n, got, want)
		}
		if back, ok := parseShortID("p", "P-"+want); !ok || back != n {
			t.Errorf("parseShortID(%s) = %d", want, back)
		}
	}
}

// The store must not leave -wal/-shm files behind: Next.js kills Go route
// processes without closing them, so anything not cleaned up per write lingers.
func TestNoSidecarFiles(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	record(t, s, Occurrence{ProjectID: "1", Kind: "event", EventID: "e1", Event: excEvent("e1", "x")})
	assertNoSidecars(t, dir, "while open")
	s.Close()
	assertNoSidecars(t, dir, "after close")
}

// A database left in WAL mode by a killed process (data still in -wal) is
// recovered and converted on open.
func TestConvertsLeftoverWAL(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	raw, err := sql.Open("sqlite", filepath.Join(src, "error-logger.db")+"?_pragma=journal_mode(WAL)&_pragma=wal_autocheckpoint(0)")
	if err != nil {
		t.Fatal(err)
	}
	raw.SetMaxOpenConns(1)
	for _, stmt := range []string{`CREATE TABLE probe (x INTEGER)`, `INSERT INTO probe VALUES (42)`} {
		if _, err := raw.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	// Copy the files while the connection is still open, as if it were killed.
	for _, suffix := range []string{"", "-wal", "-shm"} {
		b, err := os.ReadFile(filepath.Join(src, "error-logger.db"+suffix))
		if err != nil {
			t.Fatalf("read %s: %v", suffix, err)
		}
		os.WriteFile(filepath.Join(dst, "error-logger.db"+suffix), b, 0o644)
	}
	raw.Close()

	s, err := Open(dst, Options{})
	if err != nil {
		t.Fatalf("open leftover WAL database: %v", err)
	}
	defer s.Close()
	var x int
	if err := s.db.Raw(`SELECT x FROM probe`).Scan(&x).Error; err != nil || x != 42 {
		t.Fatalf("data from the WAL was lost: x=%d err=%v", x, err)
	}
	var mode string
	s.db.Raw(`PRAGMA journal_mode`).Scan(&mode)
	if mode != "delete" {
		t.Errorf("journal_mode = %q, want delete", mode)
	}
	assertNoSidecars(t, dst, "after converting")
}

func assertNoSidecars(t *testing.T, dir, when string) {
	t.Helper()
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if _, err := os.Stat(filepath.Join(dir, "error-logger.db"+suffix)); err == nil {
			t.Errorf("%s: error-logger.db%s exists", when, suffix)
		}
	}
}
