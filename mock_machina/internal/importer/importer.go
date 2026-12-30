// Package importer reads an OpenAPI, Swagger or Postman spec into a project:
// a new contract when the project has no routes yet, or a merge into the
// routes it has. The CLI's import command and the dashboard both use it.
package importer

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/demola234/tiny-tools/mock_machina/internal/config"
	"github.com/demola234/tiny-tools/mock_machina/internal/openapi"
)

// Report says what an import read, and what it wrote or would write.
type Report struct {
	Format       string `json:"format"`
	Title        string `json:"title"`
	Routes       int    `json:"routes"`
	States       int    `json:"states"`
	FromExamples int    `json:"from_examples"`
	Generated    int    `json:"generated"`
	Schemas      int    `json:"schemas"`
	// Merged is true when the project already had routes, so the spec was
	// merged into them; the lists below say how.
	Merged    bool     `json:"merged"`
	Renamed   []string `json:"renamed,omitempty"`
	Added     []string `json:"added,omitempty"`
	Updated   []string `json:"updated,omitempty"`
	NewStates []string `json:"new_states,omitempty"`
	NotInSpec []string `json:"not_in_spec,omitempty"`
	Files     []string `json:"files"`
	Notes     []string `json:"notes,omitempty"`
}

// UpToDate reports a merge that changed nothing.
func (r Report) UpToDate() bool { return r.Merged && len(r.Files) == 0 }

// Import reads spec, named name (a file name, used to prefix schemas whose
// names the project already uses), into the project at dir. With dryRun it
// only reports.
func Import(dir string, spec []byte, name string, dryRun bool) (Report, error) {
	res, err := openapi.Import(spec)
	if err != nil {
		return Report{}, fmt.Errorf("%s %w", filepath.Base(name), err)
	}
	rep := summary(res)
	if _, err := os.Stat(filepath.Join(dir, "routes")); err != nil {
		if dryRun {
			rep.Files, err = config.ContractFiles(res.Routes, res.Schemas)
		} else {
			rep.Files, err = config.WriteContract(dir, res.Routes, res.Schemas)
		}
		return rep, err
	}
	rep.Merged = true
	rep.Renamed = renameClashes(dir, name, res)
	mr, err := config.MergeContract(dir, res.Routes, res.Schemas, dryRun)
	if err != nil {
		return rep, err
	}
	rep.Added, rep.Updated, rep.NewStates, rep.NotInSpec, rep.Files = mr.Added, mr.Updated, mr.NewStates, mr.NotInSpec, mr.Files
	return rep, nil
}

func summary(res *openapi.Result) Report {
	rep := Report{Title: res.Title, Routes: len(res.Routes), Schemas: len(res.Schemas), Notes: res.Notes}
	for _, r := range res.Routes {
		for _, ns := range r.States {
			rep.States++
			switch {
			case ns.State.Body.Generate:
				rep.Generated++
			case len(ns.State.Body.Data) > 0:
				rep.FromExamples++
			}
		}
	}
	rep.Format = res.Version
	if !strings.HasPrefix(rep.Format, "Swagger") && !strings.HasPrefix(rep.Format, "Postman") {
		rep.Format = "OpenAPI " + rep.Format
	}
	return rep
}

var (
	notWord   = regexp.MustCompile(`[^A-Za-z0-9]+`)
	versionly = regexp.MustCompile(`^(v?\d.*)$`)
)

// SchemaPrefix turns a spec's file name into a prefix for clashing schema
// names: shop-api.v2.yaml gives ShopApi.
func SchemaPrefix(file string) string {
	base := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	var b strings.Builder
	for _, w := range notWord.Split(base, -1) {
		if w == "" || versionly.MatchString(w) {
			continue
		}
		b.WriteString(strings.ToUpper(w[:1]) + w[1:])
	}
	if b.Len() == 0 {
		return "Imported"
	}
	return b.String()
}

// renameClashes renames imported schemas whose names another file of the
// project already uses, and says how.
func renameClashes(dir, file string, res *openapi.Result) []string {
	proj, _, err := config.Load(dir)
	if err != nil {
		return nil
	}
	owner := map[string]string{}
	for _, s := range proj.Schemas {
		owner[s.Name] = s.Src.File
	}
	imported := map[string]bool{}
	for _, s := range res.Schemas {
		imported[s.Name] = true
	}
	prefix := SchemaPrefix(file)
	to := map[string]string{}
	var lines []string
	for _, s := range res.Schemas {
		taken, ok := owner[s.Name]
		if !ok || taken == s.Src.File {
			continue
		}
		name := prefix + s.Name
		for n := 2; (owner[name] != "" && owner[name] != s.Src.File) || imported[name]; n++ {
			name = fmt.Sprintf("%s%s%d", prefix, s.Name, n)
		}
		to[s.Name] = name
		lines = append(lines, fmt.Sprintf("renamed schema %s → %s (%s already has %s)", s.Name, name, taken, s.Name))
	}
	res.RenameSchemas(to)
	return lines
}
