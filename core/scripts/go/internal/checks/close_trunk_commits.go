package checks

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"sync"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

const closeTrunkRootName = "AI_DLC_PROJECT_ROOT"

func closeTrunkOK(o base.Out) bool { return o.Err == nil && o.Exit == 0 }

func closeTrunkLine(o base.Out) string { return strings.TrimRight(string(o.Stdout), "\n") }

// closeTrunkRead reads a file that may not be there. A path that is there and is no file to read is an error.
func closeTrunkRead(w base.World, path string) (text string, there bool, err error) {
	in, err := w.FS.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", true, err
	}
	if !in.IsRegular {
		return "", true, fmt.Errorf("%s is not a file", base.ShownName(path))
	}
	b, err := w.FS.ReadFile(path)
	return string(b), true, err
}

// CloseTrunkCommits re-runs, for every first-parent commit of the trunk after the genesis, what the
// project's class file says a commit of its class owes, on that commit's own tree, and records how far it
// got.
func CloseTrunkCommits(w base.World, args []string) base.Result {
	if !closeTrunkArgsOK(args) {
		return base.Usage(w, CloseTrunkCommitsVerb)
	}
	die := func(f string, a ...any) base.Result {
		return checksRefuse(w, "audit-trunk: "+f, a...)
	}
	worklist := func(f string, a ...any) base.Result {
		checksSay(w.Stdout, "AUDIT-TRUNK: WORKLIST -- EXAMINED NOTHING -- "+f, a...)
		return base.Result{Status: "SKIP", Reason: "empty", Values: map[string]string{"outcome": closeTrunkWorklist}}
	}

	// Both are asked once for the audit. The project's own lines, which run for each commit in a tree of its own, end them when
	// they move the root's git directory: the questions for the next commit then fail, and the audit ends with exit 2. After the
	// last commit nothing is asked, and the audit ends with what it judged. No git after this one gets the caller's GIT_DIR.
	// The exit function asks nothing: it names the worktree it takes away by path.
	if _, err := base.OwnGitDir(w, w.Root); err != nil {
		return die("there is no trunk to audit: %v", err)
	}
	top := closeGit(w, w.Root, "rev-parse", "--show-toplevel")
	if !closeTrunkOK(top) {
		return die("%s is not a git repository, so there is no trunk to audit.", base.ShownName(w.Root))
	}
	if same, err := w.FS.SameFile(closeTrunkLine(top), w.Root); err != nil || !same {
		return die("the project root %s is not the top of its git checkout (%s), so a commit's paths cannot be read against it.", base.ShownName(w.Root), base.ShownName(closeTrunkLine(top)))
	}

	contract, found := "", ""
	for _, c := range []string{".claude/skills/ai-dlc/layer-contract.yaml", "core/skills/ai-dlc/layer-contract.yaml"} {
		text, there, err := closeTrunkRead(w, w.Root+"/"+c)
		if err != nil {
			return die("the layer contract %s cannot be read: %v", c, err)
		}
		if there {
			contract, found = text, c
			break
		}
	}
	if found == "" {
		return die("no layer-contract.yaml in either layout. The class file's place is declared there and nowhere else, so this run has nothing to read, which is not the same answer as a clean trunk.")
	}
	rel := closeTrunkClassFile(contract)
	if rel == "" {
		return worklist("%s declares no '%s', so this project's contract predates the trunk audit. Nothing was audited and nothing is wrong; the next pull ships the declaration.", found, closeTrunkContractKey)
	}
	text, there, err := closeTrunkRead(w, w.Root+"/"+rel)
	if err != nil {
		return die("the class file %s cannot be read: %v", base.ShownName(rel), err)
	}
	shown := base.ShownName(rel)
	if !there {
		return worklist("%s: no PR-class taxonomy has been scaffolded, so this project has not declared what its trunk classes are or what each owes. Nothing was audited: that is a worklist item, not a clean trunk.", shown)
	}
	tax := closeTrunkTaxonomyOf(text)
	if !tax.Block {
		return worklist("%s: carries no taxonomy block at all, not even the literal 'none'. State 'none' if this project declares no classes, or write one stanza per class. Nothing was audited.", shown)
	}
	if tax.None {
		return worklist("%s declares 'none', so this project recognises no trunk classes yet and the audit has nothing to resolve commits against. That is a complete answer and it is not a clean trunk: declare the classes to start auditing.", shown)
	}
	for _, e := range tax.Errs {
		fmt.Fprintf(w.Stderr, "ERROR  %s: %s\n", shown, base.ShownLine(e))
	}
	for _, u := range tax.Unusable {
		fmt.Fprintf(w.Stderr, "audit-trunk: %s: %s\n", shown, base.ShownLine(u))
	}
	if len(tax.Errs) > 0 {
		fmt.Fprintf(w.Stderr, "AUDIT-TRUNK: declared=%d decl_errors=%d -- the taxonomy is malformed, so NOTHING was audited. A malformed taxonomy is not an empty one.\n", len(tax.Classes), len(tax.Errs))
		return base.Result{Exit: 1, Values: map[string]string{"outcome": closeTrunkBadTaxonomy}}
	}
	if len(tax.Unusable) > 0 {
		return base.Result{Exit: 2}
	}

	mark, err := record.CloseWatermarkRead(w)
	if err != nil && len(args) == 0 {
		return die("the watermark %s cannot be read: %v", base.ShownName(record.CloseWatermarkPath(w)), err)
	}
	name := closeTrunkGenesis(args, mark)
	if name == "" {
		return die("no genesis commit. Pass one as an argument, or record one in %s. The whole of history is never the default: the first old commit that predates a validator would read as a finding.", record.CloseWatermarkPath(w))
	}
	commit := func(ref string) string {
		if o := closeGit(w, w.Root, "rev-parse", "--verify", "-q", ref+"^{commit}"); closeTrunkOK(o) && closeTrunkIsSha(closeTrunkLine(o)) {
			return closeTrunkLine(o)
		}
		return ""
	}
	genesis := commit(name)
	if genesis == "" {
		return die("genesis '%s' does not resolve to a commit in this repository.", name)
	}
	trunk := closeTrunk(w)
	head := commit(trunk)
	if head == "" {
		return die("trunk '%s' does not resolve to a commit here. Set AI_DLC_TRUNK if this project's trunk is not '%s'.", trunk, trunk)
	}
	// Every first-parent commit, not the merges alone: a direct push to the trunk is neither a merge nor a
	// squash subject.
	o := closeGit(w, w.Root, "rev-list", "--first-parent", "--reverse", genesis+".."+head)
	shas, ok := closeTrunkShas(string(o.Stdout))
	if !closeTrunkOK(o) || !ok {
		return die("the commits of %s..%s cannot be listed: %s", genesis, trunk, closeTrunkFirstLine(string(o.Stderr)))
	}
	tally := closeTrunkTally{Of: len(shas)}
	if len(shas) == 0 {
		count := closeGit(w, w.Root, "rev-list", "--count", head)
		if !closeTrunkOK(count) {
			return die("the commits of %s cannot be counted: %s", trunk, closeTrunkFirstLine(string(count.Stderr)))
		}
		n := closeTrunkLine(count)
		checksSay(w.Stdout, "AUDIT-TRUNK: audited=0 clean=0 findings=0 not-judged=0 range=%s..%s (empty; control: the trunk holds %s commit(s), so the enumeration ran)\n", genesis, trunk, n)
		return base.Result{Values: tally.values()}
	}

	tree, err := closeTrunkTreeNew(w)
	if err != nil {
		return die("%s", base.ShownName(err.Error())) // it can carry git's words, and a path
	}
	for _, sha := range shas {
		stop, err := closeTrunkOne(w, tree, tax.Classes, sha, &tally)
		if err != nil {
			gone := tree.close(w)
			said := base.ShownName(err.Error())
			var refused closeTrunkRefused
			if errors.As(err, &refused) {
				// Not a finding and not a setup error: nothing was judged, and the watermark stays where it was.
				said += ". The audit stopped there, nothing was recorded and the watermark is unchanged. " + refused.remedy() + "."
			}
			var res base.Result
			if gone {
				res = die("%s: %s", sha, said)
			} else {
				res = die("%s: %s -- and the temporary directory %s could not be taken away; remove it by hand.", sha, said, base.ShownName(tree.dir))
			}
			if refused.line != "" {
				res.Values = map[string]string{"outcome": closeTrunkNotAdmitted,
					closeTrunkRefusalValue: base.ShownName(refused.Error()), closeTrunkRemedyValue: refused.remedy()}
			}
			return res
		}
		if stop {
			break
		}
	}
	if !tree.close(w) {
		return die("the temporary directory %s could not be taken away; remove it by hand. Nothing was recorded.", base.ShownName(tree.dir))
	}
	if sha := tally.mark(); sha != "" {
		if _, err := record.CloseWatermarkWrite(w, sha); err != nil {
			fmt.Fprintf(w.Stderr, "audit-trunk: the watermark %s was not written: %v. The next audit starts where this one did.\n", base.ShownName(record.CloseWatermarkPath(w)), err)
		}
	}
	fmt.Fprintln(w.Stdout, tally.summary(len(tax.Classes), genesis))
	return base.Result{Exit: tally.exit(), Values: tally.values()}
}

// closeTrunkOne audits one commit and prints its line. An error is a commit that could not be read, or a
// worktree that could not be taken away.
func closeTrunkOne(w base.World, tree *closeTrunkTree, classes []closeTrunkClass, sha string, tally *closeTrunkTally) (stop bool, err error) {
	paths, added, err := closeTrunkChange(w, sha)
	if err != nil {
		return false, err
	}
	say := func(class string, whys []string, ours bool, marker, shellFile string) bool {
		v := closeTrunkJudge(whys, ours, marker)
		fmt.Fprintln(w.Stdout, closeTrunkCommitLine(sha, class, v, whys, marker, shellFile))
		return tally.add(sha, v, ours, marker, shellFile)
	}
	i, cannot := closeTrunkResolve(classes, paths, added)
	if cannot != "" {
		return false, errors.New(cannot)
	}
	if i < 0 {
		return say("UNRESOLVED", []string{"matches no declared class, so nothing states what it owed and nothing could be re-run. An unclassifiable change on the trunk is a finding, not a skip -- either it belongs to a class you have not declared, or it is the merge this audit exists to surface"}, false, "", ""), nil
	}
	class := classes[i].Name
	ours, theirs := closeTrunkSplit(classes[i].Validators)
	marker, shellFile := "", ""
	if len(ours) > 0 {
		o := closeGit(w, w.Root, append([]string{"ls-tree", "--full-tree", "-z", sha, "--"}, append(closeTrunkEntryFiles(), closeTrunkShellFiles()...)...)...)
		if !closeTrunkOK(o) {
			return false, fmt.Errorf("its tree cannot be listed: %s", closeTrunkFirstLine(string(o.Stderr)))
		}
		marker, shellFile = closeTrunkMarker(closeTrunkBlobs(string(o.Stdout)))
	}
	lines := closeTrunkOwed(classes[i].Validators, marker)
	if len(ours) > 0 && marker != closeTrunkTreeJudge && len(theirs) == 0 {
		return say(class, nil, true, marker, shellFile), nil
	}
	lines, whys, cannot := closeTrunkFill(classes[i], lines, paths)
	if cannot != "" {
		return false, errors.New(cannot)
	}
	if len(whys) > 0 {
		return say(class, whys, len(ours) > 0, marker, shellFile), nil
	}
	at, why, made := tree.add(sha)
	if !made {
		return false, fmt.Errorf("its tree cannot be checked out into a worktree, so nothing was re-run against it: %s", why)
	}
	for _, l := range lines {
		if closeTrunkOurs(l) {
			why = closeTrunkInProcess(w, at, l)
		} else if why, err = closeTrunkTheirs(w, at, l); err != nil {
			return false, err
		}
		if why != "" {
			whys = append(whys, why)
		}
	}
	if !tree.remove(w) {
		return false, fmt.Errorf("its worktree %s could not be taken away; remove it by hand", base.ShownName(at))
	}
	return say(class, whys, len(ours) > 0, marker, shellFile), nil
}

// closeTrunkChange is a commit's changed paths and added lines against its first parent; a commit with no
// parent is compared with nothing.
func closeTrunkChange(w base.World, sha string) (paths, added []string, err error) {
	against := []string{"diff", sha + "^1", sha}
	parent := closeGit(w, w.Root, "rev-parse", "--verify", "-q", sha+"^1")
	if parent.Err != nil {
		return nil, nil, parent.Err
	}
	if parent.Exit > 1 {
		return nil, nil, fmt.Errorf("its parent cannot be asked for: %s", closeTrunkFirstLine(string(parent.Stderr)))
	}
	if parent.Exit == 1 {
		against = []string{"show", "--format=", sha}
	}
	names := closeGit(w, w.Root, append(append([]string{}, against...), "--name-only", "--")...)
	diff := closeGit(w, w.Root, append(append([]string{}, against...), "--")...)
	for _, o := range []base.Out{names, diff} {
		if !closeTrunkOK(o) {
			return nil, nil, fmt.Errorf("its change cannot be read: %s", closeTrunkFirstLine(string(o.Stderr)))
		}
	}
	return record.CloseTextLines(string(names.Stdout)), closeTrunkAdded(string(diff.Stdout)), nil
}

// closeTrunkRefused is a project's line the box's suite queue did not admit, so that it was not run.
type closeTrunkRefused struct {
	line string
	ans  record.SuiteAnswer
}

func (e closeTrunkRefused) Error() string {
	return fmt.Sprintf("%s, so the line '%s' was not run", e.ans.Reason, e.line)
}

// remedy is what gets the line run.
func (e closeTrunkRefused) remedy() string {
	if e.ans.Outcome == record.SuiteRefused {
		return "Run it again"
	}
	return "Fix what is named and run it again"
}

// closeTrunkTheirs runs one of the project's own lines in the commit's tree. Its input is empty: a line that
// reads its input cannot take the lines after it. Both streams are read as one, so the first line is the first
// written. An error is a line that could not be run at all.
//
// With an admission probe declared each line waits its turn in the box's suite queue, in this process, and runs
// with the lock held, marked as admitted and with no probe of its own: an engine that does not know the mark
// would else wait for its parent's lock. What a child it left writes after it has ended is then read for a short
// grace only, so that the child cannot hold the lock. With none declared a line that leaves a process is read until
// that has closed its output.
func closeTrunkTheirs(w base.World, tree, line string) (why string, err error) {
	if f := closeTrunkFile(line); f != "" {
		look := &closeLook{w: w}
		if there := look.isFile(tree + "/" + f); look.err != nil {
			return "", look.err
		} else if !there {
			return closeTrunkAbsent(f), nil
		}
	}
	var said bytes.Buffer
	cmd := base.Cmd{Argv: []string{"bash", "-c", line}, Dir: tree, Stdin: []byte{}, ToOutputEnd: true, Stdout: &said, Stderr: &said, Group: base.GroupSharedINT,
		Unset: append([]string{closeTrunkRootName}, closeGitUnset...)}
	if w.Env(record.SuiteAdmittedEnv) != "" {
		cmd.Unset = append(cmd.Unset, record.SuiteProbeEnv)
	}
	var o base.Out
	if record.SuiteProbeDeclared(w) == "" {
		o = w.Run(cmd)
	} else {
		cmd.ToOutputEnd, cmd.Outlast = false, true
		cmd.Env = []string{record.SuiteAdmittedEnv + "=1"}
		cmd.Unset = append(cmd.Unset, record.SuiteProbeEnv)
		ans := record.SuiteQueued(w, CloseTrunkCommitsVerb, true, func() { o = w.Run(cmd) })
		if ans.Outcome != record.SuiteRan {
			return "", closeTrunkRefused{line, ans}
		}
	}
	if o.Err != nil {
		return "", fmt.Errorf("%s could not be run: %v", line, o.Err)
	}
	if o.Exit != 0 {
		return closeTrunkFailed(line, closeTrunkFirstLine(said.String())), nil
	}
	return "", nil
}

// closeTrunkInProcess runs one of this program's own lines as its verb, in this process, on a World whose
// project is the commit's tree. As for a line of the project's own, no name of base.GitVars reaches it:
// a GIT_DIR that is the project's own is another repository to a verb that judges the commit's tree.
func closeTrunkInProcess(w base.World, tree, line string) (why string) {
	name, args, why := closeTrunkVerbOf(base.Names(), line)
	if why != "" {
		return why
	}
	at := closeWorldAt(w, tree)
	env, run := at.Env, at.Run
	at.Stdin = bytes.NewReader(nil)
	at.Env = func(n string) string {
		if n == closeTrunkRootName || slices.Contains(closeGitUnset, n) {
			return ""
		}
		return env(n)
	}
	at.HasEnv = nil // Env alone says what is there
	at.Run = func(c base.Cmd) base.Out {
		c.Unset = append(append(append([]string{}, c.Unset...), closeTrunkRootName), closeGitUnset...)
		return run(c)
	}
	res := base.Call(at, name, args...)
	if res.Exit == 0 {
		return ""
	}
	found := ""
	if len(res.Findings) > 0 {
		found = base.FindingLine(res.Findings[0])
	}
	return closeTrunkFailed(line, closeTrunkFirstLine(string(res.Printed), found, string(res.PrintedErr)))
}

// closeTrunkTree is the one temporary worktree an audit has at a time, in a directory of its own outside the
// project: a validator that looks above its tree, or leaves out what is under a git directory, meets nothing
// of the caller's checkout.
type closeTrunkTree struct {
	w    base.World
	dir  string
	n    int
	mu   sync.Mutex
	path string // the worktree that is there or is being made; "" for none
}

func closeTrunkTreeNew(w base.World) (*closeTrunkTree, error) {
	common, err := record.GitCommonDir(w, w.Root)
	if err != nil {
		return nil, fmt.Errorf("git's own directory cannot be found: %v", err)
	}
	tmp := closeAbs(w, w.Env("TMPDIR"))
	if tmp == "" {
		tmp = "/tmp"
	}
	o := w.Run(base.Cmd{Argv: []string{"mktemp", "-d", tmp + "/" + closeTrunkTemp + "XXXXXX"}, Dir: w.Root})
	made := closeTrunkLine(o)
	if !closeTrunkOK(o) || !closeTrunkTempOK(made) {
		return nil, fmt.Errorf("no temporary directory could be made under %s: %s", base.ShownName(tmp), closeTrunkFirstLine(string(o.Stderr)))
	}
	dir, err := base.PhysicalPath(w.FS, w.Root, made)
	if err == nil && !closeTrunkTempOK(dir) {
		err = errors.New("it resolves to " + base.ShownName(dir))
	}
	if err != nil {
		dir = made
	}
	t := &closeTrunkTree{w: w, dir: dir}
	// Before the first worktree is made, so that no interruption falls between the two.
	w.AtExit(func(x base.World) {
		if !t.close(x) && x.Stderr != nil {
			fmt.Fprintf(x.Stderr, "audit-trunk: the temporary directory %s could not be taken away; remove it by hand.\n", base.ShownName(t.dir))
		}
	})
	if err == nil {
		var inside bool
		if inside, err = closeTrunkInside(w, dir, closeTrunkKeepOut(w.Root, common)); err == nil && inside {
			err = errors.New("it is inside the project, so a validator run there would see the caller's checkout; point TMPDIR elsewhere")
		}
	}
	if err != nil {
		t.close(w)
		return nil, fmt.Errorf("the temporary directory %s cannot be used: %v", base.ShownName(made), err)
	}
	return t, nil
}

// closeTrunkInside says whether dir is one of the directories, or under one, as the system knows them.
func closeTrunkInside(w base.World, dir string, of []string) (bool, error) {
	for _, d := range closeTrunkAbove(dir) {
		for _, o := range of {
			same, err := w.FS.SameFile(d, o)
			if same || err != nil {
				return same, err
			}
		}
	}
	return false, nil
}

func (t *closeTrunkTree) at() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.path
}

func (t *closeTrunkTree) set(p string) {
	t.mu.Lock()
	t.path = p
	t.mu.Unlock()
}

// add checks sha out into a new worktree; why is what git said when it could not.
func (t *closeTrunkTree) add(sha string) (path, why string, ok bool) {
	t.n++
	path = fmt.Sprintf("%s/%d", t.dir, t.n)
	t.set(path)
	o := closeGit(t.w, t.w.Root, "worktree", "add", "--detach", path, sha)
	return path, closeTrunkFirstLine(string(o.Stderr)), closeTrunkOK(o)
}

func closeTrunkGone(w base.World, path string) bool {
	_, err := w.FS.Lstat(path)
	return errors.Is(err, fs.ErrNotExist)
}

// remove takes the worktree away and says whether it is gone. It uses only the World it is given.
func (t *closeTrunkTree) remove(w base.World) bool {
	path := t.at()
	if path == "" {
		return true
	}
	// Twice the word: a worktree whose making was interrupted is still locked.
	drop := func() { closeGit(w, t.w.Root, "worktree", "remove", "--force", "--force", path) }
	drop()
	if !closeTrunkGone(w, path) {
		w.Run(base.Cmd{Argv: []string{"rm", "-rf", "--", path}, Dir: t.w.Root})
		drop() // git's record of a worktree that is no longer there, and of no other
	}
	if !closeTrunkGone(w, path) {
		return false
	}
	t.set("")
	return true
}

// close takes away the worktree, if one is there, and the directory, and says whether both are gone. It
// uses only the World it is given.
func (t *closeTrunkTree) close(w base.World) bool {
	ok := t.remove(w)
	if !closeTrunkGone(w, t.dir) {
		w.Run(base.Cmd{Argv: []string{"rm", "-rf", "--", t.dir}, Dir: t.w.Root})
	}
	return ok && closeTrunkGone(w, t.dir)
}
