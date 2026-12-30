package config

import (
	"fmt"
	"math"
	"mime"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/demola234/tiny-tools/mock_machina/internal/model"
	"github.com/demola234/tiny-tools/mock_machina/internal/tmpl"
)

// Behaviors (Phase 10b): paginate, rateLimit and download on a route,
// request.upload, and speed and uploadSpeed on a state.

var (
	paginateFields  = []string{"style", "size", "total", "items", "params"}
	pageParamFields = []string{"cursor", "page", "perPage"}
	rateLimitFields = []string{"limit", "per", "by", "state"}
	uploadFields    = []string{"max", "types", "field"}

	pageStyles = []string{string(model.PageCursor), string(model.PagePage)}
	rateScopes = []string{string(model.RateByClient), string(model.RateByToken), string(model.RateByAll)}

	queryName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.\-\[\]]*$`)
	fieldName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

const (
	defaultPageSize = 20
	maxPageSize     = 1000
	maxPageTotal    = 100_000
	minRateWindow   = time.Second
	maxRateWindow   = 24 * time.Hour
	maxBodyFile     = 50 << 20
	minSpeed        = 1000
	stallSpeed      = "stall"
)

func (l *loader) routeBehaviors(f map[string]*yaml.Node, r *model.Route) {
	if v := f["paginate"]; v != nil {
		r.Paginate = l.paginate(r, v)
	}
	if v := f["rateLimit"]; v != nil {
		r.RateLimit = l.rateLimit(r, v)
	}
	if v := f["download"]; v != nil {
		l.download(r, v)
	}
}

func (l *loader) paginate(r *model.Route, v *yaml.Node) *model.Paginate {
	file := r.Src.File
	if r.Method != model.MethodGet && r.Method != model.MethodCRUD {
		l.add(file, v.Line, "paginate works on GET and CRUD routes, not %s", r.Method)
		return nil
	}
	p := &model.Paginate{Style: model.PageCursor, Size: defaultPageSize, Params: model.DefaultPageParams(), Src: model.Source{File: file, Line: v.Line}}
	if isTrue(v) {
		return p
	}
	if v.Kind != yaml.MappingNode {
		l.add(file, v.Line, "paginate must be true or a mapping, like { style: cursor, size: 20 }")
		return nil
	}
	f := l.fields(file, v, paginateFields, nil)
	if n := f["style"]; n != nil {
		if !slices.Contains(pageStyles, n.Value) {
			l.add(file, n.Line, "paginate style %q isn't valid (%s)", n.Value, closeMatchOr(n.Value, pageStyles, "styles: cursor, page"))
		}
		p.Style = model.PageStyle(n.Value)
	}
	if n := f["size"]; n != nil {
		p.Size = l.count(file, "paginate size", n, 1, maxPageSize)
	}
	if n := f["total"]; n != nil {
		p.Total = l.count(file, "paginate total", n, 0, maxPageTotal)
	}
	if n := f["items"]; n != nil {
		if r.Method == model.MethodCRUD {
			l.add(file, n.Line, "paginate items doesn't apply to a CRUD route; its collection is the list")
		} else if !fieldName.MatchString(n.Value) {
			l.add(file, n.Line, "paginate items %q must name a field of the body, like users", n.Value)
		}
		p.Items = n.Value
	}
	if n := f["params"]; n != nil {
		l.pageParams(file, n, &p.Params)
	}
	return p
}

func (l *loader) pageParams(file string, v *yaml.Node, params *model.PageParams) {
	if v.Kind != yaml.MappingNode {
		l.add(file, v.Line, "paginate params must map cursor, page and perPage to query names, like { cursor: after }")
		return
	}
	f := l.fields(file, v, pageParamFields, nil)
	for name, into := range map[string]*string{"cursor": &params.Cursor, "page": &params.Page, "perPage": &params.PerPage} {
		n := f[name]
		if n == nil {
			continue
		}
		if !queryName.MatchString(n.Value) {
			l.add(file, n.Line, "paginate params.%s %q isn't a query parameter name", name, n.Value)
			continue
		}
		*into = n.Value
	}
}

// count reads a whole number between lo and hi.
func (l *loader) count(file, label string, v *yaml.Node, lo, hi int) int {
	n, err := strconv.Atoi(v.Value)
	if err != nil || v.Kind != yaml.ScalarNode {
		l.add(file, v.Line, "%s must be a whole number, like %d", label, max(lo, defaultPageSize))
		return lo
	}
	if n < lo || n > hi {
		l.add(file, v.Line, "%s %d must be from %d to %d", label, n, lo, hi)
		return min(max(n, lo), hi)
	}
	return n
}

func (l *loader) rateLimit(r *model.Route, v *yaml.Node) *model.RateLimit {
	file := r.Src.File
	if r.Method.Stream() || r.Method == model.MethodGRPC {
		l.add(file, v.Line, "rateLimit works on HTTP routes, not %s", r.Method)
		return nil
	}
	if v.Kind != yaml.MappingNode {
		l.add(file, v.Line, "rateLimit must be a mapping, like { limit: 60, per: 1m }")
		return nil
	}
	f := l.fields(file, v, rateLimitFields, nil)
	rl := &model.RateLimit{Per: time.Minute, By: model.RateByClient, Src: model.Source{File: file, Line: v.Line}}
	if f["limit"] == nil {
		l.add(file, v.Line, "rateLimit needs a limit, like { limit: 60, per: 1m }")
		return nil
	}
	rl.Limit = l.count(file, "rateLimit limit", f["limit"], 1, math.MaxInt32)
	if n := f["per"]; n != nil {
		rl.Per = l.window(file, n)
	}
	if n := f["by"]; n != nil {
		if !slices.Contains(rateScopes, n.Value) {
			l.add(file, n.Line, "rateLimit by %q isn't valid (%s)", n.Value, closeMatchOr(n.Value, rateScopes, "client, token or all"))
		}
		rl.By = model.RateScope(n.Value)
	}
	if n := f["state"]; n != nil {
		rl.State = n.Value
		if _, ok := r.States.Get(n.Value); !ok && len(r.States) > 0 {
			names := r.States.Names()
			l.add(file, n.Line, "rateLimit state %q doesn't exist (%s)", n.Value, closeMatchOr(n.Value, names, "states: "+strings.Join(names, ", ")))
		}
	}
	return rl
}

func (l *loader) window(file string, v *yaml.Node) time.Duration {
	d, err := time.ParseDuration(v.Value)
	switch {
	case err != nil:
		l.add(file, v.Line, "rateLimit per %q isn't a duration, like 1m or 1h", v.Value)
	case d < minRateWindow || d > maxRateWindow:
		l.add(file, v.Line, "rateLimit per %q must be from 1s to 24h", v.Value)
	default:
		return d
	}
	return time.Minute
}

func (l *loader) download(r *model.Route, v *yaml.Node) {
	file := r.Src.File
	switch {
	case r.Method.Stream() || r.Method == model.MethodGRPC || r.Method == model.MethodGraphQL:
		l.add(file, v.Line, "download works on HTTP routes, not %s", r.Method)
	case v.Kind != yaml.ScalarNode || v.Value == "" || strings.ContainsAny(v.Value, "/\\\"\n"):
		l.add(file, v.Line, "download must be a file name, like invoice-{{path.id}}.pdf")
	default:
		if _, err := tmpl.Parse(v.Value); err != nil {
			l.add(file, v.Line, "download: %v", err)
			return
		}
		r.Download = v.Value
	}
}

func (l *loader) upload(r *model.Route, v *yaml.Node) *model.Upload {
	file := r.Src.File
	switch r.Method {
	case model.MethodPost, model.MethodPut, model.MethodPatch, model.MethodCRUD:
	default:
		l.add(file, v.Line, "request.upload works on POST, PUT, PATCH and CRUD routes, not %s", r.Method)
		return nil
	}
	if v.Kind != yaml.MappingNode {
		l.add(file, v.Line, "request.upload must be a mapping, like { max: 5MB, types: [image/png] }")
		return nil
	}
	f := l.fields(file, v, uploadFields, nil)
	u := &model.Upload{Src: model.Source{File: file, Line: v.Line}}
	if n := f["max"]; n != nil {
		u.Max = l.size(file, "request.upload max", n)
	}
	if n := f["types"]; n != nil {
		u.Types = l.mediaTypes(file, n)
	}
	if n := f["field"]; n != nil {
		u.Field = n.Value
	}
	return u
}

func (l *loader) mediaTypes(file string, v *yaml.Node) []string {
	var types []string
	if v.Kind != yaml.SequenceNode || v.Decode(&types) != nil || len(types) == 0 {
		l.add(file, v.Line, "request.upload types must list media types, like [image/png, image/jpeg]")
		return nil
	}
	for _, t := range types {
		if _, _, err := mime.ParseMediaType(t); err != nil || !strings.Contains(t, "/") {
			l.add(file, v.Line, "request.upload types: %q isn't a media type, like image/png or image/*", t)
		}
	}
	return types
}

var sizeUnits = map[string]int64{"": 1, "b": 1, "kb": 1000, "mb": 1000 * 1000, "gb": 1000 * 1000 * 1000, "kib": 1 << 10, "mib": 1 << 20, "gib": 1 << 30}

var sizePattern = regexp.MustCompile(`^\s*([0-9]+(?:\.[0-9]+)?)\s*([A-Za-z]*)\s*$`)

// parseSize reads sizes like 5MB, 200KB or 1.5MiB.
func parseSize(text string) (int64, bool) {
	m := sizePattern.FindStringSubmatch(text)
	if m == nil {
		return 0, false
	}
	unit, ok := sizeUnits[strings.ToLower(m[2])]
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return 0, false
	}
	return int64(n * float64(unit)), true
}

func (l *loader) size(file, label string, v *yaml.Node) int64 {
	n, ok := parseSize(v.Value)
	if !ok || n <= 0 {
		l.add(file, v.Line, "%s %q isn't a size, like 5MB or 200KB", label, v.Value)
		return 0
	}
	return n
}

// speed reads a rate like 200KB/s.
func (l *loader) speed(file, label string, v *yaml.Node) int64 {
	text, ok := strings.CutSuffix(strings.TrimSpace(v.Value), "/s")
	n, sized := parseSize(text)
	switch {
	case !ok || !sized:
		l.add(file, v.Line, "%s %q isn't a speed, like 200KB/s", label, v.Value)
		return 0
	case n < minSpeed:
		l.add(file, v.Line, "%s %q is under the 1KB/s floor", label, v.Value)
		return minSpeed
	}
	return n
}

func (l *loader) stateBehaviors(file string, method model.Method, f map[string]*yaml.Node, st *model.State) {
	if v := f["speed"]; v != nil {
		if method.Stream() || method == model.MethodGRPC {
			l.add(file, v.Line, "speed works on HTTP routes, not %s", method)
		} else {
			st.Speed = l.speed(file, "speed", v)
		}
	}
	if v := f["uploadSpeed"]; v != nil {
		switch {
		case method != model.MethodPost && method != model.MethodPut && method != model.MethodPatch && method != model.MethodCRUD:
			l.add(file, v.Line, "uploadSpeed works on POST, PUT, PATCH and CRUD routes, not %s", method)
		case v.Value == stallSpeed:
			st.UploadSpeed.Stall = true
		default:
			st.UploadSpeed.Rate = l.speed(file, "uploadSpeed", v)
		}
	}
}

// faultAt reads where a truncated body stops: 70% or 0.7.
func (l *loader) faultAt(file string, v *yaml.Node) float64 {
	text := strings.TrimSpace(v.Value)
	scale := 1.0
	if t, ok := strings.CutSuffix(text, "%"); ok {
		text, scale = t, 100
	}
	n, err := strconv.ParseFloat(text, 64)
	at := n / scale
	if err != nil || at <= 0 || at >= 1 {
		l.add(file, v.Line, "fault at must be between 0%% and 100%%, like 70%%")
		return 0
	}
	return at
}

func isTrue(v *yaml.Node) bool {
	return v.Kind == yaml.ScalarNode && v.Tag == "!!bool" && v.Value == "true"
}

func bodyTooBig(file string, size int) string {
	if size <= maxBodyFile {
		return ""
	}
	return fmt.Sprintf("body file %q is %d MB, over the 50 MB limit", path.Base(file), size>>20)
}
