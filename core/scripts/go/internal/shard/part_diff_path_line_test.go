package shard

import (
	"strconv"
	"strings"
	"testing"
)

// A refusal over a shard directory names it as the caller did, also where the file is a child of a directory whose
// name holds a line end.
func TestPartDiffShardDirectoryNamedAsAsked(t *testing.T) {
	r := partDiffSeed(t)
	partDiffStub(t)
	const dir = "run/a\nTAIL/sd"
	if first := r.partDiffRun(r.w, "c0", "big", "--shard-dir", dir); first.Exit != 0 {
		t.Fatalf("exit %d: %s", first.Exit, first.PrintedErr)
	}
	got := r.partDiffRun(r.w, "c0", "big", "--shard-dir", dir, "--min-files", "2")
	said := string(got.PrintedErr)
	if got.Exit != 1 || !strings.Contains(said, strconv.Quote(dir+"/.manifest")) || strings.Count(said, "\n") != 1 {
		t.Errorf("exit %d, said %q", got.Exit, said)
	}
}
