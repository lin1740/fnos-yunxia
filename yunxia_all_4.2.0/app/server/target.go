package main

// 投屏目标选择。默认目标仍是本应用管理的 redroid 容器；局域网 ADB
// 设备必须先由管理员显式连接并选择，绝不自动接管扫描到的设备。

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const localTarget = "container:yunxia-redroid"

func activeTargetPath() string { return filepath.Join(varDir(), "active_target") }
func activeTarget() string {
	b, err := os.ReadFile(activeTargetPath())
	if err != nil || strings.TrimSpace(string(b)) == "" {
		return localTarget
	}
	return strings.TrimSpace(string(b))
}
func activeADBSerial() (string, bool) {
	t := activeTarget()
	if strings.HasPrefix(t, "adb:") {
		return strings.TrimPrefix(t, "adb:"), true
	}
	return "", false
}
func saveActiveTarget(t string) error {
	// 使目标文件、待发缓存和控制目标同时切换。
	videoSendMu.Lock()
	defer videoSendMu.Unlock()
	if err := os.MkdirAll(varDir(), 0750); err != nil {
		return err
	}
	tmp := activeTargetPath() + ".tmp"
	if err := os.WriteFile(tmp, []byte(t+"\n"), 0640); err != nil {
		return err
	}
	if err := os.Rename(tmp, activeTargetPath()); err != nil {
		return err
	}
	selectVideoLocked(t)
	return nil
}

// activeTargetString 返回当前投屏目标（adb:host:port 或 container:name）。
func activeTargetString() string {
	b, err := os.ReadFile(activeTargetPath())
	if err != nil {
		return localTarget
	}
	if s := strings.TrimSpace(string(b)); s != "" {
		return s
	}
	return localTarget
}

// cmdOutputTimeout / cmdRunTimeout 给 docker exec / adb 探测加硬超时，避免 Docker
// 守护繁忙时采集初始化或分辨率探测无限挂起（表现为页面白屏、画面迟迟不出来）。
func cmdOutputTimeout(d time.Duration, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	return exec.CommandContext(ctx, name, args...).Output()
}

func cmdRunTimeout(d time.Duration, name string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	return exec.CommandContext(ctx, name, args...).Run()
}

func targetOutputTimeout(d time.Duration, args ...string) ([]byte, error) {
	if serial, ok := activeADBSerial(); ok {
		return cmdOutputTimeout(d, bin("adb"), append([]string{"-s", serial, "shell"}, args...)...)
	}
	return cmdOutputTimeout(d, dockerBin(), "exec", "-u", "0", container, "/system/bin/sh", "-c", shellJoin(args))
}

func targetCommand(args ...string) *exec.Cmd {
	if serial, ok := activeADBSerial(); ok {
		return exec.Command(bin("adb"), append([]string{"-s", serial, "shell"}, args...)...)
	}
	// redroid 里的 monkey 等是没写 shebang 的 shell 脚本，直接 docker exec
	// 会报 "exec /bin/monkey: exec format error"，必须交给容器内 sh -c 执行。
	return exec.Command(dockerBin(), "exec", "-u", "0", container, "/system/bin/sh", "-c", shellJoin(args))
}

// shellJoin 把参数拼成一条可交给 sh -c 的命令，逐个加单引号转义。
func shellJoin(args []string) string {
	out := make([]string, 0, len(args))
	for _, a := range args {
		out = append(out, "'"+strings.ReplaceAll(a, "'", `'\''`)+"'")
	}
	return strings.Join(out, " ")
}
func targetStreamCommand(args ...string) *exec.Cmd {
	if serial, ok := activeADBSerial(); ok {
		return adbCmd(append([]string{"-s", serial, "exec-out"}, args...)...)
	}
	return exec.Command(dockerBin(), append([]string{"exec", "-u", "0", container}, args...)...)
}

// targetStreamCommandFor 为多画面会话绑定明确设备，避免依赖全局 activeTarget。
// 目标只能来自已连接设备清单；调用方必须先通过 validStreamTarget 校验。
func targetStreamCommandFor(target string, args ...string) *exec.Cmd {
	if strings.HasPrefix(target, "adb:") {
		serial := strings.TrimPrefix(target, "adb:")
		return exec.Command(bin("adb"), append([]string{"-s", serial, "exec-out"}, args...)...)
	}
	name := strings.TrimPrefix(target, "container:")
	if name == "" {
		name = container
	}
	return exec.Command(dockerBin(), append([]string{"exec", "-u", "0", name}, args...)...)
}

func validStreamTarget(target string) bool {
	if target == localTarget || target == "container:"+container {
		return true
	}
	if !strings.HasPrefix(target, "adb:") {
		return false
	}
	id := strings.TrimPrefix(target, "adb:")
	for _, d := range listDevices() {
		if d.Kind == "adb" && d.ID == id && d.State == "online" {
			return true
		}
	}
	return false
}
