package update

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// retiredReleases is a release repository of five commits, the third tagged `at`, and a shallow clone of that tag (shallow). Its readers
// write nothing.
var retiredReleases = basetest.Share(func(m *basetest.Making) error {
	w := m.World
	d := w.Root
	commit := func(tree classifyFiles) {
		tree.lay(preparing{}, d)
		gitMade(w, d, "add", "-A")
		classifyCommit(preparing{}, w, d, "-qm", "next")
	}
	commit(classifyFiles{"core/fixtures/early/run.sh": "1", "core/fixtures/gone/run.sh": "1", "core/fixtures/ships/run.sh": "1",
		"core/fixtures/m[a]rk/run.sh": "1", "core/fixtures/m[a]rk/.dist-only": "", "core/fixtures/lib/x.sh": "1", "core/fixtures/lib/in/.dist-only": "",
		"core/fixtures/plain": "a file"})
	commit(classifyFiles{"core/fixtures/early/run.sh": "-"})
	commit(classifyFiles{"core/fixtures/gone/run.sh": "-"})
	gitMade(w, d, "tag", "at")
	commit(classifyFiles{"core/fixtures/ships/run.sh": "-", "core/fixtures/m[a]rk/run.sh": "-", "core/fixtures/m[a]rk/.dist-only": "-",
		"core/fixtures/lib/x.sh": "-", "core/fixtures/lib/in/.dist-only": "-", "core/fixtures/plain": "-", "core/scripts/go/go.mod": "module x\n"})
	commit(classifyFiles{"core/scripts/go/a.go": "package x\n"})
	gitMade(w, d, "clone", "-q", "--depth", "1", "--branch", "at", "file://"+d, m.Place("shallow"))
	return nil
})

// retiredHeads is the rows' status and place, without the text.
func retiredHeads(rows []string) (out []string) {
	for _, r := range rows {
		f := strings.SplitN(r, "\t", 3)
		out = append(out, f[0]+" "+f[1])
	}
	return out
}

func retiredCause(a ClassifyAnswer[ClassifyFinding]) string {
	var out []string
	for _, r := range a.Refusals {
		out = append(out, r.Cause)
	}
	return strings.Join(out, " ")
}

func TestClassifyRetiredTests(t *testing.T) {
	basetest.Beside(t)
	dw, _, places := retiredReleases.ReadOnly(t)
	d, shallow := dw.Root, places["shallow"]
	id := func(rev string) string { return git(t, dw, d, "rev-parse", rev) }
	from, theirs, overCommit, later := id("HEAD~3"), id("HEAD~2"), id("HEAD~1"), id("HEAD")

	w, _ := basetest.World(t, basetest.Installed())
	classifyFiles{"tests/fixtures/early/run.sh": "1", "tests/fixtures/gone/run.sh": "edited", "tests/fixtures/ships/run.sh": "1", "tests/fixtures/m[a]rk/run.sh": "1",
		"tests/fixtures/lib/in/f": "1", "tests/fixtures/mine/run.sh": "1", "tests/fixtures/mark/run.sh": "1", "tests/fixtures/.early/f": "1",
		"tests/fixtures/plain/f": "1", "tests/fixtures/file": "1", "tests/fixtures/my own/f": "1"}.lay(t, w.Root)
	must(t, os.Symlink("nowhere", filepath.Join(w.Root, "tests/fixtures/dangling")))
	open := func(ref string) ClassifyRefs {
		r, err := ClassifyOpen(w, d, from, ref, w.Root)
		must(t, err)
		return r
	}
	const orphan = ClassifyRetiredTest + " tests/fixtures/"
	marked := []string{orphan + "early", orphan + "gone", orphan + "lib/in", orphan + "m[a]rk", orphan + "plain"}

	r := open(theirs)
	got := ClassifyRetiredTests(w, r)
	must(t, got.Err())
	retiredPlain(t, r, got)
	heads := retiredHeads(retiredRows(got))
	old := classifyRecorded(t, 2).of(t, d, w.Root)
	for _, locale := range []string{"C", "en_US.UTF-8"} {
		shell, said, _ := retiredShell(t, old, "LC_ALL="+locale, "retired-fixtures.sh", d, theirs, w.Root)
		if h := retiredHeads(shell); !slices.Equal(h, heads) {
			t.Errorf("%s: the shell says %q %s", locale, h, said)
		}
	}
	if !slices.Equal(heads, marked) {
		t.Errorf("rows %q", heads)
	}

	// After the change-over: one row for what the last shell release shipped, and a row each for the rest.
	for _, ref := range []string{overCommit, later} {
		got := ClassifyRetiredTests(w, open(ref))
		must(t, got.Err())
		retiredPlain(t, r, got)
		want := []string{ClassifyRetiredShellTests + " tests/fixtures", orphan + "early", orphan + "gone", orphan + "m[a]rk", orphan + "plain"}
		if heads := retiredHeads(retiredRows(got)); !slices.Equal(heads, want) {
			t.Errorf("after the change-over: %q", heads)
		}
		if text := got.Rows[0].Detail; !strings.HasPrefix(text, "2 of ") || !strings.Contains(text, overCommit) {
			t.Errorf("the summary: %s", text)
		}
		if !slices.Equal(got.Notes, []string{"the shell tests of core that are still in tests/fixtures: lib, ships"}) {
			t.Errorf("notes %q", got.Notes)
		}
	}

	// A shallow clone still answers for the marked tests, and refuses the rest.
	sr, err := ClassifyOpen(w, shallow, "HEAD", "HEAD", w.Root)
	must(t, err)
	got = ClassifyRetiredTests(w, sr)
	if heads := retiredHeads(retiredRows(got)); got.State != ClassifyPartial || retiredCause(got) != "history-unavailable" || !slices.Equal(heads, []string{orphan + "lib/in", orphan + "m[a]rk"}) {
		t.Errorf("shallow: %d %q %q", got.State, retiredCause(got), heads)
	}

	// Each read that fails is a refusal, never a test core dropped or a clean answer.
	for _, c := range []struct{ word, cause string }{{"log", "history-unavailable"}, {"core/fixtures/early", "history-unavailable"}, {"--is-shallow-repository", "history-unavailable"}, {"ls-tree", "release-unreadable"}} {
		bw := w
		bw.Run = func(cmd base.Cmd) base.Out {
			if slices.Contains(cmd.Argv, c.word) {
				return base.Out{Exit: 1}
			}
			return w.Run(cmd)
		}
		br := ClassifyRefs{Dist: DistOpen(bw, d), Proj: r.Proj, Base: r.Base, Theirs: r.Theirs}
		got := ClassifyRetiredTests(bw, br)
		if got.Err() == nil || got.Clean() || !strings.Contains(retiredCause(got), c.cause) || slices.ContainsFunc(got.Rows, func(f ClassifyFinding) bool {
			return !strings.Contains(f.Detail, ".dist-only") && (c.word != "core/fixtures/early" || strings.HasSuffix(f.Path, "early"))
		}) {
			t.Errorf("git %s failing: %d %q %+v", c.word, got.State, retiredCause(got), got.Rows)
		}
	}
	at := filepath.Join(w.Root, "tests/fixtures")
	must(t, os.Chmod(at, 0o300))
	got = ClassifyRetiredTests(w, r)
	must(t, os.Chmod(at, 0o755))
	if got.Err() == nil || retiredCause(got) != "project-unreadable" {
		t.Errorf("tests that cannot be listed: %d %q", got.State, retiredCause(got))
	}

	// A project without tests, and one with a file in their place.
	empty, _ := basetest.World(t, basetest.Installed())
	for range 2 {
		er, err := ClassifyOpen(empty, d, from, theirs, empty.Root)
		must(t, err)
		if got := ClassifyRetiredTests(empty, er); !got.Clean() {
			t.Errorf("no tests: %+v", got)
		}
		put(t, empty.Root, "tests/fixtures", "a file")
	}
}

// Nothing opened, and opened with no match, are two answers; a read that fails is a third.
func TestClassifyRetiredSaysWhatItRead(t *testing.T) {
	basetest.Beside(t)
	a := retiredSkill + "steps/a.md"
	w, _, r := classifyPair(t, classifyFiles{classifyRulebookManifest: retiredManifest(t), a: "A line that goes.\n- Run: `/gone`\n"}, classifyFiles{a: "A line that comes.\n"},
		classifyFiles{retiredExt + "x.md": "nothing\n"})
	quiet := r
	quiet.Base = r.Theirs
	for name, f := range map[string]func(base.World, ClassifyRefs) ClassifyAnswer[ClassifyFinding]{"contract": ClassifyRetiredContract, "passage": ClassifyRetiredPassage} {
		if got := f(w, quiet); !got.Clean() || len(got.Notes) != 1 || !strings.Contains(got.Notes[0], "no layer file was opened") {
			t.Errorf("%s, nothing retired: %+v", name, got)
		}
		if got := f(w, r); !got.Clean() || len(got.Notes) != 1 || !strings.Contains(got.Notes[0], "checked against 1 layer file(s)") {
			t.Errorf("%s, no match: %+v", name, got)
		}
		bad := func(what, cause string, w base.World, r ClassifyRefs) {
			if got := f(w, r); got.Err() == nil || got.Clean() || retiredCause(got) != cause {
				t.Errorf("%s, %s: %d %q %q", name, what, got.State, retiredCause(got), got.Notes)
			}
		}
		must(t, os.Symlink("x.md", filepath.Join(w.Root, retiredExt+"link.md")))
		if got := f(w, r); !got.Clean() {
			t.Errorf("%s, a link to a file: %+v", name, got)
		}
		must(t, os.Remove(filepath.Join(w.Root, retiredExt+"link.md")))
		for _, at := range []string{retiredExt + "x.md", retiredExt} {
			must(t, os.Chmod(filepath.Join(w.Root, at), 0))
			cause := "project-unreadable"
			if at == retiredExt {
				cause = "layers-unreadable"
			}
			bad(at+" shut", cause, w, r)
			must(t, os.Chmod(filepath.Join(w.Root, at), 0o755))
		}
		ovr := filepath.Join(w.Root, strings.TrimSuffix(retiredOvr, "/"))
		must(t, os.Symlink("extensions", ovr))
		bad("a linked directory", "layers-unreadable", w, r)
		must(t, os.Remove(ovr))
		gone := r
		gone.Theirs = "0123456789012345678901234567890123456789"
		if got := f(w, gone); got.Err() == nil || len(got.Rows) > 0 {
			t.Errorf("%s, no such commit: %+v", name, got)
		}
	}
	w.Run = func(base.Cmd) base.Out { return base.Out{Exit: 2, Err: errors.New("no")} }
	if got := ClassifyRetiredPassage(w, r); got.Err() == nil {
		t.Errorf("no comparison: %+v", got)
	}
}

func TestClassifyRetiredKeep(t *testing.T) {
	for line, want := range map[string]string{
		"-- x": "-- x", "--x--": "--x--", "---": "", "--": "", "---- \t": "", " ---": "---", "--- a/file": "--- a/file", "- ---": "---",
		"```": "", "> - 1. ```sh": "", "~~~~": "", "```a``` b": "a b", "-\u00a0```": "-\u00a0", "1) ~~~": "", "a ```": "a", "...": "", "**": "", "# x": "", " # x": "",
		"- | x": "", "bash": "bash", "`# x`": "", "\u00c9 x": "\u00e9 x",
	} {
		if got, ok := classifyRetiredKeep(line); got != want || ok != (want != "") {
			t.Errorf("%q: %q, %v; want %q", line, got, ok, want)
		}
	}
	for text, ok := range map[string]bool{"": true, "R100\x00a\x00b\x00": true, "R100\x00a\x00b": false, "D\x00a\x00b\x00": false, "R1\x00a\x00": false} {
		if _, err := classifyRetiredRenames(text); (err == nil) != ok {
			t.Errorf("renames %q: %v", text, err)
		}
	}
}
