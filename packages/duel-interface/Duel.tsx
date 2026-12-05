import { cardImageUrl } from "./cardImages";
import { APP_SHORT_VERSION } from "./version";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { AvatarBadge } from "./Avatar";
import { Opening, TurnClock } from "./Opening";
import { useDuel } from "./useDuel";
import { cardHasFlag, PLAYABLE_FLAG, TAP_ABILITY_FLAG, TAPPED_FLAG } from "./types";
import type {
  ActionMessage,
  ActionWarningMessage,
  CardState,
  DuelChatUserResolver,
  DuelChatUserTriggerRenderer,
  DuelFinishedMessage,
  MatchState,
  PlayerState,
  ShieldState,
} from "./types";
import { Card } from "./Card";
import { Button } from "./Button";
import { Popup } from "./Popup";
import { Action } from "./Action";
import { Chat, type ReceivedChatMessage } from "./Chat";
import { CardPreview, type CardPreviewPowerStats } from "./CardPreview";
import { MultiCardPreview } from "./MultiCardPreview";
import {
  cardCivilizations,
  getBattleAudio,
  isBattleAudioMuted,
  playCardDeselectSound,
  playCardPreviewSound,
  playCardSelectSound,
  playUiClickSound,
  setBattleAudioMuted,
  type BattleAudio,
  type BattleEffect,
  type BattleEffectKind,
  type BattleSoundCue,
  type Civilization,
} from "./battleEffects";

const scrollbarStyles = `
  .custom-scrollbar::-webkit-scrollbar {
    width: 8px;
    height: 8px;
  }
  
  .custom-scrollbar::-webkit-scrollbar-track {
    background: rgba(0, 0, 0, 0.2);
    border-radius: 4px;
  }
  
  .custom-scrollbar::-webkit-scrollbar-thumb {
    background: rgba(255, 255, 255, 0.3);
    border-radius: 4px;
  }
  
  .custom-scrollbar::-webkit-scrollbar-thumb:hover {
    background: rgba(255, 255, 255, 0.5);
  }
  
  .custom-scrollbar {
    scrollbar-width: thin;
    scrollbar-color: rgba(255, 255, 255, 0.3) rgba(0, 0, 0, 0.2);
  }
`;

export interface DuelProps {
  hostUrl: string;
  duelId: string;
  duelToken: string;
  playmat?: string;
  /**
   * Whether the opponent's cards are flipped from their natural orientation
   * towards the player looking at the screen. Defaults to false, which orients
   * them towards the opponent the way they would face across a physical table.
   * The opponent's mana is exempt: it always faces the player looking at the
   * screen, mirroring our own mana facing the opponent.
   */
  flipOpponentCards?: boolean;
  resolveChatUser?: DuelChatUserResolver;
  renderChatUserTrigger?: DuelChatUserTriggerRenderer;
  /**
   * Current usernames whose user-authored chat messages should be hidden.
   * Existing history is retained and re-filtered when this list changes.
   */
  blockedChatUsers?: readonly string[];
  devTools?: {
    cards: { uid: string; name: string }[];
    activePlayer: "host" | "ally" | "guest" | "rival" | "spectator";
    onPlayerSwitch: (player: "host" | "ally" | "guest" | "rival" | "spectator") => void;
  };
  onNewTurn?: (myTurn: boolean) => void;
  onStateChange?: (state: MatchState) => void;
  onBattleEvent?: (effect: BattleEffect) => void;
  onLeaveDuel?: () => void;
  onDuelFinished?: (message: DuelFinishedMessage) => void;
  onOpenSettings?: () => void;
}

type DragZone =
  | "hand"
  | "myPlayzone"
  | "opponentPlayzone"
  | "myManazone"
  | "opponentManazone"
  | "myShieldzone"
  | "opponentShieldzone";

interface DragState {
  virtualId: string;
  imageId: string;
  name?: string;
  sourceZone: DragZone;
  mouseX: number;
  mouseY: number;
  rotated?: boolean;
}

interface SelectedCard {
  virtualId: string;
  name: string;
  canPlay: boolean;
  hasTapAbility: boolean;
  zone: "hand" | "battlezone";
}

interface PreviewCard {
  name: string;
  imageId: string;
  powerStats?: CardPreviewPowerStats;
}

interface PreviewCards {
  text?: string;
  cards: PreviewCard[];
}

interface Action {}

/** How far a pointer may travel before a press counts as a drag rather than a
 * tap. A finger is much less precise than a mouse and always wobbles a little,
 * so touch needs more slack or every tap would be read as a drag. */
const MOUSE_DRAG_THRESHOLD = 5;
const TOUCH_DRAG_THRESHOLD = 12;

/** Below this the fixed 300px side column leaves too little room for the board,
 * so the chat moves into a drawer and the controls into a bar along the bottom.
 * Covers large phones in landscape and tablets in portrait, while laptops from
 * 1280 up keep the side column. Kept in step with the min-[1200px] classes that
 * size the floating overlays. */
const COMPACT_VIEWPORT_QUERY = "(max-width: 1199px)";

function useCompactViewport() {
  const [isCompact, setIsCompact] = useState(() =>
    typeof window === "undefined"
      ? false
      : window.matchMedia(COMPACT_VIEWPORT_QUERY).matches,
  );

  useEffect(() => {
    const query = window.matchMedia(COMPACT_VIEWPORT_QUERY);
    const update = () => setIsCompact(query.matches);

    update();
    query.addEventListener("change", update);

    return () => query.removeEventListener("change", update);
  }, []);

  return isCompact;
}

/** Leaving the duel, shown the same way on every screen size: a door with an
 * arrow heading out, in red because it forfeits the match. */
function ForfeitButton({ onClick }: { onClick: () => void }) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-label="Forfeit"
      title="Forfeit"
      className="dm-icon-button flex h-9 w-9 shrink-0 cursor-pointer items-center justify-center rounded-md transition-colors"
    >
      <svg
        xmlns="http://www.w3.org/2000/svg"
        className="h-5 w-5"
        viewBox="0 0 20 20"
        fill="currentColor"
      >
        <path
          fillRule="evenodd"
          d="M3 3a1 1 0 00-1 1v12a1 1 0 102 0V4a1 1 0 00-1-1zm10.293 9.293a1 1 0 001.414 1.414l3-3a1 1 0 000-1.414l-3-3a1 1 0 10-1.414 1.414L14.586 9H7a1 1 0 100 2h7.586l-1.293 1.293z"
          clipRule="evenodd"
        />
      </svg>
    </button>
  );
}

function DevToolSection({
  title,
  children,
}: {
  title: string;
  children: React.ReactNode;
}) {
  return (
    <fieldset className="border border-gray-700 rounded px-3 pb-3 pt-2">
      <legend className="px-2 text-xs text-gray-500">{title}</legend>
      {children}
    </fieldset>
  );
}

/** Public four-seat overview. Only the viewer's own full hand is exposed by
 * the server; the other panels receive card counts and publicly visible zones.
 * Miniatures preview all public creatures; the main battlefield can be switched between enemies.
 */
function TeamArenaStrip({
  state,
  activeEffectPlayers,
  onPreview,
}: {
  state: MatchState;
  activeEffectPlayers: ReadonlySet<string>;
  onPreview: (uid: string, name: string, card?: CardState) => void;
}) {
  if (!state.teamDuel || !state.teammate || !state.otherOpponent) return null;
  const teamA = state.teamIndex === 1 ? [state.opponent, state.otherOpponent] : [state.me, state.teammate];
  const teamB = state.teamIndex === 1 ? [state.me, state.teammate] : [state.opponent, state.otherOpponent];
  return <section className="dm-teams" aria-label="Four player team status">
    {[teamA, teamB].map((team, i) => <div className={`dm-team dm-team-${i}`} key={i}>
      <span className="dm-team-label">TEAM {i === 0 ? "A" : "B"}</span>
      {team.map((player, j) => <div
        key={j}
        className={`dm-seat ${state.activeUsername === player.username && !player.eliminated ? "dm-seat-active" : ""} ${player.eliminated ? "dm-seat-eliminated" : ""} ${activeEffectPlayers.has(player.username) ? "dm-seat-fx" : ""}`}
      >
        <div className="dm-seat-name" title={player.username}>
          <AvatarBadge avatarId={player.avatar} username={player.username} size={18} />
          <span className="dm-seat-name-text">{player.username}{player === state.me && !state.spectator ? " · You" : ""}</span>
          {player.eliminated && <span className="dm-ko-badge">KO</span>}
        </div>
        <div className="dm-seat-stats" title="Shields / mana / hand / creatures">
          {player.eliminated ? "Eliminated" : `${player.shieldzone.length} S · ${player.manazone.length} M · ${player.handCount} H · ${player.playzone.length} C`}
        </div>
        <div className="dm-seat-cards">{player.playzone.slice(0,5).map(card => <button type="button" key={card.virtualId} onClick={() => onPreview(card.uid, card.name, card)} aria-label={`Inspect ${card.name}`}><img src={cardImageUrl(card.uid)} alt="" loading="lazy" /></button>)}{player.playzone.length > 5 && <span>+{player.playzone.length-5}</span>}</div>
      </div>)}
    </div>)}
  </section>;
}

function GraceCountdown({ deadline, remainingMs }: { deadline?: number; remainingMs?: number }) {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    if (!deadline) return;
    setNow(Date.now());
    const id = window.setInterval(() => setNow(Date.now()), 500);
    return () => window.clearInterval(id);
  }, [deadline]);
  const secs = deadline
    ? Math.max(0, Math.ceil((deadline - now) / 1000))
    : Math.max(0, Math.ceil((remainingMs ?? 0) / 1000));
  return <span>{Math.floor(secs / 60)}:{String(secs % 60).padStart(2, "0")}</span>;
}

type ActiveEffect = BattleEffect & { id: number };
const effectLabels: Record<BattleEffectKind, string> = {
  summon: "Creature summoned",
  mana: "Mana charged",
  spell: "Spell cast",
  death: "Creature lost",
  combat: "Creature battle",
  attack_blocked: "Attack blocked",
  shield_break: "Shield shattered",
  player_defeated: "Duelist defeated",
};
const effectSymbols: Record<BattleEffectKind, string> = {
  summon: "✦",
  mana: "◈",
  spell: "◇",
  death: "✧",
  combat: "⚔",
  attack_blocked: "⛨",
  shield_break: "✶",
  player_defeated: "✕",
};

function formatDuration(seconds: number): string {
  const safe = Math.max(0, Math.floor(seconds));
  const mins = Math.floor(safe / 60);
  const secs = safe % 60;
  return mins > 0 ? `${mins}m ${secs}s` : `${secs}s`;
}

export function Duel({
  duelId,
  duelToken,
  hostUrl,
  playmat,
  flipOpponentCards = false,
  resolveChatUser,
  renderChatUserTrigger,
  blockedChatUsers,
  devTools,
  onLeaveDuel,
  onDuelFinished,
  onNewTurn,
  onStateChange,
  onBattleEvent,
  onOpenSettings,
}: DuelProps) {
  const [action, setAction] = useState<ActionMessage | null>(null);
  const [actionRevision, setActionRevision] = useState(0);
  const [actionError, setActionError] = useState<ActionWarningMessage | null>(
    null,
  );
  const [chatMessages, setChatMessages] = useState<ReceivedChatMessage[]>([]);
  const [wait, setWait] = useState("");
  const [warningMessage, setWarningMessage] = useState("");
  const [dots, setDots] = useState<"." | ".." | "...">(".");
  const [duelFinishedCountdown, setDuelFinishedCountdown] = useState<
    number | null
  >(null);
  const [duelFinishedRedirectFailed, setDuelFinishedRedirectFailed] =
    useState(false);
  const [confirmForfeit, setConfirmForfeit] = useState(false);
  const [viewOtherOpponent, setViewOtherOpponent] = useState(false);

  const [effects, setEffects] = useState<ActiveEffect[]>([]);
  const effectSequence = useRef(0);
  const effectTimers = useRef<number[]>([]);
  const audio = useRef<BattleAudio | null>(null);
  const [muted, setMuted] = useState(() => isBattleAudioMuted());
  const mutedRef = useRef(muted);
  mutedRef.current = muted;
  useEffect(() => {
    const engine = getBattleAudio();
    audio.current = engine;
    const unlock = () => { if (!mutedRef.current) engine.unlock(); };
    window.addEventListener("pointerdown", unlock);
    window.addEventListener("keydown", unlock);
    return () => {
      window.removeEventListener("pointerdown", unlock);
      window.removeEventListener("keydown", unlock);
      audio.current = null;
      effectTimers.current.forEach(window.clearTimeout);
      effectTimers.current = [];
    };
  }, []);
  const receiveEffect = (effect: BattleEffect) => {
    onBattleEvent?.(effect);
    const id = ++effectSequence.current;
    setEffects(current => [...current.slice(-7), { ...effect, id }]);
    const timer = window.setTimeout(() => {
      setEffects(current => current.filter(e => e.id !== id));
      effectTimers.current = effectTimers.current.filter(t => t !== timer);
    }, 1700);
    effectTimers.current.push(timer);
  };
  const receiveSoundCue = (cue: BattleSoundCue) => {
    if (!mutedRef.current) {
      audio.current?.play(cue.kind, { civilizations: cue.civilizations });
    }
  };
  const playUiClick = () => {
    if (!mutedRef.current) {
      audio.current?.play("ui_click");
    }
  };
  const toggleSound = () => {
    const next = !muted;
    mutedRef.current = next;
    setMuted(next);
    setBattleAudioMuted(next);
    if (!next) {
      audio.current?.unlock();
      audio.current?.play("ui_click");
    }
  };

  const {
    connected,
    error,
    duelFinished,
    send,
    sendJoinMatch,
    sendEndTurn,
    sendAddToBattlezone,
    sendAddToManazone,
    sendAttackPlayer,
    sendAttackCreature,
    sendTapAbility,
    sendResign,
    sendAction,
    sendChat,
    state,
    opening,
    opponentDisconnected,
    reconnecting,
  } = useDuel({
    hostUrl,
    duelId,
    duelToken,
    onBattleEffect: receiveEffect,
    onSoundCue: receiveSoundCue,
    onStateChange,
    onActionMessage: (nextAction) => {
      setAction(nextAction);
      setActionError(null);
      setActionRevision((revision) => revision + 1);
    },
    onActionError: setActionError,
    onActionClose: () => {
      setAction(null);
      setActionError(null);
    },
    onChat: (data) => {
      setChatMessages((prev) => [...prev, { ...data, receivedAt: Date.now() }]);
    },
    onChatHistory: (history) => {
      const now = Date.now();
      setChatMessages(
        history.map((msg, idx) => ({
          ...msg,
          receivedAt: now - (history.length - idx) * 100,
        })),
      );
    },
    onWarning: (data) => {
      setWarningMessage(data.message);
    },
    onWait: (data) => {
      setWait(data.message);
    },
    onEndWait: () => {
      setWait("");
    },
  });

  // Whose turn it is only reaches the client as part of the match state, so a
  // new turn is the turn changing from the one previously seen rather than an
  // event of its own.
  const myTurn = state?.myTurn;
  const boardOpponent = (viewOtherOpponent && state?.otherOpponent) || state?.opponent;
  const displayedEnemySeat = state?.teamDuel && state.seat
    ? (state.seat <= 2 ? 3 : 1) + ((state.seat - 1) % 2 === 0 ? (viewOtherOpponent ? 1 : 0) : (viewOtherOpponent ? 0 : 1))
    : undefined;
  const previousMyTurnRef = useRef<boolean | null>(null);

  useEffect(() => {
    if (myTurn === undefined) {
      return;
    }

    const previousMyTurn = previousMyTurnRef.current;
    previousMyTurnRef.current = myTurn;

    // The first state of the connection describes the turn already in progress,
    // whether the duel just started or the player reconnected mid-duel.
    if (previousMyTurn === null || previousMyTurn === myTurn) {
      return;
    }

    if (myTurn && !mutedRef.current) {
      audio.current?.play("turn_start");
    }
    onNewTurn?.(myTurn);
  }, [myTurn, onNewTurn]);

  useEffect(() => {
    if (!duelFinished) {
      return;
    }

    setWarningMessage("");
    setWait("");
    setAction(null);
    setActionError(null);
    setConfirmForfeit(false);
    setDuelFinishedCountdown(5);
    setDuelFinishedRedirectFailed(false);

    let countdown = 5;
    const interval = window.setInterval(() => {
      countdown -= 1;

      if (countdown <= 0) {
        window.clearInterval(interval);
        setDuelFinishedCountdown(0);
        onDuelFinished?.(duelFinished);

        window.setTimeout(() => {
          setDuelFinishedRedirectFailed(true);
        }, 3000);
        return;
      }

      setDuelFinishedCountdown(countdown);
    }, 1000);

    return () => {
      window.clearInterval(interval);
    };
  }, [duelFinished, onDuelFinished]);

  const duelFinishedWinner = duelFinished?.winnerTeam !== undefined && duelFinished.winnerTeam >= 0
    ? `Team ${duelFinished.winnerTeam === 0 ? "A" : "B"} (${duelFinished.winner?.username ?? "duelists"})`
    : duelFinished?.winner?.username ?? duelFinished?.winner?.uid ?? "No winner";

  const viewerIsWinner = !!duelFinished && !!state && !state.spectator && (
    state.teamDuel
      ? duelFinished.winnerTeam !== undefined && duelFinished.winnerTeam >= 0 && duelFinished.winnerTeam === state.teamIndex
      : duelFinished.winner?.username === state.me.username
  );

  const duelFinishedStatusText =
    duelFinishedCountdown !== null && duelFinishedCountdown > 0
      ? `Returning to room lobby in ${duelFinishedCountdown}...`
      : "Returning to room lobby...";

  const isCompact = useCompactViewport();
  const [chatOpen, setChatOpen] = useState(false);
  useEffect(() => { if (!isCompact) setChatOpen(false); }, [isCompact]);

  const [previewCard, setPreviewCard] = useState<PreviewCard | null>(null);
  const openCardPreview = useCallback(
    (
      imageId: string,
      name: string,
      card?: Pick<
        CardState,
        "hasPower" | "basePower" | "currentPower" | "attackingPower"
      >,
    ) => {
      if (!imageId) return;
      playCardPreviewSound();
      setPreviewCard({
        imageId,
        name: name || "",
        powerStats: card?.hasPower
          ? {
              hasPower: card.hasPower,
              basePower: card.basePower,
              currentPower: card.currentPower,
              attackingPower: card.attackingPower,
            }
          : undefined,
      });
    },
    [],
  );
  const [spectatorHandTab, setSpectatorHandTab] = useState(0);
  const [multiCardView, setMultiCardView] = useState<{
    cards: { imageId: string; name: string }[];
    title: string;
  } | null>(null);

  const avatarByUsername = useMemo(() => {
    const map = new Map<string, string>();
    if (!state) return map;
    for (const p of [
      state.me,
      state.opponent,
      state.teammate,
      state.otherOpponent,
    ]) {
      if (p?.username && p.avatar) {
        map.set(p.username.trim().toLowerCase(), p.avatar);
      }
    }
    return map;
  }, [state]);

  const [selectedCardId, setSelectedCardId] = useState<string | null>(null);
  const selectedCard = useMemo<SelectedCard | null>(() => {
    if (!selectedCardId || !state?.myTurn) return null;
    const hand = state.me.hand.find(c => c.virtualId === selectedCardId);
    const card = hand || state.me.playzone.find(c => c.virtualId === selectedCardId);
    return card ? { virtualId: card.virtualId, name: card.name, canPlay: cardHasFlag(card.flags, PLAYABLE_FLAG), hasTapAbility: cardHasFlag(card.flags, TAP_ABILITY_FLAG), zone: hand ? "hand" : "battlezone" } : null;
  }, [selectedCardId, state]);
  useEffect(() => { setSelectedCardId(null); }, [state]);

  useEffect(() => {
    const interval = setInterval(() => {
      setDots((prev) => {
        if (prev === ".") return "..";
        if (prev === "..") return "...";
        return ".";
      });
    }, 500);

    return () => clearInterval(interval);
  }, []);

  const [dragState, setDragState] = useState<DragState | null>(null);
  const [dropZone, setDropZone] = useState<DragZone | null>(null);
  const [dragStartPosition, setDragStartPosition] = useState<{
    x: number;
    y: number;
    virtualId: string;
    imageId: string;
    name?: string;
    sourceZone: DragZone;
    rotated: boolean;
    threshold: number;
  } | null>(null);

  const handleCardDragStart = (
    virtualId: string,
    imageId: string,
    name: string | undefined,
    sourceZone: DragZone,
    rotated: boolean,
    e: React.PointerEvent,
  ) => {
    // Ignore non-primary pointers and mouse buttons.
    if (!e.isPrimary || e.button !== 0) {
      return;
    }

    // Record start position but don't start dragging yet
    setDragStartPosition({
      x: e.clientX,
      y: e.clientY,
      virtualId,
      imageId,
      name,
      sourceZone,
      rotated,
      // A finger is far less precise than a mouse, so it needs more slack
      // before a tap counts as a drag.
      threshold: e.pointerType === "mouse" ? MOUSE_DRAG_THRESHOLD : TOUCH_DRAG_THRESHOLD,
    });
  };

  const handleMouseMove = (e: PointerEvent) => {
    const clientX = e.clientX;
    const clientY = e.clientY;

    // Check if we should start dragging based on threshold
    if (dragStartPosition && !dragState) {
      const deltaX = Math.abs(clientX - dragStartPosition.x);
      const deltaY = Math.abs(clientY - dragStartPosition.y);

      if (
        deltaX > dragStartPosition.threshold ||
        deltaY > dragStartPosition.threshold
      ) {
        // Start dragging
        setDragState({
          virtualId: dragStartPosition.virtualId,
          imageId: dragStartPosition.imageId,
          name: dragStartPosition.name,
          sourceZone: dragStartPosition.sourceZone,
          mouseX: clientX,
          mouseY: clientY,
          rotated: dragStartPosition.rotated,
        });
        // Select the card being dragged
        setSelectedCardId(dragStartPosition.virtualId);
        setDragStartPosition(null);
        setDropZone(findDropZone(clientX, clientY));
      }
      return;
    }

    if (!dragState) return;

    setDragState({
      ...dragState,
      mouseX: clientX,
      mouseY: clientY,
    });

    setDropZone(findDropZone(clientX, clientY));
  };

  const findDropZone = (x: number, y: number): DragZone | null => {
    // Hit-test the visible element; scrolled-out zones must not receive drops.
    return (document.elementFromPoint(x, y)?.closest("[data-dropzone]")?.getAttribute("data-dropzone") as DragZone | null) ?? null;
  };

  const handleMouseUp = (e: PointerEvent) => {
    const targetZone = findDropZone(e.clientX, e.clientY);
    // If we have a dragStartPosition but no dragState, it's a click
    if (dragStartPosition && !dragState && state?.myTurn) {
      const willDeselect = selectedCardId === dragStartPosition.virtualId;
      if (willDeselect) {
        playCardDeselectSound();
      } else {
        playCardSelectSound();
      }
      setSelectedCardId((prev) =>
        prev === dragStartPosition.virtualId
          ? null
          : dragStartPosition.virtualId,
      );
      setDragStartPosition(null);
      return;
    }

    if (!dragState || !targetZone || !state?.myTurn) {
      setDragState(null);
      setDropZone(null);
      setDragStartPosition(null);
      return;
    }

    // Handle drop actions based on source and target zones
    if (dragState.sourceZone === "hand" && targetZone === "myManazone") {
      sendAddToManazone(dragState.virtualId);
    } else if (dragState.sourceZone === "hand" && targetZone === "myPlayzone") {
      sendAddToBattlezone(dragState.virtualId);
    } else if (
      dragState.sourceZone === "myPlayzone" &&
      targetZone === "opponentPlayzone"
    ) {
      sendAttackCreature(dragState.virtualId, displayedEnemySeat);
    } else if (
      dragState.sourceZone === "myPlayzone" &&
      targetZone === "opponentShieldzone"
    ) {
      sendAttackPlayer(dragState.virtualId, displayedEnemySeat);
    }

    setDragState(null);
    setDropZone(null);
    setDragStartPosition(null);
  };

  const handlePointerCancel = () => {
    setDragState(null);
    setDropZone(null);
    setDragStartPosition(null);
  };

  useEffect(() => {
    if (dragState || dragStartPosition) {
      window.addEventListener("pointermove", handleMouseMove);
      window.addEventListener("pointerup", handleMouseUp);
      // A pointer can be taken away mid gesture, by the system or by a browser
      // scroll gesture winning. Without this the card would stay stuck to the
      // cursor with no way to drop it.
      window.addEventListener("pointercancel", handlePointerCancel);

      return () => {
        window.removeEventListener("pointermove", handleMouseMove);
        window.removeEventListener("pointerup", handleMouseUp);
        window.removeEventListener("pointercancel", handlePointerCancel);
      };
    }
  }, [dragState, dropZone, dragStartPosition, displayedEnemySeat, state?.myTurn, state?.turnId]);

  useEffect(() => {
    if (connected) {
      sendJoinMatch();
    }
  }, [connected]);

  if (opening && !duelFinished) {
    return <Opening opening={opening} connected={connected} muted={muted} onToggleSound={toggleSound} onChoice={choice => send({ header: "opening_choice", phase: opening.phase, round: opening.round, ...choice })} />;
  }
  if (!state || !boardOpponent) {
    return <div className="min-h-screen flex items-center justify-center bg-[#060910] text-[#f0f4ff]">
      <div className="rounded-xl border border-[#24364d] bg-[#0b1322] px-8 py-7 text-center shadow-2xl">
        <div className="text-lg font-bold tracking-wide">Duel Masters · Arena</div>
        <p className="mt-2 text-sm text-[#94a3b8]">Connecting to the duel table…</p>
      </div>
    </div>;
  }

  const isSpectating = state.spectator;

  const getValidDropZones = (sourceZone: DragZone): DragZone[] => {
    if (sourceZone === "hand") {
      const zones: DragZone[] = ["myPlayzone", "myManazone"];
      return zones;
    }
    if (sourceZone === "myPlayzone") {
      return ["opponentPlayzone", "opponentShieldzone"];
    }
    return [];
  };

  const isValidDropZone = (zone: DragZone): boolean => {
    if (!dragState) return false;
    return getValidDropZones(dragState.sourceZone).includes(zone);
  };

  const getDropZoneColor = (zone: DragZone): "green" | "red" | null => {
    if (!dragState || !isValidDropZone(zone)) return null;

    // Check if the action is actually allowed
    if (dragState.sourceZone === "hand") {
      // Find the card being dragged
      const draggedCard = state?.me.hand.find(
        (c) => c.virtualId === dragState.virtualId,
      );

      if (zone === "myPlayzone") {
        // Check if card can be played. Attacking or using a tap ability moves
        // the match into the attack step, after which nothing can be summoned.
        return draggedCard &&
          cardHasFlag(draggedCard.flags, PLAYABLE_FLAG) &&
          !state?.hasAttackedThisRound
          ? "green"
          : "red";
      }

      if (zone === "myManazone") {
        // Check if mana can be added
        return !state?.hasAddedManaThisRound &&
          !state?.hasAttackedThisRound &&
          state?.canChargeManaThisRound
          ? "green"
          : "red";
      }
    }

    // Check if attacking opponent's battlezone when it's empty
    if (dragState.sourceZone === "myPlayzone" && zone === "opponentPlayzone") {
      // If opponent has no creatures, highlight red
      return boardOpponent.playzone.length === 0 ? "red" : "green";
    }

    // For other zones (attacking shields), always green if valid
    return "green";
  };

  /** The card actions and End turn button. On a narrow screen these move out of
   * the side column into a bar along the bottom, because they are the controls a
   * player needs constantly and the column itself is hidden there. */
  const renderControls = (compact: boolean) => {
    if (isSpectating) {
      return null;
    }

    if (state.me.eliminated) {
      if (compact) {
        return (
          <div className="dm-controls-layout">
            <div className="dm-controls-actions">
              <span className="dm-control-hint dm-eliminated-hint">You were eliminated · Watching teammate</span>
            </div>
          </div>
        );
      }
      return (
        <div className="dm-command-panel">
          <span className="dm-eyebrow">Match status</span>
          <p className="dm-control-hint dm-eliminated-hint">You have been knocked out. Your teammate is still in the fight!</p>
        </div>
      );
    }

    // Attacking or activating a tap ability moves the match into the attack
    // step, and the server refuses summons, casts and mana charging from there
    // on. Disabling the buttons blocks the click outright, so the reason the
    // server would have replied with is surfaced as a tooltip instead.
    const cantSummon = state.hasAttackedThisRound;
    const summonDisabledTooltip = cantSummon
      ? "You can't summon creatures after attacking or using a tap ability"
      : "You don't have enough mana to play this card";

    const cantChargeMana =
      state.hasAddedManaThisRound ||
      state.hasAttackedThisRound ||
      !state.canChargeManaThisRound;
    const chargeManaDisabledTooltip = state.hasAddedManaThisRound
      ? "You've already added mana to your manazone this turn"
      : state.hasAttackedThisRound
        ? "You can't charge mana after attacking or using a tap ability"
        : "You can't charge mana after playing creatures or spells";

    const cardActions = selectedCard && state.myTurn && (
      <div className={compact ? "dm-action-group" : "dm-action-group dm-action-desktop"}>
        <div
          className={`overflow-hidden text-ellipsis whitespace-nowrap text-xs ${
            compact
              ? // The board already highlights the selected card, so on a phone
                // the name yields to the buttons rather than squeezing them.
                "hidden min-w-0 shrink sm:block sm:max-w-[8rem]"
              : "flex-1"
          }`}
        >
          {selectedCard.name}
        </div>
        <button className="dm-inspect" type="button" onClick={() => { const c = [...state.me.hand, ...state.me.playzone].find(c => c.virtualId === selectedCard.virtualId); if (c) openCardPreview(c.uid, c.name, c); }} aria-label="Inspect selected card" title="Inspect selected card">ⓘ</button>
        {selectedCard.zone === "hand" && (
          <div className="dm-action-buttons">
            <div className="flex-1 min-w-0">
              <Button
                onClick={() => sendAddToBattlezone(selectedCard.virtualId)}
                disabled={!selectedCard.canPlay || cantSummon}
                disabledTooltip={summonDisabledTooltip}
              >
                Play
              </Button>
            </div>
            <div className="flex-1 min-w-0">
              <Button
                onClick={() => sendAddToManazone(selectedCard.virtualId)}
                disabled={cantChargeMana}
                disabledTooltip={chargeManaDisabledTooltip}
              >
                {compact ? "Mana" : "Charge mana"}
              </Button>
            </div>
          </div>
        )}

        {selectedCard.zone === "battlezone" && (
          <div className="dm-action-buttons">
            <div className="flex-1 min-w-0">
              <Button
                onClick={() => sendAttackPlayer(selectedCard.virtualId)}
              >
                {compact ? "Attack" : "Attack player"}
              </Button>
            </div>
            <div className="flex-1 min-w-0">
              <Button
                onClick={() => sendAttackCreature(selectedCard.virtualId)}
              >
                {compact ? "Battle" : "Battle creature"}
              </Button>
            </div>
            {selectedCard.hasTapAbility && (
              <div className="flex-1 min-w-0">
                <Button
                  onClick={() => sendTapAbility(selectedCard.virtualId)}
                >
                  Tap
                </Button>
              </div>
            )}
          </div>
        )}
      </div>
    );

    if (compact) {
      return (
        <div className="dm-controls-layout">
          <div className="dm-controls-actions">{cardActions || <span className="dm-control-hint">{state.myTurn ? "Select a card" : "Waiting for turn"}</span>}</div>
          <div className="dm-end-turn">
            <Button
              onClick={sendEndTurn}
              disabled={!state.myTurn}
              disabledTooltip="It's not your turn"
            >
              End turn
            </Button>
          </div>
        </div>
      );
    }

    return (
      <>
        <div className="dm-command-panel">
          <span className="dm-eyebrow">Card actions</span>
          {cardActions || <p className="dm-control-hint">{state.myTurn ? "Select a card to play, charge mana or attack." : "Waiting for your turn."}</p>}
        </div>
        <div className="dm-end-turn">
          <Button
            onClick={sendEndTurn}
            disabled={!state.myTurn}
            disabledTooltip="It's not your turn"
          >
            End turn
          </Button>
        </div>
      </>
    );
  };

  const renderPlayerBar = (player: PlayerState, mine: boolean) => (
    <div className={`dm-player-bar ${mine ? "dm-player-friendly" : "dm-player-enemy"} ${player.eliminated ? "dm-player-eliminated" : ""}`}>
      <AvatarBadge avatarId={player.avatar} username={player.username} size={20} />
      <strong title={player.username}>{player.username}</strong>
      {player.isBot && (
        <span className="inline-flex items-center rounded bg-sky-500/20 px-1.5 py-0.5 text-[10px] font-semibold uppercase tracking-wide text-sky-200 border border-sky-400/35">
          {player.botDifficulty === "beginner" ? "Bot · Beginner" : "Bot · AI"}
        </span>
      )}
      <span className="dm-player-side">{mine ? isSpectating ? "Team A" : "You" : "Enemy"}</span>
      {player.eliminated && <span className="dm-ko-badge">ELIMINATED</span>}
      <div className="dm-player-stats"><span title="Cards in hand">H {player.handCount}</span><span title="Deck cards">D {player.deck}</span><button type="button" title="Inspect graveyard" aria-label={`Inspect ${player.username}'s graveyard (${player.graveyard.length})`} onClick={() => { playUiClick(); setMultiCardView({title: `${player.username}'s graveyard`, cards: player.graveyard.map(c => ({imageId:c.uid,name:c.name}))}); }}>G {player.graveyard.length}</button></div>
    </div>
  );
  const renderZone = (zone: DragZone, label: string, cards: (CardState | ShieldState)[], player: PlayerState, flipped: boolean) => {
    const ownInteractive = !isSpectating && !state.me.eliminated && state.myTurn && (zone === "hand" || zone === "myPlayzone");
    const field = zone === "myPlayzone" || zone === "opponentPlayzone";
    const shield = zone === "myShieldzone" || zone === "opponentShieldzone";
    const mana = zone === "myManazone" || zone === "opponentManazone";
    const localEffects = field
      ? effects.filter(
          (e) =>
            (e.player === player.username && e.kind !== "combat" && e.kind !== "mana") ||
            (e.kind === "combat" && e.targetPlayer === player.username),
        )
      : shield
        ? effects.filter((e) => e.kind === "shield_break" && e.player === player.username)
        : mana
          ? effects.filter((e) => e.kind === "mana" && e.player === player.username)
          : [];
    const summonCivsMap = new Map<string, Civilization[]>();
    const manaCivsMap = new Map<string, Civilization[]>();
    const combatRoleMap = new Map<string, "attacker" | "defender" | "blocker">();
    if (field) {
      for (const e of effects) {
        if (e.kind === "summon" && e.player === player.username && e.card?.virtualId) {
          summonCivsMap.set(e.card.virtualId, cardCivilizations(e.card));
        } else if (e.kind === "attack_blocked" && e.player === player.username && e.card?.virtualId) {
          combatRoleMap.set(e.card.virtualId, "blocker");
        } else if (e.kind === "combat") {
          if (e.player === player.username && e.card?.virtualId) {
            combatRoleMap.set(e.card.virtualId, "attacker");
          }
          if (e.targetPlayer === player.username && e.targetCard?.virtualId) {
            combatRoleMap.set(e.targetCard.virtualId, "defender");
          }
        }
      }
    } else if (mana) {
      for (const e of localEffects) {
        if (e.card?.virtualId) {
          manaCivsMap.set(
            e.card.virtualId,
            e.civilizations?.length ? e.civilizations : cardCivilizations(e.card),
          );
        }
      }
    }
    const color = getDropZoneColor(zone);
    return <section className={`dm-zone ${field ? "dm-zone-field" : ""} ${mana ? "dm-zone-mana" : ""} ${zone === "hand" ? "dm-zone-hand" : ""} ${zone.startsWith("opponent") ? "dm-zone-enemy" : "dm-zone-friendly"} ${color ? `dm-drop-${color}` : ""} ${dropZone === zone ? "dm-drop-active" : ""}`} data-dropzone={zone} data-dm-zone={zone} aria-label={`${label} (${cards.length})`}>
      <div className="dm-zone-label"><span>{label}</span><b>{cards.length}</b></div>
      <div className="dm-zone-scroll custom-scrollbar"><div className="dm-zone-cards">
        {cards.length ? cards.map(CreateCard({
          flipped, shieldMap: player.shieldMap, dragState, zone, draggable: ownInteractive, interactable: ownInteractive,
          selected: id => ownInteractive && id === selectedCardId,
          summonIds: new Set(localEffects.filter(e => e.kind === "summon").map(e => e.card?.virtualId)),
          summonCivsMap,
          manaIds: new Set(localEffects.filter(e => e.kind === "mana").map(e => e.card?.virtualId)),
          manaCivsMap,
          combatRoleMap,
          inHand: zone === "hand",
          showPower: field,
          onDragStart: handleCardDragStart,
          onRightClick: (imageId, name, cardObj) => openCardPreview(imageId, name || "", cardObj),
        })) : <span className="dm-empty">{field ? "No creatures" : zone === "hand" ? "No cards in hand" : "Empty"}</span>}
      </div></div>
      {localEffects.filter(e => e.kind !== "summon").slice(-2).map(e => {
        const civs: (Civilization | "default")[] =
          e.kind === "spell" || e.kind === "mana"
            ? (e.civilizations?.length ? e.civilizations : ["water"])
            : [];
        return <div aria-hidden="true" className={`dm-zone-fx dm-zone-fx-${e.kind} ${civs[0] ? `dm-civ-${civs[0]}` : ""}`} key={e.id}>
          {e.kind === "death" && e.card && <img src={cardImageUrl(e.card.uid)} alt="" />}
          {e.kind === "spell" ? (
            civs.map(civ => (
              <span key={civ} className={`dm-vfx-layer dm-vfx-${civ}`}>
                <i/><i/><i/><i/><i/><i/>
              </span>
            ))
          ) : e.kind === "mana" ? (
            <>
              <span className="dm-mana-sweep" />
              <i/><i/><i/><i/><i/><i/>
            </>
          ) : e.kind === "attack_blocked" ? (
            <>
              <span className="dm-barrier-arc" />
              <i/><i/><i/><i/><i/><i/>
            </>
          ) : e.kind === "combat" ? (
            <>
              <span className="dm-slash dm-slash-a" />
              <span className="dm-slash dm-slash-b" />
              <span className="dm-clash-core" />
              <i/><i/><i/><i/>
            </>
          ) : (
            <><i/><i/><i/><i/><i/><i/></>
          )}
        </div>;
      })}
    </section>;
  };

  const activeEffectPlayers = new Set(effects.map(e => e.player));
  const currentPhaseIndex = state.myTurn
    ? (state.hasAttackedThisRound ? 2 : state.hasAddedManaThisRound || !state.canChargeManaThisRound ? 1 : 0)
    : -1;

  return (
    <>
      <style>{scrollbarStyles}</style>
      <div
        className="dm-arena custom-scrollbar"
        style={{
          height: "100dvh",
          ...(playmat && {
            backgroundImage: `url(${JSON.stringify(playmat)}), linear-gradient(45deg, rgb(29, 33, 42), rgb(20, 16, 21))`,
            backgroundPosition: "center",
          }),
          ...(dragState && { cursor: "grabbing" }),
        }}
      >
        {/* On a narrow screen this column is replaced by a chat drawer and a
            bottom control bar, so the board can use the full width. */}
        <div
          className={
            isCompact
              ? "dm-sidebar dm-drawer" + (chatOpen ? " dm-drawer-open" : "")
              : "dm-sidebar"
          }
        >
          <div className="dm-brand"><span className="dm-brand-mark">◇</span><div><strong>DUEL MASTERS</strong><small>ARENA / V{APP_SHORT_VERSION}</small></div></div>
          {isCompact && (
            <div className="flex shrink-0 items-center justify-between">
              <span className="text-sm font-semibold">Chat</span>
              <button
                type="button"
                onClick={() => { playUiClick(); setChatOpen(false); }}
                aria-label="Close chat"
                className="flex h-8 w-8 cursor-pointer items-center justify-center rounded-full bg-gray-800 text-gray-300 transition-colors hover:bg-gray-700"
              >
                <svg
                  xmlns="http://www.w3.org/2000/svg"
                  className="h-5 w-5"
                  viewBox="0 0 20 20"
                  fill="currentColor"
                >
                  <path
                    fillRule="evenodd"
                    d="M4.293 4.293a1 1 0 011.414 0L10 8.586l4.293-4.293a1 1 0 111.414 1.414L11.414 10l4.293 4.293a1 1 0 01-1.414 1.414L10 11.414l-4.293 4.293a1 1 0 01-1.414-1.414L8.586 10 4.293 5.707a1 1 0 010-1.414z"
                    clipRule="evenodd"
                  />
                </svg>
              </button>
            </div>
          )}

          {/* Devtools */}
          {devTools && (
            <div className="bg-black/30 rounded-md overflow-hidden p-3 text-sm">
              <p className="mb-3 font-semibold">Development Tools</p>

              <DevToolSection title="View a seat">
                <div className="grid grid-cols-2 gap-1.5">
                  {([
                    ["host", "A · Seat 1"],
                    ["ally", "A · Seat 2"],
                    ["guest", "B · Seat 1"],
                    ["rival", "B · Seat 2"],
                    ["spectator", "Spectator"],
                  ] as const).map(([role, label]) => (
                    <Button key={role} variant={devTools.activePlayer === role ? "default" : "gray"}
                      onClick={() => devTools.onPlayerSwitch(role)}>{label}</Button>
                  ))}
                </div>
              </DevToolSection>

              <div className="mt-3">
                <DevToolSection title="Initialize">
                  <Button variant="gray" onClick={() => sendChat("/init all")}>
                    Initialize zones with 1 of each race
                  </Button>
                </DevToolSection>
              </div>

              <div className="mt-3">
                <DevToolSection title="Add Cards">
                  <div className="flex gap-2">
                    <div className="flex-1">
                      <select
                        className="w-full bg-gray-800 text-white pl-2 pr-8 py-[0.4rem] rounded border border-gray-700 focus:outline-none focus:border-blue-500 text-xs appearance-none bg-[url('data:image/svg+xml;charset=utf-8,%3Csvg%20xmlns%3D%22http%3A%2F%2Fwww.w3.org%2F2000%2Fsvg%22%20width%3D%2212%22%20height%3D%2212%22%20viewBox%3D%220%200%2012%2012%22%3E%3Cpath%20fill%3D%22%23ffffff%22%20d%3D%22M6%209L1%204h10z%22%2F%3E%3C%2Fsvg%3E')] bg-[length:12px_12px] bg-[position:right_0.5rem_center] bg-no-repeat"
                        id="card-selector"
                        defaultValue=""
                      >
                        <option value="" disabled>
                          Select a card...
                        </option>
                        {devTools?.cards.map((card) => (
                          <option key={card.uid} value={card.uid}>
                            {card.name}
                          </option>
                        ))}
                      </select>
                    </div>

                    <div className="">
                      <Button
                        variant="gray"
                        onClick={() => {
                          const select = document.getElementById(
                            "card-selector",
                          ) as HTMLSelectElement;
                          if (select.value) {
                            sendChat(`/add ${select.value}`);
                          }
                        }}
                      >
                        Add
                      </Button>
                    </div>
                  </div>
                </DevToolSection>
              </div>
            </div>
          )}

          {/* Chat */}
          <div className="dm-chat-panel"><div className="dm-chat-heading"><span>Match log & chat</span><span className="dm-live-dot" /></div><div className="dm-chat-inner">
            <Chat
              messages={chatMessages}
              onSendMessage={sendChat}
              avatarByUsername={avatarByUsername}
              resolveUser={resolveChatUser}
              renderUserTrigger={renderChatUserTrigger}
              blockedUsers={blockedChatUsers}
            />
          </div></div>

          {/* Card actions and End turn, unless a narrow screen has moved
              them to the bottom bar */}
          {!isCompact && renderControls(false)}
        </div>

        {/* Tapping the dimmed board closes the drawer */}
        {isCompact && chatOpen && (
          <div
            className="fixed inset-0 z-30 bg-black/60"
            onClick={() => setChatOpen(false)}
          />
        )}

        <main className="dm-main">
          <header className="dm-topbar">
            <div className="dm-turn"><span className={`dm-turn-dot ${state.myTurn ? "dm-turn-on" : ""}`} /><div><span className="dm-eyebrow">{state.spectator ? "Spectator" : state.teamDuel ? "2v2 Team Arena" : "1v1 Duel"}</span><strong>{state.myTurn ? "Your turn" : `${state.activeUsername || boardOpponent.username}'s turn`}</strong></div></div>
            <div className="dm-phase" role="status" aria-label="Current turn phase">
              {state.myTurn ? (
                <div className="dm-phase-steps">
                  {(["MANA", "MAIN", "ATTACK"] as const).map((step, idx) => (
                    <span key={step} className={`dm-phase-step ${currentPhaseIndex === idx ? "dm-phase-step-active" : idx < currentPhaseIndex ? "dm-phase-step-done" : ""}`}>
                      {step}
                    </span>
                  ))}
                </div>
              ) : (
                <span className="dm-phase-wait">{state.me.eliminated ? "ELIMINATED · WATCHING" : "OPPONENT TURN"}</span>
              )}
            </div>
            <TurnClock
              deadline={state.localTurnDeadline}
              remainingMs={state.turnRemainingMs}
              durationSeconds={state.turnDurationSeconds}
              paused={state.turnPaused}
              decisionDeadline={state.localDecisionDeadline}
              decisionRemainingMs={state.decisionRemainingMs}
              decisionPaused={state.decisionPaused}
              decisionUsername={state.decisionUsername}
              decisionSeat={state.decisionSeat}
              seat={state.seat}
            />
            <div className="dm-tools">
              {isCompact && <button type="button" className="dm-icon-button" aria-label="Open chat" title="Open chat" onClick={() => { playUiClick(); setChatOpen(true); }}>☰</button>}
              <button type="button" className="dm-icon-button" onClick={toggleSound} aria-label={muted ? "Unmute battle sounds" : "Mute battle sounds"} title={muted ? "Unmute battle sounds" : "Mute battle sounds"} aria-pressed={muted}>
                <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"><path d="M11 5 6 9H3v6h3l5 4V5z"/>{muted ? <path d="m16 9 6 6m0-6-6 6"/> : <><path d="M15 9a4 4 0 0 1 0 6"/><path d="M18 6a8 8 0 0 1 0 12"/></>}</svg>
              </button>
              {onOpenSettings && (
                <button
                  type="button"
                  className="dm-icon-button"
                  onClick={() => { playUiClick(); onOpenSettings(); }}
                  aria-label="Open player settings"
                  title="Settings"
                >
                  <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9c.26.6.86.99 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/></svg>
                </button>
              )}
              {!isSpectating && !state.me.eliminated && <ForfeitButton onClick={() => { playUiClick(); setConfirmForfeit(true); }} />}
            </div>
          </header>
          {state.disconnectedPlayers && state.disconnectedPlayers.length > 0 && state.turnId ? (
            <div className="dm-clock-disconnect" role="status">
              <div className="flex flex-wrap items-center justify-center gap-3">
                {state.disconnectedPlayers.map((dp) => (
                  <span key={dp.seat} className="inline-flex items-center gap-1.5">
                    <AvatarBadge avatarId={dp.avatar} username={dp.username} size={18} />
                    <strong>{dp.username}</strong>
                    <span>disconnected · grace</span>
                    <GraceCountdown deadline={dp.localGraceDeadline} remainingMs={dp.remainingMs} />
                  </span>
                ))}
                <span className="opacity-85">· Timers paused</span>
              </div>
            </div>
          ) : opponentDisconnected && state.turnId ? (
            <div className="dm-clock-disconnect" role="status">A duelist disconnected · Reconnect grace active.</div>
          ) : null}
          {state.botThinkingName && (
            <div className="dm-bot-thinking flex items-center justify-center gap-2 rounded-md border border-sky-400/35 bg-sky-950/65 px-3 py-1 text-xs font-medium text-sky-100" role="status">
              <span className="h-2 w-2 animate-pulse rounded-full bg-sky-300" />
              <span>{state.botThinkingName} is thinking...</span>
            </div>
          )}
          <TeamArenaStrip state={state} activeEffectPlayers={activeEffectPlayers} onPreview={(uid, name, card) => openCardPreview(uid, name, card)} />
          {state.teamDuel && state.otherOpponent && <div className="dm-enemy-switch">
            <span className="dm-eyebrow">Enemy board</span>
            {[state.opponent, state.otherOpponent].map((enemy, index) => (
              <button
                key={index}
                type="button"
                className={enemy.eliminated ? "dm-enemy-eliminated" : ""}
                aria-pressed={viewOtherOpponent === (index === 1)}
                disabled={!!dragState || !!dragStartPosition}
                onClick={() => { playUiClick(); setViewOtherOpponent(index === 1); }}
              >
                <span>{enemy.username}</span>
                <span className="dm-enemy-chip">{enemy.eliminated ? "KO" : `${enemy.shieldzone.length}S`}</span>
              </button>
            ))}
          </div>}
          <div className="dm-field">
            {renderPlayerBar(boardOpponent, false)}
            {renderZone("opponentManazone", "Mana", boardOpponent.manazone, boardOpponent, false)}
            {renderZone("opponentShieldzone", "Shields", boardOpponent.shieldzone, boardOpponent, !flipOpponentCards)}
            {renderZone("opponentPlayzone", "Enemy field", boardOpponent.playzone, boardOpponent, !flipOpponentCards)}
            <div className="dm-field-divider"><span /><b>◇</b><span /></div>
            {renderZone("myPlayzone", "Your field", state.me.playzone, state.me, false)}
            {renderZone("myShieldzone", "Shields", state.me.shieldzone, state.me, false)}
            {renderZone("myManazone", "Mana", state.me.manazone, state.me, true)}
            {renderPlayerBar(state.me, true)}
            {isSpectating ? (() => {
              const allPlayers = [state.me, state.teammate, state.opponent, state.otherOpponent].filter(Boolean) as PlayerState[];
              if (!state.spectatorHandsVisible) {
                return (
                  <div className="dm-spectating">
                    Spectator mode · Watch-only · Hands hidden by host setting
                  </div>
                );
              }
              const activePlayer = allPlayers[spectatorHandTab] ?? allPlayers[0];
              return (
                <section className="dm-spectator-hands" aria-label="Spectator hand view">
                  <div className="dm-spectator-tabs">
                    <span className="dm-eyebrow">Spectator View</span>
                    {allPlayers.map((p, idx) => (
                      <button
                        key={p.username}
                        type="button"
                        aria-pressed={spectatorHandTab === idx}
                        onClick={() => { playUiClick(); setSpectatorHandTab(idx); }}
                      >
                        <AvatarBadge avatarId={p.avatar} username={p.username} size={16} />
                        <span>{p.username}</span>
                        <b>{p.hand.length}</b>
                      </button>
                    ))}
                  </div>
                  <div className="dm-zone-scroll custom-scrollbar">
                    <div className="dm-zone-cards">
                      {activePlayer && activePlayer.hand.length > 0 ? (
                        activePlayer.hand.map((c) => (
                          <Card
                            key={c.virtualId}
                            virtualId={c.virtualId}
                            name={c.name}
                            imageId={c.uid}
                            inHand
                            onRightClick={() => openCardPreview(c.uid, c.name, c)}
                          />
                        ))
                      ) : (
                        <span className="dm-empty">No cards in hand</span>
                      )}
                    </div>
                  </div>
                </section>
              );
            })() : renderZone("hand", "Hand", state.me.hand, state.me, false)}
          </div>
          {isCompact && !isSpectating && <div className="dm-bottom">{renderControls(true)}</div>}
          <div className="dm-effect-feed" aria-live="polite" aria-atomic="false">
            {effects.slice(-3).map(effect => {
              const civs = effect.civilizations?.length ? effect.civilizations : cardCivilizations(effect.card);
              const civClass = civs[0] ? `dm-effect-civ-${civs[0]}` : "";
              return <div className={`dm-effect-notice dm-effect-${effect.kind} ${civClass}`} key={effect.id}>
                <span className="dm-effect-symbol">{effectSymbols[effect.kind]}</span>
                <div><small>{effectLabels[effect.kind]} · {effect.player}</small><strong>{effect.name}</strong></div>
              </div>;
            })}
          </div>
        </main>

        {/* Floating card that follows cursor */}
        {dragState && (
          <div
            className="fixed pointer-events-none z-50"
            style={{
              left: dragState.mouseX,
              top: dragState.mouseY,
              transform: "translate(-50%, -50%)",
              pointerEvents: "none",
            }}
          >
            <img
              src={cardImageUrl(dragState.imageId)}
              alt={dragState.name || "Card"}
              className={`h-[150px] opacity-90 ${
                dragState.rotated ? "rotate-90" : ""
              }`}
              style={{ pointerEvents: "none", borderRadius: "5%" }}
            />
          </div>
        )}
      </div>

      <Popup
        visible={!!duelFinished}
        title={isSpectating ? "Match Complete" : viewerIsWinner ? "Victory!" : "Defeat"}
        maxWidth="480px"
        closeOnOutsideClick={false}
        showCloseButton={false}
      >
        <div className="p-6 text-white">
          <div className={`dm-result-banner ${isSpectating ? "dm-result-neutral" : viewerIsWinner ? "dm-result-win" : "dm-result-loss"}`}>
            <span className="dm-result-crest" aria-hidden="true">
              {isSpectating ? "◇" : viewerIsWinner ? "★" : "✕"}
            </span>
            <div className="flex items-center gap-2.5">
              {duelFinished?.winner && (
                <AvatarBadge
                  avatarId={duelFinished.winner.avatar}
                  username={duelFinished.winner.username}
                  size={36}
                  ring
                />
              )}
              <div>
                <div className="text-xs font-bold uppercase tracking-[0.16em] opacity-80">
                  {isSpectating ? "Match Complete" : viewerIsWinner ? "Match Victory" : "Match Defeat"}
                </div>
                <p className="mt-0.5 text-lg font-bold tracking-tight text-white">
                  {duelFinishedWinner} won the duel
                </p>
              </div>
            </div>
          </div>

          {duelFinished && (
            <div className="mt-4 grid grid-cols-2 gap-3">
              <div className="rounded-lg border border-[#24364d] bg-[#060910]/70 px-3.5 py-2.5">
                <div className="text-[10px] font-bold uppercase tracking-wider text-[#94a3b8]">Turns</div>
                <div className="mt-0.5 text-base font-bold text-[#f0f4ff]">{duelFinished.turns}</div>
              </div>
              <div className="rounded-lg border border-[#24364d] bg-[#060910]/70 px-3.5 py-2.5">
                <div className="text-[10px] font-bold uppercase tracking-wider text-[#94a3b8]">Duration</div>
                <div className="mt-0.5 text-base font-bold text-[#f0f4ff]">{formatDuration(duelFinished.durationSeconds)}</div>
              </div>
            </div>
          )}

          {duelFinished?.wonByDisconnect && (
            <p className="mt-3 text-xs text-amber-300/90">Ended due to disconnect</p>
          )}

          <div className="mt-5 flex items-center justify-between gap-3">
            <p className="text-xs text-slate-400">{duelFinishedStatusText}</p>
            {onDuelFinished && duelFinished && (
              <div className="shrink-0">
                <Button onClick={() => onDuelFinished(duelFinished)}>
                  Return to Room Lobby
                </Button>
              </div>
            )}
          </div>
          {duelFinishedRedirectFailed && (
            <p className="mt-3 text-xs text-slate-400">
              Failed to redirect, please close the page manually
            </p>
          )}
        </div>
      </Popup>

      <Popup
        visible={confirmForfeit}
        onClose={() => setConfirmForfeit(false)}
        title="Forfeit"
        maxWidth="500px"
        closeOnOutsideClick={true}
      >
        <div className="p-6 text-white">
          <p>
            {state.teamDuel ? "Forfeit your seat? You will be eliminated from the match (if your teammate is already out, your team loses)." : "Forfeit the duel? Your opponent wins immediately."}
          </p>
          <div className="flex gap-3 mt-6">
            <Button variant="gray" onClick={() => setConfirmForfeit(false)}>
              Cancel
            </Button>
            <Button
              variant="destructive"
              onClick={() => {
                setConfirmForfeit(false);
                sendResign();
              }}
            >
              Forfeit
            </Button>
          </div>
        </div>
      </Popup>

      <Popup
        visible={reconnecting}
        title="Disconnected"
        maxWidth="500px"
        closeOnOutsideClick={false}
        showCloseButton={false}
      >
        <div className="p-6 text-white ">
          <p>Attempting to reconnect{dots}</p>
          <div className="flex mt-6">
            <Button variant="destructive" onClick={onLeaveDuel}>
              Leave Duel
            </Button>
          </div>
        </div>
      </Popup>

      <Popup
        visible={opponentDisconnected && !state.turnId}
        title={state.teamDuel ? "Duelist Disconnected" : "Opponent Disconnected"}
        maxWidth="500px"
        closeOnOutsideClick={false}
        showCloseButton={false}
      >
        <div className="p-6 text-white">
          <p>
            {state.teamDuel ? "A duelist disconnected. Waiting for them to reconnect" : "Your opponent disconnected. Waiting for them to reconnect"}{dots}
          </p>
          <div className="flex mt-6">
            <Button variant="destructive" onClick={onLeaveDuel}>
              Leave Duel
            </Button>
          </div>
        </div>
      </Popup>

      <CardPreview
        visible={!!previewCard}
        imageId={previewCard?.imageId || null}
        name={previewCard?.name || null}
        powerStats={previewCard?.powerStats || null}
        onClose={() => setPreviewCard(null)}
      />

      <MultiCardPreview
        visible={!!multiCardView}
        cards={multiCardView?.cards || []}
        title={multiCardView?.title || ""}
        onClose={() => setMultiCardView(null)}
        onCardClick={(imageId, name) => {
          openCardPreview(imageId, name);
          setMultiCardView(null);
        }}
      />

      <Popup
        visible={!!warningMessage.length}
        onClose={() => setWarningMessage("")}
        title="Warning"
        maxWidth="500px"
        closeOnOutsideClick={false}
      >
        <div className="p-6 text-white ">{warningMessage}</div>
      </Popup>

      <Popup
        visible={!!wait.length}
        onClose={() => setWait("")}
        title="Wait"
        maxWidth="500px"
        closeOnOutsideClick={false}
        showCloseButton={false}
      >
        <div className="p-6 text-white ">
          {wait}
          {dots}
        </div>
      </Popup>

      {action && (
        <Action
          key={actionRevision}
          title={action.showCards ? "Card Preview" : "Action Required"}
          visible={true}
          error={actionError ? actionError.message : undefined}
          actionType={action.actionType}
          cards={Array.isArray(action.cards) ? action.cards : undefined}
          cardsObject={
            typeof action.cards === "object" && !Array.isArray(action.cards)
              ? action.cards
              : undefined
          }
          // Either player's shields can end up in a prompt, and a virtualId
          // belongs to one card, so the two maps merge without colliding.
          shieldMap={{ ...state.opponent.shieldMap, ...state.otherOpponent?.shieldMap, ...state.teammate?.shieldMap, ...state.me.shieldMap }}
          showCards={action.showCards}
          text={action.text}
          minSelections={action.minSelections || 0}
          maxSelections={action.maxSelections || 0}
          cancellable={action.cancellable || false}
          unselectableCards={action.unselectableCards}
          choices={action.choices || null}
          onChoose={(answer) => sendAction({...answer, promptId: action.promptId})}
          onClose={() => sendAction({ cards: [], cancel: true, promptId: action.promptId })}
          onDismiss={() => setAction(null)}
          onCardRightClick={(imageId, name, card) =>
            openCardPreview(imageId, name || "", card)
          }
        ></Action>
      )}
    </>
  );
}

function CreateCard(
  options: {
    interactable?: boolean;
    canAddToManazone?: boolean;
    flipped?: boolean;
    showPower?: boolean;
    /** virtualId -> shield number, as sent by the server in the match state. */
    shieldMap?: Record<string, number>;
    selected?: (virtualId: string) => boolean;
    onAddToBattlezone?: (virtualId: string) => void;
    onAddToManazone?: (virtualId: string) => void;
    onTapAbility?: (virtualId: string) => void;
    dragState?: DragState | null;
    zone?: DragZone;
    draggable?: boolean;
    inHand?: boolean;
    summonIds?: Set<string | undefined>;
    summonCivsMap?: Map<string, Civilization[]>;
    manaIds?: Set<string | undefined>;
    manaCivsMap?: Map<string, Civilization[]>;
    combatRoleMap?: Map<string, "attacker" | "defender" | "blocker">;
    onDragStart?: (
      virtualId: string,
      imageId: string,
      name: string | undefined,
      sourceZone: DragZone,
      rotated: boolean,
      e: React.PointerEvent,
    ) => void;
    onRightClick?: (imageId: string, name?: string, card?: CardState) => void;
  } = {},
) {
  return (card: CardState | ShieldState) => {
    const name = "name" in card && card.name ? card.name : undefined;
    const cardState = "name" in card ? (card as CardState) : undefined;
    const rotated = cardHasFlag(card.flags, TAPPED_FLAG);
    const isDragging = options.dragState?.virtualId === card.virtualId;

    return (
      <Card
        virtualId={card.virtualId}
        name={name}
        imageId={card.uid}
        key={card.virtualId}
        summonEffect={options.summonIds?.has(card.virtualId)}
        summonCivs={options.summonCivsMap?.get(card.virtualId)}
        manaEffect={options.manaIds?.has(card.virtualId)}
        manaCivs={options.manaCivsMap?.get(card.virtualId)}
        combatRole={options.combatRoleMap?.get(card.virtualId) ?? null}
        inHand={options.inHand}
        rotated={rotated}
        number={options.shieldMap?.[card.virtualId]}
        showPower={options.showPower}
        hasPower={cardState?.hasPower}
        basePower={cardState?.basePower}
        currentPower={cardState?.currentPower}
        attackingPower={cardState?.attackingPower}
        selected={options.selected ? options.selected(card.virtualId) : false}
        interactable={options.interactable}
        canAddToBattlezone={cardHasFlag(card.flags, PLAYABLE_FLAG)}
        hasTapAbility={cardHasFlag(card.flags, TAP_ABILITY_FLAG)}
        canAddToManazone={options.canAddToManazone}
        onAddToBattlezone={options.onAddToBattlezone}
        onAddToManazone={options.onAddToManazone}
        onTapAbility={options.onTapAbility}
        flipped={options.flipped}
        isDragging={isDragging}
        draggable={options.draggable}
        onDragStart={(e) => {
          if (options.onDragStart && options.zone && card.uid) {
            options.onDragStart(
              card.virtualId,
              card.uid,
              name,
              options.zone,
              rotated,
              e,
            );
          }
        }}
        onRightClick={() => {
          if (options.onRightClick && card.uid) {
            options.onRightClick(card.uid, name, cardState);
          }
        }}
      ></Card>
    );
  };
}
