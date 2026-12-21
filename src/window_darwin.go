package main

/*
#cgo LDFLAGS: -framework IOKit
#include "bridge_darwin.h"
*/
import "C"
import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"unsafe"
)

func tailCommand(ctx context.Context, path string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = append(os.Environ(), "TAILSCALE_BE_CLI=1")
	return cmd
}

func runWindow(url string) {
	s := C.CString(url)
	defer C.free(unsafe.Pointer(s))
	C.am_window(s)
}
func stopWindow()            { C.am_quit() }
func windowStatus(state int) { C.am_set_status(C.int(state)) }
func preventIdleSleep() (func(), error) {
	id := C.am_keep_awake()
	if id == 0 {
		return nil, fmt.Errorf("系统未允许防止自动睡眠")
	}
	return func() { C.am_release_awake(id) }, nil
}
func startupError(reason string, cli bool) {
	if cli {
		fmt.Fprintln(os.Stderr, reason)
		return
	}
	s := C.CString(reason)
	defer C.free(unsafe.Pointer(s))
	C.am_error(s)
}
func openSettings(action string) error {
	url := "x-apple.systempreferences:com.apple.Sound-Settings.extension?input"
	switch action {
	case "cloudflare":
		url = "https://developers.cloudflare.com/tunnel/"
	case "tailscale":
		url = "https://tailscale.com/download"
	case "driver":
		url = "https://existential.audio/blackhole/"
	case "permissions":
		url = "x-apple.systempreferences:com.apple.preference.security?Privacy_Microphone"
	case "microphone":
		url = "https://support.apple.com/zh-cn/102546"
	}
	return exec.Command("/usr/bin/open", url).Run()
}
