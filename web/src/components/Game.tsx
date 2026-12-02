import { useCallback, useEffect, useState } from "react";
import {
  Duel,
  playUiClickSound,
  type DuelFinishedMessage,
} from "../../../packages/duel-interface";
import { api, errorMessage } from "../api";
import type { MatchToken, RoomMode } from "../types";

function websocketBaseUrl(): string {
  const protocol = window.location.protocol === "https:" ? "wss:" : "ws:";
  return `${protocol}//${window.location.host}`;
}

interface GameProps {
  roomId: string;
  roomToken?: string;
  mode?: RoomMode;
  spectator?: boolean;
  onHome: () => void;
}

export function Game({
  roomId,
  roomToken,
  mode = "2v2",
  spectator = false,
  onHome,
}: GameProps) {
  const [matchToken, setMatchToken] = useState<MatchToken | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    let cancelled = false;
    setMatchToken(null);
    setError(null);

    const load = async () => {
      try {
        const token = spectator
          ? await api.spectate(roomId)
          : await api.roomToken(roomId, roomToken ?? "");
        if (!cancelled) setMatchToken(token);
      } catch (err) {
        if (!cancelled) setError(errorMessage(err));
      }
    };
    void load();

    return () => {
      cancelled = true;
    };
  }, [roomId, roomToken, spectator, attempt]);

  const handleFinished = useCallback(
    (message: DuelFinishedMessage) => {
      try {
        sessionStorage.setItem(
          "dm.lastResult",
          JSON.stringify({
            teamDuel: mode !== "1v1",
            winnerTeam: message.winnerTeam,
            turns: message.turns,
            winner: message.winner,
          }),
        );
      } catch {
        // The result banner is optional; never block leaving the table.
      }
      onHome();
    },
    [mode, onHome],
  );

  if (error) {
    return (
      <main className="flex min-h-screen items-center justify-center bg-[#070b14] px-4 text-slate-100">
        <div className="w-full max-w-md rounded-2xl border border-red-400/20 bg-[#0d1526] p-6 text-center shadow-2xl">
          <h1 className="text-lg font-bold text-white">Could not open the table</h1>
          <p className="mt-2 text-sm text-slate-400">{error}</p>
          <div className="mt-5 flex flex-wrap justify-center gap-2">
            <button
              type="button"
              onClick={() => {
                playUiClickSound();
                setAttempt((value) => value + 1);
              }}
              className="cursor-pointer rounded-lg bg-sky-500 px-4 py-2 text-sm font-semibold text-slate-950 transition hover:bg-sky-400"
            >
              Try again
            </button>
            <button
              type="button"
              onClick={() => {
                playUiClickSound();
                onHome();
              }}
              className="cursor-pointer rounded-lg border border-white/10 bg-white/5 px-4 py-2 text-sm font-semibold text-white transition hover:bg-white/10"
            >
              Back to home
            </button>
          </div>
        </div>
      </main>
    );
  }

  if (!matchToken) {
    return (
      <main className="flex min-h-screen items-center justify-center bg-[#070b14] px-4 text-slate-100">
        <div className="rounded-2xl border border-sky-500/20 bg-[#0d1526] px-8 py-7 text-center shadow-2xl">
          <div className="text-lg font-semibold tracking-wide">
            {spectator ? "Joining the spectator view…" : "Taking your seat…"}
          </div>
          <p className="mt-2 text-sm text-slate-500">
            Preparing the duel table.
          </p>
        </div>
      </main>
    );
  }

  return (
    <Duel
      hostUrl={websocketBaseUrl()}
      duelId={matchToken.matchId}
      duelToken={matchToken.duelToken}
      onLeaveDuel={onHome}
      onDuelFinished={handleFinished}
    />
  );
}
