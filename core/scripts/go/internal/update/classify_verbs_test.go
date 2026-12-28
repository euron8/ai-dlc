package update

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func TestClassifyParse(t *testing.T) {
	const refs = "--base a --theirs b"
	for _, c := range []struct {
		args     string
		operands int
		why      string
	}{
		{refs, 0, ""},
		{"--only x " + refs + " --flag", 0, ""},
		{refs + " word", 1, ""},
		{refs, 1, "0 words"},
		{refs + " word", 0, "1 words"},
		{"--base a", 0, "--theirs"},
		{"--theirs a", 0, "--base"},
		{refs + " --base c", 0, "twice"},
		{refs + " --flag --flag", 0, "twice"},
		{refs + " --only", 0, "needs a value"},
		{refs + " --only=x", 0, "unknown option"},
		{refs + " --post-apply", 0, "unknown option"},
	} {
		set, rest, why := classifyParse(strings.Split(c.args, " "), []string{"--base", "--theirs", "--only"}, []string{"--flag"}, c.operands)
		if (why == "") != (c.why == "") || !strings.Contains(why, c.why) {
			t.Errorf("%s: %q", c.args, why)
		}
		if why == "" && (set["--base"] != "a" || set["--theirs"] != "b" || len(rest) != c.operands) {
			t.Errorf("%s: %v %v", c.args, set, rest)
		}
	}
	if _, _, why := classifyParse([]string{"--base", ""}, []string{"--base"}, nil, 0); !strings.Contains(why, "needs a value") {
		t.Errorf("an empty value: %q", why)
	}
}

func TestClassifyPrinted(t *testing.T) {
	odd := "a\tb\nc"
	shown := base.ShownName(odd)
	for want, got := range map[string]string{
		"M\tcore/x\t.claude/x\tOVERWRITE":                                           ClassifyFile{Git: 'M', Core: "core/x", Project: ".claude/x", Bucket: "OVERWRITE"}.printed(),
		"R\t" + shown + "\to\tn\tB":                                                 ClassifyFile{Git: 'R', Core: odd, Project: "o", Now: "n", Bucket: "B"}.printed(),
		"S\tp:3\tid\tone two":                                                       ClassifySite{Status: "S", Project: "p", Line: 3, Site: "id", Detail: "one\ttwo"}.printed(),
		"ov\tcore\tunkeyable\tv1,v2\tc1,c2":                                         ClassifySubject{Entry: "ov", Target: "core", Verdicts: []string{"v1", "v2"}, Clauses: []string{"c1", "c2"}}.printed(),
		"ov\tcore\td\tv1 (recorded, not clearing: the digest)\tc1":                  ClassifySubject{Entry: "ov", Target: "core", Digest: "d", Verdicts: []string{"v1"}, Clauses: []string{"c1"}, NotClearing: "the digest"}.printed(),
		"NEWLY-FAILING\tf:2\tbase=PASS consumer=STALE  $ c  recorded: 1  actual: 2": ClassifyDerivation{Status: ClassifyDerivedFailing, File: "f", Line: 2, Before: "PASS", After: "STALE", Command: "c", Recorded: "1", Actual: "2"}.printed(),
		"UNASSESSABLE\tf:2\tbase=GRAMMAR consumer=GRAMMAR":                          ClassifyDerivation{Status: ClassifyDerivedUnassessable, File: "f", Line: 2, Before: "GRAMMAR", After: "GRAMMAR"}.printed(),
	} {
		if got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	rep := ClassifyDiffReport{Outcome: ClassifyDiffRefused, Cause: "scope", Text: "why", Notes: []ClassifyDiffNote{{"join", "", "t"}, {"uncommitted", "p", "t"}}}
	if got := strings.Join(rep.printed(), "|"); got != "INFO\tjoin\tt|NOTE\tp\tuncommitted: t|REFUSED\tscope\twhy" {
		t.Errorf("%q", got)
	}
}

func classifyCall(t *testing.T, w base.World, c *basetest.Control, verb string, args ...string) (res base.Result, out, said string) {
	t.Helper()
	o, e := len(c.Stdout()), len(c.Stderr())
	for _, v := range base.Verbs() {
		if v.Name == verb {
			res = v.Run(w, args)
			return res, c.Stdout()[o:], c.Stderr()[e:]
		}
	}
	t.Fatalf("no verb %s", verb)
	return
}

func TestClassifyVerbs(t *testing.T) {
	basetest.Beside(t)
	w, c, r := classifyPair(t, classifyFiles{"core/rules/x.md": "one\n", "core/skills/ai-dlc/steps/s.md": "# S\n## A\none\n## B\ntwo\n"},
		classifyFiles{"core/rules/x.md": "two\n"}, classifyFiles{classifyRulePath: "one\n", ".claude/skills/ai-dlc/steps/s.md": "# S\n## A\nmine\n## B\ntwo\n"})
	refs := []string{"--base", "HEAD~1", "--theirs", "HEAD", "--dist", r.Dist.Dir()}
	with := func(more ...string) []string { return append(slices.Clone(refs), more...) }

	res, out, said := classifyCall(t, w, c, ClassifyVerb, with("--only", "buckets")...)
	if res.Exit != 0 || res.Values["outcome"] != "classified" || !strings.HasPrefix(out, "M\tcore/rules/x.md\t"+classifyRulePath+"\t") || !strings.HasSuffix(out, "\nDETECTOR\tbuckets\tran\t1 rows\n") {
		t.Errorf("one detector: %+v\n%s%s", res, out, said)
	}
	res, out, said = classifyCall(t, w, c, ClassifyVerb, with("--only", "bucket")...)
	if res.Exit != 2 || out != "" || !strings.Contains(said, "retired-passage") {
		t.Errorf("a detector that is none: %+v\n%s%s", res, out, said)
	}
	put(t, w.Root, classifyLayerExtensions+"/nul.md", "\x00")
	res, out, said = classifyCall(t, w, c, ClassifyVerb, with("--only", "layers")...)
	if res.Exit != 2 || res.Values["refused"] != "layers" || !strings.Contains(out, "DETECTOR\tlayers\trefused\t") || !strings.Contains(said, "nul.md") {
		t.Errorf("a detector that refused: %+v\n%s%s", res, out, said)
	}
	must(t, os.Remove(filepath.Join(w.Root, classifyLayerExtensions, "nul.md")))
	for _, verb := range []string{ClassifyVerb, ClassifyBlockersVerb, ClassifyRegisterVerb, ClassifyDiffVerb} {
		operand := []string(nil)
		if verb == ClassifyRegisterVerb {
			operand = []string{"core/rules/x.md"}
		}
		for name, args := range map[string][]string{
			"no arguments": nil, "no such commit": append([]string{"--base", "nope", "--theirs", "HEAD", "--dist", r.Dist.Dir()}, operand...),
			"no such directory": append([]string{"--base", "HEAD", "--theirs", "HEAD", "--dist", w.Root + "/nowhere"}, operand...),
			"an unknown option": with(append([]string{"--force"}, operand...)...),
		} {
			res, out, said = classifyCall(t, w, c, verb, args...)
			if res.Exit != 2 || res.Values["outcome"] != "refused" || out != "" || said == "" {
				t.Errorf("%s, %s: %+v\n%s%s", verb, name, res, out, said)
			}
		}
	}
	// Without --dist the project's own clone is read, and this project has none.
	res, _, said = classifyCall(t, w, c, ClassifyVerb, "--base", "a", "--theirs", "b")
	if res.Exit != 2 || !strings.Contains(said, "`"+NextStep(PullResolveVerb)+"`") {
		t.Errorf("no clone: %+v %s", res, said)
	}
	res, _, said = classifyCall(t, w, c, ClassifyBlockersVerb, with("--check", "no-such-report")...)
	if res.Exit != 2 || !strings.Contains(said, "no-such-report") {
		t.Errorf("no report: %+v %s", res, said)
	}
	res, _, said = classifyCall(t, w, c, ClassifyDiffVerb, with("--log-name", "l")...)
	if res.Exit != 2 || !strings.Contains(said, "--record-owed") {
		t.Errorf("a log's name alone: %+v %s", res, said)
	}
	res, out, said = classifyCall(t, w, c, ClassifyDiffVerb, refs...)
	if res.Exit != 2 || res.Values["cause"] != "consumer" || !strings.HasPrefix(out, "REFUSED\tconsumer\t") {
		t.Errorf("a refused comparison: %+v\n%s%s", res, out, said)
	}

	for core, want := range map[string]int{"core/skills/ai-dlc/steps/s.md": 0, "core/rules/x.md": 1} {
		res, out, said = classifyCall(t, w, c, ClassifyRegisterVerb, with(core)...)
		if res.Exit != want || (res.Values["outcome"] == ClassifyWouldRegister) != (want == 0) || out == "" {
			t.Errorf("drift register %s: %+v\n%s%s", core, res, out, said)
		}
	}
	if _, there, err := r.Proj.Lstat(".claude/skills/ai-dlc/overrides"); err != nil || there {
		t.Errorf("a dry run wrote: %v", err)
	}

	// The shell answers for the repository GIT_DIR names, or fails; here only the project's own is let through.
	for at, refused := range map[string]bool{w.Root + "/nowhere": true, r.Dist.Dir() + "/.git": true, w.Root + "/.git": false} {
		w := inheriting(w, "GIT_DIR="+at)
		for verb, more := range map[string][]string{ClassifyVerb: {"--only", "buckets"}, ClassifyBlockersVerb: nil, ClassifyRegisterVerb: {"core/rules/x.md"}, ClassifyDiffVerb: nil} {
			res, _, said := classifyCall(t, w, c, verb, with(more...)...)
			if told := strings.Contains(said, "GIT_DIR"); told != refused || refused && res.Exit != 2 {
				t.Errorf("%s with GIT_DIR %s: %+v %s", verb, at, res, said)
			}
		}
	}
}

func TestClassifyOmitted(t *testing.T) {
	rows := []ClassifyBlocker{{Status: "HARD-A", Path: "a/b"}, {Status: "HARD-B", Path: "x/y"}}
	if got := classifyOmitted(rows, "HARD-A .claude/a/b\n"); len(got) != 1 || got[0].Path != "x/y" {
		t.Errorf("%v", got)
	}
	if got := classifyOmitted(rows, "a/b x/y"); len(got) != 0 {
		t.Errorf("%v", got)
	}
	if got := classifyOmitted([]ClassifyBlocker{{Status: "HARD-A"}}, "HARD-A"); len(got) != 1 {
		t.Errorf("a blocker with no path: %v", got)
	}
	// The report the engine prints itself always passes, an odd name in it too.
	odd := ClassifyAnswer[ClassifyBlocker]{State: ClassifyRan, Rows: []ClassifyBlocker{{Status: "HARD-A", Path: "a\nb\x1b"}}}
	if got := classifyOmitted(odd.Rows, ClassifyBlockersText(odd)); len(got) != 0 {
		t.Errorf("an odd name: %v", got)
	}
}

// Every form of the shell engine that this unit replaces names a verb that is registered, or says where its work went.
func TestReplacedU3(t *testing.T) {
	met := 0
	for _, row := range base.ReplacedAll() {
		if !slices.Contains(replacedU3, row) {
			continue
		}
		met++
		if row.Verb == "" {
			if row.Note == "" {
				t.Errorf("%s %s has no verb and no word on where it went", row.Old, row.Form)
			}
			continue
		}
		words := strings.TrimPrefix(row.Verb, "ai-dlc-update ")
		name, only, _ := strings.Cut(words, " --")
		if !slices.ContainsFunc(base.Verbs(), func(v base.Verb) bool { return v.Name == name }) {
			t.Errorf("%s names no verb: %s", row.Old, row.Verb)
		}
		if d, is := strings.CutPrefix(only, "only "); is && !slices.ContainsFunc(classifyDetectors, func(x struct {
			name string
			run  func(w base.World, r ClassifyRefs) classifyShown
		}) bool {
			return x.name == d
		}) {
			t.Errorf("%s names no detector: %s", row.Old, d)
		}
	}
	if met != len(replacedU3) {
		t.Errorf("%d of %d rows are registered", met, len(replacedU3))
	}
}

// A line of the project's beside a filled value is said in the row, and neither the row's kind nor an exit moves for it.
func TestClassifyUnexplainedIsOnlySaid(t *testing.T) {
	basetest.Beside(t)
	const core, at = "core/skills/ai-dlc/steps/s.md", ".claude/skills/ai-dlc/steps/s.md"
	w, c, r := classifyPair(t, classifyFiles{core: "a\nrun {t}\nb\n"}, classifyFiles{core: "a\nrun {t}\nc\n"}, classifyFiles{at: "a\nrun v\nb\n"})
	refs := []string{"--base", r.Base, "--theirs", r.Theirs, "--dist", r.Dist.Dir()}
	ask := func() (drift base.Result, row string, blockers base.Result, text string) {
		drift, row, _ = classifyCall(t, w, c, ClassifyVerb, append([]string{"--only", "core-drift"}, refs...)...)
		blockers, text, _ = classifyCall(t, w, c, ClassifyBlockersVerb, refs...)
		return drift, row, blockers, text
	}
	drift, row, blockers, text := ask()
	put(t, w.Root, at, "a\nrun v\nmine\nb\n")
	drift2, row2, blockers2, text2 := ask()
	if drift.Exit != 0 || drift2.Exit != 0 || blockers.Exit != blockers2.Exit || text != text2 {
		t.Errorf("exits %d %d, %d %d\n%s%s", drift.Exit, drift2.Exit, blockers.Exit, blockers2.Exit, text, text2)
	}
	const kind, said = ClassifyCoreSubstituted + "\t" + at + "\t", "at line 2-3, and"
	put(t, w.Root, at, "a\nb\n")
	if _, row3, _, _ := ask(); !strings.HasPrefix(row3, kind) || !strings.Contains(row3, "from its line 2,") {
		t.Errorf("the line of a value taken away: %s", row3)
	}
	if !strings.HasPrefix(row, kind) || !strings.HasPrefix(row2, kind) || strings.Contains(row, "at line") || !strings.Contains(row2, said) {
		t.Errorf("%s%s", row, row2)
	}
}

// The verdicts of `blockers`, and what it asks after a write.
func TestClassifyBlockersVerdicts(t *testing.T) {
	basetest.Beside(t)
	const core, at = "core/skills/ai-dlc/steps/s.md", ".claude/skills/ai-dlc/steps/s.md"
	from, theirs := classifyLayerRelease(t)
	from[core], theirs[core] = "a\nb\n", "a\nc\n"
	w, c, r := classifyPair(t, from, theirs, classifyFiles{at: "a\nb\n"})
	refs := []string{"--base", r.Base, "--theirs", r.Theirs, "--dist", r.Dist.Dir()}
	expect := func(name string, exit int, outcome, says string, args ...string) {
		t.Helper()
		res, out, said := classifyCall(t, w, c, ClassifyBlockersVerb, append(args, refs...)...)
		if res.Exit != exit || res.Values["outcome"] != outcome || !strings.Contains(out+said, says) {
			t.Errorf("%s: %+v\n%s%s", name, res, out, said)
		}
	}
	put(t, w.Root, "report", "nothing\n")
	expect("the release's file", 0, "clear", "")
	expect("no blocker to name", 0, "carried", "0 in all", "--check", "report")

	// The project still holds the base's text: after a write that is a write that did not happen.
	if a := ClassifyBlockers(w, r, ClassifyBlockersInput{AfterWrite: true}); a.Err() != nil || len(a.Rows) != 1 || ".claude/"+a.Rows[0].Path != at {
		t.Errorf("a file the write left behind: %v %+v", a.Err(), a.Rows)
	}
	must(t, os.Chmod(filepath.Join(w.Root, at), 0))
	for after, base := range map[bool]string{true: r.Theirs, false: r.Base} {
		a := ClassifyBlockers(w, r, ClassifyBlockersInput{AfterWrite: after})
		if a.Err() == nil || !slices.ContainsFunc(a.Refusals, func(x ClassifyRefusal) bool {
			return x.Detector == "core-drift" && strings.Contains(x.Next, "--base "+base+" ")
		}) {
			t.Errorf("after a write %v, what to run next: %+v", after, a.Refusals)
		}
	}
	must(t, os.Chmod(filepath.Join(w.Root, at), 0o644))

	put(t, w.Root, at, "a\nmine\n")
	expect("an edited file", 1, "blocked", "HARD-UNREGISTERED-CORE-DRIFT     skills/ai-dlc/steps/s.md")
	expect("a report without it", 1, "missing", "OMITTED\t", "--check", "report")
	put(t, w.Root, "report", at+"\n")
	expect("a report with it", 0, "carried", "1 in all", "--check", "report")
	refs[1] = r.Theirs
	put(t, w.Root, at, "a\nc\n")
	expect("one release twice", 0, "carried", "DRIFT-RANGE-DEGENERATE", "--check", "report")
}

// `classify --only setup-sites` is read by its exit, and `untangle` is asked about one release.
func TestClassifyExitsOfOneDetector(t *testing.T) {
	basetest.Beside(t)
	const core, at = "core/skills/ai-dlc/steps/s.md", ".claude/skills/ai-dlc/steps/s.md"
	sited, theirs := classifyLayerRelease(t)
	sited[core], theirs[core] = "a\n", "b\n"
	for _, f := range ClassifySited() {
		text, err := os.ReadFile(filepath.Join("../../../../..", f))
		must(t, err)
		sited[f] = string(text)
	}
	project := classifyFiles{at: "a\n"}
	for _, f := range ClassifySited() {
		to, _ := base.MapToInstalled(f)
		project[to] = sited[f]
	}
	w, c, r := classifyPair(t, sited, theirs, project)
	ask := func(from string, more ...string) (base.Result, string, string) {
		return classifyCall(t, w, c, ClassifyVerb, append(more, "--base", from, "--theirs", r.Theirs, "--dist", r.Dist.Dir())...)
	}
	if res, out, said := ask(r.Base, "--only", "setup-sites"); res.Exit != 0 || res.Values["outcome"] != "classified" {
		t.Errorf("sound sites: %+v\n%s%s", res, out, said)
	}
	to, _ := base.MapToInstalled(ClassifySited()[0])
	put(t, w.Root, to, "mine\n"+project[to])
	if res, out, said := ask(r.Base, "--only", "setup-sites"); res.Exit != 1 || res.Values["outcome"] != "failing" || !strings.Contains(out, to) {
		t.Errorf("a line outside every site: %+v\n%s%s", res, out, said)
	}
	res, out, said := ask(r.Base)
	if res.Exit != 0 || !strings.Contains(out, "DETECTOR\tuntangle\tskipped\t0 rows\n") || strings.Contains(out, "U\t") {
		t.Errorf("between two releases: %+v\n%s%s", res, out, said)
	}
	if res, out, said := ask(r.Base, "--only", "untangle"); res.Exit != 2 || !strings.Contains(said, "the same commit") {
		t.Errorf("untangle between two releases: %+v\n%s%s", res, out, said)
	}
	if res, out, said := ask(r.Theirs, "--only", "untangle"); res.Exit != 0 || !strings.Contains(out, "U\t"+core+"\t") {
		t.Errorf("untangle: %+v\n%s%s", res, out, said)
	}
}

// A release directory given relative to where the caller stands is printed so that it holds from anywhere.
func TestClassifyOpenFromBelow(t *testing.T) {
	w, _, r := classifyPair(t, classifyFiles{"core/rules/a.md": "1"}, nil, nil)
	w.Cwd = filepath.Dir(r.Dist.Dir())
	got, err := ClassifyOpen(w, filepath.Base(r.Dist.Dir()), r.Base, r.Theirs, w.Root)
	must(t, err)
	if got.Dist.Dir() != r.Dist.Dir() || !filepath.IsAbs(got.Dist.Dir()) {
		t.Errorf("%s, want %s", got.Dist.Dir(), r.Dist.Dir())
	}
}

// That the clone lacks the stamp's skill_commit is a note; that git could not say so is a refusal.
func TestClassifySkillCommitUnread(t *testing.T) {
	basetest.Beside(t)
	w, _, r := classifyPair(t, classifyFiles{"core/rules/a.md": "1"}, classifyFiles{"core/rules/a.md": "2"}, classifyFiles{".claude/rules/a.md": "1"})
	put(t, w.Root, StampRel, "version: 1\ncommit: "+r.Base+"\nskill_version: 2\nskill_commit: "+strings.Repeat("ab", 20)+"\ninstalled_at: 2030-01-01T00:00:00Z\nupstream: x\n")
	if a := ClassifyBuckets(w, r); a.Err() != nil || !strings.Contains(strings.Join(a.Notes, "\n"), "skill_commit") {
		t.Fatalf("a commit the clone lacks: %v %q", a.Err(), a.Notes)
	}
	ask := func() error { // the same of a pull that the record of owed derivations names
		c := classifyDiffer{r: r}
		if got := c.fullRange("abcdef1..abcdef2"); got != "abcdef1..abcdef2" {
			t.Errorf("a range of no commits: %q", got)
		}
		return c.unasked
	}
	must(t, ask())
	must(t, os.Remove(filepath.Join(r.Dist.Dir(), ".git/HEAD")))
	if ask() == nil {
		t.Error("a range the clone could not be asked about passed for one it does not hold")
	}
	if a := ClassifyBuckets(w, r); a.Err() == nil || !strings.Contains(a.Err().Error(), "skill_commit") {
		t.Errorf("a clone git cannot read: %v %q", a.Err(), a.Notes)
	}
}
