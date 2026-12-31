package state

import (
	"cmp"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"

	"ai-dlc/internal/base"
)

// StoryIntegrateVerb merges a sprint's story branches and proves the sprint tree.
const StoryIntegrateVerb = "story integrate"

func init() {
	base.Register(base.Verb{
		Name:  StoryIntegrateVerb,
		Usage: "[--onto <ref>] [--base <ref>] [--append-only <p>]... [--story-file <p>]... [--registry <p>] [--suite <cmd> --suite-summary <p>] [--sprint <n>] [<story-branch>...]",
		Run:   StoryIntegrate,
	})
}

// storyIntegrateRun is one run of the verb.
type storyIntegrateRun struct {
	w        base.World
	a        storyIntegrateArgs
	top      string // the top of the tree the caller stands in: every relative path is taken from it
	base     string // the commit --base names, before the first merge
	onRef    string // the branch the run works on, by its full name, "" for a detached HEAD
	head     string // the commit HEAD names there, after each merge of the run
	findings int
	tests    int
	silence  int         // seconds the suite may write nothing
	sprint   string      // the sprint's number, for the entry of an admission that is given up; "" for none
	moved    []string    // the submodules the merges moved, whose checkouts git leaves where they were
	opened   atomic.Bool // the summary holds this run's own text; read by an exit function
}

// StoryIntegrate merges each story branch into the checked-out sprint branch, then checks the append-only
// logs, the story files and the test registry, and runs the suite. It prints one line per finding and the
// RESULT line last. A conflict is aborted and reported, and the run goes on.
func StoryIntegrate(w base.World, args []string) base.Result {
	a, why := storyIntegrateParse(args)
	if why != "" {
		return storyRefuse(w, "%s: %s", StoryIntegrateVerb, why)
	}
	w, err := base.OwnGitWorld(w, w.Cwd)
	if err != nil {
		return storyRefuse(w, "%s: %v; nothing was merged", StoryIntegrateVerb, err)
	}
	r := &storyIntegrateRun{w: w, a: a, sprint: a.Sprint}
	if a.Suite != "" {
		if r.silence, why = storyIntegrateSilence(w.Env(StoryIntegrateSilenceEnv)); why != "" {
			return storyRefuse(w, "%s: %s; nothing was merged", StoryIntegrateVerb, why)
		}
	}
	for _, step := range []func() error{r.ready, r.strategy, r.unfinished, r.merges, r.logs, r.records, r.registry, r.suite} {
		if err := step(); err != nil {
			return storyRefuse(w, "%s: %v", StoryIntegrateVerb, err)
		}
	}
	examined := storyIntegrateExamined(a, r.tests)
	line, exit := storyIntegrateResult(r.findings, examined)
	fmt.Fprintln(w.Stdout, line)
	return base.Result{Exit: exit, Values: map[string]string{
		StoryIntegrateFindingsKey: strconv.Itoa(r.findings),
		StoryIntegrateExaminedKey: examined,
	}}
}

func (r *storyIntegrateRun) note(line string) { fmt.Fprintln(r.w.Stdout, line) }

func (r *storyIntegrateRun) finding(line string) {
	r.note(line)
	r.findings++
}

// at is a path the caller gave, taken from the top of the tree and otherwise as written.
func (r *storyIntegrateRun) at(p string) string {
	if strings.HasPrefix(p, "/") {
		return p
	}
	return r.top + "/" + p
}

// storyIntegrateGit runs git in dir and gives back what it printed, one line end taken off, and its exit.
func storyIntegrateGit(w base.World, dir string, args ...string) (string, int, error) {
	out := base.Git(w, dir, args...)
	if out.Err != nil {
		return "", -1, fmt.Errorf("git did not run: %w", out.Err)
	}
	return strings.TrimSuffix(string(out.Stdout), "\n"), out.Exit, nil
}

// storyIntegrateAsk puts a question to git that it answers with exit 0 or, for no, 1. Any other exit is no answer.
func storyIntegrateAsk(w base.World, dir string, args ...string) (got string, yes bool, err error) {
	out := base.Git(w, dir, args...)
	if out.Err != nil {
		return "", false, fmt.Errorf("git did not run: %w", out.Err)
	}
	if out.Exit != 0 && out.Exit != 1 {
		return "", false, fmt.Errorf("git %s: exit %d: %s", strings.Join(args, " "), out.Exit, strings.TrimRight(string(out.Stderr), "\n"))
	}
	if out.Exit == 1 {
		return "", false, nil
	}
	return strings.TrimSuffix(string(out.Stdout), "\n"), true, nil
}

// storyIntegrateThere is what a look at a path (Stat or Lstat) found; there is false only when nothing has the name or a file
// stands where the path has a directory. A look that failed otherwise is an error.
func storyIntegrateThere(look func(string) (base.Info, error), path string) (st base.Info, there bool, err error) {
	st, err = look(path)
	if err == nil {
		return st, true, nil
	}
	if base.NothingThere(err) {
		return st, false, nil
	}
	return st, false, err
}

// must runs a git command in the tree whose failure ends the run.
func (r *storyIntegrateRun) must(args ...string) (string, error) {
	return storyIntegrateMust(r.w, r.top, args...)
}

func storyIntegrateMust(w base.World, dir string, args ...string) (string, error) {
	out := base.Git(w, dir, args...)
	if out.Err != nil {
		return "", fmt.Errorf("git did not run: %w", out.Err)
	}
	if out.Exit != 0 {
		return "", fmt.Errorf("git %s: exit %d: %s", args[0], out.Exit, strings.TrimRight(string(out.Stderr), "\n"))
	}
	return string(out.Stdout), nil
}

// commit is the commit a name stands for, "" when it names none.
func (r *storyIntegrateRun) commit(name string) (string, error) {
	if strings.HasPrefix(name, "-") {
		return "", nil
	}
	sha, yes, err := storyIntegrateAsk(r.w, r.top, "rev-parse", "--verify", "--quiet", name+"^{commit}")
	if err != nil {
		return "", err
	}
	if !yes || !storyIntegrateSha(sha) {
		return "", r.readable(name)
	}
	return sha, nil
}

// readable is an error when a name git finds no commit for is that of an object or a ref git cannot read: git says no
// to both alike.
func (r *storyIntegrateRun) readable(name string) error {
	cannot := fmt.Errorf("git cannot read what %s names", name)
	got, yes, err := storyIntegrateAsk(r.w, r.top, "rev-parse", "--verify", "--quiet", name)
	if err != nil {
		return err
	}
	if yes && storyIntegrateSha(got) {
		if _, yes, err = storyIntegrateAsk(r.w, r.top, "rev-parse", "--verify", "--quiet", got+"^{}"); err == nil && !yes {
			err = cannot
		}
		return err
	}
	for _, ref := range storyIntegrateRefs(name) {
		exit, err := r.ref(ref)
		if err != nil {
			return err
		}
		if exit == 2 {
			continue
		}
		over := storyIntegratePrefixes(ref)
		for _, above := range over[:len(over)-1] { // a ref of that name leaves no place for one below it
			at, err := r.ref(above)
			if err != nil {
				return err
			}
			if at == 0 {
				exit = 2
			}
		}
		if exit != 2 {
			return cannot
		}
	}
	return nil
}

// ref is git's exit when asked for a ref by its full name: 0 it is there, 2 it is not, any other it could not look.
func (r *storyIntegrateRun) ref(full string) (int, error) {
	_, exit, err := storyIntegrateGit(r.w, r.top, "show-ref", "--exists", full)
	return exit, err
}

// ready refuses, before anything is changed, a tree the run cannot work in.
func (r *storyIntegrateRun) ready() error {
	top, exit, err := storyIntegrateGit(r.w, r.w.Cwd, "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	if exit != 0 || !strings.HasPrefix(top, "/") {
		return errors.New("not a git tree")
	}
	r.top = top
	head, err := r.commit("HEAD")
	if err != nil {
		return err
	}
	if head == "" {
		return errors.New("HEAD names no commit")
	}
	r.head = head
	if r.onRef, _, err = storyIntegrateAsk(r.w, r.top, "symbolic-ref", "--quiet", "HEAD"); err != nil {
		return err
	}
	if r.a.Base != "" {
		if r.base, err = r.commit(r.a.Base); err != nil {
			return err
		}
		if r.base == "" {
			return fmt.Errorf("--base %s names no commit", r.a.Base)
		}
	}
	if r.a.Onto != "" {
		if err := r.onto(head); err != nil {
			return err
		}
	}
	if err := storyIntegrateSettled(r.w, r.top, nil); err != nil {
		return err
	}
	if r.a.Registry != "" { // one that cannot be read now is answered for after the merges
		if text, there, err := r.file(r.a.Registry); err == nil && there && !storyIntegrateIsText(text) {
			return r.notText()
		}
	}
	if r.a.Summary != "" {
		st, there, err := storyIntegrateThere(r.w.FS.Stat, r.at(r.a.Summary))
		if err != nil {
			return fmt.Errorf("--suite-summary %s cannot be looked at: %w", base.ShownName(r.a.Summary), err)
		}
		if there && !st.IsRegular || strings.HasSuffix(r.a.Summary, "/") {
			return fmt.Errorf("--suite-summary %s is not a plain file", base.ShownName(r.a.Summary))
		}
	}
	return nil
}

// onto refuses a tree that is not the one --onto names.
func (r *storyIntegrateRun) onto(head string) error {
	sha, err := r.commit(r.a.Onto)
	if err != nil {
		return err
	}
	ask := func(args ...string) (got string) {
		if err == nil {
			got, _, err = storyIntegrateAsk(r.w, r.top, args...)
		}
		return got
	}
	short := ask("symbolic-ref", "--quiet", "--short", "HEAD")
	ref := ""
	if sha != "" {
		ref = ask("rev-parse", "--verify", "--quiet", "--symbolic-full-name", r.a.Onto)
	}
	if err != nil {
		return err
	}
	if storyIntegrateOnto(r.a.Onto, short, r.onRef, head, sha, ref) {
		return nil
	}
	if short == "" {
		short = "detached"
	}
	return fmt.Errorf("HEAD (%s at %s) is not --onto %s; refusing to merge into the wrong tree", short, head, r.a.Onto)
}

// logs finds every line of an append-only log that the base holds and HEAD does not.
func (r *storyIntegrateRun) logs() error {
	for _, p := range r.a.Logs {
		was, there, err := r.blob(r.base, p)
		if err != nil {
			return err
		}
		if !there {
			r.note(StoryIntegrateAbsentAtBase + " " + base.ShownName(p))
			continue
		}
		is, _, err := r.blob("HEAD", p)
		if err != nil {
			return err
		}
		for _, l := range storyIntegrateLost(was, is) {
			r.finding(StoryIntegrateLostLine + " " + base.ShownName(p) + " " + l)
		}
	}
	return nil
}

// blob is a file's text in a commit; there is false when the commit has no such path. To git's quiet look-up a
// directory on the way that cannot be read is a no too, so a no is asked for again in a way that tells the two apart.
func (r *storyIntegrateRun) blob(commit, p string) (text string, there bool, err error) {
	sha, exit, err := storyIntegrateGit(r.w, r.top, "rev-parse", "--verify", "--quiet", commit+":"+p)
	switch {
	case err != nil:
		return "", false, err
	case exit == 1:
		if got, err := r.must("--literal-pathspecs", "ls-tree", "-z", commit, "--", p); err != nil || got != "" {
			return "", false, fmt.Errorf("git cannot look up %s in %s: %w", base.ShownName(p), commit, cmp.Or(err, errors.New("its two answers differ")))
		}
		return "", false, nil
	case exit != 0 || !storyIntegrateSha(sha):
		return "", false, fmt.Errorf("git cannot look up %s in %s", base.ShownName(p), commit)
	}
	text, err = r.must("cat-file", "blob", sha)
	if err != nil {
		return "", false, fmt.Errorf("%s in %s: %w", base.ShownName(p), commit, err)
	}
	return text, true, nil
}

// records looks for exactly one record heading in each story file.
func (r *storyIntegrateRun) records() error {
	for _, f := range r.a.Stories {
		text, there, err := r.file(f)
		if err != nil {
			return err
		}
		if !there {
			r.finding(StoryIntegrateNoRecord + " " + base.ShownName(f))
		} else if line := storyIntegrateRecord(f, text); line != "" {
			r.finding(line)
		}
	}
	return nil
}

// file is a file of the working tree; there is false when no plain file has the name.
func (r *storyIntegrateRun) file(p string) (text string, there bool, err error) {
	if st, there, err := storyIntegrateThere(r.w.FS.Stat, r.at(p)); err != nil || !there || !st.IsRegular {
		return "", false, err
	}
	b, err := r.w.FS.ReadFile(r.at(p))
	if err != nil {
		return "", false, err
	}
	return string(b), true, nil
}

func (r *storyIntegrateRun) notText() error {
	return fmt.Errorf("--registry %s is not text: it holds a NUL byte or bytes that are not UTF-8", base.ShownName(r.a.Registry))
}

// registry finds every test file added since the base that the test registry does not name, and a suite
// command that is not the registry's.
func (r *storyIntegrateRun) registry() error {
	if r.a.Registry == "" {
		return nil
	}
	text, there, err := r.file(r.a.Registry)
	if err != nil {
		return err
	}
	if !there {
		r.finding(StoryIntegrateNoRegistry + " " + base.ShownName(r.a.Registry))
	} else if !storyIntegrateIsText(text) {
		return r.notText()
	} else {
		// A renamed test is a new name the registry must hold, so renames are not looked for.
		added, err := r.must("diff", "--name-only", "--no-renames", "--diff-filter=A", r.base, "HEAD", "--")
		if err != nil {
			return err
		}
		tests, missing := storyIntegrateUnregistered(storyIntegrateLines(added), text)
		r.tests = tests
		for _, p := range missing {
			r.finding(StoryIntegrateUnregistered + " " + base.ShownName(p))
		}
	}
	if r.a.Suite != "" && !storyIntegrateNames(r.a.Suite, r.a.Registry) {
		r.finding(StoryIntegrateSuiteNotReg + " " + base.ShownName(r.a.Registry))
	}
	return nil
}
