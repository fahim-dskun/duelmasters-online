package match

import (
	"duel-masters/game/cnd"
	"duel-masters/server"
	"encoding/json"
	"fmt"
	"math/rand"
	"sort"
	"strings"
	"time"
)

// BotCardView holds public or self-visible card data for bot decision-making.
// Opponents' hands, face-down shields, and unrevealed deck order are never included.
type BotCardView struct {
	ID                 string
	ImageID            string
	Name               string
	Civs               []string
	ManaRequirement    []string
	Family             []string
	ManaCost           int
	BasePower          int
	CurrentPower       int
	AttackingPower     int
	Tapped             bool
	ShieldFaceUp       bool
	CanPlay            bool
	SummoningSick      bool
	IsCreature         bool
	IsSpell            bool
	IsEvolution        bool
	IsBlocker          bool
	IsSpeedAttacker    bool
	IsSlayer           bool
	IsShieldTrigger    bool
	DoubleBreaker      bool
	TripleBreaker      bool
	CantAttackPlayer   bool
	CantAttackCreature bool
	CantBeBlocked      bool
	CantBeAttacked     bool
	HasTapAbility      bool
}

type BotPlayerView struct {
	Seat          byte
	Team          int
	UID           string
	Username      string
	Eliminated    bool
	DeckCount     int
	HandCount     int
	ShieldCount   int
	Hand          []BotCardView
	Battlezone    []BotCardView
	Manazone      []BotCardView
	Graveyard     []BotCardView
	FaceUpShields []BotCardView
}

type BotMatchView struct {
	MatchID        string
	TurnID         uint64
	MySeat         byte
	MyTeam         int
	ActiveSeat     byte
	Step           string
	TeamDuel       bool
	HasChargedMana bool
	CanChargeMana  bool
	HasAttacked    bool
	Me             BotPlayerView
	Teammate       *BotPlayerView
	Opponents      []BotPlayerView
}

// BotDriver drives an automated seat using only legal match actions and
// hidden-information-safe views.
type BotDriver interface {
	Start(m *Match, ref *PlayerReference)
	OnOpening(m *Match, ref *PlayerReference, phase string, round int, reps [2]byte)
	OnPrompt(m *Match, ref *PlayerReference, prompt interface{}, view *BotMatchView)
	OnTurnUpdate(m *Match, ref *PlayerReference, view *BotMatchView)
	Stop()
}

type BotDriverFactory func(difficulty string, delayMinMs, delayMaxMs int, seed int64) BotDriver

var registeredBotDriverFactory BotDriverFactory

// RegisterBotDriverFactory registers the bot controller constructor at startup.
func RegisterBotDriverFactory(factory BotDriverFactory) {
	registeredBotDriverFactory = factory
}

type MatchResultParticipant struct {
	Seat           int
	Team           int
	ParticipantUID string
	AccountID      string
	Username       string
	AvatarID       string
	IsBot          bool
	BotDifficulty  string
	DeckName       string
	PersonalResult string
	Eliminated     bool
}

type MatchResultRecord struct {
	MatchID         string
	Format          string
	Category        string
	OutcomeType     string
	WinnerTeam      int
	Turns           int
	DurationSeconds int
	StartedAt       time.Time
	EndedAt         time.Time
	Participants    []MatchResultParticipant
}

func (m *Match) SetBotConfig(delayMinMs, delayMaxMs int, seed int64) {
	m.botDelayMinMs = delayMinMs
	m.botDelayMaxMs = delayMaxMs
	m.botSeed = seed
}

func (m *Match) SetAllowBotOnly(allow bool) {
	m.allowBotOnly = allow
}

func (m *Match) SetTutorialMode(enabled bool) {
	m.isTutorial = enabled
	m.disableDecisionTimeout = enabled
	if enabled {
		m.SetTurnTimer(TimerPresetUnlimited, 0)
	}
}

func (m *Match) SetSkipOpening(skip bool) {
	m.skipOpening = skip
}

type ScriptedOpening struct {
	Hand       []string
	Shields    []string
	Mana       []string
	Battlezone []string
	Deck       []string
}

func (m *Match) SetScriptedOpening(seat byte, setup ScriptedOpening) {
	if m == nil || seat < 1 || seat > 4 {
		return
	}
	cp := setup
	m.scriptedOpenings[seat-1] = &cp
}

func (m *Match) HasBots() bool {
	if m == nil {
		return false
	}
	for _, s := range m.Seats {
		if s.IsBot {
			return true
		}
	}
	return false
}

// InitializeBots populates bot seats immediately so they are ready before human sockets join.
func (m *Match) InitializeBots() {
	if m == nil {
		return
	}
	m.joinMu.Lock()
	defer m.joinMu.Unlock()
	if m.IsClosed() {
		return
	}

	anyBot := false
	for i, seat := range m.Seats {
		if !seat.IsBot || seat.UID == "" {
			continue
		}
		anyBot = true
		team, position := i/2, i%2
		if !m.TeamDuel && i == 2 {
			team, position = 1, 0
		}
		if m.Teams[team].Players[position] != nil {
			continue
		}

		turn := byte(i + 1)
		if !m.TeamDuel && i == 2 {
			turn = 2
		}
		player := NewPlayer(m, turn)
		var driver BotDriver
		if registeredBotDriverFactory != nil {
			seed := m.botSeed
			if seed != 0 {
				seed = seed ^ int64(i+1)*0x9e3779b97f4a7c1
			}
			driver = registeredBotDriverFactory(seat.BotDifficulty, m.botDelayMinMs, m.botDelayMaxMs, seed)
		}
		ref := &PlayerReference{
			UID:              seat.UID,
			Username:         seat.Username,
			Avatar:           seat.Avatar,
			AccountID:        seat.AccountID,
			DeckName:         seat.DeckName,
			DeckStr:          strings.Join(seat.Deck, ","),
			IsBot:            true,
			BotDifficulty:    seat.BotDifficulty,
			BotDriver:        driver,
			Player:           player,
			LastPong:         time.Now().Unix(),
			GraceRemainingMs: reconnectGraceDuration.Milliseconds(),
		}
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
		if driver != nil {
			driver.Start(m, ref)
		}
	}

	if anyBot && !m.Started && m.allPlayersReady() {
		m.Broadcast(server.Message{Header: "end_wait"})
		m.eventloop.schedule(m.Start, SequentialEvent)
	}
}

func (m *Match) SetBotThinking(seat byte, name string) {
	if m == nil || m.IsClosed() {
		return
	}
	m.clockMu.Lock()
	m.botThinkingSeat = seat
	m.botThinkingName = name
	m.clockMu.Unlock()
	if m.arenaRules && m.turnGeneration.Load() > 0 {
		m.broadcastTimerSync()
	}
}

func (m *Match) clearBotThinking() {
	if m == nil {
		return
	}
	m.clockMu.Lock()
	changed := m.botThinkingSeat != 0
	m.botThinkingSeat = 0
	m.botThinkingName = ""
	m.clockMu.Unlock()
	if changed && m.arenaRules && !m.IsClosed() && m.turnGeneration.Load() > 0 {
		m.broadcastTimerSync()
	}
}

func (m *Match) IsTutorial() bool {
	return m != nil && m.isTutorial
}

func (m *Match) KickSpectator(uid string) {
	if m == nil || m.IsClosed() || uid == "" {
		return
	}
	m.joinMu.Lock()
	if m.revokedSpectators == nil {
		m.revokedSpectators = make(map[string]bool)
	}
	m.revokedSpectators[uid] = true
	m.joinMu.Unlock()
	if spec, ok := m.spectators.Find(uid); ok {
		m.spectators.Remove(uid)
		if spec.Socket != nil {
			spec.Socket.Send(server.WarningMessage{
				Header:  "error",
				Message: "You were removed from this room by the host.",
			})
			go spec.Socket.Close()
		}
		m.Chat("Server", spec.Username+" was removed by the host")
	}
}

func (m *Match) hasActiveHumansLocked() bool {
	now := time.Now().UnixMilli()
	for _, p := range m.allPlayers() {
		if p == nil || p.IsBot || (p.Player != nil && p.Player.IsEliminated()) {
			continue
		}
		if p.Socket != nil {
			return true
		}
		if p.Disconnected && p.GraceDeadline > now {
			return true
		}
	}
	return false
}

func (m *Match) checkAbandonmentWhenNoHumans() {
	if m == nil || m.IsEnding() || m.allowBotOnly || !m.HasBots() {
		return
	}
	m.joinMu.Lock()
	hasHumans := m.hasActiveHumansLocked()
	m.joinMu.Unlock()
	if !hasHumans {
		m.Chat("Server", "All human players left the match — ending unattended bot match.")
		m.endMatchWithOutcome(nil, "All human players left the match.", "no_contest", false)
	}
}

func (m *Match) BotOpeningChoice(seat byte, phase string, round int, vote byte, pick string) {
	m.joinMu.Lock()
	defer m.joinMu.Unlock()
	if m.opening == nil || m.opening.paused || m.IsEnding() {
		return
	}
	if m.opening.accept(seat, m.TeamDuel, phase, round, vote, pick, time.Now()) {
		m.broadcastOpeningLocked()
		select {
		case m.opening.wake <- struct{}{}:
		default:
		}
	}
}

func (m *Match) BotTurnAction(seat byte, turnID uint64, kind string, cardID string, targetSeat byte) {
	if m == nil || m.IsEnding() {
		return
	}
	if m.arenaRules && (turnID == 0 || m.turnGeneration.Load() != turnID || m.turnExpired()) {
		return
	}
	m.eventloop.schedule(func() {
		if m.IsEnding() {
			return
		}
		if m.arenaRules && (m.turnGeneration.Load() != turnID || m.turnExpired()) {
			return
		}
		ref := m.PlayerRef(m.PlayerByMatchID(seat))
		if ref == nil || !ref.IsBot || ref.Player == nil || ref.Player.IsEliminated() || m.Turn != seat {
			return
		}
		m.clearBotThinking()
		switch kind {
		case "charge_mana":
			m.ChargeMana(ref, cardID)
		case "play_card":
			m.PlayCard(ref, cardID)
		case "attack_player":
			m.AttackPlayer(ref, cardID, targetSeat)
		case "attack_creature":
			m.AttackCreature(ref, cardID, targetSeat)
		case "tap_ability":
			m.TapAbility(ref, cardID)
		case "end_turn":
			m.EndTurn()
		}
	}, SequentialEvent)
}

func (m *Match) BotSubmitAction(seat byte, action PlayerAction) {
	if m == nil || m.IsEnding() {
		return
	}
	p := m.PlayerByMatchID(seat)
	if p == nil || p.IsEliminated() {
		return
	}
	m.clearBotThinking()
	p.submitAction(action)
}

func (m *Match) stepName() string {
	switch m.Step.(type) {
	case *BeginTurnStep:
		return "begin_turn"
	case *UntapStep:
		return "untap"
	case *StartOfTurnStep:
		return "start_of_turn"
	case *DrawStep:
		return "draw"
	case *ChargeStep:
		return "charge"
	case *MainStep:
		return "main"
	case *AttackStep:
		return "attack"
	case *EndStep:
		return "end"
	case *EndOfTurnStep:
		return "end_of_turn"
	default:
		return ""
	}
}

func (m *Match) isTurnInputStep() bool {
	switch m.Step.(type) {
	case *ChargeStep, *MainStep, *AttackStep:
		return true
	default:
		return false
	}
}

func (m *Match) hasActiveDecision() bool {
	m.clockMu.Lock()
	active := m.decisionActive && m.decisionPlayer != nil && !m.decisionPlayer.IsEliminated() && m.decisionPlayer.pendingAction() != nil
	m.clockMu.Unlock()
	if active {
		return true
	}
	for _, p := range m.allPlayers() {
		if p != nil && p.Player != nil && !p.Player.IsEliminated() && p.Player.pendingAction() != nil {
			return true
		}
	}
	return false
}

// LatestBotView returns the latest immutable cached BotMatchView snapshot
// for seat without reading live mutable match state concurrently.
func (m *Match) LatestBotView(seat byte) *BotMatchView {
	if m == nil || int(seat) >= len(m.cachedBotViews) {
		return nil
	}
	m.botViewsMu.RLock()
	view := m.cachedBotViews[seat]
	m.botViewsMu.RUnlock()
	return view
}

// BuildBotView constructs an immutable, hidden-information-safe snapshot for seat
// and stores it in the per-match cache for race-free external reads. Must be called
// from the match event loop goroutine.
func (m *Match) BuildBotView(seat byte) *BotMatchView {
	if m == nil || m.IsEnding() {
		return nil
	}
	self := m.PlayerByMatchID(seat)
	if self == nil {
		return nil
	}
	_, isAttackStep := m.Step.(*AttackStep)

	view := &BotMatchView{
		MatchID:        m.ID,
		TurnID:         m.turnGeneration.Load(),
		MySeat:         seat,
		MyTeam:         m.teamForPlayer(self),
		ActiveSeat:     m.Turn,
		Step:           m.stepName(),
		TeamDuel:       m.TeamDuel,
		HasChargedMana: self.HasChargedMana,
		CanChargeMana:  self.CanChargeMana,
		HasAttacked:    m.Turn == self.Turn && isAttackStep,
		Me:             m.buildBotPlayerView(self, true),
	}
	if tm := m.teammate(self); tm != nil && tm.Player != nil {
		pv := m.buildBotPlayerView(tm.Player, false)
		view.Teammate = &pv
	}
	for _, opp := range m.Opponents(self) {
		view.Opponents = append(view.Opponents, m.buildBotPlayerView(opp, false))
	}
	if int(seat) < len(m.cachedBotViews) {
		m.botViewsMu.Lock()
		m.cachedBotViews[seat] = view
		m.botViewsMu.Unlock()
	}
	return view
}

func (m *Match) buildBotPlayerView(p *Player, includePrivate bool) BotPlayerView {
	p.mutex.Lock()
	deckCount := len(p.deck)
	handCount := len(p.hand)
	shieldCount := len(p.shieldzone)
	handSnap := append([]*Card(nil), p.hand...)
	bzSnap := append([]*Card(nil), p.battlezone...)
	manaSnap := append([]*Card(nil), p.manazone...)
	graveSnap := append([]*Card(nil), p.graveyard...)
	shieldSnap := append([]*Card(nil), p.shieldzone...)
	p.mutex.Unlock()

	pv := BotPlayerView{
		Seat:        p.Turn,
		Team:        m.teamForPlayer(p),
		Username:    p.Username(),
		Eliminated:  p.IsEliminated(),
		DeckCount:   deckCount,
		HandCount:   handCount,
		ShieldCount: shieldCount,
	}
	if ref := m.PlayerRef(p); ref != nil {
		pv.UID = ref.UID
	}

	untappedMana := make([]*Card, 0, len(manaSnap))
	for _, c := range manaSnap {
		if !c.Tapped {
			untappedMana = append(untappedMana, c)
		}
	}

	toBotCard := func(c *Card, checkPlayable bool) BotCardView {
		canPlay := false
		if checkPlayable && includePrivate {
			canPlay = p.CanPlayCard(c, untappedMana)
		}
		isCreature := c.HasCondition(cnd.Creature) || len(c.Family) > 0
		isSpell := c.HasCondition(cnd.Spell) || (!isCreature && len(c.Family) == 0)
		cv := BotCardView{
			ID:                 c.ID,
			ImageID:            c.ImageID,
			Name:               c.Name,
			Civs:               append([]string(nil), c.Civs...),
			ManaRequirement:    append([]string(nil), c.ManaRequirement...),
			Family:             append([]string(nil), c.Family...),
			ManaCost:           c.EffectiveManaCost(),
			BasePower:          c.Power,
			Tapped:             c.Tapped,
			ShieldFaceUp:       c.ShieldFaceUp,
			CanPlay:            canPlay,
			SummoningSick:      c.HasCondition(cnd.SummoningSickness) && !c.HasCondition(cnd.SpeedAttacker),
			IsCreature:         isCreature,
			IsSpell:            isSpell,
			IsEvolution:        c.HasCondition(cnd.Evolution),
			IsBlocker:          c.HasCondition(cnd.Blocker),
			IsSpeedAttacker:    c.HasCondition(cnd.SpeedAttacker),
			IsSlayer:           c.HasCondition(cnd.Slayer),
			IsShieldTrigger:    c.HasCondition(cnd.ShieldTrigger),
			DoubleBreaker:      c.HasCondition(cnd.DoubleBreaker),
			TripleBreaker:      c.HasCondition(cnd.TripleBreaker),
			CantAttackPlayer:   c.HasCondition(cnd.CantAttackPlayers),
			CantAttackCreature: c.HasCondition(cnd.CantAttackCreatures),
			CantBeBlocked:      c.HasCondition(cnd.CantBeBlocked),
			CantBeAttacked:     c.HasCondition(cnd.CantBeAttacked),
			HasTapAbility:      c.HasCondition(cnd.TapAbility),
		}
		if c.Zone == BATTLEZONE && isCreature {
			cv.CurrentPower = m.GetPower(c, false)
			cv.AttackingPower = m.GetPower(c, true)
		} else {
			cv.CurrentPower = c.Power
			cv.AttackingPower = c.Power
		}
		return cv
	}

	if includePrivate {
		pv.Hand = make([]BotCardView, 0, len(handSnap))
		for _, c := range handSnap {
			pv.Hand = append(pv.Hand, toBotCard(c, true))
		}
	}
	pv.Battlezone = make([]BotCardView, 0, len(bzSnap))
	for _, c := range bzSnap {
		pv.Battlezone = append(pv.Battlezone, toBotCard(c, false))
	}
	pv.Manazone = make([]BotCardView, 0, len(manaSnap))
	for _, c := range manaSnap {
		pv.Manazone = append(pv.Manazone, toBotCard(c, false))
	}
	pv.Graveyard = make([]BotCardView, 0, len(graveSnap))
	for _, c := range graveSnap {
		pv.Graveyard = append(pv.Graveyard, toBotCard(c, false))
	}
	for _, c := range shieldSnap {
		if c.ShieldFaceUp {
			pv.FaceUpShields = append(pv.FaceUpShields, toBotCard(c, false))
		}
	}
	return pv
}

func (m *Match) notifyActiveBotForTurn() {
	if m == nil || m.IsEnding() || !m.Started || !m.isTurnInputStep() || m.hasActiveDecision() {
		return
	}
	cur := m.CurrentPlayer()
	if cur == nil || !cur.IsBot || cur.BotDriver == nil || cur.Player == nil || cur.Player.IsEliminated() {
		return
	}
	view := m.BuildBotView(cur.Player.Turn)
	if view == nil {
		return
	}
	cur.BotDriver.OnTurnUpdate(m, cur, view)
}

func (m *Match) matchCategory() string {
	if m.isTutorial {
		return "tutorial"
	}
	botCount := 0
	beginnerBots := 0
	defaultBots := 0
	mixedTeam := false
	for team := 0; team < 2; team++ {
		hasHuman := false
		hasBot := false
		for seat := 0; seat < 2; seat++ {
			ref := m.Teams[team].Players[seat]
			if ref == nil {
				continue
			}
			if ref.IsBot {
				hasBot = true
				botCount++
				if strings.EqualFold(ref.BotDifficulty, "beginner") {
					beginnerBots++
				} else {
					defaultBots++
				}
			} else {
				hasHuman = true
			}
		}
		if m.TeamDuel && hasHuman && hasBot {
			mixedTeam = true
		}
	}
	if botCount == 0 {
		if m.TeamDuel {
			return "pvp_2v2"
		}
		return "pvp_1v1"
	}
	if mixedTeam {
		return "mixed_teams"
	}
	if beginnerBots > 0 && defaultBots > 0 {
		return "bot_mixed"
	}
	if beginnerBots > 0 {
		return "bot_beginner"
	}
	return "bot_default"
}

func (m *Match) buildMatchResultRecord(duel DuelRecord, outcomeType string) MatchResultRecord {
	endedAt := time.Unix(duel.Ended, 0).UTC()
	startedAt := time.Unix(duel.Started, 0).UTC()
	if duel.Started <= 0 {
		startedAt = endedAt
	}
	dur := int(max(int64(0), duel.Ended-duel.Started))
	format := "1v1"
	if m.TeamDuel {
		format = "2v2"
	}
	winnerTeam := m.winnerTeam(duel.Winner)
	if outcomeType == "" {
		if winnerTeam < 0 {
			outcomeType = "no_contest"
		} else if duel.WonByDisconnect {
			outcomeType = "forfeit"
		} else {
			outcomeType = "normal"
		}
	}

	refs := m.allPlayers()
	participants := make([]MatchResultParticipant, 0, len(refs))
	for _, ref := range refs {
		if ref == nil || ref.Player == nil {
			continue
		}
		team := m.teamForPlayer(ref.Player)
		personal := "no_contest"
		if winnerTeam >= 0 {
			if team == winnerTeam {
				personal = "victory"
			} else if outcomeType == "forfeit" && ref.Disconnected {
				personal = "forfeit"
			} else if outcomeType == "surrender" && ref.Resigned {
				personal = "forfeit"
			} else {
				personal = "defeat"
			}
		}
		participants = append(participants, MatchResultParticipant{
			Seat:           int(ref.Player.Turn),
			Team:           team,
			ParticipantUID: ref.UID,
			AccountID:      ref.AccountID,
			Username:       ref.Username,
			AvatarID:       ref.Avatar,
			IsBot:          ref.IsBot,
			BotDifficulty:  ref.BotDifficulty,
			DeckName:       ref.DeckName,
			PersonalResult: personal,
			Eliminated:     ref.Player.IsEliminated(),
		})
	}
	sort.Slice(participants, func(i, j int) bool { return participants[i].Seat < participants[j].Seat })

	return MatchResultRecord{
		MatchID:         duel.UID,
		Format:          format,
		Category:        m.matchCategory(),
		OutcomeType:     outcomeType,
		WinnerTeam:      winnerTeam,
		Turns:           duel.Turns,
		DurationSeconds: dur,
		StartedAt:       startedAt,
		EndedAt:         endedAt,
		Participants:    participants,
	}
}

// MarshalJSON helper for action prompt debugging if needed
func marshalActionDebug(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%T", v)
	}
	return string(b)
}

// ScriptedDeckOrder sets exact card order for tutorial scenarios (top of deck is index 0).
func (m *Match) ScriptPlayerOpening(seat byte, handUIDs []string, shieldUIDs []string, deckUIDs []string) error {
	return m.applyScriptedPlayerState(seat, ScriptedOpening{Hand: handUIDs, Shields: shieldUIDs, Deck: deckUIDs})
}

func (m *Match) applyScriptedOpenings() {
	for i := range m.scriptedOpenings {
		setup := m.scriptedOpenings[i]
		if setup == nil {
			continue
		}
		_ = m.applyScriptedPlayerState(byte(i+1), *setup)
	}
}

func (m *Match) applyScriptedPlayerState(seat byte, setup ScriptedOpening) error {
	p := m.PlayerByMatchID(seat)
	if p == nil {
		return fmt.Errorf("seat %d not found", seat)
	}
	p.mutex.Lock()
	defer p.mutex.Unlock()
	if len(setup.Hand) > 0 {
		p.hand = nil
		for _, uid := range setup.Hand {
			c, err := NewCard(p, uid)
			if err != nil {
				return err
			}
			c.Zone = HAND
			p.hand = append(p.hand, c)
		}
	}
	if len(setup.Shields) > 0 {
		p.shieldzone = nil
		p.ShieldMap = make(map[string]int)
		p.ShieldCounter = 0
		for _, uid := range setup.Shields {
			c, err := NewCard(p, uid)
			if err != nil {
				return err
			}
			c.Zone = SHIELDZONE
			p.ShieldCounter++
			p.ShieldMap[c.ID] = p.ShieldCounter
			p.shieldzone = append(p.shieldzone, c)
		}
	}
	if len(setup.Mana) > 0 {
		p.manazone = nil
		for _, uid := range setup.Mana {
			c, err := NewCard(p, uid)
			if err != nil {
				return err
			}
			c.Zone = MANAZONE
			p.manazone = append(p.manazone, c)
		}
	}
	if len(setup.Battlezone) > 0 {
		p.battlezone = nil
		for _, uid := range setup.Battlezone {
			c, err := NewCard(p, uid)
			if err != nil {
				return err
			}
			c.Zone = BATTLEZONE
			p.battlezone = append(p.battlezone, c)
		}
	}
	if len(setup.Deck) > 0 {
		p.deck = nil
		for _, uid := range setup.Deck {
			c, err := NewCard(p, uid)
			if err != nil {
				return err
			}
			c.Zone = DECK
			p.deck = append(p.deck, c)
		}
	}
	return nil
}

// Ensure RNG helper is imported cleanly.
var _ = rand.Intn

// DebugState returns a brief summary of match state for diagnostic tests.
func (m *Match) DebugState() string {
	if m == nil {
		return "nil"
	}
	m.joinMu.Lock()
	openPhase := ""
	openRound := 0
	if m.opening != nil {
		openPhase = m.opening.phase
		openRound = m.opening.round
	}
	m.joinMu.Unlock()
	var pendingDesc []string
	for _, ref := range m.allPlayers() {
		if ref != nil && ref.Player != nil {
			if pa := ref.Player.pendingAction(); pa != nil {
				pendingDesc = append(pendingDesc, fmt.Sprintf("seat%d(elim=%v):%s", ref.Player.Turn, ref.Player.IsEliminated(), marshalActionDebug(pa)))
			}
		}
	}
	return fmt.Sprintf("started=%v opening=%s(%d) turn=%d activeSeat=%d step=%s pending=%v",
		m.Started, openPhase, openRound, int(m.turnsPlayed.Load()), m.currentTurn(), m.stepName(), pendingDesc)
}
