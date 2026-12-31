package gate

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// What the tests share so that no row makes its own repository or asks git twice what cannot change.

// copyTree copies a directory with its modes and times. The place may hold files already.
func copyTree(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		at := filepath.Join(to, strings.TrimPrefix(p, from))
		if d.IsDir() {
			return os.MkdirAll(at, 0o755)
		}
		st, err := d.Info()
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if err := os.WriteFile(at, data, st.Mode().Perm()|0o200); err != nil {
			return err
		}
		return os.Chtimes(at, st.ModTime(), st.ModTime())
	})
	if err != nil {
		t.Fatal(err)
	}
}

// keepTree puts a copy of a directory where the whole test run can read it. A file of the project's own that names
// the directory would be wrong in every copy, so that fails.
func keepTree(t *testing.T, dir string) string {
	t.Helper()
	kept, err := os.MkdirTemp("", "gate-made-") // in the run's own directory, which TestMain removes
	if err != nil {
		t.Fatal(err)
	}
	copyTree(t, dir, kept)
	err = filepath.WalkDir(kept, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.Contains(p, "/.git/") || strings.HasSuffix(p, "/.git") {
			return err
		}
		if data, err := os.ReadFile(p); err != nil || strings.Contains(string(data), dir) {
			t.Errorf("%s names its project's directory (%v)", p, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return kept
}

func cloneRun(r record.GateRun) record.GateRun {
	r.Repaired = slices.Clone(r.Repaired)
	r.Judgment, r.Stories, r.Rows, r.Ext = slices.Clone(r.Judgment), slices.Clone(r.Stories), slices.Clone(r.Rows), slices.Clone(r.Ext)
	return r
}

var (
	fixedRev  = regexp.MustCompile(`\A[0-9a-f]{40}(?:\^\{commit\}|:.*|\.\.\.?[0-9a-f]{40})?\z`)
	fixedLine = regexp.MustCompile(`\A[0-9a-f]{40}(?::.*)?\z`)
)

// fixedOptions are the options a fixed question may carry, by git's command: none of them makes git read more.
var fixedOptions = map[string][]string{
	"cat-file":   {"--batch", "--batch-check"},
	"diff":       {"--name-only", "--name-status", "--numstat", "--raw", "-U0", "-z", "--no-color", "--no-ext-diff", "--no-relative", "--no-renames", "--no-textconv"},
	"ls-tree":    {"--full-tree", "--name-only", "-r", "-z"},
	"merge-base": {"--is-ancestor"},
	"rev-list":   {"--count", "--no-merges"},
	"rev-parse":  {"--quiet", "--verify", "-q"},
}

// fixedPlaces ask where a repository stands. No test that remembers answers moves, makes or removes one between two
// questions about it.
var fixedPlaces = []string{"--absolute-git-dir", "--git-common-dir", "--git-dir", "--is-shallow-repository", "--show-toplevel"}

// fixedSettings are the settings a fixed question may be asked under: they say how git prints, not what it reads.
var fixedSettings = []string{"core.quotePath=off", "log.showSignature=false"}

// fixedQuestion says whether a git command asks only about objects it names by their full ids, or where the
// repository stands: its answer is the same whenever it is asked. A command that also reads HEAD, a ref, the index or the worktree is not one.
// Its loop over git's options is the policy of which a fixed question may carry, not a reader of the subcommand: basetest.Answers has that one.
func fixedQuestion(argv []string, stdin string) bool {
	if len(argv) == 0 || argv[0] != "git" {
		return false
	}
	args := argv[1:]
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		if args[0] == "-C" && len(args) > 1 {
			args = args[1:]
		} else if args[0] == "-c" && len(args) > 1 && slices.Contains(fixedSettings, args[1]) {
			args = args[1:]
		} else if args[0] != "--no-replace-objects" && args[0] != "--literal-pathspecs" {
			return false
		}
		args = args[1:]
	}
	if len(args) == 0 {
		return false
	}
	places, others := 0, 0
	for _, a := range args[1:] {
		if slices.Contains(fixedPlaces, a) {
			places++
		} else if a != "--path-format=absolute" {
			others++
		}
	}
	if args[0] == "rev-parse" && places > 0 && others == 0 {
		return true
	}
	verb, revs := args[0], 0
	for _, a := range args[1:] {
		if a == "--" {
			break
		}
		switch {
		case strings.HasPrefix(a, "-"):
			if !slices.Contains(fixedOptions[verb], a) {
				return false
			}
		case fixedRev.MatchString(a):
			revs++
			if strings.Contains(a, "..") {
				revs++
			}
		case verb == "cat-file" && a == "blob":
		default:
			return false
		}
	}
	switch verb {
	case "diff", "merge-base":
		return revs == 2 // of one commit, diff compares the worktree
	case "rev-parse", "ls-tree", "rev-list", "show":
		return revs > 0
	case "cat-file":
		if revs > 0 {
			return true
		}
		lines := strings.Split(strings.TrimSuffix(stdin, "\n"), "\n")
		return !slices.ContainsFunc(lines, func(l string) bool { return !fixedLine.MatchString(l) })
	}
	return false
}

// rememberFixed is run, with a fixed question asked of git once. Only an answer is remembered: a commit that is not
// there yet can come.
func rememberFixed(run func(base.Cmd) base.Out) func(base.Cmd) base.Out {
	known := map[string]base.Out{}
	return func(c base.Cmd) base.Out {
		if !fixedQuestion(c.Argv, string(c.Stdin)) || c.OutputFile != "" || c.Stdout != nil || c.Stderr != nil {
			return run(c)
		}
		key := strings.Join(slices.Concat([]string{c.Dir}, c.Argv, []string{""}, c.Env, []string{""}, c.Unset, []string{"", string(c.Stdin)}), "\x00")
		out, ok := known[key]
		if !ok {
			out = run(c)
			if out.Err != nil || out.Exit != 0 && !(out.Exit == 1 && slices.Contains(c.Argv, "merge-base")) || strings.Contains(string(out.Stdout), " missing\n") {
				return out
			}
			known[key] = out
		}
		out.Stdout, out.Stderr = slices.Clone(out.Stdout), slices.Clone(out.Stderr)
		return out
	}
}

func TestFixedQuestions(t *testing.T) {
	a, b := strings.Repeat("a", 40), strings.Repeat("b", 40)
	for cmd, want := range map[string]bool{
		"git rev-parse --verify --quiet " + a + "^{commit}": true, "git rev-parse HEAD": false, "git rev-parse --show-toplevel": true, "git rev-parse --show-toplevel HEAD": false,
		"git rev-parse --verify HEAD^{commit}": false, "git rev-parse --show-prefix " + a: false,
		"git diff --name-only " + a + " " + b + " --": true, "git diff --name-only " + a + " --": false, "git diff --cached " + a: false,
		"git diff --cached " + a + " " + b: false, "git rev-list --all " + a: false, "git rev-list --count --no-merges " + a + ".." + b: true, "git ls-tree -t " + a: false,
		"git -C /x diff " + a + ".." + b + " -- HEAD": true, "git diff " + a + " HEAD": false, "git diff": false,
		"git merge-base --is-ancestor " + a + " " + b: true, "git merge-base --is-ancestor " + a + " main": false,
		"git cat-file blob " + a: true, "git cat-file blob :a": false, "git cat-file --batch": false,
		"git show " + a + ":a b": false, "git ls-tree -r -z " + a: true, "git log " + a: false, "git status": false, "git -c log.showSignature=false ls-tree " + a: true, "git -c log.showSignature=false rev-parse HEAD": false,
		"git rev-parse --path-format=absolute --git-common-dir": true, "git rev-parse --path-format=absolute": false,
		"git --no-replace-objects --literal-pathspecs -c log.showSignature=false rev-parse --path-format=absolute --show-toplevel --git-common-dir": true,
		"git rev-parse --path-format=absolute --show-toplevel --git-common-dir HEAD":                                                                false,
		"git -c x=y diff " + a + " " + b: false,
		"cat " + a:                       false,
	} {
		if got := fixedQuestion(strings.Split(cmd, " "), ""); got != want {
			t.Errorf("%s: %v", cmd, got)
		}
	}
	for in, want := range map[string]bool{a + "\n" + b + ":x y\n": true, a + "\nHEAD:x\n": false} {
		if got := fixedQuestion([]string{"git", "cat-file", "--batch-check"}, in); got != want {
			t.Errorf("%q: %v", in, got)
		}
	}
	asked, exit := 0, 128
	run := rememberFixed(func(base.Cmd) base.Out { asked++; return base.Out{Exit: exit, Stdout: []byte("x")} })
	ask := func(argv ...string) base.Out { return run(base.Cmd{Argv: argv}) }
	ask("git", "ls-tree", a)
	exit = 0
	ask("git", "ls-tree", a).Stdout[0] = 'y'
	if out := ask("git", "ls-tree", a); asked != 2 || string(out.Stdout) != "x" {
		t.Errorf("asked %d times, %q: a failure is asked again, an answer is not, and nobody changes it", asked, out.Stdout)
	}
	for _, c := range []base.Cmd{{OutputFile: "x"}, {Stdout: &bytes.Buffer{}}, {Stderr: &bytes.Buffer{}}} {
		before := asked
		c.Argv = []string{"git", "ls-tree", a}
		if run(c); asked != before+1 {
			t.Errorf("%+v was not asked: its answer goes elsewhere", c)
		}
	}
	for _, c := range []base.Cmd{{Env: []string{"X"}}, {Unset: []string{"X"}}, {Unset: []string{"X", "Y"}}} {
		before := asked
		c.Argv = []string{"git", "ls-tree", a}
		if run(c); asked != before+1 {
			t.Errorf("%+v was not asked: it is another question", c)
		}
		if run(c); asked != before+1 {
			t.Errorf("%+v was asked twice", c)
		}
	}
	asked = 2
	ask("git", "rev-parse", "HEAD")
	if ask("git", "rev-parse", "HEAD"); asked != 4 {
		t.Errorf("HEAD was asked %d times", asked-2)
	}
}
