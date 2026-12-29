package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"sync"

	"github.com/demola234/tiny-tools/mock_machina/internal/model"
	"github.com/demola234/tiny-tools/mock_machina/internal/seed"
)

const crudParam = "crud_id"

type item struct {
	keys   []string
	values map[string]json.RawMessage
}

type collection struct {
	mu    sync.Mutex
	data  []byte
	items []*item
}

func newCollection(data []byte, idField string) *collection {
	c := &collection{data: data}
	var raw []json.RawMessage
	_ = json.Unmarshal(data, &raw)
	for _, r := range raw {
		if it, err := decodeItem(r); err == nil && it.values[idField] != nil {
			c.items = append(c.items, it)
		}
	}
	return c
}

func (m *Memory) collection(name string, data []byte, idField string) *collection {
	m.mu.Lock()
	defer m.mu.Unlock()
	if c, ok := m.collections[name]; ok && bytes.Equal(c.data, data) {
		return c
	}
	c := newCollection(data, idField)
	m.collections[name] = c
	return c
}

var errNotObject = errors.New("the body must be a JSON object")

// ErrNotObject and ErrConflict are what AddItem refuses with: a body that
// isn't one JSON object, and an id the collection already has.
var (
	ErrNotObject = errNotObject
	ErrConflict  = errors.New("conflict")
	// ErrCollectionFull is returned once a collection holds as many items
	// as Memory.SetItemLimit allows.
	ErrCollectionFull = errors.New("the collection is full")
)

func decodeItem(data []byte) (*item, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, errNotObject
	}
	it := &item{values: map[string]json.RawMessage{}}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, errNotObject
		}
		key, _ := tok.(string)
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, errNotObject
		}
		it.set(key, v)
	}
	return it, nil
}

func (it *item) set(key string, v json.RawMessage) {
	if _, ok := it.values[key]; !ok {
		it.keys = append(it.keys, key)
	}
	it.values[key] = v
}

func (it *item) encode(b *bytes.Buffer) {
	b.WriteByte('{')
	for i, k := range it.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		key, _ := json.Marshal(k)
		b.Write(key)
		b.WriteByte(':')
		b.Write(it.values[k])
	}
	b.WriteByte('}')
}

func rawText(v json.RawMessage) string {
	var s string
	if json.Unmarshal(v, &s) == nil {
		return s
	}
	return string(v)
}

func (c *collection) find(idField, id string) int {
	return slices.IndexFunc(c.items, func(it *item) bool { return rawText(it.values[idField]) == id })
}

type crudResult struct {
	status   int
	body     []byte
	location string
	// list is true for the collection's list, which pagination applies to.
	list bool
}

func (x *exchange) crud(st *model.State) bool {
	return x.rt.CRUD != nil && st.Status == 0 && st.Body.Data == nil && st.Fault == nil && len(st.Headers) == 0
}

func (x *exchange) serveCRUD() crudResult {
	cfg := x.rt.CRUD
	c := x.opts.Memory.collection(cfg.Collection, cfg.Data, cfg.IDField)
	c.mu.Lock()
	defer c.mu.Unlock()
	id := x.req.PathValue(crudParam)
	if id == "" {
		if x.req.Method == http.MethodPost {
			return x.create(c)
		}
		return list(c, x.req, pageParams(x.rt.Paginate))
	}
	i := c.find(cfg.IDField, id)
	if i < 0 {
		return problem(http.StatusNotFound, map[string]string{"error": "not_found", "id": id})
	}
	switch x.req.Method {
	case http.MethodDelete:
		c.items = slices.Delete(c.items, i, i+1)
		return crudResult{status: http.StatusNoContent}
	case http.MethodPut, http.MethodPatch:
		return x.update(c, i)
	default:
		return itemResult(http.StatusOK, c.items[i])
	}
}

func list(c *collection, req *http.Request, skip []string) crudResult {
	var b bytes.Buffer
	b.WriteByte('[')
	n := 0
	for _, it := range c.items {
		if !matchesQuery(it, req, skip) {
			continue
		}
		if n > 0 {
			b.WriteByte(',')
		}
		it.encode(&b)
		n++
	}
	b.WriteByte(']')
	return crudResult{status: http.StatusOK, body: b.Bytes(), list: true}
}

func matchesQuery(it *item, req *http.Request, skip []string) bool {
	for key, values := range req.URL.Query() {
		if key == stateQuery || slices.Contains(skip, key) {
			continue
		}
		v, ok := it.values[key]
		if !ok || rawText(v) != values[0] {
			return false
		}
	}
	return true
}

func (x *exchange) readItem() (*item, *crudResult) {
	it, err := decodeItem(x.body())
	if err != nil {
		r := problem(http.StatusBadRequest, map[string]string{"error": "invalid_body", "message": err.Error()})
		return nil, &r
	}
	return it, nil
}

// insert adds an item, filling in its id with newID when it has none. The
// caller holds c.mu. A duplicate id is refused with an itemConflictError.
func (c *collection) insert(idField string, it *item, newID func() string, limit int) error {
	if limit > 0 && len(c.items) >= limit {
		return fmt.Errorf("%w: it holds %d items; delete some or reset", ErrCollectionFull, len(c.items))
	}
	if v, ok := it.values[idField]; ok {
		if c.find(idField, rawText(v)) >= 0 {
			return itemConflictError{id: rawText(v)}
		}
	} else {
		id, _ := json.Marshal(newID())
		it.keys = append([]string{idField}, it.keys...)
		it.values[idField] = id
	}
	c.items = append(c.items, it)
	return nil
}

type itemConflictError struct{ id string }

func (e itemConflictError) Error() string {
	return fmt.Sprintf("an item with id %q already exists", e.id)
}

func (itemConflictError) Is(target error) bool { return target == ErrConflict }

func (x *exchange) create(c *collection) crudResult {
	it, bad := x.readItem()
	if bad != nil {
		return *bad
	}
	idField := x.rt.CRUD.IDField
	newID := func() string { return seed.UUID(x.opts.Seed.Stream(x.rt.ID, "crud", strconv.Itoa(x.call))) }
	var conflict itemConflictError
	switch err := c.insert(idField, it, newID, x.opts.Memory.itemLimit()); {
	case errors.As(err, &conflict):
		return problem(http.StatusConflict, map[string]string{"error": "conflict", "id": conflict.id})
	case errors.Is(err, ErrCollectionFull):
		return problem(http.StatusInsufficientStorage, map[string]string{"error": "collection_full", "message": err.Error()})
	}
	r := itemResult(http.StatusCreated, it)
	r.location = x.rt.Path + "/" + rawText(it.values[idField])
	return r
}

func (x *exchange) update(c *collection, i int) crudResult {
	body, bad := x.readItem()
	if bad != nil {
		return *bad
	}
	return itemResult(http.StatusOK, c.replace(x.rt.CRUD.IDField, i, body, x.req.Method == http.MethodPatch))
}

// replace puts body in place of item i: whole, as PUT does, or merged into
// it, as PATCH does. The id stays the item's own. The caller holds c.mu.
func (c *collection) replace(idField string, i int, body *item, patch bool) *item {
	current := c.items[i]
	next := body
	if patch {
		next = &item{keys: slices.Clone(current.keys), values: maps.Clone(current.values)}
		for _, k := range body.keys {
			if k != idField {
				next.set(k, body.values[k])
			}
		}
	}
	if _, ok := next.values[idField]; !ok {
		next.keys = append([]string{idField}, next.keys...)
	}
	next.values[idField] = current.values[idField]
	c.items[i] = next
	return next
}

func itemResult(status int, it *item) crudResult {
	var b bytes.Buffer
	it.encode(&b)
	return crudResult{status: status, body: b.Bytes()}
}

func problem(status int, v map[string]string) crudResult {
	var b bytes.Buffer
	_ = json.NewEncoder(&b).Encode(v)
	return crudResult{status: status, body: b.Bytes()}
}

func (m *Memory) Items(cfg *model.CRUD) []json.RawMessage {
	c := m.collection(cfg.Collection, cfg.Data, cfg.IDField)
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]json.RawMessage, len(c.items))
	for i, it := range c.items {
		var b bytes.Buffer
		it.encode(&b)
		out[i] = b.Bytes()
	}
	return out
}

// AddItem adds one item to a collection, as POST on its CRUD route does:
// a missing id is filled in, and a duplicate id is refused. It changes
// memory only, never the seed file.
func (m *Memory) AddItem(cfg *model.CRUD, body []byte) (json.RawMessage, error) {
	it, err := decodeItem(body)
	if err != nil {
		return nil, err
	}
	c := m.collection(cfg.Collection, cfg.Data, cfg.IDField)
	c.mu.Lock()
	defer c.mu.Unlock()
	random := seed.New(seed.Pick()).Stream(cfg.Collection, "dashboard")
	if err := c.insert(cfg.IDField, it, func() string { return seed.UUID(random) }, m.itemLimit()); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	it.encode(&b)
	return b.Bytes(), nil
}

// ErrUnknownItem is returned by UpdateItem for an id the collection doesn't
// have.
var ErrUnknownItem = errors.New("no item with that id")

// UpdateItem replaces an item, as PUT on its CRUD route does: the id stays
// the item's own. It changes memory only, never the seed file.
func (m *Memory) UpdateItem(cfg *model.CRUD, id string, body []byte) (json.RawMessage, error) {
	it, err := decodeItem(body)
	if err != nil {
		return nil, err
	}
	c := m.collection(cfg.Collection, cfg.Data, cfg.IDField)
	c.mu.Lock()
	defer c.mu.Unlock()
	i := c.find(cfg.IDField, id)
	if i < 0 {
		return nil, ErrUnknownItem
	}
	var b bytes.Buffer
	c.replace(cfg.IDField, i, it, false).encode(&b)
	return b.Bytes(), nil
}

func (m *Memory) DeleteItem(cfg *model.CRUD, id string) bool {
	c := m.collection(cfg.Collection, cfg.Data, cfg.IDField)
	c.mu.Lock()
	defer c.mu.Unlock()
	i := c.find(cfg.IDField, id)
	if i < 0 {
		return false
	}
	c.items = slices.Delete(c.items, i, i+1)
	return true
}

// writeCRUD answers from the collection, a page at a time when the route
// paginates its list.
func (x *exchange) writeCRUD(w http.ResponseWriter, rec *Request) {
	r := x.serveCRUD()
	rec.Status = r.status
	h := w.Header()
	if r.body != nil {
		h.Set("Content-Type", "application/json")
	}
	if r.location != "" {
		h.Set("Location", r.location)
	}
	if r.list && x.rt.Paginate != nil {
		var ok bool
		if r.body, ok = x.page(w, r.body, x.rt.CRUD.IDField, rec); !ok {
			return
		}
	}
	w.WriteHeader(r.status)
	_, _ = w.Write(r.body)
}
