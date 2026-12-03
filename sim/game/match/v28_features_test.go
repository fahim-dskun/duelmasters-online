package match

import (
	"duel-masters/internal"
	"duel-masters/server"
	"strings"
	"testing"
	"time"
)

func init() {
	AddCard("test-v28-card", func(c *Card) {
		c.Name = "Test V28 Creature"
		c.Civs = []string{"fire"}
		c.ManaCost = 3
		c.Power = 4000
	})
}

type noopConn struct{}

func (noopConn) SetReadLimit(int64)                    {}
func (noopConn) SetReadDeadline(time.Time) error       { return nil }
func (noopConn) SetPongHandler(func(string) error)     {}
func (noopConn) ReadMessage() (int, []byte, error)     { return 0, nil, nil }
func (noopConn) SetWriteDeadline(time.Time) error      { return nil }
func (noopConn) WriteMessage(int, []byte) error        { return nil }
func (noopConn) WriteJSON(interface{}) error           { return nil }
func (noopConn) Close() error                          { return nil }

func newTestSocket(hub server.Hub, uid, name string) *server.Socket {
	return server.NewSocket(noopConn{}, hub, uid, name)
}

func TestV28TurnTimerPresetsDecisionPauseAndMandatoryRandom(t *testing.T) {
	cases := []struct {
		preset string
		want   int
		wantU  bool
	}{
		{"turbo", 60, false},
		{"default", 90, false},
		{"long", 120, false},
		{"unlimited", 0, true},
		{"", 90, false},
	}
	for _, tc := range cases {
		p, d, err := NormalizeTurnTimerPreset(tc.preset)
		if err != nil {
			t.Fatalf("preset %q failed: %v", tc.preset, err)
		}
		m := &Match{arenaRules: true, eventloop: NewEventLoop()}
		m.SetTurnTimer(p, d)
		if got := m.TurnDurationSeconds(); got != tc.want {
			t.Fatalf("preset %q duration=%d want=%d", tc.preset, got, tc.want)
		}
		if (d == 0) != tc.wantU {
			t.Fatalf("preset %q unlimited mismatch", tc.preset)
		}
		m.eventloop.stop()
	}

	// Decision pauses main turn timer and restores remaining time when completed.
	m := &Match{
		arenaRules: true,
		spectators: internal.NewConcurrentDictionary[Spectator](),
		eventloop:  NewEventLoop(),
	}
	defer m.eventloop.stop()
	p1 := NewPlayer(m, 1)
	p2 := NewPlayer(m, 2)
	m.Player1 = &PlayerReference{UID: "u1", Username: "Alice", Player: p1}
	m.Player2 = &PlayerReference{UID: "u2", Username: "Bob", Player: p2}
	m.Turn = 1
	m.SetTurnTimer(TimerPresetLong, 120*time.Second)
	m.EnableArenaRules()
	m.startTurnClock()

	time.Sleep(40 * time.Millisecond)
	m.beginDecision(p1, 1)
	snap := m.snapshotTimers(time.Now().UnixMilli())
	if !snap.turnPaused || snap.turnRemainingMs <= 0 || snap.decisionPaused || snap.decisionRemainingMs <= 0 || snap.decisionRemainingMs > 20000 {
		t.Fatalf("unexpected pause snapshot: %+v", snap)
	}
	time.Sleep(60 * time.Millisecond)
	snapLater := m.snapshotTimers(time.Now().UnixMilli())
	if snapLater.turnRemainingMs != snap.turnRemainingMs {
		t.Fatalf("turn clock drifted while paused: %d != %d", snapLater.turnRemainingMs, snap.turnRemainingMs)
	}
	m.endDecision(p1)
	snapAfter := m.snapshotTimers(time.Now().UnixMilli())
	if snapAfter.turnPaused || snapAfter.decisionRemainingMs != 0 {
		t.Fatalf("expected turn resumed and decision cleared, got %+v", snapAfter)
	}

	// Unlimited room still enforces 20s decision timer.
	mU := &Match{
		arenaRules: true,
		spectators: internal.NewConcurrentDictionary[Spectator](),
		eventloop:  NewEventLoop(),
	}
	defer mU.eventloop.stop()
	pU := NewPlayer(mU, 1)
	mU.Player1 = &PlayerReference{UID: "u1", Username: "Alice", Player: pU}
	mU.SetTurnTimer(TimerPresetUnlimited, 0)
	mU.EnableArenaRules()
	mU.startTurnClock()
	mU.beginDecision(pU, 1)
	snapU := mU.snapshotTimers(time.Now().UnixMilli())
	if snapU.turnRemainingMs != 0 || snapU.decisionRemainingMs <= 0 || snapU.decisionRemainingMs > 20000 {
		t.Fatalf("unlimited room decision timer invalid: %+v", snapU)
	}
	mU.endDecision(pU)

	// Mandatory selection picks randomly among eligible options (non-deterministic across attempts).
	cards := []server.CardState{{CardID: "c1"}, {CardID: "c2"}, {CardID: "c3"}, {CardID: "c4"}, {CardID: "c5"}}
	firstSeen := make(map[string]bool)
	for i := 0; i < 25; i++ {
		ans := timeoutAction(&server.ActionMessage{Cards: cards, MinSelections: 1, MaxSelections: 1})
		if ans.Cancel || len(ans.Cards) != 1 {
			t.Fatalf("bad mandatory answer: %+v", ans)
		}
		firstSeen[ans.Cards[0]] = true
	}
	if len(firstSeen) < 2 {
		t.Fatalf("expected randomized mandatory card selection across runs, only saw %+v", firstSeen)
	}
}

func TestV28RPSMatchLoggingAndSpectatorRestrictions(t *testing.T) {
	m := &Match{
		arenaRules:           true,
		SpectatorRevealHands: true,
		spectators:           internal.NewConcurrentDictionary[Spectator](),
		Seats: [4]SeatConfig{
			{UID: "u1", Username: "Alice", Avatar: "crimson-blaze"},
			{UID: "u2", Username: "Ally"},
			{UID: "u3", Username: "Bob", Avatar: "aqua-oracle"},
			{UID: "u4", Username: "Rival"},
		},
		eventloop: NewEventLoop(),
	}
	m.EnableArenaRules()
	defer m.eventloop.stop()

	p1 := NewPlayer(m, 1)
	p2 := NewPlayer(m, 2)
	if _, err := p1.SpawnCard("test-v28-card", HAND); err != nil {
		t.Fatalf("spawn failed: %v", err)
	}
	m.Player1 = &PlayerReference{UID: "u1", Username: "Alice", Avatar: "crimson-blaze", Player: p1}
	m.Player2 = &PlayerReference{UID: "u3", Username: "Bob", Avatar: "aqua-oracle", Player: p2}

	m.Chat("Server", "Opening RPS Team Representatives: Team A -> Alice, Team B -> Bob")
	m.Chat("Server", "Opening RPS Round 1: Alice picked Rock vs Bob picked Rock -> Draw! Rematch.")
	m.Chat("Server", "Opening RPS Round 2: Alice picked Paper vs Bob picked Scissors (auto) -> Team B wins! Bob goes first.")

	if len(m.chatHistory) != 3 {
		t.Fatalf("expected 3 chat logs retained, got %d", len(m.chatHistory))
	}
	joined := m.chatHistory[0].Message + " | " + m.chatHistory[1].Message + " | " + m.chatHistory[2].Message
	for _, want := range []string{"Team A -> Alice", "Round 1", "Draw! Rematch", "(auto)", "Bob goes first"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("RPS log missing %q: %s", want, joined)
		}
	}

	m.opening = &openingState{
		phase:    "choose",
		round:    1,
		deadline: time.Now().Add(10 * time.Second),
		reps:     [2]byte{1, 2},
		picks:    [2]string{"rock", ""},
		winner:   -1,
		wake:     make(chan struct{}, 1),
	}
	viewForBob := m.openingViewLocked(2)
	if !viewForBob.Locked[0] || viewForBob.Result[0] != "" || viewForBob.Pick != "" {
		t.Fatalf("leaked opponent pick before round finalized: %+v", viewForBob)
	}
	if viewForBob.Avatars[1] != "crimson-blaze" {
		t.Fatalf("expected avatar included in opening view: %+v", viewForBob.Avatars)
	}
	m.opening = nil

	specP1Visible := m.playerState(m.Player1, m.SpectatorRevealHands)
	if len(specP1Visible.Hand) != 1 {
		t.Fatalf("expected spectator to see player hand when SpectatorRevealHands=true: %+v", specP1Visible)
	}

	m.SpectatorRevealHands = false
	specP1Hidden := m.playerState(m.Player1, m.SpectatorRevealHands)
	if len(specP1Hidden.Hand) != 0 || specP1Hidden.HandCount != 1 {
		t.Fatalf("expected spectator hands hidden when SpectatorRevealHands=false: %+v", specP1Hidden)
	}

	m.SpectatorRevealHands = true
	oppState := m.playerState(m.Player1, false)
	if len(oppState.Hand) != 0 {
		t.Fatalf("opponent view leaked p1 hand: %+v", oppState.Hand)
	}

	specSock := newTestSocket(m, "spec-1", "Watcher")
	for _, cmd := range []string{
		`{"header":"add_to_playzone","virtualId":"x","turnId":1}`,
		`{"header":"end_turn","turnId":1}`,
		`{"header":"resign"}`,
		`{"header":"action","cards":[],"cancel":true}`,
		`{"header":"opening_choice","phase":"choose","round":1,"pick":"rock"}`,
		`{"header":"chat","message":"/kick Alice"}`,
	} {
		m.Parse(specSock, []byte(cmd))
	}
	if m.Turn != 0 || m.IsEnding() {
		t.Fatalf("spectator command affected match state: Turn=%d Ending=%v", m.Turn, m.IsEnding())
	}
}

func TestV28CumulativeDisconnectGraceAndElimination(t *testing.T) {
	m := newV28TestMatch1v1()
	defer m.Dispose()
	m.EnableArenaRules()
	m.Started = true
	m.Turn = 1
	m.startTurnClock()

	// Cumulative 120s grace bank: consume downtime on disconnect #1 and confirm no full reset.
	now := time.Now()
	nowMs := now.UnixMilli()
	p1 := m.Player1
	p1.GraceRemainingMs = 2000
	p1.Disconnected = true
	p1.DisconnectedAt = nowMs - 50
	p1.GraceDeadline = nowMs + 1950

	m.pauseTimersForDisconnectLocked()
	snapPaused := m.snapshotTimers(nowMs)
	if !snapPaused.turnPaused {
		t.Fatal("expected turn timer paused on active player disconnect")
	}

	p1.Disconnected = false
	used := nowMs - p1.DisconnectedAt
	p1.GraceRemainingMs -= used
	m.resumeTimersAfterDisconnectLocked()
	if p1.GraceRemainingMs != 1950 {
		t.Fatalf("grace bank reset or wrong calculation: got=%d want=1950", p1.GraceRemainingMs)
	}

	// Expiring grace in 1v1 ends match cleanly for opponent.
	m.Turn = 2
	p1.Socket = nil
	p1.Disconnected = true
	p1.GraceDeadline = nowMs - 1
	m.handleGraceExpired(p1)
	if !m.IsEnding() {
		t.Fatal("expected 1v1 match to end on grace expiry")
	}

	// 2v2: single player grace expiry eliminates only that player; second team member expiry ends match.
	m2 := &Match{
		ID:                "test-v28-m2",
		arenaRules:        true,
		TeamDuel:          true,
		Started:           true,
		Turn:              1,
		spectators:        internal.NewConcurrentDictionary[Spectator](),
		persistentEffects: make(map[int]PersistentEffect),
		eventloop:         NewEventLoop(),
	}
	go m2.eventloop.start()
	defer m2.Dispose()
	pa1, pa2, pb1, pb2 := NewPlayer(m2, 1), NewPlayer(m2, 2), NewPlayer(m2, 3), NewPlayer(m2, 4)
	rA1 := &PlayerReference{UID: "a1", Username: "A1", Player: pa1, Socket: newTestSocket(m2, "a1", "A1"), GraceRemainingMs: 120000}
	rB1 := &PlayerReference{UID: "b1", Username: "B1", Player: pb1, Socket: newTestSocket(m2, "b1", "B1"), GraceRemainingMs: 120000}
	rA2 := &PlayerReference{UID: "a2", Username: "A2", Player: pa2, Socket: newTestSocket(m2, "a2", "A2"), GraceRemainingMs: 120000}
	rB2 := &PlayerReference{UID: "b2", Username: "B2", Player: pb2, Socket: newTestSocket(m2, "b2", "B2"), GraceRemainingMs: 120000}
	m2.Teams = [2]Team{
		{Players: [2]*PlayerReference{rA1, rA2}},
		{Players: [2]*PlayerReference{rB1, rB2}},
	}
	m2.EnableArenaRules()
	m2.startTurnClock()

	rA1.Socket = nil
	rA1.Disconnected = true
	rA1.GraceDeadline = time.Now().UnixMilli() - 1
	m2.handleGraceExpired(rA1)
	if !pa1.IsEliminated() || m2.IsEnding() {
		t.Fatalf("expected only A1 eliminated and 2v2 match to continue: A1Elim=%v ending=%v", pa1.IsEliminated(), m2.IsEnding())
	}

	rA2.Socket = nil
	rA2.Disconnected = true
	rA2.GraceDeadline = time.Now().UnixMilli() - 1
	m2.handleGraceExpired(rA2)
	if !pa2.IsEliminated() || !m2.IsEnding() {
		t.Fatalf("expected 2v2 match to end once both Team A players eliminated: A2Elim=%v ending=%v", pa2.IsEliminated(), m2.IsEnding())
	}
}

func newV28TestMatch1v1() *Match {
	m := &Match{
		ID:                "test-v28-m1",
		arenaRules:        true,
		spectators:        internal.NewConcurrentDictionary[Spectator](),
		persistentEffects: make(map[int]PersistentEffect),
		eventloop:         NewEventLoop(),
	}
	go m.eventloop.start()
	p1 := NewPlayer(m, 1)
	p2 := NewPlayer(m, 2)
	m.Player1 = &PlayerReference{UID: "u1", Username: "Alice", Player: p1, Socket: newTestSocket(m, "u1", "Alice"), GraceRemainingMs: reconnectGraceDuration.Milliseconds()}
	m.Player2 = &PlayerReference{UID: "u2", Username: "Bob", Player: p2, Socket: newTestSocket(m, "u2", "Bob"), GraceRemainingMs: reconnectGraceDuration.Milliseconds()}
	m.Turn = 1
	return m
}
