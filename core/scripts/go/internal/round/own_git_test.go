package round

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// A seat with no spawn row is refused by the project's own history. In a repository that never held the rulebook the
// round could not be dated and was skipped by name; that repository's GIT_DIR is a fault, and no answer.
func TestJoinSeatRowsAskTheProjectsRepository(t *testing.T) {
	s := joinSeatTestSceneToChange(t, basetest.OnlyThisTest)
	twin := basetest.Twin(t, s.w) // before the first commit: it holds no history of the rulebook
	s.seat("z-tea-1.md", "x")
	s.commit(900)
	s.rulebook()
	s.commit(1000)
	s.seat("p-tea-1.md", "x")
	s.commit(1200)
	s.row("dev", "1/1", "", 1300)
	const owed = "no role-bound row"
	plain := s.w
	for _, r := range []struct{ name, value, refuses, fault string }{
		{"", "", owed, ""}, {"GIT_DIR", plain.Root + "/.git", owed, ""}, {"GIT_REFERENCE_BACKEND", "files://" + twin, owed, ""},
		{"GIT_DIR", twin, "", "GIT_DIR names"}, {"GIT_DIR", twin + "/nowhere", "", "names no git repository"},
	} {
		w := plain
		if r.name != "" {
			w = basetest.Inherit(plain, r.name, r.value)
		}
		got := JoinSeatRound(w, "p", 7, "")
		if !strings.Contains(strings.Join(got.Refusals, "\n"), r.refuses) || (r.refuses == "") != (len(got.Refusals) == 0) ||
			!strings.Contains(got.Fault, r.fault) || (r.fault == "") != (got.Fault == "") || len(got.Skips) != 0 {
			t.Errorf("%s=%s: %+v", r.name, r.value, got)
		}
	}
	if err := os.RemoveAll(filepath.Join(plain.Root, ".git")); err != nil {
		t.Fatal(err)
	}
	if got := JoinSeatRound(plain, "p", 7, ""); got.Fault != "" || len(got.Skips) != 1 {
		t.Errorf("in no repository: %+v", got)
	}
}

// The owed set of a second pass goes by when the project installed the rule. Refs from before that would leave the
// series unbound and every part owed.
func TestMergeOwedSetReadsTheProjectsRefs(t *testing.T) {
	basetest.Beside(t)
	for _, tc := range []struct {
		mode   string
		change func(map[string]string)
	}{
		{mergeAdvDeriveDocument, mergeAdvMainTestLastPart},
		{mergeAdvDeriveSubject, mergeAdvMainTestSame},
	} {
		s := mergeAdvMainTestRuledToChange(t, basetest.BetweenRuns, tc.mode, "1", 0).narrowed(tc.change) // commit-tree, below
		if tc.mode == mergeAdvDeriveDocument {
			s.owe("2", s.Shards[s.K-1].Key)
		} else {
			s.owe("2")
		}
		s.save()
		args := append(append([]string{"--derived"}, s.Args...), s.dir())
		owed := func() string {
			had := len(s.ctl.Stdout())
			if r := MergeMap(s.w, args); r.Exit != 0 {
				t.Fatalf("%s: exit %d %s", tc.mode, r.Exit, s.ctl.Stderr())
			}
			return s.ctl.Stdout()[had:]
		}
		want := owed()
		before := base.Git(s.w, s.w.Root, "-c", "user.name=t", "-c", "user.email=t@localhost", "commit-tree", "-m", "before", "4b825dc642cb6eb9a060e54bf8d69288fbee4904")
		s.w = basetest.Inherit(s.w, "GIT_REFERENCE_BACKEND", basetest.Refs(t, s.w, s.w.Root+"/.git", strings.TrimSpace(string(before.Stdout))))
		if got := owed(); got != want {
			t.Errorf("%s: owed %q, want %q", tc.mode, got, want)
		}
		if r, out := s.merge(); r.Exit != 0 || !strings.Contains(out, "MERGED: ") {
			t.Errorf("%s: the merge: exit %d %s %s", tc.mode, r.Exit, out, s.ctl.Stderr())
		}
	}
}
