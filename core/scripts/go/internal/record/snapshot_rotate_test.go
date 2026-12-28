package record

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const snapshotRotatePre = "# History\n\nwrite-only\n"

// snapshotRotateEntry is one headed entry of a history.
func snapshotRotateEntry(n int) string {
	return fmt.Sprintf("## [MOVED t%d from x — gate]\nbody of entry %d\n", n, n)
}

// snapshotRotateEntries is entries from..to in order.
func snapshotRotateEntries(from, to int) string {
	s := ""
	for n := from; n <= to; n++ {
		s += snapshotRotateEntry(n)
	}
	return s
}

// snapshotRotatePasted is a whole archived snapshot: the seven section headings.
func snapshotRotatePasted() string {
	s := ""
	for _, name := range SnapshotSections() {
		s += "## " + name + "\nrow of " + name + "\n"
	}
	return s
}

func TestSnapshotRotateCut(t *testing.T) {
	e, pasted := snapshotRotateEntries, snapshotRotatePasted()
	cases := []struct {
		name, history, moved, kept string
		keep, entries, movedN      int
		refuse                     string
	}{
		{"the preamble stays", snapshotRotatePre + e(1, 5), e(1, 3), snapshotRotatePre + e(4, 5), 2, 5, 3, ""},
		{"no preamble", e(1, 5), e(1, 3), e(4, 5), 2, 5, 3, ""},
		{"no final newline", strings.TrimSuffix(e(1, 3), "\n"), e(1, 2), strings.TrimSuffix(e(3, 3), "\n"), 1, 3, 2, ""},
		{"line ends of two bytes", "p\r\n## a\r\n1\r\n## b\r\n2\r\n", "## a\r\n1\r\n", "p\r\n## b\r\n2\r\n", 1, 2, 1, ""},
		{"no cut inside a pasted snapshot", e(1, 2) + pasted + e(3, 3), e(1, 1), e(2, 2) + pasted + e(3, 3), 2, 3, 1, ""},
		{"a section heading with trailing space is one", e(1, 2) + "## Open Items \t\r\nx\n", e(1, 1), e(2, 2) + "## Open Items \t\r\nx\n", 1, 2, 1, ""},
		{"a longer heading is not a section", e(1, 1) + "## Open Items now\nx\n", e(1, 1), "## Open Items now\nx\n", 1, 2, 1, ""},
		{"sections before the first cut point move too", pasted + e(1, 2), pasted + e(1, 1), e(2, 2), 1, 2, 1, ""},
		{"at the floor", e(1, 3), "", e(1, 3), 3, 3, 0, ""},
		{"at the floor behind old sections", pasted + e(1, 3), "", pasted + e(1, 3), 3, 3, 0, ""},
		{"one above the floor", e(1, 4), e(1, 1), e(2, 4), 3, 4, 1, ""},
		{"below the floor", e(1, 1), "", e(1, 1), 3, 1, 0, ""},
		{"empty", "", "", "", 3, 0, 0, ""},
		{"above the floor with a bare marker", e(1, 3) + "[MOVED x]\n", e(1, 1), e(2, 3) + "[MOVED x]\n", 2, 3, 1, ""},
		{"at the floor with a bare marker", e(1, 3) + "[MOVED x]\n", "", "", 3, 3, 0, "carries 1 move marker"},
		{"at the floor with an indented marker", e(1, 3) + " \t[MOVED x]\n", "", "", 3, 3, 0, "carries 1 move marker"},
		{"at the floor with a mention", e(1, 3) + "see [MOVED x]\n", "", e(1, 3) + "see [MOVED x]\n", 3, 3, 0, ""},
		{"no heading", "a\nb\n", "", "", 3, 0, 0, "has 2 lines and not one"},
		{"no heading, no newline", "a", "", "", 3, 0, 0, "has 1 lines and not one"},
		{"another heading level", "### a\nb\n", "", "", 3, 0, 0, "not one"},
		{"only the seven, few", pasted, "", "", 10, 0, 0, "own section names"},
		{"only the seven, many", pasted + pasted, "", "", 10, 0, 0, "own section names"},
		{"the seven and one more", pasted + e(1, 1), "", pasted + e(1, 1), 10, 1, 0, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := snapshotRotateCutHistory([]byte(c.history), c.keep)
			if c.refuse != "" {
				if !strings.Contains(got.Refuse, c.refuse) || len(got.Moved) != 0 {
					t.Fatalf("refuse %q, moved %q; want a refusal with %q", got.Refuse, got.Moved, c.refuse)
				}
				return
			}
			if got.Refuse != "" || string(got.Moved) != c.moved || string(got.Kept) != c.kept || got.Entries != c.entries || got.MovedEntries != c.movedN {
				t.Errorf("got %q moved %q kept %q entries %d/%d", got.Refuse, got.Moved, got.Kept, got.MovedEntries, got.Entries)
			}
		})
	}
	if got := snapshotRotateCutHistory([]byte(snapshotRotatePre+e(1, 2)), 1).Preamble; got != 3 {
		t.Errorf("preamble lines %d, want 3", got)
	}
}

func TestSnapshotRotateParse(t *testing.T) {
	good := []struct {
		args string
		want snapshotRotateArgs
	}{
		{"", snapshotRotateArgs{Keep: 10}},
		{"h.md --apply", snapshotRotateArgs{History: "h.md", Apply: true, Keep: 10}},
		{"--absorb s --archive a --keep-entries 1 h.md", snapshotRotateArgs{History: "h.md", Archive: "a", Absorb: "s", Keep: 1}},
	}
	for _, c := range good {
		if got, bad := snapshotRotateParse(strings.Fields(c.args)); bad != "" || got != c.want {
			t.Errorf("%q: %+v %q", c.args, got, bad)
		}
	}
	for args, want := range map[string]string{
		"--nope": "unknown argument", "-x": "unknown argument", "a b": "unknown argument 'b'",
		"--archive": "needs a value", "--absorb": "needs a value", "--keep-entries": "needs a value",
		"--archive --apply": "got the option", "--absorb --apply": "got the option",
		"--keep-entries 0": "positive integer", "--keep-entries x": "positive integer", "--keep-entries -1": "positive integer",
		"--keep-entries +5": "positive integer", "--keep-entries 99999999999999999999": "positive integer",
	} {
		if _, bad := snapshotRotateParse(strings.Fields(args)); !strings.Contains(bad, want) {
			t.Errorf("%q: %q, want %q", args, bad, want)
		}
	}
	for _, args := range [][]string{{""}, {"--archive", ""}} {
		if _, bad := snapshotRotateParse(args); bad == "" {
			t.Errorf("%q was taken", args)
		}
	}
}

func TestSnapshotRotateSameFile(t *testing.T) {
	for _, c := range []struct{ history, archive, absorb, one, other string }{
		{"/h", "/h", "", "--archive", "the history"},
		{"/h", "/a", "/a", "--absorb", "the archive"},
		{"/h", "/a", "/h", "--absorb", "the history"},
		{"/h", "/a", "/s", "", ""},
		{"/d/History.md", "/d/history.md", "", "--archive", "the history"},
		{"/d/h.md", "/d/a.md", "/d/H.MD", "--absorb", "the history"},
		{"/d/h.md", "/d/h.md2", "/d/h.m", "", ""},
		{"/h", "/a", "", "", ""},
	} {
		if one, other := snapshotRotateSameFile(c.history, c.archive, c.absorb); one != c.one || other != c.other {
			t.Errorf("%+v: %q %q", c, one, other)
		}
	}
}

func TestSnapshotRotateBlocks(t *testing.T) {
	c := snapshotRotateCut{Moved: []byte("## a\nx\n"), MovedEntries: 1}
	if got := string(snapshotRotateMovedBlock("/d/h.md", c)); got != "\n<!-- rotated from h.md: 2 lines, 1 entries -->\n\n## a\nx\n" {
		t.Errorf("moved block %q", got)
	}
	if got := string(snapshotRotateAbsorbedBlock("/d/s.md", []byte("a\nb"))); got != "\n<!-- absorbed whole snapshot from s.md at fresh start: 1 lines -->\n\na\nb" {
		t.Errorf("absorbed block %q", got)
	}
}

// snapshotRotateFx is a project with its three files at their default paths.
type snapshotRotateFx struct {
	t                          *testing.T
	w                          base.World
	c                          *basetest.Control
	history, archive, snapshot string
}

func snapshotRotateWorld(t *testing.T) *snapshotRotateFx {
	t.Helper()
	w, c := basetest.World(t)
	c.SetEnv(SnapshotLockTenthsEnv, "2")
	if err := os.MkdirAll(OutputDir(w), 0o755); err != nil {
		t.Fatal(err)
	}
	return &snapshotRotateFx{t, w, c, SnapshotHistoryPath(w), SnapshotArchivePath(w), SnapshotPath(w)}
}

func (f *snapshotRotateFx) put(path, text string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

// get is a file's text, or "<absent>".
func (f *snapshotRotateFx) get(path string) string {
	f.t.Helper()
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "<absent>"
	}
	if err != nil {
		f.t.Fatal(err)
	}
	return string(b)
}

func (f *snapshotRotateFx) all() string {
	f.t.Helper()
	return f.get(f.history) + "\x00" + f.get(f.archive) + "\x00" + f.get(f.snapshot)
}

// run runs the verb, checks its exit, and checks that it left no lock.
func (f *snapshotRotateFx) run(exit int, args ...string) base.Result {
	f.t.Helper()
	res := SnapshotRotate(f.w, args)
	if res.Exit != exit {
		f.t.Fatalf("%v: exit %d, want %d; stdout %q stderr %q", args, res.Exit, exit, f.c.Stdout(), f.c.Stderr())
	}
	if _, err := os.Lstat(SnapshotLock(f.w).Dir); err == nil {
		f.t.Errorf("%v: a lock directory is left", args)
	}
	return res
}

// refused runs the verb, expecting a refusal that says want and changes no file.
func (f *snapshotRotateFx) refused(exit int, want string, args ...string) base.Result {
	f.t.Helper()
	before, said := f.all(), len(f.c.Stderr())
	res := f.run(exit, args...)
	if f.all() != before {
		f.t.Errorf("%v: a refusal changed a file", args)
	}
	if got := f.c.Stderr()[said:]; !strings.Contains(got, want) {
		f.t.Errorf("%v: stderr %q, want %q", args, got, want)
	}
	return res
}

// staged is what git's index holds that no commit does.
func (f *snapshotRotateFx) staged() string {
	f.t.Helper()
	out := base.Git(f.w, f.w.Root, "ls-files")
	if out.Err != nil || out.Exit != 0 {
		f.t.Fatalf("git ls-files: %v %s", out.Err, out.Stderr)
	}
	return string(out.Stdout)
}

func (f *snapshotRotateFx) isStaged() bool {
	return strings.Contains(f.staged(), SnapshotArchiveRel)
}

const snapshotRotateSnap = "# Pipeline Snapshot\nstale row\n"

func snapshotRotateMoved(entries int, body string) string {
	return fmt.Sprintf("\n<!-- rotated from %s: %d lines, %d entries -->\n\n%s", SnapshotHistoryName, strings.Count(body, "\n"), entries, body)
}

func snapshotRotateAbsorbed(body string) string {
	return fmt.Sprintf("\n<!-- absorbed whole snapshot from %s at fresh start: %d lines -->\n\n%s", SnapshotName, strings.Count(body, "\n"), body)
}

func TestSnapshotRotateReportWritesNothing(t *testing.T) {
	f := snapshotRotateWorld(t)
	f.put(f.history, snapshotRotatePre+snapshotRotateEntries(1, 12))
	f.put(f.archive, "old archive\n")
	f.put(f.snapshot, snapshotRotateSnap)
	f.w.Lock = func(base.LockSpec) (func(), error) {
		t.Error("a report took the lock")
		return func() {}, nil
	}
	before := f.all()
	f.run(0, "--absorb", f.snapshot)
	if f.all() != before || f.isStaged() {
		t.Error("a report wrote")
	}
	out := f.c.Stdout()
	if strings.Count(out, "\n") != 1 || !strings.Contains(out, "2 of 12 entr(ies), 4 of 27 lines") || !strings.Contains(out, "would be moved, 3 preamble + 20 live") ||
		!strings.Contains(out, "(2 lines) would be absorbed") || !strings.Contains(out, "--apply") {
		t.Errorf("report %q", out)
	}
}

func TestSnapshotRotateApply(t *testing.T) {
	f := snapshotRotateWorld(t)
	f.put(f.history, snapshotRotatePre+snapshotRotateEntries(1, 12))
	if err := os.Chmod(f.history, 0o640); err != nil {
		t.Fatal(err)
	}
	f.run(0, "--apply") // the archive's directory does not exist yet
	if got := f.get(f.history); got != snapshotRotatePre+snapshotRotateEntries(3, 12) {
		t.Errorf("history %q", got)
	}
	if got, want := f.get(f.archive), snapshotRotateArchiveHeading+snapshotRotateMoved(2, snapshotRotateEntries(1, 2)); got != want {
		t.Errorf("archive %q, want %q", got, want)
	}
	for _, says := range []string{"rotated out of `pipeline-snapshot-history.md` by\n`scripts/ai-dlc/go/ai-dlc snapshot rotate`,", "Check 35\n(`ai-dlc check snapshot-conservation`) reads"} {
		if !strings.Contains(f.get(f.archive), says) {
			t.Errorf("a new archive does not say %q", says)
		}
	}
	if st, _ := os.Stat(f.history); st.Mode().Perm() != 0o640 {
		t.Errorf("history mode %v", st.Mode())
	}
	if !f.isStaged() {
		t.Error("the archive is not staged")
	}
	if out := f.c.Stdout(); strings.Count(out, "\n") != 1 || strings.Contains(out, "would") || !strings.Contains(out, "moved") {
		t.Errorf("said %q", out)
	}
	before := f.all()
	f.run(0, "--apply")
	if f.all() != before || !strings.Contains(f.c.Stdout(), "nothing to rotate (23 lines stay)") {
		t.Errorf("a second run: %q", f.c.Stdout())
	}
	// The next rotation appends without a second heading.
	f.run(0, "--apply", "--keep-entries", "9")
	if got := f.get(f.archive); strings.Count(got, "# Pipeline snapshot — archive") != 1 || !strings.HasSuffix(got, snapshotRotateMoved(1, snapshotRotateEntry(3))) {
		t.Errorf("archive after two rotations %q", got)
	}
}

func TestSnapshotRotateNamedPaths(t *testing.T) {
	f := snapshotRotateWorld(t)
	f.put(filepath.Join(f.w.Root, "sub", "h.md"), snapshotRotateEntries(1, 3))
	f.run(0, "sub/h.md", "--apply", "--keep-entries", "1")
	if got := f.get(filepath.Join(f.w.Root, "sub", SnapshotArchiveRel)); !strings.Contains(got, "rotated from h.md: 4 lines, 2 entries") {
		t.Errorf("the archive beside a named history: %q", got)
	}
	f.put(filepath.Join(f.w.Root, "sub", "h.md"), snapshotRotateEntries(1, 3))
	f.run(0, "sub/h.md", "--apply", "--keep-entries", "1", "--archive", "sub/a.md")
	if got := f.get(filepath.Join(f.w.Root, "sub", "a.md")); !strings.Contains(got, "body of entry 2") {
		t.Errorf("a named archive: %q", got)
	}
	// A named path with ".." after a link is the file the system resolves: the history where the link
	// leads is rotated, the one beside the link is not read. A path that does not resolve is refused.
	far := filepath.Join(f.w.Root, "far")
	f.put(filepath.Join(far, "h.md"), snapshotRotateEntries(1, 3))
	if err := os.MkdirAll(filepath.Join(far, "deep"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(far, "deep"), filepath.Join(f.w.Root, "sub", "lnk")); err != nil {
		t.Fatal(err)
	}
	f.put(filepath.Join(f.w.Root, "sub", "h.md"), snapshotRotateEntries(1, 3))
	f.run(0, "sub/lnk/../h.md", "--apply", "--keep-entries", "1", "--archive", "sub/lnk/../a.md")
	if got := f.get(filepath.Join(far, "a.md")); !strings.Contains(got, "rotated from h.md: 4 lines, 2 entries") {
		t.Errorf("the archive where the link leads: %q", got)
	}
	if got := f.get(filepath.Join(f.w.Root, "sub", "h.md")); got != snapshotRotateEntries(1, 3) {
		t.Errorf("the history beside the link was rotated: %q", got)
	}
	// An archive under directories that are not there yet is made there, under where the link leads.
	f.put(filepath.Join(far, "h.md"), snapshotRotateEntries(1, 3))
	f.run(0, "sub/lnk/../h.md", "--apply", "--keep-entries", "1", "--archive", "sub/lnk/../new/deeper/a.md")
	if got := f.get(filepath.Join(far, "new", "deeper", "a.md")); !strings.Contains(got, "body of entry 2") {
		t.Errorf("the archive under new directories: %q", got)
	}
	f.run(2, "sub/lnk/../h.md", "--apply", "--keep-entries", "1", "--archive", "sub/lnk/../nope/../a2.md")
	if _, err := os.Lstat(filepath.Join(far, "a2.md")); err == nil {
		t.Error("an archive named through a missing directory was written as text")
	}
	// A file named with a closing slash is named as a directory: refused, as the system refuses to open it.
	before := f.get(filepath.Join(far, "h.md"))
	f.run(2, "sub/lnk/../h.md/", "--apply", "--keep-entries", "1")
	if got := f.get(filepath.Join(far, "h.md")); got != before {
		t.Errorf("a history named with a closing slash was rotated: %q", got)
	}
	f.run(2, "sub/nope/../h.md", "--apply", "--keep-entries", "1")
	if got := f.get(filepath.Join(f.w.Root, "sub", "h.md")); got != snapshotRotateEntries(1, 3) {
		t.Errorf("a history that does not resolve was rotated as text: %q", got)
	}
}

func TestSnapshotRotateRefusesTheHistory(t *testing.T) {
	f := snapshotRotateWorld(t)
	f.put(f.snapshot, snapshotRotateSnap)
	for text, want := range map[string]string{
		"no heading\n":                             "not one '## ' heading",
		snapshotRotatePasted():                     "own section names",
		snapshotRotateEntry(1) + "[MOVED x] row\n": "move marker",
	} {
		f.put(f.history, text)
		f.refused(1, want, "--apply", "--absorb", f.snapshot)
		f.refused(1, want)
	}
	if strings.Contains(f.c.Stdout(), "nothing to rotate") {
		t.Error("said nothing to rotate of a history that cannot be cut")
	}
	f.put(f.history, snapshotRotateEntry(1))
	f.run(0, "--apply", "--absorb", f.snapshot)
}

func TestSnapshotRotateUsage(t *testing.T) {
	f := snapshotRotateWorld(t)
	f.put(f.history, snapshotRotateEntries(1, 3))
	f.put(f.snapshot, snapshotRotateSnap)
	f.refused(2, "unknown argument", "--nope", "--apply")
	f.refused(2, "names no file", "--apply", "--absorb", f.snapshot+"x")
	f.refused(2, "names no file", "--apply", "--absorb", OutputDir(f.w))
	f.refused(2, "same file", "--apply", "--archive", f.history)
	f.refused(2, "same file", "--apply", "--absorb", f.history)
	f.refused(2, "same file", "--apply", "--absorb", f.snapshot, "--archive", f.snapshot)
	link := filepath.Join(OutputDir(f.w), "link.md")
	if err := os.Symlink(f.history, link); err != nil {
		t.Fatal(err)
	}
	f.refused(2, "same file", "--apply", "--keep-entries", "1", "--archive", link)
	f.run(0, "--apply", "--keep-entries", "1", "--absorb", f.snapshot, "--archive", filepath.Join(OutputDir(f.w), "other.md"))
}

func TestSnapshotRotateIgnoredArchive(t *testing.T) {
	f := snapshotRotateWorld(t)
	f.put(f.history, snapshotRotateEntries(1, 12))
	f.put(f.snapshot, snapshotRotateSnap)
	ignore := filepath.Join(f.w.Root, ".gitignore")
	f.put(ignore, "pipeline-history/\n")
	f.refused(1, "git-ignored", "--apply")
	f.refused(1, "git-ignored")
	f.refused(1, "git-ignored", "--apply", "--keep-entries", "12", "--absorb", f.snapshot)
	f.run(0, "--apply", "--keep-entries", "12") // nothing goes there
	f.put(ignore, "other/\n")
	f.run(0, "--apply")
}

func TestSnapshotRotateGitCannotAnswer(t *testing.T) {
	f := snapshotRotateWorld(t)
	f.put(f.history, snapshotRotateEntries(1, 12))
	f.refused(1, "could not answer", "--apply", "--archive", filepath.Join(t.TempDir(), "a.md")) // outside the work tree
	run := f.w.Run
	f.w.Run = func(base.Cmd) base.Out { return base.Out{Exit: -1, Err: errors.New("no git")} }
	f.refused(1, "no git", "--apply")
	f.w.Run = run
	f.run(0, "--apply")
}

func TestSnapshotRotateStageFails(t *testing.T) {
	f := snapshotRotateWorld(t)
	f.put(f.history, snapshotRotateEntries(1, 12))
	f.put(f.snapshot, snapshotRotateSnap)
	run, failed := f.w.Run, 0
	f.w.Run = func(c base.Cmd) base.Out {
		if len(c.Argv) > 1 && c.Argv[1] == "add" {
			failed++
			if _, err := os.Stat(SnapshotLock(f.w).Dir); err != nil {
				t.Error("git add ran without the lock")
			}
			return base.Out{Exit: 128, Stderr: []byte("index.lock exists")}
		}
		if _, err := os.Stat(SnapshotLock(f.w).Dir); err == nil {
			t.Errorf("%v ran under the lock", c.Argv)
		}
		return run(c)
	}
	f.run(1, "--apply", "--absorb", f.snapshot)
	if failed != 1 || f.get(f.history) != snapshotRotateEntries(1, 12) || f.get(f.snapshot) != snapshotRotateSnap {
		t.Errorf("a failed stage (%d) changed the history or the snapshot", failed)
	}
	if !strings.Contains(f.c.Stderr(), "index.lock exists") {
		t.Errorf("stderr %q", f.c.Stderr())
	}
	f.w.Run = run
	f.run(0, "--apply", "--absorb", f.snapshot)
}

// An archive left untracked is staged by a run that has nothing to rotate.
func TestSnapshotRotateStagesAnExistingArchive(t *testing.T) {
	for _, history := range []string{"", snapshotRotateEntries(1, 2)} {
		f := snapshotRotateWorld(t)
		if history != "" {
			f.put(f.history, history)
		}
		f.put(f.archive, "old\n")
		f.run(0)
		if f.isStaged() {
			t.Error("a report staged")
		}
		before := f.all()
		f.run(0, "--apply")
		if !f.isStaged() || f.all() != before {
			t.Errorf("history %q: staged %v", history, f.isStaged())
		}
	}
}

func TestSnapshotRotateAbsorb(t *testing.T) {
	long := snapshotRotatePre + snapshotRotateEntries(1, 12)
	floor := snapshotRotateEntries(1, 10)
	for _, c := range []struct{ name, history, after, moved string }{
		{"no history", "", "<absent>", ""},
		{"at the floor", floor, floor, ""},
		{"nothing older than the cut", snapshotRotatePasted() + floor, snapshotRotatePasted() + floor, ""},
		{"a rotation", long, snapshotRotatePre + snapshotRotateEntries(3, 12), snapshotRotateMoved(2, snapshotRotateEntries(1, 2))},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := snapshotRotateWorld(t)
			if c.history != "" {
				f.put(f.history, c.history)
			}
			snap := strings.TrimSuffix(snapshotRotateSnap, "\n") // no final newline
			f.put(f.snapshot, snap)
			if err := os.Chmod(f.snapshot, 0o600); err != nil {
				t.Fatal(err)
			}
			f.run(0, "--apply", "--absorb", f.snapshot)
			if got := f.get(f.history); got != c.after {
				t.Errorf("history %q", got)
			}
			if got, want := f.get(f.archive), snapshotRotateArchiveHeading+c.moved+snapshotRotateAbsorbed(snap); got != want {
				t.Errorf("archive %q, want %q", got, want)
			}
			if st, err := os.Stat(f.snapshot); err != nil || st.Size() != 0 || st.Mode().Perm() != 0o600 {
				t.Errorf("snapshot %v %v", st, err)
			}
			if !f.isStaged() {
				t.Error("the archive is not staged")
			}
			before := f.all()
			f.run(0, "--apply", "--absorb", f.snapshot)
			if f.all() != before || !strings.Contains(f.c.Stdout(), "already empty") {
				t.Errorf("an empty snapshot absorbed again changed a file; %q", f.c.Stdout())
			}
		})
	}
	f := snapshotRotateWorld(t)
	f.put(f.snapshot, "")
	f.run(0, "--apply", "--absorb", f.snapshot)
	if f.get(f.archive) != "<absent>" {
		t.Error("an empty snapshot made an archive")
	}
}

func TestSnapshotRotateAbsorbThroughALink(t *testing.T) {
	f := snapshotRotateWorld(t)
	target := filepath.Join(f.w.Root, "real.md")
	f.put(target, snapshotRotateSnap)
	if err := os.Symlink(target, f.snapshot); err != nil {
		t.Fatal(err)
	}
	f.run(0, "--apply", "--absorb", f.snapshot)
	if st, _ := os.Lstat(f.snapshot); st.Mode()&os.ModeSymlink == 0 || f.get(target) != "" {
		t.Error("the link was replaced or its target kept its content")
	}
}

func TestSnapshotRotateAbsorbElsewhere(t *testing.T) {
	f := snapshotRotateWorld(t)
	f.put(f.history, snapshotRotateEntries(1, 12))
	other := filepath.Join(f.w.Root, "sub", SnapshotName)
	f.put(other, snapshotRotateSnap)
	f.refused(1, "outside the history's directory", "--apply", "--absorb", other)
	if f.get(other) != snapshotRotateSnap {
		t.Error("the snapshot changed")
	}
	f.put(f.snapshot, snapshotRotateSnap)
	f.run(0, "--apply", "--absorb", OutputName+"/"+SnapshotName)
}

func TestSnapshotRotateSymlinkedHistory(t *testing.T) {
	f := snapshotRotateWorld(t)
	target := filepath.Join(OutputDir(f.w), "real.md")
	f.put(target, snapshotRotateEntries(1, 12))
	if err := os.Symlink(target, f.history); err != nil {
		t.Fatal(err)
	}
	f.refused(1, "symlink", "--apply")
	f.run(0, target, "--apply")
}

func TestSnapshotRotateOutsideGit(t *testing.T) {
	f := snapshotRotateWorld(t)
	if err := os.RemoveAll(filepath.Join(f.w.Root, ".git")); err != nil {
		t.Fatal(err)
	}
	run := f.w.Run
	f.w.Run = func(c base.Cmd) base.Out {
		if c.Argv[1] == "add" {
			t.Error("git add outside a work tree")
		}
		c.Env = append(c.Env, "GIT_CEILING_DIRECTORIES="+filepath.Dir(f.w.Root))
		return run(c)
	}
	f.put(f.history, snapshotRotateEntries(1, 12))
	f.put(f.snapshot, snapshotRotateSnap)
	f.run(0, "--apply", "--absorb", f.snapshot)
	if f.get(f.history) != snapshotRotateEntries(3, 12) || f.get(f.snapshot) != "" {
		t.Error("not rotated outside git")
	}
}

func TestSnapshotRotateLockHeld(t *testing.T) {
	f := snapshotRotateWorld(t)
	f.put(f.history, snapshotRotateEntries(1, 12))
	f.put(f.snapshot, snapshotRotateSnap)
	const other = 4242
	f.c.SetAlive(other, basetest.Start)
	lock := SnapshotLock(f.w).Dir
	f.put(filepath.Join(lock, "pid"), fmt.Sprintf("%d\n%d\n", other, basetest.Start.Unix()))
	before := f.all()
	res := SnapshotRotate(f.w, []string{"--apply", "--absorb", f.snapshot})
	if res.Exit != 2 || res.Values[SnapshotRefusedKey] != SnapshotRefusedLock || f.all() != before || !strings.Contains(f.c.Stderr(), "lock") {
		t.Errorf("%+v stderr %q", res, f.c.Stderr())
	}
	if _, err := os.Stat(lock); err != nil {
		t.Error("the other holder's lock is gone")
	}
	f.c.SetDead(other)
	f.run(0, "--apply", "--absorb", f.snapshot)
}

// A peer that appended before the lock was got keeps its line: the cut is computed from a read under the lock.
func TestSnapshotRotateReadsUnderTheLock(t *testing.T) {
	f := snapshotRotateWorld(t)
	f.put(f.history, snapshotRotateEntries(1, 10))
	lock := f.w.Lock
	f.w.Lock = func(l base.LockSpec) (func(), error) {
		unlock, err := lock(l)
		f.put(f.history, snapshotRotateEntries(1, 11))
		return unlock, err
	}
	f.run(0, "--apply")
	if f.get(f.history) != snapshotRotateEntries(2, 11) || !strings.HasSuffix(f.get(f.archive), snapshotRotateMoved(1, snapshotRotateEntry(1))) {
		t.Errorf("history %q archive %q", f.get(f.history), f.get(f.archive))
	}
}

// No state directory: an apply has nothing to do and makes none.
func TestSnapshotRotateNoStateDirectory(t *testing.T) {
	w, c := basetest.World(t)
	if res := SnapshotRotate(w, []string{"--apply"}); res.Exit != 0 || !strings.Contains(c.Stdout(), "no history at") {
		t.Errorf("%+v %q", res, c.Stderr())
	}
	if _, err := os.Stat(OutputDir(w)); err == nil {
		t.Error("the state directory was made")
	}
}

// snapshotRotateFS fails the write number fail (from 1), and runs before ahead of each write.
type snapshotRotateFS struct {
	base.FS
	fail, n int
	part    bool // a failed append leaves half its bytes
	before  func(path string)
}

func (s *snapshotRotateFS) step(path string) error {
	s.n++
	if s.before != nil {
		s.before(path)
	}
	if s.n == s.fail {
		return errors.New("injected")
	}
	return nil
}

func (s *snapshotRotateFS) WriteFile(p string, b []byte, mode uint32) error {
	if err := s.step(p); err != nil {
		return err
	}
	return s.FS.WriteFile(p, b, mode)
}

func (s *snapshotRotateFS) Append(p string, b []byte, mode uint32) error {
	if err := s.step(p); err != nil {
		if s.part {
			s.FS.Append(p, b[:len(b)/2], mode)
		}
		return err
	}
	return s.FS.Append(p, b, mode)
}

// Each write fails in turn: append 1, history 2, snapshot 3; the stage's failure has its own test.
func TestSnapshotRotateEachWriteFails(t *testing.T) {
	history := snapshotRotatePre + snapshotRotateEntries(1, 12)
	for _, c := range []struct {
		fail int
		part bool
		want string
	}{
		{1, false, "could not append"}, {1, true, "could not append"}, {2, false, "writing the new history failed"}, {3, false, "NOT emptied"},
	} {
		t.Run(fmt.Sprintf("write %d part %v", c.fail, c.part), func(t *testing.T) {
			f := snapshotRotateWorld(t)
			f.put(f.history, history)
			f.put(f.snapshot, snapshotRotateSnap)
			whole := func(when string) {
				all := "\n" + f.all()
				for _, l := range strings.Split(strings.TrimSpace(history+snapshotRotateSnap), "\n") {
					if !strings.Contains(strings.ReplaceAll(all, "\x00", "\n"), "\n"+l+"\n") {
						t.Errorf("%s: line %q is in no file", when, l)
					}
				}
			}
			real := f.w.FS
			inj := &snapshotRotateFS{FS: real, fail: c.fail, part: c.part, before: func(string) { whole("before a write") }}
			f.w.FS = inj
			f.run(1, "--apply", "--absorb", f.snapshot)
			if inj.n != c.fail || !strings.Contains(f.c.Stderr(), c.want) {
				t.Errorf("%d writes, stderr %q", inj.n, f.c.Stderr())
			}
			whole("after the failure")
			if f.get(f.snapshot) != snapshotRotateSnap || c.fail < 3 && f.get(f.history) != history {
				t.Error("a file shrank")
			}
			f.w.FS = real
			f.run(0, "--apply", "--absorb", f.snapshot)
			whole("after the re-run")
			if f.get(f.snapshot) != "" || f.get(f.history) != snapshotRotatePre+snapshotRotateEntries(3, 12) || !f.isStaged() {
				t.Error("the re-run did not finish")
			}
		})
	}
}

// A writer that takes no lock changes a file between the read and the cut: nothing of its text is lost.
func TestSnapshotRotateFileChangedMeanwhile(t *testing.T) {
	for _, snapshot := range []bool{false, true} {
		f := snapshotRotateWorld(t)
		f.put(f.history, snapshotRotateEntries(1, 12))
		f.put(f.snapshot, snapshotRotateSnap)
		target, want := f.history, "writing the new history failed"
		if snapshot {
			target, want = f.snapshot, "NOT emptied"
		}
		changed := f.get(target) + "late line\n"
		f.w.FS = &snapshotRotateFS{FS: f.w.FS, before: func(string) { f.put(target, changed) }}
		f.run(1, "--apply", "--absorb", f.snapshot)
		if f.get(target) != changed || !strings.Contains(f.c.Stderr(), want) || !strings.Contains(f.c.Stderr(), "changed while") {
			t.Errorf("%s: %q, stderr %q", target, f.get(target), f.c.Stderr())
		}
	}
}

// An archive that takes the bytes and keeps none stops the run before anything is cut.
func TestSnapshotRotateArchiveDidNotGrow(t *testing.T) {
	f := snapshotRotateWorld(t)
	if err := os.RemoveAll(filepath.Join(f.w.Root, ".git")); err != nil {
		t.Fatal(err)
	}
	f.put(f.history, snapshotRotateEntries(1, 12))
	f.refused(1, "grew by 0 bytes", "--apply", "--archive", "/dev/null")
}

func TestSnapshotRotateRegistered(t *testing.T) {
	f := snapshotRotateWorld(t)
	if res := base.Call(f.w, SnapshotRotateVerb); res.Exit != 0 || !strings.Contains(string(res.Printed), "nothing to rotate") {
		t.Errorf("%+v", res)
	}
}
