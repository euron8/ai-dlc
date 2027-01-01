package hooks

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

// lifeRig is a project with a pipeline under way, a lead's transcript, and the shipped declarations.
type lifeRig struct {
	disk base.FS
	t    *testing.T
	w    base.World
	c    *basetest.Control
	p    Payload
}

// lifeLayouts runs a test in the tree of the distribution and in an installed one.
func lifeLayouts(t *testing.T, f func(t *testing.T, r *lifeRig)) {
	t.Run("distribution", func(t *testing.T) { f(t, newLifeRig(t)) })
	t.Run("installed", func(t *testing.T) { f(t, newLifeRig(t, basetest.Installed())) })
}

func newLifeRig(t *testing.T, opts ...basetest.Option) *lifeRig {
	t.Helper()
	w, c := basetest.World(t, opts...)
	return lifeRigOver(t, w, c)
}

// newLifeRigToChange is newLifeRig for a test that then changes the repository with git itself.
func newLifeRigToChange(t *testing.T, why basetest.WhyChange, opts ...basetest.Option) *lifeRig {
	t.Helper()
	w, c := basetest.WorldToChange(t, why, opts...)
	return lifeRigOver(t, w, c)
}

func lifeRigOver(t *testing.T, w base.World, c *basetest.Control) *lifeRig {
	t.Helper()
	r := &lifeRig{t: t, w: w, c: c, disk: w.FS}
	r.p = Payload{Event: evStop, SessionID: "s-1", TranscriptPath: filepath.Join(t.TempDir(), "s-1.jsonl"), Deadline: w.Now().Add(time.Minute)}
	r.again()
	return r
}

// again is the session at its start, in the same world: a row needs no world of its own.
func (r *lifeRig) again() {
	r.t.Helper()
	r.w.FS, r.p.StopHookActive = r.disk, false
	for _, d := range []string{record.OutputDir(r.w), record.TranscriptSubagentDir(r.p.TranscriptPath)} {
		if err := os.RemoveAll(d); err != nil {
			r.t.Fatal(err)
		}
	}
	shcmdCommitOrigin(r.t, r.w)
	routing, err := record.HandoffRoutingPath(r.w)
	if err != nil {
		r.t.Fatal(err)
	}
	r.put(routing, lifeShipped(r.t, "pause-routing.json"))
	r.put(record.SnapshotPath(r.w), "# S\n\n## Pipeline Position\n- current_step_file: retro.md\n- last_gate_passed: gate-2\n")
	r.lead()
}

// lifeShipped is a schema file of this checkout, from whichever layout the test stands in.
func lifeShipped(t *testing.T, name string) string {
	t.Helper()
	d, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for ; d != filepath.Dir(d); d = filepath.Dir(d) {
		for _, rel := range []string{"core/schemas", ".claude/schemas"} {
			if data, err := os.ReadFile(filepath.Join(d, rel, name)); err == nil {
				return string(data)
			}
		}
	}
	t.Fatal(name + " is in neither layout above the test")
	return ""
}

func (r *lifeRig) put(path, text string) { r.t.Helper(); shcmdCommitPut(r.t, path, text) }

func (r *lifeRig) state(name string) string { return lifeStatePath(r.w, name) }

// read is a file's text, "" when it is not there.
func (r *lifeRig) read(path string) string {
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		r.t.Fatal(err)
	}
	return string(data)
}

func (r *lifeRig) log() string { return r.read(record.HandoffLogPath(r.w)) }

const (
	lifeLeadOpens  = `{"type":"user","message":{"role":"user","content":"<command-message>ai-dlc</command-message>\n<command-name>/ai-dlc</command-name>"}}` + "\n"
	lifeOtherOpens = `{"type":"user","message":{"role":"user","content":"hello"}}` + "\n"
)

func (r *lifeRig) lead(lines ...lifeM) {
	r.t.Helper()
	r.put(r.p.TranscriptPath, lifeLeadOpens+lifeLines(r.t, lines...))
}

func (r *lifeRig) stop() Answer { r.t.Helper(); return lifeContinue(r.w, r.p) }

func (r *lifeRig) pause(text string) { r.put(record.HandoffPauseFlagPath(r.w), text) }

// events is the headings of the flow log, in order.
func (r *lifeRig) events() []string {
	var out []string
	for _, l := range strings.Split(r.log(), "\n") {
		if _, e, ok := strings.Cut(l, "Z -- "); ok && strings.HasPrefix(l, "## 2") {
			out = append(out, e)
		}
	}
	return out
}

// want checks one stop: held or let through, the newest row, and a text the answer must hold.
func (r *lifeRig) want(name string, a Answer, held bool, event, said string) {
	r.t.Helper()
	if (a.Deny != "") != held {
		r.t.Errorf("%s: held %v, want %v\n%.300s\n%s", name, a.Deny != "", held, a.Deny, a.Message)
	}
	last := ""
	if e := r.events(); len(e) > 0 {
		last = e[len(e)-1]
	}
	if last != event {
		r.t.Errorf("%s: the newest row is %q, want %q", name, last, event)
	}
	if !strings.Contains(a.Deny+"\n"+a.Message, said) {
		r.t.Errorf("%s: the answer does not say %q:\n%s\n%s", name, said, a.Deny, a.Message)
	}
	if a.Context != "" || a.Terminal != "" || a.Allow != "" {
		r.t.Errorf("%s: more than a block and a message: %+v", name, a)
	}
}

// lifeSeriesIs gives the live series an answer for the test.
func lifeSeriesIs(t *testing.T, s lifeSeries) {
	t.Helper()
	old := lifeSeriesRead
	basetest.Alone(t)
	t.Cleanup(func() { lifeSeriesRead = old })
	lifeSeriesRead = func(base.World, operConvergeAsk) lifeSeries { return s }
}

// lifeFaultFS refuses one path.
type lifeFaultFS struct {
	base.FS
	at             string
	stat, get, put bool
}

func (f lifeFaultFS) Stat(p string) (base.Info, error) {
	if f.stat && p == f.at {
		return base.Info{}, fs.ErrPermission
	}
	return f.FS.Stat(p)
}

func (f lifeFaultFS) ReadFile(p string) ([]byte, error) {
	if f.get && p == f.at {
		return nil, fs.ErrPermission
	}
	return f.FS.ReadFile(p)
}

func (f lifeFaultFS) WriteFile(p string, b []byte, m uint32) error {
	if f.put && p == f.at {
		return fs.ErrPermission
	}
	return f.FS.WriteFile(p, b, m)
}

func TestLifeContinueHoldsToItsBound(t *testing.T) {
	lifeLayouts(t, func(t *testing.T, r *lifeRig) {
		lifeSeriesIs(t, lifeSeries{})
		r.p.StopHookActive = true // a forced turn weakens nothing
		for i, event := range []string{"BLOCKED (rapid-fire 1/3)", "BLOCKED (rapid-fire 2/3)", "BLOCKED (rapid-fire 3/3)", "BACKOFF", "BLOCKED (rapid-fire 1/3)"} {
			a := r.stop()
			r.want(event, a, event != "BACKOFF", event, "")
			if there := r.read(r.state(lifeStopCountName)) != ""; there != (event != "BACKOFF") {
				t.Errorf("stop %d: the count is kept: %v", i, there)
			}
			r.c.Advance(time.Hour) // with no tool call the spacing does not matter
		}
		text := r.log()
		if !strings.HasPrefix(text, record.HandoffLogHeader) {
			t.Error("the flow log does not open with its legend")
		}
		for _, l := range []string{"- Session: s-1\n", "- Current step: retro.md\n", "- Last gate: gate-2\n", "first block (no previous block recorded)\n", "- Seconds since previous block: 3600\n", "- Tool call since previous block: no\n"} {
			if !strings.Contains(text, l) {
				t.Errorf("no line %q in\n%s", l, text)
			}
		}
	})
}

func TestLifeContinueCap(t *testing.T) {
	r := newLifeRig(t)
	lifeSeriesIs(t, lifeSeries{})
	r.c.SetEnv(lifeStopCapEnv, "1")
	r.want("first", r.stop(), true, "BLOCKED (rapid-fire 1/1)", "")
	r.want("second", r.stop(), false, "BACKOFF", "")
}

func TestLifeContinueReason(t *testing.T) {
	lifeLayouts(t, func(t *testing.T, r *lifeRig) {
		lifeSeriesIs(t, lifeSeries{})
		steps, _ := record.OursPath(r.w, "core/skills/ai-dlc/steps/retro.md")
		r.put(steps, strings.Repeat("x", lifeReadChunk))
		a := r.stop()
		for _, want := range []string{"Current step: retro.md.", "Last gate: gate-2.", shcmdProgram + " " + round.WaitVerb, "touch " + strings.TrimPrefix(record.HandoffPauseFlagPath(r.w), r.w.Root+"/")} {
			if !strings.Contains(a.Deny, want) {
				t.Errorf("the reason does not hold %q", want)
			}
		}
		if strings.Contains(a.Deny, "consecutive `offset`") || strings.Contains(a.Deny, "RULE 11(a) --") || strings.Contains(a.Deny, "HANDOFF") {
			t.Errorf("a paragraph for another case:\n%s", a.Deny)
		}
		if strings.Contains(a.Deny, shcmdExt) {
			t.Errorf("the reason names a script:\n%s", a.Deny)
		}
		r.put(steps, strings.Repeat("x", lifeReadChunk+1))
		r.lead(lifeSay(-1, "Go on?"))
		a = r.stop()
		r.want("long step and a question", a, true, "BLOCKED (rapid-fire 2/3)", "consecutive `offset`")
		if !strings.HasPrefix(a.Deny, "RULE 11(a) --") || !strings.Contains(r.log(), "- Question in prose: yes\n") {
			t.Errorf("the question is not told first or not in the row:\n%.200s", a.Deny)
		}
	})
}

// What the snapshot holds cannot add a line to the row.
func TestLifeContinueRowKeepsItsShape(t *testing.T) {
	r := newLifeRig(t)
	lifeSeriesIs(t, lifeSeries{})
	r.p.SessionID = "s\n## 2030 -- X\x00\xff"
	r.put(record.SnapshotPath(r.w), "## Pipeline Position\n- current_step_file: a\x00\xffb\u00e9\u00a0c\td\n")
	r.stop()
	if e := r.events(); len(e) != 1 {
		t.Errorf("rows %q", e)
	}
	if !strings.Contains(r.log(), "- Session: s ## 2030 -- X ?\n") || strings.ContainsAny(r.log(), "\x00\xff") {
		t.Errorf("the log:\n%q", r.log())
	}
}

func TestLifeContinueLetsGo(t *testing.T) {
	lifeLayouts(t, func(t *testing.T, r *lifeRig) {
		lifeSeriesIs(t, lifeSeries{})
		count := r.state(lifeStopCountName)
		now := r.w.Now().Unix()
		kept := func(name string, want bool) {
			t.Helper()
			if got := r.read(count) != ""; got != want {
				t.Errorf("%s: the count of blocks is kept: %v", name, got)
			}
		}
		again := func() { r.put(count, "1\n1\n\n\n") }

		again()
		r.put(record.LeasePath(r.w), lifeSec(now+30)+" 7")
		r.want("a wait is live", r.stop(), false, "ALLOWED_BY_LIVE_BEAT", "")
		kept("a wait is live", true)
		r.put(record.LeasePath(r.w), lifeSec(now)+" 7")
		r.want("the wait ran out", r.stop(), true, "BLOCKED (rapid-fire 1/3)", "")
		r.put(record.LeasePath(r.w), lifeSec(now+90000)+" 7")
		r.want("a lease a day off", r.stop(), true, "BLOCKED (rapid-fire 2/3)", "")

		r.lead(lifeUse(-60, "u1", "Agent", nil), lifeRes(-59, "u1", lifeAck))
		r.want("a teammate runs", r.stop(), false, "ALLOWED_BY_LIVE_AGENT", "")
		kept("a teammate runs", true)
		if !strings.Contains(r.log(), "Background agent u1 launched 60s ago") {
			t.Errorf("the row:\n%s", r.log())
		}
		if err := record.SpawnStoppedAppend(r.w, record.SpawnStoppedRow{ToolUseID: "u1"}); err != nil {
			t.Fatal(err)
		}
		r.want("the ledger says it stopped", r.stop(), true, "BLOCKED (rapid-fire 3/3)", "")

		r.lead(lifeUse(-9, "u2", "Bash", lifeM{"command": "git push"}), lifeRes(-9, "u2", lifeM{"backgroundTaskId": "b1"}))
		r.want("a push runs", r.stop(), false, "ALLOWED_BY_LIVE_AGENT", "")

		r.lead()
		r.put(r.p.TranscriptPath, lifeOtherOpens)
		again()
		r.want("no lead's session", r.stop(), false, "ALLOWED_NOT_AIDLC_SESSION", "")
		kept("no lead's session", true)
		r.lead()

		again()
		r.pause("")
		r.want("paused", r.stop(), false, "ALLOWED_BY_PAUSE", "")
		kept("paused", false)
		r.lead(lifeSay(-1, "Go on?"))
		r.want("paused on a question", r.stop(), false, "PAUSE_QUESTION_IN_PROSE", "the last line of the reply above is a question")
		if err := os.Remove(record.HandoffPauseFlagPath(r.w)); err != nil {
			t.Fatal(err)
		}

		again()
		rows := len(r.events())
		if err := os.Remove(record.SnapshotPath(r.w)); err != nil {
			t.Fatal(err)
		}
		if a := r.stop(); a.Deny != "" || a.Message != "" || len(r.events()) != rows {
			t.Errorf("no snapshot: %+v, %d rows", a, len(r.events())-rows)
		}
		kept("no snapshot", false)
	})
}

func lifeSec(n int64) string { return strconv.FormatInt(n, 10) }

func TestLifeContinueQueuedNotice(t *testing.T) {
	r := newLifeRig(t)
	lifeSeriesIs(t, lifeSeries{})
	o, err := record.StatefileOriginRead(r.w)
	if err != nil {
		t.Fatal(err)
	}
	tag, _ := o.NotificationTag()
	notice := strings.ReplaceAll(lifeNotice("a1", "u1"), "note>", strings.TrimPrefix(tag, "<")+">")
	r.lead(lifeUse(-60, "u1", "Agent", nil), lifeRes(-59, "u1", lifeAck), lifeQueue(-5, "enqueue", notice))
	r.want("a notice waits", r.stop(), false, "ALLOWED_BY_LIVE_AGENT", "")
	if !strings.Contains(r.log(), "Queued task-notification q:a1 5s old") {
		t.Errorf("the row:\n%s", r.log())
	}
}

func TestLifeContinueUnreadable(t *testing.T) {
	r := newLifeRig(t)
	lifeSeriesIs(t, lifeSeries{})
	whole := r.w.FS
	for _, path := range []string{record.HandoffPauseFlagPath(r.w), record.SnapshotPath(r.w)} {
		r.w.FS = lifeFaultFS{FS: whole, at: path, stat: true}
		r.p.StopHookActive = false
		r.want(path, r.stop(), true, "BLOCKED (state unreadable)", "cannot be read")
		r.p.StopHookActive = true
		if path == record.SnapshotPath(r.w) {
			r.want(path+", forced turn", r.stop(), false, "ALLOWED_STATE_UNREADABLE", "cannot be read")
			continue
		}
		r.want(path+", forced turn", r.stop(), true, "BLOCKED (rapid-fire 1/3)", "cannot be read")
	}
	r.w.FS = whole
	_ = whole.Remove(r.state(lifeStopCountName))
	r.p.StopHookActive = false

	for _, c := range []struct{ name, path, said string }{
		{"transcript", r.p.TranscriptPath, "transcript could not be read"},
		{"lease", record.LeasePath(r.w), "wait lease could not be read"},
		{"decisions", record.DecPendingPaths(r.w)[0], "whether one is due was not judged"},
		{"count", r.state(lifeStopCountName), "count of blocks in a row cannot be read"},
		{"stopped teammates", record.SpawnStoppedPath(r.w), "ledger of stopped teammates cannot be read"},
		{"armed record", r.state(lifeArmedName), "whether a handoff was asked for earlier"},
		{"series mark", r.state(lifeSeriesMarkName), "mark of the last series stop cannot be read"},
		{"snapshot's text", record.SnapshotPath(r.w), "the reason names no step"},
	} {
		if r.read(c.path) == "" {
			r.put(c.path, "")
		}
		r.w.FS = lifeFaultFS{FS: whole, at: c.path, get: true}
		if err := whole.Remove(r.state(lifeStopCountName)); err != nil {
			r.put(r.state(lifeStopCountName), "")
			if c.name != "count" {
				_ = whole.Remove(r.state(lifeStopCountName))
			}
		}
		if c.name == "count" {
			r.put(c.path, "1\n9\n\n\n")
		}
		r.want(c.name, r.stop(), true, "BLOCKED (rapid-fire 1/3)", c.said)
	}
	r.w.FS = whole

	for _, name := range []string{"harness-origin.json", "pause-routing.json"} {
		p, _ := record.OursPath(r.w, "core/schemas/"+name)
		text := r.read(p)
		r.put(p, "{")
		_ = whole.Remove(r.state(lifeStopCountName))
		r.lead(lifeUser(-3, "words"))
		r.want(name, r.stop(), true, "BLOCKED (rapid-fire 1/3)", "a handoff was asked for is not known")
		r.put(p, text)
	}

	r.p.TranscriptPath = ""
	r.want("no transcript named", r.stop(), true, "BLOCKED (rapid-fire 2/3)", "the harness named none")
}

// Only a regular file is a pause. What else stands there cannot be read as one: held once, and then the wait, the
// job and the bounded block decide as they do with no flag.
func TestLifeContinueFlagIsNoFile(t *testing.T) {
	for name, stand := range map[string]func(path string) error{
		"a directory":           func(p string) error { return os.Mkdir(p, 0o755) },
		"a link to a directory": func(p string) error { return os.Symlink(filepath.Dir(p), p) },
		"a link to itself":      func(p string) error { return os.Symlink(p, p) },
	} {
		t.Run(name, func(t *testing.T) {
			r := newLifeRig(t)
			lifeSeriesIs(t, lifeSeries{})
			if err := stand(record.HandoffPauseFlagPath(r.w)); err != nil {
				t.Fatal(err)
			}
			held, last := "", ""
			for i := 0; i < 10; i++ {
				a := r.stop()
				held += map[bool]string{true: "H", false: "-"}[a.Deny != ""]
				if last = a.Deny + a.Message; !strings.Contains(last, "pause flag cannot be read") {
					t.Errorf("stop %d does not say so: %s", i+1, last)
				}
				r.p.StopHookActive = true
			}
			if held != "HHHH-HHH-H" {
				t.Errorf("ten stops: %s", held)
			}
			r.put(record.LeasePath(r.w), lifeSec(r.w.Now().Unix()+30)+" 7")
			r.want("waiting", r.stop(), false, "ALLOWED_BY_LIVE_BEAT", "pause flag cannot be read")
			_ = r.w.FS.Remove(record.LeasePath(r.w))
			r.lead(lifeUse(-60, "u1", "Agent", nil), lifeRes(-59, "u1", lifeAck))
			r.want("a job", r.stop(), false, "ALLOWED_BY_LIVE_AGENT", "pause flag cannot be read")
		})
	}
	r := newLifeRig(t)
	lifeSeriesIs(t, lifeSeries{})
	r.put(r.state("x.flag"), "")
	if err := os.Symlink(r.state("x.flag"), record.HandoffPauseFlagPath(r.w)); err != nil {
		t.Fatal(err)
	}
	r.want("a link to a file", r.stop(), false, "ALLOWED_BY_PAUSE", "")
}

// With the mark or the count refused, the first stop is held and a forced turn is let go, and each says so.
func TestLifeContinueKeepsNoRecord(t *testing.T) {
	for _, state := range []string{"", "STALLED", lifeSeriesUnfilled} {
		r := newLifeRig(t)
		name, said := lifeStopCountName, "count of blocks in a row could not be written"
		s := lifeSeries{}
		if state != "" {
			name, said = lifeSeriesMarkName, "mark of this series stop could not be written"
			s = lifeSeries{Exit: 1, State: state, Pass: "p4.md", Series: "a", Said: "words"}
			r.put(r.state(name), "STALLED\tp3.md\n")
		}
		lifeSeriesIs(t, s)
		r.w.FS = lifeFaultFS{FS: r.w.FS, at: r.state(name), put: true}
		event := map[bool]string{true: "BLOCKED (rapid-fire 1/3)", false: "ADVERSARIAL_STOP"}[state == ""]
		r.want(state+" first", r.stop(), true, event, said)
		if err := r.w.FS.Remove(record.HandoffPauseFlagPath(r.w)); err != nil && !base.NothingThere(err) {
			t.Fatal(err)
		}
		r.p.StopHookActive = true
		for i := 0; i < 3; i++ {
			a := r.stop()
			r.want(state+" forced", a, false, "ALLOWED_STATE_UNWRITTEN", said)
			if !strings.Contains(a.Message, "let through") || !strings.Contains(a.Message, state) {
				t.Errorf("%q: the message: %s", state, a.Message)
			}
		}
		if up, err := record.HandoffPaused(r.w); up || err != nil {
			t.Errorf("%q: a stop let through raised a pause: %v %v", state, up, err)
		}
	}
}

func TestLifeContinueWritesThatFail(t *testing.T) {
	r := newLifeRig(t)
	lifeSeriesIs(t, lifeSeries{})
	whole := r.w.FS
	r.w.FS = lifeFaultFS{FS: whole, at: r.state(lifeStopCountName), put: true}
	r.want("count", r.stop(), true, "BLOCKED (rapid-fire 1/3)", "count of blocks in a row could not be written")
	r.w.FS = whole

	// No log yet and too little time to start one: the answer stands, and no file is made.
	log := record.HandoffLogPath(r.w)
	if err := os.Remove(log); err != nil {
		t.Fatal(err)
	}
	r.p.Deadline = r.w.Now().Add(lifeStopRoom - time.Second)
	if a := r.stop(); a.Deny == "" || !strings.Contains(a.Message, "no row in it") || r.log() != "" {
		t.Errorf("a late stop: %+v, log %q", a, r.log())
	}
	r.p.Deadline = r.w.Now().Add(lifeStopRoom)
	r.want("time enough", r.stop(), true, "BLOCKED (rapid-fire 2/3)", "")
	r.p.Deadline = r.w.Now().Add(time.Second)
	r.want("the log is there", r.stop(), true, "BLOCKED (rapid-fire 3/3)", "")
}

func TestLifeContinueSeries(t *testing.T) {
	lifeLayouts(t, func(t *testing.T, r *lifeRig) {
		mark, flag := r.state(lifeSeriesMarkName), record.HandoffPauseFlagPath(r.w)
		stop := lifeSeries{Exit: 1, State: "ZSTOP", Pass: "/x/s1/a-p4.md", Series: "/x/s1/a", Said: "what the rule says"}
		lifeSeriesIs(t, stop)
		r.p.StopHookActive = true
		a := r.stop()
		r.want("a stop", a, true, "ADVERSARIAL_STOP", "what the rule says")
		if !strings.Contains(a.Deny, "ZSTOP at `a-p4.md`") || strings.Contains(a.Deny, shcmdExt) {
			t.Errorf("the reason:\n%s", a.Deny)
		}
		if r.read(mark) != "ZSTOP\t/x/s1/a-p4.md\n" || r.read(flag) != "ZSTOP: a-p4.md\n" {
			t.Errorf("mark %q, flag %q", r.read(mark), r.read(flag))
		}
		r.want("told once", r.stop(), false, "ALLOWED_BY_PAUSE", "")
		// The mark was lost and the flag still holds this stop's line.
		if err := os.Remove(mark); err != nil {
			t.Fatal(err)
		}
		r.want("told once, the mark lost", r.stop(), false, "ALLOWED_BY_PAUSE", "")

		// A new pass is a new stop, and the operator's pause is not written over.
		r.pause("mine\n")
		r.put(mark, "ZSTOP\t/x/s1/a-p4.md\n")
		stop.Pass = "/x/s1/a-p5.md"
		lifeSeriesIs(t, stop)
		r.want("a new pass", r.stop(), true, "ADVERSARIAL_STOP", "left as it is")
		if r.read(flag) != "mine\n" || r.read(mark) != "ZSTOP\t/x/s1/a-p5.md\n" {
			t.Errorf("mark %q, flag %q", r.read(mark), r.read(flag))
		}

		// The words that name a stop, and one that names none this check knows.
		const noWord = "carries no description of that state"
		for _, c := range []struct {
			state  string
			paused bool
			said   string
		}{{"STALLED", true, "the pipeline is PAUSED until"}, {"PARKED", true, noWord}, {"stalled", true, noWord}, {"STALLED ", true, noWord},
			{"STALLED\u00a0", true, noWord}, {"UNFILLED", false, "NO OPERATOR DECISION IS OWED"}, {"unfilled", true, noWord}} {
			if err := os.Remove(flag); err != nil && !errors.Is(err, fs.ErrNotExist) {
				t.Fatal(err)
			}
			for _, exit := range []int{1, 0, 2} {
				if err := os.Remove(mark); err != nil && !errors.Is(err, fs.ErrNotExist) {
					t.Fatal(err)
				}
				_ = os.Remove(flag)
				lifeSeriesIs(t, lifeSeries{Exit: exit, State: c.state, Pass: "/x/s1/b-p4.md", Said: "words"})
				a := r.stop()
				r.want(c.state, a, true, "ADVERSARIAL_STOP", c.said)
				if strings.Contains(a.Deny, noWord) != (c.said == noWord) {
					t.Errorf("%q: known or not:\n%s", c.state, a.Deny)
				}
				if up, err := record.HandoffPaused(r.w); err != nil || up != c.paused {
					t.Errorf("%q, exit %d: paused %v, %v", c.state, exit, up, err)
				}
				if a := r.stop(); strings.Contains(a.Deny, "RULE 8") {
					t.Errorf("%q, exit %d: told twice", c.state, exit)
				}
			}
		}
		r.pause("mine\n")

		// The mark goes on a word that permits another pass, and on nothing less.
		r.put(mark, "ZSTOP\t/x/s1/a-p5.md\n")
		for _, c := range []struct {
			name string
			s    lifeSeries
			kept bool
		}{{"no series", lifeSeries{}, true}, {"no state", lifeSeries{Exit: 1}, true}, {"could not run", lifeSeries{Exit: 2}, true}, {"goes on, exit 1", lifeSeries{Exit: 1, State: "ZON", GoOn: true}, false}} {
			lifeSeriesIs(t, c.s)
			r.stop()
			if got := r.read(mark) != ""; got != c.kept {
				t.Errorf("%s: the mark is kept: %v", c.name, got)
			}
		}

		// A pause that cannot be read is not written over, and the answer says that nothing was raised.
		lifeSeriesIs(t, stop)
		whole := r.w.FS
		r.w.FS = lifeFaultFS{FS: whole, at: flag, stat: true}
		r.want("flag unreadable", r.stop(), true, "ADVERSARIAL_STOP", "could NOT be raised")
		if r.read(flag) != "mine\n" {
			t.Errorf("flag %q", r.read(flag))
		}
	})
}

// A series that could not be judged excuses nothing and stops nothing: the next rung decides, and each reason is
// recorded once.
func TestLifeContinueSeriesUnjudged(t *testing.T) {
	r := newLifeRig(t)
	const event = "ADVERSARIAL_STATE_UNADJUDICABLE"
	rows := func(kind string) (n int) {
		for _, e := range r.events() {
			if e == kind {
				n++
			}
		}
		return n
	}
	for _, c := range []struct {
		name string
		s    lifeSeries
		said string
		rows int
	}{
		{"no series, no word", lifeSeries{}, "", 0},
		{"no state", lifeSeries{Exit: 1, Outcome: "o", Series: "x/a", Said: "first\nsecond"}, "not judged (o: first)", 1},
		{"the same again", lifeSeries{Exit: 1, Outcome: "o", Series: "x/a", Said: "first\nthird"}, "", 1},
		{"a series with no pass", lifeSeries{Outcome: round.ConvOutcomeNoSeries, Series: "x/b", Said: "none"}, "not judged (no-series: none)", 2},
		{"a sprint with no pass", lifeSeries{Outcome: round.ConvOutcomeNoSeries}, "", 3},
		{"could not run", lifeSeries{Exit: 2, Outcome: "w", Said: "why"}, "not judged (w: why)", 4},
		{"goes on", lifeSeries{State: round.ConvStateContinue, GoOn: true, Outcome: "o"}, "", 4},
	} {
		lifeSeriesIs(t, c.s)
		_ = r.w.FS.Remove(r.state(lifeStopCountName))
		a := r.stop()
		r.want(c.name, a, true, "BLOCKED (rapid-fire 1/3)", c.said)
		if (a.Message != "") != (c.said != "") || rows(event) != c.rows {
			t.Errorf("%s: message %q, %d rows, want %d", c.name, a.Message, rows(event), c.rows)
		}
	}
	for _, l := range []string{
		record.OperUnadjLine("x/a", "o", "first"),
		record.OperUnadjLine("<none>", round.ConvOutcomeNoSeries, "the declared sprint has no adversarial pass yet"),
		record.OperUnadjLine("<none>", "w", "why"),
	} {
		if strings.Count(r.log(), l) != 1 {
			t.Errorf("%q is not there once:\n%s", l, r.log())
		}
	}
	if up, err := record.HandoffPaused(r.w); up || err != nil {
		t.Errorf("a pause was raised: %v %v", up, err)
	}
	// A session that is no lead's is not asked about.
	asked := 0
	old := lifeSeriesRead
	basetest.Alone(t)
	t.Cleanup(func() { lifeSeriesRead = old })
	var got operConvergeAsk
	lifeSeriesRead = func(_ base.World, ask operConvergeAsk) lifeSeries { asked, got = asked+1, ask; return lifeSeries{} }
	r.put(r.p.TranscriptPath, lifeOtherOpens)
	r.stop()
	if asked != 0 {
		t.Error("the series was judged for another session")
	}
	// The rule is handed the transcript and less time than the hook has.
	r.lead()
	r.stop()
	dir := filepath.Dir(r.p.TranscriptPath) + "/"
	if want := (operConvergeAsk{Planning: record.OutputPath(r.w, "planning-artifacts"), Transcript: r.p.TranscriptPath, TranscriptDir: dir, Deadline: r.p.Deadline.Add(-lifeStopRoom)}); got != want {
		t.Errorf("asked %+v, want %+v", got, want)
	}
	if err := os.Remove(r.p.TranscriptPath); err != nil {
		t.Fatal(err)
	}
	r.p.Deadline = time.Time{}
	r.stop()
	if got.Transcript != "" || got.TranscriptDir != dir || !got.Deadline.IsZero() {
		t.Errorf("no transcript, no deadline: asked %+v", got)
	}
}

// The rule itself, through the one way to it: a stop, a pass that cannot be judged, a rule that panics.
func TestLifeSeriesLive(t *testing.T) {
	w, _ := basetest.World(t)
	old := operConverge
	t.Cleanup(func() { operConverge = old })
	answer := func(exit int, kv ...string) base.Result {
		v := map[string]string{}
		for i := 0; i < len(kv); i += 2 {
			v[kv[i]] = kv[i+1]
		}
		return base.Result{Exit: exit, Values: v}
	}
	st, ps := round.ConvValueState, round.ConvValuePass
	for _, c := range []struct {
		name string
		res  base.Result
		want lifeSeries
		said string
	}{
		{"goes on", answer(0, st, round.ConvStateContinue, ps, "/x/a-p2.md"), lifeSeries{State: round.ConvStateContinue, GoOn: true, Pass: "/x/a-p2.md", Series: "/x/a"}, ""},
		{"stalled", answer(1, st, round.ConvStateStalled, ps, "/x/a-p4.md"), lifeSeries{Exit: 1, State: round.ConvStateStalled, Pass: "/x/a-p4.md", Series: "/x/a"}, "it is STALLED"},
		{"unfilled", answer(1, st, round.ConvStateUnfilled, ps, "/x/a-p4.md", round.ConvValueFix, "do this"), lifeSeries{Exit: 1, State: round.ConvStateUnfilled, Pass: "/x/a-p4.md", Series: "/x/a"}, "do this"},
		{"unfilled, another arm unjudged", answer(1, st, round.ConvStateUnfilled, ps, "/x/a-p4.md", round.ConvValueUnjudged, "H\tgit"), lifeSeries{Exit: 1, State: round.ConvStateUnfilled, Pass: "/x/a-p4.md", Series: "/x/a"}, "named no fix"},
		{"unfilled, no fix", answer(1, st, round.ConvStateUnfilled, ps, "/x/a-p4.md"), lifeSeries{Exit: 1, State: round.ConvStateUnfilled, Pass: "/x/a-p4.md", Series: "/x/a"}, "named no fix"},
		{"stalled, something unread", answer(1, st, round.ConvStateStalled, ps, "/x/a-p4.md", round.ConvValueUnjudged, "READ\tunreadable\nH\tgit"), lifeSeries{Exit: 1, State: round.ConvStateStalled, Pass: "/x/a-p4.md", Series: "/x/a", Again: operAckConfirm("/x/a")}, "it is STALLED"},
		{"a stop a later pass ran past", answer(1, st, round.ConvStateCapped, ps, "/x/a-p4.md", round.ConvValueEarlier, "/x/a-p3.md", round.ConvValueAfter, "/x/a-p4.md"), lifeSeries{Exit: 1, State: round.ConvStateCapped, Pass: "/x/a-p3.md", Past: "/x/a-p4.md", Series: "/x/a"}, "`a-p3.md` CAPPED the series"},
		{"a word nobody knows", answer(1, st, "ZSTOP", ps, "/x/a-p4.md"), lifeSeries{Exit: 1, State: "ZSTOP", Pass: "/x/a-p4.md", Series: "/x/a"}, ""},
		{"no pass", answer(0, round.ConvValueOutcome, round.ConvOutcomeNoSeries), lifeSeries{Outcome: round.ConvOutcomeNoSeries, Series: "/x/a"}, ""},
	} {
		operConverge = func(base.World, operConvergeAsk) (string, base.Result) { return "/x/a", c.res }
		got := lifeSeriesLive(w, operConvergeAsk{})
		if !strings.Contains(got.Said, c.said) || strings.Contains(got.Said, "~{") {
			t.Errorf("%s: said %q", c.name, got.Said)
		}
		if got.Said = ""; got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
	// What cut the reading short is said; the command, the clock and the way they end are injected.
	c, unread := basetest.Start, "READ\tunreadable"
	for _, x := range []struct {
		name, unjudged string
		err            error
		late           bool
		cut            string
	}{
		{"cut off", unread, base.ErrTimeout, false, "git was cut off before it answered"},
		{"cut off, and late", unread, base.ErrTimeout, true, "git was cut off before it answered"},
		{"failed", unread, errors.New("x"), false, ""}, {"late", unread, nil, true, "the time for this check ran out"},
		{"cut off, and all was read", "", base.ErrTimeout, true, ""},
	} {
		now := c
		w.Now = func() time.Time { return now }
		w.Run = func(base.Cmd) base.Out { return base.Out{Err: x.err} }
		operConverge = func(w base.World, _ operConvergeAsk) (string, base.Result) {
			w.Run(base.Cmd{Argv: []string{"/usr/bin/git", "log"}})
			if x.late {
				now = c.Add(time.Minute)
			}
			return "/x/a", answer(1, st, round.ConvStateCapped, ps, "/x/a-p4.md", round.ConvValueUnjudged, x.unjudged)
		}
		if got := lifeSeriesLive(w, operConvergeAsk{Deadline: c.Add(time.Minute)}); got.Cut != x.cut || (got.Again != "") != (x.unjudged != "") {
			t.Errorf("%s: %+v", x.name, got)
		}
	}
	operConverge = func(base.World, operConvergeAsk) (string, base.Result) { panic("x") }
	if got := lifeSeriesLive(w, operConvergeAsk{}); got.Exit != 2 || got.State != "" || !strings.Contains(got.Said, "stopped: x") {
		t.Errorf("a rule that panics: %+v", got)
	}
}

// A stop found with something unread says so first, with the way out: the pause is named only when this stop raised it.
func TestLifeContinueSeriesUnread(t *testing.T) {
	const clear, only = "Clear the pause flag (", "the only thing wrong with it"
	for _, c := range []struct {
		state, outcome, again string
		paused, clears        bool
	}{
		{"STALLED", "", "ask it", false, true}, {"STALLED", "", "ask it", true, false}, {"STALLED", "", "", false, false},
		{"ZSTOP", "", "ask it", false, true}, {lifeSeriesUnfilled, "", "ask it", false, false}, {lifeSeriesUnfilled, "", "", false, false},
		{lifeSeriesUnfilled, round.ConvOutcomeUnadjudicable, "ask it", false, false},
	} {
		r := newLifeRig(t)
		if c.paused {
			r.pause("")
		}
		cut := map[bool]string{true: "git was cut off", false: ""}[c.state == "ZSTOP"]
		lifeSeriesIs(t, lifeSeries{Exit: 1, State: c.state, Outcome: c.outcome, Pass: "/x/a-p4.md", Said: "words", Again: c.again, Cut: cut})
		a := r.stop()
		if says := "Not everything was read: git was cut off"; strings.Contains(a.Deny, says) != (cut != "") || strings.Contains(r.log(), "could not read: git was cut off") != (cut != "") {
			t.Errorf("%+v: the cut:\n%s\n%s", c, a.Deny, r.log())
		}
		r.want(c.state, a, true, "ADVERSARIAL_STOP", "words")
		first := strings.Index(a.Deny, "run `ask it`")
		if (first >= 0) != (c.again != "") || first > strings.Index(a.Deny, "words") || strings.Contains(a.Deny, clear) != c.clears {
			t.Errorf("%+v:\n%s", c, a.Deny)
		}
		if strings.Contains(a.Deny, "answers the state above, or none, do what is said below") != (c.again != "") || strings.Contains(a.Deny, "raised, unless the operator has paused since") != c.clears {
			t.Errorf("%+v: what the second run may answer, or whose pause it is:\n%s", c, a.Deny)
		}
		for word := range operConvergeGoes {
			goes, _, _ := strings.Cut(a.Deny, " go on with the pipeline: nothing is stopped. On any other state end the turn")
			if c.again != "" && (goes == a.Deny || !strings.Contains(goes[strings.LastIndex(goes, ". On "):], word)) {
				t.Errorf("%+v: %s is not named as no stop:\n%s", c, word, a.Deny)
			}
		}
		if strings.Contains(a.Deny, only) != (c.state == lifeSeriesUnfilled && c.outcome == "" && c.again == "") {
			t.Errorf("%+v: the only thing wrong:\n%s", c, a.Deny)
		}
		if strings.Contains(r.log(), "found with something the rule could not read") != (c.again != "") {
			t.Errorf("%+v: the row:\n%s", c, r.log())
		}
	}
}

// A pass that cannot be judged is told as one, not as a record that waits to be filled in.
func TestLifeContinueUnfilled(t *testing.T) {
	for outcome, said := range map[string][2]string{
		"":                             {"RESOLUTION RECORD IS NOT FILLED IN", "after-state is not filled"},
		round.ConvOutcomeUnadjudicable: {"PASS CANNOT BE JUDGED AS WRITTEN", "pass cannot be judged as written; no pause raised"},
	} {
		r := newLifeRig(t)
		lifeSeriesIs(t, lifeSeries{Exit: 1, State: lifeSeriesUnfilled, Outcome: outcome, Pass: "/x/a-p4.md", Said: "words"})
		a := r.stop()
		r.want(outcome, a, true, "ADVERSARIAL_STOP", said[0])
		if !strings.Contains(r.log(), said[1]) {
			t.Errorf("%q: the row:\n%s", outcome, r.log())
		}
	}
	// A pass that owes its artifact_sha is told as that, in the row too.
	r := newLifeRig(t)
	lifeSeriesIs(t, lifeSeries{Exit: 1, State: lifeSeriesUnfilled, Owes: true, Pass: "/x/a-p4.md", Series: "/x/a", Said: "words"})
	r.want("owes", r.stop(), true, "ADVERSARIAL_STOP", "REVIEW PASS DOES NOT NAME THE BYTES IT REVIEWED")
	if log := r.log(); !strings.Contains(log, "a pass that a resolution record rests on names no artifact_sha; no pause raised (Rule 8). "+strings.TrimSuffix(lifeOwesWords("/x/a"), ".")) || strings.Contains(log, "after-state is not filled") {
		t.Errorf("owes: the row:\n%s", log)
	}
	// At another stop too no pause is raised, which would hold the edit; and with the sha put in the same stop is given once more, as what it is.
	for _, state := range []string{round.ConvStateCeiling, round.ConvStateDivergent} {
		r := newLifeRig(t)
		stop := lifeSeries{Exit: 1, State: state, Owes: true, Pass: "/x/a-p4.md", Series: "/x/a", Said: "words"}
		lifeSeriesIs(t, stop)
		r.want("owes, "+state, r.stop(), true, "ADVERSARIAL_STOP", "REVIEW PASS DOES NOT NAME THE BYTES IT REVIEWED ("+state)
		if log := r.log(); !strings.Contains(log, "no pause raised (Rule 8)") || strings.Contains(log, "pipeline paused (Rule 8)") {
			t.Errorf("owes, %s: the row:\n%s", state, log)
		}
		stop.Owes = false
		lifeSeriesIs(t, stop)
		r.want("the sha put in, still "+state, r.stop(), true, "ADVERSARIAL_STOP", "HAS STOPPED")
	}
}

func TestLifeContinueDue(t *testing.T) {
	lifeLayouts(t, func(t *testing.T, r *lifeRig) {
		lifeSeriesIs(t, lifeSeries{})
		r.put(record.DecPendingPaths(r.w)[0], lifeEntryText("##", "DP-1-1", "2030-01-02T03:00Z")+lifeEntryText("###", "DP-1-2", "2030-01-02T03:00:00.5Z"))
		a := r.stop()
		r.want("due", a, true, "TIMED_DECISION_DUE", "DP-1-1, DP-1-2")
		if strings.Contains(a.Deny, shcmdExt) || !strings.Contains(a.Deny, record.DecProceedVerb) {
			t.Errorf("the reason:\n%s", a.Deny)
		}
		r.p.StopHookActive = true
		r.want("forced turn", r.stop(), true, "BLOCKED (rapid-fire 1/3)", "")
		r.p.StopHookActive = false
		r.pause("ZSTOP: a-p4.md\n")
		r.want("paused", r.stop(), false, "ALLOWED_BY_PAUSE", "DP-1-1, DP-1-2 (docs/escalations/pending.md) has passed")
		// The flag's own words and the log say whose pause it is.
		r.pause("STALLED: a-p4.md\n")
		r.want("a series stop's words, no row of one", r.stop(), false, "ALLOWED_BY_PAUSE", "has passed")
		row := func(kind, at string) string { return "## " + at + " -- " + kind + "\n- Session: s-1\n\n" }
		stop := row("ADVERSARIAL_STOP", "2030-01-02T02:00:00Z")
		for _, c := range []struct {
			name, flag, log string
			held            bool
		}{
			{"the series stop's", "STALLED: a-p4.md\n", stop, true},
			{"the operator paused before it", "STALLED: a-p4.md\n", row(record.OperKindPause, "2030-01-02T01:59:59Z") + stop, true},
			{"in the same second", "STALLED: a-p4.md\n", stop + row(record.OperKindPause, "2030-01-02T02:00:00Z"), true},
			{"the operator paused after it", "STALLED: a-p4.md\n", stop + row(record.OperKindPause, "2030-01-02T02:00:01Z"), false},
			{"another word", "PARKED: a-p4.md\n", stop, false},
			{"no pass", "STALLED: \n", stop, false},
			{"nothing in it", "", stop, false},
		} {
			r.pause(c.flag)
			r.put(record.HandoffLogPath(r.w), record.HandoffLogHeader+c.log)
			r.want(c.name, r.stop(), c.held, map[bool]string{true: "TIMED_DECISION_DUE", false: "ALLOWED_BY_PAUSE"}[c.held], "")
		}
		r.pause("STALLED: a-p4.md\n")
		r.put(record.HandoffLogPath(r.w), record.HandoffLogHeader+stop)
		r.p.StopHookActive = true
		r.want("held once", r.stop(), false, "ALLOWED_BY_PAUSE", "")
		r.p.StopHookActive = false
		whole := r.w.FS
		r.w.FS = lifeFaultFS{FS: whole, at: record.HandoffLogPath(r.w), get: true}
		if a := r.stop(); a.Deny != "" || !strings.Contains(a.Message, "whose pause it is was not judged") {
			t.Errorf("the log cannot be read: %+v", a)
		}
		r.w.FS = whole
	})
}

// The live file is judged by itself: an archive that cannot be read takes away its own entries, and that is said.
func TestLifeContinueDueArchive(t *testing.T) {
	const past = "2030-01-02T03:00Z"
	for _, fault := range []string{"stat", "get"} {
		r := newLifeRig(t)
		lifeSeriesIs(t, lifeSeries{})
		files := record.DecPendingPaths(r.w)
		r.put(record.LeasePath(r.w), lifeSec(r.w.Now().Unix()+30)+" 7")
		r.put(files[0], lifeEntryText("##", "DP-1-1", past))
		r.put(files[1], lifeEntryText("##", "DP-1-2", past))
		whole := r.w.FS
		r.w.FS = lifeFaultFS{FS: whole, at: files[1], stat: fault == "stat", get: fault == "get"}
		a := r.stop()
		r.want(fault, a, true, "TIMED_DECISION_DUE", "DP-1-1 (docs/escalations/pending.md)")
		if !strings.Contains(a.Message, "archive of timed decisions could not be read") || strings.Contains(a.Deny, "DP-1-2") {
			t.Errorf("%s: %q\n%q", fault, a.Deny, a.Message)
		}
		r.put(files[0], "")
		r.want(fault+", nothing due in the live file", r.stop(), false, "ALLOWED_BY_LIVE_BEAT", "archive of timed decisions could not be read")
		r.w.FS = whole
		r.want("only in the archive", r.stop(), true, "TIMED_DECISION_DUE", "DP-1-2 (docs/escalations/pending-archive.md)")
		r.put(files[0], lifeEntryText("##", "DP-1-1", past)+lifeEntryText("##", "DP-1-3", past))
		r.want("in both", r.stop(), true, "TIMED_DECISION_DUE", "DP-1-1, DP-1-3 (docs/escalations/pending.md), DP-1-2 (docs/escalations/pending-archive.md)")
	}
}

// The check's own writes stay in the state directory.
func TestLifeContinueWritesOnlyState(t *testing.T) {
	r := newLifeRig(t)
	lifeSeriesIs(t, lifeSeries{Exit: 1, State: "ZSTOP", Pass: "p4.md"})
	before := lifeTreeNames(t, r.w.Root, record.OutputDir(r.w))
	r.stop()
	lifeSeriesIs(t, lifeSeries{})
	r.stop()
	if after := lifeTreeNames(t, r.w.Root, record.OutputDir(r.w)); after != before {
		t.Errorf("before:\n%s\nafter:\n%s", before, after)
	}
}

func lifeTreeNames(t *testing.T, root, but string) string {
	t.Helper()
	var out strings.Builder
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == but || d.Name() == ".git" {
			return filepath.SkipDir
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		out.WriteString(p + " " + info.ModTime().String() + "\n")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestLifeContinueIsAttached(t *testing.T) {
	for _, s := range FrameUnattached() {
		if strings.Contains(s, "continue") || strings.Contains(s, "driver-signal") {
			t.Errorf("not attached: %s", s)
		}
	}
}

// A teammate bound to a role is judged with the files beside the transcript; one with no role is not.
func TestLifeContinueBoundTeammate(t *testing.T) {
	r := newLifeRig(t)
	lifeSeriesIs(t, lifeSeries{})
	launch := []lifeM{lifeUse(-60, "u1", "Agent", nil), lifeRes(-59, "u1", lifeAck)}
	r.lead(launch...)
	if err := record.SpawnAppend(r.w, record.SpawnRow{V: 1, ToolUseID: "u7", Role: "dev"}); err != nil {
		t.Fatal(err)
	}
	r.want("no role", r.stop(), false, "ALLOWED_BY_LIVE_AGENT", "")
	if err := record.SpawnAppend(r.w, record.SpawnRow{V: 1, ToolUseID: "u1", Role: "dev"}); err != nil {
		t.Fatal(err)
	}
	r.want("no directory of teammates, so not known", r.stop(), false, "ALLOWED_BY_LIVE_AGENT", "")
	r.put(record.TranscriptSubagentMetaPath(r.p.TranscriptPath, "a7"), `{"toolUseId":"u7"}`)
	r.want("it never started", r.stop(), true, "BLOCKED (rapid-fire 1/3)", "")
	r.put(record.TranscriptSubagentMetaPath(r.p.TranscriptPath, "a1"), `{"toolUseId":"u1"}`)
	r.want("live", r.stop(), false, "ALLOWED_BY_LIVE_AGENT", "")
	whole := r.w.FS
	r.w.FS = lifeFaultFS{FS: whole, at: record.SpawnLedgerPath(r.w), get: true}
	r.want("the spawn ledger is unreadable", r.stop(), false, "ALLOWED_BY_LIVE_AGENT", "")
	r.w.FS = whole
	if err := record.SpawnStoppedAppend(r.w, record.SpawnStoppedRow{ToolUseID: "u1"}); err != nil {
		t.Fatal(err)
	}
	r.want("it stopped", r.stop(), true, "BLOCKED (rapid-fire 2/3)", "")
	r.lead(append(launch, lifeUse(-31, "u3", "SendMessage", nil), lifeRes(-30, "u3", lifeM{"resumedAgentId": "a1"}))...)
	r.want("started again", r.stop(), false, "ALLOWED_BY_LIVE_AGENT", "")
}

// A dispatch whose row carries a role is live only while the files beside the transcript leave it possible and
// neither a result of its own nor a queued text ends it. For any other, those two and the ledger of stopped ones say it.
func TestLifeContinueBoundRows(t *testing.T) {
	row := func(id, role string) string { return `{"v":1,"tool_use_id":"` + id + `","role":` + role + "}\n" }
	launch := []lifeM{lifeUse(-60, "u1", "Agent", nil), lifeRes(-59, "u1", lifeAck)}
	second := []lifeM{lifeUse(-50, "u2", "Agent", nil), lifeRes(-49, "u2", lifeM{"x": 1})}
	for _, layout := range [][]basetest.Option{nil, {basetest.Installed()}} {
		r := newLifeRig(t, layout...)
		lifeSeriesIs(t, lifeSeries{})
		o, err := record.StatefileOriginRead(r.w)
		if err != nil {
			t.Fatal(err)
		}
		tag, _ := o.NotificationTag()
		noteOf := func(task, use, status string) string {
			return tag + ">\n<task-id>" + task + "</task-id>\n<tool-use-id>" + use + "</tool-use-id>\n<status>" + status + "</status>\n</" + strings.TrimPrefix(tag, "<") + ">"
		}
		note := func(status string) string { return noteOf("a1", "u1", status) }
		// A line written as the harness writes it, with nothing escaped.
		side := func(text string) string {
			return `{"type":"user","isSidechain":true,"message":{"role":"user","content":"` + text + `"}}` + "\n"
		}
		blob := func(text string) string {
			return `{"type":"api-request-blob","message":{"role":"user","content":"` + text + `"}}` + "\n"
		}
		torn := func(text string) string { return `{"type":"user","message":{"role":"user","content":"` + text }
		kept := func(text string) string {
			return `{"type":"user","toolUseResult":{"stdout":["` + text + `"]},"message":{"role":"user","content":"x"}}` + "\n"
		}
		attached := func(text string) string {
			return `{"type":"attachment","attachment":{"type":"file","content":{"text":"` + text + `"}}}` + "\n"
		}
		const named, bare, other = "<tool-use-id>u1</tool-use-id>", "u1 a1", "<tool-use-id>u5</tool-use-id>"
		for _, c := range []struct {
			name, ledger string
			metas        []string
			stopped      string
			more         []lifeM
			live         bool
		}{
			{"role empty, no meta", row("u1", `""`), []string{"u7"}, "", nil, false},
			{"role a number, no meta", row("u1", `7`), []string{"u7"}, "", nil, false},
			{"role empty and a bound row, no meta", row("u1", `""`) + row("u7", `"dev"`), []string{"u7"}, "", nil, false},
			{"role a number and a bound row, no meta", row("u1", `7`) + row("u7", `"dev"`), []string{"u7"}, "", nil, false},
			{"ruled out, another not known", row("u1", `"dev"`) + "torn{\n", []string{"u2"}, "", second, false},
			{"live, a failed notice queued and taken out", row("u1", `"dev"`), []string{"u1"}, "", []lifeM{lifeQueue(-30, "enqueue", note("failed")), lifeQueue(-29, "remove", note("failed"))}, false},
			{"live, another's failed notice queued and taken out", row("u1", `"dev"`), []string{"u1"}, "", []lifeM{lifeQueue(-30, "enqueue", noteOf("a5", "u5", "failed")), lifeQueue(-29, "remove", noteOf("a5", "u5", "failed"))}, true},
			{"live, its id in typed words", row("u1", `"dev"`), []string{"u1"}, "", []lifeM{lifeQueue(-30, "enqueue", "why is <tool-use-id>u1</tool-use-id> slow")}, false},
			{"live, another id in typed words", row("u1", `"dev"`), []string{"u1"}, "", []lifeM{lifeQueue(-30, "enqueue", "why is <tool-use-id>u5</tool-use-id> slow")}, true},
			{"live, a second plain result", row("u1", `"dev"`), []string{"u1"}, "", []lifeM{lifeRes(-30, "u1", lifeM{"x": 1})}, false},
			{"live, another's plain result", row("u1", `"dev"`), []string{"u1"}, "", []lifeM{lifeRes(-30, "u5", lifeM{"x": 1})}, true},

			{"live", row("u1", `"dev"`), []string{"u1"}, "", nil, true},
			{"role empty, live", row("u1", `""`), []string{"u1"}, "", nil, true},
			{"stopped", row("u1", `"dev"`), []string{"u1"}, `{"v":1,"tool_use_id":"u1"}` + "\n", nil, false},
			{"no meta", row("u1", `"dev"`), []string{"u7"}, "", nil, false},
			{"a completed notice", row("u1", `"dev"`), []string{"u1"}, "", []lifeM{lifeUser(-30, note("completed"))}, false},
			{"no directory of teammates", row("u1", `"dev"`), nil, "", nil, true},
			{"role null, no meta", row("u1", `null`), []string{"u7"}, "", nil, true},
			{"role null, a failed notice taken out", row("u1", `null`), []string{"u1"}, "", []lifeM{lifeQueue(-30, "enqueue", note("failed")), lifeQueue(-29, "remove", note("failed"))}, false},
			{"role null, a second plain result", row("u1", `null`), []string{"u1"}, "", []lifeM{lifeRes(-30, "u1", lifeM{"x": 1})}, false},
			{"no row, its id in typed words", row("u7", `"dev"`), []string{"u1"}, "", []lifeM{lifeQueue(-30, "enqueue", "why is <tool-use-id>u1</tool-use-id> slow")}, false},
			{"no row, another id in typed words", row("u7", `"dev"`), []string{"u1"}, "", []lifeM{lifeQueue(-30, "enqueue", "why is <tool-use-id>u5</tool-use-id> slow")}, true},
		} {
			r.again()
			r.lead(append(append([]lifeM{}, launch...), c.more...)...)
			r.put(record.SpawnLedgerPath(r.w), c.ledger)
			for i, u := range c.metas {
				r.put(record.TranscriptSubagentMetaPath(r.p.TranscriptPath, "a"+strconv.Itoa(i+1)), `{"toolUseId":"`+u+`"}`)
			}
			if c.stopped != "" {
				r.put(record.SpawnStoppedPath(r.w), c.stopped)
			}
			event := map[bool]string{true: "ALLOWED_BY_LIVE_AGENT", false: "BLOCKED (rapid-fire 1/3)"}[c.live]
			r.want(c.name, r.stop(), !c.live, event, "")
		}
		// An id ends a dispatch only in a queued text.
		queued := func(text string) string {
			return `{"type":"queue-operation","operation":"enqueue","timestamp":"` + lifeAt(-30) + `","content":"` + text + `"}` + "\n"
		}
		unclosed := func(text string) string { return queued(tag + ">" + text) }
		said := func(text string) string {
			return `{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"` + text + `"}]}}` + "\n"
		}
		for name, line := range map[string]func(string) string{"a sidechain line": side, "a copy line": blob, "a broken last line": torn, "a tool's kept result": kept, "an attachment": attached,
			"the lead's words": said, "a queued text": queued, "a queued notice with no closing tag": unclosed} {
			ends := strings.HasPrefix(name, "a queued")
			for text, live := range map[string]bool{named: !ends, bare: true, other: true} {
				r.again()
				r.lead(launch...)
				r.put(r.p.TranscriptPath, r.read(r.p.TranscriptPath)+line(text))
				event := map[bool]string{true: "ALLOWED_BY_LIVE_AGENT", false: "BLOCKED (rapid-fire 1/3)"}[live]
				r.want(name+" with "+text, r.stop(), !live, event, "")
			}
		}
	}
}

// With no declaration, or with one that names no notice, what runs still excuses a stop and only a notice in the
// queue does not. One that is there and cannot be used says nothing about what runs, so nothing does.
func TestLifeContinueDeclaration(t *testing.T) {
	agent := []lifeM{lifeUse(-60, "u1", "Agent", nil), lifeRes(-59, "u1", lifeAck)}
	push := []lifeM{lifeUse(-60, "u2", "Bash", lifeM{"command": "git push"}), lifeRes(-59, "u2", lifeM{"backgroundTaskId": "b1"})}
	put := func(text string) func(r *lifeRig, p string) { return func(r *lifeRig, p string) { r.put(p, text) } }
	r := newLifeRig(t)
	lifeSeriesIs(t, lifeSeries{})
	for _, d := range []struct {
		name string
		set  func(r *lifeRig, p string)
		live bool
	}{
		{"as shipped", func(*lifeRig, string) {}, true},
		{"missing", func(r *lifeRig, p string) {
			if err := r.w.FS.Remove(p); err != nil {
				t.Fatal(err)
			}
		}, true},
		{"with no notice in it", put(`{"prefixes":["<x"]}`), true},
		{"no JSON", put("{"), false},
		{"its prefixes a text", put(`{"prefixes":"<x"}`), false},
		{"unreadable", func(r *lifeRig, p string) { r.w.FS = lifeFaultFS{FS: r.w.FS, at: p, get: true} }, false},
	} {
		for _, j := range []struct {
			name  string
			lines []lifeM
			bound bool
		}{{"a push", push, false}, {"a teammate with no role", agent, false}, {"a teammate with a role", agent, true}} {
			r.again()
			r.lead(j.lines...)
			if j.bound {
				r.put(record.SpawnLedgerPath(r.w), `{"v":1,"tool_use_id":"u1","role":"dev"}`+"\n")
				r.put(record.TranscriptSubagentMetaPath(r.p.TranscriptPath, "a1"), `{"toolUseId":"u1"}`)
			}
			p, err := record.StatefileOriginPath(r.w)
			if err != nil {
				t.Fatal(err)
			}
			d.set(r, p)
			said := ""
			if !d.live {
				said = "nothing that runs excuses a stop"
			}
			r.want(d.name+", "+j.name, r.stop(), !d.live, map[bool]string{true: "ALLOWED_BY_LIVE_AGENT", false: "BLOCKED (rapid-fire 1/3)"}[d.live], said)
		}
	}
}
