package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// API 密钥只保存 SHA-256 摘要；完整密钥仅在创建成功的响应中出现一次。
type apiKeyRecord struct {
	ID       string   `json:"id"`
	Note     string   `json:"note"`
	Prefix   string   `json:"prefix"`
	Suffix   string   `json:"suffix"`
	Hash     string   `json:"hash,omitempty"`
	Scopes   []string `json:"scopes"`
	Created  string   `json:"created_at"`
	LastUsed string   `json:"last_used_at,omitempty"`
	Disabled bool     `json:"disabled"`
}

var apiKeyMu sync.Mutex

func apiKeysPath() string { return filepath.Join(varDir(), "api_keys.json") }

func loadAPIKeysLocked() []apiKeyRecord {
	var keys []apiKeyRecord
	b, err := os.ReadFile(apiKeysPath())
	if err == nil {
		_ = json.Unmarshal(b, &keys)
	}
	return keys
}

func saveAPIKeysLocked(keys []apiKeyRecord) error {
	p := apiKeysPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(keys, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err = os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func apiAdmin(w http.ResponseWriter, r *http.Request) bool {
	s, ok := getSession(r)
	if !ok || s.Role != "admin" {
		http.Error(w, `{"ok":false,"reason":"admin_required"}`, http.StatusForbidden)
		return false
	}
	return true
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, e := rand.Read(b); e != nil {
		return ""
	}
	return hex.EncodeToString(b)
}
func keyDigest(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

func cleanScopes(in []string) []string {
	allowed := map[string]bool{"status:read": true, "devices:read": true, "devices:write": true, "control:write": true, "agent:control": true, "apps:read": true, "apps:write": true, "container:write": true, "exec:write": true, "screen:read": true}
	out := make([]string, 0, len(allowed))
	seen := map[string]bool{}
	for _, s := range in {
		if allowed[s] && !seen[s] {
			out = append(out, s)
			seen[s] = true
		}
	}
	if len(out) == 0 {
		out = []string{"status:read"}
	}
	return out
}

func handleAPIKeys(w http.ResponseWriter, r *http.Request) {
	if !apiAdmin(w, r) {
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	apiKeyMu.Lock()
	defer apiKeyMu.Unlock()
	keys := loadAPIKeysLocked()
	if r.Method == http.MethodGet {
		public := append([]apiKeyRecord(nil), keys...)
		for i := range public {
			public[i].Hash = ""
		}
		json.NewEncoder(w).Encode(map[string]any{"ok": true, "keys": public})
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	var in struct {
		Note   string   `json:"note"`
		Scopes []string `json:"scopes"`
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		http.Error(w, "invalid json", 400)
		return
	}
	in.Note = strings.TrimSpace(in.Note)
	if len([]rune(in.Note)) > 80 {
		http.Error(w, "note too long", 400)
		return
	}
	id, secret := randomHex(8), randomHex(24)
	if id == "" || secret == "" {
		http.Error(w, "random source unavailable", 500)
		return
	}
	plain := "ae4_" + id + "_" + secret
	rec := apiKeyRecord{ID: id, Note: in.Note, Prefix: plain[:12], Suffix: plain[len(plain)-6:], Hash: keyDigest(plain), Scopes: cleanScopes(in.Scopes), Created: time.Now().Format(time.RFC3339)}
	keys = append(keys, rec)
	if saveAPIKeysLocked(keys) != nil {
		http.Error(w, "save failed", 500)
		return
	}
	rec.Hash = ""
	json.NewEncoder(w).Encode(map[string]any{"ok": true, "key": rec, "secret": plain})
}

func handleAPIKeyAction(w http.ResponseWriter, r *http.Request) {
	if !apiAdmin(w, r) {
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	var in struct{ ID, Action string }
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		http.Error(w, "invalid json", 400)
		return
	}
	apiKeyMu.Lock()
	defer apiKeyMu.Unlock()
	keys := loadAPIKeysLocked()
	found := false
	for i := 0; i < len(keys); i++ {
		if keys[i].ID != in.ID {
			continue
		}
		found = true
		switch in.Action {
		case "disable":
			keys[i].Disabled = true
		case "enable":
			keys[i].Disabled = false
		case "revoke":
			keys = append(keys[:i], keys[i+1:]...)
		default:
			http.Error(w, "invalid action", 400)
			return
		}
		break
	}
	if !found {
		http.Error(w, "not found", 404)
		return
	}
	if saveAPIKeysLocked(keys) != nil {
		http.Error(w, "save failed", 500)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]bool{"ok": true})
}

func authenticateAPIKey(r *http.Request, scope string) bool {
	h := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(h) < 8 || !strings.EqualFold(h[:7], "Bearer ") {
		return false
	}
	token := strings.TrimSpace(h[7:])
	sum := keyDigest(token)
	apiKeyMu.Lock()
	defer apiKeyMu.Unlock()
	keys := loadAPIKeysLocked()
	for i := range keys {
		if keys[i].Disabled || keys[i].Hash != sum {
			continue
		}
		allowed := false
		for _, s := range keys[i].Scopes {
			if s == scope {
				allowed = true
				break
			}
		}
		if !allowed {
			return false
		}
		// 限制落盘频率，避免高频 API 轮询持续写 NAS 磁盘。
		last, _ := time.Parse(time.RFC3339, keys[i].LastUsed)
		if time.Since(last) >= time.Minute {
			keys[i].LastUsed = time.Now().Format(time.RFC3339)
			_ = saveAPIKeysLocked(keys)
		}
		return true
	}
	return false
}

func requireAPIKey(scope string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if !authenticateAPIKey(r, scope) {
			http.Error(w, `{"ok":false,"reason":"invalid_api_key_or_scope"}`, http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func handleExtensionStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	// scrcpy 只在画面变化时才发帧，静止桌面会被「5 秒无帧」误判成没画面。
	// 所以只要视频会话在线就算有画面，另附 last_frame_age 供调用方自己判断是否静止。
	alive := scrcpyVideoOn.Load() || time.Now().Unix()-lastFrame.Load() <= 5
	tr := "screenrecord"
	if scrcpyVideoOn.Load() {
		tr = "scrcpy-tcp"
	}
	age := int64(-1)
	if t := lastFrame.Load(); t > 0 {
		age = time.Now().Unix() - t
	}
	json.NewEncoder(w).Encode(map[string]any{
		"ok": true, "video": alive, "fps": curFPS.Load(), "viewers": viewers,
		"transport": tr, "last_frame_age": age,
	})
}
