import { useState } from "react";
import { AvatarBadge, playBotStartSound, playUiClickSound } from "../../../packages/duel-interface";
import { api, errorMessage } from "../api";
import { saveSession } from "../storage";
import { TURN_TIMER_OPTIONS, type Deck, type PremadeDeckTemplate, type RoomMode, type TurnTimerPreset } from "../types";

interface PlayVsBotModalProps {
  username: string;
  avatar: string;
  decks: Deck[];
  activeDeckId: string | null;
  templates: PremadeDeckTemplate[];
  onClose: () => void;
  onCreatedRoom: (roomId: string) => void;
}

export function PlayVsBotModal({
  username,
  avatar,
  decks,
  activeDeckId,
  templates,
  onClose,
  onCreatedRoom,
}: PlayVsBotModalProps) {
  const validDecks = decks.filter((d) => d.cards.length === 40);
  const [selectedPlayerDeckKey, setSelectedPlayerDeckKey] = useState<string>(() => {
    const active = validDecks.find((d) => d.id === activeDeckId);
    if (active) return `saved:${active.id}`;
    if (validDecks[0]) return `saved:${validDecks[0].id}`;
    if (templates[0]) return `premade:${templates[0].id}`;
    return "";
  });
  const [mode, setMode] = useState<RoomMode>("1v1");
  const [difficulty, setDifficulty] = useState<"beginner" | "default">("beginner");
  const [botDeckId, setBotDeckId] = useState<string>("random");
  const [botTeammate, setBotTeammate] = useState<boolean>(true);
  const [turnTimer, setTurnTimer] = useState<TurnTimerPreset>("default");
  const [allowHumanReplace, setAllowHumanReplace] = useState<boolean>(false);
  const [publicRoom, setPublicRoom] = useState<boolean>(false);
  const [autoStart, setAutoStart] = useState<boolean>(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const resolveSelectedDeck = (): { cards: string[]; name: string } | null => {
    if (selectedPlayerDeckKey.startsWith("saved:")) {
      const id = selectedPlayerDeckKey.slice(6);
      const found = validDecks.find((d) => d.id === id);
      return found ? { cards: found.cards, name: found.name } : null;
    }
    if (selectedPlayerDeckKey.startsWith("premade:")) {
      const id = selectedPlayerDeckKey.slice(8);
      const found = templates.find((t) => t.id === id);
      return found ? { cards: found.cards, name: found.name } : null;
    }
    return templates[0] ? { cards: templates[0].cards, name: templates[0].name } : null;
  };

  const handleStart = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    const playerDeck = resolveSelectedDeck();
    if (!playerDeck || playerDeck.cards.length !== 40) {
      setError("Please select a valid 40-card deck (saved or pre-made).");
      return;
    }
    setBusy(true);
    try {
      const created = await api.createRoom({
        username: username.trim() || "Duelist",
        avatar,
        deck: playerDeck.cards,
        deckName: playerDeck.name,
        mode,
        public: publicRoom,
        turnTimer,
        allowHumansReplaceBots: allowHumanReplace,
        playVsBot: true,
        botDifficulty: difficulty,
        botDeckId,
        botTeammate: mode === "2v2" ? botTeammate : false,
      });
      saveSession({ roomId: created.room.id, token: created.token });
      if (autoStart && (mode === "1v1" || botTeammate)) {
        await api.startRoom(created.room.id, created.token);
      }
      playBotStartSound();
      onCreatedRoom(created.room.id);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/75 p-4 backdrop-blur-sm">
      <div className="w-full max-w-xl rounded-xl border border-[#24364d] bg-[#0d1525] p-6 text-[#e2e8f0] shadow-2xl">
        <div className="mb-4 flex items-center justify-between border-b border-[#24364d] pb-3">
          <div className="flex items-center gap-3">
            <AvatarBadge avatarId="duel-bot" username="Duel Bot" size={38} />
            <div>
              <h2 className="text-lg font-bold text-[#f2d282]">Play vs Duel Bot</h2>
              <p className="text-xs text-[#94a3b8]">
                Instant offline-capable AI duel using our built-in server rule engine.
              </p>
            </div>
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

        {error && (
          <div className="mb-3 rounded-lg border border-red-500/40 bg-red-950/50 px-3 py-2 text-xs text-red-200">
            {error}
          </div>
        )}

        <form onSubmit={handleStart} className="space-y-4">
          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label className="mb-1 block text-xs font-medium text-[#94a3b8]">Format</label>
              <div className="flex gap-2">
                {(["1v1", "2v2"] as const).map((m) => (
                  <button
                    key={m}
                    type="button"
                    onClick={() => {
                      playUiClickSound();
                      setMode(m);
                    }}
                    className={`flex-1 rounded-lg border py-2 text-xs font-bold uppercase transition ${
                      mode === m
                        ? "border-[#e5bd65] bg-[#e5bd65]/15 text-[#f2d282]"
                        : "border-[#24364d] bg-[#070d18] text-[#94a3b8] hover:text-white"
                    }`}
                  >
                    {m === "1v1" ? "1v1 Solo vs Bot" : "2v2 Team Bots"}
                  </button>
                ))}
              </div>
            </div>

            <div>
              <label className="mb-1 block text-xs font-medium text-[#94a3b8]">Bot Difficulty</label>
              <div className="flex gap-2">
                {(["beginner", "default"] as const).map((d) => (
                  <button
                    key={d}
                    type="button"
                    onClick={() => {
                      playUiClickSound();
                      setDifficulty(d);
                    }}
                    className={`flex-1 rounded-lg border py-2 text-xs font-bold capitalize transition ${
                      difficulty === d
                        ? "border-[#38d5ff] bg-[#38d5ff]/15 text-[#38d5ff]"
                        : "border-[#24364d] bg-[#070d18] text-[#94a3b8] hover:text-white"
                    }`}
                  >
                    {d === "beginner" ? "Beginner" : "Default"}
                  </button>
                ))}
              </div>
            </div>
          </div>

          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label className="mb-1 block text-xs font-medium text-[#94a3b8]">Your 40-Card Deck</label>
              <select
                value={selectedPlayerDeckKey}
                onChange={(e) => setSelectedPlayerDeckKey(e.target.value)}
                className="w-full rounded-lg border border-[#24364d] bg-[#070d18] px-3 py-2 text-sm text-white focus:border-[#38d5ff] focus:outline-none"
              >
                {validDecks.length > 0 && (
                  <optgroup label="Your Saved Decks">
                    {validDecks.map((d) => (
                      <option key={d.id} value={`saved:${d.id}`}>
                        {d.name}
                      </option>
                    ))}
                  </optgroup>
                )}
                <optgroup label="Pre-Made Starters & Theme Decks">
                  {templates.map((t) => (
                    <option key={t.id} value={`premade:${t.id}`}>
                      {t.name} ({t.civilizations.join("/")})
                    </option>
                  ))}
                </optgroup>
              </select>
            </div>

            <div>
              <label className="mb-1 block text-xs font-medium text-[#94a3b8]">Bot's Deck</label>
              <select
                value={botDeckId}
                onChange={(e) => setBotDeckId(e.target.value)}
                className="w-full rounded-lg border border-[#24364d] bg-[#070d18] px-3 py-2 text-sm text-white focus:border-[#38d5ff] focus:outline-none"
              >
                <option value="random">Random Weighted Deck (Matched to Difficulty)</option>
                {templates.map((t) => (
                  <option key={t.id} value={t.id}>
                    {t.name} ({t.civilizations.join("/")})
                  </option>
                ))}
              </select>
            </div>
          </div>

          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label className="mb-1 block text-xs font-medium text-[#94a3b8]">Turn Timer</label>
              <select
                value={turnTimer}
                onChange={(e) => setTurnTimer(e.target.value as TurnTimerPreset)}
                className="w-full rounded-lg border border-[#24364d] bg-[#070d18] px-3 py-2 text-sm text-white"
              >
                {TURN_TIMER_OPTIONS.map((t) => (
                  <option key={t.id} value={t.id}>
                    {t.label} ({t.durationLabel})
                  </option>
                ))}
              </select>
            </div>
            <div className="flex flex-col justify-end gap-1.5 text-xs text-[#cbd5e1]">
              {mode === "2v2" && (
                <label className="flex items-center gap-2">
                  <input
                    type="checkbox"
                    checked={botTeammate}
                    onChange={(e) => setBotTeammate(e.target.checked)}
                  />
                  Fill my ally seat with an Ally Bot
                </label>
              )}
              <label className="flex items-center gap-2">
                <input
                  type="checkbox"
                  checked={autoStart}
                  onChange={(e) => setAutoStart(e.target.checked)}
                />
                Launch match immediately
              </label>
            </div>
          </div>

          <div className="flex flex-wrap gap-4 rounded-lg border border-[#24364d] bg-[#070d18]/70 px-3 py-2 text-xs text-[#94a3b8]">
            <label className="flex items-center gap-2">
              <input
                type="checkbox"
                checked={publicRoom}
                onChange={(e) => {
                  setPublicRoom(e.target.checked);
                  if (e.target.checked) setAllowHumanReplace(true);
                }}
              />
              List room publicly
            </label>
            <label className="flex items-center gap-2">
              <input
                type="checkbox"
                checked={allowHumanReplace}
                onChange={(e) => setAllowHumanReplace(e.target.checked)}
              />
              Allow humans to join & replace bots
            </label>
          </div>

          <div className="flex gap-2 pt-1">
            <button
              type="submit"
              disabled={busy}
              className="flex-1 rounded-lg bg-[#e5bd65] py-2.5 text-sm font-bold text-[#08101c] hover:bg-[#f2d282] disabled:opacity-50"
            >
              {busy ? "Preparing Match..." : autoStart ? "Start Duel vs Bot" : "Open Bot Lobby"}
            </button>
            <button
              type="button"
              onClick={onClose}
              className="rounded-lg border border-[#24364d] px-4 py-2 text-sm text-[#cbd5e1] hover:bg-white/5"
            >
              Cancel
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}
