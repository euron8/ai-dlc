package round

import (
	"strconv"
	"strings"
	"time"

	regexp "ai-dlc/internal/base/lazyre"
)

// The two sentences of the installed rulebook that open an era. A series is held to a rule only when its first
// pass was opened after the rule's sentence was committed.
const (
	ConvEraToken       = "A p3 that does not stamp" // the pass cap and the derived set
	ConvNarrowEraToken = "narrows by part content"  // the narrowing of document and subject passes
)

// ConvEraState is what an era says about one series.
type ConvEraState string

const (
	ConvEraBound      ConvEraState = "bound"      // opened under the rule
	ConvEraLegacy     ConvEraState = "legacy"     // opened before it, or the rule's commit cannot be dated
	ConvEraNoToken    ConvEraState = "notoken"    // no installed rulebook above the series carries the rule
	ConvEraUndeclared ConvEraState = "undeclared" // no sentence was asked about
)

// ConvEra is an era resolved for one series.
type ConvEra struct {
	State ConvEraState
	Stamp string // when the sentence was committed, UTC; "" when no commit was read
	Root  string // the project whose rulebook was read; "" when none was found
}

// convEraRulebook is the installed rulebook file an era's sentence stands in, below a project root.
var convEraRulebook = strings.Join([]string{".claude", "skills", "ai-dlc", "steps", "_gate-procedures.md"}, "/")

var convSeconds = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}$`)

// ConvEraCompare says whether a series whose first pass was invoked at firstAt opened at or after stamp. A
// time that is not ISO 8601 to the second did not.
func ConvEraCompare(firstAt, stamp string) bool {
	if len(firstAt) > 19 {
		firstAt = firstAt[:19]
	}
	return convSeconds.MatchString(firstAt) && firstAt+"Z" >= stamp
}

// convEraGit is what git said about the project holding the rulebook.
type convEraGit struct {
	WorkTree bool   // git ran and the project is inside a work tree
	Full     bool   // the history is known to be whole
	Commits  string // the committer second of each commit that added the sentence, newest first, one a line
}

// convEraDecide judges a series whose rulebook carries the sentence. With no work tree the installed sentence
// is the only evidence and binds every series; a history that is cut short, or holds no such commit, binds none.
func convEraDecide(root, firstAt string, g convEraGit) ConvEra {
	if !g.WorkTree {
		return ConvEra{State: ConvEraBound, Root: root}
	}
	lines := strings.Split(strings.TrimRight(g.Commits, "\n"), "\n")
	sec, err := strconv.ParseInt(lines[len(lines)-1], 10, 64)
	if !g.Full || err != nil {
		return ConvEra{State: ConvEraLegacy, Root: root}
	}
	e := ConvEra{State: ConvEraLegacy, Root: root, Stamp: time.Unix(sec, 0).UTC().Format("2006-01-02T15:04:05Z")}
	if ConvEraCompare(firstAt, e.Stamp) {
		e.State = ConvEraBound
	}
	return e
}
