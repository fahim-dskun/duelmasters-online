# Duel Masters Online V1.0 BETA — Release (`1.0.0-beta.1`)

An unofficial browser simulator for the [Duel Masters Trading Card Game](<https://duelmasters.fandom.com/wiki/Duel_Masters_(Card_Game)>), written in Go and React. Supports classic **1v1 Duel**, house-rule **2v2 Team Combat**, built-in **AI Bot opponents**, **Tutorial Mode**, and optional **persistent accounts**.

[Play Live](https://duelmasters.dskun.dev/) · [Project GitHub](https://github.com/fahim-dskun/duelmasters-online) · [Discord](https://discord.gg/umEpkDB) · [Upstream Fork](https://github.com/sindreslungaard/duel-masters)

**Docs:** [V1.0 BETA Notes](docs/V1.0-BETA.md) · [Bot Engine](docs/BOT_ENGINE.md) · [Database Setup](docs/DATABASE.md) · [Deployment Guide](docs/DEPLOYMENT.md) · [Testing](docs/TESTING.md) · [FAQ](FAQ.md) · [Verification](docs/VERIFICATION.md) · [Privacy](PRIVACY.md)

> [!IMPORTANT]
> **V1.0 BETA — Release (`1.0.0-beta.1`)** is the first public beta release for Duel Masters Online, featuring optional persistent accounts, rule-based AI bots, Tutorial Academy, 11 pre-made decks, `DM1:` deck codes, match history, host moderation, and a modernized dark arena & hub UI. Guests can still play everything without signing up.

**New to the app?** Scroll down for [Windows quick start](#quick-start-windows), double-click `PLAY.cmd` / `SHARE.cmd` locally, or jump straight onto the live site. Legacy setup notes live in [ARENA-UPDATE.md](docs/history/ARENA-UPDATE.md).

## Screenshots

| Home & Public Rooms | 2v2 Human + Bot Lobby |
|---|---|
| ![Home lobby and room directory](docs/screenshots/home-lobby.png) | ![Multiplayer 2v2 lobby with bots and host controls](docs/screenshots/multiplayer-lobby.png) |

| Live Battle Arena | Play vs Bot Setup |
|---|---|
| ![Live 1v1 duel vs AI Bot](docs/screenshots/battle-arena.png) | ![Play vs Duel Bot setup modal](docs/screenshots/bot-match-setup.png) |

| Deck Builder (895 Cards) | Pre-Made Deck Library |
|---|---|
| ![Deck builder with catalog and filters](docs/screenshots/deck-builder.png) | ![11 verified pre-made decks with mana curve](docs/screenshots/premade-decks.png) |

| Tutorial Academy (12 Lessons) | Match History & Categorized Stats |
|---|---|
| ![Interactive Tutorial Academy](docs/screenshots/tutorial-academy.png) | ![Match history and PvP vs Bot statistics](docs/screenshots/match-history.png) |

| Player Settings & Avatars | Mobile Home & Arena |
|---|---|
| ![Player settings, avatars, and audio volume](docs/screenshots/player-profile.png) | ![Mobile responsive home](docs/screenshots/mobile-home.png) ![Mobile duel view](docs/screenshots/mobile-arena.png) |

## Custom rules & differences from official Duel Masters

**This is an unofficial fan simulator with house rules.** The rules below apply to normal website-created rooms in V1.0 BETA; they are project-specific choices rather than official tabletop tournament rules.

| Feature | How it works in this simulator |
|---|---|
| 1v1 Duel | Two players, separate 40-card decks, alternating turns. Rooms default to Public (Private remains available via toggle) and return to the same lobby for replay after finishing. |
| Rock-paper-scissors (RPS) | Before the first turn, both players (or team representatives) have 10 seconds to choose rock, paper or scissors. Choices stay hidden until both finalize, then every round, timeout auto-pick, tie, and winner/starter is broadcast to the match log. |
| 2v2 Team Combat | A custom four-player format, with two players per team. Each has an independent deck, hand, mana, shields, battle zone and graveyard. |
| Team representative | In 2v2, teammates have 10 seconds to nominate themselves or each other. Matching votes or a single vote select the nominee; conflicting votes or no votes are resolved randomly between the two seats. Only the representatives play RPS. |
| Team turn order | The winning team's first seat opens, regardless of which teammate represented it. The cycle is A1 → B1 → A2 → B2 → A1; a Team B win starts at B1. Eliminated seats are skipped. |
| Team combat | Players may attack either opposing player or either opponent's eligible creatures. When blocking is allowed, the attacked player gets the first opportunity to block, followed by their teammate. |
| Team victory | Damage, deck-out or resignation eliminates the individual player. The match continues while a teammate survives. A team loses only when both of its players are eliminated. |
| Customizable turn timers | Host selects Turbo (60s), Default (90s, default), Long (120s), or No Time Limit (Unlimited) at room creation or between matches. |
| Decision-paused 20s timer | Waiting on blocks, shield triggers, searches, selections, or non-dismissible previews pauses the main turn clock and runs a 20-second decision timer (including in Unlimited rooms). Unanswered optional prompts decline; mandatory prompts choose randomly from valid options. |
| Disconnect grace (120s) | Active-player disconnects pause timers and start a 120-second cumulative per-player grace bank across reconnects. 1v1 expires into forfeit; 2v2 eliminates only the timed-out player. Spectators never pause timers. |
| Dynamic card power | Authoritative engine power (base, buffs/debuffs, when-attacking) displays on battlezone cards and previews without exposing hidden opponent information. |
| Spectator seats & hand view | Watchers can join dedicated spectator slots (even when player seats are full), swap mutually with players before start, and view hands only when enabled by the host (`Allow Spectators` / `Spectators See Hands`). Spectators are blocked from all gameplay/admin commands. |
| Inactive room cleanup | Unstarted idle rooms close after 5 minutes (passive polling does not reset inactivity), warning in the final 60s and notifying remaining members. |

The opening RPS selects the starting side only; it does not change team seating or the rest of the duel's turn rotation. The older authenticated developer match API is an exception: it retains its configured starter and untimed behavior for compatibility.

| Accounts (optional) | Neon PostgreSQL + Argon2id (`Auth` / `Continue as Guest`), CSRF protection, HttpOnly sessions, and single-use recovery codes. Guests retain full access to multiplayer, bots, tutorials, deck builder, and local storage. |
| AI Bot Opponents | Pure Go rule-based bots (`beginner` & `default`) running in a dedicated per-match goroutine with hidden-info isolation across 1v1 and 2v2, `"duel-bot"` avatar, RPS opening, and thinking indicator. Zero external AI APIs. |
| Tutorial Academy | 12 progressive lessons (4 interactive guides + 8 live engine scenarios against the Beginner Bot) with Unlimited turn timer, disabled decision auto-timeouts, and milestone tracking. |
| Pre-Made Decks & `DM1:` | 11 verified 40-card decks (adapted DM-02/06/08/10 classics + custom mono/multiciv archetypes) plus compact `DM1:` deck import/export and plain-text decklists. |
| History & Moderation | Up to 10 visible recent matches & separated category win/loss stats (`pvp_1v1`, `pvp_2v2`, `bot_beginner`, `bot_default`, `bot_mixed`, `mixed_teams`; excludes tutorials & `no_contest`); host kick with room-scoped rejoin revocations. |

Read the [V1.0 BETA guide](docs/V1.0-BETA.md), [Bot Engine docs](docs/BOT_ENGINE.md), [Database guide](docs/DATABASE.md), [V2.8 release notes](docs/V2.8.md), [V2.5 notes](docs/V2.5.md), and [FAQ](FAQ.md). Card-specific team interactions have not been exhaustively audited across every set. See [known limitations](#known-limitations) and [TESTING.md](docs/TESTING.md).

## Credits and AI disclosure

This fan project is maintained by Dskun and based on Shobu.io / [Duel Masters by Sindre Slungaard](https://github.com/sindreslungaard/duel-masters). The original MIT copyright and license are preserved in [LICENSE](LICENSE). Development of this fork has relied substantially on AI-assisted tools, including ChatGPT and OpenCode, for coding, debugging, UI work, documentation and testing assistance. AI-generated changes require human review and may contain errors. This is not an official product, and attribution is not permission to distribute third-party assets. See [asset permissions](docs/ASSETS.md).

> [!NOTE]
> This repository is not affiliated with the Duel Masters trademark or its owner Wizards of the Coast.

## What is in the box

- A Go rules engine and WebSocket server (`sim/`)
- A production React app with a room lobby, shareable invite links, and a deck builder (`web/`)
- A reusable duel UI package (`packages/duel-interface/`)
- A development harness that opens all four seats and a spectator in one browser (`.dev/`)
- Playable cards registered in the Go engine, with rules text from the bundled local catalog (`sim/api/carddata/DuelMastersCards.json`)

The production build is a **single executable** that serves the browser app, REST API, and WebSocket server from one port. Your friends only need a browser. Local play needs nothing else installed; public sharing uses the optional Cloudflare Tunnel described below.

---

## Quick start (Windows)

Install Node.js 22 (22.12 or newer), Go 1.26 and Git before building from source. A clean source archive intentionally does not include dependencies or a prebuilt executable.

### 1. Build once

From the repository root:

```powershell
powershell -ExecutionPolicy Bypass -File scripts/build.ps1
```

This installs the frontend dependencies, builds the shared interface and web app, embeds them (plus the card catalog) into the Go binary, runs the test suite, and writes:

```text
dist\duel-masters.exe
```

Use `-SkipTests` when you want a faster rebuild:

```powershell
powershell -ExecutionPolicy Bypass -File scripts/build.ps1 -SkipTests
```

### 2. Run the game host

```powershell
powershell -ExecutionPolicy Bypass -File scripts/run.ps1
```

Or double-click `dist\duel-masters.exe`. The browser opens at:

```text
http://localhost:3001
```

Create a room, copy the invite link, and send it to one friend for 1v1 or three friends for 2v2. They do not need an account or any software.

### 3. Play with friends over the internet

Install Cloudflare Tunnel once:

```powershell
winget install --id Cloudflare.cloudflared -e
```

Then start the game and a public HTTPS URL together:

```powershell
powershell -ExecutionPolicy Bypass -File scripts/share.ps1
```

The script prints a URL like:

```text
https://random-words-1234.trycloudflare.com
```

Open it, create a room, and share the **room invite link** (for example `https://random-words-1234.trycloudflare.com/room/AbC123`). Keep the script window open while you play.

> **Quick-tunnel URLs change every restart.** For a permanent URL, create a Cloudflare named tunnel and route a domain you own to it, then run `cloudflared tunnel run` alongside `duel-masters.exe`. The game itself does not need any configuration changes: it uses same-origin `/api` and `/ws` URLs.

### LAN-only play

Run the game host, then let friends on the same Wi-Fi open:

```text
http://YOUR-PC-IP:3001
```

Allow port 3001 through Windows Firewall if prompted.

---

## How a game flows

1. **Pick a name or sign in (optional).** Play immediately as a guest, or create an optional account to sync up to 30 decks, your avatar, match history, and tutorial progress across devices. Choose **1v1** or **2v2**, set **Public** (default, listed in the directory) or **Private** (invite link/code only), and select a turn timer (`Turbo 60s`, `Default 90s`, `Long 120s`, or `No Time Limit`). For solo play, open **Play vs Bot** or **Tutorial Mode** straight from the home page.
2. **Share the link, browse Public Rooms, or add bots.** Public rooms refresh automatically on the home page and hide once full, started, or closed. In any room lobby, the host can add **Beginner** or **Default** AI bots to empty seats, toggle **Humans replace bots on join**, swap seats, allow spectators, or kick unwanted lobby players/spectators.
3. **Pick or build a 40-card deck.** Start with any of the **11 verified pre-made decks**, build your own (40 cards, max 4 copies per card), or share decks using compact **`DM1:` deck codes** and plain-text exports. Guest data stays in browser `localStorage`; account data is saved in PostgreSQL. See [privacy and storage](PRIVACY.md).
4. **Host starts the match** once occupied seats are ready.
5. **Determine the starting side.** Players (or elected 2v2 representatives) play a 10-second rock-paper-scissors opening. AI bots pick cleanly using fair randomness without seeing human choices.
6. **Play in the browser.** 1v1 alternates turns; 2v2 cycles `A1 → B1 → A2 → B2` starting with the winning team's first seat. Prompts/triggers pause the turn clock and start a 20-second decision timer, and disconnects get a 120-second cumulative grace bank per player.

Rooms live in server memory. Unstarted rooms close automatically after 5 minutes of lobby inactivity (with a 60-second warning), and restarting the server clears active rooms and invite links. Use **Leave room** rather than just closing your tab to free a seat right away.

### 2v2 rules used by this build

- Four seats: Team A seat 1/2 and Team B seat 1/2.
- Every player has their own deck, hand, mana, shields, creatures, and graveyard.
- You may attack either enemy player or either enemy's creatures.
- The attacked player chooses whether to block first; their teammate gets a second chance.
- Damage, deck-out or forfeit eliminates only the affected player. Their teammate continues playing, eliminated seats are skipped, and the team loses only when both teammates are eliminated.
- Spectators see public zones and hand counts, never private hands.

---

## Development

### Repository map

| Path | Purpose |
|---|---|
| `sim/` | Go rules engine, REST API, WebSocket server, card implementations |
| `sim/game/bot/` | Pure-Go rule-based AI bots (`beginner` and `default`) & hidden-info view |
| `sim/game/decks/` | Verified pre-made deck library and `DM1:` binary/Base64URL deck codec |
| `sim/db/` | Optional Neon/PostgreSQL store, Argon2id auth, migrations (`001_init.sql`) |
| `sim/api/lobby.go` | In-memory rooms, usernames, bot seats, kick revocations, deck validation |
| `sim/api/handler_lobby.go` | Room HTTP endpoints and signed match tokens |
| `sim/api/static.go` | Embedded production web app |
| `web/` | Production React app: home, room lobby, deck builder, tutorial, modals |
| `packages/duel-interface/` | Shared duel table component (`Duel`, `useDuel`, actions, audio, chat) |
| `.dev/` | Development harness that auto-creates a 4-player match and switches seats with keys `1`–`5` |
| `scripts/` | Build, run, share, and development launchers |
| `sim/tests/` | Engine, card, bot, database, and 2v2 scenario tests |

### Run the development harness

```powershell
powershell -ExecutionPolicy Bypass -File scripts/dev.ps1
```

This starts the Go server and the `.dev` Vite app, then opens:

```text
http://127.0.0.1:5173/
```

The development launcher creates a temporary signing secret and enables local-only admin/test commands. It does not save the secret in a project file. Never expose this harness or its server through a tunnel or the public internet. Stop any existing server on port 3001 before starting it.

### Develop the production web app

Start the Go server on port 3001 in a separate terminal. From the repository root:

```powershell
npm ci --prefix packages/duel-interface
npm run build --prefix packages/duel-interface
npm ci --prefix web
npm run dev --prefix web
```

The production app runs on `http://localhost:5174` and proxies `/api` and `/ws` to the Go server on port 3001.

When you are happy with the UI, rebuild the executable:

```powershell
powershell -ExecutionPolicy Bypass -File scripts/build.ps1 -SkipTests
```

### Tests

```powershell
cd sim
go test ./... -count=1 -timeout 180s
go test ./tests/fx -run '^TestTeam' -count=1 -v
go vet ./...
```

The race detector needs a C toolchain:

```powershell
$env:CGO_ENABLED = "1"
go test -race ./... -count=1 -timeout 300s
```

### Where to make common changes

| Change | Location |
|---|---|
| Add or fix a card | Follow `AGENTS.md`; cards live in `sim/game/cards/<set>/` and are registered in `sim/game/cards/repository.go` |
| Change card-effect helpers | `sim/game/fx/` |
| Change turn/combat/match rules | `sim/game/match/` |
| Change lobby, rooms, tokens | `sim/api/lobby.go`, `sim/api/handler_lobby.go` |
| Change production screens | `web/src/components/` |
| Change the shared duel table | `packages/duel-interface/` |
| Change the dev-only harness | `.dev/src/App.tsx` |
| Change the executable build | `scripts/build.ps1`, `sim/api/static.go`, `sim/cmd/duel-masters/main.go` |

The frontend talks to the server through relative URLs. In production the Go server serves both the app and the API from the same origin, so no CORS or websocket URL configuration is needed.

---

## Packaging and deployment

### Single executable

`scripts/build.ps1` produces `dist/duel-masters.exe`. The binary contains:

- the Go server and rules engine
- the built `web/dist` assets
- `sim/api/carddata/DuelMastersCards.json` for card rules text

The server also works without a `.env` file: it defaults to port `3001` and generates an ephemeral signing secret. Configure `sim/.env` for a stable secret, logging, or a different port:

```ini
local_dev=false
log_level=info
port=3001
secret="replace-with-a-long-random-value"
```

Command-line overrides:

```text
duel-masters.exe -port 8080 -open=false
```

### Docker

```powershell
docker build -t duel-masters .
docker run --rm -p 3001:10000 duel-masters
```

The image builds the web app in a Node stage and embeds it into the Go binary. `-open=false` is already set in the container command.

---

## Render hosting

See [Deployment guide](docs/DEPLOYMENT.md) for the private GitHub repository, CI gate, Render Blueprint, first deployment and future updates. The free plan may sleep when idle.

## API notes

The legacy server-to-server endpoints remain available:

| Endpoint | Auth |
|---|---|
| `GET /api/cards` | public (gzip + `ETag`) |
| `GET /api/decks/templates` | public (11 verified pre-made 40-card decks) |
| `POST /api/decks/code/encode` / `decode` | public (`DM1:` codec) |
| `POST /api/auth/register` / `login` / `logout` / `recover` | public / session cookie + CSRF |
| `GET /api/auth/me`, `PUT /api/auth/profile` / `password`, `DELETE /api/auth/account` | optional session cookie + CSRF |
| `GET/POST/PUT/DELETE /api/account/decks*`, `history`, `tutorial`, `migrate` | authenticated session + CSRF |
| `POST /api/rooms/{id}/bots*`, `POST /api/rooms/{id}/kick` | host room token |
| `POST /api/tutorial/start` | public (launches Beginner bot tutorial match) |
| `GET /api/health` | public (`version: "1.0.0-beta.1"`) |
| `POST /api/rooms` | public: `{ username, avatar?, deck?, mode?, public?, turnTimer?, allowSpectators?, spectatorRevealHands?, allowHumansReplaceBots? }` |
| `GET /api/rooms/{id}` | public; optional room token reveals your seat, spectator slot, swap status, and deck |
| `POST /api/rooms/{id}/join` | public: `{ username, avatar?, deck?, spectate? }` |
| `PUT /api/rooms/{id}/deck` | room token |
| `POST /api/rooms/{id}/ready` | room token |
| `PUT /api/rooms/{id}/settings` | host room token |
| `PUT /api/rooms/{id}/profile` | room token |
| `POST /api/rooms/{id}/move-to-spectator` | room token |
| `POST /api/rooms/{id}/take-seat` | room token |
| `POST /api/rooms/{id}/swap-request` | room token |
| `POST /api/rooms/{id}/swap-respond` | room token |
| `DELETE /api/rooms/{id}/seat` | room token |
| `POST /api/rooms/{id}/start` | host room token |
| `POST /api/rooms/{id}/token` | room token → match websocket token |
| `POST /api/rooms/{id}/spectate` | public spectator token (when enabled) |
| `POST /api/match` | server secret (`Authorization: Bearer …`) |
| `GET /api/matches` | server secret |
| `GET /ws/{matchId}?duelToken=…` | signed match token |

Room tokens and match tokens are signed with `secret`. Account sessions use HttpOnly hashed session cookies (`dm_session`) and CSRF tokens (`dm_csrf`). Decks are validated on the server and are not exposed in public room responses.

---

## Known limitations

- When `DATABASE_URL` is unset or unreachable, the server automatically runs in **guest-only in-memory mode**; live rooms always reside in server RAM so restarts clear active rooms.
- Account recovery uses **single-use recovery codes** shown at registration (or regenerated in Account Settings) because no third-party email service is required or configured; losing both your password and all recovery codes prevents recovery.
- A room link is the primary access control for lobbies; private means unlisted rather than password-locked (hosts can kick unwanted lobby players or spectators).
- Disconnected players share a cumulative 120-second reconnect grace bank per match; exceeding it forfeits (1v1) or eliminates that player (2v2).
- The 2v2 format is a house-rule variant, not an official Duel Masters format, and the full card catalog has not been exhaustively audited for every team-targeting interaction.
- Cloudflare quick tunnels generate transient URLs that change on restart (affecting `localStorage` origin scoping unless a custom domain or server account is used).
- `go test -race` requires a C compiler (GCC/MSVC/MinGW) — runs automatically on Linux in GitHub Actions CI.

## Contributing

Read `AGENTS.md` and `CONTRIBUTING.md` before changing card behavior. Card work has strict rules for events, zones, prompts, cleanup, and tests.
