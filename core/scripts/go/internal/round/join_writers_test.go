package round

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// The rounds below are written with these marks: $S the sprint slot and $R the repair directory in the write
// ledger's spelling, $O the state directory and $T the directory of the session's files, both on disk.
const joinWrTestSprint = "7"

// joinWrTestAt is a minute of the hour every round here is in; the window is minutes 10 to 50.
func joinWrTestAt(minute int) string { return fmt.Sprintf("2030-01-02T03:%02d:00Z", minute) }

// joinWrTestRow is a write row with no evidence; joinWrTestSeen is one that names a tool use of session s.
func joinWrTestRow(agent, file string, minute int) string {
	return fmt.Sprintf(`{"kind":"artifact-write","ts":"%s","path":"%s","agent_id":"%s"}`, joinWrTestAt(minute), file, agent)
}

func joinWrTestSeen(agent, file string, minute int, use string, own bool) string {
	return fmt.Sprintf(`{"kind":"artifact-write","ts":"%s","path":"%s","agent_id":"%s","session":"s","tool_use_id":"%s","transcript_path":"$T/s.jsonl","agent_transcript":%v}`,
		joinWrTestAt(minute), file, agent, use, own)
}

func joinWrTestStop(agent, use string) string {
	return fmt.Sprintf(`{"agent_id":"%s","tool_use_id":"%s"}`, agent, use)
}

func joinWrTestSpawn(use, parent string) string {
	return fmt.Sprintf(`{"tool_use_id":"%s","parent_agent_id":"%s"}`, use, parent)
}

func joinWrTestUse(id, tool, file string) string {
	return fmt.Sprintf(`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"%s","name":"%s","input":{"file_path":"%s"}}]}}`, id, tool, file)
}

// joinWrTestRound is one round. Parts is the tokens each part cites.
type joinWrTestRound struct {
	Name     string
	Writes   []string
	Parts    map[string][]string
	Reruns   []string
	Stopped  []string
	Spawned  []string
	Files    map[string]string // other files, by path
	Edits    map[string][]string
	Refused  []string // the start of each refusal, or a "*" and a part of it, in order
	Fault    string   // a part of it
	Writers  int
	Nested   []string
	Alias    []string
	Rerun    []string
	NoLane   string
	Tail     string
	Before   int  // refusals ahead of the parts' own; checked when not 0
	Unfolded bool // the ledgers of dispatches are not written
}

// joinWrTestBench runs rounds on one World.
type joinWrTestBench struct {
	t     *testing.T
	w     base.World
	marks *strings.Replacer
	made  []string
}

func joinWrTestNew(t *testing.T) *joinWrTestBench {
	t.Helper()
	w, _ := basetest.World(t)
	slot := record.OutputName + "/planning-artifacts/s" + joinWrTestSprint
	return &joinWrTestBench{t: t, w: w, marks: strings.NewReplacer("$S", slot, "$R", slot+"/shards/stories-repair-p1",
		"$O", record.OutputDir(w), "$T", filepath.Join(w.Root, "sessions"))}
}

func (b *joinWrTestBench) write(path, text string) {
	b.t.Helper()
	path = b.marks.Replace(path)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		b.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(b.marks.Replace(text)), 0o644); err != nil {
		b.t.Fatal(err)
	}
	b.made = append(b.made, path)
}

func (b *joinWrTestBench) in(r joinWrTestRound) joinWrIn {
	in := joinWrIn{Mode: joinWrFiles, Sprint: joinWrTestSprint, Path: b.marks.Replace("$S"), Repair: "stories-repair-p1",
		RepairDir: b.marks.Replace("$O/planning-artifacts/s" + joinWrTestSprint + "/shards/stories-repair-p1"),
		Since:     joinWrTestAt(10), Until: joinWrTestAt(50), Reruns: r.Reruns, Edits: map[string][]string{}}
	var names []string
	for n := range r.Parts {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		in.Parts = append(in.Parts, joinFile{Name: n})
		c := joinWrPartCites{Part: n}
		for _, tok := range r.Parts[n] {
			c.Tokens = append(c.Tokens, b.marks.Replace(tok))
		}
		in.Cites = append(in.Cites, c)
		in.Edits[n] = r.Edits[n]
	}
	return in
}

// set puts the round's ledgers and files on disk, and nothing of an earlier round's.
func (b *joinWrTestBench) set(r joinWrTestRound) {
	b.t.Helper()
	for _, p := range b.made {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			b.t.Fatal(err)
		}
	}
	b.made = nil
	lines := func(l []string) string { return strings.Join(append(slices.Clone(l), ""), "\n") }
	b.write(record.ArtifactLedgerPath(b.w), lines(r.Writes))
	if !r.Unfolded {
		b.write(record.SpawnStoppedPath(b.w), lines(r.Stopped))
		b.write(record.SpawnLedgerPath(b.w), lines(r.Spawned))
	}
	for p, text := range r.Files {
		b.write(p, text)
	}
}

func (b *joinWrTestBench) check(r joinWrTestRound, in joinWrIn) {
	b.t.Helper()
	got := joinWrJudge(b.w, in)
	if got.Fault != "" || r.Fault != "" {
		if want := b.marks.Replace(r.Fault); r.Fault == "" || !strings.Contains(got.Fault, want) {
			b.t.Errorf("%s: fault %q, want %q", r.Name, got.Fault, want)
		}
		return
	}
	ok := len(got.Refusals) == len(r.Refused)
	for i := 0; ok && i < len(r.Refused); i++ {
		want := b.marks.Replace(r.Refused[i])
		if part, some := strings.CutPrefix(want, "*"); some {
			ok = strings.Contains(got.Refusals[i], part)
		} else {
			ok = strings.HasPrefix(got.Refusals[i], want)
		}
	}
	if !ok {
		b.t.Errorf("%s: refusals\n got %s\nwant %s", r.Name, strings.Join(got.Refusals, "\n     "), b.marks.Replace(strings.Join(r.Refused, "\n     ")))
	}
	if len(r.Refused) == 0 && got.Writers != r.Writers {
		b.t.Errorf("%s: %d writers, want %d", r.Name, got.Writers, r.Writers)
	}
	for _, l := range []struct {
		what      string
		got, want []string
	}{{"nested", got.NestLines, r.Nested}, {"alias", got.AliasLines, r.Alias}, {"re-run", got.RerunLines, r.Rerun}} {
		if want := strings.Split(b.marks.Replace(strings.Join(l.want, "\n")), "\n"); l.want != nil && !reflect.DeepEqual(l.got, want) || l.want == nil && len(r.Refused) == 0 && len(l.got) > 0 {
			b.t.Errorf("%s: %s lines\n got %q\nwant %q", r.Name, l.what, l.got, want)
		}
	}
	if !strings.HasPrefix(got.NoLane, b.marks.Replace(r.NoLane)) || r.NoLane == "" && got.NoLane != "" && len(r.Refused) == 0 {
		b.t.Errorf("%s: %q, want %q", r.Name, got.NoLane, r.NoLane)
	}
	if tail := got.Tail(len(in.Reruns) > 0); len(r.Refused) == 0 && tail != r.Tail {
		b.t.Errorf("%s: tail %q, want %q", r.Name, tail, r.Tail)
	}
	if r.Before > 0 && got.BeforeParts != r.Before {
		b.t.Errorf("%s: %d refusals before the parts', want %d", r.Name, got.BeforeParts, r.Before)
	}
}

func joinWrTestRun(t *testing.T, rounds []joinWrTestRound) {
	t.Helper()
	b := joinWrTestNew(t)
	for _, r := range rounds {
		b.set(r)
		b.check(r, b.in(r))
	}
}

// Must-not 1-3.
func TestJoinWrCoverage(t *testing.T) { joinWrTestRun(t, joinWrTestCoverage) }

var (
	joinWrTestTwoParts = map[string][]string{"1.md": {"$S/a.md"}, "2.md": {"b.md"}}
	joinWrTestCoverage = []joinWrTestRound{
		{Name: "two parts, two writers", Writers: 2, Parts: joinWrTestTwoParts,
			Writes: []string{joinWrTestRow("A", "$S/a.md", 10), joinWrTestRow("B", "$S/b.md", 50), joinWrTestRow("A", "$R/1.md", 20), joinWrTestRow("X", "$S/rounds/r.return", 20)}},
		{Name: "no ledger of dispatches", Writers: 2, Unfolded: true, Parts: joinWrTestTwoParts,
			Writes: []string{joinWrTestRow("A", "$S/a.md", 10), joinWrTestRow("B", "$S/b.md", 50)}},
		{Name: "a file with two writers", Parts: joinWrTestTwoParts, Before: 1,
			Writes: []string{joinWrTestRow("A", "$S/a.md", 11), joinWrTestRow("B", "$S/b.md", 12), joinWrTestRow("B", "$S/a.md", 13)},
			Refused: []string{"$S/a.md was written by more than one agent in the window: A, B; not folded as a nested writer: A (no row for A in $O/subagent-context.jsonl); B (no row for B in $O/subagent-context.jsonl)",
				"1.md cites files written by more than one agent (A B); a shard record covers one writer's files"}},
		{Name: "the second writer is the lead", Writers: 2, Parts: joinWrTestTwoParts,
			Writes: []string{joinWrTestRow("A", "$S/a.md", 11), joinWrTestRow("B", "$S/b.md", 12), joinWrTestRow("", "$S/a.md", 13), joinWrTestRow("", "$S/c.md", 13)}},
		{Name: "the second write is before the window", Writers: 2, Parts: joinWrTestTwoParts,
			Writes: []string{joinWrTestRow("A", "$S/a.md", 11), joinWrTestRow("B", "$S/b.md", 12), joinWrTestRow("B", "$S/a.md", 9)}},
		{Name: "the lead's write is no evidence", Parts: joinWrTestTwoParts,
			Writes:  []string{joinWrTestRow("", "$S/a.md", 11), joinWrTestRow("B", "$S/b.md", 12)},
			Refused: []string{"1.md cites $S/a.md, which no dispatched agent wrote under $S in the window -- the file was written through Bash or another tool that reaches no Edit matcher, or it was never written; re-dispatch"}},
		{Name: "a written file nobody cites", Parts: map[string][]string{"1.md": {"a.md"}, "2.md": nil},
			Writes:  []string{joinWrTestRow("A", "$S/a.md", 11), joinWrTestRow("B", "$S/b.md", 12)},
			Refused: []string{"$S/b.md was written in the window by B and is cited by no shard record -- a missing shard"}},
		{Name: "a file two parts cite", Parts: map[string][]string{"1.md": {"a.md"}, "2.md": {"$S/a.md"}},
			Writes:  []string{joinWrTestRow("A", "$S/a.md", 11)},
			Refused: []string{"$S/a.md is cited by more than one shard record (1.md 2.md); one file belongs to one shard"}},
		{Name: "one part over two writers", Parts: map[string][]string{"1.md": {"b.md", "a.md"}},
			Writes:  []string{joinWrTestRow("A", "$S/a.md", 11), joinWrTestRow("B", "$S/b.md", 12)},
			Refused: []string{"1.md cites files written by more than one agent (B A); a shard record covers one writer's files"}},
		{Name: "one part over two files of one writer", Writers: 1, Parts: map[string][]string{"1.md": {"a.md", "b.md"}},
			Writes: []string{joinWrTestRow("A", "$S/a.md", 11), joinWrTestRow("A", "$S/b.md", 12)}},
		{Name: "a token of two files", Parts: map[string][]string{"1.md": {"x.md", "u/x.md", "v/x.md"}},
			Writes:  []string{joinWrTestRow("A", "$S/u/x.md", 11), joinWrTestRow("A", "$S/v/x.md", 12)},
			Refused: []string{"1.md cites x.md, which matches more than one written file ($S/u/x.md $S/v/x.md); cite the path, not the basename"}},
		{Name: "a token that ends a name without a slash", Parts: map[string][]string{"1.md": {"x.md", "ax.md"}},
			Writes:  []string{joinWrTestRow("A", "$S/ax.md", 11)},
			Refused: []string{"1.md cites x.md, which no dispatched agent wrote"}},
		{Name: "a token in other letters", Parts: map[string][]string{"1.md": {"a.md", "A.md"}},
			Writes:  []string{joinWrTestRow("A", "$S/a.md", 11)},
			Refused: []string{"1.md cites A.md, which no dispatched agent wrote"}},
		{Name: "a write before the window and one after", Parts: map[string][]string{"1.md": {"a.md", "b.md"}},
			Writes: []string{joinWrTestRow("B", "$S/b.md", 12), joinWrTestRow("A", "$S/a.md", 3), joinWrTestRow("C", "$S/a.md", 5), joinWrTestRow("D", "$S/a.md", 55), joinWrTestRow("E", "$S/a.md", 52)},
			Refused: []string{"1.md cites a.md, which no dispatched agent wrote under $S in the window -- the ledger's last write of $S/a.md was at " + joinWrTestAt(5) + " by C, before --since " + joinWrTestAt(10) +
				": the part cites an edit it did not make in this window; rewrite the part record through a re-dispatch writing with Write, an entry whose fix was already in place taking `edit: n/a`, then run `scripts/ai-dlc/go/ai-dlc round join <the arguments of this round's join>` with the same --since and a new --until, or re-dispatch that shard if the edit is still owed; also the ledger's first write of $S/a.md after the window was at " +
				joinWrTestAt(52) + " by E, after --until " + joinWrTestAt(50) + ": take a new --until after the shard reports and re-run `scripts/ai-dlc/go/" + "ai-dlc round join <the arguments of this round's join>`"}},
		{Name: "a list among the rows", Parts: joinWrTestTwoParts, Fault: "does not parse as JSON lines",
			Writes: []string{joinWrTestRow("A", "$S/a.md", 11), joinWrTestRow("B", "$S/b.md", 12), `["x"]`}},
		{Name: "a cut row", Parts: joinWrTestTwoParts, Fault: "does not parse as JSON lines",
			Writes: []string{joinWrTestRow("A", "$S/a.md", 11), joinWrTestRow("B", "$S/b.md", 12), `{"kind":"artif`}},
		{Name: "a path that is no text", Parts: joinWrTestTwoParts, Fault: "whose path is not readable text",
			Writes: []string{`{"kind":"artifact-write","ts":"` + joinWrTestAt(20) + `","path":7,"agent_id":"A"}`}},
		{Name: "a path that climbs", Parts: joinWrTestTwoParts, Fault: "cannot be told",
			Writes: []string{joinWrTestRow("A", "$S/u/../a.md", 11)}},
		{Name: "a blank in an agent", Parts: joinWrTestTwoParts, Fault: "whose agent_id is not one plain id",
			Writes: []string{joinWrTestRow("A B", "$S/a.md", 11)}},
		{Name: "a numeric agent", Parts: joinWrTestTwoParts, Fault: "whose agent_id is not one plain id",
			Writes: []string{`{"kind":"artifact-write","ts":"` + joinWrTestAt(20) + `","path":"$S/a.md","agent_id":7}`}},
		{Name: "odd rows about something else", Writers: 2, Parts: joinWrTestTwoParts,
			Writes: []string{joinWrTestRow("A", "$S/a.md", 10), joinWrTestRow("B", "$S/b.md", 50), joinWrTestRow("A B", "$S0/a.md", 11), joinWrTestRow("A", "$S0/../a.md", 11), `{"kind":"content-seal","ts":"2030-01-02T03:11:00Z","path":"$S/a.md","actor":"program:x","agent_id":"C","root":"/another/tree","sha256":"00"}`}},
	}
)

// Must-not 4: a row is another writer's only when every clause holds.
func TestJoinWrAlias(t *testing.T) { joinWrTestRun(t, joinWrTestAlias) }

var (
	joinWrTestOnePart   = map[string][]string{"1.md": {"a.md"}}
	joinWrTestAliasUses = map[string]string{"$T/s/subagents/agent-B.jsonl": joinWrTestUse("T9", "Write", "$O/planning-artifacts/s7/a.md") + "\n" + joinWrTestUse("T1", "Edit", "$O/planning-artifacts/s7/a.md") + "\n"}
	joinWrTestAliasRows = []string{joinWrTestSeen("B", "$S/a.md", 11, "T9", true), joinWrTestSeen("A", "$S/a.md", 12, "T1", false)}
	joinWrTestAliasNo   = []string{"$S/a.md: A's row at " + joinWrTestAt(12) + " is not an alias of another writer (tool_use_id T1; A's transcript ",
		"$S/a.md: B's row at " + joinWrTestAt(11) + " is not an alias of another writer (tool_use_id T9; B's transcript ",
		"$S/a.md was written by more than one agent in the window: A, B", "1.md cites files written by more than one agent (A B)"}
	joinWrTestAlias = []joinWrTestRound{
		{Name: "every clause", Parts: joinWrTestOnePart, Writes: joinWrTestAliasRows, Files: joinWrTestAliasUses, Writers: 1, Tail: ", 1 alias rows",
			Alias: []string{"alias: A's row on $S/a.md (" + joinWrTestAt(12) + ", tool_use_id T1) is B's write; its one tool_use with that id is in $T/s/subagents/agent-B.jsonl and A has no transcript"}},
		{Name: "a row with no tool use", Parts: joinWrTestOnePart, Files: joinWrTestAliasUses,
			Writes:  []string{joinWrTestAliasRows[0], joinWrTestSeen("A", "$S/a.md", 12, "", false)},
			Refused: []string{joinWrTestAliasNo[1], joinWrTestAliasNo[2], joinWrTestAliasNo[3]}},
		{Name: "a row of another session", Parts: joinWrTestOnePart, Files: joinWrTestAliasUses,
			Writes:  []string{strings.Replace(joinWrTestAliasRows[0], `"session":"s"`, `"session":"z"`, 1), joinWrTestAliasRows[1]},
			Refused: joinWrTestAliasNo},
		{Name: "the agent had a transcript then", Parts: joinWrTestOnePart, Files: joinWrTestAliasUses,
			Writes:  []string{joinWrTestAliasRows[0], joinWrTestSeen("A", "$S/a.md", 12, "T1", true)},
			Refused: joinWrTestAliasNo},
		{Name: "the word false", Parts: joinWrTestOnePart, Files: joinWrTestAliasUses,
			Writes:  []string{joinWrTestAliasRows[0], strings.Replace(joinWrTestAliasRows[1], `"agent_transcript":false`, `"agent_transcript":"false"`, 1)},
			Refused: joinWrTestAliasNo},
		{Name: "the agent has a transcript now", Parts: joinWrTestOnePart, Writes: joinWrTestAliasRows,
			Files:   map[string]string{"$T/s/subagents/agent-B.jsonl": joinWrTestAliasUses["$T/s/subagents/agent-B.jsonl"], "$T/s/subagents/agent-A.jsonl": ""},
			Refused: append([]string{"*A's transcript exists ($T/s/subagents/agent-A.jsonl); A has 1 row(s) in the file set; the id is held by $T/s/subagents/agent-B.jsonl (1 block(s)))"}, joinWrTestAliasNo[1:]...)},
		{Name: "the other's transcript is gone", Parts: joinWrTestOnePart, Writes: joinWrTestAliasRows,
			Refused: append([]string{"*A's transcript absent (agent_transcript false at write time); A has 1 row(s) in the file set; the id is held by no writer's transcript)"}, joinWrTestAliasNo[1:]...)},
		{Name: "two uses with the id", Parts: joinWrTestOnePart, Writes: joinWrTestAliasRows,
			Files:   map[string]string{"$T/s/subagents/agent-B.jsonl": strings.Repeat(joinWrTestAliasUses["$T/s/subagents/agent-B.jsonl"], 2)},
			Refused: append([]string{"*held by $T/s/subagents/agent-B.jsonl (2 block(s)))"}, joinWrTestAliasNo[1:]...)},
		{Name: "a cut line that names the id", Parts: joinWrTestOnePart, Writes: joinWrTestAliasRows,
			Files:   map[string]string{"$T/s/subagents/agent-B.jsonl": joinWrTestAliasUses["$T/s/subagents/agent-B.jsonl"] + `{"id":"T1"`},
			Refused: joinWrTestAliasNo},
		{Name: "a use that is no edit", Parts: joinWrTestOnePart, Writes: joinWrTestAliasRows,
			Files:   map[string]string{"$T/s/subagents/agent-B.jsonl": joinWrTestUse("T1", "Read", "$O/planning-artifacts/s7/a.md")},
			Refused: joinWrTestAliasNo},
		{Name: "an edit of another file", Parts: joinWrTestOnePart, Writes: joinWrTestAliasRows,
			Files:   map[string]string{"$T/s/subagents/agent-B.jsonl": joinWrTestUse("T1", "Edit", "$O/planning-artifacts/s7/b.md")},
			Refused: joinWrTestAliasNo},
		{Name: "the agent wrote another file", Parts: map[string][]string{"1.md": {"a.md"}, "2.md": {"b.md"}}, Files: joinWrTestAliasUses,
			Writes:  append([]string{joinWrTestSeen("A", "$S/b.md", 13, "T3", false)}, joinWrTestAliasRows...),
			Refused: append([]string{"*A has 2 row(s) in the file set"}, joinWrTestAliasNo[1:]...)},
		{Name: "a transcript that is a directory", Parts: joinWrTestOnePart, Writes: joinWrTestAliasRows,
			Files: map[string]string{"$T/s/subagents/agent-B.jsonl/x": ""}, Fault: "$T/s/subagents/agent-B.jsonl cannot be read"},
	}
)

// Must-not 5: a nested writer is its dispatcher's, one level up.
func TestJoinWrNested(t *testing.T) { joinWrTestRun(t, joinWrTestNested) }

func joinWrTestNestedNo(why string) []string {
	return []string{"$S/a.md was written by more than one agent in the window: C, P; not folded as a nested writer: C (" + why + "); P (no row for P in $O/subagent-context.jsonl)",
		"1.md cites files written by more than one agent (C P)"}
}

var (
	joinWrTestNestedRows = []string{joinWrTestSeen("P", "$S/a.md", 11, "T8", true), joinWrTestSeen("C", "$S/a.md", 12, "T9", true)}
	joinWrTestNestedLine = "nested: C is P's subagent (spawn T1); its 1 rows on $S/a.md are counted as P"
	joinWrTestNested     = []joinWrTestRound{
		{Name: "both rows resolve", Parts: joinWrTestOnePart, Writes: joinWrTestNestedRows, Writers: 1,
			Stopped: []string{joinWrTestStop("C", "T1")}, Spawned: []string{joinWrTestSpawn("T1", "P")}, Nested: []string{joinWrTestNestedLine}},
		{Name: "two files", Parts: map[string][]string{"1.md": {"a.md", "b.md"}}, Writers: 1,
			Writes:  append([]string{joinWrTestRow("C", "$S/b.md", 13), joinWrTestRow("C", "$S/b.md", 14)}, joinWrTestNestedRows...),
			Stopped: []string{joinWrTestStop("C", "T1")}, Spawned: []string{joinWrTestSpawn("T1", "P")},
			Nested: []string{"nested: C is P's subagent (spawn T1); its 3 rows on $S/b.md, $S/a.md are counted as P"}},
		{Name: "no row of the writer", Parts: joinWrTestOnePart, Writes: joinWrTestNestedRows, Spawned: []string{joinWrTestSpawn("T1", "P")},
			Refused: append(slices.Clone(joinWrTestNestedNot), joinWrTestNestedNo("no row for C in $O/subagent-context.jsonl")...)},
		{Name: "a row with no dispatch", Parts: joinWrTestOnePart, Writes: joinWrTestNestedRows, Spawned: []string{joinWrTestSpawn("T1", "P")},
			Stopped: []string{joinWrTestStop("C", "")},
			Refused: append(slices.Clone(joinWrTestNestedNot), joinWrTestNestedNo("its row in $O/subagent-context.jsonl carries no tool_use_id")...)},
		{Name: "one row with no dispatch beside one with it", Parts: joinWrTestOnePart, Writes: joinWrTestNestedRows, Spawned: []string{joinWrTestSpawn("T1", "P")},
			Stopped: []string{joinWrTestStop("C", ""), joinWrTestStop("C", "T1")}, Writers: 1, Nested: []string{joinWrTestNestedLine}},
		{Name: "two dispatches", Parts: joinWrTestOnePart, Writes: joinWrTestNestedRows, Spawned: []string{joinWrTestSpawn("T1", "P")},
			Stopped: []string{joinWrTestStop("C", "T1"), joinWrTestStop("C", "T2")},
			Refused: append(slices.Clone(joinWrTestNestedNot), joinWrTestNestedNo("its rows in $O/subagent-context.jsonl carry 2 different tool_use_ids")...)},
		{Name: "no row of the dispatch", Parts: joinWrTestOnePart, Writes: joinWrTestNestedRows, Spawned: []string{joinWrTestSpawn("T2", "P")},
			Stopped: []string{joinWrTestStop("C", "T1")},
			Refused: append(slices.Clone(joinWrTestNestedNot), joinWrTestNestedNo("no row for its spawn T1 in $O/spawn-ledger.jsonl")...)},
		{Name: "a dispatch that names no parent", Parts: joinWrTestOnePart, Writes: joinWrTestNestedRows, Spawned: []string{`{"tool_use_id":"T1"}`},
			Stopped: []string{joinWrTestStop("C", "T1")},
			Refused: append(slices.Clone(joinWrTestNestedNot), joinWrTestNestedNo("its spawn T1 in $O/spawn-ledger.jsonl carries no parent_agent_id key (an older guard)")...)},
		{Name: "two parents", Parts: joinWrTestOnePart, Writes: joinWrTestNestedRows, Spawned: []string{joinWrTestSpawn("T1", "P"), joinWrTestSpawn("T1", "Q")},
			Stopped: []string{joinWrTestStop("C", "T1")},
			Refused: append(slices.Clone(joinWrTestNestedNot), joinWrTestNestedNo("its spawn T1 in $O/spawn-ledger.jsonl carries 2 different parent_agent_id values")...)},
		{Name: "the lead's dispatch", Parts: joinWrTestOnePart, Writes: joinWrTestNestedRows, Spawned: []string{joinWrTestSpawn("T1", "")},
			Stopped: []string{joinWrTestStop("C", "T1")},
			Refused: append(slices.Clone(joinWrTestNestedNot), joinWrTestNestedNo(`its spawn T1 in $O/spawn-ledger.jsonl is the lead's own dispatch (parent_agent_id "")`)...)},
		{Name: "its own parent", Parts: joinWrTestOnePart, Writes: joinWrTestNestedRows, Spawned: []string{joinWrTestSpawn("T1", "C")},
			Stopped: []string{joinWrTestStop("C", "T1")},
			Refused: append(slices.Clone(joinWrTestNestedNot), joinWrTestNestedNo("its spawn T1 in $O/spawn-ledger.jsonl names C as its own parent")...)},
		{Name: "a parent that is no plain id", Parts: joinWrTestOnePart, Writes: joinWrTestNestedRows, Spawned: []string{joinWrTestSpawn("T1", "P Q")},
			Stopped: []string{joinWrTestStop("C", "T1")},
			Refused: []string{"*$S/a.md: P's row at " + joinWrTestAt(11) + " is not an alias", "*$S/a.md: P Q's row at " + joinWrTestAt(12) + " is not an alias",
				"*$S/a.md was written by more than one agent in the window: P, P Q; not folded as a nested writer: P (no row for P in $O/subagent-context.jsonl)",
				"*1.md cites files written by more than one agent (P P Q)"}},
		{Name: "a round-dispatcher parent", Parts: joinWrTestOnePart, Writes: joinWrTestNestedRows, Spawned: []string{joinWrTestSpawn("T1", "P")},
			Stopped: []string{joinWrTestStop("C", "T1")}, Files: map[string]string{"$T/s/subagents/agent-P.meta.json": `{"toolUseId":"T7"}`},
			Refused: append(slices.Clone(joinWrTestNestedNot), "$S/a.md was written by more than one agent in the window: C, P; not folded as a nested writer: P (no row for P in $O/subagent-context.jsonl); C (its parent P is a round-dispatcher (its spawn T7, from $T/s/subagents/agent-P.meta.json, has no row in $O/spawn-ledger.jsonl), so C is a round member and its own writer)",
				"1.md cites files written by more than one agent (C P)")},
		{Name: "a parent whose dispatch is recorded", Parts: joinWrTestOnePart, Writes: joinWrTestNestedRows, Writers: 1,
			Spawned: []string{joinWrTestSpawn("T1", "P"), joinWrTestSpawn("T7", "")}, Stopped: []string{joinWrTestStop("C", "T1")},
			Files: map[string]string{"$T/s/subagents/agent-P.meta.json": `{"toolUseId":"T7"}`}, Nested: []string{joinWrTestNestedLine}},
		{Name: "two sessions, the first one's meta file decides", Parts: joinWrTestOnePart, Writers: 1,
			Writes:  append(slices.Clone(joinWrTestNestedRows), strings.Replace(joinWrTestSeen("C", "$S/a.md", 13, "T5", true), "$T/s.jsonl", "$T/u.jsonl", 1)),
			Spawned: []string{joinWrTestSpawn("T1", "P"), joinWrTestSpawn("T7", "")}, Stopped: []string{joinWrTestStop("C", "T1")},
			Files:  map[string]string{"$T/s/subagents/agent-P.meta.json": `{"toolUseId":"T7"}`, "$T/u/subagents/agent-P.meta.json": `{"toolUseId":"T6"}`},
			Nested: []string{"nested: C is P's subagent (spawn T1); its 2 rows on $S/a.md are counted as P"}},
		{Name: "a lone hyphen is a dispatch id", Parts: joinWrTestOnePart, Writes: joinWrTestNestedRows, Spawned: []string{joinWrTestSpawn("T1", "P")},
			Stopped: []string{joinWrTestStop("C", "-"), joinWrTestStop("C", "T1")},
			Refused: append(slices.Clone(joinWrTestNestedNot), joinWrTestNestedNo("its rows in $O/subagent-context.jsonl carry 2 different tool_use_ids")...)},
		{Name: "a parent whose meta file names a lone hyphen", Parts: joinWrTestOnePart, Writes: joinWrTestNestedRows, Spawned: []string{joinWrTestSpawn("T1", "P")},
			Stopped: []string{joinWrTestStop("C", "T1")}, Files: map[string]string{"$T/s/subagents/agent-P.meta.json": `{"toolUseId":"-"}`},
			Refused: []string{"*C's row at", "*P's row at", "*C (its parent P is a round-dispatcher (its spawn -, from $T/s/subagents/agent-P.meta.json, has no row in $O/spawn-ledger.jsonl)", "*1.md cites files written by more than one agent (C P)"}},
		{Name: "a parent whose id is the writer's number", Parts: joinWrTestOnePart,
			Writes:  []string{joinWrTestSeen("100", "$S/a.md", 11, "T8", true), joinWrTestSeen("1e2", "$S/a.md", 12, "T9", true)},
			Spawned: []string{joinWrTestSpawn("T1", "100")}, Stopped: []string{joinWrTestStop("1e2", "T1")},
			Fault: "two ids that may both read as numbers"},
		{Name: "a parent and a writer that are two numbers", Parts: joinWrTestOnePart,
			Writes:  []string{joinWrTestSeen("5", "$S/a.md", 11, "T8", true), joinWrTestSeen("6", "$S/a.md", 12, "T9", true)},
			Spawned: []string{joinWrTestSpawn("T1", "0x5")}, Stopped: []string{joinWrTestStop("6", "T1")},
			Fault: "names the parent 0x5 and the window holds the writer"},
		{Name: "a meta file whose id ends in a newline", Parts: joinWrTestOnePart, Writes: joinWrTestNestedRows, Spawned: []string{joinWrTestSpawn("T1", "P"), joinWrTestSpawn("T7", "")},
			Stopped: []string{joinWrTestStop("C", "T1")}, Files: map[string]string{"$T/s/subagents/agent-P.meta.json": `{"toolUseId":"T7\n"}`},
			Fault: "holds a toolUseId with a control character in it"},
		{Name: "a dispatch id that is a number, not a text", Parts: joinWrTestOnePart, Writes: joinWrTestNestedRows, Spawned: []string{joinWrTestSpawn("100", "P")},
			Stopped: []string{`{"agent_id":"C","tool_use_id":1E2}`}, Fault: "subagent-context.jsonl holds a tool_use_id that is not a text (1E2)"},
		{Name: "a parent id that is a list", Parts: joinWrTestOnePart, Writes: joinWrTestNestedRows, Spawned: []string{`{"tool_use_id":"T1","parent_agent_id":[1, 2]}`},
			Stopped: []string{joinWrTestStop("C", "T1")}, Fault: "spawn-ledger.jsonl holds a parent_agent_id that is not a text"},
		{Name: "a meta file whose id is a number", Parts: joinWrTestOnePart, Writes: joinWrTestNestedRows, Spawned: []string{joinWrTestSpawn("T1", "P"), joinWrTestSpawn("7", "")},
			Stopped: []string{joinWrTestStop("C", "T1")}, Files: map[string]string{"$T/s/subagents/agent-P.meta.json": `{"toolUseId":7}`},
			Fault: "agent-P.meta.json holds a toolUseId that is not a text"},
		{Name: "a meta file whose id holds a backslash names no row", Parts: joinWrTestOnePart, Writes: joinWrTestNestedRows,
			Spawned: []string{joinWrTestSpawn("T1", "P"), joinWrTestSpawn(`a\\b`, "")}, Stopped: []string{joinWrTestStop("C", "T1")},
			Files:   map[string]string{"$T/s/subagents/agent-P.meta.json": `{"toolUseId":"a\\b"}`},
			Refused: []string{"*C's row at", "*P's row at", "*C (its parent P is a round-dispatcher (its spawn a\\b, from", "*1.md cites files written by more than one agent (C P)"}},
		{Name: "members of a round, a part each", Parts: joinWrTestTwoParts, Writers: 2,
			Writes:  []string{joinWrTestSeen("C", "$S/a.md", 11, "T8", true), joinWrTestSeen("D", "$S/b.md", 12, "T9", true)},
			Spawned: []string{joinWrTestSpawn("T1", "P"), joinWrTestSpawn("T2", "P")}, Stopped: []string{joinWrTestStop("C", "T1"), joinWrTestStop("D", "T2")},
			Files: map[string]string{"$T/s/subagents/agent-P.meta.json": `{"toolUseId":"T7"}`}},
		{Name: "a meta file that does not parse", Parts: joinWrTestOnePart, Writes: joinWrTestNestedRows, Spawned: []string{joinWrTestSpawn("T1", "P")},
			Stopped: []string{joinWrTestStop("C", "T1")}, Files: map[string]string{"$T/s/subagents/agent-P.meta.json": `{"toolUse`},
			Fault: "the meta file $T/s/subagents/agent-P.meta.json does not parse as JSON"},
		{Name: "two levels", Parts: joinWrTestOnePart, Spawned: []string{joinWrTestSpawn("T1", "P"), joinWrTestSpawn("T2", "C")},
			Stopped: []string{joinWrTestStop("C", "T1"), joinWrTestStop("G", "T2")},
			Writes:  []string{joinWrTestRow("P", "$S/a.md", 11), joinWrTestRow("G", "$S/a.md", 12)},
			Refused: []string{"$S/a.md was written by more than one agent in the window: C, P", "1.md cites files written by more than one agent (C P)"}},
		{Name: "a fold beside a damaged line", Parts: joinWrTestOnePart, Writes: joinWrTestNestedRows, Stopped: []string{joinWrTestStop("C", "T1")},
			Spawned: []string{joinWrTestSpawn("T1", "P"), `{"tool_use_id":"T1","par`}, Fault: "$O/spawn-ledger.jsonl holds 1 line(s) that are not a JSON object"},
		{Name: "a damaged line and no fold", Parts: joinWrTestOnePart, Writes: joinWrTestNestedRows[:1], Writers: 1,
			Spawned: []string{`{"tool_use_id":"T1","par`}, Stopped: []string{`{"agent`}},
	}
	joinWrTestNestedNot = []string{"$S/a.md: C's row at " + joinWrTestAt(12) + " is not an alias", "$S/a.md: P's row at " + joinWrTestAt(11) + " is not an alias"}
)

// Must-not 6, 7: the re-run of one part.
func TestJoinWrRerun(t *testing.T) { joinWrTestRun(t, joinWrTestRerun) }

var (
	joinWrTestStart = "1.md@" + joinWrTestAt(30)
	// O wrote a.md and its record, B part 2; N is the re-run.
	joinWrTestFirst = []string{joinWrTestRow("O", "$S/a.md", 11), joinWrTestRow("O", "$R/1.md", 12), joinWrTestRow("B", "$S/b.md", 13), joinWrTestRow("B", "$R/2.md", 14)}
	joinWrTestAgain = append(slices.Clone(joinWrTestFirst), joinWrTestRow("N", "$S/a.md", 31), joinWrTestRow("N", "$R/1.md", 32))
	joinWrTestRerun = []joinWrTestRound{
		{Name: "a re-run", Parts: joinWrTestTwoParts, Reruns: []string{joinWrTestStart}, Writers: 2, Writes: joinWrTestAgain, Tail: ", 1 superseded rows",
			Rerun: []string{"rerun: 1.md since " + joinWrTestAt(30) + "; superseded on $S/a.md: O (1 rows, " + joinWrTestAt(11) + ".." + joinWrTestAt(11) + ")"}},
		{Name: "the same with no --rerun", Parts: joinWrTestTwoParts, Writes: joinWrTestAgain,
			Refused: []string{"$S/a.md was written by more than one agent in the window: N, O", "1.md cites files written by more than one agent (N O)"}},
		{Name: "a re-run for its record alone", Parts: joinWrTestTwoParts, Reruns: []string{joinWrTestStart}, Writers: 2, Tail: ", 0 superseded rows",
			Writes: append(slices.Clone(joinWrTestFirst), joinWrTestRow("N", "$R/1.md", 32)),
			Rerun:  []string{"rerun: 1.md since " + joinWrTestAt(30) + "; record-only, by N; kept on $S/a.md: O (1 rows, " + joinWrTestAt(11) + ".." + joinWrTestAt(11) + ")"}},
		{Name: "one of two files written again", Parts: map[string][]string{"1.md": {"a.md", "c.md"}, "2.md": {"b.md"}}, Reruns: []string{joinWrTestStart},
			Writes:  append([]string{joinWrTestRow("O", "$S/c.md", 10)}, joinWrTestAgain...),
			Refused: []string{"1.md cites c.md, which no dispatched agent wrote under $S in the window -- $S/c.md was written in the window at " + joinWrTestAt(10) + " by O, but this join set that write aside (a --rerun supersedes it): the re-run writes it"}},
		{Name: "the first writer also wrote outside", Parts: map[string][]string{"1.md": {"a.md"}, "2.md": {"b.md"}, "3.md": {"c.md"}}, Reruns: []string{joinWrTestStart},
			Writes:  append([]string{joinWrTestRow("O", "$S/c.md", 10)}, joinWrTestAgain...),
			Refused: []string{"--rerun 1.md: O is a superseded writer of 1.md and also wrote $S/c.md at " + joinWrTestAt(10) + ", outside the files 1.md cites; it was not only 1.md's writer"}},
		{Name: "the first writer still writes outside", Parts: map[string][]string{"1.md": {"a.md"}, "2.md": {"b.md"}, "3.md": {"c.md"}}, Reruns: []string{joinWrTestStart},
			Writes: append([]string{joinWrTestRow("O", "$S/c.md", 40)}, joinWrTestAgain...),
			Refused: []string{"--rerun 1.md: O is a superseded writer of 1.md and also wrote $S/c.md at " + joinWrTestAt(40),
				"--rerun 1.md: O is a superseded writer of 1.md and wrote $S/c.md at " + joinWrTestAt(40) + ", at or after the re-run start; the original is still writing"}},
		{Name: "the first writer is the re-run", Parts: joinWrTestTwoParts, Reruns: []string{joinWrTestStart},
			Writes: append(slices.Clone(joinWrTestFirst), joinWrTestRow("O", "$S/a.md", 31), joinWrTestRow("O", "$R/1.md", 32)),
			Refused: []string{"--rerun 1.md: O wrote $S/a.md both before the re-run start and at " + joinWrTestAt(31) + ", after it; the re-run is a NEW dispatch",
				"--rerun 1.md: O is a superseded writer of 1.md and wrote the part record $R/1.md at " + joinWrTestAt(32)}},
		{Name: "the first writer writes the record again", Parts: joinWrTestTwoParts, Reruns: []string{joinWrTestStart},
			Writes: append(slices.Clone(joinWrTestAgain), joinWrTestRow("O", "$R/1.md", 33)),
			Refused: []string{"--rerun 1.md: O is a superseded writer of 1.md and wrote the part record $R/1.md at " + joinWrTestAt(33) + ", at or after the re-run start; a superseded writer writes no account after it is superseded",
				"--rerun 1.md: O wrote 1.md's own part record $R/1.md at " + joinWrTestAt(33) + ", at or after the re-run start, and is not its re-run writer"}},
		{Name: "the first writer wrote another part's record", Parts: joinWrTestTwoParts, Reruns: []string{joinWrTestStart},
			Writes:  append(slices.Clone(joinWrTestAgain), joinWrTestRow("O", "$R/2.md", 15)),
			Refused: []string{"--rerun 1.md: O is a superseded writer of 1.md and also wrote $R/2.md at " + joinWrTestAt(15) + ", another part's record"}},
		{Name: "a stranger writes the record", Parts: joinWrTestTwoParts, Reruns: []string{joinWrTestStart},
			Writes:  append(slices.Clone(joinWrTestAgain), joinWrTestRow("Z", "$R/1.md", 33)),
			Refused: []string{"--rerun 1.md: Z wrote 1.md's own part record $R/1.md at " + joinWrTestAt(33) + ", at or after the re-run start, and is not its re-run writer; the covering account is the re-run writer's alone"}},
		{Name: "the re-run wrote no record", Parts: joinWrTestTwoParts, Reruns: []string{joinWrTestStart},
			Writes:  append(slices.Clone(joinWrTestFirst), joinWrTestRow("N", "$S/a.md", 31)),
			Refused: []string{"--rerun 1.md: no row on 1.md's own part record $R/1.md at or after the re-run start was written by its re-run writer; the account covering the superseded bytes must be the re-run's"}},
		{Name: "the re-run is another part's agent", Parts: joinWrTestTwoParts, Reruns: []string{joinWrTestStart},
			Writes: append(slices.Clone(joinWrTestFirst), joinWrTestRow("B", "$S/a.md", 31), joinWrTestRow("B", "$R/1.md", 32)),
			Refused: []string{"--rerun 1.md: B, the re-run writer of 1.md, also wrote $S/b.md at " + joinWrTestAt(13) + ", which belongs to no file 1.md cites; the re-run is a NEW dispatch, never a finished part's agent",
				"--rerun 1.md: B, the re-run writer of 1.md, also wrote $R/2.md at " + joinWrTestAt(14)}},
		{Name: "a record re-run by two agents", Parts: joinWrTestTwoParts, Reruns: []string{joinWrTestStart},
			Writes:  append(slices.Clone(joinWrTestFirst), joinWrTestRow("N", "$R/1.md", 32), joinWrTestRow("M", "$R/1.md", 33)),
			Refused: []string{"--rerun 1.md: no file 1.md cites was written at or after the re-run start, so this is a record-only re-run, and its own part record $R/1.md was written after the start by more than one agent (N M); a record-only re-run has exactly one writer"}},
		{Name: "a record re-run by the first writer", Parts: joinWrTestTwoParts, Reruns: []string{joinWrTestStart},
			Writes:  append(slices.Clone(joinWrTestFirst), joinWrTestRow("O", "$R/1.md", 32)),
			Refused: []string{"--rerun 1.md: no file 1.md cites was written at or after the re-run start, so this is a record-only re-run, and its own part record $R/1.md was written after the start by O, which wrote 1.md's files before it"}},
		{Name: "a record re-run nobody wrote", Parts: joinWrTestTwoParts, Reruns: []string{joinWrTestStart}, Writes: joinWrTestFirst,
			Refused: []string{"--rerun 1.md: no row on 1.md's own part record $R/1.md at or after the re-run start"}},
		{Name: "two writers that crossed", Parts: joinWrTestTwoParts, Reruns: []string{joinWrTestStart},
			Writes: append(slices.Clone(joinWrTestAgain), joinWrTestRow("O", "$S/a.md", 40)),
			Refused: []string{"DOUBLE-WRITE 1.md: $S/a.md was written by O (" + joinWrTestAt(11) + ".." + joinWrTestAt(40) + "), N (" + joinWrTestAt(31) + ".." + joinWrTestAt(31) + "); no --rerun 1.md@<ISO> start can pass, because a writer kept writing after another writer's first row (a stop directive not honored) -- preserve 1.md's current bytes, confirm every writer of 1.md has stopped, re-dispatch a NEW remediator for 1.md, and join with --rerun 1.md@<that dispatch's dispatched-at>; if the new seat read the preserved bytes, the joined part is not independent and that must be disclosed",
				"$S/a.md was written by more than one agent in the window: N, O", "1.md cites files written by more than one agent (N O)"}},
		{Name: "two that crossed, one of them perhaps an alias", Parts: joinWrTestTwoParts, Reruns: []string{joinWrTestStart},
			Writes: append(slices.Clone(joinWrTestFirst), joinWrTestSeen("N", "$S/a.md", 31, "T1", false), joinWrTestRow("N", "$R/1.md", 32), joinWrTestRow("O", "$S/a.md", 40)),
			Refused: []string{"--rerun 1.md: O wrote $S/a.md both before the re-run start and at " + joinWrTestAt(40), "$S/a.md: N's row at " + joinWrTestAt(31) + " is not an alias",
				"$S/a.md was written by more than one agent in the window: N, O", "1.md cites files written by more than one agent (N O)"}},
		{Name: "a start in the wrong place", Parts: joinWrTestTwoParts, Reruns: []string{"1.md@" + joinWrTestAt(20)},
			Writes: append(slices.Clone(joinWrTestFirst), joinWrTestRow("O", "$S/a.md", 25), joinWrTestRow("N", "$S/a.md", 31), joinWrTestRow("N", "$R/1.md", 32)),
			Refused: []string{"--rerun 1.md: O wrote $S/a.md both before the re-run start and at " + joinWrTestAt(25),
				"$S/a.md was written by more than one agent in the window: N, O", "1.md cites files written by more than one agent (N O)"}},
		{Name: "a teammate of the re-run writes for it", Parts: joinWrTestTwoParts, Reruns: []string{joinWrTestStart}, Writers: 2, Tail: ", 1 superseded rows",
			Writes:  append(slices.Clone(joinWrTestFirst), joinWrTestRow("C", "$S/a.md", 31), joinWrTestRow("N", "$S/a.md", 33), joinWrTestRow("C", "$R/1.md", 32)),
			Stopped: []string{joinWrTestStop("C", "T1")}, Spawned: []string{joinWrTestSpawn("T1", "N")},
			Nested: []string{"nested: C is N's subagent (spawn T1); its 1 rows on $S/a.md are counted as N", "nested: C is N's subagent (spawn T1); its 1 rows on $R/1.md are counted as N"},
			Rerun:  []string{"rerun: 1.md since " + joinWrTestAt(30) + "; superseded on $S/a.md: O (1 rows, " + joinWrTestAt(11) + ".." + joinWrTestAt(11) + ")"}},
		{Name: "starts that name nothing", Parts: map[string][]string{"1.md": {"a.md"}, "2.md": {"b.md"}, "3.md": nil}, Writes: joinWrTestFirst,
			Reruns: []string{"1.md", "1.md@2030-1-02T03:30:00Z", "1.md@" + joinWrTestAt(9), "1.md@" + joinWrTestAt(51), "9.md@" + joinWrTestAt(30), "9.md@" + joinWrTestAt(30), "3.md@" + joinWrTestAt(30)},
			Refused: []string{"--rerun 1.md is not <part>.md@<ISO>", "--rerun 1.md@2030-1-02T03:30:00Z: the re-run start must be YYYY-MM-DDTHH:MM:SSZ (got '2030-1-02T03:30:00Z')",
				"--rerun 1.md@" + joinWrTestAt(9) + ": the re-run start " + joinWrTestAt(9) + " is outside the window [" + joinWrTestAt(10) + ", " + joinWrTestAt(50) + "]",
				"--rerun 1.md@" + joinWrTestAt(51) + ": the re-run start", "--rerun 9.md@" + joinWrTestAt(30) + ": 9.md is not a part under $O/planning-artifacts/s7/shards/stories-repair-p1",
				"--rerun names 9.md twice; one part has one re-run start", "--rerun 3.md@" + joinWrTestAt(30) + ": 3.md cites no file written in the window, so it has nothing to re-run"}},
	}
)

// Must-not 8: a round in which no lane wrote, on its three keys.
func TestJoinWrNoLane(t *testing.T) { joinWrTestRun(t, joinWrTestNoLane) }

var (
	joinWrTestNoCites = map[string][]string{"1.md": nil, "2.md": nil}
	joinWrTestRecords = []string{joinWrTestRow("A", "$R/1.md", 20), joinWrTestRow("B", "$R/2.md", 5)}
	joinWrTestUnder   = "under $S in [" + joinWrTestAt(10) + ", " + joinWrTestAt(50) + "]"
	joinWrTestNoLane  = []joinWrTestRound{
		{Name: "all three", Parts: joinWrTestNoCites, Writes: append([]string{joinWrTestRow("", "$S/a.md", 20), joinWrTestRow("Z", "$S/a.md", 5)}, joinWrTestRecords...),
			NoLane: "no lane wrote the subject: 0 ledger rows " + joinWrTestUnder + ", and every part cites no edited file (2 lane agent(s), none with a subject row at any time)"},
		{Name: "a lane agent wrote in the window", Parts: joinWrTestNoCites, Writes: append([]string{joinWrTestRow("A", "$S/a.md", 20)}, joinWrTestRecords...),
			Refused: []string{"$S/a.md was written in the window by A and is cited by no shard record"}},
		{Name: "a part cites a file", Parts: map[string][]string{"1.md": {"a.md"}, "2.md": nil}, Writes: joinWrTestRecords,
			Refused: []string{"the ledger records no dispatched write " + joinWrTestUnder + "; disjointness is unproven", "1.md cites a.md, which no dispatched agent wrote"}},
		{Name: "a part states an edit it does not cite", Parts: joinWrTestNoCites, Edits: map[string][]string{"2.md": {"the third story"}}, Writes: joinWrTestRecords,
			Refused: []string{"the ledger records no dispatched write " + joinWrTestUnder + "; disjointness is unproven"}},
		{Name: "a record with no row", Parts: joinWrTestNoCites, Writes: joinWrTestRecords[:1], Before: 0,
			Refused: []string{"no lane wrote under $S in the window and no part cites a file, but $R/2.md has no ledger row, so its writer is unknown and cannot be shown to have written nothing; re-dispatch"}},
		{Name: "a record of the lead's", Parts: joinWrTestNoCites, Writes: []string{joinWrTestRecords[0], joinWrTestRow("", "$R/2.md", 20)},
			Refused: []string{"no lane wrote under $S in the window and no part cites a file, but $R/2.md has no ledger row"}},
		{Name: "a lane agent wrote after the window", Parts: joinWrTestNoCites, Writes: append([]string{joinWrTestRow("B", "$S/a.md", 55)}, joinWrTestRecords...),
			Refused: []string{"no lane wrote " + joinWrTestUnder + ", but lane agent B wrote $S/a.md at " + joinWrTestAt(55) + ", outside that window and cited by no part: take --since from the first lane dispatch and --until from `date -u` after the last lane reports"}},
		{Name: "a lane agent's row with no time", Parts: joinWrTestNoCites, Fault: "holds at line 1 a write to $S/a.md by agent B that has no ts, so whether",
			Writes: append([]string{`{"kind":"artifact-write","path":"$S/a.md","agent_id":"B"}`}, joinWrTestRecords...)},
		{Name: "a lane agent's row with no time from before the round", Parts: joinWrTestNoCites,
			Writes:  append([]string{`{"kind":"artifact-write","path":"$S/a.md","agent_id":"B"}`, joinWrTestRow("", "$S0/z.md", 3)}, joinWrTestRecords...),
			Refused: []string{"*but lane agent B wrote $S/a.md at -, outside"}},
		{Name: "a row with no time from before the round, by no one agent", Parts: joinWrTestNoCites, Fault: "holds a write to $S/a.md at a time that cannot be read whose agent_id is not one plain id",
			Writes: append([]string{`{"kind":"artifact-write","path":"$S/a.md","agent_id":"B C"}`, joinWrTestRow("", "$S0/z.md", 3)}, joinWrTestRecords...)},
		{Name: "a lane agent wrote elsewhere", Parts: joinWrTestNoCites, NoLane: "no lane wrote the subject: ",
			Writes: append([]string{joinWrTestRow("B", "$S0/a.md", 55), joinWrTestRow("B", "$S/rounds/x.md", 20)}, joinWrTestRecords...)},
	}
)

// Must-not 3, 40: a ledger that is not there refuses, one that cannot be read is a fault, and a part nobody
// read the citations of is a fault.
func TestJoinWrLedgerAnswers(t *testing.T) {
	b := joinWrTestNew(t)
	r := joinWrTestCoverage[0]
	b.set(r)
	in := b.in(r)
	at := record.ArtifactLedgerPath(b.w)
	if err := os.Remove(at); err != nil {
		t.Fatal(err)
	}
	r.Refused = []string{"no write ledger at " + at + "; disjointness cannot be proven"}
	b.check(r, in)
	if err := os.Mkdir(at, 0o755); err != nil {
		t.Fatal(err)
	}
	r.Fault = "the write ledger " + at + " cannot be read: "
	b.check(r, in)
	if err := os.Remove(at); err != nil {
		t.Fatal(err)
	}
	b.set(joinWrTestCoverage[0])
	for _, p := range []string{record.SpawnLedgerPath(b.w), record.SpawnStoppedPath(b.w)} {
		b.set(joinWrTestCoverage[0])
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
		r.Fault = "the ledger " + p + " cannot be read: "
		b.check(r, in)
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
	}
	b.set(joinWrTestCoverage[0])
	r.Fault = "the citations of the part 2.md were not read"
	short := in
	short.Cites = in.Cites[:1]
	b.check(r, short)
	short = in
	short.Edits = map[string][]string{"1.md": nil}
	b.check(r, short)
}

// Must-not 3: a round over section copies reads the rows under the shards directory, and only the copies'.
func TestJoinWrCopies(t *testing.T) {
	b := joinWrTestNew(t)
	r := joinWrTestRound{Name: "section copies", Writers: 2, Parts: map[string][]string{"1.md": {"sections/1.md"}, "2.md": {"$R/sections/2.md"}},
		Writes: []string{joinWrTestRow("A", "$R/sections/1.md", 11), joinWrTestRow("B", "$R/sections/2.md", 12), joinWrTestRow("A", "$R/1.md", 13), joinWrTestRow("Z", "$S/a.md", 13)}}
	b.set(r)
	in := b.in(r)
	in.Path = b.marks.Replace("$R/sections")
	for _, mode := range []joinWrMode{joinWrDocument, joinWrSections} {
		in.Mode = mode
		b.check(r, in)
	}
	in.Mode = joinWrFiles
	r.Refused = []string{"the ledger records no dispatched write under $R/sections", "1.md cites sections/1.md, which", "2.md cites $R/sections/2.md, which"}
	b.check(r, in)
}

// Must-not 18, 26: a subject round's files, named from the project root, in a state directory that is nested,
// absolute or reached by a link.
func TestJoinWrSubject(t *testing.T) {
	b := joinWrTestNew(t)
	root := b.w.Root
	nested := filepath.Join(root, "deep", "tree", record.OutputName)
	linked := filepath.Join(root, "link", record.OutputName)
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "deep", "tree"), filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	real, err := base.PhysicalPath(b.w.FS, b.w.Cwd, nested)
	if err != nil {
		t.Fatal(err)
	}
	slot := record.OutputName + "/planning-artifacts/s7"
	for _, c := range []struct{ name, state, rel, cite string }{
		{"from the root", nested, "deep/tree/", "deep/tree/" + slot + "/prd.md"},
		{"as the ledger does", nested, "deep/tree/", slot + "/prd.md"},
		{"the bare name", nested, "deep/tree/", "prd.md"},
		{"from the top", nested, "deep/tree/", nested + "/planning-artifacts/s7/prd.md"},
		{"with doubled slashes", nested, "deep/tree/", strings.ReplaceAll(nested, "/", "//") + "/planning-artifacts//s7/prd.md"},
		{"a doubled slash in the state directory", strings.Replace(nested, "/deep/", "/deep//", 1), "", nested + "/planning-artifacts/s7/prd.md"},
		{"through a link", linked, "link/", linked + "/planning-artifacts/s7/prd.md"},
		{"through a link, the real place", linked, "link/", real + "/planning-artifacts/s7/prd.md"},
		{"through a link, from the root", linked, "link/", "link/" + slot + "/prd.md"},
	} {
		r := joinWrTestRound{Name: c.name, Writers: 1, Parts: map[string][]string{"1.md": {c.cite}},
			Writes: []string{joinWrTestRow("A", "$S/prd.md", 11), joinWrTestRow("A", "$S/shards/requirements-repair-p1/1.md", 12), joinWrTestRow("Z", "$S/other.md", 12)}}
		in := b.in(r)
		in.Mode, in.State, in.Path, in.Repair = joinWrSubject, c.state, "", "requirements-repair-p1"
		rel := c.rel
		in.Subject = joinWrSubjectSet{Set: []string{rel + slot + "/prd.md"}, Sectioned: []string{rel + slot + "/brief.md"}, Outside: []string{rel + slot + "/ux.md"}}
		inner := *b
		inner.w.Root = filepath.Join(root, "deep", "tree")
		inner.made = nil
		inner.set(r)
		b.check(r, in)

		r.Writes = append(r.Writes, joinWrTestRow("B", "$S/ux.md", 13), joinWrTestRow("B", "$S/brief.md", 13))
		inner.set(r)
		r.Name += ", with writes in place"
		r.Refused = []string{"$S/brief.md was written IN PLACE by B, but the split sectioned it: its parts edit section copies, and an in-place write is a write to text outside every in-scope part (the serial remediator edits it AFTER the join)",
			"$S/ux.md has no part in this split (unchanged since the base) and was written in the window by B; no shard owns it"}
		b.check(r, in)
	}
	in := joinWrIn{State: "deep/tree/" + record.OutputName}
	if got := joinWrJudge(b.w, in); !strings.Contains(got.Fault, "is not an absolute path") {
		t.Errorf("a relative state directory: %+v", got)
	}
}

// Must-not 26: the spellings alone.
func TestJoinWrSpell(t *testing.T) {
	const name = "state"
	s := joinWrSpellOf("/r/in//"+name+"/", "/real/in/"+name, "in/"+name)
	for _, c := range []struct {
		in      string
		subject bool
		want    string
	}{
		{"/r/in/state/planning-artifacts/a.md", false, "state/planning-artifacts/a.md"},
		{"/r//in///state/a.md", false, "state/a.md"},
		{"/real/in/state/a.md", false, "state/a.md"},
		{"/other/in/state/a.md", false, "/other/in/state/a.md"},
		{"in/state/a.md", false, "in/state/a.md"},
		{"in/state/a.md", true, "state/a.md"},
		{"in/States/a.md", true, "in/States/a.md"},
		{"a.md", true, "a.md"},
	} {
		if got := s.Token(c.in, c.subject); got != c.want {
			t.Errorf("Token(%q, %v) = %q, want %q", c.in, c.subject, got, c.want)
		}
	}
	for _, c := range [][2]string{
		{"/r/in//state/planning-artifacts/s1/a.md", "state/planning-artifacts/s1/a.md"},
		{"/x/state/planning-artifacts/s1/a.md", "state/planning-artifacts/s1/a.md"},
		{"state/specs/s1/x/a.md", "state/specs/s1/x/a.md"},
		{"/x/state/y/state/planning-artifacts/a.md", "state/y/state/planning-artifacts/a.md"},
		{"/x/state/specs/s/a.md", ""}, {"/x/state/specs/s1", ""}, {"/x/state/other/a.md", ""}, {"/x/State/planning-artifacts/a.md", ""}, {"a.md", ""},
	} {
		if got := s.Tool(c[0]); got != c[1] {
			t.Errorf("Tool(%q) = %q, want %q", c[0], got, c[1])
		}
	}
	if out := joinWrSpellOf("/r/state", "/r/state", ""); out.Recorded("/a.md") != "/a.md" {
		t.Error("a state directory outside the project cuts a path")
	}
}
