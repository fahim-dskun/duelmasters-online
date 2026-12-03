# Frequently asked questions

## Custom rules and game formats

**Is this the official Duel Masters game?** No. This is an unofficial fan simulator. The rock-paper-scissors opening, 2v2 Team Combat rules and automatic 60-second turn limit are house rules for normal website-created rooms, not a statement of official tournament rules. See the [custom rules overview](README.md#custom-rules--differences-from-official-duel-masters).

**Does the 2v2 representative take the first turn if they win?** Not necessarily. Rock-paper-scissors decides the starting team, whose first seat opens. The cycle is A1 → B1 → A2 → B2, or B1 → A2 → B2 → A1 when Team B wins.

**What happens when my teammate is eliminated?** You can continue playing. A player who loses by damage, deck-out or resignation is eliminated individually; their turns are skipped. A team loses only when both members are eliminated.

**Can I attack or block for my teammate?** You can attack either opponent or either opponent’s eligible creatures. On defense, when blocking is allowed, the attacked player gets the first opportunity to block; their teammate can block if the first defender does not.

## General questions

**Do my friends need an account or download?** No. On a working deployment they can open the room link, pick a name, build a deck and play. Anyone with the link can attempt to join an open seat.

**Is Render free?** The Blueprint requests one free web service and no paid resources. Review current limits in the dashboard. Idle services may sleep and take about a minute to wake. Updates/restarts erase rooms and matches. No 24/7 guarantee.

**Will my computer need to stay on?** Not for the hosted Render version. Yes for local and Cloudflare Tunnel play.

**How do I update?** Edit and test locally, commit and push to GitHub. Render is set to deploy after CI checks pass. Avoid deploying during matches.

**Where are my decks and player name saved?** In your current browser profile's `localStorage`, not in cookies, the HTTP cache, or a persistent server database. The selected deck and player name are sent to the server for gameplay and held in memory by default. An optional match-result webhook must remain disabled to avoid sending these match copies elsewhere. Clearing site data, changing profiles/devices or changing the site's URL origin can remove access to the saved library. See [privacy](PRIVACY.md).

**How do public rooms work?** Enter your player name on the home page, then browse the 1v1 and 2v2 sections. Click Join and confirm your seat. Public rooms refresh about every four seconds and are hidden when full, started, empty or expired. All players must be on the same running server.

**Are private rooms password protected?** No. Private rooms are unlisted; anyone with the room code or link can attempt to join an open seat. Private is the default.

**Why is my public room missing?** Check whether it is full, started, empty, older than six hours, or hosted on another server. Refresh the list; if another player takes the last seat first, the normal room screen will show that the room is full. Closing a browser tab does not immediately free a seat: use Leave room.

**Why did my player name or saved deck disappear after changing the tunnel URL?** Browser storage is scoped to the origin (scheme, host and port). Use a stable URL and the same browser profile; there is no cloud profile sync.

**Where can I find the community?** The site's footer and [Discord invite](https://discord.gg/umEpkDB) link to the community. Discord is external and its own rules apply.

**Who made the game?** Dskun maintains this fork of [Sindre Slungaard's original Duel Masters project](https://github.com/sindreslungaard/duel-masters), based on Shobu.io. Development relied substantially on AI tools including ChatGPT and OpenCode. It is unofficial; the upstream MIT license is retained.

**Can I play a practice match alone?** Run `powershell -ExecutionPolicy Bypass -File scripts/dev.ps1` from the root; the harness is local-only, simulates four seats and a spectator, and uses a temporary signing secret. Never publish or tunnel it. Close any running game host first.

**Why are cards missing images?** The existing remote scan provider might be unavailable. The catalog is local, but images are remote by default. See [asset notes](docs/ASSETS.md) for an authorized local collection.

**Can I distribute on itch.io?** Consider it as a discovery listing after the Render game works and rights/eligibility are confirmed. It cannot host the Go server directly.

**Why is `dist/` empty?** This is a source package. Run `BUILD.cmd` on Windows after installing Node/Go, or download the Windows build artifact from a successful GitHub workflow. `PLAY.cmd` builds on first launch. `SHARE.cmd` uses optional Cloudflare tooling.

**What if the site fails?** Check `/api/health`, Render build/runtime logs, and the GitHub Actions result. On an idle service allow time for cold start. For a missing room after restart, create another room. See [deployment guide](docs/DEPLOYMENT.md).

## V2.5 opening and turn clocks

**How is the first turn decided?** Rock-paper-scissors after all seats connect. In 2v2, both teammates have ten seconds to nominate one of their own seats; a sole or agreed vote wins, conflicting or missing votes are randomly resolved. The chosen representatives play; the winning team's first seat opens. Ties replay with the same representatives.

**What if I don't choose?** The server fills missing nominations and moves at ten seconds. Locked moves are private until reveal. Refreshing does not reset the clock.

**What if my turn runs out?** At 60 seconds the server rejects new turn actions and passes play after resolving in-flight effects. Optional prompts decline; required prompts use a server-provided default. A clock expiry overrides a card effect that blocks a voluntary end turn. The clock continues while disconnected.

**Where is the fork?** [Project GitHub](https://github.com/fahim-dskun/duelmasters-online) (may not be accessible until published).
