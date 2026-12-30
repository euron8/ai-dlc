package hooks

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// remedRecords counts the looks at a repository's entry and at git's records of its worktrees.
type remedRecords struct {
	base.FS
	n *int
}

func (r remedRecords) Stat(path string) (base.Info, error) {
	if strings.Contains(path, "/.git") {
		*r.n++
	}
	return r.FS.Stat(path)
}

func (r remedRecords) ReadDir(path string) ([]string, error) {
	if strings.Contains(path, "/.git") {
		*r.n++
	}
	return r.FS.ReadDir(path)
}

// remedShut fails for one path as a disk does.
type remedShut struct {
	base.FS
	path string
}

func (s remedShut) Stat(path string) (base.Info, error) {
	if path == s.path {
		return base.Info{}, errors.New("input/output error")
	}
	return s.FS.Stat(path)
}

func remedGitFails(base.Cmd) base.Out {
	return base.Out{Exit: 128, Stderr: []byte("fatal: bad config line 8\n")}
}

func remedMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// remedSame holds that the lead's edit gets the same answer while git lists the worktrees and when it fails.
func remedSame(t *testing.T, b *remedBox, name, file string, deny bool) {
	t.Helper()
	run := b.w.Run
	if got := b.call(file).Deny != ""; got != deny {
		t.Errorf("%s: git lists the worktrees: refused %v, want %v", name, got, deny)
	}
	b.w.Run = remedGitFails
	if got := b.call(file).Deny != ""; got != deny {
		t.Errorf("%s: git fails: refused %v, want %v", name, got, deny)
	}
	b.w.Run = run
}

func remedQuiet(t *testing.T, b *remedBox) {
	t.Helper()
	if strings.Contains(b.flow(), "_UNCHECKED") {
		t.Errorf("a path that was judged is logged as unchecked: %s", b.flow())
	}
}

// Where git does not list the worktrees its records on disk give the answer the list gives, in both layouts. The
// repositories are made by git for this test: what is read is what git writes into them.
func TestRemedTreesOnDisk(t *testing.T) {
	basetest.Beside(t)
	for layout, opts := range map[string][]basetest.Option{"distribution": nil, "installed": {basetest.Installed()}} {
		t.Run(layout, func(t *testing.T) {
			b := remedNew(t, opts...)
			b.put(b.transcript, remedMarker(remedSkill))
			remedGit(t, b.w.Root, "commit", "-q", "--allow-empty", "-m", "x")
			out := t.TempDir()
			add := func(at string, more ...string) string {
				remedGit(t, b.w.Root, append(append(more, "worktree", "add", "-q", "--detach"), at)...)
				return at
			}
			side, other, super := add(out+"/side"), out+"/other", out+"/super"
			add(b.path(".claude/worktrees/in"))
			loose, bare, away := add(out+"/loose"), add(out+"/bare"), add(out+"/away")
			relative := add(out+"/relative", "-c", "worktree.useRelativePaths=true")
			remedMust(t, os.Remove(loose+"/.git"))
			remedMust(t, os.Remove(b.path(".git/worktrees/bare/commondir")))
			remedMust(t, os.Rename(away, out+"/moved"))
			for _, repo := range []string{other, super, side + "/nested"} {
				remedGit(t, out, "init", "-q", repo)
				remedGit(t, repo, "commit", "-q", "--allow-empty", "-m", "x")
			}
			remedGit(t, other, "worktree", "add", "-q", "--detach", out+"/otherside")
			remedGit(t, super, "-c", "protocol.file.allow=always", "submodule", "add", "-q", other, "sub")
			b.put(out+"/copied/.git", b.read(side+"/.git"))
			b.put(out+"/linked/x", "")
			remedMust(t, os.Symlink(b.path(".git"), out+"/linked/.git"))
			for _, c := range []struct {
				name, file string
				deny       bool
			}{
				{"a worktree outside the project", side + "/src/a.py", true},
				{"its documents", side + "/docs/a.py", false},
				{"a directory of it that is not there yet", side + "/new/dir/a.py", true},
				{"a repository inside it", side + "/nested/src/a.py", true},
				{"a worktree under .claude/worktrees", ".claude/worktrees/in/src/a.py", true},
				{"the directory beside that one", ".claude/worktrees/x.py", false},
				{"a worktree with paths taken from its own place", relative + "/src/a.py", true},
				{"a worktree whose entry is gone", loose + "/src/a.py", true},
				{"a worktree whose link to the shared directory is gone", bare + "/src/a.py", true},
				{"the place a moved worktree is at", out + "/moved/src/a.py", false},
				{"a copy of a worktree", out + "/copied/src/a.py", false},
				{"a directory with a link to the project's repository", out + "/linked/src/a.py", false},
				{"the project's own tree", "src/a.py", true},
				{"another repository", other + "/src/a.py", false},
				{"a worktree of another repository", out + "/otherside/src/a.py", false},
				{"a submodule of another repository", super + "/sub/src/a.py", false},
				{"no repository above", out + "/plain/src/a.py", false},
			} {
				remedSame(t, b, c.name, c.file, c.deny)
			}
			remedQuiet(t, b)
		})
	}
}

// While git lists the worktrees that is the one process started, and none of its records is read.
func TestRemedTreesOnlyAfterFailure(t *testing.T) {
	basetest.Beside(t)
	b := remedNew(t)
	b.put(b.transcript, remedMarker(remedSkill))
	remedGit(t, b.w.Root, "commit", "-q", "--allow-empty", "-m", "x")
	side := filepath.Join(t.TempDir(), "side")
	remedGit(t, b.w.Root, "worktree", "add", "-q", "--detach", side)
	looks, starts, run := 0, []string{}, b.w.Run
	b.w.FS = base.FSOver(remedRecords{b.w.FS, &looks}, b.w.FS)
	b.w.Run = func(c base.Cmd) base.Out { starts = append(starts, strings.Join(c.Argv, " ")); return run(c) }
	b.deny("git answers", side+"/src/a.py", nil)
	if len(starts) != 1 || starts[0] != "git worktree list --porcelain" || looks != 0 {
		t.Errorf("git answers: %q started, %d looks at its records, want the one listing and none", starts, looks)
	}
	starts = nil
	b.w.Run = func(c base.Cmd) base.Out { starts = append(starts, strings.Join(c.Argv, " ")); return remedGitFails(c) }
	b.deny("git fails", side+"/src/a.py", nil)
	if len(starts) != 1 || looks == 0 {
		t.Errorf("git fails: %q started, %d looks at its records, want the one listing and some", starts, looks)
	}
}

// Other places the project can stand in: a worktree itself, one beside a bare repository, a submodule, a directory of a
// repository.
func TestRemedTreesProjectPlaces(t *testing.T) {
	basetest.Beside(t)
	at := func(root string) *remedBox {
		b := remedNew(t)
		b.put(b.transcript, remedMarker(remedSkill))
		b.w.Root, b.w.Cwd = root, root
		b.put(remedState+record.SnapshotName, "# snapshot\n")
		return b
	}
	repo := func(dir string) string {
		remedGit(t, t.TempDir(), "init", "-q", dir)
		remedGit(t, dir, "commit", "-q", "--allow-empty", "-m", "x")
		return dir
	}

	main := repo(t.TempDir() + "/main")
	side := t.TempDir() + "/side"
	remedGit(t, main, "worktree", "add", "-q", "--detach", side)
	b := at(side)
	remedSame(t, b, "the main tree, from a worktree", main+"/src/a.py", true)
	remedSame(t, b, "the worktree's own code", "src/a.py", true)
	for _, file := range []string{side + "/.git", main + "/.git/worktrees/side/commondir"} {
		b.put(file, strings.TrimSuffix(b.read(file), "\n")+"\r\n")
	}
	remedSame(t, b, "the main tree, the records with a line end of two bytes", main+"/src/a.py", true)
	remedQuiet(t, b)
	// A main repository that lost a part is still the project's, though git then says that there is none.
	for _, part := range []string{"HEAD", "objects"} {
		hurt := repo(t.TempDir() + "/hurt")
		remedGit(t, hurt, "worktree", "add", "-q", "--detach", hurt+"side")
		b = at(hurt)
		remedMust(t, os.RemoveAll(hurt+"/.git/"+part))
		b.deny("a repository without its "+part, hurt+"side/src/a.py", nil)
		remedQuiet(t, b)
	}

	in := main + "/packages/one"
	remedMust(t, os.MkdirAll(in+"/.git", 0o755)) // git passes by an empty one
	b = at(in)
	remedSame(t, b, "the repository around a project", main+"/src/a.py", true)
	remedSame(t, b, "its worktree", side+"/src/a.py", true)
	remedQuiet(t, b)

	c := t.TempDir()
	remedGit(t, c, "clone", "-q", "--bare", main, ".bare")
	remedMust(t, os.WriteFile(c+"/.git", []byte("gitdir: ./.bare\n"), 0o644))
	remedGit(t, c, "worktree", "add", "-q", "--detach", c+"/one")
	remedGit(t, c, "worktree", "add", "-q", "--detach", c+"/two")
	b = at(c + "/one")
	remedSame(t, b, "a worktree beside", c+"/two/src/a.py", true)
	remedSame(t, b, "notes in the directory around them", c+"/notes/a.py", false)
	remedQuiet(t, b)

	apart := t.TempDir()
	remedGit(t, apart, "init", "-q", "--separate-git-dir", apart+"/kept", apart+"/main")
	remedGit(t, apart+"/main", "commit", "-q", "--allow-empty", "-m", "x")
	remedGit(t, apart+"/main", "worktree", "add", "-q", "--detach", apart+"/side")
	remedSame(t, at(apart+"/main"), "a worktree, the repository kept apart", apart+"/side/src/a.py", true)
	remedSame(t, at(apart+"/side"), "the main tree that git's list does not name", apart+"/main/src/a.py", false)

	super := repo(t.TempDir() + "/super")
	remedGit(t, super, "-c", "protocol.file.allow=always", "submodule", "add", "-q", main, "sub")
	b = at(super + "/sub")
	remedSame(t, b, "the repository around a submodule", super+"/src/a.py", false)
	remedQuiet(t, b)
	// Its own repository gone, git fails by itself; the one around it is still another's.
	remedMust(t, os.RemoveAll(super+"/.git/modules"))
	b.allow("the same, the submodule's repository gone", super+"/src/a.py")
	remedUnchecked(t, b, "is no directory that can be entered")
	b.deny("the submodule's own code", "src/a.py", nil)

	b = at(side)
	remedMust(t, os.Remove(side+"/.git"))
	b.allow("a project in no repository", main+"/src/a.py")
	remedQuiet(t, b)
}

func remedUnchecked(t *testing.T, b *remedBox, why string) {
	t.Helper()
	for _, want := range []string{"-- LEAD_PRODUCT_EDIT_UNCHECKED\n", "git did not list the worktrees: fatal: ", why, "was NOT checked"} {
		if !strings.Contains(b.flow(), want) {
			t.Errorf("the flow log does not say %q: %s", want, b.flow())
		}
	}
}

// A record of git's that cannot be read refuses nothing, and the flow log of a pipeline session says so with git's
// reason. The records that can be read still count.
func TestRemedTreesUnread(t *testing.T) {
	basetest.Beside(t)
	shut := func(t *testing.T, path string) {
		remedMust(t, os.Chmod(path, 0))
		t.Cleanup(func() { _ = os.Chmod(path, 0o755) })
	}
	fifo := func(t *testing.T, path string) {
		remedMust(t, os.RemoveAll(path))
		remedMust(t, syscall.Mkfifo(path, 0o644))
	}
	for name, c := range map[string]struct {
		change func(t *testing.T, kept string)
		why    string
		rest   bool // the other worktree is still known
	}{
		"a worktree's place may not be read": {func(t *testing.T, kept string) { shut(t, kept+"/worktrees/side/gitdir") }, "permission denied", true},
		"a worktree's place is a fifo":       {func(t *testing.T, kept string) { fifo(t, kept+"/worktrees/side/gitdir") }, "is no plain file", true},
		"the records may not be listed":      {func(t *testing.T, kept string) { shut(t, kept+"/worktrees") }, "permission denied", false},
	} {
		t.Run(name, func(t *testing.T) {
			b := remedNew(t)
			b.put(b.transcript, remedMarker(remedSkill))
			remedGit(t, b.w.Root, "commit", "-q", "--allow-empty", "-m", "x")
			out := t.TempDir()
			remedGit(t, b.w.Root, "worktree", "add", "-q", "--detach", out+"/side")
			remedGit(t, b.w.Root, "worktree", "add", "-q", "--detach", out+"/third")
			b.w.Run = remedGitFails
			b.deny("before", out+"/side/src/a.py", nil)
			c.change(t, b.path(".git"))
			b.allow("a settings file of the project", ".editorconfig")
			b.allow("another", ".claude/settings.json")
			remedQuiet(t, b)
			b.put(b.transcript, remedMarker(remedUpdater))
			b.allow("an updater session", out+"/side/src/a.py")
			remedQuiet(t, b)
			b.put(b.transcript, remedMarker(remedSkill))
			b.allow("after", out+"/side/src/a.py")
			remedUnchecked(t, b, c.why)
			if c.rest {
				b.deny("the other worktree", out+"/third/src/a.py", nil)
			}
			b.deny("the project's own tree", "src/a.py", nil)
		})
	}
	// The project's own entry, in a worktree: with it unread no other tree is known.
	for name, c := range map[string]struct{ entry, commondir, why string }{
		"it names nothing":                 {"x\n", "", "does not say where the repository is"},
		"it leads to nothing":              {"gitdir: /nowhere/at/all\n", "", "is no directory that can be entered"},
		"the shared directory is not told": {"", "fifo", "is no plain file"},
	} {
		t.Run(name, func(t *testing.T) {
			b := remedNew(t)
			b.put(b.transcript, remedMarker(remedSkill))
			main, side := b.w.Root, filepath.Join(t.TempDir(), "side")
			remedGit(t, main, "commit", "-q", "--allow-empty", "-m", "x")
			remedGit(t, main, "worktree", "add", "-q", "--detach", side)
			b.w.Root, b.w.Cwd, b.w.Run = side, side, remedGitFails
			b.put(remedState+record.SnapshotName, "# snapshot\n")
			b.deny("before", main+"/src/a.py", nil)
			if c.entry != "" {
				b.put(".git", c.entry)
			} else {
				fifo(t, main+"/.git/worktrees/side/commondir")
			}
			b.allow("after", main+"/src/a.py")
			remedUnchecked(t, b, c.why)
			b.deny("the project's own tree", "src/a.py", nil)
		})
	}
	// A worktree under .claude/worktrees that is not known stands in the project's own tree.
	b := remedNew(t)
	b.put(b.transcript, remedMarker(remedSkill))
	remedGit(t, b.w.Root, "commit", "-q", "--allow-empty", "-m", "x")
	remedGit(t, b.w.Root, "worktree", "add", "-q", "--detach", b.path(".claude/worktrees/in"))
	shut(t, b.path(".git/worktrees/in/gitdir"))
	b.w.Run = remedGitFails
	b.allow("a worktree inside the project", ".claude/worktrees/in/src/a.py")
	remedUnchecked(t, b, "permission denied")

	// A path that the text and the system read differently: in the project as text, in the unknown tree as it is walked.
	b = remedNew(t)
	b.put(b.transcript, remedMarker(remedSkill))
	remedGit(t, b.w.Root, "commit", "-q", "--allow-empty", "-m", "x")
	side := filepath.Join(t.TempDir(), "side")
	remedGit(t, b.w.Root, "worktree", "add", "-q", "--detach", side)
	b.put(side+"/sub/deep/x", "")
	remedMust(t, os.Symlink(side+"/sub/deep", b.path("lnk")))
	b.w.Run = remedGitFails
	b.deny("the way through a link", "lnk/../.env", nil)
	shut(t, b.path(".git/worktrees/side/gitdir"))
	b.allow("the same, the worktree not known", "lnk/../.env")
	remedUnchecked(t, b, "permission denied")

	// Too little time to read the transcript: the reason is what is known.
	b = remedNew(t)
	b.put(b.transcript, remedMarker(remedSkill))
	b.w.Run = remedGitFails
	b.w.FS = base.FSOver(remedShut{b.w.FS, b.path(".git")}, b.w.FS)
	b.deny("a log is there", "src/a.py", nil) // with so little time none is made
	b.allow("the project's own entry fails, no time", "/elsewhere/src/a.py", remedLeft(b, remedReadTime-1))
	if f := b.flow(); !strings.Contains(f, "input/output error") || !strings.Contains(f, "the time for this call ran out") || strings.Contains(f, "Tree: ;") {
		t.Errorf("no time: the flow log: %s", f)
	}
	b.allow("the project's own entry fails", "/elsewhere/src/a.py")
	remedUnchecked(t, b, "If it is product code there")
}
