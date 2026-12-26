package round

import (
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/record"
)

// The answers of the freeze.
const (
	mergeFreezeHeld        = "held"
	mergeFreezeRecordsOnly = "held-records-only"
	mergeFreezeVoid        = "void"
	mergeFreezeDeferred    = "deferred"
	mergeFreezeUnpinned    = "unpinned"
)

// mergeFreezeForms is the ways a story's index is written in plan and review names: as given, with its first
// "-" as a ".", and with its first "." as a "-"; each once.
func mergeFreezeForms(idx string) []string {
	out := []string{idx}
	for _, r := range [][2]string{{"-", "."}, {".", "-"}} {
		if f := strings.Replace(idx, r[0], r[1], 1); f != idx {
			out = append(out, f)
		}
	}
	return out
}

func mergeFreezeOneOf(s string, list []string) bool {
	for _, l := range list {
		if l == s {
			return true
		}
	}
	return false
}

// mergeFreezeTop is the story's gate-2 plans at the highest pass, under any form of its index, in list order.
func mergeFreezeTop(plans []record.MergePlan, story string) (top []record.MergePlan) {
	for _, p := range plans {
		if p.Gate != "2" || p.Pass == 0 || p.Index == "" || !mergeFreezeOneOf(story, mergeFreezeForms(p.Index)) {
			continue
		}
		if len(top) > 0 && p.Pass > top[0].Pass {
			top = nil
		}
		if len(top) == 0 || p.Pass == top[0].Pass {
			top = append(top, p)
		}
	}
	return top
}

// mergeFreezeGate1 is a story's newest gate-1 plan and how many forms of the index carry one. With more than
// one form the plan is the last form's, and is not to be read.
type mergeFreezeGate1 struct {
	Forms int
	Plan  record.MergePlan
	Text  []byte
}

func mergeFreezeGate1Of(plans []record.MergePlan, idx string) (g mergeFreezeGate1) {
	for _, form := range mergeFreezeForms(idx) {
		if p, ok := record.MergePlanNewest(plans, form, "1"); ok {
			g.Forms++
			g.Plan = p
		}
	}
	return g
}

// Get is a value of the plan; "" when it is not to be read or has none.
func (g mergeFreezeGate1) Get(key string) string {
	if g.Forms != 1 {
		return ""
	}
	return record.MergePlanGet(g.Text, key)
}

// mergeFreezeRecordRel is a gate's review file: its place below a worktree. what is "code-review" or
// "qa-validation"; the first pass has no mark.
func mergeFreezeRecordRel(sprint, idx, what string, pass int) string {
	mark := ""
	if pass >= 2 {
		mark = "-p" + strconv.Itoa(pass)
	}
	return mergePathReviews + "s" + sprint + "/" + idx + "-" + what + mark + ".md"
}

// mergeFreezePlans is one story's plans: its newest gate-2 plan, what that plan says, and its gate-1 plan.
type mergeFreezePlans struct {
	Sprint, Story string
	Two           record.MergePlan
	TwoText       []byte
	One           mergeFreezeGate1
	Tree          mergeFreezeTree // the worktree the gate-2 plan names
}

func (p mergeFreezePlans) get(key string) string { return record.MergePlanGet(p.TwoText, key) }

// pin is the plan's sha as the freeze uses it: one that opens with "-" is none.
func (p mergeFreezePlans) pin() string {
	if s := p.get(record.MergePlanSha); !strings.HasPrefix(s, "-") {
		return s
	}
	return ""
}

// record is the QA review file the plan's pass writes; "" for a plan that skipped the gate.
func (p mergeFreezePlans) record() string { return p.recordAs(p.Two.Index) }

func (p mergeFreezePlans) recordAs(form string) string {
	if p.get(record.MergePlanGate) == "skip" {
		return ""
	}
	return mergeFreezeRecordRel(p.Sprint, form, "qa-validation", p.Two.Pass)
}

// repin is the command that pins gate 2 again at the next pass, over the plan's own values.
func (p mergeFreezePlans) repin(worktree string) string {
	return mergeCommand(MergeGateTransitionVerb, p.Two.Index, "2", "--pass", strconv.Itoa(p.Two.Pass+1), "-C", worktree,
		"--base", mergePathOr(p.get(record.MergePlanBase), "<base>"), "--sprint", p.Sprint,
		"--story-file", mergePathOr(p.get(record.MergePlanStoryFile), "<story file>"))
}

func mergeFreezeOrNone(s string) string { return mergePathOr(s, "<none>") }

func (p mergeFreezePlans) pinned(pin string) string {
	return fmt.Sprintf("the gate-2 plan %s pins %s", p.Two.Path, mergeFreezeOrNone(pin))
}

// mergeFreezeTieWins decides between two gate-2 plans of one pass under two forms: the one whose commit
// descends from the other's, else the form the caller spelled. ahead: the second descends from the first.
func mergeFreezeTieWins(second record.MergePlan, story string, ahead, behind bool) bool {
	return ahead || (!behind && second.Index == story)
}

// mergeFreezeResolved reads `git rev-parse HEAD^{commit} <pin>^{commit}`: both commits, or why one is missing.
func mergeFreezeResolved(out string, ok bool, pin, tree string) (head, full, why string) {
	out = strings.TrimRight(out, "\n")
	if ok {
		head, full, _ = strings.Cut(out, "\n")
	}
	if head != "" && full != "" {
		return head, full, ""
	}
	if pin != "" && out == "" {
		return "", "", tree + " has no readable HEAD"
	}
	return "", "", fmt.Sprintf("the pinned sha %s does not resolve in %s", mergeFreezeOrNone(pin), tree)
}

// mergeFreezeFullSha says whether a value is a whole object name.
func mergeFreezeFullSha(s string) bool {
	return (len(s) == 40 || len(s) == 64) && strings.Trim(s, "0123456789abcdef") == ""
}

func mergeFreezeRecordText(rel, sha, pin string) string {
	return fmt.Sprintf("the QA record %s reviewed %s, not the pinned sha %s", rel, sha, pin)
}

// mergeFreezeRecordDiffText turns the reason a diff to the reviewed commit is not admitted into one about the
// QA record.
func mergeFreezeRecordDiffText(rel, sha, why string) string {
	if rest, ok := strings.CutPrefix(why, "HEAD "+sha+" is past "); ok {
		return fmt.Sprintf("the QA record %s reviewed %s, past %s", rel, sha, rest)
	}
	return fmt.Sprintf("the QA record %s: %s", rel, why)
}

func mergeFreezeDeferredText(pass int, sha, pin string) string {
	return fmt.Sprintf("gate-1 pass %d reviewed %s, past the gate-2 pin %s with a change outside the sprint records: re-pin gate 2 at %s", pass, sha, pin, sha)
}

const mergeFreezeNoteText = "note: gate-1 plans of %s sit under more than one index form, so no gate-1 pass past the gate-2 pin was looked for"

// mergeFreezeNamed is what the gate-transition plans that name one worktree say about it.
type mergeFreezeNamed struct {
	Sprints          []string // each once, in the order met
	storyFile, story mergeFreezeAgreed
}

// mergeFreezeAgreed is a value every plan asked must agree on.
type mergeFreezeAgreed struct {
	value       string
	set, differ bool
}

func (a *mergeFreezeAgreed) add(v string) {
	a.differ = a.differ || v == "" || (a.set && v != a.value)
	a.value, a.set = v, true
}

func (a mergeFreezeAgreed) agreed() string {
	if a.differ {
		return ""
	}
	return a.value
}

// add takes one plan that names the worktree. pin is the full pinned sha.
func (n *mergeFreezeNamed) add(sprint string, p record.MergePlan, text []byte, pin string) {
	if !mergeFreezeOneOf(sprint, n.Sprints) {
		n.Sprints = append(n.Sprints, sprint)
	}
	if p.Gate == "2" && record.MergePlanGet(text, record.MergePlanSha) == pin {
		n.storyFile.add(record.MergePlanGet(text, record.MergePlanStoryFile))
		n.story.add(p.Index)
	}
}

// StoryFile and Story are the values of the gate-2 plans at the pin, "" when they do not agree.
func (n mergeFreezeNamed) StoryFile() string { return n.storyFile.agreed() }
func (n mergeFreezeNamed) Story() string     { return n.story.agreed() }

// mergeFreezeSprintDir is the sprint a directory of the state tree belongs to.
func mergeFreezeSprintDir(name string) (sprint string, ok bool) {
	sprint, ok = strings.CutPrefix(name, "s")
	return sprint, ok && mergeFreezeDigits(sprint)
}
