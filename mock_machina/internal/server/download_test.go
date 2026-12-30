package server_test

import (
	"context"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/demola234/tiny-tools/mock_machina/internal/model"
	"github.com/demola234/tiny-tools/mock_machina/internal/seed"
	"github.com/demola234/tiny-tools/mock_machina/internal/server"
)

// sleepClock adds up the time it's asked to sleep, without sleeping.
type sleepClock struct {
	mu    sync.Mutex
	slept time.Duration
}

func (*sleepClock) Now() time.Time { return time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC) }

func (c *sleepClock) Sleep(_ context.Context, d time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.slept += d
	return nil
}

func (c *sleepClock) total() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.slept
}

func invoiceProject(size int) *model.Project {
	pdf := model.Body{File: "invoice.pdf", Data: []byte(strings.Repeat("x", size)), ContentType: "application/pdf"}
	return &model.Project{Routes: []*model.Route{{
		ID: "orders.invoice", Method: model.MethodGet, Path: "/orders/{id}/invoice.pdf", Active: "ok",
		Download: "invoice-{{path.id}}.pdf",
		States: model.States{
			{Name: "ok", State: &model.State{Body: pdf}},
			{Name: "slow", State: &model.State{Body: pdf, Speed: 200_000}},
			{Name: "cut", State: &model.State{Body: pdf, Fault: &model.Fault{Type: model.FaultTruncated, Rate: 1, At: 0.7}}},
			{Name: "missing", State: &model.State{Status: 404, Body: jsonBody(`{"error":"not_found"}`)}},
		},
	}}}
}

func getInvoice(t *testing.T, size int, state string) (*httptest.ResponseRecorder, *sleepClock) {
	t.Helper()
	clk := &sleepClock{}
	h, err := server.New(invoiceProject(size), server.Options{Clock: clk, Seed: seed.New(1)})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequestWithContext(t.Context(), "GET", "/orders/ord_1042/invoice.pdf", nil)
	req.Header.Set("X-Mock-State", state)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec, clk
}

func TestDownload_NameAndType(t *testing.T) {
	t.Parallel()

	rec, _ := getInvoice(t, 10, "ok")
	if got := rec.Header().Get("Content-Disposition"); got != `attachment; filename=invoice-ord_1042.pdf` {
		t.Errorf("Content-Disposition = %q", got)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/pdf" {
		t.Errorf("Content-Type = %q", got)
	}
	if rec, _ := getInvoice(t, 10, "missing"); rec.Header().Get("Content-Disposition") != "" {
		t.Error("a 404 was sent as an attachment")
	}
}

func TestDownload_Speed(t *testing.T) {
	t.Parallel()

	rec, clk := getInvoice(t, 184_000, "slow")
	if rec.Body.Len() != 184_000 || rec.Header().Get("Content-Length") != "184000" {
		t.Errorf("sent %d bytes, Content-Length %q", rec.Body.Len(), rec.Header().Get("Content-Length"))
	}
	if got := clk.total(); got != 900*time.Millisecond {
		t.Errorf("184 KB at 200 KB/s took %v, want 900ms", got)
	}
	if _, fast := getInvoice(t, 184_000, "ok"); fast.total() != 0 {
		t.Errorf("full speed slept %v", fast.total())
	}
}

func TestDownload_CutAt(t *testing.T) {
	t.Parallel()

	rec, _ := getInvoice(t, 1000, "cut")
	if rec.Body.Len() != 700 || rec.Header().Get("Content-Length") != "1000" {
		t.Errorf("cut sent %d bytes of Content-Length %q, want 700 of 1000", rec.Body.Len(), rec.Header().Get("Content-Length"))
	}
}
