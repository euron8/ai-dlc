package update

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/basetest/routine"
)

// classifyTempFS answers for one name as a row says, and tells what is asked to be made there.
type classifyTempFS struct {
	base.FS
	at         string
	look, fail error        // what Lstat and Mkdir answer for it; nil: the disk's own
	making     func(string) // called before it is made
}

func (f classifyTempFS) Lstat(p string) (base.Info, error) {
	if f.look != nil && filepath.Base(p) == f.at {
		return base.Info{}, &fs.PathError{Op: "lstat", Path: p, Err: f.look}
	}
	return f.FS.Lstat(p)
}

func (f classifyTempFS) Mkdir(p string, mode uint32) error {
	if filepath.Base(p) == f.at {
		f.making(p)
		if f.fail != nil {
			return &fs.PathError{Op: "mkdir", Path: p, Err: f.fail}
		}
	}
	return f.FS.Mkdir(p, mode)
}

// A temporary directory has a random name and is made new. Without the name, or where the name is taken, whoever wants it refuses in
// plain words, asks for no worktree and leaves what is there alone. No command is started to make it.
func TestClassifyTempRefused(t *testing.T) {
	basetest.Beside(t)
	const hex = "30313233343536373839616263646566"
	p := newClassifyPulled(t, nil)
	tmp := t.TempDir()
	p.c.SetEnv("TMPDIR", tmp)
	verbs := "check adjudication series\ncheck snapshot-conservation\ncheck suppressions\nprovenance check\n"
	rules, rc, refs := classifyPair(t, classifyRuleTree(verbs, "exit 0\n"), classifyRuleTree(verbs, "exit 1\n"), classifyFiles{"docs/x.md": "x\n"})
	rc.SetEnv("TMPDIR", tmp)
	all := []byte("0123456789abcdef")
	known := func(b []byte) error {
		if len(b) != len(all) {
			return fmt.Errorf("%d bytes asked for", len(b))
		}
		copy(b, all)
		return nil
	}
	name := fmt.Sprintf("ai-dlc-classify.%d.%s", p.w.Pid, hex)
	for _, c := range []struct {
		name  string
		fill  func(b []byte) error
		taken bool
		look  error  // what the look at the name answers
		fail  error  // what the making answers
		said  string // empty: it goes on
	}{
		{"all of it is read", known, false, nil, nil, ""},
		{"there are no random bytes", func(b []byte) error { copy(b, all); return errors.New("not permitted") }, false, nil, nil, "no random name could be made: not permitted"},
		{"the name cannot be looked at", known, false, fs.ErrPermission, nil, name + " could not be made: lstat "},
		{"it cannot be made", known, false, nil, fs.ErrPermission, name + " could not be made: mkdir "},
		{"the name is taken", known, true, nil, nil, name + " could not be made: the name is taken"},
	} {
		if c.taken {
			put(t, tmp, name+"/theirs", "x")
		}
		added := 0
		var made, gits, mkdirs atomic.Int64       // the comparison starts commands on two goroutines
		var exits []func(base.World)              // what the end of the program calls
		stands := func(w base.World) base.World { // its random bytes are the row's
			run := w.Run
			w.FS = base.FSOver(classifyTempFS{FS: w.FS, at: name, look: c.look, fail: c.fail, making: func(string) { made.Add(1) }}, w.FS)
			w.Random = c.fill
			w.Run = func(k base.Cmd) base.Out {
				if strings.Contains(strings.Join(k.Argv, " "), "worktree add") {
					added++
				}
				switch filepath.Base(k.Argv[0]) {
				case "git":
					gits.Add(1)
				case "mkdir":
					mkdirs.Add(1)
				}
				return run(k)
			}
			w.AtExit = func(f func(base.World)) { exits = append(exits, f) }
			return w
		}
		w := stands(p.w)
		for _, by := range []struct {
			name, says string
			git        bool // it starts git where it goes on
			ask        func() string
		}{
			{"the comparison", "no place for temporary files: ", true, func() string {
				res, out, _ := classifyCall(t, w, p.c, ClassifyDiffVerb, "--dist", p.r.Dist.Dir(), "--base", p.r.Base, "--theirs", p.r.Theirs)
				if want := map[bool]int{true: 1, false: 2}[c.said == ""]; res.Exit != want || (added == 1) != (c.said == "") {
					t.Errorf("%s: %d worktrees asked for, %+v\n%s", c.name, added, res, out)
				}
				return out
			}},
			{"the rules", "no place for temporary files: ", false, func() string {
				return fmt.Sprintf("%+v", ClassifyPredicates(stands(rules), refs).Refusals)
			}},
			{"the blocks", "", true, func() string {
				blocks, err := ClassifyBlocks(w, []byte("a\n"), []byte("b\n"))
				if (len(blocks) == 1) != (err == nil) {
					t.Errorf("%s: %+v %v", c.name, blocks, err)
				}
				return fmt.Sprint(err)
			}},
		} {
			made.Store(0)
			gits.Store(0)
			mkdirs.Store(0)
			got := by.ask()
			if tries := c.said == "" || c.fail != nil; (made.Load() > 0) != tries || mkdirs.Load() != 0 || c.said == "" && by.git && gits.Load() == 0 {
				t.Errorf("%s, %s: asked %d times for the directory; %d starts of git, %d of mkdir", by.name, c.name, made.Load(), gits.Load(), mkdirs.Load())
			}
			for _, f := range slices.Backward(exits) {
				f(p.w)
			}
			exits = nil
			if c.said != "" && (!strings.Contains(got, by.says) || !strings.Contains(got, c.said) || strings.Contains(got, "<nil>")) {
				t.Errorf("%s, %s: %s", by.name, c.name, got)
			}
			if c.said == "" && (strings.Contains(got, "no random name") || strings.Contains(got, "could not be made")) {
				t.Errorf("%s, %s: refused: %s", by.name, c.name, got)
			}
			left, err := os.ReadDir(tmp)
			if want := map[bool]int{true: 1}[c.taken]; err != nil || len(left) != want {
				t.Errorf("%s, %s: left in the directory for temporary files: %v %v", by.name, c.name, left, err)
			}
			if text, err := os.ReadFile(filepath.Join(tmp, name, "theirs")); c.taken && string(text) != "x" {
				t.Errorf("%s, %s: another's file is gone: %q %v", by.name, c.name, text, err)
			}
		}
	}
}

// A signal beside the making of a temporary directory: the program ends, no directory of its own is left, one that
// had the name before stays, and the verb says nothing more. Each row is where the signal comes.
func TestClassifyTempSignal(t *testing.T) {
	basetest.Beside(t)
	const before, between, making = "before the exit function is given", "before the directory is made", "while it is made"
	for _, c := range []struct {
		name, when string
		taken      bool
	}{
		{before, before, false}, {between, between, false}, {making, making, false}, {between + ", its name taken", between, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			tmp := t.TempDir()
			name := fmt.Sprintf("ai-dlc-classify.7.%x", "0123456789abcdef")
			want := 0
			if c.taken {
				put(t, tmp, name+"/theirs", "x")
				want = 1
			}
			e := base.NewExits()
			w := base.World{Cwd: tmp, Pid: 7, FS: base.OSFS(tmp), Sleep: time.Sleep, Stdout: io.Discard, Stderr: io.Discard,
				Run:    base.OSRunExits(tmp, basetest.CleanEnv, e),
				Env:    func(n string) string { return map[string]string{"TMPDIR": tmp}[n] },
				Random: func(b []byte) error { copy(b, "0123456789abcdef"); return nil },
			}.WithExits(e)
			ending, atExit, sleep := w, w.AtExit, w.Sleep
			ended, exit := make(chan struct{}), 0
			var came atomic.Bool
			signal := func(at string) { // returns when the exit functions are done, or wait for what the verb holds
				if at != c.when || !came.CompareAndSwap(false, true) {
					return
				}
				if _, err := os.Lstat(filepath.Join(tmp, name)); !c.taken && !os.IsNotExist(err) {
					t.Errorf("the directory was there before the signal: %v", err)
				}
				started := make(chan routine.ID, 1)
				go func() {
					defer close(ended)
					started <- routine.Self()
					exit = base.EndOnSignal(ending, "ai-dlc-update", 15)
				}()
				id := <-started
				routine.Until(classifySignalOver(ended), func() bool {
					return id.WaitsIn(routine.Mutex, "ai-dlc/internal/update.(*classifyTemp).end")
				})
			}
			w.AtExit = func(f func(base.World)) { signal(before); atExit(f) }
			w.Sleep = func(d time.Duration) { sleep(d); signal(between) }
			w.FS = base.FSOver(classifyTempFS{FS: w.FS, at: name, making: func(string) { signal(making) }}, w.FS)
			if !routine.Stops(func() { _, _ = ClassifyBlocks(w, []byte("a\n"), []byte("b\n")) }) {
				t.Error("the verb went on after the signal")
			}
			if !came.Load() {
				t.Fatal("no signal came")
			}
			<-ended
			if exit != 143 {
				t.Errorf("exit %d", exit)
			}
			if text, err := os.ReadFile(filepath.Join(tmp, name, "theirs")); c.taken && string(text) != "x" {
				t.Errorf("another's file is gone: %q %v", text, err)
			}
			if left, err := os.ReadDir(tmp); err != nil || len(left) != want {
				t.Errorf("left in the directory for temporary files: %v %v", left, err)
			}
		})
	}
}
