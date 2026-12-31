package round

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func TestConvRecordUnusable(t *testing.T) {
	for p, bad := range map[string]bool{"d/x-resolution-p1.md": false, "d/x y.md": true, "a b/x.md": true, "d/x\ty.md": true, "x.md ": true, "x\ny": true, "x\u00a0\u00e9.md": false, "x\v\f\r": false} {
		if got := convRecordUnusable(p); (got != "") != bad || (bad && strings.Count(got, "Fix: ") != 1) {
			t.Errorf("%q: %q", p, got)
		}
	}
	for in, want := range map[string]string{"/a/./b//c/../d": "/a/b/d", "/../a": "/a", "/": "/", "/a/..": "/"} {
		if got := convPlain(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// Each place that reaches a record, with a sound record whose name has a blank or a pattern character and with the
// same one renamed. A record found in the directory stays a stop; one a pass cites resolves, and is named.
func TestConvRecordBlankSites(t *testing.T) {
	basetest.Beside(t)
	const met, open, hard = "EXIT_CONDITION_MET", "EXIT_CONDITION_NOT_MET", "DIVERGENT_HARD_BLOCK"
	change := func(name string, n int, from, to string) func(*convScene) {
		return func(s *convScene) { s.put(s.dir+"/"+name, convSceneRecord("CHANGE_APPROACH", n, from, to)) }
	}
	for _, c := range []struct {
		name          string
		build         func(s *convScene, rec string) // rec is the record's name
		n             int
		stop, resolve string
		arms          string // the findings with the blank
	}{
		{"the last pass, a hard block", func(s *convScene, rec string) {
			s.pass(1, open, 1, 0, "a")
			s.pass(2, hard, 2, 0, "b")
			change(rec, 2, "b", "c")(s)
		}, 2, "DIVERGENT", "RESOLVED", "f"},
		{"the last pass, a rise", func(s *convScene, rec string) {
			s.pass(1, open, 1, 0, "a")
			s.pass(2, open, 2, 0, "b")
			change(rec, 2, "b", "c")(s)
		}, 2, "DIVERGENT", "RESOLVED", "c c"},
		{"the last pass, a stall", func(s *convScene, rec string) {
			for n := 1; n <= 3; n++ {
				s.pass(n, open, 0, 4, "b")
			}
			change(rec, 3, "b", "c")(s)
		}, 3, "STALLED", "RESOLVED", "e e"},
		{"the last pass, the cap", func(s *convScene, rec string) {
			for n := 1; n <= 3; n++ {
				s.pass(n, open, 1, 0, "b")
			}
			change(rec, 3, "b", "c")(s)
		}, 3, "CAPPED", "RESOLVED", "i"},
		{"cited past a hard block", func(s *convScene, rec string) {
			s.pass(1, hard, 1, 0, "b")
			s.pass(2, met, 0, 0, "c", "resolves_divergence: "+rec)
			change(rec, 1, "b", "c")(s)
		}, 1, "CONVERGED", "CONVERGED", "i"},
		{"cited past a rise", func(s *convScene, rec string) {
			s.pass(1, open, 1, 0, "a")
			s.pass(2, open, 2, 0, "b")
			s.pass(3, met, 0, 0, "c", "resolves_divergence: "+rec)
			change(rec, 2, "b", "c")(s)
		}, 2, "CONVERGED", "CONVERGED", "i"},
		{"cited past the cap", func(s *convScene, rec string) {
			for n := 1; n <= 3; n++ {
				s.pass(n, open, 1, 0, "b")
			}
			s.pass(4, met, 0, 0, "c", "resolves_divergence: "+rec)
			change(rec, 3, "b", "c")(s)
		}, 3, "CONVERGED", "CONVERGED", "i"},
		{"cited past a close", func(s *convScene, rec string) {
			s.pass(1, met, 0, 0, "b")
			s.pass(2, met, 0, 0, "c", "resolves_divergence: "+rec)
			s.put(s.dir+"/"+rec, convSceneRecord("REOPEN_AFTER_MET", 1, "b", "c"))
		}, 1, "CONVERGED", "CONVERGED", "i"},
	} {
		scene := convSceneNew // one for every name: its passes and its rule are the same for each
		if strings.HasSuffix(c.name, "the cap") {
			scene = func(t *testing.T, _ ...basetest.Option) *convScene { return convSceneRuled(t) }
		}
		s := scene(t)
		s.approves(c.n)
		s.w.Run = convMemoRun(s.w.Run)
		for _, bad := range []string{"x y-resolution-p1.md", "x\ty-resolution-p1.md", "x[1]-resolution-p1.md", "x*-resolution-p1.md", "x?-resolution-p1.md"} {
			for _, good := range []bool{false, true} {
				rec, want := bad, c.stop
				if good {
					rec, want = "xy-resolution-p1.md", c.resolve
				}
				c.build(s, rec)
				r := s.want(c.name+" "+rec, want)
				named := 0
				for _, f := range r.Findings {
					if f.Path == s.dir+"/"+rec && f.Text == base.ShownName(f.Path+": "+convRecordUnusable(rec)) {
						named++
					}
				}
				if good && named != 0 || !good && (named == 0 || convSceneArms(r.Findings) != c.arms) {
					t.Errorf("%s %q: %d named, %+v", c.name, rec, named, r.Findings)
				}
				if g := s.gate(); !good && convSceneArms(g.findings) != c.arms {
					t.Errorf("%s %q at the gate: %+v", c.name, rec, g.findings)
				}
				if err := os.Remove(s.dir + "/" + rec); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

// Only a record of this series is named, once; one that cannot be read may be one, and does not end the run.
func TestConvRecordBlankOthers(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t)
	s.approves(1, 2)
	s.pass(1, "EXIT_CONDITION_NOT_MET", 1, 0, "a")
	s.pass(2, "DIVERGENT_HARD_BLOCK", 2, 0, "b")
	at := s.dir + "/x y-resolution-p2.md"
	s.put(at, convSceneRecord("CHANGE_APPROACH", 2, "b", "c", "resolves: other-adversarial-p2.md"))
	if r := s.want("another series' record", "DIVERGENT"); len(r.Findings) != 0 {
		t.Errorf("%+v", r.Findings)
	}
	s.put(at, convSceneRecord("CHANGE_APPROACH", 1, "a", "b"))
	if r := s.want("an earlier pass's record", "DIVERGENT"); convSceneArms(r.Findings) != "i" {
		t.Errorf("%+v", r.Findings)
	}
	// Not counted among the releases, and no answer for the sound record beside it.
	s.rec("CHANGE_APPROACH", 2, "b", "c")
	if r := s.want("beside a sound record", "RESOLVED"); convSceneArms(r.Findings) != "i" || s.gate().core.Releases != 1 {
		t.Errorf("%+v", r.Findings)
	}
	os.Remove(s.recAt(2))
	if err := os.Chmod(at, 0); err != nil {
		t.Fatal(err)
	}
	if r := s.want("one that cannot be read", "DIVERGENT"); convSceneArms(r.Findings) != "f" {
		t.Errorf("%+v", r.Findings)
	}
	// Beside a record on a timer: it may cite the same decision.
	s.put(s.dir+"/z-resolution-p2.md", convSceneRecord("CHANGE_APPROACH", 2, "b", "c", "operator_authorization:", "timed_decision: DP-7-2"))
	os.Rename(s.talk+"/one.jsonl", s.talk+"/one.kept")
	s.want("a timer beside one that cannot be read", "DIVERGENT")
	os.Rename(s.talk+"/one.kept", s.talk+"/one.jsonl")
	if !strings.Contains(s.c.Stderr(), "may cite too and cannot be read") {
		t.Errorf("%s", s.c.Stderr())
	}
	s.put(s.dir+"/z-resolution-p2.md", convSceneRecord("CHANGE_APPROACH", 2, "b", "c"))
	s.want("the operator's words beside it", "RESOLVED")
	os.Chmod(at, 0o644)
	s.put(at, convSceneRecord("CHANGE_APPROACH", 1, "a", "b", "operator_authorization:", "timed_decision: DP-7-2", "resolves: other-adversarial-p1.md"))
	s.put(s.dir+"/z-resolution-p2.md", convSceneRecord("CHANGE_APPROACH", 2, "b", "c", "operator_authorization:", "timed_decision: DP-7-2"))
	os.Remove(s.talk + "/one.jsonl")
	s.want("one that cites it first, by name", "DIVERGENT")
	os.Rename(at, s.dir+"/zz y-resolution-p2.md")
	s.want("one that cites it later", "RESOLVED")
	os.Rename(s.dir+"/zz y-resolution-p2.md", s.dir+"/zz y-resolution-p1.md")
	s.want("one that cites it first, by number", "DIVERGENT")
}

// The kinds answer takes the harder of the two readings of the artifact.
func TestConvKindsTwoReadings(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t, basetest.In("deep/er"))
	first, second := convSha([]byte("first\n")), convSha([]byte("second\n"))
	rel := "../../" + record.OutputName + "/planning-artifacts/s7/x-adversarial-"
	ask := func(name string, want bool) {
		t.Helper()
		r := ConvergeKinds(s.w, []string{"--series", rel})
		if strings.Contains(r.Values[ConvValueKinds], "REVERT_REPAIR\tRUNNABLE") != want {
			t.Errorf("%s: %+v", name, r)
		}
	}
	both := func(sha string) {
		s.pass(1, "EXIT_CONDITION_NOT_MET", 1, 0, "", "artifact: plan/doc.md", "artifact_sha: "+first)
		s.pass(2, "EXIT_CONDITION_NOT_MET", 1, 0, "", "artifact: plan/doc.md", "artifact_sha: "+sha)
	}
	both(first)
	s.put(s.w.Root+"/plan/doc.md", "second\n")
	ask("moved above, not seen from here", false)
	s.put(s.w.Cwd+"/plan/doc.md", "second\n")
	ask("moved in both", true)
	s.put(s.w.Cwd+"/plan/doc.md", "first\n")
	ask("moved above only", false)
	s.put(s.w.Root+"/plan/doc.md", "first\n")
	s.put(s.w.Cwd+"/plan/doc.md", "second\n")
	ask("moved here only", false)
	both(second)
	os.Remove(s.w.Cwd + "/plan/doc.md")
	os.Remove(s.w.Root + "/plan/doc.md")
	ask("on disk in neither", true)
}

// The directories above a pass are those of its path as spelled.
func TestConvRecordLinkedSprint(t *testing.T) {
	basetest.Beside(t)
	const span = "the export path that nobody asked for"
	before, after := span+"\n", "something else, and longer than the text before it was\n"
	build := func(home func(s *convScene, store string) string) *convScene {
		s := convSceneNew(t)
		s.approves(1)
		store := s.w.Root + "/store"
		s.put(store+"/s7/keep", "")
		if err := os.MkdirAll(filepath.Dir(s.dir), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(store+"/s7", s.dir); err != nil {
			t.Fatal(err)
		}
		s.put(home(s, store)+"/plan/doc.md", after)
		for _, d := range []string{before} { // the bytes before are in a snapshot
			p, _ := record.MergeSnapshotPath(s.dir, convSha([]byte(d)))
			s.put(p, d)
		}
		s.pass(1, "DIVERGENT_HARD_BLOCK", 2, 0, "", "artifact: plan/doc.md", "artifact_sha: "+convSha([]byte(before)))
		s.rec("CUT_SCOPE", 1, "b", "c", "artifact_sha_before: "+convSha([]byte(before)), "artifact_sha_after: "+convSha([]byte(after)),
			"artifact_bytes_before: 10", "artifact_bytes_after: 20", "scope_delta: cut \""+span+"\"")
		return s
	}
	s := build(func(s *convScene, store string) string { return store })
	s.want("above the link's target only", "DIVERGENT")
	s = build(func(s *convScene, store string) string { return filepath.Dir(s.dir) })
	s.want("above the link", "RESOLVED")
	// A snapshot of other bytes is the answer for its sha, though the file on disk has them.
	p, _ := record.MergeSnapshotPath(s.dir, convSha([]byte(after)))
	s.put(p, "x\n")
	s.want("a snapshot of other bytes", "DIVERGENT")
}

func TestConvRecordProject(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t)
	s.pass(1, "EXIT_CONDITION_NOT_MET", 1, 0, "a")
	r := convTestOpen(t, s.w, convModeState, s.args()...)
	other := s.w.Root + "/other"
	s.put(other+"/"+record.OutputName+"/s7/keep", "")
	s.put(s.w.Root+"/bare/keep", "")
	for link, to := range map[string]string{s.w.Root + "/" + record.OutputName + "/in": other + "/" + record.OutputName + "/s7"} {
		if err := os.Symlink(to, link); err != nil {
			t.Fatal(err)
		}
	}
	out := t.TempDir() + "/out"
	if err := os.Symlink(other+"/"+record.OutputName+"/s7", out); err != nil {
		t.Fatal(err)
	}
	physical, err := base.PhysicalPath(s.w.FS, s.w.Cwd, other)
	if err != nil {
		t.Fatal(err)
	}
	for rec, want := range map[string]string{
		s.recAt(1): s.w.Root,
		s.w.Root + "/" + record.OutputName + "/in/x.md": s.w.Root,
		out + "/x.md":           "",       // a directory stands as spelled and nothing stands above it
		out + "/../s7/x.md":     physical, // no directory as spelled: the one the system opens
		other + "/../bare/x.md": s.w.Root,
		other + "/" + record.OutputName + "/../../bare/x.md": s.w.Root,
	} {
		if got, err := r.convRecordProject(rec); err != nil || got != want {
			t.Errorf("%s: %q %v, want %q", rec, got, err, want)
		}
	}
}

func TestConvAnsweredTagLines(t *testing.T) {
	const act, tag = "2026-05-01T02:45:00.500Z", "- Pending decision: DP-7-2\n"
	for _, c := range []struct{ name, in, want string }{
		{"an entry", "## 2026-05-01T02:45:01Z -- x\n\n- Session: s\n" + tag, "2026-05-01T02:45:01Z"},
		{"in the same second", "## 2026-05-01T02:45:00Z -- x\n" + tag, ""},
		{"another decision", "## 2026-05-01T02:45:01Z -- x\n- Pending decision: DP-7-21\n", ""},
		{"below the fence", "## 2026-05-01T02:45:01Z -- x\n```text\n" + tag, ""},
		{"an entry repeated in a message", "## 2026-05-01T02:00:00Z -- x\n- Bytes: 55\n\n```text\n## 2026-05-01T02:45:01Z -- x\n" + tag + "```\n", ""},
		{"an entry inside a damaged one", "## 2026-05-01T02:00:00Z -- x\n- Bytes: 70\n\n```text\n## 2026-05-01T02:45:01Z -- x\n" + tag + "```\n", "2026-05-01T02:45:01Z"},
		{"a heading with a tab", "## 2026-05-01T02:45:01Z\t-- x\n" + tag, "2026-05-01T02:45:01Z"},
		{"a heading with no seconds", "## 2026-05-01T03:00 -- x\n" + tag, "2026-05-01T03:00Z"},
		{"a heading that opens with a letter", "## x 2026-05-01T02:45:01Z\n" + tag, ""},
		{"no heading", tag, ""},
		{"a NUL before the id", "## 2026-05-01T02:45:01Z -- x\n- Pending decision: \x00DP-7-2\n", "2026-05-01T02:45:01Z"},
		{"a NUL after the id", "## 2026-05-01T02:45:01Z -- x\n- Pending decision: DP-7-2\x00x\n", "2026-05-01T02:45:01Z"},
		{"a NUL before another id", "## 2026-05-01T02:45:01Z -- x\n- Pending decision: \x00DP-7-21\n", ""},
		{"a fence after a NUL ends nothing", "## 2026-05-01T02:45:01Z -- x\n\x00```\n" + tag, "2026-05-01T02:45:01Z"},
		{"the second entry", "## 2026-05-01T02:00:00Z -- x\n" + tag + "## 2026-05-01T03:00:00Z -- x\n" + tag, "2026-05-01T03:00:00Z"},
	} {
		if got := convAnsweredAfter(record.DecHistParse([]byte(c.in), nil, false).Entries, "DP-7-2", act); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// The cap asks beside the last pass, which need not stand beside the first.
func TestConvRecordBlankCap(t *testing.T) {
	basetest.Beside(t)
	s := convSceneRuled(t)
	s.approves(3)
	first := s.dir
	for n := 1; n <= 2; n++ {
		s.pass(n, "EXIT_CONDITION_NOT_MET", 1, 0, "b")
	}
	s.dir += "/more"
	s.pass(3, "EXIT_CONDITION_NOT_MET", 1, 0, "b")
	ask := func(name, state, arms string) {
		t.Helper()
		r := ConvergeState(s.w, []string{first + "/x-adversarial-p1.md", first + "/x-adversarial-p2.md", s.passAt(3), "--transcript-dir", s.talk})
		if r.Values[ConvValueState] != state || convSceneArms(r.Findings) != arms {
			t.Errorf("%s: %+v", name, r)
		}
	}
	s.put(s.dir+"/x y-resolution-p3.md", convSceneRecord("CHANGE_APPROACH", 3, "b", "c"))
	ask("with a blank", "CAPPED", "m")
	os.Rename(s.dir+"/x y-resolution-p3.md", s.recAt(3))
	ask("renamed", "RESOLVED", "")
}
