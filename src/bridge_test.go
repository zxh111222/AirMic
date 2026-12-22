package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"github.com/gorilla/websocket"
	"io"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type testSink struct{ frames atomic.Int64 }

func (o *testSink) Write(frame []int16) error {
	if frame[1] != 0 {
		o.frames.Add(1)
	}
	time.Sleep(10 * time.Millisecond)
	return nil
}
func (o *testSink) Close() {}
func testServer(t *testing.T, real bool) (*servers, *testSink) {
	t.Helper()
	h, err := newHub("", true)
	if err != nil {
		t.Fatal(err)
	}
	sink := &testSink{}
	if !real {
		h.cfg.Device = "test"
		h.listRoutes = func() routeList {
			return routeList{Devices: []device{{"test", "test", "test", true}}, Default: "test"}
		}
		h.routes = h.listRoutes()
		h.factory = func(id string) (audioSink, error) { return sink, nil }
	} else if h.cfg.Device != os.Getenv("AIRMIC_TEST_ROUTE") {
		t.Skip("Test requires specified default virtual input")
	}
	s, err := h.serve(0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.close)
	return s, sink
}
func connect(t *testing.T, s *servers, auth hello) (*websocket.Conn, reply) {
	t.Helper()
	d, err := parseLink(s.hub.state().Link)
	if err != nil {
		t.Fatal(err)
	}
	dial := websocket.Dialer{HandshakeTimeout: 3 * time.Second, TLSClientConfig: d.tlsConfig()}
	ws, _, err := dial.Dial("wss://"+d.address+"/audio", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ws.Close() })
	ws.SetReadDeadline(time.Now().Add(5 * time.Second))
	if err := ws.WriteJSON(auth); err != nil {
		t.Fatal(err)
	}
	var res reply
	if err = ws.ReadJSON(&res); err != nil {
		t.Fatal(err)
	}
	return ws, res
}
func TestSignalAndMute(t *testing.T) {
	p := newPlayout(100, 40, false)
	if p.push([]byte{0}) == nil {
		t.Fatal("malformed frame")
	}
	dst := make([]int16, quantum)
	p.push(tonePacket(0))
	p.pull(dst)
	if dst[1] != 0 {
		t.Fatal("starting without prebuffer")
	}
	p.push(tonePacket(1))
	p.pull(dst)
	check := tonePacket(0)
	for j, v := range dst {
		if v != int16(binary.LittleEndian.Uint16(check[j*2:])) {
			t.Fatalf("signal changed at %d", j)
		}
	}
	for _, mode := range []string{"mute", "pause"} {
		p.push(tonePacket(0))
		p.push(tonePacket(1))
		if mode == "pause" {
			p.pause(true)
		} else {
			p.configure(200, true)
		}
		p.push(tonePacket(2))
		p.pull(dst)
		for _, v := range dst {
			if v != 0 {
				t.Fatalf("nonzero sample on %s", mode)
			}
		}
		p.pause(false)
		p.configure(100, false)
		if p.info().Fill != 0 {
			t.Fatal("stale audio")
		}
	}
	for i := 0; i < 80; i++ {
		p.push(tonePacket(i))
	}
	if p.info().Fill > 180 || p.info().Skipped == 0 {
		t.Fatal("unbounded backlog")
	}
	p.configure(200, false)
	full := bytes.Repeat([]byte{255, 127}, samples)
	p.clear()
	p.push(full)
	p.push(full)
	p.pull(dst)
	for _, v := range dst {
		if v != 32767 {
			t.Fatal("clipping wraparound")
		}
	}
}
func TestPairingAndExclusion(t *testing.T) {
	s, out := testServer(t, false)
	h := s.hub
	old := h.state()
	bad := "135790"
	if bad == old.Pin {
		bad = "000000"
	}
	for i := 0; i < 6; i++ {
		_, r := connect(t, s, hello{Type: "hello", Pin: bad})
		if r.Type != "error" || (i == 5 && !strings.Contains(r.Error, "过多")) {
			t.Fatalf("rate limit %d: %+v", i, r)
		}
	}
	d, _ := parseLink(old.Link)
	who := hello{Type: "hello", Name: "A \nPhone", Token: d.token}
	ws, r := connect(t, s, who)
	if r.Type != "ready" || h.state().Peer != "A Phone" {
		t.Fatalf("ready %+v", r)
	}
	_, r = connect(t, s, who)
	if !strings.Contains(r.Error, "已有") {
		t.Fatal("concurrent sender")
	}
	for i := 0; i < 6; i++ {
		ws.WriteMessage(websocket.BinaryMessage, tonePacket(i))
		time.Sleep(20 * time.Millisecond)
	}
	if h.state().Audio.Bytes != 6*packetBytes || out.frames.Load() == 0 {
		t.Fatal("no live audio")
	}
	h.toggle("mute", true)
	ws.WriteJSON(hello{Type: "ping", Time: 123, RTT: 11})
	ws.ReadJSON(&r)
	if !r.Muted || r.Time != 123 || h.state().RTT != 11 {
		t.Fatalf("mute %+v", r)
	}
	h.toggle("disconnect", true)
	if h.state().Peer != "" || old.Link == h.state().Link {
		t.Fatal("disconnect did not revoke link")
	}
	_, r = connect(t, s, who)
	if r.Type != "error" {
		t.Fatal("old link reused")
	}
	ws2, r := connect(t, s, hello{Type: "hello", Name: "B", Pin: h.state().Pin})
	if r.Type != "ready" {
		t.Fatal(r.Error)
	}
	ws.Close()
	time.Sleep(25 * time.Millisecond)
	if h.state().Peer != "B" {
		t.Fatal("stale owner closed new microphone")
	}
	h.watch(time.Now().Add(9 * time.Second))
	ws2.Close()
	if h.state().Peer != "" {
		t.Fatal("stale connection")
	}
}
func TestNetworkBoundaries(t *testing.T) {
	s, _ := testServer(t, false)
	h := s.hub
	dest, _ := parseLink(h.state().Link)
	client := &http.Client{Timeout: time.Second * 3, Transport: &http.Transport{TLSClientConfig: dest.tlsConfig()}}
	for _, tc := range []struct {
		url, host, key string
		code           int
	}{
		{"https://" + dest.address + "/api/state", "", h.admin, 404},
		{"https://" + dest.address + "/desktop.html", "", "", 404},
		{"https://" + dest.address + "/", "example.org", "", 403},
		{"http://" + h.controls + "/api/state", "", "", 401},
		{"http://" + h.controls + "/api/state", "bad.invalid", h.admin, 403},
		{"http://" + h.controls + "/api/state", "", h.admin, 200},
		{"http://" + h.controls + "/api/qr", "", h.admin, 200},
	} {
		req, _ := http.NewRequest("GET", tc.url, nil)
		if tc.host != "" {
			req.Host = tc.host
		}
		req.Header.Set("Authorization", "Bearer "+tc.key)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != tc.code {
			t.Errorf("%s got %d want %d", tc.url, resp.StatusCode, tc.code)
		}
	}
	dial := websocket.Dialer{TLSClientConfig: dest.tlsConfig()}
	if _, _, e := dial.Dial("wss://"+dest.address+"/audio", http.Header{"Origin": {"https://malicious.invalid"}}); e == nil {
		t.Fatal("bad origin")
	}
	dest.pin = randomString(32)
	dial.TLSClientConfig = dest.tlsConfig()
	if _, _, e := dial.Dial("wss://"+dest.address+"/audio", nil); e == nil {
		t.Fatal("wrong pin")
	}
	for _, host := range []string{"example.org:4800", "8.8.8.8:47688", "127.0.0.1:22", "192.168.1.5:8080@evil.tld:8080"} {
		if _, e := parseLink(strings.Replace(h.state().Link, dest.address, host, 1)); e == nil {
			t.Errorf("invalid relay target %s", host)
		}
	}
}
func TestDesktopRelay(t *testing.T) {
	s, _ := testServer(t, false)
	sender, _ := testServer(t, false)
	c, _, err := websocket.DefaultDialer.Dial("ws://"+sender.hub.controls+"/relay", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetReadDeadline(time.Now().Add(4 * time.Second))
	c.WriteJSON(hello{Type: "hello", Token: sender.hub.admin, Link: s.hub.state().Link, Name: "Laptop"})
	var res reply
	if err = c.ReadJSON(&res); err != nil || res.Type != "ready" {
		t.Fatalf("relay %v %+v", err, res)
	}
	c.WriteMessage(websocket.BinaryMessage, tonePacket(0))
	c.WriteJSON(hello{Type: "ping", Time: 71})
	c.ReadJSON(&res)
	if res.Time != 71 || s.hub.state().Audio.Bytes != packetBytes {
		t.Fatal("relay audio")
	}
}
func TestOrderedHTTPS(t *testing.T) {
	s, _ := testServer(t, false)
	dest, _ := parseLink(s.hub.state().Link)
	client := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{TLSClientConfig: dest.tlsConfig()}}
	key := ""
	post := func(op string, data []byte, seq int) reply {
		t.Helper()
		req, _ := http.NewRequest("POST", "https://"+dest.address+"/audio/"+op, bytes.NewReader(data))
		req.Header.Set("X-Sequence", strconv.Itoa(seq))
		req.Header.Set("Authorization", "Bearer "+key)
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		payload, _ := io.ReadAll(res.Body)
		var r reply
		if err = json.Unmarshal(payload, &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	b, _ := json.Marshal(hello{Type: "hello", Name: "Safari", Token: dest.token})
	key = post("open", b, 0).Session
	if key == "" {
		t.Fatal("HTTP auth")
	}
	post("pcm", tonePacket(1), 1)
	if s.hub.state().Audio.Bytes != 0 {
		t.Fatal("out of order")
	}
	post("pcm", tonePacket(0), 0)
	if s.hub.state().Audio.Bytes != 2*packetBytes {
		t.Fatal("not reordered")
	}
	post("pcm", tonePacket(0), 0)
	if s.hub.state().Audio.Bytes != 2*packetBytes {
		t.Fatal("duplicate played")
	}
	post("pause", nil, 2)
	if !s.hub.state().Audio.Paused {
		t.Fatal("not paused")
	}
	post("resume", nil, 2)
	post("stop", nil, 2)
	if post("pcm", tonePacket(2), 2).Type != "error" {
		t.Fatal("inactive token was accepted")
	}
}
func TestEndToEndHardware(t *testing.T) {
	if os.Getenv("AIRMIC_TEST_ROUTE") == "" {
		t.Skip("real virtual loopback not requested")
	}
	s, _ := testServer(t, true)
	st := s.hub.state()
	finish, err := startProbe(st.Config.Device)
	if err != nil {
		t.Fatal(err)
	}
	c, r := connect(t, s, hello{Type: "hello", Pin: st.Pin, Name: "integration"})
	if r.Type != "ready" {
		finish()
		t.Fatal(r.Error)
	}
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for i := 0; i < 100; i++ {
		if err = c.WriteMessage(websocket.BinaryMessage, tonePacket(i)); err != nil {
			finish()
			t.Fatal(err)
		}
		<-ticker.C
	}
	amp := finish()
	m := s.hub.state().Audio
	t.Log(fmt.Sprintf("TLS → WebSocket → jitter buffer → %s → Core Audio input: %.6f, %d bytes, gaps=%d, discarded=%d", st.Config.Device, amp, m.Bytes, m.Gaps, m.Skipped))
	if math.Abs(amp-.048) > .005 || m.Bytes != 100*packetBytes || m.Skipped != 0 {
		t.Fatal("bad loopback signal")
	}
}
