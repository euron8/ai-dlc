package update

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// One ledger is read by re-verification, by rotation and by the listing. The listing has every id either of
// them names, and the one neither does.
func TestLedgerIDsJoin(t *testing.T) {
	basetest.Beside(t)
	w, ctl, places := ledgerTestDist.Copy(t)
	ctl.SetEnv("TMPDIR", t.TempDir())
	refs := LedgerRefs{Dist: places["dist"], Base: ledgerTestBase, Theirs: ledgerTestTheirs}
	w.Cwd = w.Root
	put(t, w.Root, LedgerFile, "# Ledger\n\n## PC-S1-B\nverify: manual\n\n## PC-S1-Q\nnothing to run\n\n## PC-S1-A — **ADOPTED UPSTREAM**\ndone\n\n- **PC-S1-W — a long title\n  and it was WITHDRAWN**\n")
	rows, err := LedgerReverify(w, refs, "")
	must(t, err)
	move, err := LedgerRotate(w, "", "", false)
	must(t, err)
	named := func(labels []string) (ids []string) {
		for _, l := range labels {
			if id := record.LedgerEntryID(l); id != "" {
				ids = append(ids, id)
			}
		}
		slices.Sort(ids)
		return slices.Compact(ids)
	}
	var entries []string
	for _, r := range rows {
		entries = append(entries, r.Entry)
	}
	reverified, rotated := named(entries), named(append(slices.Clone(move.Moved), move.Stuck...))
	if !slices.Equal(reverified, []string{"PC-S1-B"}) || !slices.Equal(rotated, []string{"PC-S1-A", "PC-S1-W"}) {
		t.Fatalf("reverify names %q and rotate %q", reverified, rotated)
	}
	res := base.Call(w, LedgerIdsVerb, LedgerFile)
	if want := "PC-S1-B\topen\nPC-S1-Q\topen\nPC-S1-A\tclosed\nPC-S1-W\tclosed\n"; res.Exit != 0 || string(res.Printed) != want {
		t.Errorf("exit %d, listed %q, want %q\n%s", res.Exit, res.Printed, want, res.PrintedErr)
	}
}

func TestLedgerIDsVerb(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t, basetest.Installed())
	at := t.TempDir() // no project
	w.Root, w.Cwd = "", at
	put(t, at, "empty.md", "")
	put(t, at, "prose.md", "# Ledger\n\nNothing filed, and PC-S1-X is only mentioned.\n")
	put(t, at, "full.md", "## PC-S1-A\n## A title — more\n**PC-S1-X text**\n- **PC-S1-B — ADOPTED UPSTREAM**\n")
	put(t, at, "nul.md", "## PC-S1-A\n\x00\n")
	put(t, at, "mark.md", "\ufeff## PC-S1-A\n")
	put(t, at, "latin.md", "## PC-S1-A \xe9\n")
	put(t, at, "shut.md", "## PC-S1-A\n")
	must(t, os.Chmod(filepath.Join(at, "shut.md"), 0))
	put(t, at, "-x", "## PC-S1-A\n")
	must(t, os.Mkdir(filepath.Join(at, "dir.md"), 0o755))

	counts := func(noID, stray string) string {
		return "ledger ids: entries with no id: " + noID + "\nledger ids: lines that lead with an id and open no entry of that id: " + stray + "\n"
	}
	for _, c := range []struct{ file, out, err string }{
		{"empty.md", "", counts("0", "0")},
		{"prose.md", "", counts("0", "0")},
		{"full.md", "PC-S1-A\topen\nPC-S1-B\tclosed\n", "ledger ids: line 3: PC-S1-X leads the line and opens no entry of that id\nledger ids: line 2: the entry ## A title — more has no id\n" + counts("1", "1")},
	} {
		res := base.Call(w, LedgerIdsVerb, c.file)
		if res.Exit != 0 || res.Status != "" || string(res.Printed) != c.out || string(res.PrintedErr) != c.err {
			t.Errorf("%s: exit %d status %q\nstdout %q want %q\nstderr %q want %q", c.file, res.Exit, res.Status, res.Printed, c.out, res.PrintedErr, c.err)
		}
	}

	for _, c := range []struct {
		name string
		args []string
		why  string
	}{
		{"no argument", nil, "it takes one file"},
		{"two arguments", []string{"full.md", "full.md"}, "it takes one file"},
		{"an empty argument", []string{""}, "it takes one file"},
		{"an option", []string{"-x"}, "it takes one file"},
		{"missing", []string{"gone.md"}, "cannot be read"},
		{"a directory", []string{"dir.md"}, "is not a file"},
		{"unreadable", []string{"shut.md"}, "cannot be read"},
		{"a NUL", []string{"nul.md"}, "holds a NUL byte"},
		{"a byte-order mark", []string{"mark.md"}, "byte-order mark"},
		{"not UTF-8", []string{"latin.md"}, "is not UTF-8 text"},
	} {
		res := base.Call(w, LedgerIdsVerb, c.args...)
		got := string(res.PrintedErr)
		if res.Exit != 2 || len(res.Printed) != 0 || !strings.HasPrefix(got, "ledger ids: ") || !strings.Contains(got, c.why) || strings.Count(got, "\n") != 1 {
			t.Errorf("%s: exit %d stdout %q stderr %q, want exit 2 and %q", c.name, res.Exit, res.Printed, got, c.why)
		}
	}
}
