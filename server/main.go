// Veil Server: turns a home computer into a WireGuard VPN server.
// Double-click it, and a page opens in the browser where you add devices with a QR code.
package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	qrcode "github.com/skip2/go-qrcode"
	"golang.org/x/crypto/curve25519"
	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
)

var version = "1.0.0"

func sprintf(f string, a ...any) string { return fmt.Sprintf(f, a...) }

//go:embed web/*
var webFS embed.FS

// ---------------------------------------------------------------- config
type Peer struct {
	Name       string    `json:"name"`
	PrivateKey string    `json:"privateKey"`
	PublicKey  string    `json:"publicKey"`
	Address    string    `json:"address"`
	Created    time.Time `json:"created"`
	Enabled    bool      `json:"enabled"`
}

type Config struct {
	PrivateKey   string   `json:"privateKey"`
	PublicKey    string   `json:"publicKey"`
	Port         int      `json:"port"`
	Subnet       string   `json:"subnet"` // e.g. 10.66.0.0/24
	PublicHost   string   `json:"publicHost,omitempty"`
	AutoHost     bool     `json:"autoHost"`
	UPnP         bool     `json:"upnp"`
	DNSUpstreams []string `json:"dnsUpstreams"`
	Peers        []*Peer  `json:"peers"`
}

func genKeyPair() (priv, pub string) {
	var k [32]byte
	rand.Read(k[:])
	k[0] &= 248
	k[31] = (k[31] & 127) | 64
	p, _ := curve25519.X25519(k[:], curve25519.Basepoint)
	return base64.StdEncoding.EncodeToString(k[:]), base64.StdEncoding.EncodeToString(p)
}

func b64hex(s string) string {
	b, _ := base64.StdEncoding.DecodeString(s)
	return hex.EncodeToString(b)
}

func dataDir() string {
	if d := os.Getenv("VEIL_SERVER_DIR"); d != "" {
		return d
	}
	base, err := os.UserConfigDir()
	if err != nil {
		base = "."
	}
	return filepath.Join(base, "VeilServer")
}

func configPath() string { return filepath.Join(dataDir(), "server.json") }

func loadConfig() (*Config, error) {
	b, err := os.ReadFile(configPath())
	if os.IsNotExist(err) {
		priv, pub := genKeyPair()
		c := &Config{PrivateKey: priv, PublicKey: pub, Port: 51820, Subnet: "10.66.0.0/24", AutoHost: true, UPnP: true,
			DNSUpstreams: []string{"1.1.1.1:53", "8.8.8.8:53"}}
		return c, saveConfig(c)
	}
	if err != nil {
		return nil, err
	}
	c := &Config{}
	if err := json.Unmarshal(b, c); err != nil {
		return nil, err
	}
	if c.Port == 0 {
		c.Port = 51820
	}
	if raw, err := base64.StdEncoding.DecodeString(c.PrivateKey); err == nil && len(raw) == 32 {
		if pub, err := curve25519.X25519(raw, curve25519.Basepoint); err == nil {
			c.PublicKey = base64.StdEncoding.EncodeToString(pub)
		}
	} else {
		return nil, fmt.Errorf("the server key in %s is damaged", configPath())
	}
	if c.Subnet == "" {
		c.Subnet = "10.66.0.0/24"
	}
	if len(c.DNSUpstreams) == 0 {
		c.DNSUpstreams = []string{"1.1.1.1:53", "8.8.8.8:53"}
	}
	return c, nil
}

func saveConfig(c *Config) error {
	os.MkdirAll(dataDir(), 0o700)
	b, _ := json.MarshalIndent(c, "", "  ")
	tmp := configPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, configPath())
}

// ---------------------------------------------------------------- server
type Server struct {
	mu       sync.Mutex
	cfg      *Config
	dev      *device.Device
	tun      *exitTun
	dns      *DNSProxy
	prefix   netip.Prefix
	serverIP netip.Addr
	started  time.Time

	publicIP  string
	upnpState string // "", "ok", "failed: ..."
	lanIP     string
}

func (s *Server) start() error {
	s.prefix = netip.MustParsePrefix(s.cfg.Subnet)
	s.serverIP = s.prefix.Addr().Next()
	s.dns = &DNSProxy{Upstreams: s.cfg.DNSUpstreams}
	t, err := newExitTun(s.serverIP, 1420, s.dns)
	if err != nil {
		return err
	}
	s.tun = t
	s.dev = device.NewDevice(t, conn.NewDefaultBind(), device.NewLogger(device.LogLevelError, "veil-server: "))
	if err := s.dev.IpcSet(s.uapi(true)); err != nil {
		return err
	}
	if err := s.dev.Up(); err != nil {
		return err
	}
	s.started = time.Now()
	return nil
}

func (s *Server) uapi(full bool) string {
	var b strings.Builder
	if full {
		fmt.Fprintf(&b, "private_key=%s\nlisten_port=%d\n", b64hex(s.cfg.PrivateKey), s.cfg.Port)
	}
	b.WriteString("replace_peers=true\n")
	for _, p := range s.cfg.Peers {
		if !p.Enabled {
			continue
		}
		fmt.Fprintf(&b, "public_key=%s\nreplace_allowed_ips=true\nallowed_ip=%s/32\n", b64hex(p.PublicKey), p.Address)
	}
	return b.String()
}

func (s *Server) applyPeers() error {
	saveConfig(s.cfg)
	return s.dev.IpcSet(s.uapi(false))
}

func (s *Server) nextAddress() (netip.Addr, error) {
	used := map[netip.Addr]bool{s.serverIP: true}
	for _, p := range s.cfg.Peers {
		if a, err := netip.ParseAddr(p.Address); err == nil {
			used[a] = true
		}
	}
	for a := s.serverIP.Next(); s.prefix.Contains(a); a = a.Next() {
		if !used[a] && a.As4()[3] != 255 {
			return a, nil
		}
	}
	return netip.Addr{}, fmt.Errorf("no free addresses left")
}

func (s *Server) endpointHost() string {
	if !s.cfg.AutoHost && s.cfg.PublicHost != "" {
		return s.cfg.PublicHost
	}
	if s.publicIP != "" {
		return s.publicIP
	}
	return s.cfg.PublicHost
}

func (s *Server) clientConfig(p *Peer) string {
	return fmt.Sprintf(`[Interface]
# %s · Veil Server
PrivateKey = %s
Address = %s/32
DNS = %s

[Peer]
PublicKey = %s
Endpoint = %s:%d
AllowedIPs = 0.0.0.0/0
PersistentKeepalive = 25
`, p.Name, p.PrivateKey, p.Address, s.serverIP, s.cfg.PublicKey, s.endpointHost(), s.cfg.Port)
}

type peerStats struct {
	rx, tx    int64
	handshake int64
	endpoint  string
}

func (s *Server) stats() map[string]*peerStats {
	out := map[string]*peerStats{}
	text, err := s.dev.IpcGet()
	if err != nil {
		return out
	}
	var cur *peerStats
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		k, v, _ := strings.Cut(sc.Text(), "=")
		switch k {
		case "public_key":
			raw, _ := hex.DecodeString(v)
			cur = &peerStats{}
			out[base64.StdEncoding.EncodeToString(raw)] = cur
		case "rx_bytes":
			if cur != nil {
				cur.rx, _ = strconv.ParseInt(v, 10, 64)
			}
		case "tx_bytes":
			if cur != nil {
				cur.tx, _ = strconv.ParseInt(v, 10, 64)
			}
		case "last_handshake_time_sec":
			if cur != nil {
				cur.handshake, _ = strconv.ParseInt(v, 10, 64)
			}
		case "endpoint":
			if cur != nil {
				cur.endpoint = v
			}
		}
	}
	return out
}

// ---------------------------------------------------------------- public IP and router
func fetchPublicIP() string {
	cl := &http.Client{Timeout: 6 * time.Second}
	for _, u := range []string{"https://api.ipify.org", "https://ifconfig.me/ip", "https://ipv4.icanhazip.com"} {
		resp, err := cl.Get(u)
		if err != nil {
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 64))
		resp.Body.Close()
		ip := strings.TrimSpace(string(b))
		if a, err := netip.ParseAddr(ip); err == nil && a.Is4() {
			return ip
		}
	}
	return ""
}

func localLANIP() string {
	c, err := net.Dial("udp", "1.1.1.1:80")
	if err != nil {
		return ""
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).IP.String()
}

func (s *Server) watchNetwork() {
	for {
		ip := fetchPublicIP()
		lan := localLANIP()
		s.mu.Lock()
		changed := ip != "" && s.publicIP != "" && ip != s.publicIP
		if ip != "" {
			s.publicIP = ip
		}
		s.lanIP = lan
		doUPnP := s.cfg.UPnP && (s.upnpState == "" || changed || strings.HasPrefix(s.upnpState, "failed"))
		s.mu.Unlock()
		if changed {
			log.Printf("public IP changed to %s", ip)
		}
		if doUPnP && lan != "" {
			err := upnpMap(s.cfg.Port, lan)
			s.mu.Lock()
			if err != nil {
				s.upnpState = "failed: " + err.Error()
			} else {
				s.upnpState = "ok"
			}
			s.mu.Unlock()
		}
		time.Sleep(5 * time.Minute)
	}
}

// ---------------------------------------------------------------- web dashboard
type peerView struct {
	Name      string `json:"name"`
	PublicKey string `json:"publicKey"`
	Address   string `json:"address"`
	Enabled   bool   `json:"enabled"`
	Online    bool   `json:"online"`
	Handshake int64  `json:"handshake"`
	Rx        int64  `json:"rx"`
	Tx        int64  `json:"tx"`
	Endpoint  string `json:"endpoint"`
	Created   int64  `json:"created"`
}

func (s *Server) handler(token string) http.Handler {
	mux := http.NewServeMux()
	static, _ := subFS(webFS, "web")
	files := http.FileServer(http.FS(static))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		// refuse pages reached through another host name (DNS rebinding)
		h, _, _ := net.SplitHostPort(r.Host)
		if h != "127.0.0.1" && h != "localhost" {
			http.Error(w, "forbidden", 403)
			return
		}
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			b, _ := webFS.ReadFile("web/index.html")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Frame-Options", "DENY")
			w.Write([]byte(strings.Replace(string(b), "__VEIL_TOKEN__", token, 1)))
			return
		}
		files.ServeHTTP(w, r)
	})
	jsonOut := func(w http.ResponseWriter, v any) { w.Header().Set("Content-Type", "application/json"); json.NewEncoder(w).Encode(v) }
	api := func(path string, fn http.HandlerFunc) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			// only the page we served may call the API
			o := r.Header.Get("Origin")
			if r.Header.Get("X-Veil-Token") != token || (o != "" && o != fmt.Sprintf("http://127.0.0.1:%d", uiPort) && o != fmt.Sprintf("http://localhost:%d", uiPort)) {
				http.Error(w, "forbidden", 403)
				return
			}
			fn(w, r)
		})
	}
	api("/api/status", func(w http.ResponseWriter, r *http.Request) {
		st := s.stats()
		s.mu.Lock()
		defer s.mu.Unlock()
		peers := []peerView{}
		var totalRx, totalTx int64
		online := 0
		for _, p := range s.cfg.Peers {
			v := peerView{Name: p.Name, PublicKey: p.PublicKey, Address: p.Address, Enabled: p.Enabled, Created: p.Created.Unix()}
			if x := st[p.PublicKey]; x != nil {
				v.Rx, v.Tx, v.Handshake, v.Endpoint = x.rx, x.tx, x.handshake, x.endpoint
				v.Online = x.handshake > 0 && time.Since(time.Unix(x.handshake, 0)) < 3*time.Minute
			}
			if v.Online {
				online++
			}
			totalRx += v.Rx
			totalTx += v.Tx
			peers = append(peers, v)
		}
		sort.SliceStable(peers, func(i, j int) bool { return peers[i].Created < peers[j].Created })
		jsonOut(w, map[string]any{
			"version": version, "port": s.cfg.Port, "publicIP": s.publicIP, "lanIP": s.lanIP, "host": s.endpointHost(),
			"publicHost": s.cfg.PublicHost, "autoHost": s.cfg.AutoHost, "upnp": s.cfg.UPnP, "upnpState": s.upnpState,
			"since": s.started.Unix(), "peers": peers, "online": online, "rx": totalRx, "tx": totalTx,
			"dnsQueries": s.dns.Queries.Load(), "dnsBlocked": s.dns.Blocked.Load(),
			"tcp": s.tun.ActiveTCP.Load(), "udp": s.tun.ActiveUDP.Load(), "autostart": autostartEnabled(),
			"platform": platformName(),
		})
	})
	api("/api/peers/add", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Name string }
		json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req)
		name := strings.TrimSpace(req.Name)
		if name == "" {
			name = "Device"
		}
		if len([]rune(name)) > 40 {
			name = string([]rune(name)[:40])
		}
		s.mu.Lock()
		addr, err := s.nextAddress()
		if err != nil {
			s.mu.Unlock()
			http.Error(w, err.Error(), 400)
			return
		}
		priv, pub := genKeyPair()
		p := &Peer{Name: name, PrivateKey: priv, PublicKey: pub, Address: addr.String(), Created: time.Now(), Enabled: true}
		s.cfg.Peers = append(s.cfg.Peers, p)
		err = s.applyPeers()
		s.mu.Unlock()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		jsonOut(w, map[string]string{"publicKey": pub})
	})
	find := func(key string) *Peer {
		for _, p := range s.cfg.Peers {
			if p.PublicKey == key {
				return p
			}
		}
		return nil
	}
	api("/api/peers/remove", func(w http.ResponseWriter, r *http.Request) {
		key := r.URL.Query().Get("key")
		s.mu.Lock()
		defer s.mu.Unlock()
		out := s.cfg.Peers[:0]
		for _, p := range s.cfg.Peers {
			if p.PublicKey != key {
				out = append(out, p)
			}
		}
		s.cfg.Peers = out
		s.applyPeers()
		jsonOut(w, map[string]bool{"ok": true})
	})
	api("/api/peers/update", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Key     string
			Name    *string
			Enabled *bool
		}
		json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req)
		s.mu.Lock()
		defer s.mu.Unlock()
		p := find(req.Key)
		if p == nil {
			http.Error(w, "not found", 404)
			return
		}
		if req.Name != nil && strings.TrimSpace(*req.Name) != "" {
			p.Name = strings.TrimSpace(*req.Name)
		}
		if req.Enabled != nil {
			p.Enabled = *req.Enabled
		}
		s.applyPeers()
		jsonOut(w, map[string]bool{"ok": true})
	})
	api("/api/peers/config", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		p := find(r.URL.Query().Get("key"))
		var text string
		if p != nil {
			text = s.clientConfig(p)
		}
		s.mu.Unlock()
		if p == nil {
			http.Error(w, "not found", 404)
			return
		}
		if r.URL.Query().Get("format") == "qr" {
			png, err := qrcode.Encode(text, qrcode.Medium, 512)
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			w.Header().Set("Content-Type", "image/png")
			w.Write(png)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if r.URL.Query().Get("download") == "1" {
			w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.conf"`, safeName(p.Name)))
		}
		io.WriteString(w, text)
	})
	api("/api/settings", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			PublicHost *string
			AutoHost   *bool
			UPnP       *bool
			Autostart  *bool
		}
		json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req)
		s.mu.Lock()
		if req.PublicHost != nil {
			s.cfg.PublicHost = strings.TrimSpace(*req.PublicHost)
		}
		if req.AutoHost != nil {
			s.cfg.AutoHost = *req.AutoHost
		}
		if req.UPnP != nil {
			s.cfg.UPnP = *req.UPnP
			if s.cfg.UPnP {
				s.upnpState = ""
			}
		}
		saveConfig(s.cfg)
		s.mu.Unlock()
		if req.Autostart != nil {
			if err := setAutostart(*req.Autostart); err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
		}
		if req.UPnP != nil && *req.UPnP {
			go func() {
				lan := localLANIP()
				err := upnpMap(s.cfg.Port, lan)
				s.mu.Lock()
				if err != nil {
					s.upnpState = "failed: " + err.Error()
				} else {
					s.upnpState = "ok"
				}
				s.mu.Unlock()
			}()
		}
		jsonOut(w, map[string]bool{"ok": true})
	})
	api("/api/check", func(w http.ResponseWriter, r *http.Request) {
		// ask the network again right away
		ip := fetchPublicIP()
		s.mu.Lock()
		if ip != "" {
			s.publicIP = ip
		}
		s.mu.Unlock()
		jsonOut(w, map[string]string{"publicIP": ip})
	})
	api("/api/quit", func(w http.ResponseWriter, r *http.Request) {
		jsonOut(w, map[string]bool{"ok": true})
		go func() { time.Sleep(300 * time.Millisecond); s.shutdown(); os.Exit(0) }()
	})
	return mux
}

func safeName(n string) string {
	var b strings.Builder
	for _, r := range n {
		if r == ' ' || r == '-' || r == '_' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "veil"
	}
	return b.String()
}

func (s *Server) shutdown() {
	if s.cfg.UPnP {
		upnpUnmap(s.cfg.Port)
	}
	if s.dev != nil {
		s.dev.Close()
	}
}

// ---------------------------------------------------------------- main
const uiPort = 51821

func main() {
	background := flag.Bool("background", false, "start without opening the browser")
	flag.Parse()
	logFile := filepath.Join(dataDir(), "veil-server.log")
	os.MkdirAll(dataDir(), 0o700)
	if f, err := os.OpenFile(logFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
		log.SetOutput(io.MultiWriter(f, os.Stderr))
	}
	uiURL := fmt.Sprintf("http://127.0.0.1:%d/", uiPort)

	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", uiPort))
	if err != nil {
		// already running: just open the page
		if !*background {
			openBrowser(uiURL)
		}
		return
	}
	cfg, err := loadConfig()
	if err != nil {
		fatal("Cannot read the settings: " + err.Error())
	}
	s := &Server{cfg: cfg}
	if err := s.start(); err != nil {
		fatal(fmt.Sprintf("Cannot start the VPN on UDP port %d: %v", cfg.Port, err))
	}
	log.Printf("Veil Server %s listening on UDP %d, dashboard %s", version, cfg.Port, uiURL)
	go s.watchNetwork()
	tokenRaw := make([]byte, 18)
	rand.Read(tokenRaw)
	token := hex.EncodeToString(tokenRaw)
	srv := &http.Server{Handler: s.handler(token), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
		<-sig
		s.shutdown()
		srv.Shutdown(context.Background())
		os.Exit(0)
	}()
	if !*background {
		go func() { time.Sleep(400 * time.Millisecond); openBrowser(uiURL) }()
	}
	srv.Serve(ln)
}
