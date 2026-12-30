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

// A program that waits for a file is given its name and only looks at it.
func TestACloseWhoseExitFileIsWaitedFor(t *testing.T) {
	const wait = "bash scripts/ai-dlc/wait-for-deliverable.sh "
	closed := []string{"60:end:12", "60:step:retro"}
	for _, c := range []struct {
		name, between string
		want          []string
	}{
		{"no waiter", "ls", closed},
		{"a waiter", wait + "/w/r/f.done", closed},
		{"a waiter, a relative name", wait + "r/f.done", closed},
		{"it marks the file", wait + "--mark /w/r/f.done code-review 1", nil},
		{"it marks a repair", wait + "--mark-repair /w/r/f.done 1", nil},
		{"a word that the line does not tell", wait + "$X /w/r/f.done", nil},
		{"another program", "bash other.sh /w/r/f.done", nil},
	} {
		p := (&tape{}).background(0, "b", `bash scripts/ai-dlc/retro-close.sh finish 12 40 > r/f.txt 2>&1; echo "rc=$?" > r/f.done`, "bg1", "Command running in background with ID: bg1. Output is being written to: /o/bg1.output").
			background(2, "w", c.between, "bg2", "Command running in background with ID: bg2. Output is being written to: /o/bg2.output").
			notice(60, "bg1", "completed", `Background command "x" completed (exit code 0)`, "/o/bg1.output").
			run(70, "cat r/f.done; grep -E 'FINISH|rc=' r/f.txt | tail -8 | cut -c1-200", "rc=0\nFINISH: sprint 12 closed and pushed", false)
		same(t, c.name, deeds(p.lead("s").Facts), c.want)
	}
}

// Before the commit the command shows what its own check printed.
func TestACloseCommitBehindACheck(t *testing.T) {
	const subject = "chore(s12): finalize snapshot — sprint 12 closed"
	const commit = "git add a.md; git commit -m '" + subject + "' -m 'by x' 2>&1 | tail -1; git log --oneline -3"
	const output = "rc=0\nPASS x\n ok a.md\n 1 file changed, 2 insertions(+), 24 deletions(-)\n0a1b2c3d4 " + subject + "\n1a1b2c3d4 x"
	for _, c := range []struct {
		name, before string
		did          bool
	}{
		{"as it was typed", `S=/s; cd /w; x --only a.md > "$S/b.txt" 2>&1; echo "rc=$?"; head -2 "$S/b.txt"; `, true},
		{"an old program of the pipeline", `S=/s; cd /w; scripts/ai-dlc/verdict.sh validate-artifact-budget --only a.md > "$S/b.txt" 2>&1; echo "rc=$?"; head -2 "$S/b.txt"; `, true},
		{"cat", "x > /s/b.txt; cat /s/b.txt; ", true},
		{"a file from before", "x > /s/b.txt; head -2 /s/old.txt; ", false},
		{"one of two is from before", "x > /s/b.txt; cat /s/b.txt /s/old.txt; ", false},
		{"git wrote it", "git commit -m docs > /s/b.txt; head -2 /s/b.txt; ", false},
		{"it is a copy", "cat /s/old.txt > /s/b.txt; head -2 /s/b.txt; ", false},
		{"it and its errors were added to", "x &>> /s/b.txt; head -2 /s/b.txt; ", false},
		{"only its errors are added, to another file", "x > /s/b.txt 2>> /s/e.txt; head -2 /s/b.txt; ", true},
		{"it was added to", "x >> /s/b.txt; head -2 /s/b.txt; ", false},
		{"it was written over", "x > /s/b.txt; cp /s/old.txt /s/b.txt; head -2 /s/b.txt; ", false},
		{"it is written after", "head -2 /s/b.txt; x > /s/b.txt; ", false},
		{"git wrote into it too", "x > /s/b.txt; git commit -m docs > /s/b.txt; head -2 /s/b.txt; ", false},
		{"a tee writes over it", "x > /s/b.txt; cat /s/old.txt | tee /s/b.txt; head -2 /s/b.txt; ", false},
		{"names that the line does not tell", `x > "$A/b.txt"; head -2 "$B/old.txt"; `, false},
		{"another file of the same directory", `S=/s; x > "$S/b.txt"; head -2 "$S/old.txt"; `, false},
		{"another directory by then", `S=r; cd /v; x > "$S/b.txt"; cd /w; head -2 "$S/b.txt"; `, false},
		{"a variable with two values", `S=/s; x > "$S/b.txt"; S=/v; head -2 "$S/b.txt"; `, false},
		{"git writes over it by its full name", `S=/s; x > "$S/b.txt"; git commit -m docs > /s/b.txt; head -2 "$S/b.txt"; `, false},
		{"a copy over it, a variable in the name", `S=/s; x > "$S/b.txt"; cp /s/old.txt "$S/b.txt"; head -2 "$S/b.txt"; `, false},
		{"looked at twice", "x > /s/b.txt; tail -1 /s/b.txt; head -2 /s/b.txt; ", true},
		{"git behind another program", "env git commit -m docs > /s/b.txt; head -2 /s/b.txt; ", false},
		{"git in a shell", "bash -c 'git commit -m docs' > /s/b.txt; head -2 /s/b.txt; ", false},
		{"git in a group", "( cd /w; git commit -m docs ) > /s/b.txt; head -2 /s/b.txt; ", false},
		{"git before it in a group", "( git commit -m docs; x ) > /s/b.txt; head -2 /s/b.txt; ", false},
		{"git before it in braces", "{ git commit -m docs; x; } > /s/b.txt; head -2 /s/b.txt; ", false},
		{"git before it in a pipe", "git commit -m docs | y > /s/b.txt; head -2 /s/b.txt; ", false},
		{"it runs only when another fails", "true || x > /s/b.txt; head -2 /s/b.txt; ", false},
		{"it runs only when another works", "false && x > /s/b.txt; head -2 /s/b.txt; ", false},
		{"it stands in a branch", "if false; then x > /s/b.txt; fi; head -2 /s/b.txt; ", false},
		{"it stands second in a branch", "if false; then :; x > /s/b.txt; fi; head -2 /s/b.txt; ", false},
		{"lines of their own", "cd /w\nx > /s/b.txt\nhead -2 /s/b.txt\n", true},
		{"git handed to another program", "y git commit -m docs > /s/b.txt; head -2 /s/b.txt; ", false},
		{"a file written over it", "x > /s/b.txt; cat /s/old.txt > /s/b.txt; head -2 /s/b.txt; ", false},
		{"a copy over it, the whole name in a variable", `V=/s/b.txt; x > "$V"; cp /s/old.txt "$V"; head -2 "$V"; `, false},
		{"the whole name in a variable", `V=/s/b.txt; x > "$V"; head -2 "$V"; `, true},
		{"emptied by a redirection alone", `x > /s/b.txt; > /s/b.txt; head -2 /s/b.txt; `, false},
		{"a part of the name is made anew", `x > "/s/$RANDOM/b.txt"; head -2 "/s/$RANDOM/b.txt"; `, false},
		{"a program that only prints what it reads", "tr -d x < /s/old.txt > /s/b.txt; head -2 /s/b.txt; ", false},
		{"a file is its input", "x < /s/old.txt > /s/b.txt; head -2 /s/b.txt; ", false},
		{"such a program without an input that is told", "paste /s/old.txt > /s/b.txt; head -2 /s/b.txt; ", false},
		{"it runs beside", "x > /s/b.txt & head -2 /s/b.txt; ", false},
		{"another runs beside", "git push > /s/b.txt & x > /s/b.txt; head -2 /s/b.txt; ", false},
		{"written over by a name that is not told", `x > /s/b.txt; for F in /s/a.txt /s/b.txt; do git commit -m docs > "$F"; done; head -2 /s/b.txt; `, false},
		{"a copy over it by a pattern", "x > /s/b.txt; cp /s/old.txt /s/b.*; head -2 /s/b.txt; ", false},
		{"a copy over its directory", "x > /s/b.txt; cp /v/* /s/; head -2 /s/b.txt; ", false},
		{"a copy over it, a name that is not told", "x > /s/b.txt; cp /s/old.txt ${V:-/s/b.txt}; head -2 /s/b.txt; ", false},
		{"a program between", "x > /s/b.txt; y; head -2 /s/b.txt; ", false},
		{"its errors go elsewhere", "x > /s/b.txt; echo a 2> /s/b.txt; head -2 /s/b.txt; ", false},
		{"written again after another", "y > /s/b.txt; cp a c; x > /s/b.txt; echo a; head -2 /s/b.txt; ", true},
		{"grep names it as a pattern", "x > /s/b.txt; grep --regexp=x /s/old.txt /s/b.txt; ", false},
		{"whether it works or not", "x > /s/b.txt || true; head -2 /s/b.txt; ", true},
		{"by its input", "x > /s/b.txt; head -2 < /s/b.txt; ", true},
		{"awk can print a text of its own", "x > /s/b.txt; awk '{print}' /s/b.txt; ", false},
		{"git in a variable", "G=git; $G commit -m docs > /s/b.txt; head -2 /s/b.txt; ", false},
		{"a program below a directory of that name", "/w/git/x --only a.md > /s/b.txt; head -2 /s/b.txt; ", true},
		{"another program shows it", "x > /s/b.txt; y /s/b.txt; ", false},
		{"no file", "x > /s/b.txt; head -2; ", false},
	} {
		l := (&tape{}).run(0, c.before+commit, output, false).lead("s")
		var want []string
		if c.did {
			want = []string{"1:end:12"}
		}
		same(t, c.name, deeds(l.Facts), want)
		same(t, c.name+": a doubt", len(l.Unclear) > 0, !c.did)
	}
}

// A word that the line does not tell can be an option, but not where an option's value stands.
func TestAReviewProgramsOptions(t *testing.T) {
	for more, want := range map[string]int{
		"--check-serial /w/$F --gate qa --story b.md --lead-range 0a1b2c3 1a1b2c3":   0,
		"--check-serial $PWD/a.md --gate qa --lead-range $A $B":                      0,
		"--check-serial $D/a.md --gate qa --story b.md --lead-range 0a1b2c3 1a1b2c3": 0,
		"--record-run $PWD/a.md --frozen $A --dir d -- $X":                           0,
		"r --gate qa --out $PWD/r.md":                                                0,
		"--check-serial $PWD/a.md --gate qa --transcript-dir /t":                     1,
		"--check-serial $PWD/a.md --gate qa --range $R --transcript-dir /t":          1,
		"--check-serial $PWD/a.md --gate qa $MORE":                                   1,
		"$MORE --check-serial a.md --gate qa":                                        1,
		"r --gate qa --out r.md --record-run $X":                                     1,
	} {
		same(t, more, len((&tape{}).run(0, "bash scripts/ai-dlc/merge-review-shards.sh "+more+" 2>&1 | tail -5", "ok", false).lead("s").Unclear), want)
	}
}

// Of a text, only the shell's own list of words can hold an option that sets a step.
func TestAnActivityWithASign(t *testing.T) {
	for more, want := range map[string]int{
		`--activity "$V a b/c d"`:                  0,
		`--activity "$V story @ 0a1b2c3 in b/c d"`: 0,
		`--activity "$V story @ 0a1b2c3 d"`:        0,
		`--activity "x.md@<$V> a"`:                 0,
		`--activity "$(date) x @ 0a1b2c3"`:         0,
		`"$@"`:                                     1,
		`"${@}"`:                                   1,
		`"${@:2}"`:                                 1,
		`"${ops[@]}"`:                              1,
		`"${!ops[@]}"`:                             1,
		`"$ops[@]"`:                                1,
		`"${(v)ops[@]}"`:                           1,
		`"${^ops[@]}"`:                             1,
		`"${${(f)X}[@]}"`:                          1,
		`"${(@)ops}"`:                              1,
		`"${(@f)X}"`:                               1,
		`"${ops[@]:1}"`:                            1,
		`--activity "$(x "$@")"`:                   1,
	} {
		same(t, more, len((&tape{}).run(0, "bash scripts/ai-dlc/snapshot-update.sh "+more, "1 op(s) written to x", false).lead("s").Unclear), want)
	}
}
