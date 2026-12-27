package main

import (
	"sort"
	"sync"

	"github.com/openchack/xscan/internal/engine"
	"k8s.io/apimachinery/pkg/types"
)

// ExceptionStore holds the current exceptions contributed by every matching
// ConfigMap, keyed by the ConfigMap's own NamespacedName — mirroring Store
// (store.go) — so one ConfigMap's exceptions can be replaced or removed
// independently of every other ConfigMap's. This is Controller-specific:
// merging multiple ConfigMaps by Kubernetes object identity has no CLI
// equivalent. The exceptions it holds, and everything about how they match
// a violation, live in the root package (see exceptions.go there) so both
// binaries share one implementation.
type ExceptionStore struct {
	mu         sync.RWMutex
	exceptions map[types.NamespacedName][]engine.Exception
}

func NewExceptionStore() *ExceptionStore {
	return &ExceptionStore{exceptions: make(map[types.NamespacedName][]engine.Exception)}
}

// Set replaces the exceptions contributed by the ConfigMap identified by
// name. An empty slice deletes the entry, mirroring Store.Set — this is how
// a deleted ConfigMap's exceptions stop applying.
func (s *ExceptionStore) Set(name types.NamespacedName, exceptions []engine.Exception) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(exceptions) == 0 {
		delete(s.exceptions, name)
		return
	}
	s.exceptions[name] = exceptions
}

// All flattens every ConfigMap's exceptions into one slice. Order doesn't
// affect matching, but iteration is sorted by the owning ConfigMap's
// NamespacedName (same convention as Store.All) to keep the result
// deterministic.
func (s *ExceptionStore) All() []engine.Exception {
	s.mu.RLock()
	defer s.mu.RUnlock()

	names := make([]types.NamespacedName, 0, len(s.exceptions))
	for name := range s.exceptions {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		if names[i].Namespace != names[j].Namespace {
			return names[i].Namespace < names[j].Namespace
		}
		return names[i].Name < names[j].Name
	})

	var all []engine.Exception
	for _, name := range names {
		all = append(all, s.exceptions[name]...)
	}
	return all
}
