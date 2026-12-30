package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/demola234/tiny-tools/mock_machina/internal/config"
)

func TestSetConfig(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	src := "version: 1\n# Same responses every run.\nseed: 42\nlocale: en_NG\n"
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	hash := config.ConfigHash(dir)
	if _, err := config.SetConfig(dir, config.ConfigEdit{Proxy: new("http://localhost:8080"), Locale: new("en"), Seed: new(uint64(0))}, config.EditOptions{ExpectHash: hash}); err != nil {
		t.Fatal(err)
	}
	got := string(readFile(t, filepath.Join(dir, "config.yaml")))
	// The comment above seed described it, so it went with it.
	if got != "version: 1\nlocale: en\nproxy: http://localhost:8080\n" {
		t.Errorf("config.yaml after the edit:\n%q", got)
	}
	p, probs, err := config.Load(dir)
	if err != nil || len(probs) > 0 || p.Config.Proxy != "http://localhost:8080" || p.Config.Seed != 0 {
		t.Errorf("load: %+v %v %v", p.Config, probs, err)
	}

	if _, err := config.SetConfig(dir, config.ConfigEdit{Proxy: new("localhost:8080")}, config.EditOptions{}); err == nil || !strings.Contains(err.Error(), "http or https URL") {
		t.Errorf("a proxy without a scheme: %v", err)
	}
	if _, err := config.SetConfig(dir, config.ConfigEdit{Locale: new("fr")}, config.EditOptions{ExpectHash: hash}); !errors.Is(err, config.ErrStale) {
		t.Errorf("stale hash: %v", err)
	}
	var bad *config.EditError
	if _, err := config.SetConfig(dir, config.ConfigEdit{Locale: new("xx_YY")}, config.EditOptions{}); !errors.As(err, &bad) {
		t.Errorf("an unknown locale: %v", err)
	}
}

func TestSetConfig_CreatesTheFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if _, err := config.SetConfig(dir, config.ConfigEdit{Seed: new(uint64(7))}, config.EditOptions{}); err != nil {
		t.Fatal(err)
	}
	got := string(readFile(t, filepath.Join(dir, "config.yaml")))
	if !strings.HasSuffix(got, "version: 1\nseed: 7\n") || !strings.HasPrefix(got, "# yaml-language-server") {
		t.Errorf("new config.yaml:\n%s", got)
	}
}
