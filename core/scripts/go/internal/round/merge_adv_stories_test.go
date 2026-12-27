package round

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

// storiesTestSchema writes the sprint schema into a project, its stories directory moved to declared; "" is where
// it lies today.
func storiesTestSchema(t *testing.T, w base.World, declared string) {
	t.Helper()
	rel, _ := base.InLayout(w.Layout, "core/schemas/sprint-status.json")
	text := mergeReviewBindTestSchema(t)
	joinPartTestPut(t, w, w.Root+"/"+rel, text)
	if declared == "" {
		return
	}
	was, err := record.SprintLoadSchema(w)
	if err != nil {
		t.Fatal(err)
	}
	joinPartTestPut(t, w, w.Root+"/"+rel, strings.Replace(text, `"`+was.StoriesDirT+`"`, `"`+declared+`"`, 1))
	if now, err := record.SprintLoadSchema(w); err != nil || now.StoriesDirT != declared {
		t.Fatalf("the schema was not moved to %s (%v)", declared, err)
	}
}

// mergeAdvStoriesTestPlaces are the kinds of place a schema can declare, with the directory of sprint 9.
var mergeAdvStoriesTestPlaces = []struct{ name, declared, dir string }{
	{"beside today's", record.OutputName + "/planning-artifacts/s{sprint}/tales", record.OutputName + "/planning-artifacts/s9/tales"},
	{"elsewhere in the state directory", record.OutputName + "/tales/s{sprint}", record.OutputName + "/tales/s9"},
	{"outside the state directory", "docs/tales/{sprint}/all", "docs/tales/9/all"},
}

// A stories shard is held against the stories of the declared directory, whatever still lies in today's.
func TestMergeAdvCheckShardStoriesPlace(t *testing.T) {
	basetest.Beside(t)
	const old = mergeAdvMainTestSprint + "/stories"
	shard := func(sha string) []byte {
		return []byte(mergeAdvHdrTestShard(t, "artifact: ART", "artifact: stories", "SHA", sha))
	}
	path := mergeAdvMainTestSprint + "/shards/stories-p2/2.md"
	for _, c := range mergeAdvStoriesTestPlaces {
		w, ctl := basetest.World(t)
		storiesTestSchema(t, w, c.declared)
		check := func(name, reviewed string, exit int, want string) {
			t.Helper()
			had := len(ctl.Stdout())
			r := MergeAdvCheckShard(w, path, shard(seal.Sha([]byte(reviewed))), 1)
			if out := ctl.Stdout()[had:]; r.Exit != exit || !strings.HasPrefix(out, want) {
				t.Errorf("%s, %s: %+v\n%s%s", c.name, name, r, out, ctl.Stderr())
			}
		}
		mergeAdvKeysTestPut(t, w, path, "x")
		dir, last := mergeAdvPlaceSplit(c.dir)
		mergeAdvKeysTestPut(t, w, old+"/a.md", "old one")
		mergeAdvKeysTestPut(t, w, old+"/b.md", "old two")
		check("nothing there yet", "old two", 0, "SKIP: no subject resolvable: "+w.Root+"/"+dir+" holds no entry spelled exactly "+last+" with two or more")
		mergeAdvKeysTestPut(t, w, c.dir+"/a.md", "one")
		mergeAdvKeysTestPut(t, w, c.dir+"/b.md", "two")
		check("sound", "two", 0, "SHARD-OK\n")
		check("today's bytes", "old two", 1, "REFUSED: "+path+" ")
		if err := os.RemoveAll(filepath.Join(w.Root, old)); err != nil {
			t.Fatal(err)
		}
		check("other bytes, nothing in today's", "old two", 1, "REFUSED: "+path+" ")
	}
}

// The declared directory's name is read in its own letter case.
func TestMergeAdvCheckShardStoriesCase(t *testing.T) {
	basetest.Beside(t)
	w, ctl := basetest.World(t)
	storiesTestSchema(t, w, mergeAdvStoriesTestPlaces[0].declared)
	path := mergeAdvMainTestSprint + "/shards/stories-p2/2.md"
	for _, name := range []string{path, mergeAdvMainTestSprint + "/TALES/a.md", mergeAdvMainTestSprint + "/TALES/b.md"} {
		mergeAdvKeysTestPut(t, w, name, "x")
	}
	r := MergeAdvCheckShard(w, path, []byte(mergeAdvHdrTestShard(t, "artifact: ART", "artifact: stories", "SHA", seal.Sha([]byte("y")))), 1)
	if r.Exit != 0 || r.Status != "SKIP" {
		t.Errorf("%+v %s%s", r, ctl.Stdout(), ctl.Stderr())
	}
}

// A schema that cannot be read stops the check and the merge of a stories series, and is read for no other.
func TestMergeAdvStoriesUndeclared(t *testing.T) {
	basetest.Beside(t)
	w, ctl := basetest.World(t)
	rel, _ := base.InLayout(w.Layout, "core/schemas/sprint-status.json")
	mergeAdvKeysTestPut(t, w, rel, "{\n")
	check := func(series, sha string) base.Result {
		path := mergeAdvMainTestSprint + "/shards/" + series + "-p2/2.md"
		for name, text := range map[string]string{path: "x", mergeAdvMainTestSprint + "/" + series + "/a.md": "one", mergeAdvMainTestSprint + "/" + series + "/b.md": "two"} {
			mergeAdvKeysTestPut(t, w, name, text)
		}
		return MergeAdvCheckShard(w, path, []byte(mergeAdvHdrTestShard(t, "artifact: ART", "artifact: "+series, "SHA", seal.Sha([]byte(sha)))), 1)
	}
	if r := check("stories", "two"); r.Exit != 2 || r.Status != "" || !strings.Contains(ctl.Stderr(), "the declared stories directory") {
		t.Errorf("stories: %+v %s", r, ctl.Stderr())
	}
	if r := check("arch", "two"); r.Exit != 0 || r.Status != "" {
		t.Errorf("another series: %+v %s", r, ctl.Stderr())
	}
	if r := check("arch", "other"); r.Exit != 1 {
		t.Errorf("another series, other bytes: %+v %s", r, ctl.Stderr())
	}

	s := mergeAdvMainTestNew(t, mergeAdvDeriveFiles, "1", 3)
	s.marks()
	s.save()
	rel, _ = base.InLayout(s.w.Layout, "core/schemas/sprint-status.json")
	mergeAdvKeysTestPut(t, s.w, rel, "{\n")
	s.refused("a merge", 2, "the declared stories directory")
	had := len(s.ctl.Stderr())
	if r := MergeMap(s.w, []string{s.dir()}); r.Exit != 2 || !strings.Contains(s.ctl.Stderr()[had:], "the declared stories directory") {
		t.Errorf("a map: %+v %s", r, s.ctl.Stderr()[had:])
	}
	doc := mergeAdvMainTestNew(t, mergeAdvDeriveDocument, "1", 3)
	doc.marks()
	doc.save()
	mergeAdvKeysTestPut(t, doc.w, rel, "{\n")
	if r, out := doc.merge(); r.Exit != 0 {
		t.Errorf("a document's merge: %+v %s%s", r, out, doc.ctl.Stderr())
	}
}

// A merge and its map take the stories from the declared directory; today's may be gone or hold others.
func TestMergeAdversarialStoriesPlace(t *testing.T) {
	basetest.Beside(t)
	const old = mergeAdvMainTestSprint + "/stories"
	for _, c := range mergeAdvStoriesTestPlaces {
		s := mergeAdvMainTestNew(t, mergeAdvDeriveFiles, "1", 3)
		s.marks()
		s.save()
		storiesTestSchema(t, s.w, c.declared)
		s.refused(c.name+", nothing there yet", 1, "the artifact under review "+s.w.Root+"/"+c.dir+" is not a directory")
		if err := os.MkdirAll(filepath.Dir(filepath.Join(s.w.Root, c.dir)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(filepath.Join(s.w.Root, old), filepath.Join(s.w.Root, c.dir)); err != nil {
			t.Fatal(err)
		}
		mergeAdvKeysTestPut(t, s.w, old+"/z.md", "no story any more\n")
		mergeAdvKeysTestPut(t, s.w, old+"/y.md", "no story any more\n")
		had := len(s.ctl.Stdout())
		if r := MergeMap(s.w, []string{s.dir()}); r.Exit != 0 || strings.Count(s.ctl.Stdout()[had:], "\tS0") != 3 {
			t.Errorf("%s, the map: %+v %q %s", c.name, r, s.ctl.Stdout()[had:], s.ctl.Stderr())
		}
		mergeAdvKeysTestPut(t, s.w, c.dir+"/S02.md", "other bytes\n")
		s.refused(c.name+", other bytes", 1, "the shard reviewed other bytes")
		mergeAdvKeysTestPut(t, s.w, c.dir+"/S02.md", s.Files[old+"/S02.md"])
		if r, out := s.merge(); r.Exit != 0 || !strings.HasPrefix(out, "MERGED: ") {
			t.Errorf("%s: %+v %q %s", c.name, r, out, s.ctl.Stderr())
		}
	}
}

// A place outside the state directory is looked for in the project that has the series, else nowhere.
func TestMergeAdvStoriesDirProject(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	far := w
	far.Root = w.Root + "/tools/installed"
	storiesTestSchema(t, far, mergeAdvStoriesTestPlaces[2].declared)
	sprint := w.Root + "/" + mergeAdvMainTestSprint
	mergeAdvKeysTestPut(t, w, mergeAdvMainTestSprint+"/x.md", "x")
	if dir, err := mergeAdvStoriesDir(far, sprint, "stories"); err == nil {
		t.Errorf("no project known: %q", dir)
	}
	mergeAdvKeysTestPut(t, w, convKVersionFile, "0.1.0\n")
	if dir, err := mergeAdvStoriesDir(far, sprint, "stories"); err != nil || dir != w.Root+"/"+mergeAdvStoriesTestPlaces[2].dir {
		t.Errorf("the project above the series: %q %v", dir, err)
	}
	if dir, err := mergeAdvStoriesDir(far, sprint, "Stories"); err != nil || dir != sprint+"/Stories" {
		t.Errorf("another artifact: %q %v", dir, err)
	}
	storiesTestSchema(t, w, "")
	if dir, err := mergeAdvStoriesDir(w, w.Root+"/"+mergeAdvMainTestPlan+"/s9x", "stories"); err != nil || dir != w.Root+"/"+mergeAdvMainTestPlan+"/s9x/stories" {
		t.Errorf("a sprint directory that is no plain number: %q %v", dir, err)
	}
}
