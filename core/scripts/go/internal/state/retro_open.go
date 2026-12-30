package state

import (
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// RetroOpenVerb cuts the retro branch from the trunk and carries the sprint's late commits onto it.
const RetroOpenVerb = "retro open"

func init() {
	base.Register(base.Verb{Name: RetroOpenVerb, Usage: "<sprint-branch> <N>", Run: RetroOpen})
}

const retroTrunk = "refs/remotes/origin/main"

// RetroOpen cuts ai-dlc/retro/sprint-<N> at origin/main and picks onto it every sprint commit made after the
// head of the sprint's merged pull request. When HEAD is the sprint branch, tracked changes under the state
// directory are committed on it first and carried with the rest. Nothing has moved after an on-disk or a dirty
// refusal, and local main never moves. Every answer prints one CARRY line.
func RetroOpen(w base.World, args []string) base.Result {
	if len(args) != 2 || args[0] == "" || strings.HasPrefix(args[0], "-") || !retroOneLine(args[0]) || !retroSprintOK(args[1]) {
		return base.Usage(w, RetroOpenVerb)
	}
	w, no := retroOwn(w, RetroOpenVerb)
	if no != nil {
		return *no
	}
	o := retroOpening{w: w, verb: RetroOpenVerb, branch: args[0], n: args[1], retro: "ai-dlc/retro/sprint-" + args[1], onto: "the retro branch"}
	outcome, line, err := o.run()
	if err != nil {
		return retroCannot(w, RetroOpenVerb, err)
	}
	fmt.Fprintln(w.Stdout, "CARRY: "+line)
	if outcome == "carried" || outcome == "none" {
		return retroAnswer(0, outcome)
	}
	for _, p := range o.onDisk {
		fmt.Fprintln(w.Stdout, "ON-DISK "+base.ShownName(p))
	}
	for _, p := range o.dirty {
		fmt.Fprintln(w.Stdout, "DIRTY "+base.ShownName(p))
	}
	return retroAnswer(1, outcome)
}

// retroOpening cuts a branch from the trunk and carries a sprint branch's late commits onto it: the retro's, and the next
// sprint's of `deploy route next`.
type retroOpening struct {
	w                base.World
	verb             string   // the verb that runs it, as its error lines name it
	branch, n, retro string   // the sprint branch, its sprint, and the branch that is cut
	onto             string   // the branch that is cut, in words
	stay             bool     // a conflict stays open for a hand to resolve, and a pick that comes out empty is kept
	clash            []string // the files of that conflict
	date             string   // the flag that dates the bookkeeping commit, "" for the time it is made
	onDisk, dirty    []string
	before, kept     string // the sprint tip before the bookkeeping commit, and that commit; "" when none was made
	trunk            string // the commit of origin/main the retro branch was cut at: a fetch of another process moves the name
}

func (o *retroOpening) run() (outcome, line string, err error) {
	w := o.w
	// Asked once for the run, though the bookkeeping commit and the checkout run the project's hooks: a hook that commits
	// or switches the branch does not move the top. One that takes the git directory away or sets core.worktree is not
	// guarded against.
	if err := retroTopIsRoot(w); err != nil {
		return "", "", err
	}
	if _, err := retroGit(w, "fetch", "origin", "main"); err != nil {
		return "", "", err
	}
	was, err := retroHeadBranch(w)
	if err != nil {
		return "", "", err
	}
	state := ""
	if was == o.branch {
		state = record.OutputName + "/"
	}
	if err := o.hold(retroTrunk, state); err != nil {
		return "", "", err
	}
	switch {
	case len(o.onDisk) > 0:
		return "on-disk", "HARD_BLOCK on-disk — origin/main tracks the ON-DISK paths, HEAD does not, and a file is on disk at each; move each ON-DISK path aside, commit each DIRTY path on the sprint branch (never stash: the carry takes that commit onto the retro branch), and re-run the block", nil
	case len(o.dirty) > 0:
		return "dirty", "HARD_BLOCK dirty — each DIRTY path holds a tracked change and origin/main changes it; commit each DIRTY path on the sprint branch (never stash: the carry takes that commit onto the retro branch) and re-run the block", nil
	}
	if state != "" {
		if err := o.bookkeeping("chore(s"+o.n+"): bookkeeping before retro carry", nil, state); err != nil {
			fmt.Fprintf(w.Stderr, "%s: %v\n", RetroOpenVerb, retroSaid(err))
			return "landing", fmt.Sprintf("HARD_BLOCK landing — the bookkeeping commit of the tracked changes under %s on %s failed; no retro branch was cut and no pick ran", state, was), nil
		}
	}
	tip := ""
	if kind, err := retroObjectType(w, o.branch+"^{commit}"); err != nil {
		return "", "", err
	} else if kind == "commit" {
		if tip, err = retroGitLine(w, "rev-parse", "--verify", "-q", "--end-of-options", o.branch+"^{commit}"); err != nil {
			return "", "", err
		}
	}
	if _, err := retroGit(w, "checkout", "-b", o.retro, "origin/main"); err != nil {
		fmt.Fprintf(w.Stderr, "%s: %v\n", RetroOpenVerb, retroSaid(err))
		at, herr := retroHeadBranch(w)
		if at == "" && herr == nil {
			at, herr = retroGitLine(w, "rev-parse", "HEAD")
		}
		if herr != nil {
			return "", "", herr
		}
		note := ""
		if o.kept != "" {
			note = "; the bookkeeping commit " + o.kept + " stays on " + was
		}
		return "landing", fmt.Sprintf("HARD_BLOCK landing — git checkout -b %s origin/main failed; HEAD is still %s%s", o.retro, at, note), nil
	}
	if o.trunk, err = retroGitLine(w, "rev-parse", "HEAD"); err != nil {
		return "", "", fmt.Errorf("%w; the branch %s is cut and the carry is not done", err, o.retro)
	}
	if tip == "" {
		return "unresolved", "HARD_BLOCK unresolved — the sprint branch does not resolve, so its post-squash commits cannot be located", nil
	}
	outcome, line, err = o.carry(tip)
	if err != nil {
		err = fmt.Errorf("%w; the branch %s is cut and the carry is not done", err, o.retro)
	}
	return outcome, line, err
}

// retroHeadBranch is the branch HEAD is, "" for a detached HEAD.
func retroHeadBranch(w base.World) (string, error) {
	args := []string{"symbolic-ref", "-q", "--short", "HEAD"}
	out := base.Git(w, w.Root, args...)
	switch {
	case out.Err == nil && out.Exit == 0:
		return strings.TrimSuffix(string(out.Stdout), "\n"), nil
	case out.Err == nil && out.Exit == 1:
		return "", nil
	}
	return "", retroGitError(args, out)
}

// retroTracked is every path with a change against HEAD in the work tree or the index, below paths.
func retroTracked(w base.World, paths ...string) ([]string, error) {
	var out []string
	for _, cached := range [][]string{nil, {"--cached"}} {
		args := append(append([]string{"diff", "-z"}, cached...), "--name-only", "--no-renames", "--ignore-submodules", "HEAD", "--")
		names, err := retroGitNames(w, append(args, paths...)...)
		if err != nil {
			return nil, err
		}
		for _, p := range names {
			if !retroHas(out, p) {
				out = append(out, p)
			}
		}
	}
	return out, nil
}

func retroSet(list []string) map[string]bool {
	set := map[string]bool{}
	for _, s := range list {
		set[s] = true
	}
	return set
}

// hold fills in the paths that keep a checkout of that commit from being made.
func (o *retroOpening) hold(to string, skip ...string) error {
	tracked, err := retroTracked(o.w)
	if err != nil {
		return err
	}
	changed, err := retroGitNames(o.w, "diff", "-z", "--name-only", "--no-renames", "HEAD", to)
	if err != nil {
		return err
	}
	inHead, there, err := retroStands(o.w, changed)
	if err != nil {
		return err
	}
	o.onDisk, o.dirty = retroHold(changed, inHead, there, retroSet(tracked), skip...)
	return nil
}

// retroStands says of paths which ones HEAD holds, and of the others which ones are on disk.
func retroStands(w base.World, paths []string) (inHead, there map[string]bool, err error) {
	names, err := retroGitNames(w, "ls-tree", "-r", "-t", "-z", "--name-only", "--full-tree", "HEAD")
	if err != nil {
		return nil, nil, err
	}
	inHead, there = retroSet(names), map[string]bool{}
	for _, p := range paths {
		if !inHead[p] {
			if there[p], err = retroOnDisk(w, retroAt(w, p)); err != nil {
				return nil, nil, err
			}
		}
	}
	return inHead, there, nil
}

// bookkeeping commits every tracked change below places, and the new files fresh names. A change that is only staged is
// committed as it was staged.
func (o *retroOpening) bookkeeping(subject string, fresh []string, places ...string) error {
	w := o.w
	paths, err := retroTracked(w, places...)
	if err != nil || len(paths)+len(fresh) == 0 {
		return err
	}
	// git refuses a pathspec that matches nothing it tracks.
	places = retroChanged(places, paths)
	before, err := retroGitLine(w, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	for _, p := range paths {
		same, err := retroGitAsk(w, "--literal-pathspecs", "diff", "--quiet", "HEAD", "--", p)
		if err != nil {
			return err
		}
		if same {
			if _, err := retroGit(w, "--literal-pathspecs", "checkout", "-q", "--", p); err != nil {
				return err
			}
		}
	}
	if len(places) > 0 {
		if _, err := retroGit(w, append([]string{"add", "-u", "--"}, places...)...); err != nil {
			return err
		}
	}
	if len(fresh) > 0 {
		if _, err := retroGit(w, append([]string{"--literal-pathspecs", "add", "--"}, fresh...)...); err != nil {
			return err
		}
	}
	// Asked again directly before the commit: another process can have switched the branch since the run began.
	if at, err := retroHeadBranch(w); err != nil {
		return err
	} else if at != o.branch {
		return fmt.Errorf("the checkout left %s while the changes under %s were staged; nothing was committed", o.branch, strings.Join(append(places, fresh...), " "))
	}
	args := []string{"--literal-pathspecs", "commit", "-q", "-m", subject}
	if o.date != "" {
		args = append(args, o.date)
	}
	if _, err := retroGit(w, append(append(append(args, "--"), places...), fresh...)...); err != nil {
		return err
	}
	kept, err := retroGitLine(w, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	in, err := retroGitNames(w, "diff", "-z", "--name-only", "--no-renames", before, kept)
	if err != nil {
		return err
	}
	o.before, o.kept = before, kept
	fmt.Fprintf(w.Stdout, "BOOKKEEPING %s %d path(s)\n", kept, len(in))
	return nil
}

func (o *retroOpening) onTrunk(sha string) (bool, error) {
	return retroGitAsk(o.w, "merge-base", "--is-ancestor", sha, o.trunk)
}

// lines runs a git command that prints lines.
func (o *retroOpening) lines(args ...string) ([]string, error) {
	s, err := retroGit(o.w, args...)
	return retroLines(s), err
}

// carry picks the sprint commits past the pull request's head onto the branch that was cut, which HEAD is.
func (o *retroOpening) carry(tip string) (outcome, line string, err error) {
	if landed, err := o.onTrunk(tip); err != nil {
		return "", "", err
	} else if landed {
		return "none", "none — the sprint tip is already on origin/main", nil
	}
	head, from, why, err := o.head(tip)
	if err != nil {
		return "", "", err
	}
	if head == "" {
		return "underivable", "HARD_BLOCK underivable — " + why, nil
	}
	count, err := retroGitLine(o.w, "rev-list", "--count", "--no-merges", tip, "--not", head, o.trunk)
	if err != nil {
		return "", "", err
	}
	if count == "0" {
		return "none", "none — no sprint commit follows PR head " + head + from, nil
	}
	// Without the order, git goes by the commits' clocks, and can pick one of a merged side before its parent.
	pick := []string{"cherry-pick", "--topo-order", "--no-merges", tip, "--not", head, o.trunk}
	if o.stay {
		pick = append([]string{"cherry-pick", "--keep-redundant-commits", "--no-rerere-autoupdate"}, pick[1:]...)
	}
	out := base.Git(o.w, o.w.Root, pick...)
	if out.Err == nil && out.Exit == 0 {
		return "carried", count + " commit(s) past PR head " + head + from + " carried onto " + o.onto, nil
	}
	failed := retroGitError(pick, out)
	fmt.Fprintf(o.w.Stderr, "%s: %v\n", o.verb, retroSaid(failed))
	if o.stay {
		if o.clash, err = retroGitNames(o.w, "diff", "-z", "--name-only", "--diff-filter=U"); err != nil {
			return "", "", err
		}
		if out.Err == nil && len(o.clash) > 0 {
			return "conflict", "", nil
		}
		return "", "", failed
	}
	if _, err := retroGit(o.w, "cherry-pick", "--abort"); err != nil {
		return "", "", fmt.Errorf("%w; and the pick was not aborted: %w", failed, err)
	}
	now, err := retroGitLine(o.w, "rev-parse", "HEAD") // the pick and its abort moved it
	if err != nil {
		return "", "", err
	}
	if now != o.trunk {
		return "", "", errors.New("the pick was aborted and the retro branch is not back at the commit it was cut at")
	}
	if out.Err != nil || out.Exit != 1 {
		return "", "", failed
	}
	return "conflict", "HARD_BLOCK conflict — a carried commit did not apply; the pick was aborted and the retro branch is back at the commit it was cut at", nil
}

// head finds the head of the sprint's merged pull request: from the merge record at the sprint tip; with no
// record from a sprint commit whose content is a trunk commit's; at last from what GitHub lists. from says
// where it came from; with no head why says what stood in the way.
func (o *retroOpening) head(tip string) (head, from, why string, err error) {
	w := o.w
	chain, err := o.lines("rev-list", "--first-parent", tip)
	if err != nil {
		return
	}
	trunk, err := o.lines("rev-list", o.trunk)
	if err != nil {
		return
	}
	onTrunk := retroSet(trunk)
	if o.before != "" && onTrunk[o.before] {
		return o.before, " (the sprint tip before the bookkeeping commit, already on origin/main)", "", nil
	}
	fork := retroForkOf(chain, onTrunk)
	text := ""
	kind, blob, err := retroEntryAt(w, tip, deployMergeRel(o.n))
	if err != nil {
		return
	}
	if kind != "" && kind != "blob" {
		return "", "", "the sprint-merge record at the sprint tip is refused: it is no file but a " + kind, nil
	}
	if blob != "" {
		if text, err = retroGit(w, "cat-file", "blob", blob); err != nil {
			return
		}
	}
	if m, state, n := retroRecordRead(text); state != retroRecordNone {
		refused := "the sprint-merge record at the sprint tip is refused: "
		switch state {
		case retroRecordLonger:
			return "", "", refused + retroRecordLongerWhy(m, n, o.branch, o.retro, o.n), nil
		case retroRecordBad:
			return "", "", refused + "the record is not one line: PR number, head sha, squash sha", nil
		}
		if !onTrunk[m.merge] {
			return "", "", refused + "squash " + m.merge + " of #" + m.pr + " is not on origin/main", nil
		}
		have, err := o.fetched(m)
		if err != nil {
			return "", "", "", err
		}
		if !have {
			return "", "", refused + "PR head " + m.head + " of #" + m.pr + " not local and not fetchable", nil
		}
		if m.merge != fork {
			if in, err := retroGitAsk(w, "merge-base", "--is-ancestor", m.head, tip); err != nil {
				return "", "", "", err
			} else if !in {
				return "", "", refused + "PR head " + m.head + " of #" + m.pr + " is not an ancestor of the sprint tip and squash " + m.merge + " is not its fork point", nil
			}
		}
		return m.head, " (merged PR #" + m.pr + ", from the sprint-merge record)", "", nil
	}
	why = "no sprint commit's tree equals a trunk commit's tree, so the squash's PR head is unknown"
	if fork == "" {
		return "", "", why, nil
	}
	trees, err := o.lines("log", "--format=%T", o.trunk, "--not", fork)
	if err != nil {
		return
	}
	rows, err := o.lines("log", "--first-parent", "--format=%T %H", tip, "--not", fork)
	if err != nil {
		return
	}
	if head = retroSameTree(rows, trees); head != "" {
		return head, "", "", nil
	}
	m, no, err := o.fromGitHub(fork)
	if err != nil {
		return "", "", "", err
	}
	if no != "" {
		return "", "", why + "; gh fallback: " + no, nil
	}
	return m.head, " (merged PR #" + m.pr + ", from gh)", "", nil
}

// fetched says whether the head of a pull request is here, after one try to fetch it.
func (o *retroOpening) fetched(m retroMerged) (bool, error) {
	have, err := retroIsCommit(o.w, m.head)
	if err != nil || have {
		return have, err
	}
	if _, err := retroGit(o.w, "fetch", "-q", "origin", "pull/"+m.pr+"/head"); err != nil {
		return false, nil
	}
	return retroIsCommit(o.w, m.head)
}

// fromGitHub asks GitHub which merged pull request of the branch became the fork point. why is its refusal.
func (o *retroOpening) fromGitHub(fork string) (m retroMerged, why string, err error) {
	out := o.w.Run(base.Cmd{Dir: o.w.Root, Argv: []string{"gh", "pr", "list", "--head", o.branch, "--state", "merged",
		"--json", "number,headRefOid,mergeCommit", "--jq", `.[] | "\(.number) \(.headRefOid) \(.mergeCommit.oid)"`}})
	switch {
	case out.Err != nil:
		return m, "gh unavailable", nil
	case out.Exit != 0:
		return m, "gh pr list exited non-zero", nil
	}
	m, others, why := retroGhPick(string(out.Stdout), o.branch, fork)
	if why != "" {
		return m, why, nil
	}
	newer := ""
	for _, x := range others {
		args := []string{"merge-base", "--is-ancestor", m.merge, x.merge}
		got := base.Git(o.w, o.w.Root, args...)
		if got.Err != nil {
			return m, "", retroGitError(args, got)
		}
		// A merge commit that is not here cannot be compared: that counts as one that may come later.
		if got.Exit != 1 {
			newer += " #" + x.pr
		}
	}
	if newer != "" {
		return m, "merged PR(s)" + newer + " from " + o.branch + " descend from #" + m.pr + " or cannot be compared with it", nil
	}
	have, err := o.fetched(m)
	if err != nil {
		return m, "", err
	}
	if !have {
		return m, "PR head " + m.head + " of #" + m.pr + " not local and not fetchable", nil
	}
	trees, err := o.lines("rev-parse", m.head+"^{tree}", m.merge+"^{tree}")
	if err != nil {
		return m, "", err
	}
	if len(trees) != 2 || trees[0] != trees[1] {
		return m, "the tree of PR head " + m.head + " differs from the tree of merge commit " + m.merge + " of #" + m.pr, nil
	}
	return m, "", nil
}
