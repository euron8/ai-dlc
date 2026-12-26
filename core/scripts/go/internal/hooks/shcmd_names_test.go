package hooks

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"testing"

	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

// shcmdLiteral is the text of an expression made only of string literals joined by +; ok is false for
// anything else.
func shcmdLiteral(e ast.Expr) (string, bool) {
	switch v := e.(type) {
	case *ast.BasicLit:
		if v.Kind != token.STRING {
			return "", false
		}
		s, err := strconv.Unquote(v.Value)
		return s, err == nil
	case *ast.ParenExpr:
		return shcmdLiteral(v.X)
	case *ast.BinaryExpr:
		if v.Op != token.ADD {
			return "", false
		}
		a, ok := shcmdLiteral(v.X)
		if !ok {
			return "", false
		}
		b, ok := shcmdLiteral(v.Y)
		return a + b, ok
	}
	return "", false
}

// shcmdExportedTexts lists, for one package directory, the text of every exported string constant or variable written
// in its files that are not tests: text -> the constant's name.
func shcmdExportedTexts(dir string) (map[string]string, int, error) {
	names, err := os.ReadDir(dir)
	if err != nil {
		return nil, 0, err
	}
	out := map[string]string{}
	files := 0
	for _, n := range names {
		name := n.Name()
		if n.IsDir() || filepath.Ext(name) != ".go" || (len(name) > 8 && name[len(name)-8:] == "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, name), nil, 0)
		if err != nil {
			return nil, 0, err
		}
		files++
		for _, d := range f.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok || (g.Tok != token.CONST && g.Tok != token.VAR) {
				continue
			}
			for _, s := range g.Specs {
				vs, isValue := s.(*ast.ValueSpec)
				if !isValue {
					continue
				}
				for i, id := range vs.Names {
					if !id.IsExported() || i >= len(vs.Values) {
						continue
					}
					if text, ok := shcmdLiteral(vs.Values[i]); ok {
						out[text] = id.Name
					}
				}
			}
		}
	}
	return out, files, nil
}

// shcmdBorrowedFaults names every borrowed word its owner now exports.
func shcmdBorrowedFaults(borrowed map[string][]string, exported func(pkg string) (map[string]string, int, error)) ([]string, error) {
	var faults []string
	for pkg, words := range borrowed {
		texts, files, err := exported(pkg)
		if err != nil {
			return nil, err
		}
		if files == 0 {
			faults = append(faults, pkg+": no Go file was read for this owner, so nothing was compared")
			continue
		}
		for _, w := range words {
			if name, has := texts[w]; has {
				faults = append(faults, pkg+"."+name+" now holds \""+w+"\": use it and drop the word from shcmd_names_decide.go")
			}
		}
	}
	sort.Strings(faults)
	return faults, nil
}

func shcmdOwnerDir(pkg string) (map[string]string, int, error) {
	return shcmdExportedTexts(filepath.Join("..", pkg))
}

// The words this package borrows from units that are not built stay here only until their owner exports
// them: the day a package named in shcmdBorrowed has an exported constant with a borrowed word's text, this
// test fails and names the constant to use.
func TestShcmdBorrowedWordsHaveNoOwnerYet(t *testing.T) {
	total := 0
	for _, ws := range shcmdBorrowed {
		total += len(ws)
	}
	if total != 2 {
		t.Fatalf("%d borrowed words listed, want the 2 written in shcmd_names_decide.go", total)
	}
	faults, err := shcmdBorrowedFaults(shcmdBorrowed, shcmdOwnerDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range faults {
		t.Error(f)
	}
	// The reader of the owners' files does read constants: one that package record exports is found under its name.
	texts, files, err := shcmdExportedTexts(filepath.Join("..", "record"))
	if err != nil {
		t.Fatal(err)
	}
	if files == 0 || texts[record.SnapshotUpdateVerb] != "SnapshotUpdateVerb" {
		t.Errorf("the reader found no exported constant it knows in the %d files of package record", files)
	}
}

// The join reports a word once an owner exports it, whether written whole or in parts, and is quiet on an
// unexported constant and on a longer text.
func TestShcmdBorrowedFaultsFire(t *testing.T) {
	dir := t.TempDir()
	write := func(src string) {
		if err := os.WriteFile(filepath.Join(dir, "x.go"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(string) (map[string]string, int, error) { return shcmdExportedTexts(dir) }
	borrowed := map[string][]string{"round": {round.WaitVerb, round.WaitSinceFlag}}
	for name, c := range map[string]struct {
		src  string
		want int
	}{
		"exported whole":    {"package round\nconst WaitVerb = \"round wait\"\n", 1},
		"exported in parts": {"package round\nconst (\n\tWaitVerb = \"round\" + \" \" + \"wait\"\n\tSince = \"--since\"\n)\n", 2},
		"unexported":        {"package round\nconst waitVerb = \"round wait\"\n", 0},
		"a longer text":     {"package round\nconst WaitStatusVerb = \"round wait-status\"\n", 0},
		"a variable":        {"package round\nvar WaitVerb = \"round wait\"\n", 1},
	} {
		write(c.src)
		faults, err := shcmdBorrowedFaults(borrowed, read)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(faults) != c.want {
			t.Errorf("%s: %d faults, want %d: %v", name, len(faults), c.want, faults)
		}
	}
}

// shcmdWrittenTexts lists every text written in a package directory's files that are not tests, as a
// string literal or as literals joined by +, wherever it stands.
func shcmdWrittenTexts(dir string) (map[string]bool, int, error) {
	names, err := os.ReadDir(dir)
	if err != nil {
		return nil, 0, err
	}
	out := map[string]bool{}
	files := 0
	for _, n := range names {
		name := n.Name()
		if n.IsDir() || filepath.Ext(name) != ".go" || (len(name) > 8 && name[len(name)-8:] == "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, name), nil, 0)
		if err != nil {
			return nil, 0, err
		}
		files++
		ast.Inspect(f, func(n ast.Node) bool {
			if e, ok := n.(ast.Expr); ok {
				if text, ok := shcmdLiteral(e); ok {
					out[text] = true
				}
			}
			return true
		})
	}
	return out, files, nil
}

// shcmdVerbWords are the borrowed words that name a verb: the ones with a space in them.
func shcmdVerbWords(words []string) []string {
	var out []string
	for _, w := range words {
		for i := 0; i < len(w); i++ {
			if w[i] == ' ' {
				out = append(out, w)
				break
			}
		}
	}
	return out
}

// A borrowed verb is also found when its owner writes the verb's name anywhere in its files, exported or
// not: the owner then has the verb, and this package takes the name from it.
func TestShcmdBorrowedVerbsAreWrittenByNoOwnerYet(t *testing.T) {
	verbs := 0
	for pkg, words := range shcmdBorrowed {
		texts, files, err := shcmdWrittenTexts(filepath.Join("..", pkg))
		if err != nil {
			t.Fatal(err)
		}
		if files == 0 {
			t.Errorf("%s: no Go file was read for this owner, so nothing was compared", pkg)
		}
		for _, v := range shcmdVerbWords(words) {
			verbs++
			if texts[v] {
				t.Errorf("package %s now writes the verb \"%s\": take its name from there and drop the word from shcmd_names_decide.go", pkg, v)
			}
		}
	}
	if verbs != 2 {
		t.Errorf("%d borrowed verbs compared, want 2", verbs)
	}
	// The reader does find a verb a package writes: package record's own.
	texts, _, err := shcmdWrittenTexts(filepath.Join("..", "record"))
	if err != nil {
		t.Fatal(err)
	}
	if !texts[record.SnapshotUpdateVerb] {
		t.Error("the reader did not find a verb name that package record writes")
	}
	// Written in parts and inside a call, a name is still found; a longer name is not that name.
	dir := t.TempDir()
	src := "package round\n\nfunc init() { register(verb{name: \"round\" + \" wait-status\"}) }\n"
	if err := os.WriteFile(filepath.Join(dir, "x.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	texts, files, err := shcmdWrittenTexts(dir)
	if err != nil || files != 1 {
		t.Fatalf("%d files, %v", files, err)
	}
	if !texts[round.WaitStatusVerb] || texts[round.WaitVerb] {
		t.Errorf("read %v", texts)
	}
}

// An owner whose directory holds no Go file is reported, not passed over.
func TestShcmdBorrowedFaultsOnAnEmptyOwner(t *testing.T) {
	dir := t.TempDir()
	read := func(string) (map[string]string, int, error) { return shcmdExportedTexts(dir) }
	faults, err := shcmdBorrowedFaults(map[string][]string{"round": {round.WaitVerb}}, read)
	if err != nil || len(faults) != 1 {
		t.Errorf("an owner with no file: %v, %v", faults, err)
	}
	if _, _, err := shcmdOwnerDir("no-such-owner"); err == nil {
		t.Error("an owner directory that does not exist was read without an error")
	}
}
