package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type deviceProfile struct {
	Alias         string `json:"alias"`
	Note          string `json:"note"`
	Favorite      bool   `json:"favorite"`
	LastConnected int64  `json:"last_connected"`
}

var deviceProfilesMu sync.Mutex

func deviceProfilesPath() string { return filepath.Join(varDir(), "device_profiles.json") }
func loadDeviceProfiles() map[string]deviceProfile {
	deviceProfilesMu.Lock()
	defer deviceProfilesMu.Unlock()
	out := map[string]deviceProfile{}
	if b, e := os.ReadFile(deviceProfilesPath()); e == nil {
		_ = json.Unmarshal(b, &out)
	}
	return out
}
func saveDeviceProfile(id string, p deviceProfile) error {
	deviceProfilesMu.Lock()
	defer deviceProfilesMu.Unlock()
	all := map[string]deviceProfile{}
	if b, e := os.ReadFile(deviceProfilesPath()); e == nil {
		_ = json.Unmarshal(b, &all)
	}
	all[id] = p
	b, _ := json.MarshalIndent(all, "", "  ")
	if e := os.MkdirAll(varDir(), 0700); e != nil {
		return e
	}
	tmp := deviceProfilesPath() + ".tmp"
	if e := os.WriteFile(tmp, b, 0600); e != nil {
		return e
	}
	return os.Rename(tmp, deviceProfilesPath())
}
func touchDeviceProfile(id string) {
	if id == "" {
		return
	}
	all := loadDeviceProfiles()
	p := all[id]
	p.LastConnected = time.Now().Unix()
	_ = saveDeviceProfile(id, p)
}
func handleDeviceProfile(w http.ResponseWriter, r *http.Request) {
	if !apiAdmin(w, r) {
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method == http.MethodGet {
		json.NewEncoder(w).Encode(map[string]any{"ok": true, "profiles": loadDeviceProfiles()})
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	var in struct {
		ID       string `json:"id"`
		Alias    string `json:"alias"`
		Note     string `json:"note"`
		Favorite bool   `json:"favorite"`
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		http.Error(w, "invalid json", 400)
		return
	}
	in.ID = strings.TrimSpace(in.ID)
	in.Alias = strings.TrimSpace(in.Alias)
	in.Note = strings.TrimSpace(in.Note)
	if in.ID == "" || len(in.ID) > 160 || len(in.Alias) > 40 || len(in.Note) > 160 {
		http.Error(w, "invalid profile", 400)
		return
	}
	old := loadDeviceProfiles()[in.ID]
	old.Alias = in.Alias
	old.Note = in.Note
	old.Favorite = in.Favorite
	if e := saveDeviceProfile(in.ID, old); e != nil {
		http.Error(w, "save failed", 500)
		return
	}
	json.NewEncoder(w).Encode(map[string]any{"ok": true})
}
