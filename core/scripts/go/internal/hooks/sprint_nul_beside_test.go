package hooks

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

const (
	besideLargeLine = "sprint: 99999999999999999999\n"
	besideLargeView = besideLargeLine + "status: in_progress\n"
	besideLargeSays = "too large to read"
	besidePlanWhere = "planning-artifacts/sprint-status.yaml at line 1"
)

// sprintNulBesideRow is two views of one tree, "" for none, and what the readers of the live series make of them.
type sprintNulBesideRow struct {
	name, impl, plan string
	scope, says      string
}

var sprintNulBesideRows = []sprintNulBesideRow{
	{"a damaged view, then a number too large", sprintNulLineView, besideLargeView, round.ConvLiveScopeDamaged, sprintNulWhere},
	{"a number too large, then a damaged view", besideLargeView, sprintNulLineView, round.ConvLiveScopeDamaged, besidePlanWhere},
	{"one file, damaged above a number too large", "sprint: 8\x00\n" + besideLargeView, "", round.ConvLiveScopeDamaged, sprintNulWhere},
	{"stated limit: one file, a number too large above the damaged line", besideLargeLine + "sprint: 8\x00\nstatus: in_progress\n", "", round.ConvLiveScopeUnresolved, besideLargeSays},
	{"a whole view, then a number too large", "sprint: 7\nstatus: in_progress\n", besideLargeView, round.ConvLiveScopeUnresolved, besideLargeSays},
}

func (c sprintNulBesideRow) put(t *testing.T, w base.World) {
	t.Helper()
	for v, text := range map[string]string{record.SprintImplementation: c.impl, record.SprintPlanning: c.plan} {
		if text != "" {
			operAckPut(t, record.SprintViewPath(w.Root, v), text)
		}
	}
}

// Over a stopped series the picker answers damaged and the next dispatch is denied when a view is damaged, also
// where another fault is read first. Every other cause alone is told, as unresolved, and lets the call go.
func TestSprintNulBesideAnotherCauseAtDispatch(t *testing.T) {
	for _, c := range sprintNulBesideRows {
		t.Run(c.name, func(t *testing.T) {
			r := operConvergeRig(t)
			r.pass(1, operOpenPass, "1", "0")
			r.pass(2, "DIVERGENT_HARD_BLOCK", "2", "0")
			if a := r.call("Agent", "", operAckM{}); !strings.Contains(a.Deny, "HAS STOPPED (DIVERGENT)") {
				t.Fatalf("a whole view over the stopped series: %q %q", a.Deny, a.Context)
			}
			c.put(t, r.w)
			if live := round.ConvLiveSeries(r.w, r.planning()); live.Scope != c.scope || !strings.Contains(live.Unread, c.says) {
				t.Errorf("the picker: %+v, want %s saying %q", live, c.scope, c.says)
			}
			a := r.call("Agent", "", operAckM{})
			if c.scope == round.ConvLiveScopeDamaged {
				if !strings.Contains(a.Deny, sprintNulSays) || !strings.Contains(a.Deny, c.says) || r.rows(sprintNulLogKind) != 1 {
					t.Errorf("the dispatch is not denied for %q: deny %q, context %q", c.says, a.Deny, a.Context)
				}
			} else if a.Deny != "" || !strings.Contains(a.Context, c.says) || r.rows(sprintNulLogKind) != 0 || r.rows(record.OperKindUnadj) != 1 {
				t.Errorf("the dispatch is not told of %q: deny %q, context %q", c.says, a.Deny, a.Context)
			}
		})
	}
}

// At Stop the row and the message give the damaged view as the reason. No stop and no pause is raised on either side.
func TestSprintNulBesideAnotherCauseAtStop(t *testing.T) {
	basetest.Alone(t)
	read, rule := lifeSeriesRead, operConverge
	t.Cleanup(func() { lifeSeriesRead, operConverge = read, rule })
	lifeSeriesRead, operConverge = lifeSeriesLive, operConvergeLive
	for _, c := range sprintNulBesideRows {
		t.Run(c.name, func(t *testing.T) {
			r := newLifeRig(t)
			for _, name := range []string{"sprint-status.json", "harness-origin.json"} {
				r.put(filepath.Join(r.w.Root, "core", "schemas", name), lifeShipped(t, name))
			}
			c.put(t, r.w)
			passes := &operAckRig{t: t, w: r.w}
			passes.pass(1, operOpenPass, "1", "0")
			passes.pass(2, "DIVERGENT_HARD_BLOCK", "2", "0")
			a := r.stop()
			row := ""
			for _, l := range strings.Split(r.log(), "\n") {
				if strings.HasPrefix(l, "- Series: ") {
					row += l + "\n"
				}
			}
			if !slices.Contains(r.events(), record.OperKindUnadj) || strings.Count(row, "\n") != 1 ||
				!strings.Contains(row, "| outcome: "+c.scope+" | ") || !strings.Contains(row, c.says) {
				t.Errorf("the row, want outcome %s saying %q: %v\n%s", c.scope, c.says, r.events(), row)
			}
			if !strings.Contains(a.Message, "the review series was not judged ("+c.scope+": ") || !strings.Contains(a.Message, c.says) {
				t.Errorf("the message, want %s saying %q:\n%s", c.scope, c.says, a.Message)
			}
			if strings.Contains(a.Deny, "RULE 8") || slices.Contains(r.events(), "ADVERSARIAL_STOP") {
				t.Errorf("a stop was raised: %v\n%s", r.events(), a.Deny)
			}
			if up, err := record.HandoffPaused(r.w); up || err != nil {
				t.Errorf("a pause was raised: %v %v", up, err)
			}
		})
	}
}

// A question a standing ruling would hold goes through over any of them; the message gives the reason.
func TestSprintNulBesideAnotherCauseAtAQuestion(t *testing.T) {
	w, _ := operRulingsRig(t, nil)
	rulings := frameFuncOf(Row{Check: "standing-rulings", Event: evPre, Phase: 1})
	if a := rulings(w, operRulingsAskFor(t, "Deploy window", "b?")); a.Deny == "" {
		t.Fatalf("a held header over a whole view: %+v", a)
	}
	for _, c := range sprintNulBesideRows[:2] {
		c.put(t, w)
		a := rulings(w, operRulingsAskFor(t, "Deploy window", "b?"))
		if a.Deny != "" || !strings.Contains(a.Message, "could not be judged") || !strings.Contains(a.Message, c.says) || strings.Contains(a.Message, besideLargeSays) {
			t.Errorf("%s: want the reason %q: %+v", c.name, c.says, a)
		}
	}
}

// The repair is made by hand, so after the refusal a Write and an Edit of either view go through.
func TestSprintNulBesideAnotherCauseIsStillWritable(t *testing.T) {
	w, c := sprintNulWorld(t)
	sprintNulBesideRows[0].put(t, w)
	acknowledge := frameFuncOf(Row{Check: operAckCheck, Event: evPre, Phase: 1})
	if a := acknowledge(w, Payload{Event: evPre, ToolName: "Agent", SessionID: "s", ToolInput: json.RawMessage(`{}`)}); !strings.Contains(a.Deny, sprintNulSays) {
		t.Errorf("the dispatch: %q %q", a.Deny, a.Context)
	}
	for v, line := range map[string]string{record.SprintImplementation: "sprint: 7\x00\n", record.SprintPlanning: besideLargeLine} {
		at := record.SprintViewPath(w.Root, v)
		for tool, input := range map[string]map[string]any{
			"Write": {"file_path": at, "content": "sprint: 7\nstatus: in_progress\n"},
			"Edit":  {"file_path": at, "old_string": line, "new_string": "sprint: 7\n"},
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
