package server_test

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/demola234/tiny-tools/mock_machina/internal/clock"
	"github.com/demola234/tiny-tools/mock_machina/internal/config"
	"github.com/demola234/tiny-tools/mock_machina/internal/server"
	"github.com/demola234/tiny-tools/mock_machina/internal/testkit"
)

func TestSessions_ListMessagesAndClose(t *testing.T) {
	t.Parallel()

	proj, probs, err := config.LoadFS(testkit.MapFS(t, map[string]string{"routes/live.yaml": liveRoutes}))
	if err != nil || len(probs) > 0 {
		t.Fatalf("load: %v %v", probs, err)
	}
	mem := server.NewMemory()
	h, err := server.New(proj, server.Options{Memory: mem})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	c := dial(t, srv, "/chat/lagos")
	read(t, c)
	if err := c.Write(t.Context(), websocket.MessageText, []byte(`{"type":"ping","id":7}`)); err != nil {
		t.Fatal(err)
	}
	readUntil(t, c, `{"type":"pong","id":7}`)

	list := mem.Sessions()
	if len(list) != 1 {
		t.Fatalf("sessions = %+v", list)
	}
	s := list[0]
	if s.Route != "live.room" || s.Kind != "WS" || s.State != "busy" || s.In != 1 || s.Out < 2 {
		t.Errorf("session = %+v", s)
	}
	var sawPing bool
	for _, m := range s.Messages {
		if !m.Out && m.Text == `{"type":"ping","id":7}` {
			sawPing = true
		}
	}
	if !sawPing {
		t.Errorf("messages lack the ping: %+v", s.Messages)
	}

	_ = c.Close(websocket.StatusNormalClosure, "")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for len(mem.Sessions()) > 0 {
		if (clock.Real{}).Sleep(ctx, 20*time.Millisecond) != nil {
			t.Fatalf("%d sessions after closing", len(mem.Sessions()))
		}
	}
}
