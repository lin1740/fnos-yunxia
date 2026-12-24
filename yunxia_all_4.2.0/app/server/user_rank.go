// 4.0.6：匿名安装统计（「你是第几位用户」）。
//
// 设计口径（与用户确认）：
//   - 一台飞牛 NAS = 一位用户；不是按浏览器、不是按账号。
//   - 只统计全新安装本版本的新用户；从旧版本升级上来的老用户（没有 .stats_eligible
//     标记）不补报，避免历史测试设备把序号刷高。
//   - 匿名 ID：优先对 /etc/machine-id 做加盐 SHA-256；取不到时用数据目录里
//     随机生成的 install_id 兜底。原始 machine-id / install_id 永不上传。
//   - 首次成功上报后后端分配固定序号，本地缓存；之后不再重复上报。
//   - 离线或后端异常时不影响投屏；本地自动积压，后台定时重试补报，由后端去重。
//   - 不收集账号、手机号、投屏内容等任何隐私信息。
package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	userRankDefaultURL   = "https://yunxia-stats.lin1740.com/api/install"
	userRankSalt         = "yunxia-user-rank-v1"
	userRankEligibleFile = ".stats_eligible"
)

type userRankState struct {
	UID         string `json:"uid"`
	Rank        int    `json:"rank"`
	Skipped     bool   `json:"skipped,omitempty"`
	LastVersion string `json:"last_version,omitempty"`
	UpdatedAt   int64  `json:"updated_at,omitempty"`
}

var (
	rankMu        sync.Mutex
	rankWake      = make(chan struct{}, 1)
	rankHTTP      = &http.Client{Timeout: 8 * time.Second}
	rankLastWarn  time.Time
	rankLastWarnM string
)

func userRankPath() string { return filepath.Join(varDir(), "user_rank.json") }

// 全新安装标记由 install_callback 在不存在 users.json（即全新安装）时写入；
// 升级回调不会写，所以旧版本升级上来的设备没有该标记，不参与新用户统计。
func userRankEligible() bool {
	_, err := os.Stat(filepath.Join(varDir(), userRankEligibleFile))
	return err == nil
}

func userRankInstallURL() string {
	if u := strings.TrimSpace(os.Getenv("YUNXIA_STATS_URL")); u != "" {
		return u
	}
	return userRankDefaultURL
}

func readTrimmedFile(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// 读取本地统计缓存（调用方负责 rankMu）。
func readUserRankLocked() userRankState {
	var st userRankState
	if b, err := os.ReadFile(userRankPath()); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	return st
}

func writeUserRankLocked(st userRankState) {
	dir := varDir()
	if dir == "" {
		return
	}
	_ = os.MkdirAll(dir, 0o755)
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(userRankPath(), b, 0o600)
}

func randomInstallID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	return hex.EncodeToString(b)
}

// 计算并持久化匿名统计 ID。持久化是为了卸载重装后仍保持同一 ID，避免重复计数。
func userRankUID() string {
	rankMu.Lock()
	defer rankMu.Unlock()
	st := readUserRankLocked()
	if len(st.UID) == 64 {
		return st.UID
	}

	raw := readTrimmedFile("/etc/machine-id")
	prefix := "machine:"
	if raw == "" {
		prefix = "fallback:"
		idPath := filepath.Join(varDir(), "install_id")
		raw = readTrimmedFile(idPath)
		if raw == "" {
			raw = randomInstallID()
			if raw == "" {
				return ""
			}
			if dir := varDir(); dir != "" {
				_ = os.MkdirAll(dir, 0o755)
				_ = os.WriteFile(idPath, []byte(raw+"\n"), 0o600)
			}
		}
	}

	sum := sha256.Sum256([]byte(userRankSalt + "|" + prefix + raw))
	uid := hex.EncodeToString(sum[:])
	st.UID = uid
	writeUserRankLocked(st)
	return uid
}

func rankWarnThrottled(msg string) {
	rankMu.Lock()
	defer rankMu.Unlock()
	if msg == rankLastWarnM && time.Since(rankLastWarn) < time.Hour {
		return
	}
	rankLastWarn = time.Now()
	rankLastWarnM = msg
	log.Printf("用户统计：暂时无法上报（%s），已保留本地记录，稍后自动重试", msg)
}

// 4.1.5：从旧版本升级上来的真实用户同样计入一次性匿名统计；
// 旧安装可能已经写入 skipped，新版不再把它当作永久跳过，只要还没有 Rank 就补报一次，
// 同一台 NAS 仍由 UID 在后端去重，不会重复计数。
func reportUserRank() bool {
	uid := userRankUID()
	if uid == "" {
		return false
	}
	payload, _ := json.Marshal(map[string]string{
		"id":       uid,
		"version":  VERSION,
		"platform": "fnos",
	})
	req, err := http.NewRequest(http.MethodPost, userRankInstallURL(), bytes.NewReader(payload))
	if err != nil {
		rankWarnThrottled("request")
		return false
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Yunxia-Install", "1")
	req.Header.Set("User-Agent", "yunxia/"+VERSION)

	resp, err := rankHTTP.Do(req)
	if err != nil {
		rankWarnThrottled("network")
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
		rankWarnThrottled("http")
		return false
	}
	var out struct {
		OK   bool `json:"ok"`
		Rank int  `json:"rank"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<10)).Decode(&out); err != nil || !out.OK || out.Rank <= 0 {
		rankWarnThrottled("response")
		return false
	}

	rankMu.Lock()
	st := readUserRankLocked()
	st.UID = uid
	st.Rank = out.Rank
	st.LastVersion = VERSION
	st.UpdatedAt = time.Now().Unix()
	writeUserRankLocked(st)
	rankMu.Unlock()
	return true
}

// 后台统计协程：启动时尝试一次；未成功则每 5 分钟重试，打开关于页时也会唤醒。
func rankReporter() {
	var last time.Time
	for {
		rankMu.Lock()
		st := readUserRankLocked()
		// 已登记过序号的老用户，版本变化时也上报一次当前版本，供后台统计升级分布。
		need := st.Rank == 0 || st.LastVersion != VERSION
		rankMu.Unlock()
		if need && (last.IsZero() || time.Since(last) >= 20*time.Second) {
			last = time.Now()
			reportUserRank()
		}
		select {
		case <-rankWake:
		case <-time.After(5 * time.Minute):
		}
	}
}

func handleUserRank(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		writeJSON(w, map[string]any{"ok": false, "reason": "method"})
		return
	}
	rankMu.Lock()
	st := readUserRankLocked()
	rankMu.Unlock()
	if st.Rank > 0 {
		if st.LastVersion != VERSION {
			select {
			case rankWake <- struct{}{}:
			default:
			}
		}
		writeJSON(w, map[string]any{"ok": true, "rank": st.Rank})
		return
	}
	// 未上报成功：唤醒后台协程重试，不阻塞页面。
	select {
	case rankWake <- struct{}{}:
	default:
	}
	writeJSON(w, map[string]any{"ok": true, "rank": 0, "pending": true})
}
