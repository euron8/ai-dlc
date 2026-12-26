package round

import "strings"

// mergeReviewFrozen is the tree a shard set reviewed: the manifest's worktree, base and sha.
type mergeReviewFrozen struct{ Worktree, Base, Sha string }

// Where the program that writes completion markers is in the distribution: the shell one, and the Go tree.
const (
	mergeReviewWaitFile = "core/scripts/wait-for-deliverable" + ".sh"
	mergeReviewGoTree   = "core/scripts/go"
)

// mergeReviewKeyWriter is the line the shell writer carries once it writes `key=` into a marker.
const mergeReviewKeyWriter = "# MARK-KEY-" + "WRITER v1"

// What the program at the frozen sha knows of a marker's key.
const (
	mergeReviewEnginePresent    = "present"    // it writes `key=`
	mergeReviewEngineAbsent     = "absent"     // it does not
	mergeReviewEngineUnreadable = "unreadable" // it cannot be read there
)

// mergeReviewEngine is the marker writer at the frozen sha. At is the path found there, "" when unreadable. State
// can also be mergeReviewEraIrregular, which the caller refuses with Refusal.
type mergeReviewEngine struct {
	State, At string
	Why       string // for the irregular state, what stands there
	Err       error  // git did not answer, so nothing is known
}

// mergeReviewEngineOf judges the shell writer's text.
func mergeReviewEngineOf(text []byte) string {
	if strings.Contains(string(text), mergeReviewKeyWriter) {
		return mergeReviewEnginePresent
	}
	return mergeReviewEngineAbsent
}

// mergeReviewSeverityEra is whether a qa shard set is held to the severity containers: State is
// mergeReviewSeverityHeld, mergeReviewEraLegacy (count-only), mergeReviewEraUnreadable, which holds it too, or
// mergeReviewEraIrregular, which the caller refuses with Refusal.
type mergeReviewSeverityEra struct {
	State, Path string
	Why         string // for the irregular state, what stands there
	Err         error  // git did not answer, so nothing is known
}

// mergeReviewSeverityHeld: the qa role file at the frozen sha declares containers.
const mergeReviewSeverityHeld = "severity"

// mergeReviewSeverityOf judges the qa role file's text. Headings that name no container are unreadable, never
// legacy.
func mergeReviewSeverityOf(role []byte) string {
	lifted := mergeReviewContainerLift(role)
	switch {
	case len(lifted) == 0:
		return mergeReviewEraLegacy
	case len(mergeReviewNamed(lifted)) == 0:
		return mergeReviewEraUnreadable
	}
	return mergeReviewSeverityHeld
}

// mergeReviewSeverityLegacy is the line printed for a shard held to the count-only rule.
func mergeReviewSeverityLegacy(shard string, at mergeReviewFrozen, era mergeReviewSeverityEra) string {
	return "LEGACY: " + shard + " held to the count-only QA rule only because the frozen sha " + at.Sha + "'s " + era.Path + " declares no severity containers"
}

// mergeReviewPrescribes says whether a role file prescribes the line a sentinel names.
func mergeReviewPrescribes(role []byte, sentinel string) bool {
	return strings.Contains(string(role), sentinel)
}

// mergeReviewAdvisorUnread is the era of a role file no copy of which could be read.
func mergeReviewAdvisorUnread(at mergeReviewFrozen, role string) mergeReviewAdvisorEra {
	return mergeReviewAdvisorEra{State: mergeReviewEraUnreadable,
		Why: "; " + role + " cannot be read at the frozen sha " + at.Sha + " in " + at.Worktree + " (tracked, or on disk, in either layout), so the shard cannot be shown to predate the line"}
}

// mergeReviewAdvisorTracked is the era by the role file tracked at the frozen sha under path.
func mergeReviewAdvisorTracked(at mergeReviewFrozen, path string, text []byte) mergeReviewAdvisorEra {
	e := mergeReviewAdvisorEra{State: mergeReviewEraLegacy, Path: path + " at " + at.Sha}
	if mergeReviewPrescribes(text, mergeReviewAdvisorSentinel) {
		e.State, e.Why = mergeReviewEraPresent, "; "+e.Path+" prescribes it"
	}
	return e
}

// mergeReviewAdvisorOnDisk is the era by the worktree's own copy, for a role file the frozen sha does not
// track.
func mergeReviewAdvisorOnDisk(at mergeReviewFrozen, role, path string, text []byte) mergeReviewAdvisorEra {
	e := mergeReviewAdvisorEra{State: mergeReviewEraLegacy, Path: path + " (on disk, untracked at " + at.Sha + ")"}
	if mergeReviewPrescribes(text, mergeReviewAdvisorSentinel) {
		e.State = mergeReviewEraDisk
		e.Why = "; " + role + " is untracked at " + at.Sha + ", read on disk at " + path + ", which prescribes it. The on-disk copy may postdate the shards: commit .claude/team-roles/ so the frozen sha decides, or write the line"
	}
	return e
}

// mergeReviewAdvisorInstalled is the era for a serial review file: the installed role file decides.
func mergeReviewAdvisorInstalled(l mergeReviewLifts) mergeReviewAdvisorEra {
	e := mergeReviewAdvisorEra{State: mergeReviewEraLegacy, Path: l.RolePath, Why: "; " + l.RolePath + " prescribes it"}
	if mergeReviewPrescribes(l.Role, mergeReviewAdvisorSentinel) {
		e.State = mergeReviewEraPresent
	}
	return e
}

// What a commit holds at a path.
const (
	mergeReviewKindNone    = ""                 // nothing
	mergeReviewKindFile    = "a regular file"   //
	mergeReviewKindDir     = "a directory"      //
	mergeReviewKindLink    = "a symbolic link"  //
	mergeReviewKindModule  = "a submodule"      //
	mergeReviewKindUnknown = "an unknown entry" // git could not say, or named another kind
)

// mergeReviewObject is what the frozen sha holds for one file of ours. Read says Text is the file's.
type mergeReviewObject struct {
	Path, Kind string
	Text       []byte
	Read       bool
	Err        error // git did not answer
}

// Irregular says whether the path is there and is known not to be a regular file.
func (o mergeReviewObject) Irregular() bool {
	return o.Kind == mergeReviewKindDir || o.Kind == mergeReviewKindLink || o.Kind == mergeReviewKindModule
}

// mergeReviewKindOf reads the mode that opens git's line for one tree entry; no line is no entry.
func mergeReviewKindOf(line string) string {
	mode, _, _ := strings.Cut(line, " ")
	switch mode {
	case "":
		return mergeReviewKindNone
	case "100644", "100755", "100664":
		return mergeReviewKindFile
	case "040000":
		return mergeReviewKindDir
	case "120000":
		return mergeReviewKindLink
	case "160000":
		return mergeReviewKindModule
	}
	return mergeReviewKindUnknown
}

// mergeReviewIrregularWhy says what stands in the place of a file at the frozen sha.
func mergeReviewIrregularWhy(at mergeReviewFrozen, o mergeReviewObject) string {
	return "; " + o.Path + " at " + at.Sha + " is " + o.Kind + ", not a regular file, so what it prescribes cannot be read"
}

// mergeReviewIrregularRefusal is the refusal an irregular state asks of its caller.
func mergeReviewIrregularRefusal(owner, why string) *mergeReviewRefusal {
	return mergeReviewRefuse(owner, strings.TrimPrefix(why, "; ")+"; commit it as a regular file and partition again")
}

// Refusal is the refusal of an irregular state, and of a git that did not answer; nil for every other state.
func (e mergeReviewEngine) Refusal(owner string) *mergeReviewRefusal {
	if e.Err != nil {
		return mergeReviewCannot("lead", "what the frozen sha holds cannot be read: "+e.Err.Error())
	}
	if e.State != mergeReviewEraIrregular {
		return nil
	}
	return mergeReviewIrregularRefusal(owner, e.Why)
}

// Refusal is the refusal of an irregular state, and of a git that did not answer; nil for every other state.
func (e mergeReviewSeverityEra) Refusal(owner string) *mergeReviewRefusal {
	if e.Err != nil {
		return mergeReviewCannot("lead", "what the frozen sha holds cannot be read: "+e.Err.Error())
	}
	if e.State != mergeReviewEraIrregular {
		return nil
	}
	return mergeReviewIrregularRefusal(owner, e.Why)
}

// Refusal is the refusal of an irregular state, and of a role file that could not be asked for; nil for every other
// state.
func (e mergeReviewAdvisorEra) Refusal(owner string) *mergeReviewRefusal {
	if e.Err != nil {
		return mergeReviewCannot("lead", "the role file the shards were briefed with cannot be read: "+e.Err.Error())
	}
	if e.State != mergeReviewEraIrregular {
		return nil
	}
	return mergeReviewIrregularRefusal(owner, e.Why)
}

// mergeReviewAdvisorNoFile is the irregular state of the worktree's own copy.
func mergeReviewAdvisorNoFile(at mergeReviewFrozen, path string) mergeReviewAdvisorEra {
	return mergeReviewAdvisorEra{State: mergeReviewEraIrregular, Path: path,
		Why: "; " + path + " (on disk, untracked at " + at.Sha + ") is not a regular file, so what it prescribes cannot be read"}
}
