package main

import (
	"encoding/binary"
	"testing"
	"time"
)

func TestStableBurstsAreBitExact(t *testing.T) {
	for _, batch := range []int{1, 2} {
		p := newPlayout(100, batch*40, false)
		p.batch = samples * batch
		out := make([]int16, quantum)
		packet := tonePacket(0)
		for i := 0; i < batch; i++ {
			p.push(packet)
		}
		for i := 0; i < 1600; i++ {
			if i%(batch*2) == 0 {
				for j := 0; j < batch; j++ {
					p.push(packet)
				}
			}
			p.pull(out)
			for j, x := range out {
				k := j + i%2*quantum
				if x != int16(binary.LittleEndian.Uint16(packet[2*k:])) {
					t.Fatalf("steady %d-frame batch changed at %d.%d", batch, i, j)
				}
			}
		}
	}
}

func TestJitterRecoveryAndSilentInput(t *testing.T) {
	a := newPlayout(100, 40, false)
	out := make([]int16, quantum)
	// Preserve the first 40 ms without stretching or changing the tone.
	for i := 0; i < 2; i++ {
		a.push(tonePacket(i))
	}
	for i := 0; i < 4; i++ {
		a.pull(out)
		if out[68] == 0 {
			t.Fatal("silent output")
		}
	}
	a.pull(out)
	if a.info().Gaps != 1 || a.info().Goal != 60 {
		t.Fatal("no extra margin after starvation", a.info())
	}
	for i := 0; i < 3; i++ {
		a.push(tonePacket(2 + i))
	}
	for j := 0; j < 3400; j++ {
		if j > 0 && j%2 == 0 {
			a.push(tonePacket(5 + j/2))
		}
		a.pull(out)
	}
	m := a.info()
	if m.Goal != 40 || m.Gaps != 1 || m.Skipped != 0 {
		t.Fatal("did not converge", m)
	}
	a.pause(true)
	a.pause(false)
	silence := make([]byte, packetBytes)
	for i := 0; i < 255; i++ {
		a.push(silence)
		a.pull(out)
		a.pull(out)
	}
	if a.info().Quiet < 4900 || a.info().Peak != 0 || a.info().RMS != 0 {
		t.Fatal("silence not detected", a.info())
	}
	for i := 0; i < 5; i++ {
		a.push(tonePacket(i))
		a.pull(out)
		a.pull(out)
	}
	if a.info().Quiet != 0 {
		t.Fatal("level remained silent")
	}
}

func TestSenderDrainsAndReceiverCancels(t *testing.T) {
	p := newPlayout(100, 120, false)
	sink := &testSink{}
	p.push(tonePacket(1))
	go p.run(sink)
	p.finish()
	p.close()
	if sink.frames.Load() == 0 {
		t.Fatal("truncated short final frame")
	}
	p = newPlayout(100, 120, false)
	go p.run(&testSink{})
	for i := 0; i < 8; i++ {
		p.push(tonePacket(i))
	}
	done := make(chan struct{})
	go func() { p.finish(); close(done) }()
	p.close()
	select {
	case <-done:
	case <-time.After(100 * time.Millisecond):
		t.Fatal("disconnect waited for old audio")
	}
}
