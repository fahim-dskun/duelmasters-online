import {
  type FormEvent,
  useCallback,
  useEffect,
  useRef,
  useState,
} from "react";
import {
  getBattleAudio,
  isBattleAudioMuted,
  playUiClickSound,
  setBattleAudioMuted,
} from "../../../packages/duel-interface";
import { api, errorMessage } from "../api";
import {
  clearSession,
  loadNickname,
  loadPrimaryDeck,
  loadSession,
  roomShareUrl,
  saveNickname,
  saveSession,
  type StoredSession,
} from "../storage";
import type { CardInfo, RoomSeat, RoomView } from "../types";
import { DeckBuilder } from "./DeckBuilder";
import { Footer } from "./Footer";
import { Game } from "./Game";

interface RoomProps {
  roomId: string;
  onHome: () => void;
}

function SeatCard({ seat }: { seat: RoomSeat }) {
  return (
    <div
      className={`rounded-lg border px-3 py-2.5 transition-colors ${
        seat.isYou
          ? "border-[#00b8f0]/60 bg-[#00b8f0]/10"
          : seat.occupied
            ? "border-[#24364d] bg-[#0b1322]/80"
            : "border-dashed border-[#24364d]/75 bg-[#060910]/40"
      }`}
    >
      <div className="flex items-center gap-2">
        <span className="flex size-6 shrink-0 items-center justify-center rounded-full border border-[#24364d] bg-[#060910]/80 text-[11px] font-bold text-[#cbd5e1]">
          {seat.seat}
        </span>
        <span
          className={`min-w-0 flex-1 truncate text-sm font-semibold ${
            seat.occupied ? "text-[#f0f4ff]" : "text-[#64748b]"
          }`}
        >
          {seat.occupied ? seat.username : "Open seat"}
        </span>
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
      <div className="mt-1.5 pl-8 text-[11px]">
        {!seat.occupied ? (
          <span className="text-[#64748b]">Waiting for a player</span>
        ) : seat.ready ? (
          <span className="text-emerald-300">● Deck ready</span>
        ) : (
          <span className="text-[#e5bd65]">● Building a deck</span>
        )}
      </div>
    </div>
  );
}

function TeamSeatGrid({ room }: { room: RoomView }) {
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
            <SeatCard seat={seat} />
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
                <SeatCard key={seat.seat} seat={seat} />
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
        <div className="dm-font-display text-lg font-bold tracking-wide">{label}</div>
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
  const [cards, setCards] = useState<CardInfo[] | null>(null);
  const [cardsError, setCardsError] = useState<string | null>(null);
  const [showBuilder, setShowBuilder] = useState(false);
  const [watching, setWatching] = useState(false);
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
        if (token && next.started && next.yourSeat === 0) {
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
  }, [roomId, session?.token]);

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
    return () => {
      cancelled = true;
    };
  }, [room, cards, cardsError]);

  const handleJoin = async (event: FormEvent) => {
    event.preventDefault();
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
      const response = await api.joinRoom(roomId, name, savedDeck?.cards);
      selfJoinedAtRef.current = Date.now();
      audio.play("room_join");
      const nextSession = { roomId, token: response.token };
      saveNickname(name);
      saveSession(nextSession);
      setSession(nextSession);
      setRoom(response.room);
      setJoinName(
        response.room.seats.find((seat) => seat.isYou)?.username ?? name,
      );
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  const handleSaveDeck = useCallback(
    async (deck: string[]) => {
      if (!session) throw new Error("Join the room before saving a deck.");
      const updated = await api.updateDeck(roomId, session.token, deck);
      setRoom(updated);
      setNotice("Deck saved. Your seat is ready.");
      setShowBuilder(false);
    },
    [roomId, session],
  );

  const handleStart = async () => {
    if (!session) return;
    playUiClick();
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

  const handleLeave = async () => {
    playUiClick();
    if (!session) {
      onHome();
      return;
    }
    if (!window.confirm("Leave this room? Your seat will reopen.")) return;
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
          <h1 className="dm-font-display text-lg font-bold text-[#f0f4ff]">Could not open the room</h1>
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
          <h1 className="dm-font-display text-lg font-bold text-[#f0f4ff]">This match has ended</h1>
          <p className="mt-2 text-sm text-[#94a3b8]">
            The room is still remembered, but its duel table is closed.
          </p>
          <button
            type="button"
            onClick={handleHome}
            className="dm-home-btn-primary mt-5 cursor-pointer px-4 py-2 text-sm font-bold"
          >
            Back to home
          </button>
        </div>
      </main>
    );
  }

  if (room.started) {
    const mode = room.mode ?? "2v2";
    if (session && room.yourSeat > 0 && !watching) {
      return (
        <Game
          roomId={room.id}
          roomToken={session.token}
          mode={mode}
          onHome={handleHome}
        />
      );
    }

    if (watching) {
      return <Game roomId={room.id} mode={mode} spectator onHome={handleHome} />;
    }

    return (
      <main className="dm-home-bg flex min-h-screen items-center justify-center px-4 text-[#f0f4ff]">
        <div className="dm-home-panel w-full max-w-md p-6 text-center">
          <div className="mx-auto mb-3 flex size-12 items-center justify-center rounded-full border border-[#38d5ff]/35 bg-[#38d5ff]/12 text-xl text-[#38d5ff]">
            ▶
          </div>
          <h1 className="dm-font-display text-lg font-bold text-[#f0f4ff]">Match in progress</h1>
          <p className="mt-2 text-sm text-[#94a3b8]">
            {room.name} · {room.playerCount} players are dueling.
          </p>
          <div className="mt-5 flex flex-wrap justify-center gap-2.5">
            <button
              type="button"
              onClick={() => {
                playUiClick();
                setWatching(true);
              }}
              className="dm-home-btn-primary cursor-pointer px-4 py-2 text-sm font-bold"
            >
              Watch match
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

  const mode = room.mode ?? "2v2";
  const maxPlayers = room.maxPlayers || (mode === "1v1" ? 2 : 4);

  if (!session || room.yourSeat === 0) {
    const full = room.playerCount >= maxPlayers;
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
            <div className="flex items-center gap-2">
              <span className="rounded-full border border-[#00b8f0]/35 bg-[#00b8f0]/12 px-2.5 py-0.5 text-[11px] font-bold uppercase tracking-wider text-[#38d5ff]">
                {mode}
              </span>
              <span className="rounded-full border border-[#24364d] bg-[#0b1322]/80 px-3 py-0.5 text-xs text-[#94a3b8]">
                {room.playerCount}/{maxPlayers} players · {room.public ? "Public" : "Private"}
              </span>
            </div>
          </div>

          <div className="dm-home-panel p-5 sm:p-6">
            <h1 className="dm-font-display text-2xl font-bold tracking-wide text-[#f0f4ff]">{room.name}</h1>
            <p className="mt-1 text-sm text-[#94a3b8]">
              Join an open seat, then build or load a 40-card deck.
            </p>

            <div className="mt-5">
              <TeamSeatGrid room={room} />
            </div>

            {full ? (
              <div className="mt-5 rounded-lg border border-[#e5bd65]/35 bg-[#e5bd65]/10 px-4 py-3 text-sm text-[#f7e2a8]">
                This room is full. If someone leaves, their seat reopens here.
              </div>
            ) : (
              <form onSubmit={handleJoin} className="mt-5">
                <label
                  htmlFor="join-name"
                  className="block text-[11px] font-semibold uppercase tracking-[0.14em] text-[#94a3b8]"
                >
                  Player Name
                </label>
                <div className="mt-1.5 flex flex-col gap-2.5 sm:flex-row">
                  <input
                    id="join-name"
                    value={joinName}
                    onChange={(event) => setJoinName(event.target.value)}
                    maxLength={24}
                    placeholder="e.g. Shobu"
                    autoComplete="nickname"
                    className="dm-home-input min-w-0 flex-1 px-3.5 py-2.5 text-sm"
                  />
                  <button
                    type="submit"
                    disabled={busy}
                    className="dm-home-btn-primary cursor-pointer px-5 py-2.5 text-sm font-bold disabled:cursor-not-allowed disabled:opacity-50"
                  >
                    {busy ? "Joining…" : "Join Room"}
                  </button>
                </div>
              </form>
            )}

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
      </main>
    );
  }

  const mySeat = room.seats.find((seat) => seat.isYou);
  const missingPlayers = maxPlayers - room.playerCount;
  const missingDecks = room.seats
    .filter((seat) => seat.occupied && !seat.ready)
    .map((seat) => seat.username ?? "Player");
  const canStart =
    room.isHost && room.playerCount === maxPlayers && missingDecks.length === 0;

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
              <span className="rounded-full border border-[#24364d] bg-[#0b1322]/80 px-2 py-0.5 text-[10px] font-semibold uppercase tracking-wider text-[#94a3b8]">
                {room.public ? "Public" : "Private"}
              </span>
            </div>
            <p className="mt-0.5 text-xs text-[#94a3b8]">
              {room.playerCount}/{maxPlayers} players · {room.isHost ? "You are the host" : "Lobby"}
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

        <div className="grid gap-4 lg:grid-cols-[minmax(0,1fr)_330px]">
          <div className="space-y-4">
            <section className="dm-home-panel p-4">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <h2 className="text-[11px] font-semibold uppercase tracking-[0.14em] text-[#94a3b8]">
                  Invite Link
                </h2>
                <span className="text-[11px] text-[#64748b]">
                  Anyone with this link can take an open seat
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

            <TeamSeatGrid room={room} />

            <section className="dm-home-panel p-4">
              <div className="flex flex-wrap items-center gap-3">
                <div className="min-w-0 flex-1">
                  <h2 className="dm-font-display text-base font-bold text-[#f0f4ff]">Your Deck</h2>
                  <p className="mt-0.5 text-xs text-[#94a3b8]">
                    {mySeat?.ready
                      ? "40 cards saved. Your seat is ready."
                      : "Build exactly 40 cards (max 4 copies of each)."}
                  </p>
                </div>
                <button
                  type="button"
                  onClick={() => {
                    playUiClick();
                    setShowBuilder(true);
                  }}
                  disabled={Boolean(cardsError)}
                  className="dm-home-btn-secondary cursor-pointer px-4 py-2 text-sm font-semibold disabled:cursor-not-allowed disabled:opacity-40"
                >
                  {mySeat?.ready ? "Change deck" : "Build deck"}
                </button>
              </div>
              {cardsError && (
                <div className="mt-3 rounded-lg border border-[#b91c24]/60 bg-[#b91c24]/15 px-3 py-2 text-xs text-red-200">
                  Could not load the card catalog: {cardsError}
                </div>
              )}
              {!cards && !cardsError && (
                <p className="mt-3 text-xs text-[#64748b]">
                  Loading the card catalog…
                </p>
              )}
            </section>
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
                {missingPlayers > 0 && (
                  <p className="text-xs text-[#64748b]">
                    Waiting for {missingPlayers} more player
                    {missingPlayers === 1 ? "" : "s"}.
                  </p>
                )}
                {missingDecks.length > 0 && (
                  <p className="text-xs text-[#e5bd65]">
                    Waiting for decks from: {missingDecks.join(", ")}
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
                        : "Waiting for all decks"}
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
                      {seat.occupied ? (seat.ready ? "Ready" : "Deck") : "Open"}
                    </div>
                  </div>
                ))}
              </div>
            </section>

            <section className="dm-home-panel p-4 text-xs leading-relaxed text-[#94a3b8]">
              <h2 className="text-[11px] font-semibold uppercase tracking-[0.14em] text-[#94a3b8]">
                Quick Rules
              </h2>
              {mode === "1v1" ? (
                <ul className="mt-2 list-disc space-y-1 pl-4">
                  <li>Rock-paper-scissors decides who opens. Turns are 60 seconds.</li>
                  <li>The first turn skips its draw step.</li>
                  <li>Charge one mana, then summon or cast during your turn.</li>
                  <li>Break all 5 opponent shields and attack directly to win.</li>
                </ul>
              ) : (
                <ul className="mt-2 list-disc space-y-1 pl-4">
                  <li>Team representatives play rock-paper-scissors; turns are 60 seconds.</li>
                  <li>A team wins once both opposing players are eliminated.</li>
                  <li>Charge one mana, then summon or cast during your turn.</li>
                  <li>Attack either enemy player or their creatures.</li>
                  <li>The defending team may block, teammate second.</li>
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
    </main>
  );
}
