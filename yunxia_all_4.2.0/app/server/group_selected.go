package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 群控和 Agent 共享相同的动作与目标约束。只发给本次明确指定的设备，
// 不改主投屏选择，不接受命令行，不发起新的 ADB 连接。
type selectedAction struct {
	Targets      []string `json:"targets"`
	Action       string   `json:"action"`
	Key          int      `json:"key"`
	X, Y, X2, Y2 *float64
	// 兼容 x1/y1 写法：外部脚本和 AI 常按「起点终点」命名，两种都收。
	X1, Y1 *float64
	MS     int `json:"ms"`
}

// coords 统一取坐标，x1/y1 与 x/y 等价。
func (a selectedAction) coords() (x, y, x2, y2 *float64) {
	x, y, x2, y2 = a.X, a.Y, a.X2, a.Y2
	if x == nil {
		x = a.X1
	}
	if y == nil {
		y = a.Y1
	}
	return
}

func (a selectedAction) valid() bool {
	if len(a.Targets) < 1 || len(a.Targets) > 8 {
		return false
	}
	coord := func(n *float64) bool { return n != nil && *n >= 0 && *n <= 1 }
	x, y, x2, y2 := a.coords()
	switch a.Action {
	case "key":
		return allowKeys[a.Key] || a.Key == 187
	case "tap":
		return coord(x) && coord(y)
	case "swipe":
		return coord(x) && coord(y) && coord(x2) && coord(y2) && a.MS >= 30 && a.MS <= 2000
	}
	return false
}

func (a selectedAction) args(w, h int) []string {
	if a.Action == "key" {
		return []string{"keyevent", strconv.Itoa(a.Key)}
	}
	x, y, x2, y2 := a.coords()
	args := []string{a.Action, strconv.Itoa(norm(*x, w)), strconv.Itoa(norm(*y, h))}
	if a.Action == "swipe" {
		args = append(args, strconv.Itoa(norm(*x2, w)), strconv.Itoa(norm(*y2, h)), strconv.Itoa(a.MS))
	}
	return args
}

func runSelected(ctx context.Context, id string, args ...string) ([]byte, error) {
	c := targetStreamCommandFor(id, args...)
	cmd := exec.CommandContext(ctx, c.Path, c.Args[1:]...)
	if strings.HasPrefix(id, "adb:") {
		cmd.Env = adbCmd().Env
	}
	cmd.WaitDelay = 500 * time.Millisecond
	return cmd.Output()
}

var displayCur = regexp.MustCompile(`\bcur=(\d{1,5})x(\d{1,5})\b`)
var displayWM = regexp.MustCompile(`(?:Physical|Override) size:\s*(\d{1,5})x(\d{1,5})`)

func groupDimensions(ctx context.Context, id string) (int, int) {
	b, _ := runSelected(ctx, id, "dumpsys", "window", "displays")
	match := displayCur.FindSubmatch(b)
	if match == nil {
		b, _ = runSelected(ctx, id, "wm", "size")
		sizes := displayWM.FindAllSubmatch(b, -1)
		if len(sizes) == 0 {
			return 0, 0
		}
		match = sizes[len(sizes)-1]
	}
	w, _ := strconv.Atoi(string(match[1]))
	h, _ := strconv.Atoi(string(match[2]))
	return w, h
}

type deviceResult struct {
	Target string `json:"target"`
	OK     bool   `json:"ok"`
	Reason string `json:"reason,omitempty"`
}

func groupSelection(ids []string, devices []Device, localSerials map[string]bool) []deviceResult {
	online := map[string]bool{}
	// 只写设备 id（不带 container:/adb: 前缀）也能命中：外部调用方第一眼看到的就是 id。
	bare := map[string]string{}
	for _, d := range devices {
		id := d.Kind + ":" + d.ID
		if (id == localTarget && d.State == "running") || (d.Kind == "adb" && d.State == "online") {
			online[id] = true
			if _, ok := bare[d.ID]; !ok {
				bare[d.ID] = id
			}
		}
	}
	seen := map[string]bool{}
	results := []deviceResult{}
	for _, id := range ids {
		canonical := id
		if localSerials[id] {
			canonical = localTarget
		}
		if !online[canonical] {
			if full, ok := bare[canonical]; ok {
				canonical = full
			}
		}
		if seen[canonical] {
			continue
		}
		r := deviceResult{Target: canonical}
		if !online[canonical] {
			r.Reason = "设备离线或未授权；可用目标：" + strings.Join(validTargets(devices), "、")
		} else {
			seen[canonical] = true
		}
		results = append(results, r)
	}
	return results
}

func validTargets(devices []Device) []string {
	out := []string{}
	for _, d := range devices {
		if "container:"+d.ID == localTarget && d.State == "running" {
			out = append(out, localTarget)
			continue
		}
		if d.Kind == "adb" && d.State == "online" {
			out = append(out, d.Kind+":"+d.ID)
		}
	}
	if len(out) == 0 {
		out = append(out, "container:"+container)
	}
	return out
}

var groupRunning = make(chan struct{}, 1)

func handleSelectedActions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	if !strings.EqualFold(strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]), "application/json") {
		http.Error(w, "JSON required", 415)
		return
	}
	var a selectedAction
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&a) != nil || decoder.Decode(new(any)) != io.EOF || !a.valid() {
		http.Error(w, `invalid targets or action；示例 {"targets":["container:yunxia-redroid"],"action":"tap","x":0.5,"y":0.5} / {"action":"swipe","x":0.5,"y":0.8,"x2":0.5,"y2":0.3,"ms":260} / {"action":"key","key":3}`, 400)
		return
	}
	select {
	case groupRunning <- struct{}{}:
		defer func() { <-groupRunning }()
	default:
		http.Error(w, "group busy", 429)
		return
	}
	devices := listDevices()
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	aliases := map[string]bool{}
	if len(a.Targets) > 1 {
		ips, _ := exec.CommandContext(ctx, dockerBin(), "inspect", "-f", "{{range .NetworkSettings.Networks}}{{.IPAddress}} {{end}}", container).Output()
		for _, ip := range strings.Fields(string(ips)) {
			aliases["adb:"+ip+":5555"] = true
		}
	}
	results := groupSelection(a.Targets, devices, aliases)
	var wg sync.WaitGroup
	for i := range results {
		result := &results[i]
		if result.Reason != "" {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			w, h := 0, 0
			if a.Action != "key" {
				w, h = groupDimensions(ctx, result.Target)
				if w <= 0 || h <= 0 {
					result.Reason = "无法读取屏幕尺寸"
					return
				}
			}
			out, e := runSelected(ctx, result.Target, append([]string{"input"}, a.args(w, h)...)...)
			if e != nil || strings.TrimSpace(string(out)) != "" {
				// 屏幕休眠时 input 注入可能被吞掉：唤醒后重试一次，仍失败才报错。
				_, _ = runSelected(ctx, result.Target, "input", "keyevent", "224")
				time.Sleep(150 * time.Millisecond)
				out, e = runSelected(ctx, result.Target, append([]string{"input"}, a.args(w, h)...)...)
			}
			if e != nil || strings.TrimSpace(string(out)) != "" {
				detail := strings.TrimSpace(string(out))
				if e != nil {
					if detail != "" {
						detail += " / "
					}
					detail += e.Error()
				}
				if len(detail) > 180 {
					detail = detail[:180]
				}
				if detail == "" {
					detail = "无返回"
				}
				result.Reason = "指令未确认：" + detail
				return
			}
			result.OK = true
		}()
	}
	wg.Wait()
	success := 0
	for _, result := range results {
		if result.OK {
			success++
		}
	}
	writeJSON(w, map[string]any{"ok": success == len(results), "success": success, "results": results})
}

func handleSelectedGroup(w http.ResponseWriter, r *http.Request) {
	if needAdmin(w, r) {
		handleSelectedActions(w, r)
	}
}
