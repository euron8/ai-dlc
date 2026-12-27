package round

import (
	"bytes"
	"io/fs"
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// convElicTestMoved is a sprint of n stories whose schema declares their directory at declared, dir being that
// directory for sprint 9 and tail its spelling in a shard.
func convElicTestMoved(t *testing.T, n int, declared, dir string) convElicTestScene {
	t.Helper()
	s := convElicTestNew(t, 0)
	was, err := record.SprintLoadSchema(s.w)
	if err != nil {
		t.Fatal(err)
	}
	if declared != "" {
		rel, _ := base.InLayout(s.w.Layout, "core/schemas/sprint-status.json")
		s.put("/"+rel, strings.Replace(mergeReviewBindTestSchema(t), `"`+was.StoriesDirT+`"`, `"`+declared+`"`, 1))
	}
	for i := range n {
		s.put("/"+dir+"/"+string(rune('a'+i))+".md", "story\n")
	}
	s.status("full")
	return s
}

// Arm L counts, orders and joins the stories of the directory the schema declares, wherever that is.
func TestConvArmLStoriesPlace(t *testing.T) {
	basetest.Beside(t)
	const slot = record.OutputName + "/planning-artifacts/s9/"
	for _, c := range []struct{ name, declared, dir, tail string }{
		{"today's", "", slot + "stories", "s9/stories"},
		{"beside today's", record.OutputName + "/planning-artifacts/s{sprint}/tales", slot + "tales", "s9/tales"},
		{"elsewhere in the state directory", record.OutputName + "/tales/s{sprint}", record.OutputName + "/tales/s9", "s9"},
		{"outside the state directory", "docs/tales/{sprint}/all", "docs/tales/9/all", "tales/9/all"},
	} {
		s := convElicTestMoved(t, 3, c.declared, c.dir)
		if c.declared != "" {
			s.put("stories/z.md", "no story any more\n")
		}
		shards := func(k string) (out []string) {
			for _, e := range convElicTestShards(k, "a", "b", "c") {
				out = append(out, strings.ReplaceAll(e, "s9/stories", c.tail))
			}
			return out
		}
		s.want(c.name+", no elicitation", nil, "converge-l", "3 stories", "")
		s.shards("stories-elicitation", convElicTestAfter, shards("3")...)
		s.want(c.name+", sharded", nil, "", "", "")
		s.put("/"+c.dir+"/d.md", "story\n")
		s.want(c.name+", a story more", nil, "converge-l", "elicit only the delta, stories d.md", "")
		s.shards("stories-elicitation-delta-k4", convElicTestAfter, "d.md|4|"+c.tail+"/d.md", "cross.md|4")
		s.want(c.name+", its delta", nil, "", "", "")
		s.status(convElicSingle)
		s.put("/"+record.OutputName+"/"+record.SnapshotName, "## Sprint Context\n- sprint_id: 9\n- validation_intensity: "+convElicSingle+"\n- pipeline_variant: none\n")
		s.want(c.name+", an intensity for two", nil, "converge-l-intensity", "with 4 story files in "+s.w.Root+"/"+c.dir+";", "")
	}
}

// A declared directory that cannot be read stops arm L, and is asked for by a stories series alone.
func TestConvArmLStoriesUndeclared(t *testing.T) {
	basetest.Beside(t)
	s := convElicTestMoved(t, 2, record.OutputName+"/planning-artifacts/s{sprint}/tales/", record.OutputName+"/planning-artifacts/s9/tales")
	if r, res := s.run(nil); res == nil || res.Exit != 2 || len(r.findings) != 0 {
		t.Errorf("a slash at the end: %+v %+v", res, r.findings)
	}
	rel, _ := base.InLayout(s.w.Layout, "core/schemas/sprint-status.json")
	s.put("/"+rel, "{\n")
	if r, res := s.run(nil); res == nil || res.Exit != 2 || len(r.findings) != 0 {
		t.Errorf("a schema that cannot be read: %+v %+v", res, r.findings)
	}
	s.put("coe-adversarial-p1.md", "x\n")
	r := convTestOpen(t, s.w, convModeFull, "--series", s.w.Root+"/"+s.base+"coe-adversarial-p")
	if res := r.convArmL(); res != nil || len(r.findings) != 0 {
		t.Errorf("another series: %+v %+v", res, r.findings)
	}
}

// What the shards say and what is said of them go by the declared directory.
func TestConvElicStoriesNames(t *testing.T) {
	judge := func(stories, delta []string, entries ...string) string {
		in := convElicIn{Sprint: "9", Place: "s9/tales", Intensity: convElicFull, Stories: stories, HasDir: true, Dir: convElicTestDir(entries...)}
		in.HasDelta, in.Delta = delta != nil, convElicTestDir(delta...)
		return convElicJudge(in).Why
	}
	sharded := []string{"1.md|3|s9/tales/a.md", "2.md|3|s9/tales/b.md", "3.md|3|s9/tales/c.md", "cross.md|3|s9/tales/|a=1 b=1 c=1"}
	for _, c := range []struct{ name, got, want string }{
		{"stories gone since", judge([]string{"a", "b"}, nil, sharded...), "tales/ changed since the elicitation: the shards record 3 stories and hold exactly the set those owed, and tales/ holds 2"},
		{"gone, incomplete before", judge([]string{"a", "b"}, nil, sharded[1:]...), "the shards record (tales/ holds 2)"},
		{"a story more", judge([]string{"a", "b", "c", "d"}, nil, sharded...), "record 3 stories, fewer than the 4 tales/ holds"},
		{"a delta over one voice", judge([]string{"a", "b"}, []string{"a.md"}, "1.md|1|s9/tales/|a=1 b=1"), "names one story file under s9/tales/"},
		{"named by pairs", judge([]string{"a", "b"}, nil, "1.md|3", "2.md|3", "3.md|3", "cross.md|3|s9/tales/|a=1 b=1"), "tales/ changed since"},
		{"pairs of another directory", judge([]string{"a", "b"}, nil, "1.md|3", "2.md|3", "3.md|3", "cross.md|3|s9/stories/|a=1 b=1"), "the shards name no story"},
	} {
		if !strings.Contains(c.got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, c.got, c.want)
		}
	}
}

// convElicTestSame cannot compare any file with bad.
type convElicTestSame struct {
	base.FS
	bad string
}

func (f convElicTestSame) SameFile(a, b string) (bool, error) {
	if b == f.bad {
		return false, fs.ErrPermission
	}
	return f.FS.SameFile(a, b)
}

// Stories declared outside the state directory are those of the project the series belongs to, not of the one the
// check runs in; a series of no known project is not judged.
func TestConvArmLStoriesProject(t *testing.T) {
	basetest.Beside(t)
	const slot = "/planning-artifacts/s9/"
	s := convElicTestMoved(t, 1, "docs/tales/{sprint}", "docs/tales/9")
	at := func(state string) *convRun {
		s.put(state+slot+"stories-adversarial-p1.md", convTestPass("verdict: EXIT_CONDITION_MET", "invoked_at: 2029-03-01T00:00:00Z"))
		s.put(state+convElicTestStatus(record.SprintPlanning)[len("/"+record.OutputName):], "sprint: 9\nvalidation_intensity: full\n")
		r := convTestOpen(t, s.w, convModeFull, "--series", s.w.Root+state+slot+"stories-adversarial-p")
		r.elic.stamp = func(string) (string, string) { return "2029-02-01T00:00:00Z", "ok" }
		return r
	}
	for _, name := range []string{"a", "b", "c"} {
		s.put("/other/docs/tales/9/"+name+".md", "story\n")
	}
	s.put("/other/"+convKVersionFile, "x\n")
	other := "/other/" + record.OutputName
	three := func(name string, r *convRun) {
		t.Helper()
		if res := r.convArmL(); res != nil || len(r.findings) != 1 || !strings.Contains(r.findings[0].Text, "over 3 stories") {
			t.Errorf("%s: %+v %+v", name, res, r.findings)
		}
	}
	refused := func(name, why string, r *convRun) {
		t.Helper()
		var said bytes.Buffer
		r.w.Stderr = &said
		if res := r.convArmL(); res == nil || res.Exit != 2 || !strings.Contains(said.String(), why) || len(r.findings) != 0 {
			t.Errorf("%s: %+v %+v %q", name, res, r.findings, said.String())
		}
	}
	three("another project's series", at(other))
	refused("a series of no known project", "no project is known", at("/store"))
	refused("a series below a project whose state directory is another", "no project is known", at("/other/depot"))
	own := s.w.Root + "/" + record.OutputName
	if err := os.RemoveAll(own); err != nil {
		t.Fatal(err)
	}
	three("another project's series, no state directory here", at(other))
	// This project's own state directory is a link into another installed project.
	if err := os.Symlink("other/depot", own); err != nil {
		t.Fatal(err)
	}
	s.put("/docs/tales/9/b.md", "story\n")
	r := at("/other/depot")
	if res := r.convArmL(); res != nil || len(r.findings) != 1 || !strings.Contains(r.findings[0].Text, "over 2 stories") {
		t.Errorf("a store this project links to: %+v %+v", res, r.findings)
	}
	for name, bad := range map[string]base.FS{
		"this state directory":       convElicTestSame{s.w.FS, own},
		"the version file above":     convElicTestFS{s.w.FS, s.w.Root + "/other/" + convKVersionFile},
		"the state directory beside": convElicTestSame{s.w.FS, s.w.Root + other},
	} {
		r := at(other)
		r.w.FS = bad
		refused(name+" cannot be looked at", "permission denied", r)
	}
}

// The series' own directory leads to the stories declared below it and beside it; its state directory may be a
// link's target.
func TestConvElicStoriesAt(t *testing.T) {
	const area = record.OutputName + "/planning-artifacts"
	for _, c := range [][3]string{
		{"/store/planning-artifacts/s9", area + "/s9/stories", "/store/planning-artifacts/s9/stories"},
		{"/store/plans/s9", area + "/s9/stories", "/store/plans/s9/stories"},
		{"/store/planning-artifacts/s9", area + "/s9x/tales", "/store/planning-artifacts/s9x/tales"},
		{"/store/planning-artifacts/s9", record.OutputName + "/tales/s9", "/store/tales/s9"},
		{"/store/planning-artifacts/s9", record.OutputName + "x/s9", ""},
		{"/store/planning-artifacts/s9", "docs/s9", ""},
	} {
		if got := convElicStoriesAt(c[0], c[1]); got != c[2] {
			t.Errorf("%s from %s: %s, want %s", c[1], c[0], got, c[2])
		}
	}
}
