package hooks

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// tGate is one project in which a recovery can be pending. Commands in payloads are text; none is run.
type tGate struct {
	t              *testing.T
	w              base.World
	c              *basetest.Control
	snap, step, tr string // the snapshot and the step file from the root, the transcript
	m              lifeMarker
}

func tGateNew(t *testing.T, opts ...basetest.Option) *tGate {
	t.Helper()
	w, c := basetest.World(t, opts...)
	x := &tGate{t: t, w: w, c: c, snap: record.OutputName + "/" + record.SnapshotName, step: "core/skills/ai-dlc/steps/story-dev.md"}
	if w.Layout == base.Installed {
		x.step = ".claude/skills/ai-dlc/steps/story-dev.md"
	}
	x.tr = filepath.Join(t.TempDir(), "s1.jsonl")
	x.put(x.snap, tLines(12, 20))
	x.put(x.step, tLines(9, 20))
	x.put(filepath.Dir(filepath.Dir(x.step))+"/"+lifeDigestName, tLines(6, 20))
	return x
}

func tLines(n, width int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		b.WriteString(strconv.Itoa(i) + strings.Repeat("x", width) + "\n")
	}
	return b.String()
}

func (x *tGate) path(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(x.w.Root, p)
}

func (x *tGate) put(p, text string) {
	x.t.Helper()
	if err := os.MkdirAll(filepath.Dir(x.path(p)), 0o755); err != nil {
		x.t.Fatal(err)
	}
	if err := os.WriteFile(x.path(p), []byte(text), 0o644); err != nil {
		x.t.Fatal(err)
	}
}

func (x *tGate) state(name string) string { return lifeStatePath(x.w, name) }

func (x *tGate) has(name string) bool {
	_, err := os.Stat(x.state(name))
	return err == nil
}

func (x *tGate) credits() int {
	names, err := lifeStateNames(x.w, lifeCreditPrefix)
	if err != nil {
		x.t.Fatal(err)
	}
	return len(names)
}

// fire writes the marker as recover leaves it.
func (x *tGate) fire(edit func(m *lifeMarker)) {
	x.t.Helper()
	x.m = lifeMarker{SnapshotPath: x.snap, StepFile: x.step, StepResolved: "1", SessionID: "s1"}
	if edit != nil {
		edit(&x.m)
	}
	x.put(lifeMarkerPath(x.w), string(lifeMarkerRender(x.m)))
}

type tObj = map[string]any

func (x *tGate) payload(event, tool string, input any) Payload {
	x.t.Helper()
	raw, err := json.Marshal(tObj{"hook_event_name": event, "session_id": "s1", "transcript_path": x.tr, "cwd": x.w.Root,
		"tool_name": tool, "tool_use_id": "tu-1", "tool_input": input})
	if err != nil {
		x.t.Fatal(err)
	}
	p, err := frameParse(raw)
	if err != nil {
		x.t.Fatal(err)
	}
	p.ContextLeft, p.Deadline = FrameContextCap, x.w.Now().Add(300*time.Second)
	return p
}

func (x *tGate) call(tool string, input any) Answer {
	x.t.Helper()
	return lifeGateFirst(x.w, x.payload(evPre, tool, input))
}

func (x *tGate) ls() Answer { x.t.Helper(); return x.call("Bash", tObj{"command": "ls"}) }

func (x *tGate) read(p string, offset, limit int) Answer {
	x.t.Helper()
	return x.call("Read", tObj{"file_path": p, "offset": offset, "limit": limit})
}

func (x *tGate) want(what string, got bool) {
	x.t.Helper()
	if !got {
		x.t.Errorf("not so: %s", what)
	}
}

var tNamedRead = regexp.MustCompile("`Read ([^`]+) offset=([0-9]+) limit=([0-9]+)`")

func tNamed(t *testing.T, deny string) (path string, offset, limit int) {
	t.Helper()
	m := tNamedRead.FindStringSubmatch(deny)
	if m == nil {
		t.Fatalf("the refusal names no read: %q", deny)
	}
	offset, _ = strconv.Atoi(m[2])
	limit, _ = strconv.Atoi(m[3])
	return m[1], offset, limit
}

// Every refusal names a read that goes through and counts, until the recovery is over (34, 35, 37).
func TestLifeGateNamedReadsEndTheRecovery(t *testing.T) {
	long := strings.Repeat("y", lifeReadChunk+500)
	for _, layout := range [][]basetest.Option{nil, {basetest.Installed()}} {
		for name, c := range map[string]struct {
			snap, step string
			edit       func(x *tGate, m *lifeMarker)
			handoff    bool
			cwd        string
			only       []lifeSpan // the step lines that may be asked for
			rounds     int        // how many reads it takes at least
		}{
			"small files":              {rounds: 2},
			"empty files":              {snap: "-", step: "-", rounds: 1},
			"no last line end":         {snap: "a\nb", step: "c", rounds: 2},
			"large files":              {snap: tLines(900, 60), step: tLines(1500, 60), rounds: 10},
			"more lines than one read": {snap: strings.Repeat("a\n", 4100), step: "s\n", rounds: 4},
			"a line over the chunk":    {snap: "a\n" + long + "\nb\n", step: long + "\n" + long, rounds: 5},
			"no UTF-8 and a NUL":       {snap: "\xff\x00\n\u00a0\u2028\t\n", step: "\x00", rounds: 2},
			"ranges": {step: tLines(1000, 60), edit: func(x *tGate, m *lifeMarker) { m.StepRanges, m.StepRangesID = "3-5 700-1000", x.id(x.step) },
				only: []lifeSpan{{3, 5}, {700, 1000}}, rounds: 4},
			"ranges of an older file":                          {step: tLines(1000, 60), edit: func(x *tGate, m *lifeMarker) { m.StepRanges, m.StepRangesID = "3-5", "1-1" }, rounds: 5},
			"ranges past the end":                              {edit: func(x *tGate, m *lifeMarker) { m.StepRanges, m.StepRangesID = "3-50", x.id(x.step) }, rounds: 2},
			"the handoff step":                                 {step: tLines(700, 60), handoff: true, rounds: 4},
			"from another directory":                           {cwd: "sub", rounds: 2},
			"the step is the snapshot":                         {snap: tLines(900, 60), edit: func(x *tGate, m *lifeMarker) { m.StepFile = x.snap }, rounds: 4},
			"the step is the snapshot, from another directory": {cwd: "sub", edit: func(x *tGate, m *lifeMarker) { m.StepFile = "./" + x.snap }, rounds: 1},
			"the step is the digest": {edit: func(x *tGate, m *lifeMarker) {
				m.StepFile = filepath.Dir(filepath.Dir(x.step)) + "/" + lifeDigestName
			}, rounds: 2},
			"the step is the slice": {edit: func(x *tGate, m *lifeMarker) {
				m.StepFile = record.OutputName + "/" + lifeSliceName
				x.put(m.StepFile, "a\nb\n")
				x.put(x.state(lifeSliceIDName), x.id(x.snap)+" 4\n")
			}, rounds: 2},
			"the step is a link to the snapshot": {edit: func(x *tGate, m *lifeMarker) {
				m.StepFile = filepath.Dir(x.step) + "/link.md"
				if err := os.Symlink(x.path(x.snap), x.path(m.StepFile)); err != nil {
					x.t.Fatal(err)
				}
			}, rounds: 2},
		} {
			t.Run(name, func(t *testing.T) {
				x := tGateNew(t, layout...)
				if c.handoff {
					x.step = filepath.Dir(x.step) + "/handoff.md"
				}
				for p, text := range map[string]string{x.snap: c.snap, x.step: c.step} {
					if text == "-" {
						x.put(p, "")
					} else if text != "" || c.handoff {
						x.put(p, text)
					}
				}
				if c.handoff {
					x.put(x.snap, tLines(5, 5))
				}
				x.fire(func(m *lifeMarker) {
					if c.edit != nil {
						c.edit(x, m)
					}
				})
				cwd := x.w.Root
				if c.cwd != "" {
					cwd = filepath.Join(x.w.Root, c.cwd)
					x.put(c.cwd+"/f", "")
				}
				rounds := 0
				for ; x.has(filepath.Base(lifeMarkerPath(x.w))); rounds++ {
					if rounds > 40 {
						t.Fatal("the recovery does not end")
					}
					ask := x.payload(evPre, "Bash", tObj{"command": "ls"})
					ask.Cwd = cwd
					a := lifeGateFirst(x.w, ask)
					if a.Deny == "" || !strings.HasPrefix(a.Context, record.ProvenanceMarker(lifeGateName, evPre, tNonce(x.w))) {
						t.Fatalf("round %d: deny %q, context %q", rounds, a.Deny, a.Context)
					}
					path, offset, limit := tNamed(t, a.Deny)
					if strings.HasSuffix(path, filepath.Base(x.step)) && c.only != nil {
						in := false
						for _, s := range c.only {
							in = in || offset >= s.From && offset+limit-1 <= s.To
						}
						x.want(fmt.Sprintf("%d+%d inside the ranges", offset, limit), in)
					}
					bare := x.payload(evPre, "Read", tObj{"file_path": path})
					bare.Cwd = cwd
					if a := lifeGateFirst(x.w, bare); a.Deny == "" {
						t.Fatalf("round %d: the named file read bare goes through", rounds)
					}
					p := x.payload(evPre, "Read", tObj{"file_path": path, "offset": offset, "limit": limit})
					p.Cwd, p.ToolUseID = cwd, "tu-"+strconv.Itoa(rounds)
					if a := lifeGateFirst(x.w, p); a.Deny != "" {
						t.Fatalf("round %d: the named read is refused: %s", rounds, a.Deny)
					}
				}
				if rounds < c.rounds {
					t.Errorf("over after %d reads", rounds)
				}
				x.want("the credits and the progress are gone", x.credits() == 0 && !x.has(lifeProgressName))
				x.want("the advisor is owed", x.has(lifeOwedName))
				x.want("the shared mark stands but for the handoff step", x.has(lifeSatisfiedName) != c.handoff)
				if a := x.ls(); a.Deny != "" {
					t.Errorf("held after the recovery: %s", a.Deny)
				}
			})
		}
	}
}

func tNonce(w base.World) string { n, _ := record.ProvenanceNonce(w); return n }

func (x *tGate) id(p string) string {
	id, err := lifeFileID(x.w, x.path(p))
	if err != nil {
		x.t.Fatal(err)
	}
	return id
}

// While the reads are owed nothing else goes through, whatever the tool, and an uncounted read stays uncounted.
func TestLifeGateHoldsEverythingElse(t *testing.T) {
	x := tGateNew(t)
	x.put(x.snap, tLines(900, 60))
	x.fire(nil)
	digest := "core/skills/ai-dlc/" + lifeDigestName
	for _, c := range []struct {
		name, tool string
		input      any
		held       bool
		names      string
	}{
		{"a command", "Bash", tObj{"command": "ls"}, true, record.SnapshotName},
		{"a dispatch", "Agent", tObj{"prompt": "x"}, true, record.SnapshotName},
		{"a write", "Write", tObj{"file_path": "x"}, true, record.SnapshotName},
		{"the advisor", record.AdvisorConsultTool, tObj{}, true, record.SnapshotName},
		{"an input that is no object", "Read", "x", true, record.SnapshotName},
		{"another file", "Read", tObj{"file_path": "README.md", "offset": 1}, true, record.SnapshotName},
		{"the snapshot bare", "Read", tObj{"file_path": x.snap}, true, record.SnapshotName},
		{"the snapshot with null fields", "Read", tObj{"file_path": x.snap, "offset": nil, "limit": nil}, true, record.SnapshotName},
		{"the step file bare", "Read", tObj{"file_path": x.step}, true, "story-dev.md"},
		{"the digest bare", "Read", tObj{"file_path": digest}, true, lifeDigestName},
		{"the digest in chunks", "Read", tObj{"file_path": digest, "offset": 1, "limit": 3}, false, ""},
		{"the snapshot past the chunk size", "Read", tObj{"file_path": x.snap, "offset": 1}, false, ""},
		{"offset 0", "Read", tObj{"file_path": x.snap, "offset": 0, "limit": 5}, false, ""},
		{"a negative limit", "Read", tObj{"file_path": x.snap, "offset": 1, "limit": -5}, false, ""},
		{"a limit that is no number", "Read", tObj{"file_path": x.snap, "offset": 1, "limit": "5\u00a0"}, false, ""},
		{"a limit with a line end", "Read", tObj{"file_path": x.snap, "offset": 1, "limit": "5\n"}, false, ""},
		{"with pages", "Read", tObj{"file_path": x.snap, "offset": 1, "limit": 5, "pages": "1-2"}, false, ""},
		{"past the end", "Read", tObj{"file_path": x.snap, "offset": 901, "limit": 5}, false, ""},
	} {
		a := x.call(c.tool, c.input)
		if (a.Deny != "") != c.held || !strings.Contains(a.Deny, c.names) || len(a.Rewrite) > 0 {
			t.Errorf("%s: %q", c.name, a.Deny)
		}
		if x.credits() != 0 {
			t.Fatalf("%s: credited", c.name)
		}
	}
	x.want("a read that fits is counted", x.read(x.snap, 1, 5).Deny == "" && x.credits() == 1)
	x.read(x.snap, 1, 5)
	x.want("the same read twice is one credit", x.credits() == 1)
	if _, offset, _ := tNamed(t, x.ls().Deny); offset != 6 {
		t.Errorf("the next chunk starts at %d", offset)
	}
	// The digest's refusal names a chunk of it, and that one goes through.
	path, offset, limit := tNamed(t, x.call("Read", tObj{"file_path": digest}).Deny)
	x.want("the named digest chunk goes through", path == digest && x.read(path, offset, limit).Deny == "")
}

// The step file may be read before the snapshot and counts, but only a read of it ends the recovery; the
// handoff step may not (37, 48).
func TestLifeGateOrder(t *testing.T) {
	x := tGateNew(t)
	x.fire(nil)
	x.want("the step file first", x.read(x.step, 1, 9).Deny == "" && x.credits() == 1)
	x.want("the snapshot is still owed", strings.Contains(x.ls().Deny, "FIRST"))
	x.want("the snapshot", x.read(x.snap, 1, 12).Deny == "")
	x.want("not over without a read of the step file", x.has(".recover-fired"))
	a := x.ls()
	path, offset, limit := tNamed(t, a.Deny)
	if !strings.Contains(a.Deny, "SECOND") || path != x.step || offset != 1 || limit != 9 {
		t.Errorf("a covered step file: %s", a.Deny)
	}
	x.want("a snapshot re-read goes through", x.read(x.snap, 1, 2).Deny == "" && x.has(".recover-fired"))
	x.want("a bare snapshot read now names the step file", strings.Contains(x.call("Read", tObj{"file_path": x.snap}).Deny, "story-dev.md offset"))
	x.read(path, offset, limit)
	x.want("over", !x.has(".recover-fired"))

	x = tGateNew(t)
	x.step = filepath.Dir(x.step) + "/handoff.md"
	x.put(x.step, tLines(400, 60))
	x.fire(nil)
	a = x.read(x.step, 1, 5)
	x.want("the handoff step waits for the snapshot", strings.Contains(a.Deny, "FIRST") && x.credits() == 0 && !x.has(lifeSatisfiedName+".tu-1"))
	x.read(x.snap, 1, 12)
	x.want("and each chunk leaves its own mark", x.read(x.step, 1, 5).Deny == "" && x.has(lifeSatisfiedName+".tu-1") && x.has(".recover-fired"))
	p := x.payload(evPre, "Read", tObj{"file_path": x.step, "offset": 6, "limit": 5})
	p.ToolUseID = "../é a"
	lifeGateFirst(x.w, p)
	x.want("an odd id stays in the state directory", x.has(lifeSatisfiedName+".a"))
}

// Which spelling of a path is the recovery's file.
func TestLifeGateSpelling(t *testing.T) {
	x := tGateNew(t)
	x.fire(nil)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(x.w.Root, link); err != nil {
		t.Fatal(err)
	}
	given := filepath.Join(t.TempDir(), "given")
	if err := os.Symlink(x.w.Root, given); err != nil {
		t.Fatal(err)
	}
	x.c.SetEnv("CLAUDE_PROJECT_DIR", given)
	for _, c := range []struct {
		name, path, cwd string
		want            bool
	}{
		{"from the root", x.snap, "", true},
		{"absolute", x.path(x.snap), "", true},
		{"with a dot and two slashes", ".//" + strings.Replace(x.snap, "/", "/.//", 1), "", true},
		{"absolute with a dot", x.w.Root + "/./" + x.snap, "", true},
		{"with two dots", "core/../" + x.snap, "", false},
		{"through a link to the project", link + "/" + x.snap, "", false},
		{"through the link the project was started by", given + "/" + x.snap, "", true},
		{"from that link", x.snap, given, true},
		{"from a directory where it is not", x.snap, "core", false},
		{"with a line end", x.snap + "\n", "", false},
		{"with a NUL", x.snap + "\x00", "", false},
		{"with a non-ASCII space", x.snap + "\u00a0", "", false},
		{"with a letter that folds to one of it", strings.Replace(x.snap, "s", "\u017f", 1), "", false},
	} {
		p := x.payload(evPre, "Read", tObj{"file_path": c.path, "offset": 1, "limit": 2})
		if p.Cwd = c.cwd; !filepath.IsAbs(c.cwd) {
			p.Cwd = filepath.Join(x.w.Root, c.cwd)
		}
		a := lifeGateFirst(x.w, p)
		if (a.Deny == "") != c.want || (x.credits() == 1) != c.want {
			t.Errorf("%s: %q, %d credits", c.name, a.Deny, x.credits())
		}
		names, _ := lifeStateNames(x.w, lifeCreditPrefix)
		for _, n := range names {
			os.Remove(x.state(n))
		}
	}
	other := strings.Replace(x.snap, "pipeline", "PIPELINE", 1)
	if _, err := os.Stat(x.path(other)); err != nil {
		t.Skip("this disk opens a name by its stored spelling alone")
	}
	if a := x.read(other, 1, 2); a.Deny == "" || x.credits() != 0 {
		t.Errorf("another spelling of the name: %q", a.Deny)
	}
}

// A credit counts for the file it was given for, and parallel ones do not replace each other (37).
func TestLifeGateCredits(t *testing.T) {
	x := tGateNew(t)
	x.put(x.snap, tLines(900, 60))
	x.fire(nil)
	x.read(x.snap, 1, 200)
	for i, n := range []string{"9.1-1", "8.b", "7.c"} { // other processes' credits
		x.put(x.state(lifeCreditPrefix+".snap."+n), fmt.Sprintf("%d %d %s\n", 201+i*100, 300+i*100, x.id(x.snap)))
	}
	if _, offset, _ := tNamed(t, x.ls().Deny); offset != 501 {
		t.Errorf("the next chunk starts at %d", offset)
	}
	x.put(x.snap, tLines(901, 60))
	if _, offset, _ := tNamed(t, x.ls().Deny); offset != 1 {
		t.Errorf("after an edit the next chunk starts at %d", offset)
	}
	for text, want := range map[string]bool{"1 2 i": true, "1 2 i\n": true, "1\n2 i\n": false, "1 2 i\n1 2 i\n": false, "2 1 i": false, "0 2 i": false, "1 2 j": false, "1 2": false,
		"1 2 i x": false, "1\u00a02 i": false, "1 2\xff i": false, "1 2\x00 i": false, "1 9999999999 i": false, "": false} {
		if _, ok := lifeGateCreditOf([]byte(text), "i"); ok != want {
			t.Errorf("credit %q: %v", text, ok)
		}
	}
}

// One whole Read of the slice counts for the step too when the step is the slice.
func TestLifeGateSliceIsTheStep(t *testing.T) {
	x := tGateNew(t)
	name := record.OutputName + "/" + lifeSliceName
	x.put(name, "a\nb\n")
	x.put(x.state(lifeSliceIDName), x.id(x.snap)+" 4\n")
	x.fire(func(m *lifeMarker) { m.StepFile = name })
	a := x.call("Read", tObj{"file_path": name})
	x.want("bare it is refused and counts for nothing", a.Deny != "" && x.credits() == 0)
	x.call("Read", tObj{"file_path": name, "offset": 1})
	x.want("the recovery is over", !x.has(".recover-fired") && x.ls().Deny == "")
}

// A credit whose writer was ended before it was done is swept with the rest, and nothing else is.
func TestLifeGateSweepsBegunCredits(t *testing.T) {
	x := tGateNew(t)
	x.fire(nil)
	x.put(x.state("."+lifeCreditPrefix+".snap.1.1-2"+base.TempMark+"77"), "1 ")
	x.put(x.state("."+lifeCreditPrefix+".snap.1.3-4.tmp77"), "1 ") // the name that programs up to 0.1488.0 made
	x.put(x.state(lifeCreditPrefix+"s"), "")
	x.read(x.snap, 1, 12)
	x.read(x.step, 1, 9)
	x.want("swept", !x.has("."+lifeCreditPrefix+".snap.1.3-4.tmp77") && !x.has("."+lifeCreditPrefix+".snap.1.1-2"+base.TempMark+"77") && x.has(lifeCreditPrefix+"s"))
}

// tUpdater is the transcript of a session that runs an update.
var tUpdater = `{"type":"user","message":{"role":"user","content":"<command-message>ai-dlc-update</command-message>\n<command-name>/ai-dlc-update</command-name>"}}` + "\n"

// Who is not held, and what stands the recovery down (36).
func TestLifeGateStandsDown(t *testing.T) {
	updater := tUpdater
	for _, c := range []struct {
		name  string
		edit  func(x *tGate, p *Payload)
		held  bool
		gone  bool // the marker is taken away
		tells string
	}{
		{"the lead", func(x *tGate, p *Payload) {}, true, false, ""},
		{"a teammate", func(x *tGate, p *Payload) { p.AgentID = "a1" }, false, false, ""},
		{"another session", func(x *tGate, p *Payload) { p.SessionID = "s2" }, false, false, ""},
		{"a Read whose tool name has a NUL", func(x *tGate, p *Payload) {
			*p = x.payload(evPre, "Read\x00", tObj{"file_path": x.snap, "offset": 1, "limit": 12})
		}, true, false, ""},
		{"the session with a NUL in its id", func(x *tGate, p *Payload) { p.SessionID = "s1\x00" }, true, false, ""},
		{"a marker with a NUL in the id", func(x *tGate, p *Payload) { x.fire(func(m *lifeMarker) { m.SessionID = "s\x001" }) }, true, false, ""},
		{"an agent id of a NUL and a line end", func(x *tGate, p *Payload) { p.AgentID = "\x00\n" }, true, false, ""},
		{"a state directory that is not listed", func(x *tGate, p *Payload) {
			os.Chmod(record.OutputDir(x.w), 0o300)
			x.t.Cleanup(func() { os.Chmod(record.OutputDir(x.w), 0o755) })
		}, true, false, "cannot be listed"},
		{"a progress file that cannot be replaced", func(x *tGate, p *Payload) { os.MkdirAll(x.state(lifeProgressName)+"/x", 0o755) }, true, false, ""},
		{"a session with no id", func(x *tGate, p *Payload) { p.SessionID = "" }, true, false, ""},
		{"an updater", func(x *tGate, p *Payload) { x.put(x.tr, updater) }, false, false, ""},
		{"a step that was not found", func(x *tGate, p *Payload) { x.fire(func(m *lifeMarker) { m.StepResolved = "0" }) }, false, false, ""},
		{"no step file named", func(x *tGate, p *Payload) { x.fire(func(m *lifeMarker) { m.StepFile = "" }) }, false, false, ""},
		{"a marker of nothing", func(x *tGate, p *Payload) { x.put(lifeMarkerPath(x.w), "\xff\x00") }, false, false, ""},
		{"no snapshot", func(x *tGate, p *Payload) { os.Remove(x.path(x.snap)) }, false, true, "cannot be read"},
		{"a step file that is a directory", func(x *tGate, p *Payload) {
			os.Remove(x.path(x.step))
			os.Mkdir(x.path(x.step), 0o755)
		}, false, true, "cannot be read"},
		{"a step file that may not be read", func(x *tGate, p *Payload) { os.Chmod(x.path(x.step), 0) }, false, true, "cannot be read"},
		{"a marker that may not be read", func(x *tGate, p *Payload) { os.Chmod(lifeMarkerPath(x.w), 0) }, false, false, "marker cannot be read"},
		{"a state directory that takes no write", func(x *tGate, p *Payload) {
			os.Chmod(record.OutputDir(x.w), 0o555)
			x.t.Cleanup(func() { os.Chmod(record.OutputDir(x.w), 0o755) })
		}, false, false, "cannot be written"},
	} {
		x := tGateNew(t)
		x.fire(nil)
		x.put(x.state(lifeCreditPrefix+".snap.1.x"), "1 1 x\n")
		p := x.payload(evPre, "Bash", tObj{"command": "ls"})
		c.edit(x, &p)
		a := lifeGateFirst(x.w, p)
		if (a.Deny != "") != c.held || x.has(".recover-fired") == c.gone || c.gone && x.credits() != 0 {
			t.Errorf("%s: deny %q, marker there %v, %d credits", c.name, a.Deny, x.has(".recover-fired"), x.credits())
		}
		if got := x.c.Stderr(); (c.tells == "") != (got == "") || !strings.Contains(got, c.tells) {
			t.Errorf("%s: said %q", c.name, got)
		}
	}
	// A teammate's or another session's read moves nothing.
	x := tGateNew(t)
	x.fire(nil)
	for _, edit := range []func(p *Payload){func(p *Payload) { p.AgentID = "a1" }, func(p *Payload) { p.SessionID = "s2" }} {
		p := x.payload(evPre, "Read", tObj{"file_path": x.snap, "offset": 1, "limit": 12})
		edit(&p)
		lifeGateFirst(x.w, p)
	}
	x.want("no credit for a read that is not the lead's", x.credits() == 0)
	// No recovery: nothing is held and nothing is written.
	x = tGateNew(t)
	x.want("quiet with no recovery", x.ls().Deny == "" && !x.has(lifeProgressName) && x.c.Stderr() == "")
}

// tFailFS fails the writes whose path holds the text.
type tFailFS struct {
	base.FS
	on string
}

func (f tFailFS) WriteFile(p string, data []byte, mode uint32) error {
	if strings.Contains(p, f.on) {
		return errors.New("no space")
	}
	return f.FS.WriteFile(p, data, mode)
}

func TestLifeGateCreditThatCannotBeWritten(t *testing.T) {
	x := tGateNew(t)
	x.fire(nil)
	fs := x.w.FS
	x.w.FS = tFailFS{fs, lifeCreditPrefix}
	a := x.read(x.snap, 1, 5)
	x.want("the recovery stands down", a.Deny == "" && !x.has(".recover-fired") && !x.has(lifeProgressName))
	x.want("and says so", strings.Contains(x.c.Stderr(), "could not be credited"))
	x.w.FS = fs
	x.want("nothing is held after it", x.ls().Deny == "")
	// A mark that cannot be written leaves none behind.
	x.fire(nil)
	x.read(x.snap, 1, 12)
	x.w.FS = tFailFS{fs, lifeSatisfiedName}
	x.read(x.step, 1, 9)
	x.want("over with no mark", !x.has(".recover-fired") && !x.has(lifeSatisfiedName))
}

// Another call ended the recovery while this one was judged.
func TestLifeGateMarkerGoneMeanwhile(t *testing.T) {
	x := tGateNew(t)
	x.fire(nil)
	x.w.FS = tGoneFS{x.w.FS, x.state(lifeProgressName), lifeMarkerPath(x.w)}
	x.want("not held", x.ls().Deny == "")
}

type tGoneFS struct {
	base.FS
	on, gone string
}

func (f tGoneFS) WriteFile(p string, data []byte, mode uint32) error {
	if p == f.on {
		os.Remove(f.gone)
	}
	return f.FS.WriteFile(p, data, mode)
}

// A whole read of the slice covers the snapshot, and only while it is the snapshot's as it is (34, 35).
func TestLifeGateSlice(t *testing.T) {
	name := record.OutputName + "/" + lifeSliceName
	for _, c := range []struct {
		name  string
		input tObj
		edit  func(x *tGate)
		want  bool
		tells bool // the refusal names the slice
	}{
		{"bare, which is rewritten", tObj{}, nil, true, true},
		{"from offset 1", tObj{"offset": 1}, nil, true, true},
		{"with all its lines", tObj{"offset": 1, "limit": 4}, nil, true, true},
		{"with a line less", tObj{"offset": 1, "limit": 3}, nil, false, true},
		{"from line 2", tObj{"offset": 2}, nil, false, true},
		{"with a limit alone, which is not rewritten", tObj{"limit": 9}, nil, false, true},
		{"with pages", tObj{"offset": 1, "pages": "1"}, nil, false, true},
		{"after the snapshot changed", tObj{"offset": 1}, func(x *tGate) { x.put(x.snap, "new\n") }, false, false},
		{"after the slice changed", tObj{"offset": 1}, func(x *tGate) { x.put(name, "ab\n") }, false, false},
		{"over the chunk size", tObj{"offset": 1}, func(x *tGate) {
			x.put(name, tLines(400, 60))
			x.put(x.state(lifeSliceIDName), fmt.Sprintf("%s %d\n", x.id(x.snap), len(tLines(400, 60))))
		}, false, false},
		{"with no id file", tObj{"offset": 1}, func(x *tGate) { os.Remove(x.state(lifeSliceIDName)) }, false, false},
		{"with an id file cut by a line end", tObj{"offset": 1}, func(x *tGate) { x.put(x.state(lifeSliceIDName), x.id(x.snap)+"\n8\n") }, false, false},
		{"with an id file that has no line end", tObj{"offset": 1}, func(x *tGate) { x.put(x.state(lifeSliceIDName), x.id(x.snap)+" 8") }, false, false},
		{"with an id file of three fields", tObj{"offset": 1}, func(x *tGate) {
			x.put(x.state(lifeSliceIDName), fmt.Sprintf("%s 8 x\n", x.id(x.snap)))
		}, false, false},
	} {
		x := tGateNew(t)
		x.fire(nil)
		x.put(name, "a\nb\nc\nd\n")
		x.put(x.state(lifeSliceIDName), x.id(x.snap)+" 8\n")
		if c.edit != nil {
			c.edit(x)
		}
		if got := strings.Contains(x.ls().Deny, lifeSliceName+" offset=1`"); got != c.tells {
			t.Errorf("%s: the refusal names the slice: %v", c.name, got)
		}
		c.input["file_path"] = name
		a := x.call("Read", c.input)
		if a.Deny != "" || (x.credits() == 1) != c.want {
			t.Errorf("%s: %q, %d credits", c.name, a.Deny, x.credits())
		}
		if next := x.ls().Deny; strings.Contains(next, "SECOND") != c.want {
			t.Errorf("%s: next %s", c.name, next)
		}
		x.want(c.name+": the slice never ends the recovery", x.has(".recover-fired"))
	}
}

// The rewrite, and the slice credit that rests on it, over the same calls (40).
func TestLifeGateRewrite(t *testing.T) {
	out := record.OutputName + "/"
	for _, layout := range [][]basetest.Option{nil, {basetest.Installed()}} {
		x := tGateNew(t, layout...)
		for _, c := range []struct {
			name, tool, input, want string
		}{
			{"bare", "Read", `{"file_path":"` + out + `a.md"}`, `{"file_path":"` + out + `a.md","offset":1}`},
			{"bare, escaped", "Read", `{ "file_path" : "` + out + `\u0061\n<é>.md" }`, `{"file_path":"` + out + `\u0061\n<é>.md","offset":1}`},
			{"a skill file", "Read", `{"file_path":".claude/skills/ai-dlc/SKILL.md"}`, `{"file_path":".claude/skills/ai-dlc/SKILL.md","offset":1}`},
			{"a source file", "Read", `{"file_path":"main.go"}`, ``},
			{"an offset", "Read", `{"file_path":"` + out + `a.md","offset":3}`, ``},
			{"a null offset", "Read", `{"file_path":"` + out + `a.md","offset":null}`, ``},
			{"a limit", "Read", `{"file_path":"` + out + `a.md","limit":3}`, ``},
			{"pages", "Read", `{"file_path":"` + out + `a.md","pages":"1"}`, ``},
			{"an image", "Read", `{"file_path":"` + out + `a.PNG"}`, ``},
			{"a PDF", "Read", `{"file_path":"` + out + `a.pdf"}`, ``},
			{"a notebook", "Read", `{"file_path":"` + out + `a.ipynb"}`, ``},
			{"a path that is no text", "Read", `{"file_path":3}`, ``},
			{"an empty path", "Read", `{"file_path":""}`, ``},
			{"no object", "Read", `[1]`, ``},
			{"a write", "Write", `{"file_path":"` + out + `a.md"}`, ``},
		} {
			p := x.payload(evPre, c.tool, json.RawMessage(c.input))
			p.ToolInput = json.RawMessage(c.input)
			p.AgentID = "any"
			a := lifeGateSecond(x.w, p)
			if string(a.Rewrite) != c.want || a.Allow != "" || a.Deny != "" || a.Context != "" {
				t.Errorf("%s: %s, %+v", c.name, a.Rewrite, a)
			}
			if _, ok := lifeGateRewrite(p.ToolName, p.ToolInput, record.ProtectedLoad(x.w)); ok != (c.want != "") {
				t.Errorf("%s: the first phase counts on %v", c.name, ok)
			}
			if c.want != "" && !json.Valid(a.Rewrite) {
				t.Errorf("%s: no JSON: %s", c.name, a.Rewrite)
			}
		}
	}
}

// The record of a bare read (41).
func TestLifeGateIntent(t *testing.T) {
	step := ".claude/skills/ai-dlc/steps/a.md"
	x := tGateNew(t, basetest.Installed())
	names := func() string {
		got, _ := x.w.FS.ReadDir(x.state(lifeIntentDir))
		return strings.Join(got, " ")
	}
	x.call("Read", tObj{"file_path": step})
	x.want("no state directory was made", names() == "" || x.has(lifeIntentDir))
	for _, c := range []struct {
		name, path, session, agent string
		more                       tObj
		want                       string
	}{
		{"a source file", "main.go", "s1", "", nil, "s1__lead__.claude_skills_ai-dlc_steps_a.md"},
		{"with an offset", "CLAUDE.md", "s1", "", tObj{"offset": 1}, "s1__lead__.claude_skills_ai-dlc_steps_a.md"},
		{"a teammate", "CLAUDE.md", "s1", "a/1", nil, "s1__a_1__CLAUDE.md s1__lead__.claude_skills_ai-dlc_steps_a.md"},
		{"no session", "CLAUDE.md", "", "", nil, "s1__a_1__CLAUDE.md s1__lead__.claude_skills_ai-dlc_steps_a.md"},
		{"another session takes the first one's away", x.path("CLAUDE.md"), "s2 é", "", nil, "s2_____lead__CLAUDE.md"},
	} {
		in := tObj{"file_path": c.path}
		for k, v := range c.more {
			in[k] = v
		}
		p := x.payload(evPre, "Read", in)
		p.SessionID, p.AgentID = c.session, c.agent
		if a := lifeGateFirst(x.w, p); a.Deny != "" {
			t.Errorf("%s: %s", c.name, a.Deny)
		}
		if got := names(); got != c.want {
			t.Errorf("%s: %q", c.name, got)
		}
	}
	// What a recovery's own reads cover has no record.
	x = tGateNew(t, basetest.Installed())
	x.fire(func(m *lifeMarker) { m.SessionID = "other" })
	for _, p := range []string{x.snap, x.path(x.step), ".claude/skills/ai-dlc/" + lifeDigestName} {
		x.call("Read", tObj{"file_path": p})
	}
	x.want("no record of the recovery's files", names() == "")
	x.call("Read", tObj{"file_path": step})
	x.want("a record of another", names() != "")
}

func TestLifeChunkOf(t *testing.T) {
	big := lifeReadChunk
	many := lifeLineSizes([]byte(strings.Repeat("a\n", 5000)))
	for _, c := range []struct {
		name         string
		sizes        []int
		next         int
		in           lifeSpan
		offset, take int
	}{
		{"no line", nil, 1, lifeSpan{}, 1, 1},
		{"all", []int{5, 5, 5}, 1, lifeSpan{}, 1, 3},
		{"from the second", []int{5, 5, 5}, 2, lifeSpan{}, 2, 2},
		{"past the end", []int{5, 5, 5}, 9, lifeSpan{}, 3, 1},
		{"exactly the chunk", []int{big - 5, 5, 1}, 1, lifeSpan{}, 1, 2},
		{"a byte over", []int{big - 5, 6, 1}, 1, lifeSpan{}, 1, 1},
		{"a line over the chunk", []int{big * 2, 1}, 1, lifeSpan{}, 1, 1},
		{"at most the lines of one read", many, 1, lifeSpan{}, 1, lifeReadLines},
		{"the last chunk", many, 0, lifeSpan{}, 5000 - lifeReadLines + 1, lifeReadLines},
		{"the last by size", []int{1, big, 5, 6}, 0, lifeSpan{}, 3, 2},
		{"the last line is over the chunk", []int{1, big * 2}, 0, lifeSpan{}, 2, 1},
		{"inside a range", []int{5, 5, 5, 5}, 2, lifeSpan{2, 3}, 2, 2},
		{"the last inside a range", []int{5, 5, 5, 5}, 0, lifeSpan{2, 3}, 2, 2},
		{"a range past the end", []int{5, 5}, 0, lifeSpan{7, 9}, 1, 2},
	} {
		if offset, limit := lifeChunkOf(c.sizes, c.next, c.in); offset != c.offset || limit != c.take {
			t.Errorf("%s: offset %d limit %d", c.name, offset, limit)
		}
	}
	if got := lifeLineSizes([]byte("a\n\r\n\n\xff\x00")); fmt.Sprint(got) != "[2 2 1 3]" {
		t.Errorf("sizes: %v", got)
	}
}

func TestLifeOpenLine(t *testing.T) {
	for _, c := range []struct {
		spans []lifeSpan
		from  int
		want  int
	}{
		{nil, 1, 1}, {[]lifeSpan{{1, 5}}, 1, 6}, {[]lifeSpan{{6, 9}, {1, 5}}, 1, 10}, {[]lifeSpan{{7, 9}, {1, 5}}, 1, 6},
		{[]lifeSpan{{1, 9}, {2, 3}}, 1, 10}, {[]lifeSpan{{2, 9}}, 1, 1}, {[]lifeSpan{{1, 9}}, 4, 10}, {[]lifeSpan{{1, 3}}, 4, 4},
	} {
		if got := lifeOpenLine(c.spans, c.from); got != c.want {
			t.Errorf("%v from %d: %d", c.spans, c.from, got)
		}
	}
}

func TestLifeGateRanges(t *testing.T) {
	for ranges, want := range map[string]string{"1-3 5-9": "[{1 3} {5 9}] true", "1-3\t5-9": "[{1 3} {5 9}] true", "": "[{1 9}] false",
		"5-10": "[{1 9}] false", "4-3": "[{1 9}] false", "0-3": "[{1 9}] false", "3": "[{1 9}] false", "1-3 x": "[{1 9}] false",
		"1-3\u00a05-9": "[{1 9}] false", "1-3\x00": "[{1 9}] false", "1-\xff": "[{1 9}] false"} {
		owed, named := lifeGateRanges(lifeMarker{StepRanges: ranges, StepRangesID: "i"}, "i", 9)
		if got := fmt.Sprint(owed, " ", named); got != want {
			t.Errorf("%q: %s", ranges, got)
		}
	}
	if _, named := lifeGateRanges(lifeMarker{StepRanges: "1-3", StepRangesID: "j"}, "i", 9); named {
		t.Error("ranges of another state of the file count")
	}
}

// No text of the check names a file that the cutover takes away.
func TestLifeGateTextsNameNoScript(t *testing.T) {
	f := lifeGateFacts{Slice: "s", Owed: []lifeSpan{{1, 2}, {4, 5}}, OwedNamed: true}
	s := lifeGateScan{Path: "d", Total: 9, Next: 3}
	for _, text := range []string{lifeGateBareText("p", "n"), lifeGateBareContext, lifeGateFirstText(f, "n"), lifeGateFirstContext(f),
		lifeGateSecondText(f, "n"), lifeGateSecondContext(f), lifeGateAdvisorText(s, "Bash", 1), lifeGateDigestText(s, nil, "Bash", 1),
		lifeEntryLeftText("p", "n", "s"), lifeEntryBareText("p"), lifeIntentHint("n", 9, nil, 1, 2)} {
		if strings.Contains(text, shcmdExt) {
			t.Errorf("names a script: %s", text)
		}
	}
	if text := lifeGateSecondText(f, "n"); !strings.Contains(text, "(lines 1-2 and 4-5 only)") {
		t.Errorf("the owed ranges: %s", text)
	}
}
