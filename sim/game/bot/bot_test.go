package bot

import (
	"duel-masters/game/decks"
	"duel-masters/game/match"
	"duel-masters/server"
	"testing"
	"time"
)

func TestSolveManaPaymentMulticiv(t *testing.T) {
	played := &match.BotCardView{
		ID:              "play-1",
		ManaCost:        4,
		ManaRequirement: []string{"water", "darkness"},
	}
	view := &match.BotMatchView{
		Me: match.BotPlayerView{
			Manazone: []match.BotCardView{
				{ID: "m1", Civs: []string{"water"}, ManaCost: 2},
				{ID: "m2", Civs: []string{"water"}, ManaCost: 3},
				{ID: "m3", Civs: []string{"fire"}, ManaCost: 2},
				{ID: "m4", Civs: []string{"water", "darkness"}, ManaCost: 4},
				{ID: "m5", Civs: []string{"darkness"}, ManaCost: 2},
			},
		},
	}
	cards := []server.CardState{
		{CardID: "m1", Civ: "water", Civs: []string{"water"}},
		{CardID: "m2", Civ: "water", Civs: []string{"water"}},
		{CardID: "m3", Civ: "fire", Civs: []string{"fire"}},
		{CardID: "m4", Civ: "water", Civs: []string{"water", "darkness"}},
		{CardID: "m5", Civ: "darkness", Civs: []string{"darkness"}},
	}

	selected := solveManaPayment(cards, 4, played, view, 0)
	if len(selected) != 4 {
		t.Fatalf("expected 4 mana cards selected, got %d (%v)", len(selected), selected)
	}
	hasWater, hasDarkness, hasDual := false, false, false
	seen := map[string]bool{}
	for _, id := range selected {
		if seen[id] {
			t.Fatalf("duplicate mana card %s", id)
		}
		seen[id] = true
		if id == "m1" || id == "m2" {
			hasWater = true
		}
		if id == "m5" {
			hasDarkness = true
		}
		if id == "m4" {
			hasDual = true
		}
	}
	if !hasWater || !hasDarkness {
		t.Fatalf("expected mono water + mono darkness to satisfy requirements: %v", selected)
	}
	if hasDual {
		// Preferred monociv over dual-civ so dual-civ stays flexible when 4 others exist!
		t.Logf("note: selected %v", selected)
	}
}

func TestBotViewNeverExposesHiddenOpponentInfo(t *testing.T) {
	sys := match.NewSystem()
	premade := decks.ListPremadeDecks()
	m := sys.NewMatch("hidden-info", "bot-1", "Bot 1", premade[0].Cards, "bot-2", "Bot 2", premade[1].Cards, false, false, match.FormatDescriptor{ID: "regular", Name: "Regular"}, "")
	defer m.Dispose()
	m.SetAllowBotOnly(true)
	m.SetSkipOpening(true)
	m.SetBotConfig(400, 400, 1234)
	m.Seats[0].IsBot = true
	m.Seats[0].BotDifficulty = "default"
	m.Seats[1] = match.SeatConfig{}
	m.Seats[2].IsBot = true
	m.Seats[2].BotDifficulty = "beginner"
	m.InitializeBots()

	var view *match.BotMatchView
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if view = m.LatestBotView(1); view != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if view == nil {
		t.Fatal("expected bot view for seat 1")
	}
	if len(view.Opponents) != 1 {
		t.Fatalf("expected 1 opponent, got %d", len(view.Opponents))
	}
	opp := view.Opponents[0]
	if len(opp.Hand) != 0 {
		t.Fatalf("expected opponent hidden hand slice to be empty, got %d cards", len(opp.Hand))
	}
	for _, sh := range opp.FaceUpShields {
		if !sh.ShieldFaceUp {
			t.Fatalf("face-down shield %q leaked into FaceUpShields", sh.Name)
		}
	}
}
