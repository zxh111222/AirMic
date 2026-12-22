import UIKit
import AVFoundation
import WebKit

@main final class AppDelegate: UIResponder, UIApplicationDelegate {
    func application(_ application: UIApplication, configurationForConnecting session: UISceneSession,
                     options: UIScene.ConnectionOptions) -> UISceneConfiguration {
        let config = UISceneConfiguration(name: "AirMic", sessionRole: session.role)
        config.delegateClass = SceneDelegate.self
        return config
    }
}

final class SceneDelegate: UIResponder, UIWindowSceneDelegate {
    var window: UIWindow?
    func scene(_ scene: UIScene, willConnectTo session: UISceneSession, options: UIScene.ConnectionOptions) {
        guard let scene = scene as? UIWindowScene else { return }
        let window = UIWindow(windowScene: scene)
        window.rootViewController = MicrophoneScreen()
        window.overrideUserInterfaceStyle = .light
        window.tintColor = UIColor(red: 201/255, green: 40/255, blue: 101/255, alpha: 1)
        window.makeKeyAndVisible()
        self.window = window
    }
    func sceneDidBecomeActive(_ scene: UIScene) {
        (window?.rootViewController as? MicrophoneScreen)?.refresh()
    }
    func sceneDidDisconnect(_ scene: UIScene) {
        (window?.rootViewController as? MicrophoneScreen)?.stop()
    }
}

private final class Commands: NSObject, WKScriptMessageHandler {
    weak var screen: MicrophoneScreen?
    func userContentController(_ userContentController: WKUserContentController, didReceive message: WKScriptMessage) {
        guard message.name == "airmic", message.frameInfo.isMainFrame,
              let request = message.body as? [String: Any], let url = message.webView?.url else { return }
        screen?.command(request, from: url)
    }
}

/// Only application-bundled web assets can talk to the native bridge.
/// The microphone, camera, credentials and networking are all native.
final class MicrophoneScreen: UIViewController, WKNavigationDelegate {
    private var web: WKWebView!
    private var pageURL: URL?
    private var loaded = false
    private let capture = Capture()
    private var target: Pairing?
    private var link: AirLink?
    private var asking: UUID?
    private var mode = "voice"
    private var host = ""
    private var since: Int64 = 0
    private var paused = false
    private var muted = false
    private var rtt = 0
    private var hint: String?
    private var level: Float = 0
    private var blocks = 0
    private var lastFrame = ContinuousClock.now
    private var watchdog: Timer?
    private var active: Bool { viewIfLoaded?.window?.windowScene?.activationState == .foregroundActive }
    override var preferredStatusBarStyle: UIStatusBarStyle { .darkContent }

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = UIColor(red: 1, green: 251/255, blue: 253/255, alpha: 1)
        let config = WKWebViewConfiguration()
        config.preferences.javaScriptCanOpenWindowsAutomatically = false
        let handler = Commands()
        handler.screen = self
        config.userContentController.add(handler, name: "airmic")
        web = WKWebView(frame: view.bounds, configuration: config)
        web.navigationDelegate = self
        web.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        web.isOpaque = false
        web.backgroundColor = .clear
        web.scrollView.backgroundColor = .clear
        web.scrollView.contentInsetAdjustmentBehavior = .never
        web.scrollView.bounces = false
        web.allowsBackForwardNavigationGestures = false
        view.addSubview(web)
        guard let page = Bundle.main.url(forResource: "sender", withExtension: "html", subdirectory: "Web") else {
            let label = UILabel(frame: view.bounds)
            label.text = "未找到内置界面，请重新安装声桥。"
            label.textAlignment = .center
            view.addSubview(label)
            return
        }
        pageURL = page
        web.loadFileURL(page, allowingReadAccessTo: page.deletingLastPathComponent())
        capture.onPacket = { [weak self] packet, peak in
            guard let self, let link = self.link, link.ready, !self.paused else { return }
            self.lastFrame = .now
            link.upload(packet)
            self.level = max(self.level, peak)
            self.blocks += 1
            if self.blocks % 3 == 0 {
                self.emit(["type": "level", "peak": self.level])
                self.level = 0
            }
        }
        let nc = NotificationCenter.default
        nc.addObserver(self, selector: #selector(interruption(_:)), name: AVAudioSession.interruptionNotification, object: nil)
        nc.addObserver(self, selector: #selector(routeDidChange(_:)), name: AVAudioSession.routeChangeNotification, object: nil)
        nc.addObserver(self, selector: #selector(mediaReset), name: AVAudioSession.mediaServicesWereResetNotification, object: nil)
    }

    private func isPage(_ url: URL?) -> Bool {
        guard let pageURL, let url, url.isFileURL else { return false }
        return url.standardizedFileURL.path == pageURL.standardizedFileURL.path
    }
    func webView(_ webView: WKWebView, decidePolicyFor action: WKNavigationAction,
                 decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
        decisionHandler(isPage(action.request.url) && action.targetFrame?.isMainFrame == true ? .allow : .cancel)
    }
    func webViewWebContentProcessDidTerminate(_ webView: WKWebView) {
        loaded = false
        if let url = pageURL { webView.loadFileURL(url, allowingReadAccessTo: url.deletingLastPathComponent()) }
    }

    private func emit(_ body: [String: Any]) {
        guard loaded, active, isPage(web.url),
              let data = try? JSONSerialization.data(withJSONObject: body),
              let value = String(data: data, encoding: .utf8) else { return }
        web.evaluateJavaScript("window.airmicReceive(\(value))", completionHandler: nil)
    }
    func refresh() {
        guard loaded, active else { return }
        if let link, link.ready {
            emit(["type":"ready", "mode":mode, "host":host, "address":target?.address ?? "",
                  "paused":paused, "muted":muted, "since":since])
            emit(["type":"status", "muted":muted, "rtt":rtt])
        } else if asking != nil || link != nil {
            emit(["type":"joining"])
        } else {
            emit(["type":"paired", "address":target?.address ?? ""])
            if let hint {
                emit(["type":"error", "message":hint])
                self.hint = nil
            }
        }
    }
    func command(_ msg: [String: Any], from url: URL) {
        guard isPage(url), let type = msg["type"] as? String else { return }
        if type == "init" { loaded = true; refresh(); return }
        guard active else { return }
        switch type {
        case "scan" where link == nil: scan()
        case "link" where link == nil: pair(msg["link"] as? String ?? "")
        case "forget" where link == nil: target = nil; hint = nil; refresh()
        case "start" where link == nil && asking == nil:
            mode = msg["mode"] as? String == "raw" ? "raw" : "voice"
            askForAudio()
        case "pause": pause(msg["value"] as? Bool ?? true)
        case "stop": stop()
        default: break
        }
    }
    private func pair(_ raw: String) {
        do {
            target = try Pairing(raw)
            hint = nil
            refresh()
        } catch {
            if active { emit(["type":"error", "message":error.localizedDescription]) }
            else { hint = error.localizedDescription }
        }
    }

    private func askForAudio() {
        guard let target else { stop("请先扫码或粘贴配对链接。"); return }
        let id = UUID()
        asking = id
        hint = nil
        let result: (Bool) -> Void = { [weak self] granted in
            DispatchQueue.main.async {
                guard let self, self.asking == id else { return }
                self.asking = nil
                if granted { self.connect(target) }
                else { self.stop("请在系统设置中允许声桥使用麦克风。") }
            }
        }
        if #available(iOS 17.0, *) {
            AVAudioApplication.requestRecordPermission(completionHandler: result)
        } else {
            AVAudioSession.sharedInstance().requestRecordPermission(result)
        }
    }

    private func connect(_ peer: Pairing) {
        let name = UIDevice.current.userInterfaceIdiom == .pad ? "iPad" : "iPhone"
        let wire = AirLink(pairing: peer, name: name, voice: mode == "voice")
        self.link = wire
        wire.onReady = { [weak self, weak wire] host, muted in
            guard let self, self.link === wire else { return }
            self.host = host
            self.muted = muted
            self.since = Int64(Date().timeIntervalSince1970 * 1000)
            self.paused = false
            self.beginCapture()
        }
        wire.onStatus = { [weak self, weak wire] delay, muted in
            guard let self, self.link === wire else { return }
            self.muted = muted
            self.rtt = delay
            self.emit(["type":"status", "rtt":delay, "muted":muted])
        }
        wire.onError = { [weak self, weak wire] error in
            guard let self, self.link === wire else { return }
            self.stop(error)
        }
        wire.start()
        refresh()
    }
    private func beginCapture() {
        do {
            try capture.start(voice: mode == "voice")
            lastFrame = .now
            watchdog?.invalidate()
            watchdog = Timer.scheduledTimer(withTimeInterval: 1.2, repeats: true) { [weak self] _ in
                guard let self, !self.paused, self.link?.ready == true else { return }
                if self.lastFrame.duration(to: .now) > .milliseconds(4500) {
                    self.stop("麦克风采集中断，请重新开始传音。")
                }
            }
            refresh()
        } catch { stop("无法使用麦克风，请检查是否正在通话或设备已断开。") }
    }
    private func pause(_ value: Bool) {
        guard let link, link.ready, paused != value else { return }
        paused = value
        link.pause(value)
        level = 0
        if value {
            watchdog?.invalidate()
            capture.stop()
            emit(["type":"pause", "value":true])
        } else { beginCapture() }
    }
    func stop(_ message: String? = nil) {
        asking = nil
        watchdog?.invalidate()
        watchdog = nil
        let old = link
        link = nil
        capture.stop()
        old?.close()
        paused = false
        muted = false
        level = 0
        rtt = 0
        blocks = 0
        since = 0
        host = ""
        if active && loaded {
            emit(["type":"stopped", "message":message ?? ""])
        } else { hint = message }
    }
    @objc private func interruption(_ note: Notification) {
        guard let reason = note.userInfo?[AVAudioSessionInterruptionTypeKey] as? UInt,
              AVAudioSession.InterruptionType(rawValue: reason) == .began else { return }
        DispatchQueue.main.async { [weak self] in
            guard let self, self.link != nil else { return }
            self.stop("系统中断了麦克风，请在通话结束后重试。")
        }
    }
    @objc private func routeDidChange(_ note: Notification) {
        guard let code = note.userInfo?[AVAudioSessionRouteChangeReasonKey] as? UInt,
              AVAudioSession.RouteChangeReason(rawValue: code) == .oldDeviceUnavailable else { return }
        DispatchQueue.main.async { [weak self] in
            guard let self, self.link?.ready == true, !self.paused else { return }
            self.stop("麦克风设备已断开，请重新开始。")
        }
    }
    @objc private func mediaReset() {
        DispatchQueue.main.async { [weak self] in
            if self?.link != nil { self?.stop("系统音频已重置，请重新开始。") }
        }
    }
    private func scan() {
        guard presentedViewController == nil else { return }
        AVCaptureDevice.requestAccess(for: .video) { [weak self] granted in
            DispatchQueue.main.async {
                guard let self else { return }
                guard granted else { self.stop("请允许相机权限，或粘贴配对链接。"); return }
                let screen = QRScanner()
                screen.modalPresentationStyle = .fullScreen
                screen.completion = { [weak self] value, error in
                    if let value { self?.pair(value) }
                    else if let error { self?.stop(error) }
                }
                self.present(screen, animated: true)
            }
        }
    }
}
