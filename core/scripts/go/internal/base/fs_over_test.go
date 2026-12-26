package base

import (
	"errors"
	"os"
	"reflect"
	"testing"
)

// plainOver hands every method on and has no other: what a wrapper written outside this package is.
type plainOver struct{ FS }

func TestFSOverKeepsTheProject(t *testing.T) {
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
	above, inside := proj, proj+"/Closed/Inner"
	for _, tc := range []struct {
		name   string
		fsys   FS
		path   string
		refuse bool
	}{
		{"made for the project, above it", osFS{cwd: proj, root: proj}, above, false},
		{"made for the project, inside it", osFS{cwd: proj, root: proj}, inside, true},
		{"told of no project", OSFS(proj), above, true},
		{"a root is still looked for", osFS{cwd: proj, seeking: true}, above, false},
		{"one that answers neither question", plainOver{osFS{cwd: proj, root: proj}}, above, true},
	} {
		if _, err := PhysicalPath(tc.fsys, proj, tc.path); (err != nil) != tc.refuse {
			t.Errorf("%s: %v", tc.name, err)
		}
		if got, err := PhysicalPath(FSOver(plainOver{tc.fsys}, tc.fsys), proj, tc.path); (err != nil) != tc.refuse || err == nil && got != tc.path {
			t.Errorf("%s, with a wrapper laid over it: %q, %v", tc.name, got, err)
		}
		// The wrapper alone is told of no project: it refuses every one of them.
		if got, err := PhysicalPath(plainOver{tc.fsys}, proj, tc.path); err == nil {
			t.Errorf("%s, a wrapper alone: %q", tc.name, got)
		}
	}
}

// deafFS answers every method with its own error.
type deafFS struct{ err error }

func (f deafFS) ReadFile(string) ([]byte, error)        { return nil, f.err }
func (f deafFS) ReadTail(string, int64) ([]byte, error) { return nil, f.err }
func (f deafFS) Stat(string) (Info, error)              { return Info{}, f.err }
func (f deafFS) Lstat(string) (Info, error)             { return Info{}, f.err }
func (f deafFS) Readlink(string) (string, error)        { return "", f.err }
func (f deafFS) ReadDir(string) ([]string, error)       { return nil, f.err }
func (f deafFS) Glob(string) ([]string, error)          { return nil, f.err }
func (f deafFS) WriteFile(string, []byte, uint32) error { return f.err }
func (f deafFS) Append(string, []byte, uint32) error    { return f.err }
func (f deafFS) Remove(string) error                    { return f.err }
func (f deafFS) Mkdir(string, uint32) error             { return f.err }
func (f deafFS) Rename(string, string) error            { return f.err }
func (f deafFS) SameFile(string, string) (bool, error)  { return false, f.err }

func TestFSOverPassesOnTwoQuestionsOnly(t *testing.T) {
	top, under := errors.New("top"), errors.New("under")
	over := FSOver(deafFS{top}, deafFS{under})
	// every method of FS is top's
	kind, val := reflect.TypeOf((*FS)(nil)).Elem(), reflect.ValueOf(over)
	for i := range kind.NumMethod() {
		m := val.MethodByName(kind.Method(i).Name)
		var in []reflect.Value
		for j := range m.Type().NumIn() {
			in = append(in, reflect.Zero(m.Type().In(j)))
		}
		out := m.Call(in)
		if err, _ := out[len(out)-1].Interface().(error); err != top {
			t.Errorf("%s: %v", kind.Method(i).Name, err)
		}
	}
	if kind.NumMethod() == 0 {
		t.Error("no method was asked")
	}
	// the one lookup of a name is under's, by its own listing where it has no other way
	if _, _, err := namesUntil(over, "d", "n"); err != under {
		t.Errorf("the lookup of a name: %v", err)
	}
	// and nothing else is added: two unexported methods beside those of FS
	if n := reflect.TypeOf(over).NumMethod(); n != kind.NumMethod() {
		t.Errorf("%d exported methods, FS has %d", n, kind.NumMethod())
	}
}
