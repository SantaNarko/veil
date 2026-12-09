package main

import (
	"bufio"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// Config is a WireGuard configuration in the usual wg-quick format.
type Config struct {
	PrivateKey string // hex
	Addresses  []netip.Prefix
	DNS        []netip.Addr
	MTU        int

	PeerPublicKey    string // hex
	PresharedKey     string // hex, optional
	EndpointHost     string
	EndpointPort     int
	Endpoint         netip.AddrPort // resolved
	AllowedIPs       []netip.Prefix
	KeepaliveSeconds int
}

func keyToHex(b64 string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil || len(raw) != 32 {
		return "", fmt.Errorf("invalid key")
	}
	return hex.EncodeToString(raw), nil
}

func splitList(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// ParseConfig reads a wg-quick style config.
func ParseConfig(text string) (*Config, error) {
	c := &Config{MTU: 1420}
	section := ""
	peers := 0
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		line := sc.Text()
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") {
			section = strings.ToLower(strings.Trim(line, "[] "))
			if section == "peer" {
				peers++
			}
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		var err error
		switch section {
		case "interface":
			switch k {
			case "privatekey":
				c.PrivateKey, err = keyToHex(v)
			case "address":
				for _, a := range splitList(v) {
					p, e := netip.ParsePrefix(a)
					if e != nil {
						ad, e2 := netip.ParseAddr(a)
						if e2 != nil {
							return nil, fmt.Errorf("bad Address %q", a)
						}
						p = netip.PrefixFrom(ad, ad.BitLen())
					}
					c.Addresses = append(c.Addresses, p)
				}
			case "dns":
				for _, a := range splitList(v) {
					if ad, e := netip.ParseAddr(a); e == nil {
						c.DNS = append(c.DNS, ad)
					}
				}
			case "mtu":
				c.MTU, err = strconv.Atoi(v)
			}
		case "peer":
			if peers > 1 {
				continue // only the first peer is used
			}
			switch k {
			case "publickey":
				c.PeerPublicKey, err = keyToHex(v)
			case "presharedkey":
				c.PresharedKey, err = keyToHex(v)
			case "endpoint":
				host, port, e := net.SplitHostPort(v)
				if e != nil {
					return nil, fmt.Errorf("bad Endpoint %q", v)
				}
				c.EndpointHost = host
				c.EndpointPort, err = strconv.Atoi(port)
			case "allowedips":
				for _, a := range splitList(v) {
					p, e := netip.ParsePrefix(a)
					if e != nil {
						return nil, fmt.Errorf("bad AllowedIPs %q", a)
					}
					c.AllowedIPs = append(c.AllowedIPs, p.Masked())
				}
			case "persistentkeepalive":
				c.KeepaliveSeconds, err = strconv.Atoi(v)
			}
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %v", k, err)
		}
	}
	switch {
	case c.PrivateKey == "":
		return nil, fmt.Errorf("the config has no PrivateKey")
	case len(c.Addresses) == 0:
		return nil, fmt.Errorf("the config has no Address")
	case c.PeerPublicKey == "":
		return nil, fmt.Errorf("the config has no [Peer] PublicKey")
	case c.EndpointHost == "":
		return nil, fmt.Errorf("the config has no Endpoint")
	}
	if len(c.AllowedIPs) == 0 {
		c.AllowedIPs = []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0")}
	}
	if c.MTU < 1280 || c.MTU > 1500 {
		c.MTU = 1420
	}
	return c, nil
}

// Resolve looks up the endpoint host name.
func (c *Config) Resolve() error {
	if a, err := netip.ParseAddr(c.EndpointHost); err == nil {
		c.Endpoint = netip.AddrPortFrom(a, uint16(c.EndpointPort))
		return nil
	}
	ips, err := net.LookupIP(c.EndpointHost)
	if err != nil || len(ips) == 0 {
		return fmt.Errorf("cannot find the server %s", c.EndpointHost)
	}
	var pick net.IP
	for _, ip := range ips {
		if ip.To4() != nil {
			pick = ip
			break
		}
	}
	if pick == nil {
		pick = ips[0]
	}
	a, _ := netip.AddrFromSlice(pick)
	c.Endpoint = netip.AddrPortFrom(a.Unmap(), uint16(c.EndpointPort))
	return nil
}

// UAPI returns the configuration in WireGuard's userspace API format.
func (c *Config) UAPI() string {
	var b strings.Builder
	fmt.Fprintf(&b, "private_key=%s\nreplace_peers=true\n", c.PrivateKey)
	fmt.Fprintf(&b, "public_key=%s\n", c.PeerPublicKey)
	if c.PresharedKey != "" {
		fmt.Fprintf(&b, "preshared_key=%s\n", c.PresharedKey)
	}
	fmt.Fprintf(&b, "endpoint=%s\n", c.Endpoint.String())
	ka := c.KeepaliveSeconds
	if ka == 0 {
		ka = 25
	}
	fmt.Fprintf(&b, "persistent_keepalive_interval=%d\nreplace_allowed_ips=true\n", ka)
	for _, p := range c.AllowedIPs {
		fmt.Fprintf(&b, "allowed_ip=%s\n", p.String())
	}
	return b.String()
}

// Routes expands default routes into two halves so they win over the
// system's default route without replacing it.
func (c *Config) Routes() []netip.Prefix {
	var out []netip.Prefix
	for _, p := range c.AllowedIPs {
		switch {
		case p.Bits() == 0 && p.Addr().Is4():
			out = append(out, netip.MustParsePrefix("0.0.0.0/1"), netip.MustParsePrefix("128.0.0.0/1"))
		case p.Bits() == 0:
			out = append(out, netip.MustParsePrefix("::/1"), netip.MustParsePrefix("8000::/1"))
		default:
			out = append(out, p)
		}
	}
	return out
}

func (c *Config) FullTunnel() bool {
	for _, p := range c.AllowedIPs {
		if p.Bits() == 0 {
			return true
		}
	}
	return false
}
