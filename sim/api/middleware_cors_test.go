package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBrowserOrigins(t *testing.T) {
	for _, c := range []struct {
		name, host, origin, dev, render string
		allowed                         bool
	}{
		{"same origin hosted", "game.onrender.com", "https://game.onrender.com", "false", "true", true},
		{"tunnel", "demo.trycloudflare.com", "https://demo.trycloudflare.com", "false", "false", true},
		{"other site", "game.onrender.com", "https://evil.example", "false", "true", false},
		{"null origin", "game.onrender.com", "null", "false", "true", false},
		{"nonbrowser", "game.onrender.com", "", "false", "true", true},
		{"local dev", "127.0.0.1:3001", "http://127.0.0.1:5173", "true", "false", true},
		{"local production", "127.0.0.1:3001", "http://127.0.0.1:5173", "false", "false", false},
		{"render overrides dev", "127.0.0.1:3001", "http://127.0.0.1:5173", "true", "true", false},
		{"bad origin", "game.onrender.com", "https://game.onrender.com/path", "false", "true", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("local_dev", c.dev)
			t.Setenv("RENDER", c.render)
			req := httptest.NewRequest(http.MethodGet, "http://"+c.host+"/api/health", nil)
			req.Header.Set("Origin", c.origin)
			if got := allowedBrowserOrigin(req); got != c.allowed {
				t.Fatalf("origin allowed: %v, want %v", got, c.allowed)
			}
			rec := httptest.NewRecorder()
			corsMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })).ServeHTTP(rec, req)
			want := http.StatusForbidden
			if c.allowed {
				want = http.StatusOK
			}
			if rec.Code != want {
				t.Fatalf("status %d want %d", rec.Code, want)
			}
		})
	}
}
