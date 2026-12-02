package match

import (
	"testing"
	"time"
)

// Four joins may be delivered during a single render/frame. Dropping queued
// sequential events used to leave matches stuck in the waiting room.
func TestSequentialQueuePreservesBursts(t *testing.T) {
	events := NewEventLoop()
	done := make(chan int, 16)
	for i := 0; i < 16; i++ {
		value := i
		events.schedule(func() { done <- value }, SequentialEvent)
	}
	go events.start()
	defer events.stop()

	for i := 0; i < 16; i++ {
		select {
		case received := <-done:
			if received != i {
				t.Fatalf("event %d arrived as %d", i, received)
			}
		case <-time.After(time.Second):
			t.Fatalf("sequential event %d was silently dropped", i)
		}
	}
}
