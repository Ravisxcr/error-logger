// Package console pretty-prints captured events to a terminal as they arrive.
package console

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/ravisxcr/error-logger/internal/sentry"
	"github.com/ravisxcr/error-logger/internal/store"
)

const (
	reset  = "\x1b[0m"
	bold   = "\x1b[1m"
	dim    = "\x1b[2m"
	red    = "\x1b[31m"
	yellow = "\x1b[33m"
	blue   = "\x1b[34m"
	cyan   = "\x1b[36m"
	gray   = "\x1b[90m"
)

const maxLines = 8

func levelColor(level string) string {
	switch strings.ToLower(level) {
	case "fatal", "error":
		return red
	case "warning":
		return yellow
	case "info":
		return blue
	case "debug":
		return gray
	default:
		return cyan
	}
}

// Print writes a summary of an occurrence. First occurrences get a full block
// with stack trace and breadcrumbs; repeats get one compact "seen again" line
// so the terminal isn't flooded with duplicate stack traces.
func Print(w io.Writer, issue store.Issue, ev *sentry.Event, isNew bool) {
	ts := issue.LastSeen.Local().Format("15:04:05")
	lc := levelColor(issue.Level)
	head := fmt.Sprintf("%s[%s]%s %s%-7s%s project=%s", dim, ts, reset, lc, strings.ToUpper(issue.Level), reset, issue.ProjectID)

	if ev == nil || !isNew {
		fmt.Fprintf(w, "%s %s(%s x%d)%s %s %sid=%s%s\n", head, gray, issue.Kind, issue.Count, reset, issue.Title, gray, issue.ID, reset)
		return
	}

	if issue.Kind != "event" {
		head += " kind=" + issue.Kind
	}
	if ev.Environment != "" {
		head += " env=" + ev.Environment
	}
	if ev.Release != "" {
		head += " release=" + ev.Release
	}
	fmt.Fprintln(w, head)

	if ev.Exception != nil && len(ev.Exception.Values) > 0 {
		for _, exc := range ev.Exception.Values {
			fmt.Fprintf(w, "  %s%s%s: %s\n", bold, exc.Type, reset, exc.Value)
			if exc.Stacktrace == nil {
				continue
			}
			frames := exc.Stacktrace.Frames
			if n := len(frames) - maxLines; n > 0 {
				fmt.Fprintf(w, "    %s... %d earlier frames omitted%s\n", gray, n, reset)
				frames = frames[n:]
			}
			for _, f := range frames {
				loc := f.Filename
				if loc == "" {
					loc = f.AbsPath
				}
				fn := f.Function
				if fn == "" {
					fn = "<unknown>"
				}
				fmt.Fprintf(w, "    %sat%s %s (%s:%d)\n", gray, reset, fn, loc, f.Lineno)
			}
		}
	} else if issue.Title != "" {
		fmt.Fprintf(w, "  %s\n", issue.Title)
	}

	if ev.Breadcrumbs != nil && len(ev.Breadcrumbs.Values) > 0 {
		crumbs := ev.Breadcrumbs.Values
		label := "Breadcrumbs:"
		if n := len(crumbs) - maxLines; n > 0 {
			label = fmt.Sprintf("Breadcrumbs (%d earlier omitted):", n)
			crumbs = crumbs[n:]
		}
		fmt.Fprintf(w, "  %s%s%s\n", gray, label, reset)
		for _, b := range crumbs {
			cat := b.Category
			if cat == "" {
				cat = b.Type
			}
			fmt.Fprintf(w, "    %s%s%s %s%-7s%s %s%s%s: %s\n", dim, formatTime(b.Time()), reset,
				levelColor(b.Level), strings.ToUpper(b.Level), reset, gray, cat, reset, b.Message)
		}
	}

	if len(ev.Tags) > 0 {
		pairs := make([]string, 0, len(ev.Tags))
		for k, v := range ev.Tags {
			pairs = append(pairs, k+"="+v)
		}
		sort.Strings(pairs)
		fmt.Fprintf(w, "  %stags: %s%s\n", gray, strings.Join(pairs, " "), reset)
	}
	fmt.Fprintf(w, "  %sid=%s%s\n", gray, issue.ID, reset)
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return "--:--:--.---"
	}
	return t.Local().Format("15:04:05.000")
}
