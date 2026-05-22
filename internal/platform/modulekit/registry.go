package modulekit

import (
	"errors"
	"fmt"
	"sort"
	"sync"
)

var ErrDuplicateModule = errors.New("modulekit: duplicate module")

type Registry struct {
	mu      sync.RWMutex
	modules map[string]Module
}

func NewRegistry() *Registry {
	return &Registry{modules: map[string]Module{}}
}

func (r *Registry) Register(m Module) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.modules[m.Name()]; ok {
		return fmt.Errorf("%w: %s", ErrDuplicateModule, m.Name())
	}
	r.modules[m.Name()] = m
	return nil
}

func (r *Registry) Get(name string) (Module, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	m, ok := r.modules[name]
	return m, ok
}

// All returns modules sorted by name (deterministic for logs/tests).
func (r *Registry) All() []Module {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.modules))
	for n := range r.modules {
		names = append(names, n)
	}
	sort.Strings(names)
	out := make([]Module, 0, len(names))
	for _, n := range names {
		out = append(out, r.modules[n])
	}
	return out
}

type RoleProviderEntry struct {
	Module   Module
	Provider PartnerRoleProvider
	Specs    map[string]RoleSpec // keyed by spec.Code for O(1) lookup
}

func (r *Registry) CollectRoleProviders() []RoleProviderEntry {
	var out []RoleProviderEntry
	for _, mod := range r.All() {
		prov, ok := mod.(PartnerRoleProvider)
		if !ok {
			continue
		}
		specs := map[string]RoleSpec{}
		for _, s := range prov.Roles() {
			specs[s.Code] = s
		}
		out = append(out, RoleProviderEntry{Module: mod, Provider: prov, Specs: specs})
	}
	return out
}

// Default is the package-level registry used by Register()/All() to support
// the blank-import pattern: a module's init() calls modulekit.Register(self).
var Default = NewRegistry()

func Register(m Module) {
	if err := Default.Register(m); err != nil {
		panic(err)
	}
}
