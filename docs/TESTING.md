# Testing, Verification & Performance Benchmarks (`V3.0 BETA`)

## 1. Automated Test Suites

| Suite | Command | What It Verifies |
|---|---|---|
| Go Unit, Integration, Engine & Card Tests | `cd sim && go test ./... -count=1` | Card sets (`tests/cards`), FX (`tests/fx`), engine invariants (`tests/action_channel_test.go`, `match`), DB layer (`db`), 11 pre-made decks & `DM1:` codec (`game/decks`), auth/accounts/bots/moderation/history/tutorial APIs (`api`) |
| Go Bot Simulation Harness | `cd sim && go test ./game/bot -v -count=1` | Hidden-info `BotMatchView` isolation, multiciv mana solver, **100 seeded 1v1 matches + 10 seeded 2v2 matches** across all 11 pre-made decks (zero stalls/panics) |
| Go Load & Footprint Test | `cd sim && go test ./tests -run TestLoadAndResourceFootprint -v` | Gzip compression ratio, concurrent `/api/rooms` burst, heap & goroutine footprint of 8 concurrent bot matches |
| PostgreSQL Migration & Store Tests | `TEST_DATABASE_URL=... go test ./db ./api -count=1` | Runs cleanly in Linux CI against `postgres:16-alpine` service container |
| Go Race Detector | `cd sim && go test -race ./... -count=1 -timeout 300s` | Concurrency safety across WebSockets, match loop, lobbies, and bot workers (runs in Linux CI) |
| TypeScript & Frontend Build | `npm run build --prefix packages/duel-interface && npm run build --prefix web` | Strict `tsc -b` + Vite production bundle |
| Node Validation Tests | `node --test validation/*.test.mjs` | 18 unit tests: Web Audio synthesis & V3 volume/cues, `DM1:` codec & validation, card image base resolution, guest localStorage history cap/stats/tutorial isolation |
| Playwright Browser Smoke | `python validation/arena-browser-smoke.py && python validation/lobby-browser-smoke.py` | Responsive (`1440x900`, `390x844`, `320x568`) UI checks, V3 footer links/text, Play vs Bot & Tutorial controls, zero horizontal overflow |
| Live Container E2E Smoke | `node validation/hosted-smoke.mjs` | Docker image boot, `/api/health` (`3.0.0-beta.1`), `/api/decks/templates` (11 decks), `/api/decks/code/*`, `/api/tutorial/start`, 1v1 & 2v2 WebSockets, RPS, turn clocks |

## 2. Measured Resource & Load Results (`TestLoadAndResourceFootprint`)

Observed on Windows (`go test ./tests -run TestLoadAndResourceFootprint -v -count=1`):

- **`GET /api/cards` (gzip vs raw JSON)**: `334,537 B` raw -> `72,609 B` gzipped (**78.3% bandwidth reduction**, `7.40 ms` local roundtrip)
- **`GET /api/decks/templates` (gzip vs raw JSON)**: `38,496 B` raw -> `8,621 B` gzipped (**77.6% bandwidth reduction**, `1.56 ms` local roundtrip)
- **Concurrent `/api/rooms` Burst (40 parallel requests)**: `9.29 ms` total, 0 errors
- **8 Concurrent 1v1 Bot Matches Started in Memory**:
  - `heapDelta`: **`3.54 MB`** (~`0.44 MB` per active bot match)
  - `peakHeap`: **`7.66 MB`** (well inside Render Free Tier's `512 MB` RAM limit with `GOMEMLIMIT=384MiB`)
  - `goroutines`: `9` baseline -> `25` peak (`2` extra goroutines per started match loop + bot controller)

## 3. Running Locally (Windows)

```powershell
# Frontend packages & validation tests
npm run build --prefix packages/duel-interface
npm run build --prefix web
node --test validation/*.test.mjs

# Go suite + embedded EXE build
powershell -ExecutionPolicy Bypass -File scripts/build.ps1
```
