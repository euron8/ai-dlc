package base

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// readsBesideTests is what a test program may read before its tests begin or after they end, by package and by what begins it, with the reason. Package testing
// logs what is read while m.Run runs, and `release go-test` rests a pass on that log: what is read before or after is seen by nobody.
var readsBesideTests = map[string]string{
	"internal/base TestMain os.OpenFile":          "only in a copy of the program that a test starts",
	"internal/base TestMain os.ReadFile":          "only in a copy of the program that a test starts",
	"internal/base TestMain os.Readlink":          "only in a copy of the program that a test starts",
	"internal/base TestMain os.Stat":              "only in a copy of the program that a test starts",
	"internal/basetest TestMain filepath.WalkDir": "only the temporary directories of its shared repositories, to remove them",
	"internal/basetest TestMain os.Lstat":         "only the temporary directories of its shared repositories, to remove them",
	"internal/basetest init filepath.WalkDir":     "only the user's own temporary directory",
	"internal/basetest init os.Lstat":             "only the user's own temporary directory",
	"internal/basetest init os.ReadDir":           "only the user's own temporary directory",
	"internal/extract var os.ReadFile":            "TestSpokenIsReadInATestToo reads it again",
	"internal/record TestMain base.RealWorld":     "only in a copy of the program that a test starts",
	"internal/update TestMain share.Out":          "TestSharesFit asks it again",
}

// calledToRead is the calls by which a file is read, by package; "" is package base itself.
var calledToRead = map[string][]string{
	"os":       {"Open", "OpenFile", "OpenRoot", "OpenInRoot", "ReadFile", "ReadDir", "Stat", "Lstat", "Readlink", "DirFS", "CopyFS"},
	"filepath": {"Walk", "WalkDir", "Glob"},
	"parser":   {"ParseFile", "ParseDir"},
	"exec":     {"Command", "CommandContext"},
	"base":     {"RealWorld", "OSFS", "OSRun", "OSRunEnv", "OSRunExits"},
	"share":    {"Tests", "Check", "Out"},
}

// readBeside is what the given files of one package read before their tests begin or after they end, each as "<what begins it> <call>": init, TestMain, and the value of a package variable, with the functions of these files that they call. It does not see a call of a method, a function handed on by
// its name, a function literal in what a variable's value calls, which is taken for one that a test runs later, or what a function of another package reads that is not in calledToRead.
func readBeside(pkg string, files []*ast.File) []string {
	funcs, found := map[string]*ast.FuncDecl{}, map[string]bool{}
	for _, f := range files {
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Body != nil && fn.Name.Name != "init" {
				funcs[fn.Name.Name] = fn
			}
		}
	}
	var walk func(from string, at ast.Node, kept bool, seen map[string]bool)
	walk = func(from string, at ast.Node, kept bool, seen map[string]bool) {
		ast.Inspect(at, func(n ast.Node) bool {
			if _, literal := n.(*ast.FuncLit); literal && kept {
				return false // a function that a variable keeps runs when a test calls it
			}
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			switch fn := call.Fun.(type) {
			case *ast.FuncLit:
				walk(from, fn.Body, false, seen)
			case *ast.SelectorExpr:
				if x, ok := fn.X.(*ast.Ident); ok && slices.Contains(calledToRead[x.Name], fn.Sel.Name) {
					found[from+" "+x.Name+"."+fn.Sel.Name] = true
				}
			case *ast.Ident:
				if pkg == "base" && slices.Contains(calledToRead["base"], fn.Name) {
					found[from+" "+fn.Name] = true
				} else if body := funcs[fn.Name]; body != nil && !seen[fn.Name] {
					seen[fn.Name] = true
					walk(from, body.Body, kept, seen)
				}
			}
			return true
		})
	}
	for _, f := range files {
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Recv != nil || d.Body == nil {
					continue
				}
				switch d.Name.Name {
				case "init":
					walk("init", d.Body, false, map[string]bool{})
				case "TestMain":
					walk("TestMain", d.Body, false, map[string]bool{})
				}
			case *ast.GenDecl:
				if d.Tok == token.VAR {
					walk("var", d, true, map[string]bool{})
				}
			}
		}
	}
	return slices.Sorted(maps.Keys(found))
}

func TestNothingIsReadBesideTheTests(t *testing.T) {
	t.Parallel()
	for src, want := range map[string]string{
		`func init() { os.ReadFile("x") }`:                                                                 "init os.ReadFile",
		`func TestMain(m *testing.M) { help(); m.Run() }; func help() { os.Stat("x") }`:                    "TestMain os.Stat",
		`func TestMain(m *testing.M) { if a { m.Run() }; os.Open("x"); os.Exit(m.Run()) }`:                 "TestMain os.Open",
		`func TestMain(m *testing.M) { code := m.Run(); os.ReadDir("x"); os.Exit(code) }`:                  "TestMain os.ReadDir",
		`func TestMain(m *testing.M) { os.MkdirTemp("", "x"); m.Run() }`:                                   "",
		`var x = must(os.ReadFile("x"))`:                                                                   "var os.ReadFile",
		`var x = load(); func load() int { filepath.Glob("*"); return 1 }`:                                 "var filepath.Glob",
		`var x = keep(); func keep() any { return sync.OnceValue(func() int { os.Stat("x"); return 1 }) }`: "",
		`var x = func() int { os.Stat("x"); return 1 }()`:                                                  "var os.Stat",
		`var x = sync.OnceValue(func() int { os.Stat("x"); return 1 })`:                                    "",
		`func TestA(t *testing.T) { os.Stat("x"); init2() }; func init2() { os.Open("x") }`:                "",
		`func (x y) init() { os.Open("x") }`:                                                               "",
	} {
		f, err := parser.ParseFile(token.NewFileSet(), "x_test.go", "package x; "+src, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(readBeside("x", []*ast.File{f}), "|"); got != want {
			t.Errorf("%s: %q, want %q", src, got, want)
		}
	}
	root, fset, by := moduleRoot(t), token.NewFileSet(), map[string][]*ast.File{}
	for _, rel := range goFiles(t, root, func(rel string) bool {
		return strings.HasSuffix(rel, "_test.go") || path.Dir(rel) == "internal/basetest" // the kit's own files are part of every test program
	}) {
		f, err := parser.ParseFile(fset, filepath.Join(root, rel), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		by[path.Dir(rel)] = append(by[path.Dir(rel)], f)
	}
	left := maps.Clone(readsBesideTests)
	for dir, files := range by {
		for _, read := range readBeside(path.Base(dir), files) {
			if at := fmt.Sprint(dir, " ", read); readsBesideTests[at] == "" {
				t.Errorf("%s: read outside m.Run, where nothing logs it: a pass of the package would not know of it", at)
			} else {
				delete(left, at)
			}
		}
	}
	for at := range left {
		t.Errorf("readsBesideTests names %s, which reads nothing any more", at)
	}
}
