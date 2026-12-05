package match

import (
	"duel-masters/internal"
	"math/rand"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"github.com/ventu-io/go-shortid"
)

type MatchSystem struct {
	Matches       internal.ConcurrentDictionary[Match]
	OnMatchResult func(MatchResultRecord)
}

// MatchSummary is the server-to-server representation of a live match. It
// deliberately excludes decks, card state, sockets, and other private state.
type MatchSummary struct {
	ID            string                `json:"id"`
	Name          string                `json:"name"`
	FormatID      string                `json:"formatId"`
	FormatName    string                `json:"formatName"`
	HostID        string                `json:"hostId"`
	HostUsername  string                `json:"hostUsername"`
	GuestID       string                `json:"guestId"`
	GuestUsername string                `json:"guestUsername"`
	Visible       bool                  `json:"visible"`
	Matchmaking   bool                  `json:"matchmaking"`
	CreatedAt     int64                 `json:"createdAt"`
	TeamDuel      bool                  `json:"teamDuel"`
	Players       [4]MatchSummaryPlayer `json:"players"`
}

type MatchSummaryPlayer struct {
	UID      string `json:"userId,omitempty"`
	Username string `json:"username,omitempty"`
	Team     int    `json:"team"`
	Seat     int    `json:"seat"`
}

func NewSystem() *MatchSystem {
	return &MatchSystem{
		Matches: internal.NewConcurrentDictionary[Match](),
	}
}

func (s *MatchSystem) StartTicker() {

	defer internal.Recover()

	ticker := time.NewTicker(10 * time.Second) // tick every 10 seconds

	defer ticker.Stop()

	for {

		select {
		case <-ticker.C:
			{
				for _, m := range s.Matches.Iter() {
					ProcessMatch(m)
				}
			}
		}

	}

}

func ProcessMatch(m *Match) {

	defer internal.Recover()

	// Close the match if it was not started within 10 minutes of creation
	if !m.HasStarted() && m.created < time.Now().Unix()-60*10 {
		logrus.Debugf("Closing match %s", m.ID)
		m.Dispose()
	}
}

// New returns a new match object
func (s *MatchSystem) NewMatch(matchName string, hostID string, hostUsername string, hostDeck []string, guestID string, guestUsername string, guestDeck []string, visible bool, matchmaking bool, format FormatDescriptor, startingPlayerID string) *Match {

	id, err := shortid.Generate()

	if err != nil {
		id = uuid.New().String()
	}

	if startingPlayerID != hostID && startingPlayerID != guestID {
		startingPlayerID = hostID

		if rand.Intn(2) == 1 {
			startingPlayerID = guestID
		}
	}

	m := &Match{
		ID:                id,
		MatchName:         matchName,
		FormatID:          format.ID,
		FormatName:        format.Name,
		HostID:            hostID,
		HostDeck:          hostDeck,
		GuestID:           guestID,
		GuestDeck:         guestDeck,
		StartingPlayerID:  startingPlayerID,
		spectators:        internal.NewConcurrentDictionary[Spectator](),
		persistentEffects: make(map[int]PersistentEffect),
		Seats: [4]SeatConfig{{UID: hostID, Username: hostUsername, Deck: hostDeck}, {},
			{UID: guestID, Username: guestUsername, Deck: guestDeck}, {}},
		Turn: 0,

		PlayerSelectingToss: "",
		TossOutcome:         0,
		TossPrediction:      0,

		Started: false,
		Visible: visible,

		Matchmaking: matchmaking,
		created:     time.Now().Unix(),
		isFirstTurn: true,
		turnsPlayed: 0,

		eventloop: NewEventLoop(),

		decisionWake: make(chan struct{}, 1),

		system: s,

		hostUsername:  hostUsername,
		guestUsername: guestUsername,
	}

	go m.eventloop.start()

	s.Matches.Add(id, m)

	logrus.Debugf("Created match %s", id)

	return m

}

// MatchSummaries returns point-in-time copies of every match currently owned
// by the match system.
// NewTeamMatch creates a four-seat game; deck ownership stays individual.
func (s *MatchSystem) NewTeamMatch(name string, seats [4]SeatConfig,
	visible bool, format FormatDescriptor, startingPlayerID string) *Match {
	m := s.NewMatch(name, seats[0].UID, seats[0].Username, seats[0].Deck,
		seats[2].UID, seats[2].Username, seats[2].Deck, visible, false, format, startingPlayerID)
	m.TeamDuel = true
	m.Seats = seats
	if startingPlayerID != "" {
		m.StartingPlayerID = startingPlayerID
	}
	return m
}

func (s *MatchSystem) MatchSummaries() []MatchSummary {
	matches := s.Matches.Iter()
	summaries := make([]MatchSummary, 0, len(matches))

	for _, m := range matches {
		summaries = append(summaries, m.Summary())
	}

	return summaries
}

// Summary returns the server-to-server representation of the match.
func (m *Match) Summary() MatchSummary {
	summary := MatchSummary{
		ID:            m.ID,
		Name:          m.MatchName,
		FormatID:      m.FormatID,
		FormatName:    m.FormatName,
		HostID:        m.HostID,
		HostUsername:  m.hostUsername,
		GuestID:       m.GuestID,
		GuestUsername: m.guestUsername,
		Visible:       m.Visible,
		Matchmaking:   m.Matchmaking,
		CreatedAt:     m.created,
		TeamDuel:      m.TeamDuel,
	}
	for i, seat := range m.Seats {
		summary.Players[i] = MatchSummaryPlayer{UID: seat.UID, Username: seat.Username, Team: i / 2, Seat: i % 2}
	}
	return summary
}
