package release

import (
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

func TestRepoTaught(t *testing.T) {
	const table = "In-Flight Teammates: `agent | status`; `status`\n"
	columns := []string{"agent", "status"}
	far := strings.Repeat("\n", repoStatusSpan)
	for _, c := range []struct{ name, in, want string }{
		{"agree", table + "`on` `off`\n", ""},
		{"not taken", table + "`on` `off` `idle`\n", "I110 f:2"},
		{"not taught", table + "`on`\n", "I110 " + repoSkillDir},
		{"six lines on", table + "`on` `off`" + far[2:] + "\n`idle`\n", "I110 f:7"},
		{"seven lines on", table + "`on` `off`" + far + "`idle`\n", ""},
		{"a bare mention opens nothing", table + "`on` `off`\n" + far + "the In-Flight row\n`idle`\n", ""},
		{"over a line end", table + "`on` `off`\n" + far + "the In-Flight\n  **Teammates**\n`idle`\n", "I110 f:11"},
		{"with the word status", table + "`on` `off`\n" + far + "In-Flight Status\n`idle`\n", "I110 f:10"},
		{"words that are no status", table + "`on` `off` `Idle` `a b` `x_y` `é` `` `1a` `open\n", ""},
		{"another schema is no column list", table + "`on` `off`\n`idle | status`\n`idle`\n", "I110 f:4"},
		{"backslashes before the marks", "\\`In-Flight\\` Teammates: \\`on\\` `off` \\`idle\\`\n", "I110 f:1"},
		{"after a span that began on the line above", table + "`on` `off` `a\nend` then `idle` x\n", "I110 f:3"},
		{"the second name on the line", table + "`on` `off`\n" + far + "In-Flight work: the In-Flight Teammates table\n`idle`\n", "I110 f:10"},
		{"a program of ours", table + "`on` `off`\n**The In-Flight Teammates row at dispatch.** The inflight-row check of `ai-dlc-hook` writes\nthe row, `ai-dlc` `ai-dlc-push` `ai-dlc-release` `ai-dlc-update` too\n", ""},
		{"a word that is nearly a program", table + "`on` `off` `ai-dlcs`\n", "I110 f:2"},
		{"a word with a program's name in it", table + "`on` `off` `x-ai-dlc-hook`\n", "I110 f:2"},
		{"a word that opens as a program's name", table + "`on` `off` `ai-dlc-paused`\n", "I110 f:2"},
		{"a program's name and more", table + "`on` `off` `ai-dlc-hooked`\n", "I110 f:2"},
		{"a story key", "In-Flight Teammates: `agent | status`; `on` `off`\nrole or deliverable cell. A cell names a story by its key, `story <epic>.<index>` or `story-<epic>-<index>`;\na bare `2.1` or `s320-2-1` there names none.\n", ""},
		{"a word that is nearly a story key", table + "`on` `off` `s320`\n", "I110 f:2"},
		{"a story key with a part missing", table + "`on` `off` `s320-2`\n", "I110 f:2"},
		{"a story key with a part too many", table + "`on` `off` `s320-2-1-1`\n", "I110 f:2"},
		{"a story key and more", table + "`on` `off` `s320-2-1x`\n", "I110 f:2"},
		{"a story key after a letter", table + "`on` `off` `is320-2-1`\n", "I110 f:2"},
	} {
		f, err := repoTaught([]repoFile{{"f", c.in}}, columns, []string{"on", "off"})
		if got := found(f); got != c.want || err != nil {
			t.Errorf("%s: %q %v", c.name, got, err)
		}
	}
	if _, err := repoTaught([]repoFile{{"f", "In-Flight Teammates `on`\n"}}, []string{"status"}, []string{"on"}); err == nil {
		t.Error("no row schema, and it passed")
	}
}

func TestRepoColumns(t *testing.T) {
	for in, want := range map[string]string{
		"`x | y`\nIn-Flight rows:\n\n`a` `agent |\tb` `agent-1 | status |`\n`c | d`\n": "agent-1,status",
		"In-Flight\n\n\n\n\n`a|b`\n": "a,b", "In-Flight\n\n\n\n\n\n`a|b`\n": "", "In-Flight `a|b`": "a,b", "In-Flight `A|b`": "", "": "",
	} {
		if got := strings.Join(repoColumns(in), ","); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestRepoBanned(t *testing.T) {
	for in, want := range map[string]string{
		"Rule 8: 2+ passes\n":                        "I96 f:1",
		"the Adversarial Review takes 3 pass\n":      "I96 f:1",
		"RULE 8 ends after 2\tPASSES.\n":             "I96 f:1",
		"Rule 8: 2\u00a0passes\n":                    "I96 f:1",
		"Rule 8: 2\u2003passes\n":                    "I96 f:1",
		"after 13 passes, 12 hours\n":                "",
		"Rule 8 has 2 passengers\n":                  "",
		"Rule 8\n2 passes\n":                         "",
		"publish (`git push`).\n":                    "I100 f:1",
		"never a bare `git push`\n":                  "",
		"publish (`git push -u origin HEAD`)\n":      "",
		"move it to a dated archive\n":               "I102 f:1",
		"Into a *dated* archive\n":                   "I102 f:1",
		"move it into a\ndated archive\n":            "I102 f:2",
		"158 dated archives, or one dated archive\n": "",
		"onto a dated archive\n":                     "I102 f:1",
		"send all in one message\n":                  "I119 f:1",
		"In **a single**\n  message.\n":              "I119 f:2",
		"in one message\nand on\n":                   "I119 f:1",
		"in one message\nin one message\n":           "I119 f:1 / I119 f:2",
		"within one message, in one messages\n":      "",
		"in the SAME message\n":                      "",
		"in one\n\nmessage\n":                        "",
		"in\u00a0one message\n":                      "",
		"":                                           "",
		"\xff in one message \xff (`git push`)\r\n":  "I100 f:1 / I119 f:1",
	} {
		if got := found(repoBanned(repoFile{"f", in})); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestRepoBareFixes(t *testing.T) {
	for in, want := range map[string]string{
		"Fix all findings.\n":                                        "I90 f:1",
		"Then apply the two small improvements now.\n":               "I90 f:1",
		"Ask \"is it so?\" Just fix it.\n":                           "I90 f:1",
		"Do it. **Resolve any mismatch** here\n":                     "I90 f:1",
		"- a\n- Read on.\n  Correct the gaps.\n":                     "I90 f:2",
		"Fix\u00a0all\tfindings\n":                                   "I90 f:1",
		"-\u00a0Fix all gaps.\n":                                     "I90 f:1",
		"Fix all\nfindings.\n":                                       "I90 f:1",
		"Fix findings one. Fix findings two.\n":                      "I90 f:1 / I90 f:1",
		"Fix all findings: dispatch it.\n":                           "",
		"Fix all findings as `Dev`.\n":                               "",
		"Fix all findings as dev.\n":                                 "I90 f:1",
		"Fix all findings (Rule 28(a)).\n":                           "",
		"Fix all findings. <!-- inline-ok: one word -->\n":           "",
		"Fix all findings. <!-- inline-ok: -->\n":                    "I90 f:1 / I90 f:1",
		"Fix all findings. <!-- note: x --> <!-- inline-ok: y -->\n": "",
		"Fix all findings. <!-- note: x -->\n":                       "I90 f:1",
		"Route it back to them. Fix all findings.\n":                 "",
		"Fix all findings.\n\nA teammate waits.\n":                   "I90 f:1",
		"Fix it.\n":             "",
		"Simply resolve them\n": "I90 f:1",
		"Just fix items\n":      "",
		"Update the file. Apply the plan of one two three findings\n": "",
		"Apply fixtures\n":                    "",
		"We fix all findings.\n":              "",
		"See 4. Fix all findings\n":           "",
		"# Fix all findings\n":                "",
		"```\nFix all findings\n```\n":        "",
		"  ```\nx\n  ```\nFix all findings\n": "I90 f:4",
	} {
		if got := found(repoBareFixes(repoFile{"f", in}, []string{"dev"})); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestRepoSentences(t *testing.T) {
	got := repoSentences("One. *Two!* v1.2 is 3. x U.S. y \u201cWhy?\u201d No.")
	if want := []string{"One.", "Two!* v1.2 is 3. x U.S. y \u201cWhy?\u201d", "No."}; !reflect.DeepEqual(got, want) {
		t.Errorf("%q", got)
	}
}

func TestRepoSessionKeys(t *testing.T) {
	for in, want := range map[string]string{
		"---\nname: a\ndescription: b\nargument-hint: c\ndisable-model-invocation: d\nuser-invocable: e\n---\neffort: high\n": "",
		"---\nname: a\neffort: high\n--- \n":                "I114 f:3",
		"---\r\nmodel: x\r\n---\r\n":                        "I114 f:2",
		"---\nname: a\n  effort: x\n# model: y\n- z\n---\n": "",
		"---\nNAME: a\n---\n":                               "I114 f:2",
		"---\nname: a\n":                                    "I114 f:1",
		"effort: high\n":                                    "",
		"":                                                  "",
	} {
		if got := found(repoSessionKeys(repoFile{"f", in})); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

// TestRepoProseRules runs the four prose rules on trees: an empty one is no pass, and one bad file is found.
func TestRepoProseRules(t *testing.T) {
	w, _ := basetest.World(t)
	run := func() (all string, bad int) {
		for _, r := range repoMapRulesC()[4:] {
			f, err := r.Judge(newRepoTree(w))
			if err != nil {
				bad++
			}
			all += found(f) + "|"
		}
		return all, bad
	}
	if all, bad := run(); bad != 4 || all != "||||" {
		t.Errorf("an empty tree: %q, %d not judged", all, bad)
	}
	put(t, w, repoSkillFile, "---\neffort: x\n---\n\nJust fix it.\n\nIn-Flight Teammates\n`in-flight` `stopped` `delivered-reachable` `x`\n")
	put(t, w, repoRouteStep, "In-Flight Teammates `a | status`\n")
	put(t, w, repoStepsDir+"/a"+repoMD, "Fix all findings, `dev`.\nFix all findings, `deep`.\n\nFix all findings, `deep`.\n")
	put(t, w, repoRolesDir+"/dev"+repoMD, "x\n")
	put(t, w, repoRolesDir+"/sub/deep"+repoMD, "in one message\n")
	put(t, w, "templates/Q"+repoMD+".template", "to a dated archive\n")
	put(t, w, "templates/other", "to a dated archive\nrule 8: 2 passes\n")
	put(t, w, "core/skills/a.yaml", "in one message, rule 8: 2 passes\n")
	put(t, w, "core/x/y"+repoMD, "to a dated archive\nrule 8: 2 passes\n")
	put(t, w, "core/fixtures/f/y"+repoMD, "to a dated archive\n(`git push`)\n")
	put(t, w, "core/x/z"+repoMD, "(`git push`)\n")
	want := "I110 " + repoSkillFile + ":8|I119 " + repoRolesDir + "/sub/deep" + repoMD + ":1 / I102 templates/Q" + repoMD + ".template:1 / " +
		"I96 core/skills/a.yaml:1 / I96 templates/other:2 / I100 core/fixtures/f/y" + repoMD + ":2 / I100 core/x/z" + repoMD + ":1 / I102 core/x/y" + repoMD + ":1|I90 " +
		repoStepsDir + "/a" + repoMD + ":4 / I90 " + repoSkillFile + ":5|I114 " + repoSkillFile + ":2|"
	if all, bad := run(); all != want || bad != 0 {
		t.Errorf("%q, %d not judged", all, bad)
	}
}

func TestRepoStatusAnchor(t *testing.T) {
	for in, want := range map[string]bool{"In-Flight Teammates": true, "the `In-Flight`\tTeammates": true, "In-Flight\n`Teammates` x": true, "In-Flight status": true, "In-Flight work, In-Flight Teammates": true, "In-Flight work, In-Flight\nTeammates": true,
		"In-Flight": false, "In-FlightTeammates": false, "In-Flight\nthe Teammates": false, "In-Flight\u00a0Teammates": false, "Teammates": false} {
		if got := repoStatusAnchor(strings.Split(in, "\n"), 0); got != want {
			t.Errorf("%q: %v", in, got)
		}
	}
}

// TestRepoBlocksHeading: a heading ends the block before it and is in none.
func TestRepoBlocksHeading(t *testing.T) {
	b := repoBlocks("- a\n# H\nb\nc\n")
	if len(b) != 2 || b[0] != (repoBlock{1, "a"}) || b[1] != (repoBlock{3, "b c"}) {
		t.Errorf("%+v", b)
	}
}
