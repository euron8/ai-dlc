package release

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

func TestRepoCatalog(t *testing.T) {
	mark := func(id string) string { return "<!-- CHECK_LOADED: " + id + " -->\n" }
	rows := func(ids ...string) (m checks.AdjudMap) {
		for i, id := range ids {
			m.Checks = append(m.Checks, checks.AdjudMapCheck{ID: id, Line: 10 + i})
		}
		return m
	}
	good := "### 1. a\n" + mark("1") + "### H2. b\n" + mark("H2") + "### 3a. c\n" + mark("3a") + "## Words\n" + mark("failure")
	all := []string{"1", "H2", "3a", "failure"}
	for _, c := range []struct {
		name, gate string
		ids        []string
		want       string
	}{
		{"agree", good, all, ""},
		{"the form shown in prose is no anchor", good + "`" + mark("<id>") + mark("<id>"), all, ""},
		{"an anchor twice", good + mark("1"), all, ""},
		{"no row", good, all[1:], "I1 " + repoGateFile + ":2"},
		{"an anchor twice and no row", good + mark("1"), all[1:], "I1 " + repoGateFile + ":2"},
		{"no anchor", good, append([]string{"9"}, all...), "I2 " + repoMapFile + ":10"},
		{"a heading with no anchor", good + "### 9. x\n", all, "I6 " + repoGateFile + ":9"},
		{"an anchor with no heading", good + "### 9 x\n" + mark("9"), append([]string{"9"}, all...), "I6 " + repoGateFile + ":10"},
		{"an anchor with a blank before it", good + "### 9. x\n " + mark("9"), all, "I6 " + repoGateFile + ":9"},
		{"the word Check in a heading", good + "### Check 9. x\n", all, "I6 " + repoGateFile + ":9"},
		{"the word Check after wide blanks", good + "##\u00a0Check\u20039\n", all, "I6 " + repoGateFile + ":9"},
		{"the word Check and no number", good + "### Check it\n", all, ""},
		{"a letter that only looks the same", strings.Replace(good, "### H2", "### \u041d2", 1), all, "I6 " + repoGateFile + ":4"},
		{"line ends of two bytes", strings.ReplaceAll(good, "\n", "\r\n"), all, ""},
	} {
		f, err := repoCatalog(c.gate, rows(c.ids...))
		if got := found(f); got != c.want || err != nil {
			t.Errorf("%s: %q %v", c.name, got, err)
		}
	}
	for name, c := range map[string]struct {
		gate string
		m    checks.AdjudMap
	}{"no anchor": {"### 1. a\n", rows("1")}, "no heading": {mark("failure"), rows("failure")}, "no row": {good, rows()}} {
		if _, err := repoCatalog(c.gate, c.m); err == nil {
			t.Errorf("%s was an answer", name)
		}
	}
}

func TestRepoEmptyVerdict(t *testing.T) {
	v := checks.AdjudMapEmpty{Token: "SAW NOTHING", Readers: []string{"a", "b"}, Retired: []string{"VACUOUS", "EMPTY RUN"}, Line: 7}
	for _, c := range []struct{ name, a, want string }{
		{"named", "x SAW NOTHING.\n", ""},
		{"never named", "x saw nothing\n", "I93 a"},
		{"over a line end", "SAW\nNOTHING", "I93 a"},
		{"a wide blank in it", "SAW\u00a0NOTHING", "I93 a"},
		{"an old name too", "SAW NOTHING\n\nVACUOUS\n", "I93 a:3"},
		{"the old names alone", "VACUOUS EMPTY RUN", "I93 a / I93 a:1 / I93 a:1"},
	} {
		f, err := repoEmptyVerdict(v, map[string]*string{"a": text(c.a), "b": text("SAW NOTHING")})
		if got := found(f); got != c.want || err != nil {
			t.Errorf("%s: %q %v", c.name, got, err)
		}
	}
	if f, err := repoEmptyVerdict(v, map[string]*string{"b": text("SAW NOTHING")}); found(f) != "I93 "+repoMapFile+":7" || err != nil {
		t.Errorf("a reader that is not there: %v %v", f, err)
	}
	for _, bad := range []checks.AdjudMapEmpty{{Readers: v.Readers, Retired: v.Retired}, {Token: v.Token, Retired: v.Retired}, {Token: v.Token, Readers: v.Readers}} {
		if _, err := repoEmptyVerdict(bad, nil); err == nil {
			t.Errorf("%+v was judged", bad)
		}
	}
}

func TestRepoKinds(t *testing.T) {
	for in, want := range map[string]string{
		"kind: a\n\nkind: b | a |c \nkind: x | y\n": "",
		"kind:\t a\t|\vb | c\r\n":                   "",
		"kind: a\u00a0|b|c\n":                       "I46 " + repoExtReadme + ":1 / I46 " + repoExtReadme + ":1",
		"kind: a | b\n":                             "I46 " + repoExtReadme + ":1",
		"\nkind: a | b | c | d\n":                   "I46 " + repoExtReadme + ":2",
		"kind: a | b | \u0441\n":                    "I46 " + repoExtReadme + ":1 / I46 " + repoExtReadme + ":1",
	} {
		if f, err := repoKinds(in, []string{"a", "b", "c"}); found(f) != want || err != nil {
			t.Errorf("%q: %v %v", in, f, err)
		}
	}
	for in, kinds := range map[string][]string{"kind: a\n": {"a", "b"}, " kind: a | b\n": {"a", "b"}, "kind: a |\n": {"a", "b"}, "kind: a | b\n": {"a"}} {
		if _, err := repoKinds(in, kinds); err == nil {
			t.Errorf("%q against %q was judged", in, kinds)
		}
	}
}

// TestRepoClosedSetRows: a row of the vocabulary table gives its owner's whole set.
func TestRepoClosedSetRows(t *testing.T) {
	sets := map[string][]string{"I46": checks.LayerKinds, "I72": checks.CloseTrunkClassKeys()}
	for _, v := range repoVocabularies() {
		if want, ok := sets[v.ID]; ok {
			if got := v.Set(); !slices.Equal(got, want) || len(got) < 4 {
				t.Errorf("%s: %q, want %q", v.ID, got, want)
			}
			delete(sets, v.ID)
		}
	}
	if len(sets) > 0 {
		t.Errorf("no row for %v", sets)
	}
}

func TestRepoMajorCeiling(t *testing.T) {
	const says = "`findings_major - findings_major_underived <= "
	for in, want := range map[string]string{says + "3`\n": "", "\n" + says + "2`\n": "I101 " + repoAdversary + ":2", says + "33`": "I101 " + repoAdversary + ":1",
		says + "03`": "I101 " + repoAdversary + ":1", says + "3` " + says + "4`\n": "I101 " + repoAdversary + ":1"} {
		if f, err := repoMajorCeiling(in, 3); found(f) != want || err != nil {
			t.Errorf("%q: %v %v", in, f, err)
		}
	}
	for _, in := range []string{"", "three MAJOR\n", strings.Replace(says, " ", "\u00a0", 2) + "3"} {
		if _, err := repoMajorCeiling(in, 3); err == nil {
			t.Errorf("%q was judged", in)
		}
	}
}

// repoOwnersTree is a tree on which every rule that asks another unit agrees, in the smallest form the owners read.
func repoOwnersTree(t *testing.T, w base.World) {
	t.Helper()
	retro, enforcer, home := repoStepsDir+"/retro"+repoMD, "core/scripts/x", repoSkillDir+"/overrides/README"+repoMD
	put(t, w, repoGateFile, "### 5. a\n<!-- CHECK_LOADED: 5 -->\n### 7. b\n<!-- CHECK_LOADED: 7 -->\n")
	put(t, w, repoMapFile, "empty_subject_verdict:\n  token: SAW NOTHING\n  emitters:\n    - "+enforcer+"\n  readers:\n    - "+retro+"\n  retired:\n    - VACUOUS\nchecks:\n"+
		"  - id: \"5\"\n    gate_types: [universal]\n  - id: \"7\"\n    gate_types: [universal]\n")
	put(t, w, retro, "`chore(s<N>): backfill #<PR>` or SAW NOTHING\n")
	put(t, w, repoAdversary, "findings_major - findings_major_underived <= 3\n")
	put(t, w, repoExtReadme, "kind: check | step-domain | role | qualifier\nconforms_to: 4\n")
	put(t, w, repoClassPage, "## The grammar\n- `class: x`\n- `paths: x`\n- `added: x`\n- `capture: x`\n- `validator: x`\n")
	put(t, w, repoSkillFile, "### Rule 8 -- a\n")
	put(t, w, repoInstall, "consumer_crosswalk_file: consumer_pr_class_file: consumer_story_fields_file:\n")
	for _, n := range []string{"c", "p", "s"} {
		put(t, w, repoTemplates+"/"+n+repoMD, "")
	}
	put(t, w, enforcer, "E1\n")
	put(t, w, home, "- **[LC-A]** ERROR, E1.\n")
	put(t, w, repoContract, "contract_version: 4\nconsumer_crosswalk_file: at/c.md\nconsumer_pr_class_file: at/p.md\nconsumer_story_fields_file: at/s.md\n"+
		"absorbed_from:\n  - path: "+home+"\n    role: home\nclauses:\n  - id: LC-A\n    level: ERROR\n    since: 1\n    prose_home: "+home+"\n    enforcer: "+enforcer+"\n    code: E1\n")
	put(t, w, repoOwnersSchema, `{"region_label": "head", "header_lines": ["x"], "fields": {"sprint": {"required": true, "pattern": "^[0-9]+$"}},
		"backfill_commit": {"subject_pattern": "^chore\\(s[0-9]+\\): backfill #[0-9]+$", "paths": ["a"]}}`)
	put(t, w, repoAnchors, record.CloseAnchorsRender("head")+"\n- sprint: 4\n")
}

const repoOwnersSchema = "core/schemas/audit-anchors.json"

// TestRepoOwners runs each rule that asks another unit on that unit's own answer: on files that agree, on a
// file with one fault, and without the file the owner reads.
func TestRepoOwners(t *testing.T) {
	made, _ := basetest.World(t)
	retro := repoStepsDir + "/retro" + repoMD
	rule := func(id string) repoMapRule {
		for _, r := range repoMapRules() {
			if r.IDs[0] == id {
				return r
			}
		}
		t.Fatal(id)
		return repoMapRule{}
	}
	for _, c := range []struct{ id, file, old, now, want string }{
		{"I1", repoGateFile, "### 5.", "### Check 5.", "I6 " + repoGateFile + ":1 / I6 " + repoGateFile + ":2"},
		{"I1", repoMapFile, "id: \"5\"", "id: \"6\"", "I2 " + repoMapFile + ":10 / I1 " + repoGateFile + ":2"},
		{"I93", retro, "SAW NOTHING", "VACUOUS", "I93 " + retro + " / I93 " + retro + ":1"},
		{"I46", repoExtReadme, "check | ", "", "I46 " + repoExtReadme + ":1"},
		{"I72", repoClassPage, "`added:", "`adds:", "I72 " + repoClassPage + ":1 / I72 " + repoClassPage + ":1"},
		{"I101", repoAdversary, "3", "4", "I101 " + repoAdversary + ":1"},
		{"I51", retro, "(s<N>)", "(<N>)", "I51 " + retro},
		{"I51", retro, "backfill #<PR>", "backfill #<PR> again", "I51 " + retro + ":1"},
		{"I51", repoAnchors, "sprint: 4", "sprint: four", "I16 " + repoAnchors},
		{"I45", repoGateFile, "### 5.", "### 900.", "I45 " + repoGateFile + ":1"},
		{"I45", repoSkillFile, "Rule 8", "Rule 900", "I45 " + repoSkillFile + ":1"},
		{"I67", repoExtReadme, "conforms_to: 4", "conforms_to: 3", "I78 " + repoExtReadme + ":2"},
		{"I38", repoContract, "level: ERROR", "level: WARN", "I61 " + repoSkillDir + "/overrides/README" + repoMD + ":1"},
	} {
		w := repoFolder(t, made)
		repoOwnersTree(t, w)
		if f, err := rule(c.id).Judge(newRepoTree(w)); len(f) > 0 || err != nil {
			t.Errorf("%s on files that agree: %q %v", c.id, found(f), err)
		}
		b, err := os.ReadFile(filepath.Join(w.Root, c.file))
		if err != nil || !strings.Contains(string(b), c.old) {
			t.Fatalf("%s: %s does not hold %q: %v", c.id, c.file, c.old, err)
		}
		put(t, w, c.file, strings.Replace(string(b), c.old, c.now, 1))
		if f, err := rule(c.id).Judge(newRepoTree(w)); found(f) != c.want || err != nil {
			t.Errorf("%s with %q in %s: %q %v, want %q", c.id, c.now, c.file, found(f), err, c.want)
		}
	}
	w := repoFolder(t, made)
	repoOwnersTree(t, w)
	if err := os.Remove(filepath.Join(w.Root, retro)); err != nil {
		t.Fatal(err)
	}
	if f, err := rule("I93").Judge(newRepoTree(w)); found(f) != "I93 "+repoMapFile+":1" || err != nil {
		t.Errorf("a declared reader that is not there: %q %v", found(f), err)
	}
	for _, c := range []struct{ id, file, text string }{
		{"I1", repoMapFile, ""}, {"I1", repoMapFile, "checks:\n  - id: \"5\"\n  - id: \"5\n"}, {"I93", repoMapFile, "\xff"}, {"I72", repoClassPage, ""}, {"I38", repoContract, "clauses:\n  - id: LC-A\r\n"},
		{"I51", repoOwnersSchema, "{"}, {"I51", repoAnchors, "\xff"}, {"I51", repoOwnersSchema, `{"region_label": "head", "header_lines": [], "fields": {}}`},
	} {
		w := repoFolder(t, made)
		repoOwnersTree(t, w)
		put(t, w, c.file, c.text)
		if f, err := rule(c.id).Judge(newRepoTree(w)); err == nil || strings.HasSuffix(base.TrimSpaceC(err.Error()), ":") {
			t.Errorf("%s with %q in %s was judged, or for no reason: %q %v", c.id, c.text, c.file, found(f), err)
		}
		if err := os.Remove(filepath.Join(w.Root, c.file)); err != nil {
			t.Fatal(err)
		}
		if f, err := rule(c.id).Judge(newRepoTree(w)); err == nil && !strings.Contains(found(f), "I16 ") {
			t.Errorf("%s without %s was judged: %q", c.id, c.file, found(f))
		}
	}
}

// TestRepoShownNames: a file's name is printed on one line, whatever it holds.
func TestRepoShownNames(t *testing.T) {
	const odd = "core/a\n\x1bb"
	w, _ := basetest.World(t)
	put(t, w, odd, "\xff")
	put(t, w, "core/d\x1b/x", "")
	tr := newRepoTree(w)
	_, notText := tr.text(odd)
	_, notThere := tr.text(odd + "c")
	_, directory := tr.text("core/d\x1b")
	_, noDirectory := tr.under(odd)
	for i, err := range []error{notText, notThere, directory, noDirectory} {
		if err == nil || strings.ContainsAny(err.Error(), "\n\x1b") {
			t.Errorf("%d: %q", i, err)
		}
	}
	for in, want := range map[string]string{"a b\u00e9": "a b\u00e9", "a\n\x1b[31m\u009b\xff\u2028\"b": `a\n\x1b[31m\u009b\xff\u2028"b`} {
		if got := repoShown(in); got != want {
			t.Errorf("%q is shown as %q", in, got)
		}
		if got := repoFind("I1", "p", 0, "%s", in).Text; got != want {
			t.Errorf("a finding shows %q as %q", in, got)
		}
	}
	w, c := basetest.World(t)
	(repoAnswer{Unjudged: []error{errors.New("x\n\x1by")}}).result(w, "v")
	bad := func(base.World) (RenderDoc, error) { return RenderDoc{}, errors.New("x\n\x1by") }
	renderWrite(w, bad)
	renderCheck(w, bad)
	if s := c.Stderr(); strings.Count(s, `x\n\x1by`) != 3 || strings.Contains(s, "\x1b") {
		t.Errorf("%q", s)
	}
	doc := repoDocs + "a\x1b" + repoMD
	f, err := repoDeadDocs([]string{doc}, "", []repoFile{{"core/f", doc}})
	if err != nil || len(f) != 1 || strings.Contains(f[0].Text, "\x1b") {
		t.Errorf("%v %v", f, err)
	}
}

func TestRepoClassKeys(t *testing.T) {
	const good = "- `no: x`\n## The grammar\n- `a: x` y\n- `b: x`\n### More\n- `c: x`\n## Next\n- `d: x`\n"
	for in, want := range map[string]string{
		good:                                   "",
		strings.ReplaceAll(good, "\n", "\r\n"): "",
		strings.Replace(good, "### More", "## Not the end\n- `z: x`\n### More", 1): "I72 " + repoClassPage + ":2",
		strings.Replace(good, "`b:", "`e:", 1):                                     "I72 " + repoClassPage + ":2 / I72 " + repoClassPage + ":2",
		strings.Replace(good, "- `b", "- `a: x`\n- `b: x`\n- `f", 1):               "I72 " + repoClassPage + ":2",
	} {
		if f, err := repoClassKeys(in, []string{"a", "b"}); found(f) != want || err != nil {
			t.Errorf("%q: %v %v", in, f, err)
		}
	}
	if f, err := repoClassKeys(good, []string{"a", "b", "c"}); found(f) != "I72 "+repoClassPage+":2" || err != nil {
		t.Errorf("a key that is not taught: %v %v", f, err)
	}
	for _, in := range []string{"", strings.Replace(good, "## The grammar", "## A grammar", 1), strings.Replace(good, "- `b", "- b", 1)} {
		if _, err := repoClassKeys(in, []string{"a", "b"}); err == nil {
			t.Errorf("%q was judged", in)
		}
	}
	if _, err := repoClassKeys(good, []string{"a"}); err == nil {
		t.Error("one key was judged")
	}
}
