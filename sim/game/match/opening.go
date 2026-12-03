package match

import (
	"duel-masters/server"
	"time"
)

type openingMessage struct {
	Header    string          `json:"header"`
	Phase     string          `json:"phase"`
	Round     int             `json:"round"`
	Deadline  int64           `json:"deadline"`
	ServerNow int64           `json:"serverNow"`
	TeamDuel  bool            `json:"teamDuel"`
	Seat      byte            `json:"seat"`
	Players   map[byte]string `json:"players"`
	Reps      [2]byte         `json:"representatives"`
	Vote      byte            `json:"vote"`
	Pick      string          `json:"pick"`
	Locked    [2]bool         `json:"locked"`
	Result    [2]string       `json:"result"`
	Winner    int             `json:"winner"`
	Starter   string          `json:"starter"`
}

func (m *Match) openingViewLocked(seat byte) openingMessage {
	o := m.opening
	msg := openingMessage{Header: "opening", Phase: o.phase, Round: o.round, Deadline: o.deadline.UnixMilli(), ServerNow: time.Now().UnixMilli(), TeamDuel: m.TeamDuel, Seat: seat, Players: map[byte]string{}, Reps: o.reps, Winner: -1}
	for _, p := range m.allPlayers() {
		msg.Players[p.Player.Turn] = p.Username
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
	if m.opening == nil || m.IsEnding() {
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

// Run on the sequential game loop; only authenticated opening messages are
// handled in parallel. No hands or shields exist until the opener is decided.
func (m *Match) playOpening() bool {
	m.joinMu.Lock()
	o := &openingState{phase: "choose", round: 1, reps: [2]byte{1, 2}, winner: -1, wake: make(chan struct{}, 1), deadline: time.Now().Add(openingDuration)}
	if m.TeamDuel {
		o.phase = "nominate"
		o.reps = [2]byte{}
	}
	m.opening = o
	m.broadcastOpeningLocked()
	m.joinMu.Unlock()
	for {
		m.joinMu.Lock()
		if m.IsEnding() {
			m.opening = nil
			m.joinMu.Unlock()
			return false
		}
		now := time.Now()
		if o.complete() || !now.Before(o.deadline) {
			switch o.phase {
			case "nominate":
				o.reps = [2]byte{chooseRepresentative(1, o.votes[1], o.votes[2]), chooseRepresentative(3, o.votes[3], o.votes[4])}
				o.phase = "choose"
				o.deadline = now.Add(openingDuration)
			case "choose":
				for i := range o.picks {
					if o.picks[i] == "" {
						o.picks[i] = randomPick()
					}
				}
				o.winner = roundWinner(o.picks[0], o.picks[1])
				o.phase = "reveal"
				o.deadline = now.Add(revealDuration)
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
				o.deadline = now.Add(openingDuration)
			}
			m.broadcastOpeningLocked()
		}
		deadline := o.deadline
		m.joinMu.Unlock()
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
