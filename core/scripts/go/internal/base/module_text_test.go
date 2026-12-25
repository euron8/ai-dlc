package base

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// wideSurvivors is every file outside package base that still calls a library helper wider than the shell,
// with how many times and why it may: the other side of that place is itself aware of Unicode, and was read
// or run beside it. A count that moves fails the test, so a new call is a new decision.
var wideSurvivors = map[string]struct {
	n   int
	why string
}{
	"internal/derive/blocks_decide.go":          {1, "the counterpart strips the white space of a UTF-8 run, the same set; run beside it"},
	"internal/prov/check_decide.go":             {2, "two values compared as the counterpart compares them, with the Unicode tables of its language; read beside it, not run"},
	"internal/record/advisor_fold_decide.go":    {1, "the counterpart folds with jq, which knows Unicode; run beside it"},
	"internal/record/gatelog_attest_decide.go":  {6, "the wide reading is the intended one there"},
	"internal/record/handoff_pending_decide.go": {1, "the wide reading is the intended one there"},
	"internal/record/snapshot_rotate_decide.go": {3, "two names that differ only in letter case are refused as one file, which can only refuse"},
	"internal/record/sprint_text_decide.go":     {1, "the counterpart asks its language whether a character is a space, with Unicode tables; read beside it, not run"},
	"internal/seal/rows_decide.go":              {1, "a token of the program's own JSON row"},
	"internal/steer/cite_decide.go":             {1, "the counterpart lowers a quote with the Unicode tables of its language; run beside it"},
}

// wideNames is what the scan reports, by package: the helpers whose case folding or space set reaches
// outside ASCII. A name of package unicode that begins Is or To is reported too.
var wideNames = map[string][]string{
	"strings": {"EqualFold", "ToLower", "ToUpper", "ToTitle", "Title", "Fields", "TrimSpace"},
	"bytes":   {"EqualFold", "ToLower", "ToUpper", "ToTitle", "Title", "Fields", "TrimSpace"},
	"unicode": {"SimpleFold"},
}

// wideFlagRE finds a flag group that names the case flag, alone or scoped, in a pattern's text.
var wideFlagRE = regexp.MustCompile(`\(\?[a-zA-Z-]*i[a-zA-Z-]*[:)]`)

// wideOffences returns every place a file calls one of the wide helpers, under whatever name it imports the
// package, or writes a pattern with the case flag in a string.
func wideOffences(fset *token.FileSet, f *ast.File) []string {
	var out []string
	local := map[string]string{}
	skip := map[ast.Node]bool{}
	for _, imp := range f.Imports {
		skip[imp.Path] = true
		p, _ := strconv.Unquote(imp.Path.Value)
		if p != "strings" && p != "bytes" && p != "unicode" {
			continue
		}
		name := p
		if imp.Name != nil {
			name = imp.Name.Name
		}
		if name == "." {
			out = append(out, fset.Position(imp.Pos()).String()+": dot-imports "+p)
			continue
		}
		local[name] = p
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.BasicLit:
			if x.Kind != token.STRING || skip[x] {
				return true
			}
			if s, err := strconv.Unquote(x.Value); err == nil && wideFlagRE.MatchString(s) {
				out = append(out, fset.Position(x.Pos()).String()+": a pattern with the case flag")
			}
		case *ast.SelectorExpr:
			id, ok := x.X.(*ast.Ident)
			if !ok {
				return true
			}
			pkg, name := local[id.Name], x.Sel.Name
			hit := pkg == "unicode" && (strings.HasPrefix(name, "Is") || strings.HasPrefix(name, "To"))
			for _, w := range wideNames[pkg] {
				hit = hit || w == name
			}
			if hit {
				out = append(out, fset.Position(x.Pos()).String()+": uses "+pkg+"."+name)
			}
		}
		return true
	})
	return out
}

// TestNoUnitMatchesWide: outside package base no file folds case or splits and trims on space with the
// library's Unicode-wide helpers, nor writes a pattern with the case flag, but for the listed files. The
// helpers in text_decide.go match as the shell programs do. What this cannot see: a set of bytes written by
// hand in a Trim or an Index call, the classes \s \w \d \b and the named sets inside a pattern, a function
// handed to strings.Map, FieldsFunc or TrimFunc, and a count of characters where the shell counts bytes.
func TestNoUnitMatchesWide(t *testing.T) {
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
		for _, o := range wideOffences(fset, f) {
			if _, listed := wideSurvivors[rel]; listed {
				found[rel]++
				continue
			}
			t.Errorf("text is matched as the shell matches it, with the helpers of base's text_decide.go: %s", o)
		}
	}
	for rel, s := range wideSurvivors {
		if found[rel] != s.n {
			t.Errorf("%s uses a wide helper %d time(s), and is listed for %d (%s): change the file or the row", rel, found[rel], s.n, s.why)
		}
	}
	if !sawUnit {
		t.Fatal("the scan never reached internal/record/named.go, so it did not read the units")
	}
}

// The scanner on written sources, both ways.
func TestWideScanner(t *testing.T) {
	for _, c := range []struct {
		label, src string
		want       int
	}{
		{"strings.ToLower", "package p\nimport \"strings\"\nvar _ = strings.ToLower(\"a\")\n", 1},
		{"strings.ToUpper", "package p\nimport \"strings\"\nvar _ = strings.ToUpper(\"a\")\n", 1},
		{"strings.EqualFold", "package p\nimport \"strings\"\nvar _ = strings.EqualFold(\"a\", \"b\")\n", 1},
		{"strings.Fields", "package p\nimport \"strings\"\nvar _ = strings.Fields(\"a\")\n", 1},
		{"strings.TrimSpace", "package p\nimport \"strings\"\nvar _ = strings.TrimSpace(\"a\")\n", 1},
		{"strings.Title and ToTitle", "package p\nimport \"strings\"\nvar _, _ = strings.Title(\"a\"), strings.ToTitle(\"a\")\n", 2},
		{"bytes.TrimSpace", "package p\nimport \"bytes\"\nvar _ = bytes.TrimSpace(nil)\n", 1},
		{"bytes.Fields under another name", "package p\nimport bb \"bytes\"\nvar _ = bb.Fields(nil)\n", 1},
		{"strings under another name", "package p\nimport ss \"strings\"\nvar _ = ss.ToLower(\"a\")\n", 1},
		{"TrimSpace passed as a value", "package p\nimport \"strings\"\nvar _ = []func(string) string{strings.TrimSpace}\n", 1},
		{"a dot import of strings", "package p\nimport . \"strings\"\nvar _ = ToLower(\"a\")\n", 1},
		{"unicode.IsSpace", "package p\nimport \"unicode\"\nvar _ = unicode.IsSpace(' ')\n", 1},
		{"unicode.IsLetter as a value", "package p\nimport \"unicode\"\nvar _ = unicode.IsLetter\n", 1},
		{"unicode.ToLower", "package p\nimport \"unicode\"\nvar _ = unicode.ToLower('a')\n", 1},
		{"unicode.SimpleFold", "package p\nimport \"unicode\"\nvar _ = unicode.SimpleFold('a')\n", 1},
		{"the case flag", "package p\nvar _ = \"(?i)abc\"\n", 1},
		{"the case flag in a raw string", "package p\nvar _ = `^(?i)abc`\n", 1},
		{"the case flag scoped", "package p\nvar _ = `^(?i:abc|def)$`\n", 1},
		{"the case flag among others", "package p\nvar _ = `(?si)abc` + `(?ms-i:x)` + `(?im:x)`\n", 3},
		{"the case flag joined to a pattern at run time", "package p\nfunc f(x string) string { return \"(?i)\" + x }\n", 1},
		{"near miss: strings.Trim with a set written out", "package p\nimport \"strings\"\nvar _ = strings.Trim(\"a\", \" \\t\")\n", 0},
		{"near miss: strings.TrimRight, TrimLeft, FieldsFunc", "package p\nimport \"strings\"\nvar _, _, _ = strings.TrimRight(\"a\", \"\\n\"), strings.TrimLeft(\"a\", \" \"), strings.FieldsFunc(\"a\", nil)\n", 0},
		{"near miss: base's helpers", "package p\nimport \"" + basePath + "\"\nvar _, _, _ = base.LowerASCII, base.FieldsAwk, base.IsSpaceC\n", 0},
		{"near miss: a local TrimSpace", "package p\nfunc TrimSpace(s string) string { return s }\nvar _ = TrimSpace(\"a\")\n", 0},
		{"near miss: a method named Fields", "package p\ntype T struct{}\nfunc (T) Fields() {}\nfunc f(x T) { x.Fields() }\n", 0},
		{"near miss: unicode.MaxRune and a range table", "package p\nimport \"unicode\"\nvar _, _ = unicode.MaxRune, unicode.Latin\n", 0},
		{"near miss: another package named like one", "package p\nimport strings \"example/mine\"\nvar _ = strings.ToLower\n", 0},
		{"near miss: other flag groups", "package p\nvar _ = `(?s)a(?:b)(?m:c)(?P<id>d)(?P<i>e)`\n", 0},
		{"near miss: the flag's text in a comment", "package p\n// (?i) is not used here\nvar _ = 1\n", 0},
		{"near miss: an import path that reads like the flag", "package p\nimport _ \"example/(?i)\"\n", 0},
	} {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, "x.go", c.src, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("%s: %v", c.label, err)
		}
		if got := wideOffences(fset, file); len(got) != c.want {
			t.Errorf("%s: %v, want %d", c.label, got, c.want)
		}
	}
}
