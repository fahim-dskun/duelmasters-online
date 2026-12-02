package fx

import (
	"duel-masters/game/cnd"
	"duel-masters/game/match"
	"fmt"

	"github.com/sirupsen/logrus"
)

// Creature has default behaviours for creatures
func Creature(card *match.Card, ctx *match.Context) {

	// Clear conditions
	if _, ok := ctx.Event.(*match.EndOfTurnStep); ok {
		card.ClearConditions()
	}

	// Rebuild creature identity for every zone because effects may inspect
	// creatures in hand, mana, graveyard, or deck. Mana untapping is handled
	// separately so effects such as Terradragon Cusdalf can prevent it.
	if _, ok := ctx.Event.(*match.UntapStep); ok {

		card.AddCondition(cnd.Creature, nil, nil)

		// cnd.DoesntUntap is granted by persistent effects, which run before
		// any card handler in the same context, so a creature held down by one
		// already carries the condition by the time it would untap here.
		if ctx.Match.IsPlayerTurn(card.Player) && card.Zone != match.MANAZONE && !card.HasCondition(cnd.DoesntUntap) {
			card.Tapped = false
		}

	}

	// Add to battlezone
	if event, ok := ctx.Event.(*match.PlayCardEvent); ok {

		// Is this event for me or someone else?
		if event.CardID != card.ID {
			return
		}

		// make sure we haven't attacked yet
		if _, ok := ctx.Match.Step.(*match.AttackStep); ok {
			ctx.Match.WarnPlayer(card.Player, "You can't summon creatures after attacking or using tap ability.")
			ctx.InterruptFlow()
			return
		}

		// Do this last in case any other cards want to interrupt the flow
		ctx.ScheduleAfter(func() {

			manazone, err := card.Player.Container(match.MANAZONE)

			if err != nil {
				return
			}

			untappedMana := make([]*match.Card, 0)
			for _, c := range manazone {
				if !c.Tapped {
					untappedMana = append(untappedMana, c)
				}
			}

			if !card.Player.CanPlayCard(card, untappedMana) {
				ctx.Match.WarnPlayer(card.Player, fmt.Sprintf("You do not have sufficient mana to play %s", card.Name))
				ctx.InterruptFlow()
				return
			}

			manaCost := card.EffectiveManaCost()

			ctx.Match.NewAction(
				card.Player,
				untappedMana,
				manaCost,
				manaCost,
				fmt.Sprintf("Select %v cards from your manazone to play %v. You must select at least %v civilization card(s).", manaCost, card.Name, ManaRequirementText(card)),
				true,
			)

			for {

				action := card.Player.NextAction()

				if action.Cancel {
					ctx.Match.CloseAction(card.Player)
					ctx.InterruptFlow()
					break
				}

				cards := make([]*match.Card, 0)

				for _, id := range action.Cards {
					mana, err := card.Player.GetCard(id, match.MANAZONE)

					if err != nil {
						continue
					}

					cards = append(cards, mana)
				}

				if len(action.Cards) != manaCost || !match.AssertCardsIn(untappedMana, action.Cards...) || !card.Player.CanPlayCard(card, cards) {
					ctx.Match.ActionWarning(card.Player, "Your selection of cards does not fulfill the requirements")
					continue
				}

				ctx.Match.CloseAction(card.Player)

				cardPlayedCtx := match.NewContext(ctx.Match, &match.CardPlayedEvent{
					CardID: card.ID,
				})
				ctx.Match.HandleFx(cardPlayedCtx)

				if !cardPlayedCtx.Cancelled() {

					for _, mana := range cards {
						card.Player.TapCard(mana)
					}

					card.AddCondition(cnd.SummoningSickness, nil, nil)

					card.Player.MoveCard(card.ID, match.HAND, match.BATTLEZONE, card.ID)
					ctx.Match.ReportActionInChat(card.Player, fmt.Sprintf("%s summoned %s to the battle zone", card.Player.Username(), card.Name))

				}

				break

			}

		})

	}

	// Attack the player
	if event, ok := ctx.Event.(*match.AttackPlayer); ok {

		// Is this event for me or someone else?
		if event.CardID != card.ID {
			return
		}

		if card.HasCondition(cnd.CantAttackPlayers) {
			ctx.Match.WarnPlayer(card.Player, fmt.Sprintf("%s can't attack players", card.Name))
			ctx.InterruptFlow()
			return
		}

		if card.Tapped {
			ctx.Match.WarnPlayer(card.Player, fmt.Sprintf("%s cannot attack while tapped", card.Name))
			ctx.InterruptFlow()
			return
		}

		if HasSummoningSickness(card) {
			ctx.Match.WarnPlayer(card.Player, fmt.Sprintf("%s cannot attack this turn as it has summoning sickness", card.Name))
			ctx.InterruptFlow()
			return
		}

		// Do this last in case any other cards want to interrupt the flow
		ctx.ScheduleAfter(func() {
			if card.HasCondition(cnd.HasShieldsSelectionEffect) {
				// Only for cards that have a specific effect that needs Attack Confirmation BEFORE Selecting Shields
				// Prompt the user for confirmation of attack player sequence
				// After this step, user will NOT be able to cancel the attack player sequence anymore
				if BinaryQuestion(
					card.Player,
					ctx.Match,
					fmt.Sprintf("Confirm attack on %s? This cannot be cancelled afterwards. You will select shields after %s's effect resolves.", ctx.Match.Opponent(card.Player).Username(), card.Name),
				) {
					if !tapCardAndConfirmAttack(card, ctx, true, func() { event.Confirmed = true }) {
						return
					}

					selectBlockersEvent := match.SelectBlockers{Blockers: make([]*match.Card, 0), Attacker: card, AttackedCardID: ""}
					ctx.Match.HandleFx(match.NewContext(ctx.Match, &selectBlockersEvent))
					ctx.Match.HandleFx(match.NewContext(ctx.Match, &match.Block{Blockers: selectBlockersEvent.Blockers, Attacker: selectBlockersEvent.Attacker, AttackedCardID: selectBlockersEvent.AttackedCardID}))
				} else {
					ctx.InterruptFlow()
					return
				}
			} else {
				selectShieldsEvent := match.SelectShields{Attacker: card, Cancellable: true}
				selectShieldsCtx := match.NewContext(ctx.Match, &selectShieldsEvent)
				ctx.Match.HandleFx(selectShieldsCtx)

				if !tapCardAndConfirmAttack(card, selectShieldsCtx, true, func() { event.Confirmed = true }) {
					return
				}

				selectBlockersEvent := match.SelectBlockers{Blockers: make([]*match.Card, 0), Attacker: card, AttackedCardID: ""}
				ctx.Match.HandleFx(match.NewContext(ctx.Match, &selectBlockersEvent))
				ctx.Match.HandleFx(match.NewContext(ctx.Match, &match.Block{Blockers: selectBlockersEvent.Blockers, Attacker: selectBlockersEvent.Attacker, AttackedCardID: selectBlockersEvent.AttackedCardID, ShieldsAttacked: selectShieldsEvent.ShieldsAttacked}))
			}
		})

	}

	// Attack a creature
	if event, ok := ctx.Event.(*match.AttackCreature); ok {

		// Is this event for me or someone else?
		if event.CardID != card.ID {
			return
		}

		if card.HasCondition(cnd.CantAttackCreatures) {
			ctx.Match.WarnPlayer(card.Player, fmt.Sprintf("%s can't attack creatures", card.Name))
			ctx.InterruptFlow()
			return
		}

		if card.Tapped {
			ctx.Match.WarnPlayer(card.Player, fmt.Sprintf("%s cannot attack while tapped", card.Name))
			ctx.InterruptFlow()
			return
		}

		if HasSummoningSickness(card) {
			ctx.Match.WarnPlayer(card.Player, fmt.Sprintf("%s cannot attack this turn as it has summoning sickness", card.Name))
			ctx.InterruptFlow()
			return
		}

		opponent := ctx.Match.Opponent(card.Player)

		battlezone, err := opponent.Container(match.BATTLEZONE)

		if err != nil {
			return
		}

		// Add attackable creatures
		for _, c := range battlezone {
			if !c.HasCondition(cnd.CantBeAttacked) && (c.HasCondition(cnd.TreatedAsTapped) || c.Tapped || card.HasCondition(cnd.AttackUntapped)) {
				event.AttackableCreatures = append(event.AttackableCreatures, c)
			}
		}

		// Do this last in case any other cards want to interrupt the flow
		ctx.ScheduleAfter(func() {
			// Never allow a card effect to insert a friendly or wrong-seat target.
			// Team-wide taunts can require choosing a different opposing seat.
			filtered := make([]*match.Card, 0, len(event.AttackableCreatures))
			seen := make(map[string]bool)
			for _, candidate := range event.AttackableCreatures {
				if candidate == nil || candidate.Player != opponent || candidate.Zone != match.BATTLEZONE || candidate.HasCondition(cnd.CantBeAttacked) || seen[candidate.ID] {
					continue
				}
				if len(event.RequiredTargets) > 0 && !match.AssertCardsIn(event.RequiredTargets, candidate.ID) {
					continue
				}
				filtered = append(filtered, candidate)
				seen[candidate.ID] = true
			}
			event.AttackableCreatures = filtered
			if len(event.RequiredTargets) > 0 && len(filtered) == 0 {
				ctx.Match.WarnPlayer(card.Player, "A mandatory attack target is on the other enemy's board or cannot be selected here")
				return
			}

			if len(event.AttackableCreatures) < 1 {
				ctx.Match.WarnPlayer(card.Player, "None of your opponents creatures can currently be attacked.")
				return
			}

			attackedCreatures := make([]*match.Card, 0)

			ctx.Match.NewAction(card.Player, event.AttackableCreatures, 1, 1, fmt.Sprintf("Select a creature belonging to %s to attack", opponent.Username()), true)

			for {

				action := card.Player.NextAction()

				if action.Cancel {
					ctx.InterruptFlow()
					ctx.Match.CloseAction(card.Player)
					return
				}

				if len(action.Cards) != 1 || !match.AssertCardsIn(event.AttackableCreatures, action.Cards[0]) {
					ctx.Match.ActionWarning(card.Player, "Your selection of cards does not fulfill the requirements")
					continue
				}

				c, err := opponent.GetCard(action.Cards[0], match.BATTLEZONE)

				if err != nil {
					return
				}

				attackedCreatures = append(attackedCreatures, c)

				ctx.Match.CloseAction(card.Player)

				break

			}

			if len(attackedCreatures) < 1 {
				return
			}

			c := attackedCreatures[0]

			if !tapCardAndConfirmAttack(card, ctx, false, func() { event.Confirmed = true }) {
				return
			}

			// In case the creature was removed by an AttackConfirmed effect
			if c.Zone != match.BATTLEZONE {
				return
			}

			selectBlockersEvent := match.SelectBlockers{Blockers: make([]*match.Card, 0), Attacker: card, AttackedCardID: c.ID}
			ctx.Match.HandleFx(match.NewContext(ctx.Match, &selectBlockersEvent))
			ctx.Match.HandleFx(match.NewContext(ctx.Match, &match.Block{Blockers: selectBlockersEvent.Blockers, Attacker: selectBlockersEvent.Attacker, AttackedCardID: selectBlockersEvent.AttackedCardID}))
		})

	}

	if event, ok := ctx.Event.(*match.Block); ok {
		if event.Attacker != card || card.Zone != match.BATTLEZONE {
			return
		}
		ctx.ScheduleAfter(func() {
			target := ctx.Match.Opponent(card.Player)
			if !ctx.Match.AreOpponents(card.Player, target) || ctx.Match.IsEnding() {
				return
			}
			playerAttack := event.AttackedCardID == ""
			var attacked *match.Card
			if !playerAttack {
				attacked, _ = target.GetCard(event.AttackedCardID, match.BATTLEZONE)
				if attacked == nil {
					return
				}
			}
			if blocker := chooseTeamBlocker(card, target, attacked, event.Blockers, ctx); blocker != nil {
				blocker.Player.TapCard(blocker)
				ctx.Match.ReportActionInChat(blocker.Player, fmt.Sprintf("%s blocks for %s with %s", blocker.Player.Username(), target.Username(), blocker.Name))
				ctx.Match.Battle(card, blocker, true, playerAttack)
				return
			}
			if ctx.Match.IsEnding() || card.Zone != match.BATTLEZONE {
				return
			}
			if !playerAttack {
				if attacked.Zone == match.BATTLEZONE {
					ctx.Match.Battle(card, attacked, false, false)
				}
				return
			}
			shields, _ := target.Container(match.SHIELDZONE)
			if len(shields) == 0 {
				ctx.Match.EliminatePlayer(
					target,
					card.Player,
					fmt.Sprintf("%s was knocked out by %s's direct attack!", target.Username(), card.Player.Username()),
					fmt.Sprintf("%s won the game by attacking %s", card.Player.Username(), target.Username()),
				)
				return
			}
			if card.HasCondition(cnd.HasShieldsSelectionEffect) {
				selectShieldsEvent := match.SelectShields{Attacker: card, Cancellable: false}
				ctx.Match.HandleFx(match.NewContext(ctx.Match, &selectShieldsEvent))
				ctx.Match.BreakShields(selectShieldsEvent.ShieldsAttacked, card)
			} else {
				ctx.Match.BreakShields(event.ShieldsAttacked, card)
			}
		})
	}

	if event, ok := ctx.Event.(*match.SelectShields); ok {

		// Is this event for me or someone else?
		if event.Attacker.ID != card.ID {
			return
		}

		ctx.ScheduleAfter(func() {
			shieldsAttacked := SelectAndReturnShields(
				card,
				ctx,
				event.Cancellable,
			)

			event.ShieldsAttacked = shieldsAttacked
		})

	}

	if event, ok := ctx.Event.(*match.TapAbility); ok {

		// Is this event for me or someone else?
		if event.CardID != card.ID {
			return
		}

		if HasSummoningSickness(card) {
			ctx.Match.WarnPlayer(card.Player, fmt.Sprintf("%s can't use tap ability because it has summoning sickness", card.Name))
			ctx.InterruptFlow()
			return
		}

		if card.Tapped {
			ctx.Match.WarnPlayer(card.Player, fmt.Sprintf("%s can't use tap ability because it is already tapped", card.Name))
			ctx.InterruptFlow()
			return
		}

		if !card.HasCondition(cnd.TapAbility) {
			ctx.Match.WarnPlayer(card.Player, fmt.Sprintf("%s doesn't have any related tap abilities", card.Name))
			ctx.InterruptFlow()
			return
		}

		// According to this https://duelmasters.fandom.com/wiki/Tap_Ability#Details if a creature
		// can't legally attack, it can't use a tap ability either.
		if card.HasCondition(cnd.CantAttackCreatures) && card.HasCondition(cnd.CantAttackPlayers) {
			ctx.Match.WarnPlayer(card.Player, "A card that can't attack can't use tap abilities")
			ctx.InterruptFlow()
			return
		}

		// Do this last in case any other cards want to interrupt the flow
		ctx.ScheduleAfter(func() {

			tapConditions := make([]*match.Condition, 0)
			tapConditionsSourceCards := make([]*match.Card, 0)

			for _, condition := range card.Conditions() {
				if condition.ID != cnd.TapAbility {
					continue
				}
				tapConditions = append(tapConditions, &condition)
				id, _ := condition.Src.(string)
				sourceCard, err := card.Player.GetCard(id, match.BATTLEZONE)
				if err == nil {
					tapConditionsSourceCards = append(tapConditionsSourceCards, sourceCard)
				}
			}
			var tapEffect interface{}

			if len(tapConditions) > 1 {

				ctx.Match.NewAction(
					card.Player,
					tapConditionsSourceCards,
					1,
					1,
					"Select the source of the tap effect",
					true)

				for {

					action := card.Player.NextAction()

					if action.Cancel {
						ctx.InterruptFlow()
						ctx.Match.CloseAction(card.Player)
						return
					}

					if len(action.Cards) != 1 || !match.AssertCardsIn(tapConditionsSourceCards, action.Cards[0]) {
						ctx.Match.ActionWarning(card.Player, "Your selection of cards does not fulfill the requirements")
						continue
					}

					for _, condition := range tapConditions {

						if condition.Src == action.Cards[0] {
							tapEffect = condition.Val
						}

					}

					ctx.Match.CloseAction(card.Player)

					break

				}
			} else {
				tapEffect = tapConditions[0].Val
			}

			if f, ok := tapEffect.(func(card *match.Card, ctx *match.Context)); ok {
				// Past the cancellable selection above, so the tap ability is being used
				// and Match can move the game into the attack step.
				event.Confirmed = true
				ctx.Match.ReportActionInChat(card.Player, fmt.Sprintf("%s activates tap effect", card.Name))
				f(card, ctx)
			}

			card.Player.TapCard(card)
		})

	}

	// When destroyed
	if event, ok := ctx.Event.(*match.CreatureDestroyed); ok {
		if event.Card != card {
			return
		}

		ctx.ScheduleAfter(func() {
			card.Player.MoveCard(card.ID, match.BATTLEZONE, match.GRAVEYARD, event.Source.ID)
		})
	}

	if event, ok := ctx.Event.(*match.Battle); ok && event.Attacker.ID == card.ID {
		ctx.ScheduleAfter(func() {
			attacker := event.Attacker
			attackerPower := event.AttackerPower
			defender := event.Defender
			defenderPower := event.DefenderPower
			blocked := event.Blocked

			if attackerPower > defenderPower {
				handleBattle(ctx, attacker, attackerPower, defender, defenderPower, blocked)
			} else if attackerPower == defenderPower {
				handleBattle(ctx, attacker, attackerPower, defender, defenderPower, blocked)
				handleBattle(ctx, defender, defenderPower, attacker, attackerPower, blocked)
			} else if attackerPower < defenderPower {
				handleBattle(ctx, defender, defenderPower, attacker, attackerPower, blocked)
			}
		})
	}

}

func handleBattle(ctx *match.Context, winner *match.Card, winnerPower int, looser *match.Card, looserPower int, blocked bool) {
	ctx.Match.ReportActionInChat(looser.Player, fmt.Sprintf("%s (%v) was destroyed by %s (%v)", looser.Name, looserPower, winner.Name, winnerPower))
	ctx.Match.HandleFx(match.NewContext(ctx.Match, &match.CreatureDestroyed{Card: looser, Source: winner, Blocked: blocked}))

	// Destroy after battle
	for _, condition := range winner.Conditions() {
		if condition.ID == cnd.DestroyAfterBattle {
			ctx.Match.Destroy(winner, winner, match.DestroyedInBattle)

			break
		}
	}

	// Slayer
	hasSlayer := false

	for _, condition := range looser.Conditions() {
		if condition.ID != cnd.Slayer {
			continue
		}

		if f, ok := condition.Val.(SlayerCondition); ok {
			// conditional slayer
			hasSlayer = hasSlayer || f(winner)
		} else {
			// regular slayer
			hasSlayer = true
		}
	}

	if hasSlayer {
		ctx.Match.Destroy(winner, looser, match.DestroyedBySlayer)
	}
}

// tapCardAndConfirmAttack taps the attacker and fires AttackConfirmed. confirm is called
// once the attack is beyond cancelling, which is what tells Match to enter the attack step.
// It is checked after the whole AttackConfirmed traversal so that the outcome cannot depend
// on where a prevention effect happens to sit in the handler order.
func tapCardAndConfirmAttack(card *match.Card, ctx *match.Context, attackPlayer bool, confirm func()) bool {
	if ctx.Cancelled() {
		return false
	}

	card.Player.TapCard(card)

	// Broadcast state so that opponent can see that this card is tapped if they get any shield triggers
	ctx.Match.BroadcastState()

	confirmCtx := match.NewContext(ctx.Match, &match.AttackConfirmed{CardID: card.ID, Player: attackPlayer, Creature: !attackPlayer})
	ctx.Match.HandleFx(confirmCtx)

	if !confirmCtx.Cancelled() {
		confirm()
	}

	// In case AttackConfirmed effect removes itself (current attacking card) from the Battlezone
	return !confirmCtx.Cancelled() && !ctx.Match.IsEnding() && card.Zone == match.BATTLEZONE
}

func HasSummoningSickness(card *match.Card) bool {
	return card.HasCondition(cnd.SummoningSickness) && !card.HasCondition(cnd.SpeedAttacker)
}

func SelectAndReturnShields(card *match.Card, ctx *match.Context, cancellable bool) []*match.Card {
	opponent := ctx.Match.Opponent(card.Player)
	shieldzone, err := opponent.Container(match.SHIELDZONE)

	if err != nil || len(shieldzone) == 0 {
		return []*match.Card{}
	}

	noOfShields := 1

	if card.HasCondition(cnd.DoubleBreaker) {
		noOfShields = 2
	}

	if card.HasCondition(cnd.TripleBreaker) {
		noOfShields = 3
	}

	for _, condition := range card.Conditions() {
		if condition.ID != cnd.ShieldBreakModifier {
			continue
		}

		if val, ok := condition.Val.(int); ok {
			noOfShields += val
		}
	}

	if noOfShields > len(shieldzone) {
		noOfShields = len(shieldzone)
	}

	shieldsAttacked := make([]*match.Card, 0)

	ctx.Match.NewBacksideAction(card.Player, shieldzone, noOfShields, noOfShields, fmt.Sprintf("Select %v shield(s) to break from %s", noOfShields, opponent.Username()), cancellable)

	for {
		action := card.Player.NextAction()

		if action.Cancel {
			ctx.InterruptFlow()
			ctx.Match.CloseAction(card.Player)
			return []*match.Card{}
		}

		if len(action.Cards) != noOfShields || !match.AssertCardsIn(shieldzone, action.Cards...) || !uniqueCardIDs(action.Cards) {
			ctx.Match.ActionWarning(card.Player, "Your selection of cards does not fulfill the requirements")
			continue
		}

		for _, cardID := range action.Cards {
			shield, err := opponent.GetCard(cardID, match.SHIELDZONE)
			if err != nil {
				logrus.Debug("Could not find specified shield in shieldzone")
				continue
			}
			shieldsAttacked = append(shieldsAttacked, shield)
		}

		ctx.Match.CloseAction(card.Player)

		return shieldsAttacked
	}
}

// Each defender receives only their own eligible cards. A pass transfers the
// opportunity to their teammate; one accepted block ends the defense window.
func chooseTeamBlocker(attacker *match.Card, target *match.Player, attacked *match.Card, candidates []*match.Card, ctx *match.Context) *match.Card {
	for _, owner := range ctx.Match.Defenders(attacker.Player, target) {
		if ctx.Match.IsEnding() || attacker.Zone != match.BATTLEZONE {
			return nil
		}
		eligible := make([]*match.Card, 0)
		for _, candidate := range candidates {
			if candidate.Player == owner && candidate != attacked && legalTeamBlocker(attacker, candidate, ctx) {
				eligible = append(eligible, candidate)
			}
		}
		if len(eligible) == 0 {
			continue
		}
		if blocker := askBlockerOwner(attacker, target, attacked, owner, eligible, ctx); blocker != nil {
			return blocker
		}
	}
	return nil
}

func askBlockerOwner(attacker *match.Card, target *match.Player, attacked *match.Card, owner *match.Player, eligible []*match.Card, ctx *match.Context) *match.Card {
	description := target.Username()
	if attacked != nil {
		description = fmt.Sprintf("%s's %s (%d)", target.Username(), attacked.Name, ctx.Match.GetPower(attacked, false))
	}
	ctx.Match.Wait(attacker.Player, fmt.Sprintf("Waiting for %s to decide whether to block", owner.Username()))
	defer ctx.Match.EndWait(attacker.Player)
	ctx.Match.NewAction(owner, eligible, 1, 1, fmt.Sprintf("%s (%d) is attacking %s. Choose one of your blockers, or pass.", attacker.Name, ctx.Match.GetPower(attacker, true), description), true)
	defer ctx.Match.CloseAction(owner)
	for {
		action := owner.NextAction()
		if action.Cancel {
			return nil
		}
		if len(action.Cards) == 1 && match.AssertCardsIn(eligible, action.Cards[0]) {
			blocker, err := owner.GetCard(action.Cards[0], match.BATTLEZONE)
			if err == nil && legalTeamBlocker(attacker, blocker, ctx) {
				return blocker
			}
		}
		ctx.Match.ActionWarning(owner, "Choose one of your eligible blockers or pass")
	}
}

func uniqueCardIDs(ids []string) bool {
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}
