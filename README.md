# <img src="src/web/icon-192.png" width="46" alt=""> 声桥 AirMic

把手机或另一台电脑变成 Mac 和 Windows 的无线麦克风。在局域网内直接扫码。手机用流量或其他 Wi-Fi 时，选择 Cloudflare Tunnel 即可跨网传音，也可以使用已有的 Tailscale 网络。

[下载最新版本](https://github.com/zxh111222/AirMic/releases/latest) · [Cloudflare 配置](docs/Cloudflare.md) · [iPhone 安装教程](ios/README.md) · [构建与复测](docs/开发.md) · [English](README.en.md)

<p align="center">
  <img width="72%" src="docs/previews/接收.png" alt="Mac 接收端，显示配对二维码、虚拟输入和增益">
  <img width="20.8%" src="docs/previews/安卓传音.png" alt="手机传音时的波形与暂停按钮">
</p>

*截图使用示例数据，二维码只打开项目主页。配对请扫码运行中的声桥接收窗口。*

## 下载

| 设备 | 使用方式 |
| --- | --- |
| Mac | 解压 [macOS 通用版](https://github.com/zxh111222/AirMic/releases/latest/download/AirMic-macOS-universal.zip)，打开「声桥 AirMic.app」。支持 macOS 13 及以上、Apple 芯片和 Intel。 |
| 安卓 8 及以上 | 安装 [AirMic.apk](https://github.com/zxh111222/AirMic/releases/latest/download/AirMic.apk)。在私网模式下也可在电脑的「手机 App → 下载安装包」扫码下载。安装后，用 App 扫主界面的**配对码**。 |
| iPhone / iPad | 用相机扫码，在 Safari 中打开并保持前台。另附 [iOS 原生工程](https://github.com/zxh111222/AirMic/releases/latest/download/AirMic-iOS-Source.zip)，需要用 Xcode 签名安装。[详细步骤](ios/README.md) |
| Windows | 选择 [x64 便携版](https://github.com/zxh111222/AirMic/releases/latest/download/AirMic-Windows-x64.zip) 或 [ARM64 便携版](https://github.com/zxh111222/AirMic/releases/latest/download/AirMic-Windows-arm64.zip)，完整解压并打开 `AirMic.exe`。[Windows 说明](docs/Windows.txt) |
| 另一台 Mac 或 Windows | 打开「发送」，粘贴接收端复制的完整链接，选择本机麦克风。只发送时无须安装虚拟声卡。 |

Mac 采用本地临时签名，未经 Apple 公证。Windows 未加发布者签名，APK 采用本地开发密钥签名。请核对下载来源和 [SHA-256](https://github.com/zxh111222/AirMic/releases/latest/download/SHA256SUMS)，不要关闭系统安全保护。也可以[自行构建](docs/开发.md)。

已在 Apple 芯片 Mac 及 Android 16 模拟器上测试。Windows 完成交叉编译，iOS 原生版尚未完成设备编译和签名。跨网测试覆盖真实 Cloudflare 固定隧道和本机隔离的 Tailscale 中继。[查看测试结果和已知限制](docs/验证.md)

## 接收端需要虚拟麦克风

电脑端把收到的声音送入系统虚拟输入，这样 Skydive、录音软件和会议应用就能读取。仅用作发送端的设备只需自带麦克风。

- **macOS** 可直接使用已识别的兼容虚拟设备，例如 `OrayVirtualAudioDevice`。没有可用设备时可安装 [BlackHole 2ch](https://existential.audio/blackhole/)。在系统「声音 → 输入」选择同一设备。
- **Windows** 可安装 [VB-CABLE](https://vb-audio.com/Cable/)，让声桥写入 `CABLE Input`，系统麦克风选 `CABLE Output`。需要 [WebView2 运行时](https://developer.microsoft.com/microsoft-edge/webview2/)。
- 保持系统输出为耳机或扬声器。声桥不会自动安装驱动或更改系统输出。

## 第一次传音

1. **打开接收端**。在 Mac 上选择「设置 → 声音 → 检测回路」，会向选中的虚拟设备送出短测试音并从该输入核对。请在 Skydive 等应用未监听时做检测。允许系统提示的本地网络或麦克风访问。
2. **配对**。同一网络内，手机扫码，或在另一台电脑粘贴完整链接。Wi-Fi 和网线可混用，只要两台设备能互访。私网模式主界面的六位码用于**在已打开的网页版上**手动配对。仅凭六位码找不到电脑。
3. **点「开始传音」**。允许发送端使用麦克风。对着手机说话，确认接收端有波形。建议先用「清晰人声」和 100% 增益，想保留环境声时选「原声」。增益过大会削波，扬声器回声强时优先使用耳机。
4. **使用 Skydive**。系统「声音 → 输入」应选择声桥中对应的虚拟麦克风，扬声器输出保持原样。打开 ChatGPT 桌面端的 Skydive，允许其麦克风权限并选择麦克风开始说话。更换系统输入后，重新进入语音。[OpenAI 语音使用说明](https://help.openai.com/en/articles/20001745-using-skydive-on-mac-and-windows)
5. **结束**。在手机点「停止传音」，或在电脑端点「断开」使旧链接失效。也要在 Skydive 中停止或静音。Mac 正在接收或开启保持唤醒时，关闭窗口会保留菜单栏图标，按 `⌘Q` 可完全退出。

<details>
<summary>查看传音中的波形和手机界面</summary>

![传音中的声桥](docs/previews/传音.png)

<p align="center">
  <img width="30%" src="docs/previews/安卓配对.png" alt="安卓扫码配对">
  <img width="30%" src="docs/previews/手机网页.png" alt="手机网页准备传音">
  <img width="30%" src="docs/previews/安卓传音.png" alt="安卓正在传音">
</p>

</details>

## 手机用流量，电脑在家

### 通过 Cloudflare 传音

手机和发送电脑无须安装 VPN。接收端点电脑名旁的网络，选 **Cloudflare**。

- **经常跨网** 可绑定自己的空闲子域名。用 Cloudflare 控制台管理时，把同一台电脑上的服务设为 `http://127.0.0.1:47689`。使用声桥本机专用配置时，声桥会启动独立连接器并选择回环端口。[固定域名配置步骤](docs/Cloudflare.md)
- **临时使用** 点「改用临时地址 → 生成临时链接」。首次运行时可按需下载并校验官方连接器。临时服务可能限流，退出后地址会失效。
- **看到二维码后** 用 iPhone 相机、安卓浏览器或新版原生 App 扫码。也可把完整链接私下发给另一台电脑，在「发送」中粘贴。网页保持前台。固定域名可以收藏，配对仍需最新完整链接。公网入口禁用六位码和安装包下载。

清晰人声每分钟约 1.92 MB，原声约 5.76 MB，未计网络开销。公网延迟受线路影响。退出接收端、切换网络、更新二维码或在电脑端断开后，请重新配对。

![固定域名设置](docs/previews/Cloudflare.png)

### 使用已有的 Tailscale 专用网络

1. 两端安装 [Tailscale](https://tailscale.com/download)，登录同一个专用网络，确认设备之间允许互访。手机按系统提示开启 VPN。[官方连接指南](https://tailscale.com/docs/how-to/connect-to-devices)
2. Mac 接收页点击电脑名旁的 **局域网 → Tailscale → 刷新**。选中与本机 Tailscale 相同的 `100.x` 地址，点「使用此网络」。切换后会更新配对凭据，不需要开放公网端口。
3. 点 **复制链接**，通过私人渠道发给自己的设备。安卓或已签名的 iOS App 点「粘贴配对链接」，另一台电脑选择「发送」。不在接收端旁边也能配对。
4. 外出前保持接收端和 Tailscale 运行。设置里的「网络与电源 → 保持电脑唤醒」只在当前运行期间请求阻止自动睡眠，可正常熄屏。手动睡眠、系统省电限制、关机或断网仍会中断。传输约需每分钟 6 MB，加密与 VPN 另有少量开销。

跨网模式建议从 80 ms 缓冲开始。Tailscale 接口丢失时会停止接收并保留跨网选择，待网络恢复后重新配对。要恢复局域网模式，请在同一入口切换到「局域网」。

[查看跨网界面](docs/previews/跨网.png) · [网络与电源](docs/previews/网络与电源.png) · [电脑发送](docs/previews/发送.png) · [安卓配对](docs/previews/安卓配对.png) · [安卓传音](docs/previews/安卓传音.png) · [手机网页](docs/previews/手机网页.png)

## 网页的 HTTPS 与手机后台

- 局域网和 Tailscale 的原生客户端核对接收电脑证书指纹。Cloudflare 模式验证公网 TLS 证书，配对使用链接内的独立密钥。请只从自己的电脑取得配对码或链接。
- 网页麦克风需要[安全上下文与浏览器授权](https://developer.mozilla.org/en-US/docs/Web/API/MediaDevices/getUserMedia)。本地 HTTPS 使用这台电脑自行签发的证书。浏览器提示不受信任时，请核对地址和「设置 → 网络与电源 → 本地 HTTPS 证书指纹」。无法确认或未开放麦克风时请取消，使用原生版或下面的可选入口。
- 已连接 Tailscale 时，打开「手机 App → Tailscale 网页版」。在 Tailscale 管理页启用 MagicDNS 和 HTTPS Certificates，检查设备域名，再决定是否同意获取证书。**完整设备域名会被公开记录在证书透明度日志中**。同意后用系统相机扫描网页版二维码。原生 App 继续用主界面的码。应用只在内存中使用该网页证书，重启或离开跨网模式后可按需重新获取。[Tailscale HTTPS 说明](https://tailscale.com/docs/how-to/set-up-https-certificates)
- 移动网页可添加到主屏幕，需保持在前台。安卓 App 通过带通知的前台服务持续拾音。iOS 工程声明了后台音频能力，需真机验证。来电、系统隐私开关、音频设备断开或电池管理都可能中断拾音。
- 如果只需附近的 iPhone 给 Mac 使用，且 iPhone 已在 Mac「声音 → 输入」出现，也可直接选择它。[Apple 连续互通相机与麦克风](https://support.apple.com/zh-cn/102546)

## 没有声音时

| 现象 | 排查方法 |
| --- | --- |
| 连接不上 | 核对接收地址。避开访客 Wi-Fi 的客户端隔离。允许声桥访问可信网络。默认使用 TCP 47688，端口冲突时使用界面显示的实际端口。 |
| 波形不动 | 检查双方静音、麦克风权限、发送端设备和增益，网页需保持前台。停止后切换「原声」试一次。 |
| 有波形，Skydive 听不到 | 先断开，检查虚拟设备回路和系统默认输入。核对 Skydive 本身的麦克风权限。若其他远控软件也在使用 Oray，可改用独立的虚拟设备。 |
| 其他 Mac 找不到可用设备 | 可安装 [BlackHole 2ch](https://existential.audio/blackhole/)，刷新设备，选择它作为系统输入。系统输出仍选扬声器或耳机。 |
| Windows 作为接收端 | 安装 [VB-CABLE](https://vb-audio.com/Cable/)。声桥写入 `CABLE Input`，Windows 麦克风输入选 `CABLE Output`。桌面界面需要 [WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/)。 |
| 旧码失效 | 换码、主动断开、切换网络或退出接收端都会令旧配对链接失效。刷新后重新扫码。 |
| 有卡顿 | 在「设置 → 声音」把缓冲调到 80 或 120 ms。应用也会在缓冲不足后临时增加余量。 |

## 隐私和项目文件

- 每帧 20 ms，单声道 PCM16，虚拟输入为 48 kHz。Cloudflare 人声模式以 16 kHz 传输，其他模式以 48 kHz 传输。使用加密 WebSocket，只有私网网页可以回退到有序 HTTPS 分块。只允许一个发送端同时接入。声桥不保存录音、不调用模型 API，也不自建云端录音服务。Tailscale 可能经其加密中继转发。Skydive 及其他获麦克风权限的应用按照各自的规则处理系统输入。
- Cloudflare 会在边缘终止 TLS。声桥额外用 AES-256-GCM 保护音频和控制消息，配对密钥保留在链接片段。使用网页时仍需信任页面的分发链路。[查看安全边界](docs/Cloudflare.md#安全边界与协议)
- 电脑端把本机证书和设备偏好保存在 macOS 的 `~/Library/Application Support/AirMic` 或 Windows 的 `%APPDATA%\AirMic`。Windows WebView2 的数据目录位于 `%LOCALAPPDATA%\AirMic\WebView`。不要对外发送这些目录、`.signing`、运行时控制地址或有效配对码。
- 请在提交 Issue 或分享截图前遮挡配对码、二维码、设备名、地址和证书信息。报告问题时可说明系统、声桥版本、传输方式和复现步骤。

## 开源协议

Copyright © 2026 zxh111222 与声桥贡献者。声桥按 [GNU GPL 第 3 版](LICENSE)（`GPL-3.0-only`）发布。第三方组件保留各自的[许可证与版权声明](docs/licenses/)。本项目独立开发，与 OpenAI、Cloudflare、Tailscale 和虚拟声卡厂商无隶属关系。

[快速开始](docs/快速开始.txt) · [测试记录与限制](docs/验证.md) · [开发与构建](docs/开发.md) · [图标原图](design/airmic.png) · [背景原图](design/nightbridge.png) · [ImageGen 素材提示词](design/prompts.md)
