import { useEffect, useState } from "react";
import { getBattleAudio, playUiClickSound } from "./battleEffects";
import type { OpeningState, OpeningPick } from "./types";

const picks: OpeningPick[] = ["rock", "paper", "scissors"];
const icons: Record<OpeningPick, string> = { rock: "✊", paper: "✋", scissors: "✌️" };
const label = (pick: OpeningPick) => pick.charAt(0).toUpperCase() + pick.slice(1);

function useCountdown(deadline?: number) {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    setNow(Date.now());
    const timer = window.setInterval(() => setNow(Date.now()), 100);
    return () => window.clearInterval(timer);
  }, [deadline]);
  return deadline ? Math.max(0, Math.ceil((deadline - now) / 1000)) : 0;
}

export function TurnClock({ deadline }: { deadline?: number }) {
  const seconds = useCountdown(deadline);
  if (!deadline) return null;
  return <div className={`dm-turn-clock ${seconds <= 10 ? "dm-clock-urgent" : ""}`} role="timer" aria-label={`Turn time remaining: ${seconds} seconds`}>
    <svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true"><circle cx="12" cy="12" r="9" fill="none" stroke="currentColor" strokeWidth="1.8"/><path d="M12 6v6l4 2" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round"/></svg>
    <span>{Math.floor(seconds / 60)}:{String(seconds % 60).padStart(2, "0")}</span>
    <i style={{ width: `${Math.min(100, seconds / 60 * 100)}%` }} />
  </div>;
}

export function Opening({ opening: o, connected, onChoice, muted, onToggleSound }: {
  opening: OpeningState; connected: boolean; onChoice: (choice: { vote?: number; pick?: OpeningPick }) => void; muted: boolean; onToggleSound: () => void;
}) {
  const seconds = useCountdown(o.localDeadline);
  const team = o.teamDuel ? (o.seat <= 2 ? 0 : 1) : o.seat - 1;
  const seats = Object.keys(o.players).map(Number).filter(s => o.teamDuel && (s <= 2 ? 0 : 1) === team);
  const representative = o.seat > 0 && o.representatives[team] === o.seat;
  const [submitted, setSubmitted] = useState(false);
  useEffect(() => { setSubmitted(false); }, [o.phase, o.round, connected]);
  useEffect(() => {
    if (o.phase === "choose" || o.phase === "reveal") getBattleAudio().play("rps_swoosh");
  }, [o.phase, o.round]);
  const disabled = !connected || seconds === 0 || submitted;
  const choose = (choice: { vote?: number; pick?: OpeningPick }) => {
    if (disabled) return;
    playUiClickSound(); setSubmitted(true); onChoice(choice);
  };
  return <main className="dm-opening">
    <section className="dm-opening-panel" aria-label="Rock paper scissors opening">
      <div className="dm-opening-kicker">DUEL MASTERS · V2.5 · OPENING RITUAL</div>
      <button type="button" className="dm-opening-mute" onClick={onToggleSound} aria-pressed={muted}>{muted ? "Sound off" : "Sound on"}</button>
      <h1>{o.phase === "nominate" ? "Choose your champion" : "Rock · Paper · Scissors"}</h1>
      <p>{o.phase === "nominate" ? "Nominate a teammate to represent your side. Conflicting votes are resolved randomly." : "The winning side takes the first turn."}</p>
      <div className="dm-opening-timer" role="timer" aria-label={`${seconds} seconds remaining`}><span>{seconds}s</span><div><i style={{ width: `${Math.min(100, seconds / (o.phase === "reveal" ? 3 : 10) * 100)}%` }}/></div></div>
      {!connected && <p role="status">Reconnecting… the server clock continues.</p>}
      {o.phase === "nominate" ? (
        o.seat ? <div className="dm-nomination">{seats.map(seat => <button type="button" key={seat} disabled={disabled || Boolean(o.vote)} aria-pressed={o.vote === seat} onClick={() => choose({ vote: seat })}><span>{o.players[seat]}</span><small>{seat === o.seat ? "You" : "Teammate"}</small></button>)}</div> : <p>Teams are choosing representatives.</p>
      ) : <>
        <div className="dm-opening-versus">{o.representatives.map((seat, i) => <div key={i} className={`dm-opening-side dm-opening-side-${i} ${o.phase === "reveal" && o.winner === i ? "dm-opening-winner" : ""}`}>
          <small>{o.teamDuel ? `TEAM ${i === 0 ? "A" : "B"}` : `PLAYER ${i+1}`}</small><strong>{o.players[seat] || "Waiting"}</strong>
          <div className={`dm-opening-hand ${o.phase === "reveal" ? "dm-hand-reveal" : ""}`} aria-label={o.phase === "reveal" ? o.result[i] : o.locked[i] ? "Choice locked" : "Choosing"}>{o.phase === "reveal" && o.result[i] ? icons[o.result[i] as OpeningPick] : o.locked[i] ? "✓" : "?"}</div>
          <span>{o.phase === "reveal" ? o.result[i] : o.locked[i] ? "Locked in" : "Choosing…"}</span>
        </div>)}</div>
        {o.phase === "choose" && representative && <div className="dm-rps-options">{picks.map(pick => <button key={pick} type="button" disabled={disabled || Boolean(o.pick)} aria-pressed={o.pick === pick} onClick={() => choose({ pick })}><span aria-hidden="true">{icons[pick]}</span><strong>{label(pick)}</strong></button>)}</div>}
        <p className="dm-opening-status" role="status">{o.phase === "reveal" ? o.winner < 0 ? "Draw! Another round is coming." : `${o.starter} goes first!` : representative ? o.pick ? `You locked in ${label(o.pick as OpeningPick)}.` : "Select your move. A random move is chosen if time runs out." : "Watch the representatives decide who starts."}</p>
        <small>Round {o.round}</small>
      </>}
      {o.phase === "nominate" && o.seat > 0 && <p className="dm-opening-status" role="status">{o.vote ? `Vote locked: ${o.players[o.vote]}` : "If nobody votes, a representative is chosen randomly."}</p>}
    </section>
  </main>;
}
