export { Duel } from "./Duel";
export type { DuelProps } from "./Duel";
export {
  APP_DISPLAY_NAME,
  APP_NAME,
  APP_SHORT_VERSION,
  APP_VERSION,
  APP_VERSION_LABEL,
} from "./version";
export { useDuel } from "./useDuel";
export { Popup } from "./Popup";
export { MultiCardPreview } from "./MultiCardPreview";
export { AvatarBadge } from "./Avatar";
export {
  AVATAR_OPTIONS,
  BOT_AVATAR_OPTION,
  DEFAULT_AVATAR_ID,
  HUMAN_AVATAR_OPTIONS,
  getAvatarOption,
  getAvatarUrl,
  normalizeAvatarId,
} from "./avatars";
export type { AvatarOption } from "./avatars";
export {
  BATTLE_MUTE_STORAGE_KEY,
  BATTLE_VOLUME_STORAGE_KEY,
  BattleAudio,
  getBattleAudio,
  getBattleAudioVolume,
  isBattleAudioMuted,
  playBotAddSound,
  playBotRemoveSound,
  playBotStartSound,
  playCardDeselectSound,
  playCardPreviewSound,
  playCardSelectSound,
  playDeckCodeSound,
  playDeckSelectSound,
  playInvalidActionSound,
  playLobbyNotifySound,
  playNamedCue,
  playTutorialCompleteSound,
  playTutorialLessonCompleteSound,
  playTutorialStepSound,
  playUiClickSound,
  setBattleAudioMuted,
  setBattleAudioVolume,
} from "./battleEffects";
export type { BattleEffect, BattleEffectKind, BattleSoundCue, BattleSoundKind } from "./battleEffects";
export type {
  CardState,
  DuelChatUser,
  DuelChatUserResolver,
  DuelChatUserTriggerProps,
  DuelChatUserTriggerRenderer,
  DuelFinishedMessage,
  DuelFinishedParticipant,
  MatchState,
  PlayerState,
} from "./types";

export { cardImageUrl, setCardImageBase } from "./cardImages";
