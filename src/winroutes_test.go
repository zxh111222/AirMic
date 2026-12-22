package main

import (
	"slices"
	"testing"
)

func TestWinCableName(t *testing.T) {
	cases := []struct {
		name    string
		capture bool
		want    string
	}{
		{"CABLE Input (VB-Audio Virtual C", false, "CABLE"},
		{"CABLE Output (VB-Audio Virtual ", true, "CABLE"},
		{"CABLE Output", true, "CABLE"},
		{"CABLE Output", false, ""},
		{" cable-a   input (VB-Audio Cable A)", false, "CABLE-A"},
		{"CABLE-B Output (2- VB-Audio Cable B)", true, "CABLE-B"},
		{"CABLE-C Input （VB-Audio Cable C）", false, "CABLE-C"},
		{"CABLE-D Output", true, "CABLE-D"},
		{"Line 1 (Virtual Audio Cable)", true, "VAC:1"},
		{"线路 12 (Virtual Audio Cable)", false, "VAC:12"},
		{"Line 2 (Virtual Audio Cable)", false, "VAC:2"},
		{"Line 1 (Realtek USB Audio)", true, ""},
		{"CABLE Input (Realtek)", false, ""},
		{"HDMI Cable Output (HD Audio)", true, ""},
		{"Speakers (VB-Audio Virtual Cabl", false, ""},
		{"Headphones (Bluetooth)", false, ""},
		{"Virtual Audio Cable", false, ""},
		{"Microphone", true, ""},
	}
	for _, tc := range cases {
		if got := winCableKey(tc.name, tc.capture); got != tc.want {
			t.Errorf("%q input=%v: got %q want %q", tc.name, tc.capture, got, tc.want)
		}
	}
}

func TestWinCableDiscovery(t *testing.T) {
	ins := map[uintptr]string{0: "Microphone", 1: "CABLE-B Output", 5: "CABLE Output", 9: "Line 2 (Virtual Audio Cable)"}
	outs := map[uintptr]string{0: "Speakers", 2: "CABLE Input", 4: "CABLE-B Input", 6: "Line 2 (Virtual Audio Cable)"}
	info, pairs := winCableRoutes(ins, outs, 1, true)
	if len(pairs) != 3 || info.Default != "CABLE-B Output" || !info.Devices[1].Default || info.Devices[0].Default || info.Devices[0].Input != "CABLE Output" {
		t.Fatalf("unexpected Windows defaults %+v", info)
	}
	if pairs[0].render != 2 || pairs[0].capture != 5 || pairs[1].render != 4 || pairs[1].capture != 1 || pairs[2].ID != "VAC:2" {
		t.Fatalf("incorrect endpoint pair %+v", pairs)
	}
	// Removing a cable or renumbering it must not redirect audio to a
	// speaker, a physical microphone or the remaining half of a pair.
	outs[2] = "Speakers"
	outs[12] = "CABLE Input"
	info, pairs = winCableRoutes(ins, outs, 0, false)
	if pairs[0].render != 12 || info.Default != "" || info.Devices[0].Default {
		t.Fatalf("stale/unknown endpoint %+v", pairs)
	}
	ins[5] = "Microphone"
	other, remaining := winCableRoutes(ins, outs, 0, true)
	if len(remaining) != 2 || remaining[0].ID != "CABLE-B" || other.Default != "Microphone" {
		t.Fatal("an unpaired endpoint survived a rescan")
	}
	for _, tc := range []struct{ in, out map[uintptr]string }{
		{map[uintptr]string{2: "CABLE Output"}, map[uintptr]string{0: "Speakers"}},
		{map[uintptr]string{2: "Microphone"}, map[uintptr]string{0: "CABLE Input"}},
		{map[uintptr]string{1: "CABLE Output", 2: "CABLE Output"}, map[uintptr]string{0: "CABLE Input"}},
		{map[uintptr]string{1: "CABLE-A Output"}, map[uintptr]string{0: "CABLE-B Input"}},
		{map[uintptr]string{2: "Line 2 (Virtual Audio Cable)"}, map[uintptr]string{1: "Line 1 (Virtual Audio Cable)"}},
	} {
		r, p := winCableRoutes(tc.in, tc.out, 0, false)
		if len(p) != 0 || len(r.Devices) != 0 || r.Setup == "" {
			t.Fatal("unpaired or ambiguous endpoints were not blocked")
		}
	}
}

func TestWinCableFrames(t *testing.T) {
	x := []int16{0, -1, 32767, -32768, 237}
	mono := make([]int16, len(x))
	packWinPCM(mono, x, 1)
	if !slices.Equal(x, mono) {
		t.Fatal("mono samples changed")
	}
	stereo := make([]int16, len(x)*2)
	packWinPCM(stereo, x, 2)
	for i, s := range x {
		if stereo[i*2] != s || stereo[i*2+1] != s {
			t.Fatal("stereo channel mismatch")
		}
	}
}
