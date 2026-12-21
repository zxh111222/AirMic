import Foundation

/// Session callbacks, controls and writes all run on the main queue. Audio
/// processing happens in the capture tap. The small send window bounds
/// latency if uplink throughput drops below realtime.
final class AirLink: NSObject, URLSessionWebSocketDelegate, @unchecked Sendable {
    private let peer: Pairing
    private let name: String
    private var client: URLSession?
    private var wire: URLSessionWebSocketTask?
    private var timer: DispatchSourceTimer?
    private var lastAck: Int64 = 0
    private var rtt = 0
    private var inFlight = 0
    private var stopped = false
    private(set) var ready = false
    var onReady: ((String, Bool) -> Void)?
    var onStatus: ((Int, Bool) -> Void)?
    var onError: ((String) -> Void)?
    private let startTime = ContinuousClock.now
    private var now: Int64 {
        let elapsed = startTime.duration(to: .now).components
        return elapsed.seconds * 1000 + elapsed.attoseconds / 1_000_000_000_000_000
    }

    init(pairing: Pairing, name: String) {
        self.peer = pairing
        self.name = name
    }

    func start() {
        guard client == nil && !stopped else { return }
        let config = URLSessionConfiguration.ephemeral
        config.httpShouldSetCookies = false
        config.urlCache = nil
        config.urlCredentialStorage = nil
        config.timeoutIntervalForRequest = 10
        config.timeoutIntervalForResource = 24 * 60 * 60
        config.waitsForConnectivity = false
        config.tlsMinimumSupportedProtocolVersion = .TLSv12
        let session = URLSession(configuration: config, delegate: self, delegateQueue: .main)
        client = session
        let socket = session.webSocketTask(with: peer.socket)
        socket.maximumMessageSize = 4096
        wire = socket
        lastAck = now
        socket.resume()
        let tick = DispatchSource.makeTimerSource(queue: .main)
        tick.schedule(deadline: .now() + 1.8, repeating: 1.8)
        tick.setEventHandler { [weak self] in self?.heartbeat() }
        tick.resume()
        timer = tick
    }

    func urlSession(_ session: URLSession, didReceive challenge: URLAuthenticationChallenge,
                    completionHandler: @escaping (URLSession.AuthChallengeDisposition, URLCredential?) -> Void) {
        let space = challenge.protectionSpace
        guard !stopped,
              space.authenticationMethod == NSURLAuthenticationMethodServerTrust,
              space.host == peer.host, space.port == peer.socket.port,
              let trust = space.serverTrust, peer.accepts(trust) else {
            completionHandler(.cancelAuthenticationChallenge, nil)
            fail("证书或地址不匹配，请重新扫描接收端二维码。")
            return
        }
        completionHandler(.useCredential, URLCredential(trust: trust))
    }

    func urlSession(_ session: URLSession, task: URLSessionTask,
                    willPerformHTTPRedirection response: HTTPURLResponse,
                    newRequest request: URLRequest,
                    completionHandler: @escaping (URLRequest?) -> Void) {
        completionHandler(nil)
    }
    func urlSession(_ session: URLSession, webSocketTask: URLSessionWebSocketTask, didOpenWithProtocol protocolName: String?) {
        guard !stopped else { return }
        send(["type": "hello", "token": peer.token, "name": name])
        listen()
    }
    func urlSession(_ session: URLSession, task: URLSessionTask, didCompleteWithError error: Error?) {
        if error != nil { fail("未能连接。请检查本地网络权限、接收端和 Tailscale。") }
    }
    func urlSession(_ session: URLSession, webSocketTask: URLSessionWebSocketTask,
                    didCloseWith closeCode: URLSessionWebSocketTask.CloseCode, reason: Data?) {
        fail("接收端已断开，请重新连接。")
    }
    private func listen() {
        guard !stopped else { return }
        wire?.receive { [weak self] result in
            DispatchQueue.main.async { [weak self] in
                guard let self, !self.stopped else { return }
                guard case .success(.string(let value)) = result,
                      let body = try? JSONSerialization.jsonObject(with: Data(value.utf8)) as? [String: Any],
                      let type = body["type"] as? String else {
                    self.fail("连接已结束，请检查网络后重试。")
                    return
                }
                self.lastAck = self.now
                let muted = body["muted"] as? Bool ?? false
                switch type {
                case "ready" where !self.ready:
                    self.ready = true
                    self.onReady?(body["host"] as? String ?? self.peer.address, muted)
                case "pong":
                    let time = (body["time"] as? NSNumber)?.int64Value ?? self.lastAck
                    self.rtt = Int(max(0, min(60000, self.lastAck - time)))
                    self.onStatus?(self.rtt, muted)
                case "error":
                    self.fail(body["error"] as? String ?? "接收端拒绝了连接，请重新扫码。")
                default:
                    self.fail("接收端版本不兼容。")
                }
                self.listen()
            }
        }
    }

    private func heartbeat() {
        if stopped { return }
        if now - lastAck > 7500 {
            fail("连接超时，请检查网络或 Tailscale。")
        } else if ready {
            send(["type": "ping", "time": now, "rtt": rtt])
        }
    }
    private func send(_ object: [String: Any]) {
        guard !stopped, let bytes = try? JSONSerialization.data(withJSONObject: object),
              let line = String(data: bytes, encoding: .utf8) else { return }
        wire?.send(.string(line)) { [weak self] error in
            if error != nil {
                DispatchQueue.main.async { [weak self] in self?.fail("连接已断开。") }
            }
        }
    }
    func pause(_ paused: Bool) {
        if ready { send(["type": paused ? "pause" : "resume"]) }
    }

    func upload(_ packet: Data) {
        guard !stopped, ready, inFlight < 8, packet.count == 1920, let wire else { return }
        inFlight += 1
        wire.send(.data(packet)) { [weak self] error in
            DispatchQueue.main.async { [weak self] in
                guard let self else { return }
                self.inFlight -= 1
                if error != nil { self.fail("音频发送失败，请检查网络。") }
            }
        }
    }

    private func fail(_ reason: String) {
        guard !stopped else { return }
        close()
        onError?(reason)
    }
    func close() {
        guard !stopped else { return }
        stopped = true
        timer?.cancel()
        timer = nil
        let socket = wire
        let session = client
        wire = nil
        client = nil
        if ready, let socket {
            ready = false
            socket.send(.string(#"{"type":"stop"}"#)) { _ in
                socket.cancel(with: .normalClosure, reason: nil)
                session?.finishTasksAndInvalidate()
            }
            DispatchQueue.main.asyncAfter(deadline: .now() + 1) { session?.invalidateAndCancel() }
        } else {
            socket?.cancel(with: .goingAway, reason: nil)
            session?.invalidateAndCancel()
        }
    }
}
