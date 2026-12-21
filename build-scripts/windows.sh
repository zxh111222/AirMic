#!/bin/bash
# Cross-compile the portable Windows distributions from the project root.
set -euo pipefail
cd "$(dirname "$0")/.."
export PATH="$PWD/.build/tools/go/bin:$PWD/.build/tools:$PATH"
export COPYFILE_DISABLE=1
mkdir -p .build/windows release
if ! command -v go-winres >/dev/null; then
    GOBIN="$PWD/.build/tools" go install github.com/tc-hib/go-winres@v0.3.3
fi
go mod download
WEBVIEW="$(go list -m -f '{{.Dir}}' github.com/jchv/go-webview2)"
# Patch only our disposable build copy. The pinned upstream version passes
# the enum value to GetPermissionKind instead of the COM out parameter.
# Also leave clipboard-read permission to the browser's normal policy.
LOCAL=".build/windows/webview"
rm -rf "$LOCAL"
cp -R "$WEBVIEW" "$LOCAL"
chmod -R u+w "$LOCAL"
grep -q 'uintptr(kind),' "$LOCAL/pkg/edge/chromium.go"
sed -e 's/uintptr(kind),/uintptr(unsafe.Pointer(\&kind)),/' "$LOCAL/pkg/edge/chromium.go" >"$LOCAL/tmp.go"
mv "$LOCAL/tmp.go" "$LOCAL/pkg/edge/chromium.go"
sed -e '/chromium.SetPermission(edge.CoreWebView2PermissionKindClipboardRead/d' "$LOCAL/webview.go" >"$LOCAL/tmp.go"
mv "$LOCAL/tmp.go" "$LOCAL/webview.go"
grep -q 'unsafe.Pointer(&kind)' "$LOCAL/pkg/edge/chromium.go"
cp go.mod .build/windows.mod
cp go.sum .build/windows.sum
go mod edit -modfile=.build/windows.mod -replace="github.com/jchv/go-webview2=./$LOCAL"
ICON=src/web/icon-512.png
if [ "$(uname -s)" = "Darwin" ];then
    swift build-scripts/icon.swift design/airmic.png .build/windows/app.iconset
    ICON=.build/windows/app.iconset/icon_128x128@2x.png
fi
trap 'rm -f src/rsrc_windows_amd64.syso src/rsrc_windows_arm64.syso' EXIT
go-winres simply --arch amd64,arm64 --manifest gui --icon "$ICON" --out src/rsrc \
  --product-version 1.0.0 --file-version 1.0.0 --product-name "声桥 AirMic" \
  --file-description "声桥 · 无线麦克风" --original-filename AirMic.exe
for arch in amd64 arm64; do
    label=x64; if [ "$arch" = arm64 ];then label=arm64;fi
    PACKAGE="AirMic-Windows-$label"
    DIR=".build/windows/$PACKAGE"
    rm -rf "$DIR"
    mkdir -p "$DIR"
    env GOOS=windows GOARCH="$arch" CGO_ENABLED=0 go vet -modfile=.build/windows.mod ./src
    env GOOS=windows GOARCH="$arch" CGO_ENABLED=0 go build -modfile=.build/windows.mod \
        -buildvcs=false -trimpath -ldflags='-s -w -H windowsgui' -o "$DIR/AirMic.exe" ./src
    cp "$LOCAL/webviewloader/sdk/$label/WebView2Loader.dll" "$DIR/"
    cp -R docs/licenses "$DIR/"
    cp LICENSE "$DIR/licenses/GPL-3.0.txt"
    if [ -f docs/Windows.txt ];then cp docs/Windows.txt "$DIR/ReadMe.txt";fi
    if [ -f release/AirMic.apk ];then cp release/AirMic.apk "$DIR/";fi
    file "$DIR/AirMic.exe" "$DIR/WebView2Loader.dll"
    rm -f "release/$PACKAGE.zip"
    (cd .build/windows && zip -q -r "../../release/$PACKAGE.zip" "$PACKAGE" -x '*.DS_Store' '*._*')
    unzip -tq "release/$PACKAGE.zip"
done
