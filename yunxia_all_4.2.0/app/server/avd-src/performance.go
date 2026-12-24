package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// 限制只影响本次采集，原始分辨率、码率和用户帧率留给恢复使用。
func captureBudget(c *captureSettings, soft bool, cores, level int) int {
	if c.Mode == "" {
		c.Mode = "smooth"
	}
	if !c.Adaptive {
		level = 0
	}
	floor, ceiling := c.MinRate, c.MaxRate
	if floor <= 0 {
		floor = min(2000000, c.Bitrate)
	}
	if ceiling <= 0 {
		ceiling = max(8000000, c.Bitrate)
	}
	limit := 120
	if soft {
		// 4.1.0 回退 4.0.9 的 30 帧上限：4.0.0 之后一直验证过的策略是软编按核数给 30~120 帧，
		// 4 核机器保持 60 帧上限，画面明显比锁 30 帧流畅。
		switch {
		case cores <= 1:
			limit = 30
		case cores <= 3:
			limit = 45
		case cores <= 5:
			limit = 60
		case cores <= 7:
			limit = 90
		}
		if c.Mode == "smooth" && cores <= 4 && c.Adaptive {
			// 2026-12-15：长边上限 800 → 960。4 核软编下 800 太糊（576×1280 只采到
			// 360×800），用户第一感受是「越看越糊」。960 长边对 576×1280 仍只有
			// 432×960，但字和图标清晰一档；真跑不动时自适应会自己降档，不会硬顶。
			c.MaxSize = min(c.MaxSize, 960)
			c.Bitrate = min(c.Bitrate, 4000000)
		}
		if c.MaxSize > 1280 && cores <= 4 {
			limit = min(limit, 45)
		}
	}
	if level < 0 {
		c.Bitrate = c.Bitrate * 6 / 5
	}
	// 4.0.9：自适应降档只降码率和帧率，不再降低 MaxSize（分辨率）。
	// 低性能机器上把画面压小只会更糊，帧率仍然不稳；保持分辨率、把帧率降到编码器追得上的档位更流畅。
	for i := 1; i <= level; i++ {
		c.Bitrate = c.Bitrate * 4 / 5
	}
	if level > 0 {
		// 4.1.0：恢复 4.0.7 之前的帧率上限表，平滑档即使降档也保底 60 帧；
		// 同时保留「自适应只降码率和帧率、不降分辨率」，不牺牲清晰度。
		caps := map[string][3]int{"smooth": {90, 75, 60}, "balanced": {60, 50, 40}, "quality": {45, 35, 30}}
		if rates, ok := caps[c.Mode]; ok {
			limit = min(limit, rates[min(level, 3)-1])
		}
	}
	c.Bitrate = max(floor, min(ceiling, c.Bitrate))
	return limit
}
func tuneCapture(c *captureSettings, enc string) int {
	level := 0
	path := filepath.Join(varDir, "adaptive.level")
	if st, err := os.Stat(path); err == nil {
		if time.Since(st.ModTime()) < 10*time.Minute {
			b, _ := os.ReadFile(path)
			n, _ := strconv.Atoi(strings.TrimSpace(string(b)))
			if n >= -1 && n <= 3 {
				level = n
			}
		} else {
			// 过期档位文件直接删掉，别让它留在磁盘上误导下一次启动。
			_ = os.Remove(path)
		}
	}
	limit := captureBudget(c, isSoftEncoder(enc), runtime.NumCPU(), level)
	path = filepath.Join(varDir, "capture.limit")
	if os.WriteFile(path+".tmp", []byte(strconv.Itoa(limit)), 0600) == nil {
		_ = os.Rename(path+".tmp", path)
	}
	return limit
}

// expireAdaptiveLevel：运行中的采集也要能恢复。以前 adaptive.level 放着没人管，
// 一次误降档（360×800）能卡住整个进程直到下一次设置变更——用户眼里的「画面又糊了」。
// 档位文件超过 15 分钟没刷新就删掉并请求重建采集，回到默认档位。
func expireAdaptiveLevel() bool {
	path := filepath.Join(varDir, "adaptive.level")
	st, err := os.Stat(path)
	if err != nil || time.Since(st.ModTime()) < 15*time.Minute {
		return false
	}
	_ = os.Remove(path)
	_ = os.WriteFile(filepath.Join(varDir, "capture.restart"), []byte("adaptive-expire\n"), 0600)
	return true
}
