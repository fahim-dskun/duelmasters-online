package match

import (
	"duel-masters/internal"
	"runtime/debug"
	"sync"
	"sync/atomic"

	"github.com/sirupsen/logrus"
)

type EventExecutionStrategy int

const (
	SequentialEvent EventExecutionStrategy = iota
	ParallelEvent
)

type EventLoop struct {
	stopped sync.Once
	running atomic.Bool
	events  chan func()
	exit    chan struct{}
}

func NewEventLoop() *EventLoop {
	el := &EventLoop{
		events: make(chan func(), 128),
		exit:   make(chan struct{}),
	}

	// Set here rather than in start so that the loop does not look stopped in
	// the window between constructing it and its goroutine being scheduled.
	el.running.Store(true)

	return el
}

// isRunning reports whether the loop's goroutine is still alive. A stopped match
// whose loop is still running is stuck in, or spinning on, an event.
func (el *EventLoop) isRunning() bool {
	return el.running.Load()
}

func (el *EventLoop) start() {
	defer internal.Recover()
	defer el.running.Store(false)
	defer logrus.Debug("Stopped event loop")

	for {
		select {
		case <-el.exit:
			// events is deliberately left open. Senders schedule onto it from
			// their own goroutines, so closing it here would turn a scheduled
			// event into a send on a closed channel.
			return
		case event := <-el.events:
			// Process every queued authoritative gameplay event. The old loop
			// silently discarded new joins, turn endings and attacks whenever
			// they arrived while another event was running.
			el.process(event)
		}
	}
}

func (el *EventLoop) stop() {

	// Closing rather than sending means stopping never blocks the caller. An
	// event may currently be processing and waiting for a player action, in
	// which case the loop only reaches its select once the caller has disposed
	// the players and the abandoned prompt has unwound. Closing also makes
	// repeated stops safe, and makes stopping a loop that has already exited a
	// no-op instead of a goroutine that blocks on the send forever.
	el.stopped.Do(func() {
		close(el.exit)
	})

}

func (el *EventLoop) schedule(event func(), strategy EventExecutionStrategy) {
	if event == nil {
		return
	}
	select {
	case <-el.exit:
		return
	default:
	}
	switch strategy {
	case ParallelEvent:
		go func() { defer recoverEvent(); event() }()
	case SequentialEvent:
		// Bounded nonblocking queue: no goroutine is left waiting when an
		// untrusted socket floods the match while a card prompt is pending.
		select {
		case <-el.exit:
			return
		case el.events <- event:
			return
		default:
			logrus.Warn("Match event queue at capacity; rejected incoming event")
		}
	}
}

func (el *EventLoop) process(event func()) {

	defer recoverEvent()

	event()

}

// recoverEvent ends the event in progress. An event that was waiting for a
// player when the match was disposed aborts through NextAction, which is an
// ordinary shutdown rather than a fault, so it is not reported as one. Anything
// else is a real panic and keeps its warning and stack trace.
func recoverEvent() {

	r := recover()

	if r == nil {
		return
	}

	if IsMatchDisposed(r) {
		logrus.Debug("Abandoned an event because the match was disposed")
		return
	}
	if IsPlayerEliminated(r) {
		logrus.Debug("Abandoned an event because the prompted player was eliminated")
		return
	}

	logrus.Warnf("%v", r)
	debug.PrintStack()

}
