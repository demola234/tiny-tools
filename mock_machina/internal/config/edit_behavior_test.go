package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/demola234/tiny-tools/mock_machina/internal/config"
	"github.com/demola234/tiny-tools/mock_machina/internal/model"
	"github.com/demola234/tiny-tools/mock_machina/internal/testkit"
)

func TestEditRoute_Behaviors(t *testing.T) {
	t.Parallel()

	dir := editProject(t)
	page := &model.Paginate{Style: model.PagePage, Size: 10, Total: 50, Params: model.PageParams{Cursor: "cursor", Page: "page", PerPage: "limit"}}
	limit := &model.RateLimit{Limit: 60, Per: time.Minute, By: model.RateByToken, State: "empty"}
	edit := config.RouteEdit{Paginate: &page, RateLimit: &limit, Download: new("users-{{query.page}}.json")}
	if _, err := config.EditRoute(dir, "users.list", edit, config.EditOptions{}); err != nil {
		t.Fatal(err)
	}
	got := routesFile(t, dir)
	testkit.Golden(t, []byte(got), "edit/users-behaviors.yaml")
	p, probs, err := config.Load(dir)
	if err != nil || len(probs) > 0 {
		t.Fatalf("doesn't load: %v %v", probs, err)
	}
	r, _ := p.Route("users.list")
	if r.Paginate.Size != 10 || r.Paginate.Params.PerPage != "limit" || r.RateLimit.By != model.RateByToken || r.Download == "" {
		t.Errorf("route = %+v %+v %q", r.Paginate, r.RateLimit, r.Download)
	}

	var none *model.Paginate
	var noLimit *model.RateLimit
	if _, err := config.EditRoute(dir, "users.list", config.RouteEdit{Paginate: &none, RateLimit: &noLimit, Download: new("")}, config.EditOptions{}); err != nil {
		t.Fatal(err)
	}
	if got := routesFile(t, dir); got != editRoutes {
		t.Errorf("removing them didn't give the file back:\n%s", got)
	}

	bad := &model.Paginate{Style: model.PageCursor, Size: 0}
	_, err = config.EditRoute(dir, "users.list", config.RouteEdit{Paginate: &bad}, config.EditOptions{})
	if edErr, ok := errors.AsType[*config.EditError](err); !ok || !strings.Contains(edErr.Error(), "paginate size 0 must be from 1 to 1000") {
		t.Errorf("a bad page size: %v", err)
	}
}

func TestEditRoute_Upload(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"routes/users.yaml": "avatar:\n  route: POST /avatar\n  states:\n    ok: { status: 204 }\nsave:\n  route: PUT /me\n  request:\n    body: { type: object }\n  states:\n    ok: {}\n"})
	up := &model.Upload{Max: 5_000_000, Types: []string{"image/png"}}
	for _, id := range []string{"users.avatar", "users.save"} {
		if _, err := config.EditRoute(dir, id, config.RouteEdit{Upload: &up}, config.EditOptions{}); err != nil {
			t.Fatalf("%s: %v", id, err)
		}
	}
	got := string(readFile(t, dir+"/routes/users.yaml"))
	want := "avatar:\n  route: POST /avatar\n  request:\n    upload: {max: 5MB, types: [image/png]}\n  states:\n    ok: { status: 204 }\nsave:\n  route: PUT /me\n  request:\n    body: { type: object }\n    upload: {max: 5MB, types: [image/png]}\n  states:\n    ok: {}\n"
	if got != want {
		t.Errorf("file:\n%s\nwant:\n%s", got, want)
	}
	var none *model.Upload
	for _, id := range []string{"users.avatar", "users.save"} {
		if _, err := config.EditRoute(dir, id, config.RouteEdit{Upload: &none}, config.EditOptions{}); err != nil {
			t.Fatalf("%s: %v", id, err)
		}
	}
	if got := string(readFile(t, dir+"/routes/users.yaml")); got != "avatar:\n  route: POST /avatar\n  states:\n    ok: { status: 204 }\nsave:\n  route: PUT /me\n  request:\n    body: { type: object }\n  states:\n    ok: {}\n" {
		t.Errorf("after removing:\n%s", got)
	}
}

func TestEditState_Speeds(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"routes/files.yaml": "up:\n  route: POST /up\n  states:\n    ok:\n      status: 204\n"})
	if _, err := config.EditState(dir, "files.up", "ok", config.StateEdit{Speed: new(int64(200_000)), UploadSpeed: &model.UploadSpeed{Stall: true}}, config.EditOptions{}); err != nil {
		t.Fatal(err)
	}
	if got := string(readFile(t, dir+"/routes/files.yaml")); got != "up:\n  route: POST /up\n  states:\n    ok:\n      status: 204\n      speed: 200KB/s\n      uploadSpeed: stall\n" {
		t.Errorf("file:\n%s", got)
	}
	if _, err := config.EditState(dir, "files.up", "ok", config.StateEdit{Speed: new(int64(0)), UploadSpeed: &model.UploadSpeed{Rate: 1_500}}, config.EditOptions{}); err != nil {
		t.Fatal(err)
	}
	if got := string(readFile(t, dir+"/routes/files.yaml")); got != "up:\n  route: POST /up\n  states:\n    ok:\n      status: 204\n      uploadSpeed: 1500B/s\n" {
		t.Errorf("file:\n%s", got)
	}
}

func TestSizesAndSpeeds(t *testing.T) {
	t.Parallel()

	for text, want := range map[string]int64{"5MB": 5_000_000, "200KB": 200_000, "1.5MiB": 1_572_864, "12": 12} {
		if got, ok := config.ParseSize(text); !ok || got != want {
			t.Errorf("ParseSize(%q) = %d %v", text, got, ok)
		}
	}
	if _, ok := config.ParseSize("lots"); ok {
		t.Error("ParseSize(lots) ok")
	}
	if got, ok := config.ParseSpeed("200KB/s"); !ok || got != 200_000 {
		t.Errorf("ParseSpeed = %d %v", got, ok)
	}
	for n, want := range map[int64]string{5_000_000: "5MB", 200_000: "200KB", 1234: "1234B"} {
		if got := config.FormatSize(n); got != want {
			t.Errorf("FormatSize(%d) = %q", n, got)
		}
	}
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
