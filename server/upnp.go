package main

import (
	"context"
	"errors"
	"time"

	"github.com/huin/goupnp/dcps/internetgateway2"
)

type portMapper interface {
	AddPortMappingCtx(ctx context.Context, NewRemoteHost string, NewExternalPort uint16, NewProtocol string, NewInternalPort uint16, NewInternalClient string, NewEnabled bool, NewPortMappingDescription string, NewLeaseDuration uint32) error
	DeletePortMappingCtx(ctx context.Context, NewRemoteHost string, NewExternalPort uint16, NewProtocol string) error
}

func gateways(ctx context.Context) []portMapper {
	var out []portMapper
	if c, _, err := internetgateway2.NewWANIPConnection2ClientsCtx(ctx); err == nil {
		for _, x := range c {
			out = append(out, x)
		}
	}
	if c, _, err := internetgateway2.NewWANIPConnection1ClientsCtx(ctx); err == nil {
		for _, x := range c {
			out = append(out, x)
		}
	}
	if c, _, err := internetgateway2.NewWANPPPConnection1ClientsCtx(ctx); err == nil {
		for _, x := range c {
			out = append(out, x)
		}
	}
	return out
}

// upnpMap asks the home router to forward the VPN port to this computer.
func upnpMap(port int, lanIP string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	gws := gateways(ctx)
	if len(gws) == 0 {
		return errors.New("the router does not answer UPnP (it may be turned off)")
	}
	var last error
	for _, g := range gws {
		if err := g.AddPortMappingCtx(ctx, "", uint16(port), "UDP", uint16(port), lanIP, true, "Veil VPN", 0); err == nil {
			return nil
		} else {
			last = err
		}
	}
	return last
}

func upnpUnmap(port int) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, g := range gateways(ctx) {
		g.DeletePortMappingCtx(ctx, "", uint16(port), "UDP")
	}
}
