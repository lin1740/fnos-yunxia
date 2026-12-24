package main

// scrcpy 5.1 独立虚拟显示会话。每个应用使用独立 scid、socket、ADB forward
// 和控制连接，因此多个应用可以同时显示、同时控制，且不会改写主投屏目标。

import (
	"encoding/binary"
	"fmt"
	"io"
	"math/rand"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/pion/rtcp"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
	"golang.org/x/net/websocket"
)

type appInput struct {
	Type    string  `json:"type"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	X1      float64 `json:"x1"`
	Y1      float64 `json:"y1"`
	X2      float64 `json:"x2"`
	Y2      float64 `json:"y2"`
	Keycode int32   `json:"keycode"`
	// Key 是主投屏通道用的字段名（inputCmd 里就是 json:"key"）。
	// 网页里的返回/主页/菜单/音量按钮、键盘映射和手柄映射全都发 {"type":"key","key":N}，
	// 而单应用画面原来只认 "keycode" —— 于是单应用标签页里所有按键（含手柄）一律无效。
	// 两个字段都收，谁非零用谁。
	Key  int32   `json:"key"`
	Meta int32   `json:"meta"`
	Text string  `json:"text"`
	H    float64 `json:"h"`
	V    float64 `json:"v"`
	// MS 是 swipe 的持续时间（毫秒），主投屏报文里就有这个字段。
	MS int `json:"ms"`
	// PID 可选：覆盖 scrcpy 的 pointerId。默认 -2（虚拟手指），
	// 传 -1 则按鼠标注入（TOOL_TYPE_MOUSE，需要 buttons）。仅调试用。
	PID int32 `json:"pid"`
}

// keycode 取两个字段里非零的那个（见 appInput.Key 的说明）。
func (a appInput) keycode() int32 {
	if a.Keycode != 0 {
		return a.Keycode
	}
	return a.Key
}

// scrcpy 控制消息：0=按键（action+keycode+repeat+metastate，共 14 字节）。
func writeKey(w io.Writer, keycode, meta int32) error {
	if keycode < 0 {
		return nil
	}
	b := make([]byte, 14)
	b[0] = 0
	binary.BigEndian.PutUint32(b[2:6], uint32(keycode))
	binary.BigEndian.PutUint32(b[6:10], 0)
	binary.BigEndian.PutUint32(b[10:14], uint32(meta))
	b[1] = 0 // down
	if _, err := w.Write(b); err != nil {
		return err
	}
	b[1] = 1 // up
	_, err := w.Write(b)
	return err
}

// scrcpy 控制消息：1=文本（4 字节长度 + UTF-8 内容）。
func writeText(w io.Writer, s string) error {
	if s == "" {
		return nil
	}
	t := []byte(s)
	if len(t) > 300 {
		t = t[:300]
		for len(t) > 0 && !utf8.Valid(t) {
			t = t[:len(t)-1]
		}
	}
	if len(t) == 0 {
		return nil
	}
	b := make([]byte, 5+len(t))
	b[0] = 1
	binary.BigEndian.PutUint32(b[1:5], uint32(len(t)))
	copy(b[5:], t)
	_, err := w.Write(b)
	return err
}

// scrcpy 控制消息：3=滚轮。
// 【2026-12-07 修】旧实现只写 13 字节（type+x+y+hScroll2+vScroll2），
// 与本 scrcpy 5.1 的服务端解析完全对不上 —— 反汇编
// ControlMessageReader.parseInjectScrollEvent 得到真实线上布局是 21 字节：
//
//	type(1) + position(x4+y4+w2+h2=12) + hScroll(2,i16 定点) + vScroll(2,i16 定点) + buttons(4)
//
// 少写 width/height 与 buttons 会让服务端把后续字节当成下一条消息的 type，
// 实测直接抛「Unknown event type: 128」并连带杀掉整个会话。
func writeScroll(w io.Writer, in appInput, width, height uint16) error {
	x, y := int32(in.X*float64(width)), int32(in.Y*float64(height))
	b := make([]byte, 21)
	b[0] = 3
	binary.BigEndian.PutUint32(b[1:5], uint32(x))
	binary.BigEndian.PutUint32(b[5:9], uint32(y))
	binary.BigEndian.PutUint16(b[9:11], width)
	binary.BigEndian.PutUint16(b[11:13], height)
	binary.BigEndian.PutUint16(b[13:15], uint16(scrollFixed(in.H)))
	binary.BigEndian.PutUint16(b[15:17], uint16(scrollFixed(in.V)))
	binary.BigEndian.PutUint32(b[17:21], 0) // buttons：滚轮不带按键状态
	_, err := w.Write(b)
	return err
}

// scrollFixed 把「最终轴值」换算成服务端期望的 i16 定点原始值。
// 服务端 Binary.i16FixedPointToFloat(v) = v/32768（v==32767 时直接返回 1.0），
// 随后再乘 16（反汇编里的 const/high16 0x41800000 = 16.0f）。
// 因此要得到最终轴值 S，必须写 raw = S * 32768 / 16 = S * 2048。
func scrollFixed(v float64) int16 {
	raw := v * 2048
	if raw > 32767 {
		raw = 32767
	}
	if raw < -32768 {
		raw = -32768
	}
	return int16(raw)
}

func singleAppLogf(format string, args ...interface{}) {
	fmt.Fprintf(os.Stderr, "[singleapp] "+format+"\n", args...)
}

// adbBin 优先用包内 adb 启动器（它会带上自带运行库的 LD_LIBRARY_PATH）。
// 不能直接用 bin("adb")：bin() 先扫 /usr/local/bin、/usr/bin 等标准目录，会命中宿主
// 自带的 adb，而守护进程 PATH 里排第一的其实是包内启动器（avd 走的就是它）。
// 两者不是同一个二进制，单应用会话会因此连不上设备、push 直接失败。
func adbBin() string {
	if app := os.Getenv("TRIM_APPDEST"); app != "" {
		p := filepath.Join(app, "server", "adb")
		if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Mode()&0111 != 0 {
			return p
		}
	}
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), "adb")
		if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Mode()&0111 != 0 {
			return p
		}
	}
	return bin("adb")
}

// adbCmd 统一补齐专用 adb server 端口与钥匙，避免主服务被其它方式拉起时连到 5037。
func adbCmd(args ...string) *exec.Cmd {
	c := exec.Command(adbBin(), args...)
	env := os.Environ()
	if os.Getenv("ANDROID_ADB_SERVER_PORT") == "" {
		env = append(env, "ANDROID_ADB_SERVER_PORT=5038")
	}
	if os.Getenv("ADB_VENDOR_KEYS") == "" {
		if v := os.Getenv("TRIM_PKGVAR"); v != "" {
			key := filepath.Join(v, "fncast_adbkey")
			if _, err := os.Stat(key); err == nil {
				env = append(env, "ADB_VENDOR_KEYS="+key)
			}
		}
	}
	c.Env = env
	return c
}

// waitScrcpySocket 等设备侧的抽象套接字 scrcpy_<scid> 真正监听。
// 不等就连会踩坑：adb forward 立刻接受本地 TCP，服务端没起来时 adb 直接把连接关掉，
// 客户端读头部只会拿到 EOF，表现为「连接失败」但没有任何线索。
func waitScrcpySocket(serial, hexID string) bool {
	name := "scrcpy_" + hexID
	for i := 0; i < 80; i++ {
		if out, err := adbCmd("-s", serial, "shell", "cat /proc/net/unix").Output(); err == nil {
			if strings.Contains(string(out), name) {
				return true
			}
		}
		time.Sleep(250 * time.Millisecond)
	}
	return false
}

// remoteJarReady 判断设备上已有的 jar 是否可以复用（只比大小，够用且极快）。
func remoteJarReady(serial, remoteJar, localJar string) bool {
	fi, err := os.Stat(localJar)
	if err != nil {
		return false
	}
	out, err := adbCmd("-s", serial, "shell", "stat -c %s", remoteJar).Output()
	if err != nil {
		return false
	}
	n, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	return err == nil && n == fi.Size()
}

// killRemoteServer 按 scid 杀掉容器里的 scrcpy server（连同它创建的虚拟显示）。
// 2026-12-17：不在容器内跑 grep/awk（Android 15 x86_64 的 toybox grep 可能 SIGSEGV），
// 取回完整 ps 列表后在 Go 侧筛选，只 kill 纯数字 PID。
func killRemoteServer(serial, hexID string) {
	out, err := adbCmd("-s", serial, "shell", "ps -A -o PID,ARGS").Output()
	if err != nil {
		singleAppLogf("清理远端 server 失败 scid=%s err=%v", hexID, err)
		return
	}
	needle := "scid=" + hexID
	for _, ln := range strings.Split(string(out), "\n") {
		if !strings.Contains(ln, needle) || strings.Contains(ln, "sh -c") || strings.Contains(ln, "kill -9") {
			continue
		}
		f := strings.Fields(ln)
		if len(f) < 2 {
			continue
		}
		if _, e := strconv.Atoi(f[0]); e != nil {
			continue
		}
		if o, e := adbCmd("-s", serial, "shell", "kill -9 "+f[0]).CombinedOutput(); e != nil {
			singleAppLogf("清理远端 server 失败 scid=%s pid=%s err=%v out=%s", hexID, f[0], e, strings.TrimSpace(string(o)))
		}
	}
}

func targetADBSerial(target string) (string, error) {
	if !validStreamTarget(target) {
		return "", fmt.Errorf("invalid target")
	}
	if strings.HasPrefix(target, "adb:") {
		return strings.TrimPrefix(target, "adb:"), nil
	}
	out, err := exec.Command(dockerBin(), "inspect", "-f", "{{range .NetworkSettings.Networks}}{{.IPAddress}} {{end}}", container).Output()
	if err != nil || strings.TrimSpace(string(out)) == "" {
		return "", fmt.Errorf("cannot resolve container adb address")
	}
	ip := net.ParseIP(strings.Fields(string(out))[0])
	if ip == nil {
		return "", fmt.Errorf("invalid container IP")
	}
	serial := net.JoinHostPort(ip.String(), "5555")
	if o, e := adbCmd("connect", serial).CombinedOutput(); e != nil {
		singleAppLogf("adb connect 失败 serial=%s err=%v out=%s", serial, e, strings.TrimSpace(string(o)))
	}
	return serial, nil
}

// writeTouch 写入 scrcpy 5.1 的 INJECT_TOUCH_EVENT（type=2）。
// 线上布局（反汇编 ControlMessageReader.parseInjectTouchEvent 确认）：
//
//	type(1) + action(1) + pointerId(8) + position(x4+y4+w2+h2=12)
//	  + pressure(2,u16 定点) + actionButton(4) + buttons(4) = 32 字节
//
// 【2026-12-07 修】旧实现把 [24:28] 当 buttons、[28:32] 多写一个 1，
// 实际 [24:28]=actionButton、[28:32]=buttons（createInjectTouchEvent 的字段顺序）。
// 另外 pointerId 默认改成 -2（虚拟手指 → TOOL_TYPE_TOUCHSCREEN），
// 旧值 -1 会被服务端当成鼠标（TOOL_TYPE_MOUSE），在纯触摸 UI 上经常点不动。
func writeTouch(w io.Writer, in appInput, width, height uint16) error {
	if in.Type != "down" && in.Type != "up" && in.Type != "move" {
		return nil
	}
	action := byte(2) // ACTION_MOVE
	switch in.Type {
	case "down":
		action = 0
	case "up":
		action = 1
	}
	x, y := int32(in.X*float64(width)), int32(in.Y*float64(height))
	pid := int64(-2)
	if in.PID != 0 {
		pid = int64(in.PID)
	}
	b := make([]byte, 32)
	b[0] = 2
	b[1] = action
	binary.BigEndian.PutUint64(b[2:10], uint64(pid))
	binary.BigEndian.PutUint32(b[10:14], uint32(x))
	binary.BigEndian.PutUint32(b[14:18], uint32(y))
	binary.BigEndian.PutUint16(b[18:20], width)
	binary.BigEndian.PutUint16(b[20:22], height)
	// pressure：u16 定点，65535 → 1.0（服务端 u16FixedPointToFloat）。
	// 0 表示「抬起」，所以只有 down/move 才给满压。
	if action == 1 {
		binary.BigEndian.PutUint16(b[22:24], 0)
	} else {
		binary.BigEndian.PutUint16(b[22:24], 0xffff)
	}
	binary.BigEndian.PutUint32(b[24:28], 0) // actionButton：手指按下不涉及按钮动作
	binary.BigEndian.PutUint32(b[28:32], 0) // buttons：手指没有按键状态
	_, err := w.Write(b)
	return err
}

// writeSwipe 把一条 swipe 报文展开成 down → N×move → up。
// 单应用控制通道是裸 scrcpy 协议，没有「整段滑动」这一种消息，只能逐条发触摸。
func writeSwipe(w io.Writer, in appInput, width, height uint16) error {
	steps := 6
	if in.MS >= 60 {
		steps = 10
	}
	begin := appInput{Type: "down", X: in.X1, Y: in.Y1, PID: in.PID}
	if err := writeTouch(w, begin, width, height); err != nil {
		return err
	}
	var last error
	for i := 1; i <= steps; i++ {
		t := float64(i) / float64(steps+1)
		mv := appInput{
			Type: "move",
			X:    in.X1 + (in.X2-in.X1)*t,
			Y:    in.Y1 + (in.Y2-in.Y1)*t,
			PID:  in.PID,
		}
		if err := writeTouch(w, mv, width, height); err != nil {
			last = err
			break
		}
		time.Sleep(12 * time.Millisecond)
	}
	end := appInput{Type: "up", X: in.X2, Y: in.Y2, PID: in.PID}
	if err := writeTouch(w, end, width, height); err != nil {
		last = err
	}
	return last
}

// 限制跨浏览器窗口的虚拟显示总数，避免耗尽设备编码器。
var displaySlots = make(chan struct{}, 8)

// HTTP 局域网环境可能没有 WebCodecs。独立协商视频轨道，控制仍走当前
// 会话的 WebSocket，绝不复用主屏的采集器、输入目标或重连状态。
func displayPeer(ws *websocket.Conn) (*webrtc.PeerConnection, *webrtc.TrackLocalStaticSample, error) {
	_ = ws.SetDeadline(time.Now().Add(12 * time.Second))
	defer ws.SetDeadline(time.Time{})
	var offer webrtc.SessionDescription
	if err := websocket.JSON.Receive(ws, &offer); err != nil {
		return nil, nil, err
	}
	if offer.Type != webrtc.SDPTypeOffer {
		return nil, nil, fmt.Errorf("expected offer")
	}
	pc, err := buildAPI().NewPeerConnection(webrtc.Configuration{ICEServers: configuredICEServers(true)})
	if err != nil {
		return nil, nil, err
	}
	ready := make(chan struct{}, 1)
	pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		switch state {
		case webrtc.PeerConnectionStateConnected:
			select {
			case ready <- struct{}{}:
			default:
			}
		case webrtc.PeerConnectionStateFailed:
			_ = ws.Close()
		}
	})
	ok := false
	defer func() {
		if !ok {
			pc.Close()
		}
	}()
	track, err := webrtc.NewTrackLocalStaticSample(webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeH264, ClockRate: 90000, SDPFmtpLine: "packetization-mode=1;profile-level-id=42c029;level-asymmetry-allowed=1"}, "video", "display")
	if err != nil {
		return nil, nil, err
	}
	sender, err := pc.AddTrack(track)
	if err != nil {
		return nil, nil, err
	}
	go func() {
		for {
			reports, _, err := sender.ReadRTCP()
			if err != nil {
				return
			}
			for _, report := range reports {
				switch report.(type) {
				case *rtcp.PictureLossIndication, *rtcp.FullIntraRequest:
					waitForScrcpyKeyframe(track)
				}
			}
		}
	}()
	if err = pc.SetRemoteDescription(offer); err != nil {
		return nil, nil, err
	}
	answer, err := pc.CreateAnswer(nil)
	if err != nil {
		return nil, nil, err
	}
	gathered := webrtc.GatheringCompletePromise(pc)
	if err = pc.SetLocalDescription(answer); err != nil {
		return nil, nil, err
	}
	select {
	case <-gathered:
	case <-time.After(1200 * time.Millisecond):
	}
	if err = websocket.JSON.Send(ws, pc.LocalDescription()); err != nil {
		return nil, nil, err
	}
	select {
	case <-ready:
	case <-time.After(7 * time.Second):
		return nil, nil, fmt.Errorf("display ICE timeout")
	}
	ok = true
	return pc, track, nil
}

func launchAppOnContainer(target, pkg string) error {
	if !packageNameRE.MatchString(pkg) || !validStreamTarget(target) {
		return fmt.Errorf("目标设备或应用无效")
	}
	out, err := targetStreamCommandFor(target, "am", "start", "-W", "-a", "android.intent.action.MAIN", "-c", "android.intent.category.LAUNCHER", "-p", pkg).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "Status: ok") {
		singleAppLogf("启动失败 pkg=%s err=%v out=%.300s", pkg, err, out)
		return fmt.Errorf("应用无法启动，请确认已安装且有桌面入口")
	}
	return nil
}

// 设备切换时同步移除绑定到旧画面的订阅，避免专用窗口跟随主屏误控。
var pinnedScreens = map[*websocket.Conn]func(){}

func pinScreen(ws *websocket.Conn, target string, track *webrtc.TrackLocalStaticSample) bool {
	videoSendMu.Lock()
	defer videoSendMu.Unlock()
	if videoTarget != target {
		return false
	}
	pinnedScreens[ws] = func() {
		if track != nil {
			removeRTCLocked(track)
		}
		go ws.Close()
	}
	return true
}
func unpinScreen(ws *websocket.Conn) {
	videoSendMu.Lock()
	defer videoSendMu.Unlock()
	delete(pinnedScreens, ws)
}

func handleSingleApp(ws *websocket.Conn) {
	q := ws.Request().URL.Query()
	target, pkg, source := q.Get("target"), q.Get("package"), q.Get("source")
	isCamera := source == "camera"
	isScreen := source == "screen"
	if (!isCamera && !isScreen && !packageNameRE.MatchString(pkg)) || !validStreamTarget(target) {
		singleAppLogf("参数无效 target=%q package=%q source=%q", target, pkg, source)
		return
	}
	session, ok := getSession(ws.Request())
	if !ok || session.Role != "admin" && !isScreen {
		return
	}
	ws.MaxPayloadBytes = 384 << 10
	var track *webrtc.TrackLocalStaticSample
	if !isScreen && !isCamera {
		select {
		case displaySlots <- struct{}{}:
			defer func() { <-displaySlots }()
		default:
			_ = websocket.JSON.Send(ws, map[string]string{"error": "虚拟屏已达 8 路，请先关闭不用的画面"})
			return
		}
		if !capabilitiesFor(target).SingleAppSupported {
			_ = websocket.JSON.Send(ws, map[string]string{"error": "该设备不可用或系统版本低于 11"})
			return
		}
		if q.Get("rtc") == "1" {
			pc, t, e := displayPeer(ws)
			if e != nil {
				singleAppLogf("独立视频协商失败 %v", e)
				return
			}
			defer pc.Close()
			track = t
		}
		if target == localTarget {
			if !pinScreen(ws, target, track) {
				_ = websocket.JSON.Send(ws, map[string]string{"error": "请先在设备列表将本机设为当前投屏"})
				return
			}
			defer unpinScreen(ws)
			if err := launchAppOnContainer(target, pkg); err != nil {
				_ = websocket.JSON.Send(ws, map[string]string{"error": err.Error()})
				return
			}
			if track == nil {
				handleWebSocketH264(ws, true)
				return
			}
			videoSendMu.Lock()
			if _, ok := pinnedScreens[ws]; !ok {
				videoSendMu.Unlock()
				return
			}
			videoViewers[track] = replayLocked(track)
			if !videoViewers[track] {
				go recoverVideo("单应用等待首帧")
			}
			videoSendMu.Unlock()
			defer removeScrcpyViewer(track)
			readWSControl(ws, true)
			return
		}
	}
	serial, err := targetADBSerial(target)
	if err != nil {
		singleAppLogf("解析 adb 序列号失败 target=%s err=%v", target, err)
		return
	}
	scid := rand.New(rand.NewSource(time.Now().UnixNano())).Int31() | 1
	hexID := fmt.Sprintf("%08x", scid)
	// 见下方 args 里的说明：只有真机才建独立虚拟显示，容器走主屏。
	useVirtualDisplay := strings.HasPrefix(target, "adb:")
	// jar 用固定路径复用：以前每个会话都 push 一次 733KB 的 scrcpy-server，
	// 光这一步就要 1~3 秒（NAS 上更久），是「点开应用要等半天」的主要开销之一。
	// jar 是只读的，多个 scid 共用一个文件没有副作用。
	remoteJar := "/data/local/tmp/scrcpy-app.jar"
	localJar := filepath.Join(os.Getenv("TRIM_APPDEST"), "agent_binaries", "scrcpy-server")
	if !remoteJarReady(serial, remoteJar, localJar) {
		staging := remoteJar + "." + hexID + ".new"
		defer adbCmd("-s", serial, "shell", "rm", "-f", staging).Run()
		if out, err := adbCmd("-s", serial, "push", localJar, staging).CombinedOutput(); err != nil {
			singleAppLogf("push scrcpy-server 失败 serial=%s jar=%s err=%v out=%s", serial, localJar, err, strings.TrimSpace(string(out)))
			return
		}
		if out, err := adbCmd("-s", serial, "shell", "mv -f", staging, remoteJar).CombinedOutput(); err != nil {
			singleAppLogf("启用 scrcpy-server 失败 err=%v out=%s", err, strings.TrimSpace(string(out)))
			return
		}
	}
	forward, err := adbCmd("-s", serial, "forward", "tcp:0", "localabstract:scrcpy_"+hexID).Output()
	if err != nil {
		singleAppLogf("adb forward 失败 serial=%s err=%v", serial, err)
		return
	}
	port, err := strconv.Atoi(strings.TrimSpace(string(forward)))
	if err != nil {
		singleAppLogf("解析 forward 端口失败 out=%q err=%v", strings.TrimSpace(string(forward)), err)
		return
	}
	defer adbCmd("-s", serial, "forward", "--remove", fmt.Sprintf("tcp:%d", port)).Run()
	// 【关键】会话结束必须把容器里的 server 一起收掉。
	// server.Process.Kill() 只杀宿主上的 adb 客户端，容器里的 app_process 和它创建的
	// 576x1280 虚拟显示会一直留着：实测连续开 9 个标签页后容器内积了 9 个编码器进程
	// 和 9 块虚拟显示，输入 viewport 越堆越多，表现为越用越慢、滑动不跟手。
	defer func() {
		killRemoteServer(serial, hexID)
		singleAppLogf("已清理远端 server scid=%s", hexID)
	}()
	// verbose=1 时让服务端打 verbose 日志（排查「事件被丢弃」时必须看
	// Controller.getEventPointAndDisplayId 里的 "Ignore positional event generated for size ..."）。
	logLevel := "error"
	if q.Get("verbose") == "1" {
		logLevel = "verbose"
	}
	args := []string{"shell", "CLASSPATH=" + remoteJar, "app_process", "/", "com.genymobile.scrcpy.Server", "5.1", "scid=" + hexID, "log_level=" + logLevel, "audio=false", "control=true", "tunnel_forward=true", "cleanup=true"}
	fps := readTargetFPS()
	if !strings.HasPrefix(target, "adb:") {
		fps = effectiveFPS(fps)
	}
	if fps < 1 {
		fps = 60
	}
	args = append(args, "max_fps="+strconv.Itoa(fps))
	if isCamera {
		facing := q.Get("facing")
		if facing != "front" && facing != "back" && facing != "external" {
			facing = "back"
		}
		zoom := q.Get("zoom")
		if z, e := strconv.ParseFloat(zoom, 64); e != nil || z < 1 || z > 20 {
			zoom = "1"
		}
		args = append(args, "video_source=camera", "camera_facing="+facing, "camera_zoom="+zoom)
	} else if !isScreen {
		// 【2026-12-13 关键修复】redroid 容器只暴露一块物理显示（dumpsys display 里永远只有 Display 0），
		// scrcpy 的 new_display 在它上面创建虚拟显示后会立刻把视频通道关掉：
		// 手动复现时连接一建立就 recv 0 字节、容器里也不出现 Display 1，
		// 前端表现就是「单应用投屏纯黑屏，没有画面、没有帧率、没有码率」。
		// 所以容器改走「主屏 + 先把该应用拉到前台」，画面与控制都和主投屏完全一致；
		// 真机（adb:）才用独立虚拟显示，多应用可并行。
		if useVirtualDisplay {
			args = append(args, "new_display=576x1280", "vd_system_decorations=false", "vd_name=Yunxia-"+pkg+"-"+hexID)
		} else {
			cfg := loadStreamSettings()
			size, br := cfg.MaxSize, cfg.Bitrate
			if size < 240 {
				size = 960
			}
			if br < 500000 {
				br = 3000000
			}
			args = append(args, "max_size="+strconv.Itoa(size), "video_bit_rate="+strconv.Itoa(br))
		}
	}
	if isScreen && q.Get("codec") == "h265" {
		args = append(args, "video_codec=h265")
	}
	// 主屏模式：先把目标应用拉到前台，再开镜像。scrcpy 的 START_APP 控制消息只在
	// 新建虚拟显示时才有意义，主屏上用它会被服务端忽略，所以这里直接用 monkey 启动。
	if !isCamera && !isScreen && !useVirtualDisplay {
		_ = adbCmd("-s", serial, "shell", "monkey", "-p", pkg, "-c", "android.intent.category.LAUNCHER", "1").Run()
	}
	server := adbCmd(append([]string{"-s", serial}, args...)...)
	if err = server.Start(); err != nil {
		singleAppLogf("启动 scrcpy server 失败 serial=%s err=%v", serial, err)
		return
	}
	defer func() {
		if server.Process != nil {
			_ = server.Process.Kill()
		}
		_ = server.Wait()
	}()
	dial := func() (net.Conn, error) {
		var c net.Conn
		var e error
		for i := 0; i < 30; i++ {
			c, e = net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 500*time.Millisecond)
			if e == nil {
				return c, nil
			}
			time.Sleep(100 * time.Millisecond)
		}
		return nil, e
	}
	// 必须等 scrcpy 的抽象套接字真正监听后再连：adb forward 会立刻接受本地 TCP，
	// 服务端还没起来时 adb 会把这条连接直接关掉，表现就是「读头部立刻 EOF」。
	if !waitScrcpySocket(serial, hexID) {
		singleAppLogf("等待 scrcpy 套接字超时 scid=%s", hexID)
		return
	}
	video, err := dial()
	if err != nil {
		singleAppLogf("连接视频通道失败 port=%d err=%v", port, err)
		return
	}
	defer video.Close()
	control, err := dial()
	if err != nil {
		singleAppLogf("连接控制通道失败 port=%d err=%v", port, err)
		return
	}
	defer control.Close()
	// 【顺序关键】必须先在独立虚拟显示里启动应用，再读视频头部。
	// 虚拟显示没有内容时不产生首帧，scrcpy 只先发 1 字节 dummy，设备名 + codec id
	// 要等首帧才到 —— 先读头部会一直等不到（实测：启动应用后 69 字节头部立刻到达）。
	if !isCamera && !isScreen {
		if !useVirtualDisplay {
			// 主屏模式下应用已经用 monkey 拉到前台了，这里只给前端一句说明，
			// 免得用户以为「单应用」失效了。
			_ = websocket.JSON.Send(ws, map[string]string{"notice": "本机容器只有一块物理显示，已改为主屏镜像 + 启动该应用（画面与控制与主投屏一致）"})
		} else {
			if len(pkg) > 255 {
				return
			}
			if _, err = control.Write(append([]byte{16, byte(len(pkg))}, []byte(pkg)...)); err != nil {
				singleAppLogf("启动应用失败 pkg=%s err=%v", pkg, err)
				return
			}
		}
	}
	header := make([]byte, 69)
	_ = video.SetReadDeadline(time.Now().Add(20 * time.Second))
	if _, err = io.ReadFull(video, header); err != nil {
		singleAppLogf("读取 scrcpy 头部失败 err=%v", err)
		return
	}
	_ = video.SetReadDeadline(time.Time{})
	singleAppLogf("会话已建立 scid=%s pkg=%s source=%s port=%d codec=%s", hexID, pkg, source, port, strings.TrimRight(string(header[65:69]), "\x00"))
	defer singleAppLogf("会话结束 scid=%s", hexID)
	// 视频尺寸会在会话尺寸包里更新，而控制协程同时要读它，交给原子量避免数据竞争。
	var dim atomic.Uint32
	dim.Store(uint32(576)<<16 | 1280)
	go func() {
		for {
			var in appInput
			if e := websocket.JSON.Receive(ws, &in); e != nil {
				singleAppLogf("控制通道读取结束 scid=%s err=%v", hexID, e)
				// 【必须】浏览器关掉标签页时这里先拿到 EOF，但下面的视频循环还阻塞在
				// io.ReadFull 等帧（静止画面根本不产帧）——不主动断开视频连接，本函数
				// 永远不返回，defer 里的远端 server 清理就永远不会执行，结果是每关一个
				// 标签页就残留一个编码器进程 + 一块虚拟显示。
				_ = video.Close()
				return
			}
			if session.Role != "admin" {
				continue
			}
			d := dim.Load()
			cw, ch := uint16(d>>16), uint16(d&0xffff)
			switch in.Type {
			case "key":
				_ = writeKey(control, in.keycode(), in.Meta)
			case "text":
				_ = writeText(control, in.Text)
			case "scroll":
				_ = writeScroll(control, in, cw, ch)
			case "swipe":
				// 手柄摇杆（以及主投屏的 swipe 报文）在单应用里原来直接落进 writeTouch
				// 被当成无效类型丢掉，表现为「摇杆完全没反应」。这里展开成
				// down → 若干 move → up，与主投屏 input.go 的 swipe 语义一致。
				_ = writeSwipe(control, in, cw, ch)
			default:
				_ = writeTouch(control, in, cw, ch)
			}
		}
	}()
	ws.PayloadType = websocket.BinaryFrame
	// 帧解析与 avd-src/main.go 保持同一套约定（同一个 scrcpy 5.x server）：
	//   bit63 = 会话尺寸包（后 8 字节是宽高，没有包体，必须跳过）
	//   bit62 = config 包（SPS/PPS，缓存下来，等关键帧时一起发给浏览器）
	//   bit61 = 关键帧；其余是普通帧
	// 浏览器端要求「SPS+PPS+IDR 一起到」才能配置解码器，所以关键帧要把 config 拼在前面。
	var config []byte
	waiting := true
	sent := 0
	for {
		meta := make([]byte, 12)
		if _, err = io.ReadFull(video, meta); err != nil {
			singleAppLogf("读帧头失败 scid=%s err=%v 已转发=%d 帧", hexID, err, sent)
			return
		}
		flags := binary.BigEndian.Uint64(meta[:8])
		if flags&(uint64(1)<<63) != 0 {
			ww, hh := binary.BigEndian.Uint32(meta[4:8]), binary.BigEndian.Uint32(meta[8:12])
			if ww > 0 && ww <= 8192 && hh > 0 && hh <= 8192 {
				dim.Store(ww<<16 | hh)
				singleAppLogf("视频尺寸 %dx%d", ww, hh)
			}
			continue
		}
		n := binary.BigEndian.Uint32(meta[8:12])
		if n == 0 {
			continue
		}
		if n > 8<<20 {
			singleAppLogf("帧大小异常 scid=%s size=%d flags=0x%016x", hexID, n, flags)
			return
		}
		data := make([]byte, n)
		if _, err = io.ReadFull(video, data); err != nil {
			singleAppLogf("读帧数据失败 scid=%s err=%v size=%d", hexID, err, n)
			return
		}
		if flags&(uint64(1)<<62) != 0 {
			config = data
			waiting = true
			continue
		}
		key := flags&(uint64(1)<<61) != 0 || dataHasNAL(data, 5)
		if waiting && !key {
			continue
		}
		if key {
			waiting = false
		}
		payload := data
		if key && len(config) > 0 {
			payload = append(append([]byte(nil), config...), data...)
		}
		if sent < 5 && logLevel == "verbose" {
			singleAppLogf("转发帧%d key=%v size=%d 含config=%v", sent, key, len(payload), key && len(config) > 0)
		}
		if track != nil {
			if err := track.WriteSample(media.Sample{Data: payload, Duration: time.Second / time.Duration(fps)}); err != nil {
				return
			}
			sent++
			continue
		}
		msg := make([]byte, 9+len(payload))
		if key {
			msg[0] = 1
		}
		binary.BigEndian.PutUint64(msg[1:9], flags&((uint64(1)<<61)-1))
		copy(msg[9:], payload)
		if websocket.Message.Send(ws, msg) != nil {
			singleAppLogf("发送帧失败 scid=%s 已转发=%d 帧", hexID, sent)
			return
		}
		sent++
	}
}

func serveSingleApp(ws *websocket.Conn) { handleSingleApp(ws) }
