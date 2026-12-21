#!/bin/bash
# Optional isolated developer tools on Apple Silicon. Does not install a
# driver, add a CA, alter the login shell, or write to /Applications.
set -euo pipefail
cd "$(dirname "$0")/.."
[ "$(uname -s)" = "Darwin" ] && [ "$(uname -m)" = "arm64" ] || {
    echo "这个辅助脚本只适用于 Apple 芯片的 Mac。其他环境可自行配置 Go 和 Android SDK。" >&2
    exit 1
}
TOOLS="$PWD/.build/tools"
mkdir -p "$TOOLS"
fetch() {
    local url="$1" name="$2" sha="$3"
    if [ ! -s "$TOOLS/$name" ];then
        curl --fail --silent --show-error --location --retry 3 "$url" -o "$TOOLS/$name.part"
        mv "$TOOLS/$name.part" "$TOOLS/$name"
    fi
    printf '%s  %s\n' "$sha" "$TOOLS/$name" | shasum -a 256 -c -
}
if [ ! -x "$TOOLS/go/bin/go" ] && ! command -v go >/dev/null;then
    fetch "https://go.dev/dl/go1.27.5.darwin-arm64.tar.gz" go.tar.gz fc3e42ad253316ca380b8c79650e5949a2070035240bcba14020400eef19d2b0
    tar -xzf "$TOOLS/go.tar.gz" -C "$TOOLS"
fi
export PATH="$TOOLS/go/bin:$PATH"
go version
go mod download
go mod verify
if [ "${1:-}" = "--android" ] && [ -z "${ANDROID_HOME:-}" ];then
    SDK="$TOOLS/android"
    mkdir -p "$SDK"
    if [ ! -f "$SDK/android-36/android.jar" ];then
        fetch https://dl.google.com/android/repository/platform-36_r02.zip platform-36_r02.zip 37607369a28c5b640b3a7998868d45898ebcb777565a0e85f9acf36f29631d2e
        unzip -nq "$TOOLS/platform-36_r02.zip" -d "$SDK"
    fi
    if [ ! -x "$SDK/android-16/aapt2" ];then
        fetch https://dl.google.com/android/repository/build-tools_r36_macosx.zip build-tools_r36_macosx.zip 04e7f3a72044de4926fa038fa0e251a37bba1e1c3fb8beab6f8401bfd9eb4bf3
        unzip -nq "$TOOLS/build-tools_r36_macosx.zip" -d "$SDK"
    fi
    test -x "$SDK/android-16/aapt2"
    test -f "$SDK/android-36/android.jar"
    java -version
fi
