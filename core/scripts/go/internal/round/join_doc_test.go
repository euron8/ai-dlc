package round

import (
	"errors"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
	"ai-dlc/internal/shard"
)

// joinDocTestText is a document of three sections, lines 1-7, 8-11 and 12-16. Line 6 cites line 16, and line 10
// holds the text of line 5.
const joinDocTestText = "# Title\n\n## Alpha\nThe first section says what the program is for.\nThe limit is forty requests for each client and hour.\n" +
	"The closing rule is at prd.md:16 of this document.\n\n" +
	"## Beta\nThe second section says who may call the program.\nEvery caller is told: The limit is forty requests for each client and hour.\n\n" +
	"## Gamma\nThe third section says how the program ends.\n\nIt ends when it is told to.\nThe closing rule is that nothing stays open.\n"

const (
	joinDocTestAssembler = "partition-document" + ".s" + "h"
	joinDocTestEdges     = " MOVED-CITE edge(s) from round join-worklist\n"
)

// joinDocTestFS is a file system a test reaches into: each function, when set, runs before the call it names.
type joinDocTestFS struct {
	base.FS
	read  func(path string) error
	write func(path string)
}

func (f *joinDocTestFS) ReadFile(p string) ([]byte, error) {
	if f.read != nil {
		if err := f.read(p); err != nil {
			return nil, err
		}
	}
	return f.FS.ReadFile(p)
}

func (f *joinDocTestFS) WriteFile(p string, data []byte, mode uint32) error {
	if f.write != nil {
		f.write(p)
	}
	return f.FS.WriteFile(p, data, mode)
}

// joinDocTestScene is round one of sprint 7 on one split document, and the lane round after it.
type joinDocTestScene struct {
	t        *testing.T
	w        base.World
	c        *basetest.Control
	fs       *joinDocTestFS
	slot     string // the sprint's planning directory
	slotRel  string // the same as the write ledger spells it
	doc      string
	docReal  string // with no link in it
	dir      string // round one's repair directory
	lane     string // the lane round's
	one, two [2]string
}

func joinDocTestNew(t *testing.T, opts ...basetest.Option) *joinDocTestScene {
	t.Helper()
	w, c := basetest.World(t, opts...)
	s := &joinDocTestScene{t: t, c: c, fs: &joinDocTestFS{FS: w.FS}}
	w.FS = s.fs
	s.w = w
	s.slot, s.slotRel = record.OutputPath(w, "planning-artifacts/s7"), record.OutputName+"/planning-artifacts/s7"
	s.doc, s.dir, s.lane = s.slot+"/prd.md", s.slot+"/shards/prd-repair-p1", s.slot+"/shards/prd-serial-repair-p1"
	s.one = [2]string{s.ago(3600), s.ago(1200)}
	s.two = [2]string{s.ago(1000), s.ago(60)}
	joinPartTestPut(t, w, s.doc, joinDocTestText)
	real, err := base.PhysicalPath(w.FS, w.Cwd, s.doc)
	if err != nil {
		t.Fatal(err)
	}
	s.docReal = real
	if err := w.FS.Mkdir(s.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := shard.PartSplit(w, s.doc, s.dir, "", "")
	if err != nil || got.Serial != "" || len(got.Manifest.Parts()) != 3 {
		t.Fatalf("the split: %+v %v", got, err)
	}
	return s
}

func (s *joinDocTestScene) ago(seconds int) string {
	return s.w.Now().UTC().Add(-time.Duration(seconds) * time.Second).Format(joinStamp)
}

func (s *joinDocTestScene) read(p string) string {
	s.t.Helper()
	data, err := s.w.FS.ReadFile(p)
	if err != nil {
		s.t.Fatal(err)
	}
	return string(data)
}

func (s *joinDocTestScene) there(p string) bool {
	_, err := s.w.FS.Lstat(p)
	return err == nil
}

func (s *joinDocTestScene) copyAt(n string) string  { return s.dir + "/sections/" + n + ".md" }
func (s *joinDocTestScene) copyRel(n string) string { return s.sectionsRel() + "/" + n + ".md" }
func (s *joinDocTestScene) sectionsRel() string     { return s.slotRel + "/shards/prd-repair-p1/sections" }
func (s *joinDocTestScene) record() string          { return s.slot + "/prd-repair-p1.md" }
func (s *joinDocTestScene) laneRecord() string      { return s.slot + "/prd-serial-repair-p1.md" }

// row records an agent's write of a section copy, and its seal.
func (s *joinDocTestScene) row(agent, n string, ago int) {
	s.t.Helper()
	if err := record.ArtifactWriteAppend(s.w, record.ArtifactWrite{TS: s.ago(ago), Path: s.copyRel(n), AgentID: agent, Tool: "Edit"}); err != nil {
		s.t.Fatal(err)
	}
	s.seal(agent, s.copyAt(n))
}

func (s *joinDocTestScene) seal(agent, path string) {
	s.t.Helper()
	got, err := seal.RecordTool(s.w, record.OutputDir(s.w), seal.ToolWrite{Tool: "Edit", FilePath: path, AgentID: agent})
	if err != nil || got.Status != seal.RecordAppended {
		s.t.Fatalf("the seal of %s: %+v %v", path, got, err)
	}
}

// edit is an agent's edit of a section copy.
func (s *joinDocTestScene) edit(agent, n string, ago int, old, now string) {
	s.t.Helper()
	was := s.read(s.copyAt(n))
	if strings.Count(was, old) != 1 {
		s.t.Fatalf("section %s holds %q %d times", n, old, strings.Count(was, old))
	}
	joinPartTestPut(s.t, s.w, s.copyAt(n), strings.Replace(was, old, now, 1))
	s.row(agent, n, ago)
}

// part writes and seals one part; its one entry edits section n.
func (s *joinDocTestScene) part(dir, name, n, fence string) string {
	s.t.Helper()
	text := "### F-" + name + " MAJOR the heading\n- disposition: repaired\n- edit: " + s.copyRel(n) + ":4\n- derivation: none\n" + fence +
		"\n- artifact: " + s.copyRel(n) + "\n- advisor: called\n- derivations: replayed 1\n"
	joinPartTestPut(s.t, s.w, dir+"/"+name+".md", text)
	s.seal("a"+name, dir+"/"+name+".md")
	return text
}

// repaired is round one with a text of its own changed in sections 1 and 3.
func (s *joinDocTestScene) repaired() (parts [2]string, now string) {
	s.edit("a1", "1", 1800, "what the program is for", "why the program is here")
	s.edit("a2", "3", 1700, "how the program ends", "when the program ends")
	parts = [2]string{s.part(s.dir, "1", "1", ""), s.part(s.dir, "2", "3", "")}
	return parts, strings.NewReplacer("what the program is for", "why the program is here", "how the program ends", "when the program ends").Replace(joinDocTestText)
}

// shifted is round one with a replaced text that stands in section 2 too, and a line put into sections 1 and 3.
func (s *joinDocTestScene) shifted() {
	s.edit("a1", "1", 1800, "The limit is forty requests", "One more line.\nThe limit is fifty requests")
	s.edit("a2", "3", 1700, "It ends when", "One more line.\nIt ends when")
	s.part(s.dir, "1", "1", "")
	s.part(s.dir, "2", "3", "")
}

func (s *joinDocTestScene) run(args ...string) (base.Result, string, string) {
	s.t.Helper()
	out, errs := len(s.c.Stdout()), len(s.c.Stderr())
	res := Join(s.w, args)
	return res, s.c.Stdout()[out:], s.c.Stderr()[errs:]
}

func (s *joinDocTestScene) join(extra ...string) (base.Result, string, string) {
	s.t.Helper()
	return s.run(append([]string{"--document", s.doc, s.dir, "--since", s.one[0], "--until", s.one[1]}, extra...)...)
}

func (s *joinDocTestScene) laneJoin(path string) (base.Result, string, string) {
	s.t.Helper()
	return s.run("--sprint", "7", "--artifact", "prd-serial", "--pass", "1", "--artifact-path", path, "--since", s.two[0], "--until", s.two[1])
}

// state is every file a join may write or take away, "(none)" for one that is not there.
func (s *joinDocTestScene) state() (out [][2]string) {
	s.t.Helper()
	for _, p := range []string{s.doc, s.record(), s.laneRecord(), s.dir + "/.join-plan", s.lane + "/.join-plan", s.dir + "/sections/.manifest",
		s.dir + "/sections/.before", s.copyAt("1"), s.copyAt("2"), s.copyAt("3"), record.ArtifactLedgerPath(s.w)} {
		text := "(none)"
		if s.there(p) {
			text = s.read(p)
		}
		out = append(out, [2]string{p, text})
	}
	return out
}

// refused runs a join that is refused with want on standard error and leaves every file as it was.
func (s *joinDocTestScene) refused(exit int, want string, join func() (base.Result, string, string)) {
	s.t.Helper()
	was := s.state()
	res, out, errs := join()
	if res.Exit != exit || out != "" || res.Values != nil || !strings.Contains(errs, "REFUSED: ") || !strings.Contains(errs, want) {
		s.t.Errorf("exit %d (want %d) values %v\nout %s\nerr %s\nwant %s", res.Exit, exit, res.Values, out, errs, want)
	}
	for i, now := range s.state() {
		if now != was[i] {
			s.t.Errorf("%s was changed from\n%s\nto\n%s", now[0], was[i][1], now[1])
		}
	}
}

// done holds a join that went through to its standard output, its values and its plan file.
func (s *joinDocTestScene) done(dir, plan string, values map[string]string, res base.Result, out, errs string) {
	s.t.Helper()
	if want := plan + "PLAN-FILE: " + dir + "/.join-plan\n"; res.Exit != 0 || errs != "" || out != want {
		s.t.Fatalf("exit %d\nerr %s\nout\n%s\nwant\n%s", res.Exit, errs, out, want)
	}
	if got := s.read(dir + "/.join-plan"); got != plan {
		s.t.Errorf("the plan file:\n%s\nwant\n%s", got, plan)
	}
	values["plan_file"] = dir + "/.join-plan"
	for k, want := range values {
		if got, ok := res.Values[k]; !ok || got != want {
			s.t.Errorf("Values[%s] = %q, want %q", k, got, want)
		}
	}
	for k, got := range res.Values {
		if _, ok := values[k]; !ok {
			s.t.Errorf("Values[%s] = %q was not looked for", k, got)
		}
	}
}

func joinDocTestValues(rec, path, lanes, fanin, worklist string) map[string]string {
	return map[string]string{"record": rec, "parts": "2", "writers": "2", "escalated": "0", "lane_artifact": "prd-serial", "lane_pass": "1",
		"lane_artifact_path": path, "lanes": lanes, "fanin": fanin, "worklist": worklist}
}

func TestJoinDocAssembles(t *testing.T) {
	basetest.Beside(t)
	for _, opt := range [][]basetest.Option{nil, {basetest.In("sub/dir")}, {basetest.Installed()}} {
		s := joinDocTestNew(t, opt...)
		parts, now := s.repaired()
		res, out, errs := s.join()
		docRel := s.slotRel + "/prd.md"
		s.done(s.dir, "JOINED: "+s.record()+" (2 parts, 2 writers)\nESCALATED-COUNT: 0\nLANE-ARTIFACT: prd-serial --pass 1\nLANE-ARTIFACT-PATH: "+docRel+
			"\nLANE-EDGES: files, by edit set and 0"+joinDocTestEdges+"LANE: 1 files: "+docRel+" parts: 1.md 2.md\nLANE-COUNT: 1\nFANIN-COUNT: 0\nWORKLIST-COUNT: 0\n",
			joinDocTestValues(s.record(), docRel, "1", "0", "0"), res, out, errs)
		if got := s.read(s.doc); got != now {
			t.Errorf("the document:\n%s", got)
		}
		for _, n := range []string{"1", "2", "3"} {
			if s.there(s.copyAt(n)) {
				t.Errorf("section copy %s is still there", n)
			}
		}
		// The copy from before the repair stays for the serial round.
		if got := s.read(s.dir + "/sections/.before"); got != joinDocTestText {
			t.Errorf("the pre-repair copy:\n%s", got)
		}
		before, after := seal.Sha([]byte(joinDocTestText)), seal.Sha([]byte(now))
		body := s.read(s.record())
		if want := "# prd repair — sprint 7, pass 1 (joined from 2 shard records)\n\nJoined by `round join` from " + s.slotRel + "/shards/prd-repair-p1; window " +
			s.one[0] + " .. " + s.one[1] + ";\nevery section under " + s.sectionsRel() + " was written by exactly one agent in that window;\n" +
			joinDocTestAssembler + ": ASSEMBLED: " + s.docReal + " sha256=" + after + "\n\n- artifact: " + docRel + "\n- artifact_sha_before: " + before +
			"\n- artifact_sha_after: " + after + "\n\n<!-- shard: 1.md -->\n" + parts[0] + "\n<!-- shard: 2.md -->\n" + parts[1] + "\n"; body != want {
			t.Errorf("the record:\n%s\nwant\n%s", body, want)
		}
		read := record.ConvRepairParse([]byte(body))
		if read.Header != 1 || len(read.Shards) != 2 || read.Shards[0].Name != "1.md" || read.Shards[1].Name != "2.md" || len(read.Entries) != 2 ||
			read.Triples[0].Artifact != docRel || read.Triples[0].Before != before || read.Triples[0].After != after || read.Assembled != after {
			t.Errorf("the reader of repair records read %+v", read)
		}
		s.refused(1, s.record()+" already exists; a join never overwrites a repair record. Its serial plan", func() (base.Result, string, string) { return s.join() })
	}
}

// The document may be named from the project root.
func TestJoinDocFromTheRoot(t *testing.T) {
	basetest.Beside(t)
	s := joinDocTestNew(t, basetest.In("sub/dir"))
	_, now := s.repaired()
	s.doc = s.slotRel + "/prd.md"
	res, _, errs := s.join()
	if res.Exit != 0 || errs != "" || s.read(s.docReal) != now {
		t.Errorf("exit %d err %s", res.Exit, errs)
	}
}

// keep is round one joined with its section copies kept.
func (s *joinDocTestScene) keep() (now string) {
	s.t.Helper()
	_, now = s.repaired()
	res, out, errs := s.join("--keep-sections")
	sec := s.sectionsRel()
	s.done(s.dir, "JOINED: "+s.record()+" (2 parts, 2 writers)\nESCALATED-COUNT: 0\nLANE-ARTIFACT: prd-serial --pass 1\nLANE-ARTIFACT-PATH: "+sec+
		"\nLANE-SECTIONS: kept -- lanes edit "+sec+"/<n>.md, section-local lines; the lane join (--artifact prd-serial --pass 1 --artifact-path "+sec+
		") reassembles the document once\nLANE-EDGES: files, by edit set and 0"+joinDocTestEdges+"LANE: 1 files: "+sec+"/1.md parts: 1.md\nLANE: 2 files: "+sec+
		"/3.md parts: 2.md\nLANE-COUNT: 2\nFANIN-COUNT: 0\nWORKLIST-COUNT: 0\n", joinDocTestValues(s.record(), sec, "2", "0", "0"), res, out, errs)
	if got := s.read(s.doc); got != now {
		s.t.Errorf("the document:\n%s", got)
	}
	if got := s.read(s.copyAt("1")) + s.read(s.copyAt("2")) + s.read(s.copyAt("3")); got != now {
		s.t.Errorf("the kept copies:\n%s", got)
	}
	return now
}

func TestJoinDocLaneRound(t *testing.T) {
	basetest.Beside(t)
	const old, text = "who may call the program", "who must call the program"
	fence := func(s *joinDocTestScene, count string) string {
		return "\n```derived\n$ grep -c 'must call' " + s.slotRel + "/prd.md\n" + count + "\n```\n"
	}
	head := func(s *joinDocTestScene, parts int, owner, word, from, now string) string {
		return "# prd-serial repair — sprint 7, pass 1 (joined from 1 shard records)\n\nJoined by `round join` from " + s.slotRel +
			"/shards/prd-serial-repair-p1; window " + s.two[0] + " .. " + s.two[1] + ";\n" + owner + ";\n" + joinDocTestAssembler + ": " + word + ": " +
			s.docReal + " sha256=" + now + " from=" + from + "\n\n"
	}
	values := func(s *joinDocTestScene, writers string) map[string]string {
		return map[string]string{"record": s.laneRecord(), "parts": "1", "writers": writers, "escalated": "0"}
	}
	t.Run("a lane's edit reaches the document", func(t *testing.T) {
		s := joinDocTestNew(t)
		was := s.keep()
		s.edit("a3", "2", 500, old, text)
		part := s.part(s.lane, "1", "2", fence(s, "1")) // holds over the document as reassembled, not before
		res, out, errs := s.laneJoin(s.sectionsRel())
		s.done(s.lane, "JOINED: "+s.laneRecord()+" (1 parts, 1 writers)\nESCALATED-COUNT: 0\n", values(s, "1"), res, out, errs)
		now := strings.Replace(was, old, text, 1)
		if got := s.read(s.doc); got != now {
			t.Errorf("the document:\n%s", got)
		}
		from, to := seal.Sha([]byte(was)), seal.Sha([]byte(now))
		want := head(s, 1, "every section copy written under "+s.sectionsRel()+" was written by exactly one agent in that window", "REASSEMBLED", from, to) +
			"- artifact: " + s.slotRel + "/prd.md\n- artifact_sha_before: " + from + "\n- artifact_sha_after: " + to + "\n\n<!-- shard: 1.md -->\n" + part + "\n"
		if got := s.read(s.laneRecord()); got != want {
			t.Errorf("the record:\n%s\nwant\n%s", got, want)
		}
		if s.there(s.copyAt("2")) {
			t.Error("a section copy is still there")
		}
	})
	t.Run("another repository's GIT_DIR, then the project's own", func(t *testing.T) {
		s := joinDocTestNew(t)
		was := s.keep()
		s.edit("a3", "2", 500, old, text)
		s.part(s.lane, "1", "2", fence(s, "1"))
		plain, twin := s.w, basetest.Twin(t, s.w)
		s.w = basetest.Inherit(plain, "GIT_DIR", twin)
		res, _, errs := s.laneJoin(s.sectionsRel())
		if res.Exit != 2 || !strings.Contains(errs, "GIT_DIR names") || s.read(s.doc) != was || s.there(s.laneRecord()) || !s.there(s.copyAt("2")) {
			t.Errorf("exit %d, the document changed %v: %s", res.Exit, s.read(s.doc) != was, errs)
		}
		s.w = basetest.Inherit(plain, "GIT_DIR", s.w.Root+"/.git")
		if res, _, errs := s.laneJoin(s.sectionsRel()); res.Exit != 0 || s.read(s.doc) == was {
			t.Errorf("the project's own: exit %d: %s", res.Exit, errs)
		}
	})
	t.Run("a derivation that does not hold over the reassembled document, then its correction", func(t *testing.T) {
		s := joinDocTestNew(t)
		was := s.keep()
		s.edit("a3", "2", 500, old, text)
		s.part(s.lane, "1", "2", fence(s, "0"))
		res, out, errs := s.laneJoin(s.sectionsRel())
		if res.Exit != 1 || out != "" || res.Values != nil || !strings.Contains(errs, "derivation-stale: "+s.lane+"/1.md:") ||
			!strings.Contains(errs, "REFUSED: "+s.slotRel+"/prd.md is reassembled, and these parts of "+s.slotRel+"/shards/prd-serial-repair-p1 carry a derivation that does not hold over it") ||
			!strings.Contains(errs, "the command): 1.md. No repair record was written.") ||
			!strings.Contains(errs, "and run `"+tByEngine(tBriefEngine(s.w), WaitMarkVerb, "<the part>", "<step>", WaitRemediatorSeat, "<shard>", "findings=<n>")+"`") {
			t.Fatalf("exit %d out %s\nerr %s", res.Exit, out, errs)
		}
		if s.there(s.laneRecord()) || s.there(s.lane+"/.join-plan") {
			t.Error("a record or a plan was written")
		}
		// The same join again, once the part is right, finishes from the document as it is.
		s.part(s.lane, "1", "2", fence(s, "1"))
		res, out, errs = s.laneJoin(s.sectionsRel())
		s.done(s.lane, "JOINED: "+s.laneRecord()+" (1 parts, 1 writers)\nESCALATED-COUNT: 0\n", values(s, "1"), res, out, errs)
		from, to := seal.Sha([]byte(was)), seal.Sha([]byte(strings.Replace(was, old, text, 1)))
		if got := s.read(s.laneRecord()); !strings.Contains(got, ": UNCHANGED: "+s.docReal+" sha256="+to+" from="+from+"\n\n- artifact: "+s.slotRel+
			"/prd.md\n- artifact_sha_before: "+from+"\n- artifact_sha_after: "+to+"\n") {
			t.Errorf("the record:\n%s", got)
		}
	})
	t.Run("a derivation that gives no verdict", func(t *testing.T) {
		s := joinDocTestNew(t)
		s.keep()
		s.edit("a3", "2", 500, old, text)
		s.part(s.lane, "1", "2", fence(s, "1"))
		run := s.w.Run
		s.w.Run = func(c base.Cmd) base.Out {
			if len(c.Argv) > 0 && c.Argv[0] == "git" {
				return run(c)
			}
			return base.Out{Err: errors.New("no process")}
		}
		res, out, errs := s.laneJoin(s.sectionsRel())
		if res.Exit != 2 || out != "" || !strings.Contains(errs, "gave no verdict (1 not run") || s.there(s.laneRecord()) {
			t.Errorf("exit %d out %s\nerr %s", res.Exit, out, errs)
		}
	})
	t.Run("no copy edited: a record with no repair link of the document", func(t *testing.T) {
		s := joinDocTestNew(t)
		was := s.keep()
		part := "### F-1 MAJOR the heading\n- disposition: skipped\n- edit: n/a\n- derivation: none\n\n- advisor: called\n- derivations: replayed 1\n"
		joinPartTestPut(t, s.w, s.lane+"/1.md", part)
		s.refused(1, "1.md has no ledger row, so its writer is unknown", func() (base.Result, string, string) { return s.laneJoin(s.sectionsRel()) })
		if err := record.ArtifactWriteAppend(s.w, record.ArtifactWrite{TS: s.ago(400), Path: s.slotRel + "/shards/prd-serial-repair-p1/1.md", AgentID: "a3", Tool: "Write"}); err != nil {
			t.Fatal(err)
		}
		res, out, errs := s.laneJoin(s.sectionsRel())
		s.done(s.lane, "JOINED: "+s.laneRecord()+" (1 parts, 0 writers)\nESCALATED-COUNT: 0\n", values(s, "0"), res, out, errs)
		got := s.read(s.laneRecord())
		if sha := seal.Sha([]byte(was)); !strings.HasSuffix(got, ": REASSEMBLED: "+s.docReal+" sha256="+sha+" from="+sha+"\n\n<!-- shard: 1.md -->\n"+part+"\n") ||
			len(record.ConvRepairParse([]byte(got)).Triples) != 0 || s.read(s.doc) != was {
			t.Errorf("the record:\n%s", got)
		}
	})
	t.Run("refused, and nothing written", func(t *testing.T) {
		s := joinDocTestNew(t)
		s.keep()
		s.edit("a3", "2", 500, old, text)
		s.part(s.lane, "1", "2", "")
		s.refused(1, "run it again with --artifact-path "+s.sectionsRel(), func() (base.Result, string, string) { return s.laneJoin(s.slotRel) })
		route := s.lane + "/.findings-partition"
		joinPartTestPut(t, s.w, route, record.JoinPartitionHeader+"\nserial\t1.md#F-9\t-\n")
		s.refused(1, route+" exists in a lane round's shard dir", func() (base.Result, string, string) { return s.laneJoin(s.sectionsRel()) })
		if err := s.w.FS.Remove(route); err != nil {
			t.Fatal(err)
		}
		// A kept copy that no part cites and that is not the bytes its last write sealed.
		if err := s.w.FS.Append(s.copyAt("3"), []byte("late\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		s.refused(1, s.copyAt("3")+" ", func() (base.Result, string, string) { return s.laneJoin(s.sectionsRel()) })
	})
	t.Run("the copies of a round that was never split", func(t *testing.T) {
		s := joinDocTestNew(t)
		s.part(s.lane, "1", "2", "")
		if err := s.w.FS.Remove(s.dir + "/sections/.manifest"); err != nil {
			t.Fatal(err)
		}
		s.refused(1, "no split manifest at "+s.dir+"/sections/.manifest; --artifact-path "+s.sectionsRel(),
			func() (base.Result, string, string) { return s.laneJoin(s.sectionsRel()) })
	})
}

func TestJoinDocRouteFile(t *testing.T) {
	s := joinDocTestNew(t)
	s.repaired()
	route := s.dir + "/.findings-partition"
	joinPartTestPut(t, s.w, route, record.JoinPartitionHeader+"\nserial\t1.md#F-9\n")
	s.refused(1, route+":2: a route line is exactly three TAB-separated fields", func() (base.Result, string, string) { return s.join() })
	joinPartTestPut(t, s.w, route, record.JoinPartitionHeader+"\nserial\t1.md#F-9\t-\n")
	res, out, errs := s.join()
	if res.Exit != 0 || errs != "" || !strings.Contains(out, "\nESCALATED-COUNT: 0\nCROSS-COUNT: 1\nLANE-ARTIFACT: ") || res.Values["cross"] != "1" ||
		!strings.Contains(out, "\nFANIN: CROSS: 1.md#F-9 files: - (lanes out)\nLANE-COUNT: 1\nFANIN-COUNT: 1\n") || !strings.HasPrefix(out, s.read(s.dir+"/.join-plan")) {
		t.Errorf("exit %d values %v\nout %s\nerr %s", res.Exit, res.Values, out, errs)
	}
}

func TestJoinDocWorklist(t *testing.T) {
	basetest.Beside(t)
	const text = `HIT "The limit is forty requests for each client and hour." at `
	head := func(s *joinDocTestScene) string {
		return "JOINED: " + s.record() + " (2 parts, 2 writers)\nESCALATED-COUNT: 0\nLANE-ARTIFACT: prd-serial --pass 1\nLANE-ARTIFACT-PATH: "
	}
	t.Run("the document's lines, in the one lane", func(t *testing.T) {
		s := joinDocTestNew(t)
		s.shifted()
		res, out, errs := s.join()
		doc := s.slotRel + "/prd.md"
		s.done(s.dir, head(s)+doc+"\nLANE-EDGES: files, by edit set and 1"+joinDocTestEdges+"LANE: 1 files: "+doc+" parts: 1.md 2.md\nLANE-ITEM: 1 "+text+doc+
			":11\nLANE-ITEM: 1 MOVED-CITE "+doc+":7  prd.md:16 -> 18\nLANE-COUNT: 1\nFANIN-COUNT: 0\nWORKLIST-COUNT: 2\n",
			joinDocTestValues(s.record(), doc, "1", "0", "2"), res, out, errs)
		if s.read(s.dir+"/sections/.before") != joinDocTestText {
			t.Error("the pre-repair copy was taken away")
		}
	})
	t.Run("each copy's own lines, the cite joins two copies, the hit is in no lane", func(t *testing.T) {
		s := joinDocTestNew(t)
		s.shifted()
		res, out, errs := s.join("--keep-sections")
		sec := s.sectionsRel()
		s.done(s.dir, head(s)+sec+"\nLANE-SECTIONS: kept -- lanes edit "+sec+"/<n>.md, section-local lines; the lane join (--artifact prd-serial --pass 1 --artifact-path "+sec+
			") reassembles the document once\nLANE-EDGES: files, by edit set and 1"+joinDocTestEdges+"LANE: 1 files: "+sec+"/1.md "+sec+"/3.md parts: 1.md 2.md\nLANE-ITEM: 1 MOVED-CITE "+
			sec+"/1.md:7  "+sec+"/3.md:5 -> 6 \"The closing rule is at prd.md:16 of this document.\"\nFANIN: "+text+sec+"/2.md:3 (lanes out)\nLANE-COUNT: 1\nFANIN-COUNT: 1\nWORKLIST-COUNT: 2\n",
			joinDocTestValues(s.record(), sec, "1", "1", "2"), res, out, errs)
		if s.read(s.dir+"/sections/.before") != joinDocTestText {
			t.Error("the pre-repair copy was taken away")
		}
	})
	t.Run("no worklist: one lane, and one item that says why", func(t *testing.T) {
		for _, keep := range [][]string{nil, {"--keep-sections"}} {
			s := joinDocTestNew(t)
			s.repaired()
			s.fs.read = func(p string) error {
				if strings.HasSuffix(p, "/.before") && s.there(s.record()) {
					return errors.New("the disk failed")
				}
				return nil
			}
			res, out, _ := s.join(keep...)
			if res.Exit != 0 || !strings.Contains(out, "\nLANE-EDGES: UNASSESSED -- the worklist did not run clean (exit 2: ERROR: the disk failed); every file is ONE lane\n") ||
				!strings.Contains(out, "\nLANE-ITEM: 1 WORKLIST UNASSESSED: exit 2: ERROR: the disk failed -- grep each replaced text") || strings.Contains(out, "LANE-SECTIONS: ") ||
				!strings.HasSuffix(out, "\nLANE-COUNT: 1\nFANIN-COUNT: 0\nWORKLIST-COUNT: 1\nPLAN-FILE: "+s.dir+"/.join-plan\n") {
				t.Errorf("%v: exit %d\n%s", keep, res.Exit, out)
			}
		}
	})
	t.Run("no pre-repair copy: one lane, and one item that names the document", func(t *testing.T) {
		s := joinDocTestNew(t)
		s.repaired()
		if err := s.w.FS.Remove(s.dir + "/sections/.before"); err != nil {
			t.Fatal(err)
		}
		res, out, errs := s.join("--keep-sections")
		if res.Exit != 0 || errs != "" || !strings.Contains(out, ": UNASSESSABLE "+s.slotRel+"/prd.md: no pre-repair copy at ") || strings.Contains(out, "LANE-SECTIONS: ") ||
			!strings.Contains(out, "\nLANE-COUNT: 1\nFANIN-COUNT: 0\nWORKLIST-COUNT: 1\n") {
			t.Errorf("exit %d err %s\n%s", res.Exit, errs, out)
		}
	})
}

func TestJoinDocRefuses(t *testing.T) {
	basetest.Beside(t)
	window := func(s *joinDocTestScene) []string { return []string{"--since", s.one[0], "--until", s.one[1]} }
	for _, c := range []struct {
		name string
		exit int
		want string
		run  func(s *joinDocTestScene) (base.Result, string, string)
	}{
		{"a document that is not the split's", 1, " was split from (", func(s *joinDocTestScene) (base.Result, string, string) {
			joinPartTestPut(s.t, s.w, s.slot+"/other.md", joinDocTestText)
			return s.run(append([]string{"--document", s.slot + "/other.md", s.dir}, window(s)...)...)
		}},
		{"a document that is not there", 1, "/none.md is not a file", func(s *joinDocTestScene) (base.Result, string, string) {
			return s.run(append([]string{"--document", s.slot + "/none.md", s.dir}, window(s)...)...)
		}},
		{"a repair directory that is another round's", 1, "the one --sprint/--artifact/--pass name", func(s *joinDocTestScene) (base.Result, string, string) {
			other := s.slot + "/shards/epics-repair-p1"
			if err := s.w.FS.Mkdir(other, 0o755); err != nil {
				s.t.Fatal(err)
			}
			return s.run(append([]string{"--document", s.doc, other, "--artifact", "prd"}, window(s)...)...)
		}},
		{"copies kept without a document", 2, "--keep-sections applies with --document only", func(s *joinDocTestScene) (base.Result, string, string) {
			return s.run(append([]string{"--sprint", "7", "--artifact", "prd", "--pass", "1", "--artifact-path", s.slotRel, "--keep-sections"}, window(s)...)...)
		}},
		{"a split document joined as files", 1, "was split by section", func(s *joinDocTestScene) (base.Result, string, string) {
			return s.run(append([]string{"--sprint", "7", "--artifact", "prd", "--pass", "1", "--artifact-path", s.slotRel}, window(s)...)...)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := joinDocTestNew(t)
			s.repaired()
			s.refused(c.exit, c.want, func() (base.Result, string, string) { return c.run(s) })
		})
	}
	for _, c := range []struct {
		name, want string
		spoil      func(s *joinDocTestScene)
	}{
		{"no manifest", "REFUSED: no split manifest at ", func(s *joinDocTestScene) {
			if err := s.w.FS.Remove(s.dir + "/sections/.manifest"); err != nil {
				s.t.Fatal(err)
			}
		}},
		{"one copy, two writers", "sections/1.md was written by more than one agent in the window: a1, a9", func(s *joinDocTestScene) { s.row("a9", "1", 1500) }},
		{"a copy no part cites", "sections/2.md was written in the window by a9 and is cited by no shard record", func(s *joinDocTestScene) { s.row("a9", "2", 1500) }},
		{"a copy changed after its seal", "sections/1.md ", func(s *joinDocTestScene) {
			if err := s.w.FS.Append(s.copyAt("1"), []byte("late\n"), 0o644); err != nil {
				s.t.Fatal(err)
			}
		}},
		{"a document written in place", "did not assemble; no repair record was written", func(s *joinDocTestScene) {
			if err := s.w.FS.Append(s.doc, []byte("late\n"), 0o644); err != nil {
				s.t.Fatal(err)
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := joinDocTestNew(t)
			s.repaired()
			c.spoil(s)
			s.refused(1, c.want, func() (base.Result, string, string) { return s.join() })
		})
	}
}

// A record that another run writes while this one assembles stays that run's.
func TestJoinDocRecordWrittenMeanwhile(t *testing.T) {
	s := joinDocTestNew(t)
	s.repaired()
	s.fs.write = func(p string) {
		if p == s.docReal {
			joinPartTestPut(t, s.w, s.record(), "another run's\n")
		}
	}
	res, out, errs := s.join()
	if res.Exit != 1 || out != "" || !strings.Contains(errs, s.record()+" already exists; a join never overwrites a repair record. No plan file is at ") {
		t.Errorf("exit %d out %s err %s", res.Exit, out, errs)
	}
	if got := s.read(s.record()); got != "another run's\n" || s.there(s.dir+"/.join-plan") {
		t.Errorf("the record:\n%s", got)
	}
}
