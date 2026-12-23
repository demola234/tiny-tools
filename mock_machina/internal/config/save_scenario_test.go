package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/demola234/tiny-tools/mock_machina/internal/config"
	"github.com/demola234/tiny-tools/mock_machina/internal/model"
	"github.com/demola234/tiny-tools/mock_machina/internal/testkit"
)

func TestSaveScenario(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "routes"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "routes", "r.yaml"), []byte(scenarioRoutes), 0o600); err != nil {
		t.Fatal(err)
	}
	states := []model.ScenarioState{{Route: "r.get", State: "down"}, {Route: "r.list", State: "ok"}}
	rel, err := config.SaveScenario(dir, config.NewScenario{
		Name: "outage", Title: "Outage: the API is down", Description: "Lists still work; #details", States: states,
	})
	if err != nil || rel != "scenarios/outage.yaml" {
		t.Fatalf("SaveScenario = %q, %v", rel, err)
	}
	testkit.Golden(t, readFile(t, filepath.Join(dir, "scenarios", "outage.yaml")), "scenario/outage.yaml")

	p, probs, err := config.Load(dir)
	if err != nil || len(probs) > 0 {
		t.Fatalf("load after save: %v %v", probs, err)
	}
	s, ok := p.Scenario("outage")
	if !ok {
		t.Fatal("saved scenario not loaded")
	}
	if diff := cmp.Diff(states, s.States); diff != "" || s.Title != "Outage: the API is down" || s.Description != "Lists still work; #details" {
		t.Errorf("loaded %q %q (-want +got):\n%s", s.Title, s.Description, diff)
	}

	before := readFile(t, filepath.Join(dir, "scenarios", "outage.yaml"))
	for name, tc := range map[string]struct {
		s    config.NewScenario
		want error
	}{
		"taken":    {config.NewScenario{Name: "outage", States: states}, config.ErrScenarioExists},
		"bad name": {config.NewScenario{Name: "Out Age", States: states}, config.ErrScenarioName},
		"traverse": {config.NewScenario{Name: "../routes/r", States: states}, config.ErrScenarioName},
		"no pins":  {config.NewScenario{Name: "empty"}, config.ErrScenarioEmpty},
	} {
		if _, err := config.SaveScenario(dir, tc.s); !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", name, err, tc.want)
		}
	}
	if got := readFile(t, filepath.Join(dir, "scenarios", "outage.yaml")); !cmp.Equal(before, got) {
		t.Error("a refused save changed the existing file")
	}
	if entries, _ := os.ReadDir(filepath.Join(dir, "scenarios")); len(entries) != 1 {
		t.Errorf("scenarios/ has %d entries, want only outage.yaml (no temp files left)", len(entries))
	}
}
