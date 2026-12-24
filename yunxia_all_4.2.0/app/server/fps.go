package main

// 目标帧率档位：用户可选 30/45/60/90/120，默认 60。
//
// 【2026-12-07 纠正】之前这里写「scrcpy 的 max_fps 上限是 45，设 60+ 会 Aborted」，
// 那是误诊：scrcpy 5.1 本身对 max_fps 没有上限，真正的天花板是
// **redroid 容器虚拟屏的刷新率** —— 启动参数 androidboot.redroid_fps=45，
// 容器里 dumpsys display 的 supportedModes 只有 fps=45.0 一个模式。
// 屏只有 45Hz，max_fps 设 60 就等于要求编码器输出比合成更快，才会 Aborted。
//
// 所以现在改成「按设备真实上限钳制」：每次读容器 ro.boot.redroid_fps，
// 容器重建时 tune_compose.sh 会按用户选的档位写入 redroid_fps，
// 两边口径一致，60/90/120 档在容器支持时才真正放开。

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultTargetFPS = 60 // 用户要求的默认档位
	maxSafeFPS       = 45 // 读不到设备刷新率时的兜底值（历史安全值）
)

var allowedFPS = map[int]bool{30: true, 45: true, 60: true, 90: true, 120: true}

var (
	devFPSMu    sync.Mutex
	devFPSCache int
	devFPSTime  time.Time

	// 重建容器是重操作，同一时刻只允许一次
	fpsApplyMu sync.Mutex
)

// deviceMaxFPS 读容器虚拟屏的刷新率（ro.boot.redroid_fps）。
// 缓存 30 秒，避免每次设置页刷新都 docker exec 一次。
func deviceMaxFPS() int {
	devFPSMu.Lock()
	defer devFPSMu.Unlock()
	if devFPSCache > 0 && time.Since(devFPSTime) < 30*time.Second {
		return devFPSCache
	}
	v := 0
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, dockerBin(), "exec", container, "getprop", "ro.boot.redroid_fps").Output()
	if err == nil {
		v, _ = strconv.Atoi(strings.TrimSpace(string(out)))
	}
	if v < 30 || v > 240 {
		v = maxSafeFPS
	}
	devFPSCache, devFPSTime = v, time.Now()
	return v
}

func fpsConfPath() string {
	return filepath.Join(varDir(), "fps_target.conf")
}

// readTargetFPS 读用户配置的目标帧率；无效/缺失时用默认 60。
func readTargetFPS() int {
	b, err := os.ReadFile(fpsConfPath())
	if err != nil {
		return defaultTargetFPS
	}
	s := strings.TrimSpace(string(b))
	v, err := strconv.Atoi(s)
	if err != nil || !allowedFPS[v] {
		return defaultTargetFPS
	}
	return v
}

// effectiveFPS 把用户目标值钳制到设备虚拟屏刷新率。
// 30/45 在 45Hz 屏上原样；60/90/120 只有在容器把 redroid_fps 提上去之后才放开。
func effectiveFPS(target int) int {
	if target <= 0 {
		target = defaultTargetFPS
	}
	if m := deviceMaxFPS(); target > m {
		return m
	}
	return target
}

// handleFPS 帧率档位的读(GET)/写(POST)。
// GET 返回 {target, effective, max_safe}；
// POST 用 ?fps=60 或 JSON {"fps":60} 设置。
func captureLimit() int {
	b, _ := os.ReadFile(filepath.Join(varDir(), "capture.limit"))
	n, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	if !allowedFPS[n] {
		return 120
	}
	return n
}

func handleFPS(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method == http.MethodPost {
		if !needAdmin(w, r) {
			return
		}
		fps := 0
		if v := r.URL.Query().Get("fps"); v != "" {
			fps, _ = strconv.Atoi(v)
		} else {
			var req struct {
				FPS int `json:"fps"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			fps = req.FPS
		}
		if !allowedFPS[fps] {
			w.WriteHeader(400)
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "reason": "帧率只能是 30/45/60/90/120"})
			return
		}
		if !fpsApplyMu.TryLock() {
			http.Error(w, "帧率正在应用，请稍后重试", http.StatusConflict)
			return
		}
		defer fpsApplyMu.Unlock()
		capFPS := captureLimit()
		before := min(effectiveFPS(readTargetFPS()), capFPS)
		if err := os.WriteFile(fpsConfPath(), []byte(strconv.Itoa(fps)+"\n"), 0o644); err != nil {
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "reason": err.Error()})
			return
		}
		// 档位在当前屏幕上可用时，只重开采集，绝不在保存时重建容器。
		reload := before != min(effectiveFPS(fps), capFPS) && scrcpyVideoOn.Load()
		if reload {
			if err := os.WriteFile(filepath.Join(varDir(), "capture.restart"), []byte("fps-change\n"), 0600); err != nil {
				writeJSON(w, map[string]any{"ok": false, "reason": "已保存，但无法通知采集服务，请重新启动应用"})
				return
			}
		}
		json.NewEncoder(w).Encode(map[string]any{
			"reloading": reload,
			"ok":        true, "target": fps, "effective": effectiveFPS(fps),
			"max_safe": deviceMaxFPS(), "device_max": deviceMaxFPS(),
			"measured":      int(curFPS.Load()),
			"measured_note": "effective 是按虚拟屏刷新率钳制后的目标值，不是实测；measured 才是采集通道当前真实输出帧率，静止画面为 0 属正常",
			"note":          "设置已保存；帧率上限由 AOSP 虚拟屏刷新率决定，若目标高于 device_max 需重建容器后生效",
		})
		return
	}
	t := readTargetFPS()
	encoder, _ := os.ReadFile(filepath.Join(varDir(), "encoder.status"))
	name := strings.ToLower(strings.TrimSpace(string(encoder)))
	soft := strings.Contains(name, "omx.google") || strings.Contains(name, "c2.android") || strings.Contains(name, "software")
	json.NewEncoder(w).Encode(map[string]any{
		"ok": true, "target": t, "effective": effectiveFPS(t),
		"capture_limit": captureLimit(), "fps_active": activeFps(), "software_encoder": soft,
		"max_safe": deviceMaxFPS(), "device_max": deviceMaxFPS(),
		"measured":      int(curFPS.Load()),
		"measured_note": "effective 是按虚拟屏刷新率钳制后的目标值，不是实测；measured 才是采集通道当前真实输出帧率，静止画面为 0 属正常",
	})
}

// handleFPSApply 一键「把档位真正落地」：写配置 → 改 compose → 重建 redroid 容器 → 等启动 → 补授权 → 重开采集。
// 2026-12-08 新增。虚拟屏刷新率是 redroid 的启动参数，热改不了，只能重建容器；
// 以前这一步要用户自己 docker compose 重建 + 手动重启应用，代价是「不知道该干什么、重建完还是黑屏」。
// 数据目录是持久卷，重建不丢已装应用和账号，只丢运行中的会话（约 40~90 秒）。
func handleFPSApply(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method != http.MethodPost {
		w.WriteHeader(405)
		json.NewEncoder(w).Encode(map[string]any{"ok": false, "reason": "只接受 POST"})
		return
	}
	if !needAdmin(w, r) {
		return
	}
	fps := 0
	if v := r.URL.Query().Get("fps"); v != "" {
		fps, _ = strconv.Atoi(v)
	} else {
		var req struct {
			FPS int `json:"fps"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		fps = req.FPS
	}
	if fps == 0 {
		fps = readTargetFPS()
	}
	if !allowedFPS[fps] {
		w.WriteHeader(400)
		json.NewEncoder(w).Encode(map[string]any{"ok": false, "reason": "帧率只能是 30/45/60/90/120"})
		return
	}
	if fpsApplyMu.TryLock() == false {
		w.WriteHeader(409)
		json.NewEncoder(w).Encode(map[string]any{"ok": false, "reason": "已有一次重建在进行，请稍候"})
		return
	}
	defer fpsApplyMu.Unlock()

	start := time.Now()
	steps := []string{}
	app := os.Getenv("TRIM_APPDEST")
	if app == "" {
		app = "/var/apps/yunxia/target"
	}
	vdir := varDir()

	// 唯一持久化来源，避免同时覆盖用户正在保存的画质设置。
	if err := os.WriteFile(fpsConfPath(), []byte(strconv.Itoa(fps)+"\n"), 0o644); err != nil {
		writeJSON(w, map[string]any{"ok": false, "stage": "save", "reason": err.Error()})
		return
	}
	steps = append(steps, "已写入档位 "+strconv.Itoa(fps)+" fps")

	// 2) 刷 compose（redroid_fps 跟随档位），环境变量优先，保证本脚本看到的是新档位
	compose := filepath.Join(app, "docker", "docker-compose.yaml")
	env := append(os.Environ(), "YUNXIA_FPS="+strconv.Itoa(fps), "TRIM_APPDEST="+app, "TRIM_PKGVAR="+vdir,
		// 2026-12-09：运行期调用 tune_compose 绝不能顺手下载 ARM 库集。
		// 实测用户点「应用帧率」时正好缺 ARM 系统库集，tune 直接调起 download_houdini
		//（100MB+、4 轮 × 30 分钟续传），请求一分钟内根本回不来，前端一直停在「重建中」，
		// 投屏也没恢复 —— 这就是「选项背后的功能坏了」。
		"AE_SKIP_ARM_FETCH=1")
	tctx, tcancel := context.WithTimeout(context.Background(), 75*time.Second)
	defer tcancel()
	tune := exec.CommandContext(tctx, "bash", filepath.Join(app, "scripts", "tune_compose.sh"), compose)
	tune.Env = env
	out, err := tune.CombinedOutput()
	if tctx.Err() != nil {
		json.NewEncoder(w).Encode(map[string]any{"ok": false, "stage": "tune", "reason": "校准 compose 超时（75 秒），已中止；AOSP 未重建，投屏不受影响", "output": string(out), "steps": steps})
		return
	}
	if err != nil {
		json.NewEncoder(w).Encode(map[string]any{"ok": false, "stage": "tune", "reason": err.Error(), "output": string(out), "steps": steps})
		return
	}
	data, err := os.ReadFile(compose)
	if err != nil || !strings.Contains(string(data), "androidboot.redroid_fps="+strconv.Itoa(fps)+"\n") {
		writeJSON(w, map[string]any{"ok": false, "stage": "tune", "reason": "刷新率校验未通过，已取消重建"})
		return
	}
	steps = append(steps, "已写 compose 的 redroid_fps="+strconv.Itoa(fps))

	// 3) 重建容器（持久卷，不丢已装应用）
	uctx, ucancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer ucancel()
	up := exec.CommandContext(uctx, dockerBin(), "compose", "-p", "yunxia", "up", "-d", "--force-recreate", "redroid")
	up.Dir = filepath.Dir(compose)
	up.Env = env
	upout, uperr := up.CombinedOutput()
	if uctx.Err() != nil {
		json.NewEncoder(w).Encode(map[string]any{"ok": false, "stage": "recreate", "reason": "重建容器超时（120 秒），请到「连接诊断」复查", "output": string(upout), "steps": steps})
		return
	}
	if uperr != nil {
		json.NewEncoder(w).Encode(map[string]any{"ok": false, "stage": "recreate", "reason": uperr.Error(), "output": string(upout), "steps": steps})
		return
	}
	steps = append(steps, "容器已重建，等待 AOSP 启动")

	// 4) 等开机（最长 150 秒），期间每轮都尝试补 adb 授权
	ip := ""
	ready := false
	for i := 0; i < 50; i++ {
		time.Sleep(3 * time.Second)
		if ip == "" {
			if o, e := exec.Command(dockerBin(), "inspect", "-f",
				"{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}", container).Output(); e == nil {
				ip = strings.TrimSpace(string(o))
			}
		}
		if b, e := exec.Command(dockerBin(), "exec", container, "getprop", "sys.boot_completed").Output(); e == nil && strings.TrimSpace(string(b)) == "1" {
			ready = true
			break
		}
		if ip != "" {
			// 容器刚起时 adbd 可能还没就绪，这里只是尽力而为，真正的兜底由独立巡检负责
			_ = exec.Command(adbPath(), "connect", ip+":5555").Run()
		}
		// 2026-12-08 实测：redroid 12 的镜像并不设置 sys.boot_completed（一直为空），
		// 用它判断会永远超时。改用「wm size 能返回 Physical size」——这条要框架服务起来才有，
		// 比 boot_completed 靠谱。
		if b, e := exec.Command(dockerBin(), "exec", container, "wm", "size").Output(); e == nil {
			if strings.Contains(string(b), "Physical size") {
				ready = true
				break
			}
		}
	}
	if !ready {
		json.NewEncoder(w).Encode(map[string]any{"ok": false, "stage": "boot", "reason": "150 秒内 AOSP 未完成启动，请稍后在「连接诊断」复查", "steps": steps})
		return
	}
	steps = append(steps, "AOSP 已启动（"+ip+"）")

	// 5) 新容器是 45/60Hz 的新值，清掉 30 秒缓存让设置页立刻显示正确上限
	devFPSMu.Lock()
	devFPSTime = time.Time{}
	devFPSMu.Unlock()

	// 6) 触发采集重开
	_ = os.WriteFile(filepath.Join(vdir, "capture.restart"), []byte("fps-apply\n"), 0600)
	steps = append(steps, "已请求重开采集")

	json.NewEncoder(w).Encode(map[string]any{
		"ok": true, "target": fps, "device_max": deviceMaxFPS(), "effective": effectiveFPS(fps),
		"seconds": int(time.Since(start).Seconds()), "steps": steps,
		"note": "已装应用与账号保留；若目标仍高于 device_max，说明这台机器的虚拟屏上限就在那里",
	})
}

// adbPath 定位应用自带 adb（审核机可能没有系统 adb）。
func adbPath() string {
	app := os.Getenv("TRIM_APPDEST")
	if app == "" {
		app = "/var/apps/yunxia/target"
	}
	for _, p := range []string{
		filepath.Join(app, "server", "adb"),
		filepath.Join(app, "server", "adb-runtime-amd64", "adb"),
		filepath.Join(app, "server", "adb-runtime-arm64", "adb"),
	} {
		if st, err := os.Stat(p); err == nil && st.Mode()&0o111 != 0 {
			return p
		}
	}
	if p, err := exec.LookPath("adb"); err == nil {
		return p
	}
	return "adb"
}
