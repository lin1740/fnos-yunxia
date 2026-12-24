package main

// 双进程交替采集：screenrecord 单次上限 180 秒，到点会断流。
// 做法：始终保持两条管道（A/B）。当前活跃管道接近上限前先拉起对端，
// 对端出帧后切过去，再回收旧进程 —— 切换点没有空窗。

import (
	"log"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/webrtc/v4/pkg/media"
)

type pipe struct {
	proc  *os.Process
	ch    chan []byte
	born  time.Time
	alive bool
}

var pipeProcs sync.Map // idx -> *os.Process

// 实时帧率统计：每秒采样一次，供 /health 显示真实出帧速率
var (
	frameCount atomic.Int64
	curFPS     atomic.Int64
)

func init() {
	go func() {
		var prev int64
		for {
			time.Sleep(time.Second)
			n := frameCount.Load()
			curFPS.Store(n - prev)
			prev = n
		}
	}()
}

type frameMsg struct {
	idx int
	dat []byte
	ts  time.Time
}

func startPipe(idx int, out chan<- frameMsg) *pipe {
	cmd := targetStreamCommand(
		"screenrecord", "--output-format=h264", "--time-limit", "170",
		"--size", devSizeArg(), "--bit-rate", bitrate, "-")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		log.Printf("采集[%d] 取管道失败: %v", idx, err)
		return nil
	}
	if err := cmd.Start(); err != nil {
		log.Printf("采集[%d] 启动失败: %v", idx, err)
		return nil
	}
	log.Printf("采集[%d] 已启动 pid=%d", idx, cmd.Process.Pid)
	pipeProcs.Store(idx, cmd.Process)

	raw := make(chan []byte, 8)
	go pumpSamples(stdout, raw)
	p := &pipe{proc: cmd.Process, ch: raw, born: time.Now(), alive: true}

	// 把该管道的数据转发到合并通道；结束时关闭 alive
	go func() {
		for f := range raw {
			select {
			case out <- frameMsg{idx: idx, dat: f, ts: time.Now()}:
			default: // 下游慢时丢帧，避免阻塞采集
			}
		}
		p.alive = false
		pipeProcs.Delete(idx)
		go func() { _ = cmd.Wait() }()
		log.Printf("采集[%d] 已结束", idx)
	}()
	return p
}

// captureLoop2 双管道交替
func captureLoop2() {
	merged := make(chan frameMsg, 32)
	var ps [2]*pipe
	ps[0] = startPipe(0, merged)
	active := 0
	lastActiveFrame := time.Now()
	nextStart := time.Now()

	for {
		// 预启动：活跃管道接近 170 秒上限时才拉起对端。
		// 太早预启动会让两条 screenrecord 长时间并行抢同一块屏幕，合成率减半。
		if ps[active] != nil && time.Since(ps[active].born) > 166*time.Second {
			other := 1 - active
			if ps[other] == nil {
				log.Printf("预启动对端采集[%d]（无缝切换）", other)
				ps[other] = startPipe(other, merged)
			}
		}
		// 活跃管道已死 → 切到对端
		if ps[active] == nil || !ps[active].alive {
			other := 1 - active
			if ps[other] == nil || !ps[other].alive {
				log.Printf("两条采集都不可用，1 秒后重建")
				time.Sleep(time.Second)
				ps[0] = startPipe(0, merged)
				active = 0
				continue
			}
			log.Printf("切换采集：%d → %d", active, other)
			active = other
		}

		select {
		case m, ok := <-merged:
			if !ok {
				return
			}
			now := time.Now()
			// 活跃管道 300ms 没出帧，而对端正在出帧 → 立刻切过去（消除断流）
			if m.idx != active && now.Sub(lastActiveFrame) > 300*time.Millisecond {
				log.Printf("采集[%d] 无帧 300ms，立即切到 [%d]", active, m.idx)
				active = m.idx
			}
			if m.idx != active {
				continue
			}
			// 用真实帧间隔作为样本时长。写死 80ms 会让播放端按 12.5fps 排队，
			// 实际采集再快也会被这个时间戳拖住，延迟越积越多、观感变成幻灯片。
			d := now.Sub(lastActiveFrame)
			if d < 5*time.Millisecond {
				d = 5 * time.Millisecond
			}
			if d > 500*time.Millisecond {
				d = 500 * time.Millisecond
			}
			lastActiveFrame = now
			mu.Lock()
			t := track
			mu.Unlock()
			if t != nil {
				if err := t.WriteSample(media.Sample{Data: m.dat, Duration: d}); err == nil {
					lastFrame.Store(time.Now().Unix())
					frameCount.Add(1)
				}
			} else {
				// 没有观众时也统计采集速率，/health 的 fps 反映真实出帧能力
				frameCount.Add(1)
			}
			// 消费掉对端积压，避免其缓冲塞满
			for i := 0; i < 4; i++ {
				select {
				case m2 := <-merged:
					if m2.idx == active {
						if t != nil {
							_ = t.WriteSample(media.Sample{Data: m2.dat, Duration: d})
						}
					}
				default:
					i = 99
				}
			}
		case <-time.After(500 * time.Millisecond):
			// 空转轮询，用于驱动上面的切换/预启动判断
		}
		_ = nextStart
	}
}

// cleanStaleCapture 启动前清理容器内遗留的 screenrecord 进程。
// 背景：服务非正常退出（kill -9 / 容器重启竞态）会留下孤儿采集进程，
// 多个 screenrecord 同时抢同一块屏幕会让输出交错、画面花屏。
func cleanStaleCapture() {
	// 【必须用 [s] 方括号】这层 sh -c 自己的命令行里就含 "screenrecord --output-format=h264"，
	// pkill -f 会把它自己也匹配上并杀掉 —— 实测表现为 docker exec 立刻返回、
	// 后面的 sleep 和 ps 根本不执行，孤儿进程一个都没清掉（画面照样花屏）。
	// 2026-12-17：不在容器里跑 grep（Android 15 x86_64 的 toybox grep 可能 SIGSEGV），
	// 取回完整进程列表后在 Go 侧统计，并排除这层 sh -c 自己的命令行。
	out, _ := targetOutputTimeout(8*time.Second, "sh", "-c",
		"pkill -f '[s]creenrecord --output-format=h264' 2>/dev/null; sleep 0.5; ps -A -o ARGS")
	left := 0
	for _, ln := range strings.Split(string(out), "\n") {
		if strings.Contains(ln, "screenrecord") && strings.Contains(ln, "--output-format=h264") && !strings.Contains(ln, "pkill") {
			left++
		}
	}
	log.Printf("启动前清理孤儿采集进程，剩余 %d", left)
}
