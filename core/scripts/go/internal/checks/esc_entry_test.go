package checks

import (
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

const escTestStatus = "**S" + "tatus:** "

// escTestParse reads a written file as the resolution rule's entries.
func escTestParse(t *testing.T, text string, archived bool) []escEntry {
	t.Helper()
	_, entries, err := escParse("the file", []byte(text), archived)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return entries
}

func TestEscEntryFields(t *testing.T) {
	cases := []struct {
		name string
		body string
		want escEntry
	}{
		{"the last status that opens a line wins", escTestStatus + "HARD_BLOCK\ntext\n" + escTestStatus + "RESOLVED", escEntry{Status: "RESOLVED"}},
		{"a status behind a list dash is no field", "- " + escTestStatus + "RESOLVED", escEntry{}},
		{"a status mid-line is no field", "now " + escTestStatus + "RESOLVED", escEntry{}},
		{"a label with no token changes nothing", escTestStatus + "RESOLVED\n" + escTestStatus + "(see below)", escEntry{Status: "RESOLVED"}},
		{"the token is the first run of capitals after the label", escTestStatus + "now RESOLVED_LATER, was HARD_BLOCK", escEntry{Status: "RESOLVED_LATER"}},
		{"the small-letter label", "**s" + "tatus:** OVERRIDDEN", escEntry{Status: "OVERRIDDEN"}},
		{"authorization, bold: the value is what follows the first colon", "**Operator authorization:** a | \"b\"", escEntry{Auth: "** a | \"b\""}},
		{"authorization, plain, behind a quote mark", "> Operator authorization:   x", escEntry{Auth: "x"}},
		{"authorization, underscore, behind a dash", "- operator_authorization: x", escEntry{Auth: "x"}},
		{"authorization in capitals", "OPERATOR AUTHORIZATION: x", escEntry{Auth: "x"}},
		{"the label in prose is no field", "No Operator authorization: x is needed", escEntry{}},
		{"an empty value leaves the next line to give it", "Operator authorization:\nOperator authorization: second", escEntry{Auth: "second"}},
		{"the first value wins", "Operator authorization: first\nOperator authorization: second", escEntry{Auth: "first"}},
		{"timed decision", escTimedLabel + " DP-50-12 text", escEntry{Timed: "DP-50-12"}},
		{"timed decision behind a dash is no field", "- " + escTimedLabel + " DP-50-12", escEntry{}},
		{"the first decision/question", "**Decision/Question:** LR-S50-3 (x)\tb\n**Decision/Question:** other", escEntry{Question: "LR-S50-3 (x) b"}},
		{"a suppression field anywhere in the record", "text **Suppresses:** Check 4", escEntry{Holds: true}},
	}
	for _, c := range cases {
		got := escTestParse(t, "## S50 heading \n"+c.body+"\n", false)
		if len(got) != 1 {
			t.Fatalf("%s: %d entries", c.name, len(got))
		}
		c.want.Header, c.want.Key, c.want.Line = "## S50 heading ", "S50 heading", 1
		if !reflect.DeepEqual(got[0], c.want) {
			t.Errorf("%s:\n got %+v\nwant %+v", c.name, got[0], c.want)
		}
	}
}

func TestEscEntriesRefuseWhatTheTwoRulesReadApart(t *testing.T) {
	for name, body := range map[string]string{
		"a wide blank before the label":      "\u00a0**Operator authorization:** x",
		"a wide blank after the label":       "Operator authorization:\u3000x",
		"a dotted capital in the label":      "Operator author\u0130zation: x",
		"a wide blank in a decision line":    "**Decision/Question:**\u2003LR-S50-3 (lead interpretation) -- confirm",
		"a dotted capital in decision label": "Dec\u0130sion/Question: x",
	} {
		doc, err := record.SuppressEntriesParse([]byte("## S50 heading\n" + body + "\n"))
		if err != nil {
			// The entry reader already refuses the document: nothing is left to tell apart here.
			continue
		}
		if _, err := escEntries(doc, false); err == nil {
			t.Errorf("%s: read without a refusal", name)
		}
	}
	// Quiet twins: the same characters where they decide nothing.
	for name, body := range map[string]string{
		"a wide blank inside the value":  "**Operator authorization:** x\u2003y",
		"a dotted capital in the value":  "**Operator authorization:** \u0130x",
		"a long s in the label is prose": "Operator authorization: x\nOperator authori\u017fation: y",
	} {
		doc, err := record.SuppressEntriesParse([]byte("## S50 heading\n" + body + "\n"))
		if err != nil {
			t.Errorf("%s: the reader refused: %v", name, err)
			continue
		}
		if _, err := escEntries(doc, false); err != nil {
			t.Errorf("%s: refused: %v", name, err)
		}
	}
}

func TestEscNamesSprint(t *testing.T) {
	for header, want := range map[string]bool{
		"## S50 x": true, "## s50 x": true, "## x S50": true, "## [S50] x": true, "## S50-2 x": true,
		"## S500 x": false, "## S5 x": false, "## 50 x": false, "## story-2.2 x": false, "## XS50": true, "## S 50": false,
	} {
		if got := escNamesSprint(header, "50"); got != want {
			t.Errorf("%q names sprint 50: got %v, want %v", header, got, want)
		}
	}
	for arg, want := range map[string]string{"50": "50", "S50": "50", "s50": "50", "x": "", "": ""} {
		if got := escSprintNumber(arg); got != want {
			t.Errorf("sprint number of %q: got %q, want %q", arg, got, want)
		}
	}
}

func TestEscScope(t *testing.T) {
	auth := "**Operator authorization:** " + escTestQuote
	file := func(statuses ...string) string {
		var b strings.Builder
		for i, s := range statuses {
			b.WriteString(escTestEntry("## "+[]string{"S50", "s50", "S500", "story"}[i%4]+" entry "+s, s, auth))
		}
		return b.String()
	}
	statuses := []string{"RESOLVED", "RESOLVED", "RESOLVED", "RESOLVED", "OVERRIDDEN", "SUPPRESSED", "DECIDED_AUTONOMOUSLY", "HARD_BLOCK"}
	pending := escTestParse(t, file(statuses...), false)
	archive := escTestParse(t, escTestEntry("## S50 archived resolved", "RESOLVED", auth)+
		escTestEntry("## S50 archived waiver", "SUPPRESSED", auth)+
		escTestEntry("## S49 archived old waiver", "SUPPRESSED", auth), true)
	all := append(append([]escEntry{}, pending...), archive...)
	headers := func(recs []escRecord) string {
		var out []string
		for _, r := range recs {
			out = append(out, strings.TrimPrefix(r.Header, "## ")+"="+r.Status)
		}
		return strings.Join(out, "; ")
	}

	// At the gate: this sprint's headings only; the archive gives its suppressions only.
	got := headers(escScope(all, "50", false, nil, nil))
	want := "S50 entry RESOLVED=RESOLVED; s50 entry RESOLVED=RESOLVED; S50 entry OVERRIDDEN=OVERRIDDEN; s50 entry SUPPRESSED=SUPPRESSED; S50 archived waiver=SUPPRESSED"
	if got != want {
		t.Errorf("gate scope:\n got %s\nwant %s", got, want)
	}
	// In force: an entry of another sprint, one with no sprint token, and one whose own status reads otherwise
	// are all in scope, as suppressions; the key of one side selects nothing on the other.
	got = headers(escScope(all, "50", false,
		map[string]bool{"story entry RESOLVED": true, "S50 archived resolved": true},
		map[string]bool{"S49 archived old waiver": true, "S500 entry RESOLVED": true}))
	want = "S50 entry RESOLVED=RESOLVED; s50 entry RESOLVED=RESOLVED; story entry RESOLVED=SUPPRESSED; S50 entry OVERRIDDEN=OVERRIDDEN; s50 entry SUPPRESSED=SUPPRESSED; S50 archived waiver=SUPPRESSED; S49 archived old waiver=SUPPRESSED"
	if got != want {
		t.Errorf("gate scope with keys in force:\n got %s\nwant %s", got, want)
	}
	// Asked for the file: every RESOLVED and OVERRIDDEN entry, whatever sprint; no suppression, no key.
	got = headers(escScope(pending, "", true, map[string]bool{"s50 entry SUPPRESSED": true}, nil))
	want = "S50 entry RESOLVED=RESOLVED; s50 entry RESOLVED=RESOLVED; S500 entry RESOLVED=RESOLVED; story entry RESOLVED=RESOLVED; S50 entry OVERRIDDEN=OVERRIDDEN"
	if got != want {
		t.Errorf("file scope:\n got %s\nwant %s", got, want)
	}
}

func TestEscScopeRecord(t *testing.T) {
	entries := escTestParse(t, "## S50\ttabbed\n"+escTestStatus+"RESOLVED\n"+escTimedLabel+" DP-50-1\nOperator authorization: x\n"+
		"## S50 timed only\n"+escTestStatus+"RESOLVED\n"+escTimedLabel+" DP-50-2\n", false)
	recs := escScope(entries, "50", false, nil, nil)
	if len(recs) != 2 {
		t.Fatalf("%d records", len(recs))
	}
	if recs[0].Header != "## S50 tabbed" || recs[0].Timed != "" || recs[0].Auth != "x" || recs[0].Line != 1 {
		t.Errorf("an entry with both forms is judged by its citation alone, its tab a space: %+v", recs[0])
	}
	if recs[1].Timed != "DP-50-2" || recs[1].Line != 5 {
		t.Errorf("a timed entry keeps its decision: %+v", recs[1])
	}
	rows := escAutonomousOf(escTestParse(t, escTestEntry("## S50 mine", "DECIDED_AUTONOMOUSLY", escTimedLabel+" DP-50-9", "**Operator authorization:** x")+
		escTestEntry("## S49 old", "DECIDED_AUTONOMOUSLY")+escTestEntry("## S50 hard", "HARD_BLOCK"), false), "50")
	if len(rows) != 1 || rows[0].Header != "## S50 mine" || rows[0].Timed != "DP-50-9" {
		t.Errorf("the sprint's own-call entries: %+v", rows)
	}
}

func TestEscShaped(t *testing.T) {
	for auth, want := range map[string]bool{
		`2026-01-01T00:00:00Z | "twelve chars"`:          true,
		`"twelve chars"`:                                 true,
		`"eleven char"`:                                  false,
		`"   eleven char   "`:                            false,
		"\"eleven\u00a0\u00a0\u00a0char\"":               false,
		"\"eleven char\u3000\u3000\"":                    false,
		`"short" then "a much longer second segment"`:    true,
		`"a much longer first segment" then "short"`:     true,
		`text "a" between two "b" quotes and more words`: false,
		`"unterminated quote that runs to the line end`:  true,
		`no quote at all | but a long remainder here`:    true,
		`no quote and no bar at all in this line`:        true,
		`| short`:                             false,
		"\"ten chars \U0001F600\"":            true,
		"\"eight ch \U0001F600\"":             false,
		``:                                    false,
		`""`:                                  false,
		`"            "`:                      false,
		`"yes" "ok" "no" "go" "do it" "fine"`: false,
		"\"\t\tgo ahead\t\t\"":                false,
		`2026-01-01T00:00:00Z | go ahead and do the work`: true,
	} {
		if got := escShaped(auth); got != want {
			q, n := escQuote(auth)
			t.Errorf("%q: shaped %v, want %v (quote %q, %d)", auth, got, want, q, n)
		}
	}
	if steer.CiteFloor != 12 {
		t.Errorf("the floor moved to %d: the cases above are written for 12", steer.CiteFloor)
	}
}

func TestEscInterpretation(t *testing.T) {
	cases := []struct{ question, id, disposition string }{
		{"LR-S50-3 (lead interpretation) -- confirm, keep it", "LR-S50-3", "confirm, keep it"},
		{"LR-S50-3 (lead interpretation) -- descope -- later", "LR-S50-3", "descope -- later"},
		{"LR-S50-3 (lead interpretation)", "LR-S50-3", ""},
		{"LR-S50-3 (lead interpretation) no dashes", "LR-S50-3", ""},
		{"LR-S50-3 text (lead interpretation) -- confirm", "", ""},
		{"LR-S50 (lead interpretation) -- confirm", "", ""},
		{"LR-S-3 (lead interpretation) -- confirm", "", ""},
		{"LR-S50- (lead interpretation) -- confirm", "", ""},
		{"LR-S50-3-4 (lead interpretation) -- confirm", "", ""},
		{"LR-S5a-3 (lead interpretation) -- confirm", "", ""},
		{"x LR-S50-3 (lead interpretation) -- confirm", "", ""},
		{"LR-S50-3\t(lead interpretation) -- confirm", "", ""},
		{"lr-s50-3 (lead interpretation) -- confirm", "", ""},
		{"", "", ""},
	}
	for _, c := range cases {
		if id, d := escInterpretation(c.question); id != c.id || d != c.disposition {
			t.Errorf("%q: got %q, %q; want %q, %q", c.question, id, d, c.id, c.disposition)
		}
	}
	if got := escDispositionWords("confirmed"); !reflect.DeepEqual(got, []string{"Confirm"}) {
		t.Errorf("confirm: %v", got)
	}
	if got := escDispositionWords("descope, strike it"); !reflect.DeepEqual(got, []string{"Strike", "Reword"}) {
		t.Errorf("descope: %v", got)
	}
	for _, d := range []string{"", "Confirm", " confirm", "neither"} {
		if got := escDispositionWords(d); got != nil {
			t.Errorf("%q: %v, want none", d, got)
		}
	}
}

func TestEscOptionBody(t *testing.T) {
	const id = "LR-S50-3"
	confirm, descope := []string{"Confirm"}, []string{"Strike", "Reword"}
	cases := []struct {
		quote string
		words []string
		want  bool
	}{
		{"Confirm LR-S50-3", confirm, true},
		{"Confirm LR-S50-3 (Recommended)", confirm, true},
		{"  Confirm \t LR-S50-3  ", confirm, true},
		{"Confirm\u00a0LR-S50-3", confirm, true},
		{"confirm LR-S50-3", confirm, false},
		{"Confirm lr-s50-3", confirm, false},
		{"CONFIRM LR-S50-3", confirm, false},
		{"Confirm LR-S50-3 (recommended)", confirm, false},
		{"Confirm LR-S50-3 please", confirm, false},
		{"yes, Confirm LR-S50-3", confirm, false},
		{"Confirm LR-S50-4", confirm, false},
		{"Confirm LR-S50-33", confirm, false},
		{"ConfirmLR-S50-3", confirm, false},
		{"Con firm LR-S50-3", confirm, false},
		{"Strike LR-S50-3", confirm, false},
		{"Strike LR-S50-3", descope, true},
		{"Reword LR-S50-3 (Recommended)", descope, true},
		{"Confirm LR-S50-3", descope, false},
		{"Stri\u212ae LR-S50-3", descope, false},
		{"Strike LR-S50-3 (Recommended) (Recommended)", descope, false},
	}
	for _, c := range cases {
		if got := escOptionBody(c.quote, id, c.words); got != c.want {
			t.Errorf("%q against %v: got %v, want %v", c.quote, c.words, got, c.want)
		}
	}
	if !escReplyChooses([]string{"something", "Reword LR-S50-3 (Recommended)"}, id, descope) {
		t.Error("a reply line that is exactly an option is not taken")
	}
	for _, reply := range [][]string{nil, {"Reword LR-S50-3 now"}, {"reword LR-S50-3"}, {" Reword LR-S50-3"}, {"Confirm LR-S50-3"}} {
		if escReplyChooses(reply, id, descope) {
			t.Errorf("reply %q is taken as a descope option", reply)
		}
	}
}
