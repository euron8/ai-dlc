package base

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// moduleRoot is the directory that holds go.mod, found by walking up from this package.
func moduleRoot(t *testing.T) string {
	t.Helper()
	d, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
			return d
		}
		if filepath.Dir(d) == d {
			t.Fatal("no go.mod above the test's directory")
		}
		d = filepath.Dir(d)
	}
}

// goFiles lists every .go file under internal/ and cmd/ that keep(rel) accepts, as paths from the module
// root. It fails the test when it finds none: a scan of nothing is not a pass.
func goFiles(t *testing.T, root string, keep func(rel string) bool) []string {
	t.Helper()
	var out []string
	for _, top := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(p, ".go") {
				return nil
			}
			rel, _ := filepath.Rel(root, p)
			rel = filepath.ToSlash(rel)
			if keep(rel) {
				out = append(out, rel)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(out) == 0 {
		t.Fatal("the scan matched no file")
	}
	return out
}

var outsideImports = map[string]bool{"os": true, "os/exec": true, "os/signal": true, "io/ioutil": true, "net": true, "syscall": true}

var outsideCalls = map[string]map[string]bool{
	"time":     {"Now": true, "Sleep": true, "After": true, "Since": true},
	"filepath": {"Walk": true, "WalkDir": true, "Glob": true, "Abs": true, "EvalSymlinks": true},
}

// outsideOffences returns what one file does that only world_os.go and world_names_darwin.go may do.
func outsideOffences(fset *token.FileSet, f *ast.File) []string {
	var out []string
	local := map[string]string{} // the name a file uses for a package -> which watched package it is
	for _, imp := range f.Imports {
		p, _ := strconv.Unquote(imp.Path.Value)
		if outsideImports[p] {
			out = append(out, fset.Position(imp.Pos()).String()+": imports "+p)
		}
		var watched string
		switch p {
		case "time":
			watched = "time"
		case "path/filepath":
			watched = "filepath"
		default:
			continue
		}
		name := watched
		if imp.Name != nil {
			name = imp.Name.Name
		}
		if name == "." {
			// A dot import makes Now and Sleep bare names, which no selector check can see.
			out = append(out, fset.Position(imp.Pos()).String()+": dot-imports "+p)
			continue
		}
		local[name] = watched
	}
	ast.Inspect(f, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		id, ok := sel.X.(*ast.Ident)
		if !ok {
			return true
		}
		if pkg, ok := local[id.Name]; ok && outsideCalls[pkg][sel.Sel.Name] {
			out = append(out, fset.Position(sel.Pos()).String()+": uses "+pkg+"."+sel.Sel.Name)
		}
		return true
	})
	return out
}

// TestOnlyWorldTouchesOutside: no file outside internal/base/world_os.go and world_names_darwin.go (the one
// question of World.FS that only this system answers) reaches the operating system or the real clock
// directly. Tests and the test kit are the only other exceptions.
func TestOnlyWorldTouchesOutside(t *testing.T) {
	root := moduleRoot(t)
	files := goFiles(t, root, func(rel string) bool {
		return rel != "internal/base/world_os.go" && rel != "internal/base/world_names_darwin.go" &&
			!strings.HasSuffix(rel, "_test.go") &&
			!strings.HasPrefix(rel, "internal/basetest/")
	})
	sawOwn := false
	for _, rel := range files {
		if rel == "internal/base/types.go" {
			sawOwn = true
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, filepath.Join(root, rel), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Errorf("%s: %v", rel, err)
			continue
		}
		for _, o := range outsideOffences(fset, f) {
			t.Errorf("only world_os.go and world_names_darwin.go may do this: %s", o)
		}
	}
	if !sawOwn {
		t.Fatal("the scan never reached internal/base/types.go, so it did not read the module")
	}
}

// cleanSurvivors are the files outside base that still clean a path as text, each with how many times and
// why that is no caller-given path on disk. A file not listed may not do it at all; a listed file does it
// exactly that often, so a row cannot outlive its subject or cover a new one.
var cleanSurvivors = map[string]struct {
	n   int
	why string
}{
	"internal/record/statefile_paths.go":       {1, "git's own answer to --git-common-dir, already refused unless absolute"},
	"internal/record/sprint_ref.go":            {5, "names inside a commit, read with git; no link is followed there"},
	"internal/record/sprint_read.go":           {1, "the World's own working directory, which the system gave"},
	"internal/record/sprint_resolve_decide.go": {5, "a story's file as a view declares it, which also names a path inside a commit; a link inside the tree before a \"..\" is read as text there (the entry's Limits say so)"},
	"internal/prov/strays_decide.go":           {1, "a home pattern from a rule file, compared with paths from the root and never opened"},
	"internal/seal/admit_decide.go":            {1, "a marker's file is judged where its text puts it, as the shell does, and only when the system opens the same file"},
	"internal/shard/cite_show_decide.go":       {1, "a cited path, refused before this when it holds a \"..\""},
}

// cleanOffences returns every place a file cleans a path as text or makes one absolute as text: path.Clean,
// filepath.Clean, filepath.Abs and filepath.Rel, under whatever names the file imports those packages
// (package base exports no such function). Such a call drops a ".." with the name before it, where the
// system follows a link first; base.PhysicalPath is what a unit calls, and World.FS is given the path as
// the caller wrote it.
func cleanOffences(fset *token.FileSet, f *ast.File) []string {
	var out []string
	local := map[string]string{}
	for _, imp := range f.Imports {
		p, _ := strconv.Unquote(imp.Path.Value)
		if p != "path" && p != "path/filepath" {
			continue
		}
		watched := filepath.Base(p)
		name := watched
		if imp.Name != nil {
			name = imp.Name.Name
		}
		if name == "." {
			out = append(out, fset.Position(imp.Pos()).String()+": dot-imports "+p)
			continue
		}
		local[name] = watched
	}
	ast.Inspect(f, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		id, ok := sel.X.(*ast.Ident)
		if !ok {
			return true
		}
		switch pkg := local[id.Name]; {
		case (pkg == "path" || pkg == "filepath") && sel.Sel.Name == "Clean",
			pkg == "filepath" && (sel.Sel.Name == "Abs" || sel.Sel.Name == "Rel"):
			out = append(out, fset.Position(sel.Pos()).String()+": uses "+pkg+"."+sel.Sel.Name)
		}
		return true
	})
	return out
}

// TestNoUnitCleansAPath: outside package base no file makes a path absolute as text or cleans one, a
// *_decide.go file included, but for the listed calls. What this cannot see: a path cleaned by path.Join,
// filepath.Join, path.Dir or filepath.Dir, which every unit uses on paths of its own.
func TestNoUnitCleansAPath(t *testing.T) {
	root := moduleRoot(t)
	files := goFiles(t, root, func(rel string) bool {
		return (strings.HasPrefix(rel, "internal/") || strings.HasPrefix(rel, "cmd/")) && !strings.HasPrefix(rel, "internal/base/") && !strings.HasSuffix(rel, "_test.go")
	})
	sawUnit := false
	found := map[string]int{}
	for _, rel := range files {
		if rel == "internal/record/named.go" {
			sawUnit = true
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, filepath.Join(root, rel), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Errorf("%s: %v", rel, err)
			continue
		}
		for _, o := range cleanOffences(fset, f) {
			if _, listed := cleanSurvivors[rel]; listed && strings.HasSuffix(o, ".Clean") {
				found[rel]++
				continue
			}
			t.Errorf("a path is resolved by the system, with base.PhysicalPath or through World.FS, never cleaned as text: %s", o)
		}
	}
	for rel, s := range cleanSurvivors {
		if found[rel] != s.n {
			t.Errorf("%s cleans a path %d time(s), and is listed for %d (%s): change the file or the row", rel, found[rel], s.n, s.why)
		}
	}
	if !sawUnit {
		t.Fatal("the scan never reached internal/record/named.go, so it did not read the units")
	}
}

// The scanner on written sources, both ways.
func TestCleanScanner(t *testing.T) {
	for _, c := range []struct {
		label, src string
		want       int
	}{
		{"path.Clean", "package p\nimport \"path\"\nvar _ = path.Clean(\"a\")\n", 1},
		{"filepath.Clean", "package p\nimport \"path/filepath\"\nvar _ = filepath.Clean(\"a\")\n", 1},
		{"filepath.Abs", "package p\nimport \"path/filepath\"\nvar _, _ = filepath.Abs(\"a\")\n", 1},
		{"filepath.Rel, which cleans its answer", "package p\nimport \"path/filepath\"\nvar _, _ = filepath.Rel(\"/\", \"a\")\n", 1},
		{"filepath under another name", "package p\nimport fp \"path/filepath\"\nvar _, _ = fp.Abs(\"a\")\n", 1},
		{"path under another name", "package p\nimport pp \"path\"\nvar _ = pp.Clean(\"a\")\n", 1},
		{"Clean passed as a value", "package p\nimport \"path\"\nvar _ = []func(string) string{path.Clean}\n", 1},
		{"a dot import of path", "package p\nimport . \"path\"\nvar _ = Clean(\"a\")\n", 1},
		{"near miss: path.Join and path.Dir", "package p\nimport \"path\"\nvar _ = path.Join(path.Dir(\"a\"), \"b\")\n", 0},
		{"near miss: base.PhysicalPath", "package p\nimport \"" + basePath + "\"\nvar _ = base.PhysicalPath\n", 0},
		{"near miss: path.Abs, which is not a function of path", "package p\nimport \"path\"\nvar _ = path.Abs\n", 0},
		{"near miss: a local Clean", "package p\nfunc Clean(s string) string { return s }\nvar _ = Clean(\"a\")\n", 0},
		{"near miss: a method named Clean", "package p\ntype T struct{}\nfunc (T) Clean() {}\nfunc f(x T) { x.Clean() }\n", 0},
	} {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, "x.go", c.src, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("%s: %v", c.label, err)
		}
		if got := cleanOffences(fset, file); len(got) != c.want {
			t.Errorf("%s: %v, want %d", c.label, got, c.want)
		}
	}
}

// basePath is the import path of package base.
const basePath = "ai-dlc/internal/base"

// decideOffences returns every place a file names the World or the file system type, bare or qualified by
// whatever name the file imports package base under.
func decideOffences(fset *token.FileSet, f *ast.File) []string {
	var out []string
	baseName := "base"
	for _, imp := range f.Imports {
		if p, _ := strconv.Unquote(imp.Path.Value); p == basePath && imp.Name != nil {
			baseName = imp.Name.Name
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.SelectorExpr:
			if id, ok := x.X.(*ast.Ident); ok && id.Name == baseName && (x.Sel.Name == "World" || x.Sel.Name == "FS") {
				out = append(out, fset.Position(x.Pos()).String()+": names base."+x.Sel.Name)
			}
			return false
		case *ast.Ident:
			if x.Name == "World" || x.Name == "FS" {
				out = append(out, fset.Position(x.Pos()).String()+": names "+x.Name)
			}
		}
		return true
	})
	return out
}

// TestDecideTakesNoWorld: a *_decide.go file holds decision functions, which take data and return data.
func TestDecideTakesNoWorld(t *testing.T) {
	root := moduleRoot(t)
	files := goFiles(t, root, func(rel string) bool { return strings.HasSuffix(rel, "_decide.go") })
	for _, rel := range files {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, filepath.Join(root, rel), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Errorf("%s: %v", rel, err)
			continue
		}
		for _, o := range decideOffences(fset, f) {
			t.Errorf("a decision function takes no World: %s", o)
		}
	}
}

// TestMainsHoldOneCall: each cmd/<program>/main.go is one call into base and nothing else.
func TestMainsHoldOneCall(t *testing.T) {
	root := moduleRoot(t)
	files := goFiles(t, root, func(rel string) bool { return strings.HasPrefix(rel, "cmd/") })
	if len(files) != 5 {
		t.Fatalf("want the five programs' main.go, found %v", files)
	}
	for _, rel := range files {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, filepath.Join(root, rel), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		if len(f.Decls) != 2 {
			t.Errorf("%s: want one import block and func main, found %d declarations", rel, len(f.Decls))
			continue
		}
		fn, ok := f.Decls[1].(*ast.FuncDecl)
		if !ok || fn.Name.Name != "main" || len(fn.Body.List) != 1 {
			t.Errorf("%s: func main must hold exactly one statement", rel)
			continue
		}
		call := ""
		if es, ok := fn.Body.List[0].(*ast.ExprStmt); ok {
			if ce, ok := es.X.(*ast.CallExpr); ok {
				if sel, ok := ce.Fun.(*ast.SelectorExpr); ok {
					if id, ok := sel.X.(*ast.Ident); ok {
						call = id.Name + "." + sel.Sel.Name
					}
				}
			}
		}
		if call != "base.Main" && call != "base.MainFunc" {
			t.Errorf("%s: the one statement must call base.Main or base.MainFunc, found %q", rel, call)
		}
	}
}

// The two scanners on written sources, both ways: what each must report, and the nearest thing it must not.
func TestOffenceScanners(t *testing.T) {
	scan := func(name, src string, f func(*token.FileSet, *ast.File) []string) []string {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return f(fset, file)
	}
	for _, c := range []struct {
		label, src string
		want       int
	}{
		{"imports os", "package p\nimport \"os\"\nvar _ = os.Args\n", 1},
		{"time.Now", "package p\nimport \"time\"\nvar _ = time.Now()\n", 1},
		{"time under another name", "package p\nimport clock \"time\"\nvar _ = clock.Now()\n", 1},
		{"a dot import of time, with a bare Sleep", "package p\nimport . \"time\"\nfunc f() { Sleep(1) }\n", 1},
		{"a dot import of path/filepath", "package p\nimport . \"path/filepath\"\nvar _ = Join\n", 1},
		{"filepath.Glob", "package p\nimport \"path/filepath\"\nvar _, _ = filepath.Glob(\"x\")\n", 1},
		{"near miss: time.Duration and time.Second", "package p\nimport \"time\"\nvar _ time.Duration = time.Second\n", 0},
		{"near miss: filepath.Join", "package p\nimport \"path/filepath\"\nvar _ = filepath.Join(\"a\", \"b\")\n", 0},
		{"near miss: io/fs", "package p\nimport \"io/fs\"\nvar _ fs.FileMode\n", 0},
		{"near miss: a dot import of strings", "package p\nimport . \"strings\"\nvar _ = ToUpper\n", 0},
		{"near miss: a local Now", "package p\nfunc Now() int { return 0 }\nvar _ = Now()\n", 0},
	} {
		if got := scan("x.go", c.src, outsideOffences); len(got) != c.want {
			t.Errorf("outside: %s: %v, want %d", c.label, got, c.want)
		}
	}
	for _, c := range []struct {
		label, src string
		want       int
	}{
		{"World, bare", "package base\nfunc f(w World) {}\n", 1},
		{"FS, bare", "package base\nvar _ FS\n", 1},
		{"base.World", "package p\nimport \"" + basePath + "\"\nfunc f(w base.World) {}\n", 1},
		{"base under another name", "package p\nimport b \"" + basePath + "\"\nfunc f(w b.World) {}\n", 1},
		{"base under another name, FS", "package p\nimport b \"" + basePath + "\"\nvar _ b.FS\n", 1},
		{"a dot import of base", "package p\nimport . \"" + basePath + "\"\nfunc f(w World) {}\n", 1},
		{"near miss: base.Layout", "package p\nimport \"" + basePath + "\"\nvar _ base.Layout\n", 0},
		{"near miss: b.Layout", "package p\nimport b \"" + basePath + "\"\nvar _ b.Layout\n", 0},
		{"near miss: io/fs's FS under its own package", "package p\nimport \"io/fs\"\nvar _ fs.FS\n", 0},
		{"near miss: Worlds", "package base\nvar Worlds int\n", 0},
	} {
		if got := scan("x_decide.go", c.src, decideOffences); len(got) != c.want {
			t.Errorf("decide: %s: %v, want %d", c.label, got, c.want)
		}
	}
}

// worldHolders returns the types a package declares, in the files given, that hold a World or its Control: by naming one, or by
// naming another such type; and, with () behind the name, the functions that return one. In package base and basetest the two are named
// without their package.
func worldHolders(pkg string, files []*ast.File) map[string]bool {
	held := map[string]bool{"World": pkg == "base", "Control": pkg == "basetest"}
	for grown := true; grown; {
		grown = false
		for _, f := range files {
			for _, d := range f.Decls {
				if f, ok := d.(*ast.FuncDecl); ok && f.Recv == nil && !held[f.Name.Name+"()"] && returnsWorld(f.Type, held) {
					held[f.Name.Name+"()"], grown = true, true
				}
				g, ok := d.(*ast.GenDecl)
				if !ok || g.Tok != token.TYPE {
					continue
				}
				for _, s := range g.Specs {
					if s := s.(*ast.TypeSpec); !held[s.Name.Name] && len(namesWorld(s.Type, held)) > 0 {
						held[s.Name.Name], grown = true, true
					}
				}
			}
		}
	}
	return held
}

// returnsWorld says whether a function gives back a World, its Control or a type that holds one.
func returnsWorld(f *ast.FuncType, held map[string]bool) bool {
	return f.Results != nil && slices.ContainsFunc(f.Results.List, func(r *ast.Field) bool { return len(namesWorld(r.Type, held)) > 0 })
}

// namesWorld returns the places where a type or a value names a World, its Control or a type that holds one. What a function takes
// or gives is not held, and a World made inside a function is that call's.
func namesWorld(at ast.Node, held map[string]bool) []token.Pos {
	var out []token.Pos
	ast.Inspect(at, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr: // what it gives is held; a function handed to it, as to sync.OnceValue, gives its own
			if f, ok := n.Fun.(*ast.Ident); ok && held[f.Name+"()"] {
				out = append(out, n.Pos())
			}
			if f, ok := n.Fun.(*ast.FuncLit); ok && returnsWorld(f.Type, held) {
				out = append(out, f.Pos())
			}
			for _, a := range n.Args {
				if f, ok := a.(*ast.FuncLit); ok && returnsWorld(f.Type, held) {
					out = append(out, f.Pos())
				}
			}
		case *ast.FuncType, *ast.FuncLit:
			return false
		case *ast.Field: // its names are no types
			out = append(out, namesWorld(n.Type, held)...)
			return false
		case *ast.KeyValueExpr: // nor is a key
			out = append(out, namesWorld(n.Value, held)...)
			return false
		case *ast.SelectorExpr:
			x, ok := n.X.(*ast.Ident)
			if ok && (x.Name == "base" || x.Name == "basetest") && (n.Sel.Name == "World" || n.Sel.Name == "Control") {
				out = append(out, n.Pos())
			}
			return false
		case *ast.Ident:
			if held[n.Name] {
				out = append(out, n.Pos())
			}
		}
		return true
	})
	return out
}

// TestNoTestSharesAWorld: a World is one test's own. A package variable that held one would hand what a test wrote to the next. What
// it cannot see stands in .claude/rules/go-units.md.
func TestNoTestSharesAWorld(t *testing.T) {
	shared := func(fset *token.FileSet, files []*ast.File, held map[string]bool) []string {
		var out []string
		for _, f := range files {
			if !strings.HasSuffix(fset.Position(f.Pos()).Filename, "_test.go") {
				continue
			}
			for _, d := range f.Decls {
				if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.VAR {
					for _, s := range g.Specs {
						s := s.(*ast.ValueSpec)
						for _, e := range append([]ast.Expr{s.Type}, s.Values...) {
							if e == nil {
								continue
							}
							for _, p := range namesWorld(e, held) {
								out = append(out, fset.Position(p).String())
							}
						}
					}
				}
			}
		}
		return out
	}
	parse := func(fset *token.FileSet, name string, src any) *ast.File {
		f, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	for src, want := range map[string]int{
		"var w base.World": 1,
		"var kept struct{ w base.World; c *basetest.Control }":                                                           2,
		"var w, _ = basetest.World(nil)":                                                                                 1,
		"type kit struct{ w base.World }\nvar by map[string]*kit":                                                        1,
		"type kit struct{ w base.World }\ntype two []kit\nvar x two":                                                     1,
		"type kit struct{ w base.World }\nfunc made() *kit { return nil }\nvar x = made()":                               1,
		"type kit struct{ w base.World }\nvar x = sync.OnceValue(func() kit { return kit{} })":                           1,
		"var x = func() base.World { return base.World{} }()":                                                            1,
		"func made(w base.World) string { return \"\" }\nvar x, y = made, sync.OnceValue(func() string { return \"\" })": 0,
		"type kit struct{ World string }\nvar x kit":                                                                     0,
		"var by = map[string]func(base.World) base.Result{}":                                                             0,
		"var made = f(func() { w, _ := basetest.World(nil); _ = w })":                                                    0,
		"func f() { var w base.World; _ = w }":                                                                           0,
	} {
		fset := token.NewFileSet()
		files := []*ast.File{parse(fset, "x_test.go", "package x\n"+src)}
		if got := shared(fset, files, worldHolders("x", files)); len(got) != want {
			t.Errorf("%s: %q, want %d", src, got, want)
		}
	}
	root, fset, by := moduleRoot(t), token.NewFileSet(), map[string][]*ast.File{}
	for _, rel := range goFiles(t, root, func(string) bool { return true }) {
		by[filepath.Dir(rel)] = append(by[filepath.Dir(rel)], parse(fset, filepath.Join(root, rel), nil))
	}
	for dir, files := range by {
		for _, at := range shared(fset, files, worldHolders(filepath.Base(dir), files)) {
			t.Errorf("a test's World is its own, and no package variable holds one (docs/go-unit-standards.md 3.6): %s", at)
		}
	}
}
