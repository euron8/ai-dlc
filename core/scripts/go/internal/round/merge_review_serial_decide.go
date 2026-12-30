package round

import (
	"fmt"
	"slices"
	"strings"
)

// The rules a serial review file, one written by a single reviewer, is held to before it is relied on.

// mergeReviewSerialOwner is who changes a serial review file.
const mergeReviewSerialOwner = "serial"

func mergeReviewSerialBad(format string, a ...any) *mergeReviewRefusal {
	return mergeReviewRefuse(mergeReviewSerialOwner, fmt.Sprintf(format, a...))
}

func mergeReviewSerialAbsent(file string) *mergeReviewRefusal {
	return mergeReviewSerialBad("%s is not a regular file; write the review file, then check it", file)
}

// mergeReviewSerialVerdict is the one value Check 1 reads from the file, a verdict of its gate.
func mergeReviewSerialVerdict(l mergeReviewLifts, data []byte, file string) (string, *mergeReviewRefusal) {
	c, bad := mergeReviewCheck1Read(l.Pattern, data, file)
	switch {
	case bad != nil:
		bad.Owner = mergeReviewSerialOwner
		return "", bad
	case c.Doubt != "":
		return "", mergeReviewSerialBad("%s %s; write the file as UTF-8 text with the verdict line in plain letters and blanks", file, c.Doubt)
	case c.Count < 1:
		return "", mergeReviewSerialBad("%s matches Check 1's verdict pattern 0 time(s); write the verdict as '## Verdict' with the value alone on the next non-blank line, or as one 'Verdict: <VALUE>' line", file)
	case c.Distinct != 1:
		return "", mergeReviewSerialBad("%s matches Check 1's verdict pattern %d time(s) reading %d different values (%s); matches reading one value are one verdict, different values fail Check 1. Write the verdict in one form, never both, and keep every other line off that pattern (per-AC results go in a pipe-led table)", file, c.Count, c.Distinct, c.List())
	case !slices.Contains(l.Gate.Ranked, c.First):
		return "", mergeReviewSerialBad("Check 1 reads '%s' from %s, which is not one of %s (%s's ## Verdict set); write the value alone, a member of that set", c.First, file, l.Gate.RankedText(), l.Gate.RoleName)
	}
	return c.First, nil
}

// mergeReviewSerialPass holds the pass suffix of a serial QA file's name to digits.
func mergeReviewSerialPass(file string) *mergeReviewRefusal {
	stem := strings.TrimSuffix(mergePathBase(file), ".md")
	const mark = "-qa-validation-p"
	i := strings.LastIndex(stem, mark)
	if i < 0 || mergeReviewDigits(stem[i+len(mark):]) {
		return nil
	}
	return mergeReviewSerialBad("%s carries pass marker -p%s; a pass suffix must be digits", file, stem[i+len(mark):])
}

// mergeReviewSerialRange is the range a serial QA review is judged over.
type mergeReviewSerialRange struct {
	Repo     string         // the review's own repository, "" for none
	Base     string         // the base's commit, "" for none
	Frozen   string         // the frozen end's commit, "" for none
	Lead     bool           // the lead re-runs the check at the go-signal sha
	Seat     string         // under Lead, the base the seat gave
	Recorded bool           // Base is the dispatch sha of the lead's record
	Name     string         // under Lead, the record's name
	At       mergeLeadPlace // under Lead, where the records lie
}

func mergeReviewSerialNoRepo(file string) *mergeReviewRefusal {
	return mergeReviewSerialBad("%s is not inside a git worktree; the lead re-runs the check on the review file at the path it assigned", file)
}

func mergeReviewSerialNoSignal(given, repo string) *mergeReviewRefusal {
	return mergeReviewSerialBad("--lead-range go-signal sha '%s' is not a commit in %s; pass the full sha the lead recorded at the gate-2 go-signal", given, repo)
}

// mergeReviewSerialSlot holds the review to its sprint's own directory in its own repository.
func mergeReviewSerialSlot(file, repo, spelled, physical, top string) (sprint string, bad *mergeReviewRefusal) {
	sprint, ok := mergePathReviewSprint(spelled)
	if ok && physical != "" && top != "" && physical == top+"/"+mergePathReviews+"s"+sprint {
		return sprint, nil
	}
	return "", mergeReviewSerialBad("%s is not at docs"+"/reviews/s<N>/ in its own repository %s (physically %s); the lead re-runs the check on the review path it assigned, never on a path the seat reports", file, repo, mergePathOr(physical, "unresolved"))
}

func mergeReviewSerialNoName(file, sprint, idx string) *mergeReviewRefusal {
	return mergeReviewSerialBad("%s names no story index the lead record can be keyed on (s%s-%s); write the review at the path qa.md names", file, sprint, mergePathOr(idx, "<none>"))
}

func mergeReviewSerialStray(file, record string, r mergeReviewSerialRange) *mergeReviewRefusal {
	return mergeReviewSerialBad("the go-signal sha %s does not descend from the dispatch sha %s in %s, so %s reviewed a history the story was not dispatched on; send the story back to the dev to rebuild it on its dispatched branch", r.Frozen, r.Base, record, file)
}

func mergeReviewSerialUnrecorded(record string, r mergeReviewSerialRange) string {
	return fmt.Sprintf("LEGACY-UNRECORDED: %s has no dispatch record at %s; checked over the seat base %s as 0.994.0 did (the dispatch step writes it with %s)",
		r.Name, record, mergePathOr(r.Seat, "-"), mergeCommand(MergeRecordDispatchVerb))
}

// mergeReviewSerialSha holds a review the lead checks to the go-signal sha, by one line of its own, where the role
// file at the dispatch sha asks for the line. legacy is the line to print where it does not.
func mergeReviewSerialSha(file string, l mergeReviewLifts, p mergeReviewShard, at mergeEraRole, r mergeReviewSerialRange) (legacy string, bad *mergeReviewRefusal) {
	if !at.Found || !mergeEraHas(at.Text, mergeReviewRshaSentinel) {
		return "LEGACY: reviewed-sha not checked: " + mergePathOr(at.At, l.Gate.RoleName+" (absent at "+r.Base+" and on disk)") +
			" prescribes no " + mergeReviewRshaSentinel + " line", nil
	}
	if p.ReviewedSha.Count != 1 {
		return "", mergeReviewSerialBad("%s carries %d 'reviewed-sha:' line(s) outside a fence; %s prescribes exactly one, naming the go-signal sha %s", file, p.ReviewedSha.Count, at.At, r.Frozen)
	}
	if p.ReviewedSha.Text != r.Frozen {
		return "", mergeReviewSerialBad("%s reviewed '%s', not the go-signal sha %s alone; the validation is of another tree, or its reviewed-sha: line carries more than the full sha", file, mergeReviewDash(p.ReviewedSha.Text), r.Frozen)
	}
	return "", nil
}

// mergeReviewSerialEra is what the role files say of a serial review's canonical run.
type mergeReviewSerialEra struct {
	Held   bool   // the review is held to a canonical run
	Legacy string // the line to print when it is not
	Run    string // held or legacy: whether the run must be a recorded one
	RunAt  string // what said so
	Note   string // what every refusal of the canonical run ends in
}

// mergeReviewSerialEraOf decides both eras. The installed role file can hold a review and never let it off. Under
// the lead's range the role file at a recorded dispatch sha decides alone; a base the seat gave never does.
func mergeReviewSerialEraOf(l mergeReviewLifts, at mergeEraRole, r mergeReviewSerialRange) (e mergeReviewSerialEra) {
	alone := r.Lead && r.Recorded && at.Tracked
	installed := false // held by the installed role file where the seat's base would not
	ask := func(sentinels ...string) string {
		era := mergeEraSerial(l.Role, at, alone, sentinels...)
		if r.Lead && !r.Recorded && era == mergeEraByRole && !mergeEraHas(at.Text, sentinels...) {
			installed = true
		}
		return era
	}
	canon := mergeReviewCanonSentinel
	switch ask(canon) {
	case mergeEraByRole:
	case mergeEraAbsent:
		where := ""
		if r.Base != "" {
			where = " at " + r.Base + " or on disk"
		}
		e.Note = " (held: " + l.RolePath + " prescribes no " + canon + " label, and the checked repo " + mergePathOr(r.Repo, "<none>") + " has no " + l.Gate.RoleName + " in either layout" + where + ")"
	case mergeEraByBase:
		if !mergeEraHas(l.Role, canon) {
			e.Note = " (held: " + at.At + " prescribes the " + canon + " label; " + l.RolePath + ", under the project root, does not)"
		}
	default:
		e.Legacy = mergeReviewCanonLegacy(at.At)
		return e
	}
	e.Held, e.Run, e.RunAt = true, mergeEraLegacy, mergePathOr(at.At, l.RolePath)
	if era := ask(mergeEraRunSentinels...); era == mergeEraByRole || era == mergeEraByBase {
		e.Run = mergeEraHeld
	}
	if installed {
		e.Note += " (held by the installed " + l.RolePath + ", not by qa.md at the seat base " + mergePathOr(r.Seat, "-") + ": " + r.Name +
			" has no dispatch record, and a seat-supplied base never decides the era; record the dispatch with '" +
			mergeCommand(MergeRecordDispatchVerb, r.Name, "<dispatch sha>") + "' from the lead checkout, or re-run QA at the current base)"
	}
	return e
}

func mergeReviewSerialNowhere(file string) *mergeReviewRefusal {
	return mergeReviewSerialBad("--range was given and %s is not inside a git worktree to read it in", file)
}

func mergeReviewSerialOK(file, verdict string) string {
	return "SERIAL-OK: " + file + " verdict=" + verdict
}
