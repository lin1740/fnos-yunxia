package main

// 群控：把同一条指令广播到所有设备（容器 + adb），逐设备回执
// 旋转：通过 settings 设置 user_rotation（0/90/180/270）

import (
	"context"
	"encoding/json"
	"net/http"
	"os/exec"
	"strconv"
	"time"
)

type target struct {
	Kind string // container / adb
	ID   string
}

func targets() []target {
	var ts []target
	raw := sh("docker", "ps", "--filter", "name=yunxia", "--filter", "status=running",
		"--format", "{{.Names}}")
	for _, n := range splitLines(raw) {
		ts = append(ts, target{"container", n})
	}
	adb := sh("adb", "devices")
	for _, line := range splitLines(adb) {
		f := fields(line)
		if len(f) >= 2 && f[1] == "device" {
			ts = append(ts, target{"adb", f[0]})
		}
	}
	return ts
}

func splitLines(s string) []string {
	var out []string
	cur := ""
	for _, r := range s {
		if r == '\n' {
			if cur != "" {
				out = append(out, cur)
			}
			cur = ""
			continue
		}
		if r != '\r' {
			cur += string(r)
		}
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

func fields(s string) []string {
	var out []string
	cur := ""
	for _, r := range s {
		if r == ' ' || r == '\t' {
			if cur != "" {
				out = append(out, cur)
				cur = ""
			}
			continue
		}
		cur += string(r)
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

func runOn(t target, input string) (bool, string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var args []string
	if t.Kind == "container" {
		args = []string{"exec", "-u", "0", t.ID, "input"}
	} else {
		args = []string{"-s", t.ID, "shell", "input"}
	}
	args = append(args, fields(input)...)
	out, err := exec.CommandContext(ctx, firstBin(t), args...).CombinedOutput()
	if err != nil {
		return false, string(out) + err.Error()
	}
	return true, string(out)
}

func firstBin(t target) string {
	if t.Kind == "container" {
		return "docker"
	}
	return "adb"
}

// POST /api/group  {"input":"tap 100 200"}  广播到全部设备
func handleGroup(w http.ResponseWriter, r *http.Request) {
	if !needAdmin(w, r) {
		return
	}
	var in struct {
		Input string `json:"input"`
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil || in.Input == "" {
		w.WriteHeader(400)
		return
	}
	type res struct {
		ID  string `json:"id"`
		OK  bool   `json:"ok"`
		Msg string `json:"msg"`
	}
	var out []res
	for _, t := range targets() {
		ok, msg := runOn(t, in.Input)
		out = append(out, res{t.ID, ok, trim(msg, 200)})
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{"ok": true, "results": out})
}

func trim(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// POST /api/rotate?deg=0|90|180|270
func handleRotate(w http.ResponseWriter, r *http.Request) {
	if !needAdmin(w, r) {
		return
	}
	deg := r.URL.Query().Get("deg")
	v, err := strconv.Atoi(deg)
	if err != nil || (v != 0 && v != 90 && v != 180 && v != 270) {
		w.WriteHeader(400)
		return
	}
	rot := v / 90
	// 2026-12-19：只写 settings 在部分 redroid 镜像里不会立刻触发 SurfaceFlinger 旋转，
	// 补一条 wm user-rotation lock，让手动选择的横竖屏立刻生效。
	script := "settings put system accelerometer_rotation 0; settings put system user_rotation " + strconv.Itoa(rot) +
		"; wm user-rotation lock " + strconv.Itoa(rot) + " 2>/dev/null || true"
	err = exec.Command(dockerBin(), "exec", "-u", "0", container, "sh", "-c", script).Run()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err != nil {
		json.NewEncoder(w).Encode(map[string]any{"ok": false, "reason": err.Error()})
		return
	}
	json.NewEncoder(w).Encode(map[string]any{"ok": true, "deg": v})
}
