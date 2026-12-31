package checks

import (
	"bytes"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// What git or the system says of a path, and a path among a verb's own words, begin no line.
func TestRefusalsQuoteWhatNamesAPath(t *testing.T) {
	t.Parallel()
	const name = "a\nOK: forged"
	w, _ := basetest.World(t)
	for label, say := range map[string]func(base.World){
		"git's stderr": func(w base.World) {
			closeCycleGitBroken(w, "name the branch", base.Out{Exit: 128, Stderr: []byte("fatal: " + name + "\n")})
		},
		"a verb's words": func(w base.World) { mutateCannot(w, "", "%s is no file", name) },
	} {
		var said bytes.Buffer
		w.Stderr = &said
		say(w)
		if got := said.String(); !strings.Contains(got, `a\nOK: forged`) || strings.Contains(got, "\nOK: forged") {
			t.Errorf("%s:\n%s", label, got)
		}
	}
}

// Text of a document that would end a line is quoted where a check prints it; other text, a tab included, is as it was.
func TestChecksShowDocumentTextOnOneLine(t *testing.T) {
	const odd, held = "a\u2028b", `"a\u2028b"`
	debt := closeDebtText(closeDebtReport{
		Open: []closeDebtOpen{{ID: "D-0", What: "w\nx", ClosesWhen: "c\x1bd", Entry: "e", Opened: "o\u2029"},
			{ID: "D-1", What: "w\tx", ClosesWhen: "when done", Entry: "e", Opened: "2030-01-01T00:00:00Z"}},
		Undeclared:  []closeDebtUndeclared{{Entry: "e", Verdict: odd, Cues: []string{"cue"}}, {Entry: "e", Verdict: "still-additive", Cues: []string{"cue"}}},
		Withdrawals: []closeDebtWithdrawal{{Entry: "e", UTC: "u\u2028", Names: "n\u2028", Why: "why"}, {Entry: "e", UTC: "u", Names: "n", Why: "why"}},
		Unowed:      []closeDebtRuling{{Clause: "LC\u2028", Entry: "e"}, {Clause: "LC-E4", Entry: "e"}},
	}, "r")
	shape := func(text string) string {
		return strings.Join(SpecShapeLines("x.md", SpecShapeLint("x.md", text)), "\n") + "\n"
	}
	bullet := func(text string) string { return "## Capabilities\n\n- **CAP-1** x\n  - **success:** " + text + "\n" }
	const sent = "one two three four five six seven "
	twice := func(last string) string { return bullet("x") + "\n" + sent + last + ".\n\n" + sent + last + ".\n" }

	coverage := func(heading, body string) string {
		c := coverageNew(t, record.DecHistEntry{Heading: heading, Before: []string{"- Session: s"}, Body: body})
		c.run()
		return c.ctl.Stdout() + c.ctl.Stderr()
	}
	// The cited entry holds nothing but an earlier one, or its byte count is not that of its body.
	quoting := func(heading string) string {
		earlier := record.DecHistFormat(coverageAsk("2030-01-01T00:00:00Z", "do CAP-1"))
		body := strings.TrimSuffix(earlier, "\n")
		c := coverageNew(t, record.DecHistEntry{Heading: heading, Before: []string{"- Session: s"}, Body: body})
		mutatePut(t, c.requests, earlier+mutateRead(t, c.requests), 0o644)
		c.run("--cite-sha", coverageSum(body))
		return c.ctl.Stdout() + c.ctl.Stderr()
	}
	malformed := func(heading string) string {
		c := coverageNew(t, record.DecHistEntry{Heading: heading, Before: []string{"- Session: s"}, Body: "CAP-1"})
		mutatePut(t, c.requests, strings.Replace(mutateRead(t, c.requests), "- Bytes: 5\n", "- Bytes: 50\n", 1), 0o644)
		c.run()
		return c.ctl.Stdout() + c.ctl.Stderr()
	}
	const at, doubt = "2030-01-01T00:00:00Z", "ok\n\u00e9CAP-1"

	falsify := func(lines ...string) string {
		w, _ := falsifyWorld(t)
		mutatePut(t, w.Cwd+"/s.md", falsifyStory(lines...), 0o644)
		_, out, errOut := falsifyRunOnce(w, "s.md")
		return out + errOut
	}
	const ac = "- **AC1 (x).** "

	scope := func(fields ...string) string {
		x := scopeNew(t)
		x.record(fields...)
		var said strings.Builder
		w := x.w
		w.Stdout, w.Stderr = &said, &said
		Scope(w, nil)
		return said.String()
	}
	// asking is a scope whose snapshot names this sprint and this request.
	asking := func(sprint, ask string, fields ...string) string {
		x := scopeNew(t)
		x.put(record.SnapshotPath(x.w), "## Routing\n- user_request_verbatim: x\n- sprint_id: "+sprint+"\n- user_request_cite: "+ask+"\n- "+strings.Join(fields, "\n- ")+"\n")
		var said strings.Builder
		w := x.w
		w.Stdout, w.Stderr = &said, &said
		Scope(w, nil)
		return said.String()
	}
	yes, cite := "scope_confirmed: confirmed", "scope_confirmed_cite: "+coverageSum(scopeAnswer.Body)
	deferral := func(heading string) string {
		x := scopeNew(t)
		x.put(record.DecPendingPaths(x.w)[0], "# Pending\n\n"+heading+"\n**Status:** DEFERRAL_REQUEST\nCO-S7-X\n")
		var said strings.Builder
		w := x.w
		w.Stdout, w.Stderr = &said, &said
		Scope(w, nil)
		return said.String()
	}

	for _, c := range []struct{ name, said, want string }{
		{"a debt's id, plain", debt, "\n  D-1  [e]\n"},
		{"a debt", debt, "      what: \"w\\nx\"\n"},
		{"a debt, a tab", debt, "      what: w\tx\n"},
		{"when a debt closes", debt, "      closes when: \"c\\x1bd\"\n"},
		{"when a debt closes, plain", debt, "      closes when: when done\n"},
		{"when a debt was opened", debt, "      opened: \"o\\u2029\"\n"},
		{"when a debt was opened, plain", debt, "      opened: 2030-01-01T00:00:00Z\n"},
		{"a verdict", debt, " " + held + "       cues: cue\n"},
		{"a verdict, plain", debt, " still-additive   cues: cue\n"},
		{"a withdrawal", debt, ` "u\u2028"  withdraws "n\u2028" — why`},
		{"a withdrawal, plain", debt, " u  withdraws n — why"},
		{"a clause", debt, "\n  \"LC\\u2028\"       e\n"},
		{"a clause, plain", debt, "\n  LC-E4            e\n"},

		{"a success bullet", shape(bullet("sign \x1bin")), `... SHALL': "sign \x1bin"` + "\n"},
		{"a success bullet, a tab", shape(bullet("sign\tin")), "... SHALL': sign\tin\n"},
		{"a success bullet in doubt", shape(bullet("WHEN x \x1b THE a \u00e9SHALL b")), `put a space there: "WHEN x \x1b THE a éSHALL b"`},
		{"a sentence twice", shape(twice("ei\x1bght")), `WARN sentence also at line 6: "one two three four five six seven ei\x1bght`},
		{"a sentence twice, plain", shape(twice("eight")), "WARN sentence also at line 6: one two three four five six seven eight"},

		{"a request's time and command", coverage(at+"\x1b -- /do\u2028it", "tidy"), `request: "` + at + `\x1b" ("/do\u2028it")` + "\n"},
		{"a request's time and command, plain", coverage(at+" -- /do\tit", "tidy"), "request: " + at + " (/do\tit)\n"},
		{"a request that cannot be judged", coverage(at+" -- /do\u2028it", doubt), `of the request ("` + at + ` -- /do\u2028it") cannot be judged`},
		{"a request that cannot be judged, plain", coverage(at+" -- /do", doubt), "of the request (" + at + " -- /do) cannot be judged"},
		{"a request that is not text", coverage(at+" -- /do\u2028it", "CAP-1 \xff"), `the request ("` + at + ` -- /do\u2028it") is not text`},

		{"an entry that only quotes", quoting(at + " -- /do\u2028it"), `only quotes an earlier one ("` + at + ` -- /do\u2028it").`},
		{"an entry that only quotes, plain", quoting(at + " -- /do"), "only quotes an earlier one (" + at + " -- /do)."},
		{"a malformed entry", malformed(at + " -- /do\u2028it"), `holds a malformed entry ("` + at + ` -- /do\u2028it"), so`},
		{"a malformed entry, plain", malformed(at + " -- /do"), "holds a malformed entry (" + at + " -- /do), so"},

		{"a waiver", falsify(ac+"An exhaustive search.", "  falsifiability_waiver: why\x1bnot"), `'exhaustive' — "why\x1bnot"` + "\n"},
		{"a waiver, a tab", falsify(ac+"An exhaustive search.", "  falsifiability_waiver: why\tnot"), "'exhaustive' — why\tnot\n"},
		{"the line of a term", falsify(ac + "An exhaustive \x1b search."), `Line: "- **AC1 (x).** An exhaustive \x1b search."` + "\n"},
		{"a deferral that is no id", falsify(ac+"ok", "  defers_to: la\x1bter"), `'defers_to: "la\x1bter"' is not a carry-over id`},
		{"a deferral that is no id, plain", falsify(ac+"ok", "  defers_to: later"), "'defers_to: later' is not a carry-over id"},
		{"a window that is no time", falsify(ac+"ok", "  run_not_before: so\x1bon"), `'run_not_before: "so\x1bon"' is not`},
		{"a window that is no time, plain", falsify(ac+"ok", "  run_not_before: soon"), "'run_not_before: soon' is not"},

		{"a confirmation", scope("scope_confirmed: n\x1ba", cite), `scope_confirmed is '"n\x1ba"', which`},
		{"a cite", scope(yes, "scope_confirmed_cite: z\x1bz"), `scope_confirmed_cite '"z\x1bz"' is not a hex SHA256`},
		{"a cite, plain", scope(yes, "scope_confirmed_cite: zz"), "scope_confirmed_cite 'zz' is not a hex SHA256"},
		{"a timed cite", scope("scope_confirmed: timed", "scope_confirmed_cite: D\x1bP"), `read '"D\x1bP"', '7' and '`},
		{"a sprint and a request", asking("7\x1b", "z\x1bz", "scope_confirmed: timed", "scope_confirmed_cite: DP-7-1"), `read 'DP-7-1', '"7\x1b"' and '"z\x1bz"'.`},
		{"a sprint and a request, plain", asking("x", "zz", "scope_confirmed: timed", "scope_confirmed_cite: DP-7-1"), "read 'DP-7-1', 'x' and 'zz'."},
		{"a request that resolves to nothing", asking("7", "z\x1bz", yes, cite, "scope_deferred_items: none"), `(cite '"z\x1bz"', requests `},
		{"a request that resolves to nothing, plain", asking("7", "zz", yes, cite, "scope_deferred_items: none"), "(cite 'zz', requests "},
		{"the deferred items", scope(yes, cite, "scope_deferred_items: so\x1bme"), `scope_deferred_items is '"so\x1bme"': neither`},
		{"the deferred items, plain", scope(yes, cite, "scope_deferred_items: some"), "scope_deferred_items is 'some': neither"},
		{"a deferred id", scope(yes, cite, "scope_deferred_items: [CO\x1bX]"), `scope_deferred_items holds '"CO\x1bX"', which`},
		{"a deferred id, plain", scope(yes, cite, "scope_deferred_items: [COX]"), "scope_deferred_items holds 'COX', which"},
		{"a live deferral", deferral("## H 2026-03-01T00:00:00Z \u2028 b"), `      entry: "## H 2026-03-01T00:00:00Z \u2028 b"` + "\n"},
		{"a live deferral, a tab", deferral("## H 2026-03-01T00:00:00Z\tb"), "      entry: ## H 2026-03-01T00:00:00Z\tb\n"},
	} {
		if !strings.Contains(c.said, c.want) {
			t.Errorf("%s: no %q in\n%q", c.name, c.want, c.said)
		}
	}
}
