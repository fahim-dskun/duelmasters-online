# Frequently asked questions

## V3.0 BETA: Accounts, Bots, Tutorial & Decks

**Do I have to create an account to play?** No. Registration is completely optional. Selecting **Continue as Guest** lets you play multiplayer 1v1/2v2, vs Bot matches, Interactive Tutorial Mode, build/import/export decks, browse all 11 pre-made decks, spectate, and keep local match history/stats in your browser.

**How are accounts secured and what if I forget my password?** Passwords must be at least 15 characters (supporting spaces, Unicode, and long passphrases) and are hashed with salted Argon2id. Sessions use hashed tokens stored in PostgreSQL and `HttpOnly`/`Secure`/`SameSite` cookies with CSRF protection. Because there is no email service, **single-use Recovery Codes** are generated at signup (and can be regenerated in Account Settings). Store them somewhere safe—if you lose both your password and every unused recovery code, the account cannot be recovered.

**How do AI Bots work? Do they cheat or call paid APIs?** Bots run 100% locally inside the Go backend using rule-based **Beginner** and **Default** decision heuristics (zero external AI APIs). Bots receive a hidden-info-filtered `BotMatchView` that strips opponent hands, face-down shields, and unrevealed decks—identical to what a human player can legally see.

**Do Tutorial matches or No Contest games affect my win rate?** No. Tutorial matches (`category: "tutorial"`), spectator sessions, and `"no_contest"` outcomes are excluded from lifetime statistics, and bot/tutorial matches skip external webhook notifications.

**How does Clear Match History work?** Clearing match history removes the visible recent-match rows (capped at 10 newest-first entries) while **preserving** your lifetime categorized win/loss totals (`1v1 PvP`, `2v2 PvP`, `vs Bot (Beginner)`, `vs Bot (Default)`, etc.).

**What happens if PostgreSQL / Neon is paused or unavailable?** Connection pools (`<= 5` connections, `MinConns: 0`) support Neon scale-to-zero cleanly with bounded retries and no background polling. If `DATABASE_URL` is unset or unreachable, the server falls back to in-memory/guest mode so duels and bots keep working without crashing.

## Custom rules and game formats

**Is this the official Duel Masters game?** No. This is an unofficial fan simulator. The rock-paper-scissors opening, 2v2 Team Combat rules, customizable turn limits (60s/90s/120s/Unlimited), 20s decision timer, and 120s disconnect grace are house rules for normal website-created rooms, not a statement of official tournament rules. See the [custom rules overview](README.md#custom-rules--differences-from-official-duel-masters).

**Does the 2v2 representative take the first turn if they win?** Not necessarily. Rock-paper-scissors decides the starting team, whose first seat opens. The cycle is A1 → B1 → A2 → B2, or B1 → A2 → B2 → A1 when Team B wins.

**What happens when my teammate is eliminated?** You can continue playing. A player who loses by damage, deck-out or resignation is eliminated individually; their turns are skipped. A team loses only when both members are eliminated.

**Can I attack or block for my teammate?** You can attack either opponent or either opponent’s eligible creatures. On defense, when blocking is allowed, the attacked player gets the first opportunity to block; their teammate can block if the first defender does not.

## General questions

**Do my friends need an account or download?** No. On a working deployment they can open the room link, pick a name, build a deck and play. Anyone with the link can attempt to join an open seat.

**Is Render free?** The Blueprint requests one free web service and no paid resources. Review current limits in the dashboard. Idle services may sleep and take about a minute to wake. Updates/restarts erase rooms and matches. No 24/7 guarantee.

**Will my computer need to stay on?** Not for the hosted Render version. Yes for local and Cloudflare Tunnel play.

**How do I update?** Edit and test locally, commit and push to GitHub. Render is set to deploy after CI checks pass. Avoid deploying during matches.

**Where are my decks and player name saved?** As a Guest, your profile, decks, volume, tutorial progress, stats, and recent history (last 10) live in browser `localStorage` scoped to the origin. If you create an optional account on a server with PostgreSQL enabled, your saved decks (up to 30), avatar, display name, tutorial progress, stats, and recent history sync securely on the server—and you can migrate guest browser data right after signup or login. See [privacy](PRIVACY.md).

**How do public rooms work?** Enter your player name on the home page, then browse the 1v1 and 2v2 sections. Click Join and confirm your seat. Public rooms refresh about every four seconds and are hidden when full, started, empty or expired. All players must be on the same running server.

**Are private rooms password protected?** No. Private rooms are unlisted; anyone with the room code or link can attempt to join an open seat. Public is the default; choose Private to keep a room unlisted.

**Why is my public room missing?** Check whether it is full, started, empty, closed after 5 minutes of lobby inactivity, or hosted on another server. Refresh the list; if another player takes the last seat first, you can still join as a spectator when spectators are enabled. Closing a browser tab does not immediately free a seat: use Leave room.

**Why did my guest deck or name disappear after changing a local tunnel URL?** Browser storage (`localStorage`) is scoped to the exact origin (scheme, host, and port). Use a consistent URL/browser profile for guest play, or sign in with an optional account so decks, avatar, history, and tutorial progress sync across origins.

**Where can I find the community?** The site's footer and [Discord invite](https://discord.gg/umEpkDB) link to the community. Discord is external and its own rules apply.

**Who made the game?** Dskun created and maintains this project ([Project GitHub](https://github.com/fahim-dskun/duelmasters-online)), forked from [Sindre Slungaard's Duel Masters project](https://github.com/sindreslungaard/duel-masters). It is unofficial; the upstream MIT license is retained.

**Can I play a practice match alone?** Run `powershell -ExecutionPolicy Bypass -File scripts/dev.ps1` from the root; the harness is local-only, simulates four seats and a spectator, and uses a temporary signing secret. Never publish or tunnel it. Close any running game host first.

**Why are cards missing images?** The existing remote scan provider might be unavailable. The catalog is local, but images are remote by default. See [asset notes](docs/ASSETS.md) for an authorized local collection.

**Can I distribute on itch.io?** Consider it as a discovery listing after the Render game works and rights/eligibility are confirmed. It cannot host the Go server directly.

**Why is `dist/` empty?** This is a source package. Run `BUILD.cmd` on Windows after installing Node/Go, or download the Windows build artifact from a successful GitHub workflow. `PLAY.cmd` builds on first launch. `SHARE.cmd` uses optional Cloudflare tooling.

**What if the site fails?** Check `/api/health`, Render build/runtime logs, and the GitHub Actions result. On an idle service allow time for cold start. For a missing room after restart, create another room. See [deployment guide](docs/DEPLOYMENT.md).

## V2.8 opening, timers, disconnect grace & spectators

**How is the first turn decided?** Rock-paper-scissors after all seats connect. In 2v2, teammates nominate a representative; conflicting or missing votes are resolved randomly. Picks stay secret until both sides lock, and full round-by-round results remain in the match log.

**What if I don't choose?** The server fills missing nominations and RPS moves at ten seconds (`(auto)` in log). Main turn clocks default to 90s (`60s`, `90s`, `120s`, or `Unlimited`) and pause during active prompts/decisions while a separate 20-second decision timer runs. Unanswered optional prompts decline; required selections pick randomly among valid choices.

**What happens if a player disconnects?** Active matches pause the turn and decision clocks while counting down from each player's 120-second cumulative grace bank across reconnects. Reconnecting resumes play smoothly; running out of grace forfeits in 1v1 or eliminates only that player in 2v2.

**Where are the source repository and live site?** Source code is on [GitHub](https://github.com/fahim-dskun/duelmasters-online), and the hosted build is live at [duel-masters-vt54.onrender.com](https://duel-masters-vt54.onrender.com).
