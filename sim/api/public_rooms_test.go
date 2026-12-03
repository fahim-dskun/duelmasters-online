package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"duel-masters/game/match"
)

func TestPublicRoomDirectory(t *testing.T) {
	t.Setenv("secret", "public-room-test-secret")
	api := New(match.NewSystem())
	create := func(name, mode string, visibility *bool) roomResponse {
		t.Helper()
		body := map[string]any{"username": name, "mode": mode, "deck": lobbyTestDeck(name)}
		if visibility != nil {
			body["public"] = *visibility
		}
		r := lobbyRequest(t, api.createRoomHandler, http.MethodPost, "/api/rooms", body, "", "10.90.0.1", "")
		if r.Code != http.StatusCreated {
			t.Fatalf("create: %d %s", r.Code, r.Body.String())
		}
		return decodeRoomResponse(t, r)
	}
	public := true
	private := false
	hidden := create("Hidden", "1v1", nil)
	explicit := create("Private", "2v2", &private)
	solo := create("Solo", "1v1", &public)
	team := create("Team", "2v2", &public)
	expired := create("Expired", "2v2", &public)
	if hidden.Room.Public || explicit.Room.Public || !solo.Room.Public || !team.Room.Public {
		t.Fatal("wrong visibility")
	}
	api.lobby.mu.Lock()
	api.lobby.rooms[expired.Room.ID].CreatedAt = time.Now().Add(-7 * time.Hour)
	api.lobby.mu.Unlock()
	list := func() map[string]publicRoomSummary {
		t.Helper()
		r := lobbyRequest(t, api.listPublicRoomsHandler, http.MethodGet, "/api/rooms", nil, "", "10.90.0.2", "")
		if r.Code != http.StatusOK || r.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("list: %d %s", r.Code, r.Body.String())
		}
		for _, forbidden := range []string{"\"token\"", "\"yourDeck\"", "\"seats\"", "lobby-test-card", hidden.Room.ID, explicit.Room.ID, expired.Room.ID} {
			if strings.Contains(r.Body.String(), forbidden) {
				t.Fatalf("directory leaks %q: %s", forbidden, r.Body.String())
			}
		}
		var rows []publicRoomSummary
		if err := json.Unmarshal(r.Body.Bytes(), &rows); err != nil {
			t.Fatal(err)
		}
		result := map[string]publicRoomSummary{}
		for _, row := range rows {
			result[row.ID] = row
		}
		return result
	}
	rows := list()
	if len(rows) != 2 || rows[solo.Room.ID].MaxPlayers != 2 || rows[team.Room.ID].MaxPlayers != 4 || rows[solo.Room.ID].Mode != "1v1" || rows[team.Room.ID].Mode != "2v2" {
		t.Fatalf("unexpected rooms: %+v", rows)
	}
	join := func(id, name string) roomResponse {
		t.Helper()
		r := lobbyRequest(t, api.joinRoomHandler, http.MethodPost, "/api/rooms/"+id+"/join", map[string]any{"username": name, "deck": lobbyTestDeck(name)}, "", "10.90.0.3", id)
		if r.Code != http.StatusOK {
			t.Fatalf("join %d: %s", r.Code, r.Body.String())
		}
		return decodeRoomResponse(t, r)
	}
	guest := join(solo.Room.ID, "Guest")
	if len(list()) != 1 {
		t.Fatal("full room still listed")
	}
	r := lobbyRequest(t, api.leaveRoomHandler, http.MethodDelete, "/api/rooms/"+solo.Room.ID+"/seat", nil, guest.Token, "10.90.0.3", solo.Room.ID)
	if r.Code != http.StatusNoContent || len(list()) != 2 {
		t.Fatal("vacancy did not reopen")
	}
	join(solo.Room.ID, "Guest2")
	r = lobbyRequest(t, api.startRoomHandler, http.MethodPost, "/api/rooms/"+solo.Room.ID+"/start", nil, solo.Token, "10.90.0.1", solo.Room.ID)
	if r.Code != http.StatusOK || len(list()) != 1 {
		t.Fatalf("start %d: %s", r.Code, r.Body.String())
	}
	// Private rooms remain accessible by their code, not discoverable.
	join(hidden.Room.ID, "Invited")
	r = lobbyRequest(t, api.leaveRoomHandler, http.MethodDelete, "/api/rooms/"+team.Room.ID+"/seat", nil, team.Token, "10.90.0.1", team.Room.ID)
	if r.Code != http.StatusNoContent || len(list()) != 0 {
		t.Fatal("empty room not removed")
	}
}
