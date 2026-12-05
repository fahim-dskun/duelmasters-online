import type { ReactNode } from "react";

// Message is the default message struct
export interface Message {
  header: string;
}

// DecksMessage lists the users decks
export interface DecksMessage {
  header: string;
  decks: LegacyDeck[];
}

export interface LegacyDeck {
  uid: string;
  owner: string;
  name: string;
  public: boolean;
  standard: boolean;
  cards: string[];
}

// ChatMessage stores information about a chat message
export interface ChatMessage {
  header: string;
  message: string;
  sender: string;
  avatar?: string;
  color: string;
}

export interface ChatHistoryMessage {
  header: "chat_history";
  messages: ChatMessage[];
}

export interface DuelChatUser {
  username: string;
  avatarUrl?: string | null;
}

/**
 * Starts a non-critical lookup for an unknown sender. Duel calls it at most
 * once per normalized username and renders without waiting for it.
 */
export type DuelChatUserResolver = (
  username: string,
) => Promise<DuelChatUser | null | undefined>;

export interface DuelChatUserTriggerProps {
  user: DuelChatUser;
  children: ReactNode;
  className: string;
}

/** Synchronously wraps an avatar or username; do not perform lookups here. */
export type DuelChatUserTriggerRenderer = (
  props: DuelChatUserTriggerProps,
) => ReactNode;

export const TAPPED_FLAG = 1;
export const PLAYABLE_FLAG = 2;
export const TAP_ABILITY_FLAG = 4;
export const SHIELD_FACE_UP_FLAG = 8;

export const cardHasFlag = (flags: number, flag: number): boolean => {
  return (flags & flag) > 0;
};

// CardState stores information about the state of a card
export interface CardState {
  virtualId: string;
  uid: string;
  name: string;
  civilization: string;
  civilizations?: string[];
  flags: number;
  hasPower?: boolean;
  basePower?: number;
  currentPower?: number;
  attackingPower?: number;
}

// ShieldState stores information about the state of a shield
export interface ShieldState {
  virtualId: string;
  uid: string;
  flags: number;
}

// PlayerState stores information about the state of the current player
export interface PlayerState {
  username: string;
  avatar?: string;
  color: string;
  isBot?: boolean;
  botDifficulty?: string;
  eliminated?: boolean;
  deck: number;
  handCount: number;
  hand: CardState[];
  shieldzone: ShieldState[];
  shieldMap: Record<string, number>;
  manazone: CardState[];
  graveyard: CardState[];
  playzone: CardState[];
}

export interface DisconnectedPlayerState {
  seat: number;
  username: string;
  avatar?: string;
  graceDeadline: number;
  remainingMs: number;
  localGraceDeadline?: number;
}

export interface TimerSyncMessage {
  header: "timer_update";
  serverNow: number;
  turnDeadline: number;
  turnDurationSeconds: number;
  turnRemainingMs: number;
  turnPaused: boolean;
  decisionDeadline: number;
  decisionRemainingMs: number;
  decisionPaused: boolean;
  decisionSeat?: number;
  decisionUsername?: string;
  botThinkingSeat?: number;
  botThinkingName?: string;
  disconnectedPlayers?: DisconnectedPlayerState[];
}

// MatchState stores information about the current state of the match in the eyes of a given player
export type OpeningPick = "rock" | "paper" | "scissors";
export interface OpeningState {
  phase: "nominate" | "choose" | "reveal";
  round: number;
  deadline: number;
  serverNow: number;
  remainingMs?: number;
  paused?: boolean;
  localDeadline: number;
  teamDuel: boolean;
  seat: number;
  players: Record<number, string>;
  avatars?: Record<number, string>;
  representatives: [number, number];
  vote: number;
  pick: string;
  locked: [boolean, boolean];
  result: [string, string];
  autoPicked?: [boolean, boolean];
  winner: number;
  starter: string;
  disconnectedPlayers?: DisconnectedPlayerState[];
}
export interface MatchState {
  turnDeadline?: number;
  serverNow?: number;
  turnId?: number;
  localTurnDeadline?: number;
  turnDurationSeconds?: number;
  turnRemainingMs?: number;
  turnPaused?: boolean;
  decisionDeadline?: number;
  decisionRemainingMs?: number;
  decisionPaused?: boolean;
  decisionSeat?: number;
  decisionUsername?: string;
  localDecisionDeadline?: number;
  botThinkingSeat?: number;
  botThinkingName?: string;
  isTutorial?: boolean;
  spectatorHandsVisible?: boolean;
  disconnectedPlayers?: DisconnectedPlayerState[];
  myTurn: boolean;
  hasAddedManaThisRound: boolean;
  hasAttackedThisRound: boolean;
  canChargeManaThisRound: boolean;
  me: PlayerState;
  opponent: PlayerState;
  spectator: boolean;
  teamDuel?: boolean;
  teamIndex?: number;
  seat?: number;
  activeSeat?: number;
  activeUsername?: string;
  teammate?: PlayerState;
  otherOpponent?: PlayerState;
}

// MatchStateMessage is the message that should be sent to the client for state updates
export interface MatchStateMessage {
  header: string;
  state: MatchState;
}

// WarningMessage is used to send a warning to a player
export interface WarningMessage {
  header: string;
  message: string;
}

export interface DuelFinishedPlayer {
  uid: string;
  username?: string;
  avatar?: string;
}

export interface DuelFinishedParticipant {
  seat: number;
  team: number;
  uid: string;
  username: string;
  avatar?: string;
  isBot?: boolean;
  botDifficulty?: string;
  deckName?: string;
  personalResult: string;
}

export interface DuelFinishedMessage {
  header: "duel_finished";
  duelId: string;
  format?: string;
  category?: string;
  outcomeType?: string;
  endedAt?: number;
  winner?: DuelFinishedPlayer;
  winnerTeam?: number;
  matchResultGenerated: boolean;
  wonByDisconnect: boolean;
  turns: number;
  durationSeconds: number;
  participants?: DuelFinishedParticipant[];
}

export enum ActionType {
  None = "",
  Count = "count",
  Question = "question",
  Order = "order",
  Searchable = "searchable",
  ShowCards = "show_cards",
}

// ActionMessage is used to prompt the user to make a selection of the specified cards
export interface ActionMessage {
  promptId?: number;
  header: string;
  actionType: ActionType;
  cards?: CardState[] | Record<string, CardState[]>;
  text: string;
  minSelections?: number;
  maxSelections?: number;
  cancellable?: boolean;
  unselectableCards?: CardState[];
  choices?: string[];
  showCards?: {
    cards: string[];
    dismissable: boolean;
  };
}

// MultipartActionMessage is used to prompt the user to make a selection of the specified cards
export interface MultipartActionMessage {
  header: string;
  cards: Record<string, CardState[]>;
  text: string;
  minSelections: number;
  maxSelections: number;
  cancellable: boolean;
}

// ActionWarningMessage is used to apply an error
export interface ActionWarningMessage {
  header: string;
  message: string;
}

// WaitMessage is used to send a waiting popup with a message
export interface WaitMessage {
  header: string;
  message: string;
}

// LobbyChatMessage is used to store chat messages
export interface LobbyChatMessage {
  username: string;
  color: string;
  message: string;
  timestamp: number;
  removed?: boolean;
}

// LobbyChatMessages is used to store chat messages
export interface LobbyChatMessages {
  header: string;
  messages: LobbyChatMessage[];
}

// UserMessage holds information about users
export interface UserMessage {
  username: string;
  color: string;
  hub: string;
  permissions: string[];
}

// UserListMessage is used to send a list of online users
export interface UserListMessage {
  header: string;
  users: UserMessage[];
}

// MatchMessage holds information about a match
export interface MatchMessage {
  id: string;
  p1: string;
  p1color: string;
  p2: string;
  p2color: string;
  name: string;
  spectate: boolean;
  matchmaking: boolean;
  format: string;
}

// MatchesListMessage is used to list open matches
export interface MatchesListMessage {
  header: string;
  matches: MatchMessage[];
}

export interface MatchRequestMessage {
  id: string;
  name: string;
  host_id: string;
  host_name: string;
  host_color: string;
  guest_id: string;
  guest_name: string;
  guest_color: string;
  format: string;
  link_code: string;
}

export interface MatchRequestsListMessage {
  header: string;
  requests: MatchRequestMessage[];
}

export interface MatchForwardMessage {
  header: string;
  id: string;
}

// ShowCardsMessage is used to show the user n cards without an action to perform
export interface ShowCardsMessage {
  header: string;
  message: string;
  cards: string[];
}

export interface PinnedMessages {
  header: string;
  messages: string[];
}

export interface PlaySoundMessage {
  header: string;
  sound: string;
}

export interface BattleEventCard {
  virtualId?: string;
  uid?: string;
  name?: string;
  civilization?: string;
  civilizations?: string[];
}

export interface BattleEventMessage {
  header: "battle_event";
  kind:
    | "spell_cast"
    | "shield_break"
    | "attack_blocked"
    | "combat"
    | "player_defeated"
    | string;
  player?: string;
  seat?: number;
  targetPlayer?: string;
  targetSeat?: number;
  blocked?: boolean;
  count?: number;
  card?: BattleEventCard;
  targetCard?: BattleEventCard;
  cardIds?: string[];
  reason?: string;
}
