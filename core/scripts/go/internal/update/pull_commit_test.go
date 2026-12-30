package update

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// pullRig is one project through a deliver: what HEAD holds, the operator's edits, the snapshot, the pull's writes.
type pullRig struct {
	t *testing.T
	w base.World
	p Proj
	r string
}

func openPullRig(t *testing.T) pullRig {
	t.Helper()
	w, _ := basetest.WorldToChange(t, basetest.OnlyThisTest, basetest.Installed())
	run := w.Run
	env := []string{"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid",
		"GIT_CONFIG_COUNT=3", "GIT_CONFIG_KEY_0=filter.up.clean", "GIT_CONFIG_VALUE_0=tr a-z A-Z",
		"GIT_CONFIG_KEY_1=filter.bad.clean", "GIT_CONFIG_VALUE_1=false", "GIT_CONFIG_KEY_2=filter.bad.required", "GIT_CONFIG_VALUE_2=true"}
	w.Run = func(c base.Cmd) base.Out {
		c.Env = append(append([]string(nil), env...), c.Env...)
		return run(c)
	}
	p, err := ProjOpen(w, w.Root)
	must(t, err)
	return pullRig{t, w, p, p.Root()}
}

func (g pullRig) git(args ...string) string { g.t.Helper(); return git(g.t, g.w, g.r, args...) }

// lay puts what is at a path: "" nothing, "->to" a link, "x:text" an executable.
func (g pullRig) lay(path, text string) {
	g.t.Helper()
	at := filepath.Join(g.r, path)
	must(g.t, os.RemoveAll(at))
	to, link := strings.CutPrefix(text, "->")
	body, exec := strings.CutPrefix(text, "x:")
	switch {
	case text == "":
	case link:
		must(g.t, os.MkdirAll(filepath.Dir(at), 0o755))
		must(g.t, os.Symlink(to, at))
	default:
		put(g.t, g.r, path, body)
		if exec {
			must(g.t, os.Chmod(at, 0o755))
		}
	}
}

func (g pullRig) commitAll() {
	g.t.Helper()
	g.git("add", "-A")
	g.git("commit", "-qm", "one")
}

// status is the changed paths; with store, what each file holds is stored, as the snapshot's writer does.
func (g pullRig) status(store bool) []pullStatusRow {
	g.t.Helper()
	rows, err := pullStatusParse([]byte(g.git("status", "--porcelain=v1", "-z", "--untracked-files=all")), []byte(g.git("ls-files", "-s", "-z")))
	must(g.t, err)
	for i, r := range rows {
		info, there, err := g.p.Lstat(r.Path)
		must(g.t, err)
		if store && there && info.IsRegular && r.XY != "??" {
			data, _, err := g.p.Read(r.Path)
			must(g.t, err)
			rows[i].Work, err = ovrStore(g.p, data)
			must(g.t, err)
		}
	}
	return rows
}

func (g pullRig) snapshot() *pullSnapshot {
	return &pullSnapshot{Version: "2", Theirs: "t", Run: "r", Rows: g.status(true)}
}

// ask is the merge of everything that is changed now, each path named by the pull.
func (g pullRig) ask(snap *pullSnapshot, whole ...string) pullMergeIn {
	rows := g.status(false)
	return pullMergeIn{Snapshot: snap, Take: rows, Keep: pullPaths(rows), Whole: whole}
}

func (g pullRig) stage(in pullMergeIn) (pullStaged, pullMerged) {
	g.t.Helper()
	m, err := pullMerge(g.p, in)
	must(g.t, err)
	if len(m.Refused) > 0 {
		g.t.Fatalf("refused: %v", m.Refused)
	}
	s, err := pullStage(g.p, g.r+"/.git", in.Take, m.Entries)
	must(g.t, err)
	return s, m
}

// entry is lay's text as git holds it.
func entry(path, text string) pullEntry {
	if to, link := strings.CutPrefix(text, "->"); link {
		return pullEntry{path, "120000", projBlobID([]byte(to))}
	}
	if body, exec := strings.CutPrefix(text, "x:"); exec {
		return pullEntry{path, "100755", projBlobID([]byte(body))}
	}
	if text == "" {
		return pullEntry{}
	}
	return pullEntry{path, "100644", projBlobID([]byte(text))}
}

// The lines a case is made of: H as committed, O the operator's edit, P the pull's, S another edit of the
// operator's, C the pull's line changed another way, X the operator's line changed by the pull.
func pullText(what string) string {
	two, five, nine := "two", "five", "nine"
	for _, c := range what {
		switch c {
		case 'O':
			two = "two of mine"
		case 'X':
			two = "two of the pull"
		case 'S':
			five = "five of mine"
		case 'P':
			nine = "nine of the pull"
		case 'C':
			nine = "nine of mine"
		}
	}
	return "one\n" + two + "\nthree\nfour\n" + five + "\nsix\nseven\neight\n" + nine + "\nten\n"
}

// All in one commit: what it holds of each file, what the index keeps, and nothing of the operator's in it.
func TestPullDeliverCommitsThePullsSide(t *testing.T) {
	basetest.Beside(t)
	g := openPullRig(t)
	x := pullText
	crlf := func(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }
	cut := func(s string) string { return strings.TrimSuffix(s, "\n") }
	const same = "as committed" // the index follows the commit
	rows := []struct {
		path, head    string
		staged, mine  string // the operator's: in the index (same: not staged), then in the work tree
		now           string // after the pull
		commit, index string
	}{
		{"beside", x("H"), same, x("O"), x("OP"), x("P"), same},
		{"a b", x("H"), same, x("O"), x("OP"), x("P"), same},
		{"a\tb", x("H"), same, x("O"), x("OP"), x("P"), same},
		{"a\nb", x("H"), same, x("O"), x("OP"), x("P"), same},
		{"é\u00a0ü", x("H"), same, x("O"), x("OP"), x("P"), same},
		{"-a", x("H"), same, x("O"), x("OP"), x("P"), same},
		{":a", x("H"), same, x("O"), x("OP"), x("P"), same},
		{`"a"`, x("H"), same, x("O"), x("OP"), x("P"), same},
		{"mine alone", x("H"), same, x("O"), x("O"), x("H"), same},
		{"not changed before", x("H"), same, x("H"), x("P"), x("P"), same},
		{"not UTF-8", "\xff\xfe\n" + x("H"), same, "\xff\xfe\n" + x("O"), "\xff\xfe\n" + x("OP"), "\xff\xfe\n" + x("P"), same},
		{"no line end", cut(x("H")), same, cut(x("O")), cut(x("OP")), cut(x("P")), same},
		{"executable", "x:" + x("H"), same, "x:" + x("O"), "x:" + x("OP"), "x:" + x("P"), same},
		{"staged", x("H"), x("S"), x("SO"), x("SOP"), x("P"), x("SP")},
		{"staged, all of it", x("H"), x("O"), x("O"), x("OP"), x("P"), x("OP")},
		{"staged mode", x("H"), "x:" + x("H"), "x:" + x("O"), "x:" + x("OP"), x("P"), "x:" + x("P")},
		{"staged over the pull's line", x("H"), x("C"), x("O"), x("OP"), x("P"), x("C")},
		{"staged removal", x("H"), "", x("O"), x("OP"), x("P"), ""},
		{"staged, mine alone", x("H"), x("S"), x("SO"), x("SO"), x("H"), x("S")},
		{"a.crlf", crlf(x("H")), same, crlf(x("O")), crlf(x("OP")), x("P"), same},
		{"b.crlf", crlf(x("H")), same, crlf(x("O")), x("OP"), x("P"), same},
		{"a.up", x("H"), same, x("O"), x("OP"), strings.ToUpper(x("P")), same},
		{"deleted by the pull", x("H"), same, x("O"), "", "", same},
		{"deleted by me", x("H"), same, "", "", x("H"), same},
		{"deleted by me, staged", x("H"), "", "", "", x("H"), ""},
		{"link of the pull", "->a", same, "->a", "->b", "->b", same},
		{"new", "", same, "", x("P"), x("P"), same},
		{"file, then directory", x("H"), same, x("H"), "", "", same},
	}
	put(t, g.r, ".gitattributes", "*.crlf text eol=crlf\n*.up filter=up\n")
	put(t, g.r, "over/f", "h")
	put(t, g.r, "over/g", "h")
	put(t, g.r, "not named", x("H"))
	for _, r := range rows {
		g.lay(r.path, r.head)
	}
	g.commitAll()
	for _, r := range rows {
		if r.staged == "" {
			g.git("--literal-pathspecs", "rm", "-q", "--cached", "--", r.path)
		} else if r.staged != same {
			g.lay(r.path, r.staged)
			g.git("--literal-pathspecs", "add", "--", r.path)
		}
		g.lay(r.path, r.mine)
	}
	put(t, g.r, "not named", x("O"))
	put(t, g.r, "over/g", "mine")
	g.git("add", "over/g")
	put(t, g.r, "untracked", "mine")
	snap := g.snapshot()
	for _, r := range rows {
		g.lay(r.path, r.now)
	}
	// A selected name that is a directory now: nothing in it may come with it.
	put(t, g.r, "file, then directory/mine", "mine")
	in := g.ask(snap)
	var take []pullStatusRow
	for _, r := range in.Take {
		switch r.Path {
		case "file, then directory/mine", "over/g", "not named", "untracked":
		default:
			take = append(take, r)
		}
	}
	in.Take = take
	before, err := pullIndex(g.p)
	must(t, err)
	s, m := g.stage(in)
	if after, err := pullIndex(g.p); err != nil || !sameEntries(before.at, after.at) {
		t.Error("the project's index moved before the commit")
	}
	if !m.Same["mine alone"] || !m.Same["staged, mine alone"] || !m.Same["deleted by me"] || len(m.Same) != 4 {
		t.Errorf("nothing is taken of %v", m.Same)
	}
	if !s.Changed["beside"] || s.Changed["mine alone"] || s.Changed["over/g"] || !s.Changed["deleted by the pull"] {
		t.Errorf("the commit changes %v", s.Changed)
	}
	done, err := pullCommit(g.p, s, []byte("the update\n\nmore\n"), "")
	if err != nil || done.Commit == "" || len(done.LeftOut) != 0 {
		t.Fatalf("%+v %v", done, err)
	}
	if len(done.Notes) != 1 || done.Notes[0] != pullKeptNote("staged over the pull's line") {
		t.Errorf("notes: %v", done.Notes)
	}
	head, err := pullTree(g.p, "HEAD")
	must(t, err)
	index, err := pullIndex(g.p)
	must(t, err)
	for _, r := range rows {
		commit := entry(r.path, r.commit)
		if head[r.path] != commit {
			t.Errorf("%q: the commit holds %v, want %v", r.path, head[r.path], commit)
		}
		if r.index != same {
			commit = entry(r.path, r.index)
		}
		if index.at[r.path] != commit {
			t.Errorf("%q: the index holds %v, want %v", r.path, index.at[r.path], commit)
		}
		got := pullEntry{}
		if info, there, err := g.p.Lstat(r.path); err != nil {
			t.Error(err)
		} else if there && !info.IsDir {
			data, _ := os.ReadFile(filepath.Join(g.r, r.path))
			text := string(data)
			if info.IsLink {
				to, _ := os.Readlink(filepath.Join(g.r, r.path))
				text = "->" + to
			} else if info.Mode&0o111 != 0 {
				text = "x:" + text
			}
			got = entry(r.path, text)
		}
		if got != entry(r.path, r.now) {
			t.Errorf("%q: the work tree moved", r.path)
		}
	}
	for path, want := range map[string]pullEntry{"over/f": entry("over/f", "h"), "over/g": entry("over/g", "h"), "not named": entry("not named", x("H")), "untracked": {}, "file, then directory/mine": {}} {
		if head[path] != want {
			t.Errorf("%s: the commit holds %v", path, head[path])
		}
		if index.at[path] != before.at[path] {
			t.Errorf("%s: the index holds %v", path, index.at[path])
		}
	}
	if said := g.git("log", "-1", "--format=%B"); said != "the update\n\nmore\n" {
		t.Errorf("the message: %q", said)
	}
	// Plumbing that does not refresh the index sees the operator's changes and no other.
	if left := g.git("diff-files", "--name-only", "-z"); strings.Contains("\x00"+left, "\x00new\x00") || strings.Contains(left, "not changed before") {
		t.Errorf("changed after the commit: %q", left)
	}
}

func sameEntries(a, b map[string]pullEntry) bool {
	for p := range a {
		if a[p] != b[p] {
			return false
		}
	}
	return len(a) == len(b)
}

// What cannot be told apart is refused by name; --whole commits it as it is and says so.
func TestPullMergeRefuses(t *testing.T) {
	basetest.Beside(t)
	g := openPullRig(t)
	x := pullText
	rows := []struct{ path, head, mine, now, why string }{
		{"same line", x("H"), x("O"), x("X"), "overlap"},
		{"NUL", x("H") + "\x00", x("O") + "\x00", x("OP") + "\x00", "overlap"},
		{"NUL, mine alone", x("H") + "\x00", x("O") + "\x00", x("O") + "\x00", "overlap"},
		{"NUL far down", x("H") + strings.Repeat("x", 9000) + "\x00", x("O") + strings.Repeat("x", 9000) + "\x00", x("OP") + strings.Repeat("x", 9000) + "\x00", "overlap"},
		{"link", "->a", "->b", "->c", "unrecorded"},
		{"link, then file", "->a", x("H"), x("P"), "overlap"},
		{"link, then its text", "->a", "a", "a and more", "overlap"},
		{"file, then link", x("H"), x("O"), "->a", "unrecorded"},
		{"deleted, written again", x("H"), "", x("P"), "unrecorded"},
		{"object gone", x("H"), x("S"), x("SP"), "unrecorded"},
		{"beside", x("H"), x("O"), x("OP"), ""},
	}
	for _, r := range rows {
		g.lay(r.path, r.head)
	}
	put(t, g.r, "old name", x("H")+"renamed\n")
	g.commitAll()
	for _, r := range rows {
		g.lay(r.path, r.mine)
	}
	g.git("mv", "old name", "new name")
	snap := g.snapshot()
	for _, r := range rows {
		g.lay(r.path, r.now)
	}
	put(t, g.r, "new name", x("P")+"renamed\n")
	must(t, os.Remove(object(g.r, projBlobID([]byte(x("S"))))))
	in := g.ask(snap)
	delete(in.Keep, "old name")
	m, err := pullMerge(g.p, in)
	must(t, err)
	got := map[string]string{}
	for _, r := range m.Refused {
		got[r.Path] = r.Why
	}
	for _, r := range rows {
		if got[r.path] != r.why {
			t.Errorf("%s: %q, want %q", r.path, got[r.path], r.why)
		}
	}
	if got["new name"] != "overlap" || got["old name"] != "" || len(m.Entries) != 1 || len(m.Notes) != 0 {
		t.Errorf("%v %v %v", got, m.Entries, m.Notes)
	}
	for _, r := range rows {
		in.Whole = append(in.Whole, r.path)
	}
	in.Whole = append(in.Whole, "new name", "same")
	s, m := g.stage(in)
	if len(m.Entries) != 1 || len(m.Notes) != len(rows) || m.Notes[0] != pullWholeNote(in.Take[0].Path) && !strings.Contains(strings.Join(m.Notes, "\n"), pullWholeNote("same line")) {
		t.Errorf("whole: %v %v", m.Entries, m.Notes)
	}
	tree, err := pullTree(g.p, s.Tree)
	must(t, err)
	for path, text := range map[string]string{"same line": x("X"), "link": "->c", "beside": x("P"), "new name": x("P") + "renamed\n", "old name": "", "NUL": x("OP") + "\x00"} {
		if tree[path] != entry(path, text) {
			t.Errorf("whole %s: %v", path, tree[path])
		}
	}
	// A file that joined after the pull's last write is refused, but not when it is as it was at the snapshot.
	in.Whole, in.State, in.Writes = nil, []string{"state"}, &pullWrites{Theirs: "t"}
	in.Take = slices.DeleteFunc(slices.Clone(in.Take), func(r pullStatusRow) bool { return r.Path != "beside" })
	if m, err = pullMerge(g.p, in); err != nil || len(m.Entries) != 0 || !slices.Equal(m.Refused, []pullApartNot{{"beside", "unrecorded"}}) {
		t.Errorf("joined later: %v %v %v", m.Entries, m.Refused, err)
	}
	g.lay("beside", x("O"))
	if m, err = pullMerge(g.p, in); err != nil || len(m.Entries) != 1 || !m.Same["beside"] {
		t.Errorf("joined later, as it was: %v %v", m.Entries, err)
	}
	// A filter that must run and fails is an error, never a merge of something else.
	put(t, g.r, ".gitattributes", "beside filter=bad\n")
	in.State = nil
	if m, err = pullMerge(g.p, in); err == nil || !strings.HasPrefix(err.Error(), "beside: ") {
		t.Errorf("a filter that fails: %v %v", m.Entries, err)
	}
}

// Whatever a commit hook does, the project's index is right for the HEAD that results.
func TestPullCommitAndHooks(t *testing.T) {
	basetest.Beside(t)
	g := openPullRig(t)
	x := pullText
	hook := func(body string) {
		at := g.r + "/.git/hooks/pre-commit"
		must(t, os.MkdirAll(filepath.Dir(at), 0o755))
		must(t, os.WriteFile(at, []byte("#!/bin/sh\n"+body+"\n"), 0o755))
	}
	put(t, g.r, "f", x("H"))
	put(t, g.r, "g", x("H"))
	g.commitAll()
	one := g.git("rev-parse", "HEAD")
	put(t, g.r, "f", x("S"))
	g.git("add", "f")
	put(t, g.r, "f", x("SO"))
	snap := g.snapshot()
	put(t, g.r, "f", x("SOP"))
	put(t, g.r, "g", x("P"))
	put(t, g.r, "n", "new")
	index, err := pullIndex(g.p)
	must(t, err)
	// One staging serves the three: a commit that a hook refuses leaves it as it was, one on a HEAD that moved is refused before git has it,
	// and the hook that breaks it comes last.
	s, _ := g.stage(g.ask(snap))
	refused := func(name, body, says, said string) {
		t.Helper()
		hook(body)
		done, err := pullCommit(g.p, s, []byte("m\n"), "")
		if err == nil || done.Commit != "" || !strings.Contains(err.Error(), says) || said != "" && done.Said != said {
			t.Errorf("a hook that %s: %+v %v", name, done, err)
		}
		after, ierr := pullIndex(g.p)
		if g.git("rev-parse", "HEAD") != one || ierr != nil || !sameEntries(index.at, after.at) {
			t.Errorf("a hook that %s: HEAD or the index moved", name)
		}
	}
	refused("fails", "echo 'lint says no' >&2\nexit 1", "lint says no", "lint says no\n")
	// HEAD moved after the staging: what was made on the old one would take the other commit back. No hook stands in its way.
	must(t, os.Remove(g.r+"/.git/hooks/pre-commit"))
	two := g.git("commit-tree", "-p", one, "-m", "other", one+"^{tree}")
	g.git("update-ref", "HEAD", two)
	if done, err := pullCommit(g.p, s, []byte("m\n"), ""); err == nil || done.Commit != "" || g.git("rev-parse", "HEAD") != two {
		t.Errorf("on a HEAD that moved: %+v %v", done, err)
	}
	g.git("update-ref", "HEAD", one)
	refused("breaks the index", "echo junk > \"$GIT_INDEX_FILE\"", "git did not commit", "")
	// What a hook puts in the commit is named. The index of a file taken apart gets the pull's change beside what was staged, not the hook's.
	hook("echo h > hooked; git add hooked f; echo done >&2")
	s, _ = g.stage(g.ask(snap))
	done, err := pullCommit(g.p, s, []byte("m\n"), "")
	if err != nil || len(done.LeftOut) != 0 || done.Said != "done\n" {
		t.Errorf("a hook that adds: %+v %v", done, err)
	}
	after, err := pullIndex(g.p)
	if err != nil || after.at["hooked"].Mode != "" || after.at["g"] != entry("g", x("P")) || after.at["n"] != entry("n", "new") || after.at["f"] != entry("f", x("SP")) {
		t.Errorf("the index: %v %v", after.at, err)
	}
	// Nothing left to commit; a selected path whose index entry an earlier run left behind is put right.
	must(t, os.Remove(g.r+"/.git/hooks/pre-commit"))
	g.git("update-index", "--cacheinfo", "100644,"+projBlobID([]byte(x("H")))+",g")
	put(t, g.r, "f", x("SOP"))
	was := g.git("rev-parse", "HEAD")
	in := g.ask(nil)
	in.Take = []pullStatusRow{{XY: "MM", Path: "g", Pair: "-"}}
	s, _ = g.stage(in)
	done, err = pullCommit(g.p, s, []byte("m\n"), "")
	if err != nil || done.Commit != "" || len(s.Changed) != 0 || g.git("rev-parse", "HEAD") != was {
		t.Errorf("nothing to commit: %+v %v", done, err)
	}
	if after, err = pullIndex(g.p); err != nil || after.at["g"] != entry("g", x("P")) {
		t.Errorf("the index entry left behind: %v %v", after.at["g"], err)
	}
	// The commit is made and the index cannot be written: both are said.
	put(t, g.r, "g", x("PS"))
	s, _ = g.stage(g.ask(nil))
	must(t, os.WriteFile(g.r+"/.git/index.lock", nil, 0o644))
	if done, err = pullCommit(g.p, s, []byte("m\n"), ""); err == nil || done.Commit != g.git("rev-parse", "HEAD") || done.Commit == was {
		t.Errorf("an index that is held: %+v %v", done, err)
	}
	must(t, os.Remove(g.r+"/.git/index.lock"))
}

// An index the project is in the middle of merging is never staged from.
func TestPullStageRefuses(t *testing.T) {
	basetest.Beside(t)
	g := openPullRig(t)
	take := []pullStatusRow{{XY: "UU", Path: "f", Pair: "-"}}
	if s, err := pullStage(g.p, g.r+"/.git", take, nil); err == nil {
		t.Errorf("no commit yet: %+v", s)
	}
	put(t, g.r, "f", "x")
	g.commitAll()
	id := projBlobID([]byte("x"))
	g.w.Run(base.Cmd{Dir: g.r, Argv: []string{"git", "update-index", "--index-info"}, Stdin: []byte("0 " + strings.Repeat("0", 40) + "\tf\n100644 " + id + " 2\tf\n100644 " + id + " 3\tf\n")})
	if s, err := pullStage(g.p, g.r+"/.git", take, nil); err == nil || !strings.Contains(err.Error(), "not merged") {
		t.Errorf("not merged: %+v %v", s, err)
	}
	// A repository of its own inside the project is not the pull's to commit.
	g.git("read-tree", "HEAD")
	put(t, g.r, "own/f", "x")
	basetest.EmptyAtToChange(t, g.w, filepath.Join(g.r, "own"), basetest.OnlyThisTest)
	g.git("-C", "own", "add", "f")
	g.git("-C", "own", "commit", "-qm", "own")
	s, err := pullStage(g.p, g.r+"/.git", []pullStatusRow{{XY: "??", Path: "own/", Pair: "-"}}, nil)
	if err != nil || len(s.Changed) != 0 {
		t.Errorf("a repository inside: %+v %v", s, err)
	}
	// A file staged where a directory was takes its files out of the index. They were not selected.
	put(t, g.r, "dir/mine", "x")
	g.git("add", "dir")
	g.git("commit", "-qm", "two")
	must(t, os.RemoveAll(g.r+"/dir"))
	put(t, g.r, "dir", "x")
	g.git("add", "-A", "dir")
	if s, err := pullStage(g.p, g.r+"/.git", []pullStatusRow{{XY: "A ", Path: "dir", Pair: "-"}}, nil); err == nil || !strings.Contains(err.Error(), "dir/mine") {
		t.Errorf("a file for a directory: %v %v", s.Changed, err)
	}
	if s, err := pullStage(g.p, g.r+"/.git", []pullStatusRow{{XY: "D ", Path: "dir/mine", Pair: "-"}, {XY: "A ", Path: "dir", Pair: "-"}}, nil); err != nil || len(s.Changed) != 2 {
		t.Errorf("both: %v %v", s.Changed, err)
	}
	// A path that is out of the index and still there is not brought back: a removal, and a rename's old name.
	put(t, g.r, "new", "x")
	g.git("add", "new")
	g.git("rm", "-q", "--cached", "f")
	for _, take := range [][]pullStatusRow{{{XY: "D ", Path: "f", Pair: "-"}, {XY: "A ", Path: "new", Pair: "-"}}, {{XY: "RM", Path: "new", Pair: "1"}, {XY: "RM", Path: "f", Pair: "1o"}}} {
		s, err := pullStage(g.p, g.r+"/.git", take, nil)
		must(t, err)
		if tree, err := pullTree(g.p, s.Tree); err != nil || tree["f"].Mode != "" || tree["new"].Mode == "" {
			t.Errorf("%s: %v %v", take[0].XY, tree, err)
		}
	}
}
