package cli_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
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

func TestStart_InboundLimits(t *testing.T) {
	t.Parallel()

	port := freePort(t)
	lines, stop := startInBackground(t, "--dir", copyUsersProject(t), "--port", port, "--max-body", "16", "--rate-limit", "1", "--rate-burst", "3")
	defer stop()
	<-lines
	go func() {
		for range lines {
		}
	}()
	base := "http://127.0.0.1:" + port
	if code := send(t, http.MethodPost, base+"/users", strings.Repeat("x", 17)); code != http.StatusRequestEntityTooLarge {
		t.Errorf("a 17-byte body with --max-body 16 = %d, want 413", code)
	}
	// That request used one of the three in the burst.
	codes := make([]int, 0, 3)
	for range 3 {
		c, _ := get(t, base+"/users", "")
		codes = append(codes, c)
	}
	if codes[0] != http.StatusOK || codes[1] != http.StatusOK || codes[2] != http.StatusTooManyRequests {
		t.Errorf("GET codes with --rate-limit 1 --rate-burst 3 after one request = %v, want 200 200 429", codes)
	}
}

func TestStart_RejectsBadLimits(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{{"--max-body", "0"}, {"--max-body", "999999999"}, {"--rate-burst", "0"}, {"--max-items", "-1"}, {"--trusted-proxy", "nope"}, {"--log-format", "xml"}} {
		code, _, stderr := runStart(t, append([]string{"--dir", copyUsersProject(t), "--port", "0"}, args...)...)
		if code == 0 || !strings.Contains(stderr, "--") {
			t.Errorf("%v: exit %d, stderr %q", args, code, stderr)
		}
	}
}

func TestStart_TrustedProxyKeysTheRateLimitByClient(t *testing.T) {
	t.Parallel()

	port := freePort(t)
	lines, stop := startInBackground(t, "--dir", copyUsersProject(t), "--port", port, "--rate-limit", "1", "--rate-burst", "1", "--trusted-proxy", "127.0.0.1")
	defer stop()
	<-lines
	go func() {
		for range lines {
		}
	}()
	from := func(client string) int {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://127.0.0.1:"+port+"/users", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-Forwarded-For", client)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		return res.StatusCode
	}
	if a1, a2, b1 := from("198.51.100.1"), from("198.51.100.1"), from("198.51.100.2"); a1 != 200 || a2 != 429 || b1 != 200 {
		t.Errorf("client A, A again, client B = %d %d %d, want 200 429 200", a1, a2, b1)
	}
}

func TestStart_ListensOnPORT(t *testing.T) {
	port := freePort(t)
	t.Setenv("PORT", port)
	lines, stop := startInBackground(t, "--dir", copyUsersProject(t))
	defer stop()
	<-lines
	go func() {
		for range lines {
		}
	}()
	code, body := get(t, "http://127.0.0.1:"+port+"/__mockmachina/healthz", "")
	if code != http.StatusOK || !strings.Contains(body, `"status":"ok"`) {
		t.Errorf("healthz on $PORT = %d %s", code, body)
	}
	if _, body := get(t, "http://127.0.0.1:"+port+"/__mockmachina/ui/settings", ""); !strings.Contains(body, `<span class="meta">PORT</span>`) {
		t.Error("Settings doesn't say the port came from PORT")
	}
}

// Hosted, the outbound check applies even on loopback, and Settings says so.
func TestStart_Hosted(t *testing.T) {
	var hits atomic.Int32
	hook := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	t.Cleanup(hook.Close)
	t.Setenv("MOCKMACHINA_HOSTED", "true")

	port := freePort(t)
	lines, stop := startInBackground(t, "--dir", outboundProject(t, hook.URL), "--port", port, "--plain")
	defer stop()
	<-lines
	if code, _ := get(t, "http://127.0.0.1:"+port+"/ping", ""); code != http.StatusOK {
		t.Fatalf("GET /ping = %d", code)
	}
	lineWith(t, lines, "outbound connection refused")
	if hits.Load() != 0 {
		t.Error("hosted, a webhook reached this machine")
	}
	go func() {
		for range lines {
		}
	}()
	_, body := get(t, "http://127.0.0.1:"+port+"/__mockmachina/ui/settings", "")
	for _, want := range []string{
		`<dt>Hosted mode</dt><dd><code>on</code> <span class="meta">MOCKMACHINA_HOSTED</span>`,
		`<dt>Outbound requests</dt><dd><code>public addresses only</code> <span class="meta">hosted</span>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("settings missing %q", want)
		}
	}
}

func TestStart_JSONLogs(t *testing.T) {
	t.Parallel()

	port := freePort(t)
	lines, stop := startInBackground(t, "--dir", copyUsersProject(t), "--port", port, "--plain", "--log-format", "json")
	defer stop()
	first := <-lines
	var banner map[string]any
	if err := json.Unmarshal([]byte(first), &banner); err != nil || banner["level"] != "INFO" || !strings.HasPrefix(fmt.Sprint(banner["msg"]), "serving ") {
		t.Fatalf("first line isn't a JSON record of the banner: %q (%v)", first, err)
	}
	if code, _ := get(t, "http://127.0.0.1:"+port+"/users", ""); code != http.StatusOK {
		t.Fatalf("GET /users = %d", code)
	}
	line := lineWith(t, lines, `"msg":"request"`)
	var rec map[string]any
	if err := json.Unmarshal([]byte(line), &rec); err != nil {
		t.Fatalf("request line isn't JSON: %q", line)
	}
	for k, want := range map[string]any{"method": "GET", "path": "/users", "status": float64(200), "route": "users.list", "reason": "active"} {
		if rec[k] != want {
			t.Errorf("%s = %v, want %v (record %v)", k, rec[k], want, rec)
		}
	}
	if _, ok := rec["duration_ms"]; !ok {
		t.Errorf("no duration_ms in %v", rec)
	}
}
