import { useCallback, useEffect, useRef, useState } from "react";
import {
  battleEventToEffectAndSounds,
  boardEffects,
  cardCivilizations,
  manaEffects,
  soundEffectsFromChat,
  soundEffectsFromState,
  spellEffect,
  type BattleEffect,
  type BattleSoundCue,
  type BattleSoundKind,
} from "./battleEffects";
import {
  ActionMessage,
  ActionType,
  ActionWarningMessage,
  ChatMessage,
  DuelFinishedMessage,
  MatchState,
  OpeningState,
  ShowCardsMessage,
  WaitMessage,
  WarningMessage,
} from "./types";

interface UseDuelOptions {
  duelId: string;
  duelToken: string;
  hostUrl: string;
  onBattleEffect?: (effect: BattleEffect) => void;
  onSoundCue?: (cue: BattleSoundCue) => void;
  onActionMessage?: (message: ActionMessage) => void;
  onActionError?: (message: ActionWarningMessage) => void;
  onActionClose?: () => void;
  onChat?: (message: ChatMessage) => void;
  onWarning?: (message: WarningMessage) => void;
  onWait?: (message: WaitMessage) => void;
  onEndWait?: () => void;
  onShowCards?: (message: ShowCardsMessage) => void;
  onShowCardsNonDismissable?: (message: ShowCardsMessage) => void;
}

export function useDuel({
  duelId,
  duelToken,
  hostUrl,
  onBattleEffect,
  onSoundCue,
  onActionMessage,
  onActionError,
  onActionClose,
  onChat,
  onWarning,
  onWait,
  onEndWait,
}: UseDuelOptions) {
  const effectRef = useRef(onBattleEffect);
  effectRef.current = onBattleEffect;
  const soundRef = useRef(onSoundCue);
  soundRef.current = onSoundCue;
  const [connected, setConnected] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const wsRef = useRef<WebSocket | null>(null);
  const [opening, setOpening] = useState<OpeningState | null>(null);
  const [state, setState] = useState<MatchState | null>(null);
  const [duelFinished, setDuelFinished] = useState<DuelFinishedMessage | null>(
    null,
  );
  const [opponentDisconnected, setOpponentDisconnected] = useState(false);
  const [reconnecting, setReconnecting] = useState(false);
  const reconnectTimeoutRef = useRef<number | null>(null);
  const reconnectAttemptsRef = useRef(0);
  const isUnmountingRef = useRef(false);
  const duelFinishedRef = useRef(false);

  useEffect(() => {
    isUnmountingRef.current = false;

    const connect = () => {
      if (isUnmountingRef.current || duelFinishedRef.current) {
        return;
      }

      // Clear any existing reconnect timeout
      if (reconnectTimeoutRef.current) {
        clearTimeout(reconnectTimeoutRef.current);
        reconnectTimeoutRef.current = null;
      }

      const wsUrl = `${hostUrl}/ws/${duelId}?duelToken=${duelToken}`;
      let previousState: MatchState | undefined;
      const recentCastCounts = new Map<string, number>();
      const recentBattleEventSpells = new Map<string, number>();
      const recentChatDrawPlayers = new Set<string>();
      const recentChatDiscardPlayers = new Set<string>();
      const ws = new WebSocket(wsUrl);
      wsRef.current = ws;

      ws.onopen = () => {
        if (isUnmountingRef.current || wsRef.current !== ws) {
          ws.close(1000, "Leaving duel");
          return;
        }

        console.log("WebSocket connected");
        setConnected(true);
        setError(null);
        setReconnecting(false);
        reconnectAttemptsRef.current = 0; // Reset reconnect attempts on successful connection
      };

      ws.onerror = (event) => {
        if (isUnmountingRef.current || wsRef.current !== ws) return;
        console.error("WebSocket error:", event);
        setError("WebSocket connection error");
      };

      ws.onclose = () => {
        if (wsRef.current !== ws) return;
        wsRef.current = null;

        console.log("WebSocket closed");
        setConnected(false);

        if (duelFinishedRef.current || isUnmountingRef.current) {
          setReconnecting(false);
          return;
        }

        setReconnecting(true);

        const maxReconnectAttempts = 20;
        const baseDelay = 1000; // Start with 1 second
        const maxDelay = 5000; // Max 5 seconds

        if (reconnectAttemptsRef.current < maxReconnectAttempts) {
          // First attempt is immediate, then exponential backoff with cap
          const delay =
            reconnectAttemptsRef.current === 0
              ? 0
              : Math.min(
                  baseDelay * Math.pow(2, reconnectAttemptsRef.current - 1),
                  maxDelay,
                );

          console.log(
            `Reconnecting in ${delay}ms (attempt ${
              reconnectAttemptsRef.current + 1
            }/${maxReconnectAttempts})`,
          );

          reconnectAttemptsRef.current++;
          reconnectTimeoutRef.current = window.setTimeout(connect, delay);
        } else {
          setReconnecting(false);
          setError("Connection lost. Max reconnection attempts reached.");
          alert(
            "Connection lost. Max reconnection attempts reached. Please refresh the page or go back to the lobby.",
          );
        }
      };

      ws.onmessage = (event) => {
        if (isUnmountingRef.current || wsRef.current !== ws) return;

        try {
          const data = JSON.parse(event.data);

          switch (data.header) {
            case "opening":
              setOpening({ ...data, localDeadline: Date.now() + Math.max(0, data.deadline - data.serverNow) });
              break;
            case "opening_done":
              setOpening(null);
              break;
            case "state_update": {
              const next: MatchState = data.state;
              if (next.turnDeadline && next.serverNow) {
                next.localTurnDeadline = Date.now() + Math.max(0, next.turnDeadline - next.serverNow);
                setOpening(null);
              }
              if (previousState) {
                for (const effect of boardEffects(previousState, next)) {
                  effectRef.current?.(effect);
                  if (effect.kind === "summon") {
                    soundRef.current?.({
                      kind: "summon",
                      player: effect.player,
                      civilizations: cardCivilizations(effect.card),
                    });
                  } else if (effect.kind === "death") {
                    soundRef.current?.({
                      kind: "death",
                      player: effect.player,
                    });
                  }
                }
                const manaPlayers = new Set<string>();
                for (const effect of manaEffects(previousState, next)) {
                  manaPlayers.add(effect.player);
                  effectRef.current?.(effect);
                  soundRef.current?.({
                    kind: "mana",
                    player: effect.player,
                    civilizations: effect.civilizations,
                  });
                }
                for (const cue of soundEffectsFromState(previousState, next, {
                  skipDrawPlayers: recentChatDrawPlayers,
                  skipDiscardPlayers: recentChatDiscardPlayers,
                  skipManaPlayers: manaPlayers,
                  castSpellCounts: recentCastCounts,
                })) {
                  soundRef.current?.(cue);
                }
                recentCastCounts.clear();
                recentChatDrawPlayers.clear();
                recentChatDiscardPlayers.clear();
              }
              previousState = next;
              setState(next);
              break;
            }
            case "battle_event": {
              const { effect, sounds } = battleEventToEffectAndSounds(data);
              if (effect) {
                if (effect.kind === "spell") {
                  recentCastCounts.set(
                    effect.player,
                    (recentCastCounts.get(effect.player) ?? 0) + 1,
                  );
                  const spellKey = `${effect.player}:${effect.name}`;
                  recentBattleEventSpells.set(
                    spellKey,
                    (recentBattleEventSpells.get(spellKey) ?? 0) + 1,
                  );
                }
                effectRef.current?.(effect);
              }
              for (const cue of sounds) {
                soundRef.current?.(cue);
              }
              break;
            }
            case "play_sound": {
              if (typeof data.sound === "string") {
                soundRef.current?.({ kind: data.sound as BattleSoundKind });
              }
              break;
            }
            case "action":
              onActionMessage?.(data);
              break;
            case "action_error":
              onActionError?.(data);
              break;
            case "close_action":
              onActionClose?.();
              break;
            case "chat": {
              if (previousState) {
                const effect = spellEffect(previousState, data);
                if (effect) {
                  const spellKey = `${effect.player}:${effect.name}`;
                  const pending = recentBattleEventSpells.get(spellKey) ?? 0;
                  if (pending > 0) {
                    recentBattleEventSpells.set(spellKey, pending - 1);
                  } else {
                    recentCastCounts.set(
                      effect.player,
                      (recentCastCounts.get(effect.player) ?? 0) + 1,
                    );
                    effectRef.current?.(effect);
                    soundRef.current?.({ kind: "spell", player: effect.player });
                  }
                }
                for (const cue of soundEffectsFromChat(previousState, data)) {
                  if (cue.kind === "draw" && cue.player) {
                    recentChatDrawPlayers.add(cue.player);
                  } else if (cue.kind === "discard" && cue.player) {
                    recentChatDiscardPlayers.add(cue.player);
                  }
                  soundRef.current?.(cue);
                }
              }
              onChat?.(data);
              break;
            }
            case "warn":
              onWarning?.(data);
              break;
            case "wait":
              onWait?.(data);
              break;
            case "end_wait":
              onEndWait?.();
              break;
            case "show_cards":
              onActionMessage?.({
                header: data.header,
                promptId: data.promptId,
                actionType: ActionType.ShowCards,
                text: data.message,
                showCards: {
                  cards: data.cards,
                  dismissable: true,
                },
              });
              break;
            case "show_cards_non_dismissible":
              onActionMessage?.({
                header: data.header,
                promptId: data.promptId,
                actionType: ActionType.ShowCards,
                text: data.message,
                showCards: {
                  cards: data.cards,
                  dismissable: false,
                },
              });
              break;
            case "opponent_disconnected":
              setOpponentDisconnected(true);
              break;

            case "opponent_reconnected":
              setOpponentDisconnected(false);
              break;

            case "duel_finished": {
              duelFinishedRef.current = true;
              if (previousState && !previousState.spectator) {
                const won = previousState.teamDuel
                  ? data.winnerTeam !== undefined &&
                    data.winnerTeam >= 0 &&
                    data.winnerTeam === previousState.teamIndex
                  : data.winner?.username === previousState.me.username;
                soundRef.current?.({ kind: won ? "victory" : "defeat" });
              } else if (previousState?.spectator) {
                soundRef.current?.({ kind: "victory" });
              }
              setDuelFinished(data);
              break;
            }

            default:
              console.log("Unknown message type:", data.header);
          }
        } catch (err) {
          console.error("Error parsing message:", err);
        }
      };
    };

    const disconnect = () => {
      isUnmountingRef.current = true;

      if (reconnectTimeoutRef.current !== null) {
        clearTimeout(reconnectTimeoutRef.current);
        reconnectTimeoutRef.current = null;
      }

      const ws = wsRef.current;
      wsRef.current = null;
      if (ws && ws.readyState < WebSocket.CLOSING) {
        ws.close(1000, "Leaving duel");
      }
    };

    const handlePageShow = (event: PageTransitionEvent) => {
      if (!event.persisted || duelFinishedRef.current) return;
      isUnmountingRef.current = false;
      connect();
    };

    // Start the initial connection
    connect();
    window.addEventListener("popstate", disconnect);
    window.addEventListener("pagehide", disconnect);
    window.addEventListener("pageshow", handlePageShow);

    // Cleanup on unmount
    return () => {
      window.removeEventListener("popstate", disconnect);
      window.removeEventListener("pagehide", disconnect);
      window.removeEventListener("pageshow", handlePageShow);
      disconnect();
    };
  }, [duelId, duelToken, hostUrl]);

  const send = useCallback((data: any) => {
    if (wsRef.current && wsRef.current.readyState === WebSocket.OPEN) {
      wsRef.current.send(JSON.stringify(data));
    } else {
      console.error("WebSocket is not connected");
    }
  }, []);

  const sendJoinMatch = () => {
    send({ header: "join_match" });
  };

  const sendEndTurn = () => {
    send({ header: "end_turn", turnId: state?.turnId });
  };

  const sendAddToBattlezone = (virtualId: string) => {
    send({ header: "add_to_playzone", turnId: state?.turnId, virtualId });
  };

  const sendAddToManazone = (virtualId: string) => {
    send({ header: "add_to_manazone", turnId: state?.turnId, virtualId });
  };

  const sendAttackPlayer = (virtualId: string, targetSeat?: number) => {
    send({ header: "attack_player", turnId: state?.turnId, virtualId, targetSeat });
  };

  const sendAttackCreature = (virtualId: string, targetSeat?: number) => {
    send({ header: "attack_creature", turnId: state?.turnId, virtualId, targetSeat });
  };

  const sendTapAbility = (virtualId: string) => {
    send({ header: "tap_ability", turnId: state?.turnId, virtualId });
  };

  const sendResign = () => {
    send({ header: "resign" });
  };

  const sendAction = (data: {
    cards: string[];
    cancel: boolean;
    count?: number;
    promptId?: number;
  }) => {
    send({ header: "action", ...data });
  };

  const sendChat = useCallback((message: string) => {
    send({ header: "chat", message });
  }, [send]);

  return {
    connected,
    error,
    state,
    opening,
    duelFinished,
    opponentDisconnected,
    reconnecting,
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
  };
}
