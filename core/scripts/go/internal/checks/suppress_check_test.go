package checks

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const (
	suppressAt = "2029-01-01T00:00:00Z" // when the entries below are authorized
	suppressG0 = "2028-12-01T00:00:00Z"
	suppressG1 = "2029-01-02T00:00:00Z"
	suppressG2 = "2029-01-03T00:00:00Z"
	suppressG3 = "2029-01-04T00:00:00Z"
)

func suppressClosed(head, status, body string) string {
	return "## " + head + "\n" + suppressBold + status + "\n" + body + "\n\n"
}

func suppressBy(id string) string { return `,"waiver_id":"` + id + `"` }

const suppressVerdictFile = `,"evidence":"verdict.json"`

// suppressRules is the rules a result's findings name, in order.
func suppressRules(r base.Result) string {
	var out []string
	for _, f := range r.Findings {
		out = append(out, f.Rule)
	}
	return strings.Join(out, " ")
}

type suppressTry struct {
	name, pending, archive, metrics string
	rules                           string // of the findings, in order; "" for a pass
	says                            string // text the findings or standard error must hold
	values                          []string
}

func suppressRun(t *testing.T, tries []suppressTry) {
	t.Helper()
	for _, c := range tries {
		w, ctl := suppressWorld(t)
		stubPut(t, w, suppressEsc, c.pending)
		if c.archive != "" {
			stubPut(t, w, suppressOld, c.archive)
		}
		stubPut(t, w, suppressLedger, c.metrics)
		r := Suppress(w, []string{"--escalations", suppressEsc})
		exit := 0
		if c.rules != "" {
			exit = 1
		}
		stubWant(t, c.name, r, exit, "", c.values...)
		if got := suppressRules(r); got != c.rules {
			t.Errorf("%s: findings %q, want %q: %+v", c.name, got, c.rules, r.Findings)
		}
		all := ctl.Stderr()
		for _, f := range r.Findings {
			all += base.FindingLine(f) + "\n"
		}
		if !strings.Contains(all, c.says) {
			t.Errorf("%s: %q is not said in %q", c.name, c.says, all)
		}
	}
}

// Must-not 42: a suppression past its lifetime on a check that still fails is refused; on a repaired check, or
// when the gates that passed did not load the check, it is not.
func TestSuppressExpiry(t *testing.T) {
	e := suppressEntry("e", "5", "1", suppressAt)
	row := func(at, verdict, more string) string { return suppressLine(at, "core", "5", verdict, more) }
	suppressRun(t, []suppressTry{
		{name: "expired, still failing", pending: e, metrics: row(suppressG1, "FAIL", "") + row(suppressG2, "FAIL", ""),
			rules: SuppressRuleExpired, says: `entry "## e"`, values: []string{"entries_scanned", "1", "suppressed", "1", "gates_recorded", "2", "catalog", "4"}},
		{name: "within its lifetime", pending: e, metrics: row(suppressG0, "FAIL", "") + row(suppressG1, "FAIL", "")},
		{name: "expired, repaired", pending: e, metrics: row(suppressG1, "FAIL", "") + row(suppressG2, "PASS", "")},
		{name: "the newest row decides, not the last in the file", pending: e, metrics: row(suppressG2, "FAIL", "") + row(suppressG1, "PASS", ""), rules: SuppressRuleExpired},
		{name: "of two rows at one time the later in the file", pending: e, metrics: row(suppressG1, "FAIL", "") + row(suppressG2, "FAIL", "") + row(suppressG2, "PASS", "")},
		{name: "gates that did not load it", pending: e, metrics: row(suppressG1, "FAIL", "") + suppressLine(suppressG2, "core", "7", "FAIL", "") + suppressLine(suppressG3, "ext", "5", "FAIL", "")},
		{name: "another catalog's pass acquits nothing", pending: e, metrics: row(suppressG1, "FAIL", "") + row(suppressG2, "FAIL", "") + suppressLine(suppressG3, "ext", "5", "PASS", ""), rules: SuppressRuleExpired},
		{name: "the waiver of its own expired row", pending: e, metrics: row(suppressG1, "FAIL_WAIVED", suppressBy("e")) + row(suppressG2, "FAIL_WAIVED", suppressBy("e")), rules: SuppressRuleExpired},
		{name: "a row another entry waives", pending: e + suppressClosed("o", "OVERRIDDEN", ""), metrics: row(suppressG1, "FAIL", "") + row(suppressG2, "FAIL_WAIVED", suppressBy("o")), values: []string{"waived_rows", "1"}},
		{name: "no gate recorded", pending: e, says: "its lifetime was not counted"},
	})
}

// Must-not 43, 44: what is not a whole suppression is refused by name, and the nearest whole one is not.
func TestSuppressShape(t *testing.T) {
	good := suppressEntry("e", "5", "1", suppressAt)
	suppressRun(t, []suppressTry{
		{name: "whole", pending: good},
		{name: "no target", pending: strings.Replace(good, "**Suppresses:** 5", "x", 1), rules: SuppressRuleShape, says: "without a target"},
		{name: "no lifetime", pending: strings.Replace(good, "**Expires after:** 1", "x", 1), rules: SuppressRuleShape, says: "without a lifetime"},
		{name: "no time", pending: strings.Replace(good, suppressAt, "", 1), rules: SuppressRuleShape, says: "without an operator authorization"},
		{name: "four gates", pending: suppressEntry("e", "5", "4", suppressAt), rules: SuppressRuleWindow},
		{name: "three gates", pending: suppressEntry("e", "5", "3", suppressAt)},
		{name: "no gates", pending: suppressEntry("e", "5", "0", suppressAt), rules: SuppressRuleWindow},
		{name: "past any integer", pending: suppressEntry("e", "5", "18446744073709551617", suppressAt), rules: SuppressRuleWindow},
		{name: "future", pending: suppressEntry("e", "5", "1", "2030-01-02T05:04:06Z"), rules: SuppressRuleFuture},
		{name: "a stamp two hours ahead", pending: suppressEntry("e", "5", "1", "2030-01-02T05:04:05Z")},
		{name: "unknown check", pending: suppressEntry("e", "924", "1", suppressAt), rules: SuppressRuleUnknown, says: `"924"`},
		{name: "future waiver of its own row", pending: suppressEntry("e", "5", "1", "2099-01-01T00:00:00Z"),
			metrics: suppressLine(suppressG1, "core", "5", "FAIL_WAIVED", suppressBy("e")), rules: SuppressRuleFuture},
	})
}

// A suppression declared by its fields under another status, or inside an inline entry, is refused.
func TestSuppressMalformedAttempt(t *testing.T) {
	word := "**[A1]** " + suppressWord
	suppressRun(t, []suppressTry{
		{name: "another status", pending: strings.Replace(suppressEntry("e", "5", "1", suppressAt), "SUPPRESSED (", "DEFERRED (SUPPRESSED ", 1),
			rules: SuppressRuleFields, says: `"DEFERRED"`, values: []string{"malformed_attempt", "1", "suppressed", "0"}},
		{name: "a lifetime alone, no status", pending: "## e\n**Expires after:** 2\n", rules: SuppressRuleFields},
		{name: "a word, not a field", pending: "## e\n" + suppressBold + "OPEN\nSuppresses 5, expires after 2\n"},
		{name: "inline status", pending: "## e\n" + word + "SUPPRESSED\n", rules: SuppressRuleInline, says: "**[A1]**", values: []string{"entries_scanned", "2", "malformed_attempt", "1"}},
		{name: "inline field", pending: "## e\n" + word + "OPEN\n**Suppresses:** 5\n", rules: SuppressRuleInline},
		{name: "inline, plain", pending: "## e\n" + word + "OPEN\nnothing\n"},
		{name: "a later line for the id wins", pending: "## e\n" + word + "SUPPRESSED\n\n" + word + "OPEN\n"},
	})
}

// Must-not 46: a closed entry naming a check whose newest row is red is refused, whatever its form.
func TestSuppressTerminal(t *testing.T) {
	red := suppressLine(suppressG1, "core", "5", "FAIL", "")
	by := func(id string) string {
		return suppressLine(suppressG1, "core", "5", "FAIL_WAIVED", suppressBy(id)) + suppressLine(suppressG2, "core", "7", "PASS", "")
	}
	names := "Check 5 is fine"
	supp := func(head, check, at string) string { return suppressEntry(head, check, "1", at) }
	// An entry past its lifetime whose check is 5, and the rows that end it: the waiver stays E's.
	twice := suppressLine(suppressG1, "core", "5", "FAIL_WAIVED", suppressBy("E")) + suppressLine(suppressG2, "core", "5", "FAIL_WAIVED", suppressBy("E"))
	suppressRun(t, []suppressTry{
		{name: "resolved, red", pending: suppressClosed("r", "RESOLVED", names), metrics: red, rules: SuppressRuleTerminal, says: "names check 5", values: []string{"terminal_naming_check", "1"}},
		{name: "overridden, red", pending: suppressClosed("r", "OVERRIDDEN", names), metrics: red, rules: SuppressRuleTerminal},
		{name: "resolved, repaired", pending: suppressClosed("r", "RESOLVED", names), metrics: red + suppressLine(suppressG2, "core", "5", "PASS", "")},
		{name: "resolved, red in another catalog", pending: suppressClosed("r", "RESOLVED", names), metrics: suppressLine(suppressG1, "ext", "5", "FAIL", "")},
		{name: "a check of no catalog", pending: suppressClosed("r", "RESOLVED", "Check 924"), metrics: suppressLine(suppressG1, "core", "924", "FAIL", "")},
		{name: "open, red", pending: suppressClosed("r", "OPEN", names), metrics: red},
		{name: "resolved, an empty inline id before the check", pending: suppressClosed("r", "RESOLVED", "**[]** "+suppressWord+"OPEN\n"+names), metrics: red, rules: SuppressRuleTerminal},
		{name: "resolved, an open inline entry names the check", pending: suppressClosed("r", "RESOLVED", "**[A]** "+suppressWord+"OPEN\n"+names), metrics: red},
		{name: "inline resolved, red", pending: "## h\n**[A]** " + suppressWord + "RESOLVED Check 5\n", metrics: red, rules: SuppressRuleTerminal},
		{name: "resolved, its own waiver", pending: suppressClosed("r", "RESOLVED", names), metrics: by("r"), rules: SuppressRuleWaiverState},
		{name: "resolved, another's waiver", pending: suppressClosed("r", "RESOLVED", names) + suppressClosed("o", "OVERRIDDEN", ""), metrics: by("o"), rules: SuppressRuleTerminal},
		{name: "overridden, another overridden waiver", pending: suppressClosed("r", "OVERRIDDEN", names) + suppressClosed("o", "OVERRIDDEN", ""), metrics: by("o")},
		{name: "overridden, a suppression in force", pending: suppressClosed("r", "OVERRIDDEN", names) + supp("s", "5", suppressAt), metrics: by("s")},
		{name: "overridden, a suppression of another check", pending: suppressClosed("r", "OVERRIDDEN", names) + supp("s", "7", suppressAt), metrics: by("s"), rules: SuppressRuleTerminal + " " + SuppressRuleTarget},
		{name: "overridden, an expired suppression", pending: suppressClosed("r", "OVERRIDDEN", names) + supp("E", "5", suppressAt), metrics: twice, rules: SuppressRuleTerminal + " " + SuppressRuleExpired},
		{name: "overridden, an expired suppression renewed", pending: suppressClosed("r", "OVERRIDDEN", names) + supp("E", "5", suppressAt) + supp("S", "5", suppressG2),
			metrics: twice, says: "WARN superseded", values: []string{"superseded", "2"}},
	})
}

// A fresh authorization stands an expired one down, and says so; what is no fresh authorization does not.
func TestSuppressSupersession(t *testing.T) {
	e := suppressEntry("E", "5", "1", suppressAt)
	red := suppressLine(suppressG1, "core", "5", "FAIL", "") + suppressLine(suppressG2, "", "5", "FAIL", "")
	fresh := suppressG2
	suppressRun(t, []suppressTry{
		{name: "fresh", pending: e + suppressEntry("S", "[core] 5", "1", fresh), metrics: red, says: `WARN superseded: check "5" [core]`, values: []string{"superseded", "1"}},
		{name: "fresh, written first", pending: suppressEntry("S", "5", "1", fresh) + e, metrics: red, values: []string{"superseded", "1"}},
		{name: "the same operator turn", pending: e + suppressEntry("S", "5", "3", suppressAt), metrics: red, rules: SuppressRuleExpired, values: []string{"superseded", "0"}},
		{name: "the same operator turn, to the minute", pending: e + suppressEntry("S", "5", "3", "2029-01-01T00:00Z"), metrics: red, rules: SuppressRuleExpired, values: []string{"superseded", "0"}},
		{name: "the same operator turn, rounded up", pending: suppressEntry("E", "5", "1", "2029-01-01T00:00:45Z") + suppressEntry("S", "5", "3", "2029-01-01T00:01Z"), metrics: red, rules: SuppressRuleExpired, values: []string{"superseded", "0"}},
		{name: "the same operator turn, cut and then rounded up", pending: suppressEntry("E", "5", "1", "2029-01-01T00:00Z") + suppressEntry("S", "5", "3", "2029-01-01T00:01Z"), metrics: red, rules: SuppressRuleExpired, values: []string{"superseded", "0"}},
		{name: "a turn hours later, to the minute", pending: suppressEntry("E", "5", "1", "2029-01-01T00:00:45Z") + suppressEntry("S", "5", "3", "2029-01-01T03:00Z"), metrics: red, values: []string{"superseded", "1"}},
		{name: "fresh, to the minute", pending: e + suppressEntry("S", "5", "1", fresh[:16]+"Z"), metrics: red, values: []string{"superseded", "1"}},
		{name: "the same heading", pending: e + suppressEntry("E", "5", "1", fresh), metrics: red, rules: SuppressRuleExpired},
		{name: "the same heading but for a wide blank", pending: e + suppressEntry("E\u2003", "5", "1", fresh), metrics: red, rules: SuppressRuleExpired},
		{name: "the expired heading ends in the wide blank", pending: suppressEntry("E\u2003", "5", "1", suppressAt) + suppressEntry("E", "5", "1", fresh), metrics: red, rules: SuppressRuleExpired},
		{name: "another check", pending: e + suppressEntry("S", "7", "1", fresh), metrics: red, rules: SuppressRuleExpired},
		{name: "another catalog", pending: e + suppressEntry("S", "[ext] 5", "1", fresh), metrics: red, rules: SuppressRuleExpired},
		{name: "archived", pending: e, archive: suppressEntry("S", "5", "1", fresh), metrics: red, rules: SuppressRuleExpired},
		{name: "in the future", pending: e + suppressEntry("S", "5", "1", "2099-01-01T00:00:00Z"), metrics: red, rules: SuppressRuleExpired + " " + SuppressRuleFuture},
		{name: "a lifetime past three", pending: e + suppressEntry("S", "5", "9", fresh), metrics: red, rules: SuppressRuleExpired + " " + SuppressRuleWindow},
	})
}

// Must-not 45: a failure a gate let through under a suppression still needs that suppression in the file.
func TestSuppressRemoved(t *testing.T) {
	e := suppressEntry("e", "5", "1", suppressAt)
	adopted := suppressLine(suppressG1, "core", "5", "FAIL", suppressVerdictFile)
	suppressRun(t, []suppressTry{
		{name: "still there", pending: e, metrics: adopted, values: []string{"adopted_fail_rows", "1"}},
		{name: "deleted", pending: "", metrics: adopted, rules: SuppressRuleRemoved, says: "NOTE", values: []string{"adopted_fail_rows", "1", "entries_scanned", "0"}},
		{name: "rewritten", pending: suppressClosed("e", "RESOLVED", ""), metrics: adopted, rules: SuppressRuleRemoved},
		{name: "retargeted", pending: suppressEntry("e", "7", "1", suppressAt), metrics: adopted, rules: SuppressRuleRemoved},
		{name: "another catalog", pending: suppressEntry("e", "[ext] 5", "1", suppressAt), metrics: adopted, rules: SuppressRuleRemoved},
		{name: "archived", pending: "", archive: e, metrics: adopted, rules: SuppressRuleRemoved, says: `holds its entry "## e"`},
		{name: "other evidence", pending: "## x\n", metrics: suppressLine(suppressG1, "core", "5", "FAIL", `,"evidence":"a/verdict.json"`), values: []string{"adopted_fail_rows", "0"}},
		{name: "repaired since", pending: "## x\n", metrics: adopted + suppressLine(suppressG2, "core", "5", "PASS", "")},
		{name: "a check the catalog lost", pending: "## x\n", metrics: suppressLine(suppressG1, "core", "924", "FAIL", suppressVerdictFile), says: `NOTE check "924"`},
		{name: "a row with no time", pending: e, metrics: suppressLine("", "core", "5", "FAIL", suppressVerdictFile), rules: SuppressRuleUntimed},
	})
}

// Must-not 45: a waived failure must name an entry that is there and that waives this check.
func TestSuppressWaivedRows(t *testing.T) {
	basetest.Beside(t)
	by := func(id string) string { return suppressLine(suppressG1, "core", "5", "FAIL_WAIVED", suppressBy(id)) }
	over := suppressClosed("o — é", "OVERRIDDEN", "")
	e := suppressEntry("e", "5", "1", suppressAt)
	more := by("e") + suppressLine(suppressG2, "core", "5", "FAIL_WAIVED", suppressBy("e"))
	suppressRun(t, []suppressTry{
		{name: "overridden, escaped id, trailing blanks", pending: over, metrics: by(`o \u2014 \u00e9  `), values: []string{"waived_rows", "1"}},
		{name: "no id", pending: over, metrics: suppressLine(suppressG1, "core", "5", "FAIL_WAIVED", ""), rules: SuppressRuleNoWaiver},
		{name: "blank id", pending: "## \n" + suppressBold + "OVERRIDDEN\n", metrics: by("  "), rules: SuppressRuleNoWaiver},
		{name: "no such entry", pending: over, metrics: by("o"), rules: SuppressRuleUnresolved},
		{name: "the id with the heading's marker", pending: over, metrics: by("## o — é"), rules: SuppressRuleUnresolved},
		{name: "a control character", pending: suppressClosed("a\tb", "OVERRIDDEN", ""), metrics: by(`a\tb`), rules: SuppressRuleUnresolved},
		{name: "the id, plain", pending: suppressClosed("e", "OVERRIDDEN", ""), metrics: by("e")},
		{name: "the id with trailing spaces", pending: suppressClosed("e", "OVERRIDDEN", ""), metrics: by("e  ")},
		{name: "a carriage return after the id", pending: suppressClosed("e", "OVERRIDDEN", ""), metrics: by("e\\r"), rules: SuppressRuleUnresolved},
		{name: "a tab after the id", pending: suppressClosed("e", "OVERRIDDEN", ""), metrics: by("e\\t"), rules: SuppressRuleUnresolved},
		{name: "a form feed after the id", pending: suppressClosed("e", "OVERRIDDEN", ""), metrics: by("e\\f"), rules: SuppressRuleUnresolved},
		{name: "both ending in U+1680", pending: suppressClosed("e\u1680", "OVERRIDDEN", ""), metrics: by("e\u1680"), rules: SuppressRuleUnresolved},
		{name: "both ending in U+2003", pending: suppressClosed("e\u2003", "OVERRIDDEN", ""), metrics: by("e\u2003"), rules: SuppressRuleUnresolved},
		{name: "both ending in U+2028", pending: suppressClosed("e\u2028", "OVERRIDDEN", ""), metrics: by("e\u2028"), rules: SuppressRuleUnresolved},
		{name: "both ending in U+202F", pending: suppressClosed("e\u202f", "OVERRIDDEN", ""), metrics: by("e\u202f"), rules: SuppressRuleUnresolved},
		{name: "both ending in U+3000", pending: suppressClosed("e\u3000", "OVERRIDDEN", ""), metrics: by("e\u3000"), rules: SuppressRuleUnresolved},
		{name: "both holding U+2003 inside", pending: suppressClosed("e\u2003f", "OVERRIDDEN", ""), metrics: by("e\u2003f")},
		{name: "an inline entry", pending: "## h\n**[A]** " + suppressWord + "OVERRIDDEN\n", metrics: by("[A]"), rules: SuppressRuleUnresolved},
		{name: "a pass at the same time, later in the file", pending: over, metrics: by("o") + suppressLine(suppressG1, "core", "5", "PASS", ""), values: []string{"waived_rows", "0"}},
		{name: "an open entry", pending: suppressClosed("x", "HARD_BLOCK", ""), metrics: by("x"), rules: SuppressRuleWaiverState},
		{name: "its own suppression", pending: e, metrics: by("e")},
		{name: "a suppression of another check", pending: suppressEntry("e", "7", "1", suppressAt), metrics: by("e"), rules: SuppressRuleTarget},
		{name: "a suppression in another catalog", pending: suppressEntry("e", "[ext] 5", "1", suppressAt), metrics: by("e"), rules: SuppressRuleTarget},
		{name: "archived overridden", pending: "## x\n", archive: over, metrics: by("o — é"), says: "is archived in"},
		{name: "archived suppression in force", pending: "", archive: e, metrics: by("e")},
		{name: "archived suppression, expired", pending: "", archive: e, metrics: more, rules: SuppressRuleArchived},
		{name: "archived suppression, expired and renewed", pending: suppressEntry("S", "5", "1", suppressG2), archive: e, metrics: more, says: "WARN superseded", values: []string{"superseded", "1"}},
		{name: "archived suppression of another check", pending: "", archive: suppressEntry("e", "7", "1", suppressAt), metrics: by("e"), rules: SuppressRuleTarget},
		{name: "archived suppression with 18 gates", pending: "", archive: suppressEntry("e", "5", "18", suppressAt), metrics: by("e"), rules: SuppressRuleArchived},
		{name: "the file's entry before the archive's", pending: suppressClosed("e", "RESOLVED", ""), archive: e, metrics: by("e"), rules: SuppressRuleWaiverState},
	})
}

// Must-not 47: nothing was examined only with no entry text, no archive and no gate row that needs an entry.
func TestSuppressExaminedNothing(t *testing.T) {
	args := []string{"--escalations", suppressEsc}
	for _, c := range []struct {
		name                      string
		pending, archive, metrics *string
		reason                    string
		exit                      int
	}{
		{name: "nothing there", reason: "empty"},
		{name: "blank", pending: new(" \n\t\r\n"), reason: "empty"},
		{name: "a failing row nobody let through", metrics: new(suppressLine(suppressG1, "core", "5", "FAIL", "")), reason: "empty"},
		{name: "an empty archive", archive: new("")},
		{name: "a blank file beside an archive", pending: new("\n"), archive: new("# archive\n")},
		{name: "a waived row", metrics: new(suppressLine(suppressG1, "core", "5", "FAIL_WAIVED", suppressBy("e"))), exit: 1},
		{name: "a row let through", pending: new(""), metrics: new(suppressLine(suppressG1, "core", "5", "FAIL", suppressVerdictFile)), exit: 1},
		{name: "text with no entry", pending: new("# Escalations\n")},
	} {
		for label, opts := range map[string][]basetest.Option{"distribution": nil, "installed": {basetest.Installed()}} {
			w, ctl := suppressWorld(t, opts...)
			for rel, text := range map[string]*string{suppressEsc: c.pending, suppressOld: c.archive, suppressLedger: c.metrics} {
				if text != nil {
					stubPut(t, w, rel, *text)
				}
			}
			r := Suppress(w, args)
			stubWant(t, label+": "+c.name, r, c.exit, c.reason, "entries_scanned", "0")
			if strings.Contains(ctl.Stderr(), "EXAMINED NOTHING") != (c.reason != "") {
				t.Errorf("%s: %s: stderr %q", label, c.name, ctl.Stderr())
			}
		}
	}
}

// What cannot be read is exit 2, never a pass and never "nothing examined".
func TestSuppressCannotRun(t *testing.T) {
	e := suppressEntry("e", "5", "1", suppressAt)
	esc := []string{"--escalations", suppressEsc}
	for _, c := range []struct {
		name string
		make func(w base.World)
		args []string
		want int
	}{
		{"whole", func(base.World) {}, esc, 0},
		{"every file named", func(w base.World) { stubPut(t, w, "m.jsonl", "") }, append([]string{"--gate-metrics", "m.jsonl", "--enforcement-map", "core/skills/ai-dlc/enforcement-map.yaml"}, esc...), 0},
		{"no arguments", func(base.World) {}, nil, 2},
		{"no escalation file named", func(base.World) {}, []string{"--gate-metrics", "x"}, 2},
		{"a flag with no value", func(base.World) {}, []string{"--escalations"}, 2},
		{"a flag with an empty value", func(base.World) {}, append([]string{"--gate-metrics", ""}, esc...), 2},
		{"a flag given twice", func(base.World) {}, append(append([]string{}, esc...), esc...), 2},
		{"an unknown flag", func(base.World) {}, append([]string{"--in-force"}, esc...), 2},
		{"an unreadable file", func(w base.World) { _ = os.Chmod(w.Root+"/"+suppressEsc, 0) }, esc, 2},
		{"a directory", func(base.World) {}, []string{"--escalations", "docs"}, 2},
		{"a line a no-break space decides", func(w base.World) { stubPut(t, w, suppressEsc, e+"Check\u00a05\n") }, esc, 2},
		{"a no-break space that decides nothing", func(w base.World) { stubPut(t, w, suppressEsc, e+"some\u00a0prose\n") }, esc, 0},
		{"a line that is no text", func(w base.World) { stubPut(t, w, suppressEsc, e+"x\xffy\n") }, esc, 2},
		{"an archive line a no-break space decides", func(w base.World) { stubPut(t, w, suppressOld, "## old\nCheck\u00a05\n") }, esc, 2},
		{"a zero byte before a status word", func(w base.World) { stubPut(t, w, suppressEsc, "## e\n"+suppressBold+"x\x00 OVERRIDDEN\n") }, esc, 2},
		{"the same without it", func(w base.World) { stubPut(t, w, suppressEsc, "## e\n"+suppressBold+"x OVERRIDDEN\n") }, esc, 0},
		{"an archive that opens with a decision time", func(w base.World) {
			stubPut(t, w, suppressOld, "**Proceeds at:** 2029-01-01 10:00\n## d\n")
		}, esc, 2},
		{"an archive that opens with a veto window", func(w base.World) { stubPut(t, w, suppressOld, "**Veto window:** DP-1-2\n## d\n") }, esc, 2},
		{"an archive with both in an entry", func(w base.World) {
			stubPut(t, w, suppressOld, "# old\n\n## d\n**Veto window:** DP-1-2\n**Proceeds at:** 2029-01-01 10:00\n")
		}, esc, 0},
		{"a dead link", func(w base.World) { _ = os.Symlink("gone", w.Root+"/dead.md") }, []string{"--escalations", "dead.md"}, 2},
		{"an unreadable archive", func(w base.World) {
			stubPut(t, w, suppressOld, "")
			_ = os.Chmod(w.Root+"/"+suppressOld, 0)
		}, esc, 2},
		{"an archive that is a directory", func(w base.World) { stubPut(t, w, suppressOld+"/x", "") }, esc, 2},
		{"an archive that is a dead link", func(w base.World) { _ = os.Symlink("gone", w.Root+"/"+suppressOld) }, esc, 2},
		{"unreadable metrics", func(w base.World) {
			stubPut(t, w, suppressLedger, "")
			_ = os.Chmod(w.Root+"/"+suppressLedger, 0)
		}, esc, 2},
		{"unreadable metrics and no escalation file", func(w base.World) {
			stubPut(t, w, suppressLedger, "")
			_ = os.Chmod(w.Root+"/"+suppressLedger, 0)
		}, []string{"--escalations", "none/pending.md"}, 2},
		{"a metrics row that is not JSON", func(w base.World) {
			stubPut(t, w, suppressLedger, suppressLine(suppressG1, "core", "5", "PASS", "")+"not json\n")
		}, esc, 2},
		{"named metrics that are not there", func(base.World) {}, append([]string{"--gate-metrics", "gone.jsonl"}, esc...), 2},
		{"no map", func(w base.World) { _ = os.Remove(w.Root + "/core/skills/ai-dlc/enforcement-map.yaml") }, esc, 2},
		{"a map that is no map", func(w base.World) { stubPut(t, w, "m.yaml", "words\n") }, append([]string{"--enforcement-map", "m.yaml"}, esc...), 2},
	} {
		w, ctl := suppressWorld(t)
		stubPut(t, w, suppressEsc, e)
		c.make(w)
		r := Suppress(w, c.args)
		if r.Exit != c.want || r.Status != "" {
			t.Errorf("%s: exit %d status %q, want %d; %s", c.name, r.Exit, r.Status, c.want, ctl.Stderr())
		}
		if c.want == 2 && (len(ctl.Stderr()) == 0 || len(r.Findings) != 0) {
			t.Errorf("%s: stderr %q, findings %+v", c.name, ctl.Stderr(), r.Findings)
		}
	}
}

// A metrics row that can be read two ways is exit 2; the row beside it that reads one way is judged.
func TestSuppressMetricsDoubt(t *testing.T) {
	basetest.Beside(t)
	head := `{"v":1,"ts":"` + suppressG1 + `","catalog":"core","check":"5","verdict":"PASS"`
	for _, c := range []struct {
		name, metrics string
		exit          int
	}{
		{"plain", head + "}\n", 0},
		{"blanks around the colons, a blank line, no last newline", "\n" + strings.ReplaceAll(head, ":\"", "\t: \"") + "}", 0},
		{"every key a gate writes", head + `,"sprint":1,"gate":"g","phase":"p","sha":"s","title":"check: \"5\"","defect_class":null,"evidence":"a.json","tok_slice":1,"waiver_id":"e","suppressed_by":[["check","1","t"]]}`, 0},
		{"the entries twice", head + `,"suppressed_by":[],"suppressed_by":[]}`, 2},
		{"the entries in another spelling", head + `,"Suppressed_by":[]}`, 2},
		{"a value that is a key's name", head + `,"title":"check","list":["check","check"]}`, 0},
		{"one unread key in two inner objects", head + `,"d":[{"x":1},{"x":2}]}`, 0},
		{"the verdict twice", head + `,"verdict":"FAIL"}`, 2},
		{"the time twice", head + `,"ts":"x"}`, 2},
		{"the evidence twice", head + `,"evidence":"a","evidence":"b"}`, 2},
		{"the waiver twice", head + `,"waiver_id":"a","waiver_id":"b"}`, 2},
		{"an unread key twice", head + `,"title":"a","title":"b"}`, 2},
		{"a capital", head + `,"Verdict":"FAIL"}`, 2},
		{"a capital alone", `{"ts":"x","Check":"5"}`, 2},
		{"a long s", "{\"t\u017f\":\"x\",\"check\":\"5\"}", 2},
		{"a Kelvin sign", "{\"ts\":\"x\",\"chec\u212a\":\"5\"}", 2},
		{"an escape", `{"ts":"x","che\u0063k":"5"}`, 2},
		{"inside another value", head + `,"d":{"verdict":"FAIL"}}`, 2},
		{"inside a list", head + `,"d":[{"check":"7"}]}`, 2},
		{"on the second line", head + "}\n" + head + `,"check":"7"}`, 2},
		{"a catalog that is no text", strings.Replace(head, "core", "a\xff", 1) + "}\n", 2},
		{"a title that is no text", head + ",\"title\":\"a\xff\"}\n", 2},
		{"a catalog of half a character", strings.Replace(head, "core", `a\ud800`, 1) + "}\n", 2},
		{"a catalog that is not ASCII", strings.Replace(head, "core", "é", 1) + "}\n", 0},
	} {
		suppressMetricsWant(t, c.name, c.metrics, c.exit)
	}
	for _, key := range []string{"ts", "catalog", "check", "verdict", "evidence", "waiver_id"} {
		suppressMetricsWant(t, "an escaped quote before "+key, head+`,"\"`+key+`":"x"}`, 2)
		suppressMetricsWant(t, "a letter and an escaped quote before "+key, head+`,"x\"`+key+`":"x"}`, 2)
		suppressMetricsWant(t, "a letter before "+key, head+`,"x`+key+`":"x"}`, 0)
		suppressMetricsWant(t, key+" quoted in a value", head+`,"title":"\"`+key+`\":\"x\""}`, 0)
	}
	for _, x := range []string{`\t`, `\n`, `\r`, `\f`, `\b`, `\u0000`, `\u0001`, `\u001f`, `\ud800`} {
		for _, at := range []string{x + suppressG1, strings.Replace(suppressG1, "T", x+"T", 1), suppressG1 + x} {
			suppressMetricsWant(t, "the time "+at, strings.Replace(head, suppressG1, at, 1)+"}", 2)
		}
	}
	suppressMetricsWant(t, "a time with an escaped hyphen", strings.Replace(head, suppressG1, strings.Replace(suppressG1, "-", `\u002d`, 1), 1)+"}", 0)
	suppressMetricsWant(t, "a tab in a title", head+`,"title":"a\tb"}`, 0)
}

// suppressMetricsWant judges a quiet escalation file against gate metrics.
func suppressMetricsWant(t *testing.T, name, metrics string, exit int) {
	t.Helper()
	w, ctl := suppressWorld(t)
	stubPut(t, w, suppressEsc, "## x\n"+suppressBold+"OPEN\n")
	stubPut(t, w, suppressLedger, metrics)
	if r := Suppress(w, []string{"--escalations", suppressEsc}); r.Exit != exit {
		t.Errorf("%s: exit %d, want %d; %s", name, r.Exit, exit, ctl.Stderr())
	}
}

// A path is taken from where the caller stands, and the archive is looked for beside the name given, not
// beside what a link leads to.
func TestSuppressPaths(t *testing.T) {
	w, _ := suppressWorld(t, basetest.In("docs"))
	stubPut(t, w, suppressEsc, "## x\n")
	r := Suppress(w, []string{"--escalations", "escalations/pending.md"})
	stubWant(t, "from a subdirectory", r, 0, "", "entries_scanned", "1")
	stubPut(t, w, "far/real.md", "")
	if err := os.Symlink("../far/real.md", w.Root+"/docs/link.md"); err != nil {
		t.Fatal(err)
	}
	stubWant(t, "a link, no archive beside it", Suppress(w, []string{"--escalations", "link.md"}), 0, "empty")
	stubPut(t, w, "docs/"+suppressArchiveName, "")
	stubWant(t, "a link, an archive beside it", Suppress(w, []string{"--escalations", "link.md"}), 0, "", "entries_scanned", "0")
}

func TestSuppressRegistered(t *testing.T) {
	w, c := suppressWorld(t)
	stubPut(t, w, suppressEsc, suppressClosed("r", "RESOLVED", "Check 5"))
	stubPut(t, w, suppressLedger, suppressLine(suppressG1, "core", "5", "FAIL", ""))
	if r := base.Call(w, SuppressVerb, "--escalations", suppressEsc); r.Exit != 1 || r.Values["terminal_naming_check"] != "1" || !strings.Contains(string(r.Printed), "terminal_naming_check=1") {
		t.Errorf("called by name: %+v %s", r, c.Stderr())
	}
}
