package round

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
	"ai-dlc/internal/shard"
)

// The canonical run of a passing QA review: the project's full collection, run and recorded; or a claim that none
// was owed, held to the story.

// mergeReviewCanonConv is the conventions file a canonical run is declared in, under a repository.
const mergeReviewCanonConv = "docs/" + "coding-conventions.md"

// mergeReviewCanonAsk is one review whose canonical run is judged.
type mergeReviewCanonAsk struct {
	File, Owner string // the file that carries the lines, and who changes it
	Data        []byte
	Verdict     string
	Suffix      string // the review files' own name part
	Repo        string // the repository the range is read in
	Base        string // "" when no range was given
	Frozen      string
	Conv        shard.PartRoConventions
	ConvPath    string // "" when it cannot be read
	Index       string // the story index in the review's name, "" for none
	Sprint      string // the sprint in the review's path, "" for none
	LeadBase    bool   // Base is one the lead wrote
	Story       string // the story file as given, "" for none
	Note        string // what every refusal ends in
	Run         mergeReviewBindRun
}

func (a mergeReviewCanonAsk) serial() bool { return a.Owner == "serial" }

func (a mergeReviewCanonAsk) refuse(format string, v ...any) *mergeReviewRefusal {
	return mergeReviewRefuse(a.Owner, fmt.Sprintf(format, v...)+a.Note)
}

// undecided is refuse over an answer of the shard package: exit 2 when it could not tell.
func (a mergeReviewCanonAsk) undecided(ans shard.PartRo, format string, v ...any) *mergeReviewRefusal {
	r := a.refuse(format, v...)
	if ans.Answer == shard.PartRoUnevaluable {
		r.Exit = 2
	}
	return r
}

// mergeReviewCanonAcquits says whether the QA role file at the frozen sha asks for no canonical run. A role file
// that cannot be read asks for one, and so does the lead's record.
func mergeReviewCanonAcquits(role mergeEraRole, recorded string) bool {
	return role.Found && !mergeEraHas(role.Text, mergeReviewCanonSentinel) && recorded != mergeEraHeld
}

func mergeReviewCanonLegacy(at string) string {
	return "LEGACY: canonical-run lines not checked: " + at + " prescribes no " + mergeReviewCanonSentinel + " label"
}

// mergeReviewCanonRunEra is the run record's era where the lead recorded none; no role file asks for no record.
func mergeReviewCanonRunEra(era, worktree, from string) (string, string) {
	if era == mergeEraNone {
		return mergeEraLegacy, worktree + " (no qa.md at the base " + from + " or on disk)"
	}
	return era, "qa.md at the base " + from + " in " + worktree
}

// mergeReviewCanonHeldNote is what every refusal ends in when the rule is held for want of a role file.
func mergeReviewCanonHeldNote(role mergeEraRole, m mergeReviewSetManifest) string {
	if role.Found {
		return ""
	}
	p := mergeEraRolePaths(mergeEraQA)[0]
	return " (held: qa.md is neither tracked at " + m.Sha + ":" + p + " nor on disk at " + m.Worktree + "/" + p + ", either layout)"
}

// hidden refuses a label that is there and is not read because of a fence that nothing closes; nil when none is.
func (a mergeReviewCanonAsk) hidden(label string) *mergeReviewRefusal {
	_, open := shard.PartLabelHidden(a.Data, label)
	if open == 0 {
		return nil
	}
	return a.refuse("%s reads PASS and its '%s' line cannot be read: the code fence opened at line %d is never closed; close it", a.File, label, open)
}

// mergeReviewCanonUnshaped is the invocation of a 'Canonical run:' line the grammar takes for no run and the lead's
// record may hold: not a none form, not a run that collects and runs no test, in an era that reads a record. ask is
// false otherwise.
func mergeReviewCanonUnshaped(a mergeReviewCanonAsk) (span string, ask bool) {
	run, found := shard.PartLabel(a.Data, "Canonical run:")
	if !found || a.Run.Era == mergeEraLegacy || shard.PartRunShape(run, a.Conv) || shard.PartNoneReason(run) != shard.PartRoNoneNot || shard.PartNoTestRun(run, a.Conv) {
		return "", false
	}
	span = shard.PartRunSpan(run)
	return span, span != ""
}

// mergeReviewCanonRecorded says whether a lead record holds a run of this invocation, of any pass and at any sha.
// The recorded form is the one the recorder writes, mergeRecordRunInvocation(argv), and it is compared byte for
// byte: the normal form of the result compare drops '=' and backticks.
func mergeReviewCanonRecorded(data []byte, span string) bool {
	for _, x := range mergeReviewBindRuns(data) {
		if invocation, _ := record.MergeLeadTextGet(data, "run."+x.Key+".invocation"); invocation == span {
			return true
		}
	}
	return false
}

// mergeReviewCanonClaim reads the canonical run's line: a run, or a claim (true) that none was owed. recorded says
// that the lead's record holds a run of the line's invocation, which makes it a run whatever the command is named.
func mergeReviewCanonClaim(a mergeReviewCanonAsk, recorded bool) (run string, claim bool, bad *mergeReviewRefusal) {
	run, found := shard.PartLabel(a.Data, "Canonical run:")
	if !found {
		if bad := a.hidden("Canonical run:"); bad != nil {
			return "", false, bad
		}
		return "", false, a.refuse("%s reads PASS and carries no 'Canonical run:' line; a PASS waits for QA's own canonical full-collection run: write 'Canonical run: <invocation and working directory>' and 'Canonical result: <its summary line with counts>' (or 'Canonical run: none, <reason>' when the story's diff is record-only). A consumer whose overrides/ entry shadows qa.md's Validation Checklist adopts these two lines into it (the reconcile's HARD-OVERRIDE-DRIFT-SECTION adjudication)", a.File)
	}
	if recorded || shard.PartRunShape(run, a.Conv) {
		return run, false, nil
	}
	if shard.PartNoneReason(run) == shard.PartRoNoneBare {
		return run, true, a.refuse("%s 'Canonical run: %s' gives no reason; write 'none, <reason>' (accepted only on a record-only diff), 'none, <AC-id> waives it' (accepted only when the story at a lead-written base carries that AC's '## Canonical-run waivers' entry) or the run itself", a.File, run)
	}
	if a.Story == "" || a.Base == "" || a.Frozen == "" {
		recording := ""
		if _, ask := mergeReviewCanonUnshaped(a); ask {
			recording = ". An invocation recorded for this story is a run too: record it with " + a.Run.remedy()
		}
		return run, true, a.refuse("%s 'Canonical run: %s' records no run (no backticked invocation, `$ ` line or count; a wrapper is a run only when %s declares it, with its options and a bare `--` before `<pytest args>`, and the run passes it only declared options), so it claims the record-only exemption, and no --story and --range were given to decide it; re-run with --story <story file> --range <base> <frozen>, or record the run%s",
			a.File, mergePathOr(run, "<empty>"), mergeReviewCanonConv, recording)
	}
	return run, true, nil
}

// mergeReviewCanonOrder and mergeReviewCanonGateOne hold a serial seat's own base to one the story's first gate
// could have used.
func mergeReviewCanonOrder(a mergeReviewCanonAsk, ancestor bool) *mergeReviewRefusal {
	if ancestor {
		return nil
	}
	return a.refuse("%[1]s claims the record-only exemption over --range %[2]s %[3]s, and %[2]s is not an ancestor of %[3]s; pass the base gate 1 used", a.File, a.Base, a.Frozen)
}

func mergeReviewCanonGateOne(a mergeReviewCanonAsk, ans shard.PartRo) *mergeReviewRefusal {
	if ans.Answer == shard.PartRoYes {
		return nil
	}
	return a.undecided(ans, "%[1]s claims the record-only exemption over --range %[2]s %[3]s, and %[2]s is not the story's gate-1 base (%[4]s); the exemption is decided over the WHOLE story, from the base gate 1 used, on every pass", a.File, a.Base, a.Frozen, ans.Text)
}

// mergeReviewCanonWaived judges the waiver the story carries at the base. waived ends the check; neither a waiver
// nor a refusal leaves the claim to the range.
func mergeReviewCanonWaived(a mergeReviewCanonAsk, run string, ans shard.PartRo) (waived bool, bad *mergeReviewRefusal) {
	switch {
	case ans.Answer == shard.PartRoNo:
		return false, nil
	case ans.Answer != shard.PartRoYes:
		return false, a.undecided(ans, "%s 'Canonical run: %s': the canonical-run waiver test could not decide over %s at %s (exit 2: %s); repair the story or the range and check again", a.File, run, a.Story, a.Base, ans.Text)
	case a.LeadBase:
		return true, nil
	}
	how := "record the partition with '" + mergeCommand(MergeRecordPartitionVerb, "<shard-dir>") + "' from the lead checkout at the gate-2 partition, so the base is the lead's"
	if a.serial() {
		how = "record the story's dispatch with '" + mergeCommand(MergeRecordDispatchVerb, "s<N>-<idx>", "<dispatch sha>") + "' from the lead checkout and re-run with --lead-range, so the base is the lead's"
	}
	return false, a.refuse("%s 'Canonical run: %s' claims a canonical-run waiver (%s), and the base %s it is read at was not written by the lead; a waiver is honoured only over a lead-written base: %s", a.File, run, ans.Text, a.Base, how)
}

// mergeReviewCanonRecordOnly holds a claim to a range that changes record paths only.
func mergeReviewCanonRecordOnly(a mergeReviewCanonAsk, run string, ans shard.PartRo) *mergeReviewRefusal {
	if ans.Answer == shard.PartRoYes {
		return nil
	}
	return a.undecided(ans, "%s 'Canonical run: %s' claims the record-only exemption, and %s..%s is not record-only for %s (%s); run the canonical full collection and record it, or waive it from planning: a '- **<AC-id>** waives the canonical run: <reason>' entry under '## Canonical-run waivers' in the story at the base, claimed as 'Canonical run: none, <AC-id> waives it'",
		a.File, mergePathOr(run, "<empty>"), a.Base, a.Frozen, a.Story, ans.Text)
}

var (
	mergeReviewCanonRunning = mergeReviewCanonWords("not finished", "in progress", "still running")
	mergeReviewCanonCounted = regexp.MustCompile(`[0-9]+[[:space:]]+(passed|failed|collected|errors?)([^a-z]|$)`)
)

// mergeReviewCanonResult holds a run to the full collection, and reads the summary line it left.
func mergeReviewCanonResult(a mergeReviewCanonAsk, run string) (result string, bad *mergeReviewRefusal) {
	if canonical, reason := shard.PartRunFilter(run, a.Conv); !canonical {
		conv := ""
		if a.ConvPath != "" {
			conv = " (" + a.ConvPath + ")"
		}
		return "", a.refuse("%s 'Canonical run: %s' %s; the canonical run is the full collection the project's conventions declare%s", a.File, run, reason, conv)
	}
	result, found := shard.PartLabel(a.Data, "Canonical result:")
	switch {
	case !found:
		if bad := a.hidden("Canonical result:"); bad != nil {
			return "", bad
		}
		return "", a.refuse("%s reads PASS with no 'Canonical result:' line; a PASS waits for the canonical run's summary line: write 'Canonical result: <its counts>'", a.File)
	case mergeReviewCanonRunning.MatchString(result):
		return "", a.refuse("%s 'Canonical result: %s' says the run has not finished; a PASS waits for the run's summary line", a.File, result)
	case !mergeReviewCanonCounted.MatchString(base.LowerASCII(result)):
		return "", a.refuse("%s 'Canonical result: %s' carries no count; copy the run's summary line (e.g. '812 passed, 3 skipped')", a.File, result)
	}
	return result, nil
}

// mergeReviewCanonWords finds any of the phrases in a result: the letters in either case, the long s and the
// i with and without its dot read as the plain letters, and any run of blanks between two words.
func mergeReviewCanonWords(phrases ...string) *regexp.Regexp {
	var b strings.Builder
	for i, phrase := range phrases {
		if i > 0 {
			b.WriteByte('|')
		}
		for _, c := range []byte(phrase) {
			switch c {
			case ' ':
				b.WriteString(`[\s\x{b}\x{85}\p{Z}]+`)
			case 's':
				b.WriteString(`[sS\x{17f}]`)
			case 'i':
				b.WriteString(`[iI\x{130}\x{131}]`)
			default:
				b.WriteString("[" + string(c) + string(c-'a'+'A') + "]")
			}
		}
	}
	return regexp.MustCompile(b.String())
}
