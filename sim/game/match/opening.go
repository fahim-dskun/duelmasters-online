package match

import (
	"duel-masters/server"
	"fmt"
	"strings"
	"time"
)

type openingMessage struct {
	Header              string                           `json:"header"`
	Phase               string                           `json:"phase"`
	Round               int                              `json:"round"`
	Deadline            int64                            `json:"deadline"`
	ServerNow           int64                            `json:"serverNow"`
	RemainingMs         int64                            `json:"remainingMs,omitempty"`
	Paused              bool                             `json:"paused,omitempty"`
	TeamDuel            bool                             `json:"teamDuel"`
	Seat                byte                             `json:"seat"`
	Players             map[byte]string                  `json:"players"`
	Avatars             map[byte]string                  `json:"avatars,omitempty"`
	Reps                [2]byte                          `json:"representatives"`
	Vote                byte                             `json:"vote"`
	Pick                string                           `json:"pick"`
	Locked              [2]bool                          `json:"locked"`
	Result              [2]string                        `json:"result"`
	AutoPicked          [2]bool                          `json:"autoPicked,omitempty"`
	Winner              int                              `json:"winner"`
	Starter             string                           `json:"starter"`
	DisconnectedPlayers []server.DisconnectedPlayerState `json:"disconnectedPlayers,omitempty"`
}

func formatOpeningPickLabel(pick string) string {
	if pick == "" {
		return ""
	}
	return strings.ToUpper(pick[:1]) + pick[1:]
}

func (m *Match) openingViewLocked(seat byte) openingMessage {
	o := m.opening
	now := time.Now()
	deadlineMs := o.deadline.UnixMilli()
	remainingMs := o.remainingMs
	if o.paused {
		deadlineMs = 0
	} else {
		remainingMs = max(int64(0), deadlineMs-now.UnixMilli())
	}
	msg := openingMessage{
		Header:              "opening",
		Phase:               o.phase,
		Round:               o.round,
		Deadline:            deadlineMs,
		ServerNow:           now.UnixMilli(),
		RemainingMs:         remainingMs,
		Paused:              o.paused,
		TeamDuel:            m.TeamDuel,
		Seat:                seat,
		Players:             map[byte]string{},
		Avatars:             map[byte]string{},
		Reps:                o.reps,
		Winner:              -1,
		DisconnectedPlayers: m.disconnectedPlayersLocked(now.UnixMilli()),
	}
	for _, p := range m.allPlayers() {
		msg.Players[p.Player.Turn] = p.Username
		if p.Avatar != "" {
			msg.Avatars[p.Player.Turn] = p.Avatar
		}
	}
	if seat > 0 {
		msg.Vote = o.votes[seat]
		team := openingTeam(seat, m.TeamDuel)
		if team >= 0 && o.reps[team] == seat {
			msg.Pick = o.picks[team]
		}
	}
	msg.Locked = [2]bool{o.picks[0] != "", o.picks[1] != ""}
	if o.phase == "reveal" {
		msg.Result = o.picks
		msg.AutoPicked = o.autoPicked
		msg.Winner = o.winner
		if o.winner >= 0 {
			starter := byte(1)
			if o.winner == 1 {
				starter = 2
				if m.TeamDuel {
					starter = 3
				}
			}
			msg.Starter = msg.Players[starter]
		}
	}
	return msg
}
func (m *Match) broadcastOpeningLocked() {
	for _, p := range m.allPlayers() {
		if p.Socket != nil {
			p.Socket.Send(m.openingViewLocked(p.Player.Turn))
		}
	}
	for _, s := range m.spectators.Iter() {
		if s.Socket != nil {
			s.Socket.Send(m.openingViewLocked(0))
		}
	}
}
func (m *Match) openingChoice(s *server.Socket, phase string, round int, vote byte, pick string) {
	m.joinMu.Lock()
	defer m.joinMu.Unlock()
	if m.opening == nil || m.opening.paused || m.IsEnding() {
		return
	}
	p, err := m.PlayerForSocket(s)
	if err != nil {
		return
	}
	if m.opening.accept(p.Player.Turn, m.TeamDuel, phase, round, vote, pick, time.Now()) {
		m.broadcastOpeningLocked()
		select {
		case m.opening.wake <- struct{}{}:
		default:
		}
	}
}

func (m *Match) playerNameBySeatLocked(seat byte) string {
	for _, p := range m.allPlayers() {
		if p.Player != nil && p.Player.Turn == seat {
			return p.Username
		}
	}
	return fmt.Sprintf("Seat %d", seat)
}

func (m *Match) logOpeningRepresentativesLocked(o *openingState) {
	if !m.TeamDuel {
		return
	}
	nameA := m.playerNameBySeatLocked(o.reps[0])
	nameB := m.playerNameBySeatLocked(o.reps[1])
	noteA, noteB := "", ""
	if o.repAuto[0] {
		noteA = " (randomly selected)"
	}
	if o.repAuto[1] {
		noteB = " (randomly selected)"
	}
	m.Chat("Server", fmt.Sprintf("2v2 Opening Representatives — Team A: %s%s · Team B: %s%s", nameA, noteA, nameB, noteB))
}

func (m *Match) logOpeningRoundLocked(o *openingState) {
	nameA := m.playerNameBySeatLocked(o.reps[0])
	nameB := m.playerNameBySeatLocked(o.reps[1])
	pickA := formatOpeningPickLabel(o.picks[0])
	pickB := formatOpeningPickLabel(o.picks[1])
	if o.autoPicked[0] {
		pickA += " (auto-selected on timeout)"
	}
	if o.autoPicked[1] {
		pickB += " (auto-selected on timeout)"
	}

	if o.winner < 0 {
		m.Chat("Server", fmt.Sprintf("Opening RPS Round %d: %s chose %s vs %s chose %s — Tie! Rematch.", o.round, nameA, pickA, nameB, pickB))
		return
	}

	starterSeat := byte(1)
	winTeamLabel := "Team A"
	if o.winner == 1 {
		starterSeat = 2
		winTeamLabel = "Team B"
		if m.TeamDuel {
			starterSeat = 3
		}
	}
	starterName := m.playerNameBySeatLocked(starterSeat)
	if m.TeamDuel {
		winnerRepName := nameA
		if o.winner == 1 {
			winnerRepName = nameB
		}
		m.Chat("Server", fmt.Sprintf("Opening RPS Round %d: %s chose %s vs %s chose %s — %s (%s) wins! %s takes the first turn.", o.round, nameA, pickA, nameB, pickB, winTeamLabel, winnerRepName, starterName))
		return
	}
	m.Chat("Server", fmt.Sprintf("Opening RPS Round %d: %s chose %s vs %s chose %s — %s wins and takes the first turn.", o.round, nameA, pickA, nameB, pickB, starterName))
}

// Run on the sequential game loop; only authenticated opening messages are
// handled in parallel. No hands or shields exist until the opener is decided.
func (m *Match) playOpening() bool {
	m.joinMu.Lock()
	o := &openingState{phase: "choose", round: 1, reps: [2]byte{1, 2}, winner: -1, wake: make(chan struct{}, 1), deadline: time.Now().Add(openingDuration)}
	if m.TeamDuel {
		o.phase = "nominate"
		o.reps = [2]byte{}
	}
	if m.hasDisconnectedPlayersLocked() {
		o.paused = true
		o.remainingMs = openingDuration.Milliseconds()
	}
	m.opening = o
	m.broadcastOpeningLocked()
	m.notifyBotsOpeningLocked(o)
	m.joinMu.Unlock()
	for {
		m.joinMu.Lock()
		if m.IsEnding() {
			m.opening = nil
			m.joinMu.Unlock()
			return false
		}
		paused := o.paused
		now := time.Now()
		if !paused && (o.complete() || !now.Before(o.deadline)) {
			notifyOpening := false
			switch o.phase {
			case "nominate":
				o.repAuto[0] = (o.votes[1] == 0 && o.votes[2] == 0) || (o.votes[1] != 0 && o.votes[2] != 0 && o.votes[1] != o.votes[2])
				o.repAuto[1] = (o.votes[3] == 0 && o.votes[4] == 0) || (o.votes[3] != 0 && o.votes[4] != 0 && o.votes[3] != o.votes[4])
				o.reps = [2]byte{chooseRepresentative(1, o.votes[1], o.votes[2]), chooseRepresentative(3, o.votes[3], o.votes[4])}
				o.phase = "choose"
				o.deadline = now.Add(openingDuration)
				m.logOpeningRepresentativesLocked(o)
				notifyOpening = true
			case "choose":
				o.autoPicked = [2]bool{}
				for i := range o.picks {
					if o.picks[i] == "" {
						o.picks[i] = randomPick()
						o.autoPicked[i] = true
					}
				}
				o.winner = roundWinner(o.picks[0], o.picks[1])
				o.phase = "reveal"
				o.deadline = now.Add(revealDuration)
				// Log only once both picks are finalized.
				m.logOpeningRoundLocked(o)
			case "reveal":
				if o.winner >= 0 {
					starter := m.Player1
					if o.winner == 1 {
						starter = m.Player2
					}
					m.StartingPlayerID = starter.UID
					m.opening = nil
					m.Broadcast(server.Message{Header: "opening_done"})
					m.joinMu.Unlock()
					return true
				}
				o.phase = "choose"
				o.round++
				o.picks = [2]string{}
				o.autoPicked = [2]bool{}
				o.deadline = now.Add(openingDuration)
				notifyOpening = true
			}
			m.broadcastOpeningLocked()
			if notifyOpening {
				m.notifyBotsOpeningLocked(o)
			}
		}
		deadline := o.deadline
		paused = o.paused
		m.joinMu.Unlock()
		if paused {
			select {
			case <-o.wake:
			case <-m.eventloop.exit:
				return false
			}
			continue
		}
		timer := time.NewTimer(time.Until(deadline))
		select {
		case <-timer.C:
		case <-o.wake:
		case <-m.eventloop.exit:
			timer.Stop()
			return false
		}
		timer.Stop()
	}
}

func (m *Match) notifyBotsOpeningLocked(o *openingState) {
	if o == nil || m.IsEnding() {
		return
	}
	for _, ref := range m.allPlayers() {
		if ref == nil || !ref.IsBot || ref.BotDriver == nil {
			continue
		}
		ref.BotDriver.OnOpening(m, ref, o.phase, o.round, o.reps)
	}
}
