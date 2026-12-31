package round

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// joinTestScene is a files round of sprint 7: one part, citing one file a dispatched agent wrote in the window.
type joinTestScene struct {
	t    *testing.T
	w    base.World
	c    *basetest.Control
	slot string // the sprint's planning directory
	dir  string // the repair directory
	args []string
}

func joinTestNew(t *testing.T, opts ...basetest.Option) *joinTestScene {
	t.Helper()
	w, c := basetest.World(t, opts...)
	return joinTestOver(t, w, c)
}

// joinTestNewToChange is joinTestNew for a test that then commits to the project.
func joinTestNewToChange(t *testing.T, why basetest.WhyChange, opts ...basetest.Option) *joinTestScene {
	t.Helper()
	w, c := basetest.WorldToChange(t, why, opts...)
	return joinTestOver(t, w, c)
}

// joinTestLaid is where a scene's sprint and repair directory are, and the words of its first join.
func joinTestLaid(w base.World) (slot, dir string, args []string) {
	slot = record.OutputPath(w, "planning-artifacts/s7")
	at := w.Now().UTC()
	since, until := at.Add(-3600e9).Format(joinStamp), at.Add(-60e9).Format(joinStamp)
	return slot, slot + "/shards/stories-repair-p1", []string{"--sprint", "7", "--artifact", "stories", "--pass", "1",
		"--artifact-path", record.OutputName + "/planning-artifacts/s7", "--since", since, "--until", until}
}

// joinTestFirstWrite is when the scene's first write was.
func joinTestFirstWrite(w base.World) string { return w.Now().UTC().Add(-1800e9).Format(joinStamp) }

func joinTestWrote(w base.World, agent, file, ts string) error {
	return record.ArtifactWriteAppend(w, record.ArtifactWrite{TS: ts, Path: record.OutputName + "/planning-artifacts/s7/" + file, AgentID: agent, Tool: "Write"})
}

// joinTestOver is the scene in a project that is there.
func joinTestOver(t *testing.T, w base.World, c *basetest.Control) *joinTestScene {
	t.Helper()
	s := &joinTestScene{t: t, w: w, c: c}
	s.slot, s.dir, s.args = joinTestLaid(w)
	joinPartTestPut(t, w, s.dir+"/1.md", joinPartTestGood)
	s.wrote("a1", "tree/a.md", joinTestFirstWrite(w))
	return s
}

func (s *joinTestScene) wrote(agent, file, ts string) {
	s.t.Helper()
	err := joinTestWrote(s.w, agent, file, ts)
	if err != nil {
		s.t.Fatal(err)
	}
}

func (s *joinTestScene) join(extra ...string) (base.Result, string, string) {
	s.t.Helper()
	res := Join(s.w, append(append([]string{}, s.args...), extra...))
	return res, s.c.Stdout(), s.c.Stderr()
}

func TestJoinFilesRound(t *testing.T) {
	for _, opt := range [][]basetest.Option{nil, {basetest.In("sub/dir")}, {basetest.Installed()}} {
		s := joinTestNew(t, opt...)
		res, out, errs := s.join()
		if res.Exit != 0 || errs != "" {
			t.Fatalf("exit %d\nout %s\nerr %s", res.Exit, out, errs)
		}
		rec := s.slot + "/stories-repair-p1.md"
		for _, want := range []string{"JOINED: " + rec + " (1 parts, 1 writers)\n", "ESCALATED-COUNT: 0\n", "LANE-ARTIFACT: stories-serial --pass 1\n",
			"PLAN-FILE: " + s.dir + "/.join-plan\n"} {
			if !strings.Contains(out, want) {
				t.Errorf("standard output lacks %q:\n%s", want, out)
			}
		}
		for k, want := range map[string]string{"record": rec, "plan_file": s.dir + "/.join-plan", "parts": "1", "writers": "1", "escalated": "0",
			"lane_artifact": "stories-serial", "lane_pass": "1"} {
			if res.Values[k] != want {
				t.Errorf("Values[%s] = %q, want %q", k, res.Values[k], want)
			}
		}
		body, err := s.w.FS.ReadFile(rec)
		if err != nil {
			t.Fatal(err)
		}
		head := "# stories repair — sprint 7, pass 1 (joined from 1 shard records)\n\nJoined by `round join` from "
		if !strings.HasPrefix(string(body), head) || !strings.Contains(string(body), "\n<!-- shard: 1.md -->\n"+joinPartTestGood+"\n") {
			t.Errorf("the record:\n%s", body)
		}
		// The plan file holds the printed plan and not the line that names it.
		plan, err := s.w.FS.ReadFile(s.dir + "/.join-plan")
		if err != nil || !strings.HasPrefix(out, string(plan)) || strings.Contains(string(plan), "PLAN-FILE:") || !strings.HasPrefix(string(plan), "JOINED: ") {
			t.Errorf("the plan file (%v):\n%s", err, plan)
		}
		// The record is read by the reader of repair records as one joined record of one part.
		read := record.ConvRepairParse(body)
		if len(read.Shards) != 1 || read.Shards[0].Name != "1.md" || len(read.Entries) != 1 {
			t.Errorf("the reader of repair records read %+v", read)
		}
		// A second join never overwrites the record, and names the plan file.
		s2 := Join(s.w, s.args)
		if s2.Exit != 1 || !strings.Contains(s.c.Stderr(), "already exists; a join never overwrites a repair record. Its serial plan") {
			t.Errorf("second join: exit %d err %s", s2.Exit, s.c.Stderr())
		}
		if again, _ := s.w.FS.ReadFile(rec); string(again) != string(body) {
			t.Error("the second join changed the record")
		}
	}
}

func TestJoinRefusesAndWritesNothing(t *testing.T) {
	gone := func(s *joinTestScene) {
		s.t.Helper()
		for _, p := range []string{s.slot + "/stories-repair-p1.md", s.dir + "/.join-plan"} {
			if _, err := s.w.FS.Lstat(p); err == nil {
				s.t.Errorf("%s was written", p)
			}
		}
	}
	t.Run("a file written in the window that no part cites", func(t *testing.T) {
		s := joinTestNew(t)
		s.wrote("a2", "tree/b.md", s.w.Now().UTC().Add(-1700e9).Format(joinStamp))
		res, out, errs := s.join()
		if res.Exit != 1 || !strings.Contains(errs, "tree/b.md was written in the window by a2 and is cited by no shard record") || strings.Contains(out, "JOINED:") {
			t.Errorf("exit %d out %s err %s", res.Exit, out, errs)
		}
		gone(s)
	})
	t.Run("a part without its repair fields", func(t *testing.T) {
		s := joinTestNew(t)
		joinPartTestPut(t, s.w, s.dir+"/1.md", strings.Replace(joinPartTestGood, "- derivation: none\n", "", 1))
		res, _, errs := s.join()
		if res.Exit != 1 || !strings.Contains(errs, "REFUSED: 1.md") {
			t.Errorf("exit %d err %s", res.Exit, errs)
		}
		gone(s)
	})
	t.Run("no part, no ledger, a section split", func(t *testing.T) {
		s := joinTestNew(t)
		if err := s.w.FS.Remove(s.dir + "/1.md"); err != nil {
			t.Fatal(err)
		}
		if res, _, errs := s.join(); res.Exit != 1 || !strings.Contains(errs, "REFUSED: no shard records at "+s.dir+"/*.md") {
			t.Errorf("no part: exit %d err %s", res.Exit, errs)
		}
		s = joinTestNew(t)
		if err := s.w.FS.Remove(record.ArtifactLedgerPath(s.w)); err != nil {
			t.Fatal(err)
		}
		if res, _, errs := s.join(); res.Exit != 1 || !strings.Contains(errs, "REFUSED: no write ledger at ") {
			t.Errorf("no ledger: exit %d err %s", res.Exit, errs)
		}
		s = joinTestNew(t)
		joinPartTestPut(t, s.w, s.dir+"/sections/.manifest", "x\n")
		if res, _, errs := s.join(); res.Exit != 1 || !strings.Contains(errs, "was split by section") {
			t.Errorf("split: exit %d err %s", res.Exit, errs)
		}
		gone(s)
	})
	t.Run("arguments that cannot be taken, and a ledger that cannot be read as rows", func(t *testing.T) {
		s := joinTestNew(t)
		if res, out, _ := s.join("--nope"); res.Exit != 2 || out != "" {
			t.Errorf("exit %d out %s", res.Exit, out)
		}
		if err := s.w.FS.Append(record.ArtifactLedgerPath(s.w), []byte("not json\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if res, _, errs := s.join(); res.Exit != 2 || !strings.Contains(errs, "not a JSON object") {
			t.Errorf("exit %d err %s", res.Exit, errs)
		}
		gone(s)
	})
}

// The record a join wrote carries the join's own seal row, and a record changed after it is refused by the
// record checks before anything reads it.
func TestJoinSealsItsRecord(t *testing.T) {
	s := joinTestNew(t)
	if res, out, errs := s.join(); res.Exit != 0 || errs != "" {
		t.Fatalf("exit %d out %s err %s", res.Exit, out, errs)
	}
	rec := s.slot + "/stories-repair-p1.md"
	led, err := s.w.FS.ReadFile(record.ArtifactLedgerPath(s.w))
	if err != nil || !strings.Contains(string(led), `"program:`+joinProgram+`"`) {
		t.Fatalf("no seal row of the join in the ledger (%v):\n%s", err, led)
	}
	if res := JoinRecordEscalations(s.w, []string{"--sprint", "7", rec}); res.Exit != 0 || !strings.Contains(s.c.Stdout(), "ESCALATED-COUNT: 0 (0 closed") {
		t.Errorf("the record as written: exit %d out %s err %s", res.Exit, s.c.Stdout(), s.c.Stderr())
	}
	if err := s.w.FS.Append(rec, []byte("more\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w2, c2 := s.w, s.c
	if res := JoinRecordEscalations(w2, []string{"--sprint", "7", rec}); res.Exit != 1 || !strings.Contains(c2.Stderr(), "REFUSED: "+rec+" ") {
		t.Errorf("the record changed: exit %d err %s", res.Exit, c2.Stderr())
	}
}
