package state

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// StoryTransitionVerb records one transition of a story and says whether the session hands off now.
const StoryTransitionVerb = "story transition"

func init() {
	base.Register(base.Verb{Name: StoryTransitionVerb, Usage: storyTransitionUsage, Run: StoryTransition})
}

// storyTransitionGitUnset is dropped from the environment of every git the story verbs start: a git hook exports
// these, and an inherited one would answer about another repository than the directory asked.
var storyTransitionGitUnset = base.GitVars()

func storyTransitionGit(w base.World, dir string, args ...string) base.Out {
	return w.Run(storyTransitionGitCmd(dir, args...))
}

func storyTransitionGitCmd(dir string, args ...string) base.Cmd {
	return base.Cmd{Dir: dir, Argv: append([]string{"git"}, args...), Unset: storyTransitionGitUnset}
}

// storyTransitionGitWorld is the World with storyTransitionGitUnset dropped from every command it starts, for the
// snapshot writer, whose git is asked about the project.
func storyTransitionGitWorld(w base.World) base.World {
	run := w.Run
	w.Run = func(c base.Cmd) base.Out {
		c.Unset = append(slices.Clone(c.Unset), storyTransitionGitUnset...)
		return run(c)
	}
	return w
}

// storyTransitionSaid is what a command that failed said, on one line.
func storyTransitionSaid(out base.Out) string {
	if out.Err != nil {
		return "did not start: " + out.Err.Error()
	}
	said := strings.ReplaceAll(strings.Trim(string(out.Stderr), "\n"), "\n", "; ")
	return strings.TrimSuffix(fmt.Sprintf("exit %d: %s", out.Exit, said), ": ")
}

func storyTransitionRefuse(w base.World, format string, a ...any) base.Result {
	return storyRefuse(w, "%s: %s", StoryTransitionVerb, fmt.Sprintf(format, storyShown(a)...))
}

func storyTransitionFailed(w base.World, step, format string, a ...any) base.Result {
	res := storyTransitionRefuse(w, format, a...)
	res.Exit, res.Values = 1, map[string]string{StoryTransitionFailedKey: step}
	return res
}

// StoryTransition is the verb. The order is fixed: the views of the story's worktree (with --worktree), then the
// one snapshot update holding the row and every op, then the seam answer. A step that fails ends the call.
func StoryTransition(w base.World, args []string) base.Result {
	call, usage, bad := storyTransitionParse(args)
	if usage {
		return base.Usage(w, StoryTransitionVerb)
	}
	if bad != "" {
		return storyTransitionRefuse(w, "%s", bad)
	}
	snap := record.SnapshotPath(w)
	if st, err := w.FS.Stat(snap); err != nil || !st.IsRegular {
		return storyTransitionRefuse(w, "no snapshot at %s", base.ShownName(snap))
	}
	if call.Worktree != "" {
		if res, ok := storyTransitionSync(w, call); !ok {
			return res
		}
	} else if why := storyTransitionUnknown(w, call.Story); why != "" {
		return storyTransitionRefuse(w, "%s; nothing written", why)
	}
	row := w.Now().UTC().Format("2006-01-02T15:04Z") + " " + storyTransitionRow(call.Story, call.From, call.To, call.Teammate)
	res := record.SnapshotUpdate(storyTransitionGitWorld(w), append([]string{"--activity", row}, call.Ops...))
	if res.Exit != 0 {
		fmt.Fprintf(w.Stderr, "%s: the snapshot update answered exit %d; no row written, Seam C not evaluated\n", StoryTransitionVerb, res.Exit)
		if call.Worktree != "" {
			fmt.Fprintf(w.Stderr, "%s: the sprint-status views of %s are synced and committed, and that stands; re-run the whole call\n", StoryTransitionVerb, base.ShownName(call.Worktree))
		}
		return base.Result{Exit: res.Exit, Values: res.Values}
	}
	if call.NoSeam {
		return base.Result{Values: map[string]string{StoryTransitionSeamKey: ""}}
	}
	line, seam := storyTransitionSeam(storyTransitionReadSettings(w))
	fmt.Fprintln(w.Stdout, line)
	return base.Result{Values: map[string]string{StoryTransitionSeamKey: seam}}
}

// storyTransitionUnknown is why the id names no story of the project's own implementation view, "" when it names
// one and when the project has no such view. An entry's key is in the view whether or not its story file resolves;
// an id read from a file's name needs the file. A view that is there and cannot be read answers for no id.
func storyTransitionUnknown(w base.World, id string) string {
	_, there, err := record.SprintViewBytes(w, w.Root, record.SprintImplementation)
	if !there && err == nil {
		return ""
	}
	at := record.SprintViewPath(w.Root, record.SprintImplementation)
	var listed, stories []record.SprintStory
	var view record.SprintFile
	if err == nil {
		listed, err = record.SprintStories(w, w.Root, false)
	}
	if err == nil {
		if slices.ContainsFunc(listed, func(s record.SprintStory) bool { return s.Key == id }) {
			return ""
		}
		stories, err = record.SprintStories(w, w.Root, true)
	}
	if err == nil {
		view, _, err = record.SprintRead(w, w.Root, record.SprintImplementation)
	}
	if err != nil {
		return fmt.Sprintf("the implementation view %s cannot be read, so whether '%s' is a story of it is not known: %v. Mend that file, which needs a `sprint:` line and a `stories:` block of entry keys, and run this again",
			base.ShownName(at), id, err)
	}
	if _, bad := storyTransitionPick(id, view.Sprint, storyTransitionEntries(stories)); bad != "" {
		return fmt.Sprintf("%s (%s)", bad, base.ShownName(at))
	}
	return ""
}

func storyTransitionEntries(stories []record.SprintStory) (entries []storyTransitionEntry) {
	for _, s := range stories {
		entries = append(entries, storyTransitionEntry{Key: s.Key, File: s.Resolved})
	}
	return entries
}

// storyTransitionReadSettings reads the two settings. A project with no settings file has neither.
func storyTransitionReadSettings(w base.World) (mode, excluded string, ok bool) {
	p := w.Root + "/.claude/settings.json"
	st, err := w.FS.Stat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return "", "", true
	}
	if err != nil || !st.IsRegular {
		return "", "", false
	}
	text, err := w.FS.ReadFile(p)
	if err != nil {
		return "", "", false
	}
	return storyTransitionSettings(text)
}

// storyTransitionLinked is the first part of a path that keeps git from answering for the file itself: a link on the
// way to it, or a last part that is no regular file. "" when there is none. A path that is not absolute is read from
// the worktree wt, whose own path holds no link.
func storyTransitionLinked(w base.World, wt, file string) string {
	at := ""
	if rel, under := strings.CutPrefix(file, wt+"/"); under || !strings.HasPrefix(file, "/") {
		at, file = wt, rel
	}
	parts := strings.Split(strings.TrimPrefix(file, "/"), "/")
	for i, part := range parts {
		at += "/" + part
		st, err := w.FS.Lstat(at)
		if err != nil || st.IsLink || i == len(parts)-1 && !st.IsRegular {
			return at
		}
	}
	return ""
}

// storyTransitionHeld is what each view holds, by its path from the worktree; one that is not there has no entry.
func storyTransitionHeld(w base.World, wt string, views []string) (map[string]string, error) {
	held := map[string]string{}
	for _, v := range record.SprintViews {
		rel := strings.TrimPrefix(record.SprintViewPath(wt, v), wt+"/")
		if !slices.Contains(views, rel) {
			continue
		}
		b, there, err := record.SprintViewBytes(w, wt, v)
		if there {
			held[rel] = string(b)
		} else if err != nil {
			return nil, fmt.Errorf("the view %s/%s cannot be read: %v", wt, rel, err)
		}
	}
	return held, nil
}

// storyTransitionSync brings the two sprint-status views of the story's worktree up to date for the one story and
// commits them, and nothing else. ok is false when it refused (exit 2, nothing touched) or failed (exit 1).
func storyTransitionSync(w base.World, call storyTransitionCall) (res base.Result, ok bool) {
	refuse := func(format string, a ...any) (base.Result, bool) {
		return storyTransitionRefuse(w, format, a...), false
	}
	wt, err := base.PhysicalPath(w.FS, w.Cwd, call.Worktree)
	if err != nil {
		return refuse("--worktree %s does not resolve: %v", base.ShownName(call.Worktree), err)
	}
	// What a failed sync prints holds this path in a command to run as it stands.
	if shown := base.ShownName(wt); shown != wt {
		return refuse("the path of --worktree %s holds a character that cannot be printed as it is; nothing written", shown)
	}
	if st, err := w.FS.Stat(wt); err != nil || !st.IsDir {
		return refuse("--worktree %s is not a directory", wt)
	}
	if out := storyTransitionGit(w, wt, "rev-parse", "--is-inside-work-tree"); out.Err != nil || out.Exit != 0 || string(out.Stdout) != "true\n" {
		return refuse("--worktree %s is not a git worktree", wt)
	}
	if _, err := base.OwnGitDir(w, wt); err != nil {
		return refuse("%v; nothing written", err)
	}
	out := storyTransitionGit(w, wt, "rev-parse", "--git-path", "index.lock")
	lock := strings.TrimSuffix(string(out.Stdout), "\n")
	if out.Err != nil || out.Exit != 0 || lock == "" {
		return refuse("git names no index lock for %s (%s)", wt, storyTransitionSaid(out))
	}
	if !strings.HasPrefix(lock, "/") {
		lock = wt + "/" + lock
	}
	if _, err := w.FS.Lstat(lock); !errors.Is(err, fs.ErrNotExist) {
		return refuse("%s exists; a git process is running in %s (not retried)", base.ShownName(lock), wt)
	}

	var views, present []string // from the worktree
	for _, v := range record.SprintViews {
		p := record.SprintViewPath(wt, v)
		rel := strings.TrimPrefix(p, wt+"/")
		views = append(views, rel)
		if _, err := w.FS.Lstat(p); err == nil {
			present = append(present, rel)
		} else if !base.NothingThere(err) {
			return refuse("the view %s cannot be looked at: %v; nothing written", p, err)
		}
	}

	stories, err := record.SprintStories(w, wt, true)
	if err != nil {
		return refuse("the stories of %s cannot be listed, so the story file of '%s' cannot be located: %v", wt, call.Story, err)
	}
	view, _, err := record.SprintRead(w, wt, record.SprintImplementation)
	if err != nil {
		return refuse("the implementation view of %s cannot be read: %v", wt, err)
	}
	story, bad := storyTransitionPick(call.Story, view.Sprint, storyTransitionEntries(stories))
	if bad != "" {
		return refuse("%s (%s)", bad, wt)
	}
	if storyTransitionPattern(wt, story.File) {
		return refuse("the path of the story file %s holds one of * ? [ ] \\ or opens with a colon, which git can read as a pattern; nothing written", base.ShownName(story.File))
	}

	for _, file := range append([]string{story.File}, present...) {
		if at := storyTransitionLinked(w, wt, file); at != "" {
			return refuse("%s is a link or no regular file, so git cannot answer for %s; nothing written", base.ShownName(at), base.ShownName(file))
		}
	}
	// Read before the status: with a clean status after it, this is what HEAD gave the views.
	had, err := storyTransitionHeld(w, wt, present)
	if err != nil {
		return refuse("%v; nothing written", err)
	}
	// A file git ignores is listed too: it is untracked, and no commit could carry it.
	out = storyTransitionGit(w, wt, append([]string{"--no-optional-locks", "--literal-pathspecs", "status", "--porcelain", "--untracked-files=all", "--ignored", "--", story.File}, views...)...)
	if out.Err != nil || out.Exit != 0 {
		return refuse("git status failed in %s (%s)", wt, storyTransitionSaid(out))
	}
	if len(out.Stdout) > 0 {
		return refuse("uncommitted or untracked change in %s, nothing written: %s", wt, strings.ReplaceAll(string(out.Stdout), "\n", ";"))
	}

	undo := storyTransitionUndo(wt, present)
	var said bytes.Buffer
	quiet := w
	quiet.Stdout, quiet.Stderr = &said, &said
	d, derived := record.SprintDeriveWrote(quiet, []string{"--story", story.Key, "--root", wt})
	// Another process can write a view after the status, so the status no longer says whose the views' changes are. They
	// are looked at again, right before the commit, and a view that holds anything but the derive's own is not committed.
	now, err := storyTransitionHeld(w, wt, views)
	var wrote []string
	for i := range derived {
		derived[i].Path = strings.TrimPrefix(derived[i].Path, wt+"/")
		wrote = append(wrote, derived[i].Path)
	}
	others := storyTransitionOthers(views, had, now, derived)
	if d.Exit != 0 {
		w.Stderr.Write(said.Bytes())
		for _, f := range d.Findings {
			fmt.Fprintln(w.Stderr, base.FindingLine(f))
		}
		if err != nil || len(others) > 0 {
			return storyTransitionFailed(w, StoryTransitionFailedDerive, "the derive answered exit %d in %s; no snapshot row written; %s", d.Exit, wt, storyTransitionMixed(wt, views, others, wrote, err)), false
		}
		return storyTransitionFailed(w, StoryTransitionFailedDerive, "the derive answered exit %d in %s; no snapshot row written; it may have changed the views: %s", d.Exit, wt, undo), false
	}
	if err != nil || len(others) > 0 {
		return storyTransitionFailed(w, StoryTransitionFailedCommit, "nothing was committed in %s and no snapshot row written; %s", wt, storyTransitionMixed(wt, views, others, wrote, err)), false
	}
	if len(wrote) == 0 {
		return res, true
	}
	// What to do with the views when no commit was made. The project's commit hooks run first and can take long, so they are
	// looked at once more before a command that puts them back is given.
	left := func() string {
		now, err := storyTransitionHeld(w, wt, views)
		if others := storyTransitionOthers(views, had, now, derived); err != nil || len(others) > 0 {
			return storyTransitionMixed(wt, views, others, wrote, err)
		}
		return "the views are changed: " + undo
	}
	commit := storyTransitionGitCmd(wt, append([]string{"commit", "--only", "-q", "-m", storyTransitionSyncSubject + call.Story, "--"}, wrote...)...)
	commit.Stderr = w.Stderr // what the project's commit hooks print goes to the caller as it comes
	over := whenCut(w, func(w base.World) {
		storyTransitionFailed(w, StoryTransitionFailedCommit, "ended by a signal while committing the view files in %s; no snapshot row written; if that commit was not made, the views are changed; %s", wt, storyTransitionLook(wt, views))
	})
	out = w.Run(commit)
	over()
	if out.Err != nil {
		return storyTransitionFailed(w, StoryTransitionFailedCommit, "the commit of the view files in %s was not run%s; no snapshot row written; %s", wt, base.ShownName(base.GitSaid(out)), left()), false
	}
	if out.Exit != 0 {
		return storyTransitionFailed(w, StoryTransitionFailedCommit, "committing the view files in %s failed; no snapshot row written; %s", wt, left()), false
	}
	return res, true
}

// storyRefuse prints why a verb of this unit gives no answer, on one line, and is exit 2.
func storyRefuse(w base.World, format string, a ...any) base.Result {
	return base.Refuse(w, format, storyShown(a)...)
}
