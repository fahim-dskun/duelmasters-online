# Duel Masters V2.0

**Start here:** [Deployment guide](docs/DEPLOYMENT.md) · [FAQ](FAQ.md) · [Verification report](docs/VERIFICATION.md) · [Asset permissions](docs/ASSETS.md)

This is a source-only deployment candidate, not a verified live service. Run the GitHub checks and review asset permissions before public distribution.

**Arena update (V1.1):** See [ARENA-UPDATE.md](docs/history/ARENA-UPDATE.md) for the new battle UI, effect details, validation and Windows launch steps. Double-click `PLAY.cmd` or `SHARE.cmd` to build on first launch.

A multiplayer browser simulator for the [Duel Masters Trading Card Game](<https://duelmasters.fandom.com/wiki/Duel_Masters_(Card_Game)>), with a cooperative **2v2 Team Combat** mode.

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

Create a room, copy the invite link, and send it to three friends. They do not need an account or any software.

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

1. **Create a room** on the home page. You become the host.
2. **Share the invite link.** Each friend opens it and takes an open seat.
3. **Build a deck.** Every player needs exactly 40 cards, with at most 4 copies of any card. Decks are stored on the server and are never shown to other players.
4. **Host starts the match** once all seats for the selected mode are ready.
5. **Play in the browser.** Teams alternate turns `A1 → B1 → A2 → B2`. The first player to lose ends the match for their whole team.

Rooms are in-memory. Restarting the server clears open rooms and invite links. Even a stable signing secret does not preserve rooms or matches across a restart.

### 2v2 rules used by this build

- Four seats: Team A seat 1/2 and Team B seat 1/2.
- Every player has their own deck, hand, mana, shields, creatures, and graveyard.
- You may attack either enemy player or either enemy's creatures.
- The attacked player chooses whether to block first; their teammate gets a second chance.
- Losing by damage, deck-out, or forfeit loses the match for the whole team.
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
| `POST /api/rooms` | public: `{ username, deck? }` |
| `GET /api/rooms/{id}` | public; optional room token reveals your own seat/deck |
| `POST /api/rooms/{id}/join` | public: `{ username, deck? }` |
| `PUT /api/rooms/{id}/deck` | room token |
| `DELETE /api/rooms/{id}/seat` | room token |
| `POST /api/rooms/{id}/start` | host room token |
| `POST /api/rooms/{id}/token` | room token → match websocket token |
| `POST /api/rooms/{id}/spectate` | public spectator token |
| `POST /api/match` | server secret (`Authorization: Bearer …`) |
| `GET /api/matches` | server secret |
| `GET /ws/{matchId}?duelToken=…` | signed match token |

Room tokens and match tokens are signed with `secret`. Decks are validated on the server and are not exposed in public room responses.

---

## Known limitations

- Rooms are in-memory; there is no database or account system.
- A room link is the only access control. Anyone with the link can take an open seat.
- There is no reconnect grace timer for an abandoned seat.
- The 2v2 format is a house-rule variant, not an official Duel Masters format.
- The full card catalog has not been audited for every team-targeting interaction.
- The Go binary does not persist replays or match history.
- Cloudflare quick tunnels are public and change on every restart.
- `go test -race` requires a C compiler (MSVC/MinGW or WSL).

## Contributing

Read `AGENTS.md` and `CONTRIBUTING.md` before changing card behavior. Card work has strict rules for events, zones, prompts, cleanup, and tests.
