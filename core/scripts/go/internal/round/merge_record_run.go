package round

import (
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
	"sync/atomic"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/shard"
)

func init() {
	base.Register(base.Verb{
		Name:  MergeRecordRunVerb,
		Usage: "<qa shard-dir> [--dir <relative subdir>] -- <invocation...> | <serial review file> --frozen <go-signal sha> [--dir <relative subdir>] -- <invocation...>",
		Run:   MergeRecordRun,
	})
}

// mergeRecordRunPlace is whose run it is: the frozen worktree and sha, and the story's record.
type mergeRecordRunPlace struct {
	repo          mergeLeadPlace // where the record is asked from
	worktree, sha string
	sprint, index string
	name          string // what the record's keys carry
}

// MergeRecordRun runs a story's canonical test command in the frozen worktree and writes what it left into the
// story's lead record: the sha, the exit, the directory, the command and the run's own summary line. The command
// may not narrow the canonical collection, and the worktree must stand at the frozen sha before and after it. The run's exit is
// recorded and never refused on; output with no summary line is, and then nothing is recorded. The capture file
// (standard output and standard error as one stream, in the order written, up to the command's end) is kept for the
// caller, and the summary line is read from that stream.
//
// With an admission probe declared the command runs with the box's suite lock held or not at all: one try at the lock
// and one run of the probe. Not admitted is exit 1 with nothing recorded, and the command that waits in the box's
// queue is printed on a line of its own. Inside an admitted suite, as under session admit, the command runs at once.
func MergeRecordRun(w base.World, args []string) base.Result {
	a, ok := mergeRecordRunParse(args)
	if !ok {
		return base.Usage(w, MergeRecordRunVerb)
	}
	if s, broken := mergeRecordRunBreak(a); broken {
		return mergeRecordRefuseBreak(w, MergeRecordRunVerb, s)
	}
	if mergeRecordRunDirOut(a.dir) {
		return mergeRecordRefuse(w, 1, "%s --dir '%s' is absolute or climbs out with '..'; name the subdirectory of the frozen worktree the canonical run starts in",
			MergeRecordRunVerb, a.dir)
	}
	var r mergeRecordRunReady
	if res := mergeRecordRunAsk(w, a, &r); res.Exit != 0 {
		return res
	}
	if record.SuiteProbeDeclared(w) == "" {
		return mergeRecordRunDo(w, a, r, false)
	}
	var res base.Result
	ans := record.SuiteQueued(w, MergeRecordRunVerb, false, func() {
		// The probe is a command of the project, so it ended what git said before it: under the lock all is asked again.
		var again mergeRecordRunReady
		if res = mergeRecordRunAsk(w, a, &again); res.Exit == 0 {
			res = mergeRecordRunDo(w, a, again, true)
		}
	})
	switch ans.Outcome {
	case record.SuiteRan:
		return res
	case record.SuiteRefused:
		engine, err := mergeEngineDir(w)
		if err != nil {
			return mergeRecordRefuse(w, 2, "%s: the canonical run was not started and nothing was recorded: %s; the command that waits in the box's suite queue cannot be printed: %v", MergeRecordRunVerb, ans.Reason, err)
		}
		// The command is alone on its line: what follows it there would be handed to the canonical invocation.
		fmt.Fprintf(w.Stdout, "REFUSED: %s: the canonical run was not started and nothing was recorded: %s. Run it through the box's suite queue, with the next line:\n%s\n",
			MergeRecordRunVerb, base.ShownName(ans.Reason), mergeRecordRunWrapped(engine, r.place.sprint, mergeRecordRunWords(a)...))
		return base.Result{Exit: 1}
	}
	return mergeRecordRefuse(w, 2, "%s: the canonical run was not started and nothing was recorded: %s", MergeRecordRunVerb, ans.Reason)
}

// mergeRecordRunReady is a run that may start: whose it is, the story's record, the directory and the command as it is
// recorded.
type mergeRecordRunReady struct {
	place                 mergeRecordRunPlace
	path, dir, invocation string
}

// mergeRecordRunAsk asks all that can refuse the run before it starts, and fills r. Any exit but 0 is the answer,
// already printed.
func mergeRecordRunAsk(w base.World, a mergeRecordRunArgs, r *mergeRecordRunReady) base.Result {
	place := mergeRecordRunSerial
	is, err := mergeAdvPlaceIsDir(w, a.target)
	if err != nil {
		return mergeRecordRefuse(w, 2, "%s: %s cannot be read: %v", MergeRecordRunVerb, a.target, err)
	}
	if is {
		place = mergeRecordRunShards
	}
	p, err := place(w, a)
	if err != nil {
		return mergeRecordRefuseErr(w, err)
	}
	name, ok := record.MergeLeadName(p.sprint, p.index)
	if !ok {
		return mergeRecordRefuse(w, 1, "%s names no story index the lead record can be keyed on", a.target)
	}
	path, err := p.repo.path(w, name)
	if err != nil {
		return mergeRecordRefuse(w, 2, "%s: '%s' names no lead record under the git common dir of %s", MergeRecordRunVerb, name, p.repo.at)
	}
	head, err := mergeGitCommit(w, p.worktree, "HEAD")
	if err != nil {
		return mergeRecordRefuse(w, 2, "%s: the frozen worktree cannot be asked: %v; nothing was recorded", MergeRecordRunVerb, err)
	}
	if p.sha == "" || head != p.sha {
		return mergeRecordRefuse(w, 1, "%s: the frozen worktree %s is at HEAD %s, not the frozen sha %s, so the run would test other code; nothing was recorded. Check out the frozen sha there (nothing else mutates the frozen worktree) and run it again",
			MergeRecordRunVerb, p.worktree, mergePathOr(head, "<none>"), mergePathOr(p.sha, "<none>"))
	}
	dir := p.worktree
	if a.dir != "" {
		dir += "/" + a.dir
	}
	if is, err = mergeAdvPlaceIsDir(w, dir); err != nil {
		return mergeRecordRefuse(w, 2, "%s: %s cannot be read: %v; nothing was recorded", MergeRecordRunVerb, dir, err)
	}
	if !is {
		return mergeRecordRefuse(w, 1, "%s: %s is not a directory of the frozen worktree; nothing was recorded", MergeRecordRunVerb, dir)
	}
	if _, broken := mergeRecordBreak(dir); broken { // the manifest's worktree
		return mergeRecordRefuse(w, 1, "%s: the directory %q holds a line break; the lead record keeps one line per key", MergeRecordRunVerb, dir)
	}
	invocation := mergeRecordRunInvocation(a.argv)
	conv, _, err := mergeReviewCanonConventions(w, p.worktree)
	if err != nil {
		return mergeRecordRefuse(w, 2, "%s: %v; nothing was run or recorded", MergeRecordRunVerb, err)
	}
	if canonical, reason := shard.PartRunFilter("`"+invocation+"`", conv); !canonical {
		reason, _, _ = strings.Cut(reason, "\n")
		return mergeRecordRefuse(w, 1, "%s: the check half would refuse this record: `%s` %s (RUN-FILTER, the rule the check holds the recorded invocation to); nothing was run or recorded",
			MergeRecordRunVerb, invocation, reason)
	}
	*r = mergeRecordRunReady{place: p, path: path, dir: dir, invocation: invocation}
	return base.Result{}
}

// mergeRecordRunDo runs the command and records what it left. locked says that this call holds the box's suite lock.
func mergeRecordRunDo(w base.World, a mergeRecordRunArgs, r mergeRecordRunReady, locked bool) base.Result {
	p, path, dir, invocation := r.place, r.path, r.dir, r.invocation
	capture, err := mergeRecordRunCaptureDir(w)
	if err != nil {
		return mergeRecordRefuse(w, 2, "%s: mktemp failed", MergeRecordRunVerb)
	}
	capture += "/capture.txt"

	output, left, started, err := mergeRecordRunStart(w, dir, capture, a.argv, locked)
	if err != nil {
		return mergeRecordRefuse(w, 2, "%s: the run exited %d and its output cannot be written to %s; nothing was recorded", MergeRecordRunVerb, left, capture)
	}
	// The run is a command of the project, so it ended what git said before it. HEAD is asked again. Where the record lies is
	// not: a run that took the shared git directory away leaves a worktree in which this question fails, and nothing is
	// recorded. One that puts another repository with the same commit in its place is not guarded against.
	now, err := mergeGitCommit(w, p.worktree, "HEAD")
	if err != nil {
		return mergeRecordRefuse(w, 2, "%s: the frozen worktree cannot be asked after the run: %v; nothing was recorded (the output is in %s)", MergeRecordRunVerb, err, capture)
	}
	if now != p.sha {
		return mergeRecordRefuse(w, 1, "%s: HEAD of the frozen worktree %s moved during the run, from %s to %s; nothing was recorded (the output is in %s). Check out the frozen sha there and run it again with a command that leaves HEAD where it is",
			MergeRecordRunVerb, p.worktree, p.sha, mergePathOr(now, "<none>"), capture)
	}
	summary, ok := mergeRecordRunSummary(output)
	if !ok || !started {
		return mergeRecordRefuse(w, 1, "%s: the run exited %d and its output (%s) carries no summary line with a count, so it timed out, was interrupted or never finished; nothing was recorded. Run it again to completion",
			MergeRecordRunVerb, left, capture)
	}
	key, exit := mergeRecordRunKey(p.name), strconv.Itoa(left)
	if err := record.MergeLeadPutMany(w, path, []record.MergeLeadLine{
		{Key: key + ".sha", Value: p.sha},
		{Key: key + ".exit", Value: exit},
		{Key: key + ".dir", Value: dir},
		{Key: key + ".invocation", Value: invocation},
		{Key: key + ".result", Value: summary},
	}); err != nil {
		return mergeRecordRefuse(w, 2, "%s: cannot write the run record %s: %v", MergeRecordRunVerb, path, err)
	}
	fmt.Fprintf(w.Stdout, "RECORDED-RESULT: %s\n", summary)
	fmt.Fprintf(w.Stdout, "RECORDED-RUN: %s (in %s, sha %s)\n", invocation, base.ShownName(dir), p.sha)
	mergeSay(w.Stdout, "RECORDED-CAPTURE: %s (exit %s, record %s key %s)", capture, exit, path, key)
	return base.Result{Values: map[string]string{
		"record": path, "sha": p.sha, "exit": exit, "capture": capture, "invocation": invocation, "summary": summary,
	}}
}

// mergeRecordRunShards reads the place of a sharded QA's run off its shard directory and manifest.
func mergeRecordRunShards(w base.World, a mergeRecordRunArgs) (p mergeRecordRunPlace, err error) {
	if a.frozen != "" {
		return p, mergePathRefuse(1, "%s --frozen is read only with a serial review file; a shard directory's frozen sha is its manifest's", MergeRecordRunVerb)
	}
	d, err := mergeRecordOpen(w, a.target, MergeRecordRunVerb, MergeRecordRunVerb+" takes the shard directory the gate-2 partition wrote")
	if err != nil {
		return p, err
	}
	f, err := d.fields("worktree", "sha")
	if err != nil {
		return p, err
	}
	if !mergeRecordHex(f[1]) {
		return p, mergePathRefuse(1, "%s names '%s', not a full hex object name", d.file, f[1])
	}
	idx, err := d.index(f[1])
	return mergeRecordRunPlace{repo: d.lead, worktree: f[0], sha: f[1], sprint: d.sprint, index: idx, name: d.name}, err
}

// mergeRecordRunSerial reads it off a serial validation file's path. The file need not be there yet; its sprint
// directory must, in the frozen worktree. The frozen sha is the one given, taken as it is: a sha read off the
// worktree would be compared with itself.
func mergeRecordRunSerial(w base.World, a mergeRecordRunArgs) (p mergeRecordRunPlace, err error) {
	parent := mergePathDirname(a.target)
	at, err := mergePathDir(w, parent)
	if err != nil {
		return p, mergePathRefuse(mergePathExitOf(err), "the directory of %s does not exist; %s takes the shard directory or the serial validation file's path at %ss<N>/ in the frozen worktree",
			a.target, MergeRecordRunVerb, mergePathReviews)
	}
	top, err := mergePathTop(w, at)
	if err != nil {
		return p, mergePathRefuse(mergePathExitOf(err), "%s is not inside a git worktree; %s takes the serial validation file's path in the frozen worktree", a.target, MergeRecordRunVerb)
	}
	lead, err := mergePathLeadCheckout(w, top, MergeRecordRunVerb+": the review's repository")
	if err != nil {
		return p, err
	}
	sprint, ok := mergePathReviewSprint(parent)
	if !ok || at != top+"/"+mergePathReviews+"s"+sprint {
		return p, mergePathRefuse(1, "%s is not at %ss<N>/ in its own repository %s; pass the validation file's path qa.md names", a.target, mergePathReviews, top)
	}
	switch {
	case a.frozen == "":
		return p, mergePathRefuse(1, "%s on a serial review file takes --frozen <the full go-signal sha>", MergeRecordRunVerb)
	case !mergeRecordHex(a.frozen):
		return p, mergePathRefuse(1, "%s --frozen '%s' is not a full lowercase hex sha; pass the full sha of the gate-2 go-signal", MergeRecordRunVerb, a.frozen)
	case !record.PartDiffFullSha(a.frozen):
		return p, mergePathRefuse(1, "%s --frozen '%s' is not a full sha; pass the full sha of the gate-2 go-signal", MergeRecordRunVerb, a.frozen)
	}
	name := mergePathBase(a.target)
	return mergeRecordRunPlace{repo: lead, worktree: top, sha: a.frozen, sprint: sprint, index: mergeRecordFileIndex(name), name: name}, nil
}

// mergeRecordRunCaptures counts the capture directories this process made.
var mergeRecordRunCaptures atomic.Int64

// mergeRecordRunCaptureDir makes a new directory in the one for temporary files. Nothing takes it away.
func mergeRecordRunCaptureDir(w base.World) (string, error) {
	tmp := w.Env("TMPDIR")
	if tmp == "" {
		tmp = "/tmp"
	}
	if _, err := mergePathDir(w, tmp); err != nil {
		return "", err
	}
	for {
		dir := fmt.Sprintf("%s/record-run.%d.%d", tmp, w.Pid, mergeRecordRunCaptures.Add(1))
		_, err := w.FS.Lstat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			return dir, w.FS.Mkdir(dir, 0o700)
		}
		if err != nil {
			return "", err
		}
	}
}

// mergeReadFS keeps the first Stat that failed for another reason than that nothing is there.
type mergeReadFS struct {
	base.FS
	failed *error
}

func (f mergeReadFS) Stat(path string) (base.Info, error) {
	st, err := f.FS.Stat(path)
	if err != nil && !base.NothingThere(err) && *f.failed == nil {
		*f.failed = fmt.Errorf("the place of this program cannot be told: %w", err)
	}
	return st, err
}

// mergeEngineDir is record.EngineDir for a command that is printed to be run. The error: a read it rests on failed, so the
// place it would name is a guess.
func mergeEngineDir(w base.World) (string, error) {
	var failed error
	w.FS = mergeReadFS{w.FS, &failed}
	dir := record.EngineDir(w)
	return dir, failed
}
