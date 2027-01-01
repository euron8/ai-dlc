package hooks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
	"ai-dlc/internal/steer"
)

const agentTestTable = "\n## In-Flight Teammates\n| agent | role | deliverable | dispatched-at | status |\n|---|---|---|---|---|\n"

// agentFlightCase is one finished call, or one teammate that ended, and what is written and said.
type agentFlightCase struct {
	name     string
	in       map[string]any
	response any
	agent    string // the payload's agent id
	event    string // "" for PostToolUse
	files    map[string]string
	write    string // the snapshot operation; "" for none
	tell     string // a part of the feedback; "" for none
}

func agentFlightCases() []agentFlightCase {
	ledger, snap := agentTestState+"spawn-ledger.jsonl", agentTestState+record.SnapshotName
	row := func(more string) string {
		return agentTestLedgerRow("toolu_new", "x", "dev", "1/2 a", more)
	}
	async := map[string]any{"status": "async_launched", "agentId": "a1"}
	done := map[string]any{"status": "completed", "agentId": "a1"}
	brief := map[string]any{"prompt": "x\nDeliverable: out/x.md", "subagent_type": "qa"}
	bare := map[string]any{"prompt": "x", "subagent_type": "qa"}
	there := map[string]string{"out/x.md": "x"}
	table := func(rows string) map[string]string {
		return map[string]string{snap: agentTestSnapshot("a.md") + agentTestTable + rows, "out/x.md": "x"}
	}
	const at = "2030-01-01T00:00:00Z"
	const noTime = "gives no ledger time"
	add := "--row-add a1 toolu_new | dev | out/x.md | " + at + " | in-flight"
	update := `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"s","name":"Skill","input":{"skill":"ai-dlc-update"}}]}}` + "\n"
	return []agentFlightCase{
		{name: "in the background", in: brief, response: async, write: add},
		{name: "no agent id", in: brief, response: map[string]any{"status": "async_launched"}, write: strings.Replace(add, "a1 ", "", 1)},
		{name: "an agent id that fits no cell", in: brief, response: map[string]any{"status": "async_launched", "agentId": "a|1"}, write: strings.Replace(add, "a1 ", "", 1)},
		{name: "a role with a bar", in: brief, response: async, files: map[string]string{ledger: strings.Replace(row(""), `"role":"dev"`, `"role":"|"`, 1)}, write: strings.Replace(add, "dev", "qa", 1)},
		{name: "no role", in: map[string]any{"prompt": "Deliverable: out/x.md"}, response: async, files: map[string]string{ledger: strings.Replace(row(""), `"role":"dev"`, `"role":""`, 1)}, write: strings.Replace(add, "dev", "unknown", 1)},
		{name: "in the foreground", in: brief, response: done, files: there, write: strings.Replace(add, "in-flight", "delivered-reachable", 1)},
		{name: "in the foreground and no file", in: brief, response: done},
		{name: "in the foreground and an empty file", in: brief, response: done, files: map[string]string{"out/x.md": ""}},
		{name: "in the foreground and no path", in: bare, response: done},
		{name: "a status with a line end", in: brief, response: map[string]any{"status": "async_launched\n", "agentId": "a1"}, write: add},
		{name: "a failed call", in: brief, response: map[string]any{"status": "error"}},
		{name: "an answer that is text", in: brief, response: "async_launched"},
		{name: "by a teammate", in: brief, response: async, agent: "a9"},
		{name: "no ledger", in: brief, response: async, files: map[string]string{ledger: "-"}},
		{name: "no row", in: brief, response: async, files: map[string]string{ledger: strings.Replace(row(""), "toolu_new", "toolu_old", 1)}},
		{name: "two rows", in: brief, response: async, files: map[string]string{ledger: row("") + row("")}},
		// A ledger line that is damaged, or whose time is none the resolver takes: no row, and the lead is told each time. The
		// script the check replaces writes a row for each of them with one line; no writer of the ledger makes such a line.
		{name: "a line cut short", in: brief, response: async, files: map[string]string{ledger: strings.Replace(row(""), "}\n", "\n", 1)}, tell: noTime},
		{name: "a line cut short and a whole one", in: brief, response: async, files: map[string]string{ledger: strings.Replace(row(""), "}\n", "\n", 1) + row("")}, tell: noTime},
		{name: "text behind the object", in: brief, response: async, files: map[string]string{ledger: strings.Replace(row(""), "}\n", "} x\n", 1)}, tell: noTime},
		{name: "a byte order mark", in: brief, response: async, files: map[string]string{ledger: "\ufeff" + row("")}, tell: noTime},
		{name: "a bad byte", in: brief, response: async, files: map[string]string{ledger: row(",\"x\":\"\xff\"")}, tell: noTime},
		{name: "two times", in: brief, response: async, files: map[string]string{ledger: row(`,"ts":"2031-01-01T00:00:00Z"`)}, tell: noTime},
		{name: "a day no month has", in: brief, response: async, files: map[string]string{ledger: strings.Replace(row(""), at, "2029-02-30T00:00:00Z", 1)}, tell: noTime},
		{name: "a time before 1970", in: brief, response: async, files: map[string]string{ledger: strings.Replace(row(""), at, "1969-01-01T00:00:00Z", 1)}, tell: noTime},
		{name: "text behind the time", in: brief, response: async, files: map[string]string{ledger: strings.Replace(row(""), at, at+"x", 1)}, tell: noTime},
		{name: "no snapshot", in: brief, response: async, files: map[string]string{snap: "-"}},
		{name: "a lead that writes its rows", in: brief, response: async, files: map[string]string{agentStepsDir[1:] + agentProceduresDoc: "x\n"}},
		{name: "in an update", in: brief, response: async, files: map[string]string{"lead.jsonl": update}},
		{name: "in a run, an update named behind a bad byte", in: brief, response: async, files: map[string]string{"lead.jsonl": "\xff" + update}, write: add},
		{name: "a mark's file", in: bare, response: async, files: map[string]string{ledger: row(`,"mark_file":"'out/x.md'"`)}, write: add},
		{name: "a mark's file with a bar", in: bare, response: async, files: map[string]string{ledger: row(`,"mark_file":"a|b"`)}, tell: "| dev | <deliverable path> |"},
		{name: "a placeholder", in: map[string]any{"prompt": "Deliverable: <out/x.md>"}, response: async, tell: "carries no `Deliverable: <path>` line"},
		{name: "a path with an apostrophe", in: map[string]any{"prompt": "Deliverable: out/it's.md", "subagent_type": "qa"}, response: async, files: map[string]string{ledger: strings.Replace(row(""), at, "x", 1)}, tell: `| out/it'\''s.md |`},
		{name: "no path", in: bare, response: async, tell: "do NOT re-dispatch it"},
		{name: "a row that is there", in: brief, response: async, files: table("| a1 toolu_new | dev | out/x.md | " + at + " | in-flight |\n")},
		{name: "a row that is delivered now", in: brief, response: done, files: table("| a1 toolu_new | dev | out/x.md | " + at + " | in-flight |\n"), write: "--row-status a1 delivered-reachable"},

		{name: "an end with its file", event: evSub, agent: "a1", files: table("| a1 toolu_new | dev | `out/x.md` | " + at + " | in-flight |\n"), write: "--row-status a1 delivered-reachable"},
		{name: "an end without it", event: evSub, agent: "a1", files: table("| a1 toolu_new | dev | out/y.md | " + at + " | in-flight |\n")},
		{name: "another agent's end", event: evSub, agent: "a2", files: table("| a1 toolu_new | dev | out/x.md | " + at + " | in-flight |\n")},
		{name: "an end that is known", event: evSub, agent: "a1", files: table("| a1 toolu_new | dev | out/x.md | " + at + " | stopped |\n")},
		{name: "an end in an update", event: evSub, agent: "a1", files: agentTestTreeOf(table("| a1 toolu_new | dev | out/x.md | "+at+" | in-flight |\n"), "lead.jsonl", update)},
		{name: "no agent", event: evSub},
	}
}

func agentTestTreeOf(files map[string]string, name, text string) map[string]string {
	files[name] = text
	return files
}

// agentFlightTree is a project with one row in its ledger, for the call under test.
func agentFlightTree() map[string]string {
	files := agentTestTree()
	files[agentTestState+"spawn-ledger.jsonl"] = agentTestLedgerRow("toolu_new", "x", "dev", "1/2 a", "")
	return files
}

func (c agentFlightCase) payload(t *testing.T, root string) Payload {
	event := c.event
	if event == "" {
		event = evPost
	}
	fields := map[string]any{"hook_event_name": event, "transcript_path": filepath.Join(root, "lead.jsonl"), "session_id": "s1", "agent_id": c.agent}
	if event == evPost {
		fields["tool_name"], fields["tool_use_id"], fields["tool_input"], fields["tool_response"] = "Agent", "toolu_new", c.in, c.response
	}
	return agentTestPayload(t, fields)
}

func agentFlightRun(w base.World, p Payload) Answer {
	if p.Event == evSub {
		return agentFlightStopRow(w, p)
	}
	return agentFlightLaunchRow(w, p)
}

func TestAgentFlight(t *testing.T) {
	shared, _ := basetest.World(t, basetest.Installed())
	for _, c := range agentFlightCases() {
		t.Run(c.name, func(t *testing.T) {
			w := agentTestOwn(t, shared)
			agentTestPlant(t, w.Root, agentFlightTree(), c.files)
			var wrote []string
			basetest.Stub(t, record.SnapshotUpdateVerb, func(in base.World, args []string) base.Result {
				if in.Env(steer.SessionEnv) != "s1" {
					t.Errorf("the writer runs as session %q", in.Env(steer.SessionEnv))
				}
				wrote = append(wrote, strings.Join(args, " "))
				return base.Result{}
			})
			got := agentFlightRun(w, c.payload(t, w.Root))
			if s := strings.Join(wrote, "; "); s != c.write {
				t.Errorf("wrote %q, want %q", s, c.write)
			}
			if (c.tell == "") != (got.Feedback == "") || !strings.Contains(got.Feedback, c.tell) || got.Message != "" || got.Context != "" || got.Deny != "" {
				t.Errorf("said %+v, want %q", got, c.tell)
			}
		})
	}
}

// The time that a damaged transcript of the lead still holds writes no row: a dispatch without a ledger row gets none.
func TestAgentFlightDamagedLead(t *testing.T) {
	shared, control := basetest.World(t, basetest.Installed())
	home := t.TempDir()
	control.SetEnv("HOME", home)
	const line = `{"type":"assistant","timestamp":"2030-01-01T00:00:00.5Z","message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_new","name":"Agent","input":{"prompt":"go`
	c := agentFlightCase{in: map[string]any{"prompt": "x\nDeliverable: out/x.md"}, response: map[string]any{"status": "async_launched", "agentId": "a1"}}
	w := agentTestOwn(t, shared)
	for _, row := range []bool{true, false} {
		tree := agentFlightTree()
		if !row {
			tree[agentTestState+"spawn-ledger.jsonl"] = agentTestLedgerRow("toolu_old", "x", "dev", "1/2 a", "")
		}
		agentTestPlant(t, w.Root, tree)
		lead := filepath.Join(home, ".claude", "projects", record.TranscriptSlug(w.Root), "s1.jsonl")
		agentTestPlant(t, "/", map[string]string{lead: line + "\n", record.TranscriptSubagentMetaPath(lead, "a1"): `{"toolUseId":"toolu_new"}`})
		if d := round.WaitDispatchTime(agentFlightWorld(w, Payload{SessionID: "s1"}), "toolu_new", ""); !row && d.DamagedTS != "2030-01-01T00:00:00Z" {
			t.Fatalf("the line gives no time: %+v", d)
		}
		wrote := 0
		basetest.Stub(t, record.SnapshotUpdateVerb, func(base.World, []string) base.Result {
			wrote++
			return base.Result{}
		})
		if got := agentFlightRun(w, c.payload(t, w.Root)); (wrote == 1) != row || got.Feedback != "" || got.Message != "" {
			t.Errorf("a ledger row %v: %d written, said %+v", row, wrote, got)
		}
	}
}

// A refused write gives the lead the operation that will work: a row that is there with other cells is replaced.
func TestAgentFlightRefused(t *testing.T) {
	shared, _ := basetest.World(t, basetest.Installed())
	for word, want := range map[string]string{
		record.SnapshotRefusedLock:      "--row-add 'a1 toolu_new | dev | out/x.md | 2030-01-01T00:00:00Z | in-flight'",
		record.SnapshotRefusedRowExists: "--row-replace <agent: the first word of the existing row> 'a1 toolu_new | dev | out/x.md | 2030-01-01T00:00:00Z | in-flight'",
	} {
		w := agentTestOwn(t, shared)
		c := agentFlightCases()[0]
		agentTestPlant(t, w.Root, agentFlightTree())
		basetest.Stub(t, record.SnapshotUpdateVerb, func(in base.World, _ []string) base.Result {
			_, _ = in.Stderr.Write([]byte("one\ntwo\nthree\nfour\n"))
			return base.Result{Exit: 1, Values: map[string]string{record.SnapshotRefusedKey: word}}
		})
		got := agentFlightRun(w, c.payload(t, w.Root)).Feedback
		if !strings.HasSuffix(got, want) || !strings.Contains(got, "`scripts/ai-dlc/go/ai-dlc snapshot update --row-add` was refused: one two three\n") || strings.Contains(got, "could not be told") {
			t.Errorf("%s: %s", word, got)
		}
	}
}

// With no time the row carries `-`, and the operation that is printed is taken as it stands: the row is in flight.
func TestAgentFlightNoTime(t *testing.T) {
	shared, _ := basetest.World(t, basetest.Installed())
	w := agentTestOwn(t, shared)
	tree := agentFlightTree()
	ledger := agentTestState + "spawn-ledger.jsonl"
	tree[ledger] = strings.Replace(tree[ledger], "}\n", "\n", 1)
	tree[agentTestState+record.SnapshotName] = agentTestSnapshot("a.md") + agentTestTable
	agentTestPlant(t, w.Root, tree)
	const row = "a1 toolu_new | qa | out/x.md | - | in-flight"
	got := agentFlightRun(w, agentFlightCases()[0].payload(t, w.Root)).Feedback
	if !strings.HasSuffix(got, "--row-add '"+row+"'") || !strings.Contains(got, "\nThe `-` in the row stands for a dispatch time that could not be told.\n") {
		t.Fatalf("said %s", got)
	}
	if res := base.Call(w, record.SnapshotUpdateVerb, "--row-add", row); res.Exit != 0 {
		t.Fatalf("exit %d %s%s", res.Exit, res.Printed, res.PrintedErr)
	}
	data, err := os.ReadFile(filepath.Join(w.Root, agentTestState+record.SnapshotName))
	if err != nil || len(record.InflightParse(data).InFlightRows()) != 1 || !strings.Contains(string(data), "| "+row+" |") {
		t.Errorf("want the row in flight: %v\n%s", err, data)
	}
}

// What cannot be read: a launch is told of, a teammate's end never answers.
func TestAgentFlightUnread(t *testing.T) {
	shared, _ := basetest.World(t, basetest.Installed())
	brief := agentFlightCases()[0]
	brief.in = map[string]any{"prompt": "Deliverable: out/x.md\nBrief: " + agentTestState + "planning-artifacts/b.md"}
	table := map[string]string{agentTestState + record.SnapshotName: agentTestSnapshot("a.md") + agentTestTable + "| a1 | dev | out/x.md | t | in-flight |\n",
		"out/x.md": "x", agentTestState + "planning-artifacts/b.md": "x\n"}
	for _, k := range []struct{ file, say, tell string }{
		{agentProceduresDoc, "could not be judged", ""},
		{"spawn-ledger.jsonl", "could not be judged", ""},
		{"b.md", "", "the brief its prompt names could not be read"},
		{record.SnapshotName, "", "the snapshot could not be read"},
	} {
		w := agentTestOwn(t, shared)
		agentTestPlant(t, w.Root, agentFlightTree(), table)
		w.FS = agentTestFS{w.FS, []string{k.file}}
		basetest.Stub(t, record.SnapshotUpdateVerb, func(base.World, []string) base.Result {
			t.Errorf("%s: a row is written", k.file)
			return base.Result{}
		})
		got := agentFlightRun(w, brief.payload(t, w.Root))
		if (k.say == "") != (got.Message == "") || !strings.Contains(got.Message, k.say) || (k.tell == "") != (got.Feedback == "") || !strings.Contains(got.Feedback, k.tell) {
			t.Errorf("%s: %+v", k.file, got)
		}
		if k.file == agentProceduresDoc || k.file == record.SnapshotName {
			stop := agentFlightCase{event: evSub, agent: "a1"}
			if got := agentFlightRun(w, stop.payload(t, w.Root)); got.Message+got.Feedback+got.Context+got.Deny != "" {
				t.Errorf("%s: the end answers %+v", k.file, got)
			}
		}
	}
}

// A launch is judged on the event after the call only.
func TestAgentFlightEvent(t *testing.T) {
	w, _ := basetest.World(t, basetest.Installed())
	agentTestPlant(t, w.Root, agentFlightTree())
	basetest.Stub(t, record.SnapshotUpdateVerb, func(base.World, []string) base.Result {
		t.Error("a row is written")
		return base.Result{}
	})
	p := agentFlightCases()[0].payload(t, w.Root)
	p.Event = evPre
	if got := agentFlightLaunchRow(w, p); got.Message+got.Feedback != "" {
		t.Errorf("got %+v", got)
	}
}

func TestAgentLockTenths(t *testing.T) {
	now := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, k := range []struct {
		set  string
		left time.Duration
		want string
	}{
		{"", time.Hour, "450"}, {"", 12 * time.Second, "100"}, {"", time.Second, "0"}, {"30", time.Hour, "30"},
		{"900", 12 * time.Second, "100"}, {"x", time.Hour, "450"}, {"99999999999999999999", time.Hour, "450"},
	} {
		if got := agentLockTenths(k.set, now, now.Add(k.left)); got != k.want {
			t.Errorf("%q with %s left: %s, want %s", k.set, k.left, got, k.want)
		}
	}
}

// The writer waits no longer for the lock than the check has time.
func TestAgentFlightLockWait(t *testing.T) {
	w, _ := basetest.World(t, basetest.Installed())
	agentTestPlant(t, w.Root, agentFlightTree())
	var got string
	basetest.Stub(t, record.SnapshotUpdateVerb, func(in base.World, _ []string) base.Result {
		got = in.Env(record.SnapshotLockTenthsEnv)
		return base.Result{}
	})
	p := agentFlightCases()[0].payload(t, w.Root)
	p.Deadline = w.Now().Add(7 * time.Second)
	agentFlightRun(w, p)
	if got != "50" {
		t.Errorf("the writer waits %q tenths, want 50", got)
	}
	if _, err := os.Stat(filepath.Join(w.Root, agentTestState+record.SnapshotName)); err != nil {
		t.Error(err)
	}
}

// The advice names both commands whole, so either can be pasted at the project's root.
func TestAgentFlightAdviceNamesTheCommand(t *testing.T) {
	text := agentFlightAdvice(agentFlight{Use: "u1"}, "why", false)
	for _, want := range []string{
		"into your next `scripts/ai-dlc/go/ai-dlc snapshot update` call",
		"\n  scripts/ai-dlc/go/ai-dlc snapshot update --row-add ",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in %s", want, text)
		}
	}
}

// A row that is set to delivered by the real writer. A check that could not judge the write is told as context, which
// blocks nothing; a check that refuses it is feedback, which does; a teammate's end never answers.
func TestAgentFlightNotJudged(t *testing.T) {
	shared, _ := basetest.World(t, basetest.Installed())
	basetest.Stub(t, "check held-stories", func(base.World, []string) base.Result { return base.Result{} })
	basetest.Stub(t, "check artifact-budget", func(base.World, []string) base.Result {
		return base.Result{Values: map[string]string{"tokens": "1", "budget": "100000", "ceiling": "200000", "bytes_per_token": "4"}}
	})
	cases := map[string]agentFlightCase{}
	for _, c := range agentFlightCases() {
		cases[c.name] = c
	}
	for _, name := range []string{"a row that is delivered now", "an end with its file"} {
		for _, exit := range []int{0, 1, 2} {
			c, asked := cases[name], 0
			basetest.Stub(t, "check snapshot-conservation", func(w base.World, _ []string) base.Result {
				asked++
				_, _ = w.Stderr.Write([]byte("the check's own words\n"))
				return base.Result{Exit: exit}
			})
			w := agentTestOwn(t, shared)
			agentTestPlant(t, w.Root, agentFlightTree(), c.files)
			got := agentFlightRun(w, c.payload(t, w.Root))
			data, err := os.ReadFile(filepath.Join(w.Root, agentTestState+record.SnapshotName))
			if err != nil || asked != 1 || strings.Contains(string(data), "| delivered-reachable |") != (exit != 1) {
				t.Fatalf("%s, %d: %v, asked %d times\n%s", name, exit, err, asked, data)
			}
			told, launch := "the check's own words", c.event == ""
			context, feedback := launch && exit == 2, launch && exit == 1
			if strings.Contains(got.Context, told) != context || strings.Contains(got.Context, "NOT JUDGED by the conservation check (exit 2)") != context || (got.Context != "") != context ||
				strings.Contains(got.Feedback, told) != feedback || (got.Feedback != "") != feedback || got.Message+got.Deny != "" {
				t.Errorf("%s, %d: %+v", name, exit, got)
			}
			if !launch || exit == 0 {
				continue
			}
			// As the harness is given it: context alone carries no decision, and the refusal blocks.
			total := frameTotal{Event: evPost}
			if context {
				total.Context = []string{got.Context}
			} else {
				total.Feedback = []string{got.Feedback}
			}
			printed, _ := frameRender(total)
			o := frameObjectOf(t, printed)
			if _, decides := o["decision"]; decides == context {
				t.Errorf("%d: a decision is given %v: %s", exit, decides, printed)
			}
			if spec := frameSpecificOf(o); context && (spec["additionalContext"] != got.Context || !strings.HasPrefix(got.Context, "The row was written")) {
				t.Errorf("the context is given as %s", printed)
			}
		}
	}
}
