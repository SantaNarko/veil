import Foundation

/// A WireGuard config in the usual wg-quick text format, parsed without any WireGuard library
/// so both the app and the tunnel extension can use it.
struct WGConfig {
    struct Peer {
        var publicKey = ""
        var presharedKey: String?
        var endpoint: String?
        var allowedIPs: [String] = []
        var keepalive: UInt16?
    }
    var privateKey = ""
    var addresses: [String] = []
    var dns: [String] = []
    var mtu: UInt16?
    var listenPort: UInt16?
    var peers: [Peer] = []

    enum ParseError: LocalizedError {
        case notWireGuard, missing(String), bad(String)
        var errorDescription: String? {
            switch self {
            case .notWireGuard: return L("This is not a WireGuard config.", "Tai ne WireGuard konfigūracija.")
            case .missing(let k): return L("The config has no \(k).", "Konfigūracijoje nėra \(k).")
            case .bad(let k): return L("This value is not valid: \(k)", "Netinkama reikšmė: \(k)")
            }
        }
    }

    static func isBase64Key(_ s: String) -> Bool {
        guard let d = Data(base64Encoded: s) else { return false }
        return d.count == 32
    }

    static func parse(_ text: String) throws -> WGConfig {
        guard text.range(of: "[Interface]", options: .caseInsensitive) != nil,
              text.range(of: "[Peer]", options: .caseInsensitive) != nil else { throw ParseError.notWireGuard }
        var c = WGConfig()
        var section = ""
        for raw in text.components(separatedBy: .newlines) {
            var line = raw
            if let hash = line.firstIndex(of: "#") { line = String(line[..<hash]) }
            line = line.trimmingCharacters(in: .whitespaces)
            if line.isEmpty { continue }
            if line.hasPrefix("[") {
                section = line.lowercased()
                if section == "[peer]" { c.peers.append(Peer()) }
                continue
            }
            guard let eq = line.firstIndex(of: "=") else { continue }
            let key = line[..<eq].trimmingCharacters(in: .whitespaces).lowercased()
            let value = line[line.index(after: eq)...].trimmingCharacters(in: .whitespaces)
            let list = value.split(separator: ",").map { $0.trimmingCharacters(in: .whitespaces) }.filter { !$0.isEmpty }
            if section == "[interface]" {
                switch key {
                case "privatekey": guard isBase64Key(value) else { throw ParseError.bad("PrivateKey") }; c.privateKey = value
                case "address": c.addresses += list
                case "dns": c.dns += list
                case "mtu": c.mtu = UInt16(value)
                case "listenport": c.listenPort = UInt16(value)
                default: break
                }
            } else if section == "[peer]", !c.peers.isEmpty {
                let i = c.peers.count - 1
                switch key {
                case "publickey": guard isBase64Key(value) else { throw ParseError.bad("PublicKey") }; c.peers[i].publicKey = value
                case "presharedkey": guard isBase64Key(value) else { throw ParseError.bad("PresharedKey") }; c.peers[i].presharedKey = value
                case "endpoint": c.peers[i].endpoint = value
                case "allowedips": c.peers[i].allowedIPs += list
                case "persistentkeepalive": c.peers[i].keepalive = UInt16(value)
                default: break
                }
            }
        }
        if c.privateKey.isEmpty { throw ParseError.missing("PrivateKey") }
        if c.addresses.isEmpty { throw ParseError.missing("Address") }
        if c.peers.isEmpty || c.peers[0].publicKey.isEmpty { throw ParseError.missing("[Peer] PublicKey") }
        if c.peers[0].endpoint == nil { throw ParseError.missing("Endpoint") }
        for i in c.peers.indices where c.peers[i].allowedIPs.isEmpty { c.peers[i].allowedIPs = ["0.0.0.0/0"] }
        return c
    }

    var endpointHost: String {
        guard let e = peers.first?.endpoint else { return "" }
        if e.hasPrefix("["), let close = e.firstIndex(of: "]") { return String(e[e.index(after: e.startIndex)..<close]) }
        return e.split(separator: ":").dropLast().joined(separator: ":")
    }
}

/// Simple two-language strings (Lithuanian when the phone is set to Lithuanian).
func L(_ en: String, _ lt: String) -> String {
    let lang = Locale.preferredLanguages.first ?? "en"
    return lang.hasPrefix("lt") ? lt : en
}

enum Veil {
    static let providerBundleID = "com.santanarko.veil.tunnel"
    static let configKey = "wgQuickConfig"
}
