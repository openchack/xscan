package main

import (
	"sort"
	"sync"

	"github.com/openchack/xscan/internal/engine"
	"k8s.io/apimachinery/pkg/types"
)

// Result is the current scan result for a single watched object.
type Result struct {
	Namespace  string             `json:"namespace"`
	Name       string             `json:"name"`
	Violations []engine.Violation `json:"violations"`
}

// Store holds the latest scan result per watched object, keyed by
// NamespacedName. Reconciling the same object repeatedly (which
// controller-runtime does — see reconciler_integration_test.go) overwrites
// the same entry rather than accumulating duplicates, and setting an empty
// violation slice clears the entry entirely, so a since-fixed or deleted
// object stops appearing without needing separate cleanup logic.
type Store struct {
	mu      sync.RWMutex
	results map[types.NamespacedName][]engine.Violation
}

func NewStore() *Store {
	return &Store{results: make(map[types.NamespacedName][]engine.Violation)}
}

func (s *Store) Set(name types.NamespacedName, violations []engine.Violation) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(violations) == 0 {
		delete(s.results, name)
		return
	}
	s.results[name] = violations
}

// All returns every object with at least one current violation, sorted by
// namespace then name for a stable, diffable response.
func (s *Store) All() []Result {
	s.mu.RLock()
	defer s.mu.RUnlock()

	results := make([]Result, 0, len(s.results))
	for name, violations := range s.results {
		results = append(results, Result{
			Namespace:  name.Namespace,
			Name:       name.Name,
			Violations: violations,
		})
	}
	sort.Slice(results, func(i, j int) bool {
		if results[i].Namespace != results[j].Namespace {
			return results[i].Namespace < results[j].Namespace
		}
		return results[i].Name < results[j].Name
	})
	return results
}
