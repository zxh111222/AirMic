package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNetworkSelectionAndOverlay(t *testing.T) {
	h, e := newHub("", true)
	if e != nil {
		t.Fatal(e)
	}
	const lan = "192.168.20.10"
	const tail = "100.88.17.3"
	const phone = "100.72.18.8"
	if !overlay(net.ParseIP(tail)) || !tunnelName("utun4") || !tunnelName("Tailscale") || tunnelName("en1") {
		t.Fatal("Tailscale discovery")
	}
	h.nets = []network{{lan, "en0", false}, {tail, "utun8", true}}
	h.identity, e = makeIdentity("", h.nets)
	if e != nil {
		t.Fatal(e)
	}
	h.cfg.Network = lan
	h.port = 47688
	h.cfg.Device = "mock"
	h.routes = routeList{[]device{{"mock", "mock", "mock", true}}, "mock"}
	h.factory = func(id string) (audioSink, error) { return &testSink{}, nil }
	before := h.state().Link
	cfg := h.cfg
	cfg.Network = tail
	cfg.Delay = 80
	if err := h.setConfig(cfg); err != nil {
		t.Fatal(err)
	}
	dest, err := parseLink(h.state().Link)
	if err != nil || !strings.HasPrefix(dest.address, tail+":") {
		t.Fatalf("cross-network link %+v %v", dest, err)
	}
	old, _ := parseLink(before)
	if old.token == dest.token {
		t.Fatal("secret was not rotated")
	}
	if err := h.identity.cert.Leaf.VerifyHostname(tail); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		source, local, host string
		want                bool
	}{
		{phone, tail, tail, true}, {phone, lan, lan, false}, {"192.168.20.4", lan, lan, false}, {"86.22.11.5", tail, tail, false},
		{phone, tail, lan, false}, {"100.63.1.1", tail, tail, false}, {"100.128.1.1", tail, tail, false}, {"100.100.100.100", tail, tail, false},
	} {
		ok := validPath(tail, net.ParseIP(tc.source), net.ParseIP(tc.local), tc.host+":47688", 47688)
		if ok != tc.want {
			t.Errorf("bad path %+v", tc)
		}
	}
	// Exercise the actual HTTP handler with distinct tailnet IPs, without
	// contacting a third-party VPN or pretending to have a real tailnet.
	session := ""
	post := func(path string, data []byte) reply {
		r := httptest.NewRequest("POST", "https://"+dest.address+"/audio/"+path, bytes.NewReader(data))
		r.RemoteAddr = phone + ":58620"
		r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP(tail), Port: h.port}))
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
	j, _ := json.Marshal(hello{Type: "hello", Token: dest.token, Name: "5G Android"})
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
