package db

import (
	"bytes"
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// MemoryStore implements Store in memory for unit tests when no local PostgreSQL
// server is running. Production and Postgres integration tests use PostgresStore.
type MemoryStore struct {
	mu        sync.Mutex
	users     map[string]*User
	byName    map[string]string
	sessions  map[string]*Session
	recovery  map[string][]RecoveryCodeRecord
	decks     map[string]map[string]*SavedDeck
	tutorials map[string]map[string]TutorialLessonState
	matches   map[string]*MatchHistoryRecord
	hidden    map[string]map[string]bool
	stats     map[string]map[string]*PlayerStatsCategory
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		users:     make(map[string]*User),
		byName:    make(map[string]string),
		sessions:  make(map[string]*Session),
		recovery:  make(map[string][]RecoveryCodeRecord),
		decks:     make(map[string]map[string]*SavedDeck),
		tutorials: make(map[string]map[string]TutorialLessonState),
		matches:   make(map[string]*MatchHistoryRecord),
		hidden:    make(map[string]map[string]bool),
		stats:     make(map[string]map[string]*PlayerStatsCategory),
	}
}

func (m *MemoryStore) Close() {}

func (m *MemoryStore) Ping(context.Context) error { return nil }

func cloneUser(u *User) *User {
	if u == nil {
		return nil
	}
	cp := *u
	return &cp
}

func (m *MemoryStore) CreateUser(_ context.Context, user User, recoveryCodes []RecoveryCodeRecord) (*User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	lower := strings.ToLower(user.Username)
	if _, exists := m.byName[lower]; exists {
		return nil, ErrUsernameTaken
	}
	if user.ID == "" {
		user.ID = uuid.New().String()
	}
	now := time.Now().UTC()
	user.CreatedAt = now
	user.UpdatedAt = now
	m.users[user.ID] = cloneUser(&user)
	m.byName[lower] = user.ID
	codes := make([]RecoveryCodeRecord, len(recoveryCodes))
	for i, rc := range recoveryCodes {
		if rc.ID == "" {
			rc.ID = uuid.New().String()
		}
		rc.UserID = user.ID
		codes[i] = rc
	}
	m.recovery[user.ID] = codes
	return cloneUser(&user), nil
}

func (m *MemoryStore) GetUserByUsername(_ context.Context, username string) (*User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id, ok := m.byName[strings.ToLower(username)]
	if !ok {
		return nil, ErrNotFound
	}
	return cloneUser(m.users[id]), nil
}

func (m *MemoryStore) GetUserByID(_ context.Context, userID string) (*User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[userID]
	if !ok {
		return nil, ErrNotFound
	}
	return cloneUser(u), nil
}

func (m *MemoryStore) UpdateUserProfile(_ context.Context, userID, displayName, avatarID string, soundMuted bool) (*User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[userID]
	if !ok {
		return nil, ErrNotFound
	}
	u.DisplayName = displayName
	u.AvatarID = avatarID
	u.SoundMuted = soundMuted
	u.UpdatedAt = time.Now().UTC()
	return cloneUser(u), nil
}

func (m *MemoryStore) UpdateUserPassword(_ context.Context, userID, passwordHash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[userID]
	if !ok {
		return ErrNotFound
	}
	u.PasswordHash = passwordHash
	u.UpdatedAt = time.Now().UTC()
	return nil
}

func (m *MemoryStore) DeleteUser(_ context.Context, userID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[userID]
	if !ok {
		return ErrNotFound
	}
	delete(m.byName, strings.ToLower(u.Username))
	delete(m.users, userID)
	delete(m.recovery, userID)
	delete(m.decks, userID)
	delete(m.tutorials, userID)
	delete(m.hidden, userID)
	delete(m.stats, userID)
	for sid, sess := range m.sessions {
		if sess.UserID == userID {
			delete(m.sessions, sid)
		}
	}
	return nil
}

func (m *MemoryStore) CreateSession(_ context.Context, session Session) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if session.ID == "" {
		session.ID = uuid.New().String()
	}
	now := time.Now().UTC()
	for sid, existing := range m.sessions {
		if existing.ExpiresAt.Before(now) {
			delete(m.sessions, sid)
		}
	}
	cp := session
	cp.TokenHash = append([]byte(nil), session.TokenHash...)
	cp.CSRFTokenHash = append([]byte(nil), session.CSRFTokenHash...)
	m.sessions[cp.ID] = &cp
	return nil
}

func (m *MemoryStore) GetSessionByTokenHash(_ context.Context, tokenHash []byte) (*Session, *User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UTC()
	for _, s := range m.sessions {
		if bytes.Equal(s.TokenHash, tokenHash) && s.ExpiresAt.After(now) {
			u, ok := m.users[s.UserID]
			if !ok {
				return nil, nil, ErrNotFound
			}
			sc := *s
			return &sc, cloneUser(u), nil
		}
	}
	return nil, nil, ErrNotFound
}

func (m *MemoryStore) DeleteSessionByTokenHash(_ context.Context, tokenHash []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for sid, s := range m.sessions {
		if bytes.Equal(s.TokenHash, tokenHash) {
			delete(m.sessions, sid)
		}
	}
	return nil
}

func (m *MemoryStore) DeleteUserSessions(_ context.Context, userID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for sid, s := range m.sessions {
		if s.UserID == userID {
			delete(m.sessions, sid)
		}
	}
	return nil
}

func (m *MemoryStore) ListUnusedRecoveryCodes(_ context.Context, userID string) ([]RecoveryCodeRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []RecoveryCodeRecord
	for _, rc := range m.recovery[userID] {
		if rc.UsedAt == nil {
			out = append(out, rc)
		}
	}
	return out, nil
}

func (m *MemoryStore) ConsumeRecoveryCodeAndRotatePassword(_ context.Context, userID, codeID, newPasswordHash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[userID]
	if !ok {
		return ErrNotFound
	}
	codes := m.recovery[userID]
	found := false
	now := time.Now().UTC()
	for i := range codes {
		if codes[i].ID == codeID && codes[i].UsedAt == nil {
			codes[i].UsedAt = &now
			found = true
			break
		}
	}
	if !found {
		return ErrInvalidRecovery
	}
	u.PasswordHash = newPasswordHash
	u.UpdatedAt = now
	for sid, s := range m.sessions {
		if s.UserID == userID {
			delete(m.sessions, sid)
		}
	}
	return nil
}

func (m *MemoryStore) ReplaceRecoveryCodes(_ context.Context, userID string, codes []RecoveryCodeRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	next := make([]RecoveryCodeRecord, len(codes))
	for i, rc := range codes {
		if rc.ID == "" {
			rc.ID = uuid.New().String()
		}
		rc.UserID = userID
		next[i] = rc
	}
	m.recovery[userID] = next
	return nil
}

func (m *MemoryStore) ListDecks(_ context.Context, userID string) ([]SavedDeck, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[userID]
	if !ok {
		return nil, "", ErrNotFound
	}
	out := make([]SavedDeck, 0, len(m.decks[userID]))
	for _, d := range m.decks[userID] {
		cp := *d
		cp.Cards = append([]string(nil), d.Cards...)
		out = append(out, cp)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].UpdatedAt.Equal(out[j].UpdatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].UpdatedAt.After(out[j].UpdatedAt)
	})
	return out, u.ActiveDeckID, nil
}

func (m *MemoryStore) CreateDeck(_ context.Context, userID, name string, cards []string, maxDecks int, activate bool) (*SavedDeck, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[userID]
	if !ok {
		return nil, ErrNotFound
	}
	if m.decks[userID] == nil {
		m.decks[userID] = make(map[string]*SavedDeck)
	}
	if maxDecks > 0 && len(m.decks[userID]) >= maxDecks {
		return nil, ErrDeckLimitReached
	}
	now := time.Now().UTC()
	d := &SavedDeck{
		ID:        uuid.New().String(),
		UserID:    userID,
		Name:      name,
		Cards:     append([]string(nil), cards...),
		CreatedAt: now,
		UpdatedAt: now,
	}
	m.decks[userID][d.ID] = d
	if activate {
		u.ActiveDeckID = d.ID
	}
	cp := *d
	cp.Cards = append([]string(nil), d.Cards...)
	return &cp, nil
}

func (m *MemoryStore) UpdateDeck(_ context.Context, userID, deckID, name string, cards []string) (*SavedDeck, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d := m.decks[userID][deckID]
	if d == nil {
		return nil, ErrNotFound
	}
	d.Name = name
	d.Cards = append([]string(nil), cards...)
	d.UpdatedAt = time.Now().UTC()
	cp := *d
	cp.Cards = append([]string(nil), d.Cards...)
	return &cp, nil
}

func (m *MemoryStore) DeleteDeck(_ context.Context, userID, deckID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.decks[userID][deckID] == nil {
		return ErrNotFound
	}
	delete(m.decks[userID], deckID)
	if u := m.users[userID]; u != nil && u.ActiveDeckID == deckID {
		u.ActiveDeckID = ""
	}
	return nil
}

func (m *MemoryStore) SetActiveDeck(_ context.Context, userID, deckID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[userID]
	if !ok {
		return ErrNotFound
	}
	if deckID != "" && m.decks[userID][deckID] == nil {
		return ErrNotFound
	}
	u.ActiveDeckID = deckID
	return nil
}

func (m *MemoryStore) MigrateLocalData(_ context.Context, userID string, input LocalMigrationInput) (*LocalMigrationResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[userID]
	if !ok {
		return nil, ErrNotFound
	}
	if m.decks[userID] == nil {
		m.decks[userID] = make(map[string]*SavedDeck)
	}
	sigs := make(map[string]bool)
	for _, d := range m.decks[userID] {
		sigs[deckSignature(d.Name, d.Cards)] = true
	}
	res := &LocalMigrationResult{}
	now := time.Now().UTC()
	for _, d := range input.Decks {
		sig := deckSignature(d.Name, d.Cards)
		if sigs[sig] || (input.MaxDecks > 0 && len(m.decks[userID]) >= input.MaxDecks) {
			res.SkippedDecks++
			continue
		}
		nd := &SavedDeck{
			ID:        uuid.New().String(),
			UserID:    userID,
			Name:      d.Name,
			Cards:     append([]string(nil), d.Cards...),
			CreatedAt: now,
			UpdatedAt: now,
		}
		m.decks[userID][nd.ID] = nd
		sigs[sig] = true
		res.ImportedDecks++
	}
	if input.DisplayName != "" {
		u.DisplayName = input.DisplayName
		res.ProfileUpdated = true
	}
	if input.AvatarID != "" {
		u.AvatarID = input.AvatarID
		res.ProfileUpdated = true
	}
	if m.tutorials[userID] == nil {
		m.tutorials[userID] = make(map[string]TutorialLessonState)
	}
	for _, lesson := range input.CompletedLessons {
		t := now
		m.tutorials[userID][lesson] = TutorialLessonState{LessonID: lesson, Completed: true, CompletedAt: &t}
		res.ImportedLessons++
	}
	return res, nil
}

func (m *MemoryStore) ListTutorialProgress(_ context.Context, userID string) ([]TutorialLessonState, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]TutorialLessonState, 0, len(m.tutorials[userID]))
	for _, st := range m.tutorials[userID] {
		out = append(out, st)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LessonID < out[j].LessonID })
	return out, nil
}

func (m *MemoryStore) SetTutorialLesson(_ context.Context, userID, lessonID string, completed bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.tutorials[userID] == nil {
		m.tutorials[userID] = make(map[string]TutorialLessonState)
	}
	var completedAt *time.Time
	if completed {
		now := time.Now().UTC()
		completedAt = &now
	}
	m.tutorials[userID][lessonID] = TutorialLessonState{
		LessonID:    lessonID,
		Completed:   completed,
		CompletedAt: completedAt,
	}
	return nil
}

func (m *MemoryStore) RecordMatchResult(_ context.Context, record MatchHistoryRecord, maxHistory int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.matches[record.MatchID] != nil {
		return nil
	}
	cp := record
	cp.Participants = append([]MatchParticipantRecord(nil), record.Participants...)
	m.matches[record.MatchID] = &cp

	for _, p := range cp.Participants {
		if p.AccountID == "" {
			continue
		}
		if record.OutcomeType != "no_contest" && p.PersonalResult != "no_contest" {
			if m.stats[p.AccountID] == nil {
				m.stats[p.AccountID] = make(map[string]*PlayerStatsCategory)
			}
			st := m.stats[p.AccountID][record.Category]
			if st == nil {
				st = &PlayerStatsCategory{Category: record.Category}
				m.stats[p.AccountID][record.Category] = st
			}
			if p.PersonalResult == "victory" {
				st.Wins++
			} else if p.PersonalResult == "defeat" || p.PersonalResult == "forfeit" {
				st.Losses++
			}
			st.Completed++
		}
		if maxHistory > 0 {
			m.trimUserHistoryLocked(p.AccountID, maxHistory)
		}
	}
	return nil
}

func (m *MemoryStore) trimUserHistoryLocked(userID string, maxHistory int) {
	var userMatches []*MatchHistoryRecord
	for _, r := range m.matches {
		if m.hidden[userID][r.MatchID] {
			continue
		}
		for _, p := range r.Participants {
			if p.AccountID == userID {
				userMatches = append(userMatches, r)
				break
			}
		}
	}
	if len(userMatches) <= maxHistory {
		return
	}
	sort.Slice(userMatches, func(i, j int) bool {
		if userMatches[i].EndedAt.Equal(userMatches[j].EndedAt) {
			return userMatches[i].MatchID > userMatches[j].MatchID
		}
		return userMatches[i].EndedAt.After(userMatches[j].EndedAt)
	})
	if m.hidden[userID] == nil {
		m.hidden[userID] = make(map[string]bool)
	}
	for _, r := range userMatches[maxHistory:] {
		m.hidden[userID][r.MatchID] = true
	}
}

func (m *MemoryStore) GetMatchHistoryAndStats(_ context.Context, userID string, limit int) ([]MatchHistoryRecord, []PlayerStatsCategory, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if limit <= 0 || limit > 10 {
		limit = 10
	}
	var history []MatchHistoryRecord
	for _, r := range m.matches {
		if m.hidden[userID][r.MatchID] {
			continue
		}
		for _, p := range r.Participants {
			if p.AccountID == userID {
				cp := *r
				cp.PersonalResult = p.PersonalResult
				cp.Participants = append([]MatchParticipantRecord(nil), r.Participants...)
				history = append(history, cp)
				break
			}
		}
	}
	sort.Slice(history, func(i, j int) bool {
		if history[i].EndedAt.Equal(history[j].EndedAt) {
			return history[i].MatchID > history[j].MatchID
		}
		return history[i].EndedAt.After(history[j].EndedAt)
	})
	if len(history) > limit {
		history = history[:limit]
	}

	var stats []PlayerStatsCategory
	for _, st := range m.stats[userID] {
		cp := *st
		total := cp.Wins + cp.Losses
		if total > 0 {
			cp.WinRate = float64(cp.Wins) * 100 / float64(total)
		}
		stats = append(stats, cp)
	}
	sort.Slice(stats, func(i, j int) bool { return stats[i].Category < stats[j].Category })
	return history, stats, nil
}

func (m *MemoryStore) ClearPersonalMatchHistory(_ context.Context, userID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.hidden[userID] == nil {
		m.hidden[userID] = make(map[string]bool)
	}
	for id, r := range m.matches {
		for _, p := range r.Participants {
			if p.AccountID == userID {
				m.hidden[userID][id] = true
				break
			}
		}
	}
	return nil
}
