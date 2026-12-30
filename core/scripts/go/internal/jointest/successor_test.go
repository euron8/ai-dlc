package jointest

import (
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/round"
)

// TestStepSuccessorsAgree: the table that says which step a series' findings are deferred to, and in which digest that
// step answers them, says what the step files say.
func TestStepSuccessorsAgree(t *testing.T) {
	steps := map[string]string{}
	for p, text := range proseFiles(t, repoRoot(t), skillDir+"/steps/") {
		steps[strings.TrimSuffix(filepath.Base(p), ".md")] = text
	}
	rows := round.ConvSuccessions()
	if len(rows) == 0 {
		t.Fatal("the table has no row")
	}
	for _, g := range SuccessorGaps(rows, steps, steps["_gate-procedures"]) {
		t.Error(g)
	}
}

func TestSuccessorGaps(t *testing.T) {
	rows := []round.ConvSuccession{{Stem: "a", Step: "a-step", Successor: "b", Context: "b-context.md"}, {Stem: "b", Step: "b", Successor: "c", Context: "c-context.md"}}
	restated := func(step, digest string) string {
		return "Every `- source:` key paired with\n`- deferred-to: " + step + "` is restated in `s<N>/" + digest + "` exactly.\n"
	}
	const told = "where the successor is `b` for an a-step (`a`)\n series, whose digest is `b-context.md`, and `c` for a b series, whose digest is\n`c-context.md`. Any other series closes its\n MAJORs only by repair.\n"
	for _, c := range []struct {
		name, file, old, new, want string
	}{
		{"all agree", "", "", "", ""},
		{"another next step", "a-step", "./b.md", "./c.md", "a-step.md does not name b as its next step"},
		{"a next step under another key", "a-step", "nextStepFile:", "nextStepFile_ui:", "a-step.md does not name b as its next step"},
		{"two next steps", "a-step", "nextStepFile: ./b.md\n", "nextStepFile: ./b.md\nnextStepFile: ./b.md\n", "a-step.md does not name b as its next step"},
		{"another digest", "c", "c-context.md", "d-context.md",
			"c.md does not have deferred keys restated in c-context.md; c.md has keys deferred to c restated in d-context.md, which no row holds"},
		{"no keys restated", "c", "is restated in", "is listed in", "c.md does not have deferred keys restated in c-context.md"},
		{"keys of a step that no row holds", "d", "text", restated("d", "d-context.md"), "d.md has keys deferred to d restated in d-context.md, which no row holds"},
		{"another step's keys", "d", "text", restated("c", "c-context.md"), "d.md has keys deferred to c restated in c-context.md, which no row holds"},
		{"the procedures lack a digest", "_gate-procedures", "`c-context.md`", "it", "the procedures do not name `c-context.md`"},
		{"the procedures lack a series", "_gate-procedures", "for a b series", "for a series", "the procedures do not name the series b"},
		{"the procedures name one more", "_gate-procedures", "Any other", "`d-context.md` too. Any other", "the procedures name d-context.md, which no row holds"},
		{"the procedures do not say", "_gate-procedures", "where the successor is", "the successor is", "the procedures do not say what the successor is"},
	} {
		steps := map[string]string{
			"a-step": "---\nname: a-step\nnextStepFile: ./b.md\n---\n", "b": "---\nnextStepFile: ./c.md\n---\n" + restated("b", "b-context.md"),
			"c": "---\nnextStepFile: STOP\n---\n" + restated("c", "c-context.md"), "d": "text\n",
			"_gate-procedures": "- deferred-to: <successor step>\n" + told,
		}
		if c.file != "" {
			if !strings.Contains(steps[c.file], c.old) {
				t.Fatalf("%s: %s does not hold %q", c.name, c.file, c.old)
			}
			steps[c.file] = strings.Replace(steps[c.file], c.old, c.new, 1)
		}
		if got := strings.Join(SuccessorGaps(rows, steps, steps["_gate-procedures"]), "; "); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
