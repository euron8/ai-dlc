package round

import (
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// A path the mark writes its marker under is read back by every wait and by the gate, so a path that ends a line is
// refused and not quoted: a quote would print on one line and still leave the marker unreadable. Every character
// that ends a line is refused, and a tab alone ends no line and passes.
//
// The refusing names are the ones a test keyed on a line feed alone let through: a carriage return, an escape, and
// the two characters a document ends a line with that are not a line feed. Each is held beside a path that ends no
// line and is marked, so the refusal is keyed on the line end and not on an unusual name.
func TestWaitMarkRefusesEveryPathThatEndsALine(t *testing.T) {
	basetest.Beside(t)
	for _, row := range []struct {
		name string
		path string
		exit int
	}{
		{"a carriage return", "a\rb", 2},
		{"an escape", "a\x1bb", 2},
		{"a next line", "a\u0085b", 2},
		{"a line separator", "a\u2028b", 2},
		{"a paragraph separator", "a\u2029b", 2},
		{"a blank", "a b", 0},
		{"a tab", "a\tb", 0},
		{"a letter outside ASCII", "séance", 0},
	} {
		t.Run(row.name, func(t *testing.T) {
			w, c := basetest.World(t)
			file := tWaitPut(t, w, tWaitPlanning("s9")+"/"+row.path+".md", "## F-1\nbody\n")
			want := tWaitRealWant{exit: 2, cause: waitMarkCauseUsage, says: "holds a line end"}
			if row.exit == 0 {
				want = tWaitRealWant{}
			}
			tWaitRealMark(t, row.name, w, c, WaitSeatToken, []string{file, "s9", "seat", "2", "findings=0"}, want)
		})
	}
}

// oddLostFS is a file system whose answer for a place cannot be read names a path that ends a line.
type oddLostFS struct{ base.FS }

func (oddLostFS) Lstat(string) (base.Info, error) {
	return base.Info{}, errors.New("no answer for a\npath")
}

// A refusal of a path that cannot be placed says why on one line. The error it names carries the path, and the
// mark's own convention for an error is to flatten it before it reaches the line, as it does at ten other places.
func TestWaitMarkSaysAnUnplaceablePathOnOneLine(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t)
	file := tWaitPut(t, w, "notes/x.md", "body\n")
	w.FS = oddLostFS{w.FS}
	at := len(c.Stderr())
	res := tWaitMarkCall(w, []string{file, "s9", "seat", "2", "findings=0"})
	said := c.Stderr()[at:]
	if res.Exit != 2 || res.Values[WaitValueRefused] != waitMarkCauseFile {
		t.Fatalf("exit %d, cause %q, want 2 %q:\n%s", res.Exit, res.Values[WaitValueRefused], waitMarkCauseFile, said)
	}
	if !strings.Contains(said, "cannot be placed") {
		t.Fatalf("the refusal does not say the path could not be placed:\n%s", said)
	}
	if n := strings.Count(said, "\n"); n != 1 {
		t.Errorf("the refusal holds %d line end(s), want 1:\n%s", n, said)
	}

	// The same refusal where the error names no line end prints as it does today, flattened and unquoted.
	w2, c2 := basetest.World(t)
	file2 := tWaitPut(t, w2, "notes/x.md", "body\n")
	w2.FS = plainLostFS{w2.FS}
	at = len(c2.Stderr())
	res = tWaitMarkCall(w2, []string{file2, "s9", "seat", "2", "findings=0"})
	said = c2.Stderr()[at:]
	if res.Exit != 2 || res.Values[WaitValueRefused] != waitMarkCauseFile {
		t.Fatalf("exit %d, cause %q, want 2 %q:\n%s", res.Exit, res.Values[WaitValueRefused], waitMarkCauseFile, said)
	}
	want := "FAIL: " + WaitMarkVerb + ": '" + file2 + "' cannot be placed: no answer. Nothing was written.\n"
	if said != want {
		t.Errorf("a plain error:\n got %q\nwant %q", said, want)
	}
}

// plainLostFS is a file system whose answer for a place cannot be read names no path and ends no line.
type plainLostFS struct{ base.FS }

func (plainLostFS) Lstat(string) (base.Info, error) { return base.Info{}, errors.New("no answer") }

// A marker field is sealed into the file and read back by every wait, so the parse refuses a field that ends a
// line, and refuses every character that ends a line and not only a carriage return or a line feed. Each refusing
// field is held beside a field that ends no line, which the parse must take and keep byte for byte.
func TestWaitMarkParseRefusesEveryFieldThatEndsALine(t *testing.T) {
	for _, row := range []struct {
		name, word string
		refused    bool
	}{
		{"a carriage return", "s9 seat a\rb", true},
		{"an escape", "s9 seat a\x1bb", true},
		{"a next line", "s9 seat a\u0085b", true},
		{"a line separator", "s9 seat a\u2028b", true},
		{"a paragraph separator", "s9 seat a\u2029b", true},
		{"a blank", "s9 seat a b", false},
		{"a tab", "s9 seat a\tb", false},
		{"a letter outside ASCII", "s9 seat séance", false},
	} {
		t.Run(row.name, func(t *testing.T) {
			m, why := waitMarkParse([]string{"notes/x.md", "s9", "seat", row.word, "findings=0"})
			if row.refused {
				if why == "" {
					t.Errorf("a marker field holding %q was taken, and would have been sealed into the file", row.word)
				}
				return
			}
			if why != "" {
				t.Fatalf("a marker field that ends no line was refused: %s", why)
			}
			// The field stands in the marker as it was given: nothing was quoted, folded or dropped.
			if want := "s9 seat " + row.word; m.Fields != want {
				t.Errorf("the marker's fields are %q, want %q", m.Fields, want)
			}
		})
	}
}

// oddFaultFS fails one thing that is asked of one path: its write, the look at it, or the at-th look at it that
// follows no link, counted in n.
type oddFaultFS struct {
	base.FS
	write, stat, lstat string
	at                 int
	n                  *int
	err                error
}

func (f oddFaultFS) WriteFile(path string, data []byte, mode uint32) error {
	if path == f.write {
		return f.err
	}
	return f.FS.WriteFile(path, data, mode)
}

func (f oddFaultFS) Stat(path string) (base.Info, error) {
	if path == f.stat {
		return base.Info{}, f.err
	}
	return f.FS.Stat(path)
}

func (f oddFaultFS) Lstat(path string) (base.Info, error) {
	if path == f.lstat {
		if *f.n++; *f.n == f.at {
			return base.Info{}, f.err
		}
	}
	return f.FS.Lstat(path)
}

// oddFaults are an error that ends a line inside its words, and one that does not, each with the words a refusal
// shows for it.
var oddFaults = []struct {
	err   error
	shown string
}{
	{errors.New("no answer for a\npath"), "no answer for a path"},
	{errors.New(`no answer for "a" path`), `no answer for "a" path`},
}

// A file that cannot be replaced is refused on one line, whatever the error says.
func TestWaitMarkSaysAnUnwrittenFileOnOneLine(t *testing.T) {
	basetest.Beside(t)
	for _, fault := range oddFaults {
		w, c := basetest.World(t)
		file := tWaitPut(t, w, "notes/x.md", "body\n")
		w.FS = oddFaultFS{FS: w.FS, write: file, err: fault.err}
		at := len(c.Stderr())
		res := tWaitMarkCall(w, []string{file, "s9", "seat", "2", "findings=0"})
		want := "FAIL: " + WaitMarkVerb + ": cannot replace " + file + ": " + fault.shown + ". Nothing was written.\n"
		if said := c.Stderr()[at:]; res.Exit != 2 || res.Values[WaitValueRefused] != waitMarkCauseFile || said != want {
			t.Errorf("exit %d, cause %q, said\n%q, want 2 %q\n%q", res.Exit, res.Values[WaitValueRefused], said, waitMarkCauseFile, want)
		}
	}
}

// So is a file of a second worktree when the main checkout's state directory cannot be looked at.
func TestWaitMarkSaysAnUnseenStateDirectoryOnOneLine(t *testing.T) {
	const text = "### F-1\ntext\n"
	f := newTWaitMain(t, "s7/x-repair.md")
	state := tWaitState(f.w)
	for _, fault := range oddFaults {
		f.put(t, text, text, f.own)
		w := f.in
		w.FS = oddFaultFS{FS: w.FS, stat: state, err: fault.err}
		at := len(f.c.Stderr())
		res := tWaitMarkCall(w, []string{WaitMarkRepairFlag, f.file, "1"})
		want := "the main checkout's state directory " + state + " cannot be looked at: " + fault.shown + ". Repair that, then mark again. Nothing was written.\n"
		if said := f.c.Stderr()[at:]; res.Exit != 2 || res.Values[WaitValueRefused] != waitMarkCauseEnv || !strings.HasSuffix(said, want) || strings.Count(said, "\n") != 1 {
			t.Errorf("exit %d, cause %q, said\n%q, want 2 %q and one line that ends in\n%q", res.Exit, res.Values[WaitValueRefused], said, waitMarkCauseEnv, want)
		}
	}
}

// The mark places its file more than once: when it checks it and again when it rehearses the write. Each look at the
// file is failed in turn, in a run of its own, until a run makes fewer looks; every refusal to place it is one line.
func TestWaitMarkSaysEveryPlaceFaultOnOneLine(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t)
	under := w.FS
	for _, fault := range oddFaults {
		placed := 0
		for k := 1; ; k++ {
			file, n := tWaitPut(t, w, "notes/x.md", "body\n"), 0
			w.FS = oddFaultFS{FS: under, lstat: file, at: k, n: &n, err: fault.err}
			at := len(c.Stderr())
			res := tWaitMarkCall(w, []string{file, "s9", "seat", "2", "findings=0"})
			if n < k {
				break
			}
			said := c.Stderr()[at:]
			if !strings.Contains(said, "cannot be placed: ") {
				continue
			}
			placed++
			if want := "' cannot be placed: " + fault.shown + ". Nothing was written.\n"; res.Exit != 2 || !strings.HasSuffix(said, want) || strings.Count(said, "\n") != 1 {
				t.Errorf("look %d: exit %d, said\n%q, want 2 and one line that ends in\n%q", k, res.Exit, said, want)
			}
		}
		if placed < 2 {
			t.Errorf("%v: %d refusal(s) to place the file, want one from the check and one from the rehearsal", fault.err, placed)
		}
	}
}

// A field that is no text is refused in words of its own, which the refusal of a line end, that would take the same
// bytes, must not come before. A field that ends a line is refused as one, and a plain field is taken.
func TestWaitMarkParseTellsNoTextFromALineEnd(t *testing.T) {
	const noText = "a marker field is no text: it holds a NUL byte or bytes that are not UTF-8."
	const ends = "a marker field is empty or carries a character that ends a line."
	for _, row := range []struct{ word, why string }{
		{"a\x00b", noText}, {"a\xffb", noText}, {"a\nb", ends}, {"a\rb", ends}, {"", ends}, {"ab", ""},
	} {
		if _, why := waitMarkParse([]string{"notes/x.md", "s9", "seat", row.word, "findings=0"}); why != row.why {
			t.Errorf("%q: %q, want %q", row.word, why, row.why)
		}
	}
}

// A tab ends no line, so it is the odd character a marked path can still hold, and the line that says a file is
// marked quotes it, for a seat's mark and for a repair's.
func TestWaitMarkQuotesATabInTheMarkedLine(t *testing.T) {
	basetest.Beside(t)
	const name = "a\tb.md"
	for _, args := range [][]string{{name, "s", "t", "1", "findings=0"}, {WaitMarkRepairFlag, name, "1"}} {
		w, _ := basetest.World(t)
		tWaitPut(t, w, name, "body\n")
		r := base.Call(w, WaitMarkVerb, args...)
		if want := WaitWordMarked + ` "a\tb.md" -- `; r.Exit != 0 || !strings.HasPrefix(string(r.Printed), want) {
			t.Errorf("%q: exit %d, printed %q, want it to open with %q; said %q", args, r.Exit, r.Printed, want, r.PrintedErr)
		}
	}
}

// A path that is plain as given and leads through a link into an odd directory is refused, and the refusal names the
// path that is odd. One that leads into a directory with a tab in its name goes on to the check of where a link
// leads, whose refusal names the stored path quoted.
func TestWaitMarkNamesTheOddPathBehindALink(t *testing.T) {
	basetest.Beside(t)
	for _, row := range []struct{ dir, before, shown, after string }{
		{"p\x1bq", "the path '\"", `p\x1bq/`, "\"' holds a line end"},
		{"p\tq", "leads through a link to, \"", `p\tq/`, "\", and its own spelling"},
	} {
		w, c := basetest.World(t)
		file := tWaitPut(t, w, row.dir+"/"+tWaitPlanning("s7/shards/stories-p1/1.md"), "x\n")
		link := tWaitRealLink(t, filepath.Dir(file), "link")
		want := row.before + w.Root + "/" + row.shown + tWaitPlanning("s7/shards/stories-p1/1.md") + row.after
		tWaitRealMark(t, strconv.Quote(row.dir), w, c, WaitSeatToken, []string{link + "/1.md", "s", "t", "1", "findings=0"},
			tWaitRealWant{exit: 2, cause: waitMarkCauseUsage, says: want})
	}
}
