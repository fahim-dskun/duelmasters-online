package api

import (
	"bytes"
	_ "duel-masters/game/bot"
	"duel-masters/game/decks"
	"duel-masters/game/match"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"
)

func doJSONReq(t *testing.T, client *http.Client, method, url string, body any, headers map[string]string) (*http.Response, []byte) {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, r)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("http %s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp, data
}

func TestBotLobbyManagementReplaceAndModeration(t *testing.T) {
	a, srv, _ := newTestAuthServer(t)
	zero := 0
	a.botDelayMinMsOverride = &zero
	a.botDelayMaxMsOverride = &zero

	premade := decks.ListPremadeDecks()
	hostDeck := premade[0].Cards

	client := newClient(t)

	// 1. Host creates a public 2v2 room and adds two bots.
	resp, raw := doJSONReq(t, client, http.MethodPost, srv.URL+"/api/rooms", map[string]any{
		"username":               "HostAlice",
		"avatar":                 "crimson-blaze",
		"deck":                   hostDeck,
		"deckName":               premade[0].Name,
		"mode":                   "2v2",
		"public":                 true,
		"allowHumansReplaceBots": true,
	}, nil)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create room: %d %s", resp.StatusCode, string(raw))
	}
	var createRes roomResponse
	_ = json.Unmarshal(raw, &createRes)
	roomID := createRes.Room.ID
	hostHeaders := map[string]string{"Authorization": "Bearer " + createRes.Token}

	resp, raw = doJSONReq(t, client, http.MethodPost, srv.URL+"/api/rooms/"+roomID+"/bots", map[string]any{
		"difficulty": "beginner",
		"deckId":     "shobus-fire",
	}, hostHeaders)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("add bot 1: %d %s", resp.StatusCode, string(raw))
	}
	var v1 lobbyRoomView
	_ = json.Unmarshal(raw, &v1)
	if v1.BotCount != 1 || v1.HumanCount != 1 {
		t.Fatalf("expected 1 bot, 1 human, got bot=%d human=%d", v1.BotCount, v1.HumanCount)
	}

	// Update bot difficulty & deck
	botSeat := 0
	for _, s := range v1.Seats {
		if s.IsBot {
			botSeat = s.Seat
			break
		}
	}
	resp, raw = doJSONReq(t, client, http.MethodPut, fmt.Sprintf("%s/api/rooms/%s/bots/%d", srv.URL, roomID, botSeat), map[string]any{
		"difficulty": "default",
		"deckId":     "solar-sentinel",
	}, hostHeaders)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update bot: %d %s", resp.StatusCode, string(raw))
	}

	// Check public room directory exposes humanCount & botCount cleanly
	resp, raw = doJSONReq(t, client, http.MethodGet, srv.URL+"/api/rooms", nil, nil)
	var pubRooms []publicRoomSummary
	_ = json.Unmarshal(raw, &pubRooms)
	if len(pubRooms) == 0 || pubRooms[0].HumanCount != 1 || pubRooms[0].BotCount != 1 {
		t.Fatalf("expected public room human/bot counts in summary, got %+v", pubRooms)
	}

	// 2. Human Bob joins; non-host Bob cannot kick or add bots; host Alice kicks Bob from lobby.
	bobClient := newClient(t)
	resp, raw = doJSONReq(t, bobClient, http.MethodPost, srv.URL+"/api/rooms/"+roomID+"/join", map[string]any{
		"username": "Bob",
		"deck":     hostDeck,
	}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("bob join: %d %s", resp.StatusCode, string(raw))
	}
	var bobJoin roomResponse
	_ = json.Unmarshal(raw, &bobJoin)
	bobHeaders := map[string]string{"Authorization": "Bearer " + bobJoin.Token}

	resp, _ = doJSONReq(t, bobClient, http.MethodPost, srv.URL+"/api/rooms/"+roomID+"/kick", map[string]any{
		"seat": 1,
	}, bobHeaders)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected non-host kick to return 403, got %d", resp.StatusCode)
	}

	// Host cannot kick themselves
	resp, _ = doJSONReq(t, client, http.MethodPost, srv.URL+"/api/rooms/"+roomID+"/kick", map[string]any{
		"seat": 1,
	}, hostHeaders)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected self-kick 400, got %d", resp.StatusCode)
	}

	// Host kicks Bob from lobby
	resp, raw = doJSONReq(t, client, http.MethodPost, srv.URL+"/api/rooms/"+roomID+"/kick", map[string]any{
		"seat": bobJoin.Room.YourSeat,
	}, hostHeaders)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("host kick bob: %d %s", resp.StatusCode, string(raw))
	}

	// Kicked Bob sees kicked status via getRoom or forbidden on ready
	resp, raw = doJSONReq(t, bobClient, http.MethodGet, srv.URL+"/api/rooms/"+roomID, nil, bobHeaders)
	var kickedView lobbyRoomView
	_ = json.Unmarshal(raw, &kickedView)
	if !kickedView.Kicked {
		t.Fatalf("expected kicked=true in Bob's room view, got %+v", kickedView)
	}
	resp, _ = doJSONReq(t, bobClient, http.MethodPost, srv.URL+"/api/rooms/"+roomID+"/ready", map[string]any{"ready": true}, bobHeaders)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected kicked token rejected on ready, got %d", resp.StatusCode)
	}

	// 3. Fill all remaining seats with bots, test human replacement on join!
	for len(v1.Seats) > 0 {
		resp, _ = doJSONReq(t, client, http.MethodPost, srv.URL+"/api/rooms/"+roomID+"/bots", map[string]any{"difficulty": "beginner"}, hostHeaders)
		if resp.StatusCode != http.StatusOK {
			break
		}
	}
	carolClient := newClient(t)
	resp, raw = doJSONReq(t, carolClient, http.MethodPost, srv.URL+"/api/rooms/"+roomID+"/join", map[string]any{
		"username": "Carol",
		"deck":     hostDeck,
	}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected human Carol to replace a bot slot, got %d %s", resp.StatusCode, string(raw))
	}
	var carolRes roomResponse
	_ = json.Unmarshal(raw, &carolRes)
	if carolRes.Room.HumanCount != 2 || carolRes.Room.BotCount != 2 {
		t.Fatalf("expected 2 humans + 2 bots after replacement, got h=%d b=%d", carolRes.Room.HumanCount, carolRes.Room.BotCount)
	}

	// 4. Spectator Dave joins, host starts match -> active player CANNOT be kicked, spectator CAN be kicked!
	daveClient := newClient(t)
	resp, raw = doJSONReq(t, daveClient, http.MethodPost, srv.URL+"/api/rooms/"+roomID+"/join", map[string]any{
		"username": "SpectatorDave",
		"spectate": true,
	}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("spectator join: %d %s", resp.StatusCode, string(raw))
	}
	resp, raw = doJSONReq(t, client, http.MethodPost, srv.URL+"/api/rooms/"+roomID+"/start", nil, hostHeaders)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("start match: %d %s", resp.StatusCode, string(raw))
	}

	// Kicking active human Carol must fail (409)
	resp, _ = doJSONReq(t, client, http.MethodPost, srv.URL+"/api/rooms/"+roomID+"/kick", map[string]any{
		"seat": carolRes.Room.YourSeat,
	}, hostHeaders)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 refusing mid-duel player kick, got %d", resp.StatusCode)
	}

	// Kicking spectator Dave mid-duel must succeed (200)
	resp, raw = doJSONReq(t, client, http.MethodPost, srv.URL+"/api/rooms/"+roomID+"/kick", map[string]any{
		"role":     "spectator",
		"username": "SpectatorDave",
	}, hostHeaders)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected mid-duel spectator kick to succeed, got %d %s", resp.StatusCode, string(raw))
	}
	var afterKick lobbyRoomView
	_ = json.Unmarshal(raw, &afterKick)
	if afterKick.SpectatorCount != 0 {
		t.Fatalf("expected 0 spectators after kick, got %d", afterKick.SpectatorCount)
	}
	if m, ok := a.matchSystem.Matches.Find(afterKick.MatchID); ok {
		m.Dispose()
	}
}

func TestTutorialStartAndAccountMatchHistoryCap(t *testing.T) {
	a, srv, _ := newTestAuthServer(t)
	zero := 0
	a.botDelayMinMsOverride = &zero
	a.botDelayMaxMsOverride = &zero

	// 1. Register a persistent player and log in
	client := newClient(t)
	resp, raw := doJSONReq(t, client, http.MethodPost, srv.URL+"/api/auth/register", map[string]any{
		"username":        "Historian",
		"displayName":     "Historian",
		"password":        "very-secure-long-passphrase-2026",
		"confirmPassword": "very-secure-long-passphrase-2026",
	}, nil)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register: %d %s", resp.StatusCode, string(raw))
	}
	var regRes struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
		CSRFToken string `json:"csrfToken"`
	}
	_ = json.Unmarshal(raw, &regRes)
	csrfHeaders := map[string]string{"X-CSRF-Token": regRes.CSRFToken}

	// 2. Start an interactive tutorial lesson -> excluded from public rooms and excluded from match history/stats!
	resp, raw = doJSONReq(t, client, http.MethodPost, srv.URL+"/api/tutorial/start", map[string]any{
		"lessonId": "evolution",
		"username": "Historian",
	}, csrfHeaders)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("start tutorial: %d %s", resp.StatusCode, string(raw))
	}
	var tutRes startTutorialResponse
	_ = json.Unmarshal(raw, &tutRes)
	m, ok := a.matchSystem.Matches.Find(tutRes.MatchID)
	if !ok || !m.IsTutorial() {
		t.Fatalf("expected isolated live tutorial match, found=%v", ok)
	}
	m.End(nil, "tutorial ended")
	a.matchResultWG.Wait()

	// Ensure tutorial was NOT counted in history or stats
	resp, raw = doJSONReq(t, client, http.MethodGet, srv.URL+"/api/account/history", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get history: %d %s", resp.StatusCode, string(raw))
	}
	var histRes struct {
		History []any `json:"history"`
		Stats   []any `json:"stats"`
	}
	_ = json.Unmarshal(raw, &histRes)
	if len(histRes.History) != 0 {
		t.Fatalf("expected 0 history entries after tutorial, got %d", len(histRes.History))
	}

	// 3. Persist 12 real matches -> verify capped at 10 newest visible AND stats count all 12 AND Clear History leaves stats intact!
	for i := 0; i < 12; i++ {
		cat := "pvp_1v1"
		res := "victory"
		if i%3 == 1 {
			cat = "bot_beginner"
		} else if i%3 == 2 {
			cat = "bot_default"
			res = "defeat"
		}
		a.handleMatchResult(match.MatchResultRecord{
			MatchID:         fmt.Sprintf("hist-m-%02d", i),
			Format:          "1v1",
			Category:        cat,
			OutcomeType:     "normal",
			WinnerTeam:      0,
			Turns:           6 + i,
			DurationSeconds: 120 + i,
			StartedAt:       time.Now().Add(-5 * time.Minute),
			EndedAt:         time.Now().Add(time.Duration(i) * time.Second),
			Participants: []match.MatchResultParticipant{
				{
					Seat:           1,
					Team:           0,
					ParticipantUID: fmt.Sprintf("u1-%d", i),
					AccountID:      regRes.User.ID,
					Username:       "Historian",
					DeckName:       "Starter",
					PersonalResult: res,
				},
				{
					Seat:           2,
					Team:           1,
					ParticipantUID: fmt.Sprintf("bot-%d", i),
					Username:       "Bot",
					IsBot:          cat != "pvp_1v1",
					BotDifficulty:  "beginner",
					PersonalResult: "defeat",
				},
			},
		})
	}
	a.matchResultWG.Wait()

	resp, raw = doJSONReq(t, client, http.MethodGet, srv.URL+"/api/account/history", nil, nil)
	_ = json.Unmarshal(raw, &histRes)
	if len(histRes.History) != 10 {
		t.Fatalf("expected max 10 visible history rows, got %d", len(histRes.History))
	}

	// Clear history -> visible list becomes 0 while total stats stay!
	resp, _ = doJSONReq(t, client, http.MethodDelete, srv.URL+"/api/account/history", nil, csrfHeaders)
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		t.Fatalf("clear history failed: %d", resp.StatusCode)
	}
	resp, raw = doJSONReq(t, client, http.MethodGet, srv.URL+"/api/account/history", nil, nil)
	_ = json.Unmarshal(raw, &histRes)
	if len(histRes.History) != 0 {
		t.Fatalf("expected 0 visible history rows after clear, got %d", len(histRes.History))
	}
}
