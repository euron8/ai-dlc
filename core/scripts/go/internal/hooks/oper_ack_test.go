package hooks

import (
	"encoding/json"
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
	"ai-dlc/internal/state"
	"ai-dlc/internal/steer"
)

const (
	operAckTyped   = `{"type":"user","message":{"role":"user","content":"<command-message>ai-dlc</command-message>\n<command-name>/ai-dlc</command-name>"}}`
	operAckTypedUp = `{"type":"user","message":{"role":"user","content":"<command-message>ai-dlc-update</command-message>\n<command-name>/ai-dlc-update</command-name>"}}`
	operAckRouted  = `{"message":{"content":[{"type":"tool_use","name":"Read","input":{"file_path":"/p/steps/route.md"}}]}}`
	operAckHello   = `{"type":"user","message":{"role":"user","content":"hello"}}`
	operAckAttach  = `{"attachment":{"type":"invoked_skills","skills":[{"name":"ai-dlc","path":"x"}]}}`
)

// operAckRig is a project with a snapshot, a session's transcript, a home directory and a stand-in for the
// convergence rule.
type operAckRig struct {
	t          *testing.T
	w          base.World
	c          *basetest.Control
	home       string
	transcript string
	asked      int
	ask        operConvergeAsk
	series     string
	res        base.Result
	hook       func(w base.World)
}

func operAckPut(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newOperAckRig(t *testing.T, lines ...string) *operAckRig {
	t.Helper()
	w, c := basetest.World(t)
	return operAckRigOver(t, w, c, lines...)
}

// operAckRigOver is newOperAckRig's rig over a project that is there.
func operAckRigOver(t *testing.T, w base.World, c *basetest.Control, lines ...string) *operAckRig {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c.SetEnv("HOME", home)
	r := &operAckRig{t: t, w: w, c: c, home: home, transcript: filepath.Join(home, "s", "one.jsonl"),
		series: "live-", res: base.Result{Values: map[string]string{round.ConvValueState: "CONTINUE"}}}
	was := operConverge
	operConverge = func(w base.World, ask operConvergeAsk) (string, base.Result) {
		r.asked, r.ask = r.asked+1, ask
		if r.hook != nil {
			r.hook(w)
		}
		return r.series, r.res
	}
	t.Cleanup(func() { operConverge = was })
	operAckPut(t, record.SnapshotPath(w), "# Snapshot\n")
	r.say(lines...)
	return r
}

func (r *operAckRig) say(lines ...string) {
	r.t.Helper()
	operAckPut(r.t, r.transcript, strings.Join(lines, "\n")+"\n")
}

// pause raises the flag with the time at.
func (r *operAckRig) pause(at time.Time) {
	r.t.Helper()
	p := record.HandoffPauseFlagPath(r.w)
	operAckPut(r.t, p, "")
	if err := os.Chtimes(p, at, at); err != nil {
		r.t.Fatal(err)
	}
}

func (r *operAckRig) call(tool, agent string, in any) Answer {
	r.t.Helper()
	raw, err := json.Marshal(in)
	if err != nil {
		r.t.Fatal(err)
	}
	ans := OperAcknowledge(r.w, Payload{Event: evPre, ToolName: tool, AgentID: agent, SessionID: "s1", TranscriptPath: r.transcript, ToolInput: raw})
	if ans.Allow != "" || ans.Rewrite != nil || ans.Feedback != "" || ans.Terminal != "" || ans.Message != "" {
		r.t.Errorf("%s: %+v", tool, ans)
	}
	return ans
}

func (r *operAckRig) log() string {
	data, err := os.ReadFile(record.HandoffLogPath(r.w))
	if err != nil {
		return ""
	}
	_, rows, _ := strings.Cut(string(data), "\n---\n")
	return rows
}

func (r *operAckRig) rows(kind string) (n int) {
	for _, l := range strings.Split(r.log(), "\n") {
		if strings.HasPrefix(l, "## ") && strings.HasSuffix(l, " -- "+kind) {
			n++
		}
	}
	return n
}

func (r *operAckRig) state(word string, exit int) {
	r.res = base.Result{Exit: exit, Values: map[string]string{round.ConvValueState: word, round.ConvValuePass: "/x/live-p4.md", round.ConvValueFix: "Fill the record."}}
}

type operAckM = map[string]any

func operAckFile(path string) operAckM { return operAckM{"file_path": path} }

func TestOperAckAttached(t *testing.T) {
	for _, u := range FrameUnattached() {
		if strings.HasPrefix(u, operAckCheck+" ") {
			t.Error(u)
		}
	}
}

// With no snapshot nothing is refused and the transcript is not opened; the same call beside a snapshot is refused.
func TestOperAckNoSnapshot(t *testing.T) {
	r := newOperAckRig(t, operAckTyped)
	r.pause(basetest.Start)
	r.state("STALLED", 1)
	fsys := &operAckFS{FS: r.w.FS, watched: r.transcript}
	r.w.FS = fsys
	if r.call("Write", "", operAckFile("/x")).Deny == "" || fsys.opened == 0 {
		t.Error("beside a snapshot the call is not refused, or the transcript was not read")
	}
	if err := os.Remove(record.SnapshotPath(r.w)); err != nil {
		t.Fatal(err)
	}
	fsys.opened, r.asked = 0, 0
	for _, tool := range []string{"Agent", "Task", "Skill", "TaskCreate", "Write", "Edit", "MultiEdit", "NotebookEdit"} {
		if a := r.call(tool, "", operAckFile(record.OutputPath(r.w, "a.md"))); a.Deny != "" || a.Context != "" {
			t.Errorf("%s: %+v", tool, a)
		}
	}
	if fsys.opened != 0 || r.asked != 0 {
		t.Errorf("read the transcript %d times, asked the rule %d times", fsys.opened, r.asked)
	}
	// a snapshot nothing can be said about is not a snapshot that is not there
	fsys.fail = map[string]error{record.SnapshotPath(r.w): fs.ErrPermission}
	if r.call("Agent", "", operAckM{}).Deny == "" {
		t.Error("an unreadable snapshot switched the check off")
	}
}

// operAckFS counts what opens one file, and fails the paths it is told to.
type operAckFS struct {
	base.FS
	watched string
	opened  int
	fail    map[string]error
	odd     map[string]bool // said to be no plain file
}

func (f *operAckFS) ReadFile(p string) ([]byte, error) {
	if p == f.watched {
		f.opened++
	}
	if err := f.fail[p]; err != nil {
		return nil, err
	}
	return f.FS.ReadFile(p)
}

func (f *operAckFS) Stat(p string) (base.Info, error) {
	if err := f.fail[p]; err != nil {
		return base.Info{}, err
	}
	st, err := f.FS.Stat(p)
	st.IsRegular = st.IsRegular && !f.odd[p]
	return st, err
}

func (f *operAckFS) ReadDir(p string) ([]string, error) {
	if err := f.fail[p]; err != nil {
		return nil, err
	}
	return f.FS.ReadDir(p)
}

func TestOperAckRouter(t *testing.T) {
	r := newOperAckRig(t)
	for _, c := range []struct {
		name, tool, agent string
		lines             []string
		deny              bool
	}{
		{"typed, never routed", "Write", "", []string{operAckTyped}, true},
		{"edit", "Edit", "", []string{operAckTyped}, true},
		{"multi", "MultiEdit", "", []string{operAckTyped}, true},
		{"notebook", "NotebookEdit", "", []string{operAckTyped}, true},
		{"routed", "Write", "", []string{operAckTyped, operAckRouted}, false},
		{"routed on a damaged line", "Write", "", []string{operAckTyped, operAckRouted[:len(operAckRouted)-5]}, false},
		{"routed on a line cut in the path", "Write", "", []string{operAckTyped, operAckRouted[:strings.Index(operAckRouted, "route")+3]}, true},
		{"router only mentioned", "Write", "", []string{operAckTyped, `{"x":"steps/route.md","y":"\"file_path\":\"/p/steps/route.md\""}`}, true},
		{"a write of the router's file", "Write", "", []string{operAckTyped, strings.Replace(operAckRouted, `"Read"`, `"Write"`, 1)}, true},
		{"path that is no UTF-8", "Write", "", []string{operAckTyped, strings.Replace(operAckRouted, "/p/", "/\xff/", 1)}, true},
		{"path with a NUL", "Write", "", []string{operAckTyped, strings.Replace(operAckRouted, "/p/", "/\x00/", 1)}, true},
		{"path with a non-ASCII letter", "Write", "", []string{operAckTyped, strings.Replace(operAckRouted, "/p/", "/\u00e9/", 1)}, false},
		{"a NUL elsewhere", "Write", "", []string{operAckTyped, "\x00", operAckRouted}, false},
		{"teammate", "Write", "a1", []string{operAckTyped}, false},
		{"attachment only", "Write", "", []string{operAckAttach}, false},
		{"plain", "Write", "", []string{operAckHello}, false},
		{"updater", "Write", "", []string{operAckTyped, operAckTypedUp}, false},
		{"updater, then pipeline", "Write", "", []string{operAckTypedUp, operAckTyped}, true},
		{"updater behind a bad byte", "Write", "", []string{operAckTyped, "\xff" + operAckTypedUp}, true},
		{"dispatch", "Agent", "", []string{operAckTyped}, false},
		{"skill", "Skill", "", []string{operAckTyped}, false},
	} {
		r.say(c.lines...)
		before := r.rows("ROUTE_DENIED")
		got := r.call(c.tool, c.agent, operAckFile("/src/a.go"))
		if (got.Deny != "") != c.deny || r.rows("ROUTE_DENIED")-before != map[bool]int{true: 1}[c.deny] {
			t.Errorf("%s: deny %q, rows %d", c.name, got.Deny, r.rows("ROUTE_DENIED"))
		}
	}
	if !strings.Contains(r.log(), "- Session: s1\n- Tool denied: Write\n- /ai-dlc invoked; steps/route.md never read in this transcript\n") {
		t.Error(r.log())
	}
	r.say(operAckTyped)
	plain := r.w.FS
	fsys := &operAckFS{FS: plain, watched: r.transcript, odd: map[string]bool{r.transcript: true}}
	r.w.FS = fsys
	if a := r.call("Write", "", operAckFile("/src/a.go")); a.Deny != "" || fsys.opened != 0 {
		t.Errorf("a transcript that is no plain file was opened %d times: %q", fsys.opened, a.Deny)
	}
	r.w.FS = plain
	if err := os.Remove(r.transcript); err != nil {
		t.Fatal(err)
	}
	if a := r.call("Write", "", operAckFile("/src/a.go")); a.Deny != "" {
		t.Error("no transcript: " + a.Deny)
	}
}

// Which sessions Rule 8 is asked for: every one but an updater's and one known to run no pipeline.
func TestOperAckRule8Sessions(t *testing.T) {
	r := newOperAckRig(t)
	r.state("STALLED", 1)
	skill := func(s string) operAckM { return operAckM{"skill": s} }
	for _, c := range []struct {
		name, tool, line string
		in               operAckM
		deny             bool
	}{
		{"typed", "Agent", operAckTyped, nil, true},
		{"plain", "Agent", operAckHello, nil, false},
		{"updater", "Agent", operAckTypedUp, nil, false},
		{"attachment", "Agent", operAckAttach, nil, true},
		{"skill, other key first", "Agent", `{"type":"tool_use","name":"Skill","input":{"args":"x","skill":"ai-dlc"}}`, nil, true},
		{"skill, input first", "Agent", `{"input":{"skill":"ai-dlc"},"type":"tool_use","name":"Skill"}`, nil, true},
		{"skill, plugin", "Agent", `{"type":"tool_use","name":"Skill","input":{"skill":"x:ai-dlc"}}`, nil, true},
		{"another skill", "Agent", `{"type":"tool_use","name":"Skill","input":{"skill":"ai-dlcx"}}`, nil, false},
		{"a quoted call", "Agent", `{"x":"\"name\":\"Skill\",\"input\":{\"a\":1,\"skill\":\"ai-dlc\"}"}`, nil, false},
		{"damaged, cut before the skill", "Agent", `{"type":"tool_use","name":"Skill","input":{"args":"x","sk`, nil, true},
		{"damaged, opening lost", "Agent", `l","input":{"args":"x","skill":"ai-dlc"}}`, nil, true},
		{"damaged, another skill", "Agent", `{"type":"tool_use","name":"Skill","input":{"skill":"docx"`, nil, false},
		{"plain, calls the pipeline", "Skill", operAckHello, skill("ai-dlc"), true},
		{"plain, calls it by plugin", "Skill", operAckHello, skill("x:ai-dlc"), true},
		{"plain, calls it with a line end", "Skill", operAckHello, skill("ai-dlc\n"), true},
		{"plain, calls it by plugin with a NUL", "Skill", operAckHello, skill("x:ai-\x00dlc"), true},
		{"plain, calls another", "Skill", operAckHello, skill("docx"), false},
		{"pipeline, calls the updater", "Skill", operAckTyped, skill("ai-dlc-update"), false},
		{"updater, calls the pipeline", "Skill", operAckTypedUp, skill("ai-dlc"), true},
		{"updater, calls it with a line end", "Skill", operAckTypedUp, skill("ai-dlc\n"), true},
		{"updater, calls it with a NUL", "Skill", operAckTypedUp, skill("ai\x00-dlc"), true},
		{"updater, calls another", "Skill", operAckTypedUp, skill("docx"), false},
		{"pipeline, calls the updater with a line end", "Skill", operAckTyped, skill("ai-dlc-update\n"), true},
		{"the updater's name on a dispatch", "Agent", operAckTyped, skill("ai-dlc-update"), true},
		{"task", "Task", operAckTyped, nil, true},
		{"task create", "TaskCreate", operAckTyped, nil, true},
		{"a write", "Write", operAckHello, nil, false},
	} {
		r.say(c.line)
		if got := r.call(c.tool, "", c.in); (got.Deny != "") != c.deny {
			t.Errorf("%s: %q", c.name, got.Deny)
		}
	}
	for name, text := range map[string]string{"empty": "", "missing": "-"} {
		operAckPut(t, r.transcript, text)
		if text == "-" {
			if err := os.Remove(r.transcript); err != nil {
				t.Fatal(err)
			}
		}
		if r.call("Agent", "", nil).Deny == "" {
			t.Errorf("%s transcript: allowed", name)
		}
	}
}

func TestOperAckRule8States(t *testing.T) {
	r := newOperAckRig(t, operAckTyped)
	for _, state := range round.ConvStopStates() {
		for _, exit := range []int{0, 1, 2} {
			r.state(state, exit)
			before := r.rows("ADVERSARIAL_STOP_DENIED")
			// the lead's sound Explore, a teammate, and every tool: none goes past a stop
			for _, a := range []Answer{r.call("Agent", "", operAckM{"subagent_type": "Explore"}), r.call("Skill", "a1", operAckM{"skill": "docx"}), r.call("TaskCreate", "", nil)} {
				if !strings.Contains(a.Deny, state) || strings.ContainsAny(a.Deny, "~") || strings.Contains(a.Deny, "{") {
					t.Errorf("%s exit %d: %q", state, exit, a.Deny)
				}
			}
			if r.rows("ADVERSARIAL_STOP_DENIED") != before+3 {
				t.Errorf("%s: rows %d", state, r.rows("ADVERSARIAL_STOP_DENIED"))
			}
		}
	}
	if !strings.Contains(r.log(), "- STALLED at live-p4.md; no resolution record present\n") || !strings.Contains(r.log(), "- UNFILLED at live-p4.md; the resolution record's after-state is not filled\n") {
		t.Error(r.log())
	}
	r.state("UNFILLED", 1)
	if a := r.call("Agent", "", nil); !strings.Contains(a.Deny, "Fill the record.") || strings.Contains(a.Deny, "ADJUDICATE") {
		t.Error(a.Deny)
	}
	for _, state := range []string{"CONTINUE", "CONVERGED", "RESOLVED"} {
		r.state(state, 0)
		if a := r.call("Agent", "", nil); a.Deny != "" || a.Context != "" {
			t.Errorf("%s: %+v", state, a)
		}
	}
	if r.rows(record.OperKindUnadj) != 0 {
		t.Error("a clean answer was reported")
	}
	if r.ask.Transcript != r.transcript || r.ask.TranscriptDir != filepath.Dir(r.transcript)+"/" || r.ask.Planning != record.OutputPath(r.w, "planning-artifacts") {
		t.Errorf("%+v", r.ask)
	}
}

// A state the check does not know is refused, whatever the exit; its remedy is not guessed.
func TestOperAckRule8UnknownState(t *testing.T) {
	r := newOperAckRig(t, operAckTyped)
	for _, state := range []string{"PARKED", "stalled", "continue", "CONTINUED", " CONTINUE", "CONTINUE\u00a0", "RESOLVED\n", "\xff", "\x00"} {
		for _, exit := range []int{0, 1, 2} {
			r.state(state, exit)
			before, told := r.rows("ADVERSARIAL_STOP_DENIED"), r.rows(record.OperKindUnadj)
			a := r.call("Agent", "", nil)
			if !strings.Contains(a.Deny, "has no description of that state") || !strings.Contains(a.Deny, "converge-state --series live-") || strings.ContainsAny(a.Deny, "~{") {
				t.Errorf("%q exit %d: %q", state, exit, a.Deny)
			}
			if r.rows("ADVERSARIAL_STOP_DENIED") != before+1 || r.rows(record.OperKindUnadj) != told {
				t.Errorf("%q exit %d: %s", state, exit, r.log())
			}
		}
	}
	r.state("CONTINUE", 0)
	if a := r.call("Agent", "", nil); a.Deny != "" || a.Context != "" {
		t.Errorf("a go-on: %+v", a)
	}
}

// The stop stands with the pause flag up or down.
func TestOperAckRule8BeforePause(t *testing.T) {
	r := newOperAckRig(t, operAckTyped)
	r.state("STALLED", 1)
	down := r.call("Agent", "", nil).Deny
	r.pause(basetest.Start)
	if up := r.call("Agent", "", nil).Deny; down == "" || up != down {
		t.Errorf("down %q\nup %q", down, up)
	}
	if r.rows("ACK_DENIED") != 0 {
		t.Error("the pause answered first")
	}
}

func TestOperAckRule8NoAnswer(t *testing.T) {
	val := func(kv ...string) map[string]string {
		m := map[string]string{}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return m
	}
	why := []base.Finding{{Text: "p2 has no\nheader."}}
	for _, c := range []struct {
		name, series string
		res          base.Result
		line         string
		context      bool
	}{
		{"unadjudicable", "live-", base.Result{Exit: 1, Values: val("outcome", "unadjudicable"), Findings: why}, "- Series: live- | outcome: unadjudicable | p2 has no header.", true},
		{"unadjudicable, no finding", "live-", base.Result{Exit: 1, Values: val("outcome", "unadjudicable")}, "- Series: live- | outcome: unadjudicable | no file in the series was a pass", true},
		{"could not run", "live-", base.Result{Exit: 2, Values: val("outcome", "could-not-run")}, "- Series: live- | outcome: could-not-run | it gave no reason", true},
		{"exit alone", "live-", base.Result{Exit: 1}, "- Series: live- | outcome: exit 1 | ", true},
		{"a go that failed", "live-", base.Result{Exit: 2, Values: val("state", "CONTINUE")}, "outcome: state CONTINUE |", true},
		{"unresolved sprint", "", base.Result{Exit: 1, Values: val("outcome", "unresolved")}, "- Series: <none> | outcome: unresolved | ", true},
		{"no series", "", base.Result{Values: val("outcome", "no-series")}, "- Series: <none> | outcome: no-series | ", false},
		{"nothing said", "", base.Result{}, "- Series: <none> | outcome: exit 0 | ", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newOperAckRig(t, operAckTyped)
			r.series, r.res = c.series, c.res
			for range 2 {
				a := r.call("Agent", "", nil)
				if a.Deny != "" || (a.Context != "") != c.context {
					t.Fatalf("%+v", a)
				}
				if c.context && (!strings.HasPrefix(a.Context, "[") || !strings.Contains(a.Context, "hook=ai-dlc-acknowledge event=PreToolUse") || !strings.Contains(a.Context, "NOT armed") || strings.ContainsAny(a.Context, "~{")) {
					t.Error(a.Context)
				}
			}
			if r.rows(record.OperKindUnadj) != 1 || !strings.Contains(r.log(), c.line) {
				t.Errorf("rows %d: %s", r.rows(record.OperKindUnadj), r.log())
			}
			// a different line in between is said, and the first is then said again
			r.series, r.res = "other-", base.Result{Exit: 1}
			r.call("Agent", "", nil)
			r.series, r.res = c.series, c.res
			r.call("Agent", "", nil)
			if n := r.rows(record.OperKindUnadj); n != 3 {
				t.Errorf("%d rows after a different one", n)
			}
			// the context goes out beside a pause's refusal too
			r.pause(basetest.Start)
			if a := r.call("Agent", "", nil); !strings.HasPrefix(a.Deny, steer.PauseDenyText) || (a.Context != "") != c.context {
				t.Errorf("paused: %+v", a)
			}
		})
	}
}

func TestOperAckUnverifiableCitation(t *testing.T) {
	r := newOperAckRig(t, operAckTyped)
	r.call("Agent", "", nil)
	if r.rows("ADVERSARIAL_CITATION_UNVERIFIABLE") != 0 {
		t.Error("said of a series with none")
	}
	r.res.Values[round.ConvValueUnverifiable] = "rec\twhy"
	if a := r.call("Agent", "", nil); a.Deny != "" || r.rows("ADVERSARIAL_CITATION_UNVERIFIABLE") != 1 {
		t.Errorf("%+v %s", a, r.log())
	}
}

func TestOperAckConvergePanic(t *testing.T) {
	r := newOperAckRig(t, operAckTyped)
	r.hook = func(base.World) { panic("no") }
	if a := r.call("Agent", "", nil); a.Deny != "" || !strings.Contains(a.Context, "stopped: no") {
		t.Errorf("%+v", a)
	}
}

// The rule used up the time: the answer is the same, waits for no other writer, and starts no log.
func TestOperAckDeadline(t *testing.T) {
	r := newOperAckRig(t, operAckTyped)
	deadline := basetest.Start.Add(25 * time.Second)
	waits := 0
	lock := r.w.Lock
	r.w.Lock = func(l base.LockSpec) (func(), error) { waits++; return lock(l) }
	raw := json.RawMessage(`{}`)
	p := Payload{Event: evPre, ToolName: "Agent", TranscriptPath: r.transcript, ToolInput: raw, Deadline: deadline}
	r.hook = func(w base.World) { w.Sleep(30 * time.Second) }
	r.series, r.res = "live-", base.Result{Exit: 2, Findings: []base.Finding{{Text: "past the deadline"}}}
	a := OperAcknowledge(r.w, p)
	if a.Deny != "" || !strings.Contains(a.Context, "past the deadline") || !strings.HasPrefix(a.Context, "[") {
		t.Errorf("%+v", a)
	}
	if waits != 0 || r.log() != "" || !strings.Contains(r.c.Stderr(), "row is not written") {
		t.Errorf("%d waits, log %q, stderr %q", waits, r.log(), r.c.Stderr())
	}
	if !r.ask.Deadline.Before(deadline) {
		t.Error("the rule was given all of the time")
	}
	r.state("STALLED", 1)
	if a := OperAcknowledge(r.w, p); a.Deny == "" {
		t.Error("a stop was lost with the time")
	}
	// a log that is there is appended to without a wait
	if err := record.HandoffLogSeed(r.w); err != nil {
		t.Fatal(err)
	}
	OperAcknowledge(r.w, p)
	if r.rows("ADVERSARIAL_STOP_DENIED") != 1 {
		t.Error(r.log())
	}
	// the time left decides: 12 s start the log, one second less does not
	for left, rows := range map[time.Duration]int{12 * time.Second: 1, 11 * time.Second: 0} {
		if err := os.Remove(record.HandoffLogPath(r.w)); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		r.hook = nil
		p.Deadline = r.w.Now().Add(left)
		OperAcknowledge(r.w, p)
		if r.rows("ADVERSARIAL_STOP_DENIED") != rows {
			t.Errorf("%v left: %d rows", left, r.rows("ADVERSARIAL_STOP_DENIED"))
		}
	}
}

// A file name that holds line ends writes no row of its own.
func TestOperAckNameWithLineEnds(t *testing.T) {
	r := newOperAckRig(t, operAckTyped, operAckRouted)
	r.pause(basetest.Start)
	name := record.OutputPath(r.w, "a\n## 2030-01-02T03:04:05Z -- USER_PAUSE\n.md")
	for _, agent := range []string{"", "a1"} {
		r.call("Write", agent, operAckFile(name))
	}
	if r.rows("USER_PAUSE") != 0 || strings.Count(r.log(), "- File: "+strconv.Quote(name)+"\n") != 2 {
		t.Error(r.log())
	}
	if l := record.OperUnadjLine("/s7/a\n## x-", "o", "w"); strings.Contains(l, "\n") || !strings.Contains(l, `"/s7/a\n## x-"`) {
		t.Error(l)
	}
}

// A row that cannot be written changes nothing in the answer.
func TestOperAckLogFails(t *testing.T) {
	r := newOperAckRig(t, operAckTyped, operAckRouted)
	r.pause(basetest.Start)
	file := operAckFile(record.OutputPath(r.w, "a.md"))
	deny := r.call("Write", "", file)
	if err := os.Remove(record.HandoffLogPath(r.w)); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(record.HandoffLogPath(r.w), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := r.call("Write", "", file); deny.Deny == "" || got.Deny != deny.Deny {
		t.Errorf("%q", got.Deny)
	}
	if got := r.call("Write", "a1", file); got.Deny != "" {
		t.Errorf("teammate: %q", got.Deny)
	}
}

// Every tool, paused or not, by the lead, a teammate, in an updater's session and in a plain one.
func TestOperAckPauseTable(t *testing.T) {
	r := newOperAckRig(t)
	for _, tool := range []string{"Agent", "Task", "Skill", "TaskCreate", "Write", "Edit", "MultiEdit", "NotebookEdit", "Bash", "Read"} {
		in := operAckM{"file_path": record.OutputPath(r.w, "a.md"), "skill": "docx", "subagent_type": "dev"}
		if tool == "NotebookEdit" {
			delete(in, "file_path")
			in["notebook_path"] = record.OutputPath(r.w, "a.ipynb")
		}
		for _, line := range []string{operAckTyped, operAckTypedUp, operAckHello} {
			for _, agent := range []string{"", "a1"} {
				for _, up := range []bool{false, true} {
					r.say(line, operAckRouted)
					if err := os.RemoveAll(record.HandoffPauseFlagPath(r.w)); err != nil {
						t.Fatal(err)
					}
					if up {
						r.pause(basetest.Start)
					}
					denied, wrote := r.rows("ACK_DENIED"), r.rows("ACK_TEAMMATE_WRITE")
					a := r.call(tool, agent, in)
					held := up && line != operAckTypedUp && tool != "Bash" && tool != "Read"
					teamWrite := held && agent != "" && operAckWrites(tool)
					if (a.Deny != "") != (held && !teamWrite) {
						t.Errorf("%s agent %q up %v line %.60s: %q", tool, agent, up, line, a.Deny)
					}
					if (r.rows("ACK_DENIED") != denied) != (a.Deny != "") || (r.rows("ACK_TEAMMATE_WRITE") != wrote) != teamWrite {
						t.Errorf("%s agent %q up %v: rows", tool, agent, up)
					}
				}
			}
		}
	}
	for _, want := range []string{
		"- Session: s1\n- Agent: <lead>\n- Tool denied: Agent\n- File: <none>\n- Pause flag present; operator message not yet acknowledged\n",
		"- Session: s1\n- Agent: a1\n- Tool allowed: Write\n- File: " + record.OutputPath(r.w, "a.md") + "\n- Pause flag present; a dispatched teammate's write was let through (quiesce approximation)\n",
	} {
		if !strings.Contains(r.log(), want) {
			t.Errorf("no row %q", want)
		}
	}
}

func TestOperAckDenyText(t *testing.T) {
	r := newOperAckRig(t, operAckTyped)
	r.pause(basetest.Start)
	d := r.call("Agent", "", operAckM{"subagent_type": "ops"}).Deny
	if !strings.HasPrefix(d, "AI/DLC Rule 29: the pipeline is PAUSED -- ") || !strings.Contains(d, "may dispatch the built-in Explore") || strings.ContainsAny(d, "~{") {
		t.Error(d)
	}
	r.state("STALLED", 1)
	stop := r.call("Agent", "", nil).Deny
	old := "." + "sh"
	for _, text := range []string{d, stop} {
		if strings.Contains(text, old+" ") || strings.Contains(text, old+"`") {
			t.Error("names an old script: " + text)
		}
		_, cmd, _ := strings.Cut(text, shcmdProgram+" ")
		if !strings.HasPrefix(cmd, steer.VerbSessionClearPause) {
			t.Error(text)
		}
	}
	if !steer.ClearsPauseAlone(shcmdProgram + " " + steer.VerbSessionClearPause) {
		t.Error("the command given is not the one the audit takes for a clear")
	}
	if !strings.Contains(d, shcmdProgram+" "+state.SessionResumeRangesVerb+" '<sub_step>'") {
		t.Error(d)
	}
}

func TestOperAckWritePaths(t *testing.T) {
	r := newOperAckRig(t, operAckTyped, operAckRouted)
	r.pause(basetest.Start)
	out := record.OutputDir(r.w)
	plan := out + "/planning-artifacts"
	operAckPut(t, plan+"/s1/x.md", "")
	operAckPut(t, r.w.Root+"/src/a.go", "")
	operAckPut(t, out+"/ai-dlc-update/old.md", "")
	link := func(to, from string) {
		if err := os.MkdirAll(filepath.Dir(from), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(to, from); err != nil {
			t.Fatal(err)
		}
	}
	link(plan, r.w.Root+"/way")
	link(plan+"/s1/x.md", r.w.Root+"/src/x.md")
	link(plan+"/new.md", r.w.Root+"/src/new.md")
	link(plan+"/none/new.md", r.w.Root+"/src/far.md")
	link(r.w.Root+"/loop", r.w.Root+"/loop")
	link(plan+"/s1/x.md", out+"/ai-dlc-update/l.md")
	link(plan+"/new.md", out+"/ai-dlc-update/far.md")
	link(plan+"/s1/x.md", plan+"/l-resolution-p1.md")
	link(out+"/ai-dlc-update/old.md", out+"/ai-dlc-update/near.md")
	link(out+"/ai-dlc-update/loop.md", out+"/ai-dlc-update/loop.md")
	link(r.w.Root+"/src/a.go", out+"/ai-dlc-update/away.go")
	rel := record.OutputName
	for _, c := range []struct {
		path string
		held bool
	}{
		{out + "/ai-dlc-update/x/report.md", false}, // the four writes a pause allows, each beside its nearest miss
		{rel + "/ai-dlc-update/report.md", false},
		{out + "/ai-dlc-updates/report.md", true},
		{plan + "/s1/a-resolution-p1.md", false},
		{plan + "/a-resolution-p1.md", false},
		{out + "/a-resolution-p1.md", true},
		{plan + "/s1/a-resolution-p1.txt", true},
		{out + "/pipeline-snapshot.md", false},
		{rel + "/pipeline-snapshot.md", false},
		{out + "/pipeline-snapshot-x.md", true},
		{out + "/x/pipeline-snapshot.md", true},
		{out + "/pipeline-snapshot-history.md", false},
		{out + "/pipeline-snapshot-history.md.bak", true},
		{out + "/pipeline-snapshot.md\n", true},
		{r.w.Root + "/src/a.go", false}, // outside, and the ways in from there
		{"src/a.go", false},
		{r.w.Root + "/docs/new/dir/a.md", false},
		{r.w.Root + "/x" + rel + "/a.md", false},
		{plan + "/s1/x.md", true},
		{rel + "/new/dir/a.md", true},
		{"./" + rel + "/a.md", true},
		{r.w.Root + "/src/../" + rel + "/a.md", true},
		{r.w.Root + "/way/s1/x.md", true},
		{r.w.Root + "/way/a-resolution-p1.md", false},
		{r.w.Root + "/src/x.md", true},
		{r.w.Root + "/src/new.md", true},
		{r.w.Root + "/src/far.md", true},
		{r.w.Root + "/loop/a.md", true},
		{out + "/ai-dlc-update/../planning-artifacts/x.md", true},
		{out + "/ai-dlc-update/../../src/a.go", false},
		{out + "/../src/a.go", true},
		{out + "/ai-dlc-update/none/../../planning-artifacts/x.md", true},
		{out + "/ai-dlc-update/l.md", true}, // a link under an allowed name is judged on the file it leads to
		{out + "/ai-dlc-update/far.md", true},
		{plan + "/l-resolution-p1.md", true},
		{out + "/ai-dlc-update/loop.md", true},
		{out + "/ai-dlc-update/near.md", false},
		{out + "/ai-dlc-update/away.go", false},
		{"/other/" + rel + "/a.md", true},
		{"/other/" + rel + "/pipeline-snapshot.md", false},
		{r.w.Root + "/src/\u00e9.go", false},
		{r.w.Root + "/src/a\tb\n.go", false},
		{r.w.Root + "/src/a\x00.go", true},
		{out + "/\u00a0", true},
	} {
		for _, key := range []string{"file_path", "notebook_path"} {
			if got := r.call("NotebookEdit", "", operAckM{key: c.path}).Deny != ""; got != c.held {
				t.Errorf("%s %q: held %v", key, c.path, got)
			}
		}
	}
	art := plan + "/x.md"
	for _, c := range []struct {
		in   any
		held bool
	}{
		{operAckM{"file_path": "/src/a", "notebook_path": art}, true},
		{operAckM{"file_path": nil, "notebook_path": art}, true},
		{operAckM{"file_path": "", "notebook_path": "/src/a"}, false},
		{operAckM{"file_path": []string{art}}, true},
		{operAckM{"file_path": 7}, true},
		{operAckM{}, false},
		{nil, false},
	} {
		if got := r.call("Write", "", c.in).Deny != ""; got != c.held {
			t.Errorf("%v: held %v", c.in, got)
		}
	}
	// a relative path starts where the call was made
	raw, _ := json.Marshal(operAckFile("planning-artifacts/x.md"))
	for cwd, held := range map[string]bool{out: true, r.w.Root + "/src": false} {
		a := OperAcknowledge(r.w, Payload{Event: evPre, ToolName: "Write", Cwd: cwd, TranscriptPath: r.transcript, ToolInput: raw})
		if (a.Deny != "") != held {
			t.Errorf("from %s: %q", cwd, a.Deny)
		}
	}
}

// A file system that holds a name in another letter case than it was asked for.
func TestOperAckWritePathCase(t *testing.T) {
	r := newOperAckRig(t, operAckTyped, operAckRouted)
	r.pause(basetest.Start)
	up := filepath.Join(r.w.Root, strings.ToUpper(record.OutputName))
	if _, err := os.Stat(up); err != nil {
		t.Skip("this file system tells letter cases apart")
	}
	for _, name := range []string{"a.md", "pipeline-snapshot.md"} {
		if r.call("Write", "", operAckFile(up+"/"+name)).Deny == "" {
			t.Errorf("%s went through under another letter case", name)
		}
	}
}

// A state directory that is itself a link keeps its allowed writes and its held ones.
func TestOperAckStateDirLink(t *testing.T) {
	r := newOperAckRig(t, operAckTyped, operAckRouted)
	r.pause(basetest.Start)
	out, far := record.OutputDir(r.w), filepath.Join(r.home, "far")
	if err := os.Rename(out, far); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(far, out); err != nil {
		t.Fatal(err)
	}
	for path, held := range map[string]bool{out + "/pipeline-snapshot.md": false, out + "/a.md": true, far + "/a.md": true, far + "/pipeline-snapshot.md": false, r.home + "/x.md": false} {
		if got := r.call("Write", "", operAckFile(path)).Deny != ""; got != held {
			t.Errorf("%s: held %v", path, got)
		}
	}
}

func TestOperAckTeammateSkill(t *testing.T) {
	r := newOperAckRig(t, operAckTyped)
	at := time.Date(2030, 1, 2, 3, 4, 5, 900_000_000, time.UTC)
	r.pause(at)
	start := func(line string) { operAckPut(t, record.TranscriptSubagentPath(r.transcript, "a1"), line+"\n") }
	ask := func(skill any) bool { return r.call("Skill", "a1", operAckM{"skill": skill}).Deny == "" }
	for line, ok := range map[string]bool{
		`{"timestamp":"2030-01-02T03:04:04.999Z"}`:                      true,
		`{"timestamp":"2030-01-02T03:04:05.000Z"}`:                      false, // the same second
		`{"timestamp":"2030-01-02T03:04:05Z"}`:                          false,
		`{"timestamp":"2030-01-02T03:04:06Z"}`:                          false,
		`{"timestamp":"2030-01-02T03:04:04"}`:                           false, // in no zone
		`{"timestamp":"2030-01-02T03:04:04+09:00"}`:                     false,
		`{"timestamp":"2030-13-02T03:04:04Z"}`:                          false,
		"{\"timestamp\":\"2030-01-02T03:04:0\u0664Z\"}":                 false,
		`{"timestamp":1893553444}`:                                      false,
		`{"timestamp":null}`:                                            false,
		`{"a":1}`:                                                       false,
		`{"timestamp":"2030-01-02T03:04:04Z"`:                           false,
		"\n" + `{"timestamp":"2030-01-02T03:04:04Z"}`:                   false,
		`{"a":1}` + "\n" + `{"timestamp":"2030-01-02T03:04:04Z"}`:       false,
		`{"timestamp":"2030-01-02T03:04:04Z","x":"` + "\xff" + `"}`:     true,
		`{"timestamp":"2030-01-02T03:04:04Z\n"}`:                        false,
		`{"timestamp":"2030-01-02T03:04:04Z","timestamp":"2031-01-02"}`: false,
	} {
		start(line)
		if ask("docx") != ok {
			t.Errorf("%q: allowed %v", line, !ok)
		}
	}
	start(`{"timestamp":"2030-01-02T03:04:04Z"}`)
	for _, c := range []struct {
		skill any
		ok    bool
	}{
		{"docx", true}, {"x:docx", true}, {"ai-dl", true}, {"ai-dlc:docx", true}, {"caf\u00e9", true},
		{"ai-dlc", false}, {"ai-dlc-setup", false}, {"x:ai-dlc", false}, {"x:y:AI-DLC-setup", false}, {"A\u0130-dlc", false},
		{"", false}, {"x:", false}, {nil, false}, {[]string{"docx"}, false}, {" ai-dlc", false}, {"x:\u00a0ai-dlc", false},
		{"\x00ai-dlc", false}, {"\tdocx", false}, {"docx\n", false}, {json.RawMessage("\"do\xffcx\""), false},
	} {
		if got := ask(c.skill); got != c.ok {
			t.Errorf("skill %q: allowed %v", c.skill, got)
		}
	}
	if !ask("ai-dlc-update") {
		t.Error("the updater is refused")
	}
	operAckPut(t, record.TranscriptSubagentPath(r.transcript, ""), `{"timestamp":"2030-01-02T03:04:04Z"}`)
	operAckPut(t, record.TranscriptSubagentDir(r.transcript)+"/a1.jsonl", `{"timestamp":"2030-01-02T03:04:04Z"}`)
	if r.call("Skill", "", operAckM{"skill": "docx"}).Deny == "" || r.call("Skill", "x/../a1", operAckM{"skill": "docx"}).Deny == "" || r.call("Skill", "a2", operAckM{"skill": "docx"}).Deny == "" {
		t.Error("the lead, an id that is a path, or a teammate with no transcript got through")
	}
	for _, tool := range []string{"Agent", "Task", "TaskCreate"} {
		if r.call(tool, "a1", operAckM{"skill": "docx"}).Deny == "" {
			t.Errorf("a teammate's %s got through", tool)
		}
	}
	// the newest pause row is later than the flag's time, then earlier, then has no time that reads
	row := func(at string) {
		if err := record.HandoffLogAppend(r.w, "## "+at+" -- "+record.OperKindPause+"\n\n"); err != nil {
			t.Fatal(err)
		}
	}
	start(`{"timestamp":"2030-01-02T03:04:10Z"}`)
	for _, c := range []struct {
		at string
		ok bool
	}{{"2030-01-02T03:04:10Z", false}, {"2030-01-02T03:04:11Z", true}, {"2030-01-02T03:04:01Z", false}, {"soon", false}} {
		if row(c.at); ask("docx") != c.ok {
			t.Errorf("pause row %s: allowed %v", c.at, !c.ok)
		}
	}
	// a pause whose time cannot be had holds even the earliest starter
	start(`{"timestamp":"2020-01-02T03:04:10Z"}`)
	if ask("docx") {
		t.Error("allowed against a pause with no time")
	}
	r.w.FS = &operAckFS{FS: r.w.FS, fail: map[string]error{record.HandoffPauseFlagPath(r.w): fs.ErrPermission}}
	if ask("docx") || r.call("TaskCreate", "", nil).Deny == "" {
		t.Error("a pause flag nothing can be said about is read as down")
	}
}

func TestOperAckExplore(t *testing.T) {
	r := newOperAckRig(t, operAckTyped)
	r.pause(basetest.Start)
	in := func(kv ...any) operAckM {
		m := operAckM{"subagent_type": "Explore", "prompt": "find it"}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i].(string)] = kv[i+1]
		}
		return m
	}
	const offer = "may dispatch the built-in Explore"
	for _, c := range []struct {
		name, agent string
		in          operAckM
		ok          bool
		why         string // "" with a refusal: the dispatch was not of Explore, and is told of it
	}{
		{"sound", "", in(), true, ""},
		{"teammate", "a1", in(), false, "only the lead"},
		{"name", "", in("name", "x"), false, "`name`"},
		{"null name", "", in("name", nil), false, "`name`"},
		{"team name", "", in("team_name", "x"), false, "`team_name`"},
		{"role file", "", in("prompt", "read team-roles/dev.md"), false, "team-roles/"},
		{"role file across a NUL", "", in("prompt", "read team-roles/\x00dev.md"), false, "team-roles/"},
		{"no role file", "", in("prompt", "read team-roles/Dev.md"), true, ""},
		{"role line", "", in("prompt", "x\nrole: dev\ny"), false, "role: <role>"},
		{"role line in a fence", "", in("prompt", "```\nrole: dev\n```"), true, ""},
		{"no role line", "", in("prompt", "x role: dev"), true, ""},
		{"lower case", "", in("subagent_type", "explore"), false, ""},
		{"trailing space", "", in("subagent_type", "Explore "), false, ""},
		{"line end", "", in("subagent_type", "Explore\n"), false, ""},
		{"list", "", in("subagent_type", []string{"Explore"}), false, ""},
		{"no type", "", in("subagent_type", nil), false, ""},
	} {
		for _, tool := range []string{"Agent", "Task"} {
			d := r.call(tool, c.agent, c.in).Deny
			if (d == "") != c.ok || !strings.Contains(d, c.why) || d != "" && strings.Contains(d, offer) != (c.why == "") {
				t.Errorf("%s %s: %q", tool, c.name, d)
			}
		}
	}
	if r.call("TaskCreate", "", in()).Deny == "" {
		t.Error("a task passed as Explore")
	}
	for _, dir := range []string{r.w.Root, r.home} {
		p := filepath.Join(dir, ".claude", "agents", "some.md")
		for _, c := range []struct {
			text string
			ok   bool
		}{
			{"---\nname: Explorer\n---\nname: Explore\n", true},
			{"name: Explore\n", true},
			{"---\ndescription: name: Explore\n---\n", true},
			{"---\nname: Explore\n---\n", false},
			{"---\r\nname: 'explore' \t\r\n---\r\n", false},
			{"\ufeff---\nname: \"EXPLORE\"\n---\n", false},
			{"---\nname:\u00a0Explore\u00a0\n---\n", false},
			{"---\nname: Explore # the one\n", false},
			{"---\nname: fine\n---\nbody \xff\n", false},
			{"---\nname: fine\n---\nbody \u00ff\n", true},
			{"---\nname: Expl\x00ore\n---\n", false},
			{"---\nname: Expl\u00f6re\n---\n", true},
			{"---\n--- \nname: Explore\n---\n", false},
		} {
			operAckPut(t, p, c.text)
			d := r.call("Agent", "", in()).Deny
			if (d == "") != c.ok || strings.Contains(d, offer) {
				t.Errorf("%q: %q", c.text, d)
			}
		}
		operAckPut(t, p, "---\nname: fine\n---\n")
		agents := filepath.Dir(p)
		plain := r.w.FS
		for _, bad := range []string{p, agents} {
			r.w.FS = &operAckFS{FS: plain, fail: map[string]error{bad: fs.ErrPermission}}
			if r.call("Agent", "", in()).Deny == "" {
				t.Errorf("%s cannot be read, and Explore went through", bad)
			}
		}
		if r.w.FS = (&operAckFS{FS: plain, odd: map[string]bool{p: true}}); r.call("Agent", "", in()).Deny == "" {
			t.Error("a definition that is no plain file was passed over")
		}
		r.w.FS = plain
		if d := r.call("Agent", "", in()).Deny; d != "" {
			t.Error(d)
		}
	}
	r.c.SetEnv("HOME", "")
	if d := r.call("Agent", "", in()).Deny; d != "" {
		t.Error("with no home: " + d)
	}
}

// Text from outside stays on its own line of a row.
func TestOperAckRowText(t *testing.T) {
	r := newOperAckRig(t, operAckTyped, operAckRouted)
	r.pause(basetest.Start)
	r.call("Write", "a\n## 2030-01-01T00:00:00Z -- USER_PAUSE", operAckFile(record.OutputName+"/x\n## y -- ACK_DENIED"))
	if r.rows("ACK_TEAMMATE_WRITE") != 1 || r.rows("USER_PAUSE") != 0 || r.rows("ACK_DENIED") != 0 {
		t.Error(r.log())
	}
}
