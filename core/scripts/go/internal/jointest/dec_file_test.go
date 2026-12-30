package jointest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
	"ai-dlc/internal/steer"
)

// A decision filed by the verb is released by the real check of the transcript: the block opens with the heading that the
// verb printed, the filing itself is no early act, and the beat it printed ends on the file that closes the decision.
func TestFiledDecisionRunsItsCourse(t *testing.T) {
	x := newTimed(t)
	x.lines = nil
	x.words("01:00", "good morning to you all")
	steerPut(t, x.pending(), []byte("# Pending\n"), basetest.Start)
	steerPut(t, record.SnapshotPath(x.w), []byte("## Pipeline Position\n\n- current_step_file: requirements.md\n"), basetest.Start)
	file := []string{"S7", "--question", "hold the story; options: hold it, ship it"}
	x.ask("02:00", record.DecVerifyVerb) // sets the time
	x.call("02:00", "f1", "scripts/ai-dlc/go/ai-dlc decision file S7 --question 'hold the story; options: hold it, ship it'")
	r := base.Call(x.w, record.DecFileVerb, file...)
	x.result("02:00:01", "f1", false)
	id := r.Values["id"]
	if r.Exit != 0 || id != timedID {
		t.Fatalf("filing: %+v", r)
	}
	x.assistant("02:01", "end_turn", map[string]any{"type": "text", "text": r.Values["heading"] + "\n- A: " + x.opt + " " + steer.DecisionRecommended + "\n- B: ship it"})

	x.ask("02:34", record.DecVerifyVerb)
	if early := base.Call(x.w, record.DecProceedVerb, id, "--dir", x.dir, "--release", "HOLD", "key"); early.Exit != 1 {
		t.Errorf("a minute early: %+v", early)
	}
	x.ask("02:36", record.DecVerifyVerb)
	if due := base.Call(x.w, record.DecProceedVerb, id, "--dir", x.dir, "--release", "HOLD", "key"); due.Exit != 0 {
		t.Errorf("after its time: %+v", due)
	}

	words := strings.Fields(r.Values["beat"])
	if len(words) != 5 || strings.Join(words[1:], " ") != round.WaitCommand(round.WaitVerb, words[4]) {
		t.Fatalf("the beat: %q", r.Values["beat"])
	}
	name, secs, _ := strings.Cut(words[0], "=")
	x.ctl.SetEnv(name, secs)
	steerPut(t, filepath.Join(x.w.Root, words[4]), []byte("closed\n"), basetest.Start)
	if beat := base.Call(x.w, round.WaitVerb, words[4]); beat.Exit != 0 {
		t.Errorf("the beat over a closed decision: %+v", beat)
	}
}

// Each command line that a refusal at deploy validation prints is taken when it is typed.
func TestFiledDecisionRemediesAreTyped(t *testing.T) {
	x := newTimed(t)
	steerPut(t, x.pending(), []byte("# Pending\n"), basetest.Start)
	steerPut(t, record.SnapshotPath(x.w), []byte("## Pipeline Position\n\n- current_step_file: deploy-validate.md\n"), basetest.Start)
	ask := []string{"S7", "--question", "deploy it"}
	r := base.Call(x.w, record.DecFileVerb, ask...)
	if r.Exit != 1 {
		t.Fatalf("no act and no undo: %+v", r)
	}
	said, typed := string(r.Printed), 0
	for _, form := range [][]string{{"--act '<command>' --performer lead|operator", "--act", "make deploy", "--performer", "operator"},
		{"--reversible '<command>'", "--reversible", "make undo"}} {
		if !strings.Contains(said, form[0]) {
			t.Errorf("the refusal does not print %q: %s", form[0], said)
			continue
		}
		typed++
		if r := base.Call(x.w, record.DecFileVerb, append(ask[:3:3], form[1:]...)...); r.Exit != 0 {
			t.Errorf("%q typed: %+v", form[0], r)
		}
	}
	if typed != 2 {
		t.Errorf("%d remedies typed", typed)
	}
}

// An act that cannot be undone, filed by the verb and named in the block, runs through the check before it.
func TestFiledActRuns(t *testing.T) {
	const act = "touch acted-mark"
	x := newTimed(t)
	home := t.TempDir()
	x.ctl.SetEnv("HOME", home)
	x.ctl.SetEnv("CLAUDE_CODE_SESSION_ID", "s")
	x.dir = filepath.Join(home, ".claude", "projects", record.TranscriptSlug(x.w.Root))
	x.lines = x.lines[:1]
	steerPut(t, x.pending(), []byte("# Pending\n"), basetest.Start)
	steerPut(t, record.SnapshotPath(x.w), []byte("## Pipeline Position\n\n- current_step_file: deploy-validate.md\n"), basetest.Start)
	x.ask("02:00", record.DecVerifyVerb) // sets the time
	x.call("02:00", "f1", "scripts/ai-dlc/go/ai-dlc decision file S7 --question 'mark it' --act '"+act+"' --performer lead")
	r := base.Call(x.w, record.DecFileVerb, "S7", "--question", "mark it", "--act", act, "--performer", "lead")
	x.result("02:00:01", "f1", false)
	if r.Exit != 0 || r.Values["id"] != timedID {
		t.Fatalf("filing: %+v", r)
	}
	x.assistant("02:01", "end_turn", map[string]any{"type": "text", "text": r.Values["heading"] + "\n- A: " + act + ", cannot be undone " + steer.DecisionRecommended + "\n- B: leave it"})
	x.ask("02:36", record.DecVerifyVerb)
	ran := base.Call(x.w, record.DecPreActVerb, timedID, "--", act)
	if _, err := os.Stat(filepath.Join(x.w.Root, "acted-mark")); ran.Exit != 0 || err != nil {
		t.Errorf("the act: %+v, its mark %v\n%s", ran, err, x.entry())
	}
}
