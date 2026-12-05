package internal

import (
	"os"
	"strconv"
	"strings"
)

// RuntimeConfig holds validated environment settings and resource safeguards.
type RuntimeConfig struct {
	AppEnv                  string
	DatabaseURL             string
	DatabaseURLUnpooled     string
	AuthEnabled             bool
	PublicBaseURL           string
	AllowedOrigins          []string
	TrustProxy              bool
	TrustedProxyCIDRs       []string
	MaxActiveMatches        int
	MaxActiveRooms          int
	MaxConcurrentBotMatches int
	MaxActiveBots           int
	MaxRoomsPerSession      int
	MaxSpectatorsPerRoom    int
	IdleRoomTimeoutSeconds  int
	BotActionDelayMinMs     int
	BotActionDelayMaxMs     int
	BotDecisionTimeoutMs    int
	AuthHashConcurrency     int
	DBPoolMaxConns          int32
	MaxSavedDecks           int
	MaxMatchHistory         int
	AllowBotOnlyMatches     bool
}

func envInt(key string, fallback, minVal, maxVal int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	if v < minVal {
		return minVal
	}
	if maxVal > 0 && v > maxVal {
		return maxVal
	}
	return v
}

func envBool(key string, fallback bool) bool {
	raw := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	switch raw {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}

func splitCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

// LoadRuntimeConfig reads runtime settings from environment variables with
// conservative defaults suited for Render's free tier.
func LoadRuntimeConfig() RuntimeConfig {
	appEnv := strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV")))
	if appEnv == "" {
		if os.Getenv("RENDER") == "true" {
			appEnv = "production"
		} else if os.Getenv("local_dev") == "true" {
			appEnv = "development"
		} else {
			appEnv = "production"
		}
	}

	dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	dbUnpooled := strings.TrimSpace(os.Getenv("DATABASE_URL_UNPOOLED"))
	authEnabled := envBool("AUTH_ENABLED", dbURL != "")

	delayMin := envInt("BOT_ACTION_DELAY_MIN_MS", 550, 0, 5000)
	delayMax := envInt("BOT_ACTION_DELAY_MAX_MS", 1350, 0, 5000)
	if delayMax < delayMin {
		delayMax = delayMin
	}

	allowBotOnly := envBool("ALLOW_BOT_ONLY_MATCHES", appEnv == "development" || appEnv == "test" || os.Getenv("local_dev") == "true")
	if appEnv == "production" && os.Getenv("local_dev") != "true" {
		// Never allow unattended bot-only matches in hosted production.
		allowBotOnly = false
	}

	trustProxyDefault := os.Getenv("RENDER") == "true" || appEnv == "production"

	return RuntimeConfig{
		AppEnv:                  appEnv,
		DatabaseURL:             dbURL,
		DatabaseURLUnpooled:     dbUnpooled,
		AuthEnabled:             authEnabled,
		PublicBaseURL:           strings.TrimRight(strings.TrimSpace(os.Getenv("PUBLIC_BASE_URL")), "/"),
		AllowedOrigins:          splitCSV(os.Getenv("ALLOWED_ORIGINS")),
		TrustProxy:              envBool("TRUST_PROXY", trustProxyDefault),
		TrustedProxyCIDRs:       splitCSV(os.Getenv("TRUSTED_PROXIES")),
		MaxActiveMatches:        envInt("MAX_ACTIVE_MATCHES", 10, 1, 200),
		MaxActiveRooms:          envInt("MAX_ACTIVE_ROOMS", 25, 1, 500),
		MaxConcurrentBotMatches: envInt("MAX_CONCURRENT_BOT_MATCHES", 5, 1, 100),
		MaxActiveBots:           envInt("MAX_ACTIVE_BOTS", 15, 1, 200),
		MaxRoomsPerSession:      envInt("MAX_ROOMS_PER_SESSION", 8, 1, 50),
		MaxSpectatorsPerRoom:    envInt("MAX_SPECTATORS_PER_ROOM", 5, 1, 16),
		IdleRoomTimeoutSeconds:  envInt("IDLE_ROOM_TIMEOUT_SECONDS", 300, 30, 3600),
		BotActionDelayMinMs:     delayMin,
		BotActionDelayMaxMs:     delayMax,
		BotDecisionTimeoutMs:    envInt("BOT_DECISION_TIMEOUT_MS", 500, 50, 5000),
		AuthHashConcurrency:     envInt("AUTH_HASH_CONCURRENCY", 2, 1, 8),
		DBPoolMaxConns:          int32(envInt("DB_POOL_MAX_CONNS", 4, 1, 10)),
		MaxSavedDecks:           envInt("MAX_SAVED_DECKS", 30, 1, 100),
		MaxMatchHistory:         envInt("MAX_MATCH_HISTORY", 10, 1, 50),
		AllowBotOnlyMatches:     allowBotOnly,
	}
}
