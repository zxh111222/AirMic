package main

import (
	"sort"
	"strconv"
	"strings"
)

// Keep device matching independent of the WinMM API. WinMM returns at most
// 31 UTF-16 code units of a friendly name, sometimes with an instance number.
// Never route to a microphone or speaker just because its name contains "Cable".
type winEndpoint struct {
	id    uintptr
	label string
}
type cablePair struct {
	device
	render, capture uintptr
}

func winCableKey(label string, capture bool) string {
	label = strings.ToUpper(strings.Join(strings.Fields(label), " "))
	label = strings.NewReplacer("（", "(", "）", ")").Replace(label)
	name, vendor, paren := strings.Cut(label, "(")
	name = strings.TrimSpace(name)
	vendor = strings.TrimSpace(strings.TrimSuffix(vendor, ")"))
	if prefix, rest, ok := strings.Cut(vendor, "- "); ok {
		if n, err := strconv.Atoi(prefix); err == nil && n > 0 {
			vendor = strings.TrimSpace(rest)
		}
	}
	if vendor == "VIRTUAL AUDIO CABLE" && strings.HasSuffix(label, ")") {
		// Both sides of a default Virtual Audio Cable share a line number.
		for _, prefix := range []string{"LINE ", "线路 ", "线路", "ЛИНИЯ "} {
			if num, ok := strings.CutPrefix(name, prefix); ok {
				if n, err := strconv.Atoi(num); err == nil && n > 0 && n <= 256 && num == strconv.Itoa(n) {
					return "VAC:" + num
				}
			}
		}
		return ""
	}
	// The canonical CABLE Input/Output prefixes survive truncation of
	// the driver suffix. Ignore lookalikes associated with other vendors.
	if paren && !strings.HasPrefix(vendor, "VB-AUDIO") {
		return ""
	}
	suffix := " INPUT"
	if capture {
		suffix = " OUTPUT"
	}
	for _, key := range []string{"CABLE", "CABLE-A", "CABLE-B", "CABLE-C", "CABLE-D"} {
		if name == key+suffix {
			return key
		}
	}
	return ""
}

func winCableRoutes(inputs, outputs map[uintptr]string, defaultInput uintptr, knownDefault bool) (routeList, []cablePair) {
	group := func(src map[uintptr]string, capture bool) map[string][]winEndpoint {
		dst := map[string][]winEndpoint{}
		for id, name := range src {
			if key := winCableKey(name, capture); key != "" {
				dst[key] = append(dst[key], winEndpoint{id, name})
			}
		}
		return dst
	}
	in, out := group(inputs, true), group(outputs, false)
	keys := make([]string, 0, len(in)+len(out))
	for key := range in {
		keys = append(keys, key)
	}
	for key := range out {
		if len(in[key]) == 0 {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	var pairs []cablePair
	r := routeList{Devices: []device{}}
	if knownDefault {
		r.Default = inputs[defaultInput]
	}
	for _, key := range keys {
		// Mismatched, disconnected and ambiguous endpoints cannot be
		// distinguished reliably with legacy numeric IDs. Fail closed.
		if len(in[key]) != 1 || len(out[key]) != 1 {
			if r.Setup == "" {
				switch {
				case len(in[key]) > 1 || len(out[key]) > 1:
					r.Setup = "发现同名虚拟设备。请在 Windows 声音设置中停用重复的线路，再重新检测。"
				case len(in[key]) == 0:
					r.Setup = "找到了播放端，缺少录音端。请在 Windows 声音设置中启用对应的虚拟麦克风。"
				default:
					r.Setup = "找到了录音端，缺少播放端。请在 Windows 声音设置中启用对应的虚拟播放设备。"
				}
			}
			continue
		}
		mic, sink := in[key][0], out[key][0]
		d := device{ID: key, Name: key + " Input", Input: key + " Output", Default: knownDefault && mic.id == defaultInput}
		if strings.HasPrefix(key, "VAC:") {
			d.Name, d.Input = sink.label, mic.label
		}
		if d.Default {
			r.Default = d.Input
		}
		r.Devices = append(r.Devices, d)
		pairs = append(pairs, cablePair{d, sink.id, mic.id})
	}
	if len(r.Devices) > 0 {
		r.Setup = ""
	}
	return r, pairs
}

func packWinPCM(dst, src []int16, channels int) {
	if channels == 1 {
		copy(dst, src)
		return
	}
	for i, v := range src {
		dst[2*i], dst[2*i+1] = v, v
	}
}
