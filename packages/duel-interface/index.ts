export { Duel } from "./Duel";
export type { DuelProps } from "./Duel";
export { useDuel } from "./useDuel";
export { Popup } from "./Popup";
export { MultiCardPreview } from "./MultiCardPreview";
export { AvatarBadge } from "./Avatar";
export {
  AVATAR_OPTIONS,
  DEFAULT_AVATAR_ID,
  getAvatarOption,
  getAvatarUrl,
  normalizeAvatarId,
} from "./avatars";
export type { AvatarOption } from "./avatars";
export {
  BattleAudio,
  getBattleAudio,
  isBattleAudioMuted,
  playCardDeselectSound,
  playCardPreviewSound,
  playCardSelectSound,
  playUiClickSound,
  setBattleAudioMuted,
} from "./battleEffects";
export type { BattleSoundCue, BattleSoundKind } from "./battleEffects";
export type {
  DuelChatUser,
  DuelChatUserResolver,
  DuelChatUserTriggerProps,
  DuelChatUserTriggerRenderer,
  DuelFinishedMessage,
} from "./types";

export { cardImageUrl, setCardImageBase } from "./cardImages";
