package main

// 设备能力与应用目录是多路/单应用投屏的统一入口。前端不能按版本号猜测，
// 必须读取当前投屏目标的真实 SDK 和已安装包后再决定是否开放按钮。

import (
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

type deviceCapabilities struct {
	Target             string `json:"target"`
	SDK                int    `json:"sdk"`
	SingleAppSupported bool   `json:"single_app_supported"`
	MultiSession       bool   `json:"multi_session_supported"`
	Reason             string `json:"reason,omitempty"`
	AudioSupported     bool   `json:"audio_supported"`
	AudioReason        string `json:"audio_reason,omitempty"`
}

func currentCapabilities() deviceCapabilities { return capabilitiesFor(activeTarget()) }

func capabilitiesFor(target string) deviceCapabilities {
	c := deviceCapabilities{Target: target}
	out, err := targetStreamCommandFor(target, "getprop", "ro.build.version.sdk").Output()
	if err != nil {
		c.Reason = "无法读取设备系统版本"
		return c
	}
	c.SDK, _ = strconv.Atoi(strings.TrimSpace(string(out)))
	// scrcpy 5 的虚拟显示要求 AOSP 11+；低于 11 的历史安装保持整机投屏，
	// 前端必须显示禁用原因而不是让用户启动后才失败。
	c.SingleAppSupported = c.SDK >= 30
	c.MultiSession = c.SingleAppSupported && strings.HasPrefix(target, "adb:")
	c.AudioSupported = c.SDK >= 30
	if !c.AudioSupported {
		c.AudioReason = "当前系统版本低于 AOSP 11，缺少稳定的系统音频回传能力；视频和控制仍可使用"
	}
	if !c.SingleAppSupported {
		c.Reason = "单应用投屏需要 AOSP 11 或更高版本"
	}
	return c
}

func listInstalledPackages() ([]string, error) { return packagesFor(activeTarget()) }

func packagesFor(target string) ([]string, error) {
	out, err := targetStreamCommandFor(target, "cmd", "package", "list", "packages").Output()
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var packages []string
	for _, line := range strings.Split(string(out), "\n") {
		p := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "package:"))
		if packageNameRE.MatchString(p) && !seen[p] {
			seen[p] = true
			packages = append(packages, p)
		}
	}
	sort.Strings(packages)
	return packages, nil
}

func handleCapabilities(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", 405)
		return
	}
	target, ok := queryTarget(w, r)
	if !ok {
		return
	}
	writeJSON(w, map[string]any{"ok": true, "capabilities": capabilitiesFor(target)})
}

func queryTarget(w http.ResponseWriter, r *http.Request) (string, bool) {
	target := r.URL.Query().Get("target")
	if target == "" {
		target = activeTarget()
	}
	if !validStreamTarget(target) {
		http.Error(w, "device unavailable", 409)
		return "", false
	}
	return target, true
}

func handleApps(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", 405)
		return
	}
	target, ok := queryTarget(w, r)
	if !ok {
		return
	}
	var apps []string
	var err error
	if r.URL.Query().Get("launchable") == "1" {
		var out []byte
		out, err = targetStreamCommandFor(target, "cmd", "package", "query-activities", "--brief", "--components", "-a", "android.intent.action.MAIN", "-c", "android.intent.category.LAUNCHER").Output()
		seen := map[string]bool{}
		for _, line := range strings.Split(string(out), "\n") {
			pkg, _, ok := strings.Cut(strings.TrimSpace(line), "/")
			if ok && packageNameRE.MatchString(pkg) && !seen[pkg] {
				apps = append(apps, pkg)
				seen[pkg] = true
			}
		}
		sort.Strings(apps)
	} else {
		apps, err = packagesFor(target)
	}
	if err != nil {
		http.Error(w, `{"ok":false,"reason":"device_unavailable"}`, 503)
		return
	}
	writeJSON(w, map[string]any{"ok": true, "target": target, "apps": apps})
}

// writeJSON 一次性写出 JSON，并显式带上 Content-Length。
//
// 为什么不能直接 json.NewEncoder(w).Encode：net/http 对超过 ~2KB 的响应会自动
// 改用分块编码（Transfer-Encoding: chunked），而飞牛门户在转发分块响应时会把
// chunk 长度行当成正文漏进去。现场抓到的报错就是
// 「读取失败：HTTP 200，返回不是 JSON: d8d {"apps":["android.ext.services"…」
// —— 前面的 d8d 就是 3469 字节的 chunk 长度。显式给出长度后走定长响应，
// 门户不再分块，问题从源头消失。
func writeJSON(w http.ResponseWriter, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		http.Error(w, `{"ok":false,"reason":"encode_failed"}`, 500)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	_, _ = w.Write(b)
}
