package round

import (
	"fmt"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// mergeGate3Run starts one story's gate 3, only while no gate is in flight, and prints what became of it:
// started, refused or queued. The start lock is held from before the question until the gate transition
// returned, so of several starters one starts. exit is 0, or 2 when the start lock could not be made.
func mergeGate3Run(w base.World, row mergeGate3Row, transcriptDir string) (gate3 string, exit int) {
	queued := func(format string, a ...any) (string, int) {
		mergeSay(w.Stdout, "GATE3-QUEUED: %s (%s)", row.Index, fmt.Sprintf(format, a...))
		return mergeGate3Queued, 0
	}
	lock := record.MergeGate3Lock(record.CheckpointDir(w))
	unlock, err := w.Lock(lock)
	if err != nil {
		if !mergeGate3Held(err.Error()) {
			mergeSay(w.Stdout, "GATE3-REFUSED: %s (the start lock %s cannot be taken: %v)", row.Index, lock.Dir, err)
			return mergeGate3Refused, 2
		}
		pid, _ := w.FS.ReadFile(lock.Dir + "/pid")
		return queued("start in progress, lock %s pid %s", lock.Dir, mergeGate3Pid(pid))
	}
	defer unlock()
	state, nonce, err := record.CheckpointBusy(w)
	if err != nil {
		return queued("gate ledger in flight, UNREADABLE")
	}
	if state != record.CheckpointIdle {
		return queued("gate %s in flight, %s", mergePathOr(nonce, "unknown"), state)
	}
	at := base.GitWorld(w) // the caller's GIT_DIR may rightly be the project's, and the transition asks about the frozen worktree
	at.Cwd = w.Root        // a relative path of a plan starts at the root
	res := base.Call(at, MergeGateTransitionVerb, row.Args(transcriptDir)...)
	gate3 = mergeGate3Started
	if res.Exit == 0 {
		mergeSay(w.Stdout, "GATE3-STARTED: %s", row.Index)
	} else {
		gate3 = mergeGate3Refused
		mergeSay(w.Stdout, "GATE3-REFUSED: %s rc=%d", row.Index, res.Exit)
	}
	if said := mergeGate3Said(res.Printed, res.PrintedErr); said != "" {
		fmt.Fprintln(w.Stdout, said)
	}
	return gate3, 0
}

// mergeGate3PersistStart follows a merged or checked review file: with both gates' records of the story's
// current pass present it commits them in the frozen worktree and starts gate 3, and prints the `next:` lines
// still owed. The caller's own answer does not depend on it.
func mergeGate3PersistStart(w base.World, reviewFile, transcriptDir string) (persist, gate3 string) {
	sprint, name, ok := mergeGate3Slot(reviewFile)
	if !ok {
		return mergeGate3None, mergeGate3None
	}
	story, ok := mergeGate3Story(name)
	if !ok {
		return mergeGate3None, mergeGate3None
	}
	p := mergeGate3Persist(w, sprint, story)
	rows := mergeGate3Quiet(w, sprint)
	if !p.Go {
		mergeGate3Print(w, rows, p.Index, p.Void)
		return p.Persist, p.Gate3
	}
	gate3 = mergeGate3None
	for _, r := range rows {
		if mergeGate3IsOf(r.Line(), p.Index) {
			gate3, _ = mergeGate3Run(w, r, transcriptDir)
			break
		}
	}
	mergeGate3Print(w, rows, p.Index, gate3 == mergeGate3Started)
	return p.Persist, gate3
}
