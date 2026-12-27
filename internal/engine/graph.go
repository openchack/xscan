package engine

import (
	"fmt"
	"sort"
	"strings"

	"github.com/openchack/xscan/internal/fieldpath"
)

// The graph operators check a relationship between resources: refersTo
// that a name at the check path is a resource in the same scan, selects that
// a label selector there matches one. They need the other resources, so
// they only run when EvaluateWith is given a Graph.
const (
	operatorRefersTo = "refersTo"
	operatorSelects  = "selects"
)

// IsGraphOperator reports whether operator checks a relationship between
// resources, and so needs EvalOptions.Graph.
func IsGraphOperator(operator string) bool {
	return operator == operatorRefersTo || operator == operatorSelects
}

// IsGraph reports whether rule checks a relationship between resources. A
// graph rule reports nothing without a Graph.
func (r *Rule) IsGraph() bool {
	return IsGraphOperator(r.Check.Operator)
}

// Graph is the set of resources scanned together, which the graph operators
// look up. It holds only the resources it was built from: a live cluster's
// implicit objects, such as each namespace's "default" ServiceAccount, are
// not in it unless they were scanned.
type Graph struct {
	byKind map[string][]Resource
}

// NewGraph indexes resources by API group and kind.
func NewGraph(resources []Resource) *Graph {
	g := &Graph{byKind: map[string][]Resource{}}
	for _, r := range resources {
		group, _ := splitAPIVersion(toString(r["apiVersion"]))
		key := group + "/" + toString(r["kind"])
		g.byKind[key] = append(g.byKind[key], r)
	}
	return g
}

// graphTarget is one kind a graph check looks for: its API group and kind
// and, for selects, where its labels are (metadata.labels by default; a
// workload's Pod template labels, for example spec.template.metadata.labels).
type graphTarget struct {
	APIGroup   string
	Kind       string
	LabelsPath string
}

// graphTargets reads a graph check's value: {targets: [{apiGroup, kind,
// labelsPath}]}.
func graphTargets(value interface{}) ([]graphTarget, error) {
	m, ok := value.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("value must be a map with targets")
	}
	list, ok := m["targets"].([]interface{})
	if !ok || len(list) == 0 {
		return nil, fmt.Errorf("value.targets must be a non-empty list")
	}
	targets := make([]graphTarget, 0, len(list))
	for i, item := range list {
		t, ok := item.(map[string]interface{})
		if !ok {
			return nil, fmt.Errorf("value.targets[%d] must be a map", i)
		}
		target := graphTarget{
			APIGroup:   toString(t["apiGroup"]),
			Kind:       toString(t["kind"]),
			LabelsPath: toString(t["labelsPath"]),
		}
		if target.Kind == "" {
			return nil, fmt.Errorf("value.targets[%d].kind is required", i)
		}
		if target.LabelsPath == "" {
			target.LabelsPath = "metadata.labels"
		}
		targets = append(targets, target)
	}
	return targets, nil
}

// graphFinding is a reference or selector that found nothing.
type graphFinding struct {
	// value is what was looked for: the name, or the selector as
	// key=value pairs.
	value string
}

// missing returns the references or selectors at path in root that no
// target in the same namespace satisfies. namespace is the namespace of the
// resource being checked; an empty namespace on either side matches any,
// since manifests often leave it to kubectl's current namespace.
func (g *Graph) missing(operator string, targets []graphTarget, root interface{}, path, namespace string) []graphFinding {
	var findings []graphFinding
	for _, v := range fieldpath.Resolve(root, path) {
		switch operator {
		case operatorRefersTo:
			name := toString(v)
			if name != "" && !g.anyTarget(targets, namespace, func(_ graphTarget, r Resource) bool {
				_, n := ResourceNamespaceName(r)
				return n == name
			}) {
				findings = append(findings, graphFinding{value: name})
			}
		case operatorSelects:
			selector, ok := v.(map[string]interface{})
			if !ok || len(selector) == 0 {
				continue
			}
			if !g.anyTarget(targets, namespace, func(t graphTarget, r Resource) bool {
				return hasLabels(r, t.LabelsPath, selector)
			}) {
				findings = append(findings, graphFinding{value: labelString(selector)})
			}
		}
	}
	return findings
}

// anyTarget reports whether a resource of one of targets, in a namespace
// matching namespace, satisfies ok.
func (g *Graph) anyTarget(targets []graphTarget, namespace string, ok func(graphTarget, Resource) bool) bool {
	for _, t := range targets {
		for _, r := range g.byKind[t.APIGroup+"/"+t.Kind] {
			ns, _ := ResourceNamespaceName(r)
			if namespace != "" && ns != "" && ns != namespace {
				continue
			}
			if ok(t, r) {
				return true
			}
		}
	}
	return false
}

// hasLabels reports whether r's labels at labelsPath include every
// key=value in selector.
func hasLabels(r Resource, labelsPath string, selector map[string]interface{}) bool {
	found := fieldpath.Resolve(r, labelsPath)
	if len(found) == 0 {
		return false
	}
	labels, ok := found[0].(map[string]interface{})
	if !ok {
		return false
	}
	for k, want := range selector {
		got, present := labels[k]
		if !present || toString(got) != toString(want) {
			return false
		}
	}
	return true
}

// labelString writes a selector as sorted key=value pairs.
func labelString(selector map[string]interface{}) string {
	pairs := make([]string, 0, len(selector))
	for k, v := range selector {
		pairs = append(pairs, k+"="+toString(v))
	}
	sort.Strings(pairs)
	return strings.Join(pairs, ",")
}
