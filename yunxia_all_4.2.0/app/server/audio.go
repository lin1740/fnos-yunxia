package main

// 音频链路：redroid 容器原生 AAC（scrcpy 5.1 采集，UDP 18450 送来）
//
//	→ 宿主 ffmpeg 转 Opus/Ogg → Pion Opus 音轨
//
// 2026-12-07：容器内的旧原生采集器（fncast_audio_aac / fncast_audio_agent_*）
// 已整套移除——它固定使用上一代投屏组件、且实测采到的是全 0 静音。本文件只保留
// 音频音轨句柄与 Ogg 拆包器两部分。

import (
	"bufio"
	"errors"
	"io"
	"sync/atomic"

	"github.com/pion/webrtc/v4"
)

var (
	audioTrack   atomic.Pointer[webrtc.TrackLocalStaticSample]
	audioEnabled atomic.Bool
)

// opusOggReader 按 Ogg lacing 重组 Opus 包。Ogg 页可能把一个包拆到下一页，
// 因此维护 pending 缓冲与"包未完成"状态，避免把整页当一个 RTP 包。
type opusOggReader struct {
	br      *bufio.Reader
	pending []byte
	open    bool
	queue   [][]byte
}

func newOpusOggReader(r io.Reader) *opusOggReader {
	return &opusOggReader{br: bufio.NewReader(r)}
}

func (o *opusOggReader) next() ([]byte, bool, error) {
	for len(o.queue) == 0 {
		h := make([]byte, 27)
		if _, err := io.ReadFull(o.br, h); err != nil {
			return nil, false, err
		}
		if string(h[:4]) != "OggS" {
			return nil, false, errors.New("not ogg page")
		}
		n := int(h[26])
		lace := make([]byte, n)
		if _, err := io.ReadFull(o.br, lace); err != nil {
			return nil, false, err
		}
		total := 0
		for _, v := range lace {
			total += int(v)
		}
		payload := make([]byte, total)
		if _, err := io.ReadFull(o.br, payload); err != nil {
			return nil, false, err
		}

		off := 0
		for _, l := range lace {
			if off+int(l) > len(payload) {
				break
			}
			o.pending = append(o.pending, payload[off:off+int(l)]...)
			off += int(l)
			if l < 255 {
				p := o.pending
				o.pending = nil
				o.queue = append(o.queue, p)
				o.open = false
			} else {
				o.open = true
			}
		}
	}
	p := o.queue[0]
	o.queue = o.queue[1:]
	if len(p) >= 8 && string(p[:8]) == "OpusHead" {
		return nil, true, nil
	}
	if len(p) >= 8 && string(p[:8]) == "OpusTags" {
		return nil, true, nil
	}
	return p, false, nil
}
