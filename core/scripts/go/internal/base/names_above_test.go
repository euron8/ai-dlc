package base

import (
	"errors"
	"testing"
)

// aboveAsked counts what is asked of the file system under NamesAbove, and lists nothing.
type aboveAsked struct {
	osFS
	n *int
}

func (f aboveAsked) namesUntil(dir, name string) ([]string, bool, error) {
	*f.n++
	return nil, false, errors.New("asked")
}

func TestNamesAbove(t *testing.T) {
	n := 0
	fsys := NamesAbove(aboveAsked{osFS{root: "/t/run/TestA/001/proj"}, &n}, []string{"/t/run/TestA/001", "/t/run/share/7", "/t/run/TestA/001/in/other"})
	for _, tc := range []struct {
		what, dir, name string
		asked           bool
	}{
		{"the root of the disk", "/", "t", false},
		{"a directory on the way", "/t", "run", false},
		{"the way to the first", "/t/run", "TestA", false},
		{"the way to the second", "/t/run", "share", false},
		{"the last name down", "/t/run/TestA", "001", false},
		{"the root of the disk, another name", "/", "u", true},
		{"the name in other letters", "/t/run", "testa", true},
		{"a name that begins with the next one", "/t/run/TestA", "0010", true},
		{"a name the next one begins with", "/t/run/TestA", "00", true},
		{"another test's directory", "/t/run", "TestB", true},
		{"a directory whose name begins with one on the way", "/t/ru", "n", true},
		{"the test's own directory", "/t/run/TestA/001", "proj", true},
		{"the test's own directory, on the way to another of its own", "/t/run/TestA/001", "in", true},
		{"below it, on the way to another of its own", "/t/run/TestA/001/in", "other", true},
		{"a relative directory", "t", "run", true},
		{"no directory", "", "t", true},
	} {
		n = 0
		_, found, err := namesUntil(fsys, tc.dir, tc.name)
		if (n > 0) != tc.asked || found == tc.asked || (err != nil) != tc.asked {
			t.Errorf("%s: asked %d, found %v, %v; want asked %v", tc.what, n, found, err, tc.asked)
		}
	}
	if root, seeking := fsys.(projectFS).project(); root != "/t/run/TestA/001/proj" || seeking {
		t.Errorf("the project: %q %v", root, seeking)
	}
	if root, _ := FSOver(plainOver{fsys}, fsys).(projectFS).project(); root != "/t/run/TestA/001/proj" {
		t.Errorf("the project through FSOver: %q", root)
	}
}
