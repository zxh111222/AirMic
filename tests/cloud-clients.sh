#!/bin/bash
# Live, opt-in Cloudflare test with in-memory output. Run with the receiver closed.
set -euo pipefail
cd "$(dirname "$0")/.."
if [[ "${AIRMIC_LIVE_CLOUD:-}" != "1" ]] || [[ "$(uname -s)" != Darwin ]]; then
  echo '在配置好专用隧道的 Mac 上退出声桥后，设置 AIRMIC_LIVE_CLOUD=1 以启用公网测试。' >&2
  exit 1
fi
export PATH="$PWD/.build/tools/go/bin:$PATH"
export NODE_PATH="$PWD/.build/qa/node_modules"
export MACOSX_DEPLOYMENT_TARGET=13.0
unset AIRMIC_TEST_ROUTE
out="$PWD/.build/qa/clients"
mkdir -p "$out"
swiftc -swift-version 5 ios/AirMic/{Pairing,AirLink,PCMFramer}.swift tests/apple.swift -o "$out/apple-test"
lib="$PWD/.build/android-libs"; test -d "$lib" || lib="$PWD/.build/tools/android/lib"
javac -cp "$lib/*" -d "$out" android/app/src/main/java/app/airmic/mobile/{Pairing,CloudChannel,Speech16}.java tests/AndroidCloud.java
echo "PASS Swift and Java clients built"
export AIRMIC_JAVA_CLASSPATH="$out:$lib/*"
AIRMIC_LIVE_CLIENTS=1 go test -count=1 -race -v -run '^TestLiveCloudClients$' ./src
