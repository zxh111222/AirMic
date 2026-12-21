package main

import (
	"bytes"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

// Safari may issue the final PCM and stop requests over different TCP
// connections. Exercise the HTTP handler in both orders without a microphone.
func TestHTTPFinalAudio(t *testing.T) {
	for _, scenario := range []string{"late", "missing", "disconnect"} {
		t.Run(scenario, func(t *testing.T) {
			server, out := testServer(t, false)
			h := server.hub
			s, err := h.join("127.0.0.1", hello{Type: "hello", Name: "Safari", Token: h.token}, nil)
			if err != nil {
				t.Fatal(err)
			}
			send := func(op string, seq int, pcm []byte) int {
				req := httptest.NewRequest("POST", "https://127.0.0.1/audio/"+op, bytes.NewReader(pcm))
				req.RemoteAddr = "127.0.0.1:54880"
				req.Header.Set("Authorization", "Bearer "+s.id)
				req.Header.Set("X-Sequence", strconv.Itoa(seq))
				response := httptest.NewRecorder()
				h.chunks(response, req)
				return response.Code
			}
			stopped := make(chan int, 1)
			go func() { stopped <- send("stop", 2, nil) }()
			deadline := time.Now().Add(time.Second)
			for {
				h.mu.Lock()
				waiting := s.endReady != nil
				h.mu.Unlock()
				if waiting {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("stop failed to wait for PCM")
				}
				time.Sleep(time.Millisecond)
			}
			if send("pcm", 1, tonePacket(1)) != 200 {
				t.Fatal("final packet was refused")
			}
			if send("pcm", 2, tonePacket(2)) != 200 {
				t.Fatal("unacknowledged stray packet")
			}
			expected, code := int64(packetBytes), 200
			switch scenario {
			case "late":
				if send("pcm", 0, tonePacket(0)) != 200 {
					t.Fatal("late packet was refused")
				}
				expected *= 2
			case "disconnect":
				if err := h.toggle("disconnect", true); err != nil {
					t.Fatal(err)
				}
				expected, code = 0, 401
			}
			select {
			case got := <-stopped:
				if got != code {
					t.Fatalf("HTTP %d want %d", got, code)
				}
			case <-time.After(time.Second):
				t.Fatal("stop deadlocked")
			}
			if h.state().Peer != "" || s.player.info().Bytes != expected || out.frames.Load() != expected/packetBytes*2 {
				t.Fatalf("wrong final output %+v, blocks %d", s.player.info(), out.frames.Load())
			}
			if send("pcm", 0, tonePacket(0)) != 401 {
				t.Fatal("expired sender still accepted")
			}
		})
	}
}
