package checks

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"sync"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

func init() {
	base.Register(base.Verb{Name: MutateVerb, Usage: MutateUsage, Run: Mutate})
}

// mutateEnv is added to the environment of every command the verb starts for the caller: no run leaves a
// compiled copy of the mutated source behind.
var mutateEnv = []string{"PYTHONDONTWRITEBYTECODE=1"}

// mutateGuard holds the target's bytes as they were and is the only way the verb and its exit function
// write the target. One lock orders them: once the bytes were put back, or an exit function has asked for
// them back, the mutant is never written.
type mutateGuard struct {
	mu      sync.Mutex
	closed  bool // no mutant is written from here on
	done    bool // the bytes are back, or were never changed, and the backup is gone
	target  string
	orig    []byte
	mode    uint32
	dir     string // the backup's directory
	backup  string
	restore int // how many times the bytes were written back
}

// write puts the mutant in the target. written is false when the guard is closed: nothing was written.
func (g *mutateGuard) write(fsys base.FS, mutant []byte) (written bool, err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return false, nil
	}
	return true, fsys.WriteFile(g.target, mutant, g.mode)
}

// back closes the guard and puts the target's bytes back, proved by reading them; then the backup goes. The
// reading decides: a target that holds other bytes is written, whether the verb or the test it ran changed
// it, and one that holds its own is left alone. A call after one
// that succeeded does nothing. An error leaves the backup where it is.
func (g *mutateGuard) back(fsys base.FS) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.closed = true
	if g.done {
		return nil
	}
	held := func() bool {
		now, err := fsys.ReadFile(g.target)
		return err == nil && bytes.Equal(now, g.orig)
	}
	if !held() {
		g.restore++
		_ = fsys.WriteFile(g.target, g.orig, g.mode) // the reading below judges it
		if !held() {
			return fmt.Errorf("%s does not hold the bytes it held", base.ShownName(g.target))
		}
	}
	g.done = true
	// The backup is no longer needed; a directory that will not go is left, and says nothing of the run.
	if fsys.Remove(g.backup) == nil {
		_ = fsys.Remove(g.dir)
	}
	return nil
}

// mutateHard prints what a failed restore leaves.
func mutateHard(w base.World, g *mutateGuard) {
	fmt.Fprintf(w.Stderr, "%s: HARD — %s did NOT restore byte-identical.\n", MutateVerb, base.ShownName(g.target))
	fmt.Fprintf(w.Stderr, "  The tree is left MUTATED. The pre-mutation bytes are at: %s\n", base.ShownName(g.backup))
	fmt.Fprintln(w.Stderr, "  Restore that file before running anything else; every later result is")
	fmt.Fprintln(w.Stderr, "  measured against mutated source.")
}

func mutateResult(exit int, outcome string) base.Result {
	return base.Result{Exit: exit, Values: map[string]string{"outcome": outcome}}
}

// mutateCannot prints why nothing was tested and answers that.
func mutateCannot(w base.World, arm, format string, a ...any) base.Result {
	if arm != "" {
		arm = " (" + arm + ")"
	}
	fmt.Fprintf(w.Stderr, "%s: UNEVALUABLE%s — %s\n", MutateVerb, arm, fmt.Sprintf(format, a...))
	return mutateResult(2, MutateUnevaluable)
}

// mutateClearCache removes every `__pycache__` directory under dir, links never followed: a compiled copy
// as old as the source it was made from would be run in place of the mutated source. An error is a cache
// that may still be there. What went away while this looked is no error.
func mutateClearCache(fsys base.FS, dir string) error {
	names, err := fsys.ReadDir(dir)
	if err != nil {
		return mutateGone(err)
	}
	for _, n := range names {
		p := dir + "/" + n
		st, err := fsys.Lstat(p)
		if err != nil {
			if err = mutateGone(err); err != nil {
				return err
			}
			continue
		}
		if !st.IsDir || st.IsLink {
			continue
		}
		next := mutateClearCache
		if n == "__pycache__" {
			next = mutateRemoveTree
		}
		if err := next(fsys, p); err != nil {
			return err
		}
	}
	return nil
}

func mutateGone(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func mutateRemoveTree(fsys base.FS, dir string) error {
	names, err := fsys.ReadDir(dir)
	if err != nil {
		return mutateGone(err)
	}
	for _, n := range names {
		p := dir + "/" + n
		st, err := fsys.Lstat(p)
		switch {
		case err != nil:
			err = mutateGone(err)
		case st.IsDir && !st.IsLink:
			err = mutateRemoveTree(fsys, p)
		default:
			err = mutateGone(fsys.Remove(p))
		}
		if err != nil {
			return err
		}
	}
	return mutateGone(fsys.Remove(dir))
}

// Mutate is `check mutation-red`: it replaces one line of a source file, runs the named test before and
// after, and answers whether the test went from green to red. The file is put back whatever happens, and
// the answer is given only once the file is proved back. Standard output is the capture of the run.
//
// Exit 0, outcome proven: green before, red after. Exit 1, outcome unproven: the test stayed green. Exit
// 2, outcome unevaluable: nothing was tested. Exit 2, outcome restore-failed: the file is still mutated
// and Values["backup"] names the file holding its bytes.
func Mutate(w base.World, args []string) base.Result {
	a, problem := MutateParse(args)
	switch problem {
	case "":
	case "usage":
		res := base.Usage(w, MutateVerb)
		res.Values = map[string]string{"outcome": MutateUnevaluable}
		return res
	default:
		res := mutateCannot(w, "", "%s", problem)
		fmt.Fprintf(w.Stderr, "usage: %s %s\n", MutateVerb, MutateUsage)
		return res
	}
	if MutateNeedsSyntax(a.Target) && a.Syntax == nil {
		return mutateCannot(w, "", "%s is Python source and no --syntax-check was given: hand the command that parses it (--syntax-check '<cmd>'), so a mutant that does not parse is never read as a red test.", base.ShownName(a.Target))
	}

	phys, err := base.PhysicalPath(w.FS, w.Cwd, a.Target)
	if err != nil {
		return mutateCannot(w, "", "no such file: %s", base.ShownName(a.Target))
	}
	st, err := w.FS.Stat(phys)
	if err != nil || !st.IsRegular {
		return mutateCannot(w, "", "no such file: %s", base.ShownName(a.Target))
	}
	tmp := w.Env("TMPDIR")
	if tmp == "" {
		tmp = "/tmp"
	}
	dir := tmp + "/" + MutateBackupName(phys)
	// The lock comes before the first reading: another run on this target may hold it mutated right now.
	unlock, err := w.Lock(base.LockSpec{Dir: dir + ".lock"})
	if err != nil {
		return mutateCannot(w, "", "%s cannot be held for this run alone: %v", base.ShownName(a.Target), err)
	}
	defer unlock()
	orig, err := w.FS.ReadFile(phys)
	if err != nil {
		return mutateCannot(w, "", "unreadable: %s", base.ShownName(a.Target))
	}
	if bytes.IndexByte(orig, 0) >= 0 {
		return mutateCannot(w, "", "%s holds a NUL byte, so its lines are not read as text", base.ShownName(a.Target))
	}
	// Opening the file for a write of nothing says whether this process may write it.
	if err := w.FS.Append(phys, nil, st.Mode); err != nil {
		return mutateCannot(w, "", "not writable, a replay must mutate it: %s", base.ShownName(a.Target))
	}
	if total := MutateLineCount(orig); a.Line > total {
		res := mutateCannot(w, "", "%s has %d line(s), so line %s cannot be mutated.", base.ShownName(a.Target), total, a.LineS)
		fmt.Fprintln(w.Stderr, "  Nothing was changed, so a GREEN run of the named test says nothing about the claim.")
		return res
	}
	mutant, was, _ := MutateReplace(orig, a.Line, a.Repl)
	if was == a.Repl {
		res := mutateCannot(w, "", "the replacement is the line it replaces:")
		fmt.Fprintf(w.Stderr, "    %s:%s  %s\n", base.ShownName(a.Target), a.LineS, was)
		fmt.Fprintln(w.Stderr, "  A mutation that changes nothing cannot kill anything.")
		return res
	}

	g := &mutateGuard{target: phys, orig: orig, mode: st.Mode}
	g.dir = dir
	g.backup = g.dir + "/backup"
	// A backup that holds the target's own bytes is of a run that ended before it changed anything.
	if kept, err := w.FS.ReadFile(g.backup); err == nil && !bytes.Equal(kept, orig) {
		return mutateCannot(w, "", "a backup of an earlier run is still at %s and %s holds other bytes; compare the two, then put the backup back or remove it", base.ShownName(g.backup), base.ShownName(a.Target))
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return mutateCannot(w, "", "cannot tell whether a backup of an earlier run is at %s: %v", base.ShownName(g.backup), err)
	}
	if err := w.FS.Mkdir(g.dir, 0o700); err != nil {
		return mutateCannot(w, "", "cannot make %s: %v", base.ShownName(g.dir), err)
	}
	if err := w.FS.WriteFile(g.backup, orig, 0o600); err != nil {
		return mutateCannot(w, "", "cannot back up %s: %v", base.ShownName(a.Target), err)
	}
	if w.AtExit != nil {
		w.AtExit(func(xw base.World) {
			if err := g.back(xw.FS); err != nil {
				mutateHard(xw, g)
			}
		})
	}
	// Every way out from here puts the bytes back first; a way out that could not is the HARD answer.
	leave := func(res base.Result) base.Result {
		if err := g.back(w.FS); err != nil {
			mutateHard(w, g)
			return base.Result{Exit: 2, Values: map[string]string{"outcome": MutateRestoreFailed, "backup": g.backup}}
		}
		return res
	}
	run := func(argv []string) base.Out {
		return w.Run(base.Cmd{Argv: argv, Env: mutateEnv})
	}
	beside := MutateDirOf(a.Target)
	pytest := MutateIsPytest(a.Test)
	var notes []string
	const skipNote = "skip-check: not applied (no pytest summary line)"
	skipNoted := false

	// The baseline: the named test must be green, or there is no change to see.
	const stale = "a compiled copy under %s could not be cleared, and a run could take it for the source: %v"
	if err := mutateClearCache(w.FS, beside); err != nil {
		return leave(mutateCannot(w, "", stale, base.ShownName(beside), err))
	}
	baseOut := run(a.Test)
	if baseOut.Err != nil {
		res := mutateCannot(w, "", "the named test could not be run before the mutation: %v", baseOut.Err)
		return leave(res)
	}
	if baseOut.Exit != 0 {
		res := mutateCannot(w, "", "the named test is not GREEN before the mutation (exit %d).", baseOut.Exit)
		fmt.Fprintln(w.Stderr, "  A GREEN -> RED transition cannot be read off a run that was already RED.")
		fmt.Fprint(w.Stderr, MutateEvidence("baseline run", baseOut.Stdout, baseOut.Stderr))
		return leave(res)
	}
	if pytest {
		switch MutateSummaryOf(baseOut.Stdout, baseOut.Stderr) {
		case MutateSummaryNoRun:
			res := mutateCannot(w, "no test ran", "the baseline is not GREEN: it ran no test (every selected test was skipped or deselected).")
			fmt.Fprintln(w.Stderr, "  An exit of 0 over a run that put nothing under test is not GREEN. Nothing was mutated.")
			fmt.Fprint(w.Stderr, MutateEvidence("baseline run", baseOut.Stdout, baseOut.Stderr))
			return leave(res)
		case MutateSummaryUnread:
			return leave(mutateCannot(w, "", "the output of the run before the mutation holds a NUL byte, so whether a test ran cannot be read."))
		case MutateSummaryRan:
		default:
			skipNoted = true
		}
	}

	// The caller's parser on the file as it is: it judges the mutant only where it passes this.
	armed := false
	var syntaxNote string
	if a.Syntax != nil {
		out := run(append(append([]string{}, a.Syntax...), a.Target))
		switch {
		case out.Err != nil:
			return leave(mutateCannot(w, "syntax-check", "'%s' could not be run: %v", base.ShownName(a.SyntaxS), out.Err))
		case out.Exit == 0:
			armed = true
		case MutateNeedsSyntax(a.Target):
			res := mutateCannot(w, "syntax-check", "'%s' fails %s as it is (exit %d), so it cannot judge the mutant.", base.ShownName(a.SyntaxS), base.ShownName(a.Target), out.Exit)
			fmt.Fprint(w.Stderr, MutateEvidence("syntax-check of the baseline", out.Stdout, out.Stderr))
			return leave(res)
		default:
			syntaxNote = "syntax-check: not applied (baseline fails it, exit " + strconv.Itoa(out.Exit) + ")"
		}
	}

	// The mutation. A guard an exit function closed writes nothing: the process is ending.
	written, err := g.write(w.FS, mutant)
	if !written {
		return leave(mutateCannot(w, "", "the run was stopped before the mutation; nothing was changed."))
	}
	if err != nil {
		return leave(mutateCannot(w, "", "cannot write %s: %v", base.ShownName(a.Target), err))
	}

	// The mutant is parsed before it is run: one that does not parse is never run.
	refused := false
	var checkOut base.Out
	if armed {
		checkOut = run(append(append([]string{}, a.Syntax...), a.Target))
		if checkOut.Err != nil {
			return leave(mutateCannot(w, "syntax-check", "'%s' could not be run on the mutant: %v", base.ShownName(a.SyntaxS), checkOut.Err))
		}
		refused = checkOut.Exit != 0
	}
	var mutOut base.Out
	norun, unread := false, false
	if !refused {
		if err := mutateClearCache(w.FS, beside); err != nil {
			return leave(mutateCannot(w, "", stale, base.ShownName(beside), err))
		}
		mutOut = run(a.Test)
		if mutOut.Err != nil {
			return leave(mutateCannot(w, "", "the named test could not be run on the mutant: %v", mutOut.Err))
		}
		if pytest {
			switch MutateSummaryOf(mutOut.Stdout, mutOut.Stderr) {
			case MutateSummaryNoRun:
				norun = true
			case MutateSummaryUnread:
				unread = true
			case MutateSummaryRan:
			default:
				skipNoted = true
			}
		}
	}

	// Put the bytes back and prove it, before any answer.
	if err := g.back(w.FS); err != nil {
		mutateHard(w, g)
		return base.Result{Exit: 2, Values: map[string]string{"outcome": MutateRestoreFailed, "backup": g.backup}}
	}

	head := ""
	if out := w.Run(base.Cmd{Dir: beside, Argv: []string{"git", "rev-parse", "HEAD"}, Unset: adoptGitUnset}); out.Err == nil && out.Exit == 0 {
		head = string(bytes.TrimRight(out.Stdout, "\n"))
	}
	if syntaxNote != "" {
		notes = append(notes, syntaxNote)
	}
	if skipNoted {
		notes = append(notes, skipNote)
	}
	body := MutateRun{Cwd: base.ShownName(w.Cwd), Target: base.ShownName(a.Target), LineS: a.LineS, Was: was, Repl: a.Repl, Test: a.Test, Notes: notes}
	capture := func(mutated string) {
		body.Mutated = mutated
		w.Stdout.Write(record.CaptureFormat(record.Capture{Command: MutateCommand(args), Head: head}))
		fmt.Fprint(w.Stdout, MutateBody(body))
	}

	switch {
	case refused:
		capture("not run (the mutant fails --syntax-check)")
		res := mutateCannot(w, "syntax-check", "'%s' passes the baseline and fails the mutated %s.", base.ShownName(a.SyntaxS), base.ShownName(a.Target))
		fmt.Fprintln(w.Stderr, "  A mutant that does not parse is not a claim about the named test.")
		fmt.Fprint(w.Stderr, MutateEvidence("syntax-check of the mutant", checkOut.Stdout, checkOut.Stderr))
		return res
	case norun:
		capture(fmt.Sprintf("exit %d, ran no test (every selected test was skipped or deselected)", mutOut.Exit))
		res := mutateCannot(w, "no test ran", "the mutated run ran no test (every selected test was skipped or deselected).")
		fmt.Fprintln(w.Stderr, "  The mutation changed what pytest selects or skips, so neither a GREEN nor a RED here")
		fmt.Fprintln(w.Stderr, "  is a claim about the named test's assertion.")
		fmt.Fprint(w.Stderr, MutateEvidence("mutated run", mutOut.Stdout, mutOut.Stderr))
		return res
	case unread:
		capture(fmt.Sprintf("exit %d, output not read (it holds a NUL byte)", mutOut.Exit))
		return mutateCannot(w, "", "the output of the mutated run holds a NUL byte, so whether a test ran cannot be read.")
	case mutOut.Exit == 0:
		capture("GREEN (exit 0)")
		fmt.Fprintf(w.Stderr, "UNPROVEN: %s:%s — the named test stayed GREEN under a real mutation.\n", base.ShownName(a.Target), a.LineS)
		fmt.Fprintln(w.Stderr, "  It never reaches that line, or reaches it without asserting on its value")
		fmt.Fprintln(w.Stderr, "  (the coverage-only degenerate). The claimed anchor is not evidence.")
		fmt.Fprint(w.Stderr, MutateEvidence("mutated run", mutOut.Stdout, mutOut.Stderr))
		return mutateResult(1, MutateUnproven)
	case pytest && mutOut.Exit != 1:
		capture(fmt.Sprintf("exit %d (not a pytest test failure)", mutOut.Exit))
		res := mutateCannot(w, "pytest exit", "the mutated run exited %d, and pytest exits 1 for failed tests.", mutOut.Exit)
		fmt.Fprintln(w.Stderr, "  2-5 is an interrupted run, an internal error, a usage error or nothing collected")
		fmt.Fprintln(w.Stderr, "  (a collection error is 2): no assertion in the named test went RED.")
		fmt.Fprint(w.Stderr, MutateEvidence("mutated run", mutOut.Stdout, mutOut.Stderr))
		return res
	}
	capture(fmt.Sprintf("RED (exit %d)", mutOut.Exit))
	fmt.Fprint(w.Stdout, MutateEvidence("mutated run", mutOut.Stdout, mutOut.Stderr))
	fmt.Fprintf(w.Stdout, "PROVEN: %s:%s reproducibly kills the named test.\n", base.ShownName(a.Target), a.LineS)
	return mutateResult(0, MutateProven)
}
