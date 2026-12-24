package main

// 开放 API 的写操作保持最小权限：密钥必须显式拥有对应 scope，参数只接受
// 白名单动作，不能执行任意 shell，也不能通过 API 越权读取宿主文件。

import (
	"encoding/json"
	"io"
	"net/http"
	"os/exec"
	"regexp"
	"strings"
)

var packageNameRE = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z0-9_]+)+$`)

func handleExtensionControl(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	b, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "invalid control request", 400)
		return
	}
	var c inputCmd
	if json.Unmarshal(b, &c) != nil {
		http.Error(w, "invalid control request", 400)
		return
	}
	// 复用内部白名单和坐标限幅，不让 API 绕过控制安全边界。
	handleControl(b)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]bool{"ok": true})
}

func handleExtensionDeviceSelect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	var in struct {
		ID string `json:"id"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&in) != nil {
		http.Error(w, "invalid json", 400)
		return
	}
	id, target := strings.TrimSpace(in.ID), localTarget
	if id != "" && id != container && id != localTarget {
		valid := false
		for _, d := range listDevices() {
			if d.Kind == "adb" && d.ID == id && d.State == "online" {
				valid = true
				break
			}
		}
		if !valid {
			http.Error(w, "device offline or unauthorized", 409)
			return
		}
		target = "adb:" + id
	}
	if err := saveActiveTarget(target); err != nil {
		http.Error(w, "save failed", 500)
		return
	}
	restartCapture("开放 API 切换投屏目标")
	inj.reset()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"ok": true, "active": target})
}

func handleExtensionAppAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	var in struct {
		Package string `json:"package"`
		Action  string `json:"action"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&in) != nil {
		http.Error(w, "invalid json", 400)
		return
	}
	in.Package, in.Action = strings.TrimSpace(in.Package), strings.TrimSpace(in.Action)
	if !packageNameRE.MatchString(in.Package) {
		http.Error(w, "invalid package", 400)
		return
	}
	var cmd *exec.Cmd
	switch in.Action {
	case "start":
		if err := launchAppOnContainer(activeTargetString(), in.Package); err != nil {
			http.Error(w, err.Error(), 409)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"ok": true, "output": "已按 am start 启动 " + in.Package})
		return
	case "stop":
		cmd = targetCommand("am", "force-stop", in.Package)
	case "uninstall":
		// 删除用户安装的应用（系统应用 pm 会拒绝，原样返回原因）。
		cmd = targetCommand("pm", "uninstall", "--user", "0", in.Package)
	default:
		http.Error(w, "unsupported action", 400)
		return
	}
	out, err := cmd.CombinedOutput()
	msg := strings.TrimSpace(string(out))
	if len(msg) > 4096 {
		msg = msg[len(msg)-4096:]
	}
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		w.WriteHeader(500)
	}
	json.NewEncoder(w).Encode(map[string]any{"ok": err == nil, "output": msg})
}

func handleExtensionContainerAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	var in struct {
		Action string `json:"action"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&in) != nil {
		http.Error(w, "invalid json", 400)
		return
	}
	if in.Action != "start" && in.Action != "stop" && in.Action != "restart" {
		http.Error(w, "unsupported action", 400)
		return
	}
	out, err := exec.Command(dockerBin(), in.Action, container).CombinedOutput()
	msg := strings.TrimSpace(string(out))
	if len(msg) > 4096 {
		msg = msg[len(msg)-4096:]
	}
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		w.WriteHeader(500)
	}
	json.NewEncoder(w).Encode(map[string]any{"ok": err == nil, "output": msg})
}
