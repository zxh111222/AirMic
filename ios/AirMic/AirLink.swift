import Foundation
import CryptoKit

/// WSS plus the authenticated AirMic channel. Sequence numbers are advanced
/// only on the main queue, in the exact order fragments are put on the wire.
private final class CloudChannel {
    private let key: SymmetricKey
    private let client: Data
    private var sent: UInt64 = 0
    private var received: UInt64 = 0
    private let invalid = BridgeError("无法验证配对链接，请重新扫描接收端二维码。")

    init(secret: Data, host: String, challenge: Data) throws {
        guard challenge.count == 16 else { throw BridgeError("配对请求无效。") }
        client = SymmetricKey(size: .bits128).withUnsafeBytes { Data($0) }
        key = HKDF<SHA256>.deriveKey(inputKeyMaterial: SymmetricKey(data: secret),
                                     salt: challenge + client,
                                     info: Data("AirMic Tunnel v1/\(host)".utf8), outputByteCount: 32)
    }

    private func nonce(side: UInt8, index: UInt64) throws -> AES.GCM.Nonce {
        guard index < 1 << 31 else { throw invalid }
        var data = Data([0, 0, 0, side])
        withUnsafeBytes(of: index.bigEndian) { data.append(contentsOf: $0) }
        return try AES.GCM.Nonce(data: data)
    }

    func seal(_ value: Data, audio: Bool = false) throws -> Data {
        let iv = try nonce(side: 1, index: sent)
        let kind: UInt8 = audio ? (value.count == 640 ? 3 : 2) : 1
        let box = try AES.GCM.seal(Data([kind]) + value, using: key, nonce: iv)
        let prefix = sent == 0 ? client : Data()
        sent += 1
        return prefix + box.ciphertext + box.tag
    }

    func open(_ data: Data) throws -> Data {
        guard data.count >= 17 else { throw invalid }
        let box = try AES.GCM.SealedBox(nonce: nonce(side: 2, index: received),
                                        ciphertext: data.dropLast(16), tag: data.suffix(16))
        let plain = try AES.GCM.open(box, using: key)
        guard plain.first == 1 else { throw invalid }
        received += 1
        return Data(plain.dropFirst())
    }
}

/// Session callbacks, controls and writes all run on the main queue. Audio
/// processing happens in the capture tap. The small send window bounds
/// latency if uplink throughput drops below realtime.
final class AirLink: NSObject, URLSessionWebSocketDelegate, @unchecked Sendable {
    private let peer: Pairing
    private let name: String
    private var client: URLSession?
    private var wire: URLSessionWebSocketTask?
    private var channel: CloudChannel?
    private let speech: Speech16?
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

    init(pairing: Pairing, name: String, voice: Bool = false) {
        self.peer = pairing
        self.name = name
        self.speech = voice && pairing.cloudKey != nil ? Speech16() : nil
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
        if peer.cloudKey != nil {
            guard !stopped, space.authenticationMethod == NSURLAuthenticationMethodServerTrust,
                  space.host == peer.host, space.port == 443 else {
                completionHandler(.cancelAuthenticationChallenge, nil)
                return
            }
            completionHandler(.performDefaultHandling, nil)
            return
        }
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
        if peer.cloudKey == nil { send(["type": "hello", "token": peer.token, "name": name]) }
        listen()
    }
    func urlSession(_ session: URLSession, task: URLSessionTask, didCompleteWithError error: Error?) {
        if error != nil { fail("未能连接。请检查网络、接收端和配对链接。") }
    }
    func urlSession(_ session: URLSession, webSocketTask: URLSessionWebSocketTask,
                    didCloseWith closeCode: URLSessionWebSocketTask.CloseCode, reason: Data?) {
        fail(peer.cloudKey != nil && !ready ? "配对链接已失效，请重新扫描接收端二维码。" : "接收端已断开，请重新连接。")
    }
    private func listen() {
        guard !stopped else { return }
        wire?.receive { [weak self] result in
            DispatchQueue.main.async { [weak self] in
                guard let self, !self.stopped else { return }
                let payload: Data
                if let key = self.peer.cloudKey {
                    guard case .success(.data(let bytes)) = result else {
                        self.fail(self.ready ? "网络连接已中断，请重试。" : "配对链接已失效，请重新扫描接收端二维码。")
                        return
                    }
                    do {
                        if let channel = self.channel {
                            payload = try channel.open(bytes)
                        } else {
                            self.channel = try CloudChannel(secret: key, host: self.peer.host, challenge: bytes)
                            self.send(["type": "hello", "name": self.name])
                            self.listen()
                            return
                        }
                    } catch {
                        self.fail("未能验证配对链接，请重新扫描接收端二维码。")
                        return
                    }
                } else if case .success(.string(let value)) = result {
                    payload = Data(value.utf8)
                } else {
                    self.fail("连接已结束，请检查网络后重试。")
                    return
                }
                guard let body = try? JSONSerialization.jsonObject(with: payload) as? [String: Any],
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
        if now - lastAck > (ready ? 7500 : 13000) {
            fail("连接超时，请检查网络和接收端。")
        } else if ready {
            send(["type": "ping", "time": now, "rtt": rtt])
        }
    }
    private func message(_ bytes: Data, audio: Bool = false) throws -> URLSessionWebSocketTask.Message {
        if let channel { return .data(try channel.seal(bytes, audio: audio)) }
        guard peer.cloudKey == nil else { throw BridgeError("加密连接尚未就绪。") }
        return audio ? .data(bytes) : .string(String(decoding: bytes, as: UTF8.self))
    }
    private func send(_ object: [String: Any]) {
        guard !stopped else { return }
        guard let bytes = try? JSONSerialization.data(withJSONObject: object),
              let frame = try? message(bytes) else { fail("控制消息加密失败。"); return }
        wire?.send(frame) { [weak self] error in
            if error != nil {
                DispatchQueue.main.async { [weak self] in self?.fail("连接已断开。") }
            }
        }
    }
    func pause(_ paused: Bool) {
        speech?.reset()
        if ready { send(["type": paused ? "pause" : "resume"]) }
    }

    func upload(_ packet: Data) {
        guard !stopped, ready, inFlight < 8, packet.count == 1920, let wire else { return }
        guard let frame = try? message(speech?.convert(packet) ?? packet, audio: true) else { fail("音频加密失败。"); return }
        inFlight += 1
        wire.send(frame) { [weak self] error in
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
        if ready, let socket, let frame = try? message(Data(#"{"type":"stop"}"#.utf8)) {
            ready = false
            socket.send(frame) { _ in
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
