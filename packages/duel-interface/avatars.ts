export interface AvatarOption {
  id: string;
  name: string;
  title: string;
  accent: string;
  dataUri: string;
}

interface AvatarSpec {
  id: string;
  name: string;
  title: string;
  bg1: string;
  bg2: string;
  accent: string;
  hair: string;
  hairShade: string;
  skin: string;
  eyes: string;
  outfit: string;
  crest: string;
  hairStyle: "spiky" | "bob" | "swept" | "hood" | "long" | "twin" | "ponytail" | "crown" | "wild" | "samurai";
}

function renderAnimeSvg(spec: AvatarSpec): string {
  const { bg1, bg2, accent, hair, hairShade, skin, eyes, outfit, crest, hairStyle } = spec;
  let hairBack = "";
  let hairFront = "";

  switch (hairStyle) {
    case "spiky":
      hairBack = `<path d="M18 42 L10 26 L24 28 L20 12 L33 21 L42 8 L49 20 L62 12 L58 27 L72 24 L62 42 Z" fill="${hairShade}"/>`;
      hairFront = `<path d="M22 38 L16 24 L29 29 L31 15 L41 28 L49 14 L54 29 L66 23 L60 39 L53 31 L42 36 L30 30 Z" fill="${hair}"/>`;
      break;
    case "bob":
      hairBack = `<path d="M20 56 C16 32 22 14 41 14 C60 14 66 32 62 56 L54 58 L54 34 L28 34 L28 58 Z" fill="${hairShade}"/>`;
      hairFront = `<path d="M23 41 C23 23 30 16 41 16 C52 16 59 23 59 41 L51 32 L42 37 L37 31 L29 36 Z" fill="${hair}"/>`;
      break;
    case "swept":
      hairBack = `<path d="M17 50 C16 26 26 12 43 13 C59 14 66 27 63 50 Z" fill="${hairShade}"/>`;
      hairFront = `<path d="M22 38 C22 20 33 14 44 15 C55 16 61 24 60 40 C51 30 42 29 27 38 Z" fill="${hair}"/><path d="M35 16 L48 33 L37 26 Z" fill="${accent}" opacity="0.55"/>`;
      break;
    case "hood":
      hairBack = `<path d="M12 68 C14 28 24 11 41 11 C58 11 68 28 70 68 Z" fill="${outfit}" stroke="${accent}" stroke-width="1.6"/>`;
      hairFront = `<path d="M25 36 C28 24 34 20 41 20 C48 20 54 24 57 36 L49 30 L41 34 L33 30 Z" fill="${hair}"/>`;
      break;
    case "long":
      hairBack = `<path d="M17 72 L20 28 C22 14 31 12 41 12 C51 12 60 14 62 28 L65 72 L53 70 L53 34 L29 34 L29 70 Z" fill="${hairShade}"/>`;
      hairFront = `<path d="M23 42 C24 22 31 15 41 15 C51 15 58 22 59 42 L51 30 L41 36 L31 30 Z" fill="${hair}"/><rect x="27" y="18" width="28" height="4" rx="2" fill="${accent}"/>`;
      break;
    case "twin":
      hairBack = `<path d="M22 34 L10 62 L18 65 L27 42 Z M60 34 L72 62 L64 65 L55 42 Z" fill="${hairShade}"/><circle cx="22" cy="30" r="4" fill="${accent}"/><circle cx="60" cy="30" r="4" fill="${accent}"/>`;
      hairFront = `<path d="M23 39 C23 20 31 15 41 15 C51 15 59 20 59 39 L52 31 L43 35 L39 29 L30 35 Z" fill="${hair}"/>`;
      break;
    case "ponytail":
      hairBack = `<path d="M48 16 C64 14 70 30 66 56 L58 52 C60 34 55 24 44 22 Z" fill="${hairShade}"/><path d="M22 44 C22 22 30 14 41 14 C52 14 59 22 59 44 Z" fill="${hairShade}"/>`;
      hairFront = `<path d="M24 37 C26 20 33 15 41 15 C50 15 56 21 58 37 L49 28 L40 34 L31 29 Z" fill="${hair}"/>`;
      break;
    case "crown":
      hairBack = `<path d="M20 50 C19 26 28 14 41 14 C54 14 63 26 62 50 Z" fill="${hairShade}"/>`;
      hairFront = `<path d="M23 38 C24 21 32 16 41 16 C50 16 58 21 59 38 L51 30 L41 34 L31 30 Z" fill="${hair}"/><path d="M27 21 L32 10 L41 17 L50 10 L55 21 Z" fill="${accent}"/>`;
      break;
    case "wild":
      hairBack = `<path d="M13 48 L8 31 L20 31 L14 14 L29 20 L36 7 L44 19 L54 7 L56 21 L70 15 L63 32 L74 34 L64 49 Z" fill="${hairShade}"/>`;
      hairFront = `<path d="M22 39 L19 25 L31 30 L35 16 L43 30 L52 17 L57 31 L64 26 L60 40 L49 32 L40 37 L31 32 Z" fill="${hair}"/>`;
      break;
    case "samurai":
      hairBack = `<path d="M22 48 C20 25 29 14 41 14 C53 14 62 25 60 48 Z" fill="${hairShade}"/><path d="M35 16 L41 5 L47 16 Z" fill="${accent}"/>`;
      hairFront = `<path d="M24 36 C25 21 32 17 41 17 C50 17 57 21 58 36 L49 29 L41 33 L33 29 Z" fill="${hair}"/><rect x="23" y="25" width="36" height="4.5" rx="2" fill="${accent}"/>`;
      break;
  }

  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 82 82" width="82" height="82">
  <defs>
    <radialGradient id="bg" cx="50%" cy="35%" r="70%">
      <stop offset="0%" stop-color="${bg1}"/>
      <stop offset="100%" stop-color="${bg2}"/>
    </radialGradient>
    <linearGradient id="robe" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0%" stop-color="${outfit}"/>
      <stop offset="100%" stop-color="#070c16"/>
    </linearGradient>
  </defs>
  <rect width="82" height="82" rx="18" fill="url(#bg)"/>
  <circle cx="41" cy="36" r="31" fill="${accent}" opacity="0.12"/>
  <path d="M12 82 C15 62 25 56 41 56 C57 56 67 62 70 82 Z" fill="url(#robe)"/>
  <path d="M29 57 L41 68 L53 57 L58 63 L41 80 L24 63 Z" fill="${accent}" opacity="0.88"/>
  <rect x="36" y="48" width="10" height="12" rx="4" fill="${skin}"/>
  ${hairBack}
  <path d="M27 33 C27 22 33 18 41 18 C49 18 55 22 55 33 C55 45 48 53 41 53 C34 53 27 45 27 33 Z" fill="${skin}"/>
  <path d="M31 38 L37 39.5 L35 42 L31 41 Z" fill="#0f172a"/>
  <path d="M51 38 L45 39.5 L47 42 L51 41 Z" fill="#0f172a"/>
  <circle cx="34.5" cy="39.8" r="1.9" fill="${eyes}"/>
  <circle cx="47.5" cy="39.8" r="1.9" fill="${eyes}"/>
  <circle cx="35.1" cy="39.1" r="0.7" fill="#ffffff"/>
  <circle cx="48.1" cy="39.1" r="0.7" fill="#ffffff"/>
  <path d="M30 35.5 L37.5 36.8 M52 35.5 L44.5 36.8" stroke="#1e293b" stroke-width="1.4" stroke-linecap="round"/>
  <path d="M38 46.5 Q41 48 44 46.5" fill="none" stroke="#9a6b58" stroke-width="1.3" stroke-linecap="round"/>
  ${hairFront}
  <text x="41" y="76" text-anchor="middle" font-size="9" font-family="sans-serif" fill="#ffffff" opacity="0.72">${crest}</text>
  <rect x="1.5" y="1.5" width="79" height="79" rx="16.5" fill="none" stroke="${accent}" stroke-opacity="0.55" stroke-width="2"/>
</svg>`;

  return `data:image/svg+xml;utf8,${encodeURIComponent(svg)}`;
}

const AVATAR_SPECS: readonly AvatarSpec[] = [
  {
    id: "default",
    name: "Azure Duelist",
    title: "Starter Emblem",
    bg1: "#18375c",
    bg2: "#08101d",
    accent: "#38d5ff",
    hair: "#38bdf8",
    hairShade: "#0369a1",
    skin: "#f8dcc8",
    eyes: "#38d5ff",
    outfit: "#13294b",
    crest: "✦",
    hairStyle: "swept",
  },
  {
    id: "crimson-blaze",
    name: "Ignis Striker",
    title: "Fire Vanguard",
    bg1: "#581c1c",
    bg2: "#160709",
    accent: "#fb7145",
    hair: "#ef4444",
    hairShade: "#991b1b",
    skin: "#f7d4be",
    eyes: "#fbbf24",
    outfit: "#3f1315",
    crest: "▲",
    hairStyle: "spiky",
  },
  {
    id: "aqua-oracle",
    name: "Tidal Oracle",
    title: "Water Tactician",
    bg1: "#0f3a54",
    bg2: "#06111c",
    accent: "#22d3ee",
    hair: "#60a5fa",
    hairShade: "#1d4ed8",
    skin: "#fbe5d6",
    eyes: "#67e8f9",
    outfit: "#112b47",
    crest: "◆",
    hairStyle: "bob",
  },
  {
    id: "verdant-warden",
    name: "Sylvan Warden",
    title: "Nature Ranger",
    bg1: "#164429",
    bg2: "#07130c",
    accent: "#4ade80",
    hair: "#22c55e",
    hairShade: "#15803d",
    skin: "#f3cfb7",
    eyes: "#bef264",
    outfit: "#14331f",
    crest: "❖",
    hairStyle: "ponytail",
  },
  {
    id: "solar-valkyrie",
    name: "Solar Valkyrie",
    title: "Light Sentinel",
    bg1: "#574312",
    bg2: "#181207",
    accent: "#fde047",
    hair: "#fef08a",
    hairShade: "#ca8a04",
    skin: "#fde4d4",
    eyes: "#38bdf8",
    outfit: "#3b2e13",
    crest: "★",
    hairStyle: "long",
  },
  {
    id: "eclipse-reaper",
    name: "Eclipse Shade",
    title: "Darkness Phantom",
    bg1: "#3b1757",
    bg2: "#0e0617",
    accent: "#c084fc",
    hair: "#cbd5e1",
    hairShade: "#64748b",
    skin: "#efe1db",
    eyes: "#f43f5e",
    outfit: "#241038",
    crest: "☾",
    hairStyle: "hood",
  },
  {
    id: "starlight-twin",
    name: "Nova Prodigy",
    title: "Arcane Spark",
    bg1: "#1d355e",
    bg2: "#090f1f",
    accent: "#f472b6",
    hair: "#f472b6",
    hairShade: "#be185d",
    skin: "#fce3d5",
    eyes: "#a855f7",
    outfit: "#281b44",
    crest: "✧",
    hairStyle: "twin",
  },
  {
    id: "gilded-sovereign",
    name: "Aurelia Crown",
    title: "Radiant Sovereign",
    bg1: "#4b2c1a",
    bg2: "#130b08",
    accent: "#e5bd65",
    hair: "#f8fafc",
    hairShade: "#94a3b8",
    skin: "#f6d7c4",
    eyes: "#f59e0b",
    outfit: "#2e1c14",
    crest: "♛",
    hairStyle: "crown",
  },
  {
    id: "storm-breaker",
    name: "Volt Tempest",
    title: "Thunder Duelist",
    bg1: "#1a2f59",
    bg2: "#070b18",
    accent: "#818cf8",
    hair: "#facc15",
    hairShade: "#a16207",
    skin: "#f7d5be",
    eyes: "#38d5ff",
    outfit: "#171d3d",
    crest: "⚡",
    hairStyle: "wild",
  },
  {
    id: "jade-ronin",
    name: "Jade Ronin",
    title: "Spirit Blade",
    bg1: "#133f3b",
    bg2: "#061110",
    accent: "#2dd4bf",
    hair: "#1e293b",
    hairShade: "#0f172a",
    skin: "#f5d3bc",
    eyes: "#2dd4bf",
    outfit: "#142e2c",
    crest: "⚔",
    hairStyle: "samurai",
  },
];

export const DEFAULT_AVATAR_ID = "default";

function renderBotSvg(): string {
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 82 82" width="82" height="82">
  <defs>
    <radialGradient id="botbg" cx="50%" cy="35%" r="72%">
      <stop offset="0%" stop-color="#1a345a"/>
      <stop offset="100%" stop-color="#070d1a"/>
    </radialGradient>
    <linearGradient id="botmetal" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0%" stop-color="#64748b"/>
      <stop offset="50%" stop-color="#334155"/>
      <stop offset="100%" stop-color="#1e293b"/>
    </linearGradient>
    <linearGradient id="botvisor" x1="0" y1="0" x2="1" y2="0">
      <stop offset="0%" stop-color="#22d3ee"/>
      <stop offset="100%" stop-color="#38bdf8"/>
    </linearGradient>
  </defs>
  <rect width="82" height="82" rx="18" fill="url(#botbg)"/>
  <circle cx="41" cy="39" r="31" fill="#38bdf8" opacity="0.12"/>
  <rect x="39" y="10" width="4" height="9" rx="2" fill="#94a3b8"/>
  <circle cx="41" cy="9" r="3.5" fill="#22d3ee"/>
  <rect x="17" y="31" width="5" height="14" rx="2.5" fill="#475569"/>
  <rect x="60" y="31" width="5" height="14" rx="2.5" fill="#475569"/>
  <path d="M16 82 C19 63 28 57 41 57 C54 57 63 63 66 82 Z" fill="url(#botmetal)"/>
  <path d="M31 61 L41 72 L51 61" fill="none" stroke="#22d3ee" stroke-width="2" stroke-linecap="round"/>
  <rect x="22" y="19" width="38" height="34" rx="10" fill="url(#botmetal)" stroke="#94a3b8" stroke-width="1.5"/>
  <rect x="27" y="27" width="28" height="12" rx="5" fill="#0f172a" stroke="#38bdf8" stroke-width="1"/>
  <circle cx="34.5" cy="33" r="3" fill="url(#botvisor)"/>
  <circle cx="47.5" cy="33" r="3" fill="url(#botvisor)"/>
  <rect x="31" y="44" width="20" height="3.5" rx="1.75" fill="#0f172a"/>
  <path d="M35 44 V47.5 M41 44 V47.5 M47 44 V47.5" stroke="#38bdf8" stroke-width="1.2"/>
</svg>`;
  return `data:image/svg+xml;utf8,${encodeURIComponent(svg)}`;
}

export const BOT_AVATAR_OPTION: AvatarOption = {
  id: "duel-bot",
  name: "Duel Bot",
  title: "Automated Opponent",
  accent: "#38bdf8",
  dataUri: renderBotSvg(),
};

export const AVATAR_OPTIONS: readonly AvatarOption[] = [
  ...AVATAR_SPECS.map((spec) => ({
    id: spec.id,
    name: spec.name,
    title: spec.title,
    accent: spec.accent,
    dataUri: renderAnimeSvg(spec),
  })),
  BOT_AVATAR_OPTION,
];

export const HUMAN_AVATAR_OPTIONS: readonly AvatarOption[] = AVATAR_OPTIONS.filter(
  (option) => option.id !== BOT_AVATAR_OPTION.id,
);

const AVATAR_MAP = new Map<string, AvatarOption>(
  AVATAR_OPTIONS.map((option) => [option.id, option]),
);

export function normalizeAvatarId(raw?: string | null): string {
  const id = (raw ?? "").trim();
  if (id && AVATAR_MAP.has(id)) {
    return id;
  }
  return DEFAULT_AVATAR_ID;
}

export function getAvatarOption(raw?: string | null): AvatarOption {
  return AVATAR_MAP.get(normalizeAvatarId(raw)) ?? AVATAR_OPTIONS[0];
}

export function getAvatarUrl(raw?: string | null): string {
  return getAvatarOption(raw).dataUri;
}
