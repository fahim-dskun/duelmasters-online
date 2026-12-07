# Privacy, Browser Storage & Optional Accounts

Duel Masters Online V1.0 BETA supports both **no-account Guest play** (browser storage only) and **optional server accounts** backed by PostgreSQL (such as Neon Free Tier).

## 1. Guest Browser Storage (`localStorage` / `sessionStorage`)

When playing as a Guest without signing in, profile and progression stay strictly in your browser profile for the active site origin:

- `dm.nickname.v1`: Display name (`localStorage`).
- `dm.avatar.v1`: Selected original avatar ID (`default` by default, `localStorage`).
- `dm.decks.v1`: Saved custom/imported deck library (`localStorage`).
- `dm.activeDeck.v1`: Selected active deck ID (`localStorage`).
- `dm.history.v1`: Recent local match history (up to 10 newest entries, `localStorage`).
- `dm.stats.v1`: Separated local lifetime category win/loss counts (`localStorage`).
- `dm.tutorial.v1`: Local Tutorial Academy completion flags (`localStorage`).
- `dm.volume.v1` / `dm.battleMuted`: Audio master volume & mute preferences (`localStorage`).
- `dm.session.v1.<roomId>`: Signed room-seat token used to reconnect to a room/match; treat room links/tokens as credentials.
- `dm.lastResult`: Short-lived post-duel summary (`sessionStorage`).

Clearing site data in your browser removes all local guest storage.

## 2. Optional Registered Accounts (PostgreSQL)

When `DATABASE_URL` and `AUTH_ENABLED=true` are configured and you choose to register an account:

- **Account Identity**: A random server-generated account ID (`accounts.id`), case-insensitive `username`, customizable `display_name`, and chosen `avatar_id` (existing built-in SVG avatars only).
- **Passwords & Recovery Codes**: Passwords are hashed using **Argon2id** with unique per-user salts; recovery codes are hashed and single-use. Plaintext passwords and plaintext recovery codes are never stored in PostgreSQL or logged.
- **Cookies & CSRF**: Authentication issues an `HttpOnly`, `SameSite=Lax` (and `Secure` in production HTTPS) session cookie (`dm_session`) storing only a random token whose SHA-256 hash is stored server-side, paired with a CSRF token cookie (`dm_csrf`) validated on state-changing requests. Sessions expire automatically and rotate on login/password changes.
- **Persistent User Data**: Saved decks (canonical card UUIDs & quantities up to 30), Tutorial Academy progress, categorized win/loss statistics, and recent match summaries (up to 10 shown per player; clearing history removes your visible history view while preserving lifetime stats). Live turn-by-turn board actions stay in server RAM and are not logged to PostgreSQL.
- **Account Deletion**: Deleting your account from Account Settings permanently deletes your account, sessions, recovery codes, saved decks, tutorial progress, and personal stats from PostgreSQL (existing shared match records anonymize/unlink cleanly via foreign-key `ON DELETE SET NULL`).

## 3. Multiplayer Rooms, Bots & Telemetry

- Joining or creating a multiplayer room transmits your active display name, avatar ID, and selected 40-card deck list to server memory for validation and gameplay. Restarting the host clears live in-memory rooms and ongoing matches.
- **Bot & Tutorial Privacy**: Bot matches and Tutorial lessons execute locally inside the Go backend (`zero external AI API calls`) and **never** fire the optional `duel_result_webhook_url`.
- If a host operator sets `duel_result_webhook_url`, only completed PvP multiplayer matches meeting the duration threshold send summary metadata to that webhook. Official release configs leave this unset.

Hosting/CDN providers (such as Render and Cloudflare) and external asset/community links (card artwork hosts, Google Fonts, Discord) remain subject to those services' respective access logs and privacy policies.
