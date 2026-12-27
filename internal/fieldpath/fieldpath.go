// Package fieldpath resolves the dot paths xscan rules use, such as
// "spec.containers[*].image", against a parsed YAML or JSON document.
package fieldpath

import (
	"regexp"
	"strconv"
	"strings"
)

var segmentPattern = regexp.MustCompile(`^([^\[]+)(?:\[(\*|\d+)\])?$`)

// Resolve evaluates a dot-separated path (e.g. "spec.containers[*].image")
// against root, expanding "[*]" into every element of an array and "[N]"
// into a single indexed element. "[*]" on an object yields the object
// itself: upjet providers turn single-item lists (vpcConfig: [{...}]) into
// objects (vpcConfig: {...}) in later API versions, and one path should
// check both. Segments that don't resolve are dropped rather than erroring,
// so a missing field simply yields no values.
func Resolve(root interface{}, path string) []interface{} {
	if path == "" {
		return []interface{}{root}
	}

	values := []interface{}{root}
	for _, seg := range strings.Split(path, ".") {
		m := segmentPattern.FindStringSubmatch(seg)
		if m == nil {
			return nil
		}
		name, index := m[1], m[2]

		var next []interface{}
		for _, v := range values {
			obj, ok := v.(map[string]interface{})
			if !ok {
				continue
			}
			child, ok := obj[name]
			if !ok {
				continue
			}
			if index == "" {
				next = append(next, child)
				continue
			}

			arr, ok := child.([]interface{})
			if !ok {
				if _, isObject := child.(map[string]interface{}); isObject && index == "*" {
					next = append(next, child)
				}
				continue
			}
			if index == "*" {
				next = append(next, arr...)
				continue
			}
			if idx, err := strconv.Atoi(index); err == nil && idx >= 0 && idx < len(arr) {
				next = append(next, arr[idx])
			}
		}
		values = next
	}
	return values
}
