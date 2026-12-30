package shard

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

var partDocThreeCRLF = strings.ReplaceAll(partDocThree, "\n", "\r\n")

var partDocCRLF = prepare(func(s *seeder) {
	s.put("doc.md", partDocThreeCRLF)
	s.commit()
})

// An untouched document is out of scope however git converts what it reads from the disk (must-nots 1, 5).
func TestPartDocScopeConverted(t *testing.T) {
	crlf := partDocThreeCRLF
	for _, c := range []struct{ name, attributes, config string }{
		{"text=auto", "* text=auto\n", ""},
		{"eol=crlf", "* text eol=crlf\n", ""},
		{"autocrlf=true", "", "[core]\n\tautocrlf = true\n"},
		{"autocrlf=input", "", "[core]\n\tautocrlf = input\n"},
		{"clean filter", "* filter=x\n", "[filter \"x\"]\n\tclean = tr a z\n"},
	} {
		w, env, _ := partDocCRLF.Copy(t)
		tmp := t.TempDir()
		env.SetEnv("TMPDIR", tmp)
		if c.attributes != "" {
			partDocWrite(t, w.Root+"/.gitattributes", c.attributes)
		}
		if c.config != "" {
			partDocWrite(t, w.Root+"/.git/config", partDocText(t, w.Root+"/.git/config")+c.config)
		}
		if r, out, errb := partDocVerb(w, PartMapVerb, "doc.md", "--scope-ref", "HEAD"); r.Exit != 0 || out+errb != "" {
			t.Errorf("%s: %d %q %s", c.name, r.Exit, out, errb)
		}
		partDocWrite(t, w.Root+"/doc.md", strings.Replace(crlf, "bbbb", "BBBB", 1))
		if r, out, errb := partDocVerb(w, PartMapVerb, "doc.md", "--scope-ref", "HEAD"); r.Exit != 0 || out != "1\t3\t4\t## B\n" {
			t.Errorf("%s, one section changed: %d %q %s", c.name, r.Exit, out, errb)
		}
		if names, _ := w.FS.ReadDir(tmp); len(names) != 0 {
			t.Errorf("%s: left %v", c.name, names)
		}
	}
}

// The file the commit's bytes go through is private, and goes on a refusal and when the process is ended.
func TestPartDocScopeTemp(t *testing.T) {
	w, c, _ := uDocMade.ReadOnly(t)
	tmp := t.TempDir()
	c.SetEnv("TMPDIR", tmp)
	left := func() []string {
		names, _ := w.FS.ReadDir(tmp)
		return names
	}
	var end func(base.World)
	seen := 0
	during := func(then func()) base.World {
		x := w
		x.AtExit = func(f func(base.World)) { end = f }
		x.Run = func(cmd base.Cmd) base.Out {
			if !slices.Contains(cmd.Argv, "diff") {
				return w.Run(cmd)
			}
			seen++
			names := left()
			if len(names) != 1 {
				t.Fatalf("while git compares: %v", names)
			}
			if st, err := w.FS.Stat(tmp + "/" + names[0]); err != nil || st.Mode&0o777 != 0o600 {
				t.Errorf("mode %o %v", st.Mode, err)
			}
			then()
			return base.Out{Exit: 128}
		}
		return x
	}
	if r, _, errb := partDocVerb(during(func() {}), PartMapVerb, "sub/doc.md", "--scope-ref", "HEAD"); r.Exit != 2 || !strings.Contains(errb, "failed (rc=128)") || len(left()) != 0 {
		t.Errorf("a refused run: %d %s, left %v", r.Exit, errb, left())
	}
	partDocVerb(during(func() {
		end(w)
		if len(left()) != 0 {
			t.Errorf("after the exit function: %v", left())
		}
	}), PartMapVerb, "sub/doc.md", "--scope-ref", "HEAD")
	if seen != 2 {
		t.Errorf("git compared %d times", seen)
	}
	// Ended before the file is written: it is not written any more.
	ending := w
	ending.AtExit = func(f func(base.World)) { f(w) }
	if r, _, errb := partDocVerb(ending, PartMapVerb, "sub/doc.md", "--scope-ref", "HEAD"); r.Exit != 2 || !strings.Contains(errb, "cannot stage the scope list") || len(left()) != 0 {
		t.Errorf("ended first: %d %s, left %v", r.Exit, errb, left())
	}
	// No directory for it.
	c.SetEnv("TMPDIR", tmp+"/none")
	if r, _, errb := partDocVerb(w, PartMapVerb, "sub/doc.md", "--scope-ref", "HEAD"); r.Exit != 2 || !strings.Contains(errb, "cannot stage the scope list") {
		t.Errorf("no directory: %d %s", r.Exit, errb)
	}
}

// partDocLinked lays out a link `ln` to sub/deep, so that ln/.. is sub and not the root, with a different
// document of the same name in each.
func partDocLinked(t *testing.T, w base.World) {
	t.Helper()
	partDocWrite(t, w.Root+"/sub/deep/x", "x")
	if err := os.Symlink("sub/deep", w.Root+"/ln"); err != nil {
		t.Fatal(err)
	}
	partDocWrite(t, w.Root+"/doc.md", "## Root\nr\n## Root two\nr\n## Root three\nr\n")
	partDocWrite(t, w.Root+"/sub/doc.md", partDocThree)
}

// A ".." after a link is taken from where the link leads, as the system takes it (must-nots 1, 4, 6).
func TestPartDocDotDotAfterLink(t *testing.T) {
	w := uDoc(t)
	partDocLinked(t, w)
	if r, out, errb := partDocVerb(w, PartMapVerb, "ln/../doc.md"); r.Exit != 0 || out != "1\t1\t2\t## A\n2\t3\t4\t## B\n3\t5\t6\t## C\n" {
		t.Errorf("map: %d %q %s", r.Exit, out, errb)
	}
	partDocWrite(t, w.Root+"/sub/doc.md", strings.Replace(partDocThree, "cccc", "CCCC", 1))
	if r, out, errb := partDocVerb(w, PartMapVerb, "ln/../doc.md", "--scope-ref", "HEAD"); r.Exit != 0 || out != "1\t5\t6\t## C\n" {
		t.Errorf("scoped map: %d %q %s", r.Exit, out, errb)
	}
	r, out, errb := partDocVerb(w, PartSplitVerb, "ln/../doc.md", "ln/../new/x")
	if want := "SPLIT: 3 parts of " + w.Root + "/sub/doc.md into " + w.Root + "/sub/new/x/sections\n"; r.Exit != 0 || out != want || partDocExists(w, "new") {
		t.Errorf("split: %d %q %s", r.Exit, out, errb)
	}
	if r, _, errb := partDocVerb(w, PartSplitVerb, "ln/../doc.md", "ln/../new/x"); r.Exit != 1 || !strings.Contains(errb, "ln/../new/x/sections already exists") {
		t.Errorf("split again: %d %s", r.Exit, errb)
	}
	if d, err := PartDigests(w, "ln/../doc.md", ""); err != nil || len(d.Parts) != 3 || d.Parts[0].SHA256 != partDocSHA([]byte("## A\naaaa\n")) {
		t.Errorf("digests: %v %v", d, err)
	}
	rows := []record.PartSubjectRow{{Ordinal: "1", File: "doc.md", First: 1, Last: 2}}
	if d, err := PartDigestRows(w, PartSubjectMapped{Root: "ln/..", Rows: rows, Base: ""}); err != nil || d.Parts[0].SHA256 != partDocSHA([]byte("## A\naaaa\n")) {
		t.Errorf("digest rows: %v %v", d, err)
	}
	if a, err := PartAssemble(w, "ln/../new/x", true); err != nil || a.Word != "ASSEMBLED" {
		t.Errorf("assemble: %v %v", a, err)
	}
	if a, err := PartReassemble(w, "ln/../new/x"); err != nil || a.Word != "REASSEMBLED" {
		t.Errorf("reassemble: %v %v", a, err)
	}
	// What is no directory has nothing under it.
	for _, doc := range []string{"doc.md/", "doc.md/.", "doc.md/../sub/doc.md", "none/../doc.md"} {
		if r, out, errb := partDocVerb(w, PartMapVerb, doc); r.Exit != 2 || out != "" || !strings.Contains(errb, "no document at "+doc) {
			t.Errorf("%s: %d %q %s", doc, r.Exit, out, errb)
		}
	}
	for _, dir := range []string{"doc.md", "doc.md/x", "doc.md/../y"} {
		if r, _, errb := partDocVerb(w, PartSplitVerb, "sub/doc.md", dir); r.Exit != 2 || !strings.Contains(errb, "cannot create "+dir+"/sections") {
			t.Errorf("into %s: %d %s", dir, r.Exit, errb)
		}
	}
	if partDocExists(w, "y") {
		t.Error("a refused split left a directory")
	}
}

// The same layout under a subject split's directory and a pass directory's artifact.
func TestPartOthersDotDotAfterLink(t *testing.T) {
	w, _ := partSubjWorld(t, "two")
	partDocLinked(t, w)
	partDocWrite(t, w.Root+"/sub/shas", "nonsense")
	if r, _, errb := partDocVerb(w, PartSubjectSplitVerb, "3", "rep", "--expect-sha", "@ln/../shas"); r.Exit != 2 || !strings.Contains(errb, "token 'nonsense'") {
		t.Errorf("the list: %d %s", r.Exit, errb)
	}
	r, out, errb := partDocVerb(w, PartSubjectSplitVerb, "3", "ln/../rep")
	if r.Exit != 0 || !strings.Contains(out, " into "+w.Root+"/sub/rep (") || !partDocExists(w, "sub/rep/.subject") || partDocExists(w, "rep") {
		t.Errorf("split: %d %q %s", r.Exit, out, errb)
	}
	if r, _, errb := partDocVerb(w, PartSubjectSplitVerb, "3", "ln/../rep"); r.Exit != 1 || !strings.Contains(errb, "ln/../rep/.subject already exists") {
		t.Errorf("split again: %d %s", r.Exit, errb)
	}
	if done, err := PartSubjectAssemble(w, "ln/../rep"); err != nil || len(done) != 1 {
		t.Errorf("assemble: %v %v", done, err)
	}

	dirs, _ := basetest.World(t)
	partDocLinked(t, dirs)
	r, out, errb = partDocVerb(dirs, PartDirVerb, "ln/../doc.md", "1", "--sprint", "3")
	if r.Exit != 0 || errb != "" {
		t.Fatalf("pass directory: %d %s", r.Exit, errb)
	}
	m := partDirMapOf(t, dirs, strings.TrimSuffix(out, "\n"))
	if want := (record.PartMapFile{Path: dirs.Root + "/sub/doc.md", SHA256: partDocSHA([]byte(partDocThree))}); len(m.Files) != 1 || m.Files[0] != want || len(m.Rows) != 3 {
		t.Errorf("its map: %+v", m)
	}
	// A state directory named through the link is not the one in the root: here it belongs to no ledger.
	state := record.OutputName + "/planning-artifacts/s3/epic.md"
	if r, _, errb := partDocVerb(dirs, PartDirVerb, "ln/../"+state, "1"); r.Exit != 1 || !strings.Contains(errb, "whose parent is "+dirs.Root+"/sub, but") {
		t.Errorf("a state directory below the root: %d %s", r.Exit, errb)
	}
	partDocWrite(t, dirs.Root+"/sub2/x", "x")
	if err := os.Symlink("sub2", dirs.Root+"/ln2"); err != nil {
		t.Fatal(err)
	}
	if r, out, errb := partDocVerb(dirs, PartDirVerb, "ln2/../"+state, "1"); out != dirs.Root+"/"+record.OutputName+"/planning-artifacts/s3/shards/epic-p1\n" {
		t.Errorf("the root's own through a link: %d %q %s", r.Exit, out, errb)
	}
}

// A refused subject split takes away what it made and nothing else (must-not 11).
func TestPartSubjectSplitKeepsOthers(t *testing.T) {
	for _, c := range []struct {
		name, says string
		seed       map[string]string // under the repair directory; "->" makes a link
		fail       string            // the write that is refused
	}{
		{"a file named as a stem", "cannot create", map[string]string{"prd": "keepme"}, ""},
		{"a file at .before", "cannot keep the pre-repair copy", map[string]string{".before": "keepme"}, ""},
		{"a dangling link at .before", "cannot keep the pre-repair copy", map[string]string{".before": "->nowhere"}, ""},
		{"copies of an earlier run", "cannot write", map[string]string{".before/SPEC": "keepme", ".before/other": "keepme"}, "/.subject"},
		{"a stem's directory with a file", "cannot write", map[string]string{"prd/note": "keepme"}, "/.subject"},
	} {
		w, _ := partSubjWorld(t, "two")
		dir := w.Root + "/rep"
		os.MkdirAll(dir, 0o755)
		for name, text := range c.seed {
			if to, link := strings.CutPrefix(text, "->"); link {
				if err := os.Symlink(to, dir+"/"+name); err != nil {
					t.Fatal(err)
				}
				continue
			}
			partDocWrite(t, dir+"/"+name, text)
		}
		x := w
		if c.fail != "" {
			x.FS = partDocFailFS{w.FS, dir + c.fail}
		}
		if r, _, errb := partDocVerb(x, PartSubjectSplitVerb, "3", "rep"); r.Exit != 2 || !strings.Contains(errb, c.says) {
			t.Errorf("%s: %d %s", c.name, r.Exit, errb)
		}
		for name, text := range c.seed {
			if to, link := strings.CutPrefix(text, "->"); link {
				if got, err := os.Readlink(dir + "/" + name); err != nil || got != to {
					t.Errorf("%s: %s is %q, %v", c.name, name, got, err)
				}
			} else if got, err := os.ReadFile(dir + "/" + name); err != nil || string(got) != text {
				t.Errorf("%s: %s is %q, %v", c.name, name, got, err)
			}
		}
		top := map[string]bool{}
		for name := range c.seed {
			first, _, _ := strings.Cut(name, "/")
			top[first] = true
		}
		if names, _ := w.FS.ReadDir(dir); len(names) != len(top) {
			t.Errorf("%s: left %v", c.name, names)
		}
		if partDocExists(w, dir+"/prd/sections") {
			t.Errorf("%s: left the sections", c.name)
		}
	}
}

// On a disk that takes either case, an artifact given under another spelling of the root is refused.
func TestPartDirOtherCase(t *testing.T) {
	w, _ := basetest.World(t)
	root := w.Root + "/r"
	partDocWrite(t, root+"/"+record.OutputName+"/planning-artifacts/s3/architecture.md", partDocThree)
	basetest.EmptyAt(t, w, root)
	if is, err := partDocIsDir(w, w.Root+"/R"); !is || err != nil {
		t.Skip("this disk tells upper case from lower case")
	}
	artifact := func(root string) string {
		return root + "/" + record.OutputName + "/planning-artifacts/s3/architecture.md"
	}
	if r, out, errb := partDocVerb(w, PartDirVerb, artifact(w.Root+"/R"), "1"); r.Exit != 1 || out != "" || !strings.Contains(errb, "belongs to another checkout's state") {
		t.Errorf("%d %q %s", r.Exit, out, errb)
	}
	if partDocExists(w, root+"/"+record.OutputName+"/planning-artifacts/s3/shards") {
		t.Error("a refused run made the directory")
	}
	if r, _, errb := partDocVerb(w, PartDirVerb, artifact(root), "1"); r.Exit != 0 {
		t.Errorf("the root as it is spelled: %d %s", r.Exit, errb)
	}
}

// A ".." after a directory that does not exist is text: the split goes where making the path would put it, a
// second run is refused as over an existing split, and the directory before the ".." is not made.
func TestPartSplitIntoMissingDotDot(t *testing.T) {
	w, _ := basetest.World(t)
	partDocLinked(t, w)
	r, out, errb := partDocVerb(w, PartSplitVerb, "sub/doc.md", "none/../r7")
	if want := "SPLIT: 3 parts of " + w.Root + "/sub/doc.md into " + w.Root + "/r7/sections\n"; r.Exit != 0 || out != want || partDocExists(w, "none") {
		t.Errorf("split: %d %q %s", r.Exit, out, errb)
	}
	if r, _, errb := partDocVerb(w, PartSplitVerb, "sub/doc.md", "none/../r7"); r.Exit != 1 || !strings.Contains(errb, "none/../r7/sections already exists") {
		t.Errorf("split again: %d %s", r.Exit, errb)
	}
	if r, out, errb := partDocVerb(w, PartSplitVerb, "sub/doc.md", "none/./deep/../r8"); r.Exit != 0 || !strings.Contains(out, " into "+w.Root+"/none/r8/sections\n") {
		t.Errorf("split below a missing directory: %d %q %s", r.Exit, out, errb)
	}
	// Dots that climb back to a directory that exists follow a link there again.
	for dir, want := range map[string]string{"none/../ln/../x": "/sub/x", "ln/none/../../x2": "/sub/x2", "none/../sub/../x3": "/x3"} {
		if r, out, errb := partDocVerb(w, PartSplitVerb, "sub/doc.md", dir); r.Exit != 0 || !strings.Contains(out, " into "+w.Root+want+"/sections\n") {
			t.Errorf("%s: %d %q %s", dir, r.Exit, out, errb)
		}
	}
	for _, dir := range []string{"none/../doc.md/../x4", "none/../sub/doc.md/../x4"} {
		if r, _, errb := partDocVerb(w, PartSplitVerb, "sub/doc.md", dir); r.Exit != 2 || !strings.Contains(errb, "cannot create "+dir+"/sections") || partDocExists(w, "x4") || partDocExists(w, "sub/x4") {
			t.Errorf("through a file, %s: %d %s", dir, r.Exit, errb)
		}
	}
	// A directory that may not be searched has no ".." to take.
	if err := os.Mkdir(w.Root+"/noperm", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(w.Root+"/noperm/in", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(w.Root+"/noperm", 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(w.Root+"/noperm", 0o755) })
	if _, err := os.Lstat(w.Root + "/noperm/in"); err == nil {
		t.Log("this user may search any directory: the no-search rows are not run")
	} else {
		for _, dir := range []string{"none/../noperm/../x5", "noperm/in/../../x5", "noperm/../x5"} {
			if r, _, errb := partDocVerb(w, PartSplitVerb, "sub/doc.md", dir); r.Exit != 2 || !strings.Contains(errb, "cannot create "+dir+"/sections") || partDocExists(w, "x5") {
				t.Errorf("through a directory with no search, %s: %d %s", dir, r.Exit, errb)
			}
		}
		if r, out, errb := partDocVerb(w, PartMapVerb, "noperm/../sub/doc.md"); r.Exit != 2 || out != "" || !strings.Contains(errb, "no document at noperm/../sub/doc.md") {
			t.Errorf("map through a directory with no search: %d %q %s", r.Exit, out, errb)
		}
	}

	s, _ := partSubjWorld(t, "two")
	r, out, errb = partDocVerb(s, PartSubjectSplitVerb, "3", "none/../rep")
	if r.Exit != 0 || !strings.Contains(out, " into "+s.Root+"/rep (") || !partDocExists(s, "rep/.subject") || partDocExists(s, "none") {
		t.Errorf("subject split: %d %q %s", r.Exit, out, errb)
	}
}

// A path a manifest holds, or a caller gives, is opened as the system opens it and never cleaned as text
// first: a ".." after a link leads where the link leads, and there is none to take out of a file.
func TestPartRecordedPathsAsTheSystemOpens(t *testing.T) {
	// The document a split's manifest names (must-not 7).
	w, _ := basetest.World(t)
	partDocLinked(t, w)
	if r, _, errb := partDocVerb(w, PartSplitVerb, "sub/doc.md", "rep"); r.Exit != 0 {
		t.Fatalf("split: %d %s", r.Exit, errb)
	}
	root, err := filepath.EvalSymlinks(w.Root)
	if err != nil {
		t.Fatal(err)
	}
	man := w.Root + "/rep/sections/.manifest"
	text := partDocText(t, man)
	named := func(doc string) {
		t.Helper()
		moved := strings.Replace(text, root+"/sub/doc.md", doc, 1)
		if moved == text {
			t.Fatalf("the manifest does not name %s/sub/doc.md:\n%s", root, text)
		}
		partDocWrite(t, man, moved)
	}
	twin := partDocText(t, w.Root+"/doc.md")
	named(root + "/ln/../doc.md")
	if a, err := PartAssemble(w, "rep", true); err != nil || a.Word != "ASSEMBLED" {
		t.Errorf("assemble through the link: %v %v", a, err)
	}
	if partDocText(t, w.Root+"/doc.md") != twin {
		t.Error("the document the text names was written")
	}
	named(root + "/sub/doc.md/../doc.md")
	if _, err := PartAssemble(w, "rep", true); err == nil || !strings.Contains(err.Error(), "/sub/doc.md/../doc.md is gone") {
		t.Errorf("a document named through a file: %v", err)
	}

	// A file a subject manifest names (must-not 11).
	s, commit := partSubjWorld(t, "two")
	if r, _, errb := partDocVerb(s, PartSubjectMapVerb, "3", "--base", commit); r.Exit != 0 {
		t.Fatalf("subject map: %d %s", r.Exit, errb)
	}
	listed := partDocText(t, s.Root+"/"+record.OutputName+"/planning-artifacts/s3/"+partSubjManifestName)
	other := strings.Replace(listed, "/prd.md", "/prd.md/../prd.md", 1)
	if other == listed {
		t.Fatalf("the subject manifest names no prd.md:\n%s", listed)
	}
	partDocWrite(t, s.Root+"/m2", other)
	if r, out, errb := partDocVerb(s, PartSubjectMapVerb, "3", "--manifest", "m2"); r.Exit != 2 || out != "" || !strings.Contains(errb, "/prd.md/../prd.md, which is not a file under") {
		t.Errorf("a subject file named through a file: %d %q %s", r.Exit, out, errb)
	}

	// A state directory whose last name is "..", outside any repository: placed whole, as making it would.
	d, _ := basetest.World(t)
	out2 := t.TempDir()
	if out2, err = filepath.EvalSymlinks(out2); err != nil {
		t.Fatal(err)
	}
	r, out, errb := partDocVerb(d, PartDirVerb, out2+"/missing/../planning-artifacts/s1/a.md", "1")
	if want := out2 + "/planning-artifacts/s1/shards/a-p1\n"; r.Exit != 0 || out != want || partDocExists(d, out2+"/missing") {
		t.Errorf("a state directory named with dots: %d %q %s", r.Exit, out, errb)
	}

	// A pass directory's artifact that no path reaches is recorded unread, though the text names a directory.
	plan := d.Root + "/" + record.OutputName + "/planning-artifacts/s3"
	partDocWrite(t, plan+"/prd.md", partDocThree)
	partDocWrite(t, plan+"/epics/one.md", "x")
	r, out, errb = partDocVerb(d, PartDirVerb, plan+"/prd.md/../epics", "1")
	if r.Exit != 0 {
		t.Fatalf("pass directory: %d %s", r.Exit, errb)
	}
	if m := partDirMapOf(t, d, strings.TrimSuffix(out, "\n")); m.Answer != record.PartMapUnread {
		t.Errorf("its map: %+v", m)
	}
	// The same through a directory that does not exist: the text names a directory, the path reaches nothing.
	partDocWrite(t, plan+"/stories/one.md", "x")
	r, out, errb = partDocVerb(d, PartDirVerb, plan+"/missing/../stories", "1")
	if r.Exit != 0 {
		t.Fatalf("pass directory through a missing directory: %d %s", r.Exit, errb)
	}
	if !partDocExists(d, strings.TrimSuffix(out, "\n")+"/"+record.PartMapName) {
		t.Errorf("no map record in %s", out)
	} else if m := partDirMapOf(t, d, strings.TrimSuffix(out, "\n")); m.Answer != record.PartMapUnread {
		t.Errorf("its map through a missing directory: %+v", m)
	}
}

// Every file call on a file a subject manifest names takes the file the system opens (must-not 11): the
// names here lead to the real file only through a link, and to nothing as text.
func TestPartSubjectManifestThroughLink(t *testing.T) {
	// The map from a manifest alone: the root search, the listed check and the read.
	s, commit := partSubjWorld(t, "two")
	if r, _, errb := partDocVerb(s, PartSubjectMapVerb, "3", "--base", commit); r.Exit != 0 {
		t.Fatalf("subject map: %d %s", r.Exit, errb)
	}
	out := s.Root + "/" + record.OutputName
	manifest := out + "/planning-artifacts/s3/" + partSubjManifestName
	_, plain, _ := partDocVerb(s, PartSubjectMapVerb, "3", "--manifest", manifest)
	if err := os.MkdirAll(out+"/specs/s3/kernel/sub", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../specs/s3/kernel/sub", out+"/planning-artifacts/lnk"); err != nil {
		t.Fatal(err)
	}
	spec, linked := record.OutputName+"/specs/s3/kernel/SPEC.md", record.OutputName+"/planning-artifacts/lnk/../SPEC.md"
	listed := partDocText(t, manifest)
	if !strings.Contains(listed, "file: SPEC "+spec+"\n") || !strings.Contains(plain, "\t"+spec+"\t") {
		t.Fatalf("the manifest or its map does not name %s:\n%s%s", spec, listed, plain)
	}
	partDocWrite(t, s.Root+"/m2", strings.Replace(listed, spec, linked, 1))
	if r, got, errb := partDocVerb(s, PartSubjectMapVerb, "3", "--manifest", "m2"); r.Exit != 0 || got != strings.ReplaceAll(plain, spec, linked) {
		t.Errorf("map through the link: %d %s\n%s", r.Exit, errb, got)
	}

	// The split of a recorded subject: the pre-repair copy and the check that nothing moved.
	f, _ := partSubjWorld(t, "four")
	out = f.Root + "/" + record.OutputName
	manifest = out + "/planning-artifacts/s3/" + partSubjManifestName
	if err := os.Symlink("../../planning-artifacts/s3", out+"/specs/s3/lnk"); err != nil {
		t.Fatal(err)
	}
	brief, linked := record.OutputName+"/planning-artifacts/product-brief.md", record.OutputName+"/specs/s3/lnk/../product-brief.md"
	listed = partDocText(t, manifest)
	if !strings.Contains(listed, "file: product-brief "+brief+"\n") {
		t.Fatalf("the manifest does not name %s:\n%s", brief, listed)
	}
	partDocWrite(t, manifest, strings.Replace(listed, brief, linked, 1))
	r, got, errb := partDocVerb(f, PartSubjectSplitVerb, "3", "rep")
	if r.Exit != 0 || got == "" {
		t.Fatalf("split through the link: %d %s", r.Exit, errb)
	}
	if kept := partDocText(t, f.Root+"/rep/.before/product-brief"); kept != partDocText(t, out+"/planning-artifacts/product-brief.md") {
		t.Errorf("the pre-repair copy is %q", kept)
	}
}
