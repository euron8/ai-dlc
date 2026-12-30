package jointest

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base/lazyre"
)

// madeBeforeMain is every pattern that the packages linked into this test made in their set-up, by a package variable, a
// helper or an init function. A package variable takes it: after the set-up of all of them and before any test runs.
var madeBeforeMain = lazyre.TakeList()

// hookPackages returns the module's packages that the hook program is made of: those its main file imports, base with them.
func hookPackages(t *testing.T, root string) []string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, "cmd", "ai-dlc-hook", "main.go"), nil, parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, imp := range f.Imports {
		if p, _ := strconv.Unquote(imp.Path.Value); strings.HasPrefix(p, "ai-dlc/internal/") {
			out = append(out, p)
		}
	}
	if len(out) < 2 {
		t.Fatalf("the hook program imports %q: the scan reads nothing", out)
	}
	return out
}

// A pattern is compiled at its first use, so one that does not compile would be found only when its row or verb runs,
// and a hook row that cannot refuse would let the event go on. This test compiles them all.
func TestEveryPatternCompiles(t *testing.T) {
	count := map[string]int{}
	for _, p := range madeBeforeMain.All() {
		count[p.Package]++
		func() {
			defer func() {
				if e := recover(); e != nil {
					t.Errorf("%s makes a pattern that does not compile: %v", p.Package, e)
				}
			}()
			p.MatchString("")
		}()
	}
	for _, p := range hookPackages(t, moduleRoot(t)) {
		if count[p] == 0 {
			t.Errorf("no pattern of %s is on the list", p)
		}
	}
}

// standardPattern says whether the file imports the standard library's regexp, under any name.
func standardPattern(t *testing.T, path string, src any) bool {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), path, src, parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}
	for _, imp := range f.Imports {
		if p, _ := strconv.Unquote(imp.Path.Value); p == "regexp" {
			return true
		}
	}
	return false
}

func TestNoStandardPattern(t *testing.T) {
	for src, want := range map[string]bool{
		"import \"regexp\"":                             true,
		"import re \"regexp\"":                          true,
		"import . \"regexp\"":                           true,
		"import \"regexp/syntax\"":                      false,
		"import regexp \"ai-dlc/internal/base/lazyre\"": false,
	} {
		if got := standardPattern(t, "x.go", "package x\n"+src+"\n"); got != want {
			t.Errorf("%s: got %v", src, got)
		}
	}
	root := moduleRoot(t)
	for _, pkg := range hookPackages(t, root) {
		dir := filepath.Join(root, strings.TrimPrefix(pkg, "ai-dlc/"))
		ents, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		read := 0
		for _, e := range ents {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
				continue
			}
			read++
			if standardPattern(t, filepath.Join(dir, e.Name()), nil) {
				t.Errorf("%s/%s imports the standard regexp, which compiles its patterns at every start of the hook program: import regexp \"ai-dlc/internal/base/lazyre\"", pkg, e.Name())
			}
		}
		if read == 0 {
			t.Errorf("%s: no file read", pkg)
		}
	}
}
