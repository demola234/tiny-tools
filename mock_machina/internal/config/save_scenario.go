package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/demola234/tiny-tools/mock_machina/internal/model"
)

var (
	ErrScenarioName   = errors.New("a scenario name uses lowercase letters, digits and dashes")
	ErrScenarioExists = errors.New("a scenario with this name already exists")
	ErrScenarioEmpty  = errors.New("a scenario needs at least one route and state")
)

type NewScenario struct {
	Name        string
	Title       string
	Description string
	States      []model.ScenarioState
	// Network is saved when it isn't normal.
	Network model.Network
}

// SaveScenario writes scenarios/<name>.yaml under dir and returns its path
// relative to dir. It never overwrites: a reviewed scenario file stays as it
// is, so a taken name is refused. The file appears whole or not at all, so
// the watcher never reads half of it.
func SaveScenario(dir string, s NewScenario) (string, error) {
	if !resourceName.MatchString(s.Name) {
		return "", fmt.Errorf("%w: %q", ErrScenarioName, s.Name)
	}
	if s.Network == model.NetworkNormal {
		s.Network = ""
	}
	if len(s.States) == 0 && s.Network == "" {
		return "", ErrScenarioEmpty
	}
	for _, field := range []string{s.Title, s.Description} {
		if strings.ContainsAny(field, "\r\n") {
			return "", errors.New("title and description must be one line of text")
		}
	}
	rel := filepath.ToSlash(filepath.Join(scenariosDir, s.Name+resourceExt))
	path := filepath.Join(dir, filepath.FromSlash(rel))
	if _, err := os.Lstat(path); err == nil {
		return "", fmt.Errorf("%w: %s", ErrScenarioExists, rel)
	}
	data, err := renderScenario(s)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+s.Name+".tmp-*")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, writeErr := tmp.Write(data)
	if err := errors.Join(writeErr, tmp.Chmod(0o644), tmp.Sync(), tmp.Close()); err != nil {
		return "", err
	}
	// A hard link fails when the name is taken, unlike a rename, so two saves
	// racing for one name can't overwrite each other.
	if err := os.Link(tmp.Name(), path); err != nil {
		if errors.Is(err, os.ErrExist) {
			return "", fmt.Errorf("%w: %s", ErrScenarioExists, rel)
		}
		return "", err
	}
	return rel, nil
}

func renderScenario(s NewScenario) ([]byte, error) {
	str := func(v string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v} }
	root := &yaml.Node{Kind: yaml.MappingNode}
	if s.Title != "" {
		root.Content = append(root.Content, str("title"), str(s.Title))
	}
	if s.Description != "" {
		root.Content = append(root.Content, str("description"), str(s.Description))
	}
	if len(s.States) > 0 {
		states := &yaml.Node{Kind: yaml.MappingNode}
		for _, st := range s.States {
			states.Content = append(states.Content, str(st.Route), str(st.State))
		}
		root.Content = append(root.Content, str("states"), states)
	}
	if s.Network != "" {
		root.Content = append(root.Content, str("network"), str(string(s.Network)))
	}

	var b bytes.Buffer
	b.WriteString(schemaLine("scenario"))
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(root); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
