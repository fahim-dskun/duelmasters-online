package match

import (
	"duel-masters/server"
	"testing"
	"time"
)

func TestTimeoutActions(t *testing.T) {
	cards := []server.CardState{{CardID: "one"}, {CardID: "two"}, {CardID: "three"}}
	for _, tc := range []struct {
		name      string
		input     interface{}
		count     int
		anyChoice int
		cancel    bool
		cards     int
	}{
		{"optional", &server.ActionMessage{Cancellable: true, Cards: cards, MinSelections: 1}, 0, 0, true, 0},
		{"mandatory", &server.ActionMessage{Cards: cards, MinSelections: 2}, 0, 0, false, 2},
		{"count", &server.ActionMessage{ActionType: "count", MinSelections: 2}, 2, 0, false, 0},
		{"order", &server.ActionMessage{ActionType: "order", Cards: cards}, 0, 0, false, 3},
		{"yes no", &server.ActionMessage{ActionType: "question"}, 0, 0, true, 0},
		{"choice", &server.ActionMessage{ActionType: "question", Choices: []string{"A", "B"}}, 0, 2, false, 0},
		{"attack target", &server.ActionMessage{ActionType: "question", Choices: []string{"A", "Cancel attack"}}, 1, 0, true, 0},
		{"multipart", &server.MultipartActionMessage{MinSelections: 2, Cards: map[string][]server.CardState{"B": cards[2:], "A": cards[:2]}}, 0, 0, false, 2},
		{"preview", &server.ShowCardsMessage{}, 0, 0, true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := timeoutAction(tc.input)
			if tc.anyChoice > 0 {
				if a.Count < 0 || a.Count >= tc.anyChoice || a.Cancel != tc.cancel || len(a.Cards) != tc.cards {
					t.Fatalf("bad answer: %+v", a)
				}
				return
			}
			if a.Count != tc.count || a.Cancel != tc.cancel || len(a.Cards) != tc.cards {
				t.Fatalf("bad answer: %+v", a)
			}
		})
	}
}
func TestTurnClockRejectsExpiredAndOldInput(t *testing.T) {
	m := &Match{arenaRules: true, eventloop: NewEventLoop()}
	defer m.eventloop.stop()
	m.turnGeneration.Store(7)
	m.turnDeadline.Store(time.Now().Add(time.Minute).UnixMilli())
	m.scheduleTurnAction([]byte(`{"turnId":6}`), func() { t.Fatal("stale turn ran") })
	if len(m.eventloop.events) != 0 {
		t.Fatal("stale turn queued")
	}
	ran := false
	m.scheduleTurnAction([]byte(`{"turnId":7}`), func() { ran = true })
	m.turnGeneration.Store(8)
	(<-m.eventloop.events)()
	if ran {
		t.Fatal("queued old input ran")
	}
	m.turnDeadline.Store(time.Now().Add(-time.Second).UnixMilli())
	m.scheduleTurnAction([]byte(`{"turnId":8}`), func() { t.Fatal("expired turn ran") })
	if len(m.eventloop.events) != 0 {
		t.Fatal("expired input queued")
	}
}
