# Duel Masters V2.8

**Start here:** [Deployment guide](docs/DEPLOYMENT.md) · [FAQ](FAQ.md) · [V2.8 release notes](docs/V2.8.md) · [Verification report](docs/VERIFICATION.md) · [Asset permissions](docs/ASSETS.md) · [Privacy](PRIVACY.md)

This is a source-only deployment candidate, not a verified live service. Run the GitHub checks and review asset permissions before public distribution.

**V2.8 room, timer, avatar, and spectator rules:** See [V2.8 rules and release guide](docs/V2.8.md). New rooms default to Public visibility and the 90-second turn timer, with persistent replay rooms, 20s paused decision prompts, 120s disconnect grace, dynamic battlezone power display, spectator controls, and original anime-inspired avatars.

**Arena update (V1.1):** See [ARENA-UPDATE.md](docs/history/ARENA-UPDATE.md) for the new battle UI, effect details, validation and Windows launch steps. Double-click `PLAY.cmd` or `SHARE.cmd` to build on first launch.

A multiplayer browser simulator for the [Duel Masters Trading Card Game](<https://duelmasters.fandom.com/wiki/Duel_Masters_(Card_Game)>), with **1v1 Duel** and a cooperative **2v2 Team Combat** mode.

[Project GitHub](https://github.com/fahim-dskun/duelmasters-online) · [Discord community](https://discord.gg/umEpkDB) · [Original upstream repository](https://github.com/sindreslungaard/duel-masters)

## Custom rules & differences from official Duel Masters

**This is an unofficial fan simulator with house rules.** The following rules apply to normal website-created rooms in V2.8; they are project-specific choices, not a claim that these are the official tabletop or tournament rules.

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

Read the [V2.8 release notes](docs/V2.8.md), [V2.5 notes](docs/V2.5.md), [2v2 development notes (historical)](docs/history/2V2_PROGRESS_REPORT.md) and [FAQ](FAQ.md). Card-specific team interactions and clock-expiry behavior have not been exhaustively verified. See [known limitations](#known-limitations) and the [verification report](docs/VERIFICATION.md).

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

1. **Enter a player name**, choose 1v1 or 2v2, and create a room. Choose Private (default, unlisted) or Public (listed for everyone browsing this server). You become the host.
2. **Share the invite link or browse Public Rooms.** The home page groups joinable rooms by format after you enter a player name; it refreshes roughly every four seconds. Join opens the room, where you confirm your seat. Full, started, expired and empty rooms are not listed. Private rooms are still joinable via their link or code; they are not password-protected.
3. **Build a deck.** Every player needs exactly 40 cards, with at most 4 copies of any card. Your saved deck library and player name stay in browser localStorage. The chosen deck and player name are sent to the server for the room/match and kept in memory by default (leave the optional result webhook unset). Other players cannot see your saved deck library. See [privacy and storage](PRIVACY.md).
4. **Host starts the match** once all seats for the selected mode are ready.
5. **Determine the starting side.** Once everyone connects, play the 10-second rock-paper-scissors opening. In 2v2, nominate a representative first. Ties replay; missed choices are filled by the server.
6. **Play in the browser.** In 1v1, players alternate turns; in 2v2, the existing cyclic order is `A1 → B1 → A2 → B2`, starting with the winning team’s first seat. A team loses when both its players are eliminated. Each turn has a 60-second server-controlled clock.

Rooms are in-memory. Unstarted rooms expire after six hours; closing a tab does not immediately release your seat. Use Leave room before closing the lobby. Restarting the server clears open rooms and invite links. Even a stable signing secret does not preserve rooms or matches across a restart.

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
| `sim/api/lobby.go` | In-memory rooms, usernames, deck validation |
| `sim/api/handler_lobby.go` | Room HTTP endpoints and signed match tokens |
| `sim/api/static.go` | Embedded production web app |
| `web/` | Production React app: home, room lobby, deck builder, game shell |
| `packages/duel-interface/` | Shared duel table component (`Duel`, `useDuel`, actions, chat) |
| `.dev/` | Development harness that auto-creates a 4-player match and switches seats with keys `1`–`5` |
| `scripts/` | Build, run, share, and development launchers |
| `sim/tests/` | Engine, card, and 2v2 scenario tests |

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
| `GET /api/cards` | public |
| `GET /api/health` | public |
| `POST /api/rooms` | public: `{ username, avatar?, deck?, mode?, public?, turnTimer?, allowSpectators?, spectatorRevealHands? }` |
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

Room tokens and match tokens are signed with `secret`. Decks are validated on the server and are not exposed in public room responses.

---

## Known limitations

- Rooms are in-memory; there is no database or account system.
- A room link is the only access control. Anyone with the link can take an open seat or spectator slot (when enabled).
- Disconnected players share a cumulative 120-second reconnect grace bank per match; exceeding it forfeits (1v1) or eliminates that player (2v2).
- The 2v2 format is a house-rule variant, not an official Duel Masters format.
- The full card catalog has not been audited for every team-targeting interaction.
- The Go binary does not persist replays or match history.
- Cloudflare quick tunnels are public and change on every restart.
- `go test -race` requires a C compiler (MSVC/MinGW or WSL).

## Contributing

Read `AGENTS.md` and `CONTRIBUTING.md` before changing card behavior. Card work has strict rules for events, zones, prompts, cleanup, and tests.
