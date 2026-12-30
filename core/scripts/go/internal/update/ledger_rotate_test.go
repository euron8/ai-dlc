package update

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const (
	ledgerTestOpen = "# Ledger\n\n## PC-S1-B\nopen\n"
	ledgerTestDone = "## PC-S1-A\n**CLOSED**\n"
)

// ledgerTestRotator is a rotator whose close grammar is ledgerTestArchives, on a project that holds files.
func ledgerTestRotator(t *testing.T, files map[string]string) (base.World, *basetest.Control, ledgerRotator) {
	t.Helper()
	w, ctl := basetest.World(t, basetest.Installed())
	for rel, text := range files {
		ledgerTestPut(t, w, rel, text)
	}
	return w, ctl, ledgerRotator{
		says:    func(doc []byte) []ledgerArchives { return ledgerTestArchives(string(doc)) },
		lockDir: func() (string, error) { return filepath.Join(w.Root, ".git"), nil },
		wait:    ledgerRotateWait,
	}
}

func ledgerTestPut(t *testing.T, w base.World, rel, text string) {
	t.Helper()
	p := filepath.Join(w.Root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o640); err != nil {
		t.Fatal(err)
	}
}

func ledgerTestGet(t *testing.T, w base.World, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(w.Root, rel))
	if errors.Is(err, os.ErrNotExist) {
		return "absent"
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestLedgerRotateFiles(t *testing.T) {
	basetest.Beside(t)
	const both, old = ledgerTestOpen + ledgerTestDone, "# Archive\n\n## PC-S0-Z\n**CLOSED**\n"
	const more = "## PC-S1-C\n**CLOSED**\n"
	for _, c := range []struct {
		name            string
		ledger, archive string // "absent": no file
		args            []string
		apply           bool
		exit            int
		status, outcome string
		after, archived string
	}{
		{"no ledger", "absent", "absent", nil, true, 0, "SKIP", "", "absent", "absent"},
		{"empty", "", "absent", nil, true, 0, "SKIP", "", "", "absent"},
		{"nothing closed", ledgerTestOpen, "absent", nil, true, 0, "SKIP", "", ledgerTestOpen, "absent"},
		{"report", both, old, nil, false, 0, "", LedgerWouldMove, both, old},
		{"first move", both, "absent", nil, true, 0, "", LedgerMoved, ledgerTestOpen, ledgerArchiveHead + ledgerTestDone},
		{"later move", both, old, nil, true, 0, "", LedgerMoved, ledgerTestOpen, old + ledgerTestDone},
		{"archive with no line end", both, strings.TrimSuffix(old, "\n"), nil, true, 0, "", LedgerMoved, ledgerTestOpen, old + ledgerTestDone},
		{"half done", both, old + ledgerTestDone, nil, true, 0, "", LedgerCompleted, ledgerTestOpen, old + ledgerTestDone},
		{"half done, one more closed since", ledgerTestOpen + more + ledgerTestDone, old + ledgerTestDone, nil, true, 0, "", LedgerMoved, ledgerTestOpen, old + ledgerTestDone + more},
		{"an archived entry with the same title", both, old + ledgerTestDone + "more\n", nil, true, 0, "", LedgerMoved, ledgerTestOpen, old + ledgerTestDone + "more\n" + ledgerTestDone},
		{"the archive is the ledger", both, "absent", []string{"--archive", LedgerFile}, true, 1, "", "", both, "absent"},
		{"no line end", strings.TrimSuffix(both, "\n"), "absent", nil, true, 1, "", "", strings.TrimSuffix(both, "\n"), "absent"},
		{"not text", both + "\xff\n", "absent", nil, true, 1, "", "", both + "\xff\n", "absent"},
		{"a split entry", ledgerTestDone + "- **Note:** x\n", "absent", nil, true, 1, "", "", ledgerTestDone + "- **Note:** x\n", "absent"},
		{"unknown option", both, "absent", []string{"--apply"}, true, 2, "", "", both, "absent"},
		{"two ledgers", both, "absent", []string{LedgerFile, LedgerFile}, true, 2, "", "", both, "absent"},
		{"--archive with nothing", both, "absent", []string{"--archive"}, true, 2, "", "", both, "absent"},
	} {
		files := map[string]string{}
		if c.ledger != "absent" {
			files[LedgerFile] = c.ledger
		}
		if c.archive != "absent" {
			files[LedgerArchiveFile] = c.archive
		}
		w, ctl, r := ledgerTestRotator(t, files)
		got := r.verb(w, c.args, c.apply)
		if got.Exit != c.exit || got.Status != c.status || got.Values["outcome"] != c.outcome {
			t.Errorf("%s: %+v\n%s%s", c.name, got, ctl.Stdout(), ctl.Stderr())
		}
		if a, b := ledgerTestGet(t, w, LedgerFile), ledgerTestGet(t, w, LedgerArchiveFile); a != c.after || b != c.archived {
			t.Errorf("%s: ledger %q\narchive %q", c.name, a, b)
		}
		if c.outcome == LedgerMoved {
			if info, err := os.Stat(filepath.Join(w.Root, LedgerFile)); err != nil || info.Mode().Perm() != 0o640 {
				t.Errorf("%s: the ledger's mode changed: %v %v", c.name, info, err)
			}
		}
	}
}

func TestLedgerRotateLinks(t *testing.T) {
	basetest.Beside(t)
	const both = ledgerTestOpen + ledgerTestDone
	for _, c := range []struct {
		name, link, to string
		hard           bool
		exit           int
	}{
		{"the ledger is a link", LedgerFile, "real.md", false, 2},
		{"the ledger is a link to nothing", LedgerFile, "gone.md", false, 2},
		{"the archive is a link", LedgerArchiveFile, "real.md", false, 2},
		{"the archive is the ledger by another name", LedgerArchiveFile, "real.md", true, 1},
	} {
		files := map[string]string{ledgerDir + "real.md": both}
		if c.link == LedgerArchiveFile && !c.hard {
			files[LedgerFile] = both
		}
		w, ctl, r := ledgerTestRotator(t, files)
		at := func(rel string) string { return filepath.Join(w.Root, rel) }
		var err error
		if c.hard {
			if err = os.Link(at(ledgerDir+"real.md"), at(LedgerFile)); err == nil {
				err = os.Link(at(ledgerDir+"real.md"), at(c.link))
			}
		} else {
			err = os.Symlink(c.to, at(c.link))
		}
		if err != nil {
			t.Fatal(err)
		}
		if got := r.verb(w, nil, true); got.Exit != c.exit {
			t.Errorf("%s: %+v\n%s", c.name, got, ctl.Stderr())
		}
		if ledgerTestGet(t, w, ledgerDir+"real.md") != both {
			t.Errorf("%s: a file was written", c.name)
		}
	}
}

// ledgerFailFS runs before just ahead of a write to the file named, and fails the write when it returns an error.
type ledgerFailFS struct {
	base.FS
	name   string
	before func() error
}

func (f ledgerFailFS) WriteFile(p string, data []byte, mode uint32) error {
	if filepath.Base(p) == filepath.Base(f.name) {
		if err := f.before(); err != nil {
			return err
		}
	}
	return f.FS.WriteFile(p, data, mode)
}

func TestLedgerRotateStopped(t *testing.T) {
	basetest.Beside(t)
	const both = ledgerTestOpen + ledgerTestDone
	full := func() error { return errors.New("disk full") }
	w, _, r := ledgerTestRotator(t, map[string]string{LedgerFile: both})
	good := w.FS
	w.FS = ledgerFailFS{good, LedgerArchiveFile, full}
	if got := r.verb(w, nil, true); got.Exit != 2 || ledgerTestGet(t, w, LedgerFile) != both || ledgerTestGet(t, w, LedgerArchiveFile) != "absent" {
		t.Errorf("the archive could not be written: %+v", got)
	}
	w.FS = ledgerFailFS{good, LedgerFile, full}
	if got := r.verb(w, nil, true); got.Exit != 2 || ledgerTestGet(t, w, LedgerFile) != both {
		t.Errorf("the ledger could not be written: %+v", got)
	}
	w.FS = good
	if got := r.verb(w, nil, true); got.Values["outcome"] != LedgerCompleted || ledgerTestGet(t, w, LedgerFile) != ledgerTestOpen ||
		strings.Count(ledgerTestGet(t, w, LedgerArchiveFile), "PC-S1-A") != 1 {
		t.Errorf("the run after it: %+v, archive %q", got, ledgerTestGet(t, w, LedgerArchiveFile))
	}
}

func TestLedgerRotateChanged(t *testing.T) {
	basetest.Beside(t)
	const both = ledgerTestOpen + ledgerTestDone
	for _, rel := range []string{LedgerFile, LedgerArchiveFile} {
		w, ctl, r := ledgerTestRotator(t, map[string]string{LedgerFile: both, LedgerArchiveFile: "# Archive\n"})
		says := r.says
		r.says = func(doc []byte) []ledgerArchives { ledgerTestPut(t, w, rel, "# Someone wrote\n"); return says(doc) }
		if got := r.verb(w, nil, true); got.Exit != 1 || ledgerTestGet(t, w, rel) != "# Someone wrote\n" {
			t.Errorf("%s changed: %+v, now %q\n%s", rel, got, ledgerTestGet(t, w, rel), ctl.Stderr())
		}
	}
}

func TestLedgerRotateLock(t *testing.T) {
	basetest.Beside(t)
	const both = ledgerTestOpen + ledgerTestDone
	const gone = 1 << 30 // the largest number that a lock's reader takes; that of a process that has ended can be given to another one
	for _, c := range []struct {
		name string
		pid  int
		wait time.Duration
		exit int
	}{{"held by a process that is gone", gone, ledgerRotateWait, 0}, {"held by a live one", os.Getpid(), time.Millisecond, 2}} {
		w, ctl, r := ledgerTestRotator(t, map[string]string{LedgerFile: both})
		r.wait = c.wait
		ledgerTestPut(t, w, ".git/"+ledgerRotateLock+"/pid", strconv.Itoa(c.pid)+"\n")
		if got := r.verb(w, nil, false); got.Exit != 0 {
			t.Errorf("%s: a report needs the lock: %+v", c.name, got)
		}
		if got := r.verb(w, nil, true); got.Exit != c.exit || (ledgerTestGet(t, w, LedgerFile) == both) != (c.exit != 0) {
			t.Errorf("%s: %+v\n%s", c.name, got, ctl.Stderr())
		}
	}
	w, _, r := ledgerTestRotator(t, map[string]string{LedgerFile: both})
	r.lockDir = func() (string, error) { return "", errors.New("no git") }
	if got := r.verb(w, nil, true); got.Exit != 2 || ledgerTestGet(t, w, LedgerFile) != both {
		t.Errorf("no place for the lock: %+v", got)
	}
}

func TestLedgerDigestVerb(t *testing.T) {
	basetest.Beside(t)
	w, ctl := basetest.World(t, basetest.Installed())
	for rel, text := range map[string]string{"two.md": "---\npush_candidate: true\n---\nabove\n## One\n\n### Two\nbody\n### Three\nmore\n", "blank.md": "\n", "nul.md": "a\x00"} {
		ledgerTestPut(t, w, rel, text)
	}
	const want = "1\t1e32eb523fd4d19a56b1f1cb0a2a43940026b450\t## One\n2\t3d8426d5b59c676facc1cd448d4c47b8d5ae37b5\t### Three\n"
	if got := ledgerDigestRun(w, []string{"two.md"}); got.Exit != 0 || ctl.Stdout() != want || !strings.Contains(ctl.Stderr(), "above its first heading") {
		t.Errorf("%+v %q %q", got, ctl.Stdout(), ctl.Stderr())
	}
	if got := ledgerDigestRun(w, []string{"blank.md"}); got.Status != "SKIP" {
		t.Errorf("no block: %+v", got)
	}
	for _, args := range [][]string{nil, {""}, {"two.md", "x"}, {"gone.md"}, {"."}, {"nul.md"}} {
		if got := ledgerDigestRun(w, args); got.Exit != 2 {
			t.Errorf("%q: %+v", args, got)
		}
	}
	if ctl.Stdout() != want {
		t.Errorf("a failed run printed a block: %q", ctl.Stdout())
	}
}

// The dry run prints the two commands whole, with each name it was given written from the project's root, so
// that the pasted one acts on the same files.
func TestLedgerRotateIsFollowed(t *testing.T) {
	basetest.Beside(t)
	const both = ledgerTestOpen + ledgerTestDone
	outside, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	out := filepath.Join(outside, "out.md")
	must(t, os.WriteFile(out, []byte(both), 0o640))
	for _, c := range []struct {
		name            string
		from            string // below the root
		args            []string
		apply, reverify []string
		ledger, archive string // the two the pasted command writes
	}{
		{"the project's own ledger", "", nil,
			[]string{LedgerRotateApplyVerb}, []string{LedgerReverifyVerb},
			LedgerFile, LedgerArchiveFile},
		{"relative names from a subdirectory", "sub", []string{"my ledger.md", "--archive", "a.md"},
			[]string{LedgerRotateApplyVerb, "sub/my ledger.md", "--archive", "sub/a.md"}, []string{LedgerReverifyVerb, "--ledger", "sub/my ledger.md"},
			"sub/my ledger.md", "sub/a.md"},
		{"a ledger outside the root", "", []string{out},
			[]string{LedgerRotateApplyVerb, out}, []string{LedgerReverifyVerb, "--ledger", out},
			out, filepath.Join(outside, filepath.Base(LedgerArchiveFile))},
	} {
		// The ledger of the same name at the root is another file, which no case may write.
		w, ctl, r := ledgerTestRotator(t, map[string]string{LedgerFile: both, "my ledger.md": both, "sub/my ledger.md": both})
		at := func(p string) string {
			if strings.HasPrefix(p, "/") {
				return p
			}
			return filepath.Join(w.Root, p)
		}
		from := w
		from.Cwd = filepath.Join(w.Root, c.from)
		if got := r.verb(from, c.args, false); got.Exit != 0 {
			t.Fatalf("%s: %+v\n%s", c.name, got, ctl.Stderr())
		}
		said := ctl.Stdout()
		p := typedProject{t: t, w: w}
		if faults := p.typed(said, c.apply, c.reverify, []string{typedBare, LedgerRotateVerb}); len(faults) > 0 {
			t.Fatalf("%s: %v\n%s", c.name, faults, said)
		}
		root := w
		root.Cwd = w.Root
		// The words the shell hands over for the printed command, which typed has just held to these.
		if got := r.verb(root, c.apply[1:], true); got.Exit != 0 {
			t.Fatalf("%s: %+v\n%s", c.name, got, ctl.Stderr())
		}
		for file, want := range map[string]string{at(c.ledger): ledgerTestOpen, at(c.archive): ledgerArchiveHead + ledgerTestDone} {
			if b, err := os.ReadFile(file); err != nil || string(b) != want {
				t.Errorf("%s: %s holds %q (%v)", c.name, file, b, err)
			}
		}
		if other := "my ledger.md"; ledgerTestGet(t, w, other) != both {
			t.Errorf("%s: %s was written", c.name, other)
		}
	}
}
