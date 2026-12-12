package main

import (
	"encoding/hex"
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm/clause"
)

const liveUserTimeout = 90 * time.Second
const liveUserTabLimit = 16
const liveUserModeHeader = "X-Live-Users-Mode"

type LiveUserSetting struct {
	ID      int `gorm:"primaryKey;autoIncrement:false"`
	Enabled bool
}

type liveUserMode struct {
	enabled  bool
	revision int64
	header   string
}

var defaultLiveUserMode = liveUserMode{header: "0:false"}

type liveUserTab struct {
	lastSeen time.Time
	visible  bool
}

// Presence is short-lived and belongs to the running LMS server.
type liveUserStore struct {
	mu        sync.Mutex
	mode      atomic.Pointer[liveUserMode]
	tabs      map[string]map[string]liveUserTab
	nextPrune time.Time
}

func (s *liveUserStore) currentMode() liveUserMode {
	if mode := s.mode.Load(); mode != nil {
		return *mode
	}
	return defaultLiveUserMode
}

// The caller holds mu while publishing a mode and modifying the tab store.
func (s *liveUserStore) setModeLocked(enabled bool, now time.Time) liveUserMode {
	revision := max(now.UnixMilli(), s.currentMode().revision+1)
	mode := liveUserMode{enabled: enabled, revision: revision, header: fmt.Sprintf("%d:%t", revision, enabled)}
	if !enabled {
		s.tabs = nil
	}
	s.mode.Store(&mode)
	return mode
}

func (s *Server) initLiveUserSetting() error {
	if err := s.db.AutoMigrate(&LiveUserSetting{}); err != nil {
		return err
	}
	var setting LiveUserSetting
	if err := s.db.Limit(1).Find(&setting, "id = ?", 1).Error; err != nil {
		return err
	}
	s.liveUsers.mu.Lock()
	defer s.liveUsers.mu.Unlock()
	s.liveUsers.setModeLocked(setting.Enabled, time.Now())
	return nil
}

func (s *Server) updateLiveUserSetting(c *fiber.Ctx) error {
	var input struct {
		Enabled *bool `json:"enabled"`
	}
	if c.BodyParser(&input) != nil || input.Enabled == nil {
		return fiber.ErrBadRequest
	}
	store := &s.liveUsers
	store.mu.Lock()
	defer store.mu.Unlock()
	setting := LiveUserSetting{ID: 1, Enabled: *input.Enabled}
	if err := s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "id"}},
		DoUpdates: clause.AssignmentColumns([]string{"enabled"}),
	}).Create(&setting).Error; err != nil {
		return err
	}
	mode := store.setModeLocked(setting.Enabled, time.Now())
	c.Set(liveUserModeHeader, mode.header)
	c.Set("Cache-Control", "no-store")
	return c.JSON(fiber.Map{"enabled": mode.enabled})
}

func (s *liveUserStore) prune(now time.Time) {
	for userID, tabs := range s.tabs {
		for tabID, tab := range tabs {
			if now.Sub(tab.lastSeen) >= liveUserTimeout {
				delete(tabs, tabID)
			}
		}
		if len(tabs) == 0 {
			delete(s.tabs, userID)
		}
	}
	s.nextPrune = now.Add(30 * time.Second)
}

func (s *liveUserStore) touch(userID, tabID string, visible bool, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.currentMode().enabled {
		return
	}
	if !now.Before(s.nextPrune) {
		s.prune(now)
	}
	if s.tabs == nil {
		s.tabs = make(map[string]map[string]liveUserTab)
	}
	tabs := s.tabs[userID]
	if tabs == nil {
		tabs = make(map[string]liveUserTab)
		s.tabs[userID] = tabs
	}
	if _, exists := tabs[tabID]; !exists && len(tabs) >= liveUserTabLimit {
		var oldestID string
		var oldest time.Time
		for id, tab := range tabs {
			if oldestID == "" || tab.lastSeen.Before(oldest) {
				oldestID, oldest = id, tab.lastSeen
			}
		}
		delete(tabs, oldestID)
	}
	tabs[tabID] = liveUserTab{lastSeen: now, visible: visible}
}

func (s *liveUserStore) remove(userID, tabID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.tabs[userID], tabID)
	if len(s.tabs[userID]) == 0 {
		delete(s.tabs, userID)
	}
}

func (s *liveUserStore) snapshot(now time.Time) map[string]liveUserTab {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune(now)
	users := make(map[string]liveUserTab, len(s.tabs))
	for userID, tabs := range s.tabs {
		var latest liveUserTab
		for _, tab := range tabs {
			if tab.lastSeen.After(latest.lastSeen) {
				latest.lastSeen = tab.lastSeen
			}
			latest.visible = latest.visible || tab.visible
		}
		users[userID] = latest
	}
	return users
}

func validLiveTabID(id string) bool {
	if len(id) != 32 {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

func (s *Server) updateLivePresence(c *fiber.Ctx) error {
	mode := s.liveUsers.currentMode()
	c.Set(liveUserModeHeader, mode.header)
	if !mode.enabled {
		return c.SendStatus(fiber.StatusNoContent)
	}
	var in struct {
		TabID   string `json:"tabId"`
		Visible bool   `json:"visible"`
	}
	if c.BodyParser(&in) != nil || !validLiveTabID(in.TabID) {
		return fiber.ErrBadRequest
	}
	s.liveUsers.touch(c.Locals("userID").(string), in.TabID, in.Visible, time.Now())
	return c.SendStatus(fiber.StatusNoContent)
}

func (s *Server) leaveLivePresence(c *fiber.Ctx) error {
	tabID := c.Params("tabId")
	if !validLiveTabID(tabID) {
		return fiber.ErrBadRequest
	}
	s.liveUsers.remove(c.Locals("userID").(string), tabID)
	return c.SendStatus(fiber.StatusNoContent)
}

func (s *Server) listLiveUsers(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	mode := s.liveUsers.currentMode()
	c.Set(liveUserModeHeader, mode.header)
	if !mode.enabled {
		return c.SendStatus(fiber.StatusNoContent)
	}
	now := time.Now()
	online := s.liveUsers.snapshot(now)
	type row struct {
		ID       string    `json:"id"`
		Name     string    `json:"name"`
		Username string    `json:"username"`
		Role     string    `json:"role"`
		LastSeen time.Time `json:"lastSeen"`
		Visible  bool      `json:"visible"`
	}
	rows := make([]row, 0, len(online))
	if len(online) > 0 {
		ids := make([]string, 0, len(online))
		for id := range online {
			ids = append(ids, id)
		}
		var users []*User
		err := s.db.Select("id, username, role, tutor_id, peserta_didik_id").
			Where("id IN ? AND is_active = ?", ids, true).Find(&users).Error
		if err != nil {
			return err
		}
		if err := s.fillUserNames(users...); err != nil {
			return err
		}
		for _, user := range users {
			tab := online[user.ID]
			rows = append(rows, row{user.ID, user.Nama, user.Username, user.Role, tab.lastSeen, tab.visible})
		}
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].LastSeen.Equal(rows[j].LastSeen) {
				return rows[i].Username < rows[j].Username
			}
			return rows[i].LastSeen.After(rows[j].LastSeen)
		})
	}
	return c.JSON(fiber.Map{"users": rows, "checkedAt": now, "expiresAfterSeconds": int(liveUserTimeout.Seconds())})
}
