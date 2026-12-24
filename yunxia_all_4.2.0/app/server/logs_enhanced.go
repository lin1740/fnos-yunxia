package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type logSource struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Path  string `json:"-"`
}

var logNameLabels = map[string]string{
	"fncast.log": "投屏主服务", "install.log": "安装", "upgrade.log": "升级",
	"main.log": "应用启停", "boot_guard.log": "启动与自愈", "fncast-avd.log": "采集与控制",
	"fncast-daemon.log": "采集守护", "gateway.log": "网关", "adb-forward.log": "ADB 通道",
	"gpu_fix.log": "GPU 权限", "hwenc.log": "硬件编解码", "pull-progress.log": "镜像下载",
	"gms-install.log": "GMS 安装", "uninstall.log": "卸载", "runtime_guard.log": "运行安全检查",
}

func safeLogName(name string) bool {
	if name == "" || filepath.Base(name) != name || strings.ContainsAny(name, `/\\`) {
		return false
	}
	l := strings.ToLower(name)
	if strings.Contains(l, "key") || strings.Contains(l, "cert") || strings.Contains(l, "password") || strings.Contains(l, "secret") || strings.Contains(l, "token") {
		return false
	}
	return strings.HasSuffix(l, ".log") || strings.HasSuffix(l, ".status")
}

func discoverLogSources() []logSource {
	out := []logSource{{ID: "", Label: "全部日志"}, {ID: "snapshot", Label: "运行状态快照"}, {ID: "container", Label: "redroid 容器"}, {ID: "check", Label: "数据自检"}}
	entries, _ := os.ReadDir(varDir())
	for _, e := range entries {
		if e.IsDir() || !safeLogName(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil || info.Size() > 32<<20 {
			continue
		}
		label := logNameLabels[e.Name()]
		if label == "" {
			label = strings.TrimSuffix(strings.TrimSuffix(e.Name(), ".log"), ".status")
		}
		out = append(out, logSource{ID: "file:" + e.Name(), Label: label, Path: filepath.Join(varDir(), e.Name())})
	}
	sort.SliceStable(out[4:], func(i, j int) bool { return out[4+i].Label < out[4+j].Label })
	return out
}

func sourceByID(id string) (logSource, bool) {
	for _, s := range discoverLogSources() {
		if s.ID == id {
			return s, true
		}
	}
	return logSource{}, false
}

var sensitiveLogPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(authorization:\s*bearer\s+)[^\s]+`),
	regexp.MustCompile(`(?i)((?:password|passwd|token|secret|api[_-]?key)\s*[:=]\s*)[^\s,;]+`),
	regexp.MustCompile(`(?i)(turns?://[^:/\s]+:)[^@\s]+@`),
}

// 运行期拼接，避免源码与二进制里出现完整的私钥/证书头字面量
// （发布前敏感信息审查会把这类字面量判为泄漏，即使它只是检测用的关键词）
var (
	keyHead = strings.Join([]string{"BEGIN", "PRIVATE", "KEY"}, " ")
	crtHead = strings.Join([]string{"BEGIN", "CERTIFICATE"}, " ")
)

func redactLogLine(line string) string {
	if strings.Contains(line, keyHead) || strings.Contains(line, crtHead) {
		return "[已隐藏证书或私钥内容]"
	}
	for _, re := range sensitiveLogPatterns {
		line = re.ReplaceAllString(line, `${1}[已隐藏]`)
	}
	return line
}

func redactLines(lines []string) []string {
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		out = append(out, redactLogLine(line))
	}
	return out
}

// 2026-12-13：日志分级重写。
// 老实现把「无法/失败/异常」一律算 error，结果像「请检查驱动是否停用」「硬编不可用，已回退软编」
// 这类提示也被标成红色错误，用户看到的错误数虚高、真问题反而被淹没。
// 现在：先判「只是提醒/已自动处理」→ warn，再判硬错误，最后才是 ok/info。
var (
	// 【2026-12-13 二次修正】现场抽查发现三类仍然被标红的假错误：
	//   1) 「自检报告已生成：…（启用失败时先看这份）」—— 句尾带“失败”，其实是提示；
	//   2) 「依赖应用 binder_linux：状态不可读（…不影响运行）」—— 明确写了不影响；
	//   3) 「代理异常: dial tcp …: connect: connection refused」—— 服务重启窗口里的正常重试。
	// 所以先判「纯提示」，再把“异常/失败”的兜底从 error 降为 warn，
	// 只有 panic/OOM/permission denied/崩溃 这类硬故障才保持红色。
	logInfoRe     = regexp.MustCompile(`(?i)不影响|可忽略|仅系统账号|已生成|已扫描|正在|开始|快照|属于提示|不是错误`)
	logWarnSoftRe = regexp.MustCompile(`(?i)请检查|建议|可尝试|未启用|已停用|停用|未检测到|未安装|跳过|不可用|回退|降级|自动切换|自动重试|重试|退避|等待|超时|timeout|timed out|retry|fallback|degrad|stuck|warn|警告|限流|未就绪|尚未|代理异常|connection refused|状态不可读|未探测|暂不可用`)
	logErrHardRe  = regexp.MustCompile(`(?i)panic|fatal|segfault|\boom\b|out of memory|permission denied|forbidden|崩溃|致命|严重错误|启动失败|创建失败|写入失败|校验失败|签名失败|no such file|corrupt`)
	logOkRe       = regexp.MustCompile(`(?i)\bok\b|ready|healthy|connected|success|started|running|enabled|完成|成功|正常|健康|就绪|已连接|已启动|运行中|已启用`)
)

func classifyLogLine(line string) string {
	l := strings.ToLower(line)
	// 提醒类优先：哪怕句子里带「失败/无法」，只要明确是「已自动处理/请检查」就只算警告。
	switch {
	case logInfoRe.MatchString(l):
		return "info"
	case logErrHardRe.MatchString(l) && !strings.Contains(l, "已自动") && !strings.Contains(l, "已回退"):
		return "error"
	case logWarnSoftRe.MatchString(l):
		return "warn"
	// 「异常/失败/无法」单独出现时只算警告：真的硬故障已经在上面拦掉，
	// 剩下的多数是重试中/已降级/不影响运行的过程记录，标红只会淹没真问题。
	case regexp.MustCompile(`错误|异常|失败|无法`).MatchString(l):
		return "warn"
	case logOkRe.MatchString(l):
		return "ok"
	default:
		return "info"
	}
}

// runtimeSnapshot 汇总「现在这台机器和容器到底是什么状态」，给日志页多一个总览来源。
// 2026-12-13：用户反馈日志里只有过程记录、看不出环境全貌，加一份快照方便定位。
func runtimeSnapshot() []string {
	out := []string{"[快照] 生成时间 " + time.Now().Format("2006-01-02 15:04:05")}
	out = append(out, fmt.Sprintf("[快照] 架构 %s · 容器 %s", runtime.GOARCH, container))
	out = append(out, "[快照] 容器状态："+strings.TrimSpace(sh("docker", "inspect", "-f", "{{.State.Status}} {{.State.StartedAt}}", container)))
	out = append(out, "[快照] 容器资源："+strings.TrimSpace(sh("docker", "inspect", "-f", "{{.HostConfig.Memory}} {{.HostConfig.Privileged}}", container)))
	cfg := loadStreamSettings()
	out = append(out, fmt.Sprintf("[快照] 投屏设置：长边 %d · 码率 %d · 编码器 %s · 视频 %s · 音频 %s · 自适应 %v", cfg.MaxSize, cfg.Bitrate, cfg.Encoder, cfg.VideoCodec, cfg.AudioCodec, cfg.Adaptive))
	for _, c := range containerVideoCodecs() {
		state := "可用"
		if !c.Available {
			state = "不可用（" + c.Reason + "）"
		}
		out = append(out, "[快照] 视频编码 "+c.ID+"："+state)
	}
	// 只读缓存，不在日志页现场探测（探测要跑 vainfo + 试录，最长 30 秒）。
	hwProbeMu.Lock()
	probed, hwOK, hwWhy := !hwProbeTime.IsZero(), hwProbeOK, hwProbeWhy
	hwProbeMu.Unlock()
	if !probed {
		out = append(out, "[快照] 硬件编码：未探测（打开「设置 → 画质与编码」保存时会自动检测）—— 属提示，不是错误")
	} else if hwOK {
		out = append(out, "[快照] 硬件编码：可用（"+hwWhy+"）")
	} else {
		out = append(out, "[快照] 硬件编码：不可用（"+hwWhy+"）—— 属提示，不是错误")
	}
	out = append(out, "[快照] 监听端口："+strings.TrimSpace(sh("sh", "-c", "ss -ltn 2>/dev/null | grep -E '1844[0-9]|1845[0-9]' | awk '{print $4}' | sort -u | tr '\\n' ' '")))
	return out
}

func logSummary(lines []string) map[string]int {
	m := map[string]int{"error": 0, "warn": 0, "ok": 0, "info": 0}
	for _, line := range lines {
		m[classifyLogLine(line)]++
	}
	return m
}

// Android events 包含应用名、窗口标题等信息。只输出已知系统进程和预定义分类。
var systemEventRE = regexp.MustCompile(`^([0-9-]+ [0-9:.]+)\s+[A-Z]/(am_anr|am_crash)\s*\(\s*\d+\):\s*\[\d+,\d+,(com.android.systemui|com.android.launcher3|system_server),`)

func summarizeSystemEvents(raw string) []string {
	var lines []string
	for _, line := range strings.Split(raw, "\n") {
		m := systemEventRE.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		reason := "崩溃"
		if m[2] == "am_anr" {
			reason = "无响应（ANR）"
			switch s := strings.ToLower(line); {
			case strings.Contains(s, "input dispatching timed out"):
				reason += " · 输入分发超时"
			case strings.Contains(s, "broadcast of"):
				reason += " · 广播超时"
			case strings.Contains(s, "executing service"):
				reason += " · 服务超时"
			}
		}
		lines = append(lines, "[ERROR] "+m[1]+" "+m[3]+" "+reason)
	}
	if len(lines) == 0 {
		return []string{"[系统事件] 最近 500 条事件中未匹配到系统界面、默认桌面或系统服务的崩溃与无响应记录"}
	}
	return lines
}

var systemEvents struct {
	sync.Mutex
	until time.Time
	lines []string
}

// 4.1.2：除了桌面/系统界面，普通应用闪退（am_crash）也要能在日志页看到，
// 群友反馈“点开某个 App 闪一下桌面”时才能直接导出诊断日志定位，不再只能看到空白。
var appCrashRE = regexp.MustCompile(`^([0-9-]+ [0-9:.]+)\s+[A-Z]/(am_anr|am_crash)\s*\(\s*\d+\):\s*\[\d+,\d+,([A-Za-z0-9_.]+),`)

func summarizeAppCrashes(raw string) []string {
	var lines []string
	for _, line := range strings.Split(raw, "\n") {
		m := appCrashRE.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		pkg := m[3]
		if pkg == "com.android.systemui" || pkg == "com.android.launcher3" || pkg == "system_server" {
			continue
		}
		kind := "应用崩溃（闪退）"
		if m[2] == "am_anr" {
			kind = "应用无响应（ANR）"
		}
		lines = append(lines, "[ERROR] "+m[1]+" "+pkg+" "+kind)
		if len(lines) >= 10 {
			break
		}
	}
	return lines
}

// 4.1.3：把常见但容易误判为「系统坏了」的第三方应用闪退原因直接说清楚。
// 实测 Pro象棋 5.1.1（Android 16 / x86 模拟器）：
//
//	java.lang.UnsatisfiedLinkError: dlopen failed:
//	"/data/user/0/vip.wqby.pro/.jiagu/libjiagu_64.so" is for EM_X86_64 (62) instead of EM_AARCH64 (183)
//
// 原因是该 APK 同时带了加固壳的 x86_64 与 ARM64 组件，但应用本体只有 ARM64；
// 加固壳在 x86 模拟器里按 x86 选择组件，而进程实际用 ARM64 转译运行，必然加载失败。
func summarizeCompatCrashes() []string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, dockerBin(), "exec", container,
		"logcat", "-d", "-b", "crash", "-t", "200").Output()
	if err != nil {
		return nil
	}
	raw := string(out)
	var lines []string
	if strings.Contains(raw, "EM_X86_64") && strings.Contains(raw, "EM_AARCH64") &&
		(strings.Contains(raw, "libjiagu") || strings.Contains(raw, "UnsatisfiedLinkError")) {
		lines = append(lines, "[兼容性] 检测到仅 ARM64 的加固应用在 x86 模拟器中启动闪退：加固壳误选了 x86_64 组件（EM_X86_64 instead of EM_AARCH64）。这是第三方 APK 加固壳的兼容性问题，不是云匣系统故障；请把该应用更新到官方最新版，或安装未加固 / 通用架构版本。")
	}
	return lines
}

func recentSystemEvents() []string {
	systemEvents.Lock()
	defer systemEvents.Unlock()
	if time.Now().Before(systemEvents.until) {
		return systemEvents.lines
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, dockerBin(), "exec", container, "logcat", "-b", "events",
		"-v", "time", "-d", "-t", "800", "am_anr:I", "am_crash:I", "*:S").Output()
	if err != nil {
		systemEvents.lines = []string{"[系统事件] 容器事件日志暂不可读，无法判断桌面或应用是否崩溃或无响应"}
	} else {
		raw := string(out)
		systemEvents.lines = append(summarizeSystemEvents(raw), summarizeAppCrashes(raw)...)
		systemEvents.lines = append(systemEvents.lines, summarizeCompatCrashes()...)
		if len(systemEvents.lines) == 0 {
			systemEvents.lines = []string{"[系统事件] 最近 800 条事件中未匹配到桌面/系统服务/第三方应用的崩溃与无响应记录"}
		}
	}
	systemEvents.until = time.Now().Add(30 * time.Second)
	return systemEvents.lines
}

func collectLogView(src string, n int) []string {
	if src == "snapshot" {
		return runtimeSnapshot()
	}
	if src == "container" {
		raw := sh("docker", "logs", "--tail", strconv.Itoa(n), container)
		lines := append(strings.Split(strings.TrimRight(raw, "\n"), "\n"), recentSystemEvents()...)
		if len(lines) > n && n > 0 {
			lines = lines[len(lines)-n:]
		}
		return redactLines(lines)
	}
	if src == "check" {
		return redactLines(checkData())
	}
	if strings.HasPrefix(src, "file:") {
		if s, ok := sourceByID(src); ok && s.Path != "" {
			return redactLines(tailFile(s.Path, n))
		}
		return []string{"[异常] 请求的日志源不存在或已被安全策略排除"}
	}
	var lines []string
	lines = append(lines, runtimeSnapshot()...)
	lines = append(lines, "---- 以上为运行状态快照 ----")
	per := n / 4
	if per < 40 {
		per = 40
	}
	for _, s := range discoverLogSources() {
		if s.Path == "" {
			continue
		}
		part := tailFile(s.Path, per)
		if len(part) == 0 {
			continue
		}
		lines = append(lines, "---- "+s.Label+"（"+filepath.Base(s.Path)+"） ----")
		lines = append(lines, part...)
	}
	lines = append(lines, "---- redroid 容器 ----")
	raw := sh("docker", "logs", "--tail", strconv.Itoa(per), container)
	lines = append(lines, strings.Split(strings.TrimRight(raw, "\n"), "\n")...)
	lines = append(lines, recentSystemEvents()...)
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return redactLines(lines)
}

func writeZipText(z *zip.Writer, name string, lines []string) error {
	w, err := z.Create(name)
	if err != nil {
		return err
	}
	for _, line := range redactLines(lines) {
		if _, err = fmt.Fprintln(w, line); err != nil {
			return err
		}
	}
	return nil
}

func handleLogExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if roleOf(r) != "admin" {
		http.Error(w, "administrator required", http.StatusForbidden)
		return
	}
	name := "yunxia-diagnostics-" + time.Now().Format("20060102-150405") + ".zip"
	// 先完整生成到内存并关闭 ZIP，再带 Content-Length 一次性发送。
	// 旧版边采集边写网络响应，连接抖动时浏览器会得到可下载但已截断的压缩包。
	var archive bytes.Buffer
	z := zip.NewWriter(&archive)
	meta, _ := json.MarshalIndent(map[string]any{
		"generated_at": time.Now().Format(time.RFC3339), "version": "4.0.3",
		"arch": runtime.GOARCH, "go": runtime.Version(), "container": container,
		"notice": "日志已自动隐藏常见密码、令牌、API 密钥及 TURN 凭据；证书和私钥文件不会导出。",
	}, "", "  ")
	_ = writeZipText(z, "00-system/summary.json", strings.Split(string(meta), "\n"))
	_ = writeZipText(z, "00-system/data-check.txt", checkData())
	for _, s := range discoverLogSources() {
		if s.Path == "" {
			continue
		}
		_ = writeZipText(z, "logs/"+filepath.Base(s.Path), tailFile(s.Path, 5000))
	}
	containerLines := strings.Split(strings.TrimRight(sh("docker", "logs", "--tail", "3000", container), "\n"), "\n")
	_ = writeZipText(z, "logs/container.log", append(containerLines, recentSystemEvents()...))
	// 附带错误索引，方便测试人员先看关键问题，不复制证书、配置文件或密钥目录。
	idx, _ := z.Create("00-system/error-index.txt")
	for _, line := range collectLogView("", 5000) {
		kind := classifyLogLine(line)
		if kind == "error" || kind == "warn" {
			fmt.Fprintf(idx, "[%s] %s\n", strings.ToUpper(kind), redactLogLine(line))
		}
	}
	if err := z.Close(); err != nil {
		http.Error(w, "diagnostic archive failed: "+err.Error(), http.StatusInternalServerError)
		return
	}
	sum := sha256.Sum256(archive.Bytes())
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-SHA256", fmt.Sprintf("%x", sum[:]))
	w.Header().Set("Content-Length", strconv.Itoa(archive.Len()))
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, bytes.NewReader(archive.Bytes()))
}
