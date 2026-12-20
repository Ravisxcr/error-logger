package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestHandler(t *testing.T) {
	h := handler(fstest.MapFS{
		"index.html":            {Data: []byte("home")},
		"project.html":          {Data: []byte("project")},
		"project/stats.html":    {Data: []byte("stats")},
		"404.html":              {Data: []byte("missing")},
		"_next/static/chunk.js": {Data: []byte("js")},
		"project/__next.project/stats/__PAGE__.txt": {Data: []byte("segment")},
	})
	for _, tc := range []struct {
		target, body string
		status       int
	}{
		{"/", "home", http.StatusOK},
		{"/project?id=1", "project", http.StatusOK},
		{"/project/stats?id=1", "stats", http.StatusOK},
		{"/_next/static/chunk.js", "js", http.StatusOK},
		{"/project/__next.project.stats.__PAGE__.txt", "segment", http.StatusOK},
		{"/nope", "missing", http.StatusNotFound},
		{"/../web.go", "missing", http.StatusNotFound},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.target, nil))
		if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.body) {
			t.Errorf("GET %s = %d %q, want %d %q", tc.target, rec.Code, rec.Body, tc.status, tc.body)
		}
	}
}
