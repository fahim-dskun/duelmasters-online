package api

import (
	"duel-masters/internal"
	"net/http"
)

func (api *API) getCardsHandler(w http.ResponseWriter, r *http.Request) {
	etag := `"cards-` + internal.Version + `"`
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Header().Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	write(w, http.StatusOK, GetCache())
}
