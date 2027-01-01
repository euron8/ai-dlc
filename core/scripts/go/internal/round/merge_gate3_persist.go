package round

import (
	"fmt"
	"slices"
	"strings"
	"sync/atomic"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// mergeGate3Persisted is what became of a story's review records. Go: gate 3 may start. Void: the freeze does not
// hold, so the story's own `next:` line is not to be run. Gate3 is none, or queued under a live gate.
type mergeGate3Persisted struct {
	Go, Void       bool
	Index          string // the story as its gate-2 plan spells it; "" when there is none
	Persist, Gate3 string
}

// mergeGate3Persist commits a story's gate-1 and gate-2 review records in its frozen worktree, once both are there,
// and prints the outcome. It refuses a worktree holding any other change, one whose freeze does not hold,
// and a story with a plan that is there and cannot be read.
func mergeGate3Persist(w base.World, sprint, story string) mergeGate3Persisted {
	say := func(format string, a ...any) { mergeSay(w.Stdout, format, a...) }
	out := mergeGate3Persisted{Persist: mergeGate3None, Gate3: mergeGate3None}
	p, found, err := mergeFreezePlansOf(w, sprint, story)
	out.Index = p.Two.Index
	refused := func(why string) mergeGate3Persisted {
		say("PERSIST-REFUSED: %s", why)
		out.Persist = mergeGate3PersistNotRun
		return out
	}
	deferred := func(idx, format string, a ...any) mergeGate3Persisted {
		say("PERSIST-DEFERRED: %s waiting for %s", idx, fmt.Sprintf(format, a...))
		out.Persist = mergeGate3PersistWaits
		return out
	}
	if err != nil {
		return refused(err.Error())
	}
	switch found {
	case mergeFreezeFoundNoDir:
		return out
	case mergeFreezeFoundNoPlan:
		return deferred(story, "qa")
	case mergeFreezeFoundNoWorktree:
		return refused(p.Two.Path + " names no worktree")
	}
	if p.One.Forms > 1 {
		return refused("gate-1 plans of " + out.Index + " sit under more than one index form")
	}
	rels, waits, err := mergeGate3PersistRecords(w, p)
	if err != nil {
		return refused(err.Error())
	}
	if len(waits) > 0 {
		return deferred(out.Index, "%s", strings.Join(waits, " and "))
	}
	records, why := mergeGate3PersistSet(w, p, rels)
	if why != "" {
		return refused(why)
	}
	rec := mergeFreezeRecord{Rel: p.record()}
	if rec.Rel != "" {
		rec.Shown, rec.Path = p.Tree.Given+"/"+rec.Rel, p.Tree.At+"/"+rec.Rel
	}
	judged := ""
	if len(records) > 0 {
		if judged, err = mergeGitCommit(w, p.Tree.At, "HEAD"); err != nil {
			return refused(err.Error())
		}
	}
	class, why, err := mergeFreezeAsk(w, p, rec)
	if err != nil {
		return refused(err.Error())
	}
	switch class {
	case mergeFreezeHeld:
	case mergeFreezeDeferred:
		return deferred(out.Index, "qa (%s, %s)", why, p.repin(p.Tree.Given))
	default:
		out.Void = true
		return refused("FREEZE-VOID: " + why)
	}
	nonces, err := mergeGate3PersistNonces(w, p)
	if err != nil {
		return refused(err.Error())
	}
	if len(records) == 0 {
		out.Go = true
		return out
	}
	if line := mergeGate3PersistLive(w, p.Two.Index, nonces); line != "" {
		say("%s", line)
		out.Gate3 = mergeGate3Queued
		return out
	}
	// Asked again directly before the commit: another process can have moved HEAD since the freeze was judged.
	before, err := mergeGitCommit(w, p.Tree.At, "HEAD")
	if err != nil {
		return refused(err.Error())
	}
	if before != judged {
		return refused("HEAD of the frozen worktree " + p.Tree.Given + " moved from " + judged + " to " + before + " while the freeze was judged; nothing was committed")
	}
	if failed, bad := mergeGate3PersistCommit(w, p.Tree, out.Index, records); bad {
		return refused("commit failed: " + failed)
	}
	after, err := mergeGitCommit(w, p.Tree.At, "HEAD") // the commit moved it
	if err != nil {
		return refused("the records are committed after " + before + ", but the new commit cannot be named: " + err.Error())
	}
	say("PERSISTED: %s sha=%s parent=%s paths=%d", out.Index, after, before, len(records))
	out.Go, out.Persist = true, mergeGate3PersistDone
	return out
}

// mergeGate3PersistRecords is the review files both gates of the story wrote, and the gates whose file is neither in
// the worktree nor in the root. An empty file is the one a seat at work keeps there, and no record of its gate yet. The
// error: one of them could not be asked for.
func mergeGate3PersistRecords(w base.World, p mergeFreezePlans) (rels, waits []string, err error) {
	need := func(rel, what string) {
		is := false
		if rel != "" && err == nil {
			at := p.Tree.At + "/" + rel
			if is, err = p.Tree.has(w, rel); err == nil && !is {
				at = w.Root + "/" + rel
				is, err = mergeAdvPlaceIsFile(w, at)
			}
			if err == nil && is {
				var st base.Info
				st, _, err = mergeStat(w, at)
				is = st.Size > 0
			}
			if err != nil {
				err = fmt.Errorf("the review record %s cannot be read: %w", rel, err)
			}
		}
		if is {
			rels = append(rels, rel)
		} else {
			waits = append(waits, what)
		}
	}
	if qa := p.record(); qa != "" {
		need(qa, "qa")
	}
	if rel, skipped := mergeGate3CodeReview(p.Sprint, p.One); !skipped {
		need(rel, "code-review")
	}
	return rels, waits, err
}

// mergeGate3PersistSet is the records to commit, or why the worktree is not to be committed in.
func mergeGate3PersistSet(w base.World, p mergeFreezePlans, rels []string) (records []string, why string) {
	t := p.Tree
	for _, rel := range rels {
		is, err := t.has(w, rel)
		if err != nil {
			return nil, fmt.Sprintf("%s/%s cannot be read: %v", t.Given, rel, err)
		}
		if !is {
			return nil, fmt.Sprintf("%s/%s is not in the frozen worktree %s", w.Root, rel, t.Given)
		}
	}
	if out := t.git(w, "rev-parse", "--git-dir"); out.Err != nil || out.Exit != 0 {
		return nil, t.Given + " is not a git worktree"
	}
	lock := mergeGitLine(t.git(w, "rev-parse", "--git-path", "index.lock"))
	at := lock
	if !strings.HasPrefix(lock, "/") {
		lock, at = t.Given+"/"+lock, t.At+"/"+lock
	}
	_, there, err := mergeStat(w, at)
	if err != nil {
		return nil, fmt.Sprintf("%s cannot be read: %v", lock, err)
	}
	if there {
		return nil, fmt.Sprintf("%s exists in the frozen worktree %s", lock, t.Given)
	}
	out := mergeGate3PersistGit(w, t, "status", "--porcelain=v1", "-z", "--no-renames", "--untracked-files=all")
	if out.Err != nil || out.Exit != 0 {
		return nil, "git status failed in " + t.Given
	}
	var changes []mergeGate3Change
	for _, path := range mergeGate3Status(out.Stdout) {
		c := mergeGate3Change{Path: path}
		if mergeGate3InReviews(p.Sprint, path) {
			st, _, err := mergeStat(w, t.At+"/"+path)
			own, lerr := w.FS.Lstat(t.At + "/" + path)
			if err == nil && !mergePathGone(lerr) {
				err = lerr
			}
			if err != nil {
				return nil, fmt.Sprintf("%s/%s cannot be read: %v", t.Given, path, err)
			}
			// An empty review file git does not track is what a seat that ended left: no record, and no change of anybody's.
			if own.IsRegular && own.Size == 0 && strings.HasSuffix(path, ".md") && slices.Contains(strings.Split(string(out.Stdout), "\x00"), "?? "+path) {
				continue
			}
			c.Dir, c.Link = st.IsDir, own.IsLink
		}
		changes = append(changes, c)
	}
	records, bad := mergeGate3Set(p.Sprint, changes)
	if len(bad) > 0 {
		return nil, fmt.Sprintf("the frozen worktree %s holds a change that is no review record: %s", t.Given, strings.Join(bad, " "))
	}
	return records, ""
}

// mergeGate3PersistNonces is the nonce of every gate-3 plan of the story.
func mergeGate3PersistNonces(w base.World, p mergeFreezePlans) (nonces []string, err error) {
	plans, err := record.MergePlanList(w, p.Sprint)
	if err != nil {
		return nil, fmt.Errorf("the gate-transition plans of sprint %s cannot be read: %w", p.Sprint, err)
	}
	for _, three := range plans {
		if three.Index != p.Two.Index || three.Gate != "3" {
			continue
		}
		text, err := mergeFreezePlanText(w, three)
		if err != nil {
			return nil, err
		}
		nonces = append(nonces, record.MergePlanGet(text, record.MergePlanNonce))
	}
	return nonces, nil
}

// mergeGate3PersistLive is the line that queues the commit: a gate of this story is in flight, or it cannot be told.
func mergeGate3PersistLive(w base.World, idx string, nonces []string) string {
	unreadable := fmt.Sprintf("GATE3-QUEUED: %s (the gate ledger is unreadable)", idx)
	state, nonce, err := record.CheckpointBusy(w)
	if err != nil || state == record.CheckpointIsOpen && nonce == "" {
		return unreadable
	}
	if state == record.CheckpointIdle {
		return ""
	}
	for _, own := range nonces {
		if mergeGate3Live(nonce, own) {
			return fmt.Sprintf("GATE3-QUEUED: %s (gate %s in flight, %s)", idx, nonce, state)
		}
	}
	return ""
}

// mergeGate3PersistGit starts a git that may write the index. Replace refs are not followed.
func mergeGate3PersistGit(w base.World, t mergeFreezeTree, args ...string) base.Out {
	return mergeGitPlain(w, t.At, append([]string{"--no-replace-objects"}, args...)...)
}

// mergeGate3PersistCommit commits the records alone, through the project's own commit hooks. A commit that fails,
// or a signal before it is done, leaves nothing of them in the index. failed is the first line git wrote.
func mergeGate3PersistCommit(w base.World, t mergeFreezeTree, idx string, records []string) (failed string, bad bool) {
	with := func(args ...string) []string { return append(append(args, "--"), records...) }
	var unfinished atomic.Bool
	reset := func(w base.World) {
		if unfinished.Load() {
			mergeGate3PersistGit(w, t, with("reset", "-q")...)
			unfinished.Store(false)
		}
	}
	w.AtExit(reset)
	unfinished.Store(true)
	add := mergeGate3PersistGit(w, t, with("add")...)
	out := add
	if add.Err == nil && add.Exit == 0 {
		commit := with("git", "--no-replace-objects", "commit", "-q", "--only", "-m", "records: story "+idx+" gate 1 and gate 2 review records")
		out = w.Run(base.Cmd{Dir: t.At, Argv: commit, Unset: mergeGitUnset, ToOutputEnd: true}) // a hook may leave a process that prints why
		if out.Err == nil && out.Exit == 0 {
			unfinished.Store(false)
			return "", false
		}
		failed = mergeGate3FirstLine(add.Stdout, add.Stderr, out.Stdout, out.Stderr)
	} else {
		failed = mergeGate3FirstLine(add.Stdout, add.Stderr)
	}
	if failed == "" && out.Err != nil {
		failed = out.Err.Error()
	}
	reset(w)
	return failed, true
}
