package round

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

const (
	mergeAdvLedgerTestWrites = mergeAdvMainTestPlan + "/.artifact-writes.jsonl"
	mergeAdvLedgerTestSpawns = mergeAdvMainTestState + "/spawn-ledger.jsonl"
	mergeAdvLedgerTestProbes = mergeAdvMainTestState + "/subagent-context.jsonl"
)

// mergeAdvLedgerTestRow is one more line of a ledger. $P is this merge's shard directory with its slash, $A
// the agent and $D the dispatch of its first shard.
type mergeAdvLedgerTestRow struct{ Name, File, Line string }

func mergeAdvLedgerTestWrite(path, agent string) string {
	return `{"kind":"artifact-write","ts":"","path":"` + path + `","agent_id":` + agent + `}`
}

// The rows that concern no shard of the merge.
var (
	mergeAdvLedgerTestOthers = []mergeAdvLedgerTestRow{
		{"a backslash in a path", mergeAdvLedgerTestWrites, mergeAdvLedgerTestWrite(`p/a\\b`, `"x"`)},
		{"a tab in a path", mergeAdvLedgerTestWrites, mergeAdvLedgerTestWrite(`p/a\tb`, `"x"`)},
		{"a newline in a path", mergeAdvLedgerTestWrites, mergeAdvLedgerTestWrite(`p/a\nb`, `"x"`)},
		{"a numeric agent", mergeAdvLedgerTestWrites, mergeAdvLedgerTestWrite(`p/a`, `7`)},
		{"a blank in an agent", mergeAdvLedgerTestWrites, mergeAdvLedgerTestWrite(`p/a`, `"x y"`)},
		{"a list among the dispatches", mergeAdvLedgerTestSpawns, `["$D"]`},
		{"a backslash in a role", mergeAdvLedgerTestSpawns, `{"tool_use_id":"x","role":"a\\b","ts":""}`},
		{"a numeric dispatch time", mergeAdvLedgerTestSpawns, `{"tool_use_id":"x","role":"dev","ts":7}`},
		{"a list among the stopped", mergeAdvLedgerTestProbes, `["$A"]`},
		{"a numeric id of a stopped agent", mergeAdvLedgerTestProbes, `{"agent_id":"x","tool_use_id":7}`},
		{"a backslash in the id of a stopped agent", mergeAdvLedgerTestProbes, `{"agent_id":"x","tool_use_id":"a\\b"}`},
		{"escapes in a dispatch", mergeAdvLedgerTestSpawns, `{"tool_use_id":"x","name":"\\ud800 \ud83d\ude00 \udc00 \u00e9"}`},
	}
	mergeAdvLedgerTestValues = []mergeAdvLedgerTestRow{
		{"a list", mergeAdvLedgerTestWrites, `["$P1.md","$A"]`},
		{"a text", mergeAdvLedgerTestWrites, `"$P1.md"`},
		{"a null", mergeAdvLedgerTestWrites, `null`},
		{"a number", mergeAdvLedgerTestWrites, `7`},
		{"two rows on one line", mergeAdvLedgerTestWrites, mergeAdvLedgerTestWrite(`p/a`, `"x"`) + mergeAdvLedgerTestWrite(`p/b`, `"x"`)},
	}
)

// with is a saved scene whose ledger opens and ends in the row, and what the ledger was without it.
func (c mergeAdvLedgerTestRow) with(t *testing.T) (*mergeAdvMainTestScene, string) {
	t.Helper()
	s := mergeAdvMainTestNew(t, mergeAdvDeriveFiles, "1", 2)
	s.save()
	one := s.shard("1")
	line := strings.NewReplacer("$P", s.dir()+"/", "$A", one.Agent, "$D", one.ID).Replace(c.Line) + "\n"
	at := filepath.Join(s.w.Root, c.File)
	was, err := os.ReadFile(at)
	if err == nil {
		err = os.WriteFile(at, []byte(line+string(was)+line), 0o644)
	}
	if err != nil {
		t.Fatal(err)
	}
	return s, string(was)
}

// Must-not 5: a row about something else stops no merge, whatever it holds.
func TestMergeAdversarialOtherRows(t *testing.T) {
	basetest.Beside(t)
	for _, c := range mergeAdvLedgerTestOthers {
		s, _ := c.with(t)
		if r, out := s.merge(); r.Exit != 0 || !strings.HasPrefix(out, "MERGED: ") {
			t.Errorf("%s: %+v %s %s", c.Name, r, out, s.ctl.Stderr())
		}
	}
	for _, c := range mergeAdvLedgerTestValues {
		s, plain := c.with(t)
		odd := s.tree()[c.File]
		want, why := mergeAdvLedgerWrites([]byte(plain), s.dir()+"/", s.out())
		got, no := mergeAdvLedgerWrites([]byte(odd), s.dir()+"/", s.out())
		if why != "" || no != "" || len(want) != 3 || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %q %q\n got %+v\nwant %+v", c.Name, why, no, got, want)
		}
	}
	s, _ := mergeAdvLedgerTestValues[0].with(t)
	s.refused("a list in the write ledger stops at the seals", 2, "the content-seal check over ")
}

// Must-not 2, 5: a row the merge reads is plain text, and a ledger is JSON.
func TestMergeAdversarialOwnRows(t *testing.T) {
	basetest.Beside(t)
	const write, spawn, probe = " that this merge reads, and its path, agent_id, ts, root or transcript_path is not plain text",
		" whose tool_use_id, role or ts is not plain text", " whose tool_use_id is not plain text"
	for _, c := range []struct {
		mergeAdvLedgerTestRow
		want string
	}{
		{mergeAdvLedgerTestRow{"a backslash in a path here", mergeAdvLedgerTestWrites, mergeAdvLedgerTestWrite(`$Pa\\b`, `"x"`)}, write},
		{mergeAdvLedgerTestRow{"a tab in a path here", mergeAdvLedgerTestWrites, mergeAdvLedgerTestWrite(`$Pa\tb`, `"x"`)}, write},
		{mergeAdvLedgerTestRow{"a newline in a path here", mergeAdvLedgerTestWrites, mergeAdvLedgerTestWrite(`$Pa\nb`, `"x"`)}, write},
		{mergeAdvLedgerTestRow{"a writer's other path with a backslash", mergeAdvLedgerTestWrites, mergeAdvLedgerTestWrite(`p/a\\b`, `"$A"`)}, write},
		{mergeAdvLedgerTestRow{"a numeric agent on a shard", mergeAdvLedgerTestWrites, mergeAdvLedgerTestWrite(`$P1.md`, `7`)}, write},
		{mergeAdvLedgerTestRow{"a blank in an agent on a shard", mergeAdvLedgerTestWrites, mergeAdvLedgerTestWrite(`$P1.md`, `"x y"`)}, write},
		{mergeAdvLedgerTestRow{"a blank before an agent on a shard", mergeAdvLedgerTestWrites, mergeAdvLedgerTestWrite(`$P1.md`, `" $A"`)}, write},
		{mergeAdvLedgerTestRow{"a blank after an agent on a shard", mergeAdvLedgerTestWrites, mergeAdvLedgerTestWrite(`$P1.md`, `"$A "`)}, write},
		{mergeAdvLedgerTestRow{"a numeric agent on the pass file", mergeAdvLedgerTestWrites, mergeAdvLedgerTestWrite(mergeAdvMainTestSprint+"/stories-adversarial-p1"+".md", `7`)}, write},
		{mergeAdvLedgerTestRow{"a backslash in a writer's role", mergeAdvLedgerTestSpawns, `{"tool_use_id":"$D","role":"a\\b","ts":""}`}, spawn},
		{mergeAdvLedgerTestRow{"a numeric time of a writer's dispatch", mergeAdvLedgerTestSpawns, `{"tool_use_id":"$D","role":"adversary","ts":7}`}, spawn},
		{mergeAdvLedgerTestRow{"a numeric id of a writer", mergeAdvLedgerTestProbes, `{"agent_id":"$A","tool_use_id":7}`}, probe},
		{mergeAdvLedgerTestRow{"a backslash in the id of a writer", mergeAdvLedgerTestProbes, `{"agent_id":"$A","tool_use_id":"a\\b"}`}, probe},
		{mergeAdvLedgerTestRow{"a list as the id of any agent", mergeAdvLedgerTestProbes, `{"agent_id":"x","tool_use_id":["y"]}`}, " holds a row whose tool_use_id is a list or an object"},
		{mergeAdvLedgerTestRow{"an object as any agent", mergeAdvLedgerTestProbes, `{"agent_id":{"x":1},"tool_use_id":"y"}`}, " holds a row whose agent_id is a list or an object"},
		{mergeAdvLedgerTestRow{"no JSON among the writes", mergeAdvLedgerTestWrites, `x`}, "the write ledger "},
		{mergeAdvLedgerTestRow{"no JSON among the dispatches", mergeAdvLedgerTestSpawns, `x`}, " does not parse as JSON lines"},
		{mergeAdvLedgerTestRow{"no JSON among the stopped", mergeAdvLedgerTestProbes, `{}}`}, " does not parse as JSON lines"},
		{mergeAdvLedgerTestRow{"half a pair among the writes", mergeAdvLedgerTestWrites, `{"a":"\ud800x"}`}, "the write ledger "},
		{mergeAdvLedgerTestRow{"half a pair among the stopped", mergeAdvLedgerTestProbes, `{"a":"\ud800\ud800\udc00"}`}, " does not parse as JSON lines"},
		{mergeAdvLedgerTestRow{"a word that runs on", mergeAdvLedgerTestProbes, `truefalse`}, " does not parse as JSON lines"},
	} {
		s, _ := c.with(t)
		s.refused(c.Name, 2, c.want)
	}
}

// Must-not 9: a snapshot whose bytes are not those of its name joins nothing: the verb says pending, and the
// merge takes no MAJOR out of the count that blocks.
func TestMergeAdversarialAlteredSnapshot(t *testing.T) {
	basetest.Beside(t)
	for _, altered := range []bool{false, true} {
		first := mergeAdvMainTestNew(t, mergeAdvDeriveFiles, "1", 3).merged()
		s := mergeAdvMainTestRepaired(t, first, "2", "once").saved()
		merge, verb := " major=4 underived=0 blocking=0 ", "REPAIR-INTRODUCED\t4\t0\t"
		if altered {
			for path, text := range s.tree() {
				if strings.Contains(path, "/adversarial-snapshots/") && strings.HasPrefix(text, "# Story 1\n") {
					s.write(path, text+"one line more\n")
				}
			}
			merge, verb = " major=4 underived=0 blocking=4 ", "PENDING\tstories-adversarial-p1.md S01 snapshot "
		}
		r, out := s.merge()
		if r.Exit != 0 || !strings.Contains(out, merge) {
			t.Errorf("altered %v: %+v %s", altered, r, out)
		}
		if note := "NOTE: every MAJOR of this pass is unjoinable: stories-adversarial-p1.md S01 snapshot "; strings.Contains(s.ctl.Stderr(), note) != altered {
			t.Errorf("altered %v: %s", altered, s.ctl.Stderr())
		}
		had := len(s.ctl.Stdout())
		if r := MergeRepairIntroduced(s.w, []string{s.out()}); r.Exit != 0 || !strings.HasPrefix(s.ctl.Stdout()[had:], verb) {
			t.Errorf("altered %v: %+v %s", altered, r, s.ctl.Stdout()[had:])
		}
	}
}

// Must-not 2: a meta file is read as strictly as a ledger.
func TestMergeAdversarialHalfPairMeta(t *testing.T) {
	basetest.Beside(t)
	s := mergeAdvMainTestNew(t, mergeAdvDeriveFiles, "1", 2)
	one := s.shard("1")
	one.Metas[one.Agent] = `{"toolUseId":"` + one.ID + `","description":"\ud800"}`
	s.save()
	s.refused("half a pair in a meta file", 2, "a subagent meta file named by ")
}
