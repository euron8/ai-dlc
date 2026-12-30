package update

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/basetest/routine"
)

// classifyCrossFS makes the verb and the exit function delete one tree at the same time, where nothing keeps them apart: the verb
// takes a directory away between the exit function's look at it and its listing of it, and goes no further until the exit function is
// done. Where the two take turns the verb is let on as soon as the exit function waits for it.
type classifyCrossFS struct {
	base.FS
	mu     sync.Mutex
	at     string // the tree; empty: nothing is watched
	sub    string // the first directory in it that the verb lists
	lists  int    // of sub
	gone   bool   // sub is
	paused func() (exit routine.ID)
	ended  func() bool // the exit function is done
}

func (f *classifyCrossFS) is(what func() bool) func() bool {
	return func() bool { f.mu.Lock(); defer f.mu.Unlock(); return what() }
}

func (f *classifyCrossFS) Remove(p string) error {
	f.mu.Lock()
	in, first := f.sub != "" && strings.HasPrefix(p, f.sub+"/"), f.paused
	last := f.sub != "" && p == f.sub
	if in {
		f.paused = nil
	}
	f.mu.Unlock()
	both := f.is(func() bool { return f.lists > 1 })
	if in && first != nil {
		exit := first()
		routine.Until(both, func() bool {
			return exit.WaitsIn(routine.Mutex, "ai-dlc/internal/update.(*classifyTemp).do") ||
				exit.WaitsIn(routine.Mutex, "ai-dlc/internal/update.(*classifyTemp).end") || exit.WaitsIn(routine.Mutex, "sync.(*Once).doSlow")
		})
	}
	err := f.FS.Remove(p)
	if last {
		f.is(func() bool { f.gone = true; return true })()
		if both() {
			routine.Until(f.ended)
		}
	}
	return err
}

func (f *classifyCrossFS) ReadDir(p string) ([]string, error) {
	f.mu.Lock()
	if f.sub == "" && f.at != "" && strings.HasPrefix(p, f.at+"/") {
		f.sub = p
	}
	second := f.sub != "" && p == f.sub
	if second {
		f.lists++
		second = f.lists == 2
	}
	f.mu.Unlock()
	if second {
		routine.Until(f.is(func() bool { return f.gone }))
	}
	return f.FS.ReadDir(p)
}

// A signal while the comparison takes its worktree away, on its normal way out: the program ends, and the exit function takes away
// what is left of it and nothing beside it. Each row is how far the removal had come when the signal came.
func TestClassifyDifferentialSignalAtRemove(t *testing.T) {
	basetest.Beside(t)
	const waits = `; : > "$1"; exec sleep 600`
	for _, c := range []struct {
		name, removal string
		stay          []string // of the directories git keeps for worktrees: what follows the comparison's own name
		relative      bool     // git writes the paths of worktrees relative to each other
	}{
		{"git had removed nothing", ":" + waits, nil, false},
		{"git had removed all of it, and a neighbour took the name", `git worktree remove --force --force "$2"; git worktree add -q --detach "$3/${2##*/}"` + waits, []string{""}, false},
		{"git was in the middle of it, with links to what is outside", `ln -s "$3" "$2/dir" && ln -s "$3/kept" "$2/file" && rm "$2/.git"` + waits, nil, false},
		{"git had refused it, and the comparison was deleting it", `rm "$2/.git"; exit 1`, nil, false},
		{"git was at its own last files, with neighbours of nearly that name", `git worktree add -q --detach "$3/${2##*/}"; own="$(cd "$2" && cd "$(sed "s/^gitdir: //" .git)" && pwd -P)"; mkdir "${own}2"; rm -r "$2"; rm "$own/gitdir"` + waits, []string{"1", "2"}, false},
		{"git was at its own last files, known by a relative path", `git worktree add -q --detach "$3/${2##*/}"; own="$(cd "$2" && cd "$(sed "s/^gitdir: //" .git)" && pwd -P)"; mkdir "${own}2"; rm -r "$2"; rm "$own/gitdir"` + waits, []string{"1", "2"}, true},
		{"git's directory was a link by then", `own="$(cd "$2" && sed "s/^gitdir: //" .git)"; mv "$own" "$own.x"; rm "$own.x/gitdir"; ln -s "$own.x" "$own"` + waits, []string{".x"}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := classifyPulledPlain.copiedToChange(t, basetest.OtherChange("a row sets how git writes the paths of worktrees, and the removals put into the place of git's make worktrees of their own"))
			p.c.SetEnv("TMPDIR", t.TempDir())
			ready, outside := filepath.Join(t.TempDir(), "ready"), ""
			if c.relative {
				git(t, p.w, p.w.Root, "config", "worktree.useRelativePaths", "true")
			}
			e := base.NewExits()
			w := p.w
			w.Run = base.OSRunExits(w.Root, basetest.CleanEnv, e)
			w = w.WithExits(e) // its own: the end of the test does not wait for a stopped undoing
			real, disk := w.Run, w.FS
			verb, signal := make(chan routine.ID, 1), make(chan routine.ID, 2)
			at := ""
			returned, ended, exit := make(chan struct{}), make(chan struct{}), 0
			cross := &classifyCrossFS{FS: disk, ended: classifySignalOver(ended),
				paused: func() routine.ID {
					must(t, os.WriteFile(ready, nil, 0o600))
					return <-signal
				},
			}
			w.FS = base.FSOver(cross, disk)
			w.Run = func(k base.Cmd) base.Out {
				if i := slices.Index(k.Argv, "remove"); i > 0 && k.Argv[i-1] == "worktree" && at == "" {
					at = k.Argv[len(k.Argv)-1]
					outside = filepath.Dir(at) + ".kept" // beside the temporary directory, its name longer by a word
					put(t, outside, "kept", "x")
					if !strings.HasSuffix(c.removal, waits) {
						cross.at = at
					}
					k.Argv = []string{"/bin/sh", "-ec", c.removal, "sh", ready, at, outside}
				}
				return real(k)
			}
			r, err := ClassifyOpen(w, p.r.Dist.Dir(), p.r.Base, p.r.Theirs, p.w.Root)
			must(t, err)

			go func() {
				defer close(returned)
				id := routine.Self()
				verb <- id
				_, _ = ClassifyDifferential(w, r, ClassifyDiffOptions{})
			}()
			routine.Until(func() bool { _, err := os.Stat(ready); return err == nil }, classifySignalOver(returned))
			if classifySignalOver(returned)() {
				t.Fatal("the comparison ended without a signal in its removal")
			}

			started := make(chan routine.ID, 1)
			go func() {
				defer close(ended)
				id := routine.Self()
				signal <- id
				started <- id
				exit = base.EndOnSignal(w, "ai-dlc-update", 15)
			}()
			id, stopped := <-started, <-verb
			hangs := false
			routine.Until(classifySignalOver(ended), func() bool { // the verb is stopped for good, and the undoing waits for what the verb holds
				hangs = stopped.Waits(routine.ForGood) &&
					(id.WaitsIn(routine.Mutex, "sync.(*Once).doSlow") || id.WaitsIn(routine.Mutex, "ai-dlc/internal/update.(*classifyTemp).do"))
				return hangs
			})
			if hangs {
				t.Fatal("the program never ends: its exit function waits for the stopped comparison")
			}
			if name := filepath.Base(at); !strings.HasPrefix(name, "ai-dlc-classify.") || name != filepath.Base(filepath.Dir(at)) { // git's own directory has it, too
				t.Errorf("the worktree is called %q, as another process's may be", name)
			}
			if exit != 143 {
				t.Errorf("exit %d", exit)
			}
			var left, want []string
			names, err := os.ReadDir(filepath.Join(p.w.Root, ".git/worktrees"))
			for _, n := range names {
				left = append(left, n.Name())
			}
			for _, more := range c.stay {
				want = append(want, filepath.Base(at)+more)
			}
			if !slices.Equal(left, want) || err != nil && !os.IsNotExist(err) {
				t.Errorf("git holds the worktrees %q, want %q: %v", left, want, err)
			}
			if _, err := os.Lstat(filepath.Dir(at)); !os.IsNotExist(err) {
				t.Errorf("the temporary directory %s is left: %v", filepath.Dir(at), err)
			}
			if text, err := os.ReadFile(filepath.Join(outside, "kept")); string(text) != "x" {
				t.Errorf("a file outside the worktree is gone: %q %v", text, err)
			}
		})
	}
}

func classifySignalOver(c <-chan struct{}) func() bool {
	return func() bool {
		select {
		case <-c:
			return true
		default:
			return false
		}
	}
}

// classifyLayFS lets the program be ended just before the comparison makes a directory for an ignored file in its worktree.
type classifyLayFS struct {
	base.FS
	under func(p string) bool
	once  *atomic.Bool
	pause func()
}

func (f classifyLayFS) Mkdir(p string, mode uint32) error {
	if f.under(p) && f.once.CompareAndSwap(false, true) {
		f.pause()
	}
	return f.FS.Mkdir(p, mode)
}

// A signal while the project's ignored files are laid into the worktree: the exit function has the last word on the temporary
// directory, and nothing makes it again.
func TestClassifyDifferentialSignalAtLay(t *testing.T) {
	basetest.Beside(t)
	p := newClassifyPulled(t, nil)
	tmp := t.TempDir()
	p.c.SetEnv("TMPDIR", tmp)
	e := base.NewExits()
	w := p.w
	w.Run = base.OSRunExits(w.Root, basetest.CleanEnv, e)
	w = w.WithExits(e)
	ended, returned, exit, laid := make(chan struct{}), make(chan struct{}), 0, &atomic.Bool{}
	w.FS = base.FSOver(classifyLayFS{FS: w.FS, once: laid,
		under: func(p string) bool {
			return strings.Contains(p, "/ai-dlc-classify.") && (strings.HasSuffix(p, "/data") || strings.HasSuffix(p, "/mixed"))
		},
		pause: func() {
			started := make(chan routine.ID, 1)
			go func() {
				defer close(ended)
				started <- routine.Self()
				exit = base.EndOnSignal(w, "ai-dlc-update", 15)
			}()
			id := <-started
			routine.Until(classifySignalOver(ended), func() bool {
				return id.WaitsIn(routine.Mutex, "ai-dlc/internal/update.(*classifyTemp).do") || id.WaitsIn(routine.Mutex, "ai-dlc/internal/update.(*classifyTemp).end")
			})
		},
	}, w.FS)
	r, err := ClassifyOpen(w, p.r.Dist.Dir(), p.r.Base, p.r.Theirs, p.w.Root)
	must(t, err)
	verb := make(chan routine.ID, 1)
	go func() {
		defer close(returned)
		verb <- routine.Self()
		_, _ = ClassifyDifferential(w, r, ClassifyDiffOptions{})
	}()
	if !(<-verb).StopsBefore(returned) || !laid.Load() {
		t.Fatal("the comparison ended without a signal at its first ignored file")
	}
	<-ended
	if exit != 143 {
		t.Errorf("exit %d", exit)
	}
	if left, err := os.ReadDir(tmp); err != nil || len(left) != 0 {
		t.Errorf("left in the directory for temporary files: %v %v", left, err)
	}
	if left := git(t, p.w, p.w.Root, "worktree", "list", "--porcelain"); strings.Count(left, "worktree ") != 1 {
		t.Errorf("git still lists a worktree:\n%s", left)
	}
}

func TestClassifyKeptAt(t *testing.T) {
	const name = "ai-dlc-classify.7.1"
	for link, want := range map[string]string{
		"gitdir: /p/.git/worktrees/" + name + "\n":     "/p/.git/worktrees/" + name,
		"gitdir: /p/.git/worktrees/" + name + "12\n":   "/p/.git/worktrees/" + name + "12",
		"gitdir: ../../.git/worktrees/" + name + "\n":  "../../.git/worktrees/" + name,
		"gitdir: /p/.git/worktrees/base\n":             "",
		"gitdir: /p/.git/worktrees/" + name + "x\n":    "",
		"gitdir: /p/.git/worktrees/x" + name + "\n":    "",
		"gitdir: /p/.git/worktrees/" + name + "/..\n":  "",
		"gitdir: /p/.git/modules/" + name + "\n":       "",
		"gitdir: /p/.git/worktrees/" + name + "\x00\n": "",
		"/p/.git/worktrees/" + name + "\n":             "",
		"":                                             "",
	} {
		if got := classifyKeptAt(link, name); got != want {
			t.Errorf("%q: %q, want %q", link, got, want)
		}
	}
}
