package update

import (
	"testing"

	"ai-dlc/internal/basetest"
)

func TestApplyActOf(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		core, bucket string
		want         applyAct
	}{
		{"core/a.md", "UPSTREAM-ONLY", applyActWrite},
		{"core/a.md", "UPSTREAM-ONLY-ADD+SETUP-TOKENS->SUBSTITUTE", applyActTokens},
		{"core/a.md", "UPSTREAM-DELETED+consumer-modified->CLASSIFY", applyActMerge},
		{"core/a.md", "UPSTREAM-DELETED", applyActDelete},
		{"core/a.md", "RELOCATE-MOVE+consumer-edited", applyActNone},
		{"core/a.md", "UPSTREAM-ONLY ", applyActUnknown},
		{"core/a.md", "NEW-UPSTREAM-DELETED", applyActUnknown},
		{"core/a.md", "SOME-NOOP", applyActUnknown},
		{"core/a.md", "PRE-RELOCATION-NOOP", applyActNone},
		{"core/new/a.md", "NOT-PLACED->CLASSIFY", applyActUnplaced},
		{"core/a.md", "", applyActUnknown},
		{"core/scripts/go/go.mod", "UPSTREAM-ONLY", applyActGoTree},
		{"core/scripts/go/go.mod", "UPSTREAM-DELETED", applyActGoTree},
		{"core/scripts/gone.md", "UPSTREAM-ONLY", applyActWrite},
	} {
		if got := applyActOf(c.core, c.bucket); got != c.want {
			t.Errorf("%s %q: %d, want %d", c.core, c.bucket, got, c.want)
		}
	}
}

func TestApplyMayDelete(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		bucket, now, base, theirs string
		want                      bool
	}{
		{"UPSTREAM-DELETED", "b", "b", "", true},
		{"UPSTREAM-DELETED", "x", "b", "", false},
		{"UPSTREAM-DELETED", "t", "b", "t", false},
		{"UPSTREAM-DELETED", "", "", "", false},
		{"ORPHANED-RELOCATED", "b", "b", "t", true},
		{"ORPHANED-RELOCATED", "t", "b", "t", true},
		{"ORPHANED-RELOCATED", "x", "b", "t", false},
		{"ORPHANED-RELOCATED", "", "b", "", false},
		{"UPSTREAM-ONLY", "b", "b", "b", false},
	} {
		if got := applyMayDelete(c.bucket, c.now, c.base, c.theirs); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}

func TestApplyBucketsBareTokens(t *testing.T) {
	basetest.Beside(t)
	if got := applyActOf("core/a.md", "SETUP-TOKENS->SUBSTITUTE"); got != applyActUnknown {
		t.Errorf("a word the classifier never gives: %d", got)
	}
}
