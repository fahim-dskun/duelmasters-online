export interface CardInfo {
  uid: string;
  name: string;
  civilizations: string[] | null;
  manaRequirement: string[] | null;
  family: string[] | null;
  manaCost: number;
  power?: string;
  set: string;
  type: "Creature" | "Spell" | string;
  text: string;
}

export type RoomMode = "1v1" | "2v2";

export type TurnTimerPreset = "turbo" | "default" | "long" | "unlimited";

export const TURN_TIMER_OPTIONS: readonly {
  id: TurnTimerPreset;
  label: string;
  shortLabel: string;
  durationLabel: string;
}[] = [
  { id: "turbo", label: "Turbo Game", shortLabel: "Turbo 60s", durationLabel: "60 seconds" },
  { id: "default", label: "Default", shortLabel: "Default 90s", durationLabel: "90 seconds" },
  { id: "long", label: "Long Game", shortLabel: "Long 120s", durationLabel: "120 seconds" },
  { id: "unlimited", label: "No Time Limit", shortLabel: "Unlimited", durationLabel: "Unlimited" },
];

export function formatTurnTimerShort(preset?: TurnTimerPreset | string, seconds?: number): string {
  switch (preset) {
    case "turbo":
      return "Turbo · 60s";
    case "long":
      return "Long · 120s";
    case "unlimited":
      return "No Time Limit";
    case "default":
    default:
      if (seconds === 0) return "No Time Limit";
      return `Default · ${seconds || 90}s`;
  }
}

export interface PublicRoomSummary {
  id: string;
  name: string;
  mode: RoomMode;
  turnTimer: TurnTimerPreset;
  turnDurationSeconds: number;
  hostAvatar?: string;
  allowSpectators: boolean;
  allowHumansReplaceBots?: boolean;
  spectatorCount: number;
  maxSpectators: number;
  playerCount: number;
  humanCount?: number;
  botCount?: number;
  botDifficulties?: string[];
  maxPlayers: number;
  createdAt: number;
}

export interface RoomSeat {
  seat: number;
  team: number;
  username?: string;
  avatar?: string;
  occupied: boolean;
  ready: boolean;
  isHost: boolean;
  isYou: boolean;
  isBot?: boolean;
  botDifficulty?: string;
  botDeckId?: string;
  deckName?: string;
}

export interface RoomSpectator {
  username: string;
  avatar?: string;
  isHost: boolean;
  isYou: boolean;
}

export interface RoomSwapView {
  id: string;
  fromName: string;
  toName: string;
  isIncoming: boolean;
  isOutgoing: boolean;
}

export interface RoomView {
  id: string;
  name: string;
  mode: RoomMode;
  public?: boolean;
  turnTimer: TurnTimerPreset;
  turnDurationSeconds: number;
  allowSpectators: boolean;
  spectatorRevealHands: boolean;
  allowHumansReplaceBots?: boolean;
  maxSpectators: number;
  maxPlayers: number;
  started: boolean;
  matchId?: string;
  expired?: boolean;
  kicked?: boolean;
  closedReason?: string;
  inactivityWarningSeconds?: number;
  seats: RoomSeat[];
  spectators: RoomSpectator[];
  spectatorCount: number;
  playerCount: number;
  humanCount?: number;
  botCount?: number;
  yourSeat: number;
  yourRole?: "player" | "spectator";
  isSpectator?: boolean;
  isReady?: boolean;
  yourDeck?: string[];
  isHost: boolean;
  pendingSwap?: RoomSwapView;
  createdAt: number;
}

export interface RoomResponse {
  room: RoomView;
  token: string;
}

export interface MatchToken {
  matchId: string;
  duelToken: string;
  username: string;
  avatar?: string;
  seat?: number;
  spectator?: boolean;
}

export interface Health {
  appName?: string;
  version?: string;
  displayVersion?: string;
  authEnabled?: boolean;
  localDev?: boolean;
  status: string;
  cards: number;
  rooms: number;
  time: number;
}

export interface Deck {
  id: string;
  name: string;
  cards: string[];
}

export interface LastResult {
  teamDuel?: boolean;
  winnerTeam?: number;
  turns?: number;
  winner?: { username?: string; avatar?: string };
}

export interface AccountUser {
  id: string;
  username: string;
  displayName: string;
  avatarId: string;
  soundMuted: boolean;
  createdAt?: string;
}

export interface AuthSessionResponse {
  authEnabled: boolean;
  dbAvailable: boolean;
  user: AccountUser | null;
  csrfToken?: string;
  recoveryCodes?: string[];
  message?: string;
}

export interface PremadeDeckEntry {
  uid: string;
  name: string;
  count: number;
}

export interface PremadeDeckTemplate {
  id: string;
  name: string;
  civilizations: string[];
  description: string;
  difficulty: string;
  playstyle: string;
  status: "official" | "adapted" | "custom";
  sourceUrl?: string;
  adaptationNotes?: string;
  featuredCards: string[];
  entries: PremadeDeckEntry[];
  cards: string[];
}

export interface MatchParticipantRecord {
  seat: number;
  team: number;
  participantUid: string;
  username: string;
  avatar: string;
  isBot: boolean;
  botDifficulty?: string;
  deckName?: string;
  personalResult: string;
  eliminated: boolean;
}

export interface MatchHistoryRecord {
  matchId: string;
  format: string;
  category: string;
  outcomeType: string;
  winnerTeam: number;
  personalResult: string;
  turns: number;
  durationSeconds: number;
  startedAt: string;
  endedAt: string;
  participants: MatchParticipantRecord[];
}

export interface PlayerStatsCategory {
  category: string;
  wins: number;
  losses: number;
  completed: number;
  winRate: number;
}

export interface TutorialLessonProgress {
  lessonId: string;
  completed: boolean;
  completedAt?: string;
}

export interface StartTutorialResponse {
  matchId: string;
  duelToken: string;
  lessonId: string;
  title: string;
  username: string;
  avatar: string;
}
