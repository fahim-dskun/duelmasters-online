import { useState } from "react";
import { AVATAR_OPTIONS, AvatarBadge, playUiClickSound } from "../../../packages/duel-interface";
import { api, errorMessage } from "../api";
import {
  loadAvatar,
  loadDecks,
  loadGuestTutorialProgress,
  loadNickname,
  saveAvatar,
  saveNickname,
} from "../storage";
import type { AccountUser } from "../types";

interface AuthModalProps {
  initialMode?: "login" | "signup" | "recover";
  onClose: () => void;
  onAuthenticated: (user: AccountUser) => Promise<void> | void;
}

export function AuthModal({
  initialMode = "login",
  onClose,
  onAuthenticated,
}: AuthModalProps) {
  const [mode, setMode] = useState<"login" | "signup" | "recover">(initialMode);
  const [username, setUsername] = useState("");
  const [displayName, setDisplayName] = useState(() => loadNickname());
  const [avatar, setAvatar] = useState(() => loadAvatar());
  const [password, setPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [recoveryCode, setRecoveryCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  // Post-registration recovery codes confirmation & optional local-to-cloud migration.
  const [recoveryCodes, setRecoveryCodes] = useState<string[] | null>(null);
  const [codesSavedAck, setCodesSavedAck] = useState(false);
  const [pendingUser, setPendingUser] = useState<AccountUser | null>(null);
  const [migrationPrompt, setMigrationPrompt] = useState<{
    decksCount: number;
    lessonsCount: number;
    hasProfile: boolean;
  } | null>(null);
  const [migrationDone, setMigrationDone] = useState<string | null>(null);

  const humanAvatars = AVATAR_OPTIONS.filter((a) => a.id !== "duel-bot");

  const inspectLocalData = () => {
    const localDecks = loadDecks().filter((d) => d.cards.length > 0);
    const tut = loadGuestTutorialProgress();
    const completedLessons = Object.entries(tut)
      .filter(([, v]) => v?.completed)
      .map(([k]) => k);
    const nick = loadNickname().trim();
    return {
      localDecks,
      completedLessons,
      nick,
      avatar: loadAvatar(),
    };
  };

  const finalizeAndClose = async (user: AccountUser) => {
    saveNickname(user.displayName);
    saveAvatar(user.avatarId);
    await onAuthenticated(user);
    onClose();
  };

  const offerMigrationOrClose = async (user: AccountUser) => {
    const local = inspectLocalData();
    if (local.localDecks.length > 0 || local.completedLessons.length > 0 || local.nick) {
      setPendingUser(user);
      setMigrationPrompt({
        decksCount: local.localDecks.length,
        lessonsCount: local.completedLessons.length,
        hasProfile: Boolean(local.nick),
      });
      return;
    }
    await finalizeAndClose(user);
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    playUiClickSound();

    if (mode === "signup") {
      if (password !== confirmPassword) {
        setError("Passwords do not match.");
        return;
      }
      if (password.length < 15) {
        setError("Password must be at least 15 characters long.");
        return;
      }
      setBusy(true);
      try {
        const res = await api.authRegister({
          username: username.trim(),
          displayName: (displayName.trim() || username.trim()),
          password,
          confirmPassword,
          avatar,
        });
        if (res.user) {
          setPendingUser(res.user);
          if (res.recoveryCodes && res.recoveryCodes.length > 0) {
            setRecoveryCodes(res.recoveryCodes);
          } else {
            await offerMigrationOrClose(res.user);
          }
        }
      } catch (err) {
        setError(errorMessage(err));
      } finally {
        setBusy(false);
      }
      return;
    }

    if (mode === "login") {
      setBusy(true);
      try {
        const res = await api.authLogin({
          username: username.trim(),
          password,
        });
        if (res.user) {
          await offerMigrationOrClose(res.user);
        }
      } catch (err) {
        setError(errorMessage(err));
      } finally {
        setBusy(false);
      }
      return;
    }

    // Recover mode
    if (password !== confirmPassword) {
      setError("New passwords do not match.");
      return;
    }
    if (password.length < 15) {
      setError("New password must be at least 15 characters long.");
      return;
    }
    setBusy(true);
    try {
      const res = await api.authRecover({
        username: username.trim(),
        recoveryCode: recoveryCode.trim(),
        newPassword: password,
        confirmPassword,
      });
      if (res.user) {
        await finalizeAndClose(res.user);
      }
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  const handleCopyCodes = async () => {
    if (!recoveryCodes) return;
    try {
      await navigator.clipboard.writeText(recoveryCodes.join("\n"));
      playUiClickSound();
    } catch {
      // Fallback handled by manual copy selection.
    }
  };

  const handleRunMigration = async () => {
    if (!pendingUser) return;
    setBusy(true);
    setError("");
    try {
      const local = inspectLocalData();
      const res = await api.accountMigrateLocal({
        decks: local.localDecks.map((d) => ({ name: d.name, cards: d.cards })),
        displayName: local.nick || undefined,
        avatar: local.avatar || undefined,
        completedLessons: local.completedLessons,
      });
      setMigrationDone(
        `Synced ${res.importedDecks} deck(s), ${res.importedLessons} tutorial lesson(s)${res.skippedDecks > 0 ? ` (${res.skippedDecks} duplicate/over-limit skipped)` : ""}.`,
      );
      await onAuthenticated(pendingUser);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/75 p-4 backdrop-blur-sm">
      <div className="w-full max-w-lg rounded-xl border border-[#24364d] bg-[#0d1525] p-6 text-[#e2e8f0] shadow-2xl">
        <div className="mb-4 flex items-center justify-between border-b border-[#24364d] pb-3">
          <div>
            <h2 className="text-lg font-bold text-[#f2d282]">
              {recoveryCodes
                ? "Save Your Recovery Codes"
                : migrationPrompt
                  ? "Import Local Browser Progress?"
                  : mode === "signup"
                    ? "Create Optional Account"
                    : mode === "recover"
                      ? "Account Recovery"
                      : "Sign In to Duel Masters Online"}
            </h2>
            <p className="text-xs text-[#94a3b8]">
              Sync decks, match history, stats, and Academy progress across devices.
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Close account modal"
            className="rounded-lg border border-[#24364d] px-2.5 py-1 text-xs text-[#94a3b8] hover:text-white"
          >
            ✕
          </button>
        </div>

        {error && (
          <div className="mb-4 rounded-lg border border-red-500/40 bg-red-950/50 px-3 py-2 text-xs text-red-200">
            {error}
          </div>
        )}

        {recoveryCodes ? (
          <div className="space-y-4">
            <div className="rounded-lg border border-amber-400/35 bg-amber-950/30 p-3 text-xs text-amber-100">
              <strong className="block text-amber-300">Important: One-Time Display</strong>
              Duel Masters Online does not collect email addresses. These single-use codes are the{" "}
              <strong>only</strong> way to recover your account if you forget your passphrase.
            </div>
            <div className="grid grid-cols-2 gap-2 rounded-lg border border-[#24364d] bg-[#070d18] p-3 font-mono text-xs text-[#e5bd65]">
              {recoveryCodes.map((code) => (
                <div key={code} className="select-all rounded bg-[#111c30] px-2 py-1 text-center">
                  {code}
                </div>
              ))}
            </div>
            <div className="flex flex-wrap items-center justify-between gap-2">
              <button
                type="button"
                onClick={handleCopyCodes}
                className="rounded-lg border border-[#38d5ff]/40 bg-[#38d5ff]/10 px-3 py-1.5 text-xs font-semibold text-[#38d5ff] hover:bg-[#38d5ff]/20"
              >
                Copy All Codes
              </button>
              <label className="flex cursor-pointer items-center gap-2 text-xs text-[#cbd5e1]">
                <input
                  type="checkbox"
                  checked={codesSavedAck}
                  onChange={(e) => setCodesSavedAck(e.target.checked)}
                />
                I have stored my recovery codes safely
              </label>
            </div>
            <button
              type="button"
              disabled={!codesSavedAck}
              onClick={async () => {
                setRecoveryCodes(null);
                if (pendingUser) {
                  await offerMigrationOrClose(pendingUser);
                }
              }}
              className="w-full rounded-lg bg-[#e5bd65] py-2 text-sm font-bold text-[#08101c] disabled:cursor-not-allowed disabled:opacity-40"
            >
              Continue
            </button>
          </div>
        ) : migrationPrompt ? (
          <div className="space-y-4">
            {migrationDone ? (
              <>
                <div className="rounded-lg border border-emerald-500/40 bg-emerald-950/40 p-3 text-sm text-emerald-100">
                  {migrationDone}
                </div>
                <button
                  type="button"
                  onClick={onClose}
                  className="w-full rounded-lg bg-[#e5bd65] py-2 text-sm font-bold text-[#08101c]"
                >
                  Done
                </button>
              </>
            ) : (
              <>
                <p className="text-sm text-[#cbd5e1]">
                  We detected local browser data on this device:
                </p>
                <ul className="space-y-1 rounded-lg border border-[#24364d] bg-[#070d18] p-3 text-xs text-[#94a3b8]">
                  <li>• {migrationPrompt.decksCount} local saved deck(s)</li>
                  <li>• {migrationPrompt.lessonsCount} completed Academy tutorial lesson(s)</li>
                  {migrationPrompt.hasProfile && <li>• Local profile name & avatar</li>}
                </ul>
                <p className="text-xs text-[#94a3b8]">
                  Would you like to merge this local data into your account now?
                </p>
                <div className="flex gap-2">
                  <button
                    type="button"
                    disabled={busy}
                    onClick={handleRunMigration}
                    className="flex-1 rounded-lg bg-[#e5bd65] py-2 text-sm font-bold text-[#08101c] hover:bg-[#f2d282] disabled:opacity-50"
                  >
                    {busy ? "Importing..." : "Import to Account"}
                  </button>
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => pendingUser && finalizeAndClose(pendingUser)}
                    className="rounded-lg border border-[#24364d] px-4 py-2 text-sm text-[#cbd5e1] hover:bg-white/5"
                  >
                    Skip
                  </button>
                </div>
              </>
            )}
          </div>
        ) : (
          <form onSubmit={handleSubmit} className="space-y-3.5">
            <div className="flex gap-2 rounded-lg bg-[#070d18] p-1 text-xs">
              {(["login", "signup", "recover"] as const).map((tab) => (
                <button
                  key={tab}
                  type="button"
                  onClick={() => {
                    playUiClickSound();
                    setMode(tab);
                    setError("");
                  }}
                  className={`flex-1 rounded-md py-1.5 font-semibold transition ${
                    mode === tab
                      ? "bg-[#1a2942] text-[#f2d282] shadow"
                      : "text-[#94a3b8] hover:text-white"
                  }`}
                >
                  {tab === "login" ? "Log In" : tab === "signup" ? "Sign Up" : "Recover"}
                </button>
              ))}
            </div>

            <div>
              <label className="mb-1 block text-xs font-medium text-[#94a3b8]">
                Username (3–24 chars, unique, case-insensitive)
              </label>
              <input
                required
                minLength={3}
                maxLength={24}
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                placeholder="e.g. ShobuKirifuda"
                className="w-full rounded-lg border border-[#24364d] bg-[#070d18] px-3 py-2 text-sm text-white focus:border-[#38d5ff] focus:outline-none"
              />
            </div>

            {mode === "signup" && (
              <>
                <div>
                  <label className="mb-1 block text-xs font-medium text-[#94a3b8]">
                    Display Name (shown in matches & lobbies)
                  </label>
                  <input
                    minLength={3}
                    maxLength={24}
                    value={displayName}
                    onChange={(e) => setDisplayName(e.target.value)}
                    placeholder="Defaults to username"
                    className="w-full rounded-lg border border-[#24364d] bg-[#070d18] px-3 py-2 text-sm text-white focus:border-[#38d5ff] focus:outline-none"
                  />
                </div>
                <div>
                  <label className="mb-1 block text-xs font-medium text-[#94a3b8]">Avatar</label>
                  <div className="flex flex-wrap gap-1.5">
                    {humanAvatars.map((opt) => (
                      <button
                        key={opt.id}
                        type="button"
                        onClick={() => setAvatar(opt.id)}
                        title={opt.name}
                        className={`rounded-lg border p-1 transition ${
                          avatar === opt.id
                            ? "border-[#e5bd65] bg-[#e5bd65]/15"
                            : "border-[#24364d] bg-[#070d18] hover:border-white/30"
                        }`}
                      >
                        <AvatarBadge avatarId={opt.id} username={opt.name} size={28} />
                      </button>
                    ))}
                  </div>
                </div>
              </>
            )}

            {mode === "recover" && (
              <div>
                <label className="mb-1 block text-xs font-medium text-[#94a3b8]">
                  Single-Use Recovery Code
                </label>
                <input
                  required
                  value={recoveryCode}
                  onChange={(e) => setRecoveryCode(e.target.value)}
                  placeholder="XXXX-XXXX-XXXX"
                  className="w-full rounded-lg border border-[#24364d] bg-[#070d18] px-3 py-2 font-mono text-sm text-[#e5bd65] focus:border-[#38d5ff] focus:outline-none"
                />
              </div>
            )}

            <div>
              <label className="mb-1 block text-xs font-medium text-[#94a3b8]">
                {mode === "login"
                  ? "Password"
                  : mode === "recover"
                    ? "New Password (min 15 characters)"
                    : "Password (min 15 characters; spaces & passphrases encouraged)"}
              </label>
              <input
                type="password"
                required
                minLength={mode === "login" ? 1 : 15}
                maxLength={256}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder={mode === "login" ? "Enter passphrase" : "At least 15 characters"}
                className="w-full rounded-lg border border-[#24364d] bg-[#070d18] px-3 py-2 text-sm text-white focus:border-[#38d5ff] focus:outline-none"
              />
            </div>

            {mode !== "login" && (
              <div>
                <label className="mb-1 block text-xs font-medium text-[#94a3b8]">
                  Confirm Password
                </label>
                <input
                  type="password"
                  required
                  minLength={15}
                  maxLength={256}
                  value={confirmPassword}
                  onChange={(e) => setConfirmPassword(e.target.value)}
                  placeholder="Repeat passphrase"
                  className="w-full rounded-lg border border-[#24364d] bg-[#070d18] px-3 py-2 text-sm text-white focus:border-[#38d5ff] focus:outline-none"
                />
              </div>
            )}

            <button
              type="submit"
              disabled={busy}
              className="w-full rounded-lg bg-[#e5bd65] py-2.5 text-sm font-bold text-[#08101c] transition hover:bg-[#f2d282] disabled:opacity-50"
            >
              {busy
                ? "Please wait..."
                : mode === "signup"
                  ? "Create Account"
                  : mode === "recover"
                    ? "Recover & Reset Password"
                    : "Sign In"}
            </button>

            <div className="flex items-center justify-between pt-1 text-xs text-[#94a3b8]">
              <button
                type="button"
                onClick={onClose}
                className="underline decoration-[#475569] underline-offset-2 hover:text-white"
              >
                Continue as Guest
              </button>
              {mode === "login" && (
                <button
                  type="button"
                  onClick={() => setMode("recover")}
                  className="text-[#38d5ff] hover:underline"
                >
                  Forgot passphrase? Use recovery code
                </button>
              )}
            </div>
          </form>
        )}
      </div>
    </div>
  );
}
