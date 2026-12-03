package tests

import (
	"duel-masters/game/cnd"
	"duel-masters/game/fx"
	"duel-masters/game/match"
	"duel-masters/tests/scenario"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func init() {
	match.AddCard("dm01-test-power", func(card *match.Card) {
		card.Name = "Power Test Dragon"
		card.Civs = []string{"fire"}
		card.ManaCost = 4
		card.Power = 3000
		card.Use(fx.Creature, fx.PowerAttacker2000)
	})
}

func TestV28BattlezoneDynamicPowerDisplay(t *testing.T) {
	scn := scenario.New()
	p1 := scn.Match.Player1.Player

	c, err := p1.SpawnCard("dm01-test-power", match.DECK)
	require.NoError(t, err)
	_, err = p1.MoveCard(c.ID, match.DECK, match.BATTLEZONE, "")
	require.NoError(t, err)

	// Grant PowerAttacker +2000 and continuous +1000 power modifier.
	c.AddCondition(cnd.PowerAttacker, 2000, c.ID)
	c.AddCondition(cnd.PowerAmplifier, 1000, c.ID)

	denorm := p1.Denormalized()
	require.Len(t, denorm.Battlezone, 1)
	bzCard := denorm.Battlezone[0]
	assert.True(t, bzCard.HasPower)
	assert.Equal(t, 3000, bzCard.BasePower)
	assert.Equal(t, 4000, bzCard.CurrentPower)
	assert.Equal(t, 6000, bzCard.AttackingPower)
}
