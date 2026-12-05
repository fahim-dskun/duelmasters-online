package match

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDeckStringUsesCreatedCardIDs(t *testing.T) {
	player := NewPlayer(&Match{}, 1)
	player.deck = []*Card{{ImageID: "card-a"}, {ImageID: "card-b"}, {ImageID: "card-a"}}

	if deck := player.deckString(); deck != "card-a,card-b,card-a" {
		t.Fatalf("expected created card IDs in deck string, got %q", deck)
	}
}

func TestNewDuelResultWebhookPayload(t *testing.T) {
	m := &Match{
		ID:         "duel-123",
		MatchName:  "Ranked Duel",
		FormatID:   "standard:11111111-1111-4111-8111-111111111111",
		FormatName: "Classic",
	}
	m.turnsPlayed.Store(14)

	duel := DuelRecord{
		UID: "duel-123",
		Players: [4]DuelRecordPlayer{
			{UID: "host-1", Username: "Alice", Deck: "card-a,card-b"},
			{},
			{UID: "guest-2", Username: "Bob", Deck: "card-c,card-d"},
		},
		Started: 100,
		Ended:   190,
		Turns:   14,
		Winner:  "guest-2",
	}

	payload := m.newDuelResultWebhookPayload(duel)

	if payload.MatchID != "duel-123" {
		t.Fatalf("expected match id duel-123, got %q", payload.MatchID)
	}

	if payload.MatchName != "Ranked Duel" {
		t.Fatalf("expected match name to be preserved, got %q", payload.MatchName)
	}

	if payload.FormatID != "standard:11111111-1111-4111-8111-111111111111" {
		t.Fatalf("expected format id to be preserved, got %q", payload.FormatID)
	}

	if payload.FormatName != "Classic" {
		t.Fatalf("expected format name to be preserved, got %q", payload.FormatName)
	}

	if payload.DurationSeconds != 90 {
		t.Fatalf("expected duration 90, got %d", payload.DurationSeconds)
	}

	if payload.Turns != 14 {
		t.Fatalf("expected turns 14, got %d", payload.Turns)
	}

	if payload.StartedAt != "1970-01-01T00:01:40Z" {
		t.Fatalf("expected startedAt 1970-01-01T00:01:40Z, got %q", payload.StartedAt)
	}

	if payload.EndedAt != "1970-01-01T00:03:10Z" {
		t.Fatalf("expected endedAt 1970-01-01T00:03:10Z, got %q", payload.EndedAt)
	}

	if payload.WonByDisconnect {
		t.Fatal("expected wonByDisconnect to be false")
	}

	if len(payload.Players) != 2 {
		t.Fatalf("expected 2 players, got %d", len(payload.Players))
	}

	host := duelResultWebhookPlayer{UserID: "host-1", Username: "Alice", Deck: "card-a,card-b", Team: 0, Seat: 0}
	guest := duelResultWebhookPlayer{UserID: "guest-2", Username: "Bob", Deck: "card-c,card-d", Team: 1, Seat: 0}

	if payload.Players[0] != host {
		t.Fatalf("expected first player %v, got %v", host, payload.Players[0])
	}

	if payload.Players[1] != guest {
		t.Fatalf("expected second player %v, got %v", guest, payload.Players[1])
	}

	if payload.Winner == nil || *payload.Winner != guest {
		t.Fatalf("expected winner guest-2, got %v", payload.Winner)
	}

	if payload.Loser == nil || *payload.Loser != host {
		t.Fatalf("expected loser host-1, got %v", payload.Loser)
	}
}

func TestSendDuelResultWebhookMatchesShobuContract(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer duel-secret" {
			t.Errorf("unexpected authorization: %q", r.Header.Get("Authorization"))
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("failed to read body: %v", err)
			return
		}
		if err := json.Unmarshal(body, &got); err != nil {
			t.Errorf("invalid webhook JSON: %v", err)
			return
		}
	}))
	defer srv.Close()

	payload := duelResultWebhookPayload{
		MatchID:         "duel-123",
		StartedAt:       "1970-01-01T00:01:40Z",
		EndedAt:         "1970-01-01T00:03:10Z",
		DurationSeconds: 90,
		Turns:           14,
		Players: []duelResultWebhookPlayer{
			{UserID: "host-1", Username: "Alice", Deck: "card-a,card-b", Team: 0, Seat: 0},
			{UserID: "guest-2", Username: "Bob", Deck: "card-c,card-d", Team: 1, Seat: 0},
		},
		Winner: &duelResultWebhookPlayer{UserID: "guest-2", Username: "Bob", Deck: "card-c,card-d", Team: 1, Seat: 0},
		Loser:  &duelResultWebhookPlayer{UserID: "host-1", Username: "Alice", Deck: "card-a,card-b", Team: 0, Seat: 0},
	}

	req, err := newDuelResultWebhookRequest(srv.URL, " duel-secret ", payload)
	if err != nil {
		t.Fatal(err)
	}
	if req.Header.Get("Authorization") != "Bearer duel-secret" {
		t.Fatalf("expected trimmed Bearer token, got %q", req.Header.Get("Authorization"))
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("failed to send webhook: %v", err)
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	if got["matchId"] != "duel-123" {
		t.Fatalf("expected matchId, got %v", got["matchId"])
	}

	if got["endedAt"] != "1970-01-01T00:03:10Z" {
		t.Fatalf("expected endedAt, got %v", got["endedAt"])
	}

	if _, hasDuelID := got["duel_id"]; hasDuelID {
		t.Fatal("expected no duel_id field")
	}

	if _, hasEndedAt := got["ended_at"]; hasEndedAt {
		t.Fatal("expected no ended_at field")
	}

	players, ok := got["players"].([]any)
	if !ok || len(players) != 2 {
		t.Fatalf("expected players array with 2 entries, got %v", got["players"])
	}

	foundHost := false
	for _, entry := range players {
		p, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		if p["userId"] == "host-1" {
			foundHost = true
			if p["username"] != "Alice" || p["deck"] != "card-a,card-b" {
				t.Fatalf("unexpected host entry: %v", p)
			}
		}
	}
	if !foundHost {
		t.Fatal("expected host entry in players")
	}
}
