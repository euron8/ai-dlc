package seal

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
)

// The name the verb is registered under.
const (
	CheckVerb = "seal check"
	MarkVerb  = "round mark" // round registers it
	// MergeAdversarialVerb is registered by round too.
	MergeAdversarialVerb = "round merge adversarial"
)

// What a mark is told to run, as a role file spells it after the cutover. The verbs of the unit that
// builds the mark must equal these: the admission of a bare marker reads a role file for them.
const (
	MarkInstruction       = MarkVerb + " "
	MarkRepairInstruction = MarkVerb + " --repair "
)

// The causes an answer of "could not" carries, in Fault.Cause and in a verb's Values["cause"].
const (
	CauseUsage       = "usage"       // what was asked for cannot be answered as asked
	CauseEnvironment = "environment" // git cannot place the file, or a directory cannot be read
	CauseLedger      = "ledger"      // the write ledger cannot be read, or holds a line that is no row
)

// What a comparison says about one file. A file with no row is StatusNone and never StatusMatch.
const (
	StatusUnsealed = "unsealed" // outside the sealed set: not compared
	StatusNone     = "none"     // under seal, and no row records it; the verb refuses a review shard with none
	StatusMatch    = "match"    // its bytes are those of its newest row
	StatusMismatch = "mismatch" // its bytes are not; for a review shard, also one the session wrote last
)

// What a program's own row says about one file.
const (
	AttestAttested = "attested" // the program's newest row for the path records these bytes
	AttestDiffers  = "differs"  // it records other bytes
	AttestNone     = "none"     // no such row, or the file is not under the state directory
)

// What a review shard's comparison says.
const (
	ReviewSound   = "sound"
	ReviewRefused = "refused" // the remedy is a new dispatch of the reviewer
	ReviewNoRow   = "none"    // legacy only: no row, accepted without a comparison
)

// What a record call did.
const (
	RecordAppended    = "appended"
	RecordMoved       = "moved"        // the bytes on disk are not the hash that was given: no row
	RecordNotRecorded = "not-recorded" // nothing here can hold a row for that file: no row
)

// The two actors a tool row carries; a program's row carries ProgramActor + its name.
const (
	ActorAgent   = "agent"
	ActorSession = "session"
	ProgramActor = "program:"
)

// ProgramWait is the name the mark records its rows under. It is data on disk and stays when the script goes.
const ProgramWait = "wait-for-deliverable"

const (
	planningName = "planning-artifacts"
	seatMarker   = "seat-complete: "
	repairMarker = "repair-complete: serial "
)

// The sealed set, on a path from the state directory. In each pattern a run of any characters crosses a
// slash, as the shell's case patterns did, so a file in any directory under shards/ is sealed.
var sealedSet = []*regexp.Regexp{
	regexp.MustCompile(`(?s)^` + planningName + `/s[0-9].*/shards/.*/.*\.md$`),
	regexp.MustCompile(`(?s)^` + planningName + `/s[0-9].*/.*-repair.*\.md$`),
	regexp.MustCompile(`(?s)^gate-adjudication/.*\.part-.*\.jsonl$`),
	regexp.MustCompile(`(?s)^specs/s[0-9].*/.*/SPEC\.md$`),
	regexp.MustCompile(`(?s)^specs/s[0-9].*/.*/\.memlog\.md$`),
}

const reviewTree = "docs" + "/reviews/s[0-9].*/shards/"

// The review shards, on a path from the root of the worktree that holds them.
var (
	sealedReview = []*regexp.Regexp{
		regexp.MustCompile(`(?s)^` + reviewTree + `.*-code-review-.*/.*\.md$`),
		regexp.MustCompile(`(?s)^` + reviewTree + `.*-qa-validation-.*/.*\.md$`),
	}
	reviewLooks = regexp.MustCompile(`(?s)(^|/)` + reviewTree + `.*/.*\.md$`)
)

// Sealed says whether a path from the state directory (without the directory's own name) is under seal.
func Sealed(rel string) bool { return matchAny(sealedSet, rel) }

// SealedReview says whether a path from a worktree's root is a review shard.
func SealedReview(rel string) bool { return matchAny(sealedReview, rel) }

// looksReview says whether a PHYSICAL path could name a review shard: it decides whether git is asked to
// place a file. Given the physical path it lets through every file SealedReview could accept, because a
// worktree's root is physical too; a path as spelled (relative, or through a link) must not be given.
func looksReview(physical string) bool { return reviewLooks.MatchString(physical) }

func matchAny(set []*regexp.Regexp, s string) bool {
	for _, re := range set {
		if re.MatchString(s) {
			return true
		}
	}
	return false
}

// AgentIDPattern is a dispatched agent's id as the harness spells it in a hook payload.
const AgentIDPattern = `^a[0-9a-f]{16}$`

var agentID = regexp.MustCompile(AgentIDPattern)

// AgentID says whether a value has the shape of an agent's id. A value of any other shape is never compared.
func AgentID(id string) bool { return agentID.MatchString(id) }

var (
	programName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	hexDigits   = regexp.MustCompile(`^[0-9a-f]+$`)
)

// Sha is the sha256 of bytes, in lower-case hex.
func Sha(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// fileLines is a file's lines without their line ends; a last line with no line end is a line.
func fileLines(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

func blank(line string) bool { return strings.Trim(line, " \t") == "" }

// LastLine is a file's last line that is not blank; "" when it has none.
func LastLine(data []byte) string {
	last := ""
	for _, l := range fileLines(data) {
		if !blank(l) {
			last = l
		}
	}
	return last
}

// Body is the text a completion marker binds: every line above the file's last non-blank line, and with
// keepLast that line too, each written back with one line end.
func Body(data []byte, keepLast bool) []byte {
	ls := fileLines(data)
	end := 0 // how many lines are kept
	for i, l := range ls {
		if !blank(l) {
			end = i // the lines above line i+1
			if keepLast {
				end = i + 1
			}
		}
	}
	var b strings.Builder
	for _, l := range ls[:end] {
		b.WriteString(l)
		b.WriteByte('\n')
	}
	return []byte(b.String())
}

// BodyHash is the sha256 of Body.
func BodyHash(data []byte, keepLast bool) string { return Sha(Body(data, keepLast)) }

// reviewBodyHash is the body hash a review shard's row carries: the body without a closing seat marker, so
// a seat that edits a shard it already marked keeps a body a legacy reader can match.
func reviewBodyHash(data []byte) string {
	return BodyHash(data, !strings.HasPrefix(LastLine(data), seatMarker))
}
