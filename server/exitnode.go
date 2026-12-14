package main

// A userspace "exit node": WireGuard packets from the phones and laptops go into a
// gVisor network stack, and every TCP/UDP connection is re-made from this computer
// with ordinary sockets. Windows needs no NAT, routing or admin rights for this.

import (
	"context"
	"io"
	"log"
	"net"
	"net/netip"
	"os"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"golang.zx2c4.com/wireguard/tun"
	"gvisor.dev/gvisor/pkg/buffer"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/link/channel"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv6"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/icmp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/udp"
	"gvisor.dev/gvisor/pkg/waiter"
)

type exitTun struct {
	ep       *channel.Endpoint
	stack    *stack.Stack
	events   chan tun.Event
	incoming chan *buffer.View
	notify   *channel.NotificationHandle
	mtu      int
	closed   atomic.Bool

	serverIP netip.Addr
	dns      *DNSProxy
	// devAPI receives TCP connections to port 80 of the server's tunnel address (the device API)
	devAPI func(net.Conn)

	ActiveTCP atomic.Int64
	ActiveUDP atomic.Int64
}

func newExitTun(serverIP netip.Addr, mtu int, dns *DNSProxy) (*exitTun, error) {
	s := stack.New(stack.Options{
		NetworkProtocols:   []stack.NetworkProtocolFactory{ipv4.NewProtocol, ipv6.NewProtocol},
		TransportProtocols: []stack.TransportProtocolFactory{tcp.NewProtocol, udp.NewProtocol, icmp.NewProtocol4, icmp.NewProtocol6},
	})
	t := &exitTun{
		ep: channel.New(1024, uint32(mtu), ""), stack: s, events: make(chan tun.Event, 4),
		incoming: make(chan *buffer.View, 256), mtu: mtu, serverIP: serverIP, dns: dns,
	}
	sack := tcpip.TCPSACKEnabled(true)
	s.SetTransportProtocolOption(tcp.ProtocolNumber, &sack)
	t.notify = t.ep.AddNotify(t)
	if err := s.CreateNIC(1, t.ep); err != nil {
		return nil, errorf("CreateNIC: %v", err)
	}
	// accept packets for any address and answer as any address
	s.SetPromiscuousMode(1, true)
	s.SetSpoofing(1, true)
	s.SetRouteTable([]tcpip.Route{
		{Destination: header.IPv4EmptySubnet, NIC: 1},
		{Destination: header.IPv6EmptySubnet, NIC: 1},
	})
	tcpFwd := tcp.NewForwarder(s, 0, 4096, t.handleTCP)
	s.SetTransportProtocolHandler(tcp.ProtocolNumber, tcpFwd.HandlePacket)
	udpFwd := udp.NewForwarder(s, t.handleUDP)
	s.SetTransportProtocolHandler(udp.ProtocolNumber, udpFwd.HandlePacket)
	t.events <- tun.EventUp
	return t, nil
}

// ---- tun.Device ----
func (t *exitTun) Name() (string, error)    { return "veil-exit", nil }
func (t *exitTun) File() *os.File           { return nil }
func (t *exitTun) Events() <-chan tun.Event { return t.events }
func (t *exitTun) MTU() (int, error)        { return t.mtu, nil }
func (t *exitTun) BatchSize() int           { return 1 }

func (t *exitTun) Read(buf [][]byte, sizes []int, offset int) (int, error) {
	view, ok := <-t.incoming
	if !ok {
		return 0, os.ErrClosed
	}
	n, err := view.Read(buf[0][offset:])
	view.Release()
	if err != nil {
		return 0, err
	}
	sizes[0] = n
	return 1, nil
}

func (t *exitTun) Write(bufs [][]byte, offset int) (int, error) {
	for _, b := range bufs {
		p := b[offset:]
		if len(p) == 0 {
			continue
		}
		pkb := stack.NewPacketBuffer(stack.PacketBufferOptions{Payload: buffer.MakeWithData(p)})
		switch p[0] >> 4 {
		case 4:
			t.ep.InjectInbound(header.IPv4ProtocolNumber, pkb)
		case 6:
			t.ep.InjectInbound(header.IPv6ProtocolNumber, pkb)
		default:
			pkb.DecRef()
			return 0, syscall.EAFNOSUPPORT
		}
		pkb.DecRef()
	}
	return len(bufs), nil
}

func (t *exitTun) WriteNotify() {
	pkt := t.ep.Read()
	if pkt == nil {
		return
	}
	view := pkt.ToView()
	pkt.DecRef()
	if t.closed.Load() {
		view.Release()
		return
	}
	t.incoming <- view
}

func (t *exitTun) Close() error {
	if t.closed.Swap(true) {
		return nil
	}
	t.stack.RemoveNIC(1)
	t.stack.Close()
	t.ep.RemoveNotify(t.notify)
	t.ep.Close()
	close(t.events)
	close(t.incoming)
	return nil
}

// ---- forwarding ----
func addrPort(a tcpip.Address, port uint16) netip.AddrPort {
	ip, _ := netip.AddrFromSlice(a.AsSlice())
	return netip.AddrPortFrom(ip.Unmap(), port)
}

// blocked destinations: the computer's own services and multicast/broadcast
func (t *exitTun) allowed(dst netip.AddrPort) bool {
	a := dst.Addr()
	if a.IsMulticast() || a.IsUnspecified() || a == netip.AddrFrom4([4]byte{255, 255, 255, 255}) {
		return false
	}
	return true
}

func (t *exitTun) handleTCP(r *tcp.ForwarderRequest) {
	id := r.ID()
	dst := addrPort(id.LocalAddress, id.LocalPort)
	if dst.Addr() == t.serverIP && dst.Port() == 80 && t.devAPI != nil {
		var wq waiter.Queue
		ep, terr := r.CreateEndpoint(&wq)
		if terr != nil {
			r.Complete(true)
			return
		}
		r.Complete(false)
		go t.devAPI(gonet.NewTCPConn(&wq, ep))
		return
	}
	if !t.allowed(dst) || dst.Addr() == t.serverIP {
		r.Complete(true)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var d net.Dialer
	out, err := d.DialContext(ctx, "tcp", dst.String())
	if err != nil {
		r.Complete(true) // send RST
		return
	}
	var wq waiter.Queue
	ep, terr := r.CreateEndpoint(&wq)
	if terr != nil {
		r.Complete(true)
		out.Close()
		return
	}
	r.Complete(false)
	ep.SocketOptions().SetKeepAlive(true)
	in := gonet.NewTCPConn(&wq, ep)
	t.ActiveTCP.Add(1)
	go func() {
		defer t.ActiveTCP.Add(-1)
		pipe(in, out)
	}()
}

func pipe(a, b net.Conn) {
	var wg sync.WaitGroup
	wg.Add(2)
	cp := func(dst, src net.Conn) {
		defer wg.Done()
		io.Copy(dst, src)
		if c, ok := dst.(interface{ CloseWrite() error }); ok {
			c.CloseWrite()
		} else {
			dst.Close()
		}
	}
	go cp(a, b)
	go cp(b, a)
	wg.Wait()
	a.Close()
	b.Close()
}

func (t *exitTun) handleUDP(r *udp.ForwarderRequest) {
	id := r.ID()
	dst := addrPort(id.LocalAddress, id.LocalPort)
	if !t.allowed(dst) {
		return
	}
	var wq waiter.Queue
	ep, terr := r.CreateEndpoint(&wq)
	if terr != nil {
		return
	}
	in := gonet.NewUDPConn(&wq, ep)
	// DNS sent to the server's tunnel address goes to Veil's own DNS proxy
	if dst.Addr() == t.serverIP && dst.Port() == 53 && t.dns != nil {
		go t.dns.serveConn(in)
		return
	}
	if dst.Addr() == t.serverIP {
		in.Close()
		return
	}
	out, err := net.Dial("udp", dst.String())
	if err != nil {
		in.Close()
		return
	}
	t.ActiveUDP.Add(1)
	go func() {
		defer t.ActiveUDP.Add(-1)
		relayUDP(in, out, 2*time.Minute)
	}()
	return
}

func relayUDP(in, out net.Conn, idle time.Duration) {
	done := make(chan struct{}, 2)
	cp := func(dst, src net.Conn) {
		buf := make([]byte, 65535)
		for {
			src.SetReadDeadline(time.Now().Add(idle))
			n, err := src.Read(buf)
			if err != nil {
				break
			}
			if _, err := dst.Write(buf[:n]); err != nil {
				break
			}
		}
		done <- struct{}{}
	}
	go cp(out, in)
	go cp(in, out)
	<-done
	in.Close()
	out.Close()
	<-done
}

type simpleErr string

func (e simpleErr) Error() string { return string(e) }
func errorf(f string, a ...any) error {
	log.Printf(f, a...)
	return simpleErr(sprintf(f, a...))
}
