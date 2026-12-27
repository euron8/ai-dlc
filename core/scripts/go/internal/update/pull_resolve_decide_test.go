package update

import (
	"reflect"
	"testing"

	"ai-dlc/internal/basetest"
)

func TestPullRefRefused(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		facts pullRefFacts
		want  string
	}{
		{pullRefFacts{Base: "a", Theirs: "b", BaseIsAncestor: true, OnDefault: true}, ""},
		{pullRefFacts{Base: "a", Theirs: "b", OnDefault: true}, "base-is-ancestor"},
		{pullRefFacts{Base: "a", Theirs: "b", BaseIsAncestor: true}, "reachable-from-default-branch"},
		{pullRefFacts{Base: "a", Theirs: "a", BaseIsAncestor: true, OnDefault: true}, "not-equal-to-base"},
	} {
		if got := pullRefRefused(c.facts); got != c.want {
			t.Errorf("%+v: %q, want %q", c.facts, got, c.want)
		}
	}
}

func TestPullRangePaths(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		paths    []string
		fixtures []string
		delivers bool
	}{
		{nil, nil, false},
		{[]string{"docs/x", "VERSION", "scripts/y", "cores/z", "templates"}, nil, false},
		{[]string{"core/fixtures/a/run.sh", "core/fixtures/a/b/c", "core/fixtures/b/d"}, []string{"a", "b"}, false},
		{[]string{"core/fixtures/README"}, nil, true},
		{[]string{"core/fixtures/a/run.sh", "core/x"}, nil, true},
		{[]string{"templates/x"}, nil, true},
		{[]string{"core/we\tird"}, nil, true},
	} {
		fixtures, delivers := pullRangePaths(c.paths)
		if delivers != c.delivers || !reflect.DeepEqual(fixtures, c.fixtures) {
			t.Errorf("%q: %q %v", c.paths, fixtures, delivers)
		}
	}
}

func TestPullBranchAndFlatName(t *testing.T) {
	basetest.Beside(t)
	for ref, want := range map[string]bool{
		"refs/heads/main": true, "refs/heads/feature/ai-dlc-update/x": true, "refs/heads/ai-dlc-update": true,
		"refs/heads/ai-dlc-update/1.2.3-reconcile-x": false, "refs/heads/": false, "refs/tags/v1": false, "": false,
	} {
		if got := pullBranchSettled(ref); got != want {
			t.Errorf("%q: %v", ref, got)
		}
	}
	for dest, want := range map[string]string{
		pullScripts + "a.sh": "scripts/a.sh", "scripts/ai-dlc/go/x": "", "scripts/a.sh": "", ".claude/x": "",
	} {
		if got := pullFlatName(dest); got != want {
			t.Errorf("%q: %q", dest, got)
		}
	}
}
