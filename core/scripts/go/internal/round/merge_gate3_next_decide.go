package round

import (
	"strconv"
	"strings"

	"ai-dlc/internal/record"
)

// mergeGate3Row is one story whose gates 1 and 2 have both passed: what starts its gate 3.
type mergeGate3Row struct {
	Index     string
	Pass      int // the pass to name; 0 for the first, which is not named
	Worktree  string
	Base      string
	Sprint    string
	StoryFile string
}

// Args is the gate transition's arguments, each value one word whatever it holds.
func (r mergeGate3Row) Args(transcriptDir string) []string {
	out := []string{r.Index, "3"}
	if r.Pass > 0 {
		out = append(out, "--pass", strconv.Itoa(r.Pass))
	}
	return append(out, "-C", r.Worktree, "--base", r.Base, "--sprint", r.Sprint, "--story-file", r.StoryFile, "--transcript-dir", transcriptDir)
}

// Line is the command the lead runs next.
func (r mergeGate3Row) Line() string {
	return "next: " + mergeCommand(MergeGateTransitionVerb, r.Args("<transcript dir>")...)
}

// mergeGate3IsOf says whether a printed line starts that story's gate 3.
func mergeGate3IsOf(line, idx string) bool {
	return strings.HasPrefix(line, "next: "+mergeCommand(MergeGateTransitionVerb, idx, "3")+" ")
}

// mergeGate3Indexes is the stories that have a gate-2 plan, each once, in list order.
func mergeGate3Indexes(plans []record.MergePlan) (out []string) {
	for _, p := range plans {
		if p.Gate == "2" && !mergeFreezeOneOf(p.Index, out) {
			out = append(out, p.Index)
		}
	}
	return out
}

// mergeGate3RowOf is the row a gate-2 plan's text gives. ok is false when it lacks a value the start needs.
func mergeGate3RowOf(sprint string, two record.MergePlan, text []byte) (r mergeGate3Row, sha string, ok bool) {
	r = mergeGate3Row{
		Index: two.Index, Sprint: sprint,
		Worktree:  record.MergePlanGet(text, record.MergePlanWorktree),
		Base:      record.MergePlanGet(text, record.MergePlanBase),
		StoryFile: record.MergePlanGet(text, record.MergePlanStoryFile),
	}
	sha = record.MergePlanGet(text, record.MergePlanSha)
	return r, sha, sha != "" && r.Worktree != "" && r.Base != "" && r.StoryFile != ""
}

// mergeGate3One reads a story's gate-1 plan: its commit, and the code review that must read APPROVED, "" for a
// plan that skipped the gate. ok is false when the plan proves nothing.
func mergeGate3One(sprint string, g mergeFreezeGate1) (sha, review string, ok bool) {
	if sha = g.Get(record.MergePlanSha); sha == "" {
		return "", "", false
	}
	switch g.Get(record.MergePlanGate) {
	case "skip":
		return sha, "", true
	case "1":
		return sha, mergeFreezeRecordRel(sprint, g.Plan.Index, "code-review", g.Plan.Pass), true
	}
	return "", "", false
}

// mergeGate3Past is what git says of one commit against gate 3's.
type mergeGate3Past struct{ Is, Known bool }

// mergeGate3Rerun says whether gate 3 is owed again after a pass that ran: only when git knows both answers
// and one of the two judged commits is not in that pass's history.
func mergeGate3Rerun(two, one mergeGate3Past) bool {
	return two.Known && one.Known && !(two.Is && one.Is)
}

// mergeGate3Slot reads a review file's path as spelled: the sprint of the directory it lies in, and its name.
func mergeGate3Slot(file string) (sprint, name string, ok bool) {
	dir, name := file, file
	if i := strings.LastIndexByte(file, '/'); i >= 0 {
		dir, name = file[:i], file[i+1:]
	}
	if strings.HasSuffix(dir, "/") {
		return "", "", false
	}
	sprint, ok = mergePathReviewSprint(dir)
	return sprint, name, ok
}

// mergeGate3Story is the story a review file's name names.
func mergeGate3Story(name string) (story string, ok bool) {
	for _, what := range []string{"-code-review", "-qa-validation"} {
		if story, _, ok = strings.Cut(name, what); ok {
			return story, true
		}
	}
	return "", false
}

// mergeGate3Args reads the verb's command line.
func mergeGate3Args(args []string) (sprint, transcriptDir string, ok bool) {
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "":
			return "", "", false
		case args[i] == "--transcript-dir":
			if i++; i == len(args) || args[i] == "" || transcriptDir != "" {
				return "", "", false
			}
			transcriptDir = args[i]
		case strings.HasPrefix(args[i], "-") || sprint != "":
			return "", "", false
		default:
			sprint = args[i]
		}
	}
	return sprint, transcriptDir, sprint != ""
}
