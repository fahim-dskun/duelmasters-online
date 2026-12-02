import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import "./App.css";
import { SignJWT } from "jose";
import {
  Duel,
  type DuelChatUser,
  type DuelChatUserResolver,
  type DuelChatUserTriggerProps,
} from "../../packages/duel-interface";

const SECRET_VALUE =
  import.meta.env.VITE_DUEL_SECRET ?? "duel-secret";
const SECRET = new TextEncoder().encode(SECRET_VALUE);
const DUEL_WS_URL =
  import.meta.env.VITE_DUEL_WS_URL ?? "ws://127.0.0.1:3001";
const DECK_SIZE = 40;
const MAX_COPIES_PER_CARD = 4;

type CardSummary = {
  uid: string;
  name: string;
};

type DevDuel = {
  id: string;
};

type DevChatProfile = DuelChatUser & {
  joined: string;
  gamesPlayed: number;
  badges: { name: string; color: string }[];
};

function createAvatarDataUrl(
  initials: string,
  startColor: string,
  endColor: string,
): string {
  const svg = `
    <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 96 96">
      <defs>
        <linearGradient id="background" x1="0" y1="0" x2="1" y2="1">
          <stop offset="0" stop-color="${startColor}" />
          <stop offset="1" stop-color="${endColor}" />
        </linearGradient>
      </defs>
      <rect width="96" height="96" rx="48" fill="url(#background)" />
      <circle cx="72" cy="23" r="20" fill="white" fill-opacity="0.12" />
      <text x="48" y="58" text-anchor="middle" fill="white"
        font-family="Arial, sans-serif" font-size="32" font-weight="700">
        ${initials}
      </text>
    </svg>
  `;

  return `data:image/svg+xml,${encodeURIComponent(svg)}`;
}

const DEV_CHAT_PROFILES: readonly DevChatProfile[] = [
  {
    username: "Player1",
    avatarUrl: createAvatarDataUrl("P1", "#f97316", "#dc2626"),
    joined: "Jan 2024",
    gamesPlayed: 128,
    badges: [{ name: "Fire Duelist", color: "#fb923c" }],
  },
  /*   {
    username: "Player2",
    avatarUrl: createAvatarDataUrl("P2", "#3b82f6", "#7c3aed"),
    joined: "Mar 2024",
    gamesPlayed: 96,
    badges: [{ name: "Water Adept", color: "#60a5fa" }],
  }, */
  {
    username: "Spectator",
    avatarUrl: createAvatarDataUrl("SP", "#10b981", "#0f766e"),
    joined: "Jun 2025",
    gamesPlayed: 42,
    badges: [{ name: "Community Member", color: "#34d399" }],
  },
];

const resolveDevChatUser: DuelChatUserResolver = async (username) => {
  await new Promise((resolve) => window.setTimeout(resolve, 300));

  return (
    DEV_CHAT_PROFILES.find(
      (profile) => profile.username.toLowerCase() === username.toLowerCase(),
    ) ?? null
  );
};

function DevProfilePreviewTrigger({
  user,
  children,
  className,
}: DuelChatUserTriggerProps) {
  const [open, setOpen] = useState(false);
  const [position, setPosition] = useState({ top: 0, left: 0 });
  const triggerRef = useRef<HTMLButtonElement>(null);
  const previewRef = useRef<HTMLDivElement>(null);
  const profile =
    DEV_CHAT_PROFILES.find(
      (candidate) =>
        candidate.username.toLowerCase() === user.username.toLowerCase(),
    ) ?? null;

  useEffect(() => {
    if (!open) return;

    const closeOnOutsideClick = (event: PointerEvent) => {
      const target = event.target as Node;

      if (
        !triggerRef.current?.contains(target) &&
        !previewRef.current?.contains(target)
      ) {
        setOpen(false);
      }
    };
    const closeOnEscape = (event: KeyboardEvent) => {
      if (event.key === "Escape") setOpen(false);
    };
    const closeOnViewportChange = () => setOpen(false);

    document.addEventListener("pointerdown", closeOnOutsideClick);
    document.addEventListener("keydown", closeOnEscape);
    window.addEventListener("resize", closeOnViewportChange);
    window.addEventListener("scroll", closeOnViewportChange, true);

    return () => {
      document.removeEventListener("pointerdown", closeOnOutsideClick);
      document.removeEventListener("keydown", closeOnEscape);
      window.removeEventListener("resize", closeOnViewportChange);
      window.removeEventListener("scroll", closeOnViewportChange, true);
    };
  }, [open]);

  if (!profile || user.username.startsWith("Guest ")) {
    return <span className={className}>{children}</span>;
  }

  const togglePreview = () => {
    if (!open && triggerRef.current) {
      const rect = triggerRef.current.getBoundingClientRect();
      const previewWidth = 288;
      const previewHeight = 210;
      const left = Math.max(
        8,
        Math.min(rect.left, window.innerWidth - previewWidth - 8),
      );
      const top =
        rect.bottom + previewHeight + 8 <= window.innerHeight
          ? rect.bottom + 8
          : Math.max(8, rect.top - previewHeight - 8);

      setPosition({ top, left });
    }

    setOpen((current) => !current);
  };

  return (
    <>
      <button
        ref={triggerRef}
        type="button"
        aria-expanded={open}
        aria-haspopup="dialog"
        className={`block border-0 bg-transparent p-0 text-left leading-none text-inherit cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white/50 ${className}`}
        onClick={togglePreview}
      >
        {children}
      </button>
      {open &&
        createPortal(
          <div
            ref={previewRef}
            role="dialog"
            aria-label={`${user.username} profile preview`}
            className="fixed z-[100] w-72 space-y-4 rounded-xl border border-white/15 bg-zinc-900 p-4 text-white shadow-2xl"
            style={position}
          >
            <div className="flex items-center gap-3">
              {profile?.avatarUrl ? (
                <img
                  src={profile.avatarUrl}
                  alt=""
                  className="size-12 rounded-full"
                />
              ) : (
                <div className="flex size-12 items-center justify-center rounded-full bg-white/10 font-semibold">
                  {user.username.slice(0, 2).toUpperCase()}
                </div>
              )}
              <div className="min-w-0">
                <div className="truncate font-semibold">{user.username}</div>
                <div className="text-xs text-zinc-400">
                  Joined {profile?.joined ?? "locally"}
                </div>
              </div>
            </div>
            <div className="rounded-lg bg-white/5 p-2 text-center">
              <div className="font-medium">{profile?.gamesPlayed ?? 0}</div>
              <div className="text-xs text-zinc-400">Games</div>
            </div>
            {profile && profile.badges.length > 0 && (
              <div className="flex flex-wrap gap-2">
                {profile.badges.map((badge) => (
                  <span
                    key={badge.name}
                    className="rounded-full border px-2.5 py-1 text-xs font-medium"
                    style={{
                      borderColor: `${badge.color}55`,
                      backgroundColor: `${badge.color}14`,
                      color: badge.color,
                    }}
                  >
                    {badge.name}
                  </span>
                ))}
              </div>
            )}
            <div className="text-xs text-zinc-500">
              Local profile preview for duel-interface development.
            </div>
          </div>,
          document.body,
        )}
    </>
  );
}

const renderDevProfilePreview = (props: DuelChatUserTriggerProps) => (
  <DevProfilePreviewTrigger {...props} />
);

const buildRandomDeck = (availableCards: CardSummary[]): string[] => {
  const cardPool = availableCards.flatMap((card) =>
    Array.from({ length: MAX_COPIES_PER_CARD }, () => card.uid),
  );

  if (cardPool.length < DECK_SIZE) {
    throw new Error(
      `The simulator exposed too few cards to build a ${DECK_SIZE}-card deck`,
    );
  }

  for (let index = cardPool.length - 1; index > 0; index -= 1) {
    const randomIndex = Math.floor(Math.random() * (index + 1));
    [cardPool[index], cardPool[randomIndex]] = [
      cardPool[randomIndex],
      cardPool[index],
    ];
  }

  return cardPool.slice(0, DECK_SIZE);
};

type DevRole = "host" | "ally" | "guest" | "rival" | "spectator";
const DEV_MODE =
  typeof window !== "undefined" &&
  new URLSearchParams(window.location.search).get("mode") === "1v1"
    ? "1v1"
    : "2v2";

const SEATS_2V2 = [
  {role: "host", id: "1", username: "Team A · Player 1"},
  {role: "ally", id: "2", username: "Team A · Player 2"},
  {role: "guest", id: "3", username: "Team B · Player 1"},
  {role: "rival", id: "4", username: "Team B · Player 2"},
] as const;

const SEATS_1V1 = [
  {role: "host", id: "1", username: "Player 1"},
  {role: "guest", id: "2", username: "Player 2"},
] as const;

const SEATS = DEV_MODE === "1v1" ? SEATS_1V1 : SEATS_2V2;

function App() {
  const [loading, setLoading] = useState(false);
  const [duel, setDuel] = useState<DevDuel | null>(null);
  const [tokens, setTokens] = useState<Record<DevRole, string>>({
    host: "", ally: "", guest: "", rival: "", spectator: "",
  });
  const [error, setError] = useState<string | null>(null);
  const [activePlayer, setActivePlayer] = useState<DevRole>("host");
  const [cards, setCards] = useState<CardSummary[]>([]);

  const createMatch = async () => {
    setLoading(true);
    setError(null);

    try {
      const cardsRes = await fetch("/api/cards");

      if (!cardsRes.ok) {
        throw new Error(`HTTP error! status: ${cardsRes.status}`);
      }

      const availableCards = (await cardsRes.json()) as CardSummary[];
      setCards(availableCards);

      const payload =
        DEV_MODE === "1v1"
          ? {
              hostId: SEATS_1V1[0].id,
              hostUsername: SEATS_1V1[0].username,
              hostDeck: buildRandomDeck(availableCards),
              guestId: SEATS_1V1[1].id,
              guestUsername: SEATS_1V1[1].username,
              guestDeck: buildRandomDeck(availableCards),
              name: "1v1 Arena · Development",
              formatId: "standard-1v1",
              formatName: "Standard 1v1",
              startingPlayerId: "1",
              visibility: "private",
            }
          : {
              players: SEATS_2V2.map((seat) => ({
                userId: seat.id,
                username: seat.username,
                deck: buildRandomDeck(availableCards),
              })),
              name: "2v2 Team Arena · Development",
              formatId: "team-combat-2v2",
              formatName: "Team Combat 2v2",
              startingPlayerId: "1",
              visibility: "private",
            };

      const matchRes = await fetch("/api/match", {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          Authorization: `Bearer ${SECRET_VALUE}`,
        },
        body: JSON.stringify(payload),
      });

      if (!matchRes.ok) {
        throw new Error(`HTTP error! status: ${matchRes.status}`);
      }

      const match = (await matchRes.json()) as DevDuel;

      const nextTokens = {} as Record<DevRole, string>;
      for (const seat of [...SEATS, {role: "spectator", id: "5", username: "Spectator"}] as const) {
        nextTokens[seat.role] = await new SignJWT({
          id: seat.id, username: seat.username, matchId: match.id,
        })
          .setProtectedHeader({alg: "HS256"})
          .setIssuedAt()
          .setExpirationTime("6h")
          .sign(SECRET);
      }
      setTokens(nextTokens);
      setDuel(match);
    } catch (err) {
      setError(err instanceof Error ? err.message : "An error occurred");
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    createMatch();
  }, []);

  useEffect(() => {
    const handleKeyPress = (event: KeyboardEvent) => {
      if (event.target instanceof HTMLInputElement || event.target instanceof HTMLTextAreaElement) return;
      const shortcut: Record<string, DevRole> =
        DEV_MODE === "1v1"
          ? {"1": "host", "2": "guest", "5": "spectator"}
          : {"1":"host", "2":"ally", "3":"guest", "4":"rival", "5":"spectator"};
      if (shortcut[event.key]) setActivePlayer(shortcut[event.key]);
    };
    window.addEventListener("keydown", handleKeyPress);
    return () => window.removeEventListener("keydown", handleKeyPress);
  }, []);

  return (
    <>
      {loading && (
        <p className="text-white mt-20 text-center">Loading match...</p>
      )}
      {error && (
        <p className="text-red-600 mt-20 text-center">Error: {error}</p>
      )}

      {duel && (
        <div className="h-screen w-full">
          {(DEV_MODE === "1v1"
            ? (["host", "guest", "spectator"] as const)
            : (["host", "ally", "guest", "rival", "spectator"] as const)
          ).map((role) => (
            <div key={role} className={activePlayer === role ? "block" : "hidden"}>
              <Duel
                hostUrl={DUEL_WS_URL}
                duelId={duel.id}
                duelToken={tokens[role]}
                resolveChatUser={resolveDevChatUser}
                renderChatUserTrigger={renderDevProfilePreview}
                devTools={{cards, activePlayer, onPlayerSwitch: setActivePlayer}}
                onDuelFinished={role === "host" ? (message) => {
                  alert(`Duel finished! ${message.winnerTeam === 0 ? "Team A" : message.winnerTeam === 1 ? "Team B" : "No team"} won. ${message.turns} turns played.`);
                } : undefined}
              />
            </div>
          ))}
        </div>
      )}
    </>
  );
}

export default App;
