package base

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// These tests hold two declarations to one reader each: the blocks of the artifact path grammar, which package
// base reads, and the stories directory, which package record reads from its schema.

const (
	pathsGrammar = "artifact-path-grammar.md"
	pathsStories = "stories/"
)

// pathsPlace is the stories directory in one string, as the shell rule reads it.
var pathsPlace = regexp.MustCompile(`planning-artifacts[^ ]*stories`)

// pathsSurvivors are the places that do it all the same, each with how many times and why. A file not listed may
// not do it at all; a listed one does it exactly that often.
var pathsSurvivors = map[string]struct {
	n   int
	why string
}{
	"names the grammar internal/checks/rulefile.go":                {1, "it is read as rule text, and none of its blocks"},
	"names the grammar internal/update/classify_buckets_decide.go": {1, "one of the files an update takes to a project; none of its blocks is read"},
	"asks for the grammar's path internal/hooks/write_artpath.go":  {1, "whether there is one"},
	"asks for the grammar's path internal/checks/artpath.go":       {1, "it is printed"},
	"asks for the grammar's path internal/state/sync_paths.go":     {1, "it is printed"},
	"writes stories/ internal/record/merge_lead.go":                {1, "a directory below git's own, not the project's stories"},
	// Five files with a copy of the place itself. They go when each is given the declared directory.
	"writes stories/ internal/round/join_lanes_decide.go":    {1, "the stories below a sprint's slot"},
	"writes stories/ internal/round/conv_l.go":               {3, "the stories below a series' sprint directory"},
	"writes stories/ internal/round/conv_l_decide.go":        {3, "two are compared with the artifact a shard names, one is printed"},
	"writes stories/ internal/checks/tables_story_decide.go": {1, "the stories below a sprint's planning directory"},
	"writes stories/ internal/checks/tables_verb.go":         {1, "the stories below a sprint's planning directory"},
}

// pathsOffences is what one file does of these: it names the grammar's file, or asks package base where it is; it
// writes the stories directory, in one string or by joining with + a string without a blank that holds `stories/` or
// ends in `/stories`; it takes the template of that directory and never its slot.
func pathsOffences(f *ast.File) (out []string) {
	text := func(e ast.Expr) string {
		for {
			p, ok := e.(*ast.ParenExpr)
			if !ok {
				break
			}
			e = p.X
		}
		if l, ok := e.(*ast.BasicLit); ok && l.Kind == token.STRING {
			s, _ := strconv.Unquote(l.Value)
			return s
		}
		return ""
	}
	joined := func(e ast.Expr) {
		s := text(e)
		if (strings.Contains(s, pathsStories) || strings.HasSuffix(s, "/stories")) && !strings.ContainsAny(s, " \t\n") && !pathsPlace.MatchString(s) {
			out = append(out, "writes "+pathsStories)
		}
	}
	template, slot := false, false
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.BasicLit:
			if s := text(n); s == pathsGrammar || strings.HasSuffix(s, "/"+pathsGrammar) {
				out = append(out, "names the grammar")
			}
			if pathsPlace.MatchString(text(n)) {
				out = append(out, "writes "+pathsStories)
			}
		case *ast.BinaryExpr:
			if n.Op == token.ADD {
				joined(n.X)
				joined(n.Y)
			}
		case *ast.AssignStmt:
			if n.Tok == token.ADD_ASSIGN {
				joined(n.Rhs[0])
			}
		case *ast.SelectorExpr:
			x, _ := n.X.(*ast.Ident)
			if n.Sel.Name == "ArtifactGrammarFile" {
				out = append(out, "asks for the grammar's path")
			}
			template = template || n.Sel.Name == "StoriesDirT"
			slot = slot || n.Sel.Name == "SprintSlot" && (x == nil || x.Name != "base") // base.SprintSlot is a function
		}
		return true
	})
	if template && !slot {
		out = append(out, "takes the template without its slot")
	}
	return out
}

// TestDeclaredPathsHaveOneReader: outside the package that owns the declaration no unlisted file does what
// pathsOffences names. What it cannot see: a name joined from pieces, and a path joined otherwise than with +.
func TestDeclaredPathsHaveOneReader(t *testing.T) {
	root := moduleRoot(t)
	files := goFiles(t, root, func(rel string) bool { return !strings.HasSuffix(rel, "_test.go") })
	found := map[string]int{}
	owner, template := false, false
	for _, rel := range files {
		src, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		if !pathsWorth.Match(src) {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), rel, src, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range pathsOffences(f) {
			if o == "names the grammar" && strings.HasPrefix(rel, "internal/base/") {
				owner = true
				continue
			}
			found[o+" "+rel]++
		}
		template = template || rel == "internal/checks/close_mand.go" && strings.Contains(string(src), ".StoriesDirT")
	}
	for what, n := range found {
		if n != pathsSurvivors[what].n {
			t.Errorf("%s, %d time(s), listed for %d: ask package base for the grammar's answers, and package record for a sprint's stories directory (SprintStoriesDir)", what, n, pathsSurvivors[what].n)
		}
	}
	for what, s := range pathsSurvivors {
		if found[what] == 0 {
			t.Errorf("%s no more, and is listed for %d (%s): take the row out", what, s.n, s.why)
		}
	}
	if !owner || !template {
		t.Errorf("the scan did not see the grammar's own reader (%v) or a caller of the template (%v), so it did not read the module", owner, template)
	}
}

// pathsWorth is what a file has to hold to be parsed: every offence writes one of these.
var pathsWorth = regexp.MustCompile(`artifact-path-grammar\.md|ArtifactGrammarFile|stories/|/stories|planning-artifacts|StoriesDirT`)

// The scanner on written sources, both ways.
func TestDeclaredPathsScanner(t *testing.T) {
	const grammar, joins, bare = "names the grammar", "writes stories/", "takes the template without its slot"
	for _, c := range []struct{ body, want string }{
		{`_ = read("artifact-path-grammar.md")`, grammar},
		{`_ = read("core/skills/ai-dlc/artifact-path-grammar.md")`, grammar},
		{`say("declare it in artifact-path-grammar.md.")`, ""},
		{`_ = slot + "/stories/"`, joins},
		{`_ = under + ("stories/") + name`, joins},
		{"_ = root + `/planning-artifacts/s7/stories/` + name", joins},
		{`p += "/stories/"`, joins},
		{`dir := planning + "/s" + n + "/stories"`, joins},
		{`_ = read("_bmad/planning-artifacts/stories/")`, joins},
		{`_ = read("_bmad/planning-artifacts/s7/stories")`, joins},
		{`_ = read("_bmad/planning-artifacts/s7/shards")`, ""},
		{`g, _ := base.ArtifactGrammarFile(w, root, "")`, "asks for the grammar's path"},
		{`_, _ = base.ArtifactAreas(w, root, "")`, ""},
		{`_ = cut(p, "/stories/")`, ""},
		{`_ = "no file in any stories/ directory under " + area`, ""},
		{`_ = slot + "/epics/"`, ""},
		{`_ = s.StoriesDirT + "/" + name`, bare},
		{`_, _ = s.StoriesDirT, base.SprintSlot("s7")`, bare},
		{`_ = replace(s.StoriesDirT, s.SprintSlot, "7")`, ""},
		{`_ = s.StoriesDir(7)`, ""},
	} {
		f, err := parser.ParseFile(token.NewFileSet(), "x.go", "package p\nfunc f() { "+c.body+" }\n", parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("%s: %v", c.body, err)
		}
		if got := strings.Join(pathsOffences(f), ", "); got != c.want {
			t.Errorf("%s: %q, want %q", c.body, got, c.want)
		}
	}
}
