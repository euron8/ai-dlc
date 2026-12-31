package update

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

const (
	applyReadoptOK          = "ok"
	applyReadoptStub        = "stub"
	applyReadoptUndecidable = "undecidable"
	applyReadoptStale       = "stale"

	// applyReadoptWhy stands in a printed command where the person's reason goes.
	applyReadoptWhy = "<why the old text still stands>"
)

func applyBars(rows []string) []string {
	var out []string
	for _, r := range rows {
		out = append(out, "    | "+r)
	}
	return out
}

// applyTextBars is lines of a file as printed.
func applyTextBars(lines []string) []string {
	shown := make([]string, len(lines))
	for i, l := range lines {
		shown[i] = base.ShownLine(l)
	}
	return applyBars(shown)
}

// applyStubLines is the refusal of an override that shadows a pointer. lead is its first word.
func applyStubLines(r applyReadopt, lead string) []string {
	out := []string{lead + "  " + r.Name + ": OVERRIDE-SHADOWS-POINTER-STUB -- a shadowed section holds a pointer to the rule, not the rule."}
	out = append(out, applyBars(r.Stub)...)
	return append(out,
		"  Merged or stamped, this entry would clear the block while the file that binds carries none of its body.",
		"  Only retire is open. First carry its rows upstream, as a change to the text that owns the rule, then:",
		"  "+applyStampStep(r, "retire"))
}

func applyStampStep(r applyReadopt, how string, more ...string) string {
	return applyRun(ApplyReadoptStampVerb, append(append(r.Given, "--theirs", r.Short, r.Rel, how), more...)...)
}

// applyUnresolvedLines is why an entry could not be compared, and the ways out of it.
func applyUnresolvedLines(r applyReadopt) []string {
	out := applyBars(r.Unresolved)
	if r.Lost {
		out = append(out, "  Set `base_sha:` to the release commit this override was made from, or keep the override as it is with a reason:")
	} else if len(r.Shadow.Files) > 1 {
		out = append(out, "  Make one override for each core file, each with its own `shadows:` and body, or keep it as it is with a reason:")
	} else {
		out = append(out, "  Point `shadows:` at a heading that core has, or keep the override as it is with a reason:")
	}
	return append(out, "  "+applyStampStep(r, "reaffirm", "--note", applyReadoptWhy))
}

func applyUnadoptedLines(r applyReadopt) []string {
	if len(r.Unadopted) == 0 {
		return nil
	}
	out := []string{fmt.Sprintf("UNADOPTED-CORE-TEXT (report)  %s: %d line(s) that core@%s adds to the shadowed text are not in the body.", r.Name, len(r.Unadopted), r.Short)}
	out = append(out, applyTextBars(r.Unadopted)...)
	return append(out, "  The override stands in place of that text, so no session sees it, and once stamped no pull offers it again.",
		"  A report, not a refusal: a body that says it in other words is listed too.")
}

// applyReadoptVerdict is what the check prints, and its outcome.
func applyReadoptVerdict(r applyReadopt) (outcome string, lines []string) {
	switch {
	case len(r.Stub) > 0:
		return applyReadoptStub, applyStubLines(r, "BLOCKED")
	case len(r.Unresolved) > 0:
		return applyReadoptUndecidable, append([]string{"UNDECIDABLE  " + r.Name + ": it cannot be compared with core."}, applyUnresolvedLines(r)...)
	case len(r.Stale) > 0:
		lines = append([]string{fmt.Sprintf("STALE-CORE-TEXT  %s: %d line(s) copied from core@%s that core@%s no longer has.", r.Name, len(r.Stale), base.ShownName(r.Override.BaseSHA), r.Short)}, applyTextBars(r.Stale)...)
		return applyReadoptStale, append(lines, "  A session obeys this override, not core. Take core's new text into the body, or keep the old with a reason:",
			"  "+applyStampStep(r, "reaffirm", "--note", applyReadoptWhy))
	}
	return applyReadoptOK, append(applyUnadoptedLines(r), "OK  "+r.Name+": the body holds no core text that the release has dropped.")
}

// applyStampRefusal is why a stamp may not be made; nil when it may.
func applyStampRefusal(r applyReadopt, how, note string) []string {
	if how == "retire" {
		return nil
	}
	if len(r.Stub) > 0 {
		return applyStubLines(r, "REFUSED")
	}
	if at := applyConflictLines(r.Text); len(at) > 0 {
		return []string{fmt.Sprintf("REFUSED  %s: a merge's conflict marks are still on line(s) %s. Settle each, then stamp.", r.Name, strings.Trim(fmt.Sprint(at), "[]"))}
	}
	if how == "reaffirm" {
		if why := strings.Trim(note, " \t"); why == "" || why == applyReadoptWhy {
			return []string{"REFUSED  " + r.Name + ": reaffirm needs --note with the reason the old text still stands, so the record shows that somebody decided."}
		}
		return nil
	}
	if len(r.Unresolved) > 0 {
		return append([]string{"REFUSED  " + r.Name + ": it cannot be compared with core, so nothing shows that the old text is gone."}, applyUnresolvedLines(r)...)
	}
	if len(r.Stale) > 0 {
		out := append([]string{fmt.Sprintf("REFUSED  %s: %d line(s) that core has dropped are still in the body.", r.Name, len(r.Stale))}, applyTextBars(r.Stale)...)
		return append(out, "  Take core@"+r.Short+"'s text into the body and stamp again, or keep the old with a reason:",
			"  "+applyStampStep(r, "reaffirm", "--note", applyReadoptWhy))
	}
	return nil
}
