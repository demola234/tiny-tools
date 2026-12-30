package server

import (
	"context"
	"fmt"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/demola234/tiny-tools/mock_machina/internal/clock"
	"github.com/demola234/tiny-tools/mock_machina/internal/model"
	"github.com/demola234/tiny-tools/mock_machina/internal/tmpl"
)

// File downloads (P10b-4): a templated file name, a speed, and where a
// truncated body stops.

// tick is how often a slow body sends its next piece.
const tick = 100 * time.Millisecond

func compileDownload(rt *model.Route) (*tmpl.Text, error) {
	if rt.Download == "" {
		return nil, nil
	}
	t, err := tmpl.Parse(rt.Download)
	if err != nil {
		return nil, fmt.Errorf("route %s download: %w", rt.ID, err)
	}
	return &t, nil
}

// attach names the file a 2xx answer is saved as.
func (x *exchange) attach(h http.Header, status int) {
	if x.download == nil || status < 200 || status >= 300 {
		return
	}
	name := strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r < ' ' || r == 0x7f {
			return '_'
		}
		return r
	}, fmt.Sprint(x.download.Eval(x.env())))
	if v := mime.FormatMediaType("attachment", map[string]string{"filename": name}); v != "" {
		h.Set("Content-Disposition", v)
	}
}

// trickle writes data at speed bytes a second, a tenth of a second's worth
// at a time; 0 writes it at once. It stops when the client goes away.
func trickle(ctx context.Context, w http.ResponseWriter, data []byte, speed int64, clk clock.Clock) {
	if speed <= 0 {
		_, _ = w.Write(data)
		return
	}
	piece := int(max(speed*int64(tick)/int64(time.Second), 1))
	rc := http.NewResponseController(w)
	for len(data) > 0 {
		n := min(piece, len(data))
		if _, err := w.Write(data[:n]); err != nil {
			return
		}
		_ = rc.Flush()
		data = data[n:]
		if len(data) > 0 && clk.Sleep(ctx, tick) != nil {
			return
		}
	}
}

// cutAt is where a truncated body of size bytes stops: at, or half way.
func cutAt(size int, at float64) int {
	if at <= 0 || at >= 1 {
		return size / 2
	}
	return int(float64(size) * at)
}
