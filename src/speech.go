package main

import (
	"encoding/binary"
	"errors"
)

// 16 kHz PCM is used only for the optional wideband speech path. Reconstruct
// all three 48 kHz phases with a symmetric 97-tap Blackman-windowed sinc
// (cutoff 6720 Hz, Q15, unity DC). The input filter is identical on each
// sender. Keeping history across 20 ms packets avoids clicks at boundaries.
const speechBytes = packetBytes / 3
const speechFrame = 3

var speechFilter = func() [97]int32 {
	half := [...]int32{0, 0, 0, 1, 1, 0, -2, -5, -4, 2, 11, 14, 5, -14, -29, -24, 5, 43, 57, 26, -40, -94, -86, 0, 114, 166, 93, -81, -238, -240, -40, 249, 410, 273, -130, -537, -608, -190, 513, 1002, 797, -171, -1378, -1899, -933, 1649, 5087, 8023, 9172}
	var taps [97]int32
	for i, v := range half {
		taps[i] = v
		taps[96-i] = v
	}
	return taps
}()

type speechDecoder struct {
	history [33]int32
}

func (d *speechDecoder) expand(frame []byte) ([]byte, error) {
	if len(frame) != speechBytes {
		return nil, errors.New("人声音频帧长度无效")
	}
	dst := make([]byte, packetBytes)
	for i := 0; i < len(frame); i += 2 {
		copy(d.history[1:], d.history[:32])
		d.history[0] = int32(int16(binary.LittleEndian.Uint16(frame[i:])))
		for phase := 0; phase < 3; phase++ {
			var sum int64
			for j := phase; j < len(speechFilter); j += 3 {
				sum += int64(d.history[j/3]) * int64(speechFilter[j])
			}
			sample := min(int64(32767), max(int64(-32768), (sum*3+16384)>>15))
			binary.LittleEndian.PutUint16(dst[3*i+2*phase:], uint16(int16(sample)))
		}
	}
	return dst, nil
}
