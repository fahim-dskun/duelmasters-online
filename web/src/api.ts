import type {
  AuthSessionResponse,
  CardInfo,
  Deck,
  Health,
  MatchHistoryRecord,
  MatchToken,
  PlayerStatsCategory,
  PremadeDeckTemplate,
  PublicRoomSummary,
  RoomMode,
  RoomResponse,
  RoomView,
  StartTutorialResponse,
  TurnTimerPreset,
  TutorialLessonProgress,
} from "./types";

function readCookie(name: string): string {
  if (typeof document === "undefined") return "";
  const prefix = `${name}=`;
  for (const part of document.cookie.split(";")) {
    const trimmed = part.trim();
    if (trimmed.startsWith(prefix)) {
      return decodeURIComponent(trimmed.slice(prefix.length));
    }
  }
  return "";
}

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
  const method = (options.method ?? "GET").toUpperCase();
  if (method !== "GET" && method !== "HEAD" && method !== "OPTIONS") {
    const csrf = readCookie("dm_csrf");
    if (csrf && !headers.has("X-CSRF-Token")) {
      headers.set("X-CSRF-Token", csrf);
    }
  }

  let response: Response;
  try {
    response = await fetch(path, { credentials: "include", ...options, headers });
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
  deckName?: string;
  mode?: RoomMode;
  public?: boolean;
  turnTimer?: TurnTimerPreset;
  allowSpectators?: boolean;
  spectatorRevealHands?: boolean;
  allowHumansReplaceBots?: boolean;
  maxSpectators?: number;
  playVsBot?: boolean;
  botDifficulty?: string;
  botDeckId?: string;
  botTeammate?: boolean;
  botSecondDifficulty?: string;
  botSecondDeckId?: string;
}

export const api = {
  health: () => request<Health>("/api/health"),

  cards: () => request<CardInfo[]>("/api/cards"),

  deckTemplates: () =>
    request<{ decks?: PremadeDeckTemplate[] } | PremadeDeckTemplate[]>("/api/decks/templates").then((r) =>
      Array.isArray(r) ? r : (r?.decks ?? []),
    ),

  encodeDeckCode: (name: string, cards: string[]) =>
    request<{ code: string }>("/api/decks/code/encode", {
      method: "POST",
      body: JSON.stringify({ name, cards }),
    }),

  decodeDeckCode: (code: string) =>
    request<{ version: number; name: string; cards: string[] }>("/api/decks/code/decode", {
      method: "POST",
      body: JSON.stringify({ code }),
    }),

  authMe: () => request<AuthSessionResponse>("/api/auth/me", { cache: "no-store" }),

  authRegister: (body: {
    username: string;
    displayName: string;
    password: string;
    confirmPassword: string;
    avatar?: string;
  }) =>
    request<AuthSessionResponse>("/api/auth/register", {
      method: "POST",
      body: JSON.stringify(body),
    }),

  authLogin: (body: { username: string; password: string }) =>
    request<AuthSessionResponse>("/api/auth/login", {
      method: "POST",
      body: JSON.stringify(body),
    }),

  authLogout: () => request<void>("/api/auth/logout", { method: "POST" }),

  authRecover: (body: {
    username: string;
    recoveryCode: string;
    newPassword: string;
    confirmPassword: string;
  }) =>
    request<AuthSessionResponse>("/api/auth/recover", {
      method: "POST",
      body: JSON.stringify(body),
    }),

  authRegenerateRecoveryCodes: (currentPassword: string) =>
    request<{ recoveryCodes: string[] }>("/api/auth/recovery-codes/regenerate", {
      method: "POST",
      body: JSON.stringify({ currentPassword }),
    }),

  authUpdateProfile: (body: { displayName: string; avatar?: string; soundMuted?: boolean }) =>
    request<{ user: AuthSessionResponse["user"] }>("/api/auth/profile", {
      method: "PUT",
      body: JSON.stringify(body),
    }),

  authChangePassword: (body: {
    currentPassword: string;
    newPassword: string;
    confirmPassword: string;
  }) =>
    request<{ message: string; csrfToken?: string }>("/api/auth/password", {
      method: "PUT",
      body: JSON.stringify(body),
    }),

  authDeleteAccount: (currentPassword: string) =>
    request<void>("/api/auth/account", {
      method: "DELETE",
      body: JSON.stringify({ currentPassword }),
    }),

  accountDecks: () =>
    request<{ decks: Deck[]; activeDeckId: string }>("/api/account/decks", { cache: "no-store" }),

  accountCreateDeck: (body: { name: string; cards: string[]; activate?: boolean }) =>
    request<{ deck: Deck }>("/api/account/decks", {
      method: "POST",
      body: JSON.stringify(body),
    }),

  accountUpdateDeck: (id: string, body: { name: string; cards: string[] }) =>
    request<{ deck: Deck }>(`/api/account/decks/${encodeURIComponent(id)}`, {
      method: "PUT",
      body: JSON.stringify(body),
    }),

  accountDeleteDeck: (id: string) =>
    request<void>(`/api/account/decks/${encodeURIComponent(id)}`, { method: "DELETE" }),

  accountActivateDeck: (id: string) =>
    request<{ activeDeckId: string }>(`/api/account/decks/${encodeURIComponent(id)}/activate`, {
      method: "POST",
    }),

  accountMigrateLocal: (body: {
    decks: { name: string; cards: string[] }[];
    displayName?: string;
    avatar?: string;
    completedLessons?: string[];
  }) =>
    request<{
      importedDecks: number;
      skippedDecks: number;
      profileUpdated: boolean;
      importedLessons: number;
    }>("/api/account/migrate", {
      method: "POST",
      body: JSON.stringify(body),
    }),

  accountTutorialGet: () =>
    request<{ lessons: TutorialLessonProgress[] }>("/api/account/tutorial", { cache: "no-store" }),

  accountTutorialSet: (lessonId: string, completed: boolean) =>
    request<{ lessonId: string; completed: boolean }>("/api/account/tutorial", {
      method: "PUT",
      body: JSON.stringify({ lessonId, completed }),
    }),

  accountHistoryGet: () =>
    request<{ history: MatchHistoryRecord[]; stats: PlayerStatsCategory[] }>("/api/account/history", {
      cache: "no-store",
    }),

  accountHistoryClear: () => request<void>("/api/account/history", { method: "DELETE" }),

  startTutorial: (body: { lessonId: string; username?: string; avatar?: string }) =>
    request<StartTutorialResponse>("/api/tutorial/start", {
      method: "POST",
      body: JSON.stringify(body),
    }),

  publicRooms: (signal?: AbortSignal) =>
    request<PublicRoomSummary[]>("/api/rooms", { signal, cache: "no-store" }),

  createRoom: (params: CreateRoomParams) =>
    request<RoomResponse>("/api/rooms", {
      method: "POST",
      body: JSON.stringify({
        username: params.username,
        avatar: params.avatar,
        deck: params.deck,
        deckName: params.deckName,
        mode: params.mode ?? "1v1",
        public: params.public,
        turnTimer: params.turnTimer ?? "default",
        allowSpectators: params.allowSpectators ?? true,
        spectatorRevealHands: params.spectatorRevealHands ?? true,
        allowHumansReplaceBots: params.allowHumansReplaceBots,
        maxSpectators: params.maxSpectators,
        playVsBot: params.playVsBot,
        botDifficulty: params.botDifficulty,
        botDeckId: params.botDeckId,
        botTeammate: params.botTeammate,
        botSecondDifficulty: params.botSecondDifficulty,
        botSecondDeckId: params.botSecondDeckId,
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
      allowHumansReplaceBots: boolean;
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

  addBot: (roomId: string, token: string, body: { seat?: number; difficulty?: string; deckId?: string; name?: string }) =>
    request<RoomView>(`/api/rooms/${encodeURIComponent(roomId)}/bots`, {
      method: "POST",
      headers: authHeaders(token),
      body: JSON.stringify(body),
    }),

  updateBot: (roomId: string, token: string, seat: number, body: { difficulty?: string; deckId?: string; name?: string }) =>
    request<RoomView>(`/api/rooms/${encodeURIComponent(roomId)}/bots/${seat}`, {
      method: "PUT",
      headers: authHeaders(token),
      body: JSON.stringify(body),
    }),

  moveBot: (roomId: string, token: string, fromSeat: number, toSeat: number) =>
    request<RoomView>(`/api/rooms/${encodeURIComponent(roomId)}/bots/move`, {
      method: "POST",
      headers: authHeaders(token),
      body: JSON.stringify({ fromSeat, toSeat }),
    }),

  removeBot: (roomId: string, token: string, seat: number) =>
    request<RoomView>(`/api/rooms/${encodeURIComponent(roomId)}/bots/${seat}`, {
      method: "DELETE",
      headers: authHeaders(token),
    }),

  kickMember: (roomId: string, token: string, target: { seat?: number; username?: string; role?: "player" | "spectator" }) =>
    request<RoomView>(`/api/rooms/${encodeURIComponent(roomId)}/kick`, {
      method: "POST",
      headers: authHeaders(token),
      body: JSON.stringify(target),
    }),

  spectate: (roomId: string, token?: string) =>
    request<MatchToken>(
      `/api/rooms/${encodeURIComponent(roomId)}/spectate`,
      { method: "POST", headers: authHeaders(token) },
    ),
};
