import { useEffect, useState } from "react";
import { AvatarBadge } from "./Avatar";
import { getBattleAudio, playUiClickSound } from "./battleEffects";
import { APP_SHORT_VERSION } from "./version";
import type { OpeningPick, OpeningState } from "./types";

const picks: OpeningPick[] = ["rock", "paper", "scissors"];
const icons: Record<OpeningPick, string> = {
  rock: "✊",
  paper: "✋",
  scissors: "✌️",
};
const label = (pick: OpeningPick) =>
  pick.charAt(0).toUpperCase() + pick.slice(1);

function useCountdown(deadline?: number, paused?: boolean) {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    if (!deadline || paused) return;
    setNow(Date.now());
    const timer = window.setInterval(() => setNow(Date.now()), 100);
    return () => window.clearInterval(timer);
  }, [deadline, paused]);
  if (!deadline || paused) return 0;
  return Math.max(0, Math.ceil((deadline - now) / 1000));
}

function formatClockSeconds(seconds: number): string {
  const safe = Math.max(0, seconds);
  return `${Math.floor(safe / 60)}:${String(safe % 60).padStart(2, "0")}`;
}

export function TurnClock({
  deadline,
  remainingMs,
  durationSeconds,
  paused,
  decisionDeadline,
  decisionRemainingMs,
  decisionPaused,
  decisionUsername,
  decisionSeat,
  seat,
}: {
  deadline?: number;
  remainingMs?: number;
  durationSeconds?: number;
  paused?: boolean;
  decisionDeadline?: number;
  decisionRemainingMs?: number;
  decisionPaused?: boolean;
  decisionUsername?: string;
  decisionSeat?: number;
  seat?: number;
}) {
  const liveTurnSeconds = useCountdown(deadline, paused);
  const liveDecisionSeconds = useCountdown(decisionDeadline, decisionPaused);

  const isUnlimited = durationSeconds === 0;
  const turnSeconds = paused
    ? Math.max(0, Math.ceil((remainingMs ?? 0) / 1000))
    : liveTurnSeconds;
  const totalTurnSecs =
    durationSeconds && durationSeconds > 0 ? durationSeconds : 90;

  const hasDecision =
    Boolean(decisionDeadline) ||
    Boolean(decisionRemainingMs && decisionRemainingMs > 0);
  const decisionSeconds = decisionPaused
    ? Math.max(0, Math.ceil((decisionRemainingMs ?? 0) / 1000))
    : liveDecisionSeconds;

  const showTurnClock =
    isUnlimited || Boolean(deadline) || Boolean(paused && remainingMs !== undefined);

  if (!showTurnClock && !hasDecision) return null;

  const isYourDecision =
    decisionSeat !== undefined &&
    decisionSeat > 0 &&
    seat !== undefined &&
    decisionSeat === seat;

  return (
    <div className="dm-clock-group">
      {showTurnClock &&
        (isUnlimited ? (
          <div
            className={`dm-turn-clock dm-clock-unlimited ${paused ? "dm-clock-paused" : ""}`}
            role="timer"
            aria-label="Turn time: Unlimited"
            title={
              paused
                ? "Unlimited turn timer (paused during decision/disconnect)"
                : "Unlimited turn timer (20s decision timer still applies)"
            }
          >
            <svg
              viewBox="0 0 24 24"
              width="16"
              height="16"
              aria-hidden="true"
            >
              <path
                d="M18.178 8c5.096 0 5.096 8 0 8-5.095 0-7.133-8-12.739-8-4.585 0-4.585 8 0 8 5.606 0 7.644-8 12.74-8z"
                fill="none"
                stroke="currentColor"
                strokeWidth="1.8"
              />
            </svg>
            <span>∞</span>
            {paused && <em className="dm-clock-tag">PAUSED</em>}
          </div>
        ) : (
          <div
            className={`dm-turn-clock ${!paused && turnSeconds <= 10 ? "dm-clock-urgent" : ""} ${paused ? "dm-clock-paused" : ""}`}
            role="timer"
            aria-label={`Turn time remaining: ${turnSeconds} seconds${paused ? " (paused)" : ""}`}
            title={
              paused
                ? "Turn clock paused"
                : `Turn clock (${totalTurnSecs}s preset)`
            }
          >
            <svg
              viewBox="0 0 24 24"
              width="16"
              height="16"
              aria-hidden="true"
            >
              <circle
                cx="12"
                cy="12"
                r="9"
                fill="none"
                stroke="currentColor"
                strokeWidth="1.8"
              />
              <path
                d="M12 6v6l4 2"
                fill="none"
                stroke="currentColor"
                strokeWidth="1.8"
                strokeLinecap="round"
              />
            </svg>
            <span>{formatClockSeconds(turnSeconds)}</span>
            {paused && <em className="dm-clock-tag">PAUSED</em>}
            <i
              style={{
                width: `${Math.min(100, (turnSeconds / totalTurnSecs) * 100)}%`,
              }}
            />
          </div>
        ))}

      {hasDecision && (
        <div
          className={`dm-turn-clock dm-decision-clock ${!decisionPaused && decisionSeconds <= 6 ? "dm-clock-urgent" : ""} ${decisionPaused ? "dm-clock-paused" : ""}`}
          role="timer"
          aria-label={`Decision timer: ${decisionSeconds} seconds`}
          title={
            decisionUsername
              ? `${decisionUsername} making decision (${decisionSeconds}s)`
              : `Decision timer (${decisionSeconds}s)`
          }
        >
          <span className="dm-decision-label">
            {isYourDecision ? "DECISION" : decisionUsername ? `${decisionUsername.slice(0, 8)}` : "DECISION"}
          </span>
          <span>{decisionSeconds}s</span>
          {decisionPaused && <em className="dm-clock-tag">HOLD</em>}
          <i
            style={{
              width: `${Math.min(100, (decisionSeconds / 20) * 100)}%`,
            }}
          />
        </div>
      )}
    </div>
  );
}

export function Opening({
  opening: o,
  connected,
  onChoice,
  muted,
  onToggleSound,
}: {
  opening: OpeningState;
  connected: boolean;
  onChoice: (choice: { vote?: number; pick?: OpeningPick }) => void;
  muted: boolean;
  onToggleSound: () => void;
}) {
  const liveSeconds = useCountdown(o.localDeadline, o.paused);
  const seconds = o.paused
    ? Math.max(0, Math.ceil((o.remainingMs ?? 0) / 1000))
    : liveSeconds;
  const team = o.teamDuel ? (o.seat <= 2 ? 0 : 1) : o.seat - 1;
  const seats = Object.keys(o.players)
    .map(Number)
    .filter((s) => o.teamDuel && (s <= 2 ? 0 : 1) === team);
  const representative = o.seat > 0 && o.representatives[team] === o.seat;
  const [submitted, setSubmitted] = useState(false);

  useEffect(() => {
    setSubmitted(false);
  }, [o.phase, o.round, connected]);

  useEffect(() => {
    if (o.phase === "choose" || o.phase === "reveal") {
      getBattleAudio().play("rps_swoosh");
    }
  }, [o.phase, o.round]);

  const disabled = !connected || o.paused || seconds === 0 || submitted;
  const choose = (choice: { vote?: number; pick?: OpeningPick }) => {
    if (disabled) return;
    playUiClickSound();
    setSubmitted(true);
    onChoice(choice);
  };

  return (
    <main className="dm-opening">
      <section
        className="dm-opening-panel"
        aria-label="Rock paper scissors opening"
      >
        <div className="dm-opening-kicker">
          DUEL MASTERS · V{APP_SHORT_VERSION} · OPENING RITUAL
        </div>
        <button
          type="button"
          className="dm-opening-mute"
          onClick={onToggleSound}
          aria-pressed={muted}
        >
          {muted ? "Sound off" : "Sound on"}
        </button>
        <h1>
          {o.phase === "nominate"
            ? "Choose your champion"
            : "Rock · Paper · Scissors"}
        </h1>
        <p>
          {o.phase === "nominate"
            ? "Nominate a teammate to represent your side. Conflicting votes are resolved randomly."
            : "The winning side takes the first turn. Results will be recorded in the match log."}
        </p>

        <div
          className="dm-opening-timer"
          role="timer"
          aria-label={`${seconds} seconds remaining`}
        >
          <span>{o.paused ? `${seconds}s · PAUSED` : `${seconds}s`}</span>
          <div>
            <i
              style={{
                width: `${Math.min(100, (seconds / (o.phase === "reveal" ? 3 : 10)) * 100)}%`,
              }}
            />
          </div>
        </div>

        {!connected && (
          <p role="status">Reconnecting… grace countdown is active.</p>
        )}

        {o.disconnectedPlayers && o.disconnectedPlayers.length > 0 && (
          <div className="dm-opening-disconnects" role="status">
            {o.disconnectedPlayers.map((dp) => (
              <div key={dp.seat} className="dm-opening-disconnect-item">
                <AvatarBadge
                  avatarId={dp.avatar}
                  username={dp.username}
                  size={22}
                />
                <span>
                  {dp.username} disconnected · timer paused (
                  {formatClockSeconds(
                    Math.max(0, Math.ceil((dp.remainingMs ?? 0) / 1000)),
                  )}{" "}
                  grace)
                </span>
              </div>
            ))}
          </div>
        )}

        {o.phase === "nominate" ? (
          o.seat ? (
            <div className="dm-nomination">
              {seats.map((seat) => (
                <button
                  type="button"
                  key={seat}
                  disabled={disabled || Boolean(o.vote)}
                  aria-pressed={o.vote === seat}
                  onClick={() => choose({ vote: seat })}
                >
                  <AvatarBadge
                    avatarId={o.avatars?.[seat]}
                    username={o.players[seat]}
                    size={36}
                  />
                  <span>{o.players[seat]}</span>
                  <small>{seat === o.seat ? "You" : "Teammate"}</small>
                </button>
              ))}
            </div>
          ) : (
            <p>Teams are choosing representatives.</p>
          )
        ) : (
          <>
            <div className="dm-opening-versus">
              {o.representatives.map((seat, i) => (
                <div
                  key={i}
                  className={`dm-opening-side dm-opening-side-${i} ${o.phase === "reveal" && o.winner === i ? "dm-opening-winner" : ""}`}
                >
                  <small>{o.teamDuel ? `TEAM ${i === 0 ? "A" : "B"}` : `PLAYER ${i + 1}`}</small>
                  <div className="flex items-center gap-2">
                    <AvatarBadge
                      avatarId={o.avatars?.[seat]}
                      username={o.players[seat]}
                      size={28}
                    />
                    <strong>{o.players[seat] || "Waiting"}</strong>
                  </div>
                  <div
                    className={`dm-opening-hand ${o.phase === "reveal" ? "dm-hand-reveal" : ""}`}
                    aria-label={
                      o.phase === "reveal"
                        ? o.result[i]
                        : o.locked[i]
                          ? "Choice locked"
                          : "Choosing"
                    }
                  >
                    {o.phase === "reveal" && o.result[i]
                      ? icons[o.result[i] as OpeningPick]
                      : o.locked[i]
                        ? "✓"
                        : "?"}
                  </div>
                  <span>
                    {o.phase === "reveal"
                      ? `${o.result[i]}${o.autoPicked?.[i] ? " (auto)" : ""}`
                      : o.locked[i]
                        ? "Locked in"
                        : "Choosing…"}
                  </span>
                </div>
              ))}
            </div>

            {o.phase === "choose" && representative && (
              <div className="dm-rps-options">
                {picks.map((pick) => (
                  <button
                    key={pick}
                    type="button"
                    disabled={disabled || Boolean(o.pick)}
                    aria-pressed={o.pick === pick}
                    onClick={() => choose({ pick })}
                  >
                    <span aria-hidden="true">{icons[pick]}</span>
                    <strong>{label(pick)}</strong>
                  </button>
                ))}
              </div>
            )}

            <p className="dm-opening-status" role="status">
              {o.phase === "reveal"
                ? o.winner < 0
                  ? "Draw! Another round is coming."
                  : `${o.starter} goes first!`
                : representative
                  ? o.pick
                    ? `You locked in ${label(o.pick as OpeningPick)}.`
                    : "Select your move. A random move is chosen if time runs out."
                  : "Watch the representatives decide who starts."}
            </p>
            <small>Round {o.round}</small>
          </>
        )}

        {o.phase === "nominate" && o.seat > 0 && (
          <p className="dm-opening-status" role="status">
            {o.vote
              ? `Vote locked: ${o.players[o.vote]}`
              : "If nobody votes, a representative is chosen randomly."}
          </p>
        )}
      </section>
    </main>
  );
}
