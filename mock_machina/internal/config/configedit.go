package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing/fstest"

	"github.com/demola234/tiny-tools/mock_machina/internal/model"
)

// ConfigEdit lists config.yaml fields to change from the dashboard (P10-7);
// nil leaves a field as it is, and "" or 0 removes it. Host and ports aren't
// here: the mock has to restart to move, and start says so.
type ConfigEdit struct {
	Proxy  *string
	Seed   *uint64
	Locale *string
}

// ConfigHash is the hash of config.yaml, "" when there isn't one yet.
func ConfigHash(dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, configFile))
	if err != nil {
		return ""
	}
	return FileHash(data)
}

// SetConfig changes config.yaml one key at a time, like the route editor,
// creating the file when the project has none. The edit is checked first and
// refused if the file changed since hash was read.
func SetConfig(dir string, e ConfigEdit, opts EditOptions) (Edited, error) {
	_, before, err := Load(dir)
	if err != nil {
		return Edited{}, fmt.Errorf("can't read project folder %s: %w", dir, err)
	}
	if own := problemsIn(before, configFile); len(own) > 0 {
		return Edited{}, fmt.Errorf("%s has problems; fix them first:\n  %s", configFile, indentLines(own))
	}
	full := filepath.Join(dir, configFile)
	data, err := os.ReadFile(full)
	switch {
	case errors.Is(err, os.ErrNotExist):
		if opts.ExpectHash != "" {
			return Edited{}, fmt.Errorf("%s %w", configFile, ErrStale)
		}
		data = []byte(schemaLine("config") + "version: " + strconv.Itoa(model.ConfigVersion) + "\n")
	case err != nil:
		return Edited{}, err
	case opts.ExpectHash != "" && opts.ExpectHash != FileHash(data):
		return Edited{}, fmt.Errorf("%s %w", configFile, ErrStale)
	}
	updated, err := applyConfig(data, e)
	if err != nil {
		return Edited{}, fmt.Errorf("%s %w", configFile, err)
	}
	_, after, err := LoadFS(overlayFS{FS: os.DirFS(dir), files: fstest.MapFS{configFile: {Data: updated}}})
	if err != nil {
		return Edited{}, err
	}
	if added := newProblems(before, after); len(added) > 0 {
		return Edited{}, &EditError{File: added[0].File, Problems: added}
	}
	ed := Edited{File: configFile, Hash: FileHash(updated)}
	if opts.DryRun || string(updated) == string(data) {
		return ed, nil
	}
	return ed, WriteFileAtomic(full, updated, 0o644)
}

func applyConfig(data []byte, e ConfigEdit) ([]byte, error) {
	sets, err := configSets(e)
	if err != nil {
		return nil, err
	}
	for _, s := range sets {
		top, err := topMapping(data)
		if err != nil {
			return nil, err
		}
		if top.Style != 0 {
			return nil, errors.New("is written on one line; split it over several lines to edit it here")
		}
		if data, err = setKey(data, top, s.key, s.val, ""); err != nil {
			return nil, err
		}
	}
	return data, nil
}

func configSets(e ConfigEdit) ([]keySet, error) {
	var sets []keySet
	if e.Proxy != nil {
		p := strings.TrimSpace(*e.Proxy)
		if msg := ProxyProblem(p); p != "" && msg != "" {
			return nil, errors.New(msg)
		}
		sets = append(sets, keySet{"proxy", optionalString(p)})
	}
	if e.Seed != nil {
		set := keySet{key: "seed"}
		if *e.Seed != 0 {
			set.val = scalar("!!int", strconv.FormatUint(*e.Seed, 10))
		}
		sets = append(sets, set)
	}
	if e.Locale != nil {
		sets = append(sets, keySet{"locale", optionalString(strings.TrimSpace(*e.Locale))})
	}
	return sets, nil
}
