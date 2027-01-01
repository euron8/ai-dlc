package round

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func TestConvKindsDecide(t *testing.T) {
	refused := func(in convKindsIn) string {
		var out []string
		for _, r := range convKindsDecide(in) {
			if (r.Arm == "") != (r.Why == "") {
				t.Errorf("%+v", r)
			}
			if r.Arm != "" {
				out = append(out, r.Kind+":"+r.Arm)
			}
		}
		return strings.Join(out, " ")
	}
	for _, c := range []struct {
		in   convKindsIn
		want string
	}{
		{convKindsIn{Releases: 1, Ceiling: "1"}, "REVERT_REPAIR:F REOPEN_AFTER_MET:J"},
		{convKindsIn{Releases: 1, Ceiling: "1", OtherBytes: true, AnyMet: true}, ""},
		{convKindsIn{Releases: 2, Ceiling: "1", OtherBytes: true, AnyMet: true}, "CHANGE_APPROACH:I RESTART_CYCLE:I"},
		{convKindsIn{Releases: 2, Ceiling: "1", OtherBytes: true, AnyMet: true, Met: true}, ""},
		{convKindsIn{Releases: 2, Ceiling: "2", OtherBytes: true, AnyMet: true}, ""},
	} {
		if got := refused(c.in); got != c.want {
			t.Errorf("%+v: %q, want %q", c.in, got, c.want)
		}
	}
}

func TestConvKindsAnswer(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t)
	s.approves(1, 2)
	doc := s.w.Root + "/plan/doc.md"
	s.put(doc, "first\n")
	first := convSha([]byte("first\n"))
	s.pass(1, "EXIT_CONDITION_NOT_MET", 1, 0, "", "artifact: plan/doc.md", "artifact_sha: "+first)
	ask := func(name string, want ...string) {
		t.Helper()
		before := len(s.c.Stdout())
		r := ConvergeKinds(s.w, s.args())
		out := s.c.Stdout()[before:]
		rows := strings.Split(r.Values[ConvValueKinds], "\n")
		if r.Exit != 0 || len(rows) != 5 || strings.Count(out, "\n") != 5 {
			t.Fatalf("%s: %+v\n%s", name, r, out)
		}
		for i, row := range rows {
			f := strings.Split(row, "\t")
			got, line := "", "KIND "+f[0]+" RUNNABLE"
			if f[1] != "RUNNABLE" {
				got, line = f[2], "KIND "+f[0]+" REFUSED "+f[2]+": "+f[3]
			}
			if f[0] != convKinds[i] || got != want[i] || strings.Split(out, "\n")[i] != line {
				t.Errorf("%s: %q %q, want %q", name, row, strings.Split(out, "\n")[i], want[i])
			}
		}
	}
	// In the order the kinds are declared: cut, revert, change, restart, re-open.
	ask("one pass", "", "F", "", "", "J")
	s.put(doc, "second\n")
	ask("one pass, the bytes on disk moved", "", "F", "", "", "J")
	s.put(doc, "first\n")
	s.pass(2, "DIVERGENT_HARD_BLOCK", 2, 0, "", "artifact: plan/doc.md", "artifact_sha: "+first)
	ask("the bytes on disk are the first pass's", "", "F", "", "", "J")
	s.put(doc, "second\n")
	ask("the bytes on disk moved", "", "", "", "", "J")
	s.put(doc, "first\n")
	s.pass(2, "DIVERGENT_HARD_BLOCK", 2, 0, "", "artifact: plan/gone.md", "artifact_sha: "+convSceneSha("b"))
	ask("no artifact on disk: the last pass's sha", "", "", "", "", "J")
	s.pass(2, "DIVERGENT_HARD_BLOCK", 2, 0, "b", "resolves_divergence: x-resolution-p1.md")
	s.pass(1, "EXIT_CONDITION_MET", 0, 0, "a")
	s.rec("CHANGE_APPROACH", 1, "a", "b")
	ask("released once", "", "", "I", "I", "")
	s.c.SetEnv(ConvReleaseCeilingEnv, "2")
	ask("a ceiling of two", "", "", "", "", "")
	s.c.SetEnv(ConvReleaseCeilingEnv, "")
	os.Remove(s.recAt(1))
	s.rec("CHANGE_APPROACH", 2, "b", "c")
	ask("a record for the last pass is replaced, not added", "", "", "", "", "")
	s.rec("CUT_SCOPE", 2, "b", "c", "operator_authorization: 2026-05-01T02:30:00Z | \"please cut the R\u00c9SUM\u00c9 section\"")
	ask("a record refused for its letters is one release and is replaced too", "", "", "", "", "")
	s.rec("CHANGE_APPROACH", 2, "b", "c")
	os.Remove(s.passAt(1))
	os.Remove(s.passAt(2))
	if r := ConvergeKinds(s.w, s.args()); r.Exit != 0 {
		t.Errorf("no series: %+v", r)
	}
	// A list of files is compared as the list it is, never as the file that lists them.
	s = convSceneNew(t)
	list := "one=" + convSceneSha("a") + " two=" + convSceneSha("b")
	s.put(s.dir+"/list.md", "x\n")
	s.pass(1, "EXIT_CONDITION_NOT_MET", 1, 0, "", "artifact: "+s.dir+"/list.md", "artifact_sha: "+list)
	s.pass(2, "EXIT_CONDITION_NOT_MET", 1, 0, "", "artifact: "+s.dir+"/list.md", "artifact_sha: "+list)
	ask("the same list twice", "", "F", "", "", "J")
	s.pass(1, "EXIT_CONDITION_NOT_MET", 1, 0, "")
	ask("an earlier pass with no sha", "", "F", "", "", "J")
}

// Bytes that an earlier pass wrote in the other form are no other bytes, so there is nothing to revert to.
func TestConvKindsForms(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name, first, last string
		now               string // the story on disk
		runnable          bool
	}{
		{"one form", convFormSha("", convFormWas), convFormSha("", convFormWas), convFormWas, false},
		{"a bare sha, then a list", convFormSha("", convFormWas), convFormSha("7-1-a", convFormWas), convFormWas, false},
		{"a list, then a bare sha", convFormSha("7-1-a", convFormWas), convFormSha("", convFormWas), convFormWas, false},
		{"other bytes, a bare sha and a list", convFormSha("", convFormOne), convFormSha("7-1-a", convFormWas), convFormWas, true},
		{"other bytes, a list and a bare sha", convFormSha("7-1-a", convFormOne), convFormSha("", convFormWas), convFormWas, true},
		{"the last pass's story moved on disk", convFormSha("7-1-a", convFormWas), convFormSha("", convFormWas), convFormOne, true},
		{"two stories, then one of them", convFormSha("7-1-a", convFormWas) + " " + convFormSha("7-2-b", convFormTwo), convFormSha("", convFormWas), convFormWas, true},
		{"the same bytes of another file, then a bare sha", convFormSha("7-3-c", convFormWas), convFormSha("", convFormWas), convFormWas, true},
		{"a bare sha, then the same bytes of another file", convFormSha("", convFormWas), convFormSha("7-3-c", convFormWas), convFormWas, true},
	} {
		s, rel, at := convFormScene(t)
		s.approves(2)
		s.put(at("7-1-a.md"), c.now)
		s.put(at("7-2-b.md"), convFormTwo)
		s.put(at("7-3-c.md"), convFormWas)
		art := "artifact: " + rel + "/7-1-a.md"
		s.pass(1, convVerdictNotMet, 2, 0, "", art, "artifact_sha: "+c.first)
		s.pass(2, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+c.last)
		want := "REVERT_REPAIR\tREFUSED\tF\t"
		if c.runnable {
			want = "REVERT_REPAIR\tRUNNABLE"
		}
		kinds := ConvergeKinds(s.w, s.args()).Values[ConvValueKinds]
		if !strings.Contains(kinds, want) || !strings.Contains(kinds, "CUT_SCOPE\tRUNNABLE") {
			t.Errorf("%s: %q, want %q", c.name, kinds, want)
		}
		if !c.runnable {
			// A kind that is printed as RUNNABLE, taken once.
			s.rec("CUT_SCOPE", 2, "a", "b", art, "artifact_sha_before: "+c.last, "artifact_sha_after: PENDING", "artifact_bytes_after: PENDING")
			s.want(c.name+", a cut to come", ConvStateResolved)
		}
	}
}

// Where the artifact reads one way from where the caller stands and another way from the pass, no one file is meant, and the text decides.
func TestConvKindsFormsTwoReadings(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		here     string // what lies where the caller stands
		above    string // what lies in the project
		runnable bool
	}{{"", convFormWas, false}, {convFormWas, convFormWas, false}, {convFormOne, convFormWas, true}, {convFormWas, convFormOne, true}} {
		s := convSceneNew(t, basetest.In("deep/er"))
		schema, _ := base.InLayout(s.w.Layout, "core/schemas/sprint-status.json")
		s.put(s.w.Root+"/"+schema, convSceneSchema(t, "sprint-status.json"))
		place, err := record.StoriesDeclared(s.w)
		if err != nil {
			t.Fatal(err)
		}
		art := place.Dir("7") + "/7-1-a.md"
		s.put(s.w.Root+"/"+art, c.above)
		if c.here != "" {
			s.put(s.w.Cwd+"/"+art, c.here)
		}
		s.pass(1, convVerdictNotMet, 2, 0, "", "artifact: "+art, "artifact_sha: "+convFormSha("7-1-a", convFormWas))
		s.pass(2, convVerdictNotMet, 2, 0, "", "artifact: "+art, "artifact_sha: "+convFormSha("", convFormWas))
		if kinds := ConvergeKinds(s.w, s.args()).Values[ConvValueKinds]; kinds == "" || strings.Contains(kinds, "REVERT_REPAIR\tRUNNABLE") != c.runnable {
			t.Errorf("%d bytes here: %q, want runnable %v", len(c.here), kinds, c.runnable)
		}
	}
}
