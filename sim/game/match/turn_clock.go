package match

import (
	"duel-masters/server"
	"encoding/json"
	"sort"
	"time"
)

const turnDuration = time.Minute

// EnableArenaRules is called before the lobby releases any duel tokens.
// The legacy service API retains its explicitly configured starting player.
func (m *Match) EnableArenaRules() { m.arenaRules = true }

func (m *Match) turnExpired() bool {
	d := m.turnDeadline.Load()
	return d > 0 && time.Now().UnixMilli() >= d
}
func (m *Match) startTurnClock() {
	if !m.arenaRules {
		return
	}
	if m.turnTimer != nil {
		m.turnTimer.Stop()
	}
	id := m.turnGeneration.Add(1)
	m.turnDeadline.Store(time.Now().Add(turnDuration).UnixMilli())
	m.turnTimer = time.AfterFunc(turnDuration, func() {
		// Unlike ordinary input, the clock event must not be dropped when the
		// bounded gameplay queue is full. Never block past disposal.
		select {
		case <-m.eventloop.exit:
		case m.eventloop.events <- func() {
			if m.IsEnding() || m.turnGeneration.Load() != id {
				return
			}
			m.Chat("Server", "Time is up — the turn passes automatically.")
			m.endTurn(true)
		}:
		}
	})
}

// Only the sequential loop changes turns. Capture the turn generation when
// an input arrives; a queued action can never affect a later extra turn.
func (m *Match) scheduleTurnAction(data []byte, event func()) {
	id := m.turnGeneration.Load()
	if m.arenaRules {
		var input struct {
			TurnID uint64 `json:"turnId"`
		}
		if err := json.Unmarshal(data, &input); err != nil || input.TurnID != id || id == 0 || m.turnExpired() {
			return
		}
	}
	m.eventloop.schedule(func() {
		if m.arenaRules && (m.turnGeneration.Load() != id || m.turnExpired()) {
			return
		}
		event()
	}, SequentialEvent)
}

// Resolve already-started effects without abandoning a half-paid spell or
// leaving an attack in an invalid state. Optional prompts decline; mandatory
// prompts choose the minimum legal selection from their server-owned options.
func timeoutAction(data interface{}) PlayerAction {
	a := PlayerAction{}
	switch msg := data.(type) {
	case *server.ActionMessage:
		a.PromptID = msg.PromptID
		switch msg.ActionType {
		case "count":
			a.Count = msg.MinSelections
		case "question", "searchable":
			if len(msg.Choices) == 0 {
				a.Cancel = true
			} else {
				for i, c := range msg.Choices {
					if c == "Cancel attack" {
						a.Count = i
						a.Cancel = true
						break
					}
				}
			}
		case "order":
			for _, c := range msg.Cards {
				a.Cards = append(a.Cards, c.CardID)
			}
		default:
			if msg.Cancellable {
				a.Cancel = true
				break
			}
			for i, c := range msg.Cards {
				if i >= msg.MinSelections {
					break
				}
				a.Cards = append(a.Cards, c.CardID)
			}
		}
	case *server.MultipartActionMessage:
		a.PromptID = msg.PromptID
		if msg.Cancellable {
			a.Cancel = true
			break
		}
		keys := make([]string, 0, len(msg.Cards))
		for k := range msg.Cards {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			for _, c := range msg.Cards[k] {
				if len(a.Cards) >= msg.MinSelections {
					break
				}
				a.Cards = append(a.Cards, c.CardID)
			}
		}
	case *server.ShowCardsMessage:
		a.PromptID = msg.PromptID
		a.Cancel = true
	default:
		a.Cancel = true
	}
	return a
}
