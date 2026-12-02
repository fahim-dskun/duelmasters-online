package match

import "fmt"

// combatPair is immutable after publication. It does not change seat ownership.
type combatPair struct{ attacker, defender *Player }

// AreOpponents rejects nil, unregistered, eliminated, and friendly targets.
func (m *Match) AreOpponents(a, b *Player) bool {
	if a == nil || b == nil || a == b || a.IsEliminated() || b.IsEliminated() {
		return false
	}
	ta, tb := m.teamForPlayer(a), m.teamForPlayer(b)
	return ta >= 0 && tb >= 0 && ta != tb
}

// Opponents returns active players on the opposing team in stable order, paired opponent first.
func (m *Match) Opponents(p *Player) []*Player {
	result := make([]*Player, 0, 2)
	if first := m.PairedOpponent(p); m.AreOpponents(p, first) {
		result = append(result, first)
	}
	for _, other := range m.Participants() {
		if m.AreOpponents(p, other) && (len(result) == 0 || result[0] != other) {
			result = append(result, other)
		}
	}
	return result
}

// Opponent preserves single-opponent effects. During combat, the attacker
// targets the selected defender and either defending teammate sees the actual
// attacker. Outside combat it retains the paired-lane default while falling
// back to the surviving enemy if the paired opponent has been eliminated.
func (m *Match) Opponent(p *Player) *Player {
	if pair := m.combat.Load(); pair != nil {
		if p == pair.attacker {
			return pair.defender
		}
		if m.AreOpponents(pair.attacker, p) {
			return pair.attacker
		}
	}
	paired := m.PairedOpponent(p)
	if paired != nil && !paired.IsEliminated() {
		return paired
	}
	for _, enemy := range m.Opponents(p) {
		return enemy
	}
	return paired
}

func (m *Match) beginCombat(attacker, defender *Player) func() {
	previous := m.combat.Swap(&combatPair{attacker, defender})
	return func() { m.combat.Store(previous) }
}

// Choose the attacked enemy before dispatching card effects, so conditional
// attack restrictions and attack-triggered effects see the same target.
func (m *Match) chooseAttackOpponent(p *Player, seat byte) *Player {
	enemies := m.Opponents(p)
	if seat != 0 {
		target := m.PlayerByMatchID(seat)
		if m.AreOpponents(p, target) {
			return target
		}
		if target != nil && target.IsEliminated() {
			m.WarnPlayer(p, "That opponent has already been eliminated")
			return nil
		}
		m.WarnPlayer(p, "You must target an opposing seat")
		return nil
	}
	if len(enemies) == 0 {
		return nil
	}
	if len(enemies) == 1 {
		return enemies[0]
	}
	choices := make([]string, 0, len(enemies)+1)
	for _, enemy := range enemies {
		shields, _ := enemy.Container(SHIELDZONE)
		creatures, _ := enemy.Container(BATTLEZONE)
		choices = append(choices, fmt.Sprintf("%s · Seat %d · %d shields · %d creatures", enemy.Username(), enemy.Turn, len(shields), len(creatures)))
	}
	choices = append(choices, "Cancel attack")
	m.NewMultipleChoiceQuestionAction(p, "Choose which opponent to attack", choices)
	defer m.CloseAction(p)
	for {
		action := p.NextAction()
		if action.Cancel || action.Count == len(enemies) {
			return nil
		}
		if action.Count < 0 || action.Count >= len(enemies) || len(action.Cards) != 0 {
			m.ActionWarning(p, "Choose one of the opposing players")
			continue
		}
		return enemies[action.Count]
	}
}

// Defenders is the attacked player followed by their teammate. Each controls
// their own blockers; neither may make choices for the other.
func (m *Match) Defenders(attacker, target *Player) []*Player {
	if !m.AreOpponents(attacker, target) {
		return nil
	}
	result := []*Player{target}
	for _, enemy := range m.Opponents(attacker) {
		if enemy != target {
			result = append(result, enemy)
		}
	}
	return result
}

func (m *Match) sendToPlayer(p *Player, message interface{}) {
	if ref := m.PlayerRef(p); ref != nil && ref.Socket != nil {
		ref.Socket.Send(message)
	}
}
