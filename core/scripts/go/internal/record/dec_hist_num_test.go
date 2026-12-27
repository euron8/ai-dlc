package record

import (
	"strconv"
	"strings"
	"testing"
)

// decNumQuote is an entry whose body holds the line was, and that entry repeated whole with the line is there.
func decNumQuote(was, is string) (first, quote string) {
	body := func(l string) string { return "go now\n" + l + "\nplease on DP-7-1" }
	first = DecHistFormat(decReqEntry("2030-01-02T01:00:00Z", "(none)", body(was)))
	return first, strings.Replace(strings.TrimSuffix(first, "\n"), body(was), body(is), 1)
}

// An entry repeated with a number written another way is a quote where the shell's awk takes the two lines for the
// same number, and the operator's own words where it does not. Each answer is the one that awk gave.
func TestDecHistNumberLines(t *testing.T) {
	for _, c := range []struct {
		was, is string
		quoted  bool
	}{
		{"5.0", "5.0", true}, {"abc", "abc", true}, {"abc", "abd", false}, {"5", "6", false}, {"", " ", false},
		{"5.0", "5.", true}, {"5.0", "5..0", false}, {"0.5", ".5", true}, {"0.0", ".", false},
		{"010", "+10", true}, {"10", "+ 10", false}, {"-7", "-7.0", true}, {"7", "-7", false}, {"0", "-0", true}, {"5", "--5", false},
		{"100", "1e2", true}, {"100", "1.E+2", true}, {"100", "1e2.0", false}, {"5", "5e", false}, {"5", "5e+", false},
		{"16", "0x10", true}, {"16", "0X10", true}, {"16", "0x1p4", true}, {"0.5", "0x.8", true}, {"0", "0x", false}, {"16", "0x1p", false}, {"16", "0x1g", false},
		{"1000", "1_000", false}, {"16", "0x1_0", false}, {"16", "0x1_0p0", false}, {"1000", "1,000", false}, {"5", "0b101", false}, {"5", "5f", false},
		{"7", " 7", true}, {"7", "\t\v\f\r 7", true}, {"7", "7 \t\r", true}, {"7", "7\v", false}, {"7", "7\f", false}, {"7", "7 x", false},
		{"7", "\u00a07", false}, {"7", "7\u00a0", false}, {"7", "\u0667", false}, {"7", "7\xff", false},
		{"9007199254740993", "9007199254740992", true}, {"9007199254740994", "9007199254740992", false},
		{"-inf", "-Infinity", true}, {"-inf", "-5", false}, {"inf", "+inf", false}, {"inf", "infinity", false}, {"-inf", "-infinit", false},
		{"1e400", "1e401", false}, {"-1e400", "-inf", false}, {"1e-400", "0", false}, {"0e-400", "0", true}, {"1e-310", "1.0e-310", false}, {"1e-307", "10e-308", true},
		// Beside "nan" every number is quoted: the least normal number, what lies below it, and what rounds up to it.
		{"nan", "2.2250738585072011e-308", false}, {"nan", "2.2250738585072012e-308", true}, {"nan", "-2.2250738585072012e-308", false}, {"nan", "-2.2250738585072013e-308", true},
		{"nan", "-2.225073858507201136e-308", false}, {"nan", "-2.2250738585072011361e-308", true}, {"nan", "-2.225073858507201137e-308", false}, {"nan", "-2.2250738585072012609e-308", false}, {"nan", "-2.225073858507201261e-308", true},
		{"nan", "-22.250738585072012e-309", false}, {"nan", "-0.022250738585072013e-306", true},
		{"nan", "0x1p-1074", true}, {"nan", "0x1p-1075", false}, {"0", "0x1p-1075", false}, {"nan", "0x3p-1074", true}, {"nan", "0x1.8p-1074", false},
		{"nan", "0x0.0001p-1058", true}, {"nan", "0x0.0001p-1059", false}, {"nan", "0x10p-1078", true}, {"nan", "0x2p-1075", true}, {"nan", "0x2p-1076", false}, {"nan", "0x0.fffffffffffff8p-1022", true}, {"nan", "0x0p-9999", true}, {"nan", "0x1p-99999999999999999999", false},
		{"nan", "3", true}, {"-nan", "NaN", true}, {"nan(x y)", "3", true}, {"nan(", "3", false}, {"nan(a)b)", "3", false}, {"nan", "inf", false}, {"nan", "abc", false}, {"nanx", "3", false},
		{"5.0", "5.\x00x", true}, {"abc", "abc\x00x", true}, {"abc", "ab\x00c", false}, {"5", "\x005", false},
	} {
		for _, turn := range [][2]string{{c.was, c.is}, {c.is, c.was}} {
			first, quote := decNumQuote(turn[0], turn[1])
			// A stored entry whose body holds a NUL is shorter than its count to awk: malformed, it is no entry to quote.
			quoted := c.quoted && !strings.Contains(turn[0], "\x00")
			reply := DecHistFormat(decReqEntry("2030-01-02T02:00:00Z", "(none)", "mine\n"+quote+"mine too"))
			es := DecHistParse([]byte(first+reply), nil, false).Entries
			if len(es) != 2 {
				t.Fatalf("%q as %q: %d entries", turn[0], turn[1], len(es))
			}
			if own, _ := decLinesOf(es[1]); (strings.Join(own, "|") == "mine|mine too") != quoted {
				t.Errorf("%q as %q: own lines %q, want a quote: %v", turn[0], turn[1], own, quoted)
			}
		}
	}
}

// Every place an entry can be repeated takes the same lines for the same.
func TestDecHistNumberQuotePlaces(t *testing.T) {
	for _, c := range []struct {
		is     string
		quoted bool
	}{{"5.", true}, {"6", false}} {
		first, quote := decNumQuote("5.0", c.is)
		n := 2
		if c.quoted {
			n = 1
		}
		if got := len(DecHistParse([]byte(first+quote+"\n"), nil, false).Entries); got != n {
			t.Errorf("%q where an entry would stand: %d entries, want %d", c.is, got, n)
		}
		own := 0
		for _, l := range DecOwnWords([]byte("mine\n"+quote+"mine too\n"), []byte(first), nil) {
			if !l.Quoted {
				own++
			}
		}
		if (own == 2) != c.quoted {
			t.Errorf("%q in a message: %d own lines", c.is, own)
		}
		bad := strings.Replace(DecHistFormat(decReqEntry("2030-01-02T02:00:00Z", "(none)", quote+"mine")), "- Bytes: ", "- Bites: ", 1)
		es := DecHistParse([]byte(first+bad), nil, false).Entries
		if last := es[len(es)-1]; (strings.HasSuffix(last.Body, "mine") && last.Malformed) != c.quoted {
			t.Errorf("%q in a malformed entry: %+v", c.is, last)
		}
	}
}

// A copy that the shell takes for a quote and a comparison of bytes does not holds the decision it names, and gives
// none of its entry on as the operator's words. It takes the place of a real reply of another entry that
// is no later. Only a copy repeated byte for byte answers nothing.
func TestDecHistNumberQuoteAnswers(t *testing.T) {
	const at, earlier, words = "2030-01-02T02:30:00Z", "2030-01-02T02:20:00Z", "Confirm it"
	x := newDec(t)
	x.seed([]string{"**Proceeded:** 2030-01-02T03:01:00Z"})
	for _, c := range []struct {
		name, is, before, time, line, reply string
		exit                                int
	}{
		{"byte for byte", "5.0", "", "", decTestMatch, "", 0},
		{"another way of the same number", "5.", "", "", "TIMED-ANSWERED " + at, "", 1},
		{"another number", "6", "", "", "TIMED-ANSWERED " + at, words, 1},
		{"the same number after a real reply", "5.", "hold it", earlier, "TIMED-ANSWERED " + at, "", 1},
		{"byte for byte after a real reply", "5.0", "hold it", earlier, "TIMED-ANSWERED 2030-01-02T02:20:00Z", "hold it", 1},
		{"another number after a real reply", "6", "hold it", earlier, "TIMED-ANSWERED " + at, words, 1},
		{"the same number beside a real reply of that time", "5.", "hold it", at, "TIMED-ANSWERED " + at, "", 1},
		{"byte for byte beside a real reply of that time", "5.0", "hold it", at, "TIMED-ANSWERED " + at, "hold it", 1},
	} {
		first, quote := decNumQuote("5.0", c.is)
		answers := ""
		if c.before != "" {
			answers = DecHistFormat(decAnsEntry(c.time, "DP-7-1: which?", c.before))
		}
		x.put("_bmad-output/operator-requests-history.md", first)
		x.put("_bmad-output/operator-answers-history.md", answers+DecHistFormat(decAnsEntry(at, "which?", words+"\n"+strings.TrimSuffix(quote, "\n"))))
		r, out := x.verify(decHold...)
		if r.Exit != c.exit || !strings.HasPrefix(out, c.line) || !strings.HasPrefix(r.Values["reply"], c.reply) || (c.reply == "") != (r.Values["reply"] == "") {
			t.Errorf("%s: exit %d, reply %q\n%s", c.name, r.Exit, r.Values["reply"], out)
		}
	}
	// The same where the entry has its count only with each line cut at a NUL, and so has the entry it repeats.
	for is, exit := range map[string]int{"5.0": 0, "5.": 1} {
		body := func(x, l string) string { return x + "\n" + decTestFence + "\n" + l + "\nplease on DP-7-1" }
		first := DecHistFormat(decReqEntry("2030-01-02T02:10:00Z", "(none)", body("x", "5.0")))
		quote := strings.Replace(strings.TrimSuffix(first, "\n\n"), body("x", "5.0"), body("x\x00y", is), 1)
		reply := "z\x00w\n" + decTestFence + "\n" + quote + "\nmine"
		whole, cut := "- Bytes: "+strconv.Itoa(len(reply)), "- Bytes: "+strconv.Itoa(len(reply)-4)
		x.put("_bmad-output/operator-requests-history.md", first)
		x.put("_bmad-output/operator-answers-history.md", strings.Replace(DecHistFormat(decAnsEntry(at, "which?", reply)), whole, cut, 1))
		if r, out := x.verify(decHold...); r.Exit != exit || r.Values["reply"] != "" {
			t.Errorf("a cut count beside a copy with %q: exit %d, reply %q\n%s", is, r.Exit, r.Values["reply"], out)
		}
	}
	// Of two replies of one time the one in the answers is given.
	two := decHistsOf([]byte(DecHistFormat(decReqEntry(at, "(none)", "a", "- Pending decision: DP-7-1"))), []byte(DecHistFormat(decAnsEntry(at, "DP-7-1: which?", "b"))))
	if got := decHistory(two, "DP-7-1", "", "", true); len(got) != 1 || strings.Join(got[0].Body, "") != "b" {
		t.Errorf("two replies of one time: %+v", got)
	}
	// A late reply that is the literal is no agreement when another reading finds more words in it.
	for is, open := range map[string]bool{"5.0": false, "5.": true} {
		first, quote := decNumQuote("5.0", is)
		other := DecHistFormat(decReqEntry(earlier, "(none)", "a\x00b"))
		h := decHistsOf([]byte(first+other+DecHistFormat(decReqEntry(at, "(none)", quote+"HOLD key", "- Pending decision: DP-7-1"))), nil)
		e := DecEntry{LateAnswers: []string{"## " + at + " -- (none)"}}
		late := decHistory(h, "DP-7-1", at, "", false)
		if _, got := decLateOpen(late, e, "DP-7-1", []string{"HOLD key"}); got != open || len(late) != map[bool]int{false: 1, true: 2}[open] {
			t.Errorf("a late reply beside a copy with %q: open %v, listed %+v", is, got, late)
		}
	}
}

// An entry repeated whole in the requests history, outside any message, ends where its own lines do. A shorter way of
// writing its number leaves its count too large, by as much as the reply after it is long, and the reply still answers.
func TestDecHistNumberCopyBeforeReply(t *testing.T) {
	const words = "no, stop it"
	reply := DecHistFormat(decReqEntry("2030-01-02T02:30:00Z", "(none)", words, "- Pending decision: DP-7-1"))
	x := newDec(t)
	x.seed([]string{"**Proceeded:** 2030-01-02T03:01:00Z"})
	for _, c := range []struct {
		name, is, after string
		longer, exit    int
	}{
		{"shorter by the length of the reply", "5", reply, 0, 1},
		{"shorter by one more", "5", reply, 1, 1},
		{"byte for byte", "", reply, 0, 1},
		{"shorter, and no reply", "5", "", 0, 0},
	} {
		was := "5." + strings.Repeat("0", len(reply)-1+c.longer)
		first := DecHistFormat(decReqEntry("2030-01-02T01:00:00Z", "(none)", was+"\nplease"))
		again := first
		if c.is != "" {
			again = strings.Replace(first, "\n"+was+"\n", "\n"+c.is+"\n", 1)
		}
		x.put("_bmad-output/operator-requests-history.md", first+again+c.after)
		r, out := x.verify(decHold...)
		if want := map[int]string{0: "", 1: words}[c.exit]; r.Exit != c.exit || strings.TrimSpace(r.Values["reply"]) != want {
			t.Errorf("%s: exit %d, reply %q\n%.300s", c.name, r.Exit, r.Values["reply"], out)
		}
	}
}
