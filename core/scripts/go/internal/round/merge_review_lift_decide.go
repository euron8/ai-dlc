package round

import (
	"fmt"
	"slices"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
)

// The rules the review merge reads from the project's own gate step and role files. A rule that is missing, or
// there twice, is a refusal: it is never read as "no rule".

// Where the gate step file and the role files are in the distribution.
const (
	mergeReviewGateFile = "core/skills/ai-dlc/steps/gate-validation.md"
	mergeReviewRoleDir  = "core/team-roles/"
)

// The words by which a role file prescribes a line. A role file without them predates the line.
const (
	mergeReviewCanonSentinel   = "column-0 `Canonical run:`"
	mergeReviewAdvisorSentinel = "column-0 `advisor:`"
	mergeReviewRshaSentinel    = "column-0 `reviewed-sha: <full go-signal sha>`"
)

// mergeReviewGate is what the merge knows about one gate.
type mergeReviewGate struct {
	Name     string   // code-review or qa
	RoleName string   // the role file's base name
	Suffix   string   // what stands after the story index in the shard directory's and the review file's name
	Title    string   // the merged file's title
	Ranked   []string // the verdicts, best first
	word     string
}

// mergeReviewGateOf is the gate of a name; ok is false for any other name.
func mergeReviewGateOf(name string) (g mergeReviewGate, ok bool) {
	switch name {
	case "code-review":
		return mergeReviewGate{Name: name, RoleName: "code-reviewer.md", Suffix: "code-review", Title: "Code Review",
			Ranked: []string{"APPROVED", "NEEDS_REWORK", "BLOCKED"}, word: "three"}, true
	case "qa":
		return mergeReviewGate{Name: name, RoleName: "qa.md", Suffix: "qa-validation", Title: "QA Validation",
			Ranked: []string{"PASS", "NEEDS_REWORK"}, word: "two"}, true
	}
	return g, false
}

// Rank is a verdict's place in the worst-of order, from 1 for the best; 0 for a value the gate does not have.
func (g mergeReviewGate) Rank(verdict string) int { return slices.Index(g.Ranked, verdict) + 1 }

// RankedText is the verdicts, best first, with a blank between two.
func (g mergeReviewGate) RankedText() string { return strings.Join(g.Ranked, " ") }

// mergeReviewLifts is every rule read for one gate.
type mergeReviewLifts struct {
	Gate     mergeReviewGate
	GatePath string // the gate step file read
	RolePath string // the role file read
	Role     []byte // its bytes
	Pattern  mergeReviewPattern

	// The rest is empty after mergeReviewLoadVerdict alone.
	Severity                        bool // the role file declares the severity containers
	Critical, Important, Suggestion string
	Classes                         []string // the finding classes, sorted; none when the role file declares none
	Legacy                          string   // the line to print for a role file with no containers; "" for none
}

var (
	mergeReviewPatternLine = regexp.MustCompile(`^.*grep -inE '(.*)' <review-file>`)
	mergeReviewVerdictLine = regexp.MustCompile(`^[A-Z_]+( \| [A-Z_]+)+$`)
	mergeReviewClassLine   = regexp.MustCompile(`^Class: [A-Z_]+( \| [A-Z_]+)+$`)
	mergeReviewSetBar      = regexp.MustCompile(`[ \t]*\|[ \t]*`)
	mergeReviewNoLetter    = regexp.MustCompile(`[^A-Za-z].*$`)
)

// mergeReviewSet is the members of a `A | B | C` list, sorted, once each.
func mergeReviewSet(list string) []string {
	out := mergeReviewSetBar.Split(list, -1)
	slices.Sort(out)
	return slices.Compact(out)
}

// mergeReviewPatternLift reads Check 1's pattern from the gate step file: exactly one line names it.
func mergeReviewPatternLift(gateFile []byte, path, owner string) (mergeReviewPattern, *mergeReviewRefusal) {
	var found []string
	n := 0
	for _, l := range mergeAdvLines(gateFile) {
		if m := mergeReviewPatternLine.FindStringSubmatch(l); m != nil {
			found = append(found, m[1])
			if m[1] != "" {
				n++
			}
		}
	}
	text := strings.TrimRight(strings.Join(found, "\n"), "\n")
	if n != 1 || strings.Contains(text, "\n") {
		if n == 1 {
			n = len(found)
		}
		return mergeReviewPattern{}, mergeReviewCannot(owner, fmt.Sprintf("found %d `grep -inE '<pattern>' <review-file>` directives in %s (want exactly 1); Check 1's pattern is derived, never retyped", n, path))
	}
	p, ok := mergeReviewPatternOf(text)
	if !ok {
		return p, mergeReviewCannot(owner, fmt.Sprintf("the `grep -inE '<pattern>' <review-file>` directive in %s holds no pattern that can be read: '%s'", path, text))
	}
	return p, nil
}

// mergeReviewVerdictLift is the verdict set of a role file's `## Verdict` template: the first `A | B` line
// under it.
func mergeReviewVerdictLift(role []byte) []string {
	on := false
	for _, l := range mergeReviewLines(role) {
		if l == "## Verdict" {
			on = true
		} else if on && mergeReviewVerdictLine.MatchString(l) {
			return mergeReviewSet(l)
		}
	}
	return nil
}

// mergeReviewVerdictCheck refuses a role file whose verdict set is not the one the gate ranks.
func mergeReviewVerdictCheck(g mergeReviewGate, role []byte, owner string) *mergeReviewRefusal {
	want := slices.Clone(g.Ranked)
	slices.Sort(want)
	have := mergeReviewVerdictLift(role)
	if slices.Equal(have, want) {
		return nil
	}
	return mergeReviewCannot(owner, fmt.Sprintf("%s's ## Verdict template declares '%s', not exactly %s; the worst-of ranking orders only those %s",
		g.RoleName, strings.Join(have, " "), g.RankedText(), g.word))
}

// mergeReviewClassLift is the finding classes a role file's template declares: the first `Class: A | B` line.
func mergeReviewClassLift(role []byte) []string {
	for _, l := range mergeReviewLines(role) {
		if mergeReviewClassLine.MatchString(l) {
			return mergeReviewSet(l[len("Class: "):])
		}
	}
	return nil
}

// mergeReviewContainerLift is the first word of each `### ` heading of a role file's `## Findings` template,
// the one after its first `## Verdict`, in order. A heading that opens with no letter gives "".
func mergeReviewContainerLift(role []byte) []string {
	var out []string
	verdict, on := false, false
	for _, l := range mergeReviewLines(role) {
		switch {
		case l == "## Verdict":
			verdict = true
		case verdict && mergeReviewFindingsRE.MatchString(l):
			on = true
		case on && strings.HasPrefix(l, "## "):
			return out
		case on && strings.HasPrefix(l, "### "):
			out = append(out, mergeReviewNoLetter.ReplaceAllString(strings.TrimLeft(l[len("###"):], " \t"), ""))
		}
	}
	return out
}

// mergeReviewNamed is the names that are not empty.
func mergeReviewNamed(names []string) []string {
	var out []string
	for _, n := range names {
		if n != "" {
			out = append(out, n)
		}
	}
	return out
}

// mergeReviewContainers sets the severity containers and the classes of l from its role file: three
// containers, or no such heading at all under the qa gate, where a verdict is then backed by any finding.
// Headings that open with no letter name no container and are a refusal.
func mergeReviewContainers(l *mergeReviewLifts, owner string) *mergeReviewRefusal {
	l.Classes = mergeReviewClassLift(l.Role)
	lifted := mergeReviewContainerLift(l.Role)
	names := mergeReviewNamed(lifted)
	if len(names) != 3 && len(names) != len(lifted) {
		return mergeReviewCannot(owner, fmt.Sprintf("cannot read the containers of %s's ## Findings template: %d of its %d '### ' heading(s) in %s open with no letter; write each one as '### <name>'",
			l.Gate.RoleName, len(lifted)-len(names), len(lifted), l.RolePath))
	}
	if l.Gate.Name == "qa" && len(lifted) == 0 {
		l.Legacy = "LEGACY: " + l.RolePath + " declares no severity containers; QA verdict backing is count-only"
		return nil
	}
	if len(names) != 3 {
		return mergeReviewCannot(owner, fmt.Sprintf("%s's ## Findings template declares %d severity container(s) ('%s'), not exactly three; the verdict-backing rule reads the first two as the Critical and Important classes",
			l.Gate.RoleName, len(names), strings.Join(lifted, " ")))
	}
	l.Severity, l.Critical, l.Important, l.Suggestion = true, names[0], names[1], names[2]
	return nil
}

// mergeReviewNoGate is the refusal for a gate name there is no gate of.
func mergeReviewNoGate(gate, owner string) *mergeReviewRefusal {
	return mergeReviewCannot(owner, "--gate '"+gate+"' is not code-review or qa")
}

// mergeReviewNotInstalled is the refusal for a file of ours that stands in neither place under the root.
func mergeReviewNotInstalled(distPath, root, owner string) *mergeReviewRefusal {
	return mergeReviewCannot(owner, distPath[strings.LastIndexByte(distPath, '/')+1:]+" is not readable in either layout under "+root)
}
