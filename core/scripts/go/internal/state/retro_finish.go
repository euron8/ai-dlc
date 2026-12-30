package state

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// RetroFinishVerb closes the sprint on main after the retro was merged.
const RetroFinishVerb = "retro finish"

// retroRotateVerb is the gate's verb that rotates the adjudications.
const retroRotateVerb = "gate rotate-adjudication"

func init() {
	base.Register(base.Verb{Name: RetroFinishVerb, Usage: "<N> <pr> [--commentary-file <f>]", Run: RetroFinish})
}

// retroRoutingKeys are the snapshot's records of how the sprint was routed; none outlives it.
var retroRoutingKeys = []string{"user_request_verbatim", "user_request_cite", "bug_signal_present",
	"carryover_or_sprint_signal_present", "clarification_asked", "scope_confirmed", "scope_confirmed_cite"}

// errRetroFinish ends finish with an answer about the project that is already printed.
type errRetroFinish struct{ outcome string }

func (e errRetroFinish) Error() string { return e.outcome }

// RetroFinish does what is left after the merge, each part in a commit of its own, and pushes once. Every part
// is done once: run again, it goes on where it stopped.
func RetroFinish(w base.World, args []string) base.Result {
	if (len(args) != 2 && (len(args) != 4 || args[2] != "--commentary-file" || args[3] == "")) || !retroSprintOK(args[0]) || !retroDigits(args[1]) {
		return base.Usage(w, RetroFinishVerb)
	}
	w, no := retroOwn(w, RetroFinishVerb)
	if no != nil {
		return *no
	}
	f := &retroFinishing{w: w, n: args[0], pr: args[1]}
	if len(args) == 4 {
		f.words = retroAbs(w, args[3])
	}
	err := f.run()
	if err == nil {
		err = f.stillOnMain()
	}
	head := "" // the commit that is pushed: what the hook runs can move HEAD, and its record is about this one
	if err == nil {
		head, err = retroGitLine(w, "rev-parse", "HEAD")
	}
	var said errRetroFinish
	if errors.As(err, &said) {
		return retroAnswer(1, said.outcome)
	}
	if err != nil {
		fmt.Fprintf(w.Stdout, "FINISH: HARD_BLOCK %v; nothing was pushed\n", retroSaid(err))
		return retroCannot(w, RetroFinishVerb, err)
	}
	fmt.Fprintln(w.Stdout, "FINISH: phase push (git push origin main)")
	push := base.Git(w, w.Root, "push", "origin", "main")
	w.Stderr.Write(push.Stderr)
	if push.Err != nil {
		return retroCannot(w, RetroFinishVerb, retroGitError([]string{"push"}, push))
	}
	if push.Exit != 0 {
		return RetroPushDecide(w, "FINISH", head, fmt.Sprintf("Re-run `%s` once, with run_in_background: true; it commits nothing new and pushes the same HEAD.", base.Command(RetroFinishVerb, f.n, f.pr)))
	}
	fmt.Fprintf(w.Stdout, "FINISH: sprint %s closed and pushed\n", f.n)
	return retroAnswer(0, "closed")
}

type retroFinishing struct {
	w            base.World
	n, pr, words string
}

// again is the command that makes this run of finish once more.
func (f *retroFinishing) again() string {
	words := []string{f.n, f.pr}
	if f.words != "" {
		words = append(words, "--commentary-file", lookQuoted(f.words))
	}
	return base.Command(RetroFinishVerb, words...)
}

func (f *retroFinishing) refuse(outcome, format string, a ...any) error {
	fmt.Fprintf(f.w.Stdout, format+"\n", a...)
	return errRetroFinish{outcome}
}

// stillOnMain refuses once the checkout has left main. It is asked directly before each commit and before the push: the
// commit before it ran the project's hooks, and another process can switch the branch.
func (f *retroFinishing) stillOnMain() error {
	at, err := retroHeadBranch(f.w)
	if err == nil && at != "main" {
		err = f.refuse("not-on-main", "FINISH: HARD_BLOCK the checkout left main while finish ran; nothing was pushed. Check out main and re-run `%s`: it goes on where it stopped", f.again())
	}
	return err
}

// commit makes one commit of the named paths and of nothing else that is staged; none when they hold no change.
func (f *retroFinishing) commit(subject, said string, paths ...string) error {
	changed, err := retroStage(f.w, paths...)
	if err != nil || len(changed) == 0 {
		return err
	}
	if err := f.stillOnMain(); err != nil {
		return err
	}
	if _, err := retroGit(f.w, append([]string{"--literal-pathspecs", "commit", "-q", "-m", subject, "--"}, changed...)...); err != nil {
		return err
	}
	fmt.Fprintln(f.w.Stdout, "FINISH: "+said)
	return nil
}

func (f *retroFinishing) run() error {
	w := f.w
	// Asked once for the run, though the commits run the project's hooks: a hook that commits or switches the branch does
	// not move the top. One that takes the git directory away or sets core.worktree is not guarded against.
	if err := retroTopIsRoot(w); err != nil {
		return err
	}
	at, err := retroHeadBranch(w)
	if err != nil {
		return err
	}
	if at != "main" {
		return f.refuse("not-on-main", "FINISH: HARD_BLOCK not on main; run `%s` first", base.Command(RetroLandVerb))
	}
	if holds, err := retroGitAsk(w, "merge-base", "--is-ancestor", retroTrunk, "HEAD"); err != nil {
		return err
	} else if !holds {
		return f.refuse("not-on-main", "FINISH: HARD_BLOCK main lacks origin/main; run `%s` first", base.Command(RetroLandVerb))
	}
	// The commit the retro was merged as: finish's own commits come after it.
	sha, err := retroGitLine(w, "rev-parse", retroTrunk)
	if err != nil {
		return err
	}
	if f.words != "" {
		if err := f.commentary(); err != nil {
			return err
		}
	}
	if err := retroRemoveTree(w, retroAt(w, retroScratchRel())); err != nil {
		return err
	}
	if err := f.rotate(); err != nil {
		return err
	}
	if err := f.backfill(sha); err != nil {
		return err
	}
	return f.snapshot()
}

func (f *retroFinishing) commentary() error {
	w, rel := f.w, retroDocRel(f.n)
	fmt.Fprintln(w.Stdout, "FINISH: phase commentary")
	words, found, err := retroRead(w, f.words)
	if err != nil {
		return err
	}
	if !found || base.TrimSpaceC(string(words)) == "" {
		return f.refuse("no-commentary", "FINISH: HARD_BLOCK commentary file %s is absent or empty", base.ShownName(f.words))
	}
	doc, found, err := retroRead(w, retroAt(w, rel))
	if err == nil && !found {
		err = errors.New(rel + " is absent")
	}
	if err != nil {
		return err
	}
	if _, changed := retroCommentary(doc, words, f.n); changed {
		err := record.RetroRewrite(w, retroAt(w, rel), doc, func(now []byte) ([]byte, error) {
			out, _ := retroCommentary(now, words, f.n)
			return out, nil
		})
		if err != nil {
			return err
		}
	}
	return f.commit("docs(retro): s"+f.n+" operator commentary", "operator commentary committed", rel)
}

// retroRemoveTree removes a directory with what is in it. A link is removed and never followed.
func retroRemoveTree(w base.World, path string) error {
	st, err := w.FS.Lstat(path)
	if err != nil {
		if base.NothingThere(err) {
			return nil
		}
		return err
	}
	if st.IsDir {
		names, err := w.FS.ReadDir(path)
		if err != nil {
			return err
		}
		for _, name := range names {
			if err := retroRemoveTree(w, path+"/"+name); err != nil {
				return err
			}
		}
	}
	return w.FS.Remove(path)
}

func (f *retroFinishing) rotate() error {
	w, slot := f.w, retroStateRel(retroImpl, "s"+f.n)
	gate, compaction := retroStateRel(retroImpl, "gate-log"+".md"), retroStateRel("compaction-log"+".md")
	gateArchive, compactionArchive := slot+"/gate-log-archive"+".md", slot+"/compaction-log-archive"+".md"
	fmt.Fprintln(w.Stdout, "FINISH: phase rotation (gate-log, compaction-log)")
	paths := []string{retroStateRel("gate-adjudication"), slot + "/gate-adjudication"}
	committed, err := f.rotatedBefore(gate, gateArchive, "# Gate Log\n")
	if err != nil {
		return err
	}
	// The gate log's writers add to it under its lock.
	if err := w.FS.Mkdir(retroAt(w, retroStateRel(retroImpl)), 0o755); err != nil {
		return err
	}
	unlock, err := w.Lock(record.GatelogLock(w))
	if err != nil {
		return err
	}
	if !committed {
		paths = append(paths, gate, gateArchive)
	}
	err = f.rotateOne(gate, gateArchive, "# Gate Log\n", f.n, committed)
	unlock()
	if err != nil {
		return err
	}
	if committed, err = f.rotatedBefore(compaction, compactionArchive, ""); err != nil {
		return err
	}
	if !committed {
		paths = append(paths, compaction, compactionArchive)
	}
	if err := f.rotateOne(compaction, compactionArchive, "", "", committed); err != nil {
		return err
	}
	fmt.Fprintf(w.Stdout, "FINISH: phase adjudication rotation (%s)\n", retroRotateVerb)
	r := base.Call(w, retroRotateVerb, "--sprint", "s"+f.n, "--apply")
	retroShow(w, r)
	switch r.Exit {
	case 0:
	case 1:
		return f.refuse("rotation-refused", "FINISH: HARD_BLOCK %s refused; apply its printed remedy and re-run `%s`", retroRotateVerb, f.again())
	default:
		return fmt.Errorf("%s could not run", retroRotateVerb)
	}
	return f.commit("chore(s"+f.n+"): rotate gate-log, compaction-log and gate-adjudication post-retro-merge", "rotation committed", paths...)
}

// rotatedBefore says whether the commit that brought this sprint's archive left a fresh log: what the log holds
// now was written after the rotation.
func (f *retroFinishing) rotatedBefore(live, archive, fresh string) (bool, error) {
	at, err := retroGitLine(f.w, "--literal-pathspecs", "log", "-1", "--no-show-signature", "--diff-filter=A", "--no-renames", "--format=%H", "--", archive)
	if err != nil || at == "" {
		return false, err
	}
	blob, err := retroBlobAt(f.w, at, live)
	if err != nil || blob == "" {
		return false, err
	}
	have, err := retroBlobBytes(f.w, blob)
	return err == nil && string(have) == fresh, err
}

func (f *retroFinishing) rotateOne(live, archive, fresh, span string, committed bool) error {
	w := f.w
	was, found, err := retroRead(w, retroAt(w, live))
	if err != nil {
		return err
	}
	if found {
		was = append([]byte{}, was...)
	} else {
		was = nil
	}
	old, found, err := retroRead(w, retroAt(w, archive))
	if err != nil {
		return err
	}
	if found {
		old = append([]byte{}, old...)
	} else {
		old = nil
	}
	switch retroRotatePlan(was, old, []byte(fresh), span, committed) {
	case retroRotateAbsent:
		fmt.Fprintf(w.Stdout, "ROTATE: %s absent — nothing to rotate\n", live)
		return nil
	case retroRotateDone:
		fmt.Fprintf(w.Stdout, "ROTATE: %s already rotated to %s\n", live, archive)
		return nil
	case retroRotateRefused:
		return f.refuse("archive-exists", "ROTATE: HARD_BLOCK %s already exists and %s is live — rotate by hand, never overwrite", archive, live)
	}
	size := 0
	err = record.RetroRewrite(w, retroAt(w, live), was, func(now []byte) ([]byte, error) {
		moved := retroRotated(now, span)
		if err := retroWrite(w, retroAt(w, archive), moved); err != nil {
			return nil, err
		}
		if back, err := w.FS.ReadFile(retroAt(w, archive)); err != nil || !bytes.Equal(back, moved) {
			return nil, fmt.Errorf("%s does not hold what was written to it (%v); %s was not touched", archive, err, live)
		}
		size = len(moved)
		return []byte(fresh), nil
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(w.Stdout, "ROTATE: %s -> %s (%d bytes verified)\n", live, archive, size)
	return nil
}

// snapshot writes the last position in one call, so that all of it stands or none does.
func (f *retroFinishing) snapshot() error {
	w := f.w
	rel, history := retroStateRel(record.SnapshotName), retroStateRel(record.SnapshotHistoryName)
	text, found, err := retroRead(w, record.SnapshotPath(w))
	if err == nil && !found {
		err = errors.New(rel + " is absent")
	}
	if err != nil {
		return err
	}
	doc := record.SnapshotParse(text)
	var args []string
	for _, p := range [][2]string{{deployStepKey, "retro" + ".md"},
		{deployLastKey, "retro" + ".md (sprint " + f.n + " closed — retro PR merged, records rotated)"}} {
		args = append(args, "--set", p[0], p[1], deployPosition)
	}
	for _, key := range retroRoutingKeys {
		// A key that stands twice, or in another section, is asked for too: the writer refuses it, and the sprint is not
		// closed with the key left behind.
		if _, ok := record.SnapshotKey(doc, deployPosition, key); ok || strings.Contains("\n"+string(text), "\n- "+key+":") {
			args = append(args, "--key-delete", deployPosition, key)
		}
	}
	fmt.Fprintln(w.Stdout, "FINISH: phase terminal snapshot")
	r := retroCall(w, record.SnapshotUpdate, args...)
	retroShow(w, r)
	if r.Exit != 0 {
		return errors.New("terminal snapshot write refused")
	}
	return f.commit("chore(s"+f.n+"): finalize snapshot — sprint "+f.n+" closed", "terminal snapshot committed", rel, history, retroStateRel(record.StepChangesName))
}
