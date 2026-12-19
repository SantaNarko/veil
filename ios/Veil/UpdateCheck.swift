import SwiftUI

/// Once a day: is there a newer Veil on GitHub? The iPhone app was installed by hand
/// (sideloaded), so it can only point to the new .ipa. Only public release info is read.
@MainActor
final class UpdateCheck: ObservableObject {
    @Published var latest: String?
    @Published var page: URL?

    static func newer(_ a: String, than b: String) -> Bool {
        let pa = a.trimmingCharacters(in: CharacterSet(charactersIn: "v")).split(whereSeparator: { $0 == "." || $0 == "-" }).map { Int($0) ?? 0 }
        let pb = b.trimmingCharacters(in: CharacterSet(charactersIn: "v")).split(whereSeparator: { $0 == "." || $0 == "-" }).map { Int($0) ?? 0 }
        for i in 0..<3 {
            let x = i < pa.count ? pa[i] : 0, y = i < pb.count ? pb[i] : 0
            if x != y { return x > y }
        }
        return false
    }

    func run() async {
        let d = UserDefaults.standard
        guard Date().timeIntervalSince1970 - d.double(forKey: "updateLast") > 20 * 3600 else { return }
        var req = URLRequest(url: URL(string: "https://api.github.com/repos/Vakajank-cy/veil/releases/latest")!)
        req.setValue("application/vnd.github+json", forHTTPHeaderField: "Accept")
        req.timeoutInterval = 15
        guard let (data, resp) = try? await URLSession.shared.data(for: req),
              (resp as? HTTPURLResponse)?.statusCode == 200,
              let j = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
              let tag = j["tag_name"] as? String else { return }
        d.set(Date().timeIntervalSince1970, forKey: "updateLast")
        let v = tag.trimmingCharacters(in: CharacterSet(charactersIn: "v"))
        let current = Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "0"
        guard Self.newer(v, than: current), d.string(forKey: "updateSkip") != v else { return }
        page = URL(string: j["html_url"] as? String ?? "")
        latest = v
    }

    func skip() {
        if let v = latest { UserDefaults.standard.set(v, forKey: "updateSkip") }
        latest = nil
    }
}

struct UpdateAlert: ViewModifier {
    @StateObject private var u = UpdateCheck()
    @Environment(\.openURL) private var openURL
    private var lt: Bool { Locale.preferredLanguages.first?.hasPrefix("lt") ?? false }

    func body(content: Content) -> some View {
        content
            .task { await u.run() }
            .alert(lt ? "Yra nauja Veil versija: \(u.latest ?? "")" : "Veil \(u.latest ?? "") is available",
                   isPresented: Binding(get: { u.latest != nil }, set: { if !$0 { u.latest = nil } })) {
                Button(lt ? "Atsisiųsti" : "Download") { if let p = u.page { openURL(p) }; u.latest = nil }
                Button(lt ? "Praleisti" : "Skip", role: .destructive) { u.skip() }
                Button(lt ? "Vėliau" : "Later", role: .cancel) { u.latest = nil }
            } message: {
                Text(lt ? "Atsisiųskite naują .ipa ir įdiekite ją taip pat, kaip pirmą kartą." : "Download the new .ipa and install it the same way as the first time.")
            }
    }
}
