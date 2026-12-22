# <img src="src/web/icon-192.png" width="46" alt=""> AirMic · 声桥

Use a phone, Mac, or Windows PC as a wireless microphone for another computer. AirMic feeds audio into a virtual microphone that your recording, meeting, or voice app can select. The interface is in Chinese.

[Downloads](https://github.com/zxh111222/AirMic/releases/latest) · [中文说明](README.md) · [Build instructions](docs/开发.md) · [Test results](docs/验证.md)

<p align="center">
  <img width="72%" src="docs/previews/接收.png" alt="Desktop receiver with a sample QR code">
  <img width="20.8%" src="docs/previews/安卓传音.png" alt="Android microphone controls">
</p>

The QR code in this screenshot opens the repository. Use your running receiver to pair.

## Set up the receiving computer

1. Download [macOS universal](https://github.com/zxh111222/AirMic/releases/latest/download/AirMic-macOS-universal.zip), [Windows x64](https://github.com/zxh111222/AirMic/releases/latest/download/AirMic-Windows-x64.zip), or [Windows ARM64](https://github.com/zxh111222/AirMic/releases/latest/download/AirMic-Windows-arm64.zip) and extract the entire archive. macOS 13 or later is required on Mac. Windows requires the [WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/).
2. On a Mac, use a supported virtual device such as [BlackHole 2ch](https://existential.audio/blackhole/). On Windows, open **安装指引** (Setup), install [VB-CABLE](https://vb-audio.com/Cable/) separately and restart Windows. AirMic writes to `CABLE Input`. Select **`CABLE Output` as the microphone in your voice or recording app**. For apps that follow the system default, select it under Windows Settings → System → Sound → Input. Keep speakers or headphones as your playback device.
3. Select **局域网** (Local network) in the sidebar. A Mac with a local tunnel profile also offers **跨网连接** (Remote). In **设置 → 声音** (Settings → Sound), choose the virtual device. **检测回路** sends a short tone and checks the signal at the microphone input. Run it outside calls and recordings.

## Pair a sender

| Device | How to connect |
| --- | --- |
| Android 8 or later | Install [AirMic.apk](https://github.com/zxh111222/AirMic/releases/latest/download/AirMic.apk) and scan the pairing QR inside the app. Grant microphone access. The foreground notification has pause and stop controls. |
| iPhone or iPad | Scan the receiver QR with Camera. Use Safari in the foreground on a trusted HTTPS connection. The [native iOS 16+ project](https://github.com/zxh111222/AirMic/releases/latest/download/AirMic-iOS-Source.zip) needs Xcode and your own signing team. It contains source only. |
| Mac or Windows | Choose **共享麦克风** (Share microphone). Paste the full link from **复制链接** on the receiver and choose your microphone. A sending computer needs no virtual audio driver. |

Press **开始传音** (Start) and check the level on the receiving computer. Use the virtual microphone in your chosen app. End transmission with **停止传音** on the sender or **断开** on the receiver. The latter revokes the current pairing link.

## Different networks and browser HTTPS

**Cloudflare Tunnel** lets a sender use mobile data or another Wi-Fi network without a VPN. Remote reception requires a Mac with a dedicated local tunnel profile. Select **跨网连接** in that Mac’s sidebar to connect and verify the configured hostname. Windows and Macs without the profile receive on the LAN and can send to a remote Mac. The repository and downloads include no tunnel credentials. [Setup and security details](docs/Cloudflare.md)

After public verification, scan the new QR or privately share the complete pairing link. A bookmark by itself cannot authorize a microphone. Public sessions use WSS with an additional AES-256-GCM layer. The random key is in the URL fragment. Cloudflare terminates HTTPS and serves the browser code, so the web sender still depends on a trustworthy page delivery path. Use a trusted native client if that matters for your setup.

Keep the receiving computer awake and connected. To stop remote access, end transmission and select **局域网**. Normal launches start in local mode.

On the LAN, native clients check the certificate against the pairing link. If a browser rejects the receiver’s local certificate and you cannot verify it, cancel and use a native client or the verified Cloudflare HTTPS link.

## Privacy and verification

AirMic sends mono PCM16 in 20 ms frames. Cloudflare voice mode uses 16 kHz (1.92 MB/min). Raw audio and private networks use 48 kHz (5.76 MB/min). Network overhead is extra. Only private senders can use the HTTPS chunk fallback. The receiver outputs 48 kHz. AirMic does not save recordings. Other apps with access to the virtual microphone may process the same audio. Keep QR codes, pairing links, local settings, and the private signing directory out of issues and public screenshots.

The Mac build is ad hoc signed and not notarized. Windows builds are unsigned. Android uses a local development signing key. Check the [SHA-256 file](https://github.com/zxh111222/AirMic/releases/latest/download/SHA256SUMS) or build from source. The Windows x64 and ARM64 builds were cross-compiled. Device matching and onboarding were tested with simulated devices. Physical Windows audio, cellular networks and the native iOS app still need device testing.

## License

AirMic is distributed under [GNU GPL version 3 only](LICENSE) (`GPL-3.0-only`). Third-party notices are in [docs/licenses](docs/licenses/).
