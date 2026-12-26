package hooks

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// The ledger rows, byte for byte: testdata/remed_rows.jsonl holds what the hook this check replaces wrote for each
// of these edits, its paths and its clock taken out.
func TestRemedRowsAsRecorded(t *testing.T) {
	remedBoth(t, func(t *testing.T, opts ...basetest.Option) {
		b := remedNew(t, opts...)
		b.put(record.TranscriptSubagentPath(b.transcript, "a1"), "")
		b.put(remedDocs+"whole"+".md", "x")
		b.put(remedState+remedPlanning+"s7/shards/whole-p1/sections/.manifest", "document\t"+b.path(remedDocs+"whole"+".md")+"\n")
		data, err := os.ReadFile("testdata/remed_rows.jsonl")
		if err != nil {
			t.Fatal(err)
		}
		fill := strings.NewReplacer("{transcript}", b.transcript, "{project}", b.w.Root, "{state}", record.OutputName, "{docs}", remedDocs,
			"{now}", record.StatefileStampTime(b.w.Now()))
		n, rows := 0, 0
		for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			var c struct{ Name, File, Agent, Verdict, Artifact string }
			if err := json.Unmarshal([]byte(line), &c); err != nil {
				t.Fatal(err)
			}
			n++
			rows += strings.Count(c.Verdict+c.Artifact, "\n")
			verdicts, artifacts := record.StatefileVerdictPath(b.w), record.OutputPath(b.w, remedPlanning+".artifact-writes.jsonl")
			os.Remove(verdicts)
			os.Remove(artifacts)
			b.allow(c.Name, fill.Replace(c.File), remedAgentCallOf(c.Agent))
			if got, want := b.read(verdicts), fill.Replace(c.Verdict); got != want {
				t.Errorf("%s: verdict row\n%q want\n%q", c.Name, got, want)
			}
			if got, want := b.read(artifacts), fill.Replace(c.Artifact); got != want {
				t.Errorf("%s: artifact row\n%q want\n%q", c.Name, got, want)
			}
		}
		if n < 23 || rows < 16 {
			t.Errorf("%d cases and %d rows: the recording is short", n, rows)
		}
	})
}

// Two thousand failing checks in one pass nothing binds: each is named once.
func TestRemedManyIDs(t *testing.T) {
	basetest.Beside(t)
	b := remedNew(t)
	var ids []string
	for i := range 2000 {
		ids = append(ids, "c"+strings.Repeat("x", i%7)+string(rune('a'+i%26))+strings.Repeat("y", i/26))
	}
	b.verdict(remedPass1, remedFail("core", append(ids, ids...)...), false)
	a := b.call(remedArch)
	for _, id := range []string{ids[0], ids[999], ids[1999]} {
		if strings.Count(a.Deny, " "+id+" ")+strings.Count(a.Deny, "`"+id+" ")+strings.Count(a.Deny, " "+id+"`") != 1 {
			t.Errorf("%.20s is not named once", id)
		}
	}
}
