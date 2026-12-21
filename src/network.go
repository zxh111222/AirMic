package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/url"
	"os"
	"path/filepath"

	"sort"
	"strconv"
	"strings"
	"time"
)

type network struct {
	IP     string `json:"ip"`
	Name   string `json:"name"`
	Remote bool   `json:"remote"`
}
type identity struct {
	cert        tls.Certificate
	fingerprint string
	pin         string
}

// Tailscale allocates addresses from RFC 6598. Never treat a carrier
// address by itself as proof of membership; the destination must also be
// a local tunnel interface, and TLS plus pairing are always required.
func overlay(ip net.IP) bool {
	a := ip.To4()
	if a == nil || a[0] != 100 || a[1] < 64 || a[1] > 127 {
		return false
	}
	return !(a[1] == 100 && (a[2] == 0 || a[2] == 100)) && !(a[1] == 115 && (a[2] == 92 || a[2] == 93))
}
func tunnelName(name string) bool {
	s := strings.ToLower(name)
	return strings.Contains(s, "tailscale") || strings.HasPrefix(s, "utun") || strings.HasPrefix(s, "tun") || strings.Contains(s, "wireguard")
}
func private(ip net.IP) bool {
	return ip != nil && ip.To4() != nil && (ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || overlay(ip))
}
func localNetworks(localOnly bool) []network {
	var list []network
	if !localOnly {
		ifaces, _ := net.Interfaces()
		for _, iface := range ifaces {
			if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
				continue
			}
			addrs, _ := iface.Addrs()
			for _, addr := range addrs {
				ip, _, err := net.ParseCIDR(addr.String())
				if err != nil || !private(ip) || ip.IsLoopback() {
					continue
				}
				remote := overlay(ip)
				if remote && !tunnelName(iface.Name) {
					continue
				}
				list = append(list, network{ip.String(), iface.Name, remote})
			}
		}
	}
	// Prefer ordinary home networks over tunnels, link-local and VM adapters.
	rank := func(n network) int {
		v := 0
		if n.Remote {
			v += 12
		}
		name := strings.ToLower(n.Name)
		for _, skip := range []string{"tun", "vmnet", "vethernet", "tailscale", "virtualbox", "bridge", "vpn", "hyper-v"} {
			if strings.Contains(name, skip) {
				v += 10
				break
			}
		}
		if strings.HasPrefix(n.IP, "169.254.") {
			v += 20
		}
		if strings.HasPrefix(n.IP, "192.168.") {
			v--
		}
		return v
	}
	sort.SliceStable(list, func(i, j int) bool { return rank(list[i]) < rank(list[j]) })
	if len(list) == 0 {
		return []network{{"127.0.0.1", "本机", false}}
	}
	return list
}
func randomString(size int) string {
	bytes := make([]byte, size)
	rand.Read(bytes)
	return base64.RawURLEncoding.EncodeToString(bytes)
}
func randomPIN() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%06d", n.Int64())
}
func match(a, b string) bool {
	return len(a) > 0 && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
func savePrivate(path string, bytes []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".airmic-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(bytes); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// A per-installation TLS leaf, never a CA. No certificate or key is added to
// the operating system's trust store. The native apps pin its exact DER hash.
func makeIdentity(directory string, nets []network) (identity, error) {
	var keypair tls.Certificate
	var err error
	path := filepath.Join(directory, "local-identity.pem")
	if directory != "" {
		if data, e := os.ReadFile(path); e == nil {
			keypair, err = tls.X509KeyPair(data, data)
			if err == nil {
				leaf, err := x509.ParseCertificate(keypair.Certificate[0])
				if err != nil || leaf.IsCA || time.Now().Add(48*time.Hour).After(leaf.NotAfter) || time.Now().Before(leaf.NotBefore) {
					keypair = tls.Certificate{}
				} else {
					for _, n := range nets {
						if leaf.VerifyHostname(n.IP) != nil {
							keypair = tls.Certificate{}
							break
						}
					}
				}
			}
		}
	}
	if len(keypair.Certificate) == 0 {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return identity{}, err
		}
		serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
		if err != nil {
			return identity{}, err
		}
		template := x509.Certificate{
			Subject:   pkix.Name{CommonName: "AirMic Local Audio"},
			NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(0, 3, 0),
			SerialNumber: serial, BasicConstraintsValid: true, IsCA: false,
			KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
			IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}, DNSNames: []string{"localhost"},
		}
		for _, n := range nets {
			if n.IP != "127.0.0.1" {
				template.IPAddresses = append(template.IPAddresses, net.ParseIP(n.IP))
			}
		}
		crt, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
		if err != nil {
			return identity{}, err
		}
		pk, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			return identity{}, err
		}
		data := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: crt})
		data = append(data, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pk})...)
		keypair, err = tls.X509KeyPair(data, data)
		if err != nil {
			return identity{}, err
		}
		if directory != "" {
			if err = savePrivate(path, data); err != nil {
				return identity{}, fmt.Errorf("本机证书无法保存: %w", err)
			}
		}
	}
	digest := sha256.Sum256(keypair.Certificate[0])
	return identity{keypair, strings.ToUpper(hex.EncodeToString(digest[:])), base64.RawURLEncoding.EncodeToString(digest[:])}, nil
}
func validPath(selected string, remote, local net.IP, host string, port int) bool {
	if !private(remote) || local == nil {
		return false
	}
	if host != net.JoinHostPort(local.String(), strconv.Itoa(port)) {
		return false
	}
	if local.IsLoopback() {
		return remote.IsLoopback()
	}
	if local.String() != selected {
		return false
	}
	return remote.IsLoopback() || overlay(remote) == overlay(local)
}

type destination struct {
	address string
	token   string
	pin     string
	cloud   bool
}

func parseLink(link string) (destination, error) {
	invalid := errors.New("请粘贴接收端复制的完整配对链接")
	u, e := url.Parse(strings.TrimSpace(link))
	if e != nil || u.Scheme != "https" || u.User != nil || u.ForceQuery || u.RawQuery != "" || u.Path != "/" || u.RawPath != "" || u.RawFragment != "" {
		return destination{}, invalid
	}
	if secret, ok := strings.CutPrefix(u.Fragment, "am1."); ok {
		key, err := base64.RawURLEncoding.Strict().DecodeString(secret)
		host := strings.ToLower(u.Host)
		if !cloudHostname(host) || err != nil || len(key) != 32 || len(secret) != 43 {
			return destination{}, invalid
		}
		return destination{address: host, token: secret, cloud: true}, nil
	}
	if !private(net.ParseIP(u.Hostname())) {
		return destination{}, invalid
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port < 1024 || port > 65535 {
		return destination{}, invalid
	}
	parts := strings.Split(u.Fragment, ".")
	if len(parts) != 2 {
		return destination{}, invalid
	}
	tok, e1 := base64.RawURLEncoding.DecodeString(parts[0])
	sum, e2 := base64.RawURLEncoding.DecodeString(parts[1])
	if e1 != nil || e2 != nil || len(tok) != 16 || len(sum) != 32 {
		return destination{}, invalid
	}
	return destination{address: u.Host, token: parts[0], pin: parts[1]}, nil
}
func (d destination) tlsConfig() *tls.Config {
	if d.cloud {
		return &tls.Config{MinVersion: tls.VersionTLS12, ServerName: d.address}
	}
	host, _, _ := net.SplitHostPort(d.address)
	return &tls.Config{MinVersion: tls.VersionTLS12,
		// Local leafs are self-signed. Replace the public CA check with an
		// out-of-band exact certificate pin AND verify SAN, usage and validity.
		InsecureSkipVerify: true,
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return errors.New("接收端没有证书")
			}
			leaf := cs.PeerCertificates[0]
			digest := sha256.Sum256(leaf.Raw)
			if !match(d.pin, base64.RawURLEncoding.EncodeToString(digest[:])) || leaf.IsCA {
				return errors.New("接收端指纹不符")
			}
			roots := x509.NewCertPool()
			roots.AddCert(leaf)
			_, err := leaf.Verify(x509.VerifyOptions{DNSName: host, Roots: roots})
			return err
		},
	}
}
