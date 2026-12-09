package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"golang.zx2c4.com/wireguard/tun"
)

const tunName = "veil0"

func run(args ...string) (string, error) {
	out, err := exec.Command(args[0], args[1:]...).CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("%s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

func configureNetwork(t tun.Device, name string, c *Config) (func(), error) {
	var undo []func()
	restore := func() {
		for i := len(undo) - 1; i >= 0; i-- {
			undo[i]()
		}
	}
	for _, a := range c.Addresses {
		if _, err := run("ip", "addr", "add", a.String(), "dev", name); err != nil {
			return restore, err
		}
	}
	if _, err := run("ip", "link", "set", name, "mtu", fmt.Sprint(c.MTU), "up"); err != nil {
		return restore, err
	}
	if c.FullTunnel() {
		// keep the encrypted traffic to the server on the normal connection
		out, err := run("ip", "route", "get", c.Endpoint.Addr().String())
		if err == nil {
			f := strings.Fields(out)
			args := []string{"ip", "route", "add", c.Endpoint.Addr().String()}
			for i := 0; i+1 < len(f); i++ {
				if f[i] == "via" || f[i] == "dev" {
					args = append(args, f[i], f[i+1])
				}
			}
			if _, err := run(args...); err == nil {
				ep := c.Endpoint.Addr().String()
				undo = append(undo, func() { run("ip", "route", "del", ep) })
			}
		}
	}
	for _, r := range c.Routes() {
		fam := "-4"
		if r.Addr().Is6() {
			fam = "-6"
		}
		if _, err := run("ip", fam, "route", "add", r.String(), "dev", name); err != nil {
			return restore, err
		}
	}
	if len(c.DNS) > 0 && os.Getenv("VEIL_NO_DNS") == "" {
		var servers []string
		for _, d := range c.DNS {
			servers = append(servers, d.String())
		}
		if _, err := exec.LookPath("resolvectl"); err == nil {
			run(append([]string{"resolvectl", "dns", name}, servers...)...)
			run("resolvectl", "domain", name, "~.")
		}
	}
	return restore, nil
}
