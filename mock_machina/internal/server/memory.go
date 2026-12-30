package server

import (
	"maps"
	"sync"

	"github.com/demola234/tiny-tools/mock_machina/internal/model"
)

type Memory struct {
	mu          sync.Mutex
	calls       map[string]int
	vars        map[string]any
	collections map[string]*collection
	pins        map[string]string
	served      map[servedState]struct{}
	windows     map[rateKey]*window
	serves      map[string]model.Serve
	network     model.Network
	ticks       map[string]int
	sessions    sessionTable
	recorder    recorder
	applied     string
	maxItems    int
}

// SetItemLimit caps how many items each CRUD collection holds; 0 means no
// cap. Creating one more is refused with ErrCollectionFull.
func (m *Memory) SetItemLimit(n int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.maxItems = n
}

func (m *Memory) itemLimit() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.maxItems
}

type servedState struct {
	route, state string
}

func NewMemory() *Memory {
	return &Memory{
		calls: map[string]int{}, vars: map[string]any{}, collections: map[string]*collection{},
		pins: map[string]string{}, served: map[servedState]struct{}{}, windows: map[rateKey]*window{}, serves: map[string]model.Serve{}, ticks: map[string]int{},
	}
}

func (m *Memory) call(route string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls[route]++
	return m.calls[route]
}

// Calls reports how many requests have reached a route since start or the
// last reset. Counts survive hot reloads.
func (m *Memory) Calls(route string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.calls[route]
}

func (m *Memory) variables() map[string]any {
	m.mu.Lock()
	defer m.mu.Unlock()
	return maps.Clone(m.vars)
}

func (m *Memory) assign(name string, value any) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if value == nil {
		delete(m.vars, name)
		return
	}
	m.vars[name] = value
}

func (m *Memory) Pin(route, state string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pins[route] = state
}

func (m *Memory) Unpin(route string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.pins, route)
}

// Pins returns a copy of every pin, by route id.
func (m *Memory) Pins() map[string]string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return maps.Clone(m.pins)
}

func (m *Memory) Pinned(route string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	state, ok := m.pins[route]
	return state, ok
}

func (m *Memory) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	clear(m.calls)
	clear(m.vars)
	clear(m.collections)
	clear(m.pins)
	clear(m.served)
	clear(m.windows)
	clear(m.serves)
	m.network = ""
	m.resetRecorder()
	m.applied = ""
}

func (m *Memory) serve(route, state string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.served[servedState{route, state}] = struct{}{}
}

func (m *Memory) Served(route, state string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.served[servedState{route, state}]
	return ok
}

func (m *Memory) Apply(name string, states []model.ScenarioState) {
	m.ApplyScenario(&model.Scenario{Name: name, States: states})
}

// ApplyScenario pins each of the scenario's routes and sets its network, or
// normal when it names none.
func (m *Memory) ApplyScenario(s *model.Scenario) {
	m.mu.Lock()
	defer m.mu.Unlock()
	clear(m.pins)
	for _, st := range s.States {
		m.pins[st.Route] = st.State
	}
	m.applied, m.network = s.Name, s.Network
}

// SetNetwork sets the profile every request gets unless it asks for one;
// normal, or "", puts the network back.
func (m *Memory) SetNetwork(n model.Network) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if n == model.NetworkNormal {
		n = ""
	}
	m.network = n
}

// Network is the profile requests get, normal when none is set.
func (m *Memory) Network() model.Network {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.network == "" {
		return model.NetworkNormal
	}
	return m.network
}

func (m *Memory) Applied() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.applied
}

// SetServe makes the running mock serve a route from mode until it's cleared,
// reset or restarted; the route's file doesn't change.
func (m *Memory) SetServe(route string, mode model.Serve) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.serves[route] = mode
}

// ClearServe puts a route back to its file's serve.
func (m *Memory) ClearServe(route string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.serves, route)
}

// ServeOverride is the mode set for a route at runtime, "" when none.
func (m *Memory) ServeOverride(route string) model.Serve {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.serves[route]
}

// tick counts calls under key, for seeding, without touching call counts.
func (m *Memory) tick(key string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ticks[key]++
	return m.ticks[key]
}
