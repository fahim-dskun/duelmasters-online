# V1.0 BETA (`1.0.0-beta.1`) verification — current local checks

> [!NOTE]
> Local Windows verification reflects observed runs prior to Linux GitHub Actions execution. See [TESTING.md](TESTING.md) for load metrics and CI details.

| Check | Result |
|---|---|
| Shared interface (`packages/duel-interface`) `tsc` build | PASS |
| Production web app (`web`) `tsc -b && vite build` | PASS (63 modules; 140.76 kB JS / 23.00 kB CSS gzip) |
| Node validation unit tests (`node --test validation/*.test.mjs`) | PASS — 18/18 (`battle-effects`, `card-images`, `deck-code`, `storage` incl. history cap/stats/tutorial) |
| Go packages (`go test ./... -count=1`) | PASS — `api` (1.115s), `db` (0.111s), `game/bot` (12.769s; 100 1v1 + 10 2v2 sims), `game/decks` (0.129s), `game/match` (0.255s), `tests` (0.918s w/ load test), `tests/cards` (13.646s), `tests/fx` (0.483s) |
| Single executable build (`scripts/build.ps1 -SkipTests`) | PASS — built `dist/duel-masters.exe` with embedded `web/dist` |
| Hosted Windows smoke (`node validation/hosted-smoke.mjs` vs `duel-masters.exe`) | PASS — `/api/health` (`1.0.0-beta.1`), `/api/decks/templates` (`11` decks), `DM1:` codec, `/api/tutorial/start` + live WS (`isTutorial`), 1v1 & 2v2 WebSockets/RPS/turn clocks |
| GitHub Actions Linux CI (Run `47576930449`, commit `a56b229`) | PASS in 5m57s — `postgres:16-alpine` (`TEST_DATABASE_URL`), `go test -race ./...`, `.dev` Vite build, Playwright (`arena-browser-smoke.py` + `lobby-browser-smoke.py`), Docker build & `hosted-smoke.mjs`, Windows `duel-masters.exe` artifact |

---

# V2.8 verification — historical snapshot

| Check | Result |
|---|---|
| Shared interface (`packages/duel-interface`) `tsc` build | PASS |
| Production web app (`web`) `tsc -b && vite build` | PASS (56 modules transformed) |
| Node validation unit tests (`node --test validation/*.test.mjs`) | PASS — 13/13 (including `card_select`, `card_deselect`, `card_preview` audio cues & `dm.avatar.v1` storage) |
| Full Go binary build (`go build ./cmd/duel-masters`) | PASS |
| Go static analysis (`go vet ./...`) | PASS |
| Full Go test suite (`go test ./... -count=1`) | PASS — `api` (0.139s), `game/match` (0.244s), `tests` (0.216s), `tests/cards` (13.652s), `tests/fx` (0.489s) |
| Go race detector (`go test -race`) | BLOCKED locally — no `gcc`/CGO compiler installed on Windows host (runs in Linux CI) |
| `.dev` Vite build | BLOCKED locally — `.dev/node_modules` not preinstalled in clean source tree |
| Playwright Chromium & live Docker hosted smoke (`hosted-smoke.mjs`, `lobby-browser-smoke.py`, `arena-browser-smoke.py`) | NOT RUN locally — `python`/Playwright/Docker unavailable in this Windows shell (updated for V2.8; run in CI/Docker) |

> **Note on recurring GitHub Actions `-race` failures after large updates:** GitHub Actions runs `go test -race ./...` on Linux (`CGO_ENABLED=1` with `gcc`), whereas local Windows builds without `gcc` skip `-race`. Whenever `BroadcastState`, `HandleFx`, `Denormalized`, or scenario helpers are touched:
> 1. `Match.BroadcastState()` must precompute all `Denormalized()` / `GetPower()` / `HandleFx()` snapshots (for both players and spectators) *before* sending any `state_update` on any socket, so woken test goroutines cannot race with ongoing spectator/opponent state reads.
> 2. `GetPowerEvent` handlers must never mutate state or persistent effects.
> 3. Scenario helpers that return early on `"warn"` (such as rejected actions) must wait for `WaitForEventLoop()` before tests mutate `Player` state directly.

---

# V2.5 verification — current source update

| Check | Result |
|---|---|
| Shared interface TypeScript | PASS |
| Web TypeScript | PASS |
| Standalone Go opening-rule tests | PASS — 3 tests covering 9 move outcomes, nominations, authorization and deadlines |
| Node regression tests | PASS — 12/12, including the added RPS sound case |
| Offline test-only frontend and arena fixture bundles | PASS |
| Chromium simulated-WebSocket browser fixture | PASS — 79 assertions at 1440×900, 390×844, 320×568 and 844×390; opening controls, clock and prior effects |
| Production Vite build | BLOCKED — Linux Rollup native dependency missing |
| Full Go compilation, tests, vet and race check | BLOCKED — required modules not cached; Go proxy DNS/network unavailable |
| Real server multiplayer / full timeout effects / Windows EXE | NOT RUN — verify on a clean build or CI |

The existing CI workflow now includes an expanded hosted WebSocket smoke test. The new full-package turn-clock tests have not run here. No live deployment was made. Rebuild both the frontend and server before testing. The 60-second timeout defaults are a gameplay policy, not a guarantee that every card interaction has been exhaustively tested. See [V2.5 rules and checks](V2.5.md).

---

# V2.01 verification — current update

| Check | Result |
|---|---|
| Shared interface TypeScript compile | PASS |
| Production web TypeScript compile | PASS |
| Node tests (battle effects, image configuration, browser-storage unit fixture) | PASS — 12/12 |
| Offline test-only frontend bundling | PASS — used existing compiled CSS plus new directory CSS |
| Real Chromium public-room and storage fixture | BLOCKED — browser navigation denied by environment; added to CI |
| Production Vite build | BLOCKED — supplied Windows dependencies lack Linux Rollup native module |
| Go API tests, full suite, vet, race and executable | BLOCKED — missing dependencies and Go module proxy DNS/network failures |
| Hosted WebSocket, Windows EXE, actual 1v1/2v2 game | NOT RUN — requires clean build/host |

No live deployment was made. Storage verification is code review plus unit fixtures, not a completed live multi-browser test. `validation/lobby-browser-smoke.py` and `sim/api/public_rooms_test.go` are new regression tests; `validation/hosted-smoke.mjs` now also checks directory privacy, capacity, and favicon serving. Run GitHub Actions before publication. The normal release must use Vite and Go, not the offline test-only bundler. The archive intentionally excludes stale executable and generated web bundles; rebuild both together.

---

## Earlier V2.0 verification (historical, not evidence that V2.01 passed)

# Verification report — deployment candidate

Tested in the preparation environment on the cleaned source with Node 22.16 and Go 1.23.2. Source-only bundle; no production deployment or publication was performed.

| Check | Result |
|---|---|
| Shared interface TypeScript build | PASS |
| Web TypeScript compile | PASS |
| Dev harness TypeScript compile | PASS |
| Battle-effects and image configuration | PASS — 10 Node tests |
| Origin middleware unit cases (standard library only) | PASS — 9 cases |
| Isolated browser fixture (1440x900, 390x844, 320x568, 844x390) | PASS — 55 assertions |
| Clean npm install and production Vite build | BLOCKED — registry access unavailable; supplied Windows dependencies lack Linux native Rollup package |
| Full Go build/test/vet/race | BLOCKED — required modules cannot be downloaded (DNS/network access) |
| Docker build and hosted WebSockets | NOT RUN — Docker unavailable and dependencies missing |
| Windows build and launch | NOT RUN — no Windows runtime; CI is configured to cross-compile |
| Real 1v1/2v2, phone hardware, latency, capacity, full game completion | PENDING — run on the actual host |

The browser smoke uses a newly bundled source fixture with simulated sockets and the supplied unchanged compiled stylesheet; it is not a real network or production Vite build test. It exercises rendering, selection, commands, audio toggle, summon/spell/death cues, chat and enemy selection. The full Go baseline also failed at dependency download, before compiling tests; no conclusion about Go test correctness can be drawn. The origin tests were run independently with `GO111MODULE=off go test sim/api/middleware_cors.go sim/api/middleware_cors_test.go`.

The new GitHub workflow has not run remotely yet. It is intended to perform clean Node installs, Vite builds, Go suite and race checks, browser fixtures, a Docker build, live local container WebSocket smoke in both modes and Windows cross-compilation. The hosted smoke checks match start and state updates, not every card or a complete match. Follow the first-live checklist in DEPLOYMENT.md. A passing CI run, a working live service and rights clearance are release gates. A public deployment is not a security or IP audit.
