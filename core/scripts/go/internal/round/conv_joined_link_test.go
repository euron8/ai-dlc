package round

import (
	"errors"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// convJoinedLinkArms is each arm a release dates, over a series it fails: those of convJoinedArms, and K, K3, J3
// and J3-DEFERRAL.
func convJoinedLinkArms() []convJoinedArm {
	seed := func(name string, lines []string, body string, files ...string) func(*convScene, string, string) string {
		return func(s *convScene, root, at string) string {
			dir := root + "/" + convKTestSprint + "/"
			for i := 0; i < len(files); i += 2 {
				s.put(dir+files[i], files[i+1])
			}
			major := "0"
			if body != "" {
				major = "1"
			}
			s.put(dir+name+"p1.md", convJoinedPass(convVerdictMet, major, at, lines...)+body)
			return dir + name
		}
	}
	return append([]convJoinedArm{
		{Arm: "K", Seed: seed("x-adversarial-", []string{"artifact: st"}, "", "st/a.md", "a\n", "st/b.md", "b\n")},
		{Arm: "K3", Seed: seed("requirements-adversarial-", []string{"artifact: prd.md", "artifact_sha: " + convSha([]byte("prd\n"))}, "", "prd.md", "prd\n")},
		{Arm: "J3", Seed: seed("x-adversarial-", nil, convJ3TestDoc("F-1"))},
		{Arm: "J3-DEFERRAL", Seed: seed("requirements-adversarial-", nil, "", "coe-deferral-p1.md", convJ3TestDefer("1.md#F-1", "requirements"))},
	}, convJoinedArms...)
}

// Two projects, and a series whose directory in the one is a link into the other. Arm L dates it by the project
// the directory physically stands in, every other arm by the one its path is spelled through.
func TestConvJoinedLinkBetweenProjects(t *testing.T) {
	basetest.Beside(t)
	const series = "2026-05-01T00:00:00Z"
	type cell struct {
		name         string
		outer, inner string // of convJoinedProjects
		physical     string // arm L's word, "" for a finding
		spelled      string // the other arms'
	}
	cells := []cell{
		{"the release in the inner one alone", "early", "bound", "", convWhyNoStamp},
		{"the release in the outer one alone", "bound", "early", convWhyNoStamp, ""},
		{"later in the inner one", "bound", "late", convWhyPreEra, ""},
		{"no install in the inner one", "bound", "none", convWhyNoHistory, ""},
		{"no install in the outer one", "none", "bound", "", convWhyNoStamp},
		{"no install in either", "none", "spare", convWhyNoHistory, convWhyNoStamp},
	}
	w, ctl, _ := convJoinedProjects.Copy(t)
	s := convSceneOver(t, w, ctl)
	schema, _ := base.InLayout(s.w.Layout, "core/schemas/sprint-status.json")
	s.put(s.w.Root+"/"+schema, mergeReviewBindTestSchema(t)) // arm L writes it: it is there for every cell
	run := s.w.Run
	for _, i := range rand.Perm(len(cells)) {
		c := cells[i]
		outer, inner := s.w.Root+"/"+c.outer, s.w.Root+"/"+c.inner
		for _, was := range cells { // what another cell left
			if err := errors.Join(os.RemoveAll(s.w.Root+"/"+was.outer+"/"+record.OutputName), os.RemoveAll(s.w.Root+"/"+was.inner+"/"+record.OutputName)); err != nil {
				t.Fatal(err)
			}
		}
		link := outer + "/" + convKTestSprint
		if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(inner+"/"+convKTestSprint, link); err != nil {
			t.Fatal(err)
		}
		s.w.Run = convMemoRun(run) // no arm's files are committed
		for _, a := range convJoinedLinkArms() {
			at := inner + "/" + convKTestSprint
			if err := os.RemoveAll(at); err != nil {
				t.Fatal(err)
			}
			if a.Arm == "L" {
				s.put(at+"/stories-elicitation.md", convTestPass("invoked_at: "+series))
			}
			name := convBase(a.Seed(s, inner, series))
			want, direct := c.spelled, c.physical
			switch a.Arm {
			case "L":
				want = c.physical
			case "H", "J2": // their word for no project above is another one
				if want != "" && c.outer == "none" {
					want = convWhyNoHistory
				}
			}
			ask := func(dir, want string) {
				t.Helper()
				j := convJoined{s, dir + "/" + convKTestSprint + "/" + name}
				r, out := j.run(Converge, j.args()...)
				if convJoinedHas(r, base.LowerASCII(a.Arm)) != (want == "") || convJoinedWord(r, a.Arm) != want {
					t.Errorf("%s, arm %s from %s: want word %q\n%s\n%s", c.name, a.Arm, convBase(dir), want, convJoinedAnswer(r, out), s.c.Stderr())
				}
			}
			ask(outer, want)
			if direct == "" || a.Arm == "L" { // spelled from the inner project, both readings are one
				ask(inner, direct)
			}
		}
	}
}

// The output directory is a link to a store of another name, which stands under no project: arm L reads the
// sprint status and the snapshot beside the sprint, and dates neither.
func TestConvJoinedLinkedStore(t *testing.T) {
	basetest.Beside(t)
	status := convElicTestStatus(record.SprintPlanning)[len("/"+record.OutputName):]
	w, ctl, _ := convJoinedProjects.Copy(t)
	s := convSceneOver(t, w, ctl)
	proj, store := s.w.Root+"/bound", s.w.Root+"/store"
	schema, _ := base.InLayout(s.w.Layout, "core/schemas/sprint-status.json")
	s.put(s.w.Root+"/"+schema, mergeReviewBindTestSchema(t))
	if err := os.Symlink("../store", proj+"/"+record.OutputName); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, status, snapshot, want string }{
		{"a status", "sprint: 7\nvalidation_intensity: full\n", "", convWhyNoHistory},
		{"a snapshot", "", "- sprint_id: 7\n- validation_intensity: full\n", convWhyNoHistory},
		{"neither", "", "", convWhyNoRecord},
		{"one that owes nothing", "sprint: 7\nvalidation_intensity: standard\n", "", ""},
	} {
		if err := os.RemoveAll(store); err != nil { // what another case left
			t.Fatal(err)
		}
		s.put(store+"/planning-artifacts/s7/stories/a.md", "a\n")
		s.put(store+"/planning-artifacts/s7/stories/b.md", "b\n")
		s.put(store+"/planning-artifacts/s7/stories-adversarial-p1.md", convJoinedPass(convVerdictMet, "0", convKDay5))
		if c.status != "" {
			s.put(store+status, c.status)
		}
		if c.snapshot != "" {
			s.put(store+"/"+record.SnapshotName, c.snapshot)
		}
		j := convJoined{s, proj + "/" + convKTestSprint + "/stories-adversarial-"}
		if r, out := j.run(Converge, j.args()...); r.Exit != 0 || convJoinedWord(r, "L") != c.want || len(r.Findings) != 0 {
			t.Errorf("%s: want %q\n%s\n%s", c.name, c.want, convJoinedAnswer(r, out), s.c.Stderr())
		}
	}
}

// A ".." takes off the name before it as long as what is left leads to directories; else the path is the one the
// system finds.
func TestConvKSpelled(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t, basetest.In("sub/dir"))
	convTestPut(t, w, "a/s1/x", "x\n")
	convTestPut(t, w, "far/t/x", "x\n")
	convTestPut(t, w, "far/only/x", "x\n")
	if err := os.Symlink("../far/t", w.Root+"/a/link"); err != nil {
		t.Fatal(err)
	}
	real, err := base.PhysicalPath(w.FS, "/", w.Root)
	if err != nil {
		t.Fatal(err)
	}
	for dir, want := range map[string]string{
		"../../a/./s1/":                   w.Root + "/a/s1",
		".":                               w.Root + "/sub/dir",
		w.Root + "//a/link":               w.Root + "/a/link",
		w.Root + "/a/link/../s1":          w.Root + "/a/s1",
		w.Root + "/a/link/../only":        real + "/far/only",
		w.Root + "/a/gone/../s1":          "",
		w.Root + "/a/s1/x/..":             "",
		"/../..":                          "",
		w.Root + "/a/s1/../link/../../a/": w.Root + "/a",
	} {
		if got := convTestTold(convKSpelled(w, dir)); got != want {
			t.Errorf("%s: %q, want %q", dir, got, want)
		}
	}
}
