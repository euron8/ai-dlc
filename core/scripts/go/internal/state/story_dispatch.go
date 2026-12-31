package state

import (
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

// StoryDispatchVerb cuts a story's worktree, records the dispatch and prints the brief to send.
const StoryDispatchVerb = "story dispatch"

// storyDispatchProbeEnv declares the project's admission probe; a dispatch asks it only when this is not empty.
const storyDispatchProbeEnv = "AI_DLC_SUITE_ADMISSION_PROBE"

// storyDispatchProbe asks the declared admission probe: exit 0 admitted, 1 refused, 2 no answer, with
// Values["probe_exit"]. A test puts its own answer in its place.
var storyDispatchProbe = SessionProbe

func init() {
	base.Register(base.Verb{Name: StoryDispatchVerb, Usage: storyDispatchUsage, Run: StoryDispatch})
}

func storyDispatchRefuse(w base.World, format string, a ...any) base.Result {
	return storyRefuse(w, "%s: %s", StoryDispatchVerb, fmt.Sprintf(format, storyShown(a)...))
}

// storyDispatchRecord reads the lines of the lead record a dispatch writes.
func storyDispatchRecord(w base.World, path string) (map[string]string, error) {
	has := map[string]string{}
	for _, key := range []string{storyDispatchShaKey, storyDispatchWorktreeKey, storyDispatchDeliverableKey} {
		v, found, err := record.MergeLeadGet(w, path, key)
		if err != nil {
			return has, err
		}
		if found {
			has[key] = v
		}
	}
	return has, nil
}

// storyDispatchThere says whether anything has that name, a link that leads nowhere included.
func storyDispatchThere(w base.World, path string) (bool, error) {
	_, err := w.FS.Lstat(path)
	if err != nil && base.NothingThere(err) {
		return false, nil
	}
	return err == nil, err
}

// storyDispatchBranch says whether the branch is there.
func storyDispatchBranch(w base.World, top, branch string) (bool, error) {
	out := storyTransitionGit(w, top, "show-ref", "--verify", "--quiet", "refs/heads/"+branch)
	switch {
	case out.Err == nil && out.Exit == 0:
		return true, nil
	case out.Err == nil && out.Exit == 1:
		return false, nil
	}
	return false, errors.New(storyTransitionSaid(out))
}

// storyDispatchRow says whether the snapshot, or what was moved out of it, holds this story's dispatch row. The
// error is of a file that could not be read when no other holds it.
func storyDispatchRow(w base.World, name string) (bool, error) {
	var unread error
	for _, p := range []string{record.SnapshotPath(w), record.SnapshotHistoryPath(w), record.SnapshotArchivePath(w)} {
		text, err := w.FS.ReadFile(p)
		if err == nil && storyDispatchRowIn(text, name) {
			return true, nil
		}
		if err != nil && !base.NothingThere(err) {
			unread = err
		}
	}
	return false, unread
}

// storyDispatchTop is the top of the git worktree the caller stands in, or the refusal of one that is not to be written to.
func storyDispatchTop(w base.World) (top string, refused *base.Result) {
	no := func(format string, a ...any) (string, *base.Result) {
		r := storyDispatchRefuse(w, format+"; nothing created", a...)
		return "", &r
	}
	out := storyTransitionGit(w, w.Cwd, "rev-parse", "--show-toplevel")
	top = strings.TrimSuffix(string(out.Stdout), "\n")
	if out.Err != nil || out.Exit != 0 || top == "" {
		return no("%s is not in a git worktree", base.ShownName(w.Cwd))
	}
	if _, err := base.OwnGitDir(w, w.Cwd); err != nil {
		return no("%v", err)
	}
	// The worktree, the record's lines and the brief all hold this path as it is, each on a line of its own.
	if shown := base.ShownName(top); shown != top {
		return no("the path of the git worktree %s holds a character that cannot be printed as it is", shown)
	}
	return top, nil
}

// StoryDispatch is the verb, run from the lead checkout. Everything that can refuse is asked before the worktree
// is made; a step that fails after that is answered with what stands and every step still owed.
func StoryDispatch(w base.World, args []string) base.Result {
	call, usage, bad := storyDispatchParse(args)
	if usage {
		return base.Usage(w, StoryDispatchVerb)
	}
	if bad != "" {
		return storyDispatchRefuse(w, "%s; nothing created", bad)
	}
	if out := w.Run(base.Cmd{Argv: []string{"gh", "auth", "status"}}); out.Err != nil || out.Exit != 0 {
		return storyDispatchRefuse(w, "HARD_BLOCK: gh auth status failed (environment not authenticated); nothing created")
	}
	out := storyTransitionGit(w, w.Cwd, "--no-replace-objects", "rev-parse", "-q", "--verify", call.Base+"^{commit}")
	sha := strings.TrimSuffix(string(out.Stdout), "\n")
	if out.Err != nil || out.Exit != 0 || sha == "" {
		return storyDispatchRefuse(w, "<base> '%s' is not a commit in %s; nothing created", call.Base, base.ShownName(w.Cwd))
	}
	top, no := storyDispatchTop(w)
	if no != nil {
		return *no
	}

	// The probe comes before the refusal of a worktree that is there, so a stale one never leads past it.
	declared := w.Env(storyDispatchProbeEnv)
	var sprint base.Result
	if declared != "" {
		sprint = round.MergeSprintDispatched(w, call.Sprint)
	}
	ask, unknown := storyDispatchAsked(declared, sprint.Exit, sprint.Values["dispatched"])
	if unknown {
		return storyDispatchRefuse(w, "cannot tell whether sprint %s has a dispatch, so whether the admission probe is owed; nothing created", call.Sprint)
	}
	if ask {
		aside := w
		aside.Stdout = w.Stderr
		switch res := storyDispatchProbe(aside); res.Exit {
		case 0:
			// The probe is a command of the project: where the worktree is was asked before it ran. The base stays the commit
			// it named then.
			if top, no = storyDispatchTop(w); no != nil {
				return *no
			}
		case 1:
			fmt.Fprintln(w.Stderr, "REFUSED: the declared admission probe refuses a suite run now; report this to the operator before any dev dispatch. Nothing was created.")
			return base.Result{Exit: 1, Values: map[string]string{StoryDispatchOutcomeKey: StoryDispatchCapacityRefused}}
		default:
			code := res.Values[StoryDispatchProbeExitKey] // "-1" when the probe did not start or did not end in time
			ref := storyDispatchRefuse(w, "PROBE-ERROR rc=%s from the declared admission probe; nothing created", code)
			ref.Values = map[string]string{StoryDispatchProbeExitKey: code}
			return ref
		}
	}

	at := storyDispatchPlaces(top, call)
	path, err := record.MergeLeadPath(w, w.Cwd, call.Name)
	if err != nil {
		return storyDispatchRefuse(w, "the lead record of %s cannot be placed: %v; nothing created", call.Name, err)
	}
	has, err := storyDispatchRecord(w, path)
	if err != nil {
		return storyDispatchRefuse(w, "the lead record %s cannot be read: %v; nothing created", base.ShownName(path), err)
	}
	there, err := storyDispatchThere(w, at.Worktree)
	if err != nil {
		return storyDispatchRefuse(w, "cannot look at %s: %v; nothing created", at.Worktree, err)
	}
	branch, err := storyDispatchBranch(w, top, at.Branch)
	if err != nil {
		return storyDispatchRefuse(w, "cannot ask for the branch %s: %v; nothing created", at.Branch, err)
	}
	// stopped is every answer that finds, or leaves, part of a dispatch standing.
	stopped := func(st storyDispatchState, format string, a ...any) base.Result {
		res := storyDispatchRefuse(w, format, a...)
		fmt.Fprintf(w.Stderr, "stands: %s\n", storyDispatchStands(at, path, st))
		for _, step := range storyDispatchOwed(call, at, path, sha, record.EngineDir(w), st) {
			fmt.Fprintf(w.Stderr, "owed: %s\n", step)
		}
		for _, step := range storyDispatchUnchecked(at, path, st) {
			fmt.Fprintf(w.Stderr, "not checked: %s\n", step)
		}
		return res
	}
	if differs := storyDispatchDiffers(has, at); differs != "" {
		return storyDispatchRefuse(w, "%s: %s; nothing created", base.ShownName(path), differs)
	}
	if there {
		st := storyDispatchState{Worktree: true, Branch: branch, Has: has}
		st.Row, st.RowErr = storyDispatchRow(w, call.Name)
		return stopped(st,
			"%s exists and is left as it is; nothing created. If it is this story's worktree, a rework goes on in it after the steps below; if not, move it away and run this again", at.Worktree)
	}
	if branch {
		return storyDispatchRefuse(w, "the branch %s exists and %s does not; nothing created. Put the worktree back with `git worktree add %s %s` and run this again for the steps owed, or remove the branch",
			at.Branch, at.Worktree, at.Worktree, at.Branch)
	}
	snap := record.SnapshotPath(w)
	if st, err := w.FS.Stat(snap); err != nil || !st.IsRegular {
		return storyDispatchRefuse(w, "no snapshot at %s, so the transition could not be recorded; nothing created", base.ShownName(snap))
	}

	// The transition refuses an id the view does not hold, so it is asked before anything is made.
	if why := storyTransitionUnknown(w, call.Name); why != "" {
		return storyDispatchRefuse(w, "%s; nothing created", why)
	}

	// failed looks at what is really there; the row is this call's own last step, so it is owed.
	failed := func(format string, a ...any) base.Result {
		var st storyDispatchState
		st.Worktree, st.WorktreeErr = storyDispatchThere(w, at.Worktree)
		st.Branch, st.BranchErr = storyDispatchBranch(w, top, at.Branch)
		st.Has, st.HasErr = storyDispatchRecord(w, path)
		return stopped(st, format, a...)
	}
	out = storyTransitionGit(w, top, "--no-replace-objects", "worktree", "add", at.Worktree, "-b", at.Branch, sha)
	if out.Err != nil || out.Exit != 0 {
		return failed("git worktree add %s -b %s %s failed (%s)", at.Worktree, at.Branch, sha, storyTransitionSaid(out))
	}
	if res := round.MergeRecordDispatch(w, []string{call.Name, sha}); res.Exit != 0 || res.Values["record"] != path {
		return failed("the dispatch commit was not recorded (exit %d)", res.Exit)
	}
	for _, l := range []record.MergeLeadLine{
		{Key: storyDispatchWorktreeKey, Value: at.Worktree},
		{Key: storyDispatchDeliverableKey, Value: at.Deliverable},
	} {
		kept, _, err := record.MergeLeadPutFirst(w, path, l.Key, l.Value)
		if err != nil {
			return failed("cannot write the %s line of %s: %v", l.Key, base.ShownName(path), err)
		}
		if kept != l.Value {
			return failed("%s names `%s: %s`, written while this ran, and this dispatch works at %s", base.ShownName(path), l.Key, base.ShownName(kept), l.Value)
		}
	}
	if res := StoryTransition(w, []string{call.Name, storyDispatchFrom, storyDispatchTo, call.Teammate, "--no-seam"}); res.Exit != 0 {
		ref := failed("the transition was not recorded (exit %d)", res.Exit)
		ref.Values = res.Values
		return ref
	}
	fmt.Fprint(w.Stdout, storyDispatchText(call, at, sha, record.EngineDir(w)))
	return base.Result{}
}
