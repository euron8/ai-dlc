package round

import (
	"os"
	"path/filepath"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// project makes a repository at root that installs versions: version, time, version, time.
func (s *convScene) project(root string, pairs ...string) {
	s.t.Helper()
	s.put(root+"/x", "x\n")
	convTestGit(s.t, s.w, root, "", "init", "-q")
	for i := 0; i < len(pairs); i += 2 {
		s.put(root+"/"+convKVersionFile, "version: "+pairs[i]+"\n")
		convTestGit(s.t, s.w, root, pairs[i+1], "add", "-f", convKVersionFile)
		convTestGit(s.t, s.w, root, pairs[i+1], "-c", "maintenance.auto=false", "-c", "gc.auto=0", "commit", "-q", "-m", "x")
	}
}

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
	const old, now, march, june, series = "0.600.0", "0.960.0", convKDay3, "2026-06-01T00:00:00Z", "2026-05-01T00:00:00Z"
	type cell struct {
		name         string
		outer, inner []string
		physical     string // arm L's word, "" for a finding
		spelled      string // the other arms'
	}
	bound, early, late := []string{now, march}, []string{old, convKDay1}, []string{old, convKDay1, now, june}
	for _, c := range []cell{
		{"the release in the inner one alone", early, bound, "", convWhyNoStamp},
		{"the release in the outer one alone", bound, early, convWhyNoStamp, ""},
		{"later in the inner one", bound, late, convWhyPreEra, ""},
		{"no install in the inner one", bound, nil, convWhyNoHistory, ""},
		{"no install in the outer one", nil, bound, "", convWhyNoStamp},
		{"no install in either", nil, nil, convWhyNoHistory, convWhyNoStamp},
	} {
		s := convSceneNew(t, basetest.Installed())
		outer, inner := s.w.Root+"/outer", s.w.Root+"/inner"
		s.project(outer, c.outer...)
		s.project(inner, c.inner...)
		link := outer + "/" + convKTestSprint
		if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(inner+"/"+convKTestSprint, link); err != nil {
			t.Fatal(err)
		}
		s.w.Run = convMemoRun(s.w.Run) // no arm's files are committed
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
				if want != "" && c.outer == nil {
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
	for _, c := range []struct{ name, status, snapshot, want string }{
		{"a status", "sprint: 7\nvalidation_intensity: full\n", "", convWhyNoHistory},
		{"a snapshot", "", "- sprint_id: 7\n- validation_intensity: full\n", convWhyNoHistory},
		{"neither", "", "", convWhyNoRecord},
		{"one that owes nothing", "sprint: 7\nvalidation_intensity: standard\n", "", ""},
	} {
		s := convSceneNew(t, basetest.Installed())
		proj, store := s.w.Root+"/proj", s.w.Root+"/store"
		s.project(proj, "0.960.0", convKDay3)
		schema, _ := base.InLayout(s.w.Layout, "core/schemas/sprint-status.json")
		s.put(s.w.Root+"/"+schema, mergeReviewBindTestSchema(t))
		s.put(store+"/planning-artifacts/s7/stories/a.md", "a\n")
		s.put(store+"/planning-artifacts/s7/stories/b.md", "b\n")
		s.put(store+"/planning-artifacts/s7/stories-adversarial-p1.md", convJoinedPass(convVerdictMet, "0", convKDay5))
		if c.status != "" {
			s.put(store+status, c.status)
		}
		if c.snapshot != "" {
			s.put(store+"/"+record.SnapshotName, c.snapshot)
		}
		if err := os.Symlink("../store", proj+"/"+record.OutputName); err != nil {
			t.Fatal(err)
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
