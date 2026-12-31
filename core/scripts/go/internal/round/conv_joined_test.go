package round

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// convJoined is a scene whose series has a name of its own.
type convJoined struct {
	*convScene
	series string
}

type convJoinedVerb struct {
	Name string
	Run  func(base.World, []string) base.Result
}

var convJoinedVerbs = []convJoinedVerb{{ConvergeVerb, Converge}, {ConvergeStateVerb, ConvergeState}, {ConvergeKindsVerb, ConvergeKinds}}

func (s convJoined) args() []string {
	return []string{"--series", s.series, "--transcript-dir", s.talk}
}

// run asks one verb and gives its answer and what it wrote on standard output.
func (s convJoined) run(verb func(base.World, []string) base.Result, args ...string) (base.Result, string) {
	before := len(s.c.Stdout())
	r := verb(s.w, args)
	return r, s.c.Stdout()[before:]
}

// commits puts a file into the project at the World's root and commits it at a time. No git goes on working in the
// tree once the commit is made.
func (s *convScene) commits(at, rel, text string) {
	s.t.Helper()
	s.put(s.w.Root+"/"+rel, text)
	convTestGit(s.t, s.w, s.w.Root, at, "add", "-f", rel)
	convTestGit(s.t, s.w, s.w.Root, at, "-c", "maintenance.auto=false", "-c", "gc.auto=0", "commit", "-q", "-m", "x")
}

// installs commits versions into the project at the World's root: version, time, version, time.
func (s *convScene) installs(pairs ...string) {
	s.t.Helper()
	for i := 0; i < len(pairs); i += 2 {
		s.commits(pairs[i+1], convKVersionFile, "version: "+pairs[i]+"\n")
	}
}

// convJoinedAnswer is an answer as one text: the exit, the findings in order, the values by name, the output.
func convJoinedAnswer(r base.Result, out string) string {
	s := fmt.Sprintf("exit %d status %q reason %q\n", r.Exit, r.Status, r.Reason)
	for _, f := range r.Findings {
		s += fmt.Sprintf("%+v\n", f)
	}
	return s + fmt.Sprintf("%q\n", r.Values) + out
}

// convJoinedWord is the reason word an answer gives for an arm it did not judge, "" for none.
func convJoinedWord(r base.Result, arm string) string {
	for _, l := range strings.Split(r.Values[ConvValueUnjudged], "\n") {
		if word, ok := strings.CutPrefix(l, arm+"\t"); ok {
			return word
		}
	}
	return ""
}

func convJoinedHas(r base.Result, arm string) bool {
	return slices.Contains(strings.Split(convSceneArms(r.Findings), " "), arm)
}

// convJoinedForeign is a structured repair record.
func convJoinedForeign() string {
	return convJ3TestEntry("other", convJ3TestSha("1"), convJ3TestSha("2"), "x", "repaired")
}

const convJoinedOpen = "2026-05-01T01:00:00Z" // when the open series' first pass was invoked

// convJoinedSeriesMade is the rulebook and the two installs convJoinedOpenSeries begins from, in each layout.
var convJoinedSeriesMade = [2]*basetest.Prepared{convJoinedSeriesState(), convJoinedSeriesState(basetest.Installed())}

func convJoinedSeriesState(opts ...basetest.Option) *basetest.Prepared {
	return basetest.Prepare(func(m *basetest.Making) error {
		for _, c := range [][3]string{
			{convKDay3, convEraRulebook, "rule: " + ConvEraToken + " caps.\n"},
			{convKDay1, convKVersionFile, "version: 0.600.0\n"},
			{convKDay4, convKVersionFile, "version: 0.960.0\n"},
		} {
			if err := convPreparedCommit(m.World, c[0], c[1], c[2], "x"); err != nil {
				return err
			}
		}
		return nil
	}, opts...)
}

// convJoinedOpenSeries is a requirements series whose second pass stands open, with a fault for each of the arms
// K3, N, R, H, J3-DEFERRAL and D, in a project that installed every rule before the series opened.
func convJoinedOpenSeries(t *testing.T, installed bool, opts ...basetest.Option) convJoined {
	t.Helper()
	made := convJoinedSeriesMade[0]
	if installed {
		made = convJoinedSeriesMade[1]
	}
	w, c, _ := made.Copy(t, opts...)
	s := convJoined{convScene: convSceneOver(t, w, c)}
	s.series = s.dir + "/requirements-adversarial-"

	filler := strings.Join(mergeAdvRepairTestFiller(40), "\n") + "\n"
	old, now := filler, filler+mergeAdvRepairTestNew+"\n"
	s.put(s.w.Root+"/plan/doc.md", now)
	pass := func(n int, text string, lines ...string) {
		s.put(fmt.Sprintf("%sp%d.md", s.series, n), mergeAdvDeriveTestPass(append([]string{
			"artifact: plan/doc.md", "artifact_sha: " + mergeAdvDeriveTestSha(text), "repair_share_measure: words",
			"verdict: " + convVerdictNotMet, fmt.Sprintf("invoked_at: 2026-05-01T%02d:00:00Z", n)}, lines...), nil,
			"### F-1 MAJOR x\nquote: "+mergeAdvRepairTestNew, "### F-2 MAJOR y"))
	}
	pass(1, old, "findings_critical: 1", "findings_major: 7")
	pass(2, now, "findings_critical: 0", "findings_major: 6", "shard_tool_use_ids: 1=toolu_a", "findings_major_repair_introduced: 2")
	if notes := mergeAdvSnapPublish(s.w, s.dir, map[string][]byte{mergeAdvDeriveTestSha(old): []byte(old), mergeAdvDeriveTestSha(now): []byte(now)}); len(notes) != 0 {
		t.Fatal(notes)
	}
	s.put(s.dir+"/other-repair-p1.md", convJoinedForeign())
	s.put(s.dir+"/coe-deferral-p1.md", convJ3TestDefer("1.md#F-1", "requirements"))
	return s
}

const convJoinedOpenArms = "k3 n r h j3-deferral d"

// convJoinedGits records the git commands a World starts.
func convJoinedGits(w *base.World) *[]string {
	var said []string
	run := w.Run
	w.Run = func(c base.Cmd) base.Out {
		said = append(said, c.Dir+": "+strings.Join(c.Argv, " "))
		return run(c)
	}
	return &said
}

// A running series is told to go on whatever the gate would say of it: neither of the two other verbs asks one
// of the gate's arms, or starts a command for one.
func TestConvJoinedStateAsksNoGateArm(t *testing.T) {
	basetest.Beside(t)
	s := convJoinedOpenSeries(t, false)
	said := convJoinedGits(&s.w)

	full, out := s.run(Converge, s.args()...)
	if got := convSceneArms(full.Findings); full.Exit != 1 || got != convJoinedOpenArms {
		t.Fatalf("the gate: exit %d findings %q, want exit 1 and %q\n%s\n%s", full.Exit, got, convJoinedOpenArms, out, s.c.Stderr())
	}
	history := func(l string) bool { return strings.Contains(l, convKVersionFile) }
	if !slices.ContainsFunc(*said, history) {
		t.Fatalf("the gate read no install history: %q", *said)
	}

	// What the gate's verdict starts before its own arms is all the others may start.
	*said = nil
	r := convTestOpen(t, s.w, convModeFull, s.args()...)
	if res := r.convJudgeSeries(); res != nil {
		t.Fatalf("%+v", *res)
	}
	shared := slices.Clone(*said)
	gate := map[string]bool{}
	for _, arm := range []string{"k", "k2", "k3", "n", "r", "l", "l-intensity", "h", "j2", "j3", "j3-deferral", "p1j", "d"} {
		gate["converge-"+arm] = true
	}
	for _, v := range convJoinedVerbs[1:] {
		*said = nil
		r, out := s.run(v.Run, s.args()...)
		if r.Exit != 0 || r.Values[ConvValueOutcome] != "" {
			t.Errorf("%s: %s", v.Name, convJoinedAnswer(r, out))
		}
		for _, f := range r.Findings {
			if gate[f.Rule] {
				t.Errorf("%s: a finding of the gate's: %+v", v.Name, f)
			}
		}
		for _, l := range *said {
			if history(l) || !slices.Contains(shared, l) {
				t.Errorf("%s started %q", v.Name, l)
			}
		}
		for _, arm := range []string{"K", "K2", "K3", "N", "R", "L", "H", "J2", "J3", "J3-DEFERRAL", "P1J"} {
			if word := convJoinedWord(r, arm); word != "" {
				t.Errorf("%s: arm %s was asked: %s", v.Name, arm, word)
			}
		}
		if v.Name == ConvergeStateVerb && (r.Values[ConvValueState] != ConvStateContinue || len(r.Findings) != 0) {
			t.Errorf("state: %s", convJoinedAnswer(r, out))
		}
	}
}

// Two runs of a verb on one tree answer the same bytes and leave the tree as it was. The series reaches a
// resolution record, a citation of the operator and the gate's arms H and J2. The citation has no time and is verified twice, for the
// pass that walks on the record and for the count of releases.
func TestConvJoinedRunsAreRepeatable(t *testing.T) {
	basetest.Beside(t)
	s := convJoined{convScene: convSceneNewToChange(t, basetest.OnlyThisTest)}
	s.series = s.dir + "/x-adversarial-"
	s.installs("0.600.0", convKDay1, "0.960.0", convKDay4)
	s.approves(1)
	s.pass(1, convVerdictDivergent, 2, 0, "a")
	s.rec("CUT_SCOPE", 1, "a", "b", "operator_authorization: that day | \""+convSceneWords+"\"")
	s.pass(2, convVerdictNotMet, 0, 2, "b", "resolves_divergence: x-resolution-p1.md")
	s.pass(3, convVerdictMet, 0, 0, "c", "artifact: "+convJ2Spec)
	s.put(s.dir+"/"+convJ2Spec, "moved\n")
	s.put(s.dir+"/other-repair-p2.md", convJoinedForeign())
	before := s.tree()
	for _, v := range convJoinedVerbs {
		r, out := s.run(v.Run, s.args()...)
		first := convJoinedAnswer(r, out)
		if s.tree() != before {
			t.Fatalf("%s changed the tree", v.Name)
		}
		r2, out2 := s.run(v.Run, s.args()...)
		if second := convJoinedAnswer(r2, out2); second != first || out == "" {
			t.Errorf("%s: the second run differs\n%s\n%s", v.Name, first, second)
		}
		if s.tree() != before {
			t.Errorf("%s changed the tree on its second run", v.Name)
		}
		ok := false
		switch v.Name {
		case ConvergeVerb:
			ok = r.Exit == 1 && convSceneArms(r.Findings) == "h j2" && r.Values[ConvValueUnbounded] == "2"
		case ConvergeStateVerb:
			ok = r.Exit == 0 && r.Values[ConvValueState] == ConvStateConverged
		case ConvergeKindsVerb:
			ok = r.Exit == 0 && strings.Count(r.Values[ConvValueKinds], "\n") == len(convKinds)-1
		}
		if !ok {
			t.Errorf("%s: the series is not the one meant: %s\n%s", v.Name, first, s.c.Stderr())
		}
	}
}

// One series is judged alike in both layouts, from its root and from below it, by an absolute path and a
// relative one, by its prefix and by its files.
func TestConvJoinedPathsAndLayouts(t *testing.T) {
	basetest.Beside(t)
	first := ""
	for _, l := range []struct {
		name      string
		installed bool
		opts      []basetest.Option
	}{
		{"distribution", false, nil},
		{"installed", true, nil},
		{"distribution, below the root", false, []basetest.Option{basetest.In("sub/dir")}},
		{"installed, below the root", true, []basetest.Option{basetest.In("sub/dir")}},
	} {
		s := convJoinedOpenSeries(t, l.installed, l.opts...)
		s.w.Run = convMemoRun(s.w.Run)
		rel := strings.TrimPrefix(s.series, s.w.Root+"/")
		if below, ok := strings.CutPrefix(s.w.Cwd, s.w.Root+"/"); ok {
			rel = strings.Repeat("../", strings.Count(below, "/")+1) + rel
		}
		talk := []string{"--transcript-dir", s.talk}
		for _, c := range []struct {
			name string
			args []string
		}{
			{"absolute prefix", []string{"--series", s.series}},
			{"relative prefix", []string{"--series", rel}},
			{"absolute files", []string{s.series + "p1.md", s.series + "p2.md"}},
			{"relative files", []string{rel + "p1.md", rel + "p2.md"}},
		} {
			r, out := s.run(Converge, append(c.args, talk...)...)
			if got := convSceneArms(r.Findings); r.Exit != 1 || got != convJoinedOpenArms {
				t.Errorf("%s, %s: exit %d findings %q", l.name, c.name, r.Exit, got)
			}
			// Every spelling of the series' directory is one word, and what is left is the answer.
			dir := func(p string) string { return strings.TrimSuffix(p, "/requirements-adversarial-") }
			text := convJoinedAnswer(r, out)
			for _, p := range []string{s.w.Cwd + "/" + dir(rel), s.dir, dir(rel)} {
				text = strings.ReplaceAll(text, p, "<dir>")
			}
			text = strings.ReplaceAll(text, s.w.Root, "<root>")
			if first == "" {
				first = text
			}
			if text != first {
				t.Errorf("%s, %s:\n%s\nwant\n%s", l.name, c.name, text, first)
			}
		}
	}
}

// The gate's exit is its findings alone; an arm that could not judge is a line of its values.
func TestConvJoinedExitAndValues(t *testing.T) {
	basetest.Beside(t)
	s := convJoined{convScene: convSceneNewToChange(t, basetest.OnlyThisTest)}
	s.series = s.dir + "/x-adversarial-"
	s.installs("0.600.0", convKDay1, "0.960.0", "2026-05-01T09:00:01Z")
	s.put(s.dir+"/"+convJ2Spec, "moved\n")
	// Pass 10 is the last one, though its name sorts before pass 9's.
	s.pass(9, convVerdictNotMet, 1, 0, "")
	s.pass(10, convVerdictMet, 0, 0, "c", "artifact: "+convJ2Spec)
	s.put(s.dir+"/x-repair-p9.md", convJoinedForeign())
	lines := func(r base.Result) {
		t.Helper()
		for _, l := range strings.Split(r.Values[ConvValueUnjudged], "\n") {
			arm, word, ok := strings.Cut(l, "\t")
			if !ok || arm == "" || word == "" || strings.ContainsAny(word, "\t ") {
				t.Errorf("not judged line %q", l)
			}
		}
	}
	r, out := s.run(Converge, s.args()...)
	if _, there := r.Values[ConvValueOutcome]; r.Exit != 0 || len(r.Findings) != 0 || there || convJoinedWord(r, "J2") != convWhyLegacy {
		t.Errorf("converged, J2 not judged: %s\n%s", convJoinedAnswer(r, out), s.c.Stderr())
	}
	lines(r)
	if r.Values[ConvValuePass] != s.passAt(10) {
		t.Errorf("pass %q, want %q", r.Values[ConvValuePass], s.passAt(10))
	}

	// A finding beside the arm that is not judged: pass 9's repair left no record.
	convJoinedDrop(s.convScene, s.dir+"/x-repair-p9.md")
	r, out = s.run(Converge, s.args()...)
	if _, there := r.Values[ConvValueOutcome]; r.Exit != 1 || convSceneArms(r.Findings) != "h" || there || convJoinedWord(r, "J2") != convWhyLegacy {
		t.Errorf("a finding, J2 not judged: %s", convJoinedAnswer(r, out))
	}
	lines(r)
	s.put(s.dir+"/x-repair-p9.md", convJoinedForeign())

	// The nearest miss: opened a second later, the arm judges, and says so in a finding and no line.
	s.put(s.passAt(9), convTestPass("verdict: "+convVerdictNotMet, "findings_critical: 1", "findings_major: 0", "invoked_at: 2026-05-01T09:00:01Z"))
	r, out = s.run(Converge, s.args()...)
	if r.Exit != 1 || convSceneArms(r.Findings) != "j2" || convJoinedWord(r, "J2") != "" || r.Values[ConvValuePass] != s.passAt(10) {
		t.Errorf("J2 judged: %s", convJoinedAnswer(r, out))
	}
}
