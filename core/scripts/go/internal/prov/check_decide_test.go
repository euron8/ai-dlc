package prov

import (
	"strings"
	"testing"
)

// judge runs the check's decision on a text.
func judge(t *testing.T, s Schema, text string, edit func(*checkInput)) checkAnswer {
	t.Helper()
	in := checkInput{Schema: s, Path: "a.md", Text: text}
	if edit != nil {
		edit(&in)
	}
	return decideCheck(in)
}

func rulesOf(a checkAnswer) string {
	var r []string
	for _, f := range a.Findings {
		r = append(r, f.Rule)
	}
	return strings.Join(r, ",")
}

func texts(a checkAnswer) string {
	var r []string
	for _, f := range a.Findings {
		r = append(r, f.Text)
	}
	return strings.Join(r, "\n")
}

func require(skill string) func(*checkInput) { return func(in *checkInput) { in.RequireSkill = skill } }
func allowMissing(in *checkInput)            { in.AllowMissing = true }
func retro(in *checkInput)                   { in.Retro = true }

// wantPass and wantRules are the two outcomes a check test asks for.
func wantPass(t *testing.T, name string, a checkAnswer) {
	t.Helper()
	if a.Exit != 0 {
		t.Errorf("%s: exit %d, want a pass; findings: %s; note: %s", name, a.Exit, texts(a), a.Note)
	}
}

func wantRules(t *testing.T, name string, a checkAnswer, rules string) {
	t.Helper()
	if a.Exit != 1 || rulesOf(a) != rules {
		t.Errorf("%s: exit %d rules %q, want exit 1 rules %q; findings: %s", name, a.Exit, rulesOf(a), rules, texts(a))
	}
}

// Must-not 1: a marker with no readable envelope is malformed, never clean and never merely missing.
func TestCheckMarkerWithoutEnvelopeIsMalformed(t *testing.T) {
	s := tSchema(t, nil)
	fenced := "# T\n\n```\n" + tMarker + "\nskill: bmad-prd\n```\n"
	wantRules(t, "no flag", judge(t, s, fenced, nil), RuleMalformed)
	wantRules(t, "allow-missing", judge(t, s, fenced, allowMissing), RuleMalformed)
	wantRules(t, "require", judge(t, s, fenced, require("bmad-prd")), RuleMalformed)
	if a := judge(t, s, fenced, nil); a.Findings[0].Line != 4 {
		t.Errorf("the finding names line %d, want 4, the marker's", a.Findings[0].Line)
	}
	unclosed := "# T\n\n" + tOpen + "\nskill: bmad-prd\n"
	wantRules(t, "unclosed", judge(t, s, unclosed, allowMissing), RuleMalformed)
	// The nearest quiet case: the same text with no marker in it.
	wantPass(t, "no marker, allow-missing", judge(t, s, "# T\n\n```\nskill: bmad-prd\n```\n", allowMissing))
}

// Must-not 2: no block passes only where the caller said it may; never for a retro; never for a bad block.
func TestCheckAbsentBlock(t *testing.T) {
	s := tSchema(t, nil)
	plain := "# T\n\nNo block here.\n"
	wantRules(t, "no flag", judge(t, s, plain, nil), RuleAbsent)
	wantRules(t, "require", judge(t, s, plain, require("bmad-prd")), RuleAbsent)
	wantPass(t, "allow-missing", judge(t, s, plain, allowMissing))
	wantRules(t, "allow-missing on a retro", judge(t, s, plain, func(in *checkInput) { in.AllowMissing, in.Retro = true, true }), RuleRetro)
	bad := doc(tOpen + "\nthis line is no field\n" + tClose)
	wantRules(t, "allow-missing on a malformed block", judge(t, s, bad, allowMissing), RuleMalformed)
}

// Must-not 4: a block with a field missing, empty, or holding a value the schema refuses does not pass.
func TestCheckFieldValues(t *testing.T) {
	s := tSchema(t, nil)
	good := skillBlock("bmad-prd")
	wantPass(t, "the good block", judge(t, s, doc(good.block()), nil))
	for name, b := range map[string]kv{
		"required field absent":   good.without("lead_role"),
		"required field empty":    good.with("lead_role", ""),
		"required, only comment":  good.with("lead_role", "# to be filled"),
		"required, not filled in": good.with("lead_role", "<the step file that dispatched it> # which step"),
		"optional, not filled in": good.with("artifact", "<path of the artifact> # what it reviewed"),
		"a lens not filled in":    good.with("lens", "<lens>"),
		"skill outside the list":  good.with("skill", "made-up-skill"),
		"mode outside the enum":   good.with("mode", "team"),
		"mode solo":               good.with("mode", "solo"),
		"timestamp off pattern":   good.with("invoked_at", "2030-01-02 03:04"),
		"id off pattern":          good.with("tool_use_id", "tool_abcdef123456"),
		"placeholder, bare":       good.with("tool_use_id", "toolu_placeholder"),
		"placeholder, decorated":  good.with("tool_use_id", "toolu_placeholder_0001"),
		"placeholder, other case": good.with("tool_use_id", "toolu_PlaceHolder99"),
		"count not a number":      good.with("findings_minor", "one"),
		"sha with a space inside": good.with("artifact_sha", tSha[:32]+" "+tSha[32:]),
		"citation with nbsp":      good.with("transcript_path", "a\u00a0b.jsonl@abcdef1"),
	} {
		wantRules(t, name, judge(t, s, doc(b.block()), nil), RuleField)
	}
}

// Must-not 5: correct work is not refused.
func TestCheckAcceptsCorrectWork(t *testing.T) {
	s := tSchema(t, nil)
	good := skillBlock("bmad-prd")
	for name, text := range map[string]string{
		"the sentinel id":          doc(good.with("tool_use_id", "NOT_ACCESSIBLE").block()),
		"a filled value with <":    doc(good.with("lead_role", "steps/x.md <lead>").block()),
		"a field nobody knows":     doc(good.with("reviewer_mood", "fine").block()),
		"an unknown field with <":  doc(good.with("reviewer_mood", "<fine>").block()),
		"an optional field with <": doc(good.with("artifact", "docs/x.md <draft>").block()),
		"a comment after a value":  doc(good.with("lead_role", "steps/x.md   # the lead's step").block()),
		"a comment line":           doc(strings.Replace(good.block(), "mode:", "# how it ran\nmode:", 1)),
		"an indented continuation": doc(strings.Replace(good.block(), "lead_role: steps/x.md",
			"lead_role: steps/x.md\n  and more of it", 1)),
		"an empty line inside":  doc(strings.Replace(good.block(), "mode:", "\nmode:", 1)),
		"a pair list as a sha":  doc(good.with("artifact_sha", "a@"+tSha+" b@"+tSha).block()),
		"spaces around the end": doc(strings.Replace(good.block(), "\n"+tClose, "\n  "+tClose, 1)),
	} {
		wantPass(t, name, judge(t, s, text, nil))
	}
	crlf, ok := Text([]byte(strings.ReplaceAll(doc(good.block()), "\n", "\r\n")))
	if !ok {
		t.Fatal("a text with carriage returns was refused")
	}
	wantPass(t, "carriage returns", judge(t, s, crlf, nil))
}

// Must-not 6: a verdict needs the three counts; a known skill needs them without one; an unknown skill is
// not held to them (it is refused for being unknown, once).
func TestCheckCounts(t *testing.T) {
	s := tSchema(t, nil)
	a := judge(t, s, doc(native().without("findings_major").block()), nil)
	if a.Exit != 1 || !strings.Contains(texts(a), "verdict 'EXIT_CONDITION_MET' is stamped without 'findings_major'") ||
		!strings.Contains(texts(a), "Counts make the verdict checkable.") {
		t.Errorf("a verdict without a count: exit %d, %s", a.Exit, texts(a))
	}
	a = judge(t, s, doc(skillBlock("bmad-prd").without("findings_minor").block()), nil)
	if a.Exit != 1 || !strings.Contains(texts(a), "skill 'bmad-prd' is missing 'findings_minor'") {
		t.Errorf("a known skill without a count: exit %d, %s", a.Exit, texts(a))
	}
	unknown := skillBlock("made-up-skill").without("findings_critical").without("findings_major").without("findings_minor")
	a = judge(t, s, doc(unknown.block()), nil)
	if a.Exit != 1 || len(a.Findings) != 1 || !strings.Contains(a.Findings[0].Text, "is not one of") {
		t.Errorf("an unknown skill without counts: exit %d, %s", a.Exit, texts(a))
	}
	wantPass(t, "a known skill with counts and no verdict", judge(t, s, doc(skillBlock("bmad-prd").block()), nil))
}

// Must-not 7: a pin is met by the skill or its renamed counterpart, either way round, and by no other.
func TestCheckPin(t *testing.T) {
	s := tSchema(t, nil)
	wantPass(t, "pin on the new name, block cites the old", judge(t, s, doc(skillBlock("bmad-validate-prd").block()), require("bmad-prd")))
	wantPass(t, "pin on the old name, block cites the new", judge(t, s, doc(skillBlock("bmad-prd").block()), require("bmad-validate-prd")))
	wantPass(t, "pin on the name cited", judge(t, s, doc(skillBlock("bmad-prd").block()), require("bmad-prd")))
	a := judge(t, s, doc(skillBlock("bmad-party-mode").block()), require("bmad-prd"))
	wantRules(t, "another skill", a, RulePin)
	if !strings.Contains(texts(a), "blocks cite: bmad-party-mode") {
		t.Errorf("the pin finding does not say what was cited: %s", texts(a))
	}
	wantPass(t, "a second block meets it", judge(t, s, doc(skillBlock("bmad-party-mode").block(), skillBlock("bmad-prd").block()), require("bmad-prd")))
}

// Must-not 8: the lens pin.
func TestCheckLens(t *testing.T) {
	s := tSchema(t, nil)
	cur := skillBlock("bmad-review")
	wantRules(t, "current name, no lens", judge(t, s, doc(cur.block()), require("bmad-review")), RuleLens)
	wantRules(t, "current name, another spelling", judge(t, s, doc(cur.with("lens", "Adversarial").block()), require("bmad-review")), RuleLens)
	wantRules(t, "pin on the old name, current name with no lens", judge(t, s, doc(cur.block()), require("bmad-review-adversarial-general")), RuleLens)
	wantPass(t, "current name with the lens", judge(t, s, doc(cur.with("lens", "adversarial").block()), require("bmad-review")))
	wantPass(t, "old name, which implies the lens", judge(t, s, doc(skillBlock("bmad-review-adversarial-general").block()), require("bmad-review")))
	wantPass(t, "no pin, no lens", judge(t, s, doc(cur.block()), nil))
}

// Must-not 9: a schema whose lens pins are gone, or no longer hold, gives no verdict.
func TestCheckLensRuleOnTheSchema(t *testing.T) {
	text := doc(skillBlock("bmad-review").with("lens", "adversarial").block())
	gone := tSchema(t, func(d obj) { d["lens_pins"] = obj{} })
	if a := judge(t, gone, text, require("bmad-review")); a.Exit != 2 || !strings.Contains(a.Note, "lens_pins") {
		t.Errorf("lens pins gone: exit %d note %q, want 2", a.Exit, a.Note)
	}
	if a := judge(t, gone, text, require("bmad-review-adversarial-general")); a.Exit != 2 {
		t.Errorf("lens pins gone, pin on the old name: exit %d, want 2", a.Exit)
	}
	moved := tSchema(t, func(d obj) { d["lens_pins"] = obj{"bmad-review": "friendly"} })
	if a := judge(t, moved, text, require("bmad-review")); a.Exit != 2 {
		t.Errorf("lens pin on another lens: exit %d, want 2", a.Exit)
	}
	wantPass(t, "the schema as shipped", judge(t, tSchema(t, nil), text, require("bmad-review")))
	// A pin that has nothing to do with a lens is not refused for the lens pins being gone.
	wantPass(t, "another pin, lens pins gone", judge(t, gone, doc(skillBlock("bmad-prd").block()), require("bmad-prd")))
}

// Must-not 10: a retired pin is named as one, and on a fold residue the residue is named as wrong.
func TestCheckRetiredPin(t *testing.T) {
	s := tSchema(t, nil)
	text := doc(native().block())
	a := judge(t, s, text, require("bmad-review"))
	if a.Exit != 1 || !strings.Contains(rulesOf(a), RuleRetiredPin) || !strings.Contains(texts(a), "RETIRED PIN") || strings.Contains(texts(a), "RESIDUE is wrong") {
		t.Errorf("a story under the one-shot pin: exit %d rules %s: %s", a.Exit, rulesOf(a), texts(a))
	}
	a = judge(t, s, text, func(in *checkInput) { in.RequireSkill, in.Residue = "bmad-review", true })
	if a.Exit != 1 || !strings.Contains(texts(a), "RESIDUE is wrong") || strings.Contains(texts(a), "RETIRED PIN") {
		t.Errorf("a residue citing the native review: exit %d: %s", a.Exit, texts(a))
	}
	a = judge(t, s, text, require("bmad-prd"))
	wantRules(t, "another pin on the same story", a, RulePin)
	if !isResidueName("fold-architecture-x.md") || isResidueName("x-fold-architecture-.md") {
		t.Error("the residue name rule is wrong")
	}
}

// Must-not 11: the retro rule, in every spelling of the path and for no other file.
func TestCheckRetro(t *testing.T) {
	s := tSchema(t, nil)
	party := skillBlock("bmad-party-mode")
	cited := party.with("transcript_path", "t.jsonl@abcdef1")
	wantRules(t, "no party-mode block", judge(t, s, doc(skillBlock("bmad-prd").block()), retro), RuleRetro)
	wantRules(t, "party-mode without its transcript", judge(t, s, doc(party.block()), retro), RuleRetro)
	wantPass(t, "party-mode with its transcript", judge(t, s, doc(cited.block()), retro))
	wantPass(t, "no retro: party-mode without a transcript", judge(t, s, doc(party.block()), nil))
	wantPass(t, "no retro: no party-mode", judge(t, s, doc(skillBlock("bmad-prd").block()), nil))

	docs := "docs"
	for p, want := range map[string]bool{
		docs + "/retro/s12/retro.md":         true,
		"sub/" + docs + "/retro/s1/retro.md": true,
		"x" + docs + "/retro/s1/retro.md":    false,
		docs + "/retro/s12/retro.md.bak":     false,
		docs + "/retro/sprint/retro.md":      false,
		docs + "/retro/s12/other.md":         false,
		"retro.md":                           false,
	} {
		if IsRetroPath(p) != want {
			t.Errorf("IsRetroPath(%q) = %v, want %v", p, !want, want)
		}
	}
}

// Must-not 12: a project's own skill is known once its extension is read; a broken file is an error.
func TestCheckExtensionSkills(t *testing.T) {
	s := tSchema(t, nil)
	text := doc(skillBlock("house-review").block())
	wantRules(t, "without the extension", judge(t, s, text, nil), RuleField)
	wantPass(t, "with the extension", judge(t, s.withSkills([]string{"house-review"}), text, nil))
	a := judge(t, s.withSkills([]string{"house-review"}), doc(skillBlock("house-review").without("findings_minor").block()), nil)
	if a.Exit != 1 || !strings.Contains(texts(a), "is missing 'findings_minor'") {
		t.Errorf("an extension skill is not held to the counts: exit %d: %s", a.Exit, texts(a))
	}
	if got := s.withSkills([]string{"bmad-prd", "x", "x"}).KnownSkills; len(got) != len(s.KnownSkills)+1 {
		t.Errorf("withSkills added %d names, want 1", len(got)-len(s.KnownSkills))
	}
	if f, _ := s.Field("skill"); contains(f.Enum, "house-review") {
		t.Error("withSkills changed the schema it was given")
	}

	for name, data := range map[string]string{
		"not JSON": "{", "a byte that is no UTF-8": "[\"a\xff\"]", "a number": "7", "a string": `"x"`, "null": "null", "object without the key": `{"other": []}`,
		"key not a list": `{"known_skills": "x"}`, "an empty name": `["a", ""]`, "a list of numbers": `[1]`,
	} {
		if got, err := extSkills([]byte(data)); err == nil {
			t.Errorf("extSkills(%s) = %v with no error: a broken extension read as an empty one", name, got)
		}
	}
	for name, data := range map[string]string{"a list": `["a","b"]`, "an object": `{"known_skills":["a","b"],"party_mode_homes":["x/**"]}`} {
		if got, err := extSkills([]byte(data)); err != nil || strings.Join(got, ",") != "a,b" {
			t.Errorf("extSkills(%s) = %v, %v", name, got, err)
		}
	}
	if got, err := extSkills([]byte(`[]`)); err != nil || len(got) != 0 {
		t.Errorf("an empty list is a file that adds nothing: %v, %v", got, err)
	}
}

// Must-not 15: one good block does not hide a bad one beside it.
func TestCheckEveryBlockIsJudged(t *testing.T) {
	s := tSchema(t, nil)
	good, bad := skillBlock("bmad-prd"), skillBlock("bmad-prd").with("mode", "solo")
	for name, text := range map[string]string{"bad last": doc(good.block(), bad.block()), "bad first": doc(bad.block(), good.block())} {
		a := judge(t, s, text, require("bmad-prd"))
		wantRules(t, name, a, RuleField)
	}
	a := judge(t, s, doc(good.block(), bad.block()), nil)
	if len(a.Findings) != 1 || !strings.Contains(a.Findings[0].Text, "block #2") || a.Findings[0].Line != 16 {
		t.Errorf("the finding does not name the second block at its line: %+v", a.Findings)
	}
	wantPass(t, "two good blocks", judge(t, s, doc(good.block(), good.block()), nil))
}
