package jointest

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"

	// Every package under internal/ that may register a verb or add a Replaced row. A unit keeps its rows in
	// its own package; linking each of them here is what lets one test read every row against every verb.
	// TestEveryPackageIsLinked fails when a directory under internal/ is missing from this list.
	_ "ai-dlc/internal/checks"
	_ "ai-dlc/internal/derive"
	_ "ai-dlc/internal/extract"
	_ "ai-dlc/internal/gate"
	_ "ai-dlc/internal/hooks"
	_ "ai-dlc/internal/prov"
	_ "ai-dlc/internal/push"
	_ "ai-dlc/internal/record"
	_ "ai-dlc/internal/release"
	_ "ai-dlc/internal/round"
	_ "ai-dlc/internal/seal"
	_ "ai-dlc/internal/shard"
	_ "ai-dlc/internal/state"
	_ "ai-dlc/internal/steer"
	_ "ai-dlc/internal/update"
)

// notLinked is the directories under internal/ this file does not link with a blank import: base is
// imported by name, and the two below hold test kit, no verbs and no rows.
var notLinked = map[string]bool{"base": true, "basetest": true, "jointest": true}

func TestEveryPackageIsLinked(t *testing.T) {
	root := moduleRoot(t)
	ents, err := os.ReadDir(filepath.Join(root, "internal"))
	if err != nil {
		t.Fatal(err)
	}
	var dirs []string
	for _, e := range ents {
		if e.IsDir() && !notLinked[e.Name()] {
			dirs = append(dirs, e.Name())
		}
	}
	if len(dirs) == 0 {
		t.Fatal("no package directory found under internal/")
	}
	f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, "internal", "jointest", "rows_test.go"), nil, parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}
	linked := map[string]bool{}
	for _, imp := range f.Imports {
		p, _ := strconv.Unquote(imp.Path.Value)
		if name, ok := strings.CutPrefix(p, "ai-dlc/internal/"); ok && imp.Name != nil && imp.Name.Name == "_" {
			linked[name] = true
		}
	}
	for _, d := range dirs {
		if !linked[d] {
			t.Errorf("internal/%s is not linked into this test: add a blank import of it to rows_test.go, or its Replaced rows and verbs are never checked", d)
		}
		delete(linked, d)
	}
	for name := range linked {
		t.Errorf("rows_test.go links internal/%s, which is no directory", name)
	}
}

// Every Replaced row of every linked package names a verb that some linked package registers.
func TestReplacedRowsNameVerbs(t *testing.T) {
	rows := base.ReplacedAll()
	withVerb := 0
	for _, r := range rows {
		if r.Verb != "" {
			withVerb++
		}
		if why := RowTrouble(r.Verb, base.Names(), base.StartsWithVerb); why != "" {
			t.Errorf("the row for %s %q: %s", r.Old, r.Form, why)
		}
	}
	if withVerb == 0 {
		t.Fatalf("no row names a verb (%d rows): the rows were not read", len(rows))
	}
}

func TestRowTrouble(t *testing.T) {
	names := []string{"paths artifact", "paths core", "round wait", "version"}
	sort.Strings(names)
	for _, c := range []struct {
		label, verb string
		bad         bool
	}{
		{"a verb", "ai-dlc paths core", false},
		{"a verb and its argument", "ai-dlc paths artifact scan-roots", false},
		{"another verb program", "ai-dlc-update version", false},
		{"a row with no command", "", false},
		{"a verb no package registers", "ai-dlc record gate-slice", true},
		{"the first word of a verb's name only", "ai-dlc round", true},
		{"the first word and a wrong second", "ai-dlc round mark", true},
		{"a program and no verb", "ai-dlc", true},
		{"a program that takes no verb", "ai-dlc-hook paths core", true},
		{"not a program of ours", "core-paths paths core", true},
	} {
		if got := RowTrouble(c.verb, names, base.StartsWithVerb); (got != "") != c.bad {
			t.Errorf("%s: said %q", c.label, got)
		}
	}
}
