package record

import (
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// A live teammate whose spawn row was joined onto a torn line, or whose meta file is half written, is not
// answered as absent: the answer is "not known" until that teammate has ended.
func TestInflightLiveTornInputs(t *testing.T) {
	ask := func(t *testing.T, label string, seed func(w *inflightLiveWorld), answer InflightLiveAnswer, ids string) {
		t.Helper()
		w, _ := basetest.World(t)
		lw := &inflightLiveWorld{t: t, transcript: w.Root + "/s1.jsonl"}
		transcriptWrite(t, lw.transcript, transcriptAgent("d1")+"\n")
		lw.meta = func(agent, text string) { transcriptWrite(t, TranscriptSubagentMetaPath(lw.transcript, agent), text) }
		lw.spawn = func(text string) {
			if err := w.FS.Mkdir(OutputDir(w), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := w.FS.Append(SpawnLedgerPath(w), []byte(text+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		lw.stop = func(text string) { inflightLiveStop(t, w, text) }
		seed(lw)
		got, err := InflightLive(w, lw.transcript)
		if err != nil || got.Answer != answer || strings.Join(got.IDs, " ") != ids {
			t.Errorf("%s: %+v, %v; want %v %q", label, got, err, answer, ids)
		}
	}
	row := `{"v":1,"role":"dev","tool_use_id":"d1"}`
	ask(t, "control: whole row and meta", func(w *inflightLiveWorld) { w.meta("A1", `{"toolUseId":"d1"}`); w.spawn(row) }, InflightLiveKnown, "d1")
	ask(t, "the row joined onto a torn line", func(w *inflightLiveWorld) { w.meta("A1", `{"toolUseId":"d1"}`); w.spawn(`{"v":1,"ro` + row) }, InflightLiveUnknown, "")
	ask(t, "a half-written meta file", func(w *inflightLiveWorld) { w.meta("A1", `{"toolUseId":"d`); w.spawn(row) }, InflightLiveUnknown, "")
	ask(t, "torn row, and the teammate has ended", func(w *inflightLiveWorld) {
		w.meta("A1", `{"toolUseId":"d1"}`)
		w.spawn(`{"v":1,"ro` + row)
		w.stop(`{"tool_use_id":"d1"}`)
	}, InflightLiveKnown, "")
	// near misses: a damaged line cannot stand for BOTH files, and a row that binds no role is an answer
	ask(t, "a torn line, but no meta file at all for it", func(w *inflightLiveWorld) { w.meta("Z9", `{"toolUseId":"other"}`); w.spawn(`{torn`) }, InflightLiveKnown, "")
	ask(t, "a torn line beside a row with no role", func(w *inflightLiveWorld) {
		w.meta("A1", `{"toolUseId":"d1"}`)
		w.spawn(`{"v":1,"role":null,"tool_use_id":"d1"}`)
		w.spawn(`{torn`)
	}, InflightLiveKnown, "")
}

type inflightLiveWorld struct {
	t          *testing.T
	transcript string
	meta       func(agent, text string)
	spawn      func(text string)
	stop       func(text string)
}
