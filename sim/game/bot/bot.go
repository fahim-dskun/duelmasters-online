package bot

import (
	"duel-masters/game/match"
	"duel-masters/server"
	"fmt"
	"math/rand"
	"sort"
	"strings"
	"sync"
	"time"
)

func init() {
	match.RegisterBotDriverFactory(NewController)
}

type workKind int

const (
	workOpening workKind = iota
	workPrompt
	workTurn
)

type workItem struct {
	kind      workKind
	match     *match.Match
	ref       *match.PlayerReference
	openPhase string
	openRound int
	openReps  [2]byte
	prompt    interface{}
	view      *match.BotMatchView
}

// Controller drives one automated bot seat using rule-based Duel Masters heuristics.
type Controller struct {
	difficulty string
	delayMinMs int
	delayMaxMs int

	mu                    sync.Mutex
	rng                   *rand.Rand
	turnTriedTurnID       uint64
	triedCards            map[string]bool
	triedAttackPlayer     map[string]bool
	triedAttackCreature   map[string]bool
	endTurnRejectedTurnID uint64
	attemptedPlayCard     *match.BotCardView
	lastPromptID          uint64
	promptRetries         int
	lastAttackerID        string
	lastTurnEndedID       uint64
	cautiousTurns         int

	queueMu        sync.Mutex
	pendingOpening []workItem
	pendingPrompts []workItem
	pendingTurn    *workItem
	wake           chan struct{}
	stopCh         chan struct{}
	stopOnce       sync.Once
	debugTrace     []string
}

func (c *Controller) recordTrace(msg string) {
	c.mu.Lock()
	c.debugTrace = append(c.debugTrace, msg)
	if len(c.debugTrace) > 15 {
		c.debugTrace = c.debugTrace[1:]
	}
	c.mu.Unlock()
}

func (c *Controller) Trace() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.debugTrace...)
}

// NewController constructs a registered match.BotDriver for the given difficulty and timing bounds.
func NewController(difficulty string, delayMinMs, delayMaxMs int, seed int64) match.BotDriver {
	diff := strings.ToLower(strings.TrimSpace(difficulty))
	if diff != "beginner" {
		diff = "default"
	}
	if seed == 0 {
		seed = time.Now().UnixNano()
	}
	rng := rand.New(rand.NewSource(seed))
	// Decorrelate adjacent seeds across seats before first decision.
	for i := 0; i < 8; i++ {
		rng.Int63()
	}
	return &Controller{
		difficulty:          diff,
		delayMinMs:          maxInt(0, delayMinMs),
		delayMaxMs:          maxInt(0, delayMaxMs),
		rng:                 rng,
		triedCards:          make(map[string]bool),
		triedAttackPlayer:   make(map[string]bool),
		triedAttackCreature: make(map[string]bool),
		wake:                make(chan struct{}, 1),
		stopCh:              make(chan struct{}),
	}
}

func (c *Controller) Start(m *match.Match, ref *match.PlayerReference) {
	go c.run()
}

func (c *Controller) Stop() {
	c.stopOnce.Do(func() {
		close(c.stopCh)
	})
}

func (c *Controller) OnOpening(m *match.Match, ref *match.PlayerReference, phase string, round int, reps [2]byte) {
	c.enqueue(workItem{
		kind:      workOpening,
		match:     m,
		ref:       ref,
		openPhase: phase,
		openRound: round,
		openReps:  reps,
	})
}

func (c *Controller) OnPrompt(m *match.Match, ref *match.PlayerReference, prompt interface{}, view *match.BotMatchView) {
	c.enqueue(workItem{
		kind:   workPrompt,
		match:  m,
		ref:    ref,
		prompt: prompt,
		view:   view,
	})
}

func (c *Controller) OnTurnUpdate(m *match.Match, ref *match.PlayerReference, view *match.BotMatchView) {
	c.enqueue(workItem{
		kind:  workTurn,
		match: m,
		ref:   ref,
		view:  view,
	})
}

func (c *Controller) enqueue(item workItem) {
	select {
	case <-c.stopCh:
		return
	default:
	}
	c.queueMu.Lock()
	switch item.kind {
	case workOpening:
		c.pendingOpening = append(c.pendingOpening, item)
	case workPrompt:
		c.pendingPrompts = append(c.pendingPrompts, item)
	case workTurn:
		copyItem := item
		c.pendingTurn = &copyItem
	}
	c.queueMu.Unlock()

	select {
	case c.wake <- struct{}{}:
	default:
	}
}

func (c *Controller) popWork() (workItem, bool) {
	c.queueMu.Lock()
	defer c.queueMu.Unlock()
	if len(c.pendingOpening) > 0 {
		item := c.pendingOpening[0]
		c.pendingOpening = c.pendingOpening[1:]
		return item, true
	}
	if len(c.pendingPrompts) > 0 {
		item := c.pendingPrompts[0]
		c.pendingPrompts = c.pendingPrompts[1:]
		return item, true
	}
	if c.pendingTurn != nil {
		item := *c.pendingTurn
		c.pendingTurn = nil
		return item, true
	}
	return workItem{}, false
}

func (c *Controller) run() {
	for {
		for {
			select {
			case <-c.stopCh:
				return
			default:
			}
			item, ok := c.popWork()
			if !ok {
				break
			}
			if item.match == nil || item.ref == nil || item.match.IsEnding() {
				continue
			}
			switch item.kind {
			case workOpening:
				c.handleOpening(item)
			case workPrompt:
				c.handlePrompt(item)
			case workTurn:
				c.handleTurn(item)
			}
		}

		select {
		case <-c.stopCh:
			return
		case <-c.wake:
		}
	}
}

func (c *Controller) waitThinking(m *match.Match, ref *match.PlayerReference, showBanner bool) bool {
	c.mu.Lock()
	minMs, maxMs := c.delayMinMs, c.delayMaxMs
	if maxMs < minMs {
		maxMs = minMs
	}
	delayMs := minMs
	if maxMs > minMs {
		delayMs += c.rng.Intn(maxMs - minMs + 1)
	}
	c.mu.Unlock()

	if delayMs <= 0 {
		return true
	}

	if showBanner && m != nil && ref != nil && ref.Player != nil {
		m.SetBotThinking(ref.Player.Turn, ref.Username)
	}

	timer := time.NewTimer(time.Duration(delayMs) * time.Millisecond)
	defer timer.Stop()
	select {
	case <-c.stopCh:
		return false
	case <-timer.C:
		return m == nil || !m.IsEnding()
	}
}

func (c *Controller) randIntn(n int) int {
	if n <= 1 {
		return 0
	}
	c.mu.Lock()
	v := c.rng.Intn(n)
	c.mu.Unlock()
	return v
}

func (c *Controller) handleOpening(item workItem) {
	if item.ref.Player == nil {
		return
	}
	seat := item.ref.Player.Turn
	if item.openPhase == "nominate" {
		if !c.waitThinking(item.match, item.ref, false) {
			return
		}
		vote := seat
		if item.match.TeamDuel {
			if seat <= 2 {
				vote = byte(1 + c.randIntn(2))
			} else {
				vote = byte(3 + c.randIntn(2))
			}
		}
		item.match.BotOpeningChoice(seat, "nominate", item.openRound, vote, "")
		return
	}
	if item.openPhase == "choose" {
		if seat != item.openReps[0] && seat != item.openReps[1] {
			return
		}
		if !c.waitThinking(item.match, item.ref, false) {
			return
		}
		picks := []string{"rock", "paper", "scissors"}
		pick := picks[c.randIntn(len(picks))]
		item.match.BotOpeningChoice(seat, "choose", item.openRound, 0, pick)
	}
}

func (c *Controller) handlePrompt(item workItem) {
	if item.ref.Player == nil || item.ref.Player.IsEliminated() {
		return
	}
	// Shorter prompt pause than full turn thoughts so reactions stay snappy.
	if c.delayMaxMs > 0 {
		if !c.waitThinking(item.match, item.ref, true) {
			return
		}
	}
	if item.match.IsEnding() {
		return
	}

	seat := item.ref.Player.Turn
	switch msg := item.prompt.(type) {
	case *server.ShowCardsMessage:
		item.match.BotSubmitAction(seat, match.PlayerAction{
			PromptID: msg.PromptID,
			Cancel:   true,
		})
	case *server.MultipartActionMessage:
		action := c.solveMultipartPrompt(msg, item.view)
		item.match.BotSubmitAction(seat, action)
	case *server.ActionMessage:
		action := c.solveActionPrompt(msg, item.view)
		item.match.BotSubmitAction(seat, action)
	}
}

func (c *Controller) nextPromptRetry(promptID uint64) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	if promptID != 0 && promptID == c.lastPromptID {
		c.promptRetries++
	} else {
		c.lastPromptID = promptID
		c.promptRetries = 0
	}
	return c.promptRetries
}

func (c *Controller) solveMultipartPrompt(msg *server.MultipartActionMessage, view *match.BotMatchView) match.PlayerAction {
	retry := c.nextPromptRetry(msg.PromptID)
	act := match.PlayerAction{PromptID: msg.PromptID}

	keys := make([]string, 0, len(msg.Cards))
	for k := range msg.Cards {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var all []server.CardState
	seen := make(map[string]bool)
	for _, k := range keys {
		for _, card := range msg.Cards[k] {
			if !seen[card.CardID] {
				seen[card.CardID] = true
				all = append(all, card)
			}
		}
	}

	if retry >= 4 && msg.Cancellable {
		act.Cancel = true
		return act
	}

	if len(all) < msg.MinSelections && msg.Cancellable {
		act.Cancel = true
		return act
	}

	lower := strings.ToLower(msg.Text)
	if msg.Cancellable && msg.MinSelections > 0 && (strings.Contains(lower, "discard") || strings.Contains(lower, "destroy your")) {
		act.Cancel = true
		return act
	}

	targetCount := msg.MinSelections
	if strings.Contains(lower, "draw") || strings.Contains(lower, "add") || strings.Contains(lower, "put into") {
		if msg.MaxSelections > targetCount && len(all) >= msg.MaxSelections && !strings.Contains(lower, "opponent") {
			targetCount = minInt(len(all), msg.MaxSelections)
		}
	}
	if targetCount <= 0 && msg.MaxSelections > 0 && len(all) > 0 && !msg.Cancellable {
		targetCount = 1
	}

	if len(all) == 0 || targetCount == 0 {
		if msg.Cancellable {
			act.Cancel = true
		}
		return act
	}

	sortCardsForPrompt(all, lower, view, c.difficulty, retry)
	limit := minInt(targetCount, len(all))
	for i := 0; i < limit; i++ {
		act.Cards = append(act.Cards, all[i].CardID)
	}
	return act
}

func (c *Controller) solveActionPrompt(msg *server.ActionMessage, view *match.BotMatchView) match.PlayerAction {
	retry := c.nextPromptRetry(msg.PromptID)
	act := match.PlayerAction{PromptID: msg.PromptID}
	lower := strings.ToLower(msg.Text)

	if retry >= 5 && msg.Cancellable {
		act.Cancel = true
		return act
	}

	switch msg.ActionType {
	case "count":
		minC := msg.MinSelections
		maxC := msg.MaxSelections
		if maxC < minC {
			maxC = minC
		}
		if strings.Contains(lower, "draw") || strings.Contains(lower, "shield") || strings.Contains(lower, "search") {
			act.Count = maxC
		} else if c.difficulty == "beginner" && maxC > minC {
			act.Count = minC + c.randIntn(maxC-minC+1)
		} else {
			act.Count = minC
		}
		return act

	case "order":
		cards := append([]server.CardState(nil), msg.Cards...)
		sortCardsForOrder(cards)
		for _, card := range cards {
			act.Cards = append(act.Cards, card.CardID)
		}
		return act

	case "question", "searchable":
		if len(msg.Choices) == 0 {
			// Yes/No question
			act.Cancel = !c.decideYesNo(lower, view)
			return act
		}
		idx, cancel := c.pickQuestionChoice(msg.Choices, lower, view, retry)
		act.Count = idx
		act.Cancel = cancel
		return act
	}

	// Default card selection prompt.
	cards := msg.Cards

	// Mana payment solver if prompt asks to tap mana / pay mana cost ("Select N cards from your manazone to play X...").
	if strings.Contains(lower, "from your manazone to play") || (strings.Contains(lower, "mana") && (strings.Contains(lower, "pay") || strings.Contains(lower, "tap"))) {
		c.mu.Lock()
		played := c.attemptedPlayCard
		c.mu.Unlock()
		if ids := solveManaPaymentWithText(cards, msg.MinSelections, played, lower, view, retry); len(ids) > 0 {
			act.Cards = ids
			return act
		}
		if retry >= 2 && msg.Cancellable {
			act.Cancel = true
			return act
		}
	}

	// Blocker decision prompt.
	if strings.Contains(lower, "block") {
		if msg.Cancellable && len(cards) > 0 {
			chosen := c.pickBlocker(cards, view)
			if chosen == "" {
				act.Cancel = true
				return act
			}
			act.Cards = []string{chosen}
			return act
		}
	}

	// Shield break prompt: opponent face-down/face-up shields.
	if strings.Contains(lower, "shield") && strings.Contains(lower, "break") {
		ordered := append([]server.CardState(nil), cards...)
		sortShieldTargets(ordered, retry)
		limit := minInt(msg.MinSelections, len(ordered))
		if limit == 0 && msg.MaxSelections > 0 && len(ordered) > 0 && !msg.Cancellable {
			limit = 1
		}
		for i := 0; i < limit; i++ {
			act.Cards = append(act.Cards, ordered[i].CardID)
		}
		return act
	}

	// Optional detrimental effects? Cancel if unhelpful.
	if msg.Cancellable && c.shouldCancelOptionalCardPrompt(cards, msg.MinSelections, lower, view) {
		act.Cancel = true
		return act
	}

	if len(cards) == 0 || len(cards) < msg.MinSelections {
		if msg.Cancellable {
			act.Cancel = true
		}
		return act
	}

	ordered := append([]server.CardState(nil), cards...)
	sortCardsForPrompt(ordered, lower, view, c.difficulty, retry)

	count := msg.MinSelections
	if count == 0 && msg.MaxSelections > 0 {
		// Helpful optional selections (e.g. draw / destroy opponent / search) pick max when useful.
		if c.wantsMaxSelection(lower, view) {
			count = minInt(msg.MaxSelections, len(ordered))
		} else if !msg.Cancellable {
			count = 1
		}
	} else if c.wantsMaxSelection(lower, view) && msg.MaxSelections > count {
		count = minInt(msg.MaxSelections, len(ordered))
	}

	if count == 0 && msg.Cancellable {
		act.Cancel = true
		return act
	}
	count = minInt(count, len(ordered))
	for i := 0; i < count; i++ {
		act.Cards = append(act.Cards, ordered[i].CardID)
	}
	return act
}

func (c *Controller) decideYesNo(lower string, view *match.BotMatchView) bool {
	if strings.Contains(lower, "shield trigger") {
		return true
	}
	if strings.Contains(lower, "confirm attack") {
		return true
	}
	if strings.Contains(lower, "draw") || strings.Contains(lower, "search") || strings.Contains(lower, "untap") {
		return true
	}
	if strings.Contains(lower, "destroy your") || strings.Contains(lower, "sacrifice") || strings.Contains(lower, "discard your") {
		return false
	}
	return true
}

func (c *Controller) pickQuestionChoice(choices []string, lower string, view *match.BotMatchView, retry int) (int, bool) {
	if len(choices) == 0 {
		return 0, true
	}
	// Never select "Cancel attack" if another real option exists.
	validIndices := make([]int, 0, len(choices))
	cancelIdx := -1
	for i, ch := range choices {
		if strings.EqualFold(strings.TrimSpace(ch), "Cancel attack") {
			cancelIdx = i
			continue
		}
		validIndices = append(validIndices, i)
	}
	if len(validIndices) == 0 {
		if cancelIdx >= 0 {
			return cancelIdx, true
		}
		return 0, true
	}

	// If attacking opponent chooser in 2v2: match opponent username with fewest shields!
	if view != nil && len(view.Opponents) > 0 && (strings.Contains(lower, "attack") || strings.Contains(lower, "player") || strings.Contains(lower, "opponent")) {
		bestIdx := -1
		bestScore := -1
		for _, idx := range validIndices {
			choiceLower := strings.ToLower(choices[idx])
			for _, opp := range view.Opponents {
				if opp.Eliminated {
					continue
				}
				if strings.Contains(choiceLower, strings.ToLower(opp.Username)) {
					score := 100 - opp.ShieldCount*15 - len(opp.Battlezone)*2
					if score > bestScore {
						bestScore = score
						bestIdx = idx
					}
				}
			}
		}
		if bestIdx >= 0 {
			return bestIdx, false
		}
	}

	// Civilization chooser.
	if strings.Contains(lower, "civilization") && view != nil {
		civCounts := map[string]int{}
		for _, hc := range view.Me.Hand {
			for _, cv := range hc.Civs {
				civCounts[strings.ToLower(cv)]++
			}
		}
		bestIdx := validIndices[0]
		bestCount := -1
		for _, idx := range validIndices {
			cnt := civCounts[strings.ToLower(choices[idx])]
			if cnt > bestCount {
				bestCount = cnt
				bestIdx = idx
			}
		}
		return bestIdx, false
	}

	return validIndices[(retry)%len(validIndices)], false
}

func (c *Controller) pickBlocker(candidates []server.CardState, view *match.BotMatchView) string {
	if view == nil || len(candidates) == 0 {
		return ""
	}
	// Beginner bot blocks simply when shielded <= 2 or ~60% otherwise.
	if c.difficulty == "beginner" {
		if view.Me.ShieldCount <= 2 || c.randIntn(100) < 60 {
			ordered := append([]server.CardState(nil), candidates...)
			sort.Slice(ordered, func(i, j int) bool {
				return ordered[i].CurrentPower < ordered[j].CurrentPower
			})
			return ordered[0].CardID
		}
		return ""
	}

	// Estimate active opponent attacker power (best untapped or currently attacking tapped creature).
	maxThreatPower := 2000
	for _, opp := range view.Opponents {
		for _, cr := range opp.Battlezone {
			if cr.Tapped && cr.AttackingPower > maxThreatPower {
				maxThreatPower = cr.AttackingPower
			} else if cr.CurrentPower > maxThreatPower {
				maxThreatPower = cr.CurrentPower
			}
		}
	}

	// 1) Block favorably if any blocker survives or ties with Slayer!
	var winners []server.CardState
	for _, b := range candidates {
		if b.CurrentPower > maxThreatPower {
			winners = append(winners, b)
		}
	}
	if len(winners) > 0 {
		sort.Slice(winners, func(i, j int) bool {
			return winners[i].CurrentPower < winners[j].CurrentPower
		})
		return winners[0].CardID
	}

	// 2) Desperate protection at low shields (<= 1 shield left, or 2 vs aggressive board): chump block with smallest blocker.
	if view.Me.ShieldCount <= 1 {
		ordered := append([]server.CardState(nil), candidates...)
		sort.Slice(ordered, func(i, j int) bool {
			return ordered[i].CurrentPower < ordered[j].CurrentPower
		})
		return ordered[0].CardID
	}

	// 3) Trade equally if our blocker is cheap (cost <= 3) and attacker threatens multi-shield pressure.
	for _, b := range candidates {
		if b.CurrentPower == maxThreatPower && cardManaCost(b, view) <= 3 {
			return b.CardID
		}
	}

	return ""
}

func (c *Controller) shouldCancelOptionalCardPrompt(cards []server.CardState, minSel int, lower string, view *match.BotMatchView) bool {
	if strings.Contains(lower, "your own") && (strings.Contains(lower, "destroy") || strings.Contains(lower, "discard") || strings.Contains(lower, "return")) {
		return true
	}
	if strings.Contains(lower, "sacrifice") || strings.Contains(lower, "discard a card") {
		return true
	}
	// Don't destroy our own battlezone creatures if only own creatures are selectable!
	if view != nil && strings.Contains(lower, "destroy") {
		onlyMine := len(cards) > 0
		for _, cs := range cards {
			if !isInList(cs.CardID, view.Me.Battlezone) && !isInList(cs.CardID, view.Me.Hand) {
				onlyMine = false
				break
			}
		}
		if onlyMine {
			return true
		}
	}
	return false
}

func (c *Controller) wantsMaxSelection(lower string, view *match.BotMatchView) bool {
	if strings.Contains(lower, "opponent") && (strings.Contains(lower, "destroy") || strings.Contains(lower, "tap") || strings.Contains(lower, "return")) {
		return true
	}
	if strings.Contains(lower, "draw") || strings.Contains(lower, "add to your hand") || strings.Contains(lower, "battlezone") || strings.Contains(lower, "manazone") {
		if !strings.Contains(lower, "opponent's hand") && !strings.Contains(lower, "discard") {
			return true
		}
	}
	return false
}

func solveManaPayment(cards []server.CardState, requiredCount int, played *match.BotCardView, view *match.BotMatchView, retry int) []string {
	return solveManaPaymentWithText(cards, requiredCount, played, "", view, retry)
}

func solveManaPaymentWithText(cards []server.CardState, requiredCount int, played *match.BotCardView, lowerPrompt string, view *match.BotMatchView, retry int) []string {
	if requiredCount <= 0 {
		return nil
	}
	if len(cards) < requiredCount {
		return nil
	}

	var reqCivs []string
	if played != nil && len(played.ManaRequirement) > 0 {
		seen := map[string]bool{}
		for _, cv := range played.ManaRequirement {
			l := strings.ToLower(strings.TrimSpace(cv))
			if l != "" && !seen[l] {
				seen[l] = true
				reqCivs = append(reqCivs, l)
			}
		}
	} else if lowerPrompt != "" {
		for _, civName := range []string{"fire", "water", "nature", "light", "darkness"} {
			if strings.Contains(lowerPrompt, civName+" civilization") || strings.Contains(lowerPrompt, " "+civName+",") || strings.Contains(lowerPrompt, " "+civName+" ") {
				reqCivs = append(reqCivs, civName)
			}
		}
	}

	// Score mana cards so dual-civ cards are preserved for later turns when possible.
	ordered := append([]server.CardState(nil), cards...)
	sort.Slice(ordered, func(i, j int) bool {
		// Monociv preferred over multiciv so flexible mana stays untapped.
		if len(ordered[i].Civs) != len(ordered[j].Civs) {
			return len(ordered[i].Civs) < len(ordered[j].Civs)
		}
		return cardManaCost(ordered[i], view) > cardManaCost(ordered[j], view)
	})
	if retry > 0 && len(ordered) > 1 {
		shift := retry % len(ordered)
		ordered = append(ordered[shift:], ordered[:shift]...)
	}

	if len(reqCivs) == 0 {
		res := make([]string, 0, requiredCount)
		for i := 0; i < requiredCount; i++ {
			res = append(res, ordered[i].CardID)
		}
		return res
	}

	// Greedy + backtracking cover of required civilizations.
	used := make([]bool, len(ordered))
	selected := make([]int, 0, requiredCount)

	var matchCivs func(civIdx int) bool
	matchCivs = func(civIdx int) bool {
		if civIdx >= len(reqCivs) {
			return true
		}
		target := reqCivs[civIdx]
		// If an already selected card covers target civ AND wouldn't steal an earlier assignment:
		// better to require one distinct card per distinct civ, or check if subset covers.
		for i, card := range ordered {
			if used[i] {
				continue
			}
			if cardHasCiv(card, target) {
				used[i] = true
				selected = append(selected, i)
				if matchCivs(civIdx + 1) {
					return true
				}
				selected = selected[:len(selected)-1]
				used[i] = false
			}
		}
		return false
	}

	if matchCivs(0) && len(selected) <= requiredCount {
		res := make([]string, 0, requiredCount)
		for _, idx := range selected {
			res = append(res, ordered[idx].CardID)
		}
		for i, card := range ordered {
			if len(res) >= requiredCount {
				break
			}
			if !used[i] {
				res = append(res, card.CardID)
			}
		}
		return res
	}

	// Fallback if all-distinct match wasn't needed (e.g. a single dual-civ card isn't simultaneously 2 reqCivs in DM rules anyway,
	// unless requiredCount < len(reqCivs) due to cost reduction).
	res := make([]string, 0, requiredCount)
	for i := 0; i < requiredCount; i++ {
		res = append(res, ordered[i].CardID)
	}
	return res
}

func cardHasCiv(c server.CardState, civ string) bool {
	if strings.EqualFold(c.Civ, civ) {
		return true
	}
	for _, cv := range c.Civs {
		if strings.EqualFold(cv, civ) {
			return true
		}
	}
	return false
}

func sortShieldTargets(cards []server.CardState, retry int) {
	if len(cards) <= 1 {
		return
	}
	sort.SliceStable(cards, func(i, j int) bool {
		// Face-up shields last/after unknowns unless face-down.
		scoreI := shieldBreakPriority(cards[i])
		scoreJ := shieldBreakPriority(cards[j])
		if scoreI != scoreJ {
			return scoreI > scoreJ
		}
		return cards[i].CardID < cards[j].CardID
	})
	if retry > 0 && len(cards) > 1 {
		shift := retry % len(cards)
		rotated := append([]server.CardState(nil), cards[shift:]...)
		rotated = append(rotated, cards[:shift]...)
		copy(cards, rotated)
	}
}

func shieldBreakPriority(cs server.CardState) int {
	if (cs.Flags & uint8(match.ShieldFaceUpFlag)) != 0 {
		return -1
	}
	return 0
}

func sortCardsForOrder(cards []server.CardState) {
	sort.SliceStable(cards, func(i, j int) bool {
		return cards[i].CurrentPower < cards[j].CurrentPower
	})
}

func sortCardsForPrompt(cards []server.CardState, lower string, view *match.BotMatchView, diff string, retry int) {
	isRemoveEnemy := strings.Contains(lower, "destroy") || strings.Contains(lower, "return") || strings.Contains(lower, "tap") || strings.Contains(lower, "attack")
	isDiscardSelf := strings.Contains(lower, "discard") || strings.Contains(lower, "put into your graveyard")
	isEvolutionBase := strings.Contains(lower, "evolve") || strings.Contains(lower, "evolution")
	isAddToHandOrPlay := strings.Contains(lower, "hand") || strings.Contains(lower, "battlezone") || strings.Contains(lower, "mana")

	sort.SliceStable(cards, func(i, j int) bool {
		a, b := cards[i], cards[j]
		if isRemoveEnemy && !isDiscardSelf {
			return enemyThreatScore(a, view) > enemyThreatScore(b, view)
		}
		if isEvolutionBase {
			// Prefer summoning-sick / weak base creatures for evolution!
			return evoBaseScore(a, view) > evoBaseScore(b, view)
		}
		if isDiscardSelf {
			return discardPriorityScore(a, view) > discardPriorityScore(b, view)
		}
		if isAddToHandOrPlay {
			return cardValueScore(a, view) > cardValueScore(b, view)
		}
		return cardValueScore(a, view) > cardValueScore(b, view)
	})

	_ = diff
	if retry > 0 && len(cards) > 1 {
		shift := retry % len(cards)
		rotated := append([]server.CardState(nil), cards[shift:]...)
		rotated = append(rotated, cards[:shift]...)
		copy(cards, rotated)
	}
}

func findCardInView(cardID string, view *match.BotMatchView) *match.BotCardView {
	if view == nil || cardID == "" {
		return nil
	}
	checkList := func(list []match.BotCardView) *match.BotCardView {
		for i := range list {
			if list[i].ID == cardID {
				return &list[i]
			}
		}
		return nil
	}
	if c := checkList(view.Me.Hand); c != nil {
		return c
	}
	if c := checkList(view.Me.Battlezone); c != nil {
		return c
	}
	if c := checkList(view.Me.Manazone); c != nil {
		return c
	}
	if c := checkList(view.Me.Graveyard); c != nil {
		return c
	}
	if c := checkList(view.Me.FaceUpShields); c != nil {
		return c
	}
	if view.Teammate != nil {
		for _, list := range [][]match.BotCardView{view.Teammate.Battlezone, view.Teammate.Manazone, view.Teammate.Graveyard, view.Teammate.FaceUpShields} {
			if c := checkList(list); c != nil {
				return c
			}
		}
	}
	for _, opp := range view.Opponents {
		for _, list := range [][]match.BotCardView{opp.Battlezone, opp.Manazone, opp.Graveyard, opp.FaceUpShields} {
			if c := checkList(list); c != nil {
				return c
			}
		}
	}
	return nil
}

func cardManaCost(cs server.CardState, view *match.BotMatchView) int {
	if cv := findCardInView(cs.CardID, view); cv != nil {
		return cv.ManaCost
	}
	return 0
}

func cardTapped(cs server.CardState) bool {
	return (cs.Flags & uint8(match.TappedFlag)) != 0
}

func enemyThreatScore(c server.CardState, view *match.BotMatchView) int {
	cv := findCardInView(c.CardID, view)
	cost := 0
	isBlocker := false
	isDouble := false
	if cv != nil {
		cost = cv.ManaCost
		isBlocker = cv.IsBlocker
		isDouble = cv.DoubleBreaker || cv.TripleBreaker
	}
	score := c.CurrentPower + cost*250
	if !cardTapped(c) {
		score += 400
	}
	if isBlocker {
		score += 800
	}
	if isDouble {
		score += 1200
	}
	return score
}

func evoBaseScore(c server.CardState, view *match.BotMatchView) int {
	score := -c.CurrentPower - cardManaCost(c, view)*200
	if cardTapped(c) {
		score += 1000 // free untap/fresh attacker on evolve
	}
	return score
}

func discardPriorityScore(c server.CardState, view *match.BotMatchView) int {
	// Higher score = discard sooner (overcosted unplayable cards or low impact).
	mana := 0
	if view != nil {
		mana = len(view.Me.Manazone)
	}
	cost := cardManaCost(c, view)
	gap := cost - mana
	if gap < 0 {
		gap = 0
	}
	return gap*1000 - cost*100
}

func cardValueScore(c server.CardState, view *match.BotMatchView) int {
	cv := findCardInView(c.CardID, view)
	cost := 0
	score := c.CurrentPower / 20
	if cv != nil {
		cost = cv.ManaCost
		if cv.IsShieldTrigger {
			score += 500
		}
		if cv.DoubleBreaker || cv.TripleBreaker {
			score += 450
		}
		if cv.IsBlocker {
			score += 300
		}
	}
	score += cost * 200
	return score
}

func isInList(cardID string, list []match.BotCardView) bool {
	for _, c := range list {
		if c.ID == cardID {
			return true
		}
	}
	return false
}

// handleTurn runs during ChargeStep, MainStep, or AttackStep when it is this bot's turn.
func (c *Controller) handleTurn(item workItem) {
	view := item.view
	if view == nil || item.ref.Player == nil || item.ref.Player.IsEliminated() {
		return
	}
	if view.ActiveSeat != view.MySeat {
		return
	}
	if view.Step != "charge" && view.Step != "main" && view.Step != "attack" {
		return
	}

	c.mu.Lock()
	if c.turnTriedTurnID != view.TurnID {
		c.turnTriedTurnID = view.TurnID
		c.triedCards = make(map[string]bool)
		c.triedAttackPlayer = make(map[string]bool)
		c.triedAttackCreature = make(map[string]bool)
		c.attemptedPlayCard = nil
	}
	cautiousLimit := uint64(60)
	if view.TeamDuel {
		cautiousLimit = 48
	}
	forceAttack := c.endTurnRejectedTurnID == view.TurnID
	cautiousBreak := c.cautiousTurns >= 3 || view.TurnID >= cautiousLimit
	c.mu.Unlock()

	if !c.waitThinking(item.match, item.ref, true) {
		return
	}
	if item.match.IsEnding() {
		return
	}

	// Re-check latest cached snapshot before choosing so human/timer changes don't race mutable match state.
	if liveView := item.match.LatestBotView(view.MySeat); liveView != nil {
		view = liveView
	}
	if view.ActiveSeat != view.MySeat || (view.Step != "charge" && view.Step != "main" && view.Step != "attack") {
		return
	}

	seat := view.MySeat

	// 1. Mana Charge decision (only possible before playing cards/attacking).
	if !forceAttack && !view.HasChargedMana && view.CanChargeMana && view.Step == "charge" && len(view.Me.Hand) > 0 {
		if chargeCard := c.chooseManaCharge(view); chargeCard != nil {
			c.recordTrace(fmt.Sprintf("T%d(%s): charge %s", view.TurnID, view.Step, chargeCard.Name))
			item.match.BotTurnAction(seat, view.TurnID, "charge_mana", chargeCard.ID, 0)
			return
		}
	}

	// 2. Play cards (summon creatures / cast spells / evolutions).
	if !forceAttack && (view.Step == "charge" || view.Step == "main") {
		if playCard := c.choosePlayCard(view); playCard != nil {
			c.mu.Lock()
			cp := *playCard
			c.attemptedPlayCard = &cp
			c.triedCards[playCard.ID] = true
			c.mu.Unlock()
			c.recordTrace(fmt.Sprintf("T%d(%s): play %s", view.TurnID, view.Step, playCard.Name))
			item.match.BotTurnAction(seat, view.TurnID, "play_card", playCard.ID, 0)
			return
		}
	}

	// 3. Attack / Tap Abilities.
	if kind, cardID, targetSeat := c.chooseCombatAction(view, forceAttack || cautiousBreak); kind != "" {
		c.mu.Lock()
		switch kind {
		case "attack_player":
			c.triedAttackPlayer[cardID] = true
		case "attack_creature":
			c.triedAttackCreature[cardID] = true
		default:
			c.triedCards[cardID] = true
		}
		if kind == "attack_player" || kind == "attack_creature" {
			c.cautiousTurns = 0
		}
		c.mu.Unlock()
		c.recordTrace(fmt.Sprintf("T%d(%s): %s card=%s target=%d", view.TurnID, view.Step, kind, cardID, targetSeat))
		item.match.BotTurnAction(seat, view.TurnID, kind, cardID, targetSeat)
		return
	}

	// 4. End turn.
	c.mu.Lock()
	if c.lastTurnEndedID != view.TurnID {
		c.lastTurnEndedID = view.TurnID
		if len(view.Me.Battlezone) > 0 {
			c.cautiousTurns++
		} else {
			c.cautiousTurns = 0
		}
	}
	c.endTurnRejectedTurnID = view.TurnID
	c.mu.Unlock()
	c.recordTrace(fmt.Sprintf("T%d(%s): end_turn", view.TurnID, view.Step))
	item.match.BotTurnAction(seat, view.TurnID, "end_turn", "", 0)
}

func (c *Controller) chooseManaCharge(view *match.BotMatchView) *match.BotCardView {
	manaCount := len(view.Me.Manazone)
	desiredMax := 6
	for _, hc := range view.Me.Hand {
		if hc.ManaCost > desiredMax && hc.ManaCost <= 9 {
			desiredMax = hc.ManaCost
		}
	}
	if c.difficulty == "beginner" && desiredMax > 6 {
		desiredMax = 6
	}

	// Don't charge if we have enough mana for everything in hand and hand is small.
	if manaCount >= desiredMax {
		return nil
	}
	if len(view.Me.Hand) == 1 && canAffordWithMana(view.Me.Hand[0], view.Me.Manazone) {
		return nil
	}
	if len(view.Me.Hand) <= 2 && manaCount >= 5 {
		allAffordable := true
		for _, hc := range view.Me.Hand {
			if hc.ManaCost > manaCount {
				allAffordable = false
				break
			}
		}
		if allAffordable {
			return nil
		}
	}

	// Determine civilizations already in manazone vs needed in hand.
	manaCivs := map[string]int{}
	for _, mc := range view.Me.Manazone {
		for _, cv := range mc.Civs {
			manaCivs[strings.ToLower(cv)]++
		}
	}
	neededCivs := map[string]int{}
	for _, hc := range view.Me.Hand {
		for _, cv := range hc.Civs {
			l := strings.ToLower(cv)
			if manaCivs[l] == 0 {
				neededCivs[l]++
			}
		}
	}

	// Count duplicate names in hand.
	nameCounts := map[string]int{}
	for _, hc := range view.Me.Hand {
		nameCounts[hc.Name]++
	}

	// Check if charging opens up a turn-right-now play at manaCount+1!
	type candidate struct {
		card  match.BotCardView
		score int
	}
	candidates := make([]candidate, 0, len(view.Me.Hand))
	for _, hc := range view.Me.Hand {
		sc := 0
		// Unlocking a missing civ in manazone is high priority.
		for _, cv := range hc.Civs {
			l := strings.ToLower(cv)
			if neededCivs[l] > 0 {
				sc += 400
			} else if manaCivs[l] == 0 {
				sc += 150
			}
		}
		if nameCounts[hc.Name] > 1 {
			sc += 250
		}
		if hc.ManaCost > manaCount+2 {
			sc += 200 + (hc.ManaCost-(manaCount+2))*40
		} else if hc.ManaCost == manaCount+1 && nameCounts[hc.Name] == 1 {
			// Avoid charging the single copy we just needed to reach cost manaCount+1 unless it unlocks another copy.
			sc -= 180
		}
		if hc.IsShieldTrigger {
			sc -= 40
		}
		if hc.ManaCost <= manaCount && canAffordWithMana(hc, view.Me.Manazone) && len(view.Me.Hand) <= 3 {
			sc -= 220
		}
		if hc.ManaCost == 2 && manaCount == 1 {
			// Slightly prefer keeping turn-2 creature if another charge exists.
			sc -= 90
		}
		candidates = append(candidates, candidate{card: hc, score: sc})
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		return candidates[i].score > candidates[j].score
	})

	if c.difficulty == "beginner" && len(candidates) > 1 && c.randIntn(100) < 25 {
		pick := candidates[1].card
		return &pick
	}
	best := candidates[0].card
	return &best
}

func (c *Controller) choosePlayCard(view *match.BotMatchView) *match.BotCardView {
	c.mu.Lock()
	tried := make(map[string]bool, len(c.triedCards))
	for k, v := range c.triedCards {
		tried[k] = v
	}
	c.mu.Unlock()

	type candidate struct {
		card  match.BotCardView
		score int
	}
	var candidates []candidate

	enemyCreatures := totalOpponentCreatures(view)
	enemyUntappedBlockers := totalOpponentUntappedBlockers(view)

	for _, hc := range view.Me.Hand {
		if tried[hc.ID] || !hc.CanPlay {
			continue
		}
		if !canAffordWithMana(hc, view.Me.Manazone) {
			continue
		}
		score := hc.ManaCost * 100
		if hc.IsCreature {
			lowerName := strings.ToLower(hc.Name)
			// Avoid preventing an imminent opponent deck-out or deadlocking late turns with Corile top-decking.
			if strings.Contains(lowerName, "corile") && (minOpponentDeckCount(view) <= 3 || view.TurnID >= 120) {
				continue
			}
			score += 300 + hc.BasePower/50
			if hc.IsSpeedAttacker {
				score += 220
			}
			if hc.DoubleBreaker || hc.TripleBreaker {
				score += 180
			}
			if hc.IsBlocker && len(view.Me.FaceUpShields) >= 0 && view.Me.ShieldCount <= 3 {
				score += 160
			}
		}
		if hc.IsSpell {
			score += 180
			lowerName := strings.ToLower(hc.Name)
			// Avoid wasting pure creature removal on an empty opponent board!
			if (strings.Contains(lowerName, "terror pit") || strings.Contains(lowerName, "crimson hammer") ||
				strings.Contains(lowerName, "tornado flame") || strings.Contains(lowerName, "death smoke") ||
				strings.Contains(lowerName, "holy awe") || strings.Contains(lowerName, "spiral gate")) && enemyCreatures == 0 {
				if !strings.Contains(lowerName, "holy awe") || enemyUntappedBlockers == 0 {
					continue
				}
			}
			if strings.Contains(lowerName, "holy awe") && enemyUntappedBlockers == 0 && enemyCreatures < 2 {
				continue
			}
			if enemyCreatures > 0 && (strings.Contains(lowerName, "terror pit") || strings.Contains(lowerName, "spiral gate") ||
				strings.Contains(lowerName, "death smoke") || strings.Contains(lowerName, "tornado flame")) {
				score += 260
			}
		}
		candidates = append(candidates, candidate{card: hc, score: score})
	}

	if len(candidates) == 0 {
		return nil
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].score != candidates[j].score {
			return candidates[i].score > candidates[j].score
		}
		return candidates[i].card.ManaCost > candidates[j].card.ManaCost
	})

	if c.difficulty == "beginner" && len(candidates) > 1 && c.randIntn(100) < 30 {
		pick := candidates[c.randIntn(minInt(len(candidates), 2))].card
		return &pick
	}
	best := candidates[0].card
	return &best
}

func (c *Controller) chooseCombatAction(view *match.BotMatchView, forceAttack bool) (string, string, byte) {
	c.mu.Lock()
	triedTap := make(map[string]bool, len(c.triedCards))
	for k, v := range c.triedCards {
		triedTap[k] = v
	}
	triedPlayer := make(map[string]bool, len(c.triedAttackPlayer))
	for k, v := range c.triedAttackPlayer {
		triedPlayer[k] = v
	}
	triedCreature := make(map[string]bool, len(c.triedAttackCreature))
	for k, v := range c.triedAttackCreature {
		triedCreature[k] = v
	}
	c.mu.Unlock()

	var ready []match.BotCardView
	for _, cr := range view.Me.Battlezone {
		if cr.Tapped || (cr.SummoningSick && !cr.IsSpeedAttacker) {
			continue
		}
		if triedPlayer[cr.ID] && triedCreature[cr.ID] && (!cr.HasTapAbility || triedTap[cr.ID]) {
			continue
		}
		ready = append(ready, cr)
	}
	if len(ready) == 0 {
		return "", "", 0
	}

	targetOpp := pickTargetOpponent(view)
	if targetOpp == nil {
		return "", "", 0
	}

	// When EndTurn was rejected (e.g., "attacks each turn if able" / taunt effect),
	// try any valid legal attack immediately rather than holding back.
	if forceAttack {
		for _, att := range ready {
			if !att.CantAttackPlayer && !triedPlayer[att.ID] {
				return "attack_player", att.ID, targetOpp.Seat
			}
		}
		for _, att := range ready {
			if !att.CantAttackCreature && !triedCreature[att.ID] && hasAnyTappedTarget(targetOpp) {
				return "attack_creature", att.ID, targetOpp.Seat
			}
		}
		// Fallback to any non-eliminated opponent with a tapped creature if targetOpp has none.
		for _, opp := range view.Opponents {
			if opp.Eliminated {
				continue
			}
			for _, att := range ready {
				if !att.CantAttackCreature && !triedCreature[att.ID] && hasAnyTappedTarget(&opp) {
					return "attack_creature", att.ID, opp.Seat
				}
			}
		}
	}

	// Late-game stalemate protection: if bounce/control mirrors drag on, commit to attacks directly.
	if view.TurnID >= 80 || (view.TeamDuel && view.TurnID >= 48) {
		for _, att := range ready {
			if !att.CantAttackPlayer && !triedPlayer[att.ID] {
				return "attack_player", att.ID, targetOpp.Seat
			}
		}
	}

	// Beginner strategy: simpler aggressive swings when not summoning sick.
	if c.difficulty == "beginner" {
		sort.SliceStable(ready, func(i, j int) bool {
			return ready[i].CurrentPower < ready[j].CurrentPower
		})
		for _, att := range ready {
			if !att.CantAttackCreature && !triedCreature[att.ID] && c.randIntn(100) < 35 {
				if hasProfitableTappedTarget(att, targetOpp) {
					return "attack_creature", att.ID, targetOpp.Seat
				}
			}
			if !att.CantAttackPlayer && !triedPlayer[att.ID] {
				return "attack_player", att.ID, targetOpp.Seat
			}
			if !att.CantAttackCreature && !triedCreature[att.ID] && hasAnyTappedTarget(targetOpp) {
				return "attack_creature", att.ID, targetOpp.Seat
			}
			if att.HasTapAbility && !triedTap[att.ID] {
				return "tap_ability", att.ID, 0
			}
		}
		return "", "", 0
	}

	// Default strategy:
	oppBlockers := untappedBlockers(targetOpp)
	potentialShieldBreaks := 0
	directFinishers := 0
	for _, att := range ready {
		if att.CantAttackPlayer || triedPlayer[att.ID] {
			continue
		}
		breaks := breakerWeight(att)
		potentialShieldBreaks += breaks
		directFinishers++
	}
	isLethalPush := potentialShieldBreaks >= targetOpp.ShieldCount && directFinishers > targetOpp.ShieldCount+len(oppBlockers)

	// 2. If not pushing immediate lethal, check high-value tapped creature trades first!
	if !isLethalPush {
		for _, att := range ready {
			if att.CantAttackCreature || triedCreature[att.ID] {
				continue
			}
			if hasProfitableTappedTarget(att, targetOpp) {
				return "attack_creature", att.ID, targetOpp.Seat
			}
		}
	}

	// 3. Check if attacking player is safe / worthwhile.
	sort.SliceStable(ready, func(i, j int) bool {
		bI, bJ := breakerWeight(ready[i]), breakerWeight(ready[j])
		if bI != bJ {
			return bI < bJ
		}
		return ready[i].AttackingPower < ready[j].AttackingPower
	})

	strongestBlockerPower := 0
	for _, bl := range oppBlockers {
		if bl.CurrentPower > strongestBlockerPower {
			strongestBlockerPower = bl.CurrentPower
		}
	}

	for _, att := range ready {
		if att.CantAttackPlayer || triedPlayer[att.ID] {
			continue
		}
		// Never hold back if pushing lethal, opponent has no shields, unblockable, or cautious stalemate break!
		if isLethalPush || forceAttack || targetOpp.ShieldCount == 0 || att.CantBeBlocked {
			return "attack_player", att.ID, targetOpp.Seat
		}
		// Avoid throwing our blocker/creature away into a strictly larger untapped blocker unless we outnumber blockers or have Slayer.
		if len(oppBlockers) > 0 && strongestBlockerPower >= att.AttackingPower && !att.IsSlayer {
			if len(ready) <= len(oppBlockers) {
				continue
			}
		}
		// Keep our sole blocker back if we are low on shields and opponent can counter-crack us for game!
		if att.IsBlocker && view.Me.ShieldCount <= 1 && opponentThreatCount(targetOpp) >= 2 && !isLethalPush {
			continue
		}
		return "attack_player", att.ID, targetOpp.Seat
	}

	// 4. Fallback tap abilities or remaining profitable tapped creature trades.
	for _, att := range ready {
		if !att.CantAttackCreature && !triedCreature[att.ID] && hasProfitableTappedTarget(att, targetOpp) {
			return "attack_creature", att.ID, targetOpp.Seat
		}
		if att.HasTapAbility && !triedTap[att.ID] {
			return "tap_ability", att.ID, 0
		}
	}

	return "", "", 0
}

func breakerWeight(c match.BotCardView) int {
	if c.TripleBreaker {
		return 3
	}
	if c.DoubleBreaker {
		return 2
	}
	return 1
}

func pickTargetOpponent(view *match.BotMatchView) *match.BotPlayerView {
	var best *match.BotPlayerView
	for i := range view.Opponents {
		opp := &view.Opponents[i]
		if opp.Eliminated {
			continue
		}
		if best == nil || opp.ShieldCount < best.ShieldCount || (opp.ShieldCount == best.ShieldCount && opp.DeckCount < best.DeckCount) {
			best = opp
		}
	}
	return best
}

func minOpponentDeckCount(view *match.BotMatchView) int {
	minDeck := 999
	for _, opp := range view.Opponents {
		if !opp.Eliminated && opp.DeckCount < minDeck {
			minDeck = opp.DeckCount
		}
	}
	return minDeck
}

func untappedBlockers(opp *match.BotPlayerView) []match.BotCardView {
	var res []match.BotCardView
	if opp == nil {
		return res
	}
	for _, c := range opp.Battlezone {
		if c.IsBlocker && !c.Tapped {
			res = append(res, c)
		}
	}
	return res
}

func hasProfitableTappedTarget(att match.BotCardView, opp *match.BotPlayerView) bool {
	if opp == nil {
		return false
	}
	for _, c := range opp.Battlezone {
		if !c.Tapped || c.CantBeAttacked {
			continue
		}
		if att.AttackingPower > c.CurrentPower || (att.IsSlayer && c.CurrentPower >= 2000) {
			return true
		}
	}
	return false
}

func hasAnyTappedTarget(opp *match.BotPlayerView) bool {
	if opp == nil {
		return false
	}
	for _, c := range opp.Battlezone {
		if c.Tapped && !c.CantBeAttacked {
			return true
		}
	}
	return false
}

func opponentThreatCount(opp *match.BotPlayerView) int {
	if opp == nil {
		return 0
	}
	n := 0
	for _, c := range opp.Battlezone {
		if !c.Tapped && !c.CantAttackPlayer {
			n++
		}
	}
	return n
}

func totalOpponentCreatures(view *match.BotMatchView) int {
	n := 0
	for _, opp := range view.Opponents {
		if !opp.Eliminated {
			n += len(opp.Battlezone)
		}
	}
	return n
}

func totalOpponentUntappedBlockers(view *match.BotMatchView) int {
	n := 0
	for _, opp := range view.Opponents {
		if opp.Eliminated {
			continue
		}
		for _, c := range opp.Battlezone {
			if c.IsBlocker && !c.Tapped {
				n++
			}
		}
	}
	return n
}

func canAffordWithMana(card match.BotCardView, manazone []match.BotCardView) bool {
	var untapped []match.BotCardView
	for _, mc := range manazone {
		if !mc.Tapped {
			untapped = append(untapped, mc)
		}
	}
	if len(untapped) < card.ManaCost {
		return false
	}
	if len(card.ManaRequirement) == 0 {
		return true
	}
	seen := map[string]bool{}
	var req []string
	for _, r := range card.ManaRequirement {
		l := strings.ToLower(strings.TrimSpace(r))
		if l != "" && !seen[l] {
			seen[l] = true
			req = append(req, l)
		}
	}
	if len(req) == 0 {
		return true
	}
	used := make([]bool, len(untapped))
	var matchCiv func(idx int) bool
	matchCiv = func(idx int) bool {
		if idx >= len(req) {
			return true
		}
		for i, mc := range untapped {
			if used[i] {
				continue
			}
			for _, cv := range mc.Civs {
				if strings.EqualFold(cv, req[idx]) {
					used[i] = true
					if matchCiv(idx + 1) {
						return true
					}
					used[i] = false
					break
				}
			}
		}
		return false
	}
	return matchCiv(0)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
