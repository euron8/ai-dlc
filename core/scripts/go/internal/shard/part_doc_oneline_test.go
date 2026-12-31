package shard

import (
	"strconv"
	"strings"
	"testing"
)

// An ordinary refusal reads as it always did; a reason that holds a line end is quoted, one line for each refusal.
func TestPartDocRefusalOneLine(t *testing.T) {
	t.Parallel()
	plain := partDocCannot("cannot read %s", "/tmp/a.md")
	if got := plain.Error(); got != "partition-document: REFUSED — cannot read /tmp/a.md" {
		t.Errorf("an ordinary reason: %q", got)
	}
	odd := partSubjState("the sections of %s", "prd")
	odd.Cause = partDocCannot("cannot read %s", "/tmp/a\nb.md")
	want := "partition-document: REFUSED — " + strconv.Quote("cannot read /tmp/a\nb.md") + "\npartition-subject: REFUSED — the sections of prd"
	if got := odd.Error(); got != want || strings.Count(got, "\n") != 1 {
		t.Errorf("%q, want %q", got, want)
	}
}
