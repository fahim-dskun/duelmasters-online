# Duel Masters Online

An unofficial browser simulator for the [Duel Masters Trading Card Game](<https://duelmasters.fandom.com/wiki/Duel_Masters_(Card_Game)>), written in Go and React. It supports classic 1v1 duels, a house-rule 2v2 team mode, built-in rule-based bots, an interactive tutorial, and optional accounts.

Current beta: `v1.0.0-beta.1` ([Play Live](https://duelmasters.dskun.dev/) · [GitHub](https://github.com/fahim-dskun/duelmasters-online) · [Discord](https://discord.gg/umEpkDB) · [Upstream](https://github.com/sindreslungaard/duel-masters))

Docs: [v1.0 Beta Notes](docs/V1.0-BETA.md) · [Bot Engine](docs/BOT_ENGINE.md) · [Database Setup](docs/DATABASE.md) · [Deployment Guide](docs/DEPLOYMENT.md) · [Testing](docs/TESTING.md) · [FAQ](FAQ.md) · [Verification](docs/VERIFICATION.md) · [Privacy](PRIVACY.md)

> You do not need an account to play. Guest mode has full access to 1v1, 2v2, vs Bot matches, the tutorial, and the deck builder.

If you want to run it locally on Windows, jump to [Quick start (Windows)](#quick-start-windows) or double-click `PLAY.cmd` / `SHARE.cmd`. Older setup notes are in [ARENA-UPDATE.md](docs/history/ARENA-UPDATE.md).

## Screenshots

| Home & Public Rooms | 2v2 Human + Bot Lobby |
|---|---|
| ![Home lobby and room directory](docs/screenshots/home-lobby.png) | ![Multiplayer 2v2 lobby with bots and host controls](docs/screenshots/multiplayer-lobby.png) |

| Live Battle Arena | Play vs Bot Setup |
|---|---|
| ![Live 1v1 duel vs Bot](docs/screenshots/battle-arena.png) | ![Play vs Bot setup modal](docs/screenshots/bot-match-setup.png) |

| Deck Builder (895 Cards) | Pre-Made Deck Library |
|---|---|
| ![Deck builder with catalog and filters](docs/screenshots/deck-builder.png) | ![11 verified pre-made decks with mana curve](docs/screenshots/premade-decks.png) |

| Tutorial Academy (12 Lessons) | Match History & Categorized Stats |
|---|---|
| ![Interactive Tutorial Academy](docs/screenshots/tutorial-academy.png) | ![Match history and PvP vs Bot statistics](docs/screenshots/match-history.png) |

| Player Settings & Avatars | Mobile Home & Arena |
|---|---|
| ![Player settings, avatars, and audio volume](docs/screenshots/player-profile.png) | ![Mobile responsive home](docs/screenshots/mobile-home.png) ![Mobile duel view](docs/screenshots/mobile-arena.png) |

## Custom rules and differences from official Duel Masters

This is an unofficial fan simulator with house rules. The rules below apply to normal website-created rooms in `v1.0.0-beta.1` and reflect project choices rather than official tabletop tournament rules.

| Feature | How it works in this simulator |
|---|---|
| 1v1 Duel | Two players, separate 40-card decks, alternating turns. Rooms default to Public (Private is available via toggle) and return to the same lobby for replay after finishing. |
| Rock-paper-scissors (RPS) | Before the first turn, both players (or team representatives) have 10 seconds to pick rock, paper, or scissors. Picks stay hidden until both lock in, and each round, timeout auto-pick, tie, and winner are recorded in the match log. |
| 2v2 Team Combat | Four-player format with two players per team. Each player has an independent deck, hand, mana, shields, battle zone, and graveyard. |
| Team representative | In 2v2, teammates have 10 seconds to nominate themselves or their partner. Matching votes or a single vote select the nominee; split votes or no votes pick randomly between the two seats. Only the representatives play RPS. |
| Team turn order | The winning team's first seat opens, regardless of which teammate represented it. Turn order cycles A1 -> B1 -> A2 -> B2 -> A1 (or starts at B1 if Team B wins). Eliminated seats are skipped. |
| Team combat | Players can attack either opponent or either opponent's eligible creatures. When blocking is allowed, the attacked player gets the first chance to block, followed by their teammate. |
| Team victory | Damage, deck-out, or resignation eliminates only that player. The match continues while their teammate is still alive; a team loses when both players are eliminated. |
| Turn timers | Host selects Turbo (60s), Default (90s, default), Long (120s), or Unlimited when creating a room or between matches. |
| 20s decision timer | Waiting on blocks, shield triggers, searches, selections, or non-dismissible previews pauses the main turn clock and runs a 20-second decision timer (even in Unlimited rooms). Unanswered optional prompts decline; mandatory prompts pick randomly from valid options. |
| Disconnect grace (120s) | Active-player disconnects pause timers and count down a 120-second cumulative per-player grace bank across reconnects. Running out forfeits in 1v1 or eliminates only that player in 2v2. Spectators never pause timers. |
| Dynamic card power | Authoritative engine power (base, buffs/debuffs, when-attacking) displays on battlezone cards and previews without leaking hidden opponent info. |
| Spectator seats & hand view | Watchers can join spectator slots even when player seats are full, swap seats with players before start, and view hands when enabled by the host (`Allow Spectators` / `Spectators See Hands`). Spectators cannot run gameplay or admin commands. |
| Inactive room cleanup | Unstarted idle rooms close after 5 minutes (polling does not reset the timer), with a warning in the final 60s. |
| Accounts (optional) | Neon PostgreSQL + Argon2id (`Auth` / `Continue as Guest`), CSRF protection, HttpOnly sessions, and single-use recovery codes. Guests keep full access to multiplayer, bots, tutorials, deck builder, and local storage. |
| Bot opponents | Pure-Go rule-based bots (`beginner` and `default`) running in a per-match goroutine with hidden-info isolation (`BotMatchView`) across 1v1 and 2v2, `"duel-bot"` avatar, RPS opening, and thinking indicator. No external AI APIs are used. |
| Tutorial Academy | 12 lessons (4 concept guides and 8 live engine scenarios against the Beginner Bot) with Unlimited turn timer, disabled decision auto-timeouts, and milestone tracking. |
| Pre-made decks & `DM1:` | 11 verified 40-card decks (adapted DM-02/06/08/10 classics and custom archetypes) plus compact `DM1:` deck import/export and plain-text decklists. |
| History & moderation | Up to 10 recent matches and split category stats (`pvp_1v1`, `pvp_2v2`, `bot_beginner`, `bot_default`, `bot_mixed`, `mixed_teams`; tutorials and `no_contest` excluded). Hosts can kick lobby players or spectators with room-scoped rejoin bans. |

The opening RPS picks the starting side only and does not alter team seating or turn rotation. The older authenticated developer match API keeps its explicit starter and untimed behavior for compatibility.

Read the [v1.0 Beta guide](docs/V1.0-BETA.md), [Bot Engine docs](docs/BOT_ENGINE.md), [Database guide](docs/DATABASE.md), [V2.8 notes](docs/V2.8.md), [V2.5 notes](docs/V2.5.md), and [FAQ](FAQ.md) for details. Card-specific team interactions have not been audited across every set. See [known limitations](#known-limitations) and [TESTING.md](docs/TESTING.md).

## Credits and attribution

This fan project is maintained by Dskun and based on Shobu.io / [Duel Masters by Sindre Slungaard](https://github.com/sindreslungaard/duel-masters). The original MIT copyright and license are preserved in [LICENSE](LICENSE). AI-assisted coding tools were used during development for parts of the codebase, UI, tests, and documentation, with changes reviewed before release. This is not an official product, and attribution is not permission to distribute third-party assets. See [asset permissions](docs/ASSETS.md).

> This repository is not affiliated with the Duel Masters trademark or its owner Wizards of the Coast.

## What is in the box

- Go rules engine and WebSocket server (`sim/`)
- Production React app with room lobby, invite links, and deck builder (`web/`)
- Reusable duel UI package (`packages/duel-interface/`)
- Development harness opening all four seats and a spectator in one browser (`.dev/`)
- Playable cards registered in the Go engine with rules text from `sim/api/carddata/DuelMastersCards.json`

The production build compiles into a single executable that serves the React app, REST API, and WebSocket server from one port. Players only need a browser. Local play needs nothing else installed, and public sharing can use the optional Cloudflare Tunnel setup below.

## Quick start (Windows)

Install Node.js 22 (22.12 or newer), Go 1.26, and Git before building from source. Source archives do not bundle dependencies or a prebuilt executable.

### 1. Build once

From the repository root:

```powershell
powershell -ExecutionPolicy Bypass -File scripts/build.ps1
```

This installs frontend dependencies, builds the shared interface and web app, embeds them (and the card catalog) into the Go binary, runs the test suite, and outputs:

```text
dist\duel-masters.exe
```

Pass `-SkipTests` for a faster rebuild:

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

Create a room, copy the invite link, and send it to friends. They do not need an account or any extra software.

### 3. Play with friends over the internet

Install Cloudflare Tunnel once:

```powershell
winget install --id Cloudflare.cloudflared -e
```

Then start the game and a public HTTPS URL together:

```powershell
powershell -ExecutionPolicy Bypass -File scripts/share.ps1
```

The script prints a URL like `https://random-words-1234.trycloudflare.com`. Open it, create a room, and share the invite link (such as `https://random-words-1234.trycloudflare.com/room/AbC123`). Keep the script window open while playing.

> Quick-tunnel URLs change every restart. For a permanent URL, set up a named Cloudflare Tunnel pointing a domain you own at `duel-masters.exe`. The app uses same-origin `/api` and `/ws` URLs and needs no extra configuration.

### LAN-only play

Run the game host and let friends on the same Wi-Fi open `http://YOUR-PC-IP:3001`. Allow port 3001 through Windows Firewall if prompted.

## How a game flows

1. **Pick a name or sign in (optional).** Play as a guest, or create an account to sync up to 30 decks, your avatar, match history, and tutorial progress across devices. Pick 1v1 or 2v2, set Public or Private, and pick a turn timer (`Turbo 60s`, `Default 90s`, `Long 120s`, or `No Time Limit`). For solo play, open **Play vs Bot** or **Tutorial Mode** from the home page.
2. **Share the link, browse Public Rooms, or add bots.** Public rooms refresh automatically on the home page and hide once full, started, or closed. In a lobby, the host can add **Beginner** or **Default** bots to open seats, toggle **Humans replace bots on join**, swap seats, allow spectators, or kick lobby players and spectators.
3. **Pick or build a 40-card deck.** Start with any of the 11 pre-made decks, build your own (40 cards, max 4 copies per card), or share decks with `DM1:` deck codes and plain-text exports. Guest data stays in browser `localStorage`; account data is saved in PostgreSQL. See [PRIVACY.md](PRIVACY.md).
4. **Host starts the match** once occupied seats are ready.
5. **Determine the starting side.** Players (or elected 2v2 representatives) play a 10-second RPS opening. Bots pick randomly without seeing human choices.
6. **Play in the browser.** 1v1 alternates turns; 2v2 cycles `A1 -> B1 -> A2 -> B2` starting with the winning team's first seat. Prompts and triggers pause the turn clock and run a 20-second decision timer, and disconnects share a 120-second cumulative grace bank per player.

Rooms live in server memory. Unstarted rooms close after 5 minutes of lobby inactivity (with a 60-second warning), and restarting the server clears active rooms and invite links. Use **Leave room** rather than just closing your tab to free a seat right away.

### 2v2 rules used by this build

- Four seats: Team A seat 1/2 and Team B seat 1/2.
- Every player has their own deck, hand, mana, shields, creatures, and graveyard.
- You may attack either enemy player or either enemy's creatures.
- The attacked player chooses whether to block first; their teammate gets a second chance.
- Damage, deck-out, or forfeit eliminates only the affected player. Their teammate continues playing, eliminated seats are skipped, and the team loses only when both teammates are eliminated.
- Spectators see public zones and hand counts, never private hands.

## Development

### Repository map

| Path | Purpose |
|---|---|
| `sim/` | Go rules engine, REST API, WebSocket server, card implementations |
| `sim/game/bot/` | Pure-Go rule-based bots (`beginner` and `default`) & hidden-info view |
| `sim/game/decks/` | Verified pre-made deck library and `DM1:` binary/Base64URL deck codec |
| `sim/db/` | Optional Neon/PostgreSQL store, Argon2id auth, migrations (`001_init.sql`) |
| `sim/api/lobby.go` | In-memory rooms, usernames, bot seats, kick revocations, deck validation |
| `sim/api/handler_lobby.go` | Room HTTP endpoints and signed match tokens |
| `sim/api/static.go` | Embedded production web app |
| `web/` | Production React app: home, room lobby, deck builder, tutorial, modals |
| `packages/duel-interface/` | Shared duel table component (`Duel`, `useDuel`, actions, audio, chat) |
| `.dev/` | Development harness opening all four seats and a spectator (`1` to `5` switches seats) |
| `scripts/` | Build, run, share, and development launchers |
| `sim/tests/` | Engine, card, bot, database, and 2v2 scenario tests |

### Run the development harness

```powershell
powershell -ExecutionPolicy Bypass -File scripts/dev.ps1
```

This starts the Go server and the `.dev` Vite app, then opens `http://127.0.0.1:5173/`.

The dev launcher generates a temporary signing secret and enables local-only admin/test commands without writing secrets to project files. Never expose this harness through a tunnel or the public internet. Stop any existing server on port 3001 before starting it.

### Develop the production web app

Start the Go server on port 3001 in a separate terminal. From the repository root:

```powershell
npm ci --prefix packages/duel-interface
npm run build --prefix packages/duel-interface
npm ci --prefix web
npm run dev --prefix web
```

The production app runs on `http://localhost:5174` and proxies `/api` and `/ws` to port 3001. When ready, rebuild the executable:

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

The race detector needs a C toolchain (GCC/MSVC/MinGW):

```powershell
$env:CGO_ENABLED = "1"
go test -race ./... -count=1 -timeout 300s
```

### Where to make common changes

| Change | Location |
|---|---|
| Add or fix a card | Follow `AGENTS.md`; cards live in `sim/game/cards/<set>/` and register in `sim/game/cards/repository.go` |
| Change card-effect helpers | `sim/game/fx/` |
| Change turn/combat/match rules | `sim/game/match/` |
| Change lobby, rooms, tokens | `sim/api/lobby.go`, `sim/api/handler_lobby.go` |
| Change production screens | `web/src/components/` |
| Change the shared duel table | `packages/duel-interface/` |
| Change the dev-only harness | `.dev/src/App.tsx` |
| Change the executable build | `scripts/build.ps1`, `sim/api/static.go`, `sim/cmd/duel-masters/main.go` |

The frontend talks to the server over relative URLs. In production, the Go binary serves both the app and API from the same origin, so no CORS or websocket URL configuration is needed.

## Packaging and deployment

### Single executable

`scripts/build.ps1` produces `dist/duel-masters.exe`, embedding the Go server and rules engine, built `web/dist` assets, and `sim/api/carddata/DuelMastersCards.json`.

The server also runs without a `.env` file, defaulting to port `3001` with an ephemeral signing secret. Configure `sim/.env` for a fixed secret, logging, or a different port:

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

The Dockerfile builds the web app in a Node stage and embeds it into the Go binary (`-open=false` is set in the container command).

## Render hosting

See [Deployment guide](docs/DEPLOYMENT.md) for the Render Blueprint, CI checks, first deployment, and updates. Render's free plan may sleep when idle.

## API notes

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
| `POST /api/rooms/{id}/token` | room token -> match websocket token |
| `POST /api/rooms/{id}/spectate` | public spectator token (when enabled) |
| `POST /api/match` | server secret (`Authorization: Bearer ...`) |
| `GET /api/matches` | server secret |
| `GET /ws/{matchId}?duelToken=...` | signed match token |

Room and match tokens are signed with `secret`. Account sessions use HttpOnly hashed session cookies (`dm_session`) and CSRF tokens (`dm_csrf`). Decks are validated on the server and omitted from public room responses.

## Known limitations

- When `DATABASE_URL` is unset or unreachable, the server runs in guest-only in-memory mode. Live rooms always stay in server RAM, so restarts clear active rooms.
- Account recovery uses single-use recovery codes shown at signup (or regenerated in Account Settings) because no third-party email service is attached. Losing both your password and all recovery codes locks the account.
- Private rooms are unlisted rather than password-protected; anyone with the room link can attempt to join an open seat (hosts can kick unwanted lobby players or spectators).
- Disconnected players share a 120-second cumulative reconnect grace bank per match; running out forfeits in 1v1 or eliminates that player in 2v2.
- The 2v2 format is a house-rule variant, not an official Duel Masters format, and the full card catalog has not been audited for every team-targeting interaction.
- Cloudflare quick tunnels generate transient URLs on every restart, which changes `localStorage` origin scoping unless a custom domain or server account is used.
- `go test -race` requires a C compiler (GCC/MSVC/MinGW) and runs on Linux in GitHub Actions CI.

## Contributing

Read [AGENTS.md](AGENTS.md) and [CONTRIBUTING.md](CONTRIBUTING.md) before changing card behavior. Card work has strict rules for events, zones, prompts, cleanup, and tests.
