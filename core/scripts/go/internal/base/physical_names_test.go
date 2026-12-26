package base

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// namesTree is a directory of this test's own, with no link in its path, and the file system a verb is
// handed for a project rooted there.
func namesTree(t *testing.T) (root string, fsys FS) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return root, osFS{cwd: root, root: root}
}

// otherName is a name that is not the stored name and opens, in dir, what the stored name opens there:
// the first such among the candidates tried. "" when this disk has none of them.
func otherName(t *testing.T, dir, stored string) string {
	t.Helper()
	want, err := os.Lstat(dir + "/" + stored)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(stored); i++ {
		for bit := 0; bit < 8; bit++ {
			b := []byte(stored)
			if b[i] ^= 1 << bit; b[i] == '/' || b[i] == 0 {
				continue
			}
			if st, err := os.Lstat(dir + "/" + string(b)); err == nil && os.SameFile(want, st) {
				return string(b)
			}
		}
	}
	return ""
}

// otherPath is rel, a path of stored names under root, with every name replaced by another name of it.
// ok is false when this disk has no other name for one of them.
func otherPath(t *testing.T, root, rel string) (other string, ok bool) {
	t.Helper()
	at := root
	for _, name := range strings.Split(strings.Trim(rel, "/"), "/") {
		o := otherName(t, at, name)
		if o == "" {
			return "", false
		}
		other += "/" + o
		at += "/" + name
	}
	return other, true
}

const storedAlone = "on this disk a name opens by its stored name alone, so no other name can be asked for: "

// The three resolvers, each asked for the same path.
var namesResolvers = []struct {
	label string
	f     func(FS, string, string) (string, error)
}{
	{"PhysicalPath", PhysicalPath},
	{"PhysicalNew", PhysicalNew},
	{"PhysicalFile", PhysicalFile},
}

// newOfFile says that a row asks PhysicalNew for a file: it resolves directories, and the row is not its.
func newOfFile(label, p string) bool {
	st, err := os.Stat(p)
	return label == "PhysicalNew" && err == nil && !st.IsDir()
}

// On every disk: a name asked for by its stored name comes back unchanged, and a name that is not there
// is kept as given.
func TestPhysicalNamesAsHeld(t *testing.T) {
	root, fsys := namesTree(t)
	os.MkdirAll(root+"/Kestrel/Marlow.Dir", 0o755)
	os.WriteFile(root+"/Kestrel/Marlow.Dir/Finch.Txt", []byte("x"), 0o644)
	for _, r := range namesResolvers {
		for _, p := range []string{"/Kestrel", "/Kestrel/Marlow.Dir", "/Kestrel/Marlow.Dir/Finch.Txt"} {
			if newOfFile(r.label, root+p) {
				continue
			}
			if got, err := r.f(fsys, root, root+p); err != nil || got != root+p {
				t.Errorf("%s of %s, asked for by its stored name: %q, %v", r.label, p, got, err)
			}
		}
		// A last name that is not there: as given.
		for _, p := range []string{"/Kestrel/Marlow.Dir/Wren.Txt", "/Kestrel/Osprey"} {
			if got, err := r.f(fsys, root, root+p); err != nil || got != root+p {
				t.Errorf("%s of %s, which is not there: %q, %v", r.label, p, got, err)
			}
		}
	}
	// Directories that are not there, under one that is: PhysicalNew and PhysicalFile keep them as given.
	for _, r := range namesResolvers[1:] {
		p := "/Kestrel/Not.There/Nor.This/Leaf"
		if got, err := r.f(fsys, root, root+p); err != nil || got != root+p {
			t.Errorf("%s of %s: %q, %v", r.label, p, got, err)
		}
	}
}

// A name that is there comes back as its stored name, whatever name it was asked for by.
func TestPhysicalNamesStored(t *testing.T) {
	root, fsys := namesTree(t)
	os.MkdirAll(root+"/Kestrel/Marlow.Dir", 0o755)
	os.WriteFile(root+"/Kestrel/Marlow.Dir/Finch.Txt", []byte("x"), 0o644)
	held := root + "/Kestrel/Marlow.Dir/Finch.Txt"
	whole, ok := otherPath(t, root, "/Kestrel/Marlow.Dir/Finch.Txt")
	if !ok {
		t.Skip(storedAlone + "that every stored name resolves to itself is checked by TestPhysicalNamesAsHeld")
	}
	dirs, _ := otherPath(t, root, "/Kestrel/Marlow.Dir")
	top, _ := otherPath(t, root, "/Kestrel")
	if err := os.Symlink(strings.TrimPrefix(dirs, "/"), root+"/Way.In"); err != nil { // its text holds no stored name
		t.Fatal(err)
	}
	way := otherName(t, root, "Way.In")
	file := whole[strings.LastIndex(whole, "/"):]
	for _, r := range namesResolvers {
		for _, p := range []string{
			whole,
			dirs + "/Finch.Txt",
			"/Kestrel/Marlow.Dir" + file,
			top + "/./Marlow.Dir/.." + dirs[strings.LastIndex(dirs, "/"):] + file,
			"/" + way + file, // through the link, itself asked for by another name
		} {
			if newOfFile(r.label, root+p) {
				continue
			}
			if got, err := r.f(fsys, root, root+p); err != nil || got != held {
				t.Errorf("%s of %s: %q, %v; want %q", r.label, p, got, err, held)
			}
		}
		// The part that is there as stored, the part that is not as given.
		want := root + "/Kestrel/Marlow.Dir/Not.There"
		if got, err := r.f(fsys, root, root+dirs+"/Not.There"); err != nil || got != want {
			t.Errorf("%s of a name that is not there under two that are: %q, %v; want %q", r.label, got, err, want)
		}
	}
	want := root + "/Kestrel/Not/There/Leaf"
	for _, r := range namesResolvers[1:] {
		if got, err := r.f(fsys, root, root+top+"/Not/There/Leaf"); err != nil || got != want {
			t.Errorf("%s of directories that are not there: %q, %v; want %q", r.label, got, err, want)
		}
	}
	// A relative path is taken against cwd, and cwd's own names come back as stored too.
	rel := strings.TrimPrefix(dirs[strings.LastIndex(dirs, "/"):]+file, "/")
	if got, err := PhysicalPath(fsys, root+top, rel); err != nil || got != held {
		t.Errorf("a relative path against a cwd that is not made of stored names: %q, %v; want %q", got, err, held)
	}
}

// A name holds any byte but a slash and a NUL. A tab and a line end are bytes of it like any other; bytes
// that are no UTF-8 name nothing, or what the system holds under them; a NUL is refused, never read as "not
// there" and never cut.
func TestPhysicalNamesOddBytes(t *testing.T) {
	root, fsys := namesTree(t)
	for _, name := range []string{"Plain", "A\tb", "A\nb", "A\u00a0b", " A ", "A\r"} {
		if err := os.WriteFile(root+"/"+name, []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(name, root+"/to "+name); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		p := root + "/" + e.Name()
		if got, err := PhysicalFile(fsys, root, p); err != nil || got != p {
			t.Errorf("PhysicalFile of %q: %q, %v", e.Name(), got, err)
		}
		want := root + "/" + strings.TrimPrefix(e.Name(), "to ")
		if stored, asked, err := PhysicalPathAsked(fsys, root, p); err != nil || stored != want || asked != want {
			t.Errorf("PhysicalPathAsked of %q: %q, %q, %v", e.Name(), stored, asked, err)
		}
	}
	for _, near := range []string{"A", "A b", "A\\tb", "A\x00b", "A\x00", "Plain\x00", "A\xffb", "\xff", "Plain\xc3"} {
		for _, r := range namesResolvers {
			got, err := r.f(fsys, root, root+"/"+near)
			if strings.Contains(near, "\x00") {
				if err == nil || NothingThere(err) {
					t.Errorf("%s of %q: %q, %v; a NUL is refused", r.label, near, got, err)
				}
			} else if err == nil && got != root+"/"+near {
				t.Errorf("%s of %q gives another name: %q", r.label, near, got)
			}
		}
	}
}

// PhysicalFile keeps a last name that is a link as the link, under its stored name.
func TestPhysicalFileLinkName(t *testing.T) {
	root, fsys := namesTree(t)
	os.WriteFile(root+"/Aim", []byte("x"), 0o644)
	os.Symlink("Aim", root+"/Heron.One")
	if got, err := PhysicalFile(fsys, root, root+"/Heron.One"); err != nil || got != root+"/Heron.One" {
		t.Errorf("a link asked for by its stored name: %q, %v", got, err)
	}
	os.Symlink("Gone", root+"/Heron.Gone") // a link that leads nowhere is still a name that is there
	if got, err := PhysicalFile(fsys, root, root+"/Heron.Gone"); err != nil || got != root+"/Heron.Gone" {
		t.Errorf("a link that leads nowhere, asked for by its stored name: %q, %v", got, err)
	}
	one, gone := otherName(t, root, "Heron.One"), otherName(t, root, "Heron.Gone")
	if one == "" || gone == "" {
		t.Skip(storedAlone + "checked only that a link asked for by its stored name comes back as itself")
	}
	if got, err := PhysicalFile(fsys, root, root+"/"+one); err != nil || got != root+"/Heron.One" {
		t.Errorf("a link asked for by another name: %q, %v", got, err)
	}
	if got, err := PhysicalFile(fsys, root, root+"/"+gone); err != nil || got != root+"/Heron.Gone" {
		t.Errorf("a link that leads nowhere, asked for by another name: %q, %v", got, err)
	}
	// Two links with one text: nothing tells which of them a name that is neither stored name means.
	os.Symlink("Aim", root+"/Heron.Two")
	two := otherName(t, root, "Heron.Two")
	got, err := PhysicalFile(fsys, root, root+"/"+two)
	if err == nil || errors.Is(err, fs.ErrNotExist) ||
		!strings.Contains(err.Error(), "Heron.One") || !strings.Contains(err.Error(), "Heron.Two") {
		t.Errorf("two links with one text, asked for by a name that is neither stored name: %q, %v", got, err)
	}
	if got, err := PhysicalFile(fsys, root, root+"/Heron.Two"); err != nil || got != root+"/Heron.Two" {
		t.Errorf("one of two links with one text, asked for by its stored name: %q, %v", got, err)
	}
	// A link with another text is not a candidate.
	os.Remove(root + "/Heron.Two")
	os.Symlink("./Aim", root+"/Heron.Two")
	if got, err := PhysicalFile(fsys, root, root+"/"+two); err != nil || got != root+"/Heron.Two" {
		t.Errorf("two links with two texts: %q, %v", got, err)
	}
}

// Two names of one directory that are one file: a name that is neither stored name is refused, and the
// refusal names both.
func TestPhysicalNamesTwoEntriesOneFile(t *testing.T) {
	root, fsys := namesTree(t)
	os.WriteFile(root+"/Plover.Name", []byte("x"), 0o644)
	if err := os.Link(root+"/Plover.Name", root+"/Dunlin.Name"); err != nil {
		t.Skipf("this disk makes no second name for a file (%v): nothing to check", err)
	}
	for _, r := range namesResolvers[:1] {
		for _, n := range []string{"/Plover.Name", "/Dunlin.Name"} {
			if got, err := r.f(fsys, root, root+n); err != nil || got != root+n {
				t.Errorf("%s of %s, asked for by its stored name: %q, %v", r.label, n, got, err)
			}
		}
	}
	// A link to the file is not a second name of it. (Made before any other name is looked for.)
	os.Symlink("Plover.Name", root+"/Link.Name")
	other := otherName(t, root, "Dunlin.Name")
	if other == "" {
		t.Skip(storedAlone + "checked only that each of the two names resolves to itself")
	}
	for _, f := range []func(FS, string, string) (string, error){PhysicalPath, PhysicalFile} {
		got, err := f(fsys, root, root+"/"+other)
		if err == nil || errors.Is(err, fs.ErrNotExist) ||
			!strings.Contains(err.Error(), "Plover.Name") || !strings.Contains(err.Error(), "Dunlin.Name") ||
			strings.Contains(err.Error(), "Link.Name") {
			t.Errorf("a name that is neither stored name of two of one file: %q, %v", got, err)
		}
	}
	// With one stored name left beside the link, the other name is answered by it.
	os.Remove(root + "/Plover.Name")
	os.Remove(root + "/Link.Name")
	os.Symlink("Dunlin.Name", root+"/Link.Name")
	if got, err := PhysicalPath(fsys, root, root+"/"+other); err != nil || got != root+"/Dunlin.Name" {
		t.Errorf("a file beside a link to it: %q, %v", got, err)
	}
}

// PhysicalPathHeld says whether the answer is made of names as they were asked for.
func TestPhysicalPathHeld(t *testing.T) {
	root, fsys := namesTree(t)
	os.MkdirAll(root+"/Kestrel/Marlow.Dir", 0o755)
	os.Symlink("Kestrel/Marlow.Dir", root+"/Way.In")
	for _, p := range []string{"/Kestrel/Marlow.Dir", "/Way.In", "/Kestrel/./Marlow.Dir/../Marlow.Dir", "/Kestrel/Not.There"} {
		got, held, err := PhysicalPathHeld(fsys, root, root+p)
		if err != nil || !held {
			t.Errorf("%s, asked for by stored names: %q, held %v, %v", p, got, held, err)
		}
	}
	dirs, ok := otherPath(t, root, "/Kestrel/Marlow.Dir")
	if !ok {
		t.Skip(storedAlone + "checked only that a path of stored names is held")
	}
	top, _ := otherPath(t, root, "/Kestrel")
	last := dirs[strings.LastIndex(dirs, "/"):]
	os.Symlink(strings.TrimPrefix(dirs, "/"), root+"/Way.Two") // a link whose text holds no stored name
	want := root + "/Kestrel/Marlow.Dir"
	for _, p := range []string{top + "/Marlow.Dir", "/Kestrel" + last, "/Way.Two", top + "/Marlow.Dir/../Marlow.Dir", top + "/../Kestrel/Marlow.Dir"} { // the last: only a name stepped back out of
		got, held, err := PhysicalPathHeld(fsys, root, root+p)
		if err != nil || held || got != want {
			t.Errorf("%s, asked for by another name: %q, held %v, %v", p, got, held, err)
		}
	}
	os.Symlink(root+dirs, root+"/Way.Whole") // a link whose text starts at the top
	// The path as asked: the names given, and the names in a link's text where one was passed.
	for p, as := range map[string]string{top + "/Marlow.Dir": top + "/Marlow.Dir", "/Way.Two": dirs, "/Way.Two/..": top, "/Way.Whole": dirs} {
		if _, asked, err := PhysicalPathAsked(fsys, root, root+p); err != nil || asked != root+as {
			t.Errorf("%s as asked: %q, %v; want %q", p, asked, err, root+as)
		}
	}
	// A name that is not there has no stored name to differ from; the ones above it still count.
	if got, held, err := PhysicalPathHeld(fsys, root, root+"/Kestrel/Not.There"); err != nil || !held {
		t.Errorf("a name that is not there: %q, held %v, %v", got, held, err)
	}
	if got, held, err := PhysicalPathHeld(fsys, root, root+top+"/Not.There"); err != nil || held {
		t.Errorf("a name that is not there under one asked for by another name: %q, held %v, %v", got, held, err)
	}
}

// A directory that may be entered but not listed does not say how it holds a name. Inside the project that
// is refused; above it, or beside it, the name is kept as given.
func TestPhysicalNamesClosedListing(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("the superuser lists every directory: no listing can be closed to this test")
	}
	top, _ := namesTree(t)
	proj := top + "/Above/Proj"
	os.MkdirAll(proj+"/Closed/Inner", 0o755)
	os.WriteFile(proj+"/Closed/Inner/File", []byte("x"), 0o644)
	os.MkdirAll(top+"/Beside/Inner", 0o755)
	closeDir := func(d string) {
		if err := os.Chmod(d, 0o111); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(d, 0o755) })
	}
	inProject := osFS{cwd: proj, root: proj}
	unrooted := OSFS(proj)
	searching := osFS{cwd: proj, seeking: true}

	closeDir(proj + "/Closed")
	for _, r := range namesResolvers {
		for _, p := range []string{"/Closed/Inner", "/Closed/Inner/File", "/Closed/Inner/Not.There"} {
			got, err := r.f(inProject, proj, proj+p)
			if err == nil || errors.Is(err, fs.ErrNotExist) {
				t.Errorf("%s of %s, under a directory of the project that cannot be listed: %q, %v", r.label, p, got, err)
			}
		}
		// Not one of the names it holds is asked for: nothing is refused.
		if got, err := r.f(inProject, proj, proj+"/Closed"); err != nil || got != proj+"/Closed" {
			t.Errorf("%s of the directory itself: %q, %v", r.label, got, err)
		}
	}
	os.Chmod(proj+"/Closed", 0o755)

	// The root itself closed: its own names are refused too.
	closeDir(proj)
	if got, err := PhysicalPath(inProject, proj, proj+"/Closed"); err == nil || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a name of a project root that cannot be listed: %q, %v", got, err)
	}
	os.Chmod(proj, 0o755)

	// Above the project, and beside it: kept as given, and what lies below is still resolved.
	closeDir(top + "/Above")
	closeDir(top + "/Beside")
	for _, r := range namesResolvers {
		for _, p := range []string{"/Above/Proj/Closed/Inner/File", "/Beside/Inner"} {
			if newOfFile(r.label, top+p) {
				continue
			}
			if got, err := r.f(inProject, proj, top+p); err != nil || got != top+p {
				t.Errorf("%s of %s, through a directory outside the project that cannot be listed: %q, %v", r.label, p, got, err)
			}
		}
	}
	// A file system that was told of no project refuses; the one a root is still being looked for with
	// does not.
	if got, err := PhysicalPath(unrooted, proj, top+"/Above/Proj"); err == nil || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file system told of no project, a directory that cannot be listed: %q, %v", got, err)
	}
	if got, err := PhysicalPath(searching, proj, top+"/Above/Proj"); err != nil || got != top+"/Above/Proj" {
		t.Errorf("the file system a root is looked for with: %q, %v", got, err)
	}
	// PhysicalNew never reads the refusal as a directory that is not there.
	os.Chmod(top+"/Above", 0o755)
	closeDir(proj + "/Closed")
	if got, err := PhysicalNew(inProject, proj, proj+"/Closed/Inner/Not/There"); err == nil {
		t.Errorf("PhysicalNew under a directory of the project that cannot be listed: %q", got)
	}
}

// A root the environment names with a ".." keeps its names as they were asked for, as one with no ".."
// does: the step back is taken, and nothing else of the path is rewritten.
func TestClimbedKeepsNamesAsAsked(t *testing.T) {
	root, fsys := namesTree(t)
	os.MkdirAll(root+"/Kestrel/Marlow.Dir", 0o755)
	if got, ok := climbed(fsys, root, root+"/Kestrel/Marlow.Dir/.."); !ok || got != root+"/Kestrel" {
		t.Errorf("a root with a step back, by stored names: %q, %v", got, ok)
	}
	top, ok := otherPath(t, root, "/Kestrel")
	if !ok {
		t.Skip(storedAlone + "checked only a root named by its stored names")
	}
	if got, ok := climbed(fsys, root, root+top+"/Marlow.Dir/.."); !ok || got != root+top {
		t.Errorf("a root with a step back, asked for by another name: %q, %v; want %q", got, ok, root+top)
	}
	if got, ok := climbed(fsys, root, root+top); !ok || got != root+top {
		t.Errorf("a root with no step back, asked for by another name: %q, %v", got, ok)
	}
}

// A pattern through a directory that cannot be listed is refused: it is not read as matching nothing.
func TestGlobThroughClosedListing(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("the superuser lists every directory: nothing to check")
	}
	root, fsys := namesTree(t)
	os.MkdirAll(root+"/Closed/Inner", 0o755)
	os.WriteFile(root+"/Closed/Inner/Finch.Txt", []byte("x"), 0o644)
	pattern := root + "/Closed/Inner/../Inner/*.Txt"
	if got, err := fsys.Glob(pattern); err != nil || len(got) != 1 {
		t.Fatalf("while the directory can be listed: %q, %v", got, err)
	}
	if got, err := fsys.Glob(root + "/Closed/Gone/../Inner/*.Txt"); err != nil || len(got) != 0 {
		t.Errorf("through a directory that is not there: %q, %v", got, err)
	}
	os.Chmod(root+"/Closed", 0o111)
	t.Cleanup(func() { os.Chmod(root+"/Closed", 0o755) })
	if got, err := fsys.Glob(pattern); err == nil || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("through a directory that cannot be listed: %q, %v", got, err)
	}
}

// NothingThere: a name on the way that is not there, and a file where a directory was asked for. Every other
// refusal of the resolver is not that.
func TestNothingThere(t *testing.T) {
	root, fsys := namesTree(t)
	os.MkdirAll(root+"/Shut/In", 0o755)
	os.WriteFile(root+"/Finch.Txt", []byte("x"), 0o644)
	os.Symlink("Round", root+"/Round")
	row := func(name, p string, nothing bool) {
		t.Helper()
		_, err := PhysicalPath(fsys, root, p)
		if err == nil {
			t.Fatalf("%s: resolved", name)
		}
		if got := NothingThere(err); got != nothing {
			t.Errorf("%s: %v, want %v (%v)", name, got, nothing, err)
		}
	}
	row("a directory that is not there", "Gone/x", true)
	row("a name under a file", "Finch.Txt/x", true)
	row("a file named as a directory", "Finch.Txt/", true)
	row("a step out of a file", "Finch.Txt/../Shut", true)
	row("a link that leads round to itself", "Round/x", false)
	if NothingThere(nil) {
		t.Error("no error is not an error that says nothing is there")
	}
	if os.Getuid() == 0 {
		t.Skip("the superuser enters and lists every directory: the last two rows have no subject")
	}
	t.Cleanup(func() { os.Chmod(root+"/Shut", 0o755) })
	os.Chmod(root+"/Shut", 0)
	row("a directory that may not be entered", "Shut/In", false)
	os.Chmod(root+"/Shut", 0o111)
	row("a directory that cannot be listed", "Shut/In", false)
}

// A pattern with a ".." among its plain names matches nothing where nothing is there, and is refused where the
// directory it starts from cannot be resolved.
func TestGlobFromUnresolvedDirectory(t *testing.T) {
	root, fsys := namesTree(t)
	os.MkdirAll(root+"/Shut/In", 0o755)
	os.WriteFile(root+"/Shut/In/a.md", []byte("x"), 0o644)
	os.WriteFile(root+"/Finch.Txt", []byte("x"), 0o644)
	os.Symlink("Round", root+"/Round")
	for name, plain := range map[string]string{
		"a directory that is not there":     "/Gone/../Shut/In",
		"a step out of a file":              "/Finch.Txt/../Shut/In",
		"a link that leads round to itself": "/Round/../Shut/In",
	} {
		if got, err := fsys.Glob(root + plain + "/*.md"); err != nil || len(got) != 0 {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
	open := root + "/Shut/In/../In/*.md"
	if got, err := fsys.Glob(open); err != nil || len(got) != 1 {
		t.Fatalf("while the directory can be entered: %q, %v", got, err)
	}
	if os.Getuid() == 0 {
		t.Skip("the superuser enters every directory: the last row has no subject")
	}
	t.Cleanup(func() { os.Chmod(root+"/Shut", 0o755) })
	os.Chmod(root+"/Shut", 0)
	if got, err := fsys.Glob(open); err == nil {
		t.Errorf("through a directory that may not be entered: %q and no error", got)
	}
}

// A grammar file named under a file is read as missing, as one in a directory that is not there is.
func TestArtifactGrammarUnderAFile(t *testing.T) {
	root, fsys := namesTree(t)
	os.WriteFile(root+"/Finch.Txt", []byte("x"), 0o644)
	w := World{FS: fsys, Root: root, Cwd: root}
	for _, p := range []string{"Gone/grammar.md", "Finch.Txt/grammar.md"} {
		if _, err := readArtifactFiles(w, root, p); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
}

// PhysicalFile says the same of a file named as a directory as PhysicalPath does.
func TestPhysicalFileNothingThere(t *testing.T) {
	root, fsys := namesTree(t)
	os.WriteFile(root+"/Finch.Txt", []byte("x"), 0o644)
	os.Symlink("Round", root+"/Round")
	for p, nothing := range map[string]bool{"Finch.Txt/": true, "Gone/": true, "Round/": false} {
		if got, err := PhysicalFile(fsys, root, p); err == nil || NothingThere(err) != nothing {
			t.Errorf("%s: %q, %v, want nothing there: %v", p, got, err, nothing)
		}
	}
}

// A pattern is refused when a directory it must list, or a name it must look at, cannot be read: what it
// would have matched is not known. What is not there, a file on the way and a link that leads round to
// itself match nothing.
func TestGlobUnreadDirectory(t *testing.T) {
	root, fsys := namesTree(t)
	for _, d := range []string{"/Kestrel/One", "/Kestrel/Two"} {
		os.MkdirAll(root+d, 0o755)
		os.WriteFile(root+d+"/a.md", []byte("x"), 0o644)
	}
	os.WriteFile(root+"/Kestrel/Finch.Txt", []byte("x"), 0o644)
	os.Symlink("Round", root+"/Kestrel/Round")
	os.Symlink("nowhere", root+"/Kestrel/Lost")
	count := func(name, pattern string, want int) {
		t.Helper()
		if got, err := fsys.Glob(root + pattern); err != nil || len(got) != want {
			t.Errorf("%s: %q, %v, want %d", name, got, err, want)
		}
	}
	count("past a file, a lost link and a link round to itself", "/Kestrel/*/a.md", 2)
	count("a directory that is not there", "/Gone/*.md", 0)
	count("a file on the way", "/Kestrel/Finch.Txt/*.md", 0)
	count("a link round to itself on the way", "/Kestrel/Round/*.md", 0)
	count("a plain name that is there", "/Kestrel/One/a.md", 1)
	count("a plain name that is not", "/Kestrel/One/b.md", 0)
	count("a plain name under a file", "/Kestrel/Finch.Txt/b.md", 0)
	count("a plain name under a link round to itself", "/Kestrel/Round/b.md", 0)
	count("directories only", "/Kestrel/*/", 2)
	if os.Getuid() == 0 {
		t.Skip("the superuser reads every directory: the rows below have no subject")
	}
	shut := func(name, dir string, mode os.FileMode, pattern string, want int) {
		t.Helper()
		os.Chmod(root+dir, mode)
		defer os.Chmod(root+dir, 0o755)
		got, err := fsys.Glob(root + pattern)
		if refused := want < 0; refused != (err != nil) || !refused && len(got) != want {
			t.Errorf("%s: %q, %v, want %d (below 0: an error)", name, got, err, want)
		}
	}
	const all, none, enter, list = 0o755, 0, 0o111, 0o444
	shut("the directory of the last name", "/Kestrel/One", enter, "/Kestrel/One/*.md", -1)
	shut("the same, not to be entered either", "/Kestrel/One", none, "/Kestrel/One/*.md", -1)
	shut("one of several a pattern leads to", "/Kestrel/Two", enter, "/Kestrel/*/a.md", -1)
	shut("a directory above", "/Kestrel", enter, "/Kestrel/*/a.md", -1)
	shut("one that is only passed through by a plain name", "/Kestrel", enter, "/Kestrel/One/*.md", 1)
	shut("one the pattern does not lead to", "/Kestrel/Two", none, "/Kestrel/One/*.md", 1)
	shut("names that are listed and cannot be entered", "/Kestrel", list, "/Kestrel/*/a.md", -1)
	shut("directories only, where that cannot be told", "/Kestrel", list, "/Kestrel/*/", -1)
	shut("a last dot, where that cannot be told", "/Kestrel", list, "/Kestrel/*/.", -1)
	shut("a plain name in a directory that may not be entered", "/Kestrel/One", none, "/Kestrel/One/a.md", -1)
	shut("a plain name in one that cannot be listed", "/Kestrel/One", enter, "/Kestrel/One/a.md", 1)
	shut("and with everything readable", "/Kestrel/Two", all, "/Kestrel/*/a.md", 2)
}

// A directory is read as far as the name asked for. An error before that name is an error; one after it is
// not met. A name that is not listed is told only from the whole directory.
func TestReadUntilName(t *testing.T) {
	broken := errors.New("the disk cannot be read")
	for _, c := range []struct {
		label  string
		pieces [][]string
		end    error
		found  bool
		names  string
		err    error
		reads  int
	}{
		{"in the first piece, with an error after it", [][]string{{"Wren", "Finch"}, {"Heron"}}, broken, true, "", nil, 1},
		{"in the last piece", [][]string{{"Wren"}, {"Finch"}}, io.EOF, true, "", nil, 2},
		{"an error before it", [][]string{{"Wren"}, {"Heron"}}, broken, false, "", broken, 3},
		{"not listed", [][]string{{"Wren"}, {"Heron"}}, io.EOF, false, "Heron Wren", nil, 3},
		{"an empty directory", nil, io.EOF, false, "", nil, 1},
	} {
		reads := 0
		names, found, err := readUntil(func(int) ([]string, error) {
			reads++
			if reads > len(c.pieces) {
				return nil, c.end
			}
			return c.pieces[reads-1], nil
		}, "Finch")
		if found != c.found || strings.Join(names, " ") != c.names || err != c.err || reads != c.reads {
			t.Errorf("%s: %q, found %v, %v, %d reads", c.label, names, found, err, reads)
		}
	}
	// A piece that comes with the error is read before the error is.
	for name, want := range map[string]bool{"Finch": true, "Heron": false} {
		_, found, err := readUntil(func(int) ([]string, error) { return []string{"Finch"}, broken }, name)
		if found != want || (err == nil) != want {
			t.Errorf("%s in a piece that comes with an error: found %v, %v", name, found, err)
		}
	}
}

// The system's directory of more names than one piece holds: each name is found, and one that is not there
// is told from the whole of it.
func TestNamesUntilManyNames(t *testing.T) {
	root, fsys := namesTree(t)
	const many = 700
	for i := 0; i < many; i++ {
		if err := os.WriteFile(fmt.Sprintf("%s/n%03d", root, i), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < many; i += 50 {
		if _, found, err := namesUntil(fsys, root, fmt.Sprintf("n%03d", i)); err != nil || !found {
			t.Errorf("n%03d: found %v, %v", i, found, err)
		}
	}
	if names, found, err := namesUntil(fsys, root, "n"); err != nil || found || len(names) != many || !sort.StringsAreSorted(names) {
		t.Errorf("a name that is not there: %d names, found %v, %v", len(names), found, err)
	}
}

// statFails is a file system that cannot say what is at one path.
type statFails struct {
	FS
	at  string
	err error
}

func (f statFails) Stat(p string) (Info, error) {
	if p == f.at {
		return Info{}, f.err
	}
	return f.FS.Stat(p)
}

// A path named with a trailing slash is a directory's: where the system cannot say what is there, that is the
// answer. A directory that is gone by the time it is asked for is passed over, as it was before.
func TestPhysicalPathNamedAsDirectory(t *testing.T) {
	top, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := top + "/Notes"
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	denied := &fs.PathError{Op: "stat", Path: dir, Err: fs.ErrPermission}
	for _, c := range []struct {
		name, ask string
		stat      error
		want      error
	}{
		{"what is there cannot be told", dir + "/", denied, fs.ErrPermission},
		{"near miss: the same without the slash", dir, denied, nil},
		{"near miss: a directory is there", dir + "/", nil, nil},
		{"near miss: gone when it is asked for", dir + "/", fs.ErrNotExist, nil},
	} {
		fsys := OSFS(top)
		if c.stat != nil {
			fsys = statFails{FS: fsys, at: dir, err: c.stat}
		}
		got, err := PhysicalPath(fsys, top, c.ask)
		if !errors.Is(err, c.want) || (c.want == nil && (err != nil || got != dir)) {
			t.Errorf("%s: %q %v, want error %v", c.name, got, err, c.want)
		}
	}
}
