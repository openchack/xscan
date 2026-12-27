package engine

import (
	"fmt"
	"regexp"
)

// operatorLooksLikeSecret reports every string field under the check's
// path that secrets.Find says looks like a literal credential. It's a
// check only, never a guard.
const operatorLooksLikeSecret = "looksLikeSecret"

// matchOperator returns the subset of values that satisfy operator against
// want. exists/notExists are evaluated on presence (len(values)) rather than
// per-value, since they describe the path itself, not its resolved contents.
func matchOperator(values []interface{}, operator string, want interface{}) []interface{} {
	switch operator {
	case "exists":
		if len(values) > 0 {
			return values
		}
		return nil
	case "notExists":
		if len(values) == 0 {
			return []interface{}{nil}
		}
		return nil
	}

	// "matches"/"notMatches" compile want once up front rather than once per
	// value: want is the same regex pattern for every value in this call, so
	// recompiling it per value would be wasted work on every resource/rule
	// pair a scan evaluates.
	var re *regexp.Regexp
	if operator == "matches" || operator == "notMatches" {
		re, _ = regexp.Compile(toString(want))
	}

	var matched []interface{}
	for _, v := range values {
		if operatorMatches(operator, v, want, re) {
			matched = append(matched, v)
		}
	}
	return matched
}

func operatorMatches(operator string, v, want interface{}, re *regexp.Regexp) bool {
	switch operator {
	case "equals":
		return toString(v) == toString(want)
	case "notEquals":
		return toString(v) != toString(want)
	case "matches":
		return re != nil && re.MatchString(toString(v))
	case "notMatches":
		return re != nil && !re.MatchString(toString(v))
	case "in":
		return containsString(toStringSlice(want), toString(v))
	case "notIn":
		return !containsString(toStringSlice(want), toString(v))
	default:
		return false
	}
}

func toString(v interface{}) string {
	if v == nil {
		return ""
	}
	return fmt.Sprintf("%v", v)
}

func toStringSlice(v interface{}) []string {
	list, ok := v.([]interface{})
	if !ok {
		return nil
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		out = append(out, toString(item))
	}
	return out
}

func containsString(list []string, s string) bool {
	for _, item := range list {
		if item == s {
			return true
		}
	}
	return false
}
