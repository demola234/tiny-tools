package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strconv"
	"strings"

	"github.com/demola234/tiny-tools/mock_machina/internal/clock"
	"github.com/demola234/tiny-tools/mock_machina/internal/control"
	"github.com/demola234/tiny-tools/mock_machina/internal/model"
	"github.com/demola234/tiny-tools/mock_machina/internal/server"
)

// Defaults for the inbound limits (H-3).
const (
	defaultRate     = 50
	defaultBurst    = 100
	defaultMaxItems = 1000
)

// limits are the inbound limits start serves with. The body and collection
// limits always apply. The rate limit applies once other machines can reach
// the mock, like the outbound check: on loopback a test suite or load test
// hammering the mock is the normal case. --rate-limit set explicitly applies
// either way.
func (o startOptions) limits(cfg model.Config) server.Limits {
	l := server.Limits{MaxBody: o.maxBody, Clock: clock.Real{}, Client: o.forwarded().Client}
	host, _, _ := net.SplitHostPort(o.address(cfg))
	if o.rateSet || o.isHosted() || !isLoopback(host) {
		l.Rate, l.Burst = o.rate, o.burst
	}
	return l
}

func (s *session) limits() server.Limits { return s.rl.opts.limits(s.rl.cfg) }

func (o startOptions) checkLimits() error {
	if o.maxBody <= 0 || o.maxBody > server.MaxBodyCeiling {
		return UsageError(fmt.Errorf("--max-body must be between 1 and %d bytes (64 MiB)", server.MaxBodyCeiling))
	}
	if o.logFormat != "text" && o.logFormat != "json" {
		return UsageError(fmt.Errorf("--log-format is text or json, not %q", o.logFormat))
	}
	if _, err := o.trustedProxies(); err != nil {
		return UsageError(err)
	}
	if o.rate < 0 || o.burst < 1 || o.maxItems < 0 {
		return UsageError(errors.New("--rate-limit and --max-items can't be negative, and --rate-burst must be at least 1"))
	}
	return nil
}

const trustedProxiesEnv = "MOCKMACHINA_TRUSTED_PROXIES"

// trustedProxies parses --trusted-proxy and the environment variable: IP
// addresses or ranges.
func (o startOptions) trustedProxies() ([]netip.Prefix, error) {
	items := append([]string(nil), o.trusted...)
	for a := range strings.SplitSeq(os.Getenv(trustedProxiesEnv), ",") {
		if a = strings.TrimSpace(a); a != "" {
			items = append(items, a)
		}
	}
	out := make([]netip.Prefix, 0, len(items))
	for _, a := range items {
		if p, err := netip.ParsePrefix(a); err == nil {
			out = append(out, p.Masked())
			continue
		}
		ip, err := netip.ParseAddr(a)
		if err != nil {
			return nil, fmt.Errorf("--trusted-proxy %q isn't an IP address or range, like 10.0.0.0/8", a)
		}
		out = append(out, netip.PrefixFrom(ip.Unmap(), ip.Unmap().BitLen()))
	}
	return out, nil
}

func (o startOptions) forwarded() server.Forwarded {
	p, _ := o.trustedProxies()
	return server.Forwarded{Trusted: p}
}

func (o startOptions) proxiesSetting() control.Setting {
	p, _ := o.trustedProxies()
	if len(p) == 0 {
		return control.Setting{Name: "Trusted proxies", Value: "none", From: "forwarded headers are ignored"}
	}
	names := make([]string, len(p))
	for i, x := range p {
		names[i] = x.String()
	}
	return control.Setting{Name: "Trusted proxies", Value: strings.Join(names, ", "), From: "--trusted-proxy"}
}

// envPort is $PORT, which hosting platforms set to the port to listen on.
// It counts when --port isn't given, ahead of config.yaml.
func envPort() (int, bool) {
	p, err := strconv.Atoi(os.Getenv("PORT"))
	return p, err == nil && p > 0 && p < 65536
}

// handler is everything the HTTP port answers: gRPC first when it shares the
// port, so the limits don't read its streams, then the limits in front of
// the mock and the control API.
func (s *session) handler() http.Handler {
	h := s.limits().Handler(s.rl.handler())
	if s.grpc == nil || s.grpcLn != nil {
		return h
	}
	g := s.grpc
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.ProtoMajor == 2 && strings.HasPrefix(req.Header.Get("Content-Type"), "application/grpc") {
			g.ServeHTTP(w, req)
			return
		}
		h.ServeHTTP(w, req)
	})
}

// runLog writes start's log: text lines, or with --log-format json one
// JSON object per line through log/slog.
type runLog struct {
	text *syncWriter
	json *slog.Logger
}

func newRunLog(w io.Writer, json bool) *runLog {
	l := &runLog{text: &syncWriter{w: w}}
	if json {
		l.json = slog.New(slog.NewJSONHandler(w, nil))
	}
	return l
}

func (l *runLog) line(text string) {
	if l.json != nil {
		l.json.Info(text)
		return
	}
	l.text.line(text)
}

func (l *runLog) request(r server.Request) {
	if l.json == nil {
		l.text.line(formatRequest(r))
		return
	}
	attrs := []slog.Attr{slog.String("method", r.Method), slog.String("path", r.Path), slog.Int("status", r.Status)}
	add := func(k, v string) {
		if v != "" {
			attrs = append(attrs, slog.String(k, v))
		}
	}
	add("route", r.Route)
	add("state", r.State)
	add("reason", string(r.Reason))
	add("problem", string(r.Problem))
	add("detail", r.Detail)
	add("fault", string(r.Fault))
	add("grpc_code", r.GRPCCode)
	add("closest", r.Suggestion)
	if r.Rule > 0 {
		attrs = append(attrs, slog.Int("rule", r.Rule))
	}
	if r.Proxied {
		attrs = append(attrs, slog.Bool("proxied", true))
	}
	if r.Webhook {
		attrs = append(attrs, slog.Bool("webhook", true))
	}
	attrs = append(attrs, slog.Float64("duration_ms", float64(r.Duration.Microseconds())/1000))
	l.json.LogAttrs(context.Background(), slog.LevelInfo, "request", attrs...)
}
