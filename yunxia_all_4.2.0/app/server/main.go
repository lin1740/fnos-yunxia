// fncast — 投屏服务（WebRTC 版）
//
// 画面：AOSP 系统 screenrecord --output-format=h264 → Annex-B 拆帧 → Pion WebRTC 视频轨
// 信令：HTTP POST /offer（SDP 交换），不依赖任何第三方信令服务
// 依赖：Pion（MIT）
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/rtcp"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
	"golang.org/x/net/websocket"
)

var (
	container = env("FNCAST_CONTAINER", "yunxia-redroid")
	addr      = env("FNCAST_ADDR", "0.0.0.0:8443")
	width     = env("FNCAST_W", "576")
	height    = env("FNCAST_H", "1280")
	bitrate   = env("FNCAST_BITRATE", "2000000")
	// 【STUN 默认两个独立节点】
	// 2026-12-06：默认里原来还带 stun.l.google.com:19302 —— 国内不可达，
	// 每次建连都要等它超时（服务端 gathering 最多等 6 秒），候选里还多一条废路径。
	// 2026-12-15：单节点等于「Cloudflare 抖一下就没人连得上」，改成两个互相独立的
	// 公共节点（Cloudflare + Twilio）。两台都在本机实测能回 binding 应答（32/44 字节），
	// 一个超时也不影响另一个出候选。google 仍然不进默认值（2026-12-06 的教训）。
	// 局域网首次连接走 lan=1，服务端 ICEServers 直接置空，不走 STUN，所以多一个节点
	// 不会拖慢内网连接；纯内网里 srflx 候选仍可能被浏览器选中而路由器没有映射
	// （实测 tx 255 包、浏览器只收到 36 个），需要外网时请显式设 FNCAST_STUN，
	// 并把 FNCAST_UDP_RANGE 这段 UDP 1:1 映射到本机。
	stun = env("FNCAST_STUN", "stun:stun.cloudflare.com:3478,stun:global.stun.twilio.com:3478")
	// 固定 WebRTC 媒体 UDP 端口范围：
	// Pion 默认用随机端口，路由器无法映射 → 外网永远连不上。
	// 固定成一段后，在路由器上把这一段 UDP 映射到 NAS 即可。
	udpRange = env("FNCAST_UDP_RANGE", "51000-51100")
	turnURL  = env("FNCAST_TURN", "")
	turnUser = env("FNCAST_TURN_USER", "")
	turnPass = env("FNCAST_TURN_PASS", "")

	mu        sync.Mutex
	track     *webrtc.TrackLocalStaticSample
	viewers   int
	lastFrame atomic.Int64
	lastAudio atomic.Int64
	capProc   atomic.Value

	// 采集看门狗：redroid 的 virtual display 跑久了会停止出帧（实测 CPU 掉到 0%，
	// 画面却还在变）。检测到"有输入但长时间没帧"就重启采集，帧率能从 1fps 回到 45fps。
	lastInput   atomic.Int64
	lastRestart atomic.Int64

	// 采集链路诊断计数：看数据到底走到哪一步
	dbgBytes  atomic.Int64
	dbgFrames atomic.Int64
	dbgDrops  atomic.Int64
	dbgNAL    atomic.Int64
	dbgChunk  atomic.Int64
	dbgSPS    atomic.Int64
	dbgIDR    atomic.Int64
)

// 飞牛通过网关把应用挂在 /app/<前缀>/ 下，前缀由 ui/config 的 gatewayPrefix 决定
// （2026-12-13 起改用短前缀 /app/yunxia，旧版是 /app/yunxia）。
// 这里不再写死常量：按 /app/<一段> 动态剥掉前缀再交给内部路由，
// 根路径和任意前缀路径两种访问方式都能用。
func withGatewayPrefix(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 诊断日志：飞牛网关转发时到底给的是什么路径。
		// 只记接口请求，静态资源不记，避免刷屏。
		if r.Method == http.MethodPost || strings.Contains(r.URL.Path, "offer") ||
			strings.Contains(r.URL.Path, "/api/") || strings.Contains(r.URL.Path, "health") {
			log.Printf("HTTP %s path=%q", r.Method, r.URL.Path)
		}
		p := r.URL.Path
		prefix := ""
		if strings.HasPrefix(p, "/app/") {
			rest := p[len("/app/"):]
			seg := rest
			if i := strings.Index(rest, "/"); i >= 0 {
				seg = rest[:i]
			}
			if seg != "" && prefixSegRe.MatchString(seg) {
				prefix = "/app/" + seg
			}
		}
		// 前缀本身没有尾斜杠时先补上，否则页面里的相对路径（./login）
		// 会解析成 /app/login 而不是 /app/yunxia/login，登录直接失败。
		if prefix != "" && p == prefix {
			http.Redirect(w, r, prefix+"/", http.StatusMovedPermanently)
			return
		}
		if prefix != "" && strings.HasPrefix(p, prefix+"/") {
			rr := r.Clone(r.Context())
			u := *r.URL
			u.Path = strings.TrimPrefix(r.URL.Path, prefix)
			if u.Path == "" {
				u.Path = "/"
			}
			rr.URL = &u
			h.ServeHTTP(w, rr)
			return
		}
		h.ServeHTTP(w, r)
	})
}

func dockerBin() string {
	for _, p := range []string{"/usr/bin/docker", "/usr/local/bin/docker", "/bin/docker"} {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return "docker"
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

// ---- 读取 screenrecord 的 H.264 Annex-B 流，切成帧交给 WebRTC ----
func naluType(b []byte) byte { return b[0] & 0x1f }

// splitAnnexB 从 r 中逐帧读取：累积 NAL，遇到 VCL NAL（1 或 5）即认为一个访问单元结束
func pumpSamples(r io.Reader, out chan<- []byte) {
	pumpH264(r, out, false)
}

func pumpH264(r io.Reader, out chan<- []byte, livePipe bool) {
	// 读数据放到独立协程，主循环用定时器做"半帧收尾"。
	// 不用 SetReadDeadline 是因为它在匿名管道上不一定生效。
	chunks := make(chan []byte, 64)
	go func() {
		buf := make([]byte, 64*1024)
		for {
			n, err := r.Read(buf)
			if n > 0 {
				c := make([]byte, n)
				copy(c, buf[:n])
				// 不丢数据块：丢一块会导致 NAL 不完整，组不出帧
				chunks <- c
			}
			if err != nil {
				close(chunks)
				return
			}
		}
	}()

	var pending [][]byte
	tmp := make([]byte, 0, 256*1024)

	flush := func() {
		if len(pending) == 0 {
			return
		}
		var acc []byte
		for _, p := range pending {
			acc = append(acc, p...)
		}
		// 预测帧存在依赖，慢端丢帧放在各自的有界队列中处理。
		out <- acc
		pending = pending[:0]
		dbgFrames.Add(1)
	}

	// 把缓冲区里最后一个起始码之后的数据当作完整 NAL 收尾。
	// 画面静止时 screenrecord 只发一个 IDR，后面没有新起始码作分隔，
	// 不补这一步就会永远憋住 → 观众连上黑屏。
	tail := func() {
		if i := bytes.LastIndex(tmp, []byte{0, 0, 0, 1}); i >= 0 && i+4 < len(tmp) {
			nal := append([]byte(nil), tmp[i+4:]...)
			// IDR(5) 是首帧关键帧，通常 30~80KB。文件通道下它经常分几次写入，
			// 这里若把它当完整 NAL 收尾发出，就是残缺的关键帧：浏览器一直 PLI
			// 请求关键帧却永远解不出来（实测 framesRecv=0 / keyDec=0）。
			// 文件采集等待下一起始码。实时管道静止 500ms 后允许首帧收尾。
			if !livePipe && len(nal) > 4 && naluType(nal) == 5 {
				return
			}
			pending = append(pending, append([]byte{0, 0, 0, 1}, nal...))
			tmp = tmp[:0]
		}
	}

	parse := func() {
		for {
			start := bytes.Index(tmp, []byte{0, 0, 0, 1})
			if start < 0 {
				break
			}
			next := bytes.Index(tmp[start+4:], []byte{0, 0, 0, 1})
			if next < 0 {
				break
			}
			nal := tmp[start+4 : start+4+next]
			tmp = tmp[start+4+next:]
			if len(nal) == 0 {
				continue
			}
			t := naluType(nal)
			if t == 7 {
				dbgSPS.Add(1)
			}
			if t == 5 {
				dbgIDR.Add(1)
			}
			pending = append(pending, append([]byte{0, 0, 0, 1}, nal...))
			if t == 1 || t == 5 { // 一帧结束
				flush()
			}
		}
		if len(tmp) > 1<<20 { // 防失控
			tmp = tmp[len(tmp)-4096:]
		}
	}

	// 空闲收尾时间从 120ms 放宽到 500ms：
	// 首帧 IDR 有 30~80KB，写到文件是分批的。120ms 空窗常常只包含半个 IDR，
	// 收尾时把它当完整 NAL 发出去 → 浏览器一直 PLI 请求关键帧但永远解不出画面
	// （实测 pkts=186/framesRecv=0/pli=16）。500ms 足以等到一次完整写入。
	idle := time.NewTimer(500 * time.Millisecond)
	defer idle.Stop()

	for {
		select {
		case c, ok := <-chunks:
			if !ok {
				tail()
				flush()
				close(out)
				return
			}
			dbgBytes.Add(int64(len(c)))
			tmp = append(tmp, c...)
			parse()
			if !idle.Stop() {
				select {
				case <-idle.C:
				default:
				}
			}
			idle.Reset(500 * time.Millisecond)
		case <-idle.C:
			tail()
			flush()
		}
	}
}

// 主屏是否走 scrcpy 由守护进程决定。已明确回退时不再额外空等 15 秒。
func captureLoopPipe() {
	pipeWaitStart := time.Now()
	for {
		videoSendMu.Lock()
		target, epoch := videoTarget, sourceEpoch.Load()
		videoSendMu.Unlock()
		externalTarget := strings.HasPrefix(target, "adb:")
		if scrcpyVideoOn.Load() {
			pipeWaitStart = time.Now()
		}
		if !externalTarget && (scrcpyVideoOn.Load() || os.Getenv("FNCAST_SCRCPY_VIDEO") == "1" && time.Since(pipeWaitStart) < 4*time.Second) {
			time.Sleep(250 * time.Millisecond)
			continue
		}
		// 每次拉起前先清掉容器里可能残留的 screenrecord。
		// 两个 screenrecord 同时抢同一块屏幕时，实测帧率会掉到个位数甚至静止不出帧；
		// 容器重启、采集异常退出后残留上一个进程是很常见的，
		// 不清就会表现为「画面卡住，重启服务才恢复」。
		// 用 -x 精确匹配进程名，绝不能用 -f：
		// 外面这层 "sh -c pkill -f screenrecord" 自己的命令行就含 screenrecord，
		// -f 会把它自己也杀掉，导致 docker exec 异常返回、采集进入每秒重启的死循环
		// （实测一晚上重启 298 次，把编码器资源耗光 -> Encoder failed err=-38）。
		if !externalTarget {
			_ = targetStreamCommandFor(localTarget, "pkill", "-x", "screenrecord").Run()
			time.Sleep(200 * time.Millisecond)
		}
		// 2026-12-06：screenrecord 以前固定按容器分辨率采集，忽略设置页的「采集长边」，
		// 回退通道因此永远是最重的负载。现在与 scrcpy 通道一致：按设置页长边等比缩小
		// （16 对齐），并使用设置页码率。默认长边 960。
		capW, capH := screenrecordSize()
		capBitrate := screenrecordBitrate()
		if epoch != sourceEpoch.Load() || (!externalTarget && scrcpyVideoOn.Load()) {
			continue
		}
		cmd := targetStreamCommandFor(target,
			"screenrecord", "--output-format=h264", "--time-limit", "170",
			"--size", capW+"x"+capH, "--bit-rate", capBitrate, "-")
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			log.Printf("screenrecord 启动失败: %v", err)
			time.Sleep(3 * time.Second)
			continue
		}
		if err := cmd.Start(); err != nil {
			log.Printf("screenrecord 启动失败: %v", err)
			time.Sleep(3 * time.Second)
			continue
		}
		log.Printf("screenrecord 已启动 pid=%d", cmd.Process.Pid)
		capProc.Store(cmd.Process)
		pipeProcs.Store(0, cmd.Process)
		if epoch != sourceEpoch.Load() || (!externalTarget && scrcpyVideoOn.Load()) {
			_ = cmd.Process.Kill()
		}

		frames := make(chan []byte, 8)
		go pumpH264(stdout, frames, true)
		sent := make(chan struct{})

		// 发送单独一个协程：WriteSample 会走 WebRTC 打包+发送，
		// 网络或对端稍慢就会阻塞。如果和读管道放在同一个协程里，
		// 会把采集一起卡死（实测帧率从 9fps 掉到 1fps）。
		go func() {
			defer close(sent)
			prev := time.Now()
			for f := range frames {
				now := time.Now()
				d := now.Sub(prev)
				if d < 5*time.Millisecond {
					d = 5 * time.Millisecond
				}
				if d > 500*time.Millisecond {
					d = 500 * time.Millisecond
				}
				prev = now
				publishSourceFrame(media.Sample{Data: f, Duration: d}, frameHasIDR(f), epoch, nil)
			}
		}()
		_ = cmd.Wait()
		<-sent
		pipeProcs.Delete(0)
		log.Printf("screenrecord 结束，300ms 后续启")
		time.Sleep(300 * time.Millisecond)
		// 2026-12-20：scrcpy 接管时只暂停回退循环，不能永久 return。
		// 切换到局域网 ADB 设备后 scrcpyVideoOn 会被置回 false，需要这条循环
		// 立即接管 screenrecord 采集；以前这里 return 导致切换设备后永远无帧。
		if scrcpyVideoOn.Load() {
			log.Printf("scrcpy 通道已接管，暂停 screenrecord 回退循环")
			time.Sleep(250 * time.Millisecond)
			continue
		}
	}
}

// ---- 信令 ----
func buildAPI() *webrtc.API {
	m := &webrtc.MediaEngine{}
	if err := m.RegisterDefaultCodecs(); err != nil {
		log.Fatal(err)
	}
	// 2026-12-15：默认拦截器注册表里带着 TWCC 发送端 BWE，它会把「码率估计」
	// 当成硬上限塞进 pacer。投屏是突发大帧（一帧切十几到几十个 RTP 包），
	// 浏览器回传的估计值在我们这套「一帧一写」的节奏下会一路走低，实测没几秒
	// 就压到 40~70 kbps：服务端 WriteSample 全部返回成功（rtc_sent 一直涨），
	// 浏览器却只收到首帧、画面冻住。这里只保留 NACK（丢包重传）和 RTCP 报告，
	// 不再让 BWE 限速——局域网直连与 TURN 中继的码率本来就由采集端决定（≤4 Mbps），
	// 浏览器自身的抖动缓冲足够吸收。
	ir := &interceptor.Registry{}
	if err := webrtc.ConfigureNack(m, ir); err != nil {
		log.Fatal(err)
	}
	if err := webrtc.ConfigureRTCPReports(ir); err != nil {
		log.Fatal(err)
	}
	se := webrtc.SettingEngine{}
	if lo, hi := parsePortRange(udpRange); lo > 0 && hi >= lo {
		se.SetEphemeralUDPPortRange(uint16(lo), uint16(hi))
	}
	return webrtc.NewAPI(webrtc.WithMediaEngine(m), webrtc.WithSettingEngine(se), webrtc.WithInterceptorRegistry(ir))
}

// parsePortRange 解析 "51000-51100" 形式的端口范围。
func parsePortRange(s string) (int, int) {
	parts := strings.Split(strings.TrimSpace(s), "-")
	if len(parts) != 2 {
		return 0, 0
	}
	lo, e1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	hi, e2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if e1 != nil || e2 != nil || lo <= 0 || hi > 65535 {
		return 0, 0
	}
	return lo, hi
}

func handleOffer(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("ice") == "1" {
		exchangeICE(w, r)
		return
	}
	var offer webrtc.SessionDescription
	if err := json.NewDecoder(r.Body).Decode(&offer); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	// 连接建立后先尝试补帧，避免静止桌面每次协商都重启采集。
	role := roleOf(r)
	api := buildAPI()
	relay := r.URL.Query().Get("relay") == "1"
	cfg := webrtc.Configuration{ICEServers: configuredICEServers(relay)}
	if !relay && r.URL.Query().Get("lan") == "1" {
		// 浏览器仅在私网入口首次连接时使用。失败后仍走完整 STUN/TURN 协商。
		cfg.ICEServers = nil
	}
	if relay {
		cfg.ICETransportPolicy = webrtc.ICETransportPolicyRelay
	}
	pc, err := api.NewPeerConnection(cfg)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	keepPeer := false
	defer func() {
		if !keepPeer {
			_ = pc.Close()
		}
	}()
	// 打印 ICE 候选：外网访问必须能在路由器上映射这些 UDP 端口，
	// 所以这里把实际端口打出来，便于核对是否落在 FNCAST_UDP_RANGE 内。
	var ticket string
	if r.URL.Query().Get("trickle") == "1" {
		ticket, _ = startIceRound(pc, r)
	}

	// 控制通道：前端建名为 control 的 DataChannel，这里接住消息
	pc.OnDataChannel(func(dc *webrtc.DataChannel) {
		if role != "admin" && role != "controller" {
			log.Printf("只读用户接入，控制通道不启用")
			return
		}
		log.Printf("控制通道已建立: %s", dc.Label())
		dc.OnMessage(func(m webrtc.DataChannelMessage) {
			handleControl(m.Data)
		})
	})
	t, err := webrtc.NewTrackLocalStaticSample(
		webrtc.RTPCodecCapability{
			MimeType:    webrtc.MimeTypeH264,
			ClockRate:   90000,
			SDPFmtpLine: "packetization-mode=1;profile-level-id=42c029;level-asymmetry-allowed=1",
		}, "video", "fncast")
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	sender, err := pc.AddTrack(t)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	mu.Lock()
	track = t
	mu.Unlock()
	pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		switch state {
		case webrtc.PeerConnectionStateConnected:
			startScrcpyViewer(t)
		case webrtc.PeerConnectionStateClosed, webrtc.PeerConnectionStateFailed:
			removeScrcpyViewer(t)
			if state == webrtc.PeerConnectionStateFailed {
				_ = pc.Close()
			}
		}
		log.Printf("连接状态: %s", state)
	})

	// PLI/FIR 只请求当前画面，不回放历史操作。
	go func() {
		buf := make([]byte, 1500)
		var lastPLI time.Time
		for {
			n, _, rerr := sender.Read(buf)
			if rerr != nil {
				return
			}
			if n == 0 {
				continue
			}
			pkts, perr := rtcp.Unmarshal(buf[:n])
			if perr != nil {
				continue
			}
			want := false
			for _, pk := range pkts {
				switch pk.(type) {
				case *rtcp.PictureLossIndication, *rtcp.FullIntraRequest:
					want = true
				}
			}
			if !want {
				continue
			}
			if time.Since(lastPLI) < 800*time.Millisecond {
				continue
			}
			lastPLI = time.Now()
			waitForScrcpyKeyframe(t)
		}
	}()

	// scrcpy 通道：补发缓存的关键帧放在「连接真正建立之后」，
	// 见下面 OnConnectionStateChange。这里立刻发是无效的：
	// AddTrack 之后 ICE 还没连通，Pion 的 TrackLocalStaticSample
	// 没有活跃 binding，样本会被直接丢弃 —— 实测首轮连接 framesDecoded=0。

	// 音频轨（Opus），失败不影响视频
	at := audioTrack.Load()
	if at == nil {
		candidate, audioErr := webrtc.NewTrackLocalStaticSample(
			webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2, SDPFmtpLine: "minptime=10;useinbandfec=1"},
			"audio", "fncast")
		if audioErr == nil {
			audioTrack.CompareAndSwap(nil, candidate)
			at = audioTrack.Load()
		}
	}
	if at != nil {
		if sender, audioErr := pc.AddTrack(at); audioErr != nil {
			log.Printf("添加音频轨失败: %v", audioErr)
		} else {
			// 2026-12-06：新观众接入后的前 600ms 不推音频包，避免开场爆音/哔哔声。
			audioGateUntil.Store(time.Now().Add(600 * time.Millisecond).UnixMilli())
			go func() {
				buf := make([]byte, 1500)
				for {
					if _, _, err := sender.Read(buf); err != nil {
						return
					}
				}
			}()
		}
	}

	if err := pc.SetRemoteDescription(offer); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	ans, err := pc.CreateAnswer(nil)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	gather := webrtc.GatheringCompletePromise(pc)
	if err := pc.SetLocalDescription(ans); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	var ansBody []byte
	if ticket != "" {
		// 使用原始应答，候选通过同一个已认证的信令入口增量交换。
		ansBody, _ = json.Marshal(map[string]any{"answer": ans, "ticket": ticket})
	} else {
		select {
		case <-gather:
		case <-time.After(6 * time.Second):
		case <-r.Context().Done():
			return
		}
		ansBody, _ = json.Marshal(pc.LocalDescription())
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", strconv.Itoa(len(ansBody)))
	if _, err = w.Write(ansBody); err == nil {
		keepPeer = true
	}
}

func main() {
	// 网关（2026-12-07）：gateway*.go 与 fncast 在同一个 main 包，包里只有 fncast 的
	// main()，gatewayMain() 从来没被调用过 —— 线上 gateway_amd64 一直是 3.9.9 编的旧
	// 二进制，4.0.0 里改过的状态页/自动刷新/PATH 补齐全没生效（用户看到「打开应用先落
	// 一个停住的状态页」）。现在网关随本二进制一起编译，server/gateway_<arch> 是转发壳，
	// 它用 exec -a 把 argv[0] 保持成 gateway_<arch>，所以这里按 argv[0] 认领即可，
	// boot_guard.sh / gw_socket.sh 里按进程名匹配的规则不受影响。
	if len(os.Args) > 1 && (strings.Contains(filepath.Base(os.Args[0]), "gateway_") || os.Args[1] == "gateway") {
		if os.Args[1] == "gateway" {
			os.Args = append([]string{os.Args[0]}, os.Args[2:]...)
		}
		gatewayMain()
		return
	}
	// 先绑定端口，成功后再启动采集。
	// 否则 bind 失败时采集进程已经拉起，会变成孤儿并抢屏（实测黑屏）。
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("监听失败: %v", err)
	}
	videoSendMu.Lock()
	selectVideoLocked(activeTarget())
	videoSendMu.Unlock()
	// 2026-12-17：以下初始化都要调 docker exec / 探测容器，Docker 繁忙（如 GMS 拉取）
	// 时可能耗时数十秒。放到后台执行，HTTP 页面立即开始服务，用户打开云匣不再白屏干等。
	go func() {
		cleanStaleCapture()
		scanLegacyPerfLog() // 只读旧探测结果打一行日志，不做任何改动
		applyPerfProfile()  // 现在只记录建议值，不再改容器分辨率
		detectSize()
	}()
	if os.Getenv("FNCAST_NO_VIDEO") == "1" {
		log.Printf("FNCAST_NO_VIDEO=1：跳过视频采集（仅用于隔离排查音频）")
	} else {
		// 即使启动探测超时也接收稍后恢复的 avd，避免两个编码器长期抢屏。
		go recvScrcpyVideo()
		if os.Getenv("FNCAST_SCRCPY_VIDEO") == "1" {
			log.Printf("采集通道：scrcpy")
			go captureLoopPipe()
		} else if dir := liveDir(); dir != "" && os.Getenv("FNCAST_FILE_CAPTURE") == "1" {
			go captureLoopFile(dir)
		} else {
			go captureLoopPipe()
		}
	}
	go captureWatchdog()
	go captureSupervisor()
	// 4.0.6：匿名安装统计（一台 NAS 计一位用户；离线自动积压并重试补报）
	go rankReporter()
	http.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			handleLoginPost(w, r)
			return
		}
		handleLoginPage(w, r)
	})
	http.HandleFunc("/api/session", requireAuth(handleSessionBind))
	http.HandleFunc("/changepw", requireAuth(handleChangePw))
	http.HandleFunc("/api/access-mode", requireAuth(handleAccessMode))
	http.HandleFunc("/api/devices", requireAuth(handleDevices))
	http.HandleFunc("/api/devices/discover", requireAuth(handleDeviceDiscover))
	http.HandleFunc("/api/devices/connect", requireAuth(handleDeviceConnect))
	http.HandleFunc("/api/devices/select", requireAuth(handleDeviceSelect))
	http.HandleFunc("/api/devices/profile", requireAuth(handleDeviceProfile))
	http.HandleFunc("/api/capabilities", requireAuth(handleCapabilities))
	http.HandleFunc("/api/apps", requireAuth(handleApps))
	http.HandleFunc("/api/logs", requireAuth(handleLogs))
	http.HandleFunc("/api/logs/export", requireAuth(handleLogExport))
	http.HandleFunc("/api/users", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			handleUserCreate(w, r)
			return
		}
		handleUsers(w, r)
	}))
	http.HandleFunc("/api/users/delete", requireAuth(handleUserDelete))
	http.HandleFunc("/api/exec", requireAuth(handleExec))
	http.HandleFunc("/api/group", requireAuth(handleGroup))
	http.HandleFunc("/api/group/selected", requireAuth(handleSelectedGroup))
	http.HandleFunc("/api/rotate", requireAuth(handleRotate))
	http.HandleFunc("/api/fps", requireAuth(handleFPS))
	http.HandleFunc("/api/fps/apply", requireAuth(handleFPSApply))
	http.HandleFunc("/api/stream-settings", requireAuth(handleStreamSettings))
	http.HandleFunc("/api/adaptive", requireAuth(handleAdaptive))
	http.HandleFunc("/api/share", requireAuth(handleShare))
	http.HandleFunc("/api/apps/batch", requireAuth(handleBatchApps))
	http.HandleFunc("/api/layout", requireAuth(handleLayout))
	http.HandleFunc("/api/diagnostics", requireAuth(handleDiagnostics))
	http.HandleFunc("/api/keys", requireAuth(handleAPIKeys))
	http.HandleFunc("/api/keys/action", requireAuth(handleAPIKeyAction))
	http.HandleFunc("/ext/v1/status", requireAPIKey("status:read", handleExtensionStatus))
	http.HandleFunc("/ext/v1/devices", requireAPIKey("devices:read", handleDevices))
	http.HandleFunc("/ext/v1/capabilities", requireAPIKey("devices:read", handleCapabilities))
	http.HandleFunc("/ext/v1/apps", requireAPIKey("apps:read", handleApps))
	http.HandleFunc("/ext/v1/devices/select", requireAPIKey("devices:write", handleExtensionDeviceSelect))
	http.HandleFunc("/ext/v1/control", requireAPIKey("control:write", handleExtensionControl))
	http.HandleFunc("/ext/v1/agent/adb", requireAPIKey("agent:control", handleSelectedActions))
	http.HandleFunc("/ext/v1/apps/action", requireAPIKey("apps:write", handleExtensionAppAction))
	http.HandleFunc("/ext/v1/container/action", requireAPIKey("container:write", handleExtensionContainerAction))
	// AI/CLI 操控 AOSP 系统（只在容器内执行，不碰宿主；见 api_ext_android.go）
	http.HandleFunc("/ext/v1/android/exec", requireAPIKey("exec:write", handleExtensionAndroidExec))
	http.HandleFunc("/ext/v1/android/screenshot", requireAPIKey("screen:read", handleExtensionAndroidScreenshot))
	http.HandleFunc("/ext/v1/android/install", requireAPIKey("exec:write", handleExtensionAndroidInstall))
	http.HandleFunc("/api/control", requireAuth(handleHTTPControl))
	// 2026-12-08：网关取会话的本机接口（回环 + gw_internal.secret 双重校验，不经过口令）
	http.HandleFunc("/internal/gw_session", handleGWInternalSession)
	http.HandleFunc("/api/clipboard", requireAuth(handleClipboard))
	// 4.0.0：首装说明层 / 赞赏层的状态（安装或重装后弹一次说明，升级不弹）
	http.HandleFunc("/api/onboard", requireAuth(handleOnboard))
	// 4.0.6：关于页「你是第几位用户」（只返回序号，不返回任何设备信息）
	http.HandleFunc("/api/user-rank", requireAuth(handleUserRank))
	// 赞赏码图片：编译期内嵌，按需加载，不需要登录态也能取（图片本身不含隐私）
	http.HandleFunc("/payqr.jpg", handlePayQR)
	// PWA：清单与 Service Worker 必须免鉴权（浏览器拉取时不带页面 cookie），
	// 缓存内容只有页面壳和图标，不含任何设备数据。
	http.HandleFunc("/manifest.webmanifest", handlePWAManifest)
	http.HandleFunc("/sw.js", handlePWAServiceWorker)
	// PWA 图标：manifest 与 apple-touch-icon 都指向这里，同样免鉴权。
	http.HandleFunc("/appicon.png", handlePWAAppIcon)
	// 2026-12-07：/stream.mjpg（MJPEG 截屏兼容画面）已下线。
	// 用户实测这条兜底在容器编码异常时只会给一块黑屏并显示「网关兼容模式/就绪」，
	// 掩盖真实故障；现在连不上直接报错，不再提供低帧兜底。
	wsH264 := websocket.Handler(func(ws *websocket.Conn) {
		r := ws.Request()
		handleWebSocketH264(ws, roleOf(r) == "admin" || roleOf(r) == "controller")
	})
	http.HandleFunc("/stream.h264", requireAuth(func(w http.ResponseWriter, r *http.Request) { wsH264.ServeHTTP(w, r) }))
	// 2026-12-07：WebSocket 音频通道（Opus 裸包），配合 /stream.h264 实现局域网直连带声音。
	wsAudio := websocket.Handler(func(ws *websocket.Conn) { handleWebSocketAudio(ws) })
	http.HandleFunc("/stream.audio", requireAuth(func(w http.ResponseWriter, r *http.Request) { wsAudio.ServeHTTP(w, r) }))
	// 音频试听（两种通道同时注入）与编码能力自述，见 audio_probe.go
	http.HandleFunc("/api/audio-test", requireAuth(handleAudioTest))
	http.HandleFunc("/api/media-info", requireAuth(handleMediaInfo))
	http.HandleFunc("/multi/stream.h264", requireAuth(serveMultiH264))
	appStream := websocket.Handler(serveSingleApp)
	http.HandleFunc("/apps/stream.h264", requireAuth(appStream.ServeHTTP))
	http.HandleFunc("/camera/stream.h264", requireAuth(func(w http.ResponseWriter, r *http.Request) { appStream.ServeHTTP(w, r) }))
	http.HandleFunc("/stream.h265", requireAuth(func(w http.ResponseWriter, r *http.Request) { appStream.ServeHTTP(w, r) }))
	http.HandleFunc("/api/files", requireAuth(handleFiles))
	http.HandleFunc("/api/files/mkdir", requireAuth(handleMkdir))
	http.HandleFunc("/api/files/rm", requireAuth(handleRm))
	http.HandleFunc("/api/apk/install", requireAuth(handleAPKInstall))
	http.HandleFunc("/api/file", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			handleFilePut(w, r)
			return
		}
		handleFileGet(w, r)
	}))
	http.HandleFunc("/offer", requireAuth(handleOffer))
	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		videoOK := time.Now().Unix()-lastFrame.Load() <= 5
		procOK := false
		pipeProcs.Range(func(_, v any) bool {
			if pr, ok := v.(*os.Process); ok && pr != nil {
				procOK = true
				return false
			}
			return true
		})
		// 【2026-12-07 修】scrcpy 只在画面变化时才产帧，静止桌面（比如停在主页）几十秒
		// 没有新帧是正常的。旧逻辑只看「5 秒内有帧」，于是静止时 /health 返回 503、
		// 前端就显示「画面服务未响应 / 正在等待首帧」——用户看到的是假故障。
		// 采集通道在供流（scrcpy 已接入）本身就是健康信号。
		scrcpyOK := scrcpyVideoOn.Load()
		audioOK := audioEnabled.Load() && time.Now().Unix()-lastAudio.Load() <= 10
		ok := procOK || videoOK || scrcpyOK || audioEnabled.Load()
		// 【2026-12-10】传输通道必须显式写出来：scrcpy-TCP 模式下画面由 scrcpy
		// 直送网关（/health 的 rx/tx/drop/sps/idr 统计的是旧的 UDP/管道转发），
		// 这几项天然恒为 0。以前没有这个字段，排障时会把「rx=0」误判成「投屏挂了」，
		// 实际页面画面是好的。加 transport + rx_valid 两个字段把语义说清楚。
		transport := "pipe"
		rxValid := true
		if scrcpyOK {
			transport = "scrcpy-tcp"
			// 【2026-12-15 修】以前这里恒写 false，理由是「rx/tx/drop 统计的是旧 UDP」。
			// 实测 scrcpy-TCP 模式下 rx 一直在涨（视频经 18451 进网关），把它标成
			// 无效会让 CLI/Agent/外部监控看到 rx_valid=false 就误判「投屏没数据」。
			// 现在按真实情况给值：TCP 通道在，计数就是有效的。
			rxValid = dbgBytes.Load() > 0
		}
		// capture 的语义是「采集通道在供流」。以前只看 pipe 进程（procOK），
		// scrcpy-TCP 模式下永远 false，外部看到 capture:false 会误判投屏挂了。
		captureOK := procOK || scrcpyOK
		wsN, rtcN := viewerCounts()
		w.Header().Set("Content-Type", "application/json")
		if ok {
			fmt.Fprintf(w, `{"ok":true,"video":%t,"audio":%t,"capture":%t,"fps":%d,"vfps":%d,"rx":%d,"tx":%d,"drop":%d,"sps":%d,"idr":%d,"transport":%q,"rx_valid":%t,"rtc_sent":%d,"rtc_slow":%d,"rtc_drop":%d,"ws_viewers":%d,"rtc_viewers":%d,"ws_sent":%d,"rtc_dur":%d}`,
				videoOK, audioOK, captureOK, curFPS.Load(), scFPSMeas.Load(), dbgBytes.Load(), dbgFrames.Load(), dbgDrops.Load(), dbgSPS.Load(), dbgIDR.Load(), transport, rxValid, rtcSentN.Load(), rtcSlowN.Load(), rtcDropN.Load(), wsN, rtcN, wsSentFrames.Load(), rtcDurMS.Load())
		} else {
			w.WriteHeader(503)
			fmt.Fprintf(w, `{"ok":false,"video":%t,"audio":%t,"capture":%t,"fps":%d,"vfps":%d,"rx":%d,"tx":%d,"drop":%d,"sps":%d,"idr":%d,"transport":%q,"rx_valid":%t,"rtc_sent":%d,"rtc_slow":%d,"rtc_drop":%d,"ws_viewers":%d,"rtc_viewers":%d,"ws_sent":%d,"rtc_dur":%d}`,
				videoOK, audioOK, captureOK, curFPS.Load(), scFPSMeas.Load(), dbgBytes.Load(), dbgFrames.Load(), dbgDrops.Load(), dbgSPS.Load(), dbgIDR.Load(), transport, rxValid, rtcSentN.Load(), rtcSlowN.Load(), rtcDropN.Load(), wsN, rtcN, wsSentFrames.Load(), rtcDurMS.Load())
		}
	})
	http.HandleFunc("/", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimRight(r.URL.Path, "/")
		// 【兜底】飞牛网关在不同版本/不同入口下给的前缀并不固定（/app/yunxia、
		// 直接 /、甚至带别的层级）。这里按「路径后缀」再兜一次接口，
		// 保证 /xxx/offer、/xxx/health 这类请求永远落到真实处理器，
		// 而不是掉进 HTML 兜底让前端 JSON.parse 报「unexpected token <」。
		switch {
		case r.Method == http.MethodPost && strings.HasSuffix(p, "/offer"):
			handleOffer(w, r)
			return
		case strings.HasSuffix(p, "/login") && r.Method == http.MethodPost:
			handleLoginPost(w, r)
			return
		case strings.HasSuffix(p, "/login"):
			handleLoginPage(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		// 页面是内嵌在二进制里的，URL 固定不变。不加这条浏览器会一直用缓存里的
		// 旧版 JS/HTML，导致「服务端已修好、客户端还是旧行为」（表现为黑屏不更新）。
		w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
		w.Header().Set("Pragma", "no-cache")
		w.Header().Set("Expires", "0")
		servers := configuredICEServers(true)
		if servers == nil {
			servers = []webrtc.ICEServer{}
		}
		iceJSON, _ := json.Marshal(servers)
		page := strings.ReplaceAll(consolePage, "__ICON__", appIconData)
		page = strings.ReplaceAll(page, "__WT_CERT_HASH__", getWTCertHash())
		page = strings.ReplaceAll(page, "__VERSION__", VERSION)
		page = strings.Replace(page, "</body>", groupPanel+"</body>", 1)
		io.WriteString(w, strings.ReplaceAll(page, "__FNCAST_STUN_SERVERS__", string(iceJSON)))
	}))
	startHTTPS(withGatewayPrefix(http.DefaultServeMux))
	// 音频：scrcpy 5.1 的音频流统一走 18450（Opus 直写 / AAC 交宿主转 Opus）
	go recvSubmixAudio()
	go aacTranscodePump()
	// 2026-12-07：同一份 AAC 再解一路 48kHz 单声道 PCM，给 WebSocket 音频通道
	// （Firefox 没有 WebCodecs AudioDecoder，Opus 解不出来只能无声）。
	go pcmTranscodePump()
	// 2026-12-07：容器内原生采集器（fncast_audio_aac）实测采到的是全 0 静音
	// （raw 284160 字节里前 64 字节全 00，ffmpeg volumedetect 无有效电平），
	// 且它不在 5.1 链路上。按「全量迁移 5.1」的要求下线，声音改由 scrcpy 的
	// AAC 流经 ADTS 补头 + 宿主 ffmpeg 转 Opus 提供（见 audio_udp.go）。
	log.Printf("fncast-webrtc 监听 %s container=%s size=%s", addr, container, devSizeArg())
	log.Printf("WebRTC 媒体 UDP 端口范围: %s（外网访问需在路由器上映射这一段）", udpRange)
	log.Fatal(http.Serve(ln, withGatewayPrefix(http.DefaultServeMux)))
}
