package shard

import (
	"os"
	"strconv"
	"strings"
	"testing"
)

// TestPartRouteReviewFences holds this package's reading of a review's reviewed sha to the table that packages shard, gate and
// checks share: a name, the review as a quoted string, and the sha, none or two.
func TestPartRouteReviewFences(t *testing.T) {
	data, err := os.ReadFile("testdata/review_fences.tsv")
	if err != nil {
		t.Fatal(err)
	}
	rows := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(rows) != 13 {
		t.Fatalf("%d rows", len(rows))
	}
	for _, row := range rows {
		f := strings.Split(row, "\t")
		text, err := strconv.Unquote(f[1])
		if err != nil || len(f) != 3 {
			t.Fatalf("%q: %v", row, err)
		}
		got, fault := partRoutePriorText("p", []byte(text))
		if strings.Contains(fault, "carries 2 distinct") {
			got = "two"
		} else if fault != "" {
			got = "none"
		}
		if got != f[2] {
			t.Errorf("%s: %s (%s), want %s", f[0], got, fault, f[2])
		}
		want := strings.Replace(strings.Replace(f[2], "two", "abcdef1", 1), "none", "", 1) // a label's first value counts
		if got, found := PartLabel([]byte(text), "reviewed-sha:"); got != want || found != (want != "") {
			t.Errorf("%s: PartLabel %q %v, want %q", f[0], got, found, want)
		}
	}
}

// A replay line counts by the same fences, and below a fence that nothing closes it is a doubt, as a sha there is.
func TestPartRouteReplayFences(t *testing.T) {
	const sha, run = "reviewed-sha: abcdef1\n", "handover-run: a b GREEN\n"
	for name, c := range map[string]struct{ text, why string }{
		"inside a fence shown in a fence":       {sha + "````\n```\n" + run + "```\n````\n", ""},
		"below a line of code":                  {sha + "```text```\n" + run, "whose result is not RED"},
		"below a fence that shows a fence line": {sha + "````\n```\nx\n````\n" + run, "whose result is not RED"},
		"below an open fence":                   {sha + "````\nx\n```\n" + run, "whose result is not RED"},
		"a RED one below an open fence":         {sha + "````\nx\n```\nhandover-run: a b RED\n", ""},
		"another sha below an open fence":       {sha + "````\nx\n```\nreviewed-sha: 1234567\n", "never closed"},
		"text below an open fence":              {sha + "````\nx\n```\ny\n", ""},
	} {
		got, why := partRoutePriorText("p", []byte(c.text))
		if (c.why == "") != (got == "abcdef1") || (c.why == "") != (why == "") || !strings.Contains(why, c.why) {
			t.Errorf("%s: %q, %q", name, got, why)
		}
	}
}
