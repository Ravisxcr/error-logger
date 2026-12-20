// Package app wires configuration and shared state for the Go route handlers.
//
// Next.js compiles every route.go into one executable in production but runs
// each route as its own process in development, so everything here is built
// lazily, once per process, from environment variables.
package app

import (
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"

	"github.com/ravisxcr/error-logger/internal/api"
	"github.com/ravisxcr/error-logger/internal/console"
	"github.com/ravisxcr/error-logger/internal/ingest"
	"github.com/ravisxcr/error-logger/internal/sentry"
	"github.com/ravisxcr/error-logger/internal/store"
)

// Version is reported by /api/v1/meta.
const Version = "2.0.0"

// Config is read from the environment (ERROR_LOGGER_-prefixed names win).
type Config struct {
	DataDir           string
	MaxIssues         int
	MaxEventsPerIssue int
	DisableDelete     bool
	DisableConsoleLog bool
}

func LoadConfig() Config {
	return Config{
		DataDir:           envString("DATA_DIR", "data"),
		MaxIssues:         envInt("CAPACITY", 1000),
		MaxEventsPerIssue: envInt("EVENTS_PER_ISSUE", 100),
		DisableDelete:     envBool("DISABLE_DELETE", false),
		DisableConsoleLog: envBool("DISABLE_CONSOLE_LOG", false),
	}
}

var logger = slog.New(slog.NewTextHandler(os.Stderr, nil))

var state = sync.OnceValues(func() (*deps, error) {
	cfg := LoadConfig()
	dir, _ := filepath.Abs(cfg.DataDir)
	st, err := store.Open(dir, store.Options{MaxIssues: cfg.MaxIssues, MaxEventsPerIssue: cfg.MaxEventsPerIssue})
	if err != nil {
		logger.Error("open store", "dir", dir, "err", err)
		return nil, err
	}
	d := &deps{
		ingest: &ingest.Handler{Store: st, Logger: logger},
		api:    &api.Handler{Store: st, Logger: logger, DisableDelete: cfg.DisableDelete, Version: Version},
	}
	if !cfg.DisableConsoleLog {
		var mu sync.Mutex
		d.ingest.Print = func(issue store.Issue, ev *sentry.Event, isNew bool) {
			mu.Lock()
			defer mu.Unlock()
			console.Print(os.Stdout, issue, ev, isNew)
		}
	}
	return d, nil
})

type deps struct {
	ingest *ingest.Handler
	api    *api.Handler
}

// Ingest runs fn with the ingest handler, or answers 503 if storage is unavailable.
func Ingest(w http.ResponseWriter, r *http.Request, fn func(*ingest.Handler, http.ResponseWriter, *http.Request)) {
	d, err := state()
	if err != nil {
		http.Error(w, "storage unavailable", http.StatusServiceUnavailable)
		return
	}
	fn(d.ingest, w, r)
}

// API runs fn with the dashboard API handler, or answers 503 if storage is unavailable.
func API(w http.ResponseWriter, r *http.Request, fn func(*api.Handler, http.ResponseWriter, *http.Request)) {
	d, err := state()
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"error":"storage unavailable"}`))
		return
	}
	fn(d.api, w, r)
}

func lookup(name string) string {
	if v := os.Getenv("ERROR_LOGGER_" + name); v != "" {
		return v
	}
	return os.Getenv(name)
}

func envString(name, fallback string) string {
	if v := lookup(name); v != "" {
		return v
	}
	return fallback
}

func envInt(name string, fallback int) int {
	if i, err := strconv.Atoi(lookup(name)); err == nil {
		return i
	}
	return fallback
}

func envBool(name string, fallback bool) bool {
	if b, err := strconv.ParseBool(lookup(name)); err == nil {
		return b
	}
	return fallback
}
