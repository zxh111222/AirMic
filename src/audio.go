package main

import (
	"encoding/binary"
	"errors"
	"math"
	"sync"
	"time"
)

// The wire format is always PCM16LE, mono, 48 kHz. Each 20 ms packet
// contains 960 samples. Playout follows the virtual device's clock.
const (
	rate          = 48000
	quantum       = rate / 100 // 10 ms output block
	samples       = 2 * quantum
	packetBytes   = samples * 2
	localCapacity = quantum * 18
	cloudCapacity = quantum * 128
)

type device struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Input   string `json:"input"`
	Default bool   `json:"isDefault"`
}
type routeList struct {
	Devices []device `json:"devices"`
	Default string   `json:"input"`
	Setup   string   `json:"setup,omitempty"`
}
type audioSink interface {
	// Blocks until the underlying output has space. Never falls back to speakers.
	Write([]int16) error
	Close()
}
type meter struct {
	Peak    float64 `json:"peak"`
	RMS     float64 `json:"rms"`
	Fill    int     `json:"bufferMs"`
	Bytes   int64   `json:"bytes"`
	Gaps    int     `json:"underruns"`
	Skipped int     `json:"skipped"`
	Last    int64   `json:"ageMs"`
	Quiet   int     `json:"quietMs"`
	Goal    int     `json:"targetMs"`
	Paused  bool    `json:"paused"`
	Muted   bool    `json:"muted"`
}
type playout struct {
	mu              sync.Mutex
	buf             []int16
	maxGoal         int
	cloud           bool
	minDepth        int
	count           int
	started         bool
	gain, prevGain  float64
	target          int
	batch           int
	reserve, steady int
	draining        bool
	smooth, adjust  float64
	last            time.Time
	meter           meter
	stop            chan struct{}
	done            chan struct{}
	fail            func(error)
}

func newPlayout(gain, delay int, mute bool) *playout {
	return makePlayout(gain, delay, mute, false)
}

func makePlayout(gain, delay int, mute, cloud bool) *playout {
	// Internet paths can deliver a few hundred ms in one burst after
	// retransmission. Capacity is not the initial latency: start at the
	// chosen delay, raising the goal only if playback actually runs dry.
	capacity, maxGoal := localCapacity, 12*quantum
	if cloud {
		capacity, maxGoal = cloudCapacity, 48*quantum
	}
	a := &playout{gain: float64(gain) / 100, prevGain: float64(gain) / 100,
		buf: make([]int16, capacity), maxGoal: maxGoal, cloud: cloud,
		target: delay * rate / 1000, batch: samples, stop: make(chan struct{}), done: make(chan struct{})}
	a.meter.Muted = mute
	return a
}

// The handshake includes one actual round trip and no microphone data.
// On long Internet paths, reserve up to 320 ms before the first syllable.
// Explicit low-latency presets (20/40/60 ms) bypass this initial reserve.
func (p *playout) primeCloud(rttMS int) {
	if !p.cloud || p.target < 8*quantum {
		return
	}
	goal := min(320, max(0, (rttMS+39)/40*20))
	p.reserve = max(0, goal*rate/1000-p.target)
}
func (p *playout) configure(gain int, mute bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.gain = float64(gain) / 100
	if p.meter.Muted != mute {
		p.clear()
		p.meter.Muted = mute
	}
}
func (p *playout) clear() {
	p.count = 0
	p.started = false
	p.meter.Peak = 0
	p.meter.RMS = 0
	p.meter.Quiet = 0
	p.smooth = 0
	p.adjust = 0
	p.steady = 0
}
func (p *playout) pause(yes bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.meter.Paused != yes {
		p.clear()
		p.meter.Paused = yes
	}
}
func (p *playout) info() meter {
	p.mu.Lock()
	defer p.mu.Unlock()
	m := p.meter
	m.Fill = p.count * 1000 / rate
	m.Goal = (p.target + p.reserve) * 1000 / rate
	if !p.last.IsZero() {
		m.Last = time.Since(p.last).Milliseconds()
	} else {
		m.Last = -1
	}
	return m
}

// Never let a stalled sender fill the pipe with seconds of old speech.
func (p *playout) push(b []byte) error {
	if len(b) != packetBytes {
		return errors.New("音频帧长度无效")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.draining {
		return nil
	}
	if !p.last.IsZero() && time.Since(p.last) > time.Second {
		p.clear()
	}
	p.meter.Bytes += int64(len(b))
	p.last = time.Now()
	if p.meter.Muted || p.meter.Paused {
		return nil
	}
	if p.count+samples > len(p.buf) {
		keep := p.target + p.reserve - samples
		if keep < 0 {
			keep = 0
		}
		p.meter.Skipped += (p.count - keep + samples - 1) / samples
		copy(p.buf[:], p.buf[p.count-keep:p.count])
		p.count = keep
		p.smooth = 0
		p.adjust = 0
	}
	dst := p.buf[p.count : p.count+samples]
	for i := range dst {
		dst[i] = int16(binary.LittleEndian.Uint16(b[i*2:]))
	}
	p.count += samples
	return nil
}
func (p *playout) pull(dst []int16) {
	p.mu.Lock()
	defer p.mu.Unlock()
	// Mobile hardware often returns a burst of several frames at a time.
	// If we ran dry, keep another packet in reserve on the next start.
	// Ease this margin back out only after sustained stable delivery.
	if p.draining && p.count > 0 && p.count < quantum {
		clear(p.buf[p.count:quantum])
		p.count = quantum
	}
	if !p.started && (p.count >= p.target+p.reserve || (p.draining && p.count > 0)) {
		p.started = true
	}
	if !p.started || p.count < quantum || p.meter.Paused || p.meter.Muted {
		if p.started && !p.draining {
			p.meter.Gaps++
			step := samples
			if p.cloud {
				step = 2 * samples
			}
			p.reserve = min(p.reserve+step, p.maxGoal-p.target)
			p.steady = 0
			p.started = false
			p.smooth = 0
			p.adjust = 0
		}
		clear(dst)
		p.meter.Peak *= 0.70
		p.meter.RMS *= 0.70
		p.floor()
		return
	}
	p.steady++
	if p.steady >= 3000 && p.reserve > 0 {
		p.reserve -= samples
		p.steady = 0
	}
	// Average the depth over several seconds. Tiny clock differences do
	// not require a packet drop: stretch/compress one sample in a 10 ms block.
	// Depth follows a sawtooth: HTTPS sends two packets per request.
	// Account for the average trough before estimating sample-clock drift.
	deviation := p.count - p.target - p.reserve + (p.batch-quantum)/2
	if p.cloud {
		// A large burst following a stall is not clock drift. Only speed up
		// if even the lowest depth over a full second is above the goal.
		if p.steady%100 == 1 || p.count < p.minDepth {
			p.minDepth = p.count
		}
		if p.steady%100 == 0 {
			p.smooth = float64(max(0, p.minDepth-p.target-p.reserve))
		}
	} else {
		p.smooth = 0.995*p.smooth + 0.005*float64(deviation)
	}
	take := quantum
	if math.Abs(p.smooth) > quantum*1.1 && !p.draining {
		p.adjust += math.Copysign(min(1, (math.Abs(p.smooth)/quantum-1.1)*0.45), p.smooth)
	}
	if p.adjust >= 1 && p.count > quantum+1 {
		take++
		p.adjust--
	}
	if !p.draining && p.adjust <= -1 {
		take--
		p.adjust++
	}
	var peak, sum float64
	for j := range dst {
		t := float64(j) * float64(take) / float64(quantum)
		i := int(t)
		frac := t - float64(i)
		v := float64(p.buf[i])
		if frac > 0 && i+1 < p.count {
			v += (float64(p.buf[i+1]) - v) * frac
		}
		v *= p.prevGain + (p.gain-p.prevGain)*float64(j+1)/float64(quantum)
		if v > 32767 {
			v = 32767
		}
		if v < -32768 {
			v = -32768
		}
		dst[j] = int16(math.Round(v))
		mag := math.Abs(v) / 32768
		sum += mag * mag
		if mag > peak {
			peak = mag
		}
	}
	p.prevGain = p.gain
	p.meter.Peak = math.Max(peak, p.meter.Peak*.89)
	p.meter.RMS = p.meter.RMS*.65 + math.Sqrt(sum/quantum)*.35
	if peak < .0002 {
		p.meter.Quiet = min(60000, p.meter.Quiet+10)
	} else {
		p.meter.Quiet = 0
	}
	p.floor()
	copy(p.buf[:], p.buf[take:p.count])
	p.count -= take
}
func (p *playout) floor() {
	if p.meter.Peak < 1e-6 {
		p.meter.Peak = 0
	}
	if p.meter.RMS < 1e-6 {
		p.meter.RMS = 0
	}
}

// On a normal sender stop, let the final syllable reach the virtual device.
// An explicit receiver disconnect, mute or pause always takes priority.
func (p *playout) finish() {
	p.mu.Lock()
	p.draining = true
	duration := time.Duration((p.count+quantum-1)/quantum+4) * 10 * time.Millisecond
	silent := p.meter.Paused || p.meter.Muted || p.meter.Bytes == 0
	p.mu.Unlock()
	if silent {
		return
	}
	select {
	case <-p.stop:
	case <-time.After(duration):
	}
}
func (p *playout) run(out audioSink) {
	defer close(p.done)
	defer out.Close()
	frame := make([]int16, quantum)
	for {
		select {
		case <-p.stop:
			return
		default:
		}
		p.pull(frame)
		if err := out.Write(frame); err != nil {
			if p.fail != nil {
				go p.fail(err)
			}
			return
		}
	}
}
func (p *playout) close() { close(p.stop); <-p.done }
