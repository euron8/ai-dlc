package shard

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const partDocThree = "## A\naaaa\n## B\nbbbb\n## C\ncccc\n"

// partDocMovingFS changes something on disk just before the at-th read of one path.
type partDocMovingFS struct {
	base.FS
	path string
	at   int
	move func()
	seen *int
}

func (f partDocMovingFS) ReadFile(p string) ([]byte, error) {
	if p == f.path {
		if *f.seen++; *f.seen == f.at {
			f.move()
		}
	}
	return f.FS.ReadFile(p)
}

func partDocMoving(w base.World, path string, at int, move func()) base.World {
	w.FS = partDocMovingFS{w.FS, path, at, move, new(int)}
	return w
}

// partDocFailFS refuses to write one path.
type partDocFailFS struct {
	base.FS
	path string
}

func (f partDocFailFS) WriteFile(p string, data []byte, mode uint32) error {
	if p == f.path {
		return errors.New("no")
	}
	return f.FS.WriteFile(p, data, mode)
}

func partDocUnreadable(t *testing.T, path string) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root reads every file")
	}
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(path, 0o755) })
}

// The hunk lines of the diff against a commit's bytes are those of a diff of two files, and the file those
// bytes went through is gone.
func TestPartDocDiffTwoFiles(t *testing.T) {
	w, c := basetest.World(t)
	tmp := t.TempDir()
	c.SetEnv("TMPDIR", tmp)
	old := partDocText(t, "testdata/part_doc/sc-deleted.base.txt")
	for _, name := range []string{"sc-deleted", "sc-changed", "sc-nothing", "sc-bridge", "nonl", "serial-empty", "crlf"} {
		partDocWrite(t, w.Root+"/old.txt", old)
		partDocWrite(t, w.Root+"/doc.txt", partDocText(t, "testdata/part_doc/"+name+".doc.txt"))
		hunks := func(out base.Out) (s string) {
			if out.Err != nil || out.Exit > 1 {
				t.Fatalf("%s: %v %d %s", name, out.Err, out.Exit, out.Stderr)
			}
			for _, l := range strings.Split(string(out.Stdout), "\n") {
				if strings.HasPrefix(l, "@@ ") {
					s += l + "\n"
				}
			}
			return s
		}
		two := hunks(base.Git(w, "", "--no-pager", "diff", "--no-index", "--no-color", "--no-ext-diff", "--no-renames",
			"--diff-algorithm=myers", "-U0", "--", "old.txt", "doc.txt"))
		out, err := partDocDiff(w, "doc.txt", w.Root+"/doc.txt", []byte(old))
		if err != nil {
			t.Fatal(err)
		}
		if one := hunks(out); one != two || (two == "") != (name == "sc-nothing") {
			t.Errorf("%s:\n%s\nfrom two files:\n%s", name, one, two)
		}
		if names, _ := w.FS.ReadDir(tmp); len(names) != 0 {
			t.Errorf("%s: left %v", name, names)
		}
	}
}

func TestPartDocMapVerb(t *testing.T) {
	w := uDoc(t)
	doc := w.Root + "/doc.txt"
	for _, c := range []struct {
		args []string
		says string
	}{
		{[]string{"doc.txt"}, "no document at doc.txt"},
		{[]string{"core"}, "no document at core"},
		{nil, "usage: "}, {[]string{""}, "usage: "}, {[]string{"a", "b"}, "unexpected argument b"},
		{[]string{"a", "--what"}, "unknown flag --what"}, {[]string{"a", "--scope-ref"}, "--scope-ref needs a value"},
		{[]string{"a", "--scope-ref", ""}, "--scope-ref needs a value"},
	} {
		if r, out, errb := partDocVerb(w, PartMapVerb, c.args...); r.Exit != 2 || out != "" || !strings.HasPrefix(errb, "partition-document: REFUSED — ") || !strings.Contains(errb, c.says) {
			t.Errorf("%q: %d %s%s", c.args, r.Exit, out, errb)
		}
	}
	partDocWrite(t, doc, partDocThree)
	if r, out, _ := partDocVerb(w, PartMapVerb, "doc.txt"); r.Exit != 0 || out != "1\t1\t2\t## A\n2\t3\t4\t## B\n3\t5\t6\t## C\n" {
		t.Errorf("%d %q", r.Exit, out)
	}
	// A ref that names nothing is never "the file is not there" (must-not 4).
	if r, _, errb := partDocVerb(w, PartMapVerb, "doc.txt", "--scope-ref", "nosuch"); r.Exit != 2 || !strings.Contains(errb, "nosuch does not name a commit in "+w.Root) {
		t.Errorf("%d %s", r.Exit, errb)
	}
	partDocWrite(t, w.Root+"/new.txt", partDocThree)
	if r, out, _ := partDocVerb(w, PartMapVerb, "new.txt", "--scope-ref", "HEAD"); r.Exit != 0 || partDocNewlines(out) != 3 {
		t.Errorf("a file the commit does not have: %d %q", r.Exit, out)
	}
	if r, out, errb := partDocVerb(w, PartMapVerb, "sub/doc.md", "--scope-ref", "HEAD"); r.Exit != 0 || out+errb != "" || r.Values["serial"] != "" {
		t.Errorf("nothing in scope: %d %q %q", r.Exit, out, errb)
	}
	partDocUnreadable(t, doc)
	if r, _, errb := partDocVerb(w, PartMapVerb, "doc.txt"); r.Exit != 2 || !strings.Contains(errb, "cannot read doc.txt") {
		t.Errorf("%d %s", r.Exit, errb)
	}
}

// No repository above the document, and a repository a hook named that is not the document's: a scoped map refuses, and
// the pass directory and the subject's map, whose scripts drop the variable, answer.
func TestPartDocWhichRepository(t *testing.T) {
	w := uDoc(t)
	outside, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	partDocWrite(t, outside+"/doc.txt", partDocThree)
	if r, _, errb := partDocVerb(w, PartMapVerb, outside+"/doc.txt", "--scope-ref", "HEAD"); r.Exit != 2 || !strings.Contains(errb, "git finds no repository at "+outside) {
		t.Errorf("%d %s", r.Exit, errb)
	}
	partDocWrite(t, w.Root+"/sub/doc.md", strings.Replace(partDocThree, "bbbb", "BBBB", 1))
	other, _ := basetest.World(t)
	hooked := w
	for name, value := range map[string]string{"GIT_DIR": "/.git", "GIT_WORK_TREE": "", "GIT_INDEX_FILE": "/.git/index"} {
		hooked = basetest.Inherit(hooked, name, other.Root+value)
	}
	if r, out, errb := partDocVerb(hooked, PartMapVerb, "sub/doc.md", "--scope-ref", "HEAD"); r.Exit != 2 || out != "" || !strings.Contains(errb, "GIT_DIR names "+other.Root) {
		t.Errorf("map: %d %q %s", r.Exit, out, errb)
	}
	prd := record.OutputName + "/planning-artifacts/prd.md"
	partDocWrite(t, w.Root+"/"+prd, partDocThree)
	if r, out, errb := partDocVerb(hooked, PartDirVerb, prd, "1", "--sprint", "3"); !strings.HasPrefix(out, w.Root+"/") {
		t.Errorf("pass directory: %d %q %s", r.Exit, out, errb)
	}
	sw, commit := partSubjWorld(t, "two")
	hooked.Root, hooked.Cwd, hooked.FS = sw.Root, sw.Cwd, sw.FS
	if r, out, errb := partDocVerb(hooked, PartSubjectMapVerb, "3", "--base", commit); r.Exit != 0 || partDocNewlines(out) != 3 {
		t.Errorf("subject: %d %q %s", r.Exit, out, errb)
	}
}

func TestPartDocSplitVerb(t *testing.T) {
	w, _ := basetest.World(t)
	os.MkdirAll(w.Root+"/real", 0o755)
	if err := os.Symlink("real", w.Root+"/link"); err != nil {
		t.Fatal(err)
	}
	partDocWrite(t, w.Root+"/real/doc.txt", partDocThree)
	r, out, errb := partDocVerb(w, PartSplitVerb, "link/doc.txt", "link/out", "--expect-sha", partDocSHA([]byte(partDocThree)))
	if want := fmt.Sprintf("SPLIT: 3 parts of %s/real/doc.txt into %s/real/out/sections\n", w.Root, w.Root); out != want || r.Exit != 0 {
		t.Errorf("%d %q %s", r.Exit, out, errb)
	}
	was := partDocText(t, w.Root+"/real/out/sections/.manifest")
	if !strings.HasPrefix(was, "document\t"+w.Root+"/real/doc.txt\n") {
		t.Errorf("a link in the document's path: %s", was)
	}
	for _, c := range []struct {
		args []string
		exit int
		says string
	}{
		{[]string{"link/doc.txt", "link/out"}, 1, "link/out/sections already exists"},
		{[]string{"link/doc.txt", "x", "--expect-sha", "ab"}, 1, "is not the reviewed bytes"},
		{[]string{"nodoc", "x"}, 2, "no document at nodoc"},
		{[]string{"link/doc.txt"}, 2, "usage: "},
	} {
		if r, out, errb := partDocVerb(w, PartSplitVerb, c.args...); r.Exit != c.exit || out != "" || !strings.Contains(errb, c.says) || partDocExists(w, "x") {
			t.Errorf("%q: %d %s%s", c.args, r.Exit, out, errb)
		}
	}
	if partDocText(t, w.Root+"/real/out/sections/.manifest") != was {
		t.Error("a refused split touched the one that is there")
	}
	// The document moves while it is split, and a file cannot be written: nothing is left (must-not 6).
	abs := w.Root + "/real/doc.txt"
	moved := partDocMoving(w, abs, 2, func() { partDocWrite(t, abs, partDocThree+"more\n") })
	if _, err := PartSplit(moved, abs, w.Root+"/y", "", ""); err == nil || !strings.Contains(err.Error(), "do not concatenate to its bytes") || partDocExists(w, "y/sections") {
		t.Errorf("a document that moved: %v", err)
	}
	for _, name := range []string{".before", "2.md", ".manifest"} {
		failing := w
		failing.FS = partDocFailFS{w.FS, w.Root + "/z/sections/" + name}
		if _, err := PartSplit(failing, abs, w.Root+"/z", "", ""); err == nil || partDocExists(w, "z/sections") {
			t.Errorf("%s not written: %v", name, err)
		}
	}
}

func TestPartDigests(t *testing.T) {
	w, _, _ := partDocBases.Copy(t)
	doc := w.Root + "/doc.txt"
	partDocWrite(t, doc, partDocThree)
	if _, err := PartDigests(w, doc, "ab"); err == nil || err.(*PartDocRefusal).Exit != 1 {
		t.Error(err)
	}
	moved := partDocMoving(w, doc, 2, func() { partDocWrite(t, doc, partDocThree+"x\n") })
	if _, err := PartDigests(moved, doc, ""); err == nil || !strings.Contains(err.Error(), "moved while its parts were hashed") {
		t.Error(err)
	}
	partDocWrite(t, doc, partDocThree)
	rows := []record.PartSubjectRow{{Ordinal: "1", File: "doc.txt", First: 3, Last: 4}, {Ordinal: "2", File: doc, First: 1, Last: 6}}
	d, err := PartDigestRows(w, PartSubjectMapped{Root: w.Root, Rows: rows, Base: ""})
	if want := "1=" + partDocSHA([]byte("## B\nbbbb\n")) + "\n2=" + partDocSHA([]byte(partDocThree)) + "\n"; err != nil || d.Text() != want {
		t.Errorf("%v\n%s", err, d.Text())
	}
	for _, bad := range [][]record.PartSubjectRow{nil, {{Ordinal: "x", File: "doc.txt", First: 1, Last: 1}}, {{Ordinal: "1", File: "nodoc", First: 1, Last: 1}}} {
		if d, err := PartDigestRows(w, PartSubjectMapped{Root: w.Root, Rows: bad, Base: ""}); err == nil {
			t.Errorf("%v: %v", bad, d)
		}
	}
	// The runs of a subject's rows come from the file's scoped map, in the rows' numbers.
	doc = w.Root + "/sc-table.txt"
	partDocWrite(t, doc, partDocText(t, "testdata/part_doc/sc-table.doc.txt"))
	m, err := PartSections(w, doc, "HEAD")
	if err != nil || len(m.Runs) != 1 {
		t.Fatalf("%v %v", err, m.Runs)
	}
	rows = []record.PartSubjectRow{{Ordinal: "1", File: "sc-table.txt", First: 1, Last: 2}}
	for i, r := range m.Rows {
		rows = append(rows, record.PartSubjectRow{Ordinal: fmt.Sprint(i + 2), File: "sc-table.txt", First: r.First, Last: r.Last})
	}
	d, err = PartDigestRows(w, PartSubjectMapped{Root: w.Root, Rows: rows, Base: "HEAD"})
	if err != nil || fmt.Sprint(d.Runs) != "[run:2,3,4,5,6,7,8,9]" || len(d.Parts) != 9 {
		t.Errorf("%v %v", err, d)
	}
}

// partDocSplitOut splits a document of mode 0600 in a fresh World.
func partDocSplitOut(t *testing.T) (w base.World, doc, dir string) {
	t.Helper()
	w, _ = basetest.World(t)
	doc, dir = w.Root+"/doc.txt", w.Root+"/out"
	partDocWrite(t, doc, partDocThree)
	if err := os.Chmod(doc, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := PartSplit(w, doc, dir, "", ""); err != nil {
		t.Fatal(err)
	}
	return w, doc, dir
}

func partDocCopyNames(w base.World, dir string) string {
	names, _ := w.FS.ReadDir(dir + "/sections")
	return strings.Join(names, " ")
}

func TestPartAssemble(t *testing.T) {
	w, doc, dir := partDocSplitOut(t)
	partDocWrite(t, dir+"/sections/2.md", "## B\nB!\n")
	want := strings.Replace(partDocThree, "bbbb", "B!", 1)
	a, err := PartAssemble(w, dir, false)
	if err != nil || a.Line() != "ASSEMBLED: "+doc+" sha256="+partDocSHA([]byte(want)) || partDocText(t, doc) != want {
		t.Errorf("%v %v", a, err)
	}
	if st, _ := os.Stat(doc); st.Mode().Perm() != 0o600 {
		t.Errorf("the mode became %o", st.Mode().Perm())
	}
	if got := partDocCopyNames(w, dir); got != ".before .manifest" {
		t.Errorf("left: %s", got)
	}
	manifest := partDocText(t, dir+"/sections/.manifest")
	if a, err = PartAssemble(w, dir, false); err != nil || a.Word != "UNCHANGED" || partDocText(t, dir+"/sections/.manifest") != manifest {
		t.Errorf("again: %v %v", a, err)
	}
	if _, err := PartAssemble(w, w.Root+"/nodir", false); err == nil || err.(*PartDocRefusal).Exit != 2 {
		t.Errorf("no split: %v", err)
	}

	// The document moves between the read and the write (must-not 7).
	w, doc, dir = partDocSplitOut(t)
	moved := partDocMoving(w, doc, 2, func() { partDocWrite(t, doc, "other\n") })
	if _, err := PartAssemble(moved, dir, false); err == nil || !strings.Contains(err.Error(), "moved while it was being assembled") || partDocText(t, doc) != "other\n" {
		t.Errorf("moved: %v", err)
	}
	if got := partDocCopyNames(w, dir); got != ".before .manifest 1.md 2.md 3.md" {
		t.Errorf("a refusal left %s", got)
	}

	// A copy written after it was read stays (must-not 8).
	w, doc, dir = partDocSplitOut(t)
	late := dir + "/sections/3.md"
	moved = partDocMoving(w, late, 2, func() { partDocWrite(t, late, "late\n") })
	if _, err := PartAssemble(moved, dir, false); err == nil || !strings.Contains(err.Error(), "read for it: 3.md. They are kept") || partDocText(t, doc) != partDocThree {
		t.Errorf("late: %v", err)
	}
	if got := partDocCopyNames(w, dir); got != ".before .manifest 3.md" || partDocText(t, late) != "late\n" {
		t.Errorf("late: left %s", got)
	}

	// A run that ended after the write and before the record.
	w, doc, dir = partDocSplitOut(t)
	partDocWrite(t, dir+"/sections/1.md", "## A\n")
	partDocWrite(t, doc, strings.Replace(partDocThree, "aaaa\n", "", 1))
	if a, err := PartAssemble(w, dir, true); err != nil || a.Word != "ASSEMBLED" {
		t.Errorf("finishing: %v %v", a, err)
	}
	if a, err := PartAssemble(w, dir, true); err != nil || a.Word != "UNCHANGED" {
		t.Errorf("finished: %v %v", a, err)
	}
}

// A reassembly, whole and taken up again at each point a run can have ended (must-nots 8 and 9).
func TestPartReassemble(t *testing.T) {
	edited := strings.Replace(partDocThree, "cccc", "C!", 1)
	from := partDocSHA([]byte(partDocThree))
	out := func() (base.World, string, string) {
		w, doc, dir := partDocSplitOut(t)
		if _, err := PartAssemble(w, dir, true); err != nil {
			t.Fatal(err)
		}
		partDocWrite(t, dir+"/sections/3.md", "## C\nC!\n")
		return w, doc, dir
	}
	check := func(when string, w base.World, doc, dir, word string) {
		t.Helper()
		a, err := PartReassemble(w, dir)
		if want := word + ": " + doc + " sha256=" + partDocSHA([]byte(edited)) + " from=" + from; err != nil || a.Line() != want {
			t.Errorf("%s: %v %v, want %s", when, a, err, want)
		}
		if st, _ := os.Stat(doc); partDocText(t, doc) != edited || st.Mode().Perm() != 0o600 {
			t.Errorf("%s: %o %q", when, st.Mode().Perm(), partDocText(t, doc))
		}
		if got := partDocCopyNames(w, dir); got != ".before .manifest" {
			t.Errorf("%s: left %s", when, got)
		}
		m, err := record.PartSectionManifestParse([]byte(partDocText(t, dir+"/sections/.manifest")))
		if err != nil || m.ReassembledFrom != from || m.Assembled != partDocSHA([]byte(edited)) || len(m.Copies) != 3 {
			t.Errorf("%s: %+v %v", when, m, err)
		}
	}
	w, doc, dir := out()
	check("whole", w, doc, dir, "REASSEMBLED")
	check("again", w, doc, dir, "UNCHANGED")

	w, doc, dir = out() // the document was written, the manifest was not
	os.WriteFile(doc, []byte(edited), 0o600)
	check("before the record", w, doc, dir, "REASSEMBLED")

	w, doc, dir = out() // the manifest was written, one copy was deleted
	copies := map[string]string{}
	for _, o := range []string{"2", "3"} {
		copies[o] = partDocText(t, dir+"/sections/"+o+".md")
	}
	check("a first run", w, doc, dir, "REASSEMBLED")
	for o, text := range copies {
		partDocWrite(t, dir+"/sections/"+o+".md", text)
	}
	check("before the copies went", w, doc, dir, "UNCHANGED")

	partDocWrite(t, dir+"/sections/2.md", "a later edit\n")
	if _, err := PartReassemble(w, dir); err == nil || !strings.Contains(err.Error(), "read for it: 2.md.") || partDocText(t, dir+"/sections/2.md") != "a later edit\n" || partDocText(t, doc) != edited {
		t.Errorf("a later edit: %v", err)
	}

	w, doc, dir = out() // a copy is edited between its read and its deletion
	late := dir + "/sections/1.md"
	moved := partDocMoving(w, late, 2, func() { partDocWrite(t, late, "late\n") })
	if _, err := PartReassemble(moved, dir); err == nil || partDocText(t, late) != "late\n" || partDocText(t, doc) != edited {
		t.Errorf("a late edit: %v", err)
	}

	w, doc, dir = out() // the document moves before the write
	moved = partDocMoving(w, doc, 2, func() { partDocWrite(t, doc, "other\n") })
	if _, err := PartReassemble(moved, dir); err == nil || partDocText(t, doc) != "other\n" || !strings.Contains(partDocCopyNames(w, dir), "3.md") {
		t.Errorf("moved: %v", err)
	}
}

func partDirPaths(w base.World) (plan, prd string) {
	plan = w.Root + "/" + record.OutputName + "/planning-artifacts"
	return plan, plan + "/prd.md"
}

const partDirPRD = record.OutputName + "/planning-artifacts/prd.md"

func partDirLay(s *seeder) {
	s.put(partDirPRD, partDocThree)
	s.commit()
}

// partDirMade is a project with a committed PRD. partDirLinkedMade holds a committed design beside it, and a linked worktree.
var (
	partDirMade       = prepare(partDirLay)
	partDirLinkedMade = prepare(func(s *seeder) {
		partDirLay(s)
		s.put("notes/design.md", partDocThree)
		s.commit()
		s.git("worktree", "add", "-q", "--detach", s.place("linked"))
	})
)

// partDirWorld is a copy of it, the plan directory and the arguments that open its passes.
func partDirWorld(t *testing.T) (w base.World, plan, prd string) {
	t.Helper()
	w, _, _ = partDirMade.Copy(t)
	plan, prd = partDirPaths(w)
	return w, plan, prd
}

func partDirMapOf(t *testing.T, w base.World, dir string) record.PartMapRecord {
	t.Helper()
	m, err := record.PartMapRead(w, dir)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// The map record of a document in each of its forms; when it is written, and that it is no content
// (must-nots 32, 33, 34 and 35).
func TestPartDirDocumentMap(t *testing.T) {
	w, plan, prd := partDirWorld(t)
	open := func(args ...string) (base.Result, string) {
		r, out, errb := partDocVerb(w, PartDirVerb, append(args, "--sprint", "3")...)
		return r, strings.TrimSuffix(out, "\n") + errb
	}
	r, dir := open(prd, "1")
	m := partDirMapOf(t, w, dir)
	_, printed, _ := partDocVerb(w, PartMapVerb, prd)
	_, groups, _ := partDocVerb(w, PartCrossGroupsVerb, "3")
	if r.Exit != 0 || m.Kind != "document" || m.Sprint != "3" || m.Pass != 1 || m.Base != "" || m.Answer != "map" ||
		strings.Join(m.Rows, "\n")+"\n" != printed || strings.Join(m.Cross, "\n")+"\n" != groups ||
		fmt.Sprint(m.Files) != fmt.Sprint([]record.PartMapFile{{Path: prd, SHA256: partDocSHA([]byte(partDocThree))}}) {
		t.Errorf("%+v", m)
	}
	if got, want := partDocText(t, dir+"/.map"), "map\tv1\nkind\tdocument\nsprint\t3\npass\t1\nfile\t-\t"+prd+"\t"+partDocSHA([]byte(partDocThree))+
		"\nanswer\tmap\t3\nrow\t1\t1\t2\t## A\nrow\t2\t3\t4\t## B\nrow\t3\t5\t6\t## C\ncross\t1\t1,2\ncross\t2\t1,3\ncross\t3\t2,3\n"; got != want {
		t.Errorf("the file:\n%s", got)
	}

	// Still free: opened again, and the record is of the bytes as they are then.
	partDocWrite(t, prd, "## A\nx\n")
	before := partDocText(t, dir+"/.map")
	if r, got := open("--existing", prd, "1"); r.Exit != 0 || got != dir || partDocText(t, dir+"/.map") != before {
		t.Errorf("--existing: %d %s", r.Exit, got)
	}
	if r, _ := open(prd, "1"); r.Exit != 0 {
		t.Errorf("a pass with only .era and .map is not free: %d", r.Exit)
	}
	if m := partDirMapOf(t, w, dir); m.Answer != "serial" || m.Reason != "one part" || m.Files[0].SHA256 != partDocSHA([]byte("## A\nx\n")) {
		t.Errorf("%+v", m)
	}
	os.Remove(dir + "/.map")
	if r, _ := open("--existing", prd, "1"); r.Exit != 0 || partDocExists(w, dir+"/.map") {
		t.Error("--existing wrote a record")
	}
	partDocWrite(t, dir+"/a.md", "x")
	if r, says := open(prd, "1"); r.Exit != 1 || partDocExists(w, dir+"/.map") || !strings.Contains(says, "take pass 2 ") {
		t.Errorf("a refused run: %d %s", r.Exit, says)
	}

	// Absent and unreadable artifacts open the pass, with the reason on record.
	r, dir = open(plan+"/gone.md", "1")
	if m := partDirMapOf(t, w, dir); r.Exit != 0 || m.Answer != "unread" || !strings.Contains(m.Reason, "no document at") || m.Files[0] != (record.PartMapFile{Path: plan + "/gone.md"}) {
		t.Errorf("%d %+v", r.Exit, m)
	}
	if !partDocExists(w, dir+"/.era") {
		t.Error("no era token beside an unread record")
	}
	// A directory is several files: no record, and one of an earlier opening goes.
	partDocWrite(t, plan+"/many/a.md", "x")
	for _, p := range []string{plan + "/many", plan + "/many/"} {
		partDocWrite(t, plan+"/s3/shards/many-p1/.map", "stale")
		if r, dir := open(p, "1"); r.Exit != 0 || partDocExists(w, dir+"/.map") || !partDocExists(w, dir+"/.era") {
			t.Errorf("%s: %d %s", p, r.Exit, dir)
		}
	}
	// A slash over nothing names no directory: the record says that nothing was there.
	r, dir = open(plan+"/none/", "1")
	if m := partDirMapOf(t, w, dir); r.Exit != 0 || m.Answer != "unread" || !strings.Contains(m.Reason, "no document at") {
		t.Errorf("a slash at the end: %d %+v", r.Exit, m)
	}
	partDocUnreadable(t, prd)
	r, dir = open(prd, "7")
	if m := partDirMapOf(t, w, dir); r.Exit != 0 || m.Answer != "unread" || !strings.Contains(m.Reason, "cannot read") {
		t.Errorf("%d %+v", r.Exit, m)
	}
}

func TestPartDirSubjectMap(t *testing.T) {
	w, commit := partSubjWorld(t, "two")
	manifest := w.Root + "/" + record.OutputName + "/planning-artifacts/s3/" + partSubjManifestName
	open := func(pass string) record.PartMapRecord {
		t.Helper()
		r, out, errb := partDocVerb(w, PartDirVerb, manifest, pass)
		if r.Exit != 0 || errb != "" || !strings.HasSuffix(out, "/requirements-p"+pass+"\n") {
			t.Fatalf("%d %s%s", r.Exit, out, errb)
		}
		return partDirMapOf(t, w, strings.TrimSuffix(out, "\n"))
	}
	if m := open("1"); m.Kind != "subject" || m.Answer != "unmapped" || m.Base != "" || len(m.Files) != 0 || partDocExists(w, manifest) {
		t.Errorf("%+v; manifest there: %v", m, partDocExists(w, manifest))
	}
	_, printed, _ := partDocVerb(w, PartSubjectMapVerb, "3", "--base", commit)
	was := partDocText(t, manifest)
	m := open("1")
	if m.Answer != "map" || m.Base != commit || strings.Join(m.Rows, "\n")+"\n" != printed || len(m.Cross) != 3 || len(m.Files) != 2 ||
		m.Files[0].Stem != "SPEC" || m.Files[1] != (record.PartMapFile{Stem: "prd", Path: record.OutputName + "/planning-artifacts/prd.md",
		SHA256: partDocSHA([]byte(partDocText(t, "testdata/part_subject/two/prd.now.txt")))}) {
		t.Errorf("%+v", m)
	}
	partDocWrite(t, w.Root+"/"+m.Files[1].Path, partDocText(t, "testdata/part_subject/two/prd.base.txt"))
	if m := open("1"); m.Answer != "serial" || !strings.HasPrefix(m.Reason, "the subject maps to one part (SPEC") {
		t.Errorf("%+v", m)
	}
	partDocWrite(t, w.Root+"/"+m.Files[0].Path, partDocText(t, "testdata/part_subject/two/spec.base.txt"))
	if m := open("1"); m.Answer != "unread" || !strings.Contains(m.Reason, "there is nothing to review") || m.Base != commit || len(m.Files) != 2 {
		t.Errorf("%+v", m)
	}
	// A heading that would end a line stands quoted in the reason, as the record gives it back.
	partDocWrite(t, w.Root+"/"+m.Files[1].Path, strings.Replace(partDocText(t, "testdata/part_subject/two/prd.base.txt"), "## Part E\n", "## Part E\u2028d\n", 1))
	if m := open("1"); m.Answer != "serial" || !strings.HasPrefix(m.Reason, `the subject maps to one part (prd "## Part E\u2028d", lines `) {
		t.Errorf("%+v", m)
	}
	partDocWrite(t, w.Root+"/"+record.OutputName+"/specs/s3/second/SPEC.md", "x\n")
	if m := open("1"); m.Answer != "unread" || !strings.Contains(m.Reason, "matches 2 file(s)") {
		t.Errorf("%+v", m)
	}
	if partDocText(t, manifest) != was {
		t.Error("the manifest changed")
	}
}

// The ledger that cannot be read whole refuses, but not a pass that is only resumed.
func TestPartDirLedger(t *testing.T) {
	w := seedAlone(t, partDirLay, basetest.Installed())
	plan, prd := partDirPaths(w)
	ledger := plan + "/.artifact-writes.jsonl"
	row := string(record.ArtifactWriteEncode(record.ArtifactWrite{Path: record.OutputName + "/planning-artifacts/s3/shards/other-p1/a.md"}))
	run := func(args ...string) (int, string) {
		r, _, errb := partDocVerb(w, PartDirVerb, append(args, "--sprint", "3")...)
		return r.Exit, errb
	}
	partDocWrite(t, ledger, row)
	if exit, says := run(prd, "1"); exit != 0 {
		t.Errorf("another series' row: %d %s", exit, says)
	}
	partDocWrite(t, ledger, row+"{torn\n")
	if exit, says := run(prd, "2"); exit != 1 || !strings.Contains(says, "cannot read the write ledger "+ledger) {
		t.Errorf("a torn line: %d %s", exit, says)
	}
	if exit, says := run("--existing", prd, "1"); exit != 0 {
		t.Errorf("resuming beside a torn line: %d %s", exit, says)
	}
	partDocUnreadable(t, ledger)
	if exit, says := run(prd, "2"); exit != 2 || partDocExists(w, plan+"/s3/shards/prd-p2") {
		t.Errorf("an unreadable ledger: %d %s", exit, says)
	}
}

// Which checkout's state a pass directory lands under (must-not 14).
func TestPartDirWorktree(t *testing.T) {
	w, _, places := partDirLinkedMade.Copy(t)
	plan, _ := partDirPaths(w)
	tree := places["linked"]
	there := w
	there.Root, there.Cwd, there.FS, there.Run = tree, tree, base.OSFS(tree), base.OSRunEnv(tree, basetest.CleanEnv)
	r, out, errb := partDocVerb(there, PartDirVerb, "notes/design.md", "1", "--sprint", "3")
	if out != plan+"/s3/shards/design-p1\n" || partDocExists(w, tree+"/"+record.OutputName+"/planning-artifacts/s3") {
		t.Errorf("from a worktree: %d %q %s", r.Exit, out, errb)
	}
	partDocWrite(t, tree+"/notes/design.md", partDocThree+"changed\n")
	if r, _, errb := partDocVerb(there, PartDirVerb, "notes/design.md", "2", "--sprint", "3"); r.Exit != 1 || !strings.Contains(errb, "is in the linked worktree "+tree) {
		t.Errorf("a differing copy: %d %s", r.Exit, errb)
	}
	partDocWrite(t, tree+"/notes/new.md", "x")
	if r, _, errb := partDocVerb(there, PartDirVerb, "notes/new.md", "1", "--sprint", "3"); r.Exit != 1 || !strings.Contains(errb, "has no counterpart") {
		t.Errorf("no copy in the main checkout: %d %s", r.Exit, errb)
	}
	inState := record.OutputName + "/planning-artifacts/s3/epic.md"
	if r, _, errb := partDocVerb(there, PartDirVerb, inState, "1"); r.Exit != 1 || !strings.Contains(errb, "belongs to another checkout's state") || partDocExists(w, tree+"/"+record.OutputName+"/planning-artifacts/s3") {
		t.Errorf("a path in the worktree's own state: %d %s", r.Exit, errb)
	}
	if r, out, errb := partDocVerb(there, PartDirVerb, w.Root+"/"+inState, "1"); out != plan+"/s3/shards/epic-p1\n" {
		t.Errorf("the main checkout's state by its path: %d %q %s", r.Exit, out, errb)
	}
	// No repository: the path is trusted where it names the state, and nothing else is.
	bare, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if r, out, errb := partDocVerb(w, PartDirVerb, bare+"/"+inState, "1"); out != bare+"/"+record.OutputName+"/planning-artifacts/s3/shards/epic-p1\n" {
		t.Errorf("no repository: %d %q %s", r.Exit, out, errb)
	}
	if r, _, errb := partDocVerb(w, PartDirVerb, bare+"/epic.md", "1", "--sprint", "3"); r.Exit != 2 || !strings.Contains(errb, "cannot find a git repository above") {
		t.Errorf("no repository and no state: %d %s", r.Exit, errb)
	}
}

// A committed round lets the next pass open, and a pass over a series' earlier records is no opening pass.
func TestPartDirRounds(t *testing.T) {
	w, _, _ := partDirMade.CopyToChange(t, basetest.BetweenRuns)
	plan, prd := partDirPaths(w)
	run := func(pass string) (int, string, string) {
		r, out, errb := partDocVerb(w, PartDirVerb, prd, pass, "--sprint", "3")
		return r.Exit, strings.TrimSuffix(out, "\n"), errb
	}
	if exit, _, says := run("1"); exit != 0 {
		t.Fatal(says)
	}
	partDocWrite(t, plan+"/s3/prd-repair-p1.md", "x")
	if exit, _, says := run("2"); exit != 1 || !strings.Contains(says, "pass 1's accepted repair is uncommitted") || partDocExists(w, plan+"/s3/shards/prd-p2") {
		t.Errorf("uncommitted: %d %s", exit, says)
	}
	partDocCommit(t, w)
	exit, dir, says := run("2")
	if exit != 0 || says != "" || partDocExists(w, dir+"/.era") || !partDocExists(w, dir+"/.map") {
		t.Errorf("committed: %d %s; an era token in a continuing series: %v", exit, says, partDocExists(w, dir+"/.era"))
	}
	if exit, _, says := run("3"); exit != 0 {
		t.Errorf("no repair of the pass before: %d %s", exit, says)
	}
}

func TestPartSubjectVerbs(t *testing.T) {
	w, _, _ := partSubjStates["two"].CopyToChange(t, basetest.BetweenRuns)
	commit := branches(t, w)["main"]
	plan := w.Root + "/" + record.OutputName + "/planning-artifacts"
	manifest := plan + "/s3/" + partSubjManifestName
	refused := func(name string, exit int, says string, args ...string) {
		t.Helper()
		if r, out, errb := partDocVerb(w, name, args...); r.Exit != exit || out != "" || !strings.HasPrefix(errb, "partition-subject: REFUSED — ") || !strings.Contains(errb, says) {
			t.Errorf("%s %q: %d %s%s", name, args, r.Exit, out, errb)
		}
	}
	// A read of the subject before its first map names the verb that writes the manifest.
	if _, err := PartSubjectMap(w, PartSubjectAsk{Sprint: "3", ReadOnly: true}); err == nil || !strings.Contains(err.Error(), "; the subject's first `scripts/ai-dlc/go/ai-dlc part subject map 3` writes it") {
		t.Errorf("a read before the first map: %v", err)
	}
	// A base map that fails names the verb that maps the file.
	noDiff := w
	noDiff.Run = func(c base.Cmd) base.Out {
		if strings.Contains(strings.Join(c.Argv, " "), " --no-index ") {
			return base.Out{Exit: 2}
		}
		return w.Run(c)
	}
	mapped := "`scripts/ai-dlc/go/ai-dlc part map " + record.OutputName + "/planning-artifacts/prd.md --scope-ref " + commit + "` exited 2: "
	if r, out, errb := partDocVerb(noDiff, PartSubjectMapVerb, "3", "--base", commit); r.Exit != 2 || out != "" || !strings.Contains(errb, mapped) || strings.Contains(errb, "partition-document.sh") {
		t.Errorf("a map that failed: %d %s%s", r.Exit, out, errb)
	}
	refused(PartSubjectMapVerb, 2, "usage: ")
	refused(PartSubjectMapVerb, 2, "the sprint must be a number (got 'x')", "x")
	refused(PartSubjectMapVerb, 1, "matches 0 file(s)", "4")
	refused(PartSubjectMapVerb, 2, "no subject manifest at", "3", "--manifest", manifest)
	refused(PartSubjectSplitVerb, 2, "unknown flag --manifest", "3", "d", "--manifest", manifest)
	partDocRepo(t, w, "commit", "-q", "--allow-empty", "-m", "later")
	refused(PartSubjectMapVerb, 1, "is not the subject's base "+commit, "3", "--base", "HEAD")
	if partDocExists(w, manifest) {
		t.Error("a refused map wrote the manifest")
	}
	trunk, c := basetest.World(t)
	c.SetEnv("AI_DLC_TRUNK", "nosuch")
	named := w
	named.Env = trunk.Env
	if r, _, errb := partDocVerb(named, PartSubjectMapVerb, "3"); r.Exit != 2 || !strings.Contains(errb, "trunk 'nosuch' does not resolve") {
		t.Errorf("%d %s", r.Exit, errb)
	}
	c.SetEnv("AI_DLC_TRUNK", "") // empty reads as unset
	if r, _, errb := partDocVerb(named, PartSubjectMapVerb, "3"); r.Exit != 0 {
		t.Errorf("%d %s", r.Exit, errb)
	}

	// The base stays the recorded one after the trunk moves (must-not 11).
	partDocRepo(t, w, "branch", "-f", "main", "HEAD")
	if r, _, errb := partDocVerb(w, PartSubjectMapVerb, "3", "--base", commit); r.Exit != 0 {
		t.Errorf("after the trunk moved: %d %s", r.Exit, errb)
	}
	// A spec under another name is another subject.
	spec := w.Root + "/" + record.OutputName + "/specs/s3/"
	if err := os.Rename(spec+"kernel", spec+"renamed"); err != nil {
		t.Fatal(err)
	}
	refused(PartSubjectMapVerb, 1, "the subject moved under a running cycle", "3")
	os.Rename(spec+"renamed", spec+"kernel")

	dir := plan + "/s3/repair"
	refused(PartSubjectSplitVerb, 2, "names stem SPEC 0 time(s)", "3", dir, "--expect-sha", "prd=ab")
	refused(PartSubjectSplitVerb, 2, "--expect-sha file nofile does not exist", "3", dir, "--expect-sha", "@nofile")
	refused(PartSubjectSplitVerb, 2, "is not under the project root", "3", t.TempDir())
	if partDocExists(w, dir) {
		t.Error("a refused split left its directory")
	}
	if _, err := PartSubjectAssemble(w, dir); err == nil || !strings.Contains(err.Error(), "; run `scripts/ai-dlc/go/ai-dlc part subject split <N> "+dir+"` first") {
		t.Errorf("assembled before a split: %v", err)
	}
	// A failed split leaves no stem behind.
	for _, name := range []string{"/prd/sections/2.md", "/.before/SPEC", "/.subject"} {
		failing := w
		failing.FS = partDocFailFS{w.FS, dir + name}
		r, _, errb := partDocVerb(failing, PartSubjectSplitVerb, "3", dir)
		if r.Exit == 0 {
			t.Errorf("%s: no refusal: %s", name, errb)
		}
		ran := "`scripts/ai-dlc/go/ai-dlc part split " + record.OutputName + "/planning-artifacts/prd.md " + record.OutputName + "/planning-artifacts/s3/repair/prd --scope-ref " + commit + "` exited "
		if name == "/prd/sections/2.md" && !strings.Contains(errb, ran) {
			t.Errorf("%s: the refusal does not name the split: %s", name, errb)
		}
		if names, _ := w.FS.ReadDir(dir); len(names) != 0 {
			t.Errorf("%s: left %v", name, names)
		}
	}
	prd := w.Root + "/" + record.OutputName + "/planning-artifacts/prd.md"
	text := partDocText(t, prd)
	moved := partDocMoving(w, prd, 2, func() { partDocWrite(t, prd, "## New\nx\n"+text) })
	if r, _, errb := partDocVerb(moved, PartSubjectSplitVerb, "3", dir); r.Exit != 1 || !strings.Contains(errb, "does not reproduce its map rows") {
		t.Errorf("a file that moved: %d %s", r.Exit, errb)
	}
	if names, _ := w.FS.ReadDir(dir); len(names) != 0 {
		t.Errorf("a file that moved: left %v", names)
	}
	partDocWrite(t, prd, text)
	shas := "SPEC@" + partDocSHA([]byte(partDocText(t, spec+"kernel/SPEC.md"))) + "\nprd=" + strings.ToUpper(partDocSHA([]byte(text))) + "\n"
	partDocWrite(t, w.Root+"/shas", shas)
	if r, _, errb := partDocVerb(w, PartSubjectSplitVerb, "3", dir, "--expect-sha", "@shas"); r.Exit != 0 {
		t.Fatalf("%d %s", r.Exit, errb)
	}
	refused(PartSubjectSplitVerb, 1, ".subject already exists", "3", dir)
	os.Remove(dir + "/prd/sections/1.md")
	done, err := PartSubjectAssemble(w, dir)
	if err == nil || len(done) != 0 || !strings.HasPrefix(err.Error(), "partition-document: REFUSED — section 1 is missing") || !strings.Contains(err.Error(), "\npartition-subject: REFUSED — the sections of prd did not assemble") {
		t.Errorf("%v %v", done, err)
	}
	// The refusal below it and its own are printed each on a line, and a path in either begins none.
	var said bytes.Buffer
	pw := w
	pw.Stderr = &said
	if r := partDocEnd(pw, err); r.Exit != err.(*PartDocRefusal).Exit || said.String() != err.Error()+"\n" || strings.Count(said.String(), "\n") != 2 {
		t.Errorf("printed: %d\n%s", r.Exit, said.String())
	}
	said.Reset()
	odd := partSubjState("the sections of %s", "a\nforged 1")
	odd.Cause = partDocCannot("%s is missing", "b\nforged 2")
	if partDocEnd(pw, odd); strings.Count(said.String(), "\n") != 2 || strings.Contains(said.String(), "\nforged") {
		t.Errorf("printed:\n%s", said.String())
	}
	if _, err := PartSubjectAssemble(w, w.Root); err == nil || !strings.Contains(err.Error(), "no subject split record at") {
		t.Error(err)
	}

	// Nothing changed since the base: nothing to dispatch.
	partDocWrite(t, prd, partDocText(t, "testdata/part_subject/two/prd.base.txt"))
	partDocWrite(t, spec+"kernel/SPEC.md", partDocText(t, "testdata/part_subject/two/spec.base.txt"))
	refused(PartSubjectMapVerb, 1, "there is nothing to review", "3")
}

// An absent file is told from an unreadable one by a reader of the map record.
func TestPartMapReadAbsent(t *testing.T) {
	w, _ := basetest.World(t)
	if _, err := record.PartMapRead(w, w.Root); !errors.Is(err, fs.ErrNotExist) {
		t.Error(err)
	}
	var b bytes.Buffer
	b.WriteString("map\tv1\nkind\tdocument\n")
	partDocWrite(t, w.Root+"/.map", b.String())
	if _, err := record.PartMapRead(w, w.Root); err == nil || errors.Is(err, fs.ErrNotExist) {
		t.Error(err)
	}
}

// Where a directory stands is kept for that directory alone: a file of another one keeps its own name in the repository.
func TestPartDocSpotIsOfOneDirectory(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.WorldToChange(t, basetest.OnlyThisTest)
	files := []string{"top.md", "one/a.md", "two/b.md", "one/c.md"}
	for _, f := range files {
		if err := os.MkdirAll(filepath.Dir(w.Root+"/"+f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(w.Root+"/"+f, []byte("# "+f+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	partDocRepo(t, w, "add", "-A")
	partDocRepo(t, w, "commit", "-q", "-m", "files")
	places, run := 0, w.Run
	w.Run = func(c base.Cmd) base.Out {
		if strings.Contains(strings.Join(c.Argv, " "), "--show-prefix") {
			places++
		}
		return run(c)
	}
	spots := map[string]partDocSpot{}
	for _, f := range files {
		old, bad := partDocBaseOf(w, f, w.Root+"/"+f, "HEAD", spots, nil)
		if bad != nil || old.name != f || !old.held || string(old.data) != "# "+f+"\n" {
			t.Errorf("%s: %+v %v", f, old, bad)
		}
	}
	if places != 3 {
		t.Errorf("git was asked for %d places, want 3", places)
	}
}
