package release

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"

	"ai-dlc/internal/base"
)

// What every rule of the backlog push rules is handed, and the scratch space they share.

// backlogLimits are the ceilings of one run of the receipt rules.
type backlogLimits struct {
	ProseClosable   int  // open receipts a prose-only edit can turn green
	Unscorable      int  // open receipts that cannot be scored
	OutOfPopulation int  // open receipts outside the scored population
	Unstable        int  // open receipts that flip between two runs
	CannotMeasure   int  // open receipts that measured nothing
	Unanchored      int  // open receipts that read a file with no anchor asserted first
	Unguarded       int  // open receipts that still measure with a file they read removed
	MinEntries      int  // fewer entries than this is a parse that failed
	TracedRemoval   bool // run the access-time arm
}

// backlogPushLimits are the ceilings of a run with no argument: the push's.
var backlogPushLimits = backlogLimits{ProseClosable: 1, Unscorable: 28, OutOfPopulation: 1, Unstable: 0, MinEntries: 1, TracedRemoval: true}

// backlogPushBase is the ref a run with no argument judges against.
const backlogPushBase = "origin" + "/main"

// backlogRun is one run of the push rules over one ledger.
type backlogRun struct {
	W      base.World
	L      backlogLedger // the live ledger, read and parsed; L.Top is the repository's top
	Common string        // the repository's git common directory, absolute
	Base   string        // the base ref, for messages
	BaseID string        // the commit it named when the run opened, "" when it named none; a fetch meanwhile does not move it
	// MergeBase is the merge-base of BaseID and Head ("" when Base does not resolve or shares no history): a
	// rule that needs it and finds it empty reports that it could not judge; it never passes.
	MergeBase string
	Head      string // HEAD's commit
	Limits    backlogLimits
	// Reentered: this run was started from inside a receipt of a run over this same ledger. No receipt is
	// run then; the rules that only read text still judge.
	Reentered bool
	work      string       // this run's scratch directory, made on first use
	tree      *backlogTree // the checkout made last, used again where it is shown clean
	files     *commitFiles // the files of commits this run has read; filesOf makes it
}

// backlogVerdict is what one group of rules answers.
type backlogVerdict struct {
	Findings []base.Finding // every one is a refusal of the push
	Notes    []string       // lines for Stdout: what was judged and how many
	Err      error          // the group could not run; the verb answers Exit 2
}

// backlogReentryEnv names the variable a run gives every receipt it starts; its value is the ledger's
// identity (backlogReentryKey), so only a run over the same ledger sees itself.
const backlogReentryEnv = "AI_DLC_RELEASE_RECEIPTS_OF"

// backlogReentryKey is a ledger's identity for the re-entry guard: the repository's git common directory
// and the ledger's path under the repository's top.
func backlogReentryKey(common, top, ledger string) string {
	rel := ledger
	if strings.HasPrefix(ledger, top+"/") {
		rel = ledger[len(top)+1:]
	}
	return common + "|" + rel
}

// backlogCommonDir is the absolute git common directory of the repository holding dir.
func backlogCommonDir(w base.World, dir string) (string, error) {
	out := backlogGit(w, dir, "rev-parse", "--git-common-dir")
	if out.Err != nil || out.Exit != 0 {
		return "", fmt.Errorf("the git directory of %s cannot be found", dir)
	}
	c := strings.TrimRight(string(out.Stdout), "\n")
	if !strings.HasPrefix(c, "/") {
		c = filepath.Join(dir, c)
	}
	return base.PhysicalPath(w.FS, w.Cwd, c)
}

const backlogWorkName = "ai-dlc-release-work"

// backlogCheckoutTries is how often a checkout is tried before the run gives up.
const backlogCheckoutTries = 5

var backlogWorkSeq atomic.Int64

// backlogWorkRoot is where the runs of one repository, every checkout of it, make their scratch directories:
// ai-dlc-release-work-<a digest of its git common directory> under the temporary directory the environment names, else under
// /tmp, as the system resolves it. Each repository has its own, so no run lists, sweeps or is shut out of
// another repository's. A receipt runs in a checkout below it, so a place where a receipt could not read
// its own tree is refused.
func backlogWorkRoot(w base.World, common string) (string, error) {
	if common == "" {
		return "", fmt.Errorf("the repository's git common directory is not known, so its scratch root cannot be named")
	}
	tmp := w.Env("TMPDIR")
	if tmp == "" {
		tmp = "/tmp"
	}
	p, asked, err := base.PhysicalPathAsked(w.FS, w.Cwd, tmp)
	if err != nil {
		return "", fmt.Errorf("the temporary directory %s cannot be resolved: %v", tmp, err)
	}
	for _, part := range strings.Split(p+"/"+asked, "/") {
		if part == ".git" {
			return "", fmt.Errorf("the temporary directory %s is inside a git directory; no receipt is run there", p)
		}
	}
	sum := sha256.Sum256([]byte(common))
	return filepath.Join(p, backlogWorkName+"-"+hex.EncodeToString(sum[:8])), nil
}

// backlogWorkOwn says whether root is a directory of its own.
func backlogWorkOwn(w base.World, root string) error {
	if info, err := w.FS.Lstat(root); err != nil || info.IsLink {
		return fmt.Errorf("the scratch root %s is not a directory of its own; no receipt is run there", root)
	}
	return nil
}

// backlogWork returns this run's scratch directory, <the repository's scratch root>/<pid>-<n>,
// making it on first use. It is removed, with every checkout registered under it, when the verb ends; what
// a process that is no longer alive left there is removed first, by a run that can tell which processes
// are.
func (r *backlogRun) backlogWork() (string, error) {
	if r.work != "" {
		return r.work, nil
	}
	root, err := backlogWorkRoot(r.W, r.Common)
	if err != nil {
		return "", err
	}
	if _, err := r.W.FS.Lstat(root); err == nil {
		if err := backlogWorkOwn(r.W, root); err != nil {
			return "", err
		}
	}
	_, sees := r.W.Alive(r.W.Pid)
	if names, err := r.W.FS.ReadDir(root); err == nil && sees {
		for _, name := range names {
			pid, ok := backlogCount(strings.SplitN(name, "-", 2)[0])
			if !ok {
				continue
			}
			if _, alive := r.W.Alive(pid); !alive {
				backlogWorkRemove(r.W, r.L.Top, filepath.Join(root, name))
			}
		}
	}
	dir := filepath.Join(root, strconv.Itoa(r.W.Pid)+"-"+strconv.FormatInt(backlogWorkSeq.Add(1), 10))
	if err := r.W.FS.Mkdir(dir, 0o700); err != nil {
		return "", fmt.Errorf("the scratch directory %s cannot be made: %v", dir, err)
	}
	if err := backlogWorkOwn(r.W, root); err != nil {
		return "", err
	}
	top := r.L.Top
	r.W.AtExit(func(w base.World) { backlogWorkRemove(w, top, dir) })
	r.work = dir
	return dir, nil
}

// backlogWorkRemove removes a scratch directory and the registration of every checkout under it. top is the tree as it was
// when the ledger was opened; a receipt that ran since may have moved it. git then finds no repository there and the
// registrations stay, so the directory is not removed from there but from its own parent, which no receipt is told of.
func backlogWorkRemove(w base.World, top, dir string) {
	if list := backlogGit(w, top, "worktree", "list", "--porcelain"); list.Err == nil && list.Exit == 0 {
		for _, l := range strings.Split(string(list.Stdout), "\n") {
			if p := strings.TrimPrefix(l, "worktree "); p != l && strings.HasPrefix(p, dir+"/") {
				backlogGit(w, top, "worktree", "remove", "--force", "--force", p) // twice: a locked checkout goes too
			}
		}
	}
	w.Run(base.Cmd{Dir: filepath.Dir(dir), Argv: []string{"rm", "-rf", "--", dir}})
	backlogGit(w, top, "worktree", "prune")
}

// backlogCheckout makes a detached checkout of rev under this run's scratch directory and returns its
// path. It is removed with the scratch directory.
func (r *backlogRun) backlogCheckout(rev string) (string, error) {
	work, err := r.backlogWork()
	if err != nil {
		return "", err
	}
	// The name is this process's own, so two runs in one repository never register the same one; a try
	// that fails is cleared away and made again under a new name.
	var out base.Out
	for try := 0; try < backlogCheckoutTries; try++ {
		dir := filepath.Join(work, "co-"+strconv.Itoa(r.W.Pid)+"-"+strconv.FormatInt(backlogWorkSeq.Add(1), 10))
		out = backlogGit(r.W, r.L.Top, "worktree", "add", "--detach", "--quiet", dir, rev)
		if out.Err == nil && out.Exit == 0 {
			return dir, nil
		}
		backlogGit(r.W, r.L.Top, "worktree", "remove", "--force", "--force", dir)
		r.W.Run(base.Cmd{Dir: r.L.Top, Argv: []string{"rm", "-rf", "--", dir}})
		backlogGit(r.W, r.L.Top, "worktree", "prune")
	}
	return "", fmt.Errorf("a checkout of %s could not be made in %d tries: %s", rev, backlogCheckoutTries, strings.TrimRight(string(out.Stderr), "\n"))
}

// backlogReceiptCmd is the command that runs a receipt's one-liner in dir: the shell under the receipt
// name, nothing on standard input, the caller's git variables dropped, and the re-entry variable set. It runs in a
// process group of its own and first writes that group's number to pidFile.
func (r *backlogRun) backlogReceiptCmd(dir, text, pidFile string) base.Cmd {
	return base.Cmd{
		Dir:      dir,
		Argv:     []string{"bash", "-c", `printf %s "$$" > "$2"; set -- "$1"; set -uo pipefail; eval "$1"`, backlogReceiptName, text, pidFile},
		Unset:    backlogGitUnset,
		OwnGroup: true, // with Group as it is, the shell leads its group, so its pid is the group's number
		Env:      append(goTestEnv(r.W), backlogReentryEnv+"="+backlogReentryKey(r.Common, r.L.Top, r.L.Path)),
	}
}
