import type {
  CardInfo,
  Health,
  MatchToken,
  RoomMode,
  PublicRoomSummary,
  RoomResponse,
  RoomView,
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

export const api = {
  health: () => request<Health>("/api/health"),

  cards: () => request<CardInfo[]>("/api/cards"),

  publicRooms: (signal?: AbortSignal) => request<PublicRoomSummary[]>("/api/rooms", { signal, cache: "no-store" }),

  createRoom: (username: string, deck?: string[], mode: RoomMode = "2v2", isPublic = false) =>
    request<RoomResponse>("/api/rooms", {
      method: "POST",
      body: JSON.stringify({ username, deck, mode, public: isPublic }),
    }),

  getRoom: (roomId: string, token?: string) =>
    request<RoomView>(`/api/rooms/${encodeURIComponent(roomId)}`, {
      headers: authHeaders(token),
    }),

  joinRoom: (roomId: string, username: string, deck?: string[]) =>
    request<RoomResponse>(
      `/api/rooms/${encodeURIComponent(roomId)}/join`,
      {
        method: "POST",
        headers: authHeaders(undefined),
        body: JSON.stringify({ username, deck }),
      },
    ),

  updateDeck: (roomId: string, token: string, deck: string[]) =>
    request<RoomView>(`/api/rooms/${encodeURIComponent(roomId)}/deck`, {
      method: "PUT",
      headers: authHeaders(token),
      body: JSON.stringify({ deck }),
    }),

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

  spectate: (roomId: string) =>
    request<MatchToken>(
      `/api/rooms/${encodeURIComponent(roomId)}/spectate`,
      { method: "POST" },
    ),
};
