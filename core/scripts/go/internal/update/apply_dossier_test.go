package update

import (
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

func TestApplyReadoptDossier(t *testing.T) {
	basetest.Beside(t)
	w, r := applyMergeWorld(t)
	short := strings.TrimSpace(git(t, w, r.Dist.Dir(), "rev-parse", "--short", r.Theirs))
	long := strings.Repeat("  more of it\n", 30) + "  the last \x1b[2J of it\n"
	stamp := "`" + NextProgram + " " + ApplyReadoptStampVerb + " --dist " + r.Dist.Dir() + " --theirs " + short + " " + applyMergeAt + " "
	for _, c := range []struct {
		name, shadows, body string
		has, lacks          []string
	}{
		{"both kinds of difference", "steps/a.md#One, steps/a.md#Two", "## One\n\nalpha\nbeta\ngamma\ndelta\n",
			[]string{"  ## One\n    @@ ", "\n    -delta\n    +delta, now more\n", "1 of 2 shadowed section(s) did not change", `  "the last \x1b[2J of it"`,
				"  (none longer than 24 characters; ", stamp + "retire`\n", stamp + "readopt`\n", stamp + "reaffirm --note '"}, []string{"\x1b", "## Two\n    @@", "NOT COMPARED"}},
		{"nothing changed", "steps/a.md#Two", "## Two\n\nours\n", []string{"1 of 1 shadowed section(s) did not change"}, []string{"@@", "NOT COMPARED"}},
		{"not compared", "steps/a.md#Three", "x\n", []string{"NOT COMPARED", "#Three is no heading", stamp + "retire`\n", stamp + "reaffirm"},
			[]string{"did not change", stamp + "readopt`\n", "(none of"}},
		{"a pointer", "s.md#Rule", "x\n", []string{"BLOCKED", stamp + "retire`\n", "Nothing else is open"}, []string{stamp + "readopt", stamp + "reaffirm"}},
	} {
		text := strings.Replace(applyMergeHead(r, c.shadows), "reason: r\n", "reason: |\n"+long, 1) + c.body
		put(t, w.Root, applyMergeAt, text)
		var said strings.Builder
		v := w
		v.Stdout = &said
		if got := applyReadoptVerb(v, []string{"--dist", r.Dist.Dir(), "--theirs", "HEAD", applyMergeAt}); got.Exit != 0 {
			t.Fatalf("%s: exit %d", c.name, got.Exit)
		}
		for _, s := range c.has {
			if !strings.Contains(said.String(), s) {
				t.Errorf("%s: no %q in\n%s", c.name, s, &said)
			}
		}
		for _, s := range c.lacks {
			if strings.Contains(said.String(), s) {
				t.Errorf("%s: %q in\n%s", c.name, s, &said)
			}
		}
	}
}
