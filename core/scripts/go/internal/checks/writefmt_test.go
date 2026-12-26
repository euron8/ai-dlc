package checks

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func TestWritefmtDecide(t *testing.T) {
	rows := []writefmtRow{{"a", "in/a", "x"}, {"a", "in/a2", "y"}, {"b", "in/b", "z"}}
	good := []writefmtState{writefmtSound, writefmtSound, writefmtSound}
	for _, c := range []struct {
		name                 string
		artifacts            []string
		states               []writefmtState
		ceiling              int
		declared, undeclared string
		skipped              int
		rules                string
	}{
		{"all declared", []string{"b", "a"}, good, 0, "a b", "", 0, ""},
		{"one without a format, no ceiling", []string{"a", "b", "c"}, good, -1, "a b", "c", 0, ""},
		{"at the ceiling", []string{"a", "b", "c"}, good, 1, "a b", "c", 0, ""},
		{"above the ceiling", []string{"a", "b", "c", "d"}, good, 1, "a b", "c d", 0, "format-undeclared"},
		{"a format for nothing", []string{"a"}, good, -1, "a", "", 0, "format-ghost"},
		{"a file gone", []string{"a", "b"}, []writefmtState{writefmtSound, writefmtSound, writefmtMissing}, 0, "a", "", 0, "format-missing"},
		{"an anchor gone, the other format there", []string{"a", "b"}, []writefmtState{writefmtStale, writefmtSound, writefmtSound}, 0, "a b", "", 0, "format-stale"},
		{"a part of the install not there", []string{"a", "b"}, []writefmtState{writefmtSound, writefmtSound, writefmtAbsent}, 0, "a", "", 1, ""},
		{"no artifact", nil, good, -1, "", "", 0, "format-no-artifacts"},
	} {
		a := writefmtDecide(c.artifacts, rows, c.states, c.ceiling)
		var rules []string
		for _, f := range a.Findings {
			rules = append(rules, f.Rule)
		}
		if strings.Join(a.Declared, " ") != c.declared || strings.Join(a.Undeclared, " ") != c.undeclared || a.Skipped != c.skipped || strings.Join(rules, " ") != c.rules {
			t.Errorf("%s: %+v", c.name, a)
		}
	}
}

func TestWritefmtJudge(t *testing.T) {
	for _, c := range []struct {
		file, part   bool
		body, anchor string
		want         writefmtState
	}{
		{true, true, "a form b", "form", writefmtSound},
		{true, true, "a Form b", "form", writefmtStale},
		{true, true, "", "form", writefmtStale},
		{true, true, "a form b", "", writefmtStale},
		{false, true, "", "form", writefmtMissing},
		{false, false, "", "form", writefmtAbsent},
	} {
		if got := writefmtJudge(c.file, c.part, []byte(c.body), c.anchor); got != c.want {
			t.Errorf("%+v: %d", c, got)
		}
	}
}

// Every row is whole, and no artifact names one file twice.
func TestWritefmtRows(t *testing.T) {
	seen := map[[2]string]bool{}
	for _, r := range writefmtRows {
		if r.Name == "" || r.In == "" || r.Anchor == "" || seen[[2]string{r.Name, r.In}] {
			t.Errorf("row %+v", r)
		}
		seen[[2]string{r.Name, r.In}] = true
	}
	if len(seen) == 0 {
		t.Error("no row")
	}
	line := record.MergeMarkerFormat(record.MergeMarker{Step: "<step>", Seat: "<seat>", Shard: "<shard>"})
	found := false
	for _, r := range writefmtRows {
		found = found || strings.HasPrefix(r.Anchor, strings.SplitAfter(line, "<shard>")[0])
	}
	if !found {
		t.Errorf("no row states the line %q", line)
	}
}

// The formats of this repository are where the rows say.
func TestWriteFormatHere(t *testing.T) {
	w, _ := basetest.World(t)
	w.Root = replacedRoot(t)
	w.Cwd = w.Root
	r := base.Call(w, WritefmtVerb)
	if r.Exit != 0 || r.Status != "" || r.Values["skipped"] != "0" {
		t.Errorf("exit %d, %q, %v, %v\n%s", r.Exit, r.Status, r.Values, r.Findings, r.PrintedErr)
	}
	if n := writefmtCount(r.Values["undeclared"]); n < 1 || base.Call(w, WritefmtVerb, "--max-undeclared", r.Values["undeclared"]).Exit != 0 {
		t.Errorf("undeclared %q", r.Values["undeclared"])
	}
	if r := base.Call(w, WritefmtVerb, "--max-undeclared", "0"); r.Exit != 1 || len(r.Findings) != 1 {
		t.Errorf("a ceiling of 0: exit %d, %v", r.Exit, r.Findings)
	}
}

func TestWriteFormatInstalled(t *testing.T) {
	w, _ := basetest.World(t, basetest.Installed(), basetest.In("sub"))
	run := func(want int, args ...string) base.Result {
		t.Helper()
		r := base.Call(w, WritefmtVerb, args...)
		if r.Exit != want {
			t.Errorf("%q: exit %d, want %d: %v\n%s", args, r.Exit, want, r.Findings, r.PrintedErr)
		}
		return r
	}
	if r := run(0); r.Status != "SKIP" || r.Reason != "pre-adoption" {
		t.Errorf("no declaration: %+v", r)
	}
	artpathPlain(t, w.Root, ".claude/schemas")
	if r := run(0); r.Status != "SKIP" || r.Reason != "pre-adoption" {
		t.Errorf("a plain file named schemas: %+v", r)
	}
	if err := os.Remove(w.Root + "/.claude/schemas"); err != nil {
		t.Fatal(err)
	}
	here := replacedRoot(t)
	copyIn := func(dist string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(here, dist))
		if err != nil {
			t.Fatal(err)
		}
		at, ok := base.InLayout(base.Installed, dist)
		if !ok {
			t.Fatalf("%s is not installed", dist)
		}
		artpathPut(t, w.Root, at, string(data))
		return at
	}
	states := copyIn("core/schemas/pipeline-state-paths.json")
	if r := run(1); r.Values["skipped"] == "0" || !strings.Contains(r.Findings[0].Rule, "format-missing") {
		t.Errorf("only the state paths there: %v, %v", r.Values, r.Findings)
	}
	before := run(1).Values["skipped"]
	artpathPut(t, w.Root, "core/scripts/mine.txt", "x\n")
	if r := run(1); writefmtCount(r.Values["skipped"]) >= writefmtCount(before) {
		t.Errorf("a part of the distribution's own name: skipped %s, before %s", r.Values["skipped"], before)
	}
	if err := os.RemoveAll(filepath.Join(w.Root, "core")); err != nil {
		t.Fatal(err)
	}
	artpathPut(t, w.Root, "core", "x\n")
	if r := run(1); r.Values["skipped"] != before {
		t.Errorf("a plain file named core: skipped %s, before %s", r.Values["skipped"], before)
	}
	var last string
	for _, r := range writefmtRows {
		last = copyIn(r.In)
	}
	if r := run(0); strings.Contains(string(r.Printed), "UNDECLARED") {
		t.Errorf("each artifact is named without --report:\n%s", r.Printed)
	}
	schema, err := record.StatefileSchemaRead(w)
	if err != nil {
		t.Fatal(err)
	}
	kept := 0
	for _, e := range schema.Entries {
		if e.Inside && e.Tracked {
			kept++
		}
	}
	if r := run(0); kept == len(schema.Entries) || r.Values["population"] != strconv.Itoa(kept) {
		t.Errorf("%d entries, %d of them kept, population %s", len(schema.Entries), kept, r.Values["population"])
	}
	artpathShut(t, w.Root, states, func() { run(2) })
	artpathShut(t, w.Root, filepath.Dir(last), func() { run(2) })
	artpathShut(t, w.Root, "scripts", func() { run(2) })
	if r := run(0, "--report"); r.Values["skipped"] != "0" || !strings.Contains(string(r.Printed), "UNDECLARED") {
		t.Errorf("whole: %v\n%s", r.Values, r.Printed)
	}
	text, err := os.ReadFile(filepath.Join(w.Root, states))
	if err != nil {
		t.Fatal(err)
	}
	name := regexp.MustCompile(`UNDECLARED +([^ \n]+)`).FindStringSubmatch(string(run(0, "--report").Printed))[1]
	artpathPut(t, w.Root, states, strings.Replace(string(text), `"`+name+`"`, `"a\u2028`+name+`"`, 1))
	if r := run(0, "--report"); strings.Contains(string(r.Printed), "\u2028") || !strings.Contains(string(r.Printed), `UNDECLARED "a\u2028`+name) {
		t.Errorf("an artifact's name with a line end:\n%s", r.Printed)
	}
	artpathPut(t, w.Root, states, string(text))
	plain := w.Root
	w.Root += "\u2028b"
	w.Cwd = w.Root
	if err := os.Rename(plain, w.Root); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{states, filepath.Dir(last)} {
		artpathShut(t, w.Root, p, func() {
			if r := run(2); strings.Contains(string(r.PrintedErr), "\u2028") || !strings.Contains(string(r.PrintedErr), `\u2028b`) {
				t.Errorf("%s is shut below a root with a line end in its name: %s", p, r.PrintedErr)
			}
		})
	}
	if err := os.Rename(w.Root, plain); err != nil {
		t.Fatal(err)
	}
	w.Root, w.Cwd = plain, plain
	anchor := writefmtRows[len(writefmtRows)-1].Anchor
	artpathPut(t, w.Root, last, "\xff\n"+anchor+"\n") // a byte that is not UTF-8 beside the anchor changes nothing
	run(0)
	artpathPut(t, w.Root, last, anchor[:4]+"\xff"+anchor[4:]+"\n")
	if r := run(1); len(r.Findings) != 1 || r.Findings[0].Rule != "format-stale" {
		t.Errorf("an anchor with a byte that is not UTF-8 in it: %v", r.Findings)
	}
	artpathPut(t, w.Root, last, "nothing\n")
	if r := run(1); len(r.Findings) != 1 || r.Findings[0].Rule != "format-stale" {
		t.Errorf("an anchor gone: %v", r.Findings)
	}
	if err := os.Chmod(filepath.Join(w.Root, last), 0); err != nil {
		t.Fatal(err)
	}
	run(2)
	if err := os.Chmod(filepath.Join(w.Root, last), 0o644); err != nil {
		t.Fatal(err)
	}
	artpathPut(t, w.Root, states, "{}")
	if r := run(1); len(r.Findings) != 1 || r.Findings[0].Rule != "format-state-paths" {
		t.Errorf("a declaration of nothing: %v", r.Findings)
	}
	for _, args := range [][]string{{"--max-undeclared"}, {"--max-undeclared", ""}, {"--max-undeclared", "-1"}, {"--max-undeclared", "1x"}, {"--max-undeclared", "+99"}, {"--max-undeclared", "99999999999999999999"}, {"x"}} {
		run(2, args...)
	}
}
