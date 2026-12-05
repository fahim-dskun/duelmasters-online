package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"duel-masters/db"
	"duel-masters/game/cards"
	"duel-masters/game/decks"
	"duel-masters/game/match"
	"duel-masters/internal"
)

func init() {
	for _, set := range cards.Sets {
		for uid, ctor := range *set {
			if ctor != nil {
				match.AddCard(uid, ctor)
			}
		}
	}
}

func newTestAuthServer(t *testing.T) (*API, *httptest.Server, *db.MemoryStore) {
	t.Helper()
	t.Setenv("secret", "test-v30-auth-signing-secret-0123456789abcdef")
	t.Setenv("local_dev", "false")
	t.Setenv("RENDER", "false")
	cfg := internal.LoadRuntimeConfig()
	cfg.AuthEnabled = true
	cfg.AppEnv = "test"
	cfg.MaxSavedDecks = 30
	cfg.MaxMatchHistory = 10
	store := db.NewMemoryStore()
	a := NewWithConfig(match.NewSystem(), store, cfg)
	srv := httptest.NewServer(a.Handler())
	t.Cleanup(srv.Close)
	return a, srv, store
}

func newClient(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Client{Jar: jar}
}

func doJSON(t *testing.T, client *http.Client, method, url string, body any, csrf, origin string) (*http.Response, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req, err := http.NewRequest(method, url, &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var parsed map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&parsed)
	return resp, parsed
}

func TestAuthLifecycleSecurityMigrationAndDecks(t *testing.T) {
	_, srv, _ := newTestAuthServer(t)
	c1 := newClient(t)
	c2 := newClient(t)

	// 1. Short password rejected; long Unicode passphrase accepted.
	resp, _ := doJSON(t, c1, http.MethodPost, srv.URL+"/api/auth/register", map[string]any{
		"username":        "ShobuTest1",
		"displayName":     "Shobu",
		"password":        "shortpass",
		"confirmPassword": "shortpass",
	}, "", srv.URL)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for short password, got %d", resp.StatusCode)
	}

	passphrase := "correct horse battery staple ★ duel masters 2026 long passphrase!"
	resp, regBody := doJSON(t, c1, http.MethodPost, srv.URL+"/api/auth/register", map[string]any{
		"username":        "ShobuTest1",
		"displayName":     "Shobu",
		"password":        passphrase,
		"confirmPassword": passphrase,
		"avatar":          "crimson-blaze",
	}, "", srv.URL)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register failed: %d %+v", resp.StatusCode, regBody)
	}
	csrf1, _ := regBody["csrfToken"].(string)
	codesRaw, _ := regBody["recoveryCodes"].([]any)
	if csrf1 == "" || len(codesRaw) != recoveryCodeCount {
		t.Fatalf("expected csrf and %d recovery codes, got %+v", recoveryCodeCount, regBody)
	}
	recoveryCode := codesRaw[0].(string)

	// 2. Case-insensitive duplicate username rejected.
	resp, _ = doJSON(t, c2, http.MethodPost, srv.URL+"/api/auth/register", map[string]any{
		"username":        "shobutest1",
		"displayName":     "Clone",
		"password":        passphrase,
		"confirmPassword": passphrase,
	}, "", srv.URL)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 for case-insensitive duplicate username, got %d", resp.StatusCode)
	}

	// 3. CSRF required on state-changing authenticated requests.
	deckCards := decks.ListPremadeDecks()[0].Cards
	resp, _ = doJSON(t, c1, http.MethodPost, srv.URL+"/api/account/decks", map[string]any{
		"name":  "Fire Deck",
		"cards": deckCards,
	}, "", srv.URL)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 when CSRF header missing, got %d", resp.StatusCode)
	}

	// 4. Create deck, concurrent saves, ownership isolation.
	resp, deckRes := doJSON(t, c1, http.MethodPost, srv.URL+"/api/account/decks", map[string]any{
		"name":     "Fire Deck",
		"cards":    deckCards,
		"activate": true,
	}, csrf1, srv.URL)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create deck failed: %d %+v", resp.StatusCode, deckRes)
	}
	deckID := deckRes["deck"].(map[string]any)["id"].(string)

	// Second user registers and cannot modify/delete user 1's deck.
	resp, reg2 := doJSON(t, c2, http.MethodPost, srv.URL+"/api/auth/register", map[string]any{
		"username":        "KokujoTest2",
		"displayName":     "Kokujo",
		"password":        passphrase,
		"confirmPassword": passphrase,
	}, "", srv.URL)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register user 2 failed: %d", resp.StatusCode)
	}
	csrf2 := reg2["csrfToken"].(string)
	resp, _ = doJSON(t, c2, http.MethodDelete, srv.URL+"/api/account/decks/"+deckID, nil, csrf2, srv.URL)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 on cross-user deck delete, got %d", resp.StatusCode)
	}

	// 5. Concurrent deck saves work safely.
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			r, _ := doJSON(t, c1, http.MethodPost, srv.URL+"/api/account/decks", map[string]any{
				"name":  "Concurrent " + string(rune('A'+idx)),
				"cards": deckCards,
			}, csrf1, srv.URL)
			if r.StatusCode != http.StatusCreated {
				t.Errorf("concurrent save %d failed: %d", idx, r.StatusCode)
			}
		}(i)
	}
	wg.Wait()

	// 6. Local-to-cloud migration avoids duplicating Fire Deck.
	resp, migBody := doJSON(t, c1, http.MethodPost, srv.URL+"/api/account/migrate", map[string]any{
		"decks": []map[string]any{
			{"name": "Fire Deck", "cards": deckCards},
			{"name": "Imported Dark", "cards": decks.ListPremadeDecks()[1].Cards},
		},
		"completedLessons": []string{"lesson-1", "lesson-2"},
	}, csrf1, srv.URL)
	if resp.StatusCode != http.StatusOK || migBody["importedDecks"].(float64) != 1 || migBody["skippedDecks"].(float64) != 1 {
		t.Fatalf("unexpected migration result: %d %+v", resp.StatusCode, migBody)
	}

	// 7. Recovery code resets password, revokes old session, and cannot be reused.
	newPass := "brand-new-passphrase-for-recovery-check-2026"
	cRec := newClient(t)
	resp, recBody := doJSON(t, cRec, http.MethodPost, srv.URL+"/api/auth/recover", map[string]any{
		"username":        "shobutest1",
		"recoveryCode":    recoveryCode,
		"newPassword":     newPass,
		"confirmPassword": newPass,
	}, "", srv.URL)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("recovery failed: %d %+v", resp.StatusCode, recBody)
	}
	csrfRec := recBody["csrfToken"].(string)

	// Old session c1 should now be revoked.
	resp, meOld := doJSON(t, c1, http.MethodGet, srv.URL+"/api/auth/me", nil, "", srv.URL)
	if resp.StatusCode != http.StatusOK || meOld["user"] != nil {
		t.Fatalf("expected old session revoked after recovery, got %+v", meOld)
	}

	// Reusing the spent recovery code must fail.
	resp, _ = doJSON(t, cRec, http.MethodPost, srv.URL+"/api/auth/recover", map[string]any{
		"username":        "shobutest1",
		"recoveryCode":    recoveryCode,
		"newPassword":     newPass + "2",
		"confirmPassword": newPass + "2",
	}, "", srv.URL)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 reusing spent recovery code, got %d", resp.StatusCode)
	}

	// 8. Account deletion requires password and deletes user.
	resp, _ = doJSON(t, cRec, http.MethodDelete, srv.URL+"/api/auth/account", map[string]any{
		"password": newPass,
	}, csrfRec, srv.URL)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 deleting account, got %d", resp.StatusCode)
	}

	// 9. Origin check & WebSocket invalid origin check.
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/health", nil)
	req.Header.Set("Origin", "https://evil.example")
	evilResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	evilResp.Body.Close()
	if evilResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for untrusted origin, got %d", evilResp.StatusCode)
	}

	wsReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/ws/fake?duelToken=abc", nil)
	wsReq.Header.Set("Origin", "https://evil.example")
	wsResp, err := http.DefaultClient.Do(wsReq)
	if err != nil {
		t.Fatal(err)
	}
	wsResp.Body.Close()
	if wsResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for invalid WS origin, got %d", wsResp.StatusCode)
	}
}

func TestGuestOnlyModeWhenDatabaseUnavailable(t *testing.T) {
	t.Setenv("secret", "test-v30-guest-only-signing-secret-012345")
	a := New(match.NewSystem())
	srv := httptest.NewServer(a.Handler())
	defer srv.Close()

	client := newClient(t)
	resp, me := doJSON(t, client, http.MethodGet, srv.URL+"/api/auth/me", nil, "", srv.URL)
	if resp.StatusCode != http.StatusOK || me["authEnabled"] != false {
		t.Fatalf("expected authEnabled=false in guest mode, got %d %+v", resp.StatusCode, me)
	}
	resp, reg := doJSON(t, client, http.MethodPost, srv.URL+"/api/auth/register", map[string]any{
		"username": "GuestTest",
	}, "", srv.URL)
	if resp.StatusCode != http.StatusServiceUnavailable || !strings.Contains(reg["message"].(string), "unavailable") {
		t.Fatalf("expected clear unavailable message, got %d %+v", resp.StatusCode, reg)
	}

	// Guest room creation + premade templates + deck codes still work without DB!
	resp, tplRes := doJSON(t, client, http.MethodGet, srv.URL+"/api/decks/templates", nil, "", srv.URL)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("templates failed: %d", resp.StatusCode)
	}
	_ = tplRes
	resp, enc := doJSON(t, client, http.MethodPost, srv.URL+"/api/decks/code/encode", map[string]any{
		"name":  "Shobu Test",
		"cards": decks.ListPremadeDecks()[0].Cards,
	}, "", srv.URL)
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(enc["code"].(string), "DM1:") {
		t.Fatalf("encode failed: %d %+v", resp.StatusCode, enc)
	}
	resp, dec := doJSON(t, client, http.MethodPost, srv.URL+"/api/decks/code/decode", map[string]any{
		"code": enc["code"],
	}, "", srv.URL)
	if resp.StatusCode != http.StatusOK || dec["name"] != "Shobu Test" {
		t.Fatalf("decode failed: %d %+v", resp.StatusCode, dec)
	}
}
