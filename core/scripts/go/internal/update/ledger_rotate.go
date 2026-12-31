package update

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// ledgerRotateWait is how long a move waits for another one's lock. A lock whose holder is gone is broken.
const ledgerRotateWait = 2 * time.Minute

const ledgerRotateLock = "ai-dlc-ledger-rotate.lock"

// LedgerRefusal is a rotation that was not made because of what the files hold. Nothing was written.
type LedgerRefusal struct{ Why []string }

func (e *LedgerRefusal) Error() string { return strings.Join(e.Why, "\n") }

func ledgerRefuse(format string, a ...any) error {
	return &LedgerRefusal{Why: []string{fmt.Sprintf(format, a...)}}
}

// ledgerRotator is a rotation with what other units decide for it: what the close grammar says of each line,
// and the directory the lock is made in.
type ledgerRotator struct {
	says    func(doc []byte) []ledgerArchives
	lockDir func() (string, error)
	wait    time.Duration
}

func ledgerRotatorOf(w base.World) ledgerRotator {
	return ledgerRotator{says: ledgerGrammarSays, wait: ledgerRotateWait, lockDir: func() (string, error) {
		p, err := ProjOpen(w, w.Root)
		if err != nil {
			return "", err
		}
		return p.OwnGit()
	}}
}

// ledgerGrammarSays asks the close grammar about every line.
func ledgerGrammarSays(doc []byte) []ledgerArchives {
	lines, facts := record.LedgerSplit(doc), record.LedgerLines(doc)
	out := make([]ledgerArchives, len(lines))
	var title GrammarTitle
	for i, l := range lines {
		s := ledgerArchives{ledgerCloses: ledgerCloses{Entry: GrammarEntryCloses(l), Body: GrammarBodyCloses(l)},
			EntryBare: GrammarEntryCloses(ledgerBare(l)), EntryLeaves: GrammarEntryArchives(l), BodyLeaves: GrammarBodyArchives(l)}
		if facts[i].Shape != "" {
			title = GrammarTitle{}
			title.Arm(l)
		} else if whole, ok := title.Next(l); ok {
			s.WrappedTitleEnd = GrammarEntryArchives(whole)
		}
		out[i] = s
	}
	return out
}

// ledgerFiles places the ledger and its archive. An empty name is the one the project keeps.
func ledgerFiles(w base.World, ledger, archive string) (l, a string, err error) {
	at := w.Cwd
	if ledger == "" {
		at, ledger = w.Root, LedgerFile
	}
	if l, err = base.PhysicalFile(w.FS, at, ledger); err != nil {
		return "", "", fmt.Errorf("the ledger %s cannot be resolved: %w", base.ShownName(ledger), err)
	}
	if archive == "" {
		return l, filepath.Join(filepath.Dir(l), filepath.Base(LedgerArchiveFile)), nil
	}
	if a, err = base.PhysicalFile(w.FS, w.Cwd, archive); err != nil {
		return "", "", fmt.Errorf("the archive %s cannot be resolved: %w", base.ShownName(archive), err)
	}
	return l, a, nil
}

// ledgerFile reads one of the two. A link is refused: a write would put a plain file in its place.
func ledgerFile(w base.World, path string) (data []byte, had bool, mode uint32, err error) {
	info, err := w.FS.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, false, 0o644, nil
	case err != nil:
		return nil, false, 0, fmt.Errorf("%s cannot be read: %w", base.ShownName(path), err)
	case info.IsLink:
		return nil, false, 0, fmt.Errorf("%s is a symbolic link; name the file it points to", base.ShownName(path))
	case !info.IsRegular:
		return nil, false, 0, fmt.Errorf("%s is not a file", base.ShownName(path))
	}
	if data, err = w.FS.ReadFile(path); err != nil {
		return nil, false, 0, fmt.Errorf("%s cannot be read: %w", base.ShownName(path), err)
	}
	return data, true, info.Mode & 0o777, nil
}

// LedgerRotate reports which closed entries leave the ledger, and with apply moves them. Empty names are
// LedgerFile, and the archive beside the ledger. An error that is a *LedgerRefusal says the files are not fit
// to rotate. No outcome and no error means there was nothing to move.
func LedgerRotate(w base.World, ledger, archive string, apply bool) (LedgerMove, error) {
	return ledgerRotatorOf(w).run(w, ledger, archive, apply)
}

func (r ledgerRotator) run(w base.World, ledger, archive string, apply bool) (LedgerMove, error) {
	none := LedgerMove{}
	l, a, err := ledgerFiles(w, ledger, archive)
	if err != nil {
		return none, err
	}
	doc, had, mode, err := ledgerFile(w, l)
	if err != nil || !had {
		return none, err
	}
	dir, err := r.lockDir()
	if err != nil {
		return none, err
	}
	if apply {
		unlock, err := w.Lock(base.LockSpec{Dir: filepath.Join(dir, ledgerRotateLock), Wait: r.wait})
		if err != nil {
			return none, fmt.Errorf("the rotation's lock could not be taken: %w", err)
		}
		defer unlock()
		if doc, had, mode, err = ledgerFile(w, l); err != nil || !had {
			return none, err
		}
	}
	old, hadOld, oldMode, err := ledgerFile(w, a)
	if err != nil {
		return none, err
	}
	same := a == l
	if hadOld && !same {
		if same, err = w.FS.SameFile(l, a); err != nil {
			return none, fmt.Errorf("the archive %s cannot be compared with the ledger: %w", base.ShownName(a), err)
		}
	}
	if same {
		return none, ledgerRefuse("the archive %s is the ledger itself", base.ShownName(a))
	}
	if err := ledgerTextOK(doc); err != nil {
		return none, ledgerRefuse("the ledger %s %v", base.ShownName(l), err)
	}
	cut := ledgerRotate(doc, r.says(doc))
	if len(cut.Refused) > 0 {
		return none, &LedgerRefusal{Why: cut.Refused}
	}
	if !apply || len(cut.Entries) == 0 {
		return cut.Move, nil
	}
	after, added := ledgerArchiveAfter(old, hadOld, cut.Entries)
	for _, f := range []struct {
		path string
		was  []byte
		had  bool
	}{{l, doc, true}, {a, old, hadOld}} {
		now, had, _, err := ledgerFile(w, f.path)
		if err != nil {
			return none, err
		}
		if had != f.had || !bytes.Equal(now, f.was) {
			return none, ledgerRefuse("%s changed while the rotation was worked out; run it again", base.ShownName(f.path))
		}
	}
	cut.Move.Outcome = LedgerCompleted
	if added > 0 {
		cut.Move.Outcome = LedgerMoved
		if err := w.FS.WriteFile(a, after, oldMode); err != nil {
			return none, fmt.Errorf("the archive %s could not be written, and the ledger is as it was: %w", base.ShownName(a), err)
		}
	}
	if err := w.FS.WriteFile(l, cut.Keep, mode); err != nil {
		return none, fmt.Errorf("the archive holds the closed entries, but the ledger %s could not be written; run it again to finish: %w", base.ShownName(l), err)
	}
	return cut.Move, nil
}

// verb is `ledger rotate`, and with apply `ledger rotate-apply`.
func (r ledgerRotator) verb(w base.World, args []string, apply bool) base.Result {
	name := LedgerRotateVerb
	if apply {
		name = LedgerRotateApplyVerb
	}
	cannot := func(format string, a ...any) base.Result {
		fmt.Fprintf(w.Stderr, "%s: %s\n", name, fmt.Sprintf(format, a...))
		return base.Result{Exit: 2}
	}
	var ledger, archive string
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--archive":
			if i++; i == len(args) || args[i] == "" {
				return cannot("--archive needs a file")
			}
			archive = args[i]
		case strings.HasPrefix(args[i], "-"):
			return cannot("unknown option %s", base.ShownName(args[i]))
		case args[i] == "" || ledger != "":
			return cannot("it takes one ledger, by name")
		default:
			ledger = args[i]
		}
	}
	m, err := r.run(w, ledger, archive, apply)
	var refused *LedgerRefusal
	if errors.As(err, &refused) {
		fmt.Fprintf(w.Stderr, "%s: refused, and nothing was written.\n", name)
		for _, why := range refused.Why {
			fmt.Fprintf(w.Stderr, "  %s\n", why)
		}
		return base.Result{Exit: 1}
	}
	if err != nil {
		return cannot("%v", err)
	}
	if m.Outcome == LedgerWouldMove {
		// The printed commands are typed at the project's root, not where this one was.
		ledger, archive = ledgerFromRoot(w, ledger, archive)
	}
	ledgerMovePrint(w.Stdout, name, ledger, archive, m)
	res := base.Result{Values: map[string]string{"outcome": m.Outcome}}
	if m.Outcome == "" {
		res.Status, res.Reason = "SKIP", "empty"
	}
	return res
}

func ledgerMovePrint(out io.Writer, name, ledger, archive string, m LedgerMove) {
	list := func(entries []string) {
		for _, e := range entries {
			fmt.Fprintf(out, "  %s\n", base.ShownLine(e))
		}
	}
	if len(m.Stuck) > 0 {
		fmt.Fprintf(out, "%s: %d closed entries cannot leave the ledger: re-verification skips them, and their close is in no bold span. To archive one, write its close in bold, on a line of its own or in the title: **ADOPTED UPSTREAM (<version or reason>)**, **WITHDRAWN (<reason>)** or **CLOSED AS REJECTED (<reason>)**.\n", name, len(m.Stuck))
		list(m.Stuck)
	}
	if m.Kept > ledgerMaxKept {
		fmt.Fprintf(out, "%s: %d entries stay in the ledger, more than %d. Close or withdraw what is done.\n", name, m.Kept, ledgerMaxKept)
	}
	switch m.Outcome {
	case LedgerWouldMove:
		fmt.Fprintf(out, "%s: %d closed entries would move (%d lines, %d stay). `%s` moves them; `%s` must give the same rows before and after.\n", name, len(m.Moved), m.MoveLines, m.KeptLines, ledgerApplyStep(ledger, archive), ledgerReverifyStep(ledger))
	case LedgerMoved:
		fmt.Fprintf(out, "%s: moved %d closed entries (%d lines, %d stay).\n", name, len(m.Moved), m.MoveLines, m.KeptLines)
	case LedgerCompleted:
		fmt.Fprintf(out, "%s: the archive already held these %d closed entries; they are now out of the ledger (%d lines stay).\n", name, len(m.Moved), m.KeptLines)
	default:
		fmt.Fprintf(out, "%s: no closed entry to move.\n", name)
	}
	list(m.Moved)
}

// ledgerFromRoot is each name the caller gave, written so that it places the same file from the project's
// root: relative when the file is below the root, else absolute. A name that was not given stays empty.
func ledgerFromRoot(w base.World, ledger, archive string) (string, string) {
	l, a, err := ledgerFiles(w, ledger, archive)
	if err != nil {
		return ledger, archive // the rotation is decided by now: the names stand as they were given
	}
	root, err := base.PhysicalPath(w.FS, w.Cwd, w.Root)
	if err != nil {
		return ledger, archive
	}
	said := func(given, at string) string {
		if given == "" {
			return ""
		}
		below, ok := strings.CutPrefix(at, strings.TrimSuffix(root, "/")+"/")
		if !ok {
			return at
		}
		if strings.HasPrefix(below, "-") { // else the verb reads it as an option
			return "./" + below
		}
		return below
	}
	return said(ledger, l), said(archive, a)
}

// ledgerApplyStep is the command that moves what a run with these names listed.
func ledgerApplyStep(ledger, archive string) string {
	var words []string
	if ledger != "" {
		words = append(words, ledger)
	}
	if archive != "" {
		words = append(words, "--archive", archive)
	}
	return NextStep(LedgerRotateApplyVerb, words...)
}

// ledgerReverifyStep is the command that reads the same ledger's rows.
func ledgerReverifyStep(ledger string) string {
	if ledger == "" {
		return NextStep(LedgerReverifyVerb)
	}
	return NextStep(LedgerReverifyVerb, "--ledger", ledger)
}
