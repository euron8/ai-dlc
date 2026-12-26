package state

import (
	"bytes"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/derive"
)

// The words `requirements rederive` prints; a step file acts on them.
const (
	RequirementsRederiveDone    = "REDERIVED"
	RequirementsRederiveSkipped = "SKIPPED"
	RequirementsRederiveStale   = "STILL-STALE"
)

// RequirementsRederiveStaleKey is the Result.Values key naming the files that are still stale, one a line, as
// the caller named them.
const RequirementsRederiveStaleKey = "stale"

// requirementsRederiveFence is one command whose recorded output the check did not accept.
type requirementsRederiveFence struct {
	Line    int // the command's line
	Command string
}

// requirementsRederiveFences is every derivation of a report that has a verdict and does not reproduce, the last
// in the file first: a rewrite then moves no line that is still to be rewritten. One the check accepts as it
// stands (reproduced, superseded, moved only in its line numbers) is not among them.
func requirementsRederiveFences(ds []derive.Derivation) []requirementsRederiveFence {
	var out []requirementsRederiveFence
	for _, d := range ds {
		switch d.Kind {
		case derive.KindStale, derive.KindRefused, derive.KindReadsStdin:
			out = append(out, requirementsRederiveFence{Line: d.Line, Command: d.Command})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Line > out[j].Line })
	return out
}

// requirementsRederiveUnrun says why a report is no verdict, "" when it is one.
func requirementsRederiveUnrun(rep derive.Report) string {
	if rep.Refused != "" {
		return rep.Refused
	}
	for _, d := range rep.Derivations {
		if d.Kind == derive.KindUnrun {
			return fmt.Sprintf("the command at line %d did not run to completion: %s", d.Line, d.Why)
		}
	}
	if rep.Unrun > 0 || rep.Outcome == derive.OutcomeUnrun {
		return "a command did not run to completion"
	}
	return ""
}

// requirementsRederiveCompares says whether a stage of a pipeline is one whose exit status 1 is an answer (no
// match, a difference, false) and whose failure has a higher status.
func requirementsRederiveCompares(s derive.Segment) bool {
	switch s.Cmd {
	case "grep", "rg", "diff", "test":
		return true
	}
	return false
}

// requirementsRederiveFailed says why a command that ran to its end has no output to record, "" when it has. A
// status of 1 is an answer only from a command of one stage that compares. In a pipeline the status is that of
// the last stage to end with one other than 0, which says nothing of the stages before it, so every status but 0
// is a failure there, and what the command printed is not a derivation.
func requirementsRederiveFailed(stages []derive.Segment, status int) string {
	if status == 0 || (status == 1 && len(stages) == 1 && requirementsRederiveCompares(stages[0])) {
		return ""
	}
	return fmt.Sprintf("its command failed with exit status %d", status)
}

// requirementsRederivePair is the command at a line of a text, with the indent of its block. ok is false when the
// text has no such command there.
func requirementsRederivePair(blocks []derive.Block, f requirementsRederiveFence) (p derive.Pair, indent string, ok bool) {
	for _, b := range blocks {
		for _, p := range b.Pairs {
			if p.Line == f.Line && p.Command == f.Command {
				return p, b.Indent, true
			}
		}
	}
	return derive.Pair{}, "", false
}

// requirementsRederiveRewrite puts a command's output in place of the lines recorded under it: each line with the
// block's indent, an empty one empty. Every other line keeps its bytes. why is set, and nothing is rewritten, when
// the text has no such command at that line, when the output holds a NUL byte or is not valid UTF-8, or when the output, read back from the block, would not be all of
// what is recorded there (a line of it would end the block or open another command).
func requirementsRederiveRewrite(text []byte, f requirementsRederiveFence, output []byte) (out []byte, why string) {
	if bytes.IndexByte(output, 0) >= 0 {
		return nil, "its output holds a NUL byte, which a block cannot record"
	}
	if !utf8.Valid(output) {
		return nil, "its output is not valid UTF-8, which a block cannot record"
	}
	before := derive.Blocks(text)
	p, indent, ok := requirementsRederivePair(before, f)
	if !ok {
		return nil, "the file no longer holds this command at this line"
	}
	lines := strings.SplitAfter(string(text), "\n")
	var fresh []string
	if len(output) > 0 {
		fresh = strings.Split(strings.TrimSuffix(string(output), "\n"), "\n")
	}
	var b strings.Builder
	for _, l := range lines[:p.Line] {
		b.WriteString(l)
	}
	for _, l := range fresh {
		if l != "" {
			b.WriteString(indent + l)
		}
		b.WriteString("\n")
	}
	rest := p.Line
	if p.OutTo > 0 {
		rest = p.OutTo
	}
	for _, l := range lines[rest:] {
		b.WriteString(l)
	}
	out = []byte(b.String())

	after := derive.Blocks(out)
	q, _, ok := requirementsRederivePair(after, f)
	held := 0
	if q.OutTo > 0 {
		held = q.OutTo - q.OutFrom + 1
	}
	if !ok || held != len(fresh) || len(after) != len(before) {
		return nil, "its output holds a line that cannot be recorded in a block"
	}
	return out, ""
}
