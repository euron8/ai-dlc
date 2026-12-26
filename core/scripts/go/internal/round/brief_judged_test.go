package round

import (
	"bytes"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// A shard key with shell syntax is let through beside a review directory whose sha is 12 lower-case hex digits
// and beside no other, whatever else the mark reads as a review shard.
func TestBriefDispatchTakesShellSyntaxOnlyBesideALowerCaseSha(t *testing.T) {
	w, c := basetest.World(t)
	for _, row := range []struct {
		dir, file string
		ok        bool
	}{
		{"1-code-review-abcdef123456", "2.md", true},
		{"1-code-review-abcdef123456-p2", "cross-01.md", true},
		{"1-qa-validation-000000000000", "2.md", true},
		{"1-code-review-abcde-123456", "2.md", false},
		{"1-code-review-ABCDEF123456", "2.md", false},
		{"1-code-review-abcdefABCDEF", "2.md", false},
		{"1-code-review-\u00e9\u00e9\u00e9\u00e9\u00e9\u00e9", "2.md", false},
		{"1-qa-validation-ABCDEF123456-p2", "cross-01.md", false},
	} {
		args := []string{"--role", "adversary", "--step", "s", "--shard", "1/3 a;b", "--deliverable", tBriefShards(row.dir) + "/" + row.file,
			"--mark-step", "x", "--out", tBriefRounds("d")}
		if row.ok {
			if r := BriefDispatch(w, args); r.Exit != 0 {
				t.Errorf("%s/%s: exit %d: %s", row.dir, row.file, r.Exit, c.Stderr())
			}
			continue
		}
		if _, _, review := WaitReviewShardKey(tBriefShards(row.dir) + "/" + row.file); !review {
			t.Errorf("%s/%s: the mark reads no review shard, so this row judges nothing", row.dir, row.file)
		}
		before := tWaitTree(t, w)
		tBriefRefused(t, row.dir+"/"+row.file, BriefDispatch(w, args), 1, BriefRefusedShard)
		tWaitSameTree(t, row.dir, before, tWaitTree(t, w))
	}
}

// A citation whose line has no end does not stand for the step the repair was given: that step is checked too.
func TestBriefPartyRepairChecksTheGivenStepWhenACitationHasNoLineEnd(t *testing.T) {
	s := joinSeatTestScene(t)
	var said bytes.Buffer
	w := s.w
	w.Stderr = &said
	tBriefCurrent(t, false)
	_, _, _, args := tBriefRepair(t, w)
	party := tBriefSet(args, "--artifact", "stories-party")
	s.seat("prd-pm-1.md", "# pm 1\n\n"+waitMarkLine(WaitSeatToken, "prd pm 1", strings.Repeat("0123456789abcdef", 4), WaitFindingsField+"1")+"\n")
	s.commit(900)
	s.rulebook()
	s.commit(1000)
	s.seat("stories-pm-1.md", "# pm 1\n")
	s.commit(1200)
	tWaitPut(t, w, "in/find/1.txt", "x/prd-pm-1.md#F-1 the gap")
	before := tWaitTree(t, w)
	tBriefRefused(t, "a citation with no line end", BriefRepair(w, party), 1, BriefRefusedSeatRows)
	if !strings.Contains(said.String(), "the party repair of prd stories (sprint") {
		t.Errorf("the refusal does not name the given step: %s", said.String())
	}
	tWaitSameTree(t, "a citation with no line end", before, tWaitTree(t, w))
	// Two seats of one step, each cited without a line end, do not settle it either.
	s.seat("prd-pm-2.md", "# pm 2\n\n"+waitMarkLine(WaitSeatToken, "prd pm 2", strings.Repeat("0123456789abcdef", 4), WaitFindingsField+"1")+"\n")
	tWaitPut(t, w, "in/find/2.txt", "x/prd-pm-2.md#F-1 the gap")
	before = tWaitTree(t, w)
	tBriefRefused(t, "two citations with no line end", BriefRepair(w, party), 1, BriefRefusedSeatRows)
	tWaitSameTree(t, "two citations with no line end", before, tWaitTree(t, w))
	tWaitPut(t, w, "in/find/2.txt", "y#F-1\n")
	// Of two seats of one step, one cited with its line end settles it.
	said.Reset()
	tWaitPut(t, w, "in/find/2.txt", "x/prd-pm-2.md#F-1 the gap\n")
	if r := BriefRepair(w, party); r.Exit != 0 {
		t.Errorf("one of two seats cited with its line end: exit %d: %s", r.Exit, said.String())
	}
	tWaitPut(t, w, "in/find/2.txt", "y#F-1\n")
	// The same line with its end, on its own and beside one without, settles the step.
	for _, text := range []string{"x/prd-pm-1.md#F-1 the gap\n", "x/prd-pm-1.md#F-1 the gap\nx/prd-pm-1.md#F-2 more"} {
		said.Reset()
		tWaitPut(t, w, "in/find/1.txt", text)
		if r := BriefRepair(w, party); r.Exit != 0 {
			t.Errorf("%q: exit %d: %s", text, r.Exit, said.String())
		}
	}
}

// A given step that is no step name is refused before the seats of a step the findings cite are looked at.
func TestBriefPartyRepairJudgesEveryStepsNameBeforeAnySeat(t *testing.T) {
	s := joinSeatTestScene(t)
	var said bytes.Buffer
	w := s.w
	w.Stderr = &said
	tBriefCurrent(t, false)
	_, _, _, args := tBriefRepair(t, w)
	s.rulebook()
	s.commit(1000)
	s.seat("prd-pm-1.md", "# pm 1\n\n"+waitMarkLine(WaitSeatToken, "prd pm 1", strings.Repeat("0123456789abcdef", 4), WaitFindingsField+"1")+"\n")
	s.commit(1200)
	tWaitPut(t, w, "in/find/1.txt", "x/prd-pm-1.md#F-1 the gap")
	for _, row := range []struct{ artifact, said string }{
		{"a\x1b[2J-party", `the party repair's step '"a\x1b[2J"' is not a step name`},
		{"stories-party", "the party repair of prd stories (sprint"},
	} {
		said.Reset()
		tBriefRefused(t, row.artifact, BriefRepair(w, tBriefSet(args, "--artifact", row.artifact)), 1, BriefRefusedSeatRows)
		if text := said.String(); !strings.Contains(text, row.said) || strings.Contains(text, "\x1b") {
			t.Errorf("%q: printed %q", row.artifact, text)
		}
	}
}

// The serial record is judged by the path the brief carries, wherever the caller stands.
func TestBriefSingleJudgesTheRecordAsTheBriefSpellsIt(t *testing.T) {
	w, _ := basetest.World(t)
	tBriefCurrent(t, false)
	_, out := tBriefFiles(t, w)
	shards := tBriefShards("foo")
	tWaitPut(t, w, shards+"/keep", "")
	tWaitPut(t, w, "in/single.txt", "x/1.md#F-1\n")
	args := []string{"--sprint", tBriefSprint, "--artifact", "stories", "--pass", "2", "--deliverable", "foo-repair-p2.md",
		"--findings", filepath.Join(w.Root, "in/single.txt"), "--subject", filepath.Join(w.Root, "stories/a.md"), "--out-dir", filepath.Join(w.Root, out)}
	in := w
	in.Cwd = filepath.Join(w.Root, shards)
	before := tWaitTree(t, w)
	tBriefRefused(t, "from a shard directory", BriefSingle(in, args), 1, BriefRefusedDeliverable)
	tWaitSameTree(t, "from a shard directory", before, tWaitTree(t, w))
	in.Cwd = filepath.Join(w.Root, "stories")
	if r := BriefSingle(in, args); r.Exit != 0 {
		t.Errorf("from another directory: exit %d", r.Exit)
	}
}

// What a message prints of a name, a word or an argument writes no line of its own.
func TestBriefMessagesPrintNoLineOfAnOddName(t *testing.T) {
	forged := "\nREFUSED: forged line\n"
	t.Run("a seat file no line can hold", func(t *testing.T) {
		s := joinSeatTestScene(t)
		var said bytes.Buffer
		w := s.w
		w.Stderr = &said
		tBriefCurrent(t, false)
		_, _, _, args := tBriefRepair(t, w)
		s.rulebook()
		s.commit(1000)
		s.seat("stories-pm-1"+forged+".md", "# pm 1\n")
		s.commit(1200)
		tBriefRefused(t, "an odd seat", BriefRepair(w, tBriefSet(args, "--artifact", "stories-party")), 2, "")
		if text := said.String(); strings.Contains(text, forged) || !strings.Contains(text, "forged line") {
			t.Errorf("the join's lines: %q", text)
		}
	})
	odd := "a\x1b[2J"
	for _, row := range []struct {
		name string
		run  func(t *testing.T, w base.World) base.Result
		want string
	}{
		{"an unknown argument", func(t *testing.T, w base.World) base.Result { return BriefDispatch(w, []string{"--" + odd, "x"}) }, strconv.Quote("--" + odd)},
		{"a field with no key", func(t *testing.T, w base.World) base.Result {
			return BriefDispatch(w, []string{"--role", "r", "--step", "s", "--mark-step", "m", "--deliverable", "o/r.md", "--out", tBriefRounds("d"), "--field", "x" + forged})
		}, strconv.Quote("x" + forged)},
		{"a shard key", func(t *testing.T, w base.World) base.Result {
			return BriefDispatch(w, []string{"--role", "r", "--step", "s", "--mark-step", "m", "--deliverable", "o/r.md", "--out", tBriefRounds("d"), "--shard", "1/2 ;" + odd})
		}, strconv.Quote("1/2 ;" + odd)},
		{"a findings directory", func(t *testing.T, w base.World) base.Result {
			_, _, _, args := tBriefRepair(t, w)
			tWaitPut(t, w, odd+"/9.txt", "x#F-1\n")
			return BriefRepair(w, tBriefSet(args, "--findings-dir", odd))
		}, strconv.Quote(odd)},
		{"a cross token with no owner", func(t *testing.T, w base.World) base.Result {
			rd, _, _, args := tBriefRepair(t, w)
			plan := tBriefPlan(t, w, rd, "LANE-ARTIFACT: x --pass 1")
			tWaitPut(t, w, "in/find/cross.txt", "x/"+odd+".md#F-1\n")
			return BriefCross(w, append(args, "--plan-file", plan))
		}, strconv.Quote("x/" + odd + ".md#F-1")},
		{"a cross token that is no route key", func(t *testing.T, w base.World) base.Result {
			_, _, _, args := tBriefRepair(t, w)
			tWaitPut(t, w, "in/find/cross.txt", "no-key"+odd+"\n")
			return BriefRepair(w, args)
		}, `no-keya\x1b[2J`},
		{"a plan's pass", func(t *testing.T, w base.World) base.Result {
			_, _, _, args := tBriefRepair(t, w)
			tWaitPut(t, w, "in/plan", "LANE-ARTIFACT: x --pass "+odd+"\n")
			return BriefCross(w, append(args, "--plan-file", "in/plan"))
		}, strconv.Quote(odd)},
	} {
		t.Run(row.name, func(t *testing.T) {
			w, c := basetest.World(t)
			tBriefCurrent(t, false)
			if r := row.run(t, w); r.Exit == 0 {
				t.Fatalf("exit 0")
			}
			if text := c.Stderr(); !strings.Contains(text, row.want) || strings.Contains(text, "\x1b") || strings.Contains(text, forged) {
				t.Errorf("printed %q, want %s in it", text, row.want)
			}
		})
	}
	if got := briefPrompt("out"+odd+"/1.brief", 1, false, false, "r", "r"); strings.Contains(got, "\x1b") {
		t.Errorf("no prompt, outside the area: %q", got)
	}
	if got := briefPrompt("out"+odd+"/1.brief", 1<<20, true, false, "r", "r"); strings.Contains(got, "\x1b") {
		t.Errorf("no prompt, over the limit: %q", got)
	}
}

// Arguments and map rows no verb takes, each beside the same run without it.
func TestBriefRoundRefusesAnArgumentOrARowItCannotTake(t *testing.T) {
	w, _ := basetest.World(t)
	tBriefCurrent(t, false)
	sdir, out := tBriefFiles(t, w)
	args := tBriefReviewArgs(sdir, out)
	tWaitPut(t, w, "in/cr.tsv", "1\ta.md\r\n2\tb.md\n")
	before := tWaitTree(t, w)
	for _, row := range []struct {
		name string
		args []string
		exit int
		word string
	}{
		{"a carriage return in a map row", tBriefSet(args, "--map", "in/cr.tsv"), 1, BriefRefusedMapRow},
		{"a NUL in an argument", append(append([]string{}, args...), "--step-label", "a\x00b"), 2, ""},
		{"a sprint that is no number", tBriefSet(args, "--sprint", "7a"), 2, ""},
		{"no sprint", tBriefSet(args, "--sprint", ""), 2, ""},
	} {
		tBriefRefused(t, row.name, BriefAdversary(w, row.args), row.exit, row.word)
		tWaitSameTree(t, row.name, before, tWaitTree(t, w))
	}
	if r := BriefAdversary(w, append(append([]string{}, args...), "--step-label", "ab")); r.Exit != 0 {
		t.Errorf("the round itself: exit %d", r.Exit)
	}
}

// A sprint that is no number is refused as one, not by the directory it would name.
func TestBriefRoundNamesTheSprintItRefuses(t *testing.T) {
	w, c := basetest.World(t)
	tBriefCurrent(t, false)
	sdir, out := tBriefFiles(t, w)
	tBriefRefused(t, "a sprint that is no number", BriefAdversary(w, tBriefSet(tBriefReviewArgs(sdir, out), "--sprint", "7a")), 2, "")
	if !strings.Contains(c.Stderr(), "--sprint <N> is required and numeric") {
		t.Errorf("printed %q", c.Stderr())
	}
}

// An elicitation region that names no skill cannot tell its reader what to run.
func TestBriefElicitationRefusesARegionWithNoSkill(t *testing.T) {
	w, _ := basetest.World(t)
	tBriefCurrent(t, false)
	_, out := tBriefFiles(t, w)
	sdir := tBriefShards("stories-elicitation")
	region := tBriefRegion("elicitation")
	bare := strings.Replace(region, "\nskill: ", "\nskill:# ", 1)
	if bare == region {
		t.Fatalf("the region names its skill in another form: %q", region)
	}
	tWaitPut(t, w, "in/whole.md", region+"\n")
	tWaitPut(t, w, "in/bare.md", bare+"\n")
	args := tBriefSet(tBriefSet(tBriefReviewArgs(sdir, out), "--round", "elicitation"), "--shard-dir", sdir)
	before := tWaitTree(t, w)
	tBriefRefused(t, "no skill", BriefAdversary(w, append(append([]string{}, args...), "--procedures-file", "in/bare.md")), 1, BriefRefusedProvenance)
	tWaitSameTree(t, "no skill", before, tWaitTree(t, w))
	if r := BriefAdversary(w, append(append([]string{}, args...), "--procedures-file", "in/whole.md")); r.Exit != 0 {
		t.Errorf("a region with its skill: exit %d", r.Exit)
	}
}

// The default role file given by a caller who stands elsewhere keeps the sentence that sends the reader to it.
func TestBriefRoleFileGivenFromElsewhereKeepsItsSentence(t *testing.T) {
	w, c := basetest.World(t)
	tBriefCurrent(t, true)
	sdir, out := tBriefFiles(t, w)
	role := tBriefRoleFile("adversary")
	args := append(tBriefReviewArgs(sdir, out), "--role-file", role)
	if r := BriefAdversary(w, args); r.Exit != 0 {
		t.Fatalf("from the root: exit %d: %s", r.Exit, c.Stderr())
	}
	if got := tWaitRead(t, filepath.Join(w.Root, out, "1.brief")); strings.Contains(got, role) {
		t.Errorf("from the root the brief still names %s", role)
	}
	in := w
	in.Cwd = filepath.Join(w.Root, "in")
	in.FS = base.OSFS(in.Cwd)
	out2 := tBriefRounds("r2")
	for i := range args {
		switch args[i] {
		case "in/map.tsv", "in/focus.txt", "stories", sdir, out:
			if args[i-1] == "--artifact" {
				continue
			}
			if args[i] == out {
				args[i] = out2
			}
			args[i] = filepath.Join(w.Root, args[i])
		case role:
			args[i] = "../" + role
		}
	}
	if r := BriefAdversary(in, args); r.Exit != 0 {
		t.Fatalf("from in/: exit %d: %s", r.Exit, c.Stderr())
	}
	if got := tWaitRead(t, filepath.Join(w.Root, out2, "1.brief")); !strings.Contains(got, role) {
		t.Errorf("from in/ the brief does not name %s:\n%s", role, got)
	}
}

// The subject's manifest with a file row only one of its two readings takes, and a subject that is one part.
func TestBriefAdversaryOfTheSubjectJudgesItsManifest(t *testing.T) {
	b := tBriefSubjectScene(t)
	tBriefCurrent(t, false)
	w, args := b.w, b.reviewArgs(tBriefRounds("r1"))
	whole := tWaitRead(t, filepath.Join(w.Root, b.manifest))
	odd := strings.Replace(whole, "\nfile: prd", "\n  file: more specs/more.md\nfile: prd", 1)
	if odd == whole {
		t.Fatalf("the manifest has another form:\n%s", whole)
	}
	tWaitPut(t, w, b.manifest, odd)
	before := tWaitTree(t, w)
	tBriefRefused(t, "an indented file row", BriefAdversary(w, args), 1, BriefRefusedSubject)
	tWaitSameTree(t, "an indented file row", before, tWaitTree(t, w))
	tWaitPut(t, w, b.manifest, whole)
	if r := BriefAdversary(w, args); r.Exit != 0 {
		t.Errorf("the manifest itself: exit %d: %s", r.Exit, b.said.String())
	}
	// The requirements file as it is at the base is no part, and the spec alone is one: no round is written for it.
	tWaitPut(t, w, "specs/prd.md", "# P\n\n## One\n\nold one\n\n## Two\n\nold two\n")
	before = tWaitTree(t, w)
	tBriefRefused(t, "a subject of one part", BriefAdversary(w, tBriefSet(args, "--out-dir", tBriefRounds("r2"))), 1, BriefRefusedSerial)
	tWaitSameTree(t, "a subject of one part", before, tWaitTree(t, w))
}

// The repair of a subject carries the locked text it is given, and refuses one it cannot read.
func TestBriefRepairOfTheSubjectCarriesTheGatedText(t *testing.T) {
	b := tBriefSubjectScene(t)
	tBriefCurrent(t, false)
	w, out, rd := b.w, tBriefRounds("r1"), tBriefShards("requirements-repair-p1")
	split := record.PartSubjectSplit{Sprint: tBriefSprint, Base: b.base, Manifest: b.manifest}
	for _, row := range b.rows {
		part := record.PartSubjectPart{PartSubjectRow: row, Section: "-"}
		if row.Heading != record.PartSubjectWhole {
			part.Section = rd + "/sections/" + row.Stem + "-" + row.Ordinal + ".md"
			tWaitPut(t, w, part.Section, "copy\n")
		}
		split.Parts = append(split.Parts, part)
	}
	tWaitPut(t, w, rd+"/."+"subject", string(record.PartSubjectSplitEncode(split)))
	ord := b.rows[0].Ordinal
	tWaitPut(t, w, "in/sfind/"+ord+".txt", "x/1.md#F-1\n")
	tWaitPut(t, w, "in/gated.txt", "the locked words\n")
	args := []string{"--axis", "subject", "--sprint", tBriefSprint, "--artifact", "requirements", "--pass", "1", "--shard-dir", rd,
		"--map", "in/smap.tsv", "--findings-dir", "in/sfind", "--out-dir", out, "--gated", "in/gated.txt"}
	before := tWaitTree(t, w)
	tBriefRefused(t, "a gated file that is not there", BriefRepair(w, tBriefSet(args, "--gated", "in/absent.txt")), 2, "")
	tWaitSameTree(t, "a gated file that is not there", before, tWaitTree(t, w))
	if r := BriefRepair(w, args); r.Exit != 0 {
		t.Fatalf("exit %d: %s", r.Exit, b.said.String())
	}
	if got := tWaitRead(t, filepath.Join(w.Root, out, ord+".brief")); !strings.Contains(got, "the locked words") {
		t.Errorf("the brief does not carry the gated text:\n%s", got)
	}
}

// A section split that is not whole, or has no row for a part with findings, is refused.
func TestBriefRepairOfSectionsRefusesASplitThatIsNotWhole(t *testing.T) {
	w, c := basetest.World(t)
	tBriefCurrent(t, false)
	_, out := tBriefFiles(t, w)
	rd := tBriefShards("prd-repair-p1")
	tWaitPut(t, w, "in/prd.md", "# P\n\n## One\n\ntext\n\n## Two\n\ntext\n")
	tWaitPut(t, w, "in/map.tsv", "1\t1\t5\tOne\n2\t6\t9\tTwo\n")
	tWaitPut(t, w, "in/find/2.txt", "x/2.md#F-1\n")
	tWaitPut(t, w, rd+"/sections/2.md", "## Two\n")
	args := []string{"--axis", "sections", "--sprint", tBriefSprint, "--artifact", "prd", "--pass", "1", "--shard-dir", rd,
		"--map", "in/map.tsv", "--findings-dir", "in/find", "--out-dir", out, "--doc", "in/prd.md"}
	one, two := "part\t1\t1\t5\tOne\n", "part\t2\t6\t9\tTwo\n"
	manifest := rd + "/sections/." + "manifest"
	for _, row := range []struct{ name, text, said string }{
		{"no last line end", one + strings.TrimSuffix(two, "\n"), "is not a section split's manifest"},
		{"a row with a field too many", "part\t1\t1\t5\tOne\tmore\n" + two, "is not a section split's manifest"},
		{"no row for the part", one, "has no part row for map ordinal 2"},
	} {
		tWaitPut(t, w, manifest, row.text)
		before := tWaitTree(t, w)
		tBriefRefused(t, row.name, BriefRepair(w, args), 1, BriefRefusedSplit)
		tWaitSameTree(t, row.name, before, tWaitTree(t, w))
		if !strings.Contains(c.Stderr(), row.said) {
			t.Errorf("%s: no line says %q: %s", row.name, row.said, c.Stderr())
		}
	}
	tWaitPut(t, w, manifest, one+two)
	if r := BriefRepair(w, args); r.Exit != 0 {
		t.Errorf("the whole split: exit %d: %s", r.Exit, c.Stderr())
	}
}

// A party round's part members on the two axes whose parts are spans: the lines, the file and the part key
// come from their own columns.
func TestBriefPartyNamesTheSpanOfASectionAndOfASubjectPart(t *testing.T) {
	w, c := basetest.World(t)
	tBriefCurrent(t, false)
	tBriefFiles(t, w)
	tWaitPut(t, w, "in/cited.txt", "SUFFIX a b\n")
	tWaitPut(t, w, "in/doc.md", "# D\n")
	tWaitPut(t, w, "in/sec.tsv", "1\t11\t25\tOne\n2\t26\t39\tTwo\n")
	tWaitPut(t, w, "in/sub.tsv", "1\tspecs/SPEC.md\t11\t25\tSPEC whole\n2\tspecs/prd.md\t26\t39\tprd Two\n")
	doc := append(tBriefPartyArgs(""), "--doc", "in/doc.md")
	for _, row := range []struct{ axis, name, mapFile, part, cross string }{
		{"sections", "s1", "in/sec.tsv", "shard: 2/2 Two\nrole: qa\n\nYour span: lines 26-39 of the REAL document in/doc.md (", "\nSubject: the whole document in/doc.md (read it in "},
		{"subject", "s2", "in/sub.tsv", "shard: 2/2 prd Two\nrole: qa\n\nYour span: lines 26-39 of specs/prd.md, part 2 of the subject (", "\nSubject: every subject file the map below names, whole ("},
	} {
		out := tBriefRounds(row.name)
		args := tBriefSet(tBriefSet(tBriefSet(doc, "--axis", row.axis), "--map", row.mapFile), "--out-dir", out)
		if r := BriefParty(w, args); r.Exit != 0 || r.Values[BriefValueBriefs] != "6" {
			t.Errorf("%s: exit %d values %v: %s", row.axis, r.Exit, r.Values, c.Stderr())
			continue
		}
		if got := tWaitRead(t, filepath.Join(w.Root, out, "qa-2.brief")); !strings.Contains(got, row.part) {
			t.Errorf("%s: qa-2.brief does not hold %q:\n%s", row.axis, row.part, got)
		}
		if got := tWaitRead(t, filepath.Join(w.Root, out, "qa-cross.brief")); !strings.Contains(got, row.cross) || !strings.Contains(got, "The map (2 parts):\n"+strings.TrimSuffix(tWaitRead(t, filepath.Join(w.Root, row.mapFile)), "\n")) {
			t.Errorf("%s: qa-cross.brief does not hold %q and the map:\n%s", row.axis, row.cross, got)
		}
	}
}

// A party repair with no findings directory is told so before any seat is looked at.
func TestBriefPartyRepairAsksForItsFindingsDirectoryFirst(t *testing.T) {
	s := joinSeatTestScene(t)
	var said bytes.Buffer
	w := s.w
	w.Stderr = &said
	tBriefCurrent(t, false)
	_, _, _, args := tBriefRepair(t, w)
	s.rulebook()
	s.commit(1000)
	s.seat("stories-pm-1.md", "# pm 1\n")
	s.commit(1200)
	party := tBriefSet(args, "--artifact", "stories-party")
	tBriefRefused(t, "the seat itself", BriefRepair(w, party), 1, BriefRefusedSeatRows)
	for _, dir := range []string{"", "in/absent"} {
		said.Reset()
		tBriefRefused(t, "findings in "+strconv.Quote(dir), BriefRepair(w, tBriefSet(party, "--findings-dir", dir)), 2, "")
		if !strings.Contains(said.String(), "--findings-dir DIR is required") {
			t.Errorf("findings in %q: printed %q", dir, said.String())
		}
	}
}

// A seat file whose name holds a control character cannot be checked, and is named in quotes.
func TestBriefPartyRepairQuotesAnOddSeatItCannotCheck(t *testing.T) {
	s := joinSeatTestScene(t)
	var said bytes.Buffer
	w := s.w
	w.Stderr = &said
	tBriefCurrent(t, false)
	_, _, _, args := tBriefRepair(t, w)
	s.rulebook()
	s.commit(1000)
	s.seat("stories-pm\x1b[2J-1.md", "# pm 1\n")
	tWaitPut(t, w, record.OutputName+"/spawn-ledger.jsonl", "{}\n")
	s.commit(1200)
	tBriefRefused(t, "an odd seat", BriefRepair(w, tBriefSet(args, "--artifact", "stories-party")), 2, "")
	if text := said.String(); strings.Contains(text, "\x1b") || !strings.Contains(text, `stories-pm\x1b[2J-1.md`) {
		t.Errorf("printed %q", text)
	}
}
