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

	"github.com/golang-jwt/jwt/v5"
	"github.com/ventu-io/go-shortid"
)

const (
	lobbyTokenLifetime = 24 * time.Hour
	duelTokenLifetime  = 12 * time.Hour
	maxUsernameLength  = 24
	roomDeckSize       = 40
	maxCopiesPerCard   = 4
	roomMode1v1        = "1v1"
	roomMode2v2        = "2v2"
)

// lobbySeat is a player waiting in or playing a room. Decks stay on the server
// until the match is created and are never exposed through the public room view.
type lobbySeat struct {
	UID      string
	Username string
	Deck     []string
	JoinedAt time.Time
}

// lobbyRoom is an in-memory pre-match room. Rooms are intentionally not
// persisted: restarting the host process starts a clean lobby.
type lobbyRoom struct {
	ID        string
	Name      string
	Mode      string
	Public    bool
	HostID    string
	CreatedAt time.Time
	Seats     [4]*lobbySeat
	Started   bool
	MatchID   string
	StartedAt time.Time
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

// Lobby owns all room state behind a single mutex. Match creation is quick and
// non-blocking, so it is safe to do while the lock is held.
type Lobby struct {
	mu    sync.Mutex
	rooms map[string]*lobbyRoom
}

type lobbySeatView struct {
	Seat     int    `json:"seat"`
	Team     int    `json:"team"`
	Username string `json:"username,omitempty"`
	Occupied bool   `json:"occupied"`
	Ready    bool   `json:"ready"`
	IsHost   bool   `json:"isHost"`
	IsYou    bool   `json:"isYou"`
}

type lobbyRoomView struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Mode        string          `json:"mode"`
	Public      bool            `json:"public"`
	MaxPlayers  int             `json:"maxPlayers"`
	Started     bool            `json:"started"`
	MatchID     string          `json:"matchId,omitempty"`
	Expired     bool            `json:"expired,omitempty"`
	Seats       []lobbySeatView `json:"seats"`
	PlayerCount int             `json:"playerCount"`
	YourSeat    int             `json:"yourSeat"`
	YourDeck    []string        `json:"yourDeck,omitempty"`
	IsHost      bool            `json:"isHost"`
	CreatedAt   int64           `json:"createdAt"`
}

type lobbySession struct {
	RoomID   string `json:"roomId"`
	ID       string `json:"id"`
	Username string `json:"username"`
	Kind     string `json:"kind"`
	jwt.RegisteredClaims
}

func newLobby() *Lobby {
	return &Lobby{rooms: make(map[string]*lobbyRoom)}
}

func (l *Lobby) create(username string, deck []string, mode string, public bool) (*lobbyRoom, *lobbySeat) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.pruneLocked(time.Now())

	if mode != roomMode1v1 {
		mode = roomMode2v2
	}

	id := ""
	for id == "" || l.rooms[id] != nil {
		generated, err := shortid.Generate()
		if err != nil || generated == "" {
			generated = randomID()
		}
		id = generated
	}

	seat := &lobbySeat{
		UID:      "u-" + randomID(),
		Username: username,
		Deck:     cloneDeck(deck),
		JoinedAt: time.Now(),
	}
	room := &lobbyRoom{
		ID:        id,
		Name:      fmt.Sprintf("%s's %s room", username, mode),
		Mode:      mode,
		Public:    public,
		HostID:    seat.UID,
		CreatedAt: time.Now(),
	}
	room.Seats[0] = seat
	l.rooms[id] = room
	return room, seat
}

// PublicRoomSummary deliberately omits tokens, decks, seat IDs and match data.
type publicRoomSummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Mode        string `json:"mode"`
	PlayerCount int    `json:"playerCount"`
	MaxPlayers  int    `json:"maxPlayers"`
	CreatedAt   int64  `json:"createdAt"`
}

func (l *Lobby) publicRooms() []publicRoomSummary {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.pruneLocked(time.Now())
	result := make([]publicRoomSummary, 0)
	for _, room := range l.rooms {
		count := occupiedSeats(room)
		if !room.Public || room.Started || count == 0 || count >= room.maxPlayers() {
			continue
		}
		result = append(result, publicRoomSummary{ID: room.ID, Name: room.Name, Mode: room.Mode, PlayerCount: count, MaxPlayers: room.maxPlayers(), CreatedAt: room.CreatedAt.Unix()})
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
	for id, room := range l.rooms {
		if room.Started {
			if now.Sub(room.StartedAt) > 24*time.Hour {
				delete(l.rooms, id)
			}
			continue
		}
		if now.Sub(room.CreatedAt) > 6*time.Hour {
			delete(l.rooms, id)
		}
	}
}

func (l *Lobby) viewLocked(room *lobbyRoom, viewerID string) lobbyRoomView {
	maxPlayers := room.maxPlayers()
	mode := room.Mode
	if mode != roomMode1v1 {
		mode = roomMode2v2
	}
	view := lobbyRoomView{
		ID:         room.ID,
		Name:       room.Name,
		Mode:       mode,
		Public:     room.Public,
		MaxPlayers: maxPlayers,
		Started:    room.Started,
		MatchID:    room.MatchID,
		YourSeat:   0,
		IsHost:     false,
		CreatedAt:  room.CreatedAt.Unix(),
		Seats:      make([]lobbySeatView, 0, maxPlayers),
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
			seatView.Occupied = true
			seatView.Ready = len(seat.Deck) == roomDeckSize
			seatView.IsHost = seat.UID == room.HostID
			seatView.IsYou = seat.UID == viewerID
			view.PlayerCount++
			if seatView.IsYou {
				view.YourSeat = i + 1
				view.IsHost = seatView.IsHost
				view.YourDeck = cloneDeck(seat.Deck)
			}
		}
		view.Seats = append(view.Seats, seatView)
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

func findSeatByName(room *lobbyRoom, username string) int {
	for i := 0; i < room.maxPlayers(); i++ {
		seat := room.Seats[i]
		if seat != nil && strings.EqualFold(seat.Username, username) {
			return i
		}
	}
	return -1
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

func signLobbyToken(roomID, uid, username string) (string, error) {
	key, err := jwtSecret()
	if err != nil {
		return "", err
	}
	now := time.Now()
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, lobbySession{
		RoomID:   roomID,
		ID:       uid,
		Username: username,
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

func signDuelToken(matchID, uid, username string) (string, error) {
	key, err := jwtSecret()
	if err != nil {
		return "", err
	}
	now := time.Now()
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, DuelSession{
		ID:       uid,
		Username: username,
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
	return session, true
}
