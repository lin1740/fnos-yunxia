package main

// 控制通道：WebRTC DataChannel 收到 JSON 指令 → 容器内常驻注入进程
//
// 为什么常驻：`docker exec ... input ...` 每次都要走 dockerd API + 起 Java 进程，
// 单次 100ms 以上，手指拖动时根本跟不上（表现就是"松手才动一下"）。
// 改成一次 docker exec -i 拉起常驻锚点，之后每条指令只写了一行文本，
// 容器内 shell 直接调 input，单条指令降到几十毫秒。
//
// 安全：只接受白名单类型；坐标在宿主侧限幅成整数；容器内用 read 分词，
//       指令内容全部是自己拼的数字，不经过 shell 求值，杜绝注入。

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type inputCmd struct {
	epoch     uint64  // 只在本服务排队使用，切设备后丢弃旧输入
	Type      string  `json:"type"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	X1        float64 `json:"x1"`
	Y1        float64 `json:"y1"`
	X2        float64 `json:"x2"`
	Y2        float64 `json:"y2"`
	MS        int     `json:"ms"`
	Text      string  `json:"text"`
	Key       int     `json:"key"`
	PointerID int64   `json:"pointer_id"`
	Action    string  `json:"action"`
}

var allowKeys = map[int]bool{
	3: true, 4: true, 24: true, 25: true, 66: true, 67: true, 82: true,
	19: true, 20: true, 21: true, 22: true, 62: true,
}

var badChars = "\"'\\`;$|&<>"

// 容器内常驻锚点：从 stdin 逐行读指令，直接调 input。
// read 按空白分词，变量只会是数字，不用 eval。
const inputDaemon = `while read op a b c d e; do ` +
	`case "$op" in ` +
	`d) input motionevent DOWN "$a" "$b" ;; ` +
	`m) input motionevent MOVE "$a" "$b" ;; ` +
	`u) input motionevent UP "$a" "$b" ;; ` +
	`t) input tap "$a" "$b" ;; ` +
	`s) input swipe "$a" "$b" "$c" "$d" "$e" ;; ` +
	`k) input keyevent "$a" ;; ` +
	`x) input text "$a" ;; ` +
	`esac; done`

type injector struct {
	mu    sync.Mutex
	stdin io.WriteCloser
	cmd   *exec.Cmd
	dead  bool
}

var inj = &injector{}

func (j *injector) startLocked() error {
	if j.stdin != nil && !j.dead {
		return nil
	}
	var cmd *exec.Cmd
	if serial, ok := activeADBSerial(); ok {
		cmd = adbCmd("-s", serial, "shell", inputDaemon)
	} else {
		cmd = exec.Command(dockerBin(), "exec", "-i", "-u", "2000:2000", container, "sh", "-c", inputDaemon)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	j.cmd = cmd
	j.stdin = stdin
	j.dead = false
	log.Printf("输入注入通道已建立 pid=%d", cmd.Process.Pid)
	go func() {
		_ = cmd.Wait()
		j.mu.Lock()
		if j.cmd == cmd {
			j.dead = true
			j.stdin = nil
		}
		j.mu.Unlock()
		log.Printf("输入注入通道断开，下条指令自动重连")
	}()
	return nil
}

func (j *injector) reset() {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.stdin != nil {
		_ = j.stdin.Close()
	}
	if j.cmd != nil && j.cmd.Process != nil {
		_ = j.cmd.Process.Kill()
	}
	j.stdin, j.cmd, j.dead = nil, nil, true
}

// send 写一行指令；失败时标记为断线，下次自动重建
func (j *injector) send(line string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if err := j.startLocked(); err != nil {
		log.Printf("输入通道建立失败: %v", err)
		return
	}
	if _, err := io.WriteString(j.stdin, line+"\n"); err != nil {
		log.Printf("输入写失败: %v", err)
		j.dead = true
		j.stdin = nil
	}
}

func dim(env, def string) int {
	v := env
	if v == "" {
		v = def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		n = 1080
	}
	return n
}

func norm(v float64, hi int) int {
	if v < 0 {
		v = 0
	}
	if v > 0.999999 {
		v = 0.999999
	}
	n := int(v * float64(hi))
	if n >= hi {
		n = hi - 1
	}
	if n < 0 {
		n = 0
	}
	return n
}

// doInput 处理一条控制指令
// restartCapture 重启采集。
// 关键：只 Kill 宿主的 docker exec 不会连带杀掉容器内的 screenrecord，
// 它会变孤儿继续独占屏幕，越积越多、帧率越来越低。必须进容器 pkill。
func restartCapture(reason string) {
	lastRestart.Store(time.Now().Unix())
	log.Printf("重启采集：%s", reason)
	pipeProcs.Range(func(_, v any) bool {
		if pr, ok := v.(*os.Process); ok && pr != nil {
			_ = pr.Kill()
		}
		return true
	})
	// 不清理局域网设备上用户自己的录屏，只回收应用容器中的采集器。
	if !remoteTarget.Load() {
		_ = targetStreamCommandFor(localTarget, "sh", "-c", "pkill -9 -f '[s]creenrecord --output-format=h264'").Run()
	}
}

// captureWatchdog 盯着出帧速率。
// redroid 的 screenrecord 跑久了 virtual display 会半死：画面在变，但只零星出一两帧
// （实测 screenrecord 进程 CPU 0%）。重新拉起后需要约 4 秒预热才回到 40fps+，
// 所以判定必须给足窗口，否则会在预热期反复重启、永远起不来。
func captureWatchdog() {
	// 2026-11-28 停用“低帧率自动重启采集”。
	// 根因：frameCount 只统计 screenrecord 路径；scrcpy 接管后恒为 0，
	// 于是每 10 秒强杀一次采集 → 解码器只拿到半截流（大块花屏）、
	// 容器内 app_process 变孤儿互抢编码器（fps 掉到个位数）、
	// ARM 上反复重启触发 MediaCodec 泄漏 → scrcpy Aborted → 黑屏。
	// scrcpy 静止不出帧是编码器正常行为；真卡死由 avd 的
	// “scrcpy 进程消失 / 视频通道断开”判定兜底。
	for {
		time.Sleep(30 * time.Second)
	}
}

// 控制通道客户端：优先走 scrcpy 原生注入（<1ms/条），
// 失败才退回 docker exec 的 input 注入（35ms/条，会把 CPU 拖满）。
//
// 为什么必须换：实测拖动 30 条/秒时，input 注入要占满一个核，编码器被挤到 16~19fps，
// 手指跟手延迟 200ms 以上；换成 scrcpy control socket 后 60 条指令只花 0.4ms。
var ctrlCli struct {
	mu       sync.Mutex
	conn     net.Conn
	nextTry  time.Time
	lastWarn time.Time
}

// 只探测本地桥接通道，不发送触点。探测失败后可以安全地把整段手势交给兜底通道。
func touchBridgeReady(c net.Conn) bool {
	_ = c.SetDeadline(time.Now().Add(120 * time.Millisecond))
	defer c.SetDeadline(time.Time{})
	if _, err := io.WriteString(c, "touch-ready\n"); err != nil {
		return false
	}
	var ack [1]byte
	_, err := io.ReadFull(c, ack[:])
	return err == nil && ack[0] == '1'
}

func ctrlSend(line string) bool {
	if remoteTarget.Load() {
		return false
	}
	ctrlCli.mu.Lock()
	defer ctrlCli.mu.Unlock()
	if ctrlCli.conn == nil {
		if time.Now().Before(ctrlCli.nextTry) {
			return false
		}
		// 该调用位于输入串行队列上，不能因控制端尚未就绪把首个点击卡住近 1 秒。
		// 本机回环正常连接通常在 1ms 内完成，80ms 足够区分未监听/未就绪并立即回退。
		c, err := net.DialTimeout("tcp", "127.0.0.1:18448", 80*time.Millisecond)
		if err != nil {
			// 2026-12-11：原来失败后锁 15 秒。每次采集重建（改设置、纠正分辨率、
			// 首帧恢复）都会让控制端断开重连，15 秒锁定期意味着这段时间里每一次
			// 触摸都退化到 docker exec input（AOSP 13 上单条 1.2~1.4 秒），
			// 用户体感就是「屏幕反应特别慢」。缩到 2 秒，够避免空转又不让降级拖太久。
			ctrlCli.nextTry = time.Now().Add(2 * time.Second)
			if time.Since(ctrlCli.lastWarn) > time.Minute {
				ctrlCli.lastWarn = time.Now()
				log.Printf("控制通道未就绪（%v）：触摸改走兜底注入，单条延迟约 1 秒级", err)
			}
			return false
		}
		_ = c.SetReadDeadline(time.Now().Add(180 * time.Millisecond))
		state, readErr := bufio.NewReader(c).ReadString('\n')
		_ = c.SetReadDeadline(time.Time{})
		if readErr != nil || strings.TrimSpace(state) != "READY" {
			_ = c.Close()
			ctrlCli.nextTry = time.Now().Add(2 * time.Second)
			return false
		}
		ctrlCli.conn = c
	}
	if strings.HasPrefix(line, "p d ") || strings.HasPrefix(line, "d ") || strings.HasPrefix(line, "t ") || strings.HasPrefix(line, "s ") {
		if !touchBridgeReady(ctrlCli.conn) {
			ctrlCli.conn.Close()
			ctrlCli.conn = nil
			ctrlCli.nextTry = time.Now().Add(300 * time.Millisecond)
			return false
		}
	}
	_ = ctrlCli.conn.SetWriteDeadline(time.Now().Add(200 * time.Millisecond))
	if _, err := io.WriteString(ctrlCli.conn, line+"\n"); err != nil {
		ctrlCli.conn.Close()
		ctrlCli.conn = nil
		ctrlCli.nextTry = time.Now().Add(300 * time.Millisecond)
		return false
	}
	return true
}

func readDeviceClipboard() (string, error) {
	c, err := net.DialTimeout("tcp", "127.0.0.1:18448", 200*time.Millisecond)
	if err != nil {
		return "", err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(700 * time.Millisecond))
	br := bufio.NewReader(c)
	state, err := br.ReadString('\n')
	if err != nil || strings.TrimSpace(state) != "READY" {
		return "", fmt.Errorf("控制通道未就绪")
	}
	if _, err = io.WriteString(c, "g\n"); err != nil {
		return "", err
	}
	line, err := br.ReadString('\n')
	if err != nil || !strings.HasPrefix(line, "CLIPBOARD ") {
		return "", fmt.Errorf("读取剪贴板失败")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(strings.TrimPrefix(line, "CLIPBOARD ")))
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// ctrl 值 0~10000 归一化
func norm10(v float64) int { return norm(v, 10000) }

// pendGesture 记录「低延迟通道不可用」期间的按下起点。
// 为什么要有它：AOSP 13 的 redroid 上 `input` 单条命令实测 1.2~1.4 秒
// （app_process 每次都要冷启一遍）。一次拖动如果按 down/move×N/up 逐条下发，
// 一小段滑动就会排队到好几秒，表现为「滑不动」，并且 input 进程把 CPU 吃满、
// 编码器只挤出 1~2 帧。scrcpy 控制通道没起来时，这里把整段手势压成
// 一条 `input swipe`（或一次 tap），一条命令 1.3 秒完成整段拖动。
var pendGesture struct {
	epoch  uint64
	active bool
	px, py int // 像素坐标（input swipe 用）
	nx, ny int // 0~10000 归一化（scrcpy 控制协议用）
	t      time.Time
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// 仅输入队列中的兜底手势使用。Android input 需要目标逻辑屏幕尺寸，
// 不能套用本机默认分辨率或降采样后的投屏尺寸。
var fallbackScreen struct {
	epoch uint64
	until time.Time
	w, h  int
}

func fallbackDimensions(epoch uint64, w, h int) (int, int) {
	if fallbackScreen.epoch == epoch && time.Now().Before(fallbackScreen.until) {
		return fallbackScreen.w, fallbackScreen.h
	}
	ctx, cancel := context.WithTimeout(context.Background(), 700*time.Millisecond)
	defer cancel()
	if x, y := groupDimensions(ctx, activeTarget()); x > 0 && y > 0 {
		w, h = x, y
	}
	fallbackScreen.epoch, fallbackScreen.until = epoch, time.Now().Add(3*time.Second)
	fallbackScreen.w, fallbackScreen.h = w, h
	return w, h
}

func doInput(c inputCmd) {
	lastInput.Store(time.Now().Unix())
	sw, sh := devSize()
	w, h := dim(sw, "1080"), dim(sh, "1920")
	switch c.Type {
	case "down":
		pendGesture.active = false
		pendGesture.epoch = sourceEpoch.Load()
		if !ctrlSend(fmt.Sprintf("d %d %d", norm10(c.X), norm10(c.Y))) {
			pendGesture.active = true
			pendGesture.px, pendGesture.py = norm(c.X, w), norm(c.Y, h)
			pendGesture.nx, pendGesture.ny = norm10(c.X), norm10(c.Y)
			pendGesture.t = time.Now()
		}
	case "move":
		// 手势已进入整段合并模式时，中间的 move 一律不发：
		// 每多发一条就是白白多花 1.3 秒，终点在 up 里一次性交给 swipe。
		if pendGesture.active {
			if pendGesture.epoch != sourceEpoch.Load() {
				pendGesture.active = false
				return
			}
			return
		}
		if !ctrlSend(fmt.Sprintf("m %d %d", norm10(c.X), norm10(c.Y))) {
			injMove(fmt.Sprintf("m %d %d", norm(c.X, w), norm(c.Y, h)))
		}
	case "up":
		if pendGesture.active {
			pendGesture.active = false
			if pendGesture.epoch != sourceEpoch.Load() {
				return
			}
			x2, y2 := norm(c.X, w), norm(c.Y, h)
			nx2, ny2 := norm10(c.X), norm10(c.Y)
			ms := int(time.Since(pendGesture.t).Milliseconds())
			if ms < 30 {
				ms = 30
			}
			if ms > 1200 {
				ms = 1200
			}
			dist := abs(x2-pendGesture.px) + abs(y2-pendGesture.py)
			tap := dist < 12 && ms < 400
			if tap && ctrlSend(fmt.Sprintf("t %d %d", nx2, ny2)) ||
				!tap && ctrlSend(fmt.Sprintf("s %d %d %d %d %d", pendGesture.nx, pendGesture.ny, nx2, ny2, ms)) {
				return
			}
			w, h = fallbackDimensions(pendGesture.epoch, w, h)
			if pendGesture.epoch != sourceEpoch.Load() {
				return
			}
			x2, y2 = norm(c.X, w), norm(c.Y, h)
			if tap {
				inj.send(fmt.Sprintf("t %d %d", x2, y2))
			} else {
				inj.send(fmt.Sprintf("s %d %d %d %d %d", pendGesture.nx*w/10000, pendGesture.ny*h/10000, x2, y2, ms))
			}
			return
		}
		if !ctrlSend(fmt.Sprintf("u %d %d", norm10(c.X), norm10(c.Y))) {
			inj.send(fmt.Sprintf("u %d %d", norm(c.X, w), norm(c.Y, h)))
		}
	case "tap":
		if !ctrlSend(fmt.Sprintf("t %d %d", norm10(c.X), norm10(c.Y))) {
			inj.send(fmt.Sprintf("t %d %d", norm(c.X, w), norm(c.Y, h)))
		}
	case "swipe":
		ms := c.MS
		if ms < 30 {
			ms = 30
		}
		if ms > 2000 {
			ms = 2000
		}
		if !ctrlSend(fmt.Sprintf("s %d %d %d %d %d",
			norm10(c.X1), norm10(c.Y1), norm10(c.X2), norm10(c.Y2), ms)) {
			inj.send(fmt.Sprintf("s %d %d %d %d %d",
				norm(c.X1, w), norm(c.Y1, h), norm(c.X2, w), norm(c.Y2, h), ms))
		}
	case "text":
		if len(c.Text) == 0 || len(c.Text) > 80 {
			return
		}
		for _, ch := range c.Text {
			if ch < 0x20 || ch > 0x7e || strings.ContainsRune(badChars, ch) {
				return
			}
		}
		if !ctrlSend("x " + c.Text) {
			inj.send("x " + c.Text)
		}
	case "clipboard":
		if len(c.Text) == 0 || len(c.Text) > 256*1024 {
			return
		}
		// scrcpy 的 SET_CLIPBOARD 支持完整 UTF-8；base64 仅用于本机文本协议安全传输。
		ctrlSend("c " + base64.StdEncoding.EncodeToString([]byte(c.Text)))
	case "pointer":
		if c.PointerID < 0 || c.PointerID > 31 {
			return
		}
		a := map[string]string{"down": "d", "move": "m", "up": "u"}[c.Action]
		if a == "" {
			return
		}
		// 主指整段降级，只在松开时发一条 tap/swipe，避免在低速设备上
		// 为每次 move 启动一个 input 进程。已降级的手势不能中途换通道。
		if c.PointerID == 0 && c.Action == "down" {
			pendGesture.active = false
		}
		if c.PointerID != 0 || !pendGesture.active {
			if ctrlSend(fmt.Sprintf("p %s %d %d %d", a, c.PointerID, norm10(c.X), norm10(c.Y))) {
				return
			}
		}
		if c.PointerID == 0 {
			if c.Action == "down" {
				pendGesture.active = true
				pendGesture.epoch = sourceEpoch.Load()
				pendGesture.px, pendGesture.py = norm(c.X, w), norm(c.Y, h)
				pendGesture.nx, pendGesture.ny = norm10(c.X), norm10(c.Y)
				pendGesture.t = time.Now()
			} else if c.Action == "up" && pendGesture.active {
				c.Type = "up"
				doInput(c)
			}
		}
	case "key":
		if allowKeys[c.Key] {
			if !ctrlSend(fmt.Sprintf("k %d", c.Key)) {
				inj.send(fmt.Sprintf("k %d", c.Key))
			}
		}
	}
}

func handleControl(data []byte) {
	var c inputCmd
	if err := json.Unmarshal(data, &c); err != nil {
		return
	}
	if c.Type == "pointer" && (c.PointerID < 0 || c.PointerID > 31) {
		return
	}
	c.epoch = sourceEpoch.Load()
	inputMu.Lock()
	defer inputMu.Unlock()
	if !queueInput(&inputQueue, c) {
		if evtDropped.Add(1)%50 == 1 {
			log.Printf("输入事件队列拥塞，已丢弃 %d 条（type=%s）", evtDropped.Load(), c.Type)
		}
		return
	}
	select {
	case inputWake <- struct{}{}:
	default:
	}
}

// evtDropped 统计因队列拥塞被丢弃的事件条数（只用于日志，不影响正常路径）。
var evtDropped atomic.Int64

// handleHTTPControl 是飞牛统一网关下的控制回退路径。
// WebRTC/DataChannel 在远程审核网络中可能不可达，但同源 HTTP 一定能经过应用网关。
// viewer 仍然只读；请求体限长并复用同一套白名单解析与队列。
func handleHTTPControl(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if roleOf(r) != "admin" && roleOf(r) != "controller" {
		http.Error(w, "administrator required", http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 384*1024)
	b, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "invalid control request", http.StatusBadRequest)
		return
	}
	handleControl(b)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Write([]byte(`{"ok":true}`))
}

func handleClipboard(w http.ResponseWriter, r *http.Request) {
	if roleOf(r) != "admin" && roleOf(r) != "controller" {
		http.Error(w, "administrator required", http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodGet {
		text, err := readDeviceClipboard()
		if err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"ok": true, "text": text})
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 384*1024)
	var in struct {
		Text string `json:"text"`
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil || len(in.Text) > 256*1024 {
		http.Error(w, "invalid clipboard", 400)
		return
	}
	doInput(inputCmd{Type: "clipboard", Text: in.Text})
	json.NewEncoder(w).Encode(map[string]any{"ok": true})
}

// 按到达顺序消费手势，合并只允许发生在相邻的移动事件中。
// 独立的事件、移动两条队列会把最新 move 提前到对应 down 之前。
var (
	inputMu    sync.Mutex
	inputQueue []inputCmd
	inputWake  = make(chan struct{}, 1)
)

func queueInput(queue *[]inputCmd, c inputCmd) bool {
	q := *queue
	if isMoveCmd(c) {
		for i := len(q) - 1; i >= 0 && isMoveCmd(q[i]); i-- {
			if moveSlotKey(q[i]) == moveSlotKey(c) && q[i].epoch == c.epoch {
				q[i] = c
				return true
			}
		}
	}
	if len(q) >= 128 {
		if isMoveCmd(c) {
			return false
		}
		for i, old := range q {
			if isMoveCmd(old) {
				q = append(q[:i], q[i+1:]...)
				break
			}
		}
		if len(q) >= 128 {
			return false
		}
	}
	*queue = append(q, c)
	return true
}

// isMoveCmd 判断是否「纯位置更新」（可丢弃、只需保留最新）。
func isMoveCmd(c inputCmd) bool {
	return c.Type == "move" || (c.Type == "pointer" && c.Action == "move")
}

func moveSlotKey(c inputCmd) int64 {
	if c.Type == "pointer" {
		return c.PointerID
	}
	return -1
}

// lastInjMove 限制 input 兜底通道的 move 频率：
// `input motionevent MOVE` 每条都要在容器里起一个进程（约 30~80ms），
// 写太快会在容器内的 shell 循环里堆成几秒的积压。scrcpy 原生控制通道不受影响。
var lastInjMove atomic.Int64

func injMove(line string) {
	now := time.Now().UnixMilli()
	if now-lastInjMove.Load() < 40 {
		return
	}
	lastInjMove.Store(now)
	inj.send(line)
}

func init() {
	go func() {
		for range inputWake {
			for {
				inputMu.Lock()
				if len(inputQueue) == 0 {
					inputMu.Unlock()
					break
				}
				c := inputQueue[0]
				inputQueue[0] = inputCmd{}
				inputQueue = inputQueue[1:]
				inputMu.Unlock()
				if c.epoch == sourceEpoch.Load() {
					doInput(c)
				}
			}
		}
	}()
}
