package state

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

// StoryDispatchBrief opens the brief on standard output, and StoryDispatchDeliverable the brief's first line.
const (
	StoryDispatchBrief       = "BRIEF:"
	StoryDispatchDeliverable = "Deliverable: "
)

// The keys and words of Result.Values.
const (
	StoryDispatchOutcomeKey      = "outcome"
	StoryDispatchCapacityRefused = "capacity-refused"
	StoryDispatchProbeExitKey    = "probe_exit"
)

// The transition a dispatch records.
const (
	storyDispatchFrom = "ready-for-dev"
	storyDispatchTo   = "in-progress"
)

// The keys of the lead record a dispatch writes.
const (
	storyDispatchShaKey         = "dispatch"
	storyDispatchWorktreeKey    = "worktree"
	storyDispatchDeliverableKey = "deliverable"
)

const storyDispatchUsage = "s<N>-<story-index> <base> [--teammate <name>]"

// storyDispatchCall is one call's arguments, read.
type storyDispatchCall struct {
	Name, Sprint, Index, Base, Teammate string
}

// storyDispatchParse reads the arguments. usage is true for a call with too few of them; bad is why any other call
// cannot be read.
func storyDispatchParse(args []string) (call storyDispatchCall, usage bool, bad string) {
	if len(args) < 2 {
		return call, true, ""
	}
	call = storyDispatchCall{Name: args[0], Base: args[1], Teammate: "dev"}
	if rest := args[2:]; len(rest) > 0 {
		if len(rest) != 2 || rest[0] != "--teammate" || rest[1] == "" {
			return call, false, "unexpected arguments: " + strings.Join(rest, " ")
		}
		call.Teammate = rest[1]
	}
	var ok bool
	if call.Sprint, call.Index, ok = record.MergeLeadNameSplit(call.Name); !ok {
		return call, false, fmt.Sprintf("%q is not s<N>-<story-index> (story 3.1 of sprint 323 is s323-3-1; the index holds only letters, digits, _ and -)", call.Name)
	}
	if !storyTransitionToken(call.Teammate) {
		return call, false, fmt.Sprintf("the teammate %q is not a plain token (letters, digits, . _ -)", call.Teammate)
	}
	if call.Base == "" || call.Base[0] == '-' {
		return call, false, fmt.Sprintf("<base> %q names no commit", call.Base)
	}
	return call, false, ""
}

// storyDispatchPlace is where a dispatch puts its work.
type storyDispatchPlace struct{ Worktree, Branch, Deliverable string }

func storyDispatchPlaces(top string, call storyDispatchCall) storyDispatchPlace {
	wt := top + "-s" + call.Sprint + "-story-" + call.Index
	return storyDispatchPlace{
		Worktree:    wt,
		Branch:      "dev/sprint-" + call.Sprint + "/story-" + call.Index,
		Deliverable: wt + "/" + record.OutputName + "/implementation-artifacts/s" + call.Sprint + "/dev-" + call.Index + ".md",
	}
}

// storyDispatchAsked says whether the admission probe is asked: one is declared, and no story of the sprint has
// been dispatched. bad is set when the answer about the sprint is neither yes nor no.
func storyDispatchAsked(declared string, dispatchedExit int, dispatched string) (ask bool, bad bool) {
	switch {
	case declared == "":
		return false, false
	case dispatchedExit == 0 && dispatched == "yes":
		return false, false
	case dispatchedExit == 0 && dispatched == "no":
		return true, false
	}
	return false, true
}

// storyDispatchDiffers is the first line the lead record already holds that names another path than this dispatch
// would write; "" when there is none.
func storyDispatchDiffers(has map[string]string, at storyDispatchPlace) string {
	for _, l := range []record.MergeLeadLine{
		{Key: storyDispatchWorktreeKey, Value: at.Worktree},
		{Key: storyDispatchDeliverableKey, Value: at.Deliverable},
	} {
		if v, ok := has[l.Key]; ok && v != l.Value {
			return fmt.Sprintf("the record names `%s: %s`, and this dispatch would work at %s", l.Key, base.ShownName(v), base.ShownName(l.Value))
		}
	}
	return ""
}

// storyDispatchState is what a dispatch that did not end finds standing. An error says that its part could not be
// looked at: whether that part stands is then unknown.
type storyDispatchState struct {
	Worktree, Branch bool
	Has              map[string]string // the record's own lines
	Row              bool              // the snapshot holds the transition's row

	WorktreeErr, BranchErr, HasErr, RowErr error
}

// storyDispatchUnchecked is every step of which it is not known whether it was done, and why.
func storyDispatchUnchecked(at storyDispatchPlace, recordPath string, st storyDispatchState) (out []string) {
	add := func(err error, what string) {
		if err != nil {
			out = append(out, what+": "+base.ShownName(err.Error()))
		}
	}
	add(st.WorktreeErr, "whether the worktree "+base.ShownName(at.Worktree)+" was made")
	add(st.BranchErr, "whether the branch "+at.Branch+" was made")
	add(st.HasErr, "whether "+base.ShownName(recordPath)+" holds the dispatch commit, the worktree line and the deliverable line")
	add(st.RowErr, "whether the snapshot holds the row of this dispatch")
	return out
}

// storyDispatchOwed is every step still owed once the worktree stands, in the order to take them. The brief is
// always the last: a call that did not end printed none. A step storyDispatchUnchecked names is not among them.
func storyDispatchOwed(call storyDispatchCall, at storyDispatchPlace, recordPath, sha, engine string, st storyDispatchState) []string {
	var out []string
	if !st.Worktree && st.WorktreeErr == nil {
		clear := ""
		if st.Branch {
			clear = ", once the branch " + at.Branch + " is removed"
		}
		return []string{"the whole dispatch: " + base.Command(StoryDispatchVerb, base.ShellWord(call.Name), "<base>") + clear}
	}
	if _, ok := st.Has[storyDispatchShaKey]; !ok && st.HasErr == nil {
		out = append(out, fmt.Sprintf("the dispatch commit: %s <the commit %s was cut from> (<base> names %s now)", base.Command(round.MergeRecordDispatchVerb, base.ShellWord(call.Name)), base.ShownName(at.Worktree), sha))
	}
	for _, l := range []record.MergeLeadLine{
		{Key: storyDispatchWorktreeKey, Value: at.Worktree},
		{Key: storyDispatchDeliverableKey, Value: at.Deliverable},
	} {
		if _, ok := st.Has[l.Key]; !ok && st.HasErr == nil {
			out = append(out, fmt.Sprintf("the line `%s: %s` at the end of %s", l.Key, base.ShownName(l.Value), base.ShownName(recordPath)))
		}
	}
	if !st.Row && st.RowErr == nil {
		out = append(out, fmt.Sprintf("the snapshot row: %s", base.Command(StoryTransitionVerb, base.ShellWord(call.Name), storyDispatchFrom, storyDispatchTo, base.ShellWord(call.Teammate), "--no-seam")))
	}
	return append(out, "the brief to the teammate, its first line `"+base.ShownName(StoryDispatchDeliverable+at.Deliverable)+
		"`, with the line `"+base.ShownName(record.BriefEngineKey+" "+engine)+"`")
}

// storyDispatchStands names what a dispatch left behind.
func storyDispatchStands(at storyDispatchPlace, recordPath string, st storyDispatchState) string {
	var out []string
	if st.Worktree {
		out = append(out, "the worktree "+base.ShownName(at.Worktree))
	}
	if st.Branch {
		out = append(out, "the branch "+at.Branch)
	}
	if len(st.Has) > 0 {
		out = append(out, "the record "+base.ShownName(recordPath))
	}
	if st.Row {
		out = append(out, "the snapshot row")
	}
	if len(out) == 0 {
		return "nothing"
	}
	return strings.Join(out, ", ")
}

// storyDispatchRowIn says whether a text holds the row of this story's dispatch, whoever it was given to.
func storyDispatchRowIn(text []byte, name string) bool {
	row := storyTransitionRow(name, storyDispatchFrom, storyDispatchTo, "")
	return strings.Contains(string(text), " "+strings.TrimSuffix(row, ")"))
}

// storyDispatchText is the brief.
func storyDispatchText(call storyDispatchCall, at storyDispatchPlace, sha, engine string) string {
	return StoryDispatchBrief + "\n" +
		StoryDispatchDeliverable + at.Deliverable + "\n" +
		"Worktree: " + at.Worktree + " (branch " + at.Branch + ", cut from " + sha + "). Every absolute path in this brief is that worktree or inside it, except the `<lead engine>` line's.\n" +
		record.BriefEngineKey + " " + base.ShownName(engine) + "\n" +
		"Every git command is `git -C " + at.Worktree + " <cmd>`, or `cd` into the worktree on EVERY Bash call.\n" +
		"Never run `git stash` or `git stash pop` inside this worktree; for a before/after base compare use `git worktree add --detach <base>`.\n" +
		"Work only story " + call.Name + "; never claim another from a task list. Finished early: SendMessage to \"main\" and go idle.\n" +
		"Read at most 15 files before the first code write; commit signatures and file structure before filling bodies.\n"
}
