#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
export COPYFILE_DISABLE=1
APP=ios/AirMic
mkdir -p "$APP/Web" "$APP/Licenses" "$APP/Assets.xcassets/AppIcon.appiconset" release
cp src/web/{airmic.webmanifest,base.css,common.js,icon-192.png,icon-512.png,icons.js,nightbridge.jpg,pcm.js,sealed.js,sender.css,sender.html,sender.js,transport.js} "$APP/Web/"
cp docs/licenses/{AirMic,Lucide}.txt "$APP/Licenses/"
cp LICENSE "$APP/Licenses/GPL-3.0.txt"
sips -z 1024 1024 design/airmic.png --out "$APP/Assets.xcassets/AppIcon.appiconset/AppIcon.png" >/dev/null
plutil -lint "$APP/Info.plist" ios/AirMic.xcodeproj/project.pbxproj
swiftc -frontend -parse "$APP"/*.swift
if xcrun --sdk iphonesimulator --show-sdk-path >/dev/null 2>&1; then
  xcodebuild -project ios/AirMic.xcodeproj -scheme AirMic -sdk iphonesimulator \
    -destination 'generic/platform=iOS Simulator' -derivedDataPath "$PWD/.build/ios-derived" \
    CODE_SIGNING_ALLOWED=NO build
else
  echo '当前电脑没有 iOS SDK。已检查 Swift 语法和工程文件，跳过模拟器编译。'
fi
mkdir -p .build
STAGE=$(mktemp -d "$PWD/.build/ios-package.XXXXXX")
mkdir -p "$STAGE/iOS-Source/AirMic.xcodeproj/xcshareddata/xcschemes" "$STAGE/iOS-Source/AirMic"
cp ios/README.md LICENSE "$STAGE/iOS-Source/"
cp ios/AirMic.xcodeproj/project.pbxproj "$STAGE/iOS-Source/AirMic.xcodeproj/"
cp ios/AirMic.xcodeproj/xcshareddata/xcschemes/AirMic.xcscheme "$STAGE/iOS-Source/AirMic.xcodeproj/xcshareddata/xcschemes/"
cp -R "$APP"/*.swift "$APP"/{Info.plist,Licenses,Web,Assets.xcassets} "$STAGE/iOS-Source/AirMic/"
ditto -ck --norsrc --keepParent "$STAGE/iOS-Source" "$STAGE/AirMic-iOS-Source.zip"
mv "$STAGE/AirMic-iOS-Source.zip" release/
echo "$PWD/release/AirMic-iOS-Source.zip"
