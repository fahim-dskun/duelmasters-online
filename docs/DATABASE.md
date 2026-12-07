# Database Integration & Neon PostgreSQL Free Tier Guide

Duel Masters Online V1.0 BETA uses PostgreSQL (`github.com/jackc/pgx/v5`) for optional persistent accounts, decks, match results, statistics, and tutorial progress.

## 1. Free-Tier & Scale-to-Zero Design

- **Connection Pool Limits**: Default `DB_POOL_MAX_CONNS=4` (bounded `1..10`) and `MinConns: 0` so idle pools allow Neon compute instances to **scale to zero** automatically without artificial keep-alive traffic or frequent health checks.
- **Timeouts & Resilience**: Context timeouts on connect (`10s`), query (`5s`), and migrations (`30s`). When `DATABASE_URL` is unset or PostgreSQL is temporarily unreachable, the Go backend falls back to `MemoryStore` / guest mode seamlessly so multiplayer rooms, bots, and tutorials continue working cleanly.
- **No Unnecessary Writes**: Live game turns, card movements, and chat stay strictly in server RAM. PostgreSQL stores only accounts, sessions (SHA-256 token hashes), single-use recovery code hashes, deck card UUID lists + quantities (`<= 30` decks), match summaries (max `10` visible), categorized lifetime stats, and tutorial flags.

## 2. Environment Variables

Copy `.env.example` (never commit real `.env` secrets!):

| Variable | Description |
|---|---|
| `DATABASE_URL` | Pooled Neon connection string (`postgresql://user:pass@...-pooler.../neondb?sslmode=require`) |
| `DATABASE_URL_UNPOOLED` | Optional direct (non-pooler) Neon connection string preferred for advisory-locked schema migrations |
| `AUTH_ENABLED` | Enable/disable server authentication endpoints (`true`/`false`) |
| `APP_ENV` | `development`, `test`, or `production` (controls `Secure` cookie enforcement) |
| `DB_POOL_MAX_CONNS` | Max PostgreSQL pool connections (default `4` for Neon/Render Free) |
| `AUTH_HASH_CONCURRENCY` | Max concurrent Argon2id hashes (`1..4`, default `2`) to prevent OOM spikes on Render Free |
| `MAX_SAVED_DECKS` | Max persistent decks per account (default `30`) |
| `MAX_MATCH_HISTORY` | Visible match history cap returned per player (default `10`) |

## 3. Schema & Versioned Migrations

Migrations live in `sim/db/migrations/` (embedded into the Go binary via `//go:embed migrations/*.sql`). At startup (when `DATABASE_URL` is set):

1. Connects via `DATABASE_URL_UNPOOLED` if present (otherwise `DATABASE_URL`).
2. Acquires a PostgreSQL transaction/session advisory lock (`pg_advisory_lock`) to guard concurrent deploys cleanly.
3. Applies any unapplied `*.sql` migration in lexical order inside a transaction and records it in `schema_migrations`.

### Core Tables (`001_init.sql`)
- `accounts` (`id` UUID PK, `username`, `username_lower` UNIQUE, `display_name`, `avatar_id`, `password_hash`, `recovery_version`, `created_at`, `updated_at`)
- `sessions` (`id` UUID PK, `account_id` FK ON DELETE CASCADE, `token_hash` UNIQUE, `csrf_hash`, `expires_at`, `created_at`)
- `recovery_codes` (`id` BIGSERIAL PK, `account_id` FK ON DELETE CASCADE, `code_hash`, `used_at`)
- `saved_decks` & `saved_deck_cards` (`deck_id` + `card_uid` + `quantity`)
- `match_results` & `match_participants` (idempotent match ID uniqueness, hidden-from-player `hidden_at` clearing without deleting stats)
- `player_stats` (unique `(account_id, category)` lifetime totals)
- `tutorial_progress` (`account_id`, `lesson_id`, `completed`, `completed_at`)
- `account_preferences` (`account_id`, `audio_muted`, `audio_volume`, `active_deck_id`)

## 4. Security Notes & Recovery Caveats

- Passwords require `>= 15` characters (allowing Unicode/spaces) and use salted Argon2id (`time=2, memory=32MB, threads=1, keyLen=32`) with bounded semaphore concurrency.
- Recovery uses **single-use cryptographically random recovery codes** generated at signup (or regenerated inside Account Settings, which invalidates older unused codes). No email server, universal recovery password, or admin backdoor exists.

## 5. Neon Backup & Restore Instructions

Using `pg_dump` against `DATABASE_URL_UNPOOLED`:

```sh
# Backup (schema + data, excluding ephemeral sessions if desired)
pg_dump "$DATABASE_URL_UNPOOLED" \
  --format=custom \
  --no-owner \
  --no-acl \
  --exclude-table-data=sessions \
  -f duelmasters-backup-$(date +%Y%m%d).dump

# Restore to a clean database
pg_restore --no-owner --no-acl -d "$NEW_DATABASE_URL_UNPOOLED" duelmasters-backup-20261205.dump
```
