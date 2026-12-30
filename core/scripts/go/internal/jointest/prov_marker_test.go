package jointest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/prov"
)

// provMarkerWord opens both marker words of a provenance block. A string that holds it is a marker written by hand.
const provMarkerWord = "SKILL_" + "INVOCATION"

// provMarkerExceptions are the files outside package prov whose strings hold the word, each with its reason.
var provMarkerExceptions = map[string]string{
	"internal/checks/attest_decide.go":   "writes the marker into the seeds of the attestation's own tests",
	"internal/checks/writefmt_decide.go": "names the marker beside its schema in the table of written formats",
}

// spellsMarker says whether a string of a Go file holds the word, pieces joined by + read as one string.
func spellsMarker(t *testing.T, name string, src any) bool {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), name, src, 0)
	if err != nil {
		t.Fatal(err)
	}
	var text func(e ast.Expr) string
	text = func(e ast.Expr) string {
		switch e := e.(type) {
		case *ast.BasicLit:
			if e.Kind == token.STRING {
				s, _ := strconv.Unquote(e.Value)
				return s
			}
		case *ast.ParenExpr:
			return text(e.X)
		case *ast.BinaryExpr:
			if e.Op == token.ADD {
				return text(e.X) + text(e.Y)
			}
		}
		return "\x00" // anything else ends a piece
	}
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		if e, ok := n.(ast.Expr); ok && strings.Contains(text(e), provMarkerWord) {
			found = true
		}
		return !found
	})
	return found
}

// One package knows the words a provenance block opens and closes with.
func TestOnlyProvSpellsTheMarker(t *testing.T) {
	for src, want := range map[string]bool{
		`const a = "SKILL_INVOCATION_PROVENANCE v1"`:              true,
		`const a = "SKILL_INVOCATION_" + "PROVENANCE v1"`:         true,
		`const a = "<!-- SKILL_" + ("INVOCATION" + "_PROV")`:      true,
		`func f(s string) bool { return s == "SKILL_INVOCATION"}`: true,
		"var a = `x\nSKILL_INVOCATION_PROVENANCE_END`":            true,
		`const a = "SKILL_" + b + "INVOCATION"; const b = "x"`:    false,
		`const a = "SKILL INVOCATION"`:                            false,
		"// SKILL_INVOCATION_PROVENANCE v1\nconst a = \"x\"":      false,
		`const a = prov.Marker`:                                   false,
	} {
		if got := spellsMarker(t, "x.go", "package x\n"+src+"\n"); got != want {
			t.Errorf("%s: got %v", src, got)
		}
	}
	root := moduleRoot(t)
	read, inProv, spelt := 0, 0, map[string]bool{}
	for _, top := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return err
			}
			read++
			if !spellsMarker(t, p, nil) {
				return nil
			}
			rel := strings.TrimPrefix(p, root+"/")
			switch {
			case strings.HasPrefix(rel, "internal/prov/"):
				inProv++
			case provMarkerExceptions[rel] != "":
				spelt[rel] = true
			default:
				t.Errorf("%s writes the marker of a provenance block: use prov.Marker, prov.MarkerEnd and prov.Scan", rel)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if read == 0 || inProv == 0 {
		t.Errorf("%d files read, %d of package prov with the marker", read, inProv)
	}
	for rel := range provMarkerExceptions {
		if !spelt[rel] {
			t.Errorf("%s no longer writes the marker: take it out of the exceptions", rel)
		}
	}
}

// The words the readers without a schema go by are the shipped schema's, and every field of that schema is refused
// while it holds a placeholder.
func TestProvenanceMarkersAndPlaceholdersOnTheShippedSchema(t *testing.T) {
	data, sub := provRealSchema(t)
	var opts []basetest.Option
	if strings.HasPrefix(sub, ".claude") {
		opts = append(opts, basetest.Installed())
	}
	w, _ := basetest.World(t, opts...)
	provPut(t, w.Root, filepath.Join(sub, prov.SchemaFile), string(data))
	s, err := prov.LoadSchema(w)
	if err != nil {
		t.Fatal(err)
	}
	if s.Marker != prov.Marker || s.Open != "<!-- "+prov.Marker || base.FieldsAwk(s.Close)[0] != prov.MarkerEnd {
		t.Errorf("the schema's envelope is %q, %q, %q; package prov has %q and %q", s.Marker, s.Open, s.Close, prov.Marker, prov.MarkerEnd)
	}
	names := make([]string, 0, len(s.Fields))
	free := 0
	for _, f := range s.Fields {
		names = append(names, f.Name)
	}
	check := func(set map[string]string) base.Result {
		provPut(t, w.Root, "docs/a.md", "# a\n\n"+provBlock(t, s, names, "ai-dlc-adversary-review", set)+"\n")
		return prov.Check(w, []string{"docs/a.md"})
	}
	full := map[string]string{"lens": "adversarial"}
	if got := check(full); got.Exit != 0 {
		t.Fatalf("a block with every field filled in: exit %d %+v", got.Exit, got.Findings)
	}
	for _, f := range s.Fields {
		got := check(map[string]string{"lens": "adversarial", f.Name: "<fill this in>"})
		if got.Exit != 1 || len(got.Findings) == 0 || !strings.Contains(got.Findings[0].Text, f.Name) {
			t.Errorf("%s left at a placeholder: exit %d %+v", f.Name, got.Exit, got.Findings)
		}
		if len(f.Enum) == 0 && f.Pattern == "" && !f.Required {
			free++
		}
	}
	if free == 0 {
		t.Error("the schema has no optional field without a list or a pattern: the rows above show nothing about them")
	}
}
