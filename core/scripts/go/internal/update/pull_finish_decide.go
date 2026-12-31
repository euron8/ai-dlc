package update

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
)

// pullFinishLines are the rows of a finish as they are printed: what the session owes, and whether it held the stamp.
func pullFinishLines(rows []ApplyRow) (lines []string, missing int) {
	for _, r := range rows {
		if r.Kind != ApplyWorklist {
			continue
		}
		holds := "withheld"
		if r.Advisory {
			holds = "advisory"
		}
		if r.Code == "finish-declared-missing" {
			missing++
		}
		lines = append(lines, pullDecideLine(r.Code, r.Subject, holds))
	}
	return lines, missing
}

// pullDecideLine is one DECIDE row. A subject comes from a row, which holds it as it is shown.
func pullDecideLine(kind, subject, state string) string {
	if subject == "" {
		subject = "-"
	}
	return "DECIDE " + kind + " " + subject + " " + state
}

// pullRowsText is rows as a run's own file holds them.
func pullRowsText(rows []ApplyRow) (string, error) {
	var b strings.Builder
	for _, r := range rows {
		line, err := ApplyRowLine(r)
		if err != nil {
			return "", fmt.Errorf("the row %q cannot be printed: %w", r.Code, err)
		}
		b.WriteString(line + "\n")
	}
	return b.String(), nil
}

const (
	pullEscPending = "docs/escalations/pending.md"
	pullEscRel     = ".claude/skills/ai-dlc/escalations.md"
	pullEscStatus  = "the `**Status:**` line of " + pullEscRel
	pullEscEnd     = "the `**Terminal statuses**` line of it"
)

// pullEscRepairs are the entries of the escalation file that the planning gate will fail, one per entry. They hold nothing up.
func pullEscRepairs(found []checks.EscFinding) (lines []string, made []ApplyDecision) {
	seen := map[string]bool{}
	for _, f := range found {
		at, head, why := fmt.Sprintf("%s:%d", f.Path, f.Line), base.ShownName(f.Header), ""
		switch {
		case seen[at] || f.Kind != checks.EscKindStatusless && f.Kind != checks.EscKindOutOfVocab:
			continue
		case f.Kind == checks.EscKindStatusless:
			why = "dated escalation entry " + head + " has no **Status:** field and fails the planning gate; add a `**Status:** <token>` line under it, the token one of " + pullEscStatus
		case f.Token == "" || f.Token == "(none)":
			why = "escalation entry " + head + " carries no token after Status: and fails the planning gate; add one of " + pullEscStatus + " or " + pullEscEnd
		default:
			why = "escalation entry " + head + " carries the out-of-vocabulary status " + base.ShownName(f.Token) + " and fails the planning gate; replace it with one of " + pullEscStatus + " or " + pullEscEnd
		}
		seen[at] = true
		lines = append(lines, "WORKLIST pre-gate-repair "+at+" "+head)
		made = append(made, ApplyDecision{Kind: "pre-gate-repair", Path: at, Digest: "-", Decider: "script", Verdict: "worklist", Evidence: why})
	}
	return lines, made
}
