package main

/*
#cgo CFLAGS: -mmacosx-version-min=13.0
#cgo LDFLAGS: -framework Foundation -framework AudioToolbox -framework CoreAudio -framework AppKit -framework WebKit -framework AVFoundation -mmacosx-version-min=13.0
#include "bridge_darwin.h"
*/
import "C"
import (
	"encoding/json"
	"fmt"
	"unsafe"
)

func routes() routeList {
	data := C.am_devices()
	defer C.free(unsafe.Pointer(data))
	var result routeList
	json.Unmarshal([]byte(C.GoString(data)), &result)
	return result
}
func selectInput(id string) error {
	uid := C.CString(id)
	defer C.free(unsafe.Pointer(uid))
	if err := C.am_select_input(uid); err != 0 {
		return fmt.Errorf("无法切换输入设备 (%d)，请在声音设置中选择", err)
	}
	return nil
}

type macSink struct{ queue *C.AMQueue }

func openSink(id string) (audioSink, error) {
	uid := C.CString(id)
	defer C.free(unsafe.Pointer(uid))
	var status C.int
	q := C.am_open(uid, &status)
	if q == nil {
		return nil, fmt.Errorf("无法打开虚拟设备 (%d)，请检查声音设置", status)
	}
	return &macSink{q}, nil
}
func (a *macSink) Write(frame []int16) error {
	if len(frame) != quantum {
		return fmt.Errorf("播放缓冲长度有误")
	}
	if rc := C.am_write(a.queue, (*C.int16_t)(unsafe.Pointer(&frame[0]))); rc != 0 {
		return fmt.Errorf("虚拟设备已停止响应 (%d)", rc)
	}
	return nil
}
func (a *macSink) Close() { C.am_close(a.queue) }
func startProbe(id string) (func() float64, error) {
	uid := C.CString(id)
	defer C.free(unsafe.Pointer(uid))
	var status C.int
	p := C.am_probe_start(uid, &status)
	if p == nil {
		return nil, fmt.Errorf("无法读取虚拟输入 (%d)，请检查麦克风权限", status)
	}
	return func() float64 { return float64(C.am_probe_end(p)) }, nil
}
