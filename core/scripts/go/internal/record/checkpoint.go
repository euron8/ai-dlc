package record

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"ai-dlc/internal/base"
)

// The gate checkpoint: what a gate has judged so far, kept under _bmad-output/.gate-checkpoint so that a gate
// a compaction interrupted goes on instead of starting again.
//
//	<nonce>.tsv  one row per check judged at that nonce (CheckpointRow)
//	OPEN         the nonce of the gate that is live
//	LEFT         nonce<TAB>left-to<TAB>gate-step[<TAB>noted]: a gate the lead walked away from without closing
//	STEP         step<TAB>session: the step file the lead is in
//
// Which gate is live is what OPEN says, never which ledger is newest. Two locks keep writers apart and no
// function holds both: one for a nonce's ledger, one for the three markers.

const (
	CheckpointOpenVerb    = "record checkpoint open"
	CheckpointPutVerb     = "record checkpoint put"
	CheckpointDoneVerb    = "record checkpoint done"
	CheckpointListVerb    = "record checkpoint list"
	CheckpointCloseVerb   = "record checkpoint close"
	CheckpointCurrentVerb = "record checkpoint current"
)

const checkpointWait = 10 * time.Second

// CheckpointDir is the directory of the ledgers and the markers.
func CheckpointDir(w base.World) string { return OutputPath(w, ".gate-checkpoint") }

// CheckpointLedgerPath is the file that holds a nonce's rows.
func CheckpointLedgerPath(w base.World, nonce string) string {
	return filepath.Join(CheckpointDir(w), nonce+".tsv")
}

// CheckpointLedgerLock is held around the read, the change and the write of one nonce's ledger.
func CheckpointLedgerLock(w base.World, nonce string) base.LockSpec {
	return base.LockSpec{Dir: CheckpointLedgerPath(w, nonce) + ".lock", Wait: checkpointWait}
}

// CheckpointMarkersLock is held around every change of OPEN, LEFT and STEP.
func CheckpointMarkersLock(w base.World) base.LockSpec {
	return base.LockSpec{Dir: filepath.Join(CheckpointDir(w), "markers.lock"), Wait: checkpointWait}
}

func checkpointMarker(w base.World, name string) string { return filepath.Join(CheckpointDir(w), name) }

// checkpointRead reads a file that may be missing. Anything else that stops the read is an error, so that
// "could not look" is never taken for "nothing there".
func checkpointRead(w base.World, path string) (data []byte, present bool, err error) {
	data, err = w.FS.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("cannot read %s: %w", base.ShownName(path), err)
	}
	return data, true, nil
}

// CheckpointOpenNonce reads OPEN: the live gate. An error means it could not be read, never "no gate".
func CheckpointOpenNonce(w base.World) (CheckpointOpenMark, error) {
	b, ok, err := checkpointRead(w, checkpointMarker(w, "OPEN"))
	if err != nil || !ok {
		return CheckpointOpenMark{}, err
	}
	return checkpointParseOpen(b), nil
}

// CheckpointLeft reads LEFT.
func CheckpointLeft(w base.World) (CheckpointLeftMark, error) {
	b, ok, err := checkpointRead(w, checkpointMarker(w, "LEFT"))
	if err != nil || !ok {
		return CheckpointLeftMark{}, err
	}
	return checkpointParseLeft(b), nil
}

// CheckpointStep reads STEP.
func CheckpointStep(w base.World) (CheckpointStepMark, error) {
	b, ok, err := checkpointRead(w, checkpointMarker(w, "STEP"))
	if err != nil || !ok {
		return CheckpointStepMark{}, err
	}
	return checkpointParseStep(b), nil
}

func checkpointOpenAndLeft(w base.World) (open CheckpointOpenMark, left CheckpointLeftMark, err error) {
	if open, err = CheckpointOpenNonce(w); err == nil {
		left, err = CheckpointLeft(w)
	}
	return open, left, err
}

// CheckpointBusy says whether a gate is under way, and its nonce ("" when the marker names none). A gate that
// was left counts. It changes nothing. An error means a marker could not be read, never "no gate".
func CheckpointBusy(w base.World) (CheckpointFlight, string, error) {
	open, left, err := checkpointOpenAndLeft(w)
	if err == nil && !open.Present && !left.Present {
		// A re-open between the two reads wrote OPEN and took LEFT away. Leave and re-open each write their
		// new marker before they remove the old one, so a second look at OPEN finds it.
		open, err = CheckpointOpenNonce(w)
	}
	if err != nil {
		return CheckpointIdle, "", err
	}
	state, nonce := checkpointFlightOf(open, left)
	return state, nonce, nil
}

// CheckpointRows reads a nonce's ledger, one row per check, the last one recorded. No ledger is no rows.
func CheckpointRows(w base.World, nonce string) ([]CheckpointRow, error) {
	if r := checkpointNonceRefusal(nonce); r != "" {
		return nil, errors.New(r)
	}
	b, _, err := checkpointRead(w, CheckpointLedgerPath(w, nonce))
	if err != nil {
		return nil, err
	}
	return checkpointParseRows(b), nil
}

// CheckpointSettled is the ids a resumed gate need not judge again. Asking for them at the nonce LEFT names
// is going on with that gate, so it is re-opened; reopened says so.
func CheckpointSettled(w base.World, nonce string) (ids []string, reopened bool, err error) {
	rows, err := CheckpointRows(w, nonce)
	if err != nil {
		return nil, false, err
	}
	if reopened, err = checkpointReopen(w, nonce); err != nil {
		return nil, false, err
	}
	return CheckpointSettledIDs(rows), reopened, nil
}

// CheckpointOpenGate makes nonce the live gate, in place of any other, and forgets a gate that was left.
func CheckpointOpenGate(w base.World, nonce string) error {
	if r := checkpointOpenRefusal(nonce); r != "" {
		return errors.New(r)
	}
	return checkpointUnderMarkers(w, func() error {
		if err := checkpointWrite(w, "OPEN", nonce+"\n"); err != nil {
			return err
		}
		return checkpointRemove(w, "LEFT")
	})
}

// CheckpointRecord records one check's verdict in place of an earlier one at the same nonce, then re-opens
// the gate when it is the one that was left. With an error, recorded says whether the row was written.
func CheckpointRecord(w base.World, nonce, id, verdict, note string) (recorded, reopened bool, err error) {
	if r := checkpointNonceRefusal(nonce); r != "" {
		return false, false, errors.New(r)
	}
	if r := checkpointRowRefusal(id, verdict); r != "" {
		return false, false, errors.New(r)
	}
	if err := checkpointWriteRow(w, nonce, id, verdict, note); err != nil {
		return false, false, err
	}
	reopened, err = checkpointReopen(w, nonce)
	return true, reopened, err
}

func checkpointWriteRow(w base.World, nonce, id, verdict, note string) error {
	unlock, err := w.Lock(CheckpointLedgerLock(w, nonce))
	if err != nil {
		return err
	}
	defer unlock()
	path := CheckpointLedgerPath(w, nonce)
	old, _, err := checkpointRead(w, path)
	if err != nil {
		return err
	}
	if err := w.FS.WriteFile(path, checkpointLedgerWith(old, checkpointNewRow(id, verdict, note, w.Now())), 0o644); err != nil {
		return fmt.Errorf("cannot write %s: %w", base.ShownName(path), err)
	}
	return nil
}

// CheckpointCloseGate ends the gate at nonce. It refuses when another gate is open. With none open it is
// done already.
func CheckpointCloseGate(w base.World, nonce string) error {
	if r := checkpointNonceRefusal(nonce); r != "" {
		return errors.New(r)
	}
	// The markers are read under the lock only: a re-open between two reads without it would hide the gate,
	// and the close would answer "done".
	if there, err := checkpointDirThere(w); err != nil || !there {
		return err
	}
	return checkpointUnderMarkers(w, func() error {
		open, left, err := checkpointOpenAndLeft(w)
		if err != nil {
			return err
		}
		m := checkpointCloseDecide(open, left, nonce)
		if m.Refusal != "" {
			return errors.New(m.Refusal)
		}
		if m.RemoveLeft {
			err = checkpointRemove(w, "LEFT")
		}
		if err == nil && m.RemoveOpen {
			err = checkpointRemove(w, "OPEN")
		}
		return err
	})
}

// checkpointDirThere says whether the directory exists. Without it there is no gate, and taking the lock
// would make it.
func checkpointDirThere(w base.World) (bool, error) {
	dir := CheckpointDir(w)
	_, err := w.FS.Stat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("cannot read %s: %w", base.ShownName(dir), err)
	}
	return true, nil
}

// CheckpointStepWrite records that a session entered a step file, or, with a gate open, that the session in
// the gate's own step is now this one. It writes nothing, with no error, when the directory is not there (no
// gate was ever opened), when step or session is "", and when a gate is open and STEP is on another step.
func CheckpointStepWrite(w base.World, step, session string) error {
	text, malformed := checkpointStepText(step, session)
	if malformed != "" {
		return errors.New(malformed)
	}
	if there, err := checkpointDirThere(w); err != nil || !there || text == "" {
		return err
	}
	return checkpointUnderMarkers(w, func() error {
		open, err := CheckpointOpenNonce(w)
		if err != nil {
			return err
		}
		var now CheckpointStepMark
		if open.Nonce != "" {
			if now, err = CheckpointStep(w); err != nil {
				return err
			}
		}
		if !checkpointStepWrites(open, now, step) {
			return nil
		}
		return checkpointWrite(w, "STEP", text)
	})
}

// CheckpointLeftNote marks LEFT as told to the lead, so that no later recovery tells it again. nonce is the
// left gate the lead was told of. noted says that this call marked it: false when LEFT is not there or names
// another gate, when it is marked already, and when a gate is open.
func CheckpointLeftNote(w base.World, nonce string) (noted bool, err error) {
	open, left, err := checkpointOpenAndLeft(w)
	if err != nil {
		return false, err
	}
	if _, write := checkpointLeftNoted(open, left, nonce); !write {
		return false, nil
	}
	err = checkpointUnderMarkers(w, func() error {
		open, left, err := checkpointOpenAndLeft(w)
		if err != nil {
			return err
		}
		text, write := checkpointLeftNoted(open, left, nonce)
		if !write {
			return nil
		}
		err = checkpointWrite(w, "LEFT", text)
		noted = err == nil
		return err
	})
	return noted, err
}

// CheckpointLeave closes a gate the lead walked away from and writes down which, so that a later put or done
// at its nonce opens it again. left is false, with nothing changed, when that gate is no longer the open one.
// With an error, left says whether the gate was closed.
func CheckpointLeave(w base.World, l CheckpointLeaving) (left bool, err error) {
	open, err := CheckpointOpenNonce(w)
	if err != nil {
		return false, err
	}
	if m := checkpointLeaveDecide(open, l); m.Malformed != "" {
		return false, errors.New(m.Malformed)
	} else if !m.Leave {
		return false, nil
	}
	err = checkpointUnderMarkers(w, func() error {
		open, err := CheckpointOpenNonce(w)
		if err != nil {
			return err
		}
		m := checkpointLeaveDecide(open, l)
		if !m.Leave {
			return nil
		}
		// LEFT before OPEN goes: a reader, or a process killed here, never finds the gate in neither.
		if err := checkpointWrite(w, "LEFT", m.Left); err != nil {
			return err
		}
		if err := checkpointRemove(w, "OPEN"); err != nil {
			return err
		}
		left = true
		if m.Step == "" {
			return nil
		}
		return checkpointWrite(w, "STEP", m.Step)
	})
	return left, err
}

// checkpointReopen opens the gate at nonce again when it is the one LEFT names and no gate is open.
func checkpointReopen(w base.World, nonce string) (reopened bool, err error) {
	// Looked at first without the lock: nearly every put and done finds its gate open and stops here.
	open, left, err := checkpointOpenAndLeft(w)
	if err != nil || !checkpointReopens(open, left, nonce) {
		return false, err
	}
	err = checkpointUnderMarkers(w, func() error {
		open, left, err := checkpointOpenAndLeft(w)
		if err != nil || !checkpointReopens(open, left, nonce) {
			return err
		}
		step, err := CheckpointStep(w)
		if err != nil {
			return err
		}
		// STEP first and LEFT last: a process killed on the way leaves a gate the next put opens again.
		if text, write := checkpointReopenStep(left, step); write {
			if err := checkpointWrite(w, "STEP", text); err != nil {
				return err
			}
		}
		if err := checkpointWrite(w, "OPEN", nonce+"\n"); err != nil {
			return err
		}
		reopened = true
		return checkpointRemove(w, "LEFT")
	})
	return reopened, err
}

func checkpointUnderMarkers(w base.World, f func() error) error {
	unlock, err := w.Lock(CheckpointMarkersLock(w))
	if err != nil {
		return err
	}
	defer unlock()
	return f()
}

func checkpointWrite(w base.World, name, text string) error {
	path := checkpointMarker(w, name)
	if err := w.FS.WriteFile(path, []byte(text), 0o644); err != nil {
		return fmt.Errorf("cannot write %s: %w", base.ShownName(path), err)
	}
	return nil
}

func checkpointRemove(w base.World, name string) error {
	path := checkpointMarker(w, name)
	if err := w.FS.Remove(path); err != nil {
		return fmt.Errorf("cannot remove %s: %w", base.ShownName(path), err)
	}
	return nil
}

// checkpointStart reads a verb's command line and stands the World at --root when one is given.
func checkpointStart(w base.World, verb string, args []string, form checkpointForm) (base.World, checkpointArgs, *base.Result) {
	a, refusal := checkpointParseArgs(args, form)
	if refusal != "" {
		fmt.Fprintf(w.Stderr, "%s: %s\n", verb, base.ShownName(refusal))
		r := base.Usage(w, verb)
		return w, a, &r
	}
	if a.Root != "" {
		root, err := base.PhysicalNew(w.FS, w.Cwd, a.Root)
		if err != nil {
			r := base.Refuse(w, "%s: --root %s does not resolve: %v", verb, base.ShownName(a.Root), err)
			return w, a, &r
		}
		w.Root = root
	}
	return w, a, nil
}

func checkpointRefuse(w base.World, verb string, err error) base.Result {
	return base.Refuse(w, "%s: %v", verb, err)
}

func checkpointSayReopened(w base.World, verb, nonce string, reopened bool) {
	if reopened {
		fmt.Fprintf(w.Stderr, "%s: re-opened %s (it was left at a step entry)\n", verb, nonce)
	}
}

// CheckpointOpen is the verb: make a nonce the live gate.
func CheckpointOpen(w base.World, args []string) base.Result {
	w, a, stop := checkpointStart(w, CheckpointOpenVerb, args, checkpointForm{Nonce: true})
	if stop != nil {
		return *stop
	}
	if err := CheckpointOpenGate(w, a.Nonce); err != nil {
		return checkpointRefuse(w, CheckpointOpenVerb, err)
	}
	fmt.Fprintf(w.Stderr, "%s: opened %s\n", CheckpointOpenVerb, a.Nonce)
	return base.Result{}
}

// CheckpointPut is the verb: record one check's verdict.
func CheckpointPut(w base.World, args []string) base.Result {
	w, a, stop := checkpointStart(w, CheckpointPutVerb, args, checkpointForm{Nonce: true, Row: true})
	if stop != nil {
		return *stop
	}
	words := append(a.Words, "", "")
	id, verdict := words[0], words[1]
	note := ""
	if len(a.Words) > 2 {
		note = strings.Join(a.Words[2:], " ")
	}
	recorded, reopened, err := CheckpointRecord(w, a.Nonce, id, verdict, note)
	if recorded {
		fmt.Fprintf(w.Stderr, "%s: %s recorded %s in %s\n", CheckpointPutVerb, id, verdict, base.ShownName(CheckpointLedgerPath(w, a.Nonce)))
	}
	checkpointSayReopened(w, CheckpointPutVerb, a.Nonce, reopened)
	if err != nil {
		return checkpointRefuse(w, CheckpointPutVerb, err)
	}
	return base.Result{}
}

// CheckpointDone is the verb: print the ids a resumed gate need not judge again, comma separated.
func CheckpointDone(w base.World, args []string) base.Result {
	w, a, stop := checkpointStart(w, CheckpointDoneVerb, args, checkpointForm{Nonce: true})
	if stop != nil {
		return *stop
	}
	ids, reopened, err := CheckpointSettled(w, a.Nonce)
	if err != nil {
		return checkpointRefuse(w, CheckpointDoneVerb, err)
	}
	checkpointSayReopened(w, CheckpointDoneVerb, a.Nonce, reopened)
	if len(ids) > 0 {
		fmt.Fprintln(w.Stdout, strings.Join(ids, ","))
	}
	return base.Result{}
}

// CheckpointList is the verb: print a nonce's rows.
func CheckpointList(w base.World, args []string) base.Result {
	w, a, stop := checkpointStart(w, CheckpointListVerb, args, checkpointForm{Nonce: true})
	if stop != nil {
		return *stop
	}
	rows, err := CheckpointRows(w, a.Nonce)
	if err != nil {
		return checkpointRefuse(w, CheckpointListVerb, err)
	}
	for _, r := range rows {
		fmt.Fprintln(w.Stdout, checkpointRowLine(r))
	}
	return base.Result{}
}

// CheckpointClose is the verb: end a gate.
func CheckpointClose(w base.World, args []string) base.Result {
	w, a, stop := checkpointStart(w, CheckpointCloseVerb, args, checkpointForm{Nonce: true})
	if stop != nil {
		return *stop
	}
	if err := CheckpointCloseGate(w, a.Nonce); err != nil {
		return checkpointRefuse(w, CheckpointCloseVerb, err)
	}
	fmt.Fprintf(w.Stderr, "%s: no gate is open at %s\n", CheckpointCloseVerb, a.Nonce)
	return base.Result{}
}

// CheckpointCurrent is the verb: print the live gate's nonce, or nothing.
func CheckpointCurrent(w base.World, args []string) base.Result {
	w, _, stop := checkpointStart(w, CheckpointCurrentVerb, args, checkpointForm{})
	if stop != nil {
		return *stop
	}
	open, err := CheckpointOpenNonce(w)
	switch {
	case err != nil:
		return checkpointRefuse(w, CheckpointCurrentVerb, err)
	case open.Nonce != "":
		fmt.Fprintln(w.Stdout, open.Nonce)
	case open.Present:
		fmt.Fprintf(w.Stderr, "%s: %s is there and names no gate\n", CheckpointCurrentVerb, base.ShownName(checkpointMarker(w, "OPEN")))
	}
	return base.Result{}
}

func init() {
	base.Register(base.Verb{Name: CheckpointOpenVerb, Usage: "--nonce <gate_type>-YYYYMMDDTHHMMSSZ [--root <dir>]", Run: CheckpointOpen})
	base.Register(base.Verb{Name: CheckpointPutVerb, Usage: "--nonce <nonce> [--root <dir>] <check id> <PASS|FAIL|SKIP|PENDING|WAIVED> [note...]", Run: CheckpointPut})
	base.Register(base.Verb{Name: CheckpointDoneVerb, Usage: "--nonce <nonce> [--root <dir>]", Run: CheckpointDone})
	base.Register(base.Verb{Name: CheckpointListVerb, Usage: "--nonce <nonce> [--root <dir>]", Run: CheckpointList})
	base.Register(base.Verb{Name: CheckpointCloseVerb, Usage: "--nonce <nonce> [--root <dir>]", Run: CheckpointClose})
	base.Register(base.Verb{Name: CheckpointCurrentVerb, Usage: "[--root <dir>]", Run: CheckpointCurrent})
}
