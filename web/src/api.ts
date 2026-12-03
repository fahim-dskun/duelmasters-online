import type {
  CardInfo,
  Health,
  MatchToken,
  PublicRoomSummary,
  RoomMode,
  RoomResponse,
  RoomView,
  TurnTimerPreset,
} from "./types";

export class ApiError extends Error {
  status: number;

  constructor(message: string, status: number) {
    super(message);
    this.name = "ApiError";
    this.status = status;
  }
}

export function errorMessage(error: unknown): string {
  if (error instanceof Error && error.message) return error.message;
  return "Something went wrong. Please try again.";
}

async function request<T>(
  path: string,
  options: RequestInit = {},
): Promise<T> {
  const headers = new Headers(options.headers);
  if (options.body !== undefined) {
    headers.set("Content-Type", "application/json");
  }

  let response: Response;
  try {
    response = await fetch(path, { ...options, headers });
  } catch {
    throw new ApiError(
      "Could not reach the game server. Is duel-masters running?",
      0,
    );
  }

  if (response.status === 204) {
    return undefined as T;
  }

  let payload: unknown = null;
  const text = await response.text();
  if (text) {
    try {
      payload = JSON.parse(text);
    } catch {
      payload = text;
    }
  }

  if (!response.ok) {
    const message =
      payload &&
      typeof payload === "object" &&
      "message" in payload &&
      typeof (payload as { message: unknown }).message === "string"
        ? (payload as { message: string }).message
        : `Request failed (${response.status})`;
    throw new ApiError(message, response.status);
  }

  return payload as T;
}

function authHeaders(token?: string): HeadersInit {
  return token ? { Authorization: `Bearer ${token}` } : {};
}

export interface CreateRoomParams {
  username: string;
  avatar?: string;
  deck?: string[];
  mode?: RoomMode;
  public?: boolean;
  turnTimer?: TurnTimerPreset;
  allowSpectators?: boolean;
  spectatorRevealHands?: boolean;
  maxSpectators?: number;
}

export const api = {
  health: () => request<Health>("/api/health"),

  cards: () => request<CardInfo[]>("/api/cards"),

  publicRooms: (signal?: AbortSignal) =>
    request<PublicRoomSummary[]>("/api/rooms", { signal, cache: "no-store" }),

  createRoom: (params: CreateRoomParams) =>
    request<RoomResponse>("/api/rooms", {
      method: "POST",
      body: JSON.stringify({
        username: params.username,
        avatar: params.avatar,
        deck: params.deck,
        mode: params.mode ?? "1v1",
        public: params.public ?? true,
        turnTimer: params.turnTimer ?? "default",
        allowSpectators: params.allowSpectators ?? true,
        spectatorRevealHands: params.spectatorRevealHands ?? true,
        maxSpectators: params.maxSpectators,
      }),
    }),

  getRoom: (roomId: string, token?: string) =>
    request<RoomView>(`/api/rooms/${encodeURIComponent(roomId)}`, {
      headers: authHeaders(token),
      cache: "no-store",
    }),

  joinRoom: (
    roomId: string,
    username: string,
    deck?: string[],
    avatar?: string,
    spectate = false,
    token?: string,
  ) =>
    request<RoomResponse>(
      `/api/rooms/${encodeURIComponent(roomId)}/join`,
      {
        method: "POST",
        headers: authHeaders(token),
        body: JSON.stringify({ username, avatar, deck, spectate }),
      },
    ),

  updateDeck: (roomId: string, token: string, deck: string[]) =>
    request<RoomView>(`/api/rooms/${encodeURIComponent(roomId)}/deck`, {
      method: "PUT",
      headers: authHeaders(token),
      body: JSON.stringify({ deck }),
    }),

  setReady: (roomId: string, token: string, ready: boolean) =>
    request<RoomView>(`/api/rooms/${encodeURIComponent(roomId)}/ready`, {
      method: "POST",
      headers: authHeaders(token),
      body: JSON.stringify({ ready }),
    }),

  updateSettings: (
    roomId: string,
    token: string,
    settings: Partial<{
      public: boolean;
      mode: RoomMode;
      turnTimer: TurnTimerPreset;
      allowSpectators: boolean;
      spectatorRevealHands: boolean;
      maxSpectators: number;
    }>,
  ) =>
    request<RoomView>(`/api/rooms/${encodeURIComponent(roomId)}/settings`, {
      method: "PUT",
      headers: authHeaders(token),
      body: JSON.stringify(settings),
    }),

  updateProfile: (
    roomId: string,
    token: string,
    profile: { username?: string; avatar?: string },
  ) =>
    request<RoomResponse>(`/api/rooms/${encodeURIComponent(roomId)}/profile`, {
      method: "PUT",
      headers: authHeaders(token),
      body: JSON.stringify(profile),
    }),

  moveToSpectator: (roomId: string, token: string) =>
    request<RoomView>(
      `/api/rooms/${encodeURIComponent(roomId)}/move-to-spectator`,
      {
        method: "POST",
        headers: authHeaders(token),
      },
    ),

  takeSeat: (roomId: string, token: string, seat?: number, deck?: string[]) =>
    request<RoomView>(`/api/rooms/${encodeURIComponent(roomId)}/take-seat`, {
      method: "POST",
      headers: authHeaders(token),
      body: JSON.stringify({ seat, deck }),
    }),

  requestSwap: (
    roomId: string,
    token: string,
    target: { targetSeat?: number; targetUsername?: string },
  ) =>
    request<RoomView>(
      `/api/rooms/${encodeURIComponent(roomId)}/swap-request`,
      {
        method: "POST",
        headers: authHeaders(token),
        body: JSON.stringify(target),
      },
    ),

  respondSwap: (roomId: string, token: string, accept: boolean) =>
    request<RoomView>(
      `/api/rooms/${encodeURIComponent(roomId)}/swap-respond`,
      {
        method: "POST",
        headers: authHeaders(token),
        body: JSON.stringify({ accept }),
      },
    ),

  leaveRoom: (roomId: string, token: string) =>
    request<void>(`/api/rooms/${encodeURIComponent(roomId)}/seat`, {
      method: "DELETE",
      headers: authHeaders(token),
    }),

  startRoom: (roomId: string, token: string) =>
    request<RoomView>(`/api/rooms/${encodeURIComponent(roomId)}/start`, {
      method: "POST",
      headers: authHeaders(token),
    }),

  roomToken: (roomId: string, token: string) =>
    request<MatchToken>(`/api/rooms/${encodeURIComponent(roomId)}/token`, {
      method: "POST",
      headers: authHeaders(token),
    }),

  spectate: (roomId: string, token?: string) =>
    request<MatchToken>(
      `/api/rooms/${encodeURIComponent(roomId)}/spectate`,
      { method: "POST", headers: authHeaders(token) },
    ),
};
