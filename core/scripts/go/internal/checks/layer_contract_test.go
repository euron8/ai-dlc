package checks

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

const layerSmall = "contract_version: 3\nother_file: a/b.md # a note\n\n# text\nclauses:\n" +
	"  - id: A-1\n    level: ERROR\n    since: 1\n    normative: >-\n      Any text: of any # form.\n      - more\n    prose_home: x/y.md\n    enforcer: x/z\n    code: E1\n    fixture: none\n\n" +
	"  # ---\n  - id: A-2\n    level: WARN\n    since: 3\n    prose_home: x/y.md\n    enforcer: x/z # a note\n    code: W1\n" +
	"last:\n  - id: not a clause\n"

// Each line of a clause that is not in the known form is an error that names it, beside the nearest form that reads.
func TestLayerContract(t *testing.T) {
	t.Parallel()
	clauses, err := LayerClauses(layerSmall)
	if want := []LayerClause{{"A-1", "ERROR", "E1", "x/z", "x/y.md", 1}, {"A-2", "WARN", "W1", "x/z", "x/y.md", 3}}; err != nil || !slices.Equal(clauses, want) {
		t.Errorf("%+v, %v", clauses, err)
	}
	top, err := LayerTopLevel(layerSmall)
	if want := map[string]string{"contract_version": "3", "other_file": "a/b.md"}; err != nil || !maps.Equal(top, want) {
		t.Errorf("%v, %v", top, err)
	}
	const nb, both, one, none = "\u00a0", "both", "clauses", ""
	for _, c := range []struct{ name, old, with, fails, says string }{
		{"a tab before the value", "level: WARN", "level:\tWARN", none, ""},
		{"blanks after the value", "level: WARN", "level: WARN  ", none, ""},
		{"a key passed over twice", "    fixture: none", "    fixture: none\n    fixture: a b", none, ""},
		{"a line of text that is no key", "      - more", "      - id: more", none, ""},
		{"an id at another depth", "  - id: A-2", "   - id: A-2", one, "line 18 "},
		{"an id at no depth", "  - id: A-2", "- id: A-2", both, "line 18 "},
		{"an id behind a tab", "  - id: A-2", "\t- id: A-2", both, "line 18 "},
		{"an id behind another blank", "  - id: A-2", nb + " - id: A-2", both, "line 18 "},
		{"an id with two blanks", "  - id: A-2", "  -  id: A-2", one, "line 18 "},
		{"another key first", "  - id: A-2\n    level: WARN", "  - level: WARN\n    id: A-2", one, "line 18 "},
		{"an id with no value", "  - id: A-2", "  - id:", one, "line 18 "},
		{"an id with no blank", "  - id: A-2", "  - id:A-2", one, "line 18 "},
		{"two words", "id: A-2", "id: A-2 b", one, "line 18 "},
		{"an id twice", "id: A-2", "id: A-1", one, "line 18 "},
		{"an id and an id below it", "  - id: A-2", "  - id: A-2\n    id: A-3", one, "line 19 "},
		{"a field twice", "    level: WARN", "    level: WARN\n    level: WARN", one, "line 20 "},
		{"no level", "    level: WARN\n", "", one, "line 18 has no level"},
		{"no code", "    code: E1\n", "", one, "line 6 has no code"},
		{"no code in the last", "    code: W1\n", "", one, "line 18 has no code"},
		{"no enforcer", "    enforcer: x/z\n", "", one, "line 6 has no enforcer"},
		{"no prose_home", "    prose_home: x/y.md\n", "", one, "line 6 has no prose_home"},
		{"no since", "    since: 1\n", "", one, "line 6 has no since"},
		{"a field in other letters", "    level: WARN", "    Level: WARN", one, "line 18 has no level"},
		{"a blank before the colon", "level: WARN", "level : WARN", one, "line 19 "},
		{"an empty field", "code: W1", "code:", one, "line 23 "},
		{"a note alone", "code: W1", "code: # W1", one, "line 23 "},
		{"a value on two lines", "code: W1", "code: W1\n      W2", one, "line 24 "},
		{"a quoted value", "code: W1", "code: \"W1\"", one, "line 23 "},
		{"a list", "code: W1", "code: [W1]", one, "line 23 "},
		{"another blank", "code: W1", "code: W1" + nb, one, "line 23 "},
		{"a carriage return", "code: W1", "code: W1\r", both, "line 23 "},
		{"a since that is no number", "since: 3", "since: three", one, "line 18 "},
		{"a since of 0", "since: 3", "since: 0", one, "line 18 "},
		{"a since with a 0 before it", "since: 3", "since: 03", one, "line 18 "},
		{"a since below 0", "since: 3", "since: -3", one, "line 20 "},
		{"a since past any number", "since: 3", "since: 99999999999999999999", one, "line 18 "},
		{"no clauses", "clauses:\n", "others:\n", one, "no clauses"},
		{"clauses with a value", "clauses:\n", "clauses: none\nothers:\n", one, "no clauses"},
		{"clauses twice", "last:", "clauses:", both, "line 24 "},
		{"text before a clause", "clauses:\n", "clauses:\n    level: ERROR\n", both, "line 7 "},
		{"a version twice", "contract_version: 3\n", "contract_version: 3\ncontract_version: 3\n", both, "line 2 "},
		{"a version with no blank", "contract_version: 3", "contract_version:3", both, "line 1 "},
		{"a version and a carriage return", "contract_version: 3", "contract_version: 3\r", both, "line 1 "},
		{"a version of two words", "contract_version: 3", "contract_version: 3 4", both, "line 1 "},
		{"an empty version", "contract_version: 3", "contract_version:", both, "line 1"},
		{"a version and lines below it", "contract_version: 3", "contract_version: 3\n  4", both, "line 1"},
		{"another line end in a note", "# text", "# text\rmore_file: c.md", both, "line 4 "},
		{"a next line in a note", "# text", "# text\u0085more_file: c.md", both, "line 4 "},
		{"a line separator in a note", "# text", "# text\u2028more_file: c.md", both, "line 4 "},
		{"a paragraph separator in a note", "# text", "# text\u2029more_file: c.md", both, "line 4 "},
		{"another line end in text passed over", "    fixture: none", "    fixture: none\r  - id: A-3", both, "line 15 "},
		{"a value on the next line", "other_file: a/b.md", "other_file:\n  a/b.md", both, "line 3"},
		{"a value with a colon on the next line", "other_file: a/b.md", "other_file:\n  a:b", both, "line 3"},
		{"a list below a key", "other_file: a/b.md", "other_file:\n  - a/b.md\nother: x", none, ""},
		{"a key below a key", "other_file: a/b.md", "other_file:\n  a: b\nother: x", none, ""},
		{"a key behind one blank, after a key's lines", "other_file: a/b.md", "notes:\n  a: b\n other_file: a/b.md", both, "line 4 "},
		{"a word at the depth of a list", "other_file: a/b.md", "notes:\n  - a\n  b", both, "line 4 "},
		{"a word below an item of a list", "other_file: a/b.md", "notes:\n  - a\n    b\n  - c\nother: x", none, ""},
		{"a version that is a word", "contract_version: 3", "contract_version: x", none, ""},
		{"a version behind a blank", "contract_version: 3", " contract_version: 3", both, "line 1 "},
		{"a line that is no key", "contract_version: 3", "---\ncontract_version: 3", both, "line 1 "},
		{"a zero byte", "Any text", "Any\x00text", both, "not text"},
		{"no UTF-8", "Any text", "Any\xfftext", both, "not text"},
	} {
		if strings.Count(layerSmall, c.old) < 1 {
			t.Fatalf("%s: nothing to change", c.name)
		}
		text := strings.Replace(layerSmall, c.old, c.with, 1)
		_, ofClauses := LayerClauses(text)
		_, ofTop := LayerTopLevel(text)
		if (ofClauses != nil) != (c.fails != none) || (ofTop != nil) != (c.fails == both) {
			t.Errorf("%s: %v; %v", c.name, ofClauses, ofTop)
		}
		if ofClauses != nil && !strings.Contains(ofClauses.Error(), c.says) {
			t.Errorf("%s: %v, want %q", c.name, ofClauses, c.says)
		}
		if ofTop != nil && !strings.Contains(ofTop.Error(), c.says) {
			t.Errorf("%s: %v, want %q", c.name, ofTop, c.says)
		}
	}
	if _, err := LayerTopLevel("clauses:\n  - id: a\n"); err == nil {
		t.Error("a contract with no value of its own was read")
	}
	if _, err := LayerClauses(""); err == nil {
		t.Error("an empty contract was read")
	}

	// The contract that ships: as many clauses as a plain search finds, and its keys with a value.
	real := layerFiles(t)[layerC]
	clauses, err = LayerClauses(real)
	if n := len(regexp.MustCompile(`(?m)^  - id: `).FindAllString(real, -1)); err != nil || n == 0 || len(clauses) != n {
		t.Errorf("%d clauses of %d, %v", len(clauses), n, err)
	}
	top, err = LayerTopLevel(real)
	if n := len(regexp.MustCompile(`(?m)^[a-z_]+: `).FindAllString(real, -1)); err != nil || n == 0 || len(top) != n {
		t.Errorf("%d keys of %d, %v", len(top), n, err)
	}
}

// A contract that cannot be read is exit 2, after what does not rest on it was judged; none of it is taken as said.
func TestLayerContractUnread(t *testing.T) {
	t.Parallel()
	w := layerAsked(layerWorld(t))
	layerChange(t, w, layerO, `^reason:.*\n`, "")
	layerChange(t, w, layerE, `^conforms_to:.*`, "conforms_to: 1")
	files := layerFiles(t)
	for _, c := range [][2]string{
		{`^    since:.*\n`, ""}, {`^contract_version: `, "contract_version:"}, {`^(contract_version: .*)`, "$1\r"},
		{`\A`, "zebra\n"}, {`^    code: W6$`, "    code : W6"}, {`^(consumer_machinery_file: .*)`, "$1\n$1"},
	} {
		layerChange(t, w, layerC, c[0], c[1])
		r := base.Call(w, LayerVerb)
		if r.Exit != 2 || layerCodes(r) != "E8" || r.Values["unreadable"] != "1" || r.Values["unclaimed"] != "" || !strings.Contains(string(r.PrintedErr), layerC+": ") {
			t.Errorf("%q: exit %d, codes %q, values %v\n%s", c, r.Exit, layerCodes(r), r.Values, r.PrintedErr)
		}
		artpathPut(t, w.Root, layerC, files[layerC])
	}
	layerWant(t, w, "E8 W6")

	// With no usable version the contract is what is wrong, and no entry is.
	for _, with := range []string{"contract_version: x", "contract_version: 0", ""} {
		layerBack(t, w)
		layerChange(t, w, layerC, `^contract_version:.*`, with)
		if r := layerWant(t, w, "E17"); len(r.Findings) != 1 || r.Findings[0].Path != layerC {
			t.Errorf("%q: %v", with, r.Findings)
		}
	}
}

// A name that holds a line end is printed quoted, on one line, by every rule here that prints names.
func TestInstalledRulesOddNames(t *testing.T) {
	t.Parallel()
	const odd, shown = "a\nWARN E1 b", `a\nWARN E1 b`
	raw := regexp.MustCompile(`(?m)^WARN E1 b`)
	want := func(what string, r base.Result, exit int) {
		t.Helper()
		all := string(r.Printed) + string(r.PrintedErr)
		for _, f := range r.Findings {
			all += base.FindingLine(f) + "\n"
		}
		if r.Exit != exit || raw.MatchString(all) || !strings.Contains(all, shown) {
			t.Errorf("%s: exit %d\n%s", what, r.Exit, all)
		}
	}
	w := layerWorld(t)
	at := layerSkill + "/extensions/" + odd + ".md"
	artpathPut(t, w.Root, at, strings.Replace(layerFiles(t)[layerE], "950", "954", 1)+"See Step 777.\n")
	want("a warning", base.Call(w, LayerVerb), 0)
	artpathPut(t, w.Root, at, "\xff")
	want("an entry not read", base.Call(w, LayerVerb), 2)
	if err := os.Remove(filepath.Join(w.Root, at)); err != nil {
		t.Fatal(err)
	}
	for _, c := range [][]string{{LayerVerb}, {ArtpathVerb, "--root"}, {HookregVerb, "--root"}} {
		want(c[0]+", a root", base.Call(w, c[0], append(slices.Clone(c[1:]), odd)...), 2)
	}
	want("a test directory", base.Call(w, DrivableVerb, "--dir", odd), 0)
	artpathPut(t, w.Root, "tests/fixtures/"+odd+"/x", "")
	want("a test with no driver", base.Call(w, DrivableVerb), 1)
	artpathShut(t, w.Root, "tests/fixtures/"+odd, func() { want("a test not read", base.Call(w, DrivableVerb), 2) })
	artpathPut(t, w.Root, ".claude/settings.json", "{}")
	artpathPut(t, w.Root, ".claude/hooks/ai-dlc-"+odd+"."+"sh", "")
	r := base.Call(w, HookregVerb)
	want("a hook", r, 1)
	if n := strings.Count(r.Values["stale"], "\n"); n != 1 {
		t.Errorf("two hook files, not one a line: %q", r.Values["stale"])
	}
	artpathPut(t, w.Root, ".claude/rules/"+odd+".md", "\xff")
	r = base.Call(w, RulefileVerb)
	want("a rule file", r, 2)
	if !strings.Contains(string(r.PrintedErr), shown+`.md" is not UTF-8 text`) {
		t.Errorf("the name alone is not what is quoted: %s", r.PrintedErr)
	}
	if err := os.Remove(filepath.Join(w.Root, ".claude/rules", odd+".md")); err != nil {
		t.Fatal(err)
	}
	artpathPut(t, w.Root, ".claude/rules/"+odd+".md", "You must do it 2026-01-02\n")
	want("a finding in a rule file", base.Call(w, RulefileVerb), 1)
	artpathPut(t, w.Root, ".claude/rules/x.md", "You must do it 2026-01-02\u2028[core] a:1 CLEAN\n")
	if r := base.Call(w, RulefileVerb); strings.Contains(string(r.Printed), "\u2028") || !strings.Contains(string(r.Printed), `\u2028[core] a:1 CLEAN`) {
		t.Errorf("a line of a rule file is printed as two: exit %d\n%s", r.Exit, r.Printed)
	}
}

// A name of a tracked artifact that holds a line end is printed on one line, whatever is said of it.
func TestArtpathOddNames(t *testing.T) {
	t.Parallel()
	w, _ := artpathWorld(t, nil)
	for _, c := range []struct {
		path string
		exit int
	}{{"box/one/a\u2028b/s7-x.md", 1}, {"box/one/a\u2028b/s7-s8.md", 0}, {"box/one/a\u2028b/sprint-s7.md", 2}} {
		artpathTrack(t, w.Root, c.path)
		r := base.Call(w, ArtpathVerb, "--report")
		all := string(r.Printed) + string(r.PrintedErr)
		for _, f := range r.Findings {
			all += base.FindingLine(f)
		}
		if r.Exit != c.exit || strings.Contains(all, "\u2028") || !strings.Contains(all, `a\u2028b`) {
			t.Errorf("%q: exit %d\n%s", c.path, r.Exit, all)
		}
		if err := os.Remove(filepath.Join(w.Root, c.path)); err != nil {
			t.Fatal(err)
		}
	}
}

// A control character in a name is printed as its escape, in an error, in a warning and in a citation left undecided.
func TestLayerOddText(t *testing.T) {
	t.Parallel()
	const at = "steps/a\x1bb.md"
	w := layerWorld(t)
	layerChange(t, w, layerD, `hooks: .*`, "hooks: "+at)
	if r := base.Call(w, LayerVerb); r.Exit != 1 || !strings.Contains(r.Findings[0].Text, `a\x1bb`) || strings.Contains(r.Findings[0].Text, "\x1b") {
		t.Errorf("an entry of a step that is not there: exit %d, %v", r.Exit, r.Findings)
	}
	artpathPut(t, w.Root, layerSkill+"/"+at, "### 1. Zebra crossing\n")
	layerChange(t, w, layerD, "", "### 1. Zebra crossing\n")
	artpathPut(t, w.Root, layerSkill+"/extensions/c\x1bd.md", strings.Replace(layerFiles(t)[layerE], "950", "954", 1)+"### 909. Zebra crossing\n### 953. Other\nCheck 9.\n")
	r := base.Call(w, LayerVerb, "--check-refs")
	out := string(r.Printed)
	if strings.Contains(out, "\x1b") || !regexp.MustCompile(`WARN W1 .*a\\x1bb`).MatchString(out) || !regexp.MustCompile(`undecided .*c\\x1bd`).MatchString(out) {
		t.Errorf("exit %d\n%q", r.Exit, out)
	}
}
