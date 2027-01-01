package update

import (
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// pullDeclared is ApplyDeclared's shape: the project paths of every core file theirs declares.
type pullDeclared func(*Dist, string) ([]string, error)

// PullResolve is `pull resolve [<ref>]`: the release is fetched and the two commits the pull goes between are
// printed. <ref> is upstream's main when it is not given. An
// approval of this update's merge is bound to the release here.
func PullResolve(w base.World, args []string) base.Result {
	return pullResolve(w, args, ApplyDeclared)
}

func pullResolve(w base.World, args []string, declared pullDeclared) base.Result {
	if len(args) > 1 {
		return pullUsage(w, PullResolveVerb, "[<ref>]")
	}
	ref := ""
	if len(args) == 1 {
		ref = args[0]
	}
	p, dir, err := pullProject(w)
	if err != nil {
		return pullRefuse(w, "resolve consumer-git-dir", 2, err)
	}
	stamp, present, err := StampRead(p)
	switch {
	case err != nil:
		return pullRefuse(w, "resolve stamp-unreadable", 2, err)
	case !present:
		return pullRefuse(w, "resolve stamp-absent", 2, nil)
	case stamp.Upstream.Value == "":
		fmt.Fprintln(w.Stdout, pullUpstreamAsk)
		fmt.Fprintln(w.Stdout, "PENDING resolve asked")
		return base.Result{Exit: 1, Values: map[string]string{"outcome": "asked"}}
	}
	rel, err := CloneFetch(w, CloneSpec{Project: p.Root(), Upstream: stamp.Upstream.Value, Theirs: ref,
		Refs: []string{stamp.Commit.Value, stamp.SkillCommit.Value}, proj: p})
	if err != nil {
		return pullRefuse(w, "resolve dist-clone", 2, err)
	}
	d := DistOpen(w, rel.Dir)
	// The full ids that the clone has just resolved are not asked again.
	d.known(rel.Theirs)
	for _, id := range rel.Refs {
		d.known(id)
	}
	f := pullRefFacts{Base: rel.Refs[stamp.Commit.Value], Theirs: rel.Theirs}
	if err := pullApprovalResolved(w, p, dir, f.Theirs); err != nil {
		return pullRefuse(w, "resolve approval-write", 2, err)
	}
	if f.BaseIsAncestor, err = d.IsAncestor(f.Base, f.Theirs); err != nil {
		return pullRefuse(w, "resolve base-is-ancestor", 2, err)
	}
	head, err := d.Commit("HEAD")
	if err != nil {
		return pullRefuse(w, "resolve default-branch", 2, err)
	}
	if f.OnDefault, err = d.IsAncestor(f.Theirs, head); err != nil {
		return pullRefuse(w, "resolve reachable-from-default-branch", 2, err)
	}
	// A pair of one commit ends the pull when nothing is owed, proven by the test of an empty range. It is never
	// a pull to run: any other answer refuses it.
	word := pullRefRefused(f)
	if word != "" && word != pullSameCommit {
		return pullRefuse(w, "resolve "+word, 1, nil)
	}
	open, why := pullRangeOpen(w, p, d, stamp, f.Base, f.Theirs, declared)
	if why != nil {
		fmt.Fprintf(w.Stderr, "%s: whether the range delivers anything could not be told, so it is not taken as empty: %v\n", PullResolveVerb, why)
	}
	pullLeftoversTell(w, p, d, f)
	if open == "" && why == nil {
		fmt.Fprintf(w.Stdout, "EMPTY-RANGE base=%s theirs=%s %s\n", f.Base, f.Theirs, pullEmptySentence)
		return base.Result{Values: map[string]string{"outcome": "empty-range"}}
	}
	if word != "" {
		if why != nil {
			return pullRefuse(w, "resolve empty-range-unproven", 2, errors.New("the project is at "+f.Theirs+" already, and whether anything is still owed could not be told"))
		}
		return pullRefuse(w, "resolve "+word, 1, errors.New("the project is at "+f.Theirs+" already, and something is open: "+open))
	}
	fmt.Fprintf(w.Stdout, "RESOLVE base=%s theirs=%s\n", f.Base, f.Theirs)
	return base.Result{Values: map[string]string{"outcome": "resolved"}}
}

// pullRangeOpen says why base..theirs is not an empty range: what it delivers to this project, or what the project
// owes from an earlier pull. "" is the proof that it is empty, and only a range proven so ends a pull. An error is a
// question that could not be answered, and the range is then not empty. The cheapest question is asked first.
func pullRangeOpen(w base.World, p Proj, d *Dist, stamp Stamp, from, theirs string, declared pullDeclared) (string, error) {
	changes, err := d.Changes(from, theirs)
	if err != nil {
		return "", err
	}
	paths := make([]string, len(changes))
	for i, c := range changes {
		paths[i] = c.Path
	}
	fixtures, delivers := pullRangePaths(paths)
	if delivers {
		return "the range changes files that are installed", nil
	}
	for _, name := range fixtures {
		if only, err := d.Has(theirs, "core/fixtures/"+name+"/.dist-only"); err != nil || !only {
			return "the range changes a fixture that is installed: " + base.ShownName(name), err
		}
	}
	if open, err := pullProjectOpen(w, p); err != nil || open != "" {
		return open, err
	}

	// No machinery slice an earlier pull deferred: the machinery reads the same at the stamp's commit for it.
	at, err := stamp.Machinery()
	if err != nil {
		return "", err
	}
	if at, err = d.Commit(at); err != nil {
		return "", err
	}
	machinery, err := ClassifyMachinery(d, at, theirs)
	if err != nil || len(machinery) == 0 {
		return "the release names no file of the update engine", err
	}
	if moved, err := ClassifyMachineryChanged(d, at, theirs); err != nil || len(moved) != 0 {
		return "the update engine's own files are owed: " + StampRel + " has them at " + at, err
	}

	// Nothing to place, and no copy of a release's own at a place an older layout gave it. Any other file there is the
	// project's, and nothing is owed for it.
	dests, err := declared(d, theirs)
	if err != nil || len(dests) == 0 {
		return "the release declares no file to install", err
	}
	for _, dest := range dests {
		info, there, err := p.Stat(dest)
		if err != nil || !there || !info.IsRegular {
			return "a file the release installs is missing: " + base.ShownName(dest), err
		}
		if old := pullFlatName(dest); old != "" {
			if ours, err := pullOldCopy(p, d, theirs, old); err != nil || ours {
				return "an old copy of a file stands at its former place: " + base.ShownName(old), err
			}
		}
	}

	refs, err := classifyOpen(w, d, p, d.Dir(), from, theirs, p.Root())
	if err != nil {
		return "", err
	}
	files := ClassifyBuckets(w, refs)
	if err := files.Err(); err != nil {
		return "", err
	}
	for _, f := range files.Rows {
		if f.Bucket != ClassifyDistOnly {
			return "a changed file is not settled: " + f.Bucket + " " + base.ShownName(f.Core), nil
		}
	}
	return "", nil
}

// pullOldCopy says whether the project's file at a script's flat place is a copy that a release up to theirs shipped as
// that script. A link is the project's own. What a clone without its whole history does not show is an error.
func pullOldCopy(p Proj, d *Dist, theirs, old string) (bool, error) {
	return pullShipped(p, d, theirs, old, "core/"+old)
}

// pullShipped is that, for the core file core and any place a project had it at.
func pullShipped(p Proj, d *Dist, theirs, old, core string) (bool, error) {
	info, there, err := p.Lstat(old)
	if err != nil || !there || !info.IsRegular {
		return false, err
	}
	id, there, err := p.Hash(old)
	if err != nil || !there {
		return false, err
	}
	list := d.Git(nil, "--literal-pathspecs", "rev-list", "--objects", "--full-history", theirs, "--", core)
	if list.Err != nil || list.Exit != 0 {
		return false, fmt.Errorf("the history of %s could not be read%s", base.ShownName(core), distSaid(list))
	}
	if strings.Contains(string(list.Stdout), id+" ") {
		return true, nil
	}
	cut := d.Git(nil, "rev-parse", "--is-shallow-repository")
	if cut.Err != nil || cut.Exit != 0 || strings.TrimSuffix(string(cut.Stdout), "\n") != "false" {
		return false, fmt.Errorf("whether a release shipped %s cannot be told: %s may hold only a part of the history%s", base.ShownName(old), base.ShownName(d.Dir()), distSaid(cut))
	}
	return false, nil
}

// pullProjectOpen says why the checkout is not on a settled branch with no apply in flight and no pull whose writes
// are recorded and not delivered; "" when it is.
func pullProjectOpen(w base.World, p Proj) (string, error) {
	out := p.Git(nil, "symbolic-ref", "-q", "HEAD")
	if out.Err != nil || out.Exit > 1 || out.Exit < 0 {
		return "", pullGitFailed("symbolic-ref", out)
	}
	if ref := strings.TrimSuffix(string(out.Stdout), "\n"); !pullBranchSettled(ref) {
		if ref == "" {
			return "the project is on no branch", nil
		}
		return "the project is on an update branch: " + base.ShownName(strings.TrimPrefix(ref, "refs/heads/")), nil
	}
	w.Root = p.Root()
	if applying, err := record.StatefileApplying(w); err != nil || applying {
		return "an apply is not finished", err
	}
	gitDir, err := p.GitDir()
	if err != nil {
		return "", err
	}
	path := pullRunsFile(gitDir, "pull-writes")
	text, there, err := pullReadThere(w, path)
	if err != nil || !there {
		return "", err
	}
	writes, err := pullWritesParse(text)
	if err != nil {
		return "", errors.New(base.ShownName(path) + ": " + err.Error())
	}
	done, there, err := pullReadThere(w, path+".delivered")
	if err != nil || !there || strings.TrimRight(string(done), "\n") != writes.Theirs {
		return "the update to " + writes.Theirs + " is not delivered", err
	}
	return "", nil
}
