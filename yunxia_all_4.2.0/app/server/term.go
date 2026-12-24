package main

// 终端与文件中心
// 终端：参数原样数组传递（不经 shell）+ 超时与输出上限；不做命令白名单，由 UI 提示风险
// 文件：仅允许在 /sdcard 与 /data/local/tmp 下操作，路径规范化后必须仍在白名单根内

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"strconv"
	"strings"
	"time"
)

// 文件根（容器内）
var fileRoots = []string{"/sdcard", "/data/local/tmp", "/storage/emulated/0"}

// 文件类 docker exec 的身份尝试顺序（2026-12-06，D17 → D26 修订）：
//  1. shell(2000) + sdcard_rw(1015) 作为主组 —— AOSP 11+ 的 shell 不在 sdcard_rw 组时
//     /storage/emulated/0 连 realpath 都做不了，会被误判成「路径越界」（实测 11/12/15 文件中心 403）。
//     2026-12-06（D26）：旧写法用 `docker exec --group 1028 --group 3003`，但 --group 是
//     `docker run` 的选项，`docker exec` 传了直接报 unknown flag 并 exit 125 —— 最小权限档
//     从来没生效过，所有请求都落到第二档 root 兜底。另外旧注释把 1028 当成 sdcard_rw 也是错的：
//     1028 是 sdcard_r（只读），sdcard_rw 是 1015。现在改用 `-u 2000:1015`，把读写组放进主组，
//     不再依赖 docker exec 不支持的附加组参数。
//  2. 仍失败（权限不足、命令非零退出）则回退容器内 root；安全边界不变：
//     白名单根 + 容器内 readlink -f 解析后再判根。
var fileExecIdents = [][]string{
	{"-u", "2000:1015"},
	{"-u", "0"},
}

// fileExec 按 fileExecIdents 依次尝试执行容器内命令，返回第一份成功的输出。
func fileExec(ctx context.Context, stdin io.Reader, args ...string) ([]byte, error) {
	var lastOut []byte
	var lastErr error
	for _, ident := range fileExecIdents {
		full := append([]string{"exec"}, ident...)
		if stdin != nil {
			full = append(full, "-i")
		}
		full = append(full, container)
		full = append(full, args...)
		cmd := exec.CommandContext(ctx, dockerBin(), full...)
		if stdin != nil {
			cmd.Stdin = stdin
		}
		out, err := cmd.Output()
		if err == nil {
			return out, nil
		}
		lastOut, lastErr = out, err
	}
	return lastOut, lastErr
}

func inRoot(p string) bool {
	clean := path.Clean("/" + strings.TrimPrefix(p, "/"))
	for _, r := range fileRoots {
		if clean == r || strings.HasPrefix(clean, r+"/") {
			check := `p=$(readlink -f "$1") || exit 1
for root in /sdcard /data/local/tmp /storage/emulated/0; do
  base=$(readlink -f "$root") || continue
  case "$p" in "$base"|"$base/"*) exit 0 ;; esac
done
exit 1`
			for _, ident := range fileExecIdents {
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				full := append(append([]string{"exec"}, ident...), container, "sh", "-c", check, "sh", clean)
				err := exec.CommandContext(ctx, dockerBin(), full...).Run()
				cancel()
				if err == nil {
					return true
				}
			}
			return false
		}
	}
	return false
}

// POST /api/exec  {"cmd":"ls -l /sdcard"}
func handleExec(w http.ResponseWriter, r *http.Request) {
	if !needAdmin(w, r) {
		return
	}
	var in struct {
		Cmd string `json:"cmd"`
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		w.WriteHeader(400)
		return
	}
	fields := strings.Fields(in.Cmd)
	if len(fields) == 0 {
		w.WriteHeader(400)
		io.WriteString(w, `{"ok":false,"reason":"空命令"}`)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	// 终端以 shell(2000) 身份执行，不再给容器内 root。
	// 【2026-12-06 修】以前是 strings.Fields 拆成 argv 直接 exec，没有经过 shell：
	// `echo a; id`、`ls | wc -l`、`cat > x` 这类写法全部失效，
	// 实测 `echo hello; id; uname -m` 会被当成 echo 的参数原样回显（等于「敲了没反应」）。
	// 现在统一走 sh -c，行为与真终端一致。
	args := []string{"exec", "-u", "2000:2000", container, "sh", "-c", in.Cmd}
	out, err := exec.CommandContext(ctx, dockerBin(), args...).CombinedOutput()
	if len(out) > 200*1024 {
		out = out[:200*1024]
	}
	msg := string(out)
	if err != nil {
		msg = msg + "\n[exit] " + err.Error()
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{"ok": err == nil, "out": msg})
}

// GET /api/files?path=/sdcard
func handleFiles(w http.ResponseWriter, r *http.Request) {
	if !needAdmin(w, r) {
		return
	}
	p := r.URL.Query().Get("path")
	if p == "" {
		p = "/sdcard"
	}
	if !inRoot(p) {
		w.WriteHeader(403)
		io.WriteString(w, `{"ok":false,"reason":"路径越界"}`)
		return
	}
	script := `cd "$1" 2>/dev/null || exit 3
for f in * .[!.]*; do
  [ -e "$f" ] || continue
  printf '%s\t%s\t%s\n' "$f" "$(stat -c %s "$f" 2>/dev/null)" "$(stat -c %F "$f" 2>/dev/null)"
done`
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	out, err := fileExec(ctx, nil, "sh", "-c", script, "sh", p)
	if err != nil {
		w.WriteHeader(500)
		io.WriteString(w, `{"ok":false,"reason":"目录不可读"}`)
		return
	}
	type entry struct {
		Name  string `json:"name"`
		Size  string `json:"size"`
		Type  string `json:"type"`
		IsDir bool   `json:"is_dir"`
	}
	list := []entry{}
	for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		if line == "" {
			continue
		}
		f := strings.SplitN(line, "\t", 3)
		if len(f) < 3 {
			continue
		}
		list = append(list, entry{f[0], f[1], f[2], strings.Contains(f[2], "directory")})
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{"ok": true, "path": p, "entries": list})
}

// GET /api/file?path=/sdcard/a.txt  下载
func handleFileGet(w http.ResponseWriter, r *http.Request) {
	if !needAdmin(w, r) {
		return
	}
	p := r.URL.Query().Get("path")
	if !inRoot(p) {
		w.WriteHeader(403)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	out, err := fileExec(ctx, nil, "cat", p)
	if err != nil {
		w.WriteHeader(404)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+path.Base(p)+"\"")
	w.Write(out)
}

// POST /api/file?path=/sdcard/a.txt  上传（body 为原始字节）
func handleFilePut(w http.ResponseWriter, r *http.Request) {
	if !needAdmin(w, r) {
		return
	}
	p := r.URL.Query().Get("path")
	if !inRoot(p) {
		w.WriteHeader(403)
		return
	}
	// 上传要支持「换身份重试」，所以先把 body 落到临时文件，避免第一次尝试就把流读空。
	// 临时文件优先放应用数据目录（磁盘卷），避免 /tmp 是 tmpfs 时大文件上传吃光内存。
	body := http.MaxBytesReader(w, r.Body, 1<<30)
	tmpDir := VAR_DIR
	if err := os.MkdirAll(tmpDir, 0755); err != nil {
		tmpDir = ""
	}
	tmp, err := os.CreateTemp(tmpDir, "fncast-upload-*")
	if err != nil && tmpDir != "" {
		tmp, err = os.CreateTemp("", "fncast-upload-*")
	}
	if err != nil {
		w.WriteHeader(500)
		io.WriteString(w, `{"ok":false,"error":"无法创建上传临时文件"}`)
		return
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, body); err != nil {
		tmp.Close()
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			io.WriteString(w, `{"ok":false,"error":"文件超过 1 GB 上限，请换小一点的 APK 或文件"}`)
			return
		}
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, `{"ok":false,"error":"上传中断，请重试"}`)
		return
	}
	tmp.Close()

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Minute)
	defer cancel()
	var runErr error
	for _, ident := range fileExecIdents {
		f, oerr := os.Open(tmp.Name())
		if oerr != nil {
			runErr = oerr
			break
		}
		full := append(append([]string{"exec", "-i"}, ident...), container, "sh", "-c", `cat > "$1"`, "sh", p)
		cmd := exec.CommandContext(ctx, dockerBin(), full...)
		cmd.Stdin = f
		runErr = cmd.Run()
		f.Close()
		if runErr == nil {
			break
		}
	}
	if runErr != nil {
		w.WriteHeader(500)
		io.WriteString(w, `{"ok":false}`)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	io.WriteString(w, `{"ok":true}`)
}

// POST /api/apk/install?path=/sdcard/Download/app.apk
// 上传与安装分成两个动作：文件上传成功后由前端明确询问用户，只有确认后才调用这里。
func handleAPKInstall(w http.ResponseWriter, r *http.Request) {
	if !needAdmin(w, r) {
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	p := r.URL.Query().Get("path")
	if !inRoot(p) || !strings.EqualFold(path.Ext(p), ".apk") {
		http.Error(w, "invalid apk path", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()
	// 【2026-12-10】大包安装可能把 redroid 容器撞死。
	// 实测：296MB 微信，宿主 7.4GB、容器 mem_limit 4GB，安装到一半 docker 记录
	// ExitCode=137（OOM kill），之后 adb 断连、GMS 安装卡在「等容器启动」。
	// 根因是 pm install 的「解压 + dexopt」峰值可达包体的 2~3 倍。
	// 【口径修正】这里只提醒、不拦截：把「能不能装」的决定权留给用户。
	// 装大包是用户的正常需求，直接 507 拒绝等于替用户把路堵死；
	// 正确做法是提前说清风险（返回 warning），安装照常进行，失败时再给明确归因。
	apkMB := containerFileSizeMB(p)
	warn := ""
	if availMB := hostMemAvailableMB(); apkMB > 0 && availMB > 0 {
		needMB := apkMB*5/2 + 256 // 包体 2.5 倍 + 固定余量
		if needMB > availMB {
			warn = fmt.Sprintf(
				"宿主可用内存偏紧：安装包约 %d MB，按经验解压与 dexopt 峰值需要约 %d MB 空闲内存，当前只有 %d MB。"+
					"如果安装中途 redroid 容器消失（表现为「装到一半整个 AOSP 没了」），请先停掉 NAS 上其他占内存的服务再重试。"+
					"本次仍会继续安装。",
				apkMB, needMB, availMB)
		}
	}
	// -d 允许用户主动上传旧版覆盖；部分 AOSP 版本不支持该参数时回退普通覆盖安装。
	// 【2026-12-18 修】pm install 以 root 身份执行时打不开 /sdcard —— /sdcard 是 FUSE 挂载，
	// 只对普通应用可见，root 进去就是空的。实测报 "Can't open file: /sdcard/Download/x.apk"，
	// 群友反馈的「网页上传 APK 装不上」正是这条。先把包复制到 /data/local/tmp 再装。
	const installAPK = `set -eu
src="$1"
case "$src" in
  /data/local/tmp/*) stage="$src" ;;
  *)
    dir=$(mktemp -d /data/local/tmp/yunxia-install.XXXXXXXX)
    trap 'rm -f "$dir/package.apk"; rmdir "$dir"' EXIT
    chmod 755 "$dir"
    stage="$dir/package.apk"
    cp -- "$src" "$stage"
    chmod 644 "$stage"
    ;;
esac
if result=$(pm install -r -d "$stage" 2>&1); then
  printf '%s\n' "$result"
else
  rc=$?
  printf '%s\n' "$result"
  case "$result" in
    *"Unknown option: -d"*) pm install -r "$stage" ;;
    *) exit "$rc" ;;
  esac
fi`
	cmd := exec.CommandContext(ctx, dockerBin(), "exec", "-u", "0", container, "sh", "-c", installAPK, "sh", p)
	out, err := cmd.CombinedOutput()
	msg := strings.TrimSpace(string(out))
	if len(msg) > 8192 {
		msg = msg[len(msg)-8192:]
	}
	ok := err == nil && strings.Contains(strings.ToLower(msg), "success")
	// 【2026-12-18】把最常见的两种「装不上」翻译成用户能自己处理的话，
	// 不再只甩一行 INSTALL_FAILED_OLDER_SDK（群友截图里就是这条）。
	if !ok {
		switch {
		case strings.Contains(msg, "OLDER_SDK") || strings.Contains(msg, "Requires newer sdk version"):
			msg += "\n\n[版本不匹配] 这个 APK 要求更高的 Android 版本（例如 minSdk 33 需要 Android 13 及以上），" +
				"当前容器是 Android " + currentAndroidVer() + "。请到「设置 → 系统版本」把容器切到更高的 Android 版本后再安装；" +
				"也可以换用兼容当前版本的旧版 APK。"
		case strings.Contains(msg, "INSTALL_FAILED_NO_MATCHING_ABIS"):
			msg += "\n\n[架构不匹配] 这个 APK 只包含与当前容器 CPU 架构不符的原生库（arm64/x86_64），换对应架构的包再装。"
		case strings.Contains(msg, "INSTALL_FAILED_DEPRECATED_SDK_VERSION"):
			msg += "\n\n[应用版本过旧] Android 系统拒绝安装此 APK 的目标版本。请向应用发布方获取兼容当前 Android 的版本。"
		case strings.Contains(msg, "INSTALL_FAILED_MISSING_SPLIT"):
			msg += "\n\n[安装包不完整] 缺少该应用所需的分包。请使用发布方提供的完整 APK 或官方安装渠道。"
		case strings.Contains(msg, "INSTALL_FAILED_UPDATE_INCOMPATIBLE"):
			msg += "\n\n[更新不兼容] 检查新旧安装包是否来自同一发布渠道并使用相同签名。保留现有数据，先确认正确的更新包。"
		case strings.Contains(msg, "INSUFFICIENT_STORAGE"):
			msg += "\n\n[空间不足] 容器数据盘剩余空间不足，清理后再装。"
		}
	}
	if !ok && containerRunning() {
		// 容器还活着，说明只是这次安装本身失败，不需要额外归因
	} else if !ok && !containerRunning() {
		msg += "\n\n[容器已退出] 安装过程中 redroid 容器被系统回收。最常见原因是宿主可用内存不足（大包解压 + dexopt 峰值可达包体的 2~3 倍）；" +
			"其次才是安装包本身损坏或不兼容。容器已由守护进程自动拉起，稍等 30~60 秒再试，或先释放宿主内存。"
	}
	if ok {
		// 修正 /data/app 权限并刷新 Launcher 图标；脚本缺失不影响安装结果。
		if APP_DEST != "" {
			_ = exec.Command("bash", path.Join(APP_DEST, "scripts", "fix_app_icons.sh")).Run()
			_ = exec.Command("bash", path.Join(APP_DEST, "scripts", "app_desktop_sync.sh")).Run()
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if !ok {
		w.WriteHeader(http.StatusInternalServerError)
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": ok, "output": msg, "warning": warn})
}

// currentAndroidVer 读容器当前的 Android 发行版本号（如 12、13），读不到返回 "未知"。
// 只用于给安装失败的用户一句能看懂的解释，不影响任何安装逻辑。
func currentAndroidVer() string {
	out, err := exec.Command(dockerBin(), "exec", container, "getprop", "ro.build.version.release").Output()
	if err != nil {
		return "未知"
	}
	v := strings.TrimSpace(string(out))
	if v == "" {
		return "未知"
	}
	return v
}

// containerFileSizeMB 取容器内文件大小（MB）。取不到返回 0，表示「不做内存评估」。
func containerFileSizeMB(p string) int {
	out, err := exec.Command(dockerBin(), "exec", container, "stat", "-c", "%s", p).Output()
	if err != nil {
		return 0
	}
	n, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	if err != nil || n <= 0 {
		return 0
	}
	return int(n / (1024 * 1024))
}

// hostMemAvailableMB 读宿主 /proc/meminfo 的 MemAvailable（MB）。取不到返回 0。
func hostMemAvailableMB() int {
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(b), "\n") {
		if !strings.HasPrefix(line, "MemAvailable:") {
			continue
		}
		f := strings.Fields(line)
		if len(f) >= 2 {
			if kb, e := strconv.Atoi(f[1]); e == nil {
				return kb / 1024
			}
		}
		return 0
	}
	return 0
}

// containerRunning 判断 redroid 容器当前是否在运行。
func containerRunning() bool {
	out, err := exec.Command(dockerBin(), "inspect", "-f", "{{.State.Running}}", container).Output()
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(out)) == "true"
}

// POST /api/files/mkdir?path=/sdcard/x
func handleMkdir(w http.ResponseWriter, r *http.Request) {
	if !needAdmin(w, r) {
		return
	}
	p := r.URL.Query().Get("path")
	if !inRoot(p) {
		w.WriteHeader(403)
		return
	}
	if _, err := fileExec(context.Background(), nil, "mkdir", "-p", p); err != nil {
		w.WriteHeader(500)
		io.WriteString(w, `{"ok":false}`)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	io.WriteString(w, `{"ok":true}`)
}

// POST /api/files/rm?path=/sdcard/x  删除（禁止根目录）
func handleRm(w http.ResponseWriter, r *http.Request) {
	if !needAdmin(w, r) {
		return
	}
	p := r.URL.Query().Get("path")
	if !inRoot(p) {
		w.WriteHeader(403)
		return
	}
	for _, rt := range fileRoots {
		if path.Clean(p) == rt {
			w.WriteHeader(400)
			io.WriteString(w, `{"ok":false,"reason":"不允许删除根目录"}`)
			return
		}
	}
	if _, err := fileExec(context.Background(), nil, "rm", "-rf", p); err != nil {
		w.WriteHeader(500)
		fmt.Fprint(w, `{"ok":false}`)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	io.WriteString(w, `{"ok":true}`)
}
