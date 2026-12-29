package extract

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// corpus is a project and its transcripts, on disk.
type corpus struct {
	w                         base.World
	c                         *basetest.Control
	project, transcripts, out string
	wrote                     time.Time // the date of the files put
}

const gateNonce = "requirements-20300102T000100Z"

func newCorpus(t *testing.T) *corpus {
	w, c := basetest.World(t)
	k := &corpus{w: w, c: c, wrote: time.UnixMilli(at(3600)), project: t.TempDir(), transcripts: t.TempDir(), out: t.TempDir()}
	row := func(sec int, role, by string) string {
		n := int64(12)
		return string(record.SpawnEncode(record.SpawnRow{TS: isoTime(at(sec)), Sprint: &n, Role: role, ToolUseID: by}))
	}
	k.state(t, record.SpawnLedgerPath, row(30, "analyst", "t1")+row(40, "dev", "t9"))
	k.state(t, record.GatelogMetricsPath, `{"v":1,"sprint":12,"gate":"requirements","ts":"2030-01-02T00:01:00Z","check":"1","verdict":"PASS"}`+"\n")
	for _, name := range []string{"core/schemas/sprint-status.json", originSchema} {
		schema, err := os.ReadFile("../../../../../" + name)
		if err != nil {
			t.Fatal(err)
		}
		k.put(t, filepath.Join(w.Root, name), string(schema))
	}
	k.state(t, statusPath, "sprint: 12\nstatus: done\nstories:\n  story-12-1-a:\n    status: done\n  story-12-2-b:\n    status: done\n")
	return k
}

func (k *corpus) put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, k.wrote, k.wrote); err != nil {
		t.Fatal(err)
	}
}

// state puts a file of the project's records where its owner in package record says it is.
func (k *corpus) state(t *testing.T, path func(base.World) string, text string) {
	k.put(t, path(projectWorld(k.w, options{project: k.project})), text)
}

func statusPath(w base.World) string {
	return record.SprintViewPath(w.Root, record.SprintImplementation)
}

func (k *corpus) lead(t *testing.T, session string, p *tape) {
	k.put(t, filepath.Join(k.transcripts, session+".jsonl"), string(p.bytes()))
}

func (k *corpus) agent(t *testing.T, session, id, by, role string, p *tape) {
	at := filepath.Join(k.transcripts, session, "subagents", "agent-"+id)
	k.put(t, at+".jsonl", string(p.bytes()))
	k.put(t, at+".meta.json", `{"toolUseId":"`+by+`","agentType":"`+role+`"}`)
}

func (k *corpus) run(t *testing.T, more ...string) int {
	t.Helper()
	args := []string{"--transcripts", k.transcripts, "--project", k.project, "--sprints", "12", "--until", "2030-01-02T02:00:00Z", "--out", k.out}
	return Extract(k.w, append(args, more...)).Exit
}

func (k *corpus) file(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(k.out, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// cell is one figure of a table, by the row's first cells and the column's name.
func (k *corpus) cell(t *testing.T, name, column string, key ...string) string {
	t.Helper()
	lines := strings.Split(strings.TrimSuffix(k.file(t, name), "\n"), "\n")
	for _, l := range lines[1:] {
		if strings.HasPrefix(l, strings.Join(key, "\t")+"\t") {
			for i, h := range strings.Split(lines[0], "\t") {
				if h == column {
					return strings.Split(l, "\t")[i]
				}
			}
		}
	}
	return "no such cell"
}

func sprintTape(model string) *tape {
	out := obj{"output_tokens": 1000000}
	return (&tape{}).human(0, "go").
		run(10, engine+" snapshot update --init requirements.md 12", "2 op(s) written to x", false).
		use(20, "t1", "Agent", obj{"subagent_type": "analyst", "description": "look"}).
		result(50, "t1", "done", false).
		run(59, engine+" gate arms --gate requirements --step requirements.md", "GATE-RUN requirements arms PASS nonce="+gateNonce, false).
		say(70, "m1", model, out).
		run(80, engine+" gate close --gate requirements --nonce "+gateNonce+" --step requirements.md", "GATE-RUN requirements close PASS nonce="+gateNonce+" pass=1", false).
		say(90, "m2", model, out)
}

func fill(t *testing.T, k *corpus, model string) {
	k.lead(t, "s1", sprintTape(model))
	k.agent(t, "s1", "a1", "t1", "analyst", (&tape{}).human(21, "look").
		say(25, "x1", "claude-sonnet-5-6", obj{"output_tokens": 1000000}, obj{"type": "tool_use", "id": "n1", "name": "Agent", "input": obj{"subagent_type": "dev"}}).
		result(45, "n1", "ok", false))
	k.agent(t, "s1", "a2", "n1", "dev", (&tape{}).human(26, "do").say(40, "y1", "claude-haiku-5-5", obj{"output_tokens": 1000000}))
}

func TestAWholeRun(t *testing.T) {
	k := newCorpus(t)
	fill(t, k, "claude-opus-5-6")
	if got := k.run(t); got != 0 {
		t.Fatalf("exit %d\n%s%s", got, k.c.Stdout(), k.c.Stderr())
	}
	for _, c := range []struct{ file, column, want string }{
		{"steps.tsv", "lead_usd", "20.00"}, // m2; m1 is the gate's
		{"steps.tsv", "agent_usd", "10.50"},
		{"steps.tsv", "spawns", "2"},
	} {
		same(t, c.file+" "+c.column, k.cell(t, c.file, c.column, "12", "pipeline", "requirements"), c.want)
	}
	same(t, "the gate's dollars", k.cell(t, "steps.tsv", "lead_usd", "12", "pipeline", "gate-validation[requirements]"), "20.00")
	same(t, "the sprint's hours", k.cell(t, "sprints.tsv", "elapsed_h", "12", "pipeline"), "0.025")
	same(t, "the sprint's stories", k.cell(t, "sprints.tsv", "stories", "12", "pipeline"), "2")
	same(t, "a nested agent's step", k.cell(t, "roles.tsv", "spawns", "12", "pipeline", "requirements", "dev"), "1")
	checks := k.file(t, "checks.txt")
	for _, want := range []string{"1 gates closed in the transcripts (0 of them known from the gate metrics alone), 1 in the gate metrics", "they agree", "2 dispatches in the spawn ledger, 1 with a transcript here", "keeps no record of its step changes"} {
		if !strings.Contains(checks, want) {
			t.Errorf("checks.txt does not say %q:\n%s", want, checks)
		}
	}
	for _, name := range []string{"spawns.jsonl", "intervals.jsonl", "steps.jsonl", "gates.jsonl", "tool-calls.jsonl"} {
		text := strings.TrimSuffix(k.file(t, name), "\n")
		for _, l := range strings.Split(text, "\n") {
			if !json.Valid([]byte(l)) || l == "" {
				t.Errorf("%s holds a line that is no JSON: %q", name, l)
			}
		}
	}
}

// What makes a figure unusable ends the run with 1 and is named; its neighbour above ends with 0.
func TestARunThatSaysNo(t *testing.T) {
	t.Run("a model with no price", func(t *testing.T) {
		k := newCorpus(t)
		fill(t, k, "claude-opus-6")
		same(t, "exit", k.run(t), 1)
		same(t, "dollars", k.cell(t, "steps.tsv", "lead_usd", "12", "pipeline", "requirements"), "-")
		same(t, "hours", k.cell(t, "sprints.tsv", "elapsed_h", "12", "pipeline"), "0.025")
		if !strings.Contains(k.file(t, "checks.txt"), `WRONG: no price for model "claude-opus-6" (2 messages)`) {
			t.Error(k.file(t, "checks.txt"))
		}
	})
	t.Run("a gate the metrics do not hold", func(t *testing.T) {
		k := newCorpus(t)
		fill(t, k, "claude-opus-5-6")
		k.state(t, record.GatelogMetricsPath, `{"v":1,"sprint":12,"gate":"requirements","ts":"2030-01-02T00:01:01Z","check":"1","verdict":"PASS"}`+"\n")
		same(t, "exit", k.run(t), 1)
		same(t, "the gate's row", k.cell(t, "steps.tsv", "lead_usd", "12", "pipeline", "gate-validation[requirements]"), "no such cell")
		same(t, "the step's dollars", k.cell(t, "steps.tsv", "lead_usd", "12", "pipeline", "requirements"), "40.00")
	})
	t.Run("a gate that only the calls hold", func(t *testing.T) {
		k := newCorpus(t)
		fill(t, k, "claude-opus-5-6")
		k.state(t, record.GatelogMetricsPath, "")
		same(t, "exit", k.run(t), 1)
		if !strings.Contains(k.file(t, "checks.txt"), "closed in the transcript and has no row in the gate metrics") {
			t.Error(k.file(t, "checks.txt"))
		}
	})
	t.Run("a gate that only the metrics hold", func(t *testing.T) {
		k := newCorpus(t)
		fill(t, k, "claude-opus-5-6")
		rows := ""
		for _, ts := range []string{"2030-01-02T00:01:00Z", "2030-01-02T00:01:30Z"} {
			rows += `{"v":1,"sprint":12,"gate":"requirements","ts":"` + ts + `","check":"1","verdict":"PASS"}` + "\n"
		}
		k.state(t, record.GatelogMetricsPath, rows)
		same(t, "exit", k.run(t), 1)
		if !strings.Contains(k.file(t, "checks.txt"), "the gate metrics hold requirements at 2030-01-02T00:01:30Z, and no such gate closed") {
			t.Error(k.file(t, "checks.txt"))
		}
	})
	t.Run("a gate whose opening was not seen", func(t *testing.T) {
		k := newCorpus(t)
		k.lead(t, "s1", (&tape{}).run(0, engine+" snapshot update --init requirements.md 12", "2 op(s) written to x", false).
			run(80, engine+" gate close --gate requirements --nonce "+gateNonce+" --step requirements.md", "GATE-RUN requirements close PASS nonce="+gateNonce, false).human(90, "on"))
		same(t, "exit", k.run(t), 1)
		if !strings.Contains(k.file(t, "checks.txt"), "no call that opened it was found") {
			t.Error(k.file(t, "checks.txt"))
		}
	})
	t.Run("a call that does not say what it did", func(t *testing.T) {
		k := newCorpus(t)
		k.lead(t, "s1", sprintTape("claude-opus-5-6").run(100, engine+" snapshot update --set current_step_file architecture.md | tail -1", "", false))
		same(t, "exit", k.run(t), 1)
		if !strings.Contains(k.file(t, "checks.txt"), "WRONG: sprint 12: whether the call of 2030-01-02T00:01:40Z did a step change cannot be told") {
			t.Error(k.file(t, "checks.txt"))
		}
	})
	t.Run("a start that cannot be told", func(t *testing.T) {
		k := newCorpus(t)
		k.state(t, record.GatelogMetricsPath, "")
		k.lead(t, "s1", (&tape{}).run(1, engine+" retro finish 11 40", "FINISH: sprint 11 closed and pushed", false).
			run(5, engine+" snapshot update --init requirements.md 12 | tail -1", "", false).human(60, "on"))
		same(t, "exit", k.run(t), 1)
		if !strings.Contains(k.file(t, "checks.txt"), "WRONG: outside the sprints as found: whether the call of 2030-01-02T00:00:05Z did a sprint's start") {
			t.Error(k.file(t, "checks.txt"))
		}
	})
	t.Run("step files read and only the close's own step change", func(t *testing.T) {
		k := newCorpus(t)
		k.state(t, record.GatelogMetricsPath, "")
		k.lead(t, "s1", (&tape{}).human(0, "go").read(10, "requirements").run(30, engine+" retro finish 12 40", "FINISH: sprint 12 closed and pushed", false).human(40, "on"))
		same(t, "exit", k.run(t), 1)
	})
	t.Run("step files read and no step change", func(t *testing.T) {
		k := newCorpus(t)
		k.state(t, record.GatelogMetricsPath, "")
		k.lead(t, "s1", (&tape{}).human(0, "go").read(10, "requirements").human(40, "on"))
		same(t, "exit", k.run(t), 1)
		if !strings.Contains(k.file(t, "checks.txt"), "WRONG: sprint 12: its leads read 1 step files and no step change was found") ||
			!strings.Contains(k.file(t, "checks.txt"), "sprint 12: 0.01 h carry a step taken from a file the lead read") {
			t.Error(k.file(t, "checks.txt"))
		}
	})
}

// twoSprints is a corpus in which sprint 11 is closed at second 51 and sprint 12 starts then.
func twoSprints(t *testing.T, lead *tape) *corpus {
	k := newCorpus(t)
	k.state(t, record.GatelogMetricsPath, "")
	row := func(sec int, sprint int64, by string) string {
		return string(record.SpawnEncode(record.SpawnRow{TS: isoTime(at(sec)), Sprint: &sprint, Role: "analyst", ToolUseID: by}))
	}
	k.state(t, record.SpawnLedgerPath, row(5, 11, "t1")+row(70, 12, "t2"))
	k.lead(t, "s1", lead)
	return k
}

func (k *corpus) runBoth() int {
	return Extract(k.w, []string{"--transcripts", k.transcripts, "--project", k.project, "--sprints", "11,12", "--until", "2030-01-02T02:00:00Z", "--out", k.out}).Exit
}

// An agent that works across a sprint's end: messages and hours are in their own sprint, the agent in the first.
func TestAnAgentInTwoSprints(t *testing.T) {
	k := twoSprints(t, (&tape{}).run(0, engine+" snapshot update --init requirements.md 11", "2 op(s) written to x", false).
		use(5, "t1", "Agent", obj{"subagent_type": "analyst"}).run(50, engine+" retro finish 11 40", "FINISH: sprint 11 closed and pushed", false).
		run(60, engine+" snapshot update --init requirements.md 12", "2 op(s) written to x", false).result(90, "t1", "done", false))
	k.agent(t, "s1", "a1", "t1", "analyst", (&tape{}).human(6, "look").say(20, "x1", "claude-sonnet-5-6", obj{"output_tokens": 1000000}).
		say(80, "x2", "claude-sonnet-5-6", obj{"output_tokens": 2000000}))
	same(t, "exit", k.runBoth(), 0)
	for _, c := range []struct{ file, column, want11, want12 string }{
		{"sprints.tsv", "agent_usd", "10.00", "20.00"}, {"sprints.tsv", "spawns", "1", "0"}, {"sprints.tsv", "agent_h", "0.015", "0.006"}} {
		same(t, c.file+" "+c.column, []string{k.cell(t, c.file, c.column, "11", "pipeline"), k.cell(t, c.file, c.column, "12", "pipeline")}, []string{c.want11, c.want12})
	}
	same(t, "roles", []string{k.cell(t, "roles.tsv", "usd", "11", "pipeline"), k.cell(t, "roles.tsv", "usd", "12", "pipeline")}, []string{"10.00", "20.00"})
}

// Sprint 11's leads read a step file and changed no step; sprint 12's change does not excuse it.
func TestAStepChangeOfTheNextSprint(t *testing.T) {
	k := twoSprints(t, (&tape{}).human(0, "go").read(10, "requirements").run(50, engine+" retro finish 11 40", "FINISH: sprint 11 closed and pushed", false).
		run(60, engine+" snapshot update --init requirements.md 12", "2 op(s) written to x", false).human(90, "on"))
	same(t, "exit", k.runBoth(), 1)
	if checks := k.file(t, "checks.txt"); strings.Count(checks, "no step change was found") != 1 || !strings.Contains(checks, "sprint 11: its leads read 1") {
		t.Error(checks)
	}
}

// tables is a run's tables of figures and its checks, as written.
func (k *corpus) tables(t *testing.T) string {
	out := ""
	for _, name := range []string{"sprints.tsv", "steps.tsv", "roles.tsv", "checks.txt"} {
		out += name + "\n" + k.file(t, name)
	}
	return out
}

// One sprint with a session of the pipeline and one that is not, a local model, an agent no call started, one with no
// price, a compaction, a gap in the step record and a gate left open. The tables stand in testdata and were checked by hand.
func TestABusySprint(t *testing.T) {
	const opus, sonnet = "claude-opus-5-6", "claude-sonnet-5-6"
	out := obj{"output_tokens": 1000000}
	k := newCorpus(t)
	fill(t, k, opus)
	k.lead(t, "s1", sprintTape(opus).say(100, "m3", "qwen38flash", out).say(110, "m4", "<synthetic>", obj{"output_tokens": 0}).
		row(120, "user", obj{"isCompactSummary": true, "message": obj{"content": "so far"}}).
		say(130, "m5", opus, obj{"cache_creation_input_tokens": 1000000, "cache_creation": obj{"ephemeral_5m_input_tokens": 1000000},
			"iterations": []any{obj{"type": "advisor_message", "model": sonnet, "output_tokens": 1000000}}}).
		run(140, engine+" gate arms --gate architecture --step architecture.md", "GATE-RUN architecture arms PASS nonce=architecture-20300102T000221Z", false).
		human(150, "stop").over(160).human(1160, "on").
		use(1180, "t2", "Agent", obj{"subagent_type": "critic"}).result(1200, "t2", "done", false))
	k.agent(t, "s1", "a3", "t2", "critic", (&tape{}).human(1181, "look").say(1190, "z1", "claude-new", out).say(1195, "z2", sonnet, out))
	k.agent(t, "s1", "a4", "gone", "scout", (&tape{}).human(200, "look").say(236, "w1", sonnet, out).
		row(240, "user", obj{"isCompactSummary": true, "message": obj{"content": "so far"}}).say(272, "w2", "qwen38flash", out))
	k.lead(t, "s2", (&tape{}).human(300, "hello").run(310, "ls", "x", false).over(320).human(1320, "again").say(1330, "o1", sonnet, out).
		use(1340, "t3", "Agent", obj{"subagent_type": "helper"}).result(1376, "t3", "done", false).over(1380).human(2380, "bye"))
	k.agent(t, "s2", "a5", "t3", "helper", (&tape{}).human(1341, "look").say(1375, "v1", sonnet, out))
	k.state(t, record.StepChangesPath, `{"time":"2030-01-02T00:00:11Z","sprint":"12","from":"none","to":"requirements.md"}`+"\n"+
		`{"time":"2030-01-02T00:02:15Z","sprint":"12","from":"ux.md","to":"architecture.md"}`+"\n")
	row := func(sec int, sprint int64, by string) string {
		return string(record.SpawnEncode(record.SpawnRow{TS: isoTime(at(sec)), Sprint: &sprint, Role: "x", ToolUseID: by}))
	}
	k.state(t, record.SpawnLedgerPath, row(20, 12, "t1")+row(26, 12, "n1")+row(1180, 12, "t2")+row(90000, 12, "later")+row(90001, 13, "t9"))
	same(t, "exit", k.run(t, "--stand-in", sonnet), 1)
	same(t, "the agents with no dollars", strings.Count(k.file(t, "spawns.jsonl"), `"dollars":null`), 1)
	got := k.tables(t)
	want, err := os.ReadFile("testdata/busy.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		put := filepath.Join(os.TempDir(), "extract-busy.txt")
		_ = os.WriteFile(put, []byte(got), 0o644)
		t.Errorf("the tables differ from testdata/busy.txt; as written now: %s", put)
	}
}

// A sprint that begins under the scripts and goes on under the Go programs: both name its steps and gates.
func TestASprintThatChangesEngine(t *testing.T) {
	const old, first, second = "scripts/ai-dlc/", "requirements-20300102T000020Z", "architecture-20300102T000100Z"
	k := newCorpus(t)
	metric := func(gate, ts string) string {
		return `{"v":1,"sprint":12,"gate":"` + gate + `","ts":"` + ts + `","check":"1","verdict":"PASS"}` + "\n"
	}
	k.state(t, record.GatelogMetricsPath, metric("requirements", "2030-01-02T00:00:20Z")+metric("architecture", "2030-01-02T00:01:00Z"))
	k.lead(t, "s1", (&tape{}).run(0, old+"snapshot-update.sh --init requirements.md 12", "2 op(s) written to x", false).
		run(19, "bash "+old+"gate-run.sh arms --gate requirements --step requirements.md", "GATE-RUN requirements arms PASS nonce="+first, false).
		run(29, "bash "+old+"gate-run.sh close --gate requirements --nonce "+first, "GATE-RUN requirements close PASS nonce="+first, false).
		run(39, engine+" snapshot update --set current_step_file architecture.md", "1 op(s) written to x", false).
		run(59, engine+" gate arms --gate architecture --step architecture.md", "GATE-RUN architecture arms PASS nonce="+second, false).
		run(79, engine+" gate close --gate architecture --nonce "+second, "GATE-RUN architecture close PASS nonce="+second, false).human(100, "on").use(101, "l", "Read", obj{"file_path": "/x"}))
	same(t, "exit", k.run(t), 0)
	var got []string
	for _, step := range []string{"requirements", "gate-validation[requirements]", "architecture", "gate-validation[architecture]"} {
		got = append(got, k.cell(t, "steps.tsv", "elapsed_h", "12", "pipeline", step))
	}
	same(t, "hours", got, []string{"0.008", "0.003", "0.011", "0.006"})
	if !strings.Contains(k.file(t, "checks.txt"), "2 gates closed in the transcripts (0 of them known from the gate metrics alone), 2 in the gate metrics, 0 opened and never closed: they agree") {
		t.Error(k.file(t, "checks.txt"))
	}
}

// The step changes of the sprint before say nothing about this one's.
func TestAStepChangeOfAnotherSprint(t *testing.T) {
	k := newCorpus(t)
	k.state(t, record.GatelogMetricsPath, "")
	k.lead(t, "s1", (&tape{}).run(0, engine+" snapshot update --set current_step_file implementation.md", "1 op(s) written to x", false).
		run(5, engine+" retro finish 11 40", "FINISH: sprint 11 closed and pushed", false).human(10, "go").read(40, "requirements").human(60, "on"))
	same(t, "exit", k.run(t), 1)
	if !strings.Contains(k.file(t, "checks.txt"), "WRONG: sprint 12: its leads read 1 step files and no step change was found") {
		t.Error(k.file(t, "checks.txt"))
	}
}

// The copy's name sorts after the original's, then before it: the figures are the same.
func TestTwoSessionsAndACopy(t *testing.T) {
	for _, name := range []string{"s2", "s0"} {
		t.Run(name, func(t *testing.T) { copyRun(t, name) })
	}
}

func copyRun(t *testing.T, name string) {
	k := newCorpus(t)
	fill(t, k, "claude-opus-5-6")
	k.lead(t, "s1", sprintTape("claude-opus-5-6").human(95, "on"))
	fork := sprintTape("claude-opus-5-6").say(100, "m3", "claude-opus-5-6", obj{"output_tokens": 1000000})
	k.lead(t, name, fork)
	same(t, "exit", k.run(t), 0)
	same(t, "dollars", k.cell(t, "sprints.tsv", "lead_usd", "12", "pipeline"), "60.00")
	same(t, "agents", k.cell(t, "sprints.tsv", "spawns", "12", "pipeline"), "2")
	same(t, "hours", k.cell(t, "sprints.tsv", "elapsed_h", "12", "pipeline"), "0.026")
	same(t, "gates", strings.Count(k.file(t, "gates.jsonl"), "\n"), 1)
}

// The message hook's row in the flow log is the one record of a pause that the operator's own message raised.
func TestAPauseInTheFlowLog(t *testing.T) {
	k := newCorpus(t)
	k.state(t, record.GatelogMetricsPath, "")
	k.state(t, record.HandoffLogPath, "## 2030-01-02T00:00:31Z -- USER_PAUSE\n- Session: s1\n- Prompt: stop\n\n## 2030-01-02T00:00:31Z -- USER_PAUSE\n- Session: s9\n")
	k.lead(t, "s1", (&tape{}).run(0, engine+" snapshot update --init requirements.md 12", "2 op(s) written to x", false).human(30, "stop").over(35).
		human(1035, "<command-name>/ai-dlc</command-name>\n<command-args>resume</command-args>").use(1036, "l", "Read", obj{"file_path": "/x"}))
	same(t, "exit", k.run(t), 0)
	same(t, "the time to the resume", k.cell(t, "sprints.tsv", "handoff_h", "12", "pipeline"), "0.278")
}

func TestARunThatReadsNothing(t *testing.T) {
	k := newCorpus(t)
	fill(t, k, "claude-opus-5-6")
	inside := filepath.Join(k.project, "out")
	if err := os.Mkdir(inside, 0o755); err != nil {
		t.Fatal(err)
	}
	args := func(change ...string) []string {
		a := []string{"--transcripts", k.transcripts, "--project", k.project, "--sprints", "12", "--until", "2030-01-02T02:00:00Z", "--out", k.out}
		for i := 0; i < len(change); i += 2 {
			for j := range a {
				if a[j] == change[i] {
					a[j+1] = change[i+1]
				}
			}
		}
		return a
	}
	for name, a := range map[string][]string{
		"an output directory in the project": args("--out", inside),
		"no such project":                    args("--project", filepath.Join(k.project, "gone")),
		"no ledger":                          args("--project", t.TempDir()),
		"no transcripts":                     args("--transcripts", t.TempDir()),
		"a sprint twice":                     args("--sprints", "12,12"),
		"no time":                            args("--until", "tomorrow"),
		"a missing option":                   args()[2:],
		"a sprint of which nothing is known": args("--sprints", "40"),
	} {
		same(t, name, Extract(k.w, a).Exit, 2)
	}
	names, err := os.ReadDir(k.out)
	if err != nil || len(names) != 0 {
		t.Errorf("files were written: %v %v", names, err)
	}
	k.put(t, filepath.Join(k.out, "old.tsv"), "x")
	same(t, "an output directory that holds a file", Extract(k.w, args()).Exit, 2)

	w, c := basetest.World(t, basetest.Installed())
	same(t, "in a project", Extract(w, args()).Exit, 2)
	if !strings.Contains(c.Stderr(), "this repository only") {
		t.Error(c.Stderr())
	}
}

func TestAFileFromBeforeTheTimeAskedForIsNotRead(t *testing.T) {
	k := newCorpus(t)
	fill(t, k, "claude-opus-5-6")
	k.wrote = time.UnixMilli(at(-4 * 24 * 3600))
	k.lead(t, "s0", sprintTape("claude-opus-6"))
	same(t, "exit", k.run(t), 0)
}

func TestTheProjectsOwnStepRecordIsUsed(t *testing.T) {
	k := newCorpus(t)
	fill(t, k, "claude-opus-5-6")
	k.state(t, record.StepChangesPath, `{"time":"2030-01-02T00:00:11Z","sprint":"12","from":"none","to":"requirements.md"}`+"\n"+
		`{"time":"2030-01-02T00:01:21Z","sprint":"12","from":"requirements.md","to":"architecture.md"}`+"\n")
	same(t, "exit", k.run(t), 0)
	same(t, "the step the record alone holds", k.cell(t, "steps.tsv", "lead_usd", "12", "pipeline", "architecture"), "20.00")
	if !strings.Contains(k.file(t, "checks.txt"), "the project's own record from then on") {
		t.Error(k.file(t, "checks.txt"))
	}
}

func TestStoriesOfAnotherSprintAreNotCounted(t *testing.T) {
	k := newCorpus(t)
	fill(t, k, "claude-opus-5-6")
	k.state(t, statusPath, "sprint: 13\nstatus: done\nstories:\n  story-13-1-a:\n    status: done\n")
	same(t, "exit", k.run(t), 0)
	same(t, "stories", k.cell(t, "sprints.tsv", "stories", "12", "pipeline"), "-")
}

// An agent that works on after the sprint's end has each message in the sprint it was written in, in every table.
func TestAnAgentAcrossTheEnd(t *testing.T) {
	k := newCorpus(t)
	fill(t, k, "claude-opus-5-6")
	k.agent(t, "s1", "a1", "t1", "analyst", (&tape{}).human(21, "look").say(25, "x1", "claude-sonnet-5-6", obj{"output_tokens": 1000000}).
		say(7300, "x2", "claude-sonnet-5-6", obj{"output_tokens": 1000000}))
	k.run(t)
	same(t, "the role's dollars", k.cell(t, "roles.tsv", "usd", "12", "pipeline", "requirements", "analyst"), "10.00")
}

// An agent that starts with its lead's context has the lead's records in its own file: only what follows is its work.
func TestAnAgentWithItsLeadsRecords(t *testing.T) {
	k := newCorpus(t)
	lead := func() *tape {
		return sprintTape("claude-opus-5-6").use(100, "q1", "mcp__advisor__consult", obj{}).result(105, "q1", "ok", false).run(106, "ls", "x", false).
			row(120, "user", obj{"isCompactSummary": true, "message": obj{"content": "so far"}})
	}
	k.lead(t, "s1", lead().human(130, "on"))
	k.agent(t, "s1", "whole", "", "", lead())
	k.agent(t, "s1", "fork", "", "", lead().human(140, "sum up").say(150, "f1", "claude-sonnet-5-6", obj{"output_tokens": 1000000}))
	same(t, "exit", k.run(t), 0)
	same(t, "its work", []string{k.cell(t, "sprints.tsv", "spawns", "12", "pipeline"), k.cell(t, "sprints.tsv", "agent_h", "12", "pipeline"),
		k.cell(t, "sprints.tsv", "agent_usd", "12", "pipeline"), k.cell(t, "roles.tsv", "compactions", "12", "pipeline", "unknown", "-")}, []string{"1", "0.003", "10.00", "0"})
	same(t, "its tools", k.cell(t, "tools.tsv", "calls", "12", "agent"), "no such cell")
	same(t, "the consult's seat", k.cell(t, "consults.tsv", "consults", "12", "lead"), "1")
}

// An agent's file that holds another agent's records: they are the other's, whatever the files are called.
func TestAnAgentWithAnotherAgentsRecords(t *testing.T) {
	for _, name := range []string{"acompact-1", "z1"} {
		k := newCorpus(t)
		fill(t, k, "claude-opus-5-6")
		work := func() *tape {
			return (&tape{}).human(51, "look").say(55, "o1", "claude-opus-5-6", obj{"output_tokens": 1000000}).run(57, "make", "x", false)
		}
		k.agent(t, "s1", "b2", "", "scout", work())
		k.agent(t, "s1", name, "", "", work().human(60, "sum up").say(63, "o2", "claude-opus-5-6", obj{"output_tokens": 500000}))
		same(t, name+": exit", k.run(t), 0)
		for role, want := range map[string][]string{"scout": {"1", "0.002", "20.00"}, "-": {"1", "0.001", "10.00"}} {
			same(t, name+": "+role, []string{k.cell(t, "roles.tsv", "spawns", "12", "pipeline", "unknown", role), k.cell(t, "roles.tsv", "agent_h", "12", "pipeline", "unknown", role),
				k.cell(t, "roles.tsv", "usd", "12", "pipeline", "unknown", role)}, want)
		}
	}
}

// The hours per story are by the clock: two leads at once are not two hours an hour.
func TestTwoLeadsAtOnce(t *testing.T) {
	steady := func(p *tape, from int) *tape {
		for at := from; at < 700; at += 100 {
			p.run(at, "ls", "x", false)
		}
		return p
	}
	for _, c := range []struct {
		name, elapsed, clock, story, said string
	}{
		{"at once", "0.334", "0.168", "0.084", "more than one lead"}, {"one after the other", "0.200", "0.200", "0.100", ""},
	} {
		k := newCorpus(t)
		k.lead(t, "s1", steady(sprintTape("claude-opus-5-6"), 101))
		second := steady((&tape{}).human(5, "go").read(6, "requirements"), 103)
		if c.said == "" {
			second = (&tape{}).human(610, "go").read(611, "requirements").run(727, "ls", "x", false)
		}
		k.lead(t, "s2", second)
		same(t, c.name+": exit", k.run(t), 0)
		same(t, c.name, []string{k.cell(t, "sprints.tsv", "elapsed_h", "12", "pipeline"), k.cell(t, "sprints.tsv", "clock_h", "12", "pipeline"), k.cell(t, "sprints.tsv", "h_per_story", "12", "pipeline")},
			[]string{c.elapsed, c.clock, c.story})
		same(t, c.name+": said", strings.Contains(k.file(t, "checks.txt"), "more than one lead"), c.said != "")
	}
}

// A row of the sprint before that comes late in the ledger does not move the start of what is read, and it is said:
// the records do not tell a late row from a sprint that still ran.
func TestTheLedgerNamesTheSprintBeforeLate(t *testing.T) {
	k := newCorpus(t)
	row := func(sec int, sprint int64, by string) string {
		return string(record.SpawnEncode(record.SpawnRow{TS: isoTime(at(sec)), Sprint: &sprint, Role: "x", ToolUseID: by}))
	}
	k.state(t, record.SpawnLedgerPath, row(-1000, 11, "e0")+row(30, 12, "t1")+row(60*3600, 11, "e1")+row(61*3600, 12, "t2"))
	k.lead(t, "s1", sprintTape("claude-opus-5-6").run(61*3600, "ls", "x", false))
	same(t, "exit", Extract(k.w, []string{"--transcripts", k.transcripts, "--project", k.project, "--sprints", "12", "--until", "2030-01-05T00:00:00Z", "--out", k.out}).Exit, 1)
	same(t, "dollars", k.cell(t, "sprints.tsv", "lead_usd", "12", "pipeline"), "40.00")
	if text := k.file(t, "checks.txt"); !strings.Contains(text, "WRONG: sprint 12 is named at "+isoTime(at(10))+", before the last sign of sprint 11 at "+isoTime(at(60*3600))) || strings.Count(text, "WRONG") != 1 {
		t.Error(text)
	}
}

func TestAGateRowOfAnotherGate(t *testing.T) {
	for _, c := range []struct{ row, want string }{
		{`{"v":1,"sprint":12,"gate":"sprint-review","ts":"2030-01-02T00:01:00Z","check":"1","verdict":"PASS"}`, "the gate metrics hold sprint-review at 2030-01-02T00:01:00Z, and no such gate closed"},
		{`{"v":1,"sprint":13,"gate":"requirements","ts":"2030-01-02T00:01:00Z","check":"1","verdict":"PASS"}`, "WRONG: the gate metrics put requirements of 2030-01-02T00:01:00Z in sprint 13, and by the edges found it is in sprint 12"},
	} {
		k := newCorpus(t)
		fill(t, k, "claude-opus-5-6")
		k.state(t, record.GatelogMetricsPath, c.row+"\n")
		same(t, "exit", k.run(t), 1)
		if !strings.Contains(k.file(t, "checks.txt"), c.want) {
			t.Error(k.file(t, "checks.txt"))
		}
	}
}

func TestAWorkflowsAgent(t *testing.T) {
	k := newCorpus(t)
	fill(t, k, "claude-opus-5-6")
	k.put(t, filepath.Join(k.transcripts, "s1", "subagents", "workflows", "wf1", "agent-w1.jsonl"), string((&tape{}).say(60, "w1", "claude-opus-5-6", obj{"output_tokens": 5000000}).bytes()))
	same(t, "exit", k.run(t), 0)
	same(t, "its dollars", k.cell(t, "steps.tsv", "agent_usd", "12", "pipeline", "unknown"), "100.00")
}

// An agent from before the sprint: what it did in the sprint is in every table, and its row says when it began.
func TestAnAgentFromTheSprintBefore(t *testing.T) {
	k := newCorpus(t)
	fill(t, k, "claude-opus-5-6")
	k.agent(t, "s1", "b1", "e0", "scout", (&tape{}).human(-500, "look").say(40, "o1", "claude-opus-5-6", obj{"output_tokens": 1000000}).run(45, "make", "x", false))
	same(t, "exit", k.run(t), 0)
	same(t, "its call", k.cell(t, "tools.tsv", "calls", "12", "agent", "Bash:make"), "1")
	same(t, "its hours, and no start", []string{k.cell(t, "roles.tsv", "agent_h", "12", "pipeline", "unknown", "scout"), k.cell(t, "roles.tsv", "spawns", "12", "pipeline", "unknown", "scout")}, []string{"0.002", "0"})
	same(t, "its row", strings.Count(k.file(t, "spawns.jsonl"), `"active_seconds":6,"agent":"b1","began_before":true`), 1)
}

// A sprint that the step record starts days before its first dispatch.
func TestASprintOlderThanWhatIsRead(t *testing.T) {
	k := newCorpus(t)
	fill(t, k, "claude-opus-5-6")
	k.state(t, record.StepChangesPath, `{"time":"2029-12-25T00:00:00Z","sprint":"12","from":"none","to":"requirements.md"}`+"\n")
	same(t, "exit", k.run(t), 1)
	if !strings.Contains(k.file(t, "checks.txt"), "its first hours are missing") {
		t.Error(k.file(t, "checks.txt"))
	}
}

// Rows of the gate metrics that say nothing of the sprints asked for: another sprint's, and one after the time asked for.
func TestGateRowsOfOtherTimes(t *testing.T) {
	k := newCorpus(t)
	fill(t, k, "claude-opus-5-6")
	k.state(t, record.GatelogMetricsPath, `{"v":1,"sprint":12,"gate":"requirements","ts":"2030-01-02T00:01:00Z","check":"1","verdict":"PASS"}
{"v":1,"sprint":7,"gate":"requirements","ts":"2029-06-02T00:01:00Z","check":"1","verdict":"PASS"}
{"v":1,"sprint":12,"gate":"retro","ts":"2030-01-03T00:01:00Z","check":"1","verdict":"PASS"}
`)
	same(t, "exit", k.run(t), 0)
	same(t, "said", strings.Contains(k.file(t, "checks.txt"), "the gate metrics put"), false)
}

func TestTokensInNoFigure(t *testing.T) {
	k := newCorpus(t)
	k.lead(t, "s1", sprintTape("claude-opus-5-6").say(100, "m3", "claude-opus-5-6", obj{"output_tokens": 1, "server_tool_use": obj{"web_search_requests": 3},
		"iterations": []any{obj{"type": "advisor_message", "model": "claude-opus-5-6", "cache_creation_input_tokens": 40, "cache_read_input_tokens": 2}}}))
	same(t, "exit", k.run(t), 0)
	for _, want := range []string{"42 cache tokens of advisor turns are in no figure", "3 web searches are in no figure"} {
		if !strings.Contains(k.file(t, "checks.txt"), want) {
			t.Error(want, "\n", k.file(t, "checks.txt"))
		}
	}
}

// An agent's call that may have moved the pipeline is told; a copy of its lead's is not told again.
func TestAnAgentThatMayHaveMovedThePipeline(t *testing.T) {
	flag := func(p *tape, sec int) *tape {
		return p.run(sec, "touch _bmad-output/pipeline-paused.flag && make", "x", true)
	}
	for _, c := range []struct {
		name  string
		agent *tape
		exit  int
		said  bool
	}{
		{"its own", flag(&tape{}, 60), 1, true}, {"its lead's", flag(sprintTape("claude-opus-5-6"), 100).human(140, "sum up"), 0, false},
	} {
		k := newCorpus(t)
		k.lead(t, "s1", flag(sprintTape("claude-opus-5-6"), 100))
		k.agent(t, "s1", "a3", "", "", c.agent)
		same(t, c.name+": exit", k.run(t), c.exit)
		same(t, c.name+": said", strings.Contains(k.file(t, "checks.txt"), "made 0 calls that moved the pipeline and 1 that may have"), c.said)
	}
}

func TestAnAgentThatMovesThePipeline(t *testing.T) {
	k := newCorpus(t)
	fill(t, k, "claude-opus-5-6")
	k.agent(t, "s1", "a3", "", "", (&tape{}).run(60, engine+" snapshot update --set current_step_file architecture.md", "1 op(s) written to x", false))
	same(t, "exit", k.run(t), 1)
	if !strings.Contains(k.file(t, "checks.txt"), "WRONG: agent a3 of session s1 made 1 calls that moved the pipeline and 0 that may have") {
		t.Error(k.file(t, "checks.txt"))
	}
	k = newCorpus(t)
	fill(t, k, "claude-opus-5-6")
	k.state(t, record.StepChangesPath, `{"time":"2030-01-02T00:00:11Z","sprint":"12","from":"none","to":"requirements.md"}`+"\n")
	k.agent(t, "s1", "a3", "", "", (&tape{}).run(60, engine+" snapshot update --set current_step_file architecture.md", "1 op(s) written to x", false))
	same(t, "exit, when the project's record holds it", k.run(t), 0)
}

func TestWithoutTheHarnessDeclarationNothingIsRead(t *testing.T) {
	k := newCorpus(t)
	fill(t, k, "claude-opus-5-6")
	if err := os.Remove(filepath.Join(k.w.Root, originSchema)); err != nil {
		t.Fatal(err)
	}
	same(t, "exit", k.run(t), 2)
}

func TestAnOpeningThatOnlyAnAgentTellsOf(t *testing.T) {
	k := newCorpus(t)
	k.lead(t, "s1", sprintTape("claude-opus-5-6").run(100, engine+" gate arms --gate design --step design.md | grep x", "", false))
	k.agent(t, "s1", "a3", "", "", (&tape{}).run(110, "grep design-20300102T000140Z log", "", false))
	k.run(t)
	if text := k.file(t, "checks.txt"); !strings.Contains(text, "it did: an agent's file names its nonce") {
		t.Error(text)
	}
}

// A gate of the old program that has no row of its own is not taken for its neighbour.
func TestAnOldGateWithoutItsRow(t *testing.T) {
	const run, first, second = "bash scripts/ai-dlc/gate-run.sh ", "requirements-20300102T000020Z", "requirements-20300102T000040Z"
	k := newCorpus(t)
	k.state(t, record.GatelogMetricsPath, `{"v":1,"sprint":12,"gate":"requirements","ts":"2030-01-02T00:00:40Z","check":"1","verdict":"PASS"}`+"\n")
	gate := func(p *tape, sec int, nonce string) *tape {
		return p.run(sec, run+"arms --gate requirements --step requirements.md", "GATE-RUN requirements arms PASS nonce="+nonce, false).
			run(sec+10, run+"close --gate requirements --nonce "+nonce, "GATE-RUN requirements close PASS nonce="+nonce, false)
	}
	k.lead(t, "s1", gate(gate((&tape{}).run(0, engine+" snapshot update --init requirements.md 12", "2 op(s) written to x", false), 19, first), 39, second).human(100, "on"))
	same(t, "exit", k.run(t), 1)
	if text := k.file(t, "checks.txt"); strings.Count(text, "has no row in the gate metrics") != 1 || !strings.Contains(text, first+" of ") {
		t.Error(text)
	}
}

// What is there and cannot be read is named and ends the run with exit 1; what is not there is named.
func TestWhatCannotBeReadIsAnError(t *testing.T) {
	more := func(path func(base.World) string, text string) func(*testing.T, *corpus) {
		return func(t *testing.T, k *corpus) {
			file := path(projectWorld(k.w, options{project: k.project}))
			old, err := os.ReadFile(file)
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			k.put(t, file, string(old)+text)
		}
	}
	tail := func(p *tape) func(*testing.T, *corpus) {
		return func(t *testing.T, k *corpus) {
			k.put(t, filepath.Join(k.transcripts, "s1.jsonl"), string(sprintTape("claude-opus-5-6").bytes())+string(p.bytes()))
		}
	}
	text := func(s string) func(*testing.T, *corpus) {
		return func(t *testing.T, k *corpus) {
			k.put(t, filepath.Join(k.transcripts, "s1.jsonl"), string(sprintTape("claude-opus-5-6").bytes())+s)
		}
	}
	pause := func(at string) string { return "## " + at + " -- USER_PAUSE\n- Session: s1\n\n" }
	for _, c := range []struct {
		name   string
		change func(*testing.T, *corpus)
		exit   int
		want   string
	}{
		{"nothing", func(*testing.T, *corpus) {}, 0, "\nthe project holds no handoff log"},
		{"the kinds of record that have no time by design", text(`{"type":"summary","summary":"x","leafUuid":"u"}` + "\n" + `{"type":"file-history-snapshot","messageId":"m","snapshot":{"timestamp":"2030-01-02T00:00:01Z"}}` + "\n" +
			`{"type":"custom-title","customTitle":"x"}` + "\n" + `{"type":"ai-title","aiTitle":"x"}` + "\n" + `{"type":"last-prompt","lastPrompt":"x"}` + "\n" + `{"type":"permission-mode","permissionMode":"default"}` + "\n" +
			`{"type":"mode","mode":"normal"}` + "\n" + `{"type":"agent-name","agentName":"x"}` + "\n" + `{"type":"a-kind-to-come"}` + "\n"), 0, "\nstep changes read from"},
		{"the spawn ledger", more(record.SpawnLedgerPath, "x\n"), 1, "WRONG: 1 lines of the spawn ledger"},
		{"the gate metrics", more(record.GatelogMetricsPath, "x\n"), 1, "WRONG: 1 lines of the gate metrics"},
		{"no gate metrics", func(t *testing.T, k *corpus) {
			if err := os.Remove(record.GatelogMetricsPath(projectWorld(k.w, options{project: k.project}))); err != nil {
				t.Fatal(err)
			}
		}, 1, "WRONG: the project holds no gate metrics"},
		{"the step record", more(record.StepChangesPath, "x\n"), 1, "WRONG: 1 lines of the step record"},
		{"a time of the handoff log", more(record.HandoffLogPath, pause("soon")+pause("2030-01-02T00:00:31Z")), 1, "WRONG: 1 pauses of the handoff log"},
		{"a pause without its session", more(record.HandoffLogPath, "## 2030-01-02T00:00:31Z -- USER_PAUSE\n"), 1, "WRONG: 1 pauses of the handoff log"},
		{"the handoff log, read", more(record.HandoffLogPath, "## 2030-01-02T00:00:31Z -- OTHER\n"+pause("2030-01-02T00:00:31Z")), 0, "\nstep changes read from"},
		{"a line", text("{\"type\":\"user\"\n"), 1, "WRONG: 1 transcript lines are no record"},
		{"a time", text(`{"type":"user"}` + "\n"), 1, "WRONG: 1 transcript records have no time"},
		{"a token count", tail((&tape{}).say(95, "m9", "claude-opus-5-6", obj{"output_tokens": "x"})), 1, "WRONG: 1 message lines have a token count"},
		{"a command", tail((&tape{}).run(95, "echo "+strings.Repeat("$(", 70)+strings.Repeat(")", 70), "", false)), 1, "WRONG: 1 command lines could not be read"},
		{"an advisor's answer", tail((&tape{}).say(95, "m8", "claude-opus-5-6", nil, obj{"type": "server_tool_use", "id": "c", "name": "advisor"}, obj{"type": "advisor_tool_result", "tool_use_id": "c", "content": "x"})), 1, "WRONG: 1 answers of an advisor"},
		{"who an agent is", func(t *testing.T, k *corpus) {
			k.put(t, filepath.Join(k.transcripts, "s1", "subagents", "agent-a2.meta.json"), "x")
		}, 1, "WRONG: 1 files that say who an agent is"},
		{"a file of records without a time", func(t *testing.T, k *corpus) {
			k.put(t, filepath.Join(k.transcripts, "s2.jsonl"), `{"type":"assistant"}`+"\n")
		}, 1, "WRONG: 1 transcript records have no time"},
		{"a lifetime", tail((&tape{}).say(95, "m9", "claude-opus-5-6", obj{"cache_creation_input_tokens": 1000000})), 0, "at most 3.00 too high"},
	} {
		k := newCorpus(t)
		fill(t, k, "claude-opus-5-6")
		c.change(t, k)
		same(t, c.name+": exit", k.run(t), c.exit)
		if checks := "\n" + k.file(t, "checks.txt"); !strings.Contains(checks, c.want) {
			t.Errorf("%s: checks.txt does not say %q:\n%s", c.name, c.want, checks)
		}
	}
}

// A teammate's own file names no call: the result of the call that started it names the teammate.
func TestAnAgentThatOnlyItsCallNames(t *testing.T) {
	const opus = "claude-opus-5-6"
	spawned := func(p *tape, sec int, by, agent string) *tape {
		return p.row(sec, "user", obj{"message": obj{"content": []any{obj{"type": "tool_result", "tool_use_id": by, "content": "Spawned.\nagent_id: " + agent}}},
			"toolUseResult": obj{"status": "teammate_spawned", "agentId": agent, "agent_id": agent}})
	}
	mate := func(t *testing.T, k *corpus, id string, p *tape) {
		at := filepath.Join(k.transcripts, "s1", "subagents", "agent-"+id)
		k.put(t, at+".jsonl", string(p.bytes()))
		k.put(t, at+".meta.json", `{"agentType":"analyst","taskKind":"in_process_teammate","name":"helper"}`)
	}
	run := func(t *testing.T, lead *tape, mates ...string) *corpus {
		k := newCorpus(t)
		k.state(t, record.GatelogMetricsPath, "")
		k.lead(t, "s1", lead)
		for _, id := range mates {
			mate(t, k, id, (&tape{}).human(21, "look").use(25, "n1", "Agent", obj{"subagent_type": "dev"}).result(45, "n1", "ok", false).say(50, "x-"+id, opus, obj{"output_tokens": 1000000}))
		}
		k.agent(t, "s1", "a2", "n1", "dev", (&tape{}).human(26, "do").say(40, "y1", opus, obj{"output_tokens": 1000000}))
		k.run(t)
		return k
	}
	begin := func() *tape {
		return (&tape{}).human(0, "go").run(10, engine+" snapshot update --init requirements.md 12", "2 op(s) written to x", false)
	}
	steps := func(k *corpus) []string {
		return []string{k.cell(t, "roles.tsv", "spawns", "12", "pipeline", "requirements", "analyst"), k.cell(t, "roles.tsv", "spawns", "12", "pipeline", "requirements", "dev"),
			k.cell(t, "roles.tsv", "spawns", "12", "pipeline", "unknown", "analyst")}
	}
	const none = "no such cell"
	k := run(t, spawned(begin().use(20, "t1", "Agent", obj{"subagent_type": "analyst"}), 21, "t1", "helper-1").human(100, "on"), "helper-1")
	same(t, "named by its call, and the agent it started", steps(k), []string{"1", "1", none})
	if checks := k.file(t, "checks.txt"); !strings.Contains(checks, "2 dispatches in the spawn ledger, 1 with a transcript here") {
		t.Error(checks)
	}
	k = run(t, begin().use(20, "t1", "Agent", obj{"subagent_type": "analyst"}).result(21, "t1", "done", false).human(100, "on"), "helper-1")
	same(t, "named nowhere", steps(k), []string{none, none, "1"})
	k = run(t, spawned(begin().use(20, "m1", "SendMessage", obj{"to": "helper"}), 21, "m1", "helper-1").human(100, "on"), "helper-1")
	same(t, "named by a message to it", steps(k), []string{none, none, "1"})
	both := spawned(begin().use(20, "t1", "Agent", obj{"subagent_type": "analyst"}), 21, "t1", "helper-1").use(22, "m1", "SendMessage", obj{"to": "helper"})
	k = run(t, spawned(both, 23, "m1", "helper-1").human(100, "on"), "helper-1")
	same(t, "named by its call and by a message to it", steps(k), []string{"1", "1", none})
	k = run(t, begin().use(20, "t1", "Agent", obj{}).use(20, "b1", "Bash", obj{"command": "ls"}).row(21, "user", obj{"toolUseResult": obj{"agentId": "helper-1"}, "message": obj{"content": []any{
		obj{"type": "tool_result", "tool_use_id": "t1", "content": "x"}, obj{"type": "tool_result", "tool_use_id": "b1", "content": "x"}}}}).human(100, "on"), "helper-1")
	same(t, "a record of two results does not say whose the name is", steps(k), []string{none, none, "1"})
	twice := begin().use(20, "t1", "Agent", obj{}).use(20, "t2", "Agent", obj{})
	k = run(t, spawned(spawned(twice, 21, "t1", "helper-1"), 22, "t2", "helper-1").human(100, "on"), "helper-1")
	same(t, "named by two calls", steps(k), []string{none, none, "1"})
	if checks := k.file(t, "checks.txt"); !strings.Contains(checks, "agent helper-1 of session s1 is named by several calls") {
		t.Error(checks)
	}
}

// A close that was killed is no reason for exit 1 when a later commit closed the sprint.
func TestAKilledCloseAndTheCloseAfterIt(t *testing.T) {
	const subject = "chore(s12): finalize snapshot — sprint 12 closed"
	run := func(closed bool) (*corpus, int) {
		k := newCorpus(t)
		k.state(t, record.GatelogMetricsPath, "")
		p := (&tape{}).human(0, "go").run(10, engine+" snapshot update --init retro.md 12", "2 op(s) written to x", false).
			run(20, "scripts/ai-dlc/retro-close.sh finish 12 40 > /tmp/k.log 2>&1; echo EXIT=$?", "EXIT=143", false)
		if closed {
			p.run(300, "git add a b && git commit -m '"+subject+"' -m 'by x'; echo EXIT=$?; git log -2 --format='%h %s'; git status --short | head -5",
				"[main 0a1b2c3] "+subject+"\n 1 file changed, 2 insertions(+)\nEXIT=0\n0a1b2c3 "+subject+"\n1a1b2c3 docs", false)
		}
		k.lead(t, "s1", p.over(400))
		return k, k.run(t)
	}
	k, exit := run(true)
	same(t, "closed later: exit", exit, 0)
	if checks := k.file(t, "checks.txt"); !strings.Contains(checks, "a later call was seen to close that sprint") || strings.Contains(checks, "WRONG") {
		t.Error(checks)
	}
	k, exit = run(false)
	same(t, "never closed: exit", exit, 1)
	if checks := k.file(t, "checks.txt"); !strings.Contains(checks, "WRONG") {
		t.Error(checks)
	}
}
