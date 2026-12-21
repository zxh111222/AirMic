# 声桥 AirMic · iPhone 与 iPad 使用指南

**只想试音，先选 Safari。** 如果需要锁屏传音或希望直接验证电脑证书，请使用下方 Xcode 安装方式。原生工程面向 iOS 16 及以上版本，已包含中文界面、应用图标、扫码和采音代码。

| 方式 | 需要的设备 | 使用限制 |
| --- | --- | --- |
| Safari 网页或主屏幕图标 | iPhone 和一台运行声桥的接收电脑 | 浏览器要信任 HTTPS。传音时保持前台。 |
| 原生 App | 带完整 Xcode 的 Mac 和一台 iPhone | 需要自己的 Apple 签名。个人团队的描述文件 7 天后到期。 |

## 1 · 先让电脑准备好

1. 从 [GitHub Releases](https://github.com/zxh111222/AirMic/releases/latest) 下载桌面包，解压后打开声桥，停留在「接收」。
2. 打开「设置 → 声音」。如果找不到虚拟音频设备，在 Mac 上可安装 [BlackHole 2ch](https://existential.audio/blackhole/)，Windows 上可安装 [VB-CABLE](https://vb-audio.com/Cable/)。已有可用虚拟设备时直接使用。
3. 把系统麦克风输入切到对应虚拟设备。Windows 选 `CABLE Output`，声桥写入 `CABLE Input`。扬声器输出保留原来的音箱或耳机。
4. 确认没有其他应用正在监听，点「检测回路」。检测通过后再连接手机。

## 2 · 用 Safari 打开或添加到主屏幕

1. 手机和电脑连入同一局域网。Mac 可以使用网线，手机可以用 Wi-Fi。不同网络请先按第 4 节操作。
2. 用 iPhone 自带的相机，扫**正在运行的声桥接收窗口**中的二维码。打开 Safari，核对地址。请不要扫文档里的示例图，也不要扫安卓下载码。
3. 如果 Safari 提示证书无法验证，请先取消，按照第 4 节使用受信任的 HTTPS，或按第 3 节安装原生版。不要安装来历不明的证书，也无需关闭系统安全保护。
4. 网页打开后，点「开始传音」，允许使用麦克风和必要的本地网络权限。说话时，手机和电脑应同时显示波形。传音期间请保持网页可见。
5. 想下次从图标打开，在 Safari 里点「共享 → 添加到主屏幕」。若出现「作为网页 App 打开」，开启后点「添加」。从主屏幕启动时如需配对，Cloudflare 模式请粘贴最新完整链接。私网可输入电脑接收页显示的六位码。电脑 IP 或端口变化后请重新扫码。[Apple 主屏幕操作说明](https://support.apple.com/zh-cn/guide/iphone/iphea86e5236/ios)

## 3 · 用 Xcode 安装原生 App

`AirMic-iOS-Source.zip` 是完整工程，无法在手机上直接点开安装。当前没有 App Store、TestFlight 或已签名的 IPA。

1. 在 Mac 上从 [Mac App Store 下载 Xcode](https://apps.apple.com/app/xcode/id497799835)。启动一次，根据提示完成组件安装，并确保装有与你手机系统匹配的 iOS 平台支持。只有 Command Line Tools 时无法安装 iOS App。
2. 解压 [iOS 工程](https://github.com/zxh111222/AirMic/releases/latest/download/AirMic-iOS-Source.zip)。双击 [AirMic.xcodeproj](AirMic.xcodeproj)。如果使用完整仓库，打开 `ios/AirMic.xcodeproj`。
3. 在 Xcode 的 **Settings → Accounts** 或 **Apple Accounts** 登录自己的 Apple 账户。可选择免费个人团队（Personal Team），无需把账号、密码或验证码交给别人。
4. 用数据线连接并解锁 iPhone，根据手机提示信任这台 Mac。Xcode 检测到设备后，若要求开启开发者模式，在手机「设置 → 隐私与安全性 → 开发者模式」中开启，按提示重新启动并确认。[Apple 开发者模式说明](https://developer.apple.com/documentation/xcode/enabling-developer-mode-on-a-device)
5. 点击左栏蓝色 **AirMic** 工程，选择 **TARGETS → AirMic → Signing & Capabilities**，勾选 **Automatically manage signing**。在 **Team** 选择自己的团队。将 **Bundle Identifier** 从 `app.airmic.personal` 改为自己可用的唯一值，例如把 `com.yourname.airmic1234` 里的名称和数字换掉。
6. 在 Xcode 顶部运行目标选择你的真实 iPhone，按 **⌘R**。首次安装时等待设备完成准备。若 iPhone 提示开发者未受信任，只在「设置 → 通用 → VPN 与设备管理」中信任你自己签名的开发者身份。[Apple 真机运行指南](https://developer.apple.com/documentation/xcode/running-your-app-on-simulated-or-physical-devices)
7. 手机上打开「声桥」，点「扫码配对」，扫电脑接收窗口中的主二维码。也可以点「粘贴配对链接」。允许本地网络访问，使用扫码时允许相机。点「开始传音」，允许麦克风。配对后可以拔掉数据线。
8. 免费个人团队的预置描述文件会在 7 天后过期。届时连接同一台手机，使用同一账户、工程和 Bundle ID 再按 **⌘R** 安装。[Apple 私人团队限制](https://developer.apple.com/cn/help/account/basics/about-your-developer-account)

原生工程已配置后台音频，实际锁屏行为仍需真机验证。来电、拔出音频设备、长期暂停或系统收回麦克风时，可能需要再次点「开始传音」。

## 4 · 不同 Wi-Fi、手机流量或 Safari 证书提示

### Cloudflare · 手机无需 VPN

1. 在电脑声桥接收页点电脑名旁的网络，选择 **Cloudflare**。有固定域名时确认配置后点「开启跨网连接」。临时使用可选「改用临时地址」。[固定域名设置说明](https://github.com/zxh111222/AirMic/blob/main/docs/Cloudflare.md)
2. 公网地址验证成功后，用 iPhone 相机扫码，选择 Safari 打开。也可以通过私人渠道传递完整链接，在 Safari 打开或在已签名的原生 App 中粘贴。单独打开固定域名时需要粘贴链接。请勿公开带有 `#am1.` 的链接。
3. 点「开始传音」并允许麦克风。Safari 和主屏幕网页要保持在前台。清晰人声约 1.92 MB/分钟，原声约 5.76 MB/分钟，另有网络开销。
4. 电脑退出、切换网络、更新二维码或主动断开后，旧链接会失效。域名不变，重新扫码或复制最新完整链接即可。

### Tailscale · 两台设备加入同一专用网络

1. 在电脑和 iPhone 安装 [Tailscale](https://tailscale.com/download)。登录同一个专用网络，两端开启连接并允许互访。在 iPhone 上按提示批准 VPN。
2. 在电脑声桥接收页点击电脑名旁的「局域网 → Tailscale → 刷新」。核对 Tailscale 显示的本机 `100.x` 地址，选择后点「使用此网络」。
3. **原生 App** 使用主界面生成的新二维码，或私下发送「复制链接」得到的完整链接，在 App 中粘贴。原生版验证二维码中的证书指纹，无须另装根证书。
4. **Safari** 在 Tailscale 管理页启用 MagicDNS 和 HTTPS Certificates。进入声桥「手机 App → Tailscale 网页版 → 检查本机域名」。申请公开受信任证书会将完整设备域名记录在公开的证书透明度日志中。接受这一点后再点「同意并获取网页证书」。用系统相机扫这里的网页二维码，或复制这里的网页链接到 Safari。[Tailscale HTTPS 说明](https://tailscale.com/docs/how-to/set-up-https-certificates)
5. 外出前保持接收端开机，可在「网络与电源」开启「保持电脑唤醒」。接收端退出、换码或主动断开后，请使用新链接。跨网传输约需 6 MB/分钟，另有少量 VPN 流量。

## 5 · 在电脑上使用语音

看到电脑「正在传音」且说话时有波形后，先确认系统「声音 → 输入」有电平。在 ChatGPT 桌面端打开 [Skydive](https://help.openai.com/en/articles/20001745-using-skydive-on-mac-and-windows)，允许麦克风并进入语音。更改系统输入后重新进入语音。结束时在手机点「停止传音」，同时停止或静音 Skydive。

## 测试状态与许可

在 macOS 上已完成 Swift 源码的语法检查、工程和资源检查，并实测共用的配对、证书校验、WSS、采音图、重采样代码和 Cloudflare 通道。当前构建环境没有 iOS SDK 和 Apple 签名身份，尚未完成 iOS 编译、签名和真机验证。

[声桥主页](https://github.com/zxh111222/AirMic) · [GPL-3.0-only](AirMic/Licenses/GPL-3.0.txt) · [第三方许可](AirMic/Licenses/)
