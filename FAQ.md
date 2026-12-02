# Frequently asked questions

**Do my friends need an account or download?** No. On a working deployment they can open the room link, pick a name, build a deck and play. Anyone with the link can attempt to join an open seat.

**Is Render free?** The Blueprint requests one free web service and no paid resources. Review current limits in the dashboard. Idle services may sleep and take about a minute to wake. Updates/restarts erase rooms and matches. No 24/7 guarantee.

**Will my computer need to stay on?** Not for the hosted Render version. Yes for local and Cloudflare Tunnel play.

**How do I update?** Edit and test locally, commit and push to GitHub. Render is set to deploy after CI checks pass. Avoid deploying during matches.

**Where are decks saved?** The web app stores saved decks in the current browser's local storage. Clearing site data, changing browsers or moving from localhost to Render can hide those decks; export/import them using the available deck tools where supported. Room deck copies and matches are held in server memory.

**Can I play a practice match alone?** Run `powershell -ExecutionPolicy Bypass -File scripts/dev.ps1` from the root; the harness is local-only, simulates four seats and a spectator, and uses a temporary signing secret. Never publish or tunnel it. Close any running game host first.

**Why are cards missing images?** The existing remote scan provider might be unavailable. The catalog is local, but images are remote by default. See [asset notes](docs/ASSETS.md) for an authorized local collection.

**Can I distribute on itch.io?** Consider it as a discovery listing after the Render game works and rights/eligibility are confirmed. It cannot host the Go server directly.

**Why is `dist/` empty?** This is a source package. Run `BUILD.cmd` on Windows after installing Node/Go, or download the Windows build artifact from a successful GitHub workflow. `PLAY.cmd` builds on first launch. `SHARE.cmd` uses optional Cloudflare tooling.

**What if the site fails?** Check `/api/health`, Render build/runtime logs, and the GitHub Actions result. On an idle service allow time for cold start. For a missing room after restart, create another room. See [deployment guide](docs/DEPLOYMENT.md).
