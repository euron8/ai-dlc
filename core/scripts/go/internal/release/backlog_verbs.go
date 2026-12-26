package release

import (
	"fmt"
	"strconv"

	"ai-dlc/internal/base"
)

// The backlog verbs of ai-dlc-release.

// The names of the backlog verbs.
const (
	VerbBacklogReverify    = "backlog reverify"
	VerbBacklogRotate      = "backlog rotate"
	VerbBacklogRotateApply = "backlog rotate-apply"
	VerbBacklogSize        = "backlog size"
)

// backlogMaxEntries is the most entries the live backlog may hold; backlogMaxEntriesEnv overrides it.
const (
	backlogMaxEntries    = 104
	backlogMaxEntriesEnv = "AI_DLC_BACKLOG_MAX_ENTRIES"
)

func init() {
	base.Register(base.Verb{Name: VerbBacklogReverify, Usage: "[<ledger>]", Run: backlogReverifyVerb})
	base.Register(base.Verb{Name: VerbBacklogRotate, Usage: "[<ledger>] [--archive <path>]", Run: func(w base.World, args []string) base.Result {
		return BacklogRotate(w, append([]string{"report"}, args...))
	}})
	base.Register(base.Verb{Name: VerbBacklogRotateApply, Usage: "[<ledger>] [--archive <path>]", Run: func(w base.World, args []string) base.Result {
		return BacklogRotate(w, append([]string{"apply"}, args...))
	}})
	base.Register(base.Verb{Name: VerbBacklogSize, Usage: "", Run: backlogSizeVerb, Group: base.GroupReleasePush})
}

// backlogReverifyVerb prints one line per entry, `<class>\t<label>\t<detail>`, and writes nothing to the
// repository. Exit 0 with Values "rows" (how many); SKIP `empty` for a ledger declared empty; Exit 2 when
// the ledger could not be read or a receipt could not be started.
func backlogReverifyVerb(w base.World, args []string) base.Result {
	if w.Layout != base.Distribution {
		return backlogCannot(w, VerbBacklogReverify, "this tree is not the distribution; nothing was read")
	}
	if len(args) > 1 {
		return backlogCannot(w, VerbBacklogReverify, "at most one ledger")
	}
	ledger := ""
	if len(args) == 1 {
		if args[0] == "" || args[0][0] == '-' {
			return backlogCannot(w, VerbBacklogReverify, "unknown option %s", args[0])
		}
		ledger = args[0]
	}
	rows, err := BacklogReverify(w, ledger, false)
	if err != nil {
		return backlogCannot(w, VerbBacklogReverify, "%v", err)
	}
	if len(rows) == 0 {
		fmt.Fprintln(w.Stdout, "backlog reverify: the ledger is declared empty.")
		return base.Result{Status: "SKIP", Reason: "empty"}
	}
	for _, r := range rows {
		fmt.Fprintf(w.Stdout, "%s\t%s\t%s\n", r.Class, r.Label, base.ShownName(r.Detail))
	}
	return base.Result{Values: map[string]string{"rows": strconv.Itoa(len(rows))}}
}

// backlogSizeVerb judges the live backlog's depth: Exit 1 when it holds more entries than the ceiling (B1),
// when it holds none and is not declared empty (B1), and when it holds entries under a last line that
// declares it empty (B1b). Exit 2 when the ledger cannot be read or the ceiling is not a number.
func backlogSizeVerb(w base.World, args []string) base.Result {
	if w.Layout != base.Distribution {
		return backlogCannot(w, VerbBacklogSize, "this tree is not the distribution; nothing was read")
	}
	if len(args) != 0 {
		return backlogCannot(w, VerbBacklogSize, "it takes no argument")
	}
	max := backlogMaxEntries
	if v := w.Env(backlogMaxEntriesEnv); v != "" {
		n, ok := backlogCount(v)
		if !ok {
			return backlogCannot(w, VerbBacklogSize, "%s is not a whole number: %q", backlogMaxEntriesEnv, v)
		}
		max = n
	}
	path, raw, err := backlogReadText(w, "")
	if err != nil {
		return backlogCannot(w, VerbBacklogSize, "%v", err)
	}
	n := len(backlogParse(raw, "0").Entries)
	fail := func(rule, text string) base.Result {
		return base.Result{Exit: 1, Findings: []base.Finding{{Rule: rule, Path: path, Text: text}}}
	}
	switch {
	case n == 0 && BacklogDeclaredEmpty(raw):
		fmt.Fprintf(w.Stdout, "backlog size: 0/%d entries, declared empty.\n", max)
		return base.Result{}
	case n == 0:
		return fail("B1", "the ledger holds no entry and is not declared empty: its last line that is not blank is not the empty marker, or a backlog id is still written in it")
	case BacklogMarkerLast(raw):
		return fail("B1b", fmt.Sprintf("the ledger holds %d entries but its last line that is not blank declares it empty; delete the marker", n))
	case n > max:
		return fail("B1", fmt.Sprintf("the ledger holds %d entries against a ceiling of %d; close and rotate what has landed", n, max))
	}
	fmt.Fprintf(w.Stdout, "backlog size: %d/%d entries.\n", n, max)
	return base.Result{}
}

// backlogCount reads a string of ASCII digits as a number.
func backlogCount(s string) (int, bool) {
	if s == "" || len(s) > 9 {
		return 0, false
	}
	n := 0
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
		n = n*10 + int(s[i]-'0')
	}
	return n, true
}

// backlogReadText reads a ledger as text, with no git and no version asked: "" is the live backlog under
// the World's root. It answers the file's resolved path and its bytes.
func backlogReadText(w base.World, name string) (string, []byte, error) {
	if name == "" {
		name = backlogDefaultLedger(w.Root)
	}
	p, err := base.PhysicalFile(w.FS, w.Cwd, name)
	if err != nil {
		return "", nil, fmt.Errorf("the ledger %s cannot be resolved: %v", name, err)
	}
	info, err := w.FS.Stat(p)
	if err != nil || !info.IsRegular {
		return "", nil, fmt.Errorf("the ledger %s is not a readable file", p)
	}
	raw, err := w.FS.ReadFile(p)
	if err != nil {
		return "", nil, fmt.Errorf("the ledger %s cannot be read: %v", p, err)
	}
	if !backlogText(raw) {
		return "", nil, fmt.Errorf("the ledger %s holds bytes that are not UTF-8 text; nothing in it was judged", p)
	}
	return p, raw, nil
}
