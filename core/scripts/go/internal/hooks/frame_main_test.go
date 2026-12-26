package hooks

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// frameWorld is a test World whose Sleep BLOCKS until the test lets the process clock run out (basetest's
// own Sleep returns at once, which would end the clock before the first row). expire is safe to call twice.
func frameWorld(t *testing.T) (w base.World, c *basetest.Control, expire func()) {
	t.Helper()
	frameNoneAttached(t)
	w, c = basetest.World(t)
	tick := make(chan struct{})
	var once sync.Once
	expire = func() { once.Do(func() { close(tick) }) }
	w.Sleep = func(time.Duration) { <-tick }
	t.Cleanup(expire)
	return w, c, expire
}

// frameNoneAttached makes the table's rows empty of functions for one test, whatever the hook units of this
// package attached from their init: a test of the frame runs only the rows it sets itself, and no real
// check. Only the first call in a test empties: frameSet and frameWorld both call it, in either order.
func frameNoneAttached(t *testing.T) {
	t.Helper()
	basetest.Alone(t)
	frameMu.Lock()
	defer frameMu.Unlock()
	if frameEmptied[t.Name()] {
		return
	}
	frameEmptied[t.Name()] = true
	old := frameAttached
	frameAttached = map[frameKey]func(w base.World, p Payload) Answer{}
	t.Cleanup(func() {
		frameMu.Lock()
		defer frameMu.Unlock()
		frameAttached = old
		delete(frameEmptied, t.Name())
	})
}

var frameEmptied = map[string]bool{}

// frameSet gives a row a function for one test, without Attach's refusal of a second one.
func frameSet(t *testing.T, check, event string, phase int, f func(w base.World, p Payload) Answer) {
	t.Helper()
	frameNoneAttached(t)
	k := frameKey{check, event, phase}
	if !frameHasRow(k) {
		t.Fatalf("the table has no row %v", k)
	}
	frameMu.Lock()
	frameAttached[k] = f
	frameMu.Unlock()
}

func frameBytes(t *testing.T, dir, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", dir, name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// frameOne asserts standard output is exactly one JSON object and returns it.
func frameOne(t *testing.T, out string) map[string]any {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(out))
	var o map[string]any
	if err := dec.Decode(&o); err != nil {
		t.Fatalf("standard output is not a JSON object: %v: %q", err, out)
	}
	if dec.More() {
		t.Fatalf("more than one value on standard output: %q", out)
	}
	return o
}

func frameSpecOf(o map[string]any) map[string]any {
	s, _ := o["hookSpecificOutput"].(map[string]any)
	return s
}

func frameStr(m map[string]any, k string) string {
	s, _ := m[k].(string)
	return s
}

// With nothing attached every payload on record gets exit 0 and says nothing: one empty object, and no
// output at all on the two compaction events.
func TestFrameNothingAttached(t *testing.T) {
	n := 0
	for _, dir := range []string{"payloads", "built"} {
		files, err := filepath.Glob(filepath.Join("testdata", dir, "*.json"))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			n++
			raw, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			p, err := frameParse(raw)
			if err != nil {
				t.Fatalf("%s: %v", f, err)
			}
			w, c, _ := frameWorld(t)
			c.SetStdin(raw)
			if exit := frameMain(w, []string{p.Event}); exit != 0 {
				t.Errorf("%s: exit %d", f, exit)
			}
			want := "{}\n"
			if p.Event == evPreC || p.Event == evPostC {
				want = ""
			}
			if c.Stdout() != want || c.Stderr() != "" {
				t.Errorf("%s: stdout %q stderr %q; want %q and nothing", f, c.Stdout(), c.Stderr(), want)
			}
		}
	}
	if n < 20 {
		t.Fatalf("read %d payload files; the recordings are missing", n)
	}
}

// One deny among allows refuses the call, every phase-1 row still runs, and no phase-2 row does.
func TestFrameDenyAmongAllows(t *testing.T) {
	var ran []string
	var mu sync.Mutex
	mark := func(s string) { mu.Lock(); ran = append(ran, s); mu.Unlock() }
	frameSet(t, "foreground-budget", evPre, 1, func(base.World, Payload) Answer {
		mark("fb")
		return Answer{Allow: "fine", Context: "ctx-fb"}
	})
	frameSet(t, "commit-inflight-guard", evPre, 1, func(base.World, Payload) Answer {
		mark("cig")
		return Answer{Deny: "first reason"}
	})
	frameSet(t, "advisor-gate", evPre, 1, func(base.World, Payload) Answer {
		mark("ag1")
		return Answer{Deny: "second reason"}
	})
	frameSet(t, "recover-gate", evPre, 1, func(base.World, Payload) Answer { mark("rg1"); return Answer{} })
	frameSet(t, "advisor-gate", evPre, 2, func(base.World, Payload) Answer {
		mark("ag2")
		return Answer{Allow: "late", Rewrite: json.RawMessage(`{"command":"x"}`)}
	})
	// A row registered on another name must not run for Bash.
	frameSet(t, "core-guard", evPre, 1, func(base.World, Payload) Answer { mark("core"); return Answer{Deny: "wrong row"} })

	w, c, _ := frameWorld(t)
	c.SetStdin(frameBytes(t, "payloads", "PreToolUse-Bash"))
	if exit := frameMain(w, []string{evPre}); exit != 0 {
		t.Fatalf("exit %d, stderr %q", exit, c.Stderr())
	}
	if got := strings.Join(ran, ","); got != "fb,cig,ag1,rg1" {
		t.Errorf("rows that ran: %s; want fb,cig,ag1,rg1", got)
	}
	spec := frameSpecOf(frameOne(t, c.Stdout()))
	if frameStr(spec, "permissionDecision") != "deny" ||
		frameStr(spec, "permissionDecisionReason") != "first reason"+frameJoin+"second reason" {
		t.Errorf("answer %v", spec)
	}
	if _, has := spec["updatedInput"]; has {
		t.Error("a rewrite beside a deny")
	}
	if frameStr(spec, "additionalContext") != "ctx-fb" || frameStr(spec, "hookEventName") != evPre {
		t.Errorf("context or event name lost: %v", spec)
	}
}

// Phase 2 runs one row at a time on the call as rewritten so far; a deny there ends it and drops the rewrite.
func TestFramePhaseTwo(t *testing.T) {
	rewritten := `{"command":"echo rewritten"}`
	t.Run("rewrite reaches the next row", func(t *testing.T) {
		var seenInput, seenRaw string
		frameSet(t, "advisor-gate", evPre, 2, func(base.World, Payload) Answer {
			return Answer{Rewrite: json.RawMessage(rewritten)}
		})
		frameSet(t, "recover-gate", evPre, 2, func(_ base.World, p Payload) Answer {
			seenInput, seenRaw = string(p.ToolInput), string(p.Raw)
			return Answer{}
		})
		w, c, _ := frameWorld(t)
		c.SetStdin(frameBytes(t, "payloads", "PreToolUse-Bash"))
		if exit := frameMain(w, []string{evPre}); exit != 0 {
			t.Fatalf("exit %d", exit)
		}
		if seenInput != rewritten || !strings.Contains(seenRaw, "echo rewritten") {
			t.Errorf("the next row saw input %q; Raw holds the rewrite: %v", seenInput, strings.Contains(seenRaw, "echo rewritten"))
		}
		spec := frameSpecOf(frameOne(t, c.Stdout()))
		got, _ := json.Marshal(spec["updatedInput"])
		if string(got) != rewritten {
			t.Errorf("updatedInput %s", got)
		}
		if _, has := spec["permissionDecision"]; has {
			t.Errorf("a rewrite turned into a decision: %v", spec)
		}
	})
	t.Run("a deny ends phase 2", func(t *testing.T) {
		later := false
		frameSet(t, "advisor-gate", evPre, 2, func(base.World, Payload) Answer {
			return Answer{Deny: "held", Rewrite: json.RawMessage(rewritten)}
		})
		frameSet(t, "recover-gate", evPre, 2, func(base.World, Payload) Answer { later = true; return Answer{Allow: "ok"} })
		w, c, _ := frameWorld(t)
		c.SetStdin(frameBytes(t, "payloads", "PreToolUse-Bash"))
		frameMain(w, []string{evPre})
		spec := frameSpecOf(frameOne(t, c.Stdout()))
		if later || frameStr(spec, "permissionDecision") != "deny" || spec["updatedInput"] != nil {
			t.Errorf("later row ran: %v; answer %v", later, spec)
		}
	})
}

// A row that panics could not run: a row that can deny refuses the call, any other row's failure is a
// message; the rows beside it still run.
func TestFrameRowPanics(t *testing.T) {
	t.Run("can deny", func(t *testing.T) {
		after := false
		frameSet(t, "foreground-budget", evPre, 1, func(base.World, Payload) Answer { panic("boom") })
		frameSet(t, "commit-inflight-guard", evPre, 1, func(base.World, Payload) Answer { after = true; return Answer{} })
		w, c, _ := frameWorld(t)
		c.SetStdin(frameBytes(t, "payloads", "PreToolUse-Bash"))
		if exit := frameMain(w, []string{evPre}); exit != 0 {
			t.Fatalf("exit %d", exit)
		}
		spec := frameSpecOf(frameOne(t, c.Stdout()))
		if !after || frameStr(spec, "permissionDecision") != "deny" ||
			frameStr(spec, "permissionDecisionReason") != "foreground-budget could not run: boom" {
			t.Errorf("next row ran: %v; answer %v", after, spec)
		}
	})
	t.Run("cannot deny", func(t *testing.T) {
		frameSet(t, "artifact-path-guard", evPost, 1, func(base.World, Payload) Answer { panic("boom") })
		w, c, _ := frameWorld(t)
		c.SetStdin(frameBytes(t, "payloads", "PostToolUse-Bash"))
		if exit := frameMain(w, []string{evPost}); exit != 0 {
			t.Fatalf("exit %d", exit)
		}
		o := frameOne(t, c.Stdout())
		if frameStr(o, "systemMessage") != "artifact-path-guard could not run: boom" || o["decision"] != nil {
			t.Errorf("answer %v", o)
		}
	})
}

// A row still running when the process clock runs out could not run, and neither could the rows after it.
func TestFrameClockRunsOut(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	defer close(release)
	frameSet(t, "foreground-budget", evPre, 1, func(base.World, Payload) Answer {
		close(started)
		<-release
		return Answer{Allow: "too late"}
	})
	neverRan := true
	frameSet(t, "commit-inflight-guard", evPre, 1, func(base.World, Payload) Answer { neverRan = false; return Answer{} })
	w, c, expire := frameWorld(t)
	go func() { <-started; expire() }()
	c.SetStdin(frameBytes(t, "payloads", "PreToolUse-Bash"))
	if exit := frameMain(w, []string{evPre}); exit != 0 {
		t.Fatalf("exit %d", exit)
	}
	spec := frameSpecOf(frameOne(t, c.Stdout()))
	want := "foreground-budget could not run: " + frameTimeUp + frameJoin + "commit-inflight-guard could not run: " + frameTimeUp
	if !neverRan || frameStr(spec, "permissionDecision") != "deny" || frameStr(spec, "permissionDecisionReason") != want {
		t.Errorf("row after the clock ran: %v; answer %v", !neverRan, spec)
	}

	t.Run("a row that cannot deny", func(t *testing.T) {
		started := make(chan struct{})
		release := make(chan struct{})
		defer close(release)
		frameSet(t, "pause", evPrompt, 1, func(base.World, Payload) Answer { close(started); <-release; return Answer{} })
		w, c, expire := frameWorld(t)
		go func() { <-started; expire() }()
		c.SetStdin(frameBytes(t, "payloads", "UserPromptSubmit"))
		if exit := frameMain(w, []string{evPrompt}); exit != 0 {
			t.Fatalf("exit %d", exit)
		}
		o := frameOne(t, c.Stdout())
		if frameStr(o, "systemMessage") != "pause could not run: "+frameTimeUp || o["decision"] != nil {
			t.Errorf("answer %v", o)
		}
	})
}

// A stop that was already held once is let through when `continue` cannot run, and only then.
func TestFrameStopLetThrough(t *testing.T) {
	for _, c := range []struct {
		name, payload string
		f             func(base.World, Payload) Answer
		block         bool
	}{
		{"cannot run, first stop", "Stop-first", func(base.World, Payload) Answer { panic("boom") }, true},
		{"cannot run, already held", "Stop-active", func(base.World, Payload) Answer { panic("boom") }, false},
		{"a deny, already held", "Stop-active", func(base.World, Payload) Answer { return Answer{Deny: "keep going"} }, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			frameSet(t, "continue", evStop, 1, c.f)
			w, ctl, _ := frameWorld(t)
			ctl.SetStdin(frameBytes(t, "payloads", c.payload))
			if exit := frameMain(w, []string{evStop}); exit != 0 {
				t.Fatalf("exit %d", exit)
			}
			o := frameOne(t, ctl.Stdout())
			if got := o["decision"] == "block"; got != c.block {
				t.Errorf("blocked %v, want %v: %v", got, c.block, o)
			}
			if !c.block && !strings.Contains(frameStr(o, "systemMessage"), "continue could not run: boom") {
				t.Errorf("the failure is not in the message: %v", o)
			}
		})
	}
}

func framePanics(f func()) (msg string) {
	defer func() {
		if v := recover(); v != nil {
			msg = fmt.Sprint(v)
		}
	}()
	f()
	return ""
}

// Attach refuses a row the table does not have, a row that is taken, and no function.
func TestFrameAttach(t *testing.T) {
	ok := func(base.World, Payload) Answer { return Answer{} }
	frameNoneAttached(t)
	if m := framePanics(func() { Attach("pause", evPrompt, 1, ok) }); m != "" {
		t.Fatalf("a good attach panicked: %s", m)
	}
	if frameFuncOf(Row{Check: "pause", Event: evPrompt, Phase: 1}) == nil {
		t.Fatal("the attached function is not found")
	}
	for name, f := range map[string]func(){
		"twice":         func() { Attach("pause", evPrompt, 1, ok) },
		"no such check": func() { Attach("pauze", evPrompt, 1, ok) },
		"wrong event":   func() { Attach("pause", evStop, 1, ok) },
		"wrong phase":   func() { Attach("pause", evPrompt, 2, ok) },
		"no function":   func() { Attach("notify", evNotify, 1, nil) },
	} {
		if framePanics(f) == "" {
			t.Errorf("%s: Attach did not panic", name)
		}
	}
	for _, s := range FrameUnattached() {
		if s == "pause "+evPrompt+" 1" {
			t.Error("an attached row is listed as unattached")
		}
	}
	if len(FrameUnattached()) != len(frameTable)-1 {
		t.Errorf("%d rows unattached of %d with one attached", len(FrameUnattached()), len(frameTable))
	}
}

// frameCountFS counts every call that would change the disk.
type frameCountFS struct {
	base.FS
	n *int
}

func (f frameCountFS) WriteFile(p string, data []byte, mode uint32) error {
	*f.n++
	return f.FS.WriteFile(p, data, mode)
}

func (f frameCountFS) Mkdir(p string, mode uint32) error {
	*f.n++
	return f.FS.Mkdir(p, mode)
}

func (f frameCountFS) Append(p string, data []byte, mode uint32) error {
	*f.n++
	return f.FS.Append(p, data, mode)
}

// The capture switch: off writes nothing; on writes the bytes as received; a directory that cannot be
// written changes no answer.
func TestFrameCaptureSwitch(t *testing.T) {
	raw := frameBytes(t, "payloads", "PreToolUse-Bash")
	frameSet(t, "foreground-budget", evPre, 1, func(base.World, Payload) Answer { return Answer{Deny: "no"} })
	writes := 0
	run := func(dir string) (string, base.World) {
		w, c, _ := frameWorld(t)
		writes = 0
		w.FS = frameCountFS{w.FS, &writes}
		if dir != "" {
			if !filepath.IsAbs(dir) {
				dir = filepath.Join(w.Root, dir)
			}
			c.SetEnv(frameCaptureEnv, dir)
		}
		c.SetStdin(raw)
		if exit := frameMain(w, []string{evPre}); exit != 0 {
			t.Fatalf("exit %d", exit)
		}
		return c.Stdout(), w
	}
	plain, _ := run("")
	if writes != 0 {
		t.Errorf("the switch is off and the frame made %d writes", writes)
	}
	on, w := run("cap")
	if writes == 0 {
		t.Error("the switch is on and the counting file system saw no write")
	}
	files, _ := filepath.Glob(filepath.Join(w.Root, "cap", "PreToolUse-*.json"))
	if len(files) != 1 {
		t.Fatalf("the switch is on: %d files written, want 1", len(files))
	}
	if got, _ := os.ReadFile(files[0]); !bytes.Equal(got, raw) {
		t.Error("the captured bytes differ from the payload")
	}
	blocked := filepath.Join(t.TempDir(), "a-file")
	if err := os.WriteFile(blocked, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	unwritable, _ := run(filepath.Join(blocked, "under"))
	if on != plain || unwritable != plain {
		t.Errorf("capture changed the answer:\n off %q\n on %q\n unwritable %q", plain, on, unwritable)
	}
	if !strings.Contains(plain, `"deny"`) {
		t.Errorf("the control answer is not the deny: %q", plain)
	}
}

// The note `launch` hands over stands ahead of the rows' messages, and a deny beside it is kept.
func TestFrameNote(t *testing.T) {
	frameSet(t, "foreground-budget", evPre, 1, func(base.World, Payload) Answer { return Answer{Deny: "no", Message: "row message"} })
	w, c, _ := frameWorld(t)
	c.SetEnv(frameNoteEnv, "an earlier build is answering")
	c.SetStdin(frameBytes(t, "payloads", "PreToolUse-Bash"))
	frameMain(w, []string{evPre})
	o := frameOne(t, c.Stdout())
	if frameStr(o, "systemMessage") != "an earlier build is answering"+frameJoin+"row message" ||
		frameStr(frameSpecOf(o), "permissionDecision") != "deny" {
		t.Errorf("answer %v", o)
	}
}

// A payload that cannot be read or names no event: nothing on standard output, one line on standard error,
// exit 2 where the call could be a tool call and 1 where the registration says it is not.
func TestFrameUnreadablePayload(t *testing.T) {
	for _, c := range []struct {
		name, stdin string
		args        []string
		exit        int
	}{
		{"not JSON, tool call", "not json", []string{evPre}, 2},
		{"not JSON, stop", "not json", []string{evStop}, 1},
		{"not JSON, compaction", "not json", []string{evPreC}, 1},
		{"not JSON, no argument", "not json", nil, 2},
		{"not JSON, unknown argument", "not json", []string{"Bogus"}, 2},
		{"empty", "", []string{evPrompt}, 1},
		{"an array", "[1]", []string{evPre}, 2},
		{"no event, no argument", "{}", nil, 2},
		{"unknown event, no argument", `{"hook_event_name":"Bogus"}`, nil, 2},
	} {
		w, ctl, _ := frameWorld(t)
		ctl.SetStdin([]byte(c.stdin))
		exit := frameMain(w, c.args)
		if exit != c.exit || ctl.Stdout() != "" || !strings.HasPrefix(ctl.Stderr(), frameProgram+": ") ||
			strings.Count(ctl.Stderr(), "\n") != 1 {
			t.Errorf("%s: exit %d (want %d), stdout %q, stderr %q", c.name, exit, c.exit, ctl.Stdout(), ctl.Stderr())
		}
	}
	// The registration's argument decides only the exit: a payload with no event is not run as that event.
	w, ctl, _ := frameWorld(t)
	ctl.SetStdin([]byte("{}"))
	if exit := frameMain(w, []string{evStop}); exit != 1 || ctl.Stdout() != "" {
		t.Errorf("no event in the payload, Stop registered: exit %d stdout %q stderr %q", exit, ctl.Stdout(), ctl.Stderr())
	}
	// The nearest misses answer: a payload that names its event with no argument at all, and a payload whose
	// event differs from the registration's (the payload's is used, and a message says so).
	w, ctl, _ = frameWorld(t)
	ctl.SetStdin(frameBytes(t, "payloads", "Stop-first"))
	if exit := frameMain(w, nil); exit != 0 || ctl.Stdout() != "{}\n" || ctl.Stderr() != "" {
		t.Errorf("a good payload, no argument: exit %d stdout %q stderr %q", exit, ctl.Stdout(), ctl.Stderr())
	}
	ran := ""
	var deadline time.Time
	frameSet(t, "continue", evStop, 1, func(_ base.World, p Payload) Answer { ran, deadline = p.Event, p.Deadline; return Answer{} })
	w, ctl, expire := frameWorld(t)
	// The clock that counts is the payload event's: every wait the frame asks of the clock is recorded.
	sleeps := make(chan time.Duration, 8)
	hold := make(chan struct{})
	t.Cleanup(func() { close(hold) })
	w.Sleep = func(d time.Duration) { sleeps <- d; <-hold }
	_ = expire
	ctl.SetStdin(frameBytes(t, "payloads", "Stop-first"))
	exit := frameMain(w, []string{evPre})
	o := frameOne(t, ctl.Stdout())
	if exit != 0 || ran != evStop || !strings.Contains(frameStr(o, "systemMessage"), evPre) {
		t.Errorf("disagreement: exit %d, the row saw %q, answer %v", exit, ran, o)
	}
	stopClock := time.Duration(FrameLimit(evStop))*time.Second - frameClockMargin
	if !deadline.Equal(basetest.Start.Add(stopClock)) {
		t.Errorf("disagreement: the row's Deadline is %v, want the Stop clock's end %v", deadline, basetest.Start.Add(stopClock))
	}
	asked := map[time.Duration]bool{}
	for i := 0; i < 2; i++ {
		select {
		case d := <-sleeps:
			asked[d] = true
		case <-time.After(time.Minute): // bounds a failure only: both waits are asked before any row runs
			t.Fatalf("disagreement: the frame asked the clock for %v only", asked)
		}
	}
	preClock := time.Duration(FrameLimit(evPre))*time.Second - frameClockMargin
	if !asked[stopClock] || !asked[preClock] || stopClock == preClock {
		t.Errorf("disagreement: the frame asked the clock for %v; want %v (the registration's) and %v (the payload's)", asked, preClock, stopClock)
	}
}

// A failure of the frame itself exits by the event: 2 on a tool call, 1 elsewhere.
func TestFrameOwnFailure(t *testing.T) {
	for payload, want := range map[string]int{"PreToolUse-Bash": 2, "Stop-first": 1, "PreCompact-manual": 1, "UserPromptSubmit": 1} {
		w, c, _ := frameWorld(t)
		env := w.Env
		w.Env = func(name string) string {
			if name == frameNoteEnv {
				panic("the frame broke")
			}
			return env(name)
		}
		c.SetStdin(frameBytes(t, "payloads", payload))
		// The registration's argument is deliberately absent: the exit follows the payload's event.
		exit := frameMain(w, nil)
		if exit != want || c.Stdout() != "" || !strings.HasPrefix(c.Stderr(), frameProgram+": ") {
			t.Errorf("%s: exit %d (want %d), stdout %q, stderr %q", payload, exit, want, c.Stdout(), c.Stderr())
		}
	}
}

// What a row prints on its own standard output never reaches the harness; each row is told how much context
// is left and a time to answer by that is never later than the frame's own.
func TestFrameRowWorld(t *testing.T) {
	var first, second, held Payload
	frameSet(t, "foreground-budget", evPre, 1, func(w base.World, p Payload) Answer {
		first = p
		fmt.Fprintln(w.Stdout, `{"stray":"object"}`)
		if err := w.FS.WriteFile("row-wrote.txt", []byte("x"), 0o600); err != nil {
			panic(err)
		}
		return Answer{Context: strings.Repeat("c", 100)}
	})
	frameSet(t, "commit-inflight-guard", evPre, 1, func(_ base.World, p Payload) Answer { second = p; return Answer{} })
	frameSet(t, "advisor-gate", evPre, 2, func(_ base.World, p Payload) Answer { held = p; return Answer{} })
	w, c, _ := frameWorld(t)
	c.SetStdin(frameBytes(t, "payloads", "PreToolUse-Bash"))
	if exit := frameMain(w, []string{evPre}); exit != 0 {
		t.Fatalf("exit %d: %s", exit, c.Stdout())
	}
	o := frameOne(t, c.Stdout())
	if o["stray"] != nil || strings.Contains(c.Stdout(), "stray") {
		t.Errorf("a row's own output reached standard output: %q", c.Stdout())
	}
	if _, err := os.Stat(filepath.Join(w.Root, "row-wrote.txt")); err != nil {
		t.Errorf("a row's write through the World did not happen: %v", err)
	}
	if first.ContextLeft != FrameContextCap || second.ContextLeft != FrameContextCap-100-len(frameJoin) {
		t.Errorf("ContextLeft %d then %d", first.ContextLeft, second.ContextLeft)
	}
	end := basetest.Start.Add(time.Duration(FrameLimit(evPre))*time.Second - frameClockMargin)
	if !first.Deadline.Equal(end) {
		t.Errorf("a row with no bound: Deadline %v, want the frame's own %v", first.Deadline, end)
	}
	if want := basetest.Start.Add(315 * time.Second); !held.Deadline.Equal(want) || held.Deadline.After(end) {
		t.Errorf("a row with a bound: Deadline %v, want %v, never after %v", held.Deadline, want, end)
	}
	if first.Event != evPre || first.MatchField != "Bash" || first.ToolName != "Bash" {
		t.Errorf("the row's payload: event %q match field %q tool %q", first.Event, first.MatchField, first.ToolName)
	}
}

// A row that panics with no text at all still could not run: the call is refused.
func TestFrameRowPanicsWithNoText(t *testing.T) {
	for name, v := range map[string]any{"an empty string": "", "an error with no text": errors.New(""), "only spaces": "  "} {
		frameSet(t, "foreground-budget", evPre, 1, func(base.World, Payload) Answer { panic(v) })
		w, c, _ := frameWorld(t)
		c.SetStdin(frameBytes(t, "payloads", "PreToolUse-Bash"))
		if exit := frameMain(w, []string{evPre}); exit != 0 {
			t.Fatalf("%s: exit %d", name, exit)
		}
		spec := frameSpecOf(frameOne(t, c.Stdout()))
		if frameStr(spec, "permissionDecision") != "deny" ||
			frameStr(spec, "permissionDecisionReason") != "foreground-budget could not run: it panicked with no text" {
			t.Errorf("%s: answer %v", name, spec)
		}
	}
}

type frameBrokenWriter struct{}

func (frameBrokenWriter) Write([]byte) (int, error) { return 0, errors.New("the pipe is gone") }

// An answer that cannot be written is a failure of the frame, with the event's exit: never exit 0 and
// silence, which the harness reads as "nothing to say".
func TestFrameAnswerCannotBeWritten(t *testing.T) {
	for payload, want := range map[string]int{"PreToolUse-Bash": 2, "Stop-first": 1} {
		p := frameReadPayload(t, "payloads", payload)
		frameSet(t, "foreground-budget", evPre, 1, func(base.World, Payload) Answer { return Answer{Deny: "no"} })
		frameSet(t, "continue", evStop, 1, func(base.World, Payload) Answer { return Answer{Deny: "go on"} })
		w, c, _ := frameWorld(t)
		w.Stdout = frameBrokenWriter{}
		c.SetStdin(frameBytes(t, "payloads", payload))
		exit := frameMain(w, []string{p.Event})
		if exit != want || !strings.HasPrefix(c.Stderr(), frameProgram+": the answer could not be written") {
			t.Errorf("%s: exit %d (want %d), stderr %q", payload, exit, want, c.Stderr())
		}
	}
}

type frameEndlessReader struct{ release chan struct{} }

func (r frameEndlessReader) Read([]byte) (int, error) { <-r.release; return 0, io.EOF }

// A payload that never ends does not hold the program past its clock: the frame fails with the exit of the
// registration's event.
func TestFramePayloadNeverEnds(t *testing.T) {
	for arg, want := range map[string]int{evPre: 2, evStop: 1, "": 2} {
		w, c, expire := frameWorld(t)
		release := make(chan struct{})
		t.Cleanup(func() { close(release) })
		w.Stdin = frameEndlessReader{release}
		expire()
		var args []string
		if arg != "" {
			args = []string{arg}
		}
		exit := frameMain(w, args)
		if exit != want || c.Stdout() != "" || c.Stderr() != frameProgram+": the payload did not end in time\n" {
			t.Errorf("registered on %q: exit %d (want %d), stdout %q, stderr %q", arg, exit, want, c.Stdout(), c.Stderr())
		}
	}
}

// A rewrite that is JSON and no object is not a tool input: the row could not run.
func TestFrameRewriteMustBeAnObject(t *testing.T) {
	for _, bad := range []string{`[1]`, `null`, `7`, `"x"`, `{`} {
		frameSet(t, "advisor-gate", evPre, 2, func(base.World, Payload) Answer { return Answer{Rewrite: json.RawMessage(bad)} })
		w, c, _ := frameWorld(t)
		c.SetStdin(frameBytes(t, "payloads", "PreToolUse-Bash"))
		frameMain(w, []string{evPre})
		spec := frameSpecOf(frameOne(t, c.Stdout()))
		if frameStr(spec, "permissionDecision") != "deny" || spec["updatedInput"] != nil ||
			frameStr(spec, "permissionDecisionReason") != "advisor-gate could not run: its rewrite is not a JSON object" {
			t.Errorf("rewrite %s: answer %v", bad, spec)
		}
	}
	// The nearest good form: an object with spaces around it.
	frameSet(t, "advisor-gate", evPre, 2, func(base.World, Payload) Answer { return Answer{Rewrite: json.RawMessage(" {\"command\":\"x\"}\n")} })
	w, c, _ := frameWorld(t)
	c.SetStdin(frameBytes(t, "payloads", "PreToolUse-Bash"))
	frameMain(w, []string{evPre})
	if spec := frameSpecOf(frameOne(t, c.Stdout())); spec["updatedInput"] == nil || spec["permissionDecision"] != nil {
		t.Errorf("an object as rewrite: answer %v", spec)
	}
}

// The second phase's rows share one wait, the largest among them (315 s): after the first of them used 200
// seconds, the next one's time to answer by is still the phase's start plus 315, not a wait of its own.
func TestFrameSecondPhaseSharesOneWait(t *testing.T) {
	var first, second Payload
	w, c, _ := frameWorld(t)
	frameSet(t, "advisor-gate", evPre, 2, func(_ base.World, p Payload) Answer {
		first = p
		c.Advance(200 * time.Second)
		return Answer{}
	})
	frameSet(t, "recover-gate", evPre, 2, func(_ base.World, p Payload) Answer { second = p; return Answer{} })
	// Time that passes in the first phase is not taken from the shared wait: it starts with the second.
	frameSet(t, "foreground-budget", evPre, 1, func(base.World, Payload) Answer { c.Advance(10 * time.Second); return Answer{} })
	c.SetStdin(frameBytes(t, "payloads", "PreToolUse-Bash"))
	if exit := frameMain(w, []string{evPre}); exit != 0 {
		t.Fatalf("exit %d", exit)
	}
	shared := basetest.Start.Add(325 * time.Second)
	if !first.Deadline.Equal(shared) || !second.Deadline.Equal(shared) {
		t.Errorf("Deadlines %v then %v; want both %v", first.Deadline, second.Deadline, shared)
	}
	if second.Deadline.After(shared) {
		t.Error("the second row was given a wait of its own")
	}
	// The limit counts the largest second-phase wait once, and adds first-phase waits up.
	rows := []Row{
		{Event: "E", Phase: 1, Wait: 10 * time.Second}, {Event: "E", Phase: 1, Wait: 5 * time.Second},
		{Event: "E", Phase: 2, Wait: 300 * time.Second}, {Event: "E", Phase: 2, Wait: 200 * time.Second},
	}
	if got := frameLimitOf(rows, nil, "E"); got != 345*time.Second {
		t.Errorf("limit %v, want 345s (10 + 5 + the larger of 300 and 200 + 30)", got)
	}
	if FrameLimit(evPre) != 355 {
		t.Errorf("PreToolUse limit %d, want 355", FrameLimit(evPre))
	}
}

// What a row writes on standard error goes out unchanged beside the frame's answer, with exit 0.
func TestFrameRowStandardErrorPassesThrough(t *testing.T) {
	line := "the advisor gate's net expired; the call goes on\n"
	frameSet(t, "advisor-gate", evPre, 2, func(w base.World, _ Payload) Answer {
		io.WriteString(w.Stderr, line)
		return Answer{Context: "c"}
	})
	w, c, _ := frameWorld(t)
	c.SetStdin(frameBytes(t, "payloads", "PreToolUse-Bash"))
	if exit := frameMain(w, []string{evPre}); exit != 0 {
		t.Fatalf("exit %d", exit)
	}
	if c.Stderr() != line {
		t.Errorf("standard error %q, want the row's line unchanged", c.Stderr())
	}
	if spec := frameSpecOf(frameOne(t, c.Stdout())); frameStr(spec, "additionalContext") != "c" {
		t.Errorf("answer %v", spec)
	}
}
