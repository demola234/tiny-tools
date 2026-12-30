package server_test

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/demola234/tiny-tools/mock_machina/internal/model"
	"github.com/demola234/tiny-tools/mock_machina/internal/seed"
	"github.com/demola234/tiny-tools/mock_machina/internal/server"
)

func pagedProject(p *model.Paginate, body string) *model.Project {
	p.Params = model.DefaultPageParams()
	return &model.Project{Routes: []*model.Route{{
		ID: "users.list", Method: model.MethodGet, Path: "/users", Active: "ok", Paginate: p,
		States: model.States{
			{Name: "ok", State: &model.State{Body: jsonBody(body)}},
			{Name: "down", State: &model.State{Status: 503, Body: jsonBody(`[1,2,3]`)}},
		},
	}}}
}

type pageStep struct {
	target, state string
	code          int
	want          string
	headers       map[string]string
}

func runPages(t *testing.T, p *model.Project, steps []pageStep) {
	t.Helper()
	h, err := server.New(p, server.Options{Seed: seed.New(1)})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range steps {
		req := httptest.NewRequestWithContext(t.Context(), "GET", s.target, nil)
		if s.state != "" {
			req.Header.Set("X-Mock-State", s.state)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != s.code || rec.Body.String() != s.want {
			t.Errorf("GET %s = %d %s\nwant %d %s", s.target, rec.Code, rec.Body, s.code, s.want)
		}
		for k, v := range s.headers {
			if got := rec.Header().Get(k); got != v {
				t.Errorf("GET %s %s = %q, want %q", s.target, k, got, v)
			}
		}
	}
}

func TestPaginate_Cursor(t *testing.T) {
	t.Parallel()

	runPages(t, pagedProject(&model.Paginate{Style: model.PageCursor, Size: 2}, `[{"id":"u_1"},{"id":"u_2"},{"id":"u_3"}]`), []pageStep{
		{target: "/users", code: 200, want: `{"items":[{"id":"u_1"},{"id":"u_2"}],"nextCursor":"Mg"}`},
		{target: "/users?cursor=Mg", code: 200, want: `{"items":[{"id":"u_3"}],"nextCursor":null}`},
		{target: "/users?cursor=nope!", code: 400, want: `{"error":"bad_cursor","message":"cursor \"nope!\" isn't one this route gave out; start without one"}` + "\n"},
		{target: "/users", state: "down", code: 503, want: `[1,2,3]`},
	})
}

func TestPaginate_CursorInAnObject(t *testing.T) {
	t.Parallel()

	body := `{"meta":{"v":1},"users":[{"id":"u_1"},{"id":"u_2"},{"id":"u_3"}],"nextCursor":null,"x":true}`
	runPages(t, pagedProject(&model.Paginate{Style: model.PageCursor, Size: 2}, body), []pageStep{
		{target: "/users", code: 200, want: `{"meta":{"v":1},"users":[{"id":"u_1"},{"id":"u_2"}],"nextCursor":"Mg","x":true}`},
	})
	two := `{"a":[1],"b":[2]}`
	runPages(t, pagedProject(&model.Paginate{Style: model.PageCursor, Size: 1}, two), []pageStep{
		{target: "/users", code: 200, want: two},
	})
	runPages(t, pagedProject(&model.Paginate{Style: model.PageCursor, Size: 1, Items: "b"}, `{"a":[1],"b":[2,3]}`), []pageStep{
		{target: "/users", code: 200, want: `{"a":[1],"b":[2],"nextCursor":"MQ"}`},
	})
}

func TestPaginate_Page(t *testing.T) {
	t.Parallel()

	runPages(t, pagedProject(&model.Paginate{Style: model.PagePage, Size: 2}, `[1,2,3,4,5]`), []pageStep{
		{target: "/users", code: 200, want: `[1,2]`, headers: map[string]string{
			"X-Total-Count": "5",
			"Link":          `</users?page=2&perPage=2>; rel="next", </users?page=3&perPage=2>; rel="last"`,
		}},
		{target: "/users?page=3&perPage=2&sort=name", code: 200, want: `[5]`, headers: map[string]string{
			"Link": `</users?page=3&perPage=2&sort=name>; rel="last"`,
		}},
		{target: "/users?page=9", code: 200, want: `[]`},
		{target: "/users?perPage=5", code: 200, want: `[1,2,3,4,5]`},
		{target: "/users?page=0", code: 400, want: `{"error":"bad_page","message":"page must be a whole number from 1"}` + "\n"},
		{target: "/users?perPage=5000", code: 400, want: `{"error":"bad_page","message":"perPage must be a whole number from 1 to 1000"}` + "\n"},
	})
}

func TestPaginate_Total(t *testing.T) {
	t.Parallel()

	tests := []struct{ name, body, want string }{
		{"prefixed ids continue", `[{"id":"u_1","n":"a"},{"id":"u_2","n":"b"}]`, `{"items":[{"id":"u_3","n":"a"},{"id":"u_4","n":"b"},{"id":"u_5","n":"a"}],"nextCursor":null}`},
		{"padding kept", `[{"id":"ord_0098"},{"id":"ord_0099"}]`, `{"items":[{"id":"ord_0100"},{"id":"ord_0101"},{"id":"ord_0102"}],"nextCursor":null}`},
		{"numbers continue", `[{"id":7},{"id":9}]`, `{"items":[{"id":10},{"id":11},{"id":12}],"nextCursor":null}`},
		{"other ids get a copy number", `[{"id":"alpha"},{"id":"beta"}]`, `{"items":[{"id":"alpha-2"},{"id":"beta-2"},{"id":"alpha-3"}],"nextCursor":null}`},
		{"no ids repeat as they are", `["a","b"]`, `{"items":["a","b","a"],"nextCursor":null}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			runPages(t, pagedProject(&model.Paginate{Style: model.PageCursor, Size: 3, Total: 5}, tc.body), []pageStep{
				{target: "/users?cursor=Mg", code: 200, want: tc.want},
			})
		})
	}
}

func TestPaginate_CRUD(t *testing.T) {
	t.Parallel()

	p := crudProject(cartData)
	p.Routes[0].Paginate = &model.Paginate{Style: model.PagePage, Size: 1, Params: model.DefaultPageParams()}
	runPages(t, p, []pageStep{
		{target: "/cart/items?page=2", code: 200, want: `[{"id":"i_2","name":"Milk","qty":2}]`, headers: map[string]string{"X-Total-Count": "2"}},
		{target: "/cart/items?page=1&name=Milk", code: 200, want: `[{"id":"i_2","name":"Milk","qty":2}]`},
		{target: "/cart/items/i_1", code: 200, want: `{"id":"i_1","name":"Tea","qty":1}`},
	})
	if strings.Contains(cartData, "page") {
		t.Fatal("fixture shouldn't have a page field")
	}
}
