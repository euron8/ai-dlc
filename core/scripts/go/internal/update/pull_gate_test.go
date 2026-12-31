package update

import (
	"errors"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func TestPullGate(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t, basetest.Installed())
	u, uw := newPullUpToChange(t, basetest.OnlyThisTest)
	git(t, uw, u.dir, "tag", "-a", "-m", "t", "annotated", u.ships)
	tagObject := git(t, w, u.dir, "rev-parse", "annotated")
	var asked []SelfupRange
	answer := SelfupAnswer{Outcome: SelfupDefer, Rows: []SelfupRow{{"SELF-UPDATE-DEFER", "p", "why"}, {"SELF-UPDATE-OK", "q", "r"}}}
	var fails error
	gate := func(_ base.World, r SelfupRange) (SelfupAnswer, error) {
		asked = append(asked, r)
		return answer, fails
	}
	step := func(args ...string) (base.Result, string, string) {
		return pullRan(c, func() base.Result { return pullGate(w, args, gate) })
	}
	refuses := func(name, word string, args ...string) {
		t.Helper()
		before := len(asked)
		r, out, errOut := step(args...)
		if r.Exit != 2 || out != "REFUSED gate "+word+" rc=2\n" || len(asked) != before {
			t.Errorf("%s: %+v %q %q", name, r, out, errOut)
		}
	}

	refuses("no clone yet", "dist-clone", u.base, u.ships)
	pullStamp(t, w.Root, "commit: "+u.base, "upstream: "+u.dir)
	if _, err := CloneFetch(w, CloneSpec{Project: w.Root, Upstream: u.dir, Theirs: "annotated"}); err != nil {
		t.Fatal(err)
	}
	refuses("a short id", "theirs-not-full-id", u.base, u.ships[:12])
	refuses("a branch", "theirs-not-full-id", u.base, "main")
	refuses("an id in no release", "ref-resolves-in-dist", u.base, strings.Repeat("0", 40))
	refuses("a tag object", "ref-resolves-in-dist", u.base, tagObject)
	refuses("an unknown base", "base-resolves-in-dist", "nope", u.ships)
	refuses("an empty base", "base-resolves-in-dist", "", u.ships)

	r, out, errOut := step(u.base[:10], u.ships)
	want := SelfupRange{Base: u.base, Theirs: u.ships, Consumer: w.Root}
	if r.Exit != 1 || r.Values["outcome"] != SelfupDefer || out != "GATE DEFER\nSELF-UPDATE-DEFER\tp\twhy\n" || len(asked) != 1 || asked[0] != want {
		t.Errorf("a defer: %+v %q %q %+v", r, out, errOut, asked)
	}
	answer = SelfupAnswer{Outcome: SelfupOK, Rows: []SelfupRow{{"SELF-UPDATE-OK", "q", "r"}}}
	if r, out, _ := step(u.base, u.ships); r.Exit != 0 || r.Values["outcome"] != SelfupOK || out != "GATE OK\n" {
		t.Errorf("an OK: %+v %q", r, out)
	}
	fails = errors.New("a caller's mistake")
	if r, out, _ := step(u.base, u.ships); r.Exit != 2 || r.Values["outcome"] != SelfupUndecided || out != "REFUSED self-update-gate rc=2\n" {
		t.Errorf("a gate that failed: %+v %q", r, out)
	}
	if r, out, _ := step(u.base); r.Exit != 2 || out != "" {
		t.Errorf("one argument: %+v %q", r, out)
	}
}
