# Duel Masters — Cooperative 2v2 development handoff

**Revision 2 · Team Combat 2v2**  
**Date:** November 30, 2026 (December 1 UTC)  
**Baseline:** `duel-masters-2v2-improved.zip` (revision 1), based on the supplied `duel-masters-main.zip` and OpenCode/Qwen session.

## 1. Executive summary

The original repository was an established 1v1 Duel Masters simulator with a Go rules engine, browser interface and hundreds of card implementations. The initial 2v2 migration had an incomplete four-seat data model and could not run a complete 2v2 game. Revision 1 migrated the match/API/state/development client to four seats but intentionally restricted combat to paired opponents. Revision 2 removes that restriction and implements cooperative combat across the defending team.

The requested combat mechanics are implemented in both the rules engine and the UI:

- Any active player may declare an attack on either opposing player or an eligible creature belonging to either opposing player.
- Either defending teammate may block either kind of attack using their own eligible blocker. The attacked player has the first optional opportunity; their teammate has the second.
- The target's own shields and hand are used for shield selection, damage and shield triggers. Blockers fight and move to their actual owners' zones.
- The existing turn order, private zones, team-wide outcome, four-seat development client and 1v1 compatibility path are preserved.

### Completion estimates

| Stage | Engineering estimate | Explanation |
|---|---:|---|
| Initial OpenCode archive | 30–35% | Four-seat structures had been started, but key engine, API and UI pathways were incomplete. Screenshot estimate was 35–40%. |
| Revision 1 | ~65% | Estimate for the narrower parallel-lane adaptation; source syntax checked, builds and runtime not yet tested. |
| Revision 2 | ~75–80% | Estimate for a production-ready cooperative 2v2 adaptation, with core combat implemented and focused offline integration tests passing. Full build, browser, comprehensive card-rule and reliability validation remain. |

These are qualitative engineering estimates, not measured percentages of game functionality or test pass rates. Revision 1 and revision 2 have different ruleset scopes. The new combat work has stronger evidence than syntax checks alone, but the current archive is still a development release, not a production-certified game.

## 2. Rules implemented

This project uses an explicit house-rule variant; the decisions below are not claims about an official standardized 2v2 Duel Masters format.

### Seats and turns

| Seat ID (protocol) | Team | Default paired enemy | Other enemy |
|---:|---|---:|---:|
| 1 / A1 | A | 3 | 4 |
| 2 / A2 | A | 4 | 3 |
| 3 / B1 | B | 1 | 2 |
| 4 / B2 | B | 2 | 1 |

Turns alternate A1 → B1 → A2 → B2, rotating from the configured starting player. The first turn skips its draw. Each player owns their own 40-card deck, five starting shields, five starting hand cards, mana, battlefield, and graveyard. There are no pooled resources or shared hand visibility. The first player to lose by direct attack, deck-out or resignation causes their entire team to lose. This victory condition was retained from revision 1.

### Attack and defense sequence

1. Validate that the match is started, it is the acting player's turn, the attacker belongs to them, and it is in the battle zone. Reject tapped and summoning-sick creatures unless the appropriate card ability permits the action.
2. Choose either enemy. The server validates the seat ID, rejecting friendly, own-seat and invalid targets. If no seat is supplied, team mode displays a cancellable enemy chooser; 1v1 continues directly.
3. Declare an attack on the chosen enemy or select an eligible creature on their board. Existing card conditions, special attack permissions, mandatory-target effects and cancellation remain relevant. Validate the final candidate list for ownership and zone.
4. Resolve attack-confirmed effects, then collect both enemy players' eligible blockers. An attacking teammate's blocker is never an eligible defender.
5. Offer the attacked player an optional choice of their own blockers. If they have no eligible blocker or pass, offer the other defending teammate their own choices. One block ends the defense window; no double-blocking is introduced. Existing forced-block effects still resolve before optional block choices.
6. Tap the actual blocking creature and resolve battle against that creature, leaving the original target protected. If both defenders pass, resolve the original creature battle or break the selected enemy's shields. An unblocked attack on a shieldless enemy ends the match for their team.
7. Shield triggers go only to the owner of the broken shields. If a global effect exposes triggers from several players, prompts are grouped privately by owner; one owner declining does not cancel another owner's triggers.

Stealth is evaluated against each prospective blocker's owner's mana zone. This was a deliberate house-rule choice for shared blocking. The normal can't-be-blocked condition excludes both defenders. Existing conditional blocker filters still run before block selection. The general mandatory-target list allows eligible taunt targets on either defending board; the selected enemy must own one of the required targets. Complex conflicts between independent mandatory-target effects have not been exhaustively adjudicated.

### Legacy card-effect compatibility

`Match.PairedOpponent()` preserves the stable seat pairing for noncombat effects, state layout and win attribution. `Match.Opponents()` and `Match.AreOpponents()` provide explicit team-aware APIs. During an attack, an immutable combat-pair scope is published; the legacy `Opponent()` helper resolves the active attacker's selected defender and either defending teammate's actual attacker. It reverts automatically when the attack ends or unwinds. This allows the existing attack-triggered effects, shield selection, conditional target filtering, and shield-trigger responses to reuse the existing card library without a wholesale rewrite.

**Important limitation:** single-opponent noncombat spells still default to the paired opponent, and the complete card catalog has not been adjudicated for team-wide targeting or persistent effects. The combat scope is a compatibility bridge rather than a claim that all 700+ individual card interactions are correct under 2v2 rules. The next card-audit milestone should make each affected card's target policy explicit, especially persistent effects that use `Opponent()` across multiple events.

## 3. Current code changes (revision 2)

| File | What changed |
|---|---|
| `sim/game/match/combat.go` | New opponent/team helpers, stable pairing, scoped combat context, server-side enemy chooser, defending-player priority, disconnect-safe prompt sender. |
| `sim/game/match/match.go` | Unified attack entry point; optional `targetSeat` handling; own-card validation; attack phase/turn guards; stable paired state serialization; shield-break validation and owner-grouped trigger processing; guarded prompt delivery; removed stale unused import. |
| `sim/game/match/events.go` | Explicit defender on attack declarations and required-target collection for team taunts. |
| `sim/game/match/card.go` | Added `StealthActiveAgainst` for per-blocker-owner stealth evaluation. |
| `sim/game/match/player.go` | Per-seat synchronized prompt lifecycle, bounded response buffer, monotonic prompt IDs, stale/unsolicited response rejection, safe action-channel disposal, stable deck-out winner attribution. |
| `sim/game/fx/creature.go` | Replaced duplicated 1v1 block branches with shared defense resolution; validates final target list and selected shields; names target in prompts; handles own-zone battles, one block and cancellation. |
| `sim/game/fx/blocker.go` | Enemy-team eligibility, owner-specific legality recheck, forced-block direct-attack classification (including zero shields). |
| `sim/game/fx/cant_attack.go` | Target-dependent no-shield attack restrictions in team mode; source-scoped removal for the legacy condition. |
| `sim/game/fx/force_attack.go` | Considers eligible creature targets on both enemy boards for must-attack effects. |
| `sim/game/cards/dm06/mystery_totem.go` | Forbidding Totem registers team-wide required targets rather than inserting the wrong player's creatures. |
| `sim/game/cards/dm10/giant.go` | Bodacious Giant recognizes the actual enemy on turn; cannot be bypassed simply by targeting another enemy's board. |
| `sim/game/cards/dm11/miraculous.go` | Civilization-specific direct-attack protection applies to the actual protected player rather than both teammates. |
| `sim/server/messages.go` | Optional prompt IDs on card, multipart and non-dismissible preview actions. |
| `packages/duel-interface/useDuel.ts` | Optional attack target seat, echoed action prompt ID, preview prompt ID propagation. |
| `packages/duel-interface/types.ts` | Client action protocol extended to support prompt ID. |
| `packages/duel-interface/Duel.tsx` | Four-player Team Combat label, switchable enemy board, enemy-specific drag attacks, server chooser through Attack/Battle buttons, all four public shield maps in prompts, team-specific forfeit/disconnect language. |
| `packages/duel-interface/Chat.tsx` | Recognizes server action messages from seats 3 and 4 as system messages. |
| `.dev/src/App.tsx` | Updated local creation format metadata to `team-combat-2v2` / `Team Combat 2v2`. |
| `sim/game/match/team_match_test.go` | Added team scope/defense order and stale/unsolicited action tests. |
| `sim/tests/fx/team_combat_test.go` | Nine new focused integration scenarios using four mock connections and synthetic test cards. |
| `README.md` | Current rules, interface controls, corrected Vite 7 Node.js prerequisite and verification caveats. |

No external infrastructure substitutes are shipped in the release. The actual Go module declarations and npm lockfiles remain those from revision 1.

## 4. Progress carried forward from revision 1

The following work remains part of this archive. See `2V2_PROGRESS_REPORT_V1.md` for the unmodified historical handoff, whose parallel-lane limitations are superseded by revision 2 where noted.

- Four-seat match registration, seat configurations, alternating team turn order, participant lookup, four-client joining/rejoining, spectator views, four-player state distribution and private hand redaction.
- Authenticated match creation API supporting four distinct user IDs and 40 registered cards per deck, with at most four copies of a card; legacy host/guest creation supported.
- Four-player effect dispatch, migrated selected global effects, team-aware match result and webhook records.
- Bounded sequential event queue, reconnect during pending action, compatibility with existing 1v1 scenarios.
- Four-seat public arena overview, active player status, development app with four player views plus spectator, corrected package configuration.
- Prior tests for turn rotation, seat mapping, private hand state, team results, four-seat join/deal, effect traversal, API validation and queue preservation.

## 5. Validation and revision results

### Dependency-backed validation

| Check | Result |
|---|---|
| Go syntax parse using Go 1.23.2 | PASS: 753 Go files, 0 parse errors |
| TypeScript/JS parse using installed TypeScript compiler API | PASS: 16 files, 0 parse errors |
| `go test ./...` with real declared dependencies | BLOCKED before compilation: Go module proxy DNS/network failure; missing module cache |
| `npm ci --offline` | BLOCKED: required TypeScript npm archive not cached (ENOTCACHED) |
| Full dependency-backed Go build, API tests and `go test -race ./...` | NOT VERIFIED |
| React TypeScript type-check / Vite production build | NOT VERIFIED |
| Actual WebSocket network transport, four physical browser sessions, visual QA | NOT VERIFIED |

### Isolated Go validation (stronger than syntax-only, not a replacement for the full build)

An isolated copy of the simulator was compiled with temporary, minimal stand-ins for logging, short ID/UUID generation, and the WebSocket ping-message constant. The AWS-dependent mail integration file was omitted from that **temporary copy only**. Go networking and actual external library integration were not exercised. The production source archive retains its original dependency declarations and mail implementation. The game packages, match engine, card definitions, mock connection and focused combat test code were the actual revised source.

The isolated compile exposed a stale `math/rand` import in `match.go`; it was removed, after which all match, effect and card-set packages compiled. The `game/match` test suite passed, including a race-enabled run. All nine combat scenarios passed five repeated runs under the race detector (45 scenario executions). The mock connection tests exercise server message parsing/selection and game-state transitions, not physical browser clients or genuine sockets.

| New regression scenario | Isolated result |
|---|---|
| Cross-lane shield attack, attacked player passes, teammate rescues | PASS |
| Cross-lane creature target and teammate passes | PASS |
| Friendly target rejection and enemy chooser cancellation | PASS |
| Cross-lane shield trigger goes to correct owner | PASS |
| Friendly and tapped blockers excluded; unblocked damage hits chosen enemy | PASS |
| Unblockable direct attack produces team victory | PASS |
| Teammate can block for a creature belonging to their partner | PASS |
| Multi-shield attack rejects a shield ID from the wrong opponent | PASS |
| Shieldless enemy can be rescued through parsed WebSocket attack message | PASS |
| Team membership, combat-scope restoration, defender priority | PASS in match suite |
| Stale and unsolicited prompt responses rejected | PASS in match suite |

The successful isolated logs are included in `validation/`. They document the narrower validation environment and do not imply that the real module build, all legacy card tests or browser build passed.

## 6. Run and continue locally

**Prerequisites:** Go 1.22+ (Go 1.23 or newer is recommended), Node.js 22.12+ (or Node 20.19+ for Vite 7), npm, browser, and Internet access for dependencies. Use the provided `.env.default` secret only for the local development harness. Do not expose the development app or its JWT-signing secret publicly.

### Windows PowerShell / terminal 1: simulator

```powershell
cd sim
Copy-Item .env.default .env   # Only if you do not already have a local .env
# Review the local environment configuration before running.
go mod download
go build ./cmd/duel-masters
go vet ./...
go test ./... -count=1 -timeout 120s
go test -race ./... -count=1 -timeout 300s
go run cmd/duel-masters/main.go
```

To run the new combat tests first:

```powershell
cd sim
go test ./tests/fx -run '^TestTeam' -count=1 -v
go test -race ./tests/fx -run '^TestTeam' -count=5 -v
go test ./game/match -count=1 -v
```

### Terminal 2: build interface

From the project root:

```powershell
cd packages/duel-interface
npm ci
npm run build
```

### Terminal 3: local development app

From the project root:

```powershell
cd .dev
npm ci
npm run build
npm run dev
```

Open `http://localhost:5173/`. Create a team duel. The dev harness connects the four duelists and a spectator; switch views using the sidebar or keys **1–5**. Select your creature and use Attack/Battle to choose either enemy. Alternatively, choose the enemy board and drag to its battlefield or shield zone. During defense, switch to the attacked player's perspective, decide whether to block, then switch to their teammate if the first player passes. In actual separate-browser play each user controls only their own seat.

## 7. Protocol reference

The authenticated `POST /api/match` creation request continues to use the four-player `players` array in `[A1,A2,B1,B2]` order. The dev format metadata is now `team-combat-2v2`. The format identifier is metadata, not a new third combat mode. Four-player matches use cooperative combat; two-player matches use their existing single opponent.

Attack declarations:

```json
{"header":"attack_player","virtualId":"ATTACKER_INSTANCE_ID","targetSeat":4}
{"header":"attack_creature","virtualId":"ATTACKER_INSTANCE_ID","targetSeat":4}
```

`targetSeat` is optional; omission or 0 prompts the attacking player to choose in team mode. Creature targeting then prompts for an eligible card on the selected enemy board. IDs 1–4 refer to the seat IDs above, not team indices or display names. `virtualId` refers to a live card instance, not a catalog ID. The old attack message remains compatible in 1v1.

Each action message includes a seat-local `promptId`. Current clients echo it in responses:

```json
{"header":"action","promptId":7,"cards":["SELECTED_INSTANCE_ID"],"cancel":false,"count":0}
```

Pass an optional blocking prompt with `cards: []` and `cancel: true`. Older test/client messages without a prompt ID remain accepted **only while that seat has an open action**; they do not receive the full stale-ID protection. A production client should always send the current prompt ID. API authentication and private token issuance must remain server-side.

## 8. Remaining work, ordered by priority

1. **Run the real dependency-backed build and test commands** above. Fix any Go API-package compile errors, failed legacy card scenarios, React type errors or Vite build issues. This is the immediate release gate. Do not equate the isolated test results with a complete application build.
2. **Four actual browser clients:** play an entire match. Check all four turn transitions, both attack buttons, direct enemy-board drag targeting, player-versus-creature attacks, both defenders' decisions, double/triple breakers, shield triggers, team win, resignation and deck-out. Ensure UI prompt visibility, chat, spectators and shield privacy match server state.
3. **Reconnect/disconnect and stalled prompts:** test reconnect while the first or second defender has a pending block. The new prompt mutex and replay IDs improve response handling, but existing socket-reference/state-broadcast concurrency and the disconnect UI have not been comprehensively stress-tested. There is no new disconnect grace-period/forfeit timer in this revision; an abandoned seat can still stall a match. Decide a timeout policy and implement a race-safe solution before public deployment.
4. **Full card semantics:** audit every singular-opponent effect and persistent effect for team scope, and add real-card cross-lane tests (e.g. stealth, conditional/forced blockers, Forbidding Totem, Bodacious Giant, protection spells, attack-confirmed effects, double/triple breakers). Some individual card-specific interactions are inherited from a two-player engine. Decide how noncombat opponent-selection should work; revision 2 intentionally retains paired defaults outside combat. Test conflicting taunt requirements and team-wide aura behavior explicitly.
5. **UX polish and deployment:** browser visual checks at desktop/mobile widths, improve all-four-player battlefield navigation and combat animation/logs, distinguish multiple simultaneously disconnected seats, add real authenticated room/lobby invites and matchmaking, and deploy using HTTPS/WSS and protected production secrets.

## 9. Suggested handoff prompt for the next coding session

Continue from this exact revision, not the original ZIP. Install real Go/npm dependencies and run `go build`, `go vet`, the complete test suite including race tests, and both frontend builds. Record every actual failure and fix it. Then use four real browser connections to validate one full match, including cross-lane attacks and shared-team blocks. Do not reintroduce paired-only attacks, allow friendly blocking, pool resources, change team-loss rules, expose hidden hands or silently replace the card engine. Use explicit team/target helpers and the current `targetSeat`/`promptId` protocol. Prioritize regression tests for real cards and reconnect/disconnect during combat. Update this report with verified results and remaining limitations.
