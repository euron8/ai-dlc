package round

import (
	"cmp"
	"fmt"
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

// A story that the after list leaves out and that is still there with the quoted span is no cut, in whichever form the pass named it. One
// that is gone, or that no longer holds the span, is.
func TestConvRecordCutForms(t *testing.T) {
	basetest.Beside(t)
	const span = "the export path that nobody asked for"
	one, less, two := "# one\n"+span+"\n", "# one\nsomething else\n", "# two\nthe second story\n"
	for _, c := range []struct {
		name, before, after, disk string // disk: the first story now, "" for gone
		unresolved                bool   // the path of the first story cannot be resolved
		cut                       bool
		link                      bool // the artifact is asked for by a link to the first story
	}{
		{"a bare sha, the story gone", convFormSha("", one), convFormSha("7-2-b", two), "", false, true, false},
		{"a bare sha, the story still there", convFormSha("", one), convFormSha("7-2-b", two), one, false, false, false},
		{"a bare sha, the span cut from it", convFormSha("", one), convFormSha("7-2-b", two), less, false, true, false},
		{"a bare sha, its story named by the stem, and the span back since", convFormSha("", one), convFormSha("7-1-a", less), one, false, true, false},
		{"a list, its story named with the ending, and the span back since", convFormSha("7-1-a", one), convFormSha("7-1-a.md", less), one, false, true, false},
		{"a list, the first story still there", convFormSha("7-1-a", one) + " " + convFormSha("7-2-b", two), convFormSha("7-2-b", two), one, false, false, false},
		{"a list, the first story gone", convFormSha("7-1-a", one) + " " + convFormSha("7-2-b", two), convFormSha("7-2-b", two), "", false, true, false},
		{"a list, not resolved, the span cut", convFormSha("7-2-b", two) + " " + convFormSha("7-1-a", one), convFormSha("7-2-b", two) + " " + convFormSha("7-1-a", less), less, true, true, false},
		{"by a link, the story still there", convFormSha("", one), convFormSha("7-2-b", two), one, false, false, true},
		{"by a link, its story named by the stem, and the span back since", convFormSha("", one), convFormSha("7-1-a", less), one, false, true, true},
	} {
		for _, ceiling := range []string{"1", "0"} {
			s, rel, at := convFormScene(t)
			s.approves(1)
			s.c.SetEnv(ConvReleaseCeilingEnv, ceiling)
			s.put(at("7-2-b.md"), two)
			if c.disk != "" {
				s.put(at("7-1-a.md"), c.disk)
			}
			for _, text := range []string{one, less, two} {
				s.madeKept(convSha([]byte(text)), text)
			}
			art := "artifact: " + rel + "/7-1-a.md"
			if c.link {
				if err := os.Symlink(at("7-1-a.md"), s.w.Root+"/linked.md"); err != nil {
					t.Fatal(err)
				}
				art = "artifact: linked.md"
			}
			s.pass(1, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+c.before)
			s.pass(2, convVerdictNotMet, 1, 0, "", art, "artifact_sha: "+c.after, "resolves_divergence: x-resolution-p1.md")
			s.rec("CUT_SCOPE", 1, "a", "b", art, "artifact_sha_before: "+c.before, "artifact_sha_after: "+c.after,
				"artifact_bytes_before: 10", "artifact_bytes_after: 20", "scope_delta: cut `"+span+"`")
			look, seen := "lstat "+at("7-1-a.md"), map[string]bool{}
			if c.unresolved {
				s.w.FS = convUnreadFS{s.w.FS, look, seen}
			}
			name := c.name + ", ceiling " + ceiling
			if c.cut {
				s.want(name, ConvStateContinue)
			} else {
				state := map[string]string{"1": ConvStateDivergent, "0": ConvStateCeiling}[ceiling]
				if r := s.want(name, state); !strings.Contains(fmt.Sprint(r.Findings), "is still there with the quoted span in it. Fix: remove scope so that the bytes fall") && ceiling == "1" {
					t.Errorf("%s: %+v", name, r.Findings)
				}
				// The printed fix, followed once: the scope removed.
				s.put(at("7-1-a.md"), less)
				s.want(name+", the fix followed", ConvStateContinue)
			}
			if !c.cut && ceiling == "1" {
				// The same with no later pass: what is printed then, followed once.
				if err := os.Remove(s.passAt(2)); err != nil {
					t.Fatal(err)
				}
				s.put(at("7-1-a.md"), one)
				s.want(name+", the last pass", ConvStateDivergent)
				if !strings.Contains(s.c.Stderr(), "Then name in artifact_sha_after every reviewed file that is still there, with the sha it has now.") {
					t.Errorf("%s, the last pass: %s", name, s.c.Stderr())
				}
				s.put(at("7-1-a.md"), less)
				s.rec("CUT_SCOPE", 1, "a", "b", art, "artifact_sha_before: "+c.before, "artifact_sha_after: "+convFormSha("7-1-a", less)+" "+convFormSha("7-2-b", two),
					"artifact_bytes_before: 10", "artifact_bytes_after: 20", "scope_delta: cut `"+span+"`")
				s.want(name+", the last pass, the fix followed", ConvStateResolved)
			}
			if c.unresolved && !seen[look] {
				t.Errorf("%s: the file was not looked at", name)
			}
		}
	}
}

// A bare after sha is of the story that was reviewed after it, not of the one that `artifact:` of the record or of the pass names: a listed
// story still there with the span is no cut, and one that was cut is. A closed series answers the same where artifact: is the directory in
// which the stories lie; where it is a story no code found the other one there, and a closed series keeps that answer.
func TestConvRecordCutBareAfter(t *testing.T) {
	basetest.Beside(t)
	const span = "the export path that nobody asked for"
	one, less, two := "# one\n"+span+"\n", "# one\nsomething else\n", "# two\nthe second story\n"
	for _, dir := range []bool{true, false} { // p1's artifact: is the stories directory, or the first story
		for _, c := range []struct {
			after, disk string
			closed      bool
			state       string
		}{
			{convFormSha("", two), less, false, ConvStateDivergent},
			{convFormSha("", two), one, false, ConvStateDivergent},
			{convFormSha("7-2-b", two), one, false, ConvStateDivergent},
			{convFormSha("", two), less, true, ConvStateConverged},
			{convFormSha("", two), one, true, map[bool]string{true: ConvStateDivergent, false: ConvStateConverged}[dir]},
			{convFormSha("7-2-b", two), one, true, map[bool]string{true: ConvStateDivergent, false: ConvStateConverged}[dir]},
		} {
			s, rel, at := convFormScene(t)
			s.approves(1)
			s.put(at("7-1-a.md"), c.disk)
			s.put(at("7-2-b.md"), two)
			for _, text := range []string{one, two} {
				s.madeKept(convSha([]byte(text)), text)
			}
			first := rel
			if !dir {
				first += "/7-1-a.md"
			}
			before := convFormSha("7-1-a", one) + " " + convFormSha("7-2-b", two)
			s.pass(1, convVerdictDivergent, 2, 0, "", "artifact: "+first, "artifact_sha: "+before)
			verdict, crit := convVerdictNotMet, 1
			if c.closed {
				verdict, crit = convVerdictMet, 0
			}
			s.pass(2, verdict, crit, 0, "", "artifact: "+rel+"/7-2-b.md", "artifact_sha: "+c.after, "resolves_divergence: x-resolution-p1.md")
			s.rec("CUT_SCOPE", 1, "a", "b", "artifact: "+rel+"/7-1-a.md", "artifact_sha_before: "+before, "artifact_sha_after: "+c.after,
				"artifact_bytes_before: 10", "artifact_bytes_after: 20", "scope_delta: cut `"+span+"`")
			name := fmt.Sprintf("under the directory %v, after %.9s, %d bytes on disk, closed %v", dir, c.after, len(c.disk), c.closed)
			r := s.want(name, c.state)
			if c.state == ConvStateDivergent && !c.closed {
				// The refusal names the line, the file that p2 read and whose sha it is. Its fix, followed once: that file in the line, and the scope
				// removed where it still stands.
				if said := fmt.Sprint(r.Findings); c.after == convFormSha("", two) && !(dir && c.disk == one) { // there the text refuses it first
					for _, want := range []string{"x-adversarial-p2.md declares it and reviewed ", "/7-2-b.md, and the record's `artifact:` line and artifact_sha_after name ", "/7-1-a.md, and that sha is the one ",
						"/7-2-b.md had when x-adversarial-p1.md reviewed it", "Fix: write `artifact: ", "/7-2-b.md` in the record"} {
						if !strings.Contains(said, want) {
							t.Errorf("%s: no %q in %s", name, want, said)
						}
					}
				}
				s.put(at("7-1-a.md"), less)
				s.rec("CUT_SCOPE", 1, "a", "b", "artifact: "+rel+"/7-2-b.md", "artifact_sha_before: "+before, "artifact_sha_after: "+c.after,
					"artifact_bytes_before: 10", "artifact_bytes_after: 20", "scope_delta: cut `"+span+"`")
				s.want(name+", the fix followed", ConvStateContinue)
			}
		}
	}
}

// A cut that was made and whose after sha is bare stands, though the span came back since, where the pass that declares the record names that
// story. Where artifact: of the resolved pass is the directory the story is found as it always was, and the record is refused as before.
func TestConvRecordCutBareSince(t *testing.T) {
	basetest.Beside(t)
	const span = "the export path that nobody asked for"
	one, less, two := "# one\n"+span+"\n", "# one\nsomething else\n", "# two\nthe second story\n"
	for _, c := range []struct {
		name, first, after, next, state string // first: the artifact: of p1, "" for the directory; next: that of p2
		lists                           string // what p2 lists, "" for the after sha as the record writes it
	}{
		{"under its stem", "/7-1-a.md", convFormSha("7-1-a", less), "7-1-a.md", ConvStateContinue, ""},
		{"bare", "/7-1-a.md", convFormSha("", less), "7-1-a.md", ConvStateContinue, ""},
		{"bare, of the other story", "/7-1-a.md", convFormSha("", two), "7-2-b.md", ConvStateDivergent, ""},
		{"bare, under the directory", "", convFormSha("", less), "7-1-a.md", ConvStateDivergent, ""},
		{"bare, of the other story and named for this one, under the directory", "", convFormSha("", two), "7-1-a.md", ConvStateDivergent, ""},
		{"bare, and p2 lists the story", "/7-1-a.md", convFormSha("", less), "7-1-a.md", ConvStateContinue, convFormSha("7-1-a", less)},
		{"bare, of other bytes than p2 lists for the story", "/7-1-a.md", convFormSha("", two), "7-1-a.md", ConvStateUnfilled, convFormSha("7-1-a", less)},
	} {
		s, rel, at := convFormScene(t)
		s.approves(1)
		s.put(at("7-1-a.md"), one+"and a line\n")
		s.put(at("7-2-b.md"), two)
		for _, text := range []string{one, less, two} {
			s.madeKept(convSha([]byte(text)), text)
		}
		before := convFormSha("7-1-a", one) + " " + convFormSha("7-2-b", two)
		s.pass(1, convVerdictDivergent, 2, 0, "", "artifact: "+rel+c.first, "artifact_sha: "+before)
		s.pass(2, convVerdictNotMet, 1, 0, "", "artifact: "+rel+"/"+c.next, "artifact_sha: "+cmp.Or(c.lists, c.after), "resolves_divergence: x-resolution-p1.md")
		s.rec("CUT_SCOPE", 1, "a", "b", "artifact: "+rel+"/7-1-a.md", "artifact_sha_before: "+before, "artifact_sha_after: "+c.after,
			"artifact_bytes_before: 10", "artifact_bytes_after: 20", "scope_delta: cut `"+span+"`")
		s.want(c.name, c.state)
	}
}

// Where the stories directory cannot be known and artifact: is no directory either, a story the after list leaves out was not looked for, so
// the series is not judged. Under a directory it was, and it is gone. A closed series does not ask it, and stays converged at the gate too.
func TestConvRecordCutNotLooked(t *testing.T) {
	basetest.Beside(t)
	const span = "the export path that nobody asked for"
	one, two := "# one\n"+span+"\n", "# two\nthe second story\n"
	for _, c := range []struct {
		name        string
		schema, dir bool
		there       bool
		closed      bool
		state       string
		exit        int
	}{
		{"looked for and there", true, false, true, false, ConvStateDivergent, 1},
		{"looked for and gone", true, false, false, false, ConvStateContinue, 0},
		{"not looked for", false, false, true, false, ConvStateContinue, 0},
		{"not looked for, closed", false, false, true, true, ConvStateConverged, 0},
		{"under a directory, gone", false, true, false, false, ConvStateContinue, 0},
		{"under a directory, there", false, true, true, false, ConvStateDivergent, 1},
	} {
		s, rel, at := convFormScene(t)
		s.approves(1)
		if !c.schema {
			schema, _ := base.InLayout(s.w.Layout, "core/schemas/sprint-status.json")
			if err := os.Remove(s.w.Root + "/" + schema); err != nil {
				t.Fatal(err)
			}
		}
		s.put(at("7-2-b.md"), two)
		if c.there {
			s.put(at("7-1-a.md"), one)
		}
		for _, text := range []string{one, two} {
			s.madeKept(convSha([]byte(text)), text)
		}
		art := "artifact: " + rel + "/7-1-a.md"
		if c.dir {
			art = "artifact: " + rel
		}
		before, after, next := convFormSha("7-2-b", two)+" "+convFormSha("7-1-a", one), convFormSha("7-2-b", two), art
		if !c.schema && !c.dir {
			// The gate cannot read the stories that a last pass lists without the schema either, so this one is bare.
			after, next = convFormSha("", two), "artifact: "+rel+"/7-2-b.md"
		}
		s.pass(1, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+before)
		verdict, crit := convVerdictNotMet, 1
		if c.closed {
			verdict, crit = convVerdictMet, 0
		}
		s.pass(2, verdict, crit, 0, "", next, "artifact_sha: "+after, "resolves_divergence: x-resolution-p1.md")
		s.rec("CUT_SCOPE", 1, "a", "b", art, "artifact_sha_before: "+before, "artifact_sha_after: "+after,
			"artifact_bytes_before: 10", "artifact_bytes_after: 20", "scope_delta: cut `"+span+"`")
		r := s.state()
		if c.closed {
			if g := Converge(s.w, s.args()); g.Exit != 0 || len(g.Findings) != 0 {
				t.Errorf("%s, the gate: exit %d, arms %q %+v\n%s", c.name, g.Exit, convSceneArms(g.Findings), g.Findings, s.c.Stderr())
			}
		}
		if r.Exit != c.exit || r.Values[ConvValueState] != c.state {
			t.Errorf("%s: state %q exit %d, want %q exit %d\n%+v\n%s", c.name, r.Values[ConvValueState], r.Exit, c.state, c.exit, r.Findings, s.c.Stderr())
		}
	}
}

// A last pass is told to name every story that is still there only where a story that was left out is what holds the span.
func TestConvRecordCutNameRest(t *testing.T) {
	basetest.Beside(t)
	const span, says = "the export path that nobody asked for", "Then name in artifact_sha_after every reviewed file that is still there"
	one, less, two := "# one\n"+span+"\n", "# one\nsomething else\n", "# two\nthe second story\n"
	for _, c := range []struct {
		name, after, delta, kept string // kept: what the snapshot of the first story holds
		told                     bool
	}{
		{"a span nobody reviewed", convFormSha("7-2-b", two), "words that were never in any of the files", one, false},
		{"to come, a snapshot of other bytes", "PENDING", span, one + "moved\n", false},
		{"every story named, a snapshot of other bytes", convFormSha("7-1-a", less) + " " + convFormSha("7-2-b", two), span, one + "moved\n", false},
		{"a story left out", convFormSha("7-2-b", two), span, one, true},
	} {
		s, rel, at := convFormScene(t)
		s.approves(1)
		now := one
		if strings.Contains(c.after, "7-1-a") {
			now = less
		}
		s.put(at("7-1-a.md"), now)
		s.put(at("7-2-b.md"), two)
		s.madeKept(convSha([]byte(one)), c.kept)
		for _, text := range []string{less, two} {
			s.madeKept(convSha([]byte(text)), text)
		}
		art, before := "artifact: "+rel+"/7-1-a.md", convFormSha("7-1-a", one)+" "+convFormSha("7-2-b", two)
		s.pass(1, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+before)
		lines := []string{art, "artifact_sha_before: " + before, "artifact_sha_after: " + c.after, "artifact_bytes_before:", "artifact_bytes_after: 20", "scope_delta: cut `" + c.delta + "`"}
		s.rec("CUT_SCOPE", 1, "a", "b", lines...)
		s.want(c.name, ConvStateDivergent)
		if said := s.c.Stderr(); !strings.Contains(said, "it declares CUT_SCOPE and the artifact did not shrink") || strings.Contains(said, says) != c.told {
			t.Errorf("%s: %s", c.name, said)
		}
	}
}

// Both lists bare: the pass that declares the record names the file that its after sha is of. Where that is another story than the resolved
// pass's, and that one is still there with the span, nothing was cut. Where nothing tells the file, and in a closed series, the record is
// taken as before.
func TestConvRecordCutBareBoth(t *testing.T) {
	basetest.Beside(t)
	const span = "the export path that nobody asked for"
	one, less, two := "# one\n"+span+"\n", "# one\nsomething else\n", "# two\nthe second story\n"
	for _, c := range []struct {
		name, disk, next string // disk: the first story now, "" for gone; next: the artifact: of p2
		undeclared       bool   // p2 declares no record
		closed           bool
		state            string
	}{
		{"the story gone", "", "7-2-b.md", false, false, ConvStateContinue},
		{"the span cut from it, and the record names it", less, "7-2-b.md", false, false, ConvStateDivergent},
		{"still there", one, "7-2-b.md", false, false, ConvStateDivergent},
		{"still there, p2 names a third story", one, "7-3-c.md", false, false, ConvStateDivergent},
		{"still there, p2 names that very story", one, "7-1-a.md", false, false, ConvStateContinue},
		{"still there, p2 names a file that is nowhere", one, "7-9-gone.md", false, false, ConvStateContinue},
		{"still there, the series closed", one, "7-2-b.md", false, true, ConvStateConverged},
		{"still there, no pass declares the record", one, "7-2-b.md", true, false, ConvStateDivergent},
	} {
		s, rel, at := convFormScene(t)
		s.approves(1)
		if c.disk != "" {
			s.put(at("7-1-a.md"), c.disk)
		}
		s.put(at("7-2-b.md"), two)
		s.put(at("7-3-c.md"), "# three\n")
		for _, text := range []string{one, two} {
			s.madeKept(convSha([]byte(text)), text)
		}
		verdict, crit := convVerdictNotMet, 1
		if c.closed {
			verdict, crit = convVerdictMet, 0
		}
		s.pass(1, convVerdictDivergent, 2, 0, "", "artifact: "+rel+"/7-1-a.md", "artifact_sha: "+convFormSha("", one))
		next := []string{"artifact: " + rel + "/" + c.next, "artifact_sha: " + convFormSha("", two)}
		if !c.undeclared {
			next = append(next, "resolves_divergence: x-resolution-p1.md")
		}
		s.pass(2, verdict, crit, 0, "", next...)
		s.rec("CUT_SCOPE", 1, "a", "b", "artifact: "+rel+"/7-1-a.md", "artifact_sha_before: "+convFormSha("", one), "artifact_sha_after: "+convFormSha("", two),
			"artifact_bytes_before: 10", "artifact_bytes_after: 20", "scope_delta: cut `"+span+"`")
		r := s.want(c.name, c.state)
		said := fmt.Sprint(r.Findings)
		if c.undeclared {
			// The stop is that p2 declares nothing: the record itself stands, as before.
			if r.Values[ConvValueWay] != ConvWayDeclare {
				t.Errorf("%s: way %q, %+v", c.name, r.Values[ConvValueWay], r.Findings)
			}
			continue
		}
		if c.closed {
			if g := Converge(s.w, s.args()); g.Exit != 0 || len(g.Findings) != 0 {
				t.Errorf("%s, the gate: exit %d, arms %q %+v", c.name, g.Exit, convSceneArms(g.Findings), g.Findings)
			}
		}
		if c.state == ConvStateDivergent {
			for _, want := range []string{"x-adversarial-p2.md declares it and reviewed ", "/" + c.next + ", and the record's `artifact:` line and artifact_sha_after name ", "/7-1-a.md. Fix: write `artifact: ", "/" + c.next + "` in the record"} {
				if !strings.Contains(said, want) {
					t.Errorf("%s: no %q in %s", c.name, want, said)
				}
			}
			// The printed fix, followed once: that file in the line, and the scope removed from the story where it still holds it.
			s.put(at("7-1-a.md"), less)
			s.rec("CUT_SCOPE", 1, "a", "b", "artifact: "+rel+"/"+c.next, "artifact_sha_before: "+convFormSha("", one), "artifact_sha_after: "+convFormSha("", two),
				"artifact_bytes_before: 10", "artifact_bytes_after: 20", "scope_delta: cut `"+span+"`")
			s.want(c.name+", the fix followed", ConvStateContinue)
		}
	}
}

// A cut whose value holds a word that is no sha256 is judged by the words that are: what the record names is read, and a story it leaves out
// is looked for as it always was.
func TestConvRecordCutOddWord(t *testing.T) {
	basetest.Beside(t)
	const span = "the export path that nobody asked for"
	one, still, less, two := "# one\n"+span+"\n", "# one\nlonger\n"+span+"\n", "# one\nsomething else\n", "# two\nthe second story\n"
	for _, c := range []struct {
		name, art, before, after, disk string // art: the artifact: of every pass, below the stories directory
		state                          string
	}{
		{"the after value, the span cut", "/7-1-a.md", convFormSha("", one), convFormSha("", less) + "  7-1-a.md", less, ConvStateContinue},
		{"the after value, the span still in it", "/7-1-a.md", convFormSha("", one), convFormSha("", still) + "  7-1-a.md", still, ConvStateDivergent},
		{"the after value, its bytes nowhere", "/7-1-a.md", convFormSha("", one), convSceneSha("e") + "  7-1-a.md", still, ConvStateDivergent},
		{"the before value, the story left out gone", "", convFormSha("7-1-a", one) + " " + convFormSha("7-2-b", two) + " (both)", convFormSha("7-2-b", two), "", ConvStateContinue},
		{"the before value, the story left out still there", "", convFormSha("7-1-a", one) + " " + convFormSha("7-2-b", two) + " (both)", convFormSha("7-2-b", two), one, ConvStateDivergent},
		// A cut that the text refuses for the spelling of a story stays refused, whether everything is known or not.
		{"a word that names no file beside the story", "", convFormSha("7-1-a", one), convFormSha("7-1-a.md", less) + " " + convFormSha("x/y", two), still, ConvStateDivergent},
		{"the same with a file for each", "", convFormSha("7-1-a", one), convFormSha("7-1-a.md", less) + " " + convFormSha("7-2-b", two), still, ConvStateDivergent},
		{"the same with the stem as it was", "", convFormSha("7-1-a", one), convFormSha("7-1-a", less) + " " + convFormSha("7-2-b", two), still, ConvStateContinue},
	} {
		s, rel, at := convFormScene(t)
		s.approves(1)
		if c.disk != "" {
			s.put(at("7-1-a.md"), c.disk)
		}
		s.put(at("7-2-b.md"), two)
		for _, text := range []string{one, still, less, two} {
			s.madeKept(convSha([]byte(text)), text)
		}
		art := "artifact: " + rel + c.art
		s.pass(1, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+c.before)
		s.pass(2, convVerdictNotMet, 1, 0, "", art, "artifact_sha: "+c.after, "resolves_divergence: x-resolution-p1.md")
		s.rec("CUT_SCOPE", 1, "a", "b", art, "artifact_sha_before: "+c.before, "artifact_sha_after: "+c.after,
			"artifact_bytes_before: 10", "artifact_bytes_after: 20", "scope_delta: cut `"+span+"`")
		s.want(c.name, c.state)
	}
}

// Where the pass that declares the record names the wrong file as the record does, and the sha is that of another story, the line alone mends
// nothing: that pass goes aside and the after value is written whole. The same without the pass where there is none.
func TestConvRecordCutBothWrong(t *testing.T) {
	basetest.Beside(t)
	const span = "the export path that nobody asked for"
	one, less, two := "# one\n"+span+"\n", "# one\nsomething else\n", "# two\nthe second story\n"
	for _, dir := range []bool{true, false} { // p1's artifact: is the stories directory, or the first story
		for _, disk := range []string{less, one} {
			for _, declared := range []bool{true, false} {
				s, rel, at := convFormScene(t)
				s.approves(1)
				s.put(at("7-1-a.md"), disk)
				s.put(at("7-2-b.md"), two)
				for _, text := range []string{one, less, two} {
					s.madeKept(convSha([]byte(text)), text)
				}
				first, art := "artifact: "+rel, "artifact: "+rel+"/7-1-a.md"
				if !dir {
					first = art
				}
				before := convFormSha("7-1-a", one) + " " + convFormSha("7-2-b", two)
				s.pass(1, convVerdictDivergent, 2, 0, "", first, "artifact_sha: "+before)
				if declared {
					s.pass(2, convVerdictNotMet, 1, 0, "", art, "artifact_sha: "+convFormSha("", two), "resolves_divergence: x-resolution-p1.md")
				}
				rec := func(after string) {
					s.rec("CUT_SCOPE", 1, "a", "b", art, "artifact_sha_before: "+before, "artifact_sha_after: "+after,
						"artifact_bytes_before: 10", "artifact_bytes_after: 20", "scope_delta: cut `"+span+"`")
				}
				rec(convFormSha("", two))
				name := fmt.Sprintf("under the directory %v, %d bytes on disk, declared %v", dir, len(disk), declared)
				r := s.want(name, ConvStateDivergent)
				said := fmt.Sprint(r.Findings) + s.c.Stderr()
				if dir && disk == one {
					continue // the text refuses it first, for the story is there with the span
				}
				for _, want := range []string{"its `artifact:` line names ", "/7-1-a.md, and its artifact_sha_after is the sha of ", "/7-2-b.md as x-adversarial-p1.md reviewed it. Fix: ", "then write artifact_sha_after whole from disk"} {
					if !strings.Contains(said, want) {
						t.Errorf("%s: no %q in %s", name, want, said)
					}
				}
				if strings.Contains(said, "move x-adversarial-p2.md, whose own `artifact:` line names ") != declared {
					t.Errorf("%s: the later pass: %s", name, said)
				}
				// The printed fix, followed once.
				if declared {
					if err := os.Remove(s.passAt(2)); err != nil {
						t.Fatal(err)
					}
				}
				s.put(at("7-1-a.md"), less)
				rec(convFormSha("7-1-a", less) + " " + convFormSha("7-2-b", two))
				s.want(name+", the fix followed", ConvStateResolved)
			}
		}
	}
}

// A story cut down to the very bytes of another one that the record names beside it is a cut, for the last pass and for an earlier one. Left
// out, that other one is what the sha is of.
func TestConvRecordCutToAnother(t *testing.T) {
	basetest.Beside(t)
	const span = "the export path that nobody asked for"
	one, two := "# one\n"+span+"\n", "# two\nthe second story\n"
	before, both := convFormSha("7-1-a", one)+" "+convFormSha("7-2-b", two), convFormSha("7-1-a", two)+" "+convFormSha("7-2-b", two)
	for _, c := range []struct {
		name, after string
		declared    bool
		state       string
	}{
		{"both named, the last pass", both, false, ConvStateResolved},
		{"both named, declared", both, true, ConvStateContinue},
		{"the other left out, the last pass", convFormSha("7-1-a", two), false, ConvStateDivergent},
		{"the other left out, declared", convFormSha("7-1-a", two), true, ConvStateDivergent},
	} {
		s, rel, at := convFormScene(t)
		s.approves(1)
		s.put(at("7-1-a.md"), two)
		s.put(at("7-2-b.md"), two)
		for _, text := range []string{one, two} {
			s.madeKept(convSha([]byte(text)), text)
		}
		art := "artifact: " + rel + "/7-1-a.md"
		s.pass(1, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+before)
		if c.declared {
			s.pass(2, convVerdictNotMet, 1, 0, "", art, "artifact_sha: "+c.after, "resolves_divergence: x-resolution-p1.md")
		}
		rec := func(after string) {
			s.rec("CUT_SCOPE", 1, "a", "b", art, "artifact_sha_before: "+before, "artifact_sha_after: "+after,
				"artifact_bytes_before: 10", "artifact_bytes_after: 20", "scope_delta: cut `"+span+"`")
		}
		rec(c.after)
		if s.want(c.name, c.state); c.state != ConvStateDivergent {
			continue
		}
		// The printed fix, followed once: the later pass aside and the after value whole from disk.
		if c.declared {
			if err := os.Remove(s.passAt(2)); err != nil {
				t.Fatal(err)
			}
		}
		rec(both)
		s.want(c.name+", the fix followed", ConvStateResolved)
	}
}

// A record for the last pass that names a part of what was reviewed, as it was reviewed, and leaves out a story that still holds its reviewed
// bytes shows no change, whatever its counts say. One whose left-out story did change stands. For an earlier pass the text answers as it always
// did, for that story may have been cut and have come back since, and nothing tells the two apart.
func TestConvRecordUntouched(t *testing.T) {
	basetest.Beside(t)
	one, less, two := "# one\na part to cut\nand the rest\n", "# one\nand the rest\n", "# two\nthe second story\n"
	both := func(first string) string { return convFormSha("7-1-a", first) + " " + convFormSha("7-2-b", two) }
	for _, c := range []struct {
		name, kind, after, disk string // disk: the first story now
		declared                bool
		state                   string
	}{
		{"a cut, both named", "CUT_SCOPE", both(less), less, false, ConvStateResolved},
		{"a cut, the story left out as it was", "CUT_SCOPE", convFormSha("7-2-b", two), one, false, ConvStateDivergent},
		{"a change, the story left out as it was", "CHANGE_APPROACH", convFormSha("7-2-b", two), one, false, ConvStateDivergent},
		{"a change, the story left out changed", "CHANGE_APPROACH", convFormSha("7-2-b", two), less, false, ConvStateResolved},
		{"a re-open, the story left out as it was", "REOPEN_AFTER_MET", convFormSha("7-2-b", two), one, false, ConvStateDivergent},
		{"a re-open, both named", "REOPEN_AFTER_MET", both(less), less, false, ConvStateResolved},
		{"a cut that names a story not reviewed beside one that was, the other left out as it was", "CUT_SCOPE", convFormSha("7-2-b", two) + " " + convFormSha("7-3-c", less), one, false, ConvStateDivergent},
		{"a cut that names only a story not reviewed, both left out as they were", "CUT_SCOPE", convFormSha("7-3-c", less), one, false, ConvStateDivergent},
		{"a change that names a story not reviewed", "CHANGE_APPROACH", convFormSha("7-2-b", two) + " " + convFormSha("7-3-c", less), one, false, ConvStateResolved},
		{"a change whose sha is not what is on disk", "CHANGE_APPROACH", both(two), one, false, ConvStateResolved},
		{"an earlier cut that grew, with counts that fall", "CUT_SCOPE", both(one + "and more\n"), one + "and more\n", true, ConvStateContinue},
		{"an earlier cut, the story left out and back as it was", "CUT_SCOPE", convFormSha("7-2-b", two), one, true, ConvStateContinue},
		{"an earlier cut, the story left out and cut", "CUT_SCOPE", convFormSha("7-2-b", two), less, true, ConvStateContinue},
		{"an earlier change, the story left out as it was", "CHANGE_APPROACH", convFormSha("7-2-b", two), one, true, ConvStateContinue},
	} {
		s, rel, at := convFormScene(t)
		s.approves(1)
		s.put(at("7-1-a.md"), c.disk)
		s.put(at("7-2-b.md"), two)
		s.put(at("7-3-c.md"), less)
		art := "artifact: " + rel + "/7-1-a.md"
		s.pass(1, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+both(one))
		if c.declared {
			s.pass(2, convVerdictNotMet, 1, 0, "", art, "artifact_sha: "+c.after, "resolves_divergence: x-resolution-p1.md")
		}
		rec := func(after string) {
			s.rec(c.kind, 1, "a", "b", art, "artifact_sha_before: "+both(one), "artifact_sha_after: "+after, "artifact_bytes_before: 200", "artifact_bytes_after: 50")
		}
		rec(c.after)
		if s.want(c.name, c.state); c.state != ConvStateDivergent {
			continue
		}
		for _, want := range []string{"it declares " + c.kind + " and nothing changed: no reviewed file that its artifact_sha_after names has another sha than x-adversarial-p1.md reviewed, ", "and it leaves out ", "/7-1-a.md", "still there with the bytes reviewed. Fix: ", "then write artifact_sha_after whole from disk, "} {
			if !strings.Contains(s.c.Stderr(), want) {
				t.Errorf("%s: no %q in %s", c.name, want, s.c.Stderr())
			}
		}
		if g := s.gate(); g.core.Releases != 1 {
			t.Errorf("%s: %d releases", c.name, g.core.Releases)
		}
		// The printed fix, followed once.
		s.put(at("7-1-a.md"), less)
		rec(both(less))
		s.want(c.name+", the fix followed", ConvStateResolved)
	}
}

// A re-open belongs to a pass that met its exit. Where that pass is the last one and a rise still stands on it, a record that names a part of
// what was reviewed and leaves out a story as it was does not lift the rise, and one that names both stories does.
func TestConvRecordUntouchedReopen(t *testing.T) {
	basetest.Beside(t)
	one, less, two := "# one\na part to cut\nand the rest\n", "# one\nand the rest\n", "# two\nthe second story\n"
	both := func(first string) string { return convFormSha("7-1-a", first) + " " + convFormSha("7-2-b", two) }
	for _, c := range []struct{ name, after, disk, state, why string }{
		{"no record", "", one, ConvStateDivergent, ""},
		{"both named", both(less), less, ConvStateConverged, ""},
		{"the story left out as it was", convFormSha("7-2-b", two), one, ConvStateDivergent, "it declares REOPEN_AFTER_MET and nothing changed: "},
	} {
		s, rel, at := convFormScene(t)
		s.approves(2)
		s.put(at("7-1-a.md"), c.disk)
		s.put(at("7-2-b.md"), two)
		art := "artifact: " + rel + "/7-1-a.md"
		s.pass(1, convVerdictNotMet, 1, 0, "", art, "artifact_sha: "+both(one))
		s.pass(2, convVerdictMet, 2, 0, "", art, "artifact_sha: "+both(one))
		if c.after != "" {
			s.rec("REOPEN_AFTER_MET", 2, "a", "b", art, "artifact_sha_before: "+both(one), "artifact_sha_after: "+c.after)
		}
		r := s.want(c.name, c.state)
		if said := fmt.Sprint(r.Values, r.Findings) + s.c.Stderr(); !strings.Contains(said, c.why) || strings.Contains(said, "and nothing changed: ") != (c.why != "") {
			t.Errorf("%s: %s", c.name, said)
		}
	}
}

// Two stories of the same bytes: a cut that names the one as it was and leaves the other out gives no story another one's sha.
func TestConvRecordCutTwins(t *testing.T) {
	basetest.Beside(t)
	const text = "# a story\nand its twin\n"
	s, rel, at := convFormScene(t)
	s.approves(1)
	s.put(at("7-1-a.md"), text)
	s.put(at("7-2-b.md"), text)
	art, before := "artifact: "+rel+"/7-1-a.md", convFormSha("7-1-a", text)+" "+convFormSha("7-2-b", text)
	s.pass(1, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+before)
	s.rec("CUT_SCOPE", 1, "a", "b", art, "artifact_sha_before: "+before, "artifact_sha_after: "+convFormSha("7-1-a", text))
	r := s.want("nothing was cut", ConvStateDivergent)
	if said := fmt.Sprint(r.Values, r.Findings) + s.c.Stderr(); !strings.Contains(said, "it declares CUT_SCOPE and nothing changed: ") || strings.Contains(said, " is the sha of /") {
		t.Errorf("%s", said)
	}
}

// The pass that declares a record reviewed two files of another directory than the record's `artifact:` gives its words: the line is what is
// wrong, whether the two write their words alike or not, and the printed fix, followed once, clears it.
func TestConvRecordDeclaredElsewhereList(t *testing.T) {
	basetest.Beside(t)
	list := func(stem, text string) string { return convFormSha(stem, text) + " " + convFormSha("note", text) }
	for _, c := range []struct{ name, first, after string }{ // the artifact: of the resolved pass, and the record's words
		{"the same words", "docs", list("spec", convFormOne)},
		{"the same words, and the resolved pass is of the later one's directory", "plan", list("spec", convFormOne)},
		{"other words, by a link in the later one's directory", "plan", list("also", convFormOne)},
	} {
		s, _, _ := convFormScene(t)
		s.approves(1)
		for _, dir := range []string{"docs", "plan"} {
			s.put(s.w.Root+"/"+dir+"/spec.md", convFormOne)
			s.put(s.w.Root+"/"+dir+"/note.md", convFormOne)
		}
		s.put(s.w.Root+"/docs/also.md", convFormOne)
		if err := os.Symlink("spec.md", s.w.Root+"/plan/also.md"); err != nil {
			t.Fatal(err)
		}
		s.pass(1, convVerdictDivergent, 2, 0, "", "artifact: "+c.first, "artifact_sha: "+list("spec", convFormWas))
		s.pass(2, convVerdictNotMet, 1, 0, "", "artifact: plan", "artifact_sha: "+list("spec", convFormOne), "resolves_divergence: x-resolution-p1.md")
		rec := func(art, after string) {
			s.rec("CHANGE_APPROACH", 1, "a", "b", "artifact: "+art, "artifact_sha_before: "+list("spec", convFormWas), "artifact_sha_after: "+after)
		}
		rec("docs", c.after)
		if said := fmt.Sprint(s.want(c.name, ConvStateDivergent).Findings); !strings.Contains(said, "x-adversarial-p2.md declares it and reviewed ") || !strings.Contains(said, "Fix: write in the record the `artifact:` line that x-adversarial-p2.md has.") {
			t.Errorf("%s: %s", c.name, said)
		}
		rec("plan", c.after)
		s.want(c.name+", the fix followed", ConvStateContinue)
	}
}
