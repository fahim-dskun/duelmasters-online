package fx

import (
	"duel-masters/game/cnd"
	gamefx "duel-masters/game/fx"
	"duel-masters/game/match"
	"duel-masters/server"
	"duel-masters/tests/scenario"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

const teamTestCreature = "team-combat-test-creature"
const teamTestBlocker = "team-combat-test-blocker"
const teamTestTrigger = "team-combat-test-trigger"

func combatFixture(t *testing.T) (*match.Match, [4]*match.PlayerReference, [4]*scenario.MockConnection) {
	t.Helper()
	match.AddCard(teamTestCreature, func(c *match.Card) {
		c.Name = "Test attacker"
		c.Power = 4000
		c.Use(gamefx.Creature)
		c.AddCondition(cnd.Creature, nil, nil)
	})
	match.AddCard(teamTestBlocker, func(c *match.Card) {
		c.Name = "Test blocker"
		c.Power = 1000
		c.Use(gamefx.Creature, gamefx.Blocker())
		c.AddCondition(cnd.Creature, nil, nil)
		c.AddCondition(cnd.Blocker, true, c.ID)
	})
	match.AddCard(teamTestTrigger, func(c *match.Card) {
		c.Name = "Test trigger"
		c.Power = 2000
		c.Use(gamefx.Creature, gamefx.ShieldTrigger)
		c.AddCondition(cnd.Creature, nil, nil)
		c.AddCondition(cnd.ShieldTrigger, true, c.ID)
	})
	var seats [4]match.SeatConfig
	for i := range seats {
		seats[i] = match.SeatConfig{UID: fmt.Sprint(i + 1), Username: fmt.Sprintf("Seat %d", i+1)}
	}
	m := match.NewSystem().NewTeamMatch("Combat integration test", seats, false, match.FormatDescriptor{}, "1")
	var refs [4]*match.PlayerReference
	var connections [4]*scenario.MockConnection
	for i, seat := range seats {
		p := match.NewPlayer(m, byte(i+1))
		p.Ready = true
		deck := make([]string, 40)
		for j := range deck {
			deck[j] = teamTestCreature
		}
		p.CreateDeck(deck)
		connections[i] = scenario.NewMockConnection()
		refs[i] = match.NewPlayerReference(p, server.NewSocket(connections[i], m, seat.UID, seat.Username))
		m.Teams[i/2].Players[i%2] = refs[i]
	}
	m.Player1 = refs[0]
	m.Player2 = refs[2]
	m.Start()
	t.Cleanup(m.Dispose)
	if !m.Started || m.Turn != 1 {
		t.Fatal("four-seat setup did not start")
	}
	return m, refs, connections
}

func teamSpawn(t *testing.T, p *match.Player, kind, zone string) *match.Card {
	t.Helper()
	c, err := p.SpawnCard(kind, match.HAND)
	if err != nil {
		t.Fatal(err)
	}
	if zone != match.HAND {
		c, err = p.MoveCard(c.ID, match.HAND, zone, "test-setup")
		if err != nil {
			t.Fatal(err)
		}
	}
	return c
}
func teamPrompt(t *testing.T, conn *scenario.MockConnection, from int) *server.ActionMessage {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		for _, raw := range conn.JSONMessagesSince(from) {
			var msg server.ActionMessage
			if json.Unmarshal([]byte(raw), &msg) == nil && msg.Header == "action" {
				return &msg
			}
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("timed out waiting for action prompt")
	return nil
}
func teamAnswer(m *match.Match, p *match.PlayerReference, prompt *server.ActionMessage, cancel bool, count int, cards ...string) {
	payload, _ := json.Marshal(struct {
		Header string `json:"header"`
		match.PlayerAction
	}{"action", match.PlayerAction{PromptID: prompt.PromptID, Cards: cards, Cancel: cancel, Count: count}})
	m.Parse(p.Socket, payload)
}
func teamAttack(t *testing.T, m *match.Match, p *match.PlayerReference, attacker *match.Card, seat byte, face bool) <-chan struct{} {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() {
			if r := recover(); r != nil && !match.IsMatchDisposed(r) {
				t.Errorf("combat panicked: %v", r)
			}
		}()
		if face {
			m.AttackPlayer(p, attacker.ID, seat)
		} else {
			m.AttackCreature(p, attacker.ID, seat)
		}
	}()
	return done
}
func teamDone(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("combat did not finish")
	}
}
func teamHasCard(prompt *server.ActionMessage, id string) bool {
	for _, c := range prompt.Cards {
		if c.CardID == id {
			return true
		}
	}
	return false
}

func TestTeamCrossLaneShieldAttackAndAlliedBlock(t *testing.T) {
	m, p, c := combatFixture(t)
	attacker := teamSpawn(t, p[0].Player, teamTestCreature, match.BATTLEZONE)
	allyBlocker := teamSpawn(t, p[1].Player, teamTestBlocker, match.BATTLEZONE)
	firstBlocker := teamSpawn(t, p[3].Player, teamTestBlocker, match.BATTLEZONE)
	rescueBlocker := teamSpawn(t, p[2].Player, teamTestBlocker, match.BATTLEZONE)
	start := c[0].JSONWriteCount()
	firstStart := c[3].JSONWriteCount()
	rescueStart := c[2].JSONWriteCount()
	done := teamAttack(t, m, p[0], attacker, 4, true)
	shields := teamPrompt(t, c[0], start)
	targetShields, _ := p[3].Player.Container(match.SHIELDZONE)
	otherShields, _ := p[2].Player.Container(match.SHIELDZONE)
	if !teamHasCard(shields, targetShields[0].ID) || teamHasCard(shields, otherShields[0].ID) {
		t.Fatal("shield prompt belongs to wrong enemy")
	}
	teamAnswer(m, p[0], shields, false, 0, targetShields[0].ID)
	first := teamPrompt(t, c[3], firstStart)
	if !teamHasCard(first, firstBlocker.ID) || teamHasCard(first, rescueBlocker.ID) || teamHasCard(first, allyBlocker.ID) {
		t.Fatal("blocker ownership violated")
	}
	teamAnswer(m, p[3], first, true, 0)
	rescue := teamPrompt(t, c[2], rescueStart)
	if !teamHasCard(rescue, rescueBlocker.ID) || teamHasCard(rescue, allyBlocker.ID) {
		t.Fatal("wrong shared blocker options")
	}
	teamAnswer(m, p[2], rescue, false, 0, rescueBlocker.ID)
	teamDone(t, done)
	if rescueBlocker.Zone != match.GRAVEYARD || targetShields[0].Zone != match.SHIELDZONE || !attacker.Tapped || allyBlocker.Tapped || firstBlocker.Tapped {
		t.Fatal("shared block did not resolve correctly")
	}
	if m.Opponent(p[0].Player) != p[2].Player {
		t.Fatal("combat scope leaked after resolution")
	}
}

func TestTeamCrossLaneCreatureAttackAndPass(t *testing.T) {
	m, p, c := combatFixture(t)
	attacker := teamSpawn(t, p[0].Player, teamTestCreature, match.BATTLEZONE)
	target := teamSpawn(t, p[3].Player, teamTestBlocker, match.BATTLEZONE)
	target.Tapped = true
	paired := teamSpawn(t, p[2].Player, teamTestBlocker, match.BATTLEZONE)
	paired.Tapped = true
	rescue := teamSpawn(t, p[2].Player, teamTestBlocker, match.BATTLEZONE)
	from := c[0].JSONWriteCount()
	rescueFrom := c[2].JSONWriteCount()
	done := teamAttack(t, m, p[0], attacker, 4, false)
	prompt := teamPrompt(t, c[0], from)
	if !teamHasCard(prompt, target.ID) || teamHasCard(prompt, paired.ID) {
		t.Fatal("wrong target owner's creatures")
	}
	teamAnswer(m, p[0], prompt, false, 0, target.ID)
	block := teamPrompt(t, c[2], rescueFrom)
	if !teamHasCard(block, rescue.ID) || teamHasCard(block, paired.ID) {
		t.Fatal("tapped creature is not a blocker")
	}
	teamAnswer(m, p[2], block, true, 0)
	teamDone(t, done)
	if target.Zone != match.GRAVEYARD || rescue.Tapped || paired.Zone != match.BATTLEZONE {
		t.Fatal("unblocked creature attack resolved against wrong owner")
	}
}

func TestTeamFriendlyTargetAndCancelledChooser(t *testing.T) {
	m, p, c := combatFixture(t)
	attacker := teamSpawn(t, p[0].Player, teamTestCreature, match.BATTLEZONE)
	teamDone(t, teamAttack(t, m, p[0], attacker, 2, true))
	if attacker.Tapped {
		t.Fatal("friendly target accepted")
	}
	from := c[0].JSONWriteCount()
	done := teamAttack(t, m, p[0], attacker, 0, true)
	prompt := teamPrompt(t, c[0], from)
	if len(prompt.Choices) != 3 {
		t.Fatal("expected two enemies and cancel")
	}
	teamAnswer(m, p[0], prompt, false, 2)
	teamDone(t, done)
	if attacker.Tapped {
		t.Fatal("cancelled chooser tapped attacker")
	}
}

func TestTeamShieldTriggerBelongsToCrossLaneDefender(t *testing.T) {
	m, p, c := combatFixture(t)
	attacker := teamSpawn(t, p[0].Player, teamTestCreature, match.BATTLEZONE)
	trigger := teamSpawn(t, p[3].Player, teamTestTrigger, match.SHIELDZONE)
	from := c[0].JSONWriteCount()
	targetFrom := c[3].JSONWriteCount()
	done := teamAttack(t, m, p[0], attacker, 4, true)
	prompt := teamPrompt(t, c[0], from)
	teamAnswer(m, p[0], prompt, false, 0, trigger.ID)
	next := teamPrompt(t, c[3], targetFrom)
	if !teamHasCard(next, trigger.ID) {
		t.Fatal("trigger prompt sent to wrong owner")
	}
	teamAnswer(m, p[3], next, false, 0, trigger.ID)
	teamDone(t, done)
	if trigger.Zone != match.BATTLEZONE || trigger.Player != p[3].Player {
		t.Fatal("cross-lane shield trigger did not resolve")
	}
}

func TestTeamDirectAttackCannotUseFriendlyOrTappedBlockers(t *testing.T) {
	m, p, c := combatFixture(t)
	attacker := teamSpawn(t, p[0].Player, teamTestCreature, match.BATTLEZONE)
	ally := teamSpawn(t, p[1].Player, teamTestBlocker, match.BATTLEZONE)
	tapped := teamSpawn(t, p[2].Player, teamTestBlocker, match.BATTLEZONE)
	tapped.Tapped = true
	victim, _ := p[3].Player.Container(match.SHIELDZONE)
	other, _ := p[2].Player.Container(match.SHIELDZONE)
	from := c[0].JSONWriteCount()
	done := teamAttack(t, m, p[0], attacker, 4, true)
	prompt := teamPrompt(t, c[0], from)
	teamAnswer(m, p[0], prompt, false, 0, victim[0].ID)
	teamDone(t, done)
	if victim[0].Zone != match.HAND || other[0].Zone != match.SHIELDZONE || ally.Tapped || !tapped.Tapped {
		t.Fatal("unblocked attack affected the wrong player")
	}
}

func TestTeamUnblockableAttackAndDirectVictory(t *testing.T) {
	m, p, c := combatFixture(t)
	attacker := teamSpawn(t, p[0].Player, teamTestCreature, match.BATTLEZONE)
	attacker.AddCondition(cnd.CantBeBlocked, true, attacker.ID)
	blocker := teamSpawn(t, p[2].Player, teamTestBlocker, match.BATTLEZONE)
	p3Blocker := teamSpawn(t, p[3].Player, teamTestBlocker, match.BATTLEZONE)
	shields, _ := p[3].Player.Container(match.SHIELDZONE)
	for _, shield := range shields {
		if _, err := p[3].Player.MoveCard(shield.ID, match.SHIELDZONE, match.HAND, "test-setup"); err != nil {
			t.Fatal(err)
		}
	}
	from := c[0].JSONWriteCount()
	teamDone(t, teamAttack(t, m, p[0], attacker, 4, true))
	if m.IsClosed() || !p[3].Player.IsEliminated() || p[2].Player.IsEliminated() || blocker.Tapped {
		t.Fatal("knocking out only one opposing player should not end the 2v2 match")
	}
	sawDefeated := false
	for _, raw := range c[0].JSONMessagesSince(from) {
		var evt server.BattleEventMessage
		if json.Unmarshal([]byte(raw), &evt) == nil && evt.Header == "battle_event" && evt.Kind == "player_defeated" && evt.Player == p[3].Username {
			sawDefeated = true
		}
		var result server.DuelFinishedMessage
		if json.Unmarshal([]byte(raw), &result) == nil && result.Header == "duel_finished" {
			t.Fatal("duel_finished sent before both opposing players were eliminated")
		}
	}
	if !sawDefeated {
		t.Fatal("expected player_defeated battle_event when first opponent was knocked out")
	}

	// An eliminated opponent cannot be attacked, and their blockers cannot block for their teammate.
	attacker2 := teamSpawn(t, p[0].Player, teamTestCreature, match.BATTLEZONE)
	teamDone(t, teamAttack(t, m, p[0], attacker2, 4, true))
	if attacker2.Tapped {
		t.Fatal("attacking an already eliminated opponent should be rejected")
	}

	// Remove p[2]'s shields and knock out the second opposing player with an unblockable attacker.
	// p[3]'s surviving blocker in battlezone must NOT be offered to block.
	attacker2.AddCondition(cnd.CantBeBlocked, true, attacker2.ID)
	shields2, _ := p[2].Player.Container(match.SHIELDZONE)
	for _, shield := range shields2 {
		if _, err := p[2].Player.MoveCard(shield.ID, match.SHIELDZONE, match.HAND, "test-setup"); err != nil {
			t.Fatal(err)
		}
	}
	// Tap p[2]'s blocker so only p[3]'s blocker would have been untapped, confirming eliminated player can't block.
	blocker.Tapped = true
	p3Blocker.Tapped = false
	attacker3 := teamSpawn(t, p[0].Player, teamTestCreature, match.BATTLEZONE)
	winFrom := c[0].JSONWriteCount()
	teamDone(t, teamAttack(t, m, p[0], attacker3, 3, true))
	if !m.IsClosed() || p3Blocker.Tapped {
		t.Fatal("knocking out the second opposing player did not end the 2v2 match")
	}
	for _, raw := range c[0].JSONMessagesSince(winFrom) {
		var result server.DuelFinishedMessage
		if json.Unmarshal([]byte(raw), &result) == nil && result.Header == "duel_finished" {
			if result.Winner == nil || result.Winner.UID != "1" || result.WinnerTeam != 0 {
				t.Fatalf("wrong winning player/team: %+v", result)
			}
			return
		}
	}
	t.Fatal("duel finished message missing after both opponents were eliminated")
}

func TestTeamEliminatedPlayerCannotBlockForTeammate(t *testing.T) {
	m, p, _ := combatFixture(t)
	attacker := teamSpawn(t, p[0].Player, teamTestCreature, match.BATTLEZONE)
	attacker.AddCondition(cnd.CantBeBlocked, true, attacker.ID)
	p3Blocker := teamSpawn(t, p[3].Player, teamTestBlocker, match.BATTLEZONE)
	shields3, _ := p[3].Player.Container(match.SHIELDZONE)
	for _, shield := range shields3 {
		if _, err := p[3].Player.MoveCard(shield.ID, match.SHIELDZONE, match.HAND, "test-setup"); err != nil {
			t.Fatal(err)
		}
	}
	// Knock out p[3] first
	teamDone(t, teamAttack(t, m, p[0], attacker, 4, true))
	if !p[3].Player.IsEliminated() || m.IsClosed() {
		t.Fatal("expected p[3] eliminated and match continuing")
	}
	// Now attack p[2]'s shields; p[3] has an untapped blocker, which must not block
	shields2, _ := p[2].Player.Container(match.SHIELDZONE)
	for _, shield := range shields2 {
		if _, err := p[2].Player.MoveCard(shield.ID, match.SHIELDZONE, match.HAND, "test-setup"); err != nil {
			t.Fatal(err)
		}
	}
	attacker2 := teamSpawn(t, p[0].Player, teamTestCreature, match.BATTLEZONE)
	teamDone(t, teamAttack(t, m, p[0], attacker2, 3, true))
	if !m.IsClosed() || p3Blocker.Tapped {
		t.Fatal("eliminated teammate's blocker blocked or match did not end")
	}
}

func TestTeamCreatureAttackCanBeBlockedForPartner(t *testing.T) {
	m, p, c := combatFixture(t)
	attacker := teamSpawn(t, p[0].Player, teamTestCreature, match.BATTLEZONE)
	target := teamSpawn(t, p[3].Player, teamTestCreature, match.BATTLEZONE)
	target.Tapped = true
	blocker := teamSpawn(t, p[2].Player, teamTestBlocker, match.BATTLEZONE)
	from := c[0].JSONWriteCount()
	blockFrom := c[2].JSONWriteCount()
	done := teamAttack(t, m, p[0], attacker, 4, false)
	prompt := teamPrompt(t, c[0], from)
	teamAnswer(m, p[0], prompt, false, 0, target.ID)
	block := teamPrompt(t, c[2], blockFrom)
	teamAnswer(m, p[2], block, false, 0, blocker.ID)
	teamDone(t, done)
	if target.Zone != match.BATTLEZONE || blocker.Zone != match.GRAVEYARD || attacker.Zone != match.BATTLEZONE {
		t.Fatal("partner's creature was not protected")
	}
}

func TestTeamShieldSelectionRejectsForeignCard(t *testing.T) {
	m, p, c := combatFixture(t)
	attacker := teamSpawn(t, p[0].Player, teamTestCreature, match.BATTLEZONE)
	attacker.AddCondition(cnd.DoubleBreaker, true, attacker.ID)
	from := c[0].JSONWriteCount()
	done := teamAttack(t, m, p[0], attacker, 4, true)
	prompt := teamPrompt(t, c[0], from)
	target, _ := p[3].Player.Container(match.SHIELDZONE)
	other, _ := p[2].Player.Container(match.SHIELDZONE)
	after := c[0].JSONWriteCount()
	teamAnswer(m, p[0], prompt, false, 0, target[0].ID, other[0].ID)
	deadline := time.Now().Add(3 * time.Second)
	rejected := false
	for !rejected && time.Now().Before(deadline) {
		for _, raw := range c[0].JSONMessagesSince(after) {
			var msg server.Message
			if json.Unmarshal([]byte(raw), &msg) == nil && msg.Header == "action_error" {
				rejected = true
				break
			}
		}
		time.Sleep(time.Millisecond)
	}
	if !rejected {
		t.Fatal("foreign shield selection not rejected")
	}
	teamAnswer(m, p[0], prompt, false, 0, target[0].ID, target[1].ID)
	teamDone(t, done)
	if target[0].Zone != match.HAND || target[1].Zone != match.HAND || other[0].Zone != match.SHIELDZONE {
		t.Fatal("invalid shield transfer")
	}
}

func TestTeamShieldlessDefenderCanBeRescuedThroughWebSocket(t *testing.T) {
	m, p, c := combatFixture(t)
	attacker := teamSpawn(t, p[0].Player, teamTestCreature, match.BATTLEZONE)
	blocker := teamSpawn(t, p[2].Player, teamTestBlocker, match.BATTLEZONE)
	shields, _ := p[3].Player.Container(match.SHIELDZONE)
	for _, shield := range shields {
		if _, err := p[3].Player.MoveCard(shield.ID, match.SHIELDZONE, match.HAND, "test-setup"); err != nil {
			t.Fatal(err)
		}
	}
	from := c[2].JSONWriteCount()
	payload, _ := json.Marshal(map[string]interface{}{"header": "attack_player", "virtualId": attacker.ID, "targetSeat": 4})
	m.Parse(p[0].Socket, payload)
	prompt := teamPrompt(t, c[2], from)
	if !teamHasCard(prompt, blocker.ID) {
		t.Fatal("shieldless player did not receive team defense")
	}
	completedFrom := c[0].JSONWriteCount()
	teamAnswer(m, p[2], prompt, false, 0, blocker.ID)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		for _, raw := range c[0].JSONMessagesSince(completedFrom) {
			var msg server.MatchStateMessage
			if json.Unmarshal([]byte(raw), &msg) == nil && msg.Header == "state_update" && msg.State.HasAttacked {
				if m.IsClosed() {
					t.Fatal("blocked direct attack ended the game")
				}
				return
			}
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("attack never completed through WebSocket event loop")
}

func TestBattleEventsForSpellShieldBlockAndCombat(t *testing.T) {
	const multiSpell = "battle-event-multi-spell"
	match.AddCard(multiSpell, func(c *match.Card) {
		c.Name = "Solar Flare"
		c.Civs = []string{"fire", "light"}
		c.Use(gamefx.Spell)
	})
	m, p, c := combatFixture(t)
	from := c[0].JSONWriteCount()

	// 1. Spell cast emits spell_cast with multicolored civilizations
	spell := teamSpawn(t, p[0].Player, multiSpell, match.HAND)
	m.CastSpell(spell, false)

	// 2. Shield break emits shield_break
	shields, _ := p[3].Player.Container(match.SHIELDZONE)
	attacker := teamSpawn(t, p[0].Player, teamTestCreature, match.BATTLEZONE)
	m.BreakShields([]*match.Card{shields[0]}, attacker)

	// 3. Blocked combat emits attack_blocked and combat
	blocker := teamSpawn(t, p[2].Player, teamTestBlocker, match.BATTLEZONE)
	m.Battle(attacker, blocker, true, true)

	// 4. Unblocked creature vs creature combat emits combat with blocked=false
	defender := teamSpawn(t, p[3].Player, teamTestCreature, match.BATTLEZONE)
	m.Battle(attacker, defender, false, false)

	var seenSpell, seenShield, seenBlocked, seenUnblockedCombat bool
	for _, raw := range c[0].JSONMessagesSince(from) {
		var evt server.BattleEventMessage
		if json.Unmarshal([]byte(raw), &evt) != nil || evt.Header != "battle_event" {
			continue
		}
		switch evt.Kind {
		case "spell_cast":
			if evt.Card != nil && len(evt.Card.Civs) == 2 && evt.Card.Civs[0] == "fire" && evt.Card.Civs[1] == "light" {
				seenSpell = true
			}
		case "shield_break":
			if evt.Player == p[3].Username && evt.Count == 1 {
				seenShield = true
			}
		case "attack_blocked":
			if evt.Player == p[2].Username && evt.Blocked {
				seenBlocked = true
			}
		case "combat":
			if !evt.Blocked && evt.Player == p[0].Username && evt.TargetPlayer == p[3].Username {
				seenUnblockedCombat = true
			}
		}
	}
	if !seenSpell || !seenShield || !seenBlocked || !seenUnblockedCombat {
		t.Fatalf("missing battle_event(s): spell=%v shield=%v blocked=%v combat=%v", seenSpell, seenShield, seenBlocked, seenUnblockedCombat)
	}
}
