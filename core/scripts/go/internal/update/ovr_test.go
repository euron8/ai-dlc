package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/basetest"
)

const ovrName = "o v/é.md"

// ovrText is an override's content by letters: S the stamp moved, T moved otherwise; M the pull's line, C that line
// changed another way; O an edit of the operator's elsewhere. "H" is what is committed.
func ovrText(what string) string {
	sha, line, end := "aaa", "line five", "line twelve"
	for _, c := range what {
		switch c {
		case 'S':
			sha = "bbb"
		case 'T':
			sha = "ccc"
		case 'M':
			line = "the pull's five"
		case 'C':
			line = "another five"
		case 'O':
			end = "the operator's twelve"
		}
	}
	return "---\nbase_sha:  " + sha + "\n---\nline four\n" + line + "\nsix\nseven\neight\nnine\nten\neleven\n" + end + "\nlast\n"
}

// ovrMade is a project that has committed the override and another file.
var ovrMade = basetest.Prepare(func(m *basetest.Making) error {
	t, w := preparing{}, m.World
	put(t, w.Root, ovrName, ovrText("H"))
	put(t, w.Root, "other", "x")
	gitMade(w, w.Root, "add", "-A")
	gitMade(w, w.Root, "commit", "-qm", "one")
	return nil
}, basetest.Installed())

// ovrPlay runs the steps in a project of its own and returns the record's row after each write that is recorded,
// the index stamp as "-" or "stamp N", N counting the different ones.
func ovrPlay(t *testing.T, steps string) []string {
	t.Helper()
	w, _, _ := ovrMade.CopyToChange(t, basetest.BetweenRuns)
	p, err := ProjOpen(w, w.Root)
	must(t, err)
	r := p.Root()
	at := filepath.Join(r, ovrName)
	set := func(what string) {
		if what == "" {
			must(t, os.RemoveAll(at))
		} else {
			put(t, r, ovrName, ovrText(what))
		}
	}
	var rows []string
	stamps := map[string]string{"-": "-"}
	for _, step := range strings.Fields(steps) {
		op, what, _ := strings.Cut(step, ":")
		switch op {
		case "write":
			set(what)
		case "add":
			git(t, w, r, "add", "-A")
		case "unstage":
			git(t, w, r, "rm", "-q", "--cached", ovrName)
		case "commit":
			git(t, w, r, "add", "-A")
			git(t, w, r, "commit", "-q", "--allow-empty", "-m", "next")
		case "checkout":
			git(t, w, r, "checkout", "--", ovrName)
		case "merge", "stamp", "retire":
			before, err := OvrBefore(p, ovrName)
			must(t, err)
			set(what)
			must(t, OvrRecord(p, map[string]OvrKind{"merge": OvrMerge, "stamp": OvrStamp, "retire": OvrRetire}[op], at, before))
			text, _ := os.ReadFile(filepath.Join(r, ".git/ai-dlc-pull/override-resolutions"))
			f := strings.Split(strings.TrimSuffix(string(text), "\n"), "\t")
			if len(f) != 6 {
				t.Fatalf("%s: the record reads %q", steps, text)
			}
			if stamps[f[5]] == "" {
				stamps[f[5]] = "stamp " + string(rune('0'+len(stamps)))
			}
			f[5] = stamps[f[5]]
			rows = append(rows, strings.Join(f, " | "))
		default:
			t.Fatalf("no step %q", step)
		}
	}
	return rows
}

// ovrSteps has no row that another row begins with: the longer one compares the same writes.
var ovrSteps = []string{
	"retire", "write:O merge:MO", "write:O retire",
	"merge:M stamp:SM retire", "merge:M write:MO retire", "merge:M write:MO merge:MOS", "merge:M write:H merge:M", "merge:M write:C merge:CS",
	"merge:M write:C stamp:CS", "merge:M add stamp:SM", "merge:M commit stamp:SM", "merge:M write:O merge:MO",
	"stamp:S write:C stamp:CS", "stamp:SM write:C stamp:CS", "stamp:SM write:SC stamp:TC", "stamp:S write:SO stamp:TO", "stamp:S checkout write:O stamp:SO",
	"write:O stamp:SO stamp:TO", "write:O stamp:SO merge:MO", "write:O stamp:SO write:H stamp:S", "merge:M retire write:H merge:M", "merge:M retire write:O merge:MO",
	"write:O add write:H retire", "merge:M add retire", "merge:M write:C retire", "merge:M checkout merge:M", "merge:MS write:C stamp:CS",
	"merge:M checkout write:C stamp:CS write:CSO stamp:CTO", "merge:M checkout write:C stamp:CS write:M stamp:MS", "write:O add retire", "unstage merge:M", "unstage retire", "merge:M unstage write:C stamp:CS", "merge:M write:MO add stamp:MOS stamp:MOT",
}

// The shell's side is pull-key.sh's pk_ovr_blob <project> <file> before each write that is recorded, and pk_ovr_record
// <kind> <project> <file> <that blob> after it, in ovrPlay's place for the Go's two.
func TestOvrRecordAgainstTheShell(t *testing.T) {
	calls := basetest.Kept(t, len(ovrSteps)).Calls(t)
	for _, steps := range ovrSteps {
		shell := calls.Answer(steps).Out
		t.Run(steps, func(t *testing.T) {
			basetest.Beside(t)
			if mine := strings.Join(ovrPlay(t, steps), "\n"); mine != shell {
				t.Errorf("the Go:\n%s\nthe shell:\n%s", mine, shell)
			}
		})
	}
}

func TestOvrRecordAlone(t *testing.T) {
	basetest.Beside(t)
	w, p := openProjToChange(t, basetest.BetweenRuns)
	r := p.Root()
	put(t, r, ovrName, ovrText("H"))
	put(t, r, "second", ovrText("H"))
	git(t, w, r, "add", "-A")
	git(t, w, r, "commit", "-qm", "one")
	if rows, err := OvrLive(p); err != nil || rows != nil {
		t.Errorf("no record: %v %v", rows, err)
	}
	write := func(name, what string, kind OvrKind) error {
		before, err := OvrBefore(p, name)
		must(t, err)
		put(t, r, name, ovrText(what))
		return OvrRecord(p, kind, name, before)
	}
	must(t, write(ovrName, "M", OvrMerge))
	must(t, write("second", "S", OvrStamp))
	rows, err := OvrLive(p)
	if err != nil || len(rows) != 2 || rows[0].Path != ovrName || rows[0].State != OvrMerged || rows[1].State != OvrStamped {
		t.Fatalf("two rows: %+v %v", rows, err)
	}
	// Git writing the file again shows; staging the resolution does not count as that.
	if got, err := OvrRestored(p, rows[0]); err != nil || got {
		t.Errorf("nothing was put back: %v %v", got, err)
	}
	later := time.Now().Add(-time.Hour)
	must(t, os.Chtimes(filepath.Join(r, ovrName), later, later))
	git(t, w, r, "checkout", "--", ovrName)
	if got, err := OvrRestored(p, rows[0]); err != nil || !got {
		t.Errorf("the file was put back: %v %v", got, err)
	}
	if got, err := OvrUnstamped(p, rows[1].Ours, rows[1].Ours, rows[1].Resolved); err != nil || !got {
		t.Errorf("the stamp is out again: %v %v", got, err)
	}
	if got, err := OvrUnstamped(p, rows[1].Resolved, rows[1].Ours, rows[1].Resolved); err != nil || got {
		t.Errorf("the stamp is in: %v %v", got, err)
	}
	if got, err := OvrUnstamped(p, rows[0].Ours, rows[0].Ours, rows[0].Resolved); err != nil || got {
		t.Errorf("a merge that moved no stamp, taken for a stamp that is out again: %v %v", got, err)
	}
	if got, err := OvrRestored(p, OvrRow{Path: "second", Head: rows[1].Head, Index: "-"}); err != nil || got {
		t.Errorf("a row with no index entry was put back: %v %v", got, err)
	}
	if ovrBaseSHA([]byte("x\nbase_sha:  a b\nbase_sha: c\n")) != "a b" || ovrBaseSHA([]byte(" base_sha: a\n")) != "" {
		t.Error("the stamp of an override is read wrong")
	}
	put(t, p.Root(), "edited", "x")
	for _, kind := range []OvrKind{-1, 3} {
		if OvrRecord(p, kind, "edited", rows[1].Ours) == nil {
			t.Errorf("a write of kind %d of a file that is not HEAD's was recorded", kind)
		}
		if OvrRecord(p, kind, "second", rows[1].Ours) == nil {
			t.Errorf("a write of kind %d was recorded", kind)
		}
	}
	gone := strings.Repeat("a", 40)
	if _, err := OvrUnstamped(p, gone, rows[1].Ours, rows[1].Resolved); err == nil {
		t.Error("a version that is not there was compared")
	}
	if _, conflict, err := OvrMerge3(p, gone, gone, gone); err == nil || conflict {
		t.Errorf("a merge of versions that are not there: %v %v", conflict, err)
	}
	if left, _ := filepath.Glob(filepath.Join(r, ".git/ai-dlc-pull/merge.*")); len(left) != 0 {
		t.Errorf("a merge left %v", left)
	}
	// A committed change makes a row void; the other stays.
	put(t, r, ovrName, ovrText("O"))
	git(t, w, r, "commit", "-qm", "two", "--", ovrName)
	if rows, err = OvrLive(p); err != nil || len(rows) != 1 || rows[0].Path != "second" {
		t.Errorf("after a commit: %+v %v", rows, err)
	}
	// A version of the prior row that is gone makes the next row unsure.
	put(t, r, "second", ovrText("SO"))
	aside(t, object(r, rows[0].Resolved), func() { must(t, write("second", "TO", OvrStamp)) })
	if rows, err = OvrLive(p); err != nil || len(rows) != 1 || rows[0].State != OvrUnsure {
		t.Errorf("with a version gone: %+v %v", rows, err)
	}
	at := filepath.Join(r, ".git/ai-dlc-pull/override-resolutions")
	good, _ := os.ReadFile(at)
	for _, bad := range []string{"half", "a\tb\tc\td\tmerged\n", "a\tb\tc\td\tother\tf\n", "\n"} {
		must(t, os.WriteFile(at, append(good, bad...), 0o644))
		if rows, err := OvrLive(p); err == nil {
			t.Errorf("a record with %q was read: %+v", bad, rows)
		}
		if write("second", "T", OvrStamp) == nil {
			t.Errorf("a record with %q was written over", bad)
		}
	}
	for _, name := range []string{"nope", "/etc/hosts", "o v"} {
		if _, err := OvrBefore(p, name); err == nil {
			t.Errorf("OvrBefore took %s", name)
		}
	}
}

func TestOvrMergeText(t *testing.T) {
	basetest.Beside(t)
	_, p := openProj(t)
	side := func(what string) []byte { return []byte(ovrText(what)) }
	text, conflict, err := OvrMergeText(p, side("O"), side("H"), side("M"), [3]string{"mine", "", ""})
	if err != nil || conflict || string(text) != ovrText("OM") {
		t.Errorf("a clean merge: %v %v\n%s", conflict, err, text)
	}
	text, conflict, err = OvrMergeText(p, side("C"), side("H"), side("M"), [3]string{"override (yours)", "core@a", "-core@b"})
	if err != nil || !conflict || !strings.Contains(string(text), "<<<<<<< override (yours)\nanother five\n") || !strings.Contains(string(text), "the pull's five\n>>>>>>> -core@b\n") {
		t.Errorf("a conflict: %v %v\n%s", conflict, err, text)
	}
	if _, conflict, err = OvrMergeText(p, []byte("a\x00b"), []byte("a"), []byte("c"), [3]string{}); err == nil {
		t.Errorf("bytes that are no text were merged: %v", conflict)
	}
	if left, _ := filepath.Glob(filepath.Join(p.Root(), ".git/ai-dlc-pull/merge.*")); len(left) != 0 {
		t.Errorf("a merge left %v", left)
	}
}

// In a project below the top of its repository HEAD's version is the project's own file. The shell asks HEAD for the
// path from the top, finds nothing there, and writes the row as unsure.
func TestOvrRecordBelowTheTop(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.WorldToChange(t, basetest.OnlyThisTest)
	root := filepath.Join(w.Root, "sub/project")
	put(t, root, "o", ovrText("H"))
	git(t, w, w.Root, "add", "-A")
	git(t, w, w.Root, "commit", "-qm", "one")
	p, err := ProjOpen(w, root)
	must(t, err)
	before, err := OvrBefore(p, "o")
	must(t, err)
	put(t, root, "o", ovrText("S"))
	must(t, OvrRecord(p, OvrStamp, "o", before))
	rows, err := OvrLive(p)
	if err != nil || len(rows) != 1 || rows[0].State != OvrStamped || rows[0].Head != git(t, w, w.Root, "rev-parse", "HEAD:sub/project/o") {
		t.Errorf("%+v %v", rows, err)
	}
}

// The version ahead of a write may go after the opening that stored it has read it: a row that named it would be wrong.
func TestOvrRecordWithoutTheVersionAhead(t *testing.T) {
	basetest.Beside(t)
	w, p := openProjToChange(t, basetest.OnlyThisTest)
	r := p.Root()
	put(t, r, ovrName, ovrText("H"))
	git(t, w, r, "add", "-A")
	git(t, w, r, "commit", "-qm", "one")
	put(t, r, ovrName, ovrText("O"))
	before, err := OvrBefore(p, ovrName)
	must(t, err)
	_, err = ovrBlob(p, before)
	must(t, err)
	put(t, r, ovrName, ovrText("OM"))
	aside(t, object(r, before), func() {
		if err := OvrRecord(p, OvrMerge, ovrName, before); err == nil || !strings.Contains(err.Error(), "gone") {
			t.Errorf("recorded without its version: %v", err)
		}
	})
	if rows, err := OvrLive(p); err != nil || rows != nil {
		t.Errorf("a row was written: %+v %v", rows, err)
	}
	must(t, OvrRecord(p, OvrMerge, ovrName, before))
}
