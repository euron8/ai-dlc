package record

import (
	"strconv"
	"strings"
	"testing"
)

// A line of a decision's entry ends at a NUL, as awk ends it in the shell program: no field takes what follows.
func TestDecEntryNUL(t *testing.T) {
	fields := map[string]func(DecEntry) string{
		"Status": func(e DecEntry) string { return e.Status }, "Veto window": func(e DecEntry) string { return e.ID },
		"Timed decision": func(e DecEntry) string { return e.Names }, "Filed at step": func(e DecEntry) string { return e.FiledStep },
		"Proceeds at": func(e DecEntry) string { return e.ProceedsAt }, "Reversed": func(e DecEntry) string { return e.Reversed },
		"Proceeded": func(e DecEntry) string { return e.Proceeded }, "Irreversible act": func(e DecEntry) string { return e.Act },
		"Act performer": func(e DecEntry) string { return e.Performer }, "Reversible": func(e DecEntry) string { return e.Reversible },
		"Act check": func(e DecEntry) string { return e.ActCheck }, "Act result": func(e DecEntry) string { return e.ActResult },
		"Ships value": func(e DecEntry) string { return e.Ships }, "Late answer": func(e DecEntry) string { return strings.Join(e.LateAnswers, "|") },
		"Unbound": func(e DecEntry) string { return e.Unbound }, "Not taken": func(e DecEntry) string { return e.NotTaken },
		"Operator reply": func(e DecEntry) string { return e.Reply }, "Suppresses": func(e DecEntry) string { return e.Check },
	}
	// What a line with nothing before the NUL gives.
	bare := map[string]string{"Filed at step": "-", "Proceeds at": "-", "Reversed": "-", "Proceeded": "-", "Irreversible act": "-",
		"Act performer": "-", "Act check": "-", "Ships value": "-", "Unbound": "-"}
	for name, get := range fields {
		value := map[string]string{"Status": "OPEN", "Veto window": "DP-1-1", "Timed decision": "DP-1-1"}[name]
		if value == "" {
			value = "kept"
		}
		for _, c := range []struct{ line, want string }{
			{value + "\x00DP-2-2 CUT", value}, {value + " \x00", value}, {"\x00 DP-2-2 CUT", bare[name]}, {"\x00", bare[name]},
		} {
			e := DecEntriesParse("f", []byte("## k\x00cut\n**"+name+":** "+c.line+"\n"))[0]
			if got := get(e); got != c.want || e.Key != "k" {
				t.Errorf("%s %q: %q, want %q; key %q", name, c.line, got, c.want, e.Key)
			}
		}
	}
	filed := "## k\n**Filed at step:** deploy-validate.md\n**Reversible:** "
	if e := DecEntriesParse("f", []byte(filed+"\x00 git revert\n"))[0]; !DecEntryCannotUndo(e) {
		t.Errorf("an undo command after a NUL counts: %q", e.Reversible)
	}
	if e := DecEntriesParse("f", []byte(filed+"git revert\n"))[0]; DecEntryCannotUndo(e) {
		t.Error("an undo command does not count")
	}
	if _, ok := DecEntryRoute(DecEntriesParse("f", []byte("## k\n**Veto window:** DP-1-1\n\x00ROUTE retro S5\n")), "retro", "5"); ok {
		t.Error("a route after a NUL counts")
	}
	// The writer finds the entry the reader reads.
	text := "## a\n**Veto window:** \x00 DP-1-1\n## b\n**Veto window:** DP-1-1\n"
	if out, ok := DecEntryInsert([]byte(text), "DP-1-1", "x"); !ok || string(out) != text+"x\n" {
		t.Errorf("insert: %v %q", ok, out)
	}
}

// The operator's reply is seen when a line that gives its entry its shape holds a NUL.
func TestDecReplyNUL(t *testing.T) {
	const id, answer = "DP-1-1", " -- AskUserQuestion"
	entry := func(minute, end, before, body string) string {
		return DecHistFormat(DecHistEntry{Heading: "2026-12-26T10:" + minute + ":00Z" + end, Before: []string{before}, Body: body})
	}
	tag := "- Pending decision: " + id
	first, reply := entry("01", " -- typed", "- Pending decision: DP-9-9", "yes"), entry("02", " -- typed", tag, "no")
	swap := func(s, old, new string) string {
		if !strings.Contains(s, old) {
			t.Fatalf("%q is not in %q", old, s)
		}
		return strings.Replace(s, old, new, 1)
	}
	own := entry("02", answer, "- Question: which?", "a\n```\n"+id+": no")
	for _, c := range []struct {
		name            string
		requests, other string
		answers         bool // requests is the answers history and other the requests one
		body            string
		fields          int
	}{
		{"plain", first + reply, "", false, "no", 3},
		{"the tag line", first + swap(reply, tag, tag+"\x00x"), "", false, "no", 3},
		{"another id cut short", first + swap(reply, tag, tag+"5\x00"), "", false, "", 0},
		{"the opening fence", swap(own, "```text", "```text\x00x"), "", true, "a|```|" + id + ": no", 3},
		{"the count", swap(own, "\n- SHA256", "\x00\n- SHA256"), "", true, "a|```|" + id + ": no", 3},
		{"the closing fence before", swap(first, "yes\n```", "yes\n```\x00") + reply, "", false, "no", 3},
		{"the closing fence of a wrong count", swap(swap(first, "- Bytes: 3", "- Bytes: 4"), "yes\n```", "yes\n```\x00") + reply, "", false, "no", 3},
		{"its own closing fence", first + swap(reply, "no\n```", "no\n```\x00"), "", false, "no", 3},
		{"an answer copied in the requests", swap(own, answer, answer+"\x00"), swap(own, answer, answer+"\x00"), true, "a|```|" + id + ": no", 3},
	} {
		var other []byte
		if c.other != "" {
			other = []byte(c.other)
		}
		list := DecHistParse([]byte(c.requests), other, c.answers).Entries
		h := decHists{Requests: list}
		if c.answers {
			h = decHists{Answers: list}
		}
		got := decHistory(h, id, "", "", false)
		if c.body == "" {
			if len(got) != 0 {
				t.Errorf("%s: %+v", c.name, got)
			}
			continue
		}
		if len(got) == 0 || strings.Join(got[len(got)-1].Body, "|") != c.body {
			t.Errorf("%s: %+v, want %q", c.name, got, c.body)
			continue
		}
		if last := list[len(list)-1]; last.Malformed || len(last.Fields) != c.fields {
			t.Errorf("%s: malformed %v, fields %q", c.name, last.Malformed, last.Fields)
		}
	}
	// A reply every reading finds is there once, and one the others find with other words is there again with none.
	for body, want := range map[string]int{"no": 1, "no\x00x": 1, "a\x00\n" + decTestFence + "\nno": 2} {
		text := first + entry("02", " -- typed", tag+"\x00x", body)
		if got := decHistory(decHistsOf([]byte(text), nil), id, "", "", false); len(got) != want || len(got[want-1].Body) == 0 != (want == 2) {
			t.Errorf("%q: %+v, want %d", body, got, want)
		}
	}
	// A reply with text after a NUL is not the literal alone.
	if decAgrees([]string{"A\x00 but wait"}, id, []string{"A"}) || !decAgrees([]string{"A"}, id, []string{"A"}) {
		t.Error("the literal is not told from a longer reply")
	}
}

// The verbs hold where the shell program holds for a NUL.
func TestDecNULVerbs(t *testing.T) {
	x := newDec(t)
	x.seed(nil, decEntryText("## E 9\x00 no", "**Status:** RESOLVED"))
	if r, out, _ := x.run(DecProceedVerb, "DP-7-1", "--dir", x.dir, "--release", "RESOLVE", "E 9"); r.Exit != 1 || !strings.Contains(out, "TIMED-UNBOUND") || strings.Contains(x.get(x.pending), "Proceeded") {
		t.Errorf("a header named short of its NUL: exit %d %q", r.Exit, out)
	}

	const at, at2 = "2030-01-02T02:30:00Z", "2030-01-02T02:40:00Z"
	swap := func(s, old, new string) string {
		if !strings.Contains(s, old) {
			t.Fatalf("%q is not in %q", old, s)
		}
		return strings.Replace(s, old, new, 1)
	}
	req := func(body string) string {
		return DecHistFormat(decReqEntry(at, "(none)", body, "- Pending decision: DP-9-9"))
	}
	ans := func(at, body string) string { return DecHistFormat(decAnsEntry(at, "which?", body)) }
	quoted, fine := req("a\x00\nDP-7-1: no"), req("fine")
	typed := func(at, body string) string {
		return DecHistFormat(DecHistEntry{Heading: at + " -- typed", Before: []string{"- Session: s"}, Body: body})
	}
	inner := typed("2030-01-02T02:20:00Z", "DP-7-1: no")
	long := "a\x00x\n```\n" + inner + "b"
	short := swap(typed("2030-01-02T02:10:00Z", long), "- Bytes: "+strconv.Itoa(len(long)), "- Bytes: "+strconv.Itoa(len(long)-2))
	quotedOwn := DecHistFormat(decReqEntry(at, "(none)", "b\n\x00c\nDP-7-1: no", "- Pending decision: DP-9-9"))
	for _, c := range []struct {
		name, requests, answers string
		exit                    int
	}{
		{"no reply", "", ans(at, "a\nno"), 0},
		{"a reply", "", ans(at, "a\nDP-7-1: no"), 1},
		{"a NUL and a fence in the body, the true count", "", ans(at, "a\x00x\n```\nDP-7-1: no"), 1},
		{"the count the shell takes", "", swap(ans(at, "a\x00x\n```\nDP-7-1: no"), "- Bytes: 18", "- Bytes: 16"), 1},
		{"a fence with a NUL in the body", "", swap(ans(at, "a\n```\x00x\nDP-7-1: no"), "- Bytes: 18", "- Bytes: 16"), 1},
		{"a quoted entry that holds a NUL", quoted, ans(at2, "see\n"+quoted+"ok"), 1},
		{"a quoted entry of this decision, its count short to the shell", quotedOwn, ans(at2, "see\n"+quotedOwn+"no"), 1},
		{"the NUL in the other history alone", short, ans(at2, "see\n"+inner+"ok"), 1},
		{"a wrong count, and a quote with a NUL put in", fine, swap(ans(at2, "see\n"+swap(fine, "\nfine\n", "\nfine\x00x\n")+"DP-7-1: no"), "- Bytes: ", "- Bytes: 9"), 1},
	} {
		x.seed([]string{"**Proceeded:** 2030-01-02T03:01:00Z"})
		x.put("_bmad-output/operator-requests-history.md", c.requests)
		x.put("_bmad-output/operator-answers-history.md", c.answers)
		if r, out := x.verify("--release", "HOLD", "key"); r.Exit != c.exit || (c.exit == 1) != strings.Contains(out, "TIMED-ANSWERED") {
			t.Errorf("%s: exit %d %q", c.name, r.Exit, out)
		}
	}

	x.put("_bmad-output/operator-requests-history.md", "")
	x.put("_bmad-output/operator-answers-history.md", "")
	x.seed([]string{"**Irreversible act:** rm x", "**Act performer:** lead"})
	x.put("_bmad-output/implementation-artifacts/gate-metrics.jsonl", "{\"ts\":\"2030-01-01T00:00:00Z\"}\n{\"gate\":\"x\x00\",\"ts\":\"2031-01-01T00:00:00Z\"}\n")
	if r, out, _ := x.run(DecArmVerb, "--dir", x.dir); strings.Contains(out, "EXAMINED NOTHING") {
		t.Errorf("a decision was hidden by a later time after a NUL: exit %d %q", r.Exit, out)
	}
}
