package tests

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"duel-masters/api"
	"duel-masters/db"
	_ "duel-masters/game/bot"
	"duel-masters/game/cards"
	_ "duel-masters/game/cards/dm01"
	_ "duel-masters/game/cards/dm02"
	"duel-masters/game/decks"
	"duel-masters/game/match"
	"duel-masters/internal"
)

func init() {
	for _, set := range cards.Sets {
		for uid, ctor := range *set {
			if ctor != nil {
				match.AddCard(uid, ctor)
			}
		}
	}
}

// TestLoadAndResourceFootprint measures concurrent API, gzip, room/bot memory,
// and goroutine cleanup characteristics relevant to Render Free (512 MB RAM / 0.1 CPU).
func TestLoadAndResourceFootprint(t *testing.T) {
	t.Setenv("secret", "load-test-secret-0123456789abcdef")
	t.Setenv("local_dev", "false")
	t.Setenv("RENDER", "false")

	cfg := internal.LoadRuntimeConfig()
	cfg.AppEnv = "test"
	cfg.AuthEnabled = true
	cfg.MaxRoomsPerSession = 64
	cfg.MaxActiveRooms = 64
	cfg.MaxActiveMatches = 64
	cfg.MaxConcurrentBotMatches = 64
	cfg.MaxActiveBots = 128
	cfg.MaxSpectatorsPerRoom = 8
	cfg.MaxSavedDecks = 30
	cfg.MaxMatchHistory = 10

	api.CreateCardCache()
	store := db.NewMemoryStore()
	a := api.NewWithConfig(match.NewSystem(), store, cfg)
	srv := httptest.NewServer(a.Handler())
	defer srv.Close()

	// 1. Measure /api/cards & /api/decks/premade throughput + gzip compression ratio.
	client := &http.Client{Timeout: 10 * time.Second}
	checkGzip := func(path string) (rawBytes int, gzBytes int, dur time.Duration) {
		start := time.Now()
		reqRaw, _ := http.NewRequest("GET", srv.URL+path, nil)
		reqRaw.Header.Set("Origin", srv.URL)
		respRaw, err := client.Do(reqRaw)
		if err != nil {
			t.Fatalf("GET %s raw failed: %v", path, err)
		}
		if respRaw.StatusCode != http.StatusOK {
			t.Fatalf("GET %s raw status=%d", path, respRaw.StatusCode)
		}
		bRaw, _ := io.ReadAll(respRaw.Body)
		respRaw.Body.Close()

		reqGz, _ := http.NewRequest("GET", srv.URL+path, nil)
		reqGz.Header.Set("Origin", srv.URL)
		reqGz.Header.Set("Accept-Encoding", "gzip")
		respGz, err := client.Do(reqGz)
		if err != nil {
			t.Fatalf("GET %s gzip failed: %v", path, err)
		}
		if respGz.StatusCode != http.StatusOK {
			respGz.Body.Close()
			t.Fatalf("GET %s gz status=%d", path, respGz.StatusCode)
		}
		defer respGz.Body.Close()
		var buf bytes.Buffer
		_, _ = io.Copy(&buf, respGz.Body)
		if respGz.Header.Get("Content-Encoding") == "gzip" {
			gr, err := gzip.NewReader(bytes.NewReader(buf.Bytes()))
			if err != nil {
				t.Fatalf("invalid gzip body from %s: %v", path, err)
			}
			_, _ = io.ReadAll(gr)
			gr.Close()
		}
		return len(bRaw), buf.Len(), time.Since(start)
	}

	cardsRaw, cardsGz, cardsDur := checkGzip("/api/cards")
	premadeRaw, premadeGz, premadeDur := checkGzip("/api/decks/templates")
	if cardsRaw == 0 || cardsGz >= cardsRaw {
		t.Fatalf("expected compressed /api/cards payload: raw=%d gz=%d", cardsRaw, cardsGz)
	}
	if premadeRaw < 1000 || premadeGz >= premadeRaw {
		t.Fatalf("expected compressed /api/decks/templates payload: raw=%d gz=%d", premadeRaw, premadeGz)
	}
	t.Logf("GZIP /api/cards: raw=%dB gz=%dB (%.1f%% reduction) elapsed=%v",
		cardsRaw, cardsGz, 100.0*(1-float64(cardsGz)/float64(cardsRaw)), cardsDur)
	t.Logf("GZIP /api/decks/templates: raw=%dB gz=%dB (%.1f%% reduction) elapsed=%v",
		premadeRaw, premadeGz, 100.0*(1-float64(premadeGz)/float64(premadeRaw)), premadeDur)

	// 2. Concurrent read burst across /api/rooms (40 concurrent requests).
	const concurrentReqs = 40
	var wg sync.WaitGroup
	errs := make(chan error, concurrentReqs)
	burstStart := time.Now()
	for i := 0; i < concurrentReqs; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req, _ := http.NewRequest("GET", srv.URL+"/api/rooms", nil)
			req.Header.Set("Origin", srv.URL)
			resp, err := client.Do(req)
			if err != nil {
				errs <- err
				return
			}
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent /api/rooms error: %v", err)
	}
	t.Logf("Concurrent /api/rooms (%d reqs): %v", concurrentReqs, time.Since(burstStart))

	// 3. Spin up 8 concurrent 1v1 bot matches, measure heap + goroutine footprint, then dispose cleanly.
	runtime.GC()
	var beforeMem runtime.MemStats
	runtime.ReadMemStats(&beforeMem)
	beforeGoroutines := runtime.NumGoroutine()

	premade := decks.ListPremadeDecks()
	if len(premade) < 2 {
		t.Fatalf("expected pre-made decks")
	}
	type createdRoom struct {
		id    string
		token string
	}
	var created []createdRoom
	for i := 0; i < 8; i++ {
		payload := map[string]any{
			"username": "LoadTester",
			"mode":     "1v1",
			"public":   false,
			"deck":     premade[1].Cards,
		}
		raw, _ := json.Marshal(payload)
		req, _ := http.NewRequest("POST", srv.URL+"/api/rooms", bytes.NewReader(raw))
		req.Header.Set("Origin", srv.URL)
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("create room %d: %v", i, err)
		}
		var out struct {
			Token string `json:"token"`
			Room  struct {
				ID string `json:"id"`
			} `json:"room"`
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("create room %d status=%d body=%s", i, resp.StatusCode, strings.TrimSpace(string(b)))
		}
		if err := json.Unmarshal(b, &out); err != nil {
			t.Fatalf("decode room %d: %v", i, err)
		}
		created = append(created, createdRoom{id: out.Room.ID, token: out.Token})

		// Add Beginner bot opponent.
		botBody, _ := json.Marshal(map[string]any{
			"difficulty": "beginner",
			"deckId":     premade[0].ID,
		})
		botReq, _ := http.NewRequest("POST", srv.URL+"/api/rooms/"+out.Room.ID+"/bots", bytes.NewReader(botBody))
		botReq.Header.Set("Origin", srv.URL)
		botReq.Header.Set("Content-Type", "application/json")
		botReq.Header.Set("Authorization", "Bearer "+out.Token)
		botResp, err := client.Do(botReq)
		if err != nil {
			t.Fatalf("add bot room %d: %v", i, err)
		}
		botResp.Body.Close()
		if botResp.StatusCode != http.StatusOK {
			t.Fatalf("add bot room %d status=%d", i, botResp.StatusCode)
		}

		// Start each bot match so engine + bot goroutines spawn.
		startReq, _ := http.NewRequest("POST", srv.URL+"/api/rooms/"+out.Room.ID+"/start", nil)
		startReq.Header.Set("Origin", srv.URL)
		startReq.Header.Set("Authorization", "Bearer "+out.Token)
		startResp, err := client.Do(startReq)
		if err != nil {
			t.Fatalf("start room %d: %v", i, err)
		}
		startResp.Body.Close()
		if startResp.StatusCode != http.StatusOK {
			t.Fatalf("start room %d status=%d", i, startResp.StatusCode)
		}
	}

	time.Sleep(350 * time.Millisecond)
	var peakMem runtime.MemStats
	runtime.ReadMemStats(&peakMem)
	peakGoroutines := runtime.NumGoroutine()

	// Dispose all rooms cleanly via leave seat and check bounded cleanup.
	for _, r := range created {
		delReq, _ := http.NewRequest("DELETE", srv.URL+"/api/rooms/"+r.id+"/seat", nil)
		delReq.Header.Set("Origin", srv.URL)
		delReq.Header.Set("Authorization", "Bearer "+r.token)
		delResp, err := client.Do(delReq)
		if err == nil {
			delResp.Body.Close()
		}
	}
	time.Sleep(300 * time.Millisecond)
	runtime.GC()
	var afterMem runtime.MemStats
	runtime.ReadMemStats(&afterMem)

	heapDeltaMB := float64(int64(peakMem.HeapAlloc)-int64(beforeMem.HeapAlloc)) / (1024 * 1024)
	t.Logf("8 Concurrent Bot Matches: heapDelta=%.2fMB, peakHeap=%.2fMB, goroutines before=%d peak=%d after=%d",
		heapDeltaMB, float64(peakMem.HeapAlloc)/(1024*1024), beforeGoroutines, peakGoroutines, runtime.NumGoroutine())
}
