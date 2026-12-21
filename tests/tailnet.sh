#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
export PATH="$PWD/.build/tools/go/bin:$PATH"
export MACOSX_DEPLOYMENT_TARGET=13.0
export TS_NO_LOGS_NO_SUPPORT=true
export TS_DEBUG_ALWAYS_USE_DERP=true
export TS_DEBUG_DISABLE_PORTMAPPER=1
# The Tailscale test stack and indirect dependencies never enter production.
# All control, STUN and relay endpoints live on loopback in the test process.
DEST="$PWD/.build/tailnet-check"
rm -rf "$DEST"
mkdir -p "$DEST/src"
cp src/*.{go,h,m} "$DEST/src/"
cp -R src/web "$DEST/src/"
cp tests/tailnet_test.go.in "$DEST/src/tailnet_test.go"
cp tests/tailnet/go.{mod,sum} "$DEST/"
cd "$DEST"
go test -mod=readonly -count=1 -timeout 380s -run '^TestTailnetRelay$' -v ./src
