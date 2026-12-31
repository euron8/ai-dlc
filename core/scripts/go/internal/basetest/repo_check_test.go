package basetest

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest/routine"
	"ai-dlc/internal/record"
)

func TestWhatMakesARepository(t *testing.T) {
	for line, want := range map[string]string{
		"git init":                                  "init",
		"git init -q --bare x":                      "init",
		"/usr/bin/git init-db":                      "init-db",
		"git -c a.b=c -C dir clone x y":             "clone",
		"git --git-dir=x --work-tree y clone a b":   "clone",
		"git --no-pager --git-dir x worktree add y": "worktree add",
		"git submodule --quiet add x y":             "submodule add",
		"git worktree list":                         "",
		"git worktree remove add":                   "",
		"git submodule update --init":               "",
		"git add init":                              "",
		"git -C clone status":                       "",
		"git -c":                                    "",
		"git":                                       "",
		"":                                          "",
		"sh init":                                   "",
		"git commit -m clone":                       "",
	} {
		if got := makesRepository(strings.Fields(line)); got != want {
			t.Errorf("%q: %q, want %q", line, got, want)
		}
	}
}

func TestTheRefusalOfAHelper(t *testing.T) {
	want := "git worktree add started past the World: call basetest.MadeByGit (docs/go-unit-standards.md 5.10)"
	if got := MakeRefusal([]string{"git", "-C", "dir", "worktree", "add", "y"}); got != want {
		t.Errorf("a command that makes a worktree: %q, want %q", got, want)
	}
	if got := MakeRefusal([]string{"git", "status"}); got != "" {
		t.Errorf("a command that makes no repository: %q, want %q", got, "")
	}
}

// aMaker is a function of the program that calls what it is handed. These tests take it for one that has git make a repository.
const aMaker = "ai-dlc/internal/record.TranscriptEachLine"

// program runs f as that function does.
func program(f func()) { record.TranscriptEachLine([]byte("x\n"), func(int, []byte) { f() }) }

func deep(n int, f func()) {
	if n == 0 {
		f()
		return
	}
	deep(n-1, f)
}

type aKit struct{}

func (*aKit) made(f func()) { func() { f() }() }

func (*aKit) madeNot(f func()) { f() }

func (*aKit) keeps(f func()) func() { return func() { f() } }

func TestWhoStartedIt(t *testing.T) {
	ask := func(start func(f func())) (s starter) {
		done := make(chan bool)
		start(func() { s = startedBy([]string{aMaker}, []string{"(*aKit).made", "(*aKit).keeps"}); close(done) })
		<-done
		return s
	}
	wrap := func(f func()) func() { return func() { f() } }
	kit := &aKit{}
	for name, c := range map[string]struct {
		program, kit bool
		start        func(f func())
	}{
		"the test":                         {false, false, func(f func()) { f() }},
		"a wrapper of the test":            {false, false, func(f func()) { wrap(f)() }},
		"the test, deep":                   {false, false, func(f func()) { deep(200, f) }},
		"a goroutine of the test":          {false, false, func(f func()) { go f() }},
		"the test, below this kit":         {false, false, func(f func()) { routine.Stops(f) }},
		"the program":                      {true, false, program},
		"the program, deep":                {true, false, func(f func()) { program(func() { deep(200, f) }) }},
		"the program, below this kit":      {true, false, func(f func()) { routine.Stops(func() { program(f) }) }},
		"the program, by a test's wrapper": {true, false, func(f func()) { program(wrap(f)) }},
		"a listed kit, from a closure":     {false, true, kit.made},
		"what a listed kit handed out":     {false, true, func(f func()) { kit.keeps(f)() }},
		"the test, below package base": {false, false, func(f func()) {
			e := base.NewExits()
			e.AtExit(func(base.World) { f() })
			e.Run()
		}},
		"the test, by another function of the program": {false, false, func(f func()) { record.DispatchUnfenced("x", func(string) { f() }) }},
		"a function whose name goes on":                {false, false, kit.madeNot},
		"the program, through a listed kit":            {true, true, func(f func()) { program(func() { kit.made(f) }) }},
	} {
		if s := ask(c.start); s.program != c.program || s.kit != c.kit {
			t.Errorf("%s: program %v kit %v, want %v %v", name, s.program, s.kit, c.program, c.kit)
		}
	}
	if atMain.program || !slices.Contains(atMain.names, "TestMain") {
		t.Errorf("TestMain: %+v", atMain)
	}
	t.Run("sub", func(t *testing.T) {
		if ask(func(f func()) { f() }).program {
			t.Error("a subtest is laid on the program")
		}
	})
	t.Cleanup(func() {
		if ask(func(f func()) { f() }).program {
			t.Error("a cleanup is laid on the program")
		}
	})
}

func TestTheWorldRefusesARepository(t *testing.T) {
	clone, status := base.Cmd{Argv: []string{"git", "clone", "a", "b"}}, base.Cmd{Argv: []string{"git", "status"}}
	excused := clone
	excused.Env = []string{"A=1", leave, "B=2"}
	listed := makerList{tests: []string{"TestX"}, kits: []string{"(*aKit).made"}}
	self := func(f func()) { f() }
	for name, c := range map[string]struct {
		list  makerList
		cmd   base.Cmd
		by    func(func())
		lists bool
		runs  bool
	}{
		"the test clones":              {makerList{}, clone, self, false, false},
		"the test asks":                {makerList{}, status, self, false, true},
		"the program clones":           {makerList{}, clone, program, false, true},
		"MadeByGit":                    {makerList{}, excused, self, false, true},
		"a listed test":                {listed, clone, self, false, true},
		"another test is listed":       {makerList{tests: []string{"TestXY", "Test"}}, clone, self, false, false},
		"a listed kit":                 {makerList{kits: listed.kits}, clone, (&aKit{}).made, false, true},
		"a list that cannot be read":   {makerList{tests: listed.tests, err: errors.New("no")}, clone, self, false, false},
		"the listing, of a test":       {listed, clone, self, true, true},
		"the listing, of the program":  {listed, clone, program, true, true},
		"the listing, of a listed kit": {listed, clone, (&aKit{}).made, true, true},
	} {
		t.Run(name, func(t *testing.T) {
			var ran []base.Cmd
			said := 0
			g := guard{list: c.list, makers: []string{aMaker}, test: "TestX", word: &word{}, errorf: func(string, ...any) { said++ }}
			if c.lists {
				g.listTo = filepath.Join(t.TempDir(), "list")
			}
			var out base.Out
			c.by(func() {
				out = g.run(func(c base.Cmd) base.Out { ran = append(ran, c); return base.Out{} })(c.cmd)
			})
			if (len(ran) == 1) != c.runs || (out.Err == nil) != c.runs || (said == 0) != c.runs {
				t.Fatalf("ran %d, %v, said %d; want it to run: %v", len(ran), out.Err, said, c.runs)
			}
			if c.runs && name == "MadeByGit" && !slices.Equal(ran[0].Env, []string{"A=1", "B=2"}) {
				t.Errorf("the command sees %q", ran[0].Env)
			}
			text, _ := os.ReadFile(g.listTo)
			want := map[string]string{"the listing, of a test": makersDir + "\tTestX\tclone\t\tTest", "the listing, of a listed kit": makersDir + "\tTestX\tclone\tkit\t"}[name]
			if !strings.HasPrefix(string(text), want) || want == "" && len(text) > 0 || want != "" && !strings.HasSuffix(string(text), "\n") {
				t.Errorf("written down %q, want %q", text, want)
			}
		})
	}
	if !slices.Equal(excused.Env, []string{"A=1", leave, "B=2"}) {
		t.Errorf("the caller's command was changed: %q", excused.Env)
	}
}

func TestReadMakers(t *testing.T) {
	at := filepath.Join(t.TempDir(), "list")
	if l := readMakers(at); l.err != nil || l.tests != nil || l.kits != nil {
		t.Errorf("no list: %+v", l)
	}
	if l := readMakers(filepath.Dir(at)); l.err == nil {
		t.Error("a list that cannot be read is no empty one")
	}
	if err := os.WriteFile(at, []byte("# why\nTestA\nkit (*b).c\n\nTestD\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if l := readMakers(at); fmt.Sprint(l) != "{[TestA TestD] [(*b).c] <nil>}" {
		t.Errorf("%v", l)
	}
}

// World gives every test the check: this one's start of git is written down under its name.
func TestTheCheckIsOn(t *testing.T) {
	list := filepath.Join(t.TempDir(), "list")
	t.Setenv(base.ListMakersEnv, list)
	t.Run("sub", func(t *testing.T) {
		w, _ := World(t)
		w.Run(base.Cmd{Argv: []string{"git", "init", "-q", filepath.Join(t.TempDir(), "x")}})
	})
	if text, err := os.ReadFile(list); err != nil || !strings.HasPrefix(string(text), makersDir+"\tTestTheCheckIsOn\tinit\t\t") {
		t.Errorf("%q, %v", text, err)
	}
}

// The check stands in the Run of a World and in the one that an exit function is handed, and a repository made by MadeByGit has leave.
func TestAWorldsRunIsJudged(t *testing.T) {
	w, _ := World(t)
	at := filepath.Join(t.TempDir(), "made")
	MadeByGit(t, w, "", GitsOwnMaking, "init", "-q", at)
	if _, err := os.Stat(filepath.Join(at, ".git", "HEAD")); err != nil {
		t.Error(err)
	}
	said := 0
	g := guard{test: "TestX", word: &word{}, errorf: func(string, ...any) { said++ }}
	root := filepath.Dir(at)
	home := t.TempDir()
	exits := base.NewExits()
	w, _, err := worldOver(root, home, config{}, exits, g.run, root)
	if err != nil {
		t.Fatal(err)
	}
	if out := w.Run(base.Cmd{Argv: []string{"git", "init", "-q", at + "2"}}); out.Err == nil || said != 1 {
		t.Errorf("%+v, said %d", out, said)
	}
	w.AtExit(nil)
	w.AtExit(func(side base.World) {
		makes := func(w base.World) { w.Run(base.Cmd{Argv: []string{"git", "init", "-q", at + "2"}}) }
		makes(side)
		side.AtExit(makes)
	})
	if panics := exits.Run(); len(panics) > 0 || said != 3 {
		t.Errorf("at exit: %q, said %d", panics, said)
	}
	if _, err := os.Stat(at + "2"); err == nil {
		t.Error("git ran")
	}
}

// makerWords says whether the arguments or elements of n are a git command that makes a repository.
func makerWords(n ast.Node) bool {
	var of []ast.Expr
	switch n := n.(type) {
	case *ast.CallExpr:
		of = n.Args
	case *ast.CompositeLit:
		of = n.Elts
	}
	var words []string
	for _, e := range of {
		word := ""
		if l, ok := e.(*ast.BasicLit); ok {
			word, _ = strconv.Unquote(l.Value)
		}
		words = append(words, word)
	}
	made := slices.Contains(words, "init") || slices.Contains(words, "clone")
	if i := slices.Index(words, "worktree"); i >= 0 && i+1 < len(words) && words[i+1] == "add" {
		return true
	}
	return made && slices.ContainsFunc(words, func(w string) bool { return strings.HasPrefix(w, "-") })
}

// Every function of the program that spells such a command is in programMakers, and nothing else is.
func TestTheProgramsMakers(t *testing.T) {
	var spell []string
	files, err := filepath.Glob("../*/*.go")
	if err != nil || len(files) < 100 {
		t.Fatalf("%d files, %v", len(files), err)
	}
	for _, at := range files {
		pkg := filepath.Base(filepath.Dir(at))
		if strings.HasSuffix(at, "_test.go") || pkg == "basetest" {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), at, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			name := "a variable of " + at
			if d, ok := d.(*ast.FuncDecl); ok {
				name = d.Name.Name
				if d.Recv != nil {
					name = "(" + types.ExprString(d.Recv.List[0].Type) + ")." + name
				}
			}
			found := false
			ast.Inspect(d, func(n ast.Node) bool { found = found || makerWords(n); return true })
			if found {
				spell = append(spell, "ai-dlc/internal/"+pkg+"."+name)
			}
		}
	}
	slices.Sort(spell)
	want := slices.Sorted(slices.Values(programMakers))
	if !slices.Equal(spell, want) {
		t.Errorf("the program has %q, programMakers %q", spell, want)
	}
}
