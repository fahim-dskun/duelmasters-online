import { useState } from "react";
import { AvatarBadge, playUiClickSound } from "../../../packages/duel-interface";
import type { MatchHistoryRecord, PlayerStatsCategory } from "../types";

interface MatchHistoryModalProps {
  history: MatchHistoryRecord[];
  stats: PlayerStatsCategory[];
  isAccount: boolean;
  onClearHistory: () => Promise<void> | void;
  onClose: () => void;
}

const CATEGORY_LABELS: Record<string, string> = {
  pvp_1v1: "1v1 PvP",
  pvp_2v2: "2v2 PvP",
  bot_beginner: "vs Bot (Beginner)",
  bot_default: "vs Bot (Default)",
  bot_mixed: "2v2 Mixed Bots",
  mixed_teams: "2v2 Human + Bot Teams",
};

function formatDuration(sec: number): string {
  const m = Math.floor(sec / 60);
  const s = sec % 60;
  return `${m}m ${s.toString().padStart(2, "0")}s`;
}

export function MatchHistoryModal({
  history,
  stats,
  isAccount,
  onClearHistory,
  onClose,
}: MatchHistoryModalProps) {
  const [confirmClear, setConfirmClear] = useState(false);
  const [clearing, setClearing] = useState(false);
  const [expandedMatchId, setExpandedMatchId] = useState<string | null>(null);

  const totalWins = stats.reduce((acc, s) => acc + s.wins, 0);
  const totalLosses = stats.reduce((acc, s) => acc + s.losses, 0);
  const totalDecided = totalWins + totalLosses;
  const overallWinRate = totalDecided > 0 ? Math.round((totalWins / totalDecided) * 1000) / 10 : 0;

  const handleClear = async () => {
    setClearing(true);
    try {
      await onClearHistory();
      setConfirmClear(false);
    } finally {
      setClearing(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/75 p-4 backdrop-blur-sm">
      <div className="flex max-h-[90vh] w-full max-w-4xl flex-col overflow-hidden rounded-xl border border-[#24364d] bg-[#0d1525] text-[#e2e8f0] shadow-2xl">
        <div className="flex items-center justify-between border-b border-[#24364d] px-5 py-3.5">
          <div>
            <h2 className="text-lg font-bold text-[#f2d282]">Match History & Statistics</h2>
            <p className="text-xs text-[#94a3b8]">
              {isAccount
                ? "Synced to your account across devices (recent 10 matches retained cleanly)."
                : "Stored locally in this browser (recent 10 matches). Sign in to sync across devices."}
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Close"
            className="rounded-lg border border-[#24364d] px-2.5 py-1 text-xs text-[#94a3b8] hover:text-white"
          >
            ✕
          </button>
        </div>

        <div className="min-h-0 flex-1 overflow-y-auto p-5 space-y-6">
          <section>
            <div className="mb-2.5 flex items-center justify-between">
              <h3 className="text-sm font-bold uppercase tracking-wider text-[#94a3b8]">
                Cumulative Lifetime Stats
              </h3>
              <span className="text-xs text-[#cbd5e1]">
                Overall: <strong className="text-[#e5bd65]">{totalWins}W</strong> –{" "}
                <strong className="text-rose-300">{totalLosses}L</strong> ({overallWinRate}%)
              </span>
            </div>
            <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2 lg:grid-cols-3">
              {stats.length === 0 ? (
                <div className="col-span-full rounded-lg border border-[#24364d] bg-[#070d18] p-4 text-center text-xs text-[#94a3b8]">
                  Complete a PvP or Bot match to populate your lifetime breakdown! Tutorials and
                  spectating do not count here.
                </div>
              ) : (
                stats.map((row) => (
                  <div
                    key={row.category}
                    className="rounded-lg border border-[#24364d] bg-[#070d18] p-3"
                  >
                    <div className="text-xs font-semibold text-[#38d5ff]">
                      {CATEGORY_LABELS[row.category] ?? row.category}
                    </div>
                    <div className="mt-1 flex items-baseline justify-between">
                      <span className="text-lg font-bold text-white">
                        {row.wins}W – {row.losses}L
                      </span>
                      <span className="text-xs font-semibold text-[#e5bd65]">
                        {row.winRate.toFixed(1)}%
                      </span>
                    </div>
                    <div className="mt-0.5 text-[11px] text-[#64748b]">
                      {row.completed} match{row.completed === 1 ? "" : "es"} recorded
                    </div>
                  </div>
                ))
              )}
            </div>
          </section>

          <section>
            <div className="mb-2.5 flex flex-wrap items-center justify-between gap-2">
              <h3 className="text-sm font-bold uppercase tracking-wider text-[#94a3b8]">
                Recent Matches ({history.length}/10)
              </h3>
              {history.length > 0 && (
                <div>
                  {!confirmClear ? (
                    <button
                      type="button"
                      onClick={() => {
                        playUiClickSound();
                        setConfirmClear(true);
                      }}
                      className="rounded border border-red-400/35 px-2.5 py-1 text-xs text-red-200 hover:bg-red-950/40"
                    >
                      Clear Visible History
                    </button>
                  ) : (
                    <span className="flex items-center gap-2 text-xs">
                      <span className="text-amber-200">Hides visible list; lifetime stats stay intact.</span>
                      <button
                        type="button"
                        disabled={clearing}
                        onClick={handleClear}
                        className="rounded bg-red-600 px-2.5 py-1 font-semibold text-white hover:bg-red-500"
                      >
                        {clearing ? "Clearing..." : "Confirm"}
                      </button>
                      <button
                        type="button"
                        onClick={() => setConfirmClear(false)}
                        className="rounded border border-[#24364d] px-2 py-1 text-[#cbd5e1]"
                      >
                        Cancel
                      </button>
                    </span>
                  )}
                </div>
              )}
            </div>

            {history.length === 0 ? (
              <div className="rounded-lg border border-[#24364d] bg-[#070d18] p-6 text-center text-xs text-[#94a3b8]">
                No recent match records visible.
              </div>
            ) : (
              <div className="space-y-2.5">
                {history.map((m) => {
                  const isWin = m.personalResult === "victory";
                  const expanded = expandedMatchId === m.matchId;
                  const team0 = m.participants.filter((p) => p.team === 0);
                  const team1 = m.participants.filter((p) => p.team === 1);
                  return (
                    <div
                      key={m.matchId}
                      className={`rounded-lg border p-3 ${
                        isWin
                          ? "border-emerald-500/35 bg-emerald-950/15"
                          : m.personalResult === "no_contest"
                            ? "border-[#24364d] bg-[#070d18]"
                            : "border-rose-500/30 bg-rose-950/15"
                      }`}
                    >
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <div className="flex flex-wrap items-center gap-2">
                          <span
                            className={`rounded px-2 py-0.5 text-xs font-bold uppercase ${
                              isWin
                                ? "bg-emerald-500/20 text-emerald-200"
                                : m.personalResult === "no_contest"
                                  ? "bg-slate-600/30 text-slate-300"
                                  : "bg-rose-500/20 text-rose-200"
                            }`}
                          >
                            {m.personalResult}
                          </span>
                          <span className="rounded border border-[#24364d] bg-[#091220] px-2 py-0.5 text-xs font-semibold text-[#38d5ff]">
                            {CATEGORY_LABELS[m.category] ?? m.category}
                          </span>
                          <span className="text-xs text-[#94a3b8]">
                            {m.format.toUpperCase()} · {m.turns} turns · {formatDuration(m.durationSeconds)}
                          </span>
                        </div>
                        <div className="flex items-center gap-2 text-xs text-[#94a3b8]">
                          <span>{new Date(m.endedAt).toLocaleString()}</span>
                          <button
                            type="button"
                            onClick={() => setExpandedMatchId(expanded ? null : m.matchId)}
                            className="rounded border border-[#24364d] px-2 py-0.5 text-[11px] text-[#cbd5e1] hover:bg-white/5"
                          >
                            {expanded ? "Hide Details" : "Teams & Decks"}
                          </button>
                        </div>
                      </div>

                      <div className="mt-2 flex flex-wrap items-center gap-3 text-xs">
                        <div className="flex items-center gap-1.5">
                          <span className="text-[#94a3b8]">Team A:</span>
                          {team0.map((p) => (
                            <span key={p.participantUid} className="inline-flex items-center gap-1 rounded bg-[#070d18] px-1.5 py-0.5">
                              <AvatarBadge avatarId={p.avatar} username={p.username} size={16} />
                              <span className="text-white">{p.username}</span>
                              {p.isBot && <span className="text-[10px] text-sky-300">BOT</span>}
                            </span>
                          ))}
                        </div>
                        <span className="text-[#475569]">vs</span>
                        <div className="flex items-center gap-1.5">
                          <span className="text-[#94a3b8]">Team B:</span>
                          {team1.map((p) => (
                            <span key={p.participantUid} className="inline-flex items-center gap-1 rounded bg-[#070d18] px-1.5 py-0.5">
                              <AvatarBadge avatarId={p.avatar} username={p.username} size={16} />
                              <span className="text-white">{p.username}</span>
                              {p.isBot && <span className="text-[10px] text-sky-300">BOT</span>}
                            </span>
                          ))}
                        </div>
                      </div>

                      {expanded && (
                        <div className="mt-2.5 grid gap-1.5 border-t border-white/10 pt-2 text-xs sm:grid-cols-2">
                          {m.participants.map((p) => (
                            <div
                              key={p.participantUid}
                              className="flex items-center justify-between rounded bg-[#070d18] px-2.5 py-1.5"
                            >
                              <span>
                                <strong>{p.username}</strong>{" "}
                                {p.deckName && <span className="text-[#94a3b8]">({p.deckName})</span>}
                              </span>
                              <span className="capitalize text-[#e5bd65]">{p.personalResult}</span>
                            </div>
                          ))}
                        </div>
                      )}
                    </div>
                  );
                })}
              </div>
            )}
          </section>
        </div>
      </div>
    </div>
  );
}
