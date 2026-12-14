package main

// The device API: a tiny web API that the Veil apps reach *through the tunnel* at
// http://<server tunnel address>/veil/... It lets each phone or computer see its own
// ad blocker numbers and turn blocking on or off for itself.
//
// Who is asking is taken from the tunnel source address, which WireGuard has already
// authenticated (each device may only use its own address). A device can therefore only
// see and change its own settings. Browsers cannot use it from other websites: every
// request must carry the "X-Veil: 1" header and the Host must be the server's address.

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// connListener turns connections handed over by the exit node into a net.Listener.
type connListener struct {
	ch     chan net.Conn
	once   sync.Once
	closed chan struct{}
	addr   net.Addr
}

func newConnListener(addr net.Addr) *connListener {
	return &connListener{ch: make(chan net.Conn, 16), closed: make(chan struct{}), addr: addr}
}

func (l *connListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.ch:
		return c, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}
func (l *connListener) Close() error   { l.once.Do(func() { close(l.closed) }); return nil }
func (l *connListener) Addr() net.Addr { return l.addr }
func (l *connListener) push(c net.Conn) {
	select {
	case l.ch <- c:
	case <-l.closed:
		c.Close()
	case <-time.After(2 * time.Second):
		c.Close()
	}
}

type deviceStatus struct {
	Name          string     `json:"name"`
	Address       string     `json:"address"`
	ServerVersion string     `json:"serverVersion"`
	ServerAdBlock bool       `json:"serverAdBlock"` // the owner's main switch
	DeviceAdBlock bool       `json:"deviceAdBlock"` // this device's own switch
	AdBlock       bool       `json:"adBlock"`       // what is really happening
	BlockedToday  int64      `json:"blockedToday"`
	QueriesToday  int64      `json:"queriesToday"`
	BlockedTotal  int64      `json:"blockedTotal"`
	BlockedNames  int        `json:"blockedNames"` // size of the block list
	Top           []TopEntry `json:"top"`
}

func (s *Server) deviceStatus(ip string) (deviceStatus, bool) {
	s.mu.Lock()
	var p *Peer
	for _, x := range s.cfg.Peers {
		if x.Address == ip {
			p = x
			break
		}
	}
	if p == nil {
		s.mu.Unlock()
		return deviceStatus{}, false
	}
	st := deviceStatus{Name: p.Name, Address: ip, ServerVersion: version, ServerAdBlock: s.cfg.AdBlock,
		DeviceAdBlock: p.AdBlock == nil || *p.AdBlock}
	s.mu.Unlock()
	st.AdBlock = st.ServerAdBlock && st.DeviceAdBlock
	ds := s.dns.DeviceStats(ip)
	st.BlockedToday, st.QueriesToday, st.BlockedTotal, st.Top = ds.BlockedToday, ds.QueriesToday, ds.BlockedTotal, ds.Top
	st.BlockedNames = s.dns.BlockedCount()
	return st, true
}

func (s *Server) deviceHandler() http.Handler {
	mux := http.NewServeMux()
	guard := func(h func(w http.ResponseWriter, r *http.Request, ip string)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			host := r.Host
			if h, _, err := net.SplitHostPort(host); err == nil {
				host = h
			}
			if host != s.serverIP.String() || r.Header.Get("X-Veil") != "1" {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			ip, _, _ := net.SplitHostPort(r.RemoteAddr)
			w.Header().Set("Cache-Control", "no-store")
			h(w, r, ip)
		}
	}
	mux.HandleFunc("/veil/status", guard(func(w http.ResponseWriter, r *http.Request, ip string) {
		st, ok := s.deviceStatus(ip)
		if !ok {
			http.Error(w, "unknown device", http.StatusNotFound)
			return
		}
		writeJSON(w, st)
	}))
	mux.HandleFunc("/veil/adblock", guard(func(w http.ResponseWriter, r *http.Request, ip string) {
		if r.Method != http.MethodPost || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			http.Error(w, "POST JSON only", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			On *bool `json:"on"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&req); err != nil || req.On == nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		s.mu.Lock()
		found := false
		for _, p := range s.cfg.Peers {
			if p.Address == ip {
				if *req.On {
					p.AdBlock = nil
				} else {
					f := false
					p.AdBlock = &f
				}
				found = true
				break
			}
		}
		if found {
			saveConfig(s.cfg)
		}
		s.mu.Unlock()
		if !found {
			http.Error(w, "unknown device", http.StatusNotFound)
			return
		}
		st, _ := s.deviceStatus(ip)
		writeJSON(w, st)
	}))
	return mux
}

// startDeviceAPI serves the device API on port 80 of the server's tunnel address.
func (s *Server) startDeviceAPI() {
	l := newConnListener(&net.TCPAddr{IP: net.IP(s.serverIP.AsSlice()), Port: 80})
	s.tun.devAPI = l.push
	srv := &http.Server{Handler: s.deviceHandler(), ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	go srv.Serve(l)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
