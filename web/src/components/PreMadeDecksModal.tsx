import { useMemo, useState } from "react";
import { playDeckCodeSound, playDeckSelectSound, playUiClickSound } from "../../../packages/duel-interface";
import { encodeDeckCode, formatPlainTextDeck } from "../deckCode";
import type { CardInfo, PremadeDeckTemplate } from "../types";

interface PreMadeDecksModalProps {
  templates: PremadeDeckTemplate[];
  cardMap: Map<string, CardInfo>;
  onClose: () => void;
  onSaveCopy?: (name: string, cards: string[], makeActive?: boolean) => Promise<void> | void;
  onUseInBuilder?: (name: string, cards: string[]) => void;
}

const CIV_COLORS: Record<string, string> = {
  Fire: "bg-red-500/20 text-red-200 border-red-400/35",
  Water: "bg-sky-500/20 text-sky-200 border-sky-400/35",
  Nature: "bg-emerald-500/20 text-emerald-200 border-emerald-400/35",
  Light: "bg-amber-400/20 text-amber-100 border-amber-300/40",
  Darkness: "bg-purple-500/20 text-purple-200 border-purple-400/35",
};

export function PreMadeDecksModal({
  templates,
  cardMap,
  onClose,
  onSaveCopy,
  onUseInBuilder,
}: PreMadeDecksModalProps) {
  const [civFilter, setCivFilter] = useState<string>("all");
  const [statusFilter, setStatusFilter] = useState<string>("all");
  const [selectedId, setSelectedId] = useState<string>(() => templates[0]?.id ?? "");
  const [notice, setNotice] = useState<string>("");
  const [saving, setSaving] = useState(false);

  const filtered = useMemo(() => {
    return templates.filter((t) => {
      if (civFilter !== "all" && !t.civilizations.includes(civFilter)) return false;
      if (statusFilter !== "all" && t.status !== statusFilter) return false;
      return true;
    });
  }, [templates, civFilter, statusFilter]);

  const selected = filtered.find((t) => t.id === selectedId) ?? filtered[0] ?? templates[0];

  const manaCurve = useMemo(() => {
    const bins = [0, 0, 0, 0, 0, 0, 0]; // 1..6, 7+
    if (!selected) return bins;
    for (const entry of selected.entries) {
      const info = cardMap.get(entry.uid);
      const cost = info?.manaCost ?? 3;
      const idx = Math.min(6, Math.max(0, cost - 1));
      bins[idx] += entry.count;
    }
    return bins;
  }, [selected, cardMap]);

  const maxBin = Math.max(1, ...manaCurve);

  const handleCopyCode = async () => {
    if (!selected) return;
    try {
      const code = encodeDeckCode(selected.name, selected.cards);
      await navigator.clipboard.writeText(code);
      playDeckCodeSound(false);
      setNotice(`Copied DM1 deck code for "${selected.name}"!`);
    } catch {
      setNotice("Could not access clipboard.");
    }
  };

  const handleCopyText = async () => {
    if (!selected) return;
    try {
      await navigator.clipboard.writeText(formatPlainTextDeck(selected.name, selected.cards, cardMap));
      playDeckCodeSound(false);
      setNotice(`Copied readable card list for "${selected.name}"!`);
    } catch {
      setNotice("Could not access clipboard.");
    }
  };

  const handleSaveCopy = async (makeActive: boolean) => {
    if (!selected || !onSaveCopy) return;
    setSaving(true);
    try {
      await onSaveCopy(selected.name, selected.cards, makeActive);
      playDeckSelectSound();
      setNotice(makeActive ? `Saved & set "${selected.name}" as active deck!` : `Saved copy to My Decks!`);
    } catch {
      setNotice("Could not save deck copy.");
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="fixed inset-0 z-[1400] flex items-center justify-center bg-black/75 p-4 backdrop-blur-sm">
      <div className="flex max-h-[90vh] w-full max-w-5xl flex-col overflow-hidden rounded-xl border border-[#24364d] bg-[#0d1525] text-[#e2e8f0] shadow-2xl">
        <div className="flex items-center justify-between border-b border-[#24364d] px-5 py-3.5">
          <div>
            <h2 className="text-lg font-bold text-[#f2d282]">Pre-Made Deck Library</h2>
            <p className="text-xs text-[#94a3b8]">
              11 playable 40-card classic theme, adapted, and custom decks ready to duel or customize.
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Close library"
            className="rounded-lg border border-[#24364d] px-2.5 py-1 text-xs text-[#94a3b8] hover:text-white"
          >
            ✕
          </button>
        </div>

        <div className="flex flex-wrap items-center gap-2 border-b border-[#24364d] bg-[#09101d] px-5 py-2.5 text-xs">
          <span className="text-[#94a3b8]">Civilization:</span>
          {["all", "Fire", "Water", "Nature", "Light", "Darkness"].map((c) => (
            <button
              key={c}
              type="button"
              onClick={() => {
                playUiClickSound();
                setCivFilter(c);
              }}
              className={`rounded-md border px-2.5 py-1 capitalize ${
                civFilter === c
                  ? "border-[#e5bd65] bg-[#e5bd65]/15 text-[#f2d282]"
                  : "border-[#24364d] text-[#94a3b8] hover:text-white"
              }`}
            >
              {c}
            </button>
          ))}
          <span className="ml-auto text-[#94a3b8]">Origin:</span>
          <select
            value={statusFilter}
            onChange={(e) => setStatusFilter(e.target.value)}
            className="rounded-md border border-[#24364d] bg-[#070d18] px-2.5 py-1 text-xs text-white"
          >
            <option value="all">All ({templates.length})</option>
            <option value="official">Official Theme Decks</option>
            <option value="adapted">Adapted Lists</option>
            <option value="custom">Custom Balanced</option>
          </select>
        </div>

        <div className="grid min-h-0 flex-1 grid-cols-1 md:grid-cols-12">
          <div className="overflow-y-auto border-b border-[#24364d] p-3 md:col-span-5 md:border-r md:border-b-0">
            <div className="space-y-2">
              {filtered.map((deck) => {
                const active = selected?.id === deck.id;
                return (
                  <button
                    key={deck.id}
                    type="button"
                    onClick={() => {
                      playDeckSelectSound();
                      setSelectedId(deck.id);
                      setNotice("");
                    }}
                    className={`w-full rounded-lg border p-3 text-left transition ${
                      active
                        ? "border-[#e5bd65] bg-[#16233a]"
                        : "border-[#24364d] bg-[#070d18]/80 hover:border-white/25"
                    }`}
                  >
                    <div className="flex items-start justify-between gap-2">
                      <div className="font-semibold text-white">{deck.name}</div>
                      <span
                        className={`rounded px-1.5 py-0.5 text-[10px] font-semibold uppercase ${
                          deck.status === "official"
                            ? "bg-amber-500/15 text-amber-200"
                            : deck.status === "adapted"
                              ? "bg-indigo-500/20 text-indigo-200"
                              : "bg-teal-500/20 text-teal-200"
                        }`}
                      >
                        {deck.status}
                      </span>
                    </div>
                    <div className="mt-1.5 flex flex-wrap items-center gap-1.5">
                      {deck.civilizations.map((civ) => (
                        <span
                          key={civ}
                          className={`rounded border px-1.5 py-0.5 text-[10px] font-medium ${CIV_COLORS[civ] ?? "border-white/20 text-white"}`}
                        >
                          {civ}
                        </span>
                      ))}
                      <span className="ml-auto text-[11px] capitalize text-[#94a3b8]">
                        {deck.difficulty} · {deck.playstyle}
                      </span>
                    </div>
                  </button>
                );
              })}
            </div>
          </div>

          {selected && (
            <div className="flex min-h-0 flex-col overflow-y-auto p-5 md:col-span-7">
              <div className="flex flex-wrap items-start justify-between gap-2">
                <div>
                  <h3 className="text-xl font-bold text-[#f2d282]">{selected.name}</h3>
                  <p className="mt-1 text-xs text-[#cbd5e1]">{selected.description}</p>
                </div>
                <span className="rounded-md border border-[#24364d] bg-[#070d18] px-2.5 py-1 text-xs font-semibold text-[#38d5ff]">
                  40 Cards
                </span>
              </div>

              {selected.adaptationNotes && (
                <div className="mt-3 rounded-lg border border-indigo-400/30 bg-indigo-950/30 px-3 py-2 text-xs text-indigo-100">
                  <strong>Adaptation Note:</strong> {selected.adaptationNotes}
                </div>
              )}

              <div className="mt-4">
                <div className="mb-1.5 flex items-center justify-between text-xs text-[#94a3b8]">
                  <span>Mana Curve</span>
                  <span>
                    {selected.sourceUrl && (
                      <a
                        href={selected.sourceUrl}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="text-[#38d5ff] hover:underline"
                      >
                        Deck Wiki Reference ↗
                      </a>
                    )}
                  </span>
                </div>
                <div className="grid grid-cols-7 items-end gap-2 rounded-lg border border-[#24364d] bg-[#070d18] p-3 h-24">
                  {manaCurve.map((count, i) => (
                    <div key={i} className="flex h-full flex-col items-center justify-end gap-1">
                      <span className="text-[10px] text-[#94a3b8]">{count}</span>
                      <div
                        className="w-full rounded-t bg-gradient-to-t from-[#38d5ff]/50 to-[#e5bd65]/80"
                        style={{ height: `${Math.max(8, Math.round((count / maxBin) * 52))}%` }}
                      />
                      <span className="text-[10px] font-semibold text-[#cbd5e1]">
                        {i === 6 ? "7+" : i + 1}
                      </span>
                    </div>
                  ))}
                </div>
              </div>

              <div className="mt-4 flex-1">
                <div className="mb-1.5 text-xs font-medium text-[#94a3b8]">Card Breakdown</div>
                <div className="grid grid-cols-1 gap-1 sm:grid-cols-2">
                  {selected.entries.map((entry) => {
                    const info = cardMap.get(entry.uid);
                    return (
                      <div
                        key={entry.uid}
                        className="flex items-center justify-between rounded border border-[#24364d]/70 bg-[#070d18]/75 px-2.5 py-1 text-xs"
                      >
                        <span className="truncate pr-2 text-white">
                          <span className="mr-1.5 font-bold text-[#e5bd65]">{entry.count}×</span>
                          {entry.name}
                        </span>
                        <span className="shrink-0 text-[10px] text-[#94a3b8]">
                          {info ? `${info.manaCost}m` : ""}
                        </span>
                      </div>
                    );
                  })}
                </div>
              </div>

              {notice && (
                <div className="mt-3 rounded border border-emerald-400/35 bg-emerald-950/40 px-3 py-1.5 text-xs text-emerald-200">
                  {notice}
                </div>
              )}

              <div className="mt-4 flex flex-wrap gap-2 border-t border-[#24364d] pt-3">
                {onSaveCopy && (
                  <>
                    <button
                      type="button"
                      disabled={saving}
                      onClick={() => handleSaveCopy(true)}
                      className="rounded-lg bg-[#e5bd65] px-4 py-2 text-xs font-bold text-[#08101c] hover:bg-[#f2d282] disabled:opacity-50"
                    >
                      Save & Activate Deck
                    </button>
                    <button
                      type="button"
                      disabled={saving}
                      onClick={() => handleSaveCopy(false)}
                      className="rounded-lg border border-[#38d5ff]/40 bg-[#38d5ff]/10 px-3 py-2 text-xs font-semibold text-[#38d5ff] hover:bg-[#38d5ff]/20"
                    >
                      Copy to My Decks
                    </button>
                  </>
                )}
                {onUseInBuilder && (
                  <button
                    type="button"
                    onClick={() => {
                      playDeckSelectSound();
                      onUseInBuilder(selected.name, selected.cards);
                      onClose();
                    }}
                    className="rounded-lg border border-[#24364d] px-3 py-2 text-xs font-semibold text-white hover:bg-white/5"
                  >
                    Open in Builder
                  </button>
                )}
                <button
                  type="button"
                  onClick={handleCopyCode}
                  className="rounded-lg border border-[#24364d] px-3 py-2 text-xs text-[#cbd5e1] hover:bg-white/5"
                >
                  Copy DM1: Code
                </button>
                <button
                  type="button"
                  onClick={handleCopyText}
                  className="rounded-lg border border-[#24364d] px-3 py-2 text-xs text-[#cbd5e1] hover:bg-white/5"
                >
                  Copy Card List
                </button>
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
