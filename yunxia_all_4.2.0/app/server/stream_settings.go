package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pion/webrtc/v4"
)

type streamSettings struct {
	Mode       string `json:"performance"`
	MinRate    int    `json:"min_bitrate"`
	MaxRate    int    `json:"max_bitrate"`
	MaxSize    int    `json:"max_size"`
	Bitrate    int    `json:"bitrate"`
	Encoder    string `json:"encoder"`
	STUN       string `json:"stun"`
	TURN       string `json:"turn"`
	Username   string `json:"username"`
	Password   string `json:"password"`
	AudioCodec string `json:"audio_codec"`
	Adaptive   bool   `json:"adaptive"`
	VideoCodec string `json:"video_codec"`
}

var streamSettingsMu sync.Mutex
var encoderName = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,100}$`)
var hardwareEnableMu sync.Mutex

// 硬编能力探测结果缓存（2026-12-08）
var (
	hwProbeMu   sync.Mutex
	hwProbeOK   bool
	hwProbeWhy  string
	hwProbeTime time.Time
)

func hardwareBlocked() bool {
	if _, err := os.Stat(filepath.Join(filepath.Dir(streamSettingsPath()), "hwenc.blocked")); err == nil {
		return true
	}
	nodes, _ := filepath.Glob("/sys/class/drm/renderD*/device")
	for _, node := range nodes {
		vendor, _ := os.ReadFile(filepath.Join(node, "vendor"))
		device, _ := os.ReadFile(filepath.Join(node, "device"))
		driver, _ := filepath.EvalSymlinks(filepath.Join(node, "driver"))
		if strings.TrimSpace(string(vendor)) == "0x1002" && strings.TrimSpace(string(device)) == "0x1313" && filepath.Base(driver) == "radeon" {
			return true
		}
	}
	return false
}

func enableHardwareAsync() {
	if !hardwareEnableMu.TryLock() {
		return
	}
	go func() {
		defer hardwareEnableMu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		defer cancel()
		app := os.Getenv("TRIM_APPDEST")
		if app == "" {
			app = "/var/apps/yunxia/target"
		}
		command := exec.CommandContext(ctx, "bash", filepath.Join(app, "scripts", "hwenc_ctl.sh"), "enable")
		command.Env = append(os.Environ(), "TRIM_APPDEST="+app, "TRIM_PKGVAR="+filepath.Dir(streamSettingsPath()))
		if command.Run() == nil {
			_ = os.WriteFile(filepath.Join(filepath.Dir(streamSettingsPath()), "capture.restart"), []byte("hardware-ready\n"), 0600)
		}
	}()
}

func streamSettingsPath() string {
	return filepath.Join(filepath.Dir(fpsConfPath()), "stream_settings.json")
}

// videoCodecCap 描述一种视频编码在「当前这台机器 + 当前这个容器」上到底能不能用。
// 2026-12-13：设置页不再写死 H.264/H.265 两个选项，而是按容器真实声明的编码器显示，
// 不可用的项直接灰掉并写明原因，避免用户选了之后黑屏或者更卡。
type videoCodecCap struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
}

var (
	codecCapMu   sync.Mutex
	codecCapTime time.Time
	codecCaps    []videoCodecCap
)

// containerVideoCodecs 读容器里 media_codecs*.xml 声明的编码器名，判断 h264/h265/av1 是否可用。
// 结果缓存 10 分钟：这是一次 docker exec，不能每次打开设置页都跑。
// 2026-12-16：探针补扫 /apex/*/etc/*.xml —— Android 11+ 的 AOSP 软件编解码器
// （c2.android.hevc.encoder 等）声明在 com.android.media.swcodec 这个 APEX 里，
// 以前只扫 /vendor/etc 与 /system/etc，导致无 GPU 的容器明明有 HEVC 软编却被判「无编码器」。
// 同时去掉「无硬件编码就一刀切禁用 H.265/AV1」：有软编就放开并在标签里标明是软件编码，
// 真正能不能跑、跑多少帧以采集端实测为准（设置页会显示实际帧率）。
func containerVideoCodecs() []videoCodecCap {
	codecCapMu.Lock()
	defer codecCapMu.Unlock()
	if !codecCapTime.IsZero() && time.Since(codecCapTime) < 10*time.Minute && len(codecCaps) > 0 {
		return codecCaps
	}
	caps := []videoCodecCap{
		{ID: "h264", Label: "H.264（兼容性最好）", Available: true},
		{ID: "h265", Label: "H.265（省带宽，画质更好）", Available: false, Reason: "容器未声明 HEVC 编码器"},
		{ID: "av1", Label: "AV1（更省带宽，浏览器支持少）", Available: false, Reason: "容器未声明 AV1 编码器"},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	// 2026-12-17：不在容器内跑 grep -E（Android 15 x86_64 的 toybox grep 会在 bionic regexec
	// 里 SIGSEGV，导致明明有编解码器却探测失败）；改为 cat 出 XML 内容后在 Go 侧匹配。
	out, err := exec.CommandContext(ctx, dockerBin(), "exec", container, "sh", "-c",
		`for f in /vendor/etc/*.xml /system/etc/*.xml /apex/*/etc/*.xml; do [ -f "$f" ] && cat "$f" 2>/dev/null; done`).Output()
	if err != nil {
		for i := range caps {
			if caps[i].ID != "h264" {
				caps[i].Reason = "读取容器编码器列表失败（容器可能未运行）"
			}
		}
	} else {
		// 在 Go 侧复刻原 grep 的「编码器名」匹配：只认 (OMX|c2).*...(h264|hevc|av1)...encoder，
		// 不能只在整个 XML 里搜字符串，否则 c2.android.av1.decoder / video/av01 会把 AV1 误判成可编码。
		encRe := regexp.MustCompile(`(?i)(omx|c2)\.[a-z0-9_.]*(h264|hevc|av1)[a-z0-9_.]*encoder`)
		encNames := strings.ToLower(strings.Join(encRe.FindAllString(string(out), -1), " "))
		for i := range caps {
			hit := false
			switch caps[i].ID {
			case "h264":
				hit = strings.Contains(encNames, "h264")
			case "h265":
				hit = strings.Contains(encNames, "hevc")
			case "av1":
				hit = strings.Contains(encNames, "av1")
			}
			if hit {
				caps[i].Available = true
				caps[i].Reason = ""
			}
		}
		// 2026-12-16：XML 里声明了编码器 ≠ 真能创建。实测发现 x86 虚拟机容器里
		// c2.android.hevc.encoder 声明存在，但被系统按 !slow-cpu 过滤且限制 512x512，
		// scrcpy/screenrecord 调用 createEncoderByType("video/hevc") 直接失败。
		// 这里用系统 screenrecord 真建一次 H.265 编码器（480x480、1 秒、录到文件后立即删除），
		// 成功才放开 H.265；失败就如实标注原因，避免用户选了之后黑屏/自动回退。
		for i := range caps {
			if (caps[i].ID == "h265" || caps[i].ID == "av1") && caps[i].Available {
				probeCodec, probeLabel := "h265", "HEVC"
				if caps[i].ID == "av1" {
					probeCodec, probeLabel = "av1", "AV1"
				}
				pctx, pcancel := context.WithTimeout(context.Background(), 12*time.Second)
				probeOut, _ := exec.CommandContext(pctx, dockerBin(), "exec", "-u", "0", container, "sh", "-c",
					"rm -f /data/local/tmp/.yx_codec_probe.mp4; screenrecord --time-limit 1 --size 480x480 --codec "+probeCodec+" /data/local/tmp/.yx_codec_probe.mp4 >/dev/null 2>&1; if [ -s /data/local/tmp/.yx_codec_probe.mp4 ]; then echo OK; else echo FAIL; fi; rm -f /data/local/tmp/.yx_codec_probe.mp4").Output()
				pcancel()
				if !strings.Contains(string(probeOut), "OK") {
					caps[i].Available = false
					if caps[i].ID == "av1" {
						caps[i].Reason = "容器虽声明 AV1 编码器，但系统实际无法创建（软件编码器被过滤或当前镜像未真正实现）"
					} else {
						caps[i].Reason = "容器虽声明 " + probeLabel + " 编码器，但系统实际无法创建（软件编码器被过滤或受 512×512 分辨率限制）"
					}
				}
			}
		}
		rawLower := strings.ToLower(string(out))
		for i := range caps {
			if caps[i].ID == "av1" && caps[i].Reason == "容器未声明 AV1 编码器" {
				if strings.Contains(rawLower, "av1") {
					caps[i].Reason = "容器只有 AV1 解码器，没有 AV1 编码器（AOSP 镜像未内置编码器）"
				}
			}
		}
	}
	// 没有硬件编码时不拦死 H.265：如果容器有软件 HEVC 编码器就放开，
	// 但在标签里如实标明「软件编码」，不误导用户以为能硬编。
	hwOK := !hardwareBlocked()
	hwProbeMu.Lock()
	if !hwProbeTime.IsZero() {
		hwOK = hwProbeOK
	}
	hwProbeMu.Unlock()
	if !hwOK {
		for i := range caps {
			if caps[i].ID == "h265" && caps[i].Available {
				caps[i].Label = "H.265（软件编码 · 省带宽，帧率受 CPU 限制）"
			}
			if caps[i].ID == "av1" && caps[i].Reason == "容器只有 AV1 解码器，没有 AV1 编码器（AOSP 镜像未内置编码器）" {
				caps[i].Reason = "容器只有 AV1 解码器，没有 AV1 编码器（当前镜像未内置编码实现）"
			}
		}
	}
	codecCaps = caps
	codecCapTime = time.Now()
	return caps
}

// videoCodecAvailable 判断某个编码当前是否可选。
func videoCodecAvailable(id string) (bool, string) {
	for _, c := range containerVideoCodecs() {
		if c.ID == id {
			return c.Available, c.Reason
		}
	}
	return false, "不支持的视频编码 " + id
}

// loadStreamSettings 读取投屏设置。
// 2026-12-06：采集长边默认由 1280 改为 960。软件编码（screenrecord 回退 / ARM 无硬编）
// 在 720x1280 容器里跑 1280 长边只有十几帧，960 才能保持流畅。
// 注意：已存在的 var/stream_settings.json 会覆盖这里的默认值，不会被自动改写。
func loadStreamSettings() streamSettings {
	cfg := streamSettings{MaxSize: defaultMaxSize, Bitrate: 4000000, Encoder: "auto", AudioCodec: "auto", Adaptive: true, VideoCodec: "h264", STUN: stun, TURN: turnURL, Username: turnUser, Password: turnPass}
	if data, err := os.ReadFile(streamSettingsPath()); err == nil {
		if json.Unmarshal(data, &cfg) != nil {
			return streamSettings{MaxSize: defaultMaxSize, Bitrate: 4000000, Encoder: "auto", STUN: stun}
		}
	}
	// 2026-12-15：旧版本把 STUN 默认值落盘成了单个 Cloudflare 节点，这里把那一份历史默认值
	// 升级成新的双节点默认；用户自己填过的地址（哪怕是别的单节点）一律不动。
	if cfg.STUN == legacySingleSTUN {
		cfg.STUN = stun
	}
	if cfg.Mode == "" {
		cfg.Mode = "smooth"
	}
	if cfg.MinRate == 0 {
		cfg.MinRate = min(2000000, cfg.Bitrate)
	}
	if cfg.MaxRate == 0 {
		cfg.MaxRate = max(8000000, cfg.Bitrate)
	}
	return cfg
}

// defaultMaxSize 是采集长边默认值（960）。
const defaultMaxSize = 960

// legacySingleSTUN 是 2026-12-06 那一版落盘的 STUN 默认值（单个节点）。
// 读到这个值就换成当前的默认值，用户手填的其他地址不动。
const legacySingleSTUN = "stun:stun.cloudflare.com:3478"

// screenrecordSize 按设置页的「采集长边」等比缩小容器分辨率（16 对齐）。
// 2026-12-06：screenrecord 回退通道以前固定用容器分辨率、忽略用户设置，
// 是「连上但不流畅、帧率低」的主要来源之一；现在与 scrcpy 通道保持一致。
func screenrecordSize() (string, string) {
	width, height := devSize()
	w, errW := strconv.Atoi(width)
	h, errH := strconv.Atoi(height)
	if errW != nil || errH != nil || w <= 0 || h <= 0 {
		return width, height
	}
	maxSize := loadStreamSettings().MaxSize
	if maxSize <= 0 {
		maxSize = defaultMaxSize
	}
	long := w
	if h > long {
		long = h
	}
	if long <= maxSize {
		return width, height
	}
	scale := float64(maxSize) / float64(long)
	nw := int(float64(w)*scale) / 16 * 16
	nh := int(float64(h)*scale) / 16 * 16
	if nw < 16 {
		nw = 16
	}
	if nh < 16 {
		nh = 16
	}
	return strconv.Itoa(nw), strconv.Itoa(nh)
}

// screenrecordBitrate 取设置页码率（回退通道以前固定用启动参数）。
func screenrecordBitrate() string {
	if v := loadStreamSettings().Bitrate; v >= 1000000 && v <= 20000000 {
		return strconv.Itoa(v)
	}
	return bitrate
}

func iceURLs(raw string, turn bool) ([]string, error) {
	var result []string
	for _, value := range strings.Split(raw, ",") {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		parsed, err := url.Parse(value)
		if err != nil || strings.ContainsAny(value, "\r\n\t ") {
			return nil, fmt.Errorf("STUN/TURN 地址格式无效")
		}
		if turn && parsed.Scheme != "turn" && parsed.Scheme != "turns" {
			return nil, fmt.Errorf("中继地址须以 turn: 或 turns: 开头")
		}
		if !turn && parsed.Scheme != "stun" && parsed.Scheme != "stuns" {
			return nil, fmt.Errorf("STUN 地址须以 stun: 或 stuns: 开头")
		}
		if parsed.Opaque == "" || strings.Contains(parsed.Opaque, "/") {
			return nil, fmt.Errorf("请填写完整的服务器主机和端口")
		}
		result = append(result, value)
		if len(result) > 8 {
			return nil, fmt.Errorf("最多填写 8 个地址")
		}
	}
	return result, nil
}

func configuredICEServers(relay bool) []webrtc.ICEServer {
	cfg := loadStreamSettings()
	var servers []webrtc.ICEServer
	if urls, _ := iceURLs(cfg.STUN, false); len(urls) > 0 {
		servers = append(servers, webrtc.ICEServer{URLs: urls})
	}
	if relay {
		if urls, _ := iceURLs(cfg.TURN, true); len(urls) > 0 {
			servers = append(servers, webrtc.ICEServer{URLs: urls, Username: cfg.Username, Credential: cfg.Password})
		}
	}
	return servers
}

func handleStreamSettings(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if !needAdmin(w, r) {
		return
	}
	streamSettingsMu.Lock()
	defer streamSettingsMu.Unlock()
	cfg := loadStreamSettings()
	if r.Method == http.MethodPost {
		var request struct {
			streamSettings
			Password *string `json:"password"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
		if decoder.Decode(&request) != nil {
			http.Error(w, "设置格式无效", 400)
			return
		}
		if request.Mode == "" {
			request.Mode = cfg.Mode
		}
		if request.MinRate == 0 {
			request.MinRate = min(cfg.MinRate, request.Bitrate)
		}
		if request.MaxRate == 0 {
			request.MaxRate = max(cfg.MaxRate, request.Bitrate)
		}
		if (request.Mode != "smooth" && request.Mode != "balanced" && request.Mode != "quality") || request.MinRate < 1000000 || request.MaxRate > 20000000 || request.MinRate > request.Bitrate || request.MaxRate < request.Bitrate {
			http.Error(w, "请选择有效模式，码率需满足 1 ≤ 下限 ≤ 目标 ≤ 上限 ≤ 20 Mbps", 400)
			return
		}
		if request.MaxSize != 960 && request.MaxSize != 1088 && request.MaxSize != 1280 && request.MaxSize != 1600 && request.MaxSize != 1920 {
			http.Error(w, "采集长边须为 960/1088/1280/1600/1920", 400)
			return
		}
		if request.Bitrate < 1000000 || request.Bitrate > 20000000 {
			http.Error(w, "码率须为 1–20 Mbps", 400)
			return
		}
		if !encoderName.MatchString(request.Encoder) {
			http.Error(w, "编码器名称无效", 400)
			return
		}
		if request.AudioCodec != "auto" && request.AudioCodec != "opus" && request.AudioCodec != "aac" && request.AudioCodec != "flac" && request.AudioCodec != "raw" {
			http.Error(w, "音频编码须为 auto/opus/aac/flac/raw", 400)
			return
		}
		if request.VideoCodec != "h264" && request.VideoCodec != "h265" && request.VideoCodec != "av1" {
			http.Error(w, "视频编码须为 h264/h265/av1", 400)
			return
		}
		if ok, why := videoCodecAvailable(request.VideoCodec); !ok {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(409)
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "reason": why})
			return
		}
		if request.Encoder == "c2.hardware.encoder.h264" {
			if hardwareBlocked() {
				http.Error(w, "本机硬件编解码在实测中触发驱动异常，当前请使用自动或软件编码", 409)
				return
			}
			// 2026-12-08：装机前就把「这块 GPU 到底能不能编码」问清楚。
			// 以前只在崩一次之后才落 hwenc.blocked，第一次点硬编的用户会先黑屏几秒到几十秒——
			// 这是「选了就黑」的最后一条路。这里先跑 hwenc_ctl.sh check（只读探测，vainfo + 一次 1 秒试录），
			// 明确不支持就直接 409 拒绝，不让用户进黑屏状态。
			if ok, why := probeEncodeCapable(); !ok {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.WriteHeader(409)
				json.NewEncoder(w).Encode(map[string]any{
					"ok": false, "hwenc_supported": false,
					"reason": "本机 GPU 只解不编（" + why + "），硬件编码会黑屏，请用「自动选择」或「软件编码」",
				})
				return
			}
		}
		if _, err := iceURLs(request.STUN, false); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if _, err := iceURLs(request.TURN, true); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if len(request.Username) > 256 || (request.Password != nil && len(*request.Password) > 1024) {
			http.Error(w, "中继账号或密码过长", 400)
			return
		}
		old := cfg
		password := cfg.Password
		cfg = request.streamSettings
		cfg.Password = password
		if request.Password != nil {
			cfg.Password = *request.Password
		}
		data, _ := json.Marshal(cfg)
		file, err := os.CreateTemp(filepath.Dir(streamSettingsPath()), ".stream-settings-")
		if err != nil {
			http.Error(w, "无法保存设置", 500)
			return
		}
		defer os.Remove(file.Name())
		_, err = file.Write(data)
		closeErr := file.Close()
		if err != nil || closeErr != nil || os.Rename(file.Name(), streamSettingsPath()) != nil {
			http.Error(w, "无法保存设置", 500)
			return
		}
		if old.Mode != cfg.Mode || old.MinRate != cfg.MinRate || old.MaxRate != cfg.MaxRate || old.Adaptive != cfg.Adaptive || old.MaxSize != cfg.MaxSize || old.Bitrate != cfg.Bitrate || old.Encoder != cfg.Encoder || old.VideoCodec != cfg.VideoCodec || old.AudioCodec != cfg.AudioCodec {
			resetAdaptation()
			if err := os.WriteFile(filepath.Join(filepath.Dir(streamSettingsPath()), "capture.restart"), []byte("restart\n"), 0600); err != nil {
				http.Error(w, "设置已保存，采集重启请求失败，请重新启用应用", 500)
				return
			}
		}
		if cfg.Encoder == "c2.hardware.encoder.h264" {
			enableHardwareAsync()
		}
	} else if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	hasPassword := cfg.Password != ""
	cfg.Password = ""
	// 设置页要用它来决定「硬件编码」这一项是否灰掉。
	// 只读缓存，不在 GET 里现场探测 —— 否则第一次打开设置页会卡最多 30 秒。
	hwOK, hwWhy := !hardwareBlocked(), ""
	hwProbeMu.Lock()
	if !hwProbeTime.IsZero() {
		hwOK, hwWhy = hwProbeOK, hwProbeWhy
	}
	hwProbeMu.Unlock()
	json.NewEncoder(w).Encode(struct {
		streamSettings
		HasPassword bool            `json:"has_password"`
		HwencOK     bool            `json:"hwenc_supported"`
		HwencWhy    string          `json:"hwenc_reason,omitempty"`
		VideoCodecs []videoCodecCap `json:"video_codecs"`
		AudioCodecs []string        `json:"audio_codecs"`
		FpsActive   int             `json:"fps_active"`
	}{cfg, hasPassword, hwOK, hwWhy, containerVideoCodecs(), []string{"auto", "opus", "aac", "flac", "raw"}, activeFps()})
}

// activeFps 读取采集端真正生效的目标帧率（avd 写入的 fps_active.conf）。
// 【2026-12-13】设置页原来只显示「目标 60」，而纯软件编码会被自动降到 30，
// 用户看到「目标 60 / 实际 11」只会觉得帧率在虚标。这里把真实生效值一并下发，
// 前端就能显示「实际 11 fps（目标 30）」而不是拿配置值冒充。
func activeFps() int {
	b, err := os.ReadFile(filepath.Join(filepath.Dir(streamSettingsPath()), "fps_active.conf"))
	if err != nil {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || n <= 0 || n > 240 {
		return 0
	}
	return n
}

// probeEncodeCapable 只读探测「这台机器能不能硬件编码」，给设置页的硬编选项做前置闸。
// 结果缓存 10 分钟：探测要跑 vainfo + 一次 1 秒试录，不能在每次保存设置时都做。
// 返回 (是否支持, 说明)。
func probeEncodeCapable() (bool, string) {
	hwProbeMu.Lock()
	defer hwProbeMu.Unlock()
	if !hwProbeTime.IsZero() && time.Since(hwProbeTime) < 10*time.Minute {
		return hwProbeOK, hwProbeWhy
	}
	app := os.Getenv("TRIM_APPDEST")
	if app == "" {
		app = "/var/apps/yunxia/target"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", filepath.Join(app, "scripts", "hwenc_ctl.sh"), "check")
	cmd.Env = append(os.Environ(), "TRIM_APPDEST="+app, "TRIM_PKGVAR="+filepath.Dir(streamSettingsPath()))
	out, _ := cmd.Output()
	s := strings.TrimSpace(string(out))
	hwProbeOK = strings.HasPrefix(s, "支持")
	hwProbeWhy = s
	if hwProbeWhy == "" {
		hwProbeWhy = "探测无输出（脚本缺失或权限不足）"
	}
	hwProbeTime = time.Now()
	return hwProbeOK, hwProbeWhy
}
