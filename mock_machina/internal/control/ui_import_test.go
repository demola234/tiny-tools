package control_test

import (
	"bytes"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const tinySpec = `openapi: 3.1.0
info: { title: Orders, version: "1" }
paths:
  /orders:
    get:
      responses:
        "200":
          description: ok
          content:
            application/json:
              example: [{ id: o_1 }]
`

func multipartSpec(t *testing.T, apply bool) (string, string) {
	t.Helper()
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	fw, err := mw.CreateFormFile("spec", "orders.yaml")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write([]byte(tinySpec))
	if apply {
		_ = mw.WriteField("apply", "1")
	}
	_ = mw.Close()
	return b.String(), mw.FormDataContentType()
}

func TestUIImport(t *testing.T) {
	t.Parallel()

	f, _ := editFixture(t)
	if body := f.raw(t, "GET", "/__mockmachina/ui/import", "", nil).Body.String(); !strings.Contains(body, `href="/__mockmachina/postman.json"`) || !strings.Contains(body, `hx-encoding="multipart/form-data"`) {
		t.Fatalf("import dialog:\n%s", body)
	}
	body, ct := multipartSpec(t, false)
	out := f.raw(t, "POST", "/__mockmachina/ui/import", body, map[string]string{"HX-Request": "true", "Content-Type": ct}).Body.String()
	if !strings.Contains(out, "Would import OpenAPI 3.1.0") || !strings.Contains(out, "would write <code>routes/orders.yaml</code>") {
		t.Fatalf("preview:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(f.dir, "routes", "orders.yaml")); !os.IsNotExist(err) {
		t.Error("a preview wrote a file")
	}
	body, ct = multipartSpec(t, true)
	out = f.raw(t, "POST", "/__mockmachina/ui/import", body, map[string]string{"HX-Request": "true", "Content-Type": ct}).Body.String()
	if !strings.Contains(out, "Imported OpenAPI 3.1.0") {
		t.Fatalf("import:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(f.dir, "routes", "orders.yaml")); err != nil {
		t.Errorf("the import didn't write routes/orders.yaml: %v", err)
	}
	if out := f.raw(t, "POST", "/__mockmachina/ui/import", "", map[string]string{"HX-Request": "true", "Content-Type": "multipart/form-data; boundary=x"}).Body.String(); !strings.Contains(out, "pick an OpenAPI") {
		t.Errorf("no file:\n%s", out)
	}
}

func TestImport_JSONAndExports(t *testing.T) {
	t.Parallel()

	f, _ := editFixture(t)
	code, got := f.call(t, "POST", "/__mockmachina/import?dry_run=1&name=orders.yaml", tinySpec, nil)
	if code != 200 || got["routes"] != float64(1) || got["files"] == nil {
		t.Errorf("POST import = %d %v", code, got)
	}
	if code, got := f.call(t, "POST", "/__mockmachina/import", "not a spec", nil); code != 422 || got["error"] != "not_imported" {
		t.Errorf("a bad spec = %d %v", code, got)
	}
	for target, want := range map[string]string{"/__mockmachina/postman.json": `"item"`, "/__mockmachina/postman-environment.json": `"values"`} {
		rec := f.raw(t, "GET", target, "", nil)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), want) || !strings.Contains(rec.Header().Get("Content-Disposition"), "attachment") {
			t.Errorf("%s = %d %s", target, rec.Code, rec.Body.String()[:min(200, rec.Body.Len())])
		}
	}
}

func TestImport_Hosted(t *testing.T) {
	t.Parallel()

	_, api := hostedAPI(t)
	req := httptest.NewRequestWithContext(t.Context(), "POST", "/__mockmachina/import", strings.NewReader(tinySpec))
	req.RemoteAddr, req.Host = "127.0.0.1:50000", "127.0.0.1:4001"
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Errorf("hosted import = %d", rec.Code)
	}
}
