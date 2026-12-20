package app

import (
	"net/http"
	"strings"

	"github.com/ravisxcr/error-logger/internal/api"
	"github.com/ravisxcr/error-logger/internal/ingest"
)

// Handler routes the Sentry ingest endpoints and the dashboard API, and hands
// every other request to ui.
func Handler(ui http.Handler) http.Handler {
	mux := http.NewServeMux()

	in := func(pattern string, fn func(*ingest.Handler, http.ResponseWriter, *http.Request)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) { Ingest(w, r, fn) })
	}
	for endpoint, fn := range map[string]func(*ingest.Handler, http.ResponseWriter, *http.Request){
		"envelope":      (*ingest.Handler).Envelope,
		"store":         (*ingest.Handler).LegacyStore,
		"user-feedback": (*ingest.Handler).UserFeedback,
		"security":      (*ingest.Handler).Ignore,
		"minidump":      (*ingest.Handler).Ignore,
	} {
		in("POST /api/{projectId}/"+endpoint, fn)
		in("OPTIONS /api/{projectId}/"+endpoint, (*ingest.Handler).Options)
	}

	v1 := func(pattern string, fn func(*api.Handler, http.ResponseWriter, *http.Request)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) { API(w, r, fn) })
	}
	v1("GET /api/v1/meta", (*api.Handler).Meta)
	v1("GET /api/v1/stream", (*api.Handler).Stream)
	v1("GET /api/v1/projects", (*api.Handler).Projects)
	v1("POST /api/v1/projects/delete", (*api.Handler).DeleteProjects)
	v1("GET /api/v1/projects/{projectId}/issues", (*api.Handler).Issues)
	v1("GET /api/v1/projects/{projectId}/releases", (*api.Handler).Releases)
	v1("GET /api/v1/projects/{projectId}/stats", (*api.Handler).Stats)
	v1("GET /api/v1/projects/{projectId}/feedback", (*api.Handler).Feedback)
	v1("GET /api/v1/issues/{issueId}", (*api.Handler).Issue)
	v1("PUT /api/v1/issues/{issueId}", (*api.Handler).UpdateIssue)
	v1("POST /api/v1/issues/update", (*api.Handler).UpdateIssues)
	v1("POST /api/v1/issues/delete", (*api.Handler).DeleteIssues)
	v1("GET /api/v1/attachments/{attachmentId}", (*api.Handler).Attachment)

	mux.Handle("/api/", http.NotFoundHandler())
	mux.Handle("/", ui)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Sentry SDKs POST to `/api/<id>/envelope/` and won't follow a redirect,
		// so both spellings are served directly.
		if strings.HasPrefix(r.URL.Path, "/api/") && strings.HasSuffix(r.URL.Path, "/") {
			r = r.Clone(r.Context())
			r.URL.Path = strings.TrimRight(r.URL.Path, "/")
			r.URL.RawPath = strings.TrimRight(r.URL.RawPath, "/")
		}
		mux.ServeHTTP(w, r)
	})
}
