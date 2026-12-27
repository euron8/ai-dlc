package hooks

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const tRecUpdater = `{"type":"user","message":{"role":"user","content":"<command-message>ai-dlc-update</command-message>\n<command-name>/ai-dlc-update</command-name>"}}`

type tRec struct {
	t *testing.T
	w base.World
	c *basetest.Control
}

func tRecNew(t *testing.T, opts ...basetest.Option) *tRec {
	t.Helper()
	w, c := basetest.World(t, opts...)
	return &tRec{t, w, c}
}

func (x *tRec) put(path, text string) {
	x.t.Helper()
	if !filepath.IsAbs(path) {
		path = filepath.Join(x.w.Root, path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		x.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		x.t.Fatal(err)
	}
}

func (x *tRec) state(name, text string) { x.t.Helper(); x.put(lifeStatePath(x.w, name), text) }

func (x *tRec) has(name string) bool {
	_, err := os.Lstat(lifeStatePath(x.w, name))
	return err == nil
}

func (x *tRec) snapshot(position string) {
	x.t.Helper()
	x.put(record.SnapshotPath(x.w), "# Snapshot\n\n## Pipeline Position\n"+position+"\n## Recent Activity\n- a\n")
}

func (x *tRec) step(name, text string) string {
	x.t.Helper()
	path := lifeRecoverInLayout(x.w, "core/skills/ai-dlc/steps/"+name)
	x.put(path, text)
	return path
}

func (x *tRec) payload() Payload {
	return Payload{Event: evStart, Source: "compact", SessionID: "s-1", ContextLeft: FrameContextCap}
}

func (x *tRec) marker() lifeMarker {
	x.t.Helper()
	b, err := os.ReadFile(lifeMarkerPath(x.w))
	if err != nil {
		x.t.Fatal(err)
	}
	return lifeMarkerParse(b)
}

func tRecWant(t *testing.T, name, text string, want ...string) {
	t.Helper()
	for _, s := range want {
		if !strings.Contains(text, s) {
			t.Errorf("%s: %q is not in:\n%s", name, s, text)
		}
	}
}

func tRecNot(t *testing.T, name, text string, not ...string) {
	t.Helper()
	for _, s := range not {
		if strings.Contains(text, s) {
			t.Errorf("%s: %q is in:\n%s", name, s, text)
		}
	}
}

// The rule itself gives the ranges of a step file that has the section.
func TestLifeRecoverRangesReal(t *testing.T) {
	x := tRecNew(t)
	path := x.step("a.md", "# A\n\n## Resume\n| `4b` | x |\n| `5` | x |\n\n## Work\n\n### 4a. one\na\n\n### 4b. two\nb\n\n### 5. three\nc\n")
	x.snapshot("- current_step_file: a.md\n- sub_step: a.md#4b\n")
	a := lifeRecoverRow(x.w, x.payload())
	if m := x.marker(); m.StepFile != path || m.StepRanges != "1-6 12-14" || a.Message != "" {
		t.Errorf("marker %+v, message %q", m, a.Message)
	}
}

// A handoff that may be pending and cannot be read whole is told; the step is the snapshot's.
func TestLifeRecoverHandoffUnread(t *testing.T) {
	x := tRecNew(t)
	path := x.step("a.md", "x\n")
	x.step("handoff.md", "x\n")
	x.snapshot("- current_step_file: a.md\n")
	x.put(record.HandoffPauseFlagPath(x.w), "")
	x.w.FS = lifeFaultFS{FS: x.w.FS, at: record.HandoffEntryMarkerPath(x.w), stat: true}
	a := lifeRecoverRow(x.w, x.payload())
	tRecWant(t, "message", a.Message, "whether a handoff is pending could not be read whole")
	if m := x.marker(); m.StepFile != path || m.StepResolved != "1" {
		t.Errorf("marker %+v", m)
	}
}

// A snapshot with a byte that is no text still names its step, and the gate is armed on it.
func TestLifeRecoverSnapshotNotText(t *testing.T) {
	for _, position := range []string{"- current_step_file: a.md\n- x: \xa0\n", "- current_step_file: a.md\n- x: \x00\n",
		"- current_step_file: \xa0a.md\n", "- current_step_file: a.md\xa0\n"} {
		x := tRecNew(t)
		path := x.step("a.md", "x\n")
		x.snapshot(position)
		a := lifeRecoverRow(x.w, x.payload())
		m := x.marker()
		// A name that the bad byte is part of is no name: the block says so and never names another file.
		named := !strings.Contains(position, "\xa0a.md") && !strings.Contains(position, "a.md\xa0")
		if (m.StepResolved == "1" && m.StepFile == path) != named || !utf8.ValidString(a.Context) {
			t.Errorf("%q: marker %+v", position, m)
		}
	}
}

func tRecRanges(t *testing.T, f func(string, []byte) (string, error)) {
	old := lifeRecoverRanges
	lifeRecoverRanges = f
	basetest.Alone(t)
	t.Cleanup(func() { lifeRecoverRanges = old })
}

func tRecBoth(t *testing.T, f func(t *testing.T, x *tRec)) {
	t.Run("distribution", func(t *testing.T) { f(t, tRecNew(t)) })
	t.Run("installed", func(t *testing.T) { f(t, tRecNew(t, basetest.Installed())) })
}

// After the lead's compaction the block names the snapshot and the step, the marker says the same, and what an
// earlier recovery and the sensor left is gone.
func TestLifeRecoverLead(t *testing.T) {
	tRecBoth(t, func(t *testing.T, x *tRec) {
		path := x.step("implementation.md", "x\n")
		x.snapshot("- current_step_file: implementation.md\n")
		stale := []string{lifeSatisfiedName, lifeSatisfiedName + ".12", lifeOwedName, lifeOwedName + ".3", lifeProgressName, lifeProgressName + ".4",
			lifeCreditPrefix + ".snapshot.1.2", lifeSliceName, lifeSliceIDName, filepath.Base(record.StatefileSensorPath(x.w))}
		for _, n := range stale {
			x.state(n, "old")
		}
		x.state("spawn-ledger.jsonl", "kept")
		a := lifeRecoverRow(x.w, x.payload())
		if a.Message != "" || a.Deny != "" {
			t.Errorf("message %q, deny %q", a.Message, a.Deny)
		}
		nonce, err := record.ProvenanceNonce(x.w)
		if err != nil || !strings.HasPrefix(a.Context, record.ProvenanceMarker("ai-dlc-recover", evStart, nonce)+"\n# AI/DLC POST-COMPACT RECOVERY") {
			t.Errorf("the block opens %.200q (%v)", a.Context, err)
		}
		snap := record.OutputName + "/" + record.SnapshotName
		tRecWant(t, "block", a.Context, "`Read "+snap+"` in full", "`Read "+path+"` in full", "The recover gate refuses any other call")
		want := lifeMarker{FiredAt: "2030-01-02T03:04:05Z", InjectedBytes: fmt.Sprint(lifeRecoverLen(a.Context)), ContextLimit: "10000", Degraded: "no",
			SnapshotPath: snap, StepFile: path, StepResolved: "1", SessionID: "s-1"}
		if got := x.marker(); got != want {
			t.Errorf("marker %+v, want %+v", got, want)
		}
		for _, n := range stale {
			if x.has(n) {
				t.Errorf("%s is still there", n)
			}
		}
		if !x.has("spawn-ledger.jsonl") {
			t.Error("a file that is no recovery's was removed")
		}
	})
}

// A teammate, an update session, another kind of start and a project with no snapshot get nothing and write
// nothing; the sensor's state stays.
func TestLifeRecoverStandsDown(t *testing.T) {
	for name, set := range map[string]func(x *tRec, p *Payload){
		"teammate": func(x *tRec, p *Payload) { p.AgentID = "a-1" },
		"updater": func(x *tRec, p *Payload) {
			p.TranscriptPath = x.w.Root + "/t.jsonl"
			x.put("t.jsonl", tRecUpdater+"\n")
		},
		"startup": func(x *tRec, p *Payload) { p.Source = "startup" },
		"resume":  func(x *tRec, p *Payload) { p.Source = "resume" },
		"clear":   func(x *tRec, p *Payload) { p.Source = "clear" },
		"none":    func(x *tRec, p *Payload) { p.Source = "" },
		"no snapshot": func(x *tRec, p *Payload) {
			os.Remove(record.SnapshotPath(x.w))
		},
		"snapshot is a directory": func(x *tRec, p *Payload) {
			os.Remove(record.SnapshotPath(x.w))
			os.Mkdir(record.SnapshotPath(x.w), 0o755)
		},
	} {
		x := tRecNew(t)
		x.snapshot("- current_step_file: a.md\n")
		sensor := filepath.Base(record.StatefileSensorPath(x.w))
		x.state(sensor, "{}")
		p := x.payload()
		set(x, &p)
		if a := lifeRecoverRow(x.w, p); a.Context != "" || a.Message != "" {
			t.Errorf("%s: %+v", name, a)
		}
		if x.has(".recover-fired") || !x.has(sensor) || x.has(filepath.Base(record.ProvenancePath(x.w))) {
			t.Errorf("%s: something was written or removed", name)
		}
	}
	// A transcript that names no updater, or cannot be read, leaves the recovery to the lead.
	for _, path := range []string{"", "missing.jsonl", "lead.jsonl"} {
		x := tRecNew(t)
		x.snapshot("- current_step_file: a.md\n")
		x.put("lead.jsonl", strings.ReplaceAll(tRecUpdater, "ai-dlc-update", "ai-dlc")+"\n")
		p := x.payload()
		if path != "" {
			p.TranscriptPath = x.w.Root + "/" + path
		}
		if a := lifeRecoverRow(x.w, p); a.Context == "" {
			t.Errorf("transcript %q: no block", path)
		}
	}
}

// The step file comes from the position; nothing is guessed.
func TestLifeRecoverStep(t *testing.T) {
	const both = "names 2 DIFFERENT step files -- "
	for _, c := range []struct {
		name, position string
		file           string // the resolved file's name; "" for none
		say            string
	}{
		{"plain", "- current_step_file: a.md\n", "a.md", ""},
		{"bold and quoted", "- **Current step file:** `a.md`\n", "a.md", ""},
		{"with a remark", "- current_step_file: a.md \u2014 since noon\n", "a.md", ""},
		{"tab before the value", "- current_step_file:\ta.md\t\n", "a.md", ""},
		{"line end of another system", "- current_step_file: a.md\r\n", "a.md", ""},
		{"two that agree", "- current_step_file: a.md\n- current_step: x/a.md\n", "a.md", ""},
		{"two that differ", "- current_step_file: a.md\n- current_step_file: b.md\n", "", both + "a.md b.md --"},
		{"a phase beside a step file", "- current_phase: planning\n- current_step_file: a.md\n", "", both + "planning a.md --"},
		{"a superseded one", "- current_step_file (prior): b.md\n- current_step_file: a.md\n", "a.md", ""},
		{"an unrelated bullet", "- last_gate_passed: b.md\n- current_step_file: a.md\n- sprint: 7\n", "a.md", ""},
		{"five", "- current_step: 1.md\n- current_step: 2.md\n- current_step: 3.md\n- current_step: 4.md\n- current_step: " + strings.Repeat("z", 60) + ".md\n", "", "names 5 DIFFERENT step files -- 1.md 2.md 3.md and 2 more --"},
		{"none", "- sprint: 7\n", "", "names no current step file that could be read"},
		{"not there", "- current_step_file: gone.md\n", "", "names no current step file that could be read"},
		{"no UTF-8", "- current_step_file: a\xff.md\n", "", "names no current step file that could be read"},
		{"a NUL", "- current_step_file: a\x00.md\n", "", "names no current step file that could be read"},
		{"a backtick inside", "- current_step_file: x`a.md\n", "", "names no current step file that could be read"},
		{"a non-ASCII letter", "- current_step_file: \u00e4.md\n", "", "names no current step file that could be read"},
		{"too long", "- current_step_file: " + strings.Repeat("d/", 200) + "a.md\n", "", "names no current step file that could be read"},
	} {
		x := tRecNew(t, basetest.Installed())
		dir := filepath.Dir(x.step("a.md", "x\n"))
		x.step("b.md", "x\n")
		x.put("x/a.md", "x\n")
		x.snapshot(c.position)
		a := lifeRecoverRow(x.w, x.payload())
		m := x.marker()
		if c.file == "" {
			if m.StepResolved != "0" {
				t.Errorf("%s: resolved to %q", c.name, m.StepFile)
			}
			tRecWant(t, c.name, a.Context, c.say, "The recover gate CANNOT ARM", "`Read <that path>`")
			continue
		}
		if m.StepResolved != "1" || m.StepFile != dir+"/"+c.file {
			t.Errorf("%s: marker %+v", c.name, m)
		}
		tRecWant(t, c.name, a.Context, "`Read "+m.StepFile+"`")
		tRecNot(t, c.name, a.Context, "CANNOT ARM", "DIFFERENT")
	}

	// A name outside the position section is read as a bullet's is; a non-ASCII space hides no second name.
	x := tRecNew(t)
	path := x.step("a.md", "x\n")
	x.put(record.SnapshotPath(x.w), "- **`current_step_file`:** `a.md`\n")
	lifeRecoverRow(x.w, x.payload())
	if m := x.marker(); m.StepFile != path || m.StepResolved != "1" {
		t.Errorf("outside the section: %+v", m)
	}
	x.snapshot("- current_step_file: a.md\n\u00a0- current_step_file: b.md\n")
	a := lifeRecoverRow(x.w, x.payload())
	if m := x.marker(); m.StepResolved != "0" {
		t.Errorf("a second bullet behind a wide space: %+v", m)
	}
	tRecWant(t, "wide space", a.Context, "more than one step file", "a snapshot defect, not an absent field")

	// A file whose name cannot stand in the block is not mandated, although it is there.
	for name, ok := range map[string]bool{"\u00e4.md": true, "x`y.md": false, "x\x7fy.md": false, strings.Repeat("d/", 150) + "a.md": false} {
		path := name
		if strings.Contains(name, "/") {
			x.put(name, "x\n")
		} else {
			path = x.step(name, "x\n")
		}
		x.snapshot("- current_step_file: " + name + "\n")
		lifeRecoverRow(x.w, x.payload())
		if m := x.marker(); (m.StepResolved == "1") != ok || (m.StepFile == path) != ok {
			t.Errorf("%q: %+v", name, m)
		}
	}

	// A path that carries a directory is taken as it is, an absolute one too; a directory is no step file.
	for given, ok := range map[string]bool{"x/s.md": true, x.w.Root + "/x/s.md": true, "x": false, "x/": false} {
		x.put("x/s.md", "x\n")
		x.snapshot("- current_step_file: " + given + "\n")
		lifeRecoverRow(x.w, x.payload())
		if m := x.marker(); (m.StepResolved == "1") != ok || ok && m.StepFile != given {
			t.Errorf("%q: %+v", given, m)
		}
	}
}

// A name asked for in other letters opens the same file on some disks: it is mandated as it was asked for, and
// ranges, which are taken only when the names are equal, are not.
func TestLifeRecoverStepOtherSpelling(t *testing.T) {
	x := tRecNew(t)
	path := x.step("a.md", "x\n")
	if _, err := os.Stat(filepath.Join(x.w.Root, filepath.Dir(path), "A.md")); err != nil {
		t.Skip("this disk opens a name by its stored spelling alone")
	}
	tRecRanges(t, func(string, []byte) (string, error) { return "1-2 4-5", nil })
	x.snapshot("- current_step_file: A.md\n- sub_step: a.md#1\n")
	lifeRecoverRow(x.w, x.payload())
	if m := x.marker(); m.StepFile != filepath.Dir(path)+"/A.md" || m.StepRanges != "" {
		t.Errorf("marker %+v", m)
	}
}

func TestLifeRecoverSnapshotUnreadable(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads everything")
	}
	x := tRecNew(t)
	x.snapshot("- current_step_file: a.md\n")
	os.Chmod(record.SnapshotPath(x.w), 0)
	a := lifeRecoverRow(x.w, x.payload())
	tRecWant(t, "block", a.Context, "could not read that file", "CANNOT ARM", "RECOVERY-SKIP")
	tRecWant(t, "message", a.Message, "the snapshot could not be read")
	if m := x.marker(); m.StepResolved != "0" {
		t.Errorf("marker %+v", m)
	}
	// With a handoff pending the step is known and the gate still does not arm.
	x.step("handoff.md", "x\n")
	x.put(record.HandoffPauseFlagPath(x.w), "")
	x.put(record.HandoffEntryMarkerPath(x.w), "")
	a = lifeRecoverRow(x.w, x.payload())
	tRecWant(t, "handoff", a.Context, "NOT armed: the snapshot could not be read")
	if m := x.marker(); m.StepResolved != "0" {
		t.Errorf("marker %+v", m)
	}
}

// With a handoff pending the second Read is the handoff's file, whatever the snapshot names.
func TestLifeRecoverHandoff(t *testing.T) {
	for _, position := range []string{"- current_step_file: a.md\n", "- current_step: a.md\n- current_step: b.md\n", "- sprint: 1\n"} {
		x := tRecNew(t, basetest.Installed())
		step, handoff := x.step("a.md", "x\n"), x.step("handoff.md", "x\n")
		x.snapshot(position)
		x.put(record.HandoffPauseFlagPath(x.w), "")
		lifeRecoverRow(x.w, x.payload())
		if m := x.marker(); m.StepFile == handoff {
			t.Errorf("a pause alone is no handoff: %+v", m)
		}
		x.put(record.HandoffEntryMarkerPath(x.w), "")
		a := lifeRecoverRow(x.w, x.payload())
		if m := x.marker(); m.StepFile != handoff || m.StepResolved != "1" {
			t.Errorf("%q: %+v", position, m)
		}
		tRecWant(t, "handoff", a.Context, "`Read "+handoff+"`")
		os.Remove(filepath.Join(x.w.Root, handoff))
		lifeRecoverRow(x.w, x.payload())
		if m := x.marker(); m.StepFile == handoff || strings.HasPrefix(position, "- current_step_file") && m.StepFile != step {
			t.Errorf("a handoff file that is not there was mandated: %+v", m)
		}
	}
}

type tRecFS struct {
	base.FS
	after func(path string)
	fail  func(path string) bool
}

func (f tRecFS) ReadFile(p string) ([]byte, error) {
	b, err := f.FS.ReadFile(p)
	if f.after != nil {
		f.after(p)
	}
	return b, err
}

func (f tRecFS) WriteFile(p string, b []byte, m uint32) error {
	if f.fail != nil && f.fail(p) {
		return errors.New("no room")
	}
	return f.FS.WriteFile(p, b, m)
}

func TestLifeRecoverRanges(t *testing.T) {
	good := func(sub string, _ []byte) (string, error) { return "1-20 40-60\n", nil }
	for _, c := range []struct {
		name, sub string
		seam      func(string, []byte) (string, error)
		ranges    bool
	}{
		{"one sub-step", "- sub_step: a.md#4b\n", good, true},
		{"trailing blanks", "- sub_step: a.md#4b \t\n", good, true},
		{"another file's", "- sub_step: b.md#4b\n", good, false},
		{"two", "- sub_step: a.md#4b\n- sub_step: a.md#5\n", good, false},
		{"none", "", good, false},
		{"no file in it", "- sub_step: 4b\n", good, false},
		{"text after it", "- sub_step: a.md#4b now\n", good, false},
		{"a wide space", "- sub_step: a.md#4b\u00a0\n", good, false},
		{"a non-ASCII letter", "- sub_step: a.md#\u00e4\n", good, false},
		{"no UTF-8", "- sub_step: a.md#4\xff\n", good, false},
		{"a NUL", "- sub_step: a.md#4\x00\n", good, false},
		{"a NUL elsewhere", "- sub_step: a.md#4b\n\n## Open Items\nx\x00\n", good, false},
		{"a bad byte elsewhere", "- sub_step: a.md#4b\n\n## Open Items\nx\xa0\n", good, false},
		{"the rule itself, a file with no such section", "- sub_step: a.md#4b\n", lifeRecoverRanges, false},
		{"an error beside an answer", "- sub_step: a.md#4b\n", func(string, []byte) (string, error) { return "1-20 40-60", errors.New("x") }, false},
		{"ranges that do not follow", "- sub_step: a.md#4b\n", func(string, []byte) (string, error) { return "1-20 20-60", nil }, false},
		{"no section", "- sub_step: a.md#4b\n", func(string, []byte) (string, error) { return "", nil }, false},
	} {
		x := tRecNew(t)
		x.step("b.md", "x\n")
		path := x.step("a.md", "body\n")
		x.snapshot("- current_step_file: a.md\n" + c.sub)
		var gotSub, gotBody string
		tRecRanges(t, func(sub string, b []byte) (string, error) { gotSub, gotBody = sub, string(b); return c.seam(sub, b) })
		a := lifeRecoverRow(x.w, x.payload())
		m := x.marker()
		if !c.ranges {
			if m.StepRanges != "" || m.StepRangesID != "" || m.StepResolved != "1" {
				t.Errorf("%s: %+v", c.name, m)
			}
			tRecWant(t, c.name, a.Context, "`Read "+path+"` in full")
			continue
		}
		id, _ := lifeFileID(x.w, filepath.Join(x.w.Root, path))
		if m.StepRanges != "1-20 40-60" || m.StepRangesID != id || gotSub != "a.md#4b" || gotBody != "body\n" {
			t.Errorf("%s: %+v, asked %q of %q", c.name, m, gotSub, gotBody)
		}
		tRecWant(t, c.name, a.Context, "`Read "+path+" offset=1 limit=20`, then lines 40-60 (section `4b`)", "only those two ranges of the step file are owed")

		// A file that changes while it is read has ranges of neither text, also when its size stays.
		plain := x.w.FS
		for _, text := range []string{"another body\n", "BODY\n"} {
			x.put(path, "body\n")
			x.w.FS = tRecFS{FS: plain, after: func(p string) {
				if strings.HasSuffix(p, "/a.md") {
					x.put(path, text)
					os.Chtimes(filepath.Join(x.w.Root, path), time.Unix(1, 0), time.Unix(1, 0))
				}
			}}
			lifeRecoverRow(x.w, x.payload())
			if m := x.marker(); m.StepRanges != "" || m.StepResolved != "1" {
				t.Errorf("%s, changed to %q: %+v", c.name, text, m)
			}
		}
	}
	for text, want := range map[string]bool{"1-2 3-3": true, "1-2 3-9": true, "2-3 5-6": false, "1-5 5-6": false, "1-5 9-8": false, "1-5": false,
		"1-5 7-8 9-10": false, "1-5  7-8": false, "1-5\t7-8": false, "1-5 7-8\nx": false, "1-0 7-8": false, "": false} {
		if got := lifeRecoverRangesOK(text); got != want {
			t.Errorf("ranges %q: %v", text, got)
		}
	}
}

// A marker that cannot be written: the block does not say that the gate is armed, and an earlier recovery's
// marker does not stay.
func TestLifeRecoverNoMarker(t *testing.T) {
	x := tRecNew(t)
	path := x.step("a.md", "x\n")
	x.snapshot("- current_step_file: a.md\n")
	x.state(".recover-fired", "step_file=other.md\n")
	x.w.FS = tRecFS{FS: x.w.FS, fail: func(p string) bool { return p == lifeMarkerPath(x.w) }}
	a := lifeRecoverRow(x.w, x.payload())
	tRecWant(t, "block", a.Context, "`Read "+path+"` in full", "NOT armed: its marker could not be written")
	tRecNot(t, "block", a.Context, "The recover gate refuses")
	tRecWant(t, "message", a.Message, "the recover gate is not armed: no room")
	if x.has(".recover-fired") {
		t.Error("the earlier marker is still there")
	}
}

func tRecEntry(head, id, status, source, more string) string {
	return head + " x\n**Status:** " + status + "\n**Decision/Question:** source: " + source + "\n**Veto window:** open \u2014 " + id + "\n" + more + "\n"
}

// Every entry that waits is in the block, by name or in a count; a file that cannot be read is said.
func TestLifeRecoverTimedDecisions(t *testing.T) {
	const decided, rec = "DECIDED_AUTONOMOUSLY", "recommendation"
	const later, past = "**Proceeds at:** 2031-01-01T00:00Z", "**Proceeds at:** 2030-01-01T00:00Z"
	for _, c := range []struct {
		name, text, line string // line "" for not listed
	}{
		{"open", tRecEntry("##", "DP-1-1", decided, rec, later), "- DP-1-1 proceeds at 2031-01-01T00:00Z\n"},
		{"due", tRecEntry("##", "DP-1-1", decided, rec, past), "- DP-1-1 proceeds at 2030-01-01T00:00Z -- DUE NOW\n"},
		{"a deeper heading", "## top\n\n" + tRecEntry("###", "DP-1-1", decided, rec, later), "- DP-1-1 proceeds at"},
		{"no time", tRecEntry("##", "DP-1-1", decided, rec, ""), "- DP-1-1 gives no time to proceed at\n"},
		{"an empty time", tRecEntry("##", "DP-1-1", decided, rec, "**Proceeds at:**"), "- DP-1-1 gives no time to proceed at\n"},
		{"a time that is none", tRecEntry("##", "DP-1-1", decided, rec, "**Proceeds at:** soon\u00a0\xff"), "- DP-1-1 proceeds at soon\u00a0?\n"},
		{"proceeded", tRecEntry("##", "DP-1-1", decided, rec, later+"\n**Proceeded:** yes"), ""},
		{"reversed", tRecEntry("##", "DP-1-1", decided, rec, later+"\n**Reversed:** yes"), ""},
		{"act checked", tRecEntry("##", "DP-1-1", decided, rec, later+"\n**Act check:** yes"), ""},
		{"not taken", tRecEntry("##", "DP-1-1", decided, rec, later+"\n**Not taken:**"), ""},
		{"still a question", tRecEntry("##", "DP-1-1", "PENDING", rec, later), ""},
		{"another source", tRecEntry("##", "DP-1-1", decided, "operator", later), ""},
	} {
		x := tRecNew(t)
		x.snapshot("- current_step_file: a.md\n")
		x.put(record.DecPendingPaths(x.w)[0], c.text)
		a := lifeRecoverRow(x.w, x.payload())
		if c.line == "" {
			tRecNot(t, c.name, a.Context, "timed decisions", "DP-1-1")
			continue
		}
		tRecWant(t, c.name, a.Context, "Open timed decisions (rule-11.md", c.line)
	}

	x := tRecNew(t)
	x.snapshot("- current_step_file: a.md\n")
	files := record.DecPendingPaths(x.w)
	x.put(files[0], tRecEntry("##", "DP-1-1", decided, rec, later)+tRecEntry("##", "DP-1-2", decided, rec, later))
	a := lifeRecoverRow(x.w, x.payload())
	tRecWant(t, "two", a.Context, "- DP-1-1 ", "- DP-1-2 ")
	x.put(files[1], tRecEntry("##", "DP-1-3", decided, rec, later))
	a = lifeRecoverRow(x.w, x.payload())
	tRecWant(t, "three in two files", a.Context, "3 open timed decisions: read "+lifeRecoverFromRoot(x.w, files[0])+" and "+lifeRecoverFromRoot(x.w, files[1]))
	tRecNot(t, "three in two files", a.Context, "DP-1-1")
	if os.Getuid() == 0 {
		return
	}
	os.Chmod(files[0], 0)
	a = lifeRecoverRow(x.w, x.payload())
	tRecWant(t, "unreadable", a.Context, "could NOT all be read: read "+lifeRecoverFromRoot(x.w, files[0])+" yourself", "- DP-1-3 ")
}

func tRecLine(at, name string, input map[string]any, id string) string {
	b, _ := json.Marshal(map[string]any{"type": "assistant", "timestamp": at, "message": map[string]any{"role": "assistant",
		"content": []any{map[string]any{"type": "tool_use", "id": id, "name": name, "input": input}}}})
	return string(b) + "\n"
}

func tRecBash(at, command string) string {
	return tRecLine(at, "Bash", map[string]any{"command": command}, "b")
}

func tRecStep(name, id string, more ...string) string {
	in := map[string]any{"file_path": "/p/.claude/skills/ai-dlc/steps/" + name + ".md"}
	for _, k := range more {
		in[k] = 1
	}
	return tRecLine("2030-01-02T03:00:00.000Z", "Read", in, id)
}

// A gate is resumed while it is live. One the transcript shows as left is closed, written down and told once.
func TestLifeRecoverGate(t *testing.T) {
	const nonce, at = "planning-20300102T025900Z", "2030-01-02T03:00:30.120Z"
	open := tRecStep("architecture", "r1") + tRecBash(at, "x/"+shcmdEntry+" "+record.CheckpointOpenVerb+" --nonce "+nonce)
	failed := func(id string) string {
		return `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"` + id + `","is_error":true}]}}` + "\n"
	}
	for _, c := range []struct {
		name, lines string
		left        bool
	}{
		{"still in it", open, false},
		{"another step read whole", open + tRecStep("stories", "r2"), true},
		{"in part", open + tRecStep("stories", "r2", "offset", "limit"), false},
		{"its own step again", open + tRecStep("Architecture", "r2"), false},
		{"a read that failed", open + tRecStep("stories", "r2") + failed("r2"), false},
		{"a return that failed", open + tRecStep("stories", "r2") + tRecStep("gate-validation", "r3") + failed("r3"), false},
		{"a read that failed after a return", open + tRecStep("stories", "r2") + tRecStep("gate-validation", "r3") + tRecStep("retro", "r4") + failed("r4"), false},
		{"left after a return that failed", open + tRecStep("gate-validation", "r3") + failed("r3") + tRecStep("stories", "r2"), true},
		{"a damaged line between", open + "{\"type\n" + tRecStep("stories", "r2"), true},
		{"opened at another time", strings.ReplaceAll(open, "03:00:30", "03:01:31") + tRecStep("stories", "r2"), false},
		{"a teammate's read", open + strings.Replace(tRecStep("stories", "r2"), `{`, `{"isSidechain":true,`, 1), false},
		{"a line that is not the lead's", open + strings.Replace(tRecStep("stories", "r2"), `"type":"assistant"`, `"type":"user"`, 1), false},
		{"no transcript", "", false},
	} {
		x := tRecNew(t)
		x.snapshot("- current_step_file: a.md\n")
		if err := record.CheckpointOpenGate(x.w, nonce); err != nil {
			t.Fatal(err)
		}
		p := x.payload()
		p.TranscriptPath = x.w.Root + "/t.jsonl"
		if c.lines != "" {
			x.put("t.jsonl", c.lines)
		}
		a := lifeRecoverRow(x.w, p)
		mark, _ := record.CheckpointOpenNonce(x.w)
		left, _ := record.CheckpointLeft(x.w)
		if !c.left {
			if !mark.Present || left.Present {
				t.Errorf("%s: a live gate was closed: %+v", c.name, left)
			}
			tRecWant(t, c.name, a.Context, "RESUME it, do not restart it", "--done \"$("+lifeRecoverInLayout(x.w, "core/scripts/go/"+shcmdEntry)+" record checkpoint done --nonce "+nonce+")\"")
			if (a.Message != "") != (c.lines == "") {
				t.Errorf("%s: message %q", c.name, a.Message)
			}
			continue
		}
		if mark.Present || left != (record.CheckpointLeftMark{Present: true, Nonce: nonce, LeftTo: "stories", GateStep: "architecture", Noted: true}) {
			t.Errorf("%s: open %+v left %+v", c.name, mark, left)
		}
		tRecWant(t, c.name, a.Context, "do not resume it", "Gate `"+nonce+"` was left at a whole Read of `stories.md`")
		if a = lifeRecoverRow(x.w, p); strings.Contains(a.Context, nonce) {
			t.Errorf("%s: told twice", c.name)
		}
	}

	// A gate closed when a step was entered is told by the first recovery after it, and by no later one.
	x := tRecNew(t)
	x.snapshot("- current_step_file: a.md\n")
	record.CheckpointOpenGate(x.w, nonce)
	record.CheckpointLeave(x.w, record.CheckpointLeaving{Nonce: nonce, LeftTo: "stories"})
	a := lifeRecoverRow(x.w, x.payload())
	tRecWant(t, "left earlier", a.Context, "do not resume it", "`stories.md`")
	if a = lifeRecoverRow(x.w, x.payload()); strings.Contains(a.Context, nonce) {
		t.Error("left earlier: told twice")
	}

	// A gate that was left under a name no command could take is said, until it is marked as told.
	for text, say := range map[string]bool{"a`b\xff\tstories\tx\n": true, "\tstories\tx\n": true, "a\u00a0b\tstories\n": true, "a`b\tstories\tx\tnoted\n": false} {
		x = tRecNew(t)
		x.snapshot("- current_step_file: a.md\n")
		x.put(record.CheckpointDir(x.w)+"/LEFT", text)
		a := lifeRecoverRow(x.w, x.payload())
		if got := strings.Contains(a.Context, "a gate was left and its record names no gate that can be read"); got != say || strings.Contains(a.Context, "do not resume it") {
			t.Errorf("LEFT %q: said %v", text, got)
		}
		if a = lifeRecoverRow(x.w, x.payload()); strings.Contains(a.Context, "a gate was left") != strings.HasPrefix(text, "\t") {
			t.Errorf("LEFT %q: a record that can be marked is told once, one with no name each time", text)
		}
	}

	// One that names its gate and not the step it was left for is told at each recovery: a record with no step cannot be marked.
	for _, text := range []string{nonce + "\n", nonce + "\t\tstories\tx\n"} {
		x = tRecNew(t)
		x.snapshot("- current_step_file: a.md\n")
		x.put(record.CheckpointDir(x.w)+"/LEFT", text)
		tRecWant(t, text, lifeRecoverRow(x.w, x.payload()).Context, "gate "+nonce+" was left", "do not resume it")
		if a := lifeRecoverRow(x.w, x.payload()); !strings.Contains(a.Context, "do not resume it") {
			t.Errorf("LEFT %q: not told again", text)
		}
	}

	// A marker that cannot be read, or names nothing usable, is not "no gate".
	for name, set := range map[string]func(path string){
		"a directory": func(p string) { os.MkdirAll(p, 0o755) },
		"empty":       func(p string) { x.put(p, "\n") },
		"odd":         func(p string) { x.put(p, "a`b\xff\n") },
	} {
		x = tRecNew(t)
		x.snapshot("- current_step_file: a.md\n")
		os.MkdirAll(record.CheckpointDir(x.w), 0o755)
		set(record.CheckpointDir(x.w) + "/OPEN")
		a := lifeRecoverRow(x.w, x.payload())
		tRecWant(t, name, a.Context, "Whether a gate is in flight could not be read")
	}
}

func TestLifeRecoverCommand(t *testing.T) {
	e, old := "x/"+shcmdEntry+" ", "scripts/"
	for command, want := range map[string]rune{
		e + "record checkpoint open --nonce n":                               'O',
		e + "record checkpoint close --nonce n":                              'C',
		e + "record checkpoint put --nonce n 1":                              'V',
		e + "record checkpoint done":                                         'V',
		e + "record checkpoint list":                                         'V',
		e + "record checkpoint current":                                      0,
		e + "gate arms x":                                                    'O',
		e + "gate close":                                                     'C',
		e + "gate close && ls":                                               'C',
		e + "gate close; " + e + "gate arms":                                 'O',
		e + "gate close; " + e + "record checkpoint put 1":                   'C',
		e + "gate closed":                                                    0,
		"echo " + e + "gate close":                                           0,
		"bash " + old + shcmdOldCheckpoint + " --nonce n close":              'C',
		"X=1 " + old + shcmdOldCheckpoint + " --nonce n open":                'O',
		old + shcmdOldCheckpoint + " --nonce n record 1 PASS":                'V',
		old + shcmdOldCheckpoint + " --nonce n current":                      0,
		"bash " + old + shcmdOldGateRun + " arms x":                          'O',
		old + shcmdOldGateRun + " close":                                     'C',
		old + shcmdOldGateRun + " --help arms":                               0,
		e + "gate transition 7.1 3":                                          'O',
		e + "gate transition --x 7.1 3":                                      'O',
		e + "gate transition 7.1 2":                                          0,
		e + "gate transition 7.1 close":                                      0,
		e + "gate transition 3":                                              0,
		e + "gate transition 7.1 2; " + e + "gate transition 7.1 3 --pass 2": 'O',
		old + lifeRecoverOldTransition + " 7.1 close":                        0,
		old + lifeRecoverOldTransition + " 7.1 3":                            'O',
		old + lifeRecoverOldTransition + " --x 7.1 3":                        'O',
		old + lifeRecoverOldTransition + " 7.1 2":                            0,
		"grep close " + old + shcmdOldCheckpoint:                             0,
		"bash <<'E'\n" + e + "gate close\nE\n":                               'C',
		"git status":                                                         0,
		e + "gate\u00a0close":                                                0,
		e + "gate\tclose":                                                    'C',
		e + "gate close\xff":                                                 0,
		e + "g\u00e4te close":                                                0,
		strings.Repeat("$(", 200) + "gate" + strings.Repeat(")", 200):        'V',
	} {
		if got := lifeRecoverCommand(command); got != want {
			t.Errorf("%.80q: %q, want %q", command, got, want)
		}
	}
}

func TestLifeRecoverLeft(t *testing.T) {
	const o, c, v, w, p = lifeRecoverOpens, lifeRecoverCloses, lifeRecoverReturns, lifeRecoverWhole, lifeRecoverPart
	at := func(kind rune, step string) lifeRecoverEvent {
		return lifeRecoverEvent{Kind: kind, Step: step, At: "t"}
	}
	in := []lifeRecoverEvent{at(w, "a"), at(o, "")}
	for _, r := range []struct {
		name string
		more []lifeRecoverEvent
		want string
	}{
		{"left", []lifeRecoverEvent{at(w, "b")}, "b"},
		{"left again", []lifeRecoverEvent{at(w, "b"), at(w, "c")}, "c"},
		{"closed", []lifeRecoverEvent{at(w, "b"), at(c, "")}, ""},
		{"worked on after", []lifeRecoverEvent{at(w, "b"), at(v, "")}, ""},
		{"the gate file after", []lifeRecoverEvent{at(w, "b"), at(p, "Gate-Validation")}, ""},
		{"opened again", []lifeRecoverEvent{at(w, "b"), at(o, "")}, ""},
		{"route", []lifeRecoverEvent{at(w, "route")}, ""},
		{"handoff", []lifeRecoverEvent{at(w, "Handoff")}, ""},
		{"a shared procedure", []lifeRecoverEvent{at(w, "_gate-procedures")}, ""},
		{"the same step", []lifeRecoverEvent{at(w, "A")}, ""},
		{"a part", []lifeRecoverEvent{at(p, "b")}, ""},
	} {
		got, ok := lifeRecoverLeft(append(append([]lifeRecoverEvent{}, in...), r.more...))
		if got.To != r.want || ok != (r.want != "") || ok && (got.GateStep != "a" || got.OpenedAt != "t") {
			t.Errorf("%s: %+v, %v", r.name, got, ok)
		}
	}
	if _, ok := lifeRecoverLeft([]lifeRecoverEvent{at(o, ""), at(w, "b")}); ok {
		t.Error("a gate opened in no known step was left")
	}
	// The gate's own step is the last one read whole; a part counts only for a step never read whole.
	got, _ := lifeRecoverLeft([]lifeRecoverEvent{at(w, "a"), at(w, "b"), at(p, "a"), at(o, ""), at(w, "c")})
	if got.GateStep != "b" {
		t.Errorf("gate step %q", got.GateStep)
	}
	got, _ = lifeRecoverLeft([]lifeRecoverEvent{at(w, "a"), at(p, "b"), at(o, ""), at(w, "c")})
	if got.GateStep != "b" {
		t.Errorf("gate step read in parts: %q", got.GateStep)
	}
	for _, r := range []struct {
		nonce, at string
		want      bool
	}{
		{"retro-20300102T030000Z", "2030-01-02T03:02:00.999Z", true}, {"retro-20300102T030000Z", "2030-01-02T03:02:01Z", false},
		{"retro-20300102T030000Z", "2030-01-02T02:58:00Z", true}, {"retro-20300102T030000Z", "2030-01-02T02:57:59Z", false},
		{"retro-20300102T030000Z", "", false}, {"retro-20300102T030000Z", "2030-01-02T03:00:00+00:00", false},
		{"retro", "2030-01-02T03:00:00Z", false}, {"retro-20301302T030000Z", "2030-01-02T03:00:00Z", false},
	} {
		if got := lifeRecoverBound(r.nonce, r.at); got != r.want {
			t.Errorf("%s at %q: %v", r.nonce, r.at, got)
		}
	}
}

// A snapshot over one Read gets a short copy without its activity, with the snapshot's identity beside it.
func TestLifeRecoverSlice(t *testing.T) {
	const head, tail = "## Pipeline Position\n- current_step_file: a.md\n", "## Open Items\n- b\n"
	pad := func(n int) string {
		return "## Recent Activity\n" + strings.Repeat("x", n-len("## Recent Activity\n")-1) + "\n"
	}
	fill := lifeReadChunk - len(head+tail)
	for _, c := range []struct{ name, text, want string }{
		{"one Read", head + pad(fill) + tail, ""},
		{"one byte more", head + pad(fill+1) + tail, head + tail},
		{"the rest too long", head + pad(100) + strings.Repeat("y", lifeReadChunk) + "\n## More\n" + strings.Repeat("z", lifeReadChunk), ""},
		{"no activity", head + strings.Repeat("y", lifeReadChunk), ""},
		{"a heading that is longer", head + strings.Replace(pad(fill+1), "Activity", "Activity ", 1) + tail, ""},
	} {
		if got := lifeRecoverSlice([]byte(c.text)); got != c.want {
			t.Errorf("%s: %d bytes, want %d", c.name, len(got), len(c.want))
		}
	}
	x := tRecNew(t)
	x.put(record.SnapshotPath(x.w), head+pad(fill+1)+tail)
	lifeRecoverRow(x.w, x.payload())
	id, _ := lifeFileID(x.w, record.SnapshotPath(x.w))
	slice, _ := os.ReadFile(lifeStatePath(x.w, lifeSliceName))
	mark, _ := os.ReadFile(lifeStatePath(x.w, lifeSliceIDName))
	if string(slice) != head+tail || string(mark) != fmt.Sprintf("%s %d\n", id, len(slice)) {
		t.Errorf("slice %d bytes, id %q", len(slice), mark)
	}
	x.w.FS = tRecFS{FS: x.w.FS, fail: func(p string) bool { return strings.HasSuffix(p, lifeSliceIDName) }}
	if a := lifeRecoverRow(x.w, x.payload()); !strings.Contains(a.Message, "short copy") || x.has(lifeSliceName) || x.has(lifeSliceIDName) {
		t.Errorf("a copy with no identity stayed: %q", a.Message)
	}
}

func TestLifeRecoverSmall(t *testing.T) {
	for env, want := range map[string]int{"": 10000, "2000": 2000, "20000": 10000, "-1": 10000, "2k": 10000, "\u0662": 10000, "99999999999999999999": 10000} {
		if got := lifeRecoverLimit(env); got != want {
			t.Errorf("limit %q: %d", env, got)
		}
	}
	if n := lifeRecoverLen("a\u00e4\U0001F600\xff"); n != 5 {
		t.Errorf("length %d", n)
	}
	if s := lifeRecoverCut("a\U0001F600b", 2); s != "a" {
		t.Errorf("cut in a character: %q", s)
	}
	d := record.SnapshotParse([]byte("## Pipeline Position\na\x00\x1b\u00e4\u00e4\xff \t\n\n## Other\nno\n"))
	if s := lifeRecoverPosition(d, 1200); s != "a\u00e4\u00e4" {
		t.Errorf("position %q", s)
	}
	if s := lifeRecoverPosition(d, 4); s != "a" {
		t.Errorf("position cut in a character: %q", s)
	}
}

// A verb opens, closes or returns to a gate when, and only when, the script form it replaces does.
func TestLifeRecoverVerbsAreTheirScripts(t *testing.T) {
	seen := map[rune]int{}
	kind := func(command string) rune {
		c := FrameShell(command)
		if len(c.Segs) != 1 {
			t.Fatalf("%q is %d commands", command, len(c.Segs))
		}
		return lifeRecoverSegment(c.Segs[0])
	}
	for _, r := range base.ReplacedAll() {
		old := lifeBase(r.Old)
		if r.Verb == "" || old != shcmdOldCheckpoint && old != shcmdOldGateRun && old != lifeRecoverOldTransition {
			continue
		}
		verb, script := kind("bin/"+r.Verb+" 7.1 3"), kind("bash x/"+old+" "+r.Form+" 7.1 3")
		if seen[script]++; verb != script {
			t.Errorf("%s is %q; %s %s is %q", r.Verb, verb, old, r.Form, script)
		}
	}
	for _, k := range []rune{lifeRecoverOpens, lifeRecoverCloses, lifeRecoverReturns, 0} {
		if seen[k] == 0 {
			t.Errorf("no verb of kind %q was asked: %v", k, seen)
		}
	}
}
