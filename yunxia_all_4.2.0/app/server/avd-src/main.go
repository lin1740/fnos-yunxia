// fncastavd —— 音视频合一采集守护（单实例 + Surface 直出编码）
//
// 为什么合并成一个进程、一个 scrcpy：
//
//	实测 scrcpy 在这台机器上「TERM 之后重启必 Aborted」（MediaCodec 实例泄漏），
//	只有容器刚重启后的第一次启动能成功。所以生产上必须一次启动、长期常驻。
//	音频和视频如果各起一个 scrcpy，会抢同一个 @scrcpy socket 并且互相 pkill，
//	永远不可能同时工作。合并成一个实例是唯一干净的做法。
//
// scrcpy 5.1 的取流协议（实测确认）：
//
//	同一个 abstract socket @scrcpy 接受【两次连接】：
//	  第 1 次连接 = 视频流：[1B dummy][64B 设备名]["h264"][4B w][4B h] 然后 [8B pts+flags][4B size][payload]
//	  第 2 次连接 = 音频流：["opus"] 然后 [8B pts+flags][4B size][payload]
//	必须先建立视频连接、再建立音频连接，顺序不能反（由 accept 顺序决定）。
//
// 输出：
//
//	视频：H.264 Annex-B 字节流 → TCP 127.0.0.1:18451（主服务用 pumpSamples 切帧）
//	音频：Opus 包（2 字节长度前缀）→ UDP 127.0.0.1:18450
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	jarPath    = "/data/local/tmp/sc.jar"
	opusCfgBit = uint64(1) << 62
)

var (
	varDir      string
	appDir      string
	udpAddr     string
	tcpAddr     string
	contName    string
	enableVideo bool
	// encoderDisabled 表示 FNCAST_VIDEO_ENCODER 指定的编码器连续失败、已回退默认。
	encoderDisabled bool
	vidBytes        atomic.Int64
	audPkts         atomic.Int64

	// —— 编码器探测（2026-12-06，D18）——
	// 背景：AOSP 12 的 /vendor/etc/media_codecs.xml 里没有 OMX.google.h264.encoder，
	// 旧逻辑写死去要它，scrcpy 起不来 → 投屏永久无画面，而且日志不给结论。
	// 现在：先读容器内 media_codecs.xml 的 <Encoders> 段拿到真实可用的 H.264 编码器；
	// 指定项不存在就改用可用项；连续失败按 redroid → google → c2 顺延；
	// 全部失败给出明确结论（镜像能力缺口），不再静默循环。
	encList     []string
	encListAt   time.Time
	encListErr  error
	encTried    = map[string]bool{}
	encAutoFail bool
	// encForceAuto：上一轮显式指定的编码器启动即失败（scrcpy 进程秒退），
	// 下一轮先回退 auto 让 scrcpy 自选一次，避免在「指定 → 失败」里空转。
	encForceAuto bool
	encNone      bool
	lastEnc      string
	lastEncAuto  bool
	// lastFailReason：上一次 scrcpy 秒退的归因（enc/socket/art/""）。
	// 2026-12-10：以前「进程消失」一律算编码器不可用，实测多数与编码器无关。
	lastFailReason string
)

func logf(f string, a ...any) { log.Printf(f, a...) }

func dockerBin() string {
	for _, p := range []string{"/usr/bin/docker", "/bin/docker", "docker"} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return "docker"
}

func sh(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).Output()
	return string(out), err
}

func containerIP() string {
	// 【2026-11-28 修】原来用 {{range ...}}{{.IPAddress}}{{end}} 无分隔符，
	// 容器一旦接了两个网络（yunxia_default + yunxia_lan），
	// 会拼成 "172.19.0.2192.168.117.248" 这种非法主机名，adb 直接
	// failed to resolve host。改为按逗号拼接，取第一个可用 IPv4。
	out, err := sh(dockerBin(), "inspect", "-f",
		"{{range .NetworkSettings.Networks}}{{.IPAddress}},{{end}}", contName)
	if err != nil {
		return ""
	}
	for _, ip := range strings.Split(strings.TrimSpace(out), ",") {
		ip = strings.TrimSpace(ip)
		if ip != "" {
			return ip
		}
	}
	return ""
}

func containerRunning() bool {
	out, err := sh(dockerBin(), "inspect", "-f", "{{.State.Running}}", contName)
	return err == nil && strings.TrimSpace(out) == "true"
}

// —— AOSP 14+ 的 app_process 引导环境（2026-12-09）——
//
// 现象：redroid 14 上 scrcpy 每 4~8 秒 Aborted，容器 logcat 里是
//
//	'Check failed: !location.empty() BOOTCLASSPATH and DEX2OATBOOTCLASSPATH must not be empty'
//
// 原因：AOSP 14 的 ART 启动强制要求这两个环境变量非空。旧命令只设了 CLASSPATH，
// 而 `adb shell` 的环境里没有它们，只有 zygote 进程自己带着。
// 连带后果：控制通道永远不就绪 → 手指拖动退回 1.3 秒/条的 input 注入（表现为滑不动）；
// 每次 Aborted 都会触发采集重连，画面反复回桌面（表现为桌面多次重启）。
//
// 做法：启动前从容器内 zygote64 的 /proc/<pid>/environ 抄真实值（x86/arm64 镜像通用），
// 读不到才用 AOSP 14 默认串兜底（内容与 redroid 14 镜像实测一致）。
var (
	bootCPMu  sync.Mutex
	bootCPVal [2]string
)

const defaultBootClasspath = "/apex/com.android.art/javalib/core-oj.jar:/apex/com.android.art/javalib/core-libart.jar:" +
	"/apex/com.android.art/javalib/okhttp.jar:/apex/com.android.art/javalib/bouncycastle.jar:" +
	"/apex/com.android.art/javalib/apache-xml.jar:/system/framework/framework.jar:" +
	"/system/framework/framework-graphics.jar:/system/framework/ext.jar:" +
	"/system/framework/telephony-common.jar:/system/framework/voip-common.jar:" +
	"/system/framework/ims-common.jar:/apex/com.android.i18n/javalib/core-icu4j.jar:" +
	"/apex/com.android.adservices/javalib/framework-adservices.jar:" +
	"/apex/com.android.adservices/javalib/framework-sdksandbox.jar:" +
	"/apex/com.android.appsearch/javalib/framework-appsearch.jar:" +
	"/apex/com.android.btservices/javalib/framework-bluetooth.jar:" +
	"/apex/com.android.configinfrastructure/javalib/framework-configinfrastructure.jar:" +
	"/apex/com.android.conscrypt/javalib/conscrypt.jar:" +
	"/apex/com.android.devicelock/javalib/framework-devicelock.jar:" +
	"/apex/com.android.healthfitness/javalib/framework-healthfitness.jar:" +
	"/apex/com.android.ipsec/javalib/android.net.ipsec.ike.jar:" +
	"/apex/com.android.media/javalib/updatable-media.jar:" +
	"/apex/com.android.mediaprovider/javalib/framework-mediaprovider.jar:" +
	"/apex/com.android.ondevicepersonalization/javalib/framework-ondevicepersonalization.jar:" +
	"/apex/com.android.os.statsd/javalib/framework-statsd.jar:" +
	"/apex/com.android.permission/javalib/framework-permission.jar:" +
	"/apex/com.android.permission/javalib/framework-permission-s.jar:" +
	"/apex/com.android.scheduling/javalib/framework-scheduling.jar:" +
	"/apex/com.android.sdkext/javalib/framework-sdkextensions.jar:" +
	"/apex/com.android.tethering/javalib/framework-connectivity.jar:" +
	"/apex/com.android.tethering/javalib/framework-connectivity-t.jar:" +
	"/apex/com.android.tethering/javalib/framework-tethering.jar:" +
	"/apex/com.android.uwb/javalib/framework-uwb.jar:" +
	"/apex/com.android.virt/javalib/framework-virtualization.jar:" +
	"/apex/com.android.wifi/javalib/framework-wifi.jar"

const defaultDex2OatBootClasspath = "/apex/com.android.art/javalib/core-oj.jar:" +
	"/apex/com.android.art/javalib/core-libart.jar:/apex/com.android.art/javalib/okhttp.jar:" +
	"/apex/com.android.art/javalib/bouncycastle.jar:/apex/com.android.art/javalib/apache-xml.jar:" +
	"/system/framework/framework.jar:/system/framework/framework-graphics.jar:/system/framework/ext.jar:" +
	"/system/framework/telephony-common.jar:/system/framework/voip-common.jar:" +
	"/system/framework/ims-common.jar:/apex/com.android.i18n/javalib/core-icu4j.jar"

// appProcessEnv 返回 (BOOTCLASSPATH, DEX2OATBOOTCLASSPATH)，只探测并缓存一次。
func appProcessEnv() (string, string) {
	bootCPMu.Lock()
	defer bootCPMu.Unlock()
	if bootCPVal[0] != "" && bootCPVal[1] != "" {
		return bootCPVal[0], bootCPVal[1]
	}
	// Android 16 起可能有多个 zygote/zygote64 进程（重启后旧 PID 残留），
	// pidof 会返回空格分隔的多个值，拼成 /proc/$p/environ 会直接失败，
	// 于是总是退回不完整的默认类路径，scrcpy 的 FakeContext 初始化 NPE。
	// 这里只取第一个 PID，并且只用 tr 读 environ（不依赖镜像里未必有的 strings）。
	// 2026-12-17 修·Android 15 黑屏根因：redroid 15 x86_64 的 toybox grep -E 会在
	// bionic regexec 里 SIGSEGV（logcat 长行必触发），旧命令把 environ 管道接到 grep -E，
	// 结果永远读不到 zygote 的真实类路径，退回 AOSP 14 兜底串；15 的启动镜像与 14 不同
	// （appsearch/location 等组件），scrcpy 每次 NoClassDefFoundError 秒退，面板 0 帧黑屏。
	// 现在直接 tr 输出全部 environ，在 Go 里筛选，容器内不再调用 grep。
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, dockerBin(), "exec", "-u", "0", contName, "sh", "-c",
		`p=$(pidof zygote64 2>/dev/null | awk '{print $1}'); [ -n "$p" ] || p=$(pidof zygote 2>/dev/null | awk '{print $1}'); `+
			`[ -n "$p" ] && tr '\0' '\n' < /proc/$p/environ 2>/dev/null`).Output()
	if err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
			if !ok {
				continue
			}
			if k == "BOOTCLASSPATH" && v != "" {
				bootCPVal[0] = v
			}
			if k == "DEX2OATBOOTCLASSPATH" && v != "" {
				bootCPVal[1] = v
			}
		}
	}
	if bootCPVal[0] != "" && bootCPVal[1] != "" {
		logf("app_process 引导类路径就绪（%d 项），AOSP 14+ 不再因 BOOTCLASSPATH 断言退出", strings.Count(bootCPVal[0], ":")+1)
		return bootCPVal[0], bootCPVal[1]
	}
	// 探测失败时不落缓存，下一轮 zygote 就绪后还能重新读真实值。
	bc, dc := defaultBootClasspath, defaultDex2OatBootClasspath
	if bootCPVal[0] != "" {
		bc = bootCPVal[0]
	}
	if bootCPVal[1] != "" {
		dc = bootCPVal[1]
	}
	return bc, dc
}

func jarPresent() bool {
	// redroid 镜像不保证提供独立的 /system/bin/test；通过 sh 内建判断，
	// 并读取实际大小，避免“文件已存在却被判不存在”的无限推送。
	out, err := sh(dockerBin(), "exec", "-u", "0", contName, "sh", "-c",
		"[ -s "+jarPath+" ] && wc -c < "+jarPath+" || echo 0")
	if err != nil {
		return false
	}
	n, err := strconv.ParseInt(strings.TrimSpace(out), 10, 64)
	if err != nil || n <= 1024 {
		return false
	}
	// 同名旧版 server 也会通过非空判断。必须与随包文件大小完全一致，
	// 才能避免升级后继续复用容器里的 scrcpy 2.x。
	fi, err := os.Stat(filepath.Join(appDir, "agent_binaries", "scrcpy-server"))
	return err == nil && n == fi.Size()
}

func ensureJar() bool {
	// 【2026-11-28 修】容器被 recreate/重置后 /data/local/tmp 会被清空，
	// 而 scrcpy 没有 sc.jar 就必然 Aborted（表现：采集进程已启动 -> 进程已消失）。
	// 这里做三件事：① 缺就推 ② 推完校验字节数 ③ 失败再用 docker exec 兜底写。
	if jarPresent() {
		return true
	}
	src := filepath.Join(appDir, "agent_binaries", "scrcpy-server")
	fi, err := os.Stat(src)
	if err != nil {
		logf("采集器文件缺失: %s", src)
		return false
	}
	data, rerr := os.ReadFile(src)
	if rerr != nil {
		logf("读取采集器失败: %v", rerr)
		return false
	}
	// docker cp 在部分 redroid rootfs/volume 组合下返回成功，但容器命名空间里仍
	// 看到旧的 69KB jar。直接通过 docker exec stdin 原子覆盖，随后按随包字节数
	// 校验；这样旧版 jar 一定会被 5.1 替换，不再陷入“文件存在却反复推送”。
	for attempt := 1; attempt <= 3; attempt++ {
		logf("写入 scrcpy 5.1 jar（第 %d 次，期望 %d 字节）", attempt, fi.Size())
		cmd := exec.Command(dockerBin(), "exec", "-i", "-u", "0", contName,
			"sh", "-c", "set -e; rm -f "+jarPath+".new; cat > "+jarPath+".new; chmod 0644 "+jarPath+".new; mv -f "+jarPath+".new "+jarPath)
		cmd.Stdin = bytes.NewReader(data)
		if err := cmd.Run(); err != nil {
			logf("jar 写入失败: %v", err)
			time.Sleep(time.Second)
			continue
		}
		if jarPresent() {
			logf("jar 已校验就绪 %d 字节", fi.Size())
			return true
		}
		logf("jar 写入后大小仍不一致，准备重试")
		time.Sleep(time.Second)
	}
	return false
}

// scrcpyAlive 判断容器里是否已有常驻的 scrcpy。
// 【关键】已有就绝不再启动：TERM 后重启必然 Aborted（MediaCodec 泄漏），
// 只有容器刚重启后的第一次启动能成功。所以要先看有没有活的，有就直接用。
// waitSocketFree 等容器里的主会话抽象套接字 @scrcpy 真正消失（进程死了不代表
// 内核已经回收套接字，redroid 上会有几百毫秒~数秒的窗口期）。等不到也继续，
// 只是会记一行日志，方便下次直接从 avd.log 看出「又撞上残留 socket」。
func unixHasMainScrcpy() bool {
	out, err := sh(dockerBin(), "exec", "-u", "0", contName, "sh", "-c",
		"cat /proc/net/unix 2>/dev/null")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.HasSuffix(strings.TrimSpace(line), "@scrcpy") {
			return true
		}
	}
	return false
}

// mainScrcpyPids 在 Go 侧解析 ps 输出，只返回主投屏会话的 PID。
// 不再用容器内 grep（Android 15 x86_64 的 toybox grep 会 SIGSEGV）；
// 同时排除单应用会话（new_display= / scid=），避免误杀应用标签页。
func mainScrcpyPids() []string {
	out, err := sh(dockerBin(), "exec", "-u", "0", contName, "sh", "-c",
		"ps -A -o PID,ARGS 2>/dev/null")
	if err != nil {
		return nil
	}
	var pids []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || !strings.Contains(line, "com.genymobile") ||
			strings.Contains(line, "new_display") || strings.Contains(line, "scid=") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		ok := true
		for _, r := range fields[0] {
			if r < '0' || r > '9' {
				ok = false
				break
			}
		}
		if ok {
			pids = append(pids, fields[0])
		}
	}
	return pids
}

func waitSocketFree(d time.Duration) {
	deadline := time.Now().Add(d)
	for {
		if !unixHasMainScrcpy() {
			return
		}
		if time.Now().After(deadline) {
			logf("等待 @scrcpy 套接字释放超时（可能仍被旧实例占用），继续启动")
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func scrcpyAlive() bool {
	return len(mainScrcpyPids()) > 0
}

// ensureAdb 确保 adb 真的连上了容器。
//
// 之前这里只是一句 exec.Command("adb","connect",...).Run() 且忽略错误：
// 容器刚重启时 adbd 还没监听，connect 会静默失败，于是 scrcpy 直接
// device offline / Aborted —— 表现为「服务起来了但一直没画面」。
func ensureAdb(ip string) bool {
	addr := ip + ":5555"
	if out, err := exec.Command("adb", "devices").Output(); err == nil {
		if adbDeviceReady(string(out), addr) {
			return true
		}
	}
	// redroid 重建后 adbd 不一定自动启动，恢复既有容器内部采集通道。
	_ = exec.Command(dockerBin(), "exec", "-u", "0", contName, "sh", "-c",
		`if [ "$(getprop init.svc.adbd)" != running ]; then setprop service.adb.tcp.port 5555; start adbd; fi`).Run()
	_ = exec.Command("adb", "start-server").Run()
	time.Sleep(300 * time.Millisecond)
	for i := 0; i < 4; i++ {
		_ = exec.Command("adb", "disconnect", addr).Run()
		out, err := exec.Command("adb", "connect", addr).Output()
		msg := strings.TrimSpace(string(out))
		if err != nil {
			logf("adb connect 失败(%d/4): %v %s", i+1, err, msg)
			time.Sleep(2 * time.Second)
			continue
		}
		if strings.Contains(msg, "connected") {
			if o2, e2 := exec.Command("adb", "devices").Output(); e2 == nil &&
				adbDeviceReady(string(o2), addr) {
				logf("adb 已连接 %s", addr)
				return true
			}
		}
		logf("adb 状态未就绪(%d/4): %s", i+1, msg)
		time.Sleep(2 * time.Second)
	}
	return false
}

func adbDeviceReady(output, address string) bool {
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == address && fields[1] == "device" {
			return true
		}
	}
	return false
}

func killScrcpy() {
	// 只杀主投屏自己的 scrcpy：单应用投屏会话带 new_display= / scid=。
	// 2026-12-17 起 PID 由 Go 解析 ps 输出获得，不再在容器里跑 grep
	// （Android 15 x86_64 的 toybox grep 会 SIGSEGV，导致旧逻辑永远杀不到进程）。
	killMainScrcpy("TERM")
	time.Sleep(time.Second)
	killMainScrcpy("9")
}

func killMainScrcpy(sig string) {
	pids := mainScrcpyPids()
	if len(pids) == 0 {
		return
	}
	_ = exec.Command(dockerBin(), "exec", "-u", "0", contName, "sh", "-c",
		"kill -"+sig+" "+strings.Join(pids, " ")+" 2>/dev/null; true").Run()
}

// readTargetFPS 读主服务保存的目标帧率档位（$FNCAST_VAR/fps_target.conf）。
// 软编（OMX）超过 45 会 Aborted，因此默认钳到 45；
// 显式指定硬件编码器（FNCAST_VIDEO_ENCODER）时放宽到 60。
var activeFPS int
var reducedFPS int

func readTargetFPS(ip string) int {
	target := 60
	if data, err := os.ReadFile(filepath.Join(varDir, "fps_target.conf")); err == nil {
		switch value, _ := strconv.Atoi(strings.TrimSpace(string(data))); value {
		case 30, 45, 60, 90, 120:
			target = value
		}
	}
	// 容器重建不会更新已经运行的守护进程环境，每轮优先读取当前设备。
	limit := 45
	devFPS := strings.TrimSpace(os.Getenv("FNCAST_DEVICE_FPS"))
	if b, err := exec.Command(dockerBin(), "exec", contName, "getprop", "ro.boot.redroid_fps").Output(); err == nil && len(strings.TrimSpace(string(b))) > 0 {
		devFPS = strings.TrimSpace(string(b))
	}
	if v, _ := strconv.Atoi(devFPS); v >= 30 && v <= 240 {
		limit = v
	}
	// 单核机器连采集都跑不动，这里只做极低保护，不做档位压制
	if runtime.NumCPU() < 2 {
		limit = min(limit, 30)
	}
	if reducedFPS > 0 {
		limit = min(limit, reducedFPS)
	}
	return min(target, limit)
}

type captureSettings struct {
	Mode       string `json:"performance"`
	MinRate    int    `json:"min_bitrate"`
	MaxRate    int    `json:"max_bitrate"`
	Adaptive   bool   `json:"adaptive"`
	MaxSize    int    `json:"max_size"`
	Bitrate    int    `json:"bitrate"`
	Encoder    string `json:"encoder"`
	AudioCodec string `json:"audio_codec"`
}

func readCaptureSettings() captureSettings {
	// 2026-12-06：采集长边默认 1280 → 960。软件编码下 1280 长边只有十几帧，960 才流畅。
	cfg := captureSettings{Adaptive: true, MaxSize: 960, Bitrate: 4000000, Encoder: "auto", AudioCodec: "auto"}
	if data, err := os.ReadFile(filepath.Join(varDir, "stream_settings.json")); err == nil {
		if json.Unmarshal(data, &cfg) == nil {
			return cfg
		}
	}
	if value, err := strconv.Atoi(os.Getenv("FNCAST_MAX_SIZE")); err == nil && value >= 320 {
		cfg.MaxSize = value
	}
	if value, err := strconv.Atoi(os.Getenv("FNCAST_VIDEO_BITRATE")); err == nil && value >= 1000000 {
		cfg.Bitrate = value
	}
	if value := os.Getenv("FNCAST_VIDEO_ENCODER"); value != "" {
		cfg.Encoder = value
	}
	return cfg
}

func selectedAudioCodec(ip string, cfg captureSettings) string {
	if cfg.AudioCodec == "opus" || cfg.AudioCodec == "aac" {
		return cfg.AudioCodec
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "adb", "-s", ip+":5555", "shell", "dumpsys", "media.codec").CombinedOutput()
	if err == nil && strings.Contains(strings.ToLower(string(out)), "opus") {
		return "opus"
	}
	logf("未检测到可用 Opus 编码器，音频自动回退 AAC")
	return "aac"
}

// probeState 读取 arm_hw_probe.sh 写出的实测结论（$FNCAST_VAR/media_hw_probe.state）。
// 2026-12-06（D27）：探测脚本是跨架构的（x86_64/arm64 都跑），它枚举容器里 AOSP
// 实际暴露的厂商编码器并用 screenrecord 做真实出帧测试，只有通过才写 status=verified。
// 以前这份结论只通过 FNCAST_VIDEO_ENCODER 环境变量传给 avd，而 readCaptureSettings()
// 一旦读到 stream_settings.json 就提前返回，环境变量根本进不来 —— 探测等于白跑。
// 现在直接读状态文件：auto 档以实测结论为准，探测判定不可用时不再沿用任何硬编残留。
func probeState() (status, encoder string) {
	data, err := os.ReadFile(filepath.Join(varDir, "media_hw_probe.state"))
	if err != nil {
		return "", ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		switch key {
		case "status":
			status = value
		case "encoder":
			encoder = value
		}
	}
	return status, encoder
}

// softEncoder 从容器实际暴露的 H.264 编码器里挑一个软件编码器。
// 2026-12-06（D27）：以前这些分支一律写死 OMX.google.h264.encoder，但 AOSP 11+ 的
// redroid 镜像里常常没有这个名字（软件编码器是 c2.android.avc.encoder），
// 指定一个不存在的编码器会让 scrcpy 直接起不来 → 永久无画面。
// 列表读不到时返回空串，交给 scrcpy 自己按 MediaCodecList 选择，不再瞎猜名字。
func softEncoder(ip string) string {
	refreshEncoders(ip)
	if encListErr != nil || len(encList) == 0 {
		return ""
	}
	for _, name := range []string{"c2.android.avc.encoder", "OMX.google.h264.encoder"} {
		if containsStr(encList, name) {
			return name
		}
	}
	for _, name := range encList {
		lower := strings.ToLower(name)
		if strings.Contains(lower, "android") || strings.Contains(lower, "google") ||
			strings.Contains(lower, "software") || strings.Contains(lower, "sw") ||
			strings.Contains(lower, "ffmpeg") {
			return name
		}
	}
	return ""
}

// hardwareEncoderUsable 汇总两处探测结论：编码器探测脚本（probeState）优先，
// 没有结论时再看 hwenc.status / hwenc.deferred。只有明确 verified 才算「能用」。
func hardwareEncoderUsable() bool {
	if status, encoder := probeState(); status != "" {
		return status == "verified" && encoder != ""
	}
	status, _ := os.ReadFile(filepath.Join(varDir, "hwenc.status"))
	_, deferred := os.Stat(filepath.Join(varDir, "hwenc.deferred"))
	return strings.TrimSpace(string(status)) == "enabled" && os.IsNotExist(deferred)
}

func selectedVideoEncoder(ip string) string {
	if encoderDisabled {
		return softEncoder(ip)
	}
	cfg := readCaptureSettings()
	nodes, _ := filepath.Glob("/sys/class/drm/renderD*/device")
	for _, node := range nodes {
		vendor, _ := os.ReadFile(filepath.Join(node, "vendor"))
		device, _ := os.ReadFile(filepath.Join(node, "device"))
		driver, _ := filepath.EvalSymlinks(filepath.Join(node, "driver"))
		if strings.TrimSpace(string(vendor)) == "0x1002" && strings.TrimSpace(string(device)) == "0x1313" && filepath.Base(driver) == "radeon" {
			return softEncoder(ip)
		}
	}
	if _, err := os.Stat(filepath.Join(varDir, "hwenc.blocked")); err == nil {
		return softEncoder(ip)
	}
	if cfg.Encoder == "software" {
		return softEncoder(ip)
	}
	// 2026-12-09：daemon 在硬编不可用时会把这个字段改写成空串（保持软件编码），
	// 空串必须按 auto 处理，否则下面的「≥4 核默认软编」判定永远走不到。
	if cfg.Encoder != "" && cfg.Encoder != "auto" {
		if cfg.Encoder == "c2.hardware.encoder.h264" {
			status, _ := os.ReadFile(filepath.Join(varDir, "hwenc.status"))
			_, deferred := os.Stat(filepath.Join(varDir, "hwenc.deferred"))
			if strings.TrimSpace(string(status)) != "enabled" || !os.IsNotExist(deferred) {
				return softEncoder(ip)
			}
		}
		return cfg.Encoder
	}
	// auto 档：CPU ≥4 核且没有可用硬件编码器时，直接明确选软件编码。
	// 2026-12-09：实测软编比硬编更稳、更贴近目标帧率上限（60 → 接近 60，90 → 接近 90）；
	// 而「交给 scrcpy 自选」往往会挑到存在但跑不动的硬编，表现为掉帧甚至起不来。
	// 只有超过 4 核的机器才放宽这条：低于 4 核没有余量给软编，仍交给 scrcpy 自选。
	if runtime.NumCPU() >= 4 && !hardwareEncoderUsable() {
		logf("CPU %d 核、无可用硬件编码器 → 默认启用软件编码", runtime.NumCPU())
		return softEncoder(ip)
	}
	// auto 档：优先采用硬件探测脚本的实测结论（含 ARM），不再只看 hwenc.status。
	if status, encoder := probeState(); status != "" {
		if status == "verified" && encoder != "" {
			return encoder
		}
		// 探测已给出结论但不是 verified（software / unavailable / pending / unsupported）：
		// 明确回到软件编码，避免上一轮留下的硬编配置继续被沿用。
		return ""
	}
	status, _ := os.ReadFile(filepath.Join(varDir, "hwenc.status"))
	_, deferred := os.Stat(filepath.Join(varDir, "hwenc.deferred"))
	if strings.TrimSpace(string(status)) == "enabled" && os.IsNotExist(deferred) {
		return "c2.hardware.encoder.h264"
	}
	return ""
}

// containerH264Encoders 读取容器内 media_codecs.xml 的 <Encoders> 段，
// 返回真实可用的 H.264（video/avc）编码器名，按出现顺序。
func containerH264Encoders(ip string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "adb", "-s", ip+":5555", "shell",
		"cat /vendor/etc/media_codecs.xml /system/etc/media_codecs.xml /vendor/etc/media_codecs_*.xml 2>/dev/null").CombinedOutput()
	text := string(out)
	// 【2026-12-13 修·「容器内没有任何 H.264 编码器」误判】
	// CombinedOutput 会把 adb 自己的报错一起收进 text（error: device offline /
	// unauthorized / no devices / connection refused）。此时 text 非空、又解析不出
	// video/avc，旧逻辑就判成「镜像里没有 H.264 编码器」→ 本次不启动采集 →
	// 整场退回 screenrecord（实测 3 fps，画面像 PPT、滑动不跟手），
	// 而容器里其实好好地列着 OMX.google.h264.encoder。
	// adb 暂时不可用 ≠ 容器没有编码能力，必须按「读取失败」交给上层回退 scrcpy 自选。
	_low := strings.ToLower(text)
	for _, bad := range []string{"error: device", "error: no devices", "device offline",
		"unauthorized", "device not found", "connection refused"} {
		if strings.Contains(_low, bad) {
			first := strings.SplitN(strings.TrimSpace(text), "\n", 2)[0]
			return nil, errors.New("adb 暂不可用：" + first)
		}
	}
	// 2026-12-09：以前 err != nil 就直接返回错误（部分镜像缺某个 xml，cat 整体 exit 1），
	// 明明读到了内容也被判成「读取失败 → 交给 scrcpy 自选」，软编判定因此永远不生效。
	// 现在只看输出内容够不够用。
	if strings.TrimSpace(text) == "" {
		if err != nil {
			return nil, err
		}
		return nil, errors.New("media_codecs.xml 无内容")
	}
	// 2026-12-09：AOSP 14 镜像把真实编码器拆在 include 的子文件里
	//（<Include href="media_codecs_google_video.xml"/>），旧实现只截「第一段 <Encoders>」
	// 到它后面第一个 <Decoders>，结果只看见 vendor 那一个，c2.android.avc.encoder
	// 永远取不到 → 软件编码判定落空。现在把所有 <Encoders>…</Encoders> 段都扫一遍。
	secRe := regexp.MustCompile(`(?s)<Encoders>(.*?)</Encoders>`)
	sections := secRe.FindAllStringSubmatch(text, -1)
	tagRe := regexp.MustCompile(`(?s)<MediaCodec\b[^>]*>`)
	nameRe := regexp.MustCompile(`name="([^"]+)"`)
	typeRe := regexp.MustCompile(`type="([^"]+)"`)
	seen := map[string]bool{}
	list := []string{}
	scan := func(blob string) {
		for _, tag := range tagRe.FindAllString(blob, -1) {
			nm := nameRe.FindStringSubmatch(tag)
			ty := typeRe.FindStringSubmatch(tag)
			if nm == nil || ty == nil {
				continue
			}
			if !strings.Contains(strings.ToLower(ty[1]), "video/avc") {
				continue
			}
			if seen[nm[1]] {
				continue
			}
			seen[nm[1]] = true
			list = append(list, nm[1])
		}
	}
	if len(sections) > 0 {
		for _, sec := range sections {
			scan(sec[1])
		}
	} else {
		scan(text)
	}
	return list, nil
}

func refreshEncoders(ip string) {
	if !encListAt.IsZero() && time.Since(encListAt) < 2*time.Minute {
		return
	}
	encListAt = time.Now()
	encList, encListErr = containerH264Encoders(ip)
}

func containsStr(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// encPriority 按 google → c2 → redroid 的顺序排候选，其余保持容器内顺序。
// 【2026-12-10 修】以前把 OMX.redroid.h264.encoder 排第一，但 redroid 镜像的
// dumpsys 里虽然列着这个名字，scrcpy 自己的 MediaCodecList 里**并不存在**它，
// 指定后启动即 `Video encoder 'OMX.redroid.h264.encoder' for h264 not found`
// 秒退；avd 又按「连续 3 次失败 → 顺延下一个」的逻辑一路试到它，
// 于是每 5 秒重建一次、画面全是黑的。google/c2 前缀才是 scrcpy 认的。
func encPriority(list []string) []string {
	order := []string{
		"OMX.google.h264.encoder",
		"c2.android.avc.encoder",
		"c2.hardware.encoder.h264",
		"OMX.redroid.h264.encoder",
	}
	out := []string{}
	for _, want := range order {
		if containsStr(list, want) {
			out = append(out, want)
		}
	}
	for _, have := range list {
		if !containsStr(out, have) {
			out = append(out, have)
		}
	}
	return out
}

func wantOrAuto(want string) string {
	if want == "" {
		return "scrcpy 自选"
	}
	return want
}

// pickEncoder 返回本次要用的编码器；第二个返回值为 false 表示容器内没有任何可用 H.264 编码器。
// isSoftEncoder 判断编码器是不是纯软件编码（没有专用编码硬件参与）。
func isSoftEncoder(name string) bool {
	n := strings.ToLower(name)
	return strings.Contains(n, "omx.google") || strings.Contains(n, "c2.android") || strings.Contains(n, "software")
}

func pickEncoder(ip, want string) (string, bool) {
	// 【2026-12-10 修】redroid 镜像的 dumpsys 会列出 OMX.redroid.h264.encoder，
	// 硬编探测脚本也可能把它写进 encoder.status 传进来，但 scrcpy 自己的
	// MediaCodecList 里**没有这个名字**，指定后立刻
	// `Video encoder 'OMX.redroid.h264.encoder' for h264 not found` 秒退，
	// 再被「连续 3 次失败 → 顺延」逻辑一路重试，画面就变成每 5 秒重建一次。
	// 这种别名一律不认，交给 scrcpy 自选（它按 MediaCodecList 选，必然存在）。
	if strings.HasPrefix(want, "OMX.redroid.") {
		logf("忽略探测值 %s（scrcpy 的编码器列表里没有这个名字），改由 scrcpy 自选", want)
		want = ""
	}
	refreshEncoders(ip)
	if encListErr != nil {
		// 2026-12-06（D27）：读不到列表时以前「沿用原选择」，但原选择可能是
		// 写死的 OMX.google.h264.encoder —— 镜像里没有这个名字，scrcpy 直接起不来，
		// 表现就是永久无画面。只有探测脚本实测通过的编码器才值得在无法核对时继续用，
		// 其余一律交给 scrcpy 自选（它按 MediaCodecList 选，一定存在）。
		if status, encoder := probeState(); status == "verified" && encoder != "" && encoder == want {
			logf("读取容器编码器列表失败（%v），沿用已实测通过的编码器：%s", encListErr, want)
			encNone = false
			return want, true
		}
		logf("读取容器编码器列表失败（%v），改由 scrcpy 自选（原选择 %s 未经验证）", encListErr, wantOrAuto(want))
		encNone = false
		return "", true
	}
	if len(encList) == 0 {
		encNone = true
		logf("容器内没有任何 H.264 编码器（media_codecs.xml 的 <Encoders> 里没有 video/avc），无法出画面：属镜像能力缺口")
		return "", false
	}
	encNone = false
	// 【2026-12-15 修】探测脚本只验证「能出帧」，会把 OMX.google.h264.encoder 写进
	// FNCAST_VIDEO_ENCODER；可这个旧版 OMX 软编在 360x800 上实测只有 ~30fps，
	// 用户看到的「WebSocket 最多 30 帧」就是它卡住的，不是通道上限。
	// 同一个镜像里只要有 Codec2 的 c2.android.avc.encoder（多线程软编，明显更快），
	// 就优先用它，并说明为什么换。
	if want == "OMX.google.h264.encoder" && containsStr(encList, "c2.android.avc.encoder") {
		logf("编码器换用 c2.android.avc.encoder（探测值 %s 是旧版 OMX 软编，实测只有 ~30fps）", want)
		want = "c2.android.avc.encoder"
	}
	if want != "" && containsStr(encList, want) && !encTried[want] {
		return want, true
	}
	if want != "" && !containsStr(encList, want) {
		logf("指定编码器 %s 在容器内不存在（可用：%s），改用可用编码器", want, strings.Join(encList, ", "))
	}
	if want == "" && !encAutoFail {
		return "", true // 首次仍交给 scrcpy 自选，不改变既有行为
	}
	// 上一轮显式指定的编码器启动即失败：本轮回退 auto，让 scrcpy 自己选一次，
	// 不再在「指定 → 失败 → 顺延下一个指定」的循环里空转。
	if encForceAuto && !encAutoFail {
		logf("上一轮指定编码器启动失败，本轮回退由 scrcpy 自选")
		return "", true
	}
	for _, c := range encPriority(encList) {
		if encTried[c] {
			continue
		}
		return c, true
	}
	encNone = true
	logf("容器内 H.264 编码器（%s）已全部尝试失败，无法出画面", strings.Join(encList, ", "))
	return "", false
}

func writeEncoderStatus(v string) {
	_ = os.WriteFile(filepath.Join(varDir, "encoder.status"), []byte(v+"\n"), 0644)
}

func recordActiveFPS(fps int) {
	path := filepath.Join(varDir, "fps_active.conf")
	if err := os.WriteFile(path+".tmp", []byte(strconv.Itoa(fps)+"\n"), 0644); err == nil {
		_ = os.Rename(path+".tmp", path)
	}
}

// —— 容器主路由规则补齐（2026-12-10）——
//
// 现象：容器刚起来时 adb connect 报 device not found、宿主 ping 容器 100% 丢包，
// 容器内自己 ping 宿主直接 "Network is unreachable"。
// 原因：AOSP 的 netd 在容器 netns 里装了这条兜底策略
//
//	32000: from all unreachable
//
// 没有 netd 标记（fwmark）的流量全部不可达，而 adbd/icmp 都不带标记，
// 于是容器对外彻底闭网 —— 采集永远起不来（avd.log 里只有「adb 授权仍未就绪」）。
// 修法：补一条 pref 9900 的 `from all lookup main`，让未标记流量走主路由表。
// 注意 netd 会周期性重建 ip rule（实测补上后 2 分钟内又被冲回 unreachable），
// 所以不能只补一次：在容器里留一个 5 秒自检的常驻小守护（/data/local/tmp/netfix.sh）。
func ensureContainerNet() {
	// 1) 先同步补一次，保证本轮立刻可用。2026-12-17：容器内不再用 grep（Android 15 会崩）。
	ruleOut, _ := sh(dockerBin(), "exec", "-u", "0", contName, "sh", "-c", "ip rule 2>/dev/null")
	if !strings.Contains(ruleOut, "lookup main") {
		_, _ = sh(dockerBin(), "exec", "-u", "0", contName, "sh", "-c",
			"ip rule add from all lookup main pref 9900 2>/dev/null; ip route flush cache 2>/dev/null; true")
	}
	// 2) 容器内常驻守护（容器重启 /data 保留但进程会没，所以每轮都检查一下）
	alive, _ := sh(dockerBin(), "exec", "-u", "0", contName, "sh", "-c",
		"p=$(cat /data/local/tmp/netfix.pid 2>/dev/null); [ -n \"$p\" ] && kill -0 \"$p\" 2>/dev/null && echo up")
	if strings.Contains(alive, "up") {
		return
	}
	const script = `#!/system/bin/sh
LOG=/data/local/tmp/netfix.log
echo "$(date '+%F %T') netfix 守护启动 $$" >>"$LOG"
echo $$ >/data/local/tmp/netfix.pid
has_main() {
  ip rule 2>/dev/null | { while IFS= read -r l; do case "$l" in *"lookup main"*) return 0;; esac; done; return 1; }
}
while true; do
  if ! has_main; then
    ip rule add from all lookup main pref 9900 2>/dev/null
    ip route flush cache 2>/dev/null
    echo "$(date '+%F %T') 已补主路由规则" >>"$LOG"
  fi
  sleep 5
done
`
	tmp := filepath.Join(varDir, "netfix.sh")
	if err := os.WriteFile(tmp, []byte(script), 0755); err != nil {
		logf("写入容器网络守护脚本失败: %v", err)
		return
	}
	if _, err := sh(dockerBin(), "cp", tmp, contName+":/data/local/tmp/netfix.sh"); err != nil {
		logf("推送容器网络守护失败: %v", err)
		return
	}
	_, _ = sh(dockerBin(), "exec", "-u", "0", contName, "chmod", "755", "/data/local/tmp/netfix.sh")
	_, _ = sh(dockerBin(), "exec", "-u", "0", contName, "sh", "-c",
		"pkill -f netfix.sh 2>/dev/null; rm -f /data/local/tmp/netfix.pid; true")
	if _, err := sh(dockerBin(), "exec", "-d", "-u", "0", contName, "sh", "/data/local/tmp/netfix.sh"); err != nil {
		logf("启动容器网络守护失败: %v", err)
		return
	}
	time.Sleep(time.Second)
	log, _ := sh(dockerBin(), "exec", "-u", "0", contName, "sh", "-c",
		"tail -n 2 /data/local/tmp/netfix.log 2>&1")
	logf("已启动容器网络守护（%s）", strings.TrimSpace(log))
}

// —— AOSP 14+ 内置键盘补齐（2026-12-10）——
//
// 现象：AOSP 14 容器 input 子系统里一个键盘设备都没有，dumpsys input 里
//
//	BuiltInKeyboardId: -2
//
// 于是 scrcpy 5.x 的控制通道（control=true，daemon 默认开）在构造 Controller 时
// 走 KeyCharacterMap.load(VIRTUAL_KEYBOARD=-1) → InputManagerGlobal.getInputDevice(-1)
// 返回 null，直接 NPE：
//
//	Attempt to invoke virtual method 'android.view.InputDevice ... getInputDevice(int)'
//	on a null object reference  at KeyCharacterMap.load / Controller.<init>
//
// 控制通道一建立就断，视频流随之 EOF，自动降档重试 —— 用户看到的就是
// 「帧率面板有数、画面划不动、采集每 40 秒重建一次」。
//
// 修法：容器里用 /dev/uinput 造一个常驻虚拟键盘，名字必须以 -keypad 结尾 ——
// AOSP 的 idc 默认规则是「名字以 -keypad 结尾即 keyboard.builtIn=1」，
// 才会被认成内置键盘，系统才建立 id=-1 的 Virtual 设备。
// 实测叫 yunxia-virt-kbd / gpio-keys / Power Button 都判成外接（builtinKeyboard=false）。
// 另外容器 /dev 是独立 tmpfs，内核在宿主 devtmpfs 建的 event 节点不会自动出现，
// 所以 virtkbd 自己从 /proc/bus/input/devices 读回主次设备号再 mknod 进容器。
func keyboardReady() bool {
	out, err := sh(dockerBin(), "exec", "-u", "0", contName, "sh", "-c",
		"dumpsys input 2>/dev/null")
	if err != nil {
		return false
	}
	idx := strings.Index(out, "BuiltInKeyboardId:")
	if idx < 0 {
		return false
	}
	rest := strings.Fields(out[idx+len("BuiltInKeyboardId:"):])
	if len(rest) == 0 {
		return false
	}
	return rest[0] != "-2"
}

func ensureKeyboard() {
	if keyboardReady() {
		return
	}
	bin := filepath.Join(appDir, "server", "virtkbd_"+runtime.GOARCH)
	if _, err := os.Stat(bin); err != nil {
		logf("虚拟键盘工具缺失（%s），本轮不做键盘补齐: %v", bin, err)
		return
	}
	dst := "/data/local/tmp/virtkbd"
	if _, err := sh(dockerBin(), "cp", bin, contName+":"+dst); err != nil {
		logf("推送虚拟键盘工具失败: %v", err)
		return
	}
	_, _ = sh(dockerBin(), "exec", "-u", "0", contName, "chmod", "755", dst)
	_, _ = sh(dockerBin(), "exec", "-u", "0", contName, "sh", "-c", "pkill -x virtkbd 2>/dev/null; true")
	if _, err := sh(dockerBin(), "exec", "-d", "-u", "0", contName, "sh", "-c",
		"exec "+dst+" >>/data/local/tmp/virtkbd.log 2>&1"); err != nil {
		logf("启动虚拟键盘失败: %v", err)
		return
	}
	// 实测 uinput 设备从创建到被 AOSP EventHub 收进 input 子系统要 10~20 秒
	// （红米级别机型快、x86 容器慢），这里给到 30×600ms=18 秒，避免「首轮等不到就当失败、
	// 第二轮才补上」导致的采集重建一次。
	for i := 0; i < 30; i++ {
		time.Sleep(600 * time.Millisecond)
		if keyboardReady() {
			logf("已补齐容器内置键盘（BuiltInKeyboardId 不再是 -2）")
			return
		}
	}
	tail, _ := sh(dockerBin(), "exec", "-u", "0", contName, "sh", "-c",
		"tail -n 3 /data/local/tmp/virtkbd.log 2>&1")
	logf("内置键盘未生效，容器内日志：%s", strings.TrimSpace(tail))
}

// startScrcpy 常驻启动。video+audio 同开，一次启动同时产两路流。
func containerSDK() int {
	// 容器用户态卡死时 docker exec 会一直挂住，必须加超时。
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, dockerBin(), "exec", "-u", "0", contName, "sh", "-c",
		"getprop ro.build.version.sdk 2>/dev/null").Output()
	if err == nil {
		if n, _ := strconv.Atoi(strings.TrimSpace(string(out))); n > 0 {
			return n
		}
	}
	// 兜底：用户态无响应时按镜像标签判断版本（用于日志与诊断口径）。
	img, _ := sh(dockerBin(), "inspect", "-f", "{{.Config.Image}}", contName)
	img = strings.TrimSpace(img)
	if i := strings.LastIndex(img, ":"); i >= 0 {
		tag := img[i+1:]
		for _, v := range []struct {
			key string
			sdk int
		}{{"16.", 36}, {"15.", 35}, {"14.", 34}, {"13.", 33}, {"12.", 32}, {"11.", 30}} {
			if strings.HasPrefix(tag, v.key) {
				return v.sdk
			}
		}
	}
	return 0
}

func startScrcpy(ip string) {
	// 控制通道要能建起来，先保证容器里有内置键盘（否则 scrcpy 构造 Controller 就 NPE）。
	ensureKeyboard()
	// 【2026-11-28 修·NAS 黑屏根因】启动 scrcpy 前必须先把容器里的 screenrecord 杀干净。
	// screenrecord 会独占虚拟屏幕，scrcpy 拿不到 surface 会立刻退出（Aborted），
	// 实测表现就是日志循环「采集进程已启动 → 3 秒后进程已消失 → 连续 3 次暂停 5 分钟」，
	// 面板一直黑屏。以前只在 scrcpy 通道建立后才停 screenrecord，那时已经晚了。
	_ = exec.Command(dockerBin(), "exec", "-u", "0", contName, "sh", "-c",
		"pkill -9 -x screenrecord 2>/dev/null; true").Run()
	killMainScrcpy("9")
	// 【2026-12-08 修】AOSP 13 上「滑不动 / 1~2 帧」的第一环在这里：
	// 旧逻辑只 kill 进程、固定睡 1.2 秒就起新的 scrcpy，而容器里的 @scrcpy 抽象套接字
	// 还没回收，新实例绑定失败立刻 Aborted（avd.log 里只有一行 Address already in use，
	// log_level=error 时连异常都不打印），随后整场退回 screenrecord、控制通道彻底消失。
	// 现在等套接字真正消失再启动；同时每次启动前强制校一遍 jar 字节数（tmp 目录被清理
	// 过就会 ClassNotFoundException，同样是静默 Aborted）。
	waitSocketFree(6 * time.Second)
	if !ensureJar() {
		logf("采集器 jar 不可用，本轮放弃启动（下轮重试）")
		return
	}
	run := filepath.Join(varDir, ".avd_run.sh")
	fps := readTargetFPS(ip)
	activeFPS = fps
	recordActiveFPS(0)
	logf("本轮编码器目标帧率 %d fps", fps)
	cfg := readCaptureSettings()
	audioCodec := selectedAudioCodec(ip, cfg)
	br := strconv.Itoa(cfg.Bitrate)
	ms := strconv.Itoa(cfg.MaxSize)
	// 可选指定编码器（例如 c2.hardware.encoder.h264）。默认不指定，
	// 由 scrcpy 按 MediaCodecList 顺序选择；失败后由上层清空该值回退。
	enc := selectedVideoEncoder(ip)
	enc, encOK := pickEncoder(ip, enc)
	if !encOK {
		writeEncoderStatus("none")
		logf("本次不启动采集：无 H.264 编码器可用（镜像能力缺口或全部候选已失败）")
		return
	}
	lastEnc, lastEncAuto = enc, enc == ""
	writeEncoderStatus(wantOrAuto(enc))
	limit := tuneCapture(&cfg, enc)
	fps = min(fps, limit)
	activeFPS = fps
	br, ms = strconv.Itoa(cfg.Bitrate), strconv.Itoa(cfg.MaxSize)
	logf("采集模式 %s / %s：目标 %d fps，长边 %s，码率 %s", cfg.Mode, wantOrAuto(enc), fps, ms, br)
	// 2026-12-16：Android 16 的 AudioRecord/AudioFlinger -12 根因已定位为
	// audioserver（64 位）与 mediaserver（x86 为 32 位）未注入 ashmem 兼容层，
	// 导致 FMQ/ashmem 分配失败；tune_compose 已为二者挂 rc + LD_PRELOAD，
	// 修复后 AOSP 16 与 11~15 一致，正常开启视频+音频。
	audioOn := true
	args := "log_level=error video=true audio=" + strconv.FormatBool(audioOn)
	if audioOn {
		args += " audio_source=output audio_codec=" + audioCodec + " audio_bit_rate=64000"
	}
	args += " max_size=" + ms + " max_fps=" + strconv.Itoa(fps) + " video_bit_rate=" + br +
		// 120 fps 下两秒超过 180 帧缓存，缩短关键帧间隔以便新观众追上实时画面。
		" video_codec_options=i-frame-interval=1" +
		" tunnel_forward=true control=" + ctrlFlag()
	if enc != "" {
		args += " video_encoder=" + enc
		logf("按 FNCAST_VIDEO_ENCODER 指定编码器: %s", enc)
	}
	// 2026-12-09：AOSP 14+ 必须带 BOOTCLASSPATH / DEX2OATBOOTCLASSPATH，
	// 否则 app_process 一启动就被 ART 断言打死（scrcpy 每 4 秒 Aborted）。
	bp, dp := appProcessEnv()
	body := "#!/bin/sh\n" +
		"BP='" + bp + "'\n" +
		"DP='" + dp + "'\n" +
		"exec adb -s " + ip + ":5555 shell \"BOOTCLASSPATH=$BP DEX2OATBOOTCLASSPATH=$DP CLASSPATH=" + jarPath +
		" app_process / com.genymobile.scrcpy.Server 5.1 " + args + "\"\n"
	if err := os.WriteFile(run, []byte(body), 0o755); err != nil {
		logf("写启动脚本失败: %v", err)
		return
	}
	c := exec.Command("setsid", "sh", run)
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	if err := c.Start(); err != nil {
		logf("启动采集失败: %v", err)
		return
	}
	go func() { _ = c.Wait() }()
	logf("采集进程已启动 (pid=%d)", c.Process.Pid)
}

// ctrlFlag 返回 scrcpy 的 control= 参数。默认关闭（保守），
// 只有显式 FNCAST_SCRCPY_CONTROL=1 才启用低延迟注入通道。
func ctrlFlag() string {
	if os.Getenv("FNCAST_SCRCPY_CONTROL") == "1" {
		return "true"
	}
	return "false"
}

func socketReady() bool {
	// 必须精确匹配主会话的抽象套接字 @scrcpy（单应用会话是 @scrcpy_<scid>）。
	// 2026-12-17：改为读取 /proc/net/unix 后在 Go 侧判断，避免 Android 15 的 grep SIGSEGV。
	return unixHasMainScrcpy()
}

func main() {
	flag.StringVar(&varDir, "var", "/vol1/@appdata/yunxia", "appdata 目录")
	flag.StringVar(&appDir, "app", "/vol1/@appcenter/yunxia", "应用目录")
	flag.StringVar(&udpAddr, "udp", "127.0.0.1:18450", "音频(Opus)转发目标")
	flag.StringVar(&tcpAddr, "tcp", "127.0.0.1:18451", "视频(H.264)转发目标")
	flag.StringVar(&contName, "container", "yunxia-redroid", "容器名")
	flag.BoolVar(&enableVideo, "video", true, "是否同时采集视频")
	flag.Parse()

	logf("fncastavd 启动 var=%s app=%s udp=%s tcp=%s video=%v",
		varDir, appDir, udpAddr, tcpAddr, enableVideo)

	if ctrlFlag() == "true" {
		go inputServer() // 宿主机 fncast 把触控指令写到 18448
	}

	// 连续失败退避：scrcpy 被 TERM 之后重启必 Aborted（MediaCodec 实例泄漏），
	// 只有容器刚重启后的第一次能成功。不加退避的话，每 2 秒重试一次、
	// 每次都再消耗一次编码器，只会把状态越搞越死。
	fail := 0
	for {
		if runOnce() {
			fail = 0
			encTried = map[string]bool{}
			encAutoFail = false
			encForceAuto = false
			encNone = false
			reducedFPS = 0
			if _, err := os.Stat(filepath.Join(varDir, "capture.restart")); err != nil {
				time.Sleep(2 * time.Second)
			}
			continue
		}
		fail++
		// 设备尚未就绪、套接字冲突和缺少 jar 都不能说明帧率超限。
		if activeFPS > 30 && lastFailReason == "" {
			for _, lower := range []int{90, 60, 45, 30} {
				if activeFPS > lower {
					reducedFPS = lower
					logf("%d fps 编码启动失败，下次以 %d fps 重试", activeFPS, lower)
					break
				}
			}
		}
		if fail >= 3 {
			// 记录本次失败涉及的编码器，按候选顺序顺延；全部失败给出明确结论。
			// 2026-12-10：只有「编码器名在设备上不存在」才划掉候选，
			// socket 残留 / sc.jar 丢失导致的秒退不能算编码器不可用。
			reason := lastFailReason
			if lastEncAuto {
				if reason == "enc" {
					encAutoFail = true
					logf("scrcpy 自选编码器连续 %d 次失败（编码器不存在），改为显式指定可用编码器", fail)
				} else {
					logf("scrcpy 自选编码器连续 %d 次失败但归因=%s，不判定为编码器能力缺口", fail, orUnknown(reason))
				}
			} else if lastEnc != "" {
				if reason == "enc" {
					encTried[lastEnc] = true
					logf("编码器 %s 在设备上不存在，顺延到下一个可用编码器", lastEnc)
				} else {
					logf("编码器 %s 连续 %d 次失败但归因=%s，保留该编码器继续重试", lastEnc, fail, orUnknown(reason))
				}
			}
			fail = 0
			if encNone && reason == "enc" {
				logf("无可用 H.264 编码器，60 秒后重新探测；请更换镜像或启用硬件编码")
				encTried = map[string]bool{}
				encAutoFail = false
				encListAt = time.Time{}
				time.Sleep(60 * time.Second)
				continue
			}
			time.Sleep(3 * time.Second)
			continue
		}
		time.Sleep(2 * time.Second)
	}
}

// logScrcpyDiag 在 scrcpy 秒退时把容器 logcat 里的关键行抄进 avd.log。
// 以前 log_level=error 把异常吞掉，面板上只能看到「进程已消失」，现场无法复盘。
// 2026-12-17：容器内不再跑 grep（redroid 15 x86_64 的 toybox grep -E 会 SIGSEGV，
	// 而且崩溃墓碑里的“Cmdline: grep -Ei not found on the device...”会被旧判据当成
	// scrcpy 自己的报错，导致把可用编码器逐个误杀）。这里整段取回在 Go 里筛。
func logScrcpyDiag() {
	out, err := sh(dockerBin(), "exec", "-u", "0", contName, "sh", "-c",
		"logcat -d -t 300 2>/dev/null")
	if err != nil {
		return
	}
	var hits []string
	for _, line := range strings.Split(out, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.Contains(t, " F DEBUG") || strings.Contains(t, "Cmdline:") ||
			strings.Contains(t, "tombstone_dump") || strings.Contains(t, "crash_dump") {
			continue
		}
		low := strings.ToLower(t)
		if strings.Contains(low, "scrcpy") || strings.Contains(low, "mediacodec") ||
			strings.Contains(low, "abort") || strings.Contains(low, "address already in use") {
			hits = append(hits, t)
		}
	}
	if len(hits) > 12 {
		hits = hits[len(hits)-12:]
	}
	for _, line := range hits {
		logf("scrcpy 现场 | %s", line)
	}
}

// scrcpyFailReason 判定上一次 scrcpy 秒退的真实原因。
//
// 【2026-12-10 修】以前「进程消失」一律当成「编码器不可用」，3 次失败就把编码器
// 标记 tried 并顺延。但实测在 AOSP 11~16 上，秒退绝大多数与编码器无关：
//
//	not found on the device / 'xxx' for h264 not found → 编码器名在设备上不存在（真·编码器问题）
//	Address already in use                             → 容器里 @scrcpy 套接字仍被残留进程占着
//	ClassNotFoundException / Aborted                   → /data/local/tmp 被清空导致 sc.jar 丢失
//
// 只有第一种才该把这个编码器从候选里划掉；后两种属于环境问题，划掉编码器只会
// 把本来能用的软编一个个废掉，最后误报「无可用 H.264 编码器（镜像能力缺口）」。
func scrcpyFailReason() string {
	out, _ := sh(dockerBin(), "exec", "-u", "0", contName, "sh", "-c",
		"logcat -d -t 400 2>/dev/null")
	var buf strings.Builder
	for _, line := range strings.Split(out, "\n") {
		t := strings.TrimSpace(line)
		// 跳过 native crash tombstone 与命令行记录，避免把诊断命令/崩溃字节误判为编码器错误。
		if t == "" || strings.Contains(t, " F DEBUG") || strings.Contains(t, "Cmdline:") ||
			strings.Contains(t, "crash_dump") || strings.Contains(t, "tombstone_dump") {
			continue
		}
		buf.WriteString(strings.ToLower(t))
		buf.WriteByte('\n')
	}
	s := buf.String()
	switch {
	case strings.Contains(s, "not found on the device") || strings.Contains(s, "for h264 not found"):
		return "enc"
	case strings.Contains(s, "address already in use"):
		return "socket"
	case strings.Contains(s, "classnotfoundexception") || strings.Contains(s, "noclassdeffounderror") ||
		strings.Contains(s, "aborted") || strings.Contains(s, "dex2oatbootclasspath") ||
		strings.Contains(s, "bootclasspath"):
		return "art"
	}
	return ""
}

func orUnknown(s string) string {
	if s == "" {
		return "未知"
	}
	return s
}

// 仅在没有常驻采集时检查。冷启动时让 SystemUI 和桌面先完成初始化，
// 用一次容器命令等待，避免在 NAS 上反复启动 docker 客户端。
func waitForAndroidDesktop() {
	ctx, cancel := context.WithTimeout(context.Background(), 125*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, dockerBin(), "exec", contName, "sh", "-c",
		`n=0; while [ "$(getprop sys.boot_completed)" != 1 ]; do
			[ "$n" -lt 120 ] || exit 1
			sleep 1
			n=$((n+1))
		done; echo "$n"`).Output()
	if err != nil {
		logf("未确认系统启动完成，继续尝试采集；若桌面无响应，请查看容器日志中的系统事件")
	} else if delay := strings.TrimSpace(string(out)); delay != "0" {
		logf("系统完成启动，开始采集（等待 %s 秒）", delay)
	}
}

func frameworkPID(serial string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, "adb", "-s", serial, "shell", "pidof", "system_server").Output()
	if err != nil {
		return ""
	}
	fields := strings.Fields(string(out))
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

func runOnce() bool {
	lastFailReason, activeFPS = "", 0
	_ = os.Remove(filepath.Join(varDir, "capture.restart"))
	videoBefore := vidBytes.Load()
	if !containerRunning() {
		time.Sleep(5 * time.Second)
		return false
	}
	ip := containerIP()
	if ip == "" {
		logf("取不到容器 IP")
		time.Sleep(5 * time.Second)
		return false
	}
	if !ensureJar() {
		time.Sleep(10 * time.Second)
		return false
	}
	ensureContainerNet()
	if !ensureAdb(ip) {
		logf("adb 连接容器失败，5 秒后重试")
		time.Sleep(5 * time.Second)
		return false
	}
	serial := ip + ":5555"

	// 已有活的 scrcpy 就复用，绝不重启（重启必 Aborted）
	if !scrcpyAlive() {
		waitForAndroidDesktop()
		startScrcpy(ip)
	} else {
		logf("检测到已有 scrcpy 常驻，直接复用（不重启）")
	}

	ok := false
	for i := 0; i < 20; i++ {
		if i == 0 {
			time.Sleep(80 * time.Millisecond)
		} else {
			time.Sleep(500 * time.Millisecond)
		}
		if socketReady() {
			ok = true
			break
		}
		// 3.5 秒还没 socket、而且进程已经没了 → 基本可以判定 Aborted，
		// 早点失败交给上层退避，不要在这里干等满 10 秒。
		if i == 6 && !scrcpyAlive() {
			reason := scrcpyFailReason()
			lastFailReason = reason
			logf("scrcpy 进程已消失（疑似 Aborted，归因=%s），提前判定失败", orUnknown(reason))
			logScrcpyDiag()
			// 2026-12-06（D27）：本轮显式指定了编码器却秒退，先判断是不是「名字不存在」，
			// 是才回退 auto；socket 残留 / jar 丢失一律保留原选择，只退避重试。
			// 2026-12-10：加了归因，避免一次环境抖动就把可用编码器废掉。
			if reason == "enc" && lastEnc != "" && !encForceAuto {
				encForceAuto = true
				logf("指定编码器 %s 在设备上不存在，下一轮先回退 auto 重试", lastEnc)
			} else if reason != "enc" {
				logf("本次秒退与编码器无关（%s），保留编码器选择 %s，仅退避重试", orUnknown(reason), wantOrAuto(lastEnc))
			}
			return false
		}
	}
	if !ok {
		logf("socket 未就绪")
		return false
	}

	// 三路连接共用同一条设备专属转发，与 scrcpy 5.1 客户端的顺序一致。
	out, err := exec.Command("adb", "-s", serial, "forward", "tcp:0", "localabstract:scrcpy").CombinedOutput()
	if err != nil {
		logf("主屏 ADB 转发失败: %v %s", err, strings.TrimSpace(string(out)))
		killScrcpy()
		return false
	}
	port, err := strconv.ParseUint(strings.TrimSpace(string(out)), 10, 16)
	if err != nil || port == 0 {
		logf("主屏 ADB 转发未返回有效端口")
		killScrcpy()
		return false
	}
	portText := strconv.FormatUint(port, 10)
	defer exec.Command("adb", "-s", serial, "forward", "--remove", "tcp:"+portText).Run()
	vconn, aconn, control, err := connectScrcpyChannels("127.0.0.1:"+portText, enableVideo, ctrlFlag() == "true")
	if err != nil {
		logf("scrcpy 5.1 通道握手失败: %v", err)
		killScrcpy()
		return false
	}
	// 2026-12-17：GMS 安装/手动重启走的是 Android 框架软重启（stop; start），
	// 容器 StartedAt 不变、scrcpy app_process 也活着，但 SurfaceFlinger/MediaCodec
	// 已被重置，旧会话从此一帧不出（页面一直「已连接」、fps 0、黑屏）。
	// 记录 system_server PID，变化即说明框架重启，主动结束本会话重建采集。
	fwPID := frameworkPID(serial)
	if control != nil {
		startControl(control)
		defer disconnectControl(control)
	}

	done := make(chan struct{}, 2)
	videoFinished := make(chan struct{})
	go func() {
		defer close(videoFinished)
		if vconn != nil {
			if err := pumpVideo(vconn); err != nil {
				logf("视频流结束: %v", err)
			}
			vconn.Close()
		}
		done <- struct{}{}
	}()
	go func() {
		if err := pumpAudio(aconn); err != nil {
			logf("音频流结束: %v", err)
			if errors.Is(err, errAudioUnavailable) && enableVideo {
				<-videoFinished
			}
		}
		aconn.Close()
		done <- struct{}{}
	}()
	// 设置变化时关闭当前流，让主循环读取新配置。
	restart := filepath.Join(varDir, "capture.restart")
	ticker := time.NewTicker(350 * time.Millisecond)
	lastFWCheck := time.Now()
	finished := false
	finishedBySettings := false
	for !finished {
		select {
		case <-done:
			finished = true
		case <-ticker.C:
			if now := time.Now(); now.Sub(lastFWCheck) >= 5*time.Second {
				lastFWCheck = now
				cur := frameworkPID(serial)
				if fwPID != "" && cur != "" && cur != fwPID {
					logf("检测到 Android 系统框架重启（system_server %s → %s），重建采集会话", fwPID, cur)
					finishedBySettings = true
					if vconn != nil {
						vconn.Close()
					}
					aconn.Close()
					<-done
					finished = true
					continue
				}
				if fwPID == "" && cur != "" {
					fwPID = cur
				}
			}
			if expireAdaptiveLevel() {
				logf("画质自适应档位已过期，恢复默认采集")
			}
			if _, err := os.Stat(restart); err == nil {
				logf("投屏设置已变化，重新建立采集")
				finishedBySettings = true
				if vconn != nil {
					vconn.Close()
				}
				aconn.Close()
				<-done
				finished = true
				encoderDisabled = false
				reducedFPS = 0
			}
		}
	}
	ticker.Stop()
	if vconn != nil {
		vconn.Close()
		aconn.Close()
	}
	<-done
	killScrcpy()
	// 连接正常建立过就算这一轮成功（后续断开按新的失败计数走）
	connected := vconn != nil && vidBytes.Load() > videoBefore
	if connected || finishedBySettings {
		return true
	}
	return false
}

// pumpVideo 解析 scrcpy 5.x 视频流，把 H.264 Annex-B 转发到主服务 TCP。
// 主服务用已有的 pumpSamples 按起始码切帧。
func connectScrcpyChannels(addr string, videoEnabled, controlEnabled bool) (video, audio, control net.Conn, err error) {
	var opened []net.Conn
	defer func() {
		if err != nil {
			for _, conn := range opened {
				_ = conn.Close()
			}
		}
	}()
	dial := func(stage string) (net.Conn, error) {
		c, err := net.DialTimeout("tcp", addr, 3*time.Second)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", stage, err)
		}
		opened = append(opened, c)
		return c, nil
	}
	// ADB 转发的 connect 成功只证明宿主端口可连。等首路探测字节，
	// 才能确认 Android 已接收第一条连接，随后建立音频与控制通道。
	first, err := dial("首路媒体")
	if err != nil {
		return nil, nil, nil, err
	}
	var ack [1]byte
	_ = first.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := io.ReadFull(first, ack[:]); err != nil {
		return nil, nil, nil, fmt.Errorf("首路探测字节: %w", err)
	}
	if ack[0] != 0 {
		return nil, nil, nil, errors.New("首路探测字节无效")
	}
	_ = first.SetReadDeadline(time.Time{})
	if videoEnabled {
		video = first
		audio, err = dial("音频")
		if err != nil {
			return nil, nil, nil, err
		}
	} else {
		audio = first
	}
	if controlEnabled {
		control, err = dial("控制")
		if err != nil {
			return nil, nil, nil, err
		}
	}
	return video, audio, control, nil
}

func pumpVideo(conn net.Conn) error {
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	br := bufio.NewReaderSize(conn, 1<<16)

	// 探测字节已在建立音视频通道时读取。
	codec, err := readCodecID(br, true)
	if err != nil {
		return fmt.Errorf("读视频头: %w", err)
	}
	if codec != "h264" {
		return fmt.Errorf("主屏收到非 H.264 视频头 %q", codec)
	}
	logf("scrcpy 5.1 H.264 视频通道已建立")

	var tcp net.Conn
	defer func() {
		if tcp != nil {
			tcp.Close()
		}
		recordActiveFPS(0)
	}()
	var header [12]byte
	var config []byte
	var latestIDR []byte
	var lastRefresh time.Time
	waiting := true
	firstFrameDeadline := time.Now().Add(15 * time.Second)
	send := func(data []byte) bool {
		if tcp == nil {
			if latestIDR == nil {
				if !waiting && time.Since(lastRefresh) > 3*time.Second && controlReady() {
					lastRefresh = time.Now()
					_ = ctrlWrite([]byte{17})
				}
				return false
			}
			conn, err := net.DialTimeout("tcp", tcpAddr, 350*time.Millisecond)
			if err != nil {
				return false
			}
			tcp = conn
			logf("视频接收端已连接，发送最新关键帧")
			if !writeVideoPacket(tcp, latestIDR) {
				tcp.Close()
				tcp = nil
				return false
			}
			recordActiveFPS(activeFPS)
			return true
		}
		if !writeVideoPacket(tcp, data) {
			tcp.Close()
			tcp = nil
			return false
		}
		return true
	}
	for {
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		if n, err := io.ReadFull(br, header[:]); err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() && n == 0 {
				if waiting && time.Now().After(firstFrameDeadline) {
					return errors.New("采集 15 秒未收到关键帧，重建音视频会话")
				}
				send(make([]byte, 12))
				continue
			}
			return fmt.Errorf("读视频包头: %w", err)
		}
		_ = conn.SetReadDeadline(time.Now().Add(8 * time.Second))
		flags := binary.BigEndian.Uint64(header[:8])
		// scrcpy 5.x session packet：最高位为 1，后 8 字节为宽高；它不是
		// media frame，不能按 packet-size 继续读包体。
		if flags&(uint64(1)<<63) != 0 {
			w := binary.BigEndian.Uint32(header[4:8])
			h := binary.BigEndian.Uint32(header[8:12])
			if w > 0 && h > 0 && w <= 8192 && h <= 8192 {
				setDisplaySize(int(w), int(h))
				logf("视频尺寸 %dx%d", w, h)
			} else {
				logf("忽略异常会话尺寸 %dx%d，等待下一次尺寸包", w, h)
			}
			continue
		}
		size := binary.BigEndian.Uint32(header[8:])
		if size == 0 {
			continue
		}
		if size > 4<<20 {
			return errors.New("视频包尺寸异常")
		}
		data := make([]byte, size)
		if _, err := io.ReadFull(br, data); err != nil {
			return fmt.Errorf("读视频包体: %w", err)
		}
		// scrcpy 5.x：bit62=config，bit61=key frame。下游沿用本项目旧内部
		// 格式（bit62=key），因此在这里完成归一化。
		if flags&(1<<62) != 0 {
			// 2026-12-07：csd-0/csd-1 很多编码器给的是 AVCC（4 字节长度 + NAL），
			// 没有 00 00 01 起始码。主服务 video_tcp.go 靠起始码判断 SPS/PPS，
			// 原样拼进去会让「关键帧组」永远被判为不含参数集 → 浏览器每次请求关键帧
			// 都判定不可解码 → 写 capture.restart 重建采集 → 控制通道断开、投屏黑几秒，
			// 表现为「划不动 / 划了没动静」。这里统一转成 Annex-B。
			config = toAnnexB(data)
			waiting = true
			firstFrameDeadline = time.Now().Add(15 * time.Second)
			latestIDR = nil
			continue
		}
		data = toAnnexB(data)
		key := flags&(1<<61) != 0 || containsIDR(data)
		if waiting && !key {
			continue
		}
		flags &= (1 << 61) - 1 // 去掉 5.1 关键帧标志，避免污染下游时间戳
		if key {
			flags |= 1 << 62
			latestIDR = nil
			waiting = false
		}
		packet := make([]byte, 12, 12+len(data)+len(config))
		binary.BigEndian.PutUint64(packet, flags)
		// 5.1 的关键帧可能已带编码参数，避免重复拼入。
		if key && !(containsNAL(data, 7) && containsNAL(data, 8)) {
			packet = append(packet, config...)
		}
		packet = append(packet, data...)
		binary.BigEndian.PutUint32(packet[8:], uint32(len(packet)-12))
		if key {
			latestIDR = packet
		} else {
			latestIDR = nil
		}
		if send(packet) {
			vidBytes.Add(int64(size))
		}
	}
}

func writeVideoPacket(conn net.Conn, packet []byte) bool {
	_ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	n, err := conn.Write(packet)
	return err == nil && n == len(packet)
}

var errAudioUnavailable = errors.New("服务端不支持音频，继续提供视频")

// 第一个媒体连接在探测字节之后带有设备名，后续连接直接发编码 ID。
func readCodecID(r io.Reader, first bool) (string, error) {
	if first {
		var prefix [64]byte
		if _, err := io.ReadFull(r, prefix[:]); err != nil {
			return "", err
		}
	}
	var codec [4]byte
	_, err := io.ReadFull(r, codec[:])
	return string(codec[:]), err
}

func pumpAudio(conn net.Conn) error {
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	br := bufio.NewReaderSize(conn, 16384)
	codec, err := readCodecID(br, !enableVideo)
	if err != nil {
		return fmt.Errorf("读音频头: %w", err)
	}
	if codec == "\x00\x00\x00\x00" {
		return errAudioUnavailable
	}
	codecName := strings.Trim(codec, "\x00")
	if codecName != "opus" && codecName != "aac" {
		return fmt.Errorf("scrcpy 音频编码不可用: %q", codec)
	}
	logf("scrcpy 5.1 音频通道已建立 codec=%q", codecName)
	// 2026-12-07（全量迁移 scrcpy 5.1）：redroid 容器里没有 opus 编码器，
	// scrcpy 只能出 AAC。以前非 Opus 直接丢弃 → 投屏永远没有声音。
	// 现在按 ScrcpyOverWebRTC v0.4.4 的「缺编码器时平滑降级」口径处理：
	// AAC 包补 ADTS 头后转发，由宿主 ffmpeg 转 Opus 写音轨；
	// 转换链路不可用时只是没有声音，视频与控制完全不受影响。
	aacMode := codecName == "aac"
	var aacAOT, aacFreqIdx, aacChanCfg byte
	if aacMode {
		logf("音频编码为 %q（容器无 Opus 编码器）→ 补 ADTS 头转发，由宿主转 Opus", codecName)
	}

	udp, err := net.Dial("udp", udpAddr)
	if err != nil {
		return fmt.Errorf("UDP 目标不可用: %v", err)
	}
	defer udp.Close()

	hdr := make([]byte, 12)
	buf := make([]byte, 2048+2)
	first := true
	for {
		_ = conn.SetReadDeadline(time.Now().Add(8 * time.Second))
		if n, err := io.ReadFull(br, hdr); err != nil {
			// 同上：没播放时 REMOTE_SUBMIX 不出数据，超时属正常，
			// 关连接会让 scrcpy 把整个 Server 一起退出。
			if ne, ok := err.(net.Error); ok && ne.Timeout() && n == 0 {
				continue
			}
			return errors.New("读包头: " + err.Error())
		}
		pts := binary.BigEndian.Uint64(hdr[:8])
		size := int(binary.BigEndian.Uint32(hdr[8:12]))
		if size < 0 || size > 65500 {
			return errors.New("包尺寸异常")
		}
		if size+2 > len(buf) {
			buf = make([]byte, size+2)
		}
		if _, err := io.ReadFull(br, buf[2:2+size]); err != nil {
			return errors.New("读包体: " + err.Error())
		}
		if pts&opusCfgBit != 0 {
			// 配置包：AAC 模式下解析 AudioSpecificConfig，用于构造 ADTS 头。
			// 布局（ISO/IEC 14496-3）：5bit AOT | 4bit freqIdx | 4bit channelConfig
			if aacMode && size >= 2 {
				cfg := buf[2 : 2+size]
				aacAOT = cfg[0] >> 3
				aacFreqIdx = ((cfg[0] & 0x07) << 1) | (cfg[1] >> 7)
				aacChanCfg = (cfg[1] >> 3) & 0x0F
				logf("AAC 配置: aot=%d freqIdx=%d channels=%d", aacAOT, aacFreqIdx, aacChanCfg)
			}
			continue
		}
		if aacMode {
			// 补 7 字节 ADTS 头：ffmpeg 的 aac 解复用器只认 ADTS / ADIF，
			// scrcpy 给的是裸 AAC 帧。
			payload := buf[2 : 2+size]
			frameLen := 7 + len(payload)
			out := make([]byte, 3+frameLen)
			out[0] = 0x02 // 主服务按此区分 Opus / AAC
			binary.BigEndian.PutUint16(out[1:3], uint16(frameLen))
			f := out[3:]
			aot, fq, ch := aacAOT, aacFreqIdx, aacChanCfg
			if aot == 0 {
				aot = 2 // AAC-LC
			}
			if fq == 0 {
				fq = 3 // 48000
			}
			if ch == 0 {
				ch = 1
			}
			f[0] = 0xFF
			f[1] = 0xF1 // MPEG-4 / layer 0 / 无 CRC
			f[2] = ((aot-1)&0x03)<<6 | (fq&0x0F)<<2 | (ch>>2)&0x01
			f[3] = (ch&0x03)<<6 | byte((frameLen>>11)&0x03)
			f[4] = byte((frameLen >> 3) & 0xFF)
			f[5] = byte((frameLen&0x07)<<5) | 0x1F
			f[6] = 0xFC
			copy(f[7:], payload)
			if _, err := udp.Write(out); err != nil {
				continue
			}
		} else {
			binary.BigEndian.PutUint16(buf[:2], uint16(size))
			out := make([]byte, 3+size)
			out[0] = 0x01 // Opus 直通
			binary.BigEndian.PutUint16(out[1:3], uint16(size))
			copy(out[3:], buf[2:2+size])
			if _, err := udp.Write(out); err != nil {
				continue
			}
		}
		audPkts.Add(1)
		if first {
			logf("首个音频包已转发 %d 字节（aac=%v）", size, aacMode)
			first = false
		}
	}
}

func containsIDR(frame []byte) bool {
	return containsNAL(frame, 5)
}

func containsNAL(frame []byte, kind byte) bool {
	for i := 0; i+3 < len(frame); i++ {
		if frame[i] == 0 && frame[i+1] == 0 && frame[i+2] == 1 && frame[i+3]&0x1f == kind {
			return true
		}
	}
	return false
}

// hasAnnexBStartCode 判断数据里是否已有 00 00 01 起始码。
func hasAnnexBStartCode(b []byte) bool {
	for i := 0; i+3 <= len(b); i++ {
		if b[i] == 0 && b[i+1] == 0 && b[i+2] == 1 {
			return true
		}
	}
	return false
}

// toAnnexB 把 AVCC（4 字节大端长度 + NAL，可重复）转成 Annex-B（00 00 00 01 + NAL）。
// 已有起始码或结构解析不了时原样返回，避免把正常流改坏。
func toAnnexB(b []byte) []byte {
	if len(b) == 0 || hasAnnexBStartCode(b) {
		return b
	}
	out := make([]byte, 0, len(b)+16)
	for i := 0; i+4 <= len(b); {
		n := int(binary.BigEndian.Uint32(b[i:]))
		if n <= 0 || i+4+n > len(b) {
			return b
		}
		out = append(out, 0, 0, 0, 1)
		out = append(out, b[i+4:i+4+n]...)
		i += 4 + n
	}
	if len(out) == 0 {
		return b
	}
	return out
}
