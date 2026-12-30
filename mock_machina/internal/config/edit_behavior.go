package config

import (
	"errors"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/demola234/tiny-tools/mock_machina/internal/model"
)

// Editing the Phase 10b behaviors, a key at a time like any other edit. The
// values aren't checked here: the whole-project load before writing
// refuses anything the loader would.

// ParseSize reads sizes like 5MB, 200KB or 1.5MiB, as the loader does.
func ParseSize(text string) (int64, bool) {
	n, ok := parseSize(text)
	return n, ok && n > 0
}

// ParseSpeed reads rates like 200KB/s.
func ParseSpeed(text string) (int64, bool) {
	size, ok := strings.CutSuffix(strings.TrimSpace(text), "/s")
	if !ok {
		return 0, false
	}
	return ParseSize(size)
}

// FormatSize writes a byte count the way people do: 5MB, 200KB or 1234B.
func FormatSize(n int64) string {
	switch {
	case n >= 1_000_000 && n%1_000_000 == 0:
		return strconv.FormatInt(n/1_000_000, 10) + "MB"
	case n >= 1000 && n%1000 == 0:
		return strconv.FormatInt(n/1000, 10) + "KB"
	}
	return strconv.FormatInt(n, 10) + "B"
}

// FormatSpeed writes a rate like 200KB/s.
func FormatSpeed(n int64) string { return FormatSize(n) + "/s" }

func flowMap(pairs ...*yaml.Node) *yaml.Node {
	return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Style: yaml.FlowStyle, Content: pairs}
}

func intScalar(n int) *yaml.Node { return scalar("!!int", strconv.Itoa(n)) }

func paginateNode(p *model.Paginate) *yaml.Node {
	if p == nil {
		return nil
	}
	n := flowMap(str("style"), str(string(p.Style)), str("size"), intScalar(p.Size))
	if p.Total > 0 {
		n.Content = append(n.Content, str("total"), intScalar(p.Total))
	}
	if p.Items != "" {
		n.Content = append(n.Content, str("items"), str(p.Items))
	}
	if params := p.Params; params != (model.PageParams{}) && params != model.DefaultPageParams() {
		def := model.DefaultPageParams()
		m := flowMap()
		for _, kv := range [][3]string{{"cursor", params.Cursor, def.Cursor}, {"page", params.Page, def.Page}, {"perPage", params.PerPage, def.PerPage}} {
			if kv[1] != "" && kv[1] != kv[2] {
				m.Content = append(m.Content, str(kv[0]), str(kv[1]))
			}
		}
		n.Content = append(n.Content, str("params"), m)
	}
	return n
}

func rateLimitNode(rl *model.RateLimit) *yaml.Node {
	if rl == nil {
		return nil
	}
	n := flowMap(str("limit"), intScalar(rl.Limit))
	if rl.Per > 0 {
		n.Content = append(n.Content, str("per"), str(shortDuration(rl.Per.String())))
	}
	if rl.By != "" && rl.By != model.RateByClient {
		n.Content = append(n.Content, str("by"), str(string(rl.By)))
	}
	if rl.State != "" {
		n.Content = append(n.Content, str("state"), str(rl.State))
	}
	return n
}

// shortDuration drops the zero units Go writes: 1m0s becomes 1m.
func shortDuration(s string) string {
	for _, zero := range []string{"0s", "0m"} {
		if t, ok := strings.CutSuffix(s, zero); ok && t != "" && !strings.HasSuffix(t, ".") {
			s = t
		}
	}
	return s
}

func uploadNode(u *model.Upload) *yaml.Node {
	if u == nil {
		return nil
	}
	n := flowMap()
	if u.Max > 0 {
		n.Content = append(n.Content, str("max"), str(FormatSize(u.Max)))
	}
	if len(u.Types) > 0 {
		seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Style: yaml.FlowStyle}
		for _, t := range u.Types {
			seq.Content = append(seq.Content, str(t))
		}
		n.Content = append(n.Content, str("types"), seq)
	}
	if u.Field != "" {
		n.Content = append(n.Content, str("field"), str(u.Field))
	}
	return n
}

func speedSet(_ *model.State, e StateEdit) (*keySet, error) {
	if e.Speed == nil {
		return nil, nil
	}
	if *e.Speed == 0 {
		return &keySet{"speed", nil}, nil
	}
	return &keySet{"speed", str(FormatSpeed(*e.Speed))}, nil
}

func uploadSpeedSet(_ *model.State, e StateEdit) (*keySet, error) {
	switch {
	case e.UploadSpeed == nil:
		return nil, nil
	case e.UploadSpeed.Stall:
		return &keySet{"uploadSpeed", str("stall")}, nil
	case e.UploadSpeed.Rate > 0:
		return &keySet{"uploadSpeed", str(FormatSpeed(e.UploadSpeed.Rate))}, nil
	}
	return &keySet{"uploadSpeed", nil}, nil
}

// behaviorSets lists the route-level behavior keys an edit changes.
func behaviorSets(e RouteEdit) []keySet {
	var sets []keySet
	if e.Paginate != nil {
		sets = append(sets, keySet{"paginate", paginateNode(*e.Paginate)})
	}
	if e.RateLimit != nil {
		sets = append(sets, keySet{"rateLimit", rateLimitNode(*e.RateLimit)})
	}
	if e.Download != nil {
		sets = append(sets, keySet{"download", optionalString(*e.Download)})
	}
	if e.Serve != nil {
		v := *e.Serve
		if v == string(model.ServeMock) {
			v = ""
		}
		sets = append(sets, keySet{"serve", optionalString(v)})
	}
	return sets
}

// setRequestKey sets one key inside a route's request, adding request when
// it's missing and removing it when its last key goes.
func setRequestKey(data []byte, routeName, key string, val *yaml.Node) ([]byte, error) {
	route, err := routeValue(data, routeName)
	if err != nil {
		return nil, err
	}
	_, req := valueOf(route, "request")
	switch {
	case req == nil && val == nil:
		return data, nil
	case req == nil:
		return setRouteKey(data, routeName, "request", &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{str(key), val}})
	case req.Kind != yaml.MappingNode:
		return nil, errors.New("request must be a mapping to add " + key)
	}
	others := withoutKey(req, key)
	switch {
	case val == nil && len(others) == 0:
		return setRouteKey(data, routeName, "request", nil)
	case req.Style == yaml.FlowStyle || len(req.Content) == 0:
		whole := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: others}
		if val != nil {
			whole.Content = append(whole.Content, str(key), val)
		}
		return setRouteKey(data, routeName, "request", whole)
	}
	return setKey(data, req, key, val, "")
}

// withoutKey is a mapping's keys and values, less key.
func withoutKey(m *yaml.Node, key string) []*yaml.Node {
	var out []*yaml.Node
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value != key {
			out = append(out, m.Content[i], m.Content[i+1])
		}
	}
	return out
}
