package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// reviewSeatsWrite writes files under the directory the caller stands in.
func reviewSeatsWrite(t *testing.T, w base.World, files map[string]string) {
	t.Helper()
	for name, text := range files {
		p := filepath.Join(w.Cwd, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// Must-not 22, 23
func TestReviewSeats(t *testing.T) {
	done := "text\n" + reviewSeatsMark + "\n"
	for name, opts := range map[string][]basetest.Option{
		"distribution":   nil,
		"installed":      {basetest.Installed()},
		"a subdirectory": {basetest.Installed(), basetest.In("sub")},
	} {
		w, c := basetest.World(t, opts...)
		reviewSeatsWrite(t, w, map[string]string{"seats/a.md": done, "seats/b.md": done, "seats/c.md": reviewSeatsMark + "\ntext\n", "seats/e.md": ""})
		if err := os.Mkdir(filepath.Join(w.Cwd, "seats/d.md"), 0o755); err != nil {
			t.Fatal(err)
		}
		res := ReviewSeats(w, []string{"seats", "a.md", "seats/b.md", filepath.Join(w.Cwd, "seats/a.md")})
		want := "JOINED a.md\nJOINED seats/b.md\nJOINED " + filepath.Join(w.Cwd, "seats/a.md") + "\nSEATS examined=3 joined=3 redispatch=0\n"
		if res.Exit != 0 || c.Stdout() != want || res.Values["redispatch"] != "" {
			t.Errorf("%s: %+v %q", name, res, c.Stdout())
		}
		before := len(c.Stdout())
		res = ReviewSeats(w, []string{"seats", "a.md", "c.md", "d.md", "e.md", "none.md"})
		want = "JOINED a.md\nREDISPATCH c.md\nREDISPATCH d.md\nREDISPATCH e.md\nREDISPATCH none.md\nSEATS examined=5 joined=1 redispatch=4\n"
		if res.Exit != 1 || c.Stdout()[before:] != want || res.Values["redispatch"] != "c.md d.md e.md none.md" {
			t.Errorf("%s: %+v %q", name, res, c.Stdout()[before:])
		}
	}
}

// Must-not 22: a file by the seat's name where the caller stands is the seat's, finished or not.
func TestReviewSeatsAsGivenFirst(t *testing.T) {
	done := reviewSeatsMark + "\n"
	for _, c := range []struct {
		here, there string
		exit        int
	}{{"text\n", done, 1}, {done, "text\n", 0}} {
		w, _ := basetest.World(t)
		reviewSeatsWrite(t, w, map[string]string{"a.md": c.here, "seats/a.md": c.there})
		if res := ReviewSeats(w, []string{"seats", "a.md"}); res.Exit != c.exit {
			t.Errorf("%q here, %q there: %+v", c.here, c.there, res)
		}
	}
}

// Must-not 22: a seat that cannot be looked at or read ends the call before any line, wherever it is looked for.
func TestReviewSeatsUnseen(t *testing.T) {
	for _, at := range []string{"b.md", "seats/b.md"} {
		w, c := basetest.World(t)
		reviewSeatsWrite(t, w, map[string]string{"seats/a.md": reviewSeatsMark + "\n"})
		if err := os.Symlink("b.md", filepath.Join(w.Cwd, at)); err != nil {
			t.Fatal(err)
		}
		if res := ReviewSeats(w, []string{"seats", "a.md", "b.md"}); res.Exit != 2 || c.Stdout() != "" || !strings.Contains(c.Stderr(), "the seat b.md cannot be read") {
			t.Errorf("a link loop at %s: %+v %q %q", at, res, c.Stdout(), c.Stderr())
		}
	}
	w, c := basetest.World(t)
	reviewSeatsWrite(t, w, map[string]string{"seats/a.md": reviewSeatsMark + "\n", "plain": ""})
	real := w.FS
	w.FS = reviewSeatsNoRead{real, "seats/a.md"}
	if res := ReviewSeats(w, []string{"seats", "none.md", "a.md"}); res.Exit != 2 || c.Stdout() != "" || !strings.Contains(c.Stderr(), "the seat a.md cannot be read") {
		t.Errorf("no permission: %+v %q %q", res, c.Stdout(), c.Stderr())
	}
	w.FS = real
	if res := ReviewSeats(w, []string{"seats", "a.md", "none.md", "plain/x.md"}); res.Exit != 1 || res.Values["redispatch"] != "none.md plain/x.md" {
		t.Errorf("not there: %+v %q", res, c.Stderr())
	}
}

// reviewSeatsNoRead gives no permission to read one file.
type reviewSeatsNoRead struct {
	base.FS
	path string
}

func (n reviewSeatsNoRead) ReadFile(p string) ([]byte, error) {
	if p == n.path {
		return nil, os.ErrPermission
	}
	return n.FS.ReadFile(p)
}

// Must-not 22, 34: a missing directory or an empty list is never a join.
func TestReviewSeatsCannotRun(t *testing.T) {
	w, c := basetest.World(t)
	reviewSeatsWrite(t, w, map[string]string{"seats/a.md": reviewSeatsMark + "\n", "a.md": reviewSeatsMark + "\n",
		"seats/-x.md": reviewSeatsMark + "\n", "-y.md": reviewSeatsMark + "\n", "-d/a.md": reviewSeatsMark + "\n"})
	for _, args := range [][]string{nil, {"seats"}, {"none", "a.md"}, {"a.md", "a.md"}, {"seats", ""}, {"", "a.md"},
		{"seats", "a.md", "-x.md"}, {"seats", "-y.md"}, {"-d", "a.md"}} {
		said := len(c.Stderr())
		if res := ReviewSeats(w, args); res.Exit != 2 || c.Stdout() != "" || len(c.Stderr()) == said {
			t.Errorf("%q: %+v %q", args, res, c.Stdout())
		}
	}
	for _, args := range [][]string{{"seats", "./-x.md", "./-y.md"}, {"./-d", "a.md"}} {
		if res := ReviewSeats(w, args); res.Exit != 0 {
			t.Errorf("%q: %+v %q", args, res, c.Stderr())
		}
	}
}
