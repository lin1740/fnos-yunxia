package main

// 视频：从 fncastavd 收取带长度和时间戳的 H.264 帧（TCP 本地回环）。
//
// 为什么换成 scrcpy 而不是 screenrecord：
//   同一台 A8-7500 实测，screenrecord 端到端 16fps，scrcpy(VirtualDisplay+编码器直出)
//   全程滑动 27fps，快 70%。差别在 screenrecord 外面套了 MPEG4Writer 封装层，
//   把编码管线拖住了；scrcpy 是 Surface 直出编码器，少了这一层。
//   适合 30~40fps 的持续视频帧传输。
//
// 采集通道由守护进程选择，主屏和局域网目标共用下发逻辑。

import (
	"encoding/binary"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
)

const scrcpyVideoAddr = "127.0.0.1:18451"

// 采集侧真实帧率：统计 fncastavd 送进来的帧数（每帧一次），每秒采样一次。
// 用途：health 里的 fps 字段只统计 screenrecord 路径，scrcpy 通道下恒为 0，
// 排障时看不出到底是「编码器只出 20 帧」还是「浏览器解码慢」。
var (
	scFramesN atomic.Int64
	scFPSMeas atomic.Int64
	scFrameT0 atomic.Int64
)

func init() {
	scFrameT0.Store(time.Now().Unix())
	go func() {
		prev := int64(0)
		for {
			time.Sleep(time.Second)
			n := scFramesN.Load()
			scFPSMeas.Store(n - prev)
			prev = n
		}
	}()
}

// scrcpyVideoOn 标记 scrcpy 视频通道正在供流，screenrecord 回退据此让路。
var scrcpyVideoOn atomic.Bool

// 缓存最近的关键帧数据，供新观众接入时补发。
//
// 为什么必须缓存：没观众时 track 是 nil，帧会被直接丢弃 —— 包括流开头那个
// 含 SPS/PPS/IDR 的完整帧。浏览器连上后只能收到 P 帧，没有解码参数、没有关键帧，
// 结果就是「媒体轨有 video:live，但 videoWidth=0、一帧都解不出」。
// screenrecord 模式之所以没暴露这个问题，是因为新观众接入时 restartCapture
// 会把采集重启、流从头再来一遍；scrcpy 不重启，所以必须自己补发。

var (
	videoTarget  = localTarget // 受 videoSendMu 保护
	sourceEpoch  atomic.Uint64
	remoteTarget atomic.Bool
	localScrcpy  net.Conn
)

func clearFramesLocked() {
	videoGroup, videoParam, videoGroupBytes = nil, nil, 0
	// 参数集一并作废：分辨率或编码器变了以后，绝不能把旧参数集回放给新观众。
	lastKeyGroup, lastKeyHas = nil, false
	for t := range videoViewers {
		drainRTCLocked(t)
		videoViewers[t] = false
	}
	for ch := range wsVideoViewers {
		drainWSLocked(ch)
		wsVideoViewers[ch] = true
	}
	lastFrame.Store(0)
}
func selectVideoLocked(target string) {
	if target == videoTarget {
		return
	}
	for ws, closeScreen := range pinnedScreens {
		closeScreen()
		delete(pinnedScreens, ws)
	}
	videoTarget = target
	sourceEpoch.Add(1)
	remoteTarget.Store(target != localTarget)
	clearFramesLocked()
	scrcpyVideoOn.Store(!remoteTarget.Load() && localScrcpy != nil)
	if scrcpyVideoOn.Load() {
		go recoverVideo("切回容器")
	}
}

func recvScrcpyVideo() {
	for {
		ln, err := net.Listen("tcp", scrcpyVideoAddr)
		if err != nil {
			log.Printf("视频接收监听失败: %v", err)
			time.Sleep(3 * time.Second)
			continue
		}
		log.Printf("视频接收已就绪（TCP %s）", scrcpyVideoAddr)
		for {
			conn, err := ln.Accept()
			if err != nil {
				break
			}
			go serveScrcpyVideo(conn)
		}
		ln.Close()
		time.Sleep(2 * time.Second)
	}
}

func serveScrcpyVideo(conn net.Conn) {
	// 切到其他设备时仍排空本地 socket，避免 avd 反复重启和旧帧串屏。
	videoSendMu.Lock()
	old := localScrcpy
	localScrcpy = conn
	if !remoteTarget.Load() {
		clearFramesLocked()
		scrcpyVideoOn.Store(true)
	}
	videoSendMu.Unlock()
	if old != nil {
		old.Close()
	}
	// scrcpy 真的连上来了就立刻停掉 screenrecord：
	// 两者抢同一块屏幕时 scrcpy 帧率会掉到个位数，而且 screenrecord 一旦抢到屏，
	// scrcpy 就再也拉不回来（TERM 后重启必 Aborted）。
	// 用 -x 精确匹配进程名，不用 -f（-f 会匹配到执行它的 sh 自己）。
	go func() {
		_ = cmdRunTimeout(3*time.Second, dockerBin(), "exec", "-u", "0", container,
			"pkill", "-9", "-x", "screenrecord")
		log.Printf("已停用 screenrecord，画面交给 scrcpy")
	}()
	defer func() {
		conn.Close()
		videoSendMu.Lock()
		if localScrcpy == conn {
			localScrcpy = nil
			if !remoteTarget.Load() {
				clearFramesLocked()
			}
			scrcpyVideoOn.Store(false)
		}
		videoSendMu.Unlock()
	}()
	log.Printf("scrcpy 视频通道已接入")
	noteCaptureReconnected()
	startIdleKeyRefresh()
	var header [12]byte
	var previousPTS uint64
	for {
		if _, err := io.ReadFull(conn, header[:]); err != nil {
			return
		}
		flags := binary.BigEndian.Uint64(header[:8])
		size := binary.BigEndian.Uint32(header[8:])
		if size == 0 {
			continue
		}
		if size > 8<<20 {
			return
		}
		frame := make([]byte, size)
		if _, err := io.ReadFull(conn, frame); err != nil {
			return
		}
		pts := flags & ((1 << 61) - 1)
		duration := time.Second / 30
		if previousPTS != 0 && pts > previousPTS && pts-previousPTS <= 500000 {
			duration = time.Duration(pts-previousPTS) * time.Microsecond
		}
		previousPTS = pts
		publishSourceFrame(media.Sample{Data: frame, Duration: duration}, flags&(1<<62) != 0, 0, conn)
	}
}

var (
	videoSendMu     sync.Mutex
	rtcQueues       = make(map[*webrtc.TrackLocalStaticSample]chan media.Sample)
	videoViewers    = make(map[*webrtc.TrackLocalStaticSample]bool)
	wsVideoViewers  = make(map[chan wsVideoFrame]bool) // true 表示等待可独立解码的帧
	videoGroup      []media.Sample
	videoGroupBytes int
	lastKeyGroup    []media.Sample // 最近一份「参数集 + 关键帧」，专供晚加入的观众回放
	lastKeySample   media.Sample
	lastKeyHas      bool
	// WebRTC 发送侧计数：排障用。rtcSent 是写进轨道的帧数，rtcSlow 是单帧写入
	// 超过 40ms（说明拥塞/发送端被限速），rtcDrop 是因队列堆积而整组丢弃的次数。
	rtcSentN atomic.Uint64
	rtcDurMS atomic.Uint64 // RTC 写出帧的 Duration 累计（毫秒），/health 用于核对「RTP 时钟 vs 真实时间」
	rtcSlowN atomic.Uint64
	rtcDropN atomic.Uint64
)

// wsVideoFrame 是浏览器 WebSocket/WebCodecs 路径使用的最小帧结构。
// 它与 WebRTC 共用同一份 scrcpy H.264 数据，不会再启动一套采集或编码器。
type wsVideoFrame struct {
	data     []byte
	keyframe bool
	ptsUs    uint64
}

func publishSourceFrame(sample media.Sample, keyframe bool, epoch uint64, source net.Conn) {
	videoSendMu.Lock()
	defer videoSendMu.Unlock()
	if source != nil {
		if source != localScrcpy || remoteTarget.Load() {
			return
		}
		scFramesN.Add(1)
	} else if epoch != sourceEpoch.Load() || scrcpyVideoOn.Load() {
		return
	}
	lastFrame.Store(time.Now().Unix())
	frameWakeAt.Store(time.Now().UnixNano())
	frameWakeSeq.Add(1)
	frameCount.Add(1)
	// 2026-12-15：scrcpy 读循环复用同一块缓冲区，WebSocket 广播时本来就拷贝，
	// 而 WebRTC 队列和 lastKeyGroup 是「先入队、稍后才写」，直接引用会被下一帧
	// 覆写成花屏/无法解码——实测服务端 26fps 全写出、浏览器只认到 1 帧。
	// 这里统一拷贝一次，后面所有队列、快照、回放都拿独立副本。
	sample.Data = append([]byte(nil), sample.Data...)
	publishGroupLocked(sample, keyframe)
	for track, ready := range videoViewers {
		if keyframe && (!ready || len(rtcQueues[track]) > 2) {
			videoViewers[track] = replayLocked(track)
		} else if ready {
			select {
			case rtcQueues[track] <- sample:
			default:
				// 【4.1.0 回退 4.0.8 的停顿改动】队列满时只丢最老一帧、继续送最新帧，
				// 保持画面连续；4.0.8 改成整队排空等关键帧后，弱网抖动一次就整屏冻结，体感明显更卡。
				select {
				case <-rtcQueues[track]:
				default:
				}
				select {
				case rtcQueues[track] <- sample:
				default:
				}
				rtcDropN.Add(1)
			}
		}
	}
	broadcastWSLocked(sample.Data, keyframe)
}

// videoParam 缓存最近看到的 SPS/PPS（最多 2 帧）。
// 2026-12-06：screenrecord 只在流开头吐一次参数集，而且通常在 IDR 之前单独成帧；
// 原来的缓存逻辑在 IDR 处整组清空，新观众拿到的组里没有 SPS/PPS，一帧都解不出来。
var videoParam []media.Sample

// publishGroupLocked 维护「最近一个关键帧组」缓存（调用方必须已持有 videoSendMu）。
// 新观众接入时靠它补发 SPS/PPS/IDR，否则只能收到 P 帧、一帧都解不出来。
func publishGroupLocked(sample media.Sample, keyframe bool) {
	// 仅提取参数 NAL，不能把上一个 IDR（甚至旧分辨率画面）一起缓存。
	parameters := dataHasNAL(sample.Data, 7) || dataHasNAL(sample.Data, 8)
	if parameters {
		saveParameters(sample)
	}
	if keyframe {
		videoGroup, videoGroupBytes = nil, 0
		for _, p := range videoParam {
			if dataHasNAL(sample.Data, p.Data[4]&31) {
				continue
			}
			videoGroupBytes += len(p.Data)
			videoGroup = append(videoGroup, p)
		}
	}
	// 关键帧 + 参数集单独留一份：静止画面时 videoGroup 会因为「只保留 4 包」被清空，
	// 晚加入的观众就再也拿不到一份完整的起始帧，只能靠重建采集硬凑（3 秒以上）。
	// 这份 lastKeyGroup 只在新关键帧或参数变化时替换，始终可解码。
	if keyframe || parameters {
		if keyframe {
			lastKeySample, lastKeyHas = sample, true
		}
		if lastKeyHas {
			lastKeyGroup = nil
			for _, p := range videoParam {
				if dataHasNAL(lastKeySample.Data, p.Data[4]&31) {
					continue
				}
				lastKeyGroup = append(lastKeyGroup, p)
			}
			lastKeyGroup = append(lastKeyGroup, lastKeySample)
		}
	}
	// 只保留连续、可从 IDR 解到当前帧的短序列。含参数总计最多 4 包，
	// 给两种协议的发送队列留余量。参数变化、缺帧或超限时整组作废。
	if !keyframe {
		if len(videoGroup) == 0 {
			return
		}
		if parameters || !dataHasNAL(sample.Data, 1) {
			videoGroup, videoGroupBytes = nil, 0
			return
		}
	}
	if len(videoGroup) >= 4 || videoGroupBytes+len(sample.Data) > 4<<20 {
		videoGroup, videoGroupBytes = nil, 0
		return
	}
	videoGroupBytes += len(sample.Data)
	videoGroup = append(videoGroup, sample)
	// 拿到可解码的关键帧组就说明恢复成功，清掉失败计数（见 requestFreshScrcpyKeyframe）。
	if keyframe && validVideoGroupLocked() {
		keyframeSerial.Add(1)
		keyframeRecoveryFails.Store(0)
	}
}

// broadcastWSLocked 把一帧 Annex-B H.264 广播给所有 WebSocket 观众（调用方必须已持有 videoSendMu）。
// 2026-12-06：以前只有 scrcpy 通道会调这里，screenrecord 回退时帧只写 WebRTC 轨，
// 于是 WebSocket 投屏「连上了但一帧都没有」——不管哪个 AOSP 版本都一样。
// 现在两条采集通道共用这一份广播。
func broadcastWSLocked(data []byte, keyframe bool) {
	if len(wsVideoViewers) == 0 {
		return
	}
	frame := wsVideoFrame{
		data: append([]byte(nil), data...), keyframe: keyframe,
		ptsUs: uint64(time.Now().UnixMicro()),
	}
	for ch, waiting := range wsVideoViewers {
		if keyframe && (waiting || len(ch) > 3) && validVideoGroupLocked() {
			drainWSLocked(ch)
			if enqueueGroupLocked(ch) {
				wsVideoViewers[ch] = false
			} else {
				wsVideoViewers[ch] = true
			}
			markWSWaitingLocked()
			continue
		}
		if waiting {
			continue
		}
		select {
		case ch <- frame:
		default:
			// 过载后等待下一组完整参数和 IDR，不发送残缺的预测帧链。
			drainWSLocked(ch)
			wsVideoViewers[ch] = true
			markWSWaitingLocked()
			go recoverVideo("慢连接等待新画面")
		}
	}
}

// wsWaitSince 记录「有观众在等可解码首帧」的起始时间（毫秒，0 表示没人等）。
// 只在 videoSendMu 保护下更新。
var wsWaitSince atomic.Int64

// wsSentFrames 统计真正写进 WebSocket 的视频帧数，用于区分
// 「服务端没发」和「浏览器收到了但没解码/没显示」。
var wsSentFrames atomic.Int64

// markWSWaitingLocked 重新算一遍是否还有等待中的观众：有就记下开始等待的时刻，
// 没有就清零。调用方必须已持有 videoSendMu。
func markWSWaitingLocked() {
	still := false
	for _, w := range wsVideoViewers {
		if w {
			still = true
			break
		}
	}
	if still {
		wsWaitSince.CompareAndSwap(0, time.Now().UnixMilli())
	} else {
		wsWaitSince.Store(0)
	}
}

var wsWatchOnce sync.Once

// wsHealTries 记录同一段「等待首帧」里已经重建过几次采集。
// 2026-12-15（虚拟机实测）：浏览器拿不到可绘制帧时 wsWaitSince 会一直非 0，
// 旧逻辑每 12 秒写一次 capture.restart，采集被无限重建（日志里 20:46-20:56
// 每隔十几秒「投屏设置已变化，重新建立采集」+「Terminated」），画面反而更卡。
// 这里给每段等待设上限 3 次、退避 12/25/45 秒，重建到头就停手等下一次重连。
var wsHealTries atomic.Int32

// 画面静止后的「最终帧刷新」。
// 2026-12-16 虚拟机实测：动画期间帧率高，浏览器端（尤其 WebRTC 原生 video）会丢弃/来不及
// 解码最后几帧；而 scrcpy 在画面静止后不再吐帧，浏览器就一直定格在动画中间帧
// （用户看到的就是「拉丝 / 画面又这样」，同时 adb 抓设备真屏早已是正常桌面）。
// 这里在画面静止 450ms 后向设备要一次 reset-video（重新出一个 IDR），把最终画面再送一遍，
// 所有观看者（WebSocket / WebRTC）都能落到正确的最后一帧。同一次静止只刷新一次，
// reset 后若没有新帧（编码器无输出）也不再重试，等下一次画面变化再触发。
var (
	idleRefreshOnce sync.Once
	frameWakeSeq    atomic.Uint64
	frameWakeAt     atomic.Int64
)

func startIdleKeyRefresh() {
	idleRefreshOnce.Do(func() {
		go func() {
			t := time.NewTicker(200 * time.Millisecond)
			defer t.Stop()
			var refreshedSeq, resetSeq, seenSeq uint64
			var resetPending bool
			var resetAt time.Time
			var burstFrames int
			for range t.C {
				if !scrcpyVideoOn.Load() || remoteTarget.Load() {
					continue
				}
				seq := frameWakeSeq.Load()
				if seq == 0 {
					continue
				}
				if seq != seenSeq {
					burstFrames += int(seq - seenSeq)
					seenSeq = seq
				}
				if resetPending {
					if seq != resetSeq {
						// reset-video 换来了新帧；等这波帧落定后把它记为「已刷新的最终帧」。
						if time.Since(time.Unix(0, frameWakeAt.Load())) >= 350*time.Millisecond {
							refreshedSeq = seq
							burstFrames = 0
							resetPending = false
						}
						continue
					}
					if time.Since(resetAt) < 2*time.Second {
						continue
					}
					// 2 秒都没有新帧：编码器没有响应 reset-video，本次静止不再重试。
					refreshedSeq = seq
					burstFrames = 0
					resetPending = false
					continue
				}
				if seq == refreshedSeq {
					continue
				}
				// 2026-12-17：单帧变化（最常见的是状态栏分钟跳变）不重启编码器；
				// 只有真正产生过一段动画（≥3 帧）才做最终帧刷新，避免每分钟一次 reset-video。
				if burstFrames < 3 {
					refreshedSeq = seq
					burstFrames = 0
					continue
				}
				at := frameWakeAt.Load()
				if at == 0 || time.Since(time.Unix(0, at)) < 450*time.Millisecond {
					continue
				}
				videoSendMu.Lock()
				watching := len(videoViewers) > 0 || len(wsVideoViewers) > 0
				videoSendMu.Unlock()
				if !watching {
					continue
				}
				resetSeq = seq
				resetPending = true
				resetAt = time.Now()
				if ctrlSend("reset-video") {
					log.Printf("画面已静止，补发关键帧刷新最终画面")
				}
			}
		}()
	})
}

// startWSWatchdog 守着「观众在等首帧」这件事。
// 2026-12-15 实测：scrcpy 复用编码器时，reset-video 经常要不来新的 IDR，
// 观众就被永久挂在 waiting 状态——页面显示「已连接 · WebSocket」、接收/解码/显示
// 全是 0/0/0，服务端 /health 的 fps 却正常。以前只靠 recoverVideo 那条链，
// 失败三次后被限流 60 秒，等于一直卡住。这里加一条独立兜底：等超过 2.5 秒
// 直接重建采集（新连接必然带 SPS/PPS+IDR），最少间隔 12 秒，避免抖动。
func startWSWatchdog() {
	wsWatchOnce.Do(func() {
		go func() {
			t := time.NewTicker(time.Second)
			defer t.Stop()
			for range t.C {
				since := wsWaitSince.Load()
				if since == 0 {
					wsHealTries.Store(0)
					continue
				}
				if !scrcpyVideoOn.Load() || remoteTarget.Load() {
					continue
				}
				nowMs := time.Now().UnixMilli()
				if nowMs-since < 2500 {
					continue
				}
				tries := wsHealTries.Load()
				if tries >= 3 {
					continue
				}
				// 退避：第 1 次 12s、第 2 次 25s、第 3 次 45s
				gaps := [3]int64{12, 25, 45}
				gap := gaps[tries]
				now, old := time.Now().Unix(), lastRestart.Load()
				if now-old < gap {
					continue
				}
				if !lastRestart.CompareAndSwap(old, now) {
					continue
				}
				n := wsHealTries.Add(1)
				wsWaitSince.Store(nowMs)
				dir := filepath.Dir(streamSettingsPath())
				path := filepath.Join(dir, "capture.restart")
				if err := os.WriteFile(path, []byte("ws-wait-keyframe\n"), 0600); err != nil {
					log.Printf("WS 首帧兜底: 写 %s 失败: %v", path, err)
					continue
				}
				if n >= 3 {
					log.Printf("WS 观众等待首帧超过 2.5 秒，第 %d 次（上限）重建采集；再等不到就停手，等观众重连", n)
				} else {
					log.Printf("WS 观众等待首帧超过 2.5 秒，第 %d 次重建采集以拿关键帧", n)
				}
			}
		}()
	})
}

func saveParameters(s media.Sample) {
	data := s.Data
	for i := 0; i+3 < len(data); {
		if data[i] != 0 || data[i+1] != 0 || data[i+2] != 1 {
			i++
			continue
		}
		start := i + 3
		kind := data[start] & 31
		i = start + 1
		if kind != 7 && kind != 8 {
			continue
		}
		for i+3 <= len(data) && !(data[i] == 0 && data[i+1] == 0 && data[i+2] == 1) {
			i++
		}
		end := i
		if i+3 > len(data) {
			end = len(data)
		}
		for end > start && data[end-1] == 0 {
			end--
		}
		param := media.Sample{Data: append([]byte{0, 0, 0, 1}, data[start:end]...), Duration: time.Microsecond * 100}
		if kind == 7 {
			videoParam = []media.Sample{param}
		} else if len(videoParam) > 0 {
			videoParam = append(videoParam[:1], param)
		}
	}
}
func drainWSLocked(ch chan wsVideoFrame) {
	for {
		select {
		case <-ch:
		default:
			return
		}
	}
}
func enqueueGroupLocked(ch chan wsVideoFrame) bool {
	start := uint64(time.Now().UnixMicro()) - uint64(len(videoGroup))
	// 2026-12-15：晚加入的观众可能从头到尾没收到过 SPS/PPS（参数集只在采集端
	// 建流时发一次），缺了它浏览器就配不出解码器，表现是「连上了、等两三秒没画面，
	// 然后采集被重建一次才出图」。videoGroup 里没有参数集时，退回用留存的完整
	// 关键帧组回放，保证第一个包一定是 SPS+PPS+IDR。
	if !groupHasNAL(7) || !groupHasNAL(8) || !groupHasNAL(5) {
		return enqueueLastKeyLocked(ch, start)
	}
	if !groupHasNAL(7) || !groupHasNAL(8) {
		for _, p := range videoParam {
			if !trySendWS(ch, wsVideoFrame{data: p.Data, keyframe: false, ptsUs: start}) {
				return false
			}
			start++
		}
	}
	for i, s := range videoGroup {
		if !trySendWS(ch, wsVideoFrame{data: s.Data, keyframe: frameHasIDR(s.Data), ptsUs: start + uint64(i)}) {
			return false
		}
	}
	return true
}

func enqueueLastKeyLocked(ch chan wsVideoFrame, start uint64) bool {
	for i, s := range lastKeyGroup {
		if !trySendWS(ch, wsVideoFrame{data: s.Data, keyframe: frameHasIDR(s.Data), ptsUs: start + uint64(i)}) {
			return false
		}
	}
	return true
}

// trySendWS 非阻塞入队。
// 2026-12-15：以前这里是 ch <- ...，队列满时会一直阻塞——而调用方都持有
// videoSendMu，等于把整条广播链路锁死：服务端 /health 看着有帧率，页面却一帧
// 都收不到。现在满了就返回 false，由调用方决定「重新等关键帧」。
func trySendWS(ch chan wsVideoFrame, f wsVideoFrame) bool {
	select {
	case ch <- f:
		return true
	default:
		return false
	}
}

// dataHasNAL 判断一段 Annex-B 数据里是否含指定类型的 NAL（如 7=SPS、8=PPS、5=IDR）。
func dataHasNAL(b []byte, want byte) bool {
	for i := 0; i+3 <= len(b); {
		if b[i] == 0 && b[i+1] == 0 && b[i+2] == 1 {
			if i+3 < len(b) && b[i+3]&0x1f == want {
				return true
			}
			i += 3
			continue
		}
		if i+4 <= len(b) && b[i] == 0 && b[i+1] == 0 && b[i+2] == 0 && b[i+3] == 1 {
			if i+4 < len(b) && b[i+4]&0x1f == want {
				return true
			}
			i += 4
			continue
		}
		i++
	}
	return false
}

// frameHasIDR 判断一帧 Annex-B 数据里是否含 IDR(5)，用于给 WebSocket 观众标关键帧。
func frameHasIDR(b []byte) bool { return dataHasNAL(b, 5) }

// 2026-12-17：连接投屏时若设备已自动息屏，scrcpy 采集不会出帧，页面表现为
// 「已连接 + fps 0 + 全黑」。新观众接入时立即异步唤醒一次（不阻塞首帧），
// 常亮超时由 keep_awake.sh 在看护巡检中维持。
var (
	wakeScreenMu sync.Mutex
	lastWakeAt   time.Time
)

func wakeScreenSoon() {
	wakeScreenMu.Lock()
	if time.Since(lastWakeAt) < 2*time.Second {
		wakeScreenMu.Unlock()
		return
	}
	lastWakeAt = time.Now()
	wakeScreenMu.Unlock()
	go func() {
		_, _ = targetOutputTimeout(3*time.Second, "input", "keyevent", "224")
		_, _ = targetOutputTimeout(3*time.Second, "wm", "dismiss-keyguard")
	}()
}

func addWSVideoViewer() chan wsVideoFrame {
	// 容量覆盖参数和关键帧，慢客户端超限后等新 IDR。
	ch := make(chan wsVideoFrame, 24)
	wakeScreenSoon()
	startWSWatchdog()
	videoSendMu.Lock()
	if validVideoGroupLocked() && enqueueGroupLocked(ch) {
		wsVideoViewers[ch] = false
	} else {
		wsVideoViewers[ch] = true
		go recoverVideo("WebSocket 新连接等待首帧")
	}
	markWSWaitingLocked()
	videoSendMu.Unlock()
	return ch
}

func removeWSVideoViewer(ch chan wsVideoFrame) {
	videoSendMu.Lock()
	delete(wsVideoViewers, ch)
	markWSWaitingLocked()
	videoSendMu.Unlock()
}

func groupHasNAL(want byte) bool {
	for _, sample := range videoGroup {
		b := sample.Data
		for i := 0; i+4 < len(b); i++ {
			start := 0
			if b[i] == 0 && b[i+1] == 0 && b[i+2] == 1 {
				start = i + 3
			}
			if i+4 < len(b) && b[i] == 0 && b[i+1] == 0 && b[i+2] == 0 && b[i+3] == 1 {
				start = i + 4
			}
			if start > 0 && start < len(b) && b[start]&0x1f == want {
				return true
			}
		}
	}
	return false
}

// 缓存必须同时含 SPS、PPS 和 IDR；仅“非空”不足以保证浏览器能够解码首帧。
func samplesHaveNAL(list []media.Sample, want byte) bool {
	for _, sample := range list {
		if dataHasNAL(sample.Data, want) {
			return true
		}
	}
	return false
}
func groupHasNALIn(list []media.Sample, want byte) bool { return samplesHaveNAL(list, want) }

func validVideoGroupLocked() bool {
	if len(videoGroup) > 0 && groupHasNAL(7) && groupHasNAL(8) && groupHasNAL(5) {
		return true
	}
	return lastKeyHas && samplesHaveNAL(lastKeyGroup, 7) && samplesHaveNAL(lastKeyGroup, 8) && samplesHaveNAL(lastKeyGroup, 5)
}

var lastKeyframeRecovery atomic.Int64
var lastPLIProbe atomic.Int64
var keyframeSerial atomic.Uint64
var recoveryScheduled atomic.Bool

// keyframeRecoveryFails 连续「请求重建采集」但关键帧组仍不可用的次数。
// 2026-12-07：现场出现过 19 次采集重建 / 13 次通道重连——每次重建都会把
// scrcpy 控制通道一起断开 5 秒，用户看到的就是「划不动、划了没反应」。
// 重建治不了的情况（例如参数集格式不对）必须停下来，不能自己打自己。
var keyframeRecoveryFails atomic.Int32

func waitingForPictureLocked() bool {
	for _, ready := range videoViewers {
		if !ready {
			return true
		}
	}
	for _, waiting := range wsVideoViewers {
		if waiting {
			return true
		}
	}
	return false
}

// viewerCounts 返回当前两条通道的观众数，供 /health 排障用：
// 页面显示「已连接」但这里是 0，说明前端 socket 早就断了只是没刷新状态。
func viewerCounts() (ws, rtc int) {
	videoSendMu.Lock()
	ws = len(wsVideoViewers)
	rtc = len(videoViewers)
	videoSendMu.Unlock()
	return ws, rtc
}

func recoverVideo(reason string) {
	epoch := sourceEpoch.Load()
	time.Sleep(85 * time.Millisecond)
	videoSendMu.Lock()
	need := epoch == sourceEpoch.Load() && waitingForPictureLocked()
	videoSendMu.Unlock()
	if !need {
		return
	}
	if scrcpyVideoOn.Load() {
		requestFreshScrcpyKeyframe(reason)
		return
	}
	// 静止的管道不会自然产生新 IDR。给并发连接共用一次刷新机会。
	for i := 0; i < 12; i++ {
		videoSendMu.Lock()
		pending := epoch == sourceEpoch.Load() && !scrcpyVideoOn.Load() && waitingForPictureLocked()
		videoSendMu.Unlock()
		if !pending {
			return
		}
		now, old := time.Now().Unix(), lastRestart.Load()
		if now-lastFrame.Load() >= 1 && now-old >= 5 && lastRestart.CompareAndSwap(old, now) {
			restartCapture(reason)
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
}

func requestFreshScrcpyKeyframe(reason string) {
	now := time.Now().UnixMilli()
	old := lastKeyframeRecovery.Load()
	if keyframeRecoveryFails.Load() >= 3 && now-old < 60000 && now >= old {
		return
	}
	if elapsed := now - old; elapsed >= 0 && elapsed < 2000 {
		if recoveryScheduled.CompareAndSwap(false, true) {
			time.AfterFunc(time.Duration(2000-elapsed)*time.Millisecond, func() {
				recoveryScheduled.Store(false)
				recoverVideo(reason)
			})
		}
		return
	}
	if !lastKeyframeRecovery.CompareAndSwap(old, now) {
		return
	}
	videoSendMu.Lock()
	if !waitingForPictureLocked() || !scrcpyVideoOn.Load() || localScrcpy == nil || remoteTarget.Load() {
		videoSendMu.Unlock()
		lastKeyframeRecovery.CompareAndSwap(now, old)
		return
	}
	keyframeRecoveryFails.Add(1)
	epoch, serial, source := sourceEpoch.Load(), keyframeSerial.Load(), localScrcpy
	videoSendMu.Unlock()
	// 先请求编码器发新关键帧。控制通道切换中也给正在到达的画面留时间。
	if ctrlSend("reset-video") {
		log.Printf("已请求编码器补发关键帧：%s", reason)
		time.Sleep(2 * time.Second)
	} else {
		time.Sleep(1100 * time.Millisecond)
	}
	videoSendMu.Lock()
	pending := waitingForPictureLocked() && epoch == sourceEpoch.Load() && scrcpyVideoOn.Load() &&
		localScrcpy == source && keyframeSerial.Load() == serial && lastKeyframeRecovery.Load() == now
	videoSendMu.Unlock()
	if !pending || remoteTarget.Load() {
		return
	}
	dir := filepath.Dir(streamSettingsPath())
	if err := os.WriteFile(filepath.Join(dir, "capture.restart"), []byte("first-frame-recovery\n"), 0600); err != nil {
		log.Printf("请求首帧恢复失败: %v", err)
		return
	}
	log.Printf("关键帧缓存不可解码，已请求重建采集: %s", reason)
}

func startScrcpyViewer(track *webrtc.TrackLocalStaticSample) bool {
	videoSendMu.Lock()
	defer videoSendMu.Unlock()
	if _, exists := videoViewers[track]; exists {
		return videoViewers[track]
	}
	videoViewers[track] = false
	wakeScreenSoon()
	if !validVideoGroupLocked() {
		go recoverVideo("新连接等待首帧")
		return false
	}
	ok := replayLocked(track)
	videoViewers[track] = ok
	if ok {
		// 2026-12-18：服务端 Connected 可能早于浏览器接收端/解码器就绪，首包偶发被丢，
		// 浏览器要等约 3 秒才发 PLI 补帧（实测 WS→RTC 固定 3.07 秒出首帧）。
		// 首次回放后短延迟再补一次关键帧，静止桌面（videoGroup 为空）成本极低。
		time.AfterFunc(220*time.Millisecond, func() {
			videoSendMu.Lock()
			defer videoSendMu.Unlock()
			if _, exists := videoViewers[track]; !exists || !scrcpyVideoOn.Load() || !validVideoGroupLocked() {
				return
			}
			if len(videoGroup) > 0 {
				return
			}
			videoViewers[track] = replayLocked(track)
		})
	}
	return videoViewers[track]
}

// 每个接收端独立发送；网络写入不得占用全局采集锁。
func drainRTCLocked(track *webrtc.TrackLocalStaticSample) {
	q := rtcQueues[track]
	for {
		select {
		case <-q:
		default:
			return
		}
	}
}

// 2026-12-19：改回「发送端墙钟间隔」，但去掉旧的 12ms 下限（它才是之前时钟跑快的元凶）。
// 实测 scrcpy 在静态/低帧率场景下 PTS 仍按 ~30fps 递增：实际 16fps 时每帧 PTS 只走
// 35ms，RTP 时钟只有真实时间的 0.56 倍，Chrome 抖动缓冲一路攒到 400~800ms 并大量丢帧
// （WebRTC 比 WebSocket/WebTransport 明显更卡的根因）。按两次实际写入的墙钟间隔推进
// RTP 时间戳，累计与真实时间一致；只用 1ms 下限吸收同毫秒连写，静止后的长间隔也保留
// （最长 30 秒），避免 RTP 时钟再次落后。
func writeLiveRTC(track *webrtc.TrackLocalStaticSample, sample media.Sample, last, now time.Time) error {
	elapsed := time.Second / 30
	if !last.IsZero() {
		if d := now.Sub(last); d > 0 {
			elapsed = d
		}
	}
	if elapsed < time.Millisecond {
		elapsed = time.Millisecond
	}
	if elapsed > 30*time.Second {
		elapsed = 30 * time.Second
	}
	rtcDurMS.Add(uint64(elapsed / time.Millisecond))
	sample.Duration = elapsed
	return track.WriteSample(sample)
}

func ensureRTCLocked(track *webrtc.TrackLocalStaticSample) {
	if rtcQueues[track] != nil {
		return
	}
	q := make(chan media.Sample, 24)
	rtcQueues[track] = q
	go func() {
		var last time.Time
		for sample := range q {
			now := time.Now()
			// 连发帧至少间隔 1ms 再写，保证 RTP 时钟不会因为“同毫秒连发”跑到墙钟前面。
			if !last.IsZero() {
				if d := now.Sub(last); d < time.Millisecond {
					time.Sleep(time.Millisecond - d)
					now = time.Now()
				}
			}
			err := writeLiveRTC(track, sample, last, now)
			last = now
			rtcSentN.Add(1)
			if time.Since(now) > 40*time.Millisecond {
				rtcSlowN.Add(1)
			}
			if err != nil {
				videoSendMu.Lock()
				if rtcQueues[track] == q && videoViewers[track] {
					drainRTCLocked(track)
					videoViewers[track] = false
					go recoverVideo("WebRTC 写入失败")
				}
				videoSendMu.Unlock()
			}
		}
	}()
}
func replayLocked(track *webrtc.TrackLocalStaticSample) bool {
	ensureRTCLocked(track)
	drainRTCLocked(track)
	if !validVideoGroupLocked() {
		return false
	}
	// 静止画面时 videoGroup 会被清空，只剩 lastKeyGroup；这时也要把
	// 「参数集 + 关键帧」喂给 RTC，否则观众会一直停在「等待首帧」。
	// 2026-12-18：回放缓存里的样本保留着采集时的 Duration，静止画面下可能长达数秒；
	// 统一按 30fps 的短时长写入，避免回放时 RTP 时间戳一次跳变过大。
	if len(videoGroup) > 0 && groupHasNAL(5) && groupHasNAL(7) && groupHasNAL(8) {
		for _, sample := range videoGroup {
			sample.Duration = time.Second / 30
			rtcQueues[track] <- sample
		}
		return true
	}
	for _, sample := range lastKeyGroup {
		sample.Duration = time.Second / 30
		rtcQueues[track] <- sample
	}
	return true
}

func removeScrcpyViewer(track *webrtc.TrackLocalStaticSample) {
	videoSendMu.Lock()
	removeRTCLocked(track)
	videoSendMu.Unlock()
}
func removeRTCLocked(track *webrtc.TrackLocalStaticSample) {
	delete(videoViewers, track)
	if q := rtcQueues[track]; q != nil {
		drainRTCLocked(track)
		delete(rtcQueues, track)
		close(q)
	}
}

func waitForScrcpyKeyframe(track *webrtc.TrackLocalStaticSample) {
	videoSendMu.Lock()
	defer videoSendMu.Unlock()
	ready, ok := videoViewers[track]
	if !ok {
		return
	}
	if validVideoGroupLocked() {
		videoViewers[track] = replayLocked(track)
		return
	}
	// 首帧和慢连接已有恢复流程。PLI/FIR 不应清空正常队列或重启所有用户的采集。
	if !ready || !scrcpyVideoOn.Load() || remoteTarget.Load() {
		return
	}
	now, prev := time.Now().UnixMilli(), lastPLIProbe.Load()
	if now-prev < 8000 || !lastPLIProbe.CompareAndSwap(prev, now) {
		return
	}
	epoch, serial, source := sourceEpoch.Load(), keyframeSerial.Load(), localScrcpy
	// 给自然 IDR 留出一个编码周期，静止桌面仅做限频软刷新。
	time.AfterFunc(1250*time.Millisecond, func() {
		videoSendMu.Lock()
		need := videoViewers[track] && localScrcpy == source && source != nil &&
			epoch == sourceEpoch.Load() && serial == keyframeSerial.Load() &&
			scrcpyVideoOn.Load() && !remoteTarget.Load() && !waitingForPictureLocked()
		videoSendMu.Unlock()
		if need && time.Now().UnixMilli()-lastKeyframeRecovery.Load() >= 3000 {
			ctrlSend("reset-video")
		}
	})
}
