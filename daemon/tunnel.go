package main

import (
	"bufio"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun"
)

type Tunnel struct {
	cfg     *Config
	tun     tun.Device
	dev     *device.Device
	name    string
	restore func()
	since   time.Time
	once    sync.Once
}

type Stats struct {
	RxBytes       int64 `json:"rx"`
	TxBytes       int64 `json:"tx"`
	LastHandshake int64 `json:"handshake"` // unix seconds, 0 = never
}

func StartTunnel(c *Config) (*Tunnel, error) {
	if err := c.Resolve(); err != nil {
		return nil, err
	}
	t, err := tun.CreateTUN(tunName, c.MTU)
	if err != nil {
		return nil, fmt.Errorf("cannot create the network adapter: %v", err)
	}
	name, _ := t.Name()
	logger := device.NewLogger(device.LogLevelError, "veil: ")
	dev := device.NewDevice(t, conn.NewDefaultBind(), logger)
	if err := dev.IpcSet(c.UAPI()); err != nil {
		dev.Close()
		return nil, fmt.Errorf("bad configuration: %v", err)
	}
	if err := dev.Up(); err != nil {
		dev.Close()
		return nil, err
	}
	restore, err := configureNetwork(t, name, c)
	if err != nil {
		if restore != nil {
			restore()
		}
		dev.Close()
		return nil, fmt.Errorf("cannot set up routes: %v", err)
	}
	return &Tunnel{cfg: c, tun: t, dev: dev, name: name, restore: restore, since: time.Now()}, nil
}

func (t *Tunnel) Stop() {
	t.once.Do(func() {
		if t.restore != nil {
			t.restore()
		}
		t.dev.Close()
	})
}

func (t *Tunnel) Stats() Stats {
	var s Stats
	text, err := t.dev.IpcGet()
	if err != nil {
		return s
	}
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		k, v, _ := strings.Cut(sc.Text(), "=")
		n, _ := strconv.ParseInt(v, 10, 64)
		switch k {
		case "rx_bytes":
			s.RxBytes += n
		case "tx_bytes":
			s.TxBytes += n
		case "last_handshake_time_sec":
			if n > s.LastHandshake {
				s.LastHandshake = n
			}
		}
	}
	return s
}
