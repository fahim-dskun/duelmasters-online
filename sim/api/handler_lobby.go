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
	Username               string   `json:"username"`
	Avatar                 string   `json:"avatar"`
	Deck                   []string `json:"deck"`
	DeckName               string   `json:"deckName"`
	Mode                   string   `json:"mode"`
	Public                 *bool    `json:"public"`
	TurnTimer              string   `json:"turnTimer"`
	AllowSpectators        *bool    `json:"allowSpectators"`
	SpectatorRevealHands   *bool    `json:"spectatorRevealHands"`
	AllowHumansReplaceBots *bool    `json:"allowHumansReplaceBots"`
	MaxSpectators          *int     `json:"maxSpectators"`
	PlayVsBot              bool     `json:"playVsBot"`
	BotDifficulty          string   `json:"botDifficulty"`
	BotDeckID              string   `json:"botDeckId"`
	BotTeammate            bool     `json:"botTeammate"`
	BotSecondDifficulty    string   `json:"botSecondDifficulty"`
	BotSecondDeckID        string   `json:"botSecondDeckId"`
}

type joinRoomRequest struct {
	Username string   `json:"username"`
	Avatar   string   `json:"avatar"`
	Deck     []string `json:"deck"`
	DeckName string   `json:"deckName"`
	Spectate bool     `json:"spectate"`
}

type deckRequest struct {
	Deck     []string `json:"deck"`
	DeckName string   `json:"deckName"`
}

type readyRequest struct {
	Ready bool `json:"ready"`
}

type roomSettingsRequest struct {
	Public                 *bool   `json:"public"`
	Mode                   *string `json:"mode"`
	TurnTimer              *string `json:"turnTimer"`
	AllowSpectators        *bool   `json:"allowSpectators"`
	SpectatorRevealHands   *bool   `json:"spectatorRevealHands"`
	AllowHumansReplaceBots *bool   `json:"allowHumansReplaceBots"`
	MaxSpectators          *int    `json:"maxSpectators"`
}

type profileRequest struct {
	Username *string `json:"username"`
	Avatar   *string `json:"avatar"`
}

type takeSeatRequest struct {
	Seat     *int     `json:"seat"`
	Deck     []string `json:"deck"`
	DeckName string   `json:"deckName"`
}

type swapRequestBody struct {
	TargetSeat     int    `json:"targetSeat"`
	TargetUsername string `json:"targetUsername"`
}

type swapRespondRequest struct {
	Accept bool `json:"accept"`
}

type roomResponse struct {
	Room  lobbyRoomView `json:"room"`
	Token string        `json:"token"`
}

type roomTokenResponse struct {
	MatchID   string `json:"matchId"`
	DuelToken string `json:"duelToken"`
	Username  string `json:"username"`
	Avatar    string `json:"avatar,omitempty"`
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
	timerPreset, timerDur, err := match.NormalizeTurnTimerPreset(body.TurnTimer)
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

	isPublic := !body.PlayVsBot
	if body.Public != nil {
		isPublic = *body.Public
	}
	allowHumansReplaceBots := !body.PlayVsBot
	if body.AllowHumansReplaceBots != nil {
		allowHumansReplaceBots = *body.AllowHumansReplaceBots
	}
	allowSpectators := true
	if body.AllowSpectators != nil {
		allowSpectators = *body.AllowSpectators
	}
	revealHands := true
	if body.SpectatorRevealHands != nil {
		revealHands = *body.SpectatorRevealHands
	}
	maxSpectators := defaultMaxSpectators
	if body.MaxSpectators != nil {
		if *body.MaxSpectators < 1 || *body.MaxSpectators > maxAllowedSpectators {
			write(w, http.StatusBadRequest, Json{"message": "Max spectators must be between 1 and 16"})
			return
		}
		maxSpectators = *body.MaxSpectators
	}

	if body.PlayVsBot && !api.botsEnabled() {
		write(w, http.StatusServiceUnavailable, Json{"message": "Bot opponents are currently disabled"})
		return
	}

	if _, err := jwtSecret(); err != nil {
		write(w, http.StatusInternalServerError, Json{"message": "The server could not start a room"})
		return
	}

	var accountID string
	if acc, ok := api.optionalAuthenticatedUser(r); ok {
		accountID = acc.ID
	}
	clientIP := getIPFromRequest(r, api.cfg)

	api.lobby.mu.Lock()
	api.lobby.pruneLocked(time.Now())
	if len(api.lobby.rooms) >= api.cfg.MaxActiveRooms {
		api.lobby.mu.Unlock()
		write(w, http.StatusServiceUnavailable, Json{"message": "Server room capacity reached; please try again shortly"})
		return
	}
	if api.lobby.roomsForIPLocked(clientIP) >= api.cfg.MaxRoomsPerSession {
		api.lobby.mu.Unlock()
		write(w, http.StatusTooManyRequests, Json{"message": "You have too many active rooms open already"})
		return
	}
	if body.PlayVsBot && api.lobby.totalActiveBotsLocked() >= api.cfg.MaxActiveBots {
		api.lobby.mu.Unlock()
		write(w, http.StatusServiceUnavailable, Json{"message": "Server bot capacity reached; try again shortly"})
		return
	}
	api.lobby.mu.Unlock()

	room, seat := api.lobby.createWithOptions(createRoomOptions{
		AccountID:              accountID,
		CreatorIP:              clientIP,
		Username:               username,
		Avatar:                 body.Avatar,
		Deck:                   body.Deck,
		DeckName:               body.DeckName,
		Mode:                   mode,
		Public:                 isPublic,
		TurnTimer:              timerPreset,
		TurnDuration:           timerDur,
		AllowSpectators:        allowSpectators,
		SpectatorRevealHands:   revealHands,
		AllowHumansReplaceBots: allowHumansReplaceBots,
		MaxSpectators:          maxSpectators,
	})

	if body.PlayVsBot {
		now := time.Now()
		api.lobby.mu.Lock()
		if mode == roomMode1v1 {
			if _, status, err := api.lobby.addBotToRoomLocked(room, 1, body.BotDifficulty, body.BotDeckID, "", now); err != nil {
				delete(api.lobby.rooms, room.ID)
				api.lobby.mu.Unlock()
				write(w, status, Json{"message": err.Error()})
				return
			}
		} else {
			for _, spec := range []struct {
				seatIdx int
				diff    string
				deckID  string
			}{
				{2, body.BotDifficulty, body.BotDeckID},
				{3, firstNonEmpty(body.BotSecondDifficulty, body.BotDifficulty), firstNonEmpty(body.BotSecondDeckID, body.BotDeckID)},
			} {
				if _, status, err := api.lobby.addBotToRoomLocked(room, spec.seatIdx, spec.diff, spec.deckID, "", now); err != nil {
					delete(api.lobby.rooms, room.ID)
					api.lobby.mu.Unlock()
					write(w, status, Json{"message": err.Error()})
					return
				}
			}
			if body.BotTeammate {
				if _, status, err := api.lobby.addBotToRoomLocked(room, 1, body.BotDifficulty, "random", "Ally Bot", now); err != nil {
					delete(api.lobby.rooms, room.ID)
					api.lobby.mu.Unlock()
					write(w, status, Json{"message": err.Error()})
					return
				}
			}
		}
		api.lobby.mu.Unlock()
	}

	token, err := signLobbyToken(room.ID, seat.UID, seat.Username, seat.Avatar)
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
	now := time.Now()

	// Rejoining with the token already stored in the browser is idempotent and
	// keeps the same seat or spectator slot after a refresh.
	if token := bearerToken(r); token != "" {
		if session, err := parseLobbyToken(token); err == nil && session.RoomID == roomID {
			api.lobby.mu.Lock()
			api.lobby.pruneLocked(now)
			room := api.lobby.rooms[roomID]
			if room == nil {
				notice, hasNotice := api.lobby.closedNotices[roomID]
				api.lobby.mu.Unlock()
				if hasNotice {
					write(w, http.StatusGone, Json{"message": notice.Message, "expired": true, "closedReason": notice.Message})
					return
				}
				write(w, http.StatusNotFound, Json{"message": "That room no longer exists"})
				return
			}
			if kickedMsg := room.KickedNotices[session.ID]; kickedMsg != "" {
				api.lobby.mu.Unlock()
				write(w, http.StatusForbidden, Json{"message": kickedMsg, "kicked": true})
				return
			}
			seatIndex := findSeat(room, session.ID)
			if seatIndex >= 0 {
				if body.Spectate {
					api.lobby.mu.Unlock()
					write(w, http.StatusConflict, Json{"message": "You are already seated as a player in this room"})
					return
				}
				if !room.Started {
					if len(body.Deck) > 0 {
						if err := validateLobbyDeck(body.Deck); err != nil {
							api.lobby.mu.Unlock()
							write(w, http.StatusBadRequest, Json{"message": err.Error()})
							return
						}
						room.Seats[seatIndex].Deck = cloneDeck(body.Deck)
						if strings.TrimSpace(body.DeckName) != "" {
							room.Seats[seatIndex].DeckName = strings.TrimSpace(body.DeckName)
						}
						room.Seats[seatIndex].Ready = len(room.Seats[seatIndex].Deck) == roomDeckSize
						api.lobby.touchRoomLocked(room, now)
					}
					if strings.TrimSpace(body.Avatar) != "" {
						room.Seats[seatIndex].Avatar = normalizeAvatar(body.Avatar)
					}
				}
				view := api.lobby.viewLocked(room, session.ID)
				api.lobby.mu.Unlock()
				write(w, http.StatusOK, roomResponse{Room: view, Token: token})
				return
			}
			if spec := findSpectator(room, session.ID); spec != nil {
				if !body.Spectate {
					api.lobby.mu.Unlock()
					write(w, http.StatusConflict, Json{"message": "You are currently a spectator; take an open seat or request a swap"})
					return
				}
				if !room.Started {
					if len(body.Deck) > 0 {
						if err := validateLobbyDeck(body.Deck); err != nil {
							api.lobby.mu.Unlock()
							write(w, http.StatusBadRequest, Json{"message": err.Error()})
							return
						}
						spec.LastDeck = cloneDeck(body.Deck)
					}
					if strings.TrimSpace(body.Avatar) != "" {
						spec.Avatar = normalizeAvatar(body.Avatar)
					}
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

	var accountID string
	if acc, ok := api.optionalAuthenticatedUser(r); ok {
		accountID = acc.ID
	}

	api.lobby.mu.Lock()
	defer api.lobby.mu.Unlock()

	api.lobby.pruneLocked(now)
	room := api.lobby.rooms[roomID]
	if room == nil {
		if notice, ok := api.lobby.closedNotices[roomID]; ok {
			write(w, http.StatusGone, Json{"message": notice.Message, "expired": true, "closedReason": notice.Message})
			return
		}
		write(w, http.StatusNotFound, Json{"message": "That room no longer exists"})
		return
	}
	if accountID != "" && room.RevokedAccounts != nil && !room.RevokedAccounts[accountID].IsZero() {
		write(w, http.StatusForbidden, Json{"message": "You were removed from this room by the host.", "kicked": true})
		return
	}
	if nameInRoom(room, username, "") {
		write(w, http.StatusConflict, Json{"message": "Someone in this room is already using that name"})
		return
	}

	avatar := normalizeAvatar(body.Avatar)
	if body.Spectate {
		if !room.AllowSpectators {
			write(w, http.StatusForbidden, Json{"message": "Spectators are disabled in this room"})
			return
		}
		if len(room.Spectators) >= room.MaxSpectators {
			write(w, http.StatusConflict, Json{"message": "Spectator slots in this room are full"})
			return
		}
		spec := &lobbySpectator{
			UID:       "spec-" + randomID(),
			AccountID: accountID,
			Username:  username,
			Avatar:    avatar,
			LastDeck:  cloneDeck(body.Deck),
			JoinedAt:  now,
		}
		room.Spectators = append(room.Spectators, spec)
		if !room.Started {
			api.lobby.touchRoomLocked(room, now)
		}
		token, err := signLobbyToken(room.ID, spec.UID, spec.Username, spec.Avatar)
		if err != nil {
			logrus.Errorf("Could not sign a spectator room token: %v", err)
			write(w, http.StatusInternalServerError, Json{"message": "The server could not join as spectator"})
			return
		}
		view := api.lobby.viewLocked(room, spec.UID)
		write(w, http.StatusOK, roomResponse{Room: view, Token: token})
		return
	}

	if room.Started {
		write(w, http.StatusConflict, Json{"message": "That match has already started"})
		return
	}

	seatIndex := -1
	for i := 0; i < room.maxPlayers(); i++ {
		if room.Seats[i] == nil {
			seatIndex = i
			break
		}
	}
	if seatIndex < 0 && room.AllowHumansReplaceBots {
		for i := 0; i < room.maxPlayers(); i++ {
			if room.Seats[i] != nil && room.Seats[i].IsBot {
				seatIndex = i
				break
			}
		}
	}
	if seatIndex < 0 {
		write(w, http.StatusConflict, Json{"message": "That room is already full"})
		return
	}

	seat := &lobbySeat{
		UID:       "u-" + randomID(),
		AccountID: accountID,
		Username:  username,
		Avatar:    avatar,
		Deck:      cloneDeck(body.Deck),
		DeckName:  strings.TrimSpace(body.DeckName),
		Ready:     len(body.Deck) == roomDeckSize,
		JoinedAt:  now,
	}
	room.Seats[seatIndex] = seat
	api.lobby.touchRoomLocked(room, now)

	token, err := signLobbyToken(room.ID, seat.UID, seat.Username, seat.Avatar)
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
		notice, hasNotice := api.lobby.closedNotices[roomID]
		api.lobby.mu.Unlock()
		if hasNotice {
			write(w, http.StatusOK, lobbyRoomView{
				ID:           roomID,
				Expired:      true,
				ClosedReason: notice.Message,
				Seats:        []lobbySeatView{},
				Spectators:   []lobbySpectatorView{},
			})
			return
		}
		write(w, http.StatusNotFound, Json{"message": "That room no longer exists"})
		return
	}
	if viewerID != "" && room.KickedNotices != nil && room.KickedNotices[viewerID] != "" {
		kickedMsg := room.KickedNotices[viewerID]
		api.lobby.mu.Unlock()
		write(w, http.StatusOK, lobbyRoomView{
			ID:           roomID,
			Expired:      true,
			Kicked:       true,
			ClosedReason: kickedMsg,
			Seats:        []lobbySeatView{},
			Spectators:   []lobbySpectatorView{},
		})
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

	now := time.Now()
	api.lobby.mu.Lock()
	defer api.lobby.mu.Unlock()

	api.lobby.pruneLocked(now)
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
	if seatIndex >= 0 {
		room.Seats[seatIndex].Deck = cloneDeck(body.Deck)
		if strings.TrimSpace(body.DeckName) != "" {
			room.Seats[seatIndex].DeckName = strings.TrimSpace(body.DeckName)
		}
		room.Seats[seatIndex].Ready = true
		api.lobby.touchRoomLocked(room, now)
		view := api.lobby.viewLocked(room, session.ID)
		write(w, http.StatusOK, view)
		return
	}
	if spec := findSpectator(room, session.ID); spec != nil {
		spec.LastDeck = cloneDeck(body.Deck)
		api.lobby.touchRoomLocked(room, now)
		view := api.lobby.viewLocked(room, session.ID)
		write(w, http.StatusOK, view)
		return
	}
	write(w, http.StatusForbidden, Json{"message": "You are not a member of this room"})
}

func (api *API) setReadyHandler(w http.ResponseWriter, r *http.Request) {
	roomID := strings.TrimSpace(r.PathValue("id"))
	session, ok := api.requireRoomSession(w, r, roomID)
	if !ok {
		return
	}

	var body readyRequest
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
	if room.Started {
		write(w, http.StatusConflict, Json{"message": "The match has already started"})
		return
	}
	seatIndex := findSeat(room, session.ID)
	if seatIndex < 0 {
		write(w, http.StatusForbidden, Json{"message": "Only seated players can change ready status"})
		return
	}
	if body.Ready {
		if err := validateLobbyDeck(room.Seats[seatIndex].Deck); err != nil {
			write(w, http.StatusBadRequest, Json{"message": "Lock in a valid 40-card deck before readying up"})
			return
		}
	}
	room.Seats[seatIndex].Ready = body.Ready
	api.lobby.touchRoomLocked(room, now)
	view := api.lobby.viewLocked(room, session.ID)
	write(w, http.StatusOK, view)
}

func (api *API) updateSettingsHandler(w http.ResponseWriter, r *http.Request) {
	roomID := strings.TrimSpace(r.PathValue("id"))
	session, ok := api.requireRoomSession(w, r, roomID)
	if !ok {
		return
	}

	var body roomSettingsRequest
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
	if room.Started {
		write(w, http.StatusConflict, Json{"message": "Settings can only be changed between matches"})
		return
	}
	if room.HostID != session.ID {
		write(w, http.StatusForbidden, Json{"message": "Only the host can change room settings"})
		return
	}

	if body.TurnTimer != nil {
		preset, dur, err := match.NormalizeTurnTimerPreset(*body.TurnTimer)
		if err != nil {
			write(w, http.StatusBadRequest, Json{"message": err.Error()})
			return
		}
		room.TurnTimer = preset
		room.TurnDuration = dur
	}
	if body.Mode != nil {
		mode, err := normalizeRoomMode(*body.Mode)
		if err != nil {
			write(w, http.StatusBadRequest, Json{"message": err.Error()})
			return
		}
		if mode == roomMode1v1 && (room.Seats[2] != nil || room.Seats[3] != nil || occupiedSeats(room) > 2) {
			write(w, http.StatusConflict, Json{"message": "Move extra seated players out of seats 3 and 4 before switching to 1v1"})
			return
		}
		room.Mode = mode
		if hostSeat := findSeatByUID(room, room.HostID); hostSeat != nil {
			room.Name = hostSeat.Username + "'s " + room.Mode + " room"
		} else if hostSpec := findSpectator(room, room.HostID); hostSpec != nil {
			room.Name = hostSpec.Username + "'s " + room.Mode + " room"
		}
	}
	if body.Public != nil {
		room.Public = *body.Public
	}
	if body.AllowSpectators != nil {
		room.AllowSpectators = *body.AllowSpectators
	}
	if body.SpectatorRevealHands != nil {
		room.SpectatorRevealHands = *body.SpectatorRevealHands
	}
	if body.AllowHumansReplaceBots != nil {
		room.AllowHumansReplaceBots = *body.AllowHumansReplaceBots
	}
	if body.MaxSpectators != nil {
		if *body.MaxSpectators < 1 || *body.MaxSpectators > maxAllowedSpectators {
			write(w, http.StatusBadRequest, Json{"message": "Max spectators must be between 1 and 16"})
			return
		}
		room.MaxSpectators = *body.MaxSpectators
	}

	api.lobby.touchRoomLocked(room, now)
	view := api.lobby.viewLocked(room, session.ID)
	write(w, http.StatusOK, view)
}

func (api *API) updateProfileHandler(w http.ResponseWriter, r *http.Request) {
	roomID := strings.TrimSpace(r.PathValue("id"))
	session, ok := api.requireRoomSession(w, r, roomID)
	if !ok {
		return
	}

	var body profileRequest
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
	if room.Started {
		write(w, http.StatusConflict, Json{"message": "Profile changes apply between matches"})
		return
	}

	var updatedName, updatedAvatar string
	if body.Username != nil {
		normalized, err := normalizeUsername(*body.Username)
		if err != nil {
			write(w, http.StatusBadRequest, Json{"message": err.Error()})
			return
		}
		if nameInRoom(room, normalized, session.ID) {
			write(w, http.StatusConflict, Json{"message": "Someone in this room is already using that name"})
			return
		}
		updatedName = normalized
	}
	if body.Avatar != nil {
		updatedAvatar = normalizeAvatar(*body.Avatar)
	}

	if seat := findSeatByUID(room, session.ID); seat != nil {
		if updatedName != "" {
			seat.Username = updatedName
		}
		if body.Avatar != nil {
			seat.Avatar = updatedAvatar
		}
		if room.HostID == seat.UID {
			room.Name = seat.Username + "'s " + room.Mode + " room"
		}
		token, err := signLobbyToken(room.ID, seat.UID, seat.Username, seat.Avatar)
		if err != nil {
			write(w, http.StatusInternalServerError, Json{"message": "Could not refresh room session"})
			return
		}
		api.lobby.touchRoomLocked(room, now)
		write(w, http.StatusOK, roomResponse{Room: api.lobby.viewLocked(room, seat.UID), Token: token})
		return
	}

	if spec := findSpectator(room, session.ID); spec != nil {
		if updatedName != "" {
			spec.Username = updatedName
		}
		if body.Avatar != nil {
			spec.Avatar = updatedAvatar
		}
		if room.HostID == spec.UID {
			room.Name = spec.Username + "'s " + room.Mode + " room"
		}
		token, err := signLobbyToken(room.ID, spec.UID, spec.Username, spec.Avatar)
		if err != nil {
			write(w, http.StatusInternalServerError, Json{"message": "Could not refresh room session"})
			return
		}
		api.lobby.touchRoomLocked(room, now)
		write(w, http.StatusOK, roomResponse{Room: api.lobby.viewLocked(room, spec.UID), Token: token})
		return
	}

	write(w, http.StatusForbidden, Json{"message": "You are not a member of this room"})
}

func (api *API) moveToSpectatorHandler(w http.ResponseWriter, r *http.Request) {
	roomID := strings.TrimSpace(r.PathValue("id"))
	session, ok := api.requireRoomSession(w, r, roomID)
	if !ok {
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
	if room.Started {
		write(w, http.StatusConflict, Json{"message": "Cannot move to spectator during an active match"})
		return
	}
	if findSpectator(room, session.ID) != nil {
		write(w, http.StatusOK, api.lobby.viewLocked(room, session.ID))
		return
	}
	seatIndex := findSeat(room, session.ID)
	if seatIndex < 0 {
		write(w, http.StatusForbidden, Json{"message": "You are not seated in this room"})
		return
	}
	if !room.AllowSpectators {
		write(w, http.StatusForbidden, Json{"message": "Spectators are disabled in this room"})
		return
	}
	if len(room.Spectators) >= room.MaxSpectators {
		write(w, http.StatusConflict, Json{"message": "Spectator slots are full"})
		return
	}

	seat := room.Seats[seatIndex]
	room.Seats[seatIndex] = nil
	room.Spectators = append(room.Spectators, &lobbySpectator{
		UID:      seat.UID,
		Username: seat.Username,
		Avatar:   seat.Avatar,
		LastDeck: cloneDeck(seat.Deck),
		JoinedAt: now,
	})
	clearPendingSwapForUID(room, seat.UID)
	api.lobby.touchRoomLocked(room, now)
	write(w, http.StatusOK, api.lobby.viewLocked(room, session.ID))
}

func (api *API) takeSeatHandler(w http.ResponseWriter, r *http.Request) {
	roomID := strings.TrimSpace(r.PathValue("id"))
	session, ok := api.requireRoomSession(w, r, roomID)
	if !ok {
		return
	}

	var body takeSeatRequest
	if r.ContentLength != 0 {
		if !decodeLobbyJSON(w, r, &body) {
			return
		}
	}
	if len(body.Deck) > 0 {
		if err := validateLobbyDeck(body.Deck); err != nil {
			write(w, http.StatusBadRequest, Json{"message": err.Error()})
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
	if room.Started {
		write(w, http.StatusConflict, Json{"message": "Cannot change seats during an active match"})
		return
	}

	maxPlayers := room.maxPlayers()
	targetIndex := -1
	if body.Seat != nil {
		requested := *body.Seat - 1
		if requested < 0 || requested >= maxPlayers {
			write(w, http.StatusBadRequest, Json{"message": "Invalid seat number"})
			return
		}
		if room.Seats[requested] != nil && (!room.Seats[requested].IsBot || !room.AllowHumansReplaceBots) {
			write(w, http.StatusConflict, Json{"message": "That seat is already occupied; send a swap request instead"})
			return
		}
		targetIndex = requested
	} else {
		for i := 0; i < maxPlayers; i++ {
			if room.Seats[i] == nil {
				targetIndex = i
				break
			}
		}
		if targetIndex < 0 && room.AllowHumansReplaceBots {
			for i := 0; i < maxPlayers; i++ {
				if room.Seats[i] != nil && room.Seats[i].IsBot {
					targetIndex = i
					break
				}
			}
		}
		if targetIndex < 0 {
			write(w, http.StatusConflict, Json{"message": "No open player seats are available"})
			return
		}
	}

	if curSeat := findSeat(room, session.ID); curSeat >= 0 {
		seat := room.Seats[curSeat]
		if len(body.Deck) > 0 {
			seat.Deck = cloneDeck(body.Deck)
			seat.Ready = true
		}
		if strings.TrimSpace(body.DeckName) != "" {
			seat.DeckName = strings.TrimSpace(body.DeckName)
		}
		if curSeat != targetIndex {
			room.Seats[targetIndex] = seat
			room.Seats[curSeat] = nil
			clearPendingSwapForUID(room, session.ID)
		}
		api.lobby.touchRoomLocked(room, now)
		write(w, http.StatusOK, api.lobby.viewLocked(room, session.ID))
		return
	}

	specIndex := findSpectatorIndex(room, session.ID)
	if specIndex < 0 {
		write(w, http.StatusForbidden, Json{"message": "You are not a member of this room"})
		return
	}
	spec := room.Spectators[specIndex]
	deck := cloneDeck(spec.LastDeck)
	if len(body.Deck) > 0 {
		deck = cloneDeck(body.Deck)
	}
	room.Spectators = append(room.Spectators[:specIndex], room.Spectators[specIndex+1:]...)
	room.Seats[targetIndex] = &lobbySeat{
		UID:       spec.UID,
		AccountID: spec.AccountID,
		Username:  spec.Username,
		Avatar:    spec.Avatar,
		Deck:      deck,
		DeckName:  strings.TrimSpace(body.DeckName),
		Ready:     len(deck) == roomDeckSize,
		JoinedAt:  now,
	}
	clearPendingSwapForUID(room, session.ID)
	api.lobby.touchRoomLocked(room, now)
	write(w, http.StatusOK, api.lobby.viewLocked(room, session.ID))
}

func (api *API) swapRequestHandler(w http.ResponseWriter, r *http.Request) {
	roomID := strings.TrimSpace(r.PathValue("id"))
	session, ok := api.requireRoomSession(w, r, roomID)
	if !ok {
		return
	}

	var body swapRequestBody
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
	if room.Started {
		write(w, http.StatusConflict, Json{"message": "Seats cannot be swapped during an active match"})
		return
	}
	if room.PendingSwap != nil {
		write(w, http.StatusConflict, Json{"message": "A swap request is already pending in this room"})
		return
	}

	var callerName string
	if seat := findSeatByUID(room, session.ID); seat != nil {
		callerName = seat.Username
	} else if spec := findSpectator(room, session.ID); spec != nil {
		callerName = spec.Username
	} else {
		write(w, http.StatusForbidden, Json{"message": "You are not a member of this room"})
		return
	}

	var targetUID, targetName string
	if body.TargetSeat > 0 {
		if body.TargetSeat > room.maxPlayers() {
			write(w, http.StatusBadRequest, Json{"message": "Invalid target seat"})
			return
		}
		targetSeat := room.Seats[body.TargetSeat-1]
		if targetSeat == nil {
			write(w, http.StatusConflict, Json{"message": "That seat is open; take it directly instead"})
			return
		}
		targetUID = targetSeat.UID
		targetName = targetSeat.Username
	} else if name := strings.TrimSpace(body.TargetUsername); name != "" {
		if idx := findSeatByName(room, name); idx >= 0 {
			targetUID = room.Seats[idx].UID
			targetName = room.Seats[idx].Username
		} else if idx := findSpectatorByName(room, name); idx >= 0 {
			targetUID = room.Spectators[idx].UID
			targetName = room.Spectators[idx].Username
		}
	}

	if targetUID == "" {
		write(w, http.StatusNotFound, Json{"message": "Could not find the player to swap with"})
		return
	}
	if targetUID == session.ID {
		write(w, http.StatusBadRequest, Json{"message": "You cannot request a swap with yourself"})
		return
	}

	room.PendingSwap = &lobbySwapRequest{
		ID:        "swap-" + randomID(),
		FromUID:   session.ID,
		FromName:  callerName,
		ToUID:     targetUID,
		ToName:    targetName,
		CreatedAt: now,
	}
	api.lobby.touchRoomLocked(room, now)
	write(w, http.StatusOK, api.lobby.viewLocked(room, session.ID))
}

func (api *API) swapRespondHandler(w http.ResponseWriter, r *http.Request) {
	roomID := strings.TrimSpace(r.PathValue("id"))
	session, ok := api.requireRoomSession(w, r, roomID)
	if !ok {
		return
	}

	var body swapRespondRequest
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
	if room.Started {
		write(w, http.StatusConflict, Json{"message": "Seats cannot be swapped during an active match"})
		return
	}
	swap := room.PendingSwap
	if swap == nil {
		write(w, http.StatusNotFound, Json{"message": "There is no pending swap request"})
		return
	}
	if swap.FromUID != session.ID && swap.ToUID != session.ID {
		write(w, http.StatusForbidden, Json{"message": "This swap request belongs to other players"})
		return
	}

	if !body.Accept {
		room.PendingSwap = nil
		api.lobby.touchRoomLocked(room, now)
		write(w, http.StatusOK, api.lobby.viewLocked(room, session.ID))
		return
	}
	if swap.ToUID != session.ID {
		write(w, http.StatusForbidden, Json{"message": "Waiting for " + swap.ToName + " to accept or decline"})
		return
	}

	fromSeatIdx := findSeat(room, swap.FromUID)
	toSeatIdx := findSeat(room, swap.ToUID)
	fromSpecIdx := findSpectatorIndex(room, swap.FromUID)
	toSpecIdx := findSpectatorIndex(room, swap.ToUID)

	switch {
	case fromSeatIdx >= 0 && toSeatIdx >= 0:
		room.Seats[fromSeatIdx], room.Seats[toSeatIdx] = room.Seats[toSeatIdx], room.Seats[fromSeatIdx]
	case fromSpecIdx >= 0 && toSeatIdx >= 0:
		spec := room.Spectators[fromSpecIdx]
		seat := room.Seats[toSeatIdx]
		room.Spectators[fromSpecIdx] = &lobbySpectator{
			UID:      seat.UID,
			Username: seat.Username,
			Avatar:   seat.Avatar,
			LastDeck: cloneDeck(seat.Deck),
			JoinedAt: now,
		}
		room.Seats[toSeatIdx] = &lobbySeat{
			UID:      spec.UID,
			Username: spec.Username,
			Avatar:   spec.Avatar,
			Deck:     cloneDeck(spec.LastDeck),
			Ready:    len(spec.LastDeck) == roomDeckSize,
			JoinedAt: now,
		}
	case fromSeatIdx >= 0 && toSpecIdx >= 0:
		seat := room.Seats[fromSeatIdx]
		spec := room.Spectators[toSpecIdx]
		room.Spectators[toSpecIdx] = &lobbySpectator{
			UID:      seat.UID,
			Username: seat.Username,
			Avatar:   seat.Avatar,
			LastDeck: cloneDeck(seat.Deck),
			JoinedAt: now,
		}
		room.Seats[fromSeatIdx] = &lobbySeat{
			UID:      spec.UID,
			Username: spec.Username,
			Avatar:   spec.Avatar,
			Deck:     cloneDeck(spec.LastDeck),
			Ready:    len(spec.LastDeck) == roomDeckSize,
			JoinedAt: now,
		}
	default:
		room.PendingSwap = nil
		write(w, http.StatusConflict, Json{"message": "One of the players is no longer available for the swap"})
		return
	}

	room.PendingSwap = nil
	api.lobby.touchRoomLocked(room, now)
	write(w, http.StatusOK, api.lobby.viewLocked(room, session.ID))
}

func (api *API) leaveRoomHandler(w http.ResponseWriter, r *http.Request) {
	roomID := strings.TrimSpace(r.PathValue("id"))
	session, ok := api.requireRoomSession(w, r, roomID)
	if !ok {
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

	if specIdx := findSpectatorIndex(room, session.ID); specIdx >= 0 {
		room.Spectators = append(room.Spectators[:specIdx], room.Spectators[specIdx+1:]...)
		clearPendingSwapForUID(room, session.ID)
		if room.HostID == session.ID {
			promoteHostLocked(room)
		}
		if occupiedSeats(room) == 0 && len(room.Spectators) == 0 {
			delete(api.lobby.rooms, roomID)
		} else if !room.Started {
			api.lobby.touchRoomLocked(room, now)
		}
		w.WriteHeader(http.StatusNoContent)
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
	clearPendingSwapForUID(room, session.ID)

	if room.HostID == session.ID {
		promoteHostLocked(room)
	}
	if occupiedHumanSeats(room) == 0 && len(room.Spectators) == 0 {
		delete(api.lobby.rooms, roomID)
	} else {
		api.lobby.touchRoomLocked(room, now)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (api *API) startRoomHandler(w http.ResponseWriter, r *http.Request) {
	roomID := strings.TrimSpace(r.PathValue("id"))
	session, ok := api.requireRoomSession(w, r, roomID)
	if !ok {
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
	if occupiedHumanSeats(room) == 0 {
		write(w, http.StatusConflict, Json{"message": "At least one human player must be seated to start the match"})
		return
	}
	activeMatches := api.matchSystem.Matches.Iter()
	if len(activeMatches) >= api.cfg.MaxActiveMatches {
		write(w, http.StatusServiceUnavailable, Json{"message": "Server match capacity reached; please try again shortly"})
		return
	}
	botsInRoom, _ := roomBotSummary(room)
	if botsInRoom > 0 {
		activeBotMatches := 0
		for _, am := range activeMatches {
			if am.HasBots() {
				activeBotMatches++
			}
		}
		if activeBotMatches >= api.cfg.MaxConcurrentBotMatches {
			write(w, http.StatusServiceUnavailable, Json{"message": "Bot match capacity reached; please try again shortly"})
			return
		}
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
		if !seat.IsBot && !seat.Ready {
			write(w, http.StatusConflict, Json{"message": seat.Username + " has not marked ready yet"})
			return
		}
		seats[i] = match.SeatConfig{
			UID:           seat.UID,
			AccountID:     seat.AccountID,
			Username:      seat.Username,
			Avatar:        seat.Avatar,
			Deck:          cloneDeck(seat.Deck),
			DeckName:      seat.DeckName,
			IsBot:         seat.IsBot,
			BotDifficulty: seat.BotDifficulty,
		}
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
		m.Seats[0].Avatar = seats[0].Avatar
		m.Seats[0].AccountID = seats[0].AccountID
		m.Seats[0].DeckName = seats[0].DeckName
		m.Seats[0].IsBot = seats[0].IsBot
		m.Seats[0].BotDifficulty = seats[0].BotDifficulty
		m.Seats[2].Avatar = seats[1].Avatar
		m.Seats[2].AccountID = seats[1].AccountID
		m.Seats[2].DeckName = seats[1].DeckName
		m.Seats[2].IsBot = seats[1].IsBot
		m.Seats[2].BotDifficulty = seats[1].BotDifficulty
	} else {
		m = api.matchSystem.NewTeamMatch(
			room.Name,
			seats,
			false,
			match.FormatDescriptor{ID: "team-combat-2v2", Name: "Team Combat 2v2"},
			seats[0].UID,
		)
	}

	preset := room.TurnTimer
	dur := room.TurnDuration
	if preset == "" {
		preset = match.TimerPresetDefault
		dur = 90 * time.Second
	}
	m.SetTurnTimer(preset, dur)
	m.SpectatorRevealHands = room.SpectatorRevealHands
	m.EnableArenaRules()
	m.SetOnMatchEnded(func(matchID string) {
		api.lobby.resetAfterMatch(roomID, matchID)
	})
	if m.HasBots() {
		delayMin, delayMax := api.botDelayRange()
		m.SetBotConfig(delayMin, delayMax, 0)
		m.InitializeBots()
	}

	room.Started = true
	room.MatchID = m.ID
	room.StartedAt = now
	room.PendingSwap = nil
	api.lobby.touchRoomLocked(room, now)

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
	spec := findSpectator(room, session.ID)
	allowSpectators := room.AllowSpectators
	matchID := room.MatchID
	username := session.Username
	avatar := session.Avatar
	isSpectator := false
	seatNumber := 0

	if seatIndex >= 0 {
		username = room.Seats[seatIndex].Username
		avatar = room.Seats[seatIndex].Avatar
		seatNumber = seatIndex + 1
	} else if spec != nil {
		if !allowSpectators {
			api.lobby.mu.Unlock()
			write(w, http.StatusForbidden, Json{"message": "Spectators are disabled in this room"})
			return
		}
		username = spec.Username
		avatar = spec.Avatar
		isSpectator = true
	} else {
		api.lobby.mu.Unlock()
		write(w, http.StatusForbidden, Json{"message": "You are not seated in this room"})
		return
	}
	api.lobby.mu.Unlock()

	if _, ok := api.matchSystem.Matches.Find(matchID); !ok {
		write(w, http.StatusGone, Json{"message": "That match is no longer running"})
		return
	}

	duelToken, err := signDuelToken(matchID, session.ID, username, avatar)
	if err != nil {
		logrus.Errorf("Could not sign a duel token: %v", err)
		write(w, http.StatusInternalServerError, Json{"message": "The server could not prepare your seat"})
		return
	}
	write(w, http.StatusOK, roomTokenResponse{
		MatchID:   matchID,
		DuelToken: duelToken,
		Username:  username,
		Avatar:    avatar,
		Seat:      seatNumber,
		Spectator: isSpectator,
	})
}

func (api *API) spectateRoomHandler(w http.ResponseWriter, r *http.Request) {
	roomID := strings.TrimSpace(r.PathValue("id"))
	if lobbyRateLimited(w, r, "spectate-room", 120, 10*time.Minute) {
		return
	}

	var viewerID string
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
	if !room.AllowSpectators {
		api.lobby.mu.Unlock()
		write(w, http.StatusForbidden, Json{"message": "Spectators are disabled in this room"})
		return
	}
	if viewerID != "" && findSeat(room, viewerID) >= 0 {
		api.lobby.mu.Unlock()
		write(w, http.StatusForbidden, Json{"message": "Seated players cannot join their own match as a spectator"})
		return
	}
	if !room.Started {
		api.lobby.mu.Unlock()
		write(w, http.StatusConflict, Json{"message": "The match has not started yet"})
		return
	}
	matchID := room.MatchID
	uid := "spectator-" + randomID()
	username := "Spectator"
	avatar := "default"
	if viewerID != "" {
		if spec := findSpectator(room, viewerID); spec != nil {
			uid = spec.UID
			username = spec.Username
			avatar = spec.Avatar
		}
	} else if len(room.Spectators) >= room.MaxSpectators {
		api.lobby.mu.Unlock()
		write(w, http.StatusConflict, Json{"message": "Spectator slots in this room are full"})
		return
	}
	api.lobby.mu.Unlock()

	if _, ok := api.matchSystem.Matches.Find(matchID); !ok {
		write(w, http.StatusGone, Json{"message": "That match is no longer running"})
		return
	}

	duelToken, err := signDuelToken(matchID, uid, username, avatar)
	if err != nil {
		logrus.Errorf("Could not sign a spectator token: %v", err)
		write(w, http.StatusInternalServerError, Json{"message": "The server could not prepare the spectator seat"})
		return
	}
	write(w, http.StatusOK, roomTokenResponse{
		MatchID:   matchID,
		DuelToken: duelToken,
		Username:  username,
		Avatar:    avatar,
		Spectator: true,
	})
}

func (api *API) healthHandler(w http.ResponseWriter, r *http.Request) {
	setNoStoreHeaders(w)
	api.lobby.mu.Lock()
	api.lobby.pruneLocked(time.Now())
	roomCount := len(api.lobby.rooms)
	api.lobby.mu.Unlock()

	write(w, http.StatusOK, Json{
		"status":         "ok",
		"appName":        internal.AppName,
		"version":        internal.Version,
		"displayVersion": internal.DisplayVersion,
		"authEnabled":    api.cfg.AuthEnabled,
		"localDev":       os.Getenv("local_dev") == "true",
		"webReady":       hasRealWebBuild(),
		"cards":          len(GetCache()),
		"rooms":          roomCount,
		"time":           time.Now().Unix(),
	})
}
