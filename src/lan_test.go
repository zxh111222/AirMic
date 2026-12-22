package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestObsoleteAddressFallsBackToLAN(t *testing.T) {
	dir := t.TempDir()
	prefs := []byte(`{"network":"100.77.88.99","gain":94,"delay":60,"cloudDelay":120}`)
	if err := os.WriteFile(filepath.Join(dir, "preferences.json"), prefs, 0600); err != nil {
		t.Fatal(err)
	}
	h, err := newHub(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if h.cfg.Network != "127.0.0.1" || !h.hasNetwork() || h.cloud != nil {
		t.Fatal("stale address must be replaced with an available local interface")
	}
	if h.cfg.Gain != 94 || h.currentDelay() != 60 || h.cloudDelay != 120 {
		t.Fatal("sound preferences must survive a network change")
	}
}

func TestNetworkSelectionAndIsolation(t *testing.T) {
	h, e := newHub("", true)
	if e != nil {
		t.Fatal(e)
	}
	const lan = "192.168.20.10"
	const other = "10.20.3.12"
	const phone = "10.20.3.51"
	h.nets = []network{{lan, "en0"}, {other, "en1"}}
	h.identity, e = makeIdentity("", h.nets)
	if e != nil {
		t.Fatal(e)
	}
	h.cfg.Network = lan
	h.port = 47688
	h.cfg.Device = "mock"
	h.routes = routeList{Devices: []device{{"mock", "mock", "mock", true}}, Default: "mock"}
	h.factory = func(id string) (audioSink, error) { return &testSink{}, nil }
	before := h.state().Link
	cfg := h.cfg
	cfg.Network = other
	cfg.Delay = 80
	if err := h.setConfig(cfg); err != nil {
		t.Fatal(err)
	}
	dest, err := parseLink(h.state().Link)
	if err != nil || !strings.HasPrefix(dest.address, other+":") {
		t.Fatalf("network link %+v %v", dest, err)
	}
	old, _ := parseLink(before)
	if old.token == dest.token {
		t.Fatal("secret was not rotated")
	}
	if err := h.identity.cert.Leaf.VerifyHostname(other); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		source, local, host string
		want                bool
	}{
		{phone, other, other, true}, {phone, lan, lan, false}, {"192.168.20.4", lan, lan, false}, {"86.22.11.5", other, other, false},
		{phone, other, lan, false}, {"100.63.1.1", other, other, false}, {"100.128.1.1", other, other, false}, {"100.100.100.100", other, other, false},
	} {
		ok := validPath(other, net.ParseIP(tc.source), net.ParseIP(tc.local), tc.host+":47688", 47688)
		if ok != tc.want {
			t.Errorf("bad path %+v", tc)
		}
	}
	for _, ip := range []string{"100.64.0.1", "100.90.88.30", "100.127.255.254", "8.8.8.8"} {
		if private(net.ParseIP(ip)) {
			t.Fatalf("unexpected LAN address: %s", ip)
		}
		if _, err := parseLink(strings.Replace(h.state().Link, other, ip, 1)); err == nil {
			t.Fatalf("unexpected non-LAN pairing: %s", ip)
		}
	}
	// Exercise the actual HTTP handler with two distinct local interfaces.
	session := ""
	post := func(path string, data []byte) reply {
		r := httptest.NewRequest("POST", "https://"+dest.address+"/audio/"+path, bytes.NewReader(data))
		r.RemoteAddr = phone + ":58620"
		r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP(other), Port: h.port}))
		r.TLS = &tls.ConnectionState{Version: tls.VersionTLS13}
		r.Header.Set("Authorization", "Bearer "+session)
		r.Header.Set("X-Sequence", "0")
		w := httptest.NewRecorder()
		h.public(w, r)
		if w.Code != 200 {
			t.Fatalf("HTTP %s failed %d, %s", path, w.Code, w.Body.String())
		}
		var result reply
		json.Unmarshal(w.Body.Bytes(), &result)
		return result
	}
	j, _ := json.Marshal(hello{Type: "hello", Token: dest.token, Name: "Wi-Fi Android"})
	session = post("open", j).Session
	if session == "" {
		t.Fatal("no session")
	}
	var data []byte
	for i := 0; i < 5; i++ {
		data = append(data, tonePacket(i)...)
	}
	post("pcm", data)
	time.Sleep(25 * time.Millisecond)
	if h.state().Audio.Bytes != int64(len(data)) || h.state().PeerIP != phone {
		t.Fatal("remote audio missing")
	}
	post("stop", nil)
}
