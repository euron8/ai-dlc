package round

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// Must-not 20: the previous pass's record is the highest adversarial pass below this one, by number.
func TestBriefPredecessorIsTheHighestPassBelowThisOne(t *testing.T) {
	prior := []string{"a/x-adversarial-p2.md", "a/x-adversarial-p10.md", "a/x-adversarial-p9.md", "a/x-repair-p11.md", "a/x-adversarial-p.md", "a/x-adversarial-p3.txt", "a/x-adversarial-p3x.md"}
	for _, c := range []struct{ pass, want string }{
		{"12", "a/x-adversarial-p10.md"}, {"10", "a/x-adversarial-p9.md"}, {"9", "a/x-adversarial-p2.md"}, {"3", "a/x-adversarial-p2.md"}, {"2", ""}, {"1", ""},
	} {
		if got := briefPredecessor(prior, c.pass); got != c.want {
			t.Errorf("pass %s: %q, want %q", c.pass, got, c.want)
		}
	}
	if got := briefPredecessor([]string{"a/x-repair-p1.md"}, "5"); got != "" {
		t.Errorf("no adversarial record among the prior ones gave %q", got)
	}
}

// Must-not 20: the whole-story rule stands in a files-axis part brief that has a previous pass record, and
// nowhere else.
func TestBriefWholeStoryRuleIsOnlyInAPartBriefOfTheFilesAxis(t *testing.T) {
	const rule = "Your story is reviewed WHOLE"
	in := func(axis string, row []string, prior ...string) briefAdvIn {
		return briefAdvIn{Round: "review", Axis: axis, Sprint: "7", Artifact: "stories", Pass: "3", ShardDir: "d", Rows: []briefMapRow{{F: row}}, K: 1, AllOrd: "1",
			SubjectDir: "s", Doc: "doc.md", RoleFile: "r", RoleName: "adversary", Sent: true, StepLabel: "l", Focus: "f", Prior: prior, Region: tBriefRegion("adversary-pass")}
	}
	for _, c := range []struct {
		name       string
		in         briefAdvIn
		part, pred string
	}{
		{"files with a previous pass", in(briefAxisFiles, []string{"1", "a.md"}, "o/x-adversarial-p1.md", "o/x-adversarial-p2.md", "o/x-repair-p2.md"), "yes", "o/x-adversarial-p2.md"},
		{"files with only a repair record", in(briefAxisFiles, []string{"1", "a.md"}, "o/x-repair-p2.md"), "no", ""},
		{"files with only this pass and later", in(briefAxisFiles, []string{"1", "a.md"}, "o/x-adversarial-p3.md", "o/x-adversarial-p4.md"), "no", ""},
		{"files with no prior record", in(briefAxisFiles, []string{"1", "a.md"}), "no", ""},
		{"sections with a previous pass", in(briefAxisSections, []string{"1", "1", "9", "One"}, "o/x-adversarial-p2.md"), "no", ""},
	} {
		names, texts, no := briefAdvBriefs(c.in)
		if no != nil || len(texts) != 2 || names[1] != "cross" {
			t.Fatalf("%s: %v %v", c.name, names, no)
		}
		if got := strings.Contains(texts[0], rule); got != (c.part == "yes") {
			t.Errorf("%s: the part brief carries the rule: %v", c.name, got)
		}
		if c.pred != "" && !strings.Contains(texts[0], "read the previous pass record `"+c.pred+"`") {
			t.Errorf("%s: the part brief does not name %s", c.name, c.pred)
		}
		// A previous pass that gives one bare sha: compared when it is of the seat's own story, and of no use when it is of another.
		for _, says := range []string{
			"A bare sha is the sha of the file that the record's `artifact:` line names: when that is your story file, compare with that sha; ",
			"when it is another file, the record gives no sha for your story. ",
			"When they differ, or the record gives no sha for your story, review the repair.",
		} {
			if strings.Contains(texts[0], says) != (c.pred != "") || strings.Contains(texts[1], says) {
				t.Errorf("%s: %q in the part brief: %v, in the cross brief: %v", c.name, says, strings.Contains(texts[0], says), strings.Contains(texts[1], says))
			}
		}
		if strings.Contains(texts[1], rule) {
			t.Errorf("%s: the cross brief carries the rule", c.name)
		}
	}
}

// tBriefMarks is every mark command a brief names, as the words after the program.
func tBriefMarks(t *testing.T, text string) [][]string {
	t.Helper()
	var out [][]string
	open := "/go/ai-dlc " + WaitMarkVerb
	for rest := text; ; {
		at := strings.Index(rest, open)
		if at < 0 {
			return out
		}
		rest = rest[at:]
		end := strings.Index(rest, "`")
		if end < 0 {
			t.Fatalf("a mark command that never closes: %q", rest)
		}
		out = append(out, strings.Split(rest[len(open):end], " ")[1:])
		rest = rest[end:]
	}
}

// Must-not 3: each mark a brief names is one the mark verb takes, with the step word that verb derives from
// the record's own directory.
func TestBriefMarksAreMarksTheMarkVerbTakes(t *testing.T) {
	check := func(name, text string, want int, repair bool, step, seat, shard string) {
		t.Helper()
		marks := tBriefMarks(t, text)
		if len(marks) != want {
			t.Errorf("%s: %d mark commands, want %d", name, len(marks), want)
		}
		for _, words := range marks {
			if len(words) > 0 && words[len(words)-1] == WaitFindingsField+"<n>" {
				words = append(append([]string{}, words[:len(words)-1]...), WaitFindingsField+"4")
			}
			m, why := waitMarkParse(words)
			if why != "" {
				t.Errorf("%s: the mark verb does not take %v: %s", name, words, why)
				continue
			}
			if m.Repair != repair {
				t.Errorf("%s: %v reads as a repair mark: %v", name, words, m.Repair)
			}
			if !repair && (m.Fields != step+" "+seat+" "+shard || m.Findings != 4) {
				t.Errorf("%s: the mark's fields are %q with %d findings, want %q", name, m.Fields, m.Findings, step+" "+seat+" "+shard)
			}
		}
	}
	for _, c := range []struct{ axis, dir string }{
		{briefAxisFiles, tBriefShards("3-stories-p2")}, {briefAxisSections, tBriefShards("3-prd-p2")}, {briefAxisSubject, tBriefShards("3-requirements-p2")},
	} {
		row := []string{"2", "a.md"}
		switch c.axis {
		case briefAxisSections:
			row = []string{"2", "1", "9", "One"}
		case briefAxisSubject:
			row = []string{"2", "f.md", "1", "9", "One"}
		}
		_, texts, no := briefAdvBriefs(briefAdvIn{Round: "review", Axis: c.axis, Sprint: "3", Artifact: "x", Pass: "2", ShardDir: c.dir, Rows: []briefMapRow{{F: row}}, K: 2, AllOrd: "1, 2",
			SubjectDir: "s", Doc: "doc.md", RoleFile: "r", RoleName: "adversary", Sent: true, StepLabel: "l", Focus: "f", Region: tBriefRegion("adversary-pass")})
		if no != nil {
			t.Fatalf("%s: %s", c.axis, no.Text)
		}
		check(c.axis+" part", texts[0], 1, false, WaitHeaderConvergence, briefAdvSeat, "2")
		check(c.axis+" cross", texts[1], 1, false, WaitHeaderConvergence, briefAdvSeat, "cross")
	}
	dir := tBriefShards("3-stories-repair-p2")
	check("a repair part", briefMarkClose("e", dir+"/2.md", WaitStepWord(dir), "2"), 1, false, WaitStepWord(dir), WaitRemediatorSeat, "2")
	// A dispatch brief: the plain mark, the review shard's own key, and the repair mark.
	w, c := basetest.World(t)
	out := tBriefRounds("m")
	brief := func(args ...string) string {
		t.Helper()
		before := len(c.Stdout())
		if r := BriefDispatch(w, append(args, "--out", out)); r.Exit != 0 {
			t.Fatalf("%v: exit %d: %s", args, r.Exit, c.Stderr())
		}
		return tWaitRead(t, filepath.Join(w.Root, strings.TrimSuffix(c.Stdout()[before:], "\n")))
	}
	check("a dispatch", brief("--role", "reviewer", "--step", "s", "--deliverable", "out/r.md", "--mark-step", "review"), 1, false, "review", "reviewer", "none")
	shardFile := tBriefShards("3-code-review-0123456789ab") + "/2.md"
	_, key, ok := WaitReviewShardKey(shardFile)
	if !ok {
		t.Fatalf("%s is no review shard", shardFile)
	}
	check("a review shard", brief("--role", "reviewer", "--step", "s", "--shard", "2/5 x", "--deliverable", shardFile, "--mark-step", "review"), 1, false, "review", "reviewer", key)
	check("a serial repair", brief("--role", "remediator", "--step", "s", "--deliverable", "stories/stories-repair-p3.md", "--mark-step", "repair"), 1, true, "", "", "")
}

// Must-not 5: a brief of exactly the limit is written and read back; one byte more is refused and leaves
// nothing.
func TestBriefOfExactlyTheLimitIsWrittenAndOneByteMoreIsRefused(t *testing.T) {
	w, c := basetest.World(t)
	out := tBriefRounds("edge")
	args := func(n int) []string {
		return []string{"--role", "reviewer", "--step", "s", "--deliverable", "out/r.json", "--mark-step", "x", "--field", "task=" + strings.Repeat("x", n), "--out", out}
	}
	if r := BriefDispatch(w, args(1)); r.Exit != 0 {
		t.Fatalf("exit %d: %s", r.Exit, c.Stderr())
	}
	path := filepath.Join(w.Root, out, "reviewer-s.md")
	fill := record.BriefLimit - len(tWaitRead(t, path)) + 1
	if r := BriefDispatch(w, args(fill+1)); r.Exit != 1 || r.Values[BriefValueRefused] != BriefRefusedSize {
		t.Fatalf("one byte over: exit %d values %v", r.Exit, r.Values)
	}
	if got := len(tWaitRead(t, path)); got == record.BriefLimit+1 {
		t.Errorf("the refused brief was written")
	}
	if r := BriefDispatch(w, args(fill)); r.Exit != 0 {
		t.Fatalf("at the limit: exit %d: %s", r.Exit, c.Stderr())
	}
	if got := len(tWaitRead(t, path)); got != record.BriefLimit {
		t.Fatalf("the brief is %d bytes, want %d", got, record.BriefLimit)
	}
	if _, ok, _ := record.BriefExpand(w, "Brief: "+out+"/reviewer-s.md\n"); !ok {
		t.Errorf("a brief of exactly the limit is not read")
	}
	if no := briefSizeNo("x", strings.Repeat("x", record.BriefLimit-1), ""); no != nil {
		t.Errorf("a text that is the limit with its line end is refused")
	}
	if no := briefSizeNo("x", strings.Repeat("x", record.BriefLimit), ""); no == nil || no.Word != BriefRefusedSize {
		t.Errorf("a text one byte over with its line end is not refused")
	}
}

// The locked text and the prior records stand in every brief of a review; a numbered pass says it reviews
// the repair, an elicitation does not.
func TestBriefAdversaryCarriesTheLockedTextAndThePriorRecords(t *testing.T) {
	in := briefAdvIn{Round: "review", Axis: briefAxisSections, Sprint: "7", Artifact: "prd", Pass: "3", ShardDir: "d", Rows: []briefMapRow{{F: []string{"1", "1", "9", "One"}}}, K: 1, AllOrd: "1",
		Doc: "doc.md", RoleFile: "r", RoleName: "adversary", Sent: true, StepLabel: "l", Focus: "f", Gated: "LOCKED: x", Prior: []string{"o/a.md", "o/b.md"}, Region: tBriefRegion("adversary-pass")}
	_, texts, no := briefAdvBriefs(in)
	if no != nil {
		t.Fatal(no.Text)
	}
	for i, text := range texts {
		for _, want := range []string{"\n\nReview focus: f\n\nPass 3 reviews the REPAIR, not the document again. Read these prior records first:\no/a.md\no/b.md\n\nLOCKED: x\n\n"} {
			if !strings.Contains(text, want) {
				t.Errorf("brief %d does not hold %q:\n%s", i, want, text)
			}
		}
	}
	in.Round, in.Pass, in.Region, in.Method = "elicitation", "elicitation", tBriefRegion("elicitation"), briefMethod("m", false)
	_, texts, no = briefAdvBriefs(in)
	if no != nil {
		t.Fatal(no.Text)
	}
	for i, text := range texts {
		if strings.Contains(text, "reviews the REPAIR") || !strings.Contains(text, "\n\nReview focus: f\n\nRead these prior records first:\no/a.md\no/b.md\n\nLOCKED: x\n\n") {
			t.Errorf("elicitation brief %d:\n%s", i, text)
		}
	}
	in.Gated, in.Prior = "", nil
	_, texts, _ = briefAdvBriefs(in)
	if len(texts) != 2 || strings.Contains(texts[0], "LOCKED") || strings.Contains(texts[0], "prior records") {
		t.Errorf("a round with neither carries one:\n%v", texts)
	}
}

// A files-axis brief over the limit is written, and the line printed in its prompt's place says its size.
func TestBriefAdversaryOverTheLimitOnTheFilesAxisPrintsNoPrompt(t *testing.T) {
	w, c := basetest.World(t)
	tBriefCurrent(t, false)
	sdir, out := tBriefFiles(t, w)
	tWaitPut(t, w, "in/focus.txt", strings.Repeat("x", record.BriefLimit)+"\n")
	if r := BriefAdversary(w, tBriefReviewArgs(sdir, out)); r.Exit != 0 || r.Values[BriefValueBriefs] != "3" {
		t.Fatalf("exit %d values %v: %s", r.Exit, r.Values, c.Stderr())
	}
	size := len(tWaitRead(t, filepath.Join(w.Root, out, "1.brief")))
	if size <= record.BriefLimit {
		t.Fatalf("the brief is %d bytes", size)
	}
	if want := "no prompt for " + out + "/1.brief: it is " + strconv.Itoa(size) + " bytes, over the "; !strings.Contains(c.Stdout(), want) {
		t.Errorf("printed no %q:\n%s", want, c.Stdout()[:min(len(c.Stdout()), 600)])
	}
	if strings.Contains(c.Stdout(), "\nBrief: ") {
		t.Errorf("a prompt was printed for a brief over the limit")
	}
}

// A single repair of the requirements document alone hands a CAP change to the spec's owner, and carries
// no render rule.
func TestBriefSingleOfTheRequirementsAloneHandsACapChangeOff(t *testing.T) {
	w, c := basetest.World(t)
	tBriefCurrent(t, false)
	_, out := tBriefFiles(t, w)
	tWaitPut(t, w, "in/single.txt", "x/1.md#F-1\n")
	tWaitPut(t, w, "spec/prd.md", "# P\n")
	args := []string{"--sprint", tBriefSprint, "--artifact", "prd", "--pass", "2", "--deliverable", "spec/prd-repair-p2.md", "--findings", "in/single.txt", "--subject", "spec/prd.md", "--out-dir", out}
	if r := BriefSingle(w, args); r.Exit != 0 {
		t.Fatalf("exit %d: %s", r.Exit, c.Stderr())
	}
	text, ok, _ := record.BriefExpand(w, c.Stdout())
	brief := string(text)
	if !ok || !strings.Contains(brief, "is owed to the SPEC too: you do not edit `SPEC.md` or its `"+record.JoinMemlogName+"`; the hand-off to the SPEC owner") || strings.Contains(brief, "\nrender: ") || strings.Contains(brief, "is a subject of this repair") {
		t.Errorf("read %v:\n%s", ok, brief)
	}
}

// A subject-axis repair brief carries the locked text between its findings and its close; a part of the
// requirements document that is not the spec's hands a CAP change off.
func TestBriefRepairOfTheSubjectCarriesTheLockedText(t *testing.T) {
	in := briefRepIn{Axis: briefAxisSubject, Sprint: "7", Artifact: "requirements", Pass: "1", ShardDir: "d", Step: "s", K: 2, RoleFile: "r", RoleName: "remediator", Sent: true,
		Gated: "LOCKED: x", Parts: []briefRepPart{{Ordinal: "2", Find: "x/2.md#F-1\n", Stem: "prd", File: "specs/prd.md", First: "6", Last: "9", Copy: "d/sections/prd-2.md", Heading: "Two"}}}
	_, texts, no := briefRepBriefs(in)
	if no != nil || len(texts) != 1 {
		t.Fatalf("%v %v", texts, no)
	}
	for _, want := range []string{"\nshard: 2/2 prd Two\n", "Your part: lines 6-9 of specs/prd.md, split into your section file d/sections/prd-2.md.", "you do not edit `SPEC.md`", "\nx/2.md#F-1\n\nLOCKED: x\n\nEdit with Write or Edit, never Bash."} {
		if !strings.Contains(texts[0], want) {
			t.Errorf("the brief does not hold %q:\n%s", want, texts[0])
		}
	}
	in.Gated = ""
	if _, texts, _ = briefRepBriefs(in); len(texts) != 1 || strings.Contains(texts[0], "LOCKED") || !strings.Contains(texts[0], "\nx/2.md#F-1\n\nEdit with Write or Edit, never Bash.") {
		t.Errorf("a round with no locked text:\n%v", texts)
	}
}
