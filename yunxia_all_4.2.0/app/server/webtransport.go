package main

// 4.0.3：第三条投屏通道 WebTransport（HTTP/3 over QUIC，UDP 18446）。
//
// 定位：WebSocket 低延迟、稳，但基于 TCP，遇到弱网丢包会整条队列队头阻塞；
// WebRTC 有抗丢包和音视频同步，但首次建连、编解码与网关兼容复杂度高、低端机偶发卡顿。
// WebTransport 复用现有 H.264 帧与 PCM/Opus 音频分发，只把“管道”换成 QUIC：
//   · 控制：客户端开一条双向流，4 字节大端长度 + JSON（与 WS 控制指令同一套白名单）；
//   · 视频：服务端开第一条单向流（首字节 'V'），4 字节长度 + 1 字节 flags + 8 字节 PTS + Annex-B；
//   · 音频：服务端开第二条单向流（首字节 'A'），4 字节长度 + 1 字节编码(0x01 Opus / 0x02 PCM) + 数据。
//
// 约束：浏览器只在安全上下文（HTTPS/localhost）提供 WebTransport，且 UDP 18446 需可达；
// 飞牛反代通常只转发 TCP，所以该通道是“可选增强”，默认仍是 WebSocket，失败自动回退。

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
	"github.com/quic-go/webtransport-go"
	"golang.org/x/net/websocket"
)

var wtServerMu sync.RWMutex
var wtServer *webtransport.Server
var wtCertHashMu sync.RWMutex
var wtCertHashB64 string

func getWTCertHash() string {
	wtCertHashMu.RLock()
	defer wtCertHashMu.RUnlock()
	return wtCertHashB64
}

// startWebTransport 在 HTTPS 同一个地址（仅 UDP）启动 HTTP/3 + WebTransport。
// 与 TCP 18446 的 HTTPS 互不冲突；FNCAST_WT_ADDR='-' 可单独关闭第三条通道。
func startWebTransport(handler http.Handler, tlsAddr, certPath, keyPath string) {
	wtAddr := env("FNCAST_WT_ADDR", tlsAddr)
	if wtAddr == "" || wtAddr == "-" {
		log.Printf("WebTransport 已关闭（FNCAST_WT_ADDR=%q）", wtAddr)
		return
	}
	tlsConf := &tls.Config{
		MinVersion: tls.VersionTLS13,
		NextProtos: []string{http3.NextProtoH3},
	}
	// 优先使用 13 天短证书 + serverCertificateHashes，浏览器无需信任自签名根证书；
	// 生成失败时退回 HTTPS 长证书（仍可连，但浏览器证书校验可能拒绝，前端会自动回退）。
	useCert, useKey, hash := certPath, keyPath, ""
	if wc, wk, wh, err := ensureWTCert(varDir()); err == nil {
		useCert, useKey, hash = wc, wk, wh
	} else {
		log.Printf("WebTransport 短证书生成失败，回退 HTTPS 证书: %v", err)
	}
	wtCertHashMu.Lock()
	wtCertHashB64 = hash
	wtCertHashMu.Unlock()

	wtHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isWebTransportUpgrade(r) {
			handleWebTransport(w, r)
			return
		}
		handler.ServeHTTP(w, r)
	})
	h3srv := &http3.Server{
		Addr:       wtAddr,
		Handler:    wtHandler,
		TLSConfig:  tlsConf,
		QUICConfig: &quic.Config{EnableDatagrams: true, EnableStreamResetPartialDelivery: true},
	}
	// 注册 WebTransport 所需的 HTTP/3 设置与 ConnContext（Upgrade 依赖其中的 QUIC 连接）。
	webtransport.ConfigureHTTP3Server(h3srv)
	srv := &webtransport.Server{
		H3: h3srv,
		CheckOrigin: func(r *http.Request) bool {
			o := r.Header.Get("Origin")
			if o == "" {
				return true
			}
			u, err := url.Parse(o)
			if err != nil {
				return false
			}
			host := r.Host
			if h, _, err := net.SplitHostPort(host); err == nil {
				host = h
			}
			host = strings.ToLower(strings.Trim(host, "[]"))
			oh := strings.ToLower(u.Hostname())
			if strings.EqualFold(oh, host) {
				return true
			}
			// 局域网页面（可能是域名入口）改连 NAS 局域网 IP 的 18446 时，Origin 与 Host 不同；
			// 只要目标是本机/局域网地址就放行（会话仍需 ?t= 令牌鉴权）。
			return privateIP(host) || localHostName(host)
		},
	}
	wtServerMu.Lock()
	wtServer = srv
	wtServerMu.Unlock()
	go func() {
		log.Printf("WebTransport(HTTP/3 QUIC) 已监听 udp %s", wtAddr)
		if err := srv.ListenAndServeTLS(useCert, useKey); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("WebTransport 退出: %v", err)
		}
	}()
}

// wtStreamEndpoint 把 WebTransport 多路路径映射到现有的流式处理器，供 /wt/multi、
// /wt/apps、/wt/camera 复用同一套多设备同屏 / 单应用 / 摄像头采集逻辑。
func wtStreamEndpoint(path string) string {
	p := strings.TrimRight(path, "/")
	switch {
	case strings.HasSuffix(p, "/wt/multi"):
		return "multi/stream.h264"
	case strings.HasSuffix(p, "/wt/apps"):
		return "apps/stream.h264"
	case strings.HasSuffix(p, "/wt/camera"):
		return "camera/stream.h264"
	}
	return ""
}

// isWebTransportUpgrade 判断 HTTP/3 请求是否为 WebTransport 会话升级（CONNECT /wt、/wt/multi、/wt/apps、/wt/camera）。
func isWebTransportUpgrade(r *http.Request) bool {
	if r.Method != http.MethodConnect {
		return false
	}
	p := strings.TrimRight(r.URL.Path, "/")
	return p == "/wt" || strings.HasSuffix(p, "/wt") || wtStreamEndpoint(p) != ""
}

// handleWebTransport 承接一次 WebTransport 会话：视频 + 音频 + 控制流。
func handleWebTransport(w http.ResponseWriter, r *http.Request) {
	wtServerMu.RLock()
	srv := wtServer
	wtServerMu.RUnlock()
	if srv == nil {
		http.Error(w, "webtransport disabled", http.StatusServiceUnavailable)
		return
	}
	// 鉴权与 /stream.h264 一致：会话 cookie / Bearer / ?t= 令牌任一有效即可。
	// 注意：WebTransport 连接在浏览器里按同源模式带凭据；经 18445 或 fnOS 网关
	// （65535 /app/yunxia/）打开页面时，到 18446 属跨源，浏览器不会附带 Cookie，
	// 只能靠页面从 localStorage 取的 ?t= 令牌鉴权（2026-12-18 Chrome 实测确认）。
	_, cookieErr := r.Cookie("fncast_sess")
	log.Printf("WebTransport 升级请求: host=%s origin=%q 带Cookie=%v 带令牌=%v", r.Host, r.Header.Get("Origin"), cookieErr == nil, r.URL.Query().Get("t") != "")
	sessInfo, ok := getSession(r)
	if !ok {
		log.Printf("WebTransport 升级被拒: 未登录（%s）", r.RemoteAddr)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	canControl := sessInfo.Role == "admin" || sessInfo.Role == "controller"
	target := r.URL.Query().Get("target")
	audioFmt := r.URL.Query().Get("fmt")
	if wtStreamEndpoint(r.URL.Path) != "" {
		handleWTStreamBridge(w, r, srv, sessInfo)
		return
	}

	wtSess, err := srv.Upgrade(w, r)
	if err != nil {
		log.Printf("WebTransport 升级失败: %v", err)
		return
	}
	defer wtSess.CloseWithError(0, "")

	ctx, cancel := context.WithCancel(wtSess.Context())
	defer cancel()

	ch := addWSVideoViewer()
	defer removeWSVideoViewer(ch)
	log.Printf("WebTransport 视频观众接入（role=%s target=%s audio=%s）", sessInfo.Role, target, audioFmt)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		serveWTVideo(ctx, wtSess, ch)
	}()
	wg.Add(1)
	go func() {
		defer wg.Done()
		serveWTAudio(ctx, wtSess, audioFmt)
	}()

	// 接收客户端打开的双向流作为控制流（每条流内是 4 字节长度 + JSON），允许重连/多条流。
	for {
		str, err := wtSess.AcceptStream(ctx)
		if err != nil {
			break
		}
		go serveWTControl(ctx, str, canControl, target)
	}
	cancel()
	_ = wtSess.CloseWithError(0, "")
	wg.Wait()
}

// handleWTStreamBridge 为多设备同屏 / 单应用投屏 / 摄像头提供 WebTransport 通道：
// 内部通过本机回环 WebSocket 复用现有处理器（多设备同屏每台设备一条采集、
// 单应用独立 scrcpy 虚拟屏、摄像头采集），再把 WS 二进制帧封进服务端单向流 'V'
// （4 字节大端长度 + flags/PTS/Annex-B，与主投屏 WebTransport 完全一致），
// 客户端双向流里的 4 字节长度 + JSON 控制指令原样转成 WS 文本帧。
func handleWTStreamBridge(w http.ResponseWriter, r *http.Request, srv *webtransport.Server, sessInfo session) {
	endpoint := wtStreamEndpoint(r.URL.Path)
	if endpoint == "" {
		http.Error(w, "invalid webtransport endpoint", http.StatusNotFound)
		return
	}
	// 本地 HTTP 服务监听地址（main.addr），桥接只走 127.0.0.1，不暴露额外端口。
	host, port, err := net.SplitHostPort(addr)
	if err != nil || port == "" {
		log.Printf("WebTransport 桥接失败：无法解析本地监听地址 %q: %v", addr, err)
		http.Error(w, "local addr unavailable", http.StatusServiceUnavailable)
		return
	}
	if host == "" || host == "0.0.0.0" || host == "::" || host == "[::]" {
		host = "127.0.0.1"
	}
	localHost := net.JoinHostPort(host, port)
	q := url.Values{}
	for _, k := range []string{"target", "package", "source", "facing", "zoom"} {
		if v := r.URL.Query().Get(k); v != "" {
			q.Set(k, v)
		}
	}
	if t := r.URL.Query().Get("t"); t != "" {
		q.Set("t", t)
	}
	local := "ws://" + localHost + "/" + endpoint
	if enc := q.Encode(); enc != "" {
		local += "?" + enc
	}
	cfg, err := websocket.NewConfig(local, "http://"+localHost)
	if err != nil {
		log.Printf("WebTransport 桥接配置失败: %v", err)
		http.Error(w, "bridge config failed", http.StatusInternalServerError)
		return
	}
	if c, err := r.Cookie("fncast_sess"); err == nil && c != nil {
		cfg.Header.Set("Cookie", "fncast_sess="+c.Value)
	}
	if auth := r.Header.Get("Authorization"); auth != "" {
		cfg.Header.Set("Authorization", auth)
	}
	upstream, err := websocket.DialConfig(cfg)
	if err != nil {
		log.Printf("WebTransport 桥接上游连接失败 endpoint=%s: %v", endpoint, err)
		http.Error(w, "bridge dial failed", http.StatusBadGateway)
		return
	}
	defer upstream.Close()

	wtSess, err := srv.Upgrade(w, r)
	if err != nil {
		log.Printf("WebTransport 多路升级失败 endpoint=%s: %v", endpoint, err)
		return
	}
	defer wtSess.CloseWithError(0, "")
	ctx, cancel := context.WithCancel(wtSess.Context())
	defer cancel()

	stream, err := wtSess.OpenUniStreamSync(ctx)
	if err != nil {
		return
	}
	defer stream.Close()
	if _, err := stream.Write([]byte{'V'}); err != nil {
		return
	}
	log.Printf("WebTransport 多路视频接入 endpoint=%s target=%s package=%s role=%s", endpoint, q.Get("target"), q.Get("package"), sessInfo.Role)

	var upMu sync.Mutex
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer cancel()
		_ = upstream.SetReadDeadline(time.Time{})
		sent := 0
		for {
			var payload []byte
			if err := websocket.Message.Receive(upstream, &payload); err != nil {
				return
			}
			if len(payload) == 0 {
				continue
			}
			msg := make([]byte, 4+len(payload))
			binary.BigEndian.PutUint32(msg[0:4], uint32(len(payload)))
			copy(msg[4:], payload)
			_ = stream.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if _, err := stream.Write(msg); err != nil {
				return
			}
			sent++
			if sent == 1 || sent%300 == 0 {
				log.Printf("WebTransport 多路已写出第 %d 帧 endpoint=%s target=%s", sent, endpoint, q.Get("target"))
			}
		}
	}()

	// 客户端双向控制流：4 字节大端长度 + JSON（单条上限 384KB），转发给上游 WS 文本帧。
	go func() {
		<-ctx.Done()
		_ = upstream.Close()
	}()
	for {
		str, err := wtSess.AcceptStream(ctx)
		if err != nil {
			break
		}
		go func(str *webtransport.Stream) {
			defer str.Close()
			lenBuf := make([]byte, 4)
			for {
				if _, err := io.ReadFull(str, lenBuf); err != nil {
					return
				}
				n := int(binary.BigEndian.Uint32(lenBuf))
				if n <= 0 || n > 384*1024 {
					return
				}
				data := make([]byte, n)
				if _, err := io.ReadFull(str, data); err != nil {
					return
				}
				upMu.Lock()
				serr := websocket.Message.Send(upstream, string(data))
				upMu.Unlock()
				if serr != nil {
					return
				}
			}
		}(str)
	}
	cancel()
	_ = upstream.Close()
	<-done
}

// serveWTVideo 把与 WebSocket 完全相同的 H.264 帧写到服务端单向流 'V'。
func serveWTVideo(ctx context.Context, sess *webtransport.Session, ch chan wsVideoFrame) {
	str, err := sess.OpenUniStreamSync(ctx)
	if err != nil {
		return
	}
	defer str.Close()
	if _, err := str.Write([]byte{'V'}); err != nil {
		return
	}
	sent := 0
	// 复用写缓冲，减少每帧分配；str.Write 同步完成后才会进入下一帧。
	msg := make([]byte, 0, 192*1024)
	for {
		var frame wsVideoFrame
		select {
		case <-ctx.Done():
			return
		case frame = <-ch:
		}
		// 4 字节大端长度（flags+PTS+payload） + 1 字节 flags + 8 字节 PTS + H.264 Annex-B
		n := 1 + 8 + len(frame.data)
		if cap(msg) < 4+n {
			msg = make([]byte, 4+n)
		} else {
			msg = msg[:4+n]
		}
		binary.BigEndian.PutUint32(msg[0:4], uint32(n))
		if frame.keyframe {
			msg[4] = 1
		} else {
			msg[4] = 0
		}
		binary.BigEndian.PutUint64(msg[5:13], frame.ptsUs)
		copy(msg[13:], frame.data)
		_ = str.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if _, err := str.Write(msg); err != nil {
			log.Printf("WebTransport 视频写出失败（已写 %d 帧）: %v", sent, err)
			return
		}
		wsSentFrames.Add(1)
		sent++
		if sent == 1 || sent%300 == 0 {
			log.Printf("WebTransport 视频已写出第 %d 帧（本连接累计，关键帧=%t）", sent, frame.keyframe)
		}
	}
}

// serveWTAudio 把音频包写到服务端第二条单向流 'A'（首字节编码标记与 WS 一致）。
func serveWTAudio(ctx context.Context, sess *webtransport.Session, mode string) {
	str, err := sess.OpenUniStreamSync(ctx)
	if err != nil {
		return
	}
	defer str.Close()
	if _, err := str.Write([]byte{'A'}); err != nil {
		return
	}
	audioBuf := make([]byte, 0, 4096)
	sendPkt := func(kind byte, pkt []byte) error {
		n := 1 + len(pkt)
		if cap(audioBuf) < 4+n {
			audioBuf = make([]byte, 4+n)
		} else {
			audioBuf = audioBuf[:4+n]
		}
		binary.BigEndian.PutUint32(audioBuf[0:4], uint32(n))
		audioBuf[4] = kind
		copy(audioBuf[5:], pkt)
		_ = str.SetWriteDeadline(time.Now().Add(5 * time.Second))
		_, err := str.Write(audioBuf)
		return err
	}
	if mode == "pcm" {
		sub := subscribePCM()
		defer unsubscribePCM(sub)
		for {
			select {
			case <-ctx.Done():
				return
			case pkt := <-sub.ch:
				if err := sendPkt(0x02, pkt); err != nil {
					return
				}
			case <-sub.done:
				return
			}
		}
	}
	sub := subscribeOpus()
	defer unsubscribeOpus(sub)
	for {
		select {
		case <-ctx.Done():
			return
		case pkt := <-sub.ch:
			if err := sendPkt(0x01, pkt); err != nil {
				return
			}
		case <-sub.done:
			return
		}
	}
}

// serveWTControl 处理一条客户端双向控制流：4 字节大端长度 + JSON（单条上限 384KB）。
func serveWTControl(ctx context.Context, str *webtransport.Stream, canControl bool, target string) {
	defer str.Close()
	lenBuf := make([]byte, 4)
	for {
		if _, err := io.ReadFull(str, lenBuf); err != nil {
			return
		}
		n := int(binary.BigEndian.Uint32(lenBuf))
		if n <= 0 || n > 384*1024 {
			// 超限说明流已经失去帧边界，直接断开该控制流（会话仍可继续）
			return
		}
		data := make([]byte, n)
		if _, err := io.ReadFull(str, data); err != nil {
			return
		}
		if !canControl || target != "" && activeTarget() != target {
			continue
		}
		handleControl(data)
		select {
		case <-ctx.Done():
			return
		default:
		}
	}
}

// webTransportStatus 供 /health 或界面探测（UDP 是否已监听）。
func webTransportEnabled() bool {
	wtServerMu.RLock()
	defer wtServerMu.RUnlock()
	return wtServer != nil
}
