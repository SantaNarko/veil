import Foundation
import NetworkExtension

/// Keeps the list of VPN servers (stored by iOS as VPN profiles) and the connection state.
@MainActor
final class TunnelStore: ObservableObject {
    @Published var managers: [NETunnelProviderManager] = []
    @Published var selectedID: String? = UserDefaults.standard.string(forKey: "selected")
    @Published var status: NEVPNStatus = .disconnected
    @Published var connectedSince: Date?
    @Published var rx: UInt64 = 0
    @Published var tx: UInt64 = 0
    @Published var lastHandshake: Date?
    @Published var error: String?
    @Published var downSpeed: Double = 0
    @Published var upSpeed: Double = 0

    private var observer: NSObjectProtocol?
    private var timer: Timer?
    private var lastSample: (Date, UInt64, UInt64)?

    init() {
        observer = NotificationCenter.default.addObserver(forName: .NEVPNStatusDidChange, object: nil, queue: .main) { [weak self] _ in
            Task { @MainActor in self?.refreshStatus() }
        }
        timer = Timer.scheduledTimer(withTimeInterval: 1, repeats: true) { [weak self] _ in
            Task { @MainActor in self?.poll() }
        }
        Task { await reload() }
    }

    var selected: NETunnelProviderManager? {
        managers.first { id(of: $0) == selectedID } ?? managers.first
    }

    func id(of m: NETunnelProviderManager) -> String {
        (m.protocolConfiguration as? NETunnelProviderProtocol)?.providerConfiguration?["id"] as? String ?? m.localizedDescription ?? ""
    }

    func config(of m: NETunnelProviderManager) -> WGConfig? {
        guard let text = (m.protocolConfiguration as? NETunnelProviderProtocol)?.providerConfiguration?[Veil.configKey] as? String else { return nil }
        return try? WGConfig.parse(text)
    }

    func reload() async {
        do {
            let list = try await NETunnelProviderManager.loadAllFromPreferences()
            managers = list.sorted { ($0.localizedDescription ?? "") < ($1.localizedDescription ?? "") }
        } catch {
            self.error = error.localizedDescription
        }
        refreshStatus()
    }

    func add(name: String, text: String) async throws {
        let parsed = try WGConfig.parse(text)
        let m = NETunnelProviderManager()
        let proto = NETunnelProviderProtocol()
        proto.providerBundleIdentifier = Veil.providerBundleID
        proto.serverAddress = parsed.peers.first?.endpoint ?? "Veil"
        let newID = UUID().uuidString
        proto.providerConfiguration = [Veil.configKey: text, "id": newID]
        m.protocolConfiguration = proto
        m.localizedDescription = name.isEmpty ? (parsed.endpointHost.isEmpty ? "Veil" : parsed.endpointHost) : name
        m.isEnabled = true
        try await m.saveToPreferences()
        select(newID)
        await reload()
    }

    func remove(_ m: NETunnelProviderManager) async {
        if m.connection.status != .disconnected { m.connection.stopVPNTunnel() }
        try? await m.removeFromPreferences()
        await reload()
    }

    func rename(_ m: NETunnelProviderManager, to name: String) async {
        let n = name.trimmingCharacters(in: .whitespaces)
        guard !n.isEmpty else { return }
        m.localizedDescription = n
        try? await m.saveToPreferences()
        await reload()
    }

    func select(_ id: String) {
        selectedID = id
        UserDefaults.standard.set(id, forKey: "selected")
        refreshStatus()
    }

    func toggle() async {
        guard let m = selected else { return }
        error = nil
        if m.connection.status == .connected || m.connection.status == .connecting || m.connection.status == .reasserting {
            m.connection.stopVPNTunnel()
            return
        }
        // only one VPN profile can be on at a time
        for other in managers where other !== m && other.connection.status != .disconnected { other.connection.stopVPNTunnel() }
        do {
            if !m.isEnabled {
                m.isEnabled = true
                try await m.saveToPreferences()
                try await m.loadFromPreferences()
            }
            try m.connection.startVPNTunnel()
        } catch {
            self.error = error.localizedDescription + "\n" + L("A VPN app must be signed with an Apple Developer account to connect.", "Kad VPN prisijungtų, programėlė turi būti pasirašyta Apple Developer paskyra.")
        }
    }

    func refreshStatus() {
        let m = selected
        status = m?.connection.status ?? .disconnected
        connectedSince = status == .connected ? m?.connection.connectedDate : nil
        if status == .disconnected { rx = 0; tx = 0; lastSample = nil; downSpeed = 0; upSpeed = 0 }
    }

    private func poll() {
        refreshStatus()
        guard status == .connected, let session = selected?.connection as? NETunnelProviderSession else { return }
        try? session.sendProviderMessage(Data([0])) { [weak self] data in
            guard let data = data, let text = String(data: data, encoding: .utf8) else { return }
            var r: UInt64 = 0, t: UInt64 = 0, hs: TimeInterval = 0
            for line in text.split(separator: "\n") {
                let parts = line.split(separator: "=", maxSplits: 1)
                guard parts.count == 2 else { continue }
                switch parts[0] {
                case "rx_bytes": r += UInt64(parts[1]) ?? 0
                case "tx_bytes": t += UInt64(parts[1]) ?? 0
                case "last_handshake_time_sec": hs = max(hs, TimeInterval(parts[1]) ?? 0)
                default: break
                }
            }
            Task { @MainActor in
                guard let self = self else { return }
                let now = Date()
                if let (d, pr, pt) = self.lastSample, now.timeIntervalSince(d) > 0.2 {
                    let dt = now.timeIntervalSince(d)
                    self.downSpeed = Double(r &- pr) / dt
                    self.upSpeed = Double(t &- pt) / dt
                }
                self.lastSample = (now, r, t)
                self.rx = r
                self.tx = t
                self.lastHandshake = hs > 0 ? Date(timeIntervalSince1970: hs) : nil
            }
        }
    }
}

func formatBytes(_ n: Double) -> String {
    let units = ["B", "KB", "MB", "GB", "TB"]
    var v = n, i = 0
    while v >= 1024 && i < units.count - 1 { v /= 1024; i += 1 }
    return i == 0 ? "\(Int(v)) B" : String(format: v < 10 ? "%.1f %@" : "%.0f %@", v, units[i])
}
