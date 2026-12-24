package main

// scrcpy 控制通道（低延迟触控注入）
//
// 为什么需要它：原来宿主机把每条触控指令写成 `docker exec ... input motionevent`，
// 每次都要在容器里起一个 Java 进程（实测 60 条 MOVE 耗时 2117ms ≈ 35ms/条）。
// 手指拖动时每秒 30 条就是 100% 占满一个核，编码器被挤到只有 16~19fps。
// 改成走 scrcpy 自带的 control socket（常驻 app_process 内直接 injectInputEvent），
// 单条指令不到 1ms，编码器能把帧率跑满。
//
// 协议（scrcpy 5.1 ControlMessage）：
//   touch: type=2, action(1), pointerId(8), x(4), y(4), sw(2), sh(2), pressure(2 u16), actionButton(4), buttons(4)
//   key:   type=0, action(1), keycode(4), repeat(4), metaState(4)
//   text:  type=1, len(4), utf8
// 宿主机（fncast）把归一化坐标（0~10000）写到本地 127.0.0.1:18448，这里翻译成二进制。

import (
	"bufio"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	inputListen = "127.0.0.1:18448"

	cmInjectKeycode = 0
	cmInjectText    = 1
	cmInjectTouch   = 2
	cmSetClipboard  = 9

	actionDown = 0
	actionUp   = 1
	actionMove = 2

	buttonPrimary = 1
)

var (
	displaySize     atomic.Uint64 // 同一帧的宽、高必须一起更新
	deviceClipboard atomic.Value

	ctrlMu   sync.Mutex
	ctrlConn net.Conn
)

func init() { deviceClipboard.Store("") }

func setDisplaySize(w, h int) {
	if w > 0 && h > 0 {
		displaySize.Store(uint64(w)<<32 | uint64(h))
	}
}

// startControl 建立第三条 scrcpy 连接（控制）。失败不致命：宿主机发现
// 18448 连不上会自动退回 docker exec 注入。
func startControl(conn net.Conn) {
	ctrlMu.Lock()
	old := ctrlConn
	displaySize.Store(0)
	ctrlConn = conn
	ctrlMu.Unlock()
	if old != nil {
		_ = old.Close()
	}
	// 服务端也会往这条连接发消息（剪贴板等），必须读掉，否则缓冲区满会卡住服务端
	go func() {
		defer disconnectControl(conn)
	readLoop:
		for {
			var typ [1]byte
			if _, err := io.ReadFull(conn, typ[:]); err != nil {
				break
			}
			switch typ[0] {
			case 0: // DEVICE_MSG_TYPE_CLIPBOARD
				var nbuf [4]byte
				if _, err := io.ReadFull(conn, nbuf[:]); err != nil {
					break readLoop
				}
				n := binary.BigEndian.Uint32(nbuf[:])
				if n > 256*1024 {
					break readLoop
				}
				b := make([]byte, n)
				if _, err := io.ReadFull(conn, b); err != nil {
					break readLoop
				}
				deviceClipboard.Store(string(b))
			case 1: // DEVICE_MSG_TYPE_ACK_CLIPBOARD: sequence only
				var seq [8]byte
				if _, err := io.ReadFull(conn, seq[:]); err != nil {
					break readLoop
				}
			default:
				logf("未知控制回包类型: %d", typ[0])
				return
			}
		}
	}()
	logf("控制通道已建立（低延迟注入就绪）")
}

func disconnectControl(conn net.Conn) {
	_ = conn.Close()
	ctrlMu.Lock()
	defer ctrlMu.Unlock()
	if ctrlConn == conn {
		ctrlConn = nil
		logf("控制通道已断开")
	}
}

func ctrlWrite(b []byte) error {
	ctrlMu.Lock()
	defer ctrlMu.Unlock()
	if ctrlConn == nil {
		return fmt.Errorf("控制通道未就绪")
	}
	_ = ctrlConn.SetWriteDeadline(time.Now().Add(180 * time.Millisecond))
	_, err := ctrlConn.Write(b)
	if err != nil {
		_ = ctrlConn.Close()
		ctrlConn = nil
	}
	return err
}

func controlReady() bool {
	ctrlMu.Lock()
	defer ctrlMu.Unlock()
	return ctrlConn != nil
}

func encTouchID(action byte, pointerID uint64, nx, ny int) []byte {
	size := displaySize.Load()
	w, h := int(size>>32), int(uint32(size))
	if w <= 0 {
		w = 576
	}
	if h <= 0 {
		h = 1280
	}
	x := nx * w / 10000
	y := ny * h / 10000
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	if x > w-1 {
		x = w - 1
	}
	if y > h-1 {
		y = h - 1
	}
	b := make([]byte, 0, 32)
	b = append(b, cmInjectTouch, action)
	b = binary.BigEndian.AppendUint64(b, pointerID)
	b = binary.BigEndian.AppendUint32(b, uint32(int32(x)))
	b = binary.BigEndian.AppendUint32(b, uint32(int32(y)))
	b = binary.BigEndian.AppendUint16(b, uint16(w))
	b = binary.BigEndian.AppendUint16(b, uint16(h))
	pressure := uint16(0xffff)
	if action == actionUp {
		pressure = 0
	}
	b = binary.BigEndian.AppendUint16(b, pressure)
	var btn uint32
	if action == actionDown || action == actionMove {
		btn = buttonPrimary
	}
	b = binary.BigEndian.AppendUint32(b, btn) // actionButton
	b = binary.BigEndian.AppendUint32(b, btn) // buttons
	return b
}
func encTouch(action byte, nx, ny int) []byte { return encTouchID(action, 0, nx, ny) }

func encKey(code int) []byte {
	b := []byte{cmInjectKeycode}
	b = append(b, 0) // down
	b = binary.BigEndian.AppendUint32(b, uint32(int32(code)))
	b = binary.BigEndian.AppendUint32(b, 0)
	b = binary.BigEndian.AppendUint32(b, 0)
	return b
}

func encText(s string) []byte {
	b := []byte{cmInjectText}
	b = binary.BigEndian.AppendUint32(b, uint32(len(s)))
	return append(b, []byte(s)...)
}

func encClipboard(s string) []byte {
	b := []byte{cmSetClipboard}
	b = binary.BigEndian.AppendUint64(b, uint64(time.Now().UnixNano()))
	b = append(b, 1) // paste immediately
	b = binary.BigEndian.AppendUint32(b, uint32(len(s)))
	return append(b, []byte(s)...)
}

// inputServer 接收宿主机指令：
//
//	d nx ny / m nx ny / u nx ny / t nx ny（坐标均为 0~10000 归一化）
//	s nx1 ny1 nx2 ny2 ms
//	k keycode
//	x text
func inputServer() {
	for {
		ln, err := net.Listen("tcp", inputListen)
		if err != nil {
			time.Sleep(3 * time.Second)
			continue
		}
		logf("输入通道监听 %s", inputListen)
		for {
			c, err := ln.Accept()
			if err != nil {
				break
			}
			go inputConn(c)
		}
		ln.Close()
		time.Sleep(2 * time.Second)
	}
}

func inputConn(c net.Conn) {
	defer c.Close()
	// 旧实现只要本地 18448 在监听就会接收指令，即使 scrcpy 的第三条控制连接
	// 尚未建立，ctrlWrite 的错误也被静默丢弃，主服务因此误判为“控制成功”。
	// 先握手明确告知真实状态；未就绪时立即关闭，让主服务改走 AOSP input 兜底。
	if !controlReady() {
		_, _ = io.WriteString(c, "FALLBACK\n")
		return
	}
	_, _ = io.WriteString(c, "READY\n")
	sc := bufio.NewScanner(c)
	sc.Buffer(make([]byte, 0, 4096), 512*1024)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 0 {
			continue
		}
		atoi := func(s string) int { v, _ := strconv.Atoi(s); return v }
		switch f[0] {
		case "touch-ready":
			// 仅在手势开始前检查，避免给未收到尺寸包的新会话发送旧坐标。
			if !controlReady() || displaySize.Load() == 0 {
				_, _ = io.WriteString(c, "0")
				return
			}
			if _, err := io.WriteString(c, "1"); err != nil {
				return
			}
		case "reset-video":
			// scrcpy 5.1 RESET_VIDEO 刷新编码，保留 ADB 和控制连接。
			if err := ctrlWrite([]byte{17}); err != nil {
				return
			}
		case "d":
			if len(f) >= 3 {
				if ctrlWrite(encTouch(actionDown, atoi(f[1]), atoi(f[2]))) != nil {
					return
				}
			}
		case "m":
			if len(f) >= 3 {
				if ctrlWrite(encTouch(actionMove, atoi(f[1]), atoi(f[2]))) != nil {
					return
				}
			}
		case "u":
			if len(f) >= 3 {
				if ctrlWrite(encTouch(actionUp, atoi(f[1]), atoi(f[2]))) != nil {
					return
				}
			}
		case "t":
			if len(f) >= 3 {
				if ctrlWrite(encTouch(actionDown, atoi(f[1]), atoi(f[2]))) != nil {
					return
				}
				time.Sleep(60 * time.Millisecond)
				if ctrlWrite(encTouch(actionUp, atoi(f[1]), atoi(f[2]))) != nil {
					return
				}
			}
		case "s":
			if len(f) >= 6 {
				go doSwipe(atoi(f[1]), atoi(f[2]), atoi(f[3]), atoi(f[4]), atoi(f[5]))
			}
		case "k":
			if len(f) >= 2 {
				if ctrlWrite(encKey(atoi(f[1]))) != nil {
					return
				}
				time.Sleep(30 * time.Millisecond)
				kb := encKey(atoi(f[1]))
				kb[1] = 1 // up
				if ctrlWrite(kb) != nil {
					return
				}
			}
		case "x":
			if len(f) >= 2 {
				if ctrlWrite(encText(strings.Join(f[1:], " "))) != nil {
					return
				}
			}
		case "c":
			if len(f) >= 2 {
				raw, err := base64.StdEncoding.DecodeString(f[1])
				if err == nil && len(raw) <= 256*1024 {
					if ctrlWrite(encClipboard(string(raw))) != nil {
						return
					}
				}
			}
		case "g":
			clip, _ := deviceClipboard.Load().(string)
			_, _ = io.WriteString(c, "CLIPBOARD "+base64.StdEncoding.EncodeToString([]byte(clip))+"\n")
		case "p":
			if len(f) >= 5 {
				action := map[string]byte{"d": actionDown, "m": actionMove, "u": actionUp}[f[1]]
				id := atoi(f[2])
				if id >= 0 && id <= 31 {
					if ctrlWrite(encTouchID(action, uint64(id), atoi(f[3]), atoi(f[4]))) != nil {
						return
					}
				}
			}
		}
	}
}

// doSwipe 在 scrcpy 控制通道里按 60Hz 插值移动，等效于真实手指滑动
func doSwipe(nx1, ny1, nx2, ny2, ms int) {
	if ms < 30 {
		ms = 30
	}
	if ms > 2000 {
		ms = 2000
	}
	if err := ctrlWrite(encTouch(actionDown, nx1, ny1)); err != nil {
		return
	}
	steps := ms / 16
	if steps < 6 {
		steps = 6
	}
	for i := 1; i <= steps; i++ {
		time.Sleep(time.Duration(ms/steps) * time.Millisecond)
		nx := nx1 + (nx2-nx1)*i/steps
		ny := ny1 + (ny2-ny1)*i/steps
		if err := ctrlWrite(encTouch(actionMove, nx, ny)); err != nil {
			return
		}
	}
	_ = ctrlWrite(encTouch(actionUp, nx2, ny2))
}
