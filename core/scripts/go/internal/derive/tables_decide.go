package derive

import (
	"sort"
	"strings"
	"sync"

	"ai-dlc/internal/base"
)

// The read-only allowlist. A command whose first word is not here does not run; git is admitted only for
// the subcommands below. The cd list names the commands whose every operand is a path (the chain reading).
var (
	allowedCmds   = base.FieldsAwk("grep rg awk sed wc comm sort uniq cut head tail nl find ls cat diff shasum sha256sum basename dirname printf echo test git")
	allowedGitSub = base.FieldsAwk("grep log show diff ls-files rev-parse cat-file describe status")
	cdListed      = base.FieldsAwk("cat wc head cut nl comm sha256sum")
)

func inList(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// optTables is the three embedded lists, read once.
type optTables struct {
	arity   map[string]string // "cmd|sub|token" -> none | required | optional | num
	never   map[string]string // "cmd|sub|token" -> why it is never allowed
	endopts map[string]bool   // "cmd|sub"
	bad     string            // why the lists cannot be used; "" when they can
}

// parseTables reads the three lists. bad is set when a row is not of its list's shape, or when a NEVER token
// is also an option row: a row that widens the table onto an option that writes or runs stops every run.
func parseTables(options, endopts, never string) optTables {
	t := optTables{arity: map[string]string{}, never: map[string]string{}, endopts: map[string]bool{}}
	for _, row := range tableRows(options) {
		f := strings.Split(row, "|")
		if len(f) != 5 || f[0] == "" || f[2] == "" {
			t.bad = "the option table holds a row that is not cmd|sub|token|arity|note: " + row
			return t
		}
		switch f[3] {
		case "none", "required", "optional", "num":
		default:
			t.bad = "the option table holds a row with an unknown arity: " + row
			return t
		}
		key := f[0] + "|" + f[1] + "|" + f[2]
		if _, dup := t.arity[key]; dup {
			t.bad = "the option table holds two rows for " + key
			return t
		}
		t.arity[key] = f[3]
	}
	for _, row := range tableRows(endopts) {
		f := strings.SplitN(row, "|", 3)
		if len(f) != 3 || f[0] == "" {
			t.bad = "the end-of-options list holds a row that is not cmd|sub|citation: " + row
			return t
		}
		t.endopts[f[0]+"|"+f[1]] = true
	}
	var hits []string
	for _, row := range tableRows(never) {
		f := strings.SplitN(row, "|", 4)
		if len(f) != 4 || f[0] == "" || f[2] == "" {
			t.bad = "the NEVER set holds a row that is not cmd|sub|token|why: " + row
			return t
		}
		key := f[0] + "|" + f[1] + "|" + f[2]
		t.never[key] = f[3]
		if _, ok := t.arity[key]; ok {
			hits = append(hits, base.TrimSpaceC(f[0]+" "+f[1])+" "+f[2])
		}
	}
	if len(hits) > 0 {
		sort.Strings(hits)
		t.bad = "the option table admits a NEVER-set option (" + strings.Join(hits, "; ") + "), which writes a file or runs a program; no verdict until the row is removed"
	}
	for _, c := range cdListed {
		if !inList(allowedCmds, c) {
			t.bad = "the cd list names " + c + ", which is not on the allowlist; no verdict"
		}
	}
	return t
}

func tableRows(text string) []string {
	var out []string
	for _, l := range strings.Split(text, "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

// tables is the embedded lists as the package reads them, at the first question and not at every start.
var tables = sync.OnceValue(func() optTables { return parseTables(optionRows, endoptsRows, neverRows) })

func (t optTables) optArity(cmd, sub, token string) string { return t.arity[cmd+"|"+sub+"|"+token] }
func (t optTables) optNever(cmd, sub, token string) string { return t.never[cmd+"|"+sub+"|"+token] }
func (t optTables) optEnds(cmd, sub string) bool           { return t.endopts[cmd+"|"+sub] }
