package db

import (
	"context"
	"errors"
	"time"
)

var (
	ErrUnavailable      = errors.New("account database is currently unavailable")
	ErrUsernameTaken    = errors.New("that username is already taken")
	ErrNotFound         = errors.New("record not found")
	ErrDeckLimitReached = errors.New("saved deck limit reached")
	ErrInvalidRecovery  = errors.New("invalid recovery details")
)

type User struct {
	ID           string    `json:"id"`
	Username     string    `json:"username"`
	DisplayName  string    `json:"displayName"`
	AvatarID     string    `json:"avatar"`
	PasswordHash string    `json:"-"`
	SoundMuted   bool      `json:"soundMuted"`
	ActiveDeckID string    `json:"activeDeckId,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

type Session struct {
	ID            string
	UserID        string
	TokenHash     []byte
	CSRFTokenHash []byte
	CreatedAt     time.Time
	ExpiresAt     time.Time
	LastSeenAt    time.Time
}

type RecoveryCodeRecord struct {
	ID         string
	UserID     string
	CodePrefix string
	CodeHash   string
	UsedAt     *time.Time
}

type SavedDeck struct {
	ID        string    `json:"id"`
	UserID    string    `json:"-"`
	Name      string    `json:"name"`
	Cards     []string  `json:"cards"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type TutorialLessonState struct {
	LessonID    string     `json:"lessonId"`
	Completed   bool       `json:"completed"`
	CompletedAt *time.Time `json:"completedAt,omitempty"`
}

type MatchParticipantRecord struct {
	Seat           int    `json:"seat"`
	Team           int    `json:"team"`
	ParticipantUID string `json:"participantUid"`
	AccountID      string `json:"-"`
	Username       string `json:"username"`
	AvatarID       string `json:"avatar"`
	IsBot          bool   `json:"isBot"`
	BotDifficulty  string `json:"botDifficulty,omitempty"`
	DeckName       string `json:"deckName,omitempty"`
	PersonalResult string `json:"personalResult"`
	Eliminated     bool   `json:"eliminated"`
}

type MatchHistoryRecord struct {
	MatchID         string                   `json:"matchId"`
	Format          string                   `json:"format"`
	Category        string                   `json:"category"`
	OutcomeType     string                   `json:"outcomeType"`
	WinnerTeam      int                      `json:"winnerTeam"`
	PersonalResult  string                   `json:"personalResult"`
	Turns           int                      `json:"turns"`
	DurationSeconds int                      `json:"durationSeconds"`
	StartedAt       time.Time                `json:"startedAt"`
	EndedAt         time.Time                `json:"endedAt"`
	Participants    []MatchParticipantRecord `json:"participants"`
}

type PlayerStatsCategory struct {
	Category  string  `json:"category"`
	Wins      int     `json:"wins"`
	Losses    int     `json:"losses"`
	Completed int     `json:"completed"`
	WinRate   float64 `json:"winRate"`
}

type LocalMigrationInput struct {
	Decks            []SavedDeck
	DisplayName      string
	AvatarID         string
	CompletedLessons []string
	MaxDecks         int
}

type LocalMigrationResult struct {
	ImportedDecks   int  `json:"importedDecks"`
	SkippedDecks    int  `json:"skippedDecks"`
	ProfileUpdated  bool `json:"profileUpdated"`
	ImportedLessons int  `json:"importedLessons"`
}

// Store defines persistent account, deck, tutorial, and match history storage.
type Store interface {
	Close()
	Ping(ctx context.Context) error

	CreateUser(ctx context.Context, user User, recoveryCodes []RecoveryCodeRecord) (*User, error)
	GetUserByUsername(ctx context.Context, username string) (*User, error)
	GetUserByID(ctx context.Context, userID string) (*User, error)
	UpdateUserProfile(ctx context.Context, userID, displayName, avatarID string, soundMuted bool) (*User, error)
	UpdateUserPassword(ctx context.Context, userID, passwordHash string) error
	DeleteUser(ctx context.Context, userID string) error

	CreateSession(ctx context.Context, session Session) error
	GetSessionByTokenHash(ctx context.Context, tokenHash []byte) (*Session, *User, error)
	DeleteSessionByTokenHash(ctx context.Context, tokenHash []byte) error
	DeleteUserSessions(ctx context.Context, userID string) error

	ListUnusedRecoveryCodes(ctx context.Context, userID string) ([]RecoveryCodeRecord, error)
	ConsumeRecoveryCodeAndRotatePassword(ctx context.Context, userID, codeID, newPasswordHash string) error
	ReplaceRecoveryCodes(ctx context.Context, userID string, codes []RecoveryCodeRecord) error

	ListDecks(ctx context.Context, userID string) ([]SavedDeck, string, error)
	CreateDeck(ctx context.Context, userID, name string, cards []string, maxDecks int, activate bool) (*SavedDeck, error)
	UpdateDeck(ctx context.Context, userID, deckID, name string, cards []string) (*SavedDeck, error)
	DeleteDeck(ctx context.Context, userID, deckID string) error
	SetActiveDeck(ctx context.Context, userID, deckID string) error
	MigrateLocalData(ctx context.Context, userID string, input LocalMigrationInput) (*LocalMigrationResult, error)

	ListTutorialProgress(ctx context.Context, userID string) ([]TutorialLessonState, error)
	SetTutorialLesson(ctx context.Context, userID, lessonID string, completed bool) error

	RecordMatchResult(ctx context.Context, record MatchHistoryRecord, maxHistory int) error
	GetMatchHistoryAndStats(ctx context.Context, userID string, limit int) ([]MatchHistoryRecord, []PlayerStatsCategory, error)
	ClearPersonalMatchHistory(ctx context.Context, userID string) error
}
