package internal

import (
	"sync"
	"time"
)

type entry struct {
	Attempts     int
	FirstAttempt time.Time
	WindowMs     int64
}

var store map[string]*entry = map[string]*entry{}
var mutex = &sync.Mutex{}

func RateLimited(identifier string, requestsAllowed int, perMs int64) (rateLimited bool) {
	mutex.Lock()
	defer mutex.Unlock()

	now := time.Now()
	if len(store) > 2048 {
		for k, v := range store {
			w := v.WindowMs
			if w <= 0 {
				w = perMs
			}
			if v.FirstAttempt.Add(time.Duration(w) * time.Millisecond).Before(now) {
				delete(store, k)
			}
		}
	}

	e, ok := store[identifier]

	if !ok {
		store[identifier] = &entry{
			Attempts:     1,
			FirstAttempt: now,
			WindowMs:     perMs,
		}
		return false
	}

	if e.FirstAttempt.Add(time.Duration(perMs) * time.Millisecond).Before(now) {
		e.FirstAttempt = now
		e.Attempts = 0
		e.WindowMs = perMs
	}

	if e.Attempts >= requestsAllowed {
		return true
	}

	e.Attempts += 1
	return false

}
