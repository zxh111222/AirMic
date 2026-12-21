package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/gorilla/websocket"
)

// Cloudflare terminates TLS at its edge. Carry an additional authenticated
// channel for every control and PCM message. The 32-byte shared secret lives
// in the link fragment; it is never put in an HTTP request or a WS payload.
// See docs/Cloudflare.md for framing, trust boundaries and versioning.
type sealedWire struct {
	*websocket.Conn
	aead        cipher.AEAD
	read, write frameCounter
}

type frameCounter struct {
	side  uint32
	index uint64
}

func (n *frameCounter) take() ([]byte, error) {
	// Stop long before exhaustion. At 50 frames/s, even a single direction's
	// budget is more than a year of continuous voice.
	if n.index >= 1<<31 {
		return nil, badPair
	}
	var iv [12]byte
	binary.BigEndian.PutUint32(iv[:4], n.side)
	binary.BigEndian.PutUint64(iv[4:], n.index)
	n.index++
	return iv[:], nil
}

var badPair = errors.New("未能验证配对链接，请重新扫描接收端二维码")

func newSealedWire(c *websocket.Conn, host, secret string, challenge, client []byte, sender bool) (*sealedWire, error) {
	raw, err := base64.RawURLEncoding.Strict().DecodeString(secret)
	if err != nil || len(raw) != 32 || len(challenge) != 16 || len(client) != 16 {
		return nil, badPair
	}
	var salt [32]byte
	copy(salt[:16], challenge)
	copy(salt[16:], client)
	key, err := hkdf.Key(sha256.New, raw, salt[:], "AirMic Tunnel v1/"+host, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	w := &sealedWire{Conn: c, aead: aead, read: frameCounter{side: 1}, write: frameCounter{side: 2}}
	if sender {
		w.read, w.write = w.write, w.read
	}
	return w, nil
}
func (w *sealedWire) seal(prefix []byte, kind int, body []byte) ([]byte, error) {
	if kind != websocket.TextMessage && kind != websocket.BinaryMessage {
		return nil, badPair
	}
	iv, err := w.write.take()
	if err != nil {
		return nil, err
	}
	msg := make([]byte, len(body)+1)
	msg[0] = byte(kind)
	if w.write.side == 1 && kind == websocket.BinaryMessage && len(body) == speechBytes {
		msg[0] = speechFrame
	}
	copy(msg[1:], body)
	return w.aead.Seal(prefix, iv, msg, nil), nil
}
func (w *sealedWire) open(msg []byte) (int, []byte, error) {
	iv, err := w.read.take()
	if err != nil {
		return 0, nil, err
	}
	body, err := w.aead.Open(nil, iv, msg, nil)
	if err != nil || len(body) == 0 || (body[0] != 1 && body[0] != 2 && !(body[0] == speechFrame && w.read.side == 1)) {
		return 0, nil, badPair
	}
	return int(body[0]), body[1:], nil
}
func (w *sealedWire) ReadMessage() (int, []byte, error) {
	typ, msg, err := w.Conn.ReadMessage()
	if err != nil {
		return 0, nil, err
	}
	if typ != websocket.BinaryMessage {
		return 0, nil, badPair
	}
	return w.open(msg)
}
func (w *sealedWire) WriteMessage(kind int, body []byte) error {
	msg, err := w.seal(nil, kind, body)
	if err != nil {
		return err
	}
	return w.Conn.WriteMessage(websocket.BinaryMessage, msg)
}

func startSealedClient(conn *websocket.Conn, host, secret, name string) (*sealedWire, error) {
	conn.SetReadDeadline(time.Now().Add(7 * time.Second))
	kind, challenge, err := conn.ReadMessage()
	if err != nil || kind != websocket.BinaryMessage || len(challenge) != 16 {
		return nil, badPair
	}
	client := make([]byte, 16)
	rand.Read(client)
	w, err := newSealedWire(conn, host, secret, challenge, client, true)
	if err != nil {
		return nil, err
	}
	greeting, _ := json.Marshal(hello{Type: "hello", Name: cleanName(name)})
	payload, err := w.seal(client, websocket.TextMessage, greeting)
	if err != nil {
		return nil, err
	}
	conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
	if err := conn.WriteMessage(websocket.BinaryMessage, payload); err != nil {
		return nil, err
	}
	return w, nil
}

func (h *hub) sealedStream(w http.ResponseWriter, r *http.Request, t *cloudTunnel, host, key string) {
	select {
	case t.slots <- struct{}{}:
		defer func() { <-t.slots }()
	default:
		http.Error(w, "busy", http.StatusTooManyRequests)
		return
	}
	up := upgrade
	up.CheckOrigin = func(r *http.Request) bool { return sameCloudOrigin(r, host) }
	c, err := up.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer finishSocket(c)
	c.SetReadLimit(4096)
	challenge := make([]byte, 16)
	rand.Read(challenge)
	started := time.Now()
	c.SetWriteDeadline(time.Now().Add(3 * time.Second))
	if c.WriteMessage(websocket.BinaryMessage, challenge) != nil {
		return
	}
	c.SetReadDeadline(time.Now().Add(6 * time.Second))
	kind, first, err := c.ReadMessage()
	if err != nil || kind != websocket.BinaryMessage || len(first) < 16+17 {
		return
	}
	secure, err := newSealedWire(c, host, key, challenge, first[:16], false)
	if err != nil {
		return
	}
	kind, b, err := secure.open(first[16:])
	var req hello
	if err != nil || kind != websocket.TextMessage || json.Unmarshal(b, &req) != nil || req.Type != "hello" {
		return
	}
	req.RTT = int(time.Since(started).Milliseconds())
	s, err := h.joinVerified("Cloudflare Tunnel", req, func() { finishSocket(c) }, t, key)
	if err != nil {
		wsError(secure, err)
		return
	}
	h.receiveStream(secure, s)
}
