<p align="center">
  <img src="icon.png" width="120" alt="Veil icon">
</p>

<h1 align="center">Veil</h1>

<p align="center">
  A free, open-source VPN app for <b>Windows</b>, <b>macOS</b>, <b>Linux</b> and <b>Android</b>, built on WireGuard.<br>
  Your internet traffic goes encrypted through <b>your own server</b>, not through a company you have to trust.
</p>

<p align="center">
  <a href="https://github.com/Vakajank-cy/veil/releases/latest"><b>Download the latest version</b></a>
</p>

---

## What it does

- **One-tap connect**: a big power button with clear states (off, connecting, protected).
- **Live stats**: download and upload speed, data used this session, time connected and total data through Veil.
- **Several servers**: add as many as you like, rename them and switch between them. If you switch while connected,
  Veil reconnects for you.
- **Easy setup**: add a server by opening a WireGuard `.conf` file, opening or pasting a **QR code** picture, dropping
  a file on the window, or pasting the config text. On Android you can scan the QR code with the camera.
- **Tray / menu bar icon** on desktop, and a **Quick Settings tile** on Android to turn the VPN on and off.
- **English and Lithuanian**.
- **Private by design**: server configs are encrypted with the system's secure storage on desktop, and Veil has no
  accounts, no tracking and no servers of its own.

## Install

| System | File |
|---|---|
| Windows 10/11 | `Veil-Setup-x.y.z-Windows.exe` (installer) or `Veil-x.y.z-Windows-portable.exe` |
| macOS 12 or newer (Apple Silicon and Intel) | `Veil-x.y.z-macOS.dmg` |
| Linux (x86_64) | `Veil-x.y.z-Linux-x86_64.AppImage` |
| Android 7 or newer | `Veil-x.y.z-Android.apk` |
| iPhone / iPad | Use the free official **WireGuard** app and scan the same QR code |

Veil is not code-signed yet, so the first time you run it:

- **Windows**: click **More info**, then **Run anyway**. Windows asks for administrator rights, because creating a VPN
  adapter needs them.
- **macOS**: right-click Veil.app and choose **Open**. When you connect, macOS asks for your password once per start.
- **Android**: allow installing from your browser or file manager, then accept the VPN request the first time.

## Veil Server: your own VPN server at home

`VeilServer-Windows.exe` turns a Windows computer at home into the VPN server. There are also versions for a Mac (`VeilServer-macOS-arm64` for Apple chip, `VeilServer-macOS-x64` for Intel) and for Linux, including a Raspberry Pi (`VeilServer-Linux-x86_64`, `VeilServer-Linux-arm64`); on those, make the file executable (`chmod +x`) and run it with `sudo`.

1. Run it. A page opens in your browser at `http://127.0.0.1:51821`.
2. Veil Server asks your router to open UDP port 51820 (UPnP). If the router does not allow that, the page shows
   exactly which port-forwarding rule to add.
3. Press **Add device**, give it a name and scan the QR code with the Veil app (or the WireGuard app on iPhone).

It runs WireGuard fully in user space and re-creates each connection from the computer with normal sockets, so it needs
no administrator rights, no extra network adapter and no Windows NAT settings. It also has its own DNS forwarder
(where the ad blocker plugs in), notices when your public IP changes, and can start together with Windows.
The dashboard only listens on `127.0.0.1` and every request needs a secret token embedded in the page.


### Ad blocker (1.1)
Veil Server blocks ads, trackers and malware sites for every device on the VPN – phones, tablets and computers – without installing anything on them.
- Uses well-known lists (StevenBlack, OISD, URLhaus; AdGuard optional), keeps a copy on the server and updates them every day
- Turn it off for a single device (for example a TV that needs ads to play videos)
- Your own **Always allow** and **Always block** lists
- **Most blocked** sites and each device's **Activity** (the latest sites it looked up; blocked ones in red)
- **Data usage** per device that survives restarts, with a 30-day chart

## How it works

```
 Veil app  ──(local, token-protected API)──>  veild helper  ──>  WireGuard tunnel  ──>  your server  ──>  internet
```

- **veild** (`daemon/`) is a small Go program that uses [wireguard-go](https://git.zx2c4.com/wireguard-go) to create the
  tunnel. On Windows it uses [Wintun](https://www.wintun.net) and sets routes and DNS through the Windows IP helper API,
  on macOS it uses a `utun` interface, and on Linux a TUN device. All traffic is sent into the tunnel with two `/1` routes,
  so the normal default route stays untouched and everything goes back to normal when you disconnect.
- **The desktop app** (`desktop/`) is an Electron app. It starts `veild` with administrator rights and talks to it
  over `127.0.0.1` with a random secret token.
- **The Android app** (`android/`) uses the official WireGuard Android tunnel library and Android's VPN service.

Every build runs an end-to-end test (`tests/tunnel-test.sh`): it starts a WireGuard server and the Veil helper in two
separate network namespaces and checks that web traffic really goes through the tunnel and comes back when it stops.

## Build it yourself

```bash
# helper
cd daemon && go build -o ../desktop/bin/linux/veild .     # GOOS=windows / darwin for other systems
# desktop app
cd ../desktop && npm ci && npm start
# Android app
cd ../android && gradle assembleDebug
```

On Windows, put `wintun.dll` (from wintun.net) next to `veild.exe` in `desktop/bin/win/`.

## Roadmap

- **Ad and tracker blocker** built into the server's DNS.
- Kill switch and auto-connect on untrusted Wi-Fi.

## Credits

- [WireGuard](https://www.wireguard.com) and wireguard-go, wireguard-windows and the WireGuard Android library (MIT / Apache 2.0)
- [Wintun](https://www.wintun.net) (prebuilt binaries under the Wintun license)
- [jsQR](https://github.com/cozmo/jsQR) (Apache 2.0) and [ZXing Android Embedded](https://github.com/journeyapps/zxing-android-embedded) (Apache 2.0)
- [Electron](https://www.electronjs.org) (MIT)

"WireGuard" is a registered trademark of Jason A. Donenfeld. Veil is an independent project.


## Windows installer

The Windows installer is made with [Nova Setup](https://github.com/Vakajank-cy/nova-setup). It needs no administrator rights, replaces an older Veil installation, and adds Veil to **Settings → Apps** with an uninstaller. If Windows SmartScreen warns you, choose **More info → Run anyway**. See the [code signing policy](CODE_SIGNING.md).

## License

[MIT](LICENSE) © 2026 Vakaris Jonas Jankauskas

## Changes

### 1.1.0
- Veil Server: ad, tracker and malware blocker with daily list updates, per-device switch, allow/block lists, most blocked sites, device activity, data usage per device with a 30-day chart
