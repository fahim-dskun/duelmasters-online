package match

import (
	"duel-masters/server"
	"encoding/json"
	"errors"
	"math/rand"
	"strings"
	"time"
)

const (
	TimerPresetTurbo     = "turbo"
	TimerPresetDefault   = "default"
	TimerPresetLong      = "long"
	TimerPresetUnlimited = "unlimited"

	turboTurnDuration      = 60 * time.Second
	defaultTurnDuration    = 90 * time.Second
	longTurnDuration       = 120 * time.Second
	decisionDuration       = 20 * time.Second
	reconnectGraceDuration = 120 * time.Second
)

// NormalizeTurnTimerPreset maps user or API timer values into a canonical preset
// and duration. Unlimited returns a zero duration.
func NormalizeTurnTimerPreset(raw string) (string, time.Duration, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", TimerPresetDefault, "90", "90s":
		return TimerPresetDefault, defaultTurnDuration, nil
	case TimerPresetTurbo, "60", "60s":
		return TimerPresetTurbo, turboTurnDuration, nil
	case TimerPresetLong, "120", "120s":
		return TimerPresetLong, longTurnDuration, nil
	case TimerPresetUnlimited, "none", "no-limit", "nolimit", "0", "0s":
		return TimerPresetUnlimited, 0, nil
	default:
		return "", 0, errors.New("turn timer preset must be turbo, default, long, or unlimited")
	}
}

// EnableArenaRules is called before the lobby releases any duel tokens.
// The legacy service API retains its explicitly configured starting player.
func (m *Match) EnableArenaRules() {
	m.clockMu.Lock()
	if m.turnPreset == "" {
		m.turnPreset = TimerPresetDefault
		m.turnDuration = defaultTurnDuration
	}
	if m.decisionWake == nil {
		m.decisionWake = make(chan struct{}, 1)
	}
	m.clockMu.Unlock()
	m.arenaRules = true
}

// SetTurnTimer configures the match turn duration preset before the match starts.
func (m *Match) SetTurnTimer(preset string, duration time.Duration) {
	m.clockMu.Lock()
	m.turnPreset = preset
	m.turnDuration = duration
	m.clockMu.Unlock()
}

func (m *Match) TurnDurationSeconds() int {
	m.clockMu.Lock()
	defer m.clockMu.Unlock()
	if !m.arenaRules {
		return 0
	}
	if m.turnPreset == "" {
		return int(defaultTurnDuration / time.Second)
	}
	return int(m.turnDuration / time.Second)
}

func (m *Match) wakeDecisionWaiter() {
	if m.decisionWake == nil {
		return
	}
	select {
	case m.decisionWake <- struct{}{}:
	default:
	}
}

func (m *Match) turnExpired() bool {
	if !m.arenaRules {
		return false
	}
	m.clockMu.Lock()
	dur := m.turnDuration
	if m.turnPreset == "" {
		dur = defaultTurnDuration
	}
	paused := m.turnPaused
	m.clockMu.Unlock()
	if dur <= 0 || paused {
		return false
	}
	d := m.turnDeadline.Load()
	return d > 0 && time.Now().UnixMilli() >= d
}

func (m *Match) armTurnTimerLocked(id uint64, remaining time.Duration) {
	if m.turnTimer != nil {
		m.turnTimer.Stop()
	}
	m.turnTimer = time.AfterFunc(remaining, func() {
		// Unlike ordinary input, the clock event must not be dropped when the
		// bounded gameplay queue is full. Never block past disposal.
		select {
		case <-m.eventloop.exit:
		case m.eventloop.events <- func() {
			if m.IsEnding() {
				return
			}
			m.clockMu.Lock()
			if m.turnGeneration.Load() != id || m.turnPaused || m.decisionActive || m.turnDuration <= 0 {
				m.clockMu.Unlock()
				return
			}
			deadline := m.turnDeadline.Load()
			if deadline <= 0 || time.Now().UnixMilli() < deadline {
				m.clockMu.Unlock()
				return
			}
			m.clockMu.Unlock()
			m.Chat("Server", "Time is up — the turn passes automatically.")
			m.endTurn(true)
		}:
		}
	})
}

func (m *Match) startTurnClock() {
	if !m.arenaRules {
		return
	}
	m.clockMu.Lock()
	if m.turnPreset == "" {
		m.turnPreset = TimerPresetDefault
		m.turnDuration = defaultTurnDuration
	}
	if m.turnTimer != nil {
		m.turnTimer.Stop()
		m.turnTimer = nil
	}
	id := m.turnGeneration.Add(1)
	m.decisionActive = false
	m.decisionPlayer = nil
	m.decisionPromptID = 0
	m.decisionDeadline = 0
	m.decisionRemainingMs = 0
	m.decisionPaused = false

	if m.turnDuration <= 0 {
		m.turnRemainingMs = 0
		m.turnDeadline.Store(0)
		m.turnPaused = m.disconnectPauseCount > 0
		m.clockMu.Unlock()
		return
	}

	m.turnRemainingMs = m.turnDuration.Milliseconds()
	if m.disconnectPauseCount > 0 {
		m.turnPaused = true
		m.turnDeadline.Store(0)
		m.clockMu.Unlock()
		return
	}
	m.turnPaused = false
	m.turnDeadline.Store(time.Now().Add(m.turnDuration).UnixMilli())
	m.armTurnTimerLocked(id, m.turnDuration)
	m.clockMu.Unlock()
}

func (m *Match) beginDecision(player *Player, promptID uint64) {
	if !m.arenaRules || m.IsEnding() {
		return
	}
	now := time.Now().UnixMilli()
	m.clockMu.Lock()
	if m.turnPreset == "" {
		m.turnPreset = TimerPresetDefault
		m.turnDuration = defaultTurnDuration
	}
	if m.turnDuration > 0 && !m.turnPaused {
		if deadline := m.turnDeadline.Load(); deadline > 0 {
			rem := deadline - now
			if rem < 0 {
				rem = 0
			}
			m.turnRemainingMs = rem
			m.turnDeadline.Store(0)
		}
		if m.turnTimer != nil {
			m.turnTimer.Stop()
			m.turnTimer = nil
		}
	}
	m.turnPaused = true
	m.decisionActive = true
	m.decisionPlayer = player
	m.decisionPromptID = promptID
	m.decisionRemainingMs = decisionDuration.Milliseconds()
	if m.disconnectPauseCount > 0 {
		m.decisionPaused = true
		m.decisionDeadline = 0
	} else {
		m.decisionPaused = false
		m.decisionDeadline = now + m.decisionRemainingMs
	}
	m.clockMu.Unlock()

	m.wakeDecisionWaiter()
	m.broadcastTimerSync()
}

func (m *Match) endDecision(player *Player) {
	if !m.arenaRules {
		return
	}
	now := time.Now().UnixMilli()
	shouldExpireTurn := false
	expiredGen := uint64(0)

	m.clockMu.Lock()
	if !m.decisionActive || (player != nil && m.decisionPlayer != player) {
		m.clockMu.Unlock()
		return
	}
	m.decisionActive = false
	m.decisionPlayer = nil
	m.decisionPromptID = 0
	m.decisionDeadline = 0
	m.decisionRemainingMs = 0
	m.decisionPaused = false

	if m.disconnectPauseCount == 0 {
		m.turnPaused = false
		if m.turnDuration > 0 && !m.IsEnding() && m.turnGeneration.Load() > 0 {
			if m.turnRemainingMs <= 0 {
				shouldExpireTurn = true
				expiredGen = m.turnGeneration.Load()
				m.turnDeadline.Store(0)
			} else {
				id := m.turnGeneration.Load()
				rem := time.Duration(m.turnRemainingMs) * time.Millisecond
				m.turnDeadline.Store(now + m.turnRemainingMs)
				m.armTurnTimerLocked(id, rem)
			}
		}
	}
	m.clockMu.Unlock()

	m.wakeDecisionWaiter()
	m.broadcastTimerSync()

	if shouldExpireTurn {
		select {
		case <-m.eventloop.exit:
		case m.eventloop.events <- func() {
			if m.IsEnding() || m.turnGeneration.Load() != expiredGen {
				return
			}
			m.clockMu.Lock()
			paused := m.turnPaused || m.decisionActive || m.turnDuration <= 0
			m.clockMu.Unlock()
			if paused {
				return
			}
			m.Chat("Server", "Time is up — the turn passes automatically.")
			m.endTurn(true)
		}:
		}
	}
}

func (m *Match) pauseTimersForDisconnectLocked() {
	now := time.Now().UnixMilli()
	m.clockMu.Lock()
	m.disconnectPauseCount++
	if m.disconnectPauseCount == 1 {
		if m.turnDuration > 0 && !m.turnPaused {
			if deadline := m.turnDeadline.Load(); deadline > 0 {
				rem := deadline - now
				if rem < 0 {
					rem = 0
				}
				m.turnRemainingMs = rem
				m.turnDeadline.Store(0)
			}
			if m.turnTimer != nil {
				m.turnTimer.Stop()
				m.turnTimer = nil
			}
			m.turnPaused = true
		}
		if m.decisionActive && !m.decisionPaused {
			if m.decisionDeadline > 0 {
				rem := m.decisionDeadline - now
				if rem < 1000 {
					rem = 1000
				}
				m.decisionRemainingMs = rem
				m.decisionDeadline = 0
			}
			m.decisionPaused = true
		}
	}
	m.clockMu.Unlock()

	if m.opening != nil && !m.opening.paused {
		m.opening.paused = true
		m.opening.remainingMs = max(int64(0), time.Until(m.opening.deadline).Milliseconds())
		select {
		case m.opening.wake <- struct{}{}:
		default:
		}
	}

	m.wakeDecisionWaiter()
}

func (m *Match) resumeTimersAfterDisconnectLocked() {
	now := time.Now().UnixMilli()
	shouldExpireTurn := false
	expiredGen := uint64(0)

	m.clockMu.Lock()
	if m.disconnectPauseCount > 0 {
		m.disconnectPauseCount--
	}
	if m.disconnectPauseCount == 0 {
		if m.decisionActive {
			m.decisionPaused = false
			if m.decisionRemainingMs <= 0 {
				m.decisionRemainingMs = 1000
			}
			m.decisionDeadline = now + m.decisionRemainingMs
		} else if m.turnDuration > 0 && m.turnPaused && !m.IsEnding() && m.turnGeneration.Load() > 0 {
			m.turnPaused = false
			if m.turnRemainingMs <= 0 {
				shouldExpireTurn = true
				expiredGen = m.turnGeneration.Load()
			} else {
				id := m.turnGeneration.Load()
				rem := time.Duration(m.turnRemainingMs) * time.Millisecond
				m.turnDeadline.Store(now + m.turnRemainingMs)
				m.armTurnTimerLocked(id, rem)
			}
		} else {
			m.turnPaused = false
		}
	}
	stillPaused := m.disconnectPauseCount > 0
	m.clockMu.Unlock()

	if !stillPaused && m.opening != nil && m.opening.paused {
		m.opening.paused = false
		rem := time.Duration(max(int64(500), m.opening.remainingMs)) * time.Millisecond
		m.opening.deadline = time.Now().Add(rem)
		select {
		case m.opening.wake <- struct{}{}:
		default:
		}
	}

	m.wakeDecisionWaiter()

	if shouldExpireTurn {
		select {
		case <-m.eventloop.exit:
		case m.eventloop.events <- func() {
			if m.IsEnding() || m.turnGeneration.Load() != expiredGen {
				return
			}
			m.clockMu.Lock()
			paused := m.turnPaused || m.decisionActive || m.turnDuration <= 0
			m.clockMu.Unlock()
			if paused {
				return
			}
			m.Chat("Server", "Time is up — the turn passes automatically.")
			m.endTurn(true)
		}:
		}
	}
}

func (m *Match) stopAllTimers() {
	m.clockMu.Lock()
	if m.turnTimer != nil {
		m.turnTimer.Stop()
		m.turnTimer = nil
	}
	m.turnDeadline.Store(0)
	m.decisionDeadline = 0
	m.clockMu.Unlock()
}

type timerSnapshot struct {
	serverNow           int64
	turnDeadline        int64
	turnDurationSeconds int
	turnRemainingMs     int64
	turnPaused          bool
	decisionDeadline    int64
	decisionRemainingMs int64
	decisionPaused      bool
	decisionSeat        byte
	decisionUsername    string
	botThinkingSeat     byte
	botThinkingName     string
}

func (m *Match) snapshotTimers(now int64) timerSnapshot {
	m.clockMu.Lock()
	defer m.clockMu.Unlock()

	turnDurSec := 0
	if m.arenaRules {
		if m.turnPreset == "" {
			turnDurSec = int(defaultTurnDuration / time.Second)
		} else {
			turnDurSec = int(m.turnDuration / time.Second)
		}
	}

	turnDeadline := m.turnDeadline.Load()
	turnRem := m.turnRemainingMs
	if !m.turnPaused && turnDeadline > 0 {
		turnRem = max(int64(0), turnDeadline-now)
	}

	decisionDeadline := m.decisionDeadline
	decisionRem := m.decisionRemainingMs
	if m.decisionActive && !m.decisionPaused && decisionDeadline > 0 {
		decisionRem = max(int64(0), decisionDeadline-now)
	}

	var decisionSeat byte
	var decisionUsername string
	if m.decisionActive && m.decisionPlayer != nil {
		decisionSeat = m.decisionPlayer.Turn
		decisionUsername = m.decisionPlayer.Username()
	}

	return timerSnapshot{
		serverNow:           now,
		turnDeadline:        turnDeadline,
		turnDurationSeconds: turnDurSec,
		turnRemainingMs:     turnRem,
		turnPaused:          m.turnPaused,
		decisionDeadline:    decisionDeadline,
		decisionRemainingMs: decisionRem,
		decisionPaused:      m.decisionPaused,
		decisionSeat:        decisionSeat,
		decisionUsername:    decisionUsername,
		botThinkingSeat:     m.botThinkingSeat,
		botThinkingName:     m.botThinkingName,
	}
}

func (m *Match) timerSyncMessage(disconnected []server.DisconnectedPlayerState) server.TimerSyncMessage {
	snap := m.snapshotTimers(time.Now().UnixMilli())
	return server.TimerSyncMessage{
		Header:              "timer_update",
		ServerNow:           snap.serverNow,
		TurnDeadline:        snap.turnDeadline,
		TurnDurationSeconds: snap.turnDurationSeconds,
		TurnRemainingMs:     snap.turnRemainingMs,
		TurnPaused:          snap.turnPaused,
		DecisionDeadline:    snap.decisionDeadline,
		DecisionRemainingMs: snap.decisionRemainingMs,
		DecisionPaused:      snap.decisionPaused,
		DecisionSeat:        snap.decisionSeat,
		DecisionUsername:    snap.decisionUsername,
		BotThinkingSeat:     snap.botThinkingSeat,
		BotThinkingName:     snap.botThinkingName,
		DisconnectedPlayers: disconnected,
	}
}

func (m *Match) broadcastTimerSync() {
	if !m.arenaRules || m.IsClosed() {
		return
	}
	m.joinMu.Lock()
	disconnected := m.disconnectedPlayersLocked(time.Now().UnixMilli())
	m.joinMu.Unlock()
	m.Broadcast(m.timerSyncMessage(disconnected))
}

func (m *Match) broadcastTimerSyncLocked() {
	if !m.arenaRules || m.IsClosed() {
		return
	}
	disconnected := m.disconnectedPlayersLocked(time.Now().UnixMilli())
	m.Broadcast(m.timerSyncMessage(disconnected))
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

func pickRandomCards(cards []server.CardState, count int) []string {
	if count <= 0 || len(cards) == 0 {
		return nil
	}
	if count > len(cards) {
		count = len(cards)
	}
	perm := rand.Perm(len(cards))
	chosen := make([]string, 0, count)
	for i := 0; i < count; i++ {
		chosen = append(chosen, cards[perm[i]].CardID)
	}
	return chosen
}

// Resolve already-started effects without abandoning a half-paid spell or
// leaving an attack in an invalid state. Optional prompts decline; mandatory
// prompts choose a valid random selection from their server-owned options.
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
				cancelled := false
				for i, c := range msg.Choices {
					if c == "Cancel attack" {
						a.Count = i
						a.Cancel = true
						cancelled = true
						break
					}
				}
				if !cancelled {
					a.Count = rand.Intn(len(msg.Choices))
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
			a.Cards = pickRandomCards(msg.Cards, msg.MinSelections)
		}
	case *server.MultipartActionMessage:
		a.PromptID = msg.PromptID
		if msg.Cancellable {
			a.Cancel = true
			break
		}
		pool := make([]server.CardState, 0)
		for _, list := range msg.Cards {
			pool = append(pool, list...)
		}
		a.Cards = pickRandomCards(pool, msg.MinSelections)
	case *server.ShowCardsMessage:
		a.PromptID = msg.PromptID
		a.Cancel = true
	default:
		a.Cancel = true
	}
	return a
}
