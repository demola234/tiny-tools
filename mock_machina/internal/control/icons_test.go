package control_test

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

var (
	iconCall = regexp.MustCompile(`\{\{icon "([a-z0-9-]+)"\}\}|href="#i-([a-z0-9-]+)"|"#i-([a-z0-9-]+)"`)
	symbolID = regexp.MustCompile(`<symbol id="i-([a-z0-9-]+)"`)
)

func TestIcons_InSprite(t *testing.T) {
	t.Parallel()

	sprite, err := os.ReadFile(filepath.Join("ui", "icons.html"))
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, m := range symbolID.FindAllStringSubmatch(string(sprite), -1) {
		have[m[1]] = true
	}

	sources, _ := filepath.Glob(filepath.Join("ui", "*.html"))
	sources = append(sources, filepath.Join("ui", "static", "app.js"))
	for _, file := range sources {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		checkIcons(t, file, string(data), have)
	}

	// Icons named in Go, like the sidebar's, only show up once rendered.
	f := newFixtureWith(t, "", map[string]string{"routes/users.yaml": uiRoutesYAML, "routes/cart.yaml": cartYAML})
	for _, target := range []string{"/__mockmachina/ui/", "/__mockmachina/ui/routes/users.list", "/__mockmachina/ui/traffic", "/__mockmachina/ui/data", "/__mockmachina/ui/scenarios", "/__mockmachina/ui/coverage"} {
		checkIcons(t, target, f.raw(t, "GET", target, "", nil).Body.String(), have)
	}
}

func checkIcons(t *testing.T, where, text string, have map[string]bool) {
	t.Helper()
	for _, m := range iconCall.FindAllStringSubmatch(text, -1) {
		name := m[1] + m[2] + m[3]
		if !have[name] {
			t.Errorf("%s uses icon %q, which ui/icons.html doesn't have; add it to ui/icons.txt and run just icons", where, name)
		}
	}
}
