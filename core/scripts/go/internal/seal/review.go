package seal

import (
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// ReviewPlace is where git puts a file: what a review shard's row is keyed on, and whose ledger holds it.
type ReviewPlace struct {
	File  string // the file, with no link in its directory
	Top   string // the physical root of the worktree that holds it: the row's root
	Rel   string // its path from that root: the row's path
	State string // the MAIN checkout's state directory, whose ledger holds the row, by the name git gave
	// The root and the path by the names they were asked for, where the file is a review shard by those too
	// and they are not the ones above: the shard is then judged under both. "" where it is not.
	namedTop, namedRel string
	// It is a review shard by its stored names alone: by those it was asked for it is none, so nothing is
	// recorded for it and no comparison of it answers "sound".
	storedOnly bool
}

// asked is the path and the root a row of the shard carries: by the names the shard was asked for.
func (l ReviewPlace) asked() (rel, top string) {
	if l.namedRel != "" {
		return l.namedRel, l.namedTop
	}
	return l.Rel, l.Top
}

// ReviewAnswer is what the comparison of one review shard says.
type ReviewAnswer struct {
	Status string // ReviewSound, ReviewRefused or ReviewNoRow
	Text   string // one sentence naming the file: why, and for a refusal the remedy
	Place  ReviewPlace
	Row    record.ArtifactSeal // the newest row, when HasRow
	HasRow bool
	Have   string // the shard's sha256 on disk; "" when it could not be read
}

// gitTimeout bounds each of the two questions asked of git, so that the recording check cannot hold a tool call.
const gitTimeout = 20 * time.Second

// gitUnset is dropped from the environment of every git started here: an inherited value would point the
// question at another repository.
var gitUnset = base.GitVars()

// gitAsk is git's one-line answer. ok is false when it gave none; failed then says that git did not run to its
// end, which is no answer about the directory.
func gitAsk(w base.World, dir string, args ...string) (answer string, ok, failed bool) {
	out := w.Run(base.Cmd{Dir: dir, Argv: append([]string{"git"}, args...), Unset: gitUnset, Timeout: gitTimeout})
	answer = strings.TrimRight(string(out.Stdout), "\n")
	return answer, out.Err == nil && out.Exit == 0 && answer != "", out.Err != nil
}

// ReviewAsked is what git said of where review shards lie, for a caller that places more than one in one call: each
// answer under its question and the directory it was asked in. A failure is not kept. The empty value has asked nothing.
// It holds while the call runs nothing that can move a repository. That another program meanwhile makes such a directory
// part of another repository, or of none, is not seen; a worktree whose directory is gone is.
type ReviewAsked struct{ kept map[string]string }

// ask is gitAsk, asked once.
func (a *ReviewAsked) ask(w base.World, dir string, args ...string) (answer string, ok, failed bool) {
	key := strings.Join(args, " ") + "\x00" + dir
	if answer, ok = a.kept[key]; ok {
		return answer, true, false
	}
	answer, ok, failed = gitAsk(w, dir, args...)
	if ok && strings.HasPrefix(answer, "/") { // a place that is no full path is no answer
		if a.kept == nil {
			a.kept = map[string]string{}
		}
		a.kept[key] = answer
	}
	return answer, ok, failed
}

// isDir says whether a directory is at a path. The error is a path that could not be looked at: that is neither.
func isDir(w base.World, path string) (bool, error) {
	info, err := w.FS.Stat(path)
	if err != nil {
		if base.NothingThere(err) {
			return false, nil
		}
		return false, err
	}
	return info.IsDir, nil
}

// inRepository says whether a .git stands in a directory or above it, or cannot be looked for: a git that names
// no worktree there has failed, and has not said that there is none.
func inRepository(w base.World, dir string) bool {
	for {
		if _, err := w.FS.Lstat(strings.TrimRight(dir, "/") + "/.git"); !base.NothingThere(err) {
			return true
		}
		if dir == "/" || dir == "." {
			return false
		}
		dir, _ = splitPath(dir)
	}
}

// ReviewLocate asks git which worktree holds a file and where the main checkout is. The row of a shard a
// reviewer wrote in a dev worktree is in the MAIN checkout's ledger, found beside the common git
// directory, never in the worktree's own copy of the state directory, which is tracked and stale. The
// error is a Fault with CauseEnvironment: git cannot place the file. This is the only function of the
// package besides ReviewShard, ReviewAsked.Shard, RecordTool and the verbs that starts a command.
func ReviewLocate(w base.World, file string) (ReviewPlace, error) {
	w.FS = base.NamesKept(w.FS)
	loc, _, err := reviewLocate(w, file, new(ReviewAsked))
	return loc, err
}

// reviewLocate is ReviewLocate; unresolved says the error is a path that is there, or may be, and cannot be
// resolved, not a file git knows no worktree for.
func reviewLocate(w base.World, file string, asked *ReviewAsked) (_ ReviewPlace, unresolved bool, _ error) {
	phys, named, err := physicalNamed(w, file)
	if err != nil {
		return ReviewPlace{}, !base.NothingThere(err), fault(CauseEnvironment, "%s cannot be placed in a git worktree: %v", base.ShownName(file), err)
	}
	// git is asked in the deepest directory above the file that exists, so a shard whose own directory was
	// removed is still placed in its worktree, and compared as a file that is gone.
	d, _ := splitPath(phys)
	for d != "/" {
		dir, err := isDir(w, d)
		if err != nil {
			return ReviewPlace{}, true, fault(CauseEnvironment, "%s cannot be placed in a git worktree: %v", base.ShownName(file), err)
		}
		if dir {
			break
		}
		d, _ = splitPath(d)
	}
	loc := ReviewPlace{File: phys}
	top, ok, failed := asked.ask(w, d, "rev-parse", "--show-toplevel")
	if !ok {
		return ReviewPlace{}, failed || inRepository(w, d), fault(CauseEnvironment, "%s cannot be placed in a git worktree: git cannot name the worktree holding it", base.ShownName(file))
	}
	var topNamed string
	if loc.Top, topNamed, err = base.PhysicalPathAsked(w.FS, w.Cwd, top); err == nil {
		ok, err = isDir(w, loc.Top)
	}
	if err != nil || !ok {
		return ReviewPlace{}, err != nil, fault(CauseEnvironment, "%s cannot be placed in a git worktree: its worktree root %s does not resolve", base.ShownName(file), base.ShownName(top))
	}
	// Under it by the names it was asked for as well: a shard named by others above its root is not placed.
	loc.Rel, ok = under(loc.File, loc.Top)
	relNamed, spelled := under(named, topNamed)
	if !ok || !spelled {
		return ReviewPlace{}, false, fault(CauseEnvironment, "%s cannot be placed in a git worktree: it is not under its worktree root %s", base.ShownName(file), base.ShownName(topNamed))
	}
	switch {
	case !SealedReview(relNamed):
		loc.storedOnly = SealedReview(loc.Rel)
	case !SealedReview(loc.Rel): // a review shard by the names it was asked for alone: judged by those
		loc.Top, loc.Rel = topNamed, relNamed
	case loc.Rel != relNamed || loc.Top != topNamed:
		loc.namedTop, loc.namedRel = topNamed, relNamed
	}
	// Where directories were missing, the worktree git named may be an outer one: the file's own worktree,
	// nested in it, is gone. Only a path that is still a review shard under the root git named is placed.
	if at, _ := splitPath(phys); d != at && !SealedReview(loc.Rel) {
		return ReviewPlace{}, false, fault(CauseEnvironment, "%s cannot be placed in a git worktree: its directory does not exist, and under %s it is no review shard", base.ShownName(file), base.ShownName(loc.Top))
	}
	common, ok, _ := asked.ask(w, loc.Top, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if !ok || !strings.HasPrefix(common, "/") { // git has just named the worktree, so this is a failure
		return ReviewPlace{}, true, fault(CauseEnvironment, "%s cannot be placed in a git worktree: git cannot name its common git directory", base.ShownName(file))
	}
	if _, common, err = base.PhysicalPathAsked(w.FS, w.Cwd, common); err == nil {
		ok, err = isDir(w, common)
	}
	if err != nil || !ok {
		return ReviewPlace{}, err != nil, fault(CauseEnvironment, "%s cannot be placed in a git worktree: its common git directory does not resolve", base.ShownName(file))
	}
	main, _ := splitPath(common)
	loc.State = strings.TrimRight(main, "/") + "/" + record.OutputName
	return loc, false, nil
}

// ReviewShard compares a review shard with its newest row. Sound, refused (the reviewer is dispatched
// again), and under legacy "no row" are answers; an error is a Fault and none of them: git cannot place
// the file or the ledger cannot be read (the lead repairs the checkout), or the file is no review shard.
func ReviewShard(w base.World, file string, legacy bool) (ReviewAnswer, error) {
	return new(ReviewAsked).Shard(w, file, legacy)
}

// Shard is ReviewShard for a caller that compares more than one shard in one call. The ledger, the shard and the names on
// its path are read anew for each.
func (a *ReviewAsked) Shard(w base.World, file string, legacy bool) (ReviewAnswer, error) {
	w.FS = base.NamesKept(w.FS)
	info, err := w.FS.Stat(file)
	if err != nil && !base.NothingThere(err) {
		return ReviewAnswer{}, fault(CauseEnvironment, "%s cannot be looked at: %v", base.ShownName(file), err)
	}
	if err != nil || info.IsDir {
		return ReviewAnswer{Status: ReviewRefused, Text: base.ShownName(file) + " is not a file; " + remedy(record.EngineDir(w), "", reviewRemedyPath, "")}, nil
	}
	loc, _, err := reviewLocate(w, file, a)
	if err != nil {
		return ReviewAnswer{}, err
	}
	if !SealedReview(loc.Rel) || loc.storedOnly {
		return ReviewAnswer{}, fault(CauseUsage, "%s is %s under its worktree root, which is no review shard", base.ShownName(file), base.ShownName(loc.Rel))
	}
	return reviewAt(w, file, loc, legacy)
}

// reviewRemedyPath is a path the remedy for a review shard is chosen by.
const reviewRemedyPath = "docs" + "/reviews/s0/shards/x/x.md"

// reviewAt compares a shard that git has placed. One that was asked for by other names than the stored ones
// is judged by its rows under each, and the stricter answer stands.
func reviewAt(w base.World, file string, loc ReviewPlace, legacy bool) (ReviewAnswer, error) {
	for _, rel := range []string{loc.Rel, loc.namedRel} {
		if odd := oddPath(rel); odd != "" {
			return ReviewAnswer{}, oddName(rel, odd)
		}
	}
	p, err := stateOf(w, loc.State)
	if err != nil {
		return ReviewAnswer{}, err
	}
	var rows []record.ArtifactRow
	if p.exists {
		if rows, err = ledger(p); err != nil {
			return ReviewAnswer{}, err
		}
	}
	judge := func(rel, top string) (ReviewAnswer, error) {
		f := reviewFacts{File: file, Rel: rel, Top: top, Ledger: record.ArtifactLedgerPath(p.world), Legacy: legacy}
		f.Newest, f.Tool, f.Has, f.HasTool = reviewPick(rows, rel, top)
		if f.Has {
			var err error
			if f.Data, f.Have, _, err = hashFile(w, loc.File); err != nil {
				return ReviewAnswer{}, err
			}
		}
		ans := ReviewAnswer{Place: loc, Row: f.Newest, HasRow: f.Has, Have: f.Have}
		// The engine is asked for only for a refusal: asking looks at the tree, which a sound shard has no call for.
		if ans.Status, ans.Text = reviewJudge("", f); ans.Status == ReviewRefused {
			ans.Status, ans.Text = reviewJudge(record.EngineDir(w), f)
		}
		return ans, nil
	}
	ans, err := judge(loc.Rel, loc.Top)
	if err != nil {
		return ReviewAnswer{}, err
	}
	if loc.namedRel != "" {
		rank := map[string]int{ReviewSound: 1, ReviewNoRow: 2, ReviewRefused: 3}
		as, err := judge(loc.namedRel, loc.namedTop)
		if err != nil {
			return ReviewAnswer{}, err
		}
		if rank[as.Status] > rank[ans.Status] {
			ans = as
		}
	}
	return ans, nil
}
