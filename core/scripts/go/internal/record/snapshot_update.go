package record

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"ai-dlc/internal/base"
)

func init() {
	base.Register(base.Verb{Name: SnapshotUpdateVerb, Usage: snapshotCallForm, Run: SnapshotUpdate})
}

// The rules of a higher package the writer asks, by verb name.
const (
	snapshotConservationVerb = "check snapshot-conservation"
	snapshotBudgetVerb       = "check artifact-budget"
	snapshotHeldVerb         = "check held-stories"
)

// The names of the files a call keeps beside the snapshot while it runs, each ending in the process id.
const (
	snapshotCandidateStem = "." + SnapshotName + ".candidate."
	snapshotPayloadStem   = "." + SnapshotName + ".payload."
	snapshotExemptStem    = "." + SnapshotName + ".exempt."
)

// snapshotHistoryHead is the first line of a new history file.
const snapshotHistoryHead = "# Pipeline Snapshot -- History (write-only; never whole-read)\n\n"

const snapshotAttempts = 3

// snapshotEnd is what a call and its exit function share. The exit function removes the files the call
// keeps beside the snapshot; a signal runs it while the call may still be working, and a call's own file
// writes are not stopped by a signal. So each write of the call and the exit function exclude each other,
// and once the exit function has run the call writes nothing more: no file comes back after it was
// removed, and the snapshot and its history are not written after the lock was given up.
type snapshotEnd struct {
	mu    sync.Mutex
	ended bool
}

// errSnapshotEnded is what a write of the call answers once the exit function has run.
var errSnapshotEnded = errors.New("the call was ended by a signal and writes nothing more")

// write runs one file write of the call, unless the exit function has run.
func (e *snapshotEnd) write(do func() error) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.ended {
		return errSnapshotEnded
	}
	return do()
}

// atExit is the call's exit function: it removes the files named, through the World it is handed.
func (e *snapshotEnd) atExit(files []string) func(x base.World) {
	return func(x base.World) {
		e.mu.Lock()
		defer e.mu.Unlock()
		e.ended = true
		for _, f := range files {
			x.FS.Remove(f)
		}
	}
}

// snapshotRun is one call of the writer.
type snapshotRun struct {
	w      base.World
	snap   string
	values map[string]string
}

func (r *snapshotRun) errf(format string, a ...any) { fmt.Fprintf(r.w.Stderr, format, a...) }
func (r *snapshotRun) outf(format string, a ...any) { fmt.Fprintf(r.w.Stdout, format, a...) }

func (r *snapshotRun) result(exit int) base.Result { return base.Result{Exit: exit, Values: r.values} }

// refuse is a call that was wrong: the reason, the usage of the operation that failed to read (if any), and
// nothing written. Exit 2.
func (r *snapshotRun) refuse(msg string, usageOf string) base.Result {
	r.errf("%sREFUSED: %s\n", snapshotSay, base.ShownName(msg))
	if u := snapshotUsage(usageOf); usageOf != "" && u != nil {
		r.errf("%susage of %s:\n%s\n", snapshotSay, usageOf, strings.Join(u, "\n"))
	}
	r.errf("%snothing written.\n", snapshotSay)
	return r.result(2)
}

// refuseRule is a write a rule refused: exit 1, with the one word a caller decides on.
func (r *snapshotRun) refuseRule(word, format string, a ...any) base.Result {
	r.errf("%s%s\n", snapshotSay, base.ShownName(fmt.Sprintf(format, a...)))
	r.values = map[string]string{SnapshotRefusedKey: word}
	return r.result(1)
}

// refuseOp is an operation the engine did not apply.
func (r *snapshotRun) refuseOp(op snapshotOp, ref *snapshotRefusal) base.Result {
	if ref.Detail != "" {
		r.errf("%s%s\n", snapshotSay, base.ShownName(ref.Detail))
	}
	if ref.Word != "" {
		r.values = map[string]string{SnapshotRefusedKey: ref.Word}
	}
	flag := "--" + op.Name
	switch ref.Code {
	case snapshotNoMatch:
		return r.refuse(flag+" '"+op.A+"': no line matches; pass a substring of the target line (a bullet is matched on its first line only)", "")
	case snapshotManyMatch:
		return r.refuse(flag+" '"+op.A+"': more than one line matches; name it exactly", "")
	case snapshotCellCount:
		return r.refuse(flag+": cell count differs from the In-Flight Teammates header; pass one cell per header column, separated by |", "")
	case snapshotShape:
		return r.refuse(flag+": the shape above is refused", "")
	}
	return r.refuse(flag+": the snapshot has no section for it; check the heading named, or add the section first with --section-add <heading>", "")
}

func snapshotCombined(res base.Result) string {
	return string(res.Printed) + string(res.PrintedErr)
}

// snapshotRootRel is a snapshot's path from the project root, for the conservation rule: by the path as given
// when that starts with the root, else by its physical path. ok is false for a snapshot outside the root, and
// for a directory that is not there; any other path that cannot be resolved is an error, not an answer.
func snapshotRootRel(w base.World, snap string) (rel string, ok bool, err error) {
	if strings.HasPrefix(snap, w.Root+"/") {
		return snap[len(w.Root)+1:], true, nil
	}
	dir, err := base.PhysicalPath(w.FS, w.Cwd, filepath.Dir(snap))
	if base.NothingThere(err) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	root, err := base.PhysicalPath(w.FS, w.Cwd, w.Root)
	if base.NothingThere(err) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	abs := dir + "/" + filepath.Base(snap)
	if strings.HasPrefix(abs, root+"/") {
		return abs[len(root)+1:], true, nil
	}
	return "", false, nil
}

// readSnapshot reads the snapshot's bytes; exists is false when there is no file.
func (r *snapshotRun) readSnapshot() (data []byte, exists bool, err error) {
	data, err = r.w.FS.ReadFile(r.snap)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return data, true, nil
}

// branch is the git branch checked out in the project, "" on a detached HEAD and for a project in no repository.
// A git that fails is an error: it has not said that there is no branch.
func (r *snapshotRun) branch() (string, error) {
	own, err := base.OwnGitWorld(r.w, r.w.Root)
	if err != nil {
		return "", err
	}
	out := own.Run(base.Cmd{Dir: r.w.Root, Argv: []string{"git", "branch", "--show-current"}, Env: []string{"LC_ALL=C"}})
	switch {
	case out.Err != nil:
		return "", out.Err
	case out.Exit == 0:
		return strings.TrimRight(string(out.Stdout), "\n"), nil
	case NoRepository(r.w, r.w.Root, out):
		return "", nil
	}
	return "", errors.New("git branch: " + base.TrimSpaceC(string(out.Stderr)))
}

// SnapshotUpdate is the verb `snapshot update`: every operation of one call applied to the snapshot under
// its lock, written whole or not at all.
func SnapshotUpdate(w base.World, args []string) base.Result {
	r := &snapshotRun{w: w}
	call, bad := snapshotParseArgs(args)
	if bad != nil {
		return r.refuse(bad.Msg, bad.Flag)
	}
	if call.Help != nil {
		r.outf("%s\n", strings.Join(call.Help, "\n"))
		return r.result(0)
	}
	r.snap = SnapshotPath(w)
	if call.Snapshot != "" {
		snap, err := namedFile(w, call.Snapshot)
		if err != nil {
			return r.refuse("--snapshot "+call.Snapshot+" does not resolve: "+err.Error(), "")
		}
		r.snap = snap
	}
	if st, err := w.FS.Stat(r.snap); (err != nil || st.IsDir) && call.Ops[0].Name != "init" {
		return r.refuse("no snapshot at "+r.snap+"; pass --snapshot <path> naming the existing snapshot, or make --init the first op to create it", "")
	}
	for i, op := range call.Ops {
		if op.Name != "open-item-file" && op.Name != "set-block" {
			continue
		}
		name := op.A
		if op.Name == "set-block" {
			name = op.C
		}
		data, err := w.FS.ReadFile(name)
		if err != nil || len(data) == 0 {
			return r.refuse("--"+op.Name+": '"+name+"' is not a readable, non-empty file", "--"+op.Name)
		}
		call.Ops[i].File = snapshotLinesOf(data)
	}
	dir := filepath.Dir(r.snap)
	if st, err := w.FS.Stat(dir); err != nil || !st.IsDir {
		return r.refuse("cannot enter "+dir, "")
	}

	pid := strconv.Itoa(w.Pid)
	cand := filepath.Join(dir, snapshotCandidateStem+pid)
	pay := filepath.Join(dir, snapshotPayloadStem+pid)
	exempt := filepath.Join(dir, snapshotExemptStem+pid)
	// A call ended by a signal never reaches the deferred removal below: its exit function does it. It is
	// given BEFORE the lock is asked for: a signal that came once the lock was held and before the function
	// was given would release the lock and run nothing, and the call would then write unlocked. The names
	// carry this process's id, so removing them needs no lock.
	end := &snapshotEnd{}
	w.AtExit(end.atExit([]string{cand, pay, exempt}))

	unlock, err := w.Lock(SnapshotLockAt(w, r.snap))
	if err != nil {
		r.errf("%sLOCK TIMEOUT: %s. Nothing read or written.\n", snapshotSay, base.ShownName(err.Error()))
		r.values = map[string]string{SnapshotRefusedKey: SnapshotRefusedLock}
		return r.result(2)
	}
	held := true
	release := func() {
		if held {
			held = false
			unlock()
		}
	}
	defer release()

	defer func() {
		for _, f := range []string{cand, pay, exempt} {
			w.FS.Remove(f)
		}
	}()

	if slices.ContainsFunc(call.Ops, func(op snapshotOp) bool { return op.Name == snapshotBranchNow }) {
		// Asked under the lock: another process can switch the branch while it is waited for.
		branch, err := r.branch()
		if err != nil {
			return r.refuse("the branch cannot be recorded: "+err.Error()+". Run `git branch --show-current` in "+w.Root+
				", repair what it reports (unset GIT_DIR where it names another repository), and give this call again", "")
		}
		call.Ops = snapshotBranchOps(call.Ops, branch)
	}
	extra := snapshotExtraSections(w.Env("AI_DLC_SNAPSHOT_EXTRA_SECTIONS"))
	var (
		was     []byte // the snapshot that final replaces
		final   []byte
		mode    uint32
		staged  string
		warns   []string
		notes   []string
		summary []string
		moved   int
		added   int
		csExit  int
		csOut   string
	)
	for try := 1; ; try++ {
		old, existed, err := r.readSnapshot()
		if err != nil {
			return r.refuse("cannot read "+r.snap+": "+err.Error(), "")
		}
		mode = 0o644
		if st, err := w.FS.Stat(r.snap); err == nil {
			mode = st.Mode & 0o777
		}
		was = old
		oldLines := snapshotLinesOf(old)
		lines := append([]string(nil), oldLines...)
		now := w.Now().UTC().Format("2006-01-02T15:04:05Z")
		staged, notes, summary, moved, csExit, csOut = "", nil, nil, 0, 0, ""
		for _, op := range call.Ops {
			res, ref := snapshotApply(lines, op, now, extra)
			if ref != nil {
				return r.refuseOp(op, ref)
			}
			lines = res.Lines
			staged += res.Moved
			if res.Note != "" {
				notes = append(notes, res.Note)
			}
		}
		final = snapshotText(lines)
		if err := end.write(func() error { return w.FS.WriteFile(cand, final, 0o644) }); err != nil {
			return r.refuse("cannot write a candidate beside "+r.snap+": "+err.Error(), "")
		}

		// The conservation rule, asked only when the candidate lacks a substantive line of the old file.
		lost := existed && len(old) > 0 && snapshotLostLines(oldLines, lines) > 0
		rel, under, err := snapshotRootRel(w, r.snap)
		if lost && err != nil {
			return r.refuse(r.snap+": its path from the project root cannot be resolved: "+err.Error(), "")
		}
		if lost && under {
			keep := snapshotSurvivors(staged, oldLines, lines, snapshotSetKeys(call.Ops))
			if err := end.write(func() error { return w.FS.WriteFile(exempt, keep, 0o644) }); err != nil {
				return r.refuse("cannot write beside "+r.snap+": "+err.Error(), "")
			}
			// The check refuses a caller whose GIT_DIR is not the project's, and a check that cannot judge stops no write:
			// it asks the project's own history whatever the caller's names say.
			res := base.Call(base.GitWorld(w), snapshotConservationVerb, "--snapshot", rel, "--candidate", cand, "--extra", exempt)
			w.FS.Remove(exempt)
			csExit, csOut = res.Exit, snapshotCombined(res)
			if res.Exit == 1 {
				r.errf("%s", csOut)
				return r.refuseRule(SnapshotRefusedConservation, "REFUSED by the conservation check; %s is unchanged. Re-run the removals as --move-to-history.", r.snap)
			}
		}

		// The stamp rule judges what the candidate added.
		payload := snapshotPayload(oldLines, lines)
		added = len(payload)
		if err := end.write(func() error { return w.FS.WriteFile(pay, snapshotText(payload), 0o644) }); err != nil {
			return r.refuse("cannot write beside "+r.snap+": "+err.Error(), "")
		}
		res := base.Call(w, snapshotBudgetVerb, "--stamps", cand, "--payload", pay)
		if res.Exit == 1 {
			r.errf("%s", snapshotCombined(res))
			return r.refuseRule(SnapshotRefusedStamp, "REFUSED by the stamp check; %s is unchanged. Fix the stamp and re-run the whole call.", r.snap)
		}
		if res.Exit != 0 {
			r.errf("%s", snapshotCombined(res))
			return r.refuse("the stamp check could not run (exit "+strconv.Itoa(res.Exit)+")", "")
		}
		warns = snapshotWarnLines([]byte(snapshotCombined(res)), filepath.Base(cand), filepath.Base(r.snap))

		// The budget: a candidate over the ceiling AND larger than the file it replaces first gives up its
		// oldest Recent Activity entries to the history; it is refused only when that is not enough.
		newSize, oldSize := int64(len(final)), int64(len(old))
		if newSize > oldSize {
			m := base.Call(w, snapshotBudgetVerb, "--measure", cand)
			if m.Exit != 0 {
				return r.refuse("the budget measure could not run: "+base.TrimSpaceC(snapshotCombined(m)), "")
			}
			tok, ok1 := snapshotDigits(m.Values["tokens"])
			bud, ok2 := snapshotDigits(m.Values["budget"])
			ceil, ok3 := snapshotDigits(m.Values["ceiling"])
			bpt, ok4 := snapshotDigits(m.Values["bytes_per_token"])
			if !ok1 || !ok2 || !ok3 || !ok4 || bpt == 0 {
				return r.refuse(fmt.Sprintf("the budget measure gave an unreadable figure: %v", m.Values), "")
			}
			if tok > ceil {
				mv := snapshotBudget(lines, payload, newSize, bud*bpt, now)
				if !snapshotBudgetAccepts(mv.Moved, snapshotSize(mv.Lines), bpt, ceil, oldSize) {
					r.errf("%smove superseded entries out with --move-to-history in this call (a call that does not grow the file is allowed), then re-run.\n", snapshotSay)
					return r.refuseRule(SnapshotRefusedBudget, "REFUSED by the budget: the candidate is %d tok, past the %d tok ceiling, and %d bytes against %d. %s is unchanged.", tok, ceil, newSize, oldSize, r.snap)
				}
				lines, final = mv.Lines, snapshotText(mv.Lines)
				staged += mv.Staged
				summary, moved = mv.Summary, mv.Moved
			}
		}

		// Under the lock a change means a writer that takes no lock landed: build again from the new file.
		// The compare comes before anything is written, the history included.
		cur, curExists, err := r.readSnapshot()
		if err != nil {
			return r.refuse("cannot read "+r.snap+": "+err.Error(), "")
		}
		if curExists == existed && bytes.Equal(cur, old) {
			break
		}
		if try >= snapshotAttempts {
			return r.refuse(r.snap+" changed under every one of "+strconv.Itoa(snapshotAttempts)+" attempts (a writer that takes no lock is active); re-run it", "")
		}
	}
	for _, l := range warns {
		r.errf("%s\n", l)
	}

	// History FIRST (a crash between the two leaves a duplicate, never a loss), then the snapshot.
	if staged != "" {
		hist := filepath.Join(dir, SnapshotHistoryName)
		data := staged
		have, err := w.FS.ReadFile(hist)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			data = snapshotHistoryHead + staged
		case err != nil:
			return r.refuse("cannot read "+hist+": "+err.Error(), "")
		case len(have) > 0 && have[len(have)-1] != '\n':
			data = "\n" + staged // another writer left the last line without a newline
		}
		if err := end.write(func() error { return w.FS.Append(hist, []byte(data), 0o644) }); err != nil {
			return r.refuse("cannot append to "+hist+": "+err.Error(), "")
		}
	}
	if err := end.write(func() error { return w.FS.WriteFile(r.snap, final, mode) }); err != nil {
		if staged == "" {
			return r.refuse("cannot write "+r.snap+": "+err.Error(), "")
		}
		r.errf("%sREFUSED: cannot write %s: %s\n", snapshotSay, base.ShownName(r.snap), base.ShownName(err.Error()))
		r.errf("%sthe snapshot is unchanged, and the history beside it already holds the lines this call moved. Fix the cause and re-run the whole call: it appends them to the history again, a duplicate and never a loss.\n", snapshotSay)
		return r.result(2)
	}
	var undone []string // what this write did not do, for a caller that drops what is printed here
	// The snapshot stands whatever becomes of the row: a record of times never undoes or refuses a step.
	if c, changed := stepChangeOf(was, final, w.Now()); changed {
		at := filepath.Join(dir, StepChangesName)
		if err := end.write(func() error { return ledgerAppend(w, at, stepChangeLine(c)) }); err != nil {
			says := fmt.Sprintf("%sthe step change is NOT RECORDED in %s: %s; the snapshot was written", snapshotSay, base.ShownName(at), base.ShownName(err.Error()))
			undone = append(undone, says)
		}
	}
	if csExit != 0 {
		if said := strings.TrimRight(csOut, "\n"); said != "" {
			undone = append(undone, said)
		}
		undone = append(undone, fmt.Sprintf("%sNOT JUDGED by the conservation check (exit %d); %s was written without it.", snapshotSay, csExit, base.ShownName(r.snap)))
	}
	if len(undone) > 0 {
		says := strings.Join(undone, "\n")
		r.errf("%s\n", says)
		r.values = map[string]string{SnapshotUnrecordedKey: says}
	}
	for _, l := range notes {
		r.errf("%s\n", l)
	}
	for _, l := range summary {
		r.outf("%s\n", l)
	}
	if moved > 0 {
		r.outf("%s%d entr(ies) moved to history by the budget\n", snapshotSay, moved)
	}
	r.outf("%s%d op(s) written to %s (stamp check passed on %d added line(s))\n", snapshotSay, len(call.Ops), base.ShownName(r.snap), added)
	if !call.HasActivity {
		return r.result(0)
	}

	// The held-stories rule reads the snapshot just written, after the lock is released. The write stands
	// and the exit is 0 whatever it reports.
	release()
	res := base.Call(w, snapshotHeldVerb, "--snapshot", r.snap)
	out := snapshotCombined(res)
	switch res.Exit {
	case 0:
		r.outf("%s", out)
	case 1:
		r.outf("%s", out)
		r.outf("%sthe snapshot WAS written; do not re-run this call. Act on the held-stories findings above before the next wave.\n", snapshotSay)
	default:
		r.outf("%sheld-stories NOT EVALUATED (exit %d):\n%s", snapshotSay, res.Exit, out)
	}
	return r.result(0)
}
