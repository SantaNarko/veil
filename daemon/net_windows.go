package main

import (
	"fmt"
	"net/netip"

	"golang.org/x/sys/windows"
	"golang.zx2c4.com/wireguard/tun"
	"golang.zx2c4.com/wireguard/windows/tunnel/winipcfg"
)

const tunName = "Veil"

func init() {
	tun.WintunTunnelType = "Veil"
}

func configureNetwork(t tun.Device, name string, c *Config) (func(), error) {
	var undo []func()
	restore := func() {
		for i := len(undo) - 1; i >= 0; i-- {
			undo[i]()
		}
	}
	nt, ok := t.(*tun.NativeTun)
	if !ok {
		return restore, fmt.Errorf("unexpected adapter type")
	}
	luid := winipcfg.LUID(nt.LUID())

	var v4, v6 []netip.Prefix
	for _, a := range c.Addresses {
		if a.Addr().Is4() {
			v4 = append(v4, a)
		} else {
			v6 = append(v6, a)
		}
	}
	if len(v4) > 0 {
		if err := luid.SetIPAddressesForFamily(winipcfg.AddressFamily(windows.AF_INET), v4); err != nil {
			return restore, err
		}
	}
	if len(v6) > 0 {
		luid.SetIPAddressesForFamily(winipcfg.AddressFamily(windows.AF_INET6), v6)
	}

	// low interface metric so Windows prefers our DNS and routes
	for _, fam := range []winipcfg.AddressFamily{windows.AF_INET, windows.AF_INET6} {
		if iface, err := luid.IPInterface(fam); err == nil {
			iface.UseAutomaticMetric = false
			iface.Metric = 0
			iface.NLMTU = uint32(c.MTU)
			iface.Set()
		}
	}

	if c.FullTunnel() && c.Endpoint.Addr().Is4() {
		if rows, err := winipcfg.GetIPForwardTable2(winipcfg.AddressFamily(windows.AF_INET)); err == nil {
			var best *winipcfg.MibIPforwardRow2
			for i := range rows {
				r := &rows[i]
				if r.InterfaceLUID == luid || r.DestinationPrefix.PrefixLength != 0 {
					continue
				}
				if best == nil || r.Metric < best.Metric {
					best = r
				}
			}
			if best != nil {
				ep := netip.PrefixFrom(c.Endpoint.Addr(), 32)
				gwLuid, gw := best.InterfaceLUID, best.NextHop.Addr()
				if err := gwLuid.AddRoute(ep, gw, 0); err == nil {
					undo = append(undo, func() { gwLuid.DeleteRoute(ep, gw) })
				}
			}
		}
	}

	for _, r := range c.Routes() {
		var hop netip.Addr
		if r.Addr().Is4() {
			hop = netip.IPv4Unspecified()
		} else {
			hop = netip.IPv6Unspecified()
		}
		if err := luid.AddRoute(r, hop, 0); err != nil {
			return restore, fmt.Errorf("route %s: %v", r, err)
		}
	}

	if len(c.DNS) > 0 {
		var d4, d6 []netip.Addr
		for _, d := range c.DNS {
			if d.Is4() {
				d4 = append(d4, d)
			} else {
				d6 = append(d6, d)
			}
		}
		if len(d4) > 0 {
			luid.SetDNS(winipcfg.AddressFamily(windows.AF_INET), d4, []string{"."})
		}
		if len(d6) > 0 {
			luid.SetDNS(winipcfg.AddressFamily(windows.AF_INET6), d6, []string{"."})
		}
		// flush cached answers so new lookups go through the tunnel
		if dnsapi, err := windows.LoadDLL("dnsapi.dll"); err == nil {
			if p, err := dnsapi.FindProc("DnsFlushResolverCache"); err == nil {
				p.Call()
			}
		}
	}
	return restore, nil
}
