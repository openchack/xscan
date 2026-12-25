package xscan

import (
	"regexp"
	"strconv"
	"strings"
)

var segmentPattern = regexp.MustCompile(`^([^\[]+)(?:\[(\*|\d+)\])?$`)

// resolvePath evaluates a dot-separated path (e.g. "spec.containers[*].image")
// against root, expanding "[*]" into every element of an array and "[N]"
// into a single indexed element. Segments that don't resolve are dropped
// rather than erroring, so a missing field simply yields no values.
func resolvePath(root interface{}, path string) []interface{} {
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
