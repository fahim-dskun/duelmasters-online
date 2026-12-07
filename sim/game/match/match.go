package match

import (
	"duel-masters/game/cnd"
	"duel-masters/internal"
	"duel-masters/server"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sirupsen/logrus"
)

// Team represents a team of two players in a 2v2 match.
type Team struct {
	Players [2]*PlayerReference
}

// SeatConfig is ordered as team A seat 1, team A seat 2,
// team B seat 1, team B seat 2. Decks are private server-side data.
type SeatConfig struct {
	UID           string   `json:"userId"`
	AccountID     string   `json:"accountId,omitempty"`
	Username      string   `json:"username"`
	Avatar        string   `json:"avatar,omitempty"`
	Deck          []string `json:"deck"`
	DeckName      string   `json:"deckName,omitempty"`
	IsBot         bool     `json:"isBot,omitempty"`
	BotDifficulty string   `json:"botDifficulty,omitempty"`
}

type Match struct {
	ID         string        `json:"id"`
	MatchName  string        `json:"name"`
	FormatID   string        `json:"-"`
	FormatName string        `json:"-"`
	HostID     string        `json:"-"`
	HostDeck   []string      `json:"-"`
	GuestID    string        `json:"-"`
	GuestDeck  []string      `json:"-"`
	Teams      [2]Team       `json:"-"`
	Seats      [4]SeatConfig `json:"-"`
	TeamDuel   bool          `json:"teamDuel"`
	// Kept for compatibility with the existing 1v1 card/scenario tests.
	Player1 *PlayerReference `json:"-"`
	Player2 *PlayerReference `json:"-"`

	spectators           internal.ConcurrentDictionary[Spectator] `json:"-"`
	SpectatorRevealHands bool                                     `json:"-"`
	persistentEffects    map[int]PersistentEffect
	turnMu               sync.RWMutex
	Turn                 byte `json:"-"`
	Started              bool `json:"started"`
	Visible              bool `json:"visible"`
	Step                 interface{}

	arenaRules           bool
	opening              *openingState
	clockMu              sync.Mutex
	turnPreset           string
	turnDuration         time.Duration
	turnRemainingMs      int64
	turnPaused           bool
	turnDeadline         atomic.Int64
	turnGeneration       atomic.Uint64
	turnTimer            *time.Timer
	decisionActive       bool
	decisionPlayer       *Player
	decisionPromptID     uint64
	decisionDeadline     int64
	decisionRemainingMs  int64
	decisionPaused       bool
	decisionWake         chan struct{}
	disconnectPauseCount int
	botThinkingSeat      byte
	botThinkingName      string

	botDelayMinMs          int
	botDelayMaxMs          int
	botSeed                int64
	allowBotOnly           bool
	isTutorial             bool
	disableDecisionTimeout bool
	skipOpening            bool
	scriptedOpenings       [4]*ScriptedOpening
	revokedSpectators      map[string]bool
	botViewsMu             sync.RWMutex
	cachedBotViews         [5]*BotMatchView

	chatMu       sync.Mutex
	chatHistory  []server.ChatMessage
	finishMu     sync.Mutex
	finishOnce   sync.Once
	onMatchEnded func(matchID string)

	StartingPlayerID    string
	PlayerSelectingToss string
	TossPrediction      int
	TossOutcome         int

	Matchmaking bool
	created     int64
	// ending and closed are read by the match event loop and written by socket
	// goroutines when a player disconnects, so they must be race free.
	ending      atomic.Bool
	closed      atomic.Bool
	isFirstTurn bool
	startedAt   int64
	turnsPlayed atomic.Int64
	// Combat scope is installed only for a sequential attack, and always restored.
	combat atomic.Pointer[combatPair]

	// Joining and disconnecting must work even when the main event loop waits
	// on a card choice; never hold joinMu while resolving game effects.
	joinMu    sync.Mutex
	elimMu    sync.Mutex
	eventloop *EventLoop
	system    *MatchSystem

	hostUsername  string
	guestUsername string
}

// Name just returns "match", obligatory for a hub
func (m *Match) Name() string {
	return "match"
}

// IsClosed returns true once the match has been disposed. Effects that wait for
// a player's response use it to abandon their prompt instead of asking a player
// that can no longer answer.
func (m *Match) IsClosed() bool {
	return m != nil && m.closed.Load()
}

// IsEnding returns true once the match has started ending or has been disposed.
func (m *Match) IsEnding() bool {
	return m != nil && (m.ending.Load() || m.closed.Load())
}

// EventLoopStopped reports whether the match's event loop goroutine has exited.
// A disposed match whose loop is still running is stuck in, or spinning on, an
// event that never finished.
func (m *Match) EventLoopStopped() bool {
	return m != nil && !m.eventloop.isRunning()
}

// Dispose closes the match, disconnects the clients and removes all references to it
func (m *Match) Dispose() {

	if m.closed.Swap(true) {
		return
	}

	// Stop the event loop from resolving anything further. Disposing the players
	// below closes their action channels, which releases the event loop from any
	// prompt it is currently waiting on, and it must unwind without resolving
	// more of the game.
	m.ending.Store(true)
	m.stopAllTimers()
	m.notifyMatchEnded()

	logrus.Debugf("Disposing match %s", m.ID)

	defer func() {
		if r := recover(); r != nil {
			logrus.Warningf("Recovered from disposing a match. %v", r)
			debug.PrintStack()
		}
	}()

	m.eventloop.stop()

	for _, spectator := range m.spectators.Iter() {
		if spectator.Socket == nil {
			continue
		}
		spectator.Socket.Close()
		spectator.Socket = nil
	}

	// Dispose every participant exactly once. Older test scenarios construct
	// Player1 and Player2 directly instead of populating the Teams array.
	for _, participant := range m.allPlayers() {
		participant.Dispose()
	}

	if m.system != nil {
		m.system.Matches.Remove(m.ID)
	}

	logrus.Debugf("Closed match with id %s", m.ID)

}

// HasStarted is safe for match-list tickers and socket goroutines.
func (m *Match) HasStarted() bool {
	m.joinMu.Lock()
	defer m.joinMu.Unlock()
	return m.Started
}

// IsPlayerTurn returns a boolean based on if it is the specified player's turn
func (m *Match) currentTurn() byte {
	m.turnMu.RLock()
	turn := m.Turn
	m.turnMu.RUnlock()
	return turn
}

func (m *Match) IsPlayerTurn(p *Player) bool {
	return m.currentTurn() == p.Turn
}

// allPlayers returns participants in team/seat order. Legacy scenarios may
// construct their old Player1/Player2 fields directly.
func (m *Match) allPlayers() []*PlayerReference {
	players := make([]*PlayerReference, 0, 4)
	for team := range m.Teams {
		for _, p := range m.Teams[team].Players {
			if p != nil {
				players = append(players, p)
			}
		}
	}
	if len(players) == 0 {
		if m.Player1 != nil {
			players = append(players, m.Player1)
		}
		if m.Player2 != nil && m.Player2 != m.Player1 {
			players = append(players, m.Player2)
		}
	}
	return players
}

func (m *Match) allPlayersReady() bool {
	expected := 2
	if m.TeamDuel {
		expected = 4
	}
	players := m.allPlayers()
	if len(players) != expected {
		return false
	}
	for _, p := range players {
		if p.Player == nil || !p.Player.Ready {
			return false
		}
	}
	return true
}

func (m *Match) CurrentPlayer() *PlayerReference {
	turn := m.currentTurn()
	for _, p := range m.allPlayers() {
		if p.Player != nil && p.Player.Turn == turn {
			return p
		}
	}
	return nil
}

func (m *Match) PlayerForSocket(s *server.Socket) (*PlayerReference, error) {
	if s == nil {
		return nil, errors.New("nil socket")
	}
	for _, p := range m.allPlayers() {
		if p.Socket == s {
			return p, nil
		}
	}
	return nil, errors.New("socket does not own a seat in this match")
}

func (m *Match) PlayerRef(player *Player) *PlayerReference {
	for _, p := range m.allPlayers() {
		if p.Player == player {
			return p
		}
	}
	return nil
}

func (m *Match) PlayerByMatchID(id byte) *Player {
	for _, p := range m.allPlayers() {
		if p.Player != nil && p.Player.Turn == id {
			return p.Player
		}
	}
	return nil
}

func (m *Match) GetPlayerMatchID(p *Player) byte { return m.getPlayerMatchId(p) }

// Participants exposes active (non-eliminated) players for cross-seat effects
// without leaking socket data.
func (m *Match) Participants() []*Player {
	result := make([]*Player, 0, 4)
	for _, ref := range m.allPlayers() {
		if ref.Player != nil && !ref.Player.IsEliminated() {
			result = append(result, ref.Player)
		}
	}
	return result
}

func (m *Match) teamForPlayer(player *Player) int {
	for team := range m.Teams {
		for _, p := range m.Teams[team].Players {
			if p != nil && p.Player == player {
				return team
			}
		}
	}
	if m.Player1 != nil && m.Player1.Player == player {
		return 0
	}
	if m.Player2 != nil && m.Player2.Player == player {
		return 1
	}
	return -1
}

func (m *Match) teammate(p *Player) *PlayerReference {
	if !m.TeamDuel {
		return nil
	}
	team := m.teamForPlayer(p)
	if team < 0 {
		return nil
	}
	for _, member := range m.Teams[team].Players {
		if member != nil && member.Player != p {
			return member
		}
	}
	return nil
}

// PairedOpponent is the stable default for non-combat effects and board layout.
func (m *Match) PairedOpponent(p *Player) *Player {
	if !m.TeamDuel {
		if m.Player1 != nil && m.Player1.Player == p && m.Player2 != nil {
			return m.Player2.Player
		}
		if m.Player2 != nil && m.Player2.Player == p && m.Player1 != nil {
			return m.Player1.Player
		}
	}
	for team := range m.Teams {
		for seat, ref := range m.Teams[team].Players {
			if ref != nil && ref.Player == p {
				other := m.Teams[1-team].Players[seat]
				if other != nil {
					return other.Player
				}
				return nil
			}
		}
	}
	return nil
}

// The turn sequence alternates teams, then seats: A1, B1, A2, B2.
func (m *Match) turnOrder() []byte {
	if m.TeamDuel {
		return []byte{1, 3, 2, 4}
	}
	return []byte{1, 2}
}

func (m *Match) nextTurn() byte {
	order := m.turnOrder()
	if m.turnsPlayed.Load() == 0 {
		for _, p := range m.allPlayers() {
			if p.UID == m.StartingPlayerID && p.Player != nil && !p.Player.IsEliminated() {
				return p.Player.Turn
			}
		}
		for _, id := range order {
			if p := m.PlayerByMatchID(id); p != nil && !p.IsEliminated() {
				return id
			}
		}
		return order[0]
	}
	for i, id := range order {
		if m.Turn == id {
			for step := 1; step <= len(order); step++ {
				candidate := order[(i+step)%len(order)]
				if p := m.PlayerByMatchID(candidate); p != nil && !p.IsEliminated() {
					return candidate
				}
			}
		}
	}
	return order[0]
}

// GetPower returns the power of a given card after applying conditions
func (m *Match) GetPower(card *Card, isAttacking bool) int {

	power := card.Power

	for _, condition := range card.Conditions() {

		switch condition.ID {

		case cnd.PowerAmplifier:
			{
				if val, ok := condition.Val.(int); ok {
					power += val
				}
			}

		case cnd.PowerAttacker:
			{
				if !isAttacking {
					continue
				}

				if val, ok := condition.Val.(int); ok {
					power += val
				}
			}

		}

	}

	power += card.PowerModifier(m, isAttacking)

	e := &GetPowerEvent{
		Card:      card,
		Attacking: isAttacking,
		Power:     power,
	}
	m.HandleFx(NewContext(m, e))

	return e.Power

}

// BattleEventCard returns public metadata for a card participating in a battle event.
func BattleEventCard(card *Card) *server.BattleEventCard {
	if card == nil {
		return nil
	}
	return &server.BattleEventCard{
		CardID: card.ID,
		UID:    card.ImageID,
		Name:   card.Name,
		Civ:    card.PrimaryCiv(),
		Civs:   append([]string(nil), card.Civs...),
	}
}

// EmitBattleEvent broadcasts a confirmed gameplay event to all participants and spectators.
func (m *Match) EmitBattleEvent(event server.BattleEventMessage) {
	if m == nil || m.IsClosed() {
		return
	}
	event.Header = "battle_event"
	m.Broadcast(event)
}

// CastSpell Fires a SpellCast event
func (m *Match) CastSpell(card *Card, fromShield bool) {

	m.EmitBattleEvent(server.BattleEventMessage{
		Kind:   "spell_cast",
		Player: card.Player.Username(),
		Seat:   m.getPlayerMatchId(card.Player),
		Card:   BattleEventCard(card),
	})

	m.HandleFx(NewContext(m, &SpellCast{
		CardID:        card.ID,
		FromShield:    fromShield,
		MatchPlayerID: m.getPlayerMatchId(card.Player),
	}))

	m.BroadcastState()

}

// IDs match each player's turn slot (1..4 in 2v2; 1..2 in 1v1).
func (m *Match) getPlayerMatchId(player *Player) byte {
	if player == nil || m.PlayerRef(player) == nil {
		return 0
	}
	return player.Turn
}

// Battle handles a battle between two creatures
func (m *Match) Battle(attacker *Card, defender *Card, blocked bool, fromAttackPlayer bool) {

	attackerPower := m.GetPower(attacker, true)
	defenderPower := m.GetPower(defender, false)

	if blocked {
		m.EmitBattleEvent(server.BattleEventMessage{
			Kind:         "attack_blocked",
			Player:       defender.Player.Username(),
			Seat:         m.getPlayerMatchId(defender.Player),
			TargetPlayer: attacker.Player.Username(),
			TargetSeat:   m.getPlayerMatchId(attacker.Player),
			Card:         BattleEventCard(defender),
			TargetCard:   BattleEventCard(attacker),
			Blocked:      true,
		})
	}

	m.EmitBattleEvent(server.BattleEventMessage{
		Kind:         "combat",
		Player:       attacker.Player.Username(),
		Seat:         m.getPlayerMatchId(attacker.Player),
		TargetPlayer: defender.Player.Username(),
		TargetSeat:   m.getPlayerMatchId(defender.Player),
		Card:         BattleEventCard(attacker),
		TargetCard:   BattleEventCard(defender),
		Blocked:      blocked,
	})

	m.HandleFx(NewContext(m, &Battle{Attacker: attacker, AttackerPower: attackerPower, Defender: defender, DefenderPower: defenderPower, Blocked: blocked, FromAttackPlayer: fromAttackPlayer}))

	m.BroadcastState()

}

// Destroy sends the given card to its players graveyard
func (m *Match) Destroy(card *Card, source *Card, context CreatureDestroyedContext) {

	if card.Zone != BATTLEZONE {
		return
	}
	m.ReportActionInChat(card.Player, fmt.Sprintf("%s (%v) was destroyed by %s", card.Name, m.GetPower(card, false), source.Name))
	m.HandleFx(NewContext(m, &CreatureDestroyed{Card: card, Source: source, Context: context}))

}

// MoveCard moves a card and sends a chat message about what source moved it
func (m *Match) MoveCard(card *Card, destination string, source *Card) {

	_, err := card.Player.MoveCard(card.ID, card.Zone, destination, source.ID)

	if err != nil {
		return
	}

	m.ReportActionInChat(card.Player, fmt.Sprintf("%s was moved to %s %s by %s", card.Name, card.Player.Username(), destination, source.Name))

}

// MoveCardToFront moves a card and sends a chat message about what source moved it
func (m *Match) MoveCardToFront(card *Card, destination string, source *Card) {

	_, err := card.Player.MoveCardToFront(card.ID, card.Zone, destination, source.ID)

	if err != nil {
		return
	}

	m.ReportActionInChat(card.Player, fmt.Sprintf("%s was moved to %s's %s by %s", card.Name, card.Player.Username(), destination, source.Name))

}

// BreakShields breaks the given shields and handles shieldtriggers
func (m *Match) BreakShields(attemptedShields []*Card, source *Card) {

	if len(attemptedShields) < 1 {
		return
	}

	event := &BreakShieldEvent{
		Cards:  attemptedShields,
		Source: source,
	}
	ctx := NewContext(m, event)
	m.HandleFx(ctx)
	if ctx.cancel {
		return
	}
	shields := event.Cards
	if len(shields) == 0 || m.IsEnding() {
		return
	}

	counts := make(map[*Player]int)
	for _, shield := range shields {
		if shield != nil && shield.Zone == SHIELDZONE {
			counts[shield.Player]++
		}
	}
	for _, player := range m.Participants() {
		if count := counts[player]; count > 0 {
			m.ReportActionInChat(player, fmt.Sprintf("%d of %s's shields were broken", count, player.Username()))
		}
	}

	var shieldTriggers []*Card
	brokenByPlayer := make(map[*Player][]string)
	var brokenOwners []*Player

	for _, shield := range shields {
		if shield == nil || m.IsEnding() {
			continue
		}

		card, err := shield.Player.MoveCard(shield.ID, SHIELDZONE, HAND, source.ID)

		if err != nil || card.Zone != HAND {
			continue
		}

		if _, ok := brokenByPlayer[shield.Player]; !ok {
			brokenOwners = append(brokenOwners, shield.Player)
		}
		brokenByPlayer[shield.Player] = append(brokenByPlayer[shield.Player], card.ID)

		m.HandleFx(NewContext(m, &BrokenShieldEvent{CardID: card.ID, Source: source.ID}))

		// Handle shield triggers
		if card.HasCondition(cnd.ShieldTrigger) {
			shieldTriggers = append(shieldTriggers, card)
		}

	}

	var sourcePlayer string
	var sourceSeat byte
	if source != nil && source.Player != nil {
		sourcePlayer = source.Player.Username()
		sourceSeat = m.getPlayerMatchId(source.Player)
	}
	for _, owner := range brokenOwners {
		ids := brokenByPlayer[owner]
		if len(ids) > 0 {
			m.EmitBattleEvent(server.BattleEventMessage{
				Kind:         "shield_break",
				Player:       owner.Username(),
				Seat:         m.getPlayerMatchId(owner),
				TargetPlayer: sourcePlayer,
				TargetSeat:   sourceSeat,
				Count:        len(ids),
				CardIDs:      ids,
			})
		}
	}

	m.ResolveShieldTriggers(shieldTriggers, source)

}

// ResolveShieldTriggers offers the given cards, which must already be in their
// owner's hand, to be played for free one at a time.
//
// Breaking shields goes through BreakShields, which calls this once the shields
// have moved. Effects that put shields into a hand without breaking them and
// still allow their shield triggers call this directly, so that no shield break
// event is dispatched on their behalf.
func (m *Match) ResolveShieldTriggers(shieldTriggers []*Card, source *Card) {
	// A global effect may expose shields from several seats. Each owner gets a
	// separate private action and declining does not cancel another owner's turn.
	groups := make(map[*Player][]*Card)
	var owners []*Player
	for _, card := range shieldTriggers {
		if card == nil || card.Zone != HAND {
			continue
		}
		if _, ok := groups[card.Player]; !ok {
			owners = append(owners, card.Player)
		}
		groups[card.Player] = append(groups[card.Player], card)
	}
	for _, owner := range owners {
		if m.IsEnding() {
			return
		}
		m.resolveOwnedShieldTriggers(groups[owner], source, owner)
	}
}

func (m *Match) resolveOwnedShieldTriggers(shieldTriggers []*Card, source *Card, owner *Player) {

	for len(shieldTriggers) > 0 && !m.IsEnding() {
		if owner == nil || owner.IsEliminated() {
			return
		}

		// we broadcast state here as it's needed to move the cards to the hand and
		// after each used shieldtrigger
		m.BroadcastState()

		event := &ShieldTriggerEvent{
			Cards:  shieldTriggers,
			Source: source.ID,
		}
		ctx := NewContext(m, event)
		m.HandleFx(ctx)

		playableShieldTriggers := make([]*Card, 0, len(event.Cards))
		for _, trigger := range event.Cards {
			if trigger.Player == owner && trigger.Zone == HAND {
				playableShieldTriggers = append(playableShieldTriggers, trigger)
			}
		}

		if ctx.Cancelled() || len(playableShieldTriggers) == 0 || owner.IsEliminated() {
			return
		}

		var keepGoing bool
		shieldTriggers, keepGoing = m.promptOneShieldTrigger(owner, shieldTriggers, playableShieldTriggers, event.UnplayableCards, source)
		if !keepGoing {
			return
		}
	}

}

func (m *Match) promptOneShieldTrigger(
	player *Player,
	shieldTriggers []*Card,
	playableShieldTriggers []*Card,
	unplayableCards []*Card,
	source *Card,
) ([]*Card, bool) {
	opponent := m.Opponent(player)

	m.Wait(opponent, "Waiting for your opponent to make an action")
	defer m.EndWait(opponent)

	m.NewActionFullList(
		player,
		playableShieldTriggers,
		1,
		1,
		"Shield trigger! If those cards are playable you can do so for free one at a time.",
		true,
		unplayableCards,
	)
	defer m.CloseAction(player)

	for {
		action := player.NextAction()

		if action.Cancel {
			return shieldTriggers, false
		}

		if len(action.Cards) != 1 {
			m.DefaultActionWarning(player)
			continue
		}

		var card *Card
		for _, shieldTrigger := range playableShieldTriggers {
			if shieldTrigger.ID == action.Cards[0] {
				card = shieldTrigger
			}
		}

		if card == nil || card.Zone != HAND {
			m.DefaultActionWarning(player)
			continue
		}

		if card.HasCondition(cnd.Spell) {
			m.CastSpell(card, true)
		} else {
			card.Player.MoveCard(card.ID, HAND, BATTLEZONE, "shield_trigger")
		}

		// Eliminate all shield triggers from that list that are not in hand anymore for any reason.
		// We need to also make sure to specifically eliminate the played card, for the cases where the card
		// can return itself to the hand. e.g. a card with bounce that can bounce itself back to hand.
		var stillValidShieldtriggers []*Card
		for _, shieldTrigger := range shieldTriggers {
			if shieldTrigger.Zone == HAND && shieldTrigger != card {
				stillValidShieldtriggers = append(stillValidShieldtriggers, shieldTrigger)
			}
		}

		m.HandleFx(NewContext(m, &ShieldTriggerPlayedEvent{
			Card:   card,
			Source: source.ID,
		}))

		return stillValidShieldtriggers, true
	}
}

func (m *Match) activeTeamPlayer(team int) *Player {
	if team >= 0 && team < len(m.Teams) {
		for _, ref := range m.Teams[team].Players {
			if ref != nil && ref.Player != nil && !ref.Player.IsEliminated() {
				return ref.Player
			}
		}
		for _, ref := range m.Teams[team].Players {
			if ref != nil && ref.Player != nil {
				return ref.Player
			}
		}
	}
	return nil
}

func (m *Match) eliminateState(loser *Player) (alreadyEliminated bool, teamEliminated bool, winnerTeam int) {
	m.elimMu.Lock()
	defer m.elimMu.Unlock()
	if loser == nil || m.IsEnding() {
		return true, false, -1
	}
	if !m.TeamDuel {
		return false, true, 1 - m.teamForPlayer(loser)
	}
	if loser.IsEliminated() {
		return true, false, -1
	}
	loser.Eliminate()
	loserTeam := m.teamForPlayer(loser)
	if loserTeam < 0 {
		return false, true, -1
	}
	for _, member := range m.Teams[loserTeam].Players {
		if member != nil && member.Player != nil && !member.Player.IsEliminated() {
			return false, false, 1 - loserTeam
		}
	}
	return false, true, 1 - loserTeam
}

// EliminatePlayer marks a player as defeated. In 1v1 or when both teammates on
// a 2v2 side have been eliminated, it ends the match for the opposing team.
// When only one 2v2 teammate is knocked out, the match continues for the
// surviving players.
func (m *Match) EliminatePlayer(loser *Player, preferredWinner *Player, knockedOutMsg string, teamWinMsg string) {
	already, teamEliminated, winnerTeam := m.eliminateState(loser)
	if already || m.IsEnding() {
		return
	}

	if knockedOutMsg == "" {
		knockedOutMsg = fmt.Sprintf("%s was defeated!", loser.Username())
	}

	m.EmitBattleEvent(server.BattleEventMessage{
		Kind:   "player_defeated",
		Player: loser.Username(),
		Seat:   m.getPlayerMatchId(loser),
		Reason: knockedOutMsg,
	})

	if !teamEliminated {
		m.CloseAction(loser)
		m.ReportActionInChat(loser, knockedOutMsg)
		m.BroadcastState()
		return
	}

	winner := preferredWinner
	if winner == nil || m.teamForPlayer(winner) != winnerTeam || winner.IsEliminated() {
		if m.TeamDuel {
			winner = m.activeTeamPlayer(winnerTeam)
		} else {
			winner = m.PairedOpponent(loser)
		}
	}

	if teamWinMsg == "" || m.TeamDuel {
		if winner != nil {
			if m.TeamDuel {
				teamWinMsg = fmt.Sprintf("%s's team won the game!", winner.Username())
			} else {
				teamWinMsg = fmt.Sprintf("%s won the game!", winner.Username())
			}
		} else {
			teamWinMsg = knockedOutMsg
		}
	}

	m.End(winner, teamWinMsg)
}

func (m *Match) resignPlayer(p *PlayerReference) {
	if p == nil || p.Player == nil || m.IsEnding() {
		return
	}
	if !m.TeamDuel {
		p.Resigned = true
		opp := m.PairedOpponent(p.Player)
		if opp != nil {
			m.endMatchWithOutcome(opp, fmt.Sprintf("%s won by opponent resigning.", opp.Username()), "surrender", false)
		}
		return
	}
	p.Resigned = true
	already, teamEliminated, winnerTeam := m.eliminateState(p.Player)
	if already || m.IsEnding() {
		return
	}
	knockedOutMsg := fmt.Sprintf("%s forfeited and was eliminated!", p.Username)
	m.EmitBattleEvent(server.BattleEventMessage{
		Kind:   "player_defeated",
		Player: p.Username,
		Seat:   m.getPlayerMatchId(p.Player),
		Reason: knockedOutMsg,
	})
	if teamEliminated {
		winner := m.activeTeamPlayer(winnerTeam)
		winMsg := "Game over by forfeit."
		if winner != nil {
			winMsg = fmt.Sprintf("%s's team won by opponent resigning.", winner.Username())
		}
		m.endMatchWithOutcome(winner, winMsg, "surrender", false)
		return
	}
	if m.HasBots() && !m.allowBotOnly {
		m.checkAbandonmentWhenNoHumans()
		if m.IsEnding() {
			return
		}
	}
	m.eventloop.schedule(func() {
		if m.IsEnding() {
			return
		}
		m.CloseAction(p.Player)
		m.ReportActionInChat(p.Player, knockedOutMsg)
		if m.Turn == p.Player.Turn {
			m.BeginNewTurn()
		} else {
			m.BroadcastState()
		}
	}, SequentialEvent)
}

// SetOnMatchEnded registers a callback invoked once when the match ends or is disposed.
func (m *Match) SetOnMatchEnded(fn func(matchID string)) {
	m.finishMu.Lock()
	m.onMatchEnded = fn
	m.finishMu.Unlock()
}

func (m *Match) notifyMatchEnded() {
	m.finishOnce.Do(func() {
		m.finishMu.Lock()
		cb := m.onMatchEnded
		m.finishMu.Unlock()
		if cb != nil {
			cb(m.ID)
		}
	})
}

// End ends the match
func (m *Match) End(winner *Player, winnerStr string) {
	m.endMatch(winner, winnerStr, false)
}

func (m *Match) endMatch(winner *Player, winnerStr string, wonByDisconnect bool) {
	m.endMatchWithOutcome(winner, winnerStr, "", wonByDisconnect)
}

func (m *Match) endMatchWithOutcome(winner *Player, winnerStr string, outcomeType string, wonByDisconnect bool) {

	logrus.Debugf("Attempting to end match %s", m.ID)

	if m.ending.Swap(true) {
		logrus.Debugf("Cannot end match, %s is already ending", m.ID)
		return
	}

	m.stopAllTimers()
	m.notifyMatchEnded()

	if m.Started {
		duel, record, matchResultGenerated := m.saveMatchHistoryWithOutcome(winner, wonByDisconnect, outcomeType)

		m.Broadcast(server.WarningMessage{
			Header:  "error",
			Message: winnerStr,
		})

		m.Broadcast(m.newDuelFinishedMessageWithRecord(duel, matchResultGenerated, record))

		if m.system != nil && m.system.OnMatchResult != nil && !m.isTutorial && (matchResultGenerated || record.WinnerTeam >= 0) {
			m.system.OnMatchResult(record)
		}
	}

	m.Dispose()

}

func (m *Match) SaveMatchHistory(winner *Player, wonByDisconnect bool) (DuelRecord, bool) {
	duel, _, generated := m.saveMatchHistoryWithOutcome(winner, wonByDisconnect, "")
	return duel, generated
}

func (m *Match) saveMatchHistoryWithOutcome(winner *Player, wonByDisconnect bool, outcomeType string) (DuelRecord, MatchResultRecord, bool) {
	duel := m.newDuelRecord(winner, wonByDisconnect, time.Now().Unix())
	record := m.buildMatchResultRecord(duel, outcomeType)
	if !shouldGenerateMatchResult(duel) {
		logrus.WithFields(logrus.Fields{
			"match_id":         duel.UID,
			"duration_seconds": duel.Ended - duel.Started,
		}).Info("Skipping duel match result because it did not meet the minimum duration")
		return duel, record, false
	}

	if !m.isTutorial && !m.HasBots() {
		m.sendMatchResultWebhook(duel)
	}
	return duel, record, true
}

func (m *Match) newDuelRecord(winner *Player, wonByDisconnect bool, endedAt int64) DuelRecord {
	duel := DuelRecord{
		UID:             m.ID,
		Started:         m.startedAt,
		Ended:           endedAt,
		Turns:           int(m.turnsPlayed.Load()),
		WonByDisconnect: wonByDisconnect,
	}

	for i := 0; i < 2; i++ {
		for j := 0; j < 2; j++ {
			slot := m.Teams[i].Players[j]
			if slot == nil || slot.Player == nil {
				continue
			}
			duel.Players[i*2+j] = DuelRecordPlayer{
				UID:      slot.UID,
				Username: slot.Username,
				Deck:     slot.DeckStr,
			}
			if winner != nil && slot.Player == winner {
				duel.Winner = slot.UID
			}
		}
	}

	// Legacy tests use Player1/Player2 without filling the Teams array.
	if !m.TeamDuel && duel.Players[0].UID == "" && m.Player1 != nil {
		duel.Players[0] = DuelRecordPlayer{UID: m.Player1.UID, Username: m.Player1.Username, Deck: m.Player1.DeckStr}
		if winner != nil && m.Player1.Player == winner {
			duel.Winner = m.Player1.UID
		}
	}
	if !m.TeamDuel && duel.Players[2].UID == "" && m.Player2 != nil {
		duel.Players[2] = DuelRecordPlayer{UID: m.Player2.UID, Username: m.Player2.Username, Deck: m.Player2.DeckStr}
		if winner != nil && m.Player2.Player == winner {
			duel.Winner = m.Player2.UID
		}
	}
	return duel
}

func shouldGenerateMatchResult(duel DuelRecord) bool {
	minimumDuration := 60
	configuredDuration := strings.TrimSpace(os.Getenv("duel_result_min_duration_seconds"))

	if configuredDuration != "" {
		value, err := strconv.Atoi(configuredDuration)
		if err != nil || value < 0 {
			logrus.WithField("value", configuredDuration).Warn("Invalid duel_result_min_duration_seconds; using 60 seconds")
		} else {
			minimumDuration = value
		}
	}

	return duel.Ended-duel.Started >= int64(minimumDuration)
}

func (m *Match) newDuelFinishedMessage(duel DuelRecord, matchResultGenerated bool) server.DuelFinishedMessage {
	return m.newDuelFinishedMessageWithRecord(duel, matchResultGenerated, m.buildMatchResultRecord(duel, ""))
}

func (m *Match) newDuelFinishedMessageWithRecord(duel DuelRecord, matchResultGenerated bool, record MatchResultRecord) server.DuelFinishedMessage {
	durationSeconds := duel.Ended - duel.Started
	if durationSeconds < 0 {
		durationSeconds = 0
	}

	participants := make([]server.DuelFinishedParticipant, 0, len(record.Participants))
	for _, p := range record.Participants {
		participants = append(participants, server.DuelFinishedParticipant{
			Seat:           p.Seat,
			Team:           p.Team,
			UID:            p.ParticipantUID,
			Username:       p.Username,
			Avatar:         p.AvatarID,
			IsBot:          p.IsBot,
			BotDifficulty:  p.BotDifficulty,
			DeckName:       p.DeckName,
			PersonalResult: p.PersonalResult,
		})
	}

	return server.DuelFinishedMessage{
		Header:               "duel_finished",
		DuelID:               duel.UID,
		Winner:               duelFinishedWinner(duel.Winner, m.allPlayers()),
		WinnerTeam:           m.winnerTeam(duel.Winner),
		MatchResultGenerated: matchResultGenerated,
		WonByDisconnect:      duel.WonByDisconnect,
		Turns:                duel.Turns,
		DurationSeconds:      durationSeconds,
		Format:               record.Format,
		Category:             record.Category,
		OutcomeType:          record.OutcomeType,
		EndedAt:              record.EndedAt.UnixMilli(),
		Participants:         participants,
	}
}

func (m *Match) winnerTeam(uid string) int {
	if uid == "" {
		return -1
	}
	for _, p := range m.allPlayers() {
		if p.UID == uid {
			return m.teamForPlayer(p.Player)
		}
	}
	return -1
}

func duelFinishedWinner(winnerUID string, players []*PlayerReference) *server.DuelFinishedPlayer {
	if winnerUID == "" {
		return nil
	}
	for _, p := range players {
		if p.UID == winnerUID {
			return &server.DuelFinishedPlayer{UID: p.UID, Username: p.Username, Avatar: p.Avatar}
		}
	}
	return &server.DuelFinishedPlayer{UID: winnerUID}
}

// ColorChat sends a chat message with color
func (m *Match) ColorChat(sender string, message string, color string) {
	m.ColorChatWithAvatar(sender, "", message, color)
}

func (m *Match) ColorChatWithAvatar(sender string, avatar string, message string, color string) {
	msg := &server.ChatMessage{
		Header:  "chat",
		Message: message,
		Sender:  sender,
		Avatar:  avatar,
		Color:   color,
	}

	m.chatMu.Lock()
	m.chatHistory = append(m.chatHistory, *msg)
	if len(m.chatHistory) > 500 {
		m.chatHistory = append([]server.ChatMessage(nil), m.chatHistory[len(m.chatHistory)-500:]...)
	}
	m.chatMu.Unlock()

	m.Broadcast(msg)
}

func (m *Match) sendChatHistory(s *server.Socket) {
	if s == nil {
		return
	}
	m.chatMu.Lock()
	if len(m.chatHistory) == 0 {
		m.chatMu.Unlock()
		return
	}
	history := make([]server.ChatMessage, len(m.chatHistory))
	copy(history, m.chatHistory)
	m.chatMu.Unlock()
	s.Send(server.ChatHistoryMessage{
		Header:   "chat_history",
		Messages: history,
	})
}

func (m *Match) ReportActionInChat(player *Player, message string) {
	sender := fmt.Sprintf("Server_%d", m.getPlayerMatchId(player))
	avatar := ""
	if ref := m.PlayerRef(player); ref != nil {
		avatar = ref.Avatar
	}
	m.ColorChatWithAvatar(sender, avatar, message, "#ccc")
}

// Chat sends a chat message with the default color
func (m *Match) Chat(sender string, message string) {
	m.ColorChat(sender, message, "#ccc")
}

func (m *Match) Broadcast(msg interface{}) {
	for _, p := range m.allPlayers() {
		if p.Socket != nil {
			p.Socket.Send(msg)
		}
	}
	for _, spectator := range m.spectators.Iter() {
		if spectator.Socket != nil {
			spectator.Socket.Send(msg)
		}
	}
}

func (m *Match) playerState(p *PlayerReference, revealHand bool) server.PlayerState {
	if p == nil || p.Player == nil {
		return server.PlayerState{}
	}
	state := *p.Player.Denormalized()
	state.Username = p.Username
	state.Avatar = p.Avatar
	state.Color = p.Color
	if !revealHand {
		state.Hand = []server.CardState{}
	}
	return state
}

func playerStateFromCache(cache map[*PlayerReference]*server.PlayerState, p *PlayerReference, revealHand bool) server.PlayerState {
	base := cache[p]
	if base == nil {
		return server.PlayerState{}
	}
	view := *base
	if !revealHand {
		view.Hand = []server.CardState{}
	}
	return view
}

func playerStatePtrFromCache(cache map[*PlayerReference]*server.PlayerState, p *PlayerReference, revealHand bool) *server.PlayerState {
	if p == nil || cache[p] == nil {
		return nil
	}
	view := playerStateFromCache(cache, p, revealHand)
	return &view
}

// No player's hidden hand is sent to their teammate or opponents. Spectators
// see hands only when SpectatorRevealHands is enabled for the room.
//
// All PlayerState snapshots (including Denormalized -> GetPower -> HandleFx)
// MUST be built before sending any WebSocket state_update so tests or callers
// waking on the first message never race with subsequent state reads.
func (m *Match) BroadcastState() {
	refs := m.allPlayers()
	if len(refs) < 2 {
		return
	}
	_, isAttackStep := m.Step.(*AttackStep)
	activeUsername := ""
	if active := m.CurrentPlayer(); active != nil {
		activeUsername = active.Username
	}
	now := time.Now().UnixMilli()
	snap := m.snapshotTimers(now)
	m.joinMu.Lock()
	disconnected := m.disconnectedPlayersLocked(now)
	m.joinMu.Unlock()

	specs := m.spectators.Iter()
	hasSpectators := false
	for _, spec := range specs {
		if spec.Socket != nil {
			hasSpectators = true
			break
		}
	}

	rawStates := make(map[*PlayerReference]*server.PlayerState, len(refs))
	for _, p := range refs {
		if p == nil || p.Player == nil {
			continue
		}
		st := *p.Player.Denormalized()
		st.Username = p.Username
		st.Avatar = p.Avatar
		st.Color = p.Color
		st.IsBot = p.IsBot
		st.BotDifficulty = p.BotDifficulty
		rawStates[p] = &st
	}

	type stateDelivery struct {
		sock *server.Socket
		msg  *server.MatchStateMessage
	}
	deliveries := make([]stateDelivery, 0, len(refs)+len(specs))

	for _, p := range refs {
		if p.Socket == nil {
			continue
		}
		opponent := m.PlayerRef(m.PairedOpponent(p.Player))
		if opponent == nil {
			continue
		}
		state := server.MatchState{
			MyTurn:              m.Turn == p.Player.Turn,
			HasAddedMana:        p.Player.HasChargedMana,
			HasAttacked:         m.Turn == p.Player.Turn && isAttackStep,
			CanChargeMana:       p.Player.CanChargeMana,
			Me:                  playerStateFromCache(rawStates, p, true),
			Opponent:            playerStateFromCache(rawStates, opponent, false),
			TeamDuel:            m.TeamDuel,
			Seat:                p.Player.Turn,
			ActiveSeat:          m.Turn,
			ActiveUsername:      activeUsername,
			TurnDeadline:        snap.turnDeadline,
			ServerNow:           snap.serverNow,
			TurnID:              m.turnGeneration.Load(),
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
			IsTutorial:          m.isTutorial,
			DisconnectedPlayers: disconnected,
			TeamIndex:           m.teamForPlayer(p.Player),
		}
		if teammate := m.teammate(p.Player); teammate != nil {
			state.Teammate = playerStatePtrFromCache(rawStates, teammate, false)
			for _, candidate := range refs {
				if candidate != opponent && candidate != p && candidate != teammate {
					state.OtherOpponent = playerStatePtrFromCache(rawStates, candidate, false)
				}
			}
		}
		deliveries = append(deliveries, stateDelivery{
			sock: p.Socket,
			msg:  &server.MatchStateMessage{Header: "state_update", State: state},
		})
	}

	if hasSpectators {
		a := m.Teams[0].Players[0]
		b := m.Teams[1].Players[0]
		if a == nil || b == nil {
			a, b = refs[0], refs[1]
		}
		revealSpectatorHands := m.SpectatorRevealHands
		specState := server.MatchState{
			Spectator:             true,
			SpectatorHandsVisible: revealSpectatorHands,
			TeamDuel:              m.TeamDuel,
			ActiveSeat:            m.Turn,
			ActiveUsername:        activeUsername,
			TurnDeadline:          snap.turnDeadline,
			ServerNow:             snap.serverNow,
			TurnID:                m.turnGeneration.Load(),
			TurnDurationSeconds:   snap.turnDurationSeconds,
			TurnRemainingMs:       snap.turnRemainingMs,
			TurnPaused:            snap.turnPaused,
			DecisionDeadline:      snap.decisionDeadline,
			DecisionRemainingMs:   snap.decisionRemainingMs,
			DecisionPaused:        snap.decisionPaused,
			DecisionSeat:          snap.decisionSeat,
			DecisionUsername:      snap.decisionUsername,
			BotThinkingSeat:       snap.botThinkingSeat,
			BotThinkingName:       snap.botThinkingName,
			IsTutorial:            m.isTutorial,
			DisconnectedPlayers:   disconnected,
			Me:                    playerStateFromCache(rawStates, a, revealSpectatorHands),
			Opponent:              playerStateFromCache(rawStates, b, revealSpectatorHands),
		}
		if m.TeamDuel {
			specState.Teammate = playerStatePtrFromCache(rawStates, m.Teams[0].Players[1], revealSpectatorHands)
			specState.OtherOpponent = playerStatePtrFromCache(rawStates, m.Teams[1].Players[1], revealSpectatorHands)
		}
		specMsg := &server.MatchStateMessage{Header: "state_update", State: specState}
		for _, spectator := range specs {
			if spectator.Socket != nil {
				deliveries = append(deliveries, stateDelivery{
					sock: spectator.Socket,
					msg:  specMsg,
				})
			}
		}
	}

	for _, d := range deliveries {
		d.sock.Send(d.msg)
	}
}

func (m *Match) playerStatePointer(p *PlayerReference, revealHand bool) *server.PlayerState {
	if p == nil {
		return nil
	}
	state := m.playerState(p, revealHand)
	return &state
}

// Warn sends a warning to the specified player ref
func Warn(p *PlayerReference, message string) {

	if p == nil || p.Socket == nil {
		return
	}
	p.Socket.Send(server.WarningMessage{
		Header:  "warn",
		Message: message,
	})

}

// WarnError sends an error message to the specified player ref
func WarnError(p *PlayerReference, message string) {

	if p == nil || p.Socket == nil {
		return
	}
	p.Socket.Send(server.WarningMessage{
		Header:  "error",
		Message: message,
	})

}

// WarnPlayer sends a warning to the specified player
func (m *Match) WarnPlayer(p *Player, message string) {

	m.sendToPlayer(p, server.WarningMessage{
		Header:  "warn",
		Message: message,
	})

}

// ActionWarning adds an error message to the players current action popup
func (m *Match) ActionWarning(p *Player, message string) {
	m.sendToPlayer(p, server.ActionWarningMessage{
		Header:  "action_error",
		Message: message,
	})
	if ref := m.PlayerRef(p); ref != nil && ref.IsBot && ref.BotDriver != nil {
		if pending := p.pendingAction(); pending != nil {
			view := m.BuildBotView(p.Turn)
			ref.BotDriver.OnPrompt(m, ref, pending, view)
		}
	}
}

// DefaultActionWarning sends an action warning with a predefined message
func (m *Match) DefaultActionWarning(p *Player) {
	m.sendToPlayer(p, server.ActionWarningMessage{
		Header:  "action_error",
		Message: "Your selection of cards does not fulfill the requirements",
	})
	if ref := m.PlayerRef(p); ref != nil && ref.IsBot && ref.BotDriver != nil {
		if pending := p.pendingAction(); pending != nil {
			view := m.BuildBotView(p.Turn)
			ref.BotDriver.OnPrompt(m, ref, pending, view)
		}
	}
}

// HandleFx ...
func (m *Match) HandleFx(ctx *Context) {
	if m == nil || m.IsEnding() {
		return
	}
	players := m.allPlayers()
	expected := 2
	if m.TeamDuel {
		expected = 4
	}
	if len(players) != expected {
		return
	}
	for _, participant := range players {
		if participant.Player == nil {
			return
		}
	}
	// The active player's effects resolve first; the other seats follow in
	// the deterministic turn sequence rather than map iteration order.
	ordered := make([]*PlayerReference, 0, len(players))
	if active := m.CurrentPlayer(); active != nil {
		ordered = append(ordered, active)
	}
	for _, id := range m.turnOrder() {
		for _, p := range players {
			if p.Player.Turn == id && (len(ordered) == 0 || p != ordered[0]) {
				ordered = append(ordered, p)
			}
		}
	}
	cards := make([]*Card, 0)
	for _, p := range ordered {
		if p.Player.IsEliminated() {
			continue
		}
		cards = append(cards, p.Player.battlezone...)
		cards = append(cards, p.Player.spellzone...)
		cards = append(cards, p.Player.hand...)
		cards = append(cards, p.Player.shieldzone...)
		cards = append(cards, p.Player.hiddenzone...)
		cards = append(cards, p.Player.manazone...)
		cards = append(cards, p.Player.graveyard...)
		cards = append(cards, p.Player.deck...)
	}
	for _, fx := range m.persistentEffects {
		if m.IsEnding() {
			return
		}
		fx.effect(ctx, fx.exit)
	}
	for _, card := range cards {
		if card.Player != nil && card.Player.IsEliminated() {
			continue
		}
		for _, handler := range card.handlers {
			if ctx.cancel || m.IsEnding() || (card.Player != nil && card.Player.IsEliminated()) {
				return
			}
			handler(card, ctx)
		}
	}
	for _, after := range ctx.postFxs {
		if ctx.cancel || m.IsEnding() {
			return
		}
		after()
	}
	// GetPowerEvent is a pure read-only power calculation query.
	if _, isGetPower := ctx.Event.(*GetPowerEvent); isGetPower {
		return
	}
	// The player who decks out is eliminated (ending the match in 1v1 or when
	// both 2v2 teammates are out). Do not check during setup or after ending.
	for _, p := range ordered {
		if m.IsEnding() {
			return
		}
		if p.Player.IsEliminated() {
			continue
		}
		if len(p.Player.deck) == 0 {
			m.EliminatePlayer(
				p.Player,
				nil,
				fmt.Sprintf("%s decked out and was eliminated!", p.Username),
				"",
			)
			if m.IsEnding() {
				return
			}
		}
	}
}

func (m *Match) enrichBattlezoneCardStates(src []*Card, states []server.CardState) {
	for i, card := range src {
		if i >= len(states) || card == nil || card.Zone != BATTLEZONE {
			continue
		}
		if card.HasCondition(cnd.Creature) || card.Power > 0 || len(card.Family) > 0 {
			states[i].HasPower = true
			states[i].BasePower = card.Power
			states[i].CurrentPower = m.GetPower(card, false)
			states[i].AttackingPower = m.GetPower(card, true)
		}
	}
}

func (m *Match) openPrompt(player *Player, msg interface{}) {
	promptID := player.openAction(msg)
	ref := m.PlayerRef(player)
	if ref != nil && ref.IsBot && ref.BotDriver != nil {
		view := m.BuildBotView(player.Turn)
		m.beginDecision(player, promptID)
		ref.BotDriver.OnPrompt(m, ref, msg, view)
		return
	}
	m.sendToPlayer(player, msg)
	m.beginDecision(player, promptID)
}

// NewAction prompts the user to make a selection of the specified []Cards
func (m *Match) NewAction(player *Player, cards []*Card, minSelections int, maxSelections int, text string, cancellable bool) {
	m.NewActionFullList(player, cards, minSelections, maxSelections, text, cancellable, nil)
}

func (m *Match) NewActionFullList(player *Player, cards []*Card, minSelections int, maxSelections int, text string, cancellable bool, unselectableCards []*Card) {
	if player == nil || player.IsEliminated() {
		return
	}

	selectableStates := denormalizeCards(cards, false)
	m.enrichBattlezoneCardStates(cards, selectableStates)
	unselectableStates := denormalizeCards(unselectableCards, false)
	m.enrichBattlezoneCardStates(unselectableCards, unselectableStates)

	msg := &server.ActionMessage{
		Header:            "action",
		Cards:             selectableStates,
		Text:              text,
		MinSelections:     minSelections,
		MaxSelections:     maxSelections,
		Cancellable:       cancellable,
		UnselectableCards: unselectableStates,
	}

	m.openPrompt(player, msg)

}

// NewBacksideAction prompts the user to make a selection of the specified cards without their names or images
func (m *Match) NewBacksideAction(player *Player, cards []*Card, minSelections int, maxSelections int, text string, cancellable bool) {
	if player == nil || player.IsEliminated() {
		return
	}

	msg := &server.ActionMessage{
		Header:        "action",
		Cards:         denormalizeCards(cards, true),
		Text:          text,
		MinSelections: minSelections,
		MaxSelections: maxSelections,
		Cancellable:   cancellable,
	}

	m.openPrompt(player, msg)

}

// NewMultipartAction prompts the user to make a selection of the specified {string: []Cards}
func (m *Match) NewMultipartAction(player *Player, cards map[string][]*Card, minSelections int, maxSelections int, text string, cancellable bool) {
	m.newMultipartActionBase(player, cards, minSelections, maxSelections, text, cancellable, false)
}

// NewMultipartAction prompts the user to make a selection of the specified {string: []Cards}
func (m *Match) NewMultipartActionBackside(player *Player, cards map[string][]*Card, minSelections int, maxSelections int, text string, cancellable bool) {
	m.newMultipartActionBase(player, cards, minSelections, maxSelections, text, cancellable, true)
}

func (m *Match) newMultipartActionBase(player *Player, cards map[string][]*Card, minSelections int, maxSelections int, text string, cancellable bool, backsideOnly bool) {
	if player == nil || player.IsEliminated() {
		return
	}

	cardMap := make(map[string][]server.CardState)

	for key, list := range cards {
		states := denormalizeCards(list, backsideOnly)
		if !backsideOnly {
			m.enrichBattlezoneCardStates(list, states)
		}
		cardMap[key] = states
	}

	msg := &server.MultipartActionMessage{
		Header:        "action",
		Cards:         cardMap,
		Text:          text,
		MinSelections: minSelections,
		MaxSelections: maxSelections,
		Cancellable:   cancellable,
	}

	m.openPrompt(player, msg)

}

// NewCountAction prompts the user to select a number in an interval
func (m *Match) NewCountAction(player *Player, text string, minSelections int, maxSelections int) {
	if player == nil || player.IsEliminated() {
		return
	}

	msg := &server.ActionMessage{
		Header:        "action",
		ActionType:    "count",
		Text:          text,
		MinSelections: minSelections,
		MaxSelections: maxSelections,
	}

	m.openPrompt(player, msg)

}

// NewQuestionAction prompts the user to answer a yes/no question
func (m *Match) NewQuestionAction(player *Player, text string) {
	if player == nil || player.IsEliminated() {
		return
	}

	msg := &server.ActionMessage{
		Header:     "action",
		ActionType: "question",
		Text:       text,
	}

	m.openPrompt(player, msg)

}

func (m *Match) NewOrderAction(player *Player, cards []*Card, text string) {
	if player == nil || player.IsEliminated() {
		return
	}

	msg := &server.ActionMessage{
		Header:     "action",
		ActionType: "order",
		Cards:      denormalizeCards(cards, false),
		Text:       text,
	}

	m.openPrompt(player, msg)

}

// NewMultipleChoiceQuestionAction prompts the user to answer a yes/no question
func (m *Match) NewMultipleChoiceQuestionAction(player *Player, text string, choices []string) {
	if player == nil || player.IsEliminated() {
		return
	}

	msg := &server.ActionMessage{
		Header:     "action",
		ActionType: "question",
		Text:       text,
		Choices:    choices,
	}

	m.openPrompt(player, msg)

}

// NewMultipleChoiceSearchableAction prompts the user to select an option
// from a multiple choice selection with a search and scrollable bar
func (m *Match) NewMultipleChoiceSearchableAction(player *Player, text string, choices []string) {
	if player == nil || player.IsEliminated() {
		return
	}

	msg := &server.ActionMessage{
		Header:     "action",
		ActionType: "searchable",
		Text:       text,
		Choices:    choices,
	}

	m.openPrompt(player, msg)

}

// CloseAction closes the card selection popup for the given player
func (m *Match) CloseAction(p *Player) {
	p.closeAction()
	m.sendToPlayer(p, server.Message{
		Header: "close_action",
	})
	m.endDecision(p)
}

// Wait sends a waiting popup with a message to the specified player
func (m *Match) Wait(p *Player, message string) {
	p.setWait(message)
	m.sendToPlayer(p, server.WaitMessage{
		Header:  "wait",
		Message: message,
	})
}

// EndWait closes the waiting popup for the specified player
func (m *Match) EndWait(p *Player) {
	p.setWait("")
	m.sendToPlayer(p, server.Message{
		Header: "end_wait",
	})
}

// ShowCards shows the specified cards to the player with a message of why it is being shown
func (m *Match) ShowCards(p *Player, message string, cards []string) {
	m.sendToPlayer(p, server.ShowCardsMessage{
		Header:  "show_cards",
		Message: message,
		Cards:   cards,
	})
}

// ShowCardsNonDismissible shows the specified cards to the player with a message of why it is being shown
// The difference is that the cards preview pop-up is not dismissible by clicking outside of it,
// Because is part of an Attacking Player sequence of events and it must be only cancelled by clicking on the 'Close' button
func (m *Match) ShowCardsNonDismissible(p *Player, message string, cards []string) {
	if p == nil || p.IsEliminated() {
		return
	}
	msg := &server.ShowCardsMessage{
		Header:  "show_cards_non_dismissible",
		Message: message,
		Cards:   cards,
	}

	m.openPrompt(p, msg)

	defer m.CloseAction(p)

	for {
		action := p.NextAction()

		if action.Cancel {
			break
		}
	}
}

// CoinToss is retained for API compatibility. Arena rooms use playOpening.
func (m *Match) CoinToss() {}

// Start initializes every seat. Each player owns a separate deck, hand,
// battle zone and five shields; all four participants must be connected.
func (m *Match) Start() {
	m.joinMu.Lock()
	if m.Started || !m.allPlayersReady() {
		m.joinMu.Unlock()
		return
	}
	m.Started = true
	m.startedAt = time.Now().Unix()
	m.joinMu.Unlock()
	if m.arenaRules && !m.skipOpening && !m.playOpening() {
		return
	}
	if m.IsEnding() {
		return
	}
	if m.arenaRules {
		for _, p := range m.allPlayers() {
			if p.UID == m.StartingPlayerID {
				m.Chat("Server", p.Username+" goes first")
				break
			}
		}
	}
	for _, p := range m.allPlayers() {
		p.Player.ShuffleDeck()
	}
	for _, p := range m.allPlayers() {
		p.Player.InitShieldzone()
	}
	for _, p := range m.allPlayers() {
		p.Player.DrawCards(5)
	}
	m.applyScriptedOpenings()
	m.Chat("Server", "The duel has begun!")
	m.BeginNewTurn()
}

// BeginNewTurn rotates A1 -> B1 -> A2 -> B2 in team games.
func (m *Match) BeginNewTurn(repeatTurn ...bool) {
	if m.IsEnding() {
		return
	}
	m.Step = &BeginTurnStep{}
	if len(repeatTurn) == 0 || !repeatTurn[0] || (m.CurrentPlayer() != nil && m.CurrentPlayer().Player.IsEliminated()) {
		next := m.nextTurn()
		m.turnMu.Lock()
		m.Turn = next
		m.turnMu.Unlock()
		m.turnsPlayed.Add(1)
	}
	current := m.CurrentPlayer()
	if current == nil || current.Player == nil || current.Player.IsEliminated() {
		return
	}
	m.startTurnClock()
	if m.arenaRules {
		m.BroadcastState()
	}
	m.HandleFx(NewContext(m, m.Step))
	if m.IsEnding() {
		return
	}
	if current.Player.IsEliminated() {
		m.BeginNewTurn()
		return
	}
	current.Player.HasChargedMana = false
	current.Player.CanChargeMana = true
	m.BroadcastState()
	m.UntapStep()
}

// UntapStep ...
func (m *Match) UntapStep() {
	if m.IsEnding() {
		return
	}

	m.Step = &UntapStep{}

	currentPlayer := m.CurrentPlayer().Player
	manaUntapContext := NewContext(m, &UntapManaEvent{Player: currentPlayer})
	m.HandleFx(manaUntapContext)
	if m.IsEnding() {
		return
	}
	if currentPlayer.IsEliminated() {
		m.BeginNewTurn()
		return
	}

	if !manaUntapContext.Cancelled() {
		if mana, err := currentPlayer.Container(MANAZONE); err == nil {
			for _, c := range mana {
				c.Tapped = false
			}
		}
	}

	ctx := NewContext(m, m.Step)

	m.HandleFx(ctx)
	if m.IsEnding() {
		return
	}
	if currentPlayer.IsEliminated() {
		m.BeginNewTurn()
		return
	}

	m.StartOfTurnStep()

}

// StartOfTurnStep ...
func (m *Match) StartOfTurnStep() {
	if m.IsEnding() {
		return
	}

	m.Step = &StartOfTurnStep{}

	ctx := NewContext(m, m.Step)

	m.HandleFx(ctx)
	if m.IsEnding() {
		return
	}
	if m.CurrentPlayer().Player.IsEliminated() {
		m.BeginNewTurn()
		return
	}

	m.ReportActionInChat(m.CurrentPlayer().Player, fmt.Sprintf("Your turn, %s", m.CurrentPlayer().Username))

	m.DrawStep()

}

// DrawStep ...
func (m *Match) DrawStep() {
	if m.IsEnding() {
		return
	}

	m.Step = &DrawStep{}

	ctx := NewContext(m, m.Step)

	m.HandleFx(ctx)
	if m.IsEnding() {
		return
	}
	if m.CurrentPlayer().Player.IsEliminated() {
		m.BeginNewTurn()
		return
	}

	if m.isFirstTurn == false {
		m.CurrentPlayer().Player.DrawCards(1)
	}
	if m.IsEnding() {
		return
	}
	if m.CurrentPlayer().Player.IsEliminated() {
		m.BeginNewTurn()
		return
	}

	m.BroadcastState()

	m.ChargeStep()

}

// ChargeStep ...
func (m *Match) ChargeStep() {

	m.Step = &ChargeStep{}

	ctx := NewContext(m, m.Step)

	m.HandleFx(ctx)
	if !m.IsEnding() {
		m.notifyActiveBotForTurn()
	}

}

// EndStep ...
func (m *Match) EndStep() {

	m.Step = &EndStep{}

	ctx := NewContext(m, m.Step)

	m.HandleFx(ctx)

	m.ReportActionInChat(m.CurrentPlayer().Player, fmt.Sprintf("%s ended their turn", m.CurrentPlayer().Username))

	m.EndOfTurnTriggers()

}

// EndOfTurnTriggers ...
func (m *Match) EndOfTurnTriggers() {
	m.Step = &EndOfTurnStep{}
	m.isFirstTurn = false
	ctx := NewContext(m, m.Step)
	generation := m.turnGeneration.Load()
	m.HandleFx(ctx)

	if !m.IsEnding() && (!ctx.Cancelled() || (m.arenaRules && m.turnExpired() && m.turnGeneration.Load() == generation)) {
		m.BeginNewTurn()
	}
}

// EndTurn is called when the player attempts to end their turn
// If the context is not cancelled by a card, the EndStep is called
func (m *Match) EndTurn() { m.endTurn(false) }

func (m *Match) endTurn(expired bool) {
	if !m.Started || m.IsEnding() {
		return
	}

	ctx := NewContext(m, &EndTurnEvent{})

	m.HandleFx(ctx)

	if !m.IsEnding() {
		if !ctx.cancel || expired {
			m.EndStep()
		} else {
			m.notifyActiveBotForTurn()
		}
	}

}

// ChargeMana is called when the player attempts to charge mana
func (m *Match) ChargeMana(p *PlayerReference, cardID string) {
	if p == nil || !m.Started || m.IsEnding() || !m.IsPlayerTurn(p.Player) {
		return
	}
	defer func() {
		if !m.IsEnding() {
			m.notifyActiveBotForTurn()
		}
	}()

	if p.Player.HasChargedMana {
		Warn(p, "You have already charged mana this round")
		return
	}

	if !p.Player.CanChargeMana {
		Warn(p, "You can't charge mana after playing or attacking with creatures/spells or using tap ability.")
		return
	}

	if card, err := p.Player.MoveCard(cardID, HAND, MANAZONE, cardID); err == nil {
		p.Player.HasChargedMana = true
		m.BroadcastState()
		m.ReportActionInChat(p.Player, fmt.Sprintf("%s was added to %s's manazone", card.Name, p.Username))
	}

}

// PlayCard is called when the player attempts to play a card
func (m *Match) PlayCard(p *PlayerReference, cardID string) {
	if p == nil || !m.Started || m.IsEnding() || !m.IsPlayerTurn(p.Player) || p.Player.IsEliminated() {
		return
	}
	defer func() {
		if !m.IsEnding() && !p.Player.IsEliminated() {
			m.notifyActiveBotForTurn()
		}
	}()
	if _, err := p.Player.GetCard(cardID, HAND); err != nil {
		Warn(p, "You can only play cards from your own hand")
		return
	}

	ctx := NewContext(m, &PlayCardEvent{
		CardID: cardID,
	})

	m.HandleFx(ctx)
	if m.IsEnding() {
		return
	}
	if p.Player.IsEliminated() {
		m.BeginNewTurn()
		return
	}

	if !ctx.Cancelled() {
		if _, ok := m.Step.(*MainStep); !ok {
			m.Step = &MainStep{}
		}

		p.Player.CanChargeMana = false
	}

	m.BroadcastState()

}

// AttackPlayer and AttackCreature accept an optional seat for direct UI targeting.
// Without a seat, team mode opens a server-owned target chooser. Legacy 1v1
// clients continue to send only the attacking card ID.
func (m *Match) AttackPlayer(p *PlayerReference, cardID string, targetSeat ...byte) {
	m.attack(p, cardID, true, targetSeat...)
}

func (m *Match) AttackCreature(p *PlayerReference, cardID string, targetSeat ...byte) {
	m.attack(p, cardID, false, targetSeat...)
}

func (m *Match) attack(p *PlayerReference, cardID string, playerAttack bool, targetSeat ...byte) {
	if p == nil || !m.Started || m.IsEnding() || !m.IsPlayerTurn(p.Player) || p.Player.IsEliminated() {
		return
	}
	defer func() {
		if !m.IsEnding() && !p.Player.IsEliminated() {
			m.notifyActiveBotForTurn()
		}
	}()
	card, err := p.Player.GetCard(cardID, BATTLEZONE)
	if err != nil {
		Warn(p, "The creature you tried to attack with is not in the battlezone")
		return
	}
	if card.Tapped || (card.HasCondition(cnd.SummoningSickness) && !card.HasCondition(cnd.SpeedAttacker)) {
		Warn(p, "This creature cannot attack while tapped or summoning sick")
		return
	}
	var seat byte
	if len(targetSeat) > 0 {
		seat = targetSeat[0]
	}
	defender := m.chooseAttackOpponent(p.Player, seat)
	if defender == nil {
		return
	}
	restore := m.beginCombat(p.Player, defender)
	defer restore()
	m.ReportActionInChat(p.Player, fmt.Sprintf("%s targets %s", card.Name, defender.Username()))
	confirmed := false
	if playerAttack {
		event := &AttackPlayer{CardID: cardID, Defender: defender}
		m.HandleFx(NewContext(m, event))
		confirmed = event.Confirmed
	} else {
		event := &AttackCreature{CardID: cardID, Defender: defender, AttackableCreatures: make([]*Card, 0)}
		m.HandleFx(NewContext(m, event))
		confirmed = event.Confirmed
	}
	if confirmed {
		m.Step = &AttackStep{}
		p.Player.CanChargeMana = false
	}
	if !m.IsEnding() {
		if p.Player.IsEliminated() {
			m.BeginNewTurn()
		} else {
			m.BroadcastState()
		}
	}
}

func (m *Match) TapAbility(p *PlayerReference, cardID string) {
	if p == nil || !m.Started || m.IsEnding() || !m.IsPlayerTurn(p.Player) || p.Player.IsEliminated() {
		return
	}
	defer func() {
		if !m.IsEnding() && !p.Player.IsEliminated() {
			m.notifyActiveBotForTurn()
		}
	}()
	_, err := p.Player.GetCard(cardID, BATTLEZONE)

	if err != nil {
		Warn(p, "The creature you tried to use a tap ability for is not in the battlezone")
		return
	}

	event := &TapAbility{
		CardID: cardID,
	}

	m.HandleFx(NewContext(m, event))
	if m.IsEnding() {
		return
	}
	if p.Player.IsEliminated() {
		m.BeginNewTurn()
		return
	}

	if event.Confirmed {
		// Tap abilities can only be used during the attack step
		// https://duelmasters.fandom.com/wiki/Step#Step_7_(Attack_step)
		m.Step = &AttackStep{}
		p.Player.CanChargeMana = false
	}

	m.BroadcastState()
}

// Parse handles websocket messages in this Hub
func (m *Match) Parse(s *server.Socket, data []byte) {

	defer internal.Recover()

	var message server.Message
	if err := json.Unmarshal(data, &message); err != nil {
		return
	}

	switch message.Header {

	case "mpong":
		m.eventloop.schedule(func() {
			p, err := m.PlayerForSocket(s)

			if err != nil {
				return
			}

			p.LastPong = time.Now().Unix()
		}, ParallelEvent)

	case "join_match":
		// Must be parallel: card effects may hold the sequential event loop
		// while waiting for this player's action/reconnect.
		m.eventloop.schedule(func() { m.joinSocket(s) }, ParallelEvent)

	case "chat":
		m.eventloop.schedule(func() {
			p, isPlayer := m.PlayerForSocket(s)
			_, isSpectator := m.spectators.Find(s.User.UID)
			if isPlayer != nil && !isSpectator {
				return
			}

			var msg struct {
				Message string `json:"message"`
			}

			if err := json.Unmarshal(data, &msg); err != nil {
				return
			}

			if isPlayer == nil && (m.turnGeneration.Load() > 0 || !m.arenaRules) {
				m.handleAdminMessages(msg.Message, s.User)
			}

			avatar := s.User.Avatar
			if p != nil && p.Avatar != "" {
				avatar = p.Avatar
			}
			sender := s.User.Username
			if isSpectator && isPlayer != nil {
				sender = sender + " [Spectator]"
			}

			if s.User.Chatblocked {
				s.Send(&server.ChatMessage{
					Header:  "chat",
					Message: msg.Message,
					Sender:  sender,
					Avatar:  avatar,
					Color:   "#ccc",
				})
			} else {
				m.ColorChatWithAvatar(sender, avatar, msg.Message, s.User.Color)
			}
		}, ParallelEvent)

	case "opening_choice":
		var input struct {
			Phase string `json:"phase"`
			Round int    `json:"round"`
			Vote  byte   `json:"vote"`
			Pick  string `json:"pick"`
		}
		if json.Unmarshal(data, &input) == nil {
			m.openingChoice(s, input.Phase, input.Round, input.Vote, input.Pick)
		}

	case "toss_chosen", "turn_chosen":
		// Starting player is preconfigured for 2v2; no 1v1 toss handshake.

	case "add_to_manazone":
		m.scheduleTurnAction(data, func() {

			p, err := m.PlayerForSocket(s)

			if err != nil {
				return
			}

			if m.Turn != p.Player.Turn {
				return
			}

			var msg struct {
				ID string `json:"virtualId"`
			}

			if err := json.Unmarshal(data, &msg); err != nil {
				return
			}

			m.ChargeMana(p, msg.ID)

		})

	case "end_turn":
		m.scheduleTurnAction(data, func() {

			p, err := m.PlayerForSocket(s)

			if err != nil {
				return
			}

			if m.Turn != p.Player.Turn {
				return
			}

			m.EndTurn()

		})

	case "add_to_playzone":
		m.scheduleTurnAction(data, func() {

			p, err := m.PlayerForSocket(s)

			if err != nil {
				return
			}

			if m.Turn != p.Player.Turn {
				return
			}

			var msg struct {
				ID string `json:"virtualId"`
			}

			if err := json.Unmarshal(data, &msg); err != nil {
				return
			}

			m.PlayCard(p, msg.ID)

		})

	case "action":
		m.eventloop.schedule(func() {

			p, err := m.PlayerForSocket(s)

			if err != nil {
				return
			}

			msg := PlayerAction{}

			if err := json.Unmarshal(data, &msg); err != nil {
				m.ActionWarning(p.Player, "Invalid selection")
				return
			}

			// Check to see if the client is trying something fishy with selecting the same card multiple times
			for _, c := range msg.Cards {
				count := 0
				for _, c2 := range msg.Cards {
					if c == c2 {
						count++
					}
				}
				if count >= 2 {
					m.ActionWarning(p.Player, "You cannot select the same card multiple times")
					return
				}
			}

			if !m.IsEnding() && (!m.arenaRules || (msg.PromptID != 0 && !m.turnExpired())) {
				p.Player.submitAction(msg)
			}

		}, ParallelEvent)

	case "attack_player":
		m.scheduleTurnAction(data, func() {

			p, err := m.PlayerForSocket(s)

			if err != nil {
				return
			}

			if m.Turn != p.Player.Turn {
				return
			}

			var msg struct {
				ID         string `json:"virtualId"`
				TargetSeat byte   `json:"targetSeat"`
			}

			if err := json.Unmarshal(data, &msg); err != nil {
				return
			}

			m.AttackPlayer(p, msg.ID, msg.TargetSeat)

		})

	case "attack_creature":
		m.scheduleTurnAction(data, func() {

			p, err := m.PlayerForSocket(s)

			if err != nil {
				return
			}

			if m.Turn != p.Player.Turn {
				return
			}

			var msg struct {
				ID         string `json:"virtualId"`
				TargetSeat byte   `json:"targetSeat"`
			}

			if err := json.Unmarshal(data, &msg); err != nil {
				return
			}

			m.AttackCreature(p, msg.ID, msg.TargetSeat)

		})

	case "tap_ability":
		m.scheduleTurnAction(data, func() {

			p, err := m.PlayerForSocket(s)

			if err != nil {
				return
			}

			if m.Turn != p.Player.Turn {
				return
			}

			var msg struct {
				ID string `json:"virtualId"`
			}

			if err := json.Unmarshal(data, &msg); err != nil {
				return
			}

			m.TapAbility(p, msg.ID)

		})

	case "resign":
		m.eventloop.schedule(func() {
			p, err := m.PlayerForSocket(s)

			if err != nil {
				return
			}

			if !m.arenaRules || m.turnGeneration.Load() > 0 {
				m.resignPlayer(p)
			}

		}, ParallelEvent)

	default:
		logrus.Debugf("Received message in incorrect format: %v", string(data))

	}

}

// OnSocketClose is called when a socket disconnects
func (m *Match) OnSocketClose(s *server.Socket) {
	if m == nil || s == nil || m.IsClosed() {
		return
	}
	// Handle close independently of the gameplay event loop. Prompts may be
	// waiting for a player who has just lost their connection.
	m.joinMu.Lock()
	defer m.joinMu.Unlock()
	m.onSocketClose(s)
}

func (m *Match) hasDisconnectedPlayersLocked() bool {
	for _, p := range m.allPlayers() {
		if p.Disconnected && (p.Player == nil || !p.Player.IsEliminated()) {
			return true
		}
	}
	return false
}

func (m *Match) disconnectedPlayersLocked(now int64) []server.DisconnectedPlayerState {
	var list []server.DisconnectedPlayerState
	for _, p := range m.allPlayers() {
		if !p.Disconnected || (p.Player != nil && p.Player.IsEliminated()) {
			continue
		}
		var seat byte
		if p.Player != nil {
			seat = p.Player.Turn
		}
		rem := p.GraceDeadline - now
		if rem < 0 {
			rem = 0
		}
		list = append(list, server.DisconnectedPlayerState{
			Seat:          seat,
			Username:      p.Username,
			Avatar:        p.Avatar,
			GraceDeadline: p.GraceDeadline,
			RemainingMs:   rem,
		})
	}
	return list
}

func (m *Match) handleGraceExpired(p *PlayerReference) {
	if m == nil || p == nil || m.IsEnding() {
		return
	}
	m.joinMu.Lock()
	if m.IsEnding() || !p.Disconnected || p.Socket != nil {
		m.joinMu.Unlock()
		return
	}
	now := time.Now().UnixMilli()
	if p.GraceDeadline > now {
		m.joinMu.Unlock()
		return
	}
	p.Disconnected = false
	p.GraceRemainingMs = 0
	p.GraceDeadline = 0
	p.graceTimer = nil

	connectedActive := 0
	pendingOtherGrace := 0
	for _, other := range m.allPlayers() {
		if other == p || (!m.allowBotOnly && other.IsBot) || (other.Player != nil && other.Player.IsEliminated()) {
			continue
		}
		if other.Socket != nil {
			connectedActive++
		} else if other.Disconnected && other.GraceDeadline > now {
			pendingOtherGrace++
		}
	}

	if connectedActive == 0 {
		if pendingOtherGrace == 0 {
			m.joinMu.Unlock()
			m.Chat("Server", "All players disconnected — match ended with no winner.")
			m.endMatch(nil, "All players disconnected — match ended with no winner.", true)
			return
		}
		// Another player still has remaining grace time; mark this player
		// eliminated without awarding victory until someone actually reconnects.
		if p.Player != nil {
			m.eliminateState(p.Player)
		}
		m.resumeTimersAfterDisconnectLocked()
		m.joinMu.Unlock()
		return
	}

	if !m.TeamDuel {
		opp := m.PairedOpponent(p.Player)
		m.joinMu.Unlock()
		m.Chat("Server", fmt.Sprintf("%s failed to reconnect and forfeited.", p.Username))
		if opp != nil {
			m.endMatch(opp, fmt.Sprintf("%s won because %s failed to reconnect.", opp.Username(), p.Username), true)
		} else {
			m.endMatch(nil, fmt.Sprintf("%s forfeited by disconnect.", p.Username), true)
		}
		return
	}

	already, teamEliminated, winnerTeam := m.eliminateState(p.Player)
	if already || m.IsEnding() {
		m.resumeTimersAfterDisconnectLocked()
		m.joinMu.Unlock()
		return
	}

	knockedOutMsg := fmt.Sprintf("%s failed to reconnect and was eliminated!", p.Username)
	m.EmitBattleEvent(server.BattleEventMessage{
		Kind:   "player_defeated",
		Player: p.Username,
		Seat:   m.getPlayerMatchId(p.Player),
		Reason: knockedOutMsg,
	})
	if teamEliminated {
		winner := m.activeTeamPlayer(winnerTeam)
		winMsg := "Game over by disconnect forfeit."
		if winner != nil {
			winMsg = fmt.Sprintf("%s's team won because opponents failed to reconnect.", winner.Username())
		}
		m.joinMu.Unlock()
		m.Chat("Server", knockedOutMsg)
		m.endMatch(winner, winMsg, true)
		return
	}

	m.resumeTimersAfterDisconnectLocked()
	m.broadcastTimerSyncLocked()
	isCurrentTurn := p.Player != nil && m.currentTurn() == p.Player.Turn
	m.joinMu.Unlock()

	m.Chat("Server", knockedOutMsg)
	m.eventloop.schedule(func() {
		if m.IsEnding() {
			return
		}
		if isCurrentTurn {
			m.BeginNewTurn()
		} else {
			m.BroadcastState()
		}
	}, SequentialEvent)
}

func (m *Match) onSocketClose(s *server.Socket) {
	if m.IsClosed() || s == nil {
		return
	}
	if spectator, ok := m.spectators.Find(s.User.UID); ok {
		if spectator.Socket == s {
			m.spectators.Remove(s.User.UID)
			m.Chat("Server", spectator.Username+" stopped spectating")
		}
		return
	}
	p, err := m.PlayerForSocket(s)
	if err != nil {
		return
	} // A stale socket closed after a successful reconnect.
	p.Socket = nil
	if p.Player != nil && p.Player.IsEliminated() {
		m.Chat("Server", p.Username+" disconnected")
		return
	}
	if !m.arenaRules || !m.Started {
		m.Chat("Server", p.Username+" disconnected")
		for _, other := range m.allPlayers() {
			if other != p && other.Socket != nil {
				other.Socket.Send(server.Message{Header: "opponent_disconnected"})
			}
		}
		if !m.Started {
			return
		}
		for _, other := range m.allPlayers() {
			if other.Socket != nil && (!other.IsBot || m.allowBotOnly) {
				return
			}
		}
		// When everyone has left in non-arena mode, dispose immediately.
		m.Dispose()
		return
	}

	now := time.Now().UnixMilli()
	if p.GraceRemainingMs <= 0 {
		// Grace bank exhausted by repeated disconnections; forfeit immediately unless everyone is offline.
		p.Disconnected = true
		p.DisconnectedAt = now
		p.GraceDeadline = now
		go m.handleGraceExpired(p)
		return
	}

	p.Disconnected = true
	p.DisconnectedAt = now
	p.GraceDeadline = now + p.GraceRemainingMs
	if p.graceTimer != nil {
		p.graceTimer.Stop()
	}
	graceDur := time.Duration(p.GraceRemainingMs) * time.Millisecond
	p.graceTimer = time.AfterFunc(graceDur, func() { m.handleGraceExpired(p) })

	m.pauseTimersForDisconnectLocked()
	m.Chat("Server", fmt.Sprintf("%s disconnected — %ds to reconnect", p.Username, (p.GraceRemainingMs+999)/1000))

	if m.opening != nil {
		m.broadcastOpeningLocked()
	} else {
		m.broadcastTimerSyncLocked()
	}
	for _, other := range m.allPlayers() {
		if other != p && other.Socket != nil {
			other.Socket.Send(server.Message{Header: "opponent_disconnected"})
		}
	}
}

// joinSocket authenticates one of the four fixed seats, or admits a spectator.
// A reconnect replaces only that player's connection and replays their prompt.
func (m *Match) joinSocket(s *server.Socket) {
	m.joinMu.Lock()
	defer m.joinMu.Unlock()
	if m.IsClosed() || s == nil || s.User.UID == "" {
		return
	}
	for i, seat := range m.Seats {
		if seat.UID != s.User.UID {
			continue
		}
		team, position := i/2, i%2
		if !m.TeamDuel && i == 2 {
			team, position = 1, 0
		}
		ref := m.Teams[team].Players[position]
		if ref != nil {
			if ref.Socket == s {
				return
			}
			old := ref.Socket
			ref.Socket = s
			ref.LastPong = time.Now().Unix()
			if seat.Avatar != "" {
				ref.Avatar = seat.Avatar
			}
			if old != nil && old != s {
				// Socket.Close invokes OnSocketClose; defer it to another
				// goroutine rather than reentering joinMu here.
				go old.Close()
			}
			wasDisconnected := ref.Disconnected
			if wasDisconnected {
				now := time.Now().UnixMilli()
				if ref.graceTimer != nil {
					ref.graceTimer.Stop()
					ref.graceTimer = nil
				}
				spent := now - ref.DisconnectedAt
				if spent < 2000 {
					spent = 2000
				}
				ref.GraceRemainingMs = max(int64(0), ref.GraceRemainingMs-spent)
				ref.Disconnected = false
				ref.DisconnectedAt = 0
				ref.GraceDeadline = 0
				m.resumeTimersAfterDisconnectLocked()
			}

			m.sendChatHistory(s)
			if m.opening != nil {
				m.broadcastOpeningLocked()
				if !m.hasDisconnectedPlayersLocked() {
					m.Broadcast(server.Message{Header: "opponent_reconnected"})
				}
				if wasDisconnected {
					m.Chat("Server", ref.Username+" reconnected")
				}
				return
			}
			if m.arenaRules && m.turnGeneration.Load() == 0 {
				return
			}
			m.BroadcastState()
			if pending := ref.Player.pendingAction(); pending != nil {
				s.Send(pending)
			} else if waitMsg := ref.Player.getWait(); waitMsg != "" {
				s.Send(server.WaitMessage{Header: "wait", Message: waitMsg})
			}
			if !m.hasDisconnectedPlayersLocked() {
				m.Broadcast(server.Message{Header: "opponent_reconnected"})
			}
			m.broadcastTimerSyncLocked()
			if wasDisconnected || !ref.Player.IsEliminated() {
				m.Chat("Server", ref.Username+" reconnected")
			}
			return
		}
		if m.Started {
			return
		}
		turn := byte(i + 1)
		if !m.TeamDuel && i == 2 {
			turn = 2
		}
		player := NewPlayer(m, turn)
		ref = NewPlayerReference(player, s)
		ref.AccountID = seat.AccountID
		ref.DeckName = seat.DeckName
		if seat.Avatar != "" {
			ref.Avatar = seat.Avatar
		}
		ref.DeckStr = strings.Join(seat.Deck, ",")
		player.CreateDeck(seat.Deck)
		player.Ready = true
		m.Teams[team].Players[position] = ref
		if team == 0 && position == 0 {
			m.Player1 = ref
		}
		if team == 1 && position == 0 {
			m.Player2 = ref
		}
		m.Chat("Server", ref.Username+" joined the game")
		if m.allPlayersReady() {
			m.Broadcast(server.Message{Header: "end_wait"})
			starter := m.Seats[0].Username
			for _, p := range m.allPlayers() {
				if p.UID == m.StartingPlayerID {
					starter = p.Username
					break
				}
			}
			if !m.arenaRules {
				m.Chat("Server", starter+" goes first")
			}
			m.eventloop.schedule(m.Start, SequentialEvent)
		} else {
			waitMsg := "Waiting for your opponent to join..."
			if m.TeamDuel {
				waitMsg = "Waiting for all players to join..."
			}
			s.Send(server.WaitMessage{Header: "wait", Message: waitMsg})
		}
		return
	}
	// Spectators may connect during the lobby, before the final player joins.
	// The first BroadcastState after Start will populate their board.
	if m.revokedSpectators != nil && m.revokedSpectators[s.User.UID] {
		s.Send(server.WarningMessage{
			Header:  "error",
			Message: "You were removed from this room by the host.",
		})
		go s.Close()
		return
	}
	if !m.Started {
		m.spectators.Add(s.User.UID, &Spectator{UID: s.User.UID,
			Username: s.User.Username, Avatar: s.User.Avatar, Color: s.User.Color, Socket: s, LastPong: time.Now().Unix()})
		waitMsg := "Waiting for both duelists to connect..."
		if m.TeamDuel {
			waitMsg = "Waiting for the four duelists to connect..."
		}
		s.Send(server.WaitMessage{Header: "wait", Message: waitMsg})
		return
	}
	if previous, ok := m.spectators.Find(s.User.UID); ok && previous.Socket != nil && previous.Socket != s {
		go previous.Socket.Close()
	}
	m.spectators.Add(s.User.UID, &Spectator{UID: s.User.UID, Username: s.User.Username,
		Avatar: s.User.Avatar, Color: s.User.Color, Socket: s, LastPong: time.Now().Unix()})
	m.sendChatHistory(s)
	m.Chat("Server", s.User.Username+" started spectating")
	if m.opening != nil {
		s.Send(m.openingViewLocked(0))
		return
	}
	if m.arenaRules && m.turnGeneration.Load() == 0 {
		return
	}
	m.BroadcastState()
}

func (p *PlayerReference) Dispose() {
	defer internal.Recover()

	if p.graceTimer != nil {
		p.graceTimer.Stop()
		p.graceTimer = nil
	}

	if p.Player != nil {
		p.Player.Dispose()
	}

	if p.Socket != nil {
		p.Socket.Close()
	}

	if p.BotDriver != nil {
		p.BotDriver.Stop()
	}
}

func (m *Match) handleAdminMessages(message string, user server.User) {

	if !hasAdminRightsAndValidMsgFormat(message, user) {
		return
	}

	handleAdminCommandCases(m, message)
}

func hasAdminRightsAndValidMsgFormat(message string, user server.User) bool {

	/* hasRights := false

	for _, permission := range user.Permissions {
		if permission == "admin" {
			hasRights = true
			break
		}
	}

	if !hasRights {
		return false
	} */

	if os.Getenv("local_dev") != "true" {
		return false
	}

	msgParts := strings.Split(message, " ")

	return len(msgParts) >= 2

}

func handleAdminCommandCases(m *Match, message string) {

	var cardsToAdd []string
	currentPlayer := m.CurrentPlayer().Player
	msgParts := strings.Split(message, " ")

	switch msgParts[0] {

	// /init all 5 - initialize all zones (hand, shield, mana, deck, graveyard)
	//					with 5 cards from each civ (25 in total) for each zone
	case "/init":

		cardsToAdd = getCardsToAddFromGivenCommand(currentPlayer, msgParts[1])

		spawnCardsToGivenZones(m, currentPlayer, cardsToAdd, []string{HAND, DECK, SHIELDZONE, MANAZONE, GRAVEYARD}, msgParts)

	// /add red 4 - add 4 fire cards to your hand
	// /add n - add 1 nature card to your hand
	// /add imageID 3 - add 3 copies of that specific card to your hand
	// /add all 5 - add 5 cards from each civ to your hand (25 in total)
	case "/add":

		cardsToAdd = getCardsToAddFromGivenCommand(currentPlayer, msgParts[1])

		spawnCardsToGivenZones(m, currentPlayer, cardsToAdd, []string{HAND}, msgParts)

	// /mana hand - will add all the cards in your hand to the manazone
	// /mana red 4 - add 4 fire mana
	// /mana n - add 1 nature mana
	// /mana imageID 3 - add 3 mana of that specific card
	// /mana all 5 - add 5 mana from each civ to your hand (25 in total)
	case "/mana":

		cardsToAdd = getCardsToAddFromGivenCommand(currentPlayer, msgParts[1])

		spawnCardsToGivenZones(m, currentPlayer, cardsToAdd, []string{MANAZONE}, msgParts)

		return

	// /shield hand - will add all the cards in your hand to the shieldzone
	// /shield red 4 - add 4 fire shields
	// /shield n - add 1 nature shield
	// /shield imageID 3 - add 3 shields of that specific card
	// /shield all 5 - add 5 shields from each civ (25 in total)
	case "/shield":

		cardsToAdd = getCardsToAddFromGivenCommand(currentPlayer, msgParts[1])

		spawnCardsToGivenZones(m, currentPlayer, cardsToAdd, []string{SHIELDZONE}, msgParts)

		return

	// /deck hand - will add all the cards in your hand to the deck
	// /deck red 4 - add 4 fire cards to the deck
	// /deck n - add 1 nature card to the deck
	// /deck imageID 3 - add 3 copies of that specific card to the deck
	// /deck all 5 - add 5 cards from each civ to the deck (25 in total)
	case "/deck":

		cardsToAdd = getCardsToAddFromGivenCommand(currentPlayer, msgParts[1])

		spawnCardsToGivenZones(m, currentPlayer, cardsToAdd, []string{DECK}, msgParts)

		return

	// /grave hand - will add all the cards in your hand to the graveyard
	// /grave red 4 - add 4 fire cards to your graveyard
	// /grave n - add 1 nature card to your graveyard
	// /grave imageID 3 - add 3 copies of that specific card to your graveyard
	// /grave all 5 - add 5 cards from each civ to your graveyard (25 in total)
	case "/grave":

		cardsToAdd = getCardsToAddFromGivenCommand(currentPlayer, msgParts[1])

		spawnCardsToGivenZones(m, currentPlayer, cardsToAdd, []string{GRAVEYARD}, msgParts)

		return

	}

}

func getCardsToAddFromGivenCommand(crtPlayer *Player, command string) []string {

	var cardsToAdd []string

	switch command {

	case "hand":
		for _, c := range crtPlayer.hand {
			cardsToAdd = append(cardsToAdd, c.ID)
		}
	case "fire", "f", "red":
		cardsToAdd = []string{"af3bc221-1cc2-4f58-83ea-2673ac2c66c5"}
	case "water", "w", "blue":
		cardsToAdd = []string{"9781089f-1aa9-4a75-b106-35e9d431e31d"}
	case "light", "l", "yellow":
		cardsToAdd = []string{"7b58e8c2-0b1e-4ef5-812f-e667c2092c73"}
	case "darkness", "d", "black":
		cardsToAdd = []string{"e2b992ee-91a3-49d3-8228-7be60a0b9ec5"}
	case "nature", "n", "green":
		cardsToAdd = []string{"1d72eb3e-5185-449a-a16f-391bd2338343"}
	case "all", "fromAll", "fromall":
		cardsToAdd =
			[]string{
				"af3bc221-1cc2-4f58-83ea-2673ac2c66c5",
				"9781089f-1aa9-4a75-b106-35e9d431e31d",
				"7b58e8c2-0b1e-4ef5-812f-e667c2092c73",
				"e2b992ee-91a3-49d3-8228-7be60a0b9ec5",
				"1d72eb3e-5185-449a-a16f-391bd2338343",
			}
	default:
		cardsToAdd = []string{command}
	}

	return cardsToAdd

}

func spawnCardsToGivenZones(m *Match,
	player *Player,
	cardsToSpawn []string,
	zones []string,
	commands []string) {

	if len(cardsToSpawn) > 0 {
		count := 1
		if len(commands) > 2 && commands[1] != "hand" {
			number, err := strconv.Atoi(commands[2])
			if err == nil && number >= 1 {
				count = number
			}
		}

		ctx := NewContext(m, &UntapStep{})

		for _, z := range zones {
			for i := range cardsToSpawn {
				for range count {
					card, err := player.SpawnCard(cardsToSpawn[i], z)
					if err != nil {
						logrus.Warnf("Failed to spawn card %s: %v", cardsToSpawn[i], err)
						continue
					}
					// Run this card's own handlers with UntapStep so conditions like cnd.Creature and cnd.Spell are initialised, matching real game behaviour
					for _, h := range card.handlers {
						h(card, ctx)
					}
				}
			}
		}
	}

	m.BroadcastState()

}
