package update

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const (
	ignoreCross    = ".claude/skills/ai-dlc/crosswalk" + ".md"
	ignoreSmoke    = "docs/smoke-surface" + ".txt"
	ignoreTestKeys = "a: b\nconsumer_a_file: " + ignoreCross + "\nconsumer_smoke_surface_file: " + ignoreSmoke + "\n"
)

func ignoreContract() string {
	at, _ := base.MapToInstalled("core/skills/ai-dlc/layer-contract.yaml")
	return at
}

// ignoreRun calls the verb and gives, beside the result, the paths of its whole `unchecked=` lines and of its
// warnings of a hidden file.
func ignoreRun(w base.World, c *basetest.Control) (r base.Result, out, unchecked, hidden string) {
	was := len(c.Stdout())
	r = IgnoreCheck(w, nil)
	out = c.Stdout()[was:]
	var u, h []string
	for _, l := range strings.Split(out, "\n") {
		if p, ok := strings.CutPrefix(l, "unchecked="); ok {
			u = append(u, p)
		}
		if p, ok := strings.CutPrefix(l, "WARNING hidden "); ok {
			p, _, _ = strings.Cut(p, ": ")
			h = append(h, p)
		}
	}
	return r, out, strings.Join(u, "\n"), strings.Join(h, "\n")
}

// ignoreGitFails answers for git where fail says so, and runs it otherwise.
func ignoreGitFails(w base.World, fail func(args string) (base.Out, bool)) base.World {
	run := w.Run
	w.Run = func(c base.Cmd) base.Out {
		if o, ok := fail(strings.Join(c.Argv, " ")); ok {
			return o
		}
		return run(c)
	}
	return w
}

// TestIgnoreCheck holds what the verb promises a caller, on real repositories: a hidden file is a warning and
// exit 0; a file that could not be checked is exit 2 and one whole line `unchecked=<path>`, printed only when the
// list was read, was not empty and every other file was judged; any other exit 2 prints no such line.
func TestIgnoreCheck(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.WorldToChange(t, basetest.BetweenRuns, basetest.Installed())
	r := w.Root
	contract, rules := ignoreContract(), ".gitignore"
	all := append([]string{ignoreCross, ignoreSmoke}, ignoreAlways()...)
	for _, p := range all {
		put(t, r, p, "x\n")
	}
	put(t, r, contract, ignoreTestKeys)
	docs := ignoreSmoke + "\n" + ignoreAlways()[2]
	for _, x := range []struct{ name, rules, outcome, hidden string }{
		{"no rules", "", ignoreClear, ""},
		{"a pattern", "*.txt\n", ignoreHidden, ignoreSmoke},
		{"a directory above it", "docs/\n", ignoreHidden, docs},
		{"its exact path", ignoreSmoke + "\n", ignoreClear, ""},
	} {
		put(t, r, rules, x.rules)
		res, out, unchecked, hidden := ignoreRun(w, c)
		if res.Exit != 0 || res.Values["outcome"] != x.outcome || hidden != x.hidden || res.Values["hidden"] != x.hidden || unchecked != "" || res.Values["unchecked"] != "" {
			t.Errorf("%s: exit %d, %v\n%s", x.name, res.Exit, res.Values, out)
		}
	}

	// What the verb makes of each state is held by the whole runs; these ask for the state of one file.
	state := func(name string, w base.World, want, rule string) {
		t.Helper()
		if got, by, err := ignoreState(w, ignoreSmoke); err != nil || got != want || by != rule {
			t.Errorf("%s: %s, %q, %v; want %s, %q", name, got, by, err, want, rule)
		}
	}
	put(t, r, rules, "/"+ignoreSmoke+"\n")
	state("its exact path after a slash", w, ignoreExact, rules+":1:/"+ignoreSmoke)
	put(t, r, rules, ignoreSmoke+"\n*.txt\n")
	state("its exact path, then a pattern", w, ignoreHidden, rules+":2:*.txt")
	put(t, r, rules, "*.txt\n!"+ignoreSmoke+"\n")
	state("a pattern, then taken back in", w, ignoreSeen, "")

	put(t, r, rules, "*.txt\n")
	git(t, w, r, "add", "-f", ignoreSmoke)
	state("a file git tracks", w, ignoreSeen, "")
	git(t, w, r, "rm", "-q", "--cached", ignoreSmoke)

	// One file is not judged; the rest is, the hidden one too.
	odd := func(o base.Out) base.World {
		return ignoreGitFails(w, func(a string) (base.Out, bool) {
			return o, strings.Contains(a, "-q ") && strings.HasSuffix(a, "/"+ignoreCross)
		})
	}
	if res, out, unchecked, hidden := ignoreRun(odd(base.Out{Exit: 128}), c); res.Exit != 2 || unchecked != ignoreCross || res.Values["unchecked"] != ignoreCross ||
		res.Values["outcome"] != ignoreUnchecked || hidden != ignoreSmoke {
		t.Errorf("git exits 128 on one file: exit %d, %v\n%s", res.Exit, res.Values, out)
	}
	// A file git does ignore: the first question fails, or the second names no pattern.
	for _, x := range []struct {
		name, question string
		says           base.Out
		why            string
	}{{"the first question fails", "-q ", base.Out{Exit: 128}, "git check-ignore exited 128"},
		{"the second question fails", "-v ", base.Out{Exit: 128}, "git ignores it and did not name the pattern (exit 128)"},
		{"no pattern named", "-v ", base.Out{}, "git ignores it and did not name the pattern (exit 0)"}} {
		state(x.name, ignoreGitFails(w, func(a string) (base.Out, bool) {
			return x.says, strings.Contains(a, x.question) && strings.HasSuffix(a, "/"+ignoreSmoke)
		}), ignoreUnchecked, x.why)
	}
	must(t, os.Rename(filepath.Join(r, "docs"), filepath.Join(r, "real")))
	must(t, os.Symlink("real", filepath.Join(r, "docs")))
	if res, out, unchecked, _ := ignoreRun(w, c); res.Exit != 2 || unchecked != docs {
		t.Errorf("files past a link: exit %d\n%s", res.Exit, out)
	}
	must(t, os.Remove(filepath.Join(r, "docs")))
	must(t, os.Rename(filepath.Join(r, "real"), filepath.Join(r, "docs")))
	if os.Geteuid() != 0 {
		must(t, os.Chmod(filepath.Join(r, "docs"), 0o000))
		res, out, unchecked, _ := ignoreRun(w, c)
		must(t, os.Chmod(filepath.Join(r, "docs"), 0o755))
		if res.Exit != 2 || unchecked != docs {
			t.Errorf("a directory that may not be searched: exit %d\n%s", res.Exit, out)
		}
	}
	star := "docs/a*b"
	put(t, r, star, "x\n")
	put(t, r, contract, "consumer_x_file: "+star+"\n")
	if res, out, unchecked, _ := ignoreRun(w, c); res.Exit != 2 || unchecked != star {
		t.Errorf("a name git reads as a pattern: exit %d\n%s", res.Exit, out)
	}
	put(t, r, ":(top)x.txt", "x\n")
	put(t, r, contract, "consumer_x_file: :(top)x.txt\n")
	if res, out, _, hidden := ignoreRun(w, c); res.Exit != 0 || hidden != ":(top)x.txt" {
		t.Errorf("a name that opens with git's own sign: exit %d\n%s", res.Exit, out)
	}
	put(t, r, contract, ignoreTestKeys)

	must(t, os.Remove(filepath.Join(r, ignoreSmoke)))
	if res, out, _, _ := ignoreRun(w, c); res.Exit != 0 || res.Values["outcome"] != ignoreClear || !strings.Contains(out, "4 of 5 files are there") {
		t.Errorf("a file that is not there: exit %d\n%s", res.Exit, out)
	}
	must(t, os.Symlink("none", filepath.Join(r, ignoreSmoke)))
	if res, out, _, hidden := ignoreRun(w, c); res.Exit != 0 || hidden != ignoreSmoke {
		t.Errorf("a link to nothing: exit %d\n%s", res.Exit, out)
	}

	// Every other exit 2: the list or git itself failed. Nothing is on Stdout, though a file is not judged too.
	none := func(name string, w base.World) {
		t.Helper()
		was := len(c.Stderr())
		if res, out, _, _ := ignoreRun(w, c); res.Exit != 2 || out != "" || strings.Contains("\n"+c.Stderr()[was:], "\nunchecked=") || len(c.Stderr()) == was {
			t.Errorf("%s: exit %d, %q, %q", name, res.Exit, out, c.Stderr()[was:])
		}
	}
	for name, text := range map[string]string{"a list with no key": "a: b\n", "an empty list": "", "a list that is not UTF-8": "\xff\n" + ignoreTestKeys, "a value that is no path": ignoreTestKeys + "consumer_x_file: ../x\n"} {
		put(t, r, contract, text)
		none(name, w)
	}
	must(t, os.Remove(filepath.Join(r, contract)))
	none("no list", w)
	must(t, os.Mkdir(filepath.Join(r, contract), 0o755))
	none("a directory for the list", w)
	must(t, os.Remove(filepath.Join(r, contract)))
	put(t, r, contract, ignoreTestKeys)
	none("git stops running after one file is not judged", ignoreGitFails(w, func(a string) (base.Out, bool) {
		if strings.HasSuffix(a, "/"+ignoreCross) {
			return base.Out{Exit: 128}, true
		}
		return base.Out{Err: os.ErrNotExist}, strings.Contains(a, "check-ignore -q")
	}))
	none("git runs for the first question and not for the second", ignoreGitFails(w, func(a string) (base.Out, bool) {
		if strings.Contains(a, "check-ignore -q") {
			return base.Out{}, true
		}
		return base.Out{Err: os.ErrNotExist}, strings.Contains(a, "check-ignore -v")
	}))
	none("git does not run", ignoreGitFails(w, func(string) (base.Out, bool) { return base.Out{Err: os.ErrNotExist}, true }))
	none("git answers something else", ignoreGitFails(w, func(string) (base.Out, bool) { return base.Out{Stdout: []byte("yes\n")}, true }))
	aside(t, filepath.Join(r, ".git", "HEAD"), func() { none("a repository git does not take", w) })
	if res := IgnoreCheck(w, []string{"x"}); res.Exit != 2 {
		t.Errorf("an argument: exit %d", res.Exit)
	}

	aside(t, filepath.Join(r, ".git"), func() {
		if res, out, _, _ := ignoreRun(w, c); res.Exit != 0 || res.Values["outcome"] != ignoreSkipped || !strings.Contains(out, "SKIPPED") {
			t.Errorf("no repository: exit %d\n%s", res.Exit, out)
		}
	})
	git(t, w, r, "config", "--file", filepath.Join(r, ".git", "config"), "core.bare", "true")
	if res, out, _, _ := ignoreRun(w, c); res.Exit != 0 || res.Values["outcome"] != ignoreSkipped {
		t.Errorf("a bare repository: exit %d\n%s", res.Exit, out)
	}
}

func TestIgnorePopulation(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct{ name, text, want, fault string }{
		{"two keys", ignoreTestKeys, ignoreCross + " " + ignoreSmoke, ""},
		{"CR and tabs about a value", "consumer_a_file:\tx/y\t\r\n", "x/y", ""},
		{"no word in a key", "consumer__file: x\n", "x", ""},
		{"a key under another", "consumer_a_file: x\n  consumer_b_file: y\n", "x", ""},
		{"a key in a comment", "consumer_a_file: x\n# consumer_b_file: y\n", "x", ""},
		{"a key with a letter of two bytes", "consumer_a_file: x\nconsumer_\u00e9_file: y\n", "x", ""},
		{"no key", "a: b\n", "", "nothing to check"},
		{"a NUL", "x: \x00\nconsumer_a_file: x\n", "", "not UTF-8"},
		{"a byte that is not UTF-8", "x: \xff\nconsumer_a_file: x\n", "", "not UTF-8"},
		{"no value", "consumer_a_file:\n", "", "not a path below"},
		{"a value that climbs", "consumer_a_file: a/../b\n", "", "not a path below"},
		{"a value from the disk's root", "consumer_a_file: /b\n", "", "not a path below"},
		{"a control character", "consumer_a_file: a\x01b\n", "", "control character"},
		{"quotes", "consumer_a_file: \"b\"\n", "", "more than a bare path"},
		{"a comment after it", "consumer_a_file: b # c\n", "", "more than a bare path"},
		{"a no-break space", "consumer_a_file:\u00a0b\n", "", "more than a bare path"},
	} {
		got, err := ignorePopulation([]byte(c.text))
		if c.fault != "" {
			if err == nil || got != nil || !strings.Contains(err.Error(), c.fault) {
				t.Errorf("%s: %q, %v", c.name, got, err)
			}
			continue
		}
		if want := append(strings.Split(c.want, " "), ignoreAlways()...); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %q, %v", c.name, got, err)
		}
	}
}

// The list a release ships can be read, and holds a file for each of its keys.
func TestIgnorePopulationShipped(t *testing.T) {
	basetest.Beside(t)
	text, err := os.ReadFile("../../../../skills/ai-dlc/layer-contract.yaml")
	must(t, err)
	keys := 0
	for _, l := range strings.Split(string(text), "\n") {
		if strings.HasPrefix(l, "consumer_") && strings.Contains(l, "_file:") {
			keys++
		}
	}
	if got, err := ignorePopulation(text); err != nil || keys == 0 || len(got) != keys+len(ignoreAlways()) {
		t.Errorf("%d keys: %q, %v", keys, got, err)
	}
}

func TestIgnoreRule(t *testing.T) {
	basetest.Beside(t)
	for printed, want := range map[string]struct {
		rule      string
		exact, ok bool
	}{
		"r:3:docs/a\tdocs/a\n":    {"r:3:docs/a", true, true},
		"r:3:/docs/a\tdocs/a\n":   {"r:3:/docs/a", true, true},
		"r:3:docs/a:b\tdocs/a\n":  {"r:3:docs/a:b", false, true},
		"r:3:docs/*\tdocs/a\n":    {"r:3:docs/*", false, true},
		"r:3:**/docs/a\tdocs/a\n": {"r:3:**/docs/a", false, true},
		"r:3:docs/A\tdocs/a\n":    {"r:3:docs/A", false, true},
		"":                        {},
		"\tdocs/a\n":              {},
		"r:3\tdocs/a\n":           {},
		"r:3:docs/a":              {},
	} {
		if rule, exact, ok := ignoreRule(printed, "docs/a"); rule != want.rule || exact != want.exact || ok != want.ok {
			t.Errorf("%q: %q %v %v", printed, rule, exact, ok)
		}
	}
	for rel, exact := range map[string]bool{"docs/a b": true, "docs/a*": false, "#a": false, "!a": false, "a ": false, `a\b`: false} {
		if s := ignoreRemedy(rel, "r:1:x"); strings.Contains(s, "by its exact path") != exact || !strings.Contains(s, "git --literal-pathspecs add -f -- ") {
			t.Errorf("%q: %s", rel, s)
		}
	}
}
