# Duel Masters V1.1 — Arena update

## Start on Windows

Extract this ZIP into a **new folder**. Close the previous game server or tunnel first. The old V1.0 executable is intentionally not included in `dist/`, because it embeds the old UI.

- Double-click **PLAY.cmd**. It runs the original `scripts/run.ps1`, which builds the executable if missing and then opens the game.
- Double-click **SHARE.cmd** for the original Cloudflare quick-tunnel workflow. Install `cloudflared` as described in README if needed. Your friends still only need a browser.
- Double-click **BUILD.cmd** to rebuild without launching. After the first successful build, you can double-click `dist/duel-masters.exe` directly as before.

The first build requires Node.js, npm, Go and their dependencies. Dependency folders are omitted from the ZIP; the existing lockfiles are retained. The original PowerShell scripts install missing npm dependencies. The original launch and share scripts, same-origin HTTP/WS routing, lobby API, deck builder, game engine and card definitions are unchanged. The build script now checks native-command exit codes instead of printing success after a failure.

If you already have Go dependencies cached, the ZIP also contains an offline-generated browser bundle in `web/dist` and `sim/api/webdist`. To use that bundle without rebuilding the frontend, run the following from PowerShell in the project folder:

```powershell
New-Item -ItemType Directory -Force dist | Out-Null
Push-Location sim
$env:CGO_ENABLED = '0'
go build -trimpath -ldflags='-s -w' -o ../dist/duel-masters.exe ./cmd/duel-masters
Pop-Location
```

The normal `BUILD.cmd` path is preferred: it runs the original Vite build and Go test suite before compiling the release executable.

## Changes

- Dark navy arena with differentiated enemy/friendly zones, a compact four-seat overview, turn and phase indicators, deck/hand/graveyard counts, responsive card zones and a chat drawer on small screens.
- Persistent mute switch, original Web Audio summon (low impact + chime) and spell (bright ascending chime) cues. Browser audio begins after an interaction; no audio downloads are needed.
- Creature entrance glow, spell ring/particles and death fade/particles. Public events for off-screen teammate/alternate enemy boards appear in the effect feed. Reduced-motion preferences disable nonessential motion.
- Portrait touch controls, separate landscape hand rail, horizontally scrollable card rows, tap-to-inspect noninteractive cards, inspect selected card button, responsive graveyard preview, and stable card IDs for rendering.
- Confirmed state transitions drive creature entry and ordinary graveyard death. Spells use the existing server seat-tagged cast log (including shield triggers), not optimistic button clicks. Initial/reconnect snapshots are silent. A creature redirected to mana, shields or hand does not count as a graveyard death; a card entering the field via a non-summon effect gets the same entrance cue. Events are based on public server snapshots, so a transition that starts and ends between snapshots may not be displayed. No private hands are introduced or revealed.
- No card rules or WebSocket action formats were changed. The existing external card-scan service is still used; unloaded scans retain card dimensions.

## Validation / limitations

- Shared package, production app and dev harness TypeScript checks passed.
- Five Node regression tests passed (`node --test validation/battle-effects.test.mjs` after building the shared interface).
- In-memory WebSocket browser smoke tests passed on Chromium at 1440×900, 390×844, 320×568 and 844×390. Tested selection, play action, no optimistic feedback, summon/spell/death visuals, mute, enemy switching, previews, chat and end turn. See `validation/arena-browser-results.txt`. Fixture art is synthetic and is not included in the game.
- No real Windows executable, live Cloudflare tunnel, actual phone hardware or full Go test run was verified here. The environment had only Windows-native Rollup/esbuild packages and no downloaded Go dependencies; network package fetching was unavailable. The offline browser bundle uses TypeScript transpilation and the uploaded Tailwind compiler/wasm scanner, not the normal Vite release build. The existing Go rules engine is unchanged; run the normal build on Windows to complete integration validation.
- `validation/offline-browser-build.cjs --harness` generates the local browser test fixture after npm dependencies are installed (run with Node). `validation/arena-browser-smoke.py` uses Python Playwright and Chromium against that fixture, without reaching the game server. The original validation logs from V1.0 remain in `validation/`; the new logs are separately named.
