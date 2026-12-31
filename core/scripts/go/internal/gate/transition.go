package gate

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// transitionOutcome is what a transition came to.
type transitionOutcome struct {
	Exit int
	Plan string        // the plan's path, with Exit 0
	Last string        // the line that follows it, "" for none
	Said []string      // for the caller's error output, whatever the exit
	Ask  transitionAsk // with the directories resolved
}

// Transition runs, in the step files' order, every check one implementation gate prescribes for one story, and
// writes the gate's plan only once all of them have passed.
//
// Exit 0: the plan stands and its path is the first line on Stdout, and Values["plan"]. At gate 3 the last line
// names the rows the lead owes. Exit 1: a check refused; each is on Stderr with its remedy. Exit 2: something
// could not be read or run, or -C is of another repository, and nothing refused. With 1 and 2 no plan stands at the
// path, an older one included; but a command line that does not say which plan is meant (an unknown flag, a missing
// value, a word too many, --pass or --sprint given twice) is exit 2 and touches none.
func Transition(w base.World, args []string) base.Result {
	o := transitionRunGate(w, args)
	for _, l := range o.Said {
		fmt.Fprintln(w.Stderr, l)
	}
	if o.Exit != 0 {
		return base.Result{Exit: o.Exit}
	}
	fmt.Fprintln(w.Stdout, o.Plan)
	if o.Last != "" {
		fmt.Fprintln(w.Stdout, o.Last)
	}
	if o.Ask.Gate == transitionClose {
		transitionAfterClose(w, o.Ask)
	}
	return base.Result{Values: map[string]string{"plan": o.Plan}}
}

// transitionRun is one gate of one story under way.
type transitionRun struct {
	w    base.World // at the project's root
	ask  transitionAsk
	pass int
	path string // the plan's
	tree string // the frozen worktree, a physical path
	sha  string // its HEAD
	plan record.GatePlan
	// captures is the list of the captures the story cites, "" when it could not be made.
	captures string
	// suppressions is the run of the suppression rule with repaired checks set aside; nil with none named.
	suppressions *ruleRun

	refused, cannot int
	said            []string
}

// transitionRunGate runs one gate. It prints nothing.
func transitionRunGate(w base.World, args []string) transitionOutcome {
	stop := func(format string, a ...any) transitionOutcome {
		return transitionOutcome{Exit: 2, Said: []string{TransitionVerb + ": " + fmt.Sprintf(format, a...)}}
	}
	a, named, fault := transitionParse(args)
	if !named {
		return stop("%s\nusage: %s %s", fault, TransitionVerb, transitionUsage)
	}
	t := &transitionRun{w: atRoot(w, w.Root), ask: a}
	fmt.Sscan(a.Pass, &t.pass)
	t.path = record.GatePlanPath(t.w, a.Sprint, a.Index, a.Gate, a.Pass)
	if err := transitionStale(t.w, a.Gate, t.path); err != nil {
		return stop("the plan of an earlier run: %v", err)
	}
	if fault != "" {
		return stop("%s; no plan stands at %s\nusage: %s %s", fault, base.ShownName(t.path), TransitionVerb, transitionUsage)
	}
	if err := t.open(w); err != nil {
		return stop("%v; no plan stands at %s", err, base.ShownName(t.path))
	}
	t.plan = record.GatePlan{Story: a.Index, Gate: a.Gate, Pass: a.Pass, Sha: t.sha, Worktree: t.tree, Manifest: record.GatePlanNone}
	t.plan.Add(record.MergePlanBase, a.Base)
	t.plan.Add(record.MergePlanStoryFile, a.Story)
	map[string]func(){transitionOne: t.one, transitionTwo: t.two, transitionThree: t.three, transitionClose: t.close}[a.Gate]()
	return t.end()
}

// transitionStale takes the plan of an earlier run away, whatever becomes of this one. A gate-3 plan that names a
// nonce is put aside instead, unless one is there at that nonce already.
func transitionStale(w base.World, gate, path string) error {
	_, err := w.FS.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err == nil && gate == transitionThree {
		err = transitionAside(w, path)
	}
	if rerr := w.FS.Remove(path); rerr != nil {
		return fmt.Errorf("%s cannot be removed, and may still stand: %w", base.ShownName(path), rerr)
	}
	return err
}

func transitionAside(w base.World, path string) error {
	there, err := transitionFile(w, path)
	if err != nil || !there {
		return err
	}
	data, err := w.FS.ReadFile(path)
	if err != nil {
		return fmt.Errorf("%s cannot be read, and was removed: %w", base.ShownName(path), err)
	}
	nonce := record.MergePlanGet(data, record.MergePlanNonce)
	if !record.GatePlanAsideNonce(nonce) {
		return nil
	}
	aside := record.GatePlanAsidePath(path, nonce)
	if _, err = w.FS.Lstat(aside); err == nil {
		return nil
	}
	if errors.Is(err, fs.ErrNotExist) {
		err = w.FS.Rename(path, aside)
	}
	if err != nil {
		return fmt.Errorf("%s cannot be put aside, and was removed: %w", base.ShownName(path), err)
	}
	return nil
}

// transitionFile says whether a plain file is there, links followed. Anything else at the name is an error.
func transitionFile(w base.World, path string) (bool, error) {
	if _, err := w.FS.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	st, err := w.FS.Stat(path)
	if err != nil {
		return false, fmt.Errorf("%s cannot be looked at: %w", base.ShownName(path), err)
	}
	if !st.IsRegular {
		return false, fmt.Errorf("%s is no plain file", base.ShownName(path))
	}
	return true, nil
}

// open finds the worktree, its frozen commit and the transcripts, and holds that the worktree is one of the project's
// own repository. from is where the caller stands: a relative path starts there.
func (t *transitionRun) open(from base.World) (err error) {
	dir := func(flag, given string) (string, error) {
		at, err := base.PhysicalPath(from.FS, from.Cwd, given)
		if err != nil {
			return "", fmt.Errorf("%s %s does not resolve: %w", flag, base.ShownName(given), err)
		}
		if st, err := t.w.FS.Stat(at); err != nil || !st.IsDir {
			return "", fmt.Errorf("%s %s is not a directory", flag, base.ShownName(given))
		}
		return at, nil
	}
	if t.tree, err = dir("-C", t.ask.Worktree); err != nil {
		return err
	}
	if t.ask.Transcripts != "" {
		if t.ask.Transcripts, err = dir("--transcript-dir", t.ask.Transcripts); err != nil {
			return err
		}
	}
	top := t.git("rev-parse", "--path-format=absolute", "--show-toplevel", "--git-common-dir")
	if top.Err != nil || top.Exit != 0 {
		return fmt.Errorf("-C %s is in no worktree of a git repository", base.ShownName(t.tree))
	}
	said := strings.Split(strings.TrimSuffix(string(top.Stdout), "\n"), "\n")
	if len(said) != 2 {
		return fmt.Errorf("-C %s: git's answer is not one line for the worktree and one for its repository: a path with a line end cannot be told from two", base.ShownName(t.tree))
	}
	if same, err := t.w.FS.SameFile(said[0], t.tree); err != nil || !same {
		return fmt.Errorf("-C %s is not the top of its worktree", base.ShownName(t.tree))
	}
	if _, err = base.OwnGitDir(t.w, t.tree); err != nil {
		return err
	}
	own, err := record.GitCommonDir(t.w, t.w.Root)
	if err != nil {
		return fmt.Errorf("the repository of the project %s: %w", base.ShownName(t.w.Root), err)
	}
	if same, err := t.w.FS.SameFile(said[1], own); err != nil {
		return fmt.Errorf("-C %s: its repository %s cannot be compared with the project's, %s: %w", base.ShownName(t.tree), base.ShownName(said[1]), base.ShownName(own), err)
	} else if !same {
		return fmt.Errorf("-C %s is of another repository, %s, and the project's is %s: pass the story's worktree of this project", base.ShownName(t.tree), base.ShownName(said[1]), base.ShownName(own))
	}
	t.w = base.GitWorld(t.w) // the GIT_DIR taken is the story's, and a row asks about the project
	var there bool
	if t.sha, there, err = t.commit("HEAD"); err == nil && !there {
		err = fmt.Errorf("git names no HEAD commit in %s", base.ShownName(t.tree))
	}
	return err
}

// refuse records a check that refused, and what mends it; cannotRun one that gave no answer.
func (t *transitionRun) refuse(check, remedy, format string, a ...any) {
	t.refused++
	t.tell("REFUSED", check, remedy, fmt.Sprintf(format, a...))
}

func (t *transitionRun) cannotRun(check, remedy, format string, a ...any) {
	t.cannot++
	t.tell("COULD NOT RUN", check, remedy, fmt.Sprintf(format, a...))
}

// fail is refuse for a rule that ended with exit 1, and cannotRun for any other end.
func (t *transitionRun) fail(exit int, check, remedy, format string, a ...any) {
	if exit == 1 {
		t.refuse(check, remedy, format, a...)
	} else {
		t.cannotRun(check, remedy, format, a...)
	}
}

func (t *transitionRun) tell(word, check, remedy, detail string) {
	t.said = append(t.said, fmt.Sprintf("%s: %s %s: %s\n  remedy: %s", TransitionVerb, word, check, detail, remedy))
}

// stopped says whether a check so far did not pass: no plan is written then.
func (t *transitionRun) stopped() bool { return t.refused+t.cannot > 0 }

// again is this same command, to be run once more.
func (t *transitionRun) again() string {
	pass := ""
	if t.pass > 1 {
		pass = t.ask.Pass
	}
	return "re-run " + transitionNextLine(t.ask, t.ask.Gate, pass, t.tree)
}

// log puts a line for the gate log into the plan.
func (t *transitionRun) log(format string, a ...any) {
	t.plan.Add(record.LookPlanGateLog, oneLine(fmt.Sprintf(format, a...)))
}

// end writes the plan, as the last thing a transition does, when every check passed.
func (t *transitionRun) end() transitionOutcome {
	o := transitionOutcome{Said: t.said}
	if !t.stopped() {
		if err := record.GatePlanWrite(t.w, t.path, t.ask.Sprint, t.plan); err != nil {
			t.cannotRun("plan", "mend what it names, then "+t.again(), "the plan cannot be written: %v", err)
			o.Said = t.said
		}
	}
	if t.stopped() {
		o.Exit = 2
		if t.refused > 0 {
			o.Exit = 1
		}
		o.Said = append(o.Said, fmt.Sprintf("%s: %d refusal(s), %d check(s) that could not run; no plan written (%s)", TransitionVerb, t.refused, t.cannot, base.ShownName(t.path)))
		return o
	}
	o.Plan, o.Ask = t.path, t.ask
	if t.ask.Gate == transitionThree {
		o.Last = transitionOwed(t.plan.Nonce, t.plan.LeadRows)
	}
	return o
}

// transitionOwed is the line that names the rows the lead records at a nonce.
func transitionOwed(nonce, rows string) string {
	line := "lead rows owed at " + nonce + ": " + rows
	if rows == record.GatePlanNone {
		return line
	}
	return line + " -- record each: " + Command(record.CheckpointPutVerb, "--nonce", nonce, "<id>", "<PASS|FAIL|SKIP>", "<note; a SKIP cites the path:line of its clause>")
}

// transitionGit runs git in dir, blind to a repository the caller's environment names, to replaced objects and to
// grafts.
func transitionGit(w base.World, dir string, stdin []byte, args ...string) base.Out {
	return w.Run(base.Cmd{
		Dir:   dir,
		Argv:  append([]string{"git", "--no-replace-objects", "--literal-pathspecs", "-c", "log.showSignature=false"}, args...),
		Stdin: stdin,
		Env:   []string{"GIT_GRAFT_FILE=/dev/null/ai-dlc-no-grafts"},
		Unset: base.GitVars(),
	})
}

func (t *transitionRun) git(args ...string) base.Out { return transitionGit(t.w, t.tree, nil, args...) }

// commit is the whole name of the commit a ref names in the worktree. there is false when git says it names none;
// any other end of git is an error.
func (t *transitionRun) commit(ref string) (sha string, there bool, err error) {
	out := t.git("rev-parse", "-q", "--verify", ref+"^{commit}")
	sha = strings.TrimSuffix(string(out.Stdout), "\n")
	switch {
	case out.Err == nil && out.Exit == 0 && transitionHex.MatchString(sha):
		return sha, true, nil
	case out.Err == nil && out.Exit == 1:
		return "", false, nil
	}
	return "", false, fmt.Errorf("git could not say which commit %s is in %s%s", ref, base.ShownName(t.tree), transitionGitSaid(out))
}

// ancestor says whether commit a is b or in its history. Any end of git but yes and no is an error.
func (t *transitionRun) ancestor(a, b string) (bool, error) {
	out := t.git("merge-base", "--is-ancestor", a, b)
	if out.Err == nil && (out.Exit == 0 || out.Exit == 1) {
		return out.Exit == 0, nil
	}
	return false, fmt.Errorf("git gave no yes or no on whether %s is in the history of %s in %s%s", a, b, base.ShownName(t.tree), transitionGitSaid(out))
}

func transitionGitSaid(out base.Out) string {
	if out.Err != nil {
		return ": " + oneLine(out.Err.Error())
	}
	first, _, _ := strings.Cut(string(out.Stderr), "\n")
	return fmt.Sprintf(" (exit %d) %s", out.Exit, oneLine(first))
}

// transitionShort is a commit's name as a message shows it.
func transitionShort(sha string) string { return clip(sha, 12) }
