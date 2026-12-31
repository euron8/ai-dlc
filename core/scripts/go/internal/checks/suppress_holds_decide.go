package checks

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// Which rows of a check say whether it is failing. A gate judges one check for one story or for the whole
// sprint, so the newest row alone would let one story's PASS hide another's failure.

// The verbs the way out of a held story names. Package gate registers them and this package cannot import it; a
// test of gate holds the two equal.
const (
	SuppressTransitionVerb = "gate transition"
	SuppressArmsVerb       = "gate arms"
)

// suppressHoldsOf is a row that leaves its story held: a failure, waived or not, that names a story.
func suppressHoldsOf(g suppressGate) bool {
	return g.Story != "" && (g.Verdict == suppressFail || g.Verdict == suppressWaived)
}

// state is the newest row of a check in a catalog, of two at one time the later in the file, and the story rows
// that still hold it. A story's failure holds it until a newer PASS of the same story, a newer PASS of a row
// that names none, or any newer row of the check from a later sprint.
func (t suppressTimeline) state(catalog, check string) (last suppressGate, holds []suppressGate) {
	var rows []suppressGate
	for _, g := range t.Rows {
		if g.Check == check && g.Catalog == suppressCatalog(catalog) {
			rows = append(rows, g)
		}
	}
	slices.SortStableFunc(rows, func(a, b suppressGate) int { return strings.Compare(a.At, b.At) })
	for _, g := range rows {
		last = g
		holds = slices.DeleteFunc(holds, func(h suppressGate) bool {
			switch {
			case g.Sprint > h.Sprint:
				return true
			case g.Story == "":
				return g.Verdict == suppressPass
			case record.StoryKey(g.Story) != record.StoryKey(h.Story) || g.Sprint != h.Sprint:
				return false
			}
			return g.Verdict == suppressPass || suppressHoldsOf(g)
		})
		if suppressHoldsOf(g) {
			holds = append(holds, g)
		}
	}
	slices.SortFunc(holds, func(a, b suppressGate) int {
		return cmp.Or(cmp.Compare(a.Sprint, b.Sprint), strings.Compare(record.StoryKey(a.Story), record.StoryKey(b.Story)))
	})
	return last, holds
}

// judged is the rows of a check that are asked whether it is failing: the newest, and each row that holds a story.
func (t suppressTimeline) judged(catalog, check string) []suppressGate {
	last, holds := t.state(catalog, check)
	if suppressHoldsOf(last) {
		return holds // it is one of them
	}
	return append(holds, last)
}

// suppressStories is the stories these rows hold, each once, as a finding names them.
func suppressStories(rows []suppressGate) string {
	var out []string
	for _, g := range rows {
		if g.Story != "" {
			out = append(out, "story "+base.ShownName(g.Story)+" ("+g.Verdict+" at "+g.At+")")
		}
	}
	return strings.Join(out, ", ")
}

// SuppressBugInvestigationChecks is the core checks the bug investigation judges, so the ones its arms take as
// repaired. Package gate owns the table and this package cannot import it; a test of gate holds the two equal.
var SuppressBugInvestigationChecks = []string{"1", "2", "3", "5j", "6", "8", "9", "10", "11", "11a", "22r"}

// SuppressGateThreeChecks is the core checks an adjudicator judges at implementation gate 3, so the ones the
// transition takes as repaired. A test of gate holds it equal to that gate's table.
var SuppressGateThreeChecks = []string{"1", "2", "3", "5j", "6", "8", "9", "10", "11", "11a", "22r"}

// suppressExpired is one expired suppression with a failing row behind it: its check, those rows, and the place
// of its finding, -1 when it is set aside or passed over and has none.
type suppressExpired struct {
	finding int
	check   string
	core    bool
	red     []suppressGate
}

// wayOuts ends each finding of a held core check with how the failure of each story is recorded as repaired.
// It runs after every entry is judged: a command names each check its story holds.
func (j *suppressJudge) wayOuts() {
	for _, x := range j.expired {
		if x.finding >= 0 && x.core && suppressStories(x.red) != "" {
			j.rep.Findings[x.finding].Text += "." + suppressWayOut(x, j.expired)
		}
	}
}

func suppressStoryless(g suppressGate) bool { return g.Story == "" }

// suppressRepairFlags is --repaired for each check, once each, in order.
func suppressRepairFlags(checks []string) (out []string) {
	slices.Sort(checks)
	for _, c := range slices.Compact(checks) {
		out = append(out, "--repaired", base.ShellWord(c))
	}
	return out
}

// suppressWayOut is what one finding says of the way out, every expired finding of the run given. Each command
// ends at " ; " and runs as typed once its slots are filled. A failing row that names no story, under any
// expired check, refuses every story's transition, so none is printed; nor is one for a story that holds an
// expired check --repaired does not take.
func suppressWayOut(x suppressExpired, all []suppressExpired) string {
	var b strings.Builder
	storyless := ""
	if slices.ContainsFunc(x.red, suppressStoryless) {
		storyless = " The newest failing row names no story, so no story's gate 3 takes the repair. "
	}
	var core, unjudged []string
	for _, y := range all {
		if y.core && slices.Contains(SuppressBugInvestigationChecks, y.check) {
			core = append(core, y.check)
		} else {
			unjudged = append(unjudged, base.ShownName(y.check))
		}
		if storyless == "" && slices.ContainsFunc(y.red, suppressStoryless) {
			storyless = " The newest failing row of check " + base.ShownName(y.check) + " names no story, so no story's gate 3 takes a repair while that stands. "
		}
	}
	sprint, printed := 0, false
	for _, g := range x.red {
		if g.Story == "" {
			continue
		}
		sprint = g.Sprint
		if storyless != "" {
			continue
		}
		var held []string
		other := ""
		for _, y := range all {
			switch {
			case !slices.ContainsFunc(y.red, func(h suppressGate) bool {
				return record.StoryKey(h.Story) == record.StoryKey(g.Story) && h.Sprint == g.Sprint
			}):
			case y.core && slices.Contains(SuppressGateThreeChecks, y.check):
				held = append(held, y.check)
			default:
				other = y.check
			}
		}
		if other != "" {
			b.WriteString(" Story " + base.ShownName(g.Story) + " is held under check " + base.ShownName(other) + " too, which --repaired does not take, so its gate 3 takes no repair. ")
			continue
		}
		words := append([]string{base.ShellWord(g.Story), "3"}, suppressRepairFlags(held)...)
		words = append(words, "-C", "<worktree>", "--base", "<sha>", "--sprint", strconv.Itoa(g.Sprint), "--story-file", "<path>", "--transcript-dir", "<dir>", "[--pass <next gate-3 pass>]")
		b.WriteString(" Story " + base.ShownName(g.Story) + ", while the story branches are not merged: repair every check the command names in the story's worktree, commit, pin gate 2 again, then run " +
			base.Command(SuppressTransitionVerb, words...) + " ; ")
		printed = true
	}
	if printed {
		b.WriteString("Give --pass when a gate 3 of that story has run: one more than its highest; else leave the brackets out. ")
	}
	b.WriteString(storyless)
	b.WriteString("After the story branches are merged: a fresh SUPPRESSED entry on fresh operator authorization")
	if unjudged != nil {
		slices.Sort(unjudged)
		b.WriteString(". The bug investigation does not judge check " + strings.Join(slices.Compact(unjudged), ", ") +
			": each needs a fresh entry before the merged tree can record a repair. ")
		return b.String()
	}
	words := []string{"--gate", "bug-investigation", "--sprint", strconv.Itoa(sprint), "--step", "bug-investigation" + ".md"}
	words = append(words, suppressRepairFlags(core)...)
	words = append(words, "--transcript", "<transcript>", "--transcript-dir", "<dir>")
	b.WriteString(", or on the merged tree " +
		base.Command(SuppressArmsVerb, words...) + " ; ")
	return b.String()
}
