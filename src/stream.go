package main

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

var upgrade = websocket.Upgrader{
	HandshakeTimeout: 5 * time.Second, ReadBufferSize: 4096, WriteBufferSize: 4096,
	CheckOrigin: func(r *http.Request) bool {
		origin := r.Header.Get("Origin")
		// Native WebSocket clients may omit Origin. Authentication is still mandatory.
		if origin == "" {
			return true
		}
		if r.TLS == nil {
			return origin == "http://"+r.Host
		}
		return origin == "https://"+r.Host
	},
}

type reply struct {
	Type    string `json:"type"`
	Error   string `json:"error,omitempty"`
	Host    string `json:"host,omitempty"`
	Session string `json:"session,omitempty"`
	Time    int64  `json:"time,omitempty"`
	Muted   bool   `json:"muted"`
}

type wire interface {
	ReadMessage() (int, []byte, error)
	WriteMessage(int, []byte) error
	SetReadDeadline(time.Time) error
	SetWriteDeadline(time.Time) error
}

func sendJSON(c wire, obj any) error {
	c.SetWriteDeadline(time.Now().Add(2 * time.Second))
	b, err := json.Marshal(obj)
	if err != nil {
		return err
	}
	return c.WriteMessage(websocket.TextMessage, b)
}
func wsError(c wire, err error) { sendJSON(c, reply{Type: "error", Error: err.Error()}) }
func finishSocket(c *websocket.Conn) {
	_ = c.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(50*time.Millisecond))
	c.Close()
}
func clientIP(r *http.Request) string { ip, _, _ := net.SplitHostPort(r.RemoteAddr); return ip }
func (h *hub) stream(w http.ResponseWriter, r *http.Request) {
	c, err := upgrade.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer finishSocket(c)
	c.SetReadLimit(4096)
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	var req hello
	if c.ReadJSON(&req) != nil {
		return
	}
	s, err := h.join(clientIP(r), req, func() { finishSocket(c) })
	if err != nil {
		wsError(c, err)
		return
	}
	h.receiveStream(c, s)
}
func (h *hub) receiveStream(c wire, s *session) {
	defer h.leave(s, "")
	var speech speechDecoder
	if sendJSON(c, reply{Type: "ready", Host: h.hostname, Muted: s.player.info().Muted}) != nil {
		return
	}
	for {
		c.SetReadDeadline(time.Now().Add(9 * time.Second))
		kind, data, err := c.ReadMessage()
		if err != nil {
			return
		}
		h.mu.Lock()
		if s != h.live {
			h.mu.Unlock()
			return
		}
		s.lastRead = time.Now()
		h.mu.Unlock()
		if kind == speechFrame {
			if _, ok := c.(*sealedWire); !ok {
				return
			}
			data, err = speech.expand(data)
			if err != nil {
				return
			}
			kind = websocket.BinaryMessage
		}
		switch kind {
		case websocket.BinaryMessage:
			if err = s.player.push(data); err != nil {
				wsError(c, err)
				return
			}
		case websocket.TextMessage:
			req := hello{}
			if json.Unmarshal(data, &req) != nil {
				return
			}
			switch req.Type {
			case "pause":
				speech = speechDecoder{}
				s.player.pause(true)
			case "resume":
				s.player.pause(false)
			case "ping":
				h.mu.Lock()
				if req.RTT > 0 && req.RTT <= 60000 {
					s.rtt = req.RTT
				}
				h.mu.Unlock()
				if sendJSON(c, reply{Type: "pong", Time: req.Time, Muted: s.player.info().Muted}) != nil {
					return
				}
			case "stop":
				s.player.finish()
				return
			default:
				return
			}
		default:
			return
		}
	}
}

// Flush complete consecutive requests in order, under the hub lock. In the
// final drain only, skip missing requests once their grace period expires.
func (s *session) flushChunks(final bool) {
	for {
		b := s.pending[s.next]
		if b == nil && (!final || s.next >= s.endSeq) {
			break
		}
		for len(b) > 0 {
			s.player.push(b[:packetBytes])
			b = b[packetBytes:]
		}
		delete(s.pending, s.next)
		s.next++
	}
	if s.endReady != nil && s.next >= s.endSeq {
		close(s.endReady)
		s.endReady = nil
	}
}

// When a mobile browser will load local HTTPS but refuses WSS, use ordered
// HTTPS chunks. Each request carries the ephemeral session secret and an index.
func (h *hub) chunks(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "https://"+r.Host {
		respondError(w, 403, "来源无效")
		return
	}
	if r.URL.Path == "/audio/open" {
		var req hello
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&req) != nil {
			respondError(w, 400, "连接请求无效")
			return
		}
		s, err := h.join(ip, req, nil)
		if err != nil {
			respondError(w, 409, err.Error())
			return
		}
		respond(w, reply{Type: "ready", Session: s.id, Host: h.hostname, Muted: s.player.info().Muted})
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, packetBytes*6))
	if err != nil {
		respondError(w, 400, "请求过大")
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.live
	if s == nil || s.closeConn != nil || s.sender != ip || !match("Bearer "+s.id, r.Header.Get("Authorization")) {
		respondError(w, 401, "会话已结束，请重新连接")
		return
	}
	s.lastRead = time.Now()
	switch r.URL.Path {
	case "/audio/pcm":
		seq, err := strconv.ParseInt(r.Header.Get("X-Sequence"), 10, 64)
		if err != nil || seq < 0 || seq > s.next+24 || len(data) == 0 || len(data)%packetBytes != 0 {
			respondError(w, 400, "音频分块无效")
			return
		}
		if seq >= s.next && (s.endSeq == 0 || seq < s.endSeq) {
			s.pending[seq] = data
			if seq >= s.next+4 && s.endReady == nil {
				// A lost request must not block real-time playout indefinitely.
				for s.next < seq && s.pending[s.next] == nil {
					s.next++
				}
			}
			s.flushChunks(false)
		}
	case "/audio/ping":
		if ms, e := strconv.Atoi(r.Header.Get("X-Rtt")); e == nil && ms >= 0 && ms <= 60000 {
			s.rtt = ms
		}
	case "/audio/pause", "/audio/resume":
		s.player.pause(r.URL.Path == "/audio/pause")
		if after, e := strconv.ParseInt(r.Header.Get("X-Sequence"), 10, 64); e == nil && after >= s.next && after <= s.next+24 {
			clear(s.pending)
			s.next = after
		}
	case "/audio/stop":
		// HTTPS requests may travel on different connections. An explicit
		// stop carries the next unsent sequence number and can overtake
		// the last few PCM requests. Let them finish, but never hold up a
		// receiver-side disconnect or wait indefinitely for a lost packet.
		if s.endSeq != 0 {
			respond(w, reply{Type: "pong", Muted: h.muted})
			return
		}
		after, err := strconv.ParseInt(r.Header.Get("X-Sequence"), 10, 64)
		if err == nil && after > s.next && after <= s.next+7 {
			ready := make(chan struct{})
			s.endSeq, s.endReady = after, ready
			h.mu.Unlock()
			select {
			case <-ready:
			case <-s.player.stop:
			case <-time.After(200 * time.Millisecond):
			}
			h.mu.Lock()
			if s != h.live {
				respondError(w, 401, "会话已结束，请重新连接")
				return
			}
			s.flushChunks(true)
		}
		h.mu.Unlock()
		s.player.finish()
		h.mu.Lock()
		if s == h.live {
			h.releaseLocked("")
		}
	default:
		respondError(w, 404, "操作无效")
		return
	}
	respond(w, reply{Type: "pong", Muted: h.muted})
}

// A local, authenticated relay lets the desktop sender use its own browser
// microphone APIs while Go verifies the receiving computer's certificate.
func (h *hub) relay(w http.ResponseWriter, r *http.Request) {
	client, err := upgrade.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer finishSocket(client)
	client.SetReadLimit(4096)
	client.SetReadDeadline(time.Now().Add(5 * time.Second))
	var req hello
	if client.ReadJSON(&req) != nil || !match(h.admin, req.Token) {
		return
	}
	target, err := parseLink(req.Link)
	if err != nil {
		wsError(client, err)
		return
	}
	h.mu.Lock()
	same := strings.EqualFold(req.Link, h.link()) || match(target.token, h.token) || match(target.token, h.cloudSecret)
	h.mu.Unlock()
	if same {
		wsError(client, errors.New("请粘贴另一台电脑的配对链接"))
		return
	}
	dialer := websocket.Dialer{HandshakeTimeout: 5 * time.Second, TLSClientConfig: target.tlsConfig()}
	path := "/audio"
	var headers http.Header
	if target.cloud {
		path = "/bridge"
		dialer.NetDialContext = publicDial
		headers = http.Header{"User-Agent": {"AirMic/" + version}}
	}
	remote, resp, err := dialer.Dial("wss://"+target.address+path, headers)
	if resp != nil && resp.Body != nil {
		resp.Body.Close()
	}
	if err != nil {
		wsError(client, errors.New("未能验证接收端，请检查网络并重新复制链接"))
		return
	}
	defer finishSocket(remote)
	remote.SetReadLimit(4096)
	var upstream wire = remote
	if target.cloud {
		upstream, err = startSealedClient(remote, target.address, target.token, req.Name)
		if err != nil {
			wsError(client, badPair)
			return
		}
	} else if sendJSON(remote, hello{Type: "hello", Token: target.token, Name: cleanName(req.Name)}) != nil {
		return
	}
	done := make(chan struct{}, 2)
	pump := func(src, dst wire) {
		defer func() { done <- struct{}{} }()
		for {
			src.SetReadDeadline(time.Now().Add(12 * time.Second))
			kind, msg, err := src.ReadMessage()
			if err != nil {
				return
			}
			dst.SetWriteDeadline(time.Now().Add(3 * time.Second))
			if dst.WriteMessage(kind, msg) != nil {
				return
			}
		}
	}
	go pump(client, upstream)
	go pump(upstream, client)
	<-done
}
