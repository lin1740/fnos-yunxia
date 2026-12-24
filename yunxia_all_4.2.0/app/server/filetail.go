package main

import (
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/pion/webrtc/v4/pkg/media"
)

// 【采集通道】screenrecord 写管道实测只有 ~17fps，写文件能到 ~32fps（同分辨率同场景）。
// 原因是 screenrecord 的 MPEG4Writer 在非 seekable 输出（管道）上要走更慢的路径。
// 所以改成：容器内写共享目录文件 → 宿主直接增量读文件，彻底避开管道瓶颈。
// 共享目录由 compose 的 bind mount 提供：$TRIM_PKGVAR/live ↔ /data/local/tmp/live

const (
	liveFileName = "s.h264"
	liveContDir  = "/data/local/tmp/live"
)

// liveDir 返回宿主侧共享目录；为空表示不可用，需回退管道方案。
func liveDir() string {
	v := os.Getenv("TRIM_PKGVAR")
	if v == "" {
		return ""
	}
	d := filepath.Join(v, "live")
	if st, err := os.Stat(d); err == nil && st.IsDir() {
		return d
	}
	return ""
}

// fileTailReader 把"持续追加写入的文件"包装成 io.Reader，
// 让 pumpSamples 的 Annex-B 分帧逻辑可以原样复用。
type fileTailReader struct {
	f      *os.File
	off    int64
	closed atomic.Bool
}

func (r *fileTailReader) Read(p []byte) (int, error) {
	for {
		n, err := r.f.ReadAt(p, r.off)
		if n > 0 {
			r.off += int64(n)
			return n, nil
		}
		if err != nil && err != io.EOF {
			return 0, err
		}
		if r.closed.Load() {
			// 进程已退出，把余下数据读干净再结束
			if n2, _ := r.f.ReadAt(p, r.off); n2 > 0 {
				r.off += int64(n2)
				return n2, nil
			}
			return 0, io.EOF
		}
		// 文件还没长大，等一下再试。8ms 对 60fps（16ms/帧）足够细。
		time.Sleep(8 * time.Millisecond)
	}
}

// pumpToTrack 把 frames 通道里的帧写进当前 WebRTC 视频轨。
// 单独协程发送：WriteSample 会走打包+网络发送，慢的时候会阻塞，
// 如果和读取放在一起会把采集一起卡死（实测会从 9fps 掉到 1fps）。
func pumpToTrack(frames <-chan []byte) {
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
		mu.Lock()
		t := track
		mu.Unlock()
		if t != nil {
			if err := t.WriteSample(media.Sample{Data: f, Duration: d}); err != nil {
				log.Printf("写帧失败: %v", err)
			} else {
				lastFrame.Store(time.Now().Unix())
				frameCount.Add(1)
			}
		} else {
			frameCount.Add(1)
		}
	}
}

// captureLoopFile 文件通道版采集循环。
func captureLoopFile(dir string) {
	hostPath := filepath.Join(dir, liveFileName)
	contPath := liveContDir + "/" + liveFileName
	noFile := 0

	for {
		// 2026-12-20：切到局域网 ADB 设备时由 captureLoopPipe 接管，这里只等待；
		// scrcpy/远端接管结束后继续可用，不能退出循环导致切回容器后无采集。
		videoSendMu.Lock()
		curTarget := videoTarget
		videoSendMu.Unlock()
		if strings.HasPrefix(curTarget, "adb:") || scrcpyVideoOn.Load() {
			time.Sleep(250 * time.Millisecond)
			continue
		}
		// 清掉上一轮的残留，避免从旧数据中间开始解析
		_ = os.Remove(hostPath)

		cmd := exec.Command(dockerBin(), "exec", "-u", "0", container, "sh", "-c",
			"rm -f "+contPath+"; exec screenrecord --output-format=h264 --time-limit 170 --size "+
				devSizeArg()+" --bit-rate "+bitrate+" "+contPath)

		if err := cmd.Start(); err != nil {
			log.Printf("screenrecord 启动失败: %v", err)
			time.Sleep(3 * time.Second)
			continue
		}
		capProc.Store(cmd.Process)
		pipeProcs.Store(0, cmd.Process)

		// 等容器内文件出现（screenrecord 起来后一般几十毫秒内创建）
		var f *os.File
		for i := 0; i < 600; i++ {
			if ff, err := os.Open(hostPath); err == nil {
				f = ff
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		// 注意：这里刻意不检查"文件是否已非 0 字节"。screenrecord 的 MPEG4Writer
		// 会先 buffer 几秒才落盘，刚起来就是 0 字节；按 0 字节判失败会把它误判成
		// "挂载没对接"而无谓回退到管道。真正的判据是"宿主能看到这个文件"——
		// 挂载不通时容器写在别处，宿主路径根本不会出现。
		if f == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			pipeProcs.Delete(0)
			noFile++
			// 共享目录没真正对接（容器挂载路径与宿主不一致等）时别死循环，
			// 退回管道方案保证至少能出画面。
			if noFile >= 4 {
				log.Printf("共享目录对接失败（连续 %d 次拿不到采集文件），回退管道方案", noFile)
				captureLoopPipe()
				return
			}
			log.Printf("采集文件未出现（第 %d 次），重试", noFile)
			time.Sleep(time.Second)
			continue
		}
		noFile = 0
		log.Printf("screenrecord 已启动 pid=%d（文件通道 %s）", cmd.Process.Pid, hostPath)
		// 采集过程绝不能主动注入触摸。旧实现曾在底部执行 2px 微滑来闭合
		// 静态 IDR；部分启动器会把它识别成应用抽屉/导航手势，采集重建时
		// 还会重复执行，表现为主页与应用中心自动高速切换。

		r := &fileTailReader{f: f}
		done := make(chan struct{})
		go func() {
			_ = cmd.Wait()
			r.closed.Store(true)
			close(done)
		}()

		frames := make(chan []byte, 64)
		go pumpSamples(r, frames)
		pumpToTrack(frames) // 阻塞到 pumpSamples 结束（采集进程退出）

		<-done
		_ = f.Close()
		pipeProcs.Delete(0)
		log.Printf("screenrecord 结束，300ms 后续启")
		time.Sleep(300 * time.Millisecond)
		// 2026-12-15：scrcpy 通道一旦接手，这个循环就该退出。以前它无条件重起
		// screenrecord，两边同时编码同一块虚拟屏，容器里每秒多一份全屏软编，
		// 是「系统界面没有响应 / 系统崩溃」这类 ANR 的直接来源，也白烧 CPU。
		if scrcpyVideoOn.Load() {
			log.Printf("scrcpy 通道已接管，暂停文件采集回退循环")
			time.Sleep(250 * time.Millisecond)
			continue
		}
	}
}
