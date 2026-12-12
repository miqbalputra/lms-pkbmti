package main

import (
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
)

func TestLiveUsersExpiryAndMultipleTabs(t *testing.T) {
	var store liveUserStore
	now := time.Now()
	store.mu.Lock()
	store.setModeLocked(true, now)
	store.mu.Unlock()
	store.touch("guru-1", "first", true, now)
	store.touch("guru-1", "second", false, now.Add(time.Second))
	if users := store.snapshot(now.Add(time.Second)); len(users) != 1 || !users["guru-1"].visible || !users["guru-1"].lastSeen.Equal(now.Add(time.Second)) {
		t.Fatalf("presence was not merged by account: %+v", users)
	}
	store.remove("guru-1", "first")
	if users := store.snapshot(now.Add(2 * time.Second)); len(users) != 1 || users["guru-1"].visible {
		t.Fatalf("leaving one tab should keep the second tab: %+v", users)
	}
	if users := store.snapshot(now.Add(time.Second + liveUserTimeout)); len(users) != 0 {
		t.Fatalf("expired signal still online: %+v", users)
	}
}

func TestLiveUsersAccessAndLogout(t *testing.T) {
	s, app := setupE2EServer(t)
	admin, _ := getAdminToken(t, app)
	tutor := Tutor{Nama: "Tutor Live User"}
	if err := s.db.Create(&tutor).Error; err != nil {
		t.Fatal(err)
	}
	user := User{Username: "guru-online", Role: "guru", IsActive: true, TutorID: &tutor.ID}
	if err := s.db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	teacher, err := s.token(user, s.cfg.AccessSecret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	call := func(method, path, token string, body any, want int) []byte {
		t.Helper()
		res, err := makeRequest(app, method, path, token, body, "")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != want {
			t.Fatalf("%s %s status = %d, want %d: %s (%v)", method, path, res.StatusCode, want, data, err)
		}
		return data
	}

	const list = "/api/live-users"
	const presence = "/api/auth/presence"
	const settings = "/api/live-users/settings"
	tab := strings.Repeat("a", 32)
	call("GET", list, "", nil, 401)
	call("GET", list, teacher, nil, 403)
	call("PUT", settings, teacher, fiber.Map{"enabled": true}, 403)
	call("PUT", settings, admin, fiber.Map{}, 400)
	call("GET", list, admin, nil, 204)
	call("POST", presence, teacher, fiber.Map{"tabId": tab, "visible": true}, 204)
	if len(s.liveUsers.snapshot(time.Now())) != 0 {
		t.Fatal("disabled monitoring accepted a heartbeat")
	}
	call("PUT", settings, admin, fiber.Map{"enabled": true}, 200)
	restarted := &Server{db: s.db}
	if err := restarted.initLiveUserSetting(); err != nil || !restarted.liveUsers.currentMode().enabled {
		t.Fatalf("enabled setting did not survive a restart: %v", err)
	}
	call("POST", presence, "", fiber.Map{"tabId": tab}, 401)
	call("POST", presence, teacher, fiber.Map{"tabId": "invalid"}, 400)
	call("POST", presence, teacher, fiber.Map{"tabId": tab, "visible": true, "userId": "spoofed"}, 204)
	var status struct {
		Users []struct {
			ID, Name, Username, Role string
			Visible                  bool
		}
	}
	if err := json.Unmarshal(call("GET", list, admin, nil, 200), &status); err != nil {
		t.Fatal(err)
	}
	if len(status.Users) != 1 || status.Users[0].ID != user.ID || status.Users[0].Name != tutor.Nama || !status.Users[0].Visible {
		t.Fatalf("unexpected live users: %+v", status.Users)
	}

	// A different account cannot remove the teacher's tab, even with its ID.
	call("DELETE", presence+"/"+tab, admin, nil, 204)
	if !s.liveUsers.snapshot(time.Now())[user.ID].visible {
		t.Fatal("admin's tab disconnect removed the teacher's presence")
	}
	call("DELETE", presence+"/"+tab, teacher, nil, 204)
	if err := json.Unmarshal(call("GET", list, admin, nil, 200), &status); err != nil || len(status.Users) != 0 {
		t.Fatalf("disconnected account still listed: %+v (%v)", status.Users, err)
	}

	call("POST", presence, teacher, fiber.Map{"tabId": tab, "visible": true}, 204)
	call("PUT", settings, admin, fiber.Map{"enabled": false}, 200)
	call("GET", list, admin, nil, 204)
	call("POST", presence, teacher, fiber.Map{"tabId": tab, "visible": true}, 204)
	if len(s.liveUsers.snapshot(time.Now())) != 0 {
		t.Fatal("disabled monitoring kept presence data")
	}
	if err := restarted.initLiveUserSetting(); err != nil || restarted.liveUsers.currentMode().enabled {
		t.Fatalf("disabled setting did not survive a restart: %v", err)
	}
}
