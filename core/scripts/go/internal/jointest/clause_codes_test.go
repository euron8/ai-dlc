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

	"ai-dlc/internal/base"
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

// clauseOwners is the packages that report the codes of each program the contract names, for one that a verb replaced.
// Other packages have words of the same names: the arms of `architecture prenonce` are E1 to E3.
var clauseOwners = map[string][]string{
	"validate-layer-entries": {"checks"},
	"validate-gate-manifest": {"checks", "gate"},
	"layer-drift":            {"update"},
}

// Each clause of the layer contract whose enforcer a verb took the place of has its code in a finding of the Go programs.
// The check of the contract in package release compares a code with the old file for as long as that file is there.
// A clause may name the Go file that reports its code: that file itself then hands the code on.
//
// It reads the source and runs nothing: that a code is handed on is found, that the finding is right is for the tests of the
// rule that makes it. Two codes of layer-drift are handed only to the call that picks the worst of an entry's statuses, so
// the test does not see whether the row with that status is still written.
func TestClauseCodesAreEmitted(t *testing.T) {
	root := moduleRoot(t)
	text, err := os.ReadFile(filepath.Join(root, "..", "..", "skills", "ai-dlc", "layer-contract.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	clauses, err := checks.LayerClauses(string(text))
	if err != nil {
		t.Fatal(err)
	}
	emitted := map[string]map[string][]string{} // by package
	for _, owners := range clauseOwners {
		for _, pkg := range owners {
			files := map[string]string{}
			names, err := filepath.Glob(filepath.Join(root, "internal", pkg, "*.go"))
			if err != nil || len(names) == 0 {
				t.Fatalf("package %s: %d files, %v", pkg, len(names), err)
			}
			for _, p := range names {
				if strings.HasSuffix(p, "_test.go") {
					continue
				}
				b, err := os.ReadFile(p)
				if err != nil {
					t.Fatal(err)
				}
				files[p] = string(b)
			}
			emitted[pkg] = clauseEmitted(t, files)
		}
	}
	judged, inGo := map[string]bool{}, 0
	for _, c := range clauses {
		if at, ok := strings.CutPrefix(c.Enforcer, "core/scripts/go/"); ok {
			inGo++
			pkg, file := filepath.Base(filepath.Dir(at)), filepath.Join(root, filepath.FromSlash(at))
			if !slices.Contains(emitted[pkg][c.Code], file) {
				t.Errorf("%s claims the code %s, and its enforcer %s does not report it", c.ID, c.Code, c.Enforcer)
			}
			continue
		}
		if !slices.ContainsFunc(base.Replaced(c.Enforcer), func(r base.Replacement) bool { return r.Verb != "" }) {
			continue
		}
		name := strings.TrimSuffix(filepath.Base(c.Enforcer), ".sh")
		owners, ok := clauseOwners[name]
		if !ok {
			t.Errorf("%s: no package is named here for the codes of %s", c.ID, c.Enforcer)
		}
		judged[name] = true
		if ok && !slices.ContainsFunc(owners, func(pkg string) bool { return len(emitted[pkg][c.Code]) > 0 }) {
			t.Errorf("%s claims the code %s of %s, and package %s does not report it", c.ID, c.Code, c.Enforcer, strings.Join(owners, " or "))
		}
	}
	if inGo == 0 {
		t.Error("no clause names a Go file as its enforcer, so none was judged")
	}
	if len(judged) != len(clauseOwners) {
		t.Errorf("clauses were judged for %v, want each of the %d programs of clauseOwners", judged, len(clauseOwners))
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
