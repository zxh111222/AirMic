package main

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"strings"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Use explicit endpoint IDs, never WAVE_MAPPER for playback or capture.
// VB-CABLE calls its rendering endpoint "Input" and its recording end "Output".
var (
	mm               = windows.NewLazySystemDLL("winmm.dll")
	waveOutOpen      = mm.NewProc("waveOutOpen")
	waveOutPrepare   = mm.NewProc("waveOutPrepareHeader")
	waveOutWrite     = mm.NewProc("waveOutWrite")
	waveOutReset     = mm.NewProc("waveOutReset")
	waveOutUnprepare = mm.NewProc("waveOutUnprepareHeader")
	waveOutClose     = mm.NewProc("waveOutClose")
	waveInOpen       = mm.NewProc("waveInOpen")
	waveInPrepare    = mm.NewProc("waveInPrepareHeader")
	waveInAdd        = mm.NewProc("waveInAddBuffer")
	waveInStart      = mm.NewProc("waveInStart")
	waveInReset      = mm.NewProc("waveInReset")
	waveInUnprepare  = mm.NewProc("waveInUnprepareHeader")
	waveInClose      = mm.NewProc("waveInClose")
)

type waveFormat struct {
	Tag, Channels      uint16
	Rate, AvgBytes     uint32
	Align, Bits, Extra uint16
}

var pcm16 = waveFormat{1, 2, rate, rate * 4, 4, 16, 0}

type waveCaps struct {
	MID, PID           uint16
	Version            uint32
	Name               [32]uint16
	Formats            uint32
	Channels, Reserved uint16
	Support            uint32
}
type header struct {
	Data             *int16
	Length, Recorded uint32
	User             uintptr
	Flags, Loops     uint32
	Next, Reserved   uintptr
}

const whSize = unsafe.Sizeof(header{})
const mapperPreferredGet = 0x2000 + 21
const callbackEvent = 0x00050000
const headerDone = 1

func names(input bool) map[uintptr]string {
	prefix := "waveOut"
	if input {
		prefix = "waveIn"
	}
	num, _, _ := mm.NewProc(prefix + "GetNumDevs").Call()
	caps := mm.NewProc(prefix + "GetDevCapsW")
	items := make(map[uintptr]string)
	for i := uintptr(0); i < num; i++ {
		var c waveCaps
		sz := unsafe.Sizeof(c)
		if input {
			sz -= 4
		}
		if code, _, _ := caps.Call(i, uintptr(unsafe.Pointer(&c)), sz); code == 0 {
			items[i] = windows.UTF16ToString(c.Name[:])
		}
	}
	return items
}
func cableName(name string, input bool) string {
	upper := strings.ToUpper(name)
	suffix := " INPUT"
	if input {
		suffix = " OUTPUT"
	}
	for _, k := range []string{"CABLE", "CABLE-A", "CABLE-B", "CABLE-C", "CABLE-D"} {
		if strings.HasPrefix(upper, k+suffix+" (") || upper == k+suffix {
			return k
		}
	}
	return ""
}
func routes() routeList {
	inputs, outputs := names(true), names(false)
	var current, flags uint32
	e, _, _ := mm.NewProc("waveInMessage").Call(uintptr(0xffffffff), mapperPreferredGet,
		uintptr(unsafe.Pointer(&current)), uintptr(unsafe.Pointer(&flags)))
	result := routeList{Devices: []device{}}
	if e == 0 {
		result.Default = inputs[uintptr(current)]
	}
	for _, key := range []string{"CABLE", "CABLE-A", "CABLE-B", "CABLE-C", "CABLE-D"} {
		in, output := "", ""
		for _, label := range inputs {
			if cableName(label, true) == key {
				in = label
			}
		}
		for _, label := range outputs {
			if cableName(label, false) == key {
				output = label
			}
		}
		if in == "" || output == "" {
			continue
		}
		result.Devices = append(result.Devices, device{key, key + " Input", key + " Output", in == result.Default})
		if in == result.Default {
			result.Default = key + " Output"
		}
	}
	return result
}
func findWaveID(key string, input bool) (uintptr, error) {
	for id, label := range names(input) {
		if key != "" && cableName(label, input) == key {
			return id, nil
		}
	}
	return 0, errors.New("找不到 VB-CABLE，请检查声音设置")
}
func selectInput(id string) error { return openSettings("sound") }

type waveBlock struct {
	h        header
	data     [quantum * 2]int16
	sent     bool
	prepared bool
}
type windowsSink struct {
	handle uintptr
	evt    windows.Handle
	pin    runtime.Pinner
	blocks [3]waveBlock
	index  int
}

func openSink(key string) (audioSink, error) {
	id, err := findWaveID(key, false)
	if err != nil {
		return nil, err
	}
	s := new(windowsSink)
	s.evt, err = windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return nil, err
	}
	code, _, _ := waveOutOpen.Call(uintptr(unsafe.Pointer(&s.handle)), id, uintptr(unsafe.Pointer(&pcm16)), uintptr(s.evt), 0, callbackEvent)
	if code != 0 {
		windows.CloseHandle(s.evt)
		return nil, fmt.Errorf("无法打开虚拟设备 (%d)", code)
	}
	s.pin.Pin(s)
	for i := range s.blocks {
		b := &s.blocks[i]
		b.h.Data = &b.data[0]
		b.h.Length = uint32(unsafe.Sizeof(b.data))
		if rc, _, _ := waveOutPrepare.Call(s.handle, uintptr(unsafe.Pointer(&b.h)), whSize); rc != 0 {
			s.Close()
			return nil, fmt.Errorf("准备音频缓冲失败 (%d)", rc)
		}
		b.prepared = true
	}
	return s, nil
}
func (s *windowsSink) Write(frame []int16) error {
	b := &s.blocks[s.index]
	s.index = (s.index + 1) % len(s.blocks)
	deadline := time.Now().Add(750 * time.Millisecond)
	for b.sent && atomic.LoadUint32(&b.h.Flags)&headerDone == 0 {
		windows.ResetEvent(s.evt)
		if atomic.LoadUint32(&b.h.Flags)&headerDone != 0 {
			break
		}
		if time.Now().After(deadline) {
			return errors.New("虚拟设备已停止响应")
		}
		if _, err := windows.WaitForSingleObject(s.evt, 100); err != nil {
			return err
		}
	}
	for i, x := range frame {
		b.data[2*i] = x
		b.data[2*i+1] = x
	}
	if rc, _, _ := waveOutWrite.Call(s.handle, uintptr(unsafe.Pointer(&b.h)), whSize); rc != 0 {
		return fmt.Errorf("写入虚拟设备失败 (%d)", rc)
	}
	b.sent = true
	return nil
}
func (s *windowsSink) Close() {
	waveOutReset.Call(s.handle)
	for i := range s.blocks {
		b := &s.blocks[i]
		if b.prepared {
			waveOutUnprepare.Call(s.handle, uintptr(unsafe.Pointer(&b.h)), whSize)
		}
	}
	waveOutClose.Call(s.handle)
	windows.CloseHandle(s.evt)
	s.pin.Unpin()
}
func startProbe(key string) (func() float64, error) {
	id, err := findWaveID(key, true)
	if err != nil {
		return nil, err
	}
	var handle uintptr
	if code, _, _ := waveInOpen.Call(uintptr(unsafe.Pointer(&handle)), id, uintptr(unsafe.Pointer(&pcm16)), 0, 0, 0); code != 0 {
		return nil, fmt.Errorf("无法读取虚拟输入 (%d)，请检查麦克风权限", code)
	}
	data := make([]int16, rate*2*2)
	hdr := &header{Data: &data[0], Length: uint32(len(data) * 2)}
	pin := new(runtime.Pinner)
	pin.Pin(hdr)
	pin.Pin(&data[0])
	clean := func() {
		waveInReset.Call(handle)
		waveInUnprepare.Call(handle, uintptr(unsafe.Pointer(hdr)), whSize)
		waveInClose.Call(handle)
		pin.Unpin()
	}
	code, _, _ := waveInPrepare.Call(handle, uintptr(unsafe.Pointer(hdr)), whSize)
	if code == 0 {
		code, _, _ = waveInAdd.Call(handle, uintptr(unsafe.Pointer(hdr)), whSize)
	}
	if code == 0 {
		code, _, _ = waveInStart.Call(handle)
	}
	if code != 0 {
		clean()
		return nil, fmt.Errorf("无法开始检测 (%d)", code)
	}
	return func() float64 {
		clean()
		n := int(hdr.Recorded) / 4
		var re, im, best float64
		for i := 0; i < n && i*2 < len(data); i++ {
			value := float64(data[2*i]) / 32768
			phase := 2 * math.Pi * 997 * float64(i) / rate
			re += value * math.Cos(phase)
			im += value * math.Sin(phase)
			if (i+1)%7680 == 0 {
				best = math.Max(best, 2*math.Hypot(re, im)/7680)
				re = 0
				im = 0
			}
		}
		clear(data)
		return best
	}, nil
}
