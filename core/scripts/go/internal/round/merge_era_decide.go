package round

import "bytes"

// A review is held to a line only when the role file it was written under prescribes that line. Each sentinel is
// the phrase a role file prescribes one by, matched as plain text.
const (
	mergeEraCanonSentinel    = "column-0 `Canonical run:`"
	mergeEraAdvisorSentinel  = "column-0 `advisor:`"
	mergeEraReviewedSentinel = "column-0 `reviewed-sha: <full go-signal sha>`"

	// MergeRunSentinel is how a role file prescribes the run record, naming the verb that writes it.
	MergeRunSentinel = "column-0 `Canonical result:` copied from `" + MergeRecordRunVerb + "`"
	// mergeEraRunSentinelFlag is the same sentence naming the flag that wrote it before the verb.
	mergeEraRunSentinelFlag = "column-0 `Canonical result:` copied from `--" + "record-run`"
)

// mergeEraRunSentinels: a role file that carries either sentence prescribes the run record.
var mergeEraRunSentinels = []string{MergeRunSentinel, mergeEraRunSentinelFlag}

// What a role file says about one line.
const (
	mergeEraHeld   = "held"
	mergeEraLegacy = "legacy"
	mergeEraNone   = "none" // no role file could be read
)

// mergeEraHas says whether a role file carries any of the sentinels.
func mergeEraHas(text []byte, sentinels ...string) bool {
	for _, s := range sentinels {
		if bytes.Contains(text, []byte(s)) {
			return true
		}
	}
	return false
}

// mergeEraOf is what a role file that was read says.
func mergeEraOf(text []byte, sentinels ...string) string {
	if mergeEraHas(text, sentinels...) {
		return mergeEraHeld
	}
	return mergeEraLegacy
}

// mergeEraRolePaths is where a role file lies in a repository: the installed place, then the distribution's.
func mergeEraRolePaths(role string) []string {
	return []string{".claude/team-roles/" + role, "core/team-roles/" + role}
}

// mergeEraRole is a review repository's role file as it was read.
type mergeEraRole struct {
	Found   bool
	Text    []byte
	At      string // what was read, as a refusal names it; "" when nothing was
	Tracked bool   // Text is the file at the commit that was asked for
}

// The answers of mergeEraSerial.
const (
	mergeEraByBase = "base" // the review repository's own role file carries the sentinel
	mergeEraByRole = "role" // the installed role file carries it
	mergeEraAbsent = "absent"
)

// mergeEraSerial is the one era decision of a serial review. With baseDecides the role file at the base alone
// answers. Otherwise the installed role file can hold the review and never let it off: base, role, absent (the
// review's repository has no role file) or legacy.
func mergeEraSerial(installed []byte, at mergeEraRole, baseDecides bool, sentinels ...string) string {
	switch {
	case !baseDecides && mergeEraHas(installed, sentinels...):
		return mergeEraByRole
	case !baseDecides && at.At == "":
		return mergeEraAbsent
	case mergeEraHas(at.Text, sentinels...):
		return mergeEraByBase
	}
	return mergeEraLegacy
}
