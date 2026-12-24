package server_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/demola234/tiny-tools/mock_machina/internal/model"
	"github.com/demola234/tiny-tools/mock_machina/internal/server"
)

type stepClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *stepClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (*stepClock) Sleep(context.Context, time.Duration) error { return nil }

func (c *stepClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func echoBody() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_, _ = w.Write(b)
	})
}

func TestLimits_Body(t *testing.T) {
	t.Parallel()

	h := server.Limits{MaxBody: 10}.Handler(echoBody())
	for name, tc := range map[string]struct {
		body    string
		chunked bool
		status  int
	}{
		"under":            {"0123456789", false, http.StatusOK},
		"over":             {"0123456789!", false, http.StatusRequestEntityTooLarge},
		"over, no length":  {"0123456789!", true, http.StatusRequestEntityTooLarge},
		"under, no length": {"short", true, http.StatusOK},
	} {
		req := httptest.NewRequestWithContext(t.Context(), "POST", "/x", strings.NewReader(tc.body))
		if tc.chunked {
			req.ContentLength = -1
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.status {
			t.Errorf("%s: status %d, want %d", name, rec.Code, tc.status)
		}
		if tc.status == http.StatusOK && rec.Body.String() != tc.body {
			t.Errorf("%s: the handler got %q, want the whole body", name, rec.Body)
		}
		if tc.status == http.StatusRequestEntityTooLarge && !strings.Contains(rec.Body.String(), `"error":"body_too_large"`) {
			t.Errorf("%s: body %s", name, rec.Body)
		}
	}
}

func TestLimits_Rate(t *testing.T) {
	t.Parallel()

	clk := &stepClock{now: time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)}
	h := server.Limits{Rate: 2, Burst: 3, Clock: clk}.Handler(echoBody())
	send := func(ip string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), "GET", "/x", nil)
		req.RemoteAddr = ip + ":5000"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	for i := range 3 {
		if rec := send("203.0.113.1"); rec.Code != http.StatusOK {
			t.Fatalf("request %d within the burst = %d", i+1, rec.Code)
		}
	}
	rec := send("203.0.113.1")
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "1" {
		t.Errorf("over the burst = %d, Retry-After %q", rec.Code, rec.Header().Get("Retry-After"))
	}
	if rec := send("203.0.113.2"); rec.Code != http.StatusOK {
		t.Errorf("another client = %d; each client has its own bucket", rec.Code)
	}
	clk.advance(500 * time.Millisecond)
	if rec := send("203.0.113.1"); rec.Code != http.StatusOK {
		t.Errorf("after half a second at 2/s = %d, want one more allowed", rec.Code)
	}
	if rec := send("203.0.113.1"); rec.Code != http.StatusTooManyRequests {
		t.Errorf("and the next = %d, want 429", rec.Code)
	}
}

func TestLimits_CollectionFull(t *testing.T) {
	t.Parallel()

	mem := server.NewMemory()
	mem.SetItemLimit(2)
	p := &model.Project{Routes: []*model.Route{{
		ID: "cart.items", Method: model.MethodCRUD, Path: "/cart", Mode: model.ModeActive, Active: "ok",
		CRUD: &model.CRUD{Collection: "cart", IDField: "id"}, States: model.States{{Name: "ok", State: &model.State{}}},
	}}}
	h, err := server.New(p, server.Options{Memory: mem})
	if err != nil {
		t.Fatal(err)
	}
	codes := make([]int, 0, 3)
	for range 3 {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), "POST", "/cart", strings.NewReader(`{"sku":"TEE"}`)))
		codes = append(codes, rec.Code)
		if rec.Code == http.StatusInsufficientStorage {
			var body map[string]string
			_ = json.Unmarshal(rec.Body.Bytes(), &body)
			if body["error"] != "collection_full" {
				t.Errorf("full collection body %v", body)
			}
		}
	}
	if codes[0] != 201 || codes[1] != 201 || codes[2] != http.StatusInsufficientStorage {
		t.Errorf("POST codes %v, want 201 201 507", codes)
	}
	if _, err := mem.AddItem(p.Routes[0].CRUD, []byte(`{"sku":"HAT"}`)); err == nil {
		t.Error("AddItem past the limit succeeded")
	}
}
