// Command server is error-logger in a single executable: the Sentry-compatible
// ingest endpoints, the dashboard API and the embedded dashboard.
package main

import (
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ravisxcr/error-logger/internal/app"
	"github.com/ravisxcr/error-logger/internal/web"
)

// listenAddr reads ERROR_LOGGER_ADDR / ADDR, then ERROR_LOGGER_PORT / PORT.
func listenAddr() string {
	env := func(name string) string {
		if v := os.Getenv("ERROR_LOGGER_" + name); v != "" {
			return v
		}
		return os.Getenv(name)
	}
	if addr := env("ADDR"); addr != "" {
		return addr
	}
	if port := env("PORT"); port != "" {
		return ":" + strings.TrimPrefix(port, ":")
	}
	return ":9000"
}

func main() {
	ln, err := net.Listen("tcp", listenAddr())
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("error-logger %s listening on http://localhost:%d", app.Version, ln.Addr().(*net.TCPAddr).Port)

	server := &http.Server{Handler: app.Handler(web.Handler()), ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(server.Serve(ln))
}
