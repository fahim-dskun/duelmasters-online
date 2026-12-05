package server

// Message is the default message struct
type Message struct {
	Header string `json:"header"`
}

// DecksMessage lists the users decks
type DeckMessage struct {
	UID      string   `json:"uid"`
	Owner    string   `json:"owner"`
	Name     string   `json:"name"`
	Public   bool     `json:"public"`
	Standard bool     `json:"standard"`
	Cards    []string `json:"cards"`
}

type DecksMessage struct {
	Header string        `json:"header"`
	Decks  []DeckMessage `json:"decks"`
}

// ChatMessage stores information about a chat message
type ChatMessage struct {
	Header  string `json:"header"`
	Message string `json:"message"`
	Sender  string `json:"sender"`
	Avatar  string `json:"avatar,omitempty"`
	Color   string `json:"color"`
}

// ChatHistoryMessage replays stored match log and chat messages on connect/reconnect.
type ChatHistoryMessage struct {
	Header   string        `json:"header"`
	Messages []ChatMessage `json:"messages"`
}

// CardState stores information about the state of a card
type CardState struct {
	CardID         string   `json:"virtualId"`
	ImageID        string   `json:"uid"`
	Name           string   `json:"name"`
	Civ            string   `json:"civilization"`
	Civs           []string `json:"civilizations,omitempty"`
	Flags          uint8    `json:"flags"`
	HasPower       bool     `json:"hasPower,omitempty"`
	BasePower      int      `json:"basePower,omitempty"`
	CurrentPower   int      `json:"currentPower,omitempty"`
	AttackingPower int      `json:"attackingPower,omitempty"`
}

// ShieldState stores information about the state of a shield
type ShieldState struct {
	CardID  string `json:"virtualId"`
	ImageID string `json:"uid"`
	Flags   uint8  `json:"flags"`
}

// PlayerState stores information about the state of the current player
type PlayerState struct {
	Username      string         `json:"username"`
	Avatar        string         `json:"avatar,omitempty"`
	Color         string         `json:"color"`
	IsBot         bool           `json:"isBot,omitempty"`
	BotDifficulty string         `json:"botDifficulty,omitempty"`
	Eliminated    bool           `json:"eliminated"`
	Deck          int            `json:"deck"`
	HandCount     int            `json:"handCount"`
	Hand          []CardState    `json:"hand"`
	Shieldzone    []ShieldState  `json:"shieldzone"`
	ShieldMap     map[string]int `json:"shieldMap"`
	Manazone      []CardState    `json:"manazone"`
	Graveyard     []CardState    `json:"graveyard"`
	Battlezone    []CardState    `json:"playzone"`
}

// DisconnectedPlayerState describes an active player currently in reconnection grace.
type DisconnectedPlayerState struct {
	Seat          byte   `json:"seat"`
	Username      string `json:"username"`
	Avatar        string `json:"avatar,omitempty"`
	GraceDeadline int64  `json:"graceDeadline"`
	RemainingMs   int64  `json:"remainingMs"`
}

// TimerSyncMessage broadcasts authoritative turn, decision, and disconnect timer updates.
type TimerSyncMessage struct {
	Header              string                    `json:"header"`
	ServerNow           int64                     `json:"serverNow"`
	TurnDeadline        int64                     `json:"turnDeadline"`
	TurnDurationSeconds int                       `json:"turnDurationSeconds"`
	TurnRemainingMs     int64                     `json:"turnRemainingMs"`
	TurnPaused          bool                      `json:"turnPaused"`
	DecisionDeadline    int64                     `json:"decisionDeadline"`
	DecisionRemainingMs int64                     `json:"decisionRemainingMs"`
	DecisionPaused      bool                      `json:"decisionPaused"`
	DecisionSeat        byte                      `json:"decisionSeat,omitempty"`
	DecisionUsername    string                    `json:"decisionUsername,omitempty"`
	BotThinkingSeat     byte                      `json:"botThinkingSeat,omitempty"`
	BotThinkingName     string                    `json:"botThinkingName,omitempty"`
	DisconnectedPlayers []DisconnectedPlayerState `json:"disconnectedPlayers,omitempty"`
}

// MatchState stores information about the current state of the match in the eyes of a given player
type MatchState struct {
	TurnDeadline          int64                     `json:"turnDeadline,omitempty"`
	ServerNow             int64                     `json:"serverNow,omitempty"`
	TurnID                uint64                    `json:"turnId,omitempty"`
	TurnDurationSeconds   int                       `json:"turnDurationSeconds,omitempty"`
	TurnRemainingMs       int64                     `json:"turnRemainingMs,omitempty"`
	TurnPaused            bool                      `json:"turnPaused,omitempty"`
	DecisionDeadline      int64                     `json:"decisionDeadline,omitempty"`
	DecisionRemainingMs   int64                     `json:"decisionRemainingMs,omitempty"`
	DecisionPaused        bool                      `json:"decisionPaused,omitempty"`
	DecisionSeat          byte                      `json:"decisionSeat,omitempty"`
	DecisionUsername      string                    `json:"decisionUsername,omitempty"`
	BotThinkingSeat       byte                      `json:"botThinkingSeat,omitempty"`
	BotThinkingName       string                    `json:"botThinkingName,omitempty"`
	IsTutorial            bool                      `json:"isTutorial,omitempty"`
	SpectatorHandsVisible bool                      `json:"spectatorHandsVisible,omitempty"`
	DisconnectedPlayers   []DisconnectedPlayerState `json:"disconnectedPlayers,omitempty"`
	MyTurn                bool                      `json:"myTurn"`
	HasAddedMana          bool                      `json:"hasAddedManaThisRound"`
	HasAttacked           bool                      `json:"hasAttackedThisRound"`
	CanChargeMana         bool                      `json:"canChargeManaThisRound"`
	Me                    PlayerState               `json:"me"`
	Opponent              PlayerState               `json:"opponent"`
	Spectator             bool                      `json:"spectator"`
	TeamDuel              bool                      `json:"teamDuel"`
	TeamIndex             int                       `json:"teamIndex"`
	Seat                  byte                      `json:"seat"`
	ActiveSeat            byte                      `json:"activeSeat"`
	ActiveUsername        string                    `json:"activeUsername"`
	Teammate              *PlayerState              `json:"teammate,omitempty"`
	OtherOpponent         *PlayerState              `json:"otherOpponent,omitempty"`
}

// MatchStateMessage is the message that should be sent to the client for state updates
type MatchStateMessage struct {
	Header string     `json:"header"`
	State  MatchState `json:"state"`
}

// WarningMessage is used to send a warning to a player
type WarningMessage struct {
	Header  string `json:"header"`
	Message string `json:"message"`
}

type DuelFinishedPlayer struct {
	UID      string `json:"uid,omitempty"`
	Username string `json:"username,omitempty"`
	Avatar   string `json:"avatar,omitempty"`
}

type DuelFinishedParticipant struct {
	Seat           int    `json:"seat"`
	Team           int    `json:"team"`
	UID            string `json:"uid"`
	Username       string `json:"username"`
	Avatar         string `json:"avatar,omitempty"`
	IsBot          bool   `json:"isBot,omitempty"`
	BotDifficulty  string `json:"botDifficulty,omitempty"`
	DeckName       string `json:"deckName,omitempty"`
	PersonalResult string `json:"personalResult"`
	Eliminated     bool   `json:"eliminated,omitempty"`
}

type DuelFinishedMessage struct {
	Header               string                    `json:"header"`
	DuelID               string                    `json:"duelId"`
	Format               string                    `json:"format,omitempty"`
	Category             string                    `json:"category,omitempty"`
	OutcomeType          string                    `json:"outcomeType,omitempty"`
	EndedAt              int64                     `json:"endedAt,omitempty"`
	Winner               *DuelFinishedPlayer       `json:"winner,omitempty"`
	MatchResultGenerated bool                      `json:"matchResultGenerated"`
	WonByDisconnect      bool                      `json:"wonByDisconnect"`
	WinnerTeam           int                       `json:"winnerTeam"`
	Turns                int                       `json:"turns"`
	DurationSeconds      int64                     `json:"durationSeconds"`
	Participants         []DuelFinishedParticipant `json:"participants,omitempty"`
}

// ActionMessage is used to prompt the user to make a selection of the specified cards
type ActionMessage struct {
	PromptID          uint64      `json:"promptId,omitempty"`
	Header            string      `json:"header"`
	ActionType        string      `json:"actionType"`
	Cards             []CardState `json:"cards"`
	Text              string      `json:"text"`
	MinSelections     int         `json:"minSelections"`
	MaxSelections     int         `json:"maxSelections"`
	Cancellable       bool        `json:"cancellable"`
	UnselectableCards []CardState `json:"unselectableCards"`
	Choices           []string    `json:"choices"`
}

// MultipartActionMessage is used to prompt the user to make a selection of the specified cards
type MultipartActionMessage struct {
	PromptID      uint64                 `json:"promptId,omitempty"`
	Header        string                 `json:"header"`
	Cards         map[string][]CardState `json:"cards"`
	Text          string                 `json:"text"`
	MinSelections int                    `json:"minSelections"`
	MaxSelections int                    `json:"maxSelections"`
	Cancellable   bool                   `json:"cancellable"`
}

// ActionWarningMessage is used to apply an error
type ActionWarningMessage struct {
	Header  string `json:"header"`
	Message string `json:"message"`
}

// WaitMessage is used to send a waiting popup with a message
type WaitMessage struct {
	Header  string `json:"header"`
	Message string `json:"message"`
}

// ShowCardsMessage is used to show the user n cards without an action to perform
type ShowCardsMessage struct {
	PromptID uint64   `json:"promptId,omitempty"`
	Header   string   `json:"header"`
	Message  string   `json:"message"`
	Cards    []string `json:"cards"`
}

type PlaySoundMessage struct {
	Header string `json:"header"`
	Sound  string `json:"sound"`
}

// BattleEventCard carries public metadata about a card involved in a battle event.
type BattleEventCard struct {
	CardID string   `json:"virtualId,omitempty"`
	UID    string   `json:"uid,omitempty"`
	Name   string   `json:"name,omitempty"`
	Civ    string   `json:"civilization,omitempty"`
	Civs   []string `json:"civilizations,omitempty"`
}

// BattleEventMessage broadcasts confirmed gameplay events for client SFX/VFX.
type BattleEventMessage struct {
	Header       string           `json:"header"`
	Kind         string           `json:"kind"`
	Player       string           `json:"player,omitempty"`
	Seat         byte             `json:"seat,omitempty"`
	TargetPlayer string           `json:"targetPlayer,omitempty"`
	TargetSeat   byte             `json:"targetSeat,omitempty"`
	Blocked      bool             `json:"blocked,omitempty"`
	Count        int              `json:"count,omitempty"`
	Card         *BattleEventCard `json:"card,omitempty"`
	TargetCard   *BattleEventCard `json:"targetCard,omitempty"`
	CardIDs      []string         `json:"cardIds,omitempty"`
	Reason       string           `json:"reason,omitempty"`
}
