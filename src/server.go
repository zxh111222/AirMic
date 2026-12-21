package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	qrcode "github.com/skip2/go-qrcode"
)

//go:embed web/*
var files embed.FS

func respond(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(value)
}
func respondError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(reply{Type: "error", Error: msg})
}
func secured(w http.ResponseWriter) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Permissions-Policy", "microphone=(self), camera=(), geolocation=()")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; connect-src 'self' ws://127.0.0.1:* wss:; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
}
func serveWeb(w http.ResponseWriter, r *http.Request, admin bool) {
	servePage(w, r, admin, false)
}
func servePage(w http.ResponseWriter, r *http.Request, admin, cloud bool) {
	if r.Method != "GET" && r.Method != "HEAD" {
		http.NotFound(w, r)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/")
	if path == "" {
		if admin {
			path = "desktop.html"
		} else {
			path = "sender.html"
		}
	} else if !admin && strings.HasPrefix(path, "desktop") {
		http.NotFound(w, r)
		return
	}
	if strings.Contains(path, "/") || strings.HasPrefix(path, ".") {
		http.NotFound(w, r)
		return
	}
	data, err := files.ReadFile("web/" + path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if cloud && path == "sender.html" {
		data = bytes.Replace(data, []byte("<head>"), []byte(`<head><meta name="airmic-network" content="cloud">`), 1)
	}
	switch filepath.Ext(path) {
	case ".js":
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	case ".html":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	case ".css":
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	case ".webmanifest":
		w.Header().Set("Content-Type", "application/manifest+json")
	case ".jpg", ".png":
		w.Header().Set("Cache-Control", "private, max-age=86400")
	}
	http.ServeContent(w, r, path, time.Time{}, bytes.NewReader(data))
}
func (h *hub) public(w http.ResponseWriter, r *http.Request) {
	secured(w)
	h.mu.Lock()
	remoteIP := net.ParseIP(clientIP(r))
	bound, _ := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
	host := r.Host
	if r.TLS != nil && h.webReady() && r.TLS.ServerName == h.browser.name && host == h.webAddress() {
		host = net.JoinHostPort(h.cfg.Network, strconv.Itoa(h.port))
	}
	valid := h.cloud == nil && bound != nil && h.hasNetwork() && validPath(h.cfg.Network, remoteIP, bound.IP, host, h.port)
	h.mu.Unlock()
	if !valid {
		http.Error(w, "请使用接收端当前选择的网络", 403)
		return
	}
	switch {
	case r.URL.Path == "/audio":
		h.stream(w, r)
	case r.Method == "POST" && strings.HasPrefix(r.URL.Path, "/audio/"):
		h.chunks(w, r)
	case r.URL.Path == "/android.apk" && r.Method == "GET":
		if path := h.assets["android"]; path != "" {
			w.Header().Set("Content-Type", "application/vnd.android.package-archive")
			w.Header().Set("Content-Disposition", `attachment; filename="AirMic.apk"`)
			http.ServeFile(w, r, path)
		} else {
			http.NotFound(w, r)
		}
	default:
		serveWeb(w, r, false)
	}
}
func (h *hub) local(w http.ResponseWriter, r *http.Request) {
	secured(w)
	if r.Host != h.controls || !net.ParseIP(clientIP(r)).IsLoopback() {
		http.Error(w, "拒绝访问", 403)
		return
	}
	if r.URL.Path == "/relay" {
		h.relay(w, r)
		return
	}
	if !strings.HasPrefix(r.URL.Path, "/api/") {
		serveWeb(w, r, true)
		return
	}
	if !match("Bearer "+h.admin, r.Header.Get("Authorization")) {
		respondError(w, 401, "窗口已失效，请重新打开声桥")
		return
	}
	if r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+h.controls {
		respondError(w, 403, "来源无效")
		return
	}
	switch {
	case r.URL.Path == "/api/state" && r.Method == "GET":
		respond(w, h.state())
	case r.URL.Path == "/api/qr" && r.Method == "GET":
		st := h.state()
		link := st.Link
		if st.Offline {
			respondError(w, 409, "请先连接所选网络")
			return
		}
		if r.URL.Query().Get("kind") == "web" {
			if st.WebLink == "" {
				respondError(w, 409, "请先启用网页版 HTTPS")
				return
			}
			link = st.WebLink
		}
		if r.URL.Query().Get("kind") == "apk" {
			if !st.APK {
				respondError(w, 409, "当前网络不提供安装包")
				return
			}
			link = strings.Split(link, "#")[0] + "android.apk"
		}
		qr, err := qrcode.Encode(link, qrcode.Medium, -9)
		if err != nil {
			respondError(w, 500, "生成二维码失败")
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Write(qr)
	case r.URL.Path == "/api/do" && r.Method == "POST":
		var arg struct {
			Action string   `json:"action"`
			Domain string   `json:"domain"`
			Mode   string   `json:"mode"`
			Value  bool     `json:"value"`
			Config settings `json:"config"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&arg) != nil {
			respondError(w, 400, "命令无效")
			return
		}
		var err error
		var amplitude float64
		var domain string
		switch arg.Action {
		case "scan":
			err = h.rescan()
		case "config":
			err = h.setConfig(arg.Config)
		case "network":
			err = h.configure(arg.Config, true)
		case "cloud":
			err = h.startCloud(arg.Mode, arg.Domain)
		case "web-domain":
			domain, err = h.prepareWeb(r.Context(), "")
		case "web-cert":
			if arg.Domain == "" {
				err = fmt.Errorf("请先确认设备域名")
			} else {
				domain, err = h.prepareWeb(r.Context(), arg.Domain)
			}
		case "test":
			amplitude, err = h.check()
		case "select":
			st := h.state()
			err = selectInput(st.Config.Device)
			if err == nil {
				time.Sleep(180 * time.Millisecond)
				err = h.rescan()
			}
		case "sound", "driver", "permissions", "microphone", "tailscale", "cloudflare":
			err = openSettings(arg.Action)
		default:
			err = h.toggle(arg.Action, arg.Value)
		}
		if err != nil {
			respondError(w, 400, err.Error())
			return
		}
		respond(w, map[string]any{"state": h.state(), "amplitude": amplitude, "domain": domain})
	default:
		http.NotFound(w, r)
	}
}

type servers struct {
	hub     *hub
	ui, lan *http.Server
	cancel  context.CancelFunc
	url     string
}

func server(handler http.HandlerFunc) *http.Server {
	return &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 25 * time.Second, MaxHeaderBytes: 16384, ErrorLog: log.New(io.Discard, "", 0)}
}
func (h *hub) serve(preferred int) (*servers, error) {
	bind := "0.0.0.0"
	if h.localOnly {
		bind = "127.0.0.1"
	}
	lan, err := net.Listen("tcp4", net.JoinHostPort(bind, strconv.Itoa(preferred)))
	if err != nil && preferred != 0 {
		lan, err = net.Listen("tcp4", net.JoinHostPort(bind, "0"))
	}
	if err != nil {
		return nil, fmt.Errorf("无法监听局域网端口: %w", err)
	}
	local, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		lan.Close()
		return nil, err
	}
	h.port = lan.Addr().(*net.TCPAddr).Port
	h.controls = local.Addr().String()
	ctx, cancel := context.WithCancel(context.Background())
	s := &servers{hub: h, cancel: cancel, ui: server(h.local), lan: server(h.public), url: "http://" + h.controls + "/#" + h.admin}
	s.ui.WriteTimeout = 85 * time.Second
	cfg := &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: h.getCertificate}
	go s.ui.Serve(local)
	go s.lan.Serve(tls.NewListener(lan, cfg))
	go func() {
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		count := 0
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-tick.C:
				h.watch(now)
				count++
				if count%12 == 0 {
					h.rescan()
				}
			}
		}
	}()
	return s, nil
}
func (s *servers) close() {
	s.cancel()
	s.ui.Close()
	s.lan.Close()
	s.hub.mu.Lock()
	s.hub.disabled = true
	s.hub.closing = true
	s.hub.endAwake()
	s.hub.releaseLocked("")
	s.hub.stopCloudLocked()
	s.hub.mu.Unlock()
	s.hub.cloudWorkers.Wait()
}
func (h *hub) addAssets() {
	exe, _ := os.Executable()
	folder := filepath.Dir(exe)
	options := []string{filepath.Join(folder, "AirMic.apk")}
	if runtime.GOOS == "darwin" {
		options = append(options, filepath.Join(folder, "..", "Resources", "AirMic.apk"))
	}
	for _, path := range options {
		if st, err := os.Stat(path); err == nil && st.Mode().IsRegular() {
			h.assets["android"] = path
			break
		}
	}
}
