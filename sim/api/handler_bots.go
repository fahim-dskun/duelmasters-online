package api

import (
	"context"
	"duel-masters/db"
	"duel-masters/game/decks"
	"duel-masters/game/match"
	"fmt"
	"math/rand"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sirupsen/logrus"
)

type addBotRequest struct {
	Seat       *int   `json:"seat"`
	Difficulty string `json:"difficulty"`
	DeckID     string `json:"deckId"`
	Name       string `json:"name"`
}

type moveBotRequest struct {
	FromSeat int `json:"fromSeat"`
	ToSeat   int `json:"toSeat"`
}

type kickMemberRequest struct {
	Seat     *int   `json:"seat"`
	Username string `json:"username"`
	Role     string `json:"role"`
}

func normalizeBotDifficulty(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "beginner":
		return "beginner"
	default:
		return "default"
	}
}

func resolveBotDeck(difficulty, requestedDeckID string) (decks.PremadeDeck, error) {
	id := strings.TrimSpace(requestedDeckID)
	if id == "" || strings.EqualFold(id, "random") {
		rng := rand.New(rand.NewSource(time.Now().UnixNano()))
		return decks.RandomPremadeDeckForDifficulty(difficulty, rng), nil
	}
	deck, ok := decks.GetPremadeDeck(id)
	if !ok {
		return decks.PremadeDeck{}, fmt.Errorf("unknown pre-made deck %q", requestedDeckID)
	}
	return deck, nil
}

func makeUniqueBotNameLocked(room *lobbyRoom, preferred, difficulty string) string {
	base := strings.TrimSpace(preferred)
	if base == "" {
		if difficulty == "beginner" {
			base = "Duel Bot (Beginner)"
		} else {
			base = "Duel Bot"
		}
	}
	if len(base) > 20 {
		base = base[:20]
	}
	if !nameInRoom(room, base, "") {
		return base
	}
	for n := 2; n <= 9; n++ {
		cand := fmt.Sprintf("%s #%d", base, n)
		if !nameInRoom(room, cand, "") {
			return cand
		}
	}
	return "Bot-" + randomID()[:4]
}

func (api *API) addBotToRoomLocked(room *lobbyRoom, targetSeatIdx int, difficulty, deckID, customName string, now time.Time) (*lobbySeat, int, error) {
	diff := normalizeBotDifficulty(difficulty)
	deck, err := resolveBotDeck(diff, deckID)
	if err != nil {
		return nil, http.StatusBadRequest, err
	}

	seatIndex := -1
	if targetSeatIdx >= 0 {
		if targetSeatIdx >= room.maxPlayers() {
			return nil, http.StatusBadRequest, fmt.Errorf("invalid seat number for %s room", room.Mode)
		}
		if room.Seats[targetSeatIdx] != nil {
			return nil, http.StatusConflict, fmt.Errorf("seat %d is already occupied", targetSeatIdx+1)
		}
		seatIndex = targetSeatIdx
	} else {
		// Prefer filling opponent side first (seat 2 in 1v1, seat 3/4 then 2 in 2v2).
		order := []int{1, 0}
		if room.Mode == roomMode2v2 {
			order = []int{2, 3, 1, 0}
		}
		for _, idx := range order {
			if idx < room.maxPlayers() && room.Seats[idx] == nil {
				seatIndex = idx
				break
			}
		}
		if seatIndex < 0 {
			return nil, http.StatusConflict, fmt.Errorf("no open seat available for a bot")
		}
	}

	botSeat := &lobbySeat{
		UID:           "bot-" + randomID(),
		Username:      makeUniqueBotNameLocked(room, customName, diff),
		Avatar:        "duel-bot",
		Deck:          cloneDeck(deck.Cards),
		DeckName:      deck.Name,
		Ready:         true,
		IsBot:         true,
		BotDifficulty: diff,
		BotDeckID:     deck.ID,
		JoinedAt:      now,
	}
	room.Seats[seatIndex] = botSeat
	return botSeat, 0, nil
}

func (api *API) botsEnabled() bool {
	return api.cfg.MaxActiveBots > 0 && api.cfg.MaxConcurrentBotMatches > 0
}

func (api *API) optionalAuthenticatedUser(r *http.Request) (*db.User, bool) {
	if !api.cfg.AuthEnabled || api.store == nil {
		return nil, false
	}
	_, user, err := api.currentAuthSession(r)
	if err != nil || user == nil {
		return nil, false
	}
	return user, true
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func (api *API) addBotHandler(w http.ResponseWriter, r *http.Request) {
	if !api.botsEnabled() {
		write(w, http.StatusServiceUnavailable, Json{"message": "Bot players are currently disabled"})
		return
	}
	roomID := strings.TrimSpace(r.PathValue("id"))
	session, ok := api.requireRoomSession(w, r, roomID)
	if !ok {
		return
	}
	var body addBotRequest
	if r.ContentLength != 0 {
		if !decodeLobbyJSON(w, r, &body) {
			return
		}
	}

	now := time.Now()
	api.lobby.mu.Lock()
	defer api.lobby.mu.Unlock()

	api.lobby.pruneLocked(now)
	room := api.lobby.rooms[roomID]
	if room == nil {
		write(w, http.StatusNotFound, Json{"message": "That room no longer exists"})
		return
	}
	if room.HostID != session.ID {
		write(w, http.StatusForbidden, Json{"message": "Only the host can add bots"})
		return
	}
	if room.Started {
		write(w, http.StatusConflict, Json{"message": "Bots can only be added between matches"})
		return
	}
	if api.lobby.totalActiveBotsLocked() >= api.cfg.MaxActiveBots {
		write(w, http.StatusServiceUnavailable, Json{"message": "Server bot capacity reached; try again shortly"})
		return
	}

	requestedIdx := -1
	if body.Seat != nil {
		requestedIdx = *body.Seat - 1
		if requestedIdx < 0 {
			write(w, http.StatusBadRequest, Json{"message": "Invalid seat number"})
			return
		}
	}
	if _, status, err := api.lobby.addBotToRoomLocked(room, requestedIdx, body.Difficulty, body.DeckID, body.Name, now); err != nil {
		write(w, status, Json{"message": err.Error()})
		return
	}
	api.lobby.touchRoomLocked(room, now)
	write(w, http.StatusOK, api.lobby.viewLocked(room, session.ID))
}

func (l *Lobby) addBotToRoomLocked(room *lobbyRoom, targetSeatIdx int, difficulty, deckID, customName string, now time.Time) (*lobbySeat, int, error) {
	diff := normalizeBotDifficulty(difficulty)
	deck, err := resolveBotDeck(diff, deckID)
	if err != nil {
		return nil, http.StatusBadRequest, err
	}

	seatIndex := -1
	if targetSeatIdx >= 0 {
		if targetSeatIdx >= room.maxPlayers() {
			return nil, http.StatusBadRequest, fmt.Errorf("invalid seat number for %s room", room.Mode)
		}
		if room.Seats[targetSeatIdx] != nil {
			return nil, http.StatusConflict, fmt.Errorf("seat %d is already occupied", targetSeatIdx+1)
		}
		seatIndex = targetSeatIdx
	} else {
		order := []int{1, 0}
		if room.Mode == roomMode2v2 {
			order = []int{2, 3, 1, 0}
		}
		for _, idx := range order {
			if idx < room.maxPlayers() && room.Seats[idx] == nil {
				seatIndex = idx
				break
			}
		}
		if seatIndex < 0 {
			return nil, http.StatusConflict, fmt.Errorf("no open seat available for a bot")
		}
	}

	botSeat := &lobbySeat{
		UID:           "bot-" + randomID(),
		Username:      makeUniqueBotNameLocked(room, customName, diff),
		Avatar:        "duel-bot",
		Deck:          cloneDeck(deck.Cards),
		DeckName:      deck.Name,
		Ready:         true,
		IsBot:         true,
		BotDifficulty: diff,
		BotDeckID:     deck.ID,
		JoinedAt:      now,
	}
	room.Seats[seatIndex] = botSeat
	return botSeat, 0, nil
}

func (api *API) updateBotHandler(w http.ResponseWriter, r *http.Request) {
	roomID := strings.TrimSpace(r.PathValue("id"))
	session, ok := api.requireRoomSession(w, r, roomID)
	if !ok {
		return
	}
	seatNum, err := strconv.Atoi(strings.TrimSpace(r.PathValue("seat")))
	if err != nil || seatNum < 1 || seatNum > 4 {
		write(w, http.StatusBadRequest, Json{"message": "Invalid seat number"})
		return
	}
	var body addBotRequest
	if !decodeLobbyJSON(w, r, &body) {
		return
	}

	now := time.Now()
	api.lobby.mu.Lock()
	defer api.lobby.mu.Unlock()

	api.lobby.pruneLocked(now)
	room := api.lobby.rooms[roomID]
	if room == nil {
		write(w, http.StatusNotFound, Json{"message": "That room no longer exists"})
		return
	}
	if room.HostID != session.ID {
		write(w, http.StatusForbidden, Json{"message": "Only the host can update bots"})
		return
	}
	if room.Started {
		write(w, http.StatusConflict, Json{"message": "Bots cannot be edited during a match"})
		return
	}
	idx := seatNum - 1
	if idx >= room.maxPlayers() || room.Seats[idx] == nil || !room.Seats[idx].IsBot {
		write(w, http.StatusNotFound, Json{"message": "No bot seated in that slot"})
		return
	}

	botSeat := room.Seats[idx]
	if strings.TrimSpace(body.Difficulty) != "" {
		botSeat.BotDifficulty = normalizeBotDifficulty(body.Difficulty)
		if strings.TrimSpace(body.Name) == "" {
			if botSeat.BotDifficulty == "beginner" {
				botSeat.Username = makeUniqueBotNameLocked(room, "Duel Bot (Beginner)", botSeat.BotDifficulty)
			} else {
				botSeat.Username = makeUniqueBotNameLocked(room, "Duel Bot", botSeat.BotDifficulty)
			}
		}
	}
	if strings.TrimSpace(body.DeckID) != "" {
		deck, err := resolveBotDeck(botSeat.BotDifficulty, body.DeckID)
		if err != nil {
			write(w, http.StatusBadRequest, Json{"message": err.Error()})
			return
		}
		botSeat.Deck = cloneDeck(deck.Cards)
		botSeat.DeckName = deck.Name
		botSeat.BotDeckID = deck.ID
	}
	if strings.TrimSpace(body.Name) != "" {
		botSeat.Username = makeUniqueBotNameLocked(room, body.Name, botSeat.BotDifficulty)
	}
	botSeat.Ready = len(botSeat.Deck) == roomDeckSize
	api.lobby.touchRoomLocked(room, now)
	write(w, http.StatusOK, api.lobby.viewLocked(room, session.ID))
}

func (api *API) moveBotHandler(w http.ResponseWriter, r *http.Request) {
	roomID := strings.TrimSpace(r.PathValue("id"))
	session, ok := api.requireRoomSession(w, r, roomID)
	if !ok {
		return
	}
	var body moveBotRequest
	if !decodeLobbyJSON(w, r, &body) {
		return
	}

	now := time.Now()
	api.lobby.mu.Lock()
	defer api.lobby.mu.Unlock()

	api.lobby.pruneLocked(now)
	room := api.lobby.rooms[roomID]
	if room == nil {
		write(w, http.StatusNotFound, Json{"message": "That room no longer exists"})
		return
	}
	if room.HostID != session.ID {
		write(w, http.StatusForbidden, Json{"message": "Only the host can arrange bots"})
		return
	}
	if room.Started {
		write(w, http.StatusConflict, Json{"message": "Seats cannot be changed during a match"})
		return
	}
	maxP := room.maxPlayers()
	fromIdx, toIdx := body.FromSeat-1, body.ToSeat-1
	if fromIdx < 0 || fromIdx >= maxP || toIdx < 0 || toIdx >= maxP || fromIdx == toIdx {
		write(w, http.StatusBadRequest, Json{"message": "Invalid seat numbers"})
		return
	}
	if room.Seats[fromIdx] == nil || !room.Seats[fromIdx].IsBot {
		write(w, http.StatusBadRequest, Json{"message": "Source seat does not contain a bot"})
		return
	}
	room.Seats[fromIdx], room.Seats[toIdx] = room.Seats[toIdx], room.Seats[fromIdx]
	api.lobby.touchRoomLocked(room, now)
	write(w, http.StatusOK, api.lobby.viewLocked(room, session.ID))
}

func (api *API) removeBotHandler(w http.ResponseWriter, r *http.Request) {
	roomID := strings.TrimSpace(r.PathValue("id"))
	session, ok := api.requireRoomSession(w, r, roomID)
	if !ok {
		return
	}
	seatNum, err := strconv.Atoi(strings.TrimSpace(r.PathValue("seat")))
	if err != nil || seatNum < 1 || seatNum > 4 {
		write(w, http.StatusBadRequest, Json{"message": "Invalid seat number"})
		return
	}

	now := time.Now()
	api.lobby.mu.Lock()
	defer api.lobby.mu.Unlock()

	api.lobby.pruneLocked(now)
	room := api.lobby.rooms[roomID]
	if room == nil {
		write(w, http.StatusNotFound, Json{"message": "That room no longer exists"})
		return
	}
	if room.HostID != session.ID {
		write(w, http.StatusForbidden, Json{"message": "Only the host can remove bots"})
		return
	}
	if room.Started {
		write(w, http.StatusConflict, Json{"message": "Bots cannot be removed during an active match"})
		return
	}
	idx := seatNum - 1
	if idx >= room.maxPlayers() || room.Seats[idx] == nil || !room.Seats[idx].IsBot {
		write(w, http.StatusNotFound, Json{"message": "No bot seated in that slot"})
		return
	}
	room.Seats[idx] = nil
	api.lobby.touchRoomLocked(room, now)
	write(w, http.StatusOK, api.lobby.viewLocked(room, session.ID))
}

func (api *API) kickMemberHandler(w http.ResponseWriter, r *http.Request) {
	roomID := strings.TrimSpace(r.PathValue("id"))
	session, ok := api.requireRoomSession(w, r, roomID)
	if !ok {
		return
	}
	var body kickMemberRequest
	if !decodeLobbyJSON(w, r, &body) {
		return
	}

	now := time.Now()
	api.lobby.mu.Lock()

	api.lobby.pruneLocked(now)
	room := api.lobby.rooms[roomID]
	if room == nil {
		api.lobby.mu.Unlock()
		write(w, http.StatusNotFound, Json{"message": "That room no longer exists"})
		return
	}
	if room.HostID != session.ID {
		api.lobby.mu.Unlock()
		write(w, http.StatusForbidden, Json{"message": "Only the host can remove participants"})
		return
	}

	role := strings.ToLower(strings.TrimSpace(body.Role))
	if role == "spectator" || (body.Seat == nil && strings.TrimSpace(body.Username) != "") {
		specIdx := findSpectatorByName(room, strings.TrimSpace(body.Username))
		if specIdx < 0 {
			api.lobby.mu.Unlock()
			write(w, http.StatusNotFound, Json{"message": "Spectator not found in this room"})
			return
		}
		spec := room.Spectators[specIdx]
		if spec.UID == session.ID {
			api.lobby.mu.Unlock()
			write(w, http.StatusBadRequest, Json{"message": "Host cannot kick themselves"})
			return
		}
		room.Spectators = append(room.Spectators[:specIdx], room.Spectators[specIdx+1:]...)
		if room.KickedNotices == nil {
			room.KickedNotices = make(map[string]string)
		}
		room.KickedNotices[spec.UID] = "You were removed from this room by the host."
		if spec.AccountID != "" {
			if room.RevokedAccounts == nil {
				room.RevokedAccounts = make(map[string]time.Time)
			}
			room.RevokedAccounts[spec.AccountID] = now
		}
		matchID := room.MatchID
		started := room.Started
		specUID := spec.UID
		api.lobby.touchRoomLocked(room, now)
		view := api.lobby.viewLocked(room, session.ID)
		api.lobby.mu.Unlock()

		if started && matchID != "" {
			if m, found := api.matchSystem.Matches.Find(matchID); found {
				m.KickSpectator(specUID)
			}
		}
		write(w, http.StatusOK, view)
		return
	}

	if room.Started {
		api.lobby.mu.Unlock()
		write(w, http.StatusConflict, Json{"message": "Active match players cannot be kicked once a duel has started"})
		return
	}
	if body.Seat == nil {
		api.lobby.mu.Unlock()
		write(w, http.StatusBadRequest, Json{"message": "Target seat or spectator username is required"})
		return
	}
	idx := *body.Seat - 1
	if idx < 0 || idx >= room.maxPlayers() || room.Seats[idx] == nil {
		api.lobby.mu.Unlock()
		write(w, http.StatusNotFound, Json{"message": "That seat is empty"})
		return
	}
	target := room.Seats[idx]
	if target.UID == session.ID {
		api.lobby.mu.Unlock()
		write(w, http.StatusBadRequest, Json{"message": "Host cannot kick themselves"})
		return
	}
	if target.IsBot {
		api.lobby.mu.Unlock()
		write(w, http.StatusBadRequest, Json{"message": "Use the remove bot action to remove AI bots"})
		return
	}
	room.Seats[idx] = nil
	clearPendingSwapForUID(room, target.UID)
	if room.KickedNotices == nil {
		room.KickedNotices = make(map[string]string)
	}
	room.KickedNotices[target.UID] = "You were removed from this room by the host."
	if target.AccountID != "" {
		if room.RevokedAccounts == nil {
			room.RevokedAccounts = make(map[string]time.Time)
		}
		room.RevokedAccounts[target.AccountID] = now
	}
	api.lobby.touchRoomLocked(room, now)
	view := api.lobby.viewLocked(room, session.ID)
	api.lobby.mu.Unlock()

	write(w, http.StatusOK, view)
}

func (api *API) botDelayRange() (int, int) {
	if api.botDelayMinMsOverride != nil && api.botDelayMaxMsOverride != nil {
		return *api.botDelayMinMsOverride, *api.botDelayMaxMsOverride
	}
	return 650, 1250
}

func (api *API) handleMatchResult(record match.MatchResultRecord) {
	if api == nil || api.store == nil || record.Category == "tutorial" {
		return
	}
	hasAccount := false
	for _, p := range record.Participants {
		if p.AccountID != "" {
			hasAccount = true
			break
		}
	}
	if !hasAccount {
		return
	}

	parts := make([]db.MatchParticipantRecord, 0, len(record.Participants))
	for _, p := range record.Participants {
		parts = append(parts, db.MatchParticipantRecord{
			ParticipantUID: p.ParticipantUID,
			AccountID:      p.AccountID,
			Seat:           p.Seat,
			Team:           p.Team,
			Username:       p.Username,
			AvatarID:       p.AvatarID,
			IsBot:          p.IsBot,
			BotDifficulty:  p.BotDifficulty,
			DeckName:       p.DeckName,
			PersonalResult: p.PersonalResult,
			Eliminated:     p.Eliminated,
		})
	}
	mr := db.MatchHistoryRecord{
		MatchID:         record.MatchID,
		Format:          record.Format,
		Category:        record.Category,
		OutcomeType:     record.OutcomeType,
		WinnerTeam:      record.WinnerTeam,
		Turns:           record.Turns,
		DurationSeconds: record.DurationSeconds,
		StartedAt:       record.StartedAt,
		EndedAt:         record.EndedAt,
		Participants:    parts,
	}

	maxHistory := api.cfg.MaxMatchHistory
	if maxHistory <= 0 {
		maxHistory = 10
	}

	api.matchResultWG.Add(1)
	go func() {
		defer api.matchResultWG.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := api.store.RecordMatchResult(ctx, mr, maxHistory); err != nil {
			logrus.WithError(err).WithField("match_id", mr.MatchID).Warn("Failed to persist account match history/statistics")
		}
	}()
}
