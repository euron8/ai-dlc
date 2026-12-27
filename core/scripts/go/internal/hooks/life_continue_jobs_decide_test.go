package hooks

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
	"ai-dlc/internal/state"
	"ai-dlc/internal/steer"
)

// lifeTag stands for a notice's opening tag; the shipped one is read from the declaration.
const lifeTag = "<note"

type lifeM = map[string]any

func lifeAt(sec int) string {
	return time.Unix(lifeT0+int64(sec), 0).UTC().Format("2006-01-02T15:04:05.000Z")
}

func lifeLines(t *testing.T, lines ...lifeM) string {
	t.Helper()
	var b strings.Builder
	for _, l := range lines {
		data, err := json.Marshal(l)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(append(data, '\n'))
	}
	return b.String()
}

// The transcript's lines, each at a second counted from lifeT0.
func lifeUse(sec int, id, name string, in lifeM) lifeM {
	return lifeM{"type": "assistant", "timestamp": lifeAt(sec), "message": lifeM{"role": "assistant", "content": []any{lifeM{"type": "tool_use", "id": id, "name": name, "input": in}}}}
}

func lifeRes(sec int, id string, kept lifeM) lifeM {
	return lifeM{"type": "user", "timestamp": lifeAt(sec), "toolUseResult": kept, "message": lifeM{"role": "user", "content": []any{lifeM{"type": "tool_result", "tool_use_id": id, "content": "ok"}}}}
}

func lifeSay(sec int, text string) lifeM {
	return lifeM{"type": "assistant", "timestamp": lifeAt(sec), "message": lifeM{"role": "assistant", "content": []any{lifeM{"type": "text", "text": text}}}}
}

func lifeUser(sec int, text string) lifeM {
	return lifeM{"type": "user", "timestamp": lifeAt(sec), "message": lifeM{"role": "user", "content": text}}
}

func lifeQueue(sec int, op, text string) lifeM {
	return lifeM{"type": "queue-operation", "timestamp": lifeAt(sec), "operation": op, "content": text}
}

func lifeQueuedWords(sec int, kind, text string) lifeM {
	return lifeM{"type": "attachment", "timestamp": lifeAt(sec), "attachment": lifeM{"type": "queued_command", "prompt": text, "origin": lifeM{"kind": kind}}}
}

func lifeNotice(task, use string) string {
	return lifeTag + "><task-id>" + task + "</task-id><tool-use-id>" + use + "</tool-use-id></note>"
}

var lifeAck = lifeM{"isAsync": true, "status": "async_launched", "agentId": "a1"}

func TestLifeJobs(t *testing.T) {
	launch := []lifeM{lifeUse(-100, "u1", "Agent", lifeM{}), lifeRes(-99, "u1", lifeAck)}
	push := []lifeM{lifeUse(-50, "u2", "Bash", lifeM{"command": "git push origin HEAD"}), lifeRes(-49, "u2", lifeM{"backgroundTaskId": "b1"})}
	again := []lifeM{lifeUse(-31, "u3", "SendMessage", lifeM{}), lifeRes(-30, "u3", lifeM{"resumedAgentId": "a1"})}
	and := func(base []lifeM, more ...lifeM) []lifeM { return append(append([]lifeM{}, base...), more...) }
	side := lifeUse(-10, "u9", "Agent", lifeM{})
	side["isSidechain"] = true
	sideAck := lifeRes(-9, "u9", lifeAck)
	sideAck["isSidechain"] = true
	noTime := lifeUse(-10, "u4", "Agent", lifeM{})
	delete(noTime, "timestamp")
	for _, c := range []struct {
		name  string
		lines []lifeM
		ended []string
		want  string // the job's id, "" for none live
		age   int64
	}{
		{"nothing", nil, nil, "", 0},
		{"launched", launch, nil, "u1", 100},
		{"launched, not acknowledged", launch[:1], nil, "", 0},
		{"launched, given its result", and(launch, lifeRes(-5, "u1", lifeM{})), nil, "", 0},
		{"another's result", and(launch, lifeRes(-5, "u7", lifeM{})), nil, "u1", 100},
		{"notice by tool use", and(launch, lifeQueue(-200, "enqueue", lifeNotice("zz", "u1")), lifeUser(-199, lifeNotice("zz", "u1"))), nil, "", 0},
		{"notice by task", and(launch, lifeQueue(-200, "enqueue", lifeNotice("a1", "zz")), lifeUser(-199, lifeNotice("a1", "zz"))), nil, "", 0},
		{"stopped by the ledger", launch, []string{"u1"}, "", 0},
		{"another stopped", launch, []string{"u7"}, "u1", 100},
		{"in a subagent", []lifeM{side, sideAck}, nil, "", 0},
		{"no time", []lifeM{noTime, lifeRes(-9, "u4", lifeAck)}, nil, "", 0},
		{"started in the future", []lifeM{lifeUse(5, "u5", "Agent", lifeM{}), lifeRes(6, "u5", lifeAck)}, nil, "", 0},
		{"at the hour", []lifeM{lifeUse(-3600, "u5", "Agent", lifeM{}), lifeRes(-1, "u5", lifeAck)}, nil, "u5", 3600},
		{"past the hour", []lifeM{lifeUse(-3601, "u5", "Agent", lifeM{}), lifeRes(-1, "u5", lifeAck)}, nil, "", 0},
		{"the newest of two", and([]lifeM{lifeUse(-9000, "u5", "Agent", lifeM{}), lifeRes(-8999, "u5", lifeAck)}, launch...), nil, "u1", 100},

		{"started again", and(launch, append([]lifeM{lifeRes(-40, "u1", lifeM{})}, again...)...), nil, "a1", 30},
		{"started again, later notice", and(again, lifeQueue(-20, "enqueue", lifeNotice("a1", "zz")), lifeUser(-19, lifeNotice("a1", "zz"))), nil, "", 0},
		{"started again after a notice", and([]lifeM{lifeQueue(-60, "enqueue", lifeNotice("a1", "zz")), lifeUser(-59, lifeNotice("a1", "zz"))}, again...), nil, "a1", 30},

		{"push", push, nil, "b1", 49},
		{"push ended", and(push, lifeQueue(-20, "enqueue", lifeNotice("b1", "u2")), lifeUser(-19, lifeNotice("b1", "u2"))), nil, "", 0},
		{"push stopped", and(push, lifeUse(-10, "u6", "TaskStop", lifeM{"task_id": "b1"})), nil, "", 0},
		{"push killed by its old name", and(push, lifeUse(-10, "u6", "KillShell", lifeM{"shell_id": "b1"})), nil, "", 0},
		{"another task stopped", and(push, lifeUse(-10, "u6", "TaskStop", lifeM{"task_id": "b7"})), nil, "b1", 49},
		{"unbounded command", []lifeM{lifeUse(-50, "u2", "Bash", lifeM{"command": "npm start"}), lifeRes(-49, "u2", lifeM{"backgroundTaskId": "b1"})}, nil, "", 0},

		{"notice in the queue", and(launch, lifeQueue(-20, "enqueue", lifeNotice("a1", "u1"))), nil, "a1", 20},
		{"notice too old", and(launch, lifeQueue(-121, "enqueue", lifeNotice("a1", "u1"))), nil, "", 0},
		{"notice at its bound", and(launch, lifeQueue(-120, "enqueue", lifeNotice("a1", "u1"))), nil, "a1", 120},
		{"notice for no one of ours", []lifeM{lifeQueue(-20, "enqueue", lifeNotice("a9", "u9"))}, nil, "", 0},
		{"notice taken out", and(launch, lifeQueue(-20, "enqueue", lifeNotice("a1", "u1")), lifeQueue(-19, "remove", lifeNotice("a1", "u1"))), nil, "", 0},
		{"another taken out", and(launch, lifeQueue(-20, "enqueue", lifeNotice("a1", "u1")), lifeQueue(-19, "remove", "x")), nil, "a1", 20},
		{"queue moved on", and(launch, lifeQueue(-20, "enqueue", lifeNotice("a1", "u1")), lifeQueue(-19, "dequeue", "")), nil, "a1", 20},
		{"queue emptied", and(launch, lifeQueue(-20, "enqueue", lifeNotice("a1", "u1")), lifeQueue(-19, "popAll", "")), nil, "", 0},
		{"unknown queue step", and(launch, lifeQueue(-20, "enqueue", lifeNotice("a1", "u1")), lifeQueue(-19, "q\u00e9", "")), nil, "", 0},
		{"operator's words in the queue", and(launch, lifeQueue(-20, "enqueue", "see "+lifeNotice("a1", "u1"))), nil, "", 0},
		{"its use quoted in typed words that were queued", and(launch, lifeQueue(-20, "enqueue", "why is <tool-use-id>u1</tool-use-id> slow")), nil, "", 0},
		{"its use quoted in delivered words", and(launch, lifeUser(-20, "why is <tool-use-id>u1</tool-use-id> slow")), nil, "u1", 100},
		{"its use quoted by the lead", and(launch, lifeSay(-20, "<tool-use-id>u1</tool-use-id>")), nil, "u1", 100},
		{"its use with no tag around it", and(launch, lifeQueue(-20, "enqueue", "why is u1 of a1 slow")), nil, "u1", 100},
		{"another use quoted", and(launch, lifeQueue(-20, "enqueue", "why is <tool-use-id>u7</tool-use-id> slow")), nil, "u1", 100},
		{"its task quoted in the queue", and(launch, lifeQueue(-20, "enqueue", "why is <task-id>a1</task-id> slow")), nil, "", 0},
		{"another task quoted in the queue", and(launch, lifeQueue(-20, "enqueue", "why is <task-id>a7</task-id> slow")), nil, "u1", 100},
		{"a notice with no closing tag", and(launch, lifeQueue(-20, "enqueue", strings.TrimSuffix(lifeNotice("zz", "u1"), "</note>"))), nil, "", 0},
		{"another's notice with no closing tag", and(launch, lifeQueue(-20, "enqueue", strings.TrimSuffix(lifeNotice("zz", "u7"), "</note>"))), nil, "u1", 100},
		{"started again, a later notice with no closing tag", and(again, lifeQueue(-20, "enqueue", lifeTag+"><task-id>a1</task-id>")), nil, "", 0},
		{"push, a notice with no closing tag", and(push, lifeQueue(-20, "enqueue", lifeTag+"><task-id>b1</task-id>")), nil, "", 0},
	} {
		recs := lifeRecs([]byte(lifeLines(t, c.lines...)))
		job, live := lifeJobNewest(recs, lifeTag, lifeTeammates{Ended: c.ended}, lifeT0)
		if live != (c.want != "") || live && (job.ID != c.want || job.Age != c.age) {
			t.Errorf("%s: %+v live %v, want %q at %d", c.name, job, live, c.want, c.age)
		}
	}
	recs := lifeRecs([]byte(lifeLines(t, and(launch, lifeQueue(-20, "enqueue", lifeNotice("a1", "u1")))...)))
	if job, live := lifeJobNewest(recs, "", lifeTeammates{}, lifeT0); live {
		t.Errorf("a queued notice was seen with no tag declared: %+v", job)
	}
	// With no tag declared nothing in the queue is a notice, and everything else is judged as it is with one.
	for _, c := range []struct {
		name  string
		lines []lifeM
		want  string
	}{
		{"a teammate", launch, "u1"},
		{"a teammate's notice", and(launch, lifeQueue(-20, "enqueue", lifeNotice("zz", "u1"))), ""},
		{"one started again", again, "a1"},
		{"one started again, a later notice", and(again, lifeQueue(-20, "enqueue", lifeNotice("a1", "zz"))), ""},
		{"a push", push, "b1"},
		{"a push's notice", and(push, lifeQueue(-20, "enqueue", lifeNotice("b1", "u2"))), ""},
	} {
		for _, bound := range []bool{false, true} {
			mates := lifeTeammates{Read: bound, Bound: map[string]bool{"u1": true}, Possible: []string{"u1"}}
			job, live := lifeJobNewest(lifeRecs([]byte(lifeLines(t, c.lines...))), "", mates, lifeT0)
			if live != (c.want != "") || live && job.ID != c.want {
				t.Errorf("%s, bound %v, no tag declared: %+v live %v, want %q", c.name, bound, job, live, c.want)
			}
		}
	}

	role := map[string]bool{"u1": true}
	for _, c := range []struct {
		name  string
		lines []lifeM
		mates lifeTeammates
		want  string
	}{
		{"bound, not possible", launch, lifeTeammates{Bound: role, Read: true}, ""},
		{"bound, another is live", launch, lifeTeammates{Bound: role, Read: true, Possible: []string{"u2"}}, ""},
		{"bound and live", launch, lifeTeammates{Bound: role, Read: true, Possible: []string{"u1"}}, "u1"},
		{"bound and live, and a result", and(launch, lifeRes(-5, "u1", lifeM{})), lifeTeammates{Bound: role, Read: true, Possible: []string{"u1"}}, ""},
		{"bound and live, and a notice", and(launch, lifeQueue(-200, "enqueue", lifeNotice("a1", "u1"))), lifeTeammates{Bound: role, Read: true, Possible: []string{"u1"}}, ""},
		{"bound and live, its use quoted", and(launch, lifeQueue(-20, "enqueue", "why is <tool-use-id>u1</tool-use-id> slow")), lifeTeammates{Bound: role, Read: true, Possible: []string{"u1"}}, ""},
		{"no role, and a notice", and(launch, lifeQueue(-200, "enqueue", lifeNotice("a1", "u1"))), lifeTeammates{Read: true, Possible: []string{"u1"}}, ""},
		{"no role", launch, lifeTeammates{Bound: map[string]bool{"u7": true}, Read: true}, "u1"},
		{"bound, not read", launch, lifeTeammates{Bound: role}, "u1"},
		{"bound, not read, ended in the transcript", and(launch, lifeRes(-5, "u1", lifeM{})), lifeTeammates{Bound: role, Possible: []string{"u1"}}, ""},
		{"started again after its row closed", and(launch, again...), lifeTeammates{Ended: []string{"u1"}, Bound: role, Read: true}, "a1"},
	} {
		if job, live := lifeJobNewest(lifeRecs([]byte(lifeLines(t, c.lines...))), lifeTag, c.mates, lifeT0); live != (c.want != "") || live && job.ID != c.want {
			t.Errorf("%s: %+v live %v, want %q", c.name, job, live, c.want)
		}
	}
}

func TestLifeRecs(t *testing.T) {
	blob := lifeUser(-1, "copied")
	blob["type"] = "api-request-blob"
	whole := lifeLines(t, lifeUser(-9, "one"), blob, lifeSay(-3, "a\x00\u00a0\u00e9\tb"))
	recs := lifeRecs([]byte("not json \xff\n" + whole))
	if len(recs) != 2 || recs[0].Text != "one" || recs[1].Text != "a\x00\u00a0\u00e9\tb" {
		t.Errorf("%d lines: %+v", len(recs), recs)
	}
	recs = lifeRecs([]byte(whole + `{"type":"user","mess`))
	if len(recs) != 2 {
		t.Errorf("a half-written last line: %d lines", len(recs))
	}
	if got := lifeToolMark(recs, "s"); got != "s:none" {
		t.Errorf("mark with no call: %q", got)
	}
	recs = lifeRecs([]byte(lifeLines(t, lifeUse(-5, "u1", "Bash", nil), lifeUse(-4, "u2", "Bash", nil), lifeSay(-3, "x"), lifeUser(-2, "y"))))
	if got := lifeToolMark(recs, "s"); got != "s:u2" {
		t.Errorf("mark: %q", got)
	}
}

func TestLifeBoundedWork(t *testing.T) {
	run := shcmdProgram + " "
	yes := []string{"git push", "git -C x push -u origin HEAD", "cd a && git push", "env git push", "(git push)", "git push >x", "git push -u\necho a", "git push;echo a", "A=git git -C push push&",
		"x=$(git push)", "echo a || git push",
		"case=$x; git push", "echo \"case $x in\"; git push", "echo \"$(date)\" && git push", "git push >log 2>&1", "echo x >log; git push", "A=1 B=\"x y\" git push", "git push \\\n  origin HEAD", "cd a && \\\ngit push",
		"git -C \"a b\" push", "bash -c 'x'; git push", "bash x/" + shcmdOldGateRun + " \"a b\" >o", run + round.WaitVerb + " \"a b\" >o",
		"bash scripts/x/" + steer.SkillUpdater + " anything at all", "scripts/" + steer.SkillUpdater + " pull", "FOO=1 git push",
		"cat <<E\nplain words\nE\ngit push", "for f in a b; do git add $f; done; git push"}
	for _, v := range lifeBoundedVerbs() {
		yes = append(yes, run+v, run+v+" x y", "echo a; "+run+v)
	}
	if len(lifeBoundedOld) != 22 {
		t.Errorf("%d old names", len(lifeBoundedOld))
	}
	for n := range lifeBoundedOld {
		yes = append(yes, "bash scripts/x/"+n+" y", "scripts/x/"+n)
	}
	for _, c := range yes {
		if !lifeBoundedWork(c) {
			t.Errorf("not counted: %q", c)
		}
	}
	no := []string{"case $x in a) git push;; *) npm start;; esac", "case $x in\na) git push ;;\n*) npm start ;;\nesac", "case $x in (a) git push;; esac", "case $x in a) x;; esac; git push",
		"echo \"$(git push)\" && npm start", "x=\"$(git push)\"", "echo \"$(x/" + shcmdOldGateRun + ")\"", "echo \"`git push`\"",
		">log git push", "2>&1 git push", "<x git push", "&>log git push", ">log " + run + round.WaitVerb + " x", ">log scripts/" + steer.SkillUpdater + " pull",
		"\"$D\"/" + shcmdOldGateRun, "A=(1 2) git push", "A=(git push) npm start", "A=\\  git push", "git \\\npush", "g\\it push", "git pu\\sh", "git -C a\\ b push", "./a\\ b/" + shcmdOldGateRun, "x/round-run\\" + shcmdExt,
		"bash \\\nx/" + shcmdOldGateRun, run + "round \\\nwait x", "\"" + shcmdProgram + "\" " + round.WaitVerb + " a", run + "\"round\" wait x",
		"bash -c 'x; git push'", "bash -c 'x; x/" + shcmdOldGateRun + "'", "bash -c \"bash -c 'x; git push'\"", "bash -c git\\ push; cat <<E\ngit push x\nE",
		"bash -c 'git push'", "eval 'git push'", "eval git push", "bash <<'E'\ngit push\nE", "sh -s <<E\ngit push\nE", "bash <<< 'git push'",
		"git push>x", "git push\necho a", "scripts/x/" + shcmdOldGateRun + "\necho a", "nohup git push", "timeout 9 git push", "/usr/bin/git push", "git -c a=b push", "git -C x -C y push", "git 'push'", "{ git push; }", "if true; then git push; fi",
		"bash -x scripts/x/" + shcmdOldGateRun, "zsh scripts/x/" + shcmdOldGateRun, "\"scripts/x/" + shcmdOldGateRun + "\"", "nohup " + run + round.WaitVerb + " x", "bash -c '" + run + round.WaitVerb + " x'",
		"", "npm start", "echo git push", "git pull", "git status # push", "grep -n '" + shcmdOldWait + "' f", "cat scripts/x/" + shcmdOldGateRun,
		"until git push; do sleep 1; done", "while true; do git push; done", "for i in 1 2; do git push; done",
		"git push; while true; do sleep 1; done", "until false; do :; done & git push", "bash -c 'while true; do git push; done'",
		"bash -c 'while true; do :; done'; git push", "eval 'while true; do :; done'; git push", "bash <<E\nwhile true; do :; done\ngit push\nE",
		"python3 <<E\nwhile true:\n  pass\nE\ngit push", "cat <<E\ngit push\nE", "git push 'unclosed", run + "round waits x", run + "round", "x-" + shcmdEntry + " round wait x",
		"scripts/" + steer.SkillUpdater + "r x", "scripts/x-" + shcmdOldWait + " x", "git\u00a0push", "git push\u00e9", "git pu\x00sh", "git pus\xffh"}
	for _, c := range no {
		if lifeBoundedWork(c) {
			t.Errorf("counted: %q", c)
		}
	}
	deep := "git push"
	for i := 0; i < lifeCommandDeep+1; i++ {
		deep = "eval " + "\"" + strings.NewReplacer("\\", "\\\\", "\"", "\\\"").Replace(deep) + "\""
	}
	if lifeBoundedWork(deep) {
		t.Error("a command nested past the bound was counted")
	}
	for _, v := range []string{record.SnapshotUpdateVerb, record.CheckpointDoneVerb, state.StoryIntegrateVerb, state.RetroMergeVerb, shcmdGateArms, shcmdGateClose} {
		if !lifeBoundedWork(run + v) {
			t.Errorf("verb %q", v)
		}
	}
}

// A handoff step raises the pause under its verb when it does under its script.
func TestLifeTouchVerbsAreTheirScripts(t *testing.T) {
	seen := map[bool]int{}
	for _, r := range base.ReplacedAll() {
		if lifeBase(r.Old) != shcmdOldHandoffRun {
			continue
		}
		touches := func(command string) bool {
			for _, rec := range lifeParsed(t, lifeUse(-1, "t1", "Bash", lifeM{"command": command})) {
				for _, b := range rec.Blocks {
					return lifeTouches(b, "x.flag")
				}
			}
			return false
		}
		verb, script := touches(r.Verb), touches("bash "+r.Old+" "+r.Form)
		if seen[verb]++; verb != script {
			t.Errorf("%s: %v; %s %s: %v", r.Verb, verb, r.Old, r.Form, script)
		}
	}
	if seen[true] < 2 || seen[false] < 1 {
		t.Errorf("steps that raise it and steps that do not: %v", seen)
	}
}

// A verb counts when, and only when, a script it replaces counts.
func TestLifeBoundedVerbsAreTheirScripts(t *testing.T) {
	scripts := map[string]bool{} // by verb: one of its scripts counts
	for _, r := range base.ReplacedAll() {
		if verb, ok := strings.CutPrefix(r.Verb, shcmdEntry+" "); ok {
			scripts[verb] = scripts[verb] || lifeBoundedWork("bash "+r.Old+" "+r.Form+" x")
		}
	}
	seen := map[bool]int{}
	for verb, scriptCounts := range scripts {
		verbCounts := lifeBoundedWork(shcmdProgram + " " + verb + " x")
		if seen[scriptCounts]++; verbCounts != scriptCounts {
			t.Errorf("%s counts: %v; a script it replaces counts: %v", verb, verbCounts, scriptCounts)
		}
	}
	if seen[true] < 10 || seen[false] < 10 {
		t.Errorf("verbs that count and verbs that do not: %v", seen)
	}
}
