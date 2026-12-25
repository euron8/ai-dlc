package record

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

// Raising the pause flag keeps what it holds and gives it the time of now, as the old touch did: the
// reader of the flag's time sees every raise, and the line the stop guard put in the flag stays.
func TestHandoffPauseRaiseKeepsTextAndMovesTime(t *testing.T) {
	w, _ := basetest.World(t)
	p := HandoffPauseFlagPath(w)
	old := time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC)
	for _, text := range []string{"", "kept line\n"} {
		if err := HandoffPauseClear(w); err != nil {
			t.Fatal(err)
		}
		if err := HandoffPauseRaise(w); err != nil {
			t.Fatal(err)
		}
		if b, err := os.ReadFile(p); err != nil || len(b) != 0 {
			t.Fatalf("a first raise: %q %v", b, err)
		}
		if text != "" {
			if err := HandoffPauseRaiseWith(w, text); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
		if err := HandoffPauseRaise(w); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(p); string(b) != text {
			t.Errorf("flag holding %q: after a raise it holds %q", text, b)
		}
		st, err := os.Stat(p)
		if err != nil || !st.ModTime().After(old.Add(24*time.Hour)) {
			t.Errorf("flag holding %q: its time after a raise is %v, the old one was %v (%v)", text, st.ModTime(), old, err)
		}
	}
	if names, _ := os.ReadDir(filepath.Dir(p)); len(names) != 1 {
		t.Errorf("beside the flag: %v, want the flag alone", names)
	}
}

// Every writer of the pause flag works under the flag's lock: while another holds it none of them writes.
func TestHandoffPauseWritersShareOneLock(t *testing.T) {
	w, _ := basetest.World(t)
	p := HandoffPauseFlagPath(w)
	if err := HandoffPauseRaiseWith(w, "kept line\n"); err != nil {
		t.Fatal(err)
	}
	old := time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC)
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}
	unlock, err := w.Lock(base.LockSpec{Dir: headerLockDir(p)})
	if err != nil {
		t.Fatal(err)
	}
	for name, write := range map[string]func() error{
		"raise":      func() error { return HandoffPauseRaise(w) },
		"raise with": func() error { return HandoffPauseRaiseWith(w, "other\n") },
		"clear":      func() error { return HandoffPauseClear(w) },
	} {
		if err := write(); err == nil {
			t.Errorf("%s: no error while the lock is held", name)
		}
		st, serr := os.Stat(p)
		if b, _ := os.ReadFile(p); string(b) != "kept line\n" || serr != nil || !st.ModTime().Equal(old) {
			t.Errorf("%s under a held lock: the flag holds %q, time %v (%v)", name, b, st.ModTime(), serr)
		}
	}
	unlock()
	if err := HandoffPauseClear(w); err != nil {
		t.Fatal(err)
	}
	if up, err := HandoffPaused(w); up || err != nil {
		t.Errorf("after a clear: up %v %v", up, err)
	}
	// A flag already down is cleared without the lock.
	unlock, err = w.Lock(base.LockSpec{Dir: headerLockDir(p)})
	if err != nil {
		t.Fatal(err)
	}
	if err := HandoffPauseClear(w); err != nil {
		t.Errorf("clearing a flag that is down, while the lock is held: %v", err)
	}
	unlock()
}

// Clearing a flag where no state directory is makes nothing.
func TestHandoffPauseClearMakesNothing(t *testing.T) {
	w, _ := basetest.World(t)
	if err := HandoffPauseClear(w); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(OutputDir(w)); err == nil {
		t.Error("the state directory was made")
	}
}

// A flag that is there and cannot be read is an error and stays as it is.
func TestHandoffPauseRaiseUnreadableFlag(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads everything")
	}
	w, _ := basetest.World(t)
	p := HandoffPauseFlagPath(w)
	if err := HandoffPauseRaiseWith(w, "kept line\n"); err != nil {
		t.Fatal(err)
	}
	old := time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC)
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}
	os.Chmod(p, 0)
	if err := HandoffPauseRaise(w); err == nil {
		t.Error("a raise over a flag that cannot be read gave no error")
	}
	os.Chmod(p, 0o644)
	if b, _ := os.ReadFile(p); string(b) != "kept line\n" {
		t.Errorf("the flag holds %q", b)
	}
	if st, err := os.Stat(p); err != nil || !st.ModTime().Equal(old) {
		t.Errorf("the flag's time moved to %v (%v)", st.ModTime(), err)
	}
	// A flag that cannot be looked at is not "already down": the clear says so.
	os.Chmod(filepath.Dir(p), 0)
	err := HandoffPauseClear(w)
	os.Chmod(filepath.Dir(p), 0o755)
	if err == nil {
		t.Error("a clear in a state directory that cannot be searched gave no error")
	}
	if up, _ := HandoffPaused(w); !up {
		t.Error("the flag is gone")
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
