import {
  type FormEvent,
  useCallback,
  useEffect,
  useRef,
  useState,
} from "react";
import {
  AvatarBadge,
  getBattleAudio,
  isBattleAudioMuted,
  playBotAddSound,
  playBotRemoveSound,
  playBotStartSound,
  playUiClickSound,
  setBattleAudioMuted,
} from "../../../packages/duel-interface";
import { api, errorMessage } from "../api";
import {
  clearSession,
  loadAvatar,
  loadNickname,
  loadPrimaryDeck,
  loadSession,
  roomShareUrl,
  saveAvatar,
  saveNickname,
  saveSession,
  type StoredSession,
} from "../storage";
import {
  formatTurnTimerShort,
  TURN_TIMER_OPTIONS,
  type CardInfo,
  type PremadeDeckTemplate,
  type RoomSeat,
  type RoomView,
  type TurnTimerPreset,
} from "../types";
import { DeckBuilder } from "./DeckBuilder";
import { Footer } from "./Footer";
import { Game } from "./Game";
import { SettingsModal } from "./SettingsModal";

interface RoomProps {
  roomId: string;
  onHome: () => void;
}

function SeatCard({
  seat,
  canTakeOpenSeat,
  canRequestSwap,
  hasPendingSwap,
  isHost,
  roomStarted,
  maxPlayers,
  templates,
  onTakeSeat,
  onRequestSwap,
  onAddBot,
  onUpdateBot,
  onMoveBot,
  onRemoveBot,
  onKickSeat,
}: {
  seat: RoomSeat;
  canTakeOpenSeat: boolean;
  canRequestSwap: boolean;
  hasPendingSwap: boolean;
  isHost?: boolean;
  roomStarted?: boolean;
  maxPlayers?: number;
  templates?: PremadeDeckTemplate[];
  onTakeSeat: (seatNumber: number) => void;
  onRequestSwap: (seatNumber: number) => void;
  onAddBot?: (seatNumber: number, difficulty: "beginner" | "default") => void;
  onUpdateBot?: (seatNumber: number, body: { difficulty?: string; deckId?: string }) => void;
  onMoveBot?: (fromSeat: number, toSeat: number) => void;
  onRemoveBot?: (seatNumber: number) => void;
  onKickSeat?: (seatNumber: number, username?: string) => void;
}) {
  return (
    <div
      className={`rounded-lg border px-3 py-2.5 transition-colors ${
        seat.isYou
          ? "border-[#00b8f0]/60 bg-[#00b8f0]/10"
          : seat.isBot
            ? "border-sky-400/35 bg-sky-950/20"
            : seat.occupied
              ? "border-[#24364d] bg-[#0b1322]/80"
              : "border-dashed border-[#24364d]/75 bg-[#060910]/40"
      }`}
    >
      <div className="flex items-center gap-2">
        <span className="flex size-6 shrink-0 items-center justify-center rounded-full border border-[#24364d] bg-[#060910]/80 text-[11px] font-bold text-[#cbd5e1]">
          {seat.seat}
        </span>
        {seat.occupied && (
          <AvatarBadge
            avatarId={seat.isBot ? "duel-bot" : seat.avatar}
            username={seat.username}
            size={24}
          />
        )}
        <span
          className={`min-w-0 flex-1 truncate text-sm font-semibold ${
            seat.occupied ? "text-[#f0f4ff]" : "text-[#64748b]"
          }`}
        >
          {seat.occupied ? seat.username : "Open seat"}
        </span>
        {seat.isBot && (
          <span className="rounded-full border border-sky-400/40 bg-sky-500/15 px-2 py-0.5 text-[10px] font-semibold uppercase tracking-wide text-sky-200">
            {seat.botDifficulty === "beginner" ? "Bot · Beginner" : "Bot · AI"}
          </span>
        )}
        {seat.isHost && (
          <span className="rounded-full border border-[#e5bd65]/35 bg-[#e5bd65]/12 px-2 py-0.5 text-[10px] font-semibold uppercase tracking-wide text-[#e5bd65]">
            Host
          </span>
        )}
        {seat.isYou && (
          <span className="rounded-full border border-[#38d5ff]/35 bg-[#38d5ff]/15 px-2 py-0.5 text-[10px] font-semibold uppercase tracking-wide text-[#38d5ff]">
            You
          </span>
        )}
      </div>

      <div className="mt-1.5 flex flex-wrap items-center justify-between gap-2 pl-8 text-[11px]">
        <div>
          {!seat.occupied ? (
            <span className="text-[#64748b]">Waiting for a player</span>
          ) : seat.ready ? (
            <span className="text-emerald-300">
              ● Ready{seat.deckName ? ` · ${seat.deckName}` : ""}
            </span>
          ) : (
            <span className="text-[#e5bd65]">● Not ready / Deck</span>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          {!seat.occupied && isHost && !roomStarted && onAddBot && (
            <>
              <button
                type="button"
                onClick={() => onAddBot(seat.seat, "beginner")}
                className="cursor-pointer rounded border border-sky-400/40 bg-sky-500/15 px-2 py-0.5 text-[10px] font-semibold text-sky-200 hover:bg-sky-500/25"
              >
                + Beginner Bot
              </button>
              <button
                type="button"
                onClick={() => onAddBot(seat.seat, "default")}
                className="cursor-pointer rounded border border-indigo-400/40 bg-indigo-500/15 px-2 py-0.5 text-[10px] font-semibold text-indigo-200 hover:bg-indigo-500/25"
              >
                + AI Bot
              </button>
            </>
          )}

          {!seat.occupied && canTakeOpenSeat && (
            <button
              type="button"
              onClick={() => onTakeSeat(seat.seat)}
              className="cursor-pointer rounded border border-[#38d5ff]/45 bg-[#00b8f0]/15 px-2 py-0.5 text-[10px] font-bold text-[#7dd3fc] hover:bg-[#00b8f0]/25"
            >
              Take Seat
            </button>
          )}

          {seat.occupied && !seat.isYou && !seat.isBot && canRequestSwap && (
            <button
              type="button"
              disabled={hasPendingSwap}
              onClick={() => onRequestSwap(seat.seat)}
              className="cursor-pointer rounded border border-[#24364d] bg-[#101b2d] px-2 py-0.5 text-[10px] font-semibold text-[#cbd5e1] hover:border-[#38d5ff]/50 disabled:cursor-not-allowed disabled:opacity-45"
            >
              Swap
            </button>
          )}

          {seat.occupied && !seat.isYou && !seat.isBot && isHost && !roomStarted && onKickSeat && (
            <button
              type="button"
              onClick={() => onKickSeat(seat.seat, seat.username)}
              className="cursor-pointer rounded border border-red-400/40 bg-red-950/35 px-2 py-0.5 text-[10px] font-semibold text-red-200 hover:bg-red-900/50"
            >
              Kick
            </button>
          )}
        </div>
      </div>

      {seat.occupied && seat.isBot && isHost && !roomStarted && (
        <div className="mt-2 flex flex-wrap items-center gap-1.5 border-t border-sky-400/15 pt-2 pl-8 text-[10px]">
          <select
            aria-label={`Bot difficulty for seat ${seat.seat}`}
            value={seat.botDifficulty ?? "default"}
            onChange={(e) => onUpdateBot?.(seat.seat, { difficulty: e.target.value })}
            className="rounded border border-[#24364d] bg-[#060910] px-1.5 py-0.5 text-[#cbd5e1]"
          >
            <option value="beginner">Beginner AI</option>
            <option value="default">Default AI</option>
          </select>
          {templates && templates.length > 0 && (
            <select
              aria-label={`Bot deck for seat ${seat.seat}`}
              value={seat.botDeckId ?? "random"}
              onChange={(e) => onUpdateBot?.(seat.seat, { deckId: e.target.value })}
              className="max-w-[140px] truncate rounded border border-[#24364d] bg-[#060910] px-1.5 py-0.5 text-[#cbd5e1]"
            >
              <option value="random">Random Deck</option>
              {templates.map((t) => (
                <option key={t.id} value={t.id}>
                  {t.name}
                </option>
              ))}
            </select>
          )}
          {(maxPlayers ?? 2) > 2 && onMoveBot && (
            <select
              aria-label={`Move bot from seat ${seat.seat}`}
              value={seat.seat}
              onChange={(e) => {
                const nextSeat = Number(e.target.value);
                if (nextSeat !== seat.seat) onMoveBot(seat.seat, nextSeat);
              }}
              className="rounded border border-[#24364d] bg-[#060910] px-1.5 py-0.5 text-[#cbd5e1]"
            >
              {[1, 2, 3, 4].slice(0, maxPlayers ?? 4).map((n) => (
                <option key={n} value={n}>
                  Seat {n}
                </option>
              ))}
            </select>
          )}
          {onRemoveBot && (
            <button
              type="button"
              onClick={() => onRemoveBot(seat.seat)}
              className="ml-auto cursor-pointer rounded border border-red-400/40 bg-red-950/30 px-2 py-0.5 font-semibold text-red-200 hover:bg-red-900/50"
            >
              Remove
            </button>
          )}
        </div>
      )}
    </div>
  );
}

function TeamSeatGrid({
  room,
  isMember,
  templates,
  onTakeSeat,
  onRequestSwap,
  onAddBot,
  onUpdateBot,
  onMoveBot,
  onRemoveBot,
  onKickSeat,
}: {
  room: RoomView;
  isMember: boolean;
  templates?: PremadeDeckTemplate[];
  onTakeSeat: (seatNumber: number) => void;
  onRequestSwap: (seatNumber: number) => void;
  onAddBot?: (seatNumber: number, difficulty: "beginner" | "default") => void;
  onUpdateBot?: (seatNumber: number, body: { difficulty?: string; deckId?: string }) => void;
  onMoveBot?: (fromSeat: number, toSeat: number) => void;
  onRemoveBot?: (seatNumber: number) => void;
  onKickSeat?: (seatNumber: number, username?: string) => void;
}) {
  const hasPendingSwap = Boolean(room.pendingSwap);
  const maxPlayers = room.maxPlayers || (room.mode === "1v1" ? 2 : 4);
  if (room.mode === "1v1") {
    return (
      <div className="grid gap-3 sm:grid-cols-2">
        {room.seats.map((seat, idx) => (
          <section
            key={seat.seat}
            className={`rounded-lg border p-3 ${
              idx === 0
                ? "border-[#00b8f0]/25 bg-[#060910]/65"
                : "border-[#e5bd65]/25 bg-[#060910]/65"
            }`}
          >
            <h3
              className={`mb-2 text-[11px] font-bold uppercase tracking-[0.16em] ${
                idx === 0 ? "text-[#38d5ff]" : "text-[#e5bd65]"
              }`}
            >
              {idx === 0 ? "Player 1" : "Player 2"}
            </h3>
            <SeatCard
              seat={seat}
              canTakeOpenSeat={isMember}
              canRequestSwap={isMember}
              hasPendingSwap={hasPendingSwap}
              isHost={room.isHost}
              roomStarted={room.started}
              maxPlayers={maxPlayers}
              templates={templates}
              onTakeSeat={onTakeSeat}
              onRequestSwap={onRequestSwap}
              onAddBot={onAddBot}
              onUpdateBot={onUpdateBot}
              onMoveBot={onMoveBot}
              onRemoveBot={onRemoveBot}
              onKickSeat={onKickSeat}
            />
          </section>
        ))}
      </div>
    );
  }

  return (
    <div className="grid gap-3 sm:grid-cols-2">
      {[0, 1].map((team) => (
        <section
          key={team}
          className={`rounded-lg border p-3 ${
            team === 0
              ? "border-[#00b8f0]/25 bg-[#060910]/65"
              : "border-[#e5bd65]/25 bg-[#060910]/65"
          }`}
        >
          <h3
            className={`mb-2 text-[11px] font-bold uppercase tracking-[0.16em] ${
              team === 0 ? "text-[#38d5ff]" : "text-[#e5bd65]"
            }`}
          >
            Team {team === 0 ? "A" : "B"}
          </h3>
          <div className="space-y-2">
            {room.seats
              .filter((seat) => seat.team === team)
              .map((seat) => (
                <SeatCard
                  key={seat.seat}
                  seat={seat}
                  canTakeOpenSeat={isMember}
                  canRequestSwap={isMember}
                  hasPendingSwap={hasPendingSwap}
                  isHost={room.isHost}
                  roomStarted={room.started}
                  maxPlayers={maxPlayers}
                  templates={templates}
                  onTakeSeat={onTakeSeat}
                  onRequestSwap={onRequestSwap}
                  onAddBot={onAddBot}
                  onUpdateBot={onUpdateBot}
                  onMoveBot={onMoveBot}
                  onRemoveBot={onRemoveBot}
                  onKickSeat={onKickSeat}
                />
              ))}
          </div>
        </section>
      ))}
    </div>
  );
}

function LoadingScreen({ label }: { label: string }) {
  return (
    <main className="dm-home-bg flex min-h-screen items-center justify-center px-4 text-[#f0f4ff]">
      <div className="dm-home-panel px-8 py-7 text-center">
        <div className="dm-font-display text-lg font-bold tracking-wide">
          {label}
        </div>
        <p className="mt-2 text-sm text-[#94a3b8]">This only takes a moment.</p>
      </div>
    </main>
  );
}

export function Room({ roomId, onHome }: RoomProps) {
  const [room, setRoom] = useState<RoomView | null>(null);
  const [session, setSession] = useState<StoredSession | null>(() =>
    loadSession(roomId),
  );
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [pollError, setPollError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [joinName, setJoinName] = useState(() => loadNickname());
  const [avatar, setAvatar] = useState(() => loadAvatar());
  const [cards, setCards] = useState<CardInfo[] | null>(null);
  const [templates, setTemplates] = useState<PremadeDeckTemplate[]>([]);
  const [cardsError, setCardsError] = useState<string | null>(null);
  const [showBuilder, setShowBuilder] = useState(false);
  const [showSettings, setShowSettings] = useState(false);
  const [watching, setWatching] = useState(false);
  const [refreshTick, setRefreshTick] = useState(0);
  const [muted, setMuted] = useState(() => isBattleAudioMuted());
  const roomRef = useRef<RoomView | null>(null);
  const selfJoinedAtRef = useRef<number>(0);

  useEffect(() => {
    roomRef.current = room;
  }, [room]);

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

  const playUiClick = () => {
    playUiClickSound();
  };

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

  useEffect(() => {
    let cancelled = false;
    const token = session?.token;

    const poll = async () => {
      try {
        const next = await api.getRoom(roomId, token);
        if (cancelled) return;
        const previous = roomRef.current;
        if (previous && !next.started) {
          const newlyJoined = next.seats.some((seat) => {
            if (!seat.occupied || seat.isYou) return false;
            const prevSeat = previous.seats.find((s) => s.seat === seat.seat);
            return !prevSeat?.occupied;
          });
          if (newlyJoined && Date.now() - selfJoinedAtRef.current > 1000) {
            getBattleAudio().play("room_join");
          }
        }
        setRoom(next);
        setPollError(null);
        setLoading(false);
        if ((next.expired && next.closedReason) || next.kicked) {
          clearSession(roomId);
          setSession(null);
        } else if (
          token &&
          next.started &&
          next.yourSeat === 0 &&
          !next.isSpectator
        ) {
          clearSession(roomId);
          setSession(null);
        }
      } catch (err) {
        if (cancelled) return;
        setLoading(false);
        if (roomRef.current) {
          setPollError(errorMessage(err));
        } else {
          setError(errorMessage(err));
        }
      }
    };

    void poll();
    const timer = window.setInterval(() => {
      void poll();
    }, 2500);

    return () => {
      cancelled = true;
      window.clearInterval(timer);
    };
  }, [roomId, session?.token, refreshTick]);

  useEffect(() => {
    if (!room || room.started || cards || cardsError) return;
    let cancelled = false;
    api
      .cards()
      .then((next) => {
        if (!cancelled) setCards(next);
      })
      .catch((err) => {
        if (!cancelled) setCardsError(errorMessage(err));
      });
    api
      .deckTemplates()
      .then((list) => {
        if (!cancelled) setTemplates(list);
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [room, cards, cardsError]);

  const joinWithMode = async (asSpectator: boolean) => {
    playUiClick();
    const name = joinName.trim();
    if (!name) {
      setError("Choose a player name first.");
      return;
    }

    const audio = getBattleAudio();
    audio.unlock();
    setBusy(true);
    setError(null);
    try {
      const savedDeck = loadPrimaryDeck();
      const response = await api.joinRoom(
        roomId,
        name,
        savedDeck?.cards,
        avatar,
        asSpectator,
        session?.token,
      );
      selfJoinedAtRef.current = Date.now();
      audio.play("room_join");
      const nextSession = { roomId, token: response.token };
      saveNickname(name);
      saveAvatar(avatar);
      saveSession(nextSession);
      setSession(nextSession);
      setRoom(response.room);
      setNotice(
        asSpectator
          ? "Joined as spectator."
          : savedDeck
            ? "Seated with your active 40-card deck."
            : "Seated! Build or select a 40-card deck to ready up.",
      );
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  const handleJoin = async (event: FormEvent) => {
    event.preventDefault();
    await joinWithMode(false);
  };

  const handleSaveDeck = useCallback(
    async (deck: string[]) => {
      if (!session) throw new Error("Join the room before saving a deck.");
      const updated = await api.updateDeck(roomId, session.token, deck);
      setRoom(updated);
      setNotice("Deck saved and marked ready.");
      setShowBuilder(false);
    },
    [roomId, session],
  );

  const handleToggleReady = async () => {
    if (!session || !room) return;
    playUiClick();
    setBusy(true);
    setError(null);
    try {
      const updated = await api.setReady(roomId, session.token, !room.isReady);
      setRoom(updated);
      setNotice(updated.isReady ? "You are ready." : "Marked not ready.");
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  const handleUpdateSettings = async (
    patch: Parameters<typeof api.updateSettings>[2],
  ) => {
    if (!session) return;
    playUiClick();
    setBusy(true);
    setError(null);
    try {
      const updated = await api.updateSettings(roomId, session.token, patch);
      setRoom(updated);
      setNotice("Room settings updated.");
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  const handleMoveToSpectator = async () => {
    if (!session) return;
    playUiClick();
    setBusy(true);
    setError(null);
    try {
      const updated = await api.moveToSpectator(roomId, session.token);
      setRoom(updated);
      setNotice("Moved to spectator slots.");
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  const handleTakeSeat = async (seatNumber?: number) => {
    if (!session) return;
    playUiClick();
    setBusy(true);
    setError(null);
    try {
      const savedDeck = loadPrimaryDeck();
      const updated = await api.takeSeat(
        roomId,
        session.token,
        seatNumber,
        room?.isSpectator ? savedDeck?.cards : undefined,
      );
      setRoom(updated);
      setNotice(
        seatNumber ? `Moved to Seat ${seatNumber}.` : "Took open player seat.",
      );
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  const handleRequestSwap = async (targetSeat?: number, targetUsername?: string) => {
    if (!session) return;
    playUiClick();
    setBusy(true);
    setError(null);
    try {
      const updated = await api.requestSwap(roomId, session.token, {
        targetSeat,
        targetUsername,
      });
      setRoom(updated);
      setNotice("Swap request sent.");
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  const handleRespondSwap = async (accept: boolean) => {
    if (!session) return;
    playUiClick();
    setBusy(true);
    setError(null);
    try {
      const updated = await api.respondSwap(roomId, session.token, accept);
      setRoom(updated);
      setNotice(accept ? "Seat swap completed." : "Swap request closed.");
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  const handleStart = async () => {
    if (!session) return;
    playBotStartSound();
    setBusy(true);
    setError(null);
    try {
      const updated = await api.startRoom(roomId, session.token);
      setRoom(updated);
      setNotice("Match starting…");
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  const handleAddBot = async (seatNumber: number, difficulty: "beginner" | "default") => {
    if (!session) return;
    playBotAddSound();
    setBusy(true);
    setError(null);
    try {
      const updated = await api.addBot(roomId, session.token, {
        seat: seatNumber,
        difficulty,
        deckId: "random",
      });
      setRoom(updated);
      setNotice(`Added ${difficulty} Duel Bot to seat ${seatNumber}.`);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  const handleUpdateBot = async (
    seatNumber: number,
    body: { difficulty?: string; deckId?: string },
  ) => {
    if (!session) return;
    playUiClick();
    setBusy(true);
    setError(null);
    try {
      const updated = await api.updateBot(roomId, session.token, seatNumber, body);
      setRoom(updated);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  const handleMoveBot = async (fromSeat: number, toSeat: number) => {
    if (!session) return;
    playUiClick();
    setBusy(true);
    setError(null);
    try {
      const updated = await api.moveBot(roomId, session.token, fromSeat, toSeat);
      setRoom(updated);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  const handleRemoveBot = async (seatNumber: number) => {
    if (!session) return;
    playBotRemoveSound();
    setBusy(true);
    setError(null);
    try {
      const updated = await api.removeBot(roomId, session.token, seatNumber);
      setRoom(updated);
      setNotice(`Removed bot from seat ${seatNumber}.`);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  const handleKickMember = async (target: {
    seat?: number;
    username?: string;
    role?: "player" | "spectator";
  }) => {
    if (!session) return;
    const label = target.username ?? `Seat ${target.seat}`;
    if (!window.confirm(`Remove ${label} from this room?`)) return;
    playUiClick();
    setBusy(true);
    setError(null);
    try {
      const updated = await api.kickMember(roomId, session.token, target);
      setRoom(updated);
      setNotice(`${label} was removed from the room.`);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  const handleLeave = async () => {
    playUiClick();
    if (!session) {
      onHome();
      return;
    }
    if (!window.confirm("Leave this room? Your slot will reopen.")) return;
    setBusy(true);
    setError(null);
    try {
      await api.leaveRoom(roomId, session.token);
      clearSession(roomId);
      setSession(null);
      onHome();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  const handleBackToLobby = useCallback(() => {
    setWatching(false);
    setRoom((prev) => (prev ? { ...prev, started: false } : prev));
    setRefreshTick((n) => n + 1);
  }, []);

  const copyInvite = async () => {
    if (!room) return;
    playUiClick();
    try {
      await navigator.clipboard.writeText(roomShareUrl(room.id));
      setNotice("Invite link copied. Send it to your friends.");
    } catch {
      setNotice("Could not copy automatically; select the link below.");
    }
  };

  const handleHome = useCallback(() => {
    playUiClick();
    onHome();
  }, [onHome]);

  if (loading) {
    return <LoadingScreen label="Opening the room…" />;
  }

  if ((error && !room) || !room) {
    return (
      <main className="dm-home-bg flex min-h-screen items-center justify-center px-4 text-[#f0f4ff]">
        <div className="dm-home-panel w-full max-w-md p-6 text-center">
          <h1 className="dm-font-display text-lg font-bold text-[#f0f4ff]">
            Could not open the room
          </h1>
          <p className="mt-2 text-sm text-[#94a3b8]">
            {error ?? "That room does not exist."}
          </p>
          <div className="mt-5 flex flex-wrap justify-center gap-2.5">
            <button
              type="button"
              onClick={() => {
                playUiClick();
                window.location.reload();
              }}
              className="dm-home-btn-primary cursor-pointer px-4 py-2 text-sm font-bold"
            >
              Try again
            </button>
            <button
              type="button"
              onClick={handleHome}
              className="dm-home-btn-secondary cursor-pointer px-4 py-2 text-sm font-semibold"
            >
              Back to home
            </button>
          </div>
        </div>
      </main>
    );
  }

  if (room.expired) {
    return (
      <main className="dm-home-bg flex min-h-screen items-center justify-center px-4 text-[#f0f4ff]">
        <div className="dm-home-panel w-full max-w-md p-6 text-center">
          <h1 className="dm-font-display text-lg font-bold text-[#f0f4ff]">
            {room.closedReason ? "Room Closed" : "This match has ended"}
          </h1>
          <p className="mt-2 text-sm text-[#94a3b8]">
            {room.closedReason ??
              "The room table is no longer available."}
          </p>
          <button
            type="button"
            onClick={handleHome}
            className="dm-home-btn-primary mt-5 cursor-pointer px-4 py-2 text-sm font-bold"
          >
            Back to Home / Directory
          </button>
        </div>
      </main>
    );
  }

  if (room.started) {
    const mode = room.mode ?? "2v2";
    const spectatorBar =
      room.isHost && room.spectators.length > 0 && !watching ? (
        <div className="fixed right-3 bottom-3 z-50 flex flex-wrap items-center gap-1.5 rounded-lg border border-[#24364d] bg-[#0b1322]/90 px-2.5 py-1.5 text-[11px] text-[#cbd5e1] shadow-xl backdrop-blur">
          <span className="font-semibold text-[#e5bd65]">Spectators:</span>
          {room.spectators.map((spec) => (
            <button
              key={spec.username}
              type="button"
              onClick={() =>
                handleKickMember({ role: "spectator", username: spec.username })
              }
              title={`Remove spectator ${spec.username}`}
              className="rounded border border-red-400/35 bg-red-950/30 px-1.5 py-0.5 text-[10px] text-red-200 hover:bg-red-900/50"
            >
              {spec.username} ✕
            </button>
          ))}
        </div>
      ) : null;
    if (session && (room.yourSeat > 0 || room.isSpectator) && !watching) {
      return (
        <>
          <Game
            roomId={room.id}
            roomToken={session.token}
            mode={mode}
            spectator={Boolean(room.isSpectator)}
            onBackToLobby={handleBackToLobby}
            onHome={handleHome}
          />
          {spectatorBar}
        </>
      );
    }

    if (watching) {
      return (
        <Game
          roomId={room.id}
          mode={mode}
          spectator
          onBackToLobby={handleBackToLobby}
          onHome={handleHome}
        />
      );
    }

    return (
      <main className="dm-home-bg flex min-h-screen items-center justify-center px-4 text-[#f0f4ff]">
        <div className="dm-home-panel w-full max-w-md p-6 text-center">
          <div className="mx-auto mb-3 flex size-12 items-center justify-center rounded-full border border-[#38d5ff]/35 bg-[#38d5ff]/12 text-xl text-[#38d5ff]">
            ▶
          </div>
          <h1 className="dm-font-display text-lg font-bold text-[#f0f4ff]">
            Match in progress
          </h1>
          <p className="mt-2 text-sm text-[#94a3b8]">
            {room.name} · {room.playerCount} players are dueling.
          </p>
          <div className="mt-5 flex flex-wrap justify-center gap-2.5">
            {room.allowSpectators ? (
              <button
                type="button"
                onClick={() => {
                  playUiClick();
                  setWatching(true);
                }}
                className="dm-home-btn-primary cursor-pointer px-4 py-2 text-sm font-bold"
              >
                Watch Match
              </button>
            ) : (
              <span className="rounded-lg border border-[#24364d] bg-[#060910]/70 px-3 py-2 text-xs text-[#94a3b8]">
                Spectators disabled by host
              </span>
            )}
            <button
              type="button"
              onClick={handleHome}
              className="dm-home-btn-secondary cursor-pointer px-4 py-2 text-sm font-semibold"
            >
              Back to home
            </button>
          </div>
        </div>
      </main>
    );
  }

  const mode = room.mode ?? "2v2";
  const maxPlayers = room.maxPlayers || (mode === "1v1" ? 2 : 4);
  const isMember = Boolean(session && (room.yourSeat > 0 || room.isSpectator));
  const timerSummary = formatTurnTimerShort(
    room.turnTimer,
    room.turnDurationSeconds,
  );

  if (!isMember) {
    const full = room.playerCount >= maxPlayers;
    const canSpectate =
      room.allowSpectators && room.spectatorCount < room.maxSpectators;
    return (
      <main className="dm-home-bg flex min-h-screen flex-col px-4 pt-6 pb-4 text-[#f0f4ff] sm:pt-10">
        <div className="relative z-10 mx-auto flex w-full max-w-2xl flex-1 flex-col">
          <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
            <button
              type="button"
              onClick={handleHome}
              className="cursor-pointer text-sm text-[#94a3b8] transition hover:text-[#f0f4ff]"
            >
              ← Back home
            </button>
            <div className="flex flex-wrap items-center gap-2">
              <span className="rounded-full border border-[#00b8f0]/35 bg-[#00b8f0]/12 px-2.5 py-0.5 text-[11px] font-bold uppercase tracking-wider text-[#38d5ff]">
                {mode}
              </span>
              <span className="rounded-full border border-[#e5bd65]/35 bg-[#e5bd65]/10 px-2.5 py-0.5 text-[11px] font-semibold text-[#e5bd65]">
                {timerSummary}
              </span>
              <span className="rounded-full border border-[#24364d] bg-[#0b1322]/80 px-3 py-0.5 text-xs text-[#94a3b8]">
                {room.playerCount}/{maxPlayers} players ·{" "}
                {room.public ? "Public" : "Private"}
              </span>
            </div>
          </div>

          <div className="dm-home-panel p-5 sm:p-6">
            <h1 className="dm-font-display text-2xl font-bold tracking-wide text-[#f0f4ff]">
              {room.name}
            </h1>
            <p className="mt-1 text-sm text-[#94a3b8]">
              {full
                ? "Player seats are full — join as a spectator or wait for a seat to open."
                : "Join an open seat or join the spectator gallery."}
            </p>

            <div className="mt-5">
              <TeamSeatGrid
                room={room}
                isMember={false}
                onTakeSeat={() => {}}
                onRequestSwap={() => {}}
              />
            </div>

            {room.spectators.length > 0 && (
              <div className="mt-4 rounded-lg border border-[#24364d] bg-[#060910]/60 p-3">
                <div className="text-[11px] font-semibold uppercase tracking-[0.14em] text-[#94a3b8]">
                  Spectators ({room.spectatorCount}/{room.maxSpectators})
                </div>
                <div className="mt-2 flex flex-wrap gap-2">
                  {room.spectators.map((spec) => (
                    <span
                      key={spec.username}
                      className="inline-flex items-center gap-1.5 rounded-full border border-[#24364d] bg-[#0b1322] px-2.5 py-1 text-xs"
                    >
                      <AvatarBadge
                        avatarId={spec.avatar}
                        username={spec.username}
                        size={18}
                      />
                      <span>{spec.username}</span>
                    </span>
                  ))}
                </div>
              </div>
            )}

            <form onSubmit={handleJoin} className="mt-5">
              <label
                htmlFor="join-name"
                className="block text-[11px] font-semibold uppercase tracking-[0.14em] text-[#94a3b8]"
              >
                Player Name & Avatar
              </label>
              <div className="mt-1.5 flex flex-col gap-2.5 sm:flex-row sm:items-center">
                <button
                  type="button"
                  onClick={() => {
                    playUiClick();
                    setShowSettings(true);
                  }}
                  title="Choose avatar"
                  className="shrink-0 self-start cursor-pointer rounded-full sm:self-auto"
                >
                  <AvatarBadge
                    avatarId={avatar}
                    username={joinName || "Duelist"}
                    size={36}
                    ring
                  />
                </button>
                <input
                  id="join-name"
                  value={joinName}
                  onChange={(event) => setJoinName(event.target.value)}
                  maxLength={24}
                  placeholder="e.g. Shobu"
                  autoComplete="nickname"
                  className="dm-home-input min-w-0 flex-1 px-3.5 py-2.5 text-sm"
                />
                {!full && (
                  <button
                    type="submit"
                    disabled={busy}
                    className="dm-home-btn-primary cursor-pointer px-5 py-2.5 text-sm font-bold disabled:cursor-not-allowed disabled:opacity-50"
                  >
                    {busy ? "Joining…" : "Join Room"}
                  </button>
                )}
                {canSpectate && (
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => joinWithMode(true)}
                    className="dm-home-btn-secondary cursor-pointer px-4 py-2.5 text-sm font-semibold disabled:opacity-50"
                  >
                    Join as Spectator
                  </button>
                )}
              </div>
            </form>

            {(error || pollError) && (
              <div
                role="alert"
                className="mt-4 rounded-lg border border-[#b91c24]/60 bg-[#b91c24]/15 px-4 py-3 text-sm text-red-200"
              >
                {error ?? pollError}
              </div>
            )}

            <div className="mt-5 rounded-lg border border-[#24364d] bg-[#060910]/65 p-3">
              <div className="text-[11px] font-semibold uppercase tracking-[0.14em] text-[#94a3b8]">
                Invite Link
              </div>
              <div className="mt-1.5 flex gap-2">
                <input
                  readOnly
                  value={roomShareUrl(room.id)}
                  onFocus={(event) => event.currentTarget.select()}
                  className="dm-home-input min-w-0 flex-1 px-2.5 py-2 text-xs text-[#cbd5e1]"
                />
                <button
                  type="button"
                  onClick={copyInvite}
                  className="dm-home-btn-secondary cursor-pointer px-3 py-2 text-xs font-semibold"
                >
                  Copy
                </button>
              </div>
            </div>
          </div>
          <Footer className="mt-8" />
        </div>
        <SettingsModal
          visible={showSettings}
          onClose={() => setShowSettings(false)}
          onApply={({ username: nextName, avatar: nextAvatar }) => {
            setJoinName(nextName);
            setAvatar(nextAvatar);
          }}
          onSoundChange={setMuted}
        />
      </main>
    );
  }

  const mySeat = room.seats.find((seat) => seat.isYou);
  const missingPlayers = maxPlayers - room.playerCount;
  const notReadyPlayers = room.seats
    .filter((seat) => seat.occupied && !seat.ready)
    .map((seat) => seat.username ?? "Player");
  const canStart =
    room.isHost &&
    room.playerCount === maxPlayers &&
    (room.humanCount ?? room.playerCount) >= 1 &&
    notReadyPlayers.length === 0;
  const openSeatsExist =
    room.playerCount < maxPlayers ||
    (Boolean(room.allowHumansReplaceBots) && (room.botCount ?? 0) > 0);

  return (
    <main className="dm-home-bg flex min-h-screen flex-col px-3 pt-5 pb-4 text-[#f0f4ff] sm:px-5 sm:pt-7">
      <div className="relative z-10 mx-auto flex w-full max-w-[1060px] flex-1 flex-col">
        <header className="mb-4 flex flex-wrap items-center gap-2">
          <div className="mr-auto min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h1 className="dm-font-display truncate text-xl font-bold tracking-wide text-[#f0f4ff] sm:text-2xl">
                {room.name}
              </h1>
              <span className="rounded-full border border-[#00b8f0]/35 bg-[#00b8f0]/12 px-2 py-0.5 text-[10px] font-bold uppercase tracking-wider text-[#38d5ff]">
                {mode}
              </span>
              <span className="rounded-full border border-[#e5bd65]/35 bg-[#e5bd65]/10 px-2 py-0.5 text-[10px] font-semibold text-[#e5bd65]">
                {timerSummary}
              </span>
              <span className="rounded-full border border-[#24364d] bg-[#0b1322]/80 px-2 py-0.5 text-[10px] font-semibold uppercase tracking-wider text-[#94a3b8]">
                {room.public ? "Public" : "Private"}
              </span>
            </div>
            <p className="mt-0.5 text-xs text-[#94a3b8]">
              {room.playerCount}/{maxPlayers} seats
              {(room.botCount ?? 0) > 0
                ? ` (${room.humanCount ?? 0} human · ${room.botCount} bot)`
                : ""}{" "}
              · {room.spectatorCount}/{room.maxSpectators} spectators ·{" "}
              {room.isHost ? "You are the host" : room.isSpectator ? "Spectating" : "Lobby"}
            </p>
          </div>
          <button
            type="button"
            onClick={toggleSound}
            aria-label={muted ? "Unmute sounds" : "Mute sounds"}
            aria-pressed={muted}
            className="dm-home-btn-secondary cursor-pointer px-3 py-1.5 text-xs font-semibold"
          >
            {muted ? "Sound off" : "Sound on"}
          </button>
          <button
            type="button"
            onClick={() => {
              playUiClick();
              setShowSettings(true);
            }}
            aria-label="Open player settings"
            className="dm-home-btn-secondary inline-flex cursor-pointer items-center gap-1.5 px-3 py-1.5 text-xs font-semibold"
          >
            <AvatarBadge avatarId={avatar} username={joinName} size={16} />
            <span>Settings</span>
          </button>
          <button
            type="button"
            onClick={handleHome}
            className="dm-home-btn-secondary cursor-pointer px-3 py-1.5 text-xs font-semibold"
          >
            Home
          </button>
          <button
            type="button"
            onClick={handleLeave}
            disabled={busy}
            className="cursor-pointer rounded-[7px] border border-[#b91c24]/50 bg-[#b91c24]/12 px-3 py-1.5 text-xs font-semibold text-red-200 transition hover:bg-[#b91c24]/25 disabled:opacity-50"
          >
            Leave room
          </button>
        </header>

        {room.inactivityWarningSeconds && room.inactivityWarningSeconds > 0 ? (
          <div className="mb-3 rounded-lg border border-amber-400/45 bg-amber-500/12 px-4 py-2.5 text-sm text-amber-200">
            Room inactive: closing automatically in{" "}
            <strong>{room.inactivityWarningSeconds}s</strong> unless someone
            changes settings, deck, ready state, or seats.
          </div>
        ) : null}

        {room.pendingSwap && (
          <div className="mb-3 flex flex-wrap items-center justify-between gap-2 rounded-lg border border-[#38d5ff]/45 bg-[#00b8f0]/12 px-4 py-2.5 text-sm text-[#e0f2fe]">
            <span>
              {room.pendingSwap.isIncoming
                ? `${room.pendingSwap.fromName} wants to swap seats with you.`
                : `Waiting for ${room.pendingSwap.toName} to accept your swap request…`}
            </span>
            <div className="flex gap-2">
              {room.pendingSwap.isIncoming && (
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => handleRespondSwap(true)}
                  className="dm-home-btn-primary cursor-pointer px-3 py-1 text-xs font-bold"
                >
                  Accept Swap
                </button>
              )}
              <button
                type="button"
                disabled={busy}
                onClick={() => handleRespondSwap(false)}
                className="dm-home-btn-secondary cursor-pointer px-3 py-1 text-xs font-semibold"
              >
                {room.pendingSwap.isIncoming ? "Decline" : "Cancel"}
              </button>
            </div>
          </div>
        )}

        {(notice || pollError || error) && (
          <div className="mb-4 space-y-2">
            {notice && (
              <div className="rounded-lg border border-emerald-400/30 bg-emerald-400/10 px-4 py-2.5 text-sm text-emerald-200">
                {notice}
              </div>
            )}
            {(error || pollError) && (
              <div
                role="alert"
                className="rounded-lg border border-[#b91c24]/60 bg-[#b91c24]/15 px-4 py-2.5 text-sm text-red-200"
              >
                {error ?? pollError}
              </div>
            )}
          </div>
        )}

        <div className="grid gap-4 lg:grid-cols-[minmax(0,1fr)_340px]">
          <div className="space-y-4">
            <section className="dm-home-panel p-4">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <h2 className="text-[11px] font-semibold uppercase tracking-[0.14em] text-[#94a3b8]">
                  Invite Link
                </h2>
                <span className="text-[11px] text-[#64748b]">
                  Share link for players or spectators
                </span>
              </div>
              <div className="mt-2 flex gap-2">
                <input
                  readOnly
                  value={roomShareUrl(room.id)}
                  onFocus={(event) => event.currentTarget.select()}
                  className="dm-home-input min-w-0 flex-1 px-3 py-2 text-xs text-[#cbd5e1]"
                />
                <button
                  type="button"
                  onClick={copyInvite}
                  className="dm-home-btn-primary shrink-0 cursor-pointer px-3.5 py-2 text-xs font-bold"
                >
                  Copy Link
                </button>
              </div>
            </section>

            <TeamSeatGrid
              room={room}
              isMember
              templates={templates}
              onTakeSeat={(seatNum) => handleTakeSeat(seatNum)}
              onRequestSwap={(seatNum) => handleRequestSwap(seatNum)}
              onAddBot={handleAddBot}
              onUpdateBot={handleUpdateBot}
              onMoveBot={handleMoveBot}
              onRemoveBot={handleRemoveBot}
              onKickSeat={(seatNum, uname) =>
                handleKickMember({ seat: seatNum, username: uname, role: "player" })
              }
            />

            <section className="dm-home-panel p-4">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div>
                  <h2 className="dm-font-display text-sm font-bold text-[#f0f4ff]">
                    Spectators ({room.spectatorCount}/{room.maxSpectators})
                  </h2>
                  <p className="text-[11px] text-[#94a3b8]">
                    {room.allowSpectators
                      ? room.spectatorRevealHands
                        ? "Spectators can view all players' hands (read-only)."
                        : "Spectator hand viewing is hidden."
                      : "Spectators are disabled in this room."}
                  </p>
                </div>
                <div className="flex flex-wrap gap-2">
                  {!room.isSpectator && room.allowSpectators && (
                    <button
                      type="button"
                      disabled={busy || room.spectatorCount >= room.maxSpectators}
                      onClick={handleMoveToSpectator}
                      className="dm-home-btn-secondary cursor-pointer px-3 py-1.5 text-xs font-semibold disabled:opacity-45"
                    >
                      Move to Spectator
                    </button>
                  )}
                  {room.isSpectator && openSeatsExist && (
                    <button
                      type="button"
                      disabled={busy}
                      onClick={() => handleTakeSeat()}
                      className="dm-home-btn-primary cursor-pointer px-3 py-1.5 text-xs font-bold disabled:opacity-45"
                    >
                      Take Open Seat
                    </button>
                  )}
                </div>
              </div>

              {room.spectators.length === 0 ? (
                <p className="mt-3 text-xs text-[#64748b]">
                  No spectators currently watching.
                </p>
              ) : (
                <div className="mt-3 flex flex-wrap gap-2">
                  {room.spectators.map((spec) => (
                    <div
                      key={spec.username}
                      className={`inline-flex items-center gap-2 rounded-lg border px-2.5 py-1.5 text-xs ${
                        spec.isYou
                          ? "border-[#38d5ff]/55 bg-[#00b8f0]/12"
                          : "border-[#24364d] bg-[#060910]/65"
                      }`}
                    >
                      <AvatarBadge
                        avatarId={spec.avatar}
                        username={spec.username}
                        size={20}
                      />
                      <span className="font-semibold text-[#f0f4ff]">
                        {spec.username}
                      </span>
                      {spec.isHost && (
                        <span className="text-[10px] font-bold uppercase text-[#e5bd65]">
                          Host
                        </span>
                      )}
                      {spec.isYou && (
                        <span className="text-[10px] font-bold uppercase text-[#38d5ff]">
                          You
                        </span>
                      )}
                      {!spec.isYou && !room.isSpectator && !room.pendingSwap && (
                        <button
                          type="button"
                          onClick={() => handleRequestSwap(undefined, spec.username)}
                          className="cursor-pointer rounded border border-[#24364d] px-1.5 py-0.5 text-[10px] text-[#94a3b8] hover:border-[#38d5ff] hover:text-[#f0f4ff]"
                        >
                          Swap
                        </button>
                      )}
                      {!spec.isYou && room.isHost && (
                        <button
                          type="button"
                          onClick={() =>
                            handleKickMember({ role: "spectator", username: spec.username })
                          }
                          className="cursor-pointer rounded border border-red-400/40 bg-red-950/35 px-1.5 py-0.5 text-[10px] font-semibold text-red-200 hover:bg-red-900/50"
                        >
                          Kick
                        </button>
                      )}
                    </div>
                  ))}
                </div>
              )}
            </section>

            {!room.isSpectator && (
              <section className="dm-home-panel p-4">
                <div className="flex flex-wrap items-center gap-3">
                  <div className="min-w-0 flex-1">
                    <h2 className="dm-font-display text-base font-bold text-[#f0f4ff]">
                      Your Deck & Readiness
                    </h2>
                    <p className="mt-0.5 text-xs text-[#94a3b8]">
                      {room.yourDeck?.length === 40
                        ? mySeat?.ready
                          ? "40 cards saved and marked Ready."
                          : "40 cards loaded. Mark Ready when you want to play."
                        : "Build or select a 40-card deck (max 4 copies each)."}
                    </p>
                  </div>
                  <div className="flex flex-wrap gap-2">
                    <button
                      type="button"
                      onClick={() => {
                        playUiClick();
                        setShowBuilder(true);
                      }}
                      disabled={Boolean(cardsError)}
                      className="dm-home-btn-secondary cursor-pointer px-4 py-2 text-sm font-semibold disabled:cursor-not-allowed disabled:opacity-40"
                    >
                      {room.yourDeck?.length === 40 ? "Change deck" : "Build deck"}
                    </button>
                    {room.yourDeck?.length === 40 && (
                      <button
                        type="button"
                        disabled={busy}
                        onClick={handleToggleReady}
                        className={`cursor-pointer rounded-[7px] border px-4 py-2 text-sm font-bold transition ${
                          mySeat?.ready
                            ? "border-emerald-400/50 bg-emerald-500/20 text-emerald-200 hover:bg-emerald-500/30"
                            : "dm-home-btn-primary"
                        }`}
                      >
                        {mySeat?.ready ? "✓ Ready" : "Ready Up"}
                      </button>
                    )}
                  </div>
                </div>
                {cardsError && (
                  <div className="mt-3 rounded-lg border border-[#b91c24]/60 bg-[#b91c24]/15 px-3 py-2 text-xs text-red-200">
                    Could not load the card catalog: {cardsError}
                  </div>
                )}
              </section>
            )}
          </div>

          <aside className="space-y-4">
            <section className="dm-home-panel p-4">
              <h2 className="text-[11px] font-semibold uppercase tracking-[0.14em] text-[#94a3b8]">
                Match Status
              </h2>

              <div className="mt-3 space-y-1.5 text-sm">
                <div className="flex items-center justify-between gap-2">
                  <span className="text-[#94a3b8]">Players</span>
                  <span className="font-bold text-[#f0f4ff]">
                    {room.playerCount}/{maxPlayers}
                  </span>
                </div>
                <div className="flex items-center justify-between gap-2">
                  <span className="text-[#94a3b8]">Turn Timer</span>
                  <span className="font-semibold text-[#e5bd65]">
                    {timerSummary}
                  </span>
                </div>
                {missingPlayers > 0 && (
                  <p className="text-xs text-[#64748b]">
                    Waiting for {missingPlayers} more player
                    {missingPlayers === 1 ? "" : "s"}.
                  </p>
                )}
                {notReadyPlayers.length > 0 && (
                  <p className="text-xs text-[#e5bd65]">
                    Not ready: {notReadyPlayers.join(", ")}
                  </p>
                )}
              </div>

              {room.isHost ? (
                <button
                  type="button"
                  onClick={handleStart}
                  disabled={!canStart || busy}
                  className="mt-4 w-full cursor-pointer rounded-[7px] border border-emerald-400/50 bg-emerald-500 px-4 py-2.5 text-sm font-bold text-[#04111f] transition hover:bg-emerald-400 disabled:cursor-not-allowed disabled:border-[#24364d] disabled:bg-[#101b2d] disabled:text-[#64748b]"
                >
                  {busy
                    ? "Starting…"
                    : canStart
                      ? "Start Match"
                      : missingPlayers > 0
                        ? `Waiting for ${missingPlayers} more`
                        : "Waiting for all players ready"}
                </button>
              ) : (
                <div className="mt-4 rounded-lg border border-[#24364d] bg-[#060910]/65 px-3 py-2.5 text-center text-xs text-[#94a3b8]">
                  The host starts the match when everyone is ready.
                </div>
              )}

              <div
                className={`mt-3 grid gap-1.5 ${
                  mode === "1v1" ? "grid-cols-2" : "grid-cols-4"
                }`}
              >
                {room.seats.map((seat) => (
                  <div
                    key={seat.seat}
                    className={`rounded-md border px-1.5 py-1 text-center text-[10px] ${
                      seat.ready
                        ? "border-emerald-400/35 bg-emerald-400/10 text-emerald-300"
                        : seat.occupied
                          ? "border-[#e5bd65]/30 bg-[#e5bd65]/10 text-[#f7e2a8]"
                          : "border-[#24364d] bg-[#060910]/50 text-[#64748b]"
                    }`}
                    title={seat.username ?? "Open seat"}
                  >
                    <div className="font-bold">Seat {seat.seat}</div>
                    <div className="truncate">
                      {seat.occupied ? (seat.ready ? "Ready" : "Wait") : "Open"}
                    </div>
                  </div>
                ))}
              </div>
            </section>

            {room.isHost && (
              <section className="dm-home-panel p-4">
                <h2 className="text-[11px] font-semibold uppercase tracking-[0.14em] text-[#94a3b8]">
                  Host Room Settings
                </h2>
                <div className="mt-3 space-y-3 text-xs">
                  <div>
                    <div className="mb-1 text-[#94a3b8]">Turn Timer Preset</div>
                    <div className="grid grid-cols-2 gap-1.5">
                      {TURN_TIMER_OPTIONS.map((opt) => (
                        <button
                          key={opt.id}
                          type="button"
                          disabled={busy}
                          onClick={() =>
                            handleUpdateSettings({
                              turnTimer: opt.id as TurnTimerPreset,
                            })
                          }
                          aria-pressed={room.turnTimer === opt.id}
                          className={`cursor-pointer rounded border px-2 py-1.5 text-left font-semibold transition ${
                            room.turnTimer === opt.id
                              ? "border-[#38d5ff] bg-[#00b8f0]/15 text-[#f0f4ff]"
                              : "border-[#24364d] bg-[#060910]/65 text-[#94a3b8] hover:border-[#38d5ff]/45"
                          }`}
                        >
                          {opt.shortLabel}
                        </button>
                      ))}
                    </div>
                  </div>

                  <div className="flex flex-wrap gap-3">
                    <label className="inline-flex cursor-pointer items-center gap-2 text-[#cbd5e1]">
                      <input
                        type="checkbox"
                        checked={Boolean(room.public)}
                        onChange={(e) =>
                          handleUpdateSettings({ public: e.target.checked })
                        }
                        className="accent-[#38d5ff]"
                      />
                      <span>Public room</span>
                    </label>
                    <label className="inline-flex cursor-pointer items-center gap-2 text-[#cbd5e1]">
                      <input
                        type="checkbox"
                        checked={room.allowSpectators}
                        onChange={(e) =>
                          handleUpdateSettings({
                            allowSpectators: e.target.checked,
                          })
                        }
                        className="accent-[#38d5ff]"
                      />
                      <span>Allow spectators</span>
                    </label>
                    {room.allowSpectators && (
                      <label className="inline-flex cursor-pointer items-center gap-2 text-[#cbd5e1]">
                        <input
                          type="checkbox"
                          checked={room.spectatorRevealHands}
                          onChange={(e) =>
                            handleUpdateSettings({
                              spectatorRevealHands: e.target.checked,
                            })
                          }
                          className="accent-[#38d5ff]"
                        />
                        <span>Spectators see hands</span>
                      </label>
                    )}
                    <label className="inline-flex cursor-pointer items-center gap-2 text-[#cbd5e1]">
                      <input
                        type="checkbox"
                        checked={Boolean(room.allowHumansReplaceBots)}
                        onChange={(e) =>
                          handleUpdateSettings({
                            allowHumansReplaceBots: e.target.checked,
                          })
                        }
                        className="accent-[#38d5ff]"
                      />
                      <span>Humans replace bots on join</span>
                    </label>
                  </div>
                </div>
              </section>
            )}

            <section className="dm-home-panel p-4 text-xs leading-relaxed text-[#94a3b8]">
              <h2 className="text-[11px] font-semibold uppercase tracking-[0.14em] text-[#94a3b8]">
                Quick Rules
              </h2>
              {mode === "1v1" ? (
                <ul className="mt-2 list-disc space-y-1 pl-4">
                  <li>
                    Rock-paper-scissors decides who opens. Turn timer:{" "}
                    {timerSummary}.
                  </li>
                  <li>
                    Decisions pause the turn clock (20s limit). Disconnected players
                    get a 120s grace bank.
                  </li>
                  <li>Break all 5 opponent shields and attack directly to win.</li>
                </ul>
              ) : (
                <ul className="mt-2 list-disc space-y-1 pl-4">
                  <li>
                    Team representatives play RPS; turn timer: {timerSummary}.
                  </li>
                  <li>
                    Decisions pause the turn clock (20s limit). Disconnected players
                    get a 120s grace bank.
                  </li>
                  <li>A team wins once both opposing players are eliminated.</li>
                </ul>
              )}
            </section>
          </aside>
        </div>
        <Footer className="mt-8" />
      </div>

      {showBuilder && cards && (
        <DeckBuilder
          cards={cards}
          initialDeck={room.yourDeck ?? []}
          onSave={handleSaveDeck}
          onClose={() => setShowBuilder(false)}
        />
      )}

      {showBuilder && !cards && !cardsError && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/75 px-4 backdrop-blur-[2px]">
          <div className="dm-home-panel p-6 text-center">
            <p className="text-sm text-[#cbd5e1]">Loading card catalog…</p>
            <button
              type="button"
              onClick={() => {
                playUiClick();
                setShowBuilder(false);
              }}
              className="dm-home-btn-secondary mt-3 cursor-pointer px-3 py-1.5 text-xs font-semibold"
            >
              Cancel
            </button>
          </div>
        </div>
      )}

      <SettingsModal
        visible={showSettings}
        currentDeck={room.yourDeck}
        onClose={() => setShowSettings(false)}
        onApply={async ({ username: nextName, avatar: nextAvatar, deck }) => {
          if (!session) return;
          const res = await api.updateProfile(roomId, session.token, {
            username: nextName,
            avatar: nextAvatar,
          });
          setJoinName(nextName);
          setAvatar(nextAvatar);
          const updatedSession = { roomId, token: res.token };
          saveSession(updatedSession);
          setSession(updatedSession);
          let nextRoom = res.room;
          if (deck && deck.length === 40 && !room.isSpectator) {
            nextRoom = await api.updateDeck(roomId, res.token, deck);
          }
          setRoom(nextRoom);
        }}
        onSoundChange={setMuted}
      />
    </main>
  );
}
