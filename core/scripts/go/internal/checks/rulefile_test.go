package checks

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// rulefileLinesOf is the lines a scan flags in a text, "3 7".
func rulefileLinesOf(c rulefileClass) string {
	var out []string
	for _, h := range c.Hits {
		out = append(out, fmt.Sprint(h.Line))
	}
	return strings.Join(out, " ")
}

func rulefileOne(text string) []rulefileFile {
	return []rulefileFile{rulefileParse("a.md", []byte(text))}
}

func TestRulefileHistory(t *testing.T) {
	for _, s := range []string{ // history: the last line is flagged
		"The step used to say nothing here, and the silence is the defect.",
		"Where the blocks used to sit, write a pointer.",
		"This paragraph used to read \"pass theirs as the base\".",
		"**The one benign difference that**\nused to exist here is gone.",
		"  that used to collide with it now sit under it",
		"This is not a gate. The step used to stop here.",
		"this is a normal sentence.\n`a program` used to run six checks.",
		"  operation MUST be an absolute reading against an\n`a program` used to run six checks.",
		"Where a per-sprint block used to sit, write a pointer.",
		"it did not deadlock \u2014 a failed push used to",
		"Write the pointer where\na block used to sit here.",
		"Before 0.9, a failed push used to commit locally.",
		"(a failed push used to commit locally)",
		"A step used to say nothing.",
		"Pushes are slow \u2013 a failed push used to commit locally.",
		"Back then an agent used to skip it.",
		"A step used to fail when the store has entries.",
		"The \u017ftep U\u017fED TO say nothing.",
		"The step used to\u00a0say nothing.",
	} {
		lines := strings.Count(s, "\n") + 1
		if got := rulefileLinesOf(rulefileShapes(rulefileOne(s))[0]); got != fmt.Sprint(lines) {
			t.Errorf("%q: flagged %q", s, got)
		}
	}
	for _, s := range []string{ // purpose, or words that are not a habit
		"A health signal used to\nclear the operation MUST be an absolute reading",
		"The check MUST NOT be\nused to satisfy a per-element AC.",
		"e.g. a TEL-denominated total\nused to validate a USD total",
		"The nonce is not used to reconcile anything.",
		"Where it fails, a health signal used to clear the operation MUST be absolute.",
		"Where a probe is used to validate a total, read it twice.",
		"Use\na token used to identify the run.",
		"The hook reads a variable used to override the root.",
		"Pass a token, e.g. a variable used to override the root.",
		"A script used to seed the store won't move.",
		"Set ROOT (a variable used to locate the tree).",
		"Pass **a flag** used to select the root.",
		"A Flag Used To Select The Root.",
		"The reason is Rule 27.",
		"The phrase `the step used to` is quoted.",
		"It is unused to date.",
		"It was \u00e9used to nothing.",
	} {
		if got := rulefileLinesOf(rulefileShapes(rulefileOne(s))[0]); got != "" {
			t.Errorf("%q: flagged %q", s, got)
		}
	}
}

func TestRulefileScans(t *testing.T) {
	const style = "# Rule authoring\n\n**Style:**\n\n"
	grant := func(text string) string {
		return rulefileLinesOf(rulefileGrants([]rulefileFile{rulefileParse("x/rule-authoring.md", []byte(text))}))
	}
	all := func(i int) func(string) string {
		return func(text string) string {
			f := rulefileOne(text)
			return rulefileLinesOf(append(append(rulefileOrigins(f), rulefileShapes(f)...), rulefileModels(f), rulefileArgs(f))[i])
		}
	}
	tag, paren, date, story, triple, soft, model, arg := all(0), all(1), all(2), all(3), all(4), all(5), all(6), all(7)
	for _, c := range []struct {
		name string
		scan func(string) string
		text string
		want string
	}{
		{"tag: a version", tag, "this replaced the v0.42.0 behaviour.", "1"},
		{"tag: a sprint", tag, "this closes the S301 hole.", "1"},
		{"tag: a sprint beside a letter outside ASCII", tag, "\u00e9S301", ""},
		{"tag: a sprint beside a mark outside ASCII", tag, "the \u201cS301\u201d hole", "1"},
		{"tag: digits of another script", tag, "this replaced v\u0661.\u0662.\u0663 here", "1"},
		{"tag: quoted", tag, "A tag such as `v0.42.0` fails.", ""},
		{"tag: two parts, one digit, five digits", tag, "v0.42 S1 S30123", ""},
		{"tag: in a heading, a comment, a fenced block, the frontmatter", tag, "---\nv1.2.3\n---\n# v1.2.3\n<!-- v1.2.3 -->\n```\nv1.2.3\n```\n", ""},
		{"tag: after the fence, a line end of any kind", tag, "```\n```\r\na\rv1.2.3\n", "4"},
		{"tag: a line of dashes that opens no frontmatter", tag, "x\n---\nv1.2.3\n", "3"},
		{"remark", paren, "run the close gate (formerly the retro gate) first", "1"},
		{"remark: a habit", paren, "(a failed push used to commit locally)", "1"},
		{"remark: both", paren, "(formerly a flag used to select the root)", "1"},
		{"remark: a purpose", paren, "(a variable used to locate the tree)", ""},
		{"remark: no brackets", paren, "formerly the retro gate", ""},
		{"remark: the second one", paren, "(a flag used to pick) and (renamed)", "1"},
		{"date", date, "required since 2026-04-17.", "1"},
		{"date: quoted, or a longer number", date, "`2026-04-17` 12026-04-17 2026-04-170", ""},
		{"date beside a tag", date, "v1.2.3 on 2026-04-17", "1"},
		{"story", story, "retry, because we lost a sprint", "1"},
		{"story: quoted", story, "text with \"because we\" in it", ""},
		{"story: within 40 characters", story, "after the \u00e9" + strings.Repeat("x", 38) + " incident", "1"},
		{"story: further apart", story, "after the " + strings.Repeat("x", 41) + "incident", ""},
		{"triple: one field", triple, "**Minimum mechanism.** Failure caught: x.", "1"},
		{"triple: whole, over lines", triple, "**Minimum mechanism.** Failures caught: x\nand y. False-\npositive cost: z. Removal\n condition: retire", ""},
		{"triple: other blanks", triple, "**Minimum mechanism** failures\vcaught, false\fpositive, retired\x1cwhen", ""},
		{"triple: no heading", triple, "Failures caught: x.", "1"},
		{"triple: no field", triple, "a\n\n## Minimum mechanism (Rule 26(c))\n\nkeeps it honest", "3"},
		{"triple: heading named in a sentence", triple, "see the **Minimum mechanism** block", ""},
		{"triple: the fields under the next heading", triple, "> **Minimum mechanism**\nfailure caught\n# B\nfalse positive, removal condition", "1"},
		{"triple: fields before the block", triple, "a false positive; removal condition.\n\n**Minimum mechanism** failure caught", "3"},
		{"triple: two blocks", triple, "**Minimum mechanism**\n**Minimum mechanism** failure caught false positive retires when", "1"},
		{"soft", soft, "The dev should attach evidence; a gap is a violation.", "1"},
		{"soft: be", soft, "It should be attached; a gap is a violation.", "1"},
		{"soft: the duty further down", soft, "Output should be routed\nand commands\nMUST run natively", "1"},
		{"soft: the duty in the next paragraph", soft, "Output should be routed\n\ncommands MUST run", ""},
		{"soft: never", soft, "The dev should never merge; doing so is a violation.", ""},
		{"soft: don't try to", soft, "don't try to merge; that is a violation.", ""},
		{"soft: never, with a letter outside ASCII", soft, "should n\u00e9ver merge; that is a violation.", "1"},
		{"soft: an enforcer is a thing, not a duty", soft, "A rule with no enforcer is a wish. Prefer a join.", ""},
		{"soft: enforced", soft, "This is enforced at the gate. Prefer a join.", "1"},
		{"soft: the word enforce at the end", soft, "Prefer a join that hooks enforce", "1"},
		{"grant", grant, style + "- a name: `Step <k>`\n", ""},
		{"grant: after another block", grant, "# x\n**Intro:**\n\n**Style:**\n- `Step <k>`\n", ""},
		{"grant: none", grant, style + "- An identifier is a name.\n", "3"},
		{"grant: after the block", grant, style + "- none\n**Other:**\n`Step <k>`\n", "3"},
		{"grant: no block", grant, "# Rule authoring\n`Step <k>`\n", "1"},
		{"model", model, "You are dispatched on the Opus tier.", "1"},
		{"model: a setting's name, a ladder", model, "Record `model_family=OPUS`.\nThe three-tier escalation stays.", ""},
		{"model: ranked", model, "a more capable model than `dev`", "1"},
		{"model: a coupling", model, "`gate-adjudicator` defaults to the model `adversary` uses", "1"},
		{"model: a role file's pin", model, "binds it to `dev.md`'s pin", "1"},
		{"model: your tier", model, "The lead binds your tier of the escalation by routing", "1"},
		{"model: your tier of the ladder", model, "leaves your tier of the escalation ladder", ""},
		{"model: this tier", model, "A tier-1 finding is here because the lead chose this tier for it", "1"},
		{"model: stays at this tier", model, "A tier-1 finding stays at this tier until then", ""},
		{"model: stays at your tier", model, "A tier-1 finding stays at your tier until then", "1"},
		{"model: a quiet one, then a loud one", model, "A tier-1 finding stays at this tier; this tier", "1"},
		{"argument", arg, "x\nprint $0\n$ARGUMENTS\n$NAME $x", "2 3"},
		{"argument: the key", arg, "---\narguments: [a]\n---\narguments: b", "2"},
		{"argument: a line of dashes that ends no frontmatter", arg, "x\narguments: b\n---\n", ""},
		{"argument: frontmatter that never ends", arg, "---\narguments: [a]", ""},
	} {
		if got := c.scan(c.text); got != c.want {
			t.Errorf("%s: flagged %q, want %q", c.name, got, c.want)
		}
	}
	if c := rulefileGrants(rulefileOne("x")); c.None == "" || c.Hits != nil {
		t.Errorf("no authoring rules: %+v", c)
	}
}

func TestRulefilePointers(t *testing.T) {
	for text, want := range map[string]string{
		"READ AND FOLLOW `steps/a.md`":                        "steps/a.md",
		"lives in `rule-authoring.md` and `x`":                "rule-authoring.md",
		"see `steps/a.md#Head`, see ` steps/b.md `":           "steps/a.md steps/b.md",
		"see `steps/a.md\u00a0`":                              "steps/a.md",
		"see `steps/\u00e9.md`":                               "steps/\u00e9.md",
		"canonical one two \u00e9 in `schemas/a.json`":        "schemas/a.json",
		"canonical one two three four in `schemas/a.json`":    "",
		"`steps/a.md`, see `steps/a b.md`, see `steps/a.txt`": "",
		"see `docs/a.md`, see `a/rule-authoring.md`":          "",
	} {
		var got []string
		for _, h := range rulefilePointers(rulefileOne(text), rulefileLoaded) {
			got = append(got, h.Text)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%q: %q", text, got)
		}
	}
}

func TestRulefileCore(t *testing.T) {
	globs := []string{".claude/skills/ai-dlc/steps/*.md", "rules/**/own.md", ".claude/schemas/**", ".claude/hooks/ai-dlc-?.x"}
	for path, want := range map[string]bool{
		".claude/skills/ai-dlc/steps/a.md":     true,
		".claude/skills/ai-dlc/steps/own/a.md": false,
		".claude/schemas/a/b":                  true,
		".claude/hooks/ai-dlc-a.x":             true,
		".claude/hooks/ai-dlc-/.x":             false,
		"xclaude/schemas/a":                    false,
		"rules/a/b/own.md":                     true,
		"rules/a/not-own.md":                   false,
	} {
		if rulefileCore(globs, path) != want {
			t.Errorf("%s: not %v", path, want)
		}
	}
}

// Each threshold answers for its own findings, one of each tier and owner at a time.
func TestRulefileThresholds(t *testing.T) {
	for name, want := range map[string]string{"any": "1111", "deterministic": "1100", "local": "0101", "local-deterministic": "0100"} {
		got := ""
		for _, tier := range []int{1, 2} {
			for _, core := range []bool{true, false} {
				got += map[bool]string{true: "1", false: "0"}[rulefileThresholds[name](tier, core)]
			}
		}
		if got != want {
			t.Errorf("%s: %s", name, got)
		}
	}
}

// rulefileTreeOf is an installed or a distribution tree with a manifest, whose core is the steps directory.
func rulefileTreeOf(t *testing.T, opts ...basetest.Option) (base.World, rulefileDirs) {
	t.Helper()
	w, _ := basetest.World(t, opts...)
	d := rulefileWhere(w.Layout)
	manifest, err := os.ReadFile(filepath.Join(replacedRoot(t), "core/skills/ai-dlc/core-manifest.md"))
	if err != nil {
		t.Fatal(err)
	}
	artpathPut(t, w.Root, d.skill+"/core-manifest.md", string(manifest))
	artpathPut(t, w.Root, d.skill+"/SKILL.md", "# Skill\n")
	artpathPut(t, w.Root, d.roles+"/dev.md", "# Role\n")
	return w, d
}

func TestRulefileCorpus(t *testing.T) {
	for _, opts := range [][]basetest.Option{nil, {basetest.Installed()}} {
		w, d := rulefileTreeOf(t, opts...)
		want := []string{"CLAUDE.md", "docs/" + "coding-conventions.md", ".claude/rules/a.md", ".claude/rules/b/a.md", "core/rules/a.md", d.skill + "/SKILL.md",
			d.skill + "/escalations.md", d.skill + "/core-manifest.md", d.skill + "/steps/a.md", d.skill + "/rule-bodies/a.md", d.skill + "/templates/a.md", d.roles + "/dev.md",
			d.skill + "/extensions/a.md", d.skill + "/overrides/a.md", d.skills + "/ai-dlc-setup/SKILL.md", d.skills + "/ai-dlc-update/SKILL.md",
			d.skills + "/ai-dlc-update/beside.md", d.skills + "/ai-dlc-update/reconcile/a.md", d.patterns + "/a.md"}
		if w.Layout == base.Distribution {
			want = append(want, "templates/CLAUDE.md.template", "templates/coding-conventions.md.template")
		}
		for _, p := range append(want, d.skill+"/other.md", d.skills+"/ai-dlc-setup/other.md", d.skills+"/ai-dlc-update/a.txt", d.skill+"/steps/a.txt", "templates/CLAUDE.md.template") {
			if _, err := w.FS.Stat(w.Root + "/" + p); err != nil {
				artpathPut(t, w.Root, p, "x\n")
			}
		}
		got, err := RulefileCorpus(w)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("layout %v: %v\n%v\n%v", w.Layout, err, got, want)
		}
		update := filepath.Join(w.Root, d.skills, "ai-dlc-update")
		if err := errors.Join(os.Rename(update+"/reconcile", w.Root+"/elsewhere"), os.Symlink(w.Root+"/elsewhere", update+"/reconcile")); err != nil {
			t.Fatal(err)
		}
		if got, err := RulefileCorpus(w); err != nil || !slices.Equal(got, want) {
			t.Errorf("layout %v, reconcile a link: %v\n%v", w.Layout, err, got)
		}
	}
	w, _ := basetest.World(t)
	if got, err := RulefileCorpus(w); err != nil || len(got) > 0 {
		t.Errorf("an empty tree: %v, %v", got, err)
	}
	for _, p := range []string{"docs", "core", ".claude/rules", ".claude"} {
		artpathPlain(t, w.Root, p)
		if got, err := RulefileCorpus(w); err != nil || len(got) > 0 {
			t.Errorf("a plain file named %s: %v, %v", p, got, err)
		}
	}
}

func TestRuleFilesVerb(t *testing.T) {
	w, d := rulefileTreeOf(t, basetest.Installed(), basetest.In("sub"))
	run := func(want int, gating string, args ...string) string {
		t.Helper()
		r := base.Call(w, RulefileVerb, args...)
		if r.Exit != want || want < 2 && (r.Values["gating"] != gating || fmt.Sprint(len(r.Findings)) != gating) {
			t.Errorf("%q: exit %d, want %d; %v, %v\n%s%s", args, r.Exit, want, r.Values, r.Findings, r.Printed, r.PrintedErr)
		}
		return string(r.Printed)
	}
	if out := run(0, "0"); !strings.Contains(out, "COMPLEXITY_ACCRETION: NOT JUDGED") || !strings.Contains(out, "ROLE_MODEL_NAMING: NOT JUDGED") || !strings.Contains(out, "PATH_DORMANCY: NOT JUDGED") {
		t.Errorf("clean:\n%s", out)
	}
	artpathPut(t, w.Root, d.skill+"/steps/core.md", "see `steps/none.md`; required since v1.2.3\n")
	artpathPut(t, w.Root, "CLAUDE.md", "retry, because we lost one\n")
	run(1, "3")
	run(1, "2", "--fail-on", "deterministic")
	run(1, "1", "--fail-on=local")
	out := run(0, "0", "--fail-on=local-deterministic")
	if !strings.Contains(out, "[core] "+d.skill+"/steps/core.md:1 ORIGIN_TAG ") || !strings.Contains(out, "[local] CLAUDE.md:1 NARRATIVE_DRIFT ") {
		t.Errorf("what does not gate is not printed:\n%s", out)
	}
	artpathPut(t, w.Root, d.skill+"/steps/none.md", "x\n")
	artpathPut(t, w.Root, "steps/rooted.md", "x\n")
	artpathPut(t, w.Root, d.skill+"/steps/root.md", "see `steps/rooted.md`\n")
	artpathPut(t, w.Root, d.skill+"/extensions/own.md", "see `team-roles/none.md`, see `schemas/one.json/none.json`\nsee `team-roles/dev.md`, see `schemas/one.json`\n")
	artpathPut(t, w.Root, d.schemas+"/one.json", "{}\n")
	if out := run(1, "2", "--fail-on", "local-deterministic"); strings.Contains(out, "core.md:1 DANGLING") {
		t.Errorf("a pointer to a file that is there:\n%s", out)
	}
	if r := base.Call(w, RulefileVerb); r.Values["tier1"] != "3" || r.Values["all"] != "4" || r.Values["local"] != "3" {
		t.Errorf("counts %v", r.Values)
	}
	artpathPut(t, w.Root, ".claude/rules/below/a.md", "x '\xff\xff' x\n")
	run(2, "")
	artpathPut(t, w.Root, ".claude/rules/below/a.md", "x '\u00e9\u00e9' x\n")
	artpathPut(t, w.Root, ".github/workflows/a.yml", "on: push\n")
	artpathPut(t, w.Root, "docs/x", "x\n")
	run(1, "4")
	artpathPut(t, w.Root, d.skills+"/ai-dlc-setup/SKILL.md", "x\n")
	for _, p := range []string{"docs", d.skills + "/ai-dlc-setup", ".claude/rules", ".claude/rules/below", ".claude/schemas", ".github/workflows", ".github/workflows/a.yml"} {
		artpathShut(t, w.Root, p, func() { run(2, "") })
	}
	for _, args := range [][]string{{"--fail-on"}, {"--fail-on", "x"}, {"--fail-on="}, {"x"}, {"--fail-on=any", "--list"}} {
		run(2, "", args...)
	}
	if err := os.Remove(filepath.Join(w.Root, d.skill+"/core-manifest.md")); err != nil {
		t.Fatal(err)
	}
	run(2, "")
	artpathPut(t, w.Root, "CLAUDE.md", "x\n")
	if err := os.Chmod(filepath.Join(w.Root, "CLAUDE.md"), 0); err != nil {
		t.Fatal(err)
	}
	run(2, "")
	w, _ = basetest.World(t)
	if r := base.Call(w, RulefileVerb); r.Exit != 1 || len(r.Findings) != 1 {
		t.Errorf("a tree with no rule file: exit %d, %v", r.Exit, r.Findings)
	}
}

// The update skill's files point at one another, by a name alone or below reconcile/, and at the skill's.
func TestRuleFilesUpdateSkill(t *testing.T) {
	basetest.Beside(t)
	for _, opts := range [][]basetest.Option{nil, {basetest.Installed()}} {
		w, d := rulefileTreeOf(t, opts...)
		update := d.skills + "/ai-dlc-update/"
		artpathPut(t, w.Root, update+"beside.md", "see `none.md`, see `SKILL.md`, see `below.md`, see `team-roles/none.md`\nsince v1.2.3\nsince 2026-01-02\n")
		artpathPut(t, w.Root, update+"SKILL.md", "see `beside.md`, see `reconcile/none.md`, see `reconcile/below.md`, see `docs/none.md`, see `team-roles/dev.md`\nsee `CLAUDE.md`, see `steps/own.md`, see `steps/none.md`\n")
		artpathPut(t, w.Root, "CLAUDE.md", "x\n")
		artpathPut(t, w.Root, update+"steps/own.md", "x\n")
		artpathPut(t, w.Root, update+"reconcile/below.md", "see `below.md`, see `beside.md`, see `gone.md`\n")
		artpathPut(t, w.Root, d.skill+"/steps/a.md", "see `none.md`, see `reconcile/none.md`\n")
		var got []string
		for _, f := range base.Call(w, RulefileVerb, "--fail-on", "deterministic").Findings {
			_, to, _ := strings.Cut(f.Text, "-> ")
			got = append(got, fmt.Sprintf("%s %s:%d %s", f.Rule, strings.TrimPrefix(f.Path, update), f.Line, to))
		}
		slices.Sort(got)
		want := []string{"DANGLING_POINTER SKILL.md:1 reconcile/none.md", "DANGLING_POINTER SKILL.md:2 steps/none.md", "DANGLING_POINTER beside.md:1 none.md", "DANGLING_POINTER beside.md:1 below.md",
			"DANGLING_POINTER beside.md:1 team-roles/none.md", "DANGLING_POINTER reconcile/below.md:1 gone.md", "EMBEDDED_DATE beside.md:3 ", "ORIGIN_TAG beside.md:2 "}
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("layout %v:\n%s", w.Layout, strings.Join(got, "\n"))
		}
		artpathPut(t, w.Root, update+"beside.md", "see `no\x00ne.md`\n")
		if r := base.Call(w, RulefileVerb); r.Exit != 2 {
			t.Errorf("a pointer that holds a NUL: exit %d", r.Exit)
		}
	}
}

// In the distribution the skills' own text is held to naming no model and no argument token.
func TestRuleFilesOwnText(t *testing.T) {
	w, d := rulefileTreeOf(t)
	artpathPut(t, w.Root, d.roles+"/dev.md", "on the Opus tier\n")
	artpathPut(t, w.Root, d.skills+"/ai-dlc-setup/SKILL.md", "opus: print $0\n")
	artpathPut(t, w.Root, d.skills+"/ai-dlc-update/reconcile/template-sites.md", "opus\n")
	artpathPut(t, w.Root, d.skills+"/ai-dlc-update/reconcile/notes.txt", "opus\n")
	artpathPut(t, w.Root, d.skills+"/ai-dlc-update/beside.md", "opus\n")
	artpathPut(t, w.Root, d.skills+"/.old/SKILL.md", "print $0\n")
	var got []string
	for _, f := range base.Call(w, RulefileVerb).Findings {
		got = append(got, f.Rule+" "+f.Path)
	}
	if want := []string{"ROLE_MODEL_NAMING " + d.roles + "/dev.md", "ROLE_MODEL_NAMING " + d.skills + "/ai-dlc-update/beside.md", "SKILL_ARG_SUBSTITUTION " + d.skills + "/ai-dlc-setup/SKILL.md"}; !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	artpathPut(t, w.Root, d.skills+"/more/SKILL.md", "x\n")
	artpathShut(t, w.Root, d.skills+"/more", func() {
		if r := base.Call(w, RulefileVerb); r.Exit != 2 {
			t.Errorf("a skill nobody may enter: exit %d", r.Exit)
		}
	})
	if err := os.RemoveAll(filepath.Join(w.Root, d.skills+"/more")); err != nil {
		t.Fatal(err)
	}
	artpathPut(t, w.Root, d.skills+"/notes", "x\n")
	artpathPlain(t, w.Root, d.roles)
	if r := base.Call(w, RulefileVerb); r.Exit != 1 {
		t.Errorf("plain files among the directories: exit %d, %s", r.Exit, r.PrintedErr)
	}
	if err := os.Remove(filepath.Join(w.Root, d.skill+"/SKILL.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(w.Root, d.skills+"/ai-dlc-setup")); err != nil {
		t.Fatal(err)
	}
	if r := base.Call(w, RulefileVerb); r.Exit != 2 {
		t.Errorf("no skill entry file: exit %d", r.Exit)
	}
}

func TestRuleFilesDormant(t *testing.T) {
	w, _ := rulefileTreeOf(t, basetest.Installed())
	for _, p := range []string{".github", ".github/workflows"} {
		artpathPlain(t, w.Root, p)
		if r := base.Call(w, RulefileVerb); r.Exit != 0 {
			t.Errorf("a plain file named %s: exit %d, %s", p, r.Exit, r.PrintedErr)
		}
		if err := os.RemoveAll(w.Root + "/.github"); err != nil {
			t.Fatal(err)
		}
	}
	artpathPut(t, w.Root, ".github/workflows/all.yml", "on: push\n")
	bin := t.TempDir()
	artpathPut(t, bin, "gh", "")
	if err := os.Chmod(bin+"/gh", 0o755); err != nil {
		t.Fatal(err)
	}
	path := bin
	w.Env = func(name string) string { return map[string]string{"PATH": "/nowhere:" + path}[name] }
	asked := 0
	var answer base.Out
	w.Run = func(c base.Cmd) base.Out {
		asked++
		if c.Argv[0] != "gh" || !slices.Contains(c.Argv, "some.yaml") || c.Timeout == 0 || c.Dir != w.Root {
			t.Errorf("ran %+v", c)
		}
		return answer
	}
	if r := base.Call(w, RulefileVerb); r.Exit != 0 || asked != 0 {
		t.Errorf("no path filter: exit %d, asked %d", r.Exit, asked)
	}
	artpathPut(t, w.Root, ".github/workflows/some.yaml", "on:\n  push:\n    paths-ignore: [a]\n")
	for _, c := range []struct {
		name string
		out  base.Out
		exit int
		says string
	}{
		{"a run", base.Out{Stdout: []byte("completed\tskipped\tx\ncompleted\tsuccess\tx\n")}, 0, "PATH_DORMANCY: CLEAN"},
		{"skipped runs", base.Out{Stdout: []byte("completed\tSkipped\tx\n\n")}, 1, "PATH_DORMANCY: FLAGGED"},
		{"it fails", base.Out{Exit: 1, Stdout: []byte("x\n")}, 1, "PATH_DORMANCY: FLAGGED"},
		{"it takes too long", base.Out{Err: base.ErrTimeout}, 1, "PATH_DORMANCY: FLAGGED"},
		{"it does not start", base.Out{Err: os.ErrNotExist}, 1, "PATH_DORMANCY: FLAGGED"},
	} {
		answer = c.out
		if r := base.Call(w, RulefileVerb); r.Exit != c.exit || !strings.Contains(string(r.Printed), c.says) {
			t.Errorf("%s: exit %d\n%s", c.name, r.Exit, r.Printed)
		}
	}
	for _, at := range []string{"/nowhere", w.Root} {
		path = at
		if r := base.Call(w, RulefileVerb); r.Exit != 0 || !strings.Contains(string(r.Printed), "PATH_DORMANCY: NOT JUDGED (SKIPPED") {
			t.Errorf("no gh on the PATH: exit %d\n%s", r.Exit, r.Printed)
		}
	}
	artpathPut(t, w.Root, "gh", "not a program\n")
	for _, at := range []string{w.Root, ""} {
		path = at
		if r := base.Call(w, RulefileVerb); r.Exit != 1 {
			t.Errorf("PATH %q, a gh that nobody may run: exit %d", at, r.Exit)
		}
	}
}
