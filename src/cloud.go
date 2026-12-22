package main

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"time"
)

const (
	cloudOrigin = "127.0.0.1:47689"
	cloudProbe  = "/.well-known/airmic"
)

type cloudState struct {
	Fixed string `json:"fixed,omitempty"`
	Mode  string `json:"mode,omitempty"`
	Host  string `json:"host,omitempty"`
	Phase string `json:"phase,omitempty"`
	Note  string `json:"note,omitempty"`
}

// One instance per activation. The connector can reach only this ephemeral
// loopback listener. The LAN TLS endpoint and the local UI are separate.
type cloudTunnel struct {
	mode, host, phase, note string // guarded by hub.mu
	proof                   string
	origin                  string
	srv                     *http.Server
	listener                net.Listener
	cancel                  context.CancelFunc
	slots                   chan struct{}
}

func cloudDir(dir string) string { return filepath.Join(dir, "Cloudflare") }

// Remote reception is opt-in on a Mac with its own local tunnel profile.
// A distributed binary or a sending computer never inherits that profile.
func savedCloudHost(dir string) string {
	if dir == "" || runtime.GOOS != "darwin" {
		return ""
	}
	st, err := os.Stat(filepath.Join(cloudDir(dir), "tunnel.json"))
	if err != nil || !st.Mode().IsRegular() {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(cloudDir(dir), "hostname"))
	host := strings.ToLower(strings.TrimSpace(string(data)))
	if err != nil || !cloudHostname(host) {
		return ""
	}
	return host
}

var cloudLabel = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
var cloudTLD = regexp.MustCompile(`^[a-z]{2,63}$`)

func cloudHostname(host string) bool {
	if len(host) > 253 {
		return false
	}
	labels := strings.Split(host, ".")
	if len(labels) < 3 || !cloudTLD.MatchString(labels[len(labels)-1]) {
		return false
	}
	for _, part := range labels {
		if !cloudLabel.MatchString(part) {
			return false
		}
	}
	switch labels[len(labels)-1] {
	case "localhost", "local", "internal", "lan", "home", "invalid", "test", "onion", "arpa":
		return false
	}
	return true
}

// Resolve once via net.Dialer. Check the concrete address at socket creation
// so a pasted public URL cannot be used to contact a private host.
func publicDial(ctx context.Context, network, address string) (net.Conn, error) {
	d := net.Dialer{Timeout: 5 * time.Second, ControlContext: func(_ context.Context, _, addr string, _ syscall.RawConn) error {
		endpoint, err := netip.ParseAddrPort(addr)
		ip := endpoint.Addr().Unmap()
		if err != nil || endpoint.Port() != 443 || !ip.IsGlobalUnicast() || ip.IsPrivate() ||
			netip.MustParsePrefix("100.64.0.0/10").Contains(ip) || netip.MustParsePrefix("0.0.0.0/8").Contains(ip) ||
			netip.MustParsePrefix("240.0.0.0/4").Contains(ip) {
			return errors.New("仅支持公网 HTTPS 域名")
		}
		return nil
	}}
	return d.DialContext(ctx, network, address)
}

func sameCloudOrigin(r *http.Request, host string) bool {
	origins := r.Header.Values("Origin")
	return len(origins) == 0 || len(origins) == 1 && origins[0] == "https://"+host
}
func (h *hub) cloudHandler(c *cloudTunnel) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		secured(w)
		h.mu.Lock()
		host, secret := c.host, h.cloudSecret
		enabled := h.cloud == c && !h.disabled && host != "" && (c.phase == "checking" || c.phase == "ready")
		ready := c.phase == "ready"
		h.mu.Unlock()
		if !enabled || !net.ParseIP(clientIP(r)).IsLoopback() || !strings.EqualFold(r.Host, host) ||
			r.Header.Get("X-Forwarded-Proto") != "https" || !sameCloudOrigin(r, host) ||
			r.URL.RawQuery != "" || r.URL.RawPath != "" || (r.Method != "GET" && r.Method != "HEAD") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; connect-src 'self' wss://"+host+"; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		w.Header().Set("X-Robots-Tag", "noindex, nofollow, noarchive")
		w.Header().Set("Cloudflare-CDN-Cache-Control", "no-store")
		if r.URL.Path == cloudProbe {
			w.Header().Set("Content-Type", "text/plain")
			io.WriteString(w, c.proof)
			return
		}
		if !ready {
			http.NotFound(w, r)
			return
		}
		switch r.URL.Path {
		case "/bridge":
			h.sealedStream(w, r, c, host, secret)
		case "/", "/sender.html", "/airmic.webmanifest", "/icon-192.png", "/icon-512.png",
			"/base.css", "/sender.css", "/ribbon.jpg", "/common.js", "/icons.js", "/pcm.js",
			"/sealed.js", "/transport.js", "/sender.js":
			servePage(w, r, false, true)
		default:
			http.NotFound(w, r)
		}
	}
}

func (h *hub) startCloud(mode, domain string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.startCloudLocked(mode, domain)
}
func (h *hub) startCloudLocked(mode, domain string) error {
	if runtime.GOOS != "darwin" || h.fixedHost == "" {
		return errors.New("跨网接收需要在 Mac 上配置本机专用隧道")
	}
	if h.disabled || h.closing {
		return errors.New("请先恢复接收")
	}
	if h.live != nil || h.testing {
		return errors.New("请先断开或等待检测结束")
	}
	domain = strings.ToLower(strings.TrimSpace(domain))
	addr := "127.0.0.1:0"
	switch mode {
	case "quick":
		domain = ""
	case "fixed":
		if !cloudHostname(domain) {
			return errors.New("请填写完整子域名，例如 mic.example.com")
		}
		if domain != h.fixedHost {
			addr = cloudOrigin
		}
	default:
		return errors.New("连接方式无效")
	}
	h.stopCloudLocked()
	h.rotate()
	h.lastError = ""
	c := &cloudTunnel{mode: mode, host: domain, phase: "starting", proof: randomString(20), slots: make(chan struct{}, 12)}
	h.cloud = c
	ln, err := net.Listen("tcp4", addr)
	if err != nil {
		c.phase, c.note = "error", "本机端口被占用，请关闭其他声桥实例后重试。"
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.origin = "http://" + ln.Addr().String()
	c.listener, c.cancel = ln, cancel
	c.srv = server(h.cloudHandler(c))
	go c.srv.Serve(ln)
	h.cloudWorkers.Add(1)
	go func() {
		defer h.cloudWorkers.Done()
		h.runTunnel(ctx, c, domain, addr != cloudOrigin)
	}()
	return nil
}

func (c *cloudTunnel) shutdown() {
	if c.cancel != nil {
		c.cancel()
	}
	if c.listener != nil {
		c.listener.Close()
	}
	if c.srv != nil {
		c.srv.Close()
	}
}
func (h *hub) stopCloudLocked() {
	c := h.cloud
	h.cloud = nil
	if c != nil {
		c.shutdown()
	}
}

func (h *hub) cloudProgress(c *cloudTunnel, phase, host, note string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cloud != c || h.disabled || c.phase == "error" {
		return false
	}
	if host != "" {
		c.host = host
	}
	c.phase, c.note = phase, note
	if phase == "error" {
		h.releaseLocked("")
		h.rotate()
		c.shutdown()
	}
	return true
}

// A registered connector alone does not prove that public DNS, TLS and the
// configured ingress all point back to this particular receiver. Never send
// a pairing secret with a probe, and never follow an HTTP redirect.
func probeCloud(ctx context.Context, host, proof string) bool {
	tr := &http.Transport{DialContext: publicDial, DisableKeepAlives: true, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}}
	client := &http.Client{Transport: tr, Timeout: 6 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, "GET", "https://"+host+cloudProbe, nil)
	if err != nil {
		return false
	}
	req.Header.Set("User-Agent", "AirMic/"+version+" (Tunnel verification)")
	req.Header.Set("Cache-Control", "no-cache")
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 80))
	return err == nil && match(proof, string(body))
}
