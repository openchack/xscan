package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The shell tests run the completion scripts in real shells, with "xscan"
// on PATH being this test binary: TestMain runs the CLI instead of the
// tests when asCLIEnv is set.
const asCLIEnv = "XSCAN_TEST_RUN_AS_CLI"

func TestMain(m *testing.M) {
	if os.Getenv(asCLIEnv) == "1" {
		os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
	}
	os.Exit(m.Run())
}

// xscanOnPath returns a PATH whose "xscan" runs this test binary as the
// CLI.
func xscanOnPath(t *testing.T) string {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	wrapper := "#!/bin/sh\n" + asCLIEnv + "=1 exec '" + self + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "xscan"), []byte(wrapper), 0o755); err != nil { // #nosec G306 -- the wrapper must be executable
		t.Fatal(err)
	}
	return dir + string(os.PathListSeparator) + os.Getenv("PATH")
}

func runShell(t *testing.T, shell, path, script string) []string {
	t.Helper()
	cmd := exec.Command(shell, "-c", script) // #nosec G204 -- a fixed test script in a shell found on this machine
	cmd.Env = append(os.Environ(), "PATH="+path)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%s", shell, err, out)
	}
	var lines []string
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if l != "" {
			lines = append(lines, l)
		}
	}
	return lines
}

// bashes are the bash binaries to test with: macOS's 3.2 in /bin and
// whatever bash is first on PATH, which are often different.
func bashes(t *testing.T) []string {
	var found []string
	for _, b := range []string{"/bin/bash", "bash"} {
		if p, err := exec.LookPath(b); err == nil && !slices.Contains(found, p) {
			found = append(found, p)
		}
	}
	if len(found) == 0 {
		t.Skip("no bash on this machine")
	}
	return found
}

func TestBashCompletionScript(t *testing.T) {
	path := xscanOnPath(t)
	cases := []struct {
		name  string
		words string // after "xscan"; the last is completed
		want  []string
	}{
		{"mode", `cl`, []string{"cluster"}},
		{"flag", `files --fail-on`, []string{"--fail-on-severity"}},
		{"flag value", `files --fail-on-severity h`, []string{"high"}},
		// bash splits "--fail-on-severity=h" into "--fail-on-severity", "=", "h".
		{"flag value after =", `files --fail-on-severity = h`, []string{"high"}},
		{"rule ID", `rules aws/s3/Bucket/no-public-a`, []string{"aws/s3/Bucket/no-public-acl"}},
		{"file names are left to bash", `files ''`, nil},
	}
	for _, bash := range bashes(t) {
		for _, tc := range cases {
			t.Run(filepath.Base(bash)+"/"+tc.name, func(t *testing.T) {
				script := `eval "$(xscan completion bash)"
COMP_WORDS=(xscan ` + tc.words + `)
COMP_CWORD=$(( ${#COMP_WORDS[@]} - 1 ))
_xscan
for c in "${COMPREPLY[@]}"; do echo "$c"; done
complete -p xscan`
				got := runShell(t, bash, path, script)
				if len(got) == 0 || got[len(got)-1] != "complete -o default -F _xscan xscan" {
					t.Fatalf("completion not registered: %q", got)
				}
				if got = got[:len(got)-1]; !slices.Equal(got, tc.want) {
					t.Errorf("COMPREPLY = %q, want %q", got, tc.want)
				}
			})
		}
	}
}

// TestZshCompletionScript runs _xscan with zsh's completion builtins
// (compdef, _describe, _files) stubbed to print what they're given.
func TestZshCompletionScript(t *testing.T) {
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("no zsh on this machine")
	}
	path := xscanOnPath(t)
	cases := []struct {
		name  string
		words string
		want  []string
	}{
		{"mode", `cl`, []string{"cluster:scan live objects in a cluster"}},
		{"flag value", `files --fail-on-severity h`, []string{"high:"}},
		{"file names", `files ''`, []string{"FILES"}},
		{"directory names", `rules --rules-dir ''`, []string{"FILES -/"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			script := `compdef() { print -r -- "compdef $*"; }
_describe() { print -rl -- "${(@P)${@[-1]}}"; }
_files() { print -r -- "FILES $*"; }
source <(xscan completion zsh)
words=(xscan ` + tc.words + `)
CURRENT=${#words}
_xscan`
			got := runShell(t, zsh, path, "emulate zsh; "+script)
			if len(got) == 0 || got[0] != "compdef _xscan xscan" {
				t.Fatalf("completion not registered: %q", got)
			}
			got = got[1:]
			for i := range got {
				got[i] = strings.TrimSpace(got[i])
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestFishCompletionScriptParses(t *testing.T) {
	fish, err := exec.LookPath("fish")
	if err != nil {
		t.Skip("no fish on this machine")
	}
	cmd := exec.Command(fish, "--no-execute") // #nosec G204 -- fish found on this machine
	cmd.Stdin = strings.NewReader(fishCompletion)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fish rejects the script: %v\n%s", err, out)
	}
}
