package main

import (
	"testing"

	"github.com/openchack/xscan/internal/engine"
	"k8s.io/apimachinery/pkg/types"
)

func TestStoreSetAndAll(t *testing.T) {
	s := NewStore()

	pod1 := types.NamespacedName{Namespace: "ns-a", Name: "pod1"}
	pod2 := types.NamespacedName{Namespace: "ns-b", Name: "pod2"}

	s.Set(pod1, []engine.Violation{{RuleID: "kubernetes/Pod/no-latest-tag", Severity: "medium"}})
	s.Set(pod2, []engine.Violation{{RuleID: "aws/s3/Bucket/no-public-acl", Severity: "high"}})

	got := s.All()
	if len(got) != 2 {
		t.Fatalf("expected 2 results, got %d: %+v", len(got), got)
	}
}

func TestStoreSetEmptyClearsEntry(t *testing.T) {
	s := NewStore()
	name := types.NamespacedName{Namespace: "ns-a", Name: "pod1"}

	s.Set(name, []engine.Violation{{RuleID: "kubernetes/Pod/no-latest-tag", Severity: "medium"}})
	if len(s.All()) != 1 {
		t.Fatalf("expected 1 result after setting violations")
	}

	s.Set(name, nil) // object became clean, or was deleted
	if got := s.All(); len(got) != 0 {
		t.Fatalf("expected 0 results after clearing, got %+v", got)
	}
}

// TestStoreSetOverwritesPreviousResultForSameObject guards the dedup
// property the store exists for: controller-runtime reconciles the same
// object multiple times per lifecycle (see reconciler_integration_test.go),
// and repeated Sets for the same NamespacedName must not accumulate.
func TestStoreSetOverwritesPreviousResultForSameObject(t *testing.T) {
	s := NewStore()
	name := types.NamespacedName{Namespace: "ns-a", Name: "pod1"}

	s.Set(name, []engine.Violation{{RuleID: "kubernetes/Pod/no-latest-tag", Severity: "medium"}})
	s.Set(name, []engine.Violation{{RuleID: "kubernetes/Pod/no-latest-tag", Severity: "medium"}})

	if got := s.All(); len(got) != 1 {
		t.Fatalf("expected repeated Set for the same object not to duplicate, got %d: %+v", len(got), got)
	}
}
