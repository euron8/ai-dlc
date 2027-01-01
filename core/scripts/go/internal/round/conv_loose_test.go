package round

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// A cut shown only by a snapshot of other bytes, or by leaving a file out, lifts nothing and counts as a release; one
// that no reading shows does neither.
func TestConvLooseCut(t *testing.T) {
	basetest.Beside(t)
	const span = "the export path that nobody asked for"
	one, two := "one\n"+span+"\n", "two\n"
	now := "one, now a good deal longer than it was before\n"
	list := "one=" + convSha([]byte(one)) + " two=" + convSha([]byte(two))
	for _, c := range []struct {
		name             string
		before, after    string // what stands under the snapshot of the first file, as reviewed and as repaired
		disk, delta      string
		releases         int
		ok               bool
		afterSha, reason string
	}{
		{"shown", one, now, "", span, 1, true, convSha([]byte(now)), ""},
		{"a snapshot before of other bytes", one + "x", now, "", span, 1, false, convSha([]byte(now)), "Fix"},
		{"a snapshot after of other bytes", one, now + "x", "", span, 1, false, convSha([]byte(now)), "in no snapshot"},
		{"both, and the span still there", one + "x", one, "", span, 0, false, convSha([]byte(now)), "Fix"},
		{"no snapshot after", one, "", "", span, 0, false, convSha([]byte(now)), "in no snapshot"},
		{"moved into the file left out", one, now, two + span, span, 1, false, convSha([]byte(now)), "is gone from"},
		{"a span nobody reviewed", one, now, "", "words that were never in any file", 0, false, convSha([]byte(now)), "is gone from"},
		{"unfilled, a snapshot before of other bytes", one + "x", "", "", span, 1, false, "PENDING", "reviewed"},
		{"unfilled, a span nobody reviewed", one + "x", "", "", "words that were never in any file", 0, false, "PENDING", "reviewed"},
	} {
		s := convSceneNew(t)
		s.approves(1)
		s.put(s.w.Root+"/st/keep.md", "")
		if c.disk != "" {
			s.put(s.w.Root+"/st/two.md", c.disk)
		}
		for sha, text := range map[string]string{convSha([]byte(one)): c.before, convSha([]byte(two)): two, convSha([]byte(now)): c.after} {
			if text != "" {
				p, _ := record.MergeSnapshotPath(s.dir, sha)
				s.put(p, text)
			}
		}
		s.pass(1, convVerdictDivergent, 2, 0, "", "artifact: st", "artifact_sha: "+list)
		after := c.afterSha
		if after != convPending {
			after = "one=" + after
		}
		s.rec("CUT_SCOPE", 1, "b", "c", "artifact_sha_before: "+list, "artifact_sha_after: "+after, "artifact_bytes_before:", "artifact_bytes_after: 20", "scope_delta: cut `"+c.delta+"`")
		r := convTestOpen(t, s.w, convModeState, s.args()...)
		a, err := r.convRecordValid(s.recAt(1), 0)
		if err != nil || a.OK != c.ok || a.Odd != (c.releases == 1 && !c.ok) || !strings.Contains(a.Why, c.reason) {
			t.Errorf("%s: %+v %v", c.name, a, err)
		}
		if err := r.convReleases(); err != nil || r.core.Releases != c.releases {
			t.Errorf("%s: %d releases, want %d, %v", c.name, r.core.Releases, c.releases, err)
		}
	}
}

// A decision another record may cite, once an odd byte is dropped, frees nothing and counts as a release; one that a
// record plainly cites first does not.
func TestConvLooseTimer(t *testing.T) {
	basetest.Beside(t)
	const id = "DP-7-2"
	for name, c := range map[string]struct {
		cites    string
		ok       bool
		releases int
	}{"its own decision": {"DP-7-1", true, 1}, "the same": {id, false, 0}, "the same after a wide blank": {"\u00a0" + id, false, 1}} {
		s := convSceneNew(t)
		s.pass(1, convVerdictNotMet, 1, 0, "a")
		s.pass(2, convVerdictNotMet, 2, 0, "b")
		s.put(s.dir+"/a-resolution-p1.md", convSceneRecord("CHANGE_APPROACH", 1, "a", "b", "operator_authorization:", "options_presented: 1", "resolves: other-adversarial-p1.md", "timed_decision: "+c.cites))
		s.rec("CHANGE_APPROACH", 2, "b", "c", "operator_authorization:", "timed_decision: "+id)
		os.RemoveAll(s.talk)
		r := convTestOpen(t, s.w, convModeState, s.args()...)
		a, err := r.convRecordValid(s.recAt(2), 1)
		if err != nil || a.OK != c.ok || !c.ok && !strings.Contains(a.Why, "already cites") {
			t.Errorf("%s: %+v %v", name, a, err)
		}
		if err := r.convReleases(); err != nil || r.core.Releases != c.releases {
			t.Errorf("%s: %d releases, %v", name, r.core.Releases, err)
		}
	}
}

// A repair or deferral record that is not text repairs, links and defers nothing, and is named.
func TestConvRecordsNoText(t *testing.T) {
	basetest.Beside(t)
	for _, line := range []string{"- edit: \u00e9", "- edit: \xff"} {
		bad := strings.Contains(line, "\xff")
		want := func(text string) string {
			if bad {
				return text
			}
			return ""
		}
		said := func(where string, r *convRun, stderr string) {
			if strings.Contains(stderr+r.failText, "not UTF-8 text") != bad {
				t.Errorf("%s %q: %s\n%s", where, line, r.failText, stderr)
			}
		}
		s := convJ3Scene{convKTestScene(t, "0.948.0", convKDay1, "0.949.0", convKDay3)}
		a, b := convJ3TestSha("a"), convJ3TestSha("b")
		const name = "requirements-adversarial-p1.md"
		p := s.pass(name, convKDay4, "1", convJ3TestDoc("F-1"))
		s.at("requirements-repair-p1.md", convJ3TestEntry("doc", a, b, name+"#F-1", "repaired")+line+"\n")
		r := s.asks("J3 repaired", want("j3!"), p)
		s.drop("requirements-repair-p1.md")
		s.at("requirements-deferral-p1.md", convJ3TestDefer(name+"#F-1", "architecture")+line+"\n")
		s.asks("J3 deferred", want("j3!; j3-deferral!"), p)
		s.drop("requirements-deferral-p1.md")
		s.pass(name, convKDay4, "0", "")
		s.at("coe-deferral-p2.md", convJ3TestDefer("9.md#F-9", "architecture")+line+"\n")
		r = s.asks("J3 deferred to it", want("j3-deferral!"), p)
		said("J3-DEFERRAL", r, "")

		k := convJ3Scene{convKTestScene(t)}
		series := k.open("1", convJ3TestDoc("F-1"))
		k.at("coe-repair-p1.md", convJ3TestEntry("doc", a, b, convP1JName1+"#F-1", "repaired")+line+"\n")
		k.asks("P1J", want("p1j!"), series...)

		const spec, manifest = convHTestDir + convJ2Spec, convHTestDir + convJ2Manifest
		was, disk := convSha([]byte("one\n")), convSha([]byte("two\n"))
		for artifact, sha := range map[string]string{spec: was, manifest: "SPEC=" + was} {
			w, ctl := basetest.World(t)
			convTestPut(t, w, spec, "two\n")
			convTestPut(t, w, manifest, "file: SPEC "+spec+"\n")
			convJ2TestMet(t, w, artifact, sha)
			convTestPut(t, w, convHTestDir+"a-repair-p1.md", convJ2TestTriple(spec, was, disk)+line+"\n")
			seen, res := convJ2TestRun(t, w, convHTestReader(convHTestStamp, "ok", &[]string{}))
			if res != nil || strings.Contains(seen, "FAIL converge-j2") != bad || strings.Contains(seen+ctl.Stdout(), "not UTF-8 text") != bad {
				t.Errorf("J2 %s %q: %s %+v\n%s", artifact, line, seen, res, ctl.Stdout())
			}
		}

		// A record that carries the bytes to those on disk does not answer for one beside it that cannot be read.
		for artifact, sha := range map[string]string{spec: was, manifest: "SPEC=" + was} {
			w, _ := basetest.World(t)
			convTestPut(t, w, spec, "two\n")
			convTestPut(t, w, manifest, "file: SPEC "+spec+"\n")
			convJ2TestMet(t, w, artifact, sha)
			convTestPut(t, w, convHTestDir+"a-repair-p1.md", convJ2TestTriple(spec, was, disk))
			convTestPut(t, w, convHTestDir+"b-repair-p1.md", convHTestGood+line+"\n")
			seen, res := convJ2TestRun(t, w, convHTestReader(convHTestStamp, "ok", &[]string{}))
			if res != nil || strings.Contains(seen, "FAIL converge-j2") != bad || strings.Contains(seen, "b-repair-p1.md: line ") != bad {
				t.Errorf("J2 beside another, %s %q: %s %+v", artifact, line, seen, res)
			}
		}

		for file, says := range map[string]string{"prd-repair-p1.md": "is no text: line ", "arch-repair-p1.md": "is no text: line "} {
			w, _ := basetest.World(t)
			convHTestSeries(t, w, convHTestAfter)
			convTestPut(t, w, convHTestDir+file, convHTestGood+line+"\n")
			r := convTestOpen(t, w, convModeFull, "--series", convHTestDir+"prd-adversarial-")
			r.h.stamp = convHTestReader("", "no-stamp", &[]string{})
			if res := r.convArmH(); res != nil || strings.Contains(r.failText, says) != bad || (len(r.findings) != 0) != bad {
				t.Errorf("H %s %q: %+v %s", file, line, res, r.failText)
			}
		}
		w, _ := basetest.World(t)
		convHTestSeries(t, w, convHTestAfter)
		convTestPut(t, w, convHTestDir+"prd-repair-p1.md", convHTestGood+line+"\n")
		convTestPut(t, w, convHTestDir+"arch-repair-p1.md", convHTestGood)
		r = convTestOpen(t, w, convModeFull, "--series", convHTestDir+"prd-adversarial-")
		r.h.stamp = convHTestReader(convHTestStamp, "ok", &[]string{})
		if res := r.convArmH(); res != nil || strings.Contains(r.failText, "is no text (line ") != bad {
			t.Errorf("H beside another: %+v %s", res, r.failText)
		}
	}
}

// A pass that cannot be held against a ledger read as a run of values, for a directory that cannot be looked at,
// stops the run; one whose directory is gone has no row.
func TestConvLedgerPlaceUnread(t *testing.T) {
	basetest.Beside(t)
	s := convLedgerScene(t, 1, true)
	r := convTestOpen(t, s.w, convModeState, s.args()...)
	data, err := os.ReadFile(s.ledger())
	if err != nil {
		t.Fatal(err)
	}
	if rows, err := r.attestDamaged(data); err != nil || len(rows) != 1 || !rows[0].HasRow {
		t.Fatalf("sound: %+v %v", rows, err)
	}
	keep := r.stateDir
	for _, c := range []struct{ state, file string }{{keep, s.dir + "/shut/in/x-adversarial-p1.md"}, {s.dir + "/shut/in", s.passAt(1)}} {
		s.put(s.dir+"/shut/in/x", "")
		r.stateDir, r.ord.Files[0] = c.state, c.file
		if err := os.Chmod(s.dir+"/shut", 0); err != nil {
			t.Fatal(err)
		}
		rows, err := r.attestDamaged(data)
		os.Chmod(s.dir+"/shut", 0o755)
		if err == nil || !strings.Contains(err.Error(), "cannot be held against the write ledger") {
			t.Errorf("%+v: %+v %v", c, rows, err)
		}
		os.RemoveAll(s.dir + "/shut")
		if rows, err := r.attestDamaged(data); rows != nil || err != nil {
			t.Errorf("%+v, gone: %+v %v", c, rows, err)
		}
	}
}

// The instruction beside UNFILLED prints a record's name quoted when it is odd, and hands it on as it is.
func TestConvUnfilledOddName(t *testing.T) {
	basetest.Beside(t)
	for _, odd := range []string{"x\u2028y", "x\u0085y"} {
		s := convSceneNew(t)
		s.pass(1, convVerdictDivergent, 2, 0, "b")
		s.put(s.dir+"/"+odd+"-resolution-p1.md", convSceneRecord("REOPEN_AFTER_MET", 1, "b", "", "artifact_sha_after: PENDING"))
		os.RemoveAll(s.talk)
		r := s.want(odd, "UNFILLED")
		if out := s.c.Stdout(); strings.Contains(out, odd) || strings.Count(out, "\t") != 2 || !strings.Contains(r.Values[ConvValueFix], odd) {
			t.Errorf("%q: %q %+v", odd, out, r.Values)
		}
	}
}

// A pass refused that a looser reading could still count holds the series at UNFILLED, whatever the series would be
// without it; a pass no reading can count leaves it with no state.
func TestConvHeld(t *testing.T) {
	basetest.Beside(t)
	big := "99999999999999999999"
	for name, c := range map[string]struct {
		verdict, crit, major string
		more                 string
		held                 bool
	}{
		"a byte that is no text":        {convVerdictNotMet, "0", "8", "tool: \xff", true},
		"a zero before the number":      {convVerdictNotMet, "0", "010", "", true},
		"a number too large":            {convVerdictNotMet, big, "8", "", true},
		"underived with a zero before":  {convVerdictNotMet, "0", "8", "findings_major_underived: 010", true},
		"repaired, a number too large":  {convVerdictNotMet, "0", "8", "shard_tool_use_ids: 01=toolu_x\nfindings_major_repair_introduced: " + big, true},
		"a word nobody knows":           {"D\u017fNE", "0", "8", "", true},
		"no count":                      {convVerdictNotMet, "", "8", "", false},
		"no count and one with a zero":  {convVerdictNotMet, "", "010", "", false},
		"no major and one with a zero":  {convVerdictNotMet, "010", "", "", false},
		"a word of its own with a zero": {"DONE", "0", "010", "", false},
	} {
		for _, last := range []string{convVerdictNotMet, convVerdictMet} {
			s := convSceneNew(t)
			lines := []string{"verdict: " + c.verdict, "findings_critical: " + c.crit, "findings_major: " + c.major, "invoked_at: 2026-05-01T01:00:00Z", "artifact_sha: " + convSceneSha("a")}
			if c.more != "" {
				lines = append(lines, c.more)
			}
			s.put(s.passAt(1), string(convCoreBlock(lines...)))
			major := 8
			if last == convVerdictMet {
				major = 0
			}
			s.pass(2, last, 0, major, "b")
			state, fix := "", ""
			if c.held {
				state, fix = ConvStateUnfilled, s.passAt(1)+": the pass"
			}
			r := s.want(name+", "+last, state)
			if r.Values[ConvValueOutcome] != ConvOutcomeUnadjudicable || !strings.HasPrefix(r.Values[ConvValueFix], fix) || (r.Values[ConvValueFix] != "") != c.held || convSceneArms(r.Findings) != "a" {
				t.Errorf("%s, %s: %+v", name, last, r)
			}
			if c.held && (r.Values[ConvValuePass] != s.passAt(2) || strings.Count(r.Values[ConvValueFix], "Fix: ") != 1 || strings.Count(s.c.Stdout(), "\t") != 2) {
				t.Errorf("%s, %s: %q %+v", name, last, s.c.Stdout(), r.Values)
			}
			if h := ConvHookState(s.w, s.args()); h.Exit != 1 || h.Values[ConvValueState] != state {
				t.Errorf("%s, %s, hooks: %+v", name, last, h)
			}
			if g := s.full(); g.Exit != 1 || g.Values[ConvValueState] != "" || g.Values[ConvValueFix] != "" {
				t.Errorf("%s, %s, gate: %+v", name, last, g)
			}
		}
	}
	// Two such passes: the first is named.
	s := convSceneNew(t)
	for n := 1; n < 3; n++ {
		s.put(s.passAt(n), string(convCoreBlock("verdict: "+convVerdictNotMet, "findings_critical: 0", "findings_major: 010")))
	}
	if r := s.want("two", ConvStateUnfilled); !strings.HasPrefix(r.Values[ConvValueFix], s.passAt(1)+": ") {
		t.Errorf("two: %+v", r.Values)
	}
}

// What only a looser reading takes lifts nothing and counts as a release; what no reading takes does neither. Each
// row's reason is said, and an after-state that is unfilled as well is said first.
func TestConvLooseRecord(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t)
	s.approves(2)
	s.pass(1, convVerdictNotMet, 1, 0, "a")
	s.pass(2, convVerdictDivergent, 2, 0, "b")
	for name, c := range map[string]struct {
		kind    string
		more    []string
		ok, odd bool
		says    []string
	}{
		"sound":                             {"CHANGE_APPROACH", nil, true, false, nil},
		"a kind with a dot":                 {"CHANGE.APPROACH", nil, false, true, []string{"not a resolution kind"}},
		"a kind that opens with a star":     {"*CHANGE_APPROACH", nil, false, true, []string{"not a resolution kind"}},
		"a kind in brackets":                {"[A-Z_]*", nil, false, true, []string{"not a resolution kind"}},
		"a pattern that matches no kind":    {".*NOBODY", nil, false, false, []string{"not a resolution kind"}},
		"a word that is no kind":            {"CHANGE_APPROACHES", nil, false, false, []string{"not a resolution kind"}},
		"a delta of one wide blank":         {"CHANGE_APPROACH", []string{"scope_delta: \v"}, false, true, []string{"nothing but blanks"}},
		"the same, on a revert":             {"REVERT_REPAIR", []string{"artifact_sha_after: " + convSceneSha("a"), "scope_delta: \v"}, true, false, nil},
		"options that add up as digits":     {"CHANGE_APPROACH", []string{"options_presented: 1, 1"}, false, true, []string{"two or more"}},
		"one option":                        {"CHANGE_APPROACH", []string{"options_presented: 1"}, false, false, []string{"two or more"}},
		"none, in brackets":                 {"CHANGE_APPROACH", []string{"recommended_option: [none]"}, false, true, []string{"no recommended one"}},
		"none, in parentheses":              {"CHANGE_APPROACH", []string{"recommended_option: (none)"}, false, false, []string{"no recommended one"}},
		"a kind that opens with a dash":     {"-eCHANGE_APPROACH", nil, false, true, []string{"not a resolution kind"}},
		"none, before a wide blank":         {"CHANGE_APPROACH", []string{"recommended_option: none\u00a0really"}, false, true, []string{"no recommended one"}},
		"nil, with a dot on its capital":    {"CHANGE_APPROACH", []string{"recommended_option: n\u0130l"}, false, true, []string{"no recommended one"}},
		"an option before a wide blank":     {"CHANGE_APPROACH", []string{"recommended_option: B\u00a0really"}, true, false, nil},
		"a delta of one wide blank, UTF-8":  {"CHANGE_APPROACH", []string{"scope_delta: \u00a0"}, false, true, []string{"nothing but blanks"}},
		"a letter before the sha before":    {"CHANGE_APPROACH", []string{"artifact_sha_before: \u00e8" + convSceneSha("b")}, false, true, []string{"`artifact_sha_before`", "outside ASCII"}},
		"a letter in the sha after":         {"CHANGE_APPROACH", []string{"artifact_sha_after: s=\u00e8" + convSceneSha("b")}, false, true, []string{"`artifact_sha_after`", "outside ASCII"}},
		"a letter in a stem of the after":   {"CHANGE_APPROACH", []string{"artifact_sha_after: \u00e8=" + convSceneSha("c")}, true, false, nil},
		"an artifact before a wide blank":   {"CHANGE_APPROACH", []string{"artifact: PLAN.md\u2003x"}, false, true, []string{"`artifact`", "blank"}},
		"an artifact with a letter":         {"CHANGE_APPROACH", []string{"artifact: PL\u00c9N.md x"}, true, false, nil},
		"a decision before a wide blank":    {"CHANGE_APPROACH", []string{"operator_authorization:", "timed_decision: DP-7-2\u00a0"}, false, true, []string{"`timed_decision`", "outside ASCII"}},
		"a cut whose bytes are past number": {"CUT_SCOPE", []string{"artifact_bytes_after: 99999999999999999999"}, false, true, []string{"did not shrink"}},
		"a cut that grew":                   {"CUT_SCOPE", []string{"artifact_bytes_after: 901"}, false, false, []string{"did not shrink"}},
		"that, with no count before":        {"CUT_SCOPE", []string{"artifact_bytes_before:", "artifact_bytes_after: 99999999999999999999"}, false, false, []string{"did not shrink"}},
		"unfilled, and options like digits": {"REOPEN_AFTER_MET", []string{"artifact_sha_after: PENDING", "options_presented: 1, 1"}, false, true, []string{"does not take. Fix: ", " And it declares options_presented=1, 1"}},
	} {
		s.rec(c.kind, 2, "b", "c", c.more...)
		r := convTestOpen(t, s.w, convModeState, s.args()...)
		a, err := r.convRecordValid(s.recAt(2), 1)
		if err != nil || a.OK != c.ok || a.Odd != c.odd {
			t.Errorf("%s: %+v %v", name, a, err)
		}
		for _, say := range c.says {
			if !strings.Contains(a.Why, say) {
				t.Errorf("%s: %q lacks %q", name, a.Why, say)
			}
		}
	}
}

// A pass whose verdict, sha or artifact turns on the locale is refused, holds the series and closes nothing.
func TestConvPassOneReading(t *testing.T) {
	basetest.Beside(t)
	sha := convSceneSha("a")
	for name, c := range map[string]struct {
		verdict, sha, artifact, at string
	}{
		"sound":                         {convVerdictMet, sha, "a.md x", ""},
		"a verdict of small letters":    {"exit condition met", sha, "a.md", ""},
		"a stem and an artifact":        {convVerdictMet, "\u00e9=" + sha, "\u00c9.md", ""},
		"a long s after the verdict":    {convVerdictMet + "\u017f", sha, "a.md", "`verdict`"},
		"an i with no dot in it":        {"EX\u0131T_CONDITION_MET", sha, "a.md", "`verdict`"},
		"a letter where the sha starts": {convVerdictMet, "s=\u00e9" + sha, "a.md", "`artifact_sha`"},
		"a wide blank in the artifact":  {convVerdictMet, sha, "a.md\u00a0x", "`artifact`"},
	} {
		s := convSceneNew(t)
		rel, _ := base.InLayout(s.w.Layout, "core/schemas/sprint-status.json")
		s.put(s.w.Root+"/"+rel, convSceneSchema(t, "sprint-status.json"))
		s.put(s.passAt(1), string(convCoreBlock("verdict: "+c.verdict, "findings_critical: 0", "findings_major: 0", "invoked_at: 2026-05-01T01:00:00Z", "artifact: "+c.artifact, "artifact_sha: "+c.sha)))
		state, exit := ConvStateConverged, 0
		if c.at != "" {
			state, exit = ConvStateUnfilled, 1
		}
		r := s.want(name, state)
		if (r.Values[ConvValueOutcome] == ConvOutcomeUnadjudicable) != (c.at != "") || !strings.Contains(r.Values[ConvValueFix], c.at) {
			t.Errorf("%s: %+v", name, r)
		}
		if g := s.full(); g.Exit != exit {
			t.Errorf("%s, gate: %+v", name, g)
		}
	}
}

// A line of a repair record that a reader acts on and that has two readings makes the record none; prose does not.
func TestConvRecordOneReading(t *testing.T) {
	basetest.Beside(t)
	a, b, c := convJ3TestSha("a"), convJ3TestSha("b"), convJ3TestSha("c")
	const blank = "holds a blank that is no plain space "
	for line, says := range map[string]string{
		"- edit: a \u2014 b\u00a0c \u00e9":                            "",
		"- derivation: \u00a0":                                        "",
		"a\u00a0- source: x":                                          "",
		"\u00a0a source: x":                                           "",
		"- artifact: \u00c9.md":                                       "",
		"- source: x#F-1 \u2014 a finding":                            "",
		"- artifact_sha_after: \u00e9=" + b:                           "",
		"- artifact_sha_before: " + a + " \u2014 as told, na\u00efve": "",
		"- artifact_sha_before: none \u2014 a new file":               "",
		"- artifact_sha_after: \u00e9" + b[2:]:                        "",
		"- artifact_sha_after: 1=\u00e9" + b[2:]:                      "",
		"- artifact_sha_after: 1=\u00e9" + b[1:]:                      "holds a character outside ASCII in `artifact_sha_after`",
		"- artifact_sha_after: x \u00e9" + b[1:]:                      "holds a character outside ASCII in `artifact_sha_after`",
		"``` \u00a0":                                                  "",
		"\u00a0### x":                                                 "",
		"ASSEMBLED: \u00c9.md sha256=" + b:                            "",
		"- edit: a\x00":                                               "holds a NUL byte",
		"\u00a0- disposition: repaired":                               blank + "ahead of `disposition`",
		"- \u2003edit: x":                                             blank + "ahead of `edit`",
		"\u00a0derivation: x":                                         blank + "ahead of `derivation`",
		"- disposition: repaired\u00a0x":                              blank + "in `disposition`",
		"- source: x#F-1\u00a0y":                                      blank + "in `source`",
		"- artifact: x\u2003y":                                        blank + "in `artifact`",
		"- deferred-to: stories\u00a0":                                blank + "in `deferred-to`",
		"- artifact_sha_before: 1=" + a + "\u00a0":                    blank + "in `artifact_sha_before`",
		"- artifact_sha_after: \u00e9" + b[1:]:                        "holds a character outside ASCII in `artifact_sha_after`",
		"- artifact_sha_after: \u00e9" + b[1:] + "\vx=1":              "holds a character outside ASCII in `artifact_sha_after`",
		"- artifact_sha_after: \u00e9" + b[1:] + "\fx@1":              "holds a character outside ASCII in `artifact_sha_after`",
		"\u00a0```":                 "opens a code fence behind",
		"\u2003 ~~~ sh":             "opens a code fence behind",
		"<!-- shard: 1.md\u00a0-->": blank + "in its shard marker",
		"x: ASSEMBLED: d.md sha256=" + b + "\u00e9": "holds a character outside ASCII beside its sha256",
	} {
		if got := convHText([]byte("x\n" + line + "\n")); (got == "") != (says == "") || !strings.Contains(got, says) || got != "" && !strings.HasPrefix(got, "line 2 ") {
			t.Errorf("%q: %q, want %q", line, got, says)
		}
	}
	s, k := convJ3Scene{convKTestScene(t, "0.948.0", convKDay1, "0.949.0", convKDay3)}, convJ3Scene{convKTestScene(t)}
	w, _ := basetest.World(t)
	convHTestSeries(t, w, convHTestAfter)
	for _, line := range []string{"- edit: \u00e9", "- edit: \x00", "\u00a0- artifact: other", "- source: other#F-2\u00a0", "- artifact_sha_after: \u00e9" + c[1:]} {
		bad := line != "- edit: \u00e9"
		want := func(text string) string {
			if bad {
				return text
			}
			return ""
		}
		const name = "requirements-adversarial-p1.md"
		p := s.pass(name, convKDay4, "1", convJ3TestDoc("F-1"))
		s.at("requirements-repair-p1.md", convJ3TestEntry("doc", a, b, name+"#F-1", "repaired")+line+"\n")
		s.asks("J3 "+line, want("j3!"), p)
		s.drop("requirements-repair-p1.md")
		s.at("requirements-deferral-p1.md", convJ3TestDefer(name+"#F-1", "architecture")+line+"\n")
		s.asks("J3 deferred "+line, want("j3!"), p)
		s.drop("requirements-deferral-p1.md")
		series := k.open("1", convJ3TestDoc("F-1"))
		k.at("coe-repair-p1.md", convJ3TestEntry("doc", a, b, convP1JName1+"#F-1", "repaired")+line+"\n")
		k.asks("P1J "+line, want("p1j!"), series...)
		convTestPut(t, w, convHTestDir+"prd-repair-p1.md", convHTestGood+line+"\n")
		r := convTestOpen(t, w, convModeFull, "--series", convHTestDir+"prd-adversarial-")
		r.h.stamp = convHTestReader("", "no-stamp", &[]string{})
		if res := r.convArmH(); res != nil || (len(r.findings) != 0) != bad {
			t.Errorf("H %q: %+v %s", line, res, r.failText)
		}
	}
}

// A record that is not text is named once in a run.
func TestConvNotTextOnce(t *testing.T) {
	s := convSceneNew(t)
	s.pass(1, convVerdictNotMet, 1, 0, "a")
	r := convTestOpen(t, s.w, convModeFull, s.args()...)
	for range 2 {
		if !r.convNotText("d/a-repair-p1.md", []byte("x\n\xff\n")) || r.convNotText("d/b-repair-p1.md", []byte("x\n\u00e9\n")) {
			t.Error("text")
		}
	}
	if !r.convNotText("d/c-repair-p1.md", []byte("\xff\n")) || !strings.Contains(s.c.Stdout(), "d/c-repair-p1.md: line 1 holds bytes") {
		t.Error("a second record is named too")
	}
	if n := strings.Count(s.c.Stdout(), "d/a-repair-p1.md: line 2 holds bytes"); n != 1 {
		t.Errorf("said %d times", n)
	}
}
