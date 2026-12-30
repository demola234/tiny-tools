package config

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing/fstest"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/demola234/tiny-tools/mock_machina/internal/model"
)

// Editing changes one key at a time (P10-1): only the lines of the key being
// set or removed change, and the rest of the file, comments included, stays
// byte for byte. A state written on one line is re-rendered as a whole, so
// only that state's lines change. Every edit is loaded through the overlay
// before it's written (P10-2), and refused when the file changed on disk
// since the caller read it (P10-3).

// ErrStale is returned when the file changed since the hash the caller holds.
var ErrStale = errors.New("changed on disk since you opened it; reopen it")

// EditError is returned when an edit would give its file problems. Nothing
// is written.
type EditError struct {
	File     string
	Problems Problems
}

func (e *EditError) Error() string {
	return fmt.Sprintf("the change would break %s:\n  %s", e.File, indentLines(e.Problems))
}

// FileHash is the hash an edit's ExpectHash compares with.
func FileHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// RouteFileHash reads the hash of the file a route lives in.
func RouteFileHash(dir string, r *model.Route) (string, error) {
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(r.Src.File)))
	if err != nil {
		return "", err
	}
	return FileHash(data), nil
}

// EditOptions apply to every edit.
type EditOptions struct {
	// ExpectHash is the file's hash when the caller read it; empty skips the
	// check.
	ExpectHash string
	// DryRun checks the edit without writing anything (P10-9).
	DryRun bool
}

// Edited says what an edit changed.
type Edited struct {
	File     string
	BodyFile string
	Hash     string
}

// StateEdit lists the fields to change; nil leaves a field as it is. A zero
// value removes the field: status 0, latency 0, fault "", an empty header map,
// an empty body.
type StateEdit struct {
	Status  *int
	Latency *time.Duration
	Jitter  *time.Duration
	Fault   *string
	Headers *map[string]string
	Body    *json.RawMessage
	// Speed is bytes a second; 0 removes it.
	Speed *int64
	// UploadSpeed's zero value removes it.
	UploadSpeed *model.UploadSpeed
}

// RouteEdit lists route fields to change; nil leaves a field as it is.
type RouteEdit struct {
	Summary *string
	Status  *string
	Owners  *model.Owners
	Active  *string
	// Paginate, RateLimit and Upload replace the route's block; a pointer to
	// nil removes it. Download "" removes it.
	Paginate  **model.Paginate
	RateLimit **model.RateLimit
	Download  *string
	Upload    **model.Upload
	// Serve is mock, proxy or auto; mock, the default, removes the key.
	Serve *string
}

type editTarget struct {
	dir   string
	full  string
	file  string
	data  []byte
	route *model.Route
	name  string
	perm  os.FileMode
	// before are the project's problems before the edit, so an edit is
	// refused only for problems it causes, in any file.
	before Problems
}

func openEdit(dir, routeID string, opts EditOptions) (*editTarget, error) {
	proj, probs, err := Load(dir)
	if err != nil {
		return nil, fmt.Errorf("can't read project folder %s: %w", dir, err)
	}
	r, err := FindRoute(proj, routeID)
	if err != nil {
		return nil, err
	}
	if own := problemsIn(probs, r.Src.File); len(own) > 0 {
		return nil, fmt.Errorf("%s has problems; fix them first:\n  %s", r.Src.File, indentLines(own))
	}
	full := filepath.Join(dir, filepath.FromSlash(r.Src.File))
	info, err := os.Stat(full)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return nil, err
	}
	if opts.ExpectHash != "" && opts.ExpectHash != FileHash(data) {
		return nil, fmt.Errorf("%s %w", r.Src.File, ErrStale)
	}
	return &editTarget{
		dir: dir, full: full, file: r.Src.File, data: data, route: r,
		name: strings.TrimPrefix(r.ID, r.Group+"."), perm: info.Mode().Perm(), before: probs,
	}, nil
}

// finish checks the edit through the overlay and writes it, with an optional
// body file beside it. An updated file that's nil is removed: it had only
// the deleted route. The edit is refused if it gives any file a problem it
// didn't have, such as a scenario naming a deleted route.
func (t *editTarget) finish(updated []byte, bodyFile string, bodyData []byte, opts EditOptions) (Edited, error) {
	overlay := fstest.MapFS{}
	var gone []string
	if updated == nil {
		gone = append(gone, t.file)
	} else {
		overlay[t.file] = &fstest.MapFile{Data: updated}
	}
	if bodyFile != "" {
		overlay[bodyFile] = &fstest.MapFile{Data: bodyData}
	}
	_, probs, err := LoadFS(overlayFS{FS: os.DirFS(t.dir), files: overlay, gone: gone})
	if err != nil {
		return Edited{}, err
	}
	if added := newProblems(t.before, probs); len(added) > 0 {
		return Edited{}, &EditError{File: added[0].File, Problems: added}
	}
	ed := Edited{File: t.file, BodyFile: bodyFile}
	if updated != nil {
		ed.Hash = FileHash(updated)
	}
	if opts.DryRun {
		return ed, nil
	}
	if bodyFile != "" {
		if err := WriteFileAtomic(filepath.Join(t.dir, filepath.FromSlash(bodyFile)), bodyData, t.perm); err != nil {
			return Edited{}, err
		}
	}
	switch {
	case updated == nil:
		return ed, os.Remove(t.full)
	case bytes.Equal(updated, t.data):
		return ed, nil
	}
	return ed, WriteFileAtomic(t.full, updated, t.perm)
}

// newProblems are the problems in after that before didn't have. Lines in the
// edited file move, so a problem counts as old by file and message.
func newProblems(before, after Problems) Problems {
	seen := map[string]int{}
	for _, p := range before {
		seen[p.File+"\x00"+p.Msg]++
	}
	var added Problems
	for _, p := range after {
		k := p.File + "\x00" + p.Msg
		if seen[k] > 0 {
			seen[k]--
			continue
		}
		added = append(added, p)
	}
	return added
}

// EditState changes fields of one state. Editing a state also clears
// generated: true, since a person has now looked at it.
func EditState(dir, routeID, state string, e StateEdit, opts EditOptions) (Edited, error) {
	t, err := openEdit(dir, routeID, opts)
	if err != nil {
		return Edited{}, err
	}
	st, ok := t.route.States.Get(state)
	if !ok {
		return Edited{}, fmt.Errorf("route %s has no state %q", routeID, state)
	}
	sets, bodyFile, bodyData, err := t.stateSets(st, e)
	if err != nil {
		return Edited{}, err
	}
	updated := t.data
	for _, s := range sets {
		if updated, err = setStateKey(updated, t.name, state, s.key, s.val); err != nil {
			return Edited{}, fmt.Errorf("route %s state %s %w", routeID, state, err)
		}
	}
	return t.finish(updated, bodyFile, bodyData, opts)
}

type keySet struct {
	key string
	val *yaml.Node // nil removes the key
}

func (t *editTarget) stateSets(st *model.State, e StateEdit) ([]keySet, string, []byte, error) {
	var sets []keySet
	for _, field := range []func(*model.State, StateEdit) (*keySet, error){statusSet, latencySet, faultSet, headersSet, speedSet, uploadSpeedSet} {
		set, err := field(st, e)
		if err != nil {
			return nil, "", nil, err
		}
		if set != nil {
			sets = append(sets, *set)
		}
	}
	var bodyFile string
	var bodyData []byte
	if e.Body != nil {
		set, file, data, err := t.bodySet(st, *e.Body)
		if err != nil {
			return nil, "", nil, err
		}
		if set != nil {
			sets = append(sets, *set)
		}
		bodyFile, bodyData = file, data
	}
	if st.Generated {
		sets = append(sets, keySet{"generated", nil})
	}
	return sets, bodyFile, bodyData, nil
}

func statusSet(_ *model.State, e StateEdit) (*keySet, error) {
	switch {
	case e.Status == nil:
		return nil, nil
	case *e.Status == 0:
		return &keySet{"status", nil}, nil
	case *e.Status < 100 || *e.Status > 599:
		return nil, fmt.Errorf("status %d isn't an HTTP status", *e.Status)
	}
	return &keySet{"status", scalar("!!int", strconv.Itoa(*e.Status))}, nil
}

func latencySet(st *model.State, e StateEdit) (*keySet, error) {
	if e.Latency == nil && e.Jitter == nil {
		return nil, nil
	}
	base, jitter := st.Latency, st.Jitter
	if e.Latency != nil {
		base = *e.Latency
	}
	if e.Jitter != nil {
		jitter = *e.Jitter
	}
	return &keySet{"latency", latencyNode(base, jitter)}, nil
}

func faultSet(st *model.State, e StateEdit) (*keySet, error) {
	if e.Fault == nil {
		return nil, nil
	}
	v, err := faultNode(st, *e.Fault)
	if err != nil {
		return nil, err
	}
	return &keySet{"fault", v}, nil
}

func headersSet(_ *model.State, e StateEdit) (*keySet, error) {
	if e.Headers == nil {
		return nil, nil
	}
	if len(*e.Headers) == 0 {
		return &keySet{"headers", nil}, nil
	}
	return &keySet{"headers", headersNode(*e.Headers)}, nil
}

// bodySet works out a new body (P10-5): into the body file when the state
// already uses one, into a new body file when it's over 4 KB, else inline.
func (t *editTarget) bodySet(st *model.State, raw json.RawMessage) (*keySet, string, []byte, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return &keySet{"body", nil}, "", nil, nil
	}
	node, err := newStateBody(NewState{Name: "body", Body: raw})
	if err != nil {
		return nil, "", nil, err
	}
	if st.Body.File != "" {
		// Body files are named relative to the route's own folder.
		return nil, path.Join(t.route.Dir, st.Body.File), indentJSON(raw), nil
	}
	if len(raw) > maxInlineBody {
		name := t.name + "." + stateName(t.route, st) + ".json"
		return &keySet{"body", scalar("!!str", name)}, path.Join(t.route.Dir, name), indentJSON(raw), nil
	}
	v, err := bodyNode(node)
	if err != nil {
		return nil, "", nil, err
	}
	return &keySet{"body", v}, "", nil, nil
}

func stateName(r *model.Route, st *model.State) string {
	for _, s := range r.States {
		if s.State == st {
			return s.Name
		}
	}
	return "state"
}

func latencyNode(base, jitter time.Duration) *yaml.Node {
	switch {
	case base == 0 && jitter == 0:
		return nil
	case jitter == 0:
		return scalar("!!str", base.String())
	}
	n := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Style: yaml.FlowStyle}
	n.Content = append(n.Content, scalar("!!str", "base"), scalar("!!str", base.String()),
		scalar("!!str", "jitter"), scalar("!!str", jitter.String()))
	return n
}

// faultNode sets a fault's type and keeps its rate and after.
func faultNode(st *model.State, typ string) (*yaml.Node, error) {
	if typ == "" {
		return nil, nil
	}
	if !slices.Contains([]string{string(model.FaultTimeout), string(model.FaultReset), string(model.FaultTruncated)}, typ) {
		return nil, fmt.Errorf("fault %q isn't one of timeout, reset, truncated", typ)
	}
	n := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Style: yaml.FlowStyle}
	n.Content = append(n.Content, scalar("!!str", "type"), scalar("!!str", typ))
	if f := st.Fault; f != nil {
		if f.Rate > 0 && f.Rate < 1 {
			n.Content = append(n.Content, scalar("!!str", "rate"), scalar("!!float", strconv.FormatFloat(f.Rate, 'f', -1, 64)))
		}
		if f.After > 0 {
			n.Content = append(n.Content, scalar("!!str", "after"), scalar("!!str", f.After.String()))
		}
	}
	return n, nil
}

// EditRoute changes a route's own fields.
func EditRoute(dir, routeID string, e RouteEdit, opts EditOptions) (Edited, error) {
	t, err := openEdit(dir, routeID, opts)
	if err != nil {
		return Edited{}, err
	}
	sets, err := detailSets(t.route, e)
	if err != nil {
		return Edited{}, err
	}
	sets = append(sets, behaviorSets(e)...)
	updated := t.data
	for _, s := range sets {
		if updated, err = setRouteKey(updated, t.name, s.key, s.val); err != nil {
			return Edited{}, fmt.Errorf("route %s %w", routeID, err)
		}
	}
	if e.Upload != nil {
		if updated, err = setRequestKey(updated, t.name, "upload", uploadNode(*e.Upload)); err != nil {
			return Edited{}, fmt.Errorf("route %s %w", routeID, err)
		}
	}
	return t.finish(updated, "", nil, opts)
}

// detailSets lists the summary, status, owners and active keys an edit
// changes.
func detailSets(r *model.Route, e RouteEdit) ([]keySet, error) {
	var sets []keySet
	if e.Summary != nil {
		if strings.ContainsAny(*e.Summary, "\r\n") {
			return nil, errors.New("summary must be one line of text")
		}
		sets = append(sets, keySet{"summary", optionalString(*e.Summary)})
	}
	if e.Status != nil {
		if *e.Status != "" && !model.Status(*e.Status).Valid() {
			return nil, fmt.Errorf("status %q isn't one of draft, agreed, implemented, deprecated", *e.Status)
		}
		sets = append(sets, keySet{"status", optionalString(*e.Status)})
	}
	if e.Owners != nil {
		sets = append(sets, keySet{"owners", ownersNode(*e.Owners)})
	}
	if e.Active != nil {
		if _, ok := r.States.Get(*e.Active); !ok {
			return nil, fmt.Errorf("route %s has no state %q", r.ID, *e.Active)
		}
		sets = append(sets, keySet{"active", scalar("!!str", *e.Active)})
	}
	return sets, nil
}

func optionalString(s string) *yaml.Node {
	if s == "" {
		return nil
	}
	return scalar("!!str", s)
}

func ownersNode(o model.Owners) *yaml.Node {
	if o.IsZero() {
		return nil
	}
	n := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Style: yaml.FlowStyle}
	for _, side := range []struct {
		key   string
		names []string
	}{{"backend", o.Backend}, {"frontend", o.Frontend}} {
		if len(side.names) == 0 {
			continue
		}
		seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Style: yaml.FlowStyle}
		for _, name := range side.names {
			seq.Content = append(seq.Content, scalar("!!str", name))
		}
		n.Content = append(n.Content, scalar("!!str", side.key), seq)
	}
	return n
}

// DeleteState removes a state. A route's last state can't go; when the state
// is the active one, active moves to newActive (P10-6).
func DeleteState(dir, routeID, state, newActive string, opts EditOptions) (Edited, error) {
	t, err := openEdit(dir, routeID, opts)
	if err != nil {
		return Edited{}, err
	}
	if _, ok := t.route.States.Get(state); !ok {
		return Edited{}, fmt.Errorf("route %s has no state %q", routeID, state)
	}
	if len(t.route.States) == 1 {
		return Edited{}, fmt.Errorf("%s is the only state of %s; a route needs one, so delete the route instead", state, routeID)
	}
	updated := t.data
	if t.route.Active == state && (t.route.Mode == "" || t.route.Mode == model.ModeActive) {
		if newActive == "" || newActive == state {
			return Edited{}, fmt.Errorf("%s is the active state of %s; say which state becomes active", state, routeID)
		}
		if _, ok := t.route.States.Get(newActive); !ok {
			return Edited{}, fmt.Errorf("route %s has no state %q", routeID, newActive)
		}
		if updated, err = setRouteKey(updated, t.name, "active", scalar("!!str", newActive)); err != nil {
			return Edited{}, fmt.Errorf("route %s %w", routeID, err)
		}
	}
	states, err := stateMapping(updated, t.name)
	if err != nil {
		return Edited{}, fmt.Errorf("route %s %w", routeID, err)
	}
	if updated, err = removeKey(updated, states, state); err != nil {
		return Edited{}, err
	}
	return t.finish(updated, "", nil, opts)
}

// DeleteRoute removes a route from its file.
func DeleteRoute(dir, routeID string, opts EditOptions) (Edited, error) {
	t, err := openEdit(dir, routeID, opts)
	if err != nil {
		return Edited{}, err
	}
	top, err := topMapping(t.data)
	if err != nil {
		return Edited{}, err
	}
	updated, err := removeKey(t.data, top, t.name)
	if err != nil {
		return Edited{}, err
	}
	// A file left with no routes, only comments, goes.
	if rest, err := topMapping(updated); err != nil || len(rest.Content) == 0 {
		updated = nil
	}
	return t.finish(updated, "", nil, opts)
}

// The splicing below works on the file's bytes, re-parsed after every change.

func topMapping(data []byte) (*yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New("isn't a mapping of routes")
	}
	return doc.Content[0], nil
}

func valueOf(m *yaml.Node, key string) (*yaml.Node, *yaml.Node) {
	for k, v := range pairs(m) {
		if k.Value == key {
			return k, v
		}
	}
	return nil, nil
}

func routeValue(data []byte, routeName string) (*yaml.Node, error) {
	top, err := topMapping(data)
	if err != nil {
		return nil, err
	}
	_, route := valueOf(top, routeName)
	switch {
	case route == nil:
		return nil, errors.New("isn't in the file")
	case route.Style&yaml.FlowStyle != 0 || route.Kind != yaml.MappingNode:
		return nil, fmt.Errorf("%w; split it over several lines to edit it here", errOneLineRoute)
	}
	return route, nil
}

func stateMapping(data []byte, routeName string) (*yaml.Node, error) {
	route, err := routeValue(data, routeName)
	if err != nil {
		return nil, err
	}
	_, states := valueOf(route, "states")
	if states == nil || states.Kind != yaml.MappingNode {
		return nil, errors.New("has no states")
	}
	if states.Style&yaml.FlowStyle != 0 {
		return nil, errOneLineStates
	}
	return states, nil
}

func setRouteKey(data []byte, routeName, key string, val *yaml.Node) ([]byte, error) {
	route, err := routeValue(data, routeName)
	if err != nil {
		return nil, err
	}
	return setKey(data, route, key, val, "states")
}

// setStateKey sets one key of a state. A state written on one line (like
// ok: { status: 200 }) is re-rendered whole, as a block.
func setStateKey(data []byte, routeName, state, key string, val *yaml.Node) ([]byte, error) {
	states, err := stateMapping(data, routeName)
	if err != nil {
		return nil, err
	}
	k, v := valueOf(states, state)
	if k == nil {
		return nil, errors.New("isn't in the file")
	}
	if v.Kind == yaml.MappingNode && v.Style&yaml.FlowStyle == 0 && len(v.Content) > 0 {
		return setKey(data, v, key, val, "")
	}
	return rewriteState(data, k, v, state, key, val)
}

// rewriteState writes a state that was on one line, or empty, out whole, as
// a block, with key set to val (or removed when val is nil).
func rewriteState(data []byte, k, v *yaml.Node, state, key string, val *yaml.Node) ([]byte, error) {
	m := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	if v.Kind == yaml.MappingNode {
		m.Content = slices.Clone(v.Content)
	}
	i := slices.IndexFunc(m.Content, func(n *yaml.Node) bool { return n.Value == key })
	switch {
	case i >= 0 && i%2 == 0 && val == nil:
		m.Content = slices.Delete(m.Content, i, i+2)
	case i >= 0 && i%2 == 0:
		m.Content[i+1] = val
	case val != nil:
		m.Content = append(m.Content, scalar("!!str", key), val)
	}
	if len(m.Content) == 0 {
		m.Style = yaml.FlowStyle
	}
	return replaceBlock(data, k, &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{scalar("!!str", state), m}})
}

// setKey replaces, inserts or removes key in the block mapping m. A new key
// goes before the key named before, if m has it, else after m's last key.
func setKey(data []byte, m *yaml.Node, key string, val *yaml.Node, before string) ([]byte, error) {
	k, _ := valueOf(m, key)
	if k != nil {
		if val == nil {
			return removeKey(data, m, key)
		}
		return replaceBlock(data, k, &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{scalar("!!str", key), val}})
	}
	if val == nil {
		return data, nil
	}
	first := m.Content[0]
	doc := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{scalar("!!str", key), val}}
	text, err := encode(doc, childIndent(m))
	if err != nil {
		return nil, err
	}
	eol := eolOf(data)
	block := []byte(padLines(text, first.Column-1, eol))
	if b, _ := valueOf(m, before); b != nil {
		at := lineOffset(data, b.Line)
		return slices.Concat(data[:at], block, data[at:]), nil
	}
	last := m.Content[len(m.Content)-2]
	at := blockEnd(data, last.Line, last.Column-1)
	var lead []byte
	if at == len(data) && at > 0 && data[at-1] != '\n' {
		lead = []byte(eol)
	}
	return slices.Concat(data[:at], lead, block, data[at:]), nil
}

// replaceBlock writes doc (one key and its value) over the lines of key k.
func replaceBlock(data []byte, k, doc *yaml.Node) ([]byte, error) {
	text, err := encode(doc, defaultIndent)
	if err != nil {
		return nil, err
	}
	start := lineOffset(data, k.Line)
	end := blockEnd(data, k.Line, k.Column-1)
	return slices.Concat(data[:start], []byte(padLines(text, k.Column-1, eolOf(data))), data[end:]), nil
}

func removeKey(data []byte, m *yaml.Node, key string) ([]byte, error) {
	k, _ := valueOf(m, key)
	if k == nil {
		return nil, fmt.Errorf("%q isn't in the file", key)
	}
	start := commentsAbove(data, lineOffset(data, k.Line), k.Column-1)
	end := blockEnd(data, k.Line, k.Column-1)
	return slices.Concat(data[:start], data[end:]), nil
}

// commentsAbove moves start up over the comment lines directly above a key at
// the same indent: they describe the key, so they go with it. A comment block
// that starts the file describes the file, and stays.
func commentsAbove(data []byte, start, indent int) int {
	orig := start
	for start > 0 {
		prev := bytes.LastIndexByte(data[:start-1], '\n') + 1
		line := data[prev:start]
		trimmed := bytes.TrimLeft(line, " ")
		if len(line)-len(trimmed) != indent || !bytes.HasPrefix(trimmed, []byte("#")) {
			return start
		}
		start = prev
	}
	return orig
}

// childIndent is how far m's nested blocks are indented, so new keys match.
func childIndent(m *yaml.Node) int {
	for k, v := range pairs(m) {
		if v.Kind == yaml.MappingNode && v.Style&yaml.FlowStyle == 0 && len(v.Content) > 0 {
			return v.Content[0].Column - k.Column
		}
	}
	return defaultIndent
}
