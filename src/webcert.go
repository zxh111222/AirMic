package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Optional browser-only HTTPS. The main native link keeps using its own
// pinned IP certificate even when the DNS endpoint is enabled. Issuance
// happens only after the user sees and approves the exact domain.
type browserCert struct {
	name string
	cert tls.Certificate
}

func (h *hub) hasNetwork() bool {
	return slices.ContainsFunc(h.nets, func(n network) bool { return n.IP == h.cfg.Network })
}
func (h *hub) webReady() bool {
	return h.cloud == nil && h.browser != nil && h.hasNetwork() && overlay(net.ParseIP(h.cfg.Network)) &&
		time.Now().Add(time.Minute).Before(h.browser.cert.Leaf.NotAfter)
}
func (h *hub) webAddress() string {
	if !h.webReady() {
		return ""
	}
	return net.JoinHostPort(h.browser.name, strconv.Itoa(h.port))
}
func (h *hub) webLink() string {
	if address := h.webAddress(); address != "" {
		return fmt.Sprintf("https://%s/#%s.%s", address, h.token, h.identity.pin)
	}
	return ""
}
func (h *hub) getCertificate(info *tls.ClientHelloInfo) (*tls.Certificate, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.webReady() && strings.EqualFold(info.ServerName, h.browser.name) {
		cert := h.browser.cert
		return &cert, nil
	}
	cert := h.identity.cert
	return &cert, nil
}
func tailscaleBinary() string {
	var candidates []string
	if runtime.GOOS == "darwin" {
		const name = "Tailscale.app/Contents/MacOS/Tailscale"
		candidates = []string{"/Applications/" + name, "/opt/homebrew/bin/tailscale", "/usr/local/bin/tailscale"}
		if home, err := os.UserHomeDir(); err == nil {
			candidates = append(candidates, filepath.Join(home, "Applications", name))
		}
		if exe, err := os.Executable(); err == nil && strings.HasPrefix(exe, "/Volumes/") {
			components := strings.Split(exe, "/")
			if len(components) > 3 {
				candidates = append(candidates, filepath.Join("/Volumes", components[2], "Applications", name))
			}
		}
	} else if runtime.GOOS == "windows" {
		for _, env := range []string{"ProgramFiles", "ProgramW6432"} {
			if folder := os.Getenv(env); folder != "" {
				candidates = append(candidates, filepath.Join(folder, "Tailscale", "tailscale.exe"))
			}
		}
	}
	if p, err := exec.LookPath("tailscale"); err == nil && filepath.IsAbs(p) {
		candidates = append(candidates, p)
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
			return p
		}
	}
	return ""
}

func readSelf(raw []byte, ip string) (string, error) {
	var st struct {
		BackendState string
		CertDomains  []string
		TailscaleIPs []string
		Self         struct {
			DNSName      string
			TailscaleIPs []string
		}
	}
	if json.Unmarshal(raw, &st) != nil || st.BackendState != "Running" ||
		!overlay(net.ParseIP(ip)) || (!slices.Contains(st.Self.TailscaleIPs, ip) && !slices.Contains(st.TailscaleIPs, ip)) {
		return "", errors.New("请确认 Tailscale 正在运行，并选择与本机相同的 100.x 地址")
	}
	name := strings.ToLower(strings.TrimSuffix(st.Self.DNSName, "."))
	if !strings.HasSuffix(name, ".ts.net") || strings.Count(name, ".") < 3 ||
		len(name) > 253 || !slices.Contains(st.CertDomains, name) {
		return "", errors.New("请先在 Tailscale 管理页的 DNS 中启用 MagicDNS 和 HTTPS Certificates")
	}
	for _, part := range strings.Split(name, ".") {
		if len(part) == 0 || len(part) > 63 || part[0] == '-' || part[len(part)-1] == '-' ||
			strings.Trim(part, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" {
			return "", errors.New("无法确认此设备的 Tailscale 域名")
		}
	}
	return name, nil
}

func browserIdentity(raw []byte, name string, roots *x509.CertPool) (*browserCert, error) {
	pair, err := tls.X509KeyPair(raw, raw)
	if err != nil {
		return nil, err
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return nil, err
	}
	if leaf.IsCA || time.Now().Add(time.Minute).After(leaf.NotAfter) {
		return nil, errors.New("网页证书已过期或用途无效")
	}
	chain := x509.NewCertPool()
	for _, der := range pair.Certificate[1:] {
		inter, e := x509.ParseCertificate(der)
		if e != nil {
			return nil, e
		}
		chain.AddCert(inter)
	}
	if _, err = leaf.Verify(x509.VerifyOptions{DNSName: name, Intermediates: chain, Roots: roots}); err != nil {
		return nil, err
	}
	pair.Leaf = leaf
	return &browserCert{name, pair}, nil
}

func (h *hub) prepareWeb(ctx context.Context, approve string) (string, error) {
	h.mu.Lock()
	ip := h.cfg.Network
	ok := h.cloud == nil && h.hasNetwork() && overlay(net.ParseIP(ip))
	h.mu.Unlock()
	if !ok {
		return "", errors.New("请先在「连接方式」选择 Tailscale")
	}
	path := tailscaleBinary()
	if path == "" {
		return "", errors.New("找不到 Tailscale 命令行程序，请先安装 Tailscale 桌面版")
	}
	scanCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	raw, err := tailCommand(scanCtx, path, "status", "--json", "--peers=false").Output()
	if err != nil {
		return "", errors.New("无法读取 Tailscale 状态，请检查登录和命令行工具")
	}
	name, err := readSelf(raw, ip)
	if err != nil || approve == "" {
		return name, err
	}
	if approve != name {
		return "", errors.New("设备域名已变化，请重新确认")
	}
	certCtx, closeCtx := context.WithTimeout(ctx, 70*time.Second)
	defer closeCtx()
	// Tailscale returns both PEM blocks on stdout. Nothing is logged or
	// written to the app folder. The daemon maintains its own cache.
	bundle, err := tailCommand(certCtx, path, "cert", "--cert-file=-", "--key-file=-", name).Output()
	defer clear(bundle)
	if err != nil {
		return "", errors.New("未能获取网页证书，请检查 Tailscale 中的 HTTPS 权限并稍后重试")
	}
	cert, err := browserIdentity(bundle, name, nil)
	if err != nil {
		return "", errors.New("无法验证网页证书的域名或信任链，请稍后再试")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cloud != nil || h.cfg.Network != ip || !h.hasNetwork() {
		return "", errors.New("网络已改变，请重新确认")
	}
	h.browser = cert
	return name, nil
}
