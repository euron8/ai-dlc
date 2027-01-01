package hooks

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// sprintNulLineView is sprint 7 with a NUL byte on its `sprint:` line.
const sprintNulLineView = "sprint: 7\x00\nstatus: in_progress\n"

const (
	sprintNulSays    = "THE SPRINT CANNOT BE READ"
	sprintNulWhere   = "implementation-artifacts/sprint-status.yaml at line 1"
	sprintNulLogKind = "SPRINT_DAMAGED_DENIED"
)

// A NUL byte that leaves the sprint unread denies the next dispatch, in a row of its own kind. Each shape stands over
// the one open pass that a whole view lets go; the last row holds a stopped series under it too.
func TestSprintNulLineDeniesDispatch(t *testing.T) {
	for _, c := range []struct {
		name, view string
		line       int
		stopped    bool
	}{
		{"on the sprint line", sprintNulLineView, 1, false},
		{"before the key word", "\x00sprint: 7\nstatus: in_progress\n", 1, false},
		{"a zeroed file", strings.Repeat("\x00", 64), 1, false},
		{"above an intact line", "sprint: 8\x00\nsprint: 7\nstatus: in_progress\n", 1, false},
		{"before the key word, above an intact line", "\x00sprint: 8\nsprint: 7\nstatus: in_progress\n", 1, false},
		// The line named is the status line: the refusal must not have it overwritten.
		{"on the status line of a quoted sprint", "sprint: \"7\"\nstatus: done\x00\n", 2, false},
		{"on the sprint line over a stopped series", sprintNulLineView, 1, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := operConvergeRig(t)
			r.pass(1, operOpenPass, "1", "0")
			if a := r.call("Agent", "", operAckM{}); a.Deny != "" {
				t.Fatalf("a whole view and one open pass: %s", a.Deny)
			}
			if c.stopped {
				r.pass(2, "DIVERGENT_HARD_BLOCK", "2", "0")
			}
			operAckPut(t, record.SprintViewPath(r.w.Root, record.SprintImplementation), c.view)
			told := r.rows(record.OperKindUnadj)
			a := r.call("Agent", "", operAckM{})
			where := "implementation-artifacts/sprint-status.yaml at line " + strconv.Itoa(c.line)
			for _, want := range []string{sprintNulSays, where, "keep the line's own key", "last good commit", "Write of the whole file", "first answer the operator"} {
				if !strings.Contains(a.Deny, want) {
					t.Errorf("the refusal does not say %q:\n%s\n%s", want, a.Deny, a.Context)
				}
			}
			if r.rows(sprintNulLogKind) != 1 || r.rows(record.OperKindUnadj) != told {
				t.Errorf("the rows:\n%s", r.log())
			}
		})
	}
}

// Every other reason the sprint is not resolved is told, and denies nothing.
func TestSprintNulLineOtherCausesOnlyTell(t *testing.T) {
	for _, c := range []struct {
		name string
		seed func(t *testing.T, r *operAckRig)
		says string // the cause, as the lead is told it; {VIEW} is the path of the implementation view
	}{
		{"no sprint key", func(t *testing.T, r *operAckRig) {
			operAckPut(t, record.SprintViewPath(r.w.Root, record.SprintImplementation), "status: in_progress\n")
		}, "with no top-level `sprint:` key"},
		{"views that disagree", func(t *testing.T, r *operAckRig) {
			operAckPut(t, record.SprintViewPath(r.w.Root, record.SprintPlanning), "sprint: 8\nstatus: in_progress\n")
		}, "the two status files disagree"},
		{"a number too large", func(t *testing.T, r *operAckRig) { r.sprint("99999999999999999999") }, "is too large to read"},
		{"a view that cannot be read", func(t *testing.T, r *operAckRig) {
			r.w.FS = lifeFaultFS{FS: r.w.FS, at: record.SprintViewPath(r.w.Root, record.SprintImplementation), get: true}
		}, "cannot read {VIEW}: permission denied"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := operConvergeRig(t)
			c.seed(t, r)
			a := r.call("Agent", "", operAckM{})
			says := strings.ReplaceAll(c.says, "{VIEW}", record.SprintViewPath(r.w.Root, record.SprintImplementation))
			if a.Deny != "" || !strings.Contains(a.Context, says) || r.rows(record.OperKindUnadj) != 1 || r.rows(sprintNulLogKind) != 0 {
				t.Errorf("want %q told: deny %q, context %q:\n%s", says, a.Deny, a.Context, r.log())
			}
		})
	}
}

// After the dispatch check has refused, the Stop check still tells the operator, raises no series stop and no pause.
func TestSprintNulLineAtStop(t *testing.T) {
	basetest.Alone(t)
	read, rule := lifeSeriesRead, operConverge
	t.Cleanup(func() { lifeSeriesRead, operConverge = read, rule })
	lifeSeriesRead, operConverge = lifeSeriesLive, operConvergeLive
	r := newLifeRig(t)
	for _, name := range []string{"sprint-status.json", "harness-origin.json"} {
		r.put(filepath.Join(r.w.Root, "core", "schemas", name), lifeShipped(t, name))
	}
	r.put(record.SprintViewPath(r.w.Root, record.SprintImplementation), sprintNulLineView)
	passes := &operAckRig{t: t, w: r.w}
	passes.pass(1, operOpenPass, "1", "0")
	passes.pass(2, "DIVERGENT_HARD_BLOCK", "2", "0")
	dispatch := OperAcknowledge(r.w, Payload{Event: evPre, ToolName: "Agent", SessionID: r.p.SessionID, TranscriptPath: r.p.TranscriptPath, ToolInput: json.RawMessage(`{}`)})
	if !strings.Contains(dispatch.Deny, sprintNulSays) || !slices.Contains(r.events(), sprintNulLogKind) {
		t.Fatalf("the dispatch: %q\n%v", dispatch.Deny, r.events())
	}
	a := r.stop()
	// The message is what the operator is told; the block is the lead's.
	for _, want := range []string{"the review series was not judged (damaged", sprintNulWhere} {
		if !strings.Contains(a.Message, want) {
			t.Errorf("the Stop check does not tell the operator %q:\n%s", want, a.Message)
		}
	}
	if strings.Contains(a.Deny, "RULE 8") || slices.Contains(r.events(), "ADVERSARIAL_STOP") || !slices.Contains(r.events(), record.OperKindUnadj) {
		t.Errorf("%v\n%s", r.events(), a.Deny)
	}
	if up, err := record.HandoffPaused(r.w); up || err != nil {
		t.Errorf("a pause was raised: %v %v", up, err)
	}
}

// The repair is made by hand, so after the refusal a Write and an Edit of the damaged view go through.
func TestSprintNulLineViewIsStillWritable(t *testing.T) {
	w, c := sprintNulWorld(t)
	for _, v := range record.SprintViews {
		operAckPut(t, record.SprintViewPath(w.Root, v), sprintNulLineView)
	}
	acknowledge := frameFuncOf(Row{Check: operAckCheck, Event: evPre, Phase: 1})
	if a := acknowledge(w, Payload{Event: evPre, ToolName: "Agent", SessionID: "s", ToolInput: json.RawMessage(`{}`)}); !strings.Contains(a.Deny, sprintNulSays) {
		t.Fatalf("the dispatch: %q %q", a.Deny, a.Context)
	}
	for _, v := range record.SprintViews {
		at := record.SprintViewPath(w.Root, v)
		for tool, input := range map[string]map[string]any{
			"Write": {"file_path": at, "content": "sprint: 7\nstatus: in_progress\n"},
			"Edit":  {"file_path": at, "old_string": "sprint: 7\x00\n", "new_string": "sprint: 7\n"},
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

// A question a standing ruling would hold goes through over such a view, and says that it was not judged.
func TestSprintNulLineQuestionGoesThroughAndSaysSo(t *testing.T) {
	w, _ := operRulingsRig(t, nil)
	rulings := frameFuncOf(Row{Check: "standing-rulings", Event: evPre, Phase: 1})
	if a := rulings(w, operRulingsAskFor(t, "Deploy window", "b?")); a.Deny == "" {
		t.Fatalf("a held header over a whole view: %+v", a)
	}
	operAckPut(t, record.SprintViewPath(w.Root, record.SprintImplementation), sprintNulLineView)
	a := rulings(w, operRulingsAskFor(t, "Deploy window", "b?"))
	if a.Deny != "" || !strings.Contains(a.Message, "could not be judged") || !strings.Contains(a.Message, "NUL byte") {
		t.Errorf("a held header over a damaged view: %+v", a)
	}
}
