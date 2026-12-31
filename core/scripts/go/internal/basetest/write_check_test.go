package basetest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest/routine"
	"ai-dlc/internal/basetest/share"
)

// Each command that goes by its arguments has a line on both sides.
func TestWhatChangesARepository(t *testing.T) {
	for want, lines := range map[bool][]string{
		true: {
			"add x", "commit -m status", "-c a.b=c commit", "-C log commit", "checkout x", "fetch o", "push o x", "gc", "nosuchcommand",
			"update-index --add x", "update-index -q", "hash-object -w x", "merge-file a b c", "format-patch -1", "archive -o x HEAD", "archive -ox HEAD",
			"archive --output=x HEAD", "fsck --lost-found", "apply x", "apply --check --apply x", "branch x", "branch -d x", "branch -r -d o/x", "branch --edit-description",
			"tag x", "tag -a x -m y", "tag -d x", "remote add o x", "remote -v update", "stash", "stash create", "stash push", "notes add x", "worktree add x",
			"worktree prune", "reflog expire", "submodule update", "submodule foreach x", "config a.b c", "config --unset a.b", "config edit", "config -f x a.b c", "config set a.b c",
			"config --file=x --add a.b c", "symbolic-ref HEAD x", "symbolic-ref -d x", "hook run x", "merge-tree --write-tree a b",
		},
		false: {
			"status", "-C commit status", "-c a.b=c log", "--no-pager show x", "rev-parse HEAD", "diff --cached", "ls-files -s", "--version", "-c", "",
			"update-index -q --refresh", "hash-object x", "merge-file -p a b c", "format-patch --stdout -1", "archive HEAD", "fsck", "apply --check x",
			"apply --numstat x", "branch", "branch -a", "branch --list x", "branch --show-current", "branch -r --contains x", "branch --merged=x", "tag", "tag -l x", "tag --points-at HEAD",
			"remote", "remote -v", "remote get-url o", "stash list", "stash show", "notes", "notes show x", "worktree list --porcelain", "reflog", "reflog show x",
			"submodule", "submodule status", "config a.b", "config --get a.b", "config --local -l", "config -f x a.b", "config --file=x --type bool a.b", "config get a.b",
			"symbolic-ref HEAD", "symbolic-ref -q --short HEAD", "hook list x",
		},
	} {
		for _, line := range lines {
			if got := changesRepository(append([]string{"/usr/bin/git"}, strings.Fields(line)...)); (got != "") != want {
				t.Errorf("git %s: %q, want a write: %v", line, got, want)
			}
		}
	}
	if got := changesRepository([]string{"sh", "commit"}); got != "" {
		t.Errorf("sh: %q", got)
	}
	if got := changesRepository([]string{"git", "-C", "x", "commit", "-m", "y"}); got != "commit" {
		t.Errorf("the command is named %q", got)
	}
}

func TestTheWorldRefusesAWriteWithNoWord(t *testing.T) {
	commit, status := base.Cmd{Argv: []string{"git", "commit"}}, base.Cmd{Argv: []string{"git", "status"}}
	self := func(f func()) { f() }
	for name, c := range map[string]struct {
		cmd               base.Cmd
		by                func(func())
		words, said, list bool
		runs, used        bool
		writes            string // what is written down
	}{
		"the test writes":                       {commit, self, true, false, false, false, true, ""},
		"below this kit":                        {commit, func(f func()) { routine.Stops(f) }, true, false, false, false, true, ""},
		"the word is said":                      {commit, self, true, true, false, true, true, ""},
		"the test reads":                        {status, self, true, false, false, true, false, ""},
		"the program writes":                    {commit, program, true, false, false, true, false, ""},
		"the program, over a World with a word": {commit, program, true, true, false, true, false, ""},
		"a package not converted":               {commit, self, false, false, false, true, true, ""},
		"the listing":                           {commit, self, true, false, true, true, true, "writes\t" + makersDir + "\tTestX\tcommit\tTest"},
		"the listing, not converted":            {commit, self, false, false, true, true, true, "writes\t" + makersDir + "\tTestX\tcommit\tTest"},
		"the listing, of the program":           {commit, program, true, false, true, true, false, ""},
		"the listing, the word is said":         {commit, self, true, true, true, true, true, ""},
	} {
		t.Run(name, func(t *testing.T) {
			ran, said := 0, 0
			g := guard{makers: []string{"none"}, test: "TestX", errorf: func(string, ...any) { said++ }, words: c.words, word: &word{}}
			g.word.said.Store(c.said)
			if c.list {
				g.listTo = filepath.Join(t.TempDir(), "list")
			}
			var out base.Out
			c.by(func() { out = g.run(func(base.Cmd) base.Out { ran++; return base.Out{} })(c.cmd) })
			if (ran == 1) != c.runs || (out.Err == nil) != c.runs || (said == 0) != c.runs || g.word.used.Load() != c.used {
				t.Errorf("ran %d, %v, said %d, used %v; want it to run %v, used %v", ran, out.Err, said, g.word.used.Load(), c.runs, c.used)
			}
			text, _ := os.ReadFile(g.listTo)
			if !strings.HasPrefix(string(text), c.writes) || c.writes == "" && len(text) > 0 || c.writes != "" && !strings.HasSuffix(string(text), "\n") {
				t.Errorf("written down %q, want %q", text, c.writes)
			}
		})
	}
}

// A World that took a word and was never written in is written down when its test ends, and no other.
func TestAWordThatNobodyNeeded(t *testing.T) {
	for name, c := range map[string]struct{ said, used, want bool }{
		"said":         {true, false, true},
		"said, used":   {true, true, false},
		"not said":     {false, false, false},
		"used, unsaid": {false, true, false},
	} {
		g := guard{test: "TestX", errorf: t.Errorf, word: &word{}, listTo: filepath.Join(t.TempDir(), "list")}
		g.word.said.Store(c.said)
		g.word.used.Store(c.used)
		g.listUnused()
		if text, _ := os.ReadFile(g.listTo); (string(text) == "unused\t"+makersDir+"\tTestX\n") != c.want || !c.want && len(text) > 0 {
			t.Errorf("%s: %q", name, text)
		}
	}
}

// Each call that takes a word says it for the World it is about, and no other call does. The word reaches every copy of that World.
func TestWhoSaysTheWord(t *testing.T) {
	kept := Prepare(func(*Making) error { return nil })
	plain := func(t *testing.T) (base.World, *Control) { return World(t) }
	for name, c := range map[string]struct {
		world func(t *testing.T) (base.World, *Control)
		says  bool
	}{
		"World":         {plain, false},
		"WorldToChange": {func(t *testing.T) (base.World, *Control) { return WorldToChange(t, OnlyThisTest) }, true},
		"Copy":          {func(t *testing.T) (base.World, *Control) { w, c, _ := kept.Copy(t); return w, c }, false},
		"CopyToChange":  {func(t *testing.T) (base.World, *Control) { w, c, _ := kept.CopyToChange(t, BetweenRuns); return w, c }, true},
		"EmptyAt":       {func(t *testing.T) (base.World, *Control) { w, c := World(t); EmptyAt(t, w, "x"); return w, c }, false},
		"EmptyBareAt":   {func(t *testing.T) (base.World, *Control) { w, c := World(t); EmptyBareAt(t, w, "x"); return w, c }, false},
		"EmptyAtToChange": {func(t *testing.T) (base.World, *Control) {
			w, c := World(t)
			EmptyAtToChange(t, w, "x", OnlyThisTest)
			return w, c
		}, true},
		"EmptyBareAtToChange, by a copy of the World": {func(t *testing.T) (base.World, *Control) {
			w, c := World(t)
			other := w
			other.Cwd, other.Run = w.Root, func(base.Cmd) base.Out { return base.Out{} }
			EmptyBareAtToChange(t, other, "x", OnlyThisTest)
			return w, c
		}, true},
		"MadeByGit": {func(t *testing.T) (base.World, *Control) {
			w, c := World(t)
			MadeByGit(t, w, "", GitsOwnMaking, "init", "-q", "x")
			return w, c
		}, true},
	} {
		t.Run(name, func(t *testing.T) {
			_, c1 := c.world(t)
			if c1.word.said.Load() != c.says {
				t.Errorf("said: %v", !c.says)
			}
			if _, other := World(t); other.word.said.Load() {
				t.Error("another World of the test has the word too")
			}
		})
	}
}

func TestWherePackagesAreHeld(t *testing.T) {
	for dir, want := range map[string]bool{"/x/internal/state": true, "/x/internal/state/y": false, "/x/internal/estate": false, "/x/internal/round": true, "/x/internal/unheld": false, "": false} {
		if guardIn(t, dir).words != want {
			t.Errorf("%q: %v", dir, !want)
		}
	}
	for _, p := range wordsHeldIn {
		if files, err := filepath.Glob("../../" + p + "/*_test.go"); err != nil || len(files) == 0 {
			t.Errorf("wordsHeldIn names %s, which has no tests", p)
		}
	}
	// Every package with tests is held. One that share.Table names runs the tests of internal/update.
	found := 0
	err := filepath.WalkDir("..", func(at string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "testdata" {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		found++
		p := "internal" + strings.TrimPrefix(filepath.ToSlash(filepath.Dir(at)), "..")
		below, under := strings.CutPrefix(p, "internal/update/")
		if _, shared := share.Table[below]; !(under && shared) && !slices.Contains(wordsHeldIn, p) {
			t.Errorf("%s has tests, and wordsHeldIn does not name it", p)
		}
		return nil
	})
	if err != nil || found == 0 {
		t.Errorf("walked for test files: %d found, %v", found, err)
	}
}

// Every function in passOn is one of the program's that takes git's words from its caller, so a rename or another shape fails here.
func TestTheRunnersThatPassWordsOn(t *testing.T) {
	for _, name := range passOn {
		pkg, function, _ := strings.Cut(strings.TrimPrefix(name, "ai-dlc/internal/"), ".")
		files, err := filepath.Glob("../" + pkg + "/*.go")
		if err != nil {
			t.Fatal(err)
		}
		found := slices.ContainsFunc(files, func(at string) bool {
			if strings.HasSuffix(at, "_test.go") {
				return false
			}
			f, err := parser.ParseFile(token.NewFileSet(), at, nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			return slices.ContainsFunc(f.Decls, func(d ast.Decl) bool {
				fn, ok := d.(*ast.FuncDecl)
				if !ok || fn.Recv != nil || fn.Name.Name != function {
					return false
				}
				params := fn.Type.Params.List
				_, variadic := params[len(params)-1].Type.(*ast.Ellipsis)
				return variadic
			})
		})
		if !found {
			t.Errorf("%s is no function of the program that takes git's words from its caller", name)
		}
	}
	for function, want := range map[string]bool{passOn[0]: false, passOn[0] + ".func1": false, passOn[0] + "Line": true} {
		if writesItself(function) != want {
			t.Errorf("%s: %v", function, !want)
		}
	}
}
