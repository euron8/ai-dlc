package shard

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// partKnownMap maps one requirements file of w's root against a commit, and counts the reads of the base's bytes.
func partKnownMap(t *testing.T, w base.World, commit, path string) (rows []record.PartSubjectRow, old partDocBase, reads int) {
	t.Helper()
	run := w.Run
	w.Run = func(c base.Cmd) base.Out {
		if strings.Contains(strings.Join(c.Argv, " "), "cat-file blob ") {
			reads++
		}
		return run(c)
	}
	root, err := partDocPhysicalDir(w, w.Root)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(root + "/" + path)
	if err != nil {
		t.Fatal(err)
	}
	m := PartSubjectMapped{Base: commit, Root: root, bytes: map[string][]byte{"prd": data}, bases: map[string]partDocBase{}, spots: map[string]partDocSpot{}}
	rows, bad := partSubjFile(w, m, record.PartSubjectFile{Stem: "prd", Path: path})
	if bad != nil {
		t.Fatal(bad)
	}
	return rows, m.bases[path], reads
}

const partKnownWas = "# P\n\n## One\n\nold\n"

var partKnownMade = prepare(func(s *seeder) {
	s.put("specs/prd.md", partKnownWas)
	s.commit()
})

// What the subject's map read of the base stands for the file's own question where both name one file, and there alone.
func TestPartSubjectBaseIsReadOnce(t *testing.T) {
	basetest.Beside(t)
	const was, now = partKnownWas, "# P\n\n## One\n\nnew\n"
	seed := func(t *testing.T) (w base.World, commit string) {
		w, _, _ = partKnownMade.Copy(t)
		return w, branches(t, w)["main"]
	}
	alone := func(t *testing.T, path string) base.World {
		w, _ := basetest.WorldToChange(t, basetest.OnlyThisTest)
		partDocWrite(t, w.Root+"/"+path, was)
		return w
	}
	t.Run("one file", func(t *testing.T) {
		w, commit := seed(t)
		partDocWrite(t, w.Root+"/specs/prd.md", now)
		if rows, old, reads := partKnownMap(t, w, commit, "specs/prd.md"); len(rows) == 0 || !old.held || string(old.data) != was || old.name != "specs/prd.md" || reads != 1 {
			t.Errorf("%d rows, %+v, %d reads", len(rows), old, reads)
		}
	})
	t.Run("a directory with a line end in its name", func(t *testing.T) {
		const path = "sp\necs/prd.md"
		w := alone(t, path)
		commit := partDocCommit(t, w)
		partDocWrite(t, w.Root+"/"+path, now)
		if _, old, reads := partKnownMap(t, w, commit, path); !old.held || string(old.data) != was || old.name != path || reads != 2 { // two lines cannot be told apart, so git is asked again
			t.Errorf("%+v, %d reads", old, reads)
		}
	})
	t.Run("a directory that is a link now", func(t *testing.T) {
		w, commit := seed(t)
		partDocWrite(t, w.Root+"/moved/prd.md", now)
		if err := os.RemoveAll(w.Root + "/specs"); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("moved", w.Root+"/specs"); err != nil {
			t.Fatal(err)
		}
		if _, old, _ := partKnownMap(t, w, commit, "specs/prd.md"); old.held || old.name != "moved/prd.md" {
			t.Errorf("the file at the link's end is new, not %+v", old)
		}
	})
	t.Run("a link at the base", func(t *testing.T) {
		w := alone(t, "real/prd.md")
		if err := os.Symlink("real", w.Root+"/specs"); err != nil {
			t.Fatal(err)
		}
		commit := partDocCommit(t, w)
		partDocWrite(t, w.Root+"/real/prd.md", now)
		if _, old, reads := partKnownMap(t, w, commit, "specs/prd.md"); !old.held || string(old.data) != was || old.name != "real/prd.md" || reads != 1 {
			t.Errorf("%+v, %d reads", old, reads)
		}
	})
	// A repository in specs/ that has the commit, but whose work tree is set to a directory above the root: there the commit holds
	// no file of that name.
	t.Run("a repository in between with its work tree above", func(t *testing.T) {
		w, commit := seed(t)
		if err := os.CopyFS(w.Root+"/specs/.git", os.DirFS(w.Root+"/.git")); err != nil {
			t.Fatal(err)
		}
		root, err := partDocPhysicalDir(w, w.Root)
		if err != nil {
			t.Fatal(err)
		}
		conf := w.Root + "/specs/.git/config"
		partDocWrite(t, conf, partDocText(t, conf)+"[core]\n\tworktree = "+filepath.Dir(root)+"\n")
		partDocWrite(t, w.Root+"/specs/prd.md", now)
		if _, old, _ := partKnownMap(t, w, commit, "specs/prd.md"); old.held || old.name != filepath.Base(root)+"/specs/prd.md" {
			t.Errorf("%+v", old)
		}
	})
	t.Run("a repository in between without the commit", func(t *testing.T) {
		w, commit := seed(t)
		empty, _ := basetest.World(t)
		if err := os.Rename(empty.Root+"/.git", w.Root+"/specs/.git"); err != nil {
			t.Fatal(err)
		}
		partDocWrite(t, w.Root+"/specs/prd.md", now)
		root, err := partDocPhysicalDir(w, w.Root)
		if err != nil {
			t.Fatal(err)
		}
		m := PartSubjectMapped{Base: commit, Root: root, bytes: map[string][]byte{"prd": []byte(now)}, bases: map[string]partDocBase{}, spots: map[string]partDocSpot{}}
		if _, bad := partSubjFile(w, m, record.PartSubjectFile{Stem: "prd", Path: "specs/prd.md"}); bad == nil || !strings.Contains(bad.Error(), "does not name a commit") {
			t.Errorf("a repository without the base answers %v", bad)
		}
	})
}

// A split takes what the map read of the base for that file and that commit, and asks for anything else.
func TestPartSplitTakesTheMapsBase(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.WorldToChange(t, basetest.OnlyThisTest)
	partDocWrite(t, w.Root+"/prd.md", "# P\n\n## One\n\nold\n\n## Two\n\nold\n")
	commit := partDocCommit(t, w)
	partDocWrite(t, w.Root+"/prd.md", "# P\n\n## One\n\nold\n\n## Two\n\nnew\n")
	at, _, bad := partDocLoad(w, w.Root+"/prd.md")
	if bad != nil {
		t.Fatal(bad)
	}
	old, bad := partDocBaseOf(w, w.Root+"/prd.md", at, commit, nil, nil)
	if bad != nil || !old.held {
		t.Fatalf("%+v %v", old, bad)
	}
	other, name := old, old
	other.at, name.commit = at+"x", commit[:12]
	partDocWrite(t, w.Root+"/new.md", "# N\n\n## One\n\nx\n\n## Two\n\ny\n\n## Three\n\nz\n\n## Four\n\nz\n") // the base does not hold it
	newAt, _, bad := partDocLoad(w, w.Root+"/new.md")
	if bad != nil {
		t.Fatal(bad)
	}
	none, bad := partDocBaseOf(w, w.Root+"/new.md", newAt, commit, nil, nil)
	if bad != nil || none.held {
		t.Fatalf("%+v %v", none, bad)
	}
	var cuts []string
	for i, read := range []*partDocBase{nil, &none} {
		dir := w.Root + "/new" + strings.Repeat("x", i)
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		s, err := partDocSplitFrom(w, w.Root+"/new.md", dir, "", commit, read)
		if err != nil {
			t.Fatal(err)
		}
		if len(s.Manifest.Parts()) < 2 {
			t.Fatalf("a file that is new since the base has no parts: %+v", s)
		}
		cuts = append(cuts, strings.ReplaceAll(fmt.Sprintf("%+v", s), dir+"/", "DIR/"))
	}
	if cuts[0] != cuts[1] {
		t.Errorf("a file that is new since the base:\n%s\nwant\n%s", cuts[1], cuts[0])
	}
	run, asked := w.Run, 0
	w.Run = func(c base.Cmd) base.Out {
		if strings.Contains(strings.Join(c.Argv, " "), "cat-file blob ") {
			asked++
		}
		return run(c)
	}
	want := ""
	for i, c := range []struct {
		name  string
		read  *partDocBase
		asked int
	}{{"nothing read", nil, 1}, {"the same file", &old, 0}, {"another file", &other, 1}, {"a short name", &name, 1}} {
		asked = 0
		dir := w.Root + "/out" + strings.Repeat("x", i)
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		s, err := partDocSplitFrom(w, w.Root+"/prd.md", dir, "", commit, c.read)
		if err != nil || asked != c.asked {
			t.Errorf("%s: %v, %d reads, want %d", c.name, err, asked, c.asked)
			continue
		}
		got := strings.ReplaceAll(fmt.Sprintf("%+v", s), dir, "DIR")
		if want == "" {
			want = got
		}
		if got != want {
			t.Errorf("%s: another split:\n%s\nwant\n%s", c.name, got, want)
		}
	}
}

// The command that splits a subject reads each file of the base once, for its map and for its cuts.
func TestPartSubjectSplitReadsTheBaseOnce(t *testing.T) {
	basetest.Beside(t)
	w, _ := partSubjWorld(t, "two")
	run, read := w.Run, map[string]int{}
	w.Run = func(c base.Cmd) base.Out {
		if _, file, ok := strings.Cut(strings.Join(c.Argv, " "), "cat-file blob "); ok {
			read[filepath.Base(file)]++
		}
		return run(c)
	}
	done, err := PartSubjectSplit(w, "3", "out", "", "")
	if err != nil || len(read) == 0 || len(done.Sectioned) == 0 { // with nothing cut, the map alone has read
		t.Fatalf("%+v %v, read %v", done, err, read)
	}
	for file, n := range read {
		if n != 1 {
			t.Errorf("%s was read %d times", file, n)
		}
	}
}

// Each part of the comparison refuses on its own.
func TestPartDocKnownIs(t *testing.T) {
	t.Parallel()
	k := &partDocKnown{root: "/a/b", path: "specs/prd.md", commit: "C", git: "G"}
	at := "/a/b/specs/prd.md"
	for _, c := range []struct {
		name             string
		k                *partDocKnown
		at, commit, file string
		spot             partDocSpot
		want             bool
	}{
		{"the root is the top", k, at, "C", "prd.md", partDocSpot{"/a/b", "specs/", "G"}, true},
		{"the top is above", k, at, "C", "prd.md", partDocSpot{"/a", "b/specs/", "G"}, true},
		{"the top is the disk's", k, at, "C", "prd.md", partDocSpot{"/", "a/b/specs/", "G"}, true},
		{"nothing known", nil, at, "C", "prd.md", partDocSpot{"/a/b", "specs/", "G"}, false},
		{"another commit", k, at, "D", "prd.md", partDocSpot{"/a/b", "specs/", "G"}, false},
		{"another place on disk", k, "/a/b/moved/prd.md", "C", "prd.md", partDocSpot{"/a/b", "moved/", "G"}, false},
		{"another spelling", k, "/a/b/Specs/prd.md", "C", "prd.md", partDocSpot{"/a/b", "Specs/", "G"}, false},
		{"git spells it otherwise", k, at, "C", "prd.md", partDocSpot{"/a/b", "Specs/", "G"}, false},
		{"another repository at the same paths", k, at, "C", "prd.md", partDocSpot{"/a/b", "specs/", "H"}, false},
		{"a repository not known", &partDocKnown{root: "/a/b", path: "specs/prd.md", commit: "C"}, at, "C", "prd.md", partDocSpot{"/a/b", "specs/", ""}, false},
		{"a repository in between", k, at, "C", "prd.md", partDocSpot{"/a/b/specs", "", "G"}, false},
		{"a top whose name goes on", &partDocKnown{root: "/a/bc", path: "prd.md", commit: "C", git: "G"}, "/a/bc/prd.md", "C", "prd.md", partDocSpot{"/a/b", "c/", "G"}, false},
	} {
		if got := c.k.is(c.at, c.commit, c.file, c.spot); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}
