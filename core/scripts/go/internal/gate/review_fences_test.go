package gate

import (
	"os"
	"strconv"
	"strings"
	"testing"
)

// TestTransitionReviewFences holds this package's reading of a review's reviewed sha to the table that packages shard, gate and
// checks share: a name, the review as a quoted string, and the sha, none or two.
func TestTransitionReviewFences(t *testing.T) {
	data, err := os.ReadFile("../shard/testdata/review_fences.tsv")
	if err != nil {
		t.Fatal(err)
	}
	rows := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(rows) != 11 {
		t.Fatalf("%d rows", len(rows))
	}
	for _, row := range rows {
		f := strings.Split(row, "\t")
		text, err := strconv.Unquote(f[1])
		if err != nil || len(f) != 3 {
			t.Fatalf("%q: %v", row, err)
		}
		got, fault := transitionReviewedSha([]byte(text))
		if strings.Contains(fault, "2 distinct") {
			got = "two"
		} else if fault != "" {
			got = "none"
		}
		if got != f[2] {
			t.Errorf("%s: %s (%s), want %s", f[0], got, fault, f[2])
		}
	}
}
