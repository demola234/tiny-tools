package control_test

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/demola234/tiny-tools/mock_machina/internal/testkit"
)

func dataFixture(t *testing.T) fixture {
	t.Helper()
	return newFixtureWith(t, "", map[string]string{
		"routes/users.yaml": uiRoutesYAML,
		"routes/cart.yaml":  cartYAML,
		"data/cart.json":    `[{"id":"c_1","sku":"TEE","qty":1,"price":{"kobo":1250000}},{"id":"c/2","sku":"SCARF","note":"gift"}]`,
	})
}

func TestUIData_Pages(t *testing.T) {
	t.Parallel()

	f := dataFixture(t)
	for target, golden := range map[string]string{
		"/__mockmachina/ui/data":      "ui/data.html",
		"/__mockmachina/ui/data/cart": "ui/data-cart.html",
	} {
		rec := f.raw(t, "GET", target, "", nil)
		if rec.Code != 200 {
			t.Errorf("GET %s = %d", target, rec.Code)
		}
		testkit.Golden(t, rec.Body.Bytes(), golden)
	}
	rec := f.raw(t, "GET", "/__mockmachina/ui/data/carts", "", nil)
	if rec.Code != 404 || !strings.Contains(rec.Body.String(), "did you mean &#34;cart&#34;?") {
		t.Errorf("unknown collection = %d", rec.Code)
	}
	rec = newFixture(t, "").raw(t, "GET", "/__mockmachina/ui/data", "", nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "No CRUD collections") {
		t.Errorf("no collections = %d", rec.Code)
	}
}

func TestUIData_Delete(t *testing.T) {
	t.Parallel()

	f := dataFixture(t)
	rec := f.raw(t, "POST", "/__mockmachina/ui/data/cart/c%2F2/delete", "", htmx)
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "SCARF") {
		t.Errorf("delete c/2 = %d, item still shown", rec.Code)
	}
	_, got := f.call(t, "GET", "/__mockmachina/collections/cart", "", nil)
	if got["count"] != float64(1) {
		t.Errorf("after delete, count %v", got["count"])
	}
	rec = f.raw(t, "POST", "/__mockmachina/ui/data/cart/c_9/delete", "", htmx)
	if !strings.Contains(rec.Body.String(), "cart has no item &#34;c_9&#34;") {
		t.Errorf("deleting a missing item didn't explain itself:\n%s", rec.Body)
	}
}

func TestUI_Reset(t *testing.T) {
	t.Parallel()

	f := dataFixture(t)
	f.mem.Pin("users.list", "empty")
	f.raw(t, "POST", "/__mockmachina/ui/data/cart/c_1/delete", "", htmx)
	rec := f.raw(t, "POST", "/__mockmachina/ui/reset", "", htmx)
	if rec.Code != 204 || rec.Header().Get("HX-Refresh") != "true" {
		t.Errorf("reset = %d, HX-Refresh %q", rec.Code, rec.Header().Get("HX-Refresh"))
	}
	if _, ok := f.mem.Pinned("users.list"); ok {
		t.Error("reset kept the pin")
	}
	if _, got := f.call(t, "GET", "/__mockmachina/collections/cart", "", nil); got["count"] != float64(2) {
		t.Errorf("reset left %v items, want the 2 seeded", got["count"])
	}
}

func TestUIData_Add(t *testing.T) {
	t.Parallel()

	f := dataFixture(t)
	form := "item=" + url.QueryEscape(`{"sku":"HAT","qty":2}`)
	rec := f.raw(t, "POST", "/__mockmachina/ui/data/cart/add", form, htmx)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "<code>HAT</code>") {
		t.Fatalf("add = %d, item not shown:\n%s", rec.Code, rec.Body)
	}
	rec = httptest.NewRecorder()
	f.mock.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), "GET", "/cart", nil))
	var items []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &items); err != nil || len(items) != 3 || items[2]["sku"] != "HAT" || items[2]["id"] == "" {
		t.Errorf("GET /cart after add = %s", rec.Body)
	}

	for body, want := range map[string]string{
		`{"id":"c_1","sku":"DUP"}`: "already exists",
		`[1, 2]`:                   "send one JSON object",
	} {
		rec = f.raw(t, "POST", "/__mockmachina/ui/data/cart/add", "item="+url.QueryEscape(body), htmx)
		if b := rec.Body.String(); !strings.Contains(b, want) || !strings.Contains(b, "<details class=\"add-item\" open>") {
			t.Errorf("%s: want %q and the form left open with the draft:\n%s", body, want, b)
		}
	}
}

func TestCollections_Post(t *testing.T) {
	t.Parallel()

	f := dataFixture(t)
	code, got := f.call(t, "POST", "/__mockmachina/collections/cart", `{"id":"c_3","sku":"SOCKS"}`, nil)
	if code != 201 || got["id"] != "c_3" || got["sku"] != "SOCKS" {
		t.Errorf("POST collection = %d %v", code, got)
	}
	for body, want := range map[string]string{`{"id":"c_3"}`: "conflict", `"nope"`: "invalid_body"} {
		if _, got := f.call(t, "POST", "/__mockmachina/collections/cart", body, nil); got["error"] != want {
			t.Errorf("%s: error %v, want %s", body, got["error"], want)
		}
	}
	if code, got := f.call(t, "POST", "/__mockmachina/collections/carts", `{}`, nil); code != 404 || got["error"] != "unknown_collection" {
		t.Errorf("unknown collection = %d %v", code, got)
	}
}

func TestUIData_EditItem(t *testing.T) {
	t.Parallel()

	f := dataFixture(t)
	body := f.raw(t, "GET", "/__mockmachina/ui/data/cart/c_1/edit", "", nil).Body.String()
	if !strings.Contains(body, "&#34;sku&#34;: &#34;TEE&#34;") || !strings.Contains(body, `hx-post="/__mockmachina/ui/data/cart/c_1"`) {
		t.Fatalf("item form:\n%s", body)
	}
	rec := f.raw(t, "POST", "/__mockmachina/ui/data/cart/c_1", "item="+url.QueryEscape(`{"id":"changed","sku":"HAT","qty":3}`), htmx)
	if rec.Header().Get("HX-Redirect") != "/__mockmachina/ui/data/cart" {
		t.Fatalf("save item:\n%s", rec.Body)
	}
	rec = httptest.NewRecorder()
	f.mock.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), "GET", "/cart/c_1", nil))
	if got := rec.Body.String(); !strings.Contains(got, `"id":"c_1"`) || !strings.Contains(got, `"sku":"HAT"`) || strings.Contains(got, "TEE") {
		t.Errorf("GET /cart/c_1 after edit = %s; want HAT with its own id", got)
	}
	if body := f.raw(t, "POST", "/__mockmachina/ui/data/cart/c_1", "item="+url.QueryEscape(`[1]`), htmx).Body.String(); !strings.Contains(body, "send one JSON object") {
		t.Errorf("bad JSON:\n%s", body)
	}
	if code, got := f.call(t, "PUT", "/__mockmachina/collections/cart/c_1", `{"sku":"SOCK"}`, nil); code != 200 || got["sku"] != "SOCK" || got["id"] != "c_1" {
		t.Errorf("PUT item = %d %v", code, got)
	}
	if code, got := f.call(t, "PUT", "/__mockmachina/collections/cart/nope", `{"sku":"SOCK"}`, nil); code != 404 || got["error"] != "unknown_item" {
		t.Errorf("PUT unknown item = %d %v", code, got)
	}
}
