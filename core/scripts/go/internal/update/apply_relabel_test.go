package update

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func TestApplyRelabelText(t *testing.T) {
	basetest.Beside(t)
	edit := func(line int, old, new string) applyRelabelEdit { return applyRelabelEdit{"x.md", line, old, new} }
	for _, c := range []struct {
		name, text string
		edits      []applyRelabelEdit
		want       string // "": refused
	}{
		{"a check", "a\n### 25. T\nb\n", []applyRelabelEdit{edit(2, "### 25. T", "### 25. [ext:my] T")}, "a\n### 25. [ext:my] T\nb\n"},
		{"a word and a dash", "## Check 7 — T", []applyRelabelEdit{edit(1, "## Check 7 — T", "## Check 7 — [ext:my] T")}, "## Check 7 — [ext:my] T"},
		{"a rule", "## Rule 29 -- T\n", []applyRelabelEdit{edit(1, "## Rule 29 -- T", "## Rule 29 [ext:my] -- T")}, "## Rule 29 [ext:my] -- T\n"},
		{"two in one file, the last first", "### 1. A\n### 2. B\n", []applyRelabelEdit{edit(2, "### 2. B", "### 2. [ext:m] B"), edit(1, "### 1. A", "### 1. [ext:m] A")},
			"### 1. [ext:m] A\n### 2. [ext:m] B\n"},
		{"text is literal", "### 25. a\\tb & \\n $1\n", []applyRelabelEdit{edit(1, "### 25. a\\tb & \\n $1", "### 25. [ext:a&b\\t] a\\tb & \\n $1")}, "### 25. [ext:a&b\\t] a\\tb & \\n $1\n"},
		{"a line end of two bytes", "### 25. T\r\nx\r\n", []applyRelabelEdit{edit(1, "### 25. T\r", "### 25. [ext:my] T\r")}, "### 25. [ext:my] T\r\nx\r\n"},
		{"the line end left out", "### 25. T\r\n", []applyRelabelEdit{edit(1, "### 25. T", "### 25. [ext:my] T")}, ""},
		{"another line", "### 25. T2\n", []applyRelabelEdit{edit(1, "### 25. T", "### 25. [ext:my] T")}, ""},
		{"labelled already", "### 25. [ext:my] T\n", []applyRelabelEdit{edit(1, "### 25. T", "### 25. [ext:my] T")}, ""},
		{"no such line", "### 25. T\n", []applyRelabelEdit{edit(3, "### 25. T", "### 25. [ext:my] T")}, ""},
		{"line nought", "### 25. T\n", []applyRelabelEdit{edit(0, "### 25. T", "### 25. [ext:my] T")}, ""},
		{"the number moves", "### 25. T\n", []applyRelabelEdit{edit(1, "### 25. T", "### 925. [ext:my] T")}, ""},
		{"the number moves by as much as a label", "### 25. T\n", []applyRelabelEdit{edit(1, "### 25. T", "### 26. [ext:my] T")}, ""},
		{"the title changes too", "### 25. T\n", []applyRelabelEdit{edit(1, "### 25. T", "### 25. [ext:my] U")}, ""},
		{"no label", "### 25. T\n", []applyRelabelEdit{edit(1, "### 25. T", "### 25. T")}, ""},
		{"an empty label", "### 25. T\n", []applyRelabelEdit{edit(1, "### 25. T", "### 25. [ext:] T")}, ""},
		{"a label that ends early", "### 25. T\n", []applyRelabelEdit{edit(1, "### 25. T", "### 25. [ext:a]b] T")}, ""},
		{"a label over two lines", "### 25. T\n", []applyRelabelEdit{edit(1, "### 25. T", "### 25. [ext:a\nb] T")}, ""},
		{"a label before the number", "### 25. T\n", []applyRelabelEdit{edit(1, "### 25. T", "### [ext:my] 25. T")}, ""},
		{"no heading of a number", "text 25. T\n", []applyRelabelEdit{edit(1, "text 25. T", "text 25. [ext:my] T")}, ""},
		{"one line twice", "### 25. T\n", []applyRelabelEdit{edit(1, "### 25. T", "### 25. [ext:my] T"), edit(1, "### 25. [ext:my] T", "### 25. [ext:a] [ext:my] T")}, ""},
		{"not UTF-8", "### 25. T\n\xff", []applyRelabelEdit{edit(1, "### 25. T", "### 25. [ext:my] T")}, ""},
		{"a NUL", "### 25. T\n\x00", []applyRelabelEdit{edit(1, "### 25. T", "### 25. [ext:my] T")}, ""},
	} {
		got, err := applyRelabelText(c.text, c.edits)
		if got != c.want || (err != nil) != (c.want == "") {
			t.Errorf("%s: %q, %v; want %q", c.name, got, err, c.want)
		}
	}
}

// applyLostWrites is a file system whose writes say they were made and were not.
type applyLostWrites struct{ base.FS }

func (applyLostWrites) WriteFile(string, []byte, uint32) error { return nil }

func TestApplyRelabelRun(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t, basetest.Installed())
	put := func(name, text string, mode os.FileMode) {
		t.Helper()
		if err := os.WriteFile(w.Root+"/"+name, []byte(text), mode); err != nil {
			t.Fatal(err)
		}
	}
	is := func(when, name, want string) {
		t.Helper()
		if got, _ := os.ReadFile(w.Root + "/" + name); string(got) != want {
			t.Errorf("%s: %s holds %q, want %q", when, name, got, want)
		}
	}
	put("a.md", "### 25. T\n", 0o755)
	put("b.md", "### 26. U\n", 0o644)
	one := applyRelabelEdit{"a.md", 1, "### 25. T", "### 25. [ext:my] T"}
	two := applyRelabelEdit{"b.md", 1, "### 26. U", "### 26. [ext:my] U"}
	gone := two
	gone.Old = "### 26. V"

	if r := applyRelabelRun(w, []applyRelabelEdit{one, two}, false, "FIX"); r.Exit != 1 ||
		!strings.Contains(c.Stdout(), "WORKLIST\trelabel\ta.md:1\t") || !strings.Contains(c.Stdout(), "Run `FIX`.") {
		t.Errorf("a dry run: exit %d\n%s", r.Exit, c.Stdout())
	}
	if r := applyRelabelRun(w, []applyRelabelEdit{one, gone}, true, "FIX"); r.Exit != 2 {
		t.Errorf("a heading that moved: exit %d", r.Exit)
	}
	is("after a refusal", "a.md", "### 25. T\n")
	if r := applyRelabelRun(w, []applyRelabelEdit{one, two}, true, "FIX"); r.Exit != 0 {
		t.Errorf("a write: exit %d\n%s", r.Exit, c.Stderr())
	}
	is("after the write", "a.md", "### 25. [ext:my] T\n")
	is("after the write", "b.md", "### 26. [ext:my] U\n")
	if st, err := os.Stat(w.Root + "/a.md"); err != nil || st.Mode().Perm() != 0o755 {
		t.Errorf("the mode is not kept: %v %v", st, err)
	}
	if r := applyRelabelRun(w, []applyRelabelEdit{one}, true, "FIX"); r.Exit != 2 {
		t.Errorf("the same edit again: exit %d", r.Exit)
	}
	is("after the same edit again", "a.md", "### 25. [ext:my] T\n")
	if r := applyRelabelRun(w, nil, true, "FIX"); r.Exit != 0 {
		t.Errorf("nothing to do: exit %d", r.Exit)
	}

	// A file that may not be written stops every write, and the pull before its first one.
	put("d.md", "### 25. T\n", 0o644)
	put("e.md", "### 26. U\n", 0o444)
	free, shut := one, two
	free.Entry, shut.Entry = "d.md", "e.md"
	if r := applyRelabelRun(w, []applyRelabelEdit{free, shut}, true, "FIX"); r.Exit != 2 {
		t.Errorf("a file that may not be written: exit %d", r.Exit)
	}
	is("beside a file that may not be written", "d.md", "### 25. T\n")
	pull := &applyPull{w: w}
	if err := pull.ready([]applyStep{{Kind: applyStepRelabel, Edits: []applyRelabelEdit{free, shut}}}); err == nil {
		t.Error("the pull goes on to its first write")
	}
	if err := pull.ready([]applyStep{{Kind: applyStepRelabel, Edits: []applyRelabelEdit{free}}}); err != nil {
		t.Errorf("a file that may be written: %v", err)
	}

	out := t.TempDir() + "/out.md"
	if err := os.WriteFile(out, []byte("### 25. T\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(out, w.Root+"/l.md"); err != nil {
		t.Fatal(err)
	}
	one.Entry = "l.md"
	if r := applyRelabelRun(w, []applyRelabelEdit{one}, true, "FIX"); r.Exit != 2 {
		t.Errorf("a link out of the project: exit %d", r.Exit)
	}
	if got, _ := os.ReadFile(out); string(got) != "### 25. T\n" {
		t.Errorf("a file outside the project was written: %q", got)
	}
	if err := os.Symlink("b.md", w.Root+"/in.md"); err != nil {
		t.Fatal(err)
	}
	again := applyRelabelEdit{"in.md", 1, "### 26. U", "### 26. [ext:in] U"}
	put("b.md", "### 26. U\n", 0o644)
	if r := applyRelabelRun(w, []applyRelabelEdit{again}, true, "FIX"); r.Exit != 0 {
		t.Errorf("a link in the project: exit %d\n%s", r.Exit, c.Stderr())
	}
	is("through a link", "b.md", "### 26. [ext:in] U\n")
	if to, err := os.Readlink(w.Root + "/in.md"); err != nil || to != "b.md" {
		t.Errorf("the link is not one any more: %q %v", to, err)
	}
	put("c.md", "### 26. U\n", 0o644)
	first, second := two, two
	first.Entry, second.Entry = "c.md", "./c.md"
	if r := applyRelabelRun(w, []applyRelabelEdit{first, second}, true, "FIX"); r.Exit != 2 || !strings.Contains(c.Stderr(), "it changed while") {
		t.Errorf("a file that changed after it was read: exit %d\n%s", r.Exit, c.Stderr())
	}
	put("c.md", "### 26. U\n", 0o644)
	lost := w
	lost.FS = base.FSOver(applyLostWrites{w.FS}, w.FS)
	if r := applyRelabelRun(lost, []applyRelabelEdit{first}, true, "FIX"); r.Exit != 2 || !strings.Contains(c.Stderr(), "does not read back") {
		t.Errorf("a write that is lost: exit %d\n%s", r.Exit, c.Stderr())
	}
	one.Entry = ""
	if r := applyRelabelRun(w, []applyRelabelEdit{one}, false, "FIX"); r.Exit != 2 {
		t.Errorf("no name: exit %d", r.Exit)
	}
}
