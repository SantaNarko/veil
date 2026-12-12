package main

// Ad and tracker blocking: Veil downloads well-known blocklists, keeps a copy on disk,
// refreshes them once a day and answers "does not exist" for blocked names.

import (
	"bufio"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type BlockList struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	On   bool   `json:"on"`
}

// The default lists: small enough for a laptop, and they rarely break websites.
var defaultLists = []BlockList{
	{Name: "Ads & trackers (StevenBlack)", URL: "https://raw.githubusercontent.com/StevenBlack/hosts/master/hosts", On: true},
	{Name: "OISD small", URL: "https://small.oisd.nl/domainswild", On: true},
	{Name: "Malware (URLhaus)", URL: "https://urlhaus.abuse.ch/downloads/hostfile/", On: true},
	{Name: "Extra trackers (AdGuard DNS)", URL: "https://adguardteam.github.io/AdGuardSDNSFilter/Filters/filter.txt", On: false},
}

type listState struct {
	Count   int    `json:"count"`
	Updated int64  `json:"updated"`
	Error   string `json:"error,omitempty"`
}

type Blocker struct {
	mu      sync.Mutex
	states  map[string]*listState
	total   int
	loading bool
	client  *http.Client
}

func newBlocker() *Blocker {
	return &Blocker{states: map[string]*listState{}, client: &http.Client{Timeout: 60 * time.Second}}
}

func listsDir() string { return filepath.Join(dataDir(), "blocklists") }
func cacheFile(url string) string {
	h := sha1.Sum([]byte(url))
	return filepath.Join(listsDir(), hex.EncodeToString(h[:8])+".txt")
}

// parseList understands hosts files ("0.0.0.0 ads.example.com"), plain domain lists,
// "*.example.com" wildcards and simple AdGuard/AdBlock rules ("||example.com^").
func parseList(r io.Reader, add func(string)) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' || line[0] == '!' || line[0] == '[' {
			continue
		}
		if i := strings.IndexByte(line, '#'); i > 0 {
			line = strings.TrimSpace(line[:i])
		}
		var d string
		switch {
		case strings.HasPrefix(line, "@@"):
			continue // exception rules are not supported; skip them rather than block
		case strings.HasPrefix(line, "||"):
			rest := line[2:]
			if !strings.HasSuffix(rest, "^") {
				continue // only plain "||domain^" rules
			}
			d = rest[:len(rest)-1]
		default:
			f := strings.Fields(line)
			if len(f) >= 2 && (f[0] == "0.0.0.0" || f[0] == "127.0.0.1" || f[0] == "::" || f[0] == "::1") {
				d = f[1]
			} else if len(f) == 1 {
				d = strings.TrimPrefix(f[0], "*.")
			} else {
				continue
			}
		}
		d = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(d), "."))
		if d == "" || d == "localhost" || d == "localhost.localdomain" || d == "local" || d == "broadcasthost" || d == "0.0.0.0" ||
			strings.ContainsAny(d, " */:|^$") || !strings.Contains(d, ".") {
			continue
		}
		add(d)
	}
}

func (b *Blocker) download(url string) error {
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", "VeilServer/"+version)
	resp, err := b.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	os.MkdirAll(listsDir(), 0o755)
	tmp := cacheFile(url) + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, io.LimitReader(resp.Body, 64<<20))
	f.Close()
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, cacheFile(url))
}

// Load builds the blocked-name set from the cached lists (downloading missing or old ones when `fetch` is true)
// plus the user's own Deny list, minus the Allow list.
func (b *Blocker) Load(lists []BlockList, deny, allow []string, fetch bool, maxAge time.Duration) map[string]bool {
	b.mu.Lock()
	b.loading = true
	b.mu.Unlock()
	set := make(map[string]bool, 200000)
	states := map[string]*listState{}
	for _, l := range lists {
		if !l.On {
			continue
		}
		st := &listState{}
		cf := cacheFile(l.URL)
		fi, err := os.Stat(cf)
		if fetch && (err != nil || time.Since(fi.ModTime()) > maxAge) {
			if e := b.download(l.URL); e != nil {
				st.Error = e.Error()
			}
			fi, err = os.Stat(cf)
		}
		if err == nil {
			st.Updated = fi.ModTime().Unix()
			if f, e := os.Open(cf); e == nil {
				n := 0
				parseList(f, func(d string) {
					if !set[d] {
						set[d] = true
						n++
					}
				})
				f.Close()
				st.Count = n
			}
		} else if st.Error == "" {
			st.Error = "not downloaded yet"
		}
		states[l.URL] = st
	}
	for _, d := range deny {
		if d = cleanDomain(d); d != "" {
			set[d] = true
		}
	}
	for _, d := range allow {
		delete(set, cleanDomain(d))
	}
	b.mu.Lock()
	b.states, b.total, b.loading = states, len(set), false
	b.mu.Unlock()
	return set
}

func (b *Blocker) Snapshot() (map[string]listState, int, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := map[string]listState{}
	for k, v := range b.states {
		out[k] = *v
	}
	return out, b.total, b.loading
}

func cleanDomain(d string) string {
	d = strings.ToLower(strings.TrimSpace(d))
	d = strings.TrimPrefix(strings.TrimPrefix(d, "https://"), "http://")
	if i := strings.IndexAny(d, "/:"); i >= 0 {
		d = d[:i]
	}
	d = strings.TrimPrefix(strings.TrimSuffix(d, "."), "*.")
	if !strings.Contains(d, ".") || strings.ContainsAny(d, " \t") {
		return ""
	}
	return d
}

func cleanDomains(in []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, d := range in {
		if d = cleanDomain(d); d != "" && !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	sort.Strings(out)
	return out
}
