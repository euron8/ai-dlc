package round

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// A record that cites the operator is not released by words that stand only in an older entry quoted in a message. The
// entry is known by the histories of the record's own project.
func TestConvCiteQuoted(t *testing.T) {
	basetest.Beside(t)
	pasted := func(s string) string {
		return record.DecHistFormat(record.DecHistEntry{Heading: "2026-04-30T00:00:0" + s + "Z -- (typed)", Before: []string{"- Session: s"}, Body: convSceneWords})
	}
	build := func() *convScene {
		s := convSceneNew(t)
		s.pass(1, "EXIT_CONDITION_NOT_MET", 1, 0, "a")
		s.pass(2, convVerdictDivergent, 2, 0, "b")
		s.rec("CHANGE_APPROACH", 2, "b", "c")
		return s
	}
	pastes := func(s *convScene, text string) {
		s.says(convSceneTyped("2026-05-01T02:30:10Z", "see what I said:\n"+text))
	}

	s := build()
	pastes(s, pasted("1"))
	s.want("a paste in no history", "RESOLVED")
	s.put(record.HistoryRequestsPath(s.w), pasted("1"))
	s.want("a paste of an entry on record", "DIVERGENT")
	if s.gate().core.Resolved {
		t.Error("the gate took words that stand only in a quoted entry")
	}
	s.says(convSceneTyped("2026-05-01T02:30:10Z", convSceneWords+"\n"+pasted("1")))
	s.want("own words over the paste", "RESOLVED")

	// The record's project is not the World's root: each root has an entry the other has not.
	project := s.w
	project.Root = s.dir
	s.put(record.HistoryRequestsPath(project), pasted("2"))
	pastes(s, pasted("2"))
	s.want("two roots, a paste the record's project has on record", "DIVERGENT")
	if s.gate().core.Resolved {
		t.Error("two roots: the gate took words that stand only in a quoted entry")
	}
	pastes(s, pasted("1"))
	s.want("two roots, a paste only the World's root has on record", "RESOLVED")

	// A record above which there is no project is judged by the World's own histories.
	r := s.gate()
	away := t.TempDir() + "/x-resolution-p2.md"
	facts := convRecordFacts{Auth: "2026-05-01T02:30:00Z | \"" + convSceneWords + "\"", Kind: "CHANGE_APPROACH"}
	if home, err := r.convRecordProject(away); home != "" || err != nil {
		t.Fatalf("the record away has the project %q, %v", home, err)
	}
	if v, err := r.convReleaseCited(away, facts, r.convLast()); err != nil || !strings.Contains(v.Why, "no operator message") {
		t.Errorf("no project, a paste the World has on record: %+v %v", v, err)
	}
	pastes(s, pasted("2"))
	r = s.gate()
	if v, err := r.convReleaseCited(away, facts, r.convLast()); err != nil || v.Why != "" || v.Open {
		t.Errorf("no project, a paste the World has not on record: %+v %v", v, err)
	}

	// A project that cannot be looked for is an error, the one the timed release gives.
	s = build()
	s.approves(2)
	r = s.gate()
	r.w.FS = convUnreadFS{s.w.FS, "stat " + s.w.Root + "/" + record.OutputName, map[string]bool{}}
	_, want := r.convRecordProject(s.recAt(2))
	if _, err := r.convReleaseCited(s.recAt(2), facts, r.convLast()); want == nil || err == nil || err.Error() != want.Error() {
		t.Errorf("a project that cannot be found: %v, want %v", err, want)
	}
}

// A history that cannot be read: the gate refuses the record, the other verbs take it as it stands and say it was not
// checked. No transcript is missing, so the gate asks for none.
func TestConvCiteUnreadHistory(t *testing.T) {
	basetest.Beside(t)
	for _, path := range []func(base.World) string{record.HistoryRequestsPath, record.HistoryAnswersPath} {
		s := convSceneNew(t)
		s.pass(1, "EXIT_CONDITION_NOT_MET", 1, 0, "a")
		s.pass(2, convVerdictDivergent, 2, 0, "b")
		s.rec("CHANGE_APPROACH", 2, "b", "c")
		log := path(s.w)
		if err := os.MkdirAll(log, 0o755); err != nil {
			t.Fatal(err)
		}
		s.approves(2)
		if r := s.want("a message with no heading line", "RESOLVED"); r.Values[ConvValueUnverifiable] != "" {
			t.Errorf("a message with no heading line: unverifiable %q", r.Values[ConvValueUnverifiable])
		}
		if !s.gate().core.Resolved {
			t.Errorf("a message with no heading line: the gate refused it\n%s", s.c.Stdout())
		}
		s.says(convSceneTyped("2026-05-01T02:30:10Z", "## My plan\n"+convSceneWords))
		cannot := "the operator history " + log + " cannot be read"
		said := len(s.c.Stderr())
		if r := s.want("a message that may quote it", "RESOLVED"); !strings.HasPrefix(r.Values[ConvValueUnverifiable], s.recAt(2)+"\t") || !strings.Contains(r.Values[ConvValueUnverifiable], cannot) ||
			!strings.Contains(s.c.Stderr()[said:], "NOT VERIFIED: "+s.recAt(2)) {
			t.Errorf("a message that may quote it: unverifiable %q\n%s", r.Values[ConvValueUnverifiable], s.c.Stderr()[said:])
		}
		said = len(s.c.Stdout())
		if took, e := s.gate().core.Resolved, s.c.Stdout()[said:]; took || !strings.Contains(e, "its operator_authorization cannot be verified: "+cannot) || strings.Contains(e, "--transcript-dir") {
			t.Errorf("a message that may quote it: the gate took it %v\n%s", took, e)
		}
	}
}
