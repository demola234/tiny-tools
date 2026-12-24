package control

import (
	"errors"
	"io"
	"net/http"
	"path"
	"strings"

	"github.com/demola234/tiny-tools/mock_machina/internal/importer"
	"github.com/demola234/tiny-tools/mock_machina/internal/openapi"
)

// Import and export (Phase 10a, step 8). Import shares internal/importer with
// mockmachina import, so the dashboard reads a spec exactly as the CLI does.

type importView struct {
	Base    string
	Hosted  bool
	Report  *importer.Report
	DryRun  bool
	Name    string
	Error   string
	Applied bool
}

func (a *API) importDialog(w http.ResponseWriter, _ *http.Request) {
	renderFragment(w, "import-export", importView{Base: uiPrefix, Hosted: a.opts.Hosted})
}

// importSpec runs an import, refusing in hosted mode, where files come from
// a deployed commit.
func (a *API) importSpec(spec []byte, name string, dryRun bool) (importer.Report, *failure) {
	if f := a.writable(); f != nil {
		return importer.Report{}, f
	}
	if len(spec) == 0 {
		return importer.Report{}, &failure{http.StatusBadRequest, problem{Error: "bad_request", Detail: "pick an OpenAPI, Swagger or Postman file"}}
	}
	rep, err := importer.Import(a.opts.Dir, spec, name, dryRun)
	if err != nil {
		return rep, &failure{http.StatusUnprocessableEntity, problem{Error: "not_imported", Detail: err.Error()}}
	}
	return rep, nil
}

// importFromUI previews (the default) or applies an uploaded spec.
func (a *API) importFromUI(w http.ResponseWriter, req *http.Request) {
	view := importView{Base: uiPrefix, Hosted: a.opts.Hosted, DryRun: req.FormValue("apply") == ""}
	spec, name, err := uploaded(req)
	if err != nil {
		view.Error = err.Error()
		renderFragment(w, "import-report", view)
		return
	}
	view.Name = name
	rep, f := a.importSpec(spec, name, view.DryRun)
	if f != nil {
		view.Error = failureText(f)
		renderFragment(w, "import-report", view)
		return
	}
	view.Report, view.Applied = &rep, !view.DryRun
	renderFragment(w, "import-report", view)
}

func uploaded(req *http.Request) ([]byte, string, error) {
	file, header, err := req.FormFile("spec")
	if err != nil {
		return nil, "", errors.New("pick an OpenAPI, Swagger or Postman file")
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		return nil, "", err
	}
	return data, path.Base(header.Filename), nil
}

func (a *API) postImport(w http.ResponseWriter, req *http.Request) {
	spec, err := io.ReadAll(req.Body)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, problem{Error: "bad_request", Detail: err.Error()})
		return
	}
	name := cmpOr(req.URL.Query().Get("name"), "spec.yaml")
	rep, f := a.importSpec(spec, name, req.URL.Query().Get("dry_run") == "1")
	if f != nil {
		f.writeJSON(w)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func cmpOr(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}

// postman serves the project as a Postman collection or its environment.
func (a *API) postman(environment bool) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		collection, env, err := openapi.ExportPostman(a.project.Load(), openapi.Info{Title: a.name()})
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, problem{Error: "export_failed", Detail: err.Error()})
			return
		}
		data, file := collection, "postman_collection.json"
		if environment {
			data, file = env, "postman_environment.json"
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", `attachment; filename="`+file+`"`)
		_, _ = w.Write(data)
	}
}
