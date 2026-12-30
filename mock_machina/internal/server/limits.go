package server

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/demola234/tiny-tools/mock_machina/internal/clock"
)

// Limits keeps one client from exhausting a mock that others can reach.
// Zero values switch a limit off.
type Limits struct {
	// MaxBody is the largest request body accepted, in bytes. Bigger ones
	// get 413 before any route sees them.
	MaxBody int64
	// Rate is how many requests a second one client may send, on average,
	// with bursts of up to Burst. More get 429 with Retry-After.
	Rate  float64
	Burst int
	// Client names the client a request comes from, for the rate limit. It
	// defaults to the connection's IP address.
	Client func(*http.Request) string
	Clock  clock.Clock
}

// DefaultMaxBody is the body limit start uses unless told otherwise.
const DefaultMaxBody = 1 << 20

// Handler applies the limits in front of next.
func (l Limits) Handler(next http.Handler) http.Handler {
	if l.Clock == nil {
		l.Clock = clock.Real{}
	}
	if l.Client == nil {
		l.Client = remoteIP
	}
	var rl *rateLimiter
	if l.Rate > 0 {
		rl = &rateLimiter{rate: l.Rate, burst: float64(max(l.Burst, 1)), clock: l.Clock, buckets: map[string]*bucket{}}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if rl != nil && !rl.admit(w, l.Client(req)) {
			return
		}
		if l.MaxBody > 0 && !readBody(w, req, l.MaxBody) {
			return
		}
		next.ServeHTTP(w, req)
	})
}

// admit answers 429 and returns false when the client is over its rate.
func (r *rateLimiter) admit(w http.ResponseWriter, client string) bool {
	wait, ok := r.allow(client)
	if !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
		writeLimitProblem(w, http.StatusTooManyRequests, "rate_limited",
			fmt.Sprintf("more than %g requests a second from this client; slow down or raise --rate-limit", r.rate))
	}
	return ok
}

// readBody reads the body, up to one byte past limit so a body without a
// length is caught too, and hands the handler what was read. It answers 413
// and returns false when the body is too big.
func readBody(w http.ResponseWriter, req *http.Request, limit int64) bool {
	if req.Body == nil || req.Body == http.NoBody {
		return true
	}
	if req.ContentLength > limit {
		tooLarge(w, limit)
		return false
	}
	if req.ContentLength >= 0 {
		// The length is known and within the limit, so the route reads the
		// body itself, at the pace its state sets (uploadSpeed).
		return true
	}
	data, err := io.ReadAll(io.LimitReader(req.Body, limit+1))
	if err != nil {
		writeLimitProblem(w, http.StatusBadRequest, "bad_body", "couldn't read the request body: "+err.Error())
		return false
	}
	if int64(len(data)) > limit {
		tooLarge(w, limit)
		return false
	}
	req.Body = io.NopCloser(bytes.NewReader(data))
	return true
}

func tooLarge(w http.ResponseWriter, limit int64) {
	w.Header().Set("Connection", "close")
	writeLimitProblem(w, http.StatusRequestEntityTooLarge, "body_too_large",
		fmt.Sprintf("the request body is over %d bytes; send less or raise --max-body", limit))
}

func writeLimitProblem(w http.ResponseWriter, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, "{\"error\":%q,\"message\":%q}\n", code, msg)
}

func remoteIP(req *http.Request) string {
	host, _, err := net.SplitHostPort(req.RemoteAddr)
	if err != nil {
		return req.RemoteAddr
	}
	return host
}

type bucket struct {
	tokens float64
	last   time.Time
}

// rateLimiter is a token bucket per client. Buckets that have refilled are
// dropped as it goes, so idle clients don't pile up.
type rateLimiter struct {
	mu      sync.Mutex
	rate    float64
	burst   float64
	clock   clock.Clock
	buckets map[string]*bucket
	sweep   time.Time
}

func (r *rateLimiter) allow(client string) (time.Duration, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.clock.Now()
	if now.Sub(r.sweep) > time.Minute {
		for k, b := range r.buckets {
			if b.tokens+now.Sub(b.last).Seconds()*r.rate >= r.burst {
				delete(r.buckets, k)
			}
		}
		r.sweep = now
	}
	b, ok := r.buckets[client]
	if !ok {
		b = &bucket{tokens: r.burst, last: now}
		r.buckets[client] = b
	}
	b.tokens = min(r.burst, b.tokens+now.Sub(b.last).Seconds()*r.rate)
	b.last = now
	if b.tokens < 1 {
		return time.Duration((1 - b.tokens) / r.rate * float64(time.Second)), false
	}
	b.tokens--
	return 0, true
}
