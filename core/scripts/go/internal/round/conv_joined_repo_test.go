package round

import (
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const convJoinedBefore = "2026-03-09T23:59:59Z" // one second before convKDay3

// convJoinedArm is an arm dated by the install history, the release it binds from, the version just below it, and
// a sprint 7 series in the project at root that the arm fails.
type convJoinedArm struct {
	Arm, Release, Below string
	Early               string // the word for a series opened before the release
	Shallow             bool   // a shallow clone that shows the install dates the series
	Seed                func(s *convScene, root, at string) (series string)
}

var convJoinedArms = []convJoinedArm{
	{"L", "0.782.0", "0.781.9", convWhyPreEra, false, func(s *convScene, root, at string) string {
		schema, _ := base.InLayout(s.w.Layout, "core/schemas/sprint-status.json")
		s.put(s.w.Root+"/"+schema, mergeReviewBindTestSchema(s.t))
		s.put(root+convElicTestStatus(record.SprintPlanning), "sprint: 7\nvalidation_intensity: full\n")
		dir := root + "/" + convKTestSprint
		s.put(dir+"/stories/a.md", "a\n")
		s.put(dir+"/stories/b.md", "b\n")
		s.put(dir+"/stories-adversarial-p1.md", convJoinedPass(convVerdictMet, "0", at))
		return dir + "/stories-adversarial-"
	}},
	{"H", "0.733.0", "0.732.9", convWhyLegacy, true, func(s *convScene, root, at string) string {
		dir := root + "/" + convKTestSprint
		s.put(dir+"/x-adversarial-p1.md", convJoinedPass(convVerdictNotMet, "2", at))
		s.put(dir+"/x-adversarial-p2.md", convJoinedPass(convVerdictMet, "0", convKDay5))
		s.put(dir+"/other-repair-p1.md", convJoinedForeign())
		return dir + "/x-adversarial-"
	}},
	{"J2", "0.669.0", "0.668.9", convWhyLegacy, true, func(s *convScene, root, at string) string {
		dir := root + "/" + convKTestSprint
		s.put(dir+"/"+convJ2Spec, "moved\n")
		s.put(dir+"/x-adversarial-p1.md", convJoinedPass(convVerdictMet, "0", at, "artifact: "+convJ2Spec, "artifact_sha: "+convSceneSha("c")))
		return dir + "/x-adversarial-"
	}},
}

// convJoinedPass is a pass that names what it reviewed, as arm K asks: a file that is not there when more names none.
func convJoinedPass(verdict, major, at string, more ...string) string {
	if !strings.Contains(strings.Join(more, "\n"), "artifact: ") {
		more = append([]string{"artifact: docs/gone.md"}, more...)
	}
	return convTestPass(append(more, "verdict: "+verdict, "findings_critical: 0", "findings_major: "+major, "invoked_at: "+at)...)
}

func convJoinedDrop(s *convScene, path string) {
	s.t.Helper()
	if err := s.w.FS.Remove(path); err != nil {
		s.t.Fatal(err)
	}
}

// Arms L, H and J2 date a series by the real install history of the project it stands in, as the gate hands it to
// them: bound from the second of the install on, not judged before it, nor with no project above, nor through a
// clone whose history is cut short, save where the install that clone shows is no later than the series.
func TestConvJoinedInstallHistory(t *testing.T) {
	basetest.Beside(t)
	for _, a := range convJoinedArms {
		s := convSceneNewToChange(t, basetest.BetweenRuns, basetest.Installed())
		ask := func(name, root, at, word string) {
			t.Helper()
			j := convJoined{s, a.Seed(s, root, at)}
			r, out := j.run(Converge, j.args()...)
			found := convJoinedHas(r, base.LowerASCII(a.Arm))
			exit := 0
			if word == "" {
				exit = 1
			}
			if found != (word == "") || convJoinedWord(r, a.Arm) != word || r.Exit != exit {
				t.Errorf("%s, %s: want word %q exit %d\n%s\n%s", a.Arm, name, word, exit, convJoinedAnswer(r, out), s.c.Stderr())
			}
		}
		ask("no project above", s.w.Root, convKDay5, convWhyNoHistory)
		s.installs(a.Below, convKDay1)
		ask("an older version alone", s.w.Root, convKDay5, convWhyNoStamp)
		s.installs(a.Release, convKDay3)
		ask("opened as it was installed", s.w.Root, convKDay3, "")
		ask("opened a second before", s.w.Root, convJoinedBefore, a.Early)

		w, c, _ := convShallowNewer.Copy(t) // what the clone shows is newer than the release of any of the arms
		s = convSceneOver(t, w, c)
		clone := s.w.Root + "/shallow"
		after := convWhyNoHistory
		if a.Shallow {
			after = ""
		}
		ask("a shallow clone, opened as the install it shows", clone, convKDay3, after)
		ask("a shallow clone, opened a second before", clone, convJoinedBefore, convWhyNoHistory)
	}
}

// A repository named by the inherited environment is not the one that dates the series.
func TestConvJoinedInheritedRepository(t *testing.T) {
	basetest.Beside(t)
	s := convJoinedOpenSeries(t, true)
	// The other repository installed the release, and committed the rulebook, long after the series opened.
	other := convSceneNewToChange(t, basetest.OnlyThisTest, basetest.Installed())
	other.commits("2029-01-01T00:00:00Z", convEraRulebook, "rule: "+ConvEraToken+" caps.\n")
	other.installs("0.960.0", "2029-01-01T00:00:00Z")

	r, out := s.run(Converge, s.args()...)
	want := convJoinedAnswer(r, out)
	for _, arm := range []string{"k3", "n", "h", "j3-deferral"} {
		if !convJoinedHas(r, arm) {
			t.Fatalf("no finding of %s, which the history dates: %s", arm, want)
		}
	}
	git := other.w.Root + "/.git"
	named := []string{"GIT_DIR=" + git, "GIT_WORK_TREE=" + other.w.Root, "GIT_INDEX_FILE=" + git + "/index", "GIT_COMMON_DIR=" + git, "GIT_REFERENCE_BACKEND=files://" + git}
	for _, set := range [][]string{named, named[:1], named[1:2], named[2:3], named[3:4], named[4:]} {
		s.w.Run = base.OSRunEnv(s.w.Cwd, func() []string { return slices.Concat(basetest.CleanEnv(), set) })
		if slices.Contains(set, named[0]) {
			// The control: a git that keeps what it inherits reads the other history.
			leak := s.w.Run(base.Cmd{Dir: s.w.Root, Argv: []string{"git", "log", "--format=%cI", "-1", "--", convKVersionFile}})
			if !strings.HasPrefix(string(leak.Stdout), "2029-01-01") {
				t.Fatalf("%q does not reach a git: %q %s", set, leak.Stdout, leak.Stderr)
			}
		}
		r, out := s.run(Converge, s.args()...)
		if got := convJoinedAnswer(r, out); got != want {
			t.Errorf("%q changed the answer:\n%s\nwant\n%s", set, got, want)
		}
	}
}
