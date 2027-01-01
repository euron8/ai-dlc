package round

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

// The declaration of a record, added to a merged pass, leaves that pass the merge's: for the rule, for the merge that reads the pass
// before its own, and under a ledger with a damaged line. Any other edit does not, and neither does a declaration beside another edit.
func TestConvDeclaredPass(t *testing.T) {
	basetest.Beside(t)
	const line, verdict = "resolves_divergence: x-resolution-p1.md\n", "verdict: "
	add := func(text string) func(string) string {
		return func(pass string) string { return strings.Replace(pass, verdict, text+verdict, 1) }
	}
	and := func(old, now string) func(string) string {
		return func(pass string) string { return strings.Replace(add(line)(pass), old, now, 1) }
	}
	for _, c := range []struct {
		name, had string // had stands in the block when the merge writes it
		edit      func(string) string
		same      bool
	}{
		{"one declaration", "", add(line), true},
		{"one declaration, last in the block", "", func(p string) string {
			return strings.Replace(p, "SKILL_INVOCATION_"+"PROVENANCE_END", line+"SKILL_INVOCATION_"+"PROVENANCE_END", 1)
		}, true},
		{"and a count changed", "", and("findings_major: 5", "findings_major: 4"), false},
		{"two declarations", "", add(line + "resolves_divergence: y-resolution-p1.md\n"), false},
		{"the same declaration twice", "", add(line + line), false},
		{"another key", "", add("resolves_finding: x-resolution-p1.md\n"), false},
		{"a key that ends as it does", "", add("x_" + line), false},
		{"a declaration that is indented", "", add(" " + line), false},
		{"a declaration after the block", "", func(p string) string { return p + line }, false},
		{"a declaration before the block", "", func(p string) string { return line + p }, false},
		{"a declaration in a block of its own", "", func(p string) string {
			return p + "<!-- SKILL_INVOCATION_" + "PROVENANCE v1\n" + line + "SKILL_INVOCATION_" + "PROVENANCE_END -->\n"
		}, false},
		{"a blank line beside it", "", add(line + "\n"), false},
		{"a byte more on the line below", "", and(verdict, verdict+" "), false},
		{"a byte more on the line above", "", and("\n"+line, " \n"+line), false},
		{"a byte more at the end of the file", "", func(p string) string { return add(line)(p) + "\n" }, false},
		{"the last byte gone", "", func(p string) string { return strings.TrimSuffix(add(line)(p), "\n") }, false},
		{"a carriage return in it", "", add("resolves_divergence: x\rfindings_major: 0\n"), false},
		{"a carriage return at its end", "", add("resolves_divergence: x-resolution-p1.md\r\n"), false},
		{"a NUL byte in it", "", add("resolves_divergence: x\x00y\n"), false},
		{"a vertical tab in it", "", add("resolves_divergence: x\vverdict: EXIT_CONDITION_MET\n"), false},
		{"a form feed in it", "", add("resolves_divergence: x\fy\n"), false},
		{"a next-line character in it", "", add("resolves_divergence: x\u0085y\n"), false},
		{"a line separator in it", "", add("resolves_divergence: x\u2028y\n"), false},
		{"a paragraph separator in it", "", add("resolves_divergence: x\u2029y\n"), false},
		{"a byte that is no UTF-8 in it", "", add("resolves_divergence: x\xffy\n"), false},
		{"the merge's own declaration, another beside it", line, add("resolves_divergence: y-resolution-p1.md\n"), false},
		{"the merge's own declaration, another above it", line, func(p string) string {
			return strings.Replace(p, line, "resolves_divergence: y-resolution-p1.md\n"+line, 1)
		}, false},
		{"the merge's own declaration changed", line, func(p string) string { return strings.Replace(p, "x-resolution", "y-resolution", 1) }, false},
		{"the merge's own declaration taken away", line, func(p string) string { return strings.Replace(p, line, "", 1) }, false},
	} {
		var had []string
		if c.had != "" {
			had = append(had, strings.TrimSuffix(c.had, "\n"))
		}
		s := convLedgerScene(t, 2, true, had...)
		was, err := os.ReadFile(s.passAt(2))
		if err != nil {
			t.Fatal(err)
		}
		now := c.edit(string(was))
		if now == string(was) {
			t.Fatalf("%s: nothing was edited", c.name)
		}
		s.put(s.passAt(2), now)
		want, blocking, damaged := seal.AttestDiffers, "5", seal.AttestDiffers
		if c.same {
			want, blocking, damaged = seal.AttestAttested, "2", seal.AttestNone
		}
		if p := s.gate().passes[1]; p.Att != want || (p.Blocking == "2") != (blocking == "2") {
			t.Errorf("%s: %q, %s blocking; want %q", c.name, p.Att, p.Blocking, want)
		}
		if got, stop := mergeAdvOutAttested(s.w, s.w.Root+"/"+record.OutputName, s.passAt(2)); stop != nil || got != want {
			t.Errorf("%s, asked by a merge: %q, want %q", c.name, got, want)
		}
		if mergeAdvOutSame(mergeAdvOutPass{}, was, []byte(now)) != c.same {
			t.Errorf("%s, merged again: taken for another pass: %v", c.name, c.same)
		}
		s.spoil("{")
		if p := s.gate().passes[1]; p.Att != damaged || !p.Unsure {
			t.Errorf("%s, a damaged ledger: %q, want %q", c.name, p.Att, damaged)
		}
	}
}

// After the edit that lifts an earlier stop a merged pass keeps what the merge says of it: which CRITICALs are in added scope, and
// the discount it closes on. A line whose record does not stand lifts nothing.
func TestConvDeclaredLifts(t *testing.T) {
	basetest.Beside(t)
	merged := func(more ...string) []string { return append([]string{"shard_tool_use_ids: 01=toolu_x"}, more...) }
	for _, c := range []struct {
		name, verdict string
		crit, major   int
		more          []string
		kind          string // of the record, for a pass that p2 is
		state         string
	}{
		{"CRITICALs in added scope", convVerdictNotMet, 3, 0, merged("findings_critical_prior_scope: 1"), "CHANGE_APPROACH", ConvStateContinue},
		{"closed on the underived", convVerdictMet, 0, 5, merged("findings_major_underived: 3"), "CHANGE_APPROACH", ConvStateConverged},
		{"closed on the underived, after a close", convVerdictMet, 0, 5, merged("findings_major_underived: 3"), "REOPEN_AFTER_MET", ConvStateConverged},
	} {
		s := convSceneNew(t)
		s.approves(2)
		s.pass(1, convVerdictNotMet, 1, 0, "a")
		second, earlier := convVerdictDivergent, ConvStateDivergent
		if c.kind == "REOPEN_AFTER_MET" {
			second, earlier = convVerdictMet, ConvStateReopened
			s.pass(2, second, 0, 0, "b")
		} else {
			s.pass(2, second, 2, 0, "b")
		}
		s.pass(3, c.verdict, c.crit, c.major, "c", c.more...)
		data, err := os.ReadFile(s.passAt(3))
		if err != nil {
			t.Fatal(err)
		}
		if got, err := seal.Record(s.w, s.w.Root+"/"+record.OutputName, mergeAdvOutProgram, seal.Sha(data), s.passAt(3)); err != nil || got.Status != seal.RecordAppended {
			t.Fatalf("row: %+v %v", got, err)
		}
		s.want(c.name+", as merged", earlier)
		s.put(s.passAt(3), strings.Replace(string(data), "verdict: ", "resolves_divergence: x-resolution-p2.md\nverdict: ", 1))
		if r := s.want(c.name+", the record not there", earlier); r.Values[ConvValueEarlier] != s.passAt(2) {
			t.Errorf("%s, the record not there: %q", c.name, r.Values[ConvValueEarlier])
		}
		if g := s.gate(); g.passes[2].Att != seal.AttestAttested || !strings.Contains(g.failText, "claims to resolve") && !strings.Contains(g.failText, "does not stand") {
			t.Errorf("%s, the record not there: %q, %s", c.name, g.passes[2].Att, g.failText)
		}
		s.rec(c.kind, 2, "b", "c")
		if r := s.want(c.name+", declared", c.state); convSceneArms(r.Findings) != "" {
			t.Errorf("%s, declared: %+v", c.name, r.Findings)
		}
	}
}

// A declaration added to a merged pass excuses the repair record of the pass before it only where it lifts a stop there. One that
// the merge wrote, and one in a pass written by hand, excuse it by their name alone.
func TestConvDeclaredRepair(t *testing.T) {
	basetest.Beside(t)
	const line = "resolves_divergence: x-resolution-p2.md"
	for _, c := range []struct {
		name  string
		crit  int      // of p2, after a p1 with 1: 2 is a rise
		wrote []string // more in the block the merge writes
		added string
		rec   string // the kind of p2's record; "" for none
		byRow bool   // the merge's row is there
		owed  bool
	}{
		{"no declaration", 2, nil, "", "CHANGE_APPROACH", true, true},
		{"one that names no record", 2, nil, line, "", true, true},
		{"one whose record does not stand", 2, nil, line, "FREEZE", true, true},
		{"one whose record stands", 2, nil, line, "CHANGE_APPROACH", true, false},
		{"one after a pass that is no stop", 1, nil, line, "CHANGE_APPROACH", true, true},
		{"the merge's own, that names no record", 2, []string{line}, "", "", true, false},
		{"a pass written by hand, that names no record", 2, nil, line, "", false, false},
	} {
		s := convSceneNew(t)
		s.approves(2)
		s.pass(1, convVerdictNotMet, 1, 0, "a")
		s.pass(2, convVerdictNotMet, c.crit, 3, "b")
		s.pass(3, convVerdictNotMet, 1, 2, "c", append([]string{"shard_tool_use_ids: 01=toolu_x"}, c.wrote...)...)
		data, err := os.ReadFile(s.passAt(3))
		if err != nil {
			t.Fatal(err)
		}
		if c.byRow {
			if got, err := seal.Record(s.w, s.w.Root+"/"+record.OutputName, mergeAdvOutProgram, seal.Sha(data), s.passAt(3)); err != nil || got.Status != seal.RecordAppended {
				t.Fatalf("row: %+v %v", got, err)
			}
		}
		if c.added != "" {
			s.put(s.passAt(3), strings.Replace(string(data), "verdict: ", c.added+"\nverdict: ", 1))
		}
		if c.rec != "" {
			s.rec(c.rec, 2, "b", "c")
		}
		owed := false
		for _, f := range s.full().Findings {
			owed = owed || f.Rule == "converge-h" && f.Path == s.passAt(2)
		}
		if owed != c.owed {
			t.Errorf("%s: the repair record is owed: %v, want %v\n%s", c.name, owed, c.owed, s.c.Stderr())
		}
	}
}

// A declaration added to a merged pass after a closing one lifts a stop only where that pass read other bytes. The same bytes in another
// form are no re-open, so that it excuses no repair record.
func TestConvDeclaredForms(t *testing.T) {
	basetest.Beside(t)
	const line = "resolves_divergence: x-resolution-p2.md"
	for _, c := range []struct {
		name, text string
		owed       bool
	}{{"other bytes", convFormWas, false}, {"the same bytes in another form", convFormOne, true}} {
		s, rel, at := convFormScene(t)
		s.approves(2)
		s.put(at("7-1-a.md"), c.text)
		art, before, after := "artifact: "+rel+"/7-1-a.md", convSha([]byte(convFormOne)), "7-1-a@"+convSha([]byte(c.text))
		s.pass(1, convVerdictNotMet, 1, 0, "a")
		s.pass(2, convVerdictMet, 0, 3, "", art, "artifact_sha: "+before)
		s.pass(3, convVerdictNotMet, 0, 2, "", "shard_tool_use_ids: 01=toolu_x", art, "artifact_sha: "+after)
		data, err := os.ReadFile(s.passAt(3))
		if err != nil {
			t.Fatal(err)
		}
		if got, err := seal.Record(s.w, s.w.Root+"/"+record.OutputName, mergeAdvOutProgram, seal.Sha(data), s.passAt(3)); err != nil || got.Status != seal.RecordAppended {
			t.Fatalf("row: %+v %v", got, err)
		}
		s.put(s.passAt(3), strings.Replace(string(data), "verdict: ", line+"\nverdict: ", 1))
		s.rec("REOPEN_AFTER_MET", 2, "a", "b", art, "artifact_sha_before: "+before, "artifact_sha_after: "+after)
		owed := false
		for _, f := range s.full().Findings {
			owed = owed || f.Rule == "converge-h" && f.Path == s.passAt(2)
		}
		if owed != c.owed {
			t.Errorf("%s: the repair record is owed: %v, want %v\n%s", c.name, owed, c.owed, s.c.Stderr())
		}
	}
}
