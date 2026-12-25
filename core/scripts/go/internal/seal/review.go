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
	State string // the MAIN checkout's state directory, whose ledger holds the row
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
// question at another repository (a git hook exports all three).
var gitUnset = []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR"}

func gitAsk(w base.World, dir string, args ...string) (string, bool) {
	out := w.Run(base.Cmd{Dir: dir, Argv: append([]string{"git"}, args...), Unset: gitUnset, Timeout: gitTimeout})
	answer := strings.TrimRight(string(out.Stdout), "\n")
	return answer, out.Err == nil && out.Exit == 0 && answer != ""
}

func isDir(w base.World, path string) bool {
	info, err := w.FS.Stat(path)
	return err == nil && info.IsDir
}

// ReviewLocate asks git which worktree holds a file and where the main checkout is. The row of a shard a
// reviewer wrote in a dev worktree is in the MAIN checkout's ledger, found beside the common git
// directory, never in the worktree's own copy of the state directory, which is tracked and stale. The
// error is a Fault with CauseEnvironment: git cannot place the file. This is the only function of the
// package besides ReviewShard, RecordTool and the verbs that starts a command.
func ReviewLocate(w base.World, file string) (ReviewPlace, error) {
	phys, err := physicalFile(w, file)
	if err != nil {
		return ReviewPlace{}, fault(CauseEnvironment, "%s cannot be placed in a git worktree: %v", file, err)
	}
	// git is asked in the deepest directory above the file that exists, so a shard whose own directory was
	// removed is still placed in its worktree, and compared as a file that is gone.
	d, _ := splitPath(phys)
	for !isDir(w, d) && d != "/" {
		d, _ = splitPath(d)
	}
	loc := ReviewPlace{File: phys}
	top, ok := gitAsk(w, d, "rev-parse", "--show-toplevel")
	if !ok {
		return ReviewPlace{}, fault(CauseEnvironment, "%s cannot be placed in a git worktree: git cannot name the worktree holding it", file)
	}
	if loc.Top, err = base.PhysicalPath(w.FS, w.Cwd, top); err != nil || !isDir(w, loc.Top) {
		return ReviewPlace{}, fault(CauseEnvironment, "%s cannot be placed in a git worktree: its worktree root %s does not resolve", file, top)
	}
	if loc.Rel, ok = under(loc.File, loc.Top); !ok {
		return ReviewPlace{}, fault(CauseEnvironment, "%s cannot be placed in a git worktree: it is not under its worktree root %s", file, loc.Top)
	}
	// Where directories were missing, the worktree git named may be an outer one: the file's own worktree,
	// nested in it, is gone. Only a path that is still a review shard under the root git named is placed.
	if at, _ := splitPath(phys); d != at && !SealedReview(loc.Rel) {
		return ReviewPlace{}, fault(CauseEnvironment, "%s cannot be placed in a git worktree: its directory does not exist, and under %s it is no review shard", file, loc.Top)
	}
	common, ok := gitAsk(w, loc.Top, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if !ok || !strings.HasPrefix(common, "/") {
		return ReviewPlace{}, fault(CauseEnvironment, "%s cannot be placed in a git worktree: git cannot name its common git directory", file)
	}
	if common, err = base.PhysicalPath(w.FS, w.Cwd, common); err != nil || !isDir(w, common) {
		return ReviewPlace{}, fault(CauseEnvironment, "%s cannot be placed in a git worktree: its common git directory does not resolve", file)
	}
	main, _ := splitPath(common)
	loc.State = strings.TrimRight(main, "/") + "/" + record.OutputName
	return loc, nil
}

// ReviewShard compares a review shard with its newest row. Sound, refused (the reviewer is dispatched
// again), and under legacy "no row" are answers; an error is a Fault and none of them: git cannot place
// the file or the ledger cannot be read (the lead repairs the checkout), or the file is no review shard.
func ReviewShard(w base.World, file string, legacy bool) (ReviewAnswer, error) {
	if info, err := w.FS.Stat(file); err != nil || info.IsDir {
		return ReviewAnswer{Status: ReviewRefused, Text: file + " is not a file; " + remedy("", reviewRemedyPath)}, nil
	}
	loc, err := ReviewLocate(w, file)
	if err != nil {
		return ReviewAnswer{}, err
	}
	if !SealedReview(loc.Rel) {
		return ReviewAnswer{}, fault(CauseUsage, "%s is %s under its worktree root, which is no review shard", file, loc.Rel)
	}
	return reviewAt(w, file, loc, legacy)
}

// reviewRemedyPath is a path the remedy for a review shard is chosen by.
const reviewRemedyPath = "docs" + "/reviews/s0/shards/x/x.md"

// reviewAt compares a shard that git has placed.
func reviewAt(w base.World, file string, loc ReviewPlace, legacy bool) (ReviewAnswer, error) {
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
	f := reviewFacts{File: file, Rel: loc.Rel, Top: loc.Top, Ledger: record.ArtifactLedgerPath(p.world), Legacy: legacy}
	f.Newest, f.Tool, f.Has, f.HasTool = reviewPick(rows, loc.Rel, loc.Top)
	if f.Has {
		f.Data, f.Have, _ = hashFile(w, loc.File)
	}
	ans := ReviewAnswer{Place: loc, Row: f.Newest, HasRow: f.Has, Have: f.Have}
	ans.Status, ans.Text = reviewJudge(f)
	return ans, nil
}
