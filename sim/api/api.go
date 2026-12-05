package api

import (
	"duel-masters/db"
	"duel-masters/game/match"
	"duel-masters/internal"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/sirupsen/logrus"
)

type Json map[string]interface{}

type API struct {
	mux        *http.ServeMux
	middleware []func(http.Handler) http.Handler
	routesOnce sync.Once

	matchSystem           *match.MatchSystem
	lobby                 *Lobby
	store                 db.Store
	cfg                   internal.RuntimeConfig
	auth                  *authManager
	botDelayMinMsOverride *int
	botDelayMaxMsOverride *int
	matchResultWG         sync.WaitGroup
}

func New(matchSystem *match.MatchSystem) *API {
	cfg := internal.LoadRuntimeConfig()
	return NewWithConfig(matchSystem, nil, cfg)
}

func NewWithConfig(matchSystem *match.MatchSystem, store db.Store, cfg internal.RuntimeConfig) *API {
	if store == nil {
		cfg.AuthEnabled = false
	}
	a := &API{
		mux:         http.NewServeMux(),
		middleware:  []func(http.Handler) http.Handler{},
		matchSystem: matchSystem,
		lobby:       newLobbyWithConfig(cfg),
		store:       store,
		cfg:         cfg,
		auth:        newAuthManager(cfg.AuthHashConcurrency),
	}
	if matchSystem != nil {
		matchSystem.OnMatchResult = a.handleMatchResult
	}
	a.setupRoutes()
	return a
}

func (api *API) Use(middleware func(http.Handler) http.Handler) {
	api.middleware = append(api.middleware, middleware)
}

func (api *API) HandleFunc(pattern string, handler http.HandlerFunc) {
	h := http.Handler(handler)
	for i := len(api.middleware) - 1; i >= 0; i-- {
		h = api.middleware[i](h)
	}
	api.mux.Handle(pattern, h)
}

func (api *API) Handler() http.Handler {
	api.setupRoutes()
	return api.mux
}

func (api *API) setupRoutes() {
	api.routesOnce.Do(func() {
		api.Use(recoverMiddleware)
		api.Use(securityHeadersMiddleware)
		api.Use(loggingMiddleware)
		api.Use(corsMiddleware)
		api.Use(gzipMiddleware)

		api.HandleFunc("OPTIONS /", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
		api.HandleFunc("GET /ws/{hub}", api.websocketHandler)
		api.HandleFunc("GET /api/cards", api.getCardsHandler)
		api.HandleFunc("GET /api/decks/templates", api.getDeckTemplatesHandler)
		api.HandleFunc("POST /api/decks/code/encode", api.encodeDeckCodeHandler)
		api.HandleFunc("POST /api/decks/code/decode", api.decodeDeckCodeHandler)
		api.HandleFunc("POST /api/match", api.createMatchHandler)
		api.HandleFunc("GET /api/matches", api.getMatchesHandler)

		// Authentication & persistent account endpoints (optional; guests unaffected).
		api.HandleFunc("GET /api/auth/me", api.authMeHandler)
		api.HandleFunc("POST /api/auth/register", api.registerHandler)
		api.HandleFunc("POST /api/auth/login", api.loginHandler)
		api.HandleFunc("POST /api/auth/logout", api.logoutHandler)
		api.HandleFunc("POST /api/auth/recover", api.recoverAccountHandler)
		api.HandleFunc("POST /api/auth/recovery-codes/regenerate", api.regenerateRecoveryCodesHandler)
		api.HandleFunc("PUT /api/auth/profile", api.updateAccountProfileHandler)
		api.HandleFunc("PUT /api/auth/password", api.changePasswordHandler)
		api.HandleFunc("DELETE /api/auth/account", api.deleteAccountHandler)

		api.HandleFunc("GET /api/account/decks", api.listAccountDecksHandler)
		api.HandleFunc("POST /api/account/decks", api.createAccountDeckHandler)
		api.HandleFunc("PUT /api/account/decks/{id}", api.updateAccountDeckHandler)
		api.HandleFunc("DELETE /api/account/decks/{id}", api.deleteAccountDeckHandler)
		api.HandleFunc("POST /api/account/decks/{id}/activate", api.activateAccountDeckHandler)
		api.HandleFunc("POST /api/account/migrate", api.migrateLocalAccountDataHandler)
		api.HandleFunc("GET /api/account/tutorial", api.getAccountTutorialHandler)
		api.HandleFunc("PUT /api/account/tutorial", api.setAccountTutorialHandler)
		api.HandleFunc("GET /api/account/history", api.getAccountHistoryHandler)
		api.HandleFunc("DELETE /api/account/history", api.clearAccountHistoryHandler)

		// Public room flow used by the bundled browser app.
		api.HandleFunc("GET /api/rooms", api.listPublicRoomsHandler)
		api.HandleFunc("POST /api/rooms", api.createRoomHandler)
		api.HandleFunc("GET /api/rooms/{id}", api.getRoomHandler)
		api.HandleFunc("POST /api/rooms/{id}/join", api.joinRoomHandler)
		api.HandleFunc("PUT /api/rooms/{id}/deck", api.updateDeckHandler)
		api.HandleFunc("POST /api/rooms/{id}/ready", api.setReadyHandler)
		api.HandleFunc("PUT /api/rooms/{id}/settings", api.updateSettingsHandler)
		api.HandleFunc("PUT /api/rooms/{id}/profile", api.updateProfileHandler)
		api.HandleFunc("POST /api/rooms/{id}/move-to-spectator", api.moveToSpectatorHandler)
		api.HandleFunc("POST /api/rooms/{id}/take-seat", api.takeSeatHandler)
		api.HandleFunc("POST /api/rooms/{id}/swap-request", api.swapRequestHandler)
		api.HandleFunc("POST /api/rooms/{id}/swap-respond", api.swapRespondHandler)
		api.HandleFunc("DELETE /api/rooms/{id}/seat", api.leaveRoomHandler)
		api.HandleFunc("POST /api/rooms/{id}/bots", api.addBotHandler)
		api.HandleFunc("PUT /api/rooms/{id}/bots/{seat}", api.updateBotHandler)
		api.HandleFunc("POST /api/rooms/{id}/bots/move", api.moveBotHandler)
		api.HandleFunc("DELETE /api/rooms/{id}/bots/{seat}", api.removeBotHandler)
		api.HandleFunc("POST /api/rooms/{id}/kick", api.kickMemberHandler)
		api.HandleFunc("POST /api/rooms/{id}/start", api.startRoomHandler)
		api.HandleFunc("POST /api/rooms/{id}/token", api.roomTokenHandler)
		api.HandleFunc("POST /api/rooms/{id}/spectate", api.spectateRoomHandler)
		api.HandleFunc("POST /api/tutorial/start", api.startTutorialHandler)
		api.HandleFunc("GET /api/health", api.healthHandler)

		// The embedded single-page app. More specific API and websocket patterns
		// take precedence over this catch-all in Go's ServeMux.
		if !hasRealWebBuild() {
			if os.Getenv("RENDER") == "true" {
				logrus.Fatal("Render deployment is missing its embedded production browser build")
			}
			logrus.Warn("The embedded browser interface is the placeholder build. Run scripts/build.ps1 to produce a playable executable.")
		}
		api.HandleFunc("GET /", api.webHandler())
	})
}

// Start starts the API
func (api *API) Start(port string) {
	api.setupRoutes()

	stopCleanup := make(chan struct{})
	defer close(stopCleanup)
	go api.lobby.startCleanupTicker(stopCleanup)

	address := ":" + port
	if os.Getenv("local_dev") == "true" {
		address = "127.0.0.1:" + port
	}
	server := &http.Server{
		Addr:              address,
		Handler:           api.mux,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       90 * time.Second,
		MaxHeaderBytes:    32 * 1024,
	}

	logrus.Infof("Listening on port %s", port)
	logrus.Fatal(server.ListenAndServe())
}

func isTrustedRemotePeer(remoteAddr string, cidrs []string) bool {
	if len(cidrs) == 0 {
		return true
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(remoteAddr))
	if err != nil {
		host = strings.TrimSpace(remoteAddr)
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	for _, raw := range cidrs {
		if _, netw, err := net.ParseCIDR(raw); err == nil {
			if netw.Contains(ip) {
				return true
			}
		} else if parsed := net.ParseIP(raw); parsed != nil && parsed.Equal(ip) {
			return true
		}
	}
	return false
}

func getIPFromRequest(r *http.Request, cfg internal.RuntimeConfig) string {
	if cfg.TrustProxy && isTrustedRemotePeer(r.RemoteAddr, cfg.TrustedProxyCIDRs) {
		if cfIP := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cfIP != "" {
			if parsed := net.ParseIP(cfIP); parsed != nil {
				return parsed.String()
			}
		}
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			first := strings.TrimSpace(strings.Split(xff, ",")[0])
			if parsed := net.ParseIP(first); parsed != nil {
				return parsed.String()
			}
		}
	}

	if ip, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr)); err == nil {
		return ip
	}
	return strings.TrimSpace(r.RemoteAddr)
}

func getIP(r *http.Request) string {
	return getIPFromRequest(r, internal.LoadRuntimeConfig())
}

func write(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	err := json.NewEncoder(w).Encode(data)

	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
