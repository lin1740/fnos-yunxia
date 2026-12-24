package main

// 设备列表 + 日志聚合接口
// 设备：docker 容器（本应用） + adb 已连接设备
// 日志：应用自身日志 + 容器日志 + 数据完整性自检

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Device struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Kind          string `json:"kind"`  // container / adb
	State         string `json:"state"` // running / stopped / online / offline
	Image         string `json:"image"`
	Note          string `json:"note"`
	Selected      bool   `json:"selected"`
	Favorite      bool   `json:"favorite"`
	LastConnected int64  `json:"last_connected"`
}

// discoverLANADB 只扫描 NAS 自身所在的私有 IPv4 /24，且仅探测常用 ADB 端口。
// 不自动执行 adb connect，避免未经用户确认连接局域网设备。
func discoverLANADB() []string {
	nets := map[string]bool{}
	ifaces, _ := net.Interfaces()
	for _, iface := range ifaces {
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			ip, _, err := net.ParseCIDR(a.String())
			if err != nil || ip.To4() == nil {
				continue
			}
			v := ip.To4()
			if !(v[0] == 10 || (v[0] == 172 && v[1] >= 16 && v[1] <= 31) || (v[0] == 192 && v[1] == 168)) {
				continue
			}
			nets[fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2])] = true
		}
	}
	var mu sync.Mutex
	found := []string{}
	foundSet := map[string]bool{}
	// AOSP 11+“无线调试”通常不再固定使用 5555，而是通过 mDNS
	// 广播 _adb-tls-connect._tcp 的随机端口。优先复用 adb 自带发现结果，
	// 再扫描传统 5555/5556，二者互补且均只展示、不自动连接。
	mdnsCtx, cancelMDNS := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancelMDNS()
	if out, err := exec.CommandContext(mdnsCtx, "adb", "mdns", "services").CombinedOutput(); err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			for _, field := range strings.Fields(line) {
				host, _, e := net.SplitHostPort(strings.TrimSpace(field))
				ip := net.ParseIP(host)
				if e == nil && ip != nil && ip.To4() != nil {
					v := ip.To4()
					if v[0] == 10 || (v[0] == 172 && v[1] >= 16 && v[1] <= 31) || (v[0] == 192 && v[1] == 168) {
						foundSet[field] = true
					}
				}
			}
		}
	}
	sem := make(chan struct{}, 48)
	var wg sync.WaitGroup
	for prefix := range nets {
		for host := 1; host < 255; host++ {
			for _, port := range []int{5555, 5556} {
				addr := fmt.Sprintf("%s.%d:%d", prefix, host, port)
				wg.Add(1)
				sem <- struct{}{}
				go func() {
					defer wg.Done()
					defer func() { <-sem }()
					c, e := net.DialTimeout("tcp", addr, 180*time.Millisecond)
					if e == nil {
						c.Close()
						mu.Lock()
						foundSet[addr] = true
						mu.Unlock()
					}
				}()
			}
		}
	}
	wg.Wait()
	for addr := range foundSet {
		found = append(found, addr)
	}
	sort.Strings(found)
	return found
}

func handleDeviceDiscover(w http.ResponseWriter, r *http.Request) {
	if !apiAdmin(w, r) {
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{"ok": true, "candidates": discoverLANADB()})
}

func handleDeviceConnect(w http.ResponseWriter, r *http.Request) {
	if !apiAdmin(w, r) {
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	var in struct {
		Address string `json:"address"`
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		http.Error(w, "invalid json", 400)
		return
	}
	host, port, err := net.SplitHostPort(strings.TrimSpace(in.Address))
	ip := net.ParseIP(host)
	portNum, portErr := strconv.Atoi(port)
	if err != nil || ip == nil || ip.To4() == nil || portErr != nil || portNum < 1 || portNum > 65535 {
		http.Error(w, "仅允许私有 IPv4 的有效 ADB 端口", 400)
		return
	}
	v := ip.To4()
	if !(v[0] == 10 || (v[0] == 172 && v[1] >= 16 && v[1] <= 31) || (v[0] == 192 && v[1] == 168)) {
		http.Error(w, "仅允许连接局域网地址", 400)
		return
	}
	cmd := exec.Command("adb", "connect", net.JoinHostPort(host, port))
	out, e := cmd.CombinedOutput()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{"ok": e == nil, "output": strings.TrimSpace(string(out))})
}

func handleDeviceSelect(w http.ResponseWriter, r *http.Request) {
	if !apiAdmin(w, r) {
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	var in struct {
		ID string `json:"id"`
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		http.Error(w, "invalid json", 400)
		return
	}
	id, target := strings.TrimSpace(in.ID), localTarget
	if id != "" && id != container && id != localTarget {
		valid := false
		for _, d := range listDevices() {
			if d.Kind == "adb" && d.ID == id && d.State == "online" {
				valid = true
				break
			}
		}
		if !valid {
			http.Error(w, "设备未连接、未授权或已离线", 409)
			return
		}
		target = "adb:" + id
	}
	if err := saveActiveTarget(target); err != nil {
		http.Error(w, "保存投屏目标失败", 500)
		return
	}
	touchDeviceProfile(id)
	restartCapture("切换投屏目标")
	inj.reset()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{"ok": true, "active": target})
}

func shTimeout(d time.Duration, name string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil {
		return ""
	}
	return string(out)
}

func sh(name string, args ...string) string {
	return shTimeout(8*time.Second, name, args...)
}

func listDevices() []Device {
	var out []Device
	selected := activeTarget()
	profiles := loadDeviceProfiles()

	// 1) 容器
	raw := shTimeout(4*time.Second, "docker", "ps", "-a",
		"--filter", "name=yunxia",
		"--format", "{{.Names}}|{{.State}}|{{.Image}}")
	for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		if line == "" {
			continue
		}
		p := strings.Split(line, "|")
		if len(p) < 3 {
			continue
		}
		st := p[1]
		if st == "" {
			st = "unknown"
		}
		d := Device{
			ID: p[0], Name: p[0], Kind: "container",
			State: st, Image: p[2],
			Note:     map[string]string{"running": "运行中", "exited": "已停止"}[st],
			Selected: selected == localTarget || selected == "container:"+p[0],
		}
		if p, ok := profiles[d.ID]; ok {
			if p.Alias != "" {
				d.Name = p.Alias
			}
			if p.Note != "" {
				d.Note = p.Note
			}
			d.Favorite = p.Favorite
			d.LastConnected = p.LastConnected
		}
		out = append(out, d)
	}

	// 2) adb 设备（真机 / 无线调试）
	adbOut, _ := adbCmd("devices").Output()
	adb := string(adbOut)
	localAliases := map[string]bool{}
	if strings.Contains(adb, ":5555") {
		for _, ip := range strings.Fields(shTimeout(4*time.Second, dockerBin(), "inspect", "-f", "{{range .NetworkSettings.Networks}}{{.IPAddress}} {{end}}", container)) {
			localAliases[net.JoinHostPort(ip, "5555")] = true
		}
	}
	for _, line := range strings.Split(adb, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "List of devices") || strings.HasPrefix(line, "*") {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		if localAliases[f[0]] && selected != "adb:"+f[0] {
			continue
		}
		d := Device{
			ID: f[0], Name: f[0], Kind: "adb",
			State:    map[string]string{"device": "online", "offline": "offline", "unauthorized": "未授权"}[f[1]],
			Note:     f[1],
			Selected: selected == "adb:"+f[0],
		}
		if p, ok := profiles[d.ID]; ok {
			if p.Alias != "" {
				d.Name = p.Alias
			}
			if p.Note != "" {
				d.Note = p.Note
			}
			d.Favorite = p.Favorite
			d.LastConnected = p.LastConnected
		}
		out = append(out, d)
	}
	if out == nil {
		out = []Device{}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Favorite != out[j].Favorite {
			return out[i].Favorite
		}
		if out[i].LastConnected != out[j].LastConnected {
			return out[i].LastConnected > out[j].LastConnected
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func handleDevices(w http.ResponseWriter, r *http.Request) {
	// 走定长响应，避免超过 2KB 被 net/http 改成分块编码、再被门户转坏（见 writeJSON 注释）
	writeJSON(w, map[string]any{"ok": true, "devices": listDevices()})
}

// tailFile 取文件末尾 n 行
func tailFile(p string, n int) []string {
	f, err := os.Open(p)
	if err != nil {
		return nil
	}
	defer f.Close()
	var buf []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		buf = append(buf, sc.Text())
		if len(buf) > n*4 {
			buf = buf[len(buf)-n*2:]
		}
	}
	if len(buf) > n {
		buf = buf[len(buf)-n:]
	}
	return buf
}

func handleLogs(w http.ResponseWriter, r *http.Request) {
	src := r.URL.Query().Get("src")
	n := 200
	if v := r.URL.Query().Get("lines"); v != "" {
		if k, err := strconv.Atoi(v); err == nil && k > 0 && k <= 2000 {
			n = k
		}
	}
	lines := collectLogView(src, n)
	if lines == nil {
		lines = []string{}
	}
	// 2026-12-13：分级改成服务端说了算，前端不再自己猜（前端老正则把「请检查驱动是否停用」
	// 这类提示也涂成红色错误）。
	kinds := make([]string, len(lines))
	for i, line := range lines {
		kinds[i] = classifyLogLine(line)
	}
	payload, _ := json.Marshal(map[string]any{"ok": true, "src": src, "lines": lines, "kinds": kinds, "sources": discoverLogSources(), "summary": logSummary(lines)})
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
	w.Write(payload)
}

// checkData 数据完整性自检（吸纳上游 #34 中 keystore 打不开这条线索）
func checkData() []string {
	var out []string
	paths := []string{
		"/data/misc/keystore",
		"/data/system",
		"/data/local/tmp",
	}
	for _, p := range paths {
		r := sh("docker", "exec", "-u", "0", container, "sh", "-c",
			"ls -ld "+p+" 2>/dev/null || echo MISSING")
		s := strings.TrimSpace(r)
		if s == "" || strings.Contains(s, "MISSING") {
			out = append(out, "[异常] "+p+" 不存在")
			continue
		}
		out = append(out, "[OK] "+s)
	}
	// keystore 数据库可读性
	r := sh("docker", "exec", "-u", "0", container, "sh", "-c",
		"test -r /data/misc/keystore/persistent.sqlite && echo READABLE || echo UNREADABLE")
	if strings.Contains(r, "UNREADABLE") {
		out = append(out, "[异常] /data/misc/keystore/persistent.sqlite 不可读 → keystore 可能损坏，表现为应用反复重启/无法保存账号")
	} else if strings.Contains(r, "READABLE") {
		out = append(out, "[OK] /data/misc/keystore/persistent.sqlite 可读")
	}
	// 磁盘空间：2026-12-17 不再用容器内 grep（Android 15 x86_64 的 toybox grep 可能 SIGSEGV），
	// 直接取完整 df 输出后在 Go 侧按挂载点挑 /data 行。
	r = sh("docker", "exec", "-u", "0", container, "sh", "-c", "df -h 2>/dev/null")
	dataLine := ""
	for _, ln := range strings.Split(r, "\n") {
		f := strings.Fields(ln)
		if len(f) >= 2 && f[len(f)-1] == "/data" {
			dataLine = strings.Join(f, " ")
			break
		}
	}
	if dataLine == "" {
		dataLine = "未读取到 /data 空间信息"
	}
	out = append(out, "[空间] "+dataLine)
	return out
}
