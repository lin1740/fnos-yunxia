package main

// 采集自愈（2026-12-15）
//
// 现场问题：容器重启后 adbd 换了监听会话、adb forward 指向已失效的连接，
// fncastavd 进程本身还活着，但它的 scrcpy 视频通道已经死了。
// 守护脚本 _avd_ensure 只在「进程不存在」时才补拉，进程活着但通道不通这种情况
// 以前完全没人管 —— 表现就是用户看到的「已连接、帧率 0、黑屏」，
// /health 里 video=false、sps=0、transport=scrcpy-tcp，只能人工重启。
//
// 这里在宿主侧补一条递进式恢复链，判据全部基于「真实有没有帧」，
// 静止桌面（编码器不出变化帧）不会误判：
//   ① 视频 TCP 通道 20 秒没连上 → 写 capture.restart，让 avd 重建采集
//   ② 40 秒还没连上、或通道在但 25 秒零帧 → 重启 avd 进程，守护脚本 15 秒内补拉
//   ③ docker 的 StartedAt 变了（容器重启/重建）→ 立刻 adb 重连 + 唤醒屏幕 + 重建采集
// 所有动作都限流并写日志，避免反复重启把编码器拖死。

import (
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

var healMu sync.Mutex

func avdProcName() string {
	if runtime.GOARCH == "arm64" {
		return "fncastavd_arm64"
	}
	return "fncastavd_amd64"
}

// 容器启动时间：变化即视为重启/重建。（Docker 忙时 3 秒超时，避免看护协程堆积）
func containerStartedAt() string {
	out, err := cmdOutputTimeout(3*time.Second, dockerBin(), "inspect", "-f", "{{.State.StartedAt}}", container)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func containerIP() string {
	out, err := cmdOutputTimeout(3*time.Second, dockerBin(), "inspect", "-f",
		"{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}", container)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// 视频 TCP 是否连着（拿锁读，不能在锁外读 localScrcpy）。
func scrcpyConnected() bool {
	videoSendMu.Lock()
	defer videoSendMu.Unlock()
	return localScrcpy != nil
}

func hasViewers() bool {
	videoSendMu.Lock()
	defer videoSendMu.Unlock()
	return len(videoViewers) > 0 || len(wsVideoViewers) > 0
}

func anyViewerWaiting() bool {
	videoSendMu.Lock()
	defer videoSendMu.Unlock()
	return waitingForPictureLocked()
}

// requestCaptureRebuild 走 avd 已有的文件指令通道（它自己 listen 这个文件）。
func requestCaptureRebuild(reason string) {
	dir := filepath.Dir(streamSettingsPath())
	if err := os.WriteFile(filepath.Join(dir, "capture.restart"), []byte("heal-"+reason+"\n"), 0600); err != nil {
		log.Printf("自愈：请求重建采集失败: %v", err)
		return
	}
	log.Printf("自愈：已请求重建采集（%s）", reason)
}

// restartAVD 精确按进程名杀掉采集端，交给守护脚本补拉。
// 不能用 pkill -f：命令行里带 fncastavd 的运维命令会被一起算进来。
func restartAVD(reason string) {
	name := avdProcName()
	if err := exec.Command("pkill", "-x", name).Run(); err != nil {
		log.Printf("自愈：重启采集端失败（%s）: %v", reason, err)
		return
	}
	log.Printf("自愈：采集端进程已重启（%s），等待守护补拉", reason)
}

// adbWake：容器重启后屏幕是息屏状态，不唤醒的话 scrcpy 拿到的是全黑画面。
func adbWake(ip string) {
	if ip == "" {
		return
	}
	serial := ip + ":5555"
	_ = adbCmd("connect", serial).Run()
	time.Sleep(600 * time.Millisecond)
	_ = adbCmd("-s", serial, "shell", "input", "keyevent", "KEYCODE_WAKEUP").Run()
	_ = adbCmd("-s", serial, "shell", "wm", "dismiss-keyguard").Run()
	_ = adbCmd("-s", serial, "shell", "svc", "power", "stayon", "true").Run()
	log.Printf("自愈：已重连并唤醒容器屏幕 %s", serial)
}

// restartSystemUI 复活容器里「系统界面没有响应」的状态。
// 2026-12-15 实测（NAS 实机 A8-7500）：容器跑久以后 mCurrentFocus=null，
// dumpsys SurfaceFlinger --latency 全是 0，输入进不去、画面一帧不出，
// 用户看到的就是「桌面崩溃 / 进程无响应」。这种时候重启整个容器要 1~2 分钟，
// 而 pkill com.android.systemui 只要几秒，SystemUI 起来后焦点和合成立即恢复。
func restartSystemUI(reason string) {
	ip := containerIP()
	if ip == "" {
		return
	}
	serial := ip + ":5555"
	if err := adbCmd("-s", serial, "shell", "pkill", "-f", "com.android.systemui").Run(); err != nil {
		log.Printf("自愈：重启 SystemUI 失败（%s）: %v", reason, err)
		return
	}
	log.Printf("自愈：已重启容器 SystemUI（%s）", reason)
	time.Sleep(4 * time.Second)
	_ = adbCmd("-s", serial, "shell", "input", "keyevent", "KEYCODE_WAKEUP").Run()
	_ = adbCmd("-s", serial, "shell", "wm", "dismiss-keyguard").Run()
}

// captureSupervisor 主循环。每 5 秒核对一次真实状态。
func captureSupervisor() {
	started := time.Now()
	var lastRebuild, lastRestart, lastSysUI time.Time
	var noConnSince, noFrameSince time.Time
	var lastFrames int64
	var startedAtSeen = containerStartedAt()
	lastFrames = scFramesN.Load()
	checkAt := time.Now()

	for {
		time.Sleep(5 * time.Second)
		if remoteTarget.Load() || os.Getenv("FNCAST_NO_VIDEO") == "1" {
			noConnSince, noFrameSince = time.Time{}, time.Time{}
			continue
		}
		now := time.Now()

		// ③ 容器重启/重建：adbd 会话必然失效，先修 adb 再看画面。
		if at := containerStartedAt(); at != "" && at != startedAtSeen {
			startedAtSeen = at
			log.Printf("自愈：检测到容器启动时间变化（%s），重连 adb 并重建采集", at)
			adbWake(containerIP())
			requestCaptureRebuild("容器重启")
			lastRebuild = now
			noConnSince, noFrameSince = time.Time{}, time.Time{}
			checkAt = now
			continue
		}

		conn := scrcpyConnected()
		frames := scFramesN.Load()
		viewers := hasViewers()

		// ① 通道没连上
		if !conn {
			if noConnSince.IsZero() {
				noConnSince = now
			}
			down := now.Sub(noConnSince)
			// 冷启动前 20 秒是正常预热期（avd 建会话 + 编码器初始化），不插手
			if now.Sub(started) > 20*time.Second {
				if down >= 20*time.Second && now.Sub(lastRebuild) > 60*time.Second {
					lastRebuild = now
					requestCaptureRebuild("视频通道未连接")
				}
				if down >= 40*time.Second && viewers && now.Sub(lastRestart) > 120*time.Second {
					lastRestart = now
					restartAVD("视频通道 40 秒未连上")
				}
			}
			noFrameSince = time.Time{}
			lastFrames = frames
			continue
		}
		noConnSince = time.Time{}

		// ② 通道在但不出帧：只在有人等着看画面时才判定，静止桌面不误杀
		if frames == lastFrames {
			if noFrameSince.IsZero() {
				noFrameSince = now
				checkAt = now
			}
		} else {
			noFrameSince = time.Time{}
			lastFrames = frames
		}
		lastFrames = frames
		if !noFrameSince.IsZero() && viewers && anyViewerWaiting() {
			stale := now.Sub(noFrameSince)
			// 先做最轻的一步：容器 SystemUI 卡死时只重启 SystemUI，不动采集也不动容器。
			if stale >= 15*time.Second && now.Sub(lastSysUI) > 120*time.Second {
				lastSysUI = now
				restartSystemUI("有观众但 15 秒零帧")
			}
			if stale >= 25*time.Second && now.Sub(lastRebuild) > 45*time.Second {
				lastRebuild = now
				requestCaptureRebuild("有观众但 25 秒零帧")
			}
			if stale >= 60*time.Second && now.Sub(lastRestart) > 120*time.Second {
				lastRestart = now
				restartAVD("有观众但 60 秒零帧")
			}
		}
		_ = checkAt
	}
}
