import type { Deck } from "./types";

const NICKNAME_KEY = "dm.nickname.v1";
const AVATAR_KEY = "dm.avatar.v1";
const DEFAULT_AVATAR_ID = "default";
const DECKS_KEY = "dm.decks.v1";
const ACTIVE_DECK_KEY = "dm.activeDeck.v1";
const SESSION_PREFIX = "dm.session.v1.";

export interface StoredSession {
  roomId: string;
  token: string;
}

export function makeId(): string {
  if (typeof crypto !== "undefined" && "randomUUID" in crypto) {
    return crypto.randomUUID();
  }
  return `id-${Date.now()}-${Math.random().toString(16).slice(2)}`;
}

function isDeck(value: unknown): value is Deck {
  if (!value || typeof value !== "object") return false;
  const candidate = value as Partial<Deck>;
  return (
    typeof candidate.id === "string" &&
    typeof candidate.name === "string" &&
    Array.isArray(candidate.cards) &&
    candidate.cards.every((card) => typeof card === "string")
  );
}

export function loadNickname(): string {
  try {
    return localStorage.getItem(NICKNAME_KEY) ?? "";
  } catch {
    return "";
  }
}

export function saveNickname(name: string): void {
  try {
    localStorage.setItem(NICKNAME_KEY, name);
  } catch {
    // Private browsing or a full quota should not break the lobby.
  }
}

function normalizeStoredAvatarId(raw: string | null): string {
  const trimmed = (raw ?? "").trim();
  if (/^[A-Za-z0-9_-]{1,32}$/.test(trimmed)) {
    return trimmed;
  }
  return DEFAULT_AVATAR_ID;
}

export function loadAvatar(): string {
  try {
    return normalizeStoredAvatarId(localStorage.getItem(AVATAR_KEY));
  } catch {
    return DEFAULT_AVATAR_ID;
  }
}

export function saveAvatar(avatarId: string): void {
  try {
    localStorage.setItem(AVATAR_KEY, normalizeStoredAvatarId(avatarId));
  } catch {
    // Ignore storage failures cleanly.
  }
}

export function loadDecks(): Deck[] {
  try {
    const raw = localStorage.getItem(DECKS_KEY);
    if (!raw) return [];
    const parsed: unknown = JSON.parse(raw);
    if (!Array.isArray(parsed)) return [];
    return parsed.filter(isDeck);
  } catch {
    return [];
  }
}

export function saveDecks(decks: Deck[]): void {
  try {
    localStorage.setItem(DECKS_KEY, JSON.stringify(decks));
  } catch {
    // Ignore storage failures; the deck still exists for this page session.
  }
}

export function loadActiveDeckId(): string | null {
  try {
    return localStorage.getItem(ACTIVE_DECK_KEY);
  } catch {
    return null;
  }
}

export function saveActiveDeckId(id: string): void {
  try {
    localStorage.setItem(ACTIVE_DECK_KEY, id);
  } catch {
    // Ignore storage failures.
  }
}

export function loadPrimaryDeck(): Deck | null {
  const decks = loadDecks();
  if (decks.length === 0) return null;
  const activeId = loadActiveDeckId();
  return (
    decks.find((deck) => deck.id === activeId && deck.cards.length === 40) ??
    decks.find((deck) => deck.cards.length === 40) ??
    null
  );
}

export function loadSession(roomId: string): StoredSession | null {
  try {
    const raw = localStorage.getItem(SESSION_PREFIX + roomId);
    if (!raw) return null;
    const parsed: unknown = JSON.parse(raw);
    if (
      parsed &&
      typeof parsed === "object" &&
      typeof (parsed as StoredSession).roomId === "string" &&
      typeof (parsed as StoredSession).token === "string" &&
      (parsed as StoredSession).roomId === roomId
    ) {
      return parsed as StoredSession;
    }
    return null;
  } catch {
    return null;
  }
}

export function saveSession(session: StoredSession): void {
  try {
    localStorage.setItem(
      SESSION_PREFIX + session.roomId,
      JSON.stringify(session),
    );
  } catch {
    // Ignore storage failures.
  }
}

export function clearSession(roomId: string): void {
  try {
    localStorage.removeItem(SESSION_PREFIX + roomId);
  } catch {
    // Ignore storage failures.
  }
}

export function roomShareUrl(roomId: string): string {
  return `${window.location.origin}/room/${encodeURIComponent(roomId)}`;
}
