package modulekit

import (
	"errors"
	"fmt"
)

var (
	ErrMissingDependency = errors.New("modulekit: missing dependency")
	ErrCycle             = errors.New("modulekit: dependency cycle")
)

// Resolve returns modules in topological install order (dependencies first).
// Kahn's algorithm — O(V+E).
func (r *Registry) Resolve() ([]Module, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	indegree := map[string]int{}
	revdeps := map[string][]string{} // dep -> dependents

	for name, m := range r.modules {
		indegree[name] = 0
		_ = m
	}
	for _, m := range r.modules {
		for _, dep := range m.DependsOn() {
			if _, ok := r.modules[dep]; !ok {
				return nil, fmt.Errorf("%w: %s requires %s", ErrMissingDependency, m.Name(), dep)
			}
			indegree[m.Name()]++
			revdeps[dep] = append(revdeps[dep], m.Name())
		}
	}

	// queue: modules with no remaining deps, in sorted name order for determinism
	queue := []string{}
	for name, deg := range indegree {
		if deg == 0 {
			queue = append(queue, name)
		}
	}
	sortStrings(queue)

	var ordered []Module
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		ordered = append(ordered, r.modules[name])
		next := []string{}
		for _, child := range revdeps[name] {
			indegree[child]--
			if indegree[child] == 0 {
				next = append(next, child)
			}
		}
		sortStrings(next)
		queue = append(queue, next...)
	}

	if len(ordered) != len(r.modules) {
		return nil, fmt.Errorf("%w: %d modules unresolved", ErrCycle, len(r.modules)-len(ordered))
	}
	return ordered, nil
}

// sortStrings sorts in place using insertion sort.
func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j-1] > s[j]; j-- {
			s[j-1], s[j] = s[j], s[j-1]
		}
	}
}
