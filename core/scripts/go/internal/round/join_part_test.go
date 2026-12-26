package round

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// joinPartTestGood is a files-mode part the join takes: one repaired entry citing one file, and both check fields.
const joinPartTestGood = "### F-1 MAJOR the heading\n- disposition: repaired\n- edit: tree/a.md\n- derivation: none\n\n" +
	"- artifact: tree/a.md\n- advisor: called\n- derivations: replayed 1\n"

func joinPartTestPut(t *testing.T, w base.World, path, text string) {
	t.Helper()
	if err := w.FS.Mkdir(path[:strings.LastIndexByte(path, '/')], 0o755); err != nil {
		t.Fatal(err)
	}
	if err := w.FS.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func joinPartTestWrote(t *testing.T, w base.World, agent, path string) {
	t.Helper()
	if err := record.ArtifactWriteAppend(w, record.ArtifactWrite{TS: "2026-01-02T03:04:05Z", Path: path, AgentID: agent, Tool: "Write"}); err != nil {
		t.Fatal(err)
	}
}

func joinPartTestHas(lines []string, head string) bool {
	for _, l := range lines {
		if strings.HasPrefix(l, head) {
			return true
		}
	}
	return false
}

func TestJoinCheckPart(t *testing.T) {
	basetest.Beside(t)
	const rel = "planning-artifacts/s7/shards/stories-repair-p1/1.md"
	t.Run("a good part whose cited file a dispatched agent wrote", func(t *testing.T) {
		w, _ := basetest.World(t)
		path := record.OutputPath(w, rel)
		joinPartTestPut(t, w, path, joinPartTestGood)
		joinPartTestWrote(t, w, "a1", record.OutputName+"/planning-artifacts/s7/tree/a.md")
		a := JoinCheckPart(w, path, []byte(joinPartTestGood))
		if a.Fault != "" || len(a.Refusals) != 0 || !joinPartTestHas(a.Lines, "CHECK-PART: "+path+" -- ") {
			t.Fatalf("got %+v", a)
		}
	})
	t.Run("the cited file has no row, or only the lead's", func(t *testing.T) {
		for _, agent := range []string{"", "none"} {
			w, _ := basetest.World(t)
			path := record.OutputPath(w, rel)
			joinPartTestPut(t, w, path, joinPartTestGood)
			if agent == "" {
				joinPartTestWrote(t, w, "", record.OutputName+"/planning-artifacts/s7/tree/a.md")
			}
			joinPartTestWrote(t, w, "a1", record.OutputName+"/planning-artifacts/s7/tree/b.md")
			a := JoinCheckPart(w, path, []byte(joinPartTestGood))
			if a.Fault != "" || len(a.Refusals) != 1 || !strings.HasPrefix(a.Refusals[0], "1.md cites tree/a.md on an edit: line") ||
				joinPartTestHas(a.Lines, "CHECK-PART: ") {
				t.Errorf("agent %q: got %+v", agent, a)
			}
		}
	})
	t.Run("no ledger: a note, and the part passes", func(t *testing.T) {
		w, _ := basetest.World(t)
		path := record.OutputPath(w, rel)
		joinPartTestPut(t, w, path, joinPartTestGood)
		a := JoinCheckPart(w, path, []byte(joinPartTestGood))
		if a.Fault != "" || len(a.Refusals) != 0 || !joinPartTestHas(a.Lines, "NOTE: no write ledger at ") || !joinPartTestHas(a.Lines, "CHECK-PART: ") {
			t.Errorf("got %+v", a)
		}
	})
	t.Run("a ledger with a line that is no row still refuses an unwritten file", func(t *testing.T) {
		w, _ := basetest.World(t)
		path := record.OutputPath(w, rel)
		joinPartTestPut(t, w, path, joinPartTestGood)
		joinPartTestWrote(t, w, "a1", record.OutputName+"/planning-artifacts/s7/tree/b.md")
		if err := w.FS.Append(record.ArtifactLedgerPath(w), []byte("not json\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		a := JoinCheckPart(w, path, []byte(joinPartTestGood))
		if a.Fault != "" || len(a.Refusals) != 1 || !joinPartTestHas(a.Lines, "NOTE: the write ledger ") {
			t.Errorf("got %+v", a)
		}
	})
	t.Run("the bytes judged are the bytes handed in, the tree is the path's", func(t *testing.T) {
		w, _ := basetest.World(t)
		path := record.OutputPath(w, rel)
		joinPartTestPut(t, w, path, joinPartTestGood)
		joinPartTestWrote(t, w, "a1", record.OutputName+"/planning-artifacts/s7/tree/a.md")
		bad := strings.Replace(joinPartTestGood, "- disposition: repaired\n", "", 1)
		a := JoinCheckPart(w, path, []byte(bad))
		if len(a.Refusals) == 0 {
			t.Errorf("the file on disk was judged, not the bytes: %+v", a)
		}
	})
	t.Run("outside a repair tree: the tree arms are named as not run", func(t *testing.T) {
		w, _ := basetest.World(t)
		path := w.Root + "/elsewhere/1.md"
		joinPartTestPut(t, w, path, joinPartTestGood)
		a := JoinCheckPart(w, path, []byte(joinPartTestGood))
		if a.Fault != "" || !joinPartTestHas(a.Lines, "NOTE: "+path+" is not under ") {
			t.Errorf("got %+v", a)
		}
	})
	t.Run("a files-mode part may not defer its derivations to the join; a section part may", func(t *testing.T) {
		deferred := strings.Replace(joinPartTestGood, "replayed 1", "deferred to the join (section shard)", 1)
		w, _ := basetest.World(t)
		path := record.OutputPath(w, rel)
		joinPartTestPut(t, w, path, deferred)
		joinPartTestWrote(t, w, "a1", record.OutputName+"/planning-artifacts/s7/tree/a.md")
		if a := JoinCheckPart(w, path, []byte(deferred)); len(a.Refusals) != 1 {
			t.Errorf("files mode: got %+v", a)
		}
		joinPartTestPut(t, w, path[:strings.LastIndexByte(path, '/')]+"/sections/.manifest", "document\t/x\n")
		if a := JoinCheckPart(w, path, []byte(deferred)); len(a.Refusals) != 0 || a.Fault != "" {
			t.Errorf("section mode: got %+v", a)
		}
	})
	t.Run("a party part with no seat directory: a note", func(t *testing.T) {
		w, _ := basetest.World(t)
		path := record.OutputPath(w, "planning-artifacts/s7/shards/stories-party-repair-p1/1.md")
		joinPartTestPut(t, w, path, joinPartTestGood)
		joinPartTestWrote(t, w, "a1", record.OutputName+"/planning-artifacts/s7/tree/a.md")
		a := JoinCheckPart(w, path, []byte(joinPartTestGood))
		if a.Fault != "" || !joinPartTestHas(a.Lines, "NOTE: 1.md is a party repair part but ") {
			t.Errorf("got %+v", a)
		}
	})
	t.Run("a party part whose entry names no seat finding is refused", func(t *testing.T) {
		w, _ := basetest.World(t)
		path := record.OutputPath(w, "planning-artifacts/s7/shards/stories-party-repair-p1/1.md")
		joinPartTestPut(t, w, path, joinPartTestGood)
		joinPartTestPut(t, w, record.OutputPath(w, "party-mode/s7/p-tea.md"), "### F-1 a finding\n")
		joinPartTestWrote(t, w, "a1", record.OutputName+"/planning-artifacts/s7/tree/a.md")
		a := JoinCheckPart(w, path, []byte(joinPartTestGood))
		if a.Fault != "" || len(a.Refusals) == 0 || a.Warnings != 0 {
			t.Errorf("got %+v", a)
		}
	})
}

func TestJoinPartVerb(t *testing.T) {
	const rel = "planning-artifacts/s7/shards/stories-repair-p1/1.md"
	for _, opt := range [][]basetest.Option{nil, {basetest.In("sub/dir")}, {basetest.Installed()}} {
		w, c := basetest.World(t, opt...)
		path := record.OutputPath(w, rel)
		joinPartTestPut(t, w, path, joinPartTestGood)
		joinPartTestWrote(t, w, "a1", record.OutputName+"/planning-artifacts/s7/tree/a.md")
		res := JoinPart(w, []string{path})
		if res.Exit != 0 || !strings.Contains(c.Stdout(), "CHECK-PART: ") || c.Stderr() != "" || res.Values["warnings"] != "0" {
			t.Errorf("exit %d out %q err %q", res.Exit, c.Stdout(), c.Stderr())
		}
	}
	w, c := basetest.World(t)
	path := record.OutputPath(w, rel)
	joinPartTestPut(t, w, path, strings.Replace(joinPartTestGood, "- edit: tree/a.md\n", "", 1))
	res := JoinPart(w, []string{path})
	if res.Exit != 1 || !strings.Contains(c.Stderr(), "REFUSED: 1.md") || strings.Contains(c.Stdout(), "CHECK-PART: ") {
		t.Errorf("refused: exit %d out %q err %q", res.Exit, c.Stdout(), c.Stderr())
	}
	for _, args := range [][]string{nil, {path, path}, {"--x"}, {path + ".none"}, {path[:strings.LastIndexByte(path, '/')]}} {
		w2, c2 := basetest.World(t)
		if res := JoinPart(w2, args); res.Exit != 2 || c2.Stdout() != "" {
			t.Errorf("%q: exit %d out %q", args, res.Exit, c2.Stdout())
		}
	}
}
