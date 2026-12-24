package main

// 首装或重装后先说明再赞赏。之后按安装实例计时，升级保留记录。
import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	tipDelayDays = 7
	onboardFile  = "onboard.json"
	stampFile    = ".install_stamp"
)

type onboardState struct {
	InstallStamp string `json:"install_stamp"`
	SeenStamp    string `json:"seen_stamp"`
	SeenAt       int64  `json:"seen_at"`
	TipShown     bool   `json:"tip_shown"`
	TipAt        int64  `json:"tip_at"`
}

var onboardMu sync.Mutex

func onboardPath() string { return filepath.Join(varDir(), onboardFile) }

func loadOnboard() onboardState {
	var st onboardState
	b, err := os.ReadFile(onboardPath())
	if err == nil && len(b) > 0 {
		_ = json.Unmarshal(b, &st)
	}
	return st
}

func saveOnboard(st onboardState) error {
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	p := onboardPath()
	if err = os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		return err
	}
	if err = os.WriteFile(p+".tmp", b, 0600); err != nil {
		return err
	}
	return os.Rename(p+".tmp", p)
}

// installStamp 每次安装都会得到一个全新标记（install_callback 写入，升级脚本不写）。
// 读不到就是升级上来的老用户：返回空，说明层不弹——升级不打扰。
func installStamp() string {
	b, err := os.ReadFile(filepath.Join(varDir(), stampFile))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func onboardStatus(st onboardState, stamp string) map[string]any {
	needAbout := stamp != "" && st.SeenStamp != stamp
	now := time.Now().Unix()
	needTip := !needAbout && (st.TipAt <= 0 || now-st.TipAt >= tipDelayDays*86400)
	return map[string]any{
		"need_about":  needAbout,
		"need_tip":    needTip,
		"tip_days":    tipDelayDays,
		"tip_shown":   st.TipShown,
		"seen":        st.SeenStamp == stamp && stamp != "",
		"install_id":  stamp,
		"server_time": time.Now().Unix(),
	}
}

// 在同一把锁内领取本次提示，避免多个标签页同时弹出。
func handleOnboard(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	onboardMu.Lock()
	defer onboardMu.Unlock()
	st, stamp := loadOnboard(), installStamp()
	if r.Method == http.MethodGet {
		writeJSON(w, onboardStatus(st, stamp))
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", 405)
		return
	}
	var req struct {
		Action string
		Stamp  string
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req) != nil {
		http.Error(w, "invalid request", 400)
		return
	}
	if req.Stamp != "" && req.Stamp != stamp {
		http.Error(w, "installation changed", 409)
		return
	}
	now := time.Now().Unix()
	switch req.Action {
	case "about_closed":
		if stamp != "" && st.SeenStamp != stamp {
			st = onboardState{InstallStamp: stamp, SeenStamp: stamp, SeenAt: now}
		}
	case "claim_tip", "tip_closed":
	default:
		http.Error(w, "invalid action", 400)
		return
	}
	show := req.Action != "tip_closed" && onboardStatus(st, stamp)["need_tip"] == true
	if show || req.Action == "tip_closed" {
		st.TipShown = true
		st.TipAt = now
	}
	if err := saveOnboard(st); err != nil {
		http.Error(w, "unable to save reminder state", 500)
		return
	}
	out := onboardStatus(st, stamp)
	out["show_tip"] = show
	writeJSON(w, out)
}
