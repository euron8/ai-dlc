package round

import (
	"fmt"
	"maps"
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
	"ai-dlc/internal/shard"
)

// The subject's files, from the project root.
const (
	joinSubjTestPlan   = record.OutputName + "/" + "planning-artifacts"
	joinSubjTestSlot   = joinSubjTestPlan + "/s7"
	joinSubjTestPRD    = joinSubjTestPlan + "/prd.md"
	joinSubjTestBrief  = joinSubjTestPlan + "/product-brief.md"
	joinSubjTestImpact = joinSubjTestPlan + "/architecture-impact.md"
	joinSubjTestKernel = record.OutputName + "/specs/s7/k"
	joinSubjTestSpec   = joinSubjTestKernel + "/SPEC.md"
	joinSubjTestLog    = joinSubjTestKernel + "/" + record.JoinMemlogName
	joinSubjTestMF     = joinSubjTestSlot + "/requirements-subject" + ".md"
	joinSubjTestLogOld = "- (decision) a\n"
	joinSubjTestLinked = "sub/state" // where a linked state directory really is
	joinSubjTestProg   = "`round join`"
)

// joinSubjTestScene is a subject round of sprint 7: a base commit, a subject changed after it, and its split.
type joinSubjTestScene struct {
	t     *testing.T
	w     base.World
	c     *basetest.Control
	head  string // the base commit
	name  string // the repair directory's name, and the record's without its ending
	split record.PartSubjectSplit
	pass  string
	extra []string
	lead  string // what is printed before the plan and not filed
}

// joinSubjTestSetup is what one scene differs in.
type joinSubjTestSetup struct {
	name, pass string
	extra      []string
	four       bool // the manifest names four files
	specSame   bool // the spec is what the base holds
	brief      bool // the brief is a long file too, two of its sections changed
	flat       bool // the PRD is too short to be cut
	linked     bool // the state directory is a link into the project
	installed  bool
	commits    bool              // the test commits after the scene is made
	opts       []basetest.Option // of this test's copy
}

func joinSubjTestDoc() string {
	doc := "# PRD\n"
	for i := 1; i <= 5; i++ {
		doc += fmt.Sprintf("\n## H%d\n\n", i)
		for j := 1; j <= 30; j++ {
			doc += fmt.Sprintf("requirement %d.%02d says what the product does and no more\n", i, j)
		}
	}
	return doc
}

// joinSubjTestDocuments is what the base commit holds, by path from the project root.
func joinSubjTestDocuments(flat, long bool) map[string]string {
	prd, brief := joinSubjTestDoc(), "# Brief\n\nwhy the product is wanted at all\n"
	if flat {
		prd = "# PRD\n\nwhat is built, in short\n"
	}
	if long {
		brief = joinSubjTestDoc()
	}
	return map[string]string{
		joinSubjTestPRD:                 prd,
		joinSubjTestSpec:                "# Spec\n\nwhat is wanted, said once and said in full here\n",
		joinSubjTestLog:                 joinSubjTestLogOld,
		joinSubjTestBrief:               brief,
		joinSubjTestImpact:              "# Impact\n\nwhat the product does to the rest\n",
		joinSubjTestSlot + "/notes.txt": "the sprint's directory\n",
	}
}

// joinSubjMade is the project with the default documents committed. A scene that is not flat, not of a long brief, not linked and not installed
// begins from it.
var joinSubjMade = basetest.Prepare(func(m *basetest.Making) error {
	w := m.World
	for rel, text := range joinSubjTestDocuments(false, false) {
		path := w.Root + "/" + rel
		if err := w.FS.Mkdir(path[:strings.LastIndexByte(path, '/')], 0o755); err != nil {
			return err
		}
		if err := w.FS.WriteFile(path, []byte(text), 0o644); err != nil {
			return err
		}
	}
	date := "2020-01-01T00:00:00Z"
	for _, args := range [][]string{{"add", "-A", "-f"}, {"commit", "-q", "-m", "x"}} {
		out := w.Run(base.Cmd{Dir: w.Root, Env: []string{"GIT_COMMITTER_DATE=" + date, "GIT_AUTHOR_DATE=" + date},
			Argv: append([]string{"git", "-c", "user.name=t", "-c", "user.email=t@localhost"}, args...)})
		if out.Err != nil || out.Exit != 0 {
			return fmt.Errorf("git %v: %v %s", args, out.Err, out.Stderr)
		}
	}
	return nil
})

func joinSubjTestNew(t *testing.T, in joinSubjTestSetup) *joinSubjTestScene {
	t.Helper()
	var w base.World
	var c *basetest.Control
	shared := !in.flat && !in.brief && !in.linked && !in.installed
	switch {
	case !shared:
		opts := in.opts
		if in.installed {
			opts = append(opts, basetest.Installed())
		}
		w, c = basetest.WorldToChange(t, basetest.OnlyThisTest, opts...)
	case in.commits:
		w, c, _ = joinSubjMade.CopyToChange(t, basetest.OnlyThisTest, in.opts...)
	default:
		w, c, _ = joinSubjMade.Copy(t, in.opts...)
	}
	s := &joinSubjTestScene{t: t, w: w, c: c, name: in.name, pass: in.pass, extra: in.extra}
	if s.name == "" {
		s.name, s.pass = "requirements-repair-p1", "1"
	}
	if !shared {
		if in.linked {
			if err := w.FS.Mkdir(s.at(joinSubjTestLinked), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(joinSubjTestLinked, s.at(record.OutputName)); err != nil {
				t.Fatal(err)
			}
		}
		for rel, text := range joinSubjTestDocuments(in.flat, in.brief) {
			s.put(rel, text)
		}
		s.commit()
	}
	s.head = joinTrimEnd(string(base.Git(w, w.Root, "rev-parse", "HEAD").Stdout))
	// The reviewed text: two sections of each long file and, unless told otherwise, the spec.
	copies := 0
	for file, long := range map[string]bool{joinSubjTestPRD: !in.flat, joinSubjTestBrief: in.brief} {
		if long {
			s.change(file, "requirement 2.05 says", "requirement 2.05 now says")
			s.change(file, "requirement 4.05 says", "requirement 4.05 now says")
			copies += 2
		}
	}
	if in.flat {
		s.change(joinSubjTestPRD, "# PRD\n", "# PRD, second text\n")
	}
	if !in.specSame {
		s.change(joinSubjTestSpec, "# Spec\n", "# Spec, second text\n")
	}
	if in.four {
		s.put(joinSubjTestMF, string(record.PartSubjectManifestEncode(record.PartSubjectManifest{Sprint: "7", Trunk: "main", Base: s.head,
			Files: []record.PartSubjectFile{{Stem: "product-brief", Path: joinSubjTestBrief}, {Stem: "SPEC", Path: joinSubjTestSpec},
				{Stem: "prd", Path: joinSubjTestPRD}, {Stem: "architecture-impact", Path: joinSubjTestImpact}}})))
	}
	done, err := shard.PartSubjectSplit(w, "7", s.at(s.dir()), "", "")
	if err != nil {
		t.Fatal(err)
	}
	s.split = done.Record
	if len(s.copies()) != copies {
		t.Fatalf("the split has not %d section copies: %+v", copies, s.split)
	}
	return s
}

func (s *joinSubjTestScene) at(rel string) string { return s.w.Root + "/" + rel }
func (s *joinSubjTestScene) dir() string          { return joinSubjTestSlot + "/shards/" + s.name }
func (s *joinSubjTestScene) rec() string          { return joinSubjTestSlot + "/" + s.name + ".md" }

func (s *joinSubjTestScene) put(rel, text string) {
	s.t.Helper()
	joinPartTestPut(s.t, s.w, s.at(rel), text)
}

func (s *joinSubjTestScene) read(rel string) string {
	s.t.Helper()
	data, err := s.w.FS.ReadFile(s.at(rel))
	if err != nil {
		s.t.Fatal(err)
	}
	return string(data)
}

func (s *joinSubjTestScene) change(rel, from, to string) {
	s.t.Helper()
	was := s.read(rel)
	if strings.Count(was, from) != 1 {
		s.t.Fatalf("%s holds %q %d times", rel, from, strings.Count(was, from))
	}
	s.put(rel, strings.Replace(was, from, to, 1))
}

func (s *joinSubjTestScene) commit() {
	s.t.Helper()
	convTestGit(s.t, s.w, s.w.Root, "2020-01-01T00:00:00Z", "add", "-A", "-f")
	convTestGit(s.t, s.w, s.w.Root, "2020-01-01T00:00:00Z", "commit", "-q", "-m", "x")
}

// copies is the section copies of the split, in order.
func (s *joinSubjTestScene) copies() (out []string) {
	for _, p := range s.split.Parts {
		if p.Section != "-" {
			out = append(out, p.Section)
		}
	}
	return out
}

// The window, and a write inside it. The test clock stands four minutes after the window.
const (
	joinSubjTestSince = "2030-01-02T01:00:00Z"
	joinSubjTestIn    = "2030-01-02T02:00:00Z"
	joinSubjTestUntil = "2030-01-02T03:00:00Z"
)

// wrote is the ledger row of an agent's write.
func (s *joinSubjTestScene) wrote(agent, rel string) {
	s.t.Helper()
	if err := record.ArtifactWriteAppend(s.w, record.ArtifactWrite{TS: joinSubjTestIn, Path: rel, AgentID: agent, Tool: "Write"}); err != nil {
		s.t.Fatal(err)
	}
}

// edits is an agent changing a file and the row of it.
func (s *joinSubjTestScene) edits(agent, rel, from, to string) {
	s.t.Helper()
	s.change(rel, from, to)
	s.wrote(agent, rel)
}

// joinSubjTestEntry is one entry of a part.
func joinSubjTestEntry(id, disposition, edit, source string) string {
	e := "### " + id + " MAJOR the heading\n- disposition: " + disposition + "\n- edit: " + edit + "\n- derivation: none\n"
	if source != "" {
		e += "- source: " + source + "\n"
	}
	return e + "\n"
}

func (s *joinSubjTestScene) part(name string, entries ...string) {
	s.t.Helper()
	s.put(s.dir()+"/"+name, strings.Join(entries, "")+"- artifact: the subject\n- advisor: called\n- derivations: replayed 1\n")
}

// repaired is the round's three remediators: one on each section copy of the PRD, one on the spec and its memlog.
func (s *joinSubjTestScene) repaired(source string) {
	s.t.Helper()
	c := s.copies()
	s.edits("a1", c[0], "requirement 2.10 says what the product does and no more\n", "requirement 2.10 is new\n")
	s.part("1.md", joinSubjTestEntry("F-1", "repaired", c[0], source))
	s.edits("a2", c[1], "requirement 4.10 says what the product does and no more\n", "requirement 4.10 is new\n")
	s.part("2.md", joinSubjTestEntry("F-2", "repaired", c[1], source))
	s.change(s.dir()+"/2.md", "replayed 1", "deferred to the join (subject shard)") // an answer in a subject round
	for _, p := range s.split.Parts {
		if p.Stem != "SPEC" {
			continue
		}
		s.edits("a3", joinSubjTestSpec, "said once and said in full here", "said twice")
		s.put(joinSubjTestLog, joinSubjTestLogOld+joinSpecTestRender)
		s.wrote("a3", joinSubjTestLog)
		s.part("3.md", joinSubjTestEntry("F-3", "repaired", joinSubjTestSpec+", "+joinSubjTestLog, source))
	}
}

// tree is every file of the project but git's own, by its path from the root.
func (s *joinSubjTestScene) tree() map[string]string {
	s.t.Helper()
	out := map[string]string{}
	var walk func(rel string)
	walk = func(rel string) {
		names, err := s.w.FS.ReadDir(s.at(rel))
		if err != nil {
			s.t.Fatal(err)
		}
		for _, n := range names {
			if n == ".git" {
				continue
			}
			p := strings.TrimPrefix(rel+"/"+n, "/")
			if joinTestIsDir(s.w, s.at(p)) {
				walk(p)
			} else {
				out[p] = s.read(p)
			}
		}
	}
	walk("")
	return out
}

func (s *joinSubjTestScene) join(more ...string) (res base.Result, out, errs string) {
	s.t.Helper()
	args := append([]string{"--subject", "7", "--pass", s.pass, "--since", joinSubjTestSince, "--until", joinSubjTestUntil}, s.extra...)
	nOut, nErr := len(s.c.Stdout()), len(s.c.Stderr())
	res = Join(s.w, append(args, more...))
	return res, s.c.Stdout()[nOut:], s.c.Stderr()[nErr:]
}

// refuses joins, and wants the exit, the whole of standard error (R/ for the root) and nothing written.
func (s *joinSubjTestScene) refuses(exit int, want string, more ...string) {
	s.t.Helper()
	before := s.tree()
	res, out, errs := s.join(more...)
	errs = strings.ReplaceAll(errs, s.w.Root+"/", "R/")
	if res.Exit != exit || len(res.Values) != 0 || strings.ReplaceAll(out, s.w.Root+"/", "R/") != s.lead || errs != want {
		s.t.Errorf("%q: exit %d values %v\nout %s\nerr %s\nwant %s", more, res.Exit, res.Values, out, errs, want)
	}
	after := s.tree()
	for p, text := range after {
		if was, ok := before[p]; !ok || was != text {
			s.t.Errorf("%q: %s was written", more, p)
		}
	}
	if len(after) != len(before) {
		s.t.Errorf("%q: %d files, %d before", more, len(after), len(before))
	}
}

// joins joins, and wants the plan (R/ for the root) printed and filed, and standard error.
func (s *joinSubjTestScene) joins(plan, errs string, more ...string) base.Result {
	s.t.Helper()
	res, out, got := s.join(more...)
	show := func(t string) string { return strings.ReplaceAll(t, s.w.Root+"/", "R/") }
	if res.Exit != 0 || show(got) != errs {
		s.t.Fatalf("exit %d\nout %s\nerr %s", res.Exit, show(out), show(got))
	}
	if want := s.lead + plan + "PLAN-FILE: R/" + s.dir() + "/.join-plan\n"; show(out) != want {
		s.t.Errorf("standard output:\n%s\nwant:\n%s", show(out), want)
	}
	if filed := show(s.read(s.dir() + "/.join-plan")); filed != plan {
		s.t.Errorf("the plan file:\n%s", filed)
	}
	if res.Values["record"] != s.at(s.rec()) || res.Values["plan_file"] != s.at(s.dir())+"/.join-plan" {
		s.t.Errorf("Values %v", res.Values)
	}
	return res
}

const (
	joinSubjTestSpecOK = "SPEC-RENDER: R/" + joinSubjTestLog + " -- rendered through its last decision (line 2)\n" +
		"SPEC-RENDER: R/" + joinSubjTestLog + " -- 1 uncorrected Render line(s) since its last commit (2020-01-01T00:00:00Z), 1 Write row(s) of SPEC.md since then; 1 write(s) of the memlog in this window\n"
	joinSubjTestSpecNone = "SPEC-RENDER: SKIP -- the split gave the SPEC no part, so no SPEC was repaired in this join\n"
	joinSubjTestTwoLanes = "LANE-EDGES: files, by edit set and 0 MOVED-CITE edge(s) from round join-worklist\n" +
		"LANE: 1 files: " + joinSubjTestPRD + " parts: 1.md 2.md\n" +
		"LANE: 2 files: " + joinSubjTestSpec + " parts: 3.md\n"
)

// plan is the plan of repaired's round with nothing left to do.
func (s *joinSubjTestScene) plan(lane string) string {
	return "JOINED: R/" + s.rec() + " (3 parts, 3 writers)\nESCALATED-COUNT: 0\n" + lane +
		"LANE-ARTIFACT-PATH: " + record.OutputName + "\n" + joinSubjTestTwoLanes +
		"LANE-COUNT: 2\nFANIN-COUNT: 0\nWORKLIST-COUNT: 0\n" + joinSubjTestSpecOK
}

func TestJoinSubjRound(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name string
		opts []basetest.Option
		dir  string // before the repair directory, as the caller names it
	}{{"from the root", nil, ""}, {"from a subdirectory", []basetest.Option{basetest.In("sub/dir")}, "../../"}, {"installed", nil, ""}} {
		t.Run(c.name, func(t *testing.T) {
			s := joinSubjTestNew(t, joinSubjTestSetup{four: true, installed: c.name == "installed", opts: c.opts})
			s.repaired("")
			// The brief and the impact are the base's, so no part owns them.
			sha := func(rel string) string { return seal.Sha([]byte(s.read(rel))) }
			prdWas, specWas := s.split.SHAs[2].SHA256, s.split.SHAs[1].SHA256
			prdNow := strings.NewReplacer("requirement 2.10 says what the product does and no more\n", "requirement 2.10 is new\n",
				"requirement 4.10 says what the product does and no more\n", "requirement 4.10 is new\n").Replace(s.read(joinSubjTestPRD))
			if seal.Sha([]byte(s.read(joinSubjTestPRD))) != prdWas || prdWas == seal.Sha([]byte(prdNow)) || specWas == sha(joinSubjTestSpec) {
				t.Fatal("the scene repairs nothing")
			}
			res := s.joins(s.plan("LANE-ARTIFACT: requirements-serial --pass 1\n"), "", c.dir+s.dir())
			for k, want := range map[string]string{"parts": "3", "writers": "3", "escalated": "0", "lanes": "2", "fanin": "0", "worklist": "0",
				"lane_artifact": "requirements-serial", "lane_pass": "1", "lane_artifact_path": record.OutputName, "spec": "ok"} {
				if res.Values[k] != want {
					t.Errorf("Values[%s] = %q, want %q", k, res.Values[k], want)
				}
			}
			if s.read(joinSubjTestPRD) != prdNow {
				t.Error("the PRD does not hold exactly its two sections' edits")
			}
			if !strings.Contains(s.read(joinSubjTestSpec), "said twice") {
				t.Error("the spec lost its edit")
			}
			s.read(s.dir() + "/.before/SPEC") // the pre-repair copy stays for the serial writer
			body := s.read(s.rec())
			head := "# requirements repair — sprint 7, pass 1 (joined from 3 shard records)\n\nJoined by `round join` from " + s.dir() +
				"; window " + joinSubjTestSince + " .. " + joinSubjTestUntil + ";\nevery subject file and section copy was written by exactly one agent in that window;\n" +
				joinSubjTestProg + ": prd ASSEMBLED: "
			if !strings.HasPrefix(body, head) || strings.Count(body, "\n"+joinSubjTestProg+": ") != 1 || strings.Contains(body, "partition-subject") {
				t.Errorf("the record's head:\n%.900s", body)
			}
			link := "\n\n- artifact: " + joinSubjTestMF +
				"\n- artifact_sha_before: product-brief@" + sha(joinSubjTestBrief) + " SPEC@" + specWas + " prd@" + prdWas + " architecture-impact@" + sha(joinSubjTestImpact) +
				"\n- artifact_sha_after: product-brief@" + sha(joinSubjTestBrief) + " SPEC@" + sha(joinSubjTestSpec) + " prd@" + seal.Sha([]byte(prdNow)) + " architecture-impact@" + sha(joinSubjTestImpact) +
				"\n\n<!-- shard: 1.md -->\n"
			if !strings.Contains(body, link) {
				t.Errorf("the record lacks %q:\n%.1800s", link, body)
			}
			row, ok, err := seal.NewestRow(s.w, record.OutputDir(s.w), s.at(s.rec()))
			if err != nil || !ok || row.Actor != "program:"+joinProgram || row.SHA256 != seal.Sha([]byte(body)) {
				t.Errorf("the record's seal row: %+v %v %v", row, ok, err)
			}
			s.refuses(1, "REFUSED: R/"+s.rec()+" already exists; a join never overwrites a repair record. Its serial plan (every line the join printed after JOINED:, the LANE and FANIN lines included) is in R/"+
				s.dir()+"/.join-plan: read the plan there and dispatch from it, never re-run the join\n")
		})
	}
}

func TestJoinSubjNamedRounds(t *testing.T) {
	basetest.Beside(t)
	seats := record.OutputName + "/party-mode/s7"
	t.Run("a party round", func(t *testing.T) {
		s := joinSubjTestNew(t, joinSubjTestSetup{name: "requirements-party-repair", pass: "party"})
		s.repaired("p-tea.md#F-1")
		s.refuses(1, "REFUSED: no seat files at R/"+seats+"; a party repair's sources resolve there\n")
		s.put(seats+"/p-tea.md", "### F-2 a finding\n")
		s.lead = joinSeatSkipRulebook("R/"+joinSeatRulebook) + "\n"
		want := ""
		for _, p := range []string{"1.md", "2.md", "3.md"} {
			want += "REFUSED: " + p + ": source p-tea.md#F-1 is UNRESOLVED -- p-tea.md carries no finding F-1; a source is keyed on the seat file AND the id, because ids collide across seats (F-1 is in: no seat file)\n"
		}
		s.refuses(1, want)
		s.put(seats+"/p-tea.md", "### F-1 a finding\n")
		s.joins(s.plan("LANE-ARTIFACT: requirements-party-serial --pass 1\n"), "")
	})
	t.Run("an elicitation round takes no seat file", func(t *testing.T) {
		s := joinSubjTestNew(t, joinSubjTestSetup{name: "requirements-elicitation-repair", pass: "elicitation"})
		s.repaired("")
		s.joins(s.plan("LANE-ARTIFACT: requirements-elicitation-serial --pass 1\n"), "")
	})
	t.Run("a gate's second repair", func(t *testing.T) {
		for _, era := range []bool{true, false} {
			s := joinSubjTestNew(t, joinSubjTestSetup{name: "gate-prd-repair-p2", pass: "2", extra: []string{"--artifact", "gate-prd"}, commits: true})
			prev := joinSubjTestSlot + "/gate-prd-repair-p1" + ".md"
			s.put(prev, "one\n")
			if era {
				s.put(joinSubjTestSlot+"/shards/requirements-p1/.era", base.EraToken+"\n")
			}
			s.commit()
			s.repaired("")
			s.put(prev, "two\n")
			plan := s.plan("LANE-ARTIFACT: gate-prd-serial --pass 2\n")
			if !era {
				s.joins(plan, "ROUND-COMMIT: SKIP pre-era requirements\n")
				continue
			}
			s.refuses(1, "REFUSED: round 2 cannot join: round 1's accepted repair record gate-prd-repair-p1"+".md is uncommitted ( M "+prev+"); commit the round first (one commit per round)\n")
			convTestGit(t, s.w, s.w.Root, "2020-01-01T00:00:00Z", "commit", "-q", "-m", "x", "--", prev)
			s.joins(plan, "")
		}
	})
}

func TestJoinSubjWrites(t *testing.T) {
	basetest.Beside(t)
	s := joinSubjTestNew(t, joinSubjTestSetup{specSame: true})
	s.repaired("")
	s.wrote("a9", record.OutputName+"/specs/s7/other/notes.md") // another agent's file is not the round's
	s.wrote("a8", joinSubjTestPRD)
	s.wrote("a7", joinSubjTestSpec)
	s.refuses(1, "REFUSED: "+joinSubjTestPRD+" was written IN PLACE by a8, but the split sectioned it: its parts edit section copies, and an in-place write is a write to text outside every in-scope part (the serial remediator edits it AFTER the join)\n"+
		"REFUSED: "+joinSubjTestSpec+" has no part in this split (unchanged since the base) and was written in the window by a7; no shard owns it\n")

	// A section copy changed after its last sealed write.
	s = joinSubjTestNew(t, joinSubjTestSetup{})
	s.repaired("")
	copy := s.copies()[1]
	err := record.ArtifactSealAppend(s.w, record.ArtifactSeal{TS: joinSubjTestIn, Path: copy, Actor: "agent", AgentID: "a2", Tool: "Edit", SHA256: seal.Sha([]byte(s.read(copy)))})
	if err != nil {
		t.Fatal(err)
	}
	was := s.read(copy)
	s.put(copy, was+"more\n")
	before := s.tree()
	if res, out, errs := s.join(); res.Exit != 1 || out != "" || strings.Count(errs, "\n") != 1 || !strings.HasPrefix(errs, "REFUSED: "+s.at(copy)+" ") || !maps.Equal(s.tree(), before) {
		t.Errorf("a copy changed after its seal: exit %d out %s err %s", res.Exit, out, errs)
	}
	s.put(copy, was)
	s.joins(s.plan("LANE-ARTIFACT: requirements-serial --pass 1\n"), "")
}

func TestJoinSubjSplitRefusals(t *testing.T) {
	basetest.Beside(t)
	s := joinSubjTestNew(t, joinSubjTestSetup{commits: true})
	s.repaired("")
	at, mf := s.dir()+"/.subject", s.read(joinSubjTestMF)
	split := s.read(at)

	s.refuses(1, "REFUSED: the repair dir R/"+joinSubjTestSlot+" is not R/"+s.dir()+", the one --subject/--pass name\n", s.at(joinSubjTestSlot))
	s.refuses(1, "REFUSED: the repair dir R/none/x does not exist; pass the shard dir the repair round was split into\n", s.at("none")+"/x")
	s.refuses(2, "REFUSED: --artifact-path does not apply with --subject; the file set is the subject's\n", "--artifact-path", joinSubjTestPlan)
	s.refuses(2, "REFUSED: --subject and --document are two modes; pass one\n", "--document", joinSubjTestPRD)

	convTestGit(t, s.w, s.w.Root, "2020-01-01T00:00:00Z", "commit", "-q", "--allow-empty", "-m", "not the base")
	other := joinTrimEnd(string(base.Git(s.w, s.w.Root, "rev-parse", "HEAD").Stdout))
	s.refuses(1, "REFUSED: --base HEAD is not the subject manifest's base "+s.head+"\n", "--base", "HEAD")
	s.refuses(1, "REFUSED: --base nope is not the subject manifest's base "+s.head+"\n", "--base", "nope")
	own := s.w
	s.w = basetest.Inherit(own, "GIT_DIR", basetest.Twin(t, own)) // it holds the base too
	if res, _, errs := s.join("--base", s.head[:12]); res.Exit != 2 || !strings.Contains(errs, "cannot be read: the environment's GIT_DIR names ") {
		t.Errorf("--base in another repository: exit %d: %s", res.Exit, errs)
	}
	s.w = own

	s.put(joinSubjTestMF, strings.Replace(mf, s.head, other, 1))
	s.refuses(1, "REFUSED: R/"+at+" was split under a base other than the manifest's ("+other+"); the base is read, never re-chosen\n")
	s.put(joinSubjTestMF, strings.Replace(mf, "base: "+s.head+"\n", "", 1))
	s.refuses(1, "REFUSED: R/"+at+" was split under a base other than the manifest's (none); the base is read, never re-chosen\n")
	if err := s.w.FS.Remove(s.at(joinSubjTestMF)); err != nil {
		t.Fatal(err)
	}
	s.refuses(1, "REFUSED: the subject manifest R/"+joinSubjTestMF+" is gone\n")
	s.put(joinSubjTestMF, mf)

	if err := s.w.FS.Remove(s.at(at)); err != nil {
		t.Fatal(err)
	}
	s.refuses(1, "REFUSED: no subject split record at R/"+at+"; run scripts/ai-dlc/go/"+"ai-dlc "+shard.PartSubjectSplitVerb+" 7 R/"+s.dir()+" before dispatching the remediators\n")
	kept := s.split
	kept.Parts = nil
	s.put(at, string(record.PartSubjectSplitEncode(kept)))
	s.refuses(1, "REFUSED: R/"+at+" lists no part; run scripts/ai-dlc/go/"+"ai-dlc "+shard.PartSubjectSplitVerb+" 7 R/"+s.dir()+" again before dispatching the remediators\n")

	s.put(at, split)
	s.joins(s.plan("LANE-ARTIFACT: requirements-serial --pass 1\n"), "", "--base", s.head[:12], s.at(s.dir()))
}

// A repair directory split from another sprint's subject is not this sprint's.
func TestJoinSubjOtherSprint(t *testing.T) {
	basetest.Beside(t)
	s := joinSubjTestNew(t, joinSubjTestSetup{})
	s.put(record.OutputName+"/specs/s8/k/SPEC.md", "# Spec of the next sprint\n")
	s.put(joinSubjTestPlan+"/s8/x", "")
	s.name, s.pass = "requirements-repair-p3", "3"
	if _, err := shard.PartSubjectSplit(s.w, "8", s.at(s.dir()), "", ""); err != nil {
		t.Fatal(err)
	}
	s.part("1.md", joinSubjTestEntry("F-1", "repaired", joinSubjTestSpec, ""))
	s.refuses(1, "REFUSED: R/"+s.dir()+"/.subject was split against "+joinSubjTestPlan+"/s8/requirements-subject"+".md, not sprint 7's subject manifest "+joinSubjTestMF+"\n")
}

func TestJoinSubjSpec(t *testing.T) {
	basetest.Beside(t)
	t.Run("the split gave the spec no part", func(t *testing.T) {
		s := joinSubjTestNew(t, joinSubjTestSetup{specSame: true})
		s.repaired("")
		res := s.joins("JOINED: R/"+s.rec()+" (2 parts, 2 writers)\nESCALATED-COUNT: 0\nLANE-ARTIFACT: requirements-serial --pass 1\nLANE-ARTIFACT-PATH: "+record.OutputName+
			"\n"+strings.Replace(joinSubjTestTwoLanes, "LANE: 2 files: "+joinSubjTestSpec+" parts: 3.md\n", "", 1)+"LANE-COUNT: 1\nFANIN-COUNT: 0\nWORKLIST-COUNT: 0\n"+joinSubjTestSpecNone, "")
		if res.Values["spec"] != "skip" {
			t.Errorf("spec = %q", res.Values["spec"])
		}
	})
	t.Run("a decision after the last render is deferred, and the join passes", func(t *testing.T) {
		s := joinSubjTestNew(t, joinSubjTestSetup{})
		s.repaired("")
		s.put(joinSubjTestLog, joinSubjTestLogOld+joinSpecTestRender+"- (decision) b\n")
		stale := "SPEC-RENDER: DEFERRED -- R/" + joinSubjTestLog + ":3: 1 (decision) entry(ies) after the last render (line 2); the SPEC part marked without rendering: re-dispatch it, with its generated brief, as a NEW agent, " +
			"to re-derive SPEC.md from .memlog.md and append its Render line before any serial remediator, which renders only what it appends; this join is not run again; --sources/--escalations refuse a stale SPEC\n"
		_, write, _ := strings.Cut(joinSubjTestSpecOK, "\n")
		res := s.joins(strings.Replace(s.plan("LANE-ARTIFACT: requirements-serial --pass 1\n"), joinSubjTestSpecOK, stale+write, 1), "")
		if res.Values["spec"] != "deferred" {
			t.Errorf("spec = %q", res.Values["spec"])
		}
	})
}

func TestJoinSubjLanes(t *testing.T) {
	basetest.Beside(t)
	t.Run("a cite the repair moved joins two files", func(t *testing.T) {
		s := joinSubjTestNew(t, joinSubjTestSetup{})
		at := 0
		for i, l := range strings.Split(s.read(joinSubjTestPRD), "\n") {
			if strings.HasPrefix(l, "requirement 3.01 ") {
				at = i + 1
			}
		}
		c := s.copies()
		s.edits("a1", c[0], "requirement 2.10 says what the product does and no more\n", "requirement 2.10 is new\nand has a second line\n")
		s.part("1.md", joinSubjTestEntry("F-1", "repaired", c[0], ""))
		s.edits("a2", c[1], "requirement 4.10 says", "requirement 4.10 still says")
		s.part("2.md", joinSubjTestEntry("F-2", "repaired", c[1], ""))
		s.edits("a3", joinSubjTestSpec, "said once and said in full here", fmt.Sprintf("see prd.md:%d for it", at))
		s.part("3.md", joinSubjTestEntry("F-3", "repaired", joinSubjTestSpec, ""))
		moved := fmt.Sprintf("MOVED-CITE %s:3  prd.md:%d -> %d", joinSubjTestSpec, at, at+1)
		res := s.joins("JOINED: R/"+s.rec()+" (3 parts, 3 writers)\nESCALATED-COUNT: 0\nLANE-ARTIFACT: requirements-serial --pass 1\nLANE-ARTIFACT-PATH: "+record.OutputName+
			"\nLANE-EDGES: files, by edit set and 1 MOVED-CITE edge(s) from round join-worklist\nLANE: 1 files: "+joinSubjTestPRD+" "+joinSubjTestSpec+" parts: 1.md 2.md 3.md\nLANE-ITEM: 1 "+moved+
			"\nLANE-COUNT: 1\nFANIN-COUNT: 0\nWORKLIST-COUNT: 1\n"+
			"SPEC-RENDER: SKIP -- R/"+joinSubjTestLog+" carries no '(event) Render ... "+record.JoinMemlogPhrase+"' line, so no render is recorded to compare against\n"+
			"SPEC-RENDER: R/"+joinSubjTestLog+" -- 0 uncorrected Render line(s) since its last commit (2020-01-01T00:00:00Z), 1 Write row(s) of SPEC.md since then; 0 write(s) of the memlog in this window\n", "")
		if res.Values["lanes"] != "1" || res.Values["worklist"] != "1" {
			t.Errorf("Values %v", res.Values)
		}
	})
	t.Run("an escalation is its lane's, or the fan-in's when it names two lanes' files", func(t *testing.T) {
		s := joinSubjTestNew(t, joinSubjTestSetup{})
		s.repaired("")
		c := s.copies()
		s.part("2.md", joinSubjTestEntry("F-2", "repaired", c[1], ""), joinSubjTestEntry("F-8", "escalated", s.at(joinSubjTestPRD), ""),
			joinSubjTestEntry("F-9", "escalated", joinSubjTestPRD+" and "+joinSubjTestSpec, ""))
		res := s.joins("JOINED: R/"+s.rec()+" (3 parts, 3 writers)\nESCALATED: 2.md F-8 MAJOR the heading\nESCALATED: 2.md F-9 MAJOR the heading\nESCALATED-COUNT: 2\n"+
			"LANE-ARTIFACT: requirements-serial --pass 1\nLANE-ARTIFACT-PATH: "+record.OutputName+"\n"+
			strings.Replace(joinSubjTestTwoLanes, "LANE: 2 ", "LANE-ITEM: 1 ESCALATED: 2.md F-8 MAJOR the heading\nLANE: 2 ", 1)+
			"FANIN: ESCALATED: 2.md F-9 MAJOR the heading (lanes 1 2)\n"+
			"FANIN: sweep -- after every lane, grep -rn -F the text each lane replaced over the assembled files; a lane edit can leave a hit in another lane\n"+
			"LANE-COUNT: 2\nFANIN-COUNT: 2\nWORKLIST-COUNT: 0\n"+joinSubjTestSpecOK, "")
		if res.Values["escalated"] != "2" || res.Values["fanin"] != "2" {
			t.Errorf("Values %v", res.Values)
		}
	})
}

// A file with no pre-repair copy leaves the worklist unassessed: every file is one lane, and the lane is told.
func TestJoinSubjUnassessed(t *testing.T) {
	basetest.Beside(t)
	s := joinSubjTestNew(t, joinSubjTestSetup{})
	s.repaired("")
	if err := s.w.FS.Remove(s.at(s.dir() + "/.before/SPEC")); err != nil {
		t.Fatal(err)
	}
	why := "exit 1: UNASSESSABLE " + joinSubjTestSpec + ": no pre-repair copy at R/" + s.dir() + "/.before/SPEC (split before the copy was kept, or removed)"
	s.joins("JOINED: R/"+s.rec()+" (3 parts, 3 writers)\nESCALATED-COUNT: 0\nLANE-ARTIFACT: requirements-serial --pass 1\nLANE-ARTIFACT-PATH: "+record.OutputName+
		"\nLANE-EDGES: UNASSESSED -- the worklist did not run clean ("+why+"); every file is ONE lane\nLANE: 1 files: "+joinSubjTestPRD+" "+joinSubjTestSpec+" parts: 1.md 2.md 3.md\n"+
		"LANE-ITEM: 1 WORKLIST UNASSESSED: "+why+" -- grep each replaced text and walk every cite into an edited file by hand\n"+
		"LANE-COUNT: 1\nFANIN-COUNT: 0\nWORKLIST-COUNT: 1\n"+joinSubjTestSpecOK, "")
}

// A round whose every entry is escalated has no writer and changes no file, and is joined.
func TestJoinSubjAllEscalated(t *testing.T) {
	basetest.Beside(t)
	s := joinSubjTestNew(t, joinSubjTestSetup{specSame: true})
	s.wrote("a9", record.OutputName+"/specs/s7/other/notes.md")
	for i, c := range s.copies() {
		name := fmt.Sprintf("%d.md", i+1)
		s.part(name, joinSubjTestEntry("F-1", "escalated", c, ""))
		s.wrote("a"+name[:1], s.dir()+"/"+name)
	}
	prd := s.read(joinSubjTestPRD)
	res, out, errs := s.join()
	if res.Exit != 0 || errs != "" || res.Values["writers"] != "0" || res.Values["escalated"] != "2" || !strings.Contains(out, "(2 parts, 0 writers)\n") {
		t.Fatalf("exit %d out %s err %s", res.Exit, out, errs)
	}
	body := s.read(s.rec())
	hash := "SPEC@" + seal.Sha([]byte(s.read(joinSubjTestSpec))) + " prd@" + seal.Sha([]byte(prd)) + "\n"
	if s.read(joinSubjTestPRD) != prd || !strings.Contains(body, "- artifact_sha_before: "+hash+"- artifact_sha_after: "+hash) || strings.Contains(body, "exactly one agent") {
		t.Errorf("the record:\n%.1200s", body)
	}
}

// A sectioned file that is no longer the text that was split is not assembled over, and no record is written.
func TestJoinSubjAssemblyRefused(t *testing.T) {
	basetest.Beside(t)
	s := joinSubjTestNew(t, joinSubjTestSetup{})
	s.repaired("")
	s.change(joinSubjTestPRD, "requirement 5.01 says", "requirement 5.01 really says")
	before := s.tree()
	res, out, errs := s.join()
	if res.Exit != 1 || out != "" || !strings.HasSuffix(errs, "\nREFUSED: the sections of the sprint 7 subject did not assemble; no repair record was written\n") {
		t.Errorf("exit %d out %s err %s", res.Exit, out, errs)
	}
	if after := s.tree(); !maps.Equal(after, before) {
		t.Error("the refused join changed the project")
	}
}

// Two files cut into sections: one assembler line for each, in the split's order.
func TestJoinSubjTwoSectioned(t *testing.T) {
	basetest.Beside(t)
	s := joinSubjTestNew(t, joinSubjTestSetup{four: true, brief: true, specSame: true})
	for i, c := range s.copies() {
		agent, name := fmt.Sprintf("a%d", i+1), fmt.Sprintf("%d.md", i+1)
		s.edits(agent, c, ".20 says what", ".20 no longer says what")
		s.part(name, joinSubjTestEntry("F-1", "repaired", c, ""))
	}
	res, _, errs := s.join()
	if res.Exit != 0 || errs != "" || res.Values["parts"] != "4" || res.Values["lanes"] != "2" {
		t.Fatalf("exit %d %v err %s", res.Exit, res.Values, errs)
	}
	for _, f := range []string{joinSubjTestBrief, joinSubjTestPRD} {
		if strings.Count(s.read(f), ".20 no longer says what") != 2 {
			t.Errorf("%s does not hold its two edits", f)
		}
	}
	var by []string
	for _, l := range strings.Split(s.read(s.rec()), "\n") {
		if rest, ok := strings.CutPrefix(l, joinSubjTestProg+": "); ok {
			by = append(by, strings.Join(strings.Split(rest, " ")[:2], " "))
		}
	}
	if got := strings.Join(by, ", "); got != "product-brief ASSEMBLED:, prd ASSEMBLED:" {
		t.Errorf("the assembler lines: %s", got)
	}
}

// No file cut: nothing is assembled, and the record's one assembler line is empty.
func TestJoinSubjNoneSectioned(t *testing.T) {
	basetest.Beside(t)
	s := joinSubjTestNew(t, joinSubjTestSetup{flat: true})
	s.edits("a1", joinSubjTestSpec, "said once and said in full here", "said twice")
	s.part("1.md", joinSubjTestEntry("F-1", "repaired", joinSubjTestSpec, ""))
	s.edits("a2", joinSubjTestPRD, "in short", "in brief")
	s.part("2.md", joinSubjTestEntry("F-2", "repaired", joinSubjTestPRD, ""))
	res, _, errs := s.join()
	if res.Exit != 0 || errs != "" || res.Values["lanes"] != "2" {
		t.Fatalf("exit %d %v err %s", res.Exit, res.Values, errs)
	}
	after := "- artifact_sha_after: SPEC@" + seal.Sha([]byte(s.read(joinSubjTestSpec))) + " prd@" + seal.Sha([]byte(s.read(joinSubjTestPRD))) + "\n"
	if body := s.read(s.rec()); !strings.Contains(body, "\n"+joinSubjTestProg+": \n\n- artifact: "+joinSubjTestMF+"\n") || !strings.Contains(body, after) {
		t.Errorf("the record:\n%.1200s", body)
	}
}

// A subject file that is gone refuses the join before any other file is assembled.
func TestJoinSubjFileGone(t *testing.T) {
	basetest.Beside(t)
	s := joinSubjTestNew(t, joinSubjTestSetup{})
	s.repaired("")
	if err := s.w.FS.Remove(s.at(joinSubjTestSpec)); err != nil {
		t.Fatal(err)
	}
	s.refuses(1, "REFUSED: the subject file "+joinSubjTestSpec+" is gone; nothing was assembled and no repair record was written\n")
}

// The state directory may be a link: a section copy is the ledger's file whichever way its path is spelled, so a
// written copy no part cites refuses the join, and a cited one is joined.
func TestJoinSubjLinkedState(t *testing.T) {
	basetest.Beside(t)
	s := joinSubjTestNew(t, joinSubjTestSetup{linked: true})
	ledger := func(copy string) string {
		rest, ok := strings.CutPrefix(copy, joinSubjTestLinked+"/")
		if !ok {
			t.Fatalf("the split spells a copy %s", copy)
		}
		return record.OutputName + "/" + rest
	}
	c := s.copies()
	s.change(c[0], "requirement 2.10 says", "requirement 2.10 still says")
	s.wrote("a1", ledger(c[0]))
	s.part("1.md", joinSubjTestEntry("F-1", "escalated", ledger(c[0]), ""))
	s.wrote("a1", s.dir()+"/1.md")
	s.refuses(1, "REFUSED: "+ledger(c[0])+" was written in the window by a1 and is cited by no shard record -- a missing shard\n")
	s.part("1.md", joinSubjTestEntry("F-1", "repaired", ledger(c[0]), ""))
	res, out, errs := s.join()
	if res.Exit != 0 || errs != "" || !strings.Contains(out, "\nLANE: 1 files: "+joinSubjTestPRD+" parts: 1.md\n") || !strings.Contains(s.read(joinSubjTestPRD), "requirement 2.10 still says") {
		t.Errorf("exit %d out %s err %s", res.Exit, out, errs)
	}
}
