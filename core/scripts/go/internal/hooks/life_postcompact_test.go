package hooks

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

func tPostPayload() Payload {
	return Payload{Event: evPostC, Trigger: "auto", SessionID: "s-1", CompactSummary: "sum\u00e4ry\n"}
}

func tPostMarker(m lifeMarker) string { return string(lifeMarkerRender(m)) }

func (x *tRec) log() []record.StatefileCompaction {
	x.t.Helper()
	all, err := record.StatefileCompactionRead(x.w)
	if err != nil {
		x.t.Fatal(err)
	}
	return all
}

// What the log and the operator's line say follows from the marker, which stays.
func TestLifePostcompactMarker(t *testing.T) {
	good := lifeMarker{InjectedBytes: "7598", Degraded: "no", SessionID: "s-1"}
	with := func(set func(m *lifeMarker)) string { m := good; set(&m); return tPostMarker(m) }
	for _, c := range []struct{ name, marker, recovery, size, say string }{
		{"arrived", tPostMarker(good), "yes", "7598", "recovery directive injected (7598 characters)."},
		{"too long", with(func(m *lifeMarker) { m.Degraded = "yes" }), "degraded-persisted", "7598", "7598 characters -- Claude Code stubbed it. Read " + record.OutputName + "/" + record.SnapshotName + " before"},
		{"another session's", with(func(m *lifeMarker) { m.SessionID = "s-2" }), "no", "", "did not fire"},
		{"nobody's", with(func(m *lifeMarker) { m.SessionID = "" }), "yes", "7598", "injected"},
		{"empty", "", "no", "", "did not fire"},
		{"no size", with(func(m *lifeMarker) { m.InjectedBytes = "" }), "no", "", "did not fire"},
		{"a size of nothing", with(func(m *lifeMarker) { m.InjectedBytes = "0" }), "no", "", "did not fire"},
		{"a signed size", with(func(m *lifeMarker) { m.InjectedBytes = "+7" }), "no", "", "did not fire"},
		{"a wide space in the size", with(func(m *lifeMarker) { m.InjectedBytes = "75\u00a0" }), "no", "", "did not fire"},
		{"a tab in the size", with(func(m *lifeMarker) { m.InjectedBytes = "75\t" }), "no", "", "did not fire"},
		{"a non-ASCII digit", with(func(m *lifeMarker) { m.InjectedBytes = "\u0667" }), "no", "", "did not fire"},
		{"no word on its arrival", with(func(m *lifeMarker) { m.Degraded = "" }), "no", "", "did not fire"},
		{"an odd word on its arrival", with(func(m *lifeMarker) { m.Degraded = "no\xff\x00" }), "no", "", "did not fire"},
		{"missing", "-", "no", "", "did not fire"},
	} {
		x := tRecNew(t)
		x.snapshot("- a: b\n")
		if c.marker != "-" {
			x.state(".recover-fired", c.marker)
		}
		a := lifePostRow(x.w, tPostPayload())
		want := record.StatefileCompaction{At: "2030-01-02T03:04:05Z", Trigger: "auto", Recovery: c.recovery, InjectedBytes: c.size, SummaryBytes: "8", Branch: "main"}
		if got := x.log(); len(got) != 1 || got[0] != want {
			t.Errorf("%s: logged %+v", c.name, got)
		}
		if a.Context != "" || !strings.HasPrefix(a.Message, "AI/DLC: compaction (auto); ") || strings.Contains(a.Message, "\n") {
			t.Errorf("%s: %+v", c.name, a)
		}
		tRecWant(t, c.name, a.Message, c.say)
		if got, _ := os.ReadFile(lifeMarkerPath(x.w)); c.marker != "-" && string(got) != c.marker {
			t.Errorf("%s: the marker was changed", c.name)
		}
	}
}

func TestLifePostcompactStandsDown(t *testing.T) {
	for name, set := range map[string]func(x *tRec, p *Payload){
		"teammate":    func(x *tRec, p *Payload) { p.AgentID = "a-1" },
		"updater":     func(x *tRec, p *Payload) { p.TranscriptPath = x.w.Root + "/t"; x.put("t", tRecUpdater+"\n") },
		"no snapshot": func(x *tRec, p *Payload) { os.Remove(record.SnapshotPath(x.w)) },
	} {
		x := tRecNew(t)
		x.snapshot("- a: b\n")
		p := tPostPayload()
		set(x, &p)
		if a := lifePostRow(x.w, p); a.Message != "" || len(x.log()) != 0 {
			t.Errorf("%s: %+v", name, a)
		}
	}
}

// Each compaction adds one entry, in both layouts; what cannot be read or written is said.
func TestLifePostcompactLog(t *testing.T) {
	tRecBoth(t, func(t *testing.T, x *tRec) {
		x.snapshot("- a: b\n")
		x.state(".recover-fired", tPostMarker(lifeMarker{InjectedBytes: "5", Degraded: "no"}))
		p := tPostPayload()
		p.Trigger = "a\n- branch: x"
		lifePostRow(x.w, p)
		p.Trigger = ""
		p.TranscriptPath = "missing"
		if a := lifePostRow(x.w, p); !strings.Contains(a.Message, "(unknown)") {
			t.Errorf("message %q", a.Message)
		}
		got := x.log()
		if len(got) != 2 || got[0].Trigger != "a - branch: x" || got[0].Branch != "main" || got[1].Trigger != "unknown" {
			t.Errorf("log %+v", got)
		}
	})

	x := tRecNew(t)
	x.snapshot("- a: b\n")
	os.MkdirAll(lifeMarkerPath(x.w), 0o755)
	a := lifePostRow(x.w, tPostPayload())
	tRecWant(t, "unreadable marker", a.Message, "did not fire", "marker could not be read")
	os.Remove(record.StatefileCompactionPath(x.w))
	os.MkdirAll(record.StatefileCompactionPath(x.w), 0o755)
	a = lifePostRow(x.w, tPostPayload())
	tRecWant(t, "unwritable log", a.Message, "could not be logged")
}

// A linked worktree with a detached HEAD is on no branch, also while the repository's own HEAD is on one. A branch that is
// named is TestLifePostcompactLog's.
func TestLifePostcompactBranch(t *testing.T) {
	w, _, places := shcmdCommitMade.Copy(t)
	w.Root = places[madeTree]
	if b := lifePostBranch(w); b != "" {
		t.Errorf("detached: %q", b)
	}
	if err := os.Remove(w.Root + "/.git"); err != nil {
		t.Fatal(err)
	}
	if b := lifePostBranch(w); b != "(unknown)" {
		t.Errorf("no repository: %q", b)
	}
}

// The program prints the line plain, as this event wants it.
func TestLifePostcompactPrinted(t *testing.T) {
	w, c, _ := frameWorld(t)
	frameSet(t, "postcompact", evPostC, 1, lifePostRow)
	x := &tRec{t, w, c}
	x.snapshot("- a: b\n")
	c.SetStdin([]byte(`{"hook_event_name":"PostCompact","trigger":"manual","session_id":"s-1","compact_summary":"s"}`))
	if exit := frameMain(w, []string{evPostC}); exit != 0 || c.Stdout() != "AI/DLC: compaction (manual); recovery hook did not fire -- verify state before continuing.\n" {
		t.Errorf("exit %d, %q", exit, c.Stdout())
	}
}
