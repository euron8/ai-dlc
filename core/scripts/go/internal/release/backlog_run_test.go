package release

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
)

// A checkout is whole only when the commit's first file is in it with content: a commit whose first file
// is empty gives no checkout a receipt may run in.
func TestBacklogScoreCheckoutWhole(t *testing.T) {
	ledger := pre + entry("1", sh("grep -qx 'needle' src/a.txt"))
	for _, c := range []struct {
		name, first string
		whole       bool
	}{
		{"an empty first file", "", false},
		{"a first file with content", "x\n", true},
	} {
		w, _ := scoreRepo(t, map[string]string{"!first": c.first, "src/a.txt": "alpha\n", ledgerRel: ledger})
		r := scoreRunOf(t, w)
		if v := backlogScoreRules(r); (v.Err == nil) != c.whole {
			t.Errorf("%s: score rules: %+v", c.name, v)
		}
		if v := backlogTraceRule(scoreRunOf(t, w)); (v.Err == nil) != c.whole {
			t.Errorf("%s: access-time rule: %+v", c.name, v)
		}
		// One that is not whole is removed at once; one that is stays, for the next receipt, until the verb ends.
		want := 1
		if c.whole {
			want = 3 // the caller's own, and one of each of the two runs above
		}
		if list := git(t, w, "worktree", "list", "--porcelain"); strings.Count(list, "worktree ") != want {
			t.Errorf("%s: want %d worktrees registered:\n%s", c.name, want, list)
		}
	}
}

// A commit that holds no file gives nothing to show a checkout whole by.
func TestBacklogScoreCommitWithNoFile(t *testing.T) {
	w, _ := scoreRepo(t, map[string]string{"src/a.txt": "alpha\n", ledgerRel: pre + entry("1", sh("grep -qx 'needle' src/a.txt"))})
	git(t, w, "rm", "-r", "-q", "--cached", ".")
	git(t, w, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "-m", "empty")
	if out := git(t, w, "ls-tree", "-r", "HEAD"); out != "" {
		t.Fatalf("the commit still holds files:\n%s", out)
	}
	if v := backlogScoreRules(scoreRunOf(t, w)); v.Err == nil || !strings.Contains(v.Err.Error(), "holds no file") {
		t.Errorf("score rules: %+v", v)
	}
}

// A checkout a receipt locked is removed with the scratch directory.
func TestBacklogWorkRemoveLocked(t *testing.T) {
	w, _ := scoreRepo(t, map[string]string{ledgerRel: pre + entry("1", "verify: manual")})
	r := scoreRunOf(t, w)
	dir, err := r.backlogCheckout(r.Head)
	if err != nil {
		t.Fatal(err)
	}
	git(t, w, "worktree", "lock", dir)
	if list := git(t, w, "worktree", "list", "--porcelain"); strings.Count(list, "worktree ") != 2 || !strings.Contains(list, "locked") {
		t.Fatalf("the checkout is not locked:\n%s", list)
	}
	work, _ := r.backlogWork()
	backlogWorkRemove(w, r.L.Top, work)
	if list := git(t, w, "worktree", "list", "--porcelain"); strings.Count(list, "worktree ") != 1 {
		t.Errorf("a locked checkout stays registered:\n%s", list)
	}
	if _, err := w.FS.Lstat(work); err == nil {
		t.Errorf("the scratch directory stays")
	}
}

// A checkout that cannot be registered is tried again under a new name, a bounded number of times.
func TestBacklogCheckoutTriesAgain(t *testing.T) {
	for _, c := range []struct {
		fail int
		ok   bool
	}{{1, true}, {backlogCheckoutTries - 1, true}, {backlogCheckoutTries, false}} {
		w := traceRepo(t, "true")
		real := w.Run
		adds := 0
		var names []string
		w.Run = func(cmd base.Cmd) base.Out {
			for i, a := range cmd.Argv {
				if a == "worktree" && i+1 < len(cmd.Argv) && cmd.Argv[i+1] == "add" {
					adds++
					names = append(names, cmd.Argv[len(cmd.Argv)-2])
					if adds <= c.fail {
						return base.Out{Exit: 128, Stderr: []byte("fatal: could not create directory\n")}
					}
				}
			}
			return real(cmd)
		}
		r := scoreRunOf(t, w)
		dir, err := r.backlogCheckout(r.Head)
		if (err == nil) != c.ok {
			t.Fatalf("%d failing tries: %q %v", c.fail, dir, err)
		}
		want := c.fail + 1
		if !c.ok {
			want = backlogCheckoutTries
		}
		if adds != want {
			t.Errorf("%d failing tries: %d tries made, want %d", c.fail, adds, want)
		}
		seen := map[string]bool{}
		for _, n := range names {
			if seen[n] || !strings.Contains(filepath.Base(n), "co-"+strconv.Itoa(w.Pid)+"-") {
				t.Errorf("checkout name %s is repeated or not this process's own", n)
			}
			seen[n] = true
		}
		if c.ok {
			if _, err := os.Stat(filepath.Join(dir, "VERSION")); err != nil {
				t.Errorf("the checkout is not there: %v", err)
			}
		}
	}
}

// A receipt runs in a checkout no part of whose path is a git directory, so one that leaves such paths
// out of what it reads still reads its own tree.
func TestBacklogCheckoutOutsideAnyGitDirectory(t *testing.T) {
	w := traceRepo(t, "true")
	r := scoreRunOf(t, w)
	dir, err := r.backlogCheckout(r.Head)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range strings.Split(dir, "/") {
		if part == ".git" {
			t.Errorf("the checkout %s is inside a git directory", dir)
		}
	}
	out := w.Run(r.backlogReceiptCmd(dir, `find "$PWD" -path '*/.git/*' -prune -o -type f -name a.txt -print | grep -q .`, filepath.Join(t.TempDir(), "pid")))
	if out.Err != nil || out.Exit != 0 {
		t.Errorf("a search that leaves git directories out finds nothing in the checkout: %+v", out)
	}
	// A temporary directory that is itself inside one is refused.
	w2, c2 := scoreRepo(t, map[string]string{ledgerRel: pre + entry("1", "verify: manual")})
	c2.SetEnv("TMPDIR", filepath.Join(w2.Root, ".git"))
	if _, err := scoreRunOf(t, w2).backlogWork(); err == nil {
		t.Error("a temporary directory inside a git directory was taken")
	}
	// With none named, /tmp is the place.
	c2.SetEnv("TMPDIR", "")
	root, err := backlogWorkRoot(w2, w2.Root+"/.git")
	if err != nil || !strings.HasPrefix(root, "/private/tmp/"+backlogWorkName+"-") && !strings.HasPrefix(root, "/tmp/"+backlogWorkName+"-") {
		t.Errorf("no temporary directory named: %q %v", root, err)
	}
	if none, err := backlogWorkRoot(w2, ""); err == nil {
		t.Errorf("a repository that is not known was given %s", none)
	}
	if other, _ := backlogWorkRoot(w2, w2.Root+"/other"); other == root || filepath.Dir(other) != filepath.Dir(root) {
		t.Errorf("two repositories share %s", other)
	}
}

// What a process that is gone left in the scratch root is removed by the next run; what a live one holds
// stays; and a run that reads its own process as gone removes nothing.
func TestBacklogWorkSweep(t *testing.T) {
	for _, c := range []struct {
		name       string
		sees       bool
		gone, live bool // whether each directory is there after
	}{{"the process table is read", true, false, true}, {"it is not", false, true, true}} {
		w, ctl := scoreRepo(t, map[string]string{ledgerRel: pre + entry("1", "verify: manual")})
		r := scoreRunOf(t, w)
		root, err := backlogWorkRoot(w, r.Common)
		if err != nil {
			t.Fatal(err)
		}
		gone, live := filepath.Join(root, "999991-1"), filepath.Join(root, "999992-1")
		for _, d := range []string{gone, live} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		ctl.SetAlive(999992, time.Unix(1, 0))
		if c.sees {
			ctl.SetAlive(w.Pid, time.Unix(1, 0))
		} else {
			ctl.SetDead(w.Pid)
		}
		if _, err := r.backlogWork(); err != nil {
			t.Fatal(err)
		}
		_, e1 := os.Stat(gone)
		_, e2 := os.Stat(live)
		if (e1 == nil) != c.gone || (e2 == nil) != c.live {
			t.Errorf("%s: the dead process's directory is there %v, the live one's %v", c.name, e1 == nil, e2 == nil)
		}
	}
}

// A scratch root that is a link to another place, or a file, is refused.
func TestBacklogWorkRootIsItsOwn(t *testing.T) {
	for _, kind := range []string{"link", "file"} {
		w, _ := scoreRepo(t, map[string]string{ledgerRel: pre + entry("1", "verify: manual")})
		r := scoreRunOf(t, w)
		root, err := backlogWorkRoot(w, r.Common)
		if err != nil {
			t.Fatal(err)
		}
		elsewhere := t.TempDir()
		if kind == "link" {
			err = os.Symlink(elsewhere, root)
		} else {
			err = os.WriteFile(root, nil, 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
		if dir, err := r.backlogWork(); err == nil {
			t.Errorf("a scratch root that is a %s was taken: %s", kind, dir)
		}
		if left, _ := os.ReadDir(elsewhere); len(left) != 0 {
			t.Errorf("%s: something was made in the other place: %v", kind, left)
		}
	}
}

// Whether the push changed a phrase in a file is asked of that very path: a repository set to follow
// renames does not make a change under the file's earlier name count.
func TestBacklogEffTouchedIsOfThePathNamed(t *testing.T) {
	w, _ := scoreRepo(t, map[string]string{"src/old.txt": "one\nthe phrase asked for\n", "src/kept.txt": "the phrase asked for\n", ledgerRel: pre + entry("1", "verify: manual")})
	git(t, w, "config", "log.follow", "true")
	put(t, w, "src/old.txt", "one\n")
	put(t, w, "src/kept.txt", "gone\n")
	save(t, w)
	git(t, w, "mv", "src/old.txt", "src/new.txt")
	save(t, w)
	r := scoreRunOf(t, w)
	if r.MergeBase == "" {
		t.Fatal("no merge base")
	}
	tree := backlogEffTreeOf(r)
	if got, err := tree.Touched("src/new.txt", "the phrase asked for"); err != nil || got {
		t.Errorf("a change under the earlier name: %v %v, want false", got, err)
	}
	if got, err := tree.Touched("src/kept.txt", "the phrase asked for"); err != nil || !got {
		t.Errorf("a change in the file named: %v %v, want true", got, err)
	}
}

// A receipt that moves the tree away leaves no scratch directory behind.
func TestBacklogWorkRemoveWithoutTheTree(t *testing.T) {
	w, _ := scoreRepo(t, map[string]string{ledgerRel: pre + entry("1", "verify: manual")})
	r := scoreRunOf(t, w)
	work, err := r.backlogWork()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.FS.Lstat(work); err != nil {
		t.Fatalf("no scratch directory was made: %v", err)
	}
	away := r.L.Top + ".away"
	if err := os.Rename(r.L.Top, away); err != nil {
		t.Fatal(err)
	}
	backlogWorkRemove(w, r.L.Top, work)
	if err := os.Rename(away, r.L.Top); err != nil {
		t.Fatal(err)
	}
	if _, err := w.FS.Lstat(work); err == nil {
		t.Errorf("the scratch directory stays")
	}
}
