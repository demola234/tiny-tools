package control

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/demola234/tiny-tools/mock_machina/internal/config"
	"github.com/demola234/tiny-tools/mock_machina/internal/model"
)

// Editing the Phase 10b behaviors from JSON and from the dashboard's forms.
// Values that parse but break a rule (a page size of 0, a state that doesn't
// exist) are refused by the check before writing, with lint's message.

type paginateRequest struct {
	Style  string `json:"style"`
	Size   int    `json:"size"`
	Total  int    `json:"total"`
	Items  string `json:"items"`
	Params *struct {
		Cursor  string `json:"cursor"`
		Page    string `json:"page"`
		PerPage string `json:"perPage"`
	} `json:"params"`
}

type rateLimitRequest struct {
	Limit int    `json:"limit"`
	Per   string `json:"per"`
	By    string `json:"by"`
	State string `json:"state"`
}

type uploadRequest struct {
	Max   string   `json:"max"`
	Types []string `json:"types"`
	Field string   `json:"field"`
}

// behaviorRequest is the part of PATCH /routes/{id} that sets behaviors;
// null removes one.
type behaviorRequest struct {
	Paginate  json.RawMessage `json:"paginate"`
	RateLimit json.RawMessage `json:"rateLimit"`
	Download  *string         `json:"download"`
	Upload    json.RawMessage `json:"upload"`
}

func isNull(raw json.RawMessage) bool { return string(bytes.TrimSpace(raw)) == "null" }

func (b behaviorRequest) apply(e *config.RouteEdit) error {
	e.Download = b.Download
	if b.Paginate != nil {
		p, err := decodePaginate(b.Paginate)
		if err != nil {
			return err
		}
		e.Paginate = &p
	}
	if b.RateLimit != nil {
		rl, err := decodeRateLimit(b.RateLimit)
		if err != nil {
			return err
		}
		e.RateLimit = &rl
	}
	if b.Upload != nil {
		u, err := decodeUpload(b.Upload)
		if err != nil {
			return err
		}
		e.Upload = &u
	}
	return nil
}

func decodePaginate(raw json.RawMessage) (*model.Paginate, error) {
	if isNull(raw) {
		return nil, nil
	}
	var r paginateRequest
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, errors.New(`paginate is null or { "style": "cursor", "size": 20 }`)
	}
	return r.paginate(), nil
}

func decodeRateLimit(raw json.RawMessage) (*model.RateLimit, error) {
	if isNull(raw) {
		return nil, nil
	}
	var r rateLimitRequest
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, errors.New(`rateLimit is null or { "limit": 60, "per": "1m" }`)
	}
	return r.rateLimit()
}

func decodeUpload(raw json.RawMessage) (*model.Upload, error) {
	if isNull(raw) {
		return nil, nil
	}
	var r uploadRequest
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, errors.New(`upload is null or { "max": "5MB", "types": ["image/png"] }`)
	}
	return r.upload()
}

func (r paginateRequest) paginate() *model.Paginate {
	p := &model.Paginate{Style: model.PageStyle(cmpOr(r.Style, string(model.PageCursor))), Size: r.Size, Total: r.Total, Items: r.Items, Params: model.DefaultPageParams()}
	if r.Size == 0 {
		p.Size = 20
	}
	if r.Params != nil {
		p.Params = model.PageParams{
			Cursor:  cmpOr(r.Params.Cursor, p.Params.Cursor),
			Page:    cmpOr(r.Params.Page, p.Params.Page),
			PerPage: cmpOr(r.Params.PerPage, p.Params.PerPage),
		}
	}
	return p
}

func (r rateLimitRequest) rateLimit() (*model.RateLimit, error) {
	rl := &model.RateLimit{Limit: r.Limit, Per: time.Minute, By: model.RateScope(cmpOr(r.By, string(model.RateByClient))), State: r.State}
	if r.Per != "" {
		d, err := time.ParseDuration(r.Per)
		if err != nil {
			return nil, fmt.Errorf("rateLimit per %q isn't a duration, like 1m or 1h", r.Per)
		}
		rl.Per = d
	}
	return rl, nil
}

func (r uploadRequest) upload() (*model.Upload, error) {
	u := &model.Upload{Field: strings.TrimSpace(r.Field)}
	for _, t := range r.Types {
		if t = strings.TrimSpace(t); t != "" {
			u.Types = append(u.Types, t)
		}
	}
	if m := strings.TrimSpace(r.Max); m != "" {
		n, ok := config.ParseSize(m)
		if !ok {
			return nil, fmt.Errorf("upload max %q isn't a size, like 5MB or 200KB", m)
		}
		u.Max = n
	}
	return u, nil
}

// speedFrom reads a speed like 200KB/s; "" is 0, full speed.
func speedFrom(field, text string) (int64, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, nil
	}
	n, ok := config.ParseSpeed(text)
	if !ok {
		return 0, fmt.Errorf("%s %q isn't a speed, like 200KB/s", field, text)
	}
	return n, nil
}

// uploadSpeedFrom reads stall or a speed; "" is full speed.
func uploadSpeedFrom(text string) (model.UploadSpeed, error) {
	if strings.TrimSpace(text) == "stall" {
		return model.UploadSpeed{Stall: true}, nil
	}
	n, err := speedFrom("uploadSpeed", text)
	return model.UploadSpeed{Rate: n}, err
}

// speedEdit sets a state edit's speeds from their text, when given.
func speedEdit(e *config.StateEdit, speed, uploadSpeed *string) error {
	if speed != nil {
		n, err := speedFrom("speed", *speed)
		if err != nil {
			return err
		}
		e.Speed = &n
	}
	if uploadSpeed != nil {
		u, err := uploadSpeedFrom(*uploadSpeed)
		if err != nil {
			return err
		}
		e.UploadSpeed = &u
	}
	return nil
}

// speedText and uploadSpeedText write a state's speeds for a form.
func speedText(n int64) string {
	if n == 0 {
		return ""
	}
	return config.FormatSpeed(n)
}

func uploadSpeedText(u model.UploadSpeed) string {
	if u.Stall {
		return "stall"
	}
	return speedText(u.Rate)
}

// behaviorSummary is the one line the routes pane shows about a route's
// behaviors, or "" when it has none.
func behaviorSummary(r *model.Route) string {
	var parts []string
	if p := r.Paginate; p != nil {
		text := fmt.Sprintf("Paged by %s, %d a page", p.Style, p.Size)
		if p.Total > 0 {
			text += fmt.Sprintf(", %d items", p.Total)
		}
		parts = append(parts, text)
	}
	if rl := r.RateLimit; rl != nil {
		parts = append(parts, fmt.Sprintf("Rate limit %d per %s by %s", rl.Limit, shortDuration(rl.Per), rl.By))
	}
	if r.Download != "" {
		parts = append(parts, "Downloads as "+r.Download)
	}
	if r.Request != nil && r.Request.Upload != nil {
		u := r.Request.Upload
		text := "Uploads"
		if u.Max > 0 {
			text += " up to " + config.FormatSize(u.Max)
		}
		if len(u.Types) > 0 {
			text += " of " + strings.Join(u.Types, ", ")
		}
		parts = append(parts, text)
	}
	return strings.Join(parts, " · ")
}

func shortDuration(d time.Duration) string {
	s := d.String()
	for _, zero := range []string{"0s", "0m"} {
		if t, ok := strings.CutSuffix(s, zero); ok && t != "" {
			s = t
		}
	}
	return s
}

// takesUploads is whether a route's method can carry an upload.
func takesUploads(m model.Method) bool {
	return m == model.MethodPost || m == model.MethodPut || m == model.MethodPatch || m == model.MethodCRUD
}

// formSpeeds sets the speeds an edit-state form changed.
func formSpeeds(req *http.Request, st *model.State, e *config.StateEdit) error {
	if req.Form.Has("speed") && strings.TrimSpace(req.FormValue("speed")) != speedText(st.Speed) {
		v := req.FormValue("speed")
		if err := speedEdit(e, &v, nil); err != nil {
			return err
		}
	}
	if req.Form.Has("uploadSpeed") && strings.TrimSpace(req.FormValue("uploadSpeed")) != uploadSpeedText(st.UploadSpeed) {
		v := req.FormValue("uploadSpeed")
		if err := speedEdit(e, nil, &v); err != nil {
			return err
		}
	}
	return nil
}

// behaviorFields are the Behaviors section of the Edit details dialog.
type behaviorFields struct {
	PageStyle    string
	PageSize     string
	PageTotal    string
	RateLimit    string
	RatePer      string
	RateBy       string
	RateState    string
	Download     string
	UploadMax    string
	UploadTypes  string
	TakesUploads bool
	Open         bool
}

func behaviorFieldsOf(r *model.Route) behaviorFields {
	b := behaviorFields{RatePer: "1m", RateBy: string(model.RateByClient), TakesUploads: takesUploads(r.Method), Download: r.Download}
	if p := r.Paginate; p != nil {
		b.PageStyle, b.PageSize = string(p.Style), strconv.Itoa(p.Size)
		if p.Total > 0 {
			b.PageTotal = strconv.Itoa(p.Total)
		}
	}
	if rl := r.RateLimit; rl != nil {
		b.RateLimit, b.RatePer, b.RateBy, b.RateState = strconv.Itoa(rl.Limit), shortDuration(rl.Per), string(rl.By), rl.State
	}
	if r.Request != nil && r.Request.Upload != nil {
		u := r.Request.Upload
		if u.Max > 0 {
			b.UploadMax = config.FormatSize(u.Max)
		}
		b.UploadTypes = strings.Join(u.Types, ", ")
	}
	b.Open = r.Paginate != nil || r.RateLimit != nil || r.Download != "" || b.UploadMax != "" || b.UploadTypes != ""
	return b
}

func (b *behaviorFields) keep(req *http.Request) {
	b.PageStyle, b.PageSize, b.PageTotal = req.FormValue("pageStyle"), req.FormValue("pageSize"), req.FormValue("pageTotal")
	b.RateLimit, b.RatePer, b.RateBy, b.RateState = req.FormValue("rateLimit"), req.FormValue("ratePer"), req.FormValue("rateBy"), req.FormValue("rateState")
	b.Download, b.UploadMax, b.UploadTypes = req.FormValue("download"), req.FormValue("uploadMax"), req.FormValue("uploadTypes")
	b.Open = true
}

func formInt(req *http.Request, field string) (int, error) {
	text := strings.TrimSpace(req.FormValue(field))
	if text == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(text)
	if err != nil {
		return 0, fmt.Errorf("%s %q isn't a whole number", field, text)
	}
	return n, nil
}

// behaviorsFromForm sets the behaviors an Edit details form changed.
func behaviorsFromForm(req *http.Request, r *model.Route, e *config.RouteEdit) error {
	if !req.Form.Has("pageStyle") {
		return nil
	}
	page, err := pageFromForm(req)
	if err != nil {
		return err
	}
	if !samePaginate(page, r.Paginate) {
		e.Paginate = &page
	}
	limit, err := rateFromForm(req)
	if err != nil {
		return err
	}
	if !sameRateLimit(limit, r.RateLimit) {
		e.RateLimit = &limit
	}
	if d := strings.TrimSpace(req.FormValue("download")); d != r.Download {
		e.Download = &d
	}
	if !req.Form.Has("uploadMax") {
		return nil
	}
	up, err := uploadRequest{Max: req.FormValue("uploadMax"), Types: strings.Split(req.FormValue("uploadTypes"), ",")}.upload()
	if err != nil {
		return err
	}
	if up.Max == 0 && len(up.Types) == 0 {
		up = nil
	}
	var current *model.Upload
	if r.Request != nil {
		current = r.Request.Upload
	}
	if up != nil && current != nil {
		up.Field = current.Field
	}
	if !sameUpload(up, current) {
		e.Upload = &up
	}
	return nil
}

func pageFromForm(req *http.Request) (*model.Paginate, error) {
	style := req.FormValue("pageStyle")
	if style == "" {
		return nil, nil
	}
	size, err := formInt(req, "pageSize")
	if err != nil {
		return nil, err
	}
	total, err := formInt(req, "pageTotal")
	if err != nil {
		return nil, err
	}
	return paginateRequest{Style: style, Size: size, Total: total}.paginate(), nil
}

func rateFromForm(req *http.Request) (*model.RateLimit, error) {
	limit, err := formInt(req, "rateLimit")
	if err != nil || limit == 0 && strings.TrimSpace(req.FormValue("rateLimit")) == "" {
		return nil, err
	}
	return rateLimitRequest{Limit: limit, Per: strings.TrimSpace(req.FormValue("ratePer")), By: req.FormValue("rateBy"), State: req.FormValue("rateState")}.rateLimit()
}

// samePaginate, sameRateLimit and sameUpload compare ignoring where in the
// file a value came from.
func samePaginate(a, b *model.Paginate) bool {
	if a == nil || b == nil {
		return a == b
	}
	x, y := *a, *b
	x.Src, y.Src, x.Items, x.Params = model.Source{}, model.Source{}, y.Items, y.Params
	return x == y
}

func sameRateLimit(a, b *model.RateLimit) bool {
	if a == nil || b == nil {
		return a == b
	}
	x, y := *a, *b
	x.Src, y.Src = model.Source{}, model.Source{}
	return x == y
}

func sameUpload(a, b *model.Upload) bool {
	if a == nil || b == nil {
		return a == b
	}
	x, y := *a, *b
	x.Src, y.Src = model.Source{}, model.Source{}
	return reflect.DeepEqual(x, y)
}
