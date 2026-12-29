package base

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// listedFS is a file system that gives one directory's names, and an answer about each, as a test sets them.
type listedFS struct {
	FS
	names []string
	link  error // what Readlink answers
	same  bool  // what SameFile answers
}

func (f listedFS) ReadDir(string) ([]string, error)   { return f.names, nil }
func (f listedFS) Lstat(string) (Info, error)         { return Info{IsRegular: true}, nil }
func (f listedFS) Readlink(string) (string, error)    { return "", f.link }
func (f listedFS) SameFile(a, b string) (bool, error) { return f.same, nil }

// must stops a row whose setting could not be made.
func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// shut closes a directory to this user, and skips the row for a user no directory is closed to.
func shut(t *testing.T, dir string, mode os.FileMode) {
	t.Helper()
	if os.Getuid() == 0 {
		t.Skip("no directory is closed to this user")
	}
	must(t, os.Chmod(dir, mode))
}

var tmpDigits = regexp.MustCompile(`\.ai-dlc-tmp[0-9]+`)

// An error made in this package, and the answer about a declaration that is not read, quotes each file name in it
// that holds a line end or a character that ends a line. It keeps a plain name as it is, and keeps the system's
// reason, in the text's last words and for errors.Is. Every row runs with both names.
func TestErrorsQuoteTheirPaths(t *testing.T) {
	alive := func(int) (time.Time, bool) { return time.Time{}, true }
	lock := func(dir string) error {
		_, err := OSLock(os.Getpid(), alive)(LockSpec{Dir: dir})
		return err
	}
	unread := func(p string) artifactFiles {
		return artifactFiles{Grammar: ArtifactFile{Path: p, State: ArtifactFileUnread}, Consumer: ArtifactFile{Path: p, State: ArtifactFileUnread}}
	}
	empty := func(p string) artifactFiles {
		return artifactFiles{Grammar: ArtifactFile{Path: p, State: ArtifactFileRead}}
	}
	const gone = "no such file or directory"
	for _, c := range []struct {
		name string
		// make gives the error; p is a path in a directory of the row's own, and nothing is there yet.
		make func(t *testing.T, f FS, p string) error
		// want is the text for p; q is how the name of a file is to be printed.
		want func(p string, q func(string) string) string
		is   error // what errors.Is finds; nil: not asked
	}{
		{"ReadFile", func(t *testing.T, f FS, p string) error { _, err := f.ReadFile(p); return err },
			func(p string, q func(string) string) string { return "open " + q(p) + ": " + gone }, fs.ErrNotExist},
		{"Stat", func(t *testing.T, f FS, p string) error { _, err := f.Stat(p); return err },
			func(p string, q func(string) string) string { return "stat " + q(p) + ": " + gone }, fs.ErrNotExist},
		{"Lstat", func(t *testing.T, f FS, p string) error { _, err := f.Lstat(p); return err },
			func(p string, q func(string) string) string { return "lstat " + q(p) + ": " + gone }, fs.ErrNotExist},
		{"Readlink", func(t *testing.T, f FS, p string) error { _, err := f.Readlink(p); return err },
			func(p string, q func(string) string) string { return "readlink " + q(p) + ": " + gone }, fs.ErrNotExist},
		{"ReadDir", func(t *testing.T, f FS, p string) error { _, err := f.ReadDir(p); return err },
			func(p string, q func(string) string) string { return "open " + q(p) + ": " + gone }, fs.ErrNotExist},
		{"namesUntil", func(t *testing.T, f FS, p string) error { _, _, err := namesUntil(f, p, "x"); return err },
			func(p string, q func(string) string) string { return "open " + q(p) + ": " + gone }, fs.ErrNotExist},
		{"Glob, a .. after a pattern character", func(t *testing.T, f FS, p string) error { _, err := f.Glob(p + "*/../x"); return err },
			func(p string, q func(string) string) string {
				return "glob " + q(p+"*/../x") + `: a ".." after a pattern character names no one directory`
			}, nil},
		{"Glob, a directory that cannot be listed", func(t *testing.T, f FS, p string) error {
			must(t, os.Mkdir(p, 0o755))
			shut(t, p, 0o300)
			_, err := f.Glob(p + "/*")
			return err
		}, func(p string, q func(string) string) string { return "open " + q(p+"/") + ": permission denied" }, fs.ErrPermission},
		{"WriteFile, no directory", func(t *testing.T, f FS, p string) error { return f.WriteFile(p+"/x", nil, 0o644) },
			func(p string, q func(string) string) string { return "open " + q(p+"/.x.ai-dlc-tmpN") + ": " + gone }, fs.ErrNotExist},
		{"WriteFile, a directory at the name", func(t *testing.T, f FS, p string) error {
			must(t, os.Mkdir(p, 0o755))
			return f.WriteFile(p, nil, 0o644)
		}, func(p string, q func(string) string) string {
			dir, leaf := filepath.Split(p)
			return "rename " + q(dir+"."+leaf+".ai-dlc-tmpN") + " " + q(p) + ": file exists"
		}, nil},
		{"Append", func(t *testing.T, f FS, p string) error { return f.Append(p+"/x", nil, 0o644) },
			func(p string, q func(string) string) string { return "open " + q(p+"/x") + ": " + gone }, fs.ErrNotExist},
		{"Remove", func(t *testing.T, f FS, p string) error {
			must(t, os.MkdirAll(p+"/x", 0o755))
			return f.Remove(p)
		}, func(p string, q func(string) string) string { return "remove " + q(p) + ": directory not empty" }, syscall.ENOTEMPTY},
		{"Mkdir", func(t *testing.T, f FS, p string) error {
			must(t, os.WriteFile(p, nil, 0o644))
			return f.Mkdir(p+"/x", 0o755)
		}, func(p string, q func(string) string) string { return "mkdir " + q(p) + ": not a directory" }, syscall.ENOTDIR},
		{"Rename", func(t *testing.T, f FS, p string) error { return f.Rename(p, p+"2") },
			func(p string, q func(string) string) string { return "rename " + q(p) + " " + q(p+"2") + ": " + gone }, fs.ErrNotExist},
		{"SameFile, the first", func(t *testing.T, f FS, p string) error { _, err := f.SameFile(p, "/"); return err },
			func(p string, q func(string) string) string { return "stat " + q(p) + ": " + gone }, fs.ErrNotExist},
		{"SameFile, the second", func(t *testing.T, f FS, p string) error { _, err := f.SameFile("/", p); return err },
			func(p string, q func(string) string) string { return "stat " + q(p) + ": " + gone }, fs.ErrNotExist},
		{"ReadTail", func(t *testing.T, f FS, p string) error { _, err := f.ReadTail(p, 9); return err },
			func(p string, q func(string) string) string { return "open " + q(p) + ": " + gone }, fs.ErrNotExist},
		{"a command that is not there", func(t *testing.T, f FS, p string) error {
			return OSRun(filepath.Dir(p))(Cmd{Argv: []string{p}}).Err
		}, func(p string, q func(string) string) string { return "fork/exec " + q(p) + ": " + gone }, fs.ErrNotExist},
		{"a command whose output cannot be written", func(t *testing.T, f FS, p string) error {
			// Run waits this long for the output to be taken: no busy machine may cut that short.
			old := termGraceNanos.Swap(int64(time.Hour))
			t.Cleanup(func() { termGraceNanos.Store(old) })
			must(t, os.WriteFile(p, nil, 0o644))
			to, err := os.Open(p) // for reading: a write into it fails
			must(t, err)
			defer to.Close()
			home := t.TempDir()
			return OSRun(home)(Cmd{Argv: []string{"/bin/sh", "-c", "echo x"}, Stdout: to, Idle: time.Hour,
				Env: []string{"HOME=" + home, "TMPDIR=" + home}}).Err
		}, func(p string, q func(string) string) string { return "write " + q(p) + ": bad file descriptor" }, syscall.EBADF},
		{"a lock above a missing directory", func(t *testing.T, f FS, p string) error { return lock(p + "/../x.lock") },
			func(p string, q func(string) string) string {
				return "lock " + q(p+"/../x.lock") + `: ".." is taken from a directory that is not there`
			}, nil},
		{"a lock held by this process", func(t *testing.T, f FS, p string) error {
			take := OSLock(os.Getpid(), alive)
			free, err := take(LockSpec{Dir: p})
			must(t, err)
			defer free()
			_, err = take(LockSpec{Dir: p})
			return err
		}, func(p string, q func(string) string) string {
			return "lock " + q(p) + ": this process already holds it"
		}, nil},
		{"a lock held by another", func(t *testing.T, f FS, p string) error {
			must(t, os.Mkdir(p, 0o755))
			must(t, os.WriteFile(p+"/"+lockPidFile, []byte("1\n"), 0o644))
			return lock(p)
		}, func(p string, q func(string) string) string {
			return "lock " + q(p) + ": held by pid 1 after waiting 0s"
		}, nil},
		{"a lock under a file", func(t *testing.T, f FS, p string) error {
			must(t, os.WriteFile(p, nil, 0o644))
			return lock(p + "/x.lock")
		}, func(p string, q func(string) string) string { return "mkdir " + q(p) + ": not a directory" }, syscall.ENOTDIR},
		{"PhysicalPath, a file named as a directory", func(t *testing.T, f FS, p string) error {
			must(t, os.WriteFile(p, nil, 0o644))
			_, err := PhysicalPath(f, "/", p+"/")
			return err
		}, func(p string, q func(string) string) string { return q(p+"/") + ": not a directory" }, syscall.ENOTDIR},
		{"PhysicalPath, a link to itself", func(t *testing.T, f FS, p string) error {
			must(t, os.Symlink(p, p))
			_, err := PhysicalPath(f, "/", p)
			return err
		}, func(p string, q func(string) string) string { return q(p) + ": too many levels of symbolic links" }, syscall.ELOOP},
		{"PhysicalFile, a missing name with a slash", func(t *testing.T, f FS, p string) error {
			_, err := PhysicalFile(f, "/", p+"/")
			return err
		}, func(p string, q func(string) string) string { return q(p+"/") + ": not a directory" }, syscall.ENOTDIR},
		{"PhysicalPath, a directory that cannot be listed", func(t *testing.T, f FS, p string) error {
			must(t, os.Mkdir(p, 0o755))
			must(t, os.WriteFile(p+"/x", nil, 0o644))
			shut(t, p, 0o300)
			_, err := PhysicalPath(f, "/", p+"/x")
			return err
		}, func(p string, q func(string) string) string {
			return q(p+"/x") + ": its directory cannot be listed, so its stored name is not known: open " + q(p) + ": permission denied"
		}, nil},
		{"a link whose text cannot be read", func(t *testing.T, f FS, p string) error {
			_, err := storedName(listedFS{names: []string{"other"}, link: errors.New("input/output error")}, filepath.Dir(p), filepath.Base(p), true)
			return err
		}, func(p string, q func(string) string) string { return q(p) + ": input/output error" }, nil},
		{"a name its directory does not list", func(t *testing.T, f FS, p string) error {
			_, err := storedName(listedFS{names: []string{"other"}}, filepath.Dir(p), filepath.Base(p), false)
			return err
		}, func(p string, q func(string) string) string { return q(p) + ": its directory lists no name for it" }, nil},
		{"a file held under two names", func(t *testing.T, f FS, p string) error {
			_, err := storedName(listedFS{names: []string{filepath.Base(p) + "1", "other"}, same: true}, filepath.Dir(p), filepath.Base(p), false)
			return err
		}, func(p string, q func(string) string) string {
			return q(p) + ": its directory holds it under more than one name (" + q(filepath.Base(p)+"1") + ", other), and it was asked for by none of them"
		}, nil},
		{"a core pattern that is not supported", func(t *testing.T, f FS, p string) error {
			e := strings.ReplaceAll(filepath.Base(p), "\n", "\u2028") + "[[:alpha:]]" // a line end would end the entry
			m := coreManifests[0]
			_, _, why := coreSet([]string{m}, map[string]coreFile{m: {There: true, Text: "core_manifest:\n  - " + e + "\n"}})
			return errors.New(strings.TrimPrefix(why, m+" has an entry with a named character class, which is not supported: "))
		}, func(p string, q func(string) string) string {
			return q(strings.ReplaceAll(filepath.Base(p), "\n", "\u2028") + "[[:alpha:]]")
		}, nil},
		{"ReadVersion", func(t *testing.T, f FS, p string) error {
			must(t, os.Mkdir(p, 0o755))
			must(t, os.WriteFile(p+"/VERSION", []byte("\n"), 0o644))
			_, err := ReadVersion(World{Root: p, Layout: Distribution, FS: f})
			return err
		}, func(p string, q func(string) string) string { return q(p+"/VERSION") + " holds no version" }, nil},
		{"an artifact tree that is no directory", func(t *testing.T, f FS, p string) error {
			_, err := ArtifactConsumerFile(World{FS: f}, p)
			return err
		}, func(p string, q func(string) string) string { return "not a directory: " + q(p) }, nil},
		{"a grammar file that does not resolve", func(t *testing.T, f FS, p string) error {
			must(t, os.Symlink(p, p))
			_, err := ArtifactGrammarFile(World{FS: f}, filepath.Dir(p), p)
			return err
		}, func(p string, q func(string) string) string {
			return "the grammar file " + q(p) + " does not resolve: " + q(p) + ": too many levels of symbolic links"
		}, nil},
		{"no grammar file", func(t *testing.T, f FS, p string) error {
			_, err := ArtifactGrammarFile(World{FS: f}, filepath.Dir(p), p)
			return err
		}, func(p string, q func(string) string) string { return "no grammar file at " + q(p) }, nil},
		{"a grammar that cannot be read", func(t *testing.T, f FS, p string) error {
			_, err := artifactGrammarText(unread(p))
			return err
		}, func(p string, q func(string) string) string {
			return q(p) + " " + artifactUnread + ", so what it declares is unknown"
		}, nil},
		{"a consumer file that cannot be read", func(t *testing.T, f FS, p string) error {
			_, err := artifactDeclaration(unread(p))
			return err
		}, func(p string, q func(string) string) string {
			return q(p) + " " + artifactUnread + ", so what it declares is unknown"
		}, nil},
		{"the answer that a consumer file cannot be read", func(t *testing.T, f FS, p string) error {
			lines, err := decideArtifactConsumerSyntax(unread(p))
			must(t, err)
			return errors.New(strings.Join(lines, "\n"))
		}, func(p string, q func(string) string) string {
			return "UNREADABLE DECLARATION: " + q(p) + " " + artifactUnread + ", so what the project declares is unknown."
		}, nil},
		{"the answer that a consumer declaration is not read", func(t *testing.T, f FS, p string) error {
			lines, err := decideArtifactConsumerSyntax(artifactFiles{Grammar: ArtifactFile{Path: "g", State: ArtifactFileRead},
				Consumer: ArtifactFile{Path: p, State: ArtifactFileRead, Text: "not-sprint-ids:\n"}})
			must(t, err)
			return errors.New(strings.Join(lines, "\n"))
		}, func(p string, q func(string) string) string {
			return "UNREADABLE DECLARATION: " + q(p) + " carries a 'not-sprint-ids:' header with no readable entry beneath it, so no id is declared."
		}, nil},
		{"a grammar with no scan roots", func(t *testing.T, f FS, p string) error {
			_, err := decideArtifactScanRoots(empty(p))
			return err
		}, func(p string, q func(string) string) string {
			return q(p) + " declares no scan roots; an empty set would make every tree conforming"
		}, nil},
		{"a grammar with no areas", func(t *testing.T, f FS, p string) error {
			_, err := decideArtifactAreas(empty(p))
			return err
		}, func(p string, q func(string) string) string {
			return q(p) + " declares no areas; without them every area is inferred"
		}, nil},
	} {
		for _, n := range []struct {
			kind, file string
			shown      func(string) string
		}{
			{"a name with a line end", oddName, strconv.Quote},
			{"near miss: a plain name", "plain name.md", func(s string) string { return s }},
		} {
			t.Run(c.name+"/"+n.kind, func(t *testing.T) {
				top, err := filepath.EvalSymlinks(t.TempDir())
				must(t, err)
				p := top + "/" + n.file
				t.Cleanup(func() { os.Chmod(p, 0o755) }) // a closed directory is not one the test can remove
				err = c.make(t, OSFS(top), p)
				if err == nil {
					t.Fatal("no error")
				}
				if got, want := tmpDigits.ReplaceAllString(err.Error(), ".ai-dlc-tmpN"), tmpDigits.ReplaceAllString(c.want(p, n.shown), ".ai-dlc-tmpN"); got != want {
					t.Errorf("the text is\n%s\nwant\n%s", got, want)
				}
				if c.is != nil && !errors.Is(err, c.is) {
					t.Errorf("%v is no longer %v", err, c.is)
				}
			})
		}
	}
}

// A lock's own files that cannot be written.
func TestLockFileErrorQuotesItsPath(t *testing.T) {
	top, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	if os.Getuid() == 0 {
		t.Skip("no directory is closed to this user")
	}
	dir := top + "/" + oddName
	var made string // where the lock is filled; the last of the closings is after its mode is set
	lockFillPause = func(at string) { made = at; os.Chmod(at, 0o500) }
	defer func() { lockFillPause = func(string) {} }()
	t.Cleanup(func() { os.Chmod(made, 0o755) })
	_, err = OSLockExits(os.Getpid(), OSAlive, NewExits())(LockSpec{Dir: dir})
	if want := "open " + strconv.Quote(made+"/"+lockStartFile) + ": permission denied"; err == nil || err.Error() != want || !strings.HasPrefix(made, dir+TempMark) {
		t.Errorf("a lock whose files cannot be written: %v, want %s", err, want)
	}
}

// A lock named from a working directory whose own name cannot be read. The way to it is longer than one call of
// the system answers for, and its parent may not be listed.
func TestLockFromAnUnnamedDirectoryQuotesItsPath(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("no directory is closed to this user")
	}
	t.Chdir(t.TempDir())
	t.Setenv("PWD", "")
	for range 8 {
		name := strings.Repeat("d", 200)
		must(t, os.Mkdir(name, 0o755))
		must(t, os.Chdir(name))
	}
	must(t, os.Chmod("..", 0o300))
	defer os.Chmod("..", 0o755)
	if _, err := os.Getwd(); err == nil {
		t.Skip("this system names such a directory")
	}
	_, err := lockName(oddName)
	if err == nil || !strings.HasPrefix(err.Error(), "lock "+oddShown+": ") {
		t.Errorf("the lock is named: %v", err)
	}
}

// The error keeps the type that the older questions of package os look at.
func TestQuotedErrorKeepsItsType(t *testing.T) {
	_, err := OSFS(t.TempDir()).Stat(oddName)
	var pe *fs.PathError
	if !os.IsNotExist(err) || !errors.As(err, &pe) || pe.Op != "stat" {
		t.Errorf("a name that is not there: %#v", err)
	}
	if plain := errors.New("a\nb"); shownPath(plain) != plain {
		t.Error("an error that names no path was changed")
	}
}

// A refusal that ends in such an error is one line.
func TestRefusalWithAnErrorIsOneLine(t *testing.T) {
	var said bytes.Buffer
	root := t.TempDir() + "/" + oddName
	if r := Version(World{Root: root, Layout: Distribution, FS: OSFS("/"), Stderr: &said}, nil); r.Exit != 2 {
		t.Errorf("exit %d, want 2", r.Exit)
	}
	if want := "version: open " + strconv.Quote(root+"/VERSION") + ": no such file or directory\n"; said.String() != want {
		t.Errorf("printed\n%s\nwant\n%s", said.String(), want)
	}
}
