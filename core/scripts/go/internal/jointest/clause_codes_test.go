package jointest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/checks"
)

// clauseEmitted is the texts that Go source hands on, each with the files that do: a string, or a constant that holds one,
// as an argument of a call, as a value of a struct or a map, in a return or on the right of an assignment. A comment, a
// constant nothing uses, a comparison, a case, a list of strings and an argument of a package that only compares are none.
func clauseEmitted(t *testing.T, files map[string]string) map[string][]string {
	t.Helper()
	parsed, held := map[string]*ast.File{}, map[string]string{}
	for name, text := range files {
		f, err := parser.ParseFile(token.NewFileSet(), name, text, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		parsed[name] = f
		ast.Inspect(f, func(n ast.Node) bool {
			if d, ok := n.(*ast.GenDecl); ok && d.Tok == token.CONST {
				for _, s := range d.Specs {
					v := s.(*ast.ValueSpec)
					for i, x := range v.Values {
						if b, ok := x.(*ast.BasicLit); ok && b.Kind == token.STRING {
							held[f.Name.Name+"."+v.Names[i].Name], _ = strconv.Unquote(b.Value)
						}
					}
				}
			}
			return true
		})
	}
	out := map[string][]string{}
	for name, f := range parsed {
		take := func(list ...ast.Expr) {
			for _, x := range list {
				text, ok := "", false
				switch x := x.(type) {
				case *ast.BasicLit:
					if ok = x.Kind == token.STRING; ok {
						text, _ = strconv.Unquote(x.Value)
					}
				case *ast.Ident:
					text, ok = held[f.Name.Name+"."+x.Name]
				case *ast.SelectorExpr:
					if p, is := x.X.(*ast.Ident); is {
						text, ok = held[p.Name+"."+x.Sel.Name]
					}
				}
				if ok && !slices.Contains(out[text], name) {
					out[text] = append(out[text], name)
				}
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				if s, ok := n.Fun.(*ast.SelectorExpr); ok {
					if p, ok := s.X.(*ast.Ident); ok && slices.Contains([]string{"strings", "slices", "bytes"}, p.Name) {
						return true
					}
				}
				take(n.Args...)
			case *ast.CompositeLit:
				if a, ok := n.Type.(*ast.ArrayType); ok {
					if e, ok := a.Elt.(*ast.Ident); ok && e.Name == "string" {
						return true
					}
				}
				for _, e := range n.Elts {
					if kv, ok := e.(*ast.KeyValueExpr); ok {
						e = kv.Value
					}
					take(e)
				}
			case *ast.ReturnStmt:
				take(n.Results...)
			case *ast.AssignStmt:
				take(n.Rhs...)
			}
			return true
		})
	}
	return out
}

// clauseUnemitted finds each clause whose code the file it names as its enforcer does not hand on. The files are named from
// the distribution's root.
func clauseUnemitted(clauses []checks.LayerClause, emitted map[string][]string) (out []string) {
	for _, c := range clauses {
		if !slices.Contains(emitted[c.Code], c.Enforcer) {
			out = append(out, c.ID+" claims the code "+c.Code+", and its enforcer "+c.Enforcer+" does not report it")
		}
	}
	return out
}

// Each clause of the layer contract names the Go file that reports its code.
//
// It reads the source and runs nothing: that a code is handed on is found, that the finding is right is for the tests of the
// rule that makes it. Two codes of classify_layer_entries_decide.go are handed only to the call that picks the worst of an
// entry's statuses, so the test does not see whether the row with that status is still written.
func TestClauseCodesAreEmitted(t *testing.T) {
	root := moduleRoot(t)
	text, err := os.ReadFile(filepath.Join(root, "..", "..", "skills", "ai-dlc", "layer-contract.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	clauses, err := checks.LayerClauses(string(text))
	if err != nil || len(clauses) == 0 {
		t.Fatalf("%d clauses, %v", len(clauses), err)
	}
	names, err := filepath.Glob(filepath.Join(root, "internal", "*", "*.go"))
	if err != nil || len(names) == 0 {
		t.Fatalf("%d Go files, %v", len(names), err)
	}
	files := map[string]string{}
	for _, p := range names {
		if strings.HasSuffix(p, "_test.go") {
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		files["core/scripts/go/internal/"+filepath.Base(filepath.Dir(p))+"/"+filepath.Base(p)] = string(b)
	}
	for _, p := range clauseUnemitted(clauses, clauseEmitted(t, files)) {
		t.Error(p)
	}
}

func TestClauseUnemitted(t *testing.T) {
	emitted := clauseEmitted(t, map[string]string{
		"a.go": "package p\nconst held = \"C2\"\nfunc f() { g(\"C1\") }\n",
		"b.go": "package p\n// C1\nfunc h(x string) bool { return x == \"C1\" }\nfunc i() { g(held) }\n",
	})
	for _, c := range []struct {
		code, file string
		want       bool
	}{
		{"C1", "a.go", false},
		{"C1", "b.go", true}, // it is there, in a comment and a comparison
		{"C2", "b.go", false},
		{"C2", "a.go", true}, // it holds the constant and hands nothing on
		{"C1", "gone.go", true},
	} {
		if got := clauseUnemitted([]checks.LayerClause{{ID: "L", Code: c.code, Enforcer: c.file}}, emitted); (len(got) > 0) != c.want {
			t.Errorf("%s named at %s: %q, want it found: %v", c.code, c.file, got, c.want)
		}
	}
}

func TestClauseEmitted(t *testing.T) {
	const src = `package p
import "strings"
// C1 "C1"
const lone, used, seen = "C2", "C3", "C4"
var list = []string{"C5"}
func f(x string) string {
	g("C6", used)
	if x == seen || x == "C7" || strings.HasPrefix(x, "C8") { return "C9" }
	switch x { case "C10": x = "C11" }
	_ = r{Rule: "C12"}
	return map[bool]string{true: "C13"}[x == ""] + q.Other
}`
	got := clauseEmitted(t, map[string]string{"a.go": src, "b.go": "package q\nconst Other, Unseen = \"C14\", \"C15\"\n", "c.go": "package s\nfunc f() { g(q.Other) }\n"})
	for n := 1; n <= 15; n++ {
		code := "C" + strconv.Itoa(n)
		if want := slices.Contains([]int{3, 6, 9, 11, 12, 13, 14}, n); (len(got[code]) > 0) != want {
			t.Errorf("%s: %v, want it found: %v", code, got[code], want)
		}
	}
}
