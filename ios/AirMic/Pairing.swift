import Foundation
import CryptoKit
import Security

struct BridgeError: LocalizedError {
    let message: String
    init(_ message: String) { self.message = message }
    var errorDescription: String? { message }
}

/// The QR contains a private IPv4 address, a short-lived pairing token
/// and the digest of this receiver's exact certificate. Nothing goes to disk.
struct Pairing: Sendable {
    let address: String
    let host: String
    let token: String
    let pin: Data
    let socket: URL

    init(_ input: String) throws {
        let link = input.trimmingCharacters(in: .whitespacesAndNewlines)
        let invalid = BridgeError("请扫描声桥配对码，或粘贴接收端的完整链接。")
        guard link.utf8.count <= 220,
              let fields = URLComponents(string: link), fields.scheme == "https",
              let ip = fields.host, let port = fields.port, (1024...65535).contains(port),
              let fragment = fields.fragment,
              link == "https://\(ip):\(port)/#\(fragment)",
              fragment.range(of: #"^[a-zA-Z0-9_-]{22}\.[a-zA-Z0-9_-]{43}$"#, options: .regularExpression) != nil,
              let url = URL(string: "wss://\(ip):\(port)/audio") else { throw invalid }
        let octets = ip.split(separator: ".", omittingEmptySubsequences: false).compactMap { UInt8($0) }
        guard octets.count == 4, octets.map({ String($0) }).joined(separator: ".") == ip else { throw invalid }
        let a = octets[0], b = octets[1], c = octets[2]
        let tail = a == 100 && (64...127).contains(b) &&
            !(b == 100 && (c == 0 || c == 100)) && !(b == 115 && (c == 92 || c == 93))
        guard a == 10 || (a == 192 && b == 168) || (a == 172 && (16...31).contains(b)) ||
                (a == 169 && b == 254) || tail else {
            throw BridgeError("仅支持局域网或 Tailscale 专用网络地址。")
        }
        let parts = fragment.split(separator: ".")
        let base64 = String(parts[1]).replacingOccurrences(of: "-", with: "+")
            .replacingOccurrences(of: "_", with: "/") + "="
        guard let hash = Data(base64Encoded: base64), hash.count == 32 else { throw invalid }
        address = "\(ip):\(port)"
        host = ip
        token = String(parts[0])
        pin = hash
        socket = url
    }

    func accepts(_ trust: SecTrust) -> Bool {
        guard let chain = SecTrustCopyCertificateChain(trust) as? [SecCertificate],
              let leaf = chain.first else { return false }
        let bytes = SecCertificateCopyData(leaf) as Data
        guard Data(SHA256.hash(data: bytes)) == pin else { return false }
        // Limit this single evaluation to the scanned leaf and the IP on
        // the QR. Do not install a profile or edit the device trust store.
        let policy = SecPolicyCreateSSL(true, host as CFString)
        guard SecTrustSetPolicies(trust, policy) == errSecSuccess,
              SecTrustSetAnchorCertificates(trust, [leaf] as CFArray) == errSecSuccess,
              SecTrustSetAnchorCertificatesOnly(trust, true) == errSecSuccess,
              SecTrustSetNetworkFetchAllowed(trust, false) == errSecSuccess else { return false }
        return SecTrustEvaluateWithError(trust, nil)
    }
}
