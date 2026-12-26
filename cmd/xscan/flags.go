package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	xscan "github.com/openchack/xscan"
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

// ruleSources are the flags that choose which rules a mode loads.
type ruleSources struct {
	dir string
}

func addRuleSourceFlags(fs *flag.FlagSet) *ruleSources {
	r := &ruleSources{}
	fs.StringVar(&r.dir, "rules-dir", "", "load rules from this directory instead of the built-in rule set")
	return r
}

// load returns the rules the flags select.
func (r *ruleSources) load() ([]*xscan.Rule, error) {
	rulesFS := xscan.DefaultRules()
	if r.dir != "" {
		rulesFS = os.DirFS(r.dir)
	}
	return xscan.LoadRules(rulesFS)
}

func addExceptionsFlag(fs *flag.FlagSet, path *string) {
	fs.StringVar(path, "exceptions", "", "path to a local exceptions (risk-acceptance) YAML file, the same format as a Controller exceptions ConfigMap's data value; matching findings are reported as acknowledged")
}

// loadExceptions reads the exceptions in path, or none if it's empty.
func loadExceptions(path string) ([]xscan.Exception, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path) // #nosec G304 -- the user's own --exceptions path
	if err != nil {
		return nil, err
	}
	return xscan.ParseExceptions(string(data))
}

// scanOptions are the flags files and cluster share, registered by one
// helper so the two modes can't drift apart.
type scanOptions struct {
	format                string
	minScore              int
	failOnSeverity        string
	exceptionsFile        string
	exceptionsAffectScore bool
	rules                 *ruleSources
}

func addScanFlags(fs *flag.FlagSet) *scanOptions {
	o := &scanOptions{}
	fs.StringVar(&o.format, "format", "text", "output format: text or json")
	fs.IntVar(&o.minScore, "min-score", -1, "minimum passing score (0-100); the scan fails if it's below. -1 disables this gate")
	fs.StringVar(&o.failOnSeverity, "fail-on-severity", "", "fail if any finding is at or above this severity (critical, high, medium, low, info)")
	addExceptionsFlag(fs, &o.exceptionsFile)
	fs.BoolVar(&o.exceptionsAffectScore, "exceptions-affect-score", false, "count an acknowledged finding toward the score and the gates; by default it's shown but excluded from both")
	o.rules = addRuleSourceFlags(fs)
	return o
}

// validate checks the flag values that don't need the rules, so a typo
// fails before anything is read or listed.
func (o *scanOptions) validate() error {
	if err := checkFormat(o.format); err != nil {
		return err
	}
	if o.failOnSeverity != "" && !xscan.IsKnownSeverity(o.failOnSeverity) {
		return fmt.Errorf("unknown severity %q for --fail-on-severity", o.failOnSeverity)
	}
	return nil
}

func checkFormat(format string) error {
	switch format {
	case "text", "json":
		return nil
	}
	return fmt.Errorf("unknown format %q (want text or json)", format)
}
