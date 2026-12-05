package main

import (
	"context"
	cryptorand "crypto/rand"
	"encoding/hex"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"duel-masters/api"
	"duel-masters/db"
	_ "duel-masters/game/bot"
	"duel-masters/game/cards"
	"duel-masters/game/match"
	"duel-masters/internal"

	"github.com/joho/godotenv"
	"github.com/sirupsen/logrus"
)

var (
	openInBrowser = flag.Bool("open", true, "Open the game in the default browser")
	portOverride  = flag.String("port", "", "Port to listen on (overrides the port env value)")
)

func init() {
	err := godotenv.Load()
	if err != nil {
		logrus.Debug("Failed to load .env file")
	}

	logrus.SetFormatter(&logrus.TextFormatter{})

	loglevel := strings.ToLower(os.Getenv("log_level"))

	switch loglevel {
	case "debug":
		logrus.SetLevel(logrus.DebugLevel)
	case "info":
		logrus.SetLevel(logrus.InfoLevel)
	case "warn":
		logrus.SetLevel(logrus.WarnLevel)
	case "error":
		logrus.SetLevel(logrus.ErrorLevel)
	default:
		loglevel = "info"
		logrus.SetLevel(logrus.InfoLevel)
	}

	logrus.Infof("Using log level %s", loglevel)

	rand.Seed(time.Now().UnixNano())
}

func main() {
	flag.Parse()

	if strings.TrimSpace(*portOverride) != "" {
		os.Setenv("port", strings.TrimSpace(*portOverride))
	} else if value := strings.TrimSpace(os.Getenv("PORT")); value != "" {
		os.Setenv("port", value)
	}
	if os.Getenv("RENDER") == "true" {
		os.Setenv("local_dev", "false")
	}
	ensureRuntimeConfig()

	for _, set := range cards.Sets {
		for uid, ctor := range *set {
			if ctor == nil {
				continue
			}
			match.AddCard(uid, ctor)
		}
	}

	match.InitDecks()

	matchSystem := match.NewSystem()
	go matchSystem.StartTicker()

	cfg := internal.LoadRuntimeConfig()
	var store db.Store
	if cfg.DatabaseURL != "" {
		pg, err := db.NewPostgresStore(context.Background(), cfg.DatabaseURL, cfg.DatabaseURLUnpooled, cfg.DBPoolMaxConns)
		if err != nil {
			logrus.Warnf("PostgreSQL unavailable (%v); continuing in guest-only mode", err)
			cfg.AuthEnabled = false
		} else {
			store = pg
			defer pg.Close()
			logrus.Info("Connected to PostgreSQL account store")
		}
	} else {
		logrus.Info("DATABASE_URL not configured; running in guest-only mode")
		cfg.AuthEnabled = false
	}

	// Setup API
	API := api.NewWithConfig(matchSystem, store, cfg)

	api.CreateCardCache()

	go checkForAutoRestart()

	port := os.Getenv("port")
	if port == "" {
		port = "3001"
	}

	if *openInBrowser {
		url := "http://localhost:" + port
		time.AfterFunc(700*time.Millisecond, func() {
			if err := openURL(url); err != nil {
				logrus.Debugf("Could not open the browser: %v", err)
			}
		})
	}

	API.Start(port)

}

// ensureRuntimeConfig keeps a fresh executable playable with no setup file.
// The generated session secret is process-local; rooms and tokens intentionally
// reset when the server restarts.
func ensureRuntimeConfig() {
	if strings.TrimSpace(os.Getenv("port")) == "" {
		os.Setenv("port", "3001")
	}
	if strings.TrimSpace(os.Getenv("secret")) != "" {
		if os.Getenv("local_dev") != "true" && len(os.Getenv("secret")) < 32 {
			logrus.Fatal("Non-development servers require a signing secret of at least 32 characters; remove the secret to generate a random one")
		}
		return
	}

	bytes := make([]byte, 32)
	if _, err := cryptorand.Read(bytes); err != nil {
		panic(fmt.Errorf("could not generate a signing secret: %w", err))
	}
	os.Setenv("secret", hex.EncodeToString(bytes))
	logrus.Warn("No signing secret was configured; generated one for this process. Rooms and invite links reset when the server restarts.")
}

func openURL(url string) error {
	var command *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		command = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		command = exec.Command("open", url)
	default:
		command = exec.Command("xdg-open", url)
	}
	return command.Start()
}

func checkForAutoRestart() {

	if os.Getenv("restart_after") == "" {
		logrus.Debug("No autorestart policy found")
		return
	}

	n, err := strconv.Atoi(os.Getenv("restart_after"))

	if err != nil {
		panic(err)
	}

	d := time.Now().Add(time.Second * time.Duration(n))

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	logrus.Info(fmt.Sprintf("Scheduled to shutdown %s", d.Format("2 Jan 2006 15:04")))

	for range ticker.C {

		if time.Now().After(d) {
			logrus.Info("Performing scheduled shutdown")
			os.Exit(0)
		}

	}

}
