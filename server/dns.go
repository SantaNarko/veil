package main

import (
	"net"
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
			if name != "" && d.isBlocked(name) {
				d.Blocked.Add(1)
				c.Write(nxdomain(q, end))
				return
			}
			if r := d.exchange(q); r != nil {
				c.Write(r)
			}
		}()
	}
}
