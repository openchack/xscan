package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
	"sigs.k8s.io/kustomize/api/krusty"
	"sigs.k8s.io/kustomize/kyaml/filesys"
)

// Kustomize support: a directory with a kustomization file is scanned as
// what `kustomize build` produces from it, since its own files are a base
// and patch fragments, not what gets applied. Building runs in-process,
// with kustomize's defaults (no plugins, no Helm), and only from local
// files: a remote base would make a scan fetch from the network, so it's
// refused with a pointer to building it first.

// kustomizationFiles are the names kustomize looks for, in its order.
var kustomizationFiles = []string{"kustomization.yaml", "kustomization.yml", "Kustomization"}

// kustomizationIn returns the kustomization file in dir, or "".
func kustomizationIn(dir string) string {
	for _, name := range kustomizationFiles {
		path := filepath.Join(dir, name)
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
	}
	return ""
}

// isKustomizationFile reports whether path is named like a kustomization.
func isKustomizationFile(path string) bool {
	base := filepath.Base(path)
	for _, name := range kustomizationFiles {
		if base == name {
			return true
		}
	}
	return false
}

// buildKustomization renders the kustomization in dir.
func buildKustomization(dir string) ([]byte, error) {
	if err := checkLocal(dir, map[string]bool{}); err != nil {
		return nil, err
	}
	resources, err := krusty.MakeKustomizer(krusty.MakeDefaultOptions()).Run(filesys.MakeFsOnDisk(), dir)
	if err != nil {
		return nil, fmt.Errorf("kustomize build: %w", err)
	}
	return resources.AsYaml()
}

// kustomizationRefs are the fields of a kustomization that name other
// files or kustomizations to load.
type kustomizationRefs struct {
	Resources  []string `yaml:"resources"`
	Bases      []string `yaml:"bases"`
	Components []string `yaml:"components"`
}

// checkLocal fails if the kustomization in dir, or one it uses, refers to
// a remote resource. seen guards against cycles.
func checkLocal(dir string, seen map[string]bool) error {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if seen[abs] {
		return nil
	}
	seen[abs] = true
	file := kustomizationIn(dir)
	if file == "" {
		return nil // a plain directory of resources; kustomize reports it if that's wrong
	}
	data, err := os.ReadFile(file) // #nosec G304 -- a kustomization under a path the user asked to scan
	if err != nil {
		return err
	}
	var refs kustomizationRefs
	if err := yaml.Unmarshal(data, &refs); err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	for _, ref := range append(append(refs.Resources, refs.Bases...), refs.Components...) {
		if isRemote(ref) {
			return fmt.Errorf("%s: remote resource %q: xscan doesn't fetch over the network; run kustomize build and pipe its output in: kustomize build %s | xscan files -", file, ref, dir)
		}
		path := filepath.Join(dir, ref)
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			if err := checkLocal(path, seen); err != nil {
				return err
			}
		}
	}
	return nil
}

// isRemote reports whether a kustomization reference is a URL or a Git
// repository rather than a local path.
func isRemote(ref string) bool {
	return strings.Contains(ref, "://") || strings.HasPrefix(ref, "git@") ||
		strings.HasPrefix(ref, "github.com/") || strings.HasPrefix(ref, "gitlab.com/") ||
		strings.HasPrefix(ref, "bitbucket.org/")
}
