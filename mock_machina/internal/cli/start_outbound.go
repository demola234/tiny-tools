package cli

import (
	"net"
	"os"
	"strconv"
	"strings"

	"github.com/demola234/tiny-tools/mock_machina/internal/control"
	"github.com/demola234/tiny-tools/mock_machina/internal/model"
	"github.com/demola234/tiny-tools/mock_machina/internal/server"
)

const allowOutboundEnv = "MOCKMACHINA_ALLOW_OUTBOUND"

// outbound is where webhooks and the proxy may connect. On this machine
// only, anywhere: calling a backend on localhost is the normal case. Once
// other machines can reach the mock, a request could steer a templated
// webhook at this machine or the network it sits on, so private, loopback
// and link-local addresses are refused unless --allow-outbound or the
// environment variable names them (H-1). It is never read from config.yaml,
// so a contract can't switch it off for whoever runs it (H-2). The proxy
// target is chosen by whoever starts the mock, so it's allowed.
func (o startOptions) outbound(cfg model.Config) server.Outbound {
	host, _, _ := net.SplitHostPort(o.address(cfg))
	out := server.Outbound{Restrict: o.isHosted() || !isLoopback(host), Setting: "--allow-outbound (or " + allowOutboundEnv + ")"}
	out.Allow = append(out.Allow, o.allowOut...)
	for a := range strings.SplitSeq(os.Getenv(allowOutboundEnv), ",") {
		if a = strings.TrimSpace(a); a != "" {
			out.Allow = append(out.Allow, a)
		}
	}
	// Hosted, config.yaml comes from the contract's author, so only a
	// --proxy given by whoever runs the mock is allowed.
	if target := o.proxyTarget(cfg); target != nil && (!o.isHosted() || o.proxy != "") {
		out.Allow = append(out.Allow, target.Hostname())
	}
	return out
}

// outboundSetting is the Settings view's line for the outbound check.
func (o startOptions) outboundSetting(cfg model.Config) control.Setting {
	out := o.outbound(cfg)
	if !out.Restrict {
		return control.Setting{Name: "Outbound requests", Value: "any address", From: "only this machine can reach the mock"}
	}
	v := "public addresses only"
	if len(out.Allow) > 0 {
		v += ", and " + strings.Join(out.Allow, ", ")
	}
	from := "other machines can reach the mock"
	if o.isHosted() {
		from = "hosted"
	}
	return control.Setting{Name: "Outbound requests", Value: v, From: from}
}

const hostedEnv = "MOCKMACHINA_HOSTED"

// isHosted reports hosted mode: --hosted, or MOCKMACHINA_HOSTED set to a
// true value. Never config.yaml: a contract can't decide it (H-2).
func (o startOptions) isHosted() bool {
	if o.hosted {
		return true
	}
	v, err := strconv.ParseBool(os.Getenv(hostedEnv))
	return err == nil && v
}
