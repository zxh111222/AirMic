package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

const testHost = "mic.example.com"

func TestRemoteReceptionNeedsLocalMacProfile(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(cloudDir(dir), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cloudDir(dir), "hostname"), []byte(testHost), 0600); err != nil {
		t.Fatal(err)
	}
	h, err := newHub(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	before := h.state()
	for _, mode := range []string{"fixed", "quick"} {
		if h.startCloud(mode, testHost) == nil || h.state().Link != before.Link || h.state().Remote {
			t.Fatal("an unconfigured installation must stay on the LAN")
		}
	}
	// The presence of the local files is enough to display the entry point.
	// No actual connector runs here. Credentials are checked during activation.
	if err := os.WriteFile(filepath.Join(cloudDir(dir), "tunnel.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	profile := savedCloudHost(dir)
	if (runtime.GOOS == "darwin") != (profile == testHost) {
		t.Fatal("local profile must only enable remote reception on macOS")
	}
	// Receiving restrictions must not shrink the set of supported senders.
	if _, err := parseLink("https://" + testHost + "/#am1." + randomString(32)); err != nil {
		t.Fatal("remote sending unavailable", err)
	}
}

func fakeCloud(t *testing.T) (*hub, *testSink, *httptest.Server) {
	t.Helper()
	s, sink := testServer(t, false)
	h := s.hub
	h.mu.Lock()
	c := &cloudTunnel{mode: "fixed", host: testHost, phase: "ready", proof: randomString(20), slots: make(chan struct{}, 12)}
	h.cloud = c
	h.mu.Unlock()
	ts := httptest.NewServer(h.cloudHandler(c))
	t.Cleanup(ts.Close)
	return h, sink, ts
}

func TestCloudDelayIsIndependent(t *testing.T) {
	dir := t.TempDir()
	old := []byte(`{"gain":90,"delay":60,"network":"127.0.0.1"}`)
	if err := os.WriteFile(filepath.Join(dir, "preferences.json"), old, 0600); err != nil {
		t.Fatal(err)
	}
	h, err := newHub(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if h.state().Config.Delay != 60 || h.state().Config.Gain != 90 {
		t.Fatal("legacy settings lost")
	}
	h.cloud = &cloudTunnel{mode: "fixed", phase: "starting"}
	cfg := h.state().Config
	if cfg.Delay != 80 {
		t.Fatal("missing default cloud margin")
	}
	cfg.Delay = 40
	cfg.Gain = 85
	if err := h.setConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if err := h.toggle("cloud-stop", false); err != nil || h.state().Config.Delay != 60 {
		t.Fatal("private network latency changed on tunnel stop")
	}
	next, err := newHub(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if next.state().Config.Delay != 60 || next.state().Config.Gain != 85 {
		t.Fatal("unexpected private settings after restart")
	}
	next.cloud = &cloudTunnel{mode: "fixed", phase: "starting"}
	cfg = next.state().Config
	if cfg.Delay != 40 {
		t.Fatal("manual cloud delay did not persist")
	}
	if err := next.configure(cfg, true); err != nil || next.state().Config.Delay != 60 || next.cloud != nil {
		t.Fatal("switching networks did not restore the private delay")
	}
}

func TestPublicOriginIsolation(t *testing.T) {
	h, _, ts := fakeCloud(t)
	state := h.state()
	if state.Pin != "" || state.APK || state.Offline || !state.Remote || !strings.HasPrefix(state.Link, "https://"+testHost+"/#am1.") {
		t.Fatal("unexpected public state")
	}
	for _, tc := range []struct {
		host, path, origin, proto string
		want                      int
	}{
		{testHost, "/", "", "https", 200}, {testHost, cloudProbe, "", "https", 200},
		{"other.example.com", "/", "", "https", 404}, {testHost, "/", "", "http", 404},
		{testHost, "/api/state", "", "https", 404}, {testHost, "/api/qr", "", "https", 404}, {testHost, "/relay", "", "https", 404},
		{testHost, "/desktop.html", "", "https", 404}, {testHost, "/desktop.js", "", "https", 404},
		{testHost, "/audio/open", "", "https", 404}, {testHost, "/audio", "", "https", 404}, {testHost, "/android.apk", "", "https", 404},
		{testHost, "/", "https://other.example.com", "https", 404}, {testHost, "/bridge", "http://" + testHost, "https", 404},
		{testHost, "/sender.js?token=123", "", "https", 404},
	} {
		req, _ := http.NewRequest("GET", ts.URL+tc.path, nil)
		req.Host = tc.host
		req.Header.Set("X-Forwarded-Proto", tc.proto)
		if tc.origin != "" {
			req.Header.Set("Origin", tc.origin)
		}
		req.Header.Set("Authorization", "Bearer "+h.admin)
		resp, err := ts.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != tc.want || bytes.Contains(data, []byte(h.admin)) || bytes.Contains(data, []byte(h.cloudSecret)) {
			t.Errorf("unexpected response for %s: %d", tc.path, resp.StatusCode)
		}
	}
	if _, err := h.join("127.0.0.1", hello{Type: "hello", Pin: h.pin}, nil); err == nil {
		t.Fatal("LAN PIN usable during Cloudflare mode")
	}
	old := h.cloudSecret
	if err := h.toggle("rotate", false); err != nil || h.state().Link == state.Link {
		t.Fatal("link not renewed")
	}
	if _, err := h.joinVerified("test", hello{Type: "hello"}, func() {}, h.cloud, old); err == nil {
		t.Fatal("obsolete handshake accepted")
	}
	if err := h.toggle("disable", true); err != nil || h.state().Link != "" {
		t.Fatal("paused tunnel remained active")
	}
}

func TestCloudAddressValidation(t *testing.T) {
	key := randomString(32)
	for _, tc := range []string{"localhost", "example.com", "127.0.0.1", "mic.host.local", "mic.example.com:443", "user@mic.example.com", "mic.example.com?", "mic.example.com/path", "mic.example.com.", "-mic.example.com", "mic..example.com", "mic.example.com:80"} {
		if _, err := parseLink("https://" + tc + "/#am1." + key); err == nil {
			t.Errorf("accepted %s", tc)
		}
	}
	for _, host := range []string{testHost, "mic-001.trycloudflare.com"} {
		d, err := parseLink("https://" + host + "/#am1." + key)
		if err != nil || !d.cloud || d.address != host || d.tlsConfig().InsecureSkipVerify {
			t.Fatal("cloud TLS or parsing failed")
		}
	}
	for _, addr := range []string{"127.0.0.1:443", "192.168.0.1:443", "100.64.0.1:443", "[::1]:443", "169.254.1.1:443"} {
		if _, err := publicDial(context.Background(), "tcp", addr); err == nil || !strings.Contains(err.Error(), "公网") {
			t.Fatalf("not blocked before connect: %s", addr)
		}
	}
}

func testSealedAudio(t *testing.T, ws *websocket.Conn, d destination, sink *testSink) {
	t.Helper()
	defer ws.Close()
	w, err := startSealedClient(ws, d.address, d.token, "AirMic test")
	if err != nil {
		t.Fatal(err)
	}
	ws.SetReadDeadline(time.Now().Add(8 * time.Second))
	kind, b, err := w.ReadMessage()
	var msg reply
	if err != nil || kind != websocket.TextMessage || json.Unmarshal(b, &msg) != nil || msg.Type != "ready" {
		t.Fatalf("missing authenticated ready: %v", err)
	}
	b = bytes.Repeat([]byte{63, 3}, samples)
	for i := 0; i < 18; i++ {
		if err := w.WriteMessage(websocket.BinaryMessage, b); err != nil {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := sendJSON(w, hello{Type: "ping", Time: 301}); err != nil {
		t.Fatal(err)
	}
	_, b, err = w.ReadMessage()
	if err != nil || json.Unmarshal(b, &msg) != nil || msg.Type != "pong" || msg.Time != 301 {
		t.Fatal("no pong")
	}
	if err := sendJSON(w, hello{Type: "stop"}); err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(2 * time.Second)
	for sink.frames.Load() == 0 && time.Now().Before(until) {
		time.Sleep(10 * time.Millisecond)
	}
	if sink.frames.Load() == 0 {
		t.Fatal("no audio at sink")
	}
}

func TestSealedStream(t *testing.T) {
	h, sink, ts := fakeCloud(t)
	d, err := parseLink(h.state().Link)
	if err != nil {
		t.Fatal(err)
	}
	dial := func() *websocket.Conn {
		ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(ts.URL, "http")+"/bridge", http.Header{"Host": {testHost}, "X-Forwarded-Proto": {"https"}, "Origin": {"https://" + testHost}})
		if err != nil {
			t.Fatal(err)
		}
		return ws
	}
	ws := dial()
	bad, err := startSealedClient(ws, d.address, randomString(32), "ignored")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = bad.ReadMessage(); err == nil || h.state().Peer != "" {
		t.Fatal("invalid login succeeded")
	}
	ws.Close()
	testSealedAudio(t, dial(), d, sink)
}

// Explicit opt-in only. Requires an unused dedicated local tunnel. It carries
// synthetic PCM to an in-memory sink; no recording device is ever opened.
func TestLiveCloud(t *testing.T) {
	if os.Getenv("AIRMIC_LIVE_CLOUD") != "1" {
		t.Skip("requires AIRMIC_LIVE_CLOUD=1")
	}
	base, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(base, "AirMic")
	host := savedCloudHost(dir)
	if host == "" {
		t.Fatal("no local profile")
	}
	h, err := newHub("", true)
	if err != nil {
		t.Fatal(err)
	}
	sink := &testSink{}
	h.hostname = "AirMic"
	h.cfg.Device = "test"
	h.routes = routeList{Devices: []device{{"test", "test", "test", true}}, Default: "test"}
	h.factory = func(id string) (audioSink, error) { return sink, nil }
	h.configDir = dir
	h.fixedHost = host
	if err = h.startCloud("fixed", host); err != nil {
		t.Fatal(err)
	}
	defer h.toggle("disable", true)
	timeout := time.Now().Add(98 * time.Second)
	for h.state().Offline && time.Now().Before(timeout) {
		st := h.state()
		if st.Cloud.Phase == "error" {
			t.Fatal(st.Cloud.Note)
		}
		time.Sleep(200 * time.Millisecond)
	}
	d, err := parseLink(h.state().Link)
	if err != nil {
		t.Fatal(err)
	}
	dialer := websocket.Dialer{HandshakeTimeout: 9 * time.Second, NetDialContext: publicDial, TLSClientConfig: d.tlsConfig()}
	ws, resp, err := dialer.Dial("wss://"+host+"/bridge", http.Header{"Origin": {"https://" + host}, "User-Agent": {"AirMic/" + version}})
	if resp != nil && resp.Body != nil {
		resp.Body.Close()
	}
	if err != nil {
		if resp != nil {
			t.Fatalf("WS HTTP %d", resp.StatusCode)
		}
		t.Fatal("public WS handshake failed")
	}
	testSealedAudio(t, ws, d, sink)
	t.Logf("HTTPS, WSS, pairing, PCM and ping/pong verified. Non-silent 10ms blocks: %d", sink.frames.Load())
}
