import { useEffect, useMemo, useState } from "react";
import {
  getBattleAudio,
  cardImageUrl,
  playDeckCodeSound,
  playDeckSelectSound,
  type BattleSoundKind,
} from "../../../packages/duel-interface";
import { api, errorMessage } from "../api";
import { decodeDeckCode, encodeDeckCode, formatPlainTextDeck } from "../deckCode";
import {
  loadActiveDeckId,
  loadDecks,
  makeId,
  saveActiveDeckId,
  saveDecks,
} from "../storage";
import type { CardInfo, Deck, PremadeDeckTemplate } from "../types";
import { PreMadeDecksModal } from "./PreMadeDecksModal";

const DECK_SIZE = 40;
const MAX_COPIES = 4;
const CIVILIZATIONS = ["Fire", "Water", "Light", "Darkness", "Nature"];

const CIV_CLASSES: Record<string, string> = {
  fire: "border-red-400/35 bg-red-400/12 text-red-300",
  water: "border-sky-400/35 bg-sky-400/12 text-sky-300",
  light: "border-amber-300/35 bg-amber-300/12 text-amber-200",
  darkness: "border-violet-400/35 bg-violet-400/12 text-violet-300",
  nature: "border-emerald-400/35 bg-emerald-400/12 text-emerald-300",
};

function civClass(civilization: string): string {
  return (
    CIV_CLASSES[civilization.trim().toLowerCase()] ??
    "border-slate-500/30 bg-slate-500/10 text-slate-300"
  );
}

function formatCiv(civilization: string): string {
  const lower = civilization.trim().toLowerCase();
  return lower ? lower.charAt(0).toUpperCase() + lower.slice(1) : "";
}

interface BuilderState {
  decks: Deck[];
  activeId: string;
}

function initialBuilder(initialDeck: string[]): BuilderState {
  const saved = loadDecks();
  if (saved.length === 0) {
    const deck: Deck = {
      id: makeId(),
      name: "My deck",
      cards: [...initialDeck],
    };
    return { decks: [deck], activeId: deck.id };
  }

  const activeId = loadActiveDeckId();
  const decks = saved.map((deck) => ({ ...deck, cards: [...deck.cards] }));
  const current = decks.find((deck) => deck.id === activeId) ?? decks[0];
  if (initialDeck.length === DECK_SIZE && current.cards.length === 0) {
    current.cards = [...initialDeck];
  }
  return { decks, activeId: current.id };
}

function randomizedDeck(cards: CardInfo[]): string[] {
  const pool: string[] = [];
  for (const card of cards) {
    for (let copy = 0; copy < MAX_COPIES; copy += 1) pool.push(card.uid);
  }
  if (pool.length < DECK_SIZE) {
    throw new Error("The card catalog is too small to build a 40-card deck.");
  }
  for (let index = pool.length - 1; index > 0; index -= 1) {
    const randomIndex = Math.floor(Math.random() * (index + 1));
    [pool[index], pool[randomIndex]] = [pool[randomIndex], pool[index]];
  }
  return pool.slice(0, DECK_SIZE);
}

interface DeckBuilderProps {
  cards: CardInfo[];
  initialDeck: string[];
  templates?: PremadeDeckTemplate[];
  onSave: (cards: string[], name?: string) => Promise<void>;
  onClose: () => void;
}

export function DeckBuilder({
  cards,
  initialDeck,
  templates: initialTemplates,
  onSave,
  onClose,
}: DeckBuilderProps) {
  const [builder, setBuilder] = useState<BuilderState>(() =>
    initialBuilder(initialDeck),
  );
  const [search, setSearch] = useState("");
  const [civilization, setCivilization] = useState("all");
  const [cardType, setCardType] = useState("all");
  const [sort, setSort] = useState<"name" | "cost" | "civilization">("name");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [templates, setTemplates] = useState<PremadeDeckTemplate[]>(initialTemplates ?? []);
  const [showPremade, setShowPremade] = useState(false);
  const [showImport, setShowImport] = useState(false);
  const [importInput, setImportInput] = useState("");

  const current =
    builder.decks.find((deck) => deck.id === builder.activeId) ?? builder.decks[0];

  useEffect(() => {
    saveDecks(builder.decks);
    saveActiveDeckId(builder.activeId);
  }, [builder]);

  const cardsById = useMemo(
    () => new Map(cards.map((card) => [card.uid, card])),
    [cards],
  );

  const counts = useMemo(() => {
    const result = new Map<string, number>();
    for (const uid of current.cards) {
      result.set(uid, (result.get(uid) ?? 0) + 1);
    }
    return result;
  }, [current.cards]);

  const visibleCards = useMemo(() => {
    const query = search.trim().toLowerCase();
    const filtered = cards.filter((card) => {
      if (
        civilization !== "all" &&
        !(card.civilizations ?? []).some(
          (c) => c.trim().toLowerCase() === civilization.toLowerCase(),
        )
      ) {
        return false;
      }
      if (cardType !== "all" && card.type !== cardType) return false;
      if (!query) return true;
      return (
        card.name.toLowerCase().includes(query) ||
        (card.text ?? "").toLowerCase().includes(query)
      );
    });

    const sorted = [...filtered];
    if (sort === "cost") {
      sorted.sort(
        (left, right) =>
          left.manaCost - right.manaCost ||
          left.name.localeCompare(right.name),
      );
    } else if (sort === "civilization") {
      sorted.sort(
        (left, right) =>
          (left.civilizations?.[0] ?? "").localeCompare(
            right.civilizations?.[0] ?? "",
          ) || left.name.localeCompare(right.name),
      );
    } else {
      sorted.sort((left, right) => left.name.localeCompare(right.name));
    }
    return sorted;
  }, [cards, civilization, cardType, search, sort]);

  const groupedDeck = useMemo(() => {
    const entries = new Map<string, number>();
    for (const uid of current.cards) {
      entries.set(uid, (entries.get(uid) ?? 0) + 1);
    }
    return [...entries.entries()]
      .map(([uid, count]) => ({ uid, count, card: cardsById.get(uid) }))
      .sort((left, right) =>
        (left.card?.name ?? left.uid).localeCompare(
          right.card?.name ?? right.uid,
        ),
      );
  }, [current.cards, cardsById]);

  const civCounts = useMemo(() => {
    const result: Record<string, number> = {};
    for (const uid of current.cards) {
      const card = cardsById.get(uid);
      for (const civ of card?.civilizations ?? []) {
        const key = civ.trim().toLowerCase();
        result[key] = (result[key] ?? 0) + 1;
      }
    }
    return result;
  }, [current.cards, cardsById]);

  const unknownCards = groupedDeck.filter((entry) => !entry.card).length;
  const overCopied = groupedDeck.some((entry) => entry.count > MAX_COPIES);
  const ready =
    current.cards.length === DECK_SIZE && unknownCards === 0 && !overCopied;

  const updateCurrent = (update: (deck: Deck) => Deck) => {
    setBuilder((previous) => ({
      ...previous,
      decks: previous.decks.map((deck) =>
        deck.id === previous.activeId ? update(deck) : deck,
      ),
    }));
  };

  const setCards = (next: string[]) => {
    updateCurrent((deck) => ({ ...deck, cards: next }));
  };

  const playSound = (kind: BattleSoundKind) => {
    const audio = getBattleAudio();
    audio.unlock();
    audio.play(kind);
  };

  const addCard = (uid: string) => {
    if (current.cards.length >= DECK_SIZE) return;
    if ((counts.get(uid) ?? 0) >= MAX_COPIES) return;
    playSound("deck_add");
    setCards([...current.cards, uid]);
  };

  const removeCard = (uid: string) => {
    const index = current.cards.lastIndexOf(uid);
    if (index < 0) return;
    const next = [...current.cards];
    next.splice(index, 1);
    playSound("deck_remove");
    setCards(next);
  };

  const newDeck = () => {
    playSound("ui_click");
    const deck: Deck = {
      id: makeId(),
      name: `Deck ${builder.decks.length + 1}`,
      cards: [],
    };
    setBuilder((previous) => ({
      decks: [...previous.decks, deck],
      activeId: deck.id,
    }));
  };

  const deleteDeck = () => {
    if (builder.decks.length <= 1) return;
    playSound("ui_click");
    if (!window.confirm(`Delete "${current.name}"?`)) return;
    const remaining = builder.decks.filter(
      (deck) => deck.id !== builder.activeId,
    );
    playSound("deck_remove");
    setBuilder({ decks: remaining, activeId: remaining[0].id });
  };

  const randomize = () => {
    try {
      setCards(randomizedDeck(cards));
      playSound("deck_add");
      setError(null);
    } catch (err) {
      setError(errorMessage(err));
    }
  };

  const save = async () => {
    if (!ready) return;
    playSound("ui_click");
    setSaving(true);
    setError(null);
    setNotice(null);
    try {
      await onSave(current.cards, current.name);
      playSound("deck_save");
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setSaving(false);
    }
  };

  const openPremadeLibrary = async () => {
    playSound("ui_click");
    if (templates.length === 0) {
      try {
        const list = await api.deckTemplates();
        setTemplates(list);
      } catch (err) {
        setError(errorMessage(err));
        return;
      }
    }
    setShowPremade(true);
  };

  const handleExportCode = async () => {
    if (!ready) {
      setError("Complete a 40-card legal deck before exporting a DM1 code.");
      return;
    }
    try {
      const code = encodeDeckCode(current.name, current.cards);
      await navigator.clipboard.writeText(code);
      playDeckCodeSound(false);
      setError(null);
      setNotice(`Copied DM1: code for "${current.name}" to clipboard.`);
    } catch (err) {
      setError(errorMessage(err));
    }
  };

  const handleExportText = async () => {
    try {
      await navigator.clipboard.writeText(
        formatPlainTextDeck(current.name, current.cards, cardsById),
      );
      playDeckCodeSound(false);
      setError(null);
      setNotice("Copied readable card list to clipboard.");
    } catch (err) {
      setError(errorMessage(err));
    }
  };

  const handleImportSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    setNotice(null);
    try {
      const decoded = decodeDeckCode(importInput);
      const unknown = decoded.cards.filter((uid) => !cardsById.has(uid));
      if (unknown.length > 0) {
        throw new Error(`Deck code contains unsupported card UUID: ${unknown[0]}`);
      }
      const imported: Deck = {
        id: makeId(),
        name: decoded.name || "Imported Deck",
        cards: decoded.cards,
      };
      setBuilder((previous) => ({
        decks: [...previous.decks, imported],
        activeId: imported.id,
      }));
      playDeckCodeSound(true);
      setImportInput("");
      setShowImport(false);
      setNotice(`Imported "${imported.name}" (${imported.cards.length} cards).`);
    } catch (err) {
      setError(errorMessage(err));
    }
  };

  const missing = DECK_SIZE - current.cards.length;

  return (
    <div className="fixed inset-0 z-[1300] flex flex-col bg-[#060910] text-[#f0f4ff]">
      <header className="flex flex-wrap items-center gap-2 border-b border-[#24364d] bg-[#0b1322] px-3 py-2.5 sm:px-5">
        <div className="mr-auto flex items-center gap-2">
          <span className="dm-font-display text-sm font-bold tracking-wider text-[#38d5ff]">
            Deck Builder
          </span>
          <span className="rounded-full border border-[#24364d] bg-[#060910]/80 px-2 py-0.5 text-xs font-semibold text-[#cbd5e1]">
            {current.cards.length}/{DECK_SIZE}
          </span>
        </div>

        <select
          aria-label="Saved deck"
          value={builder.activeId}
          onChange={(event) => {
            playSound("ui_click");
            setBuilder((previous) => ({
              ...previous,
              activeId: event.target.value,
            }));
          }}
          className="dm-home-input max-w-[44vw] cursor-pointer px-2.5 py-1.5 text-xs sm:max-w-[15rem] sm:text-sm"
        >
          {builder.decks.map((deck) => (
            <option key={deck.id} value={deck.id}>
              {deck.name} ({deck.cards.length})
            </option>
          ))}
        </select>

        <button
          type="button"
          onClick={newDeck}
          className="dm-home-btn-secondary cursor-pointer px-2.5 py-1.5 text-xs font-semibold sm:text-sm"
        >
          New
        </button>
        <button
          type="button"
          onClick={deleteDeck}
          disabled={builder.decks.length <= 1}
          className="cursor-pointer rounded-[7px] border border-[#b91c24]/50 bg-[#b91c24]/12 px-2.5 py-1.5 text-xs font-semibold text-red-200 transition hover:bg-[#b91c24]/25 disabled:cursor-not-allowed disabled:opacity-40 sm:text-sm"
        >
          Delete
        </button>
        <button
          type="button"
          onClick={openPremadeLibrary}
          className="dm-home-btn-secondary cursor-pointer px-2.5 py-1.5 text-xs font-semibold text-[#e5bd65] sm:text-sm"
        >
          Pre-Made Decks
        </button>
        <button
          type="button"
          onClick={() => {
            playSound("ui_click");
            setShowImport((v) => !v);
          }}
          className="dm-home-btn-secondary cursor-pointer px-2.5 py-1.5 text-xs font-semibold text-[#38d5ff] sm:text-sm"
        >
          Import DM1:
        </button>
        <button
          type="button"
          onClick={handleExportCode}
          className="dm-home-btn-secondary cursor-pointer px-2.5 py-1.5 text-xs font-semibold sm:text-sm"
        >
          Export DM1:
        </button>
        <button
          type="button"
          onClick={handleExportText}
          className="dm-home-btn-secondary cursor-pointer px-2.5 py-1.5 text-xs font-semibold sm:text-sm"
        >
          Copy Text
        </button>
        <button
          type="button"
          onClick={randomize}
          className="dm-home-btn-secondary cursor-pointer px-2.5 py-1.5 text-xs font-semibold text-[#38d5ff] sm:text-sm"
        >
          Random 40
        </button>
        <button
          type="button"
          onClick={() => {
            playSound("deck_remove");
            setCards([]);
          }}
          className="dm-home-btn-secondary cursor-pointer px-2.5 py-1.5 text-xs font-semibold sm:text-sm"
        >
          Clear
        </button>
        <button
          type="button"
          onClick={() => {
            playSound("ui_click");
            onClose();
          }}
          className="cursor-pointer rounded-[7px] border border-[#24364d] bg-[#101b2d] px-3 py-1.5 text-xs font-semibold text-[#f0f4ff] transition hover:border-[#38d5ff]/50 sm:text-sm"
        >
          Close
        </button>
      </header>

      <div className="flex min-h-0 flex-1 flex-col lg:flex-row">
        <section className="custom-scrollbar min-h-0 flex-1 overflow-y-auto p-3 sm:p-4">
          <div className="mb-3 grid gap-2 md:grid-cols-[minmax(0,1fr)_auto_auto_auto]">
            <input
              value={search}
              onChange={(event) => setSearch(event.target.value)}
              placeholder="Search by name or rules text…"
              aria-label="Search cards"
              className="dm-home-input px-3 py-2 text-sm"
            />
            <select
              aria-label="Civilization filter"
              value={civilization}
              onChange={(event) => {
                playSound("ui_click");
                setCivilization(event.target.value);
              }}
              className="dm-home-input cursor-pointer px-2.5 py-2 text-sm"
            >
              <option value="all">All civilizations</option>
              {CIVILIZATIONS.map((civ) => (
                <option key={civ} value={civ}>
                  {civ}
                </option>
              ))}
            </select>
            <select
              aria-label="Card type filter"
              value={cardType}
              onChange={(event) => {
                playSound("ui_click");
                setCardType(event.target.value);
              }}
              className="dm-home-input cursor-pointer px-2.5 py-2 text-sm"
            >
              <option value="all">All types</option>
              <option value="Creature">Creatures</option>
              <option value="Spell">Spells</option>
            </select>
            <select
              aria-label="Sort cards"
              value={sort}
              onChange={(event) => {
                playSound("ui_click");
                setSort(event.target.value as "name" | "cost" | "civilization");
              }}
              className="dm-home-input cursor-pointer px-2.5 py-2 text-sm"
            >
              <option value="name">Sort: name</option>
              <option value="cost">Sort: cost</option>
              <option value="civilization">Sort: civilization</option>
            </select>
          </div>

          <p className="mb-2 text-xs text-[#64748b]">
            Showing {visibleCards.length} card
            {visibleCards.length === 1 ? "" : "s"} · Max {MAX_COPIES} copies per
            card
          </p>

          <div className="grid grid-cols-1 gap-2 pb-6 sm:grid-cols-2 2xl:grid-cols-3">
            {visibleCards.map((card) => {
              const count = counts.get(card.uid) ?? 0;
              const canAdd =
                count < MAX_COPIES && current.cards.length < DECK_SIZE;
              return (
                <article
                  key={card.uid}
                  className="flex min-w-0 items-start gap-2.5 rounded-lg border border-[#24364d] bg-[#0b1322]/90 p-2.5 transition-colors hover:border-[#38d5ff]/35"
                >
                  <div
                    className={`relative h-[76px] w-[54px] shrink-0 overflow-hidden rounded-md border bg-[#060910] ${civClass(
                      card.civilizations?.[0] ?? "",
                    )}`}
                  >
                    <div
                      aria-hidden="true"
                      className="absolute inset-0 flex flex-col items-center justify-center"
                    >
                      <span className="text-xl font-black leading-none">
                        {card.manaCost}
                      </span>
                      <span className="mt-1 px-1 text-center text-[8px] font-semibold uppercase leading-tight tracking-wide opacity-80">
                        {card.type}
                      </span>
                    </div>
                    <img
                      src={cardImageUrl(card.uid)}
                      alt=""
                      loading="lazy"
                      className="absolute inset-0 h-full w-full object-cover"
                      onError={(event) => {
                        event.currentTarget.style.display = "none";
                      }}
                    />
                  </div>

                  <div className="min-w-0 flex-1">
                    <div className="flex items-start gap-2">
                      <div className="min-w-0 flex-1">
                        <h3 className="truncate text-sm font-semibold text-[#f0f4ff]">
                          {card.name}
                        </h3>
                        <div className="mt-0.5 flex flex-wrap items-center gap-1 text-[10px]">
                          <span className="rounded bg-[#101b2d] px-1.5 py-0.5 text-[#cbd5e1]">
                            {card.manaCost} mana
                          </span>
                          <span className="rounded bg-[#101b2d] px-1.5 py-0.5 text-[#94a3b8]">
                            {card.type}
                          </span>
                          {(card.civilizations ?? []).map((civ) => (
                            <span
                              key={civ}
                              className={`rounded border px-1 py-0.5 ${civClass(civ)}`}
                            >
                              {formatCiv(civ)}
                            </span>
                          ))}
                        </div>
                      </div>

                      <div className="flex shrink-0 items-center gap-1">
                        <button
                          type="button"
                          aria-label={`Remove one ${card.name}`}
                          onClick={() => removeCard(card.uid)}
                          disabled={count === 0}
                          className="size-8 cursor-pointer rounded-md border border-[#24364d] bg-[#060910]/80 text-sm font-bold text-[#cbd5e1] transition hover:border-[#38d5ff]/40 disabled:cursor-not-allowed disabled:opacity-30"
                        >
                          −
                        </button>
                        <span className="w-4 text-center text-xs font-semibold text-[#cbd5e1]">
                          {count}
                        </span>
                        <button
                          type="button"
                          aria-label={`Add one ${card.name}`}
                          onClick={() => addCard(card.uid)}
                          disabled={!canAdd}
                          className="size-8 cursor-pointer rounded-md border border-[#00b8f0]/40 bg-[#00b8f0]/14 text-sm font-bold text-[#38d5ff] transition hover:bg-[#00b8f0]/24 disabled:cursor-not-allowed disabled:opacity-30"
                        >
                          +
                        </button>
                      </div>
                    </div>

                    <p className="mt-1 line-clamp-2 text-[11px] leading-snug text-[#64748b]">
                      {card.text || "No rules text available."}
                    </p>
                  </div>
                </article>
              );
            })}
          </div>

          {visibleCards.length === 0 && (
            <div className="rounded-lg border border-[#24364d] bg-[#0b1322]/70 p-6 text-center text-sm text-[#94a3b8]">
              No cards match those filters.
            </div>
          )}
        </section>

        <aside className="custom-scrollbar flex max-h-[42dvh] shrink-0 flex-col overflow-y-auto border-t border-[#24364d] bg-[#0b1322] p-3 sm:p-4 lg:max-h-none lg:w-[360px] lg:border-l lg:border-t-0">
          <label
            htmlFor="deck-name"
            className="text-[11px] font-semibold uppercase tracking-[0.14em] text-[#94a3b8]"
          >
            Deck Name
          </label>
          <input
            id="deck-name"
            value={current.name}
            onChange={(event) =>
              updateCurrent((deck) => ({
                ...deck,
                name: event.target.value.slice(0, 50),
              }))
            }
            className="dm-home-input mt-1.5 w-full px-3 py-2 text-sm"
          />

          <div className="mt-3 rounded-lg border border-[#24364d] bg-[#060910]/65 p-3">
            <div className="flex items-end justify-between">
              <span className="text-2xl font-black text-[#f0f4ff]">
                {current.cards.length}
                <span className="text-sm font-medium text-[#64748b]">/40</span>
              </span>
              <span className="text-xs text-[#94a3b8]">
                {ready ? "Ready" : missing > 0 ? `${missing} to go` : "Check deck"}
              </span>
            </div>
            <div className="mt-2 h-2 overflow-hidden rounded-full bg-[#101b2d]">
              <div
                className={`h-full rounded-full transition-all ${
                  ready ? "bg-emerald-400" : "bg-[#00b8f0]"
                }`}
                style={{
                  width: `${Math.min(100, (current.cards.length / DECK_SIZE) * 100)}%`,
                }}
              />
            </div>
            <div className="mt-2 flex flex-wrap gap-1.5 text-[10px]">
              {CIVILIZATIONS.map((civ) => (
                <span
                  key={civ}
                  className={`rounded border px-1.5 py-0.5 ${civClass(civ)}`}
                >
                  {civ.slice(0, 1)} {civCounts[civ.toLowerCase()] ?? 0}
                </span>
              ))}
            </div>
          </div>

          {notice && (
            <div className="mt-3 rounded-lg border border-emerald-400/35 bg-emerald-400/10 px-3 py-2 text-xs text-emerald-200">
              {notice}
            </div>
          )}
          {showImport && (
            <form onSubmit={handleImportSubmit} className="mt-3 space-y-2 rounded-lg border border-[#38d5ff]/40 bg-[#070d18] p-2.5">
              <label className="block text-[11px] font-semibold text-[#38d5ff]">
                Paste DM1: Deck Code
              </label>
              <textarea
                rows={2}
                value={importInput}
                onChange={(e) => setImportInput(e.target.value)}
                placeholder="DM1:..."
                className="dm-home-input w-full px-2 py-1.5 font-mono text-xs"
              />
              <div className="flex gap-2">
                <button
                  type="submit"
                  className="flex-1 rounded bg-[#38d5ff] py-1 text-xs font-bold text-[#06101f]"
                >
                  Import Deck
                </button>
                <button
                  type="button"
                  onClick={() => setShowImport(false)}
                  className="rounded border border-[#24364d] px-2.5 py-1 text-xs text-[#94a3b8]"
                >
                  Cancel
                </button>
              </div>
            </form>
          )}
          {error && (
            <div
              role="alert"
              className="mt-3 rounded-lg border border-[#b91c24]/60 bg-[#b91c24]/15 px-3 py-2 text-xs text-red-200"
            >
              {error}
            </div>
          )}

          <button
            type="button"
            onClick={save}
            disabled={!ready || saving}
            className="mt-3 w-full cursor-pointer rounded-[7px] border border-emerald-400/50 bg-emerald-500 px-4 py-2.5 text-sm font-bold text-[#04111f] transition hover:bg-emerald-400 disabled:cursor-not-allowed disabled:border-[#24364d] disabled:bg-[#101b2d] disabled:text-[#64748b]"
          >
            {saving ? "Saving…" : ready ? "Save & Ready" : "Fill the deck to save"}
          </button>

          {unknownCards > 0 && (
            <p className="mt-2 text-xs text-[#e5bd65]">
              This deck contains cards the server no longer offers. Remove the
              highlighted entries before saving.
            </p>
          )}
          {overCopied && (
            <p className="mt-2 text-xs text-[#e5bd65]">
              One or more cards exceed the {MAX_COPIES}-copy limit.
            </p>
          )}

          <h3 className="mt-5 text-[11px] font-semibold uppercase tracking-[0.14em] text-[#94a3b8]">
            Cards in Deck
          </h3>
          <div className="mt-2 space-y-1.5 pb-4">
            {groupedDeck.length === 0 && (
              <p className="rounded-lg border border-dashed border-[#24364d] px-3 py-6 text-center text-xs text-[#64748b]">
                Add cards from the catalog to begin.
              </p>
            )}
            {groupedDeck.map((entry) => (
              <div
                key={entry.uid}
                className={`flex items-center gap-2 rounded-lg border px-2.5 py-1.5 ${
                  entry.card
                    ? "border-[#24364d] bg-[#060910]/55"
                    : "border-[#e5bd65]/40 bg-[#e5bd65]/10"
                }`}
              >
                <span className="w-6 shrink-0 text-center text-xs font-bold text-[#38d5ff]">
                  {entry.count}×
                </span>
                <span className="min-w-0 flex-1 truncate text-xs text-[#f0f4ff]">
                  {entry.card?.name ?? `Unknown card (${entry.uid.slice(0, 8)}…)`}
                </span>
                <button
                  type="button"
                  aria-label={`Remove ${entry.card?.name ?? "card"}`}
                  onClick={() => removeCard(entry.uid)}
                  className="cursor-pointer rounded-md px-1.5 py-0.5 text-xs text-red-300 transition hover:bg-[#b91c24]/20"
                >
                  Remove
                </button>
              </div>
            ))}
          </div>
        </aside>
      </div>
      {showPremade && (
        <PreMadeDecksModal
          templates={templates}
          cardMap={cardsById}
          onClose={() => setShowPremade(false)}
          onUseInBuilder={(name, loadedCards) => {
            const deck: Deck = {
              id: makeId(),
              name,
              cards: [...loadedCards],
            };
            setBuilder((prev) => ({
              decks: [...prev.decks, deck],
              activeId: deck.id,
            }));
            playDeckSelectSound();
            setNotice(`Loaded pre-made deck "${name}"!`);
          }}
        />
      )}
    </div>
  );
}
