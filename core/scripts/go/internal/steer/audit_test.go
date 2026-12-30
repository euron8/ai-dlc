package steer

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/basetest"
)

var defaultLimits = Limits{Budget: BudgetDefault, Grace: GraceDefault, MaxBeats: MaxBeatsDefault}

// audited runs the four checks over written lines.
func audited(t *testing.T, lines ...any) tally {
	t.Helper()
	var out tally
	auditMember("s.jsonl", records(t, jsonl(t, lines...)), realOrigin(t), defaultLimits, &out)
	return out
}

// call is a foreground call at second 0 and its result at second end.
func call(end int, use obj) []any {
	return []any{assistant(0, "m1", use), userBlocks(end, toolResult(use["id"].(string), "done"))}
}

const holdText = "the incoming call's own transcript line did not land within the 150s safety net"

func hold(id string, ms int) obj {
	return attachment(1, obj{"type": "hook_success", "hookEvent": "PreToolUse", "toolUseID": id, "stderr": holdText, "durationMs": ms})
}

func TestAuditStarvation(t *testing.T) {
	limit := BudgetDefault + GraceDefault
	slow := limit + 250
	cases := []struct {
		name  string
		lines []any
		want  int
	}{
		{"one second past the limit", call(limit+1, bash("b1", "make all")), 1},
		{"at the limit", call(limit, bash("b1", "make all")), 0},
		{"one second under", call(limit-1, bash("b1", "make all")), 0},
		{"a question to the operator", call(slow, toolUse("b1", "AskUserQuestion", nil)), 0},
		{"the advisor", call(slow, toolUse("b1", "advisor", nil)), 0},
		{"the idle wait", call(slow, toolUse("b1", "Yield", nil)), 0},
		{"a tool by a near name", call(slow, toolUse("b1", "Yields", nil)), 1},
		{"a backgrounded call", call(slow, toolUse("b1", "Bash", obj{"command": "make all", "run_in_background": true})), 0},
		{"background set to false", call(slow, toolUse("b1", "Bash", obj{"command": "make all", "run_in_background": false})), 1},
		{"the bare push", call(slow, bash("b1", "git push origin main")), 0},
		{"the bare push behind a cd", call(slow, bash("b1", "cd /w/tree && git push origin main")), 0},
		{"a chained push", call(slow, bash("b1", "git push origin main && make all")), 1},
		{"a piped push", call(slow, bash("b1", "git push origin main | tail -1")), 1},
		{"a push that is another tool's", call(slow, toolUse("b1", "Run", obj{"command": "git push origin main"})), 1},
		{"no result", []any{assistant(0, "m1", bash("b1", "make all"))}, 0},
		// A server-side tool is written as its own block kinds, both in the lead's records.
		{"a server-side tool", []any{assistant(0, "m1", toolUse("s1", "tool_search_tool_regex", nil).with("type", "server_tool_use")),
			assistant(slow, "m1", toolResult("s1", "x").with("type", "tool_search_tool_result"))}, 1},
		{"a block that is no use of a tool", []any{assistant(0, "m1", toolUse("s1", "tool_search_tool_regex", nil).with("type", "server_tool_used")),
			assistant(slow, "m1", toolResult("s1", "x").with("type", "tool_search_tool_result"))}, 0},
		{"a call whose start time cannot be read", []any{assistant(0, "m1", bash("b1", "make all")).with("timestamp", "then"),
			userBlocks(slow, toolResult("b1", "done"))}, 0},
		{"beside two questions, the later answer counts", []any{
			assistant(0, "m1", toolUse("q1", "AskUserQuestion", nil)), assistant(0, "m1", toolUse("q2", "AskUserQuestion", nil)), assistant(0, "m1", bash("b1", "make all")),
			userBlocks(100, toolResult("q1", "ok")), userBlocks(400, toolResult("q2", "ok")), userBlocks(101+limit, toolResult("b1", "done"))}, 0},
		{"beside two questions, past the later answer", []any{
			assistant(0, "m1", toolUse("q1", "AskUserQuestion", nil)), assistant(0, "m1", toolUse("q2", "AskUserQuestion", nil)), assistant(0, "m1", bash("b1", "make all")),
			userBlocks(100, toolResult("q1", "ok")), userBlocks(400, toolResult("q2", "ok")), userBlocks(401+limit, toolResult("b1", "done"))}, 1},
		{"beside a question, done before the answer", []any{
			assistant(0, "m1", toolUse("q1", "AskUserQuestion", nil)), assistant(0, "m1", bash("b1", "make all")),
			userBlocks(400, toolResult("q1", "ok")), userBlocks(400+limit, toolResult("b1", "done"))}, 0},
		{"beside a question, still blocking after the answer", []any{
			assistant(0, "m1", toolUse("q1", "AskUserQuestion", nil)), assistant(0, "m1", bash("b1", "make all")),
			userBlocks(400, toolResult("q1", "ok")), userBlocks(400+limit+1, toolResult("b1", "done"))}, 1},
		{"a question in another message", []any{
			assistant(0, "m0", toolUse("q1", "AskUserQuestion", nil)), assistant(0, "m1", bash("b1", "make all")),
			userBlocks(400, toolResult("q1", "ok")), userBlocks(400+limit, toolResult("b1", "done"))}, 1},
		{"a hold as long as the wait", []any{
			assistant(0, "m1", bash("b1", "make all")), hold("b1", 200000), userBlocks(200+limit, toolResult("b1", "done"))}, 0},
		{"a hold shorter than the call", []any{
			assistant(0, "m1", bash("b1", "make all")), hold("b1", 200000), userBlocks(200+limit+1, toolResult("b1", "done"))}, 1},
		{"a hold of another event", []any{
			assistant(0, "m1", bash("b1", "make all")),
			attachment(1, obj{"type": "hook_success", "hookEvent": "PostToolUse", "toolUseID": "b1", "stderr": holdText, "durationMs": 200000}),
			userBlocks(200+limit, toolResult("b1", "done"))}, 1},
		{"a hook that held nothing", []any{
			assistant(0, "m1", bash("b1", "make all")),
			attachment(1, obj{"type": "hook_success", "hookEvent": "PreToolUse", "toolUseID": "b1", "stderr": "did not land in time", "durationMs": 200000}),
			userBlocks(200+limit, toolResult("b1", "done"))}, 1},
		// Two holds in one message: the longest is discounted, never the first and never the sum.
		{"two holds, the longest covers", []any{
			assistant(0, "m1", bash("b1", "make all")), assistant(0, "m1", bash("b2", "true")),
			hold("b1", 100000), hold("b2", 200000), userBlocks(200+limit, toolResult("b1", "done"))}, 0},
		{"two holds, their sum would cover", []any{
			assistant(0, "m1", bash("b1", "make all")), assistant(0, "m1", bash("b2", "true")),
			hold("b1", 100000), hold("b2", 200000), userBlocks(300+limit-80, toolResult("b1", "done"))}, 1},
	}
	for _, c := range cases {
		got := audited(t, c.lines...)
		if len(got.starved) != c.want || got.count() != c.want {
			t.Errorf("%s: %d starved of %d found, want %d: %+v", c.name, len(got.starved), got.count(), c.want, got.all())
		}
	}
	got := audited(t, call(limit+1, bash("b1", "make all"))...)
	if v := got.starved[0]; v.Rule != RuleStarvation || v.Line != 1 || v.File != "s.jsonl" || !strings.Contains(v.Text, "Bash blocked 151.0s") {
		t.Errorf("the violation: %+v", v)
	}
	// The harness can write a block twice; the copy with a time is the one charged.
	twice := audited(t, assistant(0, "m1", bash("b1", "make all")).with("timestamp", nil), assistant(0, "m1", bash("b1", "make all")),
		userBlocks(limit+1, toolResult("b1", "done")))
	if len(twice.starved) != 1 || twice.starved[0].Line != 2 {
		t.Errorf("a block written twice: %+v", twice.starved)
	}
	held := audited(t, assistant(0, "m1", bash("b1", "make all")), hold("b1", 200000), userBlocks(200+limit, toolResult("b1", "done")))
	if held.heldCalls != 1 || held.heldMs != 200000 {
		t.Errorf("the discount reported: %d call(s), %d ms", held.heldCalls, held.heldMs)
	}
}

func TestBarePush(t *testing.T) {
	for cmd, want := range map[string]bool{
		"git push":                               true,
		"git push origin main":                   true,
		"  git push -u origin HEAD":              true,
		"cd /w && git push origin main":          true,
		"GIT_SSH=x git push origin main":         true,
		"git push origin main 2>&1":              true,
		"git push origin main; echo done":        false,
		"git push origin main && echo done":      false,
		"git push origin main | tail":            false,
		"git push origin main &":                 false,
		"git push origin main\necho done":        false,
		"cd /w && cd /x && git push origin main": false,
		"git pushx origin":                       false,
		"echo git push":                          false,
	} {
		if BarePush(cmd) != want {
			t.Errorf("BarePush(%q) = %v", cmd, !want)
		}
	}
}

func TestAuditSteamroll(t *testing.T) {
	o := declared(t)
	agent := func(id string) obj { return toolUse(id, "Agent", obj{"prompt": "build story 3"}) }
	stop := userText(10, "stop, do not start that")
	flag := statePath(pauseFlagName)
	oldClear := "bash " + oldScriptsDir + oldClearScript + " " + oldClearWord
	newClear := "bash " + oldScriptsDir + entryTail + " " + VerbSessionClearPause
	cases := []struct {
		name  string
		lines []any
		want  int
	}{
		{"a dispatch after operator text", []any{stop, assistant(20, "m1", agent("a1"))}, 1},
		{"a skill after operator text", []any{stop, assistant(20, "m1", toolUse("a1", "Skill", obj{"skill": "x"}))}, 1},
		{"a pipeline write after operator text", []any{stop,
			assistant(20, "m1", toolUse("a1", "Write", obj{"file_path": "/w/" + statePath("planning-artifacts", "story-3.md")}))}, 1},
		{"a task after operator text", []any{stop, assistant(20, "m1", toolUse("a1", "Task", nil))}, 1},
		{"a task created after operator text", []any{stop, assistant(20, "m1", toolUse("a1", "TaskCreate", nil))}, 1},
		{"a task listed after operator text", []any{stop, assistant(20, "m1", toolUse("a1", "TaskList", nil))}, 0},
		{"a pipeline notebook edit after operator text", []any{stop,
			assistant(20, "m1", toolUse("a1", "NotebookEdit", obj{"file_path": "/w/" + statePath("planning-artifacts", "story-3.md")}))}, 1},
		{"an updater marker only in a copied message", []any{`{"type":"api-request-blob","body":` + typedCommand(1, SkillUpdater, "") + "}", stop, assistant(20, "m1", agent("a1"))}, 1},
		{"a read after operator text", []any{stop, assistant(20, "m1", toolUse("a1", "Read", obj{"file_path": "/w/x"}))}, 0},
		{"a write outside the state directory", []any{stop, assistant(20, "m1", toolUse("a1", "Write", obj{"file_path": "/w/notes/x.txt"}))}, 0},
		{"a write the pause allows", []any{stop,
			assistant(20, "m1", toolUse("a1", "Write", obj{"file_path": "/w/" + statePath(snapshotName)}))}, 0},
		{"a write beside the one the pause allows", []any{stop,
			assistant(20, "m1", toolUse("a1", "Write", obj{"file_path": "/w/" + statePath(snapshotName+".bak")}))}, 1},
		{"the flag removed first", []any{stop, assistant(15, "m0", bash("c1", "rm -f "+flag)), assistant(20, "m1", agent("a1"))}, 0},
		{"the flag removed in the same message", []any{stop, assistant(20, "m1", bash("c1", "rm -f "+flag), agent("a1"))}, 0},
		{"the flag removed in a call a hook refused", []any{stop, assistant(15, "m0", bash("c1", "rm -f "+flag)),
			userBlocks(16, toolError("c1", "PreToolUse:Bash hook error: no")), assistant(20, "m1", agent("a1"))}, 1},
		{"the flag removed in a call that failed after it ran", []any{stop, assistant(15, "m0", bash("c1", "rm -f "+flag)),
			userBlocks(16, toolError("c1", "rm: gone")), assistant(20, "m1", agent("a1"))}, 0},
		{"the old clear command", []any{stop, assistant(15, "m0", bash("c1", oldClear)),
			userBlocks(16, toolResult("c1", "cleared")), assistant(20, "m1", agent("a1"))}, 0},
		{"the new clear command", []any{stop, assistant(15, "m0", bash("c1", newClear)),
			userBlocks(16, toolResult("c1", "cleared")), assistant(20, "m1", agent("a1"))}, 0},
		{"the old clear command, failed", []any{stop, assistant(15, "m0", bash("c1", oldClear)),
			userBlocks(16, toolError("c1", "still paused")), assistant(20, "m1", agent("a1"))}, 1},
		{"the new clear command, failed", []any{stop, assistant(15, "m0", bash("c1", newClear)),
			userBlocks(16, toolError("c1", "still paused")), assistant(20, "m1", agent("a1"))}, 1},
		{"the clear command with no result", []any{stop, assistant(15, "m0", bash("c1", newClear)), assistant(20, "m1", agent("a1"))}, 1},
		{"the clear command with something chained before it", []any{stop, assistant(15, "m0", bash("c1", "true; "+newClear)),
			userBlocks(16, toolResult("c1", "cleared")), assistant(20, "m1", agent("a1"))}, 1},
		{"a dispatch the pause check refused", []any{stop, assistant(20, "m1", agent("a1")),
			userBlocks(21, toolError("a1", PauseDenyText+": answer first"))}, 0},
		{"a dispatch that failed for another reason", []any{stop, assistant(20, "m1", agent("a1")),
			userBlocks(21, toolError("a1", "no such agent"))}, 1},
		{"an updater session's dispatch", []any{typedCommand(1, SkillUpdater, ""), stop, assistant(20, "m1", agent("a1"))}, 0},
		{"a pipeline session's dispatch", []any{typedCommand(1, SkillPipeline, ""), stop, assistant(20, "m1", agent("a1"))}, 1},
		{"an updater marker on a damaged line", []any{strings.TrimSuffix(typedCommand(1, SkillUpdater, ""), `"}}`), stop, assistant(20, "m1", agent("a1"))}, 0},
		{"the updater skill's own call", []any{stop, assistant(20, "m1", toolUse("a1", "Skill", obj{"skill": SkillUpdater}))}, 0},
		{"the pipeline skill's call in an updater session", []any{typedCommand(1, SkillUpdater, ""), stop,
			assistant(20, "m1", toolUse("a1", "Skill", obj{"skill": SkillPipeline}))}, 1},
		{"the built-in Explore", []any{stop, assistant(20, "m1", toolUse("a1", "Agent", obj{"subagent_type": "Explore", "prompt": "find the readers"}))}, 0},
		{"an Explore with a name", []any{stop, assistant(20, "m1", toolUse("a1", "Agent", obj{"subagent_type": "Explore", "prompt": "find", "name": "x"}))}, 1},
		{"an Explore that carries a role line", []any{stop, assistant(20, "m1", toolUse("a1", "Agent", obj{"subagent_type": "Explore", "prompt": "do\nrole: dev\n"}))}, 1},
		{"a harness prompt", []any{userText(10, o.Prefixes[0]+" stop"), assistant(20, "m1", agent("a1"))}, 0},
		{"a teammate's message", []any{userText(10, "note "+realOrigin(t).TeammateTag+` teammate_id="x">stop`), assistant(20, "m1", agent("a1"))}, 0},
		{"the compaction prompt", []any{userText(10, CompactResumeOpening+" that ran out"), assistant(20, "m1", agent("a1"))}, 0},
		{"a record the harness marked its own", []any{userText(10, "stop").with("isMeta", true), assistant(20, "m1", agent("a1"))}, 0},
		{"a queued message", []any{attachment(10, obj{"type": "queued_command", "prompt": "stop", "origin": obj{"kind": "human"}}), assistant(20, "m1", agent("a1"))}, 0},
		{"an answer to a question", []any{assistant(5, "m0", toolUse("q1", "AskUserQuestion", nil)),
			userBlocks(10, toolResult("q1", `"Go on?"="stop"`)), assistant(20, "m1", agent("a1"))}, 0},
		{"a slash command", []any{typedCommand(10, "status", "stop now"), assistant(20, "m1", agent("a1"))}, 0},
		{"a reminder block alone", []any{userText(10, "<system-reminder>stop</system-reminder>"), assistant(20, "m1", agent("a1"))}, 0},
		{"a subagent's dispatch", []any{stop, assistant(20, "m1", agent("a1")).with("isSidechain", true)}, 0},
		{"a subagent's text", []any{stop.with("isSidechain", true), assistant(20, "m1", agent("a1"))}, 0},
		{"a damaged line between", []any{stop, `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","inp`, assistant(20, "m1", agent("a1"))}, 1},
		// The walk from one operator message ends at the next: only the last one stands before the dispatch.
		{"the operator's next message first", []any{stop, userText(15, "never mind"), userText(16, "go on"), assistant(20, "m1", agent("a1"))}, 1},
		{"a tool result is not the next message", []any{stop, assistant(12, "m0", toolUse("r1", "Read", nil)), userBlocks(13, toolResult("r1", "x")), assistant(20, "m1", agent("a1"))}, 1},
	}
	for _, c := range cases {
		got := audited(t, c.lines...)
		if len(got.steamrolled) != c.want {
			t.Errorf("%s: %d steamroll(s), want %d: %+v", c.name, len(got.steamrolled), c.want, got.steamrolled)
		}
	}
	got := audited(t, stop, assistant(20, "m1", agent("a1")))
	if v := got.steamrolled[0]; v.Rule != RuleSteamroll || v.Line != 2 || !strings.Contains(v.Text, `Agent moved the pipeline on after the operator wrote "stop, do not start that"`) {
		t.Errorf("the violation: %+v", v)
	}
	// A subagent's long call is not the lead's either.
	if got := audited(t, assistant(0, "m1", bash("b1", "make")).with("isSidechain", true), userBlocks(900, toolResult("b1", "x")).with("isSidechain", true)); got.count() != 0 {
		t.Errorf("a subagent's call was charged: %+v", got.all())
	}
}

func TestAuditWaitBeats(t *testing.T) {
	beat := func(i int) obj {
		return assistant(i*40, "m"+strconv.Itoa(i), bash("w"+strconv.Itoa(i), "sleep 30; [ -s "+statePath("planning-artifacts", "story.md")+" ] && echo there"))
	}
	run := func(n int, between ...any) []any {
		var out []any
		for i := 0; i < n; i++ {
			out = append(out, beat(i))
			if i == n/2-1 {
				out = append(out, between...)
			}
		}
		return out
	}
	other := func(cmd string) []any {
		var out []any
		for i := 0; i < MaxBeatsDefault+3; i++ {
			out = append(out, assistant(i*40, "m", bash("w"+strconv.Itoa(i), cmd)))
		}
		return out
	}
	cases := []struct {
		name  string
		lines []any
		want  int
	}{
		{"one beat past the ceiling", run(MaxBeatsDefault + 1), 1},
		{"at the ceiling", run(MaxBeatsDefault), 0},
		{"three past the ceiling is one run", run(MaxBeatsDefault + 3), 1},
		{"a re-dispatch in the middle", run(MaxBeatsDefault+2, assistant(1, "d", toolUse("a1", "Agent", obj{"prompt": "again"}))), 0},
		{"a read in the middle", run(MaxBeatsDefault+2, assistant(1, "d", toolUse("a1", "Read", nil))), 1},
		{"a sleep with no file test", other("sleep 30; ls " + statePath("x")), 0},
		{"a poll of a file that is no deliverable", other("sleep 30; [ -s /tmp/build.log ] && echo there"), 0},
		{"a file test with no sleep", other("[ -s " + statePath("x.md") + " ] && echo there"), 0},
		{"a backgrounded beat", func() []any {
			var out []any
			for i := 0; i < MaxBeatsDefault+3; i++ {
				out = append(out, assistant(i, "m", toolUse("w", "Bash", obj{"run_in_background": true, "command": "sleep 30; test -f " + statePath("x.md") + " && echo"})))
			}
			return out
		}(), 0},
	}
	for _, c := range cases {
		got := audited(t, c.lines...)
		if len(got.unbounded) != c.want {
			t.Errorf("%s: %d, want %d: %+v", c.name, len(got.unbounded), c.want, got.unbounded)
		}
	}
	got := audited(t, run(MaxBeatsDefault+3)...)
	if v := got.unbounded[0]; v.Rule != RuleUnboundedWait || v.Line != 1 || !strings.HasPrefix(v.Text, "9 wait beats in a row") {
		t.Errorf("the violation: %+v", v)
	}
}

func TestAuditWrongJoin(t *testing.T) {
	join := func(name, result string) []any {
		return []any{assistant(0, "m1", toolUse("j1", name, obj{"task_id": "dev-3"})), userBlocks(1, toolError("j1", result))}
	}
	for name, c := range map[string]struct {
		lines []any
		want  int
	}{
		"a teammate's name as a task id":   {join("TaskOutput", "No task found with ID: dev-3"), 1},
		"a join that found its task":       {join("TaskOutput", "task dev-3 finished"), 0},
		"the same words from another tool": {join("TaskStop", "No task found with ID: dev-3"), 0},
	} {
		if got := audited(t, c.lines...); len(got.wrongJoin) != c.want {
			t.Errorf("%s: %d, want %d", name, len(got.wrongJoin), c.want)
		}
	}
	got := audited(t, join("TaskOutput", "No task found with ID: dev-3")...)
	if v := got.wrongJoin[0]; v.Rule != RuleWrongJoin || v.Line != 2 || !strings.Contains(v.Text, "handed dev-3,") {
		t.Errorf("the violation: %+v", v)
	}
}

func TestLimitsOf(t *testing.T) {
	if l, err := LimitsOf("", "", ""); err != nil || l != defaultLimits {
		t.Fatalf("defaults: %+v %v", l, err)
	}
	if l, err := LimitsOf("200", "0", "9"); err != nil || l != (Limits{200, 0, 9}) {
		t.Fatalf("set: %+v %v", l, err)
	}
	for i, name := range []string{BudgetEnv, GraceEnv, MaxBeatsEnv} {
		for _, bad := range []string{"12x", "-1", " 5", "1.5", "99999999999999999999999"} {
			v := []string{"", "", ""}
			v[i] = bad
			if _, err := LimitsOf(v[0], v[1], v[2]); err == nil || !strings.Contains(err.Error(), name) {
				t.Errorf("%s=%q: %v", name, bad, err)
			}
		}
	}
}

// steamrolled is a transcript with one steamroll and nothing else.
func steamrolled(t *testing.T) []byte {
	return jsonl(t, userText(10, "stop, do not start that"), assistant(20, "m1", toolUse("a1", "Agent", obj{"prompt": "build"})))
}

func TestAuditVerb(t *testing.T) {
	for _, opt := range [][]basetest.Option{nil, {basetest.Installed()}} {
		w, c := world(t, opt...)
		dir := t.TempDir()
		file := filepath.Join(dir, "one.jsonl")
		put(t, file, steamrolled(t))
		put(t, filepath.Join(dir, "two.jsonl"), jsonl(t, userText(1, "hello")))
		put(t, filepath.Join(dir, "notes.txt"), steamrolled(t))

		// The count form prints the integer alone.
		res := AuditVerb(w, []string{"--transcript", file, "--count"})
		if res.Exit != 0 || c.Stdout() != "1\n" || c.Stderr() != "" || res.Values["count"] != "1" || res.Values["steamroll"] != "1" || len(res.Findings) != 0 {
			t.Fatalf("--count: exit %d stdout %q stderr %q values %v", res.Exit, c.Stdout(), c.Stderr(), res.Values)
		}
		w, c = world(t, opt...)
		res = AuditVerb(w, []string{"--dir", dir})
		out := c.Stdout()
		if res.Exit != 1 || len(res.Findings) != 1 || res.Findings[0].Rule != RuleSteamroll || res.Findings[0].Path != "one.jsonl" || res.Findings[0].Line != 2 {
			t.Fatalf("a violation: exit %d %+v", res.Exit, res.Findings)
		}
		for _, want := range []string{"transcripts scanned : 2\n", "corpus              : " + dir + "\n", "transcripts read    : " + file + "\n", filepath.Join(dir, "two.jsonl") + "\n", "exempt from check A : "} {
			if !strings.Contains(out, want) {
				t.Errorf("the report lacks %q:\n%s", want, out)
			}
		}
		if strings.Contains(out, "notes.txt") || res.Values["scanned"] != "2" || res.Values["corpus"] != dir || res.Values["excluded"] != "0" {
			t.Errorf("the corpus: %v\n%s", res.Values, out)
		}

		// A limit that cannot be read stops the audit and is named; one that can be read moves the answer.
		for _, name := range []string{BudgetEnv, GraceEnv, MaxBeatsEnv} {
			w, c = world(t, opt...)
			c.SetEnv(name, "12x")
			if res := AuditVerb(w, []string{"--transcript", file, "--count"}); res.Exit != 2 || c.Stdout() != "" || !strings.Contains(c.Stderr(), name) {
				t.Errorf("%s unreadable: exit %d stdout %q stderr %q", name, res.Exit, c.Stdout(), c.Stderr())
			}
		}
		slow := filepath.Join(dir, "slow.jsonl")
		put(t, slow, jsonl(t, call(200, bash("b1", "make all"))...))
		w, c = world(t, opt...)
		if res := AuditVerb(w, []string{"--transcript", slow, "--count"}); res.Values["starvation"] != "1" {
			t.Errorf("the default budget: %v", res.Values)
		}
		c.SetEnv(BudgetEnv, "180")
		if res := AuditVerb(w, []string{"--transcript", slow, "--count"}); res.Exit != 0 || res.Values["starvation"] != "0" {
			t.Errorf("a wider budget: %v", res.Values)
		}

		// A named corpus that cannot be read is no clean pass.
		for name, args := range map[string][]string{
			"a missing file":           {"--transcript", filepath.Join(dir, "none.jsonl")},
			"a directory as a file":    {"--transcript", dir},
			"a missing directory":      {"--dir", filepath.Join(dir, "none")},
			"a file as a directory":    {"--dir", file},
			"both flags":               {"--transcript", file, "--dir", dir},
			"an unknown flag":          {"--transcript", file, "--quiet"},
			"a flag with no value":     {"--transcript"},
			"a stray word":             {"--transcript", file, "extra"},
			"a lower bound unreadable": {"--dir", dir, "--since", "yesterday"},
		} {
			w, c = world(t, opt...)
			if res := AuditVerb(w, append(args, "--count")); res.Exit != 2 || c.Stdout() != "" || c.Stderr() == "" {
				t.Errorf("%s: exit %d stdout %q stderr %q", name, res.Exit, c.Stdout(), c.Stderr())
			}
		}
		// A member that cannot be read stops the audit.
		broken := t.TempDir()
		put(t, filepath.Join(broken, "ok.jsonl"), steamrolled(t))
		if err := os.Mkdir(filepath.Join(broken, "dir.jsonl"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(broken, "gone"), filepath.Join(broken, "link.jsonl")); err != nil {
			t.Fatal(err)
		}
		w, c = world(t, opt...)
		if res := AuditVerb(w, []string{"--dir", broken, "--count"}); res.Exit != 2 || c.Stdout() != "" || !strings.Contains(c.Stderr(), "link.jsonl") {
			t.Errorf("an unreadable member: exit %d stdout %q stderr %q", res.Exit, c.Stdout(), c.Stderr())
		}

		// A lower bound with no zone is the runner's local time. The members were written at 03:04:05Z:
		// 22:04:06 in New York on the 1st is one second later, 22:04:05 is that instant.
		w, c = world(t, opt...)
		c.SetEnv("TZ", "America/New_York")
		if res := AuditVerb(w, []string{"--dir", dir, "--since", "2030-01-01T22:04:06", "--count"}); res.Exit != 0 || res.Values["scanned"] != "0" {
			t.Errorf("a local lower bound after every member: %v", res.Values)
		}
		w, c = world(t, opt...)
		c.SetEnv("TZ", "America/New_York")
		if res := AuditVerb(w, []string{"--dir", dir, "--since", "2030-01-01T22:04:05", "--count"}); res.Exit != 0 || res.Values["scanned"] == "0" {
			t.Errorf("a local lower bound at the members' time: %v", res.Values)
		}

		// An empty directory passes and says what it read.
		empty := t.TempDir()
		w, c = world(t, opt...)
		if res := AuditVerb(w, []string{"--dir", empty}); res.Exit != 0 || !strings.Contains(c.Stdout(), "transcripts scanned : 0\n") ||
			!strings.Contains(c.Stdout(), "corpus              : "+empty+"\n") || !strings.Contains(c.Stdout(), "transcripts read    : (none)\n") {
			t.Errorf("an empty directory: exit %d\n%s", res.Exit, c.Stdout())
		}

		// A lower bound leaves out the members written before it, and says how many.
		// The directory holds the steamroll (written early), a clean member and the slow call.
		written(t, file, time.Date(2029, 12, 1, 0, 0, 0, 0, time.UTC))
		w, c = world(t, opt...)
		res = AuditVerb(w, []string{"--dir", dir, "--since", "2030-01-01T00:00:00Z"})
		if res.Exit != 1 || res.Values["excluded"] != "1" || res.Values["steamroll"] != "0" || res.Values["starvation"] != "1" || !strings.Contains(c.Stdout(), "transcripts scanned : 2 (1 excluded: mtime before 2030-01-01T00:00:00Z)\n") {
			t.Errorf("--since: exit %d %v\n%s", res.Exit, res.Values, c.Stdout())
		}
		w, c = world(t, opt...)
		if res := AuditVerb(w, []string{"--dir", dir, "--since", "2029-11-30T00:00:00Z", "--count"}); res.Values["excluded"] != "0" || c.Stdout() != "2\n" {
			t.Errorf("--since before every member: %v %q", res.Values, c.Stdout())
		}
		// A member written exactly at the bound is read; one second later it is not.
		w, _ = world(t, opt...)
		if res := AuditVerb(w, []string{"--dir", dir, "--since", "2030-01-02T03:04:05Z"}); res.Values["excluded"] != "1" || res.Values["scanned"] != "2" {
			t.Errorf("--since at a member's own time: %v", res.Values)
		}
		w, _ = world(t, opt...)
		if res := AuditVerb(w, []string{"--dir", dir, "--since", "2030-01-02T03:04:06Z"}); res.Values["excluded"] != "3" || res.Values["scanned"] != "0" {
			t.Errorf("--since one second after: %v", res.Values)
		}
		// A lower bound over one named file leaves nothing out.
		w, c = world(t, opt...)
		if res := AuditVerb(w, []string{"--transcript", file, "--since", "2031-01-01T00:00:00Z", "--count"}); c.Stdout() != "1\n" || res.Values["excluded"] != "0" {
			t.Errorf("--since over a named file: %v %q", res.Values, c.Stdout())
		}
		w, c = world(t, opt...)
		if res := AuditVerb(w, []string{"--dir", dir, "--since", "2031-01-01T00:00:00Z"}); res.Exit != 0 || res.Values["excluded"] != "3" || res.Values["scanned"] != "0" {
			t.Errorf("--since after every member: %v", res.Values)
		}
	}
}

func TestAuditVerbDerivedCorpus(t *testing.T) {
	const id = "0a1b2c3d-session"
	for _, opt := range [][]basetest.Option{nil, {basetest.Installed()}} {
		// No session id: nothing to read, and that is said as SKIP, never as a count.
		w, c := world(t, opt...)
		res := AuditVerb(w, []string{"--count"})
		if res.Exit != 0 || res.Status != "SKIP" || res.Reason != SkipEmpty || c.Stdout() != "" || c.Stderr() == "" {
			t.Fatalf("no session id: %+v stdout %q", res, c.Stdout())
		}
		// Another project's session of the same id is not this session.
		c.SetEnv(SessionEnv, id)
		other := filepath.Join(filepath.Dir(sessionDir(t, w)), "-another-project")
		put(t, filepath.Join(other, id+".jsonl"), steamrolled(t))
		if res := AuditVerb(w, []string{"--count"}); res.Status != "SKIP" || c.Stdout() != "" {
			t.Fatalf("another project's transcript: %+v stdout %q", res, c.Stdout())
		}
		// Two transcripts with one id: neither is taken.
		own := filepath.Join(sessionDir(t, w), id+".jsonl")
		put(t, own, steamrolled(t))
		if res := AuditVerb(w, []string{"--count"}); res.Status != "SKIP" || c.Stdout() != "" {
			t.Fatalf("two transcripts with one id: %+v stdout %q", res, c.Stdout())
		}
		if err := os.RemoveAll(other); err != nil {
			t.Fatal(err)
		}
		// This session's own transcript, and with a lower bound its directory.
		put(t, filepath.Join(sessionDir(t, w), "earlier.jsonl"), steamrolled(t))
		res = AuditVerb(w, []string{"--count"})
		if res.Exit != 0 || res.Status != "" || c.Stdout() != "1\n" || !strings.HasSuffix(res.Values["corpus"], id+".jsonl") {
			t.Fatalf("this session: %+v stdout %q", res, c.Stdout())
		}
		res = AuditVerb(w, []string{"--count", "--since", "2020-01-01"})
		if res.Values["count"] != "2" || res.Values["scanned"] != "2" || filepath.Base(res.Values["corpus"]) != filepath.Base(sessionDir(t, w)) {
			t.Fatalf("this session's directory: %v", res.Values)
		}
	}
}

func TestHoldsTranscript(t *testing.T) {
	w, _ := world(t)
	dir := t.TempDir()
	if HoldsTranscript(w, dir) || HoldsTranscript(w, "") || HoldsTranscript(w, filepath.Join(dir, "none")) {
		t.Fatal("an empty or missing directory holds a transcript")
	}
	put(t, filepath.Join(dir, "notes.txt"), []byte("x"))
	if HoldsTranscript(w, dir) {
		t.Fatal("a directory of other files holds a transcript")
	}
	// A name that opens with a dot does not make a directory a corpus.
	for _, n := range []string{".x.jsonl", ".jsonl", "..jsonl"} {
		put(t, filepath.Join(dir, n), nil)
	}
	if HoldsTranscript(w, dir) {
		t.Fatal("a directory whose only transcripts open with a dot holds one")
	}
	put(t, filepath.Join(dir, "s.jsonl"), nil)
	if !HoldsTranscript(w, dir) || HoldsTranscript(w, filepath.Join(dir, "s.jsonl")) {
		t.Fatal("a directory with a transcript file")
	}
	// A directory with a plain transcript name counts when it can be listed, as the shell asks it; a dot name never does.
	odd := t.TempDir()
	if err := os.MkdirAll(filepath.Join(odd, ".d.jsonl"), 0o755); err != nil || HoldsTranscript(w, odd) {
		t.Fatal("a dot-named directory", err)
	}
	in := filepath.Join(odd, "d.jsonl")
	if err := os.Mkdir(in, 0o755); err != nil || !HoldsTranscript(w, odd) {
		t.Fatal("a directory with a transcript name", err)
	}
	w.FS = corpusShut{w.FS, in}
	if HoldsTranscript(w, odd) {
		t.Fatal("a directory with a transcript name that cannot be listed")
	}
}

// A hook's refusal, with any tool's name, beside results that only look like one.
func TestHookDenied(t *testing.T) {
	for _, c := range []struct {
		text  string
		isErr bool
		want  bool
	}{
		{"PreToolUse:Bash hook error: no", true, true},
		{"PreToolUse:mcp__plugin_context-mode_context-mode__ctx_execute hook error: no", true, true},
		{PauseDenyText + ": no", true, true},
		{"PreToolUse:Bash hook error: no", false, false},
		{"see PreToolUse:Bash hook error: no", true, false},
		{"PreToolUse:Bash and more hook error: no", true, false},
		{"PreToolUse: hook error: no", true, false},
		{"exit status 1", true, false},
	} {
		if got := HookDenied(c.text, c.isErr); got != c.want {
			t.Errorf("%q, error %v: got %v, want %v", c.text, c.isErr, got, c.want)
		}
	}
}

// A damaged line is left out of the count, and both forms of the verb say so; the count stays first and the exit is what it
// was. A blank line is not damaged, and neither is a last line that is still being written.
func TestAuditVerbSaysWhatItLeftOut(t *testing.T) {
	const cut = `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","inp`
	dir := t.TempDir()
	whole := steamrolled(t)
	join := func(parts ...string) []byte { return []byte(strings.Join(parts, "")) }
	for _, c := range []struct {
		name    string
		data    []byte
		damaged string
		first   string
	}{
		{"two lines cut short", join("{}\n", cut, "\n", string(whole), cut, "\n"), "2", "line 2"},
		{"a line that is no object", join(string(whole), "\n[]\n"), "1", "line 4"},
		{"a cut line and one being written", join(string(whole), cut, "\n", cut), "1", "line 3"},
		{"a last line being written", join(string(whole), cut), "0", ""},
		{"a whole last line with no line end", join(strings.TrimSuffix(string(whole), "\n")), "0", ""},
		{"a blank line", join("\n \n", string(whole)), "0", ""},
	} {
		file := filepath.Join(dir, "t.jsonl")
		put(t, file, c.data)
		w, out := world(t)
		res := AuditVerb(w, []string{"--transcript", file, "--count"})
		want := "1\n"
		if c.damaged != "0" {
			want = "1 (" + c.damaged + " damaged line(s) left out, the count can be too low or too high)\n"
		}
		if res.Exit != 0 || out.Stdout() != want || res.Values["count"] != "1" || res.Values["damaged"] != c.damaged {
			t.Errorf("%s, --count: exit %d stdout %q values %v", c.name, res.Exit, out.Stdout(), res.Values)
		}
		w, out = world(t)
		res = AuditVerb(w, []string{"--transcript", file})
		line := "damaged lines       : " + c.damaged + " left out, the first is " + c.first + " of " + file + ";"
		if res.Exit != 1 || len(res.Findings) != 1 || strings.Contains(out.Stdout(), line) != (c.damaged != "0") || strings.Contains(out.Stdout(), "damaged") != (c.damaged != "0") {
			t.Errorf("%s: exit %d, want the line %q\n%s", c.name, res.Exit, line, out.Stdout())
		}
	}
	// Over a directory the lines are added up, and the first is named with its own file, which is not the first read.
	many := t.TempDir()
	put(t, filepath.Join(many, "a.jsonl"), whole)
	put(t, filepath.Join(many, "b.jsonl"), join("{}\n{}\n", cut, "\n"))
	put(t, filepath.Join(many, "c.jsonl"), join(cut, "\n", cut, "\n"))
	w, out := world(t)
	if res := AuditVerb(w, []string{"--dir", many}); res.Values["damaged"] != "3" || !strings.Contains(out.Stdout(), "3 left out, the first is line 3 of "+filepath.Join(many, "b.jsonl")+";") {
		t.Errorf("a directory: %v\n%s", res.Values, out.Stdout())
	}
}
