package agent

import (
	"sort"
	"strings"
	"sync"
)

// Registry adalah daftar engine eksekusi yang tersedia untuk Task Coordinator.
type Registry struct {
	mu      sync.RWMutex
	engines map[string]ExecutionEngine
}

// NewRegistry membuat Registry kosong.
func NewRegistry() *Registry {
	return &Registry{engines: map[string]ExecutionEngine{}}
}

// Register mendaftarkan engine berdasarkan ID()-nya (menimpa entri lama).
func (r *Registry) Register(engine ExecutionEngine) {
	if engine == nil {
		return
	}
	id := strings.ToLower(strings.TrimSpace(engine.ID()))
	if id == "" {
		return
	}
	r.mu.Lock()
	r.engines[id] = engine
	r.mu.Unlock()
}

// Get mengembalikan engine terdaftar berdasarkan id (case-insensitive).
func (r *Registry) Get(id string) (ExecutionEngine, bool) {
	key := strings.ToLower(strings.TrimSpace(id))
	r.mu.RLock()
	e, ok := r.engines[key]
	r.mu.RUnlock()
	return e, ok
}

// List mengembalikan capabilities seluruh engine terdaftar, terurut engineId.
func (r *Registry) List() []Capabilities {
	r.mu.RLock()
	caps := make([]Capabilities, 0, len(r.engines))
	for _, e := range r.engines {
		c := e.Capabilities()
		if c.EngineID == "" {
			c.EngineID = e.ID()
		}
		caps = append(caps, c)
	}
	r.mu.RUnlock()
	sort.Slice(caps, func(i, j int) bool { return caps[i].EngineID < caps[j].EngineID })
	return caps
}
