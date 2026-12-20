package ingest

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ravisxcr/error-logger/internal/sentry"
	"github.com/ravisxcr/error-logger/internal/store"
)

func setup(t *testing.T) (*store.Store, *Handler) {
	t.Helper()
	st, err := store.Open(t.TempDir(), store.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st, &Handler{Store: st, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

func post(h http.HandlerFunc, project string, body io.Reader, gz bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/"+project+"/envelope/", body)
	req.SetPathValue("projectId", project)
	if gz {
		req.Header.Set("Content-Encoding", "gzip")
	}
	rec := httptest.NewRecorder()
	h(rec, req)
	return rec
}

func TestEnvelope_Python(t *testing.T) {
	st, h := setup(t)
	payload := `{"event_id":"409600d884be4db9824da5db530db721"}
{"type":"event","content_type":"application/json"}
{"event_id":"409600d884be4db9824da5db530db721","platform":"python","level":"error","exception":{"values":[{"type":"ZeroDivisionError","value":"division by zero","stacktrace":{"frames":[{"filename":"div.py","lineno":10,"in_app":true}]}}]},"tags":{"runtime":"cpython"}}
`
	rec := post(h.Envelope, "1", strings.NewReader(payload), false)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "409600d884be4db9824da5db530db721") {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Error("missing CORS header on ack")
	}
	issues, _ := st.Issues(context.Background(), "1", store.Filter{})
	if len(issues) != 1 || issues[0].Title != "ZeroDivisionError: division by zero" {
		t.Fatalf("issues = %+v", issues)
	}
}

func TestEnvelope_GzipAndMultipleItems(t *testing.T) {
	st, h := setup(t)
	payload := `{"event_id":"11223344556677889900aabbccddeeff"}
{"type":"session"}
{"sid":"s1","init":true,"status":"ok","attrs":{"release":"1"}}
{"type":"event"}
{"platform":"node","level":"warning","logentry":{"message":"High memory usage"}}
`
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	gw.Write([]byte(payload))
	gw.Close()

	var printed int
	h.Print = func(store.Issue, *sentry.Event, bool) { printed++ }
	if rec := post(h.Envelope, "2", &buf, true); rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	// Only the event becomes an issue; the session feeds release health.
	issues, _ := st.Issues(context.Background(), "2", store.Filter{})
	if len(issues) != 1 || printed != 1 {
		t.Fatalf("issues=%d printed=%d", len(issues), printed)
	}
	// The event inherits the envelope's event_id when its payload has none.
	if issues[0].LatestEventID != "11223344556677889900aabbccddeeff" {
		t.Errorf("event id fallback: %+v", issues)
	}
	rel, _ := st.Releases(context.Background(), "2", "")
	if len(rel) != 1 || rel[0].Sessions != 1 {
		t.Errorf("releases = %+v", rel)
	}
}

func TestEnvelope_RoutesItemTypesLikeSentry(t *testing.T) {
	st, h := setup(t)
	ctx := context.Background()
	payload := `{"event_id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}
{"type":"event"}
{"message":"boom","tags":{"retry":3}}
{"type":"attachment","length":5,"filename":"log.txt","content_type":"text/plain"}
hello
{"type":"user_report"}
{"event_id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","name":"Ann","email":"ann@example.com","comments":"it broke"}
{"type":"client_report"}
{"timestamp":1700000000,"discarded_events":[{"reason":"queue_overflow","category":"error","quantity":2}]}
{"type":"profile"}
{}
{"type":"event"}
{"tags":"not","exception":42}
`
	if rec := post(h.Envelope, "5", strings.NewReader(payload), false); rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	issues, _ := st.Issues(ctx, "5", store.Filter{})
	if len(issues) != 1 || issues[0].Title != "boom" {
		t.Fatalf("issues = %+v", issues)
	}
	d, err := st.Issue(ctx, issues[0].ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Attachments) != 1 || d.Attachments[0].Size != 5 || d.Attachments[0].Type != "event.attachment" {
		t.Errorf("attachments = %+v", d.Attachments)
	}
	if len(d.UserReports) != 1 || d.UserReports[0].Email != "ann@example.com" {
		t.Errorf("user reports = %+v", d.UserReports)
	}

	stats, _ := st.Stats(ctx, "5", 90)
	got := map[string]store.CategoryOutcomes{}
	for _, c := range stats.Categories {
		got[c.Category] = c
	}
	if e := got["error"]; e.Accepted != 1 || e.Invalid != 1 || e.ClientDiscard != 2 {
		t.Errorf("error outcomes = %+v", e)
	}
	if a := got["attachment"]; a.Accepted != 5 {
		t.Errorf("attachment bytes = %+v", a)
	}
	if p := got["profile"]; p.Filtered != 1 {
		t.Errorf("profile = %+v", p)
	}
}

func TestUserFeedbackEndpoint(t *testing.T) {
	st, h := setup(t)
	rec := post(h.UserFeedback, "6", strings.NewReader(`{"event_id":"e1","name":"Bo","comments":"slow page"}`), false)
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	fb, _ := st.FeedbackList(context.Background(), "6")
	if len(fb) != 1 || fb[0].Comments != "slow page" || fb[0].EventID != "e1" {
		t.Fatalf("feedback = %+v", fb)
	}
	if rec := post(h.UserFeedback, "6", strings.NewReader(`{"name":"no comments"}`), false); rec.Code != 400 {
		t.Errorf("expected 400 without comments, got %d", rec.Code)
	}
}

func TestEnvelope_Malformed(t *testing.T) {
	_, h := setup(t)
	if rec := post(h.Envelope, "1", strings.NewReader("not json\n"), false); rec.Code != 400 {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
	if rec := post(h.Envelope, "1", strings.NewReader("garbage"), true); rec.Code != 400 {
		t.Fatalf("bad gzip: expected 400, got %d", rec.Code)
	}
}

func TestStoreEndpoint(t *testing.T) {
	st, h := setup(t)
	rec := post(h.LegacyStore, "3", strings.NewReader(`{"message":"legacy hello","level":"info"}`), false)
	if rec.Code != 200 {
		t.Fatalf("status %d", rec.Code)
	}
	issues, _ := st.Issues(context.Background(), "3", store.Filter{})
	if len(issues) != 1 || issues[0].Title != "legacy hello" || issues[0].Level != "info" {
		t.Fatalf("issues = %+v", issues)
	}
}

func TestOptions(t *testing.T) {
	_, h := setup(t)
	rec := httptest.NewRecorder()
	h.Options(rec, httptest.NewRequest(http.MethodOptions, "/api/1/envelope/", nil))
	if rec.Code != http.StatusNoContent || rec.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("status %d headers %v", rec.Code, rec.Header())
	}
}

func TestPublicKey(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/api/1/envelope/?sentry_key=fromquery", nil)
	if got := publicKey(r, ""); got != "fromquery" {
		t.Errorf("query: %q", got)
	}
	r.Header.Set("X-Sentry-Auth", "Sentry sentry_version=7, sentry_key=fromheader, sentry_client=x/1")
	if got := publicKey(r, ""); got != "fromheader" {
		t.Errorf("header: %q", got)
	}
	bare := httptest.NewRequest(http.MethodPost, "/api/1/envelope/", nil)
	if got := publicKey(bare, "http://fromdsn@localhost:9000/1"); got != "fromdsn" {
		t.Errorf("dsn: %q", got)
	}
}
