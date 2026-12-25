package record

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
)

const snapshotTestNow = "2026-02-03T04:05:06Z"

// snapshotTestDoc is a snapshot with every section, a wrapped bullet, a sub-step and one teammate.
const snapshotTestDoc = `# Pipeline Snapshot

## Pipeline Position
- current_step_file: sprint.md
- sub_step: sprint.md#wave
- branch: main
- user_request_verbatim: |
    build the thing

## Sprint Context
- sprint_id: 7

## Recent Activity
- 2026-01-02T03:04Z did a thing
  with a second line
- 2026-01-01T00:00Z older thing

## Open Items
- fix the alpha widget
- fix the beta widget
  beta continues

## Open Questions
- why

## Locked Decisions

## In-Flight Teammates
agent | role | deliverable | dispatched-at | status
ada toolu_01AAAA | dev | story-1 | 2026-01-02T03:04Z | in-flight

## Context Reminders
- context_reminders_sent: none
`

func snapshotTestLines(text string) []string { return snapshotLinesOf([]byte(text)) }

// snapshotTestApply applies one op to a text; the text after it, and the refusal.
func snapshotTestApply(text string, op snapshotOp, extra ...string) (string, snapshotOpResult, *snapshotRefusal) {
	res, ref := snapshotApply(snapshotTestLines(text), op, snapshotTestNow, extra)
	return string(snapshotText(res.Lines)), res, ref
}

// snapshotTestEdit is the text with one piece replaced; it fails when the piece is not there once.
func snapshotTestEdit(t *testing.T, text, old, new string) string {
	t.Helper()
	if strings.Count(text, old) != 1 {
		t.Fatalf("the test's own text holds %q %d times", old, strings.Count(text, old))
	}
	return strings.Replace(text, old, new, 1)
}

func TestSnapshotOpsApply(t *testing.T) {
	doc := snapshotTestDoc
	piped := snapshotTestEdit(t, snapshotTestEdit(t, doc, InflightHeader, "| "+InflightHeader+" |"),
		"ada toolu_01AAAA | dev | story-1 | 2026-01-02T03:04Z | in-flight", "| ada toolu_01AAAA | dev | story-1 | 2026-01-02T03:04Z | in-flight |")
	noHeader := snapshotTestEdit(t, doc, InflightHeader+"\nada toolu_01AAAA | dev | story-1 | 2026-01-02T03:04Z | in-flight\n", "")
	noPos := snapshotTestEdit(t, doc, "- current_step_file: sprint.md\n", "")
	noLocked := snapshotTestEdit(t, doc, "## Locked Decisions\n\n", "")
	ada := "ada toolu_01AAAA | dev | story-1 | 2026-01-02T03:04Z | in-flight"
	type c struct {
		label string
		text  string
		op    snapshotOp
		code  int    // 0: applied
		word  string // the refused word
		says  string // refused: the detail holds this
		old   string // applied: this piece of the text ...
		new   string // ... became this ("\x00same": the text is unchanged)
		extra []string
	}
	const same = "\x00same"
	cases := []c{
		// Where each op lands (must-not 6).
		{label: "activity is the newest line", text: doc, op: snapshotOp{Name: "activity", A: "new"}, old: "## Recent Activity\n", new: "## Recent Activity\n- new\n"},
		{label: "activity keeps a bullet it was given", text: doc, op: snapshotOp{Name: "activity", A: "- new"}, old: "## Recent Activity\n", new: "## Recent Activity\n- new\n"},
		{label: "open item first", text: doc, op: snapshotOp{Name: "open-item", A: "gamma"}, old: "## Open Items\n", new: "## Open Items\n- gamma\n"},
		{label: "open items of a file, in file order", text: doc, op: snapshotOp{Name: "open-item-file", A: "f", File: []string{"one", "- two"}}, old: "## Open Items\n", new: "## Open Items\n- one\n- two\n"},
		{label: "open items of a file with a heading line", text: doc, op: snapshotOp{Name: "open-item-file", A: "f", File: []string{"one", "# two"}}, old: "## Open Items\n", new: "## Open Items\n- one\n- # two\n"},
		{label: "close takes the continuation lines", text: doc, op: snapshotOp{Name: "close-item", A: "beta widget"}, old: "- fix the beta widget\n  beta continues\n", new: ""},
		{label: "close: several match", text: doc, op: snapshotOp{Name: "close-item", A: "fix the"}, code: snapshotManyMatch},
		{label: "close: none match", text: doc, op: snapshotOp{Name: "close-item", A: "delta"}, code: snapshotNoMatch},
		{label: "close: a match in a continuation line is none", text: doc, op: snapshotOp{Name: "close-item", A: "continues"}, code: snapshotNoMatch},
		{label: "close reads Open Items only", text: doc, op: snapshotOp{Name: "close-item", A: "why"}, code: snapshotNoMatch},
		{label: "line-add first", text: doc, op: snapshotOp{Name: "line-add", A: "Open Items", B: "note", C: "0"}, old: "## Open Items\n", new: "## Open Items\nnote\n"},
		{label: "line-add at the bottom", text: doc, op: snapshotOp{Name: "line-add", A: "Open Items", B: "note", C: "1"}, old: "  beta continues\n", new: "  beta continues\nnote\n"},
		{label: "a name that starts two headings", text: doc, op: snapshotOp{Name: "line-add", A: "Open", B: "note", C: "0"}, code: snapshotManyMatch},
		{label: "a name that starts none", text: doc, op: snapshotOp{Name: "line-add", A: "Closed", B: "note", C: "0"}, code: snapshotNoSection},
		{label: "line-replace takes the wrapped lines", text: doc, op: snapshotOp{Name: "line-replace", A: "Open Items", B: "beta widget", C: "- done"}, old: "- fix the beta widget\n  beta continues\n", new: "- done\n"},
		{label: "line-replace: a held line gets its bullet", text: doc, op: snapshotOp{Name: "line-replace", A: "Open Items", B: "alpha", C: "held: story 2"}, old: "- fix the alpha widget\n", new: "- held: story 2\n"},
		{label: "line-replace: held elsewhere is as given", text: doc, op: snapshotOp{Name: "line-replace", A: "Open Questions", B: "why", C: "held: story 2"}, old: "- why\n", new: "held: story 2\n"},
		{label: "line-replace: none", text: doc, op: snapshotOp{Name: "line-replace", A: "Open Items", B: "delta", C: "x"}, code: snapshotNoMatch},
		{label: "line-replace: several", text: doc, op: snapshotOp{Name: "line-replace", A: "Open Items", B: "widget", C: "x"}, code: snapshotManyMatch},
		{label: "line-delete", text: doc, op: snapshotOp{Name: "line-delete", A: "Recent Activity", B: "did a thing"}, old: "- 2026-01-02T03:04Z did a thing\n  with a second line\n", new: ""},
		{label: "line-delete of the position line", text: doc, op: snapshotOp{Name: "line-delete", A: "Pipeline Position", B: "sprint.md"}, code: snapshotManyMatch},
		{label: "line-delete of the position line, named exactly", text: doc, op: snapshotOp{Name: "line-delete", A: "Pipeline Position", B: "current_step_file"}, code: snapshotShape},
		{label: "line-delete of the sprint id line", text: doc, op: snapshotOp{Name: "line-delete", A: "Sprint Context", B: "sprint_id"}, code: snapshotShape},
		{label: "line-delete of another key there", text: doc, op: snapshotOp{Name: "line-delete", A: "Pipeline Position", B: "branch"}, old: "- branch: main\n", new: ""},
		{label: "move-to-history drops the item", text: doc, op: snapshotOp{Name: "move-to-history", A: "Open Items", B: "beta widget"}, old: "- fix the beta widget\n  beta continues\n", new: ""},

		// The readers are not misled (must-not 7).
		{label: "an added heading", text: doc, op: snapshotOp{Name: "line-add", A: "Open Items", B: "# note", C: "0"}, code: snapshotShape},
		{label: "a hash inside the line", text: doc, op: snapshotOp{Name: "line-add", A: "Open Items", B: "note # 2", C: "0"}, old: "## Open Items\n", new: "## Open Items\nnote # 2\n"},
		{label: "an added position line", text: doc, op: snapshotOp{Name: "activity", A: "current_step_file: x.md"}, code: snapshotShape},
		{label: "an added position line, bold, other spelling", text: doc, op: snapshotOp{Name: "open-item", A: "**Current Phase**: x"}, code: snapshotShape},
		{label: "the key named after the colon", text: doc, op: snapshotOp{Name: "activity", A: "note: the current_step_file moved"}, old: "## Recent Activity\n", new: "## Recent Activity\n- note: the current_step_file moved\n"},
		{label: "the same line when the section holds no position bullet", text: noPos, op: snapshotOp{Name: "activity", A: "note: the current_step_file moved"}, code: snapshotShape},
		{label: "another line in that state", text: noPos, op: snapshotOp{Name: "activity", A: "note: moved"}, old: "## Recent Activity\n", new: "## Recent Activity\n- note: moved\n"},
		{label: "an added sprint id line", text: doc, op: snapshotOp{Name: "activity", A: "sprint_id: 9"}, code: snapshotShape},
		{label: "sprint id named later in the line", text: doc, op: snapshotOp{Name: "activity", A: "closed sprint_id: 9"}, old: "## Recent Activity\n", new: "## Recent Activity\n- closed sprint_id: 9\n"},
		{label: "a key line by free text in Pipeline Position", text: doc, op: snapshotOp{Name: "line-add", A: "Pipeline Position", B: "- made_up: 1", C: "1"}, code: snapshotShape},
		{label: "a dated line there", text: doc, op: snapshotOp{Name: "line-add", A: "Pipeline Position", B: "- 2026-01-02T03:04Z: noted", C: "1"}, old: "    build the thing\n", new: "    build the thing\n- 2026-01-02T03:04Z: noted\n"},
		{label: "a key line by free text elsewhere", text: doc, op: snapshotOp{Name: "line-add", A: "Open Items", B: "- made_up: 1", C: "0"}, old: "## Open Items\n", new: "## Open Items\n- made_up: 1\n"},
		{label: "set rewrites the one line", text: doc, op: snapshotOp{Name: "set", A: "branch", B: "topic"}, old: "- branch: main\n", new: "- branch: topic\n"},
		{label: "set never creates", text: doc, op: snapshotOp{Name: "set", A: "pipeline_variant", B: "x"}, code: snapshotNoMatch},
		{label: "set of a block scalar", text: doc, op: snapshotOp{Name: "set", A: "user_request_verbatim", B: "x"}, code: snapshotShape},
		{label: "set of the position drops the sub-step", text: doc, op: snapshotOp{Name: "set", A: "current_step_file", B: "build.md"}, old: "- current_step_file: sprint.md\n- sub_step: sprint.md#wave\n", new: "- current_step_file: build.md\n"},
		{label: "set of the same position keeps it", text: doc, op: snapshotOp{Name: "set", A: "current_step_file", B: "sprint.md"}, new: same},
		{label: "set of an empty position", text: doc, op: snapshotOp{Name: "set", A: "current_step_file", B: " "}, code: snapshotShape},
		{label: "set-in drops the sub-step too", text: doc, op: snapshotOp{Name: "set-in", A: "Pipeline Position", B: "current_step_file", C: "build.md"}, old: "- current_step_file: sprint.md\n- sub_step: sprint.md#wave\n", new: "- current_step_file: build.md\n"},
		{label: "set-in creates a key of the list", text: doc, op: snapshotOp{Name: "set-in", A: "Pipeline Position", B: "pipeline_variant", C: "x"}, old: "    build the thing\n", new: "    build the thing\n- pipeline_variant: x\n"},
		{label: "set-in refuses a key outside the list", text: doc, op: snapshotOp{Name: "set-in", A: "Sprint Context", B: "made_up", C: "x"}, code: snapshotShape},
		{label: "set-in creates any key elsewhere", text: doc, op: snapshotOp{Name: "set-in", A: "Context Reminders", B: "made_up", C: "x"}, old: "- context_reminders_sent: none\n", new: "- context_reminders_sent: none\n- made_up: x\n"},
		{label: "set-in: a second sprint id line in another section", text: doc, op: snapshotOp{Name: "set-in", A: "Pipeline Position", B: "sprint_id", C: "9"}, code: snapshotShape},
		{label: "set-in: the sprint id in its section", text: doc, op: snapshotOp{Name: "set-in", A: "Sprint Context", B: "sprint_id", C: "9"}, old: "- sprint_id: 7\n", new: "- sprint_id: 9\n"},
		{label: "set-in: a second position line", text: snapshotTestEdit(t, doc, "- current_step_file: sprint.md\n", "- **Current Step**: sprint.md\n"), op: snapshotOp{Name: "set-in", A: "Pipeline Position", B: "current_step_file", C: "x.md"}, code: snapshotShape},
		{label: "set-in: the position where none is", text: noPos, op: snapshotOp{Name: "set-in", A: "Pipeline Position", B: "current_step_file", C: "x.md"}, old: "    build the thing\n", new: "    build the thing\n- current_step_file: x.md\n"},
		{label: "key-delete of the position", text: doc, op: snapshotOp{Name: "key-delete", A: "Pipeline Position", B: "current_step_file"}, code: snapshotShape},
		{label: "key-delete of the sprint id", text: doc, op: snapshotOp{Name: "key-delete", A: "Sprint Context", B: "sprint_id"}, code: snapshotShape},
		{label: "key-delete takes the block", text: doc, op: snapshotOp{Name: "key-delete", A: "Pipeline Position", B: "user_request_verbatim"}, old: "- user_request_verbatim: |\n    build the thing\n", new: ""},
		{label: "key-delete: no such key", text: doc, op: snapshotOp{Name: "key-delete", A: "Pipeline Position", B: "pipeline_variant"}, code: snapshotNoMatch},
		{label: "set-block replaces the block", text: doc, op: snapshotOp{Name: "set-block", A: "Pipeline Position", B: "user_request_verbatim", C: "f", File: []string{"a", "", "  b"}}, old: "    build the thing\n", new: "    a\n\n      b\n"},
		{label: "set-block creates a key of the list", text: doc, op: snapshotOp{Name: "set-block", A: "Sprint Context", B: "scope", C: "f", File: []string{"a"}}, old: "- sprint_id: 7\n", new: "- sprint_id: 7\n- scope: |\n    a\n"},
		{label: "set-block: a key outside the list", text: doc, op: snapshotOp{Name: "set-block", A: "Sprint Context", B: "made_up", C: "f", File: []string{"a"}}, code: snapshotShape},
		{label: "set-block: a heading in the content", text: doc, op: snapshotOp{Name: "set-block", A: "Pipeline Position", B: "user_request_verbatim", C: "f", File: []string{" # a"}}, code: snapshotShape},
		{label: "set-block: a position line in the content", text: doc, op: snapshotOp{Name: "set-block", A: "Pipeline Position", B: "user_request_verbatim", C: "f", File: []string{"current step: a"}}, code: snapshotShape},
		{label: "set-block of the position", text: doc, op: snapshotOp{Name: "set-block", A: "Pipeline Position", B: "current_step_file", C: "f", File: []string{"a"}}, code: snapshotShape},

		// The In-Flight table (must-not 9).
		{label: "row-add after the last row", text: doc, op: snapshotOp{Name: "row-add", A: "bob toolu_01BBBB|qa | story-2 | t | in-flight"}, old: ada + "\n", new: ada + "\nbob toolu_01BBBB | qa | story-2 | t | in-flight\n"},
		{label: "row-add keeps a piped table piped", text: piped, op: snapshotOp{Name: "row-add", A: "bob toolu_01BBBB | qa | story-2 | t | stopped"}, old: "| " + ada + " |\n", new: "| " + ada + " |\n| bob toolu_01BBBB | qa | story-2 | t | stopped |\n"},
		{label: "row-add: an identical repeat adds nothing", text: doc, op: snapshotOp{Name: "row-add", A: "ada toolu_01AAAA | dev | story-1 | 2026-01-02T03:04Z | in-flight"}, new: same},
		{label: "row-add: the same id with other cells", text: doc, op: snapshotOp{Name: "row-add", A: "ada toolu_01AAAA | dev | story-9 | 2026-01-02T03:04Z | in-flight"}, code: snapshotShape, word: SnapshotRefusedRowExists},
		{label: "row-add: the same name with no id is another row", text: doc, op: snapshotOp{Name: "row-add", A: "ada | dev | story-9 | t | in-flight"}, old: ada + "\n", new: ada + "\nada | dev | story-9 | t | in-flight\n"},
		{label: "row-add: a cell too few", text: doc, op: snapshotOp{Name: "row-add", A: "bob | qa | story-2 | in-flight"}, code: snapshotCellCount},
		{label: "row-add: a status outside the three", text: doc, op: snapshotOp{Name: "row-add", A: "bob | qa | story-2 | t | done"}, code: snapshotShape},
		{label: "row-add writes the header where none is", text: noHeader, op: snapshotOp{Name: "row-add", A: "bob | qa | story-2 | t | in-flight"}, old: "## In-Flight Teammates\n", new: "## In-Flight Teammates\n" + InflightHeader + "\nbob | qa | story-2 | t | in-flight\n"},
		{label: "row-add where two sections carry the name", text: doc + "\n## In-Flight Teammates\n" + InflightHeader + "\n", op: snapshotOp{Name: "row-add", A: "bob | qa | story-2 | t | in-flight"}, code: snapshotManyMatch},
		{label: "row-status where two sections carry the name", text: doc + "\n## In-Flight Teammates\n" + InflightHeader + "\n" + ada + "\n", op: snapshotOp{Name: "row-status", A: "ada", B: "stopped"}, code: snapshotManyMatch},
		{label: "row-status with no header", text: noHeader, op: snapshotOp{Name: "row-status", A: "ada", B: "stopped"}, code: snapshotNoSection},
		{label: "row-status", text: doc, op: snapshotOp{Name: "row-status", A: "ada", B: "stopped"}, old: "| in-flight\n", new: "| stopped\n"},
		{label: "row-status in a piped table", text: piped, op: snapshotOp{Name: "row-status", A: "ada", B: "delivered-reachable"}, old: "| in-flight |\n", new: "| delivered-reachable |\n"},
		{label: "row-status: no such agent", text: doc, op: snapshotOp{Name: "row-status", A: "bob", B: "stopped"}, code: snapshotNoMatch},
		{label: "row-status: the agent is the first word, whole", text: doc, op: snapshotOp{Name: "row-status", A: "ad", B: "stopped"}, code: snapshotNoMatch},
		{label: "row-status: a word outside the three", text: doc, op: snapshotOp{Name: "row-status", A: "ada", B: "done"}, code: snapshotShape},
		{label: "row-set", text: doc, op: snapshotOp{Name: "row-set", A: "ada", B: "role", C: " lead "}, old: "| dev |", new: "| lead |"},
		{label: "row-set: no such column", text: doc, op: snapshotOp{Name: "row-set", A: "ada", B: "mood", C: "x"}, code: snapshotShape},
		{label: "row-set: a status outside the three", text: doc, op: snapshotOp{Name: "row-set", A: "ada", B: "status", C: "done"}, code: snapshotShape},
		{label: "row-delete", text: doc, op: snapshotOp{Name: "row-delete", A: "ada"}, old: ada + "\n", new: ""},
		{label: "row-delete: none", text: doc, op: snapshotOp{Name: "row-delete", A: "bob"}, code: snapshotNoMatch},
		{label: "row-replace", text: doc, op: snapshotOp{Name: "row-replace", A: "ada", B: "ada toolu_01AAAA | qa | story-3 | t | stopped"}, old: ada + "\n", new: "ada toolu_01AAAA | qa | story-3 | t | stopped\n"},
		{label: "row-replace: a cell too many", text: doc, op: snapshotOp{Name: "row-replace", A: "ada", B: "ada | qa | story-3 | t | stopped | x"}, code: snapshotCellCount},
		{label: "row-replace: a status outside the three", text: doc, op: snapshotOp{Name: "row-replace", A: "ada", B: "ada | qa | story-3 | t | gone"}, code: snapshotShape},
		{label: "row-replace: an id another row carries", text: snapshotTestEdit(t, doc, ada+"\n", ada+"\nbob toolu_01BBBB | qa | s | t | in-flight\n"), op: snapshotOp{Name: "row-replace", A: "ada", B: "ada toolu_01BBBB | qa | s | t | stopped"}, code: snapshotShape},
		{label: "free text: a row with a status outside the three", text: doc, op: snapshotOp{Name: "line-add", A: "In-Flight Teammates", B: "bob | qa | s | t | done", C: "1"}, code: snapshotShape, says: "the status cell"},
		{label: "free text: a row with one of the three", text: doc, op: snapshotOp{Name: "line-add", A: "In-Flight Teammates", B: "bob | qa | s | t | stopped", C: "1"}, old: ada + "\n", new: ada + "\nbob | qa | s | t | stopped\n"},
		{label: "free text: a row with a cell too many", text: doc, op: snapshotOp{Name: "line-add", A: "In-Flight Teammates", B: "bob agent-0001 | qa | s | t | stopped | x", C: "1"}, code: snapshotShape, says: "the row has 6 cells, the header 5"},
		{label: "free text: a row with an id another row carries", text: doc, op: snapshotOp{Name: "line-add", A: "In-Flight Teammates", B: "ada toolu_01AAAA | qa | s | t | stopped", C: "1"}, code: snapshotShape, says: "another row already carries; rewrite that row with --row-replace"},
		{label: "free text: replacing a row, its own id kept", text: doc, op: snapshotOp{Name: "line-replace", A: "In-Flight Teammates", B: "ada", C: "ada toolu_01AAAA | qa | s | t | stopped"}, old: ada + "\n", new: "ada toolu_01AAAA | qa | s | t | stopped\n"},
		{label: "free text: a row without --bottom goes under the last row too", text: doc, op: snapshotOp{Name: "line-add", A: "In-Flight Teammates", B: "bob | qa | s | t | stopped", C: "0"}, old: ada + "\n", new: ada + "\nbob | qa | s | t | stopped\n"},
		{label: "free text: prose without --bottom stays first", text: doc, op: snapshotOp{Name: "line-add", A: "In-Flight Teammates", B: "no bar here", C: "0"}, old: "## In-Flight Teammates\n", new: "## In-Flight Teammates\nno bar here\n"},
		{label: "free text: a line above the header is no row and is not compared", text: snapshotTestEdit(t, doc, "## In-Flight Teammates\n", "## In-Flight Teammates\nbob toolu_02BBBB | dev | s | t | in-flight\n"), op: snapshotOp{Name: "line-add", A: "In-Flight Teammates", B: "bob toolu_02BBBB | qa | s | t | stopped", C: "0"}, old: ada + "\n", new: ada + "\nbob toolu_02BBBB | qa | s | t | stopped\n"},
		{label: "free text: an unpiped line of another cell count is no row and is not compared", text: snapshotTestEdit(t, doc, ada+"\n", ada+"\nbob toolu_02BBBB | dev | in-flight\n"), op: snapshotOp{Name: "line-add", A: "In-Flight Teammates", B: "bob toolu_02BBBB | qa | s | t | stopped", C: "0"}, old: ada + "\n", new: ada + "\nbob toolu_02BBBB | qa | s | t | stopped\n"},
		{label: "free text: replacing a wrapped row whose own lines repeat its id", text: snapshotTestEdit(t, doc, ada+"\n", "- "+ada+"\n  "+ada+"\n"), op: snapshotOp{Name: "line-replace", A: "In-Flight Teammates", B: "- ada", C: ada}, old: "- " + ada + "\n  " + ada + "\n", new: ada + "\n"},
		{label: "free text: a rule of dashes", text: doc, op: snapshotOp{Name: "line-add", A: "In-Flight Teammates", B: "---|---|---|---|---", C: "1"}, old: ada + "\n", new: ada + "\n---|---|---|---|---\n"},
		{label: "free text: prose", text: doc, op: snapshotOp{Name: "line-add", A: "In-Flight Teammates", B: "no bar here", C: "1"}, old: ada + "\n", new: ada + "\nno bar here\n"},
		{label: "free text: replacing a row with a bad status", text: doc, op: snapshotOp{Name: "line-replace", A: "In-Flight Teammates", B: "ada", C: "ada | dev | s | t | paused"}, code: snapshotShape},
		{label: "free text: replacing the header line", text: doc, op: snapshotOp{Name: "line-replace", A: "In-Flight Teammates", B: "dispatched-at", C: "| " + InflightHeader + " |"}, old: InflightHeader + "\n", new: "| " + InflightHeader + " |\n"},

		// Sections.
		{label: "section-add of an absent one of the seven", text: noLocked, op: snapshotOp{Name: "section-add", A: "Locked Decisions"}, old: "## In-Flight Teammates\n", new: "## Locked Decisions\n\n## In-Flight Teammates\n"},
		{label: "section-add of one that is there", text: doc, op: snapshotOp{Name: "section-add", A: "Locked Decisions"}, code: snapshotShape},
		{label: "section-add of an undeclared name", text: doc, op: snapshotOp{Name: "section-add", A: "Risks"}, code: snapshotShape},
		{label: "section-add of a declared name", text: doc, op: snapshotOp{Name: "section-add", A: "Risks"}, extra: []string{"Risks"}, old: "## Context Reminders\n", new: "## Risks\n\n## Context Reminders\n"},
		{label: "section-add of a declared name that starts as one of the seven", text: doc, op: snapshotOp{Name: "section-add", A: "Open Items Later"}, extra: []string{"Open Items Later"}, code: snapshotShape},
		{label: "section-add of the last one at the end", text: snapshotTestEdit(t, doc, "\n## Context Reminders\n- context_reminders_sent: none\n", ""), op: snapshotOp{Name: "section-add", A: "Context Reminders"}, old: ada + "\n", new: ada + "\n\n## Context Reminders\n"},
		{label: "section-add of the table writes its header", text: snapshotTestEdit(t, doc, "## In-Flight Teammates\n"+InflightHeader+"\n"+ada+"\n\n", ""), op: snapshotOp{Name: "section-add", A: "In-Flight Teammates"}, old: "## Context Reminders\n", new: "## In-Flight Teammates\n" + InflightHeader + "\n\n## Context Reminders\n"},
		{label: "section-move of one outside the seven", text: doc, op: snapshotOp{Name: "section-move-to-history", A: "Open Questions"}, old: "## Open Questions\n- why\n\n", new: ""},
		{label: "section-move of one of the seven", text: doc, op: snapshotOp{Name: "section-move-to-history", A: "Locked Decisions"}, code: snapshotShape},
		{label: "section-move of a name that starts two", text: doc, op: snapshotOp{Name: "section-move-to-history", A: "Open"}, code: snapshotManyMatch},
		{label: "section-move of a doubled one of the seven takes the last", text: doc + "\n## Locked Decisions\n- twice\n", op: snapshotOp{Name: "section-move-to-history", A: "Locked Decisions"}, old: "\n## Locked Decisions\n- twice\n", new: "\n"},
		{label: "section-move of none", text: doc, op: snapshotOp{Name: "section-move-to-history", A: "Risks"}, code: snapshotNoSection},

		// --init (must-not 14).
		{label: "init on content", text: doc, op: snapshotOp{Name: "init", A: "s.md", B: "1"}, code: snapshotShape},
	}
	for _, k := range cases {
		got, res, ref := snapshotTestApply(k.text, k.op, k.extra...)
		if k.code != 0 {
			if ref == nil {
				t.Errorf("%s: applied, want refusal %d", k.label, k.code)
			} else if ref.Code != k.code || ref.Word != k.word || !strings.Contains(ref.Detail, k.says) {
				t.Errorf("%s: refused %d %q (%s), want %d %q", k.label, ref.Code, ref.Word, ref.Detail, k.code, k.word)
			}
			continue
		}
		if ref != nil {
			t.Errorf("%s: refused %d: %s", k.label, ref.Code, ref.Detail)
			continue
		}
		want := k.text
		if k.new != same {
			want = snapshotTestEdit(t, k.text, k.old, k.new)
		}
		if got != want {
			t.Errorf("%s:\n got %q\nwant %q", k.label, got, want)
		}
		if k.label == "row-add: an identical repeat adds nothing" && !strings.Contains(res.Note, "nothing added") {
			t.Errorf("%s: no note", k.label)
		}
	}
}

func TestSnapshotOpsMoved(t *testing.T) {
	_, res, ref := snapshotTestApply(snapshotTestDoc, snapshotOp{Name: "move-to-history", A: "Open Items", B: "beta widget"})
	want := "## [MOVED " + snapshotTestNow + " from pipeline-snapshot.md -- Open Items via snapshot-update --move-to-history]\n\n- fix the beta widget\n  beta continues\n\n"
	if ref != nil || res.Moved != want {
		t.Errorf("item: %v %q", ref, res.Moved)
	}
	_, res, ref = snapshotTestApply(snapshotTestDoc, snapshotOp{Name: "section-move-to-history", A: "Open Questions"})
	want = "## [MOVED " + snapshotTestNow + " from pipeline-snapshot.md -- Open Questions via snapshot-update --section-move-to-history]\n\n## Open Questions\n- why\n\n\n"
	if ref != nil || res.Moved != want {
		t.Errorf("section: %v %q", ref, res.Moved)
	}
	if _, res, _ = snapshotTestApply(snapshotTestDoc, snapshotOp{Name: "close-item", A: "alpha"}); res.Moved != "" {
		t.Errorf("a close moves nothing: %q", res.Moved)
	}
}

func TestSnapshotSkeleton(t *testing.T) {
	got, _, ref := snapshotTestApply("", snapshotOp{Name: "init", A: "plan.md", B: "12"})
	if ref != nil {
		t.Fatal(ref)
	}
	d := SnapshotParse([]byte(got))
	var names []string
	for _, s := range d.Sections {
		names = append(names, s.Name)
	}
	if !reflect.DeepEqual(names, SnapshotSections()) || len(names) != 7 {
		t.Errorf("sections %v", names)
	}
	if !strings.HasPrefix(got, "# Pipeline Snapshot\n\n## Pipeline Position\n- current_step_file: plan.md\n") || !strings.HasSuffix(got, "- last_red_fire_turns: null\n") {
		t.Errorf("ends: %q", got)
	}
	if tab := InflightParse([]byte(got)); tab.HeaderLine < 0 || tab.Columns != 5 || tab.StatusColumn != 4 || len(tab.Rows) != 0 {
		t.Errorf("table %+v", tab)
	}
	if p := SnapshotPosition(d); p.StepFile != "plan.md" || !p.FromBullet {
		t.Errorf("position %+v", p)
	}
	if id, ok := SnapshotSprintID(d); id != "12" || !ok {
		t.Errorf("sprint %q", id)
	}
	if v, ok := SnapshotKey(d, SnapshotSectionPosition, "user_request_verbatim"); v != "|" || !ok {
		t.Errorf("block key %q %v", v, ok)
	}
	allow := snapshotCreateAllowed()
	for _, k := range []string{"current_step_file", "scope_deferred_items", "sprint_id", "scope", "sub_step", "stories"} {
		if !allow[k] {
			t.Errorf("%s is not in the create list", k)
		}
	}
	for _, k := range []string{"context_reminders_sent", "made_up", ""} {
		if allow[k] {
			t.Errorf("%q is in the create list", k)
		}
	}
}

func TestSnapshotReaders(t *testing.T) {
	d := SnapshotParse([]byte(snapshotTestDoc))
	if len(d.Lines) != strings.Count(snapshotTestDoc, "\n") || d.Lines[3] != "- current_step_file: sprint.md" {
		t.Errorf("lines: %d, %q", len(d.Lines), d.Lines[3])
	}
	fenced := SnapshotParse([]byte("## A\n```\n- k: v  \n```\nlast"))
	if !reflect.DeepEqual(fenced.Lines, []string{"## A", "```", "- k: v  ", "```", "last"}) {
		t.Errorf("fenced lines %q", fenced.Lines)
	}
	if s, n := d.Section("Open"); n != 2 || s.Name != "Open Items" {
		t.Errorf("Open: %d %+v", n, s)
	}
	if s, n := d.Section("Sprint"); n != 1 || d.Lines[s.Line] != "## Sprint Context" || d.Lines[s.End] != "## Recent Activity" {
		t.Errorf("Sprint: %d %+v", n, s)
	}
	for _, k := range []struct {
		section, key, want string
		ok                 bool
	}{
		{"Pipeline Position", "branch", "main", true},
		{"Pipeline", "branch", "main", true},
		{"Sprint Context", "branch", "", false},
		{"Open", "branch", "", false},
		{"Pipeline Position", "bran", "", false},
		{"Recent Activity", "with a second line", "", false},
	} {
		if v, ok := SnapshotKey(d, k.section, k.key); v != k.want || ok != k.ok {
			t.Errorf("key %s/%s: %q %v", k.section, k.key, v, ok)
		}
	}
	bold := SnapshotParse([]byte("## Pipeline Position\n  - **branch:** topic\n- twice: 1\n- twice: 2\n- item\n  - branch: inner\n"))
	if v, ok := SnapshotKey(bold, "Pipeline Position", "branch"); v != "topic" || !ok {
		t.Errorf("bold, indented key: %q %v", v, ok)
	}
	if _, ok := SnapshotKey(bold, "Pipeline Position", "twice"); ok {
		t.Error("a key written twice is read")
	}

	pos := func(text string) SnapshotPositionReading { return SnapshotPosition(SnapshotParse([]byte(text))) }
	const head = "## Pipeline Position\n"
	for _, k := range []struct {
		label, text, want string
		names             []string
		ambiguous         bool
		bullet, loose     bool
	}{
		{"plain", head + "- current_step_file: a.md\n", "a.md", []string{"a.md"}, false, true, false},
		{"bold, quoted, with a remark", head + "- **Current Step**: `steps/a.md` — in wave 2\n", "steps/a.md", []string{"a.md"}, false, true, false},
		{"a remark after a long dash", head + "- current phase: a.md — soon\n", "a.md", []string{"a.md"}, false, true, false},
		{"two bullets, one file", head + "- current_step_file: a.md\n- current_step: steps/a.md.\n", "a.md", []string{"a.md"}, false, true, false},
		{"two bullets, two files", head + "- current_step_file: a.md\n- current_step: b.md\n", "", []string{"a.md", "b.md"}, true, false, false},
		{"a labelled bullet is not counted", head + "- current_step_file: a.md\n- prior current_step: b.md\n- superseded current_phase: c.md\n", "a.md", []string{"a.md"}, false, true, false},
		{"a bullet in another section is not counted", head + "- x: 1\n## Recent Activity\n- current_step_file: b.md\n", "b.md", nil, false, false, true},
		{"no bullet: the first line naming it", "intro\nthe current_step_file: z.md\n" + head, "z.md", nil, false, false, true},
		{"a star bullet is not counted", head + "* current_step_file: a.md\n", "a.md", nil, false, false, true},
		{"nothing", head + "- branch: main\n", "", nil, false, false, false},
	} {
		got := pos(k.text)
		if got.StepFile != k.want || !reflect.DeepEqual(got.Names, k.names) || got.Ambiguous != k.ambiguous || got.FromBullet != k.bullet || got.Loose != k.loose {
			t.Errorf("position, %s: %+v", k.label, got)
		}
	}
	// The step file alone, as the resume preflight counts it: only a bullet naming the step file key.
	for _, k := range []struct {
		label, text, want string
		bullets           int
		names             []string
		ambiguous         bool
	}{
		{"a phase bullet beside the step file bullet is not a second name", head + "- current_phase: implementation\n- current_step_file: steps/dev-loop.md\n", "dev-loop.md", 1, []string{"dev-loop.md"}, false},
		{"a step bullet that is not the step file key is not counted", head + "- current_step: 4\n- current_step_file: a.md\n", "a.md", 1, []string{"a.md"}, false},
		{"the key in words, bold and quoted", head + "- **Current Step File**: `steps/a.md` — in wave 2\n", "a.md", 1, []string{"a.md"}, false},
		{"two bullets, one file", head + "- current_step_file: a.md\n- current-step-file: steps/a.md.\n", "a.md", 2, []string{"a.md"}, false},
		{"two bullets, two files", head + "- current_step_file: a.md\n- current_step_file: b.md\n", "", 2, []string{"a.md", "b.md"}, true},
		{"a labelled bullet is not counted", head + "- current_step_file: a.md\n- prior current_step_file: b.md\n", "a.md", 1, []string{"a.md"}, false},
		{"a bullet in another section is not counted", head + "- x: 1\n## Recent Activity\n- current_step_file: b.md\n", "", 0, nil, false},
		{"a star bullet is not counted", head + "* current_step_file: a.md\n", "", 0, nil, false},
		{"the key after the colon is not counted", head + "- note: current_step_file a.md\n", "", 0, nil, false},
		{"two characters between the words is another key", head + "- current__step_file: a.md\n", "", 0, nil, false},
		{"a bullet that names no file", head + "- current_step_file:\n", "", 1, nil, false},
		{"only a phase bullet", head + "- current_phase: implementation\n", "", 0, nil, false},
	} {
		got := SnapshotStepFile(SnapshotParse([]byte(k.text)))
		if got.Name != k.want || got.Bullets != k.bullets || !reflect.DeepEqual(got.Names, k.names) || got.Ambiguous != k.ambiguous {
			t.Errorf("step file, %s: %+v", k.label, got)
		}
	}
	// The same pair read by the wider reader gives two names: that is the difference the narrow one is for.
	if got := pos(head + "- current_phase: implementation\n- current_step_file: steps/dev-loop.md\n"); !got.Ambiguous || len(got.Names) != 2 {
		t.Errorf("the wider reader on a phase bullet beside a step file bullet: %+v", got)
	}
	for text, want := range map[string]string{
		head + "- branch: topic/x\n":                                                         "topic/x",
		head + "  - **Current_Branch**: `topic/x` (pushed)\n":                                "topic/x",
		head + "- finalized_branch : main, then gone\n":                                      "main,",
		head + "- x: 1\n## Recent Activity\n- git_branch: late\n":                            "late",
		"## Recent Activity\n- branch: late\n" + head + "- branch: early\n":                  "early",
		head + "- branch:\n- branch: second\n":                                               "",
		head + "- the branch: main\n## Open Items\n- branch: elsewhere\n":                    "",
		"- branch: before any section\n" + head + "- x: 1\n":                                 "",
		head + "- x: 1\n## Recent Activity\n- 2026-01-02T03:04Z gate passed\n- BRANCH: Up\n": "Up",
	} {
		if got, ok := SnapshotBranch(SnapshotParse([]byte(text))); got != want || ok != (want != "") {
			t.Errorf("recorded branch of %q: %q %v", text, got, ok)
		}
	}
	for line, want := range map[string]string{
		"- branch: main":          "main",
		"- branch:main":           "main",
		"* `git_branch`: `a/b` x": "a/b",
		"- branch: **":            "",
		"- branches: main":        "",
		"- note: branch: main":    "",
	} {
		if got := SnapshotBranchValue(line); got != want {
			t.Errorf("branch value of %q: %q", line, got)
		}
	}
	for text, want := range map[string]string{
		"- sprint_id: 12\n":                   "12",
		"- **sprint_id:** 12 (b)\n":           "12",
		"-sprint_id:7\n":                      "7",
		"x\n- sprint_id: 3\n- sprint_id: 4\n": "3",
		"  - sprint_id: 12\n":                 "",
		"- sprint_id: none\n":                 "",
		"- sprint_ids: 12\n":                  "",
	} {
		if id, ok := SnapshotSprintID(SnapshotParse([]byte(text))); id != want || ok != (want != "") {
			t.Errorf("sprint id of %q: %q %v", text, id, ok)
		}
	}
	for line, want := range map[string]bool{
		"- branch: main":            true,
		"  - **Current_Branch**: x": true,
		"* `git_branch`: x":         true,
		"finalized_branch : x":      true,
		"- the branch: main":        false,
		"- branches: main":          false,
		"- feature_branch: main":    false,
		"- branch main":             false,
		"- note: branch: main":      false,
	} {
		if SnapshotBranchLine(line) != want {
			t.Errorf("branch line %q: want %v", line, want)
		}
	}
	for line, want := range map[string]string{
		"- 2026-01-02T03:04Z x":    "2026-01-02T03:04:00",
		"- 2026-01-02T03:04:05Z x": "2026-01-02T03:04:05",
		"- 2026-01-02 x":           "2026-01-02T00:00:00",
		"- 2026-01-02T03:04 x":     "",
		"- 2026-01-02x":            "",
		" - 2026-01-02T03:04Z x":   "",
		"2026-01-02T03:04Z x":      "",
		"- at 2026-01-02T03:04Z":   "",
	} {
		if got := SnapshotStampKey(line); got != want {
			t.Errorf("stamp key of %q: %q", line, got)
		}
	}
	for _, w := range []string{SnapshotStatusInFlight, SnapshotStatusDelivered, SnapshotStatusStopped} {
		if !SnapshotStatusOK(w) {
			t.Errorf("%s is not a status", w)
		}
	}
	for _, w := range []string{"", "In-Flight", "in-flight ", "delivered", "done"} {
		if SnapshotStatusOK(w) {
			t.Errorf("%q is a status", w)
		}
	}
}

func TestSnapshotGateLines(t *testing.T) {
	call, bad := snapshotParseArgs([]string{"--gate-passed", "gate-3", "n_1-a", "2026-01-02T03:04:05Z", "build.md"}, func() string { return "topic" })
	if bad != nil {
		t.Fatal(bad.Msg)
	}
	want := []snapshotOp{
		{Name: "set-in", A: "Pipeline Position", B: "current_step_file", C: "build.md"},
		{Name: "set-in", A: "Pipeline Position", B: "last_gate_passed", C: "gate-3 (2026-01-02T03:04:05Z)"},
		{Name: "set-in", A: "Pipeline Position", B: "branch", C: "topic"},
		{Name: "activity", A: "2026-01-02T03:04Z gate gate-3 passed (nonce n_1-a)"},
	}
	if !reflect.DeepEqual(call.Ops, want) || call.HasActivity {
		t.Errorf("ops %+v", call.Ops)
	}
	lines := snapshotSkeleton("sprint.md", "1")
	for _, op := range call.Ops {
		res, ref := snapshotApply(lines, op, snapshotTestNow, nil)
		if ref != nil {
			t.Fatalf("%+v: %s", op, ref.Detail)
		}
		lines = res.Lines
	}
	written := string(snapshotText(lines))
	rec := func(text, label, utc, nonce string) bool {
		return SnapshotGateRecorded(SnapshotParse([]byte(text)), label, utc, nonce)
	}
	if !rec(written, "gate-3", "2026-01-02T03:04:05Z", "n_1-a") {
		t.Errorf("the lines the op wrote are not read as recorded:\n%s", written)
	}
	field, entry := snapshotGateLines("gate-3", "2026-01-02T03:04:05Z", "n_1-a")
	for _, k := range []struct {
		label, text string
		want        bool
	}{
		{"the field alone", "## Pipeline Position\n" + field + "\n", true},
		{"the entry alone", "## Recent Activity (newest first)\n" + entry + "\n", true},
		{"the field in the other section", "## Recent Activity\n" + field + "\n", false},
		{"the entry in the other section", "## Pipeline Position\n" + entry + "\n", false},
		{"the field indented", "## Pipeline Position\n  " + field + "\n", false},
		{"the entry quoted in a line", "## Recent Activity\n- note " + entry + "\n", false},
		{"the entry with more after it", "## Recent Activity\n" + entry + " again\n", false},
		{"neither", "## Pipeline Position\n## Recent Activity\n", false},
	} {
		if rec(k.text, "gate-3", "2026-01-02T03:04:05Z", "n_1-a") != k.want {
			t.Errorf("%s: want %v", k.label, k.want)
		}
	}
	for _, other := range [][3]string{{"gate-4", "2026-01-02T03:04:05Z", "n_1-a"}, {"gate-3", "2026-01-02T03:05:05Z", "n_1-a"}} {
		if rec(written, other[0], other[1], other[2]) {
			t.Errorf("another gate %v reads as recorded", other)
		}
	}
	// The same minute and label with another nonce: the field (to the second) decides alone.
	if rec("## Recent Activity\n"+entry+"\n", "gate-3", "2026-01-02T03:04:05Z", "other") {
		t.Error("another nonce's entry reads as recorded")
	}
}

func TestSnapshotParseArgs(t *testing.T) {
	branch := func() string { return "" }
	for _, k := range []struct {
		args []string
		want []snapshotOp
		bad  string // a piece of the refusal; "" for none
		flag string
	}{
		{args: []string{"--activity", "x"}, want: []snapshotOp{{Name: "activity", A: "x"}}},
		{args: []string{"--snapshot", "s.md", "--set", "k", "v"}, want: []snapshotOp{{Name: "set", A: "k", B: "v"}}},
		{args: []string{"--set", "k", "v", "Sec"}, want: []snapshotOp{{Name: "set-in", A: "Sec", B: "k", C: "v"}}},
		{args: []string{"--set", "k", "v", ""}, bad: "unknown argument ''"},
		{args: []string{"--set", "k", "v", "--activity", "x"}, want: []snapshotOp{{Name: "set", A: "k", B: "v"}, {Name: "activity", A: "x"}}},
		{args: []string{"--set", "sub_step", "a.md#b", "Pipeline Position"}, want: []snapshotOp{{Name: "set-in", A: "Pipeline Position", B: "sub_step", C: "a.md#b"}}},
		{args: []string{"--set", "sub_step", "a.md"}, bad: "is not <step-file>.md#<anchor>", flag: "--set"},
		{args: []string{"--line-add", "S", "t", "--bottom"}, want: []snapshotOp{{Name: "line-add", A: "S", B: "t", C: "1"}}},
		{args: []string{"--line-add", "S", "t"}, want: []snapshotOp{{Name: "line-add", A: "S", B: "t", C: "0"}}},
		{args: []string{"--line-add", "S", " # t"}, bad: "begins with '#'", flag: "--line-add"},
		{args: []string{"--line-replace", "S", "#m", "t"}, want: []snapshotOp{{Name: "line-replace", A: "S", B: "#m", C: "t"}}},
		{args: []string{"--row-status", "a", "stopped"}, want: []snapshotOp{{Name: "row-status", A: "a", B: "stopped"}}},
		{args: []string{"--row-status", "a", "done"}, bad: "'done' is not", flag: "--row-status"},
		{args: []string{"--row-set", "a", "agent", "b"}, bad: "identity", flag: "--row-set"},
		{args: []string{"--row-set", "a", "role", "b|c"}, bad: "cannot carry", flag: "--row-set"},
		{args: []string{"--row-set", "a", "status", "x"}, bad: "'x' is not", flag: "--row-set"},
		{args: []string{"--row-set", "a", "role", "x"}, want: []snapshotOp{{Name: "row-set", A: "a", B: "role", C: "x"}}},
		{args: []string{"--activity"}, bad: "needs 1 argument", flag: "--activity"},
		{args: []string{"--activity", ""}, bad: "non-empty", flag: "--activity"},
		{args: []string{"--activity", "a\nb"}, bad: "newline", flag: "--activity"},
		{args: []string{"--init", "s.md", "3"}, want: []snapshotOp{{Name: "init", A: "s.md", B: "3"}}},
		{args: []string{"--init", "s.md", "3a"}, bad: "not digits", flag: "--init"},
		{args: []string{"--init", "s .md", "3"}, bad: "whitespace", flag: "--init"},
		{args: []string{"--activity", "x", "--init", "s.md", "3"}, bad: "must be the first op", flag: "--init"},
		{args: []string{"--gate-passed", "g", "n n", "2026-01-02T03:04:05Z", "s.md"}, bad: "nonce", flag: "--gate-passed"},
		{args: []string{"--gate-passed", "g", "n", "2026-01-02T03:04Z", "s.md"}, bad: "not a UTC stamp", flag: "--gate-passed"},
		{args: []string{"--gate-passed", "g", "n", "2026-01-02T03:04:05Z"}, bad: "needs 4 argument", flag: "--gate-passed"},
		{args: []string{"--bogus"}, bad: "unknown argument '--bogus'; the ops are: --activity --open-item ", flag: "--bogus"},
		{args: []string{"--snapshot", "s.md"}, bad: "no op given"},
		{args: nil, bad: "no op given"},
		{args: []string{"--help", "nope"}, bad: "no op 'nope'"},
	} {
		call, bad := snapshotParseArgs(k.args, branch)
		switch {
		case k.bad == "" && bad != nil:
			t.Errorf("%q: refused: %s", k.args, bad.Msg)
		case k.bad == "":
			if !reflect.DeepEqual(call.Ops, k.want) {
				t.Errorf("%q: ops %+v", k.args, call.Ops)
			}
		case bad == nil:
			t.Errorf("%q: read, want a refusal with %q", k.args, k.bad)
		case !strings.Contains(bad.Msg, k.bad) || bad.Flag != k.flag:
			t.Errorf("%q: refusal %q of %q, want %q of %q", k.args, bad.Msg, bad.Flag, k.bad, k.flag)
		}
	}
	if call, _ := snapshotParseArgs([]string{"--snapshot", "x/s.md", "--open-item", "a", "--activity", "b"}, branch); call.Snapshot != "x/s.md" || !call.HasActivity {
		t.Errorf("%+v", call)
	}
	// Every op the parser reads has usage lines, and --help lists it.
	names := snapshotOpNames()
	if len(names) != 20 {
		t.Errorf("%d ops in the usage: %v", len(names), names)
	}
	help := strings.Join(snapshotHelp(), "\n")
	for _, n := range names {
		u := snapshotUsage(n)
		if len(u) == 0 || !strings.Contains(help, "  "+n+" ") {
			t.Errorf("%s: usage %v", n, u)
		}
		if call, bad := snapshotParseArgs([]string{"--help", strings.TrimPrefix(n, "--")}, branch); bad != nil || !reflect.DeepEqual(call.Help, u) {
			t.Errorf("--help %s: %v", n, bad)
		}
	}
	if u := snapshotUsage("--set"); len(u) != 11 || !strings.Contains(u[8], "sub_step") {
		t.Errorf("--set has two entries in the usage, %d lines", len(u))
	}
	if u := snapshotUsage("--row"); u != nil {
		t.Errorf("a part of a name has usage: %v", u)
	}
}

func TestSnapshotPayloadAndSurvivors(t *testing.T) {
	old := []string{"a", "b", "a", "", "long line number one here"}
	cand := []string{"a", "a", "a", "", "", "c", "b"}
	if got := snapshotPayload(old, cand); !reflect.DeepEqual(got, []string{"a", "c"}) {
		t.Errorf("payload %q", got)
	}
	if got := snapshotPayload(nil, []string{"x", "", "x"}); !reflect.DeepEqual(got, []string{"x", "x"}) {
		t.Errorf("payload of a new file %q", got)
	}
	if got := snapshotPayload(old, old); got != nil {
		t.Errorf("payload of no change %q", got)
	}
	long := "- current_step_file: a-long-step-name.md"
	for _, k := range []struct {
		label     string
		old, cand []string
		want      int
	}{
		{"a long line gone", []string{long, "x"}, []string{"x"}, 1},
		{"a long line kept with a carriage return after it", []string{long}, []string{"\t " + long + " \r"}, 1},
		{"a line of 19 bytes gone", []string{"1234567890123456789"}, nil, 0},
		{"a line of 20 bytes gone", []string{"12345678901234567890"}, nil, 1},
		{"20 bytes only with its blanks", []string{"  123456789012345678\t"}, nil, 0},
		{"bytes, not letters: ten two-byte letters", []string{"éééééééééé"}, nil, 1},
		{"nine of them", []string{"ééééééééé"}, nil, 0},
	} {
		if got := snapshotLostLines(k.old, k.cand); got != k.want {
			t.Errorf("lost, %s: %d", k.label, got)
		}
	}
	if SnapshotConservationMinBytes != 20 {
		t.Errorf("the threshold is %d", SnapshotConservationMinBytes)
	}
	// The scalar --set of the position: its replaced line is listed as surviving (must-not 8).
	ops := []snapshotOp{{Name: "set", A: "current_step_file", B: "b.md"}, {Name: "set-in", A: "S", B: "branch", C: "t"}, {Name: "activity", A: "x"}}
	keys := snapshotSetKeys(ops)
	if !reflect.DeepEqual(keys, []string{"current_step_file", "branch"}) {
		t.Errorf("keys %v", keys)
	}
	oldL := []string{long, "  - **branch:** main", "- branchy: no", "- other: gone", "- kept: 1"}
	candL := []string{"- current_step_file: b.md", "- branch: t", "- kept: 1"}
	got := string(snapshotSurvivors("STAGED\n", oldL, candL, keys))
	if want := "STAGED\n" + long + "\n- **branch:** main\n"; got != want {
		t.Errorf("survivors %q, want %q", got, want)
	}
	if got := string(snapshotSurvivors("", oldL, candL, nil)); got != "" {
		t.Errorf("no --set, no survivors: %q", got)
	}
	warn := snapshotWarnLines([]byte("x\nWARN .c.1: big\nWARNING no\n WARN no\nWARN two\n"), ".c.1", "snap.md")
	if !reflect.DeepEqual(warn, []string{"WARN snap.md: big", "WARN two"}) {
		t.Errorf("warn %q", warn)
	}
}

func TestSnapshotBudget(t *testing.T) {
	hp := "HANDOFF" + " " + "POINT"
	lines := []string{
		"## Pipeline Position",
		"- 2020-01-01T00:00Z outside the section",
		"## Recent Activity",
		"- 2026-01-05T00:00Z newest",
		"- unstamped, keyed by the one below",
		"- 2026-01-03T00:00Z third",
		"  its second line",
		"",
		"- 2026-01-03 date only",
		"- 2026-01-01T00:00:30Z oldest",
		"at the margin, no bullet",
		"- 2026-01-01T00:00Z pinned: " + "x",
		"  " + "Operator Source: the operator",
		"- " + hp + " at story 3",
		"- 2026-01-01T00:00Z added by this call",
		"- no stamp",
		"  - branch: main",
		"- 2026-01-02T00:00Z has a branch line but its own stamp",
		"  - branch: main",
		"## Open Items",
		"- 2020-01-01T00:00Z an old open item",
	}
	payload := []string{"- 2026-01-01T00:00Z added by this call"}
	size := snapshotSize(lines)
	// The order entries leave in: oldest key first; equal keys, the lower in the file first.
	order := []string{
		"- 2026-01-01T00:00:30Z oldest",
		"- 2026-01-02T00:00Z has a branch line but its own stamp",
		"- 2026-01-03 date only",
		"- 2026-01-03T00:00Z third",
		"- unstamped, keyed by the one below",
		"- 2026-01-05T00:00Z newest",
	}
	left := size
	for n := 1; n <= len(order); n++ {
		mv := snapshotBudget(lines, payload, size, left-1, snapshotTestNow)
		if mv.Moved != n {
			t.Fatalf("to get under %d: %d moved, want %d", left-1, mv.Moved, n)
		}
		kept := strings.Join(mv.Lines, "\n")
		for i, e := range order {
			if strings.Contains(kept, e) != (i >= n) {
				t.Errorf("%d moved: %q kept=%v", n, e, strings.Contains(kept, e))
			}
		}
		left = snapshotSize(mv.Lines)
		if int64(len(mv.Staged)) < size-left {
			t.Errorf("%d moved: staged %d bytes for %d taken", n, len(mv.Staged), size-left)
		}
	}
	all := snapshotBudget(lines, payload, size, 0, snapshotTestNow)
	want := []string{
		"## Pipeline Position",
		"- 2020-01-01T00:00Z outside the section",
		"## Recent Activity",
		"",
		"at the margin, no bullet",
		"- 2026-01-01T00:00Z pinned: x",
		"  Operator Source: the operator",
		"- " + hp + " at story 3",
		"- 2026-01-01T00:00Z added by this call",
		"- no stamp",
		"  - branch: main",
		"## Open Items",
		"- 2020-01-01T00:00Z an old open item",
	}
	if all.Moved != len(order) || !reflect.DeepEqual(all.Lines, want) {
		t.Errorf("everything movable: %d moved, left %q", all.Moved, all.Lines)
	}
	head := "## [MOVED " + snapshotTestNow + " from pipeline-snapshot.md -- Recent Activity via snapshot-update budget]\n\n"
	if !strings.HasPrefix(all.Staged, head+"- 2026-01-05T00:00Z newest\n- unstamped, keyed by the one below\n- 2026-01-03T00:00Z third\n  its second line\n- 2026-01-03 date only\n") || !strings.HasSuffix(all.Staged, "  - branch: main\n\n") {
		t.Errorf("staged %q", all.Staged)
	}
	if len(all.Summary) != len(order) || all.Summary[0] != "moved to history (budget): Recent Activity: - 2026-01-05T00:00Z newest" {
		t.Errorf("summary %q", all.Summary)
	}
	if none := snapshotBudget(lines, payload, size, size, snapshotTestNow); none.Moved != 0 || none.Staged != "" || !reflect.DeepEqual(none.Lines, lines) {
		t.Errorf("within the target: %+v", none)
	}
	long := "- 2026-01-01T00:00Z " + strings.Repeat("x", 100)
	if mv := snapshotBudget([]string{"## Recent Activity", long}, nil, 200, 0, snapshotTestNow); len(mv.Summary) != 1 || len(mv.Summary[0]) != len("moved to history (budget): Recent Activity: ")+80 {
		t.Errorf("a long entry's summary: %q", mv.Summary)
	}
	for _, k := range []struct {
		label                    string
		moved                    int
		after, bpt, ceiling, old int64
		want                     bool
	}{
		{"nothing moved", 0, 10, 4, 100, 100, false},
		{"within the ceiling", 1, 400, 4, 100, 10, true},
		{"a byte's worth over the ceiling, larger than the old file", 1, 404, 4, 100, 403, false},
		{"over the ceiling, no larger than the old file", 1, 404, 4, 100, 404, true},
	} {
		if got := snapshotBudgetAccepts(k.moved, k.after, k.bpt, k.ceiling, k.old); got != k.want {
			t.Errorf("accepts, %s: %v", k.label, got)
		}
	}
	for s, want := range map[string]int64{"0": 0, "0042": 42, "": -1, "4.2": -1, "-1": -1, " 1": -1, "1234567890123456": -1} {
		n, ok := snapshotDigits(s)
		if ok != (want >= 0) || (ok && n != want) {
			t.Errorf("digits %q: %d %v", s, n, ok)
		}
	}
}

func TestSnapshotLockWait(t *testing.T) {
	for env, want := range map[string]time.Duration{
		"":    10 * time.Second,
		"25":  2500 * time.Millisecond,
		"0":   0,
		"x":   10 * time.Second,
		"-5":  10 * time.Second,
		"1.5": 10 * time.Second,
	} {
		if got := snapshotLockWait(env); got != want {
			t.Errorf("wait for %q: %v", env, got)
		}
	}
	w := base.World{Root: "/r", Layout: base.Distribution, Env: func(string) string { return "3" }}
	at := SnapshotLockAt(w, "/elsewhere/dir/snap.md")
	if at.Dir != "/elsewhere/dir/.pipeline-snapshot.md.lock" || at.Wait != 300*time.Millisecond {
		t.Errorf("lock beside a named snapshot: %+v", at)
	}
}
