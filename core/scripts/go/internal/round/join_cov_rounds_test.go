package round

import (
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

// joinCovTestRun runs a join and gives what this one run printed.
func joinCovTestRun(w base.World, c *basetest.Control, args ...string) (res base.Result, out, errs string) {
	o, e := len(c.Stdout()), len(c.Stderr())
	res = Join(w, args)
	return res, c.Stdout()[o:], c.Stderr()[e:]
}

// joinCovTestThere says whether anything stands at a path.
func joinCovTestThere(w base.World, p string) bool {
	_, err := w.FS.Lstat(p)
	return err == nil
}

// joinCovTestRefused holds a join to a refusal that says want and wrote neither the record nor the plan of dir.
func joinCovTestRefused(t *testing.T, w base.World, dir string, exit int, want string, res base.Result, out, errs string) {
	t.Helper()
	if res.Exit != exit || res.Values != nil || strings.Contains(out, "JOINED:") || !strings.Contains(errs, "REFUSED: ") || !strings.Contains(errs, want) {
		t.Errorf("exit %d (want %d) values %v\nout %s\nerr %s\nwant %s", res.Exit, exit, res.Values, out, errs, want)
	}
	joinCovTestNothing(t, w, dir)
}

func joinCovTestNothing(t *testing.T, w base.World, dir string) {
	t.Helper()
	for _, p := range []string{joinCovTestRecord(dir), record.JoinPlanPath(dir)} {
		if joinCovTestThere(w, p) {
			t.Errorf("%s was written", p)
		}
	}
}

// joinCovTestRecord is the record of a repair directory.
func joinCovTestRecord(dir string) string {
	return strings.Replace(dir, "/shards/", "/", 1) + ".md"
}

// joinCovTestJoined holds a join to one that went through, and gives its record.
func joinCovTestJoined(t *testing.T, w base.World, dir string, res base.Result, out, errs string) string {
	t.Helper()
	rec := joinCovTestRecord(dir)
	if res.Exit != 0 || !strings.Contains(out, "JOINED: "+rec+" (") || strings.Contains(errs, "REFUSED: ") || res.Values["record"] != rec {
		t.Errorf("exit %d values %v\nout %s\nerr %s", res.Exit, res.Values, out, errs)
		return ""
	}
	data, err := w.FS.ReadFile(rec)
	if err != nil {
		t.Error(err)
	}
	return string(data)
}

// joinCovTestPart is a part with one entry for each edit; with none, its one entry changed nothing.
func joinCovTestPart(edits []string) string {
	text := ""
	for i, e := range edits {
		text += "### F-" + strconv.Itoa(i+1) + " MAJOR the heading\n- disposition: repaired\n- edit: " + e + "\n- derivation: none\n\n"
	}
	if text == "" {
		text = "### F-1 MAJOR the heading\n- disposition: skipped\n- edit: n/a\n- derivation: none\n\n"
	}
	return text + "- advisor: called\n- derivations: replayed 1\n"
}

// Must-not 1-8, 19: every round of the writer tables through the whole join. A round that is refused writes
// nothing; one that is joined names its folds, its aliases and its re-runs.
func TestJoinCovWriterRounds(t *testing.T) {
	basetest.Beside(t)
	for _, table := range []struct {
		name   string
		rounds []joinWrTestRound
	}{{"coverage", joinWrTestCoverage}, {"alias", joinWrTestAlias}, {"nested", joinWrTestNested}, {"re-run", joinWrTestRerun}, {"no lane", joinWrTestNoLane}} {
		w, c := basetest.World(t)
		c.SetNow(time.Date(2030, 1, 2, 4, 0, 0, 0, time.UTC))
		slot := record.OutputName + "/planning-artifacts/s" + joinWrTestSprint
		dir := record.OutputPath(w, "planning-artifacts/s"+joinWrTestSprint+"/shards/stories-repair-p1")
		b := &joinWrTestBench{t: t, w: w, marks: strings.NewReplacer("$S", slot, "$R", slot+"/shards/stories-repair-p1", "$O", record.OutputDir(w), "$T", w.Root+"/sessions")}
		joined, refused := 0, 0
		for _, r := range table.rounds {
			t.Run(table.name+": "+r.Name, func(t *testing.T) {
				b.t = t
				b.set(r)
				for n, cites := range r.Parts {
					edits := append(slices.Clone(cites), r.Edits[n]...)
					b.write(dir+"/"+n, joinCovTestPart(edits))
				}
				args := []string{"--sprint", joinWrTestSprint, "--artifact", "stories", "--pass", "1", "--artifact-path", slot,
					"--since", joinWrTestAt(10), "--until", joinWrTestAt(50)}
				for _, x := range r.Reruns {
					args = append(args, "--rerun", x)
				}
				res, out, errs := joinCovTestRun(w, c, args...)
				if r.Fault != "" {
					refused++
					joinCovTestRefused(t, w, dir, 2, "", res, out, errs)
					return
				}
				if len(r.Refused) > 0 {
					refused++
					joinCovTestRefused(t, w, dir, 1, "", res, out, errs)
					got := strings.Split(strings.TrimSuffix(errs, "\n"), "\n")
					ok := len(got) == len(r.Refused)
					for i := 0; ok && i < len(got); i++ {
						// A round asks a part's tokens in the order of their bytes.
						want := strings.Replace(b.marks.Replace(r.Refused[i]), "(B A)", "(A B)", 1)
						if part, some := strings.CutPrefix(want, "*"); some {
							ok = strings.Contains(got[i], part)
						} else {
							ok = strings.HasPrefix(got[i], "REFUSED: "+want)
						}
					}
					if !ok {
						t.Errorf("refusals\n got %s\nwant %s", errs, b.marks.Replace(strings.Join(r.Refused, "\n     ")))
					}
					return
				}
				joined++
				b.made = append(b.made, joinCovTestRecord(dir), record.JoinPlanPath(dir))
				body := joinCovTestJoined(t, w, dir, res, out, errs)
				lines := func(l []string) string {
					s := ""
					for _, x := range l {
						s += b.marks.Replace(x) + "\n"
					}
					return s
				}
				plan := "JOINED: " + joinCovTestRecord(dir) + " (" + strconv.Itoa(len(r.Parts)) + " parts, " + strconv.Itoa(r.Writers) + " writers" + r.Tail + ")\n" + lines(r.Nested) + "ESCALATED-COUNT: 0\n"
				if !strings.HasPrefix(out, plan) || errs != "" {
					t.Errorf("out\n%s\nwant it to open with\n%s\nerr %s", out, plan, errs)
				}
				in, head := "in that window", lines(r.Rerun)
				if head != "" {
					in = "in its window"
					head += "one owner per file in its window: a re-run part's cited files from its re-run start, every other file in the window above;\n" +
						"earlier writes on re-run files are superseded, and the re-run part accounts for the whole section diff against the split slice;\n"
				}
				head = "; window " + joinWrTestAt(10) + " .. " + joinWrTestAt(50) + ";\n" + head + lines(r.Alias) + lines(r.Nested)
				if r.NoLane == "" {
					head += "every file under " + slot + " outside " + slot + "/shards/ and " + slot + "/rounds/ was written by exactly one agent " + in + ".\n\n<!-- shard: 1.md -->\n"
				} else {
					head += b.marks.Replace(r.NoLane)
				}
				if !strings.Contains(body, head) || strings.Contains(body, "no lane wrote") != (r.NoLane != "") {
					t.Errorf("the record\n%s\nlacks\n%s", body, head)
				}
			})
		}
		if joined == 0 || refused == 0 {
			t.Errorf("%s: %d joined, %d refused", table.name, joined, refused)
		}
	}
}

// Must-not 8: the record of a round no lane wrote in, whole, and its plan of no lanes.
func TestJoinCovNoLaneRecord(t *testing.T) {
	s := joinTestNew(t)
	if err := s.w.FS.Remove(record.ArtifactLedgerPath(s.w)); err != nil {
		t.Fatal(err)
	}
	part := joinCovTestPart(nil)
	joinPartTestPut(t, s.w, s.dir+"/1.md", part)
	res, out, errs := joinCovTestRun(s.w, s.c, s.args...)
	joinCovTestRefused(t, s.w, s.dir, 1, "no write ledger at ", res, out, errs)
	s.wrote("a1", "shards/stories-repair-p1/1.md", s.args[9])
	res, out, errs = joinCovTestRun(s.w, s.c, s.args...)
	body := joinCovTestJoined(t, s.w, s.dir, res, out, errs)
	rel := record.OutputName + "/planning-artifacts/s7"
	want := ";\nno lane wrote the subject: 0 ledger rows under " + rel + " in [" + s.args[9] + ", " + s.args[11] +
		"], and every part cites no edited file (1 lane agent(s), none with a subject row at any time).\n\n<!-- shard: 1.md -->\n" + part + "\n"
	if !strings.HasSuffix(body, want) || res.Values["writers"] != "0" || res.Values["lanes"] != "0" || !strings.Contains(out, "\nLANE-COUNT: 0\n") {
		t.Errorf("values %v\nout %s\nthe record\n%s", res.Values, out, body)
	}
}

// Must-not 9: --until may lie two minutes past the clock and no more.
func TestJoinCovUntil(t *testing.T) {
	for _, ahead := range []int{119, 120, 121} {
		s := joinTestNew(t)
		until := s.w.Now().UTC().Add(time.Duration(ahead) * time.Second).Format(joinStamp)
		args := append(slices.Clone(s.args), "--until", until)
		res, out, errs := joinCovTestRun(s.w, s.c, args...)
		if ahead > 120 {
			joinCovTestRefused(t, s.w, s.dir, 2, "--until "+until+" is later than this join's clock (", res, out, errs)
			s.c.Advance(time.Second)
			res, out, errs = joinCovTestRun(s.w, s.c, args...)
		}
		if body := joinCovTestJoined(t, s.w, s.dir, res, out, errs); !strings.Contains(body, " .. "+until+";\n") {
			t.Errorf("%d s ahead: the record\n%s", ahead, body)
		}
	}
}

// Must-not 17: round 2 over round 1's record.
func TestJoinCovRoundCommit(t *testing.T) {
	basetest.Beside(t)
	const uncommitted = "round 2 cannot join: round 1's accepted repair record stories-repair-p1.md is uncommitted ("
	scene := func(t *testing.T, era bool, why ...basetest.WhyChange) (s *joinTestScene, two string, git *joinSeatScene, join func() (base.Result, string, string)) {
		if len(why) > 0 {
			s = joinTestNewToChange(t, why[0])
		} else {
			s = joinTestNew(t)
		}
		text := "# review\n"
		if era {
			text += base.EraToken + "\n"
		}
		joinPartTestPut(t, s.w, s.slot+"/stories-adversarial-p1.md", text)
		res, out, errs := joinCovTestRun(s.w, s.c, s.args...)
		joinCovTestJoined(t, s.w, s.dir, res, out, errs)
		two = s.slot + "/shards/stories-repair-p2"
		joinPartTestPut(t, s.w, two+"/1.md", joinPartTestGood)
		return s, two, &joinSeatScene{t: t, w: s.w}, func() (base.Result, string, string) {
			return joinCovTestRun(s.w, s.c, append(slices.Clone(s.args), "--pass", "2")...)
		}
	}
	t.Run("never committed, then committed, then changed", func(t *testing.T) {
		s, two, git, join := scene(t, true, basetest.BetweenRuns)
		res, out, errs := join()
		joinCovTestRefused(t, s.w, two, 1, uncommitted+"?? ", res, out, errs)
		git.commit(1000)
		if err := s.w.FS.Append(joinCovTestRecord(s.dir), []byte("more\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		res, out, errs = join()
		joinCovTestRefused(t, s.w, two, 1, uncommitted+" M ", res, out, errs)
		git.git(1100, "checkout", "-q", "--", ".")
		res, out, errs = join()
		joinCovTestJoined(t, s.w, two, res, out, errs)
		if errs != "" {
			t.Errorf("err %s", errs)
		}
	})
	t.Run("staged and not committed", func(t *testing.T) {
		s, two, git, join := scene(t, true, basetest.OnlyThisTest)
		git.git(1000, "add", "-A")
		res, out, errs := join()
		joinCovTestRefused(t, s.w, two, 1, uncommitted+"A ", res, out, errs)
	})
	t.Run("ignored by git", func(t *testing.T) {
		s, two, _, join := scene(t, true)
		joinPartTestPut(t, s.w, s.w.Root+"/.gitignore", "stories-repair-p1.md\n")
		res, out, errs := join()
		joinCovTestJoined(t, s.w, two, res, out, errs)
		if errs != "" {
			t.Errorf("err %s", errs)
		}
	})
	t.Run("a series before the present rules", func(t *testing.T) {
		s, two, _, join := scene(t, false)
		res, out, errs := join()
		joinCovTestJoined(t, s.w, two, res, out, errs)
		if errs != "ROUND-COMMIT: SKIP pre-era stories\n" {
			t.Errorf("err %s", errs)
		}
	})
	t.Run("no record of round 1", func(t *testing.T) {
		s, two, _, join := scene(t, true)
		if err := s.w.FS.Remove(joinCovTestRecord(s.dir)); err != nil {
			t.Fatal(err)
		}
		res, out, errs := join()
		joinCovTestJoined(t, s.w, two, res, out, errs)
		if errs != "" {
			t.Errorf("err %s", errs)
		}
	})
}

// Must-not 23: a plan file that cannot be written leaves a join whose record is written.
func TestJoinCovPlanNotWritten(t *testing.T) {
	s := joinTestNew(t)
	plan := record.JoinPlanPath(s.dir)
	if err := s.w.FS.Mkdir(plan, 0o755); err != nil {
		t.Fatal(err)
	}
	res, out, errs := joinCovTestRun(s.w, s.c, s.args...)
	if body := joinCovTestJoined(t, s.w, s.dir, res, out, errs); !strings.Contains(body, joinPartTestGood) {
		t.Errorf("the record\n%s", body)
	}
	if errs != "NOTE: the plan file "+plan+" was not written; the lines above are the only copy of the plan\n" || strings.Contains(out, "PLAN-FILE:") || !strings.Contains(out, "\nLANE-COUNT: 1\n") {
		t.Errorf("out %s\nerr %s", out, errs)
	}
	if at, ok := res.Values["plan_file"]; ok {
		t.Errorf("plan_file %q", at)
	}
	if names, err := s.w.FS.ReadDir(s.dir); err != nil || len(names) != 2 {
		t.Errorf("%q %v", names, err)
	}
}

// Must-not 10-12, 35, 45: one part, asked of the part check and of the join.
func TestJoinCovPartAndJoin(t *testing.T) {
	basetest.Beside(t)
	drop := func(l string) string { return strings.Replace(joinPartTestGood, l+"\n", "", 1) }
	swap := func(old, now string) string { return strings.Replace(joinPartTestGood, old, now, 1) }
	second := func(l string) string { return "### F-2 MAJOR another\n" + l + "\n" + joinPartTestGood }
	for _, c := range []struct {
		name, text string
		want       string // a part of a refusal both give; "" is a part both take
		cite       string // a token no writer wrote, which each refuses in words of its own
	}{
		{name: "a good part", text: joinPartTestGood},
		{name: "values with trailers", text: swap("called\n- derivations: replayed 1", "unavailable (no answer)\n- derivations: replayed 0 -- none")},
		{name: "line ends with returns", text: strings.ReplaceAll(joinPartTestGood, "\n", "\r\n")},
		{name: "an escalated second entry", text: second("- disposition: escalated\n- edit: tree/z.md\n")},
		{name: "a gap fill", text: swap("- derivation", "- claim now asserted: a gap fill\n- derivation")},
		{name: "a remainder handed off", text: swap("- derivation", "- claim now asserted: Y is outside this shard; escalated below\n- derivation")},

		{name: "no disposition", text: drop("- disposition: repaired"), want: "1.md has no 'disposition:' field"},
		{name: "no edit", text: drop("- edit: tree/a.md"), want: "1.md has no 'edit:' field"},
		{name: "no derivation", text: drop("- derivation: none"), want: "1.md has no 'derivation:' field"},
		{name: "no advisor", text: drop("- advisor: called"), want: "1.md: no advisor: line"},
		{name: "no derivations", text: drop("- derivations: replayed 1"), want: "1.md: no derivations: line"},
		{name: "not replayed", text: swap("replayed 1", "not replayed"), want: "1.md: derivations: not replayed"},
		{name: "deferred to the join", text: swap("replayed 1", "deferred to the join"), want: "1.md: a value outside the grammar: derivations: deferred in a files-mode part"},
		{name: "prose and no entry", text: "# Part 1\n\nNo file was edited.\n", want: "1.md has no 'disposition:' field"},
		{name: "an edit under another key", text: second("- outcome: done\n- edit: n/a\n"), want: "1.md: the F-2 MAJOR another entry carries an 'edit:' line and no 'disposition:' line"},
		{name: "a word outside the five", text: second("- disposition: done\n- edit: n/a\n"), want: "1.md: the F-2 MAJOR another entry is dispositioned 'done'"},
		{name: "a set-aside", text: swap("- derivation", "- claim now asserted: Y is outside this shard\n- derivation"), want: "1.md:1: the F-1 MAJOR the heading entry is dispositioned repaired while its claim sets part of the fix aside"},
		{name: "a ruling with no cite", text: second("- disposition: operator-ruling\n- edit: n/a\n"), want: "1.md: the F-2 MAJOR another entry is dispositioned operator-ruling and carries no '- ruling:' cite"},
		{name: "a ruling that resolves to nothing", text: second("- disposition: operator-ruling\n- edit: n/a\n- ruling: 2030-01-01T00:00:00Z\n"), want: "1.md: the F-2 MAJOR another entry's ruling cite '2030-01-01T00:00:00Z' resolves to nothing"},
		{name: "a file nobody wrote", text: second("- disposition: repaired\n- edit: tree/z.md\n"), cite: "tree/z.md"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := joinTestNew(t)
			path := s.dir + "/1.md"
			joinTestSchema(s, "") // the escalated entry names a file
			joinPartTestPut(t, s.w, path, c.text)
			part := JoinCheckPart(s.w, path, []byte(c.text))
			if part.Fault != "" {
				t.Fatal(part.Fault)
			}
			res, out, errs := joinCovTestRun(s.w, s.c, s.args...)
			if c.want == "" && c.cite == "" {
				if body := joinCovTestJoined(t, s.w, s.dir, res, out, errs); len(part.Refusals) != 0 || !strings.Contains(body, c.text) {
					t.Errorf("the part check refuses %q", part.Refusals)
				}
				for _, l := range part.Lines {
					if strings.HasPrefix(l, "GAPFILL: ") && !strings.Contains(out, l+"\n") {
						t.Errorf("the join lacks %s", l)
					}
				}
				if joinPartTestHas(part.Lines, "GAPFILL: ") != strings.Contains(out, "GAPFILL: ") {
					t.Errorf("one names a gap fill and one does not: %q\n%s", part.Lines, out)
				}
				return
			}
			joinCovTestRefused(t, s.w, s.dir, 1, "", res, out, errs)
			said := strings.Split(strings.TrimSuffix(errs, "\n"), "\n")
			found := false
			for _, r := range part.Refusals {
				if strings.HasPrefix(r, "1.md cites ") {
					found = found || c.cite != "" && strings.HasPrefix(r, "1.md cites "+c.cite+" on an edit: line, and no row of the write ledger ")
					continue
				}
				found = found || c.want != "" && strings.HasPrefix(r, c.want)
				if !slices.Contains(said, "REFUSED: "+r) {
					t.Errorf("the join does not say\n%s\nit says\n%s", r, errs)
				}
			}
			if !found || c.cite != "" && !strings.Contains(errs, "REFUSED: 1.md cites "+c.cite+", which no dispatched agent wrote under ") {
				t.Errorf("the part check\n%s\nthe join\n%s", strings.Join(part.Refusals, "\n"), errs)
			}
			// What the join says of the part's own text, the part check says too.
			for _, l := range said {
				if l = strings.TrimPrefix(l, "REFUSED: "); strings.HasPrefix(l, "1.md") && !strings.HasPrefix(l, "1.md cites ") && !slices.Contains(part.Refusals, l) {
					t.Errorf("the part check does not say\n%s", l)
				}
			}
		})
	}
}

// Must-not 10: a lane part with prose and no entry is taken by both; the same bytes with a list item by neither.
func TestJoinCovLanePart(t *testing.T) {
	for _, c := range []struct {
		text string
		ok   bool
	}{{"# Lane 2\n\nNothing in this lane needed a change.\n", true}, {"# Lane 2\n\n- fixed the heading\n", false}} {
		s := joinTestNew(t)
		dir := s.slot + "/shards/stories-serial-repair-p1"
		joinPartTestPut(t, s.w, dir+"/lane-1.md", joinPartTestGood)
		joinPartTestPut(t, s.w, dir+"/lane-2.md", c.text)
		part := JoinCheckPart(s.w, dir+"/lane-2.md", []byte(c.text))
		res, out, errs := joinCovTestRun(s.w, s.c, append(slices.Clone(s.args), "--artifact", "stories-serial")...)
		if part.Fault != "" || c.ok != (len(part.Refusals) == 0) {
			t.Errorf("%q: %+v", c.text, part)
		}
		if c.ok {
			joinCovTestJoined(t, s.w, dir, res, out, errs)
			continue
		}
		joinCovTestRefused(t, s.w, dir, 1, "REFUSED: lane-2.md has no 'disposition:' field", res, out, errs)
	}
}

// Must-not 37: a ledger that is there and cannot be read is no refusal and no pass.
func TestJoinCovPartFault(t *testing.T) {
	s := joinTestNew(t)
	led := record.ArtifactLedgerPath(s.w)
	if err := s.w.FS.Remove(led); err != nil {
		t.Fatal(err)
	}
	if err := s.w.FS.Mkdir(led, 0o755); err != nil {
		t.Fatal(err)
	}
	a := JoinCheckPart(s.w, s.dir+"/1.md", []byte(joinPartTestGood))
	if !strings.HasPrefix(a.Fault, "the write ledger "+led+" cannot be read: ") || len(a.Refusals) != 0 || len(a.Lines) != 0 {
		t.Errorf("%+v", a)
	}
	if res := JoinPart(s.w, []string{s.dir + "/1.md"}); res.Exit != 2 || s.c.Stdout() != "" {
		t.Errorf("exit %d out %s", res.Exit, s.c.Stdout())
	}
}

// Must-not 13: a part is held to the bytes of its newest seal row.
func TestJoinCovPartSeal(t *testing.T) {
	s := joinTestNew(t)
	path := s.dir + "/1.md"
	mark := func() {
		t.Helper()
		got, err := seal.RecordTool(s.w, record.OutputDir(s.w), seal.ToolWrite{Tool: "Write", FilePath: path, AgentID: "a1"})
		if err != nil || got.Status != seal.RecordAppended {
			t.Fatalf("%+v %v", got, err)
		}
	}
	mark()
	now := joinPartTestGood + "\nOne more line.\n"
	joinPartTestPut(t, s.w, path, now)
	res, out, errs := joinCovTestRun(s.w, s.c, s.args...)
	joinCovTestRefused(t, s.w, s.dir, 1, "REFUSED: "+path+" ", res, out, errs)
	if strings.Count(errs, "REFUSED: ") != 1 {
		t.Errorf("err %s", errs)
	}
	mark()
	res, out, errs = joinCovTestRun(s.w, s.c, s.args...)
	if body := joinCovTestJoined(t, s.w, s.dir, res, out, errs); !strings.Contains(body, now) {
		t.Errorf("the record\n%s", body)
	}
	// No part of a round has a row.
	s = joinTestNew(t)
	joinPartTestPut(t, s.w, s.dir+"/1.md", now)
	// A seal row that cannot be read refuses the join, whatever file it is about, until its line is taken out.
	ledger := record.ArtifactLedgerPath(s.w)
	rows, err := os.ReadFile(ledger)
	if err != nil {
		t.Fatal(err)
	}
	joinPartTestPut(t, s.w, ledger, string(rows)+`{"kind":"content-seal","path":7,"agent_id":"C"}`+"\n")
	line := strconv.Itoa(strings.Count(string(rows), "\n") + 1)
	res, out, errs = joinCovTestRun(s.w, s.c, s.args...)
	joinCovTestRefused(t, s.w, s.dir, 2, "line "+line+" of the write ledger "+ledger+" is a seal row that has a path that is no text", res, out, errs)
	joinPartTestPut(t, s.w, ledger, string(rows))
	res, out, errs = joinCovTestRun(s.w, s.c, s.args...)
	joinCovTestJoined(t, s.w, s.dir, res, out, errs)
}

// Must-not 14, 15: a party round's sources and the seats they name.
func TestJoinCovParty(t *testing.T) {
	basetest.Beside(t)
	from := func(source string) string {
		return strings.Replace(joinPartTestGood, "- disposition", "- source: "+source+"\n- disposition", 1)
	}
	const seat, mark = "# seat\n\n## F-1 a finding\n", "seat-complete: p tea 1 findings=1\n"
	for _, c := range []struct {
		name, part string
		seats      map[string]string
		want       string // "" is a round that is joined
		skip       bool   // the seat rows are named as not judged
	}{
		{name: "a source that resolves", part: from("p-tea.md#F-1"), seats: map[string]string{"p-tea.md": seat}},
		{name: "a sharded seat and no rulebook to judge it by", part: from("p-tea-1.md#F-1"), seats: map[string]string{"p-tea-1.md": seat}, skip: true},
		{name: "a finished seat", part: from("p-tea.md#F-1"), seats: map[string]string{"p-tea.md": seat + mark, "p-pm.md": seat + mark}},
		{name: "no seat directory", part: from("p-tea.md#F-1"), want: "REFUSED: no seat files at "},
		{name: "no source", part: joinPartTestGood, seats: map[string]string{"p-tea.md": seat}, want: "REFUSED: 1.md: the entry 'F-1 MAJOR the heading' carries a disposition and no 'source:' line"},
		{name: "an id only another seat carries", part: from("p-pm.md#F-1"), seats: map[string]string{"p-tea.md": seat, "p-pm.md": "## F-2 x\n"},
			want: "REFUSED: 1.md: source p-pm.md#F-1 is UNRESOLVED -- p-pm.md carries no finding F-1; a source is keyed on the seat file AND the id, because ids collide across seats (F-1 is in: p-tea.md)"},
		{name: "a seat file that is not there", part: from("p-pm.md#F-1"), seats: map[string]string{"p-tea.md": seat}, want: "REFUSED: 1.md: source p-pm.md#F-1 names no seat file ("},
		{name: "another sprint's seat", part: from(joinSeatParty + "/s8/p-tea.md#F-1"), seats: map[string]string{"p-tea.md": seat}, want: "#F-1 names a file outside "},
		{name: "an unfinished seat beside a finished one", part: from("p-tea.md#F-1"), seats: map[string]string{"p-tea.md": seat, "p-pm.md": seat + mark},
			want: "REFUSED: seat file p-tea.md does not end in its 'seat-complete:' line while its step 'p' is in the marker era (p-pm.md)"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := joinTestNew(t)
			dir := s.slot + "/shards/stories-party-repair-p1"
			joinPartTestPut(t, s.w, dir+"/1.md", c.part)
			if !c.skip {
				joinPartTestPut(t, s.w, s.w.Root+"/"+joinSeatRulebook, "The "+joinSeatRowToken+".\n")
			}
			for n, text := range c.seats {
				joinPartTestPut(t, s.w, record.OutputPath(s.w, joinSeatParty+"/s7/"+n), text)
			}
			res, out, errs := joinCovTestRun(s.w, s.c, append(slices.Clone(s.args), "--artifact", "stories-party")...)
			if c.want != "" {
				joinCovTestRefused(t, s.w, dir, 1, c.want, res, out, errs)
				return
			}
			joinCovTestJoined(t, s.w, dir, res, out, errs)
			if skip := strings.Contains(out, joinSeatSkipRulebook(s.w.Root+"/"+joinSeatRulebook)); skip != c.skip {
				t.Errorf("out %s", out)
			}
		})
	}
}

// joinCovTestFS fails to write one file while fail is set.
type joinCovTestFS struct {
	base.FS
	path string
	fail bool
}

func (f *joinCovTestFS) WriteFile(p string, data []byte, mode uint32) error {
	if f.fail && p == f.path {
		return errors.New("the disk is full")
	}
	return f.FS.WriteFile(p, data, mode)
}

// Must-not 19: a join whose record could not be written is finished by the same join, over the same document.
func TestJoinCovRecordNotWritten(t *testing.T) {
	s := joinDocTestNew(t)
	_, now := s.repaired()
	disk := &joinCovTestFS{FS: s.w.FS, path: s.record(), fail: true}
	s.w.FS = disk
	res, out, errs := s.join()
	joinCovTestRefused(t, s.w, s.dir, 2, "could not write the joined record "+s.record()+": the disk is full", res, out, errs)
	if got := s.read(s.doc); got != now {
		t.Errorf("the document\n%s", got)
	}
	disk.fail = false
	res, out, errs = s.join()
	body := joinCovTestJoined(t, s.w, s.dir, res, out, errs)
	if got := s.read(s.doc); got != now {
		t.Errorf("the document after the second join\n%s", got)
	}
	if want := "\n- artifact_sha_before: " + seal.Sha([]byte(joinDocTestText)) + "\n- artifact_sha_after: " + seal.Sha([]byte(now)) + "\n"; !strings.Contains(body, want) {
		t.Errorf("the record\n%s\nlacks\n%s", body, want)
	}
}
