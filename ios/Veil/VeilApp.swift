import SwiftUI
import NetworkExtension
import UniformTypeIdentifiers

@main
struct VeilApp: App {
    @StateObject private var store = TunnelStore()
    var body: some Scene {
        WindowGroup {
            ContentView()
                .environmentObject(store)
                .preferredColorScheme(.dark)
                .modifier(UpdateAlert())
        }
    }
}

extension Color {
    static let veilBG = Color(red: 0.043, green: 0.051, blue: 0.078)
    static let veilCard = Color(red: 0.078, green: 0.094, blue: 0.149)
    static let veilLine = Color(red: 0.149, green: 0.173, blue: 0.259)
    static let veilMuted = Color(red: 0.545, green: 0.576, blue: 0.678)
    static let veilAccent = Color(red: 0.357, green: 0.549, blue: 1.0)
    static let veilOn = Color(red: 0.184, green: 0.890, blue: 0.604)
    static let veilWarn = Color(red: 1.0, green: 0.71, blue: 0.278)
}

struct ContentView: View {
    @EnvironmentObject var store: TunnelStore
    @State private var showServers = false
    @State private var showAdd = false
    @State private var showAbout = false
    @State private var importedText: String?

    var body: some View {
        ZStack {
            LinearGradient(colors: [Color(red: 0.086, green: 0.106, blue: 0.18), .veilBG], startPoint: .top, endPoint: .center).ignoresSafeArea()
            ScrollView {
                VStack(spacing: 18) {
                    HStack {
                        Image("Logo").resizable().frame(width: 32, height: 32).clipShape(RoundedRectangle(cornerRadius: 8))
                        Text("Veil").font(.title2.bold())
                        Spacer()
                        Button { showAbout = true } label: { Image(systemName: "info.circle").font(.title3).foregroundColor(.veilMuted) }
                    }
                    PowerButton(status: store.status) { Task { await store.toggle() } }
                        .padding(.top, 10)
                    VStack(spacing: 4) {
                        Text(stateTitle).font(.title.bold())
                        if store.status == .connected, let since = store.connectedSince {
                            TimelineView(.periodic(from: .now, by: 1)) { ctx in
                                Text(elapsed(since, ctx.date)).foregroundColor(.veilMuted).monospacedDigit()
                            }
                        } else {
                            Text(stateSubtitle).foregroundColor(.veilMuted).multilineTextAlignment(.center)
                        }
                        if let e = store.error {
                            Text(e).font(.footnote).foregroundColor(.red).multilineTextAlignment(.center).padding(.top, 6)
                        }
                    }
                    HStack(spacing: 10) {
                        Stat(label: L("DOWNLOAD", "ATSISIUNTIMAS"), value: formatBytes(store.downSpeed) + "/s")
                        Stat(label: L("UPLOAD", "IŠSIUNTIMAS"), value: formatBytes(store.upSpeed) + "/s")
                        Stat(label: L("SESSION", "SEANSAS"), value: formatBytes(Double(store.rx + store.tx)))
                    }
                    Button { if store.managers.isEmpty { showAdd = true } else { showServers = true } } label: {
                        HStack(spacing: 14) {
                            RoundedRectangle(cornerRadius: 12).fill(LinearGradient(colors: [.veilAccent, Color(red: 0.55, green: 0.42, blue: 1)], startPoint: .topLeading, endPoint: .bottomTrailing)).frame(width: 42, height: 42)
                            VStack(alignment: .leading, spacing: 2) {
                                Text(L("SERVER", "SERVERIS")).font(.caption2).foregroundColor(.veilMuted)
                                Text(store.selected?.localizedDescription ?? L("No server yet", "Serverio dar nėra")).font(.headline).foregroundColor(.white)
                                Text(store.selected.flatMap { store.config(of: $0)?.peers.first?.endpoint } ?? L("Add a server to start", "Pridėk serverį, kad pradėtum"))
                                    .font(.caption).foregroundColor(.veilMuted).lineLimit(1)
                            }
                            Spacer()
                            Image(systemName: "chevron.right").foregroundColor(.veilMuted)
                        }
                        .padding(14)
                        .background(Color.veilCard)
                        .overlay(RoundedRectangle(cornerRadius: 16).stroke(Color.veilLine))
                        .clipShape(RoundedRectangle(cornerRadius: 16))
                    }
                }
                .padding(20)
            }
        }
        .sheet(isPresented: $showServers) { ServersView(showAdd: $showAdd).environmentObject(store) }
        .sheet(isPresented: $showAdd) { AddServerView(initialText: importedText).environmentObject(store) }
        .sheet(isPresented: $showAbout) { AboutView() }
        .onOpenURL { url in
            let ok = url.startAccessingSecurityScopedResource()
            defer { if ok { url.stopAccessingSecurityScopedResource() } }
            if let text = try? String(contentsOf: url) { importedText = text; showAdd = true }
        }
    }

    var stateTitle: String {
        switch store.status {
        case .connected: return L("Protected", "Apsaugota")
        case .connecting, .reasserting: return L("Connecting…", "Jungiamasi…")
        case .disconnecting: return L("Disconnecting…", "Atsijungiama…")
        default: return L("Not protected", "Neapsaugota")
        }
    }
    var stateSubtitle: String {
        if store.managers.isEmpty { return L("Add a server to start", "Pridėk serverį, kad pradėtum") }
        switch store.status {
        case .connecting, .reasserting: return L("Reaching your server", "Jungiamasi prie tavo serverio")
        default: return L("Tap to connect", "Paspausk, kad prisijungtum")
        }
    }
    func elapsed(_ since: Date, _ now: Date) -> String {
        let s = max(0, Int(now.timeIntervalSince(since)))
        return s >= 3600 ? String(format: "%d:%02d:%02d", s / 3600, s / 60 % 60, s % 60) : String(format: "%d:%02d", s / 60, s % 60)
    }
}

struct Stat: View {
    let label: String
    let value: String
    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(label).font(.system(size: 10)).foregroundColor(.veilMuted).lineLimit(1).minimumScaleFactor(0.7)
            Text(value).font(.subheadline.bold()).monospacedDigit().lineLimit(1).minimumScaleFactor(0.7)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(12)
        .background(Color.veilCard)
        .overlay(RoundedRectangle(cornerRadius: 14).stroke(Color.veilLine))
        .clipShape(RoundedRectangle(cornerRadius: 14))
    }
}

struct PowerButton: View {
    let status: NEVPNStatus
    let action: () -> Void
    @State private var pulse = false
    var color: Color {
        switch status {
        case .connected: return .veilOn
        case .connecting, .reasserting, .disconnecting: return .veilWarn
        default: return .veilMuted
        }
    }
    var body: some View {
        Button(action: action) {
            ZStack {
                Circle().fill(color.opacity(status == .disconnected || status == .invalid ? 0.12 : (pulse ? 0.18 : 0.35))).frame(width: 250, height: 250).blur(radius: 30)
                Circle().fill(RadialGradient(colors: [Color(red: 0.137, green: 0.165, blue: 0.267), Color(red: 0.07, green: 0.086, blue: 0.145)], center: .init(x: 0.5, y: 0.35), startRadius: 5, endRadius: 110))
                    .frame(width: 180, height: 180)
                    .overlay(Circle().stroke(status == .disconnected || status == .invalid ? Color.veilLine : color, lineWidth: 2.5))
                    .shadow(color: .black.opacity(0.5), radius: 16, y: 10)
                Image(systemName: "power").font(.system(size: 62, weight: .semibold)).foregroundColor(color)
            }
        }
        .buttonStyle(.plain)
        .onAppear { withAnimation(.easeInOut(duration: 0.9).repeatForever()) { pulse.toggle() } }
    }
}

struct ServersView: View {
    @EnvironmentObject var store: TunnelStore
    @Environment(\.dismiss) var dismiss
    @Binding var showAdd: Bool
    @State private var renaming: NETunnelProviderManager?
    @State private var newName = ""
    var body: some View {
        NavigationView {
            List {
                ForEach(store.managers, id: \.self) { m in
                    Button {
                        let changed = store.selected !== m
                        store.select(store.id(of: m))
                        if changed && store.status != .disconnected { Task { await store.toggle(); try? await Task.sleep(nanoseconds: 700_000_000); await store.toggle() } }
                        dismiss()
                    } label: {
                        HStack {
                            Image(systemName: store.selected === m ? "largecircle.fill.circle" : "circle").foregroundColor(.veilAccent)
                            VStack(alignment: .leading) {
                                Text(m.localizedDescription ?? "Veil").foregroundColor(.primary)
                                Text(store.config(of: m)?.peers.first?.endpoint ?? "").font(.caption).foregroundColor(.veilMuted)
                            }
                        }
                    }
                    .swipeActions {
                        Button(role: .destructive) { Task { await store.remove(m) } } label: { Label(L("Remove", "Pašalinti"), systemImage: "trash") }
                        Button { renaming = m; newName = m.localizedDescription ?? "" } label: { Label(L("Rename", "Pervadinti"), systemImage: "pencil") }.tint(.veilAccent)
                    }
                }
            }
            .navigationTitle(L("Servers", "Serveriai"))
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button(L("Close", "Uždaryti")) { dismiss() } }
                ToolbarItem(placement: .primaryAction) { Button { dismiss(); DispatchQueue.main.asyncAfter(deadline: .now() + 0.5) { showAdd = true } } label: { Image(systemName: "plus") } }
            }
            .alert(L("Rename", "Pervadinti"), isPresented: Binding(get: { renaming != nil }, set: { if !$0 { renaming = nil } })) {
                TextField(L("Name", "Pavadinimas"), text: $newName)
                Button(L("Save", "Išsaugoti")) { if let m = renaming { Task { await store.rename(m, to: newName) } } }
                Button(L("Cancel", "Atšaukti"), role: .cancel) {}
            }
        }
    }
}

struct AddServerView: View {
    @EnvironmentObject var store: TunnelStore
    @Environment(\.dismiss) var dismiss
    var initialText: String?
    @State private var name = ""
    @State private var text = ""
    @State private var scanning = false
    @State private var importing = false
    @State private var error: String?

    var body: some View {
        NavigationView {
            Form {
                Section {
                    Button { scanning = true } label: { Label(L("Scan a QR code", "Nuskenuoti QR kodą"), systemImage: "qrcode.viewfinder") }
                    Button { importing = true } label: { Label(L("Open a .conf file", "Atidaryti .conf failą"), systemImage: "doc") }
                    Button { if let s = UIPasteboard.general.string { text = s } } label: { Label(L("Paste the config", "Įklijuoti konfigūraciją"), systemImage: "doc.on.clipboard") }
                }
                Section(header: Text(L("Name", "Pavadinimas"))) {
                    TextField(L("For example Home", "Pvz. Namai"), text: $name)
                }
                Section(header: Text(L("Config", "Konfigūracija"))) {
                    TextEditor(text: $text).font(.system(.footnote, design: .monospaced)).frame(minHeight: 160)
                        .autocorrectionDisabled().textInputAutocapitalization(.never)
                }
                if let e = error { Section { Text(e).foregroundColor(.red) } }
            }
            .navigationTitle(L("Add a server", "Pridėti serverį"))
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button(L("Cancel", "Atšaukti")) { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button(L("Add", "Pridėti")) {
                        Task {
                            do { try await store.add(name: name, text: text); dismiss() }
                            catch { self.error = error.localizedDescription }
                        }
                    }.disabled(text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                }
            }
            .sheet(isPresented: $scanning) {
                QRScanner { code in
                    scanning = false
                    if code.contains("[Interface]") { text = code; error = nil; if name.isEmpty, let n = code.components(separatedBy: "\n").first(where: { $0.hasPrefix("# ") })?.dropFirst(2).components(separatedBy: " · ").first { name = n } }
                    else { error = L("This QR code is not a VPN config.", "Šis QR kodas nėra VPN konfigūracija.") }
                }.ignoresSafeArea()
            }
            .fileImporter(isPresented: $importing, allowedContentTypes: [UTType(filenameExtension: "conf") ?? .plainText, .plainText]) { result in
                if case .success(let url) = result {
                    let ok = url.startAccessingSecurityScopedResource()
                    defer { if ok { url.stopAccessingSecurityScopedResource() } }
                    if let s = try? String(contentsOf: url) { text = s; if name.isEmpty { name = url.deletingPathExtension().lastPathComponent } }
                }
            }
            .onAppear { if let t = initialText { text = t } }
        }
    }
}

struct AboutView: View {
    @Environment(\.dismiss) var dismiss
    var body: some View {
        NavigationView {
            VStack(spacing: 16) {
                Image("Logo").resizable().frame(width: 84, height: 84).clipShape(RoundedRectangle(cornerRadius: 20))
                Text("Veil " + (Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String ?? "")).font(.title2.bold())
                Text(L("A free, open-source VPN app built on WireGuard. Your traffic goes encrypted through your own server.",
                       "Nemokama atviro kodo VPN programėlė, sukurta su WireGuard. Tavo duomenys šifruoti keliauja per tavo paties serverį."))
                    .multilineTextAlignment(.center).foregroundColor(.veilMuted)
                Link("github.com/Vakajank-cy/veil", destination: URL(string: "https://github.com/Vakajank-cy/veil")!)
                Text("© 2026 Vakaris Jonas Jankauskas · MIT").font(.footnote).foregroundColor(.veilMuted)
                Text("WireGuard® is a registered trademark of Jason A. Donenfeld.").font(.caption2).foregroundColor(.veilMuted)
                Spacer()
            }
            .padding(24)
            .toolbar { ToolbarItem(placement: .confirmationAction) { Button(L("Done", "Baigta")) { dismiss() } } }
        }
    }
}
