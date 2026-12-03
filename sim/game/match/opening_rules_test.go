package match

import (
	"duel-masters/internal"
	"strings"
	"testing"
	"time"
)

func TestOpeningAllOutcomes(t *testing.T) {
	moves := []string{"rock", "paper", "scissors"}
	for i, a := range moves {
		for j, b := range moves {
			expected := 1
			if i == j {
				expected = -1
			} else if (i-j+3)%3 == 1 {
				expected = 0
			}
			if got := roundWinner(a, b); got != expected {
				t.Fatalf("%s vs %s = %d, want %d", a, b, got, expected)
			}
		}
	}
	for i := 0; i < 100; i++ {
		if !validPick(randomPick()) {
			t.Fatal("invalid random move")
		}
	}
}
func TestOpeningNomination(t *testing.T) {
	now := time.Now()
	o := openingState{phase: "nominate", round: 1, deadline: now.Add(time.Second)}
	if o.accept(1, true, "nominate", 1, 3, "", now) || o.accept(0, true, "nominate", 1, 1, "", now) {
		t.Fatal("accepted foreign or spectator vote")
	}
	if !o.accept(1, true, "nominate", 1, 1, "", now) || o.accept(1, true, "nominate", 1, 2, "", now) {
		t.Fatal("vote lock failed")
	}
	if !o.accept(2, true, "nominate", 1, 2, "", now) || !o.accept(3, true, "nominate", 1, 4, "", now) || !o.accept(4, true, "nominate", 1, 4, "", now) || !o.complete() {
		t.Fatal("nomination did not complete")
	}
	if got := chooseRepresentative(3, 4, 4); got != 4 {
		t.Fatal("agreed nominee not selected")
	}
	if got := chooseRepresentative(1, 0, 2); got != 2 {
		t.Fatal("sole vote not honored")
	}
	for i := 0; i < 100; i++ {
		if got := chooseRepresentative(1, 1, 2); got != 1 && got != 2 {
			t.Fatal("conflict escaped team")
		}
		if got := chooseRepresentative(3, 0, 0); got != 3 && got != 4 {
			t.Fatal("fallback escaped team")
		}
	}
}
func TestOpeningMoveAuthorizationAndDeadline(t *testing.T) {
	now := time.Now()
	o := openingState{phase: "choose", round: 2, reps: [2]byte{2, 4}, deadline: now.Add(time.Second)}
	for _, bad := range []struct {
		seat  byte
		phase string
		round int
		pick  string
		when  time.Time
	}{{1, "choose", 2, "rock", now}, {0, "choose", 2, "rock", now}, {2, "nominate", 2, "rock", now}, {2, "choose", 1, "rock", now}, {2, "choose", 2, "lizard", now}, {2, "choose", 2, "rock", o.deadline}} {
		if o.accept(bad.seat, true, bad.phase, bad.round, 0, bad.pick, bad.when) {
			t.Fatalf("accepted invalid input: %+v", bad)
		}
	}
	if !o.accept(2, true, "choose", 2, 0, "paper", now) || o.accept(2, true, "choose", 2, 0, "rock", now) || o.complete() {
		t.Fatal("representative lock failed")
	}
	if !o.accept(4, true, "choose", 2, 0, "rock", now) || !o.complete() || roundWinner(o.picks[0], o.picks[1]) != 0 {
		t.Fatal("incorrect round result")
	}
	solo := openingState{phase: "choose", round: 1, reps: [2]byte{1, 2}, deadline: now.Add(time.Second)}
	if !solo.accept(2, false, "choose", 1, 0, "scissors", now) || solo.accept(3, false, "choose", 1, 0, "rock", now) {
		t.Fatal("wrong solo seat mapping")
	}
}

func TestLogOpeningRoundMessages(t *testing.T) {
	m := &Match{
		spectators: internal.NewConcurrentDictionary[Spectator](),
		eventloop:  NewEventLoop(),
	}
	defer m.eventloop.stop()

	p1 := NewPlayer(m, 1)
	p2 := NewPlayer(m, 2)
	m.Player1 = &PlayerReference{UID: "u1", Username: "Alice", Player: p1}
	m.Player2 = &PlayerReference{UID: "u2", Username: "Bob", Player: p2}

	tie := &openingState{round: 1, reps: [2]byte{1, 2}, picks: [2]string{"rock", "rock"}, winner: -1}
	m.logOpeningRoundLocked(tie)

	win := &openingState{round: 2, reps: [2]byte{1, 2}, picks: [2]string{"paper", "rock"}, autoPicked: [2]bool{false, true}, winner: 0}
	m.logOpeningRoundLocked(win)

	if len(m.chatHistory) != 2 {
		t.Fatalf("expected 2 chat messages, got %d", len(m.chatHistory))
	}
	for i, msg := range m.chatHistory {
		if !strings.Contains(msg.Message, "Opening RPS Round") {
			t.Fatalf("chat message %d missing 'Opening RPS Round': %q", i, msg.Message)
		}
	}
	if !strings.Contains(m.chatHistory[1].Message, "(auto-selected on timeout)") {
		t.Fatalf("expected timeout note in round 2 message: %q", m.chatHistory[1].Message)
	}
}
