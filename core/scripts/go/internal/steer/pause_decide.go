package steer

import (
	"encoding/json"
	"regexp"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// The words other units' verbs are known by in a transcript. The owning units' verbs must equal them.
const (
	VerbAudit              = "steering audit"
	VerbCite               = "steering cite"
	VerbTimed              = "steering timed"
	VerbSessionClearPause  = "session clear-pause"
	VerbRoundConverge      = "round converge"
	VerbRoundConvergeState = "round converge-state"
	VerbRoundConvergeKinds = "round converge-kinds"
)

// Old spellings a transcript written before the cutover carries. A name with the shell suffix is built from
// its parts.
const (
	shellSuffix     = "." + "sh"
	oldClearScript  = "handoff-run" + shellSuffix
	oldClearWord    = "clear-pause"
	oldConvergeName = "validate-adversarial-convergence" + shellSuffix
	oldSteeringName = "validate-steering-budget" + shellSuffix
	oldScriptsDir   = "scripts" + "/" + "ai-dlc" + "/"
	pauseFlagName   = "pipeline-paused" + "." + "flag"
	entryProgram    = "ai-dlc"
	entryTail       = "go" + "/" + entryProgram
	stateDir        = record.OutputName + "/"
	updateSpace     = "ai-dlc-update"
	resolutionGlob  = "planning-artifacts/*-resolution-p*.md"
	snapshotName    = "pipeline-snapshot.md"
	snapshotHistory = "pipeline-snapshot-history.md"
)

// words is a verb's words as a pattern: one or more blanks between them.
func words(verb string) string {
	return strings.Join(base.FieldsAwk(regexp.QuoteMeta(verb)), `[ \t]+`)
}

// The bare push the pipeline orders in the foreground: `git push ...`, optionally behind one `cd <path> &&`
// and assignments, with nothing chained or piped after it.
var (
	pushFirstRe   = regexp.MustCompile(`^[ \t]*(cd[ \t]+[^;&|\n]+(&&[ \t]*|[;\n][ \t\n]*))?([A-Za-z_][A-Za-z0-9_]*=[^ \t;&|\n]*[ \t]+)*git[ \t]+push([ \t]|$)`)
	pushCdRe      = regexp.MustCompile(`^[ \t]*cd[ \t]+[^;&|\n]+&&`)
	pushChainedRe = regexp.MustCompile(`[;\n|]|&&|(^|[^>&])&($|[^&>])`)
)

// BarePush says whether a shell command is the bare push, which the budget does not charge.
func BarePush(command string) bool {
	return pushFirstRe.MatchString(command) && !pushChainedRe.MatchString(pushCdRe.ReplaceAllString(command, ""))
}

// PauseWriteAllow are the paths a lead may write while the pipeline is paused, as shell case patterns: `|`
// separates alternatives, `*` matches any run of characters, a slash included, and the match is over the
// whole path.
var PauseWriteAllow = []string{
	"*/" + stateDir + updateSpace + "/*|" + stateDir + updateSpace + "/*",
	"*/" + stateDir + resolutionGlob + "|" + stateDir + resolutionGlob,
	"*/" + stateDir + snapshotName + "|" + stateDir + snapshotName,
	"*/" + stateDir + snapshotHistory + "|" + stateDir + snapshotHistory,
}

var pauseWriteAllowRe = func() []*regexp.Regexp {
	var out []*regexp.Regexp
	for _, arm := range PauseWriteAllow {
		for _, alt := range strings.Split(arm, "|") {
			parts := strings.Split(alt, "*")
			for i := range parts {
				parts[i] = regexp.QuoteMeta(parts[i])
			}
			out = append(out, regexp.MustCompile(`(?s)^`+strings.Join(parts, `.*`)+`$`))
		}
	}
	return out
}()

var stateDirRe = regexp.MustCompile(`(^|/)` + regexp.QuoteMeta(stateDir))

// PauseWriteAllowed says whether a path is one of the writes allowed while paused.
func PauseWriteAllowed(path string) bool {
	for _, re := range pauseWriteAllowRe {
		if re.MatchString(path) {
			return true
		}
	}
	return false
}

// pipelineArtifact: the path is under the state directory and is not one of the allowed writes.
func pipelineArtifact(path string) bool {
	return stateDirRe.MatchString(path) && !PauseWriteAllowed(path)
}

// advancing: the call moves the pipeline on: a dispatch, a skill, a task, or a write of a pipeline artifact.
func (b block) advancing() bool {
	switch b.name {
	case "Agent", "Task", "Skill", "TaskCreate":
		return true
	case "Write", "Edit", "MultiEdit", "NotebookEdit":
		return pipelineArtifact(b.inputString("file_path"))
	}
	return false
}

// ExploreRolePattern is what an Explore prompt must not hold to be allowed while paused: a role file's path.
const ExploreRolePattern = `team-roles/[a-z][a-z-]*\.md`

var (
	exploreRoleRe = regexp.MustCompile(ExploreRolePattern)
	fenceLineRe   = regexp.MustCompile("^[ \t]*(```|~~~)")
	roleLineRe    = regexp.MustCompile(`^role: [a-z][a-z-]*[ \t\r]*$`)
)

// roleLine: the prompt carries the role line of a dispatch contract outside a code fence.
func roleLine(s string) bool {
	fence := false
	for _, ln := range strings.Split(s, "\n") {
		if fenceLineRe.MatchString(ln) {
			fence = !fence
			continue
		}
		if !fence && roleLineRe.MatchString(ln) {
			return true
		}
	}
	return false
}

// ExploreAllowed says whether a dispatch is the built-in Explore a lead may start while paused: the tool
// is Agent or Task, the subagent type is exactly Explore, the input has neither a name nor a team name key,
// and the prompt names no role file and carries no role line. in is the call's input object, key by key as
// written; nil for an input that is no object.
func ExploreAllowed(tool string, in map[string]json.RawMessage) bool {
	if tool != "Agent" && tool != "Task" {
		return false
	}
	if in == nil {
		return false
	}
	if t, ok := jsString(in["subagent_type"]); !ok || t != "Explore" {
		return false
	}
	if _, has := in["name"]; has {
		return false
	}
	if _, has := in["team_name"]; has {
		return false
	}
	p := jsText(in["prompt"], true)
	return !exploreRoleRe.MatchString(p) && !roleLine(p)
}

func (b block) exploreAllowed() bool { return ExploreAllowed(b.name, b.input) }

var (
	sleepRe    = pattern(`\bsleep\s+[0-9]`)
	fileTestRe = pattern(`(\[\s*-[sfe]\s|test\s+-[sfe]\s)`)
)

// waitBeat: a foreground shell call that sleeps and tests for a file under the state directory.
func (b block) waitBeat() bool {
	if b.name != "Bash" || jsTrue(b.input["run_in_background"]) {
		return false
	}
	c := b.inputString("command")
	return sleepRe.MatchString(c) && strings.Contains(c, stateDir) && fileTestRe.MatchString(c)
}

// PauseDenyText is what the pause check's refusal of an advancing call carries.
const PauseDenyText = "AI/DLC Rule 29: the pipeline is PAUSED"

var hookDenyRe = regexp.MustCompile(`^PreToolUse:\w+ hook error:`)

// pauseDenied: the result is the pause check's refusal.
func (b block) pauseDenied() bool {
	return b.isErr && strings.Contains(b.resultText(), PauseDenyText)
}

// hookDenied: the result is any hook's refusal before the call ran, so no part of the call ran.
func (b block) hookDenied() bool {
	if !b.isErr {
		return false
	}
	t := b.resultText()
	return strings.Contains(t, PauseDenyText) || hookDenyRe.MatchString(t)
}

var (
	clearHead = `^\s*(?:cd\s+(?:"[^"\n]*"|'[^'\n]*'|[^\s;|&<>]+)\s*&&\s*)?`
	clearTail = `(?:\s+2>&1)?\s*(?:$|&&[^;|\n]*$)`
	// The pause-flag clear as one command, in its old spelling and its new one: an optional `cd <dir> &&`,
	// the command, an optional `2>&1`, then the end, or `&&` and a rest that holds no `;`, `|` or newline.
	clearOldRe = pattern(clearHead + `bash\s+(?:[^\s;|&<>]*/)?` + regexp.QuoteMeta(oldScriptsDir+oldClearScript) + `\s+` + regexp.QuoteMeta(oldClearWord) + clearTail)
	clearNewRe = pattern(clearHead + `(?:bash\s+)?["']?(?:[^\s;|&<>"']*/)?` + regexp.QuoteMeta(entryTail) + `["']?\s+` + strings.ReplaceAll(words(VerbSessionClearPause), `[ \t]+`, `\s+`) + clearTail)
	clearRmRe  = regexp.MustCompile(`rm\b[^\n]*` + regexp.QuoteMeta(pauseFlagName))
)

// ClearsPauseAlone says whether a shell command is the pause-flag clear and nothing whose status could hide
// its own: the old script call or the new verb, at the command's start.
func ClearsPauseAlone(command string) bool {
	return clearOldRe.MatchString(command) || clearNewRe.MatchString(command)
}

// removesPauseFlag: the command removes the flag file by hand.
func removesPauseFlag(command string) bool { return clearRmRe.MatchString(command) }
