package main

// 多设备同屏预览：每个 WebSocket 绑定一个明确目标，使用该设备自己的
// screenrecord H.264 流，绝不改写全局 activeTarget。用户点击某个画面后再通过
// 现有“选择设备”接口切到主投屏，从而避免显示 A、控制 B。

import (
	"bufio"
	"encoding/binary"
	"net/http"

	"golang.org/x/net/websocket"
)

func annexBSplit(data []byte, atEOF bool) (advance int, token []byte, err error) {
	start := -1
	startLen := 0
	for i := 0; i+3 < len(data); i++ {
		n := 0
		if data[i] == 0 && data[i+1] == 0 && data[i+2] == 1 {
			n = 3
		} else if i+4 <= len(data) && data[i] == 0 && data[i+1] == 0 && data[i+2] == 0 && data[i+3] == 1 {
			n = 4
		}
		if n == 0 {
			continue
		}
		if start < 0 {
			start, startLen = i, n
			continue
		}
		if i > start+startLen {
			return i, data[start:i], nil
		}
	}
	if atEOF && start >= 0 && len(data) > start+startLen {
		return len(data), data[start:], nil
	}
	if start > 0 {
		return start, nil, nil
	}
	return 0, nil, nil
}

func nalTypeAnnexB(b []byte) byte {
	i := 0
	for i < len(b) && b[i] == 0 {
		i++
	}
	if i < len(b) && b[i] == 1 {
		i++
	}
	if i < len(b) {
		return b[i] & 0x1f
	}
	return 0
}

func handleMultiH264(ws *websocket.Conn) {
	target := ws.Request().URL.Query().Get("target")
	if !validStreamTarget(target) {
		_ = websocket.Message.Send(ws, []byte("invalid target"))
		return
	}
	if pinScreen(ws, target, nil) {
		defer unpinScreen(ws)
		handleWebSocketH264(ws, false)
		return
	}
	cmd := targetStreamCommandFor(target, "screenrecord", "--output-format=h264", "--time-limit", "170", "-")
	out, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return
	}
	defer func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	}()

	ws.PayloadType = websocket.BinaryFrame
	s := bufio.NewScanner(out)
	s.Split(annexBSplit)
	s.Buffer(make([]byte, 64<<10), 4<<20)
	var pts uint64
	for s.Scan() {
		b := append([]byte(nil), s.Bytes()...)
		if len(b) == 0 {
			continue
		}
		t := nalTypeAnnexB(b)
		key := t == 5
		msg := make([]byte, 9+len(b))
		if key {
			msg[0] = 1
		}
		pts += 33333
		binary.BigEndian.PutUint64(msg[1:9], pts)
		copy(msg[9:], b)
		if err := websocket.Message.Send(ws, msg); err != nil {
			return
		}
	}
}

func serveMultiH264(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	websocket.Handler(handleMultiH264).ServeHTTP(w, r)
}
