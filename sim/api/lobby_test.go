package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"duel-masters/game/match"
)

var registerLobbyCards sync.Once

func lobbyTestDeck(prefix string) []string {
	registerLobbyCards.Do(func() {
		for i := 0; i < 10; i++ {
			id := fmt.Sprintf("lobby-test-card-%d", i)
			match.AddCard(id, func(c *match.Card) {
				c.Name = "Lobby test card"
				c.Civs = []string{"fire"}
				c.ManaCost = 1
			})
		}
	})

	deck := make([]string, 0, roomDeckSize)
	for i := 0; i < 10; i++ {
		for copies := 0; copies < maxCopiesPerCard; copies++ {
			deck = append(deck, fmt.Sprintf("lobby-test-card-%d", i))
		}
	}
	return deck
}

func lobbyRequest(
	t *testing.T,
	handler http.HandlerFunc,
	method string,
	target string,
	body any,
	token string,
	ip string,
	roomID string,
) *httptest.ResponseRecorder {
	t.Helper()

	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
	}

	request := httptest.NewRequest(method, target, bytes.NewReader(payload))
	request.RemoteAddr = ip + ":43210"
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	if roomID != "" {
		request.SetPathValue("id", roomID)
	}
	recorder := httptest.NewRecorder()
	handler(recorder, request)
	return recorder
}

func decodeRoomResponse(t *testing.T, recorder *httptest.ResponseRecorder) roomResponse {
	t.Helper()
	var response roomResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("could not decode room response %q: %v", recorder.Body.String(), err)
	}
	return response
}

func TestLobbyFullFlow(t *testing.T) {
	t.Setenv("secret", "lobby-test-secret")

	system := match.NewSystem()
	api := New(system)

	create := lobbyRequest(t, api.createRoomHandler, http.MethodPost, "/api/rooms",
		map[string]any{"username": "Alice", "deck": lobbyTestDeck("alice")}, "", "10.1.0.1", "")
	if create.Code != http.StatusCreated {
		t.Fatalf("create room returned %d: %s", create.Code, create.Body.String())
	}
	created := decodeRoomResponse(t, create)
	if created.Token == "" || created.Room.ID == "" {
		t.Fatal("create room did not return an id and room token")
	}
	if created.Room.YourSeat != 1 || !created.Room.IsHost || created.Room.PlayerCount != 1 {
		t.Fatalf("unexpected host room view: %#v", created.Room)
	}
	roomID := created.Room.ID

	joiners := []struct {
		name string
		ip   string
		deck []string
	}{
		{"Bob", "10.1.0.2", lobbyTestDeck("bob")},
		{"Cara", "10.1.0.3", lobbyTestDeck("cara")},
		{"Dave", "10.1.0.4", lobbyTestDeck("dave")},
	}
	tokens := []string{created.Token}
	for i, joiner := range joiners {
		recorder := lobbyRequest(t, api.joinRoomHandler, http.MethodPost,
			"/api/rooms/"+roomID+"/join", map[string]any{"username": joiner.name, "deck": joiner.deck},
			"", joiner.ip, roomID)
		if recorder.Code != http.StatusOK {
			t.Fatalf("join %s returned %d: %s", joiner.name, recorder.Code, recorder.Body.String())
		}
		joined := decodeRoomResponse(t, recorder)
		if joined.Room.YourSeat != i+2 {
			t.Fatalf("%s expected seat %d, got %d", joiner.name, i+2, joined.Room.YourSeat)
		}
		tokens = append(tokens, joined.Token)
	}

	duplicate := lobbyRequest(t, api.joinRoomHandler, http.MethodPost,
		"/api/rooms/"+roomID+"/join", map[string]any{"username": "alice"}, "", "10.1.0.5", roomID)
	if duplicate.Code != http.StatusConflict {
		t.Fatalf("duplicate name returned %d, expected %d", duplicate.Code, http.StatusConflict)
	}

	full := lobbyRequest(t, api.joinRoomHandler, http.MethodPost,
		"/api/rooms/"+roomID+"/join", map[string]any{"username": "Eve"}, "", "10.1.0.6", roomID)
	if full.Code != http.StatusConflict {
		t.Fatalf("fifth player returned %d, expected %d", full.Code, http.StatusConflict)
	}

	start := lobbyRequest(t, api.startRoomHandler, http.MethodPost,
		"/api/rooms/"+roomID+"/start", nil, tokens[1], "10.1.0.2", roomID)
	if start.Code != http.StatusForbidden {
		t.Fatalf("non-host start returned %d, expected %d", start.Code, http.StatusForbidden)
	}

	start = lobbyRequest(t, api.startRoomHandler, http.MethodPost,
		"/api/rooms/"+roomID+"/start", nil, tokens[0], "10.1.0.1", roomID)
	if start.Code != http.StatusOK {
		t.Fatalf("host start returned %d: %s", start.Code, start.Body.String())
	}
	var started lobbyRoomView
	if err := json.Unmarshal(start.Body.Bytes(), &started); err != nil {
		t.Fatal(err)
	}
	if !started.Started || started.MatchID == "" {
		t.Fatalf("room did not start: %#v", started)
	}
	if matches := system.Matches.Iter(); len(matches) != 1 || matches[0].ID != started.MatchID {
		t.Fatalf("lobby did not create exactly one match: %#v", matches)
	}
	defer func() {
		for _, m := range system.Matches.Iter() {
			m.Dispose()
		}
	}()

	for i, token := range tokens {
		recorder := lobbyRequest(t, api.roomTokenHandler, http.MethodPost,
			"/api/rooms/"+roomID+"/token", nil, token, fmt.Sprintf("10.1.1.%d", i+1), roomID)
		if recorder.Code != http.StatusOK {
			t.Fatalf("seat %d token returned %d: %s", i+1, recorder.Code, recorder.Body.String())
		}
		var response roomTokenResponse
		if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		if response.MatchID != started.MatchID || response.DuelToken == "" || response.Seat != i+1 {
			t.Fatalf("seat %d got an unexpected match token: %#v", i+1, response)
		}
	}

	spectate := lobbyRequest(t, api.spectateRoomHandler, http.MethodPost,
		"/api/rooms/"+roomID+"/spectate", nil, "", "10.1.2.1", roomID)
	if spectate.Code != http.StatusOK {
		t.Fatalf("spectate returned %d: %s", spectate.Code, spectate.Body.String())
	}
	var spectator roomTokenResponse
	if err := json.Unmarshal(spectate.Body.Bytes(), &spectator); err != nil {
		t.Fatal(err)
	}
	if !spectator.Spectator || spectator.DuelToken == "" || spectator.MatchID != started.MatchID {
		t.Fatalf("unexpected spectator token: %#v", spectator)
	}

	view := lobbyRequest(t, api.getRoomHandler, http.MethodGet,
		"/api/rooms/"+roomID, nil, tokens[1], "10.1.3.1", roomID)
	if view.Code != http.StatusOK {
		t.Fatalf("room view returned %d: %s", view.Code, view.Body.String())
	}
	var bobView lobbyRoomView
	if err := json.Unmarshal(view.Body.Bytes(), &bobView); err != nil {
		t.Fatal(err)
	}
	if bobView.YourSeat != 2 || len(bobView.YourDeck) != roomDeckSize {
		t.Fatalf("room view did not include Bob's private seat data: %#v", bobView)
	}
	if strings.Contains(view.Body.String(), `"deck"`) {
		t.Fatal("public room view leaked a deck field")
	}
}

func TestLobbyRejectsInvalidNamesAndDecks(t *testing.T) {
	t.Setenv("secret", "lobby-test-secret")
	api := New(match.NewSystem())

	validDeck := lobbyTestDeck("validation")
	invalidDecks := []struct {
		name string
		deck []string
	}{
		{"too short", validDeck[:39]},
		{"unknown card", append(append([]string{}, validDeck[:39]...), "not-a-card")},
		{"too many copies", func() []string {
			deck := make([]string, 0, roomDeckSize)
			for i := 0; i < roomDeckSize; i++ {
				deck = append(deck, "lobby-test-card-0")
			}
			return deck
		}()},
	}
	for i, test := range invalidDecks {
		recorder := lobbyRequest(t, api.createRoomHandler, http.MethodPost, "/api/rooms",
			map[string]any{"username": "Player", "deck": test.deck}, "", fmt.Sprintf("10.2.0.%d", i+1), "")
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("%s returned %d, expected %d: %s", test.name, recorder.Code, http.StatusBadRequest, recorder.Body.String())
		}
	}

	for i, username := range []string{"", "   ", strings.Repeat("x", maxUsernameLength+1), "Server", "Spectator", "bad\x00name"} {
		recorder := lobbyRequest(t, api.createRoomHandler, http.MethodPost, "/api/rooms",
			map[string]any{"username": username}, "", fmt.Sprintf("10.2.1.%d", i+1), "")
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("username %q returned %d, expected %d", username, recorder.Code, http.StatusBadRequest)
		}
	}
}

func TestLobbyDeckUpdateAndLeave(t *testing.T) {
	t.Setenv("secret", "lobby-test-secret")
	api := New(match.NewSystem())

	created := lobbyRequest(t, api.createRoomHandler, http.MethodPost, "/api/rooms",
		map[string]any{"username": "Host"}, "", "10.3.0.1", "")
	if created.Code != http.StatusCreated {
		t.Fatalf("create room returned %d: %s", created.Code, created.Body.String())
	}
	room := decodeRoomResponse(t, created)

	update := lobbyRequest(t, api.updateDeckHandler, http.MethodPut,
		"/api/rooms/"+room.Room.ID+"/deck", map[string]any{"deck": lobbyTestDeck("update")},
		room.Token, "10.3.0.1", room.Room.ID)
	if update.Code != http.StatusOK {
		t.Fatalf("deck update returned %d: %s", update.Code, update.Body.String())
	}
	var updated lobbyRoomView
	if err := json.Unmarshal(update.Body.Bytes(), &updated); err != nil {
		t.Fatal(err)
	}
	if !updated.Seats[0].Ready || len(updated.YourDeck) != roomDeckSize {
		t.Fatalf("deck update did not mark the seat ready: %#v", updated)
	}

	second := lobbyRequest(t, api.joinRoomHandler, http.MethodPost,
		"/api/rooms/"+room.Room.ID+"/join", map[string]any{"username": "Second"}, "", "10.3.0.2", room.Room.ID)
	if second.Code != http.StatusOK {
		t.Fatalf("second join returned %d: %s", second.Code, second.Body.String())
	}
	secondRoom := decodeRoomResponse(t, second)

	leave := lobbyRequest(t, api.leaveRoomHandler, http.MethodDelete,
		"/api/rooms/"+room.Room.ID+"/seat", nil, room.Token, "10.3.0.1", room.Room.ID)
	if leave.Code != http.StatusNoContent {
		t.Fatalf("host leave returned %d: %s", leave.Code, leave.Body.String())
	}

	view := lobbyRequest(t, api.getRoomHandler, http.MethodGet,
		"/api/rooms/"+room.Room.ID, nil, secondRoom.Token, "10.3.0.2", room.Room.ID)
	if view.Code != http.StatusOK {
		t.Fatalf("room view after leave returned %d: %s", view.Code, view.Body.String())
	}
	var afterLeave lobbyRoomView
	if err := json.Unmarshal(view.Body.Bytes(), &afterLeave); err != nil {
		t.Fatal(err)
	}
	if afterLeave.Seats[0].Occupied || afterLeave.PlayerCount != 1 {
		t.Fatalf("host seat was not removed: %#v", afterLeave)
	}
	if !afterLeave.IsHost || afterLeave.YourSeat != 2 {
		t.Fatalf("host was not promoted to the remaining player: %#v", afterLeave)
	}
}

func TestLobby1v1Flow(t *testing.T) {
	t.Setenv("secret", "lobby-test-secret")

	system := match.NewSystem()
	api := New(system)

	invalidMode := lobbyRequest(t, api.createRoomHandler, http.MethodPost, "/api/rooms",
		map[string]any{"username": "Alice", "mode": "3v3"}, "", "10.4.0.0", "")
	if invalidMode.Code != http.StatusBadRequest {
		t.Fatalf("invalid mode returned %d, expected %d", invalidMode.Code, http.StatusBadRequest)
	}

	create := lobbyRequest(t, api.createRoomHandler, http.MethodPost, "/api/rooms",
		map[string]any{"username": "Alice", "deck": lobbyTestDeck("alice"), "mode": "1v1"}, "", "10.4.0.1", "")
	if create.Code != http.StatusCreated {
		t.Fatalf("create 1v1 room returned %d: %s", create.Code, create.Body.String())
	}
	created := decodeRoomResponse(t, create)
	if created.Room.Mode != "1v1" || created.Room.MaxPlayers != 2 || len(created.Room.Seats) != 2 {
		t.Fatalf("unexpected 1v1 room view: %#v", created.Room)
	}
	roomID := created.Room.ID

	tooEarly := lobbyRequest(t, api.startRoomHandler, http.MethodPost,
		"/api/rooms/"+roomID+"/start", nil, created.Token, "10.4.0.1", roomID)
	if tooEarly.Code != http.StatusConflict {
		t.Fatalf("starting 1v1 room with 1 player returned %d, expected %d", tooEarly.Code, http.StatusConflict)
	}

	join2 := lobbyRequest(t, api.joinRoomHandler, http.MethodPost,
		"/api/rooms/"+roomID+"/join", map[string]any{"username": "Bob", "deck": lobbyTestDeck("bob")},
		"", "10.4.0.2", roomID)
	if join2.Code != http.StatusOK {
		t.Fatalf("second player join returned %d: %s", join2.Code, join2.Body.String())
	}
	joined := decodeRoomResponse(t, join2)
	if joined.Room.YourSeat != 2 || joined.Room.Seats[1].Team != 1 {
		t.Fatalf("unexpected second seat in 1v1 room: %#v", joined.Room)
	}

	third := lobbyRequest(t, api.joinRoomHandler, http.MethodPost,
		"/api/rooms/"+roomID+"/join", map[string]any{"username": "Cara", "deck": lobbyTestDeck("cara")},
		"", "10.4.0.3", roomID)
	if third.Code != http.StatusConflict {
		t.Fatalf("third player in 1v1 room returned %d, expected %d", third.Code, http.StatusConflict)
	}

	start := lobbyRequest(t, api.startRoomHandler, http.MethodPost,
		"/api/rooms/"+roomID+"/start", nil, created.Token, "10.4.0.1", roomID)
	if start.Code != http.StatusOK {
		t.Fatalf("host start 1v1 returned %d: %s", start.Code, start.Body.String())
	}
	var started lobbyRoomView
	if err := json.Unmarshal(start.Body.Bytes(), &started); err != nil {
		t.Fatal(err)
	}
	if !started.Started || started.MatchID == "" {
		t.Fatalf("1v1 room did not start: %#v", started)
	}
	matches := system.Matches.Iter()
	if len(matches) != 1 || matches[0].ID != started.MatchID || matches[0].TeamDuel {
		t.Fatalf("expected one 1v1 match, got %#v", matches)
	}
	defer matches[0].Dispose()

	for i, token := range []string{created.Token, joined.Token} {
		recorder := lobbyRequest(t, api.roomTokenHandler, http.MethodPost,
			"/api/rooms/"+roomID+"/token", nil, token, fmt.Sprintf("10.4.1.%d", i+1), roomID)
		if recorder.Code != http.StatusOK {
			t.Fatalf("seat %d token returned %d: %s", i+1, recorder.Code, recorder.Body.String())
		}
		var resp roomTokenResponse
		if err := json.Unmarshal(recorder.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		if resp.MatchID != started.MatchID || resp.DuelToken == "" || resp.Seat != i+1 {
			t.Fatalf("unexpected 1v1 token response: %#v", resp)
		}
	}
}
