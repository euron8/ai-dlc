package record

import (
	"reflect"
	"strings"
	"testing"
)

// convRepairTestDoc is the path of a made-up document.
func convRepairTestDoc(name string) string { return "docs/" + name + ".md" }

func TestConvRepairLabel(t *testing.T) {
	cases := []struct {
		line, label string
		ok          bool
		rest        string
	}{
		{"- disposition: fixed", "disposition", true, " fixed"},
		{"- **disposition:** fixed", "disposition", true, "** fixed"},
		{"  _edit:_ line 4", "edit", true, "_ line 4"},
		{"`derivation:` from the spec", "derivation", true, "` from the spec"},
		{"disposition:", "disposition", true, ""},
		{"-- \t**`disposition`**: x", "disposition", false, ""}, // three marks on a side
		{"- ***disposition:*** x", "disposition", false, ""},
		{"- disposition***: x", "disposition", false, ""},
		{"- disposition**: x", "disposition", true, " x"},
		{"- **edit sites:** two", "edit", false, ""},
		{"- derivation (a qualifier): x", "derivation", false, ""},
		{"### Derivation 1 — the first", "derivation", false, ""},
		{"### derivation: x", "derivation", false, ""},
		{"the disposition: fixed", "disposition", false, ""},
		{"- Disposition: fixed", "disposition", false, ""},
		{"artifact_sha_before: abc", "artifact", false, ""},
		{"artifact: " + convRepairTestDoc("x"), "artifact", true, " " + convRepairTestDoc("x")},
		{"\v\f\r- edit: x", "edit", true, " x"},
		{"\u00a0edit: x", "edit", false, ""},   // a no-break space is not a blank
		{"- édit: x", "edit", false, ""},       // a letter with a mark is another letter
		{"- edit\u00a0: x", "edit", false, ""}, // the colon follows at once
		{"- edit : x", "edit", false, ""},
		{"- _*edit*_: x", "edit", true, " x"},
		{"- *edit:: x", "edit", true, ": x"},
		{"", "edit", false, ""},
	}
	for _, c := range cases {
		rest, ok := ConvRepairLabel(c.line, c.label)
		if ok != c.ok || rest != c.rest {
			t.Errorf("%q label %q: got %q %v, want %q %v", c.line, c.label, rest, ok, c.rest, c.ok)
		}
	}
}

// The three readings of what follows a colon differ, each on an input of its own.
func TestConvRepairValueReadings(t *testing.T) {
	cases := []struct {
		rest, text, first string
		words             []string
	}{
		{" fixed", "fixed", "fixed", []string{"fixed"}},
		{"** `fixed` now", "fixed now", "fixed", []string{"fixed", "now"}},
		{"**fixed", "fixed", "fixed", []string{"fixed"}},
		{" * x", "x", "", []string{"x"}}, // a mark alone before a blank: the first word is empty
		{" [\"a\", 'b',c]\td", "[\"a\", 'b',c]\td", "[\"a\",", []string{"a", "b", "c", "d"}},
		{" a\vb", "a\vb", "a", []string{"a\vb"}}, // a vertical tab ends the first word and joins a list word
		{" a\u00a0b c", "a\u00a0b c", "a\u00a0b", []string{"a\u00a0b", "c"}},
		{"", "", "", nil},
		{" , ,", ", ,", ",", nil},
	}
	for _, c := range cases {
		if got := ConvRepairText(c.rest); got != c.text {
			t.Errorf("text of %q: got %q, want %q", c.rest, got, c.text)
		}
		if got := ConvRepairFirst(c.rest); got != c.first {
			t.Errorf("first of %q: got %q, want %q", c.rest, got, c.first)
		}
		if got := ConvRepairWords(c.rest); !reflect.DeepEqual(got, c.words) {
			t.Errorf("words of %q: got %q, want %q", c.rest, got, c.words)
		}
	}
}

func TestConvRepairTokens(t *testing.T) {
	got := ConvRepairTokens(" K-1, K-2;K-3\tK-4\u00a0K-5 ")
	want := []string{"K-1", "K-2", "K-3", "K-4\u00a0K-5"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	if ConvRepairTokens(" ,; ") != nil {
		t.Fatalf("separators alone give no token")
	}
}

func convRepairAssembledLine(sha string) string {
	return "x " + convRepairAssembledOpen + "3 parts sha256=00 sha256=" + sha + " end"
}

func TestConvRepairParse(t *testing.T) {
	text := "# repair\n" +
		"artifact: " + convRepairTestDoc("a") + "  \n" +
		"artifact_sha_before: AAAA\n" +
		"artifact_sha_before: ignored\n" +
		"artifact_sha_after: `BbBb`\n" +
		"- source: K-1, K-2\n" +
		"- **disposition:** fixed in place\n" +
		"- disposition: orphan\n" +
		"<!-- shard: 01 -->\n" +
		"- source: K-3\n" +
		"### heading\n" +
		"- disposition: deferred\n" +
		"artifact: " + convRepairTestDoc("b") + "\n" +
		"<!-- shard:02-->\n" +
		"- source: K-4\n" +
		"- disposition: FIXED\n" +
		convRepairAssembledLine("ABCDEF01") + "\n" +
		"last line without a newline"
	r := ConvRepairParse([]byte(text))
	wantTriples := []ConvRepairTriple{
		{Artifact: convRepairTestDoc("a"), Before: "aaaa", After: "bbbb", Line: 2},
		{Artifact: convRepairTestDoc("b"), Line: 13, Shard: 1},
	}
	wantEntries := []ConvRepairEntry{
		{Triple: 1, Source: "K-1, K-2", Disposition: "fixed", Line: 7},
		{Triple: 1, Source: "", Disposition: "orphan", Line: 8},
		{Triple: 1, Source: "", Disposition: "deferred", Line: 12},
		{Triple: 2, Source: "K-4", Disposition: "FIXED", Line: 16},
	}
	wantShards := []ConvRepairShard{{Name: "01", Line: 9}, {Name: "02", Line: 14}}
	if !reflect.DeepEqual(r.Triples, wantTriples) {
		t.Errorf("triples: got %+v, want %+v", r.Triples, wantTriples)
	}
	if !reflect.DeepEqual(r.Entries, wantEntries) {
		t.Errorf("entries: got %+v, want %+v", r.Entries, wantEntries)
	}
	if !reflect.DeepEqual(r.Shards, wantShards) {
		t.Errorf("shards: got %+v, want %+v", r.Shards, wantShards)
	}
	if r.Header != 1 || r.Assembled != "abcdef01" || r.Lines != 18 {
		t.Errorf("header %d assembled %q lines %d", r.Header, r.Assembled, r.Lines)
	}
	// The nearest misses: no marker, no assembly line, an assembly line whose key carries no hex.
	plain := ConvRepairParse([]byte("artifact: a\n- disposition: fixed\n" + convRepairAssembledOpen + "x sha256=zz\n"))
	if plain.Header != 0 || len(plain.Shards) != 0 || plain.Assembled != "" || plain.Triples[0].Shard != 0 {
		t.Errorf("plain record: %+v", plain)
	}
	if e := ConvRepairParse(nil); e.Lines != 0 || e.Triples != nil || e.Entries != nil {
		t.Errorf("empty record: %+v", e)
	}
}

// A record that reads two ways by locale is the empty record, wherever the byte stands.
func TestConvRepairParseTwoReadings(t *testing.T) {
	good := "- artifact: a.md\n- source: K-1\n- disposition: fixed\n"
	for _, c := range []struct {
		name, text string
		read       bool
	}{
		{"plain", good, true},
		{"a letter outside ASCII", good + "note: caf\u00e9\n", true},
		{"a bad byte after a colon", strings.Replace(good, "artifact:", "artifact:\xff", 1), false},
		{"a bad byte on a line no label opens", good + "note: \xe2\x82\n", false},
		{"a NUL byte", good + "note: \x00\n", false},
		{"a wide blank ahead of a disposition", "- artifact: a.md\n- source: K-1\n\u00a0disposition: deferred\n- disposition: repaired\n", false},
		{"a wide blank ahead of a second artifact", "- artifact: a.md\n\u00a0- artifact: b.md\n- source: K-1\n- disposition: repaired\n", false},
		{"a wide blank at the end of an artifact", strings.Replace(good, "a.md", "a.md\u2003", 1), false},
		{"a wide blank between two sources", strings.Replace(good, "K-1", "K-1\u00a0K-2", 1), false},
		{"both shas", good + "- artifact_sha_before: AB\n- artifact_sha_after: CD\n", true},
		{"a wide blank ahead of the sha before", good + "\u00a0- artifact_sha_before: AB\n", false},
		{"a wide blank in the value of the sha before", good + "- artifact_sha_before:\u00a0 AB\n", false},
		{"a wide blank ahead of the sha after", good + "\u00a0- artifact_sha_after: AB\n", false},
		{"a wide blank in the value of the sha after", good + "- artifact_sha_after:\u00a0 AB\n", false},
		{"a letter outside ASCII beside a sha", good + "- artifact_sha_before: AB \u00c9\n", true},
		{"a wide blank in prose and in an edit", good + "a\u00a0b\n\u00a0edit: a.md:1\n", true},
	} {
		r := ConvRepairParse([]byte(c.text))
		if read := len(r.Triples) == 1 && len(r.Entries) == 1 && r.Lines > 0; read != c.read {
			t.Errorf("%s: got %+v, want it read: %v", c.name, r, c.read)
		}
		if !c.read && !reflect.DeepEqual(r, ConvRepairRecord{}) {
			t.Errorf("%s: got %+v, want the empty record", c.name, r)
		}
	}
}
