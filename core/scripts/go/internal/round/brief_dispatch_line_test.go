package round

import (
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// A deliverable, a plan and a shard key are each written on a line of the brief, and the first and the last into the
// mark command that closes it. One the mark would refuse is refused here in words of its own, and nothing is
// written; its twin holds a letter outside ASCII in the same place and stands in the brief as it was given.
func TestBriefDispatchRefusesWhatItsMarkRefuses(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t)
	out := tBriefRounds("d")
	args := tBriefDispatchArgs(out)
	for _, row := range []struct {
		flag, twin, line string
		odd              []string
		exit             int
		word, says       string
	}{
		{"--deliverable", "out/rér.md", "Deliverable: out/rér.md\n", []string{"out/r\x1br.md"}, 1, BriefRefusedDeliverable, " holds a control character, and the mark"},
		{"--plan", "out/pép.md", " out/pép.md\n", []string{"out/p\x1bp.md"}, 2, "", " holds a control character, and the line"},
		{"--shard", "1/2 aéb", " 1/2 aéb\n", []string{"1/2 a\x1bb", "1/2 a\u2028b", "1/2 a\xffb"}, 1, BriefRefusedShard, " holds a control character, a line end or bytes"},
	} {
		before := tWaitTree(t, w)
		for _, odd := range row.odd {
			at := len(c.Stderr())
			tBriefRefused(t, row.flag+" "+base.ShownName(odd), BriefDispatch(w, tBriefSet(args, row.flag, odd)), row.exit, row.word)
			if said := c.Stderr()[at:]; !strings.Contains(said, row.flag+" "+base.ShownName(odd)+row.says) || strings.Count(said, "\n") != 1 {
				t.Errorf("%s %q: said %q", row.flag, odd, said)
			}
		}
		tWaitSameTree(t, row.flag, before, tWaitTree(t, w))
		at := len(c.Stdout())
		if r := BriefDispatch(w, tBriefSet(args, row.flag, row.twin)); r.Exit != 0 {
			t.Errorf("%s %q: exit %d: %s", row.flag, row.twin, r.Exit, c.Stderr())
			continue
		}
		if text := tWaitRead(t, filepath.Join(w.Root, strings.TrimSuffix(c.Stdout()[at:], "\n"))); !strings.Contains(text, row.line) {
			t.Errorf("%s %q: the brief holds no line that ends in %q:\n%s", row.flag, row.twin, row.line, text)
		}
	}
}
