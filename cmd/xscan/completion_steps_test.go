package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/cucumber/godog"
)

// completionState is what the completion steps got back from __complete:
// the candidates and the directive on the last line.
type completionState struct {
	s          *scenarioState
	candidates []string
	directive  string
	restoreEnv func()
}

func registerCompletionSteps(ctx *godog.ScenarioContext, s *scenarioState) {
	c := &completionState{s: s}
	ctx.After(func(ctx context.Context, _ *godog.Scenario, err error) (context.Context, error) {
		if c.restoreEnv != nil {
			c.restoreEnv()
		}
		return ctx, err
	})
	ctx.Given(`^a kubeconfig with contexts "([^"]*)" and "([^"]*)"$`, c.aKubeconfigWithContexts)
	ctx.When(`^I complete "([^"]*)"$`, c.iComplete)
	ctx.Then(`^the completions should include ((?:"[^"]*"(?:, )?)+)$`, c.shouldInclude)
	ctx.Then(`^the completions should not include ((?:"[^"]*"(?:, )?)+)$`, c.shouldNotInclude)
	ctx.Then(`^the completions should be exactly ((?:"[^"]*"(?:, )?)+)$`, c.shouldBeExactly)
	ctx.Then(`^the shell should complete file names$`, func() error { return c.directiveShouldBe(":files") })
	ctx.Then(`^the shell should complete directory names$`, func() error { return c.directiveShouldBe(":dirs") })
}

func (c *completionState) aKubeconfigWithContexts(a, b string) error {
	path := filepath.Join(c.s.dir, "kubeconfig")
	config := fmt.Sprintf(`apiVersion: v1
kind: Config
clusters:
  - name: c
    cluster: {server: "https://127.0.0.1:6443"}
users:
  - name: u
    user: {}
contexts:
  - name: %s
    context: {cluster: c, user: u}
  - name: %s
    context: {cluster: c, user: u}
current-context: %s
`, b, a, a)
	if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
		return err
	}
	old, had := os.LookupEnv("KUBECONFIG")
	c.restoreEnv = func() {
		if had {
			_ = os.Setenv("KUBECONFIG", old)
		} else {
			_ = os.Unsetenv("KUBECONFIG")
		}
	}
	return os.Setenv("KUBECONFIG", path)
}

// iComplete runs "xscan __complete" with the words of line after "xscan",
// resolving file names written by earlier steps. A trailing space means
// the word being completed is empty.
func (c *completionState) iComplete(line string) error {
	words := strings.Fields(strings.TrimPrefix(line, "xscan"))
	if strings.HasSuffix(line, " ") {
		words = append(words, "")
	}
	for i, w := range words[:max(len(words)-1, 0)] {
		if path, ok := c.s.files[w]; ok {
			words[i] = path
		}
	}
	var stdout, stderr bytes.Buffer
	if code := run(append([]string{"__complete"}, words...), strings.NewReader(""), &stdout, &stderr); code != 0 {
		return fmt.Errorf("__complete exited %d: %s", code, stderr.String())
	}
	lines := strings.Split(strings.TrimSuffix(stdout.String(), "\n"), "\n")
	c.directive = lines[len(lines)-1]
	c.candidates = nil
	for _, l := range lines[:len(lines)-1] {
		value, _, _ := strings.Cut(l, "\t")
		c.candidates = append(c.candidates, value)
	}
	return nil
}

func (c *completionState) shouldInclude(list string) error {
	for _, want := range quoted(list) {
		if !slices.Contains(c.candidates, want) {
			return fmt.Errorf("completions %q don't include %q", c.candidates, want)
		}
	}
	return nil
}

func (c *completionState) shouldNotInclude(list string) error {
	for _, unwanted := range quoted(list) {
		if slices.Contains(c.candidates, unwanted) {
			return fmt.Errorf("completions %q include %q", c.candidates, unwanted)
		}
	}
	return nil
}

func (c *completionState) shouldBeExactly(list string) error {
	if want := quoted(list); !slices.Equal(c.candidates, want) {
		return fmt.Errorf("completions = %q, want %q", c.candidates, want)
	}
	return nil
}

func (c *completionState) directiveShouldBe(want string) error {
	if c.directive != want {
		return fmt.Errorf("directive = %q, want %q (candidates %q)", c.directive, want, c.candidates)
	}
	return nil
}
