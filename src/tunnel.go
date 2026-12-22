package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

var (
	quickAddress = regexp.MustCompile(`https://([a-z0-9-]+\.trycloudflare\.com)\b`)
	tunnelID     = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

func cloudBinary(dir string) string {
	name := "cloudflared"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	var candidates []string
	if dir != "" {
		candidates = append(candidates, filepath.Join(cloudDir(dir), name))
	}
	if runtime.GOOS == "darwin" {
		candidates = append(candidates, "/opt/homebrew/bin/cloudflared", "/usr/local/bin/cloudflared")
	} else {
		for _, root := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")} {
			if root != "" {
				candidates = append(candidates, filepath.Join(root, "cloudflared", name))
			}
		}
	}
	if path, err := exec.LookPath(name); err == nil {
		candidates = append(candidates, path)
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && filepath.IsAbs(p) && st.Mode().IsRegular() && (runtime.GOOS == "windows" || st.Mode()&0111 != 0) {
			return p
		}
	}
	return ""
}

// Use an isolated configuration. Never inherit another tunnel's tokens,
// config, ingress rules or account certificate from the user's CLI.
func tunnelCommand(ctx context.Context, dir, bin, work, host, origin string, quick bool) (*exec.Cmd, error) {
	cfg := filepath.Join(work, "airmic.yml")
	config := "{}\n"
	args := []string{"tunnel", "--config", cfg, "--no-autoupdate", "--metrics", "127.0.0.1:0", "--grace-period", "2s"}
	// Optional connector-only override for networks with unstable UDP.
	// This has no effect on the TLS or framing used by the sender.
	if dir != "" {
		if data, err := os.ReadFile(filepath.Join(cloudDir(dir), "protocol")); err == nil {
			switch protocol := strings.TrimSpace(string(data)); protocol {
			case "http2", "quic":
				args = append(args, "--protocol", protocol)
			}
		}
	}
	if quick {
		args = append(args, "--url", origin)
	} else {
		cred := filepath.Join(cloudDir(dir), "tunnel.json")
		var profile struct{ TunnelID string }
		data, err := os.ReadFile(cred)
		if err != nil || json.Unmarshal(data, &profile) != nil || !tunnelID.MatchString(profile.TunnelID) ||
			!cloudHostname(host) || !filepath.IsAbs(cred) {
			return nil, errors.New("本机专用隧道凭据不可用，请检查 Cloudflare 配置。")
		}
		quoted, _ := json.Marshal(cred)
		config = fmt.Sprintf("tunnel: %s\ncredentials-file: %s\ningress:\n  - hostname: %s\n    service: %s\n  - service: http_status:404\n", profile.TunnelID, quoted, host, origin)
		args = append(args, "run", profile.TunnelID)
	}
	if err := os.WriteFile(cfg, []byte(config), 0600); err != nil {
		return nil, errors.New("无法写入临时隧道配置。")
	}
	cmd := connectorCommand(ctx, bin, args...)
	cmd.Dir = work
	cmd.Env = []string{"HOME=" + work, "USERPROFILE=" + work, "LC_ALL=C", "NO_AUTOUPDATE=true"}
	for _, key := range []string{"SystemRoot", "WINDIR", "PATH", "TMP", "TEMP", "TMPDIR"} {
		if value := os.Getenv(key); value != "" {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	cmd.WaitDelay = 2 * time.Second
	return cmd, nil
}

type tunnelEvent struct {
	host      string
	reason    string
	connected bool
}

// Only extract non-sensitive events. Never expose the connector's raw
// stderr, account IDs or credentials in app state, crash messages or logs.
func observeConnector(ctx context.Context, rd io.Reader, out chan<- tunnelEvent) {
	scan := bufio.NewScanner(rd)
	for scan.Scan() {
		line := scan.Text()
		var event tunnelEvent
		switch {
		case strings.Contains(line, "Registered tunnel connection"):
			event.connected = true
		case strings.Contains(line, "status 429"):
			event.reason = "Cloudflare 暂时限制了临时隧道申请，请稍后再试或使用固定域名。"
		case strings.Contains(line, "Unauthorized"), strings.Contains(line, "Invalid tunnel secret"):
			event.reason = "Cloudflare 拒绝了隧道凭据，请检查专用隧道是否仍有效。"
		case strings.Contains(line, "quick tunnel provisioning failed"):
			event.reason = "未能申请临时隧道，请稍后再试或使用固定域名。"
		default:
			if m := quickAddress.FindStringSubmatch(line); len(m) == 2 && cloudHostname(m[1]) {
				event.host = m[1]
			} else {
				continue
			}
		}
		select {
		case out <- event:
		case <-ctx.Done():
			return
		}
	}
}

func (h *hub) runTunnel(ctx context.Context, c *cloudTunnel, host string, managed bool) {
	fail := func(note string) { h.cloudProgress(c, "error", "", note) }
	events := make(chan tunnelEvent, 10)
	ended := make(chan struct{})
	if managed {
		bin := cloudBinary(h.configDir)
		if bin == "" {
			if h.configDir == "" {
				fail("未找到 cloudflared，请先安装 Cloudflare 官方工具。")
				return
			}
			if !h.cloudProgress(c, "installing", "", "正在下载并校验 Cloudflare 官方连接器…") {
				return
			}
			var err error
			bin, err = installConnector(ctx, h.configDir)
			if err != nil {
				fail(err.Error())
				return
			}
			if !h.cloudProgress(c, "starting", "", "") {
				return
			}
		}
		work, err := os.MkdirTemp("", "airmic-tunnel-")
		if err != nil {
			fail("无法创建隧道工作目录。")
			return
		}
		defer os.RemoveAll(work)
		cmd, err := tunnelCommand(ctx, h.configDir, bin, work, host, c.origin, c.mode == "quick")
		if err != nil {
			fail(err.Error())
			return
		}
		reader, writer := io.Pipe()
		defer reader.Close()
		defer writer.Close()
		cmd.Stderr, cmd.Stdout = writer, writer
		if err = cmd.Start(); err != nil {
			fail("无法启动 cloudflared，请检查程序权限。")
			return
		}
		exited := make(chan struct{})
		// Wait for this process only. Without a join, an immediate GUI exit
		// can stop the Go runtime before CommandContext has reaped the child.
		defer func() {
			reader.Close()
			<-exited
		}()
		go func() {
			defer close(exited)
			_ = cmd.Wait()
			writer.Close()
		}()
		go func() {
			observeConnector(ctx, reader, events)
			close(ended)
		}()
	}
	// The external-connector path only opens a local HTTP origin. Its
	// connector is owned by the user and is never started or stopped here.
	registered := !managed
	ready, checking, inFlight := false, false, false
	lastOK := time.Now()
	timeout := time.NewTimer(90 * time.Second)
	defer timeout.Stop()
	tick := time.NewTimer(0)
	defer tick.Stop()
	result := make(chan bool, 1)
	for {
		if registered && host != "" && !checking {
			checking = true
			if !h.cloudProgress(c, "checking", host, "正在验证公网地址…") {
				return
			}
			tick.Reset(0)
		}
		select {
		case <-ctx.Done():
			return
		case <-ended:
			for len(events) > 0 {
				if e := <-events; e.reason != "" {
					fail(e.reason)
					return
				}
			}
			fail("Cloudflare 连接器已退出，请检查网络或隧道配置后重试。")
			return
		case e := <-events:
			if e.reason != "" {
				fail(e.reason)
				return
			}
			if e.connected {
				registered = true
			}
			if e.host != "" && c.mode == "quick" && host == "" {
				host = e.host
			}
		case <-timeout.C:
			if !registered {
				fail("连接 Cloudflare 超时，请检查网络能否出站访问 7844 端口。")
			} else if !managed {
				fail("验证失败。请将该子域名的服务设为 http://" + cloudOrigin + "，并检查连接器。")
			} else {
				fail("公网地址尚未连通，请检查域名解析、HTTPS 与 Cloudflare 访问规则后重试。")
			}
			return
		case <-tick.C:
			if checking && !inFlight {
				inFlight = true
				go func(name string) { result <- probeCloud(ctx, name, c.proof) }(host)
			}
		case ok := <-result:
			inFlight = false
			if ok {
				lastOK = time.Now()
				if !ready {
					ready = true
					timeout.Stop()
					if !h.cloudProgress(c, "ready", host, "") {
						return
					}
				}
				tick.Reset(45 * time.Second)
			} else {
				// One slow probe should not interrupt an active microphone.
				h.mu.Lock()
				live := h.live != nil && h.cloud == c
				h.mu.Unlock()
				if live {
					lastOK = time.Now()
				}
				if ready && time.Since(lastOK) > 60*time.Second {
					ready = false
					timeout.Reset(90 * time.Second)
					if !h.cloudProgress(c, "checking", host, "正在恢复公网连接…") {
						return
					}
				}
				tick.Reset(3 * time.Second)
			}
		}
	}
}
