#!/bin/bash
# Run after installing Chromium and WebKit for Playwright. All media is
# synthetic. Set AIRMIC_TEST_ROUTE to the virtual UID you actually verified.
set -euo pipefail
cd "$(dirname "$0")/.."
export PATH="$PWD/.build/tools/go/bin:$PATH"
export MACOSX_DEPLOYMENT_TARGET=13.0
export NODE_PATH="$PWD/.build/qa/node_modules"
: "${AIRMIC_TEST_ROUTE:?Set AIRMIC_TEST_ROUTE to the virtual input UID shown by AirMic --devices}"
mkdir -p .build/qa
umask 077
go vet ./src
go test -count=1 -race -v ./src
go build -o .build/airmic ./src
if [ -f release/AirMic.apk ];then cp release/AirMic.apk .build/;fi
clang -O2 -framework Foundation -framework CoreAudio -framework AudioToolbox src/audio_darwin.m tests/listen.m -o .build/listen
swiftc -swift-version 5 ios/AirMic/{Pairing,AirLink,PCMFramer}.swift tests/apple.swift -o .build/apple-test
swiftc -O -swift-version 5 ios/AirMic/{Pairing,Capture,PCMFramer}.swift tests/audioSinkProbe.swift -o .build/capture-test
.build/capture-test "$AIRMIC_TEST_ROUTE" &
probe=$!
sleep 1
.build/airmic --ephemeral --check
wait "$probe"
ffmpeg -v error -y -f lavfi -i 'sine=frequency=997:sample_rate=44100:duration=22' -ac 1 -c:a pcm_s16le .build/qa/test-tone.wav
say -v 'Tingting (中文（中国大陆）)' -r 187 -o .build/qa/zh.aiff '现在是手机麦克风传音测试。声桥已经连接到电脑，一二三四五，声音清晰。'
ffmpeg -v error -y -i .build/qa/zh.aiff -af 'adelay=650,apad=pad_dur=1' -ac 1 -ar 48000 -c:a pcm_s16le .build/qa/speech.wav
ffmpeg -v error -y -i .build/qa/speech.wav -f s16le .build/qa/speech.pcm
.build/airmic --headless --ephemeral --port 0 >.build/ui.url &
server=$!
echo "$server" >.build/test.pid
trap 'kill -TERM "$server" 2>/dev/null || true; wait "$server" || true; rm -f .build/ui.url .build/test.pid' EXIT
for k in {1..80};do if [ -s .build/ui.url ];then break;fi;sleep .1;done
node -e '
  const [u,key]=require("fs").readFileSync(".build/ui.url","utf8").trim().split("#")
  fetch(u+"api/state",{headers:{Authorization:"Bearer "+key}}).then(r=>r.json()).then(x=>{
    if(x.config.device!==process.env.AIRMIC_TEST_ROUTE)process.exit(1);
    console.log(x.link)
  })' | .build/apple-test
node tests/preferences.cjs webkit
node tests/preferences.cjs chrome
node tests/browser.cjs chrome
node tests/browser.cjs webkit
node tests/browser.cjs chrome --https
node tests/browser.cjs webkit --https
node tests/browser.cjs webkit --native-ui
node tests/speech.cjs
