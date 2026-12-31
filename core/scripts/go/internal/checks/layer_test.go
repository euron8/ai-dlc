package checks

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const (
	layerO = layerSkill + "/overrides/good.md"
	layerE = layerSkill + "/extensions/checks/good.md"
	layerD = layerSkill + "/extensions/steps-domain/old.md"
	layerG = layerSkill + "/steps/gate-validation.md"
	layerX = layerSkill + "/crosswalk.md"
	layerM = layerSkill + "/machinery.md"
	layerC = layerSkill + "/layer-contract.yaml"
	layerN = layerSkill + "/core-manifest.md"
)

// layerTool is a script of the project's own.
var layerTool = "scripts/ai-dlc-local/" + "tool." + "sh"

// layerFiles is a project whose entries break nothing. The contract, the manifest, the grammar and the schema are
// the real ones.
func layerFiles(t testing.TB) map[string]string {
	t.Helper()
	repo := replacedRoot(t)
	real := func(p string) string {
		data, err := os.ReadFile(filepath.Join(repo, p))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	contract := real("core/skills/ai-dlc/layer-contract.yaml")
	m := regexp.MustCompile(`(?m)^contract_version: ([0-9]+)$`).FindStringSubmatch(contract)
	if m == nil {
		t.Fatal("the contract has no version")
	}
	at := "conforms_to: " + m[1]
	return map[string]string{
		layerC:                                   contract,
		layerN:                                   real("core/skills/ai-dlc/core-manifest.md"),
		layerSkill + "/artifact-path-grammar.md": real("core/skills/ai-dlc/artifact-path-grammar.md"),
		".claude/schemas/sprint-status.json":     real("core/schemas/sprint-status.json"),
		layerSkill + "/SKILL.md":                 "# Skill\n## Rule 27 -- Layers add to core\nSee Step 0a and Check 9.\n",
		layerG:                                   "# Gate\n## Validation Checklist\n### 5. Story status consistency?\n### 5c. Table of parts\n### 9. Every finding has an owner\nText.\n### H1. Heads\n",
		layerSkill + "/steps/implementation.md":  "# Implementation\n### Step 0a: Snapshot\n### 1. Read the plan\n### 2d. Guard\n",
		layerSkill + "/extensions/README.md":     "# Layers\n",
		".claude/team-roles/lead.md":             "# Lead\nSee Step 2d.\n",
		".claude/hooks/ai-dlc-one." + "sh":       "# Check 2z: something\n",
		layerX:                                   "| Your id | Became | Title |\n|---|---|---|\n| Check 77 | 977 | Old one |\n",
		layerM:                                   "# Machinery\n\n```\n" + layerTool + "\n```\n",
		layerTool:                                "echo hi\n",
		layerO:                                   "---\nshadows: steps/gate-validation.md#Validation Checklist\nbase_sha: abcdef1\nreason: we differ here\n" + at + "\n---\n## Validation Checklist\nOurs.\n",
		layerE:                                   "---\nid: good\nkind: check\nhooks: steps/gate-validation.md\npush_candidate: false\n" + at + "\ngate_types: planning\n---\n### 950. Our own thing\nText.\n",
		layerD:                                   "---\nid: old\nkind: step-domain\nhooks: steps/implementation.md\npush_candidate: true\n" + at + "\n---\n### 951. Was here\n### 952. Still here\n## Rule 961 -- Also here\n",
	}
}

func layerWorld(t *testing.T, opts ...basetest.Option) base.World {
	t.Helper()
	w, _ := basetest.World(t, append(opts, basetest.Installed())...)
	for p, text := range layerFiles(t) {
		artpathPut(t, w.Root, p, text)
	}
	artpathRunGit(t, w.Root, "add", "-f", ".")
	artpathRunGit(t, w.Root, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-qm", "base")
	return w
}

// layerAnswers is run with git's reads kept (basetest.Answers). The rules ask git where the repository and its git directory are, whether it is
// shallow, what a base_sha names, and for the index and the history, none of it with --output: a case that changes the text of files alone gets
// the answer it would get by asking again. That a base_sha is no commit is exit 1, so each case asks it again.
func layerAnswers(run func(base.Cmd) base.Out) func(base.Cmd) base.Out {
	return basetest.Answers(run, []string{"rev-parse", "ls-files", "log"}, nil)
}

// layerAsked is a project whose git is asked through layerAnswers.
func layerAsked(w base.World) base.World {
	w.Run = layerAnswers(w.Run)
	return w
}

// The answers are kept, and any other git command clears them.
func TestLayerAnswers(t *testing.T) {
	t.Parallel()
	asked := 0
	run := layerAnswers(func(base.Cmd) base.Out { asked++; return base.Out{} })
	want := 0
	for _, read := range []string{"rev-parse", "ls-files", "log"} {
		for _, c := range []struct {
			sub    string
			starts int
		}{{read, 1}, {read, 0}, {"add", 1}, {read, 1}} {
			want += c.starts
			if run(base.Cmd{Argv: []string{"git", "--literal-pathspecs", c.sub}}); asked != want {
				t.Fatalf("%s: git %s: %d starts, want %d", read, c.sub, asked, want)
			}
		}
	}
}

// layerBack puts every file of the project back, so that one repository serves case after case.
func layerBack(t *testing.T, w base.World) {
	t.Helper()
	for p, text := range layerFiles(t) {
		artpathPut(t, w.Root, p, text)
	}
}

// layerChange edits a file: with old empty it adds to its end. A change that finds nothing to change fails.
func layerChange(t *testing.T, w base.World, path, old, with string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(w.Root, path))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data) + with
	if old != "" {
		re := regexp.MustCompile("(?m)" + old)
		if !re.MatchString(string(data)) {
			t.Fatalf("%s has no %q", path, old)
		}
		text = re.ReplaceAllString(string(data), with)
	}
	artpathPut(t, w.Root, path, text)
}

var layerWarned = regexp.MustCompile(`(?m)^WARN ([A-Z][0-9]+) `)

// layerCodes is every code reported, each once: the findings', then the warnings'.
func layerCodes(r base.Result) string {
	var codes, warns []string
	for _, f := range r.Findings {
		codes = append(codes, f.Rule)
	}
	for _, m := range layerWarned.FindAllStringSubmatch(string(r.Printed), -1) {
		warns = append(warns, m[1])
	}
	return strings.Join(slices.Concat(layerSet(codes), layerSet(warns)), " ")
}

func layerWant(t *testing.T, w base.World, codes string, args ...string) base.Result {
	t.Helper()
	r := base.Call(w, LayerVerb, args...)
	exit := 0
	if strings.Contains(codes, "E") {
		exit = 1
	}
	for _, f := range r.Findings {
		if f.Rule[0] != 'E' {
			t.Errorf("%s is a finding", f.Rule)
		}
	}
	if regexp.MustCompile(`(?m)^WARN E|:0: `).Match(r.Printed) {
		t.Errorf("an error printed as a warning, or a line 0:\n%s", r.Printed)
	}
	said := slices.DeleteFunc(strings.Split(string(r.Printed), "\n"), func(l string) bool { return !layerWarned.MatchString(l) })
	for _, f := range r.Findings {
		said = append(said, f.Rule+" "+f.Path+" "+f.Text)
	}
	for i, l := range said {
		if slices.Contains(said[:i], l) {
			t.Errorf("reported twice: %s", l)
		}
	}
	if got := layerCodes(r); got != codes || r.Exit != exit || r.Status != "" {
		t.Errorf("exit %d, status %q, codes %q; want %d and %q\n%s%s%v", r.Exit, r.Status, got, exit, codes, r.Printed, r.PrintedErr, r.Findings)
	}
	return r
}

// Every code is reported for what breaks it and for nothing beside it.
func TestLayerEntriesCodes(t *testing.T) {
	t.Parallel()
	const nb, wide = "\u00a0", "\u2003"
	story := "_bmad-" + "output/planning-" + "artifacts/"
	nope := "scripts/" + "nope." + "sh"
	rows := []struct{ name, path, old, with, want string }{
		{"nothing", layerE, "", "More text.\n", ""},
		{"E1 open", layerO, `^---\n## Val`, "## Val", "E1"},
		{"E1 no shadows", layerO, `^shadows:.*\n`, "", "E1"},
		{"E1 blank shadows", layerO, `^shadows:.*`, "shadows: " + nb, "E1 E3"},
		{"E1 no base_sha", layerO, `^base_sha:.*\n`, "", "E1"},
		{"E1 capitals", layerO, `abcdef1`, "ABCDEF1", "E1"},
		{"E1 six digits", layerO, `abcdef1`, "abcdef", "E1"},
		{"E3 no file", layerO, `steps/gate-validation.md#`, "steps/nope.md#", "E3"},
		{"E3 a directory", layerO, `steps/gate-validation.md#`, "steps#", "E3"},
		{"E3 nothing to inherit", layerO, `^shadows: .*`, "shadows: #Validation Checklist", "E3"},
		{"E3 commas", layerO, `^shadows: .*`, "shadows: ,", "E3"},
		{"E3 a second part inherits", layerO, `^(shadows: .*)`, "$1, #Story status", ""},
		{"E7 a second part", layerO, `^(shadows: .*)`, "$1, #Nowhere at all", "E7"},
		{"E3 a file's name with a NUL by an escape", layerO, `gate-validation\.md#`, `gate-validation.md\0#`, "E3"},
		{"E3 none, an escape in a file's name", layerO, `gate-validation\.md#`, `gate-validation\056md#`, ""},
		{"E7 a letter an escape takes", layerO, `#Validation Checklist`, `#Validation\Checklist`, "E7"},
		{"E7 none", layerO, `#Validation Checklist`, "#Zebra crossing", "E7"},
		{"E7 only marks", layerO, `#Validation Checklist`, "#--", "E7"},
		{"E7 reverse", layerO, `#Validation Checklist`, "#Validation Checklist and more", "E7"},
		{"E7 another letter", layerO, `#Validation Checklist`, "#Validation Chec\u212alist", "E7"},
		{"E7 a part of the heading", layerO, `#Validation Checklist`, "#validation", ""},
		{"E7 text that is no heading", layerO, `#Validation Checklist`, "#Text", "E7"},
		{"E7 no anchor", layerO, `#Validation Checklist`, "", ""},
		{"E8", layerO, `^reason:.*\n`, "", "E8"},
		{"E8 blank", layerO, `^reason:.*`, "reason: " + nb, "E8"},
		{"E4 open", layerE, `^---\n### 950`, "### 950", "E4"},
		{"E4 no kind", layerE, `^kind:.*\n`, "", "E14 E4"},
		{"E4 no id", layerE, `^id:.*\n`, "", "E4"},
		{"E4 no hooks", layerE, `^hooks:.*\n`, "", "E4"},
		{"E4 a key below the frontmatter", layerE, `(?s)^hooks: [^\n]*\n(.*)\z`, "${1}hooks: steps/gate-validation.md\n", "E4"},
		{"E4 blank before the colon", layerE, `^kind: `, "kind : ", "E14 E4"},
		{"E4 carriage returns", layerE, `$`, "\r", "E17 E4 E9"},
		{"E5", layerE, `^hooks: .*`, "hooks: steps/nope.md", "E5"},
		{"E5 below a plain file", layerE, `^hooks: .*`, "hooks: steps/gate-validation.md/nope.md", "E5"},
		{"E5 a carriage return", layerE, `^(hooks: .*)`, "$1\r", "E5"},
		{"E9 none", layerE, `^push_candidate:.*\n`, "", "E9"},
		{"E9 yes", layerE, `^push_candidate:.*`, "push_candidate: yes", "E9"},
		{"E10 a capital", layerD, `step-domain`, "Step-domain", "E10"},
		{"E10 a blank before", layerD, `step-domain`, nb + "step-domain", "E10"},
		{"E10 a blank after", layerD, `step-domain`, "step-domain" + nb, "E10"},
		{"E10 a tab", layerD, `kind: `, "kind:\t", ""},
		{"E10 the first counts", layerD, `^kind`, "kind: zebra\nkind", "E10"},
		{"E11 none", layerE, `^kind`, "extends: \"#Zebra crossing\"\nkind", "E11"},
		{"E11 another file", layerE, `^kind`, "extends: steps/implementation.md#Guard\nkind", "E11"},
		{"E11 another file, an anchor of the hooked one", layerE, `^kind`, "extends: steps/implementation.md#Validation Checklist\nkind", "E11"},
		{"E11 the hooked file by name", layerE, `^kind`, "extends: steps/gate-validation.md#Validation Checklist\nkind", ""},
		{"E11 reverse", layerE, `^kind`, "extends: '#Validation Checklist and more'\nkind", "E11"},
		{"E11 no anchor", layerE, `^kind`, "extends: steps/gate-validation.md\nkind", "E11"},
		{"E11 commas", layerE, `^kind`, "extends: ,\nkind", "E11"},
		{"E11 right, twice", layerE, `^kind`, "extends: \"#Validation Checklist, #Heads\"\nkind", ""},
		{"E11 twice on a qualifier", layerD, `^kind.*`, "extends: \"#Snapshot, #Guard\"\nposition: append\nkind: qualifier", "E11"},
		{"E12 a qualifier needs both", layerD, `step-domain`, "qualifier", "E12"},
		{"E12 a qualifier with no position", layerD, `^kind.*`, "extends: \"#Guard\"\nkind: qualifier", "E12"},
		{"E12 a qualifier with no section", layerD, `^kind.*`, "position: append\nkind: qualifier", "E12"},
		{"E12 a whole qualifier", layerD, `^kind.*`, "extends: \"#Guard\"\nposition: append\nkind: qualifier", ""},
		{"E12 on a check", layerE, `^kind`, "position: append\nkind", "E12"},
		{"E13", layerD, `^kind.*`, "extends: \"#Guard\"\nposition: middle\nkind: qualifier", "E13"},
		{"E14 key", layerD, `^kind`, "gate_types: planning\nkind", "E14"},
		{"E14 marker", layerE, "", "<!-- GATE_TYPES: Planning -->\n", "E14"},
		{"E14 marker, another blank", layerE, "", "<!-- GATE_TYPES:" + nb + "planning -->\n", "E14"},
		{"E14 marker behind a blank outside ASCII", layerE, "", nb + "<!-- GATE_TYPES: planning -->\n", "E14"},
		{"E14 right marker", layerE, "", "<!-- GATE_TYPES: planning, epic -->\n", ""},
		{"E14 marker on a step", layerD, "", "<!-- GATE_TYPES: planning -->\n", "E14"},
		{"E6", layerE, "", "### 9. Zebra crossing\n", "E15 E6"},
		{"E6 bold", layerE, "", "**9. Zebra crossing**\n", "E15 E6"},
		{"E6 a list item", layerE, "", "**9. Zebra.** crossing\n", ""},
		{"E6 labelled", layerE, "", "### 9. [ext:good] Zebra crossing\n", "E15"},
		{"E6 a blank outside ASCII", layerE, "", "###" + nb + "9. Zebra crossing\n", "E15 E6 W1"},
		{"E6 that blank after Check", layerE, "", "### Check" + wide + "9. Zebra crossing\n", "E15 E6 W1"},
		{"W1 the same title", layerE, "", "### 9. Every finding has an owner\n", "E15 W1"},
		{"W1 on a step", layerD, "", "### 1. Zebra crossing\n", "E15 W1"},
		{"E15 free today", layerE, "", "### 899. Zebra crossing\n", "E15"},
		{"E15 the project's range", layerE, "", "### 900. Zebra crossing\n### XAP. Mine\n", ""},
		{"E15 letters", layerE, "", "### AP. Zebra crossing\n", "E15"},
		{"E15 a rule", layerD, "", "## Rule 899 -- Zebra\n", "E15"},
		{"E15 a rule, another blank", layerD, "", "## Rule" + nb + "899 -- Zebra\n", "E15"},
		{"E15 a rule in range", layerD, "", "## Rule 900 -- Zebra\n", ""},
		{"E16", layerD, `^### 951.*\n`, "", "E16"},
		{"E16 a rule", layerD, `^## Rule 961.*\n`, "", "E16"},
		{"E16 moved behind another blank", layerD, `^### 951`, "###" + nb + "951", "E16"},
		{"E16 a first rule its history does not have", layerE, "", "## Rule 900 -- Zebra\n", "E16"},
		{"E16 no key", layerC, `^consumer_crosswalk_file:.*\n`, "", "E16"},
		{"E17 none", layerE, `^conforms_to:.*\n`, "", "E17"},
		{"E17 no number", layerE, `^conforms_to: (.*)`, "conforms_to: ${1}a", "E17"},
		{"E17 zero", layerE, `^conforms_to:.*`, "conforms_to: 0", "E17"},
		{"E17 too high", layerE, `^conforms_to: (.*)`, "conforms_to: 1$1", "E17"},
		{"E17 past any number", layerE, `^conforms_to:.*`, "conforms_to: 99999999999999999999", "E17"},
		{"E17 no version", layerC, `^contract_version:.*`, "contract_version: x", "E17"},
		{"E17 no version line", layerC, `^contract_version:.*\n`, "", "E17"},
		{"E17 a version and a note", layerC, `^(contract_version: .*)`, "$1 # note", ""},
		{"W6", layerE, `^conforms_to:.*`, "conforms_to: 1", "W6"},
		{"W8", layerSkill + "/extensions/README.md", "", "| Your id | Became |\n|---|---|\n| Check 31 | 931 |\n", "W8"},
		{"W8 no row", layerSkill + "/extensions/README.md", "", "| Your id | Became |\n|---|---|\n", ""},
		{"W8 an example", layerSkill + "/extensions/README.md", "", "```\n| Check 31 | 931 |\n```\n", ""},
		{"W8 an example set off by a blank outside ASCII", layerSkill + "/extensions/README.md", "", "\u00a0```\n| Check 31 | 931 |\n\u00a0```\n", "W8"},
		{"W8 a row where only a no-break space is a blank", layerSkill + "/extensions/README.md", "", "```\n" + nb + "```\n\u3000```\n" + nb + "| Check 31 | 931 |\n", "W8"},
		{"W8 behind that blank", layerSkill + "/extensions/README.md", "", "\u00a0| Check 31 | 931 |\n", "W8"},
		{"W8 an id that is like a heading but for that blank", layerSkill + "/extensions/README.md", "", nb + "| Your" + nb + "id | Became |\n" + nb + "|---|---|\n", "W8"},
		{"E18 outside", layerM, `^scripts/ai-dlc-local/`, "scripts/other/", "E18"},
		{"E18 a tracked file elsewhere", layerM, `^scripts/ai-dlc-local/.*`, ".claude/team-roles/lead.md", "E18"},
		{"E18 out by dots", layerM, `^scripts/ai-dlc-local/`, "scripts/ai-dlc-local/../ai-dlc-local/", "E18"},
		{"E18 not there", layerM, `^(scripts/ai-dlc-local/)`, "${1}no-", "E18"},
		{"E18 no home", layerN, `^consumer_machinery_home:.*\n`, "", "E18"},
		{"E18 a directory", layerM, `^scripts/ai-dlc-local/.*`, "scripts/ai-dlc-local/", ""},
		{"E18 a comment", layerM, `^(scripts/ai-dlc-local/)`, "# ours\n$1", ""},
		{"W10 empty", layerM, `^scripts/ai-dlc-local/.*\n`, "", "W10"},
		{"W10 none", layerM, `^scripts/ai-dlc-local/.*`, "none", ""},
		{"W2", layerE, "", "Only the first two are valid here.\n", "W2"},
		{"W2 a full stop", layerE, "", "Only. The first two are valid here.\n", ""},
		{"W3", layerE, "", "See Step 777.\n", "W3"},
		{"W3 a check is no step", layerE, "", "See Step 9.\n", "W3"},
		{"W3 defined", layerE, "", "See Step 0a.\n", ""},
		{"W4 a labelled heading behind another blank", layerD, `(?s)hooks: [^\n]*(.*)\z`, "hooks: SKILL.md$1##" + nb + "Rule 27 [ext:old] -- Lion\n## Rule 27 -- Zebra crossing\n", "E15 W4"},
		{"E6 the same title behind another blank", layerE, "", "###" + nb + "9. Every finding has an owner\n### 9. Zebra crossing\n", "E15 E6 W1"},
		{"E6 a labelled heading behind another blank", layerE, "", "###" + nb + "9. [ext:good] Lion\n### 9. Zebra crossing\n", "E15 E6"},
		{"W1 only a labelled heading, behind another blank", layerE, "", "###\v9. [ext:good] Zebra crossing\n", "E15 W1"},
		{"W1 only a labelled heading, behind a wide blank", layerE, "", "###" + nb + "9. [ext:good] Zebra crossing\n", "E15 W1"},
		{"W1 only a labelled heading", layerE, "", "### 9. [ext:good] Zebra crossing\n", "E15"},
		{"E6 another title, only behind another blank", layerE, "", "###\v9. Zebra crossing\n", "E15 E6 W1"},
		{"W4 the title begins in a bracket", layerD, `(?s)hooks: [^\n]*(.*)\z`, "hooks: SKILL.md$1## Rule 27 [layers add] -- Core [core]\n", "E15 W4"},
		{"W4 another title", layerD, `(?s)hooks: [^\n]*(.*)\z`, "hooks: SKILL.md$1## Rule 27 -- Zebra crossing\n", "E15 W4"},
		{"W4 labelled", layerD, `(?s)hooks: [^\n]*(.*)\z`, "hooks: SKILL.md$1## Rule 27 [ext:old] -- Zebra crossing\n", "E15"},
		{"W4 the same title", layerD, `(?s)hooks: [^\n]*(.*)\z`, "hooks: SKILL.md$1## Rule 27 -- Layers add to core\n", "E15 W4"},
		{"W4 the same title, labelled", layerD, `(?s)hooks: [^\n]*(.*)\z`, "hooks: SKILL.md$1## Rule 27 [ext:old] -- Layers add to core\n", "E15 W4"},
		{"W7 and an own check above it", layerE, "", "### 978. Giraffe\nCheck 78 here.\n", "W7"},
		{"W7 in the skill's own file", layerSkill + "/SKILL.md", "", "See Check 777.\n", "W7"},
		{"E3 near, a role", layerO, `^shadows:.*`, "shadows: team-roles/lead.md", ""},
		{"W7", layerE, "", "See Check 777.\n", "W7"},
		{"W7 a row", layerE, "", "See Check 77.\n", ""},
		{"W7 a hook", layerE, "", "See ai-dlc-one." + "sh, Check 2z.\n", ""},
		{"W7 a hook on another line", layerE, "", "See ai-dlc-one." + "sh.\nCheck 2z.\n", "W7"},
		{"W7 another check of the hook", layerE, "", "See ai-dlc-one." + "sh, Check 2y.\n", "W7"},
		{"W9", layerE, "", "Run ./" + nope + " now.\n", "W9"},
		{"W9 below a plain file", layerE, "", "Run " + layerTool + "/" + "nope." + "sh now.\n", "W9"},
		{"W9 not from the root", layerE, "", "Read core/" + nope + ".\n", ""},
		{"W9 an example", layerE, "", "```\n" + nope + "\n```\n", ""},
		{"W9 an example set off by a blank outside ASCII", layerE, "", "\u00a0```\n" + nope + "\n\u00a0```\n", "W9"},
		{"W9 below an example that opens behind that blank", layerE, "", "\u00a0```\nx\n```\n" + nope + "\n", "W9"},
		{"W9 where only a no-break space is a blank", layerE, "", "```\n" + nb + "```\n\u3000```\n" + nope + "\n", "W9"},
		{"W9 an example in every reading", layerE, "", "\u00a0```\nx\n\u00a0```\n```\n" + nope + "\n```\n", ""},
		{"W9 there", layerE, "", "Run " + layerTool + ".\n", ""},
		{"W11 a sprint in the name", layerE, "", "Write docs/retro/" + "sprint-9.md\n", "W11"},
		{"W11 its directory", layerE, "", "Write docs/retro/" + "s<N>/retro.md and docs/retro/" + "s9/retro.md.\n", ""},
		{"W11 below an example that opens behind a blank outside ASCII", layerE, "", "\u00a0```\nx\n```\nWrite docs/retro/" + "sprint-9.md\n", "W11"},
		{"W11 stories", layerE, "", "Read " + story + "stories/1.md\n", "W11"},
		{"W11 stories of a sprint", layerE, "", "Read " + story + "s9/stories/1.md\n", ""},
		{"W12 its title", layerE, "", "### 909. Zebra crossing\n### 953. Other\nCheck 9 (zebra crossing).\n", "W12"},
		{"W12 core's title", layerE, "", "### 909. Zebra crossing\n### 953. Other\nCheck 9 (every finding).\n", ""},
		{"W12 its origin", layerE, "", "### 909. Zebra crossing (PI-S7)\n### 953. Other\nPer PI-S7, Check 9.\n", "W12"},
		{"W12 no word of its origin", layerE, "", "### 909. Zebra crossing (PI-S7)\n### 953. Other\nCheck 9.\n", ""},
		{"W12 a small word", layerE, "", "### 909. Zebra crossing (gate-1)\n### 953. Other\nAt gate-1, Check 9.\n", ""},
		{"W12 its own section", layerE, "", "### 909. Zebra crossing\nCheck 9 is here.\n", "W12"},
		{"W12 core named in small letters", layerE, "", "### 909. Zebra crossing\nCore's check 9 is there.\nMore.\nCheck 9 again.\n", ""},
		{"W12 small letters, core not named", layerE, "", "### 909. Zebra crossing\nOur check 9 is there.\nMore.\nCheck 9 again.\n", "W12"},
		{"W12 core named below its second heading", layerE, "", "### 909. Zebra crossing\n### 909. Zebra crossing\nCore's Check 9 is there.\nMore.\nCheck 9 again.\n", ""},
		{"W12 another blank ends no section", layerE, "", "### 909. Zebra crossing\n###" + nb + "Notes\nCheck 9 is here.\n", "W12"},
		{"W12 nor does a check behind one", layerE, "", "### 909. Zebra crossing\n###" + nb + "953. Other\nCheck 9 is here.\n", "W12"},
		{"W12 core named behind another blank", layerE, "", "###" + nb + "909. Zebra crossing\nCore's Check 9 is there.\n### 909. Zebra crossing\nCheck 9 is here.\n", "W12"},
		{"W12 core named behind another blank further on", layerE, "", "### 909" + nb + ". Zebra crossing\nCore's Check 9 is there.\n### 909. Zebra crossing\nCheck 9 is here.\n", "W12"},
		{"W12 its own section, another blank", layerE, "", "###" + nb + "909. Zebra crossing\nCheck 9 is here.\n", "W12"},
		{"W12 core named in the next section, another blank", layerE, "", "### 909. Zebra crossing\nCheck 9 is here.\n###" + wide + "953. Other\nCore's Check 9.\n", "W12"},
		{"W7 a check defined behind another blank", layerE, "", "###" + nb + "953. Other\nSee Check 953.\n", "W7"},
		{"W12 its title, another heading before it", layerE, "", "###" + nb + "909. Decoy thing\n### 909. Zebra crossing\n### 953. Other\nCheck 9 (Zebra crossing) is.\n", "W12"},
		{"W12 its title, a vertical tab before it", layerE, "", "###\v909. Decoy thing\n### 909. Zebra crossing\n### 953. Other\nCheck 9 (Zebra crossing) is.\n", "W12"},
		{"W12 its title, behind another blank", layerE, "", "###" + nb + "909. Zebra crossing\n### 953. Other\nCheck 9 (Zebra crossing) is.\n", "W12"},
		{"W12 its origin, another heading before it", layerE, "", "###" + nb + "909. Decoy thing\n### 909. Zebra crossing (PI-S7)\n### 953. Other\nPI-S7 Check 9.\n", "W12"},
		{"W12 its origin, a bold heading before it", layerE, "", "**909. Zebra crossing**\n### 909. Zebra crossing (PI-S7)\n### 953. Other\nPI-S7 Check 9.\n", "W12"},
		{"W12 its origin, after a tab on the line above", layerE, "", "### 909. Zebra crossing (PI-S7)\n### 953. Other\nx\tPI-S7 y\nCheck 9.\n", "W12"},
		{"W12 its origin, cited after a tab on the line above", layerE, "", "### 909. Zebra crossing (PI-S7)\n### 953. Other\nx\tCheck 9 y\nPI-S7 Check 1.\n", "W12"},
		{"W12 its origin, on a line that cites nothing", layerE, "", "### 909. Zebra crossing (PI-S7)\n### 953. Other\nx\tCheck 9 y\nPI-S7 here.\n", ""},
		{"W12 its origin, before a tab on the line above", layerE, "", "### 909. Zebra crossing (PI-S7)\n### 953. Other\nPI-S7\ty\nCheck 9.\n", ""},
		{"W12 its own section, check in small letters", layerE, "", "### 909. Zebra crossing\n### 953. Other\n### check 909. Zebra crossing\nCheck 9 is here.\n", "W12"},
		{"W12 a file of core's named in the section", layerE, "", "### 909. Zebra crossing\nSee gate-validation.md Check 9.\nMore.\nCheck 9 is here.\n", "W12"},
		{"W12 core in one word with it in the section", layerE, "", "### 909. Zebra crossing\nThe coreCheck 9 is.\nMore.\nCheck 9 is here.\n", "W12"},
		{"W12 core named in the next section", layerE, "", "### 909. Zebra crossing\nCheck 9 is here.\n### 953. Other\nCore's Check 9.\n", "W12"},
		{"W12 core named before the section", layerE, "", "Text on core.\n### 909. Zebra crossing\nMore.\nCheck 9 is here.\n", "W12"},
		{"W12 core named earlier in the section", layerE, "", "### 909. Zebra crossing\nCore's Check 9 is there.\nMore.\nCheck 9 again.\n", ""},
		{"W12 core's, said", layerE, "", "### 909. Zebra crossing\nCore's Check 9 is there. Check 9 again.\n", ""},
		{"W12 core's, said above", layerE, "", "### 909. Zebra crossing\nThis is core\nCheck 9.\n", ""},
		{"W12 not core's", layerE, "", "### 909. Zebra crossing\nThe hardcore Check 9.\n", "W12"},
	}
	// A few projects carry all the rows: a row changes one file and puts it back.
	const parts = 8
	for part := range parts {
		t.Run(strconv.Itoa(part), func(t *testing.T) {
			t.Parallel()
			w := layerAsked(layerWorld(t))
			files := layerFiles(t)
			for i := part; i < len(rows); i += parts {
				c := rows[i]
				t.Run(c.name, func(t *testing.T) {
					layerChange(t, w, c.path, c.old, c.with)
					layerWant(t, w, c.want)
				})
				artpathPut(t, w.Root, c.path, files[c.path])
			}
			layerWant(t, w, "")
		})
	}
}

// What takes two changes.
func TestLayerEntriesPairs(t *testing.T) {
	t.Parallel()
	w := layerAsked(layerWorld(t))
	gone := func(row, codes string) {
		t.Helper()
		layerBack(t, w)
		layerChange(t, w, layerD, `^### 951.*\n`, "")
		layerChange(t, w, layerX, "", row)
		layerWant(t, w, codes)
	}
	gone("| Check 951 | 955 | Was here |\n", "")
	gone("| 951 | 955 | Was here |\n", "")
	gone("|\u00a0951 | 955 | Was here |\n", "E16")
	gone("\u00a0| Check 951 | 955 | Was here |\n", "E16")
	gone("| Rule 951 | 955 | Was here |\n", "E16")
	gone("```\n| Check 951 | 955 | Was here |\n```\n", "E16")

	// A fence behind a blank outside ASCII is one or none, by the blank and the locale: a row clears an id when it is
	// outside in every reading.
	gone("\u00a0```\n| Check 951 | 955 | Was here |\n\u00a0```\n", "E16")
	gone("\u00a0```\nx\n```\n| Check 951 | 955 | Was here |\n", "E16")
	gone("\u00a0```\nx\n\u3000```\n| Check 951 | 955 | Was here |\n", "E16")
	gone("\u3000```\n| Check 951 | 955 | Was here |\n\u3000```\n", "E16")
	gone("\u00a0```\nx\n\u00a0```\n| Check 951 | 955 | Was here |\n", "")

	layerBack(t, w)
	layerChange(t, w, layerM, `^scripts/ai-dlc-local/.*`, "none")
	layerWant(t, w, "")
	layerChange(t, w, layerN, `^(consumer_machinery_home:).*`, "${1}\u00a0")
	layerWant(t, w, "E18")

	layerBack(t, w)
	layerChange(t, w, layerD, `^## Rule 961.*\n`, "")
	layerChange(t, w, layerX, "", "| Check 961 | 965 | Also here |\n")
	layerWant(t, w, "E16")
	layerChange(t, w, layerX, "", "| Rule 961 | 965 | Also here |\n")
	layerWant(t, w, "")

	own := "### 909. Zebra crossing\nCheck 9 is here.\n"
	layerBack(t, w)
	layerChange(t, w, layerE, "", "###\u00a0909. Decoy thing\n"+own)
	layerChange(t, w, layerX, "", "| Check 9 | 909 | Zebra crossing |\n")
	layerWant(t, w, "W12")
	for shadows, codes := range map[string]string{`steps/a.md#9 more`: "", `steps/a\tb.md#9 more`: "W12", `steps/a\nb.md#9 more`: "W12"} {
		layerBack(t, w)
		layerChange(t, w, layerE, "", own)
		layerChange(t, w, layerE, `^gate_types: planning`, "gate_types: planning\nshadows: "+shadows)
		layerWant(t, w, codes)
	}

	layerBack(t, w)
	layerChange(t, w, layerE, "", own)
	layerChange(t, w, layerX, "", "| Check 9 | 909 | Giraffe |\n| Check 78 | 978 | Zebra crossing |\n")
	layerWant(t, w, "")
	layerChange(t, w, layerX, "Giraffe", "Zebra crossing")
	layerWant(t, w, "W12")
	layerChange(t, w, layerX, `^\| Check 9 .*`, "| Check 9 | 88 | Giraffe |\n\u00a0| Check 9 | 909 | Zebra crossing |")
	if r := layerWant(t, w, "W12"); !regexp.MustCompile(`(?m)^WARN W12 \S+\.md:[1-9][0-9]*: `).Match(r.Printed) {
		t.Errorf("a citation without its line:\n%s", r.Printed)
	}
	layerChange(t, w, layerX, `^\| Check 9 [^\n]*\n[^\n]*`, "| Check 9 | 88 | Giraffe |\n\u00a0```\n| Check 9 | 909 | Zebra crossing |\n\u00a0```")
	layerWant(t, w, "W12")

	layerBack(t, w)
	layerChange(t, w, layerE, "", "### 909. Zebra crossing\n### 953. Other\nCheck 9.\n")
	if r := layerWant(t, w, ""); strings.Contains(string(r.Printed), "undecided  ") || !strings.Contains(string(r.Printed), "1 citations") {
		t.Errorf("an undecided citation is not counted:\n%s", r.Printed)
	}
	if r := layerWant(t, w, "", "--check-refs"); !strings.Contains(string(r.Printed), "undecided  "+layerE+":13: ") {
		t.Errorf("--check-refs does not list it:\n%s", r.Printed)
	}
	// Not counted: a citation that says it is core's, and one of a number the project has no check at.
	layerChange(t, w, layerE, `^Check 9\.$`, "Core's Check 9.\nMore.\nCheck 5 too.")
	if r := layerWant(t, w, ""); strings.Contains(string(r.Printed), "citations") {
		t.Errorf("a citation that can only be core's is counted:\n%s", r.Printed)
	}
	layerChange(t, w, layerE, `^Core's Check 9\.$`, "Check 9.")
	layerChange(t, w, layerO, `Validation Checklist$`, "9. Every finding")
	layerChange(t, w, layerO, "", "Check 9.\n")
	if r := layerWant(t, w, ""); !strings.Contains(string(r.Printed), "1 citations") {
		t.Errorf("a citation of what the override replaces is not taken as core's:\n%s", r.Printed)
	}
}

// layerPreparing is the testing.TB that layerFiles asks for where no test is: in a preparation.
type layerPreparing struct{ testing.TB }

func (layerPreparing) Helper()           {}
func (layerPreparing) Fatal(said ...any) { panic(fmt.Sprint(said...)) }

// layerShallow is a clone of depth 1, in the place sub, of two commits that hold layerFiles: a shape.
var layerShallow = basetest.Prepare(func(m *basetest.Making) error {
	root := m.World.Root
	for p, text := range layerFiles(layerPreparing{}) {
		at := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
			return err
		}
	}
	as := []string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q"}
	for _, args := range [][]string{{"add", "-f", "."}, append(slices.Clone(as), "-m", "base"), append(slices.Clone(as), "--allow-empty", "-m", "two"),
		{"clone", "-q", "--depth", "1", "file://" + root, m.Place("sub")}} {
		if out := base.Git(m.World, root, args...); out.Err != nil || out.Exit != 0 {
			return fmt.Errorf("git %q: %v %s", args, out.Err, out.Stderr)
		}
	}
	return nil
}, basetest.Installed())

// What git says: a base_sha that is a commit of the project, what is tracked, and no history to read.
func TestLayerEntriesGit(t *testing.T) {
	t.Parallel()
	sound, wrong := layerWorld(t), layerWorld(t)
	w := sound
	sha := strings.TrimRight(artpathRunGit(t, w.Root, "rev-parse", "HEAD"), "\n")
	layerChange(t, w, layerO, `abcdef1`, sha[:10])
	if r := layerWant(t, w, "E2"); !strings.Contains(r.Findings[0].Text, `"base"`) {
		t.Errorf("the commit is not named: %s", r.Findings[0].Text)
	}

	// git is asked about nothing but small hex digits: of this one it would say that it cannot answer.
	layerBack(t, w)
	layerChange(t, w, layerO, `abcdef1`, "@{99999}")
	layerWant(t, w, "E1")

	layerBack(t, w)
	fresh := layerSkill + "/extensions/new.md"
	artpathPut(t, w.Root, fresh, strings.Replace(layerFiles(t)[layerD], "id: old", "id: new", 1))
	layerWant(t, w, "")
	if err := os.Remove(filepath.Join(w.Root, fresh)); err != nil {
		t.Fatal(err)
	}

	artpathRunGit(t, wrong.Root, "rm", "-q", "--cached", layerTool)
	layerWant(t, wrong, "E18")

	// An inherited GIT_DIR names another repository: neither is judged, whichever of the two is wrong.
	for _, c := range []struct{ judged, named base.World }{{sound, wrong}, {wrong, sound}} {
		w := basetest.Inherit(c.judged, "GIT_DIR", c.named.Root+"/.git")
		if r := base.Call(w, LayerVerb); r.Exit != 2 || !strings.Contains(string(r.Printed)+string(r.PrintedErr), "GIT_DIR names "+c.named.Root) {
			t.Errorf("under another repository's GIT_DIR: exit %d %s%s", r.Exit, r.Printed, r.PrintedErr)
		}
	}

	for _, call := range []string{"--is-inside-work-tree", "--is-shallow-repository", "ls-files", "-p", "--verify"} {
		w := sound
		w.Run = func(c base.Cmd) base.Out {
			if slices.Contains(c.Argv, call) {
				return base.Out{Exit: 7}
			}
			return sound.Run(c)
		}
		if r := base.Call(w, LayerVerb); r.Exit != 2 {
			t.Errorf("git %s failed: exit %d", call, r.Exit)
		}
	}

	layerShallow.Copy(t, basetest.At("sub", filepath.Join(wrong.Root, "sub")))
	if r := layerWant(t, wrong, "E16", "sub"); !strings.Contains(r.Findings[0].Text, "shallow") {
		t.Errorf("a shallow clone is not named: %v", r.Findings)
	}
	artpathPut(t, wrong.Root, ".git/HEAD", "zebra\n")
	if r := base.Call(wrong, LayerVerb); r.Exit != 2 {
		t.Errorf("a repository git cannot read: exit %d", r.Exit)
	}

	if err := os.RemoveAll(filepath.Join(w.Root, ".git")); err != nil {
		t.Fatal(err)
	}
	if r := layerWant(t, w, "E16"); !strings.Contains(string(r.Printed), "NOT JUDGED: E2") {
		t.Errorf("what was not judged is not named:\n%s", r.Printed)
	}
	layerChange(t, w, layerM, `^(scripts/ai-dlc-local/)`, "${1}no-")
	layerWant(t, w, "E16 E18")
}

// What cannot be read ends in exit 2, after everything else was judged; nothing false is said on its account.
func TestLayerEntriesUnread(t *testing.T) {
	t.Parallel()
	w := layerAsked(layerWorld(t))
	for _, c := range []struct{ path, with, codes string }{
		{layerE, "a\x00b\n", "E8"}, {layerE, "caf\xe9\n", "E8"}, {layerO, "\xff\n", ""}, {layerG, "\xff\n", "E8"},
		{layerC, "\xff\n", "E8"}, {layerN, "\xff\n", "E8"}, {layerX, "\xff\n", "E8"}, {layerM, "\xff\n", "E8"},
	} {
		layerBack(t, w)
		layerChange(t, w, layerO, `^reason:.*\n`, "")
		layerChange(t, w, c.path, "", c.with)
		r := base.Call(w, LayerVerb)
		if r.Exit != 2 || layerCodes(r) != c.codes || r.Values["unreadable"] != "1" || !strings.Contains(string(r.PrintedErr), c.path) {
			t.Errorf("%s %q: exit %d, codes %q, unreadable %s\n%s", c.path, c.with, r.Exit, layerCodes(r), r.Values["unreadable"], r.PrintedErr)
		}
	}
	layerBack(t, w)
	linked := filepath.Join(w.Root, layerSkill, "extensions/linked")
	if err := os.Symlink(filepath.Join(w.Root, layerSkill, "steps"), linked); err != nil {
		t.Fatal(err)
	}
	if r := base.Call(w, LayerVerb); r.Exit != 2 {
		t.Errorf("a linked directory among the entries: exit %d", r.Exit)
	}
	if err := os.Remove(linked); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{layerSkill + "/artifact-path-grammar.md", ".claude/schemas/sprint-status.json"} {
		if err := os.Remove(filepath.Join(w.Root, p)); err != nil {
			t.Fatal(err)
		}
		if r := base.Call(w, LayerVerb); r.Exit != 2 {
			t.Errorf("without %s: exit %d", p, r.Exit)
		}
		layerBack(t, w)
	}
	layerWant(t, w, "")
	for _, p := range []string{layerSkill + "/extensions/checks", layerSkill + "/steps", ".claude", ".claude/hooks", ".claude/hooks/ai-dlc-one." + "sh", ".claude/skills", "scripts"} {
		artpathShut(t, w.Root, p, func() {
			if r := base.Call(w, LayerVerb); r.Exit != 2 {
				t.Errorf("%s is shut: exit %d", p, r.Exit)
			}
		})
	}
	if err := os.Symlink("nowhere.md", filepath.Join(w.Root, layerSkill, "extensions/gone.md")); err != nil {
		t.Fatal(err)
	}
	if r := base.Call(w, LayerVerb); r.Exit != 2 {
		t.Errorf("an entry that is a link to nothing: exit %d", r.Exit)
	}
}

// Files that are not there, a linked entry, the Values, and where the tree is taken from.
func TestLayerEntriesTree(t *testing.T) {
	t.Parallel()
	w := layerAsked(layerWorld(t, basetest.In("sub/dir")))
	for path, codes := range map[string]string{layerC: "E17", layerN: "", layerM: "W10", layerX: ""} {
		if err := os.Remove(filepath.Join(w.Root, path)); err != nil {
			t.Fatal(err)
		}
		if r := layerWant(t, w, codes); r.Values["unclaimed"] != "" {
			t.Errorf("without %s: unclaimed %q", path, r.Values["unclaimed"])
		}
		layerBack(t, w)
	}
	artpathPut(t, w.Root, ".claude/hooks/other."+"sh", "\xff\n") // nobody's but the project's: not read
	if r := layerWant(t, w, ""); strings.Contains(string(r.Printed), "NOT JUDGED") || strings.Contains(string(r.Printed), "no clause for") {
		t.Errorf("a sound project has something to say:\n%s", r.Printed)
	}

	layerChange(t, w, layerN, `^consumer_machinery_home:.*\n`, "")
	layerChange(t, w, layerM, `^scripts/ai-dlc-local/.*`, "none")
	layerWant(t, w, "E18")

	layerBack(t, w)
	// Another project is judged by its own declarations, not by the caller's.
	from, _ := basetest.World(t, basetest.Installed())
	if err := os.RemoveAll(from.Root + "/.claude/schemas"); err != nil {
		t.Fatal(err)
	}
	layerWant(t, from, "", w.Root)

	at := filepath.Join(w.Root, layerE)
	if err := os.Rename(at, at+".txt"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("good.md.txt", at); err != nil {
		t.Fatal(err)
	}
	layerWant(t, w, "")
	layerChange(t, w, layerE, `kind: check`, "kind: zebra")
	layerWant(t, w, "E10 E14")
	if err := os.Remove(at); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(at + ".txt"); err != nil {
		t.Fatal(err)
	}

	layerBack(t, w)
	layerChange(t, w, layerE, `^conforms_to:.*`, "conforms_to: 1")
	layerChange(t, w, layerO, `^conforms_to:.*\n`, "")
	layerChange(t, w, layerC, `^    code: W6$`, "    code: W66")
	r := layerWant(t, w, "E17 W6", "../..")
	if !strings.Contains(string(r.Printed), "no clause for W6") {
		t.Errorf("the older contract is not named:\n%s", r.Printed)
	}
	clauses, err := LayerClauses(layerFiles(t)[layerC])
	if err != nil {
		t.Fatal(err)
	}
	owed := regexp.MustCompile(`read against: ([^.]*)\. `).FindStringSubmatch(string(r.Printed))
	for _, c := range clauses {
		if owed == nil || slices.Contains(strings.Split(owed[1], " "), c.ID) != (c.Since > 1) {
			t.Errorf("%s, of version %d: the clauses owed are %q", c.ID, c.Since, owed)
			break
		}
	}
	for k, v := range map[string]string{"errors": "1", "warnings": "1", "unreadable": "0", "entries": "3", "behind": "1", "undeclared": "1", "unclaimed": "W6"} {
		if r.Values[k] != v {
			t.Errorf("value %s is %q, want %q", k, r.Values[k], v)
		}
	}

	for _, args := range [][]string{{"--refs"}, {""}, {"../..", "../.."}, {"nowhere"}} {
		if r := base.Call(w, LayerVerb, args...); r.Exit != 2 {
			t.Errorf("%q: exit %d", args, r.Exit)
		}
	}
	for _, opts := range [][]basetest.Option{nil, {basetest.Installed()}} {
		w, _ := basetest.World(t, opts...)
		if err := os.RemoveAll(filepath.Join(w.Root, layerSkill)); err != nil {
			t.Fatal(err)
		}
		r := base.Call(w, LayerVerb)
		artpathWant(t, r, 0, "SKIP", "")
		if !strings.Contains(string(r.Printed), "EXAMINED NOTHING") {
			t.Errorf("nothing was judged and it does not say so:\n%s", r.Printed)
		}
		artpathWant(t, base.Call(w, LayerVerb, w.Root), 2, "", "")
	}
	w, _ = basetest.World(t, basetest.Installed())
	for p, text := range layerFiles(t) {
		if !strings.Contains(p, "/good.md") && p != layerD {
			artpathPut(t, w.Root, p, text)
		}
	}
	artpathRunGit(t, w.Root, "add", "-f", ".")
	layerWant(t, w, "")
	for _, p := range []string{layerSkill + "/extensions", ".claude/hooks", ".claude"} {
		artpathPlain(t, w.Root, p)
		if r := base.Call(w, LayerVerb); r.Exit != 0 {
			t.Errorf("a plain file named %s: exit %d\n%s%s", p, r.Exit, r.Printed, r.PrintedErr)
		}
	}
}

// An anchor with a tab that holds a heading stands for that whole section, as one with a blank does; one that a heading
// holds is no heading's name. Either way the entry is refused.
func TestLayerAnchorTab(t *testing.T) {
	t.Parallel()
	const core = "# One\n## Part two\n"
	for _, c := range []struct {
		anchor, text, heading string
		arm                   LayerArm
	}{
		{"Part two and more", core, "Part two", LayerArmReverse},
		{"Part two\tand more", core, "Part two", LayerArmReverse},
		{"Part\ttwo and more", core, "Part two", LayerArmReverse},
		{"Part two \t and more", core, "Part two", LayerArmReverse},
		{"Part two and more", core + "## Part two and more\n", "", LayerArmForward},
		{"Part two\tand more", core + "## Part two and more\n", "", LayerArmNone},
		{"Part two", core, "", LayerArmForward},
		{"Part\ttwo", core, "", LayerArmNone},
		{"--\tPart two", core, "", LayerArmNone},
		{"\t", core, "", LayerArmNone},
	} {
		if arm, heading := LayerAnchorArm(c.anchor, c.text); arm != c.arm || heading != c.heading {
			t.Errorf("%q in %q: %v, %q; want %v, %q", c.anchor, c.text, arm, heading, c.arm, c.heading)
		}
	}
	for anchor, refused := range map[string]bool{"Part two": false, "Part\ttwo": true, "--\tPart two": true, "Part two\tand more": true, "zz\tPart two": true} {
		text := map[string]layerMaybe{"a.md": {There: true, Text: core}}
		var shadows, extends layerAnswer
		shadows.override(layerInput{Targets: text}, layerDoc{Path: "o.md", Text: "---\nshadows: a.md#" + anchor + "\nbase_sha: abcdef1\nreason: r\n---\n"})
		extends.placement(layerDoc{Path: "e.md", Text: "---\nextends: \"#" + anchor + "\"\n---\n"}, "check", "a.md", core)
		for rule, a := range map[string]layerAnswer{"E7": shadows, "E11": extends} {
			if refused != (len(a.Errors) > 0) || len(a.Errors) > 1 || refused && a.Errors[0].Rule != rule {
				t.Errorf("%s, %q: %v, want refused %v", rule, anchor, a.Errors, refused)
			}
		}
	}
}

// The escapes of an anchor are read as the awk of macOS reads them, once for the value and once for the anchor.
func TestLayerAnchorEscapes(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		`plain`: "plain", `a\az`: "a\az", `a\bz`: "a\bz", `a\fz`: "a\fz", `a\nz`: "a\nz", `a\rz`: "a\rz", `a\tz`: "a\tz", `a\vz`: "a\vz",
		`a\\z`: `a\z`, `a\\\\tz`: `a\\tz`, `a\"z`: `a"z`, `a\/z`: "a/z", `a\_z`: "a_z", `a\qz`: "aqz", `a\x41z`: "ax41z", `a\u0041z`: "au0041z",
		`a\7z`: "a\az", `a\40z`: "a z", `a\040z`: "a z", `a\0401z`: "a 1z", `a\8z`: "a\bz", `a\89z`: "aIz", `a\18z`: "a\x10z", `a\999z`: "a\x91z",
		`a\777z`: "a\xffz", `a\0z`: "a\x00z", `a\400z`: "a\x00z", `a\`: `a\`, `\`: `\`, "a\\\u00e9z": "a\u00e9z",
	} {
		if got := LayerUnescape(in); got != want {
			t.Errorf("%q is read as %q, want %q", in, got, want)
		}
	}
	for value, want := range map[string][]LayerPart{
		`a.md#One two, #Three`:      {{"a.md", "One two"}, {"a.md", "Three"}},
		`a.md#One\054 #Three`:       {{"a.md", "One"}, {"a.md", "Three"}},
		`a\056md\043One\ttwo\040\t`: {{"a.md", "One\ttwo"}},
		`a.md#snake\_case`:          {{"a.md", "snake_case"}},
		`a.md#One\\ttwo`:            {{"a.md", `One\ttwo`}},
	} {
		if got := LayerShadowParts(value); !slices.Equal(got, want) {
			t.Errorf("%q has the parts %q, want %q", value, got, want)
		}
	}
	const core = "# One\n### Read the plan\n"
	for _, c := range []struct {
		anchor, text, heading string
		arm                   LayerArm
	}{
		{`Read the plan`, core, "", LayerArmForward},
		{`Read\the plan`, core, "", LayerArmNone},
		{`Read\040the plan`, core, "", LayerArmForward},
		{`Read\tthe plan`, core, "", LayerArmForward},
		{`Read\tthe plan with more`, core, "Read the plan", LayerArmReverse},
		{`Read\nthe plan`, core, "", LayerArmForward},
		{"Read\nthe plan", core, "", LayerArmNone},
		{"Read the plan\nwith more", core, "", LayerArmNone},
		{`Read the plan\0`, core, "", LayerArmNone},
		{"Read the plan\x00", core, "", LayerArmNone},
		{`Read\377the plan`, core, "", LayerArmNone},
		{`Read\377the plan with more`, core, "Read the plan", LayerArmReverse},
		{`Read\303\251the plan`, core, "", LayerArmForward},
		{`snake\_case`, "## snake\\_case\n", "", LayerArmForward},
		{"Read\u212athe plan", core, "", LayerArmNone},
		{"Read\u212athe plan with more", core, "Read the plan", LayerArmReverse},
		{"Read\u0130the plan with more", core, "Read the plan", LayerArmReverse},
		{"Read the plan with more", "## Read\u212athe plan\n", "Read\u212athe plan", LayerArmReverse},
		{"Read the plan\u212a", core, "Read the plan", LayerArmReverse},
		{"Read \u212a the plan", "## Read \u0130 the plan\n", "", LayerArmNone},
		{"Read \u0130 the plan", "## Read \u0130 the plan\n", "", LayerArmForward},
		{"\u212aelvin and more", "## Kelvin\n", "Kelvin", LayerArmReverse},
		{"\u0130stanbul and more", "## Istanbul\n", "Istanbul", LayerArmReverse},
		{"\u212aelvin", "## Kelvin\n", "", LayerArmNone},
		{"Read the plan", "## plan\n## Read\u212athe plan\n", "plan", LayerArmReverse},
		{"abc and more", "## \u212aabc\n", "", LayerArmNone},
		{"abcd and more", "## \u212aabcd\n", "\u212aabcd", LayerArmReverse},
		{"Read\u212athe plan", core + "## Read\u212athe plan\n", "", LayerArmForward},
		{"\u212a", core, "", LayerArmNone},
		{"\u212a", "## \u212a more\n", "", LayerArmNone},
		{"Read the plan", "## \u212a\n", "", LayerArmNone},
	} {
		if arm, heading := LayerAnchorArm(c.anchor, c.text); arm != c.arm || heading != c.heading {
			t.Errorf("%q in %q: %v, %q; want %v, %q", c.anchor, c.text, arm, heading, c.arm, c.heading)
		}
	}
	for anchor, refused := range map[string]bool{"Read the plan": false, `Read\the plan`: true, `Read\\the plan`: true, `Read\040the plan`: false, "Read the plan\\n": true} {
		var shadows, extends layerAnswer
		shadows.override(layerInput{Targets: map[string]layerMaybe{"a.md": {There: true, Text: core}}}, layerDoc{Path: "o.md", Text: "---\nshadows: a.md#" + anchor + "\nbase_sha: abcdef1\nreason: r\n---\n"})
		extends.placement(layerDoc{Path: "e.md", Text: "---\nextends: \"#" + anchor + "\"\n---\n"}, "check", "a.md", core)
		for rule, a := range map[string]layerAnswer{"E7": shadows, "E11": extends} {
			if refused != (len(a.Errors) > 0) || len(a.Errors) > 1 || refused && a.Errors[0].Rule != rule {
				t.Errorf("%s, %q: %v, want refused %v", rule, anchor, a.Errors, refused)
			}
		}
	}
	// A file's name is cut in the shell at a tab, a line end and a NUL, so what it would open is another file.
	for name, held := range map[string]string{`a.md`: "a.md", `a\056md`: "a.md", `a\tb.md`: "a\tb.md", "a\tb.md": "a\tb.md", `a\nb.md`: "a\nb.md", `a.md\0`: "a.md\x00"} {
		var a layerAnswer
		a.override(layerInput{Targets: map[string]layerMaybe{held: {There: true, Text: core}}}, layerDoc{Path: "o.md", Text: "---\nshadows: " + name + "#Read the plan\nbase_sha: abcdef1\nreason: r\n---\n"})
		if refused := held != "a.md"; refused != (len(a.Errors) > 0) || len(a.Errors) > 1 || refused && a.Errors[0].Rule != "E3" {
			t.Errorf("a file named %q: %v, want refused %v", name, a.Errors, refused)
		}
	}
}

func TestLayerGrammars(t *testing.T) {
	t.Parallel()
	for id, want := range map[string]string{"5": "905", "0b": "900b", "5c-table": "905c-table", "899": "9899", "AP": "XAP", "H1": "XH1",
		"900": "", "1200": "", "XAP": "", "": "", "0900": "", "99999999999999999999": "a shorter number from 900 on"} {
		got, out := LayerOutOfBand(id)
		if got != want || out != (want != "") {
			t.Errorf("%q: %q, %v; want %q", id, got, out, want)
		}
		if again, still := LayerOutOfBand(got); out && !strings.Contains(got, " ") && still {
			t.Errorf("%q: the name offered, %q, is out of range itself (%q)", id, got, again)
		}
	}
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"local tree freshness", "local tree freshness pi s259 1 addendum", true}, {"smoke", "smoke test coverage", false},
		{"smoke test evidence deploy validate gate only", "smoke test coverage for user facing changes", false}, {"", "", false}, {"the gate", "the gate", false},
	} {
		if layerSameTitle(c.a, c.b) != c.want || layerSameTitle(c.b, c.a) != c.want {
			t.Errorf("%q and %q: not %v", c.a, c.b, c.want)
		}
	}
	for in, want := range map[string]string{"**A `B`** -- c": "a b c", "\u212a": "", "\u212ax": "\x01x", "caf\u00e9 1": "caf 1", " ": "", "f`o`*o*": "foo"} {
		if got := LayerNorm(in); got != want {
			t.Errorf("LayerNorm(%q) is %q, want %q", in, got, want)
		}
	}
	for _, c := range []struct {
		anchor, text, heading string
		arm                   LayerArm
	}{
		{"Two", "# One\ntwo\n## Part two\n", "", LayerArmForward},
		{"Two", "# One\ntwo\n", "", LayerArmNone},
		{"Part two and more", "# One\n## Part two\n### More\n", "Part two", LayerArmReverse},
		{"The one and more", "# One\n", "", LayerArmNone},
		{"Part two", "## Part two\n", "", LayerArmForward},
		{"Part\ttwo", "## Part two\n", "", LayerArmNone},
		{"--\tPart two", "## Part two\n", "", LayerArmNone},
	} {
		if arm, heading := LayerAnchorArm(c.anchor, c.text); arm != c.arm || heading != c.heading {
			t.Errorf("%q in %q: %v, %q", c.anchor, c.text, arm, heading)
		}
	}
	for in, want := range map[string]string{"0": "900", "00": "900", "7": "907", "007": "907", "31": "931", "123": "9123", "99999999999999999999": "999999999999999999999"} {
		if got := layerBand(in); got != want {
			t.Errorf("%s in the project's range is %s, want %s", in, got, want)
		}
	}
	for text, want := range map[string]int{"### 950. Ours\n": 0, "Text.\n": 1} {
		var a layerAnswer
		if a.live(layerInput{Extensions: []layerDoc{{Path: "a.md", Text: text}}}); len(a.Errors) != want {
			t.Errorf("%q alone: %v", text, a.Errors)
		}
	}
	for hooks, want := range map[string]int{"a.md": 1, "a.md more": 0, "a.md ": 0, "": 0} {
		var a layerAnswer
		ids, _ := a.live(layerInput{Unread: true, Extensions: []layerDoc{{Path: "b.md", Text: "---\nhooks: " + hooks + "\n---\n"}},
			Targets: map[string]layerMaybe{"a.md": {There: true, Text: "### 9. Title\n"}}})
		if len(ids) != want {
			t.Errorf("hooks %q: %q still there, want %d", hooks, ids, want)
		}
	}
	if got := LayerShadowParts(" a.md # One , #Two,b.md"); !slices.Equal(got, []LayerPart{{"a.md", "One"}, {"a.md", "Two"}, {"b.md", ""}}) {
		t.Errorf("%q", got)
	}
}
