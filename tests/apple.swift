import Foundation

// macOS harness for the unmodified Swift code in the iPhone app.
// Pass an ephemeral pairing link on standard input. No microphone is used.
@main enum AppleSmoke {
    private static var live: AirLink?
    private static var tick: DispatchSourceTimer?
    private static var pong = false
    private static func die(_ message: String) -> Never {
        fputs("ERROR \(message)\n", stderr)
        exit(1)
    }
    static func main() throws {
        guard let link = readLine() else { die("missing pairing link") }
        let peer = try Pairing(link)
        for address in ["127.0.0.1","8.8.8.8","100.128.1.1","100.100.100.100","100.115.92.1","172.32.0.10","192.168.001.01","192.168.1.355","me@example.com"] {
            if (try? Pairing(link.replacingOccurrences(of: peer.host, with: address))) != nil { die("unexpected address \(address)") }
        }
        if peer.cloudKey == nil {
            let remote = try Pairing(link.replacingOccurrences(of: peer.host, with: "100.91.22.33"))
            guard remote.socket.host == "100.91.22.33" else { die("tailnet IP not parsed") }
        } else {
            guard peer.socket.path == "/bridge", peer.socket.port == nil, peer.token.isEmpty else { die("wrong cloud target") }
        }
        for rate in [16000, 44100, 48000, 96000] {
            var packets = 0
            let framer = PCMFramer(inputRate: Double(rate)) { data, peak in
                guard data.count == 1920, peak <= 1, peak > 0.1 else { die("PCM format") }
                packets += 1
            }
            var samples = (0...rate).map { Float(sin(Double($0)*997*2*Double.pi/Double(rate))) }
            samples[42] = 1.2
            samples[53] = -1.2
            samples[72] = Float.nan
            samples.withUnsafeBufferPointer { values in
                for n in stride(from: 0, to: values.count, by: 313) {
                    framer.process(values.baseAddress! + n, frames: min(313,values.count-n))
                }
            }
            guard packets == 50 else { die("resampling \(rate) returned \(packets) frames") }
        }
        print("PASS 16 / 44.1 / 48 / 96 kHz to 50 x 20 ms")
        let fragments = link.split(separator: ".")
        let invalid = String(link.dropLast(43)) + String(fragments.last!.first! == "A" ? "B" : "A") + link.suffix(42)
        let bad = AirLink(pairing: try Pairing(invalid), name: "test")
        bad.onReady = { _,_ in die("accepted incorrect pairing data") }
        bad.onError = { msg in
            guard peer.cloudKey != nil ? msg.contains("配对") : msg.hasPrefix("证书") else { die("unexpected rejection \(msg)") }
            print("PASS rejected changed pairing data")
            sendTest(peer)
        }
        live = bad
        bad.start()
        DispatchQueue.main.asyncAfter(deadline: .now() + 32) { die("Swift WebSocket timeout") }
        RunLoop.main.run()
    }

    private static func sendTest(_ peer: Pairing) {
        let client = AirLink(pairing: peer, name: "iPhone · Swift 测试", voice: CommandLine.arguments.contains("--voice"))
        live = client
        client.onError = { die($0) }
        client.onStatus = { time, _ in
            pong = true
            print("Swift RTT \(time) ms")
        }
        client.onReady = { _,_ in
            print("PASS verified certificate and connected")
            var sent = 0
            let framer = PCMFramer(inputRate: 44100) { data, _ in client.upload(data) }
            let timer = DispatchSource.makeTimerSource(queue: .main)
            tick = timer
            timer.schedule(deadline: .now(), repeating: .milliseconds(20), leeway: .milliseconds(1))
            timer.setEventHandler {
                if sent == 170 { client.pause(true); print("paused") }
                if sent == 192 { client.pause(false); print("resumed") }
                if sent == 260 {
                    guard pong else { die("missing pong") }
                    client.close()
                    timer.cancel()
                    DispatchQueue.main.asyncAfter(deadline: .now() + 0.4) {
                        print("PASS Swift sender 997 Hz / 44.1 kHz → 48 kHz / pause / resume / stop")
                        exit(0)
                    }
                    return
                }
                if sent < 170 || sent >= 192 {
                    let n = sent*882
                    let values = (n..<(n+882)).map { Float(0.06 * sin(Double($0)*997*2*Double.pi/44100)) }
                    values.withUnsafeBufferPointer { framer.process($0.baseAddress!, frames: $0.count) }
                }
                sent += 1
            }
            timer.resume()
        }
        client.start()
    }
}
