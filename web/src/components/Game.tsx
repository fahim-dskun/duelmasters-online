import { useCallback, useEffect, useState } from "react";
import {
  Duel,
  playUiClickSound,
  type DuelFinishedMessage,
} from "../../../packages/duel-interface";
import { api, errorMessage } from "../api";
import { recordGuestMatchResult } from "../storage";
import type { MatchToken, RoomMode } from "../types";
import { SettingsModal } from "./SettingsModal";

function websocketBaseUrl(): string {
  const protocol = window.location.protocol === "https:" ? "wss:" : "ws:";
  return `${protocol}//${window.location.host}`;
}

interface GameProps {
  roomId: string;
  roomToken?: string;
  mode?: RoomMode;
  spectator?: boolean;
  onBackToLobby?: () => void;
  onHome: () => void;
}

export function Game({
  roomId,
  roomToken,
  mode = "2v2",
  spectator = false,
  onBackToLobby,
  onHome,
}: GameProps) {
  const [matchToken, setMatchToken] = useState<MatchToken | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [attempt, setAttempt] = useState(0);
  const [showSettings, setShowSettings] = useState(false);
  const [isAuthenticated, setIsAuthenticated] = useState(false);

  useEffect(() => {
    api
      .authMe()
      .then((res) => setIsAuthenticated(Boolean(res.user)))
      .catch(() => setIsAuthenticated(false));
  }, []);

  useEffect(() => {
    let cancelled = false;
    setMatchToken(null);
    setError(null);

    const load = async () => {
      try {
        const token =
          spectator && !roomToken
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
        // The result banner is optional; never block returning to the room.
      }
      if (!isAuthenticated && message.category !== "tutorial" && !matchToken?.spectator) {
        const me = message.participants?.find((p) =>
          matchToken?.seat ? p.seat === matchToken.seat : p.username === matchToken?.username,
        );
        const personalResult =
          me?.personalResult ??
          (message.winner
            ? message.winner.username === matchToken?.username
              ? "victory"
              : "defeat"
            : "no_contest");
        const endedIso = message.endedAt
          ? new Date(message.endedAt).toISOString()
          : new Date().toISOString();
        const startedIso = new Date(
          (message.endedAt ?? Date.now()) - (message.durationSeconds ?? 0) * 1000,
        ).toISOString();
        recordGuestMatchResult({
          matchId: message.duelId,
          format: message.format ?? (mode === "1v1" ? "1v1" : "2v2"),
          category: message.category ?? (mode === "1v1" ? "pvp_1v1" : "pvp_2v2"),
          outcomeType: message.outcomeType ?? "normal",
          winnerTeam: message.winnerTeam ?? -1,
          personalResult,
          turns: message.turns,
          durationSeconds: message.durationSeconds,
          startedAt: startedIso,
          endedAt: endedIso,
          participants: (message.participants ?? []).map((p) => ({
            seat: p.seat,
            team: p.team,
            participantUid: p.uid,
            username: p.username,
            avatar: p.avatar ?? "default",
            isBot: Boolean(p.isBot),
            botDifficulty: p.botDifficulty,
            deckName: p.deckName,
            personalResult: p.personalResult,
            eliminated: p.personalResult !== "victory",
          })),
        });
      }
      if (onBackToLobby) {
        onBackToLobby();
      } else {
        onHome();
      }
    },
    [mode, onBackToLobby, onHome, isAuthenticated, matchToken],
  );

  if (error) {
    return (
      <main className="dm-home-bg flex min-h-screen items-center justify-center px-4 text-[#f0f4ff]">
        <div className="dm-home-panel w-full max-w-md p-6 text-center">
          <h1 className="dm-font-display text-lg font-bold text-[#f0f4ff]">
            Could not open the table
          </h1>
          <p className="mt-2 text-sm text-[#94a3b8]">{error}</p>
          <div className="mt-5 flex flex-wrap justify-center gap-2.5">
            <button
              type="button"
              onClick={() => {
                playUiClickSound();
                setAttempt((value) => value + 1);
              }}
              className="dm-home-btn-primary cursor-pointer px-4 py-2 text-sm font-bold"
            >
              Try again
            </button>
            <button
              type="button"
              onClick={() => {
                playUiClickSound();
                if (onBackToLobby) onBackToLobby();
                else onHome();
              }}
              className="dm-home-btn-secondary cursor-pointer px-4 py-2 text-sm font-semibold"
            >
              {onBackToLobby ? "Back to room lobby" : "Back to home"}
            </button>
          </div>
        </div>
      </main>
    );
  }

  if (!matchToken) {
    return (
      <main className="dm-home-bg flex min-h-screen items-center justify-center px-4 text-[#f0f4ff]">
        <div className="dm-home-panel px-8 py-7 text-center">
          <div className="dm-font-display text-lg font-bold tracking-wide">
            {spectator ? "Joining the spectator view…" : "Taking your seat…"}
          </div>
          <p className="mt-2 text-sm text-[#94a3b8]">
            Preparing the duel table.
          </p>
        </div>
      </main>
    );
  }

  return (
    <>
      <Duel
        hostUrl={websocketBaseUrl()}
        duelId={matchToken.matchId}
        duelToken={matchToken.duelToken}
        onLeaveDuel={onBackToLobby ?? onHome}
        onDuelFinished={handleFinished}
        onOpenSettings={() => setShowSettings(true)}
      />
      <SettingsModal
        visible={showSettings}
        inActiveDuel
        onClose={() => setShowSettings(false)}
      />
    </>
  );
}
