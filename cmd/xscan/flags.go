package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	xscan "github.com/openchack/xscan"
	"github.com/openchack/xscan/internal/engine"
)

// modeUsage is the help text a mode prints above its flags.
type modeUsage struct {
	synopsis    string // e.g. "xscan files [flags] <path|->..."
	description string
}

// newModeFlagSet returns the flag set for one mode, named for it ("xscan
// files") so errors say which mode rejected a flag.
func newModeFlagSet(name string, usage modeUsage) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.Usage = func() {
		_, _ = fmt.Fprintf(fs.Output(), "usage: %s\n\n%s\n\nFlags:\n", usage.synopsis, usage.description)
		fs.PrintDefaults()
	}
	return fs
}

// parseModeFlags parses args with fs and returns the positional arguments.
// Flags may come before or after them; "--" ends the flags. -h prints the
// mode's usage on stdout and exits 0; a bad flag is reported on stderr and
// exits 2. ok is false when the caller should return exit straight away.
func parseModeFlags(fs *flag.FlagSet, args []string, stdout, stderr io.Writer) (positional []string, exit int, ok bool) {
	fs.SetOutput(io.Discard)
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				fs.SetOutput(stdout)
				fs.Usage()
				return nil, 0, false
			}
			_, _ = fmt.Fprintf(stderr, "%s: %v\nRun \"%s -h\" to see its flags.\n", fs.Name(), err, fs.Name())
			return nil, 2, false
		}
		rest := fs.Args()
		if consumed := len(args) - len(rest); consumed > 0 && args[consumed-1] == "--" {
			return append(positional, rest...), 0, true
		}
		if len(rest) == 0 {
			return positional, 0, true
		}
		positional = append(positional, rest[0])
		args = rest[1:]
	}
}

// ruleSources are the flags that choose which rules a mode loads: the
// built-in rules (unless --no-builtin-rules) plus every --rules-dir.
type ruleSources struct {
	dirs      stringList
	noBuiltin bool
}

func addRuleSourceFlags(fs *flag.FlagSet) *ruleSources {
	r := &ruleSources{}
	fs.Var(&r.dirs, "rules-dir", "also load the rules in this `directory`; repeat it for more directories. A rule's ID is its path in the directory, and must not repeat one already loaded")
	fs.BoolVar(&r.noBuiltin, "no-builtin-rules", false, "don't load the built-in rules, only those from --rules-dir")
	return r
}

// load returns the built-in rules and those in each directory, in that
// order. Two rules with one ID are an error, so a custom rule can't
// silently replace a built-in one.
func (r *ruleSources) load() ([]*engine.Rule, error) {
	if r.noBuiltin && len(r.dirs) == 0 {
		return nil, errors.New("--no-builtin-rules needs at least one --rules-dir, or there are no rules to run")
	}
	var sets [][]*engine.Rule
	if !r.noBuiltin {
		builtin, err := engine.LoadRules(xscan.DefaultRules())
		if err != nil {
			return nil, err
		}
		sets = append(sets, builtin)
	}
	for _, dir := range r.dirs {
		if info, err := os.Stat(dir); err != nil {
			return nil, fmt.Errorf("--rules-dir: %w", err)
		} else if !info.IsDir() {
			return nil, fmt.Errorf("--rules-dir %s: not a directory", dir)
		}
		rules, err := engine.LoadRules(os.DirFS(dir))
		if err != nil {
			return nil, fmt.Errorf("--rules-dir %s: %w", dir, err)
		}
		sets = append(sets, rules)
	}
	return engine.MergeRules(sets...)
}

// stringList is a flag that may be repeated, collecting every value.
type stringList []string

func (l *stringList) String() string { return strings.Join(*l, ",") }

func (l *stringList) Set(value string) error {
	*l = append(*l, value)
	return nil
}

func addExceptionsFlag(fs *flag.FlagSet, path *string) {
	fs.StringVar(path, "exceptions", "", "path to a local exceptions (risk-acceptance) YAML file, the same format as a Controller exceptions ConfigMap's data value; matching findings are reported as acknowledged")
}

// loadExceptions reads the exceptions in path, or none if it's empty.
func loadExceptions(path string) ([]engine.Exception, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path) // #nosec G304 -- the user's own --exceptions path
	if err != nil {
		return nil, err
	}
	return engine.ParseExceptions(string(data))
}

// scanOptions are the flags files and cluster share, registered by one
// helper so the two modes can't drift apart.
type scanOptions struct {
	format                string
	minScore              int
	failOnSeverity        string
	exceptionsFile        string
	exceptionsAffectScore bool
	checkStatus           bool
	// graph is set by files mode's --graph only.
	graph     bool
	rules     *ruleSources
	resources resourceFilter
}

func addScanFlags(fs *flag.FlagSet) *scanOptions {
	o := &scanOptions{}
	fs.StringVar(&o.format, "format", "text", "output format: text, json, or sarif (for GitHub code scanning)")
	fs.IntVar(&o.minScore, "min-score", -1, "minimum passing score (0-100); the scan fails if it's below. -1 disables this gate")
	fs.StringVar(&o.failOnSeverity, "fail-on-severity", "", "fail if any finding is at or above this severity (critical, high, medium, low, info)")
	addExceptionsFlag(fs, &o.exceptionsFile)
	fs.BoolVar(&o.exceptionsAffectScore, "exceptions-affect-score", false, "count an acknowledged finding toward the score and the gates; by default it's shown but excluded from both")
	fs.BoolVar(&o.checkStatus, "check-status", false, "also check status.atProvider, the state the provider observed, for settings the spec leaves to a cloud default")
	o.rules = addRuleSourceFlags(fs)
	fs.Var(&o.resources, "resource", resourceFlagUsage)
	return o
}

// validate checks the flag values that don't need the rules, so a typo
// fails before anything is read or listed.
func (o *scanOptions) validate() error {
	if err := checkFormat(o.format, scanFormats...); err != nil {
		return err
	}
	if o.failOnSeverity != "" && !engine.IsKnownSeverity(o.failOnSeverity) {
		return fmt.Errorf("unknown severity %q for --fail-on-severity", o.failOnSeverity)
	}
	return nil
}

// The formats files and cluster write, and rules writes.
var (
	scanFormats  = []string{"text", "json", "sarif"}
	rulesFormats = []string{"text", "json"}
)

// checkFormat checks format against the formats a mode writes.
func checkFormat(format string, formats ...string) error {
	if slices.Contains(formats, format) {
		return nil
	}
	return fmt.Errorf("unknown format %q (want %s)", format, orList(formats))
}

// orList joins items as "a or b" or "a, b or c".
func orList(items []string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}
	return strings.Join(items[:len(items)-1], ", ") + " or " + items[len(items)-1]
}
