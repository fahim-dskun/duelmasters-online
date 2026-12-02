package api

import (
	"bytes"
	"duel-masters/game/match"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func teamRequest() matchReqBody {
	for i := 0; i < 10; i++ {
		match.AddCard(fmt.Sprintf("card-%d", i), func(c *match.Card) {
			c.Name = "Test card"
			c.Civs = []string{"fire"}
			c.ManaCost = 1
		})
	}
	body := matchReqBody{Name: "Local 2v2", Visibility: "private", StartingPlayerID: "p4"}
	for i := 1; i <= 4; i++ {
		deck := make([]string, 0, 40)
		for card := 0; card < 10; card++ {
			for copies := 0; copies < 4; copies++ {
				deck = append(deck, fmt.Sprintf("card-%d", card))
			}
		}
		body.Players = append(body.Players, match.SeatConfig{UID: fmt.Sprintf("p%d", i), Username: fmt.Sprintf("Player %d", i), Deck: deck})
	}
	return body
}

func submitTeamRequest(t *testing.T, body matchReqBody) (int, *match.MatchSystem) {
	t.Helper()
	t.Setenv("secret", "test-secret")
	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	system := match.NewSystem()
	api := New(system)
	req := httptest.NewRequest(http.MethodPost, "/api/match", bytes.NewReader(payload))
	req.Header.Set("Authorization", "Bearer test-secret")
	rec := httptest.NewRecorder()
	api.createMatchHandler(rec, req)
	for _, m := range system.Matches.Iter() {
		t.Cleanup(m.Dispose)
	}
	return rec.Code, system
}

func TestTeamCreationAcceptsFourDistinctPlayers(t *testing.T) {
	status, system := submitTeamRequest(t, teamRequest())
	if status != http.StatusOK {
		t.Fatalf("team match returned HTTP %d", status)
	}
	matches := system.Matches.Iter()
	if len(matches) != 1 || !matches[0].TeamDuel {
		t.Fatal("expected 2v2 match")
	}
	if matches[0].Summary().Players[3].Username != "Player 4" {
		t.Fatal("fourth seat missing from summary")
	}
	if matches[0].StartingPlayerID != "p4" {
		t.Fatal("fourth seat could not start")
	}
}

func TestTeamCreationRejectsInvalidSeatsAndDecks(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*matchReqBody)
	}{
		{"three players", func(b *matchReqBody) { b.Players = b.Players[:3] }},
		{"reused id", func(b *matchReqBody) { b.Players[3].UID = b.Players[0].UID }},
		{"empty player", func(b *matchReqBody) { b.Players[3].Username = " " }},
		{"wrong deck size", func(b *matchReqBody) { b.Players[3].Deck = b.Players[3].Deck[:39] }},
		{"too many copies", func(b *matchReqBody) { b.Players[3].Deck[5] = b.Players[3].Deck[0] }},
		{"bad starter", func(b *matchReqBody) { b.StartingPlayerID = "outsider" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := teamRequest()
			tc.mutate(&body)
			status, system := submitTeamRequest(t, body)
			if status != http.StatusBadRequest || len(system.Matches.Iter()) != 0 {
				t.Fatalf("expected rejection without match, got status %d", status)
			}
		})
	}
}
