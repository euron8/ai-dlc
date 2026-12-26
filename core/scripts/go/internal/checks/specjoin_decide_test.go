package checks

import (
	"reflect"
	"strconv"
	"strings"
	"testing"
)

const (
	specJoinNB = "\u00a0" // a wide blank
	specJoinE  = "\u00e9" // a letter outside ASCII
)

func specJoinTexts(b *SpecJoinBook) string {
	var out []string
	for _, l := range b.Lines {
		out = append(out, l.Text)
	}
	return strings.Join(out, "\n")
}

// specJoinSays checks one account: exit is 0, 1 or 2 as the verb would answer it.
func specJoinSays(t *testing.T, name string, b *SpecJoinBook, exit int, says string) {
	t.Helper()
	got := 0
	if b.Failed {
		got = 1
	}
	if b.Refused {
		got = 2
	}
	if got != exit || !strings.Contains(specJoinTexts(b), says) {
		t.Errorf("%s: exit %d, want %d and a line holding %q\n%s", name, got, exit, says, specJoinTexts(b))
	}
}

func TestSpecJoinIsReason(t *testing.T) {
	for text, want := range map[string]bool{
		"it extends the ladder": true, "(it extends the ladder)": true, "**because so**": true, "ok": true,
		"reason enough": true, "caf" + specJoinE + " x1": true,
		"": false, "   ": false, "<why>": false, "`<why>`": false, "**<reason>**": false, "_<why>_": false,
		"(<why>)": false, "[reason]": false, "{why}": false, "TBD": false, "tbd": false, "N/A": false, "?": false,
		"a": false, "a b": false, "—": false, "TBD" + specJoinNB: false, specJoinNB + "todo": false,
		specJoinE + specJoinE: false, "``": false, "*": false,
	} {
		if got := SpecJoinIsReason(text); got != want {
			t.Errorf("%q a reason: %v, want %v", text, got, want)
		}
	}
}

func TestSpecJoinCaps(t *testing.T) {
	two := "- **CAP-1** one\n- **CAP-2** two\n"
	cases := []struct {
		name, text string
		caps       string // joined with a space
		refusal    string
	}{
		{"two", two, "CAP-1 CAP-2", ""},
		{"a suffix, in number order", "- **CAP-10** x\n- **CAP-1a** x\n* **CAP-2** x\n- **CAP-1** x\n", "CAP-1 CAP-1a CAP-2 CAP-10", ""},
		{"two spellings of one number", "- **CAP-1** x\n- **CAP-01** x\n", "CAP-01 CAP-1", ""},
		{"a mention of another", "- **CAP-1** supersedes CAP-9\n", "CAP-1", ""},
		{"a cited one in code", two + "- **Note:** see `CAP-9`\n", "CAP-1 CAP-2", ""},
		{"the plural in prose", two + "the CAP-3s above\n", "CAP-1 CAP-2", ""},
		{"a heading over one that is declared", two + "### CAP-1 at length\n", "CAP-1 CAP-2", ""},
		{"none", "# S\n", "", "EXAMINED NOTHING"},
		{"an empty kernel", "", "", "EXAMINED NOTHING"},
		{"mentioned alone", "- CAP-1 one\n", "", "DEFINES none"},
		{"two ids in one", "- **CAP-1** x\n- **CAP-1 and CAP-3** x\n", "", "drop these capability ids: CAP-3."},
		{"two ids after a first word", "- **CAP-1** x\n- *(old)* **CAP-3 and CAP-1** x\n", "", "ids: CAP-3."},
		{"two ids over two lines", "- **CAP-1** x\n- **CAP-1 and\n  CAP-3** x\n", "", "ids: CAP-3."},
		{"the second line past the closed mark", "- **CAP-1** x\n  as CAP-3 does\n", "CAP-1", ""},
		{"a double suffix", two + "- **CAP-3ab** x\n", "", "ids: CAP-3ab."},
		{"a numbered item", two + "1. **CAP-3** x\n", "", "ids: CAP-3."},
		{"a table row", two + "| **CAP-3** | x |\n", "", "ids: CAP-3."},
		{"a heading", two + "### CAP-3\n", "", "ids: CAP-3."},
		{"a heading naming one more", two + "### CAP-1 and CAP-3\n", "", "ids: CAP-3."},
		{"other emphasis", two + "- __CAP-3__ x\n", "", "ids: CAP-3__."},
		{"emphasis nothing closes", two + "**CAP-3 x\n", "", "ids: CAP-3."},
		{"a letter outside ASCII on the id", two + "- **CAP-3" + specJoinE + "** x\n", "", "ids: CAP-3."},
		{"small letters", two + "- **cap-3** x\n", "CAP-1 CAP-2", ""},
		{"a tab after the marker", "-\t**CAP-1** x\n", "CAP-1", ""},
		{"a wide blank after the marker", two + "-" + specJoinNB + "**CAP-3** x\n", "", "line 3 of K"},
		{"a wide blank before the marker", two + specJoinNB + "- **CAP-3** x\n", "", "line 3 of K"},
		{"a wide blank before a fence", two + specJoinNB + "```\n- **CAP-3** x\n```\n", "", "line 3 of K"},
		{"a line of one wide blank under an open mark", two + "- **CAP-1 and\n" + specJoinNB + "\nCAP-3** x\n", "", "line 4 of K"},
		{"a line of one wide blank under a closed mark", two + specJoinNB + "\nx\n", "CAP-1 CAP-2", ""},
		{"a wide blank in prose", two + "a" + specJoinNB + "b\n", "CAP-1 CAP-2", ""},
		// Fences and comments.
		{"in a fence", two + "```\n- **CAP-3** x\n```\n", "CAP-1 CAP-2", ""},
		{"after a fence", "```\nx\n```\n" + two, "CAP-1 CAP-2", ""},
		{"a fence the other mark ends", "~~~\nx\n```\n" + two, "CAP-1 CAP-2", ""},
		{"three marks inside four", two + "````\n```\n- **CAP-3** x\n```\n````\n", "CAP-1 CAP-2 CAP-3", ""},
		{"a fence nothing closes", two + "```\n- **CAP-3** x\n", "CAP-1 CAP-2", ""},
		{"in a comment", two + "<!-- - **CAP-3** x -->\n", "CAP-1 CAP-2", ""},
		{"in a comment over lines", two + "<!--\n- **CAP-3** x\n-->\n", "CAP-1 CAP-2", ""},
		{"after a comment", "<!--\nx\n-->\n" + two, "CAP-1 CAP-2", ""},
		{"behind a comment on its line", "<!-- a -->- **CAP-1** x\n", "CAP-1", ""},
	}
	for _, c := range cases {
		caps, refusal := SpecJoinCaps("K", c.text)
		if strings.Join(caps, " ") != c.caps || (refusal == "") != (c.refusal == "") || !strings.Contains(refusal, c.refusal) {
			t.Errorf("%s: %v %q, want %q %q", c.name, caps, refusal, c.caps, c.refusal)
		}
	}
}

func TestSpecJoinExpand(t *testing.T) {
	for in, want := range map[string]string{
		"LR-S1-2, -8":                  "LR-S1-2, LR-S1-8",
		"(LR-S1-2, -8, -12; x":         "(LR-S1-2, LR-S1-8, LR-S1-12; x",
		"LR-S1-2/-3":                   "LR-S1-2/LR-S1-3",
		"LR-S1-2 and -3a":              "LR-S1-2 and LR-S1-3a",
		"LR-S1-2, and\t-3":             "LR-S1-2, and\tLR-S1-3",
		"LR-S1-2a, -3.":                "LR-S1-2a, LR-S1-3.",
		"LR-S1-2, LR-S2-1, -4":         "LR-S1-2, LR-S2-1, LR-S2-4",
		"LR-S1-2 -8":                   "",
		"LR-S1-2, -8%":                 "",
		"LR-S1-2, -8.5":                "",
		"LR-S1-2, -2026-12":            "",
		"LR-S1-2, -8x_":                "",
		"LR-S1-2 And -8":               "",
		"XLR-S1-2, -8":                 "",
		"lr-s1-2, -8":                  "",
		"LR-S1-2," + specJoinNB + "-8": "",
		"no id, -8":                    "",
	} {
		if want == "" {
			want = in
		}
		if got := SpecJoinExpand(in); got != want {
			t.Errorf("%q written out: %q, want %q", in, got, want)
		}
	}
}

func TestSpecJoinIDs(t *testing.T) {
	for _, c := range []struct {
		text        string
		sure, loose string
	}{
		{"CAP-1", "CAP-1", "CAP-1"}, {"(CAP-1a)", "CAP-1a", "CAP-1a"}, {"x-CAP-1-y", "CAP-1", "CAP-1"},
		{"\u2192CAP-1\u2014", "CAP-1", "CAP-1"}, {specJoinNB + "CAP-1" + specJoinNB, "CAP-1", "CAP-1"},
		{"CAP-1" + specJoinE, "", "CAP-1"}, {specJoinE + "CAP-1", "", "CAP-1"}, {"CAP-1\xff", "", "CAP-1"},
		{"CAP-1ab", "", ""}, {"_CAP-1", "", ""}, {"CAP-1_", "", ""}, {"xCAP-1", "", ""}, {"cap-1", "", ""}, {"CAP-1A", "", ""},
		{"CAP-\uff11", "", ""},
	} {
		sure, loose := specJoinIDs(specJoinCapID, c.text, true), specJoinIDs(specJoinCapID, c.text, false)
		if strings.Join(sure, " ") != c.sure || strings.Join(loose, " ") != c.loose {
			t.Errorf("%q: sure %v loose %v", c.text, sure, loose)
		}
	}
	if got := specJoinIDs(specJoinReqID, "xLR-LR-1-2 LR-S1-3a", false); !reflect.DeepEqual(got, []string{"LR-1-2", "LR-S1-3a"}) {
		t.Errorf("an id inside a longer word: %v", got)
	}
}

func specJoinEntries(lines ...string) []SpecJoinEntry {
	return SpecJoinEntries(strings.Join(lines, "\n"))
}

func TestSpecJoinRequirements(t *testing.T) {
	one := "- (capability) CAP-1 realises LR-S1-1"
	cases := []struct {
		name     string
		declared []string
		lines    []string
		exit     int
		says     string
	}{
		{"mapped", nil, []string{one}, 0, "join (1) reads 1 locked requirement(s) from M (every"},
		{"mapped by an author's entry", nil, []string{"- (capability by pm) CAP-1 LR-S1-1"}, 0, "reads 1"},
		{"mapped in the short form", nil, []string{"- (capability) CAP-1 realises LR-S1-1, -2", "- (note) LR-S1-2"}, 0, "reads 2"},
		{"no capability", nil, []string{one, "- (note) LR-S1-2"}, 1, "FAIL: LR-S1-2 appears in the memlog"},
		{"no capability, on an untagged line", nil, []string{one, "LR-S1-2"}, 1, "LR-S1-2 appears"},
		{"mapped by an event alone", nil, []string{one, "- (event) LR-S1-2 -> CAP-2"}, 1, "LR-S1-2 appears"},
		{"an entry with no capability id", nil, []string{one, "- (capability) LR-S1-2"}, 1, "LR-S1-2 appears"},
		{"a longer id is another", nil, []string{one, "- (capability) CAP-2 LR-S1-10", "- (note) LR-S1-1a"}, 1, "LR-S1-1a appears"},
		{"a capability id against a letter outside ASCII", nil, []string{one, "- (capability) LR-S1-2 CAP-2" + specJoinE}, 1, "LR-S1-2 appears"},
		{"a capability id behind a dash", nil, []string{one, "- (capability) LR-S1-2\u2014CAP-2\u2014x"}, 0, "reads 2"},
		{"a requirement against a letter outside ASCII", nil, []string{one, "- (note) LR-S1-2" + specJoinE}, 1, "LR-S1-2 appears"},
		{"an entry that is no text", nil, []string{one, "- (capability) \xff CAP-2 LR-S1-2"}, 1, "LR-S1-2 appears"},
		{"a line that is no text hides none after it", nil, []string{one, "- (event) \xff", "- (note) LR-S1-9"}, 1, "LR-S1-9 appears"},
		{"disposed of", nil, []string{one, "- (disposition) LR-S1-2 NO-CAPABILITY it only reads the others"}, 0, "LR-S1-2 is dispositioned NO-CAPABILITY in M — it only"},
		{"disposed of by a decision", nil, []string{one, "- (decision by op) LR-S1-2\tNO-CAPABILITY\tso be it"}, 0, "dispositioned"},
		{"disposed of in a note", nil, []string{one, "- (note) LR-S1-2 NO-CAPABILITY so be it"}, 1, "LR-S1-2 appears"},
		{"no reason", nil, []string{one, "- (disposition) LR-S1-2 NO-CAPABILITY"}, 1, "LR-S1-2 appears"},
		{"a placeholder for a reason", nil, []string{one, "- (disposition) LR-S1-2 NO-CAPABILITY <reason>"}, 1, "LR-S1-2 appears"},
		{"small letters", nil, []string{one, "- (disposition) LR-S1-2 no-capability so be it"}, 1, "LR-S1-2 appears"},
		{"a wide blank before the token", nil, []string{one, "- (disposition) LR-S1-2" + specJoinNB + "NO-CAPABILITY so be it"}, 1, "LR-S1-2 appears"},
		{"the token for another id", nil, []string{one, "- (disposition) LR-S1-2 SUPERSEDED by LR-S1-3 NO-CAPABILITY so be it"}, 1, "LR-S1-2 appears"},
		{"the short form disposes of neither", nil, []string{one, "- (disposition) LR-S1-2, -3 NO-CAPABILITY so be it"}, 1, "LR-S1-3 appears"},
		{"no requirement", nil, []string{"- (capability) CAP-1"}, 2, "EXAMINED NOTHING — no LR-<...>"},
		{"a requirement beside a letter alone", nil, []string{"- (capability) CAP-1 LR-S1-1" + specJoinE}, 2, "EXAMINED NOTHING — no LR-<...>"},
		{"no capability entry", nil, []string{"- (note) CAP-1 LR-S1-1"}, 2, "EXAMINED NOTHING — M contains no '(capability)'"},
		{"an empty memlog", nil, nil, 2, "EXAMINED NOTHING"},
		{"declared", []string{"LR-S1-1"}, []string{one, "- (note) LR-S9-9 does not exist"}, 0, "reads 1 locked requirement(s) from L (declared"},
		{"declared, no capability", []string{"LR-S1-1", "LR-S1-2"}, []string{one, "- (note) LR-S1-2"}, 1, "LR-S1-2 appears"},
		{"declared, never journalled", []string{"LR-S1-1", "LR-S1-2"}, []string{one}, 0, "LR-S1-2 is declared in L but appears nowhere in M"},
		{"declared, none journalled", []string{"LR-S7-1"}, []string{one}, 2, "EXAMINED NOTHING — all 1 locked requirement(s)"},
	}
	for _, c := range cases {
		b := SpecJoinNewBook("", "")
		b.Requirements("M", specJoinEntries(c.lines...), "L", c.declared)
		specJoinSays(t, c.name, b, c.exit, c.says)
	}
}

func TestSpecJoinDeclared(t *testing.T) {
	cases := []struct {
		name   string
		blocks []string
		ids    string
		says   string
	}{
		{"three shapes", []string{"- **LR-S1-2 (x):** a\n- LR-S1-1: b\n* __LR-S1-3a__\n"}, "LR-S1-1 LR-S1-2 LR-S1-3a", ""},
		{"two blocks", []string{"- LR-S1-1", "- LR-S1-2"}, "LR-S1-1 LR-S1-2", ""},
		{"a mention is no declaration", []string{"- LR-S1-1: as LR-S1-9 was\nLR-S1-8\n"}, "LR-S1-1", ""},
		{"no block", nil, "", "EXAMINED NOTHING — L yielded no"},
		{"empty blocks", []string{"", "\n"}, "", "EXAMINED NOTHING — L yielded no"},
		{"nothing in it", []string{"- x\n"}, "", "EXAMINED NOTHING — the LOCKED_REQUIREMENTS block of L"},
		{"mentions alone", []string{"LR-S1-1\n"}, "", "DECLARES none"},
		{"small letters", []string{"- lr-s1-1\n"}, "", "EXAMINED NOTHING"},
		{"a wide blank after the marker", []string{"- LR-S1-1\n-" + specJoinNB + "LR-S1-2\n"}, "", "neither a space nor a tab"},
		{"no text", []string{"- LR-S1-1\n\xff\n"}, "", "not text"},
	}
	for _, c := range cases {
		ids, refusal := SpecJoinDeclared("L", c.blocks)
		if strings.Join(ids, " ") != c.ids || (refusal == "") != (c.says == "") || !strings.Contains(refusal, c.says) {
			t.Errorf("%s: %v %q", c.name, ids, refusal)
		}
	}
}

func TestSpecJoinPlan(t *testing.T) {
	caps := []string{"CAP-1"}
	cases := []struct {
		name, text string
		exit       int
		says, ids  string
	}{
		{"cited", "- FR-1 (CAP-1)\n", 0, "", "FR-1"},
		{"cited by a sprint's own", "- **NFR-S3-2 (CAP-1)**\n", 0, "", "NFR-S3-2"},
		{"cited apart from the entry", "- FR-1\n- CAP-1\n", 1, "FAIL: CAP-1 is defined in SPEC.md but no functional", "FR-1"},
		{"another capability", "- FR-1 CAP-1a CAP-11 xCAP-1\n", 1, "CAP-1 is defined", "FR-1"},
		{"small letters", "- fr-1 CAP-1\n", 2, "EXAMINED NOTHING", ""},
		{"none", "", 2, "EXAMINED NOTHING", ""},
		{"two ids on a line", "FR-1,FR-2 CAP-1\n", 0, "", "FR-1 FR-2"},
		{"behind a letter outside ASCII", specJoinE + "FR-1 CAP-1\n", 0, "", "FR-1"},
	}
	for _, c := range cases {
		b := SpecJoinNewBook("", "")
		frs := b.Plan("P", c.text, caps)
		specJoinSays(t, c.name, b, c.exit, c.says)
		var ids []string
		for id := range frs {
			ids = append(ids, id)
		}
		if got := strings.Join(specJoinSorted(ids), " "); got != c.ids {
			t.Errorf("%s: ids %q, want %q", c.name, got, c.ids)
		}
	}
}

func TestSpecJoinStory(t *testing.T) {
	cases := []struct {
		name, text string
		exit       int
		says       string
	}{
		{"both", "---\ncapabilities: [CAP-1, CAP-2]\nfrs: [FR-1, FR-2]\n", 0, ""},
		{"no list marks", "capabilities: CAP-1 CAP-2\nfrs: FR-1\tFR-2\n", 0, ""},
		{"quoted", "capabilities: [\"CAP-1\", 'CAP-2']\nfrs: ['FR-1']\n", 0, ""},
		{"an unknown capability", "capabilities: [CAP-1, CAP-9]\n", 1, "S/s.md cites 'CAP-9' and K defines no such"},
		{"an unknown one, quoted", "capabilities: [\"CAP-9\"]\n", 1, "cites 'CAP-9'"},
		{"a pattern", "capabilities: [CAP-.]\n", 1, "cites 'CAP-.'"},
		{"a letter outside ASCII on the id", "capabilities: [CAP-1" + specJoinE + "]\n", 1, "defines no such"},
		{"a wide blank before the second", "capabilities: [CAP-1," + specJoinNB + "CAP-2]\n", 1, "defines no such"},
		{"a carriage return on the last", "capabilities: CAP-1\r\n", 1, "defines no such"},
		{"the first of two fields", "capabilities: [CAP-1]\ncapabilities: [CAP-9]\n", 0, ""},
		{"no field", "frs: [FR-1]\n", 1, "no 'capabilities:' frontmatter field at all"},
		{"a field in capitals", "Capabilities: [CAP-1]\n", 1, "field at all"},
		{"an indented field", " capabilities: [CAP-1]\n", 1, "field at all"},
		{"an empty story", "", 1, "field at all"},
		{"empty", "capabilities: []\n", 1, "The field IS present"},
		{"empty, a blank in it", "capabilities: [ ]\n", 1, "The field IS present"},
		{"empty with a reason", "capabilities: []\ncapabilities_rationale: infra\n", 0, "s.md declares no capability, with a rationale: infra"},
		{"empty with an empty reason", "capabilities: []\ncapabilities_rationale: \"\"\n", 1, "The field IS present"},
		{"no id in it", "capabilities: [cap-1]\n", 1, "names no CAP-<n> id"},
		{"no id in it, with a reason", "capabilities: none\ncapabilities_rationale: infra\n", 0, "with a rationale"},
		{"an unknown requirement", "capabilities: [CAP-1]\nfrs: [FR-1, FR-9]\n", 1, "cites 'FR-9' in 'frs:'"},
		{"a requirement in small letters", "capabilities: [CAP-1]\nfrs: [fr-1]\n", 1, "cites 'fr-1'"},
		{"two requirements run together", "capabilities: [CAP-1]\nfrs: [FR-1][FR-2]\n", 1, "cites 'FR-1FR-2'"},
		{"no requirement named", "capabilities: [CAP-1]\nfrs: []\n", 0, "s.md carries no 'frs:' ids"},
	}
	for _, c := range cases {
		b := SpecJoinNewBook("", "")
		b.Story("S/s.md", c.text, "K", "P", []string{"CAP-1", "CAP-2"}, map[string]bool{"FR-1": true, "FR-2": true})
		specJoinSays(t, c.name, b, c.exit, c.says)
	}
}

func TestSpecJoinSpine(t *testing.T) {
	bound := "- **Binds:** CAP-1\n"
	cases := []struct {
		name, text string
		exit       int
		says       string
	}{
		{"both bound", "- **Binds:** CAP-1, CAP-2\n", 0, ""},
		{"one not bound", bound, 1, "CAP-2 is defined in SPEC.md but no architecture decision in A"},
		{"a longer id", "- **Binds:** CAP-1, CAP-2a\n", 1, "CAP-2 is defined"},
		{"a wrapped item", bound + "  CAP-2\n", 0, ""},
		{"a deeper list", "- **Binds:**\n  - CAP-1\n  - CAP-2\n", 0, ""},
		{"a list no deeper", bound + "- CAP-2\n", 1, "CAP-2 is defined"},
		{"past a blank line", bound + "\nCAP-2\n", 1, "CAP-2 is defined"},
		{"past a line of one wide blank", bound + specJoinNB + "\nCAP-2\n", 2, "line 2 of A"},
		{"a list behind a wide blank", bound + specJoinNB + "- CAP-2\n", 2, "line 2 of A"},
		{"past a heading", bound + "# CAP-2\n", 1, "CAP-2 is defined"},
		{"past a quotation", bound + "  > CAP-2\n", 1, "CAP-2 is defined"},
		{"past a table row", bound + "  | CAP-2 |\n", 1, "CAP-2 is defined"},
		{"past a rule", bound + "  ---\n  CAP-2\n", 1, "CAP-2 is defined"},
		{"no item", "CAP-1 CAP-2\n", 2, "EXAMINED NOTHING — A contains no '- **Binds:**'"},
		{"an empty spine", "", 2, "EXAMINED NOTHING"},
		{"small letters", "- **binds:** CAP-1, CAP-2\n", 2, "EXAMINED NOTHING"},
		{"a wide blank after the marker", bound + "-" + specJoinNB + "**Binds:** CAP-2\n", 2, "line 2 of A"},
		{"in a fence", bound + "```\n- **Binds:** CAP-2\n```\n", 1, "CAP-2 is defined"},
		{"in a fence the other mark ends", bound + "~~~\nx\n```\n- **Binds:** CAP-2\n", 0, ""},
		{"a list behind a wide blank, before any item", specJoinNB + "- x\n- **Binds:** CAP-1, CAP-2\n", 0, ""},
		{"a fence behind a wide blank, before any item", specJoinNB + "```\n- **Binds:** CAP-1, CAP-2\n", 2, "line 1 of A"},
		{"in a comment", "<!--\n- **Binds:** CAP-1, CAP-2\n-->\n", 0, ""},
		{"all", "- **Binds:** all\n", 0, "declares '**Binds:** all'"},
		{"all, in capitals with a stop", "- **Binds:** ALL .\n", 0, "declares '**Binds:** all'"},
		{"all and more", "- **Binds:** all of it\n", 1, "CAP-1 is defined"},
		{"all on the next line", "- **Binds:**\n  all\n", 1, "CAP-1 is defined"},
		{"all before a wide blank", "- **Binds:** all" + specJoinNB + "\n", 1, "CAP-1 is defined"},
		{"all in a fence", bound + "```\n- **Binds:** all\n```\n", 1, "CAP-2 is defined"},
		{"a marker folded in", bound + "  see **No-AD:** CAP-2\n", 1, "AFTER a second '**<Key>:**' marker"},
		{"a marker folded in, no id after it", "- **Binds:** CAP-1, CAP-2 **Rule:** x\n", 0, ""},
		{"disposed of", bound + "- **No-AD:** CAP-2 \u2014 REASON: it extends\n", 0, "CAP-2 is dispositioned No-AD in A \u2014 it extends"},
		{"disposed of over two lines", bound + "- **No-AD:** CAP-2\n  REASON: it\n  extends\n", 0, "it extends"},
		{"no reason given", bound + "- **No-AD:** CAP-2\n", 1, "no 'REASON:' at all"},
		{"a placeholder for a reason", bound + "- **No-AD:** CAP-2 REASON: <why>\n", 1, "'REASON:' has no text"},
		{"a placeholder before a wide blank", bound + "- **No-AD:** CAP-2 REASON: TBD" + specJoinNB + "\n", 1, "'REASON:' has no text"},
		{"the fields the other way", bound + "- **No-AD:** REASON: CAP-2 extends\n", 1, "names no capability before"},
		{"words among the ids", bound + "- **No-AD:** CAP-2 (unlike CAP-1) REASON: it extends\n", 1, "not an id list"},
		{"a reason naming another", bound + "- **No-AD:** CAP-2 REASON: unlike CAP-1\n", 0, "dispositioned No-AD"},
		{"an id against a letter outside ASCII", bound + "- **No-AD:** CAP-2" + specJoinE + " REASON: it extends\n", 1, "CAP-2 is defined"},
		{"disposed of and undefined", bound + "- **No-AD:** CAP-2, CAP-9 REASON: it extends\n", 1, "disposition for 'CAP-9', which K does not define"},
		{"disposed of and bound", "- **Binds:** CAP-1, CAP-2\n- **No-AD:** CAP-2 REASON: it extends\n", 1, "AND an architecture decision that binds it"},
		{"disposed of under all", "- **Binds:** all\n- **No-AD:** CAP-2 REASON: it extends\n", 1, "AND an architecture decision"},
		{"disposed of beside a letter and bound", "- **Binds:** CAP-1, CAP-2\n- **No-AD:** CAP-1" + specJoinE + ", CAP-2 REASON: it extends\n", 1, "disposition for 'CAP-1' AND"},
	}
	for _, c := range cases {
		b := SpecJoinNewBook("", "")
		b.Spine("A", c.text, "K", []string{"CAP-1", "CAP-2"})
		specJoinSays(t, c.name, b, c.exit, c.says)
	}
}

func TestSpecJoinLintAndTrace(t *testing.T) {
	for _, c := range []struct {
		name, text string
		exit       int
		says       string
	}{
		{"clean", `{"total_findings": 0, "findings": []}`, 0, ""},
		{"low", "{\"total_findings\": 1,\n\"severity\": \"low\"}", 0, "reported 1 low-severity finding(s) in J"},
		{"high", "{\"total_findings\": 2,\n\"severity\": \"high\",\n  \"detail\": \"d\"}", 1, "reported 1 high-severity finding(s) in the architecture spine (2 total, J)"},
		{"high, then low on its line", `{"total_findings": 2, "a": [{"severity": "high"}, {"severity": "low"}]}`, 1, "high-severity"},
		{"high under a total of none", `{"total_findings": 0, "severity": "high"}`, 1, "high-severity"},
		{"capitals", `{"total_findings": 1, "severity": "HIGH"}`, 2, "neither high nor low (found 'HIGH')"},
		{"findings with no severity", `{"total_findings": 1}`, 2, "neither high nor low (found none)"},
		{"a severity that is no text", `{"total_findings": 2, "severity": "low", "severity": null}`, 2, "neither high nor low"},
		{"no envelope", "x", 2, "not a lint_spine.py envelope"},
		{"empty", "", 2, "not a lint_spine.py envelope"},
	} {
		b := SpecJoinNewBook("", "")
		b.Lint("J", c.text)
		specJoinSays(t, "lint, "+c.name, b, c.exit, c.says)
	}
	b := SpecJoinNewBook("", "")
	b.Lint("J", "{\"total_findings\": 1,\n\"severity\": \"high\",\n  \"line\": 7,\n  \"detail\": \"d\"}")
	if got := specJoinTexts(b); !strings.HasSuffix(got, "\n    \"detail\": \"d\"}") || strings.Contains(got, "\"line\"") {
		t.Errorf("a high finding is shown by its category and detail alone:\n%s", got)
	}
	for _, c := range []struct {
		name, text string
		exit       int
		says       string
	}{
		{"pass", `{"gate_status": "PASS", "p1_status": "FAIL"}`, 0, ""},
		{"fail", `{"gate_status": "FAIL"}`, 1, "gate decision in J is FAIL"},
		{"concerns", `{"gate_status": "CONCERNS", "p1_status": "FAIL"}`, 0, "gate_status is CONCERNS"},
		{"waived", `{"gate_status": "WAIVED"}`, 0, "gate_status is WAIVED"},
		{"small letters", `{"gate_status": "pass"}`, 2, "found 'pass'"},
		{"not evaluated", `{"gate_status": "NOT_EVALUATED"}`, 2, "found 'NOT_EVALUATED'"},
		{"no key", `{"overall_status": "PASS"}`, 2, "found '<none>'"},
		{"empty", "", 2, "found '<none>'"},
		{"no text", `{"gate_status": null}`, 2, "found '<none>'"},
		{"a pass, then a fail", "{\"gate_status\": \"PASS\",\n\"gate_status\": \"FAIL\"}", 1, "is FAIL"},
		{"two that differ", "{\"gate_status\": \"PASS\",\n\"gate_status\": \"WAIVED\"}", 2, "found 'PASS, WAIVED'"},
	} {
		b := SpecJoinNewBook("", "")
		b.Trace("J", c.text)
		specJoinSays(t, "trace, "+c.name, b, c.exit, c.says)
	}
}

// Every key a finding can be excused by, spelled as a baseline on file holds it.
func TestSpecJoinBaselineKeys(t *testing.T) {
	caps := []string{"CAP-1", "CAP-2"}
	spine := func(text string) func(*SpecJoinBook) {
		return func(b *SpecJoinBook) { b.Spine("a/SPINE.md", text, "K", caps) }
	}
	story := func(text string) func(*SpecJoinBook) {
		return func(b *SpecJoinBook) {
			b.Story("a/s.md", text, "K", "P", caps, map[string]bool{"FR-1": true})
		}
	}
	both := "- **Binds:** CAP-1, CAP-2\n"
	for key, run := range map[string]func(*SpecJoinBook){
		"lr:LR-S1-2": func(b *SpecJoinBook) {
			b.Requirements("M", specJoinEntries("- (capability) CAP-1 LR-S1-1", "- (note) LR-S1-2"), "", nil)
		},
		"fr:CAP-2":             func(b *SpecJoinBook) { b.Plan("P", "FR-1 CAP-1\n", caps) },
		"ad:CAP-2":             spine("- **Binds:** CAP-1\n"),
		"no-ad:CAP-9":          spine(both + "- **No-AD:** CAP-9 REASON: it extends\n"),
		"no-ad-form:SPINE.md":  spine(both + "- **No-AD:** CAP-2\n"),
		"no-ad-stale:CAP-2":    spine(both + "- **No-AD:** CAP-2 REASON: it extends\n"),
		"story:s.md":           story("capabilities: []\nfrs: [FR-1]\n"),
		"story-cap:s.md:CAP-9": story("capabilities: [CAP-9]\nfrs: [FR-1]\n"),
		"story-fr:s.md:FR-9":   story("capabilities: [CAP-1]\nfrs: [FR-9]\n"),
	} {
		for _, c := range []struct {
			name, base string
			fails      bool
			stale      bool
		}{
			{"none", "", true, false},
			{"the key", key + "\n", false, false},
			{"the key with blanks and a comment", "# why\n\n \t" + key + " # until s9\r\n", false, false},
			{"the key in a comment", "#" + key + "\n", true, false},
			{"a longer key", key + "x\n", true, true},
			{"a shorter key", key[:len(key)-1] + "\n", true, true},
			{"a wide blank on the key", key + specJoinNB + "\n", true, true},
			{"the key and one that is fixed", key + "\nlr:LR-S7-7\n", true, true},
		} {
			b := SpecJoinNewBook("B", c.base)
			run(b)
			b.Close()
			got := specJoinTexts(b)
			if b.Refused || b.Failed != c.fails || strings.Contains(got, "did NOT reproduce this run") != c.stale {
				t.Errorf("%s, %s: failed %v refused %v\n%s", key, c.name, b.Failed, b.Refused, got)
			}
			if !c.fails && !strings.Contains(got, "  BASELINED  "+key+" — pre-existing, suppressed by B") {
				t.Errorf("%s, %s: not said to be baselined\n%s", key, c.name, got)
			}
		}
	}
}

func TestSpecJoinParse(t *testing.T) {
	a, problem := SpecJoinParse([]string{"--spec", "d", "--prd", "p", "--story", "a", "--story", "b", "--spine", "x", "--spine", "s", "--spine-lint", "l", "--trace-verdict", "t", "--baseline", "b", "--locked-requirements", "r"})
	want := SpecJoinArgs{Spec: "d", PRD: "p", Stories: []string{"a", "b"}, Spine: "s", Lint: "l", Trace: "t", Baseline: "b", Locked: "r"}
	if problem != "" || !reflect.DeepEqual(a, want) {
		t.Errorf("%+v %q", a, problem)
	}
	for _, c := range []struct {
		args []string
		says string
	}{
		{[]string{"-h"}, "usage"}, {[]string{"--help"}, "usage"}, {[]string{"--spec"}, "usage"}, {[]string{"--spec", "d", "--story"}, "usage"},
		{[]string{"d"}, "unexpected argument 'd'"}, {[]string{"--Spec", "d"}, "unexpected argument"}, {[]string{"--spec=d"}, "unexpected argument"},
		{[]string{"--locked-requirements", ""}, "given an EMPTY value"}, {[]string{"--spine", ""}, "--spine was given an EMPTY value"},
		{[]string{"--story", ""}, "--story was given an EMPTY value"}, {[]string{""}, "unexpected argument ''"},
	} {
		if _, problem := SpecJoinParse(c.args); !strings.Contains(problem, c.says) {
			t.Errorf("%q: %q", c.args, problem)
		}
	}
}

func TestSpecJoinShown(t *testing.T) {
	if got := specJoinCapSorted([]string{"CAP-10", "CAP-01a", "CAP-2", "CAP-1", "CAP-2"}); !reflect.DeepEqual(got, []string{"CAP-1", "CAP-01a", "CAP-2", "CAP-10"}) {
		t.Errorf("capabilities in order: %v", got)
	}
	if got := specJoinWideLine("K", 0); !strings.Contains(got, "a line of K") {
		t.Errorf("a line with no number: %q", got)
	}
	// Five lines that offend are shown, each cut to its first 140 characters.
	var text string
	for i := 1; i < 8; i++ {
		text += "- **CAP-" + strconv.Itoa(i) + " and CAP-9** " + strings.Repeat("\u00e9", 200) + "\n"
	}
	_, refusal := SpecJoinCaps("K", text)
	lines := strings.Split(refusal, "\n")
	if len(lines) != 6 {
		t.Fatalf("%d lines\n%s", len(lines), refusal)
	}
	for _, l := range lines[1:] {
		if n := len([]rune(l)); n != 140 {
			t.Errorf("%d characters: %q", n, l)
		}
	}
}
