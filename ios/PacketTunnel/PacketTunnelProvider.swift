import NetworkExtension
import Network
import WireGuardKit

final class PacketTunnelProvider: NEPacketTunnelProvider {
    private lazy var adapter: WireGuardAdapter = {
        WireGuardAdapter(with: self) { _, message in NSLog("Veil: %@", message) }
    }()

    enum TunnelError: Error { case badConfig(String) }

    override func startTunnel(options: [String: NSObject]?, completionHandler: @escaping (Error?) -> Void) {
        guard let proto = protocolConfiguration as? NETunnelProviderProtocol,
              let text = proto.providerConfiguration?[Veil.configKey] as? String else {
            completionHandler(TunnelError.badConfig("missing config"))
            return
        }
        do {
            let parsed = try WGConfig.parse(text)
            let tunnel = try parsed.tunnelConfiguration(name: proto.serverAddress)
            adapter.start(tunnelConfiguration: tunnel) { error in
                if let error = error { NSLog("Veil: start failed: %@", String(describing: error)) }
                completionHandler(error)
            }
        } catch {
            completionHandler(error)
        }
    }

    override func stopTunnel(with reason: NEProviderStopReason, completionHandler: @escaping () -> Void) {
        adapter.stop { _ in completionHandler() }
    }

    /// The app asks for statistics; we answer with WireGuard's runtime configuration text.
    override func handleAppMessage(_ messageData: Data, completionHandler: ((Data?) -> Void)?) {
        adapter.getRuntimeConfiguration { settings in
            completionHandler?(settings?.data(using: .utf8))
        }
    }
}

extension WGConfig {
    func tunnelConfiguration(name: String?) throws -> TunnelConfiguration {
        guard let key = PrivateKey(base64Key: privateKey) else { throw PacketTunnelProvider.TunnelError.badConfig("PrivateKey") }
        var iface = InterfaceConfiguration(privateKey: key)
        iface.addresses = try addresses.map {
            guard let r = IPAddressRange(from: $0.contains("/") ? $0 : ($0.contains(":") ? "\($0)/128" : "\($0)/32")) else { throw PacketTunnelProvider.TunnelError.badConfig($0) }
            return r
        }
        iface.dns = dns.compactMap { DNSServer(from: $0) }
        iface.mtu = mtu
        iface.listenPort = listenPort
        let wgPeers: [PeerConfiguration] = try peers.map { p in
            guard let pub = PublicKey(base64Key: p.publicKey) else { throw PacketTunnelProvider.TunnelError.badConfig("PublicKey") }
            var peer = PeerConfiguration(publicKey: pub)
            if let psk = p.presharedKey { peer.preSharedKey = PreSharedKey(base64Key: psk) }
            if let e = p.endpoint { peer.endpoint = Endpoint(from: e) }
            peer.allowedIPs = p.allowedIPs.compactMap { IPAddressRange(from: $0) }
            peer.persistentKeepAlive = p.keepalive ?? 25
            return peer
        }
        return TunnelConfiguration(name: name, interface: iface, peers: wgPeers)
    }
}
