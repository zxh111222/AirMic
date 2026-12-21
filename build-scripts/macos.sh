#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
export MACOSX_DEPLOYMENT_TARGET=13.0
export PATH="$PWD/.build/tools/go/bin:$PATH"
export COPYFILE_DISABLE=1
OUT="$PWD/release"
WORK="$PWD/.build/mac"
if [ "${AIRMIC_PREVIEW_BUILD:-0}" = 1 ]; then
    OUT="$PWD/.build/preview"
    export CGO_CFLAGS="-O2 -DAIRMIC_UI_TEST=1"
fi
mkdir -p "$WORK" "$OUT"
APP="$WORK/声桥 AirMic.app"
rm -rf "$APP"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
plutil -lint macos/Info.plist
cp macos/Info.plist "$APP/Contents/"
swift build-scripts/icon.swift design/airmic.png "$WORK/AirMic.iconset"
iconutil -c icns -o "$APP/Contents/Resources/AirMic.icns" "$WORK/AirMic.iconset"
if [ -f release/AirMic.apk ]; then cp release/AirMic.apk "$APP/Contents/Resources/"; fi
cp -R docs/licenses "$APP/Contents/Resources/"
cp LICENSE "$APP/Contents/Resources/licenses/GPL-3.0.txt"
for arch in arm64 amd64; do
    machine="$arch"
    if [ "$arch" = amd64 ]; then machine=x86_64; fi
    env GOOS=darwin GOARCH="$arch" CGO_ENABLED=1 CC="clang -arch $machine" CXX="clang++ -arch $machine" \
        go build -buildvcs=false -trimpath -ldflags='-s -w' -o "$WORK/AirMic-$arch" ./src
done
BIN="$APP/Contents/MacOS/AirMic"
lipo -create "$WORK/AirMic-arm64" "$WORK/AirMic-amd64" -output "$BIN"
lipo -info "$BIN"
chmod 755 "$BIN"
codesign --sign "${AIRMIC_SIGN_ID:--}" --force --timestamp=none "$APP"
codesign --verify --deep --strict --verbose=2 "$APP"
"$BIN" --devices
target="$OUT/声桥 AirMic.app"
rm -rf "$target"
mv "$APP" "$target"
if [ "${AIRMIC_PREVIEW_BUILD:-0}" != 1 ]; then
  ditto -ck --norsrc --keepParent "$target" "$OUT/AirMic-macOS-universal.zip"
fi
echo "$target"
