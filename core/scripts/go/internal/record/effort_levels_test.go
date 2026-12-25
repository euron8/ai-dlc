package record_test

import (
	"reflect"
	"testing"

	"ai-dlc/internal/record"
)

// The five levels, in order; and a caller that changes its copy changes nobody else's.
func TestEffortLevels(t *testing.T) {
	want := []string{"low", "medium", "high", "xhigh", "max"}
	got := record.EffortLevels()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("EffortLevels() = %v, want %v", got, want)
	}
	got[0] = "changed"
	if again := record.EffortLevels(); !reflect.DeepEqual(again, want) {
		t.Fatalf("a caller's change reached the next caller: %v", again)
	}
}
