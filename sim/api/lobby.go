package api

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"duel-masters/game/match"
	"duel-masters/internal"

	"github.com/golang-jwt/jwt/v5"
	"github.com/ventu-io/go-shortid"
)

const (
	lobbyTokenLifetime          = 24 * time.Hour
	duelTokenLifetime           = 12 * time.Hour
	maxUsernameLength           = 24
	maxAvatarIDLength           = 32
	roomDeckSize                = 40
	maxCopiesPerCard            = 4
	roomMode1v1                 = "1v1"
	roomMode2v2                 = "2v2"
	defaultMaxSpectators        = 8
	maxAllowedSpectators        = 16
	roomInactivityTimeout       = 5 * time.Minute
	roomInactivityWarningWindow = 60 * time.Second
	closedNoticeRetention       = 15 * time.Minute
)

// lobbySeat is a player waiting in or playing a room. Decks stay on the server
// until the match is created and are never exposed through the public room view.
type lobbySeat struct {
	UID           string
	AccountID     string
	Username      string
	Avatar        string
	Deck          []string
	DeckName      string
	Ready         bool
	IsBot         bool
	BotDifficulty string
	BotDeckID     string
	JoinedAt      time.Time
}

type lobbySpectator struct {
	UID       string
	AccountID string
	Username  string
	Avatar    string
	LastDeck  []string
	JoinedAt  time.Time
}

type lobbySwapRequest struct {
	ID        string
	FromUID   string
	FromName  string
	ToUID     string
	ToName    string
	CreatedAt time.Time
}

type closedRoomNotice struct {
	Message  string
	ClosedAt time.Time
}

// lobbyRoom is an in-memory room that persists across matches until everyone
// leaves or the lobby becomes inactive.
type lobbyRoom struct {
	ID                     string
	Name                   string
	Mode                   string
	Public                 bool
	TurnTimer              string
	TurnDuration           time.Duration
	AllowSpectators        bool
	SpectatorRevealHands   bool
	MaxSpectators          int
	AllowHumansReplaceBots bool
	CreatorIP              string
	HostID                 string
	CreatedAt              time.Time
	LastActivityAt         time.Time
	Seats                  [4]*lobbySeat
	Spectators             []*lobbySpectator
	PendingSwap            *lobbySwapRequest
	KickedNotices          map[string]string
	RevokedAccounts        map[string]time.Time
	Started                bool
	MatchID                string
	StartedAt              time.Time
}

func (r *lobbyRoom) maxPlayers() int {
	if r != nil && r.Mode == roomMode1v1 {
		return 2
	}
	return 4
}

func normalizeRoomMode(raw string) (string, error) {
	mode := strings.ToLower(strings.TrimSpace(raw))
	switch mode {
	case "", roomMode2v2:
		return roomMode2v2, nil
	case roomMode1v1:
		return roomMode1v1, nil
	default:
		return "", errors.New("room mode must be 1v1 or 2v2")
	}
}

func normalizeAvatar(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > maxAvatarIDLength {
		return "default"
	}
	for _, r := range trimmed {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_') {
			return "default"
		}
	}
	return trimmed
}

// Lobby owns all room state behind a single mutex. Match creation is quick and
// non-blocking, so it is safe to do while the lock is held.
type Lobby struct {
	mu            sync.Mutex
	rooms         map[string]*lobbyRoom
	closedNotices map[string]closedRoomNotice
	cfg           internal.RuntimeConfig
}

type lobbySeatView struct {
	Seat          int    `json:"seat"`
	Team          int    `json:"team"`
	Username      string `json:"username,omitempty"`
	Avatar        string `json:"avatar,omitempty"`
	Occupied      bool   `json:"occupied"`
	Ready         bool   `json:"ready"`
	IsHost        bool   `json:"isHost"`
	IsYou         bool   `json:"isYou"`
	IsBot         bool   `json:"isBot,omitempty"`
	BotDifficulty string `json:"botDifficulty,omitempty"`
	BotDeckID     string `json:"botDeckId,omitempty"`
	DeckName      string `json:"deckName,omitempty"`
}

type lobbySpectatorView struct {
	Username string `json:"username"`
	Avatar   string `json:"avatar,omitempty"`
	IsHost   bool   `json:"isHost"`
	IsYou    bool   `json:"isYou"`
}

type lobbySwapView struct {
	ID         string `json:"id"`
	FromName   string `json:"fromName"`
	ToName     string `json:"toName"`
	IsIncoming bool   `json:"isIncoming"`
	IsOutgoing bool   `json:"isOutgoing"`
}

type lobbyRoomView struct {
	ID                       string               `json:"id"`
	Name                     string               `json:"name"`
	Mode                     string               `json:"mode"`
	Public                   bool                 `json:"public"`
	TurnTimer                string               `json:"turnTimer"`
	TurnDurationSeconds      int                  `json:"turnDurationSeconds"`
	AllowSpectators          bool                 `json:"allowSpectators"`
	SpectatorRevealHands     bool                 `json:"spectatorRevealHands"`
	AllowHumansReplaceBots   bool                 `json:"allowHumansReplaceBots"`
	MaxSpectators            int                  `json:"maxSpectators"`
	MaxPlayers               int                  `json:"maxPlayers"`
	Started                  bool                 `json:"started"`
	MatchID                  string               `json:"matchId,omitempty"`
	Expired                  bool                 `json:"expired,omitempty"`
	Kicked                   bool                 `json:"kicked,omitempty"`
	ClosedReason             string               `json:"closedReason,omitempty"`
	InactivityWarningSeconds int                  `json:"inactivityWarningSeconds,omitempty"`
	Seats                    []lobbySeatView      `json:"seats"`
	Spectators               []lobbySpectatorView `json:"spectators"`
	SpectatorCount           int                  `json:"spectatorCount"`
	PlayerCount              int                  `json:"playerCount"`
	HumanCount               int                  `json:"humanCount"`
	BotCount                 int                  `json:"botCount"`
	YourSeat                 int                  `json:"yourSeat"`
	YourRole                 string               `json:"yourRole,omitempty"`
	IsSpectator              bool                 `json:"isSpectator,omitempty"`
	IsReady                  bool                 `json:"isReady,omitempty"`
	YourDeck                 []string             `json:"yourDeck,omitempty"`
	IsHost                   bool                 `json:"isHost"`
	PendingSwap              *lobbySwapView       `json:"pendingSwap,omitempty"`
	CreatedAt                int64                `json:"createdAt"`
}

type lobbySession struct {
	RoomID   string `json:"roomId"`
	ID       string `json:"id"`
	Username string `json:"username"`
	Avatar   string `json:"avatar,omitempty"`
	Kind     string `json:"kind"`
	jwt.RegisteredClaims
}

func newLobby() *Lobby {
	return newLobbyWithConfig(internal.LoadRuntimeConfig())
}

func newLobbyWithConfig(cfg internal.RuntimeConfig) *Lobby {
	return &Lobby{
		rooms:         make(map[string]*lobbyRoom),
		closedNotices: make(map[string]closedRoomNotice),
		cfg:           cfg,
	}
}

func (l *Lobby) startCleanupTicker(stop <-chan struct{}) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case now := <-ticker.C:
			l.mu.Lock()
			l.pruneLocked(now)
			l.mu.Unlock()
		}
	}
}

func (l *Lobby) touchRoomLocked(room *lobbyRoom, now time.Time) {
	if room != nil {
		room.LastActivityAt = now
	}
}

type createRoomOptions struct {
	AccountID              string
	CreatorIP              string
	Username               string
	Avatar                 string
	Deck                   []string
	DeckName               string
	Mode                   string
	Public                 bool
	TurnTimer              string
	TurnDuration           time.Duration
	AllowSpectators        bool
	SpectatorRevealHands   bool
	AllowHumansReplaceBots bool
	MaxSpectators          int
}

func (l *Lobby) createWithOptions(opts createRoomOptions) (*lobbyRoom, *lobbySeat) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	l.pruneLocked(now)

	mode := opts.Mode
	if mode != roomMode1v1 {
		mode = roomMode2v2
	}
	timerPreset := opts.TurnTimer
	timerDur := opts.TurnDuration
	if timerPreset == "" {
		timerPreset = match.TimerPresetDefault
		timerDur = 90 * time.Second
	}
	maxSpecs := opts.MaxSpectators
	if maxSpecs <= 0 || maxSpecs > maxAllowedSpectators {
		maxSpecs = defaultMaxSpectators
	}

	id := ""
	for id == "" || l.rooms[id] != nil {
		generated, err := shortid.Generate()
		if err != nil || generated == "" {
			generated = randomID()
		}
		id = generated
	}

	avatar := normalizeAvatar(opts.Avatar)
	deck := cloneDeck(opts.Deck)
	seat := &lobbySeat{
		UID:       "u-" + randomID(),
		AccountID: opts.AccountID,
		Username:  opts.Username,
		Avatar:    avatar,
		Deck:      deck,
		DeckName:  strings.TrimSpace(opts.DeckName),
		Ready:     len(deck) == roomDeckSize,
		JoinedAt:  now,
	}
	room := &lobbyRoom{
		ID:                     id,
		Name:                   fmt.Sprintf("%s's %s room", opts.Username, mode),
		Mode:                   mode,
		Public:                 opts.Public,
		TurnTimer:              timerPreset,
		TurnDuration:           timerDur,
		AllowSpectators:        opts.AllowSpectators,
		SpectatorRevealHands:   opts.SpectatorRevealHands,
		AllowHumansReplaceBots: opts.AllowHumansReplaceBots,
		MaxSpectators:          maxSpecs,
		CreatorIP:              opts.CreatorIP,
		HostID:                 seat.UID,
		KickedNotices:          make(map[string]string),
		RevokedAccounts:        make(map[string]time.Time),
		CreatedAt:              now,
		LastActivityAt:         now,
	}
	room.Seats[0] = seat
	l.rooms[id] = room
	return room, seat
}

// PublicRoomSummary deliberately omits tokens, decks, seat IDs and match data.
type publicRoomSummary struct {
	ID                     string   `json:"id"`
	Name                   string   `json:"name"`
	Mode                   string   `json:"mode"`
	TurnTimer              string   `json:"turnTimer"`
	TurnDurationSeconds    int      `json:"turnDurationSeconds"`
	HostAvatar             string   `json:"hostAvatar,omitempty"`
	AllowSpectators        bool     `json:"allowSpectators"`
	AllowHumansReplaceBots bool     `json:"allowHumansReplaceBots"`
	SpectatorCount         int      `json:"spectatorCount"`
	MaxSpectators          int      `json:"maxSpectators"`
	PlayerCount            int      `json:"playerCount"`
	HumanCount             int      `json:"humanCount"`
	BotCount               int      `json:"botCount"`
	BotDifficulties        []string `json:"botDifficulties,omitempty"`
	MaxPlayers             int      `json:"maxPlayers"`
	CreatedAt              int64    `json:"createdAt"`
}

func (l *Lobby) publicRooms() []publicRoomSummary {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.pruneLocked(time.Now())
	result := make([]publicRoomSummary, 0)
	for _, room := range l.rooms {
		humans := occupiedHumanSeats(room)
		bots, botDiffs := roomBotSummary(room)
		count := humans + bots
		hasJoinableSlot := count < room.maxPlayers() || (room.AllowHumansReplaceBots && bots > 0)
		if !room.Public || room.Started || humans == 0 || !hasJoinableSlot {
			continue
		}
		hostAvatar := ""
		if hostSeat := findSeatByUID(room, room.HostID); hostSeat != nil {
			hostAvatar = hostSeat.Avatar
		} else if hostSpec := findSpectator(room, room.HostID); hostSpec != nil {
			hostAvatar = hostSpec.Avatar
		}
		result = append(result, publicRoomSummary{
			ID:                     room.ID,
			Name:                   room.Name,
			Mode:                   room.Mode,
			TurnTimer:              room.TurnTimer,
			TurnDurationSeconds:    int(room.TurnDuration / time.Second),
			HostAvatar:             hostAvatar,
			AllowSpectators:        room.AllowSpectators,
			AllowHumansReplaceBots: room.AllowHumansReplaceBots,
			SpectatorCount:         len(room.Spectators),
			MaxSpectators:          room.MaxSpectators,
			PlayerCount:            count,
			HumanCount:             humans,
			BotCount:               bots,
			BotDifficulties:        botDiffs,
			MaxPlayers:             room.maxPlayers(),
			CreatedAt:              room.CreatedAt.Unix(),
		})
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].CreatedAt == result[j].CreatedAt {
			return result[i].ID < result[j].ID
		}
		return result[i].CreatedAt > result[j].CreatedAt
	})
	return result
}

func (l *Lobby) pruneLocked(now time.Time) {
	for id, notice := range l.closedNotices {
		if now.Sub(notice.ClosedAt) > closedNoticeRetention {
			delete(l.closedNotices, id)
		}
	}
	for id, room := range l.rooms {
		if room.Started {
			if now.Sub(room.StartedAt) > 24*time.Hour {
				delete(l.rooms, id)
			}
			continue
		}
		lastActive := room.LastActivityAt
		if lastActive.IsZero() {
			lastActive = room.CreatedAt
		}
		if now.Sub(lastActive) >= roomInactivityTimeout {
			delete(l.rooms, id)
			l.closedNotices[id] = closedRoomNotice{
				Message:  "This room has been closed due to inactivity.",
				ClosedAt: now,
			}
		}
	}
}

func (l *Lobby) resetAfterMatch(roomID, matchID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	room := l.rooms[roomID]
	if room == nil || room.MatchID != matchID {
		return
	}
	room.Started = false
	room.MatchID = ""
	room.PendingSwap = nil
	room.LastActivityAt = time.Now()
	for i := 0; i < len(room.Seats); i++ {
		if room.Seats[i] != nil {
			room.Seats[i].Ready = room.Seats[i].IsBot && len(room.Seats[i].Deck) == roomDeckSize
		}
	}
}

func (l *Lobby) viewLocked(room *lobbyRoom, viewerID string) lobbyRoomView {
	now := time.Now()
	maxPlayers := room.maxPlayers()
	mode := room.Mode
	if mode != roomMode1v1 {
		mode = roomMode2v2
	}
	timerPreset := room.TurnTimer
	if timerPreset == "" {
		timerPreset = match.TimerPresetDefault
	}
	warningSec := 0
	if !room.Started {
		lastActive := room.LastActivityAt
		if lastActive.IsZero() {
			lastActive = room.CreatedAt
		}
		remaining := roomInactivityTimeout - now.Sub(lastActive)
		if remaining > 0 && remaining <= roomInactivityWarningWindow {
			warningSec = int((remaining + time.Second - 1) / time.Second)
		}
	}
	view := lobbyRoomView{
		ID:                       room.ID,
		Name:                     room.Name,
		Mode:                     mode,
		Public:                   room.Public,
		TurnTimer:                timerPreset,
		TurnDurationSeconds:      int(room.TurnDuration / time.Second),
		AllowSpectators:          room.AllowSpectators,
		SpectatorRevealHands:     room.SpectatorRevealHands,
		AllowHumansReplaceBots:   room.AllowHumansReplaceBots,
		MaxSpectators:            room.MaxSpectators,
		MaxPlayers:               maxPlayers,
		Started:                  room.Started,
		MatchID:                  room.MatchID,
		InactivityWarningSeconds: warningSec,
		YourSeat:                 0,
		IsHost:                   viewerID != "" && room.HostID == viewerID,
		CreatedAt:                room.CreatedAt.Unix(),
		Seats:                    make([]lobbySeatView, 0, maxPlayers),
		Spectators:               make([]lobbySpectatorView, 0, len(room.Spectators)),
		SpectatorCount:           len(room.Spectators),
	}
	for i := 0; i < maxPlayers; i++ {
		seat := room.Seats[i]
		team := i / 2
		if mode == roomMode1v1 {
			team = i
		}
		seatView := lobbySeatView{Seat: i + 1, Team: team}
		if seat != nil {
			seatView.Username = seat.Username
			seatView.Avatar = seat.Avatar
			seatView.Occupied = true
			seatView.Ready = (seat.IsBot || seat.Ready) && len(seat.Deck) == roomDeckSize
			seatView.IsHost = !seat.IsBot && seat.UID == room.HostID
			seatView.IsYou = viewerID != "" && seat.UID == viewerID
			seatView.IsBot = seat.IsBot
			seatView.BotDifficulty = seat.BotDifficulty
			seatView.BotDeckID = seat.BotDeckID
			seatView.DeckName = seat.DeckName
			view.PlayerCount++
			if seat.IsBot {
				view.BotCount++
			} else {
				view.HumanCount++
			}
			if seatView.IsYou {
				view.YourSeat = i + 1
				view.YourRole = "player"
				view.IsReady = seatView.Ready
				view.IsHost = seatView.IsHost
				view.YourDeck = cloneDeck(seat.Deck)
			}
		}
		view.Seats = append(view.Seats, seatView)
	}
	for _, spec := range room.Spectators {
		if spec == nil {
			continue
		}
		isYou := viewerID != "" && spec.UID == viewerID
		if isYou {
			view.YourRole = "spectator"
			view.IsSpectator = true
			if len(spec.LastDeck) > 0 {
				view.YourDeck = cloneDeck(spec.LastDeck)
			}
		}
		view.Spectators = append(view.Spectators, lobbySpectatorView{
			Username: spec.Username,
			Avatar:   spec.Avatar,
			IsHost:   spec.UID == room.HostID,
			IsYou:    isYou,
		})
	}
	if room.PendingSwap != nil && viewerID != "" && (room.PendingSwap.FromUID == viewerID || room.PendingSwap.ToUID == viewerID) {
		view.PendingSwap = &lobbySwapView{
			ID:         room.PendingSwap.ID,
			FromName:   room.PendingSwap.FromName,
			ToName:     room.PendingSwap.ToName,
			IsIncoming: room.PendingSwap.ToUID == viewerID,
			IsOutgoing: room.PendingSwap.FromUID == viewerID,
		}
	}
	return view
}

func findSeat(room *lobbyRoom, uid string) int {
	for i := 0; i < room.maxPlayers(); i++ {
		seat := room.Seats[i]
		if seat != nil && seat.UID == uid {
			return i
		}
	}
	return -1
}

func findSeatByUID(room *lobbyRoom, uid string) *lobbySeat {
	for i := 0; i < room.maxPlayers(); i++ {
		if room.Seats[i] != nil && room.Seats[i].UID == uid {
			return room.Seats[i]
		}
	}
	return nil
}

func findSeatByName(room *lobbyRoom, username string) int {
	for i := 0; i < room.maxPlayers(); i++ {
		seat := room.Seats[i]
		if seat != nil && strings.EqualFold(seat.Username, username) {
			return i
		}
	}
	return -1
}

func findSpectator(room *lobbyRoom, uid string) *lobbySpectator {
	for _, spec := range room.Spectators {
		if spec != nil && spec.UID == uid {
			return spec
		}
	}
	return nil
}

func findSpectatorIndex(room *lobbyRoom, uid string) int {
	for i, spec := range room.Spectators {
		if spec != nil && spec.UID == uid {
			return i
		}
	}
	return -1
}

func findSpectatorByName(room *lobbyRoom, username string) int {
	for i, spec := range room.Spectators {
		if spec != nil && strings.EqualFold(spec.Username, username) {
			return i
		}
	}
	return -1
}

func nameInRoom(room *lobbyRoom, username string, excludeUID string) bool {
	for i := 0; i < room.maxPlayers(); i++ {
		if seat := room.Seats[i]; seat != nil && seat.UID != excludeUID && strings.EqualFold(seat.Username, username) {
			return true
		}
	}
	for _, spec := range room.Spectators {
		if spec != nil && spec.UID != excludeUID && strings.EqualFold(spec.Username, username) {
			return true
		}
	}
	return false
}

func occupiedSeats(room *lobbyRoom) int {
	count := 0
	for i := 0; i < room.maxPlayers(); i++ {
		if room.Seats[i] != nil {
			count++
		}
	}
	return count
}

func occupiedHumanSeats(room *lobbyRoom) int {
	count := 0
	for i := 0; i < room.maxPlayers(); i++ {
		if room.Seats[i] != nil && !room.Seats[i].IsBot {
			count++
		}
	}
	return count
}

func roomBotSummary(room *lobbyRoom) (int, []string) {
	count := 0
	var diffs []string
	seen := map[string]bool{}
	for i := 0; i < room.maxPlayers(); i++ {
		s := room.Seats[i]
		if s != nil && s.IsBot {
			count++
			if s.BotDifficulty != "" && !seen[s.BotDifficulty] {
				seen[s.BotDifficulty] = true
				diffs = append(diffs, s.BotDifficulty)
			}
		}
	}
	return count, diffs
}

func (l *Lobby) totalActiveBotsLocked() int {
	total := 0
	for _, r := range l.rooms {
		b, _ := roomBotSummary(r)
		total += b
	}
	return total
}

func (l *Lobby) roomsForIPLocked(ip string) int {
	if ip == "" {
		return 0
	}
	count := 0
	for _, r := range l.rooms {
		if r.CreatorIP == ip {
			count++
		}
	}
	return count
}

func clearPendingSwapForUID(room *lobbyRoom, uid string) {
	if room.PendingSwap != nil && (room.PendingSwap.FromUID == uid || room.PendingSwap.ToUID == uid) {
		room.PendingSwap = nil
	}
}

func promoteHostLocked(room *lobbyRoom) {
	room.HostID = ""
	for i := 0; i < room.maxPlayers(); i++ {
		if seat := room.Seats[i]; seat != nil && !seat.IsBot {
			room.HostID = seat.UID
			room.Name = seat.Username + "'s " + room.Mode + " room"
			return
		}
	}
	for _, spec := range room.Spectators {
		if spec != nil {
			room.HostID = spec.UID
			room.Name = spec.Username + "'s " + room.Mode + " room"
			return
		}
	}
}

func cloneDeck(deck []string) []string {
	if len(deck) == 0 {
		return nil
	}
	cloned := make([]string, len(deck))
	copy(cloned, deck)
	return cloned
}

func randomID() string {
	buf := make([]byte, 9)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}

// normalizeUsername trims and validates a display name. Names are display-only
// and unique within a room; there are no accounts.
func normalizeUsername(raw string) (string, error) {
	name := strings.Join(strings.Fields(strings.TrimSpace(raw)), " ")
	if name == "" {
		return "", errors.New("choose a player name")
	}
	if utf8.RuneCountInString(name) > maxUsernameLength {
		return "", fmt.Errorf("player names are limited to %d characters", maxUsernameLength)
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", errors.New("player name contains invalid characters")
		}
	}
	switch strings.ToLower(name) {
	case "server", "spectator":
		return "", errors.New("that player name is reserved")
	}
	return name, nil
}

// validateLobbyDeck applies exactly the rules used by the simulator's match
// creation endpoint: 40 known cards, no more than four copies of any card.
func validateLobbyDeck(deck []string) error {
	if len(deck) != roomDeckSize {
		return fmt.Errorf("a deck must contain exactly %d cards (currently %d)", roomDeckSize, len(deck))
	}
	copies := make(map[string]int, roomDeckSize)
	for _, raw := range deck {
		id := strings.TrimSpace(raw)
		if id == "" {
			return errors.New("the deck contains an empty card id")
		}
		if _, err := match.CardCtor(id); err != nil {
			return fmt.Errorf("the deck contains an unknown card (%s)", id)
		}
		copies[id]++
		if copies[id] > maxCopiesPerCard {
			return fmt.Errorf("a deck can contain at most %d copies of a card", maxCopiesPerCard)
		}
	}
	return nil
}

func jwtSecret() ([]byte, error) {
	secret := os.Getenv("secret")
	if secret == "" {
		return nil, errors.New("server signing secret is not configured")
	}
	return []byte(secret), nil
}

func signLobbyToken(roomID, uid, username, avatar string) (string, error) {
	key, err := jwtSecret()
	if err != nil {
		return "", err
	}
	now := time.Now()
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, lobbySession{
		RoomID:   roomID,
		ID:       uid,
		Username: username,
		Avatar:   normalizeAvatar(avatar),
		Kind:     "room",
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(lobbyTokenLifetime)),
			Subject:   uid,
		},
	})
	return token.SignedString(key)
}

func parseLobbyToken(raw string) (*lobbySession, error) {
	key, err := jwtSecret()
	if err != nil {
		return nil, err
	}
	claims := &lobbySession{}
	token, err := jwt.ParseWithClaims(raw, claims, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return key, nil
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())
	if err != nil || !token.Valid {
		return nil, errors.New("invalid room token")
	}
	if claims.Kind != "room" || claims.RoomID == "" || claims.ID == "" {
		return nil, errors.New("invalid room token claims")
	}
	return claims, nil
}

func signDuelToken(matchID, uid, username, avatar string) (string, error) {
	key, err := jwtSecret()
	if err != nil {
		return "", err
	}
	now := time.Now()
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, DuelSession{
		ID:       uid,
		Username: username,
		Avatar:   normalizeAvatar(avatar),
		MatchID:  matchID,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(duelTokenLifetime)),
			Subject:   uid,
		},
	})
	return token.SignedString(key)
}

func bearerToken(r *http.Request) string {
	value := strings.TrimSpace(r.Header.Get("Authorization"))
	token, ok := strings.CutPrefix(value, "Bearer ")
	if !ok {
		return ""
	}
	return strings.TrimSpace(token)
}

// requireRoomSession authenticates the bearer room token and confirms it was
// issued for the room named in the URL.
func (api *API) requireRoomSession(w http.ResponseWriter, r *http.Request, roomID string) (*lobbySession, bool) {
	raw := bearerToken(r)
	if raw == "" {
		write(w, http.StatusUnauthorized, Json{"message": "Join the room first"})
		return nil, false
	}
	session, err := parseLobbyToken(raw)
	if err != nil {
		write(w, http.StatusUnauthorized, Json{"message": "Your room session has expired; rejoin from the invite link"})
		return nil, false
	}
	if session.RoomID != roomID {
		write(w, http.StatusUnauthorized, Json{"message": "Your room session belongs to a different room"})
		return nil, false
	}
	api.lobby.mu.Lock()
	room := api.lobby.rooms[roomID]
	var kickedReason string
	if room != nil && room.KickedNotices != nil {
		kickedReason = room.KickedNotices[session.ID]
	}
	api.lobby.mu.Unlock()
	if kickedReason != "" {
		write(w, http.StatusForbidden, Json{"message": kickedReason, "kicked": true})
		return nil, false
	}
	return session, true
}
