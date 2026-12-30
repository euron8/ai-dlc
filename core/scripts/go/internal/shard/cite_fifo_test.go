package shard_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/shard"
)

// citeWatchFS is the World's FS with one change: a read of a path that is not a regular file is written down
// and refused instead of made, so a test of a fifo fails where it would otherwise wait for ever.
type citeWatchFS struct {
	base.FS
	opened *[]string
}

func (f citeWatchFS) ReadFile(path string) ([]byte, error) {
	if info, err := f.FS.Stat(path); err == nil && !info.IsRegular {
		*f.opened = append(*f.opened, path)
		return nil, errors.New("the test refused to open " + path)
	}
	return f.FS.ReadFile(path)
}

func (f citeWatchFS) ReadTail(path string, max int64) ([]byte, error) {
	*f.opened = append(*f.opened, path)
	return nil, errors.New("the test refused to open " + path)
}

// citeFifoWorld seeds the show tests' tree, then real fifos and a link to a device beside the files.
func citeFifoWorld(t *testing.T) (base.World, *[]string) {
	t.Helper()
	w, _ := basetest.World(t)
	return citeFifoIn(t, w)
}

func citeFifoIn(t *testing.T, w base.World) (base.World, *[]string) {
	t.Helper()
	citeTree(t, w)
	for _, rel := range []string{"pipes/chan.py", "pipes/only.py", "pipes/talk.md", "pipes/findings.md"} {
		p := filepath.Join(w.Root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := syscall.Mkfifo(p, 0o644); err != nil {
			t.Skipf("no fifo can be made here: %v", err)
		}
	}
	if err := os.Symlink(filepath.Join(w.Root, "pipes/chan.py"), filepath.Join(w.Root, "pipes/link.py")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(os.DevNull, filepath.Join(w.Root, "pipes/null.py")); err != nil {
		t.Fatal(err)
	}
	// the control every test below leans on: the World does say these are not regular files
	for rel, regular := range map[string]bool{"pipes/chan.py": false, "pipes/link.py": false, "pipes/null.py": false, "src/only.py": true} {
		if info, err := w.FS.Stat(filepath.Join(w.Root, rel)); err != nil || info.IsRegular != regular {
			t.Fatalf("%s: regular %v, err %v; want regular %v", rel, info.IsRegular, err, regular)
		}
	}
	opened := &[]string{}
	w.FS = citeWatchFS{FS: w.FS, opened: opened}
	return w, opened
}

// A fifo, a socket or a device is no file to a cite: the walk does not list it, an exact cite of it (plain,
// through a link, with or without a line) is absent, a quote's stem file cannot be one, and none is opened.
// A fifo named like a real file does not make the real file ambiguous.
func TestCiteShowFifo(t *testing.T) {
	w, opened := citeFifoWorld(t)
	r, text := citeShow(t, w, shard.CiteShowInput{Cites: []string{
		"chan.py:1", "pipes/chan.py:1", "pipes/link.py:1", "pipes/null.py:1", "pipes/chan.py", "only.py:1", "src/only.py:2",
	}})
	want := "UNRESOLVED chan.py:1 absent\n" +
		"UNRESOLVED pipes/chan.py:1 absent\n" +
		"UNRESOLVED pipes/link.py:1 absent\n" +
		"UNRESOLVED pipes/null.py:1 absent\n" +
		"CITE only.py:1\n1: first\n" +
		"CITE src/only.py:2\n2: second\n" +
		"show-cites: 6 examined, 2 printed, 4 unresolved, 1 no-span not shown\n"
	if text != want {
		t.Errorf("got:\n%s\nwant:\n%s", text, want)
	}
	for _, it := range r.Items {
		if strings.Contains(it.File, "/pipes/") {
			t.Errorf("%s names %s as its file", it.Cite, it.File)
		}
	}
	citePut(t, w.Root, "work/q.md", "quote: talk: anything\nquote: plan: the quoted words\n")
	_, text = citeShow(t, w, shard.CiteShowInput{FindingsPath: "work/q.md"})
	want = "UNRESOLVED quote:talk no stem file talk.md under " + w.Root + "\n" +
		"CITE plan.md:2\n2: the quoted words stand here\n" +
		"show-cites: 2 examined, 1 printed, 1 unresolved, 0 no-span not shown\n"
	if text != want {
		t.Errorf("quotes, got:\n%s\nwant:\n%s", text, want)
	}
	if len(*opened) != 0 {
		t.Errorf("opened what is no regular file: %q", *opened)
	}
}

// A fifo given as the findings file, or as a subject file of `cite resolve`, is refused and never opened; the
// same call on a regular file answers.
func TestCiteFifoAsInput(t *testing.T) {
	plain, _ := basetest.WorldToChange(t, basetest.OnlyThisTest)
	w, opened := citeFifoIn(t, plain)
	if r, err := shard.CiteShow(w, shard.CiteShowInput{FindingsPath: "pipes/findings.md"}); err == nil ||
		!strings.Contains(err.Error(), "cannot read findings file: pipes/findings.md") || len(r.Items) != 0 {
		t.Errorf("a fifo as findings file: err %v, %d items", err, len(r.Items))
	}
	citePut(t, w.Root, "work/f.md", "`a.py:1`\n")
	if _, text := citeShow(t, w, shard.CiteShowInput{FindingsPath: "work/f.md"}); !strings.HasPrefix(text, "CITE a.py:1\n") {
		t.Errorf("a regular findings file:\n%s", text)
	}
	if err := citeGit(w, w.Root, "add", "a.py"); err != nil {
		t.Fatal(err)
	}
	r := base.Call(w, shard.CiteResolveVerb, "work/f.md", "pipes/findings.md")
	if r.Exit != 2 || len(r.Printed) != 0 || !strings.Contains(string(r.PrintedErr), "cannot read subject file: pipes/findings.md") {
		t.Errorf("a fifo as subject file: exit %d\n%s%s", r.Exit, r.Printed, r.PrintedErr)
	}
	r = base.Call(w, shard.CiteResolveVerb, "work/f.md")
	if r.Exit != 0 || !strings.HasPrefix(string(r.Printed), "cited-paths: 1 subject file(s), 1 cited, 1 found,") {
		t.Errorf("a regular subject file: exit %d\n%s%s", r.Exit, r.Printed, r.PrintedErr)
	}
	if len(*opened) != 0 {
		t.Errorf("opened what is no regular file: %q", *opened)
	}
}
