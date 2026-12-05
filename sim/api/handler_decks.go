package api

import (
	"net/http"

	"duel-masters/game/decks"
	"duel-masters/game/match"
	"duel-masters/internal"
)

type deckCodeEncodeRequest struct {
	Name  string   `json:"name"`
	Cards []string `json:"cards"`
}

type deckCodeDecodeRequest struct {
	Code string `json:"code"`
}

func (api *API) getDeckTemplatesHandler(w http.ResponseWriter, r *http.Request) {
	etag := `"premade-` + internal.Version + `"`
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Header().Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	write(w, http.StatusOK, decks.ListPremadeDecks())
}

func (api *API) encodeDeckCodeHandler(w http.ResponseWriter, r *http.Request) {
	setNoStoreHeaders(w)
	var body deckCodeEncodeRequest
	if !decodeLobbyJSON(w, r, &body) {
		return
	}
	if err := validateLobbyDeck(body.Cards); err != nil {
		write(w, http.StatusBadRequest, Json{"message": err.Error()})
		return
	}
	code, err := decks.EncodeDeckCode(body.Name, body.Cards)
	if err != nil {
		write(w, http.StatusBadRequest, Json{"message": err.Error()})
		return
	}
	write(w, http.StatusOK, Json{"code": code})
}

func (api *API) decodeDeckCodeHandler(w http.ResponseWriter, r *http.Request) {
	setNoStoreHeaders(w)
	var body deckCodeDecodeRequest
	if !decodeLobbyJSON(w, r, &body) {
		return
	}
	decoded, err := decks.DecodeDeckCode(body.Code, func(uid string) bool {
		_, err := match.CardCtor(uid)
		return err == nil
	})
	if err != nil {
		write(w, http.StatusBadRequest, Json{"message": err.Error()})
		return
	}
	write(w, http.StatusOK, decoded)
}
