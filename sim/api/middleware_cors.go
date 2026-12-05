package api

import (
	"net/http"
	"net/url"
	"os"
	"strings"
)

// Same-origin browsers are the default. Only the local development harness
// may connect from a different loopback port. No Origin is normal for CLI tools.
func allowedBrowserOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	if strings.EqualFold(u.Host, r.Host) {
		return true
	}
	normalizedOrigin := strings.ToLower(u.Scheme + "://" + u.Host)
	if base := strings.TrimRight(strings.TrimSpace(os.Getenv("PUBLIC_BASE_URL")), "/"); base != "" {
		if strings.EqualFold(normalizedOrigin, base) {
			return true
		}
	}
	if allowedCSV := strings.TrimSpace(os.Getenv("ALLOWED_ORIGINS")); allowedCSV != "" {
		for _, candidate := range strings.Split(allowedCSV, ",") {
			if strings.EqualFold(normalizedOrigin, strings.TrimRight(strings.TrimSpace(candidate), "/")) {
				return true
			}
		}
	}
	if os.Getenv("local_dev") != "true" || os.Getenv("RENDER") == "true" {
		return false
	}
	loopback := func(host string) bool { return host == "localhost" || host == "127.0.0.1" || host == "::1" }
	target, err := url.Parse("http://" + r.Host)
	return err == nil && loopback(u.Hostname()) && loopback(target.Hostname())
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Origin")
		if !allowedBrowserOrigin(r) {
			http.Error(w, "Origin not allowed", http.StatusForbidden)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-CSRF-Token")
			w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS, GET, PUT, DELETE")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
