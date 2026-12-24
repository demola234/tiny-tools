package cli

import (
	"cmp"
	"net"
	"os"
	"strconv"

	"github.com/demola234/tiny-tools/mock_machina/internal/control"
	"github.com/demola234/tiny-tools/mock_machina/internal/model"
)

// settings lists what the mock runs with for the dashboard's Settings view,
// and where each value came from. It never includes the control token.
func (o startOptions) settings(cfg model.Config, listening string) []control.Setting {
	def := model.DefaultConfig()
	from := func(flag bool, flagName string, inConfig bool) string {
		switch {
		case flag:
			return flagName
		case inConfig:
			return "config.yaml"
		default:
			return "default"
		}
	}
	onOff := func(on bool) string {
		if on {
			return "on"
		}
		return "off"
	}
	seedFrom := "picked at start"
	if o.seed != 0 {
		seedFrom = "--seed"
	} else if cfg.Seed != 0 {
		seedFrom = "config.yaml"
	}
	proxy, proxyFrom := cmp.Or(o.proxy, cfg.Proxy, "none"), from(o.proxy != "", "--proxy", cfg.Proxy != "")
	if proxy == "none" {
		proxyFrom = ""
	}
	scheme := "http"
	if o.https || o.tlsCert != "" {
		scheme = "https"
	}
	hostedFrom := from(o.hosted, "--hosted", o.isHosted())
	if hostedFrom == "config.yaml" {
		hostedFrom = hostedEnv
	}
	addressFrom := from(o.hostSet || o.portSet, "--host / --port", cfg.Host != def.Host || cfg.Ports.Mock != def.Ports.Mock)
	if _, ok := envPort(); ok && !o.portSet {
		addressFrom = "PORT"
	}
	return []control.Setting{
		{Name: "Address", Value: scheme + "://" + listening, From: addressFrom},
		{Name: "Real backend", Value: proxy, From: proxyFrom},
		{Name: "Seed", Value: strconv.FormatUint(o.source.Value(), 10), From: seedFrom},
		{Name: "Locale", Value: cfg.Locale, From: from(false, "", cfg.Locale != def.Locale)},
		{Name: "CORS headers", Value: onOff(!o.noCORS), From: from(o.noCORS, "--no-cors", false)},
		{Name: "X-Mock headers", Value: onOff(!o.noMockHdrs), From: from(o.noMockHdrs, "--no-mock-headers", false)},
		{Name: "Request validation", Value: onOff(!o.noValidate), From: from(o.noValidate, "--no-request-validation", false)},
		{Name: "Watching for changes", Value: "every " + o.watchEvery.String(), From: from(o.watchEvery != defaultWatchEvery, "--watch-interval", false)},
		{Name: "Hosted mode", Value: onOff(o.isHosted()), From: hostedFrom},
		o.outboundSetting(cfg),
		o.proxiesSetting(),
		{Name: "Control token", Value: o.tokenSource(cfg)},
		{Name: "Project folder", Value: o.dir},
	}
}

// tokenSource says where the control token comes from, never what it is.
func (o startOptions) tokenSource(cfg model.Config) string {
	host, _, _ := net.SplitHostPort(o.address(cfg))
	switch {
	case isLoopback(host):
		return "not needed: only this machine can reach the mock"
	case os.Getenv(controlTokenEnv) != "":
		return "from " + controlTokenEnv
	default:
		return "made up at start; start printed it"
	}
}
