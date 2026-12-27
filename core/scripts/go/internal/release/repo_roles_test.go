package release

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func repoPassageOf(t *testing.T, rule string) repoPassage {
	t.Helper()
	for _, p := range repoPassages() {
		if p.Rule == rule {
			return p
		}
	}
	t.Fatalf("no passage of %s", rule)
	return repoPassage{}
}

func TestRepoCarriedAlike(t *testing.T) {
	read, chunks, fence, seat := repoPassageOf(t, "I121"), repoPassageOf(t, "I123"), repoPassageOf(t, "I108"), repoPassageOf(t, "I124")
	whole := "x\n\n" + read.First + "\nb\n" + read.Final + "\n\ny\n"
	held := read
	read.First, read.Final = "", ""
	para := "# r\n\n" + read.Opener + " A\nb\n\nafter\n"
	chunk := "# r\n\n" + repoAdvisorOpener + " x\ny\n\n" + chunks.Opener + " A\nb\n"
	fenced := fence.Opener + "\n\n```derived\n$ x\n```\n\n" + fence.Last + "\n"
	section := seat.Opener + "\n\na\n```\n## f\n```\nb\n\n## Next\nc\n"
	role := func(n, text string) repoFile { return repoFile{repoRolesDir + "/" + n + repoMD, text} }
	three := func(last string, texts string) []repoFile {
		return []repoFile{role("x", texts), role("y", texts), role("z", last)}
	}
	of := func(p repoPassage, last, text string) []repoFile {
		var out []repoFile
		for i, r := range p.Roles {
			if i == len(p.Roles)-1 {
				text = last
			}
			out = append(out, role(r, text))
		}
		return out
	}
	for _, c := range []struct {
		name  string
		p     repoPassage
		roles []repoFile
		want  string
	}{
		{"all alike", read, three("other words\n\n"+read.Opener+" A\nb\n", para), ""},
		{"one word differs", read, three(strings.Replace(para, "\nb", "\nc", 1), para), "I121 z:3"},
		{"a sentence more", read, three(strings.Replace(para, "\nb", "\nb\nc", 1), para), "I121 z:3"},
		{"a line end of two bytes", read, three(strings.Replace(para, "A\n", "A\r\n", 1), para), "I121 z:3"},
		{"a non-ASCII space", read, three(strings.Replace(para, " A", "\u00a0A", 1), para), "I121 z:3"},
		{"a tab", read, three(strings.Replace(para, " A", "\tA", 1), para), "I121 z:3"},
		{"the first differs, the others agree", read, []repoFile{role("x", strings.Replace(para, "A", "B", 1)), role("y", para), role("z", para)}, "I121 x:3"},
		{"no two agree", read, []repoFile{role("x", para), role("y", strings.Replace(para, "A", "B", 1))}, "I121 y:3"},
		{"not carried", read, three("# r\n", para), "I121 z:0"},
		{"empty", read, three("", para), "I121 z:0"},
		{"carried twice", read, three(para+"\n"+read.Opener+" A\nb\n", para), "I121 z:8"},
		{"opened inside a line", read, three("# r\n\nx "+read.Opener+" A\nb\n", para), "I121 z:3"},
		{"opened inside a line in every file", read, three("\nx "+read.Opener, "\nx "+read.Opener), "I121 x:2, I121 y:2, I121 z:2"},
		{"no blank line above", read, three("# r\n"+read.Opener+" A\nb\n", para), "I121 z:2"},
		{"on the first line", read, three(read.Opener+" A\nb\n", para), ""},
		{"in a fence", read, three("   ~~~\n\n"+read.Opener+" A\nb\n\n~~~\n", para), "I121 z:3"},
		{"after a fence", read, three("```\n```\n\n"+read.Opener+" A\nb\n", para), ""},
		{"after a mark too deep for a fence", read, three("    ```\n\n"+read.Opener+" A\nb\n", para), ""},

		{"held to its first and last line", held, three(whole, whole), ""},
		{"every file opens it another way", held, []repoFile{role("x", strings.Replace(whole, " A check", " The check", 1))}, "I121 x:3"},
		{"every file has a sentence more", held, []repoFile{role("x", strings.Replace(whole, held.Final, held.Final+"\nc", 1))}, "I121 x:6"},
		{"every file lost its last line", held, []repoFile{role("x", strings.Replace(whole, held.Final+"\n", "", 1))}, "I121 x:4"},

		{"after the advisor paragraph", chunks, three(chunk, chunk), ""},
		{"not after it", chunks, three("# r\n\nz\n\n"+chunks.Opener+" A\nb\n", chunk), "I123 z:5"},
		{"two blank lines after it", chunks, three(strings.Replace(chunk, "y\n\n", "y\n\n\n", 1), chunk), "I123 z:7"},
		{"first in the file", chunks, three(chunks.Opener+" A\nb\n", chunk), "I123 z:1"},
		{"after it, and it is first", chunks, three(strings.TrimPrefix(chunk, "# r\n\n"), chunk), ""},

		{"the fence passage", fence, of(fence, "x\n\n"+fenced+"y\n", fenced), ""},
		{"its fence is indented", fence, of(fence, strings.Replace(fenced, "$ x", " $ x", 1), fenced), "I108 tea:1"},
		{"its last line is gone", fence, of(fence, strings.Replace(fenced, fence.Last, "x", 1), fenced), "I108 tea:1"},
		{"no file has its last line", fence, of(fence, fence.Opener, fence.Opener), "I108 analyst:1, I108 architect:1, I108 pm:1, I108 sm:1, I108 tea:1"},
		{"every file says more on its first line", fence, of(fence, strings.Replace(fenced, "\n", " Now.\n", 1), strings.Replace(fenced, "\n", " Now.\n", 1)),
			"I108 analyst:1, I108 architect:1, I108 pm:1, I108 sm:1, I108 tea:1"},
		{"a role that does not carry it is not asked", fence, append(of(fence, fenced, fenced), role("dev", "")), ""},
		{"a role file is not there", fence, of(fence, "", fenced)[:4], "I108 tea:0"},

		{"the section", seat, of(seat, "x\n\n"+section+"more\n", section), ""},
		{"its text after a fenced heading differs", seat, of(seat, strings.Replace(section, "\nb", "\nc", 1), section), "I124 tea:1"},
		{"a blank line more at its end", seat, of(seat, strings.Replace(section, "\n## N", "\n\n## N", 1), section), "I124 tea:1"},
		{"it ends the file", seat, of(seat, section[:strings.Index(section, "## Next")], section), ""},
		{"every heading says more", seat, of(seat, strings.Replace(section, "\n", ", always\n", 1), strings.Replace(section, "\n", ", always\n", 1)),
			"I124 architect:1, I124 dev:1, I124 pm:1, I124 tea:1"},
		{"its heading is of another level", seat, of(seat, "#"+section, section), "I124 tea:1"},
		{"a second heading of another wording", seat, of(seat, section+"### "+repoSeatWords+", again\n", section), "I124 tea:11"},
		{"named in prose too", seat, of(seat, section+repoSeatWords+", it writes\n", section), ""},
	} {
		got := repoSaid(repoCarriedAlike(c.p, c.roles))
		if got = strings.NewReplacer(repoRolesDir+"/", "", repoMD, "").Replace(got); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestRepoCopied(t *testing.T) {
	read, fence, seat := repoPassageOf(t, "I121"), repoPassageOf(t, "I108"), repoPassageOf(t, "I124")
	for _, c := range []struct {
		name string
		p    repoPassage
		path string
		data string
		want string
	}{
		{"in its role file", read, repoRolesDir + "/x.md", read.Opener, ""},
		{"in a file below the role files", read, repoRolesDir + "/appendix/x.md", read.Opener, "I121 core/team-roles/appendix/x.md:1"},
		{"in a role directory's other file", read, repoRolesDir + "/x.txt", read.Opener, "I121 core/team-roles/x.txt:1"},
		{"in another file, inside a line, among bytes that are no text", read, "a", "\xff\x00\nx " + read.Opener, "I121 a:2"},
		{"less its last byte", read, "a", read.Opener[:len(read.Opener)-1], ""},
		{"in a role that does not carry it", fence, repoRolesDir + "/dev.md", fence.Opener, "I108 core/team-roles/dev.md:1"},
		{"in one that does", fence, repoRolesDir + "/pm.md", fence.Opener, ""},
		{"a heading of any level", seat, "a", "####\t" + repoSeatWords, "I124 a:1"},
		{"the words in prose", seat, "a", repoSeatWords + " it", ""},
	} {
		if got := repoSaid(repoCopied(c.p, c.path, []byte(c.data))); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestRepoVerdictJoin(t *testing.T) {
	const reviewer, qa = "## Verdict\nGOOD | NO_GOOD\n", "## Verdict\nPASS | NO_GOOD\n"
	const cr, q = "- **Code-review verdict values (`c`)** — `GOOD` passes; `NO_GOOD` fails.\n", "- **QA verdict values (`q`)** — `PASS` passes, `NO_GOOD` fails, see `## Verdict`.\n"
	const head = "## Checks\n### 1. Cycle?\n<!-- CHECK_LOADED: 1 -->\n"
	for _, c := range []struct{ name, gate, reviewer, qa, want string }{
		{"both agree", head + cr + q + "IN_ENUM and NO_GOOD and FAIL and X-ray and [A-Za-z]\n### 2. Next\nNOT-IT\n", reviewer, qa, ""},
		{"no Check 1", "### 11. x\n" + cr + q, reviewer, qa, "I112 steps/gate-validation.md:0"},
		{"the review role gives none", head + cr + q, "## Verdict\nGOOD\n", qa, "I112 core/team-roles/code-reviewer.md:0"},
		{"the QA role has no heading", head + cr + q, reviewer, "PASS | NO_GOOD\n", "I112 core/team-roles/qa.md:0"},
		{"a verdict no bullet names", head + strings.Replace(cr, "`NO_GOOD`", "it", 1) + q, reviewer, qa, "I112 steps/gate-validation.md:4"},
		{"a verdict of the other role", head + strings.Replace(cr, "`GOOD`", "`GOOD` and `PASS`", 1) + q, reviewer, qa, "I112 steps/gate-validation.md:4"},
		{"a word between two spans", head + strings.Replace(cr, "`GOOD`", "`GOOD`OR`GOOD`", 1) + q, reviewer, qa, ""},
		{"no bullet", head + cr, reviewer, qa, "I112 steps/gate-validation.md:2"},
		{"a bullet twice", head + cr + q + q, reviewer, qa, "I112 steps/gate-validation.md:6"},
		{"a bullet quoted inside a line", head + cr + q + "x " + q, reviewer, qa, ""},
		{"a word of no set", head + cr + q + "x\nwhat still read CHANGES-REQUESTED\n", reviewer, qa, "I112 steps/gate-validation.md:7"},
		{"a word of no set against a non-ASCII letter", head + cr + q + "éNOT-IT", reviewer, qa, "I112 steps/gate-validation.md:6"},
		{"under a heading of a lower level", head + cr + q + "#### Sub\nNOT-IT", reviewer, qa, "I112 steps/gate-validation.md:7"},
		{"in a comment line", head + cr + q + "  <!-- NOT-IT -->\n", reviewer, qa, ""},
	} {
		if got := repoSaid(repoVerdictJoin(c.gate, c.reviewer, c.qa, []string{"IN_ENUM", "low"})); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestRepoClassJoin(t *testing.T) {
	const own = "Class: CODE | TEST | PAPER\n"
	for _, c := range []struct {
		name, reviewer, qa string
		route              []string
		want               string
	}{
		{"alike in any order", own, "Class: PAPER | CODE | TEST\n", []string{"PAPER"}, ""},
		{"the owner gives none", "Class: CODE\n", own, []string{"PAPER"}, "I129 core/team-roles/code-reviewer.md:0"},
		{"QA lacks one", own, "Class: CODE | TEST\n", []string{"PAPER"}, "I129 core/team-roles/qa.md:0"},
		{"QA adds one", own, "Class: CODE | TEST | PAPER | X\n", []string{"PAPER"}, "I129 core/team-roles/qa.md:0"},
		{"QA gives none", own, "", []string{"PAPER"}, "I129 core/team-roles/qa.md:0"},
		{"a route class nobody gives", own, own, []string{"PAPER", "BOOKS"}, "I129 " + repoRouteFile + ":0"},
		{"no route class", own, own, nil, "I129 " + repoRouteFile + ":0"},
	} {
		if got := repoSaid(repoClassJoin(c.reviewer, c.qa, c.route)); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestRepoCycleScope(t *testing.T) {
	const both = "Adversarial review\ndispatch, then\u00a0Adversarial repair dispatch\n"
	gate := func(names string) string {
		return "### 24. Cycle\n\n**Scope.** x `other`\nThose steps are:\n" + names + "\n\n`later`\n### 25. x\nThose steps are: `later`\n"
	}
	step := func(n, text string) repoFile { return repoFile{repoStepsDir + "/" + n + repoMD, text} }
	steps := []repoFile{step("_proc", both), step("a", both), step("b-c", both), step("d", "Adversarial repair dispatch")}
	for _, c := range []struct {
		name, gate string
		steps      []repoFile
		want       string
	}{
		{"one set", gate("`a`, `b-c` (its `light` path)"), steps, ""},
		{"a step out of scope", gate("`a`"), steps, "I11 steps/b-c.md:0"},
		{"a scope name that reviews nothing", gate("`a`, `b-c`, `d`"), steps, "I11 steps/gate-validation.md:3"},
		{"a scope name that is no step", gate("`a`, `b-c`, `gone`"), steps, "I11 steps/gate-validation.md:3"},
		{"no repair", gate("`a`, `b-c`, `d`"), append(steps[:3:3], step("d", "Adversarial review dispatch")), "I11 steps/d.md:0"},
		{"the review named twice, no repair", gate("`a`, `b-c`, `d`"), append(steps[:3:3], step("d", "Adversarial review dispatch\n\nAdversarial review dispatch")), "I11 steps/d.md:0"},
		{"the repair in another paragraph", gate("`a`, `b-c`, `d`"), append(steps[:3:3], step("d", "Adversarial repair dispatch\n\nAdversarial review dispatch\n\nx")), ""},
		{"a second scope sentence does not count", gate("`a`\n\nThose steps are: `b-c`"), steps, "I11 steps/b-c.md:0"},
		{"no Check 24", "### 2. x\nThose steps are: `a`, `b-c`\n", steps, "I11 steps/a.md:0, I11 steps/b-c.md:0"},
	} {
		got, err := repoCycleScope(c.gate, c.steps, []string{"light"})
		if err != nil || repoSaid(got) != c.want {
			t.Errorf("%s: %q %v, want %q", c.name, repoSaid(got), err, c.want)
		}
	}
	if _, err := repoCycleScope(gate("`a`"), []repoFile{step("_proc", both), step("d", "")}, nil); err == nil {
		t.Error("no review at all was judged")
	}
}

func TestRepoSkillPins(t *testing.T) {
	const pin = " run it --require-skill"
	gate := func(arms string) string {
		return "### 17. Provenance\n" + arms + "### 18. x\n- **B (a):** --require-skill bmad-late\n"
	}
	step := func(n, text string) repoFile { return repoFile{repoStepsDir + "/" + n + repoMD, text} }
	steps := []repoFile{step("re-make", "not bmad-newer, run `/bmad-new`."), step("make", ""), step("other", "bmad-newer, my-bmad-new"), step("fourth", "bmad-old")}
	for _, c := range []struct{ name, arms, want string }{
		{"the step names it", "- **G (re-make phase):**" + pin + "\n  `bmad-new`.\n", ""},
		{"over a tab and a CRLF", "- **G (re-make):**" + pin + "\t\r\n bmad-new\r\n", ""},
		{"it names the new name", "- **G (re-make):**" + pin + " bmad-old`\n", ""},
		{"it names neither", "x\n- **G (re-make):**\n" + pin + " bmad-alt\n", "I32 steps/gate-validation.md:3"},
		{"it names a longer one", "- **G (other):**" + pin + " bmad-new\n", "I32 steps/gate-validation.md:2"},
		{"the first of two is wrong", "- **G (re-make):**" + pin + " bmad-alt" + pin + " bmad-new\n", "I32 steps/gate-validation.md:2"},
		{"one wrong skill twice", "- **G (re-make):**" + pin + " bmad-alt" + pin + " bmad-alt\n", "I32 steps/gate-validation.md:2"},
		{"the step names the old name of another", "- **G (fourth):**" + pin + " bmad-alt\n", "I32 steps/gate-validation.md:2"},
		{"no step is named", "- **G:**" + pin + " bmad-new\n", "I32 steps/gate-validation.md:2"},
		{"a skill of ours is not asked", "- **G (make):**" + pin + " ai-dlc-x\n- **H (re-make):**" + pin + " bmad-new\n", ""},
	} {
		got, err := repoSkillPins(gate(c.arms), steps, map[string]string{"bmad-old": "bmad-new", "bmad-alt": "bmad-else"})
		if err != nil || repoSaid(got) != c.want {
			t.Errorf("%s: %q %v, want %q", c.name, repoSaid(got), err, c.want)
		}
	}
	if got, err := repoSkillPins(gate("- **G (re-make):**"+pin+" bmad-new\n"), []repoFile{step("re-make", "bmad-old")}, map[string]string{"bmad-old": "bmad-new"}); err != nil || len(got) != 0 {
		t.Errorf("the step names the old name: %v %v", got, err)
	}
	if _, err := repoSkillPins(gate("- **G (make):** ai-dlc-x\n"), steps, nil); err == nil {
		t.Error("no pin was judged")
	}
	if m, err := repoRenamed(`{"superseded_skills": {"$comment": ["x"], "a": "b"}}`); err != nil || len(m) != 1 || m["a"] != "b" {
		t.Errorf("%v %v", m, err)
	}
	if _, err := repoRenamed("{"); err == nil {
		t.Error("a schema that does not parse was read")
	}
}

// repoGoodTree is a tree in which every rule of this part finds nothing.
func repoGoodTree(t *testing.T, made base.World) base.World {
	t.Helper()
	w := repoFolder(t, made)
	const table = "| Intensity | Trigger |\n|---|---|\n| `full` | a |\n| `light` | b |\n"
	const revise = "revised upward: to `full`\n"
	put(t, w, repoSkillFile, "### Rule 1 -- a\n"+table+"\n### Rule 2 -- b\nREAD AND FOLLOW `rule-bodies/rule-8.md`\n**Carrier:** `Check 1`\n")
	put(t, w, repoRule8File, table+"\n"+revise)
	put(t, w, repoMapFile, "checks:\n  - id: 1\n")
	put(t, w, repoProcFile, "## Repair\n")
	put(t, w, repoRevisers()[1], revise+"`_gate-procedures.md` \"Repair\"\n")
	put(t, w, repoRevisers()[2], revise+"Adversarial review dispatch, Adversarial repair dispatch, bmad-x\n")
	put(t, w, repoGateFile, "### 1. C\n- **Code-review verdict values (** `A` `B`\n- **QA verdict values (** `A` `C`\n### 17. P\n- **G (stories-test-strategy)** --require-skill bmad-x\n"+
		"### 24. S\nThose steps are: `stories-test-strategy`\n")
	put(t, w, repoProvSchema, `{"superseded_skills": {}, "x": {"enum": ["a"]}}`)
	put(t, w, "CLAUDE"+repoMD, "")
	put(t, w, repoRolesDir+"/appendix/x"+repoMD, "")

	for _, r := range []string{"analyst", "architect", "code-reviewer", "dev", "pm", "qa", "sm", "tea"} {
		text := "Class: CODE | EVIDENCE | BOOKKEEPING\n\n## Verdict\n\n" + map[string]string{"code-reviewer": "A | B", "qa": "A | C"}[r] + "\n"
		for _, p := range repoPassages() {
			if repoIsRole(repoRolesDir+"/"+r+repoMD) && len(repoCopied(p, repoRolesDir+"/"+r+repoMD, []byte(p.Opener))) == 0 {
				text += "\n" + max(p.First, p.Opener) + "\n" + p.Last + p.Final + "\n"
			}
		}
		put(t, w, repoRolesDir+"/"+r+repoMD, strings.ReplaceAll(text, "\n\n\n", "\n\n"))
	}
	return w
}

func TestRepoMapRulesA(t *testing.T) {
	basetest.Alone(t)
	made, _ := basetest.World(t)
	was := repoSeamC5
	t.Cleanup(func() { repoSeamC5 = was })
	repoSeamC5 = func() repoCut { return repoCut{Window: 4, Divisor: 4} }
	stamps := repoStamps
	t.Cleanup(func() { repoStamps = stamps })
	repoStamps = nil
	judge := func(w base.World, id string) (string, error) {
		for _, r := range repoMapRulesA() {
			if r.IDs[0] == id {
				got, err := r.Judge(newRepoTree(w))
				return repoSaid(got), err
			}
		}
		t.Fatalf("no rule of %s", id)
		return "", nil
	}
	w := repoGoodTree(t, made)
	for _, r := range repoMapRulesA() {
		if got, err := judge(w, r.IDs[0]); got != "" || err != nil {
			t.Errorf("%v on a good tree: %q %v", r.IDs, got, err)
		}
	}
	// Each file a rule rests on: gone, or no text, the rule cannot judge.
	for id, files := range map[string][]string{
		"I89":  {repoProcFile, repoSkillFile + "!"},
		"I130": {repoSkillFile, repoRule8File + "!"},
		"I131": {repoSkillFile, repoRule8File, repoRevisers()[1] + "!"},
		"I79":  {repoSkillFile, repoMapFile},
		"I108": {"CLAUDE" + repoMD, repoRolesDir + "/qa" + repoMD + "!"},
		"I112": {repoGateFile, repoReviewerFile, repoQAFile, repoProvSchema},
		"I129": {repoReviewerFile, repoQAFile},
		"I11":  {repoGateFile, repoSkillFile, repoRevisers()[1] + "!"},
		"I32":  {repoGateFile, repoProvSchema, repoRevisers()[1] + "!"},
	} {
		for _, f := range files {
			f, textOnly := strings.CutSuffix(f, "!")
			w := repoGoodTree(t, made)
			if !textOnly {
				if err := os.Remove(filepath.Join(w.Root, f)); err != nil {
					t.Fatal(err)
				}
				if _, err := judge(w, id); err == nil {
					t.Errorf("%s without %s was judged", id, f)
				}
			}
			if f == "CLAUDE"+repoMD {
				continue
			}
			for _, bytes := range []string{"a\x00", "\xff"} {
				put(t, w, f, bytes)
				if _, err := judge(w, id); err == nil {
					t.Errorf("%s with %s of %q was judged", id, f, bytes)
				}
			}
		}
	}
	// A corpus that holds nothing.
	for id, dir := range map[string]string{"I130": repoBodiesDir, "I131": repoStepsDir, "I11": repoStepsDir, "I108": repoRolesDir} {
		w := repoGoodTree(t, made)
		if err := os.RemoveAll(filepath.Join(w.Root, dir)); err != nil {
			t.Fatal(err)
		}
		if _, err := judge(w, id); err == nil {
			t.Errorf("%s with nothing under %s was judged", id, dir)
		}
	}
	for path, text := range map[string]string{
		"core/x": repoAdvisorOpener, "scripts/x": repoAdvisorOpener, "templates/x": repoAdvisorOpener, "patterns/x": repoAdvisorOpener,
		".claude/rules/x": repoAdvisorOpener, "CLAUDE" + repoMD: repoAdvisorOpener,
	} {
		w := repoGoodTree(t, made)
		put(t, w, path, "\xff\n"+text)
		if got, err := judge(w, "I108"); err != nil || got != "I122 "+path+":2" {
			t.Errorf("a copy in %s: %q %v", path, got, err)
		}
	}
	w = repoGoodTree(t, made)
	put(t, w, repoProcFile, "## Repair\n## Own\n`_gate-procedures.md` \"Own\"\n")
	if got, err := judge(w, "I89"); err != nil || got != "I89 steps/_gate-procedures.md:2" {
		t.Errorf("a procedure that only its own file cites: %q %v", got, err)
	}
	put(t, w, "core/schemas/y.json", "{")
	if _, err := judge(w, "I112"); err == nil {
		t.Error("a schema that does not parse was passed over")
	}
	put(t, w, "core/schemas/y.json", `{"enum": [[]]}`)
	if _, err := judge(w, "I112"); err == nil {
		t.Error("an enum that cannot be read was passed over")
	}
	put(t, w, "core/schemas/y.json", `{"enum": ["IN_ENUM"]}`)
	put(t, w, repoGateFile, "### 1. C\n- **Code-review verdict values (** `A` `B`\n- **QA verdict values (** `A` `C`\nIN_ENUM\n")
	if got, err := judge(w, "I112"); got != "" || err != nil {
		t.Errorf("a word of a schema's enum: %q %v", got, err)
	}
}

// The recorded stamps are taken over the bytes that repoRuleText cuts.
func TestRepoStampsShape(t *testing.T) {
	for n, s := range repoStamps {
		if len(s.Body) != 64 || len(s.Carrier) != 64 || n == "" {
			t.Errorf("Rule %s: %v", n, s)
		}
	}
}
