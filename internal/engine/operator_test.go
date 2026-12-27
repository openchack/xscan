package engine

import "testing"

func TestMatchOperator(t *testing.T) {
	tests := []struct {
		name     string
		values   []interface{}
		operator string
		want     interface{}
		wantLen  int
	}{
		{"equals matches a subset", []interface{}{"a", "b", "a"}, "equals", "a", 2},
		{"equals matches nothing", []interface{}{"a", "b"}, "equals", "z", 0},
		{"notEquals matches a subset", []interface{}{"a", "b", "a"}, "notEquals", "a", 1},
		{"matches regex", []interface{}{"nginx:latest", "nginx:1.2"}, "matches", "latest$", 1},
		{"matches invalid regex matches nothing", []interface{}{"nginx:latest"}, "matches", "(", 0},
		{"notMatches regex", []interface{}{"nginx:latest", "nginx:1.2"}, "notMatches", "latest$", 1},
		{"in membership", []interface{}{"public-read", "private"}, "in", []interface{}{"public-read", "public-read-write"}, 1},
		{"notIn membership", []interface{}{"public-read", "private"}, "notIn", []interface{}{"public-read", "public-read-write"}, 1},
		{"exists with values present", []interface{}{"x"}, "exists", nil, 1},
		{"exists with no values", nil, "exists", nil, 0},
		{"notExists with no values", nil, "notExists", nil, 1},
		{"notExists with values present", []interface{}{"x"}, "notExists", nil, 0},
		{"unknown operator matches nothing", []interface{}{"x"}, "bogus", nil, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := matchOperator(tt.values, tt.operator, tt.want)
			if len(got) != tt.wantLen {
				t.Errorf("matchOperator(%v, %q, %v) = %v (len %d), want len %d", tt.values, tt.operator, tt.want, got, len(got), tt.wantLen)
			}
		})
	}
}

func TestContainsString(t *testing.T) {
	if !containsString([]string{"a", "b"}, "b") {
		t.Error("expected containsString to find \"b\"")
	}
	if containsString([]string{"a", "b"}, "c") {
		t.Error("expected containsString not to find \"c\"")
	}
	if containsString(nil, "a") {
		t.Error("expected containsString on nil list to be false")
	}
}

func TestToString(t *testing.T) {
	if got := toString(nil); got != "" {
		t.Errorf("toString(nil) = %q, want empty string", got)
	}
	if got := toString(5); got != "5" {
		t.Errorf("toString(5) = %q, want \"5\"", got)
	}
}

func TestToStringSlice(t *testing.T) {
	got := toStringSlice([]interface{}{"a", 1, true})
	want := []string{"a", "1", "true"}
	if len(got) != len(want) {
		t.Fatalf("toStringSlice length = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("toStringSlice[%d] = %q, want %q", i, got[i], want[i])
		}
	}

	if got := toStringSlice("not a list"); got != nil {
		t.Errorf("toStringSlice(non-list) = %v, want nil", got)
	}
}
