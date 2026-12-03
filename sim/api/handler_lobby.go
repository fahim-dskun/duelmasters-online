package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"duel-masters/game/match"
	"duel-masters/internal"

	"github.com/sirupsen/logrus"
)

type createRoomRequest struct {
	Username string   `json:"username"`
	Deck     []string `json:"deck"`
	Mode     string   `json:"mode"`
	Public   bool     `json:"public"`
}

type joinRoomRequest struct {
	Username string   `json:"username"`
	Deck     []string `json:"deck"`
}

type deckRequest struct {
	Deck []string `json:"deck"`
}

type roomResponse struct {
	Room  lobbyRoomView `json:"room"`
	Token string        `json:"token"`
}

type roomTokenResponse struct {
	MatchID   string `json:"matchId"`
	DuelToken string `json:"duelToken"`
	Username  string `json:"username"`
	Seat      int    `json:"seat,omitempty"`
	Spectator bool   `json:"spectator,omitempty"`
}

func decodeLobbyJSON(w http.ResponseWriter, r *http.Request, destination any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 256*1024)
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(destination); err != nil {
		if errors.Is(err, io.EOF) {
			write(w, http.StatusBadRequest, Json{"message": "The request body is empty"})
			return false
		}
		write(w, http.StatusBadRequest, Json{"message": "Invalid request: " + err.Error()})
		return false
	}
	return true
}

func lobbyRateLimited(w http.ResponseWriter, r *http.Request, action string, allowed int, window time.Duration) bool {
	identifier := action + ":" + getIP(r)
	if internal.RateLimited(identifier, allowed, window.Milliseconds()) {
		write(w, http.StatusTooManyRequests, Json{"message": "Too many attempts. Please wait a moment and try again."})
		return true
	}
	return false
}

func (api *API) createRoomHandler(w http.ResponseWriter, r *http.Request) {
	if lobbyRateLimited(w, r, "create-room", 20, 10*time.Minute) {
		return
	}
	var body createRoomRequest
	if !decodeLobbyJSON(w, r, &body) {
		return
	}
	username, err := normalizeUsername(body.Username)
	if err != nil {
		write(w, http.StatusBadRequest, Json{"message": err.Error()})
		return
	}
	mode, err := normalizeRoomMode(body.Mode)
	if err != nil {
		write(w, http.StatusBadRequest, Json{"message": err.Error()})
		return
	}
	if len(body.Deck) > 0 {
		if err := validateLobbyDeck(body.Deck); err != nil {
			write(w, http.StatusBadRequest, Json{"message": err.Error()})
			return
		}
	}

	if _, err := jwtSecret(); err != nil {
		write(w, http.StatusInternalServerError, Json{"message": "The server could not start a room"})
		return
	}
	room, seat := api.lobby.create(username, body.Deck, mode, body.Public)
	token, err := signLobbyToken(room.ID, seat.UID, seat.Username)
	if err != nil {
		logrus.Errorf("Could not sign a room token: %v", err)
		write(w, http.StatusInternalServerError, Json{"message": "The server could not start a room"})
		return
	}

	api.lobby.mu.Lock()
	view := api.lobby.viewLocked(room, seat.UID)
	api.lobby.mu.Unlock()

	write(w, http.StatusCreated, roomResponse{Room: view, Token: token})
}

func (api *API) listPublicRoomsHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	write(w, http.StatusOK, api.lobby.publicRooms())
}

func (api *API) joinRoomHandler(w http.ResponseWriter, r *http.Request) {
	if lobbyRateLimited(w, r, "join-room", 120, 10*time.Minute) {
		return
	}
	roomID := strings.TrimSpace(r.PathValue("id"))

	var body joinRoomRequest
	if !decodeLobbyJSON(w, r, &body) {
		return
	}

	// Rejoining with the token already stored in the browser is idempotent and
	// keeps the same seat after a refresh.
	if token := bearerToken(r); token != "" {
		if session, err := parseLobbyToken(token); err == nil && session.RoomID == roomID {
			api.lobby.mu.Lock()
			api.lobby.pruneLocked(time.Now())
			room := api.lobby.rooms[roomID]
			if room == nil {
				api.lobby.mu.Unlock()
				write(w, http.StatusNotFound, Json{"message": "That room no longer exists"})
				return
			}
			seatIndex := findSeat(room, session.ID)
			if seatIndex >= 0 && !room.Started {
				if len(body.Deck) > 0 {
					if err := validateLobbyDeck(body.Deck); err != nil {
						api.lobby.mu.Unlock()
						write(w, http.StatusBadRequest, Json{"message": err.Error()})
						return
					}
					room.Seats[seatIndex].Deck = cloneDeck(body.Deck)
				}
				view := api.lobby.viewLocked(room, session.ID)
				api.lobby.mu.Unlock()
				write(w, http.StatusOK, roomResponse{Room: view, Token: token})
				return
			}
			api.lobby.mu.Unlock()
		}
	}

	username, err := normalizeUsername(body.Username)
	if err != nil {
		write(w, http.StatusBadRequest, Json{"message": err.Error()})
		return
	}
	if len(body.Deck) > 0 {
		if err := validateLobbyDeck(body.Deck); err != nil {
			write(w, http.StatusBadRequest, Json{"message": err.Error()})
			return
		}
	}

	api.lobby.mu.Lock()
	defer api.lobby.mu.Unlock()

	api.lobby.pruneLocked(time.Now())
	room := api.lobby.rooms[roomID]
	if room == nil {
		write(w, http.StatusNotFound, Json{"message": "That room no longer exists"})
		return
	}
	if room.Started {
		write(w, http.StatusConflict, Json{"message": "That match has already started"})
		return
	}
	if occupiedSeats(room) >= room.maxPlayers() {
		write(w, http.StatusConflict, Json{"message": "That room is already full"})
		return
	}
	if findSeatByName(room, username) >= 0 {
		write(w, http.StatusConflict, Json{"message": "Someone in this room is already using that name"})
		return
	}

	seatIndex := -1
	for i := 0; i < room.maxPlayers(); i++ {
		if room.Seats[i] == nil {
			seatIndex = i
			break
		}
	}
	if seatIndex < 0 {
		write(w, http.StatusConflict, Json{"message": "That room is already full"})
		return
	}

	seat := &lobbySeat{
		UID:      "u-" + randomID(),
		Username: username,
		Deck:     cloneDeck(body.Deck),
		JoinedAt: time.Now(),
	}
	room.Seats[seatIndex] = seat

	token, err := signLobbyToken(room.ID, seat.UID, seat.Username)
	if err != nil {
		logrus.Errorf("Could not sign a room token: %v", err)
		write(w, http.StatusInternalServerError, Json{"message": "The server could not join the room"})
		return
	}
	view := api.lobby.viewLocked(room, seat.UID)
	write(w, http.StatusOK, roomResponse{Room: view, Token: token})
}

func (api *API) getRoomHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	roomID := strings.TrimSpace(r.PathValue("id"))

	viewerID := ""
	if raw := bearerToken(r); raw != "" {
		if session, err := parseLobbyToken(raw); err == nil && session.RoomID == roomID {
			viewerID = session.ID
		}
	}

	api.lobby.mu.Lock()
	api.lobby.pruneLocked(time.Now())
	room := api.lobby.rooms[roomID]
	if room == nil {
		api.lobby.mu.Unlock()
		write(w, http.StatusNotFound, Json{"message": "That room no longer exists"})
		return
	}
	view := api.lobby.viewLocked(room, viewerID)
	api.lobby.mu.Unlock()

	if view.Started {
		if _, ok := api.matchSystem.Matches.Find(view.MatchID); !ok {
			view.Expired = true
		}
	}
	write(w, http.StatusOK, view)
}

func (api *API) updateDeckHandler(w http.ResponseWriter, r *http.Request) {
	roomID := strings.TrimSpace(r.PathValue("id"))
	session, ok := api.requireRoomSession(w, r, roomID)
	if !ok {
		return
	}

	var body deckRequest
	if !decodeLobbyJSON(w, r, &body) {
		return
	}
	if err := validateLobbyDeck(body.Deck); err != nil {
		write(w, http.StatusBadRequest, Json{"message": err.Error()})
		return
	}

	api.lobby.mu.Lock()
	defer api.lobby.mu.Unlock()

	api.lobby.pruneLocked(time.Now())
	room := api.lobby.rooms[roomID]
	if room == nil {
		write(w, http.StatusNotFound, Json{"message": "That room no longer exists"})
		return
	}
	if room.Started {
		write(w, http.StatusConflict, Json{"message": "The match has already started"})
		return
	}
	seatIndex := findSeat(room, session.ID)
	if seatIndex < 0 {
		write(w, http.StatusForbidden, Json{"message": "You are not seated in this room"})
		return
	}
	room.Seats[seatIndex].Deck = cloneDeck(body.Deck)
	view := api.lobby.viewLocked(room, session.ID)
	write(w, http.StatusOK, view)
}

func (api *API) leaveRoomHandler(w http.ResponseWriter, r *http.Request) {
	roomID := strings.TrimSpace(r.PathValue("id"))
	session, ok := api.requireRoomSession(w, r, roomID)
	if !ok {
		return
	}

	api.lobby.mu.Lock()
	defer api.lobby.mu.Unlock()

	api.lobby.pruneLocked(time.Now())
	room := api.lobby.rooms[roomID]
	if room == nil {
		write(w, http.StatusNotFound, Json{"message": "That room no longer exists"})
		return
	}
	if room.Started {
		write(w, http.StatusConflict, Json{"message": "The match has already started; forfeit in the game instead"})
		return
	}
	seatIndex := findSeat(room, session.ID)
	if seatIndex < 0 {
		write(w, http.StatusForbidden, Json{"message": "You are not seated in this room"})
		return
	}
	room.Seats[seatIndex] = nil

	if room.HostID == session.ID {
		room.HostID = ""
		for i := 0; i < room.maxPlayers(); i++ {
			if seat := room.Seats[i]; seat != nil {
				room.HostID = seat.UID
				room.Name = seat.Username + "'s " + room.Mode + " room"
				break
			}
		}
	}
	if occupiedSeats(room) == 0 {
		delete(api.lobby.rooms, roomID)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (api *API) startRoomHandler(w http.ResponseWriter, r *http.Request) {
	roomID := strings.TrimSpace(r.PathValue("id"))
	session, ok := api.requireRoomSession(w, r, roomID)
	if !ok {
		return
	}

	api.lobby.mu.Lock()
	defer api.lobby.mu.Unlock()

	api.lobby.pruneLocked(time.Now())
	room := api.lobby.rooms[roomID]
	if room == nil {
		write(w, http.StatusNotFound, Json{"message": "That room no longer exists"})
		return
	}
	if room.Started {
		view := api.lobby.viewLocked(room, session.ID)
		write(w, http.StatusOK, view)
		return
	}
	if room.HostID != session.ID {
		write(w, http.StatusForbidden, Json{"message": "Only the host can start the match"})
		return
	}
	maxPlayers := room.maxPlayers()
	notEnoughMsg := "Four players must join before the match can start"
	if maxPlayers == 2 {
		notEnoughMsg = "Two players must join before the match can start"
	}
	if occupiedSeats(room) != maxPlayers {
		write(w, http.StatusConflict, Json{"message": notEnoughMsg})
		return
	}

	seats := [4]match.SeatConfig{}
	for i := 0; i < maxPlayers; i++ {
		seat := room.Seats[i]
		if seat == nil {
			write(w, http.StatusConflict, Json{"message": notEnoughMsg})
			return
		}
		if err := validateLobbyDeck(seat.Deck); err != nil {
			write(w, http.StatusConflict, Json{"message": seat.Username + " is not ready: " + err.Error()})
			return
		}
		seats[i] = match.SeatConfig{UID: seat.UID, Username: seat.Username, Deck: cloneDeck(seat.Deck)}
	}

	var m *match.Match
	if room.Mode == roomMode1v1 {
		m = api.matchSystem.NewMatch(
			room.Name,
			seats[0].UID,
			seats[0].Username,
			seats[0].Deck,
			seats[1].UID,
			seats[1].Username,
			seats[1].Deck,
			false,
			false,
			match.FormatDescriptor{ID: "standard-1v1", Name: "Standard 1v1"},
			"",
		)
	} else {
		m = api.matchSystem.NewTeamMatch(
			room.Name,
			seats,
			false,
			match.FormatDescriptor{ID: "team-combat-2v2", Name: "Team Combat 2v2"},
			seats[0].UID,
		)
	}
	m.EnableArenaRules()
	room.Started = true
	room.MatchID = m.ID
	room.StartedAt = time.Now()

	view := api.lobby.viewLocked(room, session.ID)
	write(w, http.StatusOK, view)
}

func (api *API) roomTokenHandler(w http.ResponseWriter, r *http.Request) {
	roomID := strings.TrimSpace(r.PathValue("id"))
	session, ok := api.requireRoomSession(w, r, roomID)
	if !ok {
		return
	}
	if lobbyRateLimited(w, r, "room-token", 240, 10*time.Minute) {
		return
	}

	api.lobby.mu.Lock()
	api.lobby.pruneLocked(time.Now())
	room := api.lobby.rooms[roomID]
	if room == nil {
		api.lobby.mu.Unlock()
		write(w, http.StatusNotFound, Json{"message": "That room no longer exists"})
		return
	}
	if !room.Started {
		api.lobby.mu.Unlock()
		write(w, http.StatusConflict, Json{"message": "The host has not started the match yet"})
		return
	}
	seatIndex := findSeat(room, session.ID)
	matchID := room.MatchID
	username := session.Username
	api.lobby.mu.Unlock()

	if seatIndex < 0 {
		write(w, http.StatusForbidden, Json{"message": "You are not seated in this room"})
		return
	}
	if _, ok := api.matchSystem.Matches.Find(matchID); !ok {
		write(w, http.StatusGone, Json{"message": "That match is no longer running"})
		return
	}

	duelToken, err := signDuelToken(matchID, session.ID, username)
	if err != nil {
		logrus.Errorf("Could not sign a duel token: %v", err)
		write(w, http.StatusInternalServerError, Json{"message": "The server could not prepare your seat"})
		return
	}
	write(w, http.StatusOK, roomTokenResponse{
		MatchID:   matchID,
		DuelToken: duelToken,
		Username:  username,
		Seat:      seatIndex + 1,
	})
}

func (api *API) spectateRoomHandler(w http.ResponseWriter, r *http.Request) {
	roomID := strings.TrimSpace(r.PathValue("id"))
	if lobbyRateLimited(w, r, "spectate-room", 120, 10*time.Minute) {
		return
	}

	api.lobby.mu.Lock()
	api.lobby.pruneLocked(time.Now())
	room := api.lobby.rooms[roomID]
	if room == nil {
		api.lobby.mu.Unlock()
		write(w, http.StatusNotFound, Json{"message": "That room no longer exists"})
		return
	}
	if !room.Started {
		api.lobby.mu.Unlock()
		write(w, http.StatusConflict, Json{"message": "The match has not started yet"})
		return
	}
	matchID := room.MatchID
	api.lobby.mu.Unlock()

	if _, ok := api.matchSystem.Matches.Find(matchID); !ok {
		write(w, http.StatusGone, Json{"message": "That match is no longer running"})
		return
	}

	uid := "spectator-" + randomID()
	username := "Spectator"
	duelToken, err := signDuelToken(matchID, uid, username)
	if err != nil {
		logrus.Errorf("Could not sign a spectator token: %v", err)
		write(w, http.StatusInternalServerError, Json{"message": "The server could not prepare the spectator seat"})
		return
	}
	write(w, http.StatusOK, roomTokenResponse{
		MatchID:   matchID,
		DuelToken: duelToken,
		Username:  username,
		Spectator: true,
	})
}

func (api *API) healthHandler(w http.ResponseWriter, r *http.Request) {
	api.lobby.mu.Lock()
	api.lobby.pruneLocked(time.Now())
	roomCount := len(api.lobby.rooms)
	api.lobby.mu.Unlock()

	write(w, http.StatusOK, Json{
		"status":   "ok",
		"version":  "2.5",
		"localDev": os.Getenv("local_dev") == "true",
		"webReady": hasRealWebBuild(),
		"cards":    len(GetCache()),
		"rooms":    roomCount,
		"time":     time.Now().Unix(),
	})
}
