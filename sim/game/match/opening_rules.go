package match

import (
	"math/rand"
	"time"
)

const openingDuration = 10 * time.Second
const revealDuration = 2500 * time.Millisecond

// All opening state is owned by joinMu. Choices are never sent to opponents
// until the round is locked. Seats are the existing match IDs (1..4).
type openingState struct {
	phase       string
	round       int
	deadline    time.Time
	remainingMs int64
	paused      bool
	reps        [2]byte
	repAuto     [2]bool
	votes       [5]byte
	picks       [2]string
	autoPicked  [2]bool
	winner      int
	wake        chan struct{}
}

func openingTeam(seat byte, team bool) int {
	if seat == 0 || (!team && seat > 2) || seat > 4 {
		return -1
	}
	if (!team && seat == 2) || (team && seat >= 3) {
		return 1
	}
	return 0
}
func validPick(s string) bool { return s == "rock" || s == "paper" || s == "scissors" }
func randomPick() string      { return [...]string{"rock", "paper", "scissors"}[rand.Intn(3)] }
func roundWinner(a, b string) int {
	if a == b {
		return -1
	}
	if (a == "rock" && b == "scissors") || (a == "paper" && b == "rock") || (a == "scissors" && b == "paper") {
		return 0
	}
	return 1
}
func chooseRepresentative(first byte, a, b byte) byte {
	if a != 0 && (b == 0 || a == b) {
		return a
	}
	if a == 0 && b != 0 {
		return b
	}
	return first + byte(rand.Intn(2))
}
func (o *openingState) accept(seat byte, teamDuel bool, phase string, round int, vote byte, pick string, now time.Time) bool {
	team := openingTeam(seat, teamDuel)
	if team < 0 || phase != o.phase || round != o.round || !now.Before(o.deadline) {
		return false
	}
	switch phase {
	case "nominate":
		if !teamDuel || openingTeam(vote, true) != team || o.votes[seat] != 0 {
			return false
		}
		o.votes[seat] = vote
	case "choose":
		if o.reps[team] != seat || o.picks[team] != "" || !validPick(pick) {
			return false
		}
		o.picks[team] = pick
	default:
		return false
	}
	return true
}
func (o *openingState) complete() bool {
	if o.phase == "nominate" {
		return o.votes[1] != 0 && o.votes[2] != 0 && o.votes[3] != 0 && o.votes[4] != 0
	}
	return o.phase == "choose" && o.picks[0] != "" && o.picks[1] != ""
}
