package shard_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/shard"
)

// citeNumberedFile is a file of n lines, each `line <i>`.
func citeNumberedFile(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	return b.String()
}

// citeTree seeds the files the show tests read, under the World's root.
func citeTree(t *testing.T, w base.World) {
	t.Helper()
	for rel, text := range map[string]string{
		"a.py":                     citeNumberedFile(20),
		"src/one/mod.py":           citeNumberedFile(5),
		"src/two/mod.py":           citeNumberedFile(5),
		"src/only.py":              "first\nsecond\nlast with no newline",
		"notes/plan.md":            "intro\nthe quoted words stand here\nand twice twice\nend\n",
		"notes/dup.md":             "x\n",
		"other/dup.md":             "x\n",
		".git/hidden/secret.py":    "in the repository's own directory\n",
		"node_modules/pkg/dep.py":  "a dependency\n",
		"deep/node_modules/dep.py": "a dependency\n",
	} {
		citePut(t, w.Root, rel, text)
	}
}

func citeShow(t *testing.T, w base.World, in shard.CiteShowInput) (shard.CiteShowResult, string) {
	t.Helper()
	r, err := shard.CiteShow(w, in)
	if err != nil {
		t.Fatalf("CiteShow: %v", err)
	}
	return r, string(shard.CiteShowText(r))
}

func citeCounts(r shard.CiteShowResult) [4]int {
	return [4]int{r.Examined, r.Printed, r.Unresolved, r.NoSpanNotShown}
}

// Must-not 11, 12, 13, 14: a findings file with every kind of cite, read whole.
func TestCiteShowFindingsFile(t *testing.T) {
	w, _ := basetest.World(t)
	citeTree(t, w)
	citePut(t, w.Root, "work/findings.md", strings.Join([]string{
		"### F-1 first",
		"Evidence: a.py:2-3 and `src/only.py:3`, then `only.py:1`.",
		"`mod.py:1` is two files, `gone.py:4` is none, `a.py:20-21` passes the end, `a.py:0` starts below 1,",
		"`a.py:5-4` runs backwards, `a.py:99999999999999999999` is no number, `secret.py:1` and `dep.py:1` are not searched.",
		"quote: plan: the quoted words",
		"  - quote: plan: twice",
		"quote: plan: never written",
		"quote: dup: x",
		"quote: nostem: x",
		"quote: notes/plan: the quoted words",
		"quote: just a span",
	}, "\n")+"\n")
	r, text := citeShow(t, w, shard.CiteShowInput{FindingsPath: "work/findings.md"})
	root := w.Root
	want := strings.Join([]string{
		"CITE src/only.py:3",
		"3: last with no newline",
		"CITE only.py:1",
		"1: first",
		"CITE a.py:2-3",
		"2: line 2",
		"3: line 3",
		"UNRESOLVED mod.py:1 ambiguous (2 files end in it)",
		"UNRESOLVED gone.py:4 absent",
		"UNRESOLVED a.py:20-21 out of range (" + root + "/a.py has 20 lines)",
		"UNRESOLVED a.py:0 out of range (" + root + "/a.py has 20 lines)",
		"UNRESOLVED a.py:5-4 out of range (" + root + "/a.py has 20 lines)",
		"UNRESOLVED a.py:99999999999999999999 out of range (" + root + "/a.py has 20 lines)",
		"UNRESOLVED secret.py:1 absent",
		"UNRESOLVED dep.py:1 absent",
		"CITE plan.md:2",
		"2: the quoted words stand here",
		"UNRESOLVED quote:plan quote found 2 times in plan.md (must be exactly once)",
		"UNRESOLVED quote:plan quote found 0 times in plan.md (must be exactly once)",
		"UNRESOLVED quote:dup ambiguous stem (2 files named dup.md under " + root + ")",
		"UNRESOLVED quote:nostem no stem file nostem.md under " + root,
		"UNRESOLVED quote:notes/plan no stem file notes/plan.md under " + root,
		"UNRESOLVED quote:just a span no `<stem>: <span>` form",
		"show-cites: 18 examined, 4 printed, 14 unresolved, 0 no-span not shown",
	}, "\n") + "\n"
	if text != want {
		t.Errorf("text:\n got:\n%s\nwant:\n%s", text, want)
	}
	// must-not 17: each shown item names the file its lines were read from
	for _, it := range r.Items {
		if it.State != shard.CiteShown {
			if it.File != "" || len(it.Lines) != 0 {
				t.Errorf("%s is not shown and carries a file or lines: %+v", it.Cite, it)
			}
			continue
		}
		data, err := os.ReadFile(it.File)
		if err != nil {
			t.Errorf("%s: its file %q: %v", it.Cite, it.File, err)
			continue
		}
		lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
		for _, l := range it.Lines {
			if l.N < 1 || l.N > len(lines) || lines[l.N-1] != l.Text {
				t.Errorf("%s: line %d %q is not line %d of %s", it.Cite, l.N, l.Text, l.N, it.File)
			}
		}
	}
}

// The context is clipped at the file's first and last line.
func TestCiteShowContext(t *testing.T) {
	w, _ := basetest.World(t)
	citeTree(t, w)
	_, text := citeShow(t, w, shard.CiteShowInput{Cites: []string{"a.py:2,a.py:19-20", "notes/plan.md:3"}, Context: 2})
	want := "CITE a.py:2\n1: line 1\n2: line 2\n3: line 3\n4: line 4\n" +
		"CITE a.py:19-20\n17: line 17\n18: line 18\n19: line 19\n20: line 20\n" +
		"CITE notes/plan.md:3\n1: intro\n2: the quoted words stand here\n3: and twice twice\n4: end\n" +
		"show-cites: 3 examined, 3 printed, 0 unresolved, 0 no-span not shown\n"
	if text != want {
		t.Errorf("got:\n%s\nwant:\n%s", text, want)
	}
}

// Ruling 5 and must-not 11, 12: a cited path with no line. The line it stands on in the findings text is never
// taken for a line of the file.
func TestCiteShowPathWithNoSpan(t *testing.T) {
	w, _ := basetest.World(t)
	citeTree(t, w)
	pad := strings.Repeat("filler\n", 11)
	t.Run("one file: shown with no lines", func(t *testing.T) {
		citePut(t, w.Root, "work/f1.md", pad+"see `a.py` here\n")
		r, text := citeShow(t, w, shard.CiteShowInput{FindingsPath: "work/f1.md"})
		if text != "CITE a.py\nshow-cites: 1 examined, 1 printed, 0 unresolved, 0 no-span not shown\n" {
			t.Errorf("text:\n%s", text)
		}
		if strings.Contains(text, "a.py:12") || strings.Contains(text, "12:") {
			t.Errorf("the line of the findings text was taken for a line of the file:\n%s", text)
		}
		it := r.Items[0]
		if !it.NoSpan || it.State != shard.CiteShown || it.File != w.Root+"/a.py" || it.A != 0 || len(it.Lines) != 0 {
			t.Errorf("item: %+v", it)
		}
	})
	t.Run("the nearest case with a line is shown with it", func(t *testing.T) {
		citePut(t, w.Root, "work/f2.md", pad+"see `a.py:12` here\n")
		_, text := citeShow(t, w, shard.CiteShowInput{FindingsPath: "work/f2.md"})
		if text != "CITE a.py:12\n12: line 12\nshow-cites: 1 examined, 1 printed, 0 unresolved, 0 no-span not shown\n" {
			t.Errorf("text:\n%s", text)
		}
	})
	t.Run("no file: returned, not printed, counted apart", func(t *testing.T) {
		citePut(t, w.Root, "work/f3.md", "this and/or that is prose: `and/or`\n")
		r, text := citeShow(t, w, shard.CiteShowInput{FindingsPath: "work/f3.md"})
		if text != "show-cites: 0 examined, 0 printed, 0 unresolved, 1 no-span not shown\n" {
			t.Errorf("text:\n%s", text)
		}
		if len(r.Items) != 1 || r.Items[0].Cite != "and/or" || r.Items[0].State != shard.CiteNoSpanNotShown ||
			!r.Items[0].NoSpan || r.Items[0].Reason != "absent" {
			t.Errorf("items: %+v", r.Items)
		}
	})
	t.Run("two files: returned, not printed, counted apart", func(t *testing.T) {
		citePut(t, w.Root, "work/f4.md", "`mod.py` and with a line `mod.py:2`\n")
		r, text := citeShow(t, w, shard.CiteShowInput{FindingsPath: "work/f4.md"})
		if text != "UNRESOLVED mod.py:2 ambiguous (2 files end in it)\nshow-cites: 1 examined, 0 printed, 1 unresolved, 1 no-span not shown\n" {
			t.Errorf("text:\n%s", text)
		}
		if citeCounts(r) != [4]int{1, 0, 1, 1} || r.Items[0].Reason != "ambiguous (2 files end in it)" {
			t.Errorf("result: %+v", r)
		}
	})
	t.Run("a directory is no file", func(t *testing.T) {
		r, _ := citeShow(t, w, shard.CiteShowInput{Cites: []string{"src/one"}})
		if citeCounts(r) != [4]int{0, 0, 0, 1} {
			t.Errorf("result: %+v", r)
		}
	})
}

// Must-not 15: one finding of a file; a finding that is not there is one UNRESOLVED and no error.
func TestCiteShowFinding(t *testing.T) {
	w, _ := basetest.World(t)
	citeTree(t, w)
	citePut(t, w.Root, "work/f.md", "### F-10 ten\n`a.py:10`\n### F-1 one\n`a.py:1`\n## after\n`a.py:3`\n")
	_, text := citeShow(t, w, shard.CiteShowInput{FindingsPath: "work/f.md", Finding: "F-1"})
	if text != "CITE a.py:1\n1: line 1\nshow-cites: 1 examined, 1 printed, 0 unresolved, 0 no-span not shown\n" {
		t.Errorf("F-1:\n%s", text)
	}
	_, text = citeShow(t, w, shard.CiteShowInput{FindingsPath: "work/f.md", Finding: "F-10"})
	if text != "CITE a.py:10\n10: line 10\nshow-cites: 1 examined, 1 printed, 0 unresolved, 0 no-span not shown\n" {
		t.Errorf("F-10:\n%s", text)
	}
	r, text := citeShow(t, w, shard.CiteShowInput{FindingsPath: "work/f.md", Finding: "F-2"})
	if text != "UNRESOLVED F-2 no such finding heading in work/f.md\nshow-cites: 1 examined, 0 printed, 1 unresolved, 0 no-span not shown\n" {
		t.Errorf("F-2:\n%s", text)
	}
	if len(r.Items) != 1 || r.Items[0].Kind != shard.CiteKindFinding {
		t.Errorf("F-2 items: %+v", r.Items)
	}
	citePut(t, w.Root, "work/g\nCITE forged.md", "### F-1 one\n")
	_, text = citeShow(t, w, shard.CiteShowInput{FindingsPath: "work/g\nCITE forged.md", Finding: "F-2"})
	if strings.Contains(text, "\nCITE") || !strings.Contains(text, `work/g\nCITE forged.md`) {
		t.Errorf("a findings file with a line end in its name:\n%s", text)
	}
}

// Must-not 16: what no answer can be made for is an error, never an answer.
func TestCiteShowErrors(t *testing.T) {
	w, _ := basetest.World(t)
	citeTree(t, w)
	citePut(t, w.Root, "work/f.md", "`a.py:1`\n")
	citePut(t, w.Root, "work/locked.md", "`a.py:1`\n")
	if err := os.Chmod(filepath.Join(w.Root, "work/locked.md"), 0o000); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		in   shard.CiteShowInput
		want string
	}{
		{"a missing findings file", shard.CiteShowInput{FindingsPath: "work/none.md"}, "cannot read findings file: work/none.md"},
		{"a directory as findings file", shard.CiteShowInput{FindingsPath: "work"}, "cannot read findings file: work"},
		{"a root that is a file", shard.CiteShowInput{FindingsPath: "work/f.md", Root: "a.py"}, "the root is not a directory: a.py"},
		{"a root that is not there", shard.CiteShowInput{FindingsPath: "work/f.md", Root: "nowhere"}, "the root is not a directory: nowhere"},
		{"a subject directory that is a file", shard.CiteShowInput{FindingsPath: "work/f.md", SubjectDir: "a.py"}, "the subject directory is not a directory: a.py"},
		{"no input", shard.CiteShowInput{}, "a findings file or a list of cites is needed"},
		{"a finding that is no id", shard.CiteShowInput{FindingsPath: "work/f.md", Finding: "F-1x"}, "F-<digits>"},
		{"a context below zero", shard.CiteShowInput{FindingsPath: "work/f.md", Context: -1}, "the context"},
	}
	if os.Getuid() != 0 {
		cases = append(cases, struct {
			name string
			in   shard.CiteShowInput
			want string
		}{"an unreadable findings file", shard.CiteShowInput{FindingsPath: "work/locked.md"}, "cannot read findings file: work/locked.md"})
	}
	for _, c := range cases {
		r, err := shard.CiteShow(w, c.in)
		if err == nil || !strings.Contains(err.Error(), c.want) || len(r.Items) != 0 {
			t.Errorf("%s: err %v, items %d; want an error holding %q", c.name, err, len(r.Items), c.want)
		}
	}
	// the nearest quiet case: the same file with a root and a subject directory that are directories
	if _, err := shard.CiteShow(w, shard.CiteShowInput{FindingsPath: "work/f.md", Root: ".", SubjectDir: "notes"}); err != nil {
		t.Errorf("a good input was refused: %v", err)
	}
}

// The root defaults to where the caller stands, the subject directory to the root; each can be given.
func TestCiteShowRoots(t *testing.T) {
	w, _ := basetest.World(t, basetest.In("src"))
	citeTree(t, w)
	_, text := citeShow(t, w, shard.CiteShowInput{Cites: []string{"one/mod.py:1", "a.py:1"}})
	if text != "CITE one/mod.py:1\n1: line 1\nUNRESOLVED a.py:1 absent\nshow-cites: 2 examined, 1 printed, 1 unresolved, 0 no-span not shown\n" {
		t.Errorf("standing in src:\n%s", text)
	}
	r, text := citeShow(t, w, shard.CiteShowInput{Cites: []string{"a.py:1"}, Root: w.Root})
	if text != "CITE a.py:1\n1: line 1\nshow-cites: 1 examined, 1 printed, 0 unresolved, 0 no-span not shown\n" || r.Items[0].File != w.Root+"/a.py" {
		t.Errorf("root given:\n%s%+v", text, r.Items)
	}
	citePut(t, w.Root, "work/q.md", "quote: dup: x\n")
	_, text = citeShow(t, w, shard.CiteShowInput{FindingsPath: w.Root + "/work/q.md", Root: w.Root, SubjectDir: w.Root + "/notes"})
	if text != "CITE dup.md:1\n1: x\nshow-cites: 1 examined, 1 printed, 0 unresolved, 0 no-span not shown\n" {
		t.Errorf("subject directory given:\n%s", text)
	}
}

// Must-not 17, 18 and the ruling on links: an exact cited path follows a link and the item carries the link's
// own path; the walk follows no directory link and matches no file link.
func TestCiteShowLinks(t *testing.T) {
	w, _ := basetest.World(t)
	citeTree(t, w)
	outside := filepath.Join(filepath.Dir(w.Root), filepath.Base(w.Root)+"-outside")
	t.Cleanup(func() { os.RemoveAll(outside) })
	citePut(t, outside, "kept/away.py", "outside line 1\noutside line 2\n")
	link := func(target, rel string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(w.Root, rel)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(w.Root, rel)); err != nil {
			t.Fatal(err)
		}
	}
	link(filepath.Join(outside, "kept/away.py"), "links/file.py")
	link(filepath.Join(outside, "kept"), "links/dir")
	link("..", "links/loop")
	link(filepath.Join(w.Root, "src/only.py"), "links/inside.py")

	r, text := citeShow(t, w, shard.CiteShowInput{Cites: []string{"links/file.py:2"}})
	if text != "CITE links/file.py:2\n2: outside line 2\nshow-cites: 1 examined, 1 printed, 0 unresolved, 0 no-span not shown\n" {
		t.Errorf("an exact path that is a link:\n%s", text)
	}
	if r.Items[0].File != w.Root+"/links/file.py" {
		t.Errorf("the item carries %q, want the link's own path", r.Items[0].File)
	}
	for _, c := range []struct{ cite, want string }{
		{"file.py:1", "UNRESOLVED file.py:1 absent\n"},     // a file link is not matched by its trailing components
		{"away.py:1", "UNRESOLVED away.py:1 absent\n"},     // a directory link is not followed out of the root
		{"inside.py:1", "UNRESOLVED inside.py:1 absent\n"}, // nor is a file link to a file inside
		{"only.py:1", "CITE only.py:1\n1: first\n"},        // the link beside it and the loop do not make the real file ambiguous
	} {
		_, text := citeShow(t, w, shard.CiteShowInput{Cites: []string{c.cite}})
		if !strings.HasPrefix(text, c.want) {
			t.Errorf("%s:\n%s", c.cite, text)
		}
	}
}

// An untracked copy counts, and so does a nested worktree's: a cite they duplicate is ambiguous.
func TestCiteShowDuplicates(t *testing.T) {
	w, _ := basetest.World(t)
	citeTree(t, w)
	_, text := citeShow(t, w, shard.CiteShowInput{Cites: []string{"only.py:1"}})
	if !strings.HasPrefix(text, "CITE only.py:1\n") {
		t.Fatalf("before the copy:\n%s", text)
	}
	citePut(t, w.Root, "nested/tree/src/only.py", "a copy\n")
	citePut(t, w.Root, "nested/tree/.git", "gitdir: elsewhere\n")
	_, text = citeShow(t, w, shard.CiteShowInput{Cites: []string{"only.py:1", "src/only.py:1"}})
	if text != "UNRESOLVED only.py:1 ambiguous (2 files end in it)\nCITE src/only.py:1\n1: first\n"+
		"show-cites: 2 examined, 1 printed, 1 unresolved, 0 no-span not shown\n" {
		t.Errorf("after the copy:\n%s", text)
	}
}

// Must-not 19: a directory that cannot be read never makes a cite read absent, or an ambiguous one unique.
func TestCiteShowUnreadableDirectory(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("the super-user reads every directory")
	}
	w, _ := basetest.World(t)
	citeTree(t, w)
	citePut(t, w.Root, "locked/mod.py", "hidden\n")
	citePut(t, w.Root, "locked/plan.md", "hidden\n")
	dir := filepath.Join(w.Root, "locked")
	if err := os.Chmod(dir, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	citePut(t, w.Root, "work/f.md", "`gone.py:1` `only.py:1` `mod.py:1` `src/only.py:1` `gone.py`\nquote: plan: the quoted words\n")
	_, text := citeShow(t, w, shard.CiteShowInput{FindingsPath: "work/f.md"})
	want := "UNRESOLVED gone.py:1 cannot tell (directory locked cannot be read)\n" +
		"UNRESOLVED only.py:1 cannot tell (directory locked cannot be read)\n" +
		"UNRESOLVED mod.py:1 ambiguous (2 files end in it)\n" +
		"CITE src/only.py:1\n1: first\n" +
		"UNRESOLVED quote:plan cannot tell (directory locked cannot be read)\n" +
		"show-cites: 5 examined, 1 printed, 4 unresolved, 1 no-span not shown\n"
	if text != want {
		t.Errorf("got:\n%s\nwant:\n%s", text, want)
	}
	// the nearest quiet case: the directory readable again, the same cites answer from what is there
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	_, text = citeShow(t, w, shard.CiteShowInput{Cites: []string{"gone.py:1", "only.py:1"}})
	if text != "UNRESOLVED gone.py:1 absent\nCITE only.py:1\n1: first\nshow-cites: 2 examined, 1 printed, 1 unresolved, 0 no-span not shown\n" {
		t.Errorf("readable again:\n%s", text)
	}
}

// A file that cannot be read is a reason, never an empty answer.
func TestCiteShowUnreadableFile(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("the super-user reads every file")
	}
	w, _ := basetest.World(t)
	citeTree(t, w)
	if err := os.Chmod(filepath.Join(w.Root, "a.py"), 0o000); err != nil {
		t.Fatal(err)
	}
	_, text := citeShow(t, w, shard.CiteShowInput{Cites: []string{"a.py:1"}})
	if text != "UNRESOLVED a.py:1 cannot be read ("+w.Root+"/a.py)\nshow-cites: 1 examined, 0 printed, 1 unresolved, 0 no-span not shown\n" {
		t.Errorf("got:\n%s", text)
	}
}

// The show function prints the lines the shell program printed (recorded in testdata/answers, without what it printed
// as errors) for cites that carry a span and for quotes, whole file, one finding, and with context. Left out, because the answer changed on purpose: a
// path with no span, a word with no dot that ends in the letters of an extension, a stem holding a pattern
// character, a span written with a leading zero (the shell reads `010` as eight and stops on `08`) or too
// large for a number (the shell prints a CITE with no lines), a quote that overlaps itself (the shell counts
// one). The Go last line carries a fourth count the shell's has not; it is 0 here and cut off.
func TestCiteShowAgreesWithTheShell(t *testing.T) {
	w, _ := basetest.World(t)
	citeTree(t, w)
	findings := strings.Join([]string{
		"### F-10 the later one first",
		"Evidence: `a.py:7-8`.",
		"### F-1 first",
		"Evidence: a.py:2-3 and `src/only.py:3`, then `only.py:1`.",
		"`mod.py:1` is two files, `gone.py:4` is none, `a.py:20-21` passes the end, `a.py:1` and `a.py:20` are the ends.",
		"`a.py/:3` is closed with a slash and names no file; `src//only.py:2` and `src/./only.py:1` are spelled long.",
		"`one/mod.py:2` is found by the walk, `one//mod.py:1` and `one/./mod.py:2` are not.",
		"quote: plan: the quoted words",
		"  - quote: plan: twice",
		"quote: plan: never written",
		"quote: dup: x",
		"quote: nostem: x",
		"quote: just a span",
		"## the next section",
		"`a.py:12`",
	}, "\n") + "\n"
	citePut(t, w.Root, "work/findings.md", findings)
	calls := basetest.Kept(t, 5).Calls(t, "{ROOT}", w.Root)
	ask := func(args ...string) basetest.KeptAnswer {
		t.Helper()
		return calls.Answer(append(args, findings)...)
	}
	for _, c := range []struct {
		args []string
		in   shard.CiteShowInput
	}{
		{nil, shard.CiteShowInput{}},
		{[]string{"--finding", "F-1"}, shard.CiteShowInput{Finding: "F-1"}},
		{[]string{"--finding", "F-10", "--context", "2"}, shard.CiteShowInput{Finding: "F-10", Context: 2}},
		{[]string{"--finding", "F-7"}, shard.CiteShowInput{Finding: "F-7"}},
		{[]string{"--context", "30", "--subject-dir", "notes"}, shard.CiteShowInput{Context: 30, SubjectDir: "notes"}},
	} {
		sh := ask(append([]string{"work/findings.md", "--root", "."}, c.args...)...)
		c.in.FindingsPath = "work/findings.md"
		c.in.Root = "."
		r, err := shard.CiteShow(w, c.in)
		if err != nil {
			t.Fatalf("%q: %v", c.args, err)
		}
		const tail = ", 0 no-span not shown\n"
		got := string(shard.CiteShowText(r))
		if !strings.HasSuffix(got, tail) {
			t.Fatalf("%q: the last line has no fourth count of 0:\n%s", c.args, got)
		}
		got = strings.TrimSuffix(got, tail) + "\n"
		if sh.Exit != 0 || got != sh.Out {
			t.Errorf("%q differs\n-- go\n%s\n-- shell, exit %d\n%s", c.args, got, sh.Exit, sh.Out)
		}
		if !strings.Contains(sh.Out, "show-cites: ") {
			t.Errorf("%q: the shell printed no last line: the comparison compared nothing", c.args)
		}
	}
}

// Must-not 17 (tip reading D1, D2, F2, F3): the file an item names carries no doubled slash and no dot
// component, and is a path whose every component its directory lists, so a caller that withholds by that
// path is not passed by a long spelling, or by another letter case on a disk that ignores case (there the
// cite is absent; on a disk that tells case apart it is absent anyway). A path closed with a slash is no
// file. The walk takes the cite as written: a long spelling that is not an exact path is absent.
func TestCiteShowSpellings(t *testing.T) {
	w, _ := basetest.World(t)
	citeTree(t, w)
	for _, c := range []struct{ cite, file, text string }{
		{"src/only.py:1", "/src/only.py", "CITE src/only.py:1\n1: first\n"}, // the plain spelling
		{"src//only.py:1", "/src/only.py", "CITE src//only.py:1\n1: first\n"},
		{"src/./only.py:1", "/src/only.py", "CITE src/./only.py:1\n1: first\n"},
		{"src/only.py/:1", "", "UNRESOLVED src/only.py/:1 absent\n"},
		{"only.py/:1", "", "UNRESOLVED only.py/:1 absent\n"},
		{"SRC/only.py:1", "", "UNRESOLVED SRC/only.py:1 absent\n"},
		{"src/Only.py:1", "", "UNRESOLVED src/Only.py:1 absent\n"},
		{"one/mod.py:1", "/src/one/mod.py", "CITE one/mod.py:1\n1: line 1\n"}, // the walk, plain
		{"one//mod.py:1", "", "UNRESOLVED one//mod.py:1 absent\n"},
		{"one/./mod.py:1", "", "UNRESOLVED one/./mod.py:1 absent\n"},
	} {
		r, text := citeShow(t, w, shard.CiteShowInput{Cites: []string{c.cite}})
		want := ""
		if c.file != "" {
			want = w.Root + c.file
		}
		if !strings.HasPrefix(text, c.text) || len(r.Items) != 1 {
			t.Errorf("%s: %d items\n%s", c.cite, len(r.Items), text)
		} else if r.Items[0].File != want {
			t.Errorf("%s: file %q, want %q", c.cite, r.Items[0].File, want)
		}
	}
}

// Must-not 12 (tip reading D5): a written-out cite that is no cited path is named, never passed over.
func TestCiteShowCitesList(t *testing.T) {
	w, _ := basetest.World(t)
	citeTree(t, w)
	r, text := citeShow(t, w, shard.CiteShowInput{Cites: []string{"a.py:1, a.py:2\nMakefile:3", "/etc/hosts:1,two words:1",
		"a.py:4 a.py:5", "a.py:6`a.py:7", "`a.py:8`"}})
	want := "CITE a.py:1\n1: line 1\nCITE a.py:2\n2: line 2\n" +
		"UNRESOLVED Makefile:3 not a cited path\nUNRESOLVED /etc/hosts:1 not a cited path\nUNRESOLVED two words:1 not a cited path\n" +
		"UNRESOLVED a.py:4 a.py:5 not a cited path\nUNRESOLVED a.py:6`a.py:7 not a cited path\nCITE a.py:8\n8: line 8\n" +
		"show-cites: 8 examined, 3 printed, 5 unresolved, 0 no-span not shown\n"
	if text != want || citeCounts(r) != [4]int{8, 3, 5, 0} {
		t.Errorf("got:\n%s", text)
	}
	if _, err := shard.CiteShow(w, shard.CiteShowInput{Cites: []string{"", " , "}}); err == nil {
		t.Errorf("a list with no cite in it was answered")
	}
}

// Must-not 19 (tip reading D3): a cited path under a directory the walk never enters, which cannot be read,
// is "cannot tell"; the same cite with the directory readable is shown; one through a file is absent.
func TestCiteShowUnreadableOutsideTheWalk(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("the super-user reads every directory")
	}
	w, _ := basetest.World(t)
	citeTree(t, w)
	dir := filepath.Join(w.Root, "node_modules/pkg")
	cites := []string{"node_modules/pkg/dep.py:1", "a.py/x.py:1"}
	_, text := citeShow(t, w, shard.CiteShowInput{Cites: cites})
	if text != "CITE node_modules/pkg/dep.py:1\n1: a dependency\nUNRESOLVED a.py/x.py:1 absent\nshow-cites: 2 examined, 1 printed, 1 unresolved, 0 no-span not shown\n" {
		t.Fatalf("readable:\n%s", text)
	}
	if err := os.Chmod(dir, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	_, text = citeShow(t, w, shard.CiteShowInput{Cites: cites})
	if text != "UNRESOLVED node_modules/pkg/dep.py:1 cannot tell ("+w.Root+"/node_modules/pkg cannot be read)\n"+
		"UNRESOLVED a.py/x.py:1 absent\nshow-cites: 2 examined, 0 printed, 2 unresolved, 0 no-span not shown\n" {
		t.Errorf("unreadable:\n%s", text)
	}
}
