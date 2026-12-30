package update

import (
	"ai-dlc/internal/base"
)

// The verbs of the apply. Another unit's remedy text names a verb by its constant.
const (
	ApplyGatesVerb        = "apply gates"
	ApplyTokensVerb       = "apply leftover-tokens"
	ApplyAfterVerb        = "apply after-write"
	ApplyReadoptVerb      = "apply readopt"
	ApplyReadoptCheckVerb = "apply readopt-check"
	ApplyReadoptStampVerb = "apply readopt-stamp"
	ApplyAdoptVerb        = "apply adopt-checks"
	ApplyRelabelVerb      = "apply relabel"
)

// ApplyRequest names one pull. Base and Theirs are refs as the caller has them: each is resolved to a commit
// once, before anything else, and one the release clone does not hold is an error.
type ApplyRequest struct {
	Dist         *Dist
	Base, Theirs string
	Carried      bool     // the pull carries the machinery slice, so the skill pair is stamped with the rulebook's
	Reported     bool     // the pull writes a report, so a finish that finds none knows that it was lost
	proj         Proj     // the opening of the project that the command has already, if projShared may take it
	Whole        []string // the --whole files of the deliver that asks, which a deliver that is named keeps
}

// The words an ApplyReport's Outcome holds.
const (
	ApplyApplied        = "applied"
	ApplyFinished       = "finished"
	ApplyWithheld       = "withheld" // rows are outstanding; the stamp has not moved
	ApplyReportMismatch = "report-mismatch"
	ApplyAlreadyApplied = "already-applied"
	ApplyGoTreeConflict = "go-tree-conflict"
	ApplyMismatch       = "identity-mismatch" // finish: the tree is not this pull's
	ApplyClear          = "clear"             // the classify check was made; Checks holds its answers
)

// ApplyAsk is one row of a pull that has a recommended option, which is taken. Digest is what an answer of an earlier engine's update quotes. old is where the file stands when a layout moved core's files since;
// Path then names the place in core of today.
type ApplyAsk struct{ Family, Path, Digest, old string }

// ApplyReport is what a stage of the pull did.
type ApplyReport struct {
	Outcome   string
	Rows      []ApplyRow      // in the order made
	Cause     string          // with ApplyReportMismatch the report check's text, with ApplyAlreadyApplied what is left to do; whole lines
	Decisions []ApplyDecision // for the caller to write
	Checks    []ApplyCheck    // of the classify check alone
	Wrote     bool            // a file of the project was changed, or may have been
	Exit      int
}

// ApplyClassifyCheck says of each file both sides changed whether its merge can be made without a person: only the values
// filled in at setup are the project's own. The answer is in Checks, and Exit is 0 whatever it is. It writes nothing,
// and does not ask for the approval of the report.
func ApplyClassifyCheck(w base.World, r ApplyRequest) (ApplyReport, error) {
	return applyDo(w, r, (*applyPull).classifyCheck)
}

// ApplyRun brings the project to theirs and never stamps. The report is valid beside an error: it holds every
// row and decision made until then, and Wrote is set before the first write is tried.
func ApplyRun(w base.World, r ApplyRequest) (ApplyReport, error) {
	return applyDo(w, r, (*applyPull).run)
}

// ApplyFinish checks the applied tree and stamps it when nothing is outstanding. It writes no core file. The
// report is valid beside an error, as ApplyRun's is.
func ApplyFinish(w base.World, r ApplyRequest) (ApplyReport, error) {
	return applyDo(w, r, (*applyPull).finish)
}

// The words an ApplyMerge's Outcome holds.
const (
	ApplyMerged   = "merged"
	ApplyConflict = "conflict" // the override holds the marks, and a row of it is in the ledger
	ApplyStub     = "stub"     // the override shadows a rule that only points elsewhere; nothing was written
	ApplyRefused  = "refused"  // it cannot be merged as it stands; nothing was written
)

// ApplyMerge is what a merge of an override with theirs did.
type ApplyMerge struct {
	Outcome string
	Blob    string     // merged: the override's new blob, raw bytes
	Digest  string     // conflict: the digest of its row in the ledger
	Line    int        // conflict: the first line of its marks
	Rows    []ApplyRow // stub and refused: the refusal, its remedy whole; merged and conflict: a section that was left out
	Wrote   bool
}

// applyDo opens the pull and runs one of its stages.
func applyDo(w base.World, r ApplyRequest, stage func(*applyPull) (ApplyReport, error)) (ApplyReport, error) {
	a, err := applyOpen(w, r)
	if err != nil {
		return ApplyReport{Exit: 2}, err
	}
	return stage(a)
}

// ApplyCheck is one file that both sides changed. Why says what keeps it from being merged without a person.
type ApplyCheck struct {
	Core, Project string
	Clean         bool
	Why           string
}
