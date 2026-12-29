package config_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/demola234/tiny-tools/mock_machina/internal/model"
)

const behaviorRoutes = `list:
  route: GET /users
  paginate: { style: page, size: 10, total: 137, items: users, params: { perPage: limit } }
  rateLimit: { limit: 60, per: 1m, by: token, state: limited }
  states:
    ok:
      body: { users: [{ id: u_1 }] }
    limited:
      status: 429
invoice:
  route: GET /orders/{id}/invoice.pdf
  download: invoice-{{path.id}}.pdf
  states:
    ok:
      body: invoice.pdf
    slow:
      body: invoice.pdf
      speed: 200KB/s
    cut:
      body: invoice.pdf
      fault: { type: truncated, at: 70% }
avatar:
  route: POST /users/{id}/avatar
  request:
    upload: { max: 5MB, types: [image/png, image/jpeg], field: file }
  states:
    ok:
      status: 204
    slow:
      uploadSpeed: 400KB/s
    stall:
      uploadSpeed: stall
`

func TestLoadFS_Behaviors(t *testing.T) {
	t.Parallel()

	p := loadClean(t, map[string]string{"routes/users.yaml": behaviorRoutes, "routes/users/invoice.pdf": "%PDF-1.7"})
	list, _ := p.Route("users.list")
	wantPage := &model.Paginate{
		Style: model.PagePage, Size: 10, Total: 137, Items: "users",
		Params: model.PageParams{Cursor: "cursor", Page: "page", PerPage: "limit"},
		Src:    model.Source{File: "routes/users.yaml", Line: 3},
	}
	if diff := cmp.Diff(wantPage, list.Paginate); diff != "" {
		t.Errorf("paginate (-want +got):\n%s", diff)
	}
	wantRate := &model.RateLimit{Limit: 60, Per: time.Minute, By: model.RateByToken, State: "limited", Src: model.Source{File: "routes/users.yaml", Line: 4}}
	if diff := cmp.Diff(wantRate, list.RateLimit); diff != "" {
		t.Errorf("rateLimit (-want +got):\n%s", diff)
	}

	invoice, _ := p.Route("users.invoice")
	ok, _ := invoice.States.Get("ok")
	slow, _ := invoice.States.Get("slow")
	cut, _ := invoice.States.Get("cut")
	if invoice.Download != "invoice-{{path.id}}.pdf" || ok.Body.ContentType != "application/pdf" || slow.Speed != 200_000 || cut.Fault.At != 0.7 {
		t.Errorf("download %q, type %q, speed %d, at %v", invoice.Download, ok.Body.ContentType, slow.Speed, cut.Fault.At)
	}

	avatar, _ := p.Route("users.avatar")
	wantUpload := &model.Upload{Max: 5_000_000, Types: []string{"image/png", "image/jpeg"}, Field: "file", Src: model.Source{File: "routes/users.yaml", Line: 25}}
	if diff := cmp.Diff(wantUpload, avatar.Request.Upload); diff != "" {
		t.Errorf("upload (-want +got):\n%s", diff)
	}
	slowUp, _ := avatar.States.Get("slow")
	stall, _ := avatar.States.Get("stall")
	if slowUp.UploadSpeed.Rate != 400_000 || !stall.UploadSpeed.Stall {
		t.Errorf("upload speeds %+v %+v", slowUp.UploadSpeed, stall.UploadSpeed)
	}
}

func TestLoadFS_PaginateTrue(t *testing.T) {
	t.Parallel()

	p := loadClean(t, map[string]string{"routes/users.yaml": "list:\n  route: GET /users\n  paginate: true\n  states:\n    ok:\n      body: []\n"})
	r, _ := p.Route("users.list")
	if r.Paginate == nil || r.Paginate.Style != model.PageCursor || r.Paginate.Size != 20 || r.Paginate.Params.Cursor != "cursor" {
		t.Errorf("paginate: true = %+v", r.Paginate)
	}
}

func TestLoadFS_BehaviorProblems(t *testing.T) {
	t.Parallel()

	get := func(field string) string {
		return "list:\n  route: GET /users\n" + field + "  states:\n    ok:\n      body: []\n"
	}
	post := func(field, state string) string {
		return "add:\n  route: POST /users\n" + field + "  states:\n    ok:\n" + state + "      status: 201\n"
	}
	tests := []struct{ name, file, want string }{
		{"paginate on POST", post("  paginate: true\n", ""), `routes/users.yaml:3: paginate works on GET and CRUD routes, not POST`},
		{"paginate style", get("  paginate: { style: offset }\n"), `routes/users.yaml:3: paginate style "offset" isn't valid (styles: cursor, page)`},
		{"paginate size", get("  paginate: { size: 0 }\n"), `routes/users.yaml:3: paginate size 0 must be from 1 to 1000`},
		{"paginate total", get("  paginate: { total: lots }\n"), `routes/users.yaml:3: paginate total must be a whole number, like 20`},
		{"paginate items", get("  paginate: { items: a.b }\n"), `routes/users.yaml:3: paginate items "a.b" must name a field of the body, like users`},
		{"paginate param", get("  paginate: { params: { cursor: \"a b\" } }\n"), `routes/users.yaml:3: paginate params.cursor "a b" isn't a query parameter name`},
		{"paginate unknown", get("  paginate: { pageSize: 5 }\n"), `routes/users.yaml:3: unknown field "pageSize" (expected one of: style, size, total, items, params)`},
		{"rate no limit", get("  rateLimit: { per: 1m }\n"), `routes/users.yaml:3: rateLimit needs a limit, like { limit: 60, per: 1m }`},
		{"rate window", get("  rateLimit: { limit: 5, per: 2d }\n"), `routes/users.yaml:3: rateLimit per "2d" isn't a duration, like 1m or 1h`},
		{"rate window short", get("  rateLimit: { limit: 5, per: 10ms }\n"), `routes/users.yaml:3: rateLimit per "10ms" must be from 1s to 24h`},
		{"rate by", get("  rateLimit: { limit: 5, by: ip }\n"), `routes/users.yaml:3: rateLimit by "ip" isn't valid (client, token or all)`},
		{"rate state", get("  rateLimit: { limit: 5, state: limted }\n"), `routes/users.yaml:3: rateLimit state "limted" doesn't exist (states: ok)`},
		{"download path", get("  download: a/b.pdf\n"), `routes/users.yaml:3: download must be a file name, like invoice-{{path.id}}.pdf`},
		{"upload on GET", "list:\n  route: GET /users\n  request:\n    upload: { max: 1MB }\n  states:\n    ok: {}\n", `routes/users.yaml:4: request.upload works on POST, PUT, PATCH and CRUD routes, not GET`},
		{"upload max", post("  request:\n    upload: { max: big }\n", ""), `routes/users.yaml:4: request.upload max "big" isn't a size, like 5MB or 200KB`},
		{"upload types", post("  request:\n    upload: { types: [png] }\n", ""), `routes/users.yaml:4: request.upload types: "png" isn't a media type, like image/png or image/*`},
		{"speed", get("") + "      speed: fast\n", `routes/users.yaml:6: speed "fast" isn't a speed, like 200KB/s`},
		{"speed floor", get("") + "      speed: 10B/s\n", `routes/users.yaml:6: speed "10B/s" is under the 1KB/s floor`},
		{"upload speed on GET", get("") + "      uploadSpeed: stall\n", `routes/users.yaml:6: uploadSpeed works on POST, PUT, PATCH and CRUD routes, not GET`},
		{"fault at", get("") + "      fault: { type: truncated, at: 120% }\n", `routes/users.yaml:6: fault at must be between 0% and 100%, like 70%`},
		{"fault at on reset", get("") + "      fault: { type: reset, at: 50% }\n", `routes/users.yaml:6: fault at only applies to truncated`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, probs := load(t, map[string]string{"routes/users.yaml": tc.file})
			if got := probs.String(); got != tc.want {
				t.Errorf("problems:\n%s\nwant:\n%s", got, tc.want)
			}
		})
	}
}

func TestLoadFS_BodyFileTooBig(t *testing.T) {
	t.Parallel()

	_, probs := load(t, map[string]string{
		"routes/files.yaml":    "get:\n  route: GET /big\n  states:\n    ok:\n      body: big.bin\n",
		"routes/files/big.bin": strings.Repeat("x", 50<<20+1),
	})
	if got := probs.String(); !strings.Contains(got, `body file "big.bin" is 50 MB, over the 50 MB limit`) {
		t.Errorf("problems: %s", got)
	}
}
