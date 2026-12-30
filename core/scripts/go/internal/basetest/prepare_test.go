package basetest

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
)

// making runs git commands of a preparation one after the other and keeps the first error.
func making(m *Making, dir string, args ...string) *gitRuns {
	return (&gitRuns{m: m}).and(dir, args...)
}

type gitRuns struct {
	m   *Making
	err error
}

func (g *gitRuns) and(dir string, args ...string) *gitRuns {
	if g.err == nil {
		_, g.err = saidBy(g.m.World, dir, args...)
	}
	return g
}

func saidBy(w base.World, dir string, args ...string) (string, error) {
	argv := append([]string{"git", "-c", "user.name=t", "-c", "user.email=t@t", "-c", "protocol.file.allow=always"}, args...)
	out := w.Run(base.Cmd{Dir: dir, Argv: argv})
	if out.Err != nil || out.Exit != 0 {
		return "", fmt.Errorf("git %q: exit %d, %v: %s", args, out.Exit, out.Err, out.Stderr)
	}
	return string(out.Stdout), nil
}

var longAgo = time.Date(2020, 5, 6, 7, 8, 9, 0, time.UTC)

// manyShapes has every shape a test may need. manyWere is what git and the files said of them where they were made.
var (
	manyWere   map[string]string
	manyShapes = Prepare(func(m *Making) error {
		root := m.World.Root
		source, err := m.ReadOnly(oneShared)
		if err != nil {
			return err
		}
		bare, shallow, linked, loose := m.Place("origin.git"), m.Place("shallow"), m.Place("linked"), m.Place("loose")
		if err := errors.Join(os.MkdirAll(root+"/bin", 0o755), os.WriteFile(root+"/bin/run", []byte("#!/bin/sh\necho ran\n"), 0o755),
			os.WriteFile(root+"/a", []byte("a\n"), 0o644), os.WriteFile(root+"/open", nil, 0o644), os.Chmod(root+"/open", 0o666),
			os.Symlink("bin/run", root+"/link"), os.WriteFile(root+"/lost", []byte("no ref reaches this\n"), 0o644)); err != nil {
			return err
		}
		if err := errors.Join(making(m, "", "hash-object", "-w", "lost").err, os.Remove(root+"/lost")); err != nil {
			return err
		}
		err = making(m, "", "add", "-A").and("", "commit", "-q", "-m", "one").
			and("", "submodule", "--quiet", "add", source[Project], "sub").and("", "commit", "-q", "-m", "two").
			and("", "init", "-q", "--bare", bare).and("", "remote", "add", "origin", bare).and("", "push", "-q", "origin", "HEAD:main").
			and("", "fetch", "-q", "origin").and("", "clone", "-q", "--depth=1", "file://"+bare, shallow).
			and("", "worktree", "add", "-q", "-b", "side", linked).and("", "worktree", "add", "-q", "--detach", loose).err
		if err != nil {
			return err
		}
		if err := errors.Join(os.WriteFile(root+"/a", []byte("changed\n"), 0o644), os.WriteFile(root+"/staged", nil, 0o644),
			making(m, "", "add", "staged").err, os.Chtimes(root+"/bin/run", longAgo, longAgo), os.Chtimes(root+"/bin", longAgo, longAgo),
			making(m, "", "update-index", "-q", "--refresh").err); err != nil {
			return err
		}
		manyWere, err = sayAll(m.World, m.places, filepath.Dir(root))
		return err
	})
)

// sayAll asks git about each place, and the files of each, with dir written as <dir>.
func sayAll(w base.World, places Places, dir string) (map[string]string, error) {
	said := map[string]string{}
	for name, at := range places {
		asks := [][]string{{"for-each-ref"}, {"log", "--all", "--format=%H %s"}, {"fsck", "--strict", "--no-progress"}, {"worktree", "list", "--porcelain"},
			{"config", "--list", "--local"}}
		if name != "origin.git" {
			asks = append(asks, []string{"diff-files"}, []string{"status", "--porcelain=v2", "--branch"}, []string{"submodule", "status"}, []string{"ls-files", "-s"})
		}
		for _, ask := range asks {
			out, err := saidBy(w, at, ask...)
			if err != nil {
				return nil, fmt.Errorf("in %s: %w", name, err)
			}
			said[name+": "+strings.Join(ask, " ")] = strings.ReplaceAll(out, dir, "<dir>")
		}
		var files strings.Builder
		err := filepath.WalkDir(at, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && (d.Name() == ".git" || name == "origin.git") {
				return fs.SkipDir
			}
			st, err := os.Lstat(p)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(at, p)
			fmt.Fprintf(&files, "%s %v", rel, st.Mode())
			if st.Mode()&fs.ModeSymlink == 0 {
				fmt.Fprintf(&files, " %d", st.ModTime().UnixNano())
			} else if to, err := os.Readlink(p); err == nil {
				files.WriteString(" " + to)
			}
			if st.Mode().IsRegular() {
				text, err := os.ReadFile(p)
				if err != nil {
					return err
				}
				fmt.Fprintf(&files, " %q", strings.ReplaceAll(string(text), dir, "<dir>"))
			}
			files.WriteString("\n")
			return nil
		})
		if err != nil {
			return nil, err
		}
		said[name+": files"] = files.String()
	}
	return said, nil
}

// Each copy is what git made, in a place of its own, and no copy sees what another's reader does.
func TestACopyIsWhatGitMade(t *testing.T) {
	first, _, places := manyShapes.CopyToChange(t, OnlyThisTest)
	if _, err := saidBy(first, "", "commit", "-q", "-am", "mine"); err != nil {
		t.Fatal(err)
	}
	if _, err := saidBy(first, places["linked"], "push", "-q", "origin", "HEAD:refs/heads/new"); err != nil {
		t.Fatal(err)
	}
	w, _, places := manyShapes.Copy(t)
	got, err := sayAll(w, places, filepath.Dir(w.Root))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(manyWere) || len(got) != 5*6+4*4 {
		t.Errorf("%d answers of a copy, %d where it was made", len(got), len(manyWere))
	}
	for ask, was := range manyWere {
		if got[ask] != was {
			t.Errorf("%s\n%s\nwas\n%s", ask, got[ask], was)
		}
	}
	if out := w.Run(base.Cmd{Argv: []string{"./link"}}); string(out.Stdout) != "ran\n" {
		t.Errorf("%+v", out)
	}
	if st, err := os.Stat(w.Root + "/bin/run"); err != nil || !st.ModTime().Equal(longAgo) {
		t.Errorf("the time: %v, %v", st, err)
	}
	for _, none := range []string{w.Root + "/.git/objects/??", places["shallow"] + "/.git/hooks/*.sample"} {
		if found, _ := filepath.Glob(none); len(found) > 0 {
			t.Errorf("a copy writes what no test needs: %q", found)
		}
	}
}

// A preparation that leaves its own place where no copy can replace it fails, and says where.
func TestWhatNoCopyCanBeMadeOf(t *testing.T) {
	write := func(at, text string) error { return os.WriteFile(at, []byte(text), 0o644) }
	for name, c := range map[string]struct {
		want  string
		build func(m *Making) error
	}{
		"nothing":               {"", func(m *Making) error { return nil }},
		"a file of the project": {"is named in project/x", func(m *Making) error { return write(m.World.Root+"/x", m.World.Root) }},
		"in other letters":      {"is named in project/x", func(m *Making) error { return write(m.World.Root+"/x", strings.ToUpper(m.World.Root)) }},
		"with other slashes": {"is named in project/.git/x", func(m *Making) error {
			return write(m.World.Root+"/.git/x", strings.ReplaceAll(m.World.Root, "/", "-"))
		}},
		"a name": {"is named in project/", func(m *Making) error { return write(m.World.Root+"/"+filepath.Base(m.dir), "") }},
		"a link": {"is named in project/l", func(m *Making) error { return os.Symlink(m.World.Root, m.World.Root+"/l") }},
		"a commit": {"in an object", func(m *Making) error {
			return making(m, "", "commit", "-q", "--allow-empty", "-m", "from "+m.World.Root).err
		}},
		"an object that no ref reaches": {"in an object", func(m *Making) error {
			err := errors.Join(write(m.World.Root+"/x", m.World.Root), making(m, "", "hash-object", "-w", "x").err)
			return errors.Join(err, os.Remove(m.World.Root+"/x"))
		}},
		"the index": {"is named in project/.git/index", func(m *Making) error {
			return making(m, "", "update-index", "--add", "--cacheinfo", "100644,"+strings.Repeat("1", 40)+","+filepath.Base(m.dir)).err
		}},
		"its HOME": {"HOME or TMPDIR is named in project/.git/config", func(m *Making) error {
			out := m.World.Run(base.Cmd{Argv: []string{"sh", "-c", `git config a.b "$HOME/x"`}})
			return out.Err
		}},
		"what git owns":           {"", func(m *Making) error { return making(m, "", "config", "a.b", m.World.Root).err }},
		"its own error":           {"no luck", func(m *Making) error { return errors.New("no luck") }},
		"a panic":                 {"panic: no luck", func(m *Making) error { panic("no luck") }},
		"a place in another":      {"one path element", func(m *Making) error { m.Place("a/b"); return nil }},
		"a place above":           {"one path element", func(m *Making) error { m.Place(".."); return nil }},
		"a second name":           {"two places", func(m *Making) error { m.Place("it"); return nil }},
		"beside the project":      {"x stands in no place", func(m *Making) error { return os.Mkdir(filepath.Dir(m.World.Root)+"/x", 0o755) }},
		"the project's own place": {"is the project's own", func(m *Making) error { m.Place(Project); return nil }},
		"a pipe":                  {"no file, directory or link", func(m *Making) error { return m.World.Run(base.Cmd{Argv: []string{"mkfifo", "p"}}).Err }},
	} {
		var opts []Option
		if name == "the project's own place" || name == "a second name" {
			opts = []Option{Named("it")}
		}
		k := Prepare(c.build, opts...)
		p, err := k.made()
		if (c.want == "") != (err == nil) || err != nil && (!strings.Contains(err.Error(), c.want) || p != nil) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
		if _, again := k.made(); fmt.Sprint(again) != fmt.Sprint(err) {
			t.Errorf("%s: the next reader is told %v", name, again)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(processTemp, "made*")); len(left) > 0 {
		t.Errorf("preparations stay behind: %q", left)
	}
}

// A copy stands in a directory that no name of a test reaches: the second row of a name is called row#01.
func TestACopyInARepeatedRow(t *testing.T) {
	kept := Prepare(func(m *Making) error {
		bare := m.Place("origin.git")
		return making(m, "", "init", "-q", "--bare", bare).and("", "remote", "add", "origin", bare).err
	})
	var dirs []string
	for range 2 {
		t.Run("row", func(t *testing.T) {
			w, _, places := kept.Copy(t)
			dirs = append(dirs, filepath.Dir(w.Root))
			if got, err := saidBy(w, "", "config", "remote.origin.url"); err != nil || got != places["origin.git"]+"\n" {
				t.Errorf("%q, want %q, %v", got, places["origin.git"], err)
			}
		})
	}
	for _, dir := range dirs {
		if _, err := os.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s stays behind: %v", dir, err)
		}
	}
}

// One place can stand elsewhere, where git can read the path back.
func TestAPlaceElsewhere(t *testing.T) {
	kept := Prepare(func(m *Making) error {
		bare, linked := m.Place("origin.git"), m.Place("linked")
		return making(m, "", "init", "-q", "--bare", bare).and("", "remote", "add", "origin", bare).
			and("", "commit", "-q", "--allow-empty", "-m", "one").and("", "push", "-q", "origin", "HEAD:main").
			and("", "fetch", "-q", "origin").and("", "worktree", "add", "-q", linked).
			and("", "remote", "add", "short", strings.TrimSuffix(bare, ".git")).and("", "remote", "add", "url", "file://"+bare).err
	})
	away, _ := filepath.EvalSymlinks(t.TempDir())
	odd := away + "/a\n\"#;\\ b"
	w, _, places := kept.CopyToChange(t, OnlyThisTest, At("linked", odd), At("origin.git", away+"/deep/o.git"))
	if places["linked"] != odd || places["origin.git"] != away+"/deep/o.git" {
		t.Errorf("%q", places)
	}
	for _, args := range [][]string{{"commit", "-q", "--allow-empty", "-m", "two"}, {"push", "-q", "origin", "HEAD:side"}} {
		if _, err := saidBy(w, odd, args...); err != nil {
			t.Error(err)
		}
	}
	if out, err := saidBy(w, "", "fetch", "short"); err != nil {
		t.Errorf("by its name without .git: %q, %v", out, err)
	}
	if out, err := saidBy(w, "", "worktree", "list", "--porcelain", "-z"); err != nil || !strings.Contains(out, "worktree "+odd+"\x00") {
		t.Errorf("%q, %v", out, err)
	}
	if text, err := w.FS.ReadDir(odd); err != nil || len(text) != 1 {
		t.Errorf("the World lists %q, %v", text, err)
	}

	p, err := kept.made()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		child, to string
		sound     bool
	}{
		{"origin.git", "/x y/o", true},
		{"origin.git", "/x\ny", false},
		{"origin.git", `/x"y`, false},
		{"origin.git", "/x#y", false},
		{"origin.git", "/x ", false},
		{"origin.git", "/x%41", false},
		{"linked", "/x\ny#", true},
	} {
		if err := p.canMove(map[string]string{c.child: c.to}); (err == nil) != c.sound {
			t.Errorf("%s to %q: %v", c.child, c.to, err)
		}
	}
	for name, cfg := range map[string]config{"no such place": {at: map[string]string{"x": "/y"}}, "no path": {at: map[string]string{"linked": "y"}},
		"a layout": {installed: true}, "a name": {named: "x"}} {
		if _, err := p.forCopy(cfg); err == nil {
			t.Errorf("%s is taken", name)
		}
	}
	if _, err := p.write(t.TempDir(), map[string]string{"linked": away}, false); err == nil {
		t.Error("a copy is laid over what stands")
	}

	beside, err := prepare(func(m *Making) error {
		m.Place("third")
		m.Place("my")
		return making(m, "", "init", "-q", "--bare", m.Place("origin.git")).and("", "init", "-q", "third2").
			and("", "remote", "add", "origin", "../origin").and("", "init", "-q", "--bare", m.Place("my own")).
			and("", "remote", "add", "own", "./../my own").and("", "remote", "add", "far", "/x/../third").
			and("", "init", "-q", m.Place("inner")).and(m.places["inner"], "remote", "add", "origin", "../x").err
	}, config{})
	if err != nil {
		t.Fatal(err)
	}
	for child, sound := range map[string]bool{"origin.git": false, Project: false, "my own": false, "my": true, "third": true, "inner": true} {
		if err := beside.canMove(map[string]string{child: "/x"}); (err == nil) != sound {
			t.Errorf("%s, with a relative remote: %v", child, err)
		}
	}
}

// A place is replaced where it is named, with its .git or without, and one whose name begins another's alone.
func TestMovedText(t *testing.T) {
	p := &preparation{dir: "/t/made1", places: map[string]string{"o": "origin.git", "m": "my", "mx": "my x", "t": "two", "tg": "two.git"}}
	for text, want := range map[string]string{
		"/t/made1/origin.git x":         "/else.git x",
		"/t/made1/origin.git/a":         "/else.git/a",
		"/t/made1/origin":               "/else",
		"/t/made1/origin/a":             "/else/a",
		"/t/made1/origins":              "/n/origins",
		"/t/made1/my x/a":               "/n/my x/a",
		"/t/made1/my":                   "/mine",
		"/t/made1/two /t/made1/two.git": "/n/two /else2.git",
		"/t/made1/origin.git2":          "/n/origin.git2",
		"/t/made1/a /t/made1/b\n":       "/n/a /n/b\n",
		"none":                          "none",
	} {
		if got := string(p.moved([]byte(text), "/n", map[string]string{"origin.git": "/else.git", "my": "/mine", "two.git": "/else2.git"})); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}

// A second empty repository is one that git answers for, and a push to a bare one arrives.
func TestAnEmptyRepositoryElsewhere(t *testing.T) {
	w, _ := World(t)
	second := EmptyAtToChange(t, w, "second", OnlyThisTest)
	bare := EmptyBareAtToChange(t, w, t.TempDir()+"/deep/o.git", OnlyThisTest)
	if second != w.Root+"/second" {
		t.Errorf("%q", second)
	}
	for _, args := range [][]string{{"commit", "-q", "--allow-empty", "-m", "x"}, {"push", "-q", bare, "HEAD:main"}} {
		if _, err := saidBy(w, second, args...); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := saidBy(w, bare, "log", "--format=%s", "main"); err != nil || out != "x\n" {
		t.Errorf("%q, %v", out, err)
	}
	if out, err := saidBy(w, "", "for-each-ref"); err != nil || out != "" {
		t.Errorf("the project has %q, %v", out, err)
	}
}
