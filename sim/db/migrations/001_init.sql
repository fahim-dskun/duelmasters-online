CREATE TABLE IF NOT EXISTS schema_migrations (
    version INT PRIMARY KEY,
    name TEXT NOT NULL,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY,
    username TEXT NOT NULL,
    username_lower TEXT NOT NULL UNIQUE,
    display_name TEXT NOT NULL,
    avatar_id TEXT NOT NULL DEFAULT 'default',
    password_hash TEXT NOT NULL,
    sound_muted BOOLEAN NOT NULL DEFAULT FALSE,
    active_deck_id UUID NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS sessions (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash BYTEA NOT NULL UNIQUE,
    csrf_token_hash BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL,
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_sessions_user_id ON sessions(user_id);
CREATE INDEX IF NOT EXISTS idx_sessions_expires_at ON sessions(expires_at);

CREATE TABLE IF NOT EXISTS recovery_codes (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    code_prefix TEXT NOT NULL,
    code_hash TEXT NOT NULL,
    used_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_recovery_codes_user_id ON recovery_codes(user_id);

CREATE TABLE IF NOT EXISTS saved_decks (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_saved_decks_user_updated ON saved_decks(user_id, updated_at DESC);

CREATE TABLE IF NOT EXISTS saved_deck_cards (
    deck_id UUID NOT NULL REFERENCES saved_decks(id) ON DELETE CASCADE,
    card_uid TEXT NOT NULL,
    quantity INT NOT NULL CHECK (quantity >= 1 AND quantity <= 4),
    PRIMARY KEY (deck_id, card_uid)
);

CREATE TABLE IF NOT EXISTS tutorial_progress (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    lesson_id TEXT NOT NULL,
    completed BOOLEAN NOT NULL DEFAULT FALSE,
    completed_at TIMESTAMPTZ NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, lesson_id)
);

CREATE TABLE IF NOT EXISTS match_records (
    match_id TEXT PRIMARY KEY,
    format TEXT NOT NULL,
    category TEXT NOT NULL,
    outcome_type TEXT NOT NULL,
    winner_team INT NOT NULL,
    turns INT NOT NULL,
    duration_seconds INT NOT NULL,
    started_at TIMESTAMPTZ NOT NULL,
    ended_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_match_records_ended_at ON match_records(ended_at DESC);

CREATE TABLE IF NOT EXISTS match_participants (
    match_id TEXT NOT NULL REFERENCES match_records(match_id) ON DELETE CASCADE,
    seat INT NOT NULL,
    team INT NOT NULL,
    participant_uid TEXT NOT NULL,
    account_id UUID NULL REFERENCES users(id) ON DELETE SET NULL,
    username TEXT NOT NULL,
    avatar_id TEXT NOT NULL,
    is_bot BOOLEAN NOT NULL DEFAULT FALSE,
    bot_difficulty TEXT NOT NULL DEFAULT '',
    deck_name TEXT NOT NULL DEFAULT '',
    personal_result TEXT NOT NULL,
    eliminated BOOLEAN NOT NULL DEFAULT FALSE,
    hidden_by_user BOOLEAN NOT NULL DEFAULT FALSE,
    PRIMARY KEY (match_id, seat)
);

CREATE INDEX IF NOT EXISTS idx_match_participants_account ON match_participants(account_id, hidden_by_user, match_id);

CREATE TABLE IF NOT EXISTS player_statistics (
    account_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    category TEXT NOT NULL,
    wins INT NOT NULL DEFAULT 0,
    losses INT NOT NULL DEFAULT 0,
    completed INT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (account_id, category)
);
