package extract

import (
	"testing"
)

// The seeds of oldnames_decide.go; deleted with it.
func TestWhatAnOldCallDid(t *testing.T) {
	const dir = "scripts/ai-dlc/"
	const nonce = "requirements-20300102T000005Z"
	const plan = "/p/_bmad-output/implementation-artifacts/s12/gate-transition/12-1-"
	for _, c := range []struct {
		name, command, output string
		bad                   bool
		want                  []string
	}{
		{"a step", "bash " + dir + "snapshot-update.sh --set current_step_file architecture.md", "1 op(s) written to x", false, []string{"1:step:architecture"}},
		{"a step, no word of it", dir + "snapshot-update.sh --set current_step_file architecture.md", "", false, []string{"1:step:architecture"}},
		{"a step that failed", dir + "snapshot-update.sh --set current_step_file architecture.md", "", true, nil},
		{"the program is read", "cat " + dir + "snapshot-update.sh", "", false, nil},
		{"arms", "bash " + dir + "gate-run.sh arms --gate requirements --step requirements.md", "GATE-RUN requirements arms ADJUDICATE nonce=" + nonce + " pass=1", false,
			[]string{"1:open:requirements:requirements:" + nonce}},
		{"arms that fail", "bash " + dir + "gate-run.sh arms --gate requirements", "GATE-RUN requirements arms FAIL nonce=-", true, nil},
		{"close", "bash " + dir + "gate-run.sh close --gate requirements --nonce " + nonce, "GATE-RUN requirements close PASS nonce=" + nonce, false, []string{"1:close:requirements:" + nonce}},
		{"checkpoint open", dir + "gate-checkpoint.sh --nonce " + nonce + " open", "gate-checkpoint: opened " + nonce, false, []string{"1:open:" + nonce}},
		{"checkpoint close", dir + "gate-checkpoint.sh --nonce " + nonce + " close", "gate-checkpoint: closed " + nonce, false, []string{"1:close:" + nonce}},
		{"checkpoint record", dir + "gate-checkpoint.sh --nonce " + nonce + " record 4 PASS", "", false, nil},
		{"gate 3", dir + "gate-transition.sh 12-1 3", "lead rows owed at " + nonce + ": none", false, []string{"1:open:implementation:implementation-g3:" + nonce}},
		{"gate 1", dir + "gate-transition.sh 12-1 1", "", false, nil},
		{"gate 1, with a word of gate 3", dir + "gate-transition.sh 12-1 1", "lead rows owed at " + nonce + ": none", false, nil},
		{"gate 3, before the program named its rows", dir + "gate-transition.sh 12-1 3 --pass 2", plan + "g3-p2.plan", false, []string{"1:open:implementation:implementation-g3"}},
		{"gate 3, its plan and its rows", dir + "gate-transition.sh 12-1 3 | tail -5", plan + "g3-p2.plan\nlead rows owed at " + nonce + ": 4", false, []string{"1:open:implementation:implementation-g3:" + nonce}},
		{"gate 3 is refused", "bash " + dir + "gate-transition.sh 12-1 3 | tail -5", "gate-transition: REFUSED check-16: x\n  remedy: y\ngate-transition: 1 refusal(s); no plan written (/x-g3-p1.plan)", false, nil},
		{"a story is closed", dir + "gate-transition.sh 12-1 close", plan + "gclose-p1.plan", false, nil},
		{"a review is merged and gate 3 starts", dir + "merge-review-shards.sh r.md --transcript-dir /t", "SERIAL-OK\n" + plan + "g3-p1.plan", false, []string{"1:open:implementation:implementation-g3"}},
		{"a review is merged, no gate 3", dir + "merge-review-shards.sh r.md --transcript-dir /t", "SERIAL-OK", false, nil},
		{"a review is merged, the transcripts not given", "bash " + dir + "merge-review-shards.sh r.md", "SERIAL-OK", false, nil},
		{"a step is refused, behind a pipe", dir + "snapshot-update.sh --set current_step_file architecture.md 2>&1 | tail -3", "snapshot-update: REFUSED by the stamp check; x is unchanged.", false, nil},
		{"a step waits for a lock in vain", dir + "snapshot-update.sh --set current_step_file architecture.md 2>&1 | tail -3", "snapshot-update: LOCK TIMEOUT: x is held by pid 4", false, nil},
		{"arms that cannot run", dir + "gate-run.sh arms --gate requirements 2>&1 | tail -3", "gate-run: unknown gate id 'x'", false, nil},
		{"a close that cannot run", dir + "gate-run.sh close --gate requirements 2>&1 | tail -3", "gate-run: no arms record for nonce x", false, nil},
		{"checkpoint open is refused", dir + "gate-checkpoint.sh --nonce x open; true", "gate-checkpoint: FAIL -- refusing to open non-canonical nonce x.", false, nil},
		{"checkpoint close is refused", dir + "gate-checkpoint.sh --nonce " + nonce + " close; true", "gate-checkpoint: FAIL -- " + nonce + " is not the open gate (y is).", false, nil},
		{"a step is refused, its last line", dir + "snapshot-update.sh --set current_step_file architecture.md 2>&1 | tail -1", "snapshot-update: nothing written.", false, nil},
		{"gate 3 beside another script", "bash x.sh; " + dir + "gate-transition.sh 12-1 3", plan + "g3-p2.plan\nlead rows owed at " + nonce + ": 4", false, []string{"1:open:implementation:implementation-g3:" + nonce}},
		{"a review that quotes a success line", "bash " + dir + "merge-review-shards.sh r.md", "F1: it prints '1 op(s) written to x' twice", false, nil},
		{"a review is merged, its arguments not told", dir + "merge-review-shards.sh r.md $MORE", plan + "g3-p1.plan", false, []string{"1:open:implementation:implementation-g3"}},
		{"a reviewer checks its own part", "bash " + dir + "merge-review-shards.sh $PWD --gate qa --check-shard $PWD/1.md 2>&1 | tail -5", "SHARD-OK", false, nil},
		{"the deployment, its verb not told", dir + "deploy-validate-run.sh $VERB retro 12", "RECORD: current_step_file: retro.md", false, []string{"1:step:retro"}},
		{"the deployment's smoke test", dir + "deploy-validate-run.sh smoke 12 a.xml | tail -1", "SMOKE: PASS", false, nil},
		{"the deployment goes on to the retro", dir + "deploy-validate-run.sh route retro 12 DP-12-1 | tail -2", "RECORD: current_step_file: retro.md\nRECORD: last_completed_step_file: deploy-validate.md", false, []string{"1:step:retro"}},
		{"the deployment's start", dir + "deploy-validate-run.sh enter", "", false, []string{"1:step:deploy-validate"}},
		{"the retro ends", dir + "retro-close.sh finish 12 40", "FINISH: sprint 12 closed and pushed", false, []string{"1:end:12", "1:step:retro"}},
		{"the retro ends, by a shell and with the lines of what it calls", "bash " + dir + "retro-close.sh finish 12 40", "snapshot-update: 3 op(s) written to /x/pipeline-snapshot.md\nFINISH: terminal snapshot committed\nFINISH: sprint 12 closed and pushed", false, []string{"1:end:12", "1:step:retro"}},
		{"the deployment's start, by a shell", "bash " + dir + "deploy-validate-run.sh enter", "snapshot-update: 1 op(s) written to /x\nRECORD: current_step_file: deploy-validate.md", false, []string{"1:step:deploy-validate"}},
		{"the retro's merge, by a shell", "bash " + dir + "retro-close.sh merge 40", "snapshot-update: 1 op(s) written to /x", false, nil},
		{"a round's row, by a shell", "bash " + dir + "round-run.sh join r1", "snapshot-update: 1 op(s) written to /x", false, nil},
		{"a story's dispatch, by a shell", "bash " + dir + "dispatch-story.sh 12-1", "snapshot-update: 1 op(s) written to /x", false, nil},
		{"the retro is refused", dir + "retro-close.sh finish 12 40", "HARD_BLOCK; pause flag set at x", true, []string{"1:pause"}},
		{"the retro's merge", dir + "retro-close.sh merge 40", "", false, nil},
		{"a handoff ends", dir + "handoff-run.sh finish", "", false, []string{"1:pause"}},
		{"the pause is cleared", dir + "handoff-run.sh clear-pause", "", false, []string{"1:unpause"}},
		{"the close commit", "git commit -m 'chore: sprint 12 closed'", "[main 0a1b2c3] chore: sprint 12 closed", false, []string{"1:end:12"}},
		{"the close commit, then a failed push", "git commit -am 'chore: sprint 12 closed' && git push", "[main 0a1b2c3] chore: sprint 12 closed\nrejected", true, []string{"1:end:12"}},
		{"nothing to commit, behind a pipe", "git commit -m 'chore: sprint 12 closed' | tail -3", "nothing to commit", false, nil},
		{"another commit's line", "git commit -m 'docs'; git commit -m 'chore: sprint 12 closed'", "[main 0a1b2c3] docs\nnothing to commit", false, nil},
		{"a commit with no subject given, and nothing left", "git commit --amend --no-edit; git commit -m 'chore: sprint 12 closed'", "[main 0a1b2c3] docs\nnothing to commit", false, nil},
		{"two commits", "git commit -m 'docs'; git commit -m 'chore: sprint 12 closed'", "[main 0a1b2c3] docs\n[main 0a1b2c4] chore: sprint 12 closed", false, []string{"1:end:12"}},
		{"a commit that speaks of the close", "git commit -m 'fix: x' -m 'sprint 12 closed'", "[main 0a1b2c3] fix: x", false, nil},
		{"another commit", "git commit -m 'chore: sprint 12 opened'", "[main 0a1b2c3] chore: sprint 12 opened", false, nil},
		{"the close in the second line of the subject", "git commit -m 'fix: x\n\nsprint 12 closed'", "[main 0a1b2c3] fix: x", false, nil},
		{"the close commit, the long flag", "git commit --message 'chore: sprint 12 closed'", "[main 0a1b2c3] chore: sprint 12 closed", false, []string{"1:end:12"}},
		{"a story's step", dir + "story-transition.sh 12-1 done --set current_step_file implementation.md", "1 op(s) written to x", false, []string{"1:step:implementation"}},
		{"a blocked retro", dir + "retro-close.sh blocked", "pause flag set", false, []string{"1:pause"}},
		{"a blocked handoff", dir + "handoff-run.sh blocked", "pause flag set", false, []string{"1:pause"}},
		{"the close is looked for", "git log --grep 'sprint 12 closed'", "", false, nil},
	} {
		p := (&tape{}).run(0, c.command, c.output, c.bad)
		got := p.lead("s").Facts
		same(t, c.name+": unclear", len(p.lead("s").Unclear), 0)
		same(t, c.name, deeds(got), c.want)
		for _, f := range got {
			same(t, c.name+": source", f.Source, "old call")
		}
	}
}

// A program that is not read here may have started the gate: its plan's line is a doubt, and in a listing it is text.
func TestAnOldPlanLineNobodyIsKnownToHavePrinted(t *testing.T) {
	const line = "/p/_bmad-output/implementation-artifacts/s12/gate-transition/12-1-g3-p1.plan"
	for command, want := range map[string]int{"bash wrapper.sh": 1, "ls /p/plans/*": 0} {
		same(t, command, len((&tape{}).run(0, command, line, false).lead("s").Unclear), want)
	}
}

func TestOnlyAPlanOnALineOfItsOwnIsAGateThree(t *testing.T) {
	const plan = "/p/s12/gate-transition/12-1-g3-p1.plan"
	for line, want := range map[string]bool{plan: true, plan + ".implementation-20300102T000005Z": false, "gate-transition: cannot write " + plan: false} {
		same(t, line, oldSaysPlan.MatchString("x\n"+line+"\ny"), want)
	}
}

// Of the close commit only git's last line is seen, and the log behind it names it as the newest.
func TestACloseCommitCutToItsLastLine(t *testing.T) {
	const subject = "chore(12): sprint 12 closed"
	const commit = "git commit -m '" + subject + "' -m 'all in' 2>&1 | tail -1"
	const stat = " 1 file changed, 2 insertions(+)\n"
	const log = "0a1b2c3 " + subject + "\n1a1b2c3 docs"
	before := "bash check.sh > /tmp/c.log 2>&1; echo \"rc=$?\"; git add a.md; "
	for _, c := range []struct {
		name, command, output string
		did, doubt            bool
	}{
		{"as it was typed", before + commit + "; git log --oneline -3", "rc=0\n" + stat + log, true, false},
		{"a new file", commit + "; git log --oneline -3", " create mode 100644 a.md\n" + log, true, false},
		{"the log with a branch's name", commit + "; git log --oneline -3", stat + "0a1b2c3 (HEAD -> main) " + subject, true, false},
		{"no log", commit, stat, false, true},
		{"an older commit in the log, this one failed", commit + "; git log --oneline -3", "nothing to commit, working tree clean\n" + log, false, false},
		{"it failed and printed nothing", commit + "; git log --oneline -3", log, false, true},
		{"another commit is the newest", commit + "; git log --oneline -3", stat + "1a1b2c3 docs\n0a1b2c3 " + subject, false, true},
		{"another program printed git's line", "git diff --stat | tail -1; " + commit + "; git log --oneline -3", stat + log, false, true},
		{"another commit printed it", "git commit -m docs | tail -1; " + commit + "; git log --oneline -3", stat + log, false, true},
		{"a commit in another repository printed it", "git -C /other commit -m docs; " + commit + "; git log --oneline -3", stat + log, false, true},
		{"a log in a form of its own", commit + "; git log -2 --format='%h %s'", stat + log, true, false},
		{"a log that picks", commit + "; git log --oneline --grep closed", stat + log, false, true},
		{"a log that a pipe picks from", commit + "; git log --oneline | grep closed", stat + log, false, true},
		{"a commit in another repository", "git -C /other commit -m '" + subject + "' | tail -1; git log --oneline -3", stat + log, false, true},
		{"a file may hold it", "cat /tmp/old.log; " + commit + "; git log --oneline -3", stat + log, false, true},
		{"it is not cut to one line", "git commit -m '" + subject + "' | tail -2; git log --oneline -3", stat + log, false, true},
		{"a subject that the line does not tell", `git commit -m "$W sprint 12 closed" | tail -1; git log --oneline -3`, stat + log, false, false},
	} {
		l := (&tape{}).run(0, c.command, c.output, false).lead("s")
		var want []string
		if c.did {
			want = []string{"1:end:12"}
		}
		same(t, c.name, deeds(l.Facts), want)
		same(t, c.name+": a doubt", len(l.Unclear) > 0, c.doubt)
	}
}

// The check of a part starts no gate, whatever its other words are; without it a word that the line does not tell may.
func TestAReviewMergeWithAWordNotTold(t *testing.T) {
	const program = "bash scripts/ai-dlc/merge-review-shards.sh $PWD --gate qa "
	for more, want := range map[string]int{"--check-shard $PWD/1.md": 0, "--check-shard $PWD/1.md --transcript-dir /t": 0, "--out $PWD/r.md": 1, "--out r.md --transcript-dir /t": 1} {
		same(t, more, len((&tape{}).run(0, program+more+" 2>&1 | tail -5", "SHARD-OK", false).lead("s").Unclear), want)
	}
}
