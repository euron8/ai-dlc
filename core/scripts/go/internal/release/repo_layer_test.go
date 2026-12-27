package release

import (
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/checks"
)

// found is a finding list as `RULE path:line` words, in the order found.
func found(f []base.Finding) string {
	var out []string
	for _, x := range f {
		s := x.Rule + " " + x.Path
		if x.Line > 0 {
			s += ":" + strconv.Itoa(x.Line)
		}
		out = append(out, s)
	}
	return strings.Join(out, " / ")
}

func text(s string) *string { return &s }

func TestRepoNames(t *testing.T) {
	for _, c := range []struct {
		text, word string
		want       bool
	}{{"E1", "E1", true}, {"xE1 E1.", "E1", true}, {"E10", "E1", false}, {"HARD-E1", "E1", false}, {"E1_", "E1", false}, {"E1-", "E1", false},
		{"éE1é", "E1", true}, {"E1E1", "E1", false}, {"", "E1", false}, {"x", "", false}, {"E1\x00", "E1", true}} {
		if got := repoNames(c.text, c.word); got != c.want {
			t.Errorf("%q in %q: %v", c.word, c.text, got)
		}
	}
}

func TestRepoEnforcers(t *testing.T) {
	c := func(enf, code string) []checks.LayerClause {
		return []checks.LayerClause{{ID: "LC-1", Enforcer: enf, Code: code}}
	}
	files := map[string]*string{"here": text("say E1"), "gone": nil, "old": nil}
	replaced := func(o string) bool { return o == "old" }
	for _, x := range []struct {
		in   []checks.LayerClause
		want int
	}{{c("here", "E1"), 0}, {c("here", "E2"), 1}, {c("gone", "E1"), 1}, {c("old", "E1"), 0}} {
		if got := repoEnforcers(x.in, files, replaced); len(got) != x.want {
			t.Errorf("%v: %v", x.in, got)
		}
	}
}

func TestRepoPointers(t *testing.T) {
	in := "other:\n  - path: a\n    role: pointer\nabsorbed_from:\n  - path: b\n    role: home\n  # note\n  - path: c # x\n    role: pointer # why\n\nclauses:\n  - path: d\n    role: pointer\n"
	for _, text := range []string{in, strings.ReplaceAll(in, "\n", "\r\n")} {
		if got, err := repoPointers(text); !reflect.DeepEqual(got, []string{"c"}) || err != nil {
			t.Errorf("%q %v", got, err)
		}
	}
	for _, role := range []string{" \"pointer\"", " pointers", "", " Pointer"} {
		if _, err := repoPointers("absorbed_from:\n  - path: c\n    role:" + role + "\n"); err == nil {
			t.Errorf("the role %q was taken", role)
		}
	}
	if _, err := repoPointers("absorbed_from:\n  - path: c\n    role: none\nx:\n    role: other\n"); err != nil {
		t.Error(err)
	}
}

func TestRepoHomes(t *testing.T) {
	clauses := []checks.LayerClause{{ID: "LC-A", Level: "ERROR", Code: "E1", ProseHome: "h"}, {ID: "LC-B", Level: "WARN", Code: "W1", ProseHome: "h"}}
	const good = "- **[LC-A]** ERROR — E1 stops.\n- **[LC-B]** WARN — W1 says.\n"
	for _, c := range []struct{ name, home, pointer, want string }{
		{"agree", good, "E1 is LC-A\n", ""},
		{"level", strings.Replace(good, "WARN", "ERROR", 1), "", "I61 h:2"},
		{"no level", strings.Replace(good, "WARN —", "", 1), "", "I61 h:2"},
		{"level with a tail", strings.Replace(good, "WARN", "WARNING", 1), "", "I61 h:2"},
		{"unknown clause", good + "- **[LC-C]** WARN\n", "", "I61 h:3"},
		{"id missing", "- **[LC-A]** ERROR\n", "", "I38 h"},
		{"code alone in a list item", good + "- E1 again\n", "", "I62 h:3"},
		{"code alone in a paragraph", good + "\nmore\nE1 again\n\nend\n", "", "I62 h:4"},
		{"a longer code", good + "\nE10 again\n", "", ""},
		{"clause in the next item", good + "- E1\n- LC-A\n", "", "I62 h:3"},
		{"clause on the item's second line", good + "- E1\n  LC-A\n", "", ""},
		{"a deep item belongs to its parent", good + "- LC-A\n    - E1\n", "", ""},
		{"an empty line in a fence joins", good + "\n```\nE1\n\nLC-A\n```\n", "", ""},
		{"an empty line of spaces cuts", good + "\nE1\n \t\nLC-A\n", "", "I62 h:4"},
		{"pointer", good, "see W1\n", "I62 p:1"},
		{"no bullet", "LC-A LC-B\n", "", "I61 " + repoContract},
		{"a bullet's id is another letter", good + "- **[LC-é]** WARN\n", "", "I61 h:3"},
		{"a bullet names no id", good + "- **[LC-]** WARN\n", "", "I61 h:3"},
		{"a bullet's id is not closed", good + "- **[LC-A] WARN\n", "", "I61 h:3"},
	} {
		files := map[string]*string{"h": text(c.home), "p": text(c.pointer)}
		if got := found(repoHomes(clauses, []string{"p"}, files)); got != c.want {
			t.Errorf("%s: %q", c.name, got)
		}
	}
	files := map[string]*string{"h": nil, "p": nil}
	if got := found(repoHomes(clauses, []string{"p"}, files)); got != strings.Join([]string{"I38 " + repoContract, "I38 " + repoContract, "I62 " + repoContract, "I61 " + repoContract}, " / ") {
		t.Errorf("both missing: %q", got)
	}
}

func TestRepoItem(t *testing.T) {
	for in, want := range map[string]string{"- a": "a", " \t*  b": "b", "12. c": "c", "+ d": "d", "-e": "-", "1 f": "-", ". g": "-", "": "-", "-": "-", "1.": "-", "- ": "", "a - b": "-", "-\u00a0h": "-"} {
		got, ok := repoItem(in)
		if !ok {
			got = "-"
		}
		if got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestRepoContractValues(t *testing.T) {
	top := func() map[string]string {
		return map[string]string{"contract_version": "20", "consumer_crosswalk_file": "x/c.md", "consumer_pr_class_file": "x/p.md", "consumer_story_fields_file": "s.md"}
	}
	for in, want := range map[string]string{"a\nconforms_to: 20  # n\nconforms_to: 9\n": "", "conforms_to: 9\n": "I78 " + repoExtReadme + ":1", "conforms_to:\n": "I78 " + repoExtReadme + ":1",
		"conforms_to: 200\n": "I78 " + repoExtReadme + ":1", " conforms_to: 20\n": "I78 " + repoExtReadme, "": "I78 " + repoExtReadme} {
		if got := found(repoVersionExample(top(), in)); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
	if got := found(repoVersionExample(nil, "conforms_to: 20\n")); got != "I78 "+repoContract {
		t.Error(got)
	}
	const install = "consumer_crosswalk_file: consumer_pr_class_file: consumer_story_fields_file:"
	all := map[string]bool{"c.md": true, "p.md": true, "s.md": true}
	if got := repoSeeds(top(), install, all); got != nil {
		t.Error(got)
	}
	if got := found(repoSeeds(top(), install+" x/p.md", all)); got != "I70 "+repoInstall {
		t.Error(got)
	}
	if got := found(repoSeeds(top(), "consumer_pr_class_file: consumer_story_fields_file consumer_crosswalk_file:", all)); got != "I73 "+repoInstall {
		t.Error(got)
	}
	if got := found(repoSeeds(top(), install, map[string]bool{"p.md": true, "s.md": true})); got != "I67 "+repoContract {
		t.Error(got)
	}
	less := top()
	delete(less, "consumer_story_fields_file")
	if got := found(repoSeeds(less, install, all)); got != "I73 "+repoContract {
		t.Error(got)
	}
}

func TestRepoBandIDs(t *testing.T) {
	head := "### 1. a\n#### Check 19b — b\n## H1. c\n### 5j-x . d\n### XAP. e\n### XAPQ. f\n# 7. g\n##### 8. h\n### 9 i\n###\t10. j\n### Rule 3 -- k\n### 2024 plan\n### 1é. l\n### . m\n### — n\n"
	var ids []string
	for _, x := range repoCheckIDs(head) {
		ids = append(ids, x.ID)
	}
	if !reflect.DeepEqual(ids, []string{"1", "19b", "H1", "5j-x", "XAP", "10"}) {
		t.Error(ids)
	}
	for in, want := range map[string]string{"### Check  951. b": "951", "###\u00a0Check\t952 — b": "952", "**953. c**": "953", "**Check 954b. c** ": "954b",
		"**955. c** and more": "", "**956 c**": "", "**H1. c**": "", " **957. c**": "", "### Check. a": "", "**958. c": "958"} {
		got := ""
		for _, x := range repoCheckIDs(in) {
			got += x.ID
		}
		if got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
	rules := repoRuleIDs("### Rule 3 -- a\n## Rule 901b: c\n# Rule 4\n### Rules 5\n### Rule x\n### Rule \n##### Rule 6\n###\tRule 7 --\n###  Rule 8 --\n### Rule\u00a0 9 --\n")
	if !reflect.DeepEqual(rules, []repoID{{"3", 1}, {"901", 2}, {"7", 8}, {"8", 9}, {"9", 10}}) {
		t.Error(rules)
	}
	for id, want := range map[string]int{"899": 0, "899z": 0, "900": 1, "901a": 1, "99999999999999999999999": 1, "18446744073709551616": 1, "X": 1, "XAP": 1, "AX": 0, "H1": 0} {
		if got := repoInBand("p", []repoID{{id, 4}}, 900, "X"); len(got) != want {
			t.Errorf("%s: %v", id, got)
		}
	}
}

func TestRepoBackfill(t *testing.T) {
	licensed := func(s string) bool { return s == "chore(s299): backfill after #828" }
	const good = "`chore(s<N>): backfill after #<PR>`"
	for in, want := range map[string]string{"x " + good + "\n`chore(s<N>): rotate`\n": "", "`chore(s<N>): backfill #<PR>`": "I51 r:1", "none\n": "I51 r",
		good + good: "I51 r", "chore(s<N>): backfill after #<PR>": "I51 r", "`chore(s<N>): backfill after #<PR>\n": "I51 r"} {
		if got := found(repoBackfill("r", in, licensed)); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

// repoSeams puts C6's and C4's answers in place for one test.
func repoSeams(t *testing.T, l repoLayer, problems []string) {
	t.Helper()
	c6, c4 := repoSeamC6, repoSeamC4
	t.Cleanup(func() { repoSeamC6, repoSeamC4 = c6, c4 })
	repoSeamC6 = func() repoLayer { return l }
	repoSeamC4 = func(base.World) (func(string) bool, func(string) ([]string, error), error) {
		return func(string) bool { return true }, func(string) ([]string, error) { return problems, nil }, nil
	}
}

// TestRepoProseWired: a phrase is reported once, and only a role file at the top of its folder names a role.
func TestRepoProseWired(t *testing.T) {
	judge := func(w base.World, id string) (string, error) {
		for _, r := range repoMapRulesC() {
			if r.IDs[0] == id {
				f, err := r.Judge(newRepoTree(w))
				return found(f), err
			}
		}
		t.Fatal(id)
		return "", nil
	}
	w, _ := basetest.World(t)
	put(t, w, repoSkillFile, "x\n")
	put(t, w, "core/rules/r"+repoMD, "x\n")
	put(t, w, "templates/t"+repoMD+".template", "x\n")
	put(t, w, repoStepsDir+"/s"+repoMD, "Fix all findings with `sub/a`.\n")
	if f, err := judge(w, "I90"); f != "" || err == nil {
		t.Errorf("no role file: %q %v", f, err)
	}
	put(t, w, repoRolesDir+"/sub/a"+repoMD, "x\n")
	if f, err := judge(w, "I90"); f != "" || err == nil {
		t.Errorf("no role file at the top: %q %v", f, err)
	}
	put(t, w, repoRolesDir+"/dev"+repoMD, "x\n")
	if f, err := judge(w, "I90"); f != "I90 "+repoStepsDir+"/s"+repoMD+":1" || err != nil {
		t.Errorf("a file below the top names no role: %q %v", f, err)
	}
	put(t, w, repoStepsDir+"/s"+repoMD, "Fix all findings with `dev`.\nRule 8: 2+ passes\n")
	if f, err := judge(w, "I90"); f != "" || err != nil {
		t.Errorf("a named role: %q %v", f, err)
	}
	if f, err := judge(w, "I96"); f != "I96 "+repoStepsDir+"/s"+repoMD+":2" || err != nil {
		t.Errorf("one phrase is one finding: %q %v", f, err)
	}
}

func TestRepoLayerRules(t *testing.T) {
	basetest.Alone(t)
	judge := func(w base.World, id string) (string, error) {
		for _, r := range repoMapRulesC() {
			if r.IDs[0] == id {
				f, err := r.Judge(newRepoTree(w))
				return found(f), err
			}
		}
		t.Fatal(id)
		return "", nil
	}
	w, _ := basetest.World(t)
	for _, id := range []string{"I36", "I67", "I45", "I51"} {
		if f, err := judge(w, id); err == nil {
			t.Errorf("%s on an empty tree: %q", id, f)
		}
	}
	clauses := []checks.LayerClause{{ID: "LC-A", Level: "WARN", Code: "W1", Enforcer: "scripts/x", ProseHome: "h"}}
	layer := repoLayer{BandFloor: 900, BandAlphaPrefix: "X",
		Clauses: func(s string) ([]checks.LayerClause, error) {
			if s == "bad\n" {
				return nil, errors.New("line 1")
			}
			return clauses, nil
		},
		TopLevel: func(s string) (map[string]string, error) {
			if s == "bad\n" {
				return nil, errors.New("line 1")
			}
			return map[string]string{"contract_version": "1"}, nil
		}}
	repoSeams(t, layer, []string{"no row"})
	put(t, w, "scripts/x", "W1\n")
	put(t, w, "h", "- **[LC-A]** WARN W1\n")
	put(t, w, repoExtReadme, "conforms_to: 1\n")
	put(t, w, repoInstall, "x\n")
	put(t, w, repoGateFile, "### 1. a\n### 900. b\n")
	put(t, w, repoSkillFile, "### Rule 1 -- a\n")
	put(t, w, repoStepsDir+"/retro"+repoMD, "`chore(s<N>): backfill`\n")
	put(t, w, repoContract, "bad\n")
	for _, id := range []string{"I36", "I67"} {
		if f, err := judge(w, id); err == nil {
			t.Errorf("%s on a contract that cannot be read: %q", id, f)
		}
	}
	put(t, w, repoContract, "x\n")
	for id, want := range map[string]string{"I36": "", "I67": "I67 " + repoContract + " / I70 " + repoContract + " / I73 " + repoContract,
		"I45": "I45 " + repoGateFile + ":2", "I51": "I16 " + repoAnchors} {
		if f, err := judge(w, id); f != want || err != nil {
			t.Errorf("%s: %q %v", id, f, err)
		}
	}
	put(t, w, repoSkillFile, "no rule\n")
	if f, err := judge(w, "I45"); err == nil || f == "" {
		t.Errorf("a skill with no rule: %q %v", f, err)
	}
	clauses[0].Enforcer = "scripts/validate-enforcement-map" + ".sh"
	if f, err := judge(w, "I36"); f != "" || err != nil {
		t.Errorf("an enforcer a verb replaced: %q %v", f, err)
	}
	const noted = "scripts/a-test-row-with-no-verb"
	if len(base.Replaced(noted)) == 0 { // a second run in one process has the row already
		base.AddReplaced(base.Replacement{Old: noted, Note: "not built"})
	}
	clauses[0].Enforcer = noted
	if f, err := judge(w, "I36"); f == "" || err != nil {
		t.Errorf("an enforcer that is gone and has no verb: %q %v", f, err)
	}
	clauses = nil
	if _, err := judge(w, "I36"); err == nil {
		t.Error("a contract with no clause passed")
	}
}
