package release

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// repoSaid is the findings as `<id> <path>:<line>`, sorted.
func repoSaid(found []base.Finding) string {
	var out []string
	for _, f := range found {
		out = append(out, fmt.Sprintf("%s %s:%d", f.Rule, strings.TrimPrefix(f.Path, repoSkillDir+"/"), f.Line))
	}
	slices.Sort(out)
	return strings.Join(out, ", ")
}

func TestRepoProcedures(t *testing.T) {
	const file = "`_gate-procedures" + repoMD + "`"
	heads := "# t\n\n## Repair dispatch (referenced by steps)\n### Sub\n"
	good := "READ AND FOLLOW " + file + ",\n\"Repair dispatch\".\n"
	for _, c := range []struct{ name, heads, text, want string }{
		{"quoted, over a line end", heads, good, ""},
		{"bold", heads, file + " **Repair dispatch**", ""},
		{"in italics after a section sign", heads, file + " § *Repair dispatch*", ""},
		{"escaped quotes after a dash", heads, file + ` — \"Repair dispatch\"`, ""},
		{"the name first", heads, "the **Repair dispatch** sub-routine (" + file + ")", ""},
		{"a non-ASCII space between", heads, file + "\u00a0\"Repair dispatch\"", ""},
		{"a tab and a CRLF between", heads, file + ",\t\r\n\"Repair dispatch\"\r\n", ""},
		{"many marks between", heads, good + "\n" + file + " , . , . , . \"Repairs\"", "I89 p:4"},
		{"six marks between", heads, file + " — , ,\"Repair dispatch\"", ""},
		{"seven marks between", heads, file + " — , , \"Repair dispatch\"", "I89 steps/_gate-procedures.md:3"},
		{"another name", heads, good + "\n\nx\n" + file + ", \"Repair despatch\"", "I89 p:6"},
		{"another name first", heads, good + "\n**Repairs** sub-routines (" + file + ")", "I89 p:4"},
		{"a letter that only looks the same", heads, good + "\n" + file + " \"R\u0435pair dispatch\"", "I89 p:4"},
		{"a `### ` heading is no procedure", heads, good + "\n" + file + " \"Sub-part\"", "I89 p:4"},
		{"words between are no citation", heads, good + "\n" + file + " when it says **Repairs**", ""},
		{"the name in the next paragraph", heads, good + "\n" + file + "\n\n**Repairs** are", "I89 p:4"},
		{"a heading nobody cites", heads + "## Other\n", good, "I89 steps/_gate-procedures.md:5"},
		{"no citation at all", heads, "none", "I89 steps/_gate-procedures.md:3"},
	} {
		got, err := repoProcedures(c.heads, []repoFile{{"p", c.text}})
		if err != nil || repoSaid(got) != c.want {
			t.Errorf("%s: %q %v, want %q", c.name, repoSaid(got), err, c.want)
		}
	}
	if _, err := repoProcedures("# t\n### x\n", nil); err == nil {
		t.Error("a file with no procedure was judged")
	}
}

func TestRepoBodyPointers(t *testing.T) {
	point := func(n string) string { return "READ AND FOLLOW `rule-bodies/rule-" + n + ".md`.\n" }
	bodies := []repoFile{{repoBodiesDir + "/rule-1.md", ""}, {repoBodiesDir + "/rule-12.md", ""}}
	for _, c := range []struct{ name, skill, want string }{
		{"each once", point("1") + point("12"), ""},
		{"one twice", point("1") + point("12") + point("1"), "I130 rule-bodies/rule-1.md:0"},
		{"one never", point("12") + "see `rule-bodies/rule-1.md`", "I130 rule-bodies/rule-1.md:0"},
		{"none", "", "I130 rule-bodies/rule-1.md:0, I130 rule-bodies/rule-12.md:0"},
	} {
		if got := repoSaid(repoBodyPointers(c.skill, bodies)); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestRepoIntensities(t *testing.T) {
	const table = "| Intensity | Trigger | Minimum |\n|---|---|---|\n| `full` | a | Party Mode |\n| `mid-way` | b | Adversarial Review |\n| `light` | c | x |\n"
	const revise = "It MUST be revised\nupward: to `full` when so, otherwise to `light`.\n"
	const skill = "# s\n\n" + table
	const rule8 = table + "\n" + revise
	carriers := func(step, other string) []repoFile {
		return []repoFile{{repoRevisers()[1], revise + "\n" + step}, {repoRevisers()[2], revise}, {repoStepsDir + "/x.md", other}}
	}
	ok := carriers("", "")
	for _, c := range []struct {
		name, skill, rule8 string
		others             []repoFile
		want               string
	}{
		{"all agree", skill, rule8, ok, ""},
		{"no table in the skill", "# s\n", rule8, ok, "I80 SKILL.md:0"},
		{"one name in the table", "| Intensity | Trigger |\n| `full` | a |\n", rule8, ok, "I80 SKILL.md:0"},
		{"no table in the copy", skill, revise, ok, "I131 rule-bodies/rule-8.md:0"},
		{"one byte differs", skill, strings.Replace(rule8, "| c |", "| c  |", 1), ok, "I131 rule-bodies/rule-8.md:0"},
		{"the copy lacks the last row", skill, strings.Replace(rule8, "| `light` | c | x |\n", "", 1), ok, "I131 rule-bodies/rule-8.md:0"},
		{"the copy has line ends of two bytes", skill, strings.ReplaceAll(table, "\n", "\r\n") + "\n" + revise, ok, "I131 rule-bodies/rule-8.md:0"},
		{"a second table in the copy", skill, rule8 + "\n| Intensity | Trigger |\n", ok, "I131 rule-bodies/rule-8.md:10"},
		{"two rows after the copy", skill, rule8 + "\n| `full` | z |\n| `light` | z |\n", ok, "I131 rule-bodies/rule-8.md:10"},
		{"a row before the skill's table", "| `full` | z |\n\n" + skill, rule8, ok, "I131 SKILL.md:1"},
		{"a row that says more in its first cell", skill, rule8 + "\n| `full` (x) | z |\n", ok, "I131 rule-bodies/rule-8.md:10"},
		{"a row of a longer name", skill, rule8 + "\n| `fuller` | z |\n", ok, ""},
		{"another table after both", skill + "\n| `lens` | z |\n", rule8 + "\n| `lens` | z |\n", ok, ""},

		{"a whole list", skill, rule8, carriers("", "one of (`full` | mid-way |\n light)"), ""},
		{"a list without one", skill, rule8, carriers("", "x\n\none of full | light"), "I80 steps/x.md:3"},
		{"a list with one more", skill, rule8, carriers("", "full | mid-way | light | heavy"), "I80 steps/x.md:1"},
		{"a list over two runs", skill, rule8, carriers("", "full | mid-way, or light | full"), ""},
		{"a non-ASCII space beside the bar", skill, rule8, carriers("", "full\u00a0|\u2003light"), "I80 steps/x.md:1"},
		{"a line with a non-ASCII space alone parts two lists", skill, rule8, carriers("", "full | mid-way\n\u00a0\nlight | full"), "I80 steps/x.md:1, I80 steps/x.md:3"},
		{"one name among others", skill, rule8, carriers("", "full | partial"), ""},
		{"one name", skill, rule8, carriers("", "under `full` it runs"), ""},
		{"every bullet", skill, rule8, carriers("", "- `full` a\n- `mid-way` b\n- `light` c\n"), ""},
		{"two bullets", skill, rule8, carriers("", "- `full` a\n-\t`light` c\n"), "I80 steps/x.md:1"},
		{"one bullet twice", skill, rule8, carriers("", "- `full` a\n- `full` c\n- `other` d\n"), ""},
		{"a list in a rule body", skill, rule8, append(carriers("", ""), repoFile{repoBodiesDir + "/rule-9.md", "full | light"}), "I80 rule-bodies/rule-9.md:1"},
		{"a table's cells are no list", skill, rule8, carriers("", "| full | light |"), ""},

		{"revised to a name that is no row", skill, rule8, carriers("revised upward: to `heavy`", ""), "I80 steps/route-fresh-start.md:4"},
		{"to a name in no such sentence", skill, rule8, carriers("set it to `heavy`", ""), ""},
		{"a file lost the sentence", skill, table, ok, "I80 rule-bodies/rule-8.md:0"},
		{"the sentence names nothing", skill, table + "\nrevised upward: to the next", ok, "I80 rule-bodies/rule-8.md:0"},

		{"a minimum in prose", skill, rule8, carriers("", "x\n`full` runs Party Mode"), "I19 steps/x.md:2"},
		{"a minimum in a table cell", skill, rule8, carriers("", "| x | under `light` an Adversarial Review |"), "I19 steps/x.md:1"},
		{"a row in a step", skill, rule8, carriers("", "| `light` | x |"), "I19 steps/x.md:1"},
		{"a minimum in the skill's prose", skill + "\n`mid-way` needs Advanced Elicitation\n", rule8, ok, "I19 SKILL.md:9"},
		{"the evaluation stands first", skill, rule8, carriers("", "Party Mode under `full`"), ""},
		{"the evaluation stands in the next cell", skill, rule8, carriers("", "| x `full` | Party Mode |"), ""},
		{"another name", skill, rule8, carriers("", "`fuller` runs Party Mode"), ""},
	} {
		if got := repoSaid(repoIntensities(c.skill, c.rule8, c.others)); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// repoCutSkill has one rule above a cut of 20 bytes; the heading of the next ends past it.
func repoCutSkill(body string) string { return "### Rule 1 -- a\nb\n\n### Rule 2 -- c\n" + body }

func TestRepoRulesBelow(t *testing.T) {
	const head = "### Rule 1 -- a\n"
	for _, c := range []struct {
		name string
		cut  int
		err  bool
	}{
		{"the heading ends at the cut", len(head), false},
		{"one byte short", len(head) - 1, true},
		{"every rule is above", 1000, true},
		{"no cut", 0, true},
	} {
		if got, err := repoRulesBelow(repoCutSkill(""), c.cut); (err != nil) != c.err || err == nil && len(got) != 1 {
			t.Errorf("%s: %v %v", c.name, got, err)
		}
	}
	if _, err := repoRulesBelow("## x\n### Rule\n### Rule x\n", 5); err == nil {
		t.Error("a skill with no rule was judged")
	}
	got, err := repoRulesBelow(repoCutSkill("x\n**Carrier:** `p` (y)\n```\n## no end\n**Carrier:** no\n```\nz\n### Rule of thumb\n### Rule \n## End\nw\n### Rule 3 -- d\n**Carrier:** q\n**Carrier:** r\n"), 20)
	if err != nil || len(got) != 2 {
		t.Fatalf("%v %v", got, err)
	}
	if r := got[0]; r.Number != "2" || r.Line != 4 || strings.Join(r.Body, ",") != "x,```,## no end,**Carrier:** no,```,z,### Rule of thumb,### Rule " || strings.Join(r.Carriers, ",") != "`p` (y)" {
		t.Errorf("%+v", r)
	}
	if r := got[1]; r.Number != "3" || strings.Join(r.Carriers, ",") != "q,r" || r.Body != nil {
		t.Errorf("%+v", r)
	}
	// Bytes are counted, not letters: the heading of Rule 1 ends at byte 18.
	if _, err := repoRulesBelow("### Rule 1 -- é\n\n### Rule 2\n", 16); err == nil {
		t.Error("letters were counted")
	}
}

// carrierGoDir stands apart from the programs' names, so no line here reads as a command that is run.
const carrierGoDir = "scripts/ai-dlc/" + "go/"

func TestRepoCarriers(t *testing.T) {
	ours := map[string]string{"scripts/ai-dlc/a": "core/scripts/a", ".claude/rules/r.md": "core/rules/r.md", carrierGoDir + "ai-dlc-push": "core/scripts/go/ai-dlc-push"}
	const mapText = "checks:\n  - id: \"2\"\n  - id: 14a\n    text: Check 9\n"
	for _, c := range []struct{ name, says, path, want string }{
		{"a file", "**Carrier:** `scripts/ai-dlc/a` -- x\n", "core/scripts/a", ""},
		{"a file with no backticks", "**Carrier:** scripts/ai-dlc/a\r\n", "core/scripts/a", ""},
		{"a rule file", "**Carrier:** `.claude/rules/r.md`", "core/rules/r.md", ""},
		{"a program and its verb", "**Carrier:** `" + carrierGoDir + "ai-dlc-push check b` -- x `c`", "core/scripts/go/ai-dlc-push", ""},
		{"a verb of a program that is not there", "**Carrier:** `" + carrierGoDir + "ai-dlc-pull check a`", "", "I79 SKILL.md:4"},
		{"a verb before the program", "**Carrier:** `check " + carrierGoDir + "ai-dlc-push`", "", "I79 SKILL.md:4"},
		{"a program and words with no backticks", "**Carrier:** " + carrierGoDir + "ai-dlc-push check `b` c", "", "I79 SKILL.md:4"},
		{"a program and its verb with one backtick", "**Carrier:** `" + carrierGoDir + "ai-dlc-push check b", "", "I79 SKILL.md:4"},
		{"a rule file and words", "**Carrier:** `.claude/rules/r.md or nothing`", "", "I79 SKILL.md:4"},
		{"a script and words", "**Carrier:** `scripts/ai-dlc/a is gone`", "", "I79 SKILL.md:4"},
		{"a check", "**Carrier:** `Check 2` -- x", "", ""},
		{"a check with a letter", "**Carrier:** Check 14a", "", ""},
		{"none, and why", "**Carrier:** none -- nothing sees it", "", ""},
		{"no carrier", "x", "", "I79 SKILL.md:4"},
		{"a carrier inside a fence", "```\n**Carrier:** `Check 2`\n```", "", "I79 SKILL.md:4"},
		{"two carriers", "**Carrier:** `Check 2`\n**Carrier:** `Check 2`", "", "I79 SKILL.md:4"},
		{"a carrier in a fence beside one outside", "**Carrier:** `Check 2`\n```\n**Carrier:** `Check 2`\n```", "", "I79 SKILL.md:4"},
		{"a rule that stands twice", "**Carrier:** `Check 2`\n### Rule 2 -- d\n**Carrier:** `Check 2`", "", "I79 SKILL.md:6"},
		{"the number of a rule above the cut", "**Carrier:** `Check 2`\n### Rule 1 -- d\n**Carrier:** `Check 2`", "", "I79 SKILL.md:6"},
		{"an empty carrier", "**Carrier:** ``", "", "I79 SKILL.md:4"},
		{"none", "**Carrier:** none", "", "I79 SKILL.md:4"},
		{"none with a dash", "**Carrier:** none -- ", "", "I79 SKILL.md:4"},
		{"none with a dash and a non-ASCII space", "**Carrier:** none --\u00a0", "", "I79 SKILL.md:4"},
		{"none with no dash", "**Carrier:** none, nothing sees it", "", "I79 SKILL.md:4"},
		{"a check of no row", "**Carrier:** `Check 9`", "", "I79 SKILL.md:4"},
		{"a check by a pattern", "**Carrier:** `Check .`", "", "I79 SKILL.md:4"},
		{"a file that is not there", "**Carrier:** `scripts/ai-dlc/b`", "", "I79 SKILL.md:4"},
		{"a path from this repository's root", "**Carrier:** `core/scripts/a`", "", "I79 SKILL.md:4"},
	} {
		rules, err := repoRulesBelow(repoCutSkill(c.says), 20)
		if err != nil {
			t.Fatal(err)
		}
		files, found := repoCarriers(rules, mapText, ours)
		path := ""
		for _, f := range files {
			path += f.Path
		}
		if path != c.path || repoSaid(found) != c.want {
			t.Errorf("%s: %q %q, want %q %q", c.name, path, repoSaid(found), c.path, c.want)
		}
	}
}

func TestRepoStamps(t *testing.T) {
	basetest.Alone(t)
	w, _ := basetest.World(t)
	was := repoSeamC5
	t.Cleanup(func() { repoSeamC5 = was })
	repoSeamC5 = func() repoCut { return repoCut{Window: 5, Divisor: 4} }
	const carrier, own = "core/rules/r.md", repoBodiesDir + "/rule-2.md"
	rule := func(body string) string {
		return repoCutSkill(body + "\n**Carrier:** `.claude/rules/r.md`\n\n")
	}
	put(t, w, repoMapFile, "checks:\n")
	hash := func(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
	// The hashed text: the rule's lines less its heading and its carrier line, then the rule body.
	record := func(n string) map[string]repoStamp {
		return map[string]repoStamp{n: {hash("x\nq\ny\n"), hash("c\xff\x00\n")}}
	}
	for _, c := range []struct {
		name, body, own, carrier, number, want, says string
	}{
		{"neither moved", "x", "q\ny\n", "c\xff\x00\n", "2", "", ""},
		{"line ends after the last line do not count", "x", "q\ny\n\n", "c\xff\x00\n", "2", "", ""},
		{"the rule's lines moved", "z", "q\ny\n", "c\xff\x00\n", "2", "I79 SKILL.md:4", "the rule's text has moved since it was recorded, and the carrier has not"},
		{"the rule body moved", "x", "q\nz\n", "c\xff\x00\n", "2", "I79 SKILL.md:4", "the rule's text has moved since it was recorded, and the carrier has not"},
		{"the carrier moved", "x", "q\ny\n", "c\n", "2", "I79 SKILL.md:4", "the carrier has moved since it was recorded, and the rule's text has not: read one against the other, then record \"2\": {\"" + hash("x\nq\ny\n") + "\", \"" + hash("c\n") + "\"}"},
		{"both moved", "z", "q\ny\n", "c\n", "2", "I79 SKILL.md:4", "have both moved"},
		{"a rule with no stamp, and a stamp with no rule", "x", "q\ny\n", "c\xff\x00\n", "7", "I79 SKILL.md:0, I79 SKILL.md:4", "no recorded stamp"},
	} {
		put(t, w, repoSkillFile, rule(c.body))
		put(t, w, own, c.own)
		put(t, w, carrier, c.carrier)
		got, err := repoJudgeCarriers(newRepoTree(w), record(c.number))
		if err != nil || repoSaid(got) != c.want || c.says != "" && !strings.Contains(got[0].Text, c.says) {
			t.Errorf("%s: %v %v", c.name, got, err)
		}
	}
	put(t, w, repoSkillFile, repoCutSkill("**Carrier:** `"+carrierGoDir+"ai-dlc check locked-anchor`\n"))
	put(t, w, "core/scripts/go/ai-dlc", "")
	if got, err := repoJudgeCarriers(newRepoTree(w), record("2")); err != nil || repoSaid(got) != "I79 SKILL.md:0" {
		t.Errorf("a carrier that is no rule file needs no stamp, and its stamp is stale: %v %v", got, err)
	}
	if r := (repoSkillRule{Body: []string{"a", ""}}); repoRuleText(r, "") != "a\n" {
		t.Errorf("%q", repoRuleText(r, ""))
	}
	put(t, w, repoSkillFile, rule("x"))
	put(t, w, own, "\xff")
	if _, err := repoJudgeCarriers(newRepoTree(w), nil); err == nil {
		t.Error("a rule body that is no text was judged")
	}
	if c := was(); c.Window*c.Divisor != 20000 {
		t.Errorf("the cut is %+v", c)
	}
}
