package extract

import (
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

const engine = "core/scripts/go/ai-dlc"

// Each call beside the nearest one that does nothing.
func TestWhatACallDid(t *testing.T) {
	const wrote = "2 op(s) written to _bmad-output/pipeline-snapshot.md"
	const nonce = "requirements-20300102T000005Z"
	for _, c := range []struct {
		name, command, output string
		bad                   bool
		want                  []string
	}{
		{"a step", engine + " snapshot update --set current_step_file architecture.md", wrote, false, []string{"1:step:architecture"}},
		{"a step, program in a variable", "P=scripts/ai-dlc/go/ai-dlc; $P snapshot update --set current_step_file architecture.md", wrote, false, []string{"1:step:architecture"}},
		{"another field", engine + " snapshot update --set next_action architecture.md", wrote, false, nil},
		{"a step that failed", engine + " snapshot update --set current_step_file architecture.md", "refused", true, nil},
		{"a step, then a push that failed", engine + " snapshot update --set current_step_file architecture.md && git push", wrote + "\nrejected", true, []string{"1:step:architecture"}},
		{"a quoted step", "echo '" + engine + " snapshot update --set current_step_file architecture.md'", wrote, false, nil},
		{"a step in a here-document", "cat <<'X'\n" + engine + " snapshot update --set current_step_file architecture.md\nX", wrote, false, nil},
		{"a sprint's start", engine + " snapshot update --init requirements.md 12", wrote, false, []string{"1:start:12", "1:step:requirements"}},
		{"a story's step", engine + " story transition 12-1 done --set current_step_file implementation.md", wrote, false, []string{"1:step:implementation"}},
		{"the deployment's start", engine + " deploy enter", "RECORD: current_step_file: deploy-validate.md", false, []string{"1:step:deploy-validate"}},
		{"the deployment's route", engine + " deploy route", "RECORD: current_step_file: retro.md", false, []string{"1:step:retro"}},
		{"the deployment's route taken back", engine + " deploy unroute 7", "RECORD: sprint_id: 7\nRECORD: current_step_file: deploy-validate.md", false, []string{"1:step:deploy-validate"}},
		{"a deployment that moved nothing", engine + " deploy route", "HOLD", false, nil},
		{"a gate opens", engine + " gate arms --gate requirements --step requirements.md", "GATE-RUN requirements arms ADJUDICATE nonce=" + nonce, false,
			[]string{"1:open:requirements:requirements:" + nonce}},
		{"a gate's arms fail", engine + " gate arms --gate requirements --step requirements.md", "GATE-RUN requirements arms FAIL nonce=-", true, nil},
		{"a gate closes", engine + " gate close --gate requirements --nonce " + nonce + " --step requirements.md", "GATE-RUN requirements close PASS nonce=" + nonce + " pass=3", false,
			[]string{"1:close:requirements:requirements:" + nonce}},
		{"a gate's close fails", engine + " gate close --gate requirements --nonce " + nonce, "FAIL", true, nil},
		{"a refused close behind a pipe", engine + " gate close --gate requirements --nonce " + nonce + " 2>&1 | tail -3", "GATE-RUN requirements close FAIL nonce=" + nonce, false, nil},
		{"a refused step whose exit is hidden", engine + " snapshot update --set current_step_file architecture.md || true", "snapshot update: REFUSED: x", false, nil},
		{"a step in a variable", "S=architecture.md; " + engine + " snapshot update --set current_step_file \"$S\"", wrote, false, []string{"1:step:architecture"}},
		{"a step in a variable that the line does not set", engine + " snapshot update --set current_step_file \"$S\"", wrote, false, nil},
		{"a nonce in a variable", engine + " gate close --gate requirements --nonce \"$N\"", "GATE-RUN requirements close PASS nonce=" + nonce, false, []string{"1:close:requirements:" + nonce}},
		{"a story's close that starts gate 3", engine + " gate transition 12-1 close --transcript-dir /t", "GATE3-STARTED: 12-1\nlead rows owed at implementation-20300102T000005Z: none", false,
			[]string{"1:open:implementation:implementation-g3:implementation-20300102T000005Z"}},
		{"a merge that starts gate 3", engine + " round merge review a b --transcript-dir /t", "GATE3-STARTED: 12-1\nlead rows owed at implementation-20300102T000005Z: none", false,
			[]string{"1:open:implementation:implementation-g3:implementation-20300102T000005Z"}},
		{"a merge that starts none", engine + " round merge review a b --transcript-dir /t", "merged", false, nil},
		{"a refused step beside another that was written", engine + " snapshot update --set current_step_file architecture.md 2>&1; " + engine + " snapshot update --set next_action x", "snapshot update: REFUSED: x\n" + wrote, false, nil},
		{"two steps", engine + " snapshot update --set current_step_file requirements.md; " + engine + " snapshot update --set current_step_file architecture.md", wrote + "\n" + wrote, false, []string{"1:step:requirements", "1:step:architecture"}},
		{"two closes", engine + " gate close --gate a --nonce a-20300102T000001Z; " + engine + " gate close --gate b --nonce b-20300102T000002Z",
			"GATE-RUN a close PASS nonce=a-20300102T000001Z\nGATE-RUN b close PASS nonce=b-20300102T000002Z", false, []string{"1:close:a:a-20300102T000001Z", "1:close:b:b-20300102T000002Z"}},
		{"one run, two lines", engine + " gate close --gate a 2>&1 | cat", "GATE-RUN a close PASS nonce=a-1\nGATE-RUN a close PASS nonce=a-2", false, nil},
		{"a step, then a failed push, output hidden", engine + " snapshot update --set current_step_file architecture.md >/dev/null && git push", "rejected", true, nil},
		{"a program in braces", "P=scripts/ai-dlc/go/ai-dlc; ${P} snapshot update --set current_step_file architecture.md", wrote, false, []string{"1:step:architecture"}},
		{"a step in a variable of two values", "S=a.md; S=b.md; " + engine + " snapshot update --set current_step_file \"$S\"", wrote, false, nil},
		{"a step in a variable of a variable", "S=$T; " + engine + " snapshot update --set current_step_file \"$S\"", wrote, false, nil},
		{"a check that starts gate 3", engine + " round merge check-serial a --transcript-dir /t", "lead rows owed at implementation-20300102T000005Z: none", false,
			[]string{"1:open:implementation:implementation-g3:implementation-20300102T000005Z"}},
		{"the next gate 3", engine + " round merge next-gate3 --transcript-dir /t", "lead rows owed at implementation-20300102T000005Z: none", false,
			[]string{"1:open:implementation:implementation-g3:implementation-20300102T000005Z"}},
		{"a blocked retro", engine + " retro blocked", "BLOCKED: HARD_BLOCK push refused (x); pause flag set at y; never --no-verify", true, []string{"1:pause"}},
		{"the retro ends, the sprint in a variable", engine + " retro finish \"$N\" 40", "FINISH: sprint 12 closed and pushed", false, []string{"1:end:12", "1:step:retro"}},
		{"arms with a gate and a step in variables", engine + " gate arms --gate \"$G\" --step \"$S\"", "GATE-RUN requirements arms PASS nonce=" + nonce, false, []string{"1:open:" + nonce}},
		{"a program in a variable that the line does not set", "\"$AI\" snapshot update --set current_step_file architecture.md", wrote, false, []string{"1:step:architecture"}},
		{"another program in a variable", "\"$AI\" status", wrote, false, nil},
		{"a program below an unread directory", "AI=\"$(git rev-parse --show-toplevel)/scripts/ai-dlc/go/ai-dlc\"; \"$AI\" snapshot update --set current_step_file architecture.md", wrote, false, []string{"1:step:architecture"}},
		{"a flag below an unread directory", "touch \"$(git rev-parse --show-toplevel)/_bmad-output/pipeline-paused.flag\"", "", false, []string{"1:pause"}},
		{"a flag below a directory in a variable", "R=/p; touch $R/_bmad-output/pipeline-paused.flag", "", false, []string{"1:pause"}},
		{"a flag in a variable that holds one", "F=\"$R/pipeline-paused.flag\"; touch \"$F\"", "", false, []string{"1:pause"}},
		{"another file below an unread directory", "touch \"$R/other.flag\"", "", false, nil},
		{"a failed touch", "touch _bmad-output/pipeline-paused.flag", "denied", true, nil},
		{"a story's gate 3", engine + " gate transition 12-1 3", "lead rows owed at implementation-20300102T000005Z: none", false,
			[]string{"1:open:implementation:implementation-g3:implementation-20300102T000005Z"}},
		{"a story's gate 1, with a word of gate 3", engine + " gate transition 12-1 1", "lead rows owed at implementation-20300102T000005Z: none", false, nil},
		{"a story's gate 2", engine + " gate transition 12-1 2", "ok", false, nil},
		{"a gate given up", engine + " record checkpoint close --nonce " + nonce, "record checkpoint close: no gate is open at " + nonce, false, []string{"1:drop:" + nonce}},
		{"the retro ends", engine + " retro finish 12 40", "FINISH: sprint 12 closed and pushed", false, []string{"1:end:12", "1:step:retro"}},
		{"the retro's push is refused", engine + " retro finish 12 40", "FINISH: HARD_BLOCK push refused; pause flag set at x", true, []string{"1:pause"}},
		{"the retro's push may go again", engine + " retro finish 12 40", "FINISH: REPUSH", true, nil},
		{"a handoff ends", engine + " session handoff-finish", "driver signal touched, pause flag set, entry marker cleared.", false, []string{"1:pause"}},
		{"a blocked handoff that may go again", engine + " session handoff-blocked", "REPUSH", false, nil},
		{"a touched flag", "touch _bmad-output/pipeline-paused.flag", "", false, []string{"1:pause"}},
		{"another touched file", "touch _bmad-output/other.flag", "", false, nil},
		{"the pause is cleared", engine + " session clear-pause", "the pause flag is absent: x", false, []string{"1:unpause"}},
	} {
		p := (&tape{}).run(0, c.command, c.output, c.bad)
		same(t, c.name, deeds(p.lead("s").Facts), c.want)
	}
}

// A command that runs in the background has its outcome later: in the notice, and in what it printed.
func TestABackgroundCallIsJudgedByItsEnd(t *testing.T) {
	finish := engine + " retro finish 12 40"
	started := "Command running in background with ID: bg1. Output is being written to: /tmp/bg1.output"
	call := func() *tape { return (&tape{}).background(0, "b", finish, "bg1", started) }
	look := func(p *tape, sec int, text string) *tape {
		return p.use(sec, "look", "Read", obj{"file_path": "/tmp/bg1.output"}).result(sec+1, "look", text, false)
	}
	done := `Background command "x" completed (exit code 0)`
	failed := `Background command "x" failed with exit code 1 (exit code 1)`

	same(t, "ended well", deeds(call().notice(60, "bg1", "completed", done, "/tmp/bg1.output").lead("s").Facts), []string{"60:end:12", "60:step:retro"})
	same(t, "another command's end", deeds(call().notice(60, "bg2", "completed", done, "/tmp/bg2.output").lead("s").Facts), []string(nil))
	p := look(call().notice(60, "bg1", "failed", failed, "/tmp/bg1.output"), 61, "FINISH: HARD_BLOCK x; pause flag set at y").lead("s")
	same(t, "refused, read after the notice", deeds(p.Facts), []string{"60:pause"})
	p = look(call(), 50, "FINISH: HARD_BLOCK x; pause flag set at y").notice(60, "bg1", "failed", failed, "/tmp/bg1.output").lead("s")
	same(t, "refused, read before the notice", deeds(p.Facts), []string{"60:pause"})
	p = call().notice(60, "bg1", "failed", failed, "/tmp/bg1.output").lead("s")
	same(t, "refused, never read", deeds(p.Facts), []string(nil))
	same(t, "refused, never read: said", kinds(p.Unclear), []string{"a pause"})
	flag := (&tape{}).background(0, "b", "touch _bmad-output/pipeline-paused.flag", "bg1", started).lead("s")
	same(t, "a touch that never ended: said", kinds(flag.Unclear), []string{"a pause"})
	p = call().lead("s")
	same(t, "never ended", len(p.Facts), 0)
	same(t, "never ended: said", len(p.Unclear), 3)

	two := func(files string) []string {
		q := call().background(1, "b2", engine+" gate close --gate requirements --nonce "+gateNonce+" --step requirements.md", "bg2", strings.ReplaceAll(started, "bg1", "bg2"))
		q.use(50, "look", "Bash", obj{"command": "python3 show.py " + files}).result(51, "look", "FINISH: HARD_BLOCK x; pause flag set at y", false)
		return deeds(q.notice(60, "bg1", "failed", failed, "/tmp/bg1.output").lead("s").Facts)
	}
	same(t, "one call's file, given to a program", two("/tmp/bg1.output"), []string{"60:pause"})
	for range 40 { // in whatever order the files are kept
		same(t, "two calls' files, given to a program", two("/tmp/bg1.output /tmp/bg2.output"), []string(nil))
	}
}

// The tools beside Bash that run a shell: their result says nothing of the command's own exit.
func TestAnotherToolRunsAShell(t *testing.T) {
	const wrote = "snapshot update: 1 op(s) written to y"
	set := engine + " snapshot update --set current_step_file architecture.md"
	ctx := "mcp__plugin_context-mode_context-mode__ctx_"
	for _, c := range []struct {
		name, tool string
		input      obj
		output     string
		want       []string
		unclear    int
	}{
		{"execute", ctx + "execute", obj{"language": "shell", "code": set}, wrote, []string{"1:step:architecture"}, 0},
		{"execute, installed by hand", "mcp__context-mode__ctx_execute", obj{"language": "shell", "code": set}, wrote, []string{"1:step:architecture"}, 0},
		{"execute with no word of it", ctx + "execute", obj{"language": "shell", "code": set}, "", nil, 1},
		{"another language", ctx + "execute", obj{"language": "javascript", "code": "execSync('" + set + "')"}, wrote, nil, 1},
		{"another language that names its shell otherwise", ctx + "execute", obj{"language": "go", "code": "exec.Command(\"sh\", \"-c\", \"" + set + "\")"}, wrote, nil, 1},
		{"another language's own shell", ctx + "execute", obj{"language": "perl", "code": "system('" + set + "')"}, wrote, nil, 1},
		{"another language that did nothing", ctx + "execute", obj{"language": "javascript", "code": "execSync('" + set + "')"}, "x", nil, 0},
		{"another language that reads a log", ctx + "execute", obj{"language": "javascript", "code": "read(log).filter(l => /snapshot update/.exec(l))"}, wrote, nil, 0},
		{"another language that names no program", ctx + "execute", obj{"language": "javascript", "code": "print(log)"}, wrote, nil, 0},
		{"a batch", ctx + "batch", obj{"commands": []any{"ls", obj{"label": "x", "command": set}}}, wrote, []string{"1:step:architecture"}, 0},
		{"a search", ctx + "search", obj{"code": set, "language": "shell"}, wrote, nil, 0},
		{"a monitor", "Monitor", obj{"command": set}, wrote, []string{"1:step:architecture"}, 0},
	} {
		l := (&tape{}).use(0, "c", c.tool, c.input).result(1, "c", c.output, false).lead("s")
		same(t, c.name, deeds(l.Facts), c.want)
		same(t, c.name+": unclear", len(l.Unclear), c.unclear)
		same(t, c.name+": filed under", l.Events[0].Uses[0].Key, c.tool)
	}
}

func TestAHookRefusesAnotherTool(t *testing.T) {
	const tool = "mcp__plugin_context-mode_context-mode__ctx_execute"
	for text, want := range map[string]int{"PreToolUse:" + tool + " hook error: no": 0, "error: no": 1} {
		l := (&tape{}).use(0, "c", tool, obj{"language": "shell", "code": engine + " snapshot update --set current_step_file retro.md"}).result(1, "c", text, true).lead("s")
		same(t, text, []int{len(l.Facts), len(l.Unclear)}, []int{0, want})
	}
}

// A monitor's result says that it started; what its command prints comes in messages.
func TestAMonitor(t *testing.T) {
	watch := func() *tape {
		return (&tape{}).use(0, "c", "Monitor", obj{"command": engine + " snapshot update --set current_step_file retro.md"}).result(1, "c", "Monitor started (task m1, timeout 300000ms)", false)
	}
	event := func(p *tape, sec int, text string) *tape {
		return p.human(sec, spoken.task+">\n<task-id>m1</task-id>\n<event>"+text+"</event>\n</"+spoken.task[1:]+">")
	}
	did := event(event(event(watch(), 5, "wait"), 9, "1 op(s) written to x"), 20, "end").lead("s")
	same(t, "its output", deeds(did.Facts), []string{"9:step:retro"})
	const a, b = "GATE-RUN a close PASS nonce=a-20300102T000001Z pass=1", "GATE-RUN b close FAIL nonce=b-20300102T000002Z"
	two := (&tape{}).use(0, "c", "Monitor", obj{"command": engine + " gate close --gate a --nonce a-20300102T000001Z; " + engine + " gate close --gate b --nonce b-20300102T000002Z"}).
		result(1, "c", "Monitor started (task m1, timeout 300000ms)", false)
	twice := event(event(two, 5, a+"\n"+b), 6, a+"\n"+b).lead("s")
	same(t, "a message that the file holds twice", []int{len(twice.Facts), len(twice.Unclear)}, []int{1, 0})
	route := (&tape{}).use(0, "c", "Monitor", obj{"command": engine + " deploy route 2>&1 | tail -1"}).result(1, "c", "Monitor started (task m1, timeout 300000ms)", false)
	same(t, "a program that does it only sometimes", len(event(route, 5, "ROUTE: released").lead("s").Unclear), 1)
	same(t, "no output", len(event(watch(), 5, "wait").lead("s").Unclear), 1)
}

// What cannot be told is said, and only that.
func TestADoubt(t *testing.T) {
	set := engine + " snapshot update --set current_step_file architecture.md"
	for _, c := range []struct {
		name, command, output string
		bad                   bool
		want                  int
	}{
		{"no output, and the exit is its own", set, "", false, 0},
		{"no output behind a pipe", set + " | tail -1", "", false, 1},
		{"other output", set + " >/dev/null; echo done", "done", false, 1},
		{"refused", set + " | tail -1", "snapshot update: REFUSED: x", false, 0},
		{"a refusal's word in other text", set + " | tail -1", "THRESHOLD FAILED", false, 1},
		{"output hidden, and a later command failed", set + " >/dev/null && git push", "rejected", true, 1},
		{"output hidden, and a later command worked", set + " >/dev/null; true", "", false, 1},
		{"one refused, one written", set + " 2>&1; " + engine + " snapshot update --set next_action x 2>&1", "snapshot update: REFUSED: x\nsnapshot update: 1 op(s) written to y", false, 0},
		{"it worked and says something else", set, "odd", false, 1},
		{"it failed with text of its own", set, "usage", true, 0},
		{"a sprint in a variable, output hidden: its end and its pause", engine + " retro finish \"$N\" 40 >/dev/null", "", false, 2},
		{"a route that moved nothing", engine + " deploy route", "ROUTE: stay", false, 0},
		{"another program refused", set + " >/dev/null; " + engine + " gate arms --gate requirements", "GATE-RUN requirements arms FAIL nonce=-", true, 1},
		{"one of two was refused, the other's output is hidden", set + " >/dev/null; " + set, "snapshot update: REFUSED: x", true, 2},
		{"a check of the project's own failed", set + " >/dev/null && ./check.sh", "check: FAIL 3 tests", true, 1},
		{"a refusal that is quoted", set + " | tail -1", "see snapshot update: REFUSED", false, 1},
		{"a failed call with nothing printed", set, "", true, 0},
		{"a route whose output is hidden", engine + " deploy route >/dev/null; echo done", "done", false, 1},
		{"a route whose output is cut", engine + " deploy route 2>&1 | tail -1", "ROUTE: released by the operator's message x:", false, 1},
		{"a route that is blocked, behind a pipe", engine + " deploy route | tail -1", "ROUTE: HARD_BLOCK x", false, 0},
		{"more lines than runs", engine + " gate close --gate a; " + engine + " gate close --gate b", "GATE-RUN a close PASS nonce=a\nGATE-RUN a close PASS nonce=a\nGATE-RUN b close PASS nonce=b", false, 2},
		{"a field in a variable", engine + " snapshot update --set \"$K\" retro.md", "snapshot update: 1 op(s) written to y", false, 1},
		{"a program that another starts", "printf 'snapshot update' | xargs -n9 " + engine, "snapshot update: 1 op(s) written to y", false, 1},
		{"a program that another shell starts", "bash <<'X'\n" + set + "\nX", "snapshot update: 1 op(s) written to y", false, 1},
		{"a program that a function starts", "run(){ " + engine + " \"$@\"; }; run snapshot update --set current_step_file architecture.md", "snapshot update: 1 op(s) written to y", false, 1},
		{"a program that another starts, and nothing was done", "printf 'snapshot update' | xargs -n9 " + engine, "usage", false, 0},
		{"a log is read", "cd /x && grep -n 'snapshot update' log", "snapshot update: 1 op(s) written to y", false, 0},
		{"a project's check prints the same", "make test", "snapshot update: 1 op(s) written to y", false, 0},
		{"a blocked handoff behind a pipe", engine + " session handoff-blocked a 2>&1 | tail -1", "REPORT: x", false, 1},
		{"a blocked retro, output sent away, then its exit", engine + " retro blocked 12 a > /tmp/x 2>&1; echo rc=$?", "rc=0", false, 1},
		{"a blocked handoff that set none", engine + " session handoff-blocked a", "No pause flag was set.", false, 0},
		{"a finished retro behind a pipe", engine + " retro finish 12 40 | tail -1", "FINISH: sprint 12 closed and pushed", false, 0},
		{"a review checked, output hidden", engine + " round merge check-serial r.md --gate code-review >/dev/null 2>&1 && echo -n ''", "", false, 0},
		{"a review checked with the transcripts, output hidden", engine + " round merge check-serial r.md --gate code-review --transcript-dir d >/dev/null 2>&1 && echo -n ''", "", false, 1},
		{"a log is read and cut", "grep -n 'gate close' gate.log | cut -c1-200 || true", "12:GATE-RUN retro close PASS nonce=" + gateNonce + " pass=1", false, 0},
		{"logs are read by xargs", "ls | xargs -n 1 grep 'snapshot update'", "snapshot update: 1 op(s) written to y", false, 0},
		{"a program that another shell starts, then a commit", "bash <<'X'\n" + set + "\nX\ngit add -A && git commit -m x", "snapshot update: 1 op(s) written to y\n[main 1234567] x", false, 1},
		{"another field, then a commit", engine + " snapshot update --set foo x P && make && git commit -m x", "snapshot update: 1 op(s) written to y\n[main 1234567] x", false, 0},
		{"a script that did something", "bash /tmp/s.sh", "snapshot update: 1 op(s) written to y", false, 1},
		{"a script that did nothing here", "bash /tmp/s.sh", "done", false, 0},
		{"a script in quotes", "bash -c 'cd /x && bash /tmp/s.sh'", "snapshot update: 1 op(s) written to y", false, 1},
		{"a script, then a close that is read", "bash /tmp/s.sh; " + engine + " gate close --gate a --nonce " + gateNonce, "snapshot update: 1 op(s) written to y\nGATE-RUN requirements close PASS nonce=" + gateNonce + " pass=1", false, 1},
		{"a script that did nothing, then a close that is read", "bash /tmp/s.sh; " + engine + " gate close --gate a --nonce " + gateNonce, "GATE-RUN requirements close PASS nonce=" + gateNonce + " pass=1", false, 0},
		{"a build, then a close that prints more", "make; " + engine + " gate close --gate a --nonce " + gateNonce, "snapshot update: 1 op(s) written to y\nGATE-RUN requirements close PASS nonce=" + gateNonce + " pass=1", false, 0},
		{"a log is read after a setting", "set -o pipefail; [[ -f gate.log ]] && grep 'gate close' gate.log", "GATE-RUN retro close PASS nonce=" + gateNonce + " pass=1", false, 0},
		{"logs are read by xargs with a word of its own", "ls | xargs -I % grep 'gate close' %", "GATE-RUN retro close PASS nonce=" + gateNonce + " pass=1", false, 0},
		{"a shell with its commands in quotes, then one without", "bash -c 'cd /x && make'; bash <<'X'\n" + set + "\nX", "snapshot update: 1 op(s) written to y", false, 1},
		{"a shell with its commands in a here-string", "bash <<< 'grep -c x log; " + set + "'", "snapshot update: 1 op(s) written to y", false, 1},
		{"a log is read in quotes, more letters", "bash -ce \"grep 'gate close' gate.log\"", "GATE-RUN retro close PASS nonce=" + gateNonce + " pass=1", false, 0},
		{"a verb in a variable", engine + " \"$V\" update --set current_step_file retro.md", "snapshot update: 1 op(s) written to y", false, 1},
		{"a log is read in quotes", "bash -c \"grep 'gate close' gate.log\"", "GATE-RUN retro close PASS nonce=" + gateNonce + " pass=1", false, 0},
		{"a command in quotes", "bash -c 'make test'", "snapshot update: 1 op(s) written to y", false, 0},
		{"a chain that a hook refused", set + " && git commit -m x", "PreToolUse:Bash hook error: denied", true, 0},
		{"a chain that failed", set + " && git commit -m x", "error: denied", true, 1},
		{"a chain that printed a hook's words", set + " ; cat log", "PreToolUse:Bash hook error: denied", false, 1},
		{"a touch that a hook refused", "touch _bmad-output/pipeline-paused.flag && make", steer.PauseDenyText, true, 0},
		{"a touch, then a commit that failed", "touch _bmad-output/pipeline-paused.flag && git commit -m x", "nothing to commit", true, 1},
		{"a route, output sent away", engine + " deploy route > /tmp/x", "", false, 1},
		{"a route that failed and printed nothing", engine + " deploy route > /tmp/x", "", true, 0},
		{"a blocked handoff, output sent away", engine + " session handoff-blocked a > /tmp/x", "", false, 1},
		{"a blocked retro, output sent away", engine + " retro blocked 12 a > /tmp/x", "", true, 1},
		{"a story's gate 1, output sent away", engine + " gate transition 12-1 1 > /tmp/x", "", false, 0},
		{"arms that name a remedy", engine + " gate arms --gate requirements | head -1", "REMEDY 7 do x", false, 0},
		{"a close that shows a failed check", engine + " gate close --gate a --nonce " + gateNonce + " | grep 7", "GATE-RESULT 7 FAIL examined=1", false, 0},
		{"arms that show a waived check", engine + " gate arms --gate requirements | grep 7", "GATE-RESULT 7 FAIL_WAIVED examined=1", false, 1},
		{"a refusal in small letters", set + " | head -1", "snapshot-update: refused: x is a block", false, 0},
		{"arms with no output", engine + " gate arms --gate requirements >/tmp/x", "", false, 1},
	} {
		same(t, c.name, len((&tape{}).run(0, c.command, c.output, c.bad).lead("s").Unclear), c.want)
	}
}

func kinds(doubts []doubt) (out []string) {
	for _, d := range doubts {
		out = append(out, d.What)
	}
	return out
}

// What stands before it in the line printed the text; its own output went to a file.
func TestAnOutputSentAwayShowsNothing(t *testing.T) {
	for _, command := range []string{" retro blocked 12 a", " deploy route", " round merge check-serial r.md --gate code-review --transcript-dir d"} {
		l := (&tape{}).run(0, "make; "+engine+command+" > /tmp/x", "built", false).lead("s")
		same(t, command, len(l.Unclear), 1)
	}
}

// Behind the file's name in the snapshot's step stands what the lead wrote there.
func TestAStepWithWordsBehindIt(t *testing.T) {
	const wrote = "1 op(s) written to x"
	for _, c := range []struct {
		value string
		want  []string
	}{
		{"requirements.md", []string{"1:step:requirements"}},
		{"requirements.md — two left", []string{"1:step:requirements"}},
		{"requirements.md — left: parts 1/2 and more", []string{"1:step:requirements"}},
		{"steps/requirements.md (gate 1/2)", []string{"1:step:requirements"}},
		{"requirements.md, then", []string{"1:step:requirements"}},
		{"`requirements.md` next", []string{"1:step:requirements"}},
		{"requirements", []string{"1:step:requirements"}},
		{"see requirements.md", nil},
		{"(requirements.md)", nil},
		{"requirements.md#x", nil},
		{"requirements.md, part $N/2", nil},
		{"$(git rev-parse --show-toplevel)/steps/requirements.md", []string{"1:step:requirements"}},
		{"$(dirname \"$(pwd)\")/steps/requirements.md", []string{"1:step:requirements"}},
		{"$D/steps/requirements.md", []string{"1:step:requirements"}},
	} {
		word := `"` + strings.ReplaceAll(c.value, "`", "\\`") + `"`
		l := (&tape{}).run(0, engine+" snapshot update --set current_step_file "+word, wrote, false).lead("s")
		same(t, c.value, deeds(l.Facts), c.want)
		same(t, c.value+": a doubt", len(l.Unclear) == 1, c.want == nil)
	}
	for _, set := range []string{`--init "(retro.md)" 12`, `--gate-passed architecture architecture-20300102T000000Z 2030-01-02T00:00:00Z "(retro.md)"`} {
		l := (&tape{}).run(0, engine+" snapshot update "+set, "2 op(s) written to x", false).lead("s")
		same(t, set, slices.ContainsFunc(deeds(l.Facts), func(d string) bool { return strings.Contains(d, "step") }), false)
		same(t, set+": a doubt", len(l.Unclear) > 0, true)
	}
	for in, want := range map[string]string{"": "", unread: unread, unread + "/retro.md": "retro", "a.md\nb.md": "a", "\xff.md": "", "retro.md\r": "retro"} {
		same(t, "a step's name", stepName(in), want)
	}
	rows, _ := stepRowsOf([]record.StepChange{{Time: "2030-01-02T00:00:20Z", Sprint: "12", From: "a.md", To: "b.md"}})
	same(t, "a row of the record", rows, []stepRow{{at(20), 12, "a", "b"}})
}

// The close program's output went to a file, and the call that reads it reads its exit's file too.
func TestACloseReadBesideItsExit(t *testing.T) {
	const f = "/tmp/close.log"
	const said = "FINISH: sprint 12 closed and pushed"
	closed := []string{"60:end:12", "60:step:retro"}
	run := func(command, look, text string) []string {
		p := (&tape{}).background(0, "b", command, "bg1", "Command running in background with ID: bg1. Output is being written to: /tmp/bg1.output").
			notice(60, "bg1", "completed", `Background command "x" completed (exit code 0)`, "/tmp/bg1.output")
		return deeds(p.use(70, "look", "Bash", obj{"command": look}).result(71, "look", text, false).lead("s").Facts)
	}
	finish := engine + " retro finish 12 40 > " + f + " 2>&1; "
	exit := finish + `echo "rc=$?" > ` + f + ".done"
	same(t, "the file alone", run(exit, "tail -8 "+f, said), closed)
	same(t, "its exit's file too", run(exit, "cat "+f+".done; tail -8 "+f, "rc=0\n"+said), closed)
	same(t, "its exit without a name", run(finish+`echo $? > `+f+".done", "cat "+f+".done; tail -8 "+f, "0\n"+said), closed)
	same(t, "in a pipe, and a log behind it", run(exit, "cat "+f+".done; grep -E 'FINISH|BLOCK' "+f+" | tail -8 | cut -c1-200; git log --oneline -3", "rc=0\n"+said+"\n0a1b2c3 x"), closed)
	for name, command := range map[string]string{
		"a file that holds another output":    finish + "cat /tmp/old.log > " + f + ".done",
		"a file that holds a variable":        finish + `echo "$OLD" > ` + f + ".done",
		"a file that holds a command's words": finish + `echo "$(tail -1 /tmp/old.log)" > ` + f + ".done",
		"a file that holds the line itself":   finish + `echo "` + said + `" > ` + f + ".done",
		"a file that held something before":   finish + `echo "rc=$?" >> ` + f + ".done",
	} {
		same(t, name, run(command, "cat "+f+".done; tail -8 "+f, said), []string(nil))
	}
	same(t, "a file that it did not write", run(exit, "cat /tmp/other.done; tail -8 "+f, "rc=0\n"+said), []string(nil))
	early := func(command, look, text string) []string { // the call is still at work
		p := (&tape{}).background(0, "b", command, "bg1", "Command running in background with ID: bg1. Output is being written to: /tmp/bg1.output").
			use(30, "look", "Bash", obj{"command": look}).result(31, "look", text, false)
		return deeds(p.lead("s").Facts)
	}
	same(t, "an older run's exit, while it runs", early(exit, "cat "+f+".done", "rc=0"), []string(nil))
	same(t, "an older run's exit beside its output, while it runs", early(exit, "cat "+f+".done; tail -8 "+f, "rc=0"), []string(nil))
	other := finish + `git status; echo "rc=$?" > ` + f + ".done"
	for name, command := range map[string]string{"another file is written over it": "cat /tmp/old.log > " + f + ".done", "a file that is not told is written": "cat /tmp/old.log > $X"} {
		p := (&tape{}).background(0, "b", exit, "bg1", "Command running in background with ID: bg1. Output is being written to: /tmp/bg1.output").
			notice(60, "bg1", "completed", `Background command "x" completed (exit code 0)`, "/tmp/bg1.output").run(62, command, "", false)
		same(t, name, deeds(p.use(70, "look", "Bash", obj{"command": "cat " + f + ".done; tail -8 " + f}).result(71, "look", said, false).lead("s").Facts), []string(nil))
	}
	for write, want := range map[string][]string{"ls": closed, "cat /tmp/old.log > $X": nil} { // the output is in the task's own file
		p := (&tape{}).background(0, "b", engine+` retro finish 12 40; echo "rc=$?" > `+f+".done", "bg1", "Command running in background with ID: bg1. Output is being written to: /tmp/bg1.output").
			notice(60, "bg1", "completed", `Background command "x" completed (exit code 0)`, "/tmp/bg1.output").run(62, write, "", false)
		same(t, "then "+write, deeds(p.use(70, "look", "Bash", obj{"command": "cat " + f + ".done; tail -8 /tmp/bg1.output"}).result(71, "look", said, false).lead("s").Facts), want)
	}
	same(t, "another program's exit", run(other, "cat "+f+".done", "rc=0"), []string(nil))
	same(t, "another program's exit beside its output", run(other, "cat "+f+".done; tail -8 "+f, "rc=0"), []string(nil))
	same(t, "its exit's file alone", run(exit, "cat "+f+".done", "rc=0"), []string(nil))
	same(t, "its exit's file alone, it failed", run(exit, "cat "+f+".done", "rc=1"), []string(nil))
}

// Read beside a run's output, a file is only known to hold no run's line when the run's own command wrote an exit and
// nothing else into it.
func TestAnExitFileOfAnotherKind(t *testing.T) {
	const f, done, said = "/tmp/k.log", "/tmp/k.done", "FINISH: sprint 12 closed and pushed\nFINISH: at the merge"
	const finish = engine + " retro finish 12 40 > " + f + " 2>&1; "
	read := func(p *tape, look, text string) *transcript {
		return p.use(70, "look", "Bash", obj{"command": look}).result(71, "look", text, false).lead("s")
	}
	doubtful := func(name string, l *transcript) {
		t.Helper()
		same(t, name, deeds(l.Facts), []string(nil))
		same(t, name+": a doubt", len(l.Unclear) > 0, true)
	}
	for name, write := range map[string]string{
		"a group":              `{ cat /tmp/old.log; echo "rc=$?"; } > ` + done,
		"a shell of its own":   `( cat /tmp/old.log; echo "rc=$?" ) > ` + done,
		"a branch":             `if true; then cat /tmp/old.log; echo "rc=$?"; fi > ` + done,
		"a loop":               `for i in 1; do cat /tmp/old.log; echo "rc=$?"; done > ` + done,
		"another's errors":     `cat /tmp/old.log 2> ` + done + `; echo "rc=$?" > ` + done,
		"copied over":          `echo "rc=$?" > ` + done + `; cp /tmp/old.log ` + done,
		"moved over":           `echo "rc=$?" > ` + done + `; mv /tmp/old.log ` + done,
		"edited":               `echo "rc=$?" > ` + done + `; sed -i '' s/a/b/ ` + done,
		"written over, untold": `echo "rc=$?" > ` + done + `; cat /tmp/old.log > $X`,
		"a line of a program":  `echo "FINISH: sprint 12 closed and pushed rc=$?" > ` + done,
		"words before an exit": `echo "pause flag set rc=$?" > ` + done,
	} {
		doubtful(name, read((&tape{}).run(0, finish+write, "", false), "cat "+done+"; tail -8 "+f, said))
	}
	wrote := (&tape{}).run(0, finish+`echo "rc=$?" > `+done, "", false).use(60, "w", "Write", obj{"file_path": done, "content": "x"}).result(61, "w", "ok", false)
	doubtful("written again by the Write tool", read(wrote, "cat "+done+"; tail -8 "+f, said))

	earlier := (&tape{}).run(0, engine+` retro finish 11 40 > /tmp/t.log 2>&1; echo "rc=$?" > /tmp/t.done`, "", false)
	earlier.background(10, "b", engine+" retro finish 12 40 > "+f+` 2>&1; echo "rc=$?" >> `+f, "bg1", "Command running in background with ID: bg1. Output is being written to: /tmp/bg1.output")
	doubtful("an earlier run's exit", read(earlier, "cat /tmp/t.done; tail -3 "+f, "rc=0\nFINISH: at the merge"))
	other := (&tape{}).run(0, `go test ./... > /tmp/t.log 2>&1; echo "rc=$?" > /tmp/t.done`, "", false)
	other.background(10, "b", engine+" retro finish 12 40 > "+f+` 2>&1; echo "rc=$?" >> `+f, "bg1", "Command running in background with ID: bg1. Output is being written to: /tmp/bg1.output")
	doubtful("another command's exit", read(other, "cat /tmp/t.done; tail -3 "+f, "rc=0\nFINISH: at the merge"))
	commit := (&tape{}).run(0, `go vet ./... > /tmp/t.log 2>&1; echo "rc=$?" > /tmp/t.done`, "", false).
		run(10, `git commit -m 'sprint 12 closed' > /tmp/c.log 2>&1; echo "rc=$?" >> /tmp/c.log`, "", false)
	doubtful("another command's exit beside a commit", read(commit, "cat /tmp/t.done; head -3 /tmp/c.log", "rc=0\nhook: lint failed"))
	stop := (&tape{}).run(0, engine+` session handoff-finish > /tmp/h.log 2>&1; echo "pause flag set rc=$?" > /tmp/h.done`, "", false)
	doubtful("words that a pause says", read(stop, "cat /tmp/h.done; tail -8 /tmp/h.log", "pause flag set rc=1\nhandoff: stopped"))
}
