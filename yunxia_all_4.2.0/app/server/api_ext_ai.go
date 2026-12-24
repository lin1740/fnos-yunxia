package main

// 面向 AI/CLI 的 AOSP 控制接口（/ext/v1/android/*），和开放 API 密钥体系并列。
//
// 安全边界：这些接口只在「容器内的 AOSP 系统」里执行，命令以 shell(2000) 身份跑，
// 不碰宿主文件、不给容器 root，也不接受宿主路径参数。密钥必须显式带
// exec:write / screen:read 才能用，默认新建的密钥不含这两个 scope。

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// POST /ext/v1/android/exec  {"cmd":"pm list packages -3","timeout":20}
func handleExtensionAndroidExec(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16*1024)
	var in struct {
		Cmd     string `json:"cmd"`
		Timeout int    `json:"timeout"`
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		http.Error(w, `{"ok":false,"reason":"invalid_json"}`, 400)
		return
	}
	in.Cmd = strings.TrimSpace(in.Cmd)
	if in.Cmd == "" {
		http.Error(w, `{"ok":false,"reason":"empty_cmd"}`, 400)
		return
	}
	if in.Cmd == "su" || strings.HasPrefix(in.Cmd, "su ") {
		http.Error(w, `{"ok":false,"reason":"root_not_allowed"}`, 403)
		return
	}
	sec := in.Timeout
	switch {
	case sec <= 0:
		sec = 20
	case sec > 60:
		sec = 60
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(sec)*time.Second)
	defer cancel()
	// 与内置终端同一执行面：sh -c + shell(2000)，行为一致，不额外提权。
	args := []string{"exec", "-u", "2000:2000", container, "sh", "-c", in.Cmd}
	out, err := exec.CommandContext(ctx, dockerBin(), args...).CombinedOutput()
	if len(out) > 256*1024 {
		out = out[:256*1024]
	}
	msg := string(out)
	if err != nil {
		msg += "\n[exit] " + err.Error()
	}
	writeJSON(w, map[string]any{"ok": err == nil, "out": msg, "cmd": in.Cmd})
}

// GET /ext/v1/android/screenshot  → PNG（AI 看画面用，不经投屏通道）
func handleExtensionAndroidScreenshot(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, dockerBin(),
		"exec", "-u", "2000:2000", container, "screencap", "-p").Output()
	if err != nil || len(out) < 64 {
		http.Error(w, `{"ok":false,"reason":"screenshot_failed"}`, 502)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Length", strconv.Itoa(len(out)))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(out)
}

// POST /ext/v1/android/install  {"url":"https://…/app.apk","package":"com.x.y"}
//
// 设计上只接受 http(s) URL：由容器内 curl 下载到 /data/local/tmp 再 pm install，
// 不接受宿主路径，避免把 NAS 文件系统暴露给外部密钥。
func handleExtensionAndroidInstall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8*1024)
	b, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, `{"ok":false,"reason":"bad_body"}`, 400)
		return
	}
	var in struct {
		URL     string `json:"url"`
		Package string `json:"package"`
	}
	if json.Unmarshal(b, &in) != nil {
		http.Error(w, `{"ok":false,"reason":"invalid_json"}`, 400)
		return
	}
	u := strings.TrimSpace(in.URL)
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		http.Error(w, `{"ok":false,"reason":"url_required"}`, 400)
		return
	}
	if strings.ContainsAny(u, "\"';|&<>`$") {
		http.Error(w, `{"ok":false,"reason":"url_has_shell_chars"}`, 400)
		return
	}
	script := `set -e
f=/data/local/tmp/yunxia-cli.apk
(curl -fsSL --max-time 180 -o "$f" "$1" || wget -q -O "$f" "$1") >/dev/null 2>&1
pm install -r -d "$f" 2>&1
rm -f "$f"`
	ctx, cancel := context.WithTimeout(context.Background(), 240*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, dockerBin(),
		"exec", "-u", "2000:2000", container, "sh", "-c", script, "sh", u).CombinedOutput()
	msg := string(out)
	if len(msg) > 32*1024 {
		msg = msg[:32*1024]
	}
	writeJSON(w, map[string]any{"ok": err == nil && strings.Contains(msg, "Success"), "out": msg})
}
