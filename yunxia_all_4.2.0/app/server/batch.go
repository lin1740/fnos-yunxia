package main

import (
	"archive/zip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func handleBatchApps(w http.ResponseWriter, r *http.Request) {
	fail := func(status int, reason string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		writeJSON(w, map[string]any{"ok": false, "reason": reason})
	}
	if roleOf(r) != "admin" {
		fail(403, "仅管理员可批量操作")
		return
	}
	if r.Method != http.MethodPost {
		fail(405, "需使用 POST")
		return
	}
	var in struct {
		Action, Package, Path string
		Targets               []string
	}
	raw := r.Header.Get("Content-Type") == "application/vnd.android.package-archive"
	if raw {
		in.Action = "install"
		in.Targets = r.URL.Query()["target"]
	} else if !strings.EqualFold(strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]), "application/json") || json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&in) != nil {
		fail(400, "批量请求格式错误")
		return
	}
	if len(in.Targets) < 1 || len(in.Targets) > 8 {
		fail(400, "请勾选 1 至 8 台设备")
		return
	}
	if in.Action != "install" && ((in.Action != "start" && in.Action != "stop") || !packageNameRE.MatchString(in.Package)) {
		fail(400, "请选择可启动的应用")
		return
	}
	serials := []string{}
	ids := []string{}
	seen := map[string]bool{}
	for _, t := range in.Targets {
		s, e := targetADBSerial(t)
		if e != nil {
			fail(409, "设备离线或未授权，请刷新设备列表")
			return
		}
		if !seen[s] {
			serials = append(serials, s)
			ids = append(ids, t)
			seen[s] = true
		}
	}
	run := func(args ...string) ([]byte, error) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
		defer cancel()
		c := exec.CommandContext(ctx, adbBin(), args...)
		c.Env = adbCmd().Env
		c.WaitDelay = 2 * time.Second
		return c.CombinedOutput()
	}
	apk := ""
	if in.Action == "install" {
		tmpDir := VAR_DIR
		if e := os.MkdirAll(tmpDir, 0755); e != nil {
			tmpDir = ""
		}
		f, e := os.CreateTemp(tmpDir, "yunxia-batch-*.apk")
		if e != nil && tmpDir != "" {
			f, e = os.CreateTemp("", "yunxia-batch-*.apk")
		}
		if e != nil {
			fail(500, "无法暂存 APK，请检查剩余空间")
			return
		}
		apk = f.Name()
		defer os.Remove(apk)
		if raw {
			_, e = io.Copy(f, http.MaxBytesReader(w, r.Body, 1<<30))
			if ce := f.Close(); e != nil || ce != nil {
				fail(413, "上传失败，请检查空间及 1 GB 大小限制")
				return
			}
		} else {
			f.Close()
			if filepath.Clean(in.Path) != in.Path || !strings.HasPrefix(in.Path, "/sdcard/Download/") || !strings.HasSuffix(strings.ToLower(in.Path), ".apk") {
				fail(400, "请使用 Download 目录中的 APK")
				return
			}
			src, e := targetADBSerial(activeTarget())
			if e != nil {
				fail(409, "源设备不可用")
				return
			}
			if _, e = run("-s", src, "pull", in.Path, apk); e != nil {
				fail(409, "源设备无法读取该 APK，请重新选择文件")
				return
			}
		}
		z, e := zip.OpenReader(apk)
		if e != nil {
			fail(400, "无法读取 APK，请检查文件是否完整")
			return
		}
		_, e = z.Open("AndroidManifest.xml")
		z.Close()
		if e != nil {
			fail(400, "缺少 AndroidManifest.xml，请选择独立 APK")
			return
		}
	}
	results := map[string]string{}
	for i, s := range serials {
		if r.Context().Err() != nil {
			return
		}
		args := []string{"-s", s}
		switch in.Action {
		case "start":
			args = append(args, "shell", "am", "start", "-W", "-a", "android.intent.action.MAIN", "-c", "android.intent.category.LAUNCHER", "-p", in.Package)
		case "stop":
			args = append(args, "shell", "am", "force-stop", in.Package)
		default:
			args = append(args, "install", "-r", apk)
		}
		out, e := run(args...)
		msg := strings.TrimSpace(string(out))
		if e != nil || strings.Contains(msg, "Error:") || strings.Contains(msg, "Exception") || in.Action == "install" && !strings.Contains(msg, "Success") {
			if msg == "" {
				msg = "操作超时或设备已离线"
			}
			results[ids[i]] = "失败：" + msg
		} else {
			results[ids[i]] = "成功"
		}
	}
	writeJSON(w, map[string]any{"ok": true, "results": results, "file": filepath.Base(in.Path)})
}
