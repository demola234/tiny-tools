package control

import (
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/demola234/tiny-tools/mock_machina/internal/server"
)

// metrics counts requests for GET /__mockmachina/metrics, in Prometheus's
// text format, written by hand to keep the binary small (H-5). Reset clears
// them, like every other count the mock keeps.
type metrics struct {
	mu        sync.Mutex
	requests  map[metricKey]int
	durations map[string]*duration
}

type metricKey struct{ kind, route, status string }

type duration struct {
	sum   float64
	count int
}

func newMetrics() *metrics {
	return &metrics{requests: map[metricKey]int{}, durations: map[string]*duration{}}
}

func kindOf(r server.Request) string {
	switch {
	case r.Webhook:
		return "webhook"
	case r.Proxied:
		return "proxy"
	case r.GRPCCode != "":
		return "grpc"
	default:
		return "http"
	}
}

func (m *metrics) record(r server.Request) {
	status := strconv.Itoa(r.Status)
	if r.GRPCCode != "" {
		status = r.GRPCCode
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.requests[metricKey{kindOf(r), r.Route, status}]++
	d := m.durations[r.Route]
	if d == nil {
		d = &duration{}
		m.durations[r.Route] = d
	}
	d.sum += r.Duration.Seconds()
	d.count++
}

func (m *metrics) reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	clear(m.requests)
	clear(m.durations)
}

// label quotes a label value as Prometheus's text format wants: only \, "
// and newlines are escaped.
func label(v string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(v) + `"`
}

func (m *metrics) write(w http.ResponseWriter, routes int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var b strings.Builder
	b.WriteString("# HELP mockmachina_routes Routes the mock serves.\n# TYPE mockmachina_routes gauge\n")
	fmt.Fprintf(&b, "mockmachina_routes %d\n", routes)
	b.WriteString("# HELP mockmachina_requests_total Requests answered since start or reset, by kind, route and status.\n# TYPE mockmachina_requests_total counter\n")
	keys := slices.SortedFunc(maps.Keys(m.requests), func(a, b metricKey) int {
		return strings.Compare(a.kind+"\x00"+a.route+"\x00"+a.status, b.kind+"\x00"+b.route+"\x00"+b.status)
	})
	for _, k := range keys {
		fmt.Fprintf(&b, "mockmachina_requests_total{kind=%s,route=%s,status=%s} %d\n", label(k.kind), label(k.route), label(k.status), m.requests[k])
	}
	b.WriteString("# HELP mockmachina_request_duration_seconds Time to answer, by route.\n# TYPE mockmachina_request_duration_seconds summary\n")
	for _, route := range slices.Sorted(maps.Keys(m.durations)) {
		d := m.durations[route]
		fmt.Fprintf(&b, "mockmachina_request_duration_seconds_sum{route=%s} %g\n", label(route), d.sum)
		fmt.Fprintf(&b, "mockmachina_request_duration_seconds_count{route=%s} %d\n", label(route), d.count)
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	_, _ = io.WriteString(w, b.String())
}
