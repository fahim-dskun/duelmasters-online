# Duel Masters — 2v2 conversion report

## Purpose and scope

This work continues the 2026-11-30 OpenCode/Qwen conversion in the supplied ZIP. The screenshot described the prior work as approximately 35–40% complete. Review of the ZIP confirmed that the new team structure and four-person duel history were only partially implemented, with large parts of the runtime, API and interface still hardwired to `Player1`/`Player2`.

The base project was already a sizable 1v1 simulator. Percentages below **refer to delivering a complete 2v2 adaptation**, not the percent of all Duel Masters cards already implemented in the original game.

### Engineering completion estimate

- **As received:** approximately **30–35% of the 2v2 conversion**. The data model had started migrating, but the four-client match could not be created/played through the existing API and interface. There were also unresolved references to removed player fields.
- **This revision:** approximately **65% of a production-ready parallel-lane 2v2 release**, based on code coverage and added tests. The source is syntactically validated but has **not** passed a Go compile, a React production build, a race test or a live browser integration test here. This is an engineering estimate, not a measured test pass rate.
- **Full cooperative 2v2 rules with cross-lane targeting, shared team blocking or all card texts adjudicated for teams:** substantially less complete. Those are *not* promised by this version.

## Implemented parallel-lane rules

This is an explicit *parallel-lane 2v2 variant*, not an officially standardized Duel Masters format:

1. Four users occupy fixed seats: **Team A seat 1 (A1), Team A seat 2 (A2), Team B seat 1 (B1), Team B seat 2 (B2)**. Seats have their own 40-card decks, shield zones, hands, mana and battle zones.
2. Turns alternate **A1 → B1 → A2 → B2 → A1**. A configured `startingPlayerId` may rotate that order to start from any seat. The very first turn omits its draw, as in the legacy game.
3. A1 attacks B1; A2 attacks B2, and vice versa. Single-opponent card effects target that **paired opponent**. Cards on all four seats participate in match-wide effect dispatch, so every affected global card must still be reviewed for complete 2v2 rules fidelity.
4. **The first player to lose by normal attack, deck-out or resignation causes their team to lose the match.** The winner's team is included in the result event and webhook. Teammates do **not** currently share shields, mana, cards, blocking, or player targeting.
5. Opponents and teammates receive hand **counts**, never the actual contents of someone else's hidden hand. Spectators see no private hands.

## Source changes

- `sim/game/match/match.go`: seat-based participant lookup, pairing, team-aware winner attribution, 4-way card effect dispatch, turn rotation, startup, four-recipient snapshots, spectator redaction, join/reconnect/disconnect logic, per-seat lobby flow.
- `sim/game/match/matchsystem.go`: `SeatConfig`, four-seat `NewTeamMatch`, team and seat metadata in match summaries; preserves the old `NewMatch` route for 1v1 consumers.
- `sim/api/handler_create_match.go`: authenticated 4-seat creation through `players`; validates exactly four distinct identities, 40 cards per deck, at most four copies and registered card IDs. The original host/guest request remains supported.
- `sim/server/messages.go`, `packages/duel-interface/types.ts`: team index, active seat and username, public teammate/other-opponent states, winning team.
- `sim/game/match/result_webhook.go`: emits all four participants with team/seat metadata and team winner; replaces obsolete host/guest-only builder.
- `sim/game/fx/*`, `sim/game/cards/dm01/*`, `sim/game/cards/dm03/*`, `sim/game/cards/dm06/*`, `sim/game/cards/dm08/*`, `sim/game/cards/dm10/*`, `sim/game/cards/dm12/*`: removed hardcoded player references from selected card effects; migrated global “all creatures” / “each player” helpers and Wave Striker counts to all four seats; corrected disconnect-safe username lookups.
- `sim/game/match/eventloop.go`: bounded event queue that does not silently delete valid sequential gameplay events. Reconnection stays independent of prompts blocked in the gameplay loop.
- `packages/duel-interface/Duel.tsx`: team arena status strip with four duelists, public battle-zone thumbnails, shield/mana/hand counts and active-turn status; existing paired opponent table remains interactive.
- `.dev/src/App.tsx`: five live development connections (four players and one spectator), distinct deck generation, five switchable perspectives (keyboard shortcuts `1`–`5`), longer local development token expiry.
- Updated package manifests/locks for the corrected local package reference and React 19 compatibility.

## Test and verification matrix

| Check | Status |
|---|---|
| All 751 Go files parse with Go AST parser | **Passed** |
| All 16 `.ts`/`.tsx`/`.js` files parse with TypeScript parser | **Passed** |
| Strict JSON parse | Valid on ordinary JSON files; existing `tsconfig` and VS Code settings contain intentional JSON comments (JSONC) |
| Go unit/integration/race tests | **Not run**: `go test ./...` could not fetch missing dependencies because outbound DNS/network access is blocked in this environment |
| Browser/Vite production build | **Not run**: npm packages were not installed, and `npm ci --offline` reported `ENOTCACHED` |
| Full four-browser gameplay | **Not verified** |
| Exhaustive 700+ card interaction review for 2v2 | **Not verified** |

Added/updated tests cover turn rotation, seat/pair ownership, public-hand redaction, four-seat records, four-player effect traversal, burst-event preservation, four-seat API acceptance and invalid-request rejection, a full four-socket join/deal path, and legacy 1v1 effect/disposal compatibility. These tests are included for execution in an environment that can install dependencies.

### Additional validation notes

A syntax audit confirms that source code parses; the test suite has *not* actually run in this environment. Network access to Go modules and npm packages was unavailable. Newly added tests are intended to catch regressions once installed dependencies make compilation possible. Changes to global effects apply to the whole four-player match, while targeted “opponent” effects use the paired lane.

## Remaining blockers / priority order

1. **Run actual Go and browser tests with dependencies installed**, then repair any type-checking, test expectation, runtime and race issues observed. Code parse validation does not substitute for compilation.
2. **Run four separate real browser sessions through an entire match**, including shield triggers and a creature battle in each lane, a direct-win end, resignation and deck-out; verify all five sessions receive correct state and result messages.
3. **Stress-test reconnect/disconnect while card-choice actions are pending**; run `go test -race ./...` with the race detector.
4. **Audit the individual card text/targeting semantics for cross-lane/global effects**. Several helpers were written for a two-player world and must be deliberately tested against the chosen 2v2 variant.
5. **Decide whether to extend this variant into fully cooperative 2v2** (attacking either enemy, allied blockers, team-wide targeting, and potentially team shields). This is a rules design project as well as an engine refactor and should not be silently improvised.
6. **Production deployment**: replace local dev JWT issuing and demo identities with a trusted account/invitation/lobby backend, protect secrets, add matchmaking and diagnostics, and use WSS/HTTPS.

## Local development runbook

Prerequisites: **Go 1.22+**, **Node.js 18+**, working access to the Go module proxy and npm registry, and a modern browser.

**Terminal 1 (simulator)**:

```bash
cd sim
cp .env.default .env
# .env is FOR LOCAL DEVELOPMENT ONLY; replace its secret for any real deployment.
go mod download
go test ./...
go run cmd/duel-masters/main.go
```

**Terminal 2 (UI package, once after clone)**:

```bash
cd packages/duel-interface
npm ci
npm run build
```

**Terminal 3 (test interface)**:

```bash
cd .dev
npm ci
npm run dev
```

Visit **http://localhost:5173/**. The development screen requests a four-player match, opens all four player WebSockets and one spectator connection, and allows switching views with the sidebar or keys `1`–`5`. It uses the **LOCAL DEVELOPMENT ONLY** `.env.default` secret. Do not expose this development app to the public Internet.

### Four-player API request shape

The authenticated `POST /api/match` supports an additional payload:

```json
{
  "name": "Team duel",
  "formatId": "team-parallel-2v2",
  "formatName": "Parallel Lanes 2v2",
  "visibility": "private",
  "startingPlayerId": "user-a1",
  "players": [
    {"userId": "user-a1", "username": "A1", "deck": ["... 40 registered card IDs ..."]},
    {"userId": "user-a2", "username": "A2", "deck": ["... 40 registered card IDs ..."]},
    {"userId": "user-b1", "username": "B1", "deck": ["... 40 registered card IDs ..."]},
    {"userId": "user-b2", "username": "B2", "deck": ["... 40 registered card IDs ..."]}
  ]
}
```

Deck arrays in this **illustrative shape** are placeholders; the actual API requires 40 real registered card UUID strings in each array. Never send API server credentials or production-signing secrets to a client. A real lobby server should create the match and issue each player an appropriately signed token.
