package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const version = "1.1.0"

type settings struct {
	Device  string `json:"device"`
	Gain    int    `json:"gain"`
	Delay   int    `json:"delay"`
	Network string `json:"network"`
}

// Keep private-network latency independent from the jitter buffer used on
// the public tunnel. Older preference files have just the embedded settings.
type preferences struct {
	settings
	CloudDelay int `json:"cloudDelay"`
}
type hub struct {
	mu                       sync.Mutex
	configDir                string
	localOnly                bool
	routes                   routeList
	identity                 identity
	browser                  *browserCert
	cloud                    *cloudTunnel
	fixedHost                string
	cloudSecret              string
	cloudDelay               int
	cloudWorkers             sync.WaitGroup
	closing                  bool
	nets                     []network
	port                     int
	hostname                 string
	controls                 string
	admin                    string
	token, pin               string
	cfg                      settings
	muted, disabled, testing bool
	releaseAwake             func()
	lastError                string
	live                     *session
	factory                  func(string) (audioSink, error)
	tries                    map[string]int
	limitReset               time.Time
	totalTries               int
	assets                   map[string]string
}
type session struct {
	name      string
	id        string
	sender    string
	since     time.Time
	player    *playout
	closeConn func()
	lastRead  time.Time
	next      int64
	pending   map[int64][]byte
	endSeq    int64
	endReady  chan struct{}
	rtt       int
}
type status struct {
	Version  string     `json:"version"`
	OS       string     `json:"os"`
	Host     string     `json:"host"`
	Link     string     `json:"link"`
	Pin      string     `json:"pin"`
	Cert     string     `json:"fingerprint"`
	Config   settings   `json:"config"`
	Networks []network  `json:"networks"`
	Routes   routeList  `json:"routes"`
	Peer     string     `json:"peer"`
	PeerIP   string     `json:"peerIP"`
	Duration int        `json:"duration"`
	RTT      int        `json:"rtt"`
	Muted    bool       `json:"muted"`
	Disabled bool       `json:"disabled"`
	Testing  bool       `json:"testing"`
	Problem  string     `json:"problem"`
	Audio    meter      `json:"audio"`
	APK      bool       `json:"apk"`
	Remote   bool       `json:"remote"`
	Offline  bool       `json:"offline"`
	Awake    bool       `json:"awake"`
	WebLink  string     `json:"webLink,omitempty"`
	Cloud    cloudState `json:"cloud"`
}

func newHub(dir string, localOnly bool) (*hub, error) {
	if dir != "" {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, err
		}
	}
	h := &hub{configDir: dir, localOnly: localOnly, admin: randomString(32), factory: openSink,
		cfg: settings{Gain: 100, Delay: 40}, cloudDelay: 80, tries: map[string]int{}, assets: map[string]string{}}
	if dir != "" {
		h.fixedHost = savedCloudHost(dir)
		if raw, err := os.ReadFile(filepath.Join(dir, "preferences.json")); err == nil {
			var cfg preferences
			if json.Unmarshal(raw, &cfg) == nil && valid(cfg.settings) {
				h.cfg = cfg.settings
				if validDelay(cfg.CloudDelay) {
					h.cloudDelay = cfg.CloudDelay
				}
			}
		}
	}
	host, _ := os.Hostname()
	host = strings.TrimSuffix(host, ".local")
	h.hostname = cleanName(host)
	h.rotate()
	if err := h.rescan(); err != nil {
		return nil, err
	}
	return h, nil
}
func valid(cfg settings) bool {
	return cfg.Gain >= 0 && cfg.Gain <= 200 && validDelay(cfg.Delay)
}
func validDelay(ms int) bool {
	return slices.Contains([]int{20, 40, 60, 80, 120}, ms)
}
func (h *hub) currentDelay() int {
	if h.cloud != nil {
		return h.cloudDelay
	}
	return h.cfg.Delay
}
func (h *hub) persist() error {
	if h.configDir == "" {
		return nil
	}
	b, _ := json.MarshalIndent(preferences{settings: h.cfg, CloudDelay: h.cloudDelay}, "", "  ")
	return savePrivate(filepath.Join(h.configDir, "preferences.json"), b)
}
func (h *hub) rotate() {
	h.token = randomString(16)
	h.pin = randomPIN()
	h.cloudSecret = randomString(32)
	h.tries = map[string]int{}
	h.totalTries = 0
	h.limitReset = time.Now().Add(time.Minute)
}
func (h *hub) link() string {
	if c := h.cloud; c != nil {
		if c.phase != "ready" || h.disabled {
			return ""
		}
		return "https://" + c.host + "/#am1." + h.cloudSecret
	}
	return fmt.Sprintf("https://%s:%d/#%s.%s", h.cfg.Network, h.port, h.token, h.identity.pin)
}
func (h *hub) rescan() error {
	list := localNetworks(h.localOnly)
	devices := routes()
	if devices.Devices == nil {
		devices.Devices = []device{}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if !slices.Equal(h.nets, list) {
		id, err := makeIdentity(h.configDir, list)
		if err != nil {
			return err
		}
		h.identity = id
		h.nets = list
		if !h.hasNetwork() {
			h.browser = nil
			if h.cfg.Network != "" && h.cloud == nil {
				h.rotate()
				if h.live != nil {
					h.releaseLocked("网络已改变，请重新配对")
				}
			}
			// A lost VPN must not silently re-open the receiver on Wi-Fi.
			// Keep the selected private address until it returns or the user
			// explicitly chooses another interface.
			if h.cloud == nil && !overlay(net.ParseIP(h.cfg.Network)) {
				h.cfg.Network = list[0].IP
				if list[0].Remote {
					h.cfg.Delay = 80
				}
			}
		}
	}
	h.routes = devices
	if h.live != nil && !h.knownRoute(h.cfg.Device) {
		h.releaseLocked("虚拟输入设备已断开，请检查设备并重新配对")
		h.rotate()
	}
	if h.live == nil && !h.testing && !h.knownRoute(h.cfg.Device) {
		h.cfg.Device = ""
		for _, d := range devices.Devices {
			if d.Default || h.cfg.Device == "" {
				h.cfg.Device = d.ID
			}
		}
	}
	return nil
}
func (h *hub) knownRoute(id string) bool {
	return slices.ContainsFunc(h.routes.Devices, func(d device) bool { return d.ID == id && id != "" })
}
func cleanName(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
	if utf8.RuneCountInString(s) > 40 {
		s = string([]rune(s)[:40])
	}
	if s == "" {
		return "AirMic"
	}
	return s
}
func (h *hub) state() status {
	h.mu.Lock()
	defer h.mu.Unlock()
	st := status{Version: version, OS: runtime.GOOS, Host: h.hostname, Config: h.cfg, Cert: h.identity.fingerprint, Networks: h.nets, Routes: h.routes,
		Disabled: h.disabled, Muted: h.muted, Testing: h.testing, Problem: h.lastError, Link: h.link(), Pin: h.pin, APK: h.assets["android"] != "",
		Remote: overlay(net.ParseIP(h.cfg.Network)), Offline: !h.hasNetwork(), WebLink: h.webLink(), Awake: h.releaseAwake != nil}
	st.Cloud.Fixed = h.fixedHost
	if c := h.cloud; c != nil {
		st.Config.Delay = h.currentDelay()
		st.Cloud.Mode, st.Cloud.Host, st.Cloud.Phase, st.Cloud.Note = c.mode, c.host, c.phase, c.note
		st.Pin, st.WebLink, st.APK = "", "", false
		st.Remote, st.Offline = true, st.Link == ""
	}
	if s := h.live; s != nil {
		st.Peer = s.name
		st.PeerIP = s.sender
		st.Duration = int(time.Since(s.since).Seconds())
		st.Audio = s.player.info()
		st.RTT = s.rtt
	}
	return st
}

type hello struct {
	Type  string `json:"type"`
	Name  string `json:"name"`
	Token string `json:"token"`
	Pin   string `json:"pin"`
	Link  string `json:"link"`
	Time  int64  `json:"time"`
	RTT   int    `json:"rtt"`
}

func (h *hub) validLogin(ip string, req hello) error {
	if match(h.token, req.Token) {
		return nil
	}
	if req.Pin == "" {
		return errors.New("配对链接已失效，请重新扫码")
	}
	if time.Now().After(h.limitReset) {
		h.limitReset = time.Now().Add(time.Minute)
		h.tries = map[string]int{}
		h.totalTries = 0
	}
	if h.tries[ip] >= 5 || h.totalTries >= 30 {
		return errors.New("尝试次数过多，请稍后重试或重新扫码")
	}
	if !match(h.pin, req.Pin) {
		h.tries[ip]++
		h.totalTries++
		return errors.New("配对码有误，请核对接收端的六位数字")
	}
	return nil
}
func (h *hub) join(ip string, req hello, closer func()) (*session, error) {
	return h.joinVerified(ip, req, closer, nil, "")
}
func (h *hub) joinVerified(ip string, req hello, closer func(), tunnel *cloudTunnel, key string) (*session, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if req.Type != "hello" {
		return nil, errors.New("客户端版本不兼容")
	}
	// Re-check the listener and its exact pairing generation under the same
	// lock as session creation. A pending handshake cannot survive rotation.
	if h.cloud != tunnel || tunnel != nil && (tunnel.phase != "ready" || !match(h.cloudSecret, key)) {
		return nil, errors.New("配对链接已失效，请重新扫码")
	}
	if tunnel == nil {
		if err := h.validLogin(ip, req); err != nil {
			return nil, err
		}
	}
	if h.disabled {
		return nil, errors.New("这台电脑已暂停接收")
	}
	if tunnel == nil && !h.hasNetwork() {
		return nil, errors.New("请先恢复接收端的专用网络连接")
	}
	if h.testing {
		return nil, errors.New("电脑正在检查音频，请稍后再试")
	}
	if h.live != nil {
		return nil, errors.New("已有麦克风在使用，请先在电脑端断开")
	}
	if !h.knownRoute(h.cfg.Device) {
		return nil, errors.New("接收端没有可用的虚拟麦克风，请在电脑端检查设备")
	}
	output, err := h.factory(h.cfg.Device)
	if err != nil {
		h.lastError = err.Error()
		return nil, err
	}
	delay := h.currentDelay()
	// The compatibility transport batches two 20 ms packets per HTTPS
	// request. Keep two request intervals to absorb scheduling jitter.
	if closer == nil {
		delay = max(delay, 80)
	}
	player := makePlayout(h.cfg.Gain, delay, h.muted, tunnel != nil)
	if tunnel != nil {
		player.primeCloud(req.RTT)
	}
	if closer == nil {
		player.batch = 2 * samples
	}
	s := &session{name: cleanName(req.Name), id: randomString(24), sender: ip, since: time.Now(), player: player,
		closeConn: closer, lastRead: time.Now(), pending: map[int64][]byte{}}
	if tunnel != nil {
		s.rtt = req.RTT
	}
	h.live = s
	h.lastError = ""
	player.fail = func(err error) { h.leave(s, err.Error()) }
	go player.run(output)
	return s, nil
}

// All ownership transitions are serialized. A late read from a previous socket
// cannot stop or resume another device's stream.
func (h *hub) releaseLocked(reason string) {
	s := h.live
	if s == nil {
		return
	}
	h.lastError = reason
	h.live = nil
	if s.closeConn != nil {
		s.closeConn()
	}
	s.player.close()
}
func (h *hub) leave(s *session, reason string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if s == h.live {
		h.releaseLocked(reason)
	}
}
func (h *hub) watch(now time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if s := h.live; s != nil && now.Sub(s.lastRead) > 8*time.Second {
		h.releaseLocked("连接超时，请在发送端重新连接")
	}
}
func (h *hub) setConfig(cfg settings) error {
	return h.configure(cfg, false)
}
func (h *hub) configure(cfg settings, switchNetwork bool) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.testing {
		return errors.New("请等待检测结束")
	}
	if !valid(cfg) || (!h.knownRoute(cfg.Device) && cfg.Device != "") ||
		(cfg.Network != h.cfg.Network && !slices.ContainsFunc(h.nets, func(n network) bool { return n.IP == cfg.Network })) {
		return errors.New("设置无效，请刷新设备列表")
	}
	if h.live != nil && (switchNetwork || cfg.Delay != h.currentDelay() || cfg.Device != h.cfg.Device || cfg.Network != h.cfg.Network) {
		return errors.New("请先断开，再更换设备、网络或缓冲时长")
	}
	if switchNetwork && !slices.ContainsFunc(h.nets, func(n network) bool { return n.IP == cfg.Network }) {
		return errors.New("此网络已断开，请刷新后重试")
	}
	if h.cloud != nil && cfg.Network == h.cfg.Network {
		if !switchNetwork {
			h.cloudDelay = cfg.Delay
		}
		cfg.Delay = h.cfg.Delay
	}
	if cfg.Network != h.cfg.Network || switchNetwork && h.cloud != nil {
		h.stopCloudLocked()
		h.rotate()
		h.browser = nil
		h.lastError = ""
	}
	h.cfg = cfg
	if h.live != nil {
		h.live.player.configure(cfg.Gain, h.muted)
	}
	return h.persist()
}
func (h *hub) check() (float64, error) {
	h.mu.Lock()
	if h.testing || h.live != nil {
		h.mu.Unlock()
		return 0, errors.New("请在空闲时检测")
	}
	id := h.cfg.Device
	if !h.knownRoute(id) {
		h.mu.Unlock()
		return 0, errors.New("请选择虚拟输入设备")
	}
	h.testing = true
	h.mu.Unlock()
	amplitude, err := checkRoute(id)
	h.mu.Lock()
	h.testing = false
	h.mu.Unlock()
	return amplitude, err
}
func (h *hub) toggle(action string, value bool) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	switch action {
	case "cloud-stop":
		if h.live != nil {
			return errors.New("请先断开正在传音的麦克风")
		}
		if h.cloud != nil {
			h.stopCloudLocked()
			h.rotate()
			h.lastError = ""
		}
	case "rotate":
		if h.live != nil {
			return errors.New("更换配对码前请先断开")
		}
		h.rotate()
		h.lastError = ""
	case "disconnect":
		h.releaseLocked("")
		h.rotate()
	case "mute":
		h.muted = value
		if h.live != nil {
			h.live.player.configure(h.cfg.Gain, h.muted)
		}
	case "disable":
		if value && h.live != nil {
			h.releaseLocked("")
			h.rotate()
		}
		resume := h.disabled && !value
		h.disabled = value
		if c := h.cloud; c != nil {
			if value {
				h.stopCloudLocked()
				h.rotate()
				h.cloud = &cloudTunnel{mode: c.mode, host: c.host, phase: "paused"}
			} else if resume {
				return h.startCloudLocked(c.mode, c.host)
			}
		}
		if value {
			h.endAwake()
		}
	case "awake":
		if !value {
			h.endAwake()
			return nil
		}
		if h.disabled {
			return errors.New("请先恢复接收")
		}
		if h.releaseAwake == nil {
			stop, err := preventIdleSleep()
			if err != nil {
				return err
			}
			h.releaseAwake = stop
		}
	case "clear":
		h.lastError = ""
	default:
		return errors.New("无法识别的操作")
	}
	return nil
}

// This is only a live, user-enabled OS assertion. No power preference is
// modified and the OS also releases the assertion when the process exits.
func (h *hub) endAwake() {
	if h.releaseAwake != nil {
		h.releaseAwake()
		h.releaseAwake = nil
	}
}
