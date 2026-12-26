package record

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// decRulingSchema reads the real schema of the tree this test file lives in.
func decRulingSchema(t *testing.T) []byte {
	t.Helper()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	has := func(p string) (bool, bool) {
		st, err := os.Stat(p)
		return err == nil, err == nil && st.IsDir()
	}
	root := base.ResolveRoot(base.RootInputs{Cwd: cwd, Has: has})
	rel, ok := base.InLayout(base.LayoutOf(root, has), decRulingSchemaDist)
	if root == "" || !ok {
		t.Fatalf("no project root above %s", cwd)
	}
	data, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func decRulingReal(t *testing.T) *decRulingGrammar {
	t.Helper()
	g, err := decRulingParseGrammar(decRulingSchema(t))
	if err != nil {
		t.Fatalf("the real schema: %v", err)
	}
	return g
}

// Every key of the schema that ends in "pattern", wherever it stands, compiles.
func TestDecRulingEveryPatternCompiles(t *testing.T) {
	var top any
	if err := json.Unmarshal(decRulingSchema(t), &top); err != nil {
		t.Fatal(err)
	}
	n := 0
	var walk func(at string, v any)
	walk = func(at string, v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, sub := range x {
				if p, ok := sub.(string); ok && strings.HasSuffix(k, "pattern") {
					n++
					if _, err := decRulingCompile(p); err != nil {
						t.Errorf("%s.%s does not compile: %v", at, k, err)
					}
				}
				walk(at+"."+k, sub)
			}
		case []any:
			for _, sub := range x {
				walk(at+"[]", sub)
			}
		}
	}
	walk("", top)
	if n == 0 {
		t.Fatal("the schema holds no pattern")
	}
	g := decRulingReal(t)
	held := 1 + len(g.Forbidden)
	for _, l := range []decRulingFields{g.Fields, g.Optional} {
		for _, f := range l {
			if f.pat != nil {
				held++
			}
			if f.alt != nil {
				held++
			}
		}
	}
	if held != n {
		t.Fatalf("the grammar holds %d patterns, the schema %d", held, n)
	}
}

func TestDecRulingGrammarOrderAndRefusals(t *testing.T) {
	const good = `{"record_path":"r","answers_history_path":"a","requests_history_path":"q","row_heading_pattern":"^### X$",
"proposal_marker":{"prefix":"P=","class_prefix":";c="},"fields":{"zed":{"pattern":"^.+$"},"alpha":{"values":["1"]},"mid":{"pattern":"x"}}}`
	g, err := decRulingParseGrammar([]byte(good))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range g.Fields {
		names = append(names, f.Name)
	}
	if want := []string{"zed", "alpha", "mid"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("fields %v, want the file's order %v", names, want)
	}
	if !g.Fields[0].takes("one\ntwo") {
		t.Error("a value of two lines must match a dot pattern")
	}
	if g.Fields[1].takes("") || g.Fields[1].takes("11") || !g.Fields[1].takes("1") {
		t.Error("a list of values takes exactly its members")
	}
	for name, bad := range map[string]string{
		"not json":          "{",
		"no record":         strings.Replace(good, `"record_path":"r",`, "", 1),
		"no fields":         strings.Replace(good, `"fields"`, `"other"`, 1),
		"fields not object": strings.Replace(good, `"fields":{`, `"fields":[],"other":{`, 1),
		"bad heading":       strings.Replace(good, "^### X$", "(", 1),
		"bad pattern":       strings.Replace(good, `"pattern":"x"`, `"pattern":"("`, 1),
		"bad alt pattern":   strings.Replace(good, `"pattern":"x"`, `"pattern":"x","alt_pattern":"("`, 1),
		"bad forbidden":     strings.Replace(good, `"fields"`, `"forbidden_matches":[{"name":"n","pattern":"("}],"fields"`, 1),
	} {
		if bad == good {
			t.Fatalf("%s: the case changes nothing", name)
		}
		if _, err := decRulingParseGrammar([]byte(bad)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestDecRulingParse(t *testing.T) {
	g := decRulingReal(t)
	rec := decRulingParse(g, []byte("# Title\n- match: above any row\n\n### SR-1\n- match: a: b\n- ruling: one\n  two\n  \n    four\n\n  not the ruling\n- scope: both\n  nor this\n\n### SR-2\n- ruling: \n  second"))
	if len(rec.Rows) != 2 || len(rec.first) != 0 {
		t.Fatalf("rows %d, findings above %v", len(rec.Rows), rec.first)
	}
	a, b := rec.Rows[0], rec.Rows[1]
	if a.ID != "SR-1" || a.Line != 4 || a.Value["match"] != "a: b" || a.Value["scope"] != "both" {
		t.Errorf("row 1: %+v", a)
	}
	if got, want := a.Value["ruling"], "one\ntwo\n\n  four"; got != want {
		t.Errorf("ruling %q, want %q", got, want)
	}
	if got, want := b.Value["ruling"], "\nsecond"; got != want || b.Line != 15 {
		t.Errorf("ruling %q at %d, want %q at 15", got, b.Line, want)
	}
}

func TestDecRulingDecisionAsks(t *testing.T) {
	const needle = "P=H;c="
	entry := func(window, ask string) string {
		return "## E\n**Decision/Question:** " + ask + "\n**Veto window:** " + window + "\n"
	}
	for _, tc := range []struct {
		name  string
		files []string
		class string
		found bool
	}{
		{"named and asked", []string{entry("DP-1-2 open", "x P=H;c=one, y")}, "one", true},
		{"named at the line's end", []string{entry("closed DP-1-2", "P=H;c=one")}, "one", true},
		{"a longer number", []string{entry("DP-1-23", "P=H;c=one")}, "", false},
		{"another header", []string{entry("DP-1-2", "P=Hx;c=one")}, "", false},
		{"named and asked in two entries", []string{entry("DP-1-2", "no") + entry("DP-9-9", "P=H;c=one")}, "", false},
		{"no class", []string{entry("DP-1-2", "P=H;c=")}, "", true},
		{"the last entry of a file", []string{entry("DP-1-2", "P=H;c=one") + entry("DP-1-2", "P=H;c=two")}, "two", true},
		{"the first file", []string{entry("DP-9-9", "P=H;c=zero"), entry("DP-1-2", "P=H;c=one"), entry("DP-1-2", "P=H;c=two")}, "one", true},
		{"no file", nil, "", false},
	} {
		var files []decRulingFile
		for _, f := range tc.files {
			files = append(files, decRulingFile{Present: true, Lines: decRulingLines([]byte(f))})
		}
		class, found := decRulingDecisionAsks(files, "DP-1-2", needle)
		if class != tc.class || found != tc.found {
			t.Errorf("%s: %q %v, want %q %v", tc.name, class, found, tc.class, tc.found)
		}
	}
}

func TestDecRulingLive(t *testing.T) {
	row := func(id, expires string) *decRulingRow {
		return &decRulingRow{ID: id, Value: map[string]string{"match": "H", "status": "active", "expires": expires}}
	}
	for _, tc := range []struct {
		expires []string
		want    int // index; -1 for none, -2 for one that cannot be read
	}{
		{[]string{"S7"}, 0},
		{[]string{"S6"}, -1},
		{[]string{"S6", "S8", "S9"}, 1},
		{[]string{"S010"}, 0},
		{[]string{"S99999999999999999999"}, -2},
		{[]string{"S99999999999999999999", "S9"}, -2},
		{[]string{"S6", "S99999999999999999999"}, -2},
		{[]string{"S7", "S99999999999999999999"}, 0},
		{[]string{""}, -1},
	} {
		var rec decRulingRecord
		for _, e := range tc.expires {
			rec.Rows = append(rec.Rows, row(e, e))
		}
		got, err := decRulingLive(decRulingCandidates(rec, "H"), 7)
		if (err != nil) != (tc.want == -2) || (got == nil) != (tc.want < 0) || got != nil && got != rec.Rows[tc.want] {
			t.Errorf("%v: %+v, %v, want index %d", tc.expires, got, err, tc.want)
		}
	}
}
