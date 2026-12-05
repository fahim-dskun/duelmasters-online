import type {
  BattleEventCard,
  BattleEventMessage,
  CardState,
  ChatMessage,
  MatchState,
  PlayerState,
} from "./types";

export type BattleEffectKind =
  | "summon"
  | "mana"
  | "spell"
  | "death"
  | "combat"
  | "attack_blocked"
  | "shield_break"
  | "player_defeated";

export type BattleSoundKind =
  | "summon"
  | "spell"
  | "death"
  | "draw"
  | "discard"
  | "mana"
  | "shield_break"
  | "attack_blocked"
  | "combat"
  | "player_defeated"
  | "victory"
  | "defeat"
  | "turn_start"
  | "ui_click"
  | "deck_add"
  | "deck_remove"
  | "deck_save"
  | "room_create"
  | "room_join"
  | "rps_swoosh"
  | "card_select"
  | "card_deselect"
  | "card_preview"
  | "bot_add"
  | "bot_remove"
  | "bot_match_start"
  | "deck_select"
  | "deck_import"
  | "deck_export"
  | "tutorial_step"
  | "tutorial_lesson_complete"
  | "tutorial_complete"
  | "invalid_action"
  | "lobby_notify";

export type Civilization = "fire" | "water" | "nature" | "light" | "darkness";

export interface BattleEffect {
  kind: BattleEffectKind;
  player: string;
  name: string;
  card?: CardState;
  targetPlayer?: string;
  targetCard?: CardState;
  civilizations?: Civilization[];
  blocked?: boolean;
  count?: number;
  cardIds?: string[];
}

export interface BattleSoundCue {
  kind: BattleSoundKind;
  player?: string;
  civilizations?: string[];
}

export interface SoundStateOptions {
  skipDrawPlayers?: ReadonlySet<string>;
  skipDiscardPlayers?: ReadonlySet<string>;
  skipManaPlayers?: ReadonlySet<string>;
  castSpellCounts?: ReadonlyMap<string, number>;
}

const VALID_CIVILIZATIONS: ReadonlySet<string> = new Set([
  "fire",
  "water",
  "nature",
  "light",
  "darkness",
]);

export const BATTLE_MUTE_STORAGE_KEY = "dm.battleMuted";
export const BATTLE_VOLUME_STORAGE_KEY = "dm.volume.v1";

export function isBattleAudioMuted(): boolean {
  try {
    return typeof localStorage !== "undefined" && localStorage.getItem(BATTLE_MUTE_STORAGE_KEY) === "1";
  } catch {
    return false;
  }
}

export function setBattleAudioMuted(muted: boolean): void {
  try {
    if (typeof localStorage !== "undefined") {
      localStorage.setItem(BATTLE_MUTE_STORAGE_KEY, muted ? "1" : "0");
    }
  } catch {
    // Storage may be unavailable in private browsing or tests.
  }
}

export function getBattleAudioVolume(): number {
  try {
    if (typeof localStorage === "undefined") return 0.75;
    const raw = localStorage.getItem(BATTLE_VOLUME_STORAGE_KEY);
    if (raw === null || raw.trim() === "") return 0.75;
    const n = Number(raw);
    if (!Number.isFinite(n)) return 0.75;
    return Math.min(1, Math.max(0, n));
  } catch {
    return 0.75;
  }
}

export function setBattleAudioVolume(volume: number): number {
  const clamped = Number.isFinite(volume) ? Math.min(1, Math.max(0, volume)) : 0.75;
  try {
    if (typeof localStorage !== "undefined") {
      localStorage.setItem(BATTLE_VOLUME_STORAGE_KEY, String(clamped));
    }
  } catch {
    // Storage may be unavailable in private browsing or tests.
  }
  return clamped;
}

export function normalizeCivilizations(civilizations?: readonly string[]): Civilization[] {
  if (!civilizations?.length) return [];
  const seen = new Set<Civilization>();
  for (const raw of civilizations) {
    const normalized = raw.trim().toLowerCase();
    if (VALID_CIVILIZATIONS.has(normalized)) {
      seen.add(normalized as Civilization);
    }
  }
  return [...seen];
}

export function cardCivilizations(card?: Pick<CardState, "civilization" | "civilizations">): Civilization[] {
  if (!card) return [];
  if (card.civilizations?.length) {
    const list = normalizeCivilizations(card.civilizations);
    if (list.length > 0) return list;
  }
  return card.civilization ? normalizeCivilizations([card.civilization]) : [];
}

export function publicPlayers(state: MatchState): PlayerState[] {
  return [state.me, state.opponent, state.teammate, state.otherOpponent].filter(
    (p): p is PlayerState => !!p,
  );
}

/** Compare successive server snapshots, never locally predicted actions. A bounce
 * or evolution base disappearing is not a death; it must enter the graveyard. */
export function boardEffects(previous: MatchState, next: MatchState): BattleEffect[] {
  const effects: BattleEffect[] = [];
  for (const player of publicPlayers(next)) {
    const old = publicPlayers(previous).find((p) => p.username === player.username);
    if (!old) continue;
    const before = new Set(old.playzone.map((c) => c.virtualId));
    const after = new Set(player.playzone.map((c) => c.virtualId));
    const grave = new Map(player.graveyard.map((c) => [c.virtualId, c]));
    for (const card of player.playzone) {
      if (!before.has(card.virtualId)) {
        effects.push({ kind: "summon", player: player.username, name: card.name, card });
      }
    }
    for (const card of old.playzone) {
      if (!after.has(card.virtualId) && grave.has(card.virtualId)) {
        effects.push({ kind: "death", player: player.username, name: card.name, card });
      }
    }
  }
  return effects;
}

function isSystemMessage(state: MatchState, message: ChatMessage): boolean {
  if (!/^Server_[1-4]$/.test(message.sender) || message.color !== "#ccc") return false;
  // User names can include the server prefix in older lobbies. Never treat
  // a sender matching a real duelist as a system event.
  return !publicPlayers(state).some((p) => p.username === message.sender);
}

function toCardState(card?: BattleEventCard): CardState | undefined {
  if (!card) return undefined;
  return {
    virtualId: card.virtualId ?? "",
    uid: card.uid ?? "",
    name: card.name ?? "",
    civilization: card.civilization ?? "",
    civilizations: card.civilizations,
    flags: 0,
  };
}

/** Translate a server-confirmed battle_event message into visual effects and sound cues. */
export function battleEventToEffectAndSounds(event: BattleEventMessage): {
  effect?: BattleEffect;
  sounds: BattleSoundCue[];
} {
  const player = event.player ?? "";
  switch (event.kind) {
    case "spell_cast": {
      const card = toCardState(event.card);
      const civs = cardCivilizations(card);
      const name = card?.name || "Spell";
      return {
        effect: {
          kind: "spell",
          player,
          name,
          card,
          civilizations: civs,
        },
        sounds: [{ kind: "spell", player, civilizations: civs }],
      };
    }
    case "shield_break": {
      const count = event.count ?? event.cardIds?.length ?? 1;
      return {
        effect: {
          kind: "shield_break",
          player,
          name: `${count} shield${count === 1 ? "" : "s"} shattered`,
          targetPlayer: event.targetPlayer,
          count,
          cardIds: event.cardIds,
        },
        sounds: [{ kind: "shield_break", player }],
      };
    }
    case "attack_blocked": {
      const blocker = toCardState(event.card);
      const attacker = toCardState(event.targetCard);
      const blockerName = blocker?.name || "Blocker";
      const attackerName = attacker?.name || "attack";
      return {
        effect: {
          kind: "attack_blocked",
          player,
          name: `${blockerName} blocked ${attackerName}`,
          card: blocker,
          targetPlayer: event.targetPlayer,
          targetCard: attacker,
          blocked: true,
        },
        sounds: [{ kind: "attack_blocked", player }],
      };
    }
    case "combat": {
      const attacker = toCardState(event.card);
      const defender = toCardState(event.targetCard);
      const attackerName = attacker?.name || "Attacker";
      const defenderName = defender?.name || "Defender";
      return {
        effect: {
          kind: "combat",
          player,
          name: `${attackerName} vs ${defenderName}`,
          card: attacker,
          targetPlayer: event.targetPlayer,
          targetCard: defender,
          blocked: event.blocked,
        },
        // When blocked, attack_blocked already delivers the crisp shield-clank; play combat clash on unblocked creature battles.
        sounds: event.blocked ? [] : [{ kind: "combat", player }],
      };
    }
    case "player_defeated": {
      return {
        effect: {
          kind: "player_defeated",
          player,
          name: event.reason || `${player} was defeated!`,
        },
        sounds: [{ kind: "player_defeated", player }],
      };
    }
    default:
      return { sounds: [] };
  }
}

/** The current server reports all confirmed casts (including shield triggers)
 * via its seat-tagged system chat, before resolving or moving the spell. */
export function spellEffect(state: MatchState, message: ChatMessage): BattleEffect | undefined {
  if (!isSystemMessage(state, message)) return;
  const player = publicPlayers(state).find((p) =>
    message.message.startsWith(`${p.username} casted the spell `),
  );
  if (!player) return;
  const name = message.message.slice(`${player.username} casted the spell `.length);
  if (!name) return;
  return { kind: "spell", player: player.username, name };
}

/** Compare successive server snapshots for cards entering any player's manazone. */
export function manaEffects(previous: MatchState, next: MatchState): BattleEffect[] {
  const effects: BattleEffect[] = [];
  const prevPlayers = publicPlayers(previous);
  for (const player of publicPlayers(next)) {
    const old = prevPlayers.find((p) => p.username === player.username);
    if (!old) continue;
    const before = new Set(old.manazone.map((c) => c.virtualId));
    for (const card of player.manazone) {
      if (!before.has(card.virtualId)) {
        const civs = cardCivilizations(card);
        effects.push({
          kind: "mana",
          player: player.username,
          name: card.name,
          card,
          ...(civs.length > 0 ? { civilizations: civs } : {}),
        });
      }
    }
  }
  return effects;
}

/** Detect draw and discard sound cues from confirmed server system logs. */
export function soundEffectsFromChat(
  state: MatchState,
  message: ChatMessage,
): BattleSoundCue[] {
  if (!isSystemMessage(state, message)) return [];
  const cues: BattleSoundCue[] = [];
  for (const player of publicPlayers(state)) {
    const text = message.message;
    if (text.startsWith(`${player.username} drew `)) {
      const rest = text.slice(`${player.username} drew `.length);
      if (/^\d+ cards?$/.test(rest)) {
        cues.push({ kind: "draw", player: player.username });
        continue;
      }
    }
    if (
      text.includes(` from ${player.username}'s hand`) ||
      text.startsWith(`${player.username}'s hand was discarded`) ||
      text.startsWith(`${player.username} discarded `) ||
      text.startsWith(`${player.username} discards `)
    ) {
      cues.push({ kind: "discard", player: player.username });
    }
  }
  return cues;
}

/** Detect mana charging and fallback draw/discard transitions across state snapshots. */
export function soundEffectsFromState(
  previous: MatchState,
  next: MatchState,
  options: SoundStateOptions = {},
): BattleSoundCue[] {
  const cues: BattleSoundCue[] = [];
  const prevPlayers = publicPlayers(previous);

  for (const player of publicPlayers(next)) {
    const old = prevPlayers.find((p) => p.username === player.username);
    if (!old) continue;

    if (!options.skipManaPlayers?.has(player.username)) {
      const oldManaIds = new Set(old.manazone.map((c) => c.virtualId));
      if (player.manazone.some((c) => !oldManaIds.has(c.virtualId))) {
        cues.push({ kind: "mana", player: player.username });
      }
    }

    if (
      !options.skipDrawPlayers?.has(player.username) &&
      player.deck < old.deck &&
      player.handCount > old.handCount
    ) {
      cues.push({ kind: "draw", player: player.username });
    }

    if (!options.skipDiscardPlayers?.has(player.username)) {
      const oldGraveIds = new Set(old.graveyard.map((c) => c.virtualId));
      const oldBoardOrManaOrShieldIds = new Set([
        ...old.playzone.map((c) => c.virtualId),
        ...old.manazone.map((c) => c.virtualId),
        ...old.shieldzone.map((c) => c.virtualId),
      ]);
      const newNonBoardGrave = player.graveyard.filter(
        (c) => !oldGraveIds.has(c.virtualId) && !oldBoardOrManaOrShieldIds.has(c.virtualId),
      );
      if (newNonBoardGrave.length > 0) {
        const castCount = options.castSpellCounts?.get(player.username) ?? 0;
        if (player === next.me) {
          const oldHandIds = new Set(old.hand.map((c) => c.virtualId));
          const fromHand = newNonBoardGrave.filter((c) => oldHandIds.has(c.virtualId));
          if (fromHand.length - castCount > 0) {
            cues.push({ kind: "discard", player: player.username });
          }
        } else {
          const handDrop = old.handCount - player.handCount;
          if (handDrop - castCount > 0) {
            cues.push({ kind: "discard", player: player.username });
          }
        }
      }
    }
  }

  return cues;
}

interface ToneSpec {
  f: number;
  end: number;
  at: number;
  dur: number;
  vol: number;
  type: OscillatorType;
  filterType?: BiquadFilterType;
  filterFreq?: number;
  filterEnd?: number;
  filterQ?: number;
}

interface NoiseSpec {
  at: number;
  dur: number;
  vol: number;
  filterType: BiquadFilterType;
  freq: number;
  endFreq?: number;
  q?: number;
}

/** Original synthesized cues via Web Audio API, no external assets.
 * Playback starts only after a browser gesture; failures never interfere with game actions. */
export class BattleAudio {
  private context?: AudioContext;
  private noiseBuffer?: AudioBuffer;
  private lastPlayed: Partial<Record<BattleSoundKind, number>> = {};

  unlock() {
    try {
      const AudioCtor =
        window.AudioContext ??
        (window as Window & { webkitAudioContext?: typeof AudioContext }).webkitAudioContext;
      if (!AudioCtor) return;
      this.context ??= new AudioCtor();
      if (this.context.state === "suspended") {
        void this.context.resume().catch(() => {});
      }
    } catch {
      /* Audio is optional. */
    }
  }

  play(
    kind: BattleSoundKind,
    options?: { civilizations?: readonly string[] },
  ) {
    const ctx = this.context;
    if (!ctx) return;
    if (isBattleAudioMuted()) return;

    if (ctx.state === "suspended") {
      void ctx
        .resume()
        .then(() => {
          if (this.context === ctx && ctx.state === "running") {
            this.play(kind, options);
          }
        })
        .catch(() => {});
      return;
    }

    if (ctx.state !== "running") return;

    const now = ctx.currentTime;
    const minGap =
      kind === "ui_click" ||
      kind === "deck_add" ||
      kind === "deck_remove" ||
      kind === "card_select" ||
      kind === "card_deselect" ||
      kind === "card_preview"
        ? 0.045
        : kind === "victory" || kind === "defeat" || kind === "player_defeated"
          ? 0.25
          : 0.12;
    if (now - (this.lastPlayed[kind] ?? -10) < minGap) return;
    this.lastPlayed[kind] = now;

    try {
      switch (kind) {
        case "summon": {
          const civs = normalizeCivilizations(options?.civilizations);
          if (civs.length === 0) {
            this.playDefaultSummon(ctx, now);
          } else {
            this.playCivilizationSummon(ctx, now, civs);
          }
          break;
        }
        case "spell": {
          const civs = normalizeCivilizations(options?.civilizations);
          if (civs.length === 0) {
            this.playTones(ctx, now, [
              { f: 523, end: 659, at: 0, dur: 0.15, vol: 0.04, type: "sine" },
              { f: 784, end: 1047, at: 0.065, dur: 0.24, vol: 0.035, type: "sine" },
            ]);
          } else {
            this.playCivilizationSpell(ctx, now, civs);
          }
          break;
        }
        case "death":
          this.playDeath(ctx, now);
          break;
        case "draw":
          this.playDraw(ctx, now);
          break;
        case "discard":
          this.playDiscard(ctx, now);
          break;
        case "mana":
          this.playMana(ctx, now, normalizeCivilizations(options?.civilizations));
          break;
        case "shield_break":
          this.playShieldBreak(ctx, now);
          break;
        case "attack_blocked":
          this.playAttackBlocked(ctx, now);
          break;
        case "combat":
          this.playCombat(ctx, now);
          break;
        case "player_defeated":
          this.playPlayerDefeated(ctx, now);
          break;
        case "victory":
          this.playVictory(ctx, now);
          break;
        case "defeat":
          this.playDefeat(ctx, now);
          break;
        case "turn_start":
          this.playTones(ctx, now, [
            { f: 587.33, end: 590, at: 0, dur: 0.12, vol: 0.036, type: "sine" },
            { f: 880, end: 884, at: 0.065, dur: 0.2, vol: 0.032, type: "triangle" },
          ]);
          break;
        case "rps_swoosh":
          for (const at of [0, 0.24, 0.48]) {
            this.playNoise(ctx, now, { at, dur: 0.19, vol: 0.047, filterType: "bandpass", freq: 440, endFreq: 1800, q: 0.85 });
          }
          break;
        case "ui_click":
          this.playTones(ctx, now, [
            { f: 520, end: 290, at: 0, dur: 0.048, vol: 0.036, type: "triangle" },
            { f: 980, end: 720, at: 0, dur: 0.025, vol: 0.014, type: "sine" },
          ]);
          this.playNoise(ctx, now, {
            at: 0,
            dur: 0.022,
            vol: 0.022,
            filterType: "bandpass",
            freq: 2100,
            endFreq: 1400,
            q: 1.8,
          });
          break;
        case "deck_add":
          this.playTones(ctx, now, [
            { f: 540, end: 810, at: 0, dur: 0.055, vol: 0.032, type: "triangle" },
            { f: 1080, end: 1120, at: 0.025, dur: 0.045, vol: 0.018, type: "sine" },
          ]);
          this.playNoise(ctx, now, {
            at: 0,
            dur: 0.032,
            vol: 0.028,
            filterType: "bandpass",
            freq: 2200,
            endFreq: 3200,
            q: 2.0,
          });
          break;
        case "deck_remove":
          this.playTones(ctx, now, [
            { f: 460, end: 265, at: 0, dur: 0.06, vol: 0.028, type: "triangle" },
          ]);
          this.playNoise(ctx, now, {
            at: 0,
            dur: 0.036,
            vol: 0.024,
            filterType: "bandpass",
            freq: 1700,
            endFreq: 950,
            q: 1.8,
          });
          break;
        case "deck_save":
          this.playTones(ctx, now, [
            { f: 523.25, end: 525, at: 0, dur: 0.1, vol: 0.04, type: "sine" },
            { f: 659.25, end: 662, at: 0.055, dur: 0.12, vol: 0.038, type: "triangle" },
            { f: 1046.5, end: 1052, at: 0.11, dur: 0.2, vol: 0.034, type: "sine" },
          ]);
          break;
        case "room_create":
          this.playTones(ctx, now, [
            { f: 523.25, end: 526, at: 0, dur: 0.14, vol: 0.045, type: "sine" },
            { f: 783.99, end: 788, at: 0.055, dur: 0.16, vol: 0.038, type: "triangle" },
            { f: 1318.5, end: 1322, at: 0.115, dur: 0.24, vol: 0.034, type: "sine" },
          ]);
          break;
        case "room_join":
          this.playTones(ctx, now, [
            { f: 392, end: 396, at: 0, dur: 0.11, vol: 0.045, type: "sine" },
            { f: 587.33, end: 591, at: 0.06, dur: 0.18, vol: 0.04, type: "triangle" },
          ]);
          break;
        case "card_select":
          this.playTones(ctx, now, [
            { f: 560, end: 900, at: 0, dur: 0.052, vol: 0.03, type: "triangle" },
            { f: 1120, end: 1320, at: 0.012, dur: 0.04, vol: 0.016, type: "sine" },
          ]);
          this.playNoise(ctx, now, {
            at: 0,
            dur: 0.026,
            vol: 0.022,
            filterType: "bandpass",
            freq: 2100,
            endFreq: 3100,
            q: 2.0,
          });
          break;
        case "card_deselect":
          this.playTones(ctx, now, [
            { f: 620, end: 340, at: 0, dur: 0.05, vol: 0.026, type: "triangle" },
          ]);
          this.playNoise(ctx, now, {
            at: 0,
            dur: 0.024,
            vol: 0.018,
            filterType: "bandpass",
            freq: 1750,
            endFreq: 1050,
            q: 1.8,
          });
          break;
        case "card_preview":
          this.playTones(ctx, now, [
            { f: 480, end: 640, at: 0, dur: 0.045, vol: 0.018, type: "sine" },
          ]);
          this.playNoise(ctx, now, {
            at: 0,
            dur: 0.022,
            vol: 0.014,
            filterType: "bandpass",
            freq: 2400,
            endFreq: 1700,
            q: 2.2,
          });
          break;
        case "bot_add":
          this.playTones(ctx, now, [
            { f: 440, end: 660, at: 0, dur: 0.07, vol: 0.032, type: "triangle" },
            { f: 880, end: 920, at: 0.05, dur: 0.09, vol: 0.026, type: "sine" },
          ]);
          break;
        case "bot_remove":
          this.playTones(ctx, now, [
            { f: 620, end: 310, at: 0, dur: 0.09, vol: 0.028, type: "triangle" },
          ]);
          break;
        case "bot_match_start":
          this.playTones(ctx, now, [
            { f: 440, end: 445, at: 0, dur: 0.1, vol: 0.04, type: "triangle" },
            { f: 659.25, end: 665, at: 0.06, dur: 0.12, vol: 0.038, type: "triangle" },
            { f: 987.77, end: 992, at: 0.12, dur: 0.2, vol: 0.036, type: "sine" },
          ]);
          break;
        case "deck_select":
          this.playTones(ctx, now, [
            { f: 480, end: 690, at: 0, dur: 0.065, vol: 0.028, type: "triangle" },
          ]);
          break;
        case "deck_import":
          this.playTones(ctx, now, [
            { f: 392, end: 523.25, at: 0, dur: 0.08, vol: 0.034, type: "sine" },
            { f: 783.99, end: 790, at: 0.065, dur: 0.12, vol: 0.03, type: "triangle" },
          ]);
          break;
        case "deck_export":
          this.playTones(ctx, now, [
            { f: 523.25, end: 659.25, at: 0, dur: 0.07, vol: 0.03, type: "sine" },
            { f: 1046.5, end: 1050, at: 0.055, dur: 0.09, vol: 0.024, type: "triangle" },
          ]);
          break;
        case "tutorial_step":
          this.playTones(ctx, now, [
            { f: 587.33, end: 783.99, at: 0, dur: 0.09, vol: 0.036, type: "sine" },
            { f: 1174.66, end: 1180, at: 0.055, dur: 0.14, vol: 0.026, type: "triangle" },
          ]);
          break;
        case "tutorial_lesson_complete":
          this.playTones(ctx, now, [
            { f: 523.25, end: 526, at: 0, dur: 0.11, vol: 0.042, type: "triangle" },
            { f: 659.25, end: 662, at: 0.08, dur: 0.12, vol: 0.042, type: "triangle" },
            { f: 1046.5, end: 1052, at: 0.16, dur: 0.25, vol: 0.045, type: "sine" },
          ]);
          break;
        case "tutorial_complete":
          this.playVictory(ctx, now);
          break;
        case "invalid_action":
          this.playTones(ctx, now, [
            { f: 220, end: 165, at: 0, dur: 0.12, vol: 0.038, type: "sawtooth", filterType: "lowpass", filterFreq: 680, filterEnd: 300 },
          ]);
          break;
        case "lobby_notify":
          this.playTones(ctx, now, [
            { f: 698.46, end: 702, at: 0, dur: 0.08, vol: 0.03, type: "sine" },
            { f: 880, end: 885, at: 0.06, dur: 0.14, vol: 0.028, type: "sine" },
          ]);
          break;
      }
    } catch {
      /* Audio is optional. */
    }
  }

  private playDefaultSummon(ctx: AudioContext, now: number) {
    this.playTones(ctx, now, [
      { f: 155, end: 92, at: 0, dur: 0.2, vol: 0.085, type: "sine" },
      { f: 330, end: 440, at: 0.035, dur: 0.24, vol: 0.035, type: "triangle" },
    ]);
  }

  private playCivilizationSummon(
    ctx: AudioContext,
    now: number,
    civs: Civilization[],
  ) {
    // Equal-power gain scaling keeps multicolored cards balanced without clipping.
    const scale = 1 / Math.sqrt(civs.length);
    civs.forEach((civ, index) => {
      const start = now + index * 0.045;
      switch (civ) {
        case "fire":
          this.playTones(ctx, start, [
            { f: 165, end: 62, at: 0, dur: 0.18, vol: 0.075 * scale, type: "sine" },
            {
              f: 190,
              end: 112,
              at: 0.015,
              dur: 0.22,
              vol: 0.035 * scale,
              type: "sawtooth",
              filterType: "lowpass",
              filterFreq: 760,
              filterEnd: 240,
            },
          ]);
          this.playNoise(ctx, start, {
            at: 0,
            dur: 0.24,
            vol: 0.068 * scale,
            filterType: "bandpass",
            freq: 240,
            endFreq: 980,
            q: 1.4,
          });
          // Crackling ember bursts
          for (const [offset, freq] of [
            [0.025, 3200],
            [0.07, 4100],
            [0.125, 3500],
            [0.175, 4400],
          ] as const) {
            this.playNoise(ctx, start, {
              at: offset,
              dur: 0.026,
              vol: 0.045 * scale,
              filterType: "highpass",
              freq,
              q: 1.8,
            });
          }
          break;

        case "water":
          this.playTones(ctx, start, [
            { f: 185, end: 235, at: 0, dur: 0.22, vol: 0.036 * scale, type: "sine" },
            { f: 520, end: 650, at: 0, dur: 0.14, vol: 0.04 * scale, type: "sine" },
            { f: 690, end: 860, at: 0.055, dur: 0.16, vol: 0.038 * scale, type: "sine" },
            { f: 900, end: 1120, at: 0.11, dur: 0.18, vol: 0.032 * scale, type: "triangle" },
          ]);
          this.playNoise(ctx, start, {
            at: 0,
            dur: 0.28,
            vol: 0.052 * scale,
            filterType: "bandpass",
            freq: 380,
            endFreq: 1250,
            q: 3.2,
          });
          break;

        case "nature":
          this.playTones(ctx, start, [
            { f: 130.81, end: 128, at: 0, dur: 0.32, vol: 0.07 * scale, type: "sine" },
            { f: 196, end: 194, at: 0.01, dur: 0.28, vol: 0.038 * scale, type: "triangle" },
            { f: 392, end: 390, at: 0.025, dur: 0.25, vol: 0.04 * scale, type: "sine" },
            { f: 587.33, end: 585, at: 0.065, dur: 0.26, vol: 0.03 * scale, type: "sine" },
          ]);
          this.playNoise(ctx, start, {
            at: 0.01,
            dur: 0.1,
            vol: 0.02 * scale,
            filterType: "bandpass",
            freq: 1750,
            endFreq: 1200,
            q: 2.0,
          });
          break;

        case "light":
          this.playTones(ctx, start, [
            { f: 880, end: 882, at: 0, dur: 0.28, vol: 0.035 * scale, type: "sine" },
            { f: 1318.5, end: 1323, at: 0.025, dur: 0.3, vol: 0.03 * scale, type: "sine" },
            { f: 1760, end: 1767, at: 0.05, dur: 0.32, vol: 0.025 * scale, type: "triangle" },
            { f: 2637, end: 2645, at: 0.075, dur: 0.26, vol: 0.018 * scale, type: "sine" },
          ]);
          this.playNoise(ctx, start, {
            at: 0.02,
            dur: 0.2,
            vol: 0.016 * scale,
            filterType: "highpass",
            freq: 5200,
            q: 1.2,
          });
          break;

        case "darkness":
          this.playTones(ctx, start, [
            { f: 96, end: 38, at: 0, dur: 0.34, vol: 0.095 * scale, type: "sine" },
            {
              f: 110,
              end: 82,
              at: 0.01,
              dur: 0.3,
              vol: 0.036 * scale,
              type: "sawtooth",
              filterType: "lowpass",
              filterFreq: 440,
              filterEnd: 95,
            },
            {
              f: 115,
              end: 85,
              at: 0.02,
              dur: 0.28,
              vol: 0.03 * scale,
              type: "triangle",
              filterType: "lowpass",
              filterFreq: 380,
              filterEnd: 90,
            },
          ]);
          this.playNoise(ctx, start, {
            at: 0,
            dur: 0.26,
            vol: 0.042 * scale,
            filterType: "lowpass",
            freq: 320,
            endFreq: 110,
            q: 1.5,
          });
          break;
      }
    });
  }

  private playDraw(ctx: AudioContext, now: number) {
    // Cardstock slide followed by crisp snap.
    this.playNoise(ctx, now, {
      at: 0,
      dur: 0.085,
      vol: 0.055,
      filterType: "bandpass",
      freq: 920,
      endFreq: 2400,
      q: 1.8,
    });
    this.playNoise(ctx, now, {
      at: 0.065,
      dur: 0.032,
      vol: 0.065,
      filterType: "bandpass",
      freq: 3200,
      endFreq: 2500,
      q: 2.0,
    });
    this.playTones(ctx, now, [
      { f: 280, end: 140, at: 0.065, dur: 0.04, vol: 0.03, type: "sine" },
    ]);
  }

  private playDiscard(ctx: AudioContext, now: number) {
    // Staggered descending flutter bursts.
    this.playNoise(ctx, now, {
      at: 0,
      dur: 0.048,
      vol: 0.05,
      filterType: "bandpass",
      freq: 1400,
      endFreq: 900,
      q: 1.6,
    });
    this.playNoise(ctx, now, {
      at: 0.05,
      dur: 0.048,
      vol: 0.042,
      filterType: "bandpass",
      freq: 1150,
      endFreq: 750,
      q: 1.6,
    });
    this.playNoise(ctx, now, {
      at: 0.105,
      dur: 0.05,
      vol: 0.032,
      filterType: "bandpass",
      freq: 900,
      endFreq: 540,
      q: 1.5,
    });
    this.playTones(ctx, now, [
      { f: 165, end: 95, at: 0.09, dur: 0.075, vol: 0.025, type: "sine" },
    ]);
  }

  private playMana(ctx: AudioContext, now: number, civs: Civilization[] = []) {
    // Tactile card placement swoosh + ascending crystalline mana lock-in chord.
    this.playNoise(ctx, now, {
      at: 0,
      dur: 0.16,
      vol: 0.03,
      filterType: "bandpass",
      freq: 520,
      endFreq: 1950,
      q: 2.2,
    });
    this.playTones(ctx, now, [
      { f: 293.66, end: 587.33, at: 0, dur: 0.18, vol: 0.044, type: "sine" },
      { f: 440, end: 880, at: 0.02, dur: 0.18, vol: 0.032, type: "triangle" },
      { f: 1174.66, end: 1180, at: 0.11, dur: 0.16, vol: 0.028, type: "sine" },
    ]);
    if (civs.length === 0) return;

    const scale = 1 / Math.sqrt(civs.length);
    civs.forEach((civ, index) => {
      const start = now + 0.04 + index * 0.035;
      switch (civ) {
        case "fire":
          this.playTones(ctx, start, [
            { f: 523.25, end: 783.99, at: 0, dur: 0.14, vol: 0.024 * scale, type: "triangle" },
          ]);
          break;
        case "water":
          this.playTones(ctx, start, [
            { f: 987.77, end: 1318.5, at: 0, dur: 0.16, vol: 0.022 * scale, type: "sine" },
          ]);
          break;
        case "nature":
          this.playTones(ctx, start, [
            { f: 392.0, end: 587.33, at: 0, dur: 0.17, vol: 0.026 * scale, type: "sine" },
          ]);
          break;
        case "light":
          this.playTones(ctx, start, [
            { f: 1318.5, end: 1760, at: 0, dur: 0.16, vol: 0.02 * scale, type: "sine" },
          ]);
          break;
        case "darkness":
          this.playTones(ctx, start, [
            { f: 246.94, end: 369.99, at: 0, dur: 0.18, vol: 0.026 * scale, type: "triangle" },
          ]);
          break;
      }
    });
  }

  private playCivilizationSpell(
    ctx: AudioContext,
    now: number,
    civs: Civilization[],
  ) {
    const scale = 1 / Math.sqrt(civs.length);
    civs.forEach((civ, index) => {
      const start = now + index * 0.04;
      switch (civ) {
        case "fire":
          this.playTones(ctx, start, [
            { f: 440, end: 880, at: 0, dur: 0.16, vol: 0.04 * scale, type: "sawtooth", filterType: "lowpass", filterFreq: 1800, filterEnd: 900 },
            { f: 659, end: 1175, at: 0.05, dur: 0.2, vol: 0.036 * scale, type: "triangle" },
          ]);
          this.playNoise(ctx, start, { at: 0, dur: 0.22, vol: 0.045 * scale, filterType: "bandpass", freq: 550, endFreq: 2200, q: 1.6 });
          break;
        case "water":
          this.playTones(ctx, start, [
            { f: 587, end: 880, at: 0, dur: 0.16, vol: 0.04 * scale, type: "sine" },
            { f: 880, end: 1318, at: 0.055, dur: 0.22, vol: 0.035 * scale, type: "sine" },
            { f: 1174, end: 1568, at: 0.11, dur: 0.18, vol: 0.026 * scale, type: "triangle" },
          ]);
          this.playNoise(ctx, start, { at: 0.01, dur: 0.2, vol: 0.035 * scale, filterType: "bandpass", freq: 900, endFreq: 2100, q: 3.0 });
          break;
        case "nature":
          this.playTones(ctx, start, [
            { f: 392, end: 523.25, at: 0, dur: 0.18, vol: 0.042 * scale, type: "triangle" },
            { f: 587.33, end: 783.99, at: 0.06, dur: 0.24, vol: 0.036 * scale, type: "sine" },
          ]);
          this.playNoise(ctx, start, { at: 0.02, dur: 0.14, vol: 0.022 * scale, filterType: "bandpass", freq: 1400, endFreq: 900, q: 1.8 });
          break;
        case "light":
          this.playTones(ctx, start, [
            { f: 659.25, end: 987.77, at: 0, dur: 0.18, vol: 0.036 * scale, type: "sine" },
            { f: 987.77, end: 1318.5, at: 0.045, dur: 0.22, vol: 0.032 * scale, type: "sine" },
            { f: 1568, end: 2093, at: 0.09, dur: 0.24, vol: 0.024 * scale, type: "triangle" },
          ]);
          break;
        case "darkness":
          this.playTones(ctx, start, [
            { f: 220, end: 146.83, at: 0, dur: 0.24, vol: 0.05 * scale, type: "sawtooth", filterType: "lowpass", filterFreq: 680, filterEnd: 220 },
            { f: 311.13, end: 466.16, at: 0.05, dur: 0.22, vol: 0.032 * scale, type: "triangle" },
          ]);
          this.playNoise(ctx, start, { at: 0, dur: 0.22, vol: 0.032 * scale, filterType: "lowpass", freq: 520, endFreq: 180, q: 1.4 });
          break;
      }
    });
  }

  private playDeath(ctx: AudioContext, now: number) {
    // Low creature fall thud + dissolving crumble sweep.
    this.playTones(ctx, now, [
      { f: 145, end: 46, at: 0, dur: 0.22, vol: 0.068, type: "sine" },
      { f: 220, end: 92, at: 0.015, dur: 0.18, vol: 0.032, type: "triangle" },
    ]);
    this.playNoise(ctx, now, {
      at: 0,
      dur: 0.22,
      vol: 0.046,
      filterType: "bandpass",
      freq: 1300,
      endFreq: 240,
      q: 1.6,
    });
  }

  private playShieldBreak(ctx: AudioContext, now: number) {
    // Crisp glass/energy shatter: percussive transient + staggered high crystalline shards.
    this.playTones(ctx, now, [
      { f: 210, end: 72, at: 0, dur: 0.14, vol: 0.065, type: "sine" },
      { f: 2180, end: 1480, at: 0.005, dur: 0.11, vol: 0.042, type: "triangle" },
      { f: 3340, end: 2290, at: 0.035, dur: 0.12, vol: 0.036, type: "sine" },
      { f: 4620, end: 3120, at: 0.075, dur: 0.14, vol: 0.028, type: "sine" },
    ]);
    this.playNoise(ctx, now, {
      at: 0,
      dur: 0.09,
      vol: 0.072,
      filterType: "highpass",
      freq: 2600,
      q: 1.2,
    });
    this.playNoise(ctx, now, {
      at: 0.055,
      dur: 0.13,
      vol: 0.048,
      filterType: "bandpass",
      freq: 4200,
      endFreq: 1900,
      q: 2.0,
    });
  }

  private playAttackBlocked(ctx: AudioContext, now: number) {
    // Defensive shield-block clank + resonant barrier deflection.
    this.playTones(ctx, now, [
      { f: 160, end: 78, at: 0, dur: 0.15, vol: 0.075, type: "sine" },
      { f: 340, end: 315, at: 0, dur: 0.22, vol: 0.05, type: "triangle" },
      { f: 685, end: 640, at: 0.005, dur: 0.2, vol: 0.04, type: "square", filterType: "bandpass", filterFreq: 950, filterQ: 2.2 },
      { f: 1120, end: 980, at: 0.01, dur: 0.16, vol: 0.026, type: "sine" },
    ]);
    this.playNoise(ctx, now, {
      at: 0,
      dur: 0.08,
      vol: 0.065,
      filterType: "bandpass",
      freq: 1650,
      endFreq: 750,
      q: 2.2,
    });
  }

  private playCombat(ctx: AudioContext, now: number) {
    // Creature vs creature slash & impact clash.
    this.playNoise(ctx, now, {
      at: 0,
      dur: 0.085,
      vol: 0.055,
      filterType: "bandpass",
      freq: 700,
      endFreq: 2900,
      q: 2.0,
    });
    this.playTones(ctx, now, [
      { f: 190, end: 68, at: 0.035, dur: 0.15, vol: 0.072, type: "sine" },
      { f: 520, end: 290, at: 0.035, dur: 0.12, vol: 0.038, type: "sawtooth", filterType: "lowpass", filterFreq: 1400, filterEnd: 420 },
    ]);
  }

  private playPlayerDefeated(ctx: AudioContext, now: number) {
    // Dramatic knockout boom + descending brass power-down.
    this.playTones(ctx, now, [
      { f: 118, end: 34, at: 0, dur: 0.45, vol: 0.1, type: "sine" },
      { f: 246.94, end: 110, at: 0.02, dur: 0.38, vol: 0.045, type: "sawtooth", filterType: "lowpass", filterFreq: 780, filterEnd: 180 },
      { f: 185, end: 73.42, at: 0.12, dur: 0.42, vol: 0.042, type: "triangle" },
    ]);
    this.playNoise(ctx, now, {
      at: 0,
      dur: 0.34,
      vol: 0.065,
      filterType: "lowpass",
      freq: 620,
      endFreq: 130,
      q: 1.4,
    });
  }

  private playVictory(ctx: AudioContext, now: number) {
    // Celebratory victory fanfare: bright ascending C-major arpeggio + warm chord shimmer.
    this.playTones(ctx, now, [
      { f: 523.25, end: 525, at: 0, dur: 0.16, vol: 0.055, type: "triangle" },
      { f: 659.25, end: 662, at: 0.1, dur: 0.16, vol: 0.055, type: "triangle" },
      { f: 783.99, end: 787, at: 0.2, dur: 0.18, vol: 0.06, type: "triangle" },
      { f: 1046.5, end: 1052, at: 0.31, dur: 0.52, vol: 0.065, type: "sine" },
      // Warm harmonic chord backing
      { f: 523.25, end: 524, at: 0.31, dur: 0.5, vol: 0.032, type: "sine" },
      { f: 659.25, end: 660, at: 0.31, dur: 0.5, vol: 0.028, type: "sine" },
      { f: 783.99, end: 785, at: 0.31, dur: 0.5, vol: 0.028, type: "triangle" },
      { f: 1567.98, end: 1572, at: 0.4, dur: 0.38, vol: 0.02, type: "sine" },
    ]);
  }

  private playDefeat(ctx: AudioContext, now: number) {
    // Solemn descending minor cadence for the losing side.
    this.playTones(ctx, now, [
      { f: 392.0, end: 388, at: 0, dur: 0.22, vol: 0.045, type: "triangle" },
      { f: 311.13, end: 308, at: 0.17, dur: 0.24, vol: 0.042, type: "triangle" },
      { f: 261.63, end: 256, at: 0.34, dur: 0.45, vol: 0.048, type: "sine" },
      { f: 130.81, end: 126, at: 0.34, dur: 0.45, vol: 0.04, type: "sine" },
    ]);
  }

  private playTones(ctx: AudioContext, baseTime: number, tones: readonly ToneSpec[]) {
    const masterVol = getBattleAudioVolume();
    if (masterVol <= 0) return;
    for (const t of tones) {
      const osc = ctx.createOscillator();
      const gain = ctx.createGain();
      const start = baseTime + t.at;
      osc.type = t.type;
      osc.frequency.setValueAtTime(Math.max(20, t.f), start);
      osc.frequency.exponentialRampToValueAtTime(Math.max(20, t.end), start + t.dur);

      gain.gain.setValueAtTime(0.0001, start);
      gain.gain.exponentialRampToValueAtTime(Math.max(0.0002, t.vol * masterVol), start + Math.min(0.015, t.dur * 0.35));
      gain.gain.exponentialRampToValueAtTime(0.0001, start + t.dur);

      if (t.filterType && typeof ctx.createBiquadFilter === "function") {
        const filter = ctx.createBiquadFilter();
        filter.type = t.filterType;
        filter.frequency.setValueAtTime(Math.max(20, t.filterFreq ?? 800), start);
        if (t.filterEnd !== undefined) {
          filter.frequency.exponentialRampToValueAtTime(Math.max(20, t.filterEnd), start + t.dur);
        }
        if (t.filterQ !== undefined) {
          filter.Q.setValueAtTime(t.filterQ, start);
        }
        osc.connect(filter);
        filter.connect(gain);
        gain.connect(ctx.destination);
        osc.onended = () => {
          osc.disconnect();
          filter.disconnect();
          gain.disconnect();
        };
      } else {
        osc.connect(gain);
        gain.connect(ctx.destination);
        osc.onended = () => {
          osc.disconnect();
          gain.disconnect();
        };
      }

      osc.start(start);
      osc.stop(start + t.dur + 0.01);
    }
  }

  private playNoise(ctx: AudioContext, baseTime: number, spec: NoiseSpec) {
    if (
      typeof ctx.createBuffer !== "function" ||
      typeof ctx.createBufferSource !== "function" ||
      typeof ctx.createBiquadFilter !== "function"
    ) {
      return;
    }

    const buffer = this.ensureNoiseBuffer(ctx);
    const source = ctx.createBufferSource();
    source.buffer = buffer;

    const filter = ctx.createBiquadFilter();
    filter.type = spec.filterType;
    const start = baseTime + spec.at;
    filter.frequency.setValueAtTime(Math.max(20, spec.freq), start);
    if (spec.endFreq !== undefined) {
      filter.frequency.exponentialRampToValueAtTime(Math.max(20, spec.endFreq), start + spec.dur);
    }
    if (spec.q !== undefined) {
      filter.Q.setValueAtTime(spec.q, start);
    }

    const masterVol = getBattleAudioVolume();
    if (masterVol <= 0) return;
    const gain = ctx.createGain();
    gain.gain.setValueAtTime(0.0001, start);
    gain.gain.exponentialRampToValueAtTime(
      Math.max(0.0002, spec.vol * masterVol),
      start + Math.min(0.012, spec.dur * 0.3),
    );
    gain.gain.exponentialRampToValueAtTime(0.0001, start + spec.dur);

    source.connect(filter);
    filter.connect(gain);
    gain.connect(ctx.destination);
    source.onended = () => {
      source.disconnect();
      filter.disconnect();
      gain.disconnect();
    };
    source.start(start);
    source.stop(start + spec.dur + 0.01);
  }

  private ensureNoiseBuffer(ctx: AudioContext): AudioBuffer {
    if (this.noiseBuffer && this.noiseBuffer.sampleRate === ctx.sampleRate) {
      return this.noiseBuffer;
    }
    const sampleRate = ctx.sampleRate || 44100;
    const length = Math.max(1, Math.floor(sampleRate * 0.5));
    const buffer = ctx.createBuffer(1, length, sampleRate);
    const data = buffer.getChannelData(0);
    for (let i = 0; i < length; i += 1) {
      data[i] = Math.random() * 2 - 1;
    }
    this.noiseBuffer = buffer;
    return buffer;
  }

  close() {
    if (this.context) {
      void this.context.close().catch(() => {});
    }
    this.context = undefined;
    this.noiseBuffer = undefined;
  }
}

let sharedBattleAudio: BattleAudio | undefined;

export function getBattleAudio(): BattleAudio {
  sharedBattleAudio ??= new BattleAudio();
  return sharedBattleAudio;
}

export function playUiClickSound(): void {
  if (isBattleAudioMuted()) return;
  const audio = getBattleAudio();
  audio.unlock();
  audio.play("ui_click");
}

export function playCardSelectSound(): void {
  if (isBattleAudioMuted()) return;
  const audio = getBattleAudio();
  audio.unlock();
  audio.play("card_select");
}

export function playCardDeselectSound(): void {
  if (isBattleAudioMuted()) return;
  const audio = getBattleAudio();
  audio.unlock();
  audio.play("card_deselect");
}

export function playCardPreviewSound(): void {
  if (isBattleAudioMuted()) return;
  const audio = getBattleAudio();
  audio.unlock();
  audio.play("card_preview");
}

export function playNamedCue(kind: BattleSoundKind, civilizations?: string[]): void {
  if (isBattleAudioMuted()) return;
  const audio = getBattleAudio();
  audio.unlock();
  audio.play(kind, civilizations ? { civilizations } : undefined);
}

export const playBotAddSound = () => playNamedCue("bot_add");
export const playBotRemoveSound = () => playNamedCue("bot_remove");
export const playBotStartSound = () => playNamedCue("bot_match_start");
export const playDeckSelectSound = () => playNamedCue("deck_select");
export const playDeckCodeSound = (imported: boolean) => playNamedCue(imported ? "deck_import" : "deck_export");
export const playTutorialStepSound = () => playNamedCue("tutorial_step");
export const playTutorialLessonCompleteSound = () => playNamedCue("tutorial_lesson_complete");
export const playTutorialCompleteSound = () => playNamedCue("tutorial_complete");
export const playInvalidActionSound = () => playNamedCue("invalid_action");
export const playLobbyNotifySound = () => playNamedCue("lobby_notify");
