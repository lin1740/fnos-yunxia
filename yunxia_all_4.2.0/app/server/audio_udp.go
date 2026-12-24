package main

// 音频接收：从采集端（fncastavd 的 scrcpy 5.1 音频流）收包，UDP 本地回环。
//
// 包格式（2026-12-07 起带 1 字节类型前缀）：
//   0x01 + [2B 大端长度] + Opus 原始包      —— 容器有 Opus 编码器时的直通路径
//   0x02 + [2B 大端长度] + ADTS 帧          —— 容器只有 AAC 编码器时，由宿主 ffmpeg 转 Opus
//
// 为什么不再拆 fncastaudiod 进程：
//   旧版预编译采集器硬编码 scrcpy 2.4，和包内 5.1 的协议不一致，会抢主会话；
//   它采到的 PCM 实测全是静音。4.0.0 起音频只保留「scrcpy 5.1 音流 → 宿主转 Opus」。

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"log"
	"net"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/webrtc/v4/pkg/media"
)

const audioUDPPort = "127.0.0.1:18450"

// audioGateUntil 是「音频静音截止时间」（UnixMilli）。
// 2026-12-06：新观众接入后的前 600ms 不推音频包 —— 采集/编码器刚被拉起时的头几个包
// 经常是残缺或错位的，浏览器一连上就取消静音，听到的就是「哔哔哔」。
var audioGateUntil atomic.Int64

// lastUDPAudio 记录最近一次收到音频包的时刻（UnixMilli）。
var lastUDPAudio atomic.Int64

// aacFrames 是 AAC 帧的交接队列。满了直接丢最旧的，绝不阻塞收包协程 ——
// 音频卡住不能反过来把 UDP 读循环拖死（视频与控制必须一直不受影响）。
var aacFrames = make(chan []byte, 64)

// aacPCMFrames 是同一个 AAC 帧交给「解成 PCM」那条 ffmpeg 的队列。
// 两路各自独立丢旧帧，互不阻塞。
var aacPCMFrames = make(chan []byte, 64)

// audioSub 是一个 WebSocket 音频订阅者。
// 2026-12-07：WebSocket 通道原来只有视频，局域网直连时没有声音；这里把同一个 Opus 包
// 同时分发给 WebRTC 音轨和所有 WS 订阅者（每条连接一个 64 包缓冲，满了直接丢最旧）。
type audioSub struct {
	ch   chan []byte
	done chan struct{}
}

var (
	opusSubsMu sync.Mutex
	opusSubs   = map[*audioSub]struct{}{}

	// 2026-12-07：PCM 通道。Firefox 等浏览器没有 WebCodecs AudioDecoder，
	// Opus 帧拿到手也解不出来，只能「无声」。这里再挂一路 ffmpeg 把同一份 AAC
	// 解成 48kHz 单声道 s16le 裸 PCM，前端用 AudioContext 直接播放 ——
	// 所有浏览器都支持，不依赖 WebCodecs，局域网带宽 96KB/s 完全无压力。
	pcmSubsMu sync.Mutex
	pcmSubs   = map[*audioSub]struct{}{}
)

func subscribeOpus() *audioSub {
	s := &audioSub{ch: make(chan []byte, 64), done: make(chan struct{})}
	opusSubsMu.Lock()
	opusSubs[s] = struct{}{}
	opusSubsMu.Unlock()
	return s
}

func unsubscribeOpus(s *audioSub) {
	opusSubsMu.Lock()
	if _, ok := opusSubs[s]; ok {
		delete(opusSubs, s)
		close(s.done)
	}
	opusSubsMu.Unlock()
}

// publishOpus 把一帧 Opus 分发给所有 WS 订阅者（不阻塞收包协程）。
func publishOpus(pkt []byte) {
	opusSubsMu.Lock()
	subs := make([]*audioSub, 0, len(opusSubs))
	for s := range opusSubs {
		subs = append(subs, s)
	}
	opusSubsMu.Unlock()
	if len(subs) == 0 {
		return
	}
	for _, s := range subs {
		select {
		case s.ch <- pkt:
		default:
			// 缓冲满：丢最旧一帧，保持低延迟
			select {
			case <-s.ch:
			default:
			}
			select {
			case s.ch <- pkt:
			case <-s.done:
			default:
			}
		}
	}
}

func subscribePCM() *audioSub {
	s := &audioSub{ch: make(chan []byte, 64), done: make(chan struct{})}
	pcmSubsMu.Lock()
	pcmSubs[s] = struct{}{}
	pcmSubsMu.Unlock()
	return s
}

func unsubscribePCM(s *audioSub) {
	pcmSubsMu.Lock()
	if _, ok := pcmSubs[s]; ok {
		delete(pcmSubs, s)
		close(s.done)
	}
	pcmSubsMu.Unlock()
}

// publishPCM 把一块 PCM（1920 字节 = 48kHz 单声道 20ms）分发给所有 WS 订阅者。
func publishPCM(pkt []byte) {
	pcmSubsMu.Lock()
	subs := make([]*audioSub, 0, len(pcmSubs))
	for s := range pcmSubs {
		subs = append(subs, s)
	}
	pcmSubsMu.Unlock()
	for _, s := range subs {
		select {
		case s.ch <- pkt:
		default:
			select {
			case <-s.ch:
			default:
			}
			select {
			case s.ch <- pkt:
			case <-s.done:
			default:
			}
		}
	}
}

func recvSubmixAudio() {
	for {
		conn, err := net.ListenPacket("udp", audioUDPPort)
		if err != nil {
			log.Printf("音频 UDP 监听失败: %v", err)
			time.Sleep(3 * time.Second)
			continue
		}
		log.Printf("音频接收已就绪（UDP %s）", audioUDPPort)
		buf := make([]byte, 65536)
		for {
			_ = conn.SetReadDeadline(time.Now().Add(30 * time.Second))
			n, _, err := conn.ReadFrom(buf)
			if err != nil {
				if ne, ok := err.(net.Error); ok && ne.Timeout() {
					audioEnabled.Store(false)
					continue
				}
				break
			}
			if n < 4 {
				continue
			}
			kind := buf[0]
			size := int(binary.BigEndian.Uint16(buf[1:3]))
			if size <= 0 || size+3 > n {
				continue
			}
			// 收到包就算「音频链路正常」，不依赖是否已有浏览器连接：
			// audioTrack 只在有观众时创建，没观众时不该把链路判成异常。
			audioEnabled.Store(true)
			lastAudio.Store(time.Now().Unix())
			lastUDPAudio.Store(time.Now().UnixMilli())
			switch kind {
			case 0x01: // Opus 直通
				// 2026-12-07：即使没有 WebRTC 观众（audioTrack 为空）也要分发给 WS 订阅者，
				// 否则局域网走 WebSocket 时永远没有声音。
				if time.Now().UnixMilli() < audioGateUntil.Load() {
					continue
				}
				pkt := make([]byte, size)
				copy(pkt, buf[3:3+size])
				if tr := audioTrack.Load(); tr != nil {
					_ = tr.WriteSample(media.Sample{Data: pkt, Duration: 20 * time.Millisecond})
				}
				publishOpus(pkt)
			case 0x02: // ADTS(AAC) → 转 Opus（WebRTC）/ 解 PCM（WebSocket）
				frame := make([]byte, size)
				copy(frame, buf[3:3+size])
				select {
				case aacFrames <- frame:
				default:
					// 队列满：丢最旧一帧再塞，保持低延迟
					select {
					case <-aacFrames:
					default:
					}
					select {
					case aacFrames <- frame:
					default:
					}
				}
				// 2026-12-07：同一帧再给 PCM 通道一份（Firefox 没有 WebCodecs 时的声音来源）。
				select {
				case aacPCMFrames <- frame:
				default:
					select {
					case <-aacPCMFrames:
					default:
					}
					select {
					case aacPCMFrames <- frame:
					default:
					}
				}
			}
		}
		conn.Close()
		time.Sleep(2 * time.Second)
	}
}

// aacTranscodePump 常驻把 AAC 帧转成 Opus 包写音轨。
// 转换进程挂掉只影响声音，视频/控制不受影响（ScrcpyOverWebRTC v0.4.4 的降级口径）。
func aacTranscodePump() {
	for {
		start := time.Now()
		err := runAACTranscode()
		if err != nil {
			log.Printf("AAC→Opus 转换结束: %v", err)
		}
		// 立刻失败（<2 秒）说明环境问题，退避 5 秒；正常跑很久后再挂的，1 秒后重建。
		if time.Since(start) < 2*time.Second {
			time.Sleep(5 * time.Second)
		} else {
			time.Sleep(time.Second)
		}
	}
}

func runAACTranscode() error {
	// 丢弃上一轮积压的旧帧，避免重建后先播一段过期声音
drain:
	for {
		select {
		case <-aacFrames:
		default:
			break drain
		}
	}

	ff := exec.Command(bin("ffmpeg"), "-hide_banner", "-loglevel", "error",
		"-f", "aac", "-i", "pipe:0",
		"-c:a", "libopus", "-b:a", "24k", "-frame_duration", "20",
		"-f", "ogg", "pipe:1")
	stdin, err := ff.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := ff.StdoutPipe()
	if err != nil {
		return err
	}
	ff.Stderr = io.Discard
	if err := ff.Start(); err != nil {
		return errors.New("ffmpeg 启动失败: " + err.Error())
	}
	log.Printf("AAC→Opus 转换已启动（宿主 ffmpeg）")

	var wmu sync.Mutex
	stop := make(chan struct{})
	go func() {
		defer close(stop)
		for f := range aacFrames {
			wmu.Lock()
			_, werr := stdin.Write(f)
			wmu.Unlock()
			if werr != nil {
				return
			}
		}
	}()

	p := newOpusOggReader(bufio.NewReaderSize(stdout, 16384))
	for {
		pkt, skip, err := p.next()
		if err != nil {
			wmu.Lock()
			_ = ff.Process.Kill()
			wmu.Unlock()
			return err
		}
		if skip {
			continue // OpusHead / OpusTags
		}
		// 2026-12-07：没有 WebRTC 观众时也要分发给 WS 订阅者（局域网 WebSocket 带音频）。
		if time.Now().UnixMilli() < audioGateUntil.Load() {
			continue
		}
		if tr := audioTrack.Load(); tr != nil {
			_ = tr.WriteSample(media.Sample{Data: pkt, Duration: 20 * time.Millisecond})
		}
		publishOpus(pkt)
	}
}

// pcmTranscodePump 常驻把同一份 AAC 解成 48kHz 单声道 s16le 裸 PCM，
// 供 WebSocket 音频通道使用（不依赖浏览器 WebCodecs，Firefox 也能出声）。
func pcmTranscodePump() {
	for {
		start := time.Now()
		if err := runPCMTranscode(); err != nil {
			log.Printf("AAC→PCM 转换结束: %v", err)
		}
		if time.Since(start) < 2*time.Second {
			time.Sleep(5 * time.Second)
		} else {
			time.Sleep(time.Second)
		}
	}
}

// pcmFrameBytes：48kHz 单声道 s16le，20ms = 960 样本 × 2 字节。
const pcmFrameBytes = 1920

func runPCMTranscode() error {
drain:
	for {
		select {
		case <-aacPCMFrames:
		default:
			break drain
		}
	}

	ff := exec.Command(bin("ffmpeg"), "-hide_banner", "-loglevel", "error",
		"-f", "aac", "-i", "pipe:0",
		"-ac", "1", "-ar", "48000", "-f", "s16le", "pipe:1")
	stdin, err := ff.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := ff.StdoutPipe()
	if err != nil {
		return err
	}
	ff.Stderr = io.Discard
	if err := ff.Start(); err != nil {
		return errors.New("ffmpeg 启动失败: " + err.Error())
	}
	log.Printf("AAC→PCM 转换已启动（宿主 ffmpeg，48kHz 单声道）")

	var wmu sync.Mutex
	go func() {
		for f := range aacPCMFrames {
			wmu.Lock()
			_, werr := stdin.Write(f)
			wmu.Unlock()
			if werr != nil {
				return
			}
		}
	}()

	for {
		pkt := make([]byte, pcmFrameBytes)
		if _, err := io.ReadFull(stdout, pkt); err != nil {
			wmu.Lock()
			_ = ff.Process.Kill()
			wmu.Unlock()
			return err
		}
		if time.Now().UnixMilli() < audioGateUntil.Load() {
			continue
		}
		publishPCM(pkt)
	}
}
