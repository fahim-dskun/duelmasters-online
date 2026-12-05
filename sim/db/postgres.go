package db

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io"
	"net"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

const (
	defaultConnectTimeout = 6 * time.Second
	defaultQueryTimeout   = 6 * time.Second
	migrationLockID       = int64(30012026)
)

type PostgresStore struct {
	pool *pgxpool.Pool
}

// NewPostgresStore connects a bounded pgxpool suitable for Neon scale-to-zero
// and runs embedded schema migrations on the unpooled URL (when provided).
func NewPostgresStore(ctx context.Context, pooledURL, unpooledURL string, maxConns int32) (*PostgresStore, error) {
	if strings.TrimSpace(pooledURL) == "" {
		return nil, ErrUnavailable
	}
	if maxConns <= 0 {
		maxConns = 4
	}

	migrationURL := strings.TrimSpace(unpooledURL)
	if migrationURL == "" {
		migrationURL = pooledURL
	}

	if err := runMigrations(ctx, migrationURL); err != nil {
		return nil, err
	}

	cfg, err := pgxpool.ParseConfig(pooledURL)
	if err != nil {
		return nil, fmt.Errorf("invalid DATABASE_URL: %w", err)
	}
	cfg.MaxConns = maxConns
	cfg.MinConns = 0
	cfg.MaxConnIdleTime = 2 * time.Minute
	cfg.MaxConnLifetime = 30 * time.Minute
	// Disable periodic background health checks so Neon can scale to zero when idle.
	cfg.HealthCheckPeriod = 24 * time.Hour
	cfg.ConnConfig.ConnectTimeout = defaultConnectTimeout

	connectCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	pool, err := pgxpool.NewWithConfig(connectCtx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect postgres pool: %w", err)
	}

	if err := pool.Ping(connectCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}

	return &PostgresStore{pool: pool}, nil
}

func runMigrations(ctx context.Context, dsn string) error {
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return fmt.Errorf("invalid migration database url: %w", err)
	}
	cfg.ConnectTimeout = 10 * time.Second

	mctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	conn, err := pgx.ConnectConfig(mctx, cfg)
	if err != nil {
		return fmt.Errorf("connect for migrations: %w", err)
	}
	defer conn.Close(context.Background())

	if _, err := conn.Exec(mctx, `SELECT pg_advisory_lock($1)`, migrationLockID); err != nil {
		return fmt.Errorf("acquire migration lock: %w", err)
	}
	defer func() {
		_, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, migrationLockID)
	}()

	if _, err := conn.Exec(mctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version INT PRIMARY KEY,
			name TEXT NOT NULL,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
	`); err != nil {
		return fmt.Errorf("ensure schema_migrations: %w", err)
	}

	entries, err := migrationFS.ReadDir("migrations")
	if err != nil {
		return fmt.Errorf("read migrations dir: %w", err)
	}

	type mig struct {
		version int
		name    string
		sql     string
	}
	var list []mig
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		parts := strings.SplitN(entry.Name(), "_", 2)
		ver, err := strconv.Atoi(parts[0])
		if err != nil {
			continue
		}
		raw, err := migrationFS.ReadFile("migrations/" + entry.Name())
		if err != nil {
			return fmt.Errorf("read migration %s: %w", entry.Name(), err)
		}
		list = append(list, mig{version: ver, name: entry.Name(), sql: string(raw)})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].version < list[j].version })

	for _, m := range list {
		var exists bool
		err := conn.QueryRow(mctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version = $1)`, m.version).Scan(&exists)
		if err != nil {
			return fmt.Errorf("check migration %d: %w", m.version, err)
		}
		if exists {
			continue
		}
		tx, err := conn.Begin(mctx)
		if err != nil {
			return fmt.Errorf("begin migration %d: %w", m.version, err)
		}
		if _, err := tx.Exec(mctx, m.sql); err != nil {
			_ = tx.Rollback(mctx)
			return fmt.Errorf("apply migration %s: %w", m.name, err)
		}
		if _, err := tx.Exec(mctx, `INSERT INTO schema_migrations (version, name) VALUES ($1, $2)`, m.version, m.name); err != nil {
			_ = tx.Rollback(mctx)
			return fmt.Errorf("record migration %s: %w", m.name, err)
		}
		if err := tx.Commit(mctx); err != nil {
			return fmt.Errorf("commit migration %s: %w", m.name, err)
		}
	}
	return nil
}

func (s *PostgresStore) Close() {
	if s != nil && s.pool != nil {
		s.pool.Close()
	}
}

func (s *PostgresStore) Ping(ctx context.Context) error {
	if s == nil || s.pool == nil {
		return ErrUnavailable
	}
	qctx, cancel := context.WithTimeout(ctx, defaultQueryTimeout)
	defer cancel()
	return s.pool.Ping(qctx)
}

func isTransientConnErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "connection reset") ||
		strings.Contains(msg, "unexpected eof") ||
		strings.Contains(msg, "broken pipe") ||
		strings.Contains(msg, "terminating connection") ||
		strings.Contains(msg, "endpoint is disabled") ||
		strings.Contains(msg, "failed to connect")
}

func mapPGError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		if pgErr.Code == "23505" {
			if strings.Contains(pgErr.ConstraintName, "username") {
				return ErrUsernameTaken
			}
		}
	}
	if isTransientConnErr(err) {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return err
}

func (s *PostgresStore) withRetry(ctx context.Context, fn func(context.Context) error) error {
	var err error
	for attempt := 0; attempt < 2; attempt++ {
		qctx, cancel := context.WithTimeout(ctx, defaultQueryTimeout)
		err = fn(qctx)
		cancel()
		if err == nil || !isTransientConnErr(err) {
			return mapPGError(err)
		}
		select {
		case <-ctx.Done():
			return ErrUnavailable
		case <-time.After(120 * time.Millisecond):
		}
	}
	return mapPGError(err)
}

func (s *PostgresStore) CreateUser(ctx context.Context, user User, recoveryCodes []RecoveryCodeRecord) (*User, error) {
	if user.ID == "" {
		user.ID = uuid.New().String()
	}
	now := time.Now().UTC()
	user.CreatedAt = now
	user.UpdatedAt = now
	usernameLower := strings.ToLower(user.Username)

	err := s.withRetry(ctx, func(qctx context.Context) error {
		tx, err := s.pool.Begin(qctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(qctx)

		_, err = tx.Exec(qctx, `
			INSERT INTO users (id, username, username_lower, display_name, avatar_id, password_hash, sound_muted, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		`, user.ID, user.Username, usernameLower, user.DisplayName, user.AvatarID, user.PasswordHash, user.SoundMuted, user.CreatedAt, user.UpdatedAt)
		if err != nil {
			return err
		}

		for _, rc := range recoveryCodes {
			rcID := rc.ID
			if rcID == "" {
				rcID = uuid.New().String()
			}
			_, err = tx.Exec(qctx, `
				INSERT INTO recovery_codes (id, user_id, code_prefix, code_hash, created_at)
				VALUES ($1, $2, $3, $4, $5)
			`, rcID, user.ID, rc.CodePrefix, rc.CodeHash, now)
			if err != nil {
				return err
			}
		}

		return tx.Commit(qctx)
	})
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (s *PostgresStore) GetUserByUsername(ctx context.Context, username string) (*User, error) {
	var u User
	var activeDeckID *string
	err := s.withRetry(ctx, func(qctx context.Context) error {
		return s.pool.QueryRow(qctx, `
			SELECT id::text, username, display_name, avatar_id, password_hash, sound_muted, active_deck_id::text, created_at, updated_at
			FROM users
			WHERE username_lower = $1
		`, strings.ToLower(username)).Scan(
			&u.ID, &u.Username, &u.DisplayName, &u.AvatarID, &u.PasswordHash, &u.SoundMuted, &activeDeckID, &u.CreatedAt, &u.UpdatedAt,
		)
	})
	if err != nil {
		return nil, err
	}
	if activeDeckID != nil {
		u.ActiveDeckID = *activeDeckID
	}
	return &u, nil
}

func (s *PostgresStore) GetUserByID(ctx context.Context, userID string) (*User, error) {
	var u User
	var activeDeckID *string
	err := s.withRetry(ctx, func(qctx context.Context) error {
		return s.pool.QueryRow(qctx, `
			SELECT id::text, username, display_name, avatar_id, password_hash, sound_muted, active_deck_id::text, created_at, updated_at
			FROM users
			WHERE id = $1::uuid
		`, userID).Scan(
			&u.ID, &u.Username, &u.DisplayName, &u.AvatarID, &u.PasswordHash, &u.SoundMuted, &activeDeckID, &u.CreatedAt, &u.UpdatedAt,
		)
	})
	if err != nil {
		return nil, err
	}
	if activeDeckID != nil {
		u.ActiveDeckID = *activeDeckID
	}
	return &u, nil
}

func (s *PostgresStore) UpdateUserProfile(ctx context.Context, userID, displayName, avatarID string, soundMuted bool) (*User, error) {
	var u User
	var activeDeckID *string
	err := s.withRetry(ctx, func(qctx context.Context) error {
		return s.pool.QueryRow(qctx, `
			UPDATE users
			SET display_name = $2, avatar_id = $3, sound_muted = $4, updated_at = NOW()
			WHERE id = $1::uuid
			RETURNING id::text, username, display_name, avatar_id, password_hash, sound_muted, active_deck_id::text, created_at, updated_at
		`, userID, displayName, avatarID, soundMuted).Scan(
			&u.ID, &u.Username, &u.DisplayName, &u.AvatarID, &u.PasswordHash, &u.SoundMuted, &activeDeckID, &u.CreatedAt, &u.UpdatedAt,
		)
	})
	if err != nil {
		return nil, err
	}
	if activeDeckID != nil {
		u.ActiveDeckID = *activeDeckID
	}
	return &u, nil
}

func (s *PostgresStore) UpdateUserPassword(ctx context.Context, userID, passwordHash string) error {
	return s.withRetry(ctx, func(qctx context.Context) error {
		tag, err := s.pool.Exec(qctx, `UPDATE users SET password_hash = $2, updated_at = NOW() WHERE id = $1::uuid`, userID, passwordHash)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func (s *PostgresStore) DeleteUser(ctx context.Context, userID string) error {
	return s.withRetry(ctx, func(qctx context.Context) error {
		tag, err := s.pool.Exec(qctx, `DELETE FROM users WHERE id = $1::uuid`, userID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func (s *PostgresStore) CreateSession(ctx context.Context, session Session) error {
	if session.ID == "" {
		session.ID = uuid.New().String()
	}
	return s.withRetry(ctx, func(qctx context.Context) error {
		// Opportunistically purge expired sessions without needing a Neon-waking ticker.
		_, _ = s.pool.Exec(qctx, `DELETE FROM sessions WHERE expires_at < NOW()`)
		_, err := s.pool.Exec(qctx, `
			INSERT INTO sessions (id, user_id, token_hash, csrf_token_hash, created_at, expires_at, last_seen_at)
			VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7)
		`, session.ID, session.UserID, session.TokenHash, session.CSRFTokenHash, session.CreatedAt, session.ExpiresAt, session.LastSeenAt)
		return err
	})
}

func (s *PostgresStore) GetSessionByTokenHash(ctx context.Context, tokenHash []byte) (*Session, *User, error) {
	var sess Session
	var u User
	var activeDeckID *string
	err := s.withRetry(ctx, func(qctx context.Context) error {
		return s.pool.QueryRow(qctx, `
			SELECT
				s.id::text, s.user_id::text, s.token_hash, s.csrf_token_hash, s.created_at, s.expires_at, s.last_seen_at,
				u.id::text, u.username, u.display_name, u.avatar_id, u.password_hash, u.sound_muted, u.active_deck_id::text, u.created_at, u.updated_at
			FROM sessions s
			JOIN users u ON u.id = s.user_id
			WHERE s.token_hash = $1 AND s.expires_at > NOW()
		`, tokenHash).Scan(
			&sess.ID, &sess.UserID, &sess.TokenHash, &sess.CSRFTokenHash, &sess.CreatedAt, &sess.ExpiresAt, &sess.LastSeenAt,
			&u.ID, &u.Username, &u.DisplayName, &u.AvatarID, &u.PasswordHash, &u.SoundMuted, &activeDeckID, &u.CreatedAt, &u.UpdatedAt,
		)
	})
	if err != nil {
		return nil, nil, err
	}
	if activeDeckID != nil {
		u.ActiveDeckID = *activeDeckID
	}
	return &sess, &u, nil
}

func (s *PostgresStore) DeleteSessionByTokenHash(ctx context.Context, tokenHash []byte) error {
	return s.withRetry(ctx, func(qctx context.Context) error {
		_, err := s.pool.Exec(qctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash)
		return err
	})
}

func (s *PostgresStore) DeleteUserSessions(ctx context.Context, userID string) error {
	return s.withRetry(ctx, func(qctx context.Context) error {
		_, err := s.pool.Exec(qctx, `DELETE FROM sessions WHERE user_id = $1::uuid`, userID)
		return err
	})
}

func (s *PostgresStore) ListUnusedRecoveryCodes(ctx context.Context, userID string) ([]RecoveryCodeRecord, error) {
	var out []RecoveryCodeRecord
	err := s.withRetry(ctx, func(qctx context.Context) error {
		rows, err := s.pool.Query(qctx, `
			SELECT id::text, user_id::text, code_prefix, code_hash, used_at
			FROM recovery_codes
			WHERE user_id = $1::uuid AND used_at IS NULL
		`, userID)
		if err != nil {
			return err
		}
		defer rows.Close()
		out = nil
		for rows.Next() {
			var r RecoveryCodeRecord
			if err := rows.Scan(&r.ID, &r.UserID, &r.CodePrefix, &r.CodeHash, &r.UsedAt); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

func (s *PostgresStore) ConsumeRecoveryCodeAndRotatePassword(ctx context.Context, userID, codeID, newPasswordHash string) error {
	return s.withRetry(ctx, func(qctx context.Context) error {
		tx, err := s.pool.Begin(qctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(qctx)

		tag, err := tx.Exec(qctx, `
			UPDATE recovery_codes SET used_at = NOW()
			WHERE id = $1::uuid AND user_id = $2::uuid AND used_at IS NULL
		`, codeID, userID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrInvalidRecovery
		}
		if _, err := tx.Exec(qctx, `UPDATE users SET password_hash = $2, updated_at = NOW() WHERE id = $1::uuid`, userID, newPasswordHash); err != nil {
			return err
		}
		if _, err := tx.Exec(qctx, `DELETE FROM sessions WHERE user_id = $1::uuid`, userID); err != nil {
			return err
		}
		return tx.Commit(qctx)
	})
}

func (s *PostgresStore) ReplaceRecoveryCodes(ctx context.Context, userID string, codes []RecoveryCodeRecord) error {
	now := time.Now().UTC()
	return s.withRetry(ctx, func(qctx context.Context) error {
		tx, err := s.pool.Begin(qctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(qctx)

		if _, err := tx.Exec(qctx, `DELETE FROM recovery_codes WHERE user_id = $1::uuid`, userID); err != nil {
			return err
		}
		for _, rc := range codes {
			id := rc.ID
			if id == "" {
				id = uuid.New().String()
			}
			if _, err := tx.Exec(qctx, `
				INSERT INTO recovery_codes (id, user_id, code_prefix, code_hash, created_at)
				VALUES ($1::uuid, $2::uuid, $3, $4, $5)
			`, id, userID, rc.CodePrefix, rc.CodeHash, now); err != nil {
				return err
			}
		}
		return tx.Commit(qctx)
	})
}

func expandDeckCards(counts map[string]int) []string {
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, 40)
	for _, k := range keys {
		for i := 0; i < counts[k]; i++ {
			out = append(out, k)
		}
	}
	return out
}

func countCards(cards []string) map[string]int {
	m := make(map[string]int, len(cards))
	for _, c := range cards {
		m[c]++
	}
	return m
}

func (s *PostgresStore) ListDecks(ctx context.Context, userID string) ([]SavedDeck, string, error) {
	var decks []SavedDeck
	var activeID string
	err := s.withRetry(ctx, func(qctx context.Context) error {
		var activePtr *string
		if err := s.pool.QueryRow(qctx, `SELECT active_deck_id::text FROM users WHERE id = $1::uuid`, userID).Scan(&activePtr); err != nil {
			return err
		}
		if activePtr != nil {
			activeID = *activePtr
		}

		rows, err := s.pool.Query(qctx, `
			SELECT d.id::text, d.name, d.created_at, d.updated_at, c.card_uid, c.quantity
			FROM saved_decks d
			LEFT JOIN saved_deck_cards c ON c.deck_id = d.id
			WHERE d.user_id = $1::uuid
			ORDER BY d.updated_at DESC, d.id ASC, c.card_uid ASC
		`, userID)
		if err != nil {
			return err
		}
		defer rows.Close()

		byID := make(map[string]*SavedDeck)
		var order []string
		for rows.Next() {
			var id, name string
			var createdAt, updatedAt time.Time
			var cardUID *string
			var qty *int
			if err := rows.Scan(&id, &name, &createdAt, &updatedAt, &cardUID, &qty); err != nil {
				return err
			}
			d, ok := byID[id]
			if !ok {
				d = &SavedDeck{
					ID:        id,
					UserID:    userID,
					Name:      name,
					Cards:     []string{},
					CreatedAt: createdAt,
					UpdatedAt: updatedAt,
				}
				byID[id] = d
				order = append(order, id)
			}
			if cardUID != nil && qty != nil {
				for i := 0; i < *qty; i++ {
					d.Cards = append(d.Cards, *cardUID)
				}
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}
		decks = make([]SavedDeck, 0, len(order))
		for _, id := range order {
			decks = append(decks, *byID[id])
		}
		return nil
	})
	return decks, activeID, err
}

func (s *PostgresStore) CreateDeck(ctx context.Context, userID, name string, cards []string, maxDecks int, activate bool) (*SavedDeck, error) {
	deckID := uuid.New().String()
	now := time.Now().UTC()
	counts := countCards(cards)
	deck := SavedDeck{
		ID:        deckID,
		UserID:    userID,
		Name:      name,
		Cards:     append([]string(nil), cards...),
		CreatedAt: now,
		UpdatedAt: now,
	}

	err := s.withRetry(ctx, func(qctx context.Context) error {
		tx, err := s.pool.Begin(qctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(qctx)

		var existing int
		if err := tx.QueryRow(qctx, `SELECT COUNT(*) FROM saved_decks WHERE user_id = $1::uuid`, userID).Scan(&existing); err != nil {
			return err
		}
		if maxDecks > 0 && existing >= maxDecks {
			return ErrDeckLimitReached
		}

		if _, err := tx.Exec(qctx, `
			INSERT INTO saved_decks (id, user_id, name, created_at, updated_at)
			VALUES ($1::uuid, $2::uuid, $3, $4, $5)
		`, deckID, userID, name, now, now); err != nil {
			return err
		}

		for uid, qty := range counts {
			if _, err := tx.Exec(qctx, `
				INSERT INTO saved_deck_cards (deck_id, card_uid, quantity)
				VALUES ($1::uuid, $2, $3)
			`, deckID, uid, qty); err != nil {
				return err
			}
		}

		if activate {
			if _, err := tx.Exec(qctx, `UPDATE users SET active_deck_id = $2::uuid, updated_at = NOW() WHERE id = $1::uuid`, userID, deckID); err != nil {
				return err
			}
		}
		return tx.Commit(qctx)
	})
	if err != nil {
		return nil, err
	}
	return &deck, nil
}

func (s *PostgresStore) UpdateDeck(ctx context.Context, userID, deckID, name string, cards []string) (*SavedDeck, error) {
	now := time.Now().UTC()
	counts := countCards(cards)
	var updated SavedDeck

	err := s.withRetry(ctx, func(qctx context.Context) error {
		tx, err := s.pool.Begin(qctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(qctx)

		var createdAt time.Time
		err = tx.QueryRow(qctx, `
			UPDATE saved_decks SET name = $3, updated_at = $4
			WHERE id = $1::uuid AND user_id = $2::uuid
			RETURNING created_at
		`, deckID, userID, name, now).Scan(&createdAt)
		if err != nil {
			return err
		}

		if _, err := tx.Exec(qctx, `DELETE FROM saved_deck_cards WHERE deck_id = $1::uuid`, deckID); err != nil {
			return err
		}
		for uid, qty := range counts {
			if _, err := tx.Exec(qctx, `
				INSERT INTO saved_deck_cards (deck_id, card_uid, quantity)
				VALUES ($1::uuid, $2, $3)
			`, deckID, uid, qty); err != nil {
				return err
			}
		}

		updated = SavedDeck{
			ID:        deckID,
			UserID:    userID,
			Name:      name,
			Cards:     append([]string(nil), cards...),
			CreatedAt: createdAt,
			UpdatedAt: now,
		}
		return tx.Commit(qctx)
	})
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

func (s *PostgresStore) DeleteDeck(ctx context.Context, userID, deckID string) error {
	return s.withRetry(ctx, func(qctx context.Context) error {
		tx, err := s.pool.Begin(qctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(qctx)

		tag, err := tx.Exec(qctx, `DELETE FROM saved_decks WHERE id = $1::uuid AND user_id = $2::uuid`, deckID, userID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		if _, err := tx.Exec(qctx, `UPDATE users SET active_deck_id = NULL WHERE id = $1::uuid AND active_deck_id = $2::uuid`, userID, deckID); err != nil {
			return err
		}
		return tx.Commit(qctx)
	})
}

func (s *PostgresStore) SetActiveDeck(ctx context.Context, userID, deckID string) error {
	return s.withRetry(ctx, func(qctx context.Context) error {
		if deckID == "" {
			_, err := s.pool.Exec(qctx, `UPDATE users SET active_deck_id = NULL, updated_at = NOW() WHERE id = $1::uuid`, userID)
			return err
		}
		var exists bool
		if err := s.pool.QueryRow(qctx, `SELECT EXISTS(SELECT 1 FROM saved_decks WHERE id = $1::uuid AND user_id = $2::uuid)`, deckID, userID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		_, err := s.pool.Exec(qctx, `UPDATE users SET active_deck_id = $2::uuid, updated_at = NOW() WHERE id = $1::uuid`, userID, deckID)
		return err
	})
}

func deckSignature(name string, cards []string) string {
	sorted := append([]string(nil), cards...)
	sort.Strings(sorted)
	return strings.ToLower(strings.TrimSpace(name)) + "|" + strings.Join(sorted, ",")
}

func (s *PostgresStore) MigrateLocalData(ctx context.Context, userID string, input LocalMigrationInput) (*LocalMigrationResult, error) {
	res := &LocalMigrationResult{}
	existingDecks, _, err := s.ListDecks(ctx, userID)
	if err != nil {
		return nil, err
	}
	existingSigs := make(map[string]bool, len(existingDecks))
	for _, d := range existingDecks {
		existingSigs[deckSignature(d.Name, d.Cards)] = true
	}

	err = s.withRetry(ctx, func(qctx context.Context) error {
		tx, err := s.pool.Begin(qctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(qctx)

		currentCount := len(existingDecks)
		now := time.Now().UTC()
		for _, d := range input.Decks {
			sig := deckSignature(d.Name, d.Cards)
			if existingSigs[sig] {
				res.SkippedDecks++
				continue
			}
			if input.MaxDecks > 0 && currentCount >= input.MaxDecks {
				res.SkippedDecks++
				continue
			}
			deckID := uuid.New().String()
			if _, err := tx.Exec(qctx, `
				INSERT INTO saved_decks (id, user_id, name, created_at, updated_at)
				VALUES ($1::uuid, $2::uuid, $3, $4, $5)
			`, deckID, userID, d.Name, now, now); err != nil {
				return err
			}
			for uid, qty := range countCards(d.Cards) {
				if _, err := tx.Exec(qctx, `
					INSERT INTO saved_deck_cards (deck_id, card_uid, quantity)
					VALUES ($1::uuid, $2, $3)
				`, deckID, uid, qty); err != nil {
					return err
				}
			}
			existingSigs[sig] = true
			currentCount++
			res.ImportedDecks++
		}

		if input.DisplayName != "" || input.AvatarID != "" {
			if input.DisplayName != "" && input.AvatarID != "" {
				if _, err := tx.Exec(qctx, `UPDATE users SET display_name = $2, avatar_id = $3, updated_at = NOW() WHERE id = $1::uuid`, userID, input.DisplayName, input.AvatarID); err != nil {
					return err
				}
			} else if input.DisplayName != "" {
				if _, err := tx.Exec(qctx, `UPDATE users SET display_name = $2, updated_at = NOW() WHERE id = $1::uuid`, userID, input.DisplayName); err != nil {
					return err
				}
			} else {
				if _, err := tx.Exec(qctx, `UPDATE users SET avatar_id = $2, updated_at = NOW() WHERE id = $1::uuid`, userID, input.AvatarID); err != nil {
					return err
				}
			}
			res.ProfileUpdated = true
		}

		for _, lessonID := range input.CompletedLessons {
			if _, err := tx.Exec(qctx, `
				INSERT INTO tutorial_progress (user_id, lesson_id, completed, completed_at, updated_at)
				VALUES ($1::uuid, $2, TRUE, NOW(), NOW())
				ON CONFLICT (user_id, lesson_id) DO UPDATE SET completed = TRUE, completed_at = COALESCE(tutorial_progress.completed_at, NOW()), updated_at = NOW()
			`, userID, lessonID); err != nil {
				return err
			}
			res.ImportedLessons++
		}

		return tx.Commit(qctx)
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

func (s *PostgresStore) ListTutorialProgress(ctx context.Context, userID string) ([]TutorialLessonState, error) {
	var out []TutorialLessonState
	err := s.withRetry(ctx, func(qctx context.Context) error {
		rows, err := s.pool.Query(qctx, `
			SELECT lesson_id, completed, completed_at
			FROM tutorial_progress
			WHERE user_id = $1::uuid
			ORDER BY lesson_id ASC
		`, userID)
		if err != nil {
			return err
		}
		defer rows.Close()
		out = nil
		for rows.Next() {
			var item TutorialLessonState
			if err := rows.Scan(&item.LessonID, &item.Completed, &item.CompletedAt); err != nil {
				return err
			}
			out = append(out, item)
		}
		return rows.Err()
	})
	return out, err
}

func (s *PostgresStore) SetTutorialLesson(ctx context.Context, userID, lessonID string, completed bool) error {
	return s.withRetry(ctx, func(qctx context.Context) error {
		if completed {
			_, err := s.pool.Exec(qctx, `
				INSERT INTO tutorial_progress (user_id, lesson_id, completed, completed_at, updated_at)
				VALUES ($1::uuid, $2, TRUE, NOW(), NOW())
				ON CONFLICT (user_id, lesson_id) DO UPDATE SET completed = TRUE, completed_at = COALESCE(tutorial_progress.completed_at, NOW()), updated_at = NOW()
			`, userID, lessonID)
			return err
		}
		_, err := s.pool.Exec(qctx, `
			INSERT INTO tutorial_progress (user_id, lesson_id, completed, completed_at, updated_at)
			VALUES ($1::uuid, $2, FALSE, NULL, NOW())
			ON CONFLICT (user_id, lesson_id) DO UPDATE SET completed = FALSE, completed_at = NULL, updated_at = NOW()
		`, userID, lessonID)
		return err
	})
}

func (s *PostgresStore) RecordMatchResult(ctx context.Context, record MatchHistoryRecord, maxHistory int) error {
	if maxHistory <= 0 {
		maxHistory = 10
	}
	return s.withRetry(ctx, func(qctx context.Context) error {
		tx, err := s.pool.Begin(qctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(qctx)

		// Deduplicate atomically by match_id: only the first insert updates stats.
		tag, err := tx.Exec(qctx, `
			INSERT INTO match_records (match_id, format, category, outcome_type, winner_team, turns, duration_seconds, started_at, ended_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (match_id) DO NOTHING
		`, record.MatchID, record.Format, record.Category, record.OutcomeType, record.WinnerTeam, record.Turns, record.DurationSeconds, record.StartedAt, record.EndedAt)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return tx.Commit(qctx)
		}

		accountIDs := make([]string, 0, len(record.Participants))
		for _, p := range record.Participants {
			var accPtr *string
			if strings.TrimSpace(p.AccountID) != "" {
				acc := p.AccountID
				accPtr = &acc
				accountIDs = append(accountIDs, acc)
			}
			if _, err := tx.Exec(qctx, `
				INSERT INTO match_participants (match_id, seat, team, participant_uid, account_id, username, avatar_id, is_bot, bot_difficulty, deck_name, personal_result, eliminated, hidden_by_user)
				VALUES ($1, $2, $3, $4, $5::uuid, $6, $7, $8, $9, $10, $11, $12, FALSE)
			`, record.MatchID, p.Seat, p.Team, p.ParticipantUID, accPtr, p.Username, p.AvatarID, p.IsBot, p.BotDifficulty, p.DeckName, p.PersonalResult, p.Eliminated); err != nil {
				return err
			}

			if accPtr != nil && record.OutcomeType != "no_contest" && p.PersonalResult != "no_contest" {
				winInc, lossInc := 0, 0
				if p.PersonalResult == "victory" {
					winInc = 1
				} else if p.PersonalResult == "defeat" || p.PersonalResult == "forfeit" {
					lossInc = 1
				}
				if _, err := tx.Exec(qctx, `
					INSERT INTO player_statistics (account_id, category, wins, losses, completed, updated_at)
					VALUES ($1::uuid, $2, $3, $4, 1, NOW())
					ON CONFLICT (account_id, category) DO UPDATE
					SET wins = player_statistics.wins + EXCLUDED.wins,
						losses = player_statistics.losses + EXCLUDED.losses,
						completed = player_statistics.completed + 1,
						updated_at = NOW()
				`, *accPtr, record.Category, winInc, lossInc); err != nil {
					return err
				}
			}
		}

		// Keep at most maxHistory visible matches per registered user.
		for _, accID := range accountIDs {
			if _, err := tx.Exec(qctx, `
				UPDATE match_participants mp
				SET hidden_by_user = TRUE
				WHERE mp.account_id = $1::uuid
				  AND mp.hidden_by_user = FALSE
				  AND mp.match_id NOT IN (
					SELECT mp2.match_id
					FROM match_participants mp2
					JOIN match_records mr2 ON mr2.match_id = mp2.match_id
					WHERE mp2.account_id = $1::uuid AND mp2.hidden_by_user = FALSE
					ORDER BY mr2.ended_at DESC, mr2.match_id DESC
					LIMIT $2
				  )
			`, accID, maxHistory); err != nil {
				return err
			}
		}

		// Prune orphaned match records no longer visible to any registered user.
		if _, err := tx.Exec(qctx, `
			DELETE FROM match_records mr
			WHERE NOT EXISTS (
				SELECT 1 FROM match_participants mp
				WHERE mp.match_id = mr.match_id
				  AND mp.account_id IS NOT NULL
				  AND mp.hidden_by_user = FALSE
			)
		`); err != nil {
			return err
		}

		return tx.Commit(qctx)
	})
}

func (s *PostgresStore) GetMatchHistoryAndStats(ctx context.Context, userID string, limit int) ([]MatchHistoryRecord, []PlayerStatsCategory, error) {
	if limit <= 0 || limit > 10 {
		limit = 10
	}
	var history []MatchHistoryRecord
	var stats []PlayerStatsCategory

	err := s.withRetry(ctx, func(qctx context.Context) error {
		rows, err := s.pool.Query(qctx, `
			SELECT mr.match_id, mr.format, mr.category, mr.outcome_type, mr.winner_team, mp.personal_result, mr.turns, mr.duration_seconds, mr.started_at, mr.ended_at
			FROM match_participants mp
			JOIN match_records mr ON mr.match_id = mp.match_id
			WHERE mp.account_id = $1::uuid AND mp.hidden_by_user = FALSE
			ORDER BY mr.ended_at DESC, mr.match_id DESC
			LIMIT $2
		`, userID, limit)
		if err != nil {
			return err
		}
		history = nil
		matchIDs := make([]string, 0, limit)
		for rows.Next() {
			var r MatchHistoryRecord
			if err := rows.Scan(&r.MatchID, &r.Format, &r.Category, &r.OutcomeType, &r.WinnerTeam, &r.PersonalResult, &r.Turns, &r.DurationSeconds, &r.StartedAt, &r.EndedAt); err != nil {
				rows.Close()
				return err
			}
			history = append(history, r)
			matchIDs = append(matchIDs, r.MatchID)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()

		if len(matchIDs) > 0 {
			pRows, err := s.pool.Query(qctx, `
				SELECT match_id, seat, team, participant_uid, username, avatar_id, is_bot, bot_difficulty, deck_name, personal_result, eliminated
				FROM match_participants
				WHERE match_id = ANY($1)
				ORDER BY seat ASC
			`, matchIDs)
			if err != nil {
				return err
			}
			byMatch := make(map[string][]MatchParticipantRecord, len(matchIDs))
			for pRows.Next() {
				var mID string
				var p MatchParticipantRecord
				if err := pRows.Scan(&mID, &p.Seat, &p.Team, &p.ParticipantUID, &p.Username, &p.AvatarID, &p.IsBot, &p.BotDifficulty, &p.DeckName, &p.PersonalResult, &p.Eliminated); err != nil {
					pRows.Close()
					return err
				}
				byMatch[mID] = append(byMatch[mID], p)
			}
			if err := pRows.Err(); err != nil {
				pRows.Close()
				return err
			}
			pRows.Close()
			for i := range history {
				history[i].Participants = byMatch[history[i].MatchID]
			}
		}

		sRows, err := s.pool.Query(qctx, `
			SELECT category, wins, losses, completed
			FROM player_statistics
			WHERE account_id = $1::uuid
			ORDER BY category ASC
		`, userID)
		if err != nil {
			return err
		}
		defer sRows.Close()
		stats = nil
		for sRows.Next() {
			var st PlayerStatsCategory
			if err := sRows.Scan(&st.Category, &st.Wins, &st.Losses, &st.Completed); err != nil {
				return err
			}
			totalDecided := st.Wins + st.Losses
			if totalDecided > 0 {
				st.WinRate = float64(st.Wins) * 100 / float64(totalDecided)
			}
			stats = append(stats, st)
		}
		return sRows.Err()
	})
	return history, stats, err
}

func (s *PostgresStore) ClearPersonalMatchHistory(ctx context.Context, userID string) error {
	return s.withRetry(ctx, func(qctx context.Context) error {
		tx, err := s.pool.Begin(qctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(qctx)

		if _, err := tx.Exec(qctx, `
			UPDATE match_participants SET hidden_by_user = TRUE
			WHERE account_id = $1::uuid AND hidden_by_user = FALSE
		`, userID); err != nil {
			return err
		}
		if _, err := tx.Exec(qctx, `
			DELETE FROM match_records mr
			WHERE NOT EXISTS (
				SELECT 1 FROM match_participants mp
				WHERE mp.match_id = mr.match_id
				  AND mp.account_id IS NOT NULL
				  AND mp.hidden_by_user = FALSE
			)
		`); err != nil {
			return err
		}
		return tx.Commit(qctx)
	})
}
