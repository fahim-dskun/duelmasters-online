export interface CardInfo {
  uid: string;
  name: string;
  civilizations: string[] | null;
  manaRequirement: string[] | null;
  family: string[] | null;
  manaCost: number;
  set: string;
  type: "Creature" | "Spell" | string;
  text: string;
}

export type RoomMode = "1v1" | "2v2";

export interface PublicRoomSummary {
  id: string;
  name: string;
  mode: RoomMode;
  playerCount: number;
  maxPlayers: number;
  createdAt: number;
}

export interface RoomSeat {
  seat: number;
  team: number;
  username?: string;
  occupied: boolean;
  ready: boolean;
  isHost: boolean;
  isYou: boolean;
}

export interface RoomView {
  id: string;
  name: string;
  mode: RoomMode;
  public?: boolean;
  maxPlayers: number;
  started: boolean;
  matchId?: string;
  expired?: boolean;
  seats: RoomSeat[];
  playerCount: number;
  yourSeat: number;
  yourDeck?: string[];
  isHost: boolean;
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
  seat?: number;
  spectator?: boolean;
}

export interface Health {
  version?: string;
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
  winner?: { username?: string };
}
