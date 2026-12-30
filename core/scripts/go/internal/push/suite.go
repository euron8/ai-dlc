package push

import (
	"errors"
	"fmt"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

const (
	suiteTitle = "fixture suite (the project's own tests, " + testsDir + "/*/" + driverName + ")"
	driverName = "run" + ".sh"
	midPull    = ".claude/.ai-dlc-applying"
)

// midPullText says how a pull that is half done is ended. The verb is the update program's.
const midPullText = `   ` + midPull + ` exists: this tree is in the middle of a pull, and its tests would report
   failures that are neither a regression nor your fault. They were not run.

   The pull was never stamped. Its manifest says why: read its DECISION restamp-withheld row.
     - a file could not be placed: fix the paths that row names, then run /ai-dlc-update again
     - rows were handed back to you: settle each of them, then run the command that row prints
     - no such row: the pull was applied and never finished
   What finishes it is

     ` + base.UpdateProgramPath + ` pull finish

   with the arguments the pull printed. Do not push a tree a pull has half changed. Only when that pull was
   given up and the tree is known to be good, remove the marker by hand: rm ` + midPull + `
`

// testStep runs the drivability rule and the project's own tests. red is what is wrong beside the tests' ends.
func testStep(w base.World, rows []Row, shipped map[string]bool) (red bool, ends []testEnd) {
	fail := func(format string, a ...any) (bool, []testEnd) {
		fmt.Fprintf(w.Stdout, format+"\n   FAIL\n", a...)
		return true, nil
	}
	if _, err := w.FS.Lstat(w.Root + "/" + midPull); err == nil {
		header(w.Stdout, suiteTitle)
		fmt.Fprint(w.Stdout, midPullText)
		return fail("")
	} else if !base.NothingThere(err) {
		header(w.Stdout, suiteTitle)
		return fail("   whether a pull is half done cannot be told: %s", why(err))
	}
	dirs, there, err := readTests(w)
	if err != nil || !there {
		header(w.Stdout, suiteTitle)
		if err != nil {
			return fail("   the tests cannot be listed: %s", why(err))
		}
		fmt.Fprintf(w.Stdout, "   there is no %s directory: 0 tests to run\n   PASS\n", testsDir)
		return false, nil
	}
	declared := "0"
	for _, r := range rows {
		if r.When == WithTests {
			bad, res := runRow(w, r, nil, shipped)
			red = red || bad
			if n := res.Values["declared"]; n != "" {
				declared = n
			}
		}
	}

	header(w.Stdout, suiteTitle)
	s := sortTests(dirs, shipped)
	for _, n := range s.Left {
		fmt.Fprintf(w.Stdout, "   left over  %s/%s: AI/DLC once installed a test directory of this name; it is not run. Give it another name if the test is yours. Look in it before you delete it: a file that git does not hold would be lost. `%s` names the files in it that AI/DLC did not ship.\n", testsDir, n, base.UpdateCommand("replaced"))
	}
	for _, n := range s.Declares {
		fmt.Fprintf(w.Stdout, "   note  %s holds an inputs.decl: the test is run plainly, and that list is no longer enforced.\n", base.ShownName(n))
	}
	fmt.Fprintf(w.Stdout, "   %d of the project's tests to run, %d left over from AI/DLC and not run, %s declared to have no driver\n", len(s.Run), len(s.Left), declared)
	ends, bad := runSuite(w, s.Run)
	return red || bad, ends
}

// readTests lists the project's test directories. A name that starts with a dot is no test.
func readTests(w base.World) (dirs []testDir, there bool, err error) {
	at := w.Root + "/" + testsDir
	st, err := w.FS.Stat(at)
	if base.NothingThere(err) || err == nil && !st.IsDir {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	names, err := w.FS.ReadDir(at)
	if err != nil {
		return nil, false, err
	}
	file := func(p string) (bool, error) {
		st, err := w.FS.Stat(p)
		if base.NothingThere(err) {
			return false, nil
		}
		return err == nil && st.IsRegular, err
	}
	for _, n := range names {
		if n[0] == '.' {
			continue
		}
		st, err := w.FS.Stat(at + "/" + n)
		if base.NothingThere(err) || err == nil && !st.IsDir {
			continue
		}
		if err != nil {
			return nil, false, err
		}
		d := testDir{Name: n}
		if d.Driver, err = file(at + "/" + n + "/" + driverName); err != nil {
			return nil, false, err
		}
		if d.Declares, err = file(at + "/" + n + "/inputs.decl"); err != nil {
			return nil, false, err
		}
		dirs = append(dirs, d)
	}
	return dirs, true, nil
}

// testRun is what every test of one push shares.
type testRun struct {
	w     base.World
	tmp   string // the push's own temporary directory
	depth int
	stall time.Duration
}

type testResult struct {
	i   int
	end testEnd
}

// runSuite runs the tests, several at once, and prints each end as it comes and then all of them in order.
// ends has one entry for each name; bad says that the suite could not be run at all.
func runSuite(w base.World, names []string) (ends []testEnd, bad bool) {
	depth, width, badJobs := pool(w.Env("PREPUSH_POOL_DEPTH"), w.Env("AI_DLC_FIXTURE_JOBS"))
	if badJobs {
		fmt.Fprintf(w.Stdout, "   AI_DLC_FIXTURE_JOBS is no number of tests; %d run at once\n", defaultWidth)
	}
	secs, badStall := stall(w.Env("AI_DLC_POOL_STALL"))
	if badStall {
		fmt.Fprintf(w.Stdout, "   AI_DLC_POOL_STALL is not between 1 and 99999; a test may go %d seconds without progress\n", defaultStall)
	}
	if depth >= 2 {
		fmt.Fprintf(w.Stdout, "   FAIL  tests refused: nested at depth %d, a push started by a push that a test started runs no tests\n", depth)
		return nil, true
	}
	if len(names) == 0 {
		fmt.Fprintln(w.Stdout, "   PASS")
		return nil, false
	}
	tmp, remove, err := tempRoot(w)
	if err != nil {
		fmt.Fprintf(w.Stdout, "   FAIL  no temporary directory could be made: %s\n", why(err))
		return nil, true
	}
	defer remove(w) // before the push says how it ended: after that nothing but the record is written
	run := testRun{w: w, tmp: tmp, depth: depth, stall: time.Duration(secs) * time.Second}
	if width == 0 || width > len(names) {
		width = len(names)
	}
	ends = run.all(names, width)

	var failed []int
	for i, end := range ends {
		switch end {
		case testPass:
			fmt.Fprintf(w.Stdout, "   ok    %s\n", base.ShownName(names[i]))
			continue
		case testFail:
			fmt.Fprintf(w.Stdout, "   FAIL  %s\n", base.ShownName(names[i]))
		case testStuck:
			fmt.Fprintf(w.Stdout, "   REFUSED  %s  (no output and no new file for %d s; stopped)\n", base.ShownName(names[i]), secs)
		default:
			fmt.Fprintf(w.Stdout, "   FAIL  %s  (no verdict recorded)\n", base.ShownName(names[i]))
		}
		failed = append(failed, i)
	}
	if len(failed) == 0 {
		fmt.Fprintln(w.Stdout, "   PASS")
		return ends, false
	}
	run.keepFailures(names, failed)
	fmt.Fprintf(w.Stdout, "   FAIL  (%d of %d tests)\n", len(failed), len(names))
	return ends, false
}

// all runs the tests, width at once. It returns when every one has ended.
func (r testRun) all(names []string, width int) []testEnd {
	next, came := make(chan int), make(chan testResult)
	var workers sync.WaitGroup
	for n := 0; n < width; n++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for i := range next {
				came <- testResult{i, r.one(i, names[i])}
			}
		}()
	}
	go func() {
		for i := range names {
			next <- i
		}
		close(next)
		workers.Wait()
		close(came)
	}()
	ends := make([]testEnd, len(names))
	n := 0
	for c := range came {
		n++
		ends[c.i] = c.end
		fmt.Fprintf(r.w.Stdout, "   done %d/%d  %s %s\n", n, len(names), [...]string{"NO-VERDICT", "PASS", "FAIL", "REFUSED"}[c.end], base.ShownName(names[c.i]))
	}
	return ends
}

func (r testRun) logOf(i int) string { return r.tmp + "/log" + strconv.Itoa(i) }

// one runs one test: from the project's root, with nothing to read, a temporary directory of its own, and
// none of the names that would point git or our programs at the tree being pushed.
func (r testRun) one(i int, name string) (end testEnd) {
	log := &testLog{fs: r.w.FS, path: r.logOf(i)}
	defer func() {
		if p := recover(); p != nil {
			fmt.Fprintf(log, "\nai-dlc-push: panic: %v\n", p)
			end = testLost
		}
	}()
	tmp := r.tmp + "/t" + strconv.Itoa(i)
	if err := r.w.FS.Mkdir(tmp, 0o700); err != nil {
		fmt.Fprintf(log, "ai-dlc-push: the test was not started: %v\n", err)
		return testLost
	}
	var last progress
	out := r.w.Run(base.Cmd{
		Dir: r.w.Root,
		// git ignores the signal of a broken pipe for what it starts, this program's runtime does not.
		Argv:  []string{"bash", "-c", `trap "" PIPE; exec bash "$1" < /dev/null`, "ai-dlc-push", testsDir + "/" + name + "/" + driverName},
		Env:   []string{"TMPDIR=" + tmp, "PREPUSH_POOL_DEPTH=" + strconv.Itoa(r.depth+1)},
		Unset: append(base.GitVars(), "AI_DLC_PROJECT_ROOT", "AI_DLC_ENTRY_DIR"),
		Idle:  r.stall,
		Alive: func() bool {
			now := progressIn(r.w.FS, tmp)
			moved := now != last
			last = now
			return moved
		},
		Stdout: log, Stderr: log,
	})
	if err := log.failed(); err != nil {
		fmt.Fprintf(r.w.Stderr, "pre-push: the output of %s was not kept whole: %s\n", base.ShownName(name), why(err))
	}
	switch {
	case errors.Is(out.Err, base.ErrIdle):
		return testStuck
	case out.Err != nil:
		fmt.Fprintf(log, "ai-dlc-push: the test could not be run: %v\n", out.Err)
		return testLost
	case out.Exit != 0:
		return testFail
	}
	return testPass
}

// progressIn measures what is under a test's temporary directory. What cannot be read counts for nothing.
func progressIn(fs base.FS, dir string) progress {
	var p progress
	names, _ := fs.ReadDir(dir)
	for _, n := range names {
		st, err := fs.Lstat(dir + "/" + n)
		if err != nil {
			continue
		}
		p.Entries++
		if st.IsDir {
			in := progressIn(fs, dir+"/"+n)
			p.Entries, p.Bytes = p.Entries+in.Entries, p.Bytes+in.Bytes
		} else {
			p.Bytes += st.Size
		}
	}
	return p
}

// testLog appends what a test writes to a file. A write that fails is noted and the test goes on: its
// output is lost, not its verdict.
type testLog struct {
	fs   base.FS
	path string
	mu   sync.Mutex
	err  error
}

func (l *testLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.fs.Append(l.path, p, 0o600); err != nil && l.err == nil {
		l.err = err
	}
	return len(p), nil
}

func (l *testLog) failed() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.err
}

// tempRoot makes the push's temporary directory, under TMPDIR when that is short enough and else under
// /tmp. remove takes it away, once. A program that ends before that is done, or in the middle of it, does it at
// its exit: after a signal the call that was waiting for the command never returns, so nothing is held over it.
func tempRoot(w base.World) (at string, remove func(base.World), err error) {
	var under []string
	if t := w.Env("TMPDIR"); t != "" {
		if p, err := base.PhysicalPath(w.FS, w.Cwd, t); err == nil && shortEnough(p) {
			under = append(under, p)
		}
	}
	var last error
	for _, dir := range append(under, "/tmp") {
		out := w.Run(base.Cmd{Argv: []string{"mktemp", "-d", dir + "/fx.XXXXXX"}})
		made := base.TrimSpaceC(string(out.Stdout))
		if out.Err == nil && out.Exit == 0 && made != "" {
			var done atomic.Bool
			remove := func(w base.World) {
				if done.Load() {
					return
				}
				if out := w.Run(base.Cmd{Argv: []string{"rm", "-rf", made}}); out.Err != nil || out.Exit != 0 {
					fmt.Fprintf(w.Stderr, "pre-push: %s was not removed: %s\n", base.ShownName(made), base.ShownName(base.TrimSpaceC(string(out.Stderr))))
				}
				done.Store(true)
			}
			w.AtExit(remove)
			return made, remove, nil
		}
		if last = out.Err; last == nil {
			last = errors.New(base.TrimSpaceC(string(out.Stderr)))
		}
	}
	return "", nil, last
}

const (
	keptCopies  = 20      // dated copies of the failure log
	keptOfALog  = 4 << 20 // bytes of one test's output kept in it
	stampFormat = "20060102T150405Z"
)

// keepFailures writes the output of every test that did not pass to the failure log, in the directory all
// worktrees of the repository share, and a dated copy beside it.
func (r testRun) keepFailures(names []string, failed []int) {
	w := r.w
	lost := func(err error) { fmt.Fprintf(w.Stderr, "pre-push: the failure log was not written: %s\n", why(err)) }
	common, err := record.GitCommonDir(w, w.Root)
	if err != nil {
		lost(err)
		return
	}
	var text []byte
	for _, i := range failed {
		text = fmt.Appendf(text, "===== %s =====\n", base.ShownName(names[i]))
		st, err := w.FS.Stat(r.logOf(i))
		var log []byte
		if err == nil {
			log, err = w.FS.ReadTail(r.logOf(i), keptOfALog)
		}
		switch {
		case base.NothingThere(err):
			text = append(text, "(it wrote nothing)\n"...)
		case err != nil:
			text = fmt.Appendf(text, "(its output cannot be read: %v)\n", err)
		case int64(len(log)) < st.Size:
			text = fmt.Appendf(text, "(the last %d of %d bytes)\n", len(log), st.Size)
		}
		text = append(text, log...)
		if n := len(text); text[n-1] != '\n' {
			text = append(text, '\n')
		}
	}
	at := common + "/" + failuresName
	if err := w.FS.WriteFile(at, text, 0o644); err != nil {
		lost(err)
		return
	}
	fmt.Fprintf(w.Stdout, "   captured output for the failing test(s): %s\n", base.ShownName(at))
	copied := at + "." + w.Now().UTC().Format(stampFormat) + "." + strconv.Itoa(w.Pid)
	if err := w.FS.WriteFile(copied, text, 0o644); err != nil {
		lost(err)
		return
	}
	kept, err := w.FS.ReadDir(common)
	if err != nil {
		return // the copies are there; only the old ones stay longer
	}
	for _, n := range oldFailures(kept, keptCopies) {
		w.FS.Remove(common + "/" + n)
	}
}
