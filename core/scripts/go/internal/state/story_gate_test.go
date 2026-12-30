package state

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/prov"
	"ai-dlc/internal/round"
)

const (
	storyGateDir    = "_bmad-output/planning-artifacts/s9/"
	storyGateStory  = storyGateDir + "stories/story-1.md"
	storyGateSeries = storyGateDir + "stories-adversarial-p"
	storyGateHead   = "---\nid: S9-1.1\n---\n\n## Acceptance Criteria\n\n- **AC1** it works\n\n## Strategy Test IDs\n"
	storyGateTail   = "\n## Notes\n\nnone\n"
)

func storyGateSha(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// storyGateMade is a project that installed the release arm J2 binds from, with the shipped schemas.
var storyGateMade = basetest.Prepare(func(m *basetest.Making) error {
	files := map[string]string{".claude/" + ".ai-dlc" + "-version": "version: 0.669.0\n"}
	for _, name := range []string{prov.SchemaFile, "sprint-status.json"} {
		schema, err := os.ReadFile("../../../../schemas/" + name)
		if err != nil {
			return err
		}
		files["core/schemas/"+name] = string(schema)
	}
	return sessionTestCommit(m.World, "installed", files)
})

func storyGateWorld(t *testing.T) base.World {
	t.Helper()
	w, _, _ := storyGateMade.Copy(t)
	return w
}

// storyGateReview binds the story and writes the one pass that met over the bytes then on disk.
func storyGateReview(t *testing.T, w base.World, story string) (notarized string) {
	t.Helper()
	strategyPut(t, w, map[string]string{storyGateStory: story})
	storyGateBind(t, w)
	return storyGatePass(t, w)
}

// storyGatePass writes the one pass that met over the story as it stands.
func storyGatePass(t *testing.T, w base.World) (notarized string) {
	t.Helper()
	notarized = storyGateSha(strategyGet(t, w, storyGateStory))
	pass := "<!-- " + prov.Marker + "\n" + strings.Join([]string{
		"skill: ai-dlc-adversary-review", "invoked_at: 2099-01-01T00:00:00Z", "tool_use_id: toolu_abcdef123456",
		"mode: subagent", "lead_role: steps/stories-test-strategy.md", "findings_critical: 0", "findings_major: 0",
		"findings_minor: 0", "verdict: EXIT_CONDITION_MET", "artifact: " + storyGateStory, "artifact_sha: " + notarized,
	}, "\n") + "\n" + prov.MarkerEnd + " -->\n"
	strategyPut(t, w, map[string]string{storyGateSeries + "1.md": pass})
	return notarized
}

func storyGateBind(t *testing.T, w base.World) {
	t.Helper()
	if r := strategyValues(w, StrategyBind, "--sprint", "9", "--stories-dir", storyGateDir+"stories"); r.Exit != 0 {
		t.Fatalf("bind: %+v", r)
	}
}

func storyGateStamp(t *testing.T, w base.World) {
	t.Helper()
	if r := strategyValues(w, prov.Stamp, "--series", storyGateSeries, storyGateStory); r.Exit != 0 {
		t.Fatalf("stamp: %+v", r)
	}
}

// storyGateJudge runs `round converge` over the series and fails unless arm J2 passed it, or refused it. It answers
// with the text of the refusal.
func storyGateJudge(t *testing.T, w base.World, name string, refused bool) (text string) {
	t.Helper()
	var out bytes.Buffer
	w.Stdout, w.Stderr = &out, &out
	r := round.Converge(w, []string{"--series", storyGateSeries})
	found := false
	for _, f := range r.Findings {
		if f.Rule == "converge-j2" {
			found, text = true, f.Text
		}
	}
	switch {
	case refused && (r.Exit != 1 || !found):
		t.Errorf("%s: not refused by J2: %+v\n%s", name, r, out.String())
	case !refused && (r.Exit != 0 || found || strings.Contains(out.String(), "(J2)") || !strings.Contains(out.String(), "PASS: the cycle converged")):
		t.Errorf("%s: not passed: %+v\n%s", name, r, out.String())
	}
	return text
}

// A sprint of one story, through the real bind and stamp in the order the step gives them.
func TestStoryGateOneStory(t *testing.T) {
	w := storyGateWorld(t)
	notarized := storyGateReview(t, w, storyGateHead+storyGateTail)
	reviewed := strategyGet(t, w, storyGateStory)
	storyGateStamp(t, w)
	stamped := strategyGet(t, w, storyGateStory)
	if stamped == reviewed {
		t.Fatal("the stamp wrote nothing")
	}
	storyGateBind(t, w)
	if got := strategyGet(t, w, storyGateStory); got != stamped {
		t.Errorf("a second bind wrote:\n%s", got)
	}
	storyGateStamp(t, w)
	if got := strategyGet(t, w, storyGateStory); got != stamped {
		t.Errorf("a second stamp wrote:\n%s", got)
	}
	storyGateJudge(t, w, "stamped", false)

	open := "<!-- " + prov.Marker + "\n"
	closing := prov.MarkerEnd + " -->\n"
	block := stamped[strings.Index(stamped, open):]
	inBlock := func(line string) string { return strings.Replace(stamped, closing, line+"\n"+closing, 1) }
	for _, c := range []struct{ name, story string }{
		{"a criterion edited after the stamp", strings.Replace(stamped, "it works", "it half works", 1)},
		{"a criterion put into the block", inBlock("AC2: and it also deletes")},
		{"a comment put into the block", inBlock("# and it also deletes")},
		{"an indented line put into the block", inBlock("  and it also deletes")},
		{"a field the schema does not declare", inBlock("note: and it also deletes")},
		{"a field given twice", inBlock("verdict: EXIT_CONDITION_MET")},
		{"a second block", stamped + "\n" + block},
		{"a block that is not last", stamped + "\n- **AC2** more\n"},
		{"carriage returns", strings.ReplaceAll(stamped, "\n", "\r\n")},
	} {
		if c.story == stamped {
			t.Fatalf("%s: the story was not changed", c.name)
		}
		strategyPut(t, w, map[string]string{storyGateStory: c.story})
		storyGateJudge(t, w, c.name, true)
		strategyPut(t, w, map[string]string{storyGateStory: stamped})
		storyGateJudge(t, w, "beside "+c.name, false)
	}

	// A repair after the pass, recorded as the amendment procedure gives it: from one block's sha to the next.
	strategyPut(t, w, map[string]string{storyGateStory: strings.Replace(stamped, "it works", "it works well", 1)})
	storyGateStamp(t, w)
	amended := strategyGet(t, w, storyGateStory)
	_, after, ok := strings.Cut(amended, "\nartifact_sha: ")
	if !ok || len(after) < 64 {
		t.Fatalf("no artifact_sha:\n%s", amended)
	}
	storyGateJudge(t, w, "amended with no record", true)
	storyGateRepair(t, w, notarized, after[:64])
	storyGateJudge(t, w, "amended with a record", false)
}

func storyGateRepair(t *testing.T, w base.World, before, after string) {
	t.Helper()
	strategyPut(t, w, map[string]string{storyGateDir + "stories-repair-p1.md": "- artifact: " + storyGateStory +
		"\n- artifact_sha_before: " + before + "\n- artifact_sha_after: " + after +
		"\n- source: cross.md#1\n- disposition: repaired\n- edit: the criterion\n- derivation: read\n"})
}

// A bind over a stamped story whose criteria did not change writes nothing, also when the table is the story's
// last section, so arm J2 passes before any second stamp. A table bind does write lands before the block.
func TestStoryGateBindOverStamp(t *testing.T) {
	w := storyGateWorld(t)
	storyGateReview(t, w, storyGateHead)
	storyGateStamp(t, w)
	stamped := strategyGet(t, w, storyGateStory)
	storyGateBind(t, w)
	if got := strategyGet(t, w, storyGateStory); got != stamped {
		t.Errorf("bind wrote over a stamped story:\n%s", got)
	}
	storyGateJudge(t, w, "the table last", false)

	schema, err := prov.LoadSchema(w)
	if err != nil {
		t.Fatal(err)
	}
	for name, story := range map[string]string{"a heading and no table": storyGateHead, "a heading, no table, text after": storyGateHead + storyGateTail} {
		strategyPut(t, w, map[string]string{storyGateStory: story})
		storyGateStamp(t, w)
		storyGateBind(t, w)
		bound := strategyGet(t, w, storyGateStory)
		if table, block := strings.Index(bound, "| ST9-1.1-AC1 |"), strings.Index(bound, prov.Marker); table < 0 || table > block {
			t.Errorf("%s: the table is not before the block:\n%s", name, bound)
		}
		if _, ok := prov.StampedBodySha(schema, []byte(bound)); !ok {
			t.Errorf("%s: not the shape a stamp leaves:\n%s", name, bound)
		}
		storyGateBind(t, w)
		if got := strategyGet(t, w, storyGateStory); got != bound {
			t.Errorf("%s: a second bind wrote:\n%s", name, got)
		}
	}
}

// An engine that did not end the section at the block wrote its table after it, over a story stamped with the
// heading last and no table. Bind takes that table out and writes one before the block.
func TestStoryGateTableAfterBlock(t *testing.T) {
	w := storyGateWorld(t)
	storyGateReview(t, w, storyGateHead)
	bound := strategyGet(t, w, storyGateStory)
	at := strings.Index(bound, base.EraToken)
	if at < 0 {
		t.Fatalf("no era line:\n%s", bound)
	}
	strategyPut(t, w, map[string]string{storyGateStory: storyGateHead})
	storyGateStamp(t, w)
	stamped := strategyGet(t, w, storyGateStory)
	block := stamped[strings.Index(stamped, "<!-- "+prov.Marker):]
	// What that engine left: the heading, the block, the era line, the table.
	strategyPut(t, w, map[string]string{storyGateStory: stamped + bound[at:]})
	for _, call := range []string{"the first bind", "the second bind"} {
		storyGateBind(t, w)
		if got := strategyGet(t, w, storyGateStory); got != bound+"\n"+block {
			t.Errorf("%s left:\n%s", call, got)
		}
	}
}

// Stories reviewed or repaired as the steps had them before get the answer they got.
func TestStoryGateOtherShapes(t *testing.T) {
	w := storyGateWorld(t)
	// The two known refusals of a stamped story: what was reviewed is not the body a stamp hashes.
	known := func(name, notarized string) {
		t.Helper()
		storyGateStamp(t, w)
		want := "at " + notarized + ", the file on disk is " + storyGateSha(strategyGet(t, w, storyGateStory)) +
			", and no chain of repair records runs from the notarized sha to the one on disk. Fix: "
		if text := storyGateJudge(t, w, name, true); !strings.Contains(text, want) {
			t.Errorf("%s: no %q in %q", name, want, text)
		}
	}
	known("reviewed with an empty line at its end", storyGateReview(t, w, storyGateHead+storyGateTail+"\n"))
	strategyPut(t, w, map[string]string{storyGateStory: strings.ReplaceAll(storyGateHead+storyGateTail, "\n", "\r\n")})
	known("reviewed with carriage returns", storyGatePass(t, w))

	notarized := storyGateReview(t, w, storyGateHead+storyGateTail)
	logged := strategyGet(t, w, storyGateStory) + "\n## Changelog\n\n- after the review\n"
	strategyPut(t, w, map[string]string{storyGateStory: logged})
	storyGateJudge(t, w, "a changelog after the review and no stamp", true)

	storyGateStamp(t, w)
	storyGateJudge(t, w, "a changelog after the review, stamped", true)
	storyGateRepair(t, w, notarized, storyGateSha(strategyGet(t, w, storyGateStory)))
	storyGateJudge(t, w, "a chain to the stamped file's own sha", false)
}

// A table taken out from below the block, with the next heading right after it, leaves one empty line before the
// heading.
func TestStoryGateCutBeforeHeading(t *testing.T) {
	w := storyGateWorld(t)
	storyGateReview(t, w, storyGateHead)
	bound := strategyGet(t, w, storyGateStory)
	at := strings.Index(bound, base.EraToken)
	if at < 0 {
		t.Fatalf("no era line:\n%s", bound)
	}
	strategyPut(t, w, map[string]string{storyGateStory: storyGateHead})
	storyGateStamp(t, w)
	stamped := strategyGet(t, w, storyGateStory)
	block := stamped[strings.Index(stamped, "<!-- "+prov.Marker):]
	strategyPut(t, w, map[string]string{storyGateStory: stamped + bound[at:] + "## Notes\n\nnone\n"})
	storyGateBind(t, w)
	if got := strategyGet(t, w, storyGateStory); got != bound+"\n"+block+"\n## Notes\n\nnone\n" {
		t.Errorf("bind left:\n%s", got)
	}
}

// Empty lines after the block that no table follows stay as they are.
func TestStoryGateHeldBlanks(t *testing.T) {
	w := storyGateWorld(t)
	storyGateReview(t, w, storyGateHead)
	storyGateStamp(t, w)
	stamped := strategyGet(t, w, storyGateStory)
	for name, story := range map[string]string{
		"prose":     stamped + "\n\nProse after the block.\n",
		"a heading": stamped + "\n\n## Notes\n\nnone\n",
		"nothing":   stamped + "\n\n",
	} {
		strategyPut(t, w, map[string]string{storyGateStory: story})
		storyGateBind(t, w)
		if got := strategyGet(t, w, storyGateStory); got != story {
			t.Errorf("%s: bind wrote:\n%q", name, got)
		}
	}
}
