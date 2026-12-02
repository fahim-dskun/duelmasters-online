import { useEffect, useMemo, useState } from "react";
import {
  getBattleAudio,
  cardImageUrl,
  type BattleSoundKind,
} from "../../../packages/duel-interface";
import { errorMessage } from "../api";
import {
  loadActiveDeckId,
  loadDecks,
  makeId,
  saveActiveDeckId,
  saveDecks,
} from "../storage";
import type { CardInfo, Deck } from "../types";

const DECK_SIZE = 40;
const MAX_COPIES = 4;
const CIVILIZATIONS = ["Fire", "Water", "Light", "Darkness", "Nature"];

const CIV_CLASSES: Record<string, string> = {
  Fire: "border-red-400/30 bg-red-400/10 text-red-300",
  Water: "border-sky-400/30 bg-sky-400/10 text-sky-300",
  Light: "border-amber-300/30 bg-amber-300/10 text-amber-200",
  Darkness: "border-violet-400/30 bg-violet-400/10 text-violet-300",
  Nature: "border-emerald-400/30 bg-emerald-400/10 text-emerald-300",
};

function civClass(civilization: string): string {
  return (
    CIV_CLASSES[civilization] ??
    "border-slate-500/30 bg-slate-500/10 text-slate-300"
  );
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
  onSave: (cards: string[]) => Promise<void>;
  onClose: () => void;
}

export function DeckBuilder({
  cards,
  initialDeck,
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
        !(card.civilizations ?? []).includes(civilization)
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
        result[civ] = (result[civ] ?? 0) + 1;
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
    try {
      await onSave(current.cards);
      playSound("deck_save");
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setSaving(false);
    }
  };

  const missing = DECK_SIZE - current.cards.length;

  return (
    <div className="fixed inset-0 z-50 flex flex-col bg-[#070b14] text-slate-100">
      <header className="flex flex-wrap items-center gap-2 border-b border-white/10 bg-[#0b1220] px-3 py-2.5 sm:px-5">
        <div className="mr-auto flex items-center gap-2">
          <span className="text-sm font-bold uppercase tracking-[0.16em] text-sky-300">
            Deck builder
          </span>
          <span className="rounded-full bg-white/5 px-2 py-0.5 text-xs text-slate-400">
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
          className="max-w-[42vw] cursor-pointer rounded-lg border border-white/10 bg-[#070b14] px-2 py-1.5 text-sm text-white outline-none focus:border-sky-400/60 sm:max-w-[16rem]"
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
          className="cursor-pointer rounded-lg border border-white/10 bg-white/5 px-2.5 py-1.5 text-sm transition hover:bg-white/10"
        >
          New
        </button>
        <button
          type="button"
          onClick={deleteDeck}
          disabled={builder.decks.length <= 1}
          className="cursor-pointer rounded-lg border border-red-400/20 bg-red-400/5 px-2.5 py-1.5 text-sm text-red-300 transition hover:bg-red-400/10 disabled:cursor-not-allowed disabled:opacity-40"
        >
          Delete
        </button>
        <button
          type="button"
          onClick={randomize}
          className="cursor-pointer rounded-lg border border-sky-400/25 bg-sky-400/10 px-2.5 py-1.5 text-sm text-sky-200 transition hover:bg-sky-400/20"
        >
          Random 40
        </button>
        <button
          type="button"
          onClick={() => {
            playSound("deck_remove");
            setCards([]);
          }}
          className="cursor-pointer rounded-lg border border-white/10 bg-white/5 px-2.5 py-1.5 text-sm transition hover:bg-white/10"
        >
          Clear
        </button>
        <button
          type="button"
          onClick={() => {
            playSound("ui_click");
            onClose();
          }}
          className="cursor-pointer rounded-lg bg-white/10 px-3 py-1.5 text-sm font-semibold text-white transition hover:bg-white/15"
        >
          Close
        </button>
      </header>

      <div className="flex min-h-0 flex-1 flex-col lg:flex-row">
        <section className="min-h-0 flex-1 overflow-y-auto p-3 sm:p-4">
          <div className="mb-3 grid gap-2 md:grid-cols-[minmax(0,1fr)_auto_auto_auto]">
            <input
              value={search}
              onChange={(event) => setSearch(event.target.value)}
              placeholder="Search by name or rules text…"
              aria-label="Search cards"
              className="rounded-lg border border-white/10 bg-[#0b1220] px-3 py-2 text-sm text-white outline-none placeholder:text-slate-600 focus:border-sky-400/60"
            />
            <select
              aria-label="Civilization filter"
              value={civilization}
              onChange={(event) => {
                playSound("ui_click");
                setCivilization(event.target.value);
              }}
              className="cursor-pointer rounded-lg border border-white/10 bg-[#0b1220] px-2 py-2 text-sm text-white outline-none focus:border-sky-400/60"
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
              className="cursor-pointer rounded-lg border border-white/10 bg-[#0b1220] px-2 py-2 text-sm text-white outline-none focus:border-sky-400/60"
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
              className="cursor-pointer rounded-lg border border-white/10 bg-[#0b1220] px-2 py-2 text-sm text-white outline-none focus:border-sky-400/60"
            >
              <option value="name">Sort: name</option>
              <option value="cost">Sort: cost</option>
              <option value="civilization">Sort: civilization</option>
            </select>
          </div>

          <p className="mb-2 text-xs text-slate-500">
            Showing {visibleCards.length} card
            {visibleCards.length === 1 ? "" : "s"}. Max {MAX_COPIES} copies per
            card.
          </p>

          <div className="grid gap-2 pb-6 sm:grid-cols-2 2xl:grid-cols-3">
            {visibleCards.map((card) => {
              const count = counts.get(card.uid) ?? 0;
              const canAdd =
                count < MAX_COPIES && current.cards.length < DECK_SIZE;
              return (
                <article
                  key={card.uid}
                  className="flex items-start gap-2 rounded-xl border border-white/10 bg-[#0d1526] p-2"
                >
                  <div
                    className={`relative h-[76px] w-[54px] shrink-0 overflow-hidden rounded-md border bg-slate-900 ${civClass(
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
                        <h3 className="truncate text-sm font-semibold text-white">
                          {card.name}
                        </h3>
                        <div className="mt-0.5 flex flex-wrap items-center gap-1 text-[10px]">
                          <span className="rounded bg-white/5 px-1 py-0.5 text-slate-300">
                            {card.manaCost} mana
                          </span>
                          <span className="rounded bg-white/5 px-1 py-0.5 text-slate-400">
                            {card.type}
                          </span>
                          {(card.civilizations ?? []).map((civ) => (
                            <span
                              key={civ}
                              className={`rounded border px-1 py-0.5 ${civClass(civ)}`}
                            >
                              {civ}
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
                          className="size-7 cursor-pointer rounded-md border border-white/10 bg-white/5 text-sm font-bold transition hover:bg-white/10 disabled:cursor-not-allowed disabled:opacity-30"
                        >
                          −
                        </button>
                        <span className="w-4 text-center text-xs font-semibold text-slate-300">
                          {count}
                        </span>
                        <button
                          type="button"
                          aria-label={`Add one ${card.name}`}
                          onClick={() => addCard(card.uid)}
                          disabled={!canAdd}
                          className="size-7 cursor-pointer rounded-md border border-sky-400/25 bg-sky-400/10 text-sm font-bold text-sky-200 transition hover:bg-sky-400/20 disabled:cursor-not-allowed disabled:opacity-30"
                        >
                          +
                        </button>
                      </div>
                    </div>

                    <p className="mt-1 line-clamp-2 text-[11px] leading-snug text-slate-500">
                      {card.text || "No rules text available."}
                    </p>
                  </div>
                </article>
              );
            })}
          </div>

          {visibleCards.length === 0 && (
            <div className="rounded-xl border border-white/10 bg-white/[.03] p-6 text-center text-sm text-slate-400">
              No cards match those filters.
            </div>
          )}
        </section>

        <aside className="flex max-h-[46vh] shrink-0 flex-col overflow-y-auto border-t border-white/10 bg-[#0b1220] p-3 sm:p-4 lg:max-h-none lg:w-[380px] lg:border-l lg:border-t-0">
          <label
            htmlFor="deck-name"
            className="text-xs font-semibold uppercase tracking-wider text-slate-400"
          >
            Deck name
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
            className="mt-1.5 w-full rounded-lg border border-white/10 bg-[#070b14] px-3 py-2 text-sm text-white outline-none focus:border-sky-400/60"
          />

          <div className="mt-3 rounded-xl border border-white/10 bg-white/[.03] p-3">
            <div className="flex items-end justify-between">
              <span className="text-2xl font-black text-white">
                {current.cards.length}
                <span className="text-sm font-medium text-slate-500">/40</span>
              </span>
              <span className="text-xs text-slate-400">
                {ready ? "Ready" : missing > 0 ? `${missing} to go` : "Check deck"}
              </span>
            </div>
            <div className="mt-2 h-2 overflow-hidden rounded-full bg-white/10">
              <div
                className={`h-full rounded-full transition-all ${
                  ready ? "bg-emerald-400" : "bg-sky-400"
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
                  {civ.slice(0, 1)} {civCounts[civ] ?? 0}
                </span>
              ))}
            </div>
          </div>

          {error && (
            <div
              role="alert"
              className="mt-3 rounded-lg border border-red-400/25 bg-red-400/10 px-3 py-2 text-xs text-red-200"
            >
              {error}
            </div>
          )}

          <button
            type="button"
            onClick={save}
            disabled={!ready || saving}
            className="mt-3 w-full cursor-pointer rounded-xl bg-emerald-500 px-4 py-2.5 font-semibold text-slate-950 transition hover:bg-emerald-400 disabled:cursor-not-allowed disabled:bg-slate-700 disabled:text-slate-400"
          >
            {saving ? "Saving…" : ready ? "Save & Ready" : "Fill the deck to save"}
          </button>

          {unknownCards > 0 && (
            <p className="mt-2 text-xs text-amber-300">
              This deck contains cards the server no longer offers. Remove the
              highlighted entries before saving.
            </p>
          )}
          {overCopied && (
            <p className="mt-2 text-xs text-amber-300">
              One or more cards exceed the {MAX_COPIES}-copy limit.
            </p>
          )}

          <h3 className="mt-5 text-xs font-semibold uppercase tracking-wider text-slate-400">
            Cards in deck
          </h3>
          <div className="mt-2 space-y-1.5 pb-4">
            {groupedDeck.length === 0 && (
              <p className="rounded-lg border border-dashed border-white/10 px-3 py-6 text-center text-xs text-slate-500">
                Add cards from the catalog to begin.
              </p>
            )}
            {groupedDeck.map((entry) => (
              <div
                key={entry.uid}
                className={`flex items-center gap-2 rounded-lg border px-2 py-1.5 ${
                  entry.card
                    ? "border-white/10 bg-white/[.03]"
                    : "border-amber-400/30 bg-amber-400/10"
                }`}
              >
                <span className="w-6 shrink-0 text-center text-xs font-bold text-sky-300">
                  {entry.count}×
                </span>
                <span className="min-w-0 flex-1 truncate text-xs text-slate-200">
                  {entry.card?.name ?? `Unknown card (${entry.uid.slice(0, 8)}…)`}
                </span>
                <button
                  type="button"
                  aria-label={`Remove ${entry.card?.name ?? "card"}`}
                  onClick={() => removeCard(entry.uid)}
                  className="cursor-pointer rounded-md px-1.5 py-0.5 text-xs text-red-300 transition hover:bg-red-400/10"
                >
                  Remove
                </button>
              </div>
            ))}
          </div>
        </aside>
      </div>
    </div>
  );
}
