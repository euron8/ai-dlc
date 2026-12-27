package update

import (
	"errors"

	"ai-dlc/internal/base"
)

// The self-update: whether the engine may update itself before the rest of a release is applied, and the
// update itself.
const (
	SelfupGateVerb     = "self-update gate"
	SelfupSafeStopVerb = "self-update safe-stop"
	SelfupPushVerb     = "self-update push"
)

// The gate's three answers, as Values["outcome"] and SelfupAnswer.Outcome carry them.
const (
	SelfupOK        = "ok"        // exit 0: the slice may be written and pushed on its own
	SelfupDefer     = "defer"     // exit 1: the slice goes with the apply
	SelfupUndecided = "undecided" // exit 2: could not tell; the slice goes with the apply
)

// SelfupRange is what the gate judges. Consumer is the project's root; Base and Theirs are commits of the release
// clone, and Dist is that clone's directory: "" for the one the project's own fetch keeps.
type SelfupRange struct {
	Dist, Base, Theirs, Consumer string
}

// SelfupRow is one line of the gate's answer, printed as its three fields with a tab between them.
type SelfupRow struct {
	Word, Subject, Text string
}

// SelfupAnswer is what the gate answers. Its zero value is no answer: Outcome is then "".
type SelfupAnswer struct {
	Outcome  string
	Rows     []SelfupRow
	Record   string   // the gate record written, from the project's root; "" when none could be
	SafeStop string   // the release to pull to first; "" for none
	Carried  []string // distribution paths of the machinery files the project edited: never written
}

var (
	errSelfupShortCommit = errors.New("the release must be named by its whole commit id")
)

// SelfupIsGateRecord says whether a file name, with no directory, is one the gate gives its records.
func SelfupIsGateRecord(name string) bool { return selfupGateRecordName(name) }

func init() {
	base.Register(base.Verb{Name: SelfupGateVerb, Usage: "[--dist <repo>] <base> <theirs> <consumer>", Run: selfupGateRun})
	base.Register(base.Verb{Name: SelfupSafeStopVerb, Usage: "[--dist <repo>] <base> <theirs> <consumer>", Run: selfupSafeStopRun})
	base.Register(base.Verb{Name: SelfupPushVerb, Usage: "[--dist <repo>] <base> <theirs> <consumer> <remote>", Run: selfupPushRun})
}
