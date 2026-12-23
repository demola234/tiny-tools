package cli_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func outboundProject(t *testing.T, hookURL string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), ".mockmachina")
	if err := os.MkdirAll(filepath.Join(dir, "routes"), 0o750); err != nil {
		t.Fatal(err)
	}
	route := "ping:\n  route: GET /ping\n  states:\n    ok:\n      body: { ok: true }\n      webhooks:\n        - url: " + hookURL + "/hook\n"
	if err := os.WriteFile(filepath.Join(dir, "routes", "ping.yaml"), []byte(route), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// When other machines can reach the mock, webhooks may not call this one
// unless --allow-outbound says so.
func TestStart_OutboundIsRestrictedOffLoopback(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32
	hook := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	t.Cleanup(hook.Close)

	for _, tc := range []struct {
		args []string
		want int32
		line string
	}{
		{[]string{"--host", "127.0.0.1"}, 1, "/hook 200"},
		{[]string{"--host", "0.0.0.0"}, 0, "outbound connection refused"},
		{[]string{"--host", "0.0.0.0", "--allow-outbound", "127.0.0.0/8"}, 1, "/hook 200"},
	} {
		hits.Store(0)
		port := freePort(t)
		args := append([]string{"--dir", outboundProject(t, hook.URL), "--port", port, "--plain"}, tc.args...)
		lines, stop := startInBackground(t, args...)
		<-lines
		if code, _ := get(t, "http://127.0.0.1:"+port+"/ping", ""); code != http.StatusOK {
			t.Fatalf("%v: GET /ping = %d", tc.args, code)
		}
		// The webhook's own log line says how it went; it comes after the
		// receiver answers, or after the dial is refused.
		lineWith(t, lines, tc.line)
		stop()
		if got := hits.Load(); got != tc.want {
			t.Errorf("%v: the receiver got %d calls, want %d", tc.args, got, tc.want)
		}
	}
}
