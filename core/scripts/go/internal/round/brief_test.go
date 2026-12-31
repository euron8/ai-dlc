package round

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/shard"
)

// The texts a brief tells its reader to read a file by, written out here and not taken from the unit.
const (
	tBriefChunks = "consecutive `offset`/`limit` chunks of at most 16 KB through its last line"
	tBriefRead   = "consecutive `offset`/`limit` Read chunks of at most 16 KB through its last line; when a chunk is refused for size, halve its limit"
	tBriefSprint = "7"
)

func tBriefShards(name string) string { return tWaitPlanning("s" + tBriefSprint + "/shards/" + name) }
func tBriefRounds(name string) string { return tWaitPlanning("s" + tBriefSprint + "/rounds/" + name) }

// tBriefRoleFile is a role's file from the root, joined from its parts.
func tBriefRoleFile(role string) string {
	return "." + "claude" + "/" + "team-roles" + "/" + role + ".md"
}

// tBriefRegion is a generated provenance region of one kind, as a role file carries it.
func tBriefRegion(kind string) string {
	return "<!-- BEGIN GENERATED: " + "provenance-block/" + kind + " — source: a schema; do not edit by hand -->\n```\n" + "SKILL_INVOCATION_" + "PROVENANCE v1" + "\nskill: some-skill   # the skill\nverdict:\n```\n<!-- END GENERATED: " + "provenance-block" + " -->"
}

// tBriefContract is the line that opens a prompt whose dispatch does not select a current definition.
func tBriefContract(role string) string {
	return "Your operating contract is `" + tBriefRoleFile(role) + "`. Read it and follow it as your FIRST action before any other work, reading it with native Read in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`.\n"
}

// tBriefCurrent makes every role's rendered definition answer as current, or as not.
func tBriefCurrent(t *testing.T, current bool) *[]string {
	t.Helper()
	var asked []string
	basetest.Stub(t, BriefAgentsCheckVerb, func(_ base.World, args []string) base.Result {
		asked = append(asked, strings.Join(args, " "))
		if current {
			return base.Result{}
		}
		return base.Result{Exit: 1}
	})
	return &asked
}

// tBriefWorlds runs a test in both layouts.
func tBriefWorlds(t *testing.T, run func(t *testing.T, w base.World, c *basetest.Control)) {
	t.Helper()
	for _, l := range []struct {
		name string
		opts []basetest.Option
	}{{"distribution", nil}, {"installed", []basetest.Option{basetest.Installed()}}} {
		t.Run(l.name, func(t *testing.T) {
			w, c := basetest.World(t, l.opts...)
			run(t, w, c)
		})
	}
}

// tBriefFilesText is what tBriefFiles writes, by path from the project root.
func tBriefFilesText() map[string]string {
	return map[string]string{
		tBriefRoleFile("adversary"):  "# Adversary\n\n" + tBriefRegion("adversary-pass") + "\n\ntail\n",
		tBriefRoleFile("remediator"): "# Remediator\n",
		"in/focus.txt":               "Look at the seams.\n\n",
		"in/map.tsv":                 "1\ta.md\n2\tb.md\n",
		"stories/a.md":               "# A\n",
		"stories/b.md":               "# B\n",
	}
}

// tBriefFiles seeds a files-axis round: the adversary and remediator role files, a focus, a two-row map and
// the two stories. It answers the arguments both a review and a repair take.
func tBriefFiles(t *testing.T, w base.World) (sdir, out string) {
	t.Helper()
	for rel, text := range tBriefFilesText() {
		tWaitPut(t, w, rel, text)
	}
	return tBriefShards("stories-p1"), tBriefRounds("r1")
}

func tBriefReviewArgs(sdir, out string) []string {
	return []string{"--round", "review", "--axis", "files", "--sprint", tBriefSprint, "--artifact", "stories", "--pass", "1",
		"--shard-dir", sdir, "--map", "in/map.tsv", "--out-dir", out, "--focus", "in/focus.txt", "--subject-dir", "stories"}
}

// tBriefSet replaces the value of a flag in an argument list.
func tBriefSet(args []string, flag, value string) []string {
	out := append([]string{}, args...)
	for i := 0; i+1 < len(out); i += 2 {
		if out[i] == flag {
			out[i+1] = value
			return out
		}
	}
	return append(out, flag, value)
}

func tBriefRefused(t *testing.T, name string, r base.Result, exit int, word string) {
	t.Helper()
	if r.Exit != exit || r.Values[BriefValueRefused] != word {
		t.Errorf("%s: exit %d refused %q, want exit %d refused %q", name, r.Exit, r.Values[BriefValueRefused], exit, word)
	}
}

func TestBriefAdversaryWritesOneBriefAPartAndTheCross(t *testing.T) {
	tBriefWorlds(t, func(t *testing.T, w base.World, c *basetest.Control) {
		tBriefCurrent(t, false)
		sdir, out := tBriefFiles(t, w)
		r := BriefAdversary(w, tBriefReviewArgs(sdir, out))
		if r.Exit != 0 || r.Values[BriefValueBriefs] != "3" {
			t.Fatalf("exit %d values %v: %s", r.Exit, r.Values, c.Stderr())
		}
		role := tBriefRoleFile("adversary")
		sentence := " FIRST read your full role contract: " + role + " (whole file, in " + tBriefRead + ") and follow it."
		record1 := "\n\nRecord shape: the merge's grammar is the contract (FINDING GRAMMAR and THE FINDING ID, both below). Write the header EARLY: the title line, the `shard:` line, then the provenance block without its `verdict:` value. Each finding is a `### ` heading inside `## Findings` with an UPPERCASE severity word; on the convergence axis each CRITICAL or MAJOR finding carries its id. You are a SHARD: write the literal `NOT_ACCESSIBLE` for tool_use_id, `mode: subagent`, `lead_role: stories-test-strategy.md`; delete each line's trailing ` #` comment because the merge reads every value literally. Fill `invoked_at` with the real UTC time and the counts truthfully.\n\n" +
			strings.TrimRight(MergeFindingGrammarText, "\n") + "\n\n" + tBriefRegion("adversary-pass") + "\n\nWrite the deliverable with Write or Edit, never Bash. Once you have finished, and only then, close with ONE Bash call: `"
		want1 := "You are an AI/DLC ADVERSARIAL review shard for sprint 7's stories (files axis, pass 1)." + sentence +
			"\n\nDeliverable: " + sdir + "/1.md\nshard: 1/2 a.md\nrole: adversary\n\n" +
			"Subject: ONE story file, stories/a.md. Read it fully (in one Read; a file over 16 KB in " + tBriefChunks + ", and when a chunk is refused for size, halve its limit), plus the locked-requirements block and the sources it cites. Cite ONLY your own ordinal in `stories:` lines; cross-story defects are the cross shard's job." +
			"\n\nReview focus: Look at the seams." + record1 +
			WaitCommand(WaitMarkVerb, sdir+"/1.md", "convergence", "adversary", "1", "findings=<n>") + "` where <n> is the number of `### ` findings you wrote.\n"
		if got := tWaitRead(t, filepath.Join(w.Root, out, "1.brief")); got != want1 {
			t.Errorf("1.brief:\n%s\nwant:\n%s", got, want1)
		}
		wantX := "You are an AI/DLC ADVERSARIAL review shard for sprint 7's stories (files axis, pass 1)." + sentence +
			"\n\nDeliverable: " + sdir + "/cross.md\nshard: cross/2 g1/1 1, 2\nrole: adversary\n\n" +
			"Subject: EVERY story file under stories (the whole map). Read them all (each in one Read; a file over 16 KB in " + tBriefChunks + ", and when a chunk is refused for size, halve its limit). Raise cross-story defects only; every finding carries one `stories:` line citing two or more of the map ordinals (1, 2)." +
			"\n\nReview focus: Look at the seams." + record1 +
			WaitCommand(WaitMarkVerb, sdir+"/cross.md", "convergence", "adversary", "cross", "findings=<n>") + "` where <n> is the number of `### ` findings you wrote.\n"
		if got := tWaitRead(t, filepath.Join(w.Root, out, "cross.brief")); got != wantX {
			t.Errorf("cross.brief:\n%s\nwant:\n%s", got, wantX)
		}
		join := WaitCommand(WaitVerb, "--complete", "--shard-header", "convergence", sdir+"/1.md", sdir+"/2.md", sdir+"/cross.md")
		if got := tWaitRead(t, filepath.Join(w.Root, out, "join.cmd")); got != join+"\n" {
			t.Errorf("join.cmd %q, want %q", got, join+"\n")
		}
		wantOut := BriefAdversaryVerb + ": wrote 3 brief(s) under " + out + "\njoin: " + join + "\ndispatch prompts, one per brief:\n"
		for _, n := range []string{"1", "2", "cross"} {
			wantOut += tBriefContract("adversary") + "role: adversary\nBrief: " + out + "/" + n + ".brief\nRead that brief file whole and follow it.\n\n"
		}
		if got := c.Stdout(); got != wantOut {
			t.Errorf("printed:\n%s\nwant:\n%s", got, wantOut)
		}
		// Each brief is one the brief readers read: in the area, under the limit, its deliverable its own.
		for _, n := range []string{"1", "2", "cross"} {
			text, ok, _ := record.BriefExpand(w, "Brief: "+out+"/"+n+".brief\n")
			if d, found := record.BriefDeliverable(text); !ok || !found || d != sdir+"/"+n+".md" {
				t.Errorf("%s.brief reads as %q (read %v, found %v)", n, d, ok, found)
			}
		}
	})
}

func TestBriefAdversaryDropsTheRoleSentenceOnlyForACurrentDefinition(t *testing.T) {
	w, c := basetest.World(t)
	asked := tBriefCurrent(t, true)
	sdir, out := tBriefFiles(t, w)
	if r := BriefAdversary(w, tBriefReviewArgs(sdir, out)); r.Exit != 0 {
		t.Fatalf("exit %d: %s", r.Exit, c.Stderr())
	}
	if len(*asked) != 1 || (*asked)[0] != "--check --role adversary" {
		t.Errorf("the definition was asked for as %q, want once for the adversary", *asked)
	}
	brief := tWaitRead(t, filepath.Join(w.Root, out, "1.brief"))
	if first, _, _ := strings.Cut(brief, "\n"); first != "You are an AI/DLC ADVERSARIAL review shard for sprint 7's stories (files axis, pass 1)." {
		t.Errorf("first line %q carries more than the round", first)
	}
	if strings.Contains(c.Stdout(), "operating contract") {
		t.Errorf("a prompt for a current definition carries the contract line:\n%s", c.Stdout())
	}
	// A brief whose own text names a role file's directory keeps the sentence, so that its path comes first.
	w2, c2 := basetest.World(t)
	sdir, out = tBriefFiles(t, w2)
	tWaitPut(t, w2, "in/focus.txt", "Compare with "+tBriefRoleFile("pm")+".\n")
	if r := BriefAdversary(w2, tBriefReviewArgs(sdir, out)); r.Exit != 0 {
		t.Fatalf("exit %d: %s", r.Exit, c2.Stderr())
	}
	brief = tWaitRead(t, filepath.Join(w2.Root, out, "1.brief"))
	if first, _, _ := strings.Cut(brief, "\n"); !strings.Contains(first, " FIRST read your full role contract: "+tBriefRoleFile("adversary")+" ") {
		t.Errorf("first line %q does not name the adversary's role file before the focus names another", first)
	}
	// A role file given by another path is never taken for the role's own.
	w3, c3 := basetest.World(t)
	sdir, out = tBriefFiles(t, w3)
	tWaitPut(t, w3, "other/adversary.md", tBriefRegion("adversary-pass")+"\n")
	if r := BriefAdversary(w3, append(tBriefReviewArgs(sdir, out), "--role-file", "other/adversary.md")); r.Exit != 0 {
		t.Fatalf("exit %d: %s", r.Exit, c3.Stderr())
	}
	if !strings.Contains(c3.Stdout(), "Your operating contract is `other/adversary.md`.") {
		t.Errorf("a role file given by its own path has no contract line:\n%s", c3.Stdout())
	}
}

// Only a plain yes drops the sentence: a check this program does not hold, and one that skips, keep it.
func TestBriefKeepsTheRoleSentenceUnlessTheDefinitionIsPlainlyCurrent(t *testing.T) {
	sentence := " FIRST read your full role contract: " + tBriefRoleFile("adversary") + " "
	for _, name := range []string{"not held", "skipped"} {
		w, c := basetest.World(t)
		if name == "skipped" {
			basetest.Stub(t, BriefAgentsCheckVerb, func(base.World, []string) base.Result { return base.Result{Status: "SKIP", Reason: "x"} })
		} else if r := base.Call(w, BriefAgentsCheckVerb, "--check", "--role", "adversary"); r.Exit != 2 {
			t.Fatalf("this program holds the definitions check (exit %d); this row needs it absent", r.Exit)
		}
		sdir, out := tBriefFiles(t, w)
		if r := BriefAdversary(w, tBriefReviewArgs(sdir, out)); r.Exit != 0 {
			t.Fatalf("%s: exit %d: %s", name, r.Exit, c.Stderr())
		}
		if first, _, _ := strings.Cut(tWaitRead(t, filepath.Join(w.Root, out, "1.brief")), "\n"); !strings.Contains(first, sentence) {
			t.Errorf("%s: the first line %q does not send the reader to the role file", name, first)
		}
		if !strings.Contains(c.Stdout(), "operating contract") {
			t.Errorf("%s: the prompt carries no contract line:\n%s", name, c.Stdout())
		}
	}
}

func TestBriefAdversaryRefusesBeforeItWrites(t *testing.T) {
	w, c := basetest.World(t)
	tBriefCurrent(t, false)
	sdir, out := tBriefFiles(t, w)
	tWaitPut(t, w, "in/short.tsv", "1\ta.md\n2\n")
	tWaitPut(t, w, "in/long.tsv", "1\ta.md\tx\n")
	tWaitPut(t, w, "in/twice.tsv", "1\ta.md\n01\tb.md\n")
	tWaitPut(t, w, "in/word.tsv", "one\ta.md\n")
	tWaitPut(t, w, "in/open.tsv", "1\ta.md\n2\tb.md")
	tWaitPut(t, w, "in/none.tsv", "\n# 1\ta.md\n")
	tWaitPut(t, w, "in/nul.txt", "a\x00b\n")
	tWaitPut(t, w, "in/norole.md", "# no region\n")
	tWaitPut(t, w, "in/elirole.md", tBriefRegion("elicitation")+"\n")
	tWaitPut(t, w, "in/halfrole.md", "<!-- BEGIN GENERATED: "+"provenance-block/"+"adversary-pass v1 -->\n"+"SKILL_INVOCATION_"+"PROVENANCE v1\n")
	args := tBriefReviewArgs(sdir, out)
	rows := []struct {
		name string
		args []string
		exit int
		word string
	}{
		{"a row with too few fields", tBriefSet(args, "--map", "in/short.tsv"), 1, BriefRefusedMapRow},
		{"a row with too many fields", tBriefSet(args, "--map", "in/long.tsv"), 1, BriefRefusedMapRow},
		{"an ordinal that is no number", tBriefSet(args, "--map", "in/word.tsv"), 1, BriefRefusedMapRow},
		{"a last row with no line end", tBriefSet(args, "--map", "in/open.tsv"), 1, BriefRefusedMapRow},
		{"one number twice", tBriefSet(args, "--map", "in/twice.tsv"), 1, BriefRefusedMap},
		{"no row", tBriefSet(args, "--map", "in/none.tsv"), 1, BriefRefusedMap},
		{"no map", tBriefSet(args, "--map", "in/absent.tsv"), 2, ""},
		{"a map with a NUL byte", tBriefSet(args, "--map", "in/nul.txt"), 2, ""},
		{"a focus with a NUL byte", tBriefSet(args, "--focus", "in/nul.txt"), 2, ""},
		{"no focus", tBriefSet(args, "--focus", ""), 2, ""},
		{"a role file with no region", append(args, "--role-file", "in/norole.md"), 1, BriefRefusedProvenance},
		{"a region that never closes", append(args, "--role-file", "in/halfrole.md"), 1, BriefRefusedProvenance},
		{"a region of the other kind", append(args, "--role-file", "in/elirole.md"), 1, BriefRefusedProvenance},
		{"a shard directory of another sprint", tBriefSet(args, "--shard-dir", tWaitPlanning("s8/shards/stories-p1")), 2, ""},
		{"a shard directory below the shards", tBriefSet(args, "--shard-dir", sdir+"/deeper"), 2, ""},
		{"a shard directory with dots", tBriefSet(args, "--shard-dir", tWaitPlanning("s7/shards/../shards/stories-p1")), 2, ""},
		{"an axis that is none", tBriefSet(args, "--axis", "rows"), 2, ""},
		{"a round that is none", tBriefSet(args, "--round", "repair"), 2, ""},
		{"a pass that is no number", tBriefSet(args, "--pass", "one"), 2, ""},
		{"no subject directory", tBriefSet(args, "--subject-dir", "absent"), 2, ""},
		{"a flag it does not take", append(args, "--plan-file", "x"), 2, ""},
		{"a flag with no value", append(args, "--gated"), 2, ""},
		{"a prior record of two lines", append(args, "--prior", "a\nb"), 2, ""},
	}
	before := tWaitTree(t, w)
	for _, row := range rows {
		tBriefRefused(t, row.name, BriefAdversary(w, row.args), row.exit, row.word)
		tWaitSameTree(t, row.name, before, tWaitTree(t, w))
	}
	if c.Stdout() != "" {
		t.Errorf("a refused run printed:\n%s", c.Stdout())
	}
}

func TestBriefAdversaryOutsideTheAreaWritesAndPrintsNoPrompt(t *testing.T) {
	w, c := basetest.World(t)
	tBriefCurrent(t, false)
	sdir, _ := tBriefFiles(t, w)
	if err := os.MkdirAll(filepath.Join(w.Root, tWaitPlanning("s7")), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(w.Root, "elsewhere"), filepath.Join(w.Root, tWaitPlanning("link"))); err != nil {
		t.Fatal(err)
	}
	for _, out := range []string{"elsewhere/r1", tWaitPlanning("link/r1"), tWaitPlanning("s7/../../r2")} {
		if r := BriefAdversary(w, tBriefReviewArgs(sdir, out)); r.Exit != 0 {
			t.Fatalf("%s: exit %d: %s", out, r.Exit, c.Stderr())
		}
		if _, err := os.Stat(filepath.Join(w.Root, out, "cross.brief")); err != nil {
			t.Errorf("%s: no brief was written: %v", out, err)
		}
		if got := c.Stdout(); !strings.Contains(got, "no prompt for "+out+"/1.brief: it is outside ") || strings.Contains(got, "Brief: "+out) {
			t.Errorf("%s: printed a prompt for a brief the readers do not read:\n%s", out, got)
		}
	}
}

func TestBriefAdversaryFromBelowTheRootNamesPathsFromTheRoot(t *testing.T) {
	w, c := basetest.World(t, basetest.In("in"))
	tBriefCurrent(t, false)
	sdir, out := tBriefFiles(t, w)
	args := []string{"--round", "review", "--axis", "files", "--sprint", tBriefSprint, "--artifact", "stories", "--pass", "1",
		"--shard-dir", "../" + sdir, "--map", "map.tsv", "--out-dir", "../" + out, "--focus", "focus.txt", "--subject-dir", "../stories"}
	if r := BriefAdversary(w, args); r.Exit != 0 {
		t.Fatalf("exit %d: %s", r.Exit, c.Stderr())
	}
	brief := tWaitRead(t, filepath.Join(w.Root, out, "1.brief"))
	for _, want := range []string{"\nDeliverable: " + sdir + "/1.md\n", "ONE story file, stories/a.md.", " " + sdir + "/1.md convergence adversary 1 "} {
		if !strings.Contains(brief, want) {
			t.Errorf("the brief does not hold %q:\n%s", want, brief)
		}
	}
	if !strings.Contains(c.Stdout(), "\nBrief: "+out+"/1.brief\n") {
		t.Errorf("the prompt does not name the brief from the root:\n%s", c.Stdout())
	}
}

// A caller in the root stands in the root when the two names lead to one directory: a shard directory is
// judged on its spelling there, through a link to the root and, on a disk that reads capitals as small
// letters, through the root's name in capitals.
func TestBriefShardDirSpellingIsJudgedWhenTheRootIsNamedThroughALink(t *testing.T) {
	w, c := basetest.World(t)
	tBriefCurrent(t, false)
	sdir, out := tBriefFiles(t, w)
	link := filepath.Join(t.TempDir(), "root")
	if err := os.Symlink(w.Root, link); err != nil {
		t.Fatal(err)
	}
	tWaitPut(t, w, filepath.Dir(sdir)+"/a/keep", "")
	real := w
	roots := []string{w.Root, link}
	capitals := []byte(w.Root)
	for i, c := range capitals {
		if c >= 'a' && c <= 'z' {
			capitals[i] = c - 'a' + 'A'
		}
	}
	if same, err := w.FS.SameFile(string(capitals), w.Root); err == nil && same && string(capitals) != w.Root {
		roots = append(roots, string(capitals))
	} else {
		t.Logf("this disk does not read %s as the root: the capitals row is not run", capitals)
	}
	for _, root := range roots {
		w.Root = root
		before := tWaitTree(t, real)
		for _, dir := range []string{filepath.Dir(sdir) + "/a/../" + filepath.Base(sdir), filepath.Dir(sdir) + "//" + filepath.Base(sdir)} {
			tBriefRefused(t, dir+" under "+root, BriefAdversary(w, tBriefSet(tBriefReviewArgs(sdir, out), "--shard-dir", dir)), 2, "")
		}
		tWaitSameTree(t, root, before, tWaitTree(t, real))
	}
	w.Root = link
	if r := BriefAdversary(w, tBriefReviewArgs(sdir, out)); r.Exit != 0 {
		t.Fatalf("through the link: exit %d: %s", r.Exit, c.Stderr())
	}
	if !strings.Contains(c.Stdout(), "\nBrief: "+out+"/1.brief\n") {
		t.Errorf("the prompt does not name the brief as given:\n%s", c.Stdout())
	}
}

func TestBriefElicitationCopiesItsRegionAndNamesItsSkill(t *testing.T) {
	w, c := basetest.World(t)
	tBriefCurrent(t, false)
	_, out := tBriefFiles(t, w)
	sdir := tBriefShards("stories-elicitation")
	procedures := "." + "claude" + "/skills/ai-dlc/steps/" + "_gate-procedures" + ".md"
	tWaitPut(t, w, procedures, "# Procedures\n"+tBriefRegion("elicitation")+"\n")
	args := tBriefSet(tBriefSet(tBriefReviewArgs(sdir, out), "--round", "elicitation"), "--shard-dir", sdir)
	r := BriefAdversary(w, args)
	skill := "." + "claude" + "/skills/some-skill/SKILL" + ".md"
	if r.Exit != 0 || r.Values[BriefValueSkillMissing] != skill {
		t.Fatalf("exit %d values %v: %s", r.Exit, r.Values, c.Stderr())
	}
	if !strings.Contains(c.Stderr(), "WARNING: "+skill+" is missing") {
		t.Errorf("no warning names the missing skill file: %s", c.Stderr())
	}
	brief := tWaitRead(t, filepath.Join(w.Root, out, "2.brief"))
	for _, want := range []string{"\n\nMethod: Read `" + skill + "` whole (", " That file was missing when this brief was written:", tBriefRegion("elicitation"),
		" " + sdir + "/2.md elicitation adversary 2 findings=<n>`"} {
		if !strings.Contains(brief, want) {
			t.Errorf("the brief does not hold %q", want)
		}
	}
	if got := tWaitRead(t, filepath.Join(w.Root, out, "join.cmd")); !strings.Contains(got, " --shard-header elicitation ") {
		t.Errorf("join.cmd %q does not wait for elicitation headers", got)
	}
	// With the skill file there, nothing is missing.
	tWaitPut(t, w, skill, "# skill\n")
	if r := BriefAdversary(w, tBriefSet(args, "--out-dir", tBriefRounds("r2"))); r.Exit != 0 || r.Values[BriefValueSkillMissing] != "" {
		t.Errorf("exit %d values %v with the skill file there", r.Exit, r.Values)
	}
	if strings.Contains(tWaitRead(t, filepath.Join(w.Root, tBriefRounds("r2"), "2.brief")), "was missing") {
		t.Errorf("a brief written with the skill file there says it was missing")
	}
}

// tBriefTreeFile reads a file of the tree this test is built from: the distribution's, or an installed one's.
func tBriefTreeFile(t *testing.T, dist, installed string) string {
	t.Helper()
	for _, p := range []string{"../../../../" + dist, "../../../../../" + "." + "claude" + "/" + installed} {
		if data, err := os.ReadFile(p); err == nil {
			return string(data)
		}
	}
	t.Fatalf("no %s beside this source", dist)
	return ""
}

// The regions the briefs copy are found in the tree's own role and procedures files, each closed by its end
// mark, and a review or elicitation brief that carries one and the finding grammar is still one the brief
// readers read, with room for the round's own text.
func TestBriefRegionsOfTheTreesOwnFilesFitABrief(t *testing.T) {
	role := tBriefTreeFile(t, "team-roles/adversary.md", "team-roles/adversary.md")
	steps := "skills/ai-dlc/steps/" + "_gate-procedures" + ".md"
	procedures := tBriefTreeFile(t, steps, steps)
	for _, c := range []struct{ round, kind, text string }{{"review", "adversary-pass", role}, {"elicitation", "elicitation", procedures}} {
		region, ok := briefRegion(c.text, c.kind)
		lines := strings.Split(region, "\n")
		if !ok || len(lines) < 3 || !strings.HasPrefix(lines[len(lines)-1], "<!-- END GENERATED") || strings.Count(region, "<!-- BEGIN GENERATED") != 1 {
			t.Fatalf("%s: the region is not one closed region (found %v, %d lines)", c.kind, ok, len(lines))
		}
		in := briefAdvIn{Round: c.round, Axis: "subject", Sprint: "7", Artifact: "requirements", Pass: "1", ShardDir: "d",
			Rows: []briefMapRow{{F: []string{"1", "f.md", "1", "9", "prd One"}}}, K: 1, AllOrd: "1", RoleFile: "r", RoleName: "adversary", Sent: true, StepLabel: "s", Region: region}
		if c.round == "elicitation" {
			if briefRegionSkill(region) == "" {
				t.Errorf("the elicitation region names no skill")
			}
			in.Method = briefMethod("m", true)
		}
		_, texts, no := briefAdvBriefs(in)
		if no != nil {
			t.Fatalf("%s: a brief with no focus is over the limit: %s", c.kind, no.Text)
		}
		t.Logf("%s: region %d bytes, grammar %d bytes, brief %d bytes, room %d", c.kind, len(region), len(MergeFindingGrammarText), len(texts[0])+1, record.BriefLimit-len(texts[0])-1)
	}
}

func TestBriefPairSeparatorIsOneThePartitionerReads(t *testing.T) {
	if !regexp.MustCompile("^" + shard.PartPairSep + "$").MatchString(briefPairSep) {
		t.Errorf("the separator %q is not one of %s", briefPairSep, shard.PartPairSep)
	}
	got := briefNotarize("m.md", []string{"prd" + briefPairSep + "ab", "SPEC" + briefPairSep + "cd"})
	if !strings.HasSuffix(got, "\nartifact: m.md\nartifact_sha: prd@ab SPEC@cd") {
		t.Errorf("the notarization lines read %q", got)
	}
}

// Both spellings of a cross member's cover are shard lines the join's seat reading takes as a cross seat of
// K parts, and the party round's deliverable names are seat files of their step, seat and ordinal.
func TestBriefCoverSpellingsAreCrossSeatsToTheJoin(t *testing.T) {
	for _, shardLine := range []string{"cross/3 g1/1 " + briefCover(3, ", "), "cross/3 g1/1 " + briefCover(3, ",")} {
		first, _, _ := strings.Cut(shardLine, " ")
		if m := joinSeatShard.FindStringSubmatch(first); m == nil || m[1] != "cross" || m[2] != "3" {
			t.Errorf("%q is no cross seat of 3 parts to the join (%v)", shardLine, m)
		}
	}
	if briefCover(3, ", ") != "1, 2, 3" || briefCover(3, ",") != "1,2,3" {
		t.Errorf("covers %q and %q", briefCover(3, ", "), briefCover(3, ","))
	}
	members, no := briefPartyBriefs(briefPartyIn{Axis: "files", Sprint: "7", Step: "stories-party", Seats: []string{"pm"},
		Bound: map[string]bool{}, Rows: []briefMapRow{{F: []string{"01", "a.md"}}, {F: []string{"2", "b.md"}}}, SubjectDir: "stories", Cited: "x", SeatDir: "d"})
	if no != nil || len(members) != 3 {
		t.Fatalf("%d members, %v", len(members), no)
	}
	for i, want := range []string{"cross", "1", "2"} {
		step, seat, ord, ok := JoinSeatParse(filepath.Base(members[i].Deliverable))
		if !ok || step != "stories-party" || seat != "pm" || ord != want {
			t.Errorf("%s parses as %q %q %q %v, want ordinal %s", members[i].Deliverable, step, seat, ord, ok, want)
		}
	}
}

// tBriefEngine is the engine's directory in a test's project, by its layout.
func tBriefEngine(w base.World) string {
	if st, err := w.FS.Stat(w.Root + "/core/skills/ai-dlc"); err == nil && st.IsDir {
		return w.Root + "/core/scripts"
	}
	return w.Root + "/scripts/ai-dlc"
}

// tByEngine is the line that runs a verb from an engine, written out here and not by the renderer the rows hold.
// The engine is given as a shell takes it.
func tByEngine(engine, verb string, words ...string) string {
	return engine + "/go/ai-dlc " + strings.Join(append([]string{verb}, words...), " ")
}
