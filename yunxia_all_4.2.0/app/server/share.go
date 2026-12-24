package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"time"
)

func handleShare(w http.ResponseWriter, r *http.Request) {
	if roleOf(r) != "admin" {
		http.Error(w, "administrator required", 403)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method == http.MethodGet {
		ensureSessions()
		type item struct {
			Token, Role string
			Expires     time.Time
		}
		out := []item{}
		sessMu.Lock()
		for t, s := range sessions {
			if s.User == "限时分享" && time.Now().Before(s.Expires) {
				out = append(out, item{t, s.Role, s.Expires})
			}
		}
		sessMu.Unlock()
		json.NewEncoder(w).Encode(map[string]any{"ok": true, "items": out})
		return
	}
	if r.Method == http.MethodDelete {
		var in struct {
			Token string `json:"token"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		sessMu.Lock()
		delete(sessions, in.Token)
		saveSessionsLocked()
		sessMu.Unlock()
		json.NewEncoder(w).Encode(map[string]any{"ok": true})
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	var in struct {
		Minutes int  `json:"minutes"`
		Control bool `json:"control"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in) != nil {
		http.Error(w, "invalid json", 400)
		return
	}
	if in.Minutes < 1 || in.Minutes > 10080 {
		http.Error(w, "有效期须为1分钟至7天", 400)
		return
	}
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	tok := hex.EncodeToString(b)
	role := "viewer"
	if in.Control {
		role = "controller"
	}
	ensureSessions()
	sessMu.Lock()
	sessions[tok] = session{User: "限时分享", Role: role, Expires: time.Now().Add(time.Duration(in.Minutes) * time.Minute)}
	saveSessionsLocked()
	sessMu.Unlock()
	json.NewEncoder(w).Encode(map[string]any{"ok": true, "token": tok, "role": role, "expires": time.Now().Add(time.Duration(in.Minutes) * time.Minute)})
}
