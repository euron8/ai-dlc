package update

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

const classifyNoBlockers = "0 HARD blockers."

const classifyNoteSameCommit = "base and theirs are the same commit, so no layer entry could be compared with a change: the list " +
	"above is silent about the layers rather than clean on them. Run it again with the base this pull started from."

const classifyNoteAtTheirs = "at least one installed core file is already byte for byte theirs, which is the sign that the base is " +
	"stale. Against such a base this list is silent about edits made in core rather than clean on them. Run it again with " +
	"the base this pull started from."

// classifyBlockersOf puts the two answers together. What either could not tell stands in the result.
func classifyBlockersOf(layers ClassifyAnswer[ClassifyLayer], core ClassifyAnswer[ClassifyDrift], afterWrite, sameCommit bool) ClassifyAnswer[ClassifyBlocker] {
	out := ClassifyAnswer[ClassifyBlocker]{State: min(layers.State, core.State)}
	out.Refusals = append(classifyRefusalsOf("layers", layers), classifyRefusalsOf("core-drift", core)...)
	if len(out.Refusals) > 0 {
		out.State = min(out.State, ClassifyPartial)
	}
	atTheirs := false
	for _, l := range layers.Rows {
		if l.Hard {
			out.Rows = append(out.Rows, ClassifyBlocker{Detector: "layers", Status: l.Status, Path: l.Entry, Key: l.Key()})
		}
	}
	for _, d := range core.Rows {
		atTheirs = atTheirs || d.Status == "CORE-AT-THEIRS"
		if d.Hard {
			out.Rows = append(out.Rows, ClassifyBlocker{Detector: "core-drift", Status: d.Status, Path: strings.TrimPrefix(d.Core, "core/")})
		}
	}
	slices.SortFunc(out.Rows, func(a, b ClassifyBlocker) int {
		return cmp.Or(cmp.Compare(a.Status, b.Status), cmp.Compare(a.Path, b.Path), cmp.Compare(a.Key, b.Key))
	})
	out.Rows = slices.Compact(out.Rows)
	if sameCommit {
		out.Notes = append(out.Notes, classifyLine("DRIFT-RANGE-DEGENERATE", classifyNoteSameCommit))
	}
	if atTheirs && !afterWrite {
		out.Notes = append(out.Notes, classifyLine("CORE-AT-THEIRS", classifyNoteAtTheirs))
	}
	return out
}

// classifyBlockersName is what a refusal and a report call the list of blockers.
const classifyBlockersName = "blockers"

// classifyRefusalsOf is what a detector refused; one that stopped and named nothing is still a refusal.
func classifyRefusalsOf[R any](detector string, a ClassifyAnswer[R]) []ClassifyRefusal {
	if err := a.Err(); err != nil && len(a.Refusals) == 0 {
		return []ClassifyRefusal{{Detector: detector, Cause: "not-run", Text: err.Error()}}
	}
	return slices.Clone(a.Refusals)
}

func classifyLine(status, text string) string { return fmt.Sprintf("%-32s %s", status, text) }

// ClassifyBlockersText is the section of the report that carries them, one line each and a newline after each.
// The line that says there are none is in it only when a is clean.
func ClassifyBlockersText(a ClassifyAnswer[ClassifyBlocker]) string {
	var lines []string
	for _, r := range classifyRefusalsOf(classifyBlockersName, a) {
		lines = append(lines, classifyLine("DETECTOR-REFUSED", classifyRefusedText(r)))
	}
	if a.Clean() {
		lines = append(lines, classifyNoBlockers)
	}
	for _, b := range a.Rows {
		text := classifyLine(b.Status, base.ShownName(b.Path))
		if b.Key != "" {
			text += " " + b.Key
		}
		lines = append(lines, text)
	}
	return strings.Join(append(lines, a.Notes...), "\n") + "\n"
}

func classifyRefusedText(r ClassifyRefusal) string {
	text := fmt.Sprintf("%s could not finish (%s: %s), so this list is NOT a clean sheet: any HARD row below is what it reached before it "+
		"stopped, never the set.", r.Detector, r.Cause, r.Text)
	if r.Next != "" {
		text += " Ask it alone: `" + r.Next + "`"
	}
	return text
}

// Key is what a missing verdict must name, as it is printed; "" for every other row. No value in it holds a
// space or a closing bracket.
func (l ClassifyLayer) Key() string {
	if l.Status != ClassifyVerdictMissing {
		return ""
	}
	if l.Clause == "" || l.Digest == "" || l.Read == "" {
		return "[adjudication-key missing]"
	}
	return "[adjudication-key clause=" + l.Clause + " subject_digest=" + l.Digest + " read=" + l.Read + "]"
}

// classifyNext is the command that asks one detector alone about the same two commits. The clone comes last: the report
// takes it out before it compares two renders.
func classifyNext(detector string, r ClassifyRefs) string {
	return NextStep(ClassifyVerb, "--only", detector, "--base", r.Base, "--theirs", r.Theirs, "--dist", r.Dist.Dir())
}
