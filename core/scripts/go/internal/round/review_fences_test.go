package round

import (
	"os"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/record"
	"ai-dlc/internal/shard"
)

// TestReviewFencesOpenAtTheEnd holds the readers that ask what stands open at a file's end to the texts of the table
// that packages shard, gate and checks share. open is written by hand: the line of the fence nothing closes, by row.
func TestReviewFencesOpenAtTheEnd(t *testing.T) {
	data, err := os.ReadFile("../shard/testdata/review_fences.tsv")
	if err != nil {
		t.Fatal(err)
	}
	rows := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	open := []int{0, 0, 1, 1, 0, 0, 0, 0, 0, 0, 5, 0, 1}
	if len(rows) != len(open) {
		t.Fatalf("%d rows", len(rows))
	}
	const mark = "seat-complete: a b 1 findings=0"
	for i, row := range rows {
		f := strings.Split(row, "\t")
		text, err := strconv.Unquote(f[1])
		if err != nil || len(f) != 3 {
			t.Fatalf("%q: %v", row, err)
		}
		marked := []byte(text + mark + "\n")
		if line, ok := record.MergeMarkerLast(marked); ok != (open[i] == 0) || line != mark {
			t.Errorf("%s: MergeMarkerLast %q %v", f[0], line, ok)
		}
		if head, own := waitMarkSegments(marked); (len(own) == 0) != (open[i] == 0) || (len(head) == 0) != (open[i] > 0) {
			t.Errorf("%s: waitMarkSegments %q, %q", f[0], head, own)
		}
		if p := MergeAdvFindings(marked, "stories", ""); p.OpenFence != open[i] {
			t.Errorf("%s: MergeAdvFindings opens at %d, want %d", f[0], p.OpenFence, open[i])
		}
	}
}

func TestMergeAdvLoopSameSetFences(t *testing.T) {
	const top, cite = "## Findings\n### MAJOR X-1\n", "stories: 02, 1\n"
	block := func(text string) string { return mergeAdvBlockOpen + "\n" + text + mergeAdvBlockClose + "\n" }
	for name, c := range map[string]struct {
		text string
		want bool
	}{
		"outside":                              {top + cite, true},
		"other ordinals":                       {top + "stories: 1\n", false},
		"in a fence":                           {top + "```\n" + cite + "```\n", false},
		"in a fence that shows a fence":        {top + "````\n```\n" + cite + "```\n````\n", false},
		"below a closing line with a return":   {top + "```\n```\r\n" + cite, true},
		"below a block that holds a fence":     {block("```\n") + top + cite, true},
		"in a block":                           {top + block(cite), false},
		"below a heading that stands in one":   {block("## Findings\n") + cite, false},
		"below another heading that stands in": {top + block("## Other\n") + cite, true},
	} {
		if got := mergeAdvLoopSameSet([]byte(c.text), "stories", []int{1, 2}); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// A canonical line that a fence nothing closes hides is refused with the fence's line, never read as a claim.
func TestMergeReviewCanonFences(t *testing.T) {
	const run = "`python3 -m pytest`"
	for _, c := range []struct{ name, text, say string }{
		{"the run below one", "x\n```\nCanonical run: none, records only\n", "'Canonical run:' line cannot be read: the code fence opened at line 2 is never closed"},
		{"the run in one", "Canonical run:\n```\npytest\n", "'Canonical run:' line cannot be read: the code fence opened at line 2 is never closed"},
		{"no run", "x\n```\ny\n", "carries no 'Canonical run:' line"},
	} {
		a := mergeReviewCanonAsk{File: "r.md", Owner: "serial", Data: []byte(c.text)}
		if got, claim, bad := mergeReviewCanonClaim(a, false); got != "" || claim || bad == nil || !strings.Contains(bad.Reason, "r.md") || !strings.Contains(bad.Reason, c.say) {
			t.Errorf("%s: %q %v %+v", c.name, got, claim, bad)
		}
	}
	for _, c := range []struct{ name, text, say string }{
		{"the result below one", "~~~\nCanonical result: 3 passed\n", "'Canonical result:' line cannot be read: the code fence opened at line 1 is never closed"},
		{"the result in one", "Canonical result:\n~~~\n3 passed\n", "'Canonical result:' line cannot be read: the code fence opened at line 2 is never closed"},
		{"no result", "~~~\nx\n", "no 'Canonical result:' line"},
	} {
		a := mergeReviewCanonAsk{File: "r.md", Owner: "serial", Data: []byte(c.text), Conv: shard.PartRoConventions{Readable: true}}
		if got, bad := mergeReviewCanonResult(a, run); got != "" || bad == nil || !strings.Contains(bad.Reason, "r.md") || !strings.Contains(bad.Reason, c.say) {
			t.Errorf("%s: %q %+v", c.name, got, bad)
		}
	}
}

// The ordinal map of a merged pass is the closed block below its heading, never an example of one.
func TestMergeAdvDeriveMapFences(t *testing.T) {
	const head, row = "## Shard ordinal map\n\n", "1\ta.md\n"
	real := head + "```text\n" + row + "```\n"
	for name, c := range map[string]struct {
		text, want string
		open       int
	}{
		"plain":                            {real, "1\ta.md", 0},
		"two rows, return at the line end": {head + "```text\r\n" + row + "2\tb.md\n```\r\n3\tc.md\n", "1\ta.md|2\tb.md", 0},
		"below an example in a fence":      {"````\n" + head + "```\n9\tx.md\n```\n````\n" + real, "1\ta.md", 0},
		"below a block nothing closes":     {mergeAdvBlockOpen + "\nk: v\n" + real, "1\ta.md", 0},
		"a shorter run in the map":         {head + "````\n" + row + "```\n2\tb.md\n````\n", "", 3},
		"closed by a later block":          {head + "```text\n" + row + "\n## Findings\n```sh\n1 passed\n```\n", "", 3},
		"in tildes, closed by a later one": {head + "~~~\n" + row + "\n~~~sh\n2 passed\n~~~\n", "", 3},
		"a block nothing closes":           {head + "```\n" + row, "", 3},
		"below a fence nothing closes":     {"x\n```sh\n" + head + "~~~\n" + row + "~~~\n", "", 2},
		"an open fence and no map":         {"x\n```sh\n" + row, "", 0},
		"an open fence below the map":      {real + "```sh\n" + row, "1\ta.md", 0},
		"no heading":                       {"```\n" + row + "```\n", "", 0},
	} {
		rows, open := mergeAdvDeriveMap([]byte(c.text))
		if got := strings.Join(rows, "|"); got != c.want || open != c.open {
			t.Errorf("%s: %q and open %d, want %q and %d", name, got, open, c.want, c.open)
		}
	}
}
