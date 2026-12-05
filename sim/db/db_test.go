package db

import (
	"context"
	"crypto/sha256"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
)

func testStores(t *testing.T) []struct {
	name  string
	store Store
} {
	t.Helper()
	stores := []struct {
		name  string
		store Store
	}{
		{name: "memory", store: NewMemoryStore()},
	}
	if dsn := os.Getenv("TEST_DATABASE_URL"); dsn != "" {
		pg, err := NewPostgresStore(context.Background(), dsn, dsn, 2)
		if err != nil {
			t.Fatalf("connect TEST_DATABASE_URL: %v", err)
		}
		t.Cleanup(pg.Close)
		stores = append(stores, struct {
			name  string
			store Store
		}{name: "postgres", store: pg})
	}
	return stores
}

func TestStoreUserSessionsDecksMigrationAndHistory(t *testing.T) {
	ctx := context.Background()
	for _, tc := range testStores(t) {
		t.Run(tc.name, func(t *testing.T) {
			store := tc.store
			suffix := uuid.New().String()[:8]
			username := "Player_" + suffix

			codes := []RecoveryCodeRecord{
				{ID: uuid.New().String(), CodePrefix: "ABCD", CodeHash: "hash-1"},
				{ID: uuid.New().String(), CodePrefix: "EFGH", CodeHash: "hash-2"},
			}
			u, err := store.CreateUser(ctx, User{
				Username:     username,
				DisplayName:  "Duelist " + suffix,
				AvatarID:     "default",
				PasswordHash: "$argon2id$test",
			}, codes)
			if err != nil {
				t.Fatalf("CreateUser: %v", err)
			}

			// Case-insensitive username uniqueness
			_, err = store.CreateUser(ctx, User{
				Username:     "player_" + suffix,
				DisplayName:  "Dup",
				AvatarID:     "default",
				PasswordHash: "$argon2id$test",
			}, nil)
			if !errors.Is(err, ErrUsernameTaken) {
				t.Fatalf("expected ErrUsernameTaken, got %v", err)
			}

			// Session create, lookup, revoke
			rawTok := sha256.Sum256([]byte("tok-" + suffix))
			csrfTok := sha256.Sum256([]byte("csrf-" + suffix))
			err = store.CreateSession(ctx, Session{
				UserID:        u.ID,
				TokenHash:     rawTok[:],
				CSRFTokenHash: csrfTok[:],
				CreatedAt:     time.Now().UTC(),
				ExpiresAt:     time.Now().UTC().Add(time.Hour),
				LastSeenAt:    time.Now().UTC(),
			})
			if err != nil {
				t.Fatalf("CreateSession: %v", err)
			}
			sess, gotUser, err := store.GetSessionByTokenHash(ctx, rawTok[:])
			if err != nil || sess == nil || gotUser.ID != u.ID {
				t.Fatalf("GetSessionByTokenHash: %v", err)
			}

			// Recovery code consumes and rotates password + revokes sessions
			if err := store.ConsumeRecoveryCodeAndRotatePassword(ctx, u.ID, codes[0].ID, "$argon2id$rotated"); err != nil {
				t.Fatalf("ConsumeRecoveryCodeAndRotatePassword: %v", err)
			}
			if _, _, err := store.GetSessionByTokenHash(ctx, rawTok[:]); !errors.Is(err, ErrNotFound) {
				t.Fatalf("expected session revoked after recovery, got %v", err)
			}

			// Deck creation and duplicate-safe migration (10 distinct cards x 4 copies = 40)
			cards40 := make([]string, 0, 40)
			for c := 0; c < 10; c++ {
				uid := "5370bad9-1260-455e-8120-ea89badc7ea" + string(rune('a'+c))
				for copyIdx := 0; copyIdx < 4; copyIdx++ {
					cards40 = append(cards40, uid)
				}
			}
			d1, err := store.CreateDeck(ctx, u.ID, "Starter", cards40, 30, true)
			if err != nil {
				t.Fatalf("CreateDeck: %v", err)
			}
			migRes, err := store.MigrateLocalData(ctx, u.ID, LocalMigrationInput{
				Decks: []SavedDeck{
					{Name: "Starter", Cards: cards40},
					{Name: "Second", Cards: cards40},
				},
				CompletedLessons: []string{"lesson-1", "lesson-2"},
				MaxDecks:         30,
			})
			if err != nil {
				t.Fatalf("MigrateLocalData: %v", err)
			}
			if migRes.ImportedDecks != 1 || migRes.SkippedDecks != 1 {
				t.Fatalf("unexpected migration counts: %+v", migRes)
			}
			decks, activeID, err := store.ListDecks(ctx, u.ID)
			if err != nil || len(decks) != 2 || activeID != d1.ID {
				t.Fatalf("ListDecks: len=%d active=%s err=%v", len(decks), activeID, err)
			}

			// Match history retention (max 10) + duplicate prevention + clear without wiping stats
			now := time.Now().UTC()
			for i := 0; i < 12; i++ {
				mID := "match-" + suffix + "-" + string(rune('a'+i))
				rec := MatchHistoryRecord{
					MatchID:         mID,
					Format:          "1v1",
					Category:        "pvp_1v1",
					OutcomeType:     "normal",
					WinnerTeam:      0,
					Turns:           6 + i,
					DurationSeconds: 120,
					StartedAt:       now.Add(time.Duration(i) * time.Minute),
					EndedAt:         now.Add(time.Duration(i)*time.Minute + 2*time.Minute),
					Participants: []MatchParticipantRecord{
						{Seat: 1, Team: 0, ParticipantUID: "u1", AccountID: u.ID, Username: u.DisplayName, AvatarID: u.AvatarID, PersonalResult: "victory"},
						{Seat: 2, Team: 1, ParticipantUID: "u2", Username: "Rival", AvatarID: "default", PersonalResult: "defeat"},
					},
				}
				if err := store.RecordMatchResult(ctx, rec, 10); err != nil {
					t.Fatalf("RecordMatchResult %d: %v", i, err)
				}
				// Duplicate submit must be idempotent
				if err := store.RecordMatchResult(ctx, rec, 10); err != nil {
					t.Fatalf("RecordMatchResult dup %d: %v", i, err)
				}
			}

			history, stats, err := store.GetMatchHistoryAndStats(ctx, u.ID, 10)
			if err != nil {
				t.Fatalf("GetMatchHistoryAndStats: %v", err)
			}
			if len(history) != 10 {
				t.Fatalf("expected 10 retained history entries, got %d", len(history))
			}
			if len(stats) != 1 || stats[0].Wins != 12 || stats[0].Completed != 12 {
				t.Fatalf("unexpected stats: %+v", stats)
			}

			if err := store.ClearPersonalMatchHistory(ctx, u.ID); err != nil {
				t.Fatalf("ClearPersonalMatchHistory: %v", err)
			}
			history2, stats2, err := store.GetMatchHistoryAndStats(ctx, u.ID, 10)
			if err != nil {
				t.Fatalf("GetMatchHistoryAndStats after clear: %v", err)
			}
			if len(history2) != 0 {
				t.Fatalf("expected 0 visible history entries after clear, got %d", len(history2))
			}
			if len(stats2) != 1 || stats2[0].Wins != 12 {
				t.Fatalf("expected stats preserved after history clear, got %+v", stats2)
			}

			// Account deletion cleans up user
			if err := store.DeleteUser(ctx, u.ID); err != nil {
				t.Fatalf("DeleteUser: %v", err)
			}
			if _, err := store.GetUserByID(ctx, u.ID); !errors.Is(err, ErrNotFound) {
				t.Fatalf("expected ErrNotFound after delete, got %v", err)
			}
		})
	}
}
