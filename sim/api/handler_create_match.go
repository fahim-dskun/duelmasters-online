package api

import (
	"duel-masters/flags"
	"duel-masters/game/match"
	"encoding/json"
	"math/rand"
	"net/http"
	"strings"

	"github.com/sindreslungaard/assert"
)

type matchReqBody struct {
	// players enables 2v2. Order: A1, A2, B1, B2. When omitted, the
	// original host/guest request remains supported for 1v1 clients.
	Players       []match.SeatConfig `json:"players"`
	HostID        string             `json:"hostId" binding:"required"`
	HostUsername  string             `json:"hostUsername" binding:"required"`
	HostDeck      []string           `json:"hostDeck" binding:"required"`
	GuestID       string             `json:"guestId" binding:"required"`
	GuestUsername string             `json:"guestUsername" binding:"required"`
	GuestDeck     []string           `json:"guestDeck" binding:"required"`
	Name          string             `json:"name" binding:"max=50"`
	Visibility    string             `json:"visibility" binding:"required"`
	// FormatID and FormatName are opaque to the simulator. It stores them on
	// the match and reports them back in match summaries and the duel result
	// webhook so the caller can identify the match's format.
	FormatID         string `json:"formatId" binding:"max=100"`
	FormatName       string `json:"formatName" binding:"max=80"`
	StartingPlayerID string `json:"startingPlayerId"`
}

var defaultMatchNames = []string{
	"Kettou Da!",
	"I challenge you!",
	"Ikuzo!",
	"I'm ready!",
	"Koi!",
	"Bring it on!",
}

func (api *API) createMatchHandler(w http.ResponseWriter, r *http.Request) {
	if !authorizeServerRequest(w, r) {
		return
	}

	if !flags.NewMatchesEnabled {
		write(w, http.StatusForbidden, Json{"message": "Match creation has been disabled"})
		return
	}

	var body matchReqBody

	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		write(w, http.StatusBadRequest, Json{"message": err.Error()})
		return
	}

	isTeamDuel := body.Players != nil
	if isTeamDuel {
		if len(body.Players) != 4 {
			write(w, http.StatusBadRequest, Json{"message": "2v2 requires exactly four player seats"})
			return
		}
		seen := make(map[string]bool)
		for i, seat := range body.Players {
			seat.UID = strings.TrimSpace(seat.UID)
			seat.Username = strings.TrimSpace(seat.Username)
			if seat.UID == "" || seat.Username == "" || seen[seat.UID] {
				write(w, http.StatusBadRequest, Json{"message": "each of the four players needs a unique userId and nonempty username"})
				return
			}
			seen[seat.UID] = true
			if len(seat.Deck) != 40 {
				write(w, http.StatusBadRequest, Json{"message": "each player must supply a 40-card deck"})
				return
			}
			copies := make(map[string]int)
			for _, id := range seat.Deck {
				if strings.TrimSpace(id) == "" {
					write(w, http.StatusBadRequest, Json{"message": "deck contains an empty card id"})
					return
				}
				if _, err := match.CardCtor(id); err != nil {
					write(w, http.StatusBadRequest, Json{"message": "deck contains an unknown card id"})
					return
				}
				copies[id]++
				if copies[id] > 4 {
					write(w, http.StatusBadRequest, Json{"message": "maximum four copies per card in each deck"})
					return
				}
			}
			body.Players[i] = seat
		}
	}
	body.HostUsername = strings.TrimSpace(body.HostUsername)
	body.GuestUsername = strings.TrimSpace(body.GuestUsername)
	if !isTeamDuel && (body.HostUsername == "" || body.GuestUsername == "") {
		write(w, http.StatusBadRequest, Json{"message": "hostUsername and guestUsername are required"})
		return
	}

	if !isTeamDuel && (body.HostDeck == nil || body.GuestDeck == nil) {
		write(w, http.StatusBadRequest, Json{"message": "hostDeck and guestDeck are required"})
		return
	}

	name, err := assert.Is(body.Name).MaxLen(50).String()

	if err != nil {
		write(w, http.StatusBadRequest, Json{"message": err.Error()})
		return
	}

	formatID, err := assert.Is(strings.TrimSpace(body.FormatID)).MaxLen(100).String()

	if err != nil {
		write(w, http.StatusBadRequest, Json{"message": err.Error()})
		return
	}

	formatName, err := assert.Is(strings.TrimSpace(body.FormatName)).MaxLen(80).String()

	if err != nil {
		write(w, http.StatusBadRequest, Json{"message": err.Error()})
		return
	}

	startingPlayerID := strings.TrimSpace(body.StartingPlayerID)
	allowedStarter := startingPlayerID == "" || startingPlayerID == body.HostID || startingPlayerID == body.GuestID
	if isTeamDuel {
		allowedStarter = startingPlayerID == ""
		for _, p := range body.Players {
			if p.UID == startingPlayerID {
				allowedStarter = true
			}
		}
	}
	if !allowedStarter {
		write(w, http.StatusBadRequest, Json{"message": "startingPlayerId must identify a participant"})
		return
	}

	visible := true
	if body.Visibility == "private" {
		visible = false
	}

	if name == "" {
		name = defaultMatchNames[rand.Intn(len(defaultMatchNames))]
	}

	format := match.FormatDescriptor{
		ID:   formatID,
		Name: formatName,
	}

	var m *match.Match
	if isTeamDuel {
		seats := [4]match.SeatConfig{}
		copy(seats[:], body.Players)
		m = api.matchSystem.NewTeamMatch(name, seats, visible, format, startingPlayerID)
	} else {
		m = api.matchSystem.NewMatch(name, body.HostID, body.HostUsername, body.HostDeck,
			body.GuestID, body.GuestUsername, body.GuestDeck, visible, false, format, startingPlayerID)
	}

	write(w, http.StatusOK, m)
}
