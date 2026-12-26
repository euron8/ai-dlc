package round

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

func init() {
	base.Register(base.Verb{Name: MergeFreezeCheckVerb, Usage: "<worktree> <pinned sha>", Run: MergeFreezeCheck})
}

// MergeFreezeCheck answers whether a worktree's HEAD is still the commit both gates judged, or past it through
// the records of its story's sprint alone. It writes nothing.
//
// Exit 0: Values["freeze"] is held or held-records-only, and Values["head"] the full HEAD. Exit 1: void, with
// the reason in the line it prints. Exit 2, with no value: usage; the worktree could not be read or git did not
// answer in it; or HEAD is past the pin and a plan directory or any one plan of any sprint is there and could not be
// read.
func MergeFreezeCheck(w base.World, args []string) base.Result {
	if len(args) != 2 || args[0] == "" || args[1] == "" {
		return base.Usage(w, MergeFreezeCheckVerb)
	}
	void := func(format string, a ...any) base.Result {
		mergeSay(w.Stdout, "FREEZE-VOID: %s", fmt.Sprintf(format, a...))
		return base.Result{Exit: 1, Values: map[string]string{"freeze": mergeFreezeVoid}}
	}
	cannot := func(err error) base.Result {
		mergeSay(w.Stdout, "%s", mergeReviewRefusedLine(err.Error(), "lead"))
		return base.Result{Exit: 2}
	}
	t, sha := mergeFreezeTreeAt(w, w.Cwd, args[0]), args[1]
	if t.Err != nil {
		return cannot(t.Err)
	}
	if t.At == "" {
		return void("%s has no readable HEAD", t.Given)
	}
	head, err := mergeGitCommit(w, t.At, "HEAD")
	if err != nil {
		return cannot(err)
	}
	if head == "" {
		return void("%s has no readable HEAD", t.Given)
	}
	pin, err := mergeGitCommit(w, t.At, sha)
	if err != nil {
		return cannot(err)
	}
	if pin == "" {
		return void("the pinned sha %s does not resolve in %s", sha, t.Given)
	}
	if head == pin {
		mergeSay(w.Stdout, "%s", "FREEZE-HELD")
		return base.Result{Values: map[string]string{"freeze": mergeFreezeHeld, "head": head}}
	}
	why, err := mergeFreezePast(w, t, head, pin)
	if err != nil {
		return cannot(err)
	}
	if why != "" {
		return void("%s", why)
	}
	named, lead, err := mergeFreezeNamedBy(w, t, pin)
	if err != nil {
		return cannot(err)
	}
	if len(lead) > 1 {
		return void("gate-transition plans of more than one sprint (%s) name the worktree %s", strings.Join(lead, " "), t.At)
	}
	if len(named.Sprints) == 0 {
		return void("no gate-transition plan under %s names the worktree %s, so its sprint is unknown", mergeFreezePlansRoot(w), t.At)
	}
	if why, err = mergeFreezeDiff(w, t, head, pin, named.Sprints[0], named.StoryFile(), named.Story()); err != nil {
		return cannot(err)
	}
	if why != "" {
		return void("%s", why)
	}
	mergeSay(w.Stdout, "FREEZE-HELD records-only %s", head)
	return base.Result{Values: map[string]string{"freeze": mergeFreezeRecordsOnly, "head": head}}
}

func mergeFreezePlansRoot(w base.World) string {
	return record.OutputPath(w, "implementation-artifacts")
}

// mergeFreezeNamedBy reads every sprint's plans for those whose worktree, from the project root, is the one
// asked about. named holds the plans that name it as the caller does; lead is every sprint with a plan whose
// worktree leads to the same directory, however the plan names it, each once in the order met.
func mergeFreezeNamedBy(w base.World, t mergeFreezeTree, pin string) (named mergeFreezeNamed, lead []string, err error) {
	names, err := w.FS.ReadDir(mergeFreezePlansRoot(w))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return named, nil, fmt.Errorf("the gate-transition plans cannot be read: %w", err)
	}
	held, err := mergeFreezeTreeHeld(w, w.Cwd, t.Given)
	if err != nil {
		return named, nil, fmt.Errorf("the worktree %s cannot be read: %w", t.Given, err)
	}
	type answer struct{ named, leads bool }
	same := map[string]answer{}
	for _, name := range names {
		sprint, ok := mergeFreezeSprintDir(name)
		if !ok {
			continue
		}
		if st, err := w.FS.Stat(record.MergePlanDir(w, sprint)); err != nil || !st.IsDir {
			if err != nil && !errors.Is(err, fs.ErrNotExist) && !mergeFreezeNoDir(w, sprint) {
				return named, nil, fmt.Errorf("the gate-transition plans of sprint %s cannot be read: %w", sprint, err)
			}
			continue
		}
		plans, err := record.MergePlanList(w, sprint)
		if err != nil {
			return named, nil, fmt.Errorf("the gate-transition plans of sprint %s cannot be read: %w", sprint, err)
		}
		for _, p := range plans {
			text, err := mergeFreezePlanText(w, p)
			if err != nil {
				return named, nil, err
			}
			tree := record.MergePlanGet(text, record.MergePlanWorktree)
			if tree == "" {
				continue
			}
			is, asked := same[tree]
			if !asked {
				theirs, err := mergeFreezeTreeHeld(w, w.Root, tree)
				if err != nil {
					return named, nil, fmt.Errorf("the worktree %s that %s names cannot be read: %w", tree, p.Path, err)
				}
				at := mergeFreezeTreeAt(w, w.Root, tree)
				if at.Err != nil {
					return named, nil, fmt.Errorf("%w, and %s names it", at.Err, p.Path)
				}
				is = answer{named: at.At == t.At, leads: held != "" && theirs == held}
				same[tree] = is
			}
			if is.named {
				named.add(sprint, p, text, pin)
			}
			if (is.named || is.leads) && !mergeFreezeOneOf(sprint, lead) {
				lead = append(lead, sprint)
			}
		}
	}
	return named, lead, nil
}

// mergeFreezeNoDir says whether the sprint's own place is a file, so that no plan can lie below it.
func mergeFreezeNoDir(w base.World, sprint string) bool {
	st, err := w.FS.Stat(mergeFreezePlansRoot(w) + "/s" + sprint)
	return err == nil && !st.IsDir
}
