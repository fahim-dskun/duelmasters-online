package api

import (
	"duel-masters/game/match"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/sirupsen/logrus"
)

type Json map[string]interface{}

type API struct {
	mux        *http.ServeMux
	middleware []func(http.Handler) http.Handler

	matchSystem *match.MatchSystem
	lobby       *Lobby
}

func New(matchSystem *match.MatchSystem) *API {
	return &API{
		mux:        http.NewServeMux(),
		middleware: []func(http.Handler) http.Handler{},

		matchSystem: matchSystem,
		lobby:       newLobby(),
	}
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

// Start starts the API
func (api *API) Start(port string) {
	/* dir, err := os.Getwd()
	if err != nil {
		panic(err)
	} */

	api.Use(recoverMiddleware)
	api.Use(loggingMiddleware)
	api.Use(corsMiddleware)

	api.HandleFunc("OPTIONS /", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	api.HandleFunc("GET /ws/{hub}", api.websocketHandler)
	api.HandleFunc("GET /api/cards", api.getCardsHandler)
	api.HandleFunc("POST /api/match", api.createMatchHandler)
	api.HandleFunc("GET /api/matches", api.getMatchesHandler)

	// Public room flow used by the bundled browser app. These endpoints are
	// unauthenticated by design: a room link is the invite, and each player gets
	// a signed room token that is exchanged for a match websocket token.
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
	api.HandleFunc("POST /api/rooms/{id}/start", api.startRoomHandler)
	api.HandleFunc("POST /api/rooms/{id}/token", api.roomTokenHandler)
	api.HandleFunc("POST /api/rooms/{id}/spectate", api.spectateRoomHandler)
	api.HandleFunc("GET /api/health", api.healthHandler)

	stopCleanup := make(chan struct{})
	defer close(stopCleanup)
	go api.lobby.startCleanupTicker(stopCleanup)

	// The embedded single-page app. More specific API and websocket patterns
	// take precedence over this catch-all in Go's ServeMux.
	if !hasRealWebBuild() {
		if os.Getenv("RENDER") == "true" {
			logrus.Fatal("Render deployment is missing its embedded production browser build")
		}
		logrus.Warn("The embedded browser interface is the placeholder build. Run scripts/build.ps1 to produce a playable executable.")
	}
	api.HandleFunc("GET /", api.webHandler())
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

func getIP(r *http.Request) string {
	ip := r.Header.Get("X-Forwarded-For")
	ip = strings.TrimSpace(strings.Split(ip, ",")[0])
	if ip != "" {
		return ip
	}

	if ip, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr)); err == nil {
		return ip
	}

	return ""
}

func write(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	err := json.NewEncoder(w).Encode(data)

	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
