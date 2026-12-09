package main

import (
	"bufio"
	"fmt"
	"os/exec"
	"strings"

	"golang.zx2c4.com/wireguard/tun"
)

const tunName = "utun"

func run(args ...string) (string, error) {
	out, err := exec.Command(args[0], args[1:]...).CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("%s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

func networkServices() []string {
	out, err := run("networksetup", "-listallnetworkservices")
	if err != nil {
		return nil
	}
	var list []string
	sc := bufio.NewScanner(strings.NewReader(out))
	first := true
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if first {
			first = false
			continue
		}
		if l == "" || strings.HasPrefix(l, "*") {
			continue
		}
		list = append(list, l)
	}
	return list
}

func configureNetwork(t tun.Device, name string, c *Config) (func(), error) {
	var undo []func()
	restore := func() {
		for i := len(undo) - 1; i >= 0; i-- {
			undo[i]()
		}
	}
	for _, a := range c.Addresses {
		ip := a.Addr().String()
		var err error
		if a.Addr().Is4() {
			_, err = run("ifconfig", name, "inet", ip+"/32", ip, "alias")
		} else {
			_, err = run("ifconfig", name, "inet6", a.String(), "alias")
		}
		if err != nil {
			return restore, err
		}
	}
	run("ifconfig", name, "mtu", fmt.Sprint(c.MTU), "up")

	if c.FullTunnel() {
		ep := c.Endpoint.Addr().String()
		if out, err := run("route", "-n", "get", ep); err == nil {
			gw := ""
			sc := bufio.NewScanner(strings.NewReader(out))
			for sc.Scan() {
				k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), ":")
				if ok && k == "gateway" {
					gw = strings.TrimSpace(v)
				}
			}
			if gw != "" {
				if _, err := run("route", "-q", "-n", "add", "-host", ep, gw); err == nil {
					undo = append(undo, func() { run("route", "-q", "-n", "delete", "-host", ep) })
				}
			}
		}
	}
	for _, r := range c.Routes() {
		fam := "-inet"
		if r.Addr().Is6() {
			fam = "-inet6"
		}
		if _, err := run("route", "-q", "-n", "add", fam, r.String(), "-interface", name); err != nil {
			return restore, err
		}
	}

	if len(c.DNS) > 0 {
		var servers []string
		for _, d := range c.DNS {
			servers = append(servers, d.String())
		}
		for _, svc := range networkServices() {
			old, err := run("networksetup", "-getdnsservers", svc)
			if err != nil {
				continue
			}
			prev := strings.Fields(old)
			if strings.Contains(old, "aren't any") {
				prev = []string{"empty"}
			}
			if _, err := run(append([]string{"networksetup", "-setdnsservers", svc}, servers...)...); err == nil {
				s, p := svc, prev
				undo = append(undo, func() { run(append([]string{"networksetup", "-setdnsservers", s}, p...)...) })
			}
		}
		run("dscacheutil", "-flushcache")
		run("killall", "-HUP", "mDNSResponder")
	}
	return restore, nil
}
