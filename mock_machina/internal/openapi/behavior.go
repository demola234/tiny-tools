package openapi

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/demola234/tiny-tools/mock_machina/internal/model"
)

// Behaviors (Phase 10b) in OpenAPI: kept in x-mockmachina so they come back
// on import, and described in plain OpenAPI (paging parameters and headers,
// a 429 answer, downloads and uploads) so other tools see them too.

// rateLimitMarker marks the 429 response export adds, which import skips:
// it describes rateLimit, not a state.
const rateLimitMarker = "rateLimit"

func intNumber(n int64) json.Number { return json.Number(strconv.FormatInt(n, 10)) }

func behaviorsOut(r *model.Route, ext *omap) {
	if r.Paginate != nil {
		ext.set("paginate", paginateOut(r.Paginate))
	}
	if r.RateLimit != nil {
		ext.set("rateLimit", rateLimitOut(r.RateLimit))
	}
	if r.Download != "" {
		ext.set("download", r.Download)
	}
	if r.Request != nil && r.Request.Upload != nil {
		ext.set("upload", uploadOut(r.Request.Upload))
	}
}

func paginateOut(p *model.Paginate) *omap {
	page := &omap{}
	page.set("style", string(p.Style))
	page.set("size", intNumber(int64(p.Size)))
	if p.Total > 0 {
		page.set("total", intNumber(int64(p.Total)))
	}
	if p.Items != "" {
		page.set("items", p.Items)
	}
	if p.Params != model.DefaultPageParams() {
		params := &omap{}
		params.set("cursor", p.Params.Cursor)
		params.set("page", p.Params.Page)
		params.set("perPage", p.Params.PerPage)
		page.set("params", params)
	}
	return page
}

func rateLimitOut(rl *model.RateLimit) *omap {
	limit := &omap{}
	limit.set("limit", intNumber(int64(rl.Limit)))
	limit.set("per", rl.Per.String())
	limit.set("by", string(rl.By))
	if rl.State != "" {
		limit.set("state", rl.State)
	}
	return limit
}

func uploadOut(u *model.Upload) *omap {
	up := &omap{}
	if u.Max > 0 {
		up.set("max", intNumber(u.Max))
	}
	if len(u.Types) > 0 {
		up.set("types", anyList(u.Types))
	}
	if u.Field != "" {
		up.set("field", u.Field)
	}
	return up
}

func stateBehaviorsOut(st *model.State, ext *omap) {
	if st.Speed > 0 {
		ext.set("speed", intNumber(st.Speed))
	}
	switch {
	case st.UploadSpeed.Stall:
		ext.set("uploadSpeed", "stall")
	case st.UploadSpeed.Rate > 0:
		ext.set("uploadSpeed", intNumber(st.UploadSpeed.Rate))
	}
}

// pageParamsOut lists the query parameters a paginated route reads.
func pageParamsOut(r *model.Route, params []any) []any {
	p := r.Paginate
	if p == nil {
		return params
	}
	names := []string{p.Params.Cursor}
	if p.Style == model.PagePage {
		names = []string{p.Params.Page, p.Params.PerPage}
	}
	for _, name := range names {
		if slices.ContainsFunc(params, func(v any) bool {
			o, _ := v.(*omap)
			return o != nil && o.str("in") == "query" && o.str("name") == name
		}) {
			continue
		}
		o := &omap{}
		o.set("name", name)
		o.set("in", "query")
		schema := &omap{}
		if name == p.Params.Cursor {
			schema.set("type", "string")
		} else {
			schema.set("type", "integer")
			schema.set("minimum", intNumber(1))
		}
		o.set("schema", schema)
		params = append(params, o)
	}
	return params
}

// uploadBodyOut describes an upload as multipart/form-data.
func uploadBodyOut(u *model.Upload, body *omap) *omap {
	if body == nil {
		body = &omap{}
		body.set("required", true)
	}
	content, _ := body.get("content").(*omap)
	if content == nil {
		content = &omap{}
		body.set("content", content)
	}
	field := u.Field
	if field == "" {
		field = "file"
	}
	file := &omap{}
	file.set("type", "string")
	file.set("format", "binary")
	props := &omap{}
	props.set(field, file)
	schema := &omap{}
	schema.set("type", "object")
	schema.set("properties", props)
	media := &omap{}
	media.set("schema", schema)
	if len(u.Types) > 0 {
		enc := &omap{}
		enc.set("contentType", strings.Join(u.Types, ", "))
		encoding := &omap{}
		encoding.set(field, enc)
		media.set("encoding", encoding)
	}
	content.set("multipart/form-data", media)
	return body
}

func header(description, typ string) *omap {
	schema := &omap{}
	schema.set("type", typ)
	h := &omap{}
	h.set("description", description)
	h.set("schema", schema)
	return h
}

// responseBehaviorsOut adds the headers paging, rate limits and downloads
// send, the file type of a download, and a 429 answer for a rate limit.
func responseBehaviorsOut(r *model.Route, out *omap) {
	for i, code := range out.keys {
		resp, _ := out.vals[i].(*omap)
		n, err := strconv.Atoi(code)
		if resp == nil || err != nil {
			continue
		}
		headers := &omap{}
		if n >= 200 && n < 300 {
			successHeaders(r, headers)
			fileContent(r, n, resp)
		}
		if r.RateLimit != nil {
			rateHeaders(headers, n == 429)
		}
		if len(headers.keys) > 0 {
			resp.set("headers", headers)
		}
	}
	if r.RateLimit != nil && out.get("429") == nil {
		headers := &omap{}
		rateHeaders(headers, true)
		resp := &omap{}
		resp.set("description", "Too Many Requests: over "+strconv.Itoa(r.RateLimit.Limit)+" requests per "+r.RateLimit.Per.String())
		resp.set("headers", headers)
		marker := &omap{}
		marker.set(rateLimitMarker, true)
		resp.set(extension, marker)
		out.set("429", resp)
	}
}

func successHeaders(r *model.Route, headers *omap) {
	if r.Paginate != nil && r.Paginate.Style == model.PagePage {
		headers.set("X-Total-Count", header("How many items there are across all pages.", "integer"))
		headers.set("Link", header("The next and last pages, as RFC 8288 links.", "string"))
	}
	if r.Download != "" {
		headers.set("Content-Disposition", header("attachment, with the file name.", "string"))
	}
}

func rateHeaders(headers *omap, limited bool) {
	headers.set("X-RateLimit-Limit", header("Requests allowed in a window.", "integer"))
	headers.set("X-RateLimit-Remaining", header("Requests left in this window.", "integer"))
	headers.set("X-RateLimit-Reset", header("Seconds until the window resets.", "integer"))
	if limited {
		headers.set("Retry-After", header("Seconds to wait before trying again.", "integer"))
	}
}

// fileContent adds the media type of each state answering with a file, as
// a binary schema.
func fileContent(r *model.Route, status int, resp *omap) {
	for _, ns := range r.States {
		st := ns.State
		ct, _, _ := strings.Cut(st.Body.ContentType, ";")
		if st.EffectiveStatus() != status || ct == "" || strings.HasPrefix(ct, "application/json") || len(st.Body.Data) == 0 {
			continue
		}
		content, _ := resp.get("content").(*omap)
		if content == nil {
			content = &omap{}
			resp.set("content", content)
		}
		if content.get(ct) != nil {
			continue
		}
		schema := &omap{}
		schema.set("type", "string")
		schema.set("format", "binary")
		media := &omap{}
		media.set("schema", schema)
		content.set(ct, media)
	}
}

func intOf(v any) int64 {
	n, _ := number(v)
	return int64(n)
}

func applyBehaviors(r *model.Route, ext *omap) {
	if p := ext.obj("paginate"); p != nil {
		page := &model.Paginate{Style: model.PageStyle(orDefault(p.str("style"), string(model.PageCursor))), Size: int(intOf(p.get("size"))), Total: int(intOf(p.get("total"))), Items: p.str("items"), Params: model.DefaultPageParams()}
		if page.Size == 0 {
			page.Size = 20
		}
		if params := p.obj("params"); params != nil {
			page.Params = model.PageParams{Cursor: params.str("cursor"), Page: params.str("page"), PerPage: params.str("perPage")}
		}
		r.Paginate = page
		dropPageParams(r)
	}
	if rl := ext.obj("rateLimit"); rl != nil {
		r.RateLimit = &model.RateLimit{Limit: int(intOf(rl.get("limit"))), Per: duration(rl.get("per")), By: model.RateScope(orDefault(rl.str("by"), string(model.RateByClient))), State: rl.str("state")}
	}
	r.Download = ext.str("download")
	if u := ext.obj("upload"); u != nil {
		if r.Request == nil {
			r.Request = &model.Request{}
		}
		r.Request.Upload = &model.Upload{Max: intOf(u.get("max")), Types: nilIfEmpty(textList(u.get("types"))), Field: u.str("field")}
	}
}

func nilIfEmpty(list []string) []string {
	if len(list) == 0 {
		return nil
	}
	return list
}

// dropPageParams removes the paging parameters export added: paginate
// implies them.
func dropPageParams(r *model.Route) {
	if r.Request == nil {
		return
	}
	p := r.Paginate.Params
	r.Request.Query = slices.DeleteFunc(r.Request.Query, func(q model.Param) bool {
		return q.Name == p.Cursor || q.Name == p.Page || q.Name == p.PerPage
	})
	if len(r.Request.Params)+len(r.Request.Query)+len(r.Request.Headers) == 0 && r.Request.Body == nil && r.Request.Upload == nil {
		r.Request = nil
	}
}

func applyStateBehaviors(st *model.State, ext *omap) {
	st.Speed = intOf(ext.get("speed"))
	switch v := ext.get("uploadSpeed"); {
	case v == "stall":
		st.UploadSpeed.Stall = true
	case v != nil:
		st.UploadSpeed.Rate = intOf(v)
	}
}
