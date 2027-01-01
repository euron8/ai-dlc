package round

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// waitDispatchOdd is an agent id that ends a line. A teammate's meta file can be named with it, and this verb reads
// the name out of the file name.
const waitDispatchOdd = "a\nb"

// A meta file names the dispatch whose teammate it is, and the id it is named by ends a line. The dispatch is left
// without a teammate rather than followed into one: this verb names the dispatch wherever it prints, and a name
// that ends a line would print as two rows there.
//
// The row with a dot is the one that separates this guard from waitLiveIDOK, which also drops an id holding a `.` and
// so would refuse a dispatch this program accepts today.
func TestWaitDispatchLeavesADispatchWhoseAgentIDEndsALine(t *testing.T) {
	for _, row := range []struct {
		name  string
		agent string
		taken string
	}{
		{"an id that ends a line", waitDispatchOdd, ""},
		{"an id with an escape in it", "a\x1bb", ""},
		{"an id holding a dot", "a.b", "a.b"},
		{"a plain id", "plain", "plain"},
	} {
		t.Run(row.name, func(t *testing.T) {
			s := waitDispatchNew(t)
			s.ledger(waitDispatchRowText("toolu_a", "", waitDispatchTS1))
			s.put(s.lead, waitDispatchLine(waitDispatchUse, "Agent", `{}`, "")+"\n")
			s.meta(row.agent, `{"toolUseId":"toolu_a"}`)
			rows, no := waitDispatchResolve(s.w, []string{"toolu_a"}, new(string))
			if no != "" {
				t.Fatalf("the dispatch was refused: %s", no)
			}
			if len(rows) != 1 {
				t.Fatalf("%d row(s) for one id", len(rows))
			}
			got := rows[0]
			if got.Agent != row.taken {
				t.Errorf("the dispatch's teammate is %q, want %q", got.Agent, row.taken)
			}
			want := ""
			if row.taken != "" {
				want = record.TranscriptSubagentPath(s.lead, row.taken)
			}
			if got.Transcript != want {
				t.Errorf("the transcript is %q, want %q", got.Transcript, want)
			}
			// The dispatch itself is answered the same either way: only the teammate is dropped.
			if got.ID != "toolu_a" || got.TS != waitDispatchTS1 || got.Epoch <= 0 {
				t.Errorf("the dispatch itself moved: %+v", got)
			}
			// The dispatch's time is asked without its teammate, so it is found and is the ledger's either way.
			ledger := record.SpawnLedgerPath(s.w)
			d, cause := waitDispatchAsk(s.w, "toolu_a", ledger, new(string))
			if d != WaitDispatchTime(s.w, "toolu_a", ledger) {
				t.Errorf("the two readings differ: %+v", d)
			}
			if cause != "" || !d.Found || d.TS != waitDispatchTS1 {
				t.Errorf("the reading moved: %+v cause %q", d, cause)
			}
		})
	}
}

// The warning on a serial repair record joined for a seat's mark names each teammate the wait follows. An id that
// ends a line is not followed, so no line of the wait is begun by it; an id holding a dot is followed and named.
func TestWaitNamesNoTeammateWhoseIDEndsALine(t *testing.T) {
	basetest.Beside(t)
	const target = "d/x-repair-p1.md"
	for _, row := range []struct{ agent, warns string }{
		{waitDispatchOdd, ""},
		{"a.b", "WARN: " + WaitVerb + ": the brief of agent-a.b closes " + target},
	} {
		b := waitBeatNew(t)
		b.agent("q", 30, b.turn(20))
		ledger := record.SpawnLedgerPath(b.w)
		b.put(ledger, strings.Replace(waitLeaseTestGet(ledger), "d/x.md", target, 1), 0)
		if err := os.Rename(record.TranscriptSubagentMetaPath(b.lead, "q"), record.TranscriptSubagentMetaPath(b.lead, row.agent)); err != nil {
			t.Fatal(err)
		}
		r := b.run(target, WaitCompleteFlag, WaitDispatchFlag, "toolu_q")
		b.says(row.agent, r, "WAITING   "+target)
		if row.warns != "" {
			b.says(row.agent, r, row.warns)
		} else {
			b.not(row.agent, r, "the brief of")
		}
	}
}
