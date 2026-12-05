# Rule-Based AI Bot Engine (`sim/game/bot/`)

Duel Masters Online V3.0 BETA embeds a pure-Go, zero-external-API AI engine directly inside `sim/game/bot/` integrated through `sim/game/match/bot_hooks.go`.

## 1. Architecture & Hidden-Information Isolation

- **No Engine Duplication**: Bots use the exact authoritative `match.Match` event loop (`ChargeMana`, `PlayCard`, `attack`, `TapAbility`, `endTurn`, prompt answers, opening RPS/nomination).
- **Zero Information Leakage**: Before the bot evaluates any decision, `match.BuildBotMatchView(seat)` constructs a `BotMatchView` containing **only** public battlefield/graveyard/mana zones, shield *counts* (never face-down shield identities), opponent hand *counts* (never opponent hand cards), opponent deck *count* (never unrevealed deck order), and the bot's own legal hand / active prompt. `TestBotViewNeverExposesHiddenOpponentInfo` enforces this invariant automatically.
- **Single-Worker Sequential Execution**: Each match initializes one `bot.Controller` owning a single event-driven goroutine (`notifyCh` buffered size 1) plus bounded turn/decision pacing (`BotActionDelayMinMs`..`MaxMs`), stopped cleanly via `Stop()` when the match ends or closes.

## 2. Difficulty Tiers (`beginner` vs `default`)

### `beginner` (Approachable / Tutorial Opponent)
- **RPS & Nominations**: Unbiased random choices among teammates / rock-paper-scissors.
- **Mana Charging**: Prefers charging high-cost spells/cards or surplus duplicates early cleanly, stopping comfortably around medium mana.
- **Playing Cards**: Plays the lowest-cost legal creature or straightforward spell without multi-turn tempo optimization.
- **Combat**: Skips favorable combat trades occasionally, prefers direct shield attacks when no huge untapped blockers sit across, and skips optional shields/triggers gracefully on Beginner pacing.
- **Usage**: Powers all **12 Tutorial Academy live scenarios** and selectable Beginner PvE seats.

### `default` (Tactical Rule-Based Player)
- **Exact Multiciv Mana Payment Solver (`solveManaPayment`)**: Computes exact valid subsets of untapped mana sources satisfying both total `ManaCost` and every required civilization in `ManaRequirement` (handling multicolor mana cards paying 1 civ requirement per card cleanly, preserving versatile multiciv mana sources for follow-up plays!).
- **Tempo & Curve Play**: Scores legal plays by power-to-cost efficiency, Shield Triggers held in hand vs board development, evolution upgrades over matching races, and board removal timing (`Terror Pit`, `Holy Awe`, `Crimson Hammer`, `Natural Snare`, etc.).
- **Smart Combat & Blocking**: Evaluates opponent tapped creatures for favorable destruction trades, calculates lethal shield + direct-attack sequences, breaks opponent shields in priority order, and holds high-value blockers/utility creatures untapping conservatively unless closing lethal.
- **Prompt Handling & Mandatory-Attack Retry**: Handles every engine prompt variant (multi-select targets, yes/no optional triggers, single-card searches, unblockable/redirected attacks). If `endTurn` cancels due to mandatory attack modifiers (e.g., `"This creature attacks each turn if able"` like `Deadly Fighter Braid Claw` or `Slime Veil`), `bot_hooks.go` re-notifies the controller and `endTurnRejectedTurnID` forces an immediate legal attack retry, plus `cautiousTurns` stalemate breaker ensures games never soft-lock.

## 3. Simulation Harness Verification (`sim/game/bot/sim_test.go`)

Running against real registered cards (`DM-01` through `DM-12` + Promos) across all **11 pre-made 40-card decks**:
- **100 seeded 1v1 matches** (`beginner vs default` & `default vs default`): **100 / 100 completed cleanly**, 0 panics, 0 stalls/soft-locks, averaging **17.7 turns**.
- **10 seeded 2v2 Team Combat matches**: **10 / 10 completed cleanly**, 0 panics, 0 stalls.
