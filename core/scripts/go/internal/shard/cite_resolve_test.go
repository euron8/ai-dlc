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

func citePut(t *testing.T, root, rel, text string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func citeGit(w base.World, dir string, args ...string) error {
	if o := base.Git(w, dir, args...); o.Err != nil || o.Exit != 0 {
		return fmt.Errorf("git %v: %v exit %d: %s", args, o.Err, o.Exit, o.Stderr)
	}
	return nil
}

// citeLay lays a project out: tracked files, an ignored one on disk, a subject file, and a second worktree beside it.
func citeLay(m *basetest.Making) error {
	w := m.World
	for rel, text := range map[string]string{
		"core/scripts/look.py":     "x\n",
		"core/scripts/lib/util.py": "x\n",
		"core/hooks/util.py":       "x\n",
		".gitignore":               "local/\n",
		"local/ignored.py":         "x\n",
		"work/subject.md": "Reads `core/scripts/look.py:3`, `scripts/look.py`, `util.py`, `core/gone.py`,\n" +
			"`local/ignored.py`, `core/scripts` and `core/scripts/look.py` again, never `fetch` or `main..HEAD`.\n",
	} {
		p := filepath.Join(w.Root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			return err
		}
	}
	for _, args := range [][]string{{"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "-m", "one"},
		{"worktree", "add", "-q", "--detach", m.Place("second")}} {
		if err := citeGit(w, w.Root, args...); err != nil {
			return err
		}
	}
	return nil
}

var (
	citeRead      = basetest.Share(citeLay)
	citeInstalled = basetest.Share(citeLay, basetest.Installed())
	citeCopied    = basetest.Prepare(citeLay)
)

const citeProjectBlock = "cited-paths: 1 subject file(s), 6 cited, 3 found, 1 resolved by suffix, 1 ambiguous, 1 absent\n" +
	"SUFFIX scripts/look.py core/scripts/look.py\n" +
	"AMBIGUOUS util.py 2\n" +
	"ABSENT core/gone.py\n"

// The block for one project, from the root and from a subdirectory, in both layouts, twice (must-not 1, 9).
func TestCiteResolve(t *testing.T) {
	for name, c := range map[string]struct {
		project *basetest.Shared
		opts    []basetest.Option
	}{
		"distribution":           {citeRead, nil},
		"installed":              {citeInstalled, nil},
		"from a subdirectory":    {citeRead, []basetest.Option{basetest.In("work")}},
		"installed subdirectory": {citeInstalled, []basetest.Option{basetest.In("work")}},
	} {
		t.Run(name, func(t *testing.T) {
			w, _, _ := c.project.ReadOnly(t, c.opts...)
			subject := "work/subject.md"
			if w.Cwd != w.Root {
				subject = "subject.md"
			}
			first := base.Call(w, shard.CiteResolveVerb, subject)
			if first.Exit != 0 || string(first.Printed) != citeProjectBlock || len(first.PrintedErr) != 0 {
				t.Errorf("exit %d\n-- stdout\n%s-- stderr\n%s", first.Exit, first.Printed, first.PrintedErr)
			}
			if first.Values != nil || len(first.Findings) != 0 {
				t.Errorf("values or findings came back: %+v", first)
			}
			second := base.Call(w, shard.CiteResolveVerb, filepath.Join(w.Root, "work/subject.md"))
			if string(second.Printed) != string(first.Printed) {
				t.Errorf("a second run gave other bytes:\n%s", second.Printed)
			}
		})
	}
}

// Must-not 4, 5, 6: what cannot be answered is exit 2 with nothing on Stdout.
func TestCiteResolveRefusals(t *testing.T) {
	refused := func(t *testing.T, r base.Result, want string) {
		t.Helper()
		if r.Exit != 2 || len(r.Printed) != 0 || !strings.Contains(string(r.PrintedErr), want) ||
			strings.Count(string(r.PrintedErr), "\n") != 1 {
			t.Errorf("exit %d, stdout %q, stderr %q; want exit 2 and one line holding %q", r.Exit, r.Printed, r.PrintedErr, want)
		}
	}
	t.Run("no argument", func(t *testing.T) {
		w, _ := basetest.World(t)
		refused(t, base.Call(w, shard.CiteResolveVerb), "usage: cite resolve <subject-file>")
	})
	t.Run("a missing subject file among readable ones", func(t *testing.T) {
		w, _, _ := citeRead.ReadOnly(t)
		refused(t, base.Call(w, shard.CiteResolveVerb, "work/subject.md", "work/none.md"), "cannot read subject file: work/none.md")
	})
	t.Run("a directory as subject file", func(t *testing.T) {
		w, _, _ := citeRead.ReadOnly(t)
		refused(t, base.Call(w, shard.CiteResolveVerb, "work"), "cannot read subject file: work")
	})
	t.Run("an unreadable subject file", func(t *testing.T) {
		if os.Getuid() == 0 {
			t.Skip("the super-user reads every file")
		}
		w, _, _ := citeCopied.Copy(t)
		if err := os.Chmod(filepath.Join(w.Root, "work/subject.md"), 0o000); err != nil {
			t.Fatal(err)
		}
		refused(t, base.Call(w, shard.CiteResolveVerb, "work/subject.md"), "cannot read subject file: work/subject.md")
	})
	t.Run("a repository that tracks nothing", func(t *testing.T) {
		w, _ := basetest.World(t)
		citePut(t, w.Root, "subject.md", "`a/b.py`\n")
		refused(t, base.Call(w, shard.CiteResolveVerb, "subject.md"), "no tracked file")
	})
	t.Run("outside a work tree", func(t *testing.T) {
		w, _ := basetest.World(t)
		citePut(t, w.Root, "subject.md", "`a/b.py`\n")
		if err := os.RemoveAll(filepath.Join(w.Root, ".git")); err != nil {
			t.Fatal(err)
		}
		// a ceiling keeps git from finding a repository above the temporary directory
		run := w.Run
		w.Run = func(c base.Cmd) base.Out {
			c.Env = append(c.Env, "GIT_CEILING_DIRECTORIES="+filepath.Dir(w.Root))
			return run(c)
		}
		refused(t, base.Call(w, shard.CiteResolveVerb, "subject.md"), "not inside a git work tree")
	})
}

// A second worktree answers for its own files.
func TestCiteResolveSecondWorktree(t *testing.T) {
	w, _, places := citeCopied.CopyToChange(t, basetest.OnlyThisTest)
	other := places["second"]
	citePut(t, other, "only/here.py", "x\n")
	if err := citeGit(w, other, "add", "-A"); err != nil {
		t.Fatal(err)
	}
	citePut(t, other, "s.md", "`only/here.py` and `here.py` and `local/ignored.py`\n")
	w2 := w
	w2.Root, w2.Cwd = other, other
	r := base.Call(w2, shard.CiteResolveVerb, filepath.Join(other, "s.md"))
	want := "cited-paths: 1 subject file(s), 3 cited, 1 found, 1 resolved by suffix, 0 ambiguous, 1 absent\n" +
		"SUFFIX here.py only/here.py\n" +
		"ABSENT local/ignored.py\n"
	if r.Exit != 0 || string(r.Printed) != want {
		t.Errorf("exit %d\n%s%s", r.Exit, r.Printed, r.PrintedErr)
	}
}

// The verb gives the bytes and exit the shell program gave (recorded in testdata/answers, without what it printed as
// errors) for a subject that holds every strip and drop of the span rule, run from the project root. The one input left out is the shell's defect: a
// backticked word with no dot that ends in the letters of an extension (the shell calls `fetch` a path).
func TestCiteResolveAgreesWithTheShell(t *testing.T) {
	w, _, _ := citeCopied.Copy(t)
	wide := strings.Join([]string{
		"`core/scripts/look.py:3` `core/scripts/look.py:3-9` `core/scripts/look.py::test_x` `./core/scripts/look.py`",
		"`scripts/look.py).` `util.py,` `lib/util.py;` `hooks/util.py:` `core/gone.py` `gone/dir/` `core/hooks`",
		"`main..HEAD` `HEAD:core/x.py` `https://example.com/a.md` `core/*.py` `<root>/a.py` `$HOME/a.py`",
		"`/abs/a.py` `~/a.py` `-rf/a.py` `Makefile` `x.zzz` `two words` `a/b,c.py` `core/{a,b}.py` `it's/a.py`",
		"`local/ignored.py` `local` `.gitignore` `work/subject.md` `subject.md` `a.yaml` `a.yml` `.env`",
		"bare core/scripts/look.py:4 is no cite here; `core/scripts/look.py` again",
		"`local/ignored.py/` `core/scripts/look.py/` `local/` `core/hooks/` `look.py/`",
		"`core/a?.py` `core/[ab].py` `a/^b.py` `a/b=c.py` `a/\"b\".py` `a/b|c.py` `core/]b.py`",
	}, "\n") + "\n"
	second := "`core/gone.py` first here, `util.py` again, `core/scripts/lib` new, `lib` too\n"
	citePut(t, w.Root, "work/wide.md", wide)
	citePut(t, w.Root, "work/second.md", second)
	calls := basetest.Kept(t, 4).Calls(t, "{ROOT}", w.Root)
	ask := func(args ...string) basetest.KeptAnswer {
		t.Helper()
		return calls.Answer(append(args, wide, second)...)
	}
	for _, args := range [][]string{
		{"work/wide.md"},
		{"work/second.md", "work/wide.md"},
		{"work/none.md"},
		{},
	} {
		sh := ask(args...)
		r := base.Call(w, shard.CiteResolveVerb, args...)
		if r.Exit != sh.Exit || string(r.Printed) != sh.Out {
			t.Errorf("%q differs\n-- go, exit %d\n%s%s\n-- shell, exit %d\n%s", args,
				r.Exit, r.Printed, r.PrintedErr, sh.Exit, sh.Out)
		}
		if sh.Exit == 0 && len(sh.Out) == 0 {
			t.Errorf("%q: the shell printed nothing: the comparison compared nothing", args)
		}
	}
}

// Must-not 1, 2 (tip reading D2, D4): a file cited with a closing slash is not there; a path under a
// directory that cannot be read is exit 2 and no block, unless it is tracked as cited.
func TestCiteResolveSlashAndUnreadable(t *testing.T) {
	w, _, _ := citeCopied.Copy(t)
	citePut(t, w.Root, "work/slash.md", "`local/ignored.py/` `local/ignored.py` `local/` `core/scripts/look.py`\n")
	r := base.Call(w, shard.CiteResolveVerb, "work/slash.md")
	want := "cited-paths: 1 subject file(s), 4 cited, 3 found, 0 resolved by suffix, 0 ambiguous, 1 absent\nABSENT local/ignored.py/\n"
	if r.Exit != 0 || string(r.Printed) != want {
		t.Errorf("exit %d\n%s%s", r.Exit, r.Printed, r.PrintedErr)
	}
	if os.Getuid() == 0 {
		t.Skip("the super-user reads every directory")
	}
	for _, d := range []string{"local", "core/scripts"} {
		dir := filepath.Join(w.Root, d)
		if err := os.Chmod(dir, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(dir, 0o755) })
	}
	citePut(t, w.Root, "work/tracked.md", "`core/scripts/look.py` is tracked as cited\n")
	r = base.Call(w, shard.CiteResolveVerb, "work/tracked.md")
	if r.Exit != 0 || !strings.HasPrefix(string(r.Printed), "cited-paths: 1 subject file(s), 1 cited, 1 found,") {
		t.Errorf("a tracked path under an unreadable directory: exit %d\n%s%s", r.Exit, r.Printed, r.PrintedErr)
	}
	r = base.Call(w, shard.CiteResolveVerb, "work/slash.md")
	if r.Exit != 2 || len(r.Printed) != 0 || !strings.Contains(string(r.PrintedErr), "cannot tell whether a cited path is there: local/ignored.py/") {
		t.Errorf("an untracked path under an unreadable directory: exit %d\n%s%s", r.Exit, r.Printed, r.PrintedErr)
	}
}

// The names are resolved against the project's own tracked files: another repository's GIT_DIR is refused, and its
// index is not read.
func TestCiteResolveInheritedGitDir(t *testing.T) {
	w, _, _ := citeRead.ReadOnly(t)
	twin := basetest.Twin(t, w)
	for _, c := range []struct {
		name, value string
		exit        int
	}{{"GIT_DIR", w.Root + "/.git", 0}, {"GIT_INDEX_FILE", filepath.Join(t.TempDir(), "none"), 0}, {"GIT_DIR", twin, 2}, {"GIT_DIR", twin + "/nowhere", 2}} {
		got := base.Call(basetest.Inherit(w, c.name, c.value), shard.CiteResolveVerb, "work/subject.md")
		if got.Exit != c.exit || c.exit == 0 && string(got.Printed) != citeProjectBlock ||
			c.exit == 2 && (len(got.Printed) != 0 || !strings.Contains(string(got.PrintedErr), "environment's GIT_DIR")) {
			t.Errorf("%s=%s: exit %d %s%s", c.name, c.value, got.Exit, got.Printed, got.PrintedErr)
		}
	}
}
