package hooks

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// sprintNulView is sprint 7 with a NUL byte on a line that nothing reads.
const sprintNulView = "sprint: 7\nstatus: in_progress\nx: \x00\n"

// sprintNulWorld is a project of an active pipeline whose two sprint status views each hold a NUL byte.
func sprintNulWorld(t *testing.T) (base.World, *basetest.Control) {
	t.Helper()
	basetest.Alone(t)
	w, c := writeTestWorld(t)
	for _, name := range []string{"sprint-status.json", "harness-origin.json"} {
		operAckPut(t, filepath.Join(w.Root, "core", "schemas", name), operRulingsFile(t, "core", "schemas", name))
	}
	operAckPut(t, record.SnapshotPath(w), "# Snapshot\n")
	for _, v := range record.SprintViews {
		operAckPut(t, record.SprintViewPath(w.Root, v), sprintNulView)
	}
	return w, c
}

// sprintNulCall sends one PreToolUse call through every row the program has attached and returns the decision it
// printed, "" for none, and the whole answer.
func sprintNulCall(t *testing.T, w base.World, c *basetest.Control, tool string, input map[string]any) (decision, out string) {
	t.Helper()
	payload, err := json.Marshal(map[string]any{
		"session_id": "s", "cwd": w.Root, "permission_mode": "default", "hook_event_name": evPre,
		"tool_name": tool, "tool_input": input, "tool_use_id": "t",
	})
	if err != nil {
		t.Fatal(err)
	}
	// The process clock must not run out before the rows do.
	tick := make(chan struct{})
	defer close(tick)
	w.Sleep = func(time.Duration) { <-tick }
	before := len(c.Stdout())
	c.SetStdin(payload)
	if exit := frameMain(w, []string{evPre}); exit != 0 {
		t.Errorf("%s: exit %d: %q", tool, exit, c.Stderr())
	}
	out = c.Stdout()[before:]
	return frameStr(frameSpecOf(frameOne(t, out)), "permissionDecision"), out
}

// The repair of a damaged status file is made by hand, so no check before a Write or an Edit of a view refuses it.
func TestSprintNulViewIsStillWritable(t *testing.T) {
	w, c := sprintNulWorld(t)
	for _, v := range record.SprintViews {
		at := record.SprintViewPath(w.Root, v)
		for tool, input := range map[string]map[string]any{
			"Write": {"file_path": at, "content": "sprint: 7\nstatus: in_progress\n"},
			"Edit":  {"file_path": at, "old_string": "x: \x00\n", "new_string": ""},
		} {
			if decision, out := sprintNulCall(t, w, c, tool, input); decision == "deny" {
				t.Errorf("%s of the %s view: %s", tool, v, out)
			}
		}
	}
	// The registered rows ran: the same call on the snapshot is refused.
	if decision, out := sprintNulCall(t, w, c, "Edit", map[string]any{"file_path": record.SnapshotPath(w), "old_string": "a", "new_string": "b"}); decision != "deny" {
		t.Errorf("an Edit of the snapshot: %s", out)
	}
}

// sprintNulHeld puts the NUL on the implementation view of a rig and holds that the strict reader refuses it, so a
// picker that read by that reader would find no series.
func sprintNulHeld(t *testing.T, w base.World) {
	t.Helper()
	operAckPut(t, record.SprintViewPath(w.Root, record.SprintImplementation), sprintNulView)
	if _, err := record.SprintNext(w, w.Root); err == nil || !strings.Contains(err.Error(), "it holds a NUL byte at line 3") {
		t.Fatalf("the strict reading: %v", err)
	}
}

// A stopped review series still denies the next dispatch over a view with a NUL byte; a series with one open pass
// lets it go.
func TestSprintNulStoppedSeriesDeniesDispatch(t *testing.T) {
	r := operConvergeRig(t)
	sprintNulHeld(t, r.w)
	acknowledge := frameFuncOf(Row{Check: operAckCheck, Event: evPre, Phase: 1})
	dispatch := func() Answer {
		return acknowledge(r.w, Payload{Event: evPre, ToolName: "Agent", SessionID: "s1", TranscriptPath: r.transcript, ToolInput: json.RawMessage(`{}`)})
	}
	r.pass(1, operOpenPass, "1", "0")
	if a := dispatch(); a.Deny != "" {
		t.Errorf("one open pass: %s", a.Deny)
	}
	r.pass(2, "DIVERGENT_HARD_BLOCK", "2", "0")
	if a := dispatch(); !strings.Contains(a.Deny, "HAS STOPPED (DIVERGENT)") {
		t.Errorf("a stopped series: %q %q", a.Deny, a.Context)
	}
}

// The Stop check raises the stop of a series over a view with a NUL byte, and none for a series with one open pass.
func TestSprintNulStoppedSeriesRaisedAtStop(t *testing.T) {
	basetest.Alone(t)
	read, rule := lifeSeriesRead, operConverge
	t.Cleanup(func() { lifeSeriesRead, operConverge = read, rule })
	lifeSeriesRead, operConverge = lifeSeriesLive, operConvergeLive
	r := newLifeRig(t)
	for _, name := range []string{"sprint-status.json", "harness-origin.json"} {
		r.put(filepath.Join(r.w.Root, "core", "schemas", name), lifeShipped(t, name))
	}
	sprintNulHeld(t, r.w)
	passes := &operAckRig{t: t, w: r.w}
	r.p.StopHookActive = true
	passes.pass(1, operOpenPass, "1", "0")
	if a := r.stop(); strings.Contains(a.Deny, "RULE 8") || slices.Contains(r.events(), "ADVERSARIAL_STOP") {
		t.Errorf("one open pass: %v\n%s", r.events(), a.Deny)
	}
	passes.pass(2, "DIVERGENT_HARD_BLOCK", "2", "0")
	if a := r.stop(); a.Deny == "" || !slices.Contains(r.events(), "ADVERSARIAL_STOP") {
		t.Errorf("a stopped series: %v\n%s\n%s", r.events(), a.Deny, a.Message)
	}
}

// A question a standing ruling holds is still denied over a view with a NUL byte; a header no row holds goes through.
func TestSprintNulHeldQuestionStaysDenied(t *testing.T) {
	w, _ := operRulingsRig(t, nil)
	sprintNulHeld(t, w)
	rulings := frameFuncOf(Row{Check: "standing-rulings", Event: evPre, Phase: 1})
	if a := rulings(w, operRulingsAskFor(t, "Test depth", "b?")); a.Deny != "" || a.Message != "" {
		t.Errorf("a header no row holds: %+v", a)
	}
	if a := rulings(w, operRulingsAskFor(t, "Deploy window", "b?")); !strings.Contains(a.Deny, "SR-1") {
		t.Errorf("a held header: %+v", a)
	}
}
