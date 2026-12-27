package update

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// applyCheckLines is all that a called check said, a line each: what it printed, its findings, and what it wrote to
// Stderr.
func applyCheckLines(res base.Result) []string {
	out := applyLines(res.Printed)
	for _, f := range res.Findings {
		out = append(out, base.FindingLine(f))
	}
	return append(out, applyLines(res.PrintedErr)...)
}

func applyLines(text []byte) (out []string) {
	for _, l := range strings.Split(string(text), "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

// applyGateOf is a called check's answer. A check that was skipped looked at nothing, so it did not run.
func applyGateOf(name string, res base.Result) applyGateCheck {
	c := applyGateCheck{Name: name, Ran: res.Status == "", Exit: res.Exit, Rows: applyCheckLines(res)}
	if !c.Ran {
		c.Why = "it was skipped: " + res.Reason
	}
	return c
}

// applyGateSitesOf is the answer about the files that carry values filled in at setup. Every file compared has a
// row, so an answer with none compared nothing.
func applyGateSitesOf(a ClassifyAnswer[ClassifySite]) applyGateCheck {
	c := applyGateCheck{Name: applyGateSites, Ran: a.State != ClassifyNotRun}
	for _, r := range a.Rows {
		at := r.Project
		if r.Line > 0 {
			at = fmt.Sprintf("%s:%d", at, r.Line)
		}
		row := r.Status + "\t" + at
		for _, more := range []string{r.Site, r.Detail} {
			if more != "" {
				row += "\t" + more
			}
		}
		c.Rows = append(c.Rows, row)
		if r.Failing {
			c.Exit = 1
		}
	}
	c.Rows = append(c.Rows, a.Notes...)
	if err := a.Err(); err != nil {
		c.Exit, c.Why = 2, err.Error()
	} else if len(a.Rows) == 0 {
		c.Exit, c.Why = 2, "it compared no file"
	}
	return c
}

// applyGateBlockersOf is the answer about the rows that stop a pull. One that stands does not fail the check: the
// verdict counts it.
func applyGateBlockersOf(a ClassifyAnswer[ClassifyBlocker]) applyGateCheck {
	c := applyGateCheck{Name: applyGateBlockers, Ran: a.State != ClassifyNotRun, Rows: applyLines([]byte(ClassifyBlockersText(a)))}
	if err := a.Err(); err != nil {
		c.Exit, c.Why = 2, err.Error()
	}
	return c
}

// applyRefs is the arguments of a verb about one pull.
type applyRefs struct{ Dist, Base, Theirs string }

// applyRefsOf reads them. bad says what is wrong with them.
func applyRefsOf(args []string) (r applyRefs, bad string) {
	for i := 0; i < len(args); i += 2 {
		var to *string
		switch args[i] {
		case "--dist":
			to = &r.Dist
		case "--base":
			to = &r.Base
		case "--theirs":
			to = &r.Theirs
		default:
			return r, "not an argument: " + base.ShownName(args[i])
		}
		if i+1 == len(args) || args[i+1] == "" {
			return r, args[i] + " needs a value"
		}
		if *to != "" {
			return r, args[i] + " is given twice"
		}
		*to = args[i+1]
	}
	if r.Base == "" || r.Theirs == "" {
		return r, "--base and --theirs are both needed"
	}
	return r, ""
}
