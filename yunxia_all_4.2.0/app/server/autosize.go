package main

import (
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ensurePerfProfile 首次启动时执行一次性能探测；30 天内的结果直接复用。
// 放在采集启动之前同步跑，避免探测用的 screenrecord 和正常采集抢屏。
func ensurePerfProfile() {
	varDir := os.Getenv("FNCAST_VAR")
	appDir := os.Getenv("TRIM_APPDEST")
	if varDir == "" || appDir == "" {
		return
	}
	prof := filepath.Join(varDir, "perf_profile.conf")
	if st, err := os.Stat(prof); err == nil && time.Since(st.ModTime()) < 30*24*time.Hour {
		return
	}
	script := filepath.Join(appDir, "scripts", "perf_probe.sh")
	if _, err := os.Stat(script); err != nil {
		return
	}

	// 等容器启动完成，否则探测只会得到空画面
	for i := 0; i < 60; i++ {
		out, err := exec.Command(dockerBin(), "exec", "-u", "0", container,
			"getprop", "sys.boot_completed").Output()
		if err == nil && strings.TrimSpace(string(out)) == "1" {
			break
		}
		time.Sleep(time.Second)
	}

	log.Printf("首次运行：执行自适应性能探测（约 10 秒，之后 30 天内不再重复）")
	cmd := exec.Command("bash", script)
	cmd.Env = append(os.Environ(),
		"TRIM_PKGVAR="+varDir,
		"FNCAST_CONTAINER="+container)
	out, err := cmd.CombinedOutput()
	if err != nil {
		log.Printf("性能探测失败（不影响启动，沿用默认分辨率）：%v %s", err, string(out[:minLen(len(out), 200)]))
		return
	}
	log.Printf("性能探测完成：%s", strings.TrimSpace(string(out[:minLen(len(out), 200)])))
}

func minLen(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// applyPerfProfile 应用安装时实测出来的最优分辨率。
// 探测脚本 perf_probe.sh 会在容器里实测 576x1280 与 576x1088 的帧率，
// 把胜者写进 perf_profile.conf。这里在 detectSize 之前先按结果设置容器分辨率，
// 于是不同设备自动用不同方案，而不是把某台机器的调参结果硬编码给所有人。
// 用户在向导里手动指定过分辨率（.res_manual）时完全尊重用户。
func applyPerfProfile() {
	if os.Getenv("FNCAST_W") != "" && os.Getenv("FNCAST_H") != "" {
		return
	}
	dir := os.Getenv("FNCAST_VAR")
	if dir == "" {
		return
	}
	if _, err := os.Stat(filepath.Join(dir, ".res_manual")); err == nil {
		log.Printf("检测到 .res_manual：分辨率由用户指定，跳过自适应")
		return
	}
	b, err := os.ReadFile(filepath.Join(dir, "perf_profile.conf"))
	if err != nil {
		return
	}
	var w, h string
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "PROBE_WIDTH=") {
			w = strings.TrimSpace(strings.TrimPrefix(line, "PROBE_WIDTH="))
		}
		if strings.HasPrefix(line, "PROBE_HEIGHT=") {
			h = strings.TrimSpace(strings.TrimPrefix(line, "PROBE_HEIGHT="))
		}
	}
	wi, e1 := strconv.Atoi(w)
	hi, e2 := strconv.Atoi(h)
	// H.264 编码器要求 16 对齐；尺寸异常一律忽略，不用探测结果冒险
	if e1 != nil || e2 != nil || wi < 16 || hi < 16 || wi%16 != 0 || hi%16 != 0 {
		log.Printf("自适应分辨率结果异常(%qx%q)，忽略", w, h)
		return
	}
	// 【2026-11-26 停止自动改分辨率】
	// 实测 576x1280 与 576x1088 端到端帧率都是 17~20fps（512x1136 也一样），
	// 说明瓶颈在 screenrecord 采集与软件编码，与分辨率无关。
	// 自动改成 1088 只会让画面变扁、还可能把编码器搞坏，收益为零。
	// 因此这里只记日志，不再执行 wm size；分辨率完全以 resolution.conf / 用户选择为准。
	cur, err := cmdOutputTimeout(2*time.Second, dockerBin(), "exec", "-u", "0", container, "wm", "size")
	if err == nil && !strings.Contains(string(cur), w+"x"+h) {
		log.Printf("性能探测建议 %sx%s，但实测帧率与分辨率无关，保持当前分辨率不做改动", w, h)
	} else {
		log.Printf("容器分辨率已是 %sx%s", w, h)
	}
}

// detectSize 让采集分辨率自动跟随容器实际分辨率。
// 不这样做的话，容器改分辨率（向导/手动 wm size）后服务还按旧值采集，
// screenrecord 会失败或产出尺寸不符的流；更严重的是 input 兜底注入会按错误
// 尺寸换算像素，表现为「画面正常、点击位置全歪」。
// 显式设置 FNCAST_W/FNCAST_H 时以环境变量为准。
var sizeRe = regexp.MustCompile(`(\d{2,5})x(\d{2,5})`)

// sizeMu 保护 width/height。detectSize 之后还有后台 goroutine 会纠正这两个值，
// 而采集参数、触摸换算都在别的 goroutine 上读它们 —— 不加锁会出现撕裂读
// （字符串头 ptr/len 不匹配），极端情况直接崩进程。
var sizeMu sync.RWMutex

func devSize() (string, string) {
	sizeMu.RLock()
	defer sizeMu.RUnlock()
	return width, height
}

func devW() string { w, _ := devSize(); return w }

func devH() string { _, h := devSize(); return h }

func devSizeArg() string {
	w, h := devSize()
	return w + "x" + h
}

// probeContainerSize 读一次容器真实分辨率；读不到返回 0,0（容器还没 boot 完时必然如此）。
func probeContainerSize() (int, int) {
	out, err := cmdOutputTimeout(2*time.Second, dockerBin(), "exec", "-u", "0", container, "wm", "size")
	if err != nil {
		return 0, 0
	}
	ms := sizeRe.FindAllStringSubmatch(string(out), -1)
	if len(ms) == 0 {
		return 0, 0
	}
	m := ms[len(ms)-1] // Override size 在最后，优先
	w, e1 := strconv.Atoi(m[1])
	h, e2 := strconv.Atoi(m[2])
	if e1 != nil || e2 != nil || w < 16 || h < 16 {
		return 0, 0
	}
	return w, h
}

// setDeviceSize 更新宿主记下的容器尺寸，返回是否发生变化。
func setDeviceSize(w, h int, why string) bool {
	nw, nh := strconv.Itoa(w), strconv.Itoa(h)
	sizeMu.Lock()
	defer sizeMu.Unlock()
	if nw == width && nh == height {
		return false
	}
	log.Printf("%s：%sx%s → %sx%s", why, width, height, nw, nh)
	width, height = nw, nh
	return true
}

func detectSize() {
	if os.Getenv("FNCAST_W") != "" && os.Getenv("FNCAST_H") != "" {
		return
	}
	for i := 0; i < 6; i++ {
		if w, h := probeContainerSize(); w > 0 {
			setDeviceSize(w, h, "采集分辨率跟随容器")
			// 即使这次读到了也要常驻跟随：运行期还会被 resolution_guard.sh
			// 或用户手动 wm size 改掉，宿主不跟就会按旧尺寸换算触摸像素。
			go followContainerSize(true)
			return
		}
		time.Sleep(time.Second)
	}
	// 冷启动时容器通常要 40~100 秒才 boot 完，这 6 秒里 wm size 一定读不到。
	// 旧逻辑到此结束、沿用默认值再也不过问：一旦默认值和容器实际分辨率不一致
	// （用户在向导里选了 PC/平板档、resolution_guard 纠正过分辨率、手动 wm size），
	// 宿主就按错误尺寸把归一化坐标换算成像素，表现正是「画面正常、点哪儿都歪、
	// 内置键盘打字全是错的字」。这里改为后台继续等，读到就立刻纠正。
	log.Printf("未能检测容器分辨率，暂用 %sx%s（后台等容器启动后自动纠正）", width, height)
	go followContainerSize(false)
}

// followContainerSize 常驻跟随容器分辨率，覆盖两种场景：
//  1. 冷启动：fncast 先于容器就绪，首个 wm size 必失败（settled=false 进入）；
//  2. 运行期：resolution_guard.sh 或用户手动 wm size 改了分辨率。
//
// 只要宿主记的尺寸和容器实际不一致，input 兜底注入的像素坐标就是错的，所以
// 运行期一旦发现变化，必须同时重建采集（写 capture.restart），让 scrcpy
// 重新上报会话尺寸 —— 画面尺寸、会话尺寸、触摸换算三者必须一起刷新。
// 前 2 分钟 5 秒一轮（等容器起来），之后降到 30 秒一轮，避免长期空转。
func followContainerSize(settled bool) {
	fast := 24
	for i := 0; i < 144; i++ { // 前 24 轮 5 秒一次（2 分钟），之后 120 轮 30 秒一次（约 60 分钟）
		d := 5 * time.Second
		if i >= fast {
			d = 30 * time.Second
		}
		time.Sleep(d)
		w, h := probeContainerSize()
		if w == 0 {
			continue
		}
		if !setDeviceSize(w, h, "容器分辨率已纠正") {
			settled = true
			continue
		}
		if settled {
			vdir := os.Getenv("FNCAST_VAR")
			if vdir != "" {
				if err := os.WriteFile(filepath.Join(vdir, "capture.restart"), []byte("resolution-changed\n"), 0600); err == nil {
					log.Printf("容器分辨率在运行期变化，已通知采集重建（触摸坐标重新对齐）")
				}
			}
		}
		settled = true
	}
}

// scanLegacyPerfLog 只读旧的 perf_profile.conf 并记一行日志，不做任何改动。
// 探测机制已停用（分辨率与帧率无关），保留这个函数是为了让日志里能看到历史结论。
func scanLegacyPerfLog() {
	dir := os.Getenv("FNCAST_VAR")
	if dir == "" {
		return
	}
	b, err := os.ReadFile(filepath.Join(dir, "perf_profile.conf"))
	if err != nil {
		return
	}
	var w, h string
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "PROBE_WIDTH=") {
			w = strings.TrimPrefix(line, "PROBE_WIDTH=")
		}
		if strings.HasPrefix(line, "PROBE_HEIGHT=") {
			h = strings.TrimPrefix(line, "PROBE_HEIGHT=")
		}
	}
	if w != "" && h != "" {
		log.Printf("历史探测记录 %sx%s（仅供参考，不再自动应用）", w, h)
	}
}
