package api

import (
	"errors"
	"net/http"
	"strings"

	"duel-masters/db"
	"duel-masters/game/match"
)

type accountDeckRequest struct {
	Name     string   `json:"name"`
	Cards    []string `json:"cards"`
	Activate bool     `json:"activate"`
}

type migrateLocalRequest struct {
	Decks []struct {
		Name  string   `json:"name"`
		Cards []string `json:"cards"`
	} `json:"decks"`
	DisplayName      string   `json:"displayName"`
	Avatar           string   `json:"avatar"`
	CompletedLessons []string `json:"completedLessons"`
}

type tutorialProgressRequest struct {
	LessonID  string `json:"lessonId"`
	Completed bool   `json:"completed"`
}

func normalizeDeckTitle(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "My Deck", nil
	}
	if hasControlChars(trimmed) {
		return "", errors.New("deck name contains invalid characters")
	}
	if len(trimmed) > 50 {
		trimmed = trimmed[:50]
	}
	return trimmed, nil
}

func validateSavedDeckCards(cards []string) error {
	if len(cards) > roomDeckSize {
		return errors.New("a deck cannot contain more than 40 cards")
	}
	copies := make(map[string]int, len(cards))
	for _, raw := range cards {
		id := strings.TrimSpace(raw)
		if id == "" {
			return errors.New("deck contains an empty card id")
		}
		if _, err := match.CardCtor(id); err != nil {
			return errors.New("deck contains an unknown card")
		}
		copies[id]++
		if copies[id] > maxCopiesPerCard {
			return errors.New("a deck can contain at most 4 copies of a card")
		}
	}
	return nil
}

func (api *API) listAccountDecksHandler(w http.ResponseWriter, r *http.Request) {
	setNoStoreHeaders(w)
	_, user, ok := api.requireAuth(w, r, false)
	if !ok {
		return
	}
	decksList, activeID, err := api.store.ListDecks(r.Context(), user.ID)
	if err != nil {
		write(w, http.StatusInternalServerError, Json{"message": "Could not load saved decks"})
		return
	}
	write(w, http.StatusOK, Json{
		"decks":        decksList,
		"activeDeckId": activeID,
		"maxDecks":     api.cfg.MaxSavedDecks,
	})
}

func (api *API) createAccountDeckHandler(w http.ResponseWriter, r *http.Request) {
	setNoStoreHeaders(w)
	_, user, ok := api.requireAuth(w, r, true)
	if !ok {
		return
	}
	var body accountDeckRequest
	if !decodeLobbyJSON(w, r, &body) {
		return
	}
	name, err := normalizeDeckTitle(body.Name)
	if err != nil {
		write(w, http.StatusBadRequest, Json{"message": err.Error()})
		return
	}
	if err := validateSavedDeckCards(body.Cards); err != nil {
		write(w, http.StatusBadRequest, Json{"message": err.Error()})
		return
	}
	created, err := api.store.CreateDeck(r.Context(), user.ID, name, body.Cards, api.cfg.MaxSavedDecks, body.Activate)
	if err != nil {
		if errors.Is(err, db.ErrDeckLimitReached) {
			write(w, http.StatusConflict, Json{"message": "Maximum saved deck limit reached"})
			return
		}
		write(w, http.StatusInternalServerError, Json{"message": "Could not save deck"})
		return
	}
	write(w, http.StatusCreated, Json{"deck": created})
}

func (api *API) updateAccountDeckHandler(w http.ResponseWriter, r *http.Request) {
	setNoStoreHeaders(w)
	_, user, ok := api.requireAuth(w, r, true)
	if !ok {
		return
	}
	deckID := strings.TrimSpace(r.PathValue("id"))
	if deckID == "" {
		write(w, http.StatusBadRequest, Json{"message": "Missing deck ID"})
		return
	}
	var body accountDeckRequest
	if !decodeLobbyJSON(w, r, &body) {
		return
	}
	name, err := normalizeDeckTitle(body.Name)
	if err != nil {
		write(w, http.StatusBadRequest, Json{"message": err.Error()})
		return
	}
	if err := validateSavedDeckCards(body.Cards); err != nil {
		write(w, http.StatusBadRequest, Json{"message": err.Error()})
		return
	}
	updated, err := api.store.UpdateDeck(r.Context(), user.ID, deckID, name, body.Cards)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			write(w, http.StatusNotFound, Json{"message": "Deck not found"})
			return
		}
		write(w, http.StatusInternalServerError, Json{"message": "Could not update deck"})
		return
	}
	if body.Activate {
		_ = api.store.SetActiveDeck(r.Context(), user.ID, deckID)
	}
	write(w, http.StatusOK, Json{"deck": updated})
}

func (api *API) deleteAccountDeckHandler(w http.ResponseWriter, r *http.Request) {
	setNoStoreHeaders(w)
	_, user, ok := api.requireAuth(w, r, true)
	if !ok {
		return
	}
	deckID := strings.TrimSpace(r.PathValue("id"))
	if err := api.store.DeleteDeck(r.Context(), user.ID, deckID); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			write(w, http.StatusNotFound, Json{"message": "Deck not found"})
			return
		}
		write(w, http.StatusInternalServerError, Json{"message": "Could not delete deck"})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (api *API) activateAccountDeckHandler(w http.ResponseWriter, r *http.Request) {
	setNoStoreHeaders(w)
	_, user, ok := api.requireAuth(w, r, true)
	if !ok {
		return
	}
	deckID := strings.TrimSpace(r.PathValue("id"))
	if err := api.store.SetActiveDeck(r.Context(), user.ID, deckID); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			write(w, http.StatusNotFound, Json{"message": "Deck not found"})
			return
		}
		write(w, http.StatusInternalServerError, Json{"message": "Could not activate deck"})
		return
	}
	write(w, http.StatusOK, Json{"activeDeckId": deckID})
}

func (api *API) migrateLocalAccountDataHandler(w http.ResponseWriter, r *http.Request) {
	setNoStoreHeaders(w)
	_, user, ok := api.requireAuth(w, r, true)
	if !ok {
		return
	}
	var body migrateLocalRequest
	if !decodeLobbyJSON(w, r, &body) {
		return
	}
	var validDecks []db.SavedDeck
	for _, d := range body.Decks {
		name, err := normalizeDeckTitle(d.Name)
		if err != nil {
			continue
		}
		if err := validateSavedDeckCards(d.Cards); err != nil || len(d.Cards) == 0 {
			continue
		}
		validDecks = append(validDecks, db.SavedDeck{
			Name:  name,
			Cards: d.Cards,
		})
	}
	displayName := ""
	if strings.TrimSpace(body.DisplayName) != "" {
		if dn, err := normalizeDisplayName(body.DisplayName); err == nil {
			displayName = dn
		}
	}
	avatarID := ""
	if strings.TrimSpace(body.Avatar) != "" {
		avatarID = normalizeAvatar(body.Avatar)
	}
	var lessons []string
	for _, l := range body.CompletedLessons {
		trimmed := strings.TrimSpace(l)
		if trimmed != "" && len(trimmed) <= 48 && !hasControlChars(trimmed) {
			lessons = append(lessons, trimmed)
		}
	}

	res, err := api.store.MigrateLocalData(r.Context(), user.ID, db.LocalMigrationInput{
		Decks:            validDecks,
		DisplayName:      displayName,
		AvatarID:         avatarID,
		CompletedLessons: lessons,
		MaxDecks:         api.cfg.MaxSavedDecks,
	})
	if err != nil {
		write(w, http.StatusInternalServerError, Json{"message": "Could not migrate local data"})
		return
	}
	write(w, http.StatusOK, res)
}

func (api *API) getAccountTutorialHandler(w http.ResponseWriter, r *http.Request) {
	setNoStoreHeaders(w)
	_, user, ok := api.requireAuth(w, r, false)
	if !ok {
		return
	}
	progress, err := api.store.ListTutorialProgress(r.Context(), user.ID)
	if err != nil {
		write(w, http.StatusInternalServerError, Json{"message": "Could not load tutorial progress"})
		return
	}
	write(w, http.StatusOK, Json{"lessons": progress})
}

func (api *API) setAccountTutorialHandler(w http.ResponseWriter, r *http.Request) {
	setNoStoreHeaders(w)
	_, user, ok := api.requireAuth(w, r, true)
	if !ok {
		return
	}
	var body tutorialProgressRequest
	if !decodeLobbyJSON(w, r, &body) {
		return
	}
	lessonID := strings.TrimSpace(body.LessonID)
	if lessonID == "" || len(lessonID) > 48 || hasControlChars(lessonID) {
		write(w, http.StatusBadRequest, Json{"message": "Invalid lesson identifier"})
		return
	}
	if err := api.store.SetTutorialLesson(r.Context(), user.ID, lessonID, body.Completed); err != nil {
		write(w, http.StatusInternalServerError, Json{"message": "Could not save tutorial progress"})
		return
	}
	write(w, http.StatusOK, Json{"lessonId": lessonID, "completed": body.Completed})
}

func (api *API) getAccountHistoryHandler(w http.ResponseWriter, r *http.Request) {
	setNoStoreHeaders(w)
	_, user, ok := api.requireAuth(w, r, false)
	if !ok {
		return
	}
	history, stats, err := api.store.GetMatchHistoryAndStats(r.Context(), user.ID, api.cfg.MaxMatchHistory)
	if err != nil {
		write(w, http.StatusInternalServerError, Json{"message": "Could not load match history"})
		return
	}
	write(w, http.StatusOK, Json{
		"history": history,
		"stats":   stats,
	})
}

func (api *API) clearAccountHistoryHandler(w http.ResponseWriter, r *http.Request) {
	setNoStoreHeaders(w)
	_, user, ok := api.requireAuth(w, r, true)
	if !ok {
		return
	}
	if err := api.store.ClearPersonalMatchHistory(r.Context(), user.ID); err != nil {
		write(w, http.StatusInternalServerError, Json{"message": "Could not clear match history"})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
