package base

import (
	"errors"
	"os"
	"testing"
)

// askedNames counts what is asked of it about a name in a directory, and refuses the name bad while that is set.
type askedNames struct {
	osFS
	asked map[string]int
	bad   string
}

func (f *askedNames) namesUntil(dir, name string) ([]string, bool, error) {
	f.asked[name]++
	if name == f.bad {
		return nil, false, errors.New("refused by the test")
	}
	return f.osFS.namesUntil(dir, name)
}

func TestNamesKept(t *testing.T) {
	root, _ := namesTree(t)
	for _, d := range []string{"/Heron/Teal", "/Snipe/Teal"} {
		if err := os.MkdirAll(root+d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("Heron", root+"/Way"); err != nil {
		t.Fatal(err)
	}
	under := &askedNames{osFS: osFS{cwd: root, root: root}, asked: map[string]int{}}
	kept := NamesKept(under)
	is := func(what, path, want string) {
		t.Helper()
		if got, err := PhysicalPath(kept, root, path); err != nil || got != want {
			t.Errorf("%s: %q, %v; want %q", what, got, err, want)
		}
	}
	times := func(what, name string, want int) {
		t.Helper()
		if under.asked[name] != want {
			t.Errorf("%s: asked %d times, want %d", what, under.asked[name], want)
		}
	}

	// An error is not kept: the next question is asked, and answered.
	under.bad = "Heron"
	if got, err := PhysicalPath(kept, root, root+"/Heron"); err == nil {
		t.Errorf("a directory that cannot be read: %q, want an error", got)
	}
	under.bad, under.asked = "", map[string]int{}

	is("the first time", "Heron/Teal", root+"/Heron/Teal")
	is("the second time", "Heron/Teal", root+"/Heron/Teal")
	times("a name its directory lists", "Heron", 1)
	is("the same name in another directory", "Snipe/Teal", root+"/Snipe/Teal")
	times("one name in two directories", "Teal", 2)

	// A name the directory does not list is asked of it each time.
	if other := otherName(t, root, "Heron"); other != "" {
		is("another name of it", other, root+"/Heron")
		is("another name of it, again", other, root+"/Heron")
		times("a name its directory does not list", other, 2)
	} else {
		t.Log("this disk opens an entry by its stored name alone: a name that is not listed has no row here")
	}

	// What changes in the middle of the call is seen: a link that leads elsewhere, a name that is gone.
	is("a link", "Way/Teal", root+"/Heron/Teal")
	if os.Remove(root+"/Way") != nil || os.Symlink("Snipe", root+"/Way") != nil {
		t.Fatal("the link could not be changed")
	}
	is("the link, changed", "Way/Teal", root+"/Snipe/Teal")
	if err := os.RemoveAll(root + "/Heron"); err != nil {
		t.Fatal(err)
	}
	if got, err := PhysicalPath(kept, root, "Heron/Teal"); err == nil {
		t.Errorf("a directory that is gone: %q, want an error", got)
	}
}

// Laid over a file system that was made for a project, it knows the project.
func TestNamesKeptKeepsTheProject(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("the superuser lists every directory: no listing can be closed to this test")
	}
	top, _ := namesTree(t)
	proj := top + "/Above/Proj"
	if err := os.MkdirAll(proj+"/Closed/Inner", 0o755); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{proj + "/Closed", top + "/Above"} {
		if err := os.Chmod(d, 0o111); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(d, 0o755) })
	}
	kept := NamesKept(osFS{cwd: proj, root: proj})
	for range 2 {
		if got, err := PhysicalPath(kept, proj, proj); err != nil || got != proj {
			t.Errorf("above the project: %q, %v", got, err)
		}
		if got, err := PhysicalPath(kept, proj, proj+"/Closed/Inner"); err == nil {
			t.Errorf("through a directory of the project that may not be listed: %q, want an error", got)
		}
	}
}
