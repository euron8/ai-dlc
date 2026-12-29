package record

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const (
	decRulingTestHeader = "Deploy window"
	decRulingTestText   = "Use the short one.\nAlways."
	decRulingTestHead   = "## 2030-01-02T03:04:05Z -- UserPromptSubmit"
)

// decRulingSeed is a tree with one sound row; a case changes one thing in it.
type decRulingSeed struct {
	record, answers, requests string
	decisions                 []string
	view                      string // the sprint view; "" for none
}

// decRulingRow1 is a sound row citing a source.
func decRulingRow1(source string) string {
	return "### SR-1\n- match: " + decRulingTestHeader + "\n- ruling: " + strings.ReplaceAll(decRulingTestText, "\n", "\n  ") +
		"\n- source: " + source + "\n- scope: both\n- status: active\n- expires: S7\n"
}

func decRulingAnswerSeed(g *decRulingGrammar) *decRulingSeed {
	return &decRulingSeed{
		record: "# Rulings\n\n" + decRulingRow1(g.Answers+":3"),
		answers: "# Answers\n\n## 2030-01-02T03:04:05Z -- AskUserQuestion\n\n" +
			"- Question (lead-authored, NOT covered by the hash): " + g.needle(decRulingTestHeader) + "pipeline-family; expires=S7\n" +
			"- SHA256: " + decRulingSHA(decRulingTestText) + "\n\n## 2030-01-02T03:04:06Z -- AskUserQuestion\n\n- SHA256: other\n",
		view: viewText(7, "in_progress"),
	}
}

func decRulingRequestSeed(g *decRulingGrammar) *decRulingSeed {
	return &decRulingSeed{
		record: "# Rulings\n\n" + decRulingRow1(g.Requests+":"+decRulingTestHead),
		requests: "# Requests\n\n" + decRulingTestHead + "\n\n- Pending decision: DP-7-1\n- SHA256: " + decRulingSHA(decRulingTestText) +
			"\n\n## later\n\n- SHA256: other\n",
		decisions: []string{"", "## E1\n**Decision/Question:** " + g.needle(decRulingTestHeader) + "update-family\n**Veto window:** closed, DP-7-1\n"},
		view:      viewText(7, "in_progress"),
	}
}

// decRulingSwap replaces a part that must be there exactly once.
func decRulingSwap(t *testing.T, s *string, old, with string) {
	t.Helper()
	if strings.Count(*s, old) != 1 {
		t.Fatalf("the seed holds %q %d times, want once", old, strings.Count(*s, old))
	}
	*s = strings.Replace(*s, old, with, 1)
}

func decRulingWorld(t *testing.T, g *decRulingGrammar, s *decRulingSeed, opts ...basetest.Option) *tw {
	t.Helper()
	x := newWorld(t, opts...)
	rel, ok := base.InLayout(x.w.Layout, decRulingSchemaDist)
	if !ok {
		t.Fatal("the layout places no schema")
	}
	x.put(rel, string(decRulingSchema(t)))
	put := func(rel, content string) {
		if content != "" {
			x.put(rel, content)
		}
	}
	put(g.Record, s.record)
	put(g.Answers, s.answers)
	put(g.Requests, s.requests)
	for i, d := range s.decisions {
		put(g.Decisions[i], d)
	}
	put(implView, s.view)
	return x
}

func decRulingTexts(fs []base.Finding) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Text)
	}
	return out
}

// Each cause beside its nearest sound row. want is the findings of a malformed record; without any, exit is
// lookup's. check must agree with lookup on every one, in both layouts.
func TestDecRulingTable(t *testing.T) {
	g := decRulingReal(t)
	noSprint := "status: in_progress\n" // a view with no sprint key: the current sprint cannot be read
	type seed = decRulingSeed
	rec := func(old, with string) func(*testing.T, *seed) {
		return func(t *testing.T, s *seed) { t.Helper(); decRulingSwap(t, &s.record, old, with) }
	}
	ans := func(old, with string) func(*testing.T, *seed) {
		return func(t *testing.T, s *seed) { t.Helper(); decRulingSwap(t, &s.answers, old, with) }
	}
	req := func(old, with string) func(*testing.T, *seed) {
		return func(t *testing.T, s *seed) { t.Helper(); decRulingSwap(t, &s.requests, old, with) }
	}
	dec := func(old, with string) func(*testing.T, *seed) {
		return func(t *testing.T, s *seed) { t.Helper(); decRulingSwap(t, &s.decisions[1], old, with) }
	}
	both := func(fs ...func(*testing.T, *seed)) func(*testing.T, *seed) {
		return func(t *testing.T, s *seed) {
			t.Helper()
			for _, f := range fs {
				f(t, s)
			}
		}
	}
	sha := decRulingSHA(decRulingTestText)
	badHash := "SR-1: unsourced: sha256(ruling) does not equal the entry's SHA256 (line 3)"
	namesNone := "SR-1: unsourced: the entry '" + decRulingTestHead + "' carries no '- Pending decision:' line (the reply answered no decision block)"
	noMarker := "SR-1: unsourced: the question at line 3 does not carry '" + g.Marker.Prefix + "<match>" + g.Marker.ClassPrefix +
		"<class>' for the row's match (the answer is not to a standing-ruling proposal)"
	otherDecision := "SR-1: unsourced: no escalation entry for DP-7-1 has a Decision/Question line carrying '" + g.Marker.Prefix +
		"<match>' for the row's match (the reply answered a different decision)"
	form := func(f string) string { return "SR-1: field '" + f + "' does not conform to the grammar" }

	// header moves the header in the row and in the proposal, so that only the header itself can refuse.
	header := func(h string) func(*testing.T, *seed) {
		return both(rec("match: "+decRulingTestHeader, "match: "+h), ans(g.needle(decRulingTestHeader), g.needle(h)))
	}

	for _, tc := range []struct {
		name    string
		request bool // start from the row sourced in the requests history
		edit    func(*testing.T, *seed)
		header  string // asked for; decRulingTestHeader when empty
		exit    int
		want    []string
		line    int // of the findings; 3 when 0
	}{
		{name: "sound, an answer"},
		{name: "sound, a request", request: true},
		{name: "a header with a colon", edit: header("a: b"), header: "a: b"},

		// not found, and nothing wrong
		{name: "no record", edit: func(t *testing.T, s *seed) { s.record = "" }, exit: 1},
		{name: "a record with no row", edit: func(t *testing.T, s *seed) { s.record = "# Rulings\n" }, exit: 1},
		{name: "revoked", edit: rec("status: active", "status: revoked"), exit: 1},
		{name: "past its last sprint", edit: rec("expires: S7", "expires: S6"), exit: 1},
		{name: "a later last sprint", edit: rec("expires: S7", "expires: S10")},
		{name: "no expires", edit: rec("- expires: S7\n", ""), exit: 1},
		{name: "a longer header asked", header: decRulingTestHeader + "s", exit: 1},
		{name: "a prefix asked", header: "Deploy", exit: 1},
		{name: "another case asked", header: "deploy window", exit: 1},
		{name: "a trailing space asked", header: decRulingTestHeader + " ", exit: 1},
		{name: "a trailing space in the row", edit: header(decRulingTestHeader + " "), exit: 1},

		// the sprint is asked only for an active row that matched and names a last sprint
		{name: "sprint unreadable, matched", edit: func(t *testing.T, s *seed) { s.view = noSprint }, exit: 2},
		{name: "sprint unreadable, no match", edit: func(t *testing.T, s *seed) { s.view = noSprint }, header: "Other", exit: 1},
		{name: "sprint unreadable, revoked", edit: both(rec("status: active", "status: revoked"), func(t *testing.T, s *seed) { s.view = noSprint }), exit: 1},
		{name: "sprint unreadable, no expires", edit: both(rec("- expires: S7\n", ""), func(t *testing.T, s *seed) { s.view = noSprint }), exit: 1},

		// form
		{name: "field missing", edit: rec("- scope: both\n", ""), want: []string{"SR-1: field 'scope' is missing"}},
		{name: "field repeated", edit: rec("- scope: both\n", "- scope: both\n- scope: both\n"), want: []string{"SR-1: field 'scope' appears 2 times"}},
		{name: "optional field repeated", edit: rec("- expires: S7\n", "- expires: S7\n- expires: S7\n"), want: []string{"SR-1: field 'expires' appears 2 times"}},
		{name: "value not listed", edit: rec("scope: both", "scope: all"), want: []string{form("scope")}},
		{name: "another listed value", edit: rec("scope: both", "scope: update")},
		{name: "optional value malformed", edit: rec("expires: S7", "expires: 7"), want: []string{form("expires")}},
		{name: "unknown field", edit: rec("- scope: both\n", "- scope: both\n- note: x\n"), want: []string{"SR-1: unknown field 'note'"}},
		{name: "a line that is no field", edit: rec("- scope: both\n", "- scope: both\nnote: x\n")},
		{name: "bad heading above", edit: rec("### SR-1\n", "### SR-x\n\n### SR-1\n"), want: []string{"(heading): '### SR-x' does not match the row heading pattern"}},
		{name: "a deeper heading above", edit: rec("### SR-1\n", "#### SR-x\n\n### SR-1\n")},
		{name: "bad heading in a row", edit: rec("- scope: both\n", "### SR-1 \n- scope: both\n"), want: []string{"(heading): '### SR-1 ' does not match the row heading pattern"}, line: 8},
		{name: "findings in the schema's order", edit: both(rec("status: active", "status: x"), rec("scope: both", "scope: x"), rec("expires: S7", "expires: x")),
			want: []string{form("scope"), form("status"), form("expires")}},

		// a header a program reads back
		{name: "forbidden header", edit: header("Sprint scope"), header: "Sprint scope",
			want: []string{"SR-1: match 'Sprint scope' is a header a program reads back (sprint-scope-confirmation); a row may not decide it"}},
		{name: "forbidden header by its start", edit: header("Re-approve it"), header: "Re-approve it",
			want: []string{"SR-1: match 'Re-approve it' is a header a program reads back (update-re-approval); a row may not decide it"}},
		{name: "the same words elsewhere", edit: header("It: Re-approve"), header: "It: Re-approve"},

		// the answers history
		{name: "answers absent", edit: func(t *testing.T, s *seed) { s.answers = "" }, want: []string{"SR-1: unsourced: " + g.Answers + " is absent"}},
		{name: "line not a number", edit: rec(g.Answers+":3", g.Answers+":3x"), want: []string{form("source"), "SR-1: unsourced: source line is not a number"}},
		{name: "line one off", edit: rec(g.Answers+":3", g.Answers+":4"), want: []string{"SR-1: unsourced: line 4 of " + g.Answers + " is not an AskUserQuestion entry heading"}},
		{name: "line past the end", edit: rec(g.Answers+":3", g.Answers+":99999999999999999999"), want: []string{"SR-1: unsourced: line 99999999999999999999 of " + g.Answers + " is not an AskUserQuestion entry heading"}},
		{name: "line zero", edit: rec(g.Answers+":3", g.Answers+":0"), want: []string{"SR-1: unsourced: line 0 of " + g.Answers + " is not an AskUserQuestion entry heading"}},
		{name: "another kind of entry", edit: ans("05Z -- AskUserQuestion", "05Z -- UserPromptSubmit"), want: []string{"SR-1: unsourced: line 3 of " + g.Answers + " is not an AskUserQuestion entry heading"}},
		{name: "no hash line, the next entry's not taken", edit: ans("- SHA256: "+sha+"\n", ""), want: []string{"SR-1: unsourced: the entry at line 3 carries no SHA256 line"}},
		{name: "hash of another answer", edit: ans(sha, decRulingSHA("x")), want: []string{badHash}},
		{name: "a ruling line changed", edit: rec("  Always.", "  Always"), want: []string{badHash}},
		{name: "a ruling line not indented", edit: rec("  Always.", "Always."), want: []string{badHash}},
		{name: "question with no marker", edit: ans(g.Marker.Prefix, ""), want: []string{noMarker}},
		{name: "proposal for a longer header", edit: ans("match="+decRulingTestHeader, "match="+decRulingTestHeader+"s"), want: []string{noMarker}},
		{name: "no class", edit: ans("class=pipeline-family", "class="), want: []string{"SR-1: unsourced: the proposal names no class"}},
		{name: "unknown class", edit: ans("pipeline-family", "pipeline-familys"), want: []string{"SR-1: unsourced: the proposal names an unknown class 'pipeline-familys'"}},
		{name: "outside class", edit: ans("pipeline-family", "gate-stop"), want: []string{"SR-1: class 'gate-stop' is on the sort's Outside list; a row may not decide it"}},
		{name: "the other declared class", edit: ans("pipeline-family", "update-family")},

		// the requests history
		{name: "requests absent", request: true, edit: func(t *testing.T, s *seed) { s.requests = "" }, want: []string{"SR-1: unsourced: " + g.Requests + " is absent"}},
		{name: "no such entry", request: true, edit: req(decRulingTestHead, decRulingTestHead+" "), want: []string{"SR-1: unsourced: no entry headed '" + decRulingTestHead + "' in " + g.Requests}},
		{name: "no pending decision", request: true, edit: req("- Pending decision: DP-7-1\n", ""),
			want: []string{namesNone}},
		{name: "one of two decisions open, the last", request: true, edit: req("- Pending decision: DP-7-1\n", DecSharedTag+"DP-7-12\n"+DecSharedTag+"DP-7-1\n"), want: []string{namesNone}},
		{name: "one of two decisions open, the first", request: true, edit: req("- Pending decision: DP-7-1\n", DecSharedTag+"DP-7-1\n"+DecSharedTag+"DP-7-12\n"), want: []string{namesNone}},
		{name: "request with no hash line", request: true, edit: req("- SHA256: "+sha+"\n", ""), want: []string{"SR-1: unsourced: the entry '" + decRulingTestHead + "' carries no SHA256 line"}},
		{name: "request with another hash", request: true, edit: req(sha, decRulingSHA("x")), want: []string{"SR-1: unsourced: sha256(ruling) does not equal the entry's SHA256 ('" + decRulingTestHead + "')"}},
		{name: "another decision", request: true, edit: dec("DP-7-1", "DP-7-12"), want: []string{otherDecision}},
		{name: "a decision on another header", request: true, edit: dec("match="+decRulingTestHeader, "match=Deploy"), want: []string{otherDecision}},
		{name: "no escalation entry at all", request: true, edit: func(t *testing.T, s *seed) { s.decisions = nil }, want: []string{otherDecision}},
		{name: "the entry still open", request: true, edit: func(t *testing.T, s *seed) { s.decisions[0], s.decisions[1] = s.decisions[1], "" }},
		{name: "decision with an outside class", request: true, edit: dec("update-family", "tier1"), want: []string{"SR-1: class 'tier1' is on the sort's Outside list; a row may not decide it"}},
		{name: "decision with no class", request: true, edit: dec("update-family", ""), want: []string{"SR-1: unsourced: the proposal names no class"}},
	} {
		for _, layout := range []string{"distribution", "installed"} {
			t.Run(tc.name+"/"+layout, func(t *testing.T) {
				var opts []basetest.Option
				if layout == "installed" {
					opts = append(opts, basetest.Installed())
				}
				s := decRulingAnswerSeed(g)
				if tc.request {
					s = decRulingRequestSeed(g)
				}
				if tc.edit != nil {
					tc.edit(t, s)
				}
				x := decRulingWorld(t, g, s, opts...)
				asked, exit, checkExit := tc.header, tc.exit, 0
				if asked == "" {
					asked = decRulingTestHeader
				}
				if tc.want != nil {
					exit, checkExit = 2, 1
				}
				r, out, errOut := x.run(DecRulingLookupVerb, asked)
				wantExit(t, r, exit, out, errOut)
				if got := decRulingTexts(r.Findings); !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("findings:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
				}
				if (out != "") != (exit == 0) || (r.Values != nil) != (exit == 0) {
					t.Fatalf("exit %d with stdout %q and values %v", exit, out, r.Values)
				}
				if (errOut != "") != (exit == 2 && tc.want == nil) || strings.Count(errOut, "\n") > 1 {
					t.Fatalf("exit %d with stderr %q", exit, errOut)
				}
				line := tc.line
				if line == 0 {
					line = 3
				}
				for _, f := range r.Findings {
					if f.Rule != "ruling" || f.Path != g.Record || f.Line != line {
						t.Fatalf("finding %+v, want rule ruling at %s:%d", f, g.Record, line)
					}
				}
				c, out, errOut := x.run(DecRulingCheckVerb)
				wantExit(t, c, checkExit, out, errOut)
				if !reflect.DeepEqual(c.Findings, r.Findings) {
					t.Fatalf("check found %v, lookup %v", c.Findings, r.Findings)
				}
				if errOut != "" || (out != "") != (checkExit == 0) {
					t.Fatalf("check: stdout %q stderr %q", out, errOut)
				}
			})
		}
	}
}

func TestDecRulingLookupPrints(t *testing.T) {
	g := decRulingReal(t)
	s := decRulingAnswerSeed(g)
	// a second row for the same header, live longer: the first live one is taken
	second := strings.Replace(decRulingRow1(g.Answers+":3"), "SR-1", "SR-2", 1)
	s.record += "\n" + strings.Replace(second, "S7", "S9", 1)
	x := decRulingWorld(t, g, s)
	row := "### SR-1\n- match: Deploy window\n- ruling: Use the short one.\nAlways.\n- source: " + g.Answers + ":3\n- scope: both\n- status: active\n- expires: S7"
	r, out, errOut := x.run(DecRulingLookupVerb, decRulingTestHeader)
	wantExit(t, r, 0, out, errOut)
	if out != row+"\n" {
		t.Fatalf("stdout %q, want %q", out, row+"\n")
	}
	if want := map[string]string{"id": "SR-1", "ruling": decRulingTestText, "source": g.Answers + ":3", "row": row}; !reflect.DeepEqual(r.Values, want) {
		t.Fatalf("values %v, want %v", r.Values, want)
	}
	x.put(implView, viewText(8, "in_progress"))
	if r, _, _ := x.run(DecRulingLookupVerb, decRulingTestHeader); r.Exit != 0 || r.Values["id"] != "SR-2" {
		t.Fatalf("after the first one's last sprint: exit %d id %q, want SR-2", r.Exit, r.Values["id"])
	}
	c, out, errOut := x.run(DecRulingCheckVerb)
	wantExit(t, c, 0, out, errOut)
	if want := "ruling check: ok (2 row(s)) in " + filepath.Join(x.w.Root, g.Record) + "\n"; out != want {
		t.Fatalf("check printed %q, want %q", out, want)
	}
	x.put(g.Record, s.record+"\n### SR-2\n")
	r, _, _ = x.run(DecRulingLookupVerb, decRulingTestHeader)
	if r.Exit != 2 || len(r.Findings) == 0 || r.Findings[0].Text != "SR-2: duplicate id" {
		t.Fatalf("a repeated id: exit %d findings %v", r.Exit, r.Findings)
	}
}

func TestDecRulingNoRows(t *testing.T) {
	g := decRulingReal(t)
	x := decRulingWorld(t, g, &decRulingSeed{})
	for _, content := range []string{"absent", "", "# Rulings\n\ntext\n"} {
		if content != "absent" {
			x.put(g.Record, content)
		}
		c, out, errOut := x.run(DecRulingCheckVerb)
		wantExit(t, c, 0, out, errOut)
		wantHas(t, "stdout", out, "ok (0 row(s)) in ")
		if r, _, _ := x.run(DecRulingLookupVerb, decRulingTestHeader); r.Exit != 1 {
			t.Fatalf("lookup in %q: exit %d, want 1", content, r.Exit)
		}
	}
}

// What cannot be read is exit 2 with a line on standard error, never "none".
func TestDecRulingUnreadable(t *testing.T) {
	g := decRulingReal(t)
	for _, tc := range []struct {
		name    string
		request bool
		rel     string
	}{
		{"the record", false, g.Record},
		{"the answers", false, g.Answers},
		{"the requests", true, g.Requests},
		{"the escalations", true, g.Decisions[1]},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := decRulingAnswerSeed(g)
			if tc.request {
				s = decRulingRequestSeed(g)
			}
			x := decRulingWorld(t, g, s)
			if err := os.Remove(x.abs(tc.rel)); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(x.abs(tc.rel), 0o755); err != nil {
				t.Fatal(err)
			}
			for _, call := range [][]string{{DecRulingLookupVerb, decRulingTestHeader}, {DecRulingCheckVerb}} {
				r, out, errOut := x.run(call[0], call[1:]...)
				wantExit(t, r, 2, out, errOut)
				wantHas(t, "stderr", errOut, tc.rel)
				if out != "" || len(r.Findings) != 0 {
					t.Fatalf("%s: stdout %q findings %v", call[0], out, r.Findings)
				}
			}
		})
	}
}

func TestDecRulingSchemaAndUsage(t *testing.T) {
	g := decRulingReal(t)
	x := decRulingWorld(t, g, decRulingAnswerSeed(g))
	for _, call := range [][]string{
		{DecRulingLookupVerb}, {DecRulingLookupVerb, "a", "b"}, {DecRulingCheckVerb, g.Record},
	} {
		r, out, errOut := x.run(call[0], call[1:]...)
		wantExit(t, r, 2, out, errOut)
		wantHas(t, "stderr", errOut, "usage: "+call[0])
	}
	if r, _, _ := x.run(DecRulingLookupVerb, ""); r.Exit != 1 {
		t.Fatalf("an empty header: exit %d, want 1", r.Exit)
	}
	rel, _ := base.InLayout(x.w.Layout, decRulingSchemaDist)
	broken := func(what string) {
		t.Helper()
		for _, call := range [][]string{{DecRulingLookupVerb, decRulingTestHeader}, {DecRulingCheckVerb}} {
			r, out, errOut := x.run(call[0], call[1:]...)
			wantExit(t, r, 2, out, errOut)
			wantHas(t, what, errOut, rel)
		}
	}
	x.put(rel, "{not json")
	broken("a schema that is not JSON")
	if err := os.Remove(x.abs(rel)); err != nil {
		t.Fatal(err)
	}
	broken("no schema")
}
