package main

import (
	"testing"

	"github.com/openchack/xscan/internal/engine"
	"k8s.io/apimachinery/pkg/types"
)

func TestExceptionStoreSetAndAll(t *testing.T) {
	s := NewExceptionStore()
	cm1 := types.NamespacedName{Namespace: "ns-a", Name: "cm1"}
	cm2 := types.NamespacedName{Namespace: "ns-b", Name: "cm2"}

	s.Set(cm1, []engine.Exception{{RuleID: "r1"}})
	s.Set(cm2, []engine.Exception{{RuleID: "r2"}, {RuleID: "r3"}})

	all := s.All()
	if len(all) != 3 {
		t.Fatalf("expected 3 merged exceptions, got %d: %+v", len(all), all)
	}
}

func TestExceptionStoreSetEmptyClearsEntry(t *testing.T) {
	s := NewExceptionStore()
	cm := types.NamespacedName{Namespace: "ns-a", Name: "cm1"}

	s.Set(cm, []engine.Exception{{RuleID: "r1"}})
	if len(s.All()) != 1 {
		t.Fatalf("expected 1 exception after Set")
	}

	s.Set(cm, nil)
	if got := s.All(); len(got) != 0 {
		t.Fatalf("expected 0 exceptions after clearing, got %+v", got)
	}
}
