package server

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/demola234/tiny-tools/mock_machina/internal/model"
)

// Pagination (P10b-1, P10b-2): pages are cut from the JSON array a state
// answers with, or from a CRUD collection, after the state is picked and its
// body rendered.

const (
	nextCursorField = "nextCursor"
	maxPerPage      = 1000
)

// pageError is a request asking for a page that can't exist.
type pageError struct{ code, msg string }

func (e *pageError) Error() string { return e.msg }

// field is one key of a JSON object, kept in order.
type field struct {
	key string
	val json.RawMessage
}

// object is a JSON object whose keys keep their order when written again.
type object []field

func decodeObject(data []byte) (object, bool) {
	dec := json.NewDecoder(bytes.NewReader(data))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, false
	}
	var obj object
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return nil, false
		}
		key, _ := t.(string)
		var val json.RawMessage
		if dec.Decode(&val) != nil {
			return nil, false
		}
		obj = append(obj, field{key, compact(val)})
	}
	return obj, true
}

func (o object) get(key string) (json.RawMessage, bool) {
	for _, f := range o {
		if f.key == key {
			return f.val, true
		}
	}
	return nil, false
}

func (o object) set(key string, val json.RawMessage) object {
	for i, f := range o {
		if f.key == key {
			o[i].val = val
			return o
		}
	}
	return append(o, field{key, val})
}

func (o object) encode() []byte {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, f := range o {
		if i > 0 {
			b.WriteByte(',')
		}
		k, _ := json.Marshal(f.key)
		b.Write(k)
		b.WriteByte(':')
		b.Write(f.val)
	}
	b.WriteByte('}')
	return b.Bytes()
}

func encodeArray(items []json.RawMessage) []byte {
	var b bytes.Buffer
	b.WriteByte('[')
	for i, it := range items {
		if i > 0 {
			b.WriteByte(',')
		}
		b.Write(it)
	}
	b.WriteByte(']')
	return b.Bytes()
}

// compact drops the spacing a body file's JSON was written with, so a page
// reads the same whether its items came from the file or were copied.
func compact(raw json.RawMessage) json.RawMessage {
	var b bytes.Buffer
	if json.Compact(&b, raw) != nil {
		return raw
	}
	return b.Bytes()
}

func isArray(raw json.RawMessage) bool {
	trimmed := bytes.TrimLeft(raw, " \t\r\n")
	return len(trimmed) > 0 && trimmed[0] == '['
}

// pageable finds the list in a body: the body itself, the field items
// names, or the object's only array field. ok is false when there's none,
// and the body is then served whole.
func pageable(body []byte, items string) (list []json.RawMessage, obj object, key string, ok bool) {
	if isArray(body) {
		return decodeList(body)
	}
	obj, ok = decodeObject(body)
	if !ok {
		return nil, nil, "", false
	}
	if items == "" {
		for _, f := range obj {
			if !isArray(f.val) {
				continue
			}
			if key != "" {
				return nil, nil, "", false
			}
			key = f.key
		}
	} else {
		key = items
	}
	raw, found := obj.get(key)
	if !found || !isArray(raw) {
		return nil, nil, "", false
	}
	list, _, _, ok = decodeList(raw)
	return list, obj, key, ok
}

func decodeList(data []byte) ([]json.RawMessage, object, string, bool) {
	var list []json.RawMessage
	if json.Unmarshal(data, &list) != nil {
		return nil, nil, "", false
	}
	for i := range list {
		list[i] = compact(list[i])
	}
	return list, nil, "", true
}

// paginate answers one page of body, setting the page style's headers.
func paginate(p *model.Paginate, body []byte, idField string, req *http.Request, h http.Header) ([]byte, error) {
	list, obj, key, ok := pageable(body, p.Items)
	if !ok {
		return body, nil
	}
	list = fill(list, p.Total, idField)
	if p.Style == model.PagePage {
		page, err := numberedPage(p, list, req, h)
		if err != nil {
			return nil, err
		}
		if obj == nil {
			return encodeArray(page), nil
		}
		return obj.set(key, encodeArray(page)).encode(), nil
	}
	page, next, err := cursorPage(p, list, req)
	if err != nil {
		return nil, err
	}
	if obj == nil {
		return object{{"items", encodeArray(page)}, {nextCursorField, next}}.encode(), nil
	}
	return obj.set(key, encodeArray(page)).set(nextCursorField, next).encode(), nil
}

func cursorPage(p *model.Paginate, list []json.RawMessage, req *http.Request) ([]json.RawMessage, json.RawMessage, error) {
	from := 0
	if c := req.URL.Query().Get(p.Params.Cursor); c != "" {
		n, err := decodeCursor(c)
		if err != nil || n > len(list) {
			return nil, nil, &pageError{"bad_cursor", fmt.Sprintf("cursor %q isn't one this route gave out; start without one", c)}
		}
		from = n
	}
	to := min(from+p.Size, len(list))
	next := json.RawMessage("null")
	if to < len(list) {
		next, _ = json.Marshal(encodeCursor(to))
	}
	return list[from:to], next, nil
}

func encodeCursor(offset int) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(offset)))
}

func decodeCursor(c string) (int, error) {
	raw, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil {
		return 0, err
	}
	n, err := strconv.Atoi(string(raw))
	if err != nil || n < 0 {
		return 0, errors.New("not an offset")
	}
	return n, nil
}

func numberedPage(p *model.Paginate, list []json.RawMessage, req *http.Request, h http.Header) ([]json.RawMessage, error) {
	q := req.URL.Query()
	page, err := queryInt(q.Get(p.Params.Page), 1, 1, int(^uint(0)>>1))
	if err != nil {
		return nil, &pageError{"bad_page", p.Params.Page + " must be a whole number from 1"}
	}
	per, err := queryInt(q.Get(p.Params.PerPage), p.Size, 1, maxPerPage)
	if err != nil {
		return nil, &pageError{"bad_page", fmt.Sprintf("%s must be a whole number from 1 to %d", p.Params.PerPage, maxPerPage)}
	}
	last := max(1, (len(list)+per-1)/per)
	h.Set("X-Total-Count", strconv.Itoa(len(list)))
	link := func(n int, rel string) string {
		u := *req.URL
		v := u.Query()
		v.Set(p.Params.Page, strconv.Itoa(n))
		v.Set(p.Params.PerPage, strconv.Itoa(per))
		u.RawQuery = v.Encode()
		return "<" + u.RequestURI() + `>; rel="` + rel + `"`
	}
	links := []string{}
	if page < last {
		links = append(links, link(page+1, "next"))
	}
	links = append(links, link(last, "last"))
	h.Set("Link", strings.Join(links, ", "))
	from := min((page-1)*per, len(list))
	return list[from:min(from+per, len(list))], nil
}

func queryInt(text string, fallback, lo, hi int) (int, error) {
	if text == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(text)
	if err != nil || n < lo || n > hi {
		return 0, errors.New("out of range")
	}
	return n, nil
}

var trailingNumber = regexp.MustCompile(`^(.*?)([0-9]+)$`)

// fill repeats the sample items until there are total of them, giving each
// copy a new id so ids stay unique: numbers continue from the largest, ids
// like u_7 continue as u_8, u_9 (keeping zero padding), and other ids get a
// copy number, like abc-2.
func fill(list []json.RawMessage, total int, idField string) []json.RawMessage {
	if total <= len(list) || len(list) == 0 {
		return list
	}
	ids := newIDs(list, idField)
	out := slices.Grow(slices.Clone(list), total-len(list))
	for i := len(list); i < total; i++ {
		item := list[i%len(list)]
		if obj, ok := decodeObject(item); ok {
			if _, has := obj.get(idField); has {
				item = obj.set(idField, ids(i)).encode()
			}
		}
		out = append(out, item)
	}
	return out
}

// newIDs picks how copies are numbered from the sample's ids.
func newIDs(list []json.RawMessage, idField string) func(i int) json.RawMessage {
	n := len(list)
	var numbers []int64
	var texts []string
	for _, it := range list {
		obj, ok := decodeObject(it)
		if !ok {
			continue
		}
		raw, ok := obj.get(idField)
		if !ok {
			continue
		}
		var num json.Number
		var text string
		switch {
		case json.Unmarshal(raw, &text) == nil:
			texts = append(texts, text)
		case json.Unmarshal(raw, &num) == nil:
			if v, err := num.Int64(); err == nil {
				numbers = append(numbers, v)
			}
		}
	}
	if len(texts) == 0 {
		top := int64(0)
		if len(numbers) > 0 {
			top = slices.Max(numbers)
		}
		return func(i int) json.RawMessage {
			return json.RawMessage(strconv.FormatInt(top+int64(i-n+1), 10))
		}
	}
	if prefix, top, width, ok := numbered(texts); ok {
		return func(i int) json.RawMessage {
			id, _ := json.Marshal(fmt.Sprintf("%s%0*d", prefix, width, top+int64(i-n+1)))
			return id
		}
	}
	return func(i int) json.RawMessage {
		base := texts[i%len(texts)]
		id, _ := json.Marshal(fmt.Sprintf("%s-%d", base, i/n+1))
		return id
	}
}

// numbered reports whether every id is one prefix and a number, like u_1 and
// u_2, with the largest number and the widest padding.
func numbered(ids []string) (prefix string, top int64, width int, ok bool) {
	for i, id := range ids {
		m := trailingNumber.FindStringSubmatch(id)
		if m == nil || (i > 0 && m[1] != prefix) {
			return "", 0, 0, false
		}
		v, err := strconv.ParseInt(m[2], 10, 64)
		if err != nil {
			return "", 0, 0, false
		}
		prefix, top = m[1], max(top, v)
		if strings.HasPrefix(m[2], "0") {
			width = max(width, len(m[2]))
		}
	}
	return prefix, top, width, true
}

// pageParams are the query parameters a paginated route reads, which a
// CRUD list doesn't filter by.
func pageParams(p *model.Paginate) []string {
	if p == nil {
		return nil
	}
	return []string{p.Params.Cursor, p.Params.Page, p.Params.PerPage}
}

// page cuts body to the page asked for; on a bad request it answers 400 and
// returns false.
func (x *exchange) page(w http.ResponseWriter, body []byte, idField string, rec *Request) ([]byte, bool) {
	paged, err := paginate(x.rt.Paginate, body, idField, x.req, w.Header())
	if err == nil {
		return paged, true
	}
	rec.Status, rec.Problem = http.StatusBadRequest, ProblemBadPage
	msg := map[string]string{"error": "bad_page", "message": err.Error()}
	if pe, ok := errors.AsType[*pageError](err); ok {
		msg["error"] = pe.code
	}
	writeJSON(w, http.StatusBadRequest, msg)
	return nil, false
}

// pages reports whether this answer is paged: the route paginates and the
// state answers 2xx JSON.
func (x *exchange) pages(status int, h http.Header) bool {
	return x.rt.Paginate != nil && status >= 200 && status < 300 && strings.HasPrefix(h.Get("Content-Type"), "application/json")
}
