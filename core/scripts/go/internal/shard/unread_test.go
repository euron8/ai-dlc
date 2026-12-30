package shard

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// A look, a read, a listing or a git call that failed is an error, exit 2, or the answer that makes the most
// work: FULL, or gate 1 again. It is never "not there", "new", "absent at the base", "moved" or "unchanged".

func uExit(err error) string {
	var r *PartDocRefusal
	switch {
	case err == nil:
		return "exit 0"
	case errors.As(err, &r):
		return fmt.Sprintf("exit %d", r.Exit)
	}
	return "error"
}

var uDocMade = prepare(func(s *seeder) {
	s.put("sub/doc.md", partDocThree)
	s.commit()
	s.git("tag", "was")
	s.put("sub/new.md", partDocThree)
	s.put("taken/sections/a", "a")
	s.put("notes/cited.txt", "see `sub/gone.md:1`\n")
})

// uDoc is a copy of it, and uDocRead the one that nothing writes.
func uDoc(t *testing.T) base.World     { w, _, _ := uDocMade.Copy(t); return w }
func uDocRead(t *testing.T) base.World { w, _, _ := uDocMade.ReadOnly(t); return w }

func TestUnreadIsAnError(t *testing.T) {
	ends := func(op, tail string) func(string) bool {
		return func(q string) bool { return strings.HasPrefix(q, op+" ") && strings.HasSuffix(q, tail) }
	}
	git := func(words ...string) func(string) bool {
		return func(q string) bool {
			for _, word := range words {
				if strings.HasPrefix(q, "run git") && strings.Contains(q, " "+word+" ") {
					return true
				}
			}
			return false
		}
	}
	verb := func(name string, args ...string) func(w base.World) string {
		return func(w base.World) string {
			r, _, _ := partDocVerb(w, name, args...)
			return fmt.Sprintf("exit %d", r.Exit)
		}
	}
	subject := func(name string) func(t *testing.T) base.World {
		return func(t *testing.T) base.World { w, _ := partSubjWorld(t, name); return w }
	}
	pass := func(t *testing.T) base.World {
		w, plan, prd := partDirWorld(t)
		if r, _, errb := partDocVerb(w, PartDirVerb, prd, "1", "--sprint", "3"); r.Exit != 0 {
			t.Fatal(errb)
		}
		partDocWrite(t, plan+"/s3/prd-repair-p1.md", "x")
		return w
	}
	const plan = record.OutputName + "/planning-artifacts"
	sections := func(doc string) func(w base.World) string {
		return func(w base.World) string { _, err := PartSections(w, doc, "was"); return uExit(err) }
	}
	split := func(w base.World) string { _, err := PartSubjectSplit(w, "3", "out", "", ""); return uExit(err) }
	// Rows that only read share one repository.
	story, _, places := partRoState.ReadOnly(t)
	story = partRoStand(story, places["records"])
	story.Root = story.Cwd
	seeded := func(*testing.T) base.World { return story }
	ro := func(q func(w base.World) PartRo) func(w base.World) string {
		return func(w base.World) string {
			if a := q(w); a.Answer == PartRoUnevaluable {
				return "exit 2"
			}
			return "answered"
		}
	}
	repo := partDiffReadOnly(t)
	refs := repo.refs
	diffs := func(*testing.T) base.World { return repo.w }
	for _, c := range []struct {
		name  string
		set   func(t *testing.T) base.World
		ask   func(w base.World) string
		fails func(string) bool
		clean string // the answer with nothing failing; rows whose ask writes start it with "wrote "
	}{
		{"scope of a document the commit holds, git", uDocRead, sections("sub/doc.md"), git("cat-file", "ls-tree"), "exit 0"},
		{"scope of a document the commit does not hold, git", uDocRead, sections("sub/new.md"), git("cat-file", "ls-tree"), "exit 0"},
		{"scope of a document the commit holds, git on the object alone", uDocRead, sections("sub/doc.md"), git("cat-file -e"), "exit 0"},
		{"digests, the second read", uDocRead, func(w base.World) string { _, err := PartDigests(w, "sub/doc.md", ""); return uExit(err) }, ends("read", "/sub/doc.md"), "exit 0"},
		{"split, the reads of the document", uDoc, verb(PartSplitVerb, "sub/doc.md", "x"), ends("read", "/sub/doc.md"), "wrote exit 0"},
		{"subject map, git on a file at the base", subject("two"), verb(PartSubjectMapVerb, "3"), git("cat-file", "ls-tree"), "wrote exit 0"},
		{"split, where it goes", uDoc, verb(PartSplitVerb, "sub/doc.md", "taken"), ends("stat", "/taken"), "wrote exit 1"},
		{"subject map, git on the object of one file alone", subject("two"), verb(PartSubjectMapVerb, "3"), func(q string) bool {
			return strings.Contains(q, " cat-file -e ") && strings.HasSuffix(q, "/SPEC.md")
		}, "wrote exit 0"},
		{"subject map, the listing of the specs", subject("two"), verb(PartSubjectMapVerb, "3"), ends("list", "/specs/s3"), "wrote exit 0"},
		{"subject map, a spec", subject("two"), verb(PartSubjectMapVerb, "3"), ends("stat", "/SPEC.md"), "wrote exit 0"},
		{"subject map, whether the manifest is there", subject("four"), verb(PartSubjectMapVerb, "3"), ends("stat", "/s3/"+partSubjManifestName), "wrote exit 0"},
		{"subject split, the reads of a file", subject("two"), split, ends("read", "/prd.md"), "wrote exit 0"},
		{"subject split, whether one is there", subject("two"), split, ends("stat", "/out/.subject"), "wrote exit 0"},
		{"pass, the record of an earlier use", pass, verb(PartDirVerb, plan+"/prd.md", "3", "--sprint", "3"), ends("stat", "/s3/prd-adversarial-p3.md"), "wrote exit 0"},
		{"pass, the repository's directory", pass, verb(PartDirVerb, plan+"/prd.md", "3", "--sprint", "3"), ends("lstat", "/.git"), "wrote exit 0"},

		{"pass, whether it was used", pass, verb(PartDirVerb, plan+"/prd.md", "1", "--sprint", "3"), ends("stat", "/s3/shards/prd-p1"), "wrote exit 0"},
		{"pass that was used, whether it was", func(t *testing.T) base.World {
			w := pass(t)
			partDocWrite(t, w.Root+"/"+plan+"/s3/shards/prd-p1/1.md", "x")
			return w
		}, verb(PartDirVerb, plan+"/prd.md", "1", "--sprint", "3"), ends("stat", "/s3/shards/prd-p1"), "wrote exit 1"},
		{"pass, the repair of the one before", func(t *testing.T) base.World {
			w := pass(t)
			partDocWrite(t, w.Root+"/"+plan+"/s3/prd-adversarial-p1.md", "x")
			partDocWrite(t, w.Root+"/"+plan+"/s3/prd-repair-p1.md", "x")
			return w
		}, verb(PartDirVerb, plan+"/prd.md", "2", "--sprint", "3"), ends("stat", "/prd-repair-p1.md"), "wrote exit 1"},
		{"pass that was used, the look for the next free one", func(t *testing.T) base.World {
			w := pass(t)
			partDocWrite(t, w.Root+"/"+plan+"/s3/shards/prd-p1/1.md", "x")
			return w
		}, verb(PartDirVerb, plan+"/prd.md", "1", "--sprint", "3"), ends("stat", "/s3/shards/prd-p2"), "wrote exit 1"},
		{"pass, the listing of a used one", pass, verb(PartDirVerb, plan+"/prd.md", "1", "--sprint", "3"), ends("list", "/s3/shards/prd-p1"), "wrote exit 0"},
		{"pass, the repair before it", pass, verb(PartDirVerb, plan+"/prd.md", "2", "--sprint", "3"), ends("stat", "/s3/prd-repair-p1.md"), "wrote exit 1"},
		{"pass, whether it opens a cycle", pass, verb(PartDirVerb, plan+"/prd.md", "3", "--sprint", "3"), ends("stat", "/s3/prd-adversarial-p1.md"), "wrote exit 0"},
		{"pass, the write ledger", pass, verb(PartDirVerb, plan+"/prd.md", "3", "--sprint", "3"), ends("read", "/.artifact-writes.jsonl"), "wrote exit 0"},
		{"pass that exists, its directory", pass, verb(PartDirVerb, plan+"/prd.md", "1", "--sprint", "3", "--existing"), ends("stat", "/s3/shards/prd-p1"), "exit 0"},
		{"story at the base, git", seeded, ro(func(w base.World) PartRo { return PartStoryBase(w, ".", partRoStoryPath, "ready", "") }), git("cat-file", "ls-tree"), "answered"},
		{"story at the base, git show", seeded, ro(func(w base.World) PartRo { return PartStoryBase(w, ".", partRoStoryPath, "ready", "") }), git("show"), "answered"},
		{"story new since the base, git", seeded, ro(func(w base.World) PartRo { return PartStoryBase(w, ".", partRoStoryPath, "empty", "") }), git("cat-file", "ls-tree"), "answered"},
		{"story held at the base, git on its kind alone", seeded, ro(func(w base.World) PartRo { return PartStoryBase(w, ".", partRoStoryPath, "ready", "") }), git("cat-file -t"), "answered"},
		{"waiver, git on the story", seeded, ro(func(w base.World) PartRo { return PartWaiver(w, ".", partRoStoryPath, "ready", "none, AC-1 waives it") }), git("cat-file", "ls-tree"), "answered"},
		{"gate 1, git on a changed file", diffs, func(w base.World) string {
			return string(PartGate1Rerun(w, w.Root, refs["big"], refs["comments"], "").Word)
		}, git("show"), "GATE1-SKIP"},
		{"route, git on the story", diffs, func(w base.World) string {
			return string(PartRouteG3(w, w.Root, refs["big"], refs["big"], refs["record"], "plan/story.md", "").Word)
		}, git("show"), "ROUTE"},
		{"cites resolved, a path that is not tracked", uDocRead, verb(CiteResolveVerb, "notes/cited.txt"), ends("stat", "/sub/gone.md"), "exit 0"},
		{"cites shown, the look at a file", uDocRead, func(w base.World) string {
			r, err := CiteShow(w, CiteShowInput{Cites: []string{"sub/doc.md:1-1"}})
			if err != nil || strings.Contains(fmt.Sprintf("%+v", r), "cannot tell") {
				return "exit 2"
			}
			return "shown"
		}, ends("stat", "/sub/doc.md"), "shown"},
	} {
		t.Run(c.name, func(t *testing.T) {
			clean, writes := strings.CutPrefix(c.clean, "wrote ")
			w := c.set(t)
			asked, seen := failAt(w, func(string) bool { return false }, 1, false)
			got := c.ask(asked)
			if got != clean {
				t.Errorf("with every answer given: %q, want %q", got, clean)
			}
			n := 0
			for _, q := range seen.order {
				if c.fails(q) {
					n++
				}
			}
			if n == 0 {
				t.Fatal("the question is never asked, so nothing here fails")
			}
			for k := 1; k <= n; k++ { // from the first asking on, from the second, and so on
				if writes {
					w = c.set(t)
				}
				w, _ := failAt(w, c.fails, k, false)
				switch got := c.ask(w); got {
				case "exit 2", string(PartRouteRerun), string(PartRouteFull), string(PartRouteRefused):
				default:
					t.Errorf("failing from asking %d of %d on: %q", k, n, got)
				}
			}
		})
	}
}

// The story file is not at one of the two commits, and git fails on it at the other alone: two empty texts are not
// a story that did not change.
func TestRouteStoryUnreadOnce(t *testing.T) {
	repo := partDiffSeedToChange(t, basetest.OnlyThisTest)
	repo.refs["restored"] = repo.git("", "-c", "user.name=seed", "-c", "user.email=seed@invalid", "commit-tree", "-m", "restored", "-p", repo.refs["nostory"], repo.refs["big"]+"^{tree}")
	for name, c := range map[string]struct{ passed, to, unread string }{
		"deleted, unread where QA passed": {"big", "nostory", "big"},
		"added, unread where frozen":      {"nostory", "restored", "restored"},
	} {
		passed, to, at := repo.refs[c.passed], repo.refs[c.to], repo.refs[c.unread]
		if a := PartRouteG3(repo.w, repo.w.Root, passed, passed, to, "plan/story.md", ""); a.Word != PartRouteFull || !strings.Contains(a.Line, "Dev Agent Record") {
			t.Errorf("%s, every answer given: %+v", name, a)
		}
		w, seen := failAt(repo.w, func(q string) bool { return strings.Contains(q, at) && strings.Contains(q, "plan/story.md") }, 1, false)
		if a := PartRouteG3(w, repo.w.Root, passed, passed, to, "plan/story.md", ""); a.Word != PartRouteFull || seen.asked == 0 || !strings.Contains(a.Line, "git cannot read") {
			t.Errorf("%s, %d asked: %+v", name, seen.asked, a)
		}
	}
}

// The first look at a pass's artifact decides whether it is the lead checkout's copy. The later ones are for the
// record of what was read, which holds an artifact that cannot be read as unreadable.
func TestPassArtifactUnread(t *testing.T) {
	w, _, prd := partDirWorld(t)
	f, seen := failAt(w, func(q string) bool { return strings.HasPrefix(q, "stat ") && strings.HasSuffix(q, "/prd.md") }, 1, false)
	if r, _, errb := partDocVerb(f, PartDirVerb, prd, "1", "--sprint", "3"); r.Exit != 2 || seen.asked != 1 {
		t.Errorf("exit %d after %d look(s): %s", r.Exit, seen.asked, errb)
	}
}

// The lead checkout's copy of an artifact in a linked worktree cannot be read: that is not "differs".
func TestPassTwinUnread(t *testing.T) {
	w, _, places := partDirLinkedMade.Copy(t)
	there := w
	there.Cwd = places["linked"]
	for _, k := range []int{1, 9} { // 9: never
		f, seen := failAt(there, func(q string) bool { return q == "read "+w.Root+"/notes/design.md" }, k, false)
		r, _, errb := partDocVerb(f, PartDirVerb, "notes/design.md", "1", "--sprint", "3")
		if want := map[int]int{1: 2, 9: 0}[k]; r.Exit != want || seen.asked == 0 {
			t.Errorf("failing from asking %d on, %d asked: exit %d: %s", k, seen.asked, r.Exit, errb)
		}
	}
}

// A path that a commit does not hold is told from a git that failed, for a path of any name, from any directory,
// and in a repository that has lost an object.
func TestHeldAtACommit(t *testing.T) {
	w, _ := basetest.WorldToChange(t, basetest.OnlyThisTest)
	names := []string{"plain.md", ":colon.md", ":(top)x.md", "a*.md", "-dash.md", "a b\u00e9.md"}
	for _, n := range names {
		partDocWrite(t, w.Root+"/sub/"+n, partDocThree)
	}
	partDocWrite(t, w.Root+"/top.md", partDocThree)
	c := partDocCommit(t, w)
	for _, n := range names {
		if held, ok := partDocHeld(w, w.Root+"/sub", c, n); !held || !ok {
			t.Errorf("%q: held %v, answered %v", n, held, ok)
		}
		if kind, ok := partRoKind(w, w.Root+"/sub", c, "sub/"+n); kind != "blob" || !ok {
			t.Errorf("%q, from the top: %q, answered %v", n, kind, ok)
		}
	}
	for _, n := range []string{"gone.md", ":gone.md", "a?.md", "top.md", "plain.md/x"} {
		if held, ok := partDocHeld(w, w.Root+"/sub", c, n); held || !ok {
			t.Errorf("%q, not held: held %v, answered %v", n, held, ok)
		}
		if kind, ok := partRoKind(w, w.Root+"/sub", c, "sub/"+n); kind != "" || !ok {
			t.Errorf("%q, not held, from the top: %q, answered %v", n, kind, ok)
		}
		if _, there, ok := partRouteBlob(w, w.Root+"/sub", c, "sub/"+n); there || !ok {
			t.Errorf("%q, not held, a blob: there %v, answered %v", n, there, ok)
		}
	}
	lost := partDocRepo(t, w, "rev-parse", c+":sub")
	if err := os.Remove(w.Root + "/.git/objects/" + lost[:2] + "/" + lost[2:]); err != nil {
		t.Fatal(err)
	}
	if held, ok := partDocHeld(w, w.Root+"/sub", c, "gone.md"); ok {
		t.Errorf("with the directory's object lost: held %v, answered", held)
	}
	if kind, ok := partRoKind(w, w.Root, c, "sub/gone.md"); ok {
		t.Errorf("with the directory's object lost, from the top: %q, answered", kind)
	}
	if held, ok := partDocHeld(w, w.Root, c, "top.md"); !held || !ok {
		t.Errorf("beside it: held %v, answered %v", held, ok)
	}
}

// A copy that cannot be looked at stops the assembly: nothing is written, and nothing is dropped unseen.
func TestAssembleUnreadCopy(t *testing.T) {
	for _, op := range []string{"stat", "read"} {
		w, doc, dir := partDocSplitOut(t)
		asked := 0
		names, err := w.FS.ReadDir(dir + "/sections")
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range names {
			at := dir + "/sections/" + n
			for k := 1; k <= 2; k++ { // a copy is looked at twice: when the directory is listed and when it is read
				f, seen := failAt(w, func(q string) bool { return q == op+" "+at }, k, false)
				if _, err := PartAssemble(f, dir, true); uExit(err) != "exit 2" && (err != nil || seen.asked >= k) {
					t.Errorf("%s of %s, from asking %d: %v", op, n, k, err)
				}
				asked += seen.asked
				if got := partDocText(t, doc); got != partDocThree {
					t.Fatalf("%s of %s: the document is %q", op, n, got)
				}
			}
		}
		if asked == 0 {
			t.Errorf("no %s of a copy is asked, so nothing here fails", op)
		}
	}
}

// A file among the copies that is no section stops the assembly, and so does one that cannot be looked at.
func TestAssembleForeignUnread(t *testing.T) {
	w, doc, dir := partDocSplitOut(t)
	partDocWrite(t, dir+"/sections/note.md", "x")
	if _, err := PartAssemble(w, dir, true); uExit(err) != "exit 1" || !strings.Contains(err.Error(), "note.md is not a section") {
		t.Errorf("a file that is no section: %v", err)
	}
	f, _ := failAt(w, func(q string) bool { return q == "stat "+dir+"/sections/note.md" }, 1, false)
	if _, err := PartAssemble(f, dir, true); uExit(err) != "exit 2" {
		t.Errorf("the same file, no look at it: %v", err)
	}
	if got := partDocText(t, doc); got != partDocThree {
		t.Errorf("the document is %q", got)
	}
}

// A directory above a new one that cannot be looked at is not passed over for the one above it, and a name that
// cannot be looked at is not taken as free.
func TestNewNamesUnread(t *testing.T) {
	w, _ := basetest.World(t)
	deep := w.Root + "/up/deep"
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	fails := func(op, at string) base.World {
		f, _ := failAt(w, func(q string) bool { return strings.HasPrefix(q, op+" "+at) }, 1, false)
		return f
	}
	if !partDirResolves(w, deep+"/new") || partDirResolves(fails("stat", deep), deep+"/new") {
		t.Error("a directory below one that cannot be looked at: resolves, or never does")
	}
	if p, err := partDocTempName(w, deep, "at", nil); err != nil || p == "" {
		t.Errorf("a free name: %q %v", p, err)
	}
	if p, err := partDocTempName(fails("lstat", deep+"/partition-"), deep, "at", nil); err == nil {
		t.Errorf("a name that cannot be looked at was taken: %q", p)
	}
}

// The root of a subject is looked for from its manifest up. A directory that cannot be asked for the first file may
// be the root, so none above it is taken: not when it is the root, nor when it is below it.
func TestSubjectRootUnread(t *testing.T) {
	w, commit := partSubjWorld(t, "two")
	if r, _, errb := partDocVerb(w, PartSubjectMapVerb, "3", "--base", commit); r.Exit != 0 {
		t.Fatalf("subject map: %d %s", r.Exit, errb)
	}
	out := w.Root + "/" + record.OutputName
	manifest := out + "/planning-artifacts/s3/" + partSubjManifestName
	const first = record.OutputName + "/specs/s3/kernel/SPEC.md"
	for name, c := range map[string]struct {
		at   string
		exit int
	}{
		"every look answered":   {"none", 0},
		"at the root":           {w.Root + "/" + first, 2},
		"at one below the root": {out + "/planning-artifacts/" + record.OutputName, 2},
	} {
		f, seen := failAt(w, func(q string) bool { _, p, _ := strings.Cut(q, " "); return p == c.at }, 1, false)
		r, _, errb := partDocVerb(f, PartSubjectMapVerb, "3", "--manifest", manifest)
		if r.Exit != c.exit || c.exit == 2 && (seen.asked == 0 || !strings.Contains(errb, "cannot tell whether")) {
			t.Errorf("%s: exit %d after %d question(s): %s", name, r.Exit, seen.asked, errb)
		}
	}
}

// A directory of the specs whose name starts with a dot holds no spec of the subject, as for the shell's "*".
func TestSubjectHiddenSpec(t *testing.T) {
	w, _ := partSubjWorld(t, "two")
	specs := w.Root + "/" + record.OutputName + "/specs/s3"
	partDocWrite(t, specs+"/.x/SPEC.md", "# Hidden\n")
	if r, _, errb := partDocVerb(w, PartSubjectMapVerb, "3"); r.Exit != 0 {
		t.Errorf("a hidden one beside the spec: exit %d: %s", r.Exit, errb)
	}
	w, _ = partSubjWorld(t, "two")
	specs = w.Root + "/" + record.OutputName + "/specs/s3"
	if err := os.Rename(specs+"/kernel", specs+"/.x"); err != nil {
		t.Fatal(err)
	}
	if r, _, errb := partDocVerb(w, PartSubjectMapVerb, "3"); r.Exit != 1 || !strings.Contains(errb, "matches 0 file(s)") {
		t.Errorf("a hidden one alone: exit %d: %s", r.Exit, errb)
	}
}

// A review file of the pass before that lies in no repository narrows nothing.
func TestNarrowFromOutsideGit(t *testing.T) {
	r := partDiffReadOnly(t)
	partDiffStub(t)
	away, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string]int{r.w.Root + "/run/code.md": 0, away + "/code.md": 1} {
		if want == 1 {
			partDocWrite(t, file, partDocText(t, r.w.Root+"/run/code.md"))
		}
		got := base.Call(r.w, PartDiffMapVerb, r.w.Root, r.refs["big"], r.refs["rework"], "--min-files", "1", "--narrow-from", file)
		if got.Exit != want || want == 1 && !strings.Contains(string(got.PrintedErr), "is not inside a git work tree") {
			t.Errorf("%s: exit %d: %s", file, got.Exit, got.PrintedErr)
		}
	}
}

// changing answers other bytes for a file from the k-th read on, as a file that is being written does.
type changing struct {
	base.FS
	file string
	k, n int
}

func (c *changing) ReadFile(p string) ([]byte, error) {
	data, err := c.FS.ReadFile(p)
	if strings.HasSuffix(p, c.file) {
		if c.n++; c.n >= c.k {
			data = append(data, "more\n"...)
		}
	}
	return data, err
}

// A split of a subject never writes over sections that are there, when no split record says so either.
func TestSubjectSplitTaken(t *testing.T) {
	w, _ := partSubjWorld(t, "two")
	partDocWrite(t, w.Root+"/out/prd/sections/1.md", "kept\n")
	if _, err := PartSubjectSplit(w, "3", "out", "", ""); uExit(err) != "exit 1" || !strings.Contains(err.Error(), "never overwrites") {
		t.Errorf("sections that are there: %v", err)
	}
	if got := partDocText(t, w.Root+"/out/prd/sections/1.md"); got != "kept\n" {
		t.Errorf("sections that are there: %q", got)
	}
}

// A file that moved between two reads is refused as moved, exit 1; one that cannot be read again is an error.
func TestMovedBetweenTwoReads(t *testing.T) {
	doc := uDocRead(t)
	subject, _ := partSubjWorld(t, "two")
	out, _, dir := partDocSplitOut(t)
	for name, c := range map[string]struct {
		w    base.World
		file string
		n    int // the reads of it with nothing moving
		ask  func(w base.World) error
	}{
		"digests":       {doc, "/sub/doc.md", 2, func(w base.World) error { _, err := PartDigests(w, "sub/doc.md", ""); return err }},
		"subject split": {subject, "/prd.md", 4, func(w base.World) error { _, err := PartSubjectSplit(w, "3", "out", "", ""); return err }},
		"assembly":      {out, "/doc.txt", 2, func(w base.World) error { _, err := PartAssemble(w, dir, true); return err }},
	} {
		for k := 2; ; k++ { // other bytes from the k-th read on, until there is no k-th read
			first := &changing{FS: c.w.FS, file: c.file, k: k}
			w := c.w
			w.FS = first
			err := c.ask(w)
			if first.n < k {
				if err != nil || first.n != c.n { // a read less is a look that nothing takes any more
					t.Errorf("%s reads %s %d time(s), want %d: %v", name, c.file, first.n, c.n, err)
				}
				break
			}
			if uExit(err) != "exit 1" || !strings.Contains(err.Error(), "moved") {
				t.Errorf("%s, other bytes from read %d on: %v", name, k, err)
			}
			f, _ := failAt(c.w, func(q string) bool { return strings.HasPrefix(q, "read ") && strings.HasSuffix(q, c.file) }, k, false)
			if err := c.ask(f); uExit(err) != "exit 2" {
				t.Errorf("%s, no answer from read %d on: %v", name, k, err)
			}
		}
	}
}
