// veild is the Veil VPN helper. It runs with administrator rights, creates
// the WireGuard tunnel and is controlled by the Veil app over a local HTTP API.
package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"golang.org/x/crypto/curve25519"
)

var version = "1.0.0"

type server struct {
	mu       sync.Mutex
	tunnel   *Tunnel
	state    string // disconnected, connecting, connected, error
	lastErr  string
	token    string
	lastPing time.Time
}

type statusReply struct {
	State     string `json:"state"`
	Error     string `json:"error,omitempty"`
	Interface string `json:"interface,omitempty"`
	Address   string `json:"address,omitempty"`
	Endpoint  string `json:"endpoint,omitempty"`
	Since     int64  `json:"since,omitempty"`
	Stats
	Version string `json:"version"`
}

func (s *server) status() statusReply {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := statusReply{State: s.state, Error: s.lastErr, Version: version}
	if t := s.tunnel; t != nil {
		r.Interface = t.name
		if len(t.cfg.Addresses) > 0 {
			r.Address = t.cfg.Addresses[0].Addr().String()
		}
		r.Endpoint = t.cfg.Endpoint.String()
		r.Since = t.since.Unix()
		r.Stats = t.Stats()
		if r.LastHandshake > 0 && time.Since(time.Unix(r.LastHandshake, 0)) < 3*time.Minute {
			r.State = "connected"
		} else {
			r.State = "connecting"
		}
	}
	return r
}

func (s *server) up(text string) error {
	cfg, err := ParseConfig(text)
	if err != nil {
		return err
	}
	s.down()
	s.mu.Lock()
	s.state, s.lastErr = "connecting", ""
	s.mu.Unlock()
	t, err := StartTunnel(cfg)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		s.state, s.lastErr = "error", err.Error()
		return err
	}
	s.tunnel = t
	return nil
}

func (s *server) down() {
	s.mu.Lock()
	t := s.tunnel
	s.tunnel = nil
	s.state = "disconnected"
	s.mu.Unlock()
	if t != nil {
		t.Stop()
	}
}

func (s *server) handler() http.Handler {
	mux := http.NewServeMux()
	reply := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("/status", func(w http.ResponseWriter, r *http.Request) { reply(w, s.status()) })
	mux.HandleFunc("/up", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(io.LimitReader(r.Body, 64<<10))
		if err := s.up(string(body)); err != nil {
			w.WriteHeader(400)
			reply(w, map[string]string{"error": err.Error()})
			return
		}
		reply(w, s.status())
	})
	mux.HandleFunc("/down", func(w http.ResponseWriter, r *http.Request) { s.down(); reply(w, s.status()) })
	mux.HandleFunc("/quit", func(w http.ResponseWriter, r *http.Request) {
		s.down()
		reply(w, map[string]bool{"ok": true})
		go func() { time.Sleep(200 * time.Millisecond); os.Exit(0) }()
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Veil-Token")), []byte(s.token)) != 1 {
			http.Error(w, "forbidden", 403)
			return
		}
		if r.URL.Path != "/status" && r.Method != http.MethodPost {
			http.Error(w, "use POST", 405)
			return
		}
		s.mu.Lock()
		s.lastPing = time.Now()
		s.mu.Unlock()
		mux.ServeHTTP(w, r)
	})
}

func genKeys() (priv, pub string) {
	var k [32]byte
	rand.Read(k[:])
	k[0] &= 248
	k[31] = (k[31] & 127) | 64
	p, _ := curve25519.X25519(k[:], curve25519.Basepoint)
	return base64.StdEncoding.EncodeToString(k[:]), base64.StdEncoding.EncodeToString(p)
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "keygen" {
		priv, pub := genKeys()
		fmt.Printf("PrivateKey = %s\nPublicKey = %s\n", priv, pub)
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "version" {
		fmt.Println(version)
		return
	}
	if len(os.Args) > 2 && os.Args[1] == "check" {
		b, err := os.ReadFile(os.Args[2])
		if err == nil {
			_, err = ParseConfig(string(b))
		}
		if err != nil {
			fmt.Println("error:", err)
			os.Exit(1)
		}
		fmt.Println("ok")
		return
	}
	if len(os.Args) > 2 && os.Args[1] == "up" { // foreground mode for testing
		b, err := os.ReadFile(os.Args[2])
		if err != nil {
			log.Fatal(err)
		}
		s := &server{state: "disconnected"}
		if err := s.up(string(b)); err != nil {
			log.Fatal(err)
		}
		log.Printf("tunnel up on %s", s.tunnel.name)
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
		<-sig
		s.down()
		return
	}

	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	port := fs.Int("port", 47820, "local control port")
	tokenFile := fs.String("token-file", "", "file holding the control token")
	idle := fs.Duration("idle-exit", 0, "exit when the app has not been seen for this long while disconnected")
	if len(os.Args) > 1 && os.Args[1] == "serve" {
		fs.Parse(os.Args[2:])
	} else {
		fs.Parse(os.Args[1:])
	}
	s := &server{state: "disconnected", lastPing: time.Now()}
	if *tokenFile != "" {
		b, err := os.ReadFile(*tokenFile)
		if err != nil {
			log.Fatal(err)
		}
		s.token = string(trimSpace(b))
	} else {
		s.token = os.Getenv("VEIL_TOKEN")
	}
	if len(s.token) < 16 {
		log.Fatal("a control token of at least 16 characters is required")
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		log.Fatal(err)
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() { <-sig; s.down(); os.Exit(0) }()
	if *idle > 0 {
		go func() {
			for range time.Tick(5 * time.Second) {
				s.mu.Lock()
				gone := time.Since(s.lastPing) > *idle && s.tunnel == nil
				s.mu.Unlock()
				if gone {
					os.Exit(0)
				}
			}
		}()
	}
	log.Printf("veild %s listening on %s", version, ln.Addr())
	log.Fatal(http.Serve(ln, s.handler()))
}

func trimSpace(b []byte) []byte {
	for len(b) > 0 && (b[len(b)-1] == '\n' || b[len(b)-1] == '\r' || b[len(b)-1] == ' ') {
		b = b[:len(b)-1]
	}
	return b
}
