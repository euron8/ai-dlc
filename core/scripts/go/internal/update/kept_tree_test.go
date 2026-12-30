package update

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"

	"ai-dlc/internal/basetest"
)

// keptTree is what stands below dir, in memory: each directory, each file with its text and mode, each link. The test fails on
// anything else.
func keptTree(t testing.TB, dir string) fstest.MapFS {
	t.Helper()
	kept := fstest.MapFS{}
	must(t, filepath.WalkDir(dir, func(at string, d fs.DirEntry, err error) error {
		if err != nil || at == dir {
			return err
		}
		st, err := d.Info()
		if err != nil {
			return err
		}
		f := &fstest.MapFile{Mode: st.Mode()}
		switch st.Mode().Type() {
		case fs.ModeDir:
		case fs.ModeSymlink:
			var to string
			to, err = os.Readlink(at)
			f.Data = []byte(to)
		case 0:
			f.Data, err = os.ReadFile(at)
		default:
			t.Fatalf("%s is no file, directory or link", at)
		}
		kept[at[len(dir)+1:]] = f
		return err
	}))
	return kept
}

// layTree makes dir hold what kept holds and nothing else, each file and directory with its mode, whatever the process's mask is. os.CopyFS
// takes 32 KiB of new memory for each file; this takes none.
func layTree(t testing.TB, dir string, kept fstest.MapFS) {
	t.Helper()
	must(t, os.RemoveAll(dir))
	must(t, os.MkdirAll(dir, 0o777))
	names := slices.Sorted(maps.Keys(kept)) // a directory sorts before what is in it
	for _, name := range names {
		f, at := kept[name], filepath.Join(dir, name)
		switch f.Mode.Type() {
		case fs.ModeDir:
			must(t, os.Mkdir(at, 0o777))
		case fs.ModeSymlink:
			must(t, os.Symlink(string(f.Data), at))
		default:
			must(t, os.WriteFile(at, f.Data, f.Mode.Perm()))
			must(t, os.Chmod(at, f.Mode.Perm()))
		}
	}
	for _, name := range slices.Backward(names) { // a directory last: one that cannot be written can be filled first
		if kept[name].Mode.IsDir() {
			must(t, os.Chmod(filepath.Join(dir, name), kept[name].Mode.Perm()))
		}
	}
}

// A tree laid down again is the tree that was kept, whatever was done to it since.
func TestSelfupKeptTree(t *testing.T) {
	basetest.Beside(t)
	dir := filepath.Join(t.TempDir(), "tree")
	put(t, dir, "a/plain", "one\n")
	put(t, dir, "a/run me", "two\n")
	put(t, dir, "a-b", "sorts between a and a/plain\n")
	put(t, dir, "none", "")
	must(t, os.Mkdir(filepath.Join(dir, "empty"), 0o755))
	must(t, os.Symlink("a/plain", filepath.Join(dir, "link")))
	for name, mode := range map[string]fs.FileMode{"a": 0o755, "a/plain": 0o644, "a/run me": 0o755, "a-b": 0o664, "none": 0o600, "empty": 0o775} {
		must(t, os.Chmod(filepath.Join(dir, name), mode)) // no mask leaves all of these as they are
	}
	kept := keptTree(t, dir)
	want := map[string]string{"a": "drwxr-xr-x ", "a/plain": "-rw-r--r-- one\n", "a/run me": "-rwxr-xr-x two\n", "a-b": "-rw-rw-r-- sorts between a and a/plain\n",
		"none": "-rw------- ", "empty": "drwxrwxr-x ", "link": "link to a/plain"}
	shown := func(kept fstest.MapFS) map[string]string {
		got := map[string]string{}
		for name, f := range kept {
			got[name] = f.Mode.String() + " " + string(f.Data)
			if f.Mode.Type() == fs.ModeSymlink { // its mode is the system's to choose
				got[name] = "link to " + string(f.Data)
			}
		}
		return got
	}
	if got := shown(kept); !maps.Equal(got, want) {
		t.Fatalf("kept: %q\nwant: %q", got, want)
	}
	put(t, dir, "a/plain", "changed\n")
	put(t, dir, "empty/new", "new\n")
	must(t, os.Remove(filepath.Join(dir, "a/run me")))
	must(t, os.Remove(filepath.Join(dir, "link")))
	layTree(t, dir, kept)
	if got := shown(keptTree(t, dir)); !maps.Equal(got, want) {
		t.Errorf("laid down again: %q\nwant: %q", got, want)
	}
}
