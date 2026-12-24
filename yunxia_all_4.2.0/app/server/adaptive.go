package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

var adaptState struct {
	sync.Mutex
	Bad, Good   int
	Last        time.Time
	Sample      time.Time
	Total, Idle uint64
}

// adaptSettle：采集通道刚接上的稳定期。换分辨率/自愈重建时浏览器侧的统计
// （丢帧、抖动、缓冲）会短暂失真，实测正是这段窗口里的采样把档位误降到了 1（360×800）。
// 稳定期内收到的样本直接忽略，不计数。
var adaptSettle time.Time

func noteCaptureReconnected() {
	adaptState.Lock()
	adaptState.Good, adaptState.Bad = 0, 0
	adaptSettle = time.Now()
	adaptState.Unlock()
}

func handleAdaptive(w http.ResponseWriter, r *http.Request) {
	if roleOf(r) != "admin" {
		http.Error(w, "administrator required", 403)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	var m struct{ Loss, Jitter, Kbps, BufferMS, DecodeMS, Drops, FPS float64 }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&m) != nil {
		http.Error(w, "invalid metrics", 400)
		return
	}
	streamSettingsMu.Lock()
	defer streamSettingsMu.Unlock()
	cfg := loadStreamSettings()
	if !cfg.Adaptive {
		json.NewEncoder(w).Encode(map[string]any{"ok": true, "changed": false})
		return
	}
	// 低动态和多标签重复上报都不作为降档依据。
	adaptState.Lock()
	defer adaptState.Unlock()
	if m.FPS < 8 || m.Loss < 0 || m.Loss > 1 || time.Since(adaptState.Sample) < 3500*time.Millisecond || time.Since(adaptSettle) < 15*time.Second || remoteTarget.Load() {
		writeJSON(w, map[string]any{"changed": false})
		return
	}
	if time.Since(adaptState.Sample) > 30*time.Second {
		adaptState.Good, adaptState.Bad = 0, 0
	}
	adaptState.Sample = time.Now()
	cpu := busyHost()
	// 2026-12-16：自适应降档只看「真实播放质量」：丢包、抖动、丢帧、抖动缓冲、单帧解码耗时。
	// 以前还带一条 (cpu && m.FPS < activeFps*0.78)——在 4 核软编机器（如 A8-7500）上宿主
	// 长年忙，这条几乎恒真：实测 adaptive.level 一路被推到 3，把采集长边从 960 压到 640
	// （手机竖屏只剩 288×640），用户反馈「WebRTC 糊」。而丢包/抖动/缓冲全是 0，画面并不卡。
	// 同理 good 不再要求 !cpu，否则降下去的画质永远回不来。
	// 2026-12-16（第二轮）：修掉 RTP 时间戳跑快（改按设备 PTS 推进）后实测原生 RTC 基线：
	// 432×960 时 rx≈25~34/s、dec≈22~34/s，丢包 0、抖动 0.02~0.06、单帧解码 0~1ms，
	// 但 Chromium 的 jitterBufferDelay 稳态就在 520~570ms（它自己的最小目标缓冲），
	// 以前按 145ms 判「缓冲过大」→ 稳态也永远算 bad，level 又被推到 1（360×800）。
	// 所以放宽缓冲阈值：稳定在 800ms 以内不算坏；超过 900ms 才是真的在积压（积压时旧版会涨到 1~3 秒）。
	// 2026-12-16（第三轮）：实测帧稀疏时 Chrome 的 RTP Jitter 估计会失真——1 帧/秒时
	// Jitter 飙到 0.2~1.2 秒（画面完全正常），旧判据 Jitter>0.10 又把 level 推到 2（324×720）。
	// 现在高抖动只在帧率足够（>=20fps）时才算降档依据；帧率 <8 的样本直接忽略（测量噪声太大）。
	bad := m.Loss > .04 || m.Drops > .15 || m.BufferMS > 900 || m.DecodeMS > 40 || (m.FPS >= 20 && m.Jitter > .12)
	good := m.Loss < .01 && m.Jitter < .08 && m.Drops < .04 && m.BufferMS < 750 && m.DecodeMS < 22
	if bad {
		adaptState.Bad++
		adaptState.Good = 0
	} else if good {
		adaptState.Good++
		adaptState.Bad = 0
	} else {
		adaptState.Good, adaptState.Bad = 0, 0
	}
	path := filepath.Join(varDir(), "adaptive.level")
	prev, _ := os.ReadFile(path)
	level, _ := strconv.Atoi(strings.TrimSpace(string(prev)))
	next := level
	if time.Since(adaptState.Last) >= 120*time.Second {
		if adaptState.Bad >= 8 && level < 3 {
			next++
		}
		if adaptState.Good >= 8 && (level > 0 || (level == 0 && m.Kbps >= float64(cfg.Bitrate)*.00085 && cfg.Bitrate < cfg.MaxRate)) {
			next--
		}
	}
	if next != level {
		if os.WriteFile(path+".tmp", []byte(strconv.Itoa(next)), 0600) != nil || os.Rename(path+".tmp", path) != nil {
			http.Error(w, "调整画质失败", 500)
			return
		}
		if os.WriteFile(filepath.Join(varDir(), "capture.restart"), []byte("adaptive\n"), 0600) != nil {
			_ = os.WriteFile(path, prev, 0600)
			http.Error(w, "通知采集失败", 500)
			return
		}
		adaptState.Last = time.Now()
		adaptState.Bad, adaptState.Good = 0, 0
	}
	writeJSON(w, map[string]any{"ok": true, "changed": next != level, "level": next, "busy": cpu})
}

func resetAdaptation() {
	adaptState.Lock()
	defer adaptState.Unlock()
	adaptState.Good, adaptState.Bad = 0, 0
	adaptState.Last = time.Now()
	_ = os.Remove(filepath.Join(varDir(), "adaptive.level"))
}

func busyHost() bool {
	data, err := os.ReadFile("/proc/stat")
	if err != nil {
		return false
	}
	fields := strings.Fields(strings.SplitN(string(data), "\n", 2)[0])
	if len(fields) < 9 {
		return false
	}
	var total, idle uint64
	for i, s := range fields[1:9] {
		n, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			return false
		}
		total += n
		if i == 3 || i == 4 {
			idle += n
		}
	}
	t, d := adaptState.Total, adaptState.Idle
	adaptState.Total, adaptState.Idle = total, idle
	return t > 0 && total > t && idle >= d && (idle-d)*100 < (total-t)*9
}
