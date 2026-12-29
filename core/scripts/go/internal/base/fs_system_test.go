package base

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
)

// fsTree makes the tree the matrix runs on and returns its root, with no link in the path to it:
//
//	a/f.txt        "beside the link"
//	a/d/           a plain directory
//	a/ln           a link to ../far/deep
//	far/f.txt      "where the link leads"
//	far/deep/in.txt
//	far/dangling   a link to a name that is not there
//
// so a/ln/.. is far for the system and a for a reader that drops ".." with the name before it.
func fsTree(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"a/d", "far/deep"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, text := range map[string]string{"a/f.txt": "beside the link\n", "far/f.txt": "where the link leads\n", "far/deep/in.txt": "in\n"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("../far/deep", filepath.Join(root, "a", "ln")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("nowhere", filepath.Join(root, "far", "dangling")); err != nil {
		t.Fatal(err)
	}
	return root
}

// fsSnapshot is every name under root with what it is: the whole tree, to compare two of them.
func fsSnapshot(t *testing.T, root string) string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			to, _ := os.Readlink(p)
			out = append(out, rel+" -> "+to)
		case d.IsDir():
			out = append(out, rel+"/")
		default:
			data, _ := os.ReadFile(p)
			out = append(out, rel+" = "+string(data))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return strings.Join(out, "\n")
}

// fsPaths generates the spellings: through a plain directory and through the link, a ".." in the middle,
// at the end, twice, after a ".", and at the start; each relative and absolute; to a file that exists, to
// one that does not, and to a directory; plus the trailing-slash and empty spellings.
func fsPaths(root string) (files, dirs []string) {
	up := "../" + path.Base(root) + "/"
	for _, mid := range []string{"d", "ln"} {
		for _, dir := range []string{
			"a/" + mid + "/..",
			"a/" + mid + "/./..",
			"a/" + mid + "/../../a",
			"a/" + mid + "/../deep/..",
			up + "a/" + mid + "/..",
		} {
			for _, d := range []string{dir, root + "/" + dir, dir + "/"} {
				dirs = append(dirs, d)
				files = append(files, strings.TrimRight(d, "/")+"/f.txt", strings.TrimRight(d, "/")+"/new.txt")
			}
		}
	}
	dirs = append(dirs, "", "a/ln", "a/ln/", "a/d/", "a/f.txt/", "a/nope/..", "a/f.txt/..")
	files = append(files, "a/f.txt", "a/nope/../f.txt", "a/f.txt/../f.txt")
	return files, dirs
}

func fsSys(root, p string) string {
	if strings.HasPrefix(p, "/") {
		return p
	}
	return root + "/" + p
}

// fsSame compares an answer of ours with the system's for the same name.
func fsSame(t *testing.T, op, p string, got any, gerr error, want any, werr error) {
	t.Helper()
	if (gerr == nil) != (werr == nil) || errors.Is(gerr, fs.ErrNotExist) != errors.Is(werr, fs.ErrNotExist) {
		t.Errorf("%s(%q): error %v, the system's %v", op, p, gerr, werr)
		return
	}
	if gerr == nil && got != want {
		t.Errorf("%s(%q) = %v, the system's %v", op, p, got, want)
	}
}

// Every reading method answers for the file the system resolves the name to, on every generated spelling.
func TestFSReadsWhatTheSystemResolves(t *testing.T) {
	root := fsTree(t)
	fsys := OSFS(root)
	// The matrix can tell the two readings apart: through the link they are different files.
	if a, _ := os.ReadFile(root + "/a/ln/../f.txt"); string(a) != "where the link leads\n" {
		t.Fatalf("the system reads %q through the link: the tree is not the one meant", a)
	}
	files, dirs := fsPaths(root)
	n := 0
	for _, p := range append(append([]string{}, files...), dirs...) {
		n++
		sys := fsSys(root, p)
		data, err := fsys.ReadFile(p)
		want, werr := os.ReadFile(sys)
		fsSame(t, "ReadFile", p, string(data), err, string(want), werr)
		tail, err := fsys.ReadTail(p, 1<<20)
		fsSame(t, "ReadTail", p, string(tail), err, string(want), werr)

		st, err := fsys.Stat(p)
		wst, werr := os.Stat(sys)
		if err == nil && werr == nil {
			fsSame(t, "Stat", p, [2]any{st.IsDir, st.Size}, nil, [2]any{wst.IsDir(), wst.Size()}, nil)
		} else {
			fsSame(t, "Stat", p, nil, err, nil, werr)
		}
		lst, err := fsys.Lstat(p)
		wlst, werr := os.Lstat(sys)
		if err == nil && werr == nil {
			fsSame(t, "Lstat", p, [2]bool{lst.IsDir, lst.IsLink}, nil, [2]bool{wlst.IsDir(), wlst.Mode()&fs.ModeSymlink != 0}, nil)
		} else {
			fsSame(t, "Lstat", p, nil, err, nil, werr)
		}
		to, err := fsys.Readlink(p)
		wto, werr := os.Readlink(sys)
		fsSame(t, "Readlink", p, to, err, wto, werr)

		names, err := fsys.ReadDir(p)
		var wnames []string
		ents, werr := os.ReadDir(sys)
		for _, e := range ents {
			wnames = append(wnames, e.Name())
		}
		fsSame(t, "ReadDir", p, strings.Join(names, " "), err, strings.Join(wnames, " "), werr)

		same, err := fsys.SameFile(p, "a/f.txt")
		wsame := false
		a, werr := os.Stat(sys)
		if werr == nil {
			b, _ := os.Stat(root + "/a/f.txt")
			wsame = os.SameFile(a, b)
		}
		fsSame(t, "SameFile", p, same, err, wsame, werr)
	}
	if n < 60 {
		t.Fatalf("the matrix made %d names", n)
	}
}

// Every writing method changes the file the system resolves the name to: after each, the tree is the tree
// the system's own call leaves, name for name, with no temporary file left anywhere.
func TestFSWritesWhatTheSystemResolves(t *testing.T) {
	appendTo := func(p string) error {
		f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = f.Write([]byte("more\n"))
		return err
	}
	deeper := func(p string) string {
		if p == "" {
			return "made/deeper"
		}
		return strings.TrimRight(p, "/") + "/made/deeper"
	}
	ops := []struct {
		name string
		dirs bool // run on the directory spellings; otherwise on the file spellings
		ours func(fsys FS, p string) error
		sys  func(root, p string) error // p is the same spelling, absolute in the system's tree
	}{
		{"WriteFile", false,
			func(fsys FS, p string) error { return fsys.WriteFile(p, []byte("written\n"), 0o644) },
			func(_, p string) error { return os.WriteFile(p, []byte("written\n"), 0o644) }},
		{"Append", false,
			func(fsys FS, p string) error { return fsys.Append(p, []byte("more\n"), 0o644) },
			func(_, p string) error { return appendTo(p) }},
		{"Remove", false,
			func(fsys FS, p string) error { return fsys.Remove(p) },
			func(_, p string) error {
				if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
					return err
				}
				return nil
			}},
		{"Mkdir", true,
			func(fsys FS, p string) error { return fsys.Mkdir(deeper(p), 0o755) },
			func(_, p string) error { return os.MkdirAll(deeper(p), 0o755) }},
		{"Rename from", false,
			func(fsys FS, p string) error { return fsys.Rename(p, "a/d/moved.txt") },
			func(root, p string) error { return os.Rename(p, root+"/a/d/moved.txt") }},
		{"Rename to", false,
			func(fsys FS, p string) error { return fsys.Rename("far/deep/in.txt", p) },
			func(root, p string) error { return os.Rename(root+"/far/deep/in.txt", p) }},
	}
	pick := func(root string, dirs bool) []string {
		f, d := fsPaths(root)
		if dirs {
			return d
		}
		return f
	}
	n := 0
	for _, op := range ops {
		cases := len(pick(fsTree(t), op.dirs))
		n += cases
		t.Run(op.name, func(t *testing.T) {
			t.Parallel()
			for i := 0; i < cases; i++ {
				// The same generated name in two trees: ours is run in one, the system's call in the other.
				ours, theirs := fsTree(t), fsTree(t)
				p := pick(ours, op.dirs)[i]
				gerr := op.ours(OSFS(ours), p)
				werr := op.sys(theirs, fsSys(theirs, pick(theirs, op.dirs)[i]))
				if (gerr == nil) != (werr == nil) {
					t.Errorf("%s(%q): error %v, the system's %v", op.name, p, gerr, werr)
				}
				if got, want := fsSnapshot(t, ours), fsSnapshot(t, theirs); got != want {
					t.Errorf("%s(%q) left\n%s\nthe system's call left\n%s", op.name, p, got, want)
				}
			}
		})
	}
	if n < 200 {
		t.Fatalf("the matrix made %d cases", n)
	}
}

// A file directly under the file system's root is written with its temporary file beside it, never in the
// system's temporary directory. Nothing may be written there, so the refusal is what is read.
func TestFSWriteUnderTheRoot(t *testing.T) {
	name := "/base-fs-write-under-the-root-test"
	err := OSFS(t.TempDir()).WriteFile(name, []byte("x"), 0o644)
	if err == nil {
		os.Remove(name)
		t.Skip("this process may write under the file system's root")
	}
	if !strings.Contains(err.Error(), "/."+name[1:]+TempMark) {
		t.Errorf("the temporary file was not asked for beside the file: %v", err)
	}
}

// Glob answers what the shell's own expansion of the pattern answers, in the caller's spelling.
func TestFSGlobAsTheShell(t *testing.T) {
	root := fsTree(t)
	fsys := OSFS(root)
	var patterns []string
	_, dirs := fsPaths(root)
	for _, d := range append(dirs, "a", root+"/a", "a/ln/../deep", "a/nope") {
		if d == "" {
			continue
		}
		for _, tail := range []string{"*.txt", "*", "f.tx?", "[f]*", "f.txt", "nope.txt", "*/in.txt", "dangling", "dangl*", "*/", "d*/", "f*/",
			// A "." and an empty name, before and after the first pattern character.
			"./*.txt", "/*.txt", "./f.txt", "*/./in.txt", "*//in.txt", "*/.//in.txt", "*/././in.txt", "*/./", "*//", "./*/./", "*/.", "*.txt/.", "*/./."} {
			patterns = append(patterns, strings.TrimRight(d, "/")+"/"+tail)
		}
	}
	patterns = append(patterns, "*/./f.txt", "*//f.txt", "./*/f.txt", ".//*/f.txt", "*/.//f.txt", "*/./", "*//", "./a/../*/./f.txt")
	// One shell expands every pattern: a line "== <pattern>", then one line for each name it expanded to.
	cmd := exec.Command("/bin/sh", "-c", `while IFS= read -r p; do printf '== %s\n' "$p"; for x in $p; do if [ -e "$x" ] || [ -L "$x" ]; then printf '%s\n' "$x"; fi; done; done`)
	cmd.Dir = root
	cmd.Stdin = strings.NewReader(strings.Join(patterns, "\n") + "\n")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("the shell: %v", err)
	}
	shell := map[string][]string{}
	last := ""
	for _, line := range strings.Split(strings.TrimSuffix(string(out), "\n"), "\n") {
		if p, head := strings.CutPrefix(line, "== "); head {
			last, shell[p] = p, []string{}
			continue
		}
		shell[last] = append(shell[last], line)
	}
	n, through := 0, 0
	for _, pattern := range patterns {
		want, asked := shell[pattern]
		if !asked {
			t.Fatalf("the shell gave no answer for %s", pattern)
		}
		sort.Strings(want)
		n++
		got, err := fsys.Glob(pattern)
		if err != nil || strings.Join(got, " ") != strings.Join(want, " ") {
			t.Errorf("Glob(%q) = %q %v, the shell's %q", pattern, got, err, want)
		}
		if strings.Contains(pattern, "ln/..") && len(want) > 0 {
			through++
		}
	}
	if n < 100 || through < 20 {
		t.Fatalf("the matrix made %d patterns, %d of them matching through the link", n, through)
	}
	// A ".." after a pattern character names no one directory: refused, never matched as text.
	for _, pattern := range []string{"a/*/../f.txt", "*/../a/f.txt", root + "/a/l?/../f.txt"} {
		if got, err := fsys.Glob(pattern); err == nil {
			t.Errorf("Glob(%q) = %q", pattern, got)
		}
	}
	// A name with a pattern character in the directory the ".." leads to is matched as itself.
	if err := os.MkdirAll(root+"/far/[x]*/sub", 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(root+"/far/[x]*/k.txt", nil, 0o644)
	if err := os.MkdirAll(root+"/far/x", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(root+"/far/x/k.txt", nil, 0o644); err != nil { // what the name would match as a pattern
		t.Fatal(err)
	}
	if got, err := OSFS(root + "/far/[x]*/sub").Glob("../*.txt"); err != nil || strings.Join(got, " ") != "../k.txt" {
		t.Errorf("from a directory named with pattern characters: %q %v", got, err)
	}
	if got, err := OSFS(root + "/far/[x]*").Glob("*.txt"); err != nil || strings.Join(got, " ") != "k.txt" {
		t.Errorf("in a directory named with pattern characters: %q %v", got, err)
	}
	// A directory named with a backslash, and a pattern directly under the root.
	if err := os.MkdirAll(root+`/far/b\k`, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(root+`/far/b\k/k.txt`, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := OSFS(root + `/far/b\k`).Glob("*.txt"); err != nil || strings.Join(got, " ") != "k.txt" {
		t.Errorf("in a directory named with a backslash: %q %v", got, err)
	}
	top := "/" + strings.Split(root, "/")[1]
	if got, err := fsys.Glob("/*"); err != nil || !slices.Contains(got, top) {
		t.Errorf("Glob(/*) = %q %v, want %s among them", got, err, top)
	}
	for pattern, want := range map[string]string{"./*.txt": "./k.txt", ".//*.txt": ".//k.txt", "./k.txt": "./k.txt", "sub/./../*.txt": "sub/./../k.txt", "*/./": "sub/./"} {
		if got, err := OSFS(root + "/far/[x]*").Glob(pattern); err != nil || strings.Join(got, " ") != want {
			t.Errorf("Glob(%q) in a directory named with pattern characters: %q %v, want %q", pattern, got, err, want)
		}
	}
}

// One directory is one lock, however it is spelled: a second take through a link or a ".." is refused at
// once as this process's own, and is never a second lock beside the first.
func TestLockIsOneUnderEverySpelling(t *testing.T) {
	root := fsTree(t)
	lock := OSLock(os.Getpid(), OSAlive)
	unlock, err := lock(LockSpec{Dir: root + "/far/x.lock"})
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	spellings := []string{"far/x.lock", "a/ln/../x.lock", root + "/far/x.lock", root + "/a/ln/../x.lock", root + "/far/deep/../x.lock", root + "/far/x.lock/", root + "/a/ln/../deep/../x.lock"}
	for _, other := range spellings {
		if u, err := lock(LockSpec{Dir: other}); err == nil || !strings.Contains(err.Error(), "this process already holds it") {
			if err == nil {
				u()
			}
			t.Errorf("a second take as %s: %v", other, err)
		}
	}
	// A ".." taken from a directory that is not there names no directory: no lock, and nothing made where
	// the text would put one.
	for _, bad := range []string{root + "/a/ln/../zz/../q.lock", root + "/a/zz/../q.lock", "/"} {
		if u, err := lock(LockSpec{Dir: bad}); err == nil {
			u()
			t.Errorf("a lock was taken as %s", bad)
		}
	}
	for _, stray := range []string{root + "/a/q.lock", root + "/far/q.lock", root + "/a/zz", root + "/far/zz"} {
		if _, err := os.Lstat(stray); err == nil {
			t.Errorf("%s was made", stray)
		}
	}
	// A lock under directories that are not there yet is taken, and the same lock before and after.
	u2, err := lock(LockSpec{Dir: root + "/a/ln/../new/deep/n.lock"})
	if err != nil {
		t.Fatalf("a lock under new directories: %v", err)
	}
	for _, same := range []string{root + "/far/new/deep/n.lock", root + "/far/new/./deep/n.lock", root + "/far/./new/deep/./n.lock"} {
		if _, err := lock(LockSpec{Dir: same}); err == nil || !strings.Contains(err.Error(), "this process already holds it") {
			t.Errorf("the same lock as %s: %v", same, err)
		}
	}
	u2()
	// The directory beside the link, which the spelling through it is as text, is another lock.
	u, err := lock(LockSpec{Dir: root + "/a/x.lock"})
	if err != nil {
		t.Fatalf("the lock beside the link: %v", err)
	}
	u()
	unlock()
	for _, other := range spellings {
		u, err := lock(LockSpec{Dir: other})
		if err != nil {
			t.Fatalf("after the release, as %s: %v", other, err)
		}
		if st, err := os.Stat(root + "/far/x.lock"); err != nil || !st.IsDir() {
			t.Errorf("taken as %s, the lock directory is not where the system resolves it: %v", other, err)
		}
		if _, err := os.Lstat(root + "/a/x.lock"); err == nil {
			t.Errorf("taken as %s, a lock was made beside the link", other)
		}
		u()
	}
}

// A root named in the environment with a ".." in it is the directory the system resolves; any other
// spelling is left as it is.
func TestRootInputClimbsAsTheSystem(t *testing.T) {
	root := fsTree(t)
	fsys := OSFS(root)
	for _, c := range [][2]string{
		{"a/ln/..", root + "/far"},
		{root + "/a/ln/..", root + "/far"},
		{"a/d/..", root + "/a"},
		{"a/ln", "a/ln"}, // no "..": as spelled, the link kept
		{"", ""},
	} {
		if got, ok := climbed(fsys, root, c[0]); got != c[1] || !ok {
			t.Errorf("climbed(%q) = %q %v, want %q", c[0], got, ok, c[1])
		}
	}
	// A ".." that does not resolve names no directory, and is never the directory its text names.
	for _, bad := range []string{"a/nope/../d", "a/f.txt/../d", "a/ln/../nope/../a"} {
		if got, ok := climbed(fsys, root, bad); ok {
			t.Errorf("climbed(%q) = %q", bad, got)
		}
	}
	has := func(p string) (bool, bool) { st, err := os.Stat(p); return err == nil, err == nil && st.IsDir() }
	over, _ := climbed(fsys, root, "a/ln/..")
	if got := ResolveRoot(RootInputs{Override: over, Cwd: root, Has: has}); got != root+"/far" {
		t.Errorf("the override through the link: %s", got)
	}
}

// A ".." is taken from a directory whose path is within a few bytes of the longest the system takes.
func TestPhysicalPathClimbsNearThePathLimit(t *testing.T) {
	root := fsTree(t)
	dir := root
	for len(dir) < 1012 {
		dir += "/" + strings.Repeat("d", 40)
	}
	if dir = dir[:1012]; strings.HasSuffix(dir, "/") {
		dir += "d"
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Skipf("no directory of %d bytes here: %v", len(dir), err)
	}
	got, err := PhysicalPath(OSFS(root), root, dir+"/..")
	if want := dir[:strings.LastIndex(dir, "/")]; err != nil || got != want {
		t.Errorf("PhysicalPath of a %d-byte directory's ..: %v\n%s", len(dir), err, got)
	}
}

// The temporary file is made in the directory the file is in, as the system resolves it: the directory
// beside a link, which this process may not write here, is never touched.
func TestFSWriteTemporaryFileIsBesideTheFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("this user writes in every directory")
	}
	root := fsTree(t)
	if err := os.Chmod(root+"/a", 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(root+"/a", 0o755) })
	if err := OSFS(root).WriteFile("a/ln/../new.txt", []byte("x"), 0o644); err != nil {
		t.Fatalf("a write where the link leads: %v", err)
	}
	if got, _ := os.ReadFile(root + "/far/new.txt"); string(got) != "x" {
		t.Errorf("the file where the link leads holds %q", got)
	}
}

// A file system with no working directory writes a relative name where the process stands, with its
// temporary file there too and never in the system's temporary directory.
func TestFSWriteWithNoWorkingDirectory(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("TMPDIR", filepath.Join(dir, "no-such-directory"))
	if err := OSFS("").WriteFile("rel.txt", []byte("x"), 0o644); err != nil {
		t.Fatalf("a relative write: %v", err)
	}
	ents, _ := os.ReadDir(dir)
	if len(ents) != 1 || ents[0].Name() != "rel.txt" {
		t.Errorf("the directory holds %v", ents)
	}
}

// A command's directory is the one the system resolves.
func TestRunDirIsWhatTheSystemResolves(t *testing.T) {
	root := fsTree(t)
	run := OSRunEnv(root, os.Environ)
	for _, c := range [][2]string{
		{"a/ln/..", root + "/far"},
		{root + "/a/ln/..", root + "/far"},
		{"a/ln", root + "/far/deep"},
		{"a/d/..", root + "/a"},
		{"", root},
	} {
		out := run(Cmd{Dir: c[0], Argv: []string{"/bin/pwd", "-P"}})
		if got := strings.TrimSpace(string(out.Stdout)); out.Err != nil || out.Exit != 0 || got != c[1] {
			t.Errorf("a command in %q ran in %s (%v, exit %d), want %s", c[0], got, out.Err, out.Exit, c[1])
		}
	}
}

// The process's own World: a root named in the environment through a link and a ".." is the directory the
// system resolves.
func TestRealWorldRootThroughALink(t *testing.T) {
	root := fsTree(t)
	if err := os.MkdirAll(root+"/far/.claude", 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	for _, name := range []string{"AI_DLC_PROJECT_ROOT", "AI_DLC_ENTRY_DIR", "CLAUDE_PROJECT_DIR"} {
		t.Setenv("AI_DLC_PROJECT_ROOT", "")
		t.Setenv("AI_DLC_ENTRY_DIR", "")
		t.Setenv("CLAUDE_PROJECT_DIR", "")
		t.Setenv(name, "a/ln/..")
		if w := RealWorld(); w.Root != root+"/far" {
			t.Errorf("%s=a/ln/..: the root is %q, want %q", name, w.Root, root+"/far")
		}
		// One that does not resolve gives no root, though the directory its text names is a project.
		os.MkdirAll(root+"/a/.claude", 0o755)
		os.MkdirAll(root+"/.claude", 0o755) // where the process stands is a project too: it is not the answer
		t.Setenv(name, "a/nope/../../a")
		if w := RealWorld(); w.Root != "" {
			t.Errorf("%s=a/nope/../../a: the root is %q, want none", name, w.Root)
		}
	}
	// A name the root is never taken from decides nothing: the override answers before the two others
	// are read, and an entry directory inside a project answers before the project directory.
	bad := "a/nope/../../a"
	for _, c := range []struct{ override, entry, project, want string }{
		{root + "/far", bad, bad, root + "/far"},
		{"", root + "/far", bad, root + "/far"},
		{"", bad, root + "/far", ""},
		{"", "/", bad, ""}, // no project above the entry directory: the project directory is next, and it is bad
	} {
		t.Setenv("AI_DLC_PROJECT_ROOT", c.override)
		t.Setenv("AI_DLC_ENTRY_DIR", c.entry)
		t.Setenv("CLAUDE_PROJECT_DIR", c.project)
		if w := RealWorld(); w.Root != c.want {
			t.Errorf("override %q, entry %q, project %q: the root is %q, want %q", c.override, c.entry, c.project, w.Root, c.want)
		}
	}
}

// How many links a path may pass through is the system's limit: a chain the system refuses is refused,
// and one it follows is resolved.
func TestPhysicalPathLinkLimitIsTheSystems(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(root+"/l0", []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 260; i++ {
		if err := os.Symlink(fmt.Sprintf("l%d", i-1), fmt.Sprintf("%s/l%d", root, i)); err != nil {
			t.Fatal(err)
		}
	}
	fsys := OSFS(root)
	followed, refused := 0, 0
	for i := 1; i <= 260; i++ {
		name := fmt.Sprintf("l%d", i)
		_, sysErr := os.Stat(root + "/" + name)
		got, err := PhysicalPath(fsys, root, name)
		switch {
		case sysErr == nil:
			followed++
			if err != nil || got != root+"/l0" {
				t.Errorf("%d links, which the system follows: %q %v", i, got, err)
			}
		default:
			refused++
			if err == nil {
				t.Errorf("%d links, which the system refuses (%v): resolved to %q", i, sysErr, got)
			}
		}
		// The same chain as a directory on the way to a name that is not there.
		if _, err := PhysicalPath(fsys, root, name+"/x"); err == nil {
			t.Errorf("%s/x: a file was passed through as a directory", name)
		}
	}
	if followed == 0 || refused == 0 {
		t.Fatalf("the system followed %d chains and refused %d: the test met only one side", followed, refused)
	}
}

// PhysicalNew and PhysicalFile: a path a caller is about to make, or a file it names.
func TestPhysicalNewAndFile(t *testing.T) {
	root := fsTree(t)
	fsys := OSFS(root)
	for _, c := range []struct{ p, want string }{
		{"a/ln/../new/deep", root + "/far/new/deep"},
		{"a/ln/../new/deep/", root + "/far/new/deep"},
		{"a/ln/..//new//deep", root + "/far/new/deep"},
		{root + "/a/ln", root + "/far/deep"},
		{"a/d", root + "/a/d"},
		{"/", "/"},
		{"a/nope/../x", ""},        // a ".." after a directory that is not there
		{"a/ln/../new/./x", ""},    // a "." after one
		{"a/f.txt/new", ""},        // a file where a directory is named
		{"a/d/../f.txt/", ""},      // a file named as a directory, with no link on the way
		{"a/ln/../f.txt/", ""},     // and through one
		{"a/ln/../new/../far", ""}, // a ".." among the names not there yet
	} {
		got, err := PhysicalNew(fsys, root, c.p)
		if (err != nil) != (c.want == "") || got != c.want {
			t.Errorf("PhysicalNew(%q) = %q %v, want %q", c.p, got, err, c.want)
		}
	}
	if err := os.Symlink("f.txt", root+"/far/lf"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ p, want string }{
		{"a/ln/../f.txt", root + "/far/f.txt"},
		{"a/ln/../lf", root + "/far/lf"}, // a file that is a link keeps its own name
		{"a/ln/../new/deep/x.md", root + "/far/new/deep/x.md"},
		{"a/ln/..", root + "/far"},     // ends in "..": a directory, resolved whole
		{"a/ln/.", root + "/far/deep"}, // and in "."
		{"a/ln/../newx/.", ""},         // a "." in a directory that is not there
		{"a/ln/../deep/", root + "/far/deep"},
		{"a/ln/../f.txt/", ""},  // a file named as a directory
		{"a/ln/../lf/", ""},     // and a link to one
		{"a/ln/../newdir/", ""}, // nothing there: the system makes no file by a name with a closing slash
		{"a/nope/../f.txt", ""},
	} {
		got, err := PhysicalFile(fsys, root, c.p)
		if (err != nil) != (c.want == "") || got != c.want {
			t.Errorf("PhysicalFile(%q) = %q %v, want %q", c.p, got, err, c.want)
		}
		// What the system says of the same name, where the name is there.
		if _, serr := os.Stat(root + "/" + c.p); c.want == "" && serr == nil {
			t.Errorf("PhysicalFile refuses %q, which the system opens", c.p)
		}
	}
}
