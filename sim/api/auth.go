package api

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"duel-masters/db"

	"golang.org/x/crypto/argon2"
)

const (
	sessionCookieName = "dm_session"
	csrfCookieName    = "dm_csrf"
	sessionLifetime   = 14 * 24 * time.Hour
	minAuthUsername   = 3
	maxAuthUsername   = 24
	minPasswordRunes  = 15
	maxPasswordRunes  = 256
	recoveryCodeCount = 8

	argonTime    = 2
	argonMemory  = 32 * 1024
	argonThreads = 1
	argonKeyLen  = 32
	argonSaltLen = 16
)

const recoveryAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

type authManager struct {
	hashSem chan struct{}
}

func newAuthManager(concurrency int) *authManager {
	if concurrency <= 0 {
		concurrency = 2
	}
	return &authManager{hashSem: make(chan struct{}, concurrency)}
}

func (am *authManager) hashPassword(password string) (string, error) {
	am.hashSem <- struct{}{}
	defer func() { <-am.hashSem }()

	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	hash := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	b64Salt := base64.RawStdEncoding.EncodeToString(salt)
	b64Hash := base64.RawStdEncoding.EncodeToString(hash)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemory, argonTime, argonThreads, b64Salt, b64Hash), nil
}

func (am *authManager) verifyPassword(encodedHash, password string) bool {
	parts := strings.Split(encodedHash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false
	}
	var memory, timeCost uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &timeCost, &threads); err != nil {
		return false
	}
	if memory == 0 || memory > 256*1024 || timeCost == 0 || timeCost > 10 || threads == 0 || threads > 4 {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false
	}

	am.hashSem <- struct{}{}
	defer func() { <-am.hashSem }()

	actual := argon2.IDKey([]byte(password), salt, timeCost, memory, threads, uint32(len(expected)))
	return subtle.ConstantTimeCompare(actual, expected) == 1
}

func normalizeAccountUsername(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	runeCount := utf8.RuneCountInString(trimmed)
	if runeCount < minAuthUsername || runeCount > maxAuthUsername {
		return "", fmt.Errorf("username must be between %d and %d characters", minAuthUsername, maxAuthUsername)
	}
	for _, r := range trimmed {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || r == '.') {
			return "", errors.New("username may only contain letters, numbers, underscores, hyphens, and dots")
		}
	}
	lower := strings.ToLower(trimmed)
	switch lower {
	case "server", "spectator", "duelbot", "duel-bot", "admin", "system":
		return "", errors.New("that username is reserved")
	}
	return trimmed, nil
}

func normalizeDisplayName(raw string) (string, error) {
	clean, err := normalizeUsername(raw)
	if err != nil {
		return "", err
	}
	if utf8.RuneCountInString(clean) < minAuthUsername {
		return "", fmt.Errorf("display name must be at least %d characters", minAuthUsername)
	}
	return clean, nil
}

func validatePassword(password string) error {
	// Do not silently truncate or forbid spaces/Unicode.
	for _, r := range password {
		if r == 0 {
			return errors.New("password contains null characters")
		}
	}
	runes := utf8.RuneCountInString(password)
	if runes < minPasswordRunes {
		return fmt.Errorf("password must be at least %d characters", minPasswordRunes)
	}
	if runes > maxPasswordRunes {
		return fmt.Errorf("password must be at most %d characters", maxPasswordRunes)
	}
	return nil
}

func randomToken(byteLen int) (string, []byte, error) {
	raw := make([]byte, byteLen)
	if _, err := rand.Read(raw); err != nil {
		return "", nil, err
	}
	encoded := base64.RawURLEncoding.EncodeToString(raw)
	sum := sha256.Sum256([]byte(encoded))
	return encoded, sum[:], nil
}

func hashToken(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}

func normalizeRecoveryCodeInput(raw string) string {
	var sb strings.Builder
	for _, r := range strings.ToUpper(strings.TrimSpace(raw)) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

func (am *authManager) generateRecoveryCodes() ([]string, []db.RecoveryCodeRecord, error) {
	plain := make([]string, 0, recoveryCodeCount)
	records := make([]db.RecoveryCodeRecord, 0, recoveryCodeCount)
	buf := make([]byte, 16)
	for i := 0; i < recoveryCodeCount; i++ {
		if _, err := rand.Read(buf); err != nil {
			return nil, nil, err
		}
		chars := make([]byte, 16)
		for j := 0; j < 16; j++ {
			chars[j] = recoveryAlphabet[int(buf[j])%len(recoveryAlphabet)]
		}
		formatted := fmt.Sprintf("%s-%s-%s-%s", chars[0:4], chars[4:8], chars[8:12], chars[12:16])
		normalized := string(chars)
		hashed, err := am.hashPassword(normalized)
		if err != nil {
			return nil, nil, err
		}
		plain = append(plain, formatted)
		records = append(records, db.RecoveryCodeRecord{
			CodePrefix: normalized[:4],
			CodeHash:   hashed,
		})
	}
	return plain, records, nil
}

func (api *API) isSecureCookieRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	if api.cfg.TrustProxy && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		return true
	}
	if api.cfg.AppEnv == "production" && !isLoopbackHost(r.Host) {
		return true
	}
	return false
}

func isLoopbackHost(hostport string) bool {
	host := strings.ToLower(strings.TrimSpace(hostport))
	if idx := strings.IndexByte(host, ':'); idx >= 0 {
		host = host[:idx]
	}
	return host == "localhost" || host == "127.0.0.1" || host == "::1" || host == "[::1]"
}

func (api *API) setSessionCookies(w http.ResponseWriter, r *http.Request, sessionToken, csrfToken string) {
	secure := api.isSecureCookieRequest(r)
	maxAge := int(sessionLifetime.Seconds())
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    sessionToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   maxAge,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     csrfCookieName,
		Value:    csrfToken,
		Path:     "/",
		HttpOnly: false,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   maxAge,
	})
}

func (api *API) clearSessionCookies(w http.ResponseWriter, r *http.Request) {
	secure := api.isSecureCookieRequest(r)
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     csrfCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: false,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func (api *API) issueSession(w http.ResponseWriter, r *http.Request, userID string) (string, error) {
	rawTok, tokHash, err := randomToken(32)
	if err != nil {
		return "", err
	}
	rawCSRF, csrfHash, err := randomToken(24)
	if err != nil {
		return "", err
	}
	now := time.Now().UTC()
	err = api.store.CreateSession(r.Context(), db.Session{
		UserID:        userID,
		TokenHash:     tokHash,
		CSRFTokenHash: csrfHash,
		CreatedAt:     now,
		ExpiresAt:     now.Add(sessionLifetime),
		LastSeenAt:    now,
	})
	if err != nil {
		return "", err
	}
	api.setSessionCookies(w, r, rawTok, rawCSRF)
	return rawCSRF, nil
}

func (api *API) currentAuthSession(r *http.Request) (*db.Session, *db.User, error) {
	if api.store == nil || !api.cfg.AuthEnabled {
		return nil, nil, nil
	}
	c, err := r.Cookie(sessionCookieName)
	if err != nil || strings.TrimSpace(c.Value) == "" {
		return nil, nil, nil
	}
	sess, user, err := api.store.GetSessionByTokenHash(r.Context(), hashToken(c.Value))
	if err != nil {
		return nil, nil, err
	}
	return sess, user, nil
}

func (api *API) requireAuth(w http.ResponseWriter, r *http.Request, requireCSRF bool) (*db.Session, *db.User, bool) {
	if !api.cfg.AuthEnabled || api.store == nil {
		write(w, http.StatusServiceUnavailable, Json{"message": "Account services are currently unavailable. You can still continue as Guest."})
		return nil, nil, false
	}
	sess, user, err := api.currentAuthSession(r)
	if err != nil {
		if errors.Is(err, db.ErrUnavailable) {
			write(w, http.StatusServiceUnavailable, Json{"message": "Account database is temporarily unreachable. Please try again shortly."})
			return nil, nil, false
		}
		api.clearSessionCookies(w, r)
		write(w, http.StatusUnauthorized, Json{"message": "Your session has expired. Please log in again."})
		return nil, nil, false
	}
	if sess == nil || user == nil {
		write(w, http.StatusUnauthorized, Json{"message": "Log in to access your account."})
		return nil, nil, false
	}
	if requireCSRF {
		headerToken := strings.TrimSpace(r.Header.Get("X-CSRF-Token"))
		if headerToken == "" || subtle.ConstantTimeCompare(hashToken(headerToken), sess.CSRFTokenHash) != 1 {
			write(w, http.StatusForbidden, Json{"message": "Invalid or missing CSRF token."})
			return nil, nil, false
		}
	}
	return sess, user, true
}

func hasControlChars(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}
