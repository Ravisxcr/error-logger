package route

import (
	"net/http"

	"github.com/ravisxcr/error-logger/internal/app"
	"github.com/ravisxcr/error-logger/internal/ingest"
)

func POST(w http.ResponseWriter, r *http.Request) { app.Ingest(w, r, (*ingest.Handler).UserFeedback) }

func OPTIONS(w http.ResponseWriter, r *http.Request) { app.Ingest(w, r, (*ingest.Handler).Options) }
