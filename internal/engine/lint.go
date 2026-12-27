package engine

import (
	"fmt"
	"strings"
)

// lintRulePath checks that a rule's canonical (first) resourceSelector
// matches the directory it lives in — <provider>/<kind>/<name> for a
// standalone provider (or core), <family>/<provider>/<kind>/<name> for a
// provider family. Path is a convention for humans browsing rules/, not
// something the engine depends on at runtime, so this is what actually
// keeps it honest. A rule whose canonical selector matches every kind
// ("*") lives at <provider>/<name>.
func lintRulePath(id string, rule *Rule) error {
	if len(rule.ResourceSelectors) == 0 {
		return fmt.Errorf("rule %q: no resourceSelectors", id)
	}
	canonical := rule.ResourceSelectors[0]

	segments := strings.Split(id, "/")
	// A rule for every kind has no kind directory: <provider>/<name>.
	if canonical.IsWildcard() {
		if len(segments) != 2 || segments[0] != canonical.Provider.Name {
			return fmt.Errorf("rule %q: a rule for every kind lives at <provider>/<name>, with provider.name %q", id, canonical.Provider.Name)
		}
		return nil
	}
	if len(segments) < 3 {
		return fmt.Errorf("rule %q: path too shallow (want <provider>/<kind>/<name> or <family>/<provider>/<kind>/<name>)", id)
	}

	kind := segments[len(segments)-2]
	if kind != canonical.Kind {
		return fmt.Errorf("rule %q: directory kind %q does not match canonical selector kind %q", id, kind, canonical.Kind)
	}

	switch len(segments) {
	case 3:
		provider := segments[0]
		if canonical.Provider.Family != "" {
			return fmt.Errorf("rule %q: 2-level path but canonical selector declares provider.family %q (expected <family>/<provider>/<kind>/<name>)", id, canonical.Provider.Family)
		}
		if provider != canonical.Provider.Name {
			return fmt.Errorf("rule %q: directory provider %q does not match canonical selector provider.name %q", id, provider, canonical.Provider.Name)
		}
	case 4:
		family, provider := segments[0], segments[1]
		if family != canonical.Provider.Family {
			return fmt.Errorf("rule %q: directory family %q does not match canonical selector provider.family %q", id, family, canonical.Provider.Family)
		}
		if provider != canonical.Provider.Name {
			return fmt.Errorf("rule %q: directory provider %q does not match canonical selector provider.name %q", id, provider, canonical.Provider.Name)
		}
	default:
		return fmt.Errorf("rule %q: unexpected path depth %d segments (want 3 or 4)", id, len(segments))
	}
	return nil
}
