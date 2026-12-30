package jointest

import (
	"maps"
	"path"
	"regexp"
	"slices"
	"testing"
)

// Package extract reads step changes from the calls in a transcript, for a time that the project's own step record does
// not cover. It knows the programs below. A new caller of `snapshot update`'s function is a new way to change the step:
// give extract/calls_decide.go its rule and a seed, or say here that it sets no step.
var stepWriters = map[string]string{
	"state/deploy_verbs.go":     "deploy enter, deploy route and deploy unroute",
	"state/story_transition.go": "story transition, when its extra operations set the step",
	"state/drive.go":            "sets no step: it closes items",
	"state/retro_finish.go":     "retro finish",
	"gate/close_write.go":       "gate close, which writes the gate's own step",
	"round/wait_beat_report.go": "sets no step: it writes a row's status",
}

var stepWriterRE = regexp.MustCompile(`\brecord\.SnapshotUpdate\b`)

func stepWritersIn(src map[string]map[string]string) []string {
	found := map[string]bool{}
	for pkg, files := range src {
		for name, text := range files {
			if stepWriterRE.MatchString(text) {
				found[path.Join(path.Base(pkg), path.Base(name))] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(found))
}

func TestEveryProgramThatSetsTheStepIsKnown(t *testing.T) {
	want := slices.Sorted(maps.Keys(stepWriters))
	if got := stepWritersIn(statelistModuleSources(t)); !slices.Equal(got, want) {
		t.Errorf("the callers of record.SnapshotUpdate are %v, and the table names %v", got, want)
	}
	src := map[string]map[string]string{"m/gate": {"new.go": "f(record.SnapshotUpdate)"}, "m/seal": {"near.go": "f(record.SnapshotUpdateVerb)"}}
	if got := stepWritersIn(src); !slices.Equal(got, []string{"gate/new.go"}) {
		t.Errorf("seeds: %v", got)
	}
}
