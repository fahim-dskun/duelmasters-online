package api

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/sirupsen/logrus"
)

// webAssets contains the production React build. `scripts/build.ps1` replaces
// the contents of webdist with the real Vite output before `go build`, so a
// distributed binary is a single self-contained executable. In a fresh
// checkout webdist only holds .gitkeep, and the server reports that the UI has
// not been built yet.
//
//go:embed all:webdist
var webAssets embed.FS

func (api *API) webHandler() http.HandlerFunc {
	sub, err := fs.Sub(webAssets, "webdist")
	if err != nil {
		logrus.Errorf("Could not open embedded web assets: %v", err)
		return func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "The web interface is unavailable.", http.StatusInternalServerError)
		}
	}

	files := http.FileServer(http.FS(sub))

	return func(w http.ResponseWriter, r *http.Request) {
		requested := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if requested == "" || requested == "." {
			requested = "index.html"
		}

		info, statErr := fs.Stat(sub, requested)
		if statErr == nil && !info.IsDir() {
			if strings.HasSuffix(requested, ".html") {
				w.Header().Set("Cache-Control", "no-cache")
			} else if strings.HasPrefix(requested, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				w.Header().Set("Cache-Control", "public, max-age=86400")
			}
			files.ServeHTTP(w, r)
			return
		}

		// Unknown non-API paths belong to the single-page app. The API and
		// websocket routes are registered as more specific patterns and never
		// reach this fallback.
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/ws/") || strings.HasPrefix(r.URL.Path, "/assets/") || strings.HasPrefix(r.URL.Path, "/card-images/") {
			http.NotFound(w, r)
			return
		}

		index, readErr := fs.ReadFile(sub, "index.html")
		if readErr != nil {
			http.Error(w, "The web interface has not been built yet.", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(index)
	}
}

// hasRealWebBuild reports whether an index.html was embedded. A fresh checkout
// contains only webdist/.gitkeep, so the startup log can tell the operator to
// run the build script instead of silently serving a stub.
func hasRealWebBuild() bool {
	_, err := fs.Stat(webAssets, "webdist/index.html")
	return err == nil
}
