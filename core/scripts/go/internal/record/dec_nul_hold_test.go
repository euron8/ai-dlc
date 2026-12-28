package record

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// decNulReply is the operator's "stop", tagged by the capture hook, before the act.
func decNulReply(tag string) string {
	return DecHistFormat(DecHistEntry{Heading: "2030-01-02T02:30:00Z -- (none)", Before: []string{"- Session: s-1"}, After: []string{"- Pending decision: " + tag}, Body: "stop"})
}

// A NUL hides neither the operator's reply nor the line that reversed the decision, whichever verb asks.
func TestDecNULHolds(t *testing.T) {
	x := newDec(t)
	x.session()
	const requests, act = "_bmad-output/operator-requests-history.md", "true"
	x.put("_bmad-output/implementation-artifacts/gate-metrics.jsonl", "{\"ts\":\"2030-01-01T00:00:00Z\"}\n")
	for verb, c := range map[string]struct {
		lines []string
		args  []string
	}{
		DecVerifyVerb:  {[]string{"**Proceeded:** 2030-01-02T03:01:00Z"}, []string{"DP-7-1", "--dir", x.dir, "--release", "HOLD", "key"}},
		DecProceedVerb: {nil, []string{"DP-7-1", "--dir", x.dir, "--release", "HOLD", "key"}},
		DecPreActVerb:  {decAct(act), []string{"DP-7-1", "--", act}},
		DecArmVerb:     {decAct(act), []string{"--dir", x.dir}},
	} {
		for _, k := range []struct {
			name, tag, line string
			held            string // what the answer says; "" for a release
		}{
			{"a reply to another decision", "\x00DP-7-12", "", ""},
			{"a reply", "DP-7-1", "", "TIMED-ANSWERED"},
			{"a reply with a NUL before the id", "\x00DP-7-1", "", "TIMED-ANSWERED"},
			{"a reply with a NUL in the id", "DP-7\x00-1", "", "TIMED-ANSWERED"},
			{"another line after a NUL", "DP-9-9", "\x00**Note:** 2030-01-02T03:00:00Z no", ""},
			{"a Reversed line", "DP-9-9", "**Reversed:** 2030-01-02T03:00:00Z no", "TIMED-REVERSED"},
			{"a Reversed line after a NUL", "DP-9-9", "\x00**Reversed:** 2030-01-02T03:00:00Z no", "TIMED-REVERSED"},
			{"a Reversed line with a NUL in its label", "DP-9-9", "**Rever\x00sed:** 2030-01-02T03:00:00Z no", "TIMED-REVERSED"},
			{"a label quoted in a line", "DP-9-9", "\x00see **Reversed:**", ""},
		} {
			lines := c.lines
			if k.line != "" {
				lines = append(append([]string{}, lines...), k.line)
			}
			x.seed(lines)
			x.put(requests, decNulReply(k.tag))
			r, out, _ := x.run(verb, c.args...)
			for _, f := range r.Findings {
				out += f.Text
			}
			if verb == DecArmVerb && k.name == "a Reversed line" {
				// This verb passes over a reversed decision, and over none that is reversed past a NUL alone.
				if r.Exit != 0 || !strings.Contains(out, "EXAMINED NOTHING") {
					t.Errorf("%s, %s: exit %d %q", verb, k.name, r.Exit, out)
				}
				continue
			}
			if (r.Exit != 0) != (k.held != "") || !strings.Contains(out, k.held) {
				t.Errorf("%s, %s: exit %d %q, want %q", verb, k.name, r.Exit, out, k.held)
			}
		}
	}
}

// A reply that only the NUL-free reading finds before the act answers with no words: a later reply, which alone comes too
// late, does not lend it its own.
func TestDecNULReplyLendsNoWords(t *testing.T) {
	later := DecHistFormat(DecHistEntry{Heading: "2030-01-02T03:20:00Z -- (none)", Before: []string{"- Session: s-1"}, After: []string{"- Pending decision: DP-7-1"}, Body: "HOLD key"})
	for _, c := range []struct {
		name, text, match string
		outcome, reply    string
	}{
		{"the later reply alone", later, "", DecRefused, ""},
		{"a plain one before the act", decNulReply("DP-7-1") + later, "", DecAnswered, "HOLD key"},
		{"one with a NUL before the act", decNulReply("\x00DP-7-1") + later, "", DecAnswered, ""},
		{"too early, a plain one", decNulReply("DP-7-1") + later, "NOMATCH-EARLY x", DecAnswered, "HOLD key"},
		{"too early, one with a NUL", decNulReply("\x00DP-7-1") + later, "NOMATCH-EARLY x", DecAnswered, ""},
	} {
		x := newDec(t)
		if c.match != "" {
			x.answer = func(int, []string) base.Result {
				return base.Result{Exit: 1, Values: map[string]string{"answer": c.match, "blocks": "2030-01-02T02:00:00Z 2030-01-02T03:01:00Z"}}
			}
		}
		x.seed([]string{"**Proceeded:** 2030-01-02T03:01:00Z"})
		x.put("_bmad-output/operator-requests-history.md", c.text)
		if r, out := x.verify("--release", "HOLD", "key"); r.Exit != 1 || r.Values["outcome"] != c.outcome || r.Values["reply"] != c.reply {
			t.Errorf("%s: exit %d %q %q", c.name, r.Exit, r.Values, out)
		}
	}
}

// A decision whose act cannot be undone and that has no release is refused by arm with a Reversed line past a NUL too: a
// plain one beside it, in either order, passes it over.
func TestDecArmReversedPastANUL(t *testing.T) {
	const past, plain = "\x00**Reversed:** 2030-01-02T03:00:00Z no", "**Reversed:** 2030-01-02T03:00:00Z no"
	for _, c := range []struct {
		lines []string
		exit  int
	}{{nil, 1}, {[]string{past}, 1}, {[]string{plain}, 0}, {[]string{past, plain}, 0}, {[]string{plain, past}, 0}} {
		x := newDec(t)
		x.answer = func(int, []string) base.Result { return decSays(1, "NOMATCH-NO-HEADING x") }
		x.put("_bmad-output/implementation-artifacts/gate-metrics.jsonl", "{\"ts\":\"2030-01-01T00:00:00Z\"}\n")
		x.seed(append(decAct("true"), c.lines...))
		if r, out, _ := x.run(DecArmVerb, "--dir", x.dir); r.Exit != c.exit || strings.Contains(out, "EXAMINED NOTHING") != (c.exit == 0) {
			t.Errorf("%q: exit %d %q", c.lines, r.Exit, out)
		}
	}
	// The newest entry that names a route is not passed over for an older one.
	route := func(id, line string) string {
		return "## E " + id + "\n**Veto window:** closed - " + id + "\nROUTE retro S7\n" + line + "\n"
	}
	for line, want := range map[string]string{past: "DP-7-2", plain: "DP-7-1", "": "DP-7-2"} {
		if e, ok := DecEntryRoute(DecEntriesParse("f", []byte(route("DP-7-1", "")+route("DP-7-2", line))), "retro", "7"); !ok || e.ID != want {
			t.Errorf("%q: the route is %q, want %s", line, e.ID, want)
		}
	}
}

// What only the reading with the NULs dropped finds holds a decision and never releases one: it takes no reply away that
// the plain reading finds, it changes none of their words, and a reply that it adds comes with no words to act on.
func TestDecNULReadingOnlyHolds(t *testing.T) {
	basetest.Beside(t)
	const id = "DP-7-1"
	for _, c := range []struct {
		text  string
		plain int
		added int
	}{
		{decNulReply(id), 1, 0},
		{decNulReply(id + "\x00x"), 1, 0},
		{decNulReply("\x00" + id), 0, 1},
		{decNulReply("DP-7-12"), 0, 0},
		{decNulReply(id) + strings.Replace(decNulReply(id), "s-1", "s-1\x00", 1), 1, 1}, // a second copy, no quote by its bytes
		{decNulReply("DP-7-1\x002"), 1, 0},
		{decNulReply(id) + strings.Replace(decNulReply("\x00"+id), "02:30", "02:40", 1), 1, 1},
		{strings.Replace(decNulReply(id), "- Session: s-1", "- Session: \x00s-1", 1), 1, 0},
		{strings.Replace(decNulReply(id), "\nstop\n", "\nst\x00p\n", 1), 1, 0},
	} {
		h := decHistsOf([]byte(c.text), nil)
		plain, all := decHistory(decHists{Requests: h.Requests, Any: true}, id, "", "", false), decHistory(h, id, "", "", false)
		if len(plain) != c.plain || len(all) != c.plain+c.added {
			t.Errorf("%q: the plain reading %d, both %d, want %d and %d more", c.text, len(plain), len(all), c.plain, c.added)
			continue
		}
		for i, r := range all {
			if i < len(plain) && strings.Join(r.Body, "|") != strings.Join(plain[i].Body, "|") || i >= len(plain) && len(r.Body) != 0 {
				t.Errorf("%q: reply %d reads %q", c.text, i, r.Body)
			}
		}
		// The newest reply is the plain reading's own wherever that one is the last.
		if got := decHistory(h, id, "", "", true); len(got) != min(1, len(all)) || c.added == 0 && c.plain == 1 && len(got[0].Body) == 0 {
			t.Errorf("%q: the newest is %+v", c.text, got)
		}
	}
}
