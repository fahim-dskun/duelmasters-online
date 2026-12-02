package match

import (
	"bytes"
	"duel-masters/internal"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/sirupsen/logrus"
)

type duelResultWebhookPlayer struct {
	UserID   string `json:"userId"`
	Username string `json:"username,omitempty"`
	Deck     string `json:"deck,omitempty"`
	Team     int    `json:"team"`
	Seat     int    `json:"seat"`
}

type duelResultWebhookPayload struct {
	MatchID         string                    `json:"matchId"`
	MatchName       string                    `json:"matchName,omitempty"`
	FormatID        string                    `json:"formatId,omitempty"`
	FormatName      string                    `json:"formatName,omitempty"`
	StartedAt       string                    `json:"startedAt"`
	EndedAt         string                    `json:"endedAt"`
	DurationSeconds int64                     `json:"durationSeconds"`
	Turns           int                       `json:"turns"`
	WonByDisconnect bool                      `json:"wonByDisconnect"`
	WinnerTeam      int                       `json:"winnerTeam"`
	Players         []duelResultWebhookPlayer `json:"players"`
	Winner          *duelResultWebhookPlayer  `json:"winner,omitempty"`
	Loser           *duelResultWebhookPlayer  `json:"loser,omitempty"`
}

func (m *Match) sendMatchResultWebhook(duel DuelRecord) {
	webhookURL := os.Getenv("duel_result_webhook_url")
	if webhookURL == "" {
		logrus.Debug("Duel result webhook not configured, skipping")
		return
	}

	auth := os.Getenv("secret")
	if auth == "" {
		logrus.Warn("duel_result_webhook_url is set, but secret is missing; skipping match result webhook")
		return
	}

	payload := m.newDuelResultWebhookPayload(duel)
	logger := logrus.WithFields(logrus.Fields{
		"match_id":         payload.MatchID,
		"format_id":        payload.FormatID,
		"duration_seconds": payload.DurationSeconds,
	})

	go func() {
		defer internal.Recover()

		logger.Info("Sending duel result webhook")

		if err := sendDuelResultWebhook(webhookURL, auth, payload); err != nil {
			logger.WithError(err).Error("Failed to send duel result webhook")
			return
		}

		logger.Info("Duel result webhook sent successfully")
	}()
}

func (m *Match) newDuelResultWebhookPayload(duel DuelRecord) duelResultWebhookPayload {
	players := make([]duelResultWebhookPlayer, 0, 4)
	winnerIdx := -1
	for i, seat := range duel.Players {
		if seat.UID == "" {
			continue
		}
		players = append(players, duelResultWebhookPlayer{
			UserID: seat.UID, Username: seat.Username, Deck: seat.Deck,
			Team: i / 2, Seat: i % 2,
		})
		if seat.UID == duel.Winner {
			winnerIdx = i
		}
	}
	payload := duelResultWebhookPayload{
		MatchID: duel.UID, MatchName: m.MatchName,
		FormatID: m.FormatID, FormatName: m.FormatName,
		StartedAt:       time.Unix(duel.Started, 0).UTC().Format(time.RFC3339),
		EndedAt:         time.Unix(duel.Ended, 0).UTC().Format(time.RFC3339),
		DurationSeconds: max(0, duel.Ended-duel.Started),
		Turns:           duel.Turns, WonByDisconnect: duel.WonByDisconnect,
		Players: players, WinnerTeam: -1,
	}
	if winnerIdx >= 0 {
		payload.WinnerTeam = winnerIdx / 2
		payload.Winner = webhookPlayerAt(duel.Players, winnerIdx)
		opposingSeat := (1-winnerIdx/2)*2 + winnerIdx%2
		payload.Loser = webhookPlayerAt(duel.Players, opposingSeat)
	}
	return payload
}

func webhookPlayerAt(players [4]DuelRecordPlayer, index int) *duelResultWebhookPlayer {
	if index < 0 || index >= len(players) || players[index].UID == "" {
		return nil
	}
	return &duelResultWebhookPlayer{
		UserID: players[index].UID, Username: players[index].Username,
		Deck: players[index].Deck, Team: index / 2, Seat: index % 2,
	}
}

func sendDuelResultWebhook(webhookURL string, secret string, payload duelResultWebhookPayload) error {
	req, err := newDuelResultWebhookRequest(webhookURL, secret, payload)
	if err != nil {
		return err
	}

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return &webhookStatusError{statusCode: resp.StatusCode}
	}

	return nil
}

func newDuelResultWebhookRequest(webhookURL string, secret string, payload duelResultWebhookPayload) (*http.Request, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest(http.MethodPost, webhookURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(secret))

	return req, nil
}

type webhookStatusError struct {
	statusCode int
}

func (e *webhookStatusError) Error() string {
	return fmt.Sprintf("duel result webhook returned HTTP %d (%s)", e.statusCode, http.StatusText(e.statusCode))
}
