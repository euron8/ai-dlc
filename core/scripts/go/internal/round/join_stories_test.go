package round

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// joinTestSchema writes the sprint schema into the scene's project, its stories directory moved to declared; "" is
// where it lies today.
func joinTestSchema(s *joinTestScene, declared string) {
	s.t.Helper()
	rel, _ := base.InLayout(s.w.Layout, "core/schemas/sprint-status.json")
	text := mergeReviewBindTestSchema(s.t)
	joinPartTestPut(s.t, s.w, s.w.Root+"/"+rel, text)
	if declared == "" {
		return
	}
	was, err := record.SprintLoadSchema(s.w)
	if err != nil {
		s.t.Fatal(err)
	}
	joinPartTestPut(s.t, s.w, s.w.Root+"/"+rel, strings.Replace(text, `"`+was.StoriesDirT+`"`, `"`+declared+`"`, 1))
	if now, err := record.SprintLoadSchema(s.w); err != nil || now.StoriesDirT != declared {
		s.t.Fatalf("the schema was not moved to %s (%v)", declared, err)
	}
}

// A files round's escalation that names a story no part edited is a lane of its own where the story lies in the
// declared stories directory of the sprint, and the fan-in's where it does not.
func TestJoinStoriesPlace(t *testing.T) {
	basetest.Beside(t)
	const (
		slot  = record.OutputName + "/planning-artifacts/s7/"
		moved = record.OutputName + "/planning-artifacts/s{sprint}/tales"
	)
	for _, c := range []struct {
		name, declared, sprint, file string
		lane                         bool
	}{
		{"a story", "", "7", slot + "stories/c.md", true},
		{"an epic", "", "7", slot + "epics/c.md", true},
		{"a file beside them", "", "7", slot + "tales/c.md", false},
		{"moved: a story", moved, "7", slot + "tales/c.md", true},
		{"moved: an epic", moved, "7", slot + "epics/c.md", true},
		{"moved: a file beside them", moved, "7", slot + "stories/c.md", false},
		{"moved out of the slot", "docs/tales/{sprint}", "7", "docs/tales/7/c.md", true},
		{"moved out of the slot, another sprint", "docs/tales/{sprint}", "7", "docs/tales/8/c.md", false},
		{"a story of a sprint given as 07", "", "07", record.OutputName + "/planning-artifacts/s07/stories/c.md", true},
		{"a story with a step upwards", "", "7", slot + "stories/../c.md", false},
	} {
		s := joinTestNew(t)
		if c.sprint != "7" {
			s.args[1], s.slot = c.sprint, record.OutputPath(s.w, "planning-artifacts/s"+c.sprint)
			s.dir = s.slot + "/shards/stories-repair-p1"
		}
		joinTestSchema(s, c.declared)
		joinPartTestPut(t, s.w, s.w.Root+"/"+c.file, "x\n")
		joinPartTestPut(t, s.w, s.dir+"/1.md", "### F-2 MINOR y\n- disposition: escalated\n- edit: "+c.file+"\n\n"+joinPartTestGood)
		res, out, errs := s.join()
		if res.Exit != 0 {
			t.Errorf("%s: exit %d\n%s%s", c.name, res.Exit, out, errs)
			continue
		}
		lane, fanin := strings.Contains(out, " files: "+c.file+" parts:"), strings.Contains(out, "FANIN: ESCALATED: 1.md F-2 MINOR y (lanes out)\n")
		if lane != c.lane || fanin == c.lane {
			t.Errorf("%s: a lane of its own %v, the fan-in's %v, want a lane %v\n%s", c.name, lane, fanin, c.lane, out)
		}
	}
}

// Without the declared directory a round whose lanes rest on it is not joined; any other is, a lane round included:
// it cuts no lanes.
func TestJoinStoriesUndeclared(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name, declared, artifact, edit string // declared "": no schema
		exit                           int
	}{
		{"an escalation that names a file", "", "stories", record.OutputName + "/planning-artifacts/s7/stories/c.md", 2},
		{"an escalation that names none", "", "stories", "n/a", 0},
		{"a lane round", "", "stories-serial", record.OutputName + "/planning-artifacts/s7/stories/c.md", 0},
		{"a directory with a slash at its end", record.OutputName + "/s{sprint}/tales/", "stories", record.OutputName + "/s7/tales/c.md", 2},
		{"a directory with a step to itself", "./s{sprint}/tales", "stories", "s7/tales/c.md", 2},
	} {
		s := joinTestNew(t)
		if c.declared != "" {
			joinTestSchema(s, c.declared)
		}
		s.args[3], s.dir = c.artifact, s.slot+"/shards/"+c.artifact+"-repair-p1"
		joinPartTestPut(t, s.w, s.dir+"/1.md", "### F-2 MINOR y\n- disposition: escalated\n- edit: "+c.edit+"\n\n"+joinPartTestGood)
		res, out, errs := s.join()
		_, err := s.w.FS.Stat(s.slot + "/" + c.artifact + "-repair-p1.md")
		if res.Exit != c.exit || (err == nil) != (c.exit == 0) || strings.Contains(errs, "the declared stories directory cannot be read: ") != (c.exit == 2) {
			t.Errorf("%s: exit %d, the record: %v\n%s%s", c.name, res.Exit, err, out, errs)
		}
	}
}

// A document round's lanes rest on no stories directory: it needs no schema, and a file its escalations name is not
// looked for, one whose name no disk can hold included.
func TestJoinStoriesDocumentRound(t *testing.T) {
	basetest.Beside(t)
	s := joinDocTestNew(t)
	s.repaired()
	if err := s.w.FS.Mkdir(s.w.Root+"/stories", 0o755); err != nil {
		t.Fatal(err)
	}
	at := s.dir + "/1.md"
	joinPartTestPut(t, s.w, at, "### F-9 MINOR y\n- disposition: escalated\n- edit: /stories/"+strings.Repeat("x", 300)+"/c.md\n\n"+s.read(at))
	s.seal("a1", at)
	res, out, errs := s.join()
	if res.Exit != 0 || !strings.Contains(out, "ESCALATED: 1.md F-9 MINOR y\n") || !strings.Contains(out, "LANE-EDGES: files, by edit set and 0 MOVED-CITE") {
		t.Errorf("exit %d\n%s%s", res.Exit, out, errs)
	}
}
