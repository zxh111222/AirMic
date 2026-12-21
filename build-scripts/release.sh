#!/bin/bash
# Build the Android package first so the desktops can share the same APK.
set -euo pipefail
cd "$(dirname "$0")/.."
export PATH="$PWD/.build/tools/go/bin:$PATH"
go mod verify
go test -count=1 ./src
bash build-scripts/android.sh
bash build-scripts/ios.sh
bash build-scripts/windows.sh
bash build-scripts/macos.sh
cp docs/快速开始.txt release/
cp docs/快速开始.txt release/QuickStart-zh-CN.txt
(cd release && shasum -a 256 AirMic.apk AirMic-Windows-arm64.zip AirMic-Windows-x64.zip AirMic-iOS-Source.zip AirMic-macOS-universal.zip QuickStart-zh-CN.txt >SHA256SUMS && shasum -a 256 -c SHA256SUMS)
