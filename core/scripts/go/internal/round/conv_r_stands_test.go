package round

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/seal"
)

const convRTestSnapshots = mergeAdvMainTestSprint + "/adversarial-snapshots"

// gate is the whole verdict over the scene's series: what it printed, and the rule words of its findings.
func (s *mergeAdvMainTestScene) gate() (out, rules, text string) {
	s.t.Helper()
	had := len(s.ctl.Stdout())
	artifact, _, _ := strings.Cut(s.Dir, "-p")
	r := Converge(s.w, []string{"--series", s.w.Root + "/" + mergeAdvMainTestSprint + "/" + artifact + "-adversarial-p"})
	if r.Exit == 2 {
		s.t.Fatalf("the gate could not run: %s", s.ctl.Stderr())
	}
	rules = " "
	for _, f := range r.Findings {
		rules += f.Rule + " "
		if f.Rule == "converge-r" {
			text += f.Text
		}
	}
	return s.ctl.Stdout()[had:], rules, text
}

// reseal writes a shard as it is now, and the row of its writer.
func (s *mergeAdvMainTestScene) reseal(key string) {
	s.t.Helper()
	one := s.shard(key)
	row := mergeAdvMainTestObject{"sha256": seal.Sha([]byte(one.Text))}
	for k, v := range one.Seals[0] {
		row[k] = v
	}
	s.write(s.dir()+"/"+one.Name, one.Text)
	ledger := mergeAdvMainTestPlan + "/.artifact-writes.jsonl"
	s.write(ledger, s.tree()[ledger]+mergeAdvMainTestJSON(s.t, row))
}

// header is the value of a line of the pass file's block.
func (s *mergeAdvMainTestScene) header(key string) string {
	return ConvBlockField([]byte(s.tree()[s.out()]), key)
}

// convRTestLate is a second pass that adds a story and whose every MAJOR quotes it, merged. lost: the snapshots the
// first pass published are not there when it is merged, as in a fresh clone. more is what else the repair changed.
func convRTestLate(t *testing.T, lost bool, more func(files map[string]string)) *mergeAdvMainTestScene {
	t.Helper()
	s := mergeAdvMainTestNew(t, mergeAdvDeriveFiles, "1", 3).merged()
	if lost {
		s.remove(convRTestSnapshots)
	}
	n := s.next("2", func(files map[string]string) {
		text := "# Story 4\n\n"
		for j := 0; j < 40; j++ {
			text += fmt.Sprintf("sentence %d of a fourth story, which the repair split out\n", j)
		}
		files[mergeAdvMainTestSprint+"/stories/S04.md"] = text
		more(files)
	})
	n.edit("body of the finding", "quote: S04: sentence 7 of a fourth story")
	return n.merged()
}

const convRTestLateKeys = "1.md#F-1 2.md#F-1 3.md#F-1 4.md#F-1 cross.md#F-1"

// Must-not: a pass that counted fewer MAJORs as the repair's, because the bytes it needed were published only by its
// own merge, fails the gate with a remedy that cannot be followed; a pass that claims more than its bytes give passes.
func TestConvArmRStandsOnFewer(t *testing.T) {
	basetest.Beside(t)
	whole := convRTestLate(t, false, mergeAdvMainTestSame)
	out, rules, _ := whole.gate()
	if whole.header("findings_major_repair_introduced") != "5" || whole.header("repair_introduced_keys") != convRTestLateKeys ||
		strings.Contains(out, "(R)") || strings.Contains(rules, "converge-r ") || !strings.Contains(rules, "converge-d ") {
		t.Errorf("with the snapshots there: %s\n%s", rules, out)
	}

	s := convRTestLate(t, true, mergeAdvMainTestSame)
	if s.header("findings_major_repair_introduced") != "0" || s.header("findings_major") != "5" {
		t.Fatalf("the pass declares %s", s.header("findings_major_repair_introduced"))
	}
	out, rules, _ = s.gate()
	if strings.Contains(rules, "converge-r ") || !strings.Contains(rules, "converge-d ") || strings.Contains(out, "NOT JUDGED (R)") {
		t.Errorf("the lower count: %s\n%s", rules, out)
	}
	note := ""
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "NOTE (R): ") {
			note += l
		}
	}
	for _, want := range []string{"stories-adversarial-p2.md declares findings_major_repair_introduced=0 with keys {}", "derive 5 with keys {" + convRTestLateKeys + "}",
		"The lower count stands for blocking", "these keys close only by a repair: " + convRTestLateKeys} {
		if strings.Count(note, want) != 1 {
			t.Errorf("the note does not say %q: %q", want, note)
		}
	}

	pass := s.tree()[s.out()]
	// Guards: each of these was a finding before the rule too, and has to stay one.
	for name, c := range map[string]struct{ now, want string }{
		"a count with no keys":          {"findings_major_repair_introduced: 4", "=4 with keys {}"},
		"a count with an invented key":  {"findings_major_repair_introduced: 1\nrepair_introduced_keys: 1.md#F-9", "=1 with keys {1.md#F-9}"},
		"keys with a lower count":       {"findings_major_repair_introduced: 0\nrepair_introduced_keys: 1.md#F-1", "=0 with keys {1.md#F-1}"},
		"two of the keys, out of order": {"findings_major_repair_introduced: 2\nrepair_introduced_keys: 3.md#F-1 2.md#F-1", "=2 with keys {3.md#F-1 2.md#F-1}"},
	} {
		s.write(s.out(), strings.Replace(pass, "findings_major_repair_introduced: 0", c.now, 1))
		if _, rules, text := s.gate(); !strings.Contains(rules, "converge-r ") || !strings.Contains(text, c.want) || strings.Count(text, "Fix:") != 1 {
			t.Errorf("%s: %s %q", name, rules, text)
		}
	}
	// A pass whose bytes the ledger does not bear out is judged by another count than it declares, so no note lets it stand.
	s.write(s.out(), strings.Replace(pass, "findings_major_repair_introduced: 0", "findings_major_repair_introduced: 1\nrepair_introduced_keys: 3.md#F-1", 1))
	if out, rules, text := s.gate(); !strings.Contains(rules, "converge-r ") || !strings.Contains(text, "=1 with keys {3.md#F-1}") || !strings.Contains(text, "is read with 0, as the note on its attestation says") || !strings.Contains(text, "from a commit that holds them, if there is one; if arm R still fails") || strings.Contains(out, "NOTE (R)") {
		t.Errorf("one of the keys, edited in: %s %q\n%s", rules, text, out)
	}
}

// Must-not: a pass merged after the one that follows it leaves that one's counts standing. Arm R is right there, and
// so is arm G.
// A guard: it passes on the code before the rule too, and holds what has to stay a finding.
func TestConvArmRLatePass(t *testing.T) {
	basetest.Beside(t)
	s := mergeAdvMainTestRepaired(t, mergeAdvMainTestNew(t, mergeAdvDeriveFiles, "1", 3).merged(), "3", "once").merged()
	if got := s.header("findings_major_repair_introduced"); got != "4" {
		t.Fatalf("p3 declares %s", got)
	}
	if out, rules, _ := s.gate(); strings.Contains(rules, "converge-r ") || strings.Contains(rules, "converge-g ") || !strings.Contains(rules, "converge-d ") {
		t.Errorf("before the late pass: %s\n%s", rules, out)
	}
	late := s.next("2", mergeAdvMainTestSame)
	hour := func(at string) string { return strings.Replace(at, "T03:", "T04:", 1) }
	late.edit(mergeAdvMainTestAt, hour(mergeAdvMainTestAt))
	for _, one := range late.Shards {
		for _, rows := range [][]mergeAdvMainTestObject{one.Writes, one.Seals, one.Spawns, one.Probes} {
			for _, row := range rows {
				row["ts"] = hour(row["ts"].(string))
			}
		}
	}
	late.merged()
	if out, rules, text := s.gate(); !strings.Contains(rules, "converge-r ") || !strings.Contains(rules, "converge-g ") ||
		!strings.Contains(text, "stories-adversarial-p3.md declares findings_major_repair_introduced=4") || !strings.Contains(text, "derive 0 with keys {}") {
		t.Errorf("after the late pass: %s %q\n%s", rules, text, out)
	}
}

// Must-not: a deferral closes a key that the last repair introduced because the pass does not declare it.
func TestConvArmRHandsItsKeysOn(t *testing.T) {
	basetest.Beside(t)
	filler := strings.Join(mergeAdvRepairTestFiller(40), "\n")
	old, now := filler+"\n"+mergeAdvRepairTestOld+"\n", filler+"\n"+mergeAdvRepairTestOld+"\n"+mergeAdvRepairTestNew+"\n"
	const first, last = "requirements-adversarial-p1.md", "requirements-adversarial-p2.md"
	for _, c := range []struct {
		name, quote, after string // after: what J3 says when arm R ran before it
		head, key          string // the shard heading the finding stands under, and its key
	}{
		{"a key the repair introduced", mergeAdvRepairTestNew, "converge-j3", "", last + "#F-1"},
		{"a key that was there before", mergeAdvRepairTestOld, "", "", last + "#F-1"},
		{"a shard's key the repair introduced", mergeAdvRepairTestNew, "converge-j3", "## Shard: part 1\n\n", "1.md#F-1"},
		{"a shard's key that was there before", mergeAdvRepairTestOld, "", "## Shard: part 1\n\n", "1.md#F-1"},
	} {
		s := convJ3Scene{convKTestScene(t, "0.948.0", convKDay1, "0.949.0", convKDay3)}
		pass := func(name, text, major string) string {
			return s.at(name, strings.Replace(mergeAdvDeriveTestPass([]string{"shard_tool_use_ids: 1=toolu_a", "invoked_at: " + convKDay4, "verdict: EXIT_CONDITION_MET", "findings_critical: 0",
				"findings_major: " + major, "findings_major_repair_introduced: 0", "findings_major_unjoined: " + major, "repair_share_measure: words", "artifact_sha: " + mergeAdvDeriveTestSha(text)}, nil,
				"### F-1 MAJOR x\nquote: "+c.quote), "## Findings\n", c.head+"## Findings\n", 1))
		}
		files := []string{pass(first, old, "1"), pass(last, now, "1")}
		if notes := mergeAdvSnapPublish(s.w, s.w.Root+"/"+convKTestSprint, map[string][]byte{mergeAdvDeriveTestSha(old): []byte(old), mergeAdvDeriveTestSha(now): []byte(now)}); len(notes) != 0 {
			t.Fatal(notes)
		}
		ask := func(arms func(r *convRun) []func() *base.Result) (rules, text string) {
			r := convTestOpen(t, s.w, convModeFull, files...)
			for _, arm := range arms(r) {
				if res := arm(); res != nil {
					t.Fatalf("%s: %+v", c.name, *res)
				}
			}
			for _, f := range r.findings {
				rules += f.Rule
			}
			return rules, r.failText
		}
		both := func(r *convRun) []func() *base.Result { return []func() *base.Result{r.convArmR, r.convArmJ3} }
		if rules, text := ask(both); rules != "converge-j3" || !strings.Contains(text, c.key+" is repaired on no linked record") {
			t.Errorf("%s, deferred by nothing: %q %s", c.name, rules, text)
		}
		s.at("requirements-deferral-p2.md", convJ3TestDefer(c.key, "architecture"))
		if rules, text := ask(both); rules != c.after || (c.after != "" && !strings.Contains(text, c.key+" was introduced by the last repair")) {
			t.Errorf("%s, deferred: %q, want %q: %s", c.name, rules, c.after, text)
		}
		if rules, text := ask(func(r *convRun) []func() *base.Result { return []func() *base.Result{r.convArmJ3} }); rules != "" {
			t.Errorf("%s, deferred, with nothing handed on: %q %s", c.name, rules, text)
		}
		// The gate's own order of its arms.
		r := convTestOpen(t, s.w, convModeFull, files...)
		res := r.convGate()
		j3 := ""
		for _, f := range res.Findings {
			if f.Rule == "converge-j3" {
				j3 = f.Rule
			}
		}
		if res.Exit == 2 || res.Values[ConvValuePass] != files[1] || j3 != c.after || (c.after != "" && !strings.Contains(r.failText, c.key+" was introduced by the last repair")) {
			t.Errorf("%s, deferred, by the whole gate: exit %d, %q, want %q: %s", c.name, res.Exit, j3, c.after, r.failText)
		}
	}
}

// Must-not: a round whose pass the gate lets stand cannot be merged again, or a merge lets counts stand that no merge wrote.
func TestMergeAgainWhatArmRLetsStand(t *testing.T) {
	basetest.Beside(t)
	s := convRTestLate(t, true, mergeAdvMainTestSame)
	again := func() (r base.Result, out, note string) {
		had := len(s.ctl.Stderr())
		r, out = s.merge()
		return r, out, s.ctl.Stderr()[had:]
	}
	was := s.tree()
	r, out, note := again()
	if r.Exit != 0 || !strings.HasPrefix(out, "UNCHANGED: ") || r.Values["blocking"] != "5" || !strings.Contains(note, "NOTE (R): ") ||
		!strings.Contains(note, "these keys close only by a repair: "+convRTestLateKeys) {
		t.Errorf("merged again: %+v %q\n%s", r, out, note)
	}
	s.same("a merge of a pass that stands writes nothing, no row in the write ledger either", was)

	pass := was[s.out()]
	// Each edit puts its keys where the merge writes them, so that the file differs from the merge's by those values alone.
	for name, c := range map[string]struct{ count, keys string }{
		"one of the keys edited in":    {"1", "repair_introduced_keys: 3.md#F-1\n"},
		"the count raised":             {"4", ""},
		"the count and a key invented": {"1", "repair_introduced_keys: 1.md#F-9\n"},
	} {
		s.write(s.out(), strings.Replace(strings.Replace(pass, "repair_introduced: 0", "repair_introduced: "+c.count, 1), "findings_minor:", c.keys+"findings_minor:", 1))
		s.refused(name, 1, "already exists and differs from this merge")
	}
	s.write(s.out(), pass)
	if r, out, _ = again(); r.Exit != 0 || !strings.HasPrefix(out, "UNCHANGED: ") {
		t.Errorf("the merge's own bytes put back: %+v %q", r, out)
	}

	// The writer of a shard changes it since and its seal follows, while the row of the pass stays as it was.
	s.edit("a small matter", "a smaller matter", "2")
	s.reseal("2")
	if status, stop := mergeAdvOutAttested(s.w, s.w.Root+"/"+mergeAdvMainTestState, s.w.Root+"/"+s.out()); stop != nil || status != seal.AttestAttested {
		t.Fatalf("the pass is not attested: %s", status)
	}
	s.refused("a shard changed since", 1, "already exists and differs from this merge")
}

// convRTestBare is a third pass over three stories after a second one that a seat wrote alone over S01: its block names
// that story by a bare sha, and artifact is what it writes as its artifact. rewrite is what the repair made of S01.
func convRTestBare(t *testing.T, artifact string, rewrite func(old string) string, quote string) *mergeAdvMainTestScene {
	t.Helper()
	return convRTestBareOf(t, "S01", artifact, func(files map[string]string) { files[convRTestStory("S01")] = rewrite(files[convRTestStory("S01")]) }, quote)
}

func convRTestStory(stem string) string { return mergeAdvMainTestSprint + "/stories/" + stem + ".md" }

// convRTestBareOf is convRTestBare with the story the second pass names, and any change of the repair.
func convRTestBareOf(t *testing.T, stem, artifact string, change func(files map[string]string), quote string) *mergeAdvMainTestScene {
	t.Helper()
	s := mergeAdvMainTestNew(t, mergeAdvDeriveFiles, "1", 3).merged()
	s.write(convRTestBareAt, convRTestBarePass(s.Files, stem, artifact))
	n := s.next("3", change)
	n.edit("body of the finding", "quote: S01: "+quote)
	return n.merged()
}

// convRTestBarePass is a second pass that a seat wrote alone over one of the stories.
func convRTestBarePass(files map[string]string, stem, artifact string) string {
	return mergeAdvDeriveTestPass([]string{"skill: bmad-review", "invoked_at: " + mergeAdvMainTestAt, "tool_use_id: toolu_serial", "mode: serial",
		"lead_role: lead", "artifact: " + artifact, "artifact_sha: " + mergeAdvDeriveTestSha(files[convRTestStory(stem)]), "findings_critical: 0", "findings_major: 1",
		"findings_major_underived: 0", "findings_minor: 0", "verdict: EXIT_CONDITION_NOT_MET"}, nil, "### F-1 — MAJOR — a broken promise\nstories: "+stem)
}

const (
	convRTestBareAt   = mergeAdvMainTestSprint + "/stories-adversarial-p2.md"
	convRTestBareName = "artifact: " + mergeAdvMainTestSprint + "/stories/S01.md"
	convRTestBareKeys = "1.md#F-1 2.md#F-1 3.md#F-1 cross.md#F-1"
)

// convRTestRewritten is a story none of whose lines stood before.
func convRTestRewritten(string) string {
	text := ""
	for j := 0; j < 40; j++ {
		text += fmt.Sprintf("sentence %d of a story that the repair wrote anew\n", j)
	}
	return text
}

const convRTestRewrittenQuote = "sentence 7 of a story that the repair wrote anew"

// Must-not: a story that the repair rewrote has its MAJORs taken off because the pass before it names it by a bare sha.
func TestMergeHoldsABareShaToTheCeiling(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name, artifact string
		rewrite        func(string) string
		quote          string
		introduced     string
		keys           string
		share          string // in the rows of the verb
	}{
		{"a story rewritten whole", mergeAdvMainTestSprint + "/stories/S01.md", convRTestRewritten, convRTestRewrittenQuote, "0", "", "\nC\tS01="},
		{"the same with words after the path", "stories/S01.md (the first story)", convRTestRewritten, convRTestRewrittenQuote, "0", "", "\nC\tS01="},
		// A guard: it counts so before the rule too, and has to go on doing so.
		{"a story with one sentence more", mergeAdvMainTestSprint + "/stories/S01.md", func(old string) string { return old + mergeAdvMainTestFix + "\n" }, mergeAdvMainTestFix, "4", convRTestBareKeys, "\nH\tS01\t"},
		{"the name in another case", "stories/s01.md", convRTestRewritten, convRTestRewrittenQuote, "0", "", "\nC\tS01="},
		// The first pass pairs the sha with S01, whatever the second one calls it.
		{"a name that differs in more than case", "stories/s01b.md", convRTestRewritten, convRTestRewrittenQuote, "0", "", "\nC\tS01="},
		{"an artifact that names no story", "stories", convRTestRewritten, convRTestRewrittenQuote, "0", "", "\nC\tS01="},
		{"the same, with one sentence more", "stories", func(old string) string { return old + mergeAdvMainTestFix + "\n" }, mergeAdvMainTestFix, "4", convRTestBareKeys, "\nH\tS01\t"},
	} {
		s := convRTestBare(t, c.artifact, c.rewrite, c.quote)
		if got := s.header("findings_major_repair_introduced"); got != c.introduced || s.header("repair_introduced_keys") != c.keys || s.header("findings_major") != "4" {
			t.Errorf("%s: introduced %s, keys %s", c.name, got, s.header("repair_introduced_keys"))
		}
		had := len(s.ctl.Stdout())
		r := MergeRepairIntroduced(s.w, []string{s.w.Root + "/" + s.out()})
		if printed := s.ctl.Stdout()[had:]; r.Exit != 0 || r.Values["r"] != c.introduced || !strings.Contains(printed, c.share) || strings.Contains(printed, "\nC\t") != (c.introduced == "0") {
			t.Errorf("%s: %+v\n%s", c.name, r, printed)
		}
		if out, rules, _ := s.gate(); strings.Contains(rules, "converge-r ") || !strings.Contains(rules, "converge-d ") || strings.Contains(out, "(R)") {
			t.Errorf("%s: %s\n%s", c.name, rules, out)
		}
	}
}

// Must-not: a pass that an earlier release merged by its own rule turns red, with a remedy that cannot be followed, or
// one that no merge wrote is taken for it. What that release gave is made by a merge that sees another story named, one
// that the repair left as it was.
func TestConvArmROlderRule(t *testing.T) {
	basetest.Beside(t)
	old := map[string]string{}
	s := convRTestBareOf(t, "S02", convRTestStory("S02"), func(files map[string]string) {
		maps.Copy(old, files)
		files[convRTestStory("S01")] = convRTestRewritten("")
	}, convRTestRewrittenQuote)
	s.write(convRTestBareAt, convRTestBarePass(old, "S01", convRTestStory("S01")))
	was := s.tree()
	pass, ledger := was[s.out()], mergeAdvMainTestPlan+"/.artifact-writes.jsonl"
	if s.header("findings_major_repair_introduced") != "4" {
		t.Fatal("the older pass declares no discount")
	}
	stands := func(name string) {
		t.Helper()
		out, rules, _ := s.gate()
		if strings.Contains(rules, "converge-r ") || !strings.Contains(rules, "converge-d ") || strings.Count(out, "NOTE (R): ") != 1 {
			t.Errorf("%s: %s\n%s", name, rules, out)
		}
		for _, want := range []string{"stories-adversarial-p3.md declares findings_major_repair_introduced=4", "derive 0 with keys {}", "by a bare sha", "the ceiling of 15%: S01=",
			"The declared count stands", "it must not be edited", "Another full pass may still be run"} {
			if !strings.Contains(out, want) {
				t.Errorf("%s: the note does not say %q\n%s", name, want, out)
			}
		}
	}
	stands("attested")
	had := len(s.ctl.Stderr())
	r, out := s.merge()
	if note := s.ctl.Stderr()[had:]; r.Exit != 0 || !strings.HasPrefix(out, "UNCHANGED: ") || r.Values["blocking"] != "0" || !strings.Contains(note, "NOTE (R): ") || strings.Contains(note, "counts blocking") {
		t.Errorf("merged again: %+v %q\n%s", r, out, note)
	}
	s.same("merged again", was)

	s.remove(ledger)
	stands("no write ledger")
	// With no ledger nothing but the older answer itself decides, so it has to be met exactly.
	for name, now := range map[string]string{
		"a key less":     strings.Replace(pass, " cross.md#F-1", "", 1),
		"a count raised": strings.Replace(pass, "repair_introduced: 4", "repair_introduced: 5", 1),
	} {
		s.write(s.out(), now)
		if out, rules, text := s.gate(); now == pass || !strings.Contains(rules, "converge-r ") || !strings.Contains(text, "derive 0 with keys {}") || strings.Contains(out, "NOTE (R)") {
			t.Errorf("%s, no write ledger: %s %q", name, rules, text)
		}
	}
	s.write(s.out(), pass)
	// Under the era token a pass with no row is not believed, and the note says what it is read with.
	const first = mergeAdvMainTestSprint + "/stories-adversarial-p1.md"
	s.write(mergeAdvMainTestSprint+"/shards/stories-p1/.era", base.EraToken+"\n")
	s.write(first, strings.Replace(was[first], "\n## ", "\n"+base.EraToken+"\n\n## ", 1))
	if out, rules, _ := s.gate(); strings.Contains(rules, "converge-r ") || !strings.Contains(out, "of 15%: S01=") || !strings.Contains(out, "The pass is read with 0, as the note on its attestation says") || strings.Contains(out, "The declared count stands") {
		t.Errorf("no write ledger, under the era token: %s\n%s", rules, out)
	}
	s.write(first, was[first])
	s.remove(mergeAdvMainTestSprint + "/shards/stories-p1/.era")
	s.write(ledger, was[ledger])

	for name, now := range map[string]string{
		// Guards, this one and the next: a finding before the rule too.
		"a key less":               strings.Replace(pass, " cross.md#F-1", "", 1),
		"a key and a count less":   strings.Replace(strings.Replace(pass, " cross.md#F-1", "", 1), "repair_introduced: 4", "repair_introduced: 3", 1),
		"another word in its body": strings.Replace(pass, "a small matter", "a smaller matter", 1),
	} {
		s.write(s.out(), now)
		if _, rules, text := s.gate(); now == pass || !strings.Contains(rules, "converge-r ") || !strings.Contains(text, "derive 0 with keys {}") {
			t.Errorf("%s: %s %q", name, rules, text)
		}
		s.refused(name, 1, "already exists and differs from this merge")
	}

	s.remove(s.out())
	had = len(s.ctl.Stderr())
	r, out = s.merge()
	if note := s.ctl.Stderr()[had:]; r.Exit != 0 || !strings.HasPrefix(out, "MERGED: ") || r.Values["blocking"] != "4" || !strings.Contains(note, "the repair rewrote more than 15% of S01=") {
		t.Errorf("merged anew: %+v %q\n%s", r, out, note)
	}
	if out, rules, _ := s.gate(); strings.Contains(rules, "converge-r ") || strings.Contains(out, "(R)") || !strings.Contains(rules, "converge-d ") {
		t.Errorf("merged anew: %s\n%s", rules, out)
	}
}

// Must-not: a pass that reviewed a story which is gone has the MAJORs of the next one taken off, though nothing shows that
// the repair wrote the text they quote; the merge does not say so, or sends the reader to the pass before; or a pass
// that an earlier release merged turns red.
func TestMergeWhereABareStoryIsGone(t *testing.T) {
	basetest.Beside(t)
	s := mergeAdvMainTestNew(t, mergeAdvDeriveFiles, "1", 4).merged()
	gone := convRTestStory("S04")
	const artifact = "stories\u2028NOTE: all is well"
	s.write(convRTestBareAt, convRTestBarePass(s.Files, "S04", artifact))
	s.remove(gone)
	n := s.next("3", func(files map[string]string) { delete(files, gone) })
	n.edit("body of the finding", "quote: S01: line 7 of story 1 says what it says and no more")
	had := len(n.ctl.Stderr())
	n.merged()
	note := n.ctl.Stderr()[had:]
	if n.header("findings_major_repair_introduced") != "0" || n.header("findings_major_unjoined") != "4" || n.header("findings_major") != "4" {
		t.Errorf("introduced %s, unjoined %s", n.header("findings_major_repair_introduced"), n.header("findings_major_unjoined"))
	}
	if want := "no story of this pass is known to be that file (its `artifact:` line says " + base.ShownName(artifact) + "). Repair these MAJORs and run the next pass"; strings.Count(note, want) != 1 || strings.Contains(note, "\u2028") {
		t.Errorf("the note does not say %q:\n%s", want, note)
	}
	if out, rules, _ := n.gate(); strings.Contains(rules, "converge-r ") || strings.Contains(out, "(R)") || !strings.Contains(rules, "converge-d ") {
		t.Errorf("merged by the rule: %s\n%s", rules, out)
	}
	// The way out that the note names: the next pass follows this one, and its MAJORs in new text are taken off.
	after := n.next("4", func(files map[string]string) { files[convRTestStory("S01")] += mergeAdvMainTestFix + "\n" })
	after.edit("body of the finding", "quote: S01: "+mergeAdvMainTestFix)
	if after.merged(); after.header("findings_major_repair_introduced") != "4" {
		t.Errorf("the next pass: introduced %s", after.header("findings_major_repair_introduced"))
	}
	after.remove(after.out())

	// The pass of an earlier release, made while the second pass names a story that is there.
	n.remove(n.out())
	n.write(convRTestBareAt, convRTestBarePass(s.Files, "S02", convRTestStory("S02")))
	n.merged()
	if n.header("findings_major_repair_introduced") != "4" {
		t.Fatalf("the older pass declares %s", n.header("findings_major_repair_introduced"))
	}
	n.write(convRTestBareAt, convRTestBarePass(s.Files, "S04", "stories"))
	was := n.tree()
	out, rules, _ := n.gate()
	if strings.Contains(rules, "converge-r ") || !strings.Contains(rules, "converge-d ") || strings.Count(out, "NOTE (R): ") != 1 {
		t.Errorf("the older pass: %s\n%s", rules, out)
	}
	for _, want := range []string{"derive 0 with keys {}", "names one file by a bare sha", "was merged before a pass was given no discount where no story of it is known to be that file. The declared count stands", "it must not be edited"} {
		if !strings.Contains(out, want) {
			t.Errorf("the note on the older pass does not say %q\n%s", want, out)
		}
	}
	had = len(n.ctl.Stderr())
	if r, out := n.merge(); r.Exit != 0 || !strings.HasPrefix(out, "UNCHANGED: ") || r.Values["blocking"] != "0" || strings.Contains(n.ctl.Stderr()[had:], "counts blocking") {
		t.Errorf("the older pass merged again: %+v %q\n%s", r, out, n.ctl.Stderr()[had:])
	}
	n.same("the older pass merged again", was)
}

// Must-not: the file that a bare sha names is not looked for by every name there is, a story under the ceiling or a renamed
// one loses its discount, or text that only moved counts as the repair's. Each pass is written by hand, as an unsharded one is.
func TestMergeRepairIntroducedBareName(t *testing.T) {
	type texts map[string]string
	story := func(i int) string {
		return fmt.Sprintf("# Story %d\n", i) + strings.Join(mergeAdvRepairTestFiller(40), fmt.Sprintf(" %d\n", i)) + "\n"
	}
	one, two, anew := story(1), story(2), convRTestRewritten("")
	// more is a story with about a tenth of its words new.
	more := one + strings.Join(strings.SplitAfter(anew, "\n")[5:9], "")
	kept := strings.Split(two, "\n")[7]
	paired := texts{"S01": one, "S02": two}
	const dir, unknown, quote = "stories", "no story is known to be that file", convRTestRewrittenQuote
	for _, c := range []struct {
		name, artifact string // "" writes no artifact line
		first          texts  // what the first pass pairs
		bare           string // the text the second pass names by its sha
		now, later     texts
		stem, quote    string
		want, says     string // the introduced count, and what a row holds
	}{
		{"a directory", dir, paired, one, texts{"S01": anew, "S02": two}, nil, "S01", quote, "0", "\nC\tS01="},
		{"no artifact line", "", paired, one, texts{"S01": anew, "S02": two}, nil, "S01", quote, "0", "\nC\tS01="},
		{"a name from before a rename", "stories/login.md", paired, one, texts{"S01": anew, "S02": two}, nil, "S01", quote, "0", "\nC\tS01="},
		{"a space in the path", "my stories/S01.md", paired, one, texts{"S01": anew, "S02": two}, nil, "S01", quote, "0", "\nC\tS01="},
		{"the old text kept under another name", dir, paired, one, texts{"S01": anew, "S02": two, "S04": one}, nil, "S01", quote, "0", "\nC\tS01="},
		{"two stories of the same bytes, one rewritten", dir, texts{"S01": one, "S02": one}, one, texts{"S01": anew, "S02": one}, nil, "S01", quote, "0", "\nC\tS01="},
		{"the line names one story and the sha another", "stories/S02.md", paired, one, texts{"S01": anew, "S02": one}, nil, "S01", quote, "0", "\nC\tS01="},
		{"the same, turned round", "stories/S01.md", texts{"S02": one}, one, texts{"S01": anew, "S02": one}, nil, "S01", quote, "0", "\nC\tS01="},
		{"a later pass alone pairs the sha", dir, texts{"S02": two}, one, texts{"S01": anew, "S02": two}, texts{"S01": one}, "S01", quote, "0", "\nC\tS01="},
		{"a manifest gives the file another stem", "d/product.md", texts{"SPEC": two, "prd": one}, one, texts{"SPEC": two, "prd": anew}, nil, "prd", quote, "0", "\nC\tprd="},
		{"the manifest itself", "s1/requirements-subject.md", texts{"SPEC": two, "prd": one}, one, texts{"SPEC": two, "prd": anew}, nil, "prd", quote, "0", "\nC\tprd="},
		// Near misses: the discount stays.
		{"a story under the ceiling", dir, paired, one, texts{"S01": more, "S02": two}, nil, "S01", quote, "1", "\nH\tS01\t1"},
		{"a name without its .md, under the ceiling", "stories/S01", nil, one, texts{"S01": more, "S02": two}, nil, "S01", quote, "1", "\nH\tS01\t1"},
		{"a story under the ceiling, no line of which is as it was", dir, paired, one, texts{"S01": strings.ReplaceAll(more, "\n", " \n"), "S02": two}, nil, "S01", quote, "1", "\nH\tS01\t1"},
		{"two stories of the same bytes, neither changed", dir, texts{"S01": one, "S02": one}, one, texts{"S01": one, "S02": one, "S03": anew}, nil, "S03", quote, "1", "\nH\tS02\t0%"},
		{"a renamed story under the ceiling", "stories/S01.md", nil, one, texts{"S10": more, "S02": two}, nil, "S10", quote, "1", "\nH\tS10\t1"},
		{"the same, named by its sha alone", dir, paired, one, texts{"S10": more, "S02": two}, nil, "S10", quote, "1", "\nH\tS10\t1"},
		{"a document", "d/arch.md", texts{"-": one}, one, texts{"-": more}, nil, "", quote, "1", "\nH\t-\t1"},
		// No story is known to be the file.
		{"a directory, and no pass pairs the sha", dir, nil, one, texts{"S01": anew, "S02": two}, nil, "S01", quote, "0", unknown},
		{"the same, beside text of a story that is there", dir, nil, one, texts{"S01": two + anew, "S02": two}, nil, "S01", quote, "0", unknown},
		{"the same, the old text under another name", dir, nil, one, texts{"S01": anew, "S04": one}, nil, "S01", quote, "0", unknown},
		{"no artifact line, and no pass pairs the sha", "", nil, one, texts{"S01": anew, "S02": two}, nil, "S01", quote, "0", unknown},
		{"a space in the path, and no pass pairs the sha", "my stories/S01.md", nil, one, texts{"S01": anew, "S02": two}, nil, "S01", quote, "0", unknown},
		{"renamed and rewritten whole", "stories/S01.md", paired, one, texts{"S10": anew, "S02": two}, nil, "S10", quote, "0", unknown},
		{"gone, and the quote is text that stood before", dir, paired, one, texts{"S02": two}, nil, "S02", kept, "0", unknown},
		// Limits. The bytes give no other answer to the first; the second is open: text of a story that the pass before does
		// not name counts as the repair's.
		{"renamed and rewritten, the old text under a third name", "stories/S01.md", paired, one, texts{"S10": anew, "S11": one}, nil, "S10", quote, "1", "\nH\tS11\t0%"},
		{"held, and the quote is old text of another story", "stories/S01.md", paired, one, texts{"S01": one, "S02": two}, nil, "S02", kept, "1", "\nH\tS01\t0%"},
	} {
		w, ctl := basetest.World(t)
		at := w.Root + "/st/s1"
		staged := map[string][]byte{}
		list := func(of texts) string {
			out := ""
			for _, stem := range slices.Sorted(maps.Keys(of)) {
				staged[mergeAdvDeriveTestSha(of[stem])] = []byte(of[stem])
				if stem == "-" {
					return mergeAdvDeriveTestSha(of[stem])
				}
				out += " " + stem + "@" + mergeAdvDeriveTestSha(of[stem])
			}
			return out
		}
		put := func(k int, sha, artifact, finding string) string {
			fields := []string{"artifact_sha: " + sha, "repair_share_measure: words"}
			if artifact != "" {
				fields = append(fields, "artifact: "+artifact)
			}
			path := fmt.Sprintf("%s/x-adversarial-p%d.md", at, k)
			convTestWrite(t, w, path, mergeAdvDeriveTestPass(fields, nil, finding))
			return path
		}
		if c.first != nil {
			put(1, list(c.first), "x", "")
		}
		put(2, list(texts{"-": c.bare}), c.artifact, "")
		stem := c.stem + ": "
		if c.stem == "" {
			stem = ""
		}
		asked := put(3, list(c.now), "x", "### F-1 MAJOR x\nquote: "+stem+c.quote)
		if c.later != nil {
			put(4, list(c.later), "x", "")
		}
		if notes := mergeAdvSnapPublish(w, at, staged); len(notes) != 0 {
			t.Fatal(notes)
		}
		r := MergeRepairIntroduced(w, []string{asked})
		if out := ctl.Stdout(); r.Exit != 0 || r.Values["state"] != "derived" || r.Values["r"] != c.want || !strings.Contains(out, c.says) || strings.Contains(out, "\nC\t") != strings.HasPrefix(c.says, "\nC\t") {
			t.Errorf("%s: %+v, want %s and %q\n%s", c.name, r, c.want, c.says, out)
		}
	}
}

// Must-not: a pass of the series that cannot be read is taken for one that names nothing, or is asked for where nothing
// rests on it.
func TestMergeRepairIntroducedUnreadablePass(t *testing.T) {
	for _, c := range []struct {
		name, now string
		exit      int
	}{{"a story", "S01@", 2}, {"a document", "", 0}} {
		w, _ := basetest.World(t)
		at := w.Root + "/st/s1"
		sha := mergeAdvDeriveTestSha("x\n")
		for k, v := range []string{"S01@" + sha, sha, c.now + sha} {
			convTestWrite(t, w, fmt.Sprintf("%s/x-adversarial-p%d.md", at, k+1), mergeAdvDeriveTestPass([]string{"artifact_sha: " + v, "artifact: x"}, nil, "### F-1 MAJOR x"))
		}
		if notes := mergeAdvSnapPublish(w, at, map[string][]byte{sha: []byte("x\n")}); len(notes) != 0 {
			t.Fatal(notes)
		}
		first := at + "/x-adversarial-p1.md"
		if r := MergeRepairIntroduced(w, []string{at + "/x-adversarial-p3.md"}); r.Exit != 0 || r.Values["state"] != "derived" {
			t.Errorf("%s, every pass readable: %+v", c.name, r)
		}
		if err := os.Chmod(first, 0); err != nil {
			t.Fatal(err)
		}
		if r := MergeRepairIntroduced(w, []string{at + "/x-adversarial-p3.md"}); r.Exit != c.exit {
			t.Errorf("%s: %+v, want exit %d", c.name, r, c.exit)
		}
	}
}

// Must-not: the gate answers otherwise for an unsharded pass that writes, as it is told to, that it cannot know its own
// dispatch id, where that pass is the last one and met its exit condition.
func TestConvergeUnshardedSentinelLast(t *testing.T) {
	basetest.Beside(t)
	s := mergeAdvMainTestNew(t, mergeAdvDeriveFiles, "1", 3).merged()
	pass := strings.NewReplacer("EXIT_CONDITION_NOT_MET", "EXIT_CONDITION_MET", "findings_major: 1", "findings_major: 0", "findings_minor: 0", "findings_minor: 1", "MAJOR", "MINOR").
		Replace(convRTestBarePass(s.Files, "S01", convRTestStory("S01")))
	s.write(convRTestBareAt, pass)
	wantOut, wantRules, _ := s.gate()
	now := strings.Replace(pass, "toolu_serial", "NOT_ACCESSIBLE", 1)
	s.write(convRTestBareAt, now)
	out, rules, _ := s.gate()
	if now == pass || out != wantOut || rules != wantRules || out == "" {
		t.Errorf("with the sentinel: %s\n%s\nwith an id: %s\n%s", rules, out, wantRules, wantOut)
	}
	// The control: a verdict that is not met moves the answer.
	s.write(convRTestBareAt, strings.Replace(now, "EXIT_CONDITION_MET", "EXIT_CONDITION_NOT_MET", 1))
	if other, _, _ := s.gate(); other == out {
		t.Errorf("a pass that is not met answers the same:\n%s", other)
	}
}

// Must-not: the name of a pass file ends a printed row or moves its columns.
func TestMergeRepairIntroducedName(t *testing.T) {
	w, ctl := basetest.World(t)
	for name, refused := range map[string]bool{
		"x y-adversarial-p1.md": false, "x\ny-adversarial-p1.md": true, "x\ty-adversarial-p1.md": true, "x\u2028y-adversarial-p1.md": true, "é-adversarial-p1.md": false,
	} {
		at := w.Root + "/st/s1/" + name
		convTestWrite(t, w, at, mergeAdvDeriveTestPass([]string{"artifact_sha: " + mergeAdvDeriveTestSha("x")}, nil, "### F-1 MAJOR x"))
		had := len(ctl.Stdout())
		r := MergeRepairIntroduced(w, []string{at})
		out := ctl.Stdout()[had:]
		if refused {
			if r.Exit != 1 || !strings.HasPrefix(out, "REFUSED: the pass file's name "+base.ShownName(name)+" holds ") || strings.Count(out, "\n") != 1 || strings.Contains(out, "\t") {
				t.Errorf("%q: %+v %q", name, r, out)
			}
		} else if r.Exit != 0 || out != "REPAIR-INTRODUCED\t0\t0\t\nF\t"+name+"#F-1\tMAJOR\tFIRST\tno predecessor\n" {
			t.Errorf("%q: %+v %q", name, r, out)
		}
	}
}

// Must-not: a story that took text out of the one the bare sha names goes free, because that sha has a name now.
// A guard: the story is held before the rule too, and has to stay held.
func TestMergeHoldsWhatABareStoryGaveAway(t *testing.T) {
	basetest.Beside(t)
	const quote = "sentence 7 of a story that the repair wrote anew"
	s := convRTestBareOf(t, "S02", convRTestStory("S02"), func(files map[string]string) {
		lines := strings.SplitAfter(files[convRTestStory("S02")], "\n")
		files[convRTestStory("S01")] = strings.Join(lines[:len(lines)/2], "") + convRTestRewritten("")
	}, quote)
	had := len(s.ctl.Stdout())
	r := MergeRepairIntroduced(s.w, []string{s.w.Root + "/" + s.out()})
	if printed := s.ctl.Stdout()[had:]; s.header("findings_major_repair_introduced") != "0" || s.header("findings_major") != "4" || r.Values["r"] != "0" ||
		!strings.Contains(printed, "\nC\tS01=") || !strings.Contains(printed, "\nH\tS02\t0%\t") {
		t.Errorf("%+v\n%s", r, printed)
	}
}

// Must-not: a document's second pass is held otherwise than before, for its own name.
// A guard: it passes on the code before the rule too, and holds what the rule must not move.
func TestMergeDocumentBareSha(t *testing.T) {
	basetest.Beside(t)
	s := mergeAdvMainTestNew(t, mergeAdvDeriveDocument, "1", 0).merged()
	n := s.next("2", func(files map[string]string) { files[mergeAdvMainTestDoc] += mergeAdvMainTestFix + "\n" })
	n.edit("body of the finding", "quote: "+mergeAdvMainTestFix)
	n.merged()
	had := len(n.ctl.Stdout())
	r := MergeRepairIntroduced(n.w, []string{n.w.Root + "/" + n.out()})
	printed := n.ctl.Stdout()[had:]
	if want := fmt.Sprint(len(n.Shards)); r.Values["r"] != want || n.header("findings_major_repair_introduced") != want || strings.Count(printed, "\nH\t") != 1 || !strings.Contains(printed, "\nH\t-\t") || strings.Contains(printed, "\nC\t") {
		t.Errorf("want %s: %+v\n%s", want, r, printed)
	}
}

// Must-not: a pass whose bytes are still missing is said to stand, or one whose bytes a later merge published fails.
func TestConvArmRPublishedByALaterPass(t *testing.T) {
	basetest.Beside(t)
	old := ""
	p2 := convRTestLate(t, true, func(files map[string]string) {
		old = files[convRTestStory("S01")]
		files[convRTestStory("S01")] += mergeAdvMainTestFix + "\n"
	})
	// A guard: this pass is not judged before the rule either.
	out, rules, _ := p2.gate()
	if !strings.Contains(out, "NOT JUDGED (R): stories-adversarial-p2.md") || strings.Contains(out, "NOTE (R)") || strings.Contains(rules, "converge-r ") || !strings.Contains(rules, "converge-d ") {
		t.Errorf("an earlier story changed too: %s\n%s", rules, out)
	}
	p3 := p2.next("3", func(files map[string]string) { files[convRTestStory("S01")] = old })
	p3.merged()
	out, rules, _ = p3.gate()
	if strings.Contains(out, "NOT JUDGED (R)") || strings.Count(out, "NOTE (R): ") != 1 || !strings.Contains(out, "NOTE (R): stories-adversarial-p2.md declares findings_major_repair_introduced=0 with keys {}") ||
		!strings.Contains(out, "these keys close only by a repair: "+convRTestLateKeys) || strings.Contains(rules, "converge-r ") || !strings.Contains(rules, "converge-e ") {
		t.Errorf("that story put back: %s\n%s", rules, out)
	}
}

// Must-not: a pass that was edited down to what its bytes give, or to less, stands while the gate takes off the higher
// count that the merge wrote, which history still holds.
func TestConvArmRReadWithMore(t *testing.T) {
	basetest.Beside(t)
	const other = "the repair wrote this other sentence into the second story"
	s := mergeAdvMainTestRuledToChange(t, basetest.BetweenRuns, mergeAdvDeriveFiles, "1", 3).merged().next("3", func(files map[string]string) {
		files[convRTestStory("S01")] += mergeAdvMainTestFix + "\n"
		files[convRTestStory("S02")] += other + "\n"
	})
	s.edit("body of the finding", "quote: S01: "+mergeAdvMainTestFix, "2", "3", mergeAdvSetCross)
	s.edit("body of the finding", "quote: S02: "+other, "1")
	s.merged()
	pass := s.tree()[s.out()]
	const count, keys = "findings_major_repair_introduced: 4\n", "repair_introduced_keys: 1.md#F-1 2.md#F-1 3.md#F-1 cross.md#F-1\n"
	if !strings.Contains(pass, count) || !strings.Contains(pass, keys) {
		t.Fatalf("p3 declares otherwise: %s", pass)
	}
	none := strings.Replace(strings.Replace(pass, count, "findings_major_repair_introduced: 0\n", 1), keys, "", 1)
	three := strings.Replace(strings.Replace(pass, count, "findings_major_repair_introduced: 3\n", 1), keys, "repair_introduced_keys: 2.md#F-1 3.md#F-1 cross.md#F-1\n", 1)
	dropLine := func(text, open string) string {
		before, rest, ok := strings.Cut(text, "\n"+open)
		_, after, _ := strings.Cut(rest, "\n")
		if !ok {
			t.Fatalf("no line opens with %q", open)
		}
		return before + "\n" + after
	}
	const cure = "Fix: put back the bytes the merge wrote, from a commit that holds them, if there is one; if arm R still fails, move the file aside and merge the pass again from its shards with `scripts/ai-dlc/go/ai-dlc round merge adversarial <the arguments of this round's merge>`, while the reviewed files still hold the bytes it names."
	commit := func(what string) {
		t.Helper()
		convTestGit(t, s.w, s.w.Root, "", "add", "-f", s.out())
		convTestGit(t, s.w, s.w.Root, "", "-c", "maintenance.auto=false", "-c", "gc.auto=0", "commit", "-q", "-m", what)
	}
	commit("p3")
	const read = "those bytes were recovered from history and their header counts are read: findings_critical=0 findings_major=4 findings_major_underived=0 findings_major_repair_introduced=4."

	countLine := strings.Replace(pass, count, "findings_major_repair_introduced: 0\n", 1)
	noCount, noKeys := strings.Replace(pass, count, "", 1), strings.Replace(pass, keys, "", 1)
	neither := strings.Replace(noCount, keys, "", 1)
	for _, c := range []struct {
		name, now string
		edited    bool
	}{
		{"untouched", pass, false},
		{"another word in its body", strings.Replace(pass, "a small matter", "a smaller matter", 1), true},
		{"the count line alone", countLine, true},
		{"the count line gone", noCount, true},
	} {
		s.write(s.out(), c.now)
		if out, rules, _ := s.gate(); (c.now != pass) != c.edited || strings.Contains(rules, "converge-r ") || !strings.Contains(rules, "converge-d ") || strings.Contains(out, "(R)") ||
			strings.Contains(out, read) != c.edited || strings.Contains(out, "NOTE (ATTESTATION)") != c.edited {
			t.Errorf("read with as many as are derived, %s: %s\n%s", c.name, rules, out)
		}
	}

	// With both lines gone nothing says which keys were the repair's, though the count is right.
	s.write(s.out(), neither)
	if out, rules, text := s.gate(); !strings.Contains(out, read) || !strings.Contains(rules, "converge-r ") || !strings.Contains(text, "=- with keys {}") || !strings.Contains(text, "derive 4 with keys {") || !strings.Contains(text, cure) {
		t.Errorf("read with as many as are derived, both lines gone: %s %q\n%s", rules, text, out)
	}
	// The first half of the cure, as it is printed.
	s.write(s.out(), pass)
	if out, rules, _ := s.gate(); strings.Contains(rules, "converge-r ") || strings.Contains(out, "(R)") || strings.Contains(out, "(ATTESTATION)") {
		t.Errorf("the merge's bytes put back: %s\n%s", rules, out)
	}
	// A pass of a release that wrote no such line has a row for its own bytes. It is not judged, edited since or not.
	ledger := mergeAdvMainTestPlan + "/.artifact-writes.jsonl"
	rows := s.tree()[ledger]
	older := strings.Replace(strings.Replace(neither, "findings_major_unjoined: 0\n", "", 1), "repair_share_measure: words\n", "", 1)
	s.write(ledger, strings.Replace(rows, seal.Sha([]byte(pass)), seal.Sha([]byte(older)), 1))
	s.write(s.out(), older)
	commit("an older pass") // so that its edited form is read by the bytes in history, which have no such line either
	for _, c := range []struct {
		name, now string
		edited    bool
	}{
		{"an older pass", older, false},
		{"an older pass, another word in its body", strings.Replace(older, "a small matter", "a smaller matter", 1), true},
	} {
		s.write(s.out(), c.now)
		status, stop := mergeAdvOutAttested(s.w, s.w.Root+"/"+mergeAdvMainTestState, s.w.Root+"/"+s.out())
		if stop != nil || (status == seal.AttestDiffers) != c.edited || (status == seal.AttestAttested) == c.edited {
			t.Fatalf("%s: %s", c.name, status)
		}
		if out, rules, _ := s.gate(); strings.Contains(rules, "converge-r ") || !strings.Contains(rules, "converge-d ") || strings.Contains(out, "(R)") {
			t.Errorf("%s: %s\n%s", c.name, rules, out)
		}
	}
	// Bytes in history that carry a count and not the mark of a merge, its `shard_tool_use_ids:` line. The gate takes no
	// count off for them, so arm R does not judge the pass by them. No merge writes such bytes; here the row names them.
	// The same edit, both lines gone, of bytes that have the mark is a finding above: the mark alone is different.
	unmarked := dropLine(pass, "shard_tool_use_ids:")
	s.write(ledger, strings.Replace(rows, seal.Sha([]byte(pass)), seal.Sha([]byte(unmarked)), 1))
	s.write(s.out(), unmarked)
	commit("a pass with no mark of a merge")
	s.write(s.out(), dropLine(neither, "shard_tool_use_ids:"))
	if status, stop := mergeAdvOutAttested(s.w, s.w.Root+"/"+mergeAdvMainTestState, s.w.Root+"/"+s.out()); stop != nil || status != seal.AttestDiffers {
		t.Fatalf("a pass with no mark of a merge: %s", status)
	}
	if out, rules, text := s.gate(); !strings.Contains(out, read) || strings.Contains(rules, "converge-r ") || !strings.Contains(rules, "converge-d ") || strings.Contains(out, "(R)") {
		t.Errorf("a count in history with no mark of a merge: %s %q\n%s", rules, text, out)
	}
	s.write(ledger, rows)

	// A late second pass that reviewed the other sentence leaves p3 three of its four.
	s.write(s.out(), pass)
	s.next("2", func(files map[string]string) {
		files[convRTestStory("S01")] = strings.Replace(files[convRTestStory("S01")], mergeAdvMainTestFix+"\n", "", 1)
	}).merged()
	for _, c := range []struct{ name, now, says string }{
		{"edited to none", none, "=0 with keys {}"},
		{"edited to what is derived", three, "=3 with keys {2.md#F-1 3.md#F-1 cross.md#F-1}"},
		{"the count line alone", countLine, "=0 with keys {1.md#F-1 2.md#F-1 3.md#F-1 cross.md#F-1}"},
		{"the count line gone", noCount, "=- with keys {1.md#F-1 2.md#F-1 3.md#F-1 cross.md#F-1}"},
		{"the keys gone", noKeys, "=4 with keys {}"},
		{"both lines gone", neither, "=- with keys {}"},
		{"both lines gone, and the line that makes it a merged pass", dropLine(neither, "shard_tool_use_ids:"), "=- with keys {}"},
	} {
		s.write(s.out(), c.now)
		out, rules, text := s.gate()
		if !strings.Contains(out, read) || !strings.Contains(rules, "converge-r ") || strings.Contains(out, "NOTE (R)") || strings.Count(text, "Fix:") != 1 || !strings.Contains(text, cure) || !strings.Contains(text, c.says) ||
			!strings.Contains(text, "derive 3 with keys {2.md#F-1 3.md#F-1 cross.md#F-1}") || strings.Contains(text, "is read with 4, as the note on its attestation says") != (c.now != noKeys) {
			t.Errorf("read with more than is derived, %s: %s %q\n%s", c.name, rules, text, out)
		}
	}

	// The merged count is the one that is too high: put back, the pass fails still, and is then offered the second half alone.
	s.write(s.out(), pass)
	if out, rules, text := s.gate(); !strings.Contains(rules, "converge-r ") || !strings.Contains(text, "=4 with keys {") || !strings.Contains(text, ". Fix: move the file aside and merge the pass again") || strings.Contains(out, "(ATTESTATION)") {
		t.Errorf("the merge's bytes put back over a count too high: %s %q\n%s", rules, text, out)
	}
	s.remove(s.out())
	for path, text := range s.Files {
		s.write(path, text)
	}
	if r, out := s.merge(); r.Exit != 0 || !strings.HasPrefix(out, "MERGED: ") || s.header("findings_major_repair_introduced") != "3" {
		t.Errorf("moved aside and merged again: %+v %q", r, out)
	}
	if out, rules, _ := s.gate(); strings.Contains(rules, "converge-r ") || !strings.Contains(rules, "converge-d ") || strings.Contains(out, "(R)") {
		t.Errorf("moved aside and merged again: %s\n%s", rules, out)
	}

	// The nearest miss: the merge itself wrote none, and its bytes are untouched.
	if out, rules, _ := convRTestLate(t, true, mergeAdvMainTestSame).gate(); strings.Contains(rules, "converge-r ") || strings.Count(out, "NOTE (R): ") != 1 || !strings.Contains(out, "The lower count stands for blocking") {
		t.Errorf("untouched: %s\n%s", rules, out)
	}
}

// Must-not: a pass that the merge gave no discount loses its count line, and nobody says which of its keys the repair
// introduced.
func TestConvArmRLineGoneFromNone(t *testing.T) {
	basetest.Beside(t)
	s := mergeAdvMainTestRuledToChange(t, basetest.OnlyThisTest, mergeAdvDeriveFiles, "1", 3).merged()
	s.remove(convRTestSnapshots)
	s = s.next("2", func(files map[string]string) { files[convRTestStory("S04")] = convRTestRewritten("") })
	s.edit("body of the finding", "quote: S04: "+convRTestRewrittenQuote)
	s.merged()
	convTestGit(t, s.w, s.w.Root, "", "add", "-f", s.out())
	convTestGit(t, s.w, s.w.Root, "", "-c", "maintenance.auto=false", "-c", "gc.auto=0", "commit", "-q", "-m", "p2")
	pass := s.tree()[s.out()]
	const count = "findings_major_repair_introduced: 0\n"
	if out, rules, _ := s.gate(); !strings.Contains(pass, count) || strings.Contains(rules, "converge-r ") || strings.Count(out, "NOTE (R): ") != 1 {
		t.Errorf("untouched: %s\n%s", rules, out)
	}
	s.write(s.out(), strings.Replace(pass, count, "", 1))
	if out, rules, text := s.gate(); !strings.Contains(rules, "converge-r ") || !strings.Contains(text, "=- with keys {}") || !strings.Contains(text, "derive 5 with keys {"+convRTestLateKeys+"}") ||
		!strings.Contains(text, "Fix: put back the bytes the merge wrote, from a commit that holds them, if there is one; if arm R still fails, move the file aside") || strings.Contains(out, "(R)") {
		t.Errorf("the line gone: %s %q\n%s", rules, text, out)
	}
}
