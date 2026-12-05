import type { CardInfo } from "./types";

export const DECK_CODE_PREFIX = "DM1:";

function uuidToBytes(uid: string): Uint8Array {
  const hex = uid.trim().toLowerCase().replace(/-/g, "");
  if (!/^[0-9a-f]{32}$/.test(hex)) {
    throw new Error(`Invalid card UUID: ${uid}`);
  }
  const bytes = new Uint8Array(16);
  for (let i = 0; i < 16; i += 1) {
    bytes[i] = parseInt(hex.slice(i * 2, i * 2 + 2), 16);
  }
  return bytes;
}

function bytesToUuid(bytes: Uint8Array, offset: number): string {
  let hex = "";
  for (let i = 0; i < 16; i += 1) {
    hex += bytes[offset + i].toString(16).padStart(2, "0");
  }
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20, 32)}`;
}

function toBase64Url(bytes: Uint8Array): string {
  let bin = "";
  for (let i = 0; i < bytes.length; i += 1) {
    bin += String.fromCharCode(bytes[i]);
  }
  return btoa(bin).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

function fromBase64Url(encoded: string): Uint8Array {
  const clean = encoded.replace(/\s+/g, "");
  const padded = clean.replace(/-/g, "+").replace(/_/g, "/") + "=".repeat((4 - (clean.length % 4)) % 4);
  const bin = atob(padded);
  const bytes = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i += 1) {
    bytes[i] = bin.charCodeAt(i);
  }
  return bytes;
}

export function encodeDeckCode(name: string, cards: string[]): string {
  if (cards.length !== 40) {
    throw new Error(`Deck must contain exactly 40 cards (got ${cards.length})`);
  }
  const counts = new Map<string, number>();
  for (const raw of cards) {
    const uid = raw.trim().toLowerCase();
    uuidToBytes(uid);
    const next = (counts.get(uid) ?? 0) + 1;
    if (next > 4) {
      throw new Error(`Card ${uid} exceeds 4 copies`);
    }
    counts.set(uid, next);
  }

  const encoder = new TextEncoder();
  let cleanName = (name || "").trim() || "Exported Deck";
  let nameBytes = encoder.encode(cleanName);
  if (nameBytes.length > 50) {
    while (nameBytes.length > 50 && cleanName.length > 0) {
      cleanName = cleanName.slice(0, -1);
      nameBytes = encoder.encode(cleanName);
    }
  }

  const sortedUids = Array.from(counts.keys()).sort();
  const payload = new Uint8Array(3 + nameBytes.length + sortedUids.length * 17);
  let idx = 0;
  payload[idx++] = 1; // version
  payload[idx++] = nameBytes.length;
  payload.set(nameBytes, idx);
  idx += nameBytes.length;
  payload[idx++] = sortedUids.length;

  for (const uid of sortedUids) {
    payload.set(uuidToBytes(uid), idx);
    idx += 16;
    payload[idx++] = counts.get(uid) ?? 1;
  }

  return DECK_CODE_PREFIX + toBase64Url(payload);
}

export function decodeDeckCode(raw: string): { version: number; name: string; cards: string[] } {
  const trimmed = raw.trim();
  if (!trimmed.startsWith(DECK_CODE_PREFIX)) {
    throw new Error("Deck code must start with DM1:");
  }
  const body = trimmed.slice(DECK_CODE_PREFIX.length);
  if (!body || trimmed.length > 2048) {
    throw new Error("Invalid DM1 deck code length");
  }
  let bytes: Uint8Array;
  try {
    bytes = fromBase64Url(body);
  } catch {
    throw new Error("Invalid DM1 deck code encoding");
  }
  if (bytes.length < 4 || bytes.length > 1024) {
    throw new Error("Corrupted DM1 deck payload");
  }
  const version = bytes[0];
  if (version !== 1) {
    throw new Error(`Unsupported deck code version ${version}`);
  }
  const nameLen = bytes[1];
  if (2 + nameLen + 1 > bytes.length) {
    throw new Error("Truncated DM1 deck code header");
  }
  const name = new TextDecoder().decode(bytes.slice(2, 2 + nameLen)).trim() || "Imported Deck";
  const entryCount = bytes[2 + nameLen];
  const expectedLen = 2 + nameLen + 1 + entryCount * 17;
  if (bytes.length !== expectedLen) {
    throw new Error("Corrupted DM1 deck card list");
  }
  const cards: string[] = [];
  let offset = 3 + nameLen;
  for (let i = 0; i < entryCount; i += 1) {
    const uid = bytesToUuid(bytes, offset);
    const qty = bytes[offset + 16];
    offset += 17;
    if (qty < 1 || qty > 4) {
      throw new Error(`Invalid copy count ${qty} in deck code`);
    }
    for (let c = 0; c < qty; c += 1) {
      cards.push(uid);
    }
  }
  if (cards.length !== 40) {
    throw new Error(`Deck must decode to 40 cards (got ${cards.length})`);
  }
  return { version, name, cards };
}

export function formatPlainTextDeck(
  name: string,
  cards: string[],
  cardMap: Map<string, CardInfo>,
): string {
  const counts = new Map<string, number>();
  for (const uid of cards) {
    counts.set(uid, (counts.get(uid) ?? 0) + 1);
  }
  const rows = Array.from(counts.entries())
    .map(([uid, qty]) => {
      const info = cardMap.get(uid);
      return {
        qty,
        name: info?.name ?? uid,
        cost: info?.manaCost ?? 0,
      };
    })
    .sort((a, b) => a.cost - b.cost || a.name.localeCompare(b.name));
  return [`# ${name}`, ...rows.map((r) => `${r.qty}x ${r.name}`)].join("\n");
}
