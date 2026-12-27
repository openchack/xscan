// Command crdcheck checks the built-in provider rules against the
// providers' real CRDs: that each kind a rule selects exists in the API
// group it names, and that the field it checks is in the schema of the
// CRD's storage version. A path that isn't there can never match, so the
// rule would pass silently. It downloads the CRDs from the providers'
// GitHub repositories (main branch), so it needs network access and isn't
// part of make check; run it with make check-crds.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	xscan "github.com/openchack/xscan"
	"github.com/openchack/xscan/internal/engine"
	"gopkg.in/yaml.v3"
)

// repos are the provider repositories whose package/crds directory holds
// the CRDs, by the provider name in the API group.
var repos = map[string]string{
	"aws":   "crossplane-contrib/provider-upjet-aws",
	"azure": "crossplane-contrib/provider-upjet-azure",
	"gcp":   "crossplane-contrib/provider-upjet-gcp",
	"vault": "upbound/provider-vault",
}

// known are selectors whose path is missing on purpose, with why.
var known = map[string]string{
	"aws/s3/Bucket/no-public-acl Bucket": "the ACL is on BucketACL, which the rule also selects; the Bucket selector stays for the rule's ID",
}

var client = &http.Client{Timeout: 60 * time.Second}

func get(url string) ([]byte, error) {
	resp, err := client.Get(url) // #nosec G107 -- fixed GitHub URLs built from the repos table
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	return io.ReadAll(resp.Body)
}

// crdFiles lists a repo's CRD files, from the GitHub tree API.
func crdFiles(repo string) ([]string, error) {
	data, err := get("https://api.github.com/repos/" + repo + "/git/trees/main?recursive=1")
	if err != nil {
		return nil, err
	}
	var tree struct {
		Tree []struct{ Path string } `json:"tree"`
	}
	if err := json.Unmarshal(data, &tree); err != nil {
		return nil, err
	}
	var files []string
	for _, e := range tree.Tree {
		if strings.HasPrefix(e.Path, "package/crds/") && strings.HasSuffix(e.Path, ".yaml") {
			files = append(files, e.Path)
		}
	}
	return files, nil
}

type crd struct {
	Spec struct {
		Group string `yaml:"group"`
		Names struct {
			Kind string `yaml:"kind"`
		} `yaml:"names"`
		Versions []struct {
			Name    string `yaml:"name"`
			Storage bool   `yaml:"storage"`
			Schema  struct {
				OpenAPIV3Schema map[string]any `yaml:"openAPIV3Schema"`
			} `yaml:"schema"`
		} `yaml:"versions"`
	} `yaml:"spec"`
}

type checker struct {
	cache string
	files map[string][]string
	crds  map[string]*crd
}

func providerOf(group string) string {
	for p := range repos {
		if strings.Contains("."+group, "."+p+".") && strings.HasSuffix(group, ".upbound.io") {
			return p
		}
	}
	return ""
}

// find returns the CRD for kind in group, or nil.
func (c *checker) find(group, kind string) (*crd, error) {
	key := group + "/" + kind
	if found, ok := c.crds[key]; ok {
		return found, nil
	}
	p := providerOf(group)
	if c.files[p] == nil {
		files, err := crdFiles(repos[p])
		if err != nil {
			return nil, err
		}
		c.files[p] = files
	}
	prefix := "package/crds/" + group + "_"
	for _, f := range c.files[p] {
		plural := strings.TrimSuffix(strings.TrimPrefix(f, prefix), ".yaml")
		if !strings.HasPrefix(f, prefix) || !strings.HasPrefix(plural, strings.ToLower(kind[:len(kind)-1])) {
			continue
		}
		cached := filepath.Join(c.cache, filepath.Base(f))
		data, err := os.ReadFile(cached) // #nosec G304 -- our own cache directory
		if err != nil {
			if data, err = get("https://raw.githubusercontent.com/" + repos[p] + "/main/" + f); err != nil {
				return nil, err
			}
			_ = os.WriteFile(cached, data, 0o600)
		}
		var def crd
		if err := yaml.Unmarshal(data, &def); err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		if def.Spec.Names.Kind == kind {
			c.crds[key] = &def
			return &def, nil
		}
	}
	c.crds[key] = nil
	return nil, nil
}

var segment = regexp.MustCompile(`^([^\[\]]+)(?:\[(\*|\d+)\])?$`)

// hasPath reports whether path is in schema, the way xscan resolves it:
// [*] steps into an array's items, or stays on an object.
func hasPath(schema map[string]any, path string) bool {
	node := schema
	for _, s := range strings.Split(path, ".") {
		m := segment.FindStringSubmatch(s)
		if m == nil {
			return false
		}
		props, _ := node["properties"].(map[string]any)
		child, ok := props[m[1]].(map[string]any)
		if !ok {
			return node["x-kubernetes-preserve-unknown-fields"] == true
		}
		node = child
		if m[2] != "" {
			if items, ok := node["items"].(map[string]any); ok {
				node = items
			} else if node["type"] != "object" || m[2] != "*" {
				return false
			}
		}
	}
	return true
}

func main() {
	cache := filepath.Join(os.TempDir(), "xscan-crdcheck")
	if err := os.MkdirAll(cache, 0o750); err != nil {
		fail(err)
	}
	rules, err := engine.LoadRules(xscan.DefaultRules())
	if err != nil {
		fail(err)
	}
	c := &checker{cache: cache, files: map[string][]string{}, crds: map[string]*crd{}}

	var problems []string
	checked := 0
	for _, r := range rules {
		// The paths each group/kind is checked at, over all its selectors:
		// one of them must exist (a renamed field has a selector per name).
		paths := map[[2]string][]string{}
		var order [][2]string
		for _, sel := range r.ResourceSelectors {
			if providerOf(sel.ApiGroup) == "" {
				continue
			}
			key := [2]string{sel.ApiGroup, sel.Kind}
			if _, seen := paths[key]; !seen {
				order = append(order, key)
			}
			p := r.Check.Path
			if sel.CheckPath != "" {
				p = sel.CheckPath
			}
			paths[key] = append(paths[key], p)
			for _, w := range sel.When {
				paths[key] = append(paths[key], w.Path)
			}
		}
		for _, key := range order {
			group, kind := key[0], key[1]
			checked++
			def, err := c.find(group, kind)
			if err != nil {
				fail(err)
			}
			if def == nil {
				problems = append(problems, fmt.Sprintf("%s: no %s in %s", r.ID, kind, group))
				continue
			}
			for _, v := range def.Spec.Versions {
				if !v.Storage {
					continue
				}
				found := false
				for _, p := range paths[key] {
					if hasPath(v.Schema.OpenAPIV3Schema, p) {
						found = true
					}
				}
				if found {
					continue
				}
				if why, ok := known[r.ID+" "+kind]; ok {
					fmt.Printf("known: %s on %s: %s\n", r.ID, kind, why)
					continue
				}
				problems = append(problems, fmt.Sprintf("%s: none of %v is in %s %s/%s", r.ID, paths[key], kind, group, v.Name))
			}
		}
	}
	sort.Strings(problems)
	for _, p := range problems {
		fmt.Println("problem:", p)
	}
	fmt.Printf("checked %d rule kinds against their CRDs: %d problem(s)\n", checked, len(problems))
	if len(problems) > 0 {
		os.Exit(1)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "crdcheck:", err)
	os.Exit(2)
}
