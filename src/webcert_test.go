package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTrustedWebIsOptional(t *testing.T) {
	const name = "mini.test-lab.ts.net"
	const addr = "100.89.53.14"
	status := `{"BackendState":"Running","Self":{"DNSName":"mini.test-lab.ts.net.","TailscaleIPs":["100.89.53.14"]},"CertDomains":["mini.test-lab.ts.net"]}`
	if got, e := readSelf([]byte(status), addr); e != nil || got != name {
		t.Fatal(got, e)
	}
	for _, s := range []string{strings.Replace(status, addr, "100.100.8.11", 1),
		strings.ReplaceAll(status, ".ts.net", ".example.com"), strings.Replace(status, "Running", "Stopped", 1),
		strings.ReplaceAll(status, "mini.", "-mini."), strings.ReplaceAll(status, "mini.", "mini/."), strings.Replace(status, "CertDomains", "unavailable", 1)} {
		if _, e := readSelf([]byte(s), addr); e == nil {
			t.Fatal("accepted unverified domain", s)
		}
	}
	h, err := newHub("", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, e := h.prepareWeb(t.Context(), ""); e == nil {
		t.Fatal("LAN requested a domain")
	}
	if h.state().WebLink != "" {
		t.Fatal("browser domain enabled without consent")
	}
	h.nets = []network{{addr, "Tailscale", true}, {"192.168.1.1", "en0", false}}
	h.cfg.Network = addr
	h.port = 47688
	q, e := makeIdentity("", h.nets)
	if e != nil {
		t.Fatal(e)
	}
	key, e := x509.MarshalPKCS8PrivateKey(q.cert.PrivateKey)
	if e != nil {
		t.Fatal(e)
	}
	combined := append(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: q.cert.Certificate[0]}), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key})...)
	trusted := x509.NewCertPool()
	trusted.AddCert(q.cert.Leaf)
	if _, e := browserIdentity(combined, name, trusted); e == nil {
		t.Fatal("wrong name")
	}
	if _, e := browserIdentity(combined, "localhost", x509.NewCertPool()); e == nil {
		t.Fatal("untrusted chain")
	}
	parsed, e := browserIdentity(combined, "localhost", trusted)
	if e != nil {
		t.Fatal(e)
	}
	// Use an in-memory fixture to exercise SNI and request dispatch. Never
	// invoke the CLI or request a real public certificate during tests.
	parsed.name = name
	h.browser = parsed
	st := h.state()
	if !strings.HasPrefix(st.Link, "https://"+addr+":47688/") || !strings.HasPrefix(st.WebLink, "https://"+name+":47688/") {
		t.Fatal("incorrect endpoint")
	}
	for _, sni := range []string{name, "", "other.example"} {
		cert, e := h.getCertificate(&tls.ClientHelloInfo{ServerName: sni})
		if e != nil {
			t.Fatal(e)
		}
		if (cert.Leaf == parsed.cert.Leaf) != (sni == name) {
			t.Error("incorrect SNI selection")
		}
	}
	for _, tc := range []struct {
		src, dst, sni string
		want          int
	}{
		{"100.99.23.11", addr, name, 200}, {"100.99.23.11", addr, "", 403}, {"192.168.2.21", addr, name, 403}, {"100.89.77.22", "192.168.1.1", name, 403}} {
		r := httptest.NewRequest("GET", st.WebLink[:strings.Index(st.WebLink, "#")], nil)
		r.RemoteAddr = tc.src + ":50000"
		r.TLS = &tls.ConnectionState{ServerName: tc.sni}
		r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP(tc.dst), Port: h.port}))
		w := httptest.NewRecorder()
		h.public(w, r)
		if w.Code != tc.want {
			t.Error(tc, w.Code)
		}
	}
	cfg := st.Config
	cfg.Network = "192.168.1.1"
	if err = h.setConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if h.webReady() || h.state().WebLink != "" || h.browser != nil {
		t.Fatal("domain kept after leaving Tailscale")
	}
}

func TestVPNLossDoesNotSwitchToLAN(t *testing.T) {
	h, err := newHub("", true)
	if err != nil {
		t.Fatal(err)
	}
	const ip = "100.99.98.43"
	h.nets = []network{{ip, "Tailscale", true}}
	h.cfg.Network = ip
	old := h.state()
	if err = h.rescan(); err != nil {
		t.Fatal(err)
	}
	st := h.state()
	if st.Config.Network != ip || !st.Offline || !st.Remote || st.Link == old.Link {
		t.Fatal("unexpected fallback or stale link")
	}
	c := st.Config
	c.Network = "127.0.0.1"
	if err = h.setConfig(c); err != nil || h.state().Offline {
		t.Fatal("manual recovery failed", err)
	}
}
