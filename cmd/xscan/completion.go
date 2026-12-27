package main

import (
	"flag"
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"

	"github.com/openchack/xscan/internal/engine"
	"k8s.io/client-go/tools/clientcmd"
)

// Shell completion. "xscan completion <shell>" prints a script that, on
// Tab, runs the hidden "xscan __complete <words>" with the words typed after
// "xscan", the last being the one under the cursor. It prints a candidate
// per line, "value<TAB>description", then a directive line: ":words" to
// offer just those candidates, ":files" or ":dirs" to let the shell complete
// paths instead. Working it out in Go keeps every shell in step with the
// flags each mode really has and the rules really loaded.

const completeCommand = "__complete"

const (
	directiveWords = ":words"
	directiveFiles = ":files"
	directiveDirs  = ":dirs"
)

var completionShells = []string{"bash", "zsh", "fish"}

type candidate struct {
	value, description string
}

// completionMode is what completion needs to know about one mode: its flags
// (built the same way the mode builds them), where they choose the rules
// from, the formats it writes, and what its positional arguments are.
type completionMode struct {
	description string
	flags       func() (*flag.FlagSet, *ruleSources)
	formats     []string
	positional  string // "files", "rules", "shells" or "" for none
}

var completionModes = map[string]completionMode{
	"files": {
		description: "scan manifests on disk, or from stdin with -",
		flags: func() (*flag.FlagSet, *ruleSources) {
			fs, o := filesFlags()
			return fs, o.rules
		},
		formats:    scanFormats,
		positional: "files",
	},
	"cluster": {
		description: "scan live objects in a cluster",
		flags: func() (*flag.FlagSet, *ruleSources) {
			fs, o := clusterFlags()
			return fs, o.rules
		},
		formats: scanFormats,
	},
	"mcp": {
		description: "serve the checks to AI assistants over MCP",
		flags: func() (*flag.FlagSet, *ruleSources) {
			fs, o := mcpFlags()
			return fs, o.sources
		},
	},
	"rules": {
		description: "list the rules, or explain one",
		flags: func() (*flag.FlagSet, *ruleSources) {
			fs, o := rulesFlags()
			return fs, o.sources
		},
		formats:    rulesFormats,
		positional: "rules",
	},
	"completion": {
		description: "print a shell completion script",
		flags:       func() (*flag.FlagSet, *ruleSources) { return flag.NewFlagSet("completion", flag.ContinueOnError), nil },
		positional:  "shells",
	},
	"version": {
		description: "print the version",
		flags:       func() (*flag.FlagSet, *ruleSources) { return flag.NewFlagSet("version", flag.ContinueOnError), nil },
	},
	"help": {
		description: "list the modes",
		flags:       func() (*flag.FlagSet, *ruleSources) { return flag.NewFlagSet("help", flag.ContinueOnError), nil },
	},
}

// modeOrder is the order modes are offered in, as "xscan help" lists them.
var modeOrder = []string{"files", "cluster", "mcp", "rules", "completion", "version", "help"}

// runComplete answers one completion request; it never fails, since a
// shell can't show an error mid-completion.
func runComplete(words []string, stdout io.Writer) int {
	if len(words) == 0 {
		words = []string{""}
	}
	candidates, directive := complete(words)
	for _, c := range candidates {
		_, _ = fmt.Fprintf(stdout, "%s\t%s\n", c.value, c.description)
	}
	_, _ = fmt.Fprintln(stdout, directive)
	return 0
}

func complete(words []string) ([]candidate, string) {
	current := words[len(words)-1]
	if len(words) == 1 {
		var out []candidate
		for _, name := range modeOrder {
			out = append(out, candidate{name, completionModes[name].description})
		}
		return withPrefix(out, current), directiveWords
	}

	mode, ok := completionModes[words[0]]
	if !ok {
		return nil, directiveFiles // an old-style "xscan <paths>"
	}
	fs, sources := mode.flags()
	before := words[1 : len(words)-1]
	// Parse what's typed so far, so --rules-dir counts toward the rule IDs
	// and kinds offered. Errors don't matter here: the line is unfinished.
	fs.SetOutput(io.Discard)
	_ = fs.Parse(flagsOnly(fs, before))

	// The value of the flag just before the cursor: "--format <Tab>", or
	// "--format=<Tab>" as bash splits it, into "--format", "=" and the value.
	if n := len(before); n > 0 && !afterDoubleDash(before) {
		flagWord := before[n-1]
		if flagWord == "=" && n > 1 {
			flagWord = before[n-2]
		}
		if f := flagNamed(fs, flagWord); f != nil && !isBoolFlag(f) {
			return completeValue(mode, f.Name, sources, current, "")
		}
	}
	if strings.HasPrefix(current, "-") && current != "-" && !afterDoubleDash(before) {
		// "--flag=<Tab>" completes the value after the equals sign.
		if name, value, ok := strings.Cut(current, "="); ok {
			if f := flagNamed(fs, name); f != nil && !isBoolFlag(f) {
				return completeValue(mode, f.Name, sources, value, name+"=")
			}
			return nil, directiveWords
		}
		return completeFlags(fs, current), directiveWords
	}
	return completePositional(mode, sources, current, before)
}

// flagsOnly drops the positional arguments from words, which the flag
// package would otherwise stop parsing at.
func flagsOnly(fs *flag.FlagSet, words []string) []string {
	var out []string
	for i := 0; i < len(words); i++ {
		w := words[i]
		if w == "--" {
			break
		}
		f := flagNamed(fs, w)
		if f == nil {
			continue
		}
		out = append(out, w)
		if !isBoolFlag(f) && !strings.Contains(w, "=") && i+1 < len(words) {
			i++
			out = append(out, words[i])
		}
	}
	return out
}

func afterDoubleDash(words []string) bool {
	return slices.Contains(words, "--")
}

// flagNamed is the flag word names, as -name, --name or --name=value, or
// nil.
func flagNamed(fs *flag.FlagSet, word string) *flag.Flag {
	if !strings.HasPrefix(word, "-") {
		return nil
	}
	name := strings.TrimPrefix(strings.TrimPrefix(word, "-"), "-")
	name, _, _ = strings.Cut(name, "=")
	return fs.Lookup(name)
}

func isBoolFlag(f *flag.Flag) bool {
	b, ok := f.Value.(interface{ IsBoolFlag() bool })
	return ok && b.IsBoolFlag()
}

// completeFlags offers the flags current starts, with one dash or two as
// typed.
func completeFlags(fs *flag.FlagSet, current string) []candidate {
	dashes := "--"
	if !strings.HasPrefix(current, "--") && len(current) > 1 {
		dashes = "-"
	}
	var out []candidate
	fs.VisitAll(func(f *flag.Flag) {
		_, usage := flag.UnquoteUsage(f)
		out = append(out, candidate{dashes + f.Name, firstSentence(usage)})
	})
	return withPrefix(out, current)
}

func completeValue(mode completionMode, name string, sources *ruleSources, current, prefix string) ([]candidate, string) {
	var out []candidate
	switch name {
	case "format":
		for _, f := range mode.formats {
			out = append(out, candidate{f, ""})
		}
	case "fail-on-severity":
		for _, s := range []string{"critical", "high", "medium", "low", "info"} {
			out = append(out, candidate{s, ""})
		}
	case "resource":
		// A comma-separated list completes its last kind.
		done, last := "", current
		if i := strings.LastIndex(current, ","); i >= 0 {
			done, last = current[:i+1], current[i+1:]
		}
		for _, c := range withPrefix(ruleKinds(sources), last) {
			out = append(out, candidate{prefix + done + c.value, c.description})
		}
		return out, directiveWords
	case "context":
		out = kubeContexts()
	case "exceptions":
		return nil, directiveFiles
	case "rules-dir":
		return nil, directiveDirs
	default:
		return nil, directiveWords
	}
	out = withPrefix(out, current)
	for i := range out {
		out[i].value = prefix + out[i].value
	}
	return out, directiveWords
}

func completePositional(mode completionMode, sources *ruleSources, current string, before []string) ([]candidate, string) {
	switch mode.positional {
	case "files":
		return nil, directiveFiles
	case "rules":
		var out []candidate
		for _, r := range loadRulesQuietly(sources) {
			out = append(out, candidate{r.ID, r.Title})
		}
		return withPrefix(out, current), directiveWords
	case "shells":
		if len(before) > 0 {
			return nil, directiveWords
		}
		var out []candidate
		for _, s := range completionShells {
			out = append(out, candidate{s, ""})
		}
		return withPrefix(out, current), directiveWords
	}
	return nil, directiveWords
}

// loadRulesQuietly loads the rules sources chooses, or none if they don't
// load: completion offers nothing rather than an error.
func loadRulesQuietly(sources *ruleSources) []*engine.Rule {
	if sources == nil {
		return nil
	}
	rules, err := sources.load()
	if err != nil {
		return nil
	}
	return rules
}

// ruleKinds are the kinds the rules check, as --resource takes them: Kind
// and Kind.group.
func ruleKinds(sources *ruleSources) []candidate {
	seen := map[string]bool{}
	var out []candidate
	add := func(value string) {
		if !seen[value] {
			seen[value] = true
			out = append(out, candidate{value, ""})
		}
	}
	for _, r := range loadRulesQuietly(sources) {
		for _, sel := range r.ResourceSelectors {
			if sel.Kind == "" || sel.IsWildcard() {
				continue
			}
			add(sel.Kind)
			if sel.ApiGroup != "" {
				add(sel.Kind + "." + sel.ApiGroup)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].value < out[j].value })
	return out
}

// kubeContexts are the contexts in the kubeconfig, as kubectl finds it
// (KUBECONFIG or ~/.kube/config). Nothing connects to a cluster.
func kubeContexts() []candidate {
	config, err := clientcmd.NewDefaultClientConfigLoadingRules().Load()
	if err != nil {
		return nil
	}
	var out []candidate
	for name := range config.Contexts {
		description := ""
		if name == config.CurrentContext {
			description = "current context"
		}
		out = append(out, candidate{name, description})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].value < out[j].value })
	return out
}

func withPrefix(candidates []candidate, prefix string) []candidate {
	var out []candidate
	for _, c := range candidates {
		if strings.HasPrefix(c.value, prefix) {
			out = append(out, c)
		}
	}
	return out
}

// firstSentence is usage up to its first ";" or ". ", to fit a menu line.
func firstSentence(usage string) string {
	if i := strings.IndexAny(usage, ";("); i > 0 {
		usage = usage[:i]
	}
	if i := strings.Index(usage, ". "); i > 0 {
		usage = usage[:i]
	}
	return strings.TrimSpace(usage)
}

func runCompletion(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		_, _ = fmt.Fprintln(stderr, "usage: xscan completion bash|zsh|fish")
		return 2
	}
	switch args[0] {
	case "bash":
		_, _ = io.WriteString(stdout, bashCompletion)
	case "zsh":
		_, _ = io.WriteString(stdout, zshCompletion)
	case "fish":
		_, _ = io.WriteString(stdout, fishCompletion)
	case "-h", "-help", "--help":
		_, _ = fmt.Fprint(stdout, completionHelp)
	default:
		_, _ = fmt.Fprintf(stderr, "xscan: unknown shell %q (want bash, zsh or fish)\n", args[0])
		return 2
	}
	return 0
}

const completionHelp = `usage: xscan completion bash|zsh|fish

Prints a script that completes xscan's modes, flags, flag values and rule IDs
when you press Tab. To load it in every new shell:

  bash   add to ~/.bashrc:                eval "$(xscan completion bash)"
  zsh    add to ~/.zshrc, after compinit: source <(xscan completion zsh)
  fish   run once: xscan completion fish > ~/.config/fish/completions/xscan.fish
`

// bashCompletion works in bash 3.2 (macOS's /bin/bash) and later. With no
// candidates, -o default falls back to bash's own file name completion.
const bashCompletion = `# bash completion for xscan. Load it with: eval "$(xscan completion bash)"
_xscan() {
    local cur=${COMP_WORDS[COMP_CWORD]} out directive line
    # IFS stays the default here: bash 3.2 joins an array slice into one
    # word under any other.
    out=$(xscan __complete "${COMP_WORDS[@]:1:COMP_CWORD}" 2>/dev/null) || return
    directive=${out##*$'\n'}
    COMPREPLY=()
    case $directive in
    :files) return ;;
    :dirs)
        while IFS= read -r line; do
            COMPREPLY+=("$line")
        done < <(compgen -d -- "$cur")
        ;;
    *)
        while IFS= read -r line; do
            [[ $line == :* ]] && continue
            COMPREPLY+=("${line%%$'\t'*}")
        done <<<"$out"
        ;;
    esac
}
complete -o default -F _xscan xscan
`

const zshCompletion = `#compdef xscan
# zsh completion for xscan. Load it with: source <(xscan completion zsh)
_xscan() {
    local -a lines candidates
    local directive line
    lines=("${(@f)$(xscan __complete "${(@)words[2,CURRENT]}" 2>/dev/null)}")
    directive=${lines[-1]}
    case $directive in
    :files) _files ;;
    :dirs) _files -/ ;;
    *)
        for line in "${(@)lines[1,-2]}"; do
            candidates+=("${${line%%$'\t'*}//:/\\:}:${line#*$'\t'}")
        done
        _describe -t values xscan candidates
        ;;
    esac
}
if [[ $funcstack[1] == _xscan ]]; then
    _xscan "$@"
else
    compdef _xscan xscan
fi
`

const fishCompletion = `# fish completion for xscan. Install it with:
#   xscan completion fish > ~/.config/fish/completions/xscan.fish
function __xscan_complete
    set -l words (commandline -opc)
    set -e words[1]
    set -l current (commandline -ct)
    set -l out (xscan __complete $words $current 2>/dev/null)
    set -l directive $out[-1]
    set -e out[-1]
    switch $directive
        case :files
            __fish_complete_path $current
        case :dirs
            __fish_complete_directories $current
        case '*'
            printf '%s\n' $out
    end
end
complete -c xscan -f -a '(__xscan_complete)'
`
