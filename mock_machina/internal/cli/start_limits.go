package cli

import (
	"errors"
	"fmt"
	"net"

	"github.com/demola234/tiny-tools/mock_machina/internal/clock"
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
	l := server.Limits{MaxBody: o.maxBody, Clock: clock.Real{}}
	host, _, _ := net.SplitHostPort(o.address(cfg))
	if o.rateSet || !isLoopback(host) {
		l.Rate, l.Burst = o.rate, o.burst
	}
	return l
}

func (s *session) limits() server.Limits { return s.rl.opts.limits(s.rl.cfg) }

func (o startOptions) checkLimits() error {
	if o.maxBody <= 0 || o.maxBody > server.MaxBodyCeiling {
		return UsageError(fmt.Errorf("--max-body must be between 1 and %d bytes (64 MiB)", server.MaxBodyCeiling))
	}
	if o.rate < 0 || o.burst < 1 || o.maxItems < 0 {
		return UsageError(errors.New("--rate-limit and --max-items can't be negative, and --rate-burst must be at least 1"))
	}
	return nil
}
