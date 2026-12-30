package hooks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const remedArch = remedDocs + "architecture" + ".md"

var remedStory = remedState + "implementation-artifacts/s7/story-1" + ".md"

func remedBoth(t *testing.T, f func(t *testing.T, opts ...basetest.Option)) {
	t.Run("distribution", func(t *testing.T) { f(t) })
	t.Run("installed", func(t *testing.T) { f(t, basetest.Installed()) })
}

// A failing bound pass holds the lead from the guarded roots; the permitted files, every other path, a teammate, a
// tool that edits nothing and a project with no pipeline are free.
func TestRemedFailingGate(t *testing.T) {
	remedBoth(t, func(t *testing.T, opts ...basetest.Option) {
		b := remedNew(t, opts...)
		b.allow("no gate at all", remedArch)
		b.verdict(remedOld, remedFail("core"), true)
		b.allow("a clean pass", remedArch)
		b.verdict(remedPass1, remedFail("core", "3a", "4"), true)
		for _, f := range []string{remedArch, b.path(remedArch), remedStory, b.path(remedStory),
			remedState + remedPlanning + "s7/prd" + ".md", remedState + remedGateDir + remedPass1 + ".repair.md",
			remedState + "spawn-ledger.jsonl", remedState + "subagent-context.jsonl", "./docs/../docs/x" + ".md",
			"docs/escalations/../x" + ".md", "x/../docs/x" + ".md"} {
			b.deny("a guarded path", f, []string{"`" + remedPass1 + "`", "check(s) `3a 4`", "`Edit` on `" + f + "`",
				remedState + remedGateDir + remedPass1 + ".authorization.md", "decision proceed DP-<s>-<n> --release AUTHORIZE " + remedPass1})
		}
		for _, f := range []string{remedState + "pipeline-snapshot" + ".md", remedState + "pipeline-snapshot-history" + ".md",
			remedState + "validation-cycle-log" + ".md", remedState + "pipeline-continuation-log" + ".md",
			remedState + "implementation-artifacts/sprint-status.yaml", remedPending, remedEsc + "notes/x" + ".md",
			remedDocs + "gate-resolution-p2" + ".md", remedState + "ai-dlc-update/x" + ".md", "notes" + ".txt", ".claude/x" + ".md",
			remedState + "other" + ".md", remedState + "spawn-ledger.jsonl.txt"} {
			b.allow("a free path", f)
			b.allow("a free path", b.path(f))
		}
		b.allow("a teammate", remedArch, remedAgentCallOf("a1b2c3d4e"))
		b.allow("a tool that edits nothing", remedArch, func(p *Payload) { p.ToolName = "NotebookEdit" })
		b.allow("no path", "")
		b.allow("input of another shape", remedArch, func(p *Payload) { p.ToolInput = []byte(`["file_path"]`) })
		b.deny("a NUL and a line end in the path", "do\x00cs/x"+".md\n", nil)
		if err := os.Remove(b.path(remedState + record.SnapshotName)); err != nil {
			t.Fatal(err)
		}
		b.allow("no pipeline here", remedArch)
	})
}

// A guarded file is held under every name that leads to it, and a permitted name that leads to a guarded file is not
// permitted.
func TestRemedHeldNames(t *testing.T) {
	basetest.Beside(t)
	b := remedNew(t)
	b.verdict(remedPass1, remedFail("core", "3a"), true)
	b.put(remedArch, "x")
	b.put(remedStory, "x")
	link := func(to, from string) {
		if err := os.MkdirAll(filepath.Dir(b.path(from)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(b.path(to), b.path(from)); err != nil {
			t.Fatal(err)
		}
	}
	link("docs", "elsewhere")
	link(remedArch, "one"+".md")
	link(remedArch, remedEsc+"linked"+".md")
	for _, f := range []string{"elsewhere/new" + ".md", "one" + ".md", remedEsc + "linked" + ".md", "elsewhere/deep/er/new" + ".md"} {
		b.deny("a link to a guarded file", f, nil)
	}
	b.allow("the escalation directory itself", remedEsc+"plain"+".md")
	if _, err := os.Stat(b.path("DOCS")); err == nil {
		b.deny("another spelling of the directory", "DOCS/architecture"+".md", nil)
		b.deny("another spelling of the directory", b.path("Docs/new"+".md"), nil)
		link("docs", "ADOCS")
		b.deny("the same, a link to that directory beside it", "DOCS/architecture"+".md", nil)
	} else {
		t.Log("not run: this disk opens a name by its stored spelling alone")
	}
	b.put("plain/x"+".md", "x")
	b.allow("its nearest neighbour", "plain/x"+".md")
}

// What a pass that nothing binds may and may not do.
func TestRemedUnboundPass(t *testing.T) {
	basetest.Beside(t)
	b := remedNew(t)
	b.verdict(remedPass1, remedFail("core", "3a"), true)
	b.verdict(remedPass2, remedFail("core"), false)
	b.deny("a clean pass nothing binds", remedArch, []string{"Gate pass `" + remedPass1 + "`", "check(s) `3a`",
		"THE NEWEST FILE IN THE GATE DIRECTORY IS NOT THIS PASS.", remedPass2 + remedVerdictSuffix, "within 900s AFTER"})
	if f := b.flow(); !strings.Contains(f, "-- GATE_VERDICT_UNBOUND\n- Session: s-1\n") || !strings.Contains(f, "-- GATE_REMEDIATION_DENIED\n") ||
		strings.Index(f, "GATE_VERDICT_UNBOUND") > strings.Index(f, "GATE_REMEDIATION_DENIED") {
		t.Errorf("the flow log: %s", f)
	}

	b.verdict(remedPass2, remedFail("core", "4=S7 let it"), false)
	b.escalate(remedEntryText("S7 let it", "OVERRIDDEN", "", remedQuoted(remedAt, remedSaid)))
	b.deny("its own waiver", remedArch, []string{"Gate pass `" + remedPass2 + "`", "check(s) `4`",
		"THIS PASS IS UNBOUND", "OTHER PASSES STILL OWED A REPAIR, newest first: `" + remedPass1 + "` (3a)"})

	b.verdict(remedPass2, "{", false)
	b.allow("a newest file that is no verdict", remedArch)
	if !strings.Contains(b.flow(), "GATE_STATE_UNADJUDICABLE") {
		t.Error("the flow log does not say the gate could not be judged")
	}

	c := remedNew(t)
	c.verdict(remedOld, remedFail("core"), true)
	c.verdict(remedPass1, "7", false)
	c.verdict(remedPass2, remedFail("core"), false)
	c.deny("a record nobody can read", remedArch, []string{"`(unreadable)`", "UNREADABLE GATE RECORDS: `" + remedPass1 + remedVerdictSuffix + "`"})

	d := remedNew(t)
	d.verdict(remedOld, remedFail("core", "3a"), false)
	d.verdict(remedPass2, remedFail("core"), false)
	d.deny("nothing bound: every pass counts", remedArch, []string{"Gate pass `" + remedOld + "`"})
	d.put(remedState+remedGateDir+remedOld+remedVerdictSuffix, remedFail("core"))
	d.allow("nothing bound and nothing failing", remedArch)
	if !strings.Contains(d.flow(), "there is nothing to convict on: ALLOWED.") {
		t.Errorf("the flow log: %s", d.flow())
	}
}

// A ledger that cannot be read to its end leaves the pass bound; a row that is no object spoils nothing.
func TestRemedLedgers(t *testing.T) {
	basetest.Beside(t)
	ledger := remedState + remedGateDir + ".verdict-writes.jsonl"
	for name, c := range map[string]struct {
		tail string
		deny bool
	}{
		"whole":                    {"", true},
		"a number on a line":       {"1\nnull\n[]\n\"x\"\n", true},
		"a row over several lines": {"{\n\"ts\": \"2030-01-01T00:00:00Z\"\n}\n", true},
		"a line that is not JSON":  {"{\"ts\":\n", false},
		"a word":                   {"broken\n", false},
	} {
		b := remedNew(t)
		b.verdict(remedPass1, remedFail("core", "3a"), true)
		b.verdict(remedPass2, remedFail("core"), false)
		b.put(ledger, b.read(ledger)+c.tail)
		if got := b.call(remedArch).Deny != ""; got != c.deny {
			t.Errorf("%s: refused %v, want %v", name, got, c.deny)
		}
	}
	b := remedNew(t)
	b.put(remedState+remedGateDir+remedPass2+remedVerdictSuffix, remedFail("core"))
	b.put(remedState+remedGateDir+remedPass1+remedVerdictSuffix, remedFail("core", "3a"))
	b.allow("no ledger at all: the newest pass is taken at its word", remedArch)
	b.put(remedState+remedGateDir+remedPass2+remedVerdictSuffix, remedFail("core", "4"))
	b.deny("and so is a failing one", remedArch, []string{"check(s) `4`"})
}

// The operator's suppressions and waivers, taken only when the words are found.
func TestRemedDispositions(t *testing.T) {
	remedBoth(t, func(t *testing.T, opts ...basetest.Option) {
		good, bad := remedQuoted(remedAt, remedSaid), remedQuoted(remedAt, "words nobody ever said here")
		late := remedQuoted("2030-01-01T23:29:59Z", remedSaid)
		for name, c := range map[string]struct {
			fails   []string
			entries []string
			deny    bool
			words   []string
		}{
			"suppressed":                     {[]string{"3a"}, []string{remedEntryText("one", "SUPPRESSED", "[core] 3a", good)}, false, nil},
			"suppressed, catalog left out":   {[]string{"3a"}, []string{remedEntryText("one", "SUPPRESSED", "3a", good)}, false, nil},
			"a part of the id":               {[]string{"3a"}, []string{remedEntryText("one", "SUPPRESSED", "[core] 3", good)}, true, nil},
			"one of two":                     {[]string{"3a", "4"}, []string{remedEntryText("one", "SUPPRESSED", "[core] 3a", good)}, true, []string{"check(s) `4`", " 1 other FAIL(s) are under an in-force suppression"}},
			"words nobody said":              {[]string{"3a"}, []string{remedEntryText("one", "SUPPRESSED", "[core] 3a", bad)}, true, []string{"unverified-citation:1"}},
			"words said at another time":     {[]string{"3a"}, []string{remedEntryText("one", "SUPPRESSED", "[core] 3a", late)}, true, nil},
			"waived to the minute":           {[]string{"4=S7 let it"}, []string{remedEntryText("S7 let it", "OVERRIDDEN", "", remedQuoted("2030-01-02T01:30Z", remedSaid))}, false, nil},
			"suppressed to the minute":       {[]string{"3a"}, []string{remedEntryText("one", "SUPPRESSED", "[core] 3a", remedQuoted("2030-01-02T01:30Z", remedSaid))}, false, nil},
			"suppressed, a minute hours off": {[]string{"3a"}, []string{remedEntryText("one", "SUPPRESSED", "[core] 3a", remedQuoted("2030-01-01T09:30Z", remedSaid))}, true, []string{"unverified-citation:1"}},
			"waived, a minute hours off":     {[]string{"4=S7 let it"}, []string{remedEntryText("S7 let it", "OVERRIDDEN", "", remedQuoted("2030-01-02T09:30Z", remedSaid))}, true, nil},
			"waived":                         {[]string{"4=S7 let it"}, []string{remedEntryText("S7 let it", "OVERRIDDEN", "", good)}, false, nil},
			"waived for another sprint":      {[]string{"4=S70 let it"}, []string{remedEntryText("S70 let it", "OVERRIDDEN", "", good)}, true, nil},
			"waived on words nobody said":    {[]string{"4=S7 let it"}, []string{remedEntryText("S7 let it", "OVERRIDDEN", "", bad)}, true, nil},
			"a plain failure under a waiver": {[]string{"4", "4=S7 let it"}, []string{remedEntryText("S7 let it", "OVERRIDDEN", "", good)}, true, []string{" 1 other check(s) are FAIL_WAIVED under a verified waiver"}},
			"an entry that is not one":       {[]string{"3a"}, []string{"## one\nnothing\n"}, true, nil},
			"no entry at all":                {[]string{"3a"}, nil, true, []string{"no-escalations-file:"}},
		} {
			b := remedNew(t, opts...)
			b.verdict(remedPass1, remedFail("core", c.fails...), true)
			if c.entries != nil {
				b.escalate(c.entries...)
			}
			if !c.deny {
				b.allow(name, remedArch)
				if !strings.Contains(b.flow(), "-- GATE_REMEDIATION_SUPPRESSED\n") {
					t.Errorf("%s: the flow log does not say why: %s", name, b.flow())
				}
				continue
			}
			b.deny(name, remedArch, c.words)
		}
		b := remedNew(t, opts...)
		b.verdict(remedPass1, remedFail("ext", "3a"), true)
		b.escalate(remedEntryText("one", "SUPPRESSED", "[core] 3a", good))
		b.deny("another catalog", remedArch, nil)
	})
}

// A repair record lifts the pass whose nonce it holds, for a check that is owed, by an agent the session shows.
func TestRemedRepairRecord(t *testing.T) {
	basetest.Beside(t)
	beside := remedState + remedGateDir + remedPass1 + ".repair.md"
	planned := func(sprint string) string {
		return remedState + remedPlanning + sprint + "/gate-planning-repair-p1" + ".md"
	}
	good := remedRepairText(remedPass1, remedWho, "3a")
	for name, c := range map[string]struct {
		file, text string
		lifts      bool
		why        string
	}{
		"beside the verdict":          {beside, good, true, ""},
		"in the sprint's directory":   {planned("s7"), good, true, ""},
		"in a later sprint's":         {planned("s8"), good, true, ""},
		"in a directory of no sprint": {planned("sx"), good, true, ""},
		"in an earlier sprint's":      {planned("s6"), good, false, "older sprint directories not searched: 1"},
		"for another pass":            {planned("s7"), remedRepairText(remedOld, remedWho, "3a"), false, "no verified operator authorization\n"},
		"with no agent":               {beside, "# " + remedPass1 + "\n", false, "no remediator_agent_id"},
		"with the role's name":        {beside, remedRepairText(remedPass1, "remediator", "3a"), false, "is not an agent id"},
		"with a short id":             {beside, remedRepairText(remedPass1, "a1b2c3d", "3a"), false, "is not an agent id"},
		"for a part of the check":     {beside, remedRepairText(remedPass1, remedWho, "3 a 3ab"), false, "repaired_checks names none of the live FAILs (3a)"},
		"by an agent nobody saw":      {beside, remedRepairText(remedPass1, "a1b2c3d4e", "3a"), false, "appears in NO dispatch"},
	} {
		b := remedNew(t)
		b.verdict(remedPass1, remedFail("core", "3a"), true)
		b.put(c.file, c.text)
		if c.lifts {
			b.allow(name, remedArch)
			if !strings.Contains(b.flow(), "Lifted by repair record: "+remedPass1+" (3a): "+b.path(c.file)) {
				t.Errorf("%s: the flow log: %s", name, b.flow())
			}
			continue
		}
		b.deny(name, remedArch, nil)
		if !strings.Contains(b.flow(), c.why) {
			t.Errorf("%s: the flow log does not say %q: %s", name, c.why, b.flow())
		}
	}

	b := remedNew(t)
	b.verdict(remedPass1, remedFail("core", "3a"), true)
	b.put(beside, good)
	b.allow("no transcript", remedArch, func(p *Payload) { p.TranscriptPath = "" })
	if !strings.Contains(b.flow(), "-- GATE_REMEDIATION_UNCORROBORATED\n") {
		t.Errorf("the flow log: %s", b.flow())
	}
	b.deny("a transcript that is a directory", remedArch, nil, func(p *Payload) { p.TranscriptPath = t.TempDir() })
	b.deny("too little time", remedArch, []string{"THE VERIFICATION RAN OUT OF TIME"}, remedLeft(b, remedReadTime-1))
	b.allow("just enough", remedArch, remedLeft(b, remedReadTime))

	// The agent's id counts on a line of the transcript that is UTF-8 text.
	saw := remedUser("2030-01-02T01:40:00Z", "dispatched "+remedWho)
	for name, c := range map[string]struct {
		transcript string
		lifts      bool
	}{
		"a byte that is no character before the id":  {strings.Replace(saw, "dispatched", "\xff", 1), false},
		"a cut character before the id":              {strings.Replace(saw, "dispatched", "\xe2\x82", 1), false},
		"a byte that is no character after the id":   {strings.Replace(saw, remedWho, remedWho+"\xff", 1), false},
		"a bad line, then a sound one":               {strings.Replace(saw, "dispatched", "\xff", 1) + saw, true},
		"the bad byte on the line before":            {"\xff\n" + saw, true},
		"the bad byte on the line after":             {saw + "\xff\n", true},
		"a letter outside ASCII, and no end of line": {strings.TrimSuffix(strings.Replace(saw, "dispatched", "\u00e9\u20ac", 1), "\n"), true},
	} {
		b := remedNew(t)
		b.verdict(remedPass1, remedFail("core", "3a"), true)
		b.put(beside, good)
		b.put(b.transcript, c.transcript)
		if c.lifts {
			b.allow(name, remedArch)
			continue
		}
		b.deny(name, remedArch, nil)
		if !strings.Contains(b.flow(), "appears in NO dispatch") {
			t.Errorf("%s: the flow log: %s", name, b.flow())
		}
	}

	// Two passes owed, one record: the other pass is still owed.
	c := remedNew(t)
	c.verdict(remedPass1, remedFail("core", "3a"), true)
	c.verdict(remedPass2, remedFail("core", "4"), false)
	c.put(remedState+remedGateDir+remedPass2+".repair.md", remedRepairText(remedPass2, remedWho, "4"))
	c.deny("one record for two passes", remedArch, []string{"Gate pass `" + remedPass2 + "`"})
	c.put(beside, good)
	c.allow("a record each", remedArch)
}

// An operator's authorization, by quote and by timed decision.
func TestRemedAuthorization(t *testing.T) {
	file := remedState + remedGateDir + remedPass1 + ".authorization.md"
	released := map[string]bool{}
	basetest.Stub(t, record.DecVerifyVerb, func(w base.World, args []string) base.Result {
		if args[0] == "DP-7-3" {
			return base.Result{Values: map[string]string{"outcome": record.DecRefused}}
		}
		if args[0] == "DP-7-4" {
			return base.Result{Exit: 1, Values: map[string]string{"outcome": record.DecReleased}}
		}
		if released[strings.Join(args[:4], " ")] {
			return base.Result{Values: map[string]string{"outcome": record.DecReleased}}
		}
		return base.Result{Exit: 1, Values: map[string]string{"outcome": record.DecRefused}}
	})
	released["DP-7-1 --release AUTHORIZE "+remedPass1] = true
	for name, c := range map[string]struct {
		text  string
		lifts bool
		log   string
	}{
		"the operator's words":              {"operator_authorization: " + remedQuoted(remedAt, remedSaid) + "\n", true, "unbounded-citation: 0 -- verified within the window around " + remedAt},
		"a date alone":                      {"operator_authorization: " + remedQuoted("2030-01-02", remedSaid) + "\n", true, "unbounded-citation: 1"},
		"a time to the minute":              {"operator_authorization: " + remedQuoted("2030-01-02T01:30Z", remedSaid) + "\n", true, "unbounded-citation: 0 -- verified within the window around 2030-01-02T01:30Z"},
		"a minute hours from the words":     {"operator_authorization: " + remedQuoted("2030-01-02T09:30Z", remedSaid) + "\n", false, ""},
		"words nobody said":                 {"operator_authorization: " + remedQuoted(remedAt, "words nobody ever said here") + "\n", false, ""},
		"words said at another time":        {"operator_authorization: " + remedQuoted("2030-01-01T23:29:59Z", remedSaid) + "\n", false, ""},
		"a decision asked and not released": {"timed_decision: DP-7-3\n", false, ""},
		"a decision whose check failed":     {"timed_decision: DP-7-4\n", false, ""},
		"too short a quote":                 {"operator_authorization: " + remedQuoted(remedAt, "go on") + "\n", false, ""},
		"a timed decision":                  {"timed_decision: DP-7-1\n", true, "timed decision DP-7-1"},
		"one not released":                  {"timed_decision: DP-7-2\n", false, ""},
		"one with words after it":           {"timed_decision: DP-7-1 and more\n", false, ""},
		"words before a decision":           {"operator_authorization: nothing\ntimed_decision: DP-7-1\n", false, ""},
		"no words, then a decision":         {"operator_authorization:  \ntimed_decision: DP-7-1\n", true, ""},
		"an odd space before it":            {"\u00a0operator_authorization: x\ntimed_decision: DP-7-1\n", false, ""},
		"not text":                          {"\xff\ntimed_decision: DP-7-1\n", false, ""},
		"a NUL":                             {"\x00\ntimed_decision: DP-7-1\n", false, ""},
	} {
		b := remedNew(t)
		b.verdict(remedPass1, remedFail("core", "3a"), true)
		b.put(file, c.text)
		if !c.lifts {
			b.deny(name, remedArch, nil)
			continue
		}
		b.allow(name, remedArch)
		if !strings.Contains(b.flow(), "Lifted by VERIFIED operator authorization") || !strings.Contains(b.flow(), c.log) {
			t.Errorf("%s: the flow log: %s", name, b.flow())
		}
		b.deny(name+", out of time", remedArch, []string{"THE VERIFICATION RAN OUT OF TIME"}, remedLeft(b, 0))
	}
	b := remedNew(t)
	b.verdict(remedPass1, remedFail("core", "3a"), true)
	b.put(remedState+remedGateDir+remedOld+".authorization.md", "timed_decision: DP-7-1\n")
	b.deny("another pass's authorization", remedArch, nil)
}
