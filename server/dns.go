package main

import (
	"net"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// DNSProxy answers the devices' DNS questions by asking a public resolver.
// It is also where blocking (the ad blocker) plugs in later.
type DNSProxy struct {
	Upstreams []string
	mu        sync.RWMutex
	blocked   map[string]bool
	Queries   atomic.Int64
	Blocked   atomic.Int64
	// Policy says whether blocking is on for the device with this VPN address.
	Policy func(ip string) bool

	logMu sync.Mutex
	log   [800]QueryEntry
	logN  int
	top   map[string]int
	devs  map[string]*devCounter
}

type devCounter struct {
	day                   string
	queries, blocked, all int64
	top                   map[string]int
}

type DeviceStats struct {
	QueriesToday, BlockedToday, BlockedTotal int64
	Top                                      []TopEntry
}

// DeviceStats returns one device's ad blocker numbers (today, since the server started, and its most blocked names).
func (d *DNSProxy) DeviceStats(ip string) DeviceStats {
	d.logMu.Lock()
	defer d.logMu.Unlock()
	c := d.devs[ip]
	if c == nil {
		return DeviceStats{Top: []TopEntry{}}
	}
	out := DeviceStats{BlockedTotal: c.all, Top: []TopEntry{}}
	if c.day == time.Now().Format("2006-01-02") {
		out.QueriesToday, out.BlockedToday = c.queries, c.blocked
	}
	for k, v := range c.top {
		out.Top = append(out.Top, TopEntry{k, v})
	}
	sort.Slice(out.Top, func(i, j int) bool {
		return out.Top[i].Count > out.Top[j].Count || (out.Top[i].Count == out.Top[j].Count && out.Top[i].Name < out.Top[j].Name)
	})
	if len(out.Top) > 5 {
		out.Top = out.Top[:5]
	}
	return out
}

type QueryEntry struct {
	T       int64  `json:"t"`
	IP      string `json:"ip"`
	Name    string `json:"name"`
	Blocked bool   `json:"blocked"`
}

func (d *DNSProxy) record(ip, name string, blocked bool) {
	d.logMu.Lock()
	defer d.logMu.Unlock()
	d.log[d.logN%len(d.log)] = QueryEntry{T: time.Now().Unix(), IP: ip, Name: name, Blocked: blocked}
	d.logN++
	if d.devs == nil {
		d.devs = map[string]*devCounter{}
	}
	c := d.devs[ip]
	if c == nil {
		c = &devCounter{top: map[string]int{}}
		d.devs[ip] = c
	}
	if today := time.Now().Format("2006-01-02"); c.day != today {
		c.day, c.queries, c.blocked = today, 0, 0
	}
	c.queries++
	if blocked {
		c.blocked++
		c.all++
		if len(c.top) > 5000 {
			c.top = map[string]int{}
		}
		c.top[name]++
	}
	if blocked {
		if d.top == nil || len(d.top) > 20000 {
			d.top = map[string]int{}
		}
		d.top[name]++
	}
}

// Recent returns the newest queries first (optionally only for one device).
func (d *DNSProxy) Recent(ip string, limit int) []QueryEntry {
	d.logMu.Lock()
	defer d.logMu.Unlock()
	out := []QueryEntry{}
	for i := 0; i < len(d.log) && i < d.logN && len(out) < limit; i++ {
		e := d.log[(d.logN-1-i)%len(d.log)]
		if ip == "" || e.IP == ip {
			out = append(out, e)
		}
	}
	return out
}

type TopEntry struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

func (d *DNSProxy) TopBlocked(n int) []TopEntry {
	d.logMu.Lock()
	out := make([]TopEntry, 0, len(d.top))
	for k, v := range d.top {
		out = append(out, TopEntry{k, v})
	}
	d.logMu.Unlock()
	sort.Slice(out, func(i, j int) bool {
		return out[i].Count > out[j].Count || (out[i].Count == out[j].Count && out[i].Name < out[j].Name)
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

func (d *DNSProxy) BlockedCount() int {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return len(d.blocked)
}

func (d *DNSProxy) SetBlocklist(domains []string) {
	m := make(map[string]bool, len(domains))
	for _, x := range domains {
		m[strings.ToLower(strings.TrimSuffix(x, "."))] = true
	}
	d.mu.Lock()
	d.blocked = m
	d.mu.Unlock()
}

func (d *DNSProxy) isBlocked(name string) bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if len(d.blocked) == 0 {
		return false
	}
	name = strings.ToLower(strings.TrimSuffix(name, "."))
	for {
		if d.blocked[name] {
			return true
		}
		i := strings.IndexByte(name, '.')
		if i < 0 {
			return false
		}
		name = name[i+1:]
	}
}

// question name from a DNS packet (first question only)
func questionName(p []byte) (string, int) {
	if len(p) < 12 {
		return "", 0
	}
	i := 12
	var parts []string
	for i < len(p) {
		l := int(p[i])
		if l == 0 {
			i++
			break
		}
		if l&0xC0 != 0 || i+1+l > len(p) {
			return "", 0
		}
		parts = append(parts, string(p[i+1:i+1+l]))
		i += 1 + l
	}
	return strings.Join(parts, "."), i + 4
}

// a reply saying "this name does not exist", used for blocked names
func nxdomain(q []byte, qEnd int) []byte {
	if qEnd > len(q) {
		qEnd = len(q)
	}
	r := append([]byte(nil), q[:qEnd]...)
	r[2] = 0x81 | (q[2] & 0x01) // response, keep RD
	r[3] = 0x83                 // RA + NXDOMAIN
	r[6], r[7], r[8], r[9], r[10], r[11] = 0, 0, 0, 0, 0, 0
	return r
}

func (d *DNSProxy) exchange(q []byte) []byte {
	for _, up := range d.Upstreams {
		c, err := net.DialTimeout("udp", up, 3*time.Second)
		if err != nil {
			continue
		}
		c.SetDeadline(time.Now().Add(4 * time.Second))
		if _, err := c.Write(q); err == nil {
			buf := make([]byte, 4096)
			n, err := c.Read(buf)
			c.Close()
			if err == nil {
				return buf[:n]
			}
			continue
		}
		c.Close()
	}
	return nil
}

func (d *DNSProxy) serveConn(c net.Conn) {
	defer c.Close()
	buf := make([]byte, 4096)
	for {
		c.SetReadDeadline(time.Now().Add(30 * time.Second))
		n, err := c.Read(buf)
		if err != nil {
			return
		}
		q := append([]byte(nil), buf[:n]...)
		d.Queries.Add(1)
		go func() {
			name, end := questionName(q)
			ip, _, _ := net.SplitHostPort(c.RemoteAddr().String())
			on := d.Policy == nil || d.Policy(ip)
			if name != "" && on && d.isBlocked(name) {
				d.Blocked.Add(1)
				d.record(ip, strings.ToLower(strings.TrimSuffix(name, ".")), true)
				c.Write(nxdomain(q, end))
				return
			}
			if name != "" {
				d.record(ip, strings.ToLower(strings.TrimSuffix(name, ".")), false)
			}
			if r := d.exchange(q); r != nil {
				c.Write(r)
			}
		}()
	}
}
