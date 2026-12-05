package match

import (
	"duel-masters/game/cnd"
	"duel-masters/server"
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sirupsen/logrus"
)

// Card containers
const (
	DECK       = "deck"
	HAND       = "hand"
	SHIELDZONE = "shieldzone"
	MANAZONE   = "manazone"
	GRAVEYARD  = "graveyard"
	BATTLEZONE = "battlezone"
	SPELLZONE  = "spellzone"
	HIDDENZONE = "hiddenzone"
)

// PlayerReference ties a player to a websocket connection
type PlayerReference struct {
	UID              string
	AccountID        string
	Username         string
	Avatar           string
	DeckStr          string
	DeckName         string
	Color            string
	IsBot            bool
	BotDifficulty    string
	BotDriver        BotDriver
	Resigned         bool
	Player           *Player
	Socket           *server.Socket
	LastPong         int64
	Disconnected     bool
	GraceRemainingMs int64
	DisconnectedAt   int64
	GraceDeadline    int64
	graceTimer       *time.Timer
}

type Spectator struct {
	UID      string
	Username string
	Avatar   string
	Color    string
	Socket   *server.Socket
	LastPong int64
}

// PlayerAction is the parsed response we retrieve after prompting the client for a selection of cards
type PlayerAction struct {
	PromptID uint64   `json:"promptId"`
	Cards    []string `json:"cards"`
	Count    int      `json:"count"`
	Cancel   bool     `json:"cancel"`
}

// PlayerActionState is used to store the last sent action message to the client.
// When a player reconnects, if the last action is still active, we send it to the player
type PlayerActionState struct {
	resolved bool
	data     interface{}
}

// NewPlayerReference returns a new player reference
func NewPlayerReference(p *Player, s *server.Socket) *PlayerReference {

	pr := &PlayerReference{
		UID:              s.User.UID,
		Username:         s.User.Username,
		Avatar:           s.User.Avatar,
		Color:            s.User.Color,
		Player:           p,
		Socket:           s,
		LastPong:         time.Now().Unix(),
		GraceRemainingMs: reconnectGraceDuration.Milliseconds(),
	}

	return pr

}

// Player holds information about the players state in the match
type Player struct {
	deck       []*Card
	hand       []*Card
	shieldzone []*Card
	manazone   []*Card
	graveyard  []*Card
	battlezone []*Card
	hiddenzone []*Card
	spellzone  []*Card

	ShieldCounter int
	ShieldMap     map[string]int

	mutex *sync.Mutex

	actionMu     sync.Mutex
	promptID     uint64
	actionClosed bool
	ActionState  PlayerActionState
	pendingWait  string
	Action       chan PlayerAction
	disposeOnce  sync.Once
	eliminated   atomic.Bool

	HasChargedMana bool
	CanChargeMana  bool
	Turn           byte
	Ready          bool

	match *Match
}

// NewPlayer returns a new player
func NewPlayer(match *Match, turn byte) *Player {

	p := &Player{
		deck:           make([]*Card, 0),
		hand:           make([]*Card, 0),
		shieldzone:     make([]*Card, 0),
		manazone:       make([]*Card, 0),
		graveyard:      make([]*Card, 0),
		battlezone:     make([]*Card, 0),
		spellzone:      make([]*Card, 0),
		hiddenzone:     make([]*Card, 0),
		mutex:          &sync.Mutex{},
		ActionState:    PlayerActionState{resolved: true},
		Action:         make(chan PlayerAction, 1),
		HasChargedMana: false,
		CanChargeMana:  true,
		Turn:           turn,
		Ready:          false,
		match:          match,

		ShieldCounter: 0,
		ShieldMap:     make(map[string]int),
	}

	return p

}

// ContainerRef returns a pointer to one of the player's card zones based on the specified string
func (p *Player) ContainerRef(c string) (*[]*Card, error) {

	switch c {
	case DECK:
		return &p.deck, nil
	case HAND:
		return &p.hand, nil
	case SHIELDZONE:
		return &p.shieldzone, nil
	case MANAZONE:
		return &p.manazone, nil
	case GRAVEYARD:
		return &p.graveyard, nil
	case BATTLEZONE:
		return &p.battlezone, nil
	case SPELLZONE:
		return &p.spellzone, nil
	case HIDDENZONE:
		return &p.hiddenzone, nil
	default:
		return nil, errors.New("Invalid container")
	}

}

// Container returns a copy of one of the player's card zones based on the specified string
func (p *Player) Container(c string) ([]*Card, error) {

	switch c {
	case DECK:
		return p.deck, nil
	case HAND:
		return p.hand, nil
	case SHIELDZONE:
		return p.shieldzone, nil
	case MANAZONE:
		return p.manazone, nil
	case GRAVEYARD:
		return p.graveyard, nil
	case BATTLEZONE:
		return p.battlezone, nil
	case SPELLZONE:
		return p.spellzone, nil
	case HIDDENZONE:
		return p.hiddenzone, nil
	default:
		return nil, errors.New("Invalid container")
	}

}

func (p *Player) Cards() []*Card {
	cards := []*Card{}

	concat := func(srcs ...[]*Card) {
		for _, src := range srcs {
			cards = append(cards, src...)
		}
	}

	concat(
		p.deck,
		p.hand,
		p.shieldzone,
		p.manazone,
		p.graveyard,
		p.battlezone,
		p.spellzone,
		p.hiddenzone,
	)

	return cards
}

// CreateDeck initializes a new deck from a list of card ids
func (p *Player) CreateDeck(deck []string) {

	p.mutex.Lock()

	defer p.mutex.Unlock()

	for _, card := range deck {

		c, err := NewCard(p, card)

		if err != nil {
			logrus.Warnf("Failed to create card with id %s", card)
			continue
		}

		p.deck = append(p.deck, c)

	}

}

func (p *Player) deckString() string {
	p.mutex.Lock()
	defer p.mutex.Unlock()

	deck := make([]string, len(p.deck))
	for index, card := range p.deck {
		deck[index] = card.ImageID
	}

	return strings.Join(deck, ",")
}

// Empties the players deck
func (p *Player) DestroyDeck() {
	p.deck = nil
}

// SpawnCard creates a new card from an id and adds it to the players' given zone
// used for debugging and development
func (p *Player) SpawnCard(id string, zone string) (*Card, error) {

	p.mutex.Lock()

	defer p.mutex.Unlock()

	c, err := NewCard(p, id)

	if err != nil {
		return nil, err
	}

	c.Zone = zone

	switch zone {
	case HAND:
		p.hand = append(p.hand, c)
	case MANAZONE:
		p.manazone = append(p.manazone, c)
	case SHIELDZONE:
		p.shieldzone = append(p.shieldzone, c)
		p.ShieldCounter = p.ShieldCounter + 1
		p.ShieldMap[c.ID] = p.ShieldCounter
	case DECK:
		p.deck = append(p.deck, c)
	case GRAVEYARD:
		p.graveyard = append(p.graveyard, c)
	default:
		return nil, fmt.Errorf("invalid zone %s for card %s", zone, id)
	}

	return c, nil
}

// ShuffleDeck randomizes the order of cards in the players deck
func (p *Player) ShuffleDeck() {

	p.mutex.Lock()

	rand.Shuffle(len(p.deck), func(i, j int) { p.deck[i], p.deck[j] = p.deck[j], p.deck[i] })

	p.mutex.Unlock()

}

// InitShieldzone adds 5 cards from the players deck to their shieldzone
func (p *Player) InitShieldzone() {

	cards := p.PeekDeck(5)

	for _, card := range cards {

		p.MoveCard(card.ID, DECK, SHIELDZONE, "init_shieldzone")

	}

}

// PeekDeck returns references to the next n cards in the deck
func (p *Player) PeekDeck(n int) []*Card {

	result := make([]*Card, 0)

	p.mutex.Lock()

	if len(p.deck) < n {
		n = len(p.deck)
	}

	for i := 0; i < n; i++ {
		result = append(result, p.deck[i])
	}

	p.mutex.Unlock()

	return result

}

// DrawCards moves n cards from the players deck to their hand
// Returns a reference to the drawn cards array
func (p *Player) DrawCards(n int) []*Card {

	toMove := make([]*Card, 0)

	p.mutex.Lock()

	if len(p.deck) < n {
		n = len(p.deck)
	}

	for i := range n {
		toMove = append(toMove, p.deck[i])
	}

	p.mutex.Unlock()

	for _, card := range toMove {
		p.MoveCard(card.ID, DECK, HAND, "draw")
	}

	if n == 1 {
		p.match.ReportActionInChat(p, fmt.Sprintf("%s drew %v card", p.match.PlayerRef(p).Username, n))
	} else {
		p.match.ReportActionInChat(p, fmt.Sprintf("%s drew %v cards", p.match.PlayerRef(p).Username, n))
	}

	if len(p.deck) <= 0 {
		// deck out
		p.match.EliminatePlayer(
			p,
			nil,
			fmt.Sprintf("%s decked out and was eliminated!", p.Username()),
			"",
		)
	}

	return toMove
}

// HasCard checks if a container has a card
func (p *Player) HasCard(container string, cardID string) bool {

	c, err := p.Container(container)

	if err != nil {
		return false
	}

	p.mutex.Lock()

	defer p.mutex.Unlock()

	for _, card := range c {
		if card.ID == cardID {
			return true
		}
	}

	return false

}

// GetCard returns a pointer to a Card by its ID and container
func (p *Player) GetCard(id string, container string) (*Card, error) {

	c, err := p.Container(container)

	if err != nil {
		return nil, err
	}

	p.mutex.Lock()

	defer p.mutex.Unlock()

	for _, card := range c {
		if card.ID == id {
			return card, nil
		}
	}

	return nil, errors.New("Card was not found")

}

// MoveCard tries to move a card from container a to container b
func (p *Player) MoveCard(cardID string, from string, to string, source string) (*Card, error) {
	c, err := p.GetCard(cardID, from)

	if err != nil {
		return nil, err
	}

	ctx := NewContext(p.match, &MoveCard{
		CardID: cardID,
		From:   from,
		To:     to,
		Source: source,
	})

	p.match.HandleFx(ctx)

	if ctx.Cancelled() {
		return c, nil
	}

	cFrom, err := p.ContainerRef(from)

	if err != nil {
		return nil, err
	}

	if !p.HasCard(from, cardID) {
		return nil, errors.New("Card is not in the specified container")
	}

	cTo, err := p.ContainerRef(to)

	if err != nil {
		return nil, err
	}

	p.mutex.Lock()

	temp := make([]*Card, 0)
	var ref *Card

	for _, card := range *cFrom {
		if card.ID != cardID {
			temp = append(temp, card)
		} else {
			ref = card
		}
	}

	*cFrom = temp

	temp2 := append(*cTo, ref)

	*cTo = temp2

	ref.Zone = to
	ref.Tapped = false

	if to == SHIELDZONE {
		p.ShieldCounter = p.ShieldCounter + 1
		p.ShieldMap[ref.ID] = p.ShieldCounter
	}

	p.mutex.Unlock()

	p.match.HandleFx(NewContext(p.match, &CardMoved{
		CardID:        ref.ID,
		From:          from,
		To:            to,
		Source:        source,
		MatchPlayerID: p.match.getPlayerMatchId(ref.Player),
	}))

	return ref, nil
}

// MoveCard tries to move a card from container a to the front of container b
func (p *Player) MoveCardToFront(cardID string, from string, to string, source string) (*Card, error) {

	c, err := p.GetCard(cardID, from)

	if err != nil {
		return nil, err
	}

	ctx := NewContext(p.match, &MoveCard{
		CardID: cardID,
		From:   from,
		To:     to,
		Source: source,
	})

	p.match.HandleFx(ctx)

	if ctx.Cancelled() {
		return c, nil
	}

	cFrom, err := p.ContainerRef(from)

	if err != nil {
		return nil, err
	}

	if !p.HasCard(from, cardID) {
		return nil, errors.New("Card is not in the specified container")
	}

	cTo, err := p.ContainerRef(to)

	if err != nil {
		return nil, err
	}

	p.mutex.Lock()

	temp := make([]*Card, 0)
	var ref *Card

	for _, card := range *cFrom {
		if card.ID != cardID {
			temp = append(temp, card)
		} else {
			ref = card
		}
	}

	*cFrom = temp

	temp2 := append([]*Card{ref}, *cTo...)

	*cTo = temp2

	ref.Zone = to
	ref.Tapped = false

	p.mutex.Unlock()

	p.match.HandleFx(NewContext(p.match, &CardMoved{
		CardID:        ref.ID,
		From:          from,
		To:            to,
		Source:        source,
		MatchPlayerID: p.match.getPlayerMatchId(ref.Player),
	}))

	return ref, nil

}

// ReorderCardsOnBottomDeck re-orders the given cards on the bottom of the deck
// in the order given by the orderedIDs parameter
// Returns a new []*Card slice with the cards ordered, or error
func (p *Player) ReorderCardsInDeck(cards []*Card, orderedIDs []string, onBottom bool) ([]*Card, error) {

	deckRef, err := p.ContainerRef(DECK)

	if err != nil {
		return nil, err
	}

	// Lock the mutex at the beginning and defer unlock to ensure thread safety
	// throughout the entire operation
	p.mutex.Lock()
	defer p.mutex.Unlock()

	// Check that all cards are in the deck while holding the lock
	// We can't use HasCard here because it would cause a deadlock (HasCard also tries to acquire the mutex)
	for _, card := range cards {
		found := false
		for _, deckCard := range p.deck {
			if deckCard.ID == card.ID {
				found = true
				break
			}
		}
		if !found {
			return nil, errors.New("Card is not in the specified container")
		}
	}

	for _, cardId := range orderedIDs {
		found := false
		for _, deckCard := range p.deck {
			if deckCard.ID == cardId {
				found = true
				break
			}
		}
		if !found {
			return nil, errors.New("Card is not in the specified container")
		}
	}

	// 1. Remove cards from deck
	temp := make([]*Card, 0)

	for _, deckCard := range *deckRef {
		remove := false

		for _, cardToRemove := range cards {
			if deckCard.ID == cardToRemove.ID {
				remove = true
				break
			}
		}

		if !remove {
			temp = append(temp, deckCard)
		}
	}

	*deckRef = temp

	if onBottom {
		// 2.1 Put them on the bottom of the deck, in the order
		//    specified by the card IDs in orderedIDs slice parameter
		for _, cardIDToAppend := range orderedIDs {
			var cardToAppend *Card

			// Find the card in the cards slice (since it's no longer in the deck)
			for _, card := range cards {
				if card.ID == cardIDToAppend {
					cardToAppend = card
					break
				}
			}

			if cardToAppend == nil {
				return nil, errors.New("Card not found in provided cards slice")
			}

			*deckRef = append(*deckRef, cardToAppend)
		}
	} else {
		// 2.2 Put them on the top of the deck, in the order
		//    specified by the card IDs in orderedIDs slice parameter
		for i := len(orderedIDs) - 1; i >= 0; i-- {
			var cardToPrepend *Card

			// Find the card in the cards slice (since it's no longer in the deck)
			for _, card := range cards {
				if card.ID == orderedIDs[i] {
					cardToPrepend = card
					break
				}
			}

			if cardToPrepend == nil {
				return nil, errors.New("Card not found in provided cards slice")
			}

			*deckRef = append([]*Card{cardToPrepend}, *deckRef...)
		}
	}

	return *deckRef, nil

}

// TapCard taps card as an effect controlled by p, and reports whether the tap
// happened. Every place in the codebase that taps a card must go through
// here so that a "can't be tapped by opponent" condition is honored no
// matter which effect is doing the tapping. When p is the card's own
// controller, or when p is tapping it as a cost or consequence of battling,
// the tap always succeeds: the condition only ever blocks an opponent's
// effect from choosing to tap the card.
func (p *Player) TapCard(card *Card) bool {

	if p != card.Player && card.HasCondition(cnd.CantBeTappedByOpp) {
		return false
	}

	card.Tapped = true

	return true

}

// CanPlayCard returns true or false based on if the specified card can be played with the specified mana
func (p *Player) CanPlayCard(card *Card, mana []*Card) bool {

	untappedMana := make([]*Card, 0)
	for _, card := range mana {
		if !card.Tapped {
			untappedMana = append(untappedMana, card)
		}
	}

	manaCost := card.EffectiveManaCost()

	if manaCost > len(untappedMana) {
		return false
	}

	// Every civilization the card requires must be covered by its own,
	// distinct mana card: when tapped for mana, a multicolored card is used as
	// only one of its civilizations, never several at once, so it can satisfy
	// at most one requirement no matter how many civilizations it has.
	if !canFulfillManaRequirement(card.ManaRequirement, untappedMana) {
		return false
	}

	return len(card.ManaRequirement) > 0

}

// canFulfillManaRequirement reports whether each required civilization can be
// assigned its own mana card, i.e. whether a perfect matching exists from
// requirements to distinct cards that have that civilization. Kuhn's
// algorithm is used rather than a plain existence check so a multicolored
// mana card already claimed by one requirement cannot also cover another.
func canFulfillManaRequirement(requirements []string, mana []*Card) bool {

	assignedRequirement := make([]int, len(mana))
	for i := range assignedRequirement {
		assignedRequirement[i] = -1
	}

	var tryAssign func(reqIdx int, visited []bool) bool
	tryAssign = func(reqIdx int, visited []bool) bool {
		for i, manaCard := range mana {
			if visited[i] || !manaCard.HasCiv(requirements[reqIdx]) {
				continue
			}

			visited[i] = true

			if assignedRequirement[i] == -1 || tryAssign(assignedRequirement[i], visited) {
				assignedRequirement[i] = reqIdx
				return true
			}
		}

		return false
	}

	for reqIdx := range requirements {
		if !tryAssign(reqIdx, make([]bool, len(mana))) {
			return false
		}
	}

	return true
}

// Denormalized returns a server.PlayerState
func (p *Player) Denormalized() *server.PlayerState {

	p.mutex.Lock()

	shieldMap := make(map[string]int, len(p.ShieldMap))
	for k, v := range p.ShieldMap {
		shieldMap[k] = v
	}
	battlezoneSnapshot := append([]*Card(nil), p.battlezone...)

	state := &server.PlayerState{
		Eliminated: p.IsEliminated(),
		Deck:       len(p.deck),
		HandCount:  len(p.hand),
		Hand:       denormalizeCards(p.hand, false),
		Shieldzone: denormalizeShields(p.shieldzone),
		ShieldMap:  shieldMap,
		Manazone:   denormalizeCards(p.manazone, false),
		Graveyard:  denormalizeCards(p.graveyard, false),
		Battlezone: denormalizeCards(battlezoneSnapshot, false),
	}

	p.mutex.Unlock()

	if p.match != nil && len(battlezoneSnapshot) > 0 {
		for i, card := range battlezoneSnapshot {
			if i >= len(state.Battlezone) || card == nil {
				continue
			}
			if card.HasCondition(cnd.Creature) || card.Power > 0 || len(card.Family) > 0 {
				state.Battlezone[i].HasPower = true
				state.Battlezone[i].BasePower = card.Power
				state.Battlezone[i].CurrentPower = p.match.GetPower(card, false)
				state.Battlezone[i].AttackingPower = p.match.GetPower(card, true)
			}
		}
	}

	return state

}

// denormalizeCards takes an array of *Card and returns an array of server.CardState
// if partial is true, the cards' name and image will not be included
func denormalizeCards(cards []*Card, partial bool) []server.CardState {

	arr := make([]server.CardState, 0)

	for _, card := range cards {

		var flags CardFlags

		mana, err := card.Player.Container(MANAZONE)

		if err == nil && card.Player.CanPlayCard(card, mana) {
			flags |= PlayableFlag
		}

		if card.Tapped {
			flags |= TappedFlag
		}

		if card.HasCondition(cnd.TapAbility) {
			flags |= TapAbilityFlag
		}

		civs := append([]string(nil), card.Civs...)
		cs := server.CardState{
			CardID:  card.ID,
			ImageID: card.ImageID,
			Name:    card.Name,
			Civ:     card.PrimaryCiv(),
			Civs:    civs,
			Flags:   uint8(flags),
		}

		if partial && !card.ShieldFaceUp {
			cs.ImageID = "backside"
			cs.Name = ""
			cs.Civ = "water" // blue highlight color when selected in actions
			cs.Civs = nil

			var f CardFlags
			cs.Flags = uint8(f)
		}

		arr = append(arr, cs)
	}

	return arr

}

// denormalizeShields takes an array of *Card and returns an array of server.ShieldState
func denormalizeShields(cards []*Card) []server.ShieldState {

	arr := make([]server.ShieldState, 0)

	for _, card := range cards {

		var flags CardFlags

		ss := server.ShieldState{
			CardID: card.ID,
		}

		if card.ShieldFaceUp {
			flags |= ShieldFaceUpFlag
			ss.ImageID = card.ImageID
		}

		ss.Flags = uint8(flags)

		arr = append(arr, ss)
	}

	return arr

}

// Username returns the username of the player
func (p *Player) Username() string {
	if p == nil || p.match == nil {
		return ""
	}
	if ref := p.match.PlayerRef(p); ref != nil {
		return ref.Username
	}
	return ""
}

// IsEliminated reports whether this player has been knocked out of the match.
func (p *Player) IsEliminated() bool {
	return p != nil && p.eliminated.Load()
}

// Eliminate marks the player as eliminated and closes their action channel so
// any blocked prompt unwinds cleanly. Returns true if this call eliminated them.
func (p *Player) Eliminate() bool {
	if p == nil || p.eliminated.Swap(true) {
		return false
	}
	p.Dispose()
	return true
}

// matchDisposed aborts the effect in progress when the match is disposed while
// it is waiting for a player. It is not an error: it is how an effect stops when
// the game it belongs to no longer exists. The match event loop recovers it.
type matchDisposed struct{}

// playerEliminated aborts an effect prompt when the prompted player is eliminated
// (for example, by resigning in a 2v2 match while their teammate continues).
type playerEliminated struct{}

// IsMatchDisposed reports whether a recovered value is the abort raised by
// NextAction when the match was disposed while a prompt was open. Any recover
// that can sit between a prompt and the match event loop must let it through, or
// re-raise it, rather than reporting it as a failure.
func IsMatchDisposed(recovered any) bool {
	_, ok := recovered.(matchDisposed)
	return ok
}

// IsPlayerEliminated reports whether a recovered value is the abort raised by
// NextAction when the prompted player was eliminated while a prompt was open.
func IsPlayerEliminated(recovered any) bool {
	_, ok := recovered.(playerEliminated)
	return ok
}

// NextAction blocks until the player answers the prompt that is currently open
// for them.
//
// It does not return if the match is disposed while it waits. Disposal closes the
// action channel, and a receive from a closed channel yields the zero
// PlayerAction immediately and forever, so there is no answer to report and no
// honest value to return: a returned zero value is indistinguishable from the
// player declining, and callers would go on to resolve an effect for a game that
// no longer exists. Instead it aborts the effect in progress, which unwinds to
// the match event loop and stops every enclosing prompt, loop, and card handler
// on the way.
//
// Always read player answers through this method rather than receiving from
// Player.Action directly.
func (p *Player) NextAction() PlayerAction {

	// The match may already have been disposed before the prompt was opened, in
	// which case there is nobody left to answer it.
	if p.match.IsClosed() {
		panic(matchDisposed{})
	}
	if p.IsEliminated() {
		panic(playerEliminated{})
	}

	var action PlayerAction
	var ok bool
	if p.match != nil && p.match.arenaRules {
		for {
			if p.match.IsClosed() {
				panic(matchDisposed{})
			}
			if p.IsEliminated() {
				panic(playerEliminated{})
			}

			p.match.clockMu.Lock()
			paused := p.match.decisionPaused
			deadline := p.match.decisionDeadline
			active := p.match.decisionActive && p.match.decisionPlayer == p
			p.match.clockMu.Unlock()

			if !active {
				select {
				case action, ok = <-p.Action:
					break
				case <-p.match.eventloop.exit:
					panic(matchDisposed{})
				}
				break
			}

			if paused || deadline <= 0 || p.match.disableDecisionTimeout {
				select {
				case action, ok = <-p.Action:
				case <-p.match.decisionWake:
					continue
				case <-p.match.eventloop.exit:
					panic(matchDisposed{})
				}
				break
			}

			remaining := time.Until(time.UnixMilli(deadline))
			if remaining <= 0 {
				action, ok = timeoutAction(p.pendingAction()), true
				break
			}
			timer := time.NewTimer(remaining)
			woke := false
			select {
			case action, ok = <-p.Action:
			case <-timer.C:
				p.match.clockMu.Lock()
				stillPaused := p.match.decisionPaused
				curDeadline := p.match.decisionDeadline
				p.match.clockMu.Unlock()
				if stillPaused || (curDeadline > 0 && time.Now().UnixMilli() < curDeadline) {
					woke = true
				} else {
					action, ok = timeoutAction(p.pendingAction()), true
				}
			case <-p.match.decisionWake:
				woke = true
			case <-p.match.eventloop.exit:
				timer.Stop()
				panic(matchDisposed{})
			}
			timer.Stop()
			if woke {
				continue
			}
			break
		}
	} else if p.match != nil {
		if deadline := p.match.turnDeadline.Load(); deadline > 0 {
			remaining := time.Until(time.UnixMilli(deadline))
			if remaining > 0 {
				timer := time.NewTimer(remaining)
				select {
				case action, ok = <-p.Action:
				case <-timer.C:
					action, ok = timeoutAction(p.pendingAction()), true
				}
				timer.Stop()
			} else {
				action, ok = timeoutAction(p.pendingAction()), true
			}
			if p.match.turnExpired() && ok {
				action = timeoutAction(p.pendingAction())
			}
		} else {
			action, ok = <-p.Action
		}
	} else {
		action, ok = <-p.Action
	}

	if p.match.IsClosed() {
		panic(matchDisposed{})
	}
	if !ok || p.IsEliminated() {
		panic(playerEliminated{})
	}

	return action

}

// Dispose clears out references in the player object
func (p *Player) Dispose() {
	p.disposeOnce.Do(func() {
		p.actionMu.Lock()
		defer p.actionMu.Unlock()
		p.actionClosed = true
		close(p.Action)
	})
}

// Open/close/submit are serialized per seat. No socket goroutine may queue an
// answer for a player without an open prompt, or block on an unread answer.
func (p *Player) openAction(data interface{}) uint64 {
	p.actionMu.Lock()
	defer p.actionMu.Unlock()
	if p.actionClosed || p.IsEliminated() {
		return 0
	}
	select {
	case <-p.Action:
	default:
	}
	p.promptID++
	switch msg := data.(type) {
	case *server.ActionMessage:
		msg.PromptID = p.promptID
	case *server.MultipartActionMessage:
		msg.PromptID = p.promptID
	case *server.ShowCardsMessage:
		msg.PromptID = p.promptID
	}
	p.ActionState = PlayerActionState{resolved: false, data: data}
	return p.promptID
}

func (p *Player) setWait(message string) {
	p.actionMu.Lock()
	p.pendingWait = message
	p.actionMu.Unlock()
}

func (p *Player) getWait() string {
	p.actionMu.Lock()
	defer p.actionMu.Unlock()
	return p.pendingWait
}

func (p *Player) closeAction() {
	p.actionMu.Lock()
	defer p.actionMu.Unlock()
	p.ActionState.resolved = true
	if !p.actionClosed {
		select {
		case <-p.Action:
		default:
		}
	}
}

func (p *Player) pendingAction() interface{} {
	p.actionMu.Lock()
	defer p.actionMu.Unlock()
	if p.actionClosed || p.ActionState.resolved {
		return nil
	}
	return p.ActionState.data
}

func (p *Player) submitAction(action PlayerAction) bool {
	p.actionMu.Lock()
	defer p.actionMu.Unlock()
	if p.actionClosed || p.ActionState.resolved || (action.PromptID != 0 && action.PromptID != p.promptID) {
		return false
	}
	select {
	case p.Action <- action:
		return true
	default:
		return false
	}
}
