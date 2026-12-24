// virtkbd：在容器里造一个常驻的内置键盘（uinput），并把它挂到 /dev/input 下。
//
// 背景：redroid 14 的 input 子系统一个键盘都没有。scrcpy 5.x 的 Controller 构造时
// 会 KeyCharacterMap.load(VIRTUAL_KEYBOARD)，内部取 InputManagerGlobal.getInputDevice(-1)，
// 而 AOSP 只有在"存在内置键盘"时才会建立 id=-1 的 Virtual 设备；没有内置键盘
// （dumpsys input 里 BuiltInKeyboardId: -2）就返回 null -> NPE -> 控制通道建立即断
// -> 视频流 EOF -> 采集反复重建（表象是「有帧率但划不动」）。
//
// 关键点：设备名必须用 AOSP 认的内置键盘名 "gpio-keys"，否则 EventHub 会把它标成
// builtinKeyboard=false（实测叫 yunxia-virt-kbd / Power Button 都不算内置键盘）。
// 另外容器 /dev 是独立 tmpfs，内核在宿主 devtmpfs 建的 event 节点不会自动出现，
// 所以这里创建后自己从 /proc/bus/input/devices 读回主次设备号再 mknod 到容器内。
//
// 用法：virtkbd（常驻，收到 SIGTERM 时销毁设备并退出）
package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	uiSetEvBit   = 0x40045564
	uiSetKeyBit  = 0x40045565
	uiDevCreate  = 0x5501
	uiDevDestroy = 0x5502
	evSyn        = 0x00
	evKey        = 0x01
	// 设备名必须以 "-keypad" 结尾：AOSP 的 idc 默认规则是「名字以 -keypad 结尾即
	// keyboard.builtIn=1」，这样才会被判定为内置键盘，系统才建立 id=-1 的 Virtual 设备。
	// 实测叫 gpio-keys / yunxia-virt-kbd 都是 builtinKeyboard=false，BuiltInKeyboardId 仍是 -2。
	devName = "yunxia-keypad"
)

func ioctl(fd, req, arg uintptr) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, req, arg)
	if errno != 0 {
		return errno
	}
	return nil
}

func buildDevStruct() []byte {
	buf := make([]byte, 80+8+4+64*4*4)
	copy(buf[0:80], devName)
	off := 80
	binary.LittleEndian.PutUint16(buf[off:], 0x19)     // BUS_HOST，与内核 gpio-keys 一致
	binary.LittleEndian.PutUint16(buf[off+2:], 0x0001) // vendor
	binary.LittleEndian.PutUint16(buf[off+4:], 0x0001) // product
	binary.LittleEndian.PutUint16(buf[off+6:], 0x0001) // version
	return buf
}

// 从 /proc/bus/input/devices 找到自己那一块拿 event 名（容器内 /proc 能看到宿主内核的
// input 设备表），再从 /sys/class/input/<event>/dev 读主次设备号（容器内 sysfs 由
// ueventd 维护，eventN 下带 dev 文件；inputN 目录在容器里不存在，不能走那条路）。
func locateSelf() (string, int, int, bool) {
	data, err := os.ReadFile("/proc/bus/input/devices")
	if err != nil {
		return "", 0, 0, false
	}
	blocks := strings.Split(string(data), "\n\n")
	for _, b := range blocks {
		if !strings.Contains(b, "N: Name=\""+devName+"\"") {
			continue
		}
		evName := ""
		for _, line := range strings.Split(b, "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "H: Handlers=") {
				for _, h := range strings.Fields(strings.TrimPrefix(line, "H: Handlers=")) {
					if strings.HasPrefix(h, "event") {
						evName = h
					}
				}
			}
		}
		if evName == "" {
			continue
		}
		devRaw, err := os.ReadFile("/sys/class/input/" + evName + "/dev")
		if err != nil {
			continue
		}
		parts := strings.Split(strings.TrimSpace(string(devRaw)), ":")
		if len(parts) != 2 {
			continue
		}
		major, _ := strconv.Atoi(parts[0])
		minor, _ := strconv.Atoi(parts[1])
		return evName, major, minor, true
	}
	return "", 0, 0, false
}

func attachNode() {
	node := "/dev/input/event0"
	for i := 0; i < 20; i++ {
		evName, major, minor, ok := locateSelf()
		if ok {
			node = "/dev/input/" + evName
			_ = os.Remove(node)
			dev := int((major << 8) | minor)
			if err := syscall.Mknod(node, syscall.S_IFCHR|0666, dev); err != nil {
				fmt.Fprintln(os.Stderr, "mknod", node, err)
				return
			}
			_ = os.Chmod(node, 0666)
			fmt.Printf("virtkbd attached %s (%d:%d)\n", node, major, minor)
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	fmt.Fprintln(os.Stderr, "virtkbd: 未能在 /proc/bus/input/devices 里找到自己")
}

func main() {
	_ = os.MkdirAll("/dev/input", 0755)
	f, err := os.OpenFile("/dev/uinput", os.O_WRONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		fmt.Fprintln(os.Stderr, "open /dev/uinput:", err)
		os.Exit(1)
	}
	defer f.Close()
	fd := f.Fd()

	if err := ioctl(fd, uiSetEvBit, evSyn); err != nil {
		fmt.Fprintln(os.Stderr, "set evbit syn:", err)
		os.Exit(1)
	}
	if err := ioctl(fd, uiSetEvBit, evKey); err != nil {
		fmt.Fprintln(os.Stderr, "set evbit key:", err)
		os.Exit(1)
	}
	for code := 0; code < 128; code++ {
		_ = ioctl(fd, uiSetKeyBit, uintptr(code))
	}
	if _, err := f.Write(buildDevStruct()); err != nil {
		fmt.Fprintln(os.Stderr, "write user_dev:", err)
		os.Exit(1)
	}
	if err := ioctl(fd, uiDevCreate, 0); err != nil {
		fmt.Fprintln(os.Stderr, "dev create:", err)
		os.Exit(1)
	}
	fmt.Printf("virtkbd created pid=%d\n", os.Getpid())
	attachNode()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)
	<-sig
	_ = ioctl(fd, uiDevDestroy, 0)
	fmt.Println("virtkbd destroyed")
}
