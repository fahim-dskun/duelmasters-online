import { getAvatarOption } from "./avatars";

interface AvatarBadgeProps {
  avatarId?: string | null;
  username?: string;
  size?: number;
  className?: string;
  ring?: boolean;
}

export function AvatarBadge({
  avatarId,
  username,
  size = 28,
  className = "",
  ring = false,
}: AvatarBadgeProps) {
  const option = getAvatarOption(avatarId);
  return (
    <img
      src={option.dataUri}
      alt={username ? `${username}'s avatar` : option.name}
      title={username ? `${username} • ${option.name}` : option.name}
      width={size}
      height={size}
      className={`dm-avatar ${ring ? "dm-avatar-ring" : ""} ${className}`.trim()}
      style={{ width: size, height: size }}
      draggable={false}
    />
  );
}
