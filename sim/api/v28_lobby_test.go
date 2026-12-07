package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"duel-masters/game/match"
)

func decodeRoomView(t *testing.T, recBody []byte) lobbyRoomView {
	t.Helper()
	var view lobbyRoomView
	if err := json.Unmarshal(recBody, &view); err != nil {
		t.Fatalf("decode view failed: %v", err)
	}
	return view
}

func TestV28RoomDefaultsTimersSpectatorsSwapsReplayAndCleanup(t *testing.T) {
	t.Setenv("secret", "v28-comprehensive-test-signing-secret")
	api := New(match.NewSystem())

	// 1. Health reports 1.0.0-beta.1.
	hr := lobbyRequest(t, api.healthHandler, http.MethodGet, "/api/health", nil, "", "10.1.0.1", "")
	if hr.Code != http.StatusOK || !strings.Contains(hr.Body.String(), `"version":"1.0.0-beta.1"`) {
		t.Fatalf("unexpected health response: %d %s", hr.Code, hr.Body.String())
	}

	// 2. Default visibility is Public, default timer is 90s ("default"), avatars persisted.
	hostCreate := lobbyRequest(t, api.createRoomHandler, http.MethodPost, "/api/rooms", map[string]any{
		"username": "Alice",
		"avatar":   "crimson-blaze",
		"mode":     "1v1",
		"deck":     lobbyTestDeck("alice"),
	}, "", "10.1.0.2", "")
	if hostCreate.Code != http.StatusCreated {
		t.Fatalf("create failed: %d %s", hostCreate.Code, hostCreate.Body.String())
	}
	host := decodeRoomResponse(t, hostCreate)
	roomID := host.Room.ID
	if !host.Room.Public || host.Room.TurnTimer != "default" || host.Room.TurnDurationSeconds != 90 {
		t.Fatalf("unexpected defaults: %+v", host.Room)
	}
	if !host.Room.AllowSpectators || !host.Room.SpectatorRevealHands || host.Room.Seats[0].Avatar != "crimson-blaze" {
		t.Fatalf("unexpected spectator/avatar defaults: %+v", host.Room)
	}

	// 3. Invalid timer preset rejected; non-host settings rejected; host updates settings.
	badTimer := lobbyRequest(t, api.updateSettingsHandler, http.MethodPut, "/api/rooms/"+roomID+"/settings", map[string]any{
		"turnTimer": "hyper-bogus",
	}, host.Token, "10.1.0.2", roomID)
	if badTimer.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for bogus timer preset, got %d", badTimer.Code)
	}

	// Guest joins seat 2.
	guestJoin := lobbyRequest(t, api.joinRoomHandler, http.MethodPost, "/api/rooms/"+roomID+"/join", map[string]any{
		"username": "Bob",
		"avatar":   "aqua-oracle",
		"deck":     lobbyTestDeck("bob"),
	}, "", "10.1.0.3", roomID)
	if guestJoin.Code != http.StatusOK {
		t.Fatalf("guest join failed: %d %s", guestJoin.Code, guestJoin.Body.String())
	}
	guest := decodeRoomResponse(t, guestJoin)

	nonHostSet := lobbyRequest(t, api.updateSettingsHandler, http.MethodPut, "/api/rooms/"+roomID+"/settings", map[string]any{
		"turnTimer": "turbo",
	}, guest.Token, "10.1.0.3", roomID)
	if nonHostSet.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-host settings, got %d", nonHostSet.Code)
	}

	hostSet := lobbyRequest(t, api.updateSettingsHandler, http.MethodPut, "/api/rooms/"+roomID+"/settings", map[string]any{
		"turnTimer":            "unlimited",
		"spectatorRevealHands": false,
	}, host.Token, "10.1.0.2", roomID)
	if hostSet.Code != http.StatusOK {
		t.Fatalf("host settings failed: %d %s", hostSet.Code, hostSet.Body.String())
	}
	updatedView := decodeRoomView(t, hostSet.Body.Bytes())
	if updatedView.TurnTimer != "unlimited" || updatedView.TurnDurationSeconds != 0 || updatedView.SpectatorRevealHands {
		t.Fatalf("settings did not apply: %+v", updatedView)
	}

	// 4. Full room still lets a 3rd user join as Spectator!
	specJoin := lobbyRequest(t, api.joinRoomHandler, http.MethodPost, "/api/rooms/"+roomID+"/join", map[string]any{
		"username": "Watcher",
		"avatar":   "eclipse-reaper",
		"spectate": true,
		"deck":     lobbyTestDeck("watcher"),
	}, "", "10.1.0.4", roomID)
	if specJoin.Code != http.StatusOK {
		t.Fatalf("spectator join when player seats full failed: %d %s", specJoin.Code, specJoin.Body.String())
	}
	spec := decodeRoomResponse(t, specJoin)
	if !spec.Room.IsSpectator || spec.Room.SpectatorCount != 1 {
		t.Fatalf("expected spectator role: %+v", spec.Room)
	}

	// Spectator cannot steal an occupied seat directly.
	steal := lobbyRequest(t, api.takeSeatHandler, http.MethodPost, "/api/rooms/"+roomID+"/take-seat", map[string]any{
		"seat": 2,
	}, spec.Token, "10.1.0.4", roomID)
	if steal.Code != http.StatusConflict {
		t.Fatalf("expected 409 stealing occupied seat, got %d", steal.Code)
	}

	// 5. Mutual swap request & accept between Watcher (spectator) and Bob (seat 2).
	swapReq := lobbyRequest(t, api.swapRequestHandler, http.MethodPost, "/api/rooms/"+roomID+"/swap-request", map[string]any{
		"targetSeat": 2,
	}, spec.Token, "10.1.0.4", roomID)
	if swapReq.Code != http.StatusOK {
		t.Fatalf("swap request failed: %d %s", swapReq.Code, swapReq.Body.String())
	}
	// Sender cannot accept their own swap request.
	selfAccept := lobbyRequest(t, api.swapRespondHandler, http.MethodPost, "/api/rooms/"+roomID+"/swap-respond", map[string]any{
		"accept": true,
	}, spec.Token, "10.1.0.4", roomID)
	if selfAccept.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for requester self-accept, got %d", selfAccept.Code)
	}
	// Target Bob accepts.
	acceptSwap := lobbyRequest(t, api.swapRespondHandler, http.MethodPost, "/api/rooms/"+roomID+"/swap-respond", map[string]any{
		"accept": true,
	}, guest.Token, "10.1.0.3", roomID)
	if acceptSwap.Code != http.StatusOK {
		t.Fatalf("swap accept failed: %d %s", acceptSwap.Code, acceptSwap.Body.String())
	}
	afterSwap := decodeRoomView(t, acceptSwap.Body.Bytes())
	if !afterSwap.IsSpectator || afterSwap.Seats[1].Username != "Watcher" || !afterSwap.Seats[1].Ready {
		t.Fatalf("swap did not exchange Watcher and Bob cleanly: %+v", afterSwap)
	}

	// 6. Start match -> persistent replay reset -> ready gating -> Match #2.
	start1 := lobbyRequest(t, api.startRoomHandler, http.MethodPost, "/api/rooms/"+roomID+"/start", nil, host.Token, "10.1.0.2", roomID)
	if start1.Code != http.StatusOK {
		t.Fatalf("start match 1 failed: %d %s", start1.Code, start1.Body.String())
	}
	v1 := decodeRoomView(t, start1.Body.Bytes())
	if !v1.Started || v1.MatchID == "" {
		t.Fatalf("expected started match: %+v", v1)
	}

	// Seated player's roomToken cannot request /spectate while match is active.
	cheatSpec := lobbyRequest(t, api.spectateRoomHandler, http.MethodPost, "/api/rooms/"+roomID+"/spectate", nil, host.Token, "10.1.0.2", roomID)
	if cheatSpec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for seated player calling spectate, got %d", cheatSpec.Code)
	}

	// Spectator's room token returns duel spectator token with avatar.
	specDuel := lobbyRequest(t, api.roomTokenHandler, http.MethodPost, "/api/rooms/"+roomID+"/token", nil, guest.Token, "10.1.0.3", roomID)
	if specDuel.Code != http.StatusOK {
		t.Fatalf("spectator duel token failed: %d %s", specDuel.Code, specDuel.Body.String())
	}
	var specTok roomTokenResponse
	if err := json.Unmarshal(specDuel.Body.Bytes(), &specTok); err != nil || !specTok.Spectator || specTok.Avatar != "aqua-oracle" {
		t.Fatalf("unexpected spectator duel token: %+v err=%v", specTok, err)
	}

	// Simulate match end callback resetting the room for replay.
	api.lobby.resetAfterMatch(roomID, v1.MatchID)

	afterEnd := lobbyRequest(t, api.getRoomHandler, http.MethodGet, "/api/rooms/"+roomID, nil, host.Token, "10.1.0.2", roomID)
	endView := decodeRoomView(t, afterEnd.Body.Bytes())
	if endView.Started || endView.Seats[0].Ready || endView.Seats[1].Ready || endView.SpectatorCount != 1 {
		t.Fatalf("replay reset failed to reset ready/preserve members: %+v", endView)
	}

	// Start should be blocked until both players ready up again.
	earlyStart := lobbyRequest(t, api.startRoomHandler, http.MethodPost, "/api/rooms/"+roomID+"/start", nil, host.Token, "10.1.0.2", roomID)
	if earlyStart.Code != http.StatusConflict {
		t.Fatalf("expected 409 when starting before replay ready, got %d", earlyStart.Code)
	}

	// Both players ready up & host switches timer to long (120s).
	if r := lobbyRequest(t, api.setReadyHandler, http.MethodPost, "/api/rooms/"+roomID+"/ready", map[string]any{"ready": true}, host.Token, "10.1.0.2", roomID); r.Code != http.StatusOK {
		t.Fatalf("host ready failed: %d", r.Code)
	}
	if r := lobbyRequest(t, api.setReadyHandler, http.MethodPost, "/api/rooms/"+roomID+"/ready", map[string]any{"ready": true}, spec.Token, "10.1.0.4", roomID); r.Code != http.StatusOK {
		t.Fatalf("watcher ready failed: %d", r.Code)
	}
	lobbyRequest(t, api.updateSettingsHandler, http.MethodPut, "/api/rooms/"+roomID+"/settings", map[string]any{"turnTimer": "long"}, host.Token, "10.1.0.2", roomID)
	start2 := lobbyRequest(t, api.startRoomHandler, http.MethodPost, "/api/rooms/"+roomID+"/start", nil, host.Token, "10.1.0.2", roomID)
	if start2.Code != http.StatusOK {
		t.Fatalf("start match 2 failed: %d %s", start2.Code, start2.Body.String())
	}

	// 7. Inactivity warning (<60s remaining) and 5-minute automatic close + notice.
	idleCreate := lobbyRequest(t, api.createRoomHandler, http.MethodPost, "/api/rooms", map[string]any{
		"username": "IdleHost",
		"mode":     "1v1",
		"public":   false,
	}, "", "10.1.0.5", "")
	idleRoom := decodeRoomResponse(t, idleCreate)

	api.lobby.mu.Lock()
	api.lobby.rooms[idleRoom.Room.ID].LastActivityAt = time.Now().Add(-4*time.Minute - 30*time.Second)
	api.lobby.mu.Unlock()

	warnViewRes := lobbyRequest(t, api.getRoomHandler, http.MethodGet, "/api/rooms/"+idleRoom.Room.ID, nil, idleRoom.Token, "10.1.0.5", idleRoom.Room.ID)
	warnView := decodeRoomView(t, warnViewRes.Body.Bytes())
	if warnView.InactivityWarningSeconds <= 0 || warnView.InactivityWarningSeconds > 60 {
		t.Fatalf("expected inactivity warning <=60s, got %d", warnView.InactivityWarningSeconds)
	}

	// Passive getRoom must NOT extend LastActivityAt; exceeding 5m closes room with tombstone notice.
	api.lobby.mu.Lock()
	api.lobby.rooms[idleRoom.Room.ID].LastActivityAt = time.Now().Add(-5*time.Minute - 2*time.Second)
	api.lobby.mu.Unlock()

	closedRes := lobbyRequest(t, api.getRoomHandler, http.MethodGet, "/api/rooms/"+idleRoom.Room.ID, nil, idleRoom.Token, "10.1.0.5", idleRoom.Room.ID)
	closedView := decodeRoomView(t, closedRes.Body.Bytes())
	if !closedView.Expired || closedView.ClosedReason != "This room has been closed due to inactivity." {
		t.Fatalf("expected inactivity tombstone notice, got %+v", closedView)
	}

	// Active started match must NEVER be closed by 5m inactivity pruner.
	api.lobby.mu.Lock()
	api.lobby.pruneLocked(time.Now().Add(10 * time.Minute))
	stillRunning := api.lobby.rooms[roomID]
	api.lobby.mu.Unlock()
	if stillRunning == nil {
		t.Fatal("started match room was improperly closed by inactivity pruner")
	}
}
