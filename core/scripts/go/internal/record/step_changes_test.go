package record

import (
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const stepTestTime = "2026-01-02T03:04:05Z"

// stepRow is a row as the record holds it, at the test clock's time.
func (f *snapshotUpdateFx) stepRow(sprint, from, to string) string {
	at := f.w.Now().UTC().Format("2006-01-02T15:04:05Z")
	return fmt.Sprintf(`{"time":"%s","sprint":"%s","from":"%s","to":"%s"}`+"\n", at, sprint, from, to)
}

func TestSnapshotUpdateRecordsStepChanges(t *testing.T) {
	f := snapshotUpdateWorld(t)
	rec := StepChangesPath(f.w)
	want := ""
	step := func(what string, row string, args ...string) {
		t.Helper()
		_, _, errOut := f.run(0, args...)
		if want += row; f.get(rec) != want || errOut != "" {
			t.Fatalf("%s: the record holds %q, want %q; stderr %q", what, f.get(rec), want, errOut)
		}
	}
	set := func(key, value, section string) []string { return []string{"--set", key, value, section} }
	step("a first snapshot", f.stepRow("7", StepChangeNone, "discovery.md"), "--init", "discovery.md", "7")
	step("another step", f.stepRow("7", "discovery.md", "requirements.md"), set(snapshotPosKey, "requirements.md", SnapshotSectionPosition)...)
	step("the same step again", "", set(snapshotPosKey, "requirements.md", SnapshotSectionPosition)...)
	step("no step in the call", "", "--activity", "2026-01-02T03:04Z did it")
	step("a gate that restates the step", "", "--gate-passed", "planning", "n1", stepTestTime, "requirements.md")
	step("a gate of another step", f.stepRow("7", "requirements.md", "architecture.md"), "--gate-passed", "planning", "n2", stepTestTime, "architecture.md")
	step("another sprint at the same step", f.stepRow("8", "architecture.md", "architecture.md"), set(snapshotSprintKey, "8", SnapshotSectionSprint)...)
	step("two steps in one call: the one that was written", f.stepRow("8", "architecture.md", "retro.md"),
		append(set(snapshotPosKey, "implementation.md", SnapshotSectionPosition), set(snapshotPosKey, "retro.md", SnapshotSectionPosition)...)...)
	rows, skipped := StepChangesParse([]byte(f.get(rec)))
	if len(rows) != 5 || skipped != 0 || rows[4].From != "architecture.md" || rows[4].To != "retro.md" || rows[4].Sprint != "8" {
		t.Errorf("read back: %+v, %d skipped", rows, skipped)
	}

	// A write that a rule refuses is no step change.
	f.stamps = snapshotStubSays(1, "a bad stamp")
	f.refused(1, SnapshotRefusedStamp, "a bad stamp", set(snapshotPosKey, "discovery.md", SnapshotSectionPosition)...)
	f.stamps = nil
	// Nor is one whose file could not be written.
	real := f.w.FS
	f.w.FS = snapshotFailFS{real, func(p string) bool { return p == f.snap }}
	f.refused(2, "", "cannot write "+f.snap, set(snapshotPosKey, "discovery.md", SnapshotSectionPosition)...)
	if f.get(rec) != want {
		t.Errorf("a refused write left %q", f.get(rec))
	}
	// A record that cannot be added to, or read: the step stands, and the call says what is missing.
	for i, fs := range []base.FS{snapshotFailFS{real, func(p string) bool { return p == rec }}, stepUnreadableFS{real, rec}} {
		f.w.FS = fs
		to := fmt.Sprintf("s%d.md", i)
		res, _, errOut := f.run(0, set(snapshotPosKey, to, SnapshotSectionPosition)...)
		if !strings.Contains(errOut, "the step change is NOT RECORDED in "+rec) || strings.Count(errOut, "\n") != 1 ||
			res.Values[SnapshotUnrecordedKey]+"\n" != errOut ||
			!strings.Contains(f.get(f.snap), "- current_step_file: "+to+"\n") || f.get(rec) != want {
			t.Errorf("stderr %q; the record holds %q", errOut, f.get(rec))
		}
	}
	f.w.FS = real
	// A last line without its end: the row starts on a line of its own.
	f.put(rec, "cut")
	want = "cut\n"
	step("after a cut line", f.stepRow("8", "s1.md", "discovery.md"), set(snapshotPosKey, "discovery.md", SnapshotSectionPosition)...)
	// The rotation empties the snapshot, so the step before is not known.
	f.put(f.snap, "")
	step("a first snapshot after a rotation", f.stepRow("9", StepChangeNone, "discovery.md"), "--init", "discovery.md", "9")

	// A writer that takes no lock moves the step while the call works: the row starts from the step that was replaced.
	moved := false
	f.stamps = func(base.World, []string) base.Result {
		if !moved {
			moved = true
			f.put(f.snap, strings.Replace(f.get(f.snap), "current_step_file: discovery.md", "current_step_file: foreign.md", 1))
		}
		return base.Result{}
	}
	step("a step moved under the call", f.stepRow("9", "foreign.md", "retro.md"), set(snapshotPosKey, "retro.md", SnapshotSectionPosition)...)
	f.stamps = nil

	// The record is beside the snapshot that was named.
	other := filepath.Join(f.w.Root, "other")
	f.put(filepath.Join(other, "s.md"), snapshotTestDoc)
	if res := SnapshotUpdate(f.w, append([]string{"--snapshot", filepath.Join(other, "s.md")}, set(snapshotPosKey, "retro.md", SnapshotSectionPosition)...)); res.Exit != 0 {
		t.Fatalf("a named snapshot: %+v %s", res, f.c.Stderr())
	}
	if got := f.get(filepath.Join(other, StepChangesName)); got != f.stepRow("7", "sprint.md", "retro.md") || f.get(rec) != want {
		t.Errorf("beside the named snapshot %q, the project's own %q", got, f.get(rec))
	}
}

type stepUnreadableFS struct {
	base.FS
	path string
}

func (s stepUnreadableFS) ReadFile(p string) ([]byte, error) {
	if p == s.path {
		return nil, fmt.Errorf("injected read failure")
	}
	return s.FS.ReadFile(p)
}

func TestStepChangesParse(t *testing.T) {
	good := StepChange{stepTestTime, "7", StepChangeNone, `a"b\é.md`}
	line := string(stepChangeLine(good))
	if line != `{"time":"2026-01-02T03:04:05Z","sprint":"7","from":"none","to":"a\"b\\\u00e9.md"}`+"\n" {
		t.Errorf("the line is %s", line)
	}
	rows, skipped := StepChangesParse([]byte(line + "\n \n" + `{"time":"x","sprint":"7","from":"a"}` + "\ncut\n[]\n" + strings.TrimSpace(line) + " {}\n" + strings.TrimSpace(line)))
	if !reflect.DeepEqual(rows, []StepChange{good, good}) || skipped != 4 {
		t.Errorf("%+v, %d skipped", rows, skipped)
	}
	if rows, skipped = StepChangesParse(nil); len(rows) != 0 || skipped != 0 {
		t.Errorf("no bytes: %+v, %d", rows, skipped)
	}
	// A snapshot that names two steps, or is no text, gives none.
	doc := func(position string) []byte {
		return []byte("## Pipeline Position\n" + position + "\n## Sprint Context\n- sprint_id: 7\n")
	}
	one := doc("- current_step_file: a.md\n")
	for what, text := range map[string][]byte{"two steps": doc("- current_step_file: a.md\n- current_step_file: b.md\n"), "no step": doc(""), "a NUL": doc("- current_step_file: a.md\n\x00\n"), "no UTF-8": doc("- current_step_file: a.md\n\xff\n")} {
		if c, changed := stepChangeOf(one, text, basetest.Start); !changed || c.From != "a.md" || c.To != StepChangeNone || c.Sprint != "7" {
			t.Errorf("%s: %+v %v", what, c, changed)
		}
	}
	for what, line := range map[string]string{"a line end of two bytes": "- current_step_file: a.md\r\n", "a tab at the end": "- current_step_file: a.md\t\n"} {
		if c, changed := stepChangeOf(one, doc(line), basetest.Start); changed {
			t.Errorf("%s: the same step, and a row %+v", what, c)
		}
	}
	if c, changed := stepChangeOf(one, doc("- current_step_file: b\u00a0c.md\n"), basetest.Start); !changed || c.To == "a.md" {
		t.Errorf("a no-break space in the name: %+v %v", c, changed)
	}
	if c, changed := stepChangeOf(nil, nil, basetest.Start); changed || c.Sprint != StepChangeNone {
		t.Errorf("nothing: %+v %v", c, changed)
	}
}

// Two things one write did not do, a step change with no row and a conservation check that could not judge, are both in
// the value, with the check's own reason; a write that did all it should has none.
func TestSnapshotUpdateSaysAllItDidNotDo(t *testing.T) {
	f := snapshotUpdateWorld(t)
	f.put(f.snap, snapshotTestDoc)
	rec, real := StepChangesPath(f.w), f.w.FS
	asked := 0
	answer := func(run func(base.World, []string) base.Result) {
		f.conservation = func(w base.World, args []string) base.Result { asked++; return run(w, args) }
	}
	step := func(to string) []string { return []string{"--set", snapshotPosKey, to, SnapshotSectionPosition} }
	answer(snapshotStubSays(0, "ok"))
	res, _, errOut := f.run(0, step("requirements.md")...)
	if _, there := res.Values[SnapshotUnrecordedKey]; there || errOut != "" || asked != 1 {
		t.Fatalf("all done: %q, stderr %q, the check asked %d times", res.Values, errOut, asked)
	}
	answer(snapshotStubSays(2, "git is not here"))
	f.w.FS = snapshotFailFS{real, func(p string) bool { return p == rec }}
	res, _, errOut = f.run(0, step("architecture.md")...)
	lines := strings.Split(res.Values[SnapshotUnrecordedKey], "\n")
	if len(lines) != 3 || !strings.Contains(lines[0], "the step change is NOT RECORDED in "+rec) || lines[1] != "git is not here" ||
		!strings.Contains(lines[2], "NOT JUDGED by the conservation check (exit 2)") || res.Values[SnapshotUnrecordedKey]+"\n" != errOut || asked != 2 {
		t.Errorf("both: %q, stderr %q, the check asked %d times", lines, errOut, asked)
	}
}
