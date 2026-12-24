package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os/exec"
	"strings"
	"time"
)

// adbChannelReady 真的发一条 shell 命令验证 ADB 通道，而不是看目标字符串前缀。
// 容器目标（container:yunxia-redroid）的控制通道本来就是 adb，旧逻辑会误报「未连接」。
func adbChannelReady() (bool, string) {
	serial, err := targetADBSerial(activeTarget())
	if err != nil || serial == "" {
		return false, "未识别到设备"
	}
	out, err := adbCmd("-s", serial, "shell", "echo ok").Output()
	if err != nil || !strings.Contains(string(out), "ok") {
		return false, "通道无响应"
	}
	return true, "已连接 " + serial
}

func handleDiagnostics(w http.ResponseWriter, r *http.Request) {
	if roleOf(r) != "admin" {
		http.Error(w, "administrator required", 403)
		return
	}
	type stage struct {
		Name   string `json:"name"`
		OK     bool   `json:"ok"`
		Detail string `json:"detail"`
	}
	ss := []stage{}
	add := func(n string, ok bool, d string) { ss = append(ss, stage{n, ok, d}) }
	out, e := exec.Command(dockerBin(), "inspect", "-f", "{{.State.Running}}", container).CombinedOutput()
	add("Docker容器", e == nil && strings.TrimSpace(string(out)) == "true", strings.TrimSpace(string(out)))
	// 【2026-12-07 修】原来只用「activeTarget 是不是 adb: 前缀」判断，容器目标
	// （container:yunxia-redroid）永远被判成「未连接」，而实际控制通道就是 adb。
	// 现在真发一条 echo 验证，通不通以实际返回为准。
	adbOK, adbDetail := adbChannelReady()
	add("ADB控制通道", adbOK, adbDetail)
	if adbOK {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		b, err := runSelected(ctx, activeTarget(), "dumpsys", "window", "displays")
		status := "未读到焦点窗口，请检查系统是否完成启动"
		ok := false
		if err == nil {
			for _, line := range strings.Split(string(b), "\n") {
				if strings.Contains(line, "mCurrentFocus=") && !strings.Contains(line, "=null") {
					ok = !strings.Contains(line, "Application Not Responding")
					status = "焦点窗口未显示无响应提示"
					if !ok {
						status = "安卓系统或应用无响应，请先检查前台弹窗与容器资源"
					}
					break
				}
			}
		}
		add("前台窗口", ok, status)
	}
	videoAge := time.Now().Unix() - lastFrame.Load()
	// 静止画面不产帧是 scrcpy 的正常行为，通道在供流也算采集正常。
	videoOK := videoAge <= 5 || scrcpyVideoOn.Load()
	add("视频采集", videoOK, map[bool]string{true: "画面通道正常", false: "超过5秒无新画面"}[videoOK])
	c, e := net.DialTimeout("tcp", "127.0.0.1:18448", 120*time.Millisecond)
	if e == nil {
		c.Close()
	}
	add("低延迟控制", e == nil, map[bool]string{true: "scrcpy控制端口可达", false: "将回退 AOSP input"}[e == nil])
	add("当前目标", true, activeTarget())
	add("主编码", true, loadStreamSettings().VideoCodec)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{"ok": true, "stages": ss, "fps": curFPS.Load(), "viewers": viewers})
}
