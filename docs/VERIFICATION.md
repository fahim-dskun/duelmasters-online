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
