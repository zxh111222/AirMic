// AirMic sends one remote microphone to a selected local virtual input.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
)

func init() { runtime.LockOSThread() }
func main() {
	headless := flag.Bool("headless", false, "仅运行服务，控制地址仅输出到当前终端")
	test := flag.Bool("check", false, "在选定虚拟输入上收发短测试音并退出")
	list := flag.Bool("devices", false, "列出支持的虚拟设备")
	ephemeral := flag.Bool("ephemeral", false, "不保存设置和证书")
	local := flag.Bool("local-only", false, "仅监听回环地址")
	cloud := flag.Bool("cloud", false, "启动时连接已配置的本机 Cloudflare 专用隧道")
	port := flag.Int("port", 47688, "局域网 HTTPS 端口")
	flag.Parse()
	if *list {
		json.NewEncoder(os.Stdout).Encode(routes())
		return
	}
	if *port < 0 || *port > 65535 {
		fmt.Fprintln(os.Stderr, "无效的端口")
		os.Exit(2)
	}
	var dir string
	if !*ephemeral {
		base, err := os.UserConfigDir()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		dir = filepath.Join(base, "AirMic")
	}
	h, err := newHub(dir, *local)
	if err != nil {
		startupError(err.Error(), *headless || *test)
		os.Exit(1)
	}
	if *test {
		amp, err := h.check()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Printf("PASS 997 Hz · %s · input amplitude %.6f\n", h.cfg.Device, amp)
		return
	}
	h.addAssets()
	s, err := h.serve(*port)
	if err != nil {
		startupError(err.Error(), *headless)
		os.Exit(1)
	}
	defer s.close()
	if *cloud {
		if h.fixedHost == "" {
			startupError("未配置声桥专用隧道。请先在连接设置中配置域名。", *headless)
			return
		}
		if err := h.startCloud("fixed", h.fixedHost); err != nil {
			startupError(err.Error(), *headless)
			return
		}
	}
	terminate := make(chan os.Signal, 1)
	signal.Notify(terminate, os.Interrupt, syscall.SIGTERM)
	if *headless {
		fmt.Println(s.url)
		<-terminate
		return
	}
	done := make(chan struct{})
	go func() {
		old := -1
		tick := time.NewTicker(350 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-terminate:
				stopWindow()
				return
			case <-tick.C:
				st := h.state()
				state := 0
				if st.Awake {
					state = 4
				}
				if st.Peer != "" {
					state = 1
					if st.Muted || st.Audio.Paused {
						state = 2
					}
				}
				if st.Disabled {
					state = 3
				}
				if old != state {
					windowStatus(state)
					old = state
				}
			}
		}
	}()
	runWindow(s.url)
	close(done)
}
