package model

import (
	"regexp"
	"slices"
)

type Route struct {
	ID        string
	Method    Method
	Path      string
	Operation string
	Summary   string
	Status    Status
	Owners    Owners
	Group     string
	Examples  map[string]string
	Active    string
	Mode      Mode
	Rules     []Rule
	Serve     Serve
	CRUD      *CRUD
	Paginate  *Paginate
	RateLimit *RateLimit
	// Download is the filename template for Content-Disposition; "" sends none.
	Download   string
	Request    *Request
	Responses  []Response
	Generated  bool
	States     States
	Extensions []Extension
	Dir        string
	Src        Source
}

var pathParam = regexp.MustCompile(`\{[^/}]*\}`)

func (r *Route) Key() string {
	return string(r.Method) + " " + pathParam.ReplaceAllString(r.Path, "{}")
}

type Method string

const (
	MethodGet     Method = "GET"
	MethodPost    Method = "POST"
	MethodPut     Method = "PUT"
	MethodPatch   Method = "PATCH"
	MethodDelete  Method = "DELETE"
	MethodHead    Method = "HEAD"
	MethodOptions Method = "OPTIONS"
	MethodCRUD    Method = "CRUD"
	MethodWS      Method = "WS"
	MethodSSE     Method = "SSE"
	MethodGraphQL Method = "GRAPHQL"
	MethodGRPC    Method = "GRPC"
)

var methods = []Method{
	MethodGet, MethodPost, MethodPut, MethodPatch,
	MethodDelete, MethodHead, MethodOptions,
}

func Methods() []Method { return slices.Clone(methods) }

func (m Method) Valid() bool { return slices.Contains(methods, m) }

func (m Method) Stream() bool { return m == MethodWS || m == MethodSSE }

type Serve string

const (
	ServeMock  Serve = "mock"
	ServeProxy Serve = "proxy"
	// ServeAuto sends a route to the real backend once its contract status
	// is implemented, and mocks it before that.
	ServeAuto Serve = "auto"
)

// ServeModes lists the values serve can take.
func ServeModes() []Serve { return []Serve{ServeMock, ServeProxy, ServeAuto} }

// FromBackend reports whether the route goes to the real backend under mode:
// override when it's set, or the route's own serve.
func (r *Route) FromBackend(override Serve) bool {
	mode := r.Serve
	if override != "" {
		mode = override
	}
	switch mode {
	case ServeProxy:
		return true
	case ServeAuto:
		return r.Status.Effective() == StatusImplemented
	case ServeMock:
	}
	return false
}

type CRUD struct {
	Collection string
	IDField    string
	Data       []byte
}

const ControlPrefix = "/__mockmachina/"
