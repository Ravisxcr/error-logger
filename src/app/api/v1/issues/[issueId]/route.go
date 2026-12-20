package route

import (
	"net/http"

	"github.com/ravisxcr/error-logger/internal/api"
	"github.com/ravisxcr/error-logger/internal/app"
)

func GET(w http.ResponseWriter, r *http.Request) { app.API(w, r, (*api.Handler).Issue) }

func PUT(w http.ResponseWriter, r *http.Request) { app.API(w, r, (*api.Handler).UpdateIssue) }
