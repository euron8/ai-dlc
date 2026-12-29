package update

import (
	"errors"
	"slices"
	"strings"
)

// ClassifyRefs is what every detector is asked about: one project, and two commits of the releases. Base and
// Theirs are full commit ids. ClassifyOpen makes it.
type ClassifyRefs struct {
	Dist         *Dist
	Proj         Proj
	Base, Theirs string
}

// ClassifyState says how far a detector got. The zero value is "not run".
type ClassifyState int

const (
	ClassifyNotRun ClassifyState = iota
	ClassifyPartial
	ClassifyRan
)

// ClassifyRefusal is one thing a detector could not tell. Cause is one word. Next, when set, is the command that asks
// that detector alone.
type ClassifyRefusal struct{ Detector, Cause, Text, Next string }

// ClassifyAnswer is what a detector found. Rows may stand beside a refusal; they are then true and not all.
type ClassifyAnswer[R any] struct {
	State    ClassifyState
	Rows     []R
	Refusals []ClassifyRefusal
	Notes    []string
	Unjudged []string // what was left out, or judged otherwise than it should be, and why; no path outside the project
}

// Err is nil only when the detector ran to its end and refused nothing.
func (a ClassifyAnswer[R]) Err() error {
	if a.State == ClassifyRan && len(a.Refusals) == 0 {
		return nil
	}
	if len(a.Refusals) == 0 {
		return errors.New("the detector did not run to its end")
	}
	var said []string
	for _, r := range a.Refusals {
		said = append(said, r.Detector+": "+r.Cause+": "+r.Text)
	}
	return errors.New(strings.Join(said, "; "))
}

// Clean says the detector ran to its end, left nothing out and found nothing.
func (a ClassifyAnswer[R]) Clean() bool {
	return a.Err() == nil && len(a.Rows) == 0 && len(a.Unjudged) == 0
}

// ClassifyFile is one core file and what the pull may do with it. Pass is the reading that made the row, Git the
// letter of git's status, Core the distribution's path, Project the installed one, Now a moved file's new
// installed place. Rendered is the id of the project's copy when that is the base's text with the examples the
// self-update rendered in it: it then stands for the base's.
type ClassifyFile struct {
	Pass                       string
	Git                        byte
	Core, Project, Now, Bucket string
	Rendered                   string
}

// ClassifyCarried is the one carried-path rule: the project changed this machinery file, so no program writes
// over it unasked.
func ClassifyCarried(f ClassifyFile, machinery []string) bool {
	return (strings.Contains(f.Bucket, "->CLASSIFY") || strings.Contains(f.Bucket, "consumer-edited")) &&
		slices.Contains(machinery, f.Core)
}

// ClassifyTemplate is one file made from a template at setup.
type ClassifyTemplate struct{ Template, Project, Bucket string }

// ClassifySite is one answer about a file that carries values filled in at setup.
type ClassifySite struct {
	Status, Core, Project, Site string
	Line                        int
	Failing                     bool
	Detail                      string
}

// ClassifyDrift is one core file whose installed copy is not the release's.
type ClassifyDrift struct {
	Status, Core, Project, Bucket, Detail string
	Hard                                  bool
}

const (
	// ClassifyAdjudicatedToken opens the detail of a layer row that a recorded verdict answers.
	ClassifyAdjudicatedToken = "adjudicated"
	// ClassifyKeepVerdict is the verdict that forbids every step that retires the entry.
	ClassifyKeepVerdict = "still-additive"
)

// ClassifyVerdictMissing is the status of a layer row that waits for a recorded verdict.
const ClassifyVerdictMissing = "HARD-LAYER-ADJUDICATION-MISSING"

// ClassifyLayer is one answer about an override or an extension.
type ClassifyLayer struct {
	Status, Entry, Target, Detail string
	Hard                          bool
	Verdict                       string // the recorded verdict; "" when none is
	ReplacesWith                  []string
	RetireAnchor                  string
	Clause, Digest, Read          string // of a row that lacks its verdict: what the verdict must name
}

// ClassifySubject is one layer entry a session may record a verdict on. Digest is "" when it could not be computed.
// Verdicts are the ones that clear every row of the subject; NotClearing says which half a recorded one lacks.
type ClassifySubject struct {
	Entry, Target, Digest string
	Verdicts, Clauses     []string
	NotClearing           string
}

// The number spaces of a ClassifyHit.
const (
	ClassifySpaceCheck = "check"
	ClassifySpaceRule  = "rule"
)

// ClassifyHit is one heading of an extension whose number core uses too. Relabelled is the heading that ends
// the collision; it is "" when no label can be written: the entry has no id, or is of a kind that takes none.
type ClassifyHit struct {
	Entry, Kind                      string
	Line                             int
	Space, Number                    string
	Heading, CoreHeading, Relabelled string
	SameTitle, Labelled, NewThisPull bool
}

// ClassifySides says which copies of core the collision test reads.
type ClassifySides struct{ Installed, Theirs bool }

// ClassifyFinding is one use of something a release retired.
type ClassifyFinding struct {
	Status, Path string
	Line         int
	Detail       string
}

// ClassifyPredicate is one rule on the project's records and whether the pull changes its verdicts. Population
// is fixed text; every number is in Counts.
type ClassifyPredicate struct{ Status, Subject, Population, Counts, Detail string }

// ClassifyBlocker is one row that stops the pull. Key is what a missing verdict must name.
type ClassifyBlocker struct{ Detector, Status, Path, Key string }

// ClassifyBlockersInput hands over answers the caller already has; nil means "ask". AfterWrite is the question
// put after the release was written.
type ClassifyBlockersInput struct {
	AfterWrite bool
	Layers     *ClassifyAnswer[ClassifyLayer]
	Core       *ClassifyAnswer[ClassifyDrift]
}

// ClassifyRegistered is what registering one drifted core file did, or would do. The three paths are "" when
// that file is not part of it.
type ClassifyRegistered struct {
	Outcome                       string
	Override, Extension, Reverted string
	Lines                         []string
}

// ClassifyJoined is which of the project's records name a file the pull changes.
type ClassifyJoined struct {
	Moved, Files                      []string
	Listed, Read, Hits, Past, History int
	Unscoped, Unreadable              string
}

// ClassifyDiffOptions is how the derivation comparison is run. BaseRoot is a tree that holds the base release;
// "" makes one. Record writes the owed record.
type ClassifyDiffOptions struct {
	BaseRoot string
	Record   bool
	LogName  string
}

// The outcomes of ClassifyDifferential.
const (
	ClassifyDiffNone    = "none-broken"
	ClassifyDiffBroken  = "newly-failing"
	ClassifyDiffRefused = "refused"
)

// ClassifyDerivation is one recorded derivation, run before and after.
type ClassifyDerivation struct {
	Status, File           string
	Line                   int
	Before, After, Command string
	Recorded, Actual       string // of one the pull broke: what the record holds and what it prints now
}

// ClassifyDiffNote is one thing the comparison cannot attribute to the pull. Reason is one word.
type ClassifyDiffNote struct{ Reason, Subject, Text string }

// ClassifyDiffReport is the derivation comparison's answer. Cause is one word, of a refusal only.
type ClassifyDiffReport struct {
	Outcome, Cause, Text string
	Rows                 []ClassifyDerivation
	Notes                []ClassifyDiffNote
	Compared, OutOfScope int
}

// ClassifyBlock is one changed place of two texts: the lines of a that went and the lines of b that came, in
// order, without their newlines. Two texts that differ only in the final newline give a block whose lines are the
// same on both sides, one side Open. First is the 1-based line; with no lines on that side it is the line before.
type ClassifyBlock struct {
	AFirst, BFirst int
	AOpen, BOpen   bool // the last line of that side is the end of a text with no final newline
	A, B           []string
}
