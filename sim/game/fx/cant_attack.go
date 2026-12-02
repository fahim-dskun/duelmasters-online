package fx

import (
	"duel-masters/game/cnd"
	"duel-masters/game/match"
)

// CantAttackPlayers prevents a card from attacking players
func CantAttackPlayers(card *match.Card, ctx *match.Context) {

	if _, ok := ctx.Event.(*match.UntapStep); ok {
		card.AddCondition(cnd.CantAttackPlayers, true, card.ID)
	}

}

// CantAttackCreatures prevents a card from attacking players
func CantAttackCreatures(card *match.Card, ctx *match.Context) {

	if _, ok := ctx.Event.(*match.UntapStep); ok {
		card.AddCondition(cnd.CantAttackCreatures, true, card.ID)
	}

}

func CantAttackIfOpHasNoShields(card *match.Card, ctx *match.Context) {
	if !ctx.Match.TeamDuel {
		if _, ok := ctx.Event.(*match.UntapStep); ok {
			handleCantAttackIfOpHasNoShieldsConditions(card, ctx)
		}
		if event, ok := ctx.Event.(*match.CardMoved); ok && (event.From == match.SHIELDZONE || event.To == match.SHIELDZONE) {
			handleCantAttackIfOpHasNoShieldsConditions(card, ctx)
		}
		return
	}
	var id string
	var defender *match.Player
	switch event := ctx.Event.(type) {
	case *match.AttackPlayer:
		id, defender = event.CardID, event.Defender
	case *match.AttackCreature:
		id, defender = event.CardID, event.Defender
	}
	if id != card.ID || defender == nil {
		return
	}
	if len(Find(defender, match.SHIELDZONE)) == 0 {
		ctx.Match.WarnPlayer(card.Player, "This creature cannot attack an opponent with no shields")
		ctx.InterruptFlow()
	}
}

func handleCantAttackIfOpHasNoShieldsConditions(card *match.Card, ctx *match.Context) {
	if len(Find(ctx.Match.Opponent(card.Player), match.SHIELDZONE)) == 0 {
		card.AddUniqueSourceCondition(cnd.CantAttackPlayers, true, card.ID)
		card.AddUniqueSourceCondition(cnd.CantAttackCreatures, true, card.ID)
	} else {
		card.RemoveSpecificConditionBySource(cnd.CantAttackPlayers, card.ID)
		card.RemoveSpecificConditionBySource(cnd.CantAttackCreatures, card.ID)
	}
}
