import { useEffect, useState } from "react";
import {
  getBattleAudio,
  isBattleAudioMuted,
  playUiClickSound,
} from "../../../packages/duel-interface";
import duelMastersLogo from "../../../images/DuelMasters_Logo.png";
import { api, errorMessage } from "../api";
import {
  loadNickname,
  loadPrimaryDeck,
  saveNickname,
  saveSession,
} from "../storage";
import type { Health, LastResult, RoomMode } from "../types";
import { Footer } from "./Footer";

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
  const [mode, setMode] = useState<RoomMode>("1v1");
  const [joinCode, setJoinCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [health, setHealth] = useState<Health | null>(null);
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
    return () => {
      cancelled = true;
    };
  }, []);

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
      const deck = loadPrimaryDeck();
      const response = await api.createRoom(name, deck?.cards, mode);
      audio.play("room_create");
      saveNickname(name);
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

      <div className="relative z-10 mx-auto flex w-full max-w-[1060px] flex-1 flex-col">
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

          <p className="relative z-10 mx-auto mt-2 max-w-2xl text-sm leading-relaxed text-[#94a3b8]">
            Create a room, share one link with friends, forge 40-card decks, and
            duel directly in the browser—no accounts or installs required.
          </p>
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
                ? "Host a head-to-head duel. Share the link and start once both players are ready."
                : "Host a four-player team battle. Share the link and start when all four seats are ready."}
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
                          className={`h-2 w-2 rounded-full transition-colors ${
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

            <label
              className="mt-4 block text-[11px] font-semibold uppercase tracking-[0.14em] text-[#94a3b8]"
              htmlFor="nickname"
            >
              Your Player Name
            </label>
            <input
              id="nickname"
              value={nickname}
              onChange={(event) => setNickname(event.target.value)}
              maxLength={24}
              placeholder="e.g. Shobu"
              autoComplete="nickname"
              className="dm-home-input mt-1.5 w-full px-3.5 py-2.5 text-sm"
            />

            <button
              type="button"
              onClick={createRoom}
              disabled={busy}
              className="dm-home-btn-primary mt-4 w-full cursor-pointer px-4 py-2.5 text-sm font-bold tracking-wide focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#38d5ff] disabled:cursor-not-allowed disabled:opacity-50"
            >
              {busy ? "Creating room…" : `Create ${mode} Room`}
            </button>

            <p className="mt-auto pt-3 text-xs text-[#64748b]">
              Your saved deck is attached automatically if you have one.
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
              Paste the invite link your host shared, or enter the room code to
              claim an open seat.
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
              <p className="mt-2.5 text-xs text-[#94a3b8]/80">
                Your player name from the create panel carries over when
                joining.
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

        {/* Instructional steps */}
        <section
          aria-label="How to play"
          className="dm-home-enter dm-home-enter-delay-2 mt-5 grid gap-3 sm:grid-cols-3"
        >
          {[
            {
              step: "01",
              title: "Create",
              description: "Name your room and share the invite link.",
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
    </main>
  );
}
