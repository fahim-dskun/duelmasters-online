package bot

import (
	"duel-masters/game/cards"
	"duel-masters/game/decks"
	"duel-masters/game/match"
	"fmt"
	"os"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
)

func TestMain(m *testing.M) {
	logrus.SetLevel(logrus.ErrorLevel)
	for _, set := range cards.Sets {
		for uid, ctor := range *set {
			if ctor == nil {
				continue
			}
			match.AddCard(uid, ctor)
		}
	}
	os.Exit(m.Run())
}

func TestHeadlessBotSimulation100Matches(t *testing.T) {
	premade := decks.ListPremadeDecks()
	if len(premade) < 2 {
		t.Fatalf("expected pre-made decks loaded, got %d", len(premade))
	}

	const total1v1 = 100
	const total2v2 = 10

	t.Run("1v1_100_seeded_matches", func(t *testing.T) {
		var wg sync.WaitGroup
		sem := make(chan struct{}, 8)
		errs := make(chan string, total1v1+total2v2)

		var mu sync.Mutex
		completed := 0
		beginnerWins := 0
		defaultWins := 0
		totalTurns := 0

		for i := 0; i < total1v1; i++ {
			idx := i
			wg.Add(1)
			go func() {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()

				sys := match.NewSystem()
				done := make(chan match.MatchResultRecord, 1)
				sys.OnMatchResult = func(rec match.MatchResultRecord) {
					select {
					case done <- rec:
					default:
					}
				}
				ended := make(chan struct{}, 1)

				d1 := premade[idx%len(premade)]
				d2 := premade[(idx*3+1)%len(premade)]

				diff1, diff2 := "default", "beginner"
				if idx%3 == 1 {
					diff1, diff2 = "default", "default"
				} else if idx%3 == 2 {
					diff1, diff2 = "beginner", "beginner"
				}

				m := sys.NewMatch(
					fmt.Sprintf("sim-1v1-%d", idx),
					"bot-a", "Bot A", d1.Cards,
					"bot-b", "Bot B", d2.Cards,
					false, false,
					match.FormatDescriptor{ID: "regular", Name: "Regular"},
					"",
				)
				m.EnableArenaRules()
				m.SetTurnTimer(match.TimerPresetUnlimited, 0)
				m.SetAllowBotOnly(true)
				m.SetSkipOpening(idx >= 8)
				m.SetBotConfig(0, 0, int64(10000+idx))
				m.Seats[0].IsBot = true
				m.Seats[0].BotDifficulty = diff1
				m.Seats[0].DeckName = d1.Name
				m.Seats[2].IsBot = true
				m.Seats[2].BotDifficulty = diff2
				m.Seats[2].DeckName = d2.Name
				m.SetOnMatchEnded(func(string) {
					select {
					case ended <- struct{}{}:
					default:
					}
				})
				m.InitializeBots()

				select {
				case <-ended:
					// Match finished cleanly!
					var rec match.MatchResultRecord
					select {
					case rec = <-done:
					case <-time.After(500 * time.Millisecond):
						m.Dispose()
						errs <- fmt.Sprintf("match %d ended without OnMatchResult", idx)
						return
					}
					if rec.WinnerTeam < 0 && rec.OutcomeType != "no_contest" {
						m.Dispose()
						errs <- fmt.Sprintf("match %d invalid winnerTeam=%d outcome=%s", idx, rec.WinnerTeam, rec.OutcomeType)
						return
					}
					mu.Lock()
					completed++
					totalTurns += rec.Turns
					if rec.WinnerTeam == 0 {
						if diff1 == "default" {
							defaultWins++
						} else {
							beginnerWins++
						}
					} else if rec.WinnerTeam == 1 {
						if diff2 == "default" {
							defaultWins++
						} else {
							beginnerWins++
						}
					}
					mu.Unlock()
					m.Dispose()
				case <-time.After(25 * time.Second):
					stateDump := m.DebugState()
					m.Dispose()
					errs <- fmt.Sprintf("match %d (%s/%s vs %s/%s) timed out (stalled!): %s", idx, d1.ID, diff1, d2.ID, diff2, stateDump)
				}
			}()
		}

		wg.Wait()
		close(errs)
		for e := range errs {
			t.Errorf("sim error: %s", e)
		}
		if completed != total1v1 {
			t.Fatalf("expected %d completed 1v1 bot matches, got %d", total1v1, completed)
		}
		t.Logf("1v1 Simulation Summary: %d/%d completed cleanly, avg turns=%.1f, default wins=%d, beginner wins=%d",
			completed, total1v1, float64(totalTurns)/float64(completed), defaultWins, beginnerWins)
	})

	t.Run("2v2_10_seeded_matches", func(t *testing.T) {
		var wg sync.WaitGroup
		sem := make(chan struct{}, 2)
		errs := make(chan string, total2v2)

		var mu sync.Mutex
		completed := 0
		for i := 0; i < total2v2; i++ {
			idx := i
			wg.Add(1)
			go func() {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()

				sys := match.NewSystem()
				done := make(chan match.MatchResultRecord, 1)
				sys.OnMatchResult = func(rec match.MatchResultRecord) {
					select {
					case done <- rec:
					default:
					}
				}
				ended := make(chan struct{}, 1)

				seats := [4]match.SeatConfig{
					{UID: "bot-1", Username: "Bot A1", Deck: premade[idx%len(premade)].Cards, IsBot: true, BotDifficulty: "default"},
					{UID: "bot-2", Username: "Bot A2", Deck: premade[(idx+1)%len(premade)].Cards, IsBot: true, BotDifficulty: "beginner"},
					{UID: "bot-3", Username: "Bot B1", Deck: premade[(idx+2)%len(premade)].Cards, IsBot: true, BotDifficulty: "default"},
					{UID: "bot-4", Username: "Bot B2", Deck: premade[(idx+3)%len(premade)].Cards, IsBot: true, BotDifficulty: "beginner"},
				}
				m := sys.NewTeamMatch(fmt.Sprintf("sim-2v2-%d", idx), seats, false, match.FormatDescriptor{ID: "regular", Name: "Regular"}, "")
				m.EnableArenaRules()
				m.SetTurnTimer(match.TimerPresetUnlimited, 0)
				m.SetAllowBotOnly(true)
				m.SetSkipOpening(idx >= 2)
				m.SetBotConfig(0, 0, int64(50000+idx))
				m.SetOnMatchEnded(func(string) {
					select {
					case ended <- struct{}{}:
					default:
					}
				})
				mStart := time.Now()
				m.InitializeBots()

				select {
				case <-ended:
					elapsed := time.Since(mStart)
					select {
					case rec := <-done:
						if rec.Format != "2v2" {
							errs <- fmt.Sprintf("2v2 match %d wrong format %s", idx, rec.Format)
						}
						if elapsed > 2*time.Second {
							t.Logf("2v2 slow match idx=%d elapsed=%v turns=%d outcome=%s", idx, elapsed, rec.Turns, rec.OutcomeType)
						}
					case <-time.After(500 * time.Millisecond):
						errs <- fmt.Sprintf("2v2 match %d missing OnMatchResult", idx)
					}
					mu.Lock()
					completed++
					mu.Unlock()
					m.Dispose()
				case <-time.After(75 * time.Second):
					stateDump := m.DebugState()
					buf := make([]byte, 16384)
					n := runtime.Stack(buf, true)
					m.Dispose()
					errs <- fmt.Sprintf("2v2 match %d timed out: %s\nSTACKS:\n%s", idx, stateDump, string(buf[:n]))
				}
			}()
		}

		wg.Wait()
		close(errs)
		for e := range errs {
			t.Errorf("2v2 sim error: %s", e)
		}
		if completed != total2v2 {
			t.Fatalf("expected %d completed 2v2 bot matches, got %d", total2v2, completed)
		}
	})
}
