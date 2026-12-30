package prov

import (
	"strings"
	"testing"
)

const tStory = "work/story-1.md"

func passOf(blocks ...string) string {
	return "# Pass\n\nFindings.\n\n" + strings.Join(blocks, "\n\nmore\n\n") + "\n"
}

// oneShot is a well-formed one-shot review block that names the story it reviewed.
func oneShot() kv {
	return skillBlock("bmad-review").with("lens", "adversarial").with("artifact", tStory)
}

func plan(t *testing.T, s Schema, profile, pass, override string) stampPlan {
	t.Helper()
	p, exit, why := decidePass(s, profile, "pass.md", pass, override)
	if exit != 0 {
		t.Fatalf("the pass was refused (exit %d): %s", exit, why)
	}
	return p
}

func refused(t *testing.T, name string, s Schema, profile, pass, override string, exit int, say string) {
	t.Helper()
	_, got, why := decidePass(s, profile, "pass.md", pass, override)
	if got != exit || !strings.Contains(why, say) {
		t.Errorf("%s: exit %d %q, want exit %d saying %q", name, got, why, exit, say)
	}
}

// Must-not 25: no stamp from a pass that has not converged; no one-shot stamp from a pass with a verdict.
func TestStampNeedsAConvergedPass(t *testing.T) {
	s := tSchema(t, nil)
	plan(t, s, DefaultProfile, passOf(native().block()), "")
	refused(t, "not converged", s, DefaultProfile, passOf(native().with("verdict", "CONTINUE").block()), "", 1, "not EXIT_CONDITION_MET")
	refused(t, "no verdict", s, DefaultProfile, passOf(native().without("verdict").block()), "", 1, "not EXIT_CONDITION_MET")
	plan(t, s, "bug-story-provenance", passOf(oneShot().block()), "")
	refused(t, "a one-shot with a verdict", s, "bug-story-provenance", passOf(oneShot().with("verdict", "EXIT_CONDITION_MET").block()), "", 1, "ONE-SHOT profile")
	refused(t, "no block", s, DefaultProfile, "# Pass\n", "", 1, "no parseable provenance block")
	refused(t, "a marker, no envelope", s, DefaultProfile, "# Pass\n"+tMarker+"\n", "", 1, "malformed envelope")
	refused(t, "a bad line", s, DefaultProfile, passOf(tOpen+"\nnot a field\n"+tClose), "", 1, "malformed")
}

// A pass whose whole blocks differ is not stamped from, whichever stands last. Blocks that are alike are judged as one,
// and an opening that is only quoted is no whole block.
func TestStampBlocksThatDiffer(t *testing.T) {
	s := tSchema(t, nil)
	good, not := native().block(), native().with("verdict", "CONTINUE").block()
	const say, next = "differ in `verdict`", "Write the next pass, with one provenance block, then stamp again"
	refused(t, "met, then not", s, DefaultProfile, passOf(good, not), "", 1, say)
	refused(t, "not, then met", s, DefaultProfile, passOf(not, good), "", 1, say)
	refused(t, "what to do", s, DefaultProfile, passOf(not, good), "", 1, next)
	refused(t, "the middle one of three", s, DefaultProfile, passOf(good, not, good), "", 1, say)
	// An earlier release wrote the id it was given into the last of two equal blocks alone.
	refused(t, "alike in all but the id", s, DefaultProfile, passOf(native().with("tool_use_id", "toolu_placeholder").block(), good), "", 1, "differ in `tool_use_id`")
	refused(t, "before the skill is judged", s, DefaultProfile, passOf(good, skillBlock("bmad-prd").block()), "", 1, "differ in `skill`, `verdict`")
	refused(t, "alike, and not converged", s, DefaultProfile, passOf(not, not), "", 1, "not EXIT_CONDITION_MET")
	if p := plan(t, s, DefaultProfile, passOf(good, good), ""); p.Verdict != verdictMet || len(p.Blocks) != 2 {
		t.Errorf("two blocks alike: %+v", p)
	}
	// The convergence verbs do read this one as a second block.
	quoted := passOf(good) + "It said " + tOpen + " (cut)\nverdict: CONTINUE\n"
	if p := plan(t, s, DefaultProfile, quoted, ""); p.Verdict != verdictMet || len(p.Blocks) != 1 {
		t.Errorf("an opening that is quoted: %+v", p)
	}
	// A one-shot review has no next pass.
	one := oneShot()
	refused(t, "a one-shot", s, "bug-story-provenance", passOf(one.with("findings_major", "7").block(), one.block()), "", 1, "Have the reviewer leave one provenance block in the file, then stamp again")
	plan(t, s, "bug-story-provenance", passOf(one.block(), one.block()), "")
}

// Q10: only a profile a story is stamped under is taken.
func TestStampProfile(t *testing.T) {
	s := tSchema(t, nil)
	for _, p := range []string{"full", "retro-party-mode", "no-such-profile", "$comment"} {
		refused(t, p, s, p, passOf(native().block()), "", 2, "bug-story-provenance, story-provenance")
	}
}

// Must-not 27: no placeholder, malformed or sentinel id reaches a story; an override is used.
func TestStampToolUseID(t *testing.T) {
	s := tSchema(t, nil)
	for name, id := range map[string]string{"a placeholder": "toolu_placeholder", "a decorated placeholder": "toolu_PLACEHOLDER_77", "malformed": "abc", "the sentinel": "NOT_ACCESSIBLE", "empty": ""} {
		pass := passOf(native().with("tool_use_id", id).block())
		refused(t, name, s, DefaultProfile, pass, "", 1, "Refusing to stamp a malformed id")
		p := plan(t, s, DefaultProfile, pass, "toolu_override_9")
		if p.ToolUseID != "toolu_override_9" || p.Values["tool_use_id"] != "toolu_override_9" || !p.Backfill {
			t.Errorf("%s: the override was not used: %+v", name, p)
		}
	}
	good := passOf(native().block())
	refused(t, "a bad override", s, DefaultProfile, good, "toolu_placeholder", 1, "the --tool-use-id override")
	if p := plan(t, s, DefaultProfile, good, ""); p.ToolUseID != tID || p.Backfill {
		t.Errorf("the pass's own id: %+v", p)
	}
	if p := plan(t, s, DefaultProfile, good, tID); p.Backfill {
		t.Error("an override equal to the pass's id asked for a backfill")
	}
}

// Must-not 28: the pass's skill and lens.
func TestStampSkillAndLens(t *testing.T) {
	s := tSchema(t, nil)
	refused(t, "another skill", s, DefaultProfile, passOf(skillBlock("bmad-prd").with("verdict", "EXIT_CONDITION_MET").block()), "", 1, "expected 'ai-dlc-adversary-review'")
	refused(t, "the native review under the one-shot profile", s, "bug-story-provenance", passOf(native().without("verdict").block()), "", 1, "expected 'bmad-review'")
	refused(t, "the current name with no lens", s, "bug-story-provenance", passOf(oneShot().without("lens").block()), "", 1, "requires lens: adversarial")
	refused(t, "the current name, another lens", s, "bug-story-provenance", passOf(oneShot().with("lens", "Adversarial").block()), "", 1, "requires lens: adversarial")

	// An old-name pass is taken, and what is written is the current name with the lens it implied.
	old := oneShot().without("lens").with("skill", "bmad-review-adversarial-general")
	p := plan(t, s, "bug-story-provenance", passOf(old.block()), "")
	if p.Values["skill"] != "bmad-review" || p.Values["lens"] != "adversarial" {
		t.Errorf("an old-name pass is written as %q lens %q", p.Values["skill"], p.Values["lens"])
	}
	if p.Legacy["skill"] != "bmad-review-adversarial-general" || p.Legacy["lens"] != "" {
		t.Errorf("the rendering a check also accepts: %+v", p.Legacy)
	}

	// A required value left at its taught placeholder is not copied onto a story; an id given beside it stands in.
	refused(t, "lead_role not filled in", s, DefaultProfile, passOf(native().with("lead_role", "<the step file>").block()), "", 1, "leaves lead_role at the taught placeholder")
	refused(t, "invoked_at not filled in", s, DefaultProfile, passOf(native().with("invoked_at", "<ISO 8601 UTC, to the second>").block()), "", 1, "leaves invoked_at at the taught placeholder")
	if p := plan(t, s, DefaultProfile, passOf(native().with("tool_use_id", "<the id>").block()), tID); p.ToolUseID != tID {
		t.Errorf("the id given: %q", p.ToolUseID)
	}
	gone := tSchema(t, func(d obj) { d["lens_pins"] = obj{} })
	refused(t, "lens pins gone", gone, "bug-story-provenance", passOf(oneShot().block()), "", 2, "lens_pins")
	plan(t, gone, DefaultProfile, passOf(native().block()), "")
}

// Must-not 29: the fields written are the pass's, in the profile's order, with the per-story ones.
func TestStampRendersTheProfile(t *testing.T) {
	s := tSchema(t, nil)
	// The pass writes its fields in another order, with one the profile does not carry.
	pass := kv{"verdict", "EXIT_CONDITION_MET", "findings_minor", "1", "findings_major", "0", "findings_critical", "0",
		"lead_role", "steps/x.md  # the step", "mode", "subagent", "tool_use_id", tID, "invoked_at", tWhen,
		"skill", "ai-dlc-adversary-review", "transcript_path", "t.jsonl@abcdef1"}
	p := plan(t, s, DefaultProfile, passOf(pass.block()), "")
	got := render(s, p.Profile, p.Values, tStory, tSha)
	want := kv{"skill", "ai-dlc-adversary-review", "invoked_at", tWhen, "tool_use_id", tID, "mode", "subagent",
		"lead_role", "steps/x.md", "artifact", tStory, "artifact_sha", tSha,
		"findings_critical", "0", "findings_major", "0", "findings_minor", "1", "verdict", "EXIT_CONDITION_MET"}.block()
	if got != want {
		t.Errorf("rendered:\n%s\nwant:\n%s", got, want)
	}
	// A field the pass does not have is left out; the per-story fields never are.
	p.Values = map[string]string{"skill": "x"}
	if got := render(s, p.Profile, p.Values, "", ""); got != (kv{"skill", "x", "artifact", "", "artifact_sha", ""}).block() {
		t.Errorf("rendered with one value:\n%s", got)
	}
}

// Must-not 30, 33: a story against the pass.
func TestStoryAgainstThePass(t *testing.T) {
	s := tSchema(t, nil)
	p := plan(t, s, DefaultProfile, passOf(native().block()), "")
	body := "# Story\n\nAs a reader.\n"
	first := decideStory(s, p, body, tStory)
	if first.Current || first.Legacy || first.Why != "no provenance block" {
		t.Errorf("an unstamped story: %+v", first)
	}
	if !strings.HasPrefix(first.New, body+"\n"+tOpen+"\n") || !strings.HasSuffix(first.New, "\n"+tClose+"\n") ||
		!strings.Contains(first.New, "\nartifact_sha: "+BodySha(s, body)+"\n") || !strings.Contains(first.New, "\nartifact: "+tStory+"\n") {
		t.Errorf("the stamped story:\n%s", first.New)
	}
	again := decideStory(s, p, first.New, tStory)
	if !again.Current || again.New != first.New {
		t.Error("a second stamp would change the story")
	}
	wantPass(t, "the stamped story passes the check", judge(t, s, first.New, require("ai-dlc-adversary-review")))

	other := plan(t, s, DefaultProfile, passOf(native().with("invoked_at", "2031-01-01T00:00:00Z").block()), "")
	for name, text := range map[string]string{
		"a field edited":       strings.Replace(first.New, "findings_minor: 1", "findings_minor: 0", 1),
		"the body moved":       strings.Replace(first.New, "As a reader.", "As a writer.", 1),
		"the block doubled":    first.New + "\n" + first.New[len(body)+1:],
		"text after the block": first.New + "\nA late note.\n",
		"the block removed":    body,
		"a field added":        strings.Replace(first.New, "\n"+tClose, "\nlens: adversarial\n"+tClose, 1),
		"another artifact":     strings.Replace(first.New, "artifact: "+tStory, "artifact: work/story-2.md", 1),
	} {
		if a := decideStory(s, p, text, tStory); a.Current || a.Legacy || a.Why == "" {
			t.Errorf("%s: read as current", name)
		}
	}
	if a := decideStory(s, other, first.New, tStory); a.Current || a.Legacy {
		t.Error("a block from another pass read as current")
	}
	// A stamp over a drifted story gives back the one block on the story's own body.
	fixed := decideStory(s, p, first.New+"\nA late note.\n", tStory)
	if strings.Count(fixed.New, tOpen) != 1 || !strings.Contains(fixed.New, "A late note.\n\n"+tOpen) {
		t.Errorf("a stamp over a drifted story:\n%s", fixed.New)
	}

	// The old-name rendering is current for a check and is rewritten by a stamp.
	old := oneShot().without("lens").with("skill", "bmad-review-adversarial-general")
	bp := plan(t, s, "bug-story-provenance", passOf(old.block()), "")
	legacy := body + "\n" + render(s, bp.Profile, bp.Legacy, tStory, BodySha(s, body)) + "\n"
	a := decideStory(s, bp, legacy, tStory)
	if a.Current || !a.Legacy || !strings.Contains(a.New, "skill: bmad-review\nlens: adversarial\n") {
		t.Errorf("an old-name story: %+v", a)
	}
	if storyArtifact(s, first.New) != tStory || storyArtifact(s, body) != "" {
		t.Error("the story's own artifact value is not read from its last block")
	}
}

// Must-not 34: the series' terminal pass.
func TestSeriesChoice(t *testing.T) {
	names := []string{"s1-adv-p1.md", "s1-adv-p2.md", "s1-adv-p10.md", "s1-adv-p9.md", "s1-adv-repair-p11.md",
		"s1-adv-resolution-p12.md", "s1-adv-repair-notes.md", "s1-adv-p13.txt", "s2-adv-p14.md", "s1-adv-p3-notes.md", "s1-adv-p08.md"}
	if got, ok := pickSeries("s1-adv", names); !ok || got != "s1-adv-p10.md" {
		t.Errorf("pickSeries = %q, %v; want s1-adv-p10.md", got, ok)
	}
	if got, ok := pickSeries("s1-adv", []string{"s1-adv-p08.md", "s1-adv-p7.md"}); !ok || got != "s1-adv-p08.md" {
		t.Errorf("a zero-led number: %q, %v", got, ok)
	}
	if got, ok := pickSeries("s1-adv", []string{"s1-adv-p99999999999999999999.md", "s1-adv-p2.md"}); !ok || !strings.Contains(got, "p9999") {
		t.Errorf("a long number: %q, %v", got, ok)
	}
	if got, ok := pickSeries("", []string{"a-p1.md"}); !ok || got != "a-p1.md" {
		t.Errorf("an empty prefix: %q, %v", got, ok)
	}
	for name, list := range map[string][]string{
		"nothing": nil, "only repair and resolution": {"s1-adv-repair-p1.md", "s1-adv-resolution-p2.md"},
		"another series": {"s2-adv-p1.md"}, "no pass number": {"s1-adv-notes.md"},
	} {
		if got, ok := pickSeries("s1-adv", list); ok {
			t.Errorf("%s: answered %q", name, got)
		}
	}
}

// Must-not 36: the backfill changes the id line of every whole block of the pass, and no other byte.
func TestBackfill(t *testing.T) {
	s := tSchema(t, nil)
	last := native().with("tool_use_id", "toolu_placeholder")
	for name, nl := range map[string]string{"newlines": "\n", "carriage return and newline": "\r\n", "lone carriage returns": "\r"} {
		raw := []byte(strings.ReplaceAll("\u00e9t\u00e9\n"+passOf(last.block()+"\ntool_use_id: between", last.block())+"tool_use_id: outside\n", "\n", nl))
		text, _ := Text(raw)
		p := plan(t, s, DefaultProfile, text, "toolu_real_id_42")
		out, changed := backfill(raw, p.Blocks, p.ToolUseID)
		want := strings.ReplaceAll(string(raw), "tool_use_id: toolu_placeholder", "tool_use_id: toolu_real_id_42")
		if !changed || string(out) != want {
			t.Errorf("%s: backfilled pass:\n%q\nwant:\n%q", name, out, want)
		}
		if strings.Count(string(out), "tool_use_id: toolu_real_id_42") != 2 || !strings.Contains(string(out), "tool_use_id: between") || !strings.Contains(string(out), "tool_use_id: outside") {
			t.Errorf("%s: not both blocks were written, or a line outside them was", name)
		}
		after, _ := Text(out)
		again, changed := backfill(out, plan(t, s, DefaultProfile, after, "").Blocks, p.ToolUseID)
		if changed || string(again) != string(out) {
			t.Errorf("%s: a second backfill changed the pass", name)
		}
	}
	// An id that stands twice is written twice: one line left as it was would give the key two values.
	twice := []byte(passOf(twiceEdit(t, last.block(), "mode: ", "tool_use_id: toolu_placeholder # again\nmode: ")))
	both, _ := Text(twice)
	p := plan(t, s, DefaultProfile, both, "toolu_real_id_42")
	out, changed := backfill(twice, p.Blocks, p.ToolUseID)
	if after := plan(t, s, DefaultProfile, string(out), ""); !changed || after.ToolUseID != "toolu_real_id_42" || strings.Count(string(out), "tool_use_id: toolu_real_id_42\n") != 2 {
		t.Errorf("an id given twice: %q", out)
	}
	// A block with no id line at the start of a line is left alone.
	raw := []byte(passOf(tOpen + "\nskill: x\n  tool_use_id: indented\n" + tClose))
	text, _ := Text(raw)
	if out, changed := backfill(raw, Blocks(s, text), "toolu_real_id_42"); changed || string(out) != string(raw) {
		t.Error("an indented id line was rewritten")
	}
}

func TestStampArguments(t *testing.T) {
	a, bad := parseStampArgs([]string{"--series", "x/s1-adv", "--profile", "p", "--tool-use-id", "t", "--check", "a.md", "b.md"})
	if bad != "" || a.Series != "x/s1-adv" || a.Profile != "p" || a.ToolUseID != "t" || !a.Check || strings.Join(a.Stories, ",") != "a.md,b.md" {
		t.Errorf("parsed %+v, %q", a, bad)
	}
	if a, bad := parseStampArgs([]string{"--terminal", "p.md", "a.md"}); bad != "" || a.Profile != DefaultProfile || a.Check {
		t.Errorf("parsed %+v, %q", a, bad)
	}
	for name, args := range map[string][]string{
		"no pass": {"a.md"}, "no story": {"--terminal", "p.md"}, "nothing": nil,
	} {
		if _, bad := parseStampArgs(args); bad != "usage" {
			t.Errorf("%s: %q, want usage", name, bad)
		}
	}
	for name, args := range map[string][]string{
		"both": {"--terminal", "p.md", "--series", "s", "a.md"}, "unknown flag": {"--terminal", "p.md", "--force", "a.md"},
		"a flag with no value": {"a.md", "--terminal"},
	} {
		if _, bad := parseStampArgs(args); bad == "" || bad == "usage" {
			t.Errorf("%s: %q, want a refusal that says why", name, bad)
		}
	}
}
