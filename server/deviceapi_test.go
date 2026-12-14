package main

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func TestDeviceAPI(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s := &Server{cfg: &Config{AdBlock: true, Peers: []*Peer{{Name: "Phone", Address: "10.66.0.2", Enabled: true}}}}
	s.serverIP = netip.MustParseAddr("10.66.0.1")
	s.dns = &DNSProxy{}
	s.dns.SetBlocklist([]string{"ads.example.com"})
	s.dns.record("10.66.0.2", "ads.example.com", true)
	s.dns.record("10.66.0.2", "ads.example.com", true)
	s.dns.record("10.66.0.2", "news.lt", false)
	h := s.deviceHandler()
	do := func(method, path, body string, hdr map[string]string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://10.66.0.1"+path, strings.NewReader(body))
		r.RemoteAddr = "10.66.0.2:5555"
		for k, v := range hdr {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := do("GET", "/veil/status", "", nil); w.Code != http.StatusForbidden {
		t.Fatalf("no header: want 403, got %d", w.Code)
	}
	w := do("GET", "/veil/status", "", map[string]string{"X-Veil": "1"})
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"blockedToday":2`) || !strings.Contains(w.Body.String(), `"queriesToday":3`) || !strings.Contains(w.Body.String(), `"adBlock":true`) {
		t.Fatalf("status: %d %s", w.Code, w.Body.String())
	}
	w = do("POST", "/veil/adblock", `{"on":false}`, map[string]string{"X-Veil": "1", "Content-Type": "application/json"})
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"adBlock":false`) {
		t.Fatalf("turn off: %d %s", w.Code, w.Body.String())
	}
	if s.adPolicy("10.66.0.2") {
		t.Fatal("policy should be off for the phone now")
	}
	w = do("POST", "/veil/adblock", `{"on":true}`, map[string]string{"X-Veil": "1", "Content-Type": "text/plain"})
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("text/plain must be refused, got %d", w.Code)
	}
}
