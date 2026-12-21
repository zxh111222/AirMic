package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// Optional, explicit download outside the app bundle. Trust only the exact
// upstream release bytes. Updating the pinned release also requires reviewing
// the asset digests and testing all three desktop targets.
const connectorVersion = "2026.12.2"
const maxConnectorBytes = 90 << 20

var connectorAssets = map[string]struct{ file, digest string }{
	"darwin/arm64":  {"cloudflared-darwin-arm64.tgz", "9a01239dc2fbdb1af4b7ea7230db612069ae2e6a2ca4466ee70e18b04b7156e3"},
	"darwin/amd64":  {"cloudflared-darwin-amd64.tgz", "f64432dc7b116f78f70853900cc2bb2fd8bc2d9b38acd704b23dcdce2cacfa97"},
	"windows/amd64": {"cloudflared-windows-amd64.exe", "6957105acaf646bd45a85f651057bde93738a7124dc41d6324f8abfe530a7264"},
}

func installConnector(ctx context.Context, dir string) (string, error) {
	errFetch := errors.New("无法下载连接器，请从 Cloudflare 官网安装 cloudflared 后重试。")
	errCheck := errors.New("连接器校验失败，已取消安装。请使用官网提供的 cloudflared。")
	target := runtime.GOOS + "/" + runtime.GOARCH
	if target == "windows/arm64" {
		target = "windows/amd64"
	} // Windows 11 x64 emulation
	asset, ok := connectorAssets[target]
	if !ok || dir == "" {
		return "", errFetch
	}
	dest := cloudDir(dir)
	if os.MkdirAll(dest, 0700) != nil {
		return "", errFetch
	}
	file, err := os.CreateTemp(dest, ".download-*")
	if err != nil {
		return "", errFetch
	}
	defer os.Remove(file.Name())
	defer file.Close()
	client := &http.Client{Timeout: 2 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || len(via) > 4 {
			return errFetch
		}
		return nil
	}}
	req, err := http.NewRequestWithContext(ctx, "GET", "https://github.com/cloudflare/cloudflared/releases/download/"+connectorVersion+"/"+asset.file, nil)
	if err != nil {
		return "", errFetch
	}
	req.Header.Set("User-Agent", "AirMic/"+version)
	resp, err := client.Do(req)
	if err != nil {
		return "", errFetch
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", errFetch
	}
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(file, sum), io.LimitReader(resp.Body, maxConnectorBytes+1))
	if err != nil || n > maxConnectorBytes || hex.EncodeToString(sum.Sum(nil)) != asset.digest {
		return "", errCheck
	}
	if _, err = file.Seek(0, 0); err != nil {
		return "", errCheck
	}
	name := "cloudflared.exe"
	var src io.Reader = file
	if runtime.GOOS == "darwin" {
		name = "cloudflared"
		z, err := gzip.NewReader(file)
		if err != nil {
			return "", errCheck
		}
		defer z.Close()
		reader := tar.NewReader(z)
		header, err := reader.Next()
		if err != nil || header.Name != name || header.Typeflag != tar.TypeReg || header.Size > maxConnectorBytes {
			return "", errCheck
		}
		src = reader
	}
	out, err := os.CreateTemp(dest, ".connector-*")
	if err != nil {
		return "", errFetch
	}
	defer os.Remove(out.Name())
	defer out.Close()
	path := filepath.Join(dest, name)
	if _, err = io.Copy(out, src); err != nil || out.Chmod(0700) != nil || out.Close() != nil || ctx.Err() != nil {
		return "", errFetch
	}
	// Do not replace an existing user-managed binary.
	if _, err = os.Lstat(path); !os.IsNotExist(err) || os.Rename(out.Name(), path) != nil {
		return "", errFetch
	}
	return path, nil
}
