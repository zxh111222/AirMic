package main

import (
	"encoding/binary"
	"math"
	"testing"
)

// Encode in the same fixed point format as the mobile clients. Independent
// stimulus and response measurements cover passband, aliasing and frame joins.
func TestSpeechBandwidth(t *testing.T) {
	for _, freq := range []float64{200, 997, 3000, 5000, 6000, 9000, 11000, 15000} {
		var history [96 + samples]int32
		var decoder speechDecoder
		var power, errorPower float64
		voice := func(n int) float64 { return 10000 * math.Sin(2*math.Pi*freq*float64(n)/rate) }
		for pkt := 0; pkt < 33; pkt++ {
			for i := 0; i < samples; i++ {
				history[i+96] = int32(math.Round(voice(pkt*samples + i)))
			}
			frame := make([]byte, speechBytes)
			for i := 0; i < samples; i += 3 {
				var sum int64
				for j, v := range speechFilter {
					sum += int64(history[i+j]) * int64(v)
				}
				binary.LittleEndian.PutUint16(frame[2*i/3:], uint16(int16((sum+16384)>>15)))
			}
			copy(history[:96], history[samples:])
			raw, err := decoder.expand(frame)
			if err != nil || len(raw) != packetBytes {
				t.Fatal("decoder failed")
			}
			if pkt == 0 {
				continue
			}
			for i := 0; i < samples; i++ {
				v := float64(int16(binary.LittleEndian.Uint16(raw[i*2:])))
				power += v * v
				diff := v - voice(pkt*samples+i-96)
				errorPower += diff * diff
			}
		}
		amp := math.Sqrt(power/(32*samples)) * math.Sqrt2
		if freq <= 5000 && errorPower/power > 1e-5 {
			t.Errorf("excess error at %.0f Hz: %.6g", freq, errorPower/power)
		}
		if freq <= 6000 && (amp < 8750 || amp > 10100) || freq >= 9000 && amp > 6 {
			t.Errorf("bad gain at %.0f Hz: %.1f", freq, amp)
		}
	}
	var d speechDecoder
	if _, err := d.expand(make([]byte, speechBytes-1)); err == nil {
		t.Fatal("accepted truncated frame")
	}
}
