package checks

import (
	"strconv"
	"strings"

	"ai-dlc/internal/record"
)

// The decisions of `check spec-adoption`: from which sprint the specification rules are in force, and
// which new floor may be declared.

// The three verbs' names after the program.
const (
	AdoptVerdictVerb = "check spec-adoption verdict"
	AdoptDeclareVerb = "check spec-adoption declare"
	AdoptReportVerb  = "check spec-adoption report"
)

// The states a project's adoption is in, as Result.Values["state"] gives them.
const (
	AdoptInForce     = "in-force"
	AdoptPreAdoption = "pre-adoption"
	AdoptUndeclared  = "undeclared"
	AdoptMalformed   = "malformed"
)

// adoptProgram is how a message names the command to run.
const adoptProgram = "ai-dlc check spec-adoption"

// AdoptVerdict says whether the rules are in force for a sprint under a declaration that reads whole: in
// force from the floor on, pre-adoption below it.
func AdoptVerdict(f record.AdoptFile, sprint string) string {
	if record.AdoptFileCompare(sprint, f.Floor) < 0 {
		return AdoptPreAdoption
	}
	return AdoptInForce
}

// AdoptVerdictLine is the line a verdict prints.
func AdoptVerdictLine(f record.AdoptFile, sprint string) string {
	if AdoptVerdict(f, sprint) == AdoptPreAdoption {
		return "SKIPPED-PRE-ADOPTION s" + sprint + " < s" + f.Floor + " (spec layer not in force until s" + f.Floor + ", declared " + f.Sha + ")"
	}
	return "IN-FORCE s" + sprint + " >= s" + f.Floor + " (declared " + f.Sha + ")"
}

func adoptOr(s, none string) string {
	if s == "" {
		return none
	}
	return s
}

// AdoptProblemLine says why a declaration that is there does not read.
func AdoptProblemLine(p record.AdoptFileProblem) string {
	rel := record.AdoptFileShown()
	switch p.Kind {
	case "text":
		return rel + " is not UTF-8 text, or holds a NUL byte, so no field of it is read."
	case "header":
		return rel + " is present but carries no '" + record.AdoptFileHeader + "' header. An unversioned declaration cannot be read by a future release that changes the shape, so it is malformed rather than adopted."
	case "floor":
		return rel + " has no numeric 'adopted_from_sprint:' (found '" + adoptOr(p.Found, "<none>") + "'). Without a floor there is nothing to compare a sprint against, and treating that as adopted would run the spec checks against every legacy story."
	}
	return rel + " is missing 'declared_at_sha:' and/or 'rationale:' (sha='" + adoptOr(p.Sha, "<none>") + "' rationale='" + adoptOr(p.Why, "<none>") + "'). Both are required: the sha is what makes the declaration auditable and the rationale is what a later reader needs to know why this sprint."
}

// adoptPlus is a sprint number plus n, written without a leading zero.
func adoptPlus(s string, n int64) string {
	v, _ := strconv.ParseInt(s, 10, 64)
	return strconv.FormatInt(v+n, 10)
}

// AdoptRetroSprint is the sprint a retro's directory name gives: the digits after one leading `s`, however
// many. ok is false for a name that gives none.
func AdoptRetroSprint(dirName string) (sprint string, ok bool) {
	n := strings.TrimPrefix(dirName, "s")
	return n, scopeDigitsRe.MatchString(n)
}

// AdoptRetroShown is a retro's place as a message names it.
func AdoptRetroShown(sprint string) string {
	return "docs" + "/retro/s" + sprint + "/retro" + ".md"
}

// AdoptDeclareRefusal says why a floor may not be declared, "" when it may. current is the sprint the
// project is in, "" when the caller gave none. prev is the declaration in place, nil for none. retros are
// the sprints that have a retro on file, in the order their directories sort.
func AdoptDeclareRefusal(sprint, current string, prev *record.AdoptFile, retros []string) string {
	if current != "" && record.AdoptFileCompare(sprint, adoptPlus(current, 2)) > 0 {
		return "cannot declare adoption at s" + sprint + " from s" + current + ". A floor more than 2 sprints out is a deferral with no end, and the declaration would read as adoption while nothing is ever enforced. Declare s" + current + ", s" + adoptPlus(current, 1) + " or s" + adoptPlus(current, 2) + "."
	}
	if prev == nil {
		return ""
	}
	if record.AdoptFileCompare(sprint, prev.Floor) < 0 {
		return "the floor is s" + prev.Floor + " and only moves forward; s" + sprint + " is lower. Lowering it would retroactively pull legacy sprints into scope, which is the one thing the floor exists to prevent."
	}
	if sprint == prev.Floor {
		return ""
	}
	for _, n := range retros {
		if record.AdoptFileCompare(n, prev.Floor) >= 0 {
			return "the floor s" + prev.Floor + " has already been in force for a committed sprint (" + AdoptRetroShown(n) + " exists). Changing it now rewrites which sprints were held to the spec layer, after the fact. A project that needs the checks softened from here takes an overrides/ entry with a stated removal condition, not a redeclaration."
		}
	}
	return ""
}

// AdoptRationale is the rationale a declared floor carries.
func AdoptRationale(sprint string) string {
	return "spec layer applies from s" + sprint + " forward; sprints before it carry no capability IDs and are out of scope by declaration, not by silence."
}
