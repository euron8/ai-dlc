package update

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// git runs git in dir for a test and returns what it printed.
func git(t *testing.T, w base.World, dir string, args ...string) string {
	t.Helper()
	out := base.Git(w, dir, append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
	if out.Err != nil || out.Exit != 0 {
		t.Fatalf("git %v: exit %d %v\n%s", args, out.Exit, out.Err, out.Stderr)
	}
	return strings.TrimSuffix(string(out.Stdout), "\n")
}

// put writes a file below root, its directories made.
func put(t testing.TB, root, name, text string) {
	t.Helper()
	at := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// must is a step of a test's own setting up.
func must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// object is the file git keeps an object in.
func object(root, id string) string { return filepath.Join(root, ".git/objects", id[:2], id[2:]) }

// aside moves a file away for the length of f.
func aside(t *testing.T, at string, f func()) {
	t.Helper()
	must(t, os.Rename(at, at+".aside"))
	f()
	must(t, os.Rename(at+".aside", at))
}

// Two releases: what the reader says of them is compared with git's own answers.
func TestDistReadsARelease(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.WorldToChange(t, basetest.OnlyThisTest)
	r := w.Root
	put(t, r, "a/b/f", "x\n")
	put(t, r, "a/none", "")
	put(t, r, "a/open", "no line end")
	put(t, r, "a/three", "x\n\n\n")
	put(t, r, "a/é ü\tz", "wide")
	put(t, r, "a/two\nlines", "n")
	put(t, r, ":(glob)x", "magic")
	put(t, r, "part", "a file")
	put(t, r, "gone", "g")
	put(t, r, "kind", "k")
	must(t, os.Symlink("a/none", filepath.Join(r, "link")))
	git(t, w, r, "add", "-A")
	git(t, w, r, "commit", "-qm", "one")
	put(t, r, "a/open", "moved")
	put(t, r, "a-b", "beside a/")
	must(t, os.Chmod(filepath.Join(r, "a/none"), 0o755))
	must(t, os.Remove(filepath.Join(r, "gone")))
	must(t, os.Remove(filepath.Join(r, "kind")))
	must(t, os.Symlink("part", filepath.Join(r, "kind")))
	must(t, os.Remove(filepath.Join(r, "part")))
	put(t, r, "part/f", "now a directory")
	git(t, w, r, "add", "-A")
	git(t, w, r, "commit", "-qm", "two")
	one, two, _ := strings.Cut(git(t, w, r, "rev-parse", "HEAD~1", "HEAD"), "\n")

	d := DistOpen(w, r)
	for path, want := range map[string]string{"a/b/f": "x\n", "a/none": "", "a/open": "no line end", "a/three": "x\n\n\n",
		"a/é ü\tz": "wide", "a/two\nlines": "n", ":(glob)x": "magic", "link": "a/none"} {
		got, present, err := d.Show(one, path)
		if err != nil || !present || string(got) != want {
			t.Errorf("Show %q: %q, %v, %v; want %q", path, got, present, err, want)
		}
	}
	// The spellings git takes for a path of the tree are present, and every other one is absent.
	for _, path := range []string{"a", "a/", "a/b/", "a/b/f", "part", "part/", "a/none/", "a//b/f", "a/./b/f", "a/b/../b/f", "../x",
		"/etc/passwd", r + "/a/none", ":(glob)a/**", "A/none", "a/b/", "nope", "a/two", "link/", "gone"} {
		out := base.Git(w, r, "rev-parse", "-q", "--verify", one+":"+path)
		if got, err := d.Has(one, path); err != nil || got != (out.Exit == 0) {
			t.Errorf("Has %q: %v, %v; git says %q", path, got, err, out.Stdout)
		}
		id, present, err := d.Blob(one, path)
		if err != nil || present != (out.Exit == 0) || present && id != strings.TrimSpace(string(out.Stdout)) {
			t.Errorf("Blob %q: %s %v %v; git says %q", path, id, present, err, out.Stdout)
		}
	}
	for _, path := range []string{"", "a\x00b"} {
		if _, err := d.Has(one, path); err == nil {
			t.Errorf("Has took the path %q", path)
		}
	}
	if _, present, err := d.Show(one, "a"); err == nil || present {
		t.Errorf("Show of a directory: %v, %v", present, err)
	}
	for _, ref := range []string{"", "nope", strings.Repeat("0", 40), "-q", one[:39] + "x"} {
		if _, err := d.Has(ref, "a"); err == nil {
			t.Errorf("a ref that names no commit, %q, was answered", ref)
		}
	}
	// What changed, against git's own listing, whole and under places.
	for _, under := range [][]string{nil, {"a"}, {"a/"}, {"part"}, {"part/"}, {"kind", "a/b"}, {"nope"}, {"a/two\nlines"}} {
		args := append([]string{"--literal-pathspecs", "diff-tree", "-r", "--no-renames", "--name-status", "-z", one, two, "--"}, under...)
		f := strings.Split(string(base.Git(w, r, args...).Stdout), "\x00")
		var want, got []string
		for i := 0; i+1 < len(f); i += 2 {
			want = append(want, f[i]+" "+f[i+1])
		}
		changes, err := d.Changes(one, two, under...)
		for _, c := range changes {
			got = append(got, string(c.Status)+" "+c.Path)
		}
		if err != nil || strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("Changes under %q: %q, %v; git says %q", under, got, err, want)
		}
	}
	if c, _ := d.Changes(one, two); len(c) != 7 {
		t.Errorf("the two releases differ in %d paths, want 7: %v", len(c), c)
	}
	for _, row := range []struct {
		older, newer string
		want         bool
	}{{one, two, true}, {two, one, false}, {one, one, true}} {
		if got, err := d.IsAncestor(row.older, row.newer); err != nil || got != row.want {
			t.Errorf("IsAncestor %v: %v, %v", row, got, err)
		}
	}
	if _, err := d.IsAncestor(one, "nope"); err == nil {
		t.Error("IsAncestor answered for a ref that is not there")
	}
}

// An object that is not there is an error, is not remembered, and never reads as an absent path.
func TestDistAMissingObjectIsNoAnswer(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.WorldToChange(t, basetest.OnlyThisTest)
	r := w.Root
	put(t, r, "a/b/f", "x\n")
	put(t, r, "g", "y\n")
	git(t, w, r, "add", "-A")
	git(t, w, r, "commit", "-qm", "one")
	names := []string{"HEAD:a/b/f", "HEAD:a/b", "HEAD:a", "HEAD^{tree}", "HEAD", "HEAD:g"}
	ids := strings.Split(git(t, w, r, append([]string{"rev-parse"}, names...)...), "\n")
	ask := func(d *Dist) (string, bool) {
		_, e1 := d.Has("HEAD", "a/b/f")
		_, _, e2 := d.Show("HEAD", "a/b/f")
		_, _, e3 := d.Blob("HEAD", "a/b/f")
		if (e1 == nil) != (e2 == nil) || (e1 == nil) != (e3 == nil) {
			t.Errorf("the three readers disagree: %v, %v, %v", e1, e2, e3)
		}
		if e1 == nil {
			return "", true
		}
		return e1.Error(), false
	}
	for i, what := range names[:5] {
		d := DistOpen(w, r)
		aside(t, object(r, ids[i]), func() {
			if _, ok := ask(d); ok {
				t.Errorf("%s is not there and the file was answered for", what)
			}
		})
		// The listing that named a missing file is one answer; a new reader sees the object again.
		if what == "HEAD:a/b/f" {
			d = DistOpen(w, r)
		}
		if why, ok := ask(d); !ok {
			t.Errorf("%s is back and the failure was remembered: %s", what, why)
		}
	}
	// Its neighbour: another file's missing object does not matter to this one.
	aside(t, object(r, ids[5]), func() {
		if why, ok := ask(DistOpen(w, r)); !ok {
			t.Errorf("another file's object is not there: %s", why)
		}
	})
}

// Git never looks above the directory it was given, and an inherited GIT_DIR points it nowhere else.
func TestDistStaysInItsRepository(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.WorldToChange(t, basetest.OnlyThisTest)
	put(t, w.Root, "f", "the project")
	git(t, w, w.Root, "add", "-A")
	git(t, w, w.Root, "commit", "-qm", "project")
	broken := filepath.Join(w.Root, ".git/ai-dlc-dist")
	must(t, os.MkdirAll(broken, 0o755))
	if base.Git(w, broken, "rev-parse", "HEAD").Exit != 0 {
		t.Fatal("the control: git alone was to answer from the project here")
	}
	if got, err := DistOpen(w, broken).Commit("HEAD"); err == nil {
		t.Errorf("a broken clone answered with the project's commit %s", got)
	}
	bare := basetest.EmptyBareAt(t, w, filepath.Join(w.Root, ".git/good"))
	for _, held := range []string{"objects", "refs"} {
		layTree(t, filepath.Join(bare, held), keptTree(t, filepath.Join(w.Root, ".git", held)))
	}
	if _, err := DistOpen(w, bare).Commit("HEAD"); err != nil {
		t.Errorf("a whole clone in the same place: %v", err)
	}
	if err := DistOpen(w, "").Git(nil, "version").Err; err == nil {
		t.Error("a repository with no name ran git")
	}

	decoy, _ := basetest.WorldToChange(t, basetest.OnlyThisTest)
	put(t, decoy.Root, "f", "the decoy")
	git(t, decoy, decoy.Root, "add", "-A")
	git(t, decoy, decoy.Root, "commit", "-qm", "decoy")
	run := w.Run
	w.Run = func(c base.Cmd) base.Out { // as if the caller had exported them
		kept := []string{}
		for _, v := range []string{"GIT_DIR=" + decoy.Root + "/.git", "GIT_OBJECT_DIRECTORY=" + decoy.Root + "/.git/objects"} {
			name, _, _ := strings.Cut(v, "=")
			if !strings.Contains("\x00"+strings.Join(c.Unset, "\x00")+"\x00", "\x00"+name+"\x00") {
				kept = append(kept, v)
			}
		}
		c.Env = append(kept, c.Env...)
		return run(c)
	}
	if got := string(base.Git(w, w.Root, "show", "HEAD:f").Stdout); got != "the decoy" {
		t.Fatalf("the control: the variables were to reach git, which answered %q", got)
	}
	if got, _, err := DistOpen(w, w.Root).Show("HEAD", "f"); err != nil || string(got) != "the project" {
		t.Errorf("Show under an inherited GIT_DIR: %q, %v", got, err)
	}
	p, err := ProjOpen(w, w.Root)
	must(t, err)
	if out := p.Git(nil, "show", "HEAD:f"); string(out.Stdout) != "the project" {
		t.Errorf("the project's git under an inherited GIT_DIR: %q", out.Stdout)
	}
	if out := p.Run(base.Cmd{Argv: []string{"git", "show", "HEAD:f"}, Env: []string{"GIT_DIR=" + decoy.Root + "/.git"}}); string(out.Stdout) != "the decoy" {
		t.Errorf("a variable the caller sets on purpose did not reach the command: %q", out.Stdout)
	}
}

func TestDistListingThatCannotBeRead(t *testing.T) {
	id := strings.Repeat("a", 40)
	good := "100644 blob " + id + "       2\ta\x00"
	if tree, err := distParseTree([]byte(good)); err != nil || len(tree.files) != 1 {
		t.Fatalf("the control: %v, %v", tree, err)
	}
	for _, bad := range []string{good[:len(good)-1], "100644 blob " + id + "\ta\x00", "100644 blob " + id[:39] + " 2\ta\x00",
		"100644 blob " + id + " 2 a\x00", "100644 blob " + id + " 2\t\x00", good + good} {
		if _, err := distParseTree([]byte(bad)); err == nil {
			t.Errorf("read the listing %q", bad)
		}
	}
	for _, line := range []string{"100644 blob " + id + " BAD\ta\x00", "160000 commit " + id + " -\ta\x00"} {
		tree, err := distParseTree([]byte(line))
		if err != nil {
			t.Fatal(err)
		}
		if _, present, err := tree.find("a"); err == nil || present {
			t.Errorf("%q: %v, %v; want an error", line, present, err)
		}
	}
}

// distLine writes a commit for each text, which a/f and f then hold, each over the one before, on a branch of w's empty repository. It gives their ids.
// So few objects git leaves loose.
func distLine(t *testing.T, w base.World, branch string, texts ...string) []string {
	t.Helper()
	var h ledgerTestHistory
	ask := []string{"rev-parse"}
	for i, text := range texts {
		h.commit(branch, "", "", text, "a/f", text, "f", text)
		ask = append(ask, fmt.Sprintf("%s~%d", branch, len(texts)-1-i))
	}
	h.write(t, w, w.Root)
	return strings.Split(git(t, w, w.Root, ask...), "\n")
}

func TestDistOddQuestions(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.WorldToChange(t, basetest.OnlyThisTest)
	id := distLine(t, w, "main", "1", "2", "3", "4")
	// With a commit between them gone, whether one is older cannot be told.
	aside(t, object(w.Root, id[1]), func() {
		if older, err := DistOpen(w, w.Root).IsAncestor(id[0], id[3]); err == nil {
			t.Errorf("with the history broken: older %v", older)
		}
	})
	d := DistOpen(w, w.Root)
	if older, err := d.IsAncestor(id[0], id[3]); err != nil || !older {
		t.Errorf("with the history whole: %v %v", older, err)
	}
	if _, _, err := d.Show("HEAD", "a"); err == nil || !strings.Contains(err.Error(), "is a directory in") {
		t.Errorf("Show of a directory: %v", err)
	}
	for s, want := range map[string]bool{id[0]: true, id[0] + "0": false, id[0][:39]: false, strings.ToUpper(id[0][:39]) + "A": false, "": false} {
		if distIsID(s) != want {
			t.Errorf("%q is an id: %v", s, !want)
		}
	}
	for _, under := range []string{"", "/"} {
		if got, err := d.Changes(id[0], id[1], under); err == nil {
			t.Errorf("Changes under %q: %v", under, got)
		}
	}
}

// A file's text is read once, what a caller does to it stays with that caller, and a read that failed is not kept.
func TestDistShowReadsOnce(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.WorldToChange(t, basetest.OnlyThisTest)
	put(t, w.Root, "f", "text\n")
	git(t, w, w.Root, "add", "-A")
	git(t, w, w.Root, "commit", "-qm", "one")
	d := DistOpen(w, w.Root)
	blob := object(w.Root, git(t, w, w.Root, "rev-parse", "HEAD:f"))
	if there, err := d.Has("HEAD", "f"); err != nil || !there { // the tree is listed while the object is still there
		t.Fatal(there, err)
	}
	aside(t, blob, func() {
		if _, _, err := d.Show("HEAD", "f"); err == nil {
			t.Error("a text that is not there was read")
		}
	})
	for i := 0; i < 2; i++ { // the first is the one git gave, the second a kept one
		got, present, err := d.Show("HEAD", "f")
		if err != nil || !present || string(got) != "text\n" {
			t.Fatalf("read %d: %q %v %v", i, got, present, err)
		}
		got[0] = 'X'
	}
	aside(t, blob, func() {
		if got, present, err := d.Show("HEAD", "f"); err != nil || !present || string(got) != "text\n" {
			t.Errorf("read again: %q %v %v", got, present, err)
		}
	})
}

// A name that can move is asked for every time, so one reader never answers with the commit it named before; a whole id is asked for once.
func TestDistANameThatMoves(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.WorldToChange(t, basetest.BetweenRuns)
	texts := []string{"one", "two", "three"}
	ids := distLine(t, w, "made", texts...)
	var asked []string
	run := w.Run
	w.Run = func(c base.Cmd) base.Out {
		asked = append(asked, strings.Join(c.Argv[1:], " "))
		return run(c)
	}
	d := DistOpen(w, w.Root)
	for i, text := range texts {
		id := ids[i]
		git(t, w, w.Root, "update-ref", "refs/heads/main", id)
		for _, ref := range []string{"HEAD", "main", id} {
			got, err := d.Commit(ref)
			data, there, serr := d.Show(ref, "f")
			if err != nil || serr != nil || !there || got != id || string(data) != text {
				t.Errorf("%s after %q: %s %v, %q %v", ref, text, got, err, data, serr)
			}
		}
	}
	first := ids[0]
	asked = nil
	if data, _, err := d.Show(first, "f"); err != nil || string(data) != "one" || len(asked) != 0 {
		t.Errorf("a whole id read before: %q %v, and git was asked %q", data, err, asked)
	}
	if got, err := d.Commit("HEAD"); err != nil || got == first || len(asked) != 1 {
		t.Errorf("a name read before: %s %v, and git was asked %q", got, err, asked)
	}
}
