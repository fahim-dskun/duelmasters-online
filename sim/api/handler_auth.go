package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"duel-masters/db"
)

type registerRequest struct {
	Username        string `json:"username"`
	DisplayName     string `json:"displayName"`
	Password        string `json:"password"`
	ConfirmPassword string `json:"confirmPassword"`
	Avatar          string `json:"avatar"`
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type recoverRequest struct {
	Username        string `json:"username"`
	RecoveryCode    string `json:"recoveryCode"`
	NewPassword     string `json:"newPassword"`
	ConfirmPassword string `json:"confirmPassword"`
}

type updateAccountProfileRequest struct {
	DisplayName string `json:"displayName"`
	Avatar      string `json:"avatar"`
	SoundMuted  *bool  `json:"soundMuted"`
}

type changePasswordRequest struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
	ConfirmPassword string `json:"confirmPassword"`
}

type deleteAccountRequest struct {
	Password string `json:"password"`
}

func setNoStoreHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, private")
	w.Header().Set("Pragma", "no-cache")
}

func (api *API) authUnavailable(w http.ResponseWriter) bool {
	if !api.cfg.AuthEnabled || api.store == nil {
		write(w, http.StatusServiceUnavailable, Json{"message": "Account services are unavailable in guest-only mode."})
		return true
	}
	return false
}

func (api *API) authMeHandler(w http.ResponseWriter, r *http.Request) {
	setNoStoreHeaders(w)
	if !api.cfg.AuthEnabled || api.store == nil {
		write(w, http.StatusOK, Json{
			"authEnabled": false,
			"dbAvailable": false,
			"user":        nil,
		})
		return
	}

	c, err := r.Cookie(sessionCookieName)
	if err != nil || strings.TrimSpace(c.Value) == "" {
		// Never query Neon when there is no session cookie (supports scale-to-zero).
		write(w, http.StatusOK, Json{
			"authEnabled": true,
			"dbAvailable": true,
			"user":        nil,
		})
		return
	}

	sess, user, err := api.store.GetSessionByTokenHash(r.Context(), hashToken(c.Value))
	if err != nil {
		if errors.Is(err, db.ErrUnavailable) {
			write(w, http.StatusOK, Json{
				"authEnabled": true,
				"dbAvailable": false,
				"user":        nil,
				"message":     "Account database is temporarily unreachable.",
			})
			return
		}
		api.clearSessionCookies(w, r)
		write(w, http.StatusOK, Json{
			"authEnabled": true,
			"dbAvailable": true,
			"user":        nil,
		})
		return
	}

	csrfCookie, _ := r.Cookie(csrfCookieName)
	csrfVal := ""
	if csrfCookie != nil {
		csrfVal = csrfCookie.Value
	}
	if csrfVal == "" {
		// Re-issue rotated session/CSRF if client lost non-HttpOnly csrf cookie.
		if nextCSRF, issueErr := api.issueSession(w, r, user.ID); issueErr == nil {
			_ = api.store.DeleteSessionByTokenHash(r.Context(), sess.TokenHash)
			csrfVal = nextCSRF
		}
	}

	write(w, http.StatusOK, Json{
		"authEnabled": true,
		"dbAvailable": true,
		"user":        user,
		"csrfToken":   csrfVal,
	})
}

func (api *API) registerHandler(w http.ResponseWriter, r *http.Request) {
	setNoStoreHeaders(w)
	if api.authUnavailable(w) {
		return
	}
	if lobbyRateLimited(w, r, "auth-register", 8, 15*time.Minute) {
		return
	}

	var body registerRequest
	if !decodeLobbyJSON(w, r, &body) {
		return
	}
	username, err := normalizeAccountUsername(body.Username)
	if err != nil {
		write(w, http.StatusBadRequest, Json{"message": err.Error()})
		return
	}
	displayRaw := body.DisplayName
	if strings.TrimSpace(displayRaw) == "" {
		displayRaw = username
	}
	displayName, err := normalizeDisplayName(displayRaw)
	if err != nil {
		write(w, http.StatusBadRequest, Json{"message": err.Error()})
		return
	}
	if err := validatePassword(body.Password); err != nil {
		write(w, http.StatusBadRequest, Json{"message": err.Error()})
		return
	}
	if body.Password != body.ConfirmPassword {
		write(w, http.StatusBadRequest, Json{"message": "Passwords do not match"})
		return
	}

	pwHash, err := api.auth.hashPassword(body.Password)
	if err != nil {
		write(w, http.StatusInternalServerError, Json{"message": "Could not secure password"})
		return
	}
	plainCodes, codeRecords, err := api.auth.generateRecoveryCodes()
	if err != nil {
		write(w, http.StatusInternalServerError, Json{"message": "Could not generate recovery codes"})
		return
	}

	user, err := api.store.CreateUser(r.Context(), db.User{
		Username:     username,
		DisplayName:  displayName,
		AvatarID:     normalizeAvatar(body.Avatar),
		PasswordHash: pwHash,
	}, codeRecords)
	if err != nil {
		if errors.Is(err, db.ErrUsernameTaken) {
			write(w, http.StatusConflict, Json{"message": "That username is already registered"})
			return
		}
		if errors.Is(err, db.ErrUnavailable) {
			write(w, http.StatusServiceUnavailable, Json{"message": "Account database is temporarily unavailable"})
			return
		}
		write(w, http.StatusInternalServerError, Json{"message": "Could not create account"})
		return
	}

	csrfVal, err := api.issueSession(w, r, user.ID)
	if err != nil {
		write(w, http.StatusInternalServerError, Json{"message": "Account created, but session initialization failed"})
		return
	}

	write(w, http.StatusCreated, Json{
		"user":          user,
		"csrfToken":     csrfVal,
		"recoveryCodes": plainCodes,
	})
}

func (api *API) loginHandler(w http.ResponseWriter, r *http.Request) {
	setNoStoreHeaders(w)
	if api.authUnavailable(w) {
		return
	}
	if lobbyRateLimited(w, r, "auth-login", 15, 10*time.Minute) {
		return
	}

	var body loginRequest
	if !decodeLobbyJSON(w, r, &body) {
		return
	}
	username := strings.TrimSpace(body.Username)
	if username == "" || body.Password == "" {
		write(w, http.StatusBadRequest, Json{"message": "Enter both username and password"})
		return
	}

	if lobbyRateLimited(w, r, "auth-login-user:"+strings.ToLower(username), 10, 10*time.Minute) {
		return
	}

	user, err := api.store.GetUserByUsername(r.Context(), username)
	if err != nil {
		if errors.Is(err, db.ErrUnavailable) {
			write(w, http.StatusServiceUnavailable, Json{"message": "Account database is temporarily unavailable"})
			return
		}
		// Perform dummy hash work to mitigate timing-based username enumeration.
		_ = api.auth.verifyPassword("$argon2id$v=19$m=32768,t=2,p=1$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", body.Password)
		write(w, http.StatusUnauthorized, Json{"message": "Invalid username or password"})
		return
	}

	if !api.auth.verifyPassword(user.PasswordHash, body.Password) {
		write(w, http.StatusUnauthorized, Json{"message": "Invalid username or password"})
		return
	}

	// Rotate any previous session cookie on login.
	if oldCookie, err := r.Cookie(sessionCookieName); err == nil && oldCookie.Value != "" {
		_ = api.store.DeleteSessionByTokenHash(r.Context(), hashToken(oldCookie.Value))
	}

	csrfVal, err := api.issueSession(w, r, user.ID)
	if err != nil {
		write(w, http.StatusInternalServerError, Json{"message": "Could not start session"})
		return
	}

	write(w, http.StatusOK, Json{
		"user":      user,
		"csrfToken": csrfVal,
	})
}

func (api *API) logoutHandler(w http.ResponseWriter, r *http.Request) {
	setNoStoreHeaders(w)
	if api.store != nil {
		if c, err := r.Cookie(sessionCookieName); err == nil && strings.TrimSpace(c.Value) != "" {
			sess, _, err := api.currentAuthSession(r)
			if err == nil && sess != nil {
				// Require CSRF if an authenticated session is active.
				headerToken := strings.TrimSpace(r.Header.Get("X-CSRF-Token"))
				if headerToken == "" || !api.requireCSRFMatch(sess, headerToken) {
					write(w, http.StatusForbidden, Json{"message": "Invalid CSRF token"})
					return
				}
			}
			_ = api.store.DeleteSessionByTokenHash(r.Context(), hashToken(c.Value))
		}
	}
	api.clearSessionCookies(w, r)
	w.WriteHeader(http.StatusNoContent)
}

func (api *API) requireCSRFMatch(sess *db.Session, headerToken string) bool {
	if sess == nil || headerToken == "" {
		return false
	}
	h := hashToken(headerToken)
	if len(h) != len(sess.CSRFTokenHash) {
		return false
	}
	var diff byte
	for i := range h {
		diff |= h[i] ^ sess.CSRFTokenHash[i]
	}
	return diff == 0
}

func (api *API) recoverAccountHandler(w http.ResponseWriter, r *http.Request) {
	setNoStoreHeaders(w)
	if api.authUnavailable(w) {
		return
	}
	if lobbyRateLimited(w, r, "auth-recover", 8, 15*time.Minute) {
		return
	}

	var body recoverRequest
	if !decodeLobbyJSON(w, r, &body) {
		return
	}
	username := strings.TrimSpace(body.Username)
	normCode := normalizeRecoveryCodeInput(body.RecoveryCode)
	if username == "" || len(normCode) < 8 {
		write(w, http.StatusBadRequest, Json{"message": "Enter your username and recovery code"})
		return
	}
	if err := validatePassword(body.NewPassword); err != nil {
		write(w, http.StatusBadRequest, Json{"message": err.Error()})
		return
	}
	if body.NewPassword != body.ConfirmPassword {
		write(w, http.StatusBadRequest, Json{"message": "Passwords do not match"})
		return
	}

	user, err := api.store.GetUserByUsername(r.Context(), username)
	if err != nil {
		if errors.Is(err, db.ErrUnavailable) {
			write(w, http.StatusServiceUnavailable, Json{"message": "Account database is temporarily unavailable"})
			return
		}
		write(w, http.StatusUnauthorized, Json{"message": "Invalid recovery details"})
		return
	}

	codes, err := api.store.ListUnusedRecoveryCodes(r.Context(), user.ID)
	if err != nil {
		write(w, http.StatusInternalServerError, Json{"message": "Could not verify recovery code"})
		return
	}

	prefix := normCode[:4]
	matchedID := ""
	for _, rc := range codes {
		if rc.CodePrefix == prefix && api.auth.verifyPassword(rc.CodeHash, normCode) {
			matchedID = rc.ID
			break
		}
	}
	if matchedID == "" {
		write(w, http.StatusUnauthorized, Json{"message": "Invalid recovery details"})
		return
	}

	newHash, err := api.auth.hashPassword(body.NewPassword)
	if err != nil {
		write(w, http.StatusInternalServerError, Json{"message": "Could not update password"})
		return
	}

	if err := api.store.ConsumeRecoveryCodeAndRotatePassword(r.Context(), user.ID, matchedID, newHash); err != nil {
		write(w, http.StatusUnauthorized, Json{"message": "Invalid recovery details"})
		return
	}

	csrfVal, err := api.issueSession(w, r, user.ID)
	if err != nil {
		write(w, http.StatusInternalServerError, Json{"message": "Password updated, please log in again"})
		return
	}

	write(w, http.StatusOK, Json{
		"user":      user,
		"csrfToken": csrfVal,
		"message":   "Password reset successful. That recovery code is now spent.",
	})
}

func (api *API) updateAccountProfileHandler(w http.ResponseWriter, r *http.Request) {
	setNoStoreHeaders(w)
	_, user, ok := api.requireAuth(w, r, true)
	if !ok {
		return
	}
	var body updateAccountProfileRequest
	if !decodeLobbyJSON(w, r, &body) {
		return
	}
	displayName := user.DisplayName
	if strings.TrimSpace(body.DisplayName) != "" {
		var err error
		displayName, err = normalizeDisplayName(body.DisplayName)
		if err != nil {
			write(w, http.StatusBadRequest, Json{"message": err.Error()})
			return
		}
	}
	avatar := user.AvatarID
	if strings.TrimSpace(body.Avatar) != "" {
		avatar = normalizeAvatar(body.Avatar)
	}
	muted := user.SoundMuted
	if body.SoundMuted != nil {
		muted = *body.SoundMuted
	}

	updated, err := api.store.UpdateUserProfile(r.Context(), user.ID, displayName, avatar, muted)
	if err != nil {
		write(w, http.StatusInternalServerError, Json{"message": "Could not update profile"})
		return
	}
	write(w, http.StatusOK, Json{"user": updated})
}

func (api *API) changePasswordHandler(w http.ResponseWriter, r *http.Request) {
	setNoStoreHeaders(w)
	if lobbyRateLimited(w, r, "auth-password", 10, 15*time.Minute) {
		return
	}
	_, user, ok := api.requireAuth(w, r, true)
	if !ok {
		return
	}
	var body changePasswordRequest
	if !decodeLobbyJSON(w, r, &body) {
		return
	}
	if !api.auth.verifyPassword(user.PasswordHash, body.CurrentPassword) {
		write(w, http.StatusUnauthorized, Json{"message": "Current password is incorrect"})
		return
	}
	if err := validatePassword(body.NewPassword); err != nil {
		write(w, http.StatusBadRequest, Json{"message": err.Error()})
		return
	}
	if body.NewPassword != body.ConfirmPassword {
		write(w, http.StatusBadRequest, Json{"message": "Passwords do not match"})
		return
	}
	newHash, err := api.auth.hashPassword(body.NewPassword)
	if err != nil {
		write(w, http.StatusInternalServerError, Json{"message": "Could not secure new password"})
		return
	}
	if err := api.store.UpdateUserPassword(r.Context(), user.ID, newHash); err != nil {
		write(w, http.StatusInternalServerError, Json{"message": "Could not update password"})
		return
	}
	// Revoke all old sessions and rotate current session.
	_ = api.store.DeleteUserSessions(r.Context(), user.ID)
	csrfVal, err := api.issueSession(w, r, user.ID)
	if err != nil {
		write(w, http.StatusInternalServerError, Json{"message": "Password changed; please log in again"})
		return
	}
	write(w, http.StatusOK, Json{"message": "Password updated", "csrfToken": csrfVal})
}

func (api *API) regenerateRecoveryCodesHandler(w http.ResponseWriter, r *http.Request) {
	setNoStoreHeaders(w)
	if lobbyRateLimited(w, r, "auth-regen-codes", 6, 15*time.Minute) {
		return
	}
	_, user, ok := api.requireAuth(w, r, true)
	if !ok {
		return
	}
	plainCodes, records, err := api.auth.generateRecoveryCodes()
	if err != nil {
		write(w, http.StatusInternalServerError, Json{"message": "Could not generate recovery codes"})
		return
	}
	if err := api.store.ReplaceRecoveryCodes(r.Context(), user.ID, records); err != nil {
		write(w, http.StatusInternalServerError, Json{"message": "Could not save recovery codes"})
		return
	}
	write(w, http.StatusOK, Json{"recoveryCodes": plainCodes})
}

func (api *API) deleteAccountHandler(w http.ResponseWriter, r *http.Request) {
	setNoStoreHeaders(w)
	if lobbyRateLimited(w, r, "auth-delete", 6, 15*time.Minute) {
		return
	}
	_, user, ok := api.requireAuth(w, r, true)
	if !ok {
		return
	}
	var body deleteAccountRequest
	if !decodeLobbyJSON(w, r, &body) {
		return
	}
	if !api.auth.verifyPassword(user.PasswordHash, body.Password) {
		write(w, http.StatusUnauthorized, Json{"message": "Password confirmation is incorrect"})
		return
	}
	if err := api.store.DeleteUser(r.Context(), user.ID); err != nil {
		write(w, http.StatusInternalServerError, Json{"message": "Could not delete account"})
		return
	}
	api.clearSessionCookies(w, r)
	w.WriteHeader(http.StatusNoContent)
}
