package record

import (
	"encoding/json"
	"strings"
	"time"

	"ai-dlc/internal/base"
)

// StepChange is one row of the step change record: when the snapshot's step, or its sprint, became another.
// Every value is a string, and one that could not be read is StepChangeNone. From equals To on a row of a sprint
// that changed while the step stood.
type StepChange struct {
	Time   string `json:"time"` // UTC, to the second
	Sprint string `json:"sprint"`
	From   string `json:"from"`
	To     string `json:"to"`
}

// StepChangeNone stands for a step or a sprint that could not be read.
const StepChangeNone = "none"

// stepChangeOf compares the snapshot a call read with the one it wrote. changed is false when neither the step nor
// the sprint is another.
func stepChangeOf(was, is []byte, now time.Time) (c StepChange, changed bool) {
	read := func(text []byte) (step, sprint string) {
		d := SnapshotParse(text)
		step = base.TrimRightSpaceC(SnapshotStepFile(d).Name) // a line that ends in CR LF names the same step
		if step == "" {
			step = StepChangeNone
		}
		sprint, ok := SnapshotSprintID(d)
		if !ok {
			sprint = StepChangeNone
		}
		return step, sprint
	}
	from, before := read(was)
	to, sprint := read(is)
	return StepChange{now.UTC().Format(time.RFC3339), sprint, from, to}, from != to || before != sprint
}

// stepChangeLine is a row as the record holds it.
func stepChangeLine(c StepChange) []byte {
	q := func(s string) string { return statefileQuote(s, true) }
	return []byte(`{"time":` + q(c.Time) + `,"sprint":` + q(c.Sprint) + `,"from":` + q(c.From) + `,"to":` + q(c.To) + "}\n")
}

// StepChangesParse reads the record's bytes: every row in file order. A line that is not a JSON object with the four
// values is skipped and counted; a blank line is neither.
func StepChangesParse(data []byte) (rows []StepChange, skipped int) {
	for _, l := range splitLines(data) {
		if base.TrimSpaceC(l) == "" {
			continue
		}
		var c StepChange
		if !strings.HasPrefix(base.TrimSpaceC(l), "{") || json.Unmarshal([]byte(l), &c) != nil ||
			c.Time == "" || c.Sprint == "" || c.From == "" || c.To == "" {
			skipped++
			continue
		}
		rows = append(rows, c)
	}
	return rows, skipped
}
