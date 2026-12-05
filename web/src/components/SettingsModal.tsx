import { useEffect, useState } from "react";
import {
  HUMAN_AVATAR_OPTIONS,
  AvatarBadge,
  getBattleAudio,
  getBattleAudioVolume,
  isBattleAudioMuted,
  playUiClickSound,
  setBattleAudioMuted,
  setBattleAudioVolume,
} from "../../../packages/duel-interface";
import { api, errorMessage } from "../api";
import {
  loadActiveDeckId,
  loadAvatar,
  loadDecks,
  loadNickname,
  saveActiveDeckId,
  saveAvatar,
  saveDecks,
  saveNickname,
} from "../storage";
import type { AccountUser, CardInfo, Deck } from "../types";
import { DeckBuilder } from "./DeckBuilder";

interface SettingsModalProps {
  visible: boolean;
  onClose: () => void;
  inActiveDuel?: boolean;
  currentDeck?: string[];
  accountUser?: AccountUser | null;
  onAccountChanged?: (user: AccountUser | null) => Promise<void> | void;
  onOpenAuth?: () => void;
  onApply?: (next: {
    username: string;
    avatar: string;
    deck?: string[];
  }) => Promise<void> | void;
  onSoundChange?: (muted: boolean) => void;
}

export function SettingsModal({
  visible,
  onClose,
  inActiveDuel = false,
  currentDeck,
  accountUser = null,
  onAccountChanged,
  onOpenAuth,
  onApply,
  onSoundChange,
}: SettingsModalProps) {
  const [tab, setTab] = useState<"profile" | "decks" | "audio" | "account">("profile");
  const [username, setUsername] = useState(() => loadNickname());
  const [avatar, setAvatar] = useState(() => loadAvatar());
  const [decks, setDecks] = useState<Deck[]>(() => loadDecks());
  const [activeDeckId, setActiveDeckId] = useState<string | null>(() =>
    loadActiveDeckId(),
  );
  const [muted, setMuted] = useState(() => isBattleAudioMuted());
  const [volume, setVolume] = useState(() => getBattleAudioVolume());
  const [curPw, setCurPw] = useState("");
  const [newPw, setNewPw] = useState("");
  const [confirmPw, setConfirmPw] = useState("");
  const [regenCodes, setRegenCodes] = useState<string[] | null>(null);
  const [deleteConfirm, setDeleteConfirm] = useState(false);
  const [cards, setCards] = useState<CardInfo[] | null>(null);
  const [cardsError, setCardsError] = useState<string | null>(null);
  const [showBuilder, setShowBuilder] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [savedNotice, setSavedNotice] = useState<string | null>(null);

  useEffect(() => {
    if (!visible) return;
    setUsername(loadNickname());
    setAvatar(loadAvatar());
    setDecks(loadDecks());
    setActiveDeckId(loadActiveDeckId());
    setMuted(isBattleAudioMuted());
    setVolume(getBattleAudioVolume());
    setError(null);
    setSavedNotice(null);
    setRegenCodes(null);
    setDeleteConfirm(false);
    setCurPw("");
    setNewPw("");
    setConfirmPw("");
  }, [visible]);

  useEffect(() => {
    if (!visible || !showBuilder || cards || cardsError) return;
    let cancelled = false;
    api
      .cards()
      .then((list) => {
        if (!cancelled) setCards(list);
      })
      .catch((err) => {
        if (!cancelled) setCardsError(errorMessage(err));
      });
    return () => {
      cancelled = true;
    };
  }, [visible, showBuilder, cards, cardsError]);

  useEffect(() => {
    if (!visible) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !showBuilder) {
        onClose();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [visible, showBuilder, onClose]);

  if (!visible) return null;

  const selectedDeck =
    decks.find((d) => d.id === activeDeckId) ??
    decks.find((d) => d.cards.length === 40) ??
    decks[0] ??
    null;

  const handleToggleSound = () => {
    const next = !muted;
    setMuted(next);
    setBattleAudioMuted(next);
    onSoundChange?.(next);
    if (!next) {
      const audio = getBattleAudio();
      audio.unlock();
      audio.play("ui_click");
    }
  };

  const handleSelectDeck = (deck: Deck) => {
    playUiClickSound();
    saveActiveDeckId(deck.id);
    setActiveDeckId(deck.id);
    setSavedNotice(`Selected "${deck.name}" (${deck.cards.length}/40 cards).`);
  };

  const handleDeleteDeck = (deckId: string) => {
    playUiClickSound();
    const next = decks.filter((d) => d.id !== deckId);
    saveDecks(next);
    setDecks(next);
    if (activeDeckId === deckId) {
      const fallback = next[0]?.id ?? "";
      saveActiveDeckId(fallback);
      setActiveDeckId(fallback || null);
    }
  };

  const handleSave = async () => {
    playUiClickSound();
    const cleanName = username.trim();
    if (!cleanName) {
      setError("Enter a player name.");
      return;
    }
    if (["server", "spectator"].includes(cleanName.toLowerCase())) {
      setError("That username is reserved.");
      return;
    }

    setBusy(true);
    setError(null);
    setSavedNotice(null);
    try {
      saveNickname(cleanName);
      saveAvatar(avatar);
      if (selectedDeck) {
        saveActiveDeckId(selectedDeck.id);
      }
      await onApply?.({
        username: cleanName,
        avatar,
        deck:
          selectedDeck && selectedDeck.cards.length === 40
            ? selectedDeck.cards
            : undefined,
      });
      if (accountUser) {
        try {
          const res = await api.authUpdateProfile({
            displayName: cleanName,
            avatar,
            soundMuted: muted,
          });
          if (res.user) {
            await onAccountChanged?.(res.user);
          }
        } catch {
          // Profile saved locally even if account sync is unavailable.
        }
      }
      setSavedNotice(
        inActiveDuel
          ? "Saved locally. Profile and deck changes apply between matches."
          : "Settings saved.",
      );
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <div
        className="fixed inset-0 z-[1200] flex items-center justify-center bg-black/70 px-3 py-4 backdrop-blur-[2px]"
        onClick={(e) => {
          if (e.target === e.currentTarget && !showBuilder) onClose();
        }}
      >
        <div
          role="dialog"
          aria-modal="true"
          aria-labelledby="settings-modal-title"
          className="dm-home-panel flex max-h-[90dvh] w-full max-w-2xl flex-col overflow-hidden text-[#f0f4ff]"
        >
          <div className="flex items-center justify-between gap-3 border-b border-[#24364d] px-4 py-3.5 sm:px-5">
            <div className="flex items-center gap-2.5 min-w-0">
              <AvatarBadge avatarId={avatar} username={username} size={32} ring />
              <div className="min-w-0">
                <h2
                  id="settings-modal-title"
                  className="dm-font-display truncate text-base font-bold tracking-wide sm:text-lg"
                >
                  Player Settings
                </h2>
                <p className="text-[11px] text-[#94a3b8]">
                  Profile, avatars, decks, and audio preferences
                </p>
              </div>
            </div>
            <button
              type="button"
              onClick={() => {
                playUiClickSound();
                onClose();
              }}
              className="dm-home-btn-secondary cursor-pointer px-3 py-1.5 text-xs font-semibold"
            >
              Close
            </button>
          </div>

          <div className="flex border-b border-[#24364d] bg-[#060910]/60 px-4 pt-2 sm:px-5">
            {(
              [
                ["profile", "Profile & Avatar"],
                ["decks", "Decks"],
                ["audio", "Audio"],
                ["account", "Account"],
              ] as const
            ).map(([id, label]) => (
              <button
                key={id}
                type="button"
                onClick={() => {
                  playUiClickSound();
                  setTab(id);
                }}
                className={`cursor-pointer border-b-2 px-3 py-2 text-xs font-bold uppercase tracking-wider transition ${
                  tab === id
                    ? "border-[#38d5ff] text-[#38d5ff]"
                    : "border-transparent text-[#94a3b8] hover:text-[#f0f4ff]"
                }`}
              >
                {label}
              </button>
            ))}
          </div>

          <div className="min-h-0 flex-1 overflow-y-auto p-4 sm:p-5">
            {inActiveDuel && (
              <div className="mb-3 rounded-lg border border-amber-400/35 bg-amber-500/10 px-3 py-2 text-xs text-amber-200">
                Duel in progress: sound changes take effect immediately; username,
                avatar, and deck updates save locally now and apply between matches.
              </div>
            )}

            {tab === "profile" && (
              <div className="space-y-4">
                <div>
                  <label
                    htmlFor="settings-username"
                    className="block text-[11px] font-semibold uppercase tracking-[0.14em] text-[#94a3b8]"
                  >
                    Username
                  </label>
                  <input
                    id="settings-username"
                    value={username}
                    onChange={(e) => setUsername(e.target.value)}
                    maxLength={24}
                    placeholder="e.g. Shobu"
                    className="dm-home-input mt-1.5 w-full px-3.5 py-2.5 text-sm"
                  />
                </div>

                <div>
                  <div className="text-[11px] font-semibold uppercase tracking-[0.14em] text-[#94a3b8]">
                    Select Duelist Avatar
                  </div>
                  <div className="mt-2 grid grid-cols-2 gap-2 sm:grid-cols-5">
                    {HUMAN_AVATAR_OPTIONS.map((option) => {
                      const active = avatar === option.id;
                      return (
                        <button
                          key={option.id}
                          type="button"
                          onClick={() => {
                            playUiClickSound();
                            setAvatar(option.id);
                          }}
                          className={`flex cursor-pointer flex-col items-center gap-1.5 rounded-lg border p-2 text-center transition ${
                            active
                              ? "border-[#38d5ff] bg-[#00b8f0]/15 shadow-[0_0_14px_rgba(56,213,255,0.22)]"
                              : "border-[#24364d] bg-[#060910]/65 hover:border-[#38d5ff]/45"
                          }`}
                        >
                          <img
                            src={option.dataUri}
                            alt={option.name}
                            width={48}
                            height={48}
                            className="rounded-xl"
                          />
                          <div className="w-full truncate text-[11px] font-bold text-[#f0f4ff]">
                            {option.name}
                          </div>
                          <div className="w-full truncate text-[9px] text-[#94a3b8]">
                            {option.title}
                          </div>
                        </button>
                      );
                    })}
                  </div>
                </div>
              </div>
            )}

            {tab === "decks" && (
              <div className="space-y-3">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div>
                    <h3 className="text-sm font-bold text-[#f0f4ff]">
                      Saved Decks
                    </h3>
                    <p className="text-xs text-[#94a3b8]">
                      Choose your active 40-card deck or open the Deck Builder.
                    </p>
                  </div>
                  <button
                    type="button"
                    onClick={() => {
                      playUiClickSound();
                      setShowBuilder(true);
                    }}
                    className="dm-home-btn-primary cursor-pointer px-3.5 py-2 text-xs font-bold"
                  >
                    Open Deck Builder
                  </button>
                </div>

                {cardsError && (
                  <div className="rounded-lg border border-red-500/40 bg-red-500/10 px-3 py-2 text-xs text-red-200">
                    Could not load card catalog: {cardsError}
                  </div>
                )}

                {decks.length === 0 ? (
                  <div className="rounded-lg border border-dashed border-[#24364d] p-4 text-center text-xs text-[#94a3b8]">
                    No saved decks yet. Open the Deck Builder to craft or auto-fill
                    a 40-card deck.
                  </div>
                ) : (
                  <div className="space-y-2">
                    {decks.map((deck) => {
                      const isActive = selectedDeck?.id === deck.id;
                      const ready = deck.cards.length === 40;
                      return (
                        <div
                          key={deck.id}
                          className={`flex flex-wrap items-center justify-between gap-2 rounded-lg border px-3 py-2.5 ${
                            isActive
                              ? "border-[#38d5ff]/60 bg-[#00b8f0]/10"
                              : "border-[#24364d] bg-[#060910]/65"
                          }`}
                        >
                          <div className="min-w-0 flex-1">
                            <div className="flex items-center gap-2">
                              <strong className="truncate text-sm text-[#f0f4ff]">
                                {deck.name}
                              </strong>
                              {isActive && (
                                <span className="rounded-full border border-[#38d5ff]/40 bg-[#38d5ff]/15 px-2 py-0.5 text-[10px] font-bold uppercase text-[#38d5ff]">
                                  Active
                                </span>
                              )}
                            </div>
                            <span
                              className={`text-[11px] ${
                                ready ? "text-emerald-300" : "text-amber-300"
                              }`}
                            >
                              {deck.cards.length}/40 cards
                            </span>
                          </div>
                          <div className="flex items-center gap-1.5">
                            {!isActive && (
                              <button
                                type="button"
                                onClick={() => handleSelectDeck(deck)}
                                className="dm-home-btn-secondary cursor-pointer px-2.5 py-1 text-xs font-semibold"
                              >
                                Use Deck
                              </button>
                            )}
                            <button
                              type="button"
                              onClick={() => handleDeleteDeck(deck.id)}
                              className="cursor-pointer rounded border border-[#b91c24]/45 bg-[#b91c24]/15 px-2 py-1 text-xs font-semibold text-red-200 hover:bg-[#b91c24]/30"
                            >
                              Delete
                            </button>
                          </div>
                        </div>
                      );
                    })}
                  </div>
                )}
              </div>
            )}

            {tab === "audio" && (
              <div className="space-y-4">
                <div className="flex items-center justify-between gap-3 rounded-lg border border-[#24364d] bg-[#060910]/65 p-4">
                  <div>
                    <h3 className="text-sm font-bold text-[#f0f4ff]">
                      Game Sound Effects
                    </h3>
                    <p className="mt-0.5 text-xs text-[#94a3b8]">
                      Enable or mute synthesized card selection, preview, summon,
                      spell, combat, and lobby audio cues.
                    </p>
                  </div>
                  <button
                    type="button"
                    onClick={handleToggleSound}
                    aria-pressed={muted}
                    className="dm-home-btn-secondary shrink-0 cursor-pointer px-3.5 py-2 text-xs font-bold"
                  >
                    {muted ? "Muted (Enable)" : "Sound On (Mute)"}
                  </button>
                </div>
                <div className="rounded-lg border border-[#24364d] bg-[#060910]/65 p-4">
                  <div className="flex items-center justify-between text-xs">
                    <span className="font-semibold text-[#f0f4ff]">Master Volume</span>
                    <span className="font-mono text-[#e5bd65]">{Math.round(volume * 100)}%</span>
                  </div>
                  <input
                    type="range"
                    min={0}
                    max={100}
                    value={Math.round(volume * 100)}
                    onChange={(e) => {
                      const next = Number(e.target.value) / 100;
                      setVolume(setBattleAudioVolume(next));
                      if (next > 0 && muted) {
                        setMuted(false);
                        setBattleAudioMuted(false);
                        onSoundChange?.(false);
                      }
                    }}
                    className="mt-2 w-full accent-[#38d5ff]"
                  />
                </div>
              </div>
            )}

            {tab === "account" && (
              <div className="space-y-4 text-xs">
                {!accountUser ? (
                  <div className="rounded-lg border border-[#24364d] bg-[#060910]/65 p-4 text-center space-y-2">
                    <p className="text-sm font-semibold text-white">Playing as Guest</p>
                    <p className="text-[#94a3b8]">
                      Decks, stats, and Academy progress are saved locally in this browser. Sign in or
                      create an optional account to sync across devices.
                    </p>
                    {onOpenAuth && (
                      <button
                        type="button"
                        onClick={() => {
                          onClose();
                          onOpenAuth();
                        }}
                        className="mt-1 rounded-lg bg-[#e5bd65] px-4 py-2 text-xs font-bold text-[#08101c]"
                      >
                        Sign In / Sign Up
                      </button>
                    )}
                  </div>
                ) : (
                  <div className="space-y-4">
                    <div className="flex items-center justify-between rounded-lg border border-[#24364d] bg-[#060910]/65 p-3">
                      <div>
                        <div className="font-bold text-white">{accountUser.displayName}</div>
                        <div className="text-[#94a3b8]">@{accountUser.username}</div>
                      </div>
                      <button
                        type="button"
                        onClick={async () => {
                          setBusy(true);
                          try {
                            await api.authLogout();
                            await onAccountChanged?.(null);
                            onClose();
                          } catch (err) {
                            setError(errorMessage(err));
                          } finally {
                            setBusy(false);
                          }
                        }}
                        className="rounded border border-[#24364d] px-3 py-1.5 text-xs font-semibold text-[#cbd5e1] hover:bg-white/5"
                      >
                        Log Out
                      </button>
                    </div>

                    <div className="rounded-lg border border-[#24364d] bg-[#060910]/65 p-3 space-y-2">
                      <div className="font-semibold text-[#f2d282]">Change Password</div>
                      <input
                        type="password"
                        value={curPw}
                        onChange={(e) => setCurPw(e.target.value)}
                        placeholder="Current password"
                        className="dm-home-input w-full px-2.5 py-1.5"
                      />
                      <input
                        type="password"
                        value={newPw}
                        onChange={(e) => setNewPw(e.target.value)}
                        placeholder="New password (min 15 characters)"
                        className="dm-home-input w-full px-2.5 py-1.5"
                      />
                      <input
                        type="password"
                        value={confirmPw}
                        onChange={(e) => setConfirmPw(e.target.value)}
                        placeholder="Confirm new password"
                        className="dm-home-input w-full px-2.5 py-1.5"
                      />
                      <div className="flex flex-wrap gap-2">
                        <button
                          type="button"
                          disabled={busy || !curPw || newPw.length < 15 || newPw !== confirmPw}
                          onClick={async () => {
                            setBusy(true);
                            setError(null);
                            try {
                              await api.authChangePassword({
                                currentPassword: curPw,
                                newPassword: newPw,
                                confirmPassword: confirmPw,
                              });
                              setCurPw("");
                              setNewPw("");
                              setConfirmPw("");
                              setSavedNotice("Password updated cleanly.");
                            } catch (err) {
                              setError(errorMessage(err));
                            } finally {
                              setBusy(false);
                            }
                          }}
                          className="rounded bg-[#38d5ff] px-3 py-1.5 font-bold text-[#06101f] disabled:opacity-45"
                        >
                          Update Password
                        </button>
                        <button
                          type="button"
                          disabled={busy || !curPw}
                          onClick={async () => {
                            setBusy(true);
                            setError(null);
                            try {
                              const res = await api.authRegenerateRecoveryCodes(curPw);
                              setRegenCodes(res.recoveryCodes);
                            } catch (err) {
                              setError(errorMessage(err));
                            } finally {
                              setBusy(false);
                            }
                          }}
                          className="rounded border border-[#e5bd65]/40 px-3 py-1.5 font-semibold text-[#e5bd65] disabled:opacity-45"
                        >
                          Regenerate Recovery Codes
                        </button>
                      </div>
                      {regenCodes && (
                        <div className="mt-2 grid grid-cols-2 gap-1 rounded border border-amber-400/35 bg-[#070d18] p-2 font-mono text-[11px] text-amber-200">
                          {regenCodes.map((c) => (
                            <div key={c} className="select-all text-center">{c}</div>
                          ))}
                        </div>
                      )}
                    </div>

                    <div className="rounded-lg border border-red-500/35 bg-red-950/20 p-3 space-y-2">
                      <div className="font-semibold text-red-200">Delete Account</div>
                      <p className="text-[#94a3b8]">
                        Permanently removes your account, saved decks, sessions, and recovery codes.
                      </p>
                      {!deleteConfirm ? (
                        <button
                          type="button"
                          onClick={() => setDeleteConfirm(true)}
                          className="rounded border border-red-400/40 px-3 py-1 text-red-200 hover:bg-red-950/40"
                        >
                          Delete Account…
                        </button>
                      ) : (
                        <div className="flex flex-wrap items-center gap-2">
                          <input
                            type="password"
                            value={curPw}
                            onChange={(e) => setCurPw(e.target.value)}
                            placeholder="Enter current password to confirm"
                            className="dm-home-input flex-1 px-2.5 py-1.5"
                          />
                          <button
                            type="button"
                            disabled={busy || !curPw}
                            onClick={async () => {
                              setBusy(true);
                              setError(null);
                              try {
                                await api.authDeleteAccount(curPw);
                                await onAccountChanged?.(null);
                                onClose();
                              } catch (err) {
                                setError(errorMessage(err));
                              } finally {
                                setBusy(false);
                              }
                            }}
                            className="rounded bg-red-600 px-3 py-1.5 font-bold text-white disabled:opacity-45"
                          >
                            Confirm Permanent Delete
                          </button>
                        </div>
                      )}
                    </div>
                  </div>
                )}
              </div>
            )}

            {error && (
              <div
                role="alert"
                className="mt-4 rounded-lg border border-[#b91c24]/60 bg-[#b91c24]/15 px-3 py-2 text-xs text-red-200"
              >
                {error}
              </div>
            )}
            {savedNotice && (
              <div className="mt-4 rounded-lg border border-emerald-400/35 bg-emerald-400/10 px-3 py-2 text-xs text-emerald-200">
                {savedNotice}
              </div>
            )}
          </div>

          <div className="flex flex-wrap items-center justify-end gap-2 border-t border-[#24364d] bg-[#060910]/70 px-4 py-3 sm:px-5">
            <button
              type="button"
              onClick={() => {
                playUiClickSound();
                onClose();
              }}
              className="dm-home-btn-secondary cursor-pointer px-3.5 py-2 text-xs font-semibold"
            >
              Cancel
            </button>
            <button
              type="button"
              disabled={busy}
              onClick={handleSave}
              className="dm-home-btn-primary cursor-pointer px-4 py-2 text-xs font-bold disabled:opacity-50"
            >
              {busy ? "Saving…" : "Save & Apply"}
            </button>
          </div>
        </div>
      </div>

      {showBuilder && cards && (
        <DeckBuilder
          cards={cards}
          initialDeck={selectedDeck?.cards ?? currentDeck ?? []}
          onSave={async (nextDeck) => {
            setDecks(loadDecks());
            setActiveDeckId(loadActiveDeckId());
            if (!inActiveDuel && onApply) {
              await onApply({
                username: username.trim() || loadNickname(),
                avatar,
                deck: nextDeck,
              });
            }
            setShowBuilder(false);
            setSavedNotice(
              inActiveDuel
                ? "Deck saved locally. Active deck applies between matches."
                : "Deck saved and updated.",
            );
          }}
          onClose={() => setShowBuilder(false)}
        />
      )}
    </>
  );
}
