// Package web serves the dashboard: the Next.js static export embedded in the
// executable. `task build` copies out/ into dist/ before compiling.
package web

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed all:dist
var dist embed.FS

// Handler serves the embedded dashboard.
func Handler() http.Handler {
	files, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	return handler(files)
}

func handler(files fs.FS) http.Handler {
	isFile := func(name string) bool {
		info, err := fs.Stat(files, name)
		return err == nil && !info.IsDir()
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if !isFile(name) && isFile(nestedSegment(name)) {
			name = nestedSegment(name)
		}
		switch {
		case name == "":
			name = "index.html"
		case isFile(name):
		case isFile(name + ".html"): // /project -> project.html
			name += ".html"
		default:
			notFound(w, files)
			return
		}
		if strings.HasPrefix(name, "_next/static/") {
			// Content-hashed file names never change.
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		http.ServeFileFS(w, r, files, name)
	})
}

// nestedSegment maps the name the Next.js router prefetches,
// "dir/__next.a.__PAGE__.txt", to "dir/__next.a/__PAGE__.txt", which is how some
// exports (seen on Windows) lay the file out.
func nestedSegment(name string) string {
	dir, base := path.Split(name)
	rest, ok := strings.CutPrefix(base, "__next.")
	rest, isTxt := strings.CutSuffix(rest, ".txt")
	if !ok || !isTxt {
		return name
	}
	return dir + "__next." + strings.ReplaceAll(rest, ".", "/") + ".txt"
}

func notFound(w http.ResponseWriter, files fs.FS) {
	page, err := fs.ReadFile(files, "404.html")
	if err != nil {
		http.Error(w, "dashboard not built: run `task build`", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write(page)
}
