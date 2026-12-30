package jointest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// The programs whose printed commands are held to carry their path. ai-dlc-release is out by rule: it serves
// work on AI/DLC itself and is run from this repository, though an installed project gets a copy of it. None
// of its commands is judged here.
var pathedPrograms = []string{"ai-dlc-update", "ai-dlc"}

// The scan joins `+` chains, constants and format arguments. It does not see a command put together by
// strings.Join, a value held in a variable or returned by a function, a program and a verb given as separate
// arguments of one print, or a verb named without its program.

// hole stands in a joined string for a piece that the source does not spell.
const hole = "\x00"

// GoSource is one Go file: its path from the module's root, and its text.
type GoSource struct{ Path, Text string }

// BareCommand is a place where a string names a program with no path in front and a verb behind it.
type BareCommand struct {
	Path string
	Decl string // the function, or the declared name, the string stands in
	Line int
	Text string // the program and up to three words behind it; "…" is an unspelled piece or a format verb
}

// PathException leaves alone the hits of one declaration whose text is exactly Text, or all of them when Text
// is empty.
type PathException struct{ Path, Decl, Text, Reason string }

// Excepted splits hits into those no exception covers, and lists the exceptions that cover none.
func Excepted(hits []BareCommand, except []PathException) (left []BareCommand, unused []PathException) {
	used := make([]bool, len(except))
	for _, h := range hits {
		covered := false
		for i, e := range except {
			if e.Path == h.Path && e.Decl == h.Decl && (e.Text == "" || e.Text == h.Text) {
				used[i], covered = true, true
			}
		}
		if !covered {
			left = append(left, h)
		}
	}
	for i, e := range except {
		if !used[i] {
			unused = append(unused, e)
		}
	}
	return left, unused
}

type goFile struct {
	path    string
	ast     *ast.File
	imports map[string]string // the name a file uses for a package to that package's directory
}

type goConst struct {
	expr ast.Expr
	file *goFile
}

type pathScan struct {
	set    *token.FileSet
	consts map[string]map[string]goConst // by directory, then name
	busy   map[ast.Expr]bool
	verbs  map[string]bool
	seen   map[BareCommand]bool
	found  []BareCommand
}

func dirOf(path string) string { return path[:max(strings.LastIndexByte(path, '/'), 0)] }

// BareCommands parses every source and lists the joined strings that name a program of pathedPrograms with
// no path and a verb behind it. Literals, `+` and constants are joined, constants of other packages of the
// module among them; the arguments behind a format string are put where its format verbs stand. verbs holds
// the first word of every verb.
func BareCommands(sources []GoSource, verbs map[string]bool) ([]BareCommand, error) {
	s := &pathScan{set: token.NewFileSet(), consts: map[string]map[string]goConst{}, busy: map[ast.Expr]bool{},
		verbs: verbs, seen: map[BareCommand]bool{}}
	var files []*goFile
	for _, src := range sources {
		parsed, err := parser.ParseFile(s.set, src.Path, src.Text, 0)
		if err != nil {
			return nil, err
		}
		f := &goFile{path: src.Path, ast: parsed, imports: map[string]string{}}
		for _, im := range parsed.Imports {
			path, err := strconv.Unquote(im.Path.Value)
			if err != nil {
				return nil, err
			}
			dir, ours := strings.CutPrefix(path, "ai-dlc/")
			if !ours {
				continue
			}
			name := path[strings.LastIndexByte(path, '/')+1:]
			if im.Name != nil {
				name = im.Name.Name
			}
			f.imports[name] = dir
		}
		files = append(files, f)
		s.declare(f)
	}
	for _, f := range files {
		for _, d := range f.ast.Decls {
			s.decl(f, d)
		}
	}
	return s.found, nil
}

// declare records the file's package-level constants and variables that have a value of their own.
func (s *pathScan) declare(f *goFile) {
	dir := dirOf(f.path)
	if s.consts[dir] == nil {
		s.consts[dir] = map[string]goConst{}
	}
	for _, d := range f.ast.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range g.Specs {
			v, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, n := range v.Names {
				if i < len(v.Values) {
					s.consts[dir][n.Name] = goConst{v.Values[i], f}
				}
			}
		}
	}
}

func (s *pathScan) decl(f *goFile, d ast.Decl) {
	switch d := d.(type) {
	case *ast.FuncDecl:
		s.walk(f, d.Name.Name, d)
	case *ast.GenDecl:
		for _, spec := range d.Specs {
			if v, ok := spec.(*ast.ValueSpec); ok {
				for i, value := range v.Values {
					name := v.Names[0].Name
					if i < len(v.Names) {
						name = v.Names[i].Name
					}
					s.walk(f, name, value)
				}
			}
		}
	}
}

// walk judges every outermost string under n.
func (s *pathScan) walk(f *goFile, decl string, n ast.Node) {
	ast.Inspect(n, func(n ast.Node) bool {
		switch e := n.(type) {
		case *ast.BasicLit:
			s.judge(f, decl, e.Pos(), s.value(f, e))
		case *ast.BinaryExpr:
			if e.Op != token.ADD {
				return true
			}
			s.judge(f, decl, e.Pos(), s.value(f, e))
			for _, part := range operands(e) {
				if _, lit := part.(*ast.BasicLit); !lit {
					s.walk(f, decl, part)
				}
			}
			return false
		case *ast.CallExpr:
			for i, arg := range e.Args {
				format := s.value(f, arg)
				if i+1 == len(e.Args) || !strings.Contains(format, "%") {
					continue
				}
				s.judge(f, decl, arg.Pos(), s.filled(f, format, e.Args[i+1:]))
				s.walk(f, decl, e.Fun)
				for j, other := range e.Args {
					if j != i {
						s.walk(f, decl, other)
					}
				}
				return false
			}
		}
		return true
	})
}

// operands are the pieces of a chain of `+`, left to right.
func operands(e ast.Expr) []ast.Expr {
	if b, ok := e.(*ast.BinaryExpr); ok && b.Op == token.ADD {
		return append(operands(b.X), operands(b.Y)...)
	}
	return []ast.Expr{e}
}

// filled is a format string with each argument's value where its format verb stands.
func (s *pathScan) filled(f *goFile, format string, args []ast.Expr) string {
	var out strings.Builder
	next := 0
	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			out.WriteByte(format[i])
			continue
		}
		j := i + 1
		for j < len(format) && strings.IndexByte("+-# 0123456789.*[]", format[j]) >= 0 {
			j++
		}
		switch {
		case j == len(format):
			out.WriteString(format[i:])
		case format[j] == '%':
			out.WriteByte('%')
		case next < len(args):
			out.WriteString(s.value(f, args[next]))
			next++
		default:
			out.WriteString(hole)
		}
		i = j
	}
	return out.String()
}

// value is what an expression spells, with a hole for each piece it does not.
func (s *pathScan) value(f *goFile, e ast.Expr) string {
	switch e := e.(type) {
	case *ast.BasicLit:
		if e.Kind == token.STRING {
			if v, err := strconv.Unquote(e.Value); err == nil {
				return v
			}
		}
	case *ast.BinaryExpr:
		if e.Op == token.ADD {
			return s.value(f, e.X) + s.value(f, e.Y)
		}
	case *ast.ParenExpr:
		return s.value(f, e.X)
	case *ast.Ident:
		// The parser binds a name to its declaration in the same file, so a local one hides the package's.
		if e.Obj != nil {
			if v, ok := e.Obj.Decl.(*ast.ValueSpec); ok {
				for i, n := range v.Names {
					if n.Name == e.Name && i < len(v.Values) {
						return s.held(goConst{v.Values[i], f})
					}
				}
			}
			return hole
		}
		if c, ok := s.consts[dirOf(f.path)][e.Name]; ok {
			return s.held(c)
		}
	case *ast.SelectorExpr:
		if x, ok := e.X.(*ast.Ident); ok && x.Obj == nil {
			if c, ok := s.consts[f.imports[x.Name]][e.Sel.Name]; ok {
				return s.held(c)
			}
		}
	}
	return hole
}

func (s *pathScan) held(c goConst) string {
	if s.busy[c.expr] {
		return hole
	}
	s.busy[c.expr] = true
	defer delete(s.busy, c.expr)
	return s.value(c.file, c.expr)
}

// inName reports whether a byte in front of a program's name makes it a longer name, or a path.
func inName(c byte) bool { return base.IsAlnumC(c) || strings.IndexByte("/_.-", c) >= 0 }

// judge records each bare command in text.
func (s *pathScan) judge(f *goFile, decl string, at token.Pos, text string) {
	for i := 0; i < len(text); i++ {
		if i > 0 && inName(text[i-1]) {
			continue
		}
		for _, program := range pathedPrograms {
			rest, ok := strings.CutPrefix(text[i:], program)
			if !ok || rest == "" || !strings.ContainsRune(" \t\n", rune(rest[0])) {
				continue
			}
			behind := strings.TrimLeft(rest, " \t\n")
			words := commandWords(behind)
			if len(words) == 0 || words[0] != "…" && !s.verbs[words[0]] {
				continue
			}
			h := BareCommand{Path: f.path, Decl: decl, Line: s.set.Position(at).Line, Text: program + " " + strings.Join(words, " ")}
			if !s.seen[h] {
				s.seen[h] = true
				s.found = append(s.found, h)
			}
		}
	}
}

// commandWords are the first three words that stand at the head of text: plain words, and "…" for an unspelled
// piece or a format verb.
func commandWords(text string) []string {
	var words []string
	for len(words) < 3 {
		text = strings.TrimLeft(text, " \t\n")
		end := 0
		for end < len(text) && (base.IsLowerC(text[end]) || base.IsDigitC(text[end]) || text[end] == '-') {
			end++
		}
		switch {
		case end > 0:
			words = append(words, text[:end])
		case strings.HasPrefix(text, hole):
			words, end = append(words, "…"), len(hole)
		case len(text) > 1 && text[0] == '%':
			words, end = append(words, "…"), 2
		default:
			return words
		}
		text = text[end:]
	}
	return words
}

// insideNote stands directly before a command in a note that says where a thing now happens, so that the
// command is none to run.
const insideNote = "inside "

// NoteCommands reads the notes of the Replaced rows, which a program prints as they are. bare holds, by the
// note's place in notes, each command of the note with no path, as BareCommands finds it; through lists the
// places of the notes with such a command directly behind insideNote, which is let through.
func NoteCommands(notes []string, verbs map[string]bool) (bare map[int][]string, through []int, err error) {
	read := func(mask bool) (map[int][]string, error) {
		src := strings.Builder{}
		src.WriteString("package notes\n")
		for i, n := range notes {
			if mask {
				for _, program := range pathedPrograms {
					// A slash in front is a path to the scanner.
					n = strings.ReplaceAll(n, insideNote+program+" ", insideNote+"/"+program+" ")
				}
			}
			src.WriteString("const n" + strconv.Itoa(i) + " = " + strconv.Quote(n) + "\n")
		}
		hits, err := BareCommands([]GoSource{{Path: "notes.go", Text: src.String()}}, verbs)
		out := map[int][]string{}
		for _, h := range hits {
			i, bad := strconv.Atoi(strings.TrimPrefix(h.Decl, "n"))
			if bad != nil {
				return nil, bad
			}
			out[i] = append(out[i], h.Text)
		}
		return out, err
	}
	all, err := read(false)
	if err != nil {
		return nil, nil, err
	}
	bare, err = read(true)
	for i := range notes {
		if len(all[i]) > len(bare[i]) {
			through = append(through, i)
		}
	}
	return bare, through, err
}
