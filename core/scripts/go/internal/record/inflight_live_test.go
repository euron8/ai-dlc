package record

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// inflightLiveFiles writes a session: d1 is a dispatcher whose member is m1, whose own member is g1; d2 and
// d3 are plain; d4 was refused, so it has neither a ledger row nor a meta file; d5 has a row and no meta file;
// d6 has a meta file and a row with no role; x1 belongs to another session.
func inflightLiveFiles(t *testing.T, w base.World) (transcript string) {
	t.Helper()
	transcript = w.Root + "/s1.jsonl"
	var lines []string
	for _, id := range []string{"d1", "d2", "d3", "d4", "d5", "d6"} {
		lines = append(lines, transcriptAgent(id))
	}
	transcriptWrite(t, transcript, strings.Join(lines, "\n")+"\n{torn\n"+transcriptBlob+"\n")
	for agent, id := range map[string]string{"A1": "d1", "A2": "d2", "A3": "d3", "A6": "d6", "M1": "m1", "G1": "g1"} {
		transcriptWrite(t, TranscriptSubagentMetaPath(transcript, agent), `{"toolUseId":"`+id+`"}`)
	}
	transcriptWrite(t, TranscriptSubagentMetaPath(transcript, "N1"), `{"agentType":"named"}`)
	for _, r := range []SpawnRow{{ToolUseID: "d1"}, {ToolUseID: "d2"}, {ToolUseID: "d3"}, {ToolUseID: "d5"},
		{ToolUseID: "m1", ParentAgentID: "A1"}, {ToolUseID: "g1", ParentAgentID: "M1"}, {ToolUseID: "x1", ParentAgentID: "Z"}} {
		r.Role = "dev"
		if err := SpawnAppend(w, r); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.FS.Append(SpawnLedgerPath(w), []byte(`{"v":1,"role":null,"tool_use_id":"d6"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return transcript
}

func inflightLiveStop(t *testing.T, w base.World, text string) {
	t.Helper()
	if err := w.FS.Append(SpawnStoppedPath(w), []byte(text+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestInflightLive(t *testing.T) {
	w, _ := basetest.World(t)
	tr := inflightLiveFiles(t, w)
	check := func(label string, answer InflightLiveAnswer, ids string) InflightLiveSet {
		t.Helper()
		got, err := InflightLive(w, tr)
		if err != nil || got.Answer != answer || strings.Join(got.IDs, " ") != ids {
			t.Errorf("%s: %+v, %v; want %v %q", label, got, err, answer, ids)
		}
		return got
	}
	if got := check("nobody has ended; one nested level counts and two do not", InflightLiveKnown, "d1 d2 d3 m1"); got.SkippedTranscript != 1 {
		t.Errorf("the torn transcript line: %+v", got)
	}
	inflightLiveStop(t, w, `{"tool_use_id":"d2"}`)
	check("one has ended", InflightLiveKnown, "d1 d3 m1")
	inflightLiveStop(t, w, `{"v":3,"tool_use_id":"d1","age`)
	inflightLiveStop(t, w, `{torn`)
	inflightLiveStop(t, w, `{"tool_use_id":"d3"}`)
	got := check("a damaged line hides no row after it, nor the id on it", InflightLiveKnown, "m1")
	if got.SkippedStopped != 2 {
		t.Errorf("%+v", got)
	}
	inflightLiveStop(t, w, `{"tool_use_id":"m1"}`)
	check("all have ended", InflightLiveKnown, "")
}

func TestInflightLiveMissing(t *testing.T) {
	missing := func(label string, w base.World, tr, ids, name string) {
		t.Helper()
		got, err := InflightLive(w, tr)
		if err != nil || got.Answer != InflightLiveUnknown || strings.Join(got.IDs, " ") != ids || len(got.Missing) != 1 || !strings.Contains(got.Missing[0], name) {
			t.Errorf("%s: %+v, %v", label, got, err)
		}
	}
	w, _ := basetest.World(t)
	missing("no path", w, "", "", "no path")
	missing("no transcript", w, w.Root+"/none.jsonl", "", "none.jsonl")

	quiet := transcriptWrite(t, w.Root+"/quiet.jsonl", `{"type":"user","message":{"content":"hi"}}`+"\n")
	if got, err := InflightLive(w, quiet); err != nil || got.Answer != InflightLiveNone || got.IDs != nil || got.Missing != nil {
		t.Errorf("a session that dispatched nobody, with no other file there: %+v, %v", got, err)
	}

	tr := inflightLiveFiles(t, w)
	os.Remove(SpawnLedgerPath(w))
	missing("no spawn ledger", w, tr, "d1 d2 d3 d6", "spawn-ledger")
	for _, id := range []string{"d1", "d2", "d3", "d6", "g1"} {
		inflightLiveStop(t, w, `{"tool_use_id":"`+id+`"}`)
	}
	missing("no spawn ledger, and a nested teammate has not ended", w, tr, "", "spawn-ledger")
	inflightLiveStop(t, w, `{"tool_use_id":"m1"}`)
	ended := func(label string) {
		t.Helper()
		if got, err := InflightLive(w, tr); err != nil || got.Answer != InflightLiveKnown || got.IDs != nil || got.Missing != nil {
			t.Errorf("%s: %+v, %v", label, got, err)
		}
	}
	ended("no spawn ledger, and all have ended")

	w, _ = basetest.World(t)
	tr = inflightLiveFiles(t, w)
	os.RemoveAll(TranscriptSubagentDir(tr))
	missing("no directory of teammates", w, tr, "d1 d2 d3 d5", "subagents")
	for _, id := range []string{"d1", "d2", "d3", "d5", "g1", "x1"} {
		inflightLiveStop(t, w, `{"tool_use_id":"`+id+`"}`)
	}
	missing("no directory, and a nested teammate has not ended", w, tr, "", "subagents")
	inflightLiveStop(t, w, `{"tool_use_id":"m1"}`)
	ended("no directory, and all have ended")

	// A session whose only dispatch was refused has no directory, and the ledger rules the dispatch out.
	refused := transcriptWrite(t, w.Root+"/refused.jsonl", transcriptAgent("d4")+"\n")
	if got, err := InflightLive(w, refused); err != nil || got.Answer != InflightLiveKnown || got.IDs != nil || got.Missing != nil {
		t.Errorf("only a refused dispatch: %+v, %v", got, err)
	}
}

func TestInflightLiveUnreadable(t *testing.T) {
	for _, name := range []string{"transcript", "spawned", "stopped", "metas", "meta"} {
		t.Run(name, func(t *testing.T) {
			w, _ := basetest.World(t)
			tr := inflightLiveFiles(t, w)
			inflightLiveStop(t, w, `{"tool_use_id":"d2"}`)
			transcriptUnreadable(t, map[string]string{"transcript": tr, "spawned": SpawnLedgerPath(w), "stopped": SpawnStoppedPath(w),
				"metas": TranscriptSubagentDir(tr), "meta": TranscriptSubagentMetaPath(tr, "A1")}[name])
			if got, err := InflightLive(w, tr); err == nil || got.Answer != InflightLiveUnknown {
				t.Errorf("%+v, %v", got, err)
			}
		})
	}
}

// TestInflightLiveAgainstShell compares with the kept answers of the shell library on whole files. A damaged line
// is where the two differ on purpose, and the transcript here has none.
func TestInflightLiveAgainstShell(t *testing.T) {
	calls := basetest.Kept(t, 3).Calls(t)
	w, _ := basetest.World(t)
	tr := inflightLiveFiles(t, w)
	read := func(p string) string {
		b, err := os.ReadFile(p)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		return string(b)
	}
	transcriptWrite(t, tr, strings.Replace(read(tr), "{torn\n", "", 1))
	files := []string{read(tr), read(SpawnLedgerPath(w))}
	metas, err := os.ReadDir(TranscriptSubagentDir(tr))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range metas {
		files = append(files, m.Name()+" "+read(filepath.Join(TranscriptSubagentDir(tr), m.Name())))
	}
	for _, stop := range []string{"", "d2", "m1"} {
		if stop != "" {
			inflightLiveStop(t, w, `{"tool_use_id":"`+stop+`"}`)
		}
		got, err := InflightLive(w, tr)
		if err != nil || len(got.IDs) == 0 {
			t.Fatalf("%+v, %v", got, err)
		}
		shell := calls.Answer(append([]string{"ai_dlc_live_dispatches", read(SpawnStoppedPath(w))}, files...)...).Out
		if shell != strings.Join(got.IDs, "\n") {
			t.Errorf("after %q ended: the shell answers %q, Go %q", stop, shell, got.IDs)
		}
	}
}
