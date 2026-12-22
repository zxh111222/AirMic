# <img src="src/web/icon-192.png" width="46" alt=""> 声桥 AirMic

用手机或另一台电脑给 Mac 和 Windows 传音。在电脑的应用中选择虚拟麦克风，就能听到手机的声音。两端都能在局域网接收。已配置专用 Cloudflare Tunnel 的 Mac 还可以接收来自手机流量或其他 Wi-Fi 的声音。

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
| 安卓 8 及以上 | 安装 [AirMic.apk](https://github.com/zxh111222/AirMic/releases/latest/download/AirMic.apk)。在局域网下也可在电脑的「手机应用 → 下载安装包」扫码下载。安装后，用 App 扫主界面的**配对码**。 |
| iPhone / iPad | 用相机扫码，在 Safari 中打开并保持前台。另附 [iOS 原生工程](https://github.com/zxh111222/AirMic/releases/latest/download/AirMic-iOS-Source.zip)，需要用 Xcode 签名安装。[详细步骤](ios/README.md) |
| Windows | 选择 [x64 便携版](https://github.com/zxh111222/AirMic/releases/latest/download/AirMic-Windows-x64.zip) 或 [ARM64 便携版](https://github.com/zxh111222/AirMic/releases/latest/download/AirMic-Windows-arm64.zip)，完整解压并打开 `AirMic.exe`。[Windows 说明](docs/Windows.txt) |
| 另一台 Mac 或 Windows | 打开「共享麦克风」，粘贴接收端复制的完整链接，选择本机麦克风。只发送时无须安装虚拟声卡。 |

Mac 采用本地临时签名，未经 Apple 公证。Windows 未加发布者签名，APK 采用本地开发密钥签名。请核对下载来源和 [SHA-256](https://github.com/zxh111222/AirMic/releases/latest/download/SHA256SUMS)，不要关闭系统安全保护。也可以[自行构建](docs/开发.md)。

Windows 已完成设备匹配测试、界面模拟和两种架构的交叉编译，尚未在 Windows 真机上验证音频。iOS 原生工程需自行签名，Safari 可以直接使用。[查看测试记录和已知限制](docs/验证.md)

## 接收端需要虚拟麦克风

电脑端把收到的声音送入系统虚拟输入，这样 Skydive、录音软件和会议应用就能读取。仅用作发送端的设备只需自带麦克风。

- **macOS** 可直接使用已识别的兼容虚拟设备，例如 `OrayVirtualAudioDevice`。没有可用设备时可安装 [BlackHole 2ch](https://existential.audio/blackhole/)。在系统「声音 → 输入」选择同一设备。
- **Windows** 需要 [WebView2 运行时](https://developer.microsoft.com/microsoft-edge/webview2/) 和一对虚拟播放、录音设备。推荐 [VB-CABLE](https://vb-audio.com/Cable/)，首次安装步骤见下方。
- 保持系统输出为耳机或扬声器。声桥不会自动安装驱动或更改系统输出。

### 把手机用作 Windows 麦克风

1. 完整解压 Windows 版，运行 `AirMic.exe`。首次接收时，点 **安装指引 → 打开 VB-Audio 官网**。下载 Windows 版 VB-CABLE，完整解压驱动包，按厂商说明以管理员身份运行 `VBCABLE_Setup_x64.exe`，点 **Install Driver**，完成后重启电脑。驱动由厂商单独提供。
2. 重新打开声桥。下方显示 **应用麦克风 · CABLE Output** 时，点左侧 **局域网**，手机扫码并点 **开始传音**。若只找到一端，按 **修复指引** 检查播放和录音设备，再点 **重新检测**。
3. 在通话、录音或语音应用的麦克风列表中选 **CABLE Output (VB-Audio Virtual Cable)**。若应用只用系统默认输入，在 Windows 的 **设置 → 系统 → 声音 → 输入** 选它，再重新打开应用。

| 在哪里选 | 以 VB-CABLE 为例 |
| --- | --- |
| 声桥的「设置 → 声音」 | `CABLE Input` 接收声桥写入的音频，一般自动选中 |
| 会议、录音等应用的麦克风 | `CABLE Output` 读出手机声音 |
| 电脑的扬声器 | 保留耳机或音箱 |

已装多条线路时，以声桥底部的**应用麦克风**名称为准。只用 Windows 给另一台电脑发声音时，无须安装虚拟声卡。[首次安装](docs/previews/Windows安装.png) · [设备就绪](docs/previews/Windows接收.png) · [声音设置](docs/previews/Windows声音.png) · [排查步骤](docs/Windows.txt)

## 第一次传音

1. **打开接收端**。在没有通话和录音时选择「设置 → 声音 → 检测回路」，会向选中的虚拟设备送出短测试音并从该输入核对。允许系统提示的本地网络或麦克风访问。
2. **配对**。在左侧选「局域网」，手机扫码，或在另一台电脑粘贴完整链接。Wi-Fi 和网线可混用，只要两台设备能互访。局域网主界面的六位码用于**在已打开的网页版上**手动配对。仅凭六位码找不到电脑。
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

在配置了[本机专用隧道](docs/Cloudflare.md)的 Mac 左侧点 **跨网连接**。声桥会启动连接器并验证公网地址。手机和发送电脑无须安装 VPN。未配置专用隧道的 Mac 和 Windows 仅在局域网接收，均可跨网向这台 Mac 发送。

- **固定域名** 由接收 Mac 的本机配置提供，使用单独的连接器和随机回环端口。开源代码、安装包均不包含使用者的隧道凭据。
- **需要备用地址时** 在这台 Mac 的「跨网设置」中点「改用临时地址 → 生成临时链接」。首次运行时可按需下载并校验官方连接器。临时服务可能限流，退出后地址会失效。
- **看到二维码后** 用 iPhone 相机、安卓浏览器或新版原生 App 扫码。也可把完整链接私下发给另一台电脑，在「共享麦克风」中粘贴。网页保持前台。固定域名可以收藏，配对仍需最新完整链接。公网入口禁用六位码和安装包下载。

清晰人声每分钟约 1.92 MB，原声约 5.76 MB，未计网络开销。公网延迟受线路影响。退出接收端、切换网络、更新二维码或在电脑端断开后，请重新配对。

![固定域名设置](docs/previews/Cloudflare.png)

外出前先试音，保持声桥运行和电脑联网。**设置 → 网络与电源 → 保持电脑唤醒** 仅在本次运行期间请求阻止自动睡眠，屏幕仍可熄灭。网络波动时可在声音设置中把缓冲调到 80 或 120 ms。

需要换域名时点右上角 **跨网设置**。要结束跨网接收，先停止传音，再点左侧 **局域网**。常规启动默认使用局域网。

[查看跨网界面](docs/previews/公网接收.png) · [网络与电源](docs/previews/网络与电源.png) · [电脑发送](docs/previews/发送.png) · [安卓配对](docs/previews/安卓配对.png) · [安卓传音](docs/previews/安卓传音.png) · [手机网页](docs/previews/手机网页.png)

## 网页的 HTTPS 与手机后台

- 局域网内的原生客户端核对接收电脑证书指纹。Cloudflare 模式验证公网 TLS 证书，配对使用链接内的独立密钥。请只从自己的电脑取得配对码或链接。
- 网页麦克风需要[安全上下文与浏览器授权](https://developer.mozilla.org/en-US/docs/Web/API/MediaDevices/getUserMedia)。本地 HTTPS 使用这台电脑自行签发的证书。浏览器提示不受信任时，请核对地址和「设置 → 网络与电源 → 本地 HTTPS 证书指纹」。无法确认或未开放麦克风时请取消，改用原生版。接收 Mac 已配置专用隧道时也可用已验证的 Cloudflare HTTPS 链接。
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

- 每帧 20 ms，单声道 PCM16，虚拟输入为 48 kHz。Cloudflare 人声模式以 16 kHz 传输，其他模式以 48 kHz 传输。使用加密 WebSocket，只有私网网页可以回退到有序 HTTPS 分块。只允许一个发送端同时接入。声桥不保存录音、不调用模型 API，也不自建云端录音服务。Skydive 及其他获麦克风权限的应用按照各自的规则处理系统输入。
- Cloudflare 会在边缘终止 TLS。声桥额外用 AES-256-GCM 保护音频和控制消息，配对密钥保留在链接片段。使用网页时仍需信任页面的分发链路。[查看安全边界](docs/Cloudflare.md#安全边界与协议)
- 电脑端把本机证书和设备偏好保存在 macOS 的 `~/Library/Application Support/AirMic` 或 Windows 的 `%APPDATA%\AirMic`。Windows WebView2 的数据目录位于 `%LOCALAPPDATA%\AirMic\WebView`。不要对外发送这些目录、`.signing`、运行时控制地址或有效配对码。
- 请在提交 Issue 或分享截图前遮挡配对码、二维码、设备名、地址和证书信息。报告问题时可说明系统、声桥版本、传输方式和复现步骤。

## 开源协议

Copyright © 2026 zxh111222 与声桥贡献者。声桥按 [GNU GPL 第 3 版](LICENSE)（`GPL-3.0-only`）发布。第三方组件保留各自的[许可证与版权声明](docs/licenses/)。本项目独立开发，与 OpenAI、Cloudflare 和虚拟声卡厂商无隶属关系。

[快速开始](docs/快速开始.txt) · [测试记录与限制](docs/验证.md) · [开发与构建](docs/开发.md) · [图标原图](design/rose.png) · [背景原图](design/ribbon.png) · [ImageGen 素材提示词](design/prompts.md)
