package main

// 音频试听与编码能力自述。
//
// 2026-12-15：用户反馈「WebSocket 有画面没声音、WebRTC 有声音但卡」。
// 排查发现两条通道的音频链路其实都在跑（WS: /stream.audio Opus/PCM；
// RTC: Pion Opus 音轨），只是容器里平时没有应用在出声，
// 页面上只能看到「静音（容器内无播放）」，无法判断是链路坏了还是真没声音。
// 这里给出一条不依赖容器、不依赖任何 App 的验证通道：服务端直接注入
// 2 秒 660Hz 正弦音，同时写进 RTC 音轨与两条 WS 音频订阅（Opus/PCM），
// 用户点一下「响 2 秒」就能确认自己这条通道到底通不通。
//
// 编码能力方面：容器有硬编（media_hw_probe.state 判定 verified）就用硬编，
// 没有就交给 CPU 软编；解码端由浏览器决定（WebCodecs 优先硬解，失败回退软解）。
// /health 把这对组合直接写出来，避免再靠猜。

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/pion/webrtc/v4/pkg/media"
)

var toneBusy atomic.Bool

// pcmTone 是 20ms / 48kHz / 单声道 s16le 的试听 PCM（与 Opus 试听音同频同相）。
var pcmTone = func() []byte {
	const n = 960 // 48000 * 0.02
	buf := make([]byte, n*2)
	for i := 0; i < n; i++ {
		v := int16(math.Sin(2*math.Pi*660*float64(i)/48000) * 0.28 * 32767)
		binary.LittleEndian.PutUint16(buf[i*2:], uint16(v))
	}
	return buf
}()

func probeEncoderInfo() (name string, hw bool) {
	data, err := os.ReadFile(filepath.Join(varDir(), "media_hw_probe.state"))
	if err == nil {
		status := ""
		for _, line := range strings.Split(string(data), "\n") {
			key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
			if !ok {
				continue
			}
			switch key {
			case "status":
				status = value
			case "encoder":
				name = value
			}
		}
		hw = status == "verified" && name != ""
	}
	if _, err := os.Stat(filepath.Join(varDir(), "hwenc.blocked")); err == nil {
		hw = false
	}
	if !hw && name == "" {
		name = "software"
	}
	return name, hw
}

func handleAudioTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	if !toneBusy.CompareAndSwap(false, true) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"ok":false,"error":"正在播放，请稍后再点"}`))
		return
	}
	go func() {
		defer toneBusy.Store(false)
		// 试听音不受「新连接 600ms 静音」限制，也不混入真实音频的节流。
		audioGateUntil.Store(0)
		for _, frame := range toneFrames {
			pkt := frame
			if tr := audioTrack.Load(); tr != nil {
				_ = tr.WriteSample(media.Sample{Data: pkt, Duration: 20 * time.Millisecond})
			}
			publishOpus(pkt)
			publishPCM(pcmTone)
			time.Sleep(20 * time.Millisecond)
		}
	}()
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"ok":true,"frames":` + strconv.Itoa(len(toneFrames)) + `,"ms":` + strconv.Itoa(len(toneFrames)*20) + `}`))
}

func handleMediaInfo(w http.ResponseWriter, r *http.Request) {
	name, hw := probeEncoderInfo()
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"encoder":     name,
		"encode_hw":   hw,
		"encode":      map[bool]string{true: "hardware", false: "software"}[hw],
		"decode":      "browser",
		"tone_frames": len(toneFrames),
	})
}
