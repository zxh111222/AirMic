#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
ROOT="$PWD"
SDK="${ANDROID_HOME:-$ROOT/.build/tools/android}"
TOOLS="${ANDROID_BUILD_TOOLS:-$SDK/build-tools/36.0.0}"
[ -d "$TOOLS" ] || TOOLS="$SDK/android-16"
PLATFORM="$SDK/platforms/android-36/android.jar"
[ -e "$PLATFORM" ] || PLATFORM="$SDK/android-36/android.jar"
APP="$ROOT/android/app/src/main"
BUILD="$ROOT/.build/apk"
LIB="$ROOT/.build/android-libs"
KEYS="${AIRMIC_SIGNING_DIR:-$ROOT/.signing}"
DEST="$ROOT/release"
if [ ! -e "$PLATFORM" ] || [ ! -x "$TOOLS/aapt2" ];then echo "需要 Android SDK Platform 36 和 Build Tools 36.0.0。请设置 ANDROID_HOME。" >&2;exit 1;fi
export PATH="$TOOLS:$PATH"
mkdir -p "$BUILD" "$LIB" "$DEST"
fetch(){
  local name="${1##*/}" hash="$2"
  if [ ! -f "$LIB/$name" ];then
    if [ -f "$SDK/lib/$name" ];then cp "$SDK/lib/$name" "$LIB/$name"
    else curl --fail --silent --show-error --location --retry 3 "https://repo.maven.apache.org/maven2/$1" -o "$LIB/$name";fi
  fi
  echo "$hash  $LIB/$name" | shasum -a 256 -c -
}
fetch org/java-websocket/Java-WebSocket/1.6.0/Java-WebSocket-1.6.0.jar eae29213e4f16515639c28957200f011b3967fffcada1962cf0255d24919c22f
fetch com/google/zxing/core/3.5.4/core-3.5.4.jar 71de5d89341b5fcf5dd89da7f44e84d825d0e084cdf3ec77c9abe26b0f0ceb13
fetch org/slf4j/slf4j-api/2.0.17/slf4j-api-2.0.17.jar 7b751d952061954d5abfed7181c1f645d336091b679891591d63329c622eb832
fetch org/slf4j/slf4j-nop/2.0.17/slf4j-nop-2.0.17.jar 3716f83649ec66161a2edefd4f49df34d1dd1c51cdcf941996c6987260f0a829
rm -rf "$BUILD"/{res,gen,classes,assets,dex}
mkdir -p "$BUILD"/{gen,classes,assets,dex}
cp -R "$APP/res" "$BUILD/res"
mkdir -p "$BUILD/res/drawable-nodpi"
cp src/web/icon-512.png "$BUILD/res/drawable-nodpi/airmic.png"
cp src/web/{airmic.webmanifest,base.css,common.js,icon-192.png,icon-512.png,icons.js,nightbridge.jpg,pcm.js,sealed.js,sender.css,sender.html,sender.js,transport.js} "$BUILD/assets/"
mkdir -p "$BUILD/assets/licenses"
cp docs/licenses/{AirMic,Java-WebSocket,ZXing,SLF4J,Lucide}.txt "$BUILD/assets/licenses/"
cp LICENSE "$BUILD/assets/licenses/GPL-3.0.txt"
aapt2 compile --dir "$BUILD/res" -o "$BUILD/res.zip"
aapt2 link --manifest "$APP/AndroidManifest.xml" --auto-add-overlay --java "$BUILD/gen" -I "$PLATFORM" -A "$BUILD/assets" -o "$BUILD/app-raw.apk" "$BUILD/res.zip"
javac -J-Dfile.encoding=UTF-8 -encoding UTF-8 --release 8 -proc:none -classpath "$PLATFORM:$LIB/*" -d "$BUILD/classes" "$BUILD/gen/app/airmic/mobile/R.java" "$APP"/java/app/airmic/mobile/*.java
jar cf "$BUILD/code.jar" -C "$BUILD/classes" .
java -Xmx1g -cp "$TOOLS/lib/d8.jar" com.android.tools.r8.D8 --min-api 26 --lib "$PLATFORM" --release --output "$BUILD/dex" "$BUILD/code.jar" "$LIB"/*.jar
(cd "$BUILD/dex" && unzip -qo "$LIB/slf4j-nop-2.0.17.jar" 'META-INF/services/*' &&
    zip -q "$BUILD/app-raw.apk" classes*.dex META-INF/services/*)
zipalign -f -p 4 "$BUILD/app-raw.apk" "$BUILD/aligned.apk"
mkdir -p "$KEYS";chmod 700 "$KEYS"
if [ ! -e "$KEYS/AirMic.p12" ];then
    (umask 077
     openssl rand -hex 24 >"$KEYS/password"
     keytool -genkeypair -keystore "$KEYS/AirMic.p12" -storetype PKCS12 -storepass:file "$KEYS/password" -alias airmic -keyalg RSA -keysize 3072 -validity 10000 -dname "CN=AirMic Local Development")
fi
chmod 600 "$KEYS/AirMic.p12" "$KEYS/password"
apksigner sign --ks "$KEYS/AirMic.p12" --ks-key-alias airmic --ks-pass "file:$KEYS/password" --v4-signing-enabled false --out "$DEST/AirMic.apk" "$BUILD/aligned.apk"
apksigner verify --verbose --print-certs "$DEST/AirMic.apk"
aapt2 dump badging "$DEST/AirMic.apk" | grep -E '^(package|sdkVersion|targetSdkVersion|launchable-activity)'
