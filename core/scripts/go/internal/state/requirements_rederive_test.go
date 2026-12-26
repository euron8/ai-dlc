package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func requirementsRederivePut(t *testing.T, w base.World, rel, content string) string {
	t.Helper()
	p := filepath.Join(w.Root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func requirementsRederiveGet(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// requirementsRederiveDoc is a document with one derived block for each command and recorded output. The first
// command is at line 4, each next one 5 lines on.
func requirementsRederiveDoc(pairs ...string) string {
	b := "# Doc  \n\n"
	for i := 0; i < len(pairs); i += 2 {
		b += requirementsRederiveTicks + "derived\n$ " + pairs[i] + "\n" + pairs[i+1] + "\n" + requirementsRederiveTicks + "\n\n"
	}
	return b + "tail"
}

const requirementsRederiveData = "alpha\nbeta\nalpha gamma\n"

// The recorded output becomes what the command prints now, from a caller at the root and from one below it that
// names the file relatively (must-not 30, 33): another file of that relative name under the root is not touched.
func TestRequirementsRederiveFixes(t *testing.T) {
	storySideBySide(t)
	for _, c := range []struct {
		name, arg string
		opts      []basetest.Option
	}{
		{"at the root", "low/spec.md", nil},
		{"installed", "low/spec.md", []basetest.Option{basetest.Installed()}},
		{"below the root", "spec.md", []basetest.Option{basetest.In("low")}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, ctl := basetest.World(t, c.opts...)
			requirementsRederivePut(t, w, "data.txt", requirementsRederiveData)
			old := requirementsRederiveDoc("grep -c alpha data.txt", "9", "grep -c beta data.txt", "1", "grep alpha data.txt", "old")
			p := requirementsRederivePut(t, w, "low/spec.md", old)
			other := requirementsRederivePut(t, w, "spec.md", old)
			if err := os.Chmod(p, 0o600); err != nil {
				t.Fatal(err)
			}
			if exit := base.RunProgram(w, "p", []string{"requirements", "rederive", c.arg}); exit != 0 {
				t.Fatalf("exit %d: %s", exit, ctl.Stderr())
			}
			want := requirementsRederiveDoc("grep -c alpha data.txt", "2", "grep -c beta data.txt", "1", "grep alpha data.txt", "alpha\nalpha gamma")
			if got := requirementsRederiveGet(t, p); got != want {
				t.Errorf("got %q", got)
			}
			if requirementsRederiveGet(t, other) != old {
				t.Error("a file the caller did not name was changed")
			}
			if st, _ := os.Stat(p); st.Mode().Perm() != 0o600 {
				t.Errorf("mode %v", st.Mode())
			}
			if got, want := ctl.Stdout(), "REDERIVED "+c.arg+":14\nREDERIVED "+c.arg+":4\n"; got != want {
				t.Errorf("printed %q, want %q", got, want)
			}
		})
	}
}

// A file with nothing stale is not written.
func TestRequirementsRederiveNothingStale(t *testing.T) {
	storySideBySide(t)
	w, ctl := basetest.World(t)
	requirementsRederivePut(t, w, "data.txt", requirementsRederiveData)
	requirementsRederivePut(t, w, "d.md", requirementsRederiveDoc("grep -c alpha data.txt", "2"))
	w.FS = requirementsRederiveNoWrite{w.FS, t}
	if r := RequirementsRederive(w, []string{"d.md"}); r.Exit != 0 || ctl.Stdout()+ctl.Stderr() != "" {
		t.Errorf("exit %d, %q %q", r.Exit, ctl.Stdout(), ctl.Stderr())
	}
}

type requirementsRederiveNoWrite struct {
	base.FS
	t *testing.T
}

func (n requirementsRederiveNoWrite) WriteFile(p string, data []byte, mode uint32) error {
	n.t.Errorf("wrote %s: %q", p, data)
	return n.FS.WriteFile(p, data, mode)
}

// Must-not 30: a document with a NUL byte anywhere is refused before a command of any file runs.
func TestRequirementsRederiveNUL(t *testing.T) {
	storySideBySide(t)
	stale := requirementsRederiveDoc("grep -c alpha data.txt", "9")
	for name, doc := range map[string]string{
		"the opening line of a fence": strings.Replace(stale, "derived\n", "derived\x00\n", 1),
		"a recorded output":           requirementsRederiveDoc("cat nul.bin", "a\x00b"),
		"outside a fence":             stale + "\x00",
	} {
		w, ctl := basetest.World(t)
		requirementsRederivePut(t, w, "data.txt", requirementsRederiveData)
		requirementsRederivePut(t, w, "nul.bin", "a\x00b\n")
		good := requirementsRederivePut(t, w, "good.md", stale)
		bad := requirementsRederivePut(t, w, "d.md", doc)
		if r := RequirementsRederive(w, []string{"good.md", "d.md"}); r.Exit != 2 || ctl.Stdout() != "" || !strings.Contains(ctl.Stderr(), "d.md: holds a NUL byte") {
			t.Errorf("%s: exit %d, %q %q", name, r.Exit, ctl.Stdout(), ctl.Stderr())
		}
		if requirementsRederiveGet(t, good) != stale || requirementsRederiveGet(t, bad) != doc {
			t.Errorf("%s: a file was written", name)
		}
		if r := RequirementsRederive(w, []string{"good.md"}); r.Exit != 0 || ctl.Stdout() != "REDERIVED good.md:4\n" {
			t.Errorf("without the byte: exit %d, %q", r.Exit, ctl.Stdout())
		}
	}
}

// Must-not 30: a fence that cannot be repaired leaves the whole file with its starting bytes, one that can be
// repaired beside it included, and no command that is not admitted runs.
func TestRequirementsRederiveStillStale(t *testing.T) {
	storySideBySide(t)
	for _, c := range []struct{ name, command, output, skipped string }{
		{"not admitted", "touch ran.txt", "x", "SKIPPED d.md:4 its command may not be run"},
		{"failed", "cat gone.txt", "x", "SKIPPED d.md:4 its command failed with exit status 1"},
		{"a git comparison that could not open a file", "git diff data.txt /nosuch", "x", "SKIPPED d.md:4 its command failed with exit status 1"},
		{"failed before a stage that found nothing", "grep alpha gone.txt | grep -c .", "x", "SKIPPED d.md:4 its command failed with exit status 1"},
		{"failed before a stage that stopped it", "cat gone.txt data.txt | head -1", "x", "SKIPPED d.md:4 its command failed with exit status"},
		{"no match, then a program", "grep zeta data.txt | sed s/a/b/", "x", "SKIPPED d.md:4 its command failed with exit status 1"},
		{"reads its input", "cat", "x", "SKIPPED d.md:4 "},
		{"output that would open a command", "cat dollar.txt", "x", "SKIPPED d.md:4 its output holds a line"},
		{"output with a NUL byte", "cat nul.bin", "x", "SKIPPED d.md:4 its output holds a NUL byte"},
		{"output that names its own size", "wc -c d.md", "x", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, ctl := basetest.World(t)
			requirementsRederivePut(t, w, "data.txt", requirementsRederiveData)
			requirementsRederivePut(t, w, "dollar.txt", "$ x\n")
			requirementsRederivePut(t, w, "nul.bin", "a\x00b\n")
			start := requirementsRederiveDoc(c.command, c.output, "grep -c alpha data.txt", "9")
			p := requirementsRederivePut(t, w, "d.md", start)
			good := requirementsRederivePut(t, w, "good.md", requirementsRederiveDoc("grep -c alpha data.txt", "9"))
			r := RequirementsRederive(w, []string{"d.md", "good.md"})
			if r.Exit != 1 || r.Values[RequirementsRederiveStaleKey] != "d.md" {
				t.Errorf("exit %d, values %v", r.Exit, r.Values)
			}
			if got := requirementsRederiveGet(t, p); got != start {
				t.Errorf("the file was left as %q", got)
			}
			if got := requirementsRederiveGet(t, good); got != requirementsRederiveDoc("grep -c alpha data.txt", "2") {
				t.Errorf("the second file was left as %q", got)
			}
			if !strings.Contains(ctl.Stderr(), c.skipped) || !strings.Contains(ctl.Stderr(), "STILL-STALE d.md (restored)\n") {
				t.Errorf("printed %q", ctl.Stderr())
			}
			if ctl.Stdout() != "REDERIVED good.md:4\n" {
				t.Errorf("printed %q", ctl.Stdout())
			}
			if _, err := os.Stat(filepath.Join(w.Root, "ran.txt")); err == nil {
				t.Error("a command that is not admitted ran")
			}
		})
	}
}

// A block the check cannot read leaves the file stale, and named; no match is an answer.
func TestRequirementsRederiveGrammarAndNoMatch(t *testing.T) {
	storySideBySide(t)
	w, ctl := basetest.World(t)
	requirementsRederivePut(t, w, "data.txt", requirementsRederiveData)
	open := requirementsRederivePut(t, w, "open.md", requirementsRederiveTicks+"derived\n$ grep -c alpha data.txt\n2\n")
	start := requirementsRederiveGet(t, open)
	if r := RequirementsRederive(w, []string{"open.md"}); r.Exit != 1 || requirementsRederiveGet(t, open) != start || !strings.Contains(ctl.Stderr(), "SKIPPED open.md:1 ") {
		t.Errorf("exit %d: %s", r.Exit, ctl.Stderr())
	}
	none := requirementsRederivePut(t, w, "none.md", requirementsRederiveDoc("grep zeta data.txt", "zeta", "grep -c zeta data.txt", "4"))
	if r := RequirementsRederive(w, []string{"none.md"}); r.Exit != 0 {
		t.Fatalf("exit %d: %s", r.Exit, ctl.Stderr())
	}
	want := strings.Replace(requirementsRederiveDoc("grep zeta data.txt", "zeta", "grep -c zeta data.txt", "0"), "\nzeta\n", "\n", 1)
	if got := requirementsRederiveGet(t, none); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Must-not 34: no file, or one that is not there, does no work on any file.
func TestRequirementsRederiveUsage(t *testing.T) {
	storySideBySide(t)
	w, ctl := basetest.World(t)
	requirementsRederivePut(t, w, "data.txt", requirementsRederiveData)
	start := requirementsRederiveDoc("grep -c alpha data.txt", "9")
	p := requirementsRederivePut(t, w, "d.md", start)
	locked := requirementsRederivePut(t, w, "locked.md", start)
	if err := os.Chmod(locked, 0o444); err != nil {
		t.Fatal(err)
	}
	w.Run = func(c base.Cmd) base.Out { t.Errorf("ran %q", c.Argv); return base.Out{} }
	for _, args := range [][]string{nil, {"d.md", "gone.md"}, {"d.md", "gone/x.md"}, {"d.md", "."}, {"d.md", ""}, {"d.md", "locked.md"}} {
		if r := RequirementsRederive(w, args); r.Exit != 2 {
			t.Errorf("%q: exit %d", args, r.Exit)
		}
	}
	if requirementsRederiveGet(t, p) != start || requirementsRederiveGet(t, locked) != start || ctl.Stdout() != "" {
		t.Error("work was done")
	}
}

// A check or a command that does not run to completion is Exit 2, never stale, and the file has its starting
// bytes: at the first check, at the command, and at the check of the rewritten file.
func TestRequirementsRederiveUnrunWorld(t *testing.T) {
	storySideBySide(t)
	for _, c := range []struct {
		name string
		late func(changed bool, runs int) bool // when the command does not end
	}{
		{"the first check", func(_ bool, runs int) bool { return runs == 1 }},
		{"the command", func(changed bool, runs int) bool { return !changed && runs == 2 }},
		{"the check after", func(changed bool, _ int) bool { return changed }},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, ctl := basetest.World(t)
			requirementsRederivePut(t, w, "data.txt", requirementsRederiveData)
			start := requirementsRederiveDoc("grep -c alpha data.txt", "9")
			p := requirementsRederivePut(t, w, "d.md", start)
			run, runs, fired := w.Run, 0, false
			w.Run = func(cmd base.Cmd) base.Out {
				if len(cmd.Stdin) > 0 { // the run of the command itself, not the reading of its words
					runs++
					if c.late(requirementsRederiveGet(t, p) != start, runs) {
						fired = true
						return base.Out{Err: base.ErrTimeout}
					}
				}
				if cmd.Timeout > 120*time.Second {
					t.Errorf("a limit of %v", cmd.Timeout)
				}
				return run(cmd)
			}
			r := RequirementsRederive(w, []string{"d.md"})
			if !fired || r.Exit != 2 || r.Values != nil {
				t.Errorf("fired %v, exit %d, values %v", fired, r.Exit, r.Values)
			}
			if requirementsRederiveGet(t, p) != start {
				t.Error("the file was left changed")
			}
			if strings.Contains(ctl.Stderr(), "STILL-STALE") || !strings.Contains(ctl.Stderr(), "d.md: no verdict") || ctl.Stdout() != "" {
				t.Errorf("printed %q %q", ctl.Stdout(), ctl.Stderr())
			}
		})
	}
}

// Must-not 30: the exit function runs once the file has been rewritten, and the file ends with its starting
// bytes: before the check that follows, and before a second rewrite, which must not be made.
func TestRequirementsRederiveExit(t *testing.T) {
	storySideBySide(t)
	one := requirementsRederiveDoc("grep -c alpha data.txt", "9")
	two := requirementsRederiveDoc("grep -c alpha data.txt", "9", "grep -c beta data.txt", "9")
	for _, c := range []struct{ name, start string }{{"before the check", one}, {"before a second rewrite", two}} {
		t.Run(c.name, func(t *testing.T) {
			w, ctl := basetest.World(t)
			requirementsRederivePut(t, w, "data.txt", requirementsRederiveData)
			p := requirementsRederivePut(t, w, "d.md", c.start)
			var atExit []func(base.World)
			w.AtExit = func(f func(base.World)) { atExit = append(atExit, f) }
			side, run, fired := w, w.Run, false
			w.FS = requirementsRederiveWatched{w.FS, func() {
				if fired {
					t.Error("the verb wrote the file after the exit function had run")
				}
			}}
			w.Run = func(cmd base.Cmd) base.Out {
				if !fired && requirementsRederiveGet(t, p) != c.start {
					fired = true
					for _, f := range atExit {
						f(side)
					}
					if requirementsRederiveGet(t, p) != c.start {
						t.Error("the exit function did not put the file back")
					}
				}
				return run(cmd)
			}
			r := RequirementsRederive(w, []string{"d.md"})
			if !fired || len(atExit) != 1 || r.Exit == 0 || ctl.Stdout() != "" {
				t.Errorf("fired %v, %d exit functions, exit %d, printed %q", fired, len(atExit), r.Exit, ctl.Stdout())
			}
			if got := requirementsRederiveGet(t, p); got != c.start {
				t.Errorf("the file ended as %q", got)
			}
		})
	}
}

// requirementsRederiveWatched calls before ahead of every write of the verb.
type requirementsRederiveWatched struct {
	base.FS
	before func()
}

func (f requirementsRederiveWatched) WriteFile(p string, data []byte, mode uint32) error {
	f.before()
	return f.FS.WriteFile(p, data, mode)
}

// A file reached through a link is rewritten where it is, and the link stays.
func TestRequirementsRederiveLink(t *testing.T) {
	storySideBySide(t)
	w, ctl := basetest.World(t)
	requirementsRederivePut(t, w, "data.txt", requirementsRederiveData)
	p := requirementsRederivePut(t, w, "low/real.md", requirementsRederiveDoc("grep -c alpha data.txt", "9"))
	link := filepath.Join(w.Root, "d.md")
	if err := os.Symlink("low/real.md", link); err != nil {
		t.Fatal(err)
	}
	if r := RequirementsRederive(w, []string{"d.md"}); r.Exit != 0 {
		t.Fatalf("exit %d: %s", r.Exit, ctl.Stderr())
	}
	if st, err := os.Lstat(link); err != nil || st.Mode()&os.ModeSymlink == 0 {
		t.Error("the link was replaced")
	}
	if requirementsRederiveGet(t, p) != requirementsRederiveDoc("grep -c alpha data.txt", "2") {
		t.Error("the file was not rewritten")
	}
}

// Must-not 30: output that is not UTF-8 text, printed now or recorded in the file, gives no verdict: exit 2, the file
// as it was, and the next file is worked on.
func TestRequirementsRederiveOutputBytes(t *testing.T) {
	storySideBySide(t)
	for name, start := range map[string]string{
		"printed":  requirementsRederiveDoc("cat bad.bin", "x", "grep -c alpha data.txt", "9"),
		"recorded": requirementsRederiveDoc("grep -c alpha data.txt", "a\xc3b"),
	} {
		w, ctl := basetest.World(t)
		requirementsRederivePut(t, w, "data.txt", requirementsRederiveData)
		requirementsRederivePut(t, w, "bad.bin", "a\xc3b\n")
		p := requirementsRederivePut(t, w, "d.md", start)
		requirementsRederivePut(t, w, "good.md", requirementsRederiveDoc("grep -c alpha data.txt", "9"))
		r := RequirementsRederive(w, []string{"d.md", "good.md"})
		if r.Exit != 2 || r.Values != nil || requirementsRederiveGet(t, p) != start {
			t.Errorf("%s: exit %d, values %v, the file %q", name, r.Exit, r.Values, requirementsRederiveGet(t, p))
		}
		if !strings.Contains(ctl.Stderr(), "d.md: no verdict") || strings.Contains(ctl.Stderr(), "STILL-STALE") || ctl.Stdout() != "REDERIVED good.md:4\n" {
			t.Errorf("%s: printed %q %q", name, ctl.Stdout(), ctl.Stderr())
		}
	}
}
