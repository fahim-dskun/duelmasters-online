import { useEffect, useState } from "react";
import {
  APP_DISPLAY_NAME,
  APP_SHORT_VERSION,
  AvatarBadge,
  getBattleAudio,
  isBattleAudioMuted,
  playUiClickSound,
  setBattleAudioMuted,
} from "../../../packages/duel-interface";
import duelMastersLogo from "../../../images/DuelMasters_Logo.png";
import { api, errorMessage } from "../api";
import {
  clearGuestHistory,
  loadActiveDeckId,
  loadAvatar,
  loadDecks,
  loadGuestHistory,
  loadGuestStats,
  loadGuestTutorialProgress,
  loadNickname,
  loadPrimaryDeck,
  makeId,
  saveActiveDeckId,
  saveAvatar,
  saveDecks,
  saveGuestTutorialLesson,
  saveNickname,
  saveSession,
} from "../storage";
import {
  formatTurnTimerShort,
  TURN_TIMER_OPTIONS,
  type AccountUser,
  type CardInfo,
  type Deck,
  type Health,
  type LastResult,
  type MatchHistoryRecord,
  type PlayerStatsCategory,
  type PremadeDeckTemplate,
  type PublicRoomSummary,
  type RoomMode,
  type TurnTimerPreset,
  type TutorialLessonProgress,
} from "../types";
import { AuthModal } from "./AuthModal";
import { DeckBuilder } from "./DeckBuilder";
import { Footer } from "./Footer";
import { MatchHistoryModal } from "./MatchHistoryModal";
import { PlayVsBotModal } from "./PlayVsBotModal";
import { PreMadeDecksModal } from "./PreMadeDecksModal";
import { SettingsModal } from "./SettingsModal";
import { TUTORIAL_LESSONS, Tutorial } from "./Tutorial";

interface HomeProps {
  onOpenRoom: (roomId: string) => void;
}

function extractRoomId(input: string): string {
  const trimmed = input.trim();
  const linked = /\/room\/([^/?#]+)/i.exec(trimmed);
  const candidate = linked ? decodeURIComponent(linked[1]) : trimmed;
  return /^[A-Za-z0-9_-]{3,64}$/.test(candidate) ? candidate : "";
}

const AMBIENT_MOTES = [
  { left: "12%", top: "18%", size: 4, delay: "0s", gold: false },
  { left: "24%", top: "30%", size: 3, delay: "1.4s", gold: true },
  { left: "78%", top: "16%", size: 4, delay: "0.7s", gold: false },
  { left: "86%", top: "34%", size: 3, delay: "2.3s", gold: true },
  { left: "18%", top: "68%", size: 3, delay: "3.1s", gold: false },
  { left: "82%", top: "72%", size: 4, delay: "1.9s", gold: false },
] as const;

export function Home({ onOpenRoom }: HomeProps) {
  const [nickname, setNickname] = useState(() => loadNickname());
  const [avatar, setAvatar] = useState(() => loadAvatar());
  const [mode, setMode] = useState<RoomMode>("1v1");
  const [isPublic, setIsPublic] = useState(true);
  const [turnTimer, setTurnTimer] = useState<TurnTimerPreset>("default");
  const [allowSpectators, setAllowSpectators] = useState(true);
  const [spectatorRevealHands, setSpectatorRevealHands] = useState(true);
  const [joinCode, setJoinCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [health, setHealth] = useState<Health | null>(null);
  const [publicRooms, setPublicRooms] = useState<PublicRoomSummary[]>([]);
  const [roomsStatus, setRoomsStatus] = useState<"loading" | "ready" | "error">("loading");
  const [refreshKey, setRefreshKey] = useState(0);
  const [muted, setMuted] = useState(() => isBattleAudioMuted());
  const [showSettings, setShowSettings] = useState(false);
  const [showAuthModal, setShowAuthModal] = useState(false);
  const [authMode, setAuthMode] = useState<"login" | "signup" | "recover">("login");
  const [accountUser, setAccountUser] = useState<AccountUser | null>(null);
  const [authAvailable, setAuthAvailable] = useState(false);
  const [dbAvailable, setDbAvailable] = useState(true);
  const [decks, setDecks] = useState<Deck[]>(() => loadDecks());
  const [activeDeckId, setActiveDeckId] = useState<string | null>(() => loadActiveDeckId());
  const [templates, setTemplates] = useState<PremadeDeckTemplate[]>([]);
  const [cards, setCards] = useState<CardInfo[] | null>(null);
  const [showPlayVsBot, setShowPlayVsBot] = useState(false);
  const [showTutorial, setShowTutorial] = useState(false);
  const [showPremade, setShowPremade] = useState(false);
  const [showBuilder, setShowBuilder] = useState(false);
  const [showHistory, setShowHistory] = useState(false);
  const [historyRows, setHistoryRows] = useState<MatchHistoryRecord[]>(() => loadGuestHistory());
  const [statsRows, setStatsRows] = useState<PlayerStatsCategory[]>(() => loadGuestStats());
  const [tutorialProgress, setTutorialProgress] = useState<Record<string, TutorialLessonProgress>>(() =>
    loadGuestTutorialProgress() as Record<string, TutorialLessonProgress>,
  );
  const nameEntered = Boolean(nickname.trim()) && !["server", "spectator"].includes(nickname.trim().toLowerCase());
  const [healthError, setHealthError] = useState(false);
  const [lastResult] = useState<LastResult | null>(() => {
    try {
      const raw = sessionStorage.getItem("dm.lastResult");
      if (!raw) return null;
      sessionStorage.removeItem("dm.lastResult");
      return JSON.parse(raw) as LastResult;
    } catch {
      return null;
    }
  });

  useEffect(() => {
    const audio = getBattleAudio();
    const unlock = () => {
      if (!isBattleAudioMuted()) audio.unlock();
    };
    window.addEventListener("pointerdown", unlock);
    window.addEventListener("keydown", unlock);
    return () => {
      window.removeEventListener("pointerdown", unlock);
      window.removeEventListener("keydown", unlock);
    };
  }, []);

  const syncAccountData = async (user: AccountUser | null) => {
    setAccountUser(user);
    if (!user) {
      setDecks(loadDecks());
      setActiveDeckId(loadActiveDeckId());
      setHistoryRows(loadGuestHistory());
      setStatsRows(loadGuestStats());
      setTutorialProgress(loadGuestTutorialProgress() as Record<string, TutorialLessonProgress>);
      return;
    }
    setNickname(user.displayName);
    setAvatar(user.avatarId || "default");
    saveNickname(user.displayName);
    saveAvatar(user.avatarId || "default");
    try {
      const [decksRes, tutRes, histRes] = await Promise.all([
        api.accountDecks(),
        api.accountTutorialGet(),
        api.accountHistoryGet(),
      ]);
      setDecks(decksRes.decks);
      setActiveDeckId(decksRes.activeDeckId || decksRes.decks[0]?.id || null);
      saveDecks(decksRes.decks);
      if (decksRes.activeDeckId) saveActiveDeckId(decksRes.activeDeckId);
      const map: Record<string, TutorialLessonProgress> = {};
      for (const l of tutRes.lessons ?? []) {
        map[l.lessonId] = l;
      }
      setTutorialProgress(map);
      setHistoryRows(histRes.history ?? []);
      setStatsRows(histRes.stats ?? []);
    } catch {
      // Keep local view if DB temporarily unreachable.
    }
  };

  useEffect(() => {
    let cancelled = false;
    api
      .health()
      .then((next) => {
        if (!cancelled) {
          setHealth(next);
          setHealthError(false);
        }
      })
      .catch(() => {
        if (!cancelled) setHealthError(true);
      });
    api
      .deckTemplates()
      .then((list) => {
        if (!cancelled) setTemplates(Array.isArray(list) ? list : []);
      })
      .catch(() => {});
    api
      .authMe()
      .then((res) => {
        if (cancelled) return;
        setAuthAvailable(Boolean(res.authEnabled));
        setDbAvailable(res.dbAvailable ?? true);
        if (res.user) {
          void syncAccountData(res.user);
        }
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, []);

  // Discovery is enabled after a player enters a display name. Never send
  // that name (or their saved deck library) just to browse the directory.
  useEffect(() => {
    if (!nameEntered) return;
    let stopped = false;
    let timer: number | undefined;
    const controller = new AbortController();
    const refresh = async () => {
      try {
        const rooms = await api.publicRooms(controller.signal);
        if (!stopped) {
          setPublicRooms(rooms);
          setRoomsStatus("ready");
        }
      } catch {
        if (!stopped) setRoomsStatus("error");
      } finally {
        if (!stopped) timer = window.setTimeout(refresh, 4000);
      }
    };
    void refresh();
    return () => {
      stopped = true;
      controller.abort();
      window.clearTimeout(timer);
    };
  }, [nameEntered, refreshKey]);

  const toggleSound = () => {
    const next = !muted;
    setMuted(next);
    setBattleAudioMuted(next);
    if (!next) {
      const audio = getBattleAudio();
      audio.unlock();
      audio.play("ui_click");
    }
  };

  const openPublicRoom = (roomId: string) => {
    if (!nameEntered) return;
    playUiClickSound();
    saveNickname(nickname.trim());
    onOpenRoom(roomId);
  };

  const createRoom = async () => {
    playUiClickSound();
    const name = nickname.trim();
    if (!name) {
      setError("Choose a player name first.");
      return;
    }

    const audio = getBattleAudio();
    audio.unlock();
    setBusy(true);
    setError(null);
    try {
      const deck =
        decks.find((d) => d.id === activeDeckId && d.cards.length === 40) ??
        decks.find((d) => d.cards.length === 40) ??
        loadPrimaryDeck();
      const response = await api.createRoom({
        username: name,
        avatar,
        deck: deck?.cards,
        deckName: deck?.name,
        mode,
        public: isPublic,
        turnTimer,
        allowSpectators,
        spectatorRevealHands: allowSpectators ? spectatorRevealHands : false,
      });
      audio.play("room_create");
      saveNickname(name);
      saveAvatar(avatar);
      saveSession({ roomId: response.room.id, token: response.token });
      onOpenRoom(response.room.id);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  const joinRoom = (event: React.FormEvent) => {
    event.preventDefault();
    playUiClickSound();
    const roomId = extractRoomId(joinCode);
    if (!roomId) {
      setError("Paste the invite link or the room code from your friend.");
      return;
    }
    const name = nickname.trim();
    if (name) saveNickname(name);
    setError(null);
    onOpenRoom(roomId);
  };

  const resultText = lastResult
    ? lastResult.teamDuel === false
      ? `${lastResult.winner?.username ?? "A duelist"} won the last match${
          lastResult.turns ? ` in ${lastResult.turns} turns` : ""
        }.`
      : lastResult.winnerTeam !== undefined
        ? `Team ${lastResult.winnerTeam === 0 ? "A" : "B"} won the last match${
            lastResult.turns ? ` in ${lastResult.turns} turns` : ""
          }.`
        : null
    : null;

  const statusNode = (
    <span className="inline-flex items-center gap-1.5">
      <span
        aria-hidden="true"
        className={`inline-block h-1.5 w-1.5 rounded-full ${
          health
            ? "bg-[#38d5ff]"
            : healthError
              ? "bg-[#b91c24]"
              : "bg-[#e5bd65]"
        }`}
      />
      <span>
        {health
          ? `${health.cards} cards loaded · ${health.rooms} room${
              health.rooms === 1 ? "" : "s"
            } open`
          : healthError
            ? "Game server offline — start duel-masters.exe"
            : "Checking game server…"}
      </span>
    </span>
  );

  const ensureCardsLoaded = async (): Promise<CardInfo[] | null> => {
    if (cards) return cards;
    try {
      const list = await api.cards();
      setCards(list);
      return list;
    } catch (err) {
      setError(errorMessage(err));
      return null;
    }
  };

  const handleSaveDeckCopy = async (name: string, loadedCards: string[], makeActive = false) => {
    if (accountUser) {
      const created = await api.accountCreateDeck({ name, cards: loadedCards, activate: makeActive });
      await syncAccountData(accountUser);
      if (makeActive) saveActiveDeckId(created.deck.id);
      return;
    }
    const nextDeck: Deck = { id: makeId(), name, cards: [...loadedCards] };
    const nextDecks = [...loadDecks(), nextDeck];
    saveDecks(nextDecks);
    if (makeActive) saveActiveDeckId(nextDeck.id);
    setDecks(nextDecks);
    if (makeActive) setActiveDeckId(nextDeck.id);
  };

  const handleMarkLessonComplete = async (lessonId: string) => {
    if (accountUser) {
      try {
        await api.accountTutorialSet(lessonId, true);
      } catch {
        // Fallback local record
      }
    }
    const next = saveGuestTutorialLesson(lessonId, true);
    setTutorialProgress((prev) => ({
      ...prev,
      [lessonId]: {
        lessonId,
        completed: next[lessonId]?.completed ?? true,
        completedAt: next[lessonId]?.completedAt,
      },
    }));
  };

  const handleClearHistory = async () => {
    if (accountUser) {
      await api.accountHistoryClear();
      setHistoryRows([]);
    } else {
      clearGuestHistory();
      setHistoryRows([]);
    }
  };

  const completedTutorialCount = TUTORIAL_LESSONS.filter(
    (l) => tutorialProgress[l.id]?.completed,
  ).length;

  return (
    <main className="dm-home-bg flex min-h-screen flex-col px-4 pt-5 pb-4 text-[#f0f4ff] sm:px-6 sm:pt-7">
      <div className="dm-home-vignette" aria-hidden="true" />

      {/* Subtle floating energy motes */}
      <div className="dm-home-motes" aria-hidden="true">
        {AMBIENT_MOTES.map((mote, idx) => (
          <span
            key={idx}
            className={`dm-home-mote ${mote.gold ? "dm-home-mote-gold" : ""}`}
            style={{
              left: mote.left,
              top: mote.top,
              width: `${mote.size}px`,
              height: `${mote.size}px`,
              animationDelay: mote.delay,
            }}
          />
        ))}
      </div>

      <div className="relative z-10 mx-auto flex w-full max-w-[1040px] flex-1 flex-col">
        <div className="mb-4 flex flex-wrap items-center justify-between gap-2.5 rounded-xl border border-[#1f324a]/90 bg-[#08101e]/80 px-3.5 py-2 shadow-[0_10px_28px_rgba(0,0,0,0.45)] backdrop-blur-md">
          <div className="flex flex-wrap items-center gap-2">
            <span className="inline-flex items-center gap-1.5 rounded-lg border border-[#e5bd65]/40 bg-gradient-to-r from-[#e5bd65]/15 to-[#38d5ff]/10 px-2.5 py-1 text-[11px] font-bold tracking-wide text-[#f4d88c]">
              <span className="h-1.5 w-1.5 rounded-full bg-[#38d5ff] shadow-[0_0_6px_#38d5ff]" />
              {APP_DISPLAY_NAME}
            </span>
            {accountUser ? (
              <span className="inline-flex items-center gap-1.5 rounded-lg border border-emerald-400/35 bg-emerald-950/35 px-2.5 py-1 text-xs text-emerald-200">
                <span className="h-1.5 w-1.5 rounded-full bg-emerald-400" />
                Signed in as <strong>{accountUser.displayName}</strong>
              </span>
            ) : authAvailable ? (
              <span className="inline-flex items-center gap-1.5">
                <button
                  type="button"
                  onClick={() => {
                    playUiClickSound();
                    setAuthMode("login");
                    setShowAuthModal(true);
                  }}
                  className="cursor-pointer rounded-lg border border-[#38d5ff]/45 bg-[#38d5ff]/12 px-2.5 py-1 text-xs font-semibold text-[#7dd3fc] transition hover:border-[#38d5ff] hover:bg-[#38d5ff]/22 hover:text-white"
                >
                  Sign In
                </button>
                <button
                  type="button"
                  onClick={() => {
                    playUiClickSound();
                    setAuthMode("signup");
                    setShowAuthModal(true);
                  }}
                  className="cursor-pointer rounded-lg border border-[#e5bd65]/45 bg-[#e5bd65]/12 px-2.5 py-1 text-xs font-semibold text-[#f4d88c] transition hover:border-[#e5bd65] hover:bg-[#e5bd65]/22 hover:text-white"
                >
                  Create Account
                </button>
              </span>
            ) : (
              <span className="rounded-lg border border-[#24364d] bg-[#0b1322]/75 px-2.5 py-1 text-[11px] text-[#94a3b8]">
                {dbAvailable ? "Guest Mode" : "Guest Mode (Account DB Offline)"}
              </span>
            )}
          </div>

          <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            onClick={toggleSound}
            aria-label={muted ? "Unmute sounds" : "Mute sounds"}
            aria-pressed={muted}
            title={muted ? "Sound off" : "Sound on"}
            className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg border border-[#24364d] bg-[#0b1322]/80 px-2.5 py-1.5 text-xs font-medium text-[#94a3b8] transition hover:border-[#38d5ff]/50 hover:text-[#f0f4ff] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#38d5ff]"
          >
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
              <path d="M11 5 6 9H3v6h3l5 4V5z" />
              {muted ? (
                <path d="m16 9 6 6m0-6-6 6" />
              ) : (
                <>
                  <path d="M15 9a4 4 0 0 1 0 6" />
                  <path d="M18 6a8 8 0 0 1 0 12" />
                </>
              )}
            </svg>
            <span>{muted ? "Muted" : "Sound"}</span>
          </button>
          <button
            type="button"
            onClick={() => {
              playUiClickSound();
              setShowSettings(true);
            }}
            aria-label="Open player settings"
            title="Player settings (Profile, Avatar, Decks, Sound)"
            className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg border border-[#24364d] bg-[#0b1322]/80 px-2.5 py-1.5 text-xs font-medium text-[#cbd5e1] transition hover:border-[#38d5ff]/50 hover:text-[#f0f4ff] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#38d5ff]"
          >
            <AvatarBadge avatarId={avatar} username={nickname || "Duelist"} size={18} />
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9c.26.6.86.99 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/></svg>
            <span>Settings</span>
          </button>
          </div>
        </div>

        {/* Hero with logo centerpiece */}
        <header className="dm-home-enter relative mb-5 text-center sm:mb-6">
          <div className="relative mx-auto inline-flex max-w-full flex-col items-center">
            {/* Subtle arcane ring behind the logo */}
            <svg
              aria-hidden="true"
              viewBox="0 0 400 400"
              className="dm-home-arcane-ring"
              fill="none"
            >
              <circle
                cx="200"
                cy="200"
                r="176"
                stroke="#38d5ff"
                strokeWidth="0.7"
                strokeDasharray="6 10"
              />
              <circle
                cx="200"
                cy="200"
                r="148"
                stroke="#e5bd65"
                strokeWidth="0.6"
                strokeDasharray="2 8"
              />
              <polygon
                points="200,32 346,284 54,284"
                stroke="#00b8f0"
                strokeWidth="0.5"
                opacity="0.65"
              />
              <polygon
                points="200,368 54,116 346,116"
                stroke="#e5bd65"
                strokeWidth="0.5"
                opacity="0.5"
              />
            </svg>

            <div className="dm-home-logo-aura" aria-hidden="true" />

            <img
              src={duelMastersLogo}
              alt="Duel Masters"
              width={2172}
              height={724}
              decoding="async"
              fetchPriority="high"
              className="relative z-10 h-auto w-full max-w-[min(90vw,570px)] select-none object-contain drop-shadow-[0_12px_32px_rgba(0,0,0,0.8)]"
            />
          </div>

          <div className="relative z-10 mt-1 flex items-center justify-center gap-3">
            <span
              aria-hidden="true"
              className="h-px w-8 bg-gradient-to-r from-transparent to-[#e5bd65]/65 sm:w-14"
            />
            <span className="text-[11px] font-semibold uppercase tracking-[0.22em] text-[#e5bd65]">
              1v1 Duel · 2v2 Team Combat
            </span>
            <span
              aria-hidden="true"
              className="h-px w-8 bg-gradient-to-l from-transparent to-[#e5bd65]/65 sm:w-14"
            />
          </div>

          <div className="relative z-10 mt-2 flex items-center justify-center gap-2">
            <span className="h-1.5 w-1.5 rotate-45 rounded-[1px] bg-[#ef4444] shadow-[0_0_8px_#ef4444]" />
            <span className="h-1.5 w-1.5 rotate-45 rounded-[1px] bg-[#38d5ff] shadow-[0_0_8px_#38d5ff]" />
            <span className="h-1.5 w-1.5 rotate-45 rounded-[1px] bg-[#4ade80] shadow-[0_0_8px_#4ade80]" />
            <span className="h-1.5 w-1.5 rotate-45 rounded-[1px] bg-[#facc15] shadow-[0_0_8px_#facc15]" />
            <span className="h-1.5 w-1.5 rotate-45 rounded-[1px] bg-[#a855f7] shadow-[0_0_8px_#a855f7]" />
          </div>

          <p className="relative z-10 mx-auto mt-2.5 max-w-2xl text-sm leading-relaxed text-[#94a3b8]">
            Play Duel Masters {APP_SHORT_VERSION} in your browser. Duel online in 1v1 or 2v2, challenge built-in AI bots, master 12 Academy lessons, or explore 11 pre-made decks.
          </p>

          {/* Organized Hub Quick Actions */}
          <div className="relative z-10 mx-auto mt-4 grid max-w-4xl grid-cols-2 gap-3 text-left sm:grid-cols-4">
            <button
              type="button"
              onClick={() => {
                playUiClickSound();
                setShowPlayVsBot(true);
              }}
              className="dm-hub-card group cursor-pointer p-3.5 hover:border-[#38d5ff]/80"
            >
              <span aria-hidden="true" className="absolute inset-x-4 top-0 h-[2px] rounded-full bg-gradient-to-r from-transparent via-[#38d5ff] to-transparent opacity-70" />
              <div className="flex items-center justify-between">
                <span className="text-[10px] font-bold uppercase tracking-[0.14em] text-[#38d5ff]">
                  Solo & Bots
                </span>
                <span className="flex h-6 w-6 items-center justify-center rounded-md border border-[#38d5ff]/35 bg-[#38d5ff]/12 text-[#38d5ff]">
                  <svg viewBox="0 0 24 24" className="h-3.5 w-3.5" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                    <rect x="4" y="8" width="16" height="12" rx="3" />
                    <path d="M12 4v4M9 13h.01M15 13h.01M9 17h6" />
                  </svg>
                </span>
              </div>
              <div className="mt-1.5 text-sm font-bold text-white transition group-hover:text-[#7dd3fc]">Play vs Bot</div>
              <div className="text-[11px] text-[#94a3b8]">Beginner & Default AI</div>
            </button>

            <button
              type="button"
              onClick={() => {
                playUiClickSound();
                setShowTutorial(true);
              }}
              className="dm-hub-card group cursor-pointer p-3.5 hover:border-amber-400/80"
            >
              <span aria-hidden="true" className="absolute inset-x-4 top-0 h-[2px] rounded-full bg-gradient-to-r from-transparent via-amber-400 to-transparent opacity-70" />
              <div className="flex items-center justify-between">
                <span className="text-[10px] font-bold uppercase tracking-[0.14em] text-[#e5bd65]">
                  Academy
                </span>
                <span className="rounded-md border border-amber-400/30 bg-amber-400/12 px-1.5 py-0.5 text-[10px] font-bold text-amber-200 tabular-nums">
                  {completedTutorialCount}/{TUTORIAL_LESSONS.length}
                </span>
              </div>
              <div className="mt-1.5 text-sm font-bold text-white transition group-hover:text-[#f4d88c]">Tutorial Mode</div>
              <div className="text-[11px] text-[#94a3b8]">12 interactive lessons</div>
            </button>

            <button
              type="button"
              onClick={async () => {
                playUiClickSound();
                await ensureCardsLoaded();
                setShowPremade(true);
              }}
              className="dm-hub-card group cursor-pointer p-3.5 hover:border-emerald-400/80"
            >
              <span aria-hidden="true" className="absolute inset-x-4 top-0 h-[2px] rounded-full bg-gradient-to-r from-transparent via-emerald-400 to-transparent opacity-70" />
              <div className="flex items-center justify-between">
                <span className="text-[10px] font-bold uppercase tracking-[0.14em] text-emerald-300">
                  Collection
                </span>
                <span className="rounded-md border border-emerald-400/30 bg-emerald-400/12 px-1.5 py-0.5 text-[10px] font-bold text-emerald-200">{templates.length || 11} Decks</span>
              </div>
              <div className="mt-1.5 text-sm font-bold text-white transition group-hover:text-emerald-200">Pre-Made & Builder</div>
              <div className="text-[11px] text-[#94a3b8]">Starter decks & DM1: codes</div>
            </button>

            <button
              type="button"
              onClick={async () => {
                playUiClickSound();
                if (accountUser) {
                  await syncAccountData(accountUser);
                } else {
                  setHistoryRows(loadGuestHistory());
                  setStatsRows(loadGuestStats());
                }
                setShowHistory(true);
              }}
              className="dm-hub-card group cursor-pointer p-3.5 hover:border-purple-400/80"
            >
              <span aria-hidden="true" className="absolute inset-x-4 top-0 h-[2px] rounded-full bg-gradient-to-r from-transparent via-purple-400 to-transparent opacity-70" />
              <div className="flex items-center justify-between">
                <span className="text-[10px] font-bold uppercase tracking-[0.14em] text-purple-300">
                  Player Record
                </span>
                <span className="rounded-md border border-purple-400/30 bg-purple-400/12 px-1.5 py-0.5 text-[10px] font-bold text-purple-200 tabular-nums">{historyRows.length}/10</span>
              </div>
              <div className="mt-1.5 text-sm font-bold text-white transition group-hover:text-purple-200">Match History & Stats</div>
              <div className="text-[11px] text-[#94a3b8]">PvP & Bot win rates</div>
            </button>
          </div>
        </header>

        {resultText && (
          <div className="dm-home-enter mb-5 flex items-center justify-center gap-2 rounded-lg border border-[#e5bd65]/35 bg-[#e5bd65]/10 px-4 py-2.5 text-center text-sm text-[#f7e2a8]">
            <span aria-hidden="true" className="text-[#e5bd65]">
              ★
            </span>
            <span>{resultText}</span>
          </div>
        )}

        {/* Create / Join panels */}
        <div className="dm-home-enter dm-home-enter-delay-1 grid gap-4 md:grid-cols-2">
          <section className="dm-home-panel flex flex-col p-5 sm:p-6">
            <div className="flex items-center justify-between gap-2">
              <h2 className="dm-font-display text-lg font-bold tracking-wide text-[#f0f4ff]">
                Create a Room
              </h2>
              <span className="text-[10px] font-semibold uppercase tracking-[0.16em] text-[#e5bd65]">
                Host Match
              </span>
            </div>
            <p className="mt-1 text-sm text-[#94a3b8]">
              {mode === "1v1"
                ? "Host a head-to-head duel and share the invite link."
                : "Host a four-player team battle and share the invite link."}
            </p>

            <div className="mt-4">
              <span className="block text-[11px] font-semibold uppercase tracking-[0.14em] text-[#94a3b8]">
                Match Mode
              </span>
              <div
                role="group"
                aria-label="Match mode"
                className="mt-1.5 grid grid-cols-2 gap-2.5"
              >
                {([
                  ["1v1", "1v1 Duel", "2 players · Head-to-head"],
                  ["2v2", "2v2 Team", "4 players · Two teams"],
                ] as const).map(([value, label, subtitle]) => {
                  const active = mode === value;
                  return (
                    <button
                      key={value}
                      type="button"
                      aria-pressed={active}
                      onClick={() => {
                        playUiClickSound();
                        setMode(value);
                      }}
                      className={`dm-home-mode-btn cursor-pointer border px-3 py-2.5 text-left focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#38d5ff] ${
                        active
                          ? "border-[#00b8f0] bg-[#00b8f0]/14 text-[#f0f4ff] shadow-[inset_0_1px_0_rgba(56,213,255,0.28),0_0_16px_rgba(0,184,240,0.16)]"
                          : "border-[#24364d] bg-[#060910]/70 text-[#94a3b8] hover:border-[#38d5ff]/40 hover:text-[#f0f4ff]"
                      }`}
                    >
                      <div className="flex items-center justify-between gap-2">
                        <span className="text-sm font-bold tracking-tight">
                          {label}
                        </span>
                        <span
                          aria-hidden="true"
                          className={`h-2 w-2 shrink-0 rounded-full transition-colors ${
                            active
                              ? "bg-[#38d5ff] shadow-[0_0_8px_#38d5ff]"
                              : "bg-[#24364d]"
                          }`}
                        />
                      </div>
                      <div className="mt-0.5 text-[11px] opacity-80">
                        {subtitle}
                      </div>
                    </button>
                  );
                })}
              </div>
            </div>

            <fieldset className="mt-4">
              <legend className="block text-[11px] font-semibold uppercase tracking-[0.14em] text-[#94a3b8]">
                Room Visibility
              </legend>
              <div className="mt-1.5 grid grid-cols-2 gap-2.5">
                {([
                  [true, "visibility-public", "Public", "Listed · Visible in lobby"],
                  [false, "visibility-private", "Private", "Unlisted · Link or code only"],
                ] as const).map(([value, inputId, label, subtitle]) => {
                  const active = isPublic === value;
                  return (
                    <div
                      key={label}
                      className={`dm-home-mode-btn relative border px-3 py-2.5 text-left focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-[#38d5ff] ${
                        active
                          ? "border-[#00b8f0] bg-[#00b8f0]/14 text-[#f0f4ff] shadow-[inset_0_1px_0_rgba(56,213,255,0.28),0_0_16px_rgba(0,184,240,0.16)]"
                          : "border-[#24364d] bg-[#060910]/70 text-[#94a3b8] hover:border-[#38d5ff]/40 hover:text-[#f0f4ff]"
                      }`}
                    >
                      <input
                        id={inputId}
                        type="radio"
                        name="visibility"
                        checked={active}
                        onChange={() => {
                          playUiClickSound();
                          setIsPublic(value);
                        }}
                        className="sr-only"
                      />
                      <div className="flex items-center justify-between gap-2">
                        <label
                          htmlFor={inputId}
                          className="cursor-pointer text-sm font-bold tracking-tight after:absolute after:inset-0"
                        >
                          {label}
                        </label>
                        <span
                          aria-hidden="true"
                          className={`h-2 w-2 shrink-0 rounded-full transition-colors ${
                            active
                              ? "bg-[#38d5ff] shadow-[0_0_8px_#38d5ff]"
                              : "bg-[#24364d]"
                          }`}
                        />
                      </div>
                      <div className="mt-0.5 text-[11px] opacity-80">
                        {subtitle}
                      </div>
                    </div>
                  );
                })}
              </div>
            </fieldset>

            <div className="mt-4">
              <div className="block text-[11px] font-semibold uppercase tracking-[0.14em] text-[#94a3b8]">
                Turn Timer
              </div>
              <div className="mt-1.5 grid grid-cols-2 gap-2 sm:grid-cols-4">
                {TURN_TIMER_OPTIONS.map((opt) => {
                  const active = turnTimer === opt.id;
                  return (
                    <button
                      key={opt.id}
                      type="button"
                      onClick={() => {
                        playUiClickSound();
                        setTurnTimer(opt.id);
                      }}
                      aria-pressed={active}
                      className={`dm-home-mode-btn cursor-pointer border px-2.5 py-2 text-left ${
                        active
                          ? "border-[#00b8f0] bg-[#00b8f0]/14 text-[#f0f4ff] shadow-[inset_0_1px_0_rgba(56,213,255,0.28)]"
                          : "border-[#24364d] bg-[#060910]/70 text-[#94a3b8] hover:border-[#38d5ff]/40 hover:text-[#f0f4ff]"
                      }`}
                    >
                      <div className="text-xs font-bold">{opt.label}</div>
                      <div className="text-[10px] opacity-80">{opt.durationLabel}</div>
                    </button>
                  );
                })}
              </div>
            </div>

            <div className="mt-3 flex flex-wrap gap-x-4 gap-y-2 text-xs text-[#cbd5e1]">
              <label className="inline-flex cursor-pointer items-center gap-2">
                <input
                  type="checkbox"
                  checked={allowSpectators}
                  onChange={(e) => {
                    playUiClickSound();
                    setAllowSpectators(e.target.checked);
                  }}
                  className="accent-[#38d5ff]"
                />
                <span>Allow spectators</span>
              </label>
              {allowSpectators && (
                <label className="inline-flex cursor-pointer items-center gap-2">
                  <input
                    type="checkbox"
                    checked={spectatorRevealHands}
                    onChange={(e) => {
                      playUiClickSound();
                      setSpectatorRevealHands(e.target.checked);
                    }}
                    className="accent-[#38d5ff]"
                  />
                  <span>Spectators see hands</span>
                </label>
              )}
            </div>

            <label
              className="mt-4 block text-[11px] font-semibold uppercase tracking-[0.14em] text-[#94a3b8]"
              htmlFor="nickname"
            >
              Player Name
            </label>
            <div className="mt-1.5 flex items-center gap-2.5">
              <button
                type="button"
                onClick={() => {
                  playUiClickSound();
                  setShowSettings(true);
                }}
                title="Change avatar & profile settings"
                className="shrink-0 cursor-pointer rounded-full focus-visible:outline-2 focus-visible:outline-[#38d5ff]"
              >
                <AvatarBadge avatarId={avatar} username={nickname || "Duelist"} size={38} ring />
              </button>
              <input
                id="nickname"
                value={nickname}
                onChange={(event) => {
                  const value = event.target.value;
                  setNickname(value);
                  saveNickname(value.trim());
                  if (!value.trim() || ["server", "spectator"].includes(value.trim().toLowerCase())) {
                    setPublicRooms([]);
                    setRoomsStatus("loading");
                  }
                }}
                maxLength={24}
                placeholder="e.g. Shobu"
                autoComplete="nickname"
                className="dm-home-input min-w-0 flex-1 px-3.5 py-2.5 text-sm"
              />
            </div>

            <button
              type="button"
              onClick={createRoom}
              disabled={busy}
              className="dm-home-btn-primary mt-4 w-full cursor-pointer px-4 py-2.5 text-sm font-bold tracking-wide focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#38d5ff] disabled:cursor-not-allowed disabled:opacity-50"
            >
              {busy ? "Creating room…" : `Create ${mode} Room`}
            </button>

            <p className="mt-auto pt-3 text-xs text-[#64748b]">
              Your saved deck attaches automatically if you have one.
            </p>
          </section>

          <section className="dm-home-panel flex flex-col p-5 sm:p-6">
            <div className="flex items-center justify-between gap-2">
              <h2 className="dm-font-display text-lg font-bold tracking-wide text-[#f0f4ff]">
                Join a Room
              </h2>
              <span className="text-[10px] font-semibold uppercase tracking-[0.16em] text-[#38d5ff]">
                Enter Arena
              </span>
            </div>
            <p className="mt-1 text-sm text-[#94a3b8]">
              Paste an invite link or room code from your host to claim an open seat.
            </p>

            <form onSubmit={joinRoom} className="mt-4 flex flex-1 flex-col">
              <label
                className="block text-[11px] font-semibold uppercase tracking-[0.14em] text-[#94a3b8]"
                htmlFor="join-code"
              >
                Invite Link or Room Code
              </label>
              <input
                id="join-code"
                value={joinCode}
                onChange={(event) => setJoinCode(event.target.value)}
                placeholder="https://…/room/AbC123 or AbC123"
                className="dm-home-input mt-1.5 w-full px-3.5 py-2.5 text-sm"
              />
              <p className="mt-2.5 text-xs text-[#94a3b8]/85">
                Your player name carries over automatically when joining.
              </p>

              <button
                type="submit"
                className="dm-home-btn-secondary mt-auto w-full cursor-pointer px-4 py-2.5 text-sm font-semibold tracking-wide focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#38d5ff]"
              >
                Open Room
              </button>
            </form>
          </section>
        </div>

        {error && (
          <div
            role="alert"
            className="mt-4 rounded-lg border border-[#b91c24]/60 bg-[#b91c24]/15 px-4 py-3 text-sm text-red-200"
          >
            {error}
          </div>
        )}

        <section aria-labelledby="public-rooms-heading" className="dm-home-panel dm-public-directory mt-4 p-5 sm:p-6">
          <div className="dm-public-heading">
            <div>
              <h2 id="public-rooms-heading" className="dm-font-display text-lg font-bold tracking-wide text-[#f0f4ff]">
                Public Rooms
              </h2>
              <p className="mt-0.5 text-sm text-[#94a3b8]">
                Open matches on this server. Refreshes automatically.
              </p>
            </div>
            {nameEntered && (
              <button
                type="button"
                className="dm-home-btn-secondary cursor-pointer px-3 py-1.5 text-xs font-semibold"
                onClick={() => {
                  playUiClickSound();
                  setRoomsStatus("loading");
                  setRefreshKey((n) => n + 1);
                }}
              >
                Refresh
              </button>
            )}
          </div>
          {!nameEntered ? <p className="dm-public-empty">Enter your player name above to browse public rooms.</p> : <>
            {roomsStatus === "loading" && <p role="status" className="dm-public-empty">Loading public rooms…</p>}
            {roomsStatus === "error" && <p role="status" className="dm-public-empty">Could not refresh public rooms. Retrying automatically.</p>}
            {roomsStatus === "ready" && <div className="dm-public-groups">
              {(["1v1", "2v2"] as const).map((format) => {
                const rooms = publicRooms.filter((room) => room.mode === format);
                return <div key={format} className="dm-public-group">
                  <h3 className="dm-public-format">{format} <span>{format === "1v1" ? "Solo duel" : "Team battle"}</span></h3>
                  {rooms.length === 0 ? <p className="dm-public-empty">No open {format} rooms.</p> : <ul className="dm-public-list">
                    {rooms.map((room) => <li key={room.id} className="dm-public-room">
                      <div className="flex min-w-0 items-center gap-2.5">
                        <AvatarBadge avatarId={room.hostAvatar} username={room.name} size={30} />
                        <div className="dm-public-room-details">
                          <strong>{room.name}</strong>
                          <span>
                            {room.humanCount !== undefined && (room.botCount ?? 0) > 0
                              ? `${room.humanCount} human + ${room.botCount} bot`
                              : `${room.playerCount}/${room.maxPlayers} players`}{" "}
                            · {formatTurnTimerShort(room.turnTimer, room.turnDurationSeconds)}
                            {room.allowSpectators ? ` · ${room.spectatorCount}/${room.maxSpectators} spec` : ""}
                            {room.botDifficulties?.length ? ` · AI: ${room.botDifficulties.join("/")}` : ""}
                          </span>
                        </div>
                      </div>
                      <button type="button" className="dm-home-btn-secondary cursor-pointer px-3 py-1.5 text-xs font-semibold" onClick={() => openPublicRoom(room.id)} aria-label={`Open ${room.name}`}>Join</button>
                    </li>)}
                  </ul>}
                </div>;
              })}
            </div>}
          </>}
        </section>

        {/* Instructional steps */}
        <section
          aria-label="How to play"
          className="dm-home-enter dm-home-enter-delay-2 mt-4 grid gap-3 sm:grid-cols-3"
        >
          {[
            {
              step: "01",
              title: "Create",
              description: "Choose a mode and visibility, then share the invite link.",
              icon: (
                <svg
                  aria-hidden="true"
                  viewBox="0 0 24 24"
                  fill="none"
                  stroke="currentColor"
                  strokeWidth="1.75"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  className="h-4 w-4"
                >
                  <path d="M12 3 4 7.5v9L12 21l8-4.5v-9L12 3Z" />
                  <path d="M12 12 20 7.5" />
                  <path d="M12 12v9" />
                  <path d="M12 12 4 7.5" />
                </svg>
              ),
            },
            {
              step: "02",
              title: "Build",
              description: "Each player crafts a deck of exactly 40 cards.",
              icon: (
                <svg
                  aria-hidden="true"
                  viewBox="0 0 24 24"
                  fill="none"
                  stroke="currentColor"
                  strokeWidth="1.75"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  className="h-4 w-4"
                >
                  <rect x="6" y="3" width="12" height="16" rx="2" />
                  <path d="M4 7v12a2 2 0 0 0 2 2h10" />
                  <path d="M10 9h4" />
                  <path d="M12 7v4" />
                </svg>
              ),
            },
            {
              step: "03",
              title: "Duel",
              description: "The host launches the match when all seats are ready.",
              icon: (
                <svg
                  aria-hidden="true"
                  viewBox="0 0 24 24"
                  fill="none"
                  stroke="currentColor"
                  strokeWidth="1.75"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  className="h-4 w-4"
                >
                  <path d="M14.5 17.5 3 6V3h3l11.5 11.5" />
                  <path d="M13 19l6-6" />
                  <path d="M16 16l4 4" />
                  <path d="M19 21l2-2" />
                  <path d="M9.5 17.5 21 6V3h-3L6.5 14.5" />
                  <path d="M11 19l-6-6" />
                  <path d="M8 16l-4 4" />
                  <path d="M5 21l-2-2" />
                </svg>
              ),
            },
          ].map(({ step, title, description, icon }) => (
            <div key={step} className="dm-home-step-card p-4">
              <div className="flex items-center justify-between gap-2">
                <div className="flex items-center gap-2.5">
                  <span className="flex h-7 w-7 items-center justify-center rounded-md border border-[#00b8f0]/35 bg-[#00b8f0]/12 text-[#38d5ff]">
                    {icon}
                  </span>
                  <h3 className="dm-font-display text-sm font-bold tracking-wider text-[#f0f4ff]">
                    {title}
                  </h3>
                </div>
                <span className="text-[11px] font-bold tracking-[0.16em] text-[#e5bd65]/80">
                  {step}
                </span>
              </div>
              <p className="mt-2 text-xs leading-relaxed text-[#94a3b8]">
                {description}
              </p>
            </div>
          ))}
        </section>

        <Footer statusText={statusNode} className="dm-home-enter dm-home-enter-delay-3 mt-6" />
      </div>

      <SettingsModal
        visible={showSettings}
        onClose={() => setShowSettings(false)}
        accountUser={accountUser}
        onAccountChanged={syncAccountData}
        onOpenAuth={() => {
          setAuthMode("login");
          setShowAuthModal(true);
        }}
        onApply={({ username: nextName, avatar: nextAvatar }) => {
          setNickname(nextName);
          setAvatar(nextAvatar);
        }}
        onSoundChange={setMuted}
      />

      {showAuthModal && (
        <AuthModal
          initialMode={authMode}
          onClose={() => setShowAuthModal(false)}
          onAuthenticated={syncAccountData}
        />
      )}

      {showPlayVsBot && (
        <PlayVsBotModal
          username={nickname}
          avatar={avatar}
          decks={decks}
          activeDeckId={activeDeckId}
          templates={templates}
          onClose={() => setShowPlayVsBot(false)}
          onCreatedRoom={(roomId) => {
            setShowPlayVsBot(false);
            onOpenRoom(roomId);
          }}
        />
      )}

      {showPremade && (
        <PreMadeDecksModal
          templates={templates}
          cardMap={new Map((cards ?? []).map((c) => [c.uid, c]))}
          onClose={() => setShowPremade(false)}
          onSaveCopy={handleSaveDeckCopy}
          onUseInBuilder={async (name, loadedCards) => {
            const nextDeck: Deck = { id: makeId(), name, cards: [...loadedCards] };
            const updated = [...loadDecks(), nextDeck];
            saveDecks(updated);
            saveActiveDeckId(nextDeck.id);
            setDecks(updated);
            setActiveDeckId(nextDeck.id);
            await ensureCardsLoaded();
            setShowPremade(false);
            setShowBuilder(true);
          }}
        />
      )}

      {showBuilder && cards && (
        <DeckBuilder
          cards={cards}
          templates={templates}
          initialDeck={
            decks.find((d) => d.id === activeDeckId)?.cards ??
            templates[0]?.cards ??
            []
          }
          onSave={async (savedCards, name) => {
            if (accountUser) {
              await handleSaveDeckCopy(name || "Saved Deck", savedCards, true);
            } else {
              setDecks(loadDecks());
              setActiveDeckId(loadActiveDeckId());
            }
            setShowBuilder(false);
          }}
          onClose={() => setShowBuilder(false)}
        />
      )}

      {showHistory && (
        <MatchHistoryModal
          history={historyRows}
          stats={statsRows}
          isAccount={Boolean(accountUser)}
          onClearHistory={handleClearHistory}
          onClose={() => setShowHistory(false)}
        />
      )}

      {showTutorial && (
        <Tutorial
          username={nickname || "Duelist"}
          avatar={avatar}
          progress={tutorialProgress}
          onMarkLessonComplete={handleMarkLessonComplete}
          onClose={() => setShowTutorial(false)}
        />
      )}
    </main>
  );
}
