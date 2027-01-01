package round

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func convRecordOf(kind string, more ...string) convRecordFacts {
	return convRecordFactsOf([]byte(convSceneRecord(kind, 2, "b", "c", more...)))
}

func convRecordPasses() []convPass {
	return []convPass{
		{File: "d/x-adversarial-p1.md", Sha: convShaKey(convSceneSha("a")), Verdict: "EXIT_CONDITION_MET"},
		{File: "d/x-adversarial-p2.md", Sha: convShaKey(convSceneSha("b")), Verdict: "DIVERGENT_HARD_BLOCK"},
	}
}

func TestConvRecordBound(t *testing.T) {
	ps := convRecordPasses()
	for _, c := range []struct {
		name string
		f    convRecordFacts
		want string // a part of the reason, "" for none
	}{
		{"sound", convRecordOf("CUT_SCOPE"), ""},
		{"a path to the same name", convRecordOf("CUT_SCOPE", "resolves: some/where/x-adversarial-p2.md"), ""},
		{"another pass", convRecordOf("CUT_SCOPE", "resolves: x-adversarial-p1.md"), "it resolves"},
		{"no pass", convRecordOf("CUT_SCOPE", "resolves:"), "it resolves '<none>'"},
		{"a name with U+00A0 before it", convRecordOf("CUT_SCOPE", "resolves: \u00a0x-adversarial-p2.md"), "it resolves"},
		{"no kind", convRecordOf(""), "resolution: <none>"},
		{"a kind in small letters", convRecordOf("cut_scope"), "not a resolution kind"},
		{"a kind with a letter more", convRecordOf("CUT_SCOPE."), "not a resolution kind"},
		{"slashes after the name", convRecordOf("CUT_SCOPE", "resolves: x-adversarial-p2.md//"), ""},
		{"slashes alone", convRecordOf("CUT_SCOPE", "resolves: //"), "it resolves"},
		{"a kind with an accent", convRecordOf("CUT_SCOP\u00c9"), "not a resolution kind"},
		{"a frozen scope", convRecordOf("FREEZE_" + "SCOPE"), "freezing text"},
		{"other bytes before", convRecordOf("CUT_SCOPE", "artifact_sha_before: "+convSceneSha("a")), "and x-adversarial-p2.md reviewed"},
		{"no bytes before", convRecordOf("CUT_SCOPE", "artifact_sha_before:"), "artifact_sha_before=<none>"},
	} {
		got := convRecordBound(c.f, ps, 1)
		if (got == "") != (c.want == "") || !strings.Contains(got, c.want) || (got != "" && strings.Count(got, "Fix: ") != 1) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	ps[1].Sha = ""
	if got := convRecordBound(convRecordOf("CUT_SCOPE", "artifact_sha_before:"), ps, 1); got != "" {
		t.Errorf("a pass with no sha: %q", got)
	}
	if got := convRecordBound(convRecordOf("CUT_SCOPE"), ps, 1); got != "" {
		t.Errorf("a pass with no sha, a record with one: %q", got)
	}
}

func TestConvRecordKind(t *testing.T) {
	ps := convRecordPasses()
	for _, c := range []struct {
		name          string
		f             convRecordFacts
		cut, archived bool // a removed span was shown; the archive exists
		want          string
	}{
		{"a cut that shrank", convRecordOf("CUT_SCOPE"), false, false, ""},
		{"a cut by one byte", convRecordOf("CUT_SCOPE", "artifact_bytes_after: 899"), false, false, ""},
		{"a cut of the same size", convRecordOf("CUT_SCOPE", "artifact_bytes_after: 900"), false, false, "did not shrink"},
		{"the same size and a span", convRecordOf("CUT_SCOPE", "artifact_bytes_after: 900"), true, false, ""},
		{"no count before", convRecordOf("CUT_SCOPE", "artifact_bytes_before:"), false, false, "did not shrink"},
		{"no count after", convRecordOf("CUT_SCOPE", "artifact_bytes_after:"), false, false, "did not shrink"},
		{"counts past every number", convRecordOf("CUT_SCOPE", "artifact_bytes_before: 99999999999999999998", "artifact_bytes_after: 99999999999999999999"), false, false, "did not shrink"},
		{"the count after unfilled", convRecordOf("CUT_SCOPE", "artifact_bytes_after: PENDING"), false, false, ""},
		{"that, with no count before", convRecordOf("CUT_SCOPE", "artifact_bytes_after: PENDING", "artifact_bytes_before:"), false, false, "did not shrink"},
		{"a cut that names nothing", convRecordOf("CUT_SCOPE", "scope_delta:"), false, false, "no `scope_delta:`"},

		{"back to an earlier pass", convRecordOf("REVERT_REPAIR", "artifact_sha_after: "+convSceneSha("a")), false, false, ""},
		{"back to the same bytes", convRecordOf("REVERT_REPAIR", "artifact_sha_after: "+convSceneSha("b")), false, false, "the sha of no pass before"},
		{"back to nothing", convRecordOf("REVERT_REPAIR", "artifact_sha_after:"), false, false, "the sha of no pass before"},
		{"a revert not filled", convRecordOf("REVERT_REPAIR", "artifact_sha_after: PENDING"), false, false, ""},

		{"changed", convRecordOf("CHANGE_APPROACH"), false, false, ""},
		{"not changed", convRecordOf("CHANGE_APPROACH", "artifact_sha_after: "+convSceneSha("b")), false, false, "did not change"},
		{"changed to nothing", convRecordOf("CHANGE_APPROACH", "artifact_sha_after:"), false, false, "did not change"},
		{"not made yet", convRecordOf("CHANGE_APPROACH", "artifact_sha_after: PENDING"), false, false, ""},
		{"not made yet, from the letters its word holds", convRecordOf("CHANGE_APPROACH", "artifact_sha_before: ED", "artifact_sha_after: PENDING"), false, false, ""},
		{"changed, not said how", convRecordOf("CHANGE_APPROACH", "scope_delta:"), false, false, "no `scope_delta:`"},
		{"on nobody's word", convRecordOf("CHANGE_APPROACH", "operator_authorization:"), false, false, "no authorization"},
		{"on a timer", convRecordOf("CHANGE_APPROACH", "operator_authorization:", "timed_decision: DP-7-2"), false, false, ""},

		{"restarted", convRecordOf("RESTART_CYCLE", "archive: d/old"), false, true, ""},
		{"restarted into nothing", convRecordOf("RESTART_CYCLE", "archive: d/old"), false, false, "does not exist"},
		{"restarted, no archive named", convRecordOf("RESTART_CYCLE"), false, true, "does not exist"},

		{"re-opened", convRecordOf("REOPEN_AFTER_MET"), false, false, ""},
		{"re-opened on the same bytes", convRecordOf("REOPEN_AFTER_MET", "artifact_sha_after: "+convSceneSha("b")), false, false, "did not change"},
		{"re-opened, not said why", convRecordOf("REOPEN_AFTER_MET", "scope_delta:"), false, false, "no `scope_delta:`"},
		{"the spec, nothing named", convRecordOf("REOPEN_AFTER_MET", "artifact: a/SPEC"+".md"), false, false, "names no CAP-<n>"},
		{"the spec, a capability named", convRecordOf("REOPEN_AFTER_MET", "artifact: a/SPEC"+".md", "scope_delta: CAP-12 moved"), false, false, ""},
		{"the spec, a requirement named", convRecordOf("REOPEN_AFTER_MET", "artifact: a/SPEC"+".md (v2)", "scope_delta: FR-S7-3 moved"), false, false, ""},
		{"the spec, a small letter", convRecordOf("REOPEN_AFTER_MET", "artifact: a/SPEC"+".md", "scope_delta: cap-12 moved"), false, false, "names no CAP-<n>"},
	} {
		cut := "no span was shown"
		if c.cut {
			cut = ""
		}
		got := convRecordKind(c.f, ps, 1, cut, c.archived)
		if (got == "") != (c.want == "") || !strings.Contains(got, c.want) || (got != "" && strings.Count(got, "Fix: ") != 1) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	// The way out of a revert to bytes no earlier pass reviewed: PENDING is taken for the last pass alone.
	nowhere := convRecordOf("REVERT_REPAIR", "artifact_sha_after: "+convSceneSha("e"))
	if got := convRecordKind(nowhere, ps[:2], 1, "", false); !strings.Contains(got, "Fix: "+convMadeRevert) {
		t.Errorf("for the last pass: %q", got)
	}
	if got := convRecordKind(nowhere, append(ps[:2:2], ps[1]), 1, "", false); !strings.Contains(got, "Fix: restore the bytes an earlier pass reviewed") || strings.Contains(got, "PENDING") {
		t.Errorf("for an earlier pass: %q", got)
	}
}

func TestConvRecordMenu(t *testing.T) {
	for v, want := range map[string]bool{"2": true, "3 (A, B, C)": true, "1": false, "": false, "0": false, "two": false, "1 (was 0)": false, "1, then 2": true,
		"\u0662": false, "02": true, "99999999999999999999": true} {
		if got := convOptionsTwo(v); got != want {
			t.Errorf("options %q: %v", v, got)
		}
	}
	for v, want := range map[string]bool{"": true, " \t": true, "none": true, "NONE": true, "(none)": true, "**none**": true, "\u201cnone\u201d": true, "none given": true,
		"n/a": true, "-": true, "[]": true, "TBD": true, "0": true, "B": false, "option A": false, "nonesuch": false, "n\u00f3ne": false, "no\vB": true} {
		if got := convNoOption(v); got != want {
			t.Errorf("recommended %q: %v", v, got)
		}
	}
	if s := convMenu(convRecordOf("CUT_SCOPE", "options_presented: 1")); !strings.Contains(s, "options_presented=1") {
		t.Errorf("%q", s)
	}
	if s := convMenu(convRecordOf("CUT_SCOPE", "recommended_option: none")); !strings.Contains(s, "names no recommended one") {
		t.Errorf("%q", s)
	}
	if s := convMenu(convRecordOf("CUT_SCOPE")); s != "" {
		t.Errorf("%q", s)
	}
	for q, short := range map[string]bool{"go ahead now": false, "go ahead no": true, "": true, "go   ahead\t no": true, "g\u00e9 ahead now": false} {
		if got := convQuoteShort(q); (got != "") != short {
			t.Errorf("quote %q: %q", q, got)
		}
	}
}

func TestConvRecordAfter(t *testing.T) {
	c64, d64 := convSceneSha("c"), convSceneSha("d")
	both := []string{"artifact_sha_after: PENDING", "artifact_bytes_after: PENDING"}
	last := convAfterIn{Resolved: "x-p2.md", Last: true}
	walked := convAfterIn{Resolved: "x-p2.md"}
	next := convAfterIn{Resolved: "x-p2.md", Next: "x-p3.md", NextDir: "d", NextSha: c64, Read: convMadeNext{After: true}}
	full := last
	full.Full = true
	other, back, seen := next, next, next
	other.NextSha, back.NextSha, seen.NextSha = d64, convSceneSha("b"), "x="+convSceneSha("a")
	other.Read, back.Read, seen.Read = convMadeNext{}, convMadeNext{Before: true}, convMadeNext{Back: convSceneSha("a")}
	for _, c := range []struct {
		name     string
		in       convAfterIn
		f        convRecordFacts
		bad, fix string // "" and "" for nothing wrong
	}{
		{"filled", last, convRecordOf("CHANGE_APPROACH"), "", ""},
		{"unfilled, the repair to come", last, convRecordOf("CHANGE_APPROACH", both...), "", ""},
		{"a cut, the same", last, convRecordOf("CUT_SCOPE", both...), "", ""},
		{"unfilled at the gate", full, convRecordOf("CHANGE_APPROACH", both...), "still reads PENDING; artifact_bytes_after still reads PENDING", "shasum -a 256"},
		{"one field unfilled at the gate", full, convRecordOf("CHANGE_APPROACH", both[1]), "artifact_bytes_after still reads PENDING", "wc -c"},
		{"unfilled under a pass", walked, convRecordOf("CHANGE_APPROACH", both...), "still reads PENDING", "write artifact_sha_after"},
		{"words beside it", last, convRecordOf("CHANGE_APPROACH", "artifact_sha_after: PENDING, soon"), "reads 'PENDING, soon'", "write PENDING alone"},
		{"a revert unfilled", last, convRecordOf("REVERT_REPAIR", both...), "", ""},
		{"a revert unfilled at the gate", full, convRecordOf("REVERT_REPAIR", both...), "still reads PENDING; artifact_bytes_after still reads PENDING", "restore the bytes of the earlier pass"},
		{"a revert unfilled under a pass", walked, convRecordOf("REVERT_REPAIR", both...), "still reads PENDING", "restore the bytes of the earlier pass"},
		{"words beside it, on a revert", last, convRecordOf("REVERT_REPAIR", "artifact_sha_after: PENDING, soon"), "on CHANGE_APPROACH, CUT_SCOPE and REVERT_REPAIR", "write PENDING alone in both after fields and dispatch the restore"},
		{"a restart unfilled", last, convRecordOf("RESTART_CYCLE", both...), "which RESTART_CYCLE does not take", "move this series' pass files"},
		{"a re-open unfilled", last, convRecordOf("REOPEN_AFTER_MET", both...), "which REOPEN_AFTER_MET does not take", "do not write a second record"},
		{"what the next pass read", next, convRecordOf("CHANGE_APPROACH"), "", ""},
		{"other than the next pass read", other, convRecordOf("CHANGE_APPROACH"), "declares this record and reviewed " + d64, "write artifact_sha_after: " + d64},
		{"the next pass read the unrepaired bytes", back, convRecordOf("CHANGE_APPROACH"), "read the unrepaired bytes", "move x-p3.md out of d/"},
		{"the same, on a revert", back, convRecordOf("REVERT_REPAIR"), "read the unrepaired bytes", "restore the bytes of the pass whose sha"},
		{"a revert to bytes nobody reviewed", other, convRecordOf("REVERT_REPAIR"), "did not read the reverted bytes", "restore the bytes of the pass whose sha"},
		{"a revert to bytes a pass reviewed", seen, convRecordOf("REVERT_REPAIR"), "declares this record and reviewed", "write artifact_sha_after: " + convSceneSha("a")},
	} {
		c.in.F = c.f
		bad, fix := convAfterJudge(c.in)
		if (bad == "") != (c.bad == "") || !strings.Contains(bad, c.bad) || !strings.Contains(fix, c.fix) || (c.in.Last && fix != "" && !strings.HasSuffix(fix, "do not write a second record")) {
			t.Errorf("%s: %q / %q", c.name, bad, fix)
		}
	}
}

func TestConvRecordSpans(t *testing.T) {
	long := "twenty bytes of text"
	for in, want := range map[string][]string{
		`gone: "` + long + `".`:                    {long},
		"gone: `" + long + "`":                     {long},
		"gone: \u201c" + long + "\u201d":           {long},
		`gone: "` + long[1:] + `"`:                 nil,
		`gone: "` + long + "`":                     nil,
		`"" "` + long + `" and "` + long + ` two"`: {long, long + " two"},
		`gone: '` + long + `'`:                     nil,
	} {
		if got := convCutSpans(in); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %q", in, got)
		}
	}
	rec := "<!-- " + convRecordOpen + "\nscope_delta: first\n  second\v third\nresolution: X\n more\n" + convRecordClose + " -->\nscope_delta: out\n"
	if got := convDeltaText([]byte(rec)); got != " first second third " {
		t.Errorf("delta %q", got)
	}
	a, b := convSceneSha("a"), convSceneSha("b")
	pair := func(s, h string) mergeAdvDerivePair { return mergeAdvDerivePair{Stem: s, Sha: h} }
	for in, want := range map[string][]mergeAdvDerivePair{
		a:                               {pair("-", a)},
		"x=" + a + "\ty@" + b:           {pair("x", a), pair("y", b)},
		"X\u00c9=" + base.UpperASCII(a): {pair("X\u00c9", a)},
		"x=" + a[1:] + " " + a + "0":    nil,
		"x\u00a0y=" + a:                 {pair("x\u00a0y", a)},
	} {
		if got := convCutPairs(in); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %+v", in, got)
		}
	}
	for _, c := range []struct {
		before, after []string
		want          bool
	}{{[]string{"a span"}, nil, true}, {[]string{"a span"}, []string{"other"}, true}, {[]string{"a span"}, []string{"other", "a span too"}, false}, {[]string{"no"}, nil, false}} {
		if got := convSpanGone([]string{"nothing", "span"}, c.before, c.after); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}

func TestConvRecordNames(t *testing.T) {
	for name, want := range map[string]bool{"x-resolution-p2.md": true, "x-resolution-p2-again.md": true, ".x-resolution-p2.md": false, "x-resolution-2.md": false,
		"x-resolution-p2.md.bak": false, "-resolution-p.md": true, "x-RESOLUTION-p2.md": false} {
		if got := convSiblingRecord(name); got != want {
			t.Errorf("%q: %v", name, got)
		}
	}
	for _, c := range []struct {
		a, b string
		want bool
	}{{"x-resolution-p2.md", "x-resolution-p10.md", true}, {"x-resolution-p10.md", "x-resolution-p2.md", false}, {"a-resolution-p2.md", "b-resolution-p2.md", true},
		{"b-resolution-p2.md", "a-resolution-p2.md", false}, {"z/a-resolution-p2.md", "a/a-resolution-p2.md", false}, {"x-resolution-p02.md", "x-resolution-p2.md", true}} {
		if got := convRecordBefore(c.a, c.b); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
	if got := convOneLine("a\tb\nc\rd\x7f\u00e9"); got != "a b c d \u00e9" {
		t.Errorf("%q", got)
	}
}

// A cut whose bytes did not fall, shown by a span: from the merge's snapshot, the file on disk, or a commit.
func TestConvRecordCutShown(t *testing.T) {
	basetest.Beside(t)
	const span = "the export path that nobody asked for"
	before, after := "# doc\n"+span+"\n", "# doc\nsomething longer than the text it replaces, by far\n"
	build := func(s *convScene, delta string) *convScene {
		s.approves(2)
		art := s.w.Root + "/plan/doc.md"
		s.put(art, after)
		s.pass(1, "EXIT_CONDITION_NOT_MET", 1, 0, "a")
		s.pass(2, "DIVERGENT_HARD_BLOCK", 2, 0, "", "artifact: plan/doc.md", "artifact_sha: "+convSha([]byte(before)))
		s.rec("CUT_SCOPE", 2, "b", "c", "artifact_sha_before: "+convSha([]byte(before)), "artifact_sha_after: "+convSha([]byte(after)),
			"artifact_bytes_before: 10", "artifact_bytes_after: 20", "scope_delta: cut \""+delta+"\"")
		return s
	}
	snap := func(s *convScene, data string) {
		p, ok := record.MergeSnapshotPath(s.dir, convSha([]byte(before)))
		if !ok {
			t.Fatal("no snapshot path")
		}
		s.put(p, data)
	}
	s := build(convSceneNew(t), span)
	s.want("the bytes before are nowhere", "DIVERGENT")
	snap(s, before)
	s.want("from the snapshot", "RESOLVED")
	snap(s, before+"moved")
	s.want("a snapshot of other bytes", "DIVERGENT")
	s = build(convSceneNewToChange(t, basetest.OnlyThisTest), span)
	s.put(s.w.Root+"/plan/doc.md", before)
	convTestGit(t, s.w, s.w.Root, "2026-05-01T00:00:00Z", "add", "-f", "plan/doc.md")
	convTestGit(t, s.w, s.w.Root, "2026-05-01T00:00:00Z", "-c", "maintenance.auto=false", "-c", "gc.auto=0", "commit", "-q", "-m", "doc")
	s.want("the bytes after are nowhere", "DIVERGENT")
	s.put(s.w.Root+"/plan/doc.md", after)
	s.want("from a commit", "RESOLVED")
	s = build(convSceneNew(t), "words that were never in the file")
	snap(s, before)
	s.want("a span the pass did not review", "DIVERGENT")
	s = build(convSceneNew(t), "# doc and more than twenty bytes")
	snap(s, before+"# doc and more than twenty bytes\n")
	s.want("a snapshot under another sha", "DIVERGENT")

	// Two files: a span moved into the one the after list leaves out has not gone.
	s = convSceneNew(t)
	s.approves(1)
	schema, _ := base.InLayout(s.w.Layout, "core/schemas/sprint-status.json")
	s.put(s.w.Root+"/"+schema, convSceneSchema(t, "sprint-status.json"))
	one, two := "one\n"+span+"\n", "two\n"
	s.put(s.w.Root+"/st/one.md", "one, now a good deal longer than before\n")
	s.put(s.w.Root+"/st/two.md", two+span+"\n")
	for _, d := range []string{one, two} {
		p, _ := record.MergeSnapshotPath(s.dir, convSha([]byte(d)))
		s.put(p, d)
	}
	now, _ := os.ReadFile(s.w.Root + "/st/one.md")
	list := "one=" + convSha([]byte(one)) + " two=" + convSha([]byte(two))
	s.pass(1, "DIVERGENT_HARD_BLOCK", 2, 0, "", "artifact: st", "artifact_sha: "+list)
	s.rec("CUT_SCOPE", 1, "b", "c", "artifact_sha_before: "+list, "artifact_sha_after: one="+convSha(now), "artifact_bytes_before: 10", "artifact_bytes_after: 20", "scope_delta: cut `"+span+"`")
	s.want("moved into a file not named after", "DIVERGENT")
	os.Remove(s.w.Root + "/st/two.md")
	s.want("the other file is gone too", "RESOLVED")
}

func TestConvRecordRestart(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t)
	s.approves(1)
	s.pass(1, "DIVERGENT_HARD_BLOCK", 2, 0, "b")
	s.rec("RESTART_CYCLE", 1, "b", "c", "archive: "+s.dir+"/old")
	s.want("no archive", "DIVERGENT")
	s.put(s.dir+"/old/x", "")
	s.want("the archive is there", "RESOLVED")
	s.rec("RESTART_CYCLE", 1, "b", "c", "archive: "+s.dir+"/old/x")
	s.want("the archive is a file", "DIVERGENT")
	s.put(s.recAt(1), strings.ReplaceAll(convSceneRecord("CHANGE_APPROACH", 1, "b", "c"), convRecordOpen, "SOME_OTHER_BLOCK"))
	s.want("no record block", "DIVERGENT")
}

// A cut whose after fields are not filled yet still shows that its span was there.
func TestConvRecordCutUnfilled(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t)
	s.approves(1)
	text := "the export path that nobody asked for\n"
	s.put(s.w.Root+"/plan/doc.md", text)
	s.pass(1, "DIVERGENT_HARD_BLOCK", 2, 0, "", "artifact: plan/doc.md", "artifact_sha: "+convSha([]byte(text)))
	cut := func(span string) {
		s.rec("CUT_SCOPE", 1, "b", "", "artifact_sha_before: "+convSha([]byte(text)), "artifact_sha_after: PENDING", "artifact_bytes_after: PENDING", "artifact_bytes_before:", "scope_delta: \""+span+"\"")
	}
	cut("the export path that nobody asked for")
	s.want("the span is in the pass's bytes", "RESOLVED")
	cut("the import path that nobody asked for")
	s.want("the span is not", "DIVERGENT")
}

func TestConvRecordFileReasons(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t)
	s.pass(1, "DIVERGENT_HARD_BLOCK", 2, 0, "b")
	r := convTestOpen(t, s.w, convModeState, s.args()...)
	s.put(s.dir+"/plain.md", "words\n")
	s.put(s.dir+"/dir.md/x", "")
	for name, want := range map[string]string{"gone.md": "the record does not exist", "dir.md": "the record does not exist", "plain.md": "carries no " + convRecordOpen} {
		if a, err := r.convRecordValid(s.dir+"/"+name, 0); err != nil || a.OK || !strings.Contains(a.Why, want) || strings.Count(a.Why, "Fix: ") != 1 {
			t.Errorf("%s: %+v %v", name, a, err)
		}
	}
	// A record below a directory that may not be entered is there for all anyone can tell.
	s.put(s.dir+"/shut/r.md", "x")
	if err := os.Chmod(s.dir+"/shut", 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(s.dir+"/shut", 0o755)
	if a, err := r.convRecordValid(s.dir+"/shut/r.md", 0); err == nil {
		t.Errorf("a shut directory: %+v", a)
	}
}

func TestConvQuoteOdd(t *testing.T) {
	for q, odd := range map[string]bool{
		"the quick BROWN fox jumps":     false,
		"the \u00e9lan of a\u00a0space": false,
		"\u4e00 \u2014 \u201cx\u201d":   false,
		"the \u00c9lan of it":           true,
		"thir\u212a degrees of it":      true, // the kelvin sign
		"\u0130stanbul and back":        true,
		"\u0416 alone":                  true,
	} {
		if got := convQuoteOdd(q); (got != "") != odd || (odd && strings.Count(got, "Fix: ") != 1) {
			t.Errorf("%q: %q", q, got)
		}
	}
}
