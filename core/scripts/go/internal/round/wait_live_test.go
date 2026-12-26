package round

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// waitLiveTestTree is a session's transcripts on disk: the lead's, and one per teammate.
func waitLiveTestTree(t *testing.T, lead string, agents map[string]string) (w base.World, transcript string) {
	t.Helper()
	w, _ = basetest.World(t)
	transcript = filepath.Join(t.TempDir(), "s1.jsonl")
	put := func(path, text string) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		at := time.Unix(waitLiveTestT0, 0)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	put(transcript, lead)
	for id, text := range agents {
		put(record.TranscriptSubagentPath(transcript, id), text)
	}
	return w, transcript
}

func TestWaitLiveReadersUnavailable(t *testing.T) {
	b := waitLiveDefaults(600)
	w, transcript := waitLiveTestTree(t, "", nil)
	j := waitLiveJoin{Agents: []string{"a1"}, Whole: true, Repair: true, Paths: 1}
	for _, at := range []string{"", transcript} {
		if s := waitLiveSessionRead(w, at, nil, nil, waitLiveTestT0, b); s.Known || waitLiveIdle(s, b) || len(s.Stalled) != 0 {
			t.Errorf("transcript %q: %+v is not unavailable", at, s)
		}
		if _, _, ok := waitLiveSeatsRead(w, at, []string{"x"}, waitLiveTestT0, b); ok {
			t.Errorf("transcript %q: the seats read as available", at)
		}
		s := waitLiveScanRead(w, at, j, waitLiveTestT0, b)
		if d := waitLiveDispatchIn(s, j, waitLiveTestT0, b); d.Class != waitLiveNone || !s.SiblingRunning {
			t.Errorf("transcript %q: %+v %+v", at, s, d)
		}
	}
}

func TestWaitLiveReaders(t *testing.T) {
	b := waitLiveDefaults(600)
	now := waitLiveTestT0 + 1200
	w, transcript := waitLiveTestTree(t, waitLiveTestNotice("done", "completed", waitLiveTestT0+5), map[string]string{
		"quiet":  waitLiveTestLine(waitLiveTestAsst, waitLiveTestT0),
		"fresh":  waitLiveTestLine(waitLiveTestAsst, now-3),
		"done":   waitLiveTestLine(waitLiveTestAsst, waitLiveTestT0),
		"unread": "no line of a known shape\n",
	})
	meta := record.TranscriptSubagentMetaPath(transcript, "done")
	if err := os.WriteFile(meta, []byte(`{"description":"repair p1"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if s := waitLiveSessionRead(w, transcript, nil, nil, now, b); s.Quiet != 3 {
		t.Errorf("whole session: %+v", s)
	}
	if s := waitLiveSessionRead(w, transcript, []string{"quiet"}, nil, now, b); s.Quiet != 1200 || !waitLiveIdle(s, b) {
		t.Errorf("the joined agent alone: %+v", s)
	}
	if s := waitLiveSessionRead(w, transcript, []string{"unread"}, nil, now, b); !s.Known || s.Quiet != 1200 {
		t.Errorf("no stamped turn, so the write time: %+v", s)
	}

	for _, r := range []struct {
		name string
		j    waitLiveJoin
		want string
	}{
		{"live", waitLiveJoin{[]string{"fresh"}, true, true, 1}, waitLiveLive},
		{"two paths", waitLiveJoin{[]string{"fresh"}, true, true, 2}, waitLiveNone},
		{"an id that gave no agent", waitLiveJoin{[]string{"fresh"}, false, true, 1}, waitLiveNone},
		{"two agents", waitLiveJoin{[]string{"fresh", "quiet"}, true, true, 1}, waitLiveNone},
		{"the same agent twice", waitLiveJoin{[]string{"fresh", "fresh"}, true, true, 1}, waitLiveNone},
		{"silent past idle", waitLiveJoin{[]string{"quiet"}, true, true, 1}, waitLiveStopped},
		{"an id that is a path", waitLiveJoin{[]string{"x/../agent-fresh"}, true, true, 1}, waitLiveNone},
		{"no such transcript", waitLiveJoin{[]string{"gone"}, true, true, 1}, waitLiveNone},
	} {
		if d := waitLiveDispatchIn(waitLiveScanRead(w, transcript, r.j, now, b), r.j, now, b); d.Class != r.want {
			t.Errorf("%s: %+v, want %s", r.name, d, r.want)
		}
	}

	// a finished agent is stopped inside its first beat; outside a serial repair wait the same agent is live
	j := waitLiveJoin{Agents: []string{"done"}, Whole: true, Repair: true, Paths: 1}
	s := waitLiveScanRead(w, transcript, j, waitLiveTestT0+10, b)
	if len(s.Agents) != 1 || s.SiblingRunning || s.Agents[0].Description != "repair p1" || !waitLiveFinished(s.Agents[0], false, s.SiblingRunning) {
		t.Fatalf("finished: %+v", s)
	}
	if d := waitLiveDispatchIn(s, j, waitLiveTestT0+10, b); d.Class != waitLiveStopped {
		t.Errorf("finished: %+v", d)
	}
	j.Repair = false
	if d := waitLiveDispatchIn(waitLiveScanRead(w, transcript, j, waitLiveTestT0+10, b), j, waitLiveTestT0+10, b); d.Class != waitLiveLive {
		t.Errorf("not a serial repair wait: %+v", d)
	}
	j = waitLiveJoin{Agents: []string{"done", "fresh"}, Whole: true, Repair: true, Paths: 1}
	if s := waitLiveScanRead(w, transcript, j, now, b); !s.SiblingRunning {
		t.Errorf("a running sibling is not seen: %+v", s)
	}
}

func TestWaitLiveSeatsRead(t *testing.T) {
	b := waitLiveDefaults(600)
	brief := func(path string) string {
		return `{"type":"user","message":{"role":"user","content":"write ` + path + `"},"timestamp":"2026-01-01T00:00:00Z"}` + "\n"
	}
	w, transcript := waitLiveTestTree(t, "", map[string]string{
		"rel":   brief("d/s1.md") + waitLiveTestLine(waitLiveTestTool, waitLiveTestT0),
		"later": brief("nothing") + brief("d/s3.md"),
	})
	if err := os.WriteFile(record.TranscriptSubagentPath(transcript, "abs"), []byte(brief(w.Root+"/d/s2.md")), 0o644); err != nil {
		t.Fatal(err)
	}
	seats, _, ok := waitLiveSeatsRead(w, transcript, []string{"./d/s1.md", w.Root + "/d/s1.md", "", "d/s2.md", "d/s3.md"}, waitLiveTestT0+1200, b)
	if !ok || len(seats) != 4 {
		t.Fatalf("seats %+v", seats)
	}
	for i, want := range []string{"rel", "rel", "abs", ""} {
		if seats[i].Agent != want || seats[i].Hung != (want == "rel") {
			t.Errorf("seat of %s: %+v, want agent %q", seats[i].Target, seats[i], want)
		}
	}
}
