package match

import (
	"duel-masters/server"
	"testing"
	"time"
)

func fourSeatTestMatch(t *testing.T) *Match {
	t.Helper()
	seats := [4]SeatConfig{
		{UID: "a1", Username: "A1"},
		{UID: "a2", Username: "A2"},
		{UID: "b1", Username: "B1"},
		{UID: "b2", Username: "B2"},
	}
	m := NewSystem().NewTeamMatch("Four seat test", seats, false, FormatDescriptor{}, "a1")
	for i, seat := range seats {
		p := NewPlayer(m, byte(i+1))
		p.Ready = true
		pr := NewPlayerReference(p, server.NewSocket(&spawnCardTestConnection{}, m, seat.UID, seat.Username))
		m.Teams[i/2].Players[i%2] = pr
		if i == 0 {
			m.Player1 = pr
		}
		if i == 2 {
			m.Player2 = pr
		}
	}
	t.Cleanup(m.Dispose)
	return m
}

func TestTeamSeatsAndPairedOpponents(t *testing.T) {
	m := fourSeatTestMatch(t)
	if !m.TeamDuel || !m.allPlayersReady() || len(m.Participants()) != 4 {
		t.Fatal("expected four ready team participants")
	}
	for i, p := range m.Participants() {
		expectedOpponent := (1-i/2)*2 + i%2
		if got := m.Opponent(p); got != m.Participants()[expectedOpponent] {
			t.Fatalf("seat %d has wrong paired opponent", i)
		}
		if got := m.GetPlayerMatchID(p); got != byte(i+1) {
			t.Fatalf("seat %d should have match ID %d; got %d", i, i+1, got)
		}
		if got := m.PlayerByMatchID(byte(i + 1)); got != p {
			t.Fatalf("match ID %d did not resolve", i+1)
		}
		if team := m.teamForPlayer(p); team != i/2 {
			t.Fatalf("seat %d unexpectedly belongs to team %d", i, team)
		}
	}
}

func TestTeamTurnRotationAndStartingSeat(t *testing.T) {
	m := fourSeatTestMatch(t)
	m.Turn = 0
	m.turnsPlayed.Store(0)
	if next := m.nextTurn(); next != 1 {
		t.Fatalf("start: %d", next)
	}
	for _, step := range []struct{ current, next byte }{{1, 3}, {3, 2}, {2, 4}, {4, 1}} {
		m.Turn = step.current
		m.turnsPlayed.Store(1)
		if next := m.nextTurn(); next != step.next {
			t.Fatalf("after %d expected %d, got %d", step.current, step.next, next)
		}
	}
	m.StartingPlayerID, m.Turn = "b2", 0
	m.turnsPlayed.Store(0)
	if next := m.nextTurn(); next != 4 {
		t.Fatalf("b2 should start, got %d", next)
	}
}

func TestTeamPrivacyAndRecord(t *testing.T) {
	m := fourSeatTestMatch(t)
	teamA := m.Teams[0].Players[0]
	teamA.Player.hand = append(teamA.Player.hand, &Card{
		ID: "private-card", ImageID: "secret", Name: "Secret card", Player: teamA.Player,
		Zone: HAND, PowerModifier: func(*Match, bool) int { return 0 },
	})
	own := m.playerState(teamA, true)
	public := m.playerState(teamA, false)
	if own.HandCount != 1 || len(own.Hand) != 1 || own.Hand[0].Name != "Secret card" {
		t.Fatalf("owner should see their hand, got %+v", own)
	}
	if public.HandCount != 1 || len(public.Hand) != 0 {
		t.Fatalf("public state leaked another player's hand: %+v", public)
	}
	duel := m.newDuelRecord(m.Teams[1].Players[1].Player, false, 100)
	if duel.Players[0].UID != "a1" || duel.Players[1].UID != "a2" || duel.Players[2].UID != "b1" || duel.Players[3].UID != "b2" {
		t.Fatalf("wrong team record seat order: %+v", duel.Players)
	}
	if duel.Winner != "b2" || m.winnerTeam(duel.Winner) != 1 {
		t.Fatalf("wrong winning team for b2: %s", duel.Winner)
	}
}

func TestTeamEffectDispatchIncludesAllSeats(t *testing.T) {
	m := fourSeatTestMatch(t)
	m.Turn = 3
	var order []byte
	for _, p := range m.Participants() {
		p.deck = []*Card{{ID: "deck-card", Player: p}}
		player := p
		card := &Card{ID: "effect-card", Player: p, Zone: BATTLEZONE}
		card.Use(func(_ *Card, ctx *Context) { order = append(order, player.Turn) })
		p.battlezone = []*Card{card}
	}
	m.HandleFx(NewContext(m, &BeginTurnStep{}))
	expected := []byte{3, 1, 2, 4}
	if len(order) != len(expected) {
		t.Fatalf("expected %d seat effects, got %v", len(expected), order)
	}
	for i, seat := range expected {
		if order[i] != seat {
			t.Fatalf("effect dispatch order: want %v, got %v", expected, order)
		}
	}
}

// Exercise the same four-user join_match protocol as the browser, rather
// than installing PlayerReference structs directly into the team slots.
func TestFourSocketJoinsStartOneMatch(t *testing.T) {
	const cardUID = "four-seat-join-test-card"
	AddCard(cardUID, func(c *Card) {
		c.Name = "Join Test Creature"
		c.Civs = []string{"nature"}
		c.ManaCost = 1
	})
	deck := make([]string, 40)
	for i := range deck {
		deck[i] = cardUID
	}
	seats := [4]SeatConfig{
		{UID: "a1", Username: "Alice", Deck: deck},
		{UID: "a2", Username: "Ally", Deck: deck},
		{UID: "b1", Username: "Bob", Deck: deck},
		{UID: "b2", Username: "Rival", Deck: deck},
	}
	m := NewSystem().NewTeamMatch("four sockets", seats, false, FormatDescriptor{}, "b2")
	defer m.Dispose()
	for _, seat := range seats {
		socket := server.NewSocket(&spawnCardTestConnection{}, m, seat.UID, seat.Username)
		m.Parse(socket, []byte(`{"header":"join_match"}`))
	}
	deadline := time.After(3 * time.Second)
	for {
		if m.HasStarted() {
			break
		}
		select {
		case <-deadline:
			t.Fatalf("four-player duel never started (players=%d started=%v)", len(m.allPlayers()), m.HasStarted())
		case <-time.After(10 * time.Millisecond):
		}
	}
	// The match marks Started before it deals cards. A queued sequential
	// barrier waits for initialization to finish before examining zone slices.
	ready := make(chan struct{})
	m.eventloop.schedule(func() { close(ready) }, SequentialEvent)
	select {
	case <-ready:
	case <-time.After(3 * time.Second):
		t.Fatal("four-player initialization stalled")
	}
	if len(m.Participants()) != 4 || m.CurrentPlayer().UID != "b2" {
		t.Fatalf("expected four joined players and b2 starting, got turn=%d players=%d", m.Turn, len(m.Participants()))
	}
	for _, player := range m.Participants() {
		if len(player.shieldzone) != 5 || len(player.hand) != 5 || len(player.deck) != 30 {
			t.Fatalf("player %d has bad initial zones: shields=%d hand=%d deck=%d", player.Turn, len(player.shieldzone), len(player.hand), len(player.deck))
		}
	}
}

func TestTeamCombatScopeAndDefenseOrder(t *testing.T) {
	m := fourSeatTestMatch(t)
	players := m.Participants()
	for i, player := range players {
		enemies := m.Opponents(player)
		if len(enemies) != 2 || m.AreOpponents(player, players[i^1]) || !m.AreOpponents(player, enemies[0]) || !m.AreOpponents(player, enemies[1]) {
			t.Fatal("invalid team membership")
		}
		for _, enemy := range enemies {
			defenders := m.Defenders(player, enemy)
			if len(defenders) != 2 || defenders[0] != enemy || !m.AreOpponents(player, defenders[1]) {
				t.Fatal("invalid defense priority")
			}
		}
	}
	restore := m.beginCombat(players[0], players[3])
	if m.Opponent(players[0]) != players[3] || m.PairedOpponent(players[0]) != players[2] || m.Opponent(players[2]) != players[0] {
		t.Fatal("incorrect combat scope")
	}
	restore()
	if m.Opponent(players[0]) != players[2] {
		t.Fatal("combat scope was not restored")
	}
}

func TestPromptRejectsStaleAndUnsolicitedResponses(t *testing.T) {
	m := fourSeatTestMatch(t)
	p := m.Participants()[0]
	if p.submitAction(PlayerAction{Count: 0}) {
		t.Fatal("accepted response without prompt")
	}
	first := &server.ActionMessage{}
	p.openAction(first)
	if first.PromptID == 0 || !p.submitAction(PlayerAction{PromptID: first.PromptID}) {
		t.Fatal("valid prompt answer rejected")
	}
	p.closeAction()
	second := &server.ActionMessage{}
	p.openAction(second)
	if second.PromptID == first.PromptID || p.submitAction(PlayerAction{PromptID: first.PromptID}) {
		t.Fatal("stale answer accepted")
	}
	if !p.submitAction(PlayerAction{PromptID: second.PromptID, Count: 2}) {
		t.Fatal("current answer rejected")
	}
	if answer := p.NextAction(); answer.Count != 2 {
		t.Fatal("old action leaked into new prompt")
	}
}

func TestDenormalizeCardsIncludesAllCivilizationsAnd1v1JoinStarts(t *testing.T) {
	const multiUID = "multi-civ-test-card"
	AddCard(multiUID, func(c *Card) {
		c.Name = "Multicolor Test Creature"
		c.Civs = []string{"fire", "nature"}
		c.ManaCost = 2
	})
	deck := make([]string, 40)
	for i := range deck {
		deck[i] = multiUID
	}

	m := NewSystem().NewMatch("1v1 test", "p1", "Alice", deck, "p2", "Bob", deck, false, false, FormatDescriptor{ID: "standard-1v1", Name: "Standard 1v1"}, "p1")
	defer m.Dispose()

	s1 := server.NewSocket(&spawnCardTestConnection{}, m, "p1", "Alice")
	s2 := server.NewSocket(&spawnCardTestConnection{}, m, "p2", "Bob")
	m.Parse(s1, []byte(`{"header":"join_match"}`))
	m.Parse(s2, []byte(`{"header":"join_match"}`))

	deadline := time.After(3 * time.Second)
	for !m.HasStarted() {
		select {
		case <-deadline:
			t.Fatal("1v1 duel never started")
		case <-time.After(10 * time.Millisecond):
		}
	}

	ready := make(chan struct{})
	m.eventloop.schedule(func() { close(ready) }, SequentialEvent)
	select {
	case <-ready:
	case <-time.After(3 * time.Second):
		t.Fatal("1v1 initialization stalled")
	}

	if m.TeamDuel || len(m.Participants()) != 2 {
		t.Fatalf("expected 2-player 1v1 match, got team=%v players=%d", m.TeamDuel, len(m.Participants()))
	}
	state := m.playerState(m.Player1, true)
	if len(state.Hand) != 5 || state.Hand[0].Civ != "fire" || len(state.Hand[0].Civs) != 2 || state.Hand[0].Civs[1] != "nature" {
		t.Fatalf("expected multicolored civilizations in serialized CardState, got %+v", state.Hand[0])
	}
}

func TestTeamEliminationSkipsTurnsAndEndsOnlyWhenBothTeammatesOut(t *testing.T) {
	m := fourSeatTestMatch(t)
	m.Started = true
	m.Turn = 1
	m.turnsPlayed.Store(1)
	players := m.Participants() // A1(1), A2(2), B1(3), B2(4)

	// Eliminate B1 (seat 3). Match must continue and turn order must skip seat 3.
	m.EliminatePlayer(players[2], players[0], "B1 knocked out", "")
	if m.IsEnding() || !players[2].IsEliminated() || players[3].IsEliminated() {
		t.Fatal("eliminating one teammate should not end the match")
	}
	if len(m.Participants()) != 3 {
		t.Fatalf("expected 3 active participants, got %d", len(m.Participants()))
	}
	if next := m.nextTurn(); next != 2 {
		t.Fatalf("expected turn after A1(1) to skip eliminated B1(3) and go to A2(2), got %d", next)
	}
	m.Turn = 2
	if next := m.nextTurn(); next != 4 {
		t.Fatalf("expected turn after A2(2) to go to B2(4), got %d", next)
	}
	m.Turn = 4
	if next := m.nextTurn(); next != 1 {
		t.Fatalf("expected turn after B2(4) to go to A1(1), got %d", next)
	}
	// A1's Opponent() fallback when paired opponent B1 is eliminated should return surviving B2.
	if opp := m.Opponent(players[0]); opp != players[3] {
		t.Fatalf("expected Opponent(A1) to fall back to surviving B2, got %v", opp)
	}

	// Eliminating B2 as well must end the match for Team A.
	m.EliminatePlayer(players[3], nil, "B2 knocked out", "")
	if !m.IsEnding() || !m.IsClosed() {
		t.Fatal("eliminating second teammate should end the match")
	}
}

func TestTeamResignEliminatesOneSeatBeforeEndingOnSecond(t *testing.T) {
	m := fourSeatTestMatch(t)
	m.Started = true
	m.Turn = 3 // B1's turn
	m.turnsPlayed.Store(1)
	b1 := m.Teams[1].Players[0]
	b2 := m.Teams[1].Players[1]

	m.resignPlayer(b1)
	if m.IsEnding() || !b1.Player.IsEliminated() || b2.Player.IsEliminated() {
		t.Fatal("first teammate resigning should not end 2v2 match")
	}

	// Second teammate resigning ends the match.
	m.resignPlayer(b2)
	if !m.IsEnding() || !m.IsClosed() {
		t.Fatal("second teammate resigning should end 2v2 match")
	}
}
