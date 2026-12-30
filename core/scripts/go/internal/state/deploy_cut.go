package state

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// deployCut is where the next sprint's branch stands, and the sprint branch it is cut beside. What git said of a branch ends
// at each checkout, commit and pick of the route: nothing here but the names is read after one.
type deployCut struct {
	n, to    string // the sprint, and the branch of the next one
	was      string // the branch HEAD is, "" for none
	sprint   deployHolder
	rivals   []string // other branches that can be the sprint's own as well as the one in sprint
	mixed    bool     // every commit of the one in sprint is carried, and not every one of a rival
	recorded string   // the branch the snapshot names
	here     bool     // the branch of the next sprint is there
	open     bool     // a pick is going on
	stands   deployStanding
	more     []string         // its commits that are no carried ones
	extra    []string         // files added there that no carried commit brings
	left     []string         // the commits still to be carried, oldest first
	tip      string           // the commit it stands at
	copies   []deployTreeFile // paths from the project's root
}

// deployCommits lists commits, each after its parents whatever their clocks say, in the order in which a carry picks them.
func deployCommits(w base.World, args ...string) ([]deployCommit, error) {
	fields, err := retroGitNames(w, append([]string{"log", "-z", "--reverse", "--topo-order", "--no-show-signature", "--date=raw", "--format=%H%x00%ad%x00%B"}, args...)...)
	if err != nil {
		return nil, err
	}
	if len(fields)%3 != 0 {
		return nil, errors.New("git log did not print three fields for each commit")
	}
	var out []deployCommit
	for i := 0; i < len(fields); i += 3 {
		// A pick that a hand finishes drops the lines git takes for comments, and git writes such lines at a conflict.
		clean := []string{"stripspace", "--strip-comments"}
		got := w.Run(base.Cmd{Dir: w.Root, Argv: append([]string{"git"}, clean...), Stdin: []byte(fields[i+2])})
		if got.Err != nil || got.Exit != 0 {
			return nil, retroGitError(clean, got)
		}
		out = append(out, deployCommit{fields[i], fields[i+1] + "\n" + string(got.Stdout)})
	}
	return out, nil
}

// deployBranchThere says whether a branch is here.
func deployBranchThere(w base.World, name string) (bool, error) {
	kind, err := retroObjectType(w, "refs/heads/"+name)
	return kind != "", err
}

// deployBranchNames lists the local branches, those alone that hold a commit when one is given.
func deployBranchNames(w base.World, holds string) ([]string, error) {
	args := []string{"for-each-ref", "--format=%(refname)"}
	if holds != "" {
		args = append(args, "--contains", holds)
	}
	s, err := retroGit(w, append(args, "refs/heads")...)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, l := range retroLines(s) {
		out = append(out, strings.TrimPrefix(l, "refs/heads/"))
	}
	return out, nil
}

// deployHolders finds the branches that can be sprint n's own: each holds a merge record of the sprint and the head it names.
// The trunk and the next sprint's branch are none.
func deployHolders(w base.World, n string) ([]deployHolder, error) {
	names, err := deployBranchNames(w, "")
	if err != nil || len(names) == 0 {
		return nil, err
	}
	var ask strings.Builder
	for _, name := range names {
		fmt.Fprintf(&ask, "refs/heads/%s:%s\n", name, deployMergeRel(n))
	}
	args := []string{"cat-file", "--batch-check=%(objecttype) %(objectname)"}
	out := w.Run(base.Cmd{Dir: w.Root, Argv: append([]string{"git"}, args...), Stdin: []byte(ask.String())})
	if out.Err != nil || out.Exit != 0 {
		return nil, retroGitError(args, out)
	}
	rows := retroLines(string(out.Stdout))
	if len(rows) != len(names) {
		return nil, fmt.Errorf("git cat-file: %d answers for %d branches", len(rows), len(names))
	}
	type record struct {
		merge deployMerge
		held  map[string]bool
	}
	read := map[string]record{}
	var list []deployHolder
	for i, name := range names {
		id, ok := strings.CutPrefix(rows[i], "blob ")
		if !ok || name == deployTrunk || name == deployNextBranch(n) {
			continue
		}
		r, seen := read[id]
		if !seen {
			text, err := retroGit(w, "cat-file", "blob", id)
			if err != nil {
				return nil, err
			}
			if m, good := deployMergeParse(text); good {
				if have, err := retroIsCommit(w, m.Head); err != nil {
					return nil, err
				} else if have {
					in, err := deployBranchNames(w, m.Head)
					if err != nil {
						return nil, err
					}
					r = record{m, retroSet(in)}
				}
			}
			read[id] = r
		}
		if r.held[name] {
			list = append(list, deployHolder{name, r.merge})
		}
	}
	return list, nil
}

// deployPickOpen says whether a pick, or a series of picks, is going on.
func deployPickOpen(w base.World) (bool, error) {
	s, err := retroGit(w, "rev-parse", "--git-path", "CHERRY_PICK_HEAD", "--git-path", "sequencer")
	if err != nil {
		return false, err
	}
	for _, p := range retroLines(s) {
		if !strings.HasPrefix(p, "/") {
			p = retroAt(w, p)
		}
		if there, err := retroOnDisk(w, p); err != nil || there {
			return there, err
		}
	}
	return false, nil
}

// deployCutRead reads, with no write, where the branch stands. The sprint branch is HEAD where HEAD holds the record; from
// any other place it is the one that holds it and whose commits are all carried before the others. sprint.name is "" when there is none.
func deployCutRead(w base.World, n string) (c deployCut, err error) {
	c = deployCut{n: n, to: deployNextBranch(n)}
	if err = retroTopIsRoot(w); err != nil {
		return c, err
	}
	if c.was, err = retroHeadBranch(w); err != nil {
		return c, err
	}
	if c.here, err = deployBranchThere(w, c.to); err != nil {
		return c, err
	}
	if c.open, err = deployPickOpen(w); err != nil {
		return c, err
	}
	snap, _, err := retroReadText(w, record.SnapshotPath(w))
	if err != nil {
		return c, err
	}
	c.recorded, _ = record.SnapshotBranch(record.SnapshotParse(snap))
	holders, err := deployHolders(w, n)
	if err != nil {
		return c, err
	}
	holders = deployBest(n, c.recorded, c.was, holders)
	for i, h := range holders {
		x := c
		x.sprint, x.rivals, x.mixed = h, nil, false
		if x.here {
			if err := x.compare(w); err != nil {
				return c, err
			}
		}
		equal := i > 0 && deployRank(n, c.recorded, h.name) == deployRank(n, c.recorded, c.sprint.name)
		switch {
		case equal && x.stands == deployWhole && c.stands == deployPart:
			x.rivals, x.mixed = append(c.rivals, c.sprint.name), true
			c = x
		case i == 0, x.stands == deployWhole && c.stands != deployWhole, x.stands == deployPart && c.stands == deployOther:
			c = x
		case equal && c.stands == deployWhole && x.stands == deployPart:
			c.rivals, c.mixed = append(c.rivals, h.name), true
		case equal && x.stands == c.stands:
			c.rivals = append(c.rivals, h.name)
		}
	}
	return c, nil
}

// compare reads what the next sprint's branch holds of the commits to be carried. Both lists end at the commit the branch was cut
// at, not at the trunk of today, so a trunk that has moved since changes neither.
func (c *deployCut) compare(w base.World) error {
	c.extra, c.left = nil, nil
	var cut []string
	args := []string{"merge-base", "refs/heads/" + c.to, retroTrunk}
	switch out := base.Git(w, w.Root, args...); {
	case out.Err == nil && out.Exit == 0:
		cut = []string{strings.TrimSuffix(string(out.Stdout), "\n")}
	case out.Err != nil || out.Exit != 1: // 1: no commit is in both
		return retroGitError(args, out)
	}
	want, err := deployCommits(w, append([]string{"--no-merges", "refs/heads/" + c.sprint.name, "--not", c.sprint.merge.Head}, cut...)...)
	if err != nil {
		return err
	}
	got, err := deployCommits(w, append([]string{"refs/heads/" + c.to, "--not"}, cut...)...)
	if err != nil {
		return err
	}
	if c.stands, c.more = deployCompare(want, got); c.stands == deployPart {
		for _, x := range want[len(got):] {
			c.left = append(c.left, x.sha)
		}
	}
	if c.tip, err = retroGitLine(w, "rev-parse", "refs/heads/"+c.to); err != nil || c.stands == deployOther || cut == nil {
		return err
	}
	// An amended commit keeps its date and its message. A file that no carried commit brings tells it, and keeps the branch
	// from being deleted. It can be one that a hand has moved at a conflict, so a route takes the branch.
	added, err := retroGitNames(w, "diff", "-z", "--name-only", "--no-renames", "--diff-filter=A", cut[0], c.tip)
	if err != nil {
		return err
	}
	brought, err := retroGitNames(w, "log", "-z", "--format=", "--name-only", "--no-renames", "--no-merges", "refs/heads/"+c.sprint.name, "--not", c.sprint.merge.Head, cut[0])
	if err != nil {
		return err
	}
	has := retroSet(brought)
	c.extra = slices.DeleteFunc(added, func(p string) bool { return has[p] })
	return nil
}

// rest is the command that carries what is left, on the branch as it stands.
func (c deployCut) rest() string {
	return "`git cherry-pick --keep-redundant-commits " + strings.Join(c.left, " ") + "`"
}

// checkout says how HEAD comes to be the sprint's own branch.
func (c deployCut) checkout() string {
	if len(c.rivals) == 0 {
		return "run `git checkout " + base.ShellWord(c.sprint.name) + "`"
	}
	return "check out the one of these that sprint " + c.n + " was merged from: " + deployShort(append([]string{c.sprint.name}, c.rivals...))
}

// other says that the next sprint's branch holds something else than the commits to be carried.
func (c deployCut) other() string {
	if len(c.extra) > 0 {
		return c.to + " holds files that no commit made on " + base.ShownName(c.sprint.name) + " after the merge brings: " + deployShort(c.extra)
	}
	return c.to + " holds commits that are not those made on " + base.ShownName(c.sprint.name) + " after the merge, in their order: " + deployShort(c.more)
}

// recordAnew is deploy record-merge where the record names what does not hold: its three values are for the reader to give.
func (c deployCut) recordAnew() string {
	return "`" + base.Command(DeployRecordMergeVerb, c.n, "<pr-number>", "<pr-head>", "<squash>") + "`"
}

// recordAgain is the command that writes the merge record.
func (c deployCut) recordAgain(m deployMerge) string {
	return "`" + base.Command(DeployRecordMergeVerb, c.n, m.PR, m.Head, m.Squash) + "`"
}

// away is why HEAD is no place to route from, "" when it is one. merge is the record as it stands on disk.
func (c deployCut) away(w base.World, merge deployMerge) (string, error) {
	if c.was != "" && (c.was == c.sprint.name || c.was == c.to) {
		return "", nil
	}
	const again = ", then the same command again"
	is := "HEAD is " + deployShownBranch(c.was) + ", not the branch that sprint " + c.n + " was merged from: "
	if c.sprint.name != "" {
		return is + c.checkout() + again, nil
	}
	record := c.recordAgain(merge)
	have, err := retroIsCommit(w, merge.Head)
	if err != nil {
		return "", err
	}
	fetch := ""
	if !have {
		fetch = "`git fetch origin pull/" + merge.PR + "/head`, then "
	}
	if c.was != "" && c.was != deployTrunk {
		if kind, err := retroObjectType(w, "HEAD:"+deployMergeRel(c.n)); err != nil {
			return "", err
		} else if kind == "blob" {
			return "the branch " + base.ShownName(c.was) + " holds the merge record " + deployMergeRel(c.n) + " and not the head it names: run " + fetch + "`git merge " + merge.Head + "`" + again, nil
		}
	}
	if have {
		names, err := deployBranchNames(w, merge.Head)
		if err != nil {
			return "", err
		}
		names = slices.DeleteFunc(names, func(s string) bool { return s == deployTrunk || s == c.to })
		if slices.Contains(names, c.was) {
			return "the branch " + base.ShownName(c.was) + " does not hold the merge record " + deployMergeRel(c.n) + ": run " + record + again, nil
		}
		slices.SortStableFunc(names, func(a, b string) int { return deployRank(c.n, c.recorded, a) - deployRank(c.n, c.recorded, b) })
		if len(names) > 0 {
			return is + "run `git checkout " + base.ShellWord(names[0]) + "`, then " + record + " there" + again, nil
		}
	}
	taken, err := deployBranchNames(w, "")
	if err != nil {
		return "", err
	}
	return is + "it is gone. Run " + fetch + "`git checkout -b " + base.ShellWord(deployReturnName(c.n, c.recorded, taken)) + " " + merge.Head + "`, then " + record + " there" + again, nil
}

// onOrigin asks the remote whether it has the next sprint's branch.
func (c deployCut) onOrigin(w base.World) (bool, error) {
	s, err := retroGit(w, "ls-remote", "origin", "refs/heads/"+c.to)
	return s != "", err
}

// deployTreeRead reads a directory whole, names that open with a dot included.
func deployTreeRead(w base.World, rel, to string) (out []deployTreeFile, err error) {
	names, err := w.FS.ReadDir(retroAt(w, rel))
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		at := rel + "/" + name
		st, err := w.FS.Lstat(retroAt(w, at))
		if err != nil {
			return nil, err
		}
		if st.IsDir {
			below, err := deployTreeRead(w, at, to+"/"+name)
			if err != nil {
				return nil, err
			}
			out = append(out, below...)
			continue
		}
		data, found, err := retroRead(w, retroAt(w, at))
		if err == nil && !found {
			err = fmt.Errorf("%s went away while it was read", base.ShownName(at))
		}
		if err != nil {
			return nil, err
		}
		out = append(out, deployTreeFile{to + "/" + name, data})
	}
	return out, nil
}

// fresh lists the new files a route commits: those of the two sprints, and the anchors file.
func (c deployCut) fresh(w base.World) ([]string, error) {
	args := []string{"ls-files", "-z", "--others", "--exclude-standard", "--"}
	args = append(append(args, deploySlots(c.n)...), deploySlots(deployNextSprint(c.n))...)
	return retroGitNames(w, append(args, retroAnchorsRel())...)
}

func (c deployCut) opening(w base.World) *retroOpening {
	return &retroOpening{w: w, verb: DeployRouteVerb, branch: c.sprint.name, n: c.n, retro: c.to, onto: c.to, stay: true}
}

// held names what keeps a checkout from being made, "" for nothing.
func (o *retroOpening) held(to string) (says string) {
	if len(o.onDisk) > 0 {
		says = "a file stands on disk where " + to + " holds one and HEAD does not, move each aside: " + deployShort(o.onDisk)
	}
	if len(o.dirty) > 0 {
		if says != "" {
			says += "; "
		}
		says += "a tracked file is changed here and differs in " + to + ", commit each on the sprint branch: " + deployShort(o.dirty)
	}
	return says
}

// ready reads what else a route starts from, before anything is written. why is a state it does not start from.
func (c *deployCut) ready(w base.World, p deployNextPlan) (outcome, why string, err error) {
	if why, err := c.away(w, p.merge); why != "" || err != nil {
		return "branch", why, err
	}
	next := deployNextSprint(c.n)
	locked := record.SprintLockedRel(retroAtoi(next))
	if there, err := record.SprintLocked(w, w.Root, retroAtoi(next)); err != nil {
		return "", "", err
	} else if !there {
		return "plan", locked + " is absent: the split of the plan writes there the requirements that sprint " + next + " delivers (stories-test-strategy.md, section 2). Write it, then run the same command again", nil
	}
	if c.was == c.to {
		if p.close || p.roll || p.anchor {
			return "sprint", "HEAD is " + c.to + ", cut already, and a status view or the audit anchor stands as before the route; run `" + base.Command(DeployUnrouteVerb, c.n) + "`, then the same command again", nil
		}
		return "", "", nil
	}
	if _, err := retroGit(w, "fetch", "-q", "origin", deployTrunk); err != nil {
		return "", "", err
	}
	if on, err := retroGitAsk(w, "merge-base", "--is-ancestor", p.merge.Squash, retroTrunk); err != nil {
		return "", "", err
	} else if !on {
		return "merge", "the squash " + p.merge.Squash + " of " + deployMergeRel(c.n) + " is not on origin/main; run " + c.recordAnew() + " again", nil
	}
	if in, err := retroIsCommit(w, p.merge.Head); err != nil {
		return "", "", err
	} else if in {
		if in, err = retroGitAsk(w, "merge-base", "--is-ancestor", p.merge.Head, "HEAD"); err != nil {
			return "", "", err
		}
		if !in {
			return "merge", "the head " + p.merge.Head + " of " + deployMergeRel(c.n) + " is not in " + base.ShownName(c.was) + "; run " + c.recordAnew() + " again", nil
		}
	} else {
		return "merge", "the head " + p.merge.Head + " of " + deployMergeRel(c.n) + " is not a commit here; run `git fetch origin pull/" + p.merge.PR + "/head`, then the same command again", nil
	}
	c.sprint.merge = p.merge // as the bookkeeping commit will hold it
	if c.open {
		return "branch", "a pick is going on on " + base.ShownName(c.was) + "; finish it with `git cherry-pick --continue` or leave it with `git cherry-pick --abort`, then run the same command again", nil
	}
	if on, err := c.onOrigin(w); err != nil {
		return "", "", err
	} else if on {
		return "branch", "origin has a branch " + c.to + " already, so sprint " + next + " has begun there or the name is taken; put it to the operator", nil
	}
	if c.here {
		// The fetch can have moved the trunk.
		if err := c.compare(w); err != nil {
			return "", "", err
		}
		if c.stands == deployPart && len(c.extra) > 0 {
			return "carry", c.other() + ", so it is not cut anew, and not every commit is carried. Carry what is left there: run `git checkout " + base.ShellWord(c.to) + "`, then " + c.rest() + ", then the same command again", nil
		}
		if c.stands == deployOther {
			return "branch", c.other() + "; it is neither taken nor deleted. When they are work of sprint " + next + ", check that branch out and go on there; else put it to the operator", nil
		}
	}
	for _, copied := range deployCopies(c.n) {
		if there, err := retroIsDir(w, retroAt(w, copied[0])); err != nil {
			return "", "", err
		} else if there {
			files, err := deployTreeRead(w, copied[0], copied[1])
			if err != nil {
				return "", "", err
			}
			c.copies = append(c.copies, files...)
		}
	}
	if lost, err := c.overwrites(w); err != nil {
		return "", "", err
	} else if len(lost) > 0 {
		return "held", "the route copies the files of sprint " + c.n + " over these of sprint " + next + ", whose content is in no commit: " + deployShort(lost) + "; commit each or move it aside, then run the same command again", nil
	}
	o := c.opening(w)
	if err := o.hold(retroTrunk, deployPlaces()...); err != nil {
		return "", "", err
	}
	fresh, err := c.fresh(w)
	if err != nil {
		return "", "", err
	}
	// What the route commits first is no file the checkout writes over.
	first := retroSet(fresh)
	o.onDisk = slices.DeleteFunc(o.onDisk, func(p string) bool { return first[p] })
	if says := o.held("origin/main"); says != "" {
		return "held", says + "; then run the same command again", nil
	}
	return "", "", nil
}

// overwrites lists the files a copy would replace whose content is in no commit.
func (c deployCut) overwrites(w base.World) (out []string, err error) {
	differs := map[string]bool{}
	for _, f := range c.copies {
		if data, found, err := retroRead(w, retroAt(w, f.rel)); err != nil {
			return nil, err
		} else if found && !bytes.Equal(data, f.data) {
			differs[f.rel] = true
		}
	}
	if len(differs) == 0 {
		return nil, nil
	}
	open, err := deployUncommitted(w, deployNextSprint(c.n))
	return slices.DeleteFunc(open, func(p string) bool { return !differs[p] }), err
}

// deployUncommitted lists a sprint's files that are new or differ from HEAD; which narrows the new ones, as ls-files takes it.
func deployUncommitted(w base.World, n string, which ...string) ([]string, error) {
	files, err := retroGitNames(w, append(append(append([]string{"ls-files", "-z", "--others"}, which...), "--"), deploySlots(n)...)...)
	if err != nil {
		return nil, err
	}
	changed, err := retroGitNames(w, append([]string{"diff", "-z", "--name-only", "--no-renames", "HEAD", "--"}, deploySlots(n)...)...)
	return append(files, changed...), err
}

// run copies what the next sprint starts from, commits what is open, and gives the sprint its branch with the commits made
// after the merge. HEAD is that branch when it answers nil. A stop puts HEAD back on the sprint branch and deletes the new one;
// a conflict alone stays open there.
func (c *deployCut) run(w base.World) *base.Result {
	stop := func(exit int, word, what string) *base.Result {
		fmt.Fprintf(w.Stdout, "ROUTE: HARD_BLOCK %s \u2014 %s\n", word, what)
		r := retroAnswer(exit, word)
		return &r
	}
	const again = "; mend what is named above, then run the same command again"
	said := func(err error) { fmt.Fprintf(w.Stderr, "%s: %s\n", DeployRouteVerb, retroSaid(err)) }
	if c.was == c.to {
		return nil
	}
	for _, f := range c.copies {
		if err := retroWrite(w, retroAt(w, f.rel), f.data); err != nil {
			said(err)
			return stop(2, "copy", base.ShownName(f.rel)+" could not be written"+again)
		}
	}
	if len(c.copies) > 0 {
		fmt.Fprintf(w.Stdout, "RECORD: %d file(s) of the spec and the architecture spine copied to sprint %s\n", len(c.copies), deployNextSprint(c.n))
	}
	o := c.opening(w)
	fresh, err := c.fresh(w)
	if err == nil {
		o.date, err = c.asked(w)
	}
	if err != nil {
		said(err)
		return stop(2, "bookkeeping", "what to commit on "+base.ShownName(c.was)+" was not read, and no branch was cut"+again)
	}
	if err = o.bookkeeping("chore(s"+c.n+"): bookkeeping before the branch of sprint "+deployNextSprint(c.n), fresh, deployPlaces()...); err != nil {
		said(err)
		return stop(1, "bookkeeping", "the changes of the pipeline's files were not committed on "+base.ShownName(c.was)+", and no branch was cut"+again)
	}
	// Asked again: the files the route has written are new since the first look.
	if err := o.hold(retroTrunk); err != nil {
		said(err)
		return stop(2, "held", "what stands in the way of the checkout was not read, and no branch was cut"+again)
	}
	if says := o.held("origin/main"); says != "" {
		return stop(1, "held", says+"; no branch was cut; then run the same command again")
	}
	if c.here {
		// The commit above has moved the sprint branch.
		if err := c.compare(w); err != nil {
			said(err)
			return stop(2, "branch", c.to+" was not read, and is left as it is"+again)
		}
		if c.stands == deployWhole {
			if _, err := retroGit(w, "checkout", "-q", c.to, "--"); err != nil {
				said(err)
				return stop(1, "branch", c.to+" holds every commit already and could not be checked out"+again)
			}
			fmt.Fprintf(w.Stdout, "ROUTE: HEAD is %s, which held every commit already\n", c.to)
			return nil
		}
		if c.stands != deployPart || len(c.extra) > 0 {
			return stop(1, "branch", c.other()+"; it is left as it is. Run the same command again, which says how to go on")
		}
		fmt.Fprintf(w.Stdout, "ROUTE: %s is an unfinished carry, stood at %s, and is cut anew\n", c.to, c.tip)
		if _, err := retroGit(w, "branch", "-q", "-D", c.to); err != nil {
			said(err)
			return stop(1, "branch", c.to+" is an unfinished carry and could not be deleted"+again)
		}
	}
	line, err := c.carry(w, o)
	if err == nil && len(o.clash) > 0 {
		at, err := retroGitLine(w, "rev-parse", "--verify", "-q", "CHERRY_PICK_HEAD")
		if err != nil {
			said(err)
			at = "of a carry"
		}
		return stop(1, "conflict", fmt.Sprintf("the commit %s does not apply on %s, which HEAD is; the pick stays open. The files: %s. To finish it, %s. Then run the same command again",
			at, c.to, deployShort(o.clash), deployFinish))
	}
	if err == nil {
		fmt.Fprintf(w.Stdout, "ROUTE: HEAD is %s, cut at %s; %s\n", c.to, o.trunk, line)
		return nil
	}
	said(err)
	if err := c.back(w); err != nil {
		said(err)
		return stop(2, "carry", "the commits were not carried, and "+c.to+" is not taken back whole: check out "+base.ShownName(c.was)+again)
	}
	return stop(1, "carry", "the commits were not carried; HEAD is "+base.ShownName(c.was)+" again and "+c.to+" is deleted"+again)
}

// asked dates the commit that is to bring the checkpoint, "" when it is in one already: that date says when the checkpoint was put
// to the operator, and a reply is compared with it.
func (c deployCut) asked(w base.World) (string, error) {
	rel := deployCheckpointRel(c.n)
	if kind, err := retroObjectType(w, "HEAD:"+rel); err != nil || kind != "" {
		return "", err
	}
	at, err := base.Mtime(w, retroAt(w, rel))
	if base.NothingThere(err) {
		return "", nil
	}
	return fmt.Sprintf("--date=@%d +0000", at.Unix()), err
}

// carry cuts the branch and picks onto it. line says what was carried; a conflict is in o.clash.
func (c *deployCut) carry(w base.World, o *retroOpening) (line string, err error) {
	tip, err := retroGitLine(w, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	// With no upstream: a push of the sprint's branch must not name the trunk.
	if _, err := retroGit(w, "checkout", "-q", "--no-track", "-b", c.to, retroTrunk); err != nil {
		return "", err
	}
	if o.trunk, err = retroGitLine(w, "rev-parse", "HEAD"); err != nil {
		return "", err
	}
	outcome, line, err := o.carry(tip)
	switch {
	case err != nil:
		return "", err
	case outcome == "carried", outcome == "none", outcome == "conflict":
		return line, nil
	}
	return "", errors.New(line)
}

// back leaves a pick that is going on, checks the sprint branch out and deletes the new one.
func (c deployCut) back(w base.World) error {
	open, err := deployPickOpen(w)
	if err != nil {
		return err
	}
	if open {
		if _, err := retroGit(w, "cherry-pick", "--abort"); err != nil {
			return err
		}
	}
	return c.leave(w, "")
}

// leave checks the sprint branch out where HEAD is the new one, and deletes the new one. With tip it deletes only a branch that
// still stands there.
func (c deployCut) leave(w base.World, tip string) error {
	at, err := retroHeadBranch(w)
	if err != nil {
		return err
	}
	if at != c.sprint.name {
		if _, err := retroGit(w, "checkout", "-q", c.sprint.name, "--"); err != nil {
			return err
		}
	}
	there, err := deployBranchThere(w, c.to)
	if err != nil || !there {
		return err
	}
	if tip != "" {
		if now, err := retroGitLine(w, "rev-parse", "refs/heads/"+c.to); err != nil {
			return err
		} else if now != tip {
			return fmt.Errorf("%s has moved from %s to %s since it was read, and is not deleted", c.to, tip, now)
		}
	}
	_, err = retroGit(w, "branch", "-q", "-D", c.to)
	return err
}
