package route

import (
	"net/http"

	"github.com/ravisxcr/error-logger/internal/api"
	"github.com/ravisxcr/error-logger/internal/app"
)

func POST(w http.ResponseWriter, r *http.Request) { app.API(w, r, (*api.Handler).DeleteProjects) }
