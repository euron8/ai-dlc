package checks

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const scopeStatus = "**S" + "tatus:** "

func TestScopeDeferredField(t *testing.T) {
	for _, r := range []struct {
		name, text, value string
		has               bool
		list              string
		none, ok          bool
	}{
		{"none", "- **scope_deferred_items:** `none`.\n", "none.", true, "", true, true},
		{"none, then more", "scope_deferred_items: none (nothing)\n", "none (nothing)", true, "", true, true},
		{"a word that opens with none", "scope_deferred_items: nonesuch\n", "nonesuch", true, "", false, false},
		{"a list", "x scope_deferred_items : [CO-S1-A, CO-S1-B] tail\n", "[CO-S1-A, CO-S1-B] tail", true, "CO-S1-A, CO-S1-B", false, true},
		{"an empty list", "scope_deferred_items: []\n", "[]", true, "", false, true},
		{"a list that is not closed", "scope_deferred_items: [CO-S1-A,\n  CO-S1-B]\n", "[CO-S1-A,", true, "", false, false},
		{"there and empty", "scope_deferred_items:\n- CO-S1-A\n", "", true, "", false, false},
		{"absent", "scope_deferred: none\n", "", false, "", false, false},
		{"the name in prose, then the field", "the scope_deferred_items field; scope_deferred_items: none\n", "none", true, "", true, true},
		{"the first line wins", "scope_deferred_items: [CO-S1-A]\nscope_deferred_items: none\n", "[CO-S1-A]", true, "CO-S1-A", false, true},
		{"a wide blank after none", "scope_deferred_items: none\u3000\n", "none\u3000", true, "", false, false},
	} {
		value, has := ScopeDeferred(r.text)
		list, none, ok := ScopeDeferredList(value)
		if value != r.value || has != r.has || list != r.list || none != r.none || ok != r.ok {
			t.Errorf("%s: %q %v, %q %v %v", r.name, value, has, list, none, ok)
		}
	}
	for text, want := range map[string]bool{
		"scope_deferred_items: none\n":           false,
		"**scope_deferred_items** : none\n":      false,
		"scope_deferred_items: none\u00a0\n":     false,
		"scope_deferred_items\u00a0is a field\n": false,
		"":                                       false,
		"scope_deferred_items\u00a0: [CO-S7-X]\nscope_deferred_items: none\n":    true,
		"scope_deferred_items: none\nscope_deferred_items\u3000: [CO-S7-X]\n":    true,
		"scope_deferred_items\u00a0:\nscope_deferred_items: none\n":              true,
		"`scope_deferred_items` \u2003 : later\n":                                true,
		"scope_deferred_items\u00a0: [CO-S7-X], once scope_deferred_items: none": true,
		"*scope_deferred_items*\u00a0: [CO-S7-X]\nscope_deferred_items: none\n":  true,
		"*scope_deferred_items* : [CO-S7-X]\nscope_deferred_items: none\n":       false,
	} {
		if ScopeDeferredDoubt(text) != want {
			t.Errorf("a deferred field in doubt, %q: %v", text, !want)
		}
	}
	// Two underscores end an id; they do not join what stands on either side.
	if got := ScopeAlso("__scope_deferred_items__: [CO-S1-A__B]\n"); !reflect.DeepEqual(got, []string{"CO-S1-A"}) {
		t.Errorf("also, around two underscores: %q", got)
	}
	// A timed decision is bound to the ids of every such line, not of the first alone.
	got := ScopeAlso("scope_deferred_items: [CO-S1-A]\nx CO-S9-Z\n**scope_deferred_items:** [`CO-S1-B`, CO-S1-C]\n")
	if want := []string{"CO-S1-A", "CO-S1-B", "CO-S1-C"}; !reflect.DeepEqual(got, want) {
		t.Errorf("also %q, want %q", got, want)
	}
	if got := ScopeListed("CO-S1-A,CO-S1-B\t x\u3000y,, "); !reflect.DeepEqual(got, []string{"CO-S1-A", "CO-S1-B", "x\u3000y"}) {
		t.Errorf("listed %q", got)
	}
	for id, want := range map[string]bool{"CO-S1-A": true, "CO-S12-A-9-": true, "CO-S-A": false, "CO-S1-": false, "CO-S1-a": false, "xCO-S1-A": false, "CO-S\u0661-A": false, "CO-S1-A\n": false} {
		if ScopeItemOK(id) != want {
			t.Errorf("ScopeItemOK(%q) = %v", id, !want)
		}
	}
}

func TestScopeBacklogStatus(t *testing.T) {
	s := scopeStatus
	for _, r := range []struct {
		name, text, status string
		filed, stated      bool
	}{
		{"open", "### CO-S1-A title\n" + s + "OPEN\n", "OPEN", true, true},
		{"an indented heading", "   ###\tCO-S1-A\n" + s + "OPEN\n", "OPEN", true, true},
		{"the status form that ends later", "### CO-S1-A\n**S" + "tatus: CLOSED (done)**\n", "CLOSED (done)**", true, true},
		{"mid-line", "### CO-S1-A\n- x " + s + "  CLOSED\n", "CLOSED", true, true},
		{"a wide blank before the word", "### CO-S1-A\n" + s + "\u3000CLOSED\n", "CLOSED", true, true},
		{"below a deeper heading", "### CO-S1-A\n#### CO-S1-B\n" + s + "OPEN\n", "OPEN", true, true},
		{"the section ends at ###", "### CO-S1-A\n### CO-S1-B\n" + s + "OPEN\n", "", true, false},
		{"the section ends at ##", "### CO-S1-A\n## x\n" + s + "OPEN\n", "", true, false},
		{"the section ends at #", "### CO-S1-A\n# x\n" + s + "OPEN\n", "", true, false},
		{"the first heading wins", "### CO-S1-A\n" + s + "CLOSED\n### CO-S1-A\n" + s + "OPEN\n", "CLOSED", true, true},
		{"the first status wins", "### CO-S1-A\n" + s + "OPEN\n" + s + "CLOSED\n", "OPEN", true, true},
		{"another level", "## CO-S1-A\n" + s + "OPEN\n", "", false, false},
		{"another id", "### CO-S1-AB\n" + s + "OPEN\n### [CO-S1-A]\n", "", false, false},
		{"an id closed by a wide blank", "### CO-S1-A\u3000x\n" + s + "OPEN\n", "", false, false},
		{"no text", "", "", false, false},
	} {
		status, filed, stated := ScopeBacklogStatus(strings.Split(r.text, "\n"), "CO-S1-A")
		if status != r.status || filed != r.filed || stated != r.stated {
			t.Errorf("%s: %q %v %v", r.name, status, filed, stated)
		}
	}
}

func TestScopeGitSays(t *testing.T) {
	for _, r := range []struct {
		stderr string
		none   bool
		empty  bool
	}{
		{"fatal: not a git repository (or any of the parent directories): .git\n", true, false},
		{"warning: x\nfatal: not a git repository\n", true, false},
		{"fatal: cannot change to 'not a git repository': No such file or directory\n", false, false},
		{"fatal: your current branch 'main' does not have any commits yet\n", false, true},
		{"fatal: bad 'x does not have any commits yet'\n", false, false},
		{"fatal: your current branch 'main' is broken\n", false, false},
		{"", false, false},
	} {
		if got := ScopeGitSays([]byte(r.stderr), "not a git repository"); got != r.none {
			t.Errorf("%q: no repository %v", r.stderr, got)
		}
		if got := ScopeGitSays([]byte(r.stderr), "your current branch '", "' does not have any commits yet"); got != r.empty {
			t.Errorf("%q: no commit %v", r.stderr, got)
		}
	}
}

func TestScopeStampedAt(t *testing.T) {
	for _, r := range []struct {
		name, log string
		at        int64
		ok        bool
	}{
		{"none", "", 0, false},
		{"older releases", "C 5\n+version: 0.66.0\nC 6\n+version: 0.658.9\n", 0, false},
		{"the release itself", "C 9\n+version: 0.659.0\n", 9, true},
		{"the earliest of several, in any order", "C 9\n+version: 1.0\nC 7\n+version: 0.700.1 x\nC 8\n+version: 0.660.0\nC 3\n+version: 0.10.0\n", 7, true},
		{"a removed line stamps nothing", "C 9\n-version: 1.0.0\n version: 1.0.0\n", 0, false},
		{"a number on a line that is no stamp", "C 9\n 0.900.0\n0.900.0\n", 0, false},
		{"no number", "C 9\n+version:\n+version: next\n", 0, false},
		{"a time past any integer is the earliest one", "C 5\n+version: 1.0\nC 99999999999999999999\n+version: 1.0\n", 0, true},
		{"a version past any integer is a later one", "C 5\n+version: 99999999999999999999.0\n", 5, true},
	} {
		if at, ok := ScopeStampedAt(r.log); at != r.at || ok != r.ok {
			t.Errorf("%s: %d %v", r.name, at, ok)
		}
	}
	if at, ok := ScopeAnswerTime("2026-01-02T03:04:05Z"); !ok || at != time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC).Unix() {
		t.Errorf("answer time %d %v", at, ok)
	}
	for _, bad := range []string{"", "2026-01-02", "2026-13-02T03:04:05Z", "2026-01-02T03:04:05+01:00", "2026-01-02T03:04:05.5Z"} {
		if _, ok := ScopeAnswerTime(bad); ok {
			t.Errorf("answer time %q was read", bad)
		}
	}
	for in, want := range map[string]string{"2026-01-02T03:04:05.123Z": "2026-01-02T03:04:05Z", "2026-01-02T03:04:05Z": "2026-01-02T03:04:05Z", "2026-01-02T03:04:05": "2026-01-02T03:04:05Z"} {
		if got := ScopeTimedStamp(in); got != want {
			t.Errorf("ScopeTimedStamp(%q) = %q", in, got)
		}
	}
}

func TestScopeEntries(t *testing.T) {
	l := record.DecHistList{Whole: true, Entries: []record.DecHistEntry{
		{Heading: "T1 -- x", Fields: []string{"- SHA256: cd ", "- SHA256: AB", "- SHA256: ab", "- SHA256: cd"}, Lines: []record.DecHistLine{{Text: "own"}, {Text: "quoted", Quoted: true}}},
		{Heading: "T2 -- x", Fields: []string{"- SHA256: ab"}},
		{Heading: "T3 -- x", Fields: []string{"- SHA256: ab"}, Malformed: true},
		{Heading: "T4 -- x", Fields: []string{"- SHA256: ef"}, Malformed: true},
		{Heading: "T\xff5 -- x", Fields: []string{"- SHA256: 05"}},
	}}
	es := ScopeEntriesOf(l)
	if len(es) != 5 || es[0].Sha != "ab" || es[0].Time != "T1" || !reflect.DeepEqual(es[0].Body, []string{"own"}) {
		t.Fatalf("entries %+v", es)
	}
	for sha, want := range map[string]string{"ab": "T2", "ef": "malformed", "05": "T\xff5", "cd": "none", "": "none"} {
		e, found, malformed := ScopeCited(es, sha)
		got := "none"
		if found {
			got = e.Time
		} else if malformed {
			got = "malformed"
		}
		if got != want {
			t.Errorf("cite %q: %s, want %s", sha, got, want)
		}
	}
	for reply, want := range map[string]bool{"Confirm scope S7": true, "Confirm scope S7 (Recommended)": true, "x\nConfirm scope S7 as shown": true, "Confirm scope S70": false, "Do not Confirm scope S7": false, "confirm scope S7": false, "": false} {
		if ScopeReplyConfirms(reply, "Confirm scope S7") != want {
			t.Errorf("reply %q: %v", reply, !want)
		}
	}
}

func TestScopeDeferrals(t *testing.T) {
	const live, day = scopeStatus + "DEFERRAL_REQUEST\n", "2026-02-02T00:00:00Z"
	inline := func(id, status, more string) string {
		return "**[" + id + "]** S" + "tatus: " + status + " " + more + "\n"
	}
	locked := ScopeLocked{Sprint: "7", Asked: map[string]bool{"CO-S6-ASKED": true}, Deferred: map[string]bool{"CO-S7-LATER": true}, From: "2026-02-01T00:00:00Z"}
	for _, r := range []struct {
		name, text string
		hits       []string // each "<entry>|<ids>"
		scanned    int
	}{
		{"the sprint's own item", "## A " + day + "\n" + live + "CO-S7-X and CO-S7-X\n", []string{"## A " + day + "|CO-S7-X"}, 1},
		{"an item the ask names", "### A " + day + "\n" + live + "CO-S6-ASKED\n", []string{"### A " + day + "|CO-S6-ASKED"}, 1},
		{"an id in the heading", "## A CO-S7-X " + day + "\n" + live, []string{"## A CO-S7-X " + day + "|CO-S7-X"}, 1},
		{"another sprint's item", "## A " + day + "\n" + live + "CO-S70-X CO-S6-Y\n", nil, 1},
		{"ratified whole", "## A " + day + "\n" + live + "CO-S7-X CO-S7-LATER\n", nil, 1},
		{"before the answer", "## A 2026-01-31T23:59:59Z\n" + live + "CO-S7-X\n", nil, 0},
		{"at the answer", "## A 2026-02-01T00:00:00Z\n" + live + "CO-S7-X\n", []string{"## A 2026-02-01T00:00:00Z|CO-S7-X"}, 1},
		{"no time", "## A 2026-01-01\n" + live + "CO-S7-X\n", []string{"## A 2026-01-01|CO-S7-X"}, 1},
		{"answered since", "## A " + day + "\n" + live + "CO-S7-X\n" + scopeStatus + "RESOLVED (was DEFERRAL_REQUEST)\n", nil, 0},
		{"a status told in prose", "## A " + day + "\nx " + live + "CO-S7-X\n", nil, 0},
		{"two labels on the line, live first", "## A " + day + "\n" + scopeStatus + "DEFERRAL_REQUEST, once " + scopeStatus + "RESOLVED\nCO-S7-X\n", []string{"## A " + day + "|CO-S7-X"}, 1},
		{"two labels on the line, live last", "## A " + day + "\n" + scopeStatus + "OPEN " + scopeStatus + "DEFERRAL_REQUEST\nCO-S7-X\n", []string{"## A " + day + "|CO-S7-X"}, 1},
		{"inline, id on the opening line", "## A " + day + "\n" + inline("E-1", "DEFERRAL_REQUEST", "CO-S7-X"), []string{"line 2 **[E-1]**|CO-S7-X"}, 1},
		{"inline, id in the span", "## A " + day + "\n" + inline("E-1", "`DEFERRAL_REQUEST`", "") + "CO-S7-X\n\nCO-S7-Y\n", []string{"line 2 **[E-1]**|CO-S7-X"}, 1},
		{"inline, the last line for an id wins", "## A " + day + "\n" + inline("E-1", "DEFERRAL_REQUEST", "CO-S7-X") + "\n" + inline("E-1", "RESOLVED", ""), nil, 0},
		{"inline, dated by the ## heading", "## A 2026-01-01T00:00:00Z\n### B " + day + "\n" + inline("E-1", "DEFERRAL_REQUEST", "CO-S7-X"), nil, 0},
		{"inline, under a ## heading with no time", "## A 2026-01-01T00:00:00Z\n## B\n### C 2026-01-01T00:00:00Z\n" + inline("E-1", "DEFERRAL_REQUEST", "CO-S7-X"), []string{"line 4 **[E-1]**|CO-S7-X"}, 1},
		{"inline, above every heading", inline("E-1", "DEFERRAL_REQUEST", "CO-S7-X"), []string{"line 1 **[E-1]**|CO-S7-X"}, 1},
	} {
		doc, err := record.SuppressEntriesParse([]byte(r.text))
		if err != nil {
			t.Fatalf("%s: %v", r.name, err)
		}
		hits, scanned := ScopeDeferrals(doc, locked)
		var got []string
		for _, h := range hits {
			got = append(got, h.Entry+"|"+strings.Join(h.IDs, " "))
		}
		if !reflect.DeepEqual(got, r.hits) || scanned != r.scanned {
			t.Errorf("%s: %q scanned %d, want %q %d", r.name, got, scanned, r.hits, r.scanned)
		}
	}
	doc, _ := record.SuppressEntriesParse([]byte("## A 2020-01-01T00:00:00Z\n" + live + "CO-S7-X CO-S6-ASKED\n"))
	if hits, n := ScopeDeferrals(doc, ScopeLocked{}); hits != nil || n != 1 {
		t.Errorf("nothing locked: %v %d", hits, n)
	}
	if hits, _ := ScopeDeferrals(doc, ScopeLocked{Sprint: "7"}); len(hits) != 1 {
		t.Errorf("no answer time: every deferral is judged: %v", hits)
	}
}

// scopeWorld is a project whose record confirms the scope of sprint 7 and defers nothing.
type scopeWorld struct {
	t    *testing.T
	w    base.World
	ctl  *basetest.Control
	said string
}

var scopeAnswer = record.DecHistEntry{Heading: "2026-02-01T00:00:00Z -- AskUserQuestion", Body: "Confirm"}
var scopeAsk = record.DecHistEntry{Heading: "2026-01-31T00:00:00Z -- (typed)", Body: "do CO-S6-ASKED"}

func scopeNew(t *testing.T, opts ...basetest.Option) *scopeWorld {
	t.Helper()
	w, ctl := basetest.World(t, opts...)
	x := &scopeWorld{t, w, ctl, ""}
	x.fresh()
	return x
}

// fresh puts the project back as scopeNew made it, whatever a row did to its records.
func (x *scopeWorld) fresh() {
	x.t.Helper()
	w := x.w
	for _, p := range []string{record.SnapshotPath(w), record.OutputPath(w, record.HistoryAnswersName), record.OutputPath(w, scopeBacklogRel), record.DecPendingPaths(w)[0]} {
		if err := os.RemoveAll(filepath.Dir(p)); err != nil {
			x.t.Fatal(err)
		}
	}
	x.record("scope_confirmed: confirmed", "scope_confirmed_cite: SHA256:"+coverageSum(scopeAnswer.Body), "scope_deferred_items: none")
	x.put(record.OutputPath(w, record.HistoryAnswersName), record.DecHistFormat(scopeAnswer))
	x.put(record.OutputPath(w, record.HistoryRequestsName), record.DecHistFormat(scopeAsk))
	x.put(record.DecPendingPaths(w)[0], "# Pending\n")
}

func (x *scopeWorld) put(path, text string) { x.t.Helper(); mutatePut(x.t, path, text, 0o644) }

func (x *scopeWorld) record(fields ...string) {
	x.t.Helper()
	x.put(record.SnapshotPath(x.w), "## Routing\n- user_request_verbatim: x\n- sprint_id: 7\n- user_request_cite: "+coverageSum(scopeAsk.Body)+"\n- "+strings.Join(fields, "\n- ")+"\n")
}

// want runs the check and holds its result and what this run alone printed, which it leaves in x.said.
func (x *scopeWorld) want(name string, exit int, outcome, cause, says string, args ...string) {
	x.t.Helper()
	var out strings.Builder
	w := x.w
	w.Stdout, w.Stderr = &out, &out
	res := Scope(w, args)
	x.said = out.String()
	if res.Exit != exit || res.Status != "" || res.Values["outcome"] != outcome || res.Values["cause"] != cause || !strings.Contains(x.said, says) {
		x.t.Errorf("%s: %+v, want %d %q %q and %q\n%s", name, res, exit, outcome, cause, says, x.said)
	}
}

func TestScopeConfirmation(t *testing.T) {
	cite := "scope_confirmed_cite: " + coverageSum(scopeAnswer.Body)
	const yes, none = "scope_confirmed: confirmed", "scope_deferred_items: none"
	answers := func(x *scopeWorld) string { return record.OutputPath(x.w, record.HistoryAnswersName) }

	for _, opts := range [][]basetest.Option{nil, {basetest.Installed()}, {basetest.In("deep/er")}} {
		x := scopeNew(t, opts...)
		x.want("confirmed", 0, ScopeConfirmed, "", "PASS  no live DEFERRAL_REQUEST names a confirmed-scope item (ask leg: 1 id(s); sprint leg: CO-S7- ids).")
	}
	x := scopeNew(t)
	if res := Scope(x.w, []string{"--quiet"}); res.Exit != 0 || x.ctl.Stdout() != "" || x.ctl.Stderr() != "" {
		t.Errorf("quiet: %+v %q %q", res, x.ctl.Stdout(), x.ctl.Stderr())
	}

	for _, r := range []struct {
		name           string
		setup          func(x *scopeWorld)
		exit           int
		outcome, cause string
		says           string
	}{
		{"corrected", func(x *scopeWorld) { x.record("scope_confirmed: corrected", cite, none) }, 0, ScopeConfirmed, "", "scope_confirmed: corrected"},
		{"no routing record", func(x *scopeWorld) { x.put(record.SnapshotPath(x.w), "scope_confirmed: confirmed\n") }, 1, ScopePending, ScopeNoRecord, "EXAMINED NOTHING"},
		{"no answers file", func(x *scopeWorld) { os.Remove(answers(x)) }, 1, ScopePending, ScopeNoAnswers, "is not installed"},
		{"no field", func(x *scopeWorld) { x.record(cite, none) }, 1, ScopeRefused, "", "did not happen"},
		{"another value", func(x *scopeWorld) { x.record("scope_confirmed: n-a", cite, none) }, 1, ScopeRefused, "", "is 'n-a'"},
		{"another case", func(x *scopeWorld) { x.record("scope_confirmed: Confirmed", cite, none) }, 1, ScopeRefused, "", "is 'Confirmed'"},
		{"no cite", func(x *scopeWorld) { x.record(yes, none) }, 1, ScopeRefused, "", "there is no scope_confirmed_cite"},
		{"a cite of its label alone", func(x *scopeWorld) { x.record(yes, "scope_confirmed_cite: SHA256:", none) }, 1, ScopeRefused, "", "is not a hex SHA256"},
		{"two labels", func(x *scopeWorld) {
			x.record(yes, "scope_confirmed_cite: SHA256:SHA256:"+coverageSum(scopeAnswer.Body), none)
		}, 1, ScopeRefused, "", "is not a hex SHA256"},
		{"a cite that resolves to nothing", func(x *scopeWorld) { x.record(yes, "scope_confirmed_cite: abc", none) }, 1, ScopeRefused, "", "resolves to no entry"},
		{"none with answers on file", func(x *scopeWorld) { x.record(yes, "scope_confirmed_cite: none", none) }, 1, ScopeRefused, "", "holds 1 recorded answers"},
		{"none with no answer on file", func(x *scopeWorld) {
			x.record(yes, "scope_confirmed_cite: none", none)
			x.put(answers(x), "# Answers\n")
		}, 0, ScopeConfirmed, "", "Honest gap"},
		{"a malformed entry", func(x *scopeWorld) {
			x.put(answers(x), strings.Replace(record.DecHistFormat(scopeAnswer), "- Bytes: 7", "- Bytes: 70", 1))
		}, 1, ScopeRefused, "", "names a malformed entry"},
		{"answers that are a directory", func(x *scopeWorld) { os.Remove(answers(x)); os.Mkdir(answers(x), 0o755) }, 2, "", "", "answers cannot be read"},
		{"a wide blank beside a field", func(x *scopeWorld) { x.record("scope_confirmed:\u3000confirmed", cite, none) }, 2, "", "", "a blank outside ASCII"},
		{"a snapshot that is not text", func(x *scopeWorld) { x.record(yes, cite, none, "\xff") }, 2, "", "", "not UTF-8 text"},
		{"a wide blank before the deferred field's colon", func(x *scopeWorld) {
			x.record(yes, cite, "scope_deferred_items\u00a0: [CO-S7-NEVERFILED]", none)
		}, 2, "", "", "a blank outside ASCII stands before its colon"},
		{"escalations with a NUL byte", func(x *scopeWorld) {
			x.put(record.DecPendingPaths(x.w)[0], "## A 2026-02-02T00:00:00Z\n"+scopeStatus+"DEFERRAL_REQUEST\nCO-S6-ASKED\n"+scopeStatus+"\x00RESOLVED\n")
		}, 2, "", "", "holds a NUL byte"},
		{"escalations with a control byte that is no blank", func(x *scopeWorld) {
			x.put(record.DecPendingPaths(x.w)[0], "## A 2026-02-02T00:00:00Z\n"+scopeStatus+"RESOLVED\n\x01\n")
		}, 2, "", "", "holds the control byte 0x01"},
		{"a snapshot with a NUL byte", func(x *scopeWorld) { x.record(yes, cite, none, "\x00") }, 2, "", "", "holds a NUL byte"},
		{"answers with a NUL byte", func(x *scopeWorld) { x.put(answers(x), "\x00\n"+record.DecHistFormat(scopeAnswer)) }, 2, "", "", "holds a NUL byte"},
		{"an answer whose time is not text", func(x *scopeWorld) {
			x.put(answers(x), strings.Replace(record.DecHistFormat(scopeAnswer), "00Z --", "00Z\xff --", 1))
		}, 1, ScopeRefused, "", "whose time is not UTF-8 text"},
		{"a request whose time is not text still names its items", func(x *scopeWorld) {
			x.put(record.OutputPath(x.w, record.HistoryRequestsName), strings.Replace(record.DecHistFormat(scopeAsk), "00Z --", "00Z\xff --", 1))
			x.put(record.DecPendingPaths(x.w)[0], "## A 2026-02-02T00:00:00Z\n"+scopeStatus+"DEFERRAL_REQUEST\nCO-S6-ASKED\n")
		}, 1, ScopeRefused, "", "CO-S6-ASKED"},
		{"requests with a NUL byte", func(x *scopeWorld) {
			x.put(record.OutputPath(x.w, record.HistoryRequestsName), "\x00\n"+record.DecHistFormat(scopeAsk))
		}, 2, "", "", "holds a NUL byte"},
		{"no snapshot", func(x *scopeWorld) { os.Remove(record.SnapshotPath(x.w)) }, 2, "", "", "snapshot cannot be read"},
		{"a value that is neither none nor a list", func(x *scopeWorld) { x.record(yes, cite, "scope_deferred_items: CO-S7-A") }, 1, ScopeRefused, "", "neither 'none' nor"},
		{"a field with nothing in it", func(x *scopeWorld) { x.record(yes, cite, "scope_deferred_items:") }, 1, ScopeRefused, "", "neither 'none' nor"},
		{"a deferred item with no status line", func(x *scopeWorld) {
			x.record(yes, cite, "scope_deferred_items: [CO-S7-A]")
			x.put(record.OutputPath(x.w, scopeBacklogRel), "### CO-S7-A\n")
		}, 1, ScopeRefused, "", "carries no status line"},
		{"a live deferral of a confirmed item", func(x *scopeWorld) {
			x.put(record.DecPendingPaths(x.w)[0], "## A 2026-02-02T00:00:00Z\n"+scopeStatus+"DEFERRAL_REQUEST\nCO-S6-ASKED\n")
		}, 1, ScopeRefused, "", "locked id(s): CO-S6-ASKED"},
		{"the refusal wins over a pending answer", func(x *scopeWorld) {
			x.record(yes, cite)
			x.put(record.DecPendingPaths(x.w)[0], "## A 2026-02-02T00:00:00Z\n"+scopeStatus+"DEFERRAL_REQUEST\nCO-S6-ASKED\n")
		}, 1, ScopeRefused, "", "locked id(s): CO-S6-ASKED"},
		{"no escalations file", func(x *scopeWorld) { os.Remove(record.DecPendingPaths(x.w)[0]) }, 0, ScopeConfirmed, "", "nothing deferred"},
		{"escalations that are a directory", func(x *scopeWorld) {
			p := record.DecPendingPaths(x.w)[0]
			os.Remove(p)
			os.Mkdir(p, 0o755)
		}, 2, "", "", "escalations file cannot be read"},
		{"escalations that cannot be opened", func(x *scopeWorld) {
			p := record.DecPendingPaths(x.w)[0]
			x.put(p, "## A 2026-02-02T00:00:00Z\n"+scopeStatus+"DEFERRAL_REQUEST\nCO-S6-ASKED\n")
			os.Chmod(p, 0)
		}, 2, "", "", "permission denied"},
		{"a request whose entry is malformed", func(x *scopeWorld) {
			x.put(record.OutputPath(x.w, record.HistoryRequestsName), strings.Replace(record.DecHistFormat(scopeAsk), "- Bytes: 14", "- Bytes: 70", 1))
		}, 0, ScopeConfirmed, "", "user_request_cite names a malformed entry"},
		{"a snapshot with no sprint", func(x *scopeWorld) {
			p := record.SnapshotPath(x.w)
			x.put(p, strings.Replace(mutateRead(x.t, p), "- sprint_id: 7\n", "", 1))
		}, 0, ScopeConfirmed, "", "SKIP  locked-scope sprint leg: the snapshot carries no integer sprint_id"},
		{"a snapshot with no sprint, and it says what ran", func(x *scopeWorld) {
			p := record.SnapshotPath(x.w)
			x.put(p, strings.Replace(mutateRead(x.t, p), "- sprint_id: 7\n", "", 1))
		}, 0, ScopeConfirmed, "", "PARTIAL  locked-scope arm: only the ask leg ran (1 id(s))"},
		{"a confirmation with no time", func(x *scopeWorld) {
			x.record(yes, "scope_confirmed_cite: none", none)
			x.put(answers(x), "# Answers\n")
		}, 0, ScopeConfirmed, "", "window from the start of the file"},
		{"requests that are a directory", func(x *scopeWorld) {
			p := record.OutputPath(x.w, record.HistoryRequestsName)
			os.Remove(p)
			os.Mkdir(p, 0o755)
		}, 2, "", "", "operator-requests-history.md cannot be read"},
		{"no requests file", func(x *scopeWorld) { os.Remove(record.OutputPath(x.w, record.HistoryRequestsName)) }, 0, ScopeConfirmed, "", "PARTIAL  locked-scope arm: only the sprint leg ran"},
		{"no requests file, and it says so", func(x *scopeWorld) { os.Remove(record.OutputPath(x.w, record.HistoryRequestsName)) }, 0, ScopeConfirmed, "", "SKIP  locked-scope ask leg: no resolvable user_request_cite"},
	} {
		x.fresh()
		r.setup(x)
		x.want(r.name, r.exit, r.outcome, r.cause, r.says)
	}
	for _, args := range [][]string{{"-h"}, {"--nope"}, {"--snapshot"}, {"--answers", ""}, {"extra"}} {
		x.fresh()
		x.want(strings.Join(args, " "), 2, "", "", ScopeVerb, args...)
	}
	scopeNew(t).want("an argument that is not one", 2, "", "", "unknown argument: --nope", "--nope", "x")
	scopeNew(t).want("help", 2, "", "", "usage: "+ScopeVerb, "-h")
}

func TestScopeDeferredItems(t *testing.T) {
	const live = "### CO-S7-A\n" + scopeStatus + "OPEN\n### CO-S7-D\n" + scopeStatus + "CLOSED\n### CO-S7-N\nx\n"
	const archive = "### CO-S7-B\n" + scopeStatus + "DEFERRED\n### CO-S7-A\n" + scopeStatus + "CLOSED\n"
	for _, r := range []struct {
		list string
		exit int
		says string
	}{
		{"[CO-S7-A]", 0, "deferred_items_checked: 1"},
		{"[CO-S7-A, CO-S7-B]", 0, "2 id(s), each a filed"},
		{"[CO-S7-A, CO-S7-D]", 1, "resolves to a CLOSED item"},
		{"[CO-S7-A, CO-S7-Z]", 1, "resolves to no '### CO-S7-Z' heading"},
		{"[CO-S7-N]", 1, "carries no status line"},
		{"[CO-S7-A, later]", 1, "holds 'later'"},
		{"[ , ]", 1, "is an empty list"},
	} {
		x := scopeNew(t)
		x.record("scope_confirmed: confirmed", "scope_confirmed_cite: "+coverageSum(scopeAnswer.Body), "scope_deferred_items: "+r.list)
		backlog := record.OutputPath(x.w, scopeBacklogRel)
		x.put(backlog, live)
		x.put(filepath.Join(filepath.Dir(backlog), scopeArchiveName), archive)
		x.want(r.list, r.exit, map[int]string{0: ScopeConfirmed, 1: ScopeRefused}[r.exit], "", r.says)
	}
	// An archive that cannot be read answers for no id, one found in the live file included.
	x := scopeNew(t)
	x.record("scope_confirmed: confirmed", "scope_confirmed_cite: "+coverageSum(scopeAnswer.Body), "scope_deferred_items: [CO-S7-A]")
	x.put(filepath.Join(x.w.Cwd, "b", "live.md"), live)
	x.want("no archive", 0, ScopeConfirmed, "", "deferred_items_checked: 1", "--backlog", "b/live.md")
	os.Mkdir(filepath.Join(x.w.Cwd, "b", scopeArchiveName), 0o755)
	x.want("an archive that is a directory", 2, "", "", "backlog cannot be read", "--backlog", "b/live.md")
	x.want("no backlog at all", 1, ScopeRefused, "", "resolves to no", "--backlog", "c/live.md")
	// A backlog that cannot be read is not hidden by a refusal of the other question.
	x.put(record.DecPendingPaths(x.w)[0], "## A 2026-02-02T00:00:00Z\n"+scopeStatus+"DEFERRAL_REQUEST\nCO-S6-ASKED\n")
	x.want("an unread backlog and a live deferral", 2, "", "", "backlog cannot be read", "--backlog", "b/live.md")
	// A live file that may not be read is not an empty one, though the archive holds the item.
	x = scopeNew(t)
	x.record("scope_confirmed: confirmed", "scope_confirmed_cite: "+coverageSum(scopeAnswer.Body), "scope_deferred_items: [CO-S7-B]")
	shut := record.OutputPath(x.w, scopeBacklogRel)
	x.put(shut, live)
	x.put(filepath.Join(filepath.Dir(shut), scopeArchiveName), archive)
	x.want("held by the archive", 0, ScopeConfirmed, "", "deferred_items_checked: 1")
	if err := os.Chmod(shut, 0); err != nil {
		t.Fatal(err)
	}
	x.want("a live file with no read right", 2, "", "", "backlog cannot be read")
	// A deferral of an item the operator let the scope defer is ratified.
	x = scopeNew(t)
	x.record("scope_confirmed: confirmed", "scope_confirmed_cite: "+coverageSum(scopeAnswer.Body), "scope_deferred_items: [CO-S7-A]")
	x.put(record.OutputPath(x.w, scopeBacklogRel), live)
	x.put(record.DecPendingPaths(x.w)[0], "## A 2026-02-02T00:00:00Z\n"+scopeStatus+"DEFERRAL_REQUEST\nCO-S7-A CO-S6-ASKED\n")
	x.want("ratified", 0, ScopeConfirmed, "", "locked_scope_deferrals_scanned: 1")
}

func TestScopeLegacyRecord(t *testing.T) {
	// Each history is made once, and a project gets a copy of it.
	made := map[string]string{}
	repo := func(x *scopeWorld, dir, date, version string) {
		key := date + " " + version
		if made[key] == "" {
			made[key] = t.TempDir()
			x.put(filepath.Join(made[key], ".claude", ".ai-dlc-version"), "version: "+version+"\n")
			gitCommit(t, made[key], date)
		}
		scopeCopy(t, made[key], dir)
	}
	for _, r := range []struct {
		name, date, version string
		cause, says         string
	}{
		{"answered after the stamp", "2026-01-15T00:00:00Z", "0.660.0", "", "which owes it"},
		{"answered as the stamp was made", "2026-02-01T00:00:00Z", "0.659.0", "", "which owes it"},
		{"answered before the stamp", "2026-02-01T00:00:01Z", "0.660.0", ScopeLegacy, "is a legacy one"},
		{"never stamped", "2026-01-15T00:00:00Z", "0.66.0", ScopeLegacy, "predates the field"},
	} {
		x := scopeNew(t)
		x.record("scope_confirmed: confirmed", "scope_confirmed_cite: "+coverageSum(scopeAnswer.Body))
		dir := filepath.Join(x.w.Cwd, "work")
		repo(x, dir, r.date, r.version)
		outcome := ScopeRefused
		if r.cause != "" {
			outcome = ScopePending
		}
		x.want(r.name, 1, outcome, r.cause, r.says, "--repo", "work")
		// A hook's variables name another repository, whose history says the opposite.
		decoy := filepath.Join(x.w.Cwd, "decoy")
		if r.cause == "" {
			repo(x, decoy, "2026-03-01T00:00:00Z", "0.660.0")
		} else {
			repo(x, decoy, "2026-01-01T00:00:00Z", "0.660.0")
		}
		gitAway(t, &x.w, decoy)
		x.want(r.name+", under a hook", 1, outcome, r.cause, r.says, "--repo", "work")
	}
	x := scopeNew(t)
	x.record("scope_confirmed: confirmed", "scope_confirmed_cite: "+coverageSum(scopeAnswer.Body))
	x.want("a repository directory that is not there", 2, "", "", "git cannot be asked", "--repo", "nowhere")
	x.want("a directory that is not there, named as git names no repository", 2, "", "", "git cannot be asked", "--repo", "not a git repository")
	x.want("no repository", 1, ScopePending, ScopeLegacy, "is not a git work tree", "--repo", t.TempDir())
	x.want("a repository with no commit", 1, ScopePending, ScopeLegacy, "has no commit")
	// A history that git began to answer for and could not read is not a history with no stamp.
	for name, out := range map[string]base.Out{"a failure": {Exit: 128, Stderr: []byte("fatal: bad object HEAD\n")}, "a git that did not start": {Err: errors.New("no git")}} {
		x = scopeNew(t)
		x.record("scope_confirmed: confirmed", "scope_confirmed_cite: "+coverageSum(scopeAnswer.Body))
		repo(x, filepath.Join(x.w.Cwd, "work"), "2026-01-15T00:00:00Z", "0.66.0")
		x.want(name+", and before it", 1, ScopePending, ScopeLegacy, "predates the field", "--repo", "work")
		real := x.w.Run
		x.w.Run = func(c base.Cmd) base.Out {
			for _, a := range c.Argv {
				if a == "log" {
					return out
				}
			}
			return real(c)
		}
		x.want(name, 2, "", "", "the history of the version stamp in work cannot be read", "--repo", "work")
	}
	x = scopeNew(t)
	x.record("scope_confirmed: confirmed", "scope_confirmed_cite: none")
	x.put(record.OutputPath(x.w, record.HistoryAnswersName), "")
	x.want("no answer to date", 1, ScopePending, ScopeLegacy, "has no recorded time")
}

// scopeCopy puts a copy of the tree at from in to.
func scopeCopy(t *testing.T, from, to string) {
	t.Helper()
	if err := os.CopyFS(to, os.DirFS(from)); err != nil {
		t.Fatal(err)
	}
}

// scopeCommitted makes the directory at, which may hold files, a repository with one commit of them at date.
func scopeCommitted(m *basetest.Making, at, date string) error {
	if err := os.MkdirAll(at, 0o755); err != nil {
		return err
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A", "-f"}, {"commit", "-q", "--allow-empty", "-m", "x"}} {
		argv := append([]string{"git", "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)
		if out := m.World.Run(base.Cmd{Dir: at, Argv: argv, Env: []string{"GIT_AUTHOR_DATE=" + date, "GIT_COMMITTER_DATE=" + date}}); out.Err != nil || out.Exit != 0 {
			return fmt.Errorf("git %q in %s: %v %s", args, at, out.Err, out.Stderr)
		}
	}
	return nil
}

// scopeStamped writes the version stamp of each directory below dir.
func scopeStamped(dir string, below ...string) error {
	for _, b := range below {
		at := filepath.Join(dir, b, ".claude")
		if err := os.MkdirAll(at, 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(at, ".ai-dlc-version"), []byte("version: 0.660.0\n"), 0o644); err != nil {
			return err
		}
	}
	return nil
}

var (
	// scopeBared is an outer repository, one with an app below its top, and a bare clone of that one: a shape.
	scopeBared = basetest.Prepare(func(m *basetest.Making) error {
		outer, whole, bare := m.Place("outer"), m.Place("whole"), m.Place("bare")
		if err := errors.Join(scopeCommitted(m, outer, "2026-01-01T00:00:00Z"), scopeStamped(whole, "", "app")); err != nil {
			return err
		}
		if err := scopeCommitted(m, whole, "2026-01-15T00:00:00Z"); err != nil {
			return err
		}
		if out := base.Git(m.World, whole, "clone", "-q", "--bare", ".", bare); out.Err != nil || out.Exit != 0 {
			return fmt.Errorf("git clone --bare: %v %s", out.Err, out.Stderr)
		}
		return nil
	})

	// scopeLinked is a stamped repository, main, with a detached linked worktree of its commit: a shape.
	scopeLinked = basetest.Prepare(func(m *basetest.Making) error {
		main, linked := m.Place("main"), m.Place("linked")
		if err := scopeStamped(main, ""); err != nil {
			return err
		}
		if err := scopeCommitted(m, main, "2026-01-15T00:00:00Z"); err != nil {
			return err
		}
		if out := base.Git(m.World, main, "worktree", "add", "-q", "--detach", linked); out.Err != nil || out.Exit != 0 {
			return fmt.Errorf("git worktree add: %v %s", out.Err, out.Stderr)
		}
		return nil
	})
)

func TestScopeDamagedRepository(t *testing.T) {
	// Each row damages a copy of its own; the repositories are prepared: an outer one, one with an app below its top, and a bare one.
	x := scopeNew(t)
	x.record("scope_confirmed: confirmed", "scope_confirmed_cite: "+coverageSum(scopeAnswer.Body))
	_, _, places := scopeBared.Copy(t)
	outer, whole, bare := places["outer"], places["whole"], places["bare"]
	for _, r := range []struct {
		name   string
		damage func(t *testing.T, dir string)
		asked  string
		exit   int
		says   string
	}{
		{"sound", func(*testing.T, string) {}, "", 1, "which owes it"},
		{"sound, from a project below its top", func(*testing.T, string) {}, "/app", 1, "which owes it"},
		{"a .git that may not be opened", func(t *testing.T, dir string) {
			t.Cleanup(func() { os.Chmod(dir+"/.git", 0o755) })
			os.Chmod(dir+"/.git", 0)
		}, "", 2, "git cannot be asked about"},
		{"an empty HEAD", func(t *testing.T, dir string) { mutatePut(t, dir+"/.git/HEAD", "", 0o644) }, "", 2, "git cannot be asked about"},
		{"an empty HEAD, from a project below its top", func(t *testing.T, dir string) { mutatePut(t, dir+"/.git/HEAD", "", 0o644) }, "/app", 2, "git cannot be asked about"},
		{"no objects", func(t *testing.T, dir string) { os.RemoveAll(dir + "/.git/objects") }, "", 2, "git cannot be asked about"},
		{"a .git file that leads nowhere", func(t *testing.T, dir string) {
			os.RemoveAll(dir + "/.git")
			mutatePut(t, dir+"/.git", "gitdir: gone\n", 0o644)
		}, "", 2, "git cannot be asked about"},
		{"a .git link that leads nowhere", func(t *testing.T, dir string) {
			os.RemoveAll(dir + "/.git")
			os.Symlink("gone", dir+"/.git")
		}, "", 2, "git cannot be asked about"},
		{"a directory that may not be opened", func(t *testing.T, dir string) {
			t.Cleanup(func() { os.Chmod(dir, 0o755) })
			os.Chmod(dir, 0)
		}, "", 2, "git cannot be asked about"},
	} {
		// Once with a sound repository around it, once with none.
		for _, around := range []bool{true, false} {
			top := t.TempDir()
			if around {
				scopeCopy(t, outer, top)
			}
			dir := filepath.Join(top, "work")
			scopeCopy(t, whole, dir)
			r.damage(t, dir)
			outcome := ScopeRefused
			if r.exit == 2 {
				outcome = ""
			}
			x.want(r.name, r.exit, outcome, "", r.says, "--repo", dir+r.asked)
		}
	}

	// A bare repository, whole and damaged, once with a sound repository around it and once with none.
	gone := func(names ...string) func(*testing.T, string) {
		return func(t *testing.T, dir string) {
			for _, n := range names {
				os.RemoveAll(filepath.Join(dir, n))
			}
		}
	}
	for _, r := range []struct {
		name   string
		damage func(t *testing.T, dir string)
		exit   int
		says   string
	}{
		{"a sound bare repository", gone(), 1, "which owes it"},
		{"a bare repository with an empty HEAD", func(t *testing.T, dir string) { mutatePut(t, dir+"/HEAD", "", 0o644) }, 2, "git cannot be asked about"},
		{"a bare repository with no HEAD", gone("HEAD"), 2, "git cannot be asked about"},
		{"a bare repository with no objects", gone("objects"), 2, "git cannot be asked about"},
		{"a bare repository with no refs", gone("refs"), 2, "git cannot be asked about"},
		{"a bare repository that may not be opened", func(t *testing.T, dir string) {
			t.Cleanup(func() { os.Chmod(dir, 0o755) })
			os.Chmod(dir, 0)
		}, 2, "git cannot be asked about"},
	} {
		for _, around := range []bool{true, false} {
			top := t.TempDir()
			if around {
				scopeCopy(t, outer, top)
			}
			dir := filepath.Join(top, "bare")
			scopeCopy(t, bare, dir)
			r.damage(t, dir)
			outcome := ScopeRefused
			if r.exit == 2 {
				outcome = ""
			}
			x.want(r.name, r.exit, outcome, "", r.says, "--repo", dir)
		}
	}

	// A directory that holds one name of a repository is none.
	plain := t.TempDir()
	mutatePut(t, filepath.Join(plain, "objects", "x"), "x", 0o644)
	x.want("a directory that holds objects alone", 1, ScopePending, ScopeLegacy, "is not a git work tree", "--repo", plain)
	x.w.FS = scopeNoLook{x.w.FS, "/refs"}
	x.want("a name of a repository that cannot be looked at", 2, "", "", errSpecFault.Error(), "--repo", plain)

	x = scopeNew(t)
	x.record("scope_confirmed: confirmed", "scope_confirmed_cite: "+coverageSum(scopeAnswer.Body))
	main, linked := filepath.Join(x.w.Cwd, "main"), filepath.Join(x.w.Cwd, "linked")
	scopeLinked.Copy(t, basetest.At("main", main), basetest.At("linked", linked))
	x.want("a linked worktree", 1, ScopeRefused, "", "which owes it", "--repo", "linked")
	x.want("a repository asked for in another case", 1, ScopeRefused, "", "which owes it", "--repo", scopeOtherCase(t, main))
	mutatePut(t, filepath.Join(x.w.Cwd, "plain"), "x", 0o644)
	x.want("a file", 2, "", "", "it is not a directory", "--repo", "plain")
	sound := x.w.FS
	x.w.FS = scopeNoLook{sound, "/main"}
	x.want("a directory that cannot be looked at", 2, "", "", errSpecFault.Error(), "--repo", "main")
	x.w.FS = sound
	x.want("a missing directory whose name repeats git's own words", 2, "", "", "git cannot be asked", "--repo", "x\nfatal: not a git repository")

	// What git says is shown on one line, and a git that did not start is named by its own error.
	real := x.w.Run
	for _, r := range []struct {
		name, verb, says string
		out              base.Out
	}{
		{"a first question that fails", "--git-dir", `one\nPASS: two`, base.Out{Exit: 128, Stderr: []byte("one\nPASS: two\n")}},
		{"a first question that does not start", "--git-dir", "no git", base.Out{Err: errors.New("no git")}},
		{"a second question that fails", "--show-toplevel", `one\nPASS: two`, base.Out{Exit: 128, Stderr: []byte("one\nPASS: two\n")}},
		{"a second question that does not start", "--show-toplevel", "no git", base.Out{Err: errors.New("no git")}},
		{"a tree that is not there", "--show-toplevel", "no such file", base.Out{Stdout: []byte("/nowhere/at/all\n")}},
		{"a history that fails", "log", `one\nPASS: two`, base.Out{Exit: 128, Stderr: []byte("one\nPASS: two\n")}},
	} {
		var said strings.Builder
		x.w.Stdout, x.w.Stderr = &said, &said
		x.w.Run = func(c base.Cmd) base.Out {
			for _, a := range c.Argv {
				if a == r.verb {
					return r.out
				}
			}
			return real(c)
		}
		res := Scope(x.w, []string{"--repo", "main"})
		if res.Exit != 2 || !strings.Contains(said.String(), r.says) || strings.Contains(said.String(), "\nPASS: two") || strings.Contains(said.String(), "<nil>") {
			t.Errorf("%s: exit %d %q", r.name, res.Exit, said.String())
		}
	}

	// With no `.git` above it: a git that fails for another reason, and a `.git` that cannot be looked at.
	out := t.TempDir()
	x.w.Run = func(c base.Cmd) base.Out {
		for _, a := range c.Argv {
			if a == "--git-dir" {
				return base.Out{Exit: 128, Stderr: []byte("fatal: another reason: 'not a git repository'\n")}
			}
		}
		return real(c)
	}
	if exit, said := specSaid(x.w, Scope, []string{"--repo", out}); exit != 2 || !strings.Contains(said, "another reason") {
		t.Errorf("a git that fails for another reason: exit %d %q", exit, said)
	}
	x.w.Run = real
	mutatePut(t, filepath.Join(out, ".claude", ".ai-dlc-version"), "version: 0.660.0\n", 0o644)
	gitCommit(t, out, "2026-01-15T00:00:00Z")
	x.w.FS = scopeNoLook{x.w.FS, "/.git"}
	if exit, said := specSaid(x.w, Scope, []string{"--repo", out}); exit != 2 || !strings.Contains(said, errSpecFault.Error()) {
		t.Errorf("a .git that cannot be looked at: exit %d %q", exit, said)
	}

	// The directory of a history that fails is shown quoted.
	x = scopeNew(t)
	x.record("scope_confirmed: confirmed", "scope_confirmed_cite: "+coverageSum(scopeAnswer.Body))
	x.put(filepath.Join(x.w.Cwd, specEsc, "x"), "x")
	gitCommit(t, filepath.Join(x.w.Cwd, specEsc), "2026-01-15T00:00:00Z")
	real = x.w.Run
	x.w.Run = func(c base.Cmd) base.Out {
		for _, a := range c.Argv {
			if a == "log" {
				return base.Out{Exit: 1}
			}
		}
		return real(c)
	}
	if exit, said := specSaid(x.w, Scope, []string{"--repo", specEsc}); exit != 2 || !strings.Contains(said, specEscShown) || strings.Contains(said, "\x1b") {
		t.Errorf("a history that fails in an odd directory: exit %d %q", exit, said)
	}
}

// scopeNoLook is a file layer that cannot look at one name.
type scopeNoLook struct {
	base.FS
	name string
}

func (f scopeNoLook) Lstat(p string) (base.Info, error) {
	if strings.HasSuffix(p, f.name) {
		return base.Info{}, errSpecFault
	}
	return f.FS.Lstat(p)
}

// scopeOtherCase is the path with its last name in capitals, or the path itself on a disk where that name
// opens nothing.
func scopeOtherCase(t *testing.T, path string) string {
	t.Helper()
	other := filepath.Join(filepath.Dir(path), strings.ToUpper(filepath.Base(path)))
	if _, err := os.Stat(other); err != nil {
		t.Logf("%s opens nothing here: the row of another case is not judged", other)
		return path
	}
	return other
}

func TestScopeTimed(t *testing.T) {
	was := scopeVerify
	t.Cleanup(func() { scopeVerify = was })
	var asked []string
	line := "TIMED-X the decision's own line"
	says := func(exit int, values map[string]string) {
		scopeVerify = func(w base.World, args []string) base.Result {
			asked = args
			w.Stdout.Write([]byte(line + "\nmore\n"))
			return base.Result{Exit: exit, Values: values}
		}
	}
	const none = "scope_deferred_items: none"
	for _, r := range []struct {
		name           string
		exit           int
		values         map[string]string
		want           int
		outcome, cause string
		text           string
	}{
		{"released", 0, map[string]string{"outcome": record.DecReleased, "shown": "2026-02-01T00:00:00.5Z"}, 0, ScopeConfirmed, "", "window from 2026-02-01T00:00:00Z"},
		{"answered with the confirmation", 1, map[string]string{"outcome": record.DecAnswered, "heading": "2026-02-03T00:00:00Z -- x", "reply": "Confirm scope S7 (Recommended)"}, 0, ScopeConfirmed, "", "window from 2026-02-03T00:00:00Z"},
		{"answered, then words", 1, map[string]string{"outcome": record.DecAnswered, "heading": "2026-02-03T00:00:00Z -- x", "reply": "Confirm scope S7", "after": "1, the first at T: no"}, 0, ScopeConfirmed, "", "Said after it was checked, and not recorded for this decision: 1, the first at T: no"},
		{"answered with something else", 1, map[string]string{"outcome": record.DecAnswered, "heading": "2026-02-03T00:00:00Z -- x", "reply": "Confirm scope S71"}, 1, ScopeRefused, "", "something other than 'Confirm scope S7'"},
		{"refused", 1, map[string]string{"outcome": record.DecRefused}, 1, ScopeRefused, "", "does not release"},
		{"unverifiable", 2, map[string]string{"outcome": record.DecUnverifiable}, 1, ScopePending, ScopeUnverifiable, "could not be verified here"},
		{"unverifiable and closed", 1, map[string]string{"outcome": record.DecUnverifiable}, 1, ScopeRefused, "", "does not release"},
		{"no outcome", 2, nil, 1, ScopeRefused, "", "does not release"},
		{"no outcome and no failure", 0, nil, 1, ScopeRefused, "", "does not release"},
	} {
		x := scopeNew(t)
		x.record("scope_confirmed: timed", "scope_confirmed_cite: DP-7-1", none)
		// No recorded answer is owed.
		os.Remove(record.OutputPath(x.w, record.HistoryAnswersName))
		says(r.exit, r.values)
		x.want(r.name, r.want, r.outcome, r.cause, r.text)
		if r.want == 0 && strings.Contains(x.said, "\nmore\n") {
			t.Errorf("%s: the decision's own lines were printed", r.name)
		}
	}

	// The first of those lines is quoted when it would end this check's own.
	for text, want := range map[string]string{"TIMED-X a\u2028b": `"TIMED-X a\u2028b"`, "TIMED-X a\tb": "TIMED-X a\tb"} {
		line = text
		for _, r := range []struct {
			exit, want     int
			outcome, cause string
			word, says     string
		}{
			{0, 0, ScopeConfirmed, "", record.DecReleased, "released this scope (" + want + ")."},
			{1, 1, ScopeRefused, "", record.DecRefused, "does not release this sprint's scope: " + want + "\n"},
			{2, 1, ScopePending, ScopeUnverifiable, record.DecUnverifiable, "could not be verified here: " + want + "\n"},
		} {
			x := scopeNew(t)
			x.record("scope_confirmed: timed", "scope_confirmed_cite: DP-7-1", none)
			says(r.exit, map[string]string{"outcome": r.word, "shown": "2026-02-01T00:00:00Z"})
			x.want(text+", "+r.word, r.want, r.outcome, r.cause, r.says)
		}
	}

	x := scopeNew(t)
	x.record("scope_confirmed: timed", "scope_confirmed_cite: DP-7-1", "scope_deferred_items: none", "scope_deferred_items: [CO-S7-A, CO-S7-B]")
	says(0, map[string]string{"outcome": record.DecReleased, "shown": "2026-02-01T00:00:00Z"})
	x.want("bound", 0, ScopeConfirmed, "", "PASS", "--escalations", "in/pending.md")
	want := []string{"DP-7-1", "--release", "Confirm", "scope", "S7", coverageSum(scopeAsk.Body), "--also", "CO-S7-A", "--also", "CO-S7-B", "--pending", "in/pending.md", "--pending", "in/pending-archive.md"}
	if !reflect.DeepEqual(asked, want) {
		t.Errorf("asked %q\nwant  %q", asked, want)
	}

	for name, fields := range map[string][]string{
		"no cite":      {"scope_confirmed: timed", none},
		"another cite": {"scope_confirmed: timed", "scope_confirmed_cite: DP-7", none},
		"a hash":       {"scope_confirmed: timed", "scope_confirmed_cite: abc", none},
	} {
		asked = nil
		x := scopeNew(t)
		x.record(fields...)
		x.want(name, 1, ScopeRefused, "", "which needs scope_confirmed_cite: DP-<s>-<n>")
		if asked != nil {
			t.Errorf("%s: the decision was asked for", name)
		}
	}

	// The check of a decision itself: no entry names this one, so it releases nothing.
	scopeVerify = was
	x = scopeNew(t)
	x.record("scope_confirmed: timed", "scope_confirmed_cite: DP-7-1", none)
	x.want("no such decision", 1, ScopeRefused, "", "TIMED-NO-ENTRY")
}

// The timed form through the check of a decision itself; only the steering check is a stand-in.
func TestScopeTimedThroughTheDecision(t *testing.T) {
	entry := func(window string) string {
		return "## [note DP-7-1] [lead] - 2026-12-01T10:00:00Z\n" + scopeStatus + "DECIDED_AUTONOMOUSLY\n**Decision/Question:** source: recommendation, a decision\n**Filed at step:** implementation\n\n" +
			"**Veto window:** open \u2014 " + window + "\n**Proceeds at:** 2026-12-01T10:35Z\n\n"
	}
	const none = "scope_deferred_items: none"
	for _, c := range []struct {
		name, field, pending, archive string
		exit                          int
		says                          string
	}{
		{"an entry in the live file", none, entry("DP-7-1"), "", 0, "PASS  scope_confirmed: timed"},
		{"an entry in the archive", none, "# P\n", entry("DP-7-1"), 0, "PASS  scope_confirmed: timed"},
		{"an entry in the archive with a NUL byte", none, "# P\n", entry("\x00DP-7-1"), 2, "-archive.md holds a NUL byte"},
		{"a NUL byte in the archive beside a live entry", none, entry("DP-7-1"), "x\x00\n", 2, "-archive.md holds a NUL byte"},
		{"an entry in the live file with a NUL byte", none, entry("\x00DP-7-1"), "", 2, "holds a NUL byte"},
		{"an id the decision does not name", "*scope_deferred_items* : [CO-S7-X]\n- " + none, entry("DP-7-1"), "", 1, "does not release this sprint's scope"},
		{"the same id behind a wide blank", "*scope_deferred_items*\u3000: [CO-S7-X]\n- " + none, entry("DP-7-1"), "", 2, "a blank outside ASCII stands before its colon"},
	} {
		x := scopeNew(t)
		home := t.TempDir()
		x.ctl.SetEnv("HOME", home)
		x.ctl.SetEnv("CLAUDE_CODE_SESSION_ID", "s-1")
		x.put(filepath.Join(home, ".claude", "projects", record.TranscriptSlug(x.w.Root), "s-1.jsonl"), "{}\n")
		shown := "Confirm scope S7 " + coverageSum(scopeAsk.Body)
		basetest.Stub(t, record.DecSteeringVerb, func(w base.World, args []string) base.Result {
			for i := 0; i+1 < len(args); i++ {
				if args[i] == "--binds-badged" && !strings.Contains(shown, args[i+1]) {
					return base.Result{Exit: 1, Values: map[string]string{"answer": "NOMATCH-UNBOUND " + args[i+1]}}
				}
			}
			return base.Result{Values: map[string]string{"answer": "MATCH 2026-12-01T10:00:00Z 2026-12-01T10:35:00Z 2026-12-01T10:36:00Z"}}
		})
		x.record("scope_confirmed: timed", "scope_confirmed_cite: DP-7-1", c.field)
		x.put(record.DecPendingPaths(x.w)[0], c.pending)
		if c.archive != "" {
			x.put(record.DecPendingPaths(x.w)[1], c.archive)
		}
		outcome := map[int]string{0: ScopeConfirmed, 1: ScopeRefused}[c.exit]
		x.want(c.name, c.exit, outcome, "", c.says)
	}
}

func TestScopeFileErrors(t *testing.T) {
	x := scopeNew(t)
	r := &scopeRun{w: x.w}
	if ok, err := r.file(filepath.Join(x.w.Root, "none")); ok || err != nil {
		t.Errorf("nothing there: %v %v", ok, err)
	}
	if ok, err := r.file(x.w.Root); ok || err == nil || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a directory: %v %v", ok, err)
	}
}
