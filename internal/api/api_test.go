package api

import (
	"bufio"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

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
	return st, &Handler{Store: st, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), PollInterval: 10 * time.Millisecond}
}

func record(t *testing.T, st *store.Store, project, eventID string) store.Issue {
	t.Helper()
	issue, _, err := st.Record(context.Background(), store.Occurrence{ProjectID: project, Kind: "event", EventID: eventID,
		Event: &sentry.Event{Message: &sentry.Message{Formatted: "msg " + eventID}}})
	if err != nil {
		t.Fatal(err)
	}
	return issue
}

func do(h http.HandlerFunc, method, target, body string, pathValues ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	for i := 0; i+1 < len(pathValues); i += 2 {
		req.SetPathValue(pathValues[i], pathValues[i+1])
	}
	rec := httptest.NewRecorder()
	h(rec, req)
	return rec
}

func TestIssuesAndDetail(t *testing.T) {
	st, h := setup(t)
	issue := record(t, st, "1", "abc")

	rec := do(h.Issues, "GET", "/api/v1/projects/1/issues?q=msg&status=unresolved", "", "projectId", "1")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"title":"msg abc"`) || !strings.Contains(rec.Body.String(), `"shortId":"1-1"`) {
		t.Fatalf("issues: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h.Issue, "GET", "/api/v1/issues/"+issue.ID, "", "issueId", issue.ID); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"activity"`) {
		t.Fatalf("detail: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h.Issue, "GET", "/api/v1/issues/nope", "", "issueId", "nope"); rec.Code != 404 {
		t.Fatalf("missing issue: %d", rec.Code)
	}
}

func TestUpdateStatus(t *testing.T) {
	st, h := setup(t)
	issue := record(t, st, "1", "abc")

	rec := do(h.UpdateIssue, "PUT", "/api/v1/issues/"+issue.ID, `{"status":"resolved"}`, "issueId", issue.ID)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"updated":1`) {
		t.Fatalf("resolve: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h.UpdateIssues, "POST", "/api/v1/issues/update", `{"ids":["`+issue.ID+`"],"status":"nope"}`); rec.Code != 400 {
		t.Fatalf("invalid status: %d", rec.Code)
	}
	rec = do(h.UpdateIssues, "POST", "/api/v1/issues/update", `{"ids":["`+issue.ID+`"],"status":"unresolved"}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"updated":1`) {
		t.Fatalf("bulk reopen: %d %s", rec.Code, rec.Body)
	}
}

func TestDelete(t *testing.T) {
	st, h := setup(t)
	issue := record(t, st, "1", "abc")
	body := `{"ids":["` + issue.ID + `"]}`

	h.DisableDelete = true
	if rec := do(h.DeleteIssues, "POST", "/api/v1/issues/delete", body); rec.Code != http.StatusForbidden {
		t.Fatalf("disabled delete: %d", rec.Code)
	}
	h.DisableDelete = false
	if rec := do(h.DeleteIssues, "POST", "/api/v1/issues/delete", body); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"deleted":1`) {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h.DeleteProjects, "POST", "/api/v1/projects/delete", `{}`); rec.Code != 400 {
		t.Fatalf("empty ids: %d", rec.Code)
	}
}

func TestStreamEmitsChange(t *testing.T) {
	st, h := setup(t)
	srv := httptest.NewServer(http.HandlerFunc(h.Stream))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content type %q", ct)
	}
	lines := bufio.NewScanner(resp.Body)
	waitFor := func(prefix string) {
		t.Helper()
		for lines.Scan() {
			if strings.HasPrefix(lines.Text(), prefix) {
				return
			}
		}
		t.Fatalf("stream ended before %q: %v", prefix, lines.Err())
	}
	waitFor("event: ready")
	record(t, st, "1", "e1")
	waitFor("event: change")
}
