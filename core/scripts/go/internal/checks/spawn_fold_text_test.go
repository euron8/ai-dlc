package checks

import (
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// Texts that can be read in two ways are refused, in every file the fold rule reads; each stands beside the
// ordinary text that is still read.
func TestSpawnFoldTexts(t *testing.T) {
	basetest.Beside(t)
	const now, old, id = "bmad-review", "bmad-review-adversarial-general", "toolu_fold_one"
	mark := "SKILL_INVOCATION" + "_PROVENANCE"
	stamp := func(skill, id string) string { return spawnFoldBody(skill, id, spawnFoldTale) }
	sub := func(s, a, b string) string {
		t.Helper()
		if !strings.Contains(s, a) {
			t.Fatalf("%q is not in the text", a)
		}
		return strings.Replace(s, a, b, 1)
	}
	own, good, arch := stamp(now, "toolu_stale"), stamp(now, id), stamp(now, "toolu_fold_arch")
	const sibling = spawnFoldSlot + "fold-architecture-aaa.md"
	type row struct {
		label, at, text string
		exit            int
	}
	rows := []row{
		{"a stale own stamp beside the old name", spawnFoldTale, own + stamp(old, id), 1},
		{"the marker on a body line", spawnFoldTale, sub(own, "lens: adv", "note: "+mark+" v1\nlens: adv") + stamp(old, id), 2},
		{"the marker on the closing line", spawnFoldTale, sub(own, mark+"_END", mark+" v1 "+mark+"_END") + stamp(old, id), 2},
		{"U+2028 on the opening line", spawnFoldTale, sub(own, " v1\n", " v1\u2028"+mark+"_END\n") + stamp(old, id), 2},
		{"U+2028 on the closing line", spawnFoldTale, sub(good, mark+"_END", "\u2028"+mark+"_END"), 2},
		{"the marker and U+2028 in prose", spawnFoldTale, "the " + mark + " v1 block\na\u2028b\n\n" + good, 0},
		{"the opening text quoted in prose", spawnFoldTale, "it opens with `<!-- " + mark + " v1`\n\n" + good, 0},
		{"a later skill with a form feed", spawnFoldTale, sub(good, "lens: adv", "skill: other\fx\nlens: adv"), 2},
		{"a no-break space after the old name", spawnFoldTale, stamp(old+"\u00a0", id), 2},
		{"a no-break space before the old name", spawnFoldTale, stamp("\u00a0"+old, id), 2},
		{"a no-break space after a stale own name", spawnFoldTale, stamp(now+"\u00a0", "toolu_stale") + stamp(old, id), 2},
		{"a tab in a stale own name", spawnFoldTale, stamp(now+"\tx", "toolu_stale") + stamp(old, id), 2},
		{"blanks and tabs around a name", spawnFoldTale, sub(good, "skill: "+now, "skill:\t "+now+" \t"), 0},
		{"text outside ASCII in another field", spawnFoldTale, sub(good, "lens: adversarial", "lens: adversarial \u2192 \u00e9"), 0},
		{"a skill with a form feed, one-shot", spawnFoldOne, sub(good, "skill: "+now, "skill: other\f"), 2},
		{"a skill with a no-break space, one-shot", spawnFoldOne, sub(good, "skill: "+now, "skill: "+now+"\u00a0"), 2},
		{"a skill behind the marker, one-shot", spawnFoldOne, sub(sub(good, "skill: "+now+"\n", ""), "findings_critical", "x: "+mark+" v1\nskill: other\nfindings_critical"), 2},
		{"a skill behind a second opening, one-shot", spawnFoldOne, sub(sub(good, "skill: "+now+"\n", ""), "findings_critical", "<!-- "+mark+" v1\nskill: other\nfindings_critical"), 2},
		{"no skill, one-shot", spawnFoldOne, sub(good, "skill: "+now+"\n", ""), 0},
		{"a sibling that cites the dispatch", sibling, arch, 1},
		{"a sibling whose id is behind the marker", sibling, sub(arch, "tool_use_id:", "x: "+mark+" v1\ntool_use_id:"), 2},
		{"a sibling opened twice around U+2028", sibling, "<!-- " + mark + " v1\u2028x " + mark + " v1\ntool_use_id: toolu_fold_arch\n" + mark + "_END -->\n", 2},
		{"a sibling with another dispatch", sibling, stamp(now, "toolu_fold_early"), 0},
	}
	for _, x := range []string{"\v", "\f", "\x1c", "\x1d", "\x1e", "\u0085", "\u2028", "\u2029"} {
		rows = append(rows, row{"a later id cut by another line end " + spawnShown(x), spawnFoldTale, sub(good, "mode: sub", "tool_use_id: stale"+x+"x\nmode: sub"), 2})
	}
	for at, text := range map[string]string{spawnFoldTale: good, spawnFoldOne: good, spawnFoldRes: arch} {
		rows = append(rows,
			row{"as it was", at, text, 0},
			row{"an earlier id with a form feed", at, sub(text, "tool_use_id:", "tool_use_id: stale\fx\ntool_use_id:"), 2},
			row{"an earlier artifact with a form feed", at, sub(text, "artifact:", "artifact: other.md\fx\nartifact:"), 2},
			row{"a lone carriage return before the id", at, sub(text, "\ntool_use_id", "\rtool_use_id"), 2},
			row{"carriage returns alone", at, strings.ReplaceAll(text, "\n", "\r"), 2},
			row{"a carriage return at the end", at, text + "\r", 2},
			row{"carriage returns with newlines", at, strings.ReplaceAll(text, "\n", "\r\n"), 0},
			row{"a NUL before the opening", at, "\x00" + text, 2})
	}
	for _, r := range rows {
		f := spawnFoldGood()
		f[r.at] = r.text
		got, c := spawnFoldRun(t, f, spawnFoldArgs("--variant", "full"))
		if got.Exit != r.exit || r.exit == 2 && c.Stderr() == "" {
			t.Errorf("%s: %s: exit %d %+v %q; want %d", r.at, r.label, got.Exit, got.Findings, c.Stderr(), r.exit)
		}
	}
}

// A variant record or a route that can be read in two ways never makes a fold not owed.
func TestSpawnFoldVariantTexts(t *testing.T) {
	basetest.Beside(t)
	head := "| Variant | Pipeline Sequence |\n|---|---|\n"
	for _, c := range []struct {
		label, snapshot, route string
		exit                   int
		outcome                string
	}{
		{"a NUL before a comment", "\x00<!--\npipeline_variant: full\n-->\npipeline_variant: bug\n", "", 2, ""},
		{"the comment with no NUL", "<!--\npipeline_variant: full\n-->\npipeline_variant: bug\n", "", 0, SpawnOutcomeNotOwed},
		{"a NUL in a step", "", "| full | prd -> [architecture\x00] |\n", 2, ""},
		{"a no-break space after the step", "", "| full | prd -> architecture\u00a0-> dev |\n", 2, ""},
		{"a no-break space in the step", "", "| full | archi\u00a0tecture |\n", 2, ""},
		{"an arrow run on to the step", "", "| full | prd \u2192architecture |\n", 2, ""},
		{"arrows, and the step", "", "| full | prd \u2192 architecture \u2192 [ui] \u2192 dev |\n", 0, SpawnOutcomePass},
		{"arrows, and no such step", "", "| full | prd \u2192 dev \u2192 **STOP** (\u00e0 suivre) |\n", 0, SpawnOutcomeNotOwed},
		{"a longer step beside arrows", "", "| full | architecture-review \u2192 dev |\n", 0, SpawnOutcomeNotOwed},
		{"a no-break space after the variant", "", "| full\u00a0 | architecture |\n| full | dev |\n", 2, ""},
		{"a no-break space after another variant", "", "| bug\u00a0 | architecture |\n| full | dev |\n", 0, SpawnOutcomeNotOwed},
	} {
		f := spawnFoldGood()
		args := spawnFoldArgs("--variant", "full")
		if c.snapshot != "" {
			f["snap.md"] = c.snapshot
			args = spawnFoldArgs("--snapshot", "snap.md")
		}
		if c.route != "" {
			f["route.md"] = head + c.route
		}
		if got, ctl := spawnFoldRun(t, f, args); got.Exit != c.exit || got.Values["outcome"] != c.outcome {
			t.Errorf("%s: %+v %q; want %d %q", c.label, got, ctl.Stderr(), c.exit, c.outcome)
		}
	}
	for text, want := range map[string]int{"sprint: 7\nvariant: bug\n": 0, "sprint: 7\nvariant: bug\n#\x00\n": 2} {
		f := spawnFoldGood()
		f["other.yaml"] = text
		if got, _ := spawnFoldRun(t, f, spawnFoldArgs("--sprint-status", "other.yaml")); got.Exit != want {
			t.Errorf("sprint status %q: %+v; want %d", text, got, want)
		}
	}
}

// A row that is the variant's number written another way, before the variant's own, makes the route unreadable,
// and a variant that holds a backslash names no row. A file with a byte that is not UTF-8 is not read.
func TestSpawnFoldVariantRows(t *testing.T) {
	head := "| Variant | Pipeline Sequence |\n|---|---|\n"
	for _, c := range []struct{ variant, route, outcome string }{
		{"7", "| 8 | architecture |\n| 7 | dev |\n", SpawnOutcomeNotOwed},
		{"7", "| 7 | dev |\n| 07 | architecture |\n", SpawnOutcomeNotOwed},
		{"7", "| 07 | architecture |\n| 7 | dev |\n", ""},
		{"7", "| 7.0 | architecture |\n| 7 | dev |\n", ""},
		{"7", "|\v7 | architecture |\n| 7 | dev |\n", ""},
		{"7", "| +nan | architecture |\n| 7 | dev |\n", ""},
		{"a/b", "| a/b | dev |\n", SpawnOutcomeNotOwed},
		{`a\\b`, `| a\\b | dev |` + "\n", ""},
		{`a\tb`, `| a\tb | dev |` + "\n", ""},
		{"full", "| full | dev |\n| bug\x85 | dev |\n", ""},
		{"full", "|\x85 full | architecture |\n| full | dev |\n", ""},
	} {
		f := spawnFoldGood()
		f["route.md"] = head + c.route
		want := 0
		if c.outcome == "" {
			want = 2
		}
		if got, ctl := spawnFoldRun(t, f, spawnFoldArgs("--variant", c.variant)); got.Exit != want || got.Values["outcome"] != c.outcome {
			t.Errorf("variant %q in %q: %+v %q; want %d %q", c.variant, c.route, got, ctl.Stderr(), want, c.outcome)
		}
	}
	for text, want := range map[string]int{"# \u00e9\npipeline_variant: bug\n": 0, "pipe\x85line_variant: full\npipeline_variant: bug\n": 2,
		"pipe\xa0line_variant: full\npipeline_variant: bug\n": 2, "pipe\xffline_variant: full\npipeline_variant: bug\n": 2} {
		f := spawnFoldGood()
		f["snap.md"] = text
		if got, ctl := spawnFoldRun(t, f, spawnFoldArgs("--snapshot", "snap.md")); got.Exit != want {
			t.Errorf("snapshot %q: %+v %q; want %d", text, got, ctl.Stderr(), want)
		}
	}
}

// A one-shot whose skill holds a backslash has no stamp, even one that writes the same skill.
func TestSpawnFoldSkillBackslash(t *testing.T) {
	for skill, want := range map[string]string{"other": SpawnOutcomePass, "o/ther.x": SpawnOutcomePass, `o\\ther`: SpawnOutcomeFindings, `o\ther`: SpawnOutcomeFindings} {
		f := spawnFoldGood()
		for _, at := range []string{spawnFoldOne, spawnFoldTale} {
			f[at] = strings.Replace(f[at], "skill: bmad-review", "skill: "+skill, 1)
		}
		got, ctl := spawnFoldRun(t, f, spawnFoldArgs("--variant", "full"))
		if got.Values["outcome"] != want || want == SpawnOutcomeFindings && (len(got.Findings) != 1 || got.Findings[0].Rule != SpawnRuleFoldStamp) {
			t.Errorf("skill %q: %+v %q; want %s", skill, got, ctl.Stderr(), want)
		}
	}
}

// Two rows of one id: every one that is compared has to give a time, and the later one-shot row counts.
func TestSpawnFoldTwoRows(t *testing.T) {
	basetest.Beside(t)
	const adversary, architect = `"role":"adversary","tool_use_id":"toolu_fold_one"`, `"role":"architect","tool_use_id":"toolu_fold_arch"`
	type row struct{ label, line, rule string }
	rows := []row{
		{"an earlier one-shot row", `"sprint":7,` + adversary + `,"ts":"2026-09-24T01:30:00Z"`, ""},
		{"a later one-shot row", `"sprint":7,` + adversary + `,"ts":"2026-09-24T09:00:00Z"`, SpawnRuleFoldArchitect},
		{"a one-shot row with no time", `"sprint":7,` + adversary, SpawnRuleFoldOneShot},
		{"another sprint's one-shot row at an odd time", `"sprint":6,` + adversary + `,"ts":"soon"`, ""},
		{"an earlier architect row", `"sprint":7,` + architect + `,"ts":"2026-09-24T01:30:00Z"`, ""},
		{"an architect row with no time", `"sprint":7,` + architect, ""},
		{"another role's row at an odd time", `"sprint":7,"role":"qa","tool_use_id":"toolu_fold_arch","ts":"2026-09-24T24:00:00Z"`, SpawnRuleFoldArchitect},
	}
	for _, ts := range []string{"2026-09-24T09:00:60Z", "2026-09-31T09:00:00Z", `2026-09-24T09:00:00Z\n`, "2026-09-24T24:00:00Z", "2026-09-24T09:60:00Z"} {
		rows = append(rows, row{"a one-shot row at " + ts, `"sprint":7,` + adversary + `,"ts":"` + ts + `"`, SpawnRuleFoldOneShot},
			row{"an architect row at " + ts, `"sprint":7,` + architect + `,"ts":"` + ts + `"`, SpawnRuleFoldArchitect})
	}
	for _, r := range rows {
		for _, first := range []bool{true, false} {
			f := spawnFoldGood()
			if line := `{"v":1,` + r.line + "}\n"; first {
				f["ledger.jsonl"] = line + f["ledger.jsonl"]
			} else {
				f["ledger.jsonl"] += line
			}
			got, ctl := spawnFoldRun(t, f, spawnFoldArgs("--variant", "full"))
			if r.rule == "" && got.Values["outcome"] != SpawnOutcomePass || r.rule != "" && (got.Exit != 1 || len(got.Findings) != 1 || got.Findings[0].Rule != r.rule) {
				t.Errorf("%s, first %v: %+v %q; want %q", r.label, first, got, ctl.Stderr(), r.rule)
			}
		}
	}
}

// A ledger row whose sprint is near the one-shot's and is not written as that integer decides nothing.
func TestSpawnFoldSprintNear(t *testing.T) {
	for sprint, want := range map[string]int{"7": 0, "7.0": 2, "7.00000000000000000001": 2, "70": 1} {
		f := spawnFoldGood()
		f["ledger.jsonl"] = strings.Replace(f["ledger.jsonl"], `"sprint":7,"role":"architect","tool_use_id":"toolu_fold_arch"`, `"sprint":`+sprint+`,"role":"architect","tool_use_id":"toolu_fold_arch"`, 1)
		if got, c := spawnFoldRun(t, f, spawnFoldArgs("--variant", "full")); got.Exit != want {
			t.Errorf("sprint %s: %+v %q; want %d", sprint, got, c.Stderr(), want)
		}
	}
}
