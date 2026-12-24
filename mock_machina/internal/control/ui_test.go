package control_test

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/demola234/tiny-tools/mock_machina/internal/config"
	"github.com/demola234/tiny-tools/mock_machina/internal/control"
	"github.com/demola234/tiny-tools/mock_machina/internal/server"
	"github.com/demola234/tiny-tools/mock_machina/internal/testkit"
)

const pageCSP = "default-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

func TestUI_Shell(t *testing.T) {
	t.Parallel()

	f := newFixtureWith(t, "", map[string]string{
		"routes/users.yaml":       usersYAML,
		"routes/cart.yaml":        cartYAML,
		"scenarios/new-user.yaml": "states: { users.list: empty }\n",
	})
	rec := f.raw(t, "GET", "/__mockmachina/ui/", "", nil)
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "text/html; charset=utf-8" {
		t.Fatalf("GET ui/ = %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	if got := rec.Header().Get("Content-Security-Policy"); got != pageCSP {
		t.Errorf("CSP %q, want %q", got, pageCSP)
	}
	if got := rec.Header().Get("Referrer-Policy"); got != "same-origin" {
		t.Errorf("Referrer-Policy %q, want same-origin so htmx POSTs carry the real Origin", got)
	}
	testkit.Golden(t, rec.Body.Bytes(), "ui/shell.html")
}

func TestUI_Static(t *testing.T) {
	t.Parallel()

	f := newFixture(t, "")
	pinned := map[string]string{
		"htmx.min.js": "60231ae6ba9db3825eb15a261122d5f55921c4d53b66bf637dc18b4ee27c79f9",
		"sse.min.js":  "204a17ec2bf490b7df592f55ebe547e44b099fb53c88b442d0bced0e10327e12",
	}
	for name, sum := range pinned {
		rec := f.raw(t, "GET", "/__mockmachina/ui/static/"+name, "", nil)
		got := sha256.Sum256(rec.Body.Bytes())
		if rec.Code != 200 || hex.EncodeToString(got[:]) != sum {
			t.Errorf("%s = %d, sha256 %x; want the pinned file %s", name, rec.Code, got, sum)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "javascript") {
			t.Errorf("%s Content-Type %q", name, ct)
		}
	}
	for name, want := range map[string]string{"app.js": "javascript", "style.css": "text/css"} {
		rec := f.raw(t, "GET", "/__mockmachina/ui/static/"+name, "", nil)
		if ct := rec.Header().Get("Content-Type"); rec.Code != 200 || !strings.Contains(ct, want) {
			t.Errorf("%s = %d %q", name, rec.Code, ct)
		}
		if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("Content-Security-Policy") != pageCSP {
			t.Errorf("%s headers %v", name, rec.Header())
		}
	}
	if rec := f.raw(t, "GET", "/__mockmachina/ui/static/nope.js", "", nil); rec.Code != 404 {
		t.Errorf("unknown file = %d, want 404", rec.Code)
	}
}

func TestUI_PostsNeedHTMX(t *testing.T) {
	t.Parallel()

	f := newFixture(t, "")
	code, got := f.call(t, "POST", "/__mockmachina/ui/reset", "", nil)
	if code != 403 || got["error"] != "forbidden" {
		t.Errorf("POST without HX-Request = %d %v, want 403", code, got)
	}
	if code, _ := f.call(t, "POST", "/__mockmachina/ui/reset", "", map[string]string{"HX-Request": "true"}); code == 403 {
		t.Error("POST with HX-Request was refused")
	}
}

func TestUI_Settings(t *testing.T) {
	t.Parallel()

	f := newFixture(t, "s3cret")
	f.api.SetGRPC("127.0.0.1:4002")
	f.api.SetSettings([]control.Setting{
		{Name: "Address", Value: "http://127.0.0.1:4001", From: "default"},
		{Name: "Seed", Value: "42", From: "--seed"},
		{Name: "Control token", Value: "from MOCKMACHINA_CONTROL_TOKEN"},
	})
	rec := f.raw(t, "GET", "/__mockmachina/ui/settings", "", nil)
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "s3cret") {
		t.Fatalf("settings = %d, or it shows the token", rec.Code)
	}
	testkit.Golden(t, rec.Body.Bytes(), "ui/settings.html")

	if body := f.raw(t, "GET", "/__mockmachina/ui/palette?q=sett", "", nil).Body.String(); !strings.Contains(body, `href="/__mockmachina/ui/settings"`) {
		t.Errorf("palette doesn't offer Settings:\n%s", body)
	}
	if body := newFixture(t, "").raw(t, "GET", "/__mockmachina/ui/settings", "", nil).Body.String(); !strings.Contains(body, "didn't report its settings") {
		t.Error("settings without SetSettings doesn't say so")
	}
}

func TestUI_Hosted(t *testing.T) {
	t.Parallel()

	dir, api := hostedAPI(t)
	do := func(method, target, body string, header map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), method, target, strings.NewReader(body))
		req.RemoteAddr, req.Host = "127.0.0.1:50000", "127.0.0.1:4001"
		for k, v := range header {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, req)
		return rec
	}
	if rec := do("PUT", "/__mockmachina/routes/users.list/state", `{"state":"empty","persist":true}`, nil); rec.Code != 403 || !strings.Contains(rec.Body.String(), `"error":"hosted"`) {
		t.Errorf("persist when hosted = %d %s", rec.Code, rec.Body)
	}
	if rec := do("PUT", "/__mockmachina/routes/users.list/state", `{"state":"empty"}`, nil); rec.Code != 200 {
		t.Errorf("a pin when hosted = %d; pins don't write files", rec.Code)
	}
	if rec := do("POST", "/__mockmachina/scenarios", `{"name":"x"}`, nil); rec.Code != 403 {
		t.Errorf("save scenario when hosted = %d", rec.Code)
	}
	if _, err := os.Stat(filepath.Join(dir, "scenarios")); err == nil {
		t.Error("hosted mode wrote a scenario file")
	}
	pane := do("GET", "/__mockmachina/ui/routes/users.list", "", nil).Body.String()
	if strings.Contains(pane, "the default</button>") || !strings.Contains(pane, ">hosted</span>") {
		t.Error("hosted pane offers Make default, or has no hosted pill")
	}
	if body := do("GET", "/__mockmachina/ui/scenarios", "", nil).Body.String(); strings.Contains(body, "Save current states") {
		t.Error("hosted Scenarios offers Save current states")
	}
	if rec := do("POST", "/__mockmachina/ui/routes/users.list/default", "state=empty", map[string]string{"HX-Request": "true", "Content-Type": "application/x-www-form-urlencoded"}); !strings.Contains(rec.Body.String(), "this mock is hosted") {
		t.Errorf("Make default from the UI when hosted doesn't explain:\n%s", rec.Body)
	}
}

func hostedAPI(t *testing.T) (string, *control.API) {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "routes"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "routes", "users.yaml"), []byte(usersYAML), 0o600); err != nil {
		t.Fatal(err)
	}
	proj, _, err := config.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return dir, control.New(proj, control.Options{Dir: dir, Memory: server.NewMemory(), Clock: fixedClock{}, Hosted: true})
}

func TestUI_EditConfig(t *testing.T) {
	t.Parallel()

	f := newFixtureWith(t, "", map[string]string{"routes/users.yaml": usersYAML, "config.yaml": "version: 1\nseed: 42\n"})
	body := f.raw(t, "GET", "/__mockmachina/ui/settings", "", nil).Body.String()
	m := regexp.MustCompile(`name="hash" value="([0-9a-f]{64})"`).FindStringSubmatch(body)
	if m == nil || !strings.Contains(body, `name="seed" inputmode="numeric" value="42"`) {
		t.Fatalf("config form:\n%s", body)
	}
	form := "hash=" + m[1] + "&proxy=http%3A%2F%2Flocalhost%3A9000&seed=42&locale=en"
	body = f.raw(t, "POST", "/__mockmachina/ui/settings", form, htmx).Body.String()
	if !strings.Contains(body, "Saved to config.yaml") {
		t.Fatalf("save:\n%s", body)
	}
	if got := string(readBytes(t, filepath.Join(f.dir, "config.yaml"))); got != "version: 1\nseed: 42\nproxy: http://localhost:9000\n" {
		t.Errorf("config.yaml = %q; only the proxy should change", got)
	}
	if body := f.raw(t, "POST", "/__mockmachina/ui/settings", form, htmx).Body.String(); !strings.Contains(body, "changed on disk") {
		t.Error("a second save with the old hash wasn't refused")
	}
	if code, got := f.call(t, "PATCH", "/__mockmachina/config", `{"locale": "en_NG"}`, nil); code != 200 || got["file"] != "config.yaml" {
		t.Errorf("PATCH config = %d %v", code, got)
	}
	if code, got := f.call(t, "PATCH", "/__mockmachina/config", `{"proxy": "nope"}`, nil); code != 400 {
		t.Errorf("PATCH a bad proxy = %d %v", code, got)
	}
}
