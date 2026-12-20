// Package api implements the dashboard's JSON API and its live-update stream.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ravisxcr/error-logger/internal/store"
)

type Handler struct {
	Store         *store.Store
	Logger        *slog.Logger
	DisableDelete bool
	Version       string
	// PollInterval is how often the stream checks for writes. Zero means 500ms.
	PollInterval time.Duration
}

// Meta handles GET /api/v1/meta: server capabilities for the UI.
func (h *Handler) Meta(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"version":       h.Version,
		"deleteEnabled": !h.DisableDelete,
	})
}

// Projects handles GET /api/v1/projects.
func (h *Handler) Projects(w http.ResponseWriter, r *http.Request) {
	projects, err := h.Store.Projects(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"projects": projects})
}

// Issues handles GET /api/v1/projects/{projectId}/issues?q=&level=&kind=&status=&environment=.
func (h *Handler) Issues(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	issues, err := h.Store.Issues(r.Context(), r.PathValue("projectId"), store.Filter{
		Query:       strings.TrimSpace(q.Get("q")),
		Level:       q.Get("level"),
		Kind:        q.Get("kind"),
		Status:      q.Get("status"),
		Environment: q.Get("environment"),
	})
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"issues": issues})
}

// Releases handles GET /api/v1/projects/{projectId}/releases?environment=:
// release health (crash-free sessions and users) per release.
func (h *Handler) Releases(w http.ResponseWriter, r *http.Request) {
	releases, err := h.Store.Releases(r.Context(), r.PathValue("projectId"), r.URL.Query().Get("environment"))
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"releases": releases})
}

// Stats handles GET /api/v1/projects/{projectId}/stats?days=: outcomes
// (accepted, filtered, rate limited, invalid, client discards) per category.
func (h *Handler) Stats(w http.ResponseWriter, r *http.Request) {
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	stats, err := h.Store.Stats(r.Context(), r.PathValue("projectId"), days)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

// Feedback handles GET /api/v1/projects/{projectId}/feedback.
func (h *Handler) Feedback(w http.ResponseWriter, r *http.Request) {
	feedback, err := h.Store.FeedbackList(r.Context(), r.PathValue("projectId"))
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"feedback": feedback})
}

// Attachment handles GET /api/v1/attachments/{attachmentId}: the file,
// always served as a download so its content can't run in the dashboard.
func (h *Handler) Attachment(w http.ResponseWriter, r *http.Request) {
	a, err := h.Store.Attachment(r.Context(), r.PathValue("attachmentId"))
	if err != nil {
		h.fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": a.Name}))
	w.Header().Set("Content-Length", strconv.Itoa(len(a.Data)))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(a.Data)
}

// Issue handles GET /api/v1/issues/{issueId}?event=.
func (h *Handler) Issue(w http.ResponseWriter, r *http.Request) {
	detail, err := h.Store.Issue(r.Context(), r.PathValue("issueId"), r.URL.Query().Get("event"))
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

// UpdateIssue handles PUT /api/v1/issues/{issueId} with {"status": "..."}.
func (h *Handler) UpdateIssue(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Status string `json:"status"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errorBody(`expected {"status": "resolved|unresolved|ignored"}`))
		return
	}
	h.updateStatus(w, r, []string{r.PathValue("issueId")}, body.Status)
}

// UpdateIssues handles POST /api/v1/issues/update with {"ids": [...], "status": "..."},
// the bulk form of Sentry's issue mutation.
func (h *Handler) UpdateIssues(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs    []string `json:"ids"`
		Status string   `json:"status"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.IDs) == 0 {
		writeJSON(w, http.StatusBadRequest, errorBody(`expected {"ids": ["..."], "status": "..."}`))
		return
	}
	h.updateStatus(w, r, body.IDs, body.Status)
}

func (h *Handler) updateStatus(w http.ResponseWriter, r *http.Request, ids []string, status string) {
	n, err := h.Store.UpdateStatus(r.Context(), ids, status)
	if errors.Is(err, store.ErrInvalidStatus) {
		writeJSON(w, http.StatusBadRequest, errorBody(err.Error()))
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"updated": n, "status": status})
}

// DeleteIssues handles POST /api/v1/issues/delete with {"ids": [...]}.
func (h *Handler) DeleteIssues(w http.ResponseWriter, r *http.Request) {
	h.bulkDelete(w, r, h.Store.DeleteIssues)
}

// DeleteProjects handles POST /api/v1/projects/delete with {"ids": [...]}.
func (h *Handler) DeleteProjects(w http.ResponseWriter, r *http.Request) {
	h.bulkDelete(w, r, h.Store.DeleteProjects)
}

func (h *Handler) bulkDelete(w http.ResponseWriter, r *http.Request, del func(ctx context.Context, ids []string) (int, error)) {
	if h.DisableDelete {
		writeJSON(w, http.StatusForbidden, errorBody("deleting is disabled on this server"))
		return
	}
	var body struct {
		IDs []string `json:"ids"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.IDs) == 0 {
		writeJSON(w, http.StatusBadRequest, errorBody(`expected {"ids": ["..."]}`))
		return
	}
	n, err := del(r.Context(), body.IDs)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"deleted": n})
}

// Stream handles GET /api/v1/stream: a Server-Sent Events feed that emits a
// "change" event whenever the database revision moves. Writes may come from
// any route process, so the shared revision counter is polled rather than
// relying on in-process notifications.
func (h *Handler) Stream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, errorBody("streaming unsupported"))
		return
	}
	interval := h.PollInterval
	if interval <= 0 {
		interval = 500 * time.Millisecond
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	last, err := h.Store.Revision(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	fmt.Fprintf(w, "retry: 2000\nevent: ready\ndata: {\"revision\":%d}\n\n", last)
	flusher.Flush()

	poll := time.NewTicker(interval)
	defer poll.Stop()
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-heartbeat.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case <-poll.C:
			rev, err := h.Store.Revision(r.Context())
			if err != nil || rev == last {
				continue
			}
			last = rev
			if _, err := fmt.Fprintf(w, "event: change\ndata: {\"revision\":%d}\n\n", rev); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func (h *Handler) fail(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, errorBody("not found"))
		return
	}
	h.Logger.Error("api", "err", err)
	writeJSON(w, http.StatusInternalServerError, errorBody("internal error"))
}

func errorBody(msg string) map[string]string { return map[string]string{"error": msg} }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
