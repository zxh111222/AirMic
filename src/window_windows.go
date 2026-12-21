package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"unsafe"

	webview "github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

var winMu sync.Mutex
var window webview.WebView

func tailCommand(ctx context.Context, path string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd
}

func runWindow(url string) {
	if version, err := webviewloader.GetInstalledVersion(); err != nil || version == "" {
		startupError("请先安装 Microsoft Edge WebView2 运行时，再打开声桥。下载地址见随附说明。", false)
		return
	}
	root := os.Getenv("LOCALAPPDATA")
	view := webview.NewWithOptions(webview.WebViewOptions{
		DataPath: filepath.Join(root, "AirMic", "WebView"), AutoFocus: true,
		WindowOptions: webview.WindowOptions{Title: "声桥 AirMic", Width: 890, Height: 600, Center: true, IconId: 1},
	})
	if view == nil {
		startupError("无法创建窗口，请先安装 Microsoft Edge WebView2 运行时。", false)
		return
	}
	winMu.Lock()
	window = view
	winMu.Unlock()
	defer view.Destroy()
	view.SetSize(755, 520, webview.HintMin)
	dark := uint32(1)
	windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute").Call(uintptr(view.Window()), 20, uintptr(unsafe.Pointer(&dark)), 4)
	view.Init(`for(const name of ['dragover','drop'])window.addEventListener(name,e=>e.preventDefault(),true)`)
	view.Navigate(url)
	view.Run()
	winMu.Lock()
	window = nil
	winMu.Unlock()
}
func stopWindow() {
	winMu.Lock()
	defer winMu.Unlock()
	if window != nil {
		window.Terminate()
	}
}
func windowStatus(state int) {}
func preventIdleSleep() (func(), error) {
	// REASON_CONTEXT, Version 0, POWER_REQUEST_CONTEXT_SIMPLE_STRING.
	reason, _ := windows.UTF16PtrFromString("AirMic · 等待麦克风连接")
	ctx := struct {
		Version, Flags uint32
		Text           *uint16
		Padding        [2]uintptr
	}{Flags: 1, Text: reason}
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	handle, _, _ := kernel.NewProc("PowerCreateRequest").Call(uintptr(unsafe.Pointer(&ctx)))
	if handle == 0 || windows.Handle(handle) == windows.InvalidHandle {
		return nil, fmt.Errorf("无法创建电源请求")
	}
	const systemRequired = 1
	ok, _, _ := kernel.NewProc("PowerSetRequest").Call(handle, systemRequired)
	if ok == 0 {
		windows.CloseHandle(windows.Handle(handle))
		return nil, fmt.Errorf("系统未允许防止自动睡眠")
	}
	return func() {
		kernel.NewProc("PowerClearRequest").Call(handle, systemRequired)
		windows.CloseHandle(windows.Handle(handle))
	}, nil
}
func startupError(reason string, cli bool) {
	if cli {
		fmt.Fprintln(os.Stderr, reason)
		return
	}
	title, _ := windows.UTF16PtrFromString("声桥 AirMic")
	msg, _ := windows.UTF16PtrFromString(reason)
	windows.NewLazySystemDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(msg)), uintptr(unsafe.Pointer(title)), 0x10)
}
func openSettings(action string) error {
	target := "ms-settings:sound"
	switch action {
	case "cloudflare":
		target = "https://developers.cloudflare.com/tunnel/"
	case "tailscale":
		target = "https://tailscale.com/download"
	case "driver":
		target = "https://vb-audio.com/Cable/"
	case "permissions":
		target = "ms-settings:privacy-microphone"
	}
	cmd := exec.Command(filepath.Join(os.Getenv("WINDIR"), "explorer.exe"), target)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}
