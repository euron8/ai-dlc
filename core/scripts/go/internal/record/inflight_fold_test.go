package record

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// Completed names only what the notifications alone took out of the answer: a notification for a dispatch
// this session never made, or for one the stopped ledger already ended, is not in it.
func TestInflightLiveCompletedIsWhatWasLeftOut(t *testing.T) {
	real := statefileOriginReal(t, "harness-origin.json")
	o, _ := StatefileOriginParse(real)
	tag, _ := o.NotificationTag()
	w, _ := basetest.World(t)
	statefileOriginPut(t, w, statefileOriginDist, real)
	transcript := w.Root + "/s1.jsonl"
	notes := ""
	for _, id := range []string{"d11", "d2", "d3"} {
		notes += statefileUserLine(t, statefileNote(tag, id, "completed")) + "\n"
	}
	transcriptWrite(t, transcript, transcriptAgent("d1")+"\n"+transcriptAgent("d2")+"\n"+transcriptAgent("d3")+"\n"+notes)
	for agent, id := range map[string]string{"A1": "d1", "A2": "d2", "A3": "d3"} {
		transcriptWrite(t, TranscriptSubagentMetaPath(transcript, agent), `{"toolUseId":"`+id+`"}`)
	}
	for _, id := range []string{"d1", "d2", "d3"} {
		if err := SpawnAppend(w, SpawnRow{ToolUseID: id, Role: "dev"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := SpawnStoppedAppend(w, SpawnStoppedRow{ToolUseID: "d3"}); err != nil {
		t.Fatal(err)
	}
	got, err := InflightLive(w, transcript)
	if err != nil || strings.Join(got.IDs, " ") != "d1" || strings.Join(got.Completed, " ") != "d2" {
		t.Errorf("live %v, left out %v (%v); want d1 and d2", got.IDs, got.Completed, err)
	}
}

// A notification can turn "not known" into "known": the reading with nothing subtracted keeps its own answer.
func TestInflightLiveBareAnswer(t *testing.T) {
	real := statefileOriginReal(t, "harness-origin.json")
	o, _ := StatefileOriginParse(real)
	tag, _ := o.NotificationTag()
	for _, noted := range []bool{false, true} {
		w, _ := basetest.World(t)
		statefileOriginPut(t, w, statefileOriginDist, real)
		transcript := w.Root + "/s1.jsonl"
		text := transcriptAgent("d1") + "\n"
		if noted {
			text += statefileUserLine(t, statefileNote(tag, "d1", "completed")) + "\n"
		}
		transcriptWrite(t, transcript, text)
		// The ledger binds d1 and only the directory of teammates is missing: with the notification the
		// answer is known, and the reading with nothing subtracted still names the file it lacks.
		transcriptWrite(t, SpawnLedgerPath(w), `{"v":1,"role":"dev","tool_use_id":"d1"}`+"\n")
		if got, err := InflightLive(w, transcript); err != nil || got.BareAnswer != InflightLiveUnknown || len(got.Missing) == 0 || noted != (got.Answer == InflightLiveKnown) {
			t.Errorf("notified %v, no teammate directory: %+v %v", noted, got, err)
		}
		transcriptWrite(t, TranscriptSubagentMetaPath(transcript, "A1"), `{"toolUseId":"d1"}`)
		transcriptWrite(t, SpawnLedgerPath(w), "{torn\n") // the row that would bind d1 is on a damaged line
		got, err := InflightLive(w, transcript)
		want := InflightLiveUnknown
		if noted {
			want = InflightLiveKnown
		}
		if err != nil || got.Answer != want || got.BareAnswer != InflightLiveUnknown || len(got.IDs) != 0 {
			t.Errorf("notified %v: answer %v, with nothing subtracted %v, ids %v (%v)", noted, got.Answer, got.BareAnswer, got.IDs, err)
		}
	}
}

// Two sections of the name with nothing between them: the first one's end is where the second opens.
func TestInflightParseAdjacentSections(t *testing.T) {
	head := "## In-Flight Teammates"
	snap := strings.Join([]string{head, "| agent | status |", "| a | in-flight |", head, "| agent | status |", "| b | in-flight |", "## Next"}, "\n") + "\n"
	got := InflightParse([]byte(snap))
	if got.SectionLine != 0 || got.SectionEnd != 3 || got.DataRows() != 2 {
		t.Errorf("section %d to %d, %d rows; want 0 to 3, 2 rows", got.SectionLine, got.SectionEnd, got.DataRows())
	}
	// the near miss: a heading between them ends the first where it stands
	apart := strings.Replace(snap, "| a | in-flight |\n", "| a | in-flight |\n## Other\n", 1)
	if got := InflightParse([]byte(apart)); got.SectionEnd != 3 {
		t.Errorf("with a heading between: end %d, want 3", got.SectionEnd)
	}
}

// inflightCountFS counts the writes to one path.
type inflightCountFS struct {
	base.FS
	path            string
	writes, appends *int
}

func (f inflightCountFS) WriteFile(p string, data []byte, mode uint32) error {
	if p == f.path {
		*f.writes++
	}
	return f.FS.WriteFile(p, data, mode)
}

func (f inflightCountFS) Append(p string, data []byte, mode uint32) error {
	if p == f.path {
		*f.appends++
	}
	return f.FS.Append(p, data, mode)
}

// Raising the pause flag is one empty append and never a write that replaces: a line the stop guard put in
// the flag, at any moment, stays.
func TestHandoffPauseRaiseNeverReplaces(t *testing.T) {
	w, _ := basetest.World(t)
	p := HandoffPauseFlagPath(w)
	writes, appends := 0, 0
	w.FS = inflightCountFS{FS: w.FS, path: p, writes: &writes, appends: &appends}
	if err := HandoffPauseRaise(w); err != nil {
		t.Fatal(err)
	}
	if up, err := HandoffPaused(w); !up || err != nil {
		t.Fatalf("not up: %v", err)
	}
	if err := os.WriteFile(p, []byte("kept line\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := HandoffPauseRaise(w); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "kept line\n" {
		t.Errorf("the flag holds %q", b)
	}
	if writes != 0 || appends != 2 {
		t.Errorf("%d replacing writes and %d appends, want 0 and 2", writes, appends)
	}
}

// A link that goes nowhere where the consumer's file would be is a file that could not be loaded.
func TestProtectedDanglingLink(t *testing.T) {
	w, _ := basetest.World(t)
	file := filepath.Join(w.Root, filepath.FromSlash(protectedExtFiles[0]))
	if s := ProtectedLoad(w); s.BadFile != "" {
		t.Fatalf("control, nothing there: %q", s.BadFile)
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(w.Root, "nowhere"), file); err != nil {
		t.Fatal(err)
	}
	if s := ProtectedLoad(w); s.BadFile != file {
		t.Errorf("a dangling link: bad file %q, want %q", s.BadFile, file)
	}
}
