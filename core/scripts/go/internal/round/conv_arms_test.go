package round

import (
	"fmt"
	"strings"
	"testing"

	"ai-dlc/internal/seal"
)

// convArmsPass is a pass as the core reads one: counts as words, the blocking count worked out by hand.
func convArmsPass(n int, verdict, crit, major string, more ...string) convPass {
	p := convPass{File: fmt.Sprintf("d/x-p%d.md", n), Num: fmt.Sprint(n), Verdict: verdict, RawVerdict: verdict, Crit: crit, Major: major,
		Underived: "0", Repair: "0", Blocking: major, Paired: "0", Measure: "-", Att: seal.AttestNone, At: fmt.Sprintf("2026-05-01T%02d:00:00Z", n)}
	for _, m := range more {
		k, v, _ := strings.Cut(m, "=")
		switch k {
		case "under":
			p.Underived = v
		case "repair":
			p.Repair = v
		case "blocking":
			p.Blocking = v
		case "paired":
			p.Paired = v
		case "at":
			p.At = v
		case "att":
			p.Att = v
		case "prior":
			p.Data = convCoreBlock("findings_critical_prior_scope: " + v)
		case "merged":
			p.Merged, p.Measure = true, convWords
		case "words":
			p.Measure = convWords
		case "lines":
			p.Merged = true
		case "prov":
			p.Prov, p.ProvShape = true, true
		case "shape":
			p.ProvShape = true
		default:
			panic(m)
		}
	}
	return p
}

func TestConvArmsJudge(t *testing.T) {
	const met, open = "EXIT_CONDITION_MET", "EXIT_CONDITION_NOT_MET"
	p := convArmsPass
	repaired := []string{"repair=3", "blocking=2", "merged="}
	for _, c := range []struct {
		name   string
		passes []convPass
		want   string // the arms, with the number of the pass each names
		unadj  bool
		unatt  int
	}{
		{"a verdict missing", []convPass{p(1, "", "0", "0")}, "A1", true, 0},
		{"a verdict in small letters", []convPass{p(1, "exit_condition_met", "0", "0")}, "A1", true, 0},
		{"a verdict after U+00A0", []convPass{p(1, "\u00a0"+met, "0", "0")}, "A1", true, 0},
		{"a verdict with an accent", []convPass{p(1, "\u00c9XIT_CONDITION_MET", "0", "0")}, "A1", true, 0},
		{"a verdict of the three", []convPass{p(1, met, "0", "0")}, "", false, 0},
		{"no CRITICAL count", []convPass{p(1, met, "", "0")}, "A1", true, 0},
		{"no MAJOR count", []convPass{p(1, met, "0", "")}, "A1", true, 0},
		{"a zero before the number", []convPass{p(1, open, "0", "010")}, "A1", true, 0},
		{"a zero that changes nothing", []convPass{p(1, open, "0", "07")}, "", false, 0},
		{"a number past every number", []convPass{p(1, open, "99999999999999999999", "0")}, "A1", true, 0},

		{"written before the one it follows", []convPass{p(1, open, "1", "0"), p(2, open, "1", "0", "at=2026-05-01T00:59:59Z")}, "G2", false, 0},
		{"written in the same second", []convPass{p(1, open, "1", "0"), p(2, open, "1", "0", "at=2026-05-01T01:00:00Z")}, "", false, 0},
		{"no time between two", []convPass{p(1, open, "1", "0"), p(2, open, "1", "0", "at="), p(3, open, "1", "0", "at=2026-04-01T00:00:00Z")}, "G3", false, 0},

		{"more underived than MAJOR", []convPass{p(1, open, "1", "2", "under=3", "blocking=2")}, "B1", false, 0},
		{"all underived", []convPass{p(1, open, "1", "2", "under=2", "blocking=0")}, "", false, 0},
		{"more repair-introduced than MAJOR", []convPass{p(1, open, "1", "2", "repair=3")}, "B1", false, 0},
		{"all repair-introduced", []convPass{p(1, open, "1", "2", "repair=2")}, "", false, 0},
		{"closed over a CRITICAL", []convPass{p(1, met, "1", "0")}, "B1", false, 0},
		{"closed over four", []convPass{p(1, met, "0", "4")}, "B1", false, 0},
		{"closed over three", []convPass{p(1, met, "0", "3")}, "", false, 0},
		{"open with nothing left", []convPass{p(1, open, "0", "2", "under=2", "blocking=0")}, "B1", false, 0},
		{"open with one left", []convPass{p(1, open, "0", "1")}, "", false, 0},
		{"provisional with nothing left", []convPass{p(1, open, "0", "4", "blocking=0", "prov=")}, "", false, 0},

		{"closed on the discount, first pass", []convPass{p(1, met, "0", "5", repaired...)}, "B1", false, 0},
		{"after a provisional pass", []convPass{p(1, open, "0", "5", "blocking=2", "prov="), p(2, met, "0", "5", repaired...)}, "", false, 0},
		{"after one with no row", []convPass{p(1, open, "0", "5", "blocking=2", "shape="), p(2, met, "0", "5", repaired...)}, "", false, 1},
		{"after one whose bytes moved", []convPass{p(1, open, "0", "5", "blocking=2", "shape=", "att="+seal.AttestDiffers), p(2, met, "0", "5", repaired...)}, "B2", false, 0},
		{"after one that is not provisional", []convPass{p(1, open, "0", "4"), p(2, met, "0", "5", repaired...)}, "B2", false, 0},
		{"closed inside without the discount", []convPass{p(1, met, "0", "3", "repair=1", "blocking=2", "merged=")}, "", false, 0},
		{"not merged", []convPass{p(1, met, "0", "5", "repair=3", "blocking=2")}, "", false, 0},
		{"words and no merge", []convPass{p(1, met, "0", "5", "repair=3", "blocking=2", "words=")}, "", false, 0},
		{"merged on another measure", []convPass{p(1, met, "0", "5", "repair=3", "blocking=2", "lines=")}, "", false, 0},

		{"more prior than CRITICAL", []convPass{p(1, open, "1", "0", "prior=2")}, "C1", false, 0},
		{"a prior count past every number", []convPass{p(1, open, "1", "0", "prior=99999999999999999999")}, "C1", false, 0},
		{"all prior", []convPass{p(1, open, "1", "0", "prior=1")}, "", false, 0},
	} {
		a := convArmsJudge(c.passes)
		var got []string
		for _, f := range a.Findings {
			got = append(got, f.Arm+strings.TrimSuffix(strings.TrimPrefix(f.File, "d/x-p"), ".md"))
			if strings.Count(f.Text, "Fix: ") != 1 {
				t.Errorf("%s: %q", c.name, f.Text)
			}
		}
		if s := strings.Join(got, " "); s != c.want || a.Unadjudicable != c.unadj || len(a.Unattested) != c.unatt {
			t.Errorf("%s: %q unadjudicable %v unattested %d, want %q %v %d %+v", c.name, s, a.Unadjudicable, len(a.Unattested), c.want, c.unadj, c.unatt, a.Findings)
		}
	}
}

func TestConvArmsRiseAndGrowth(t *testing.T) {
	const open, hard = "EXIT_CONDITION_NOT_MET", "DIVERGENT_HARD_BLOCK"
	p := convArmsPass
	for _, c := range []struct {
		name  string
		b     []convPass
		rises string // one letter a pass
		grew  int
	}{
		{"a rise", []convPass{p(1, open, "1", "0"), p(2, open, "2", "0")}, "ny", 0},
		{"no rise", []convPass{p(1, open, "2", "0"), p(2, open, "2", "0")}, "nn", 0},
		{"the first pass", []convPass{p(1, open, "9", "0")}, "n", 0},
		{"the first pass, a part of it prior", []convPass{p(1, open, "9", "0", "prior=1")}, "n", 0},
		{"a rise that stamps the block", []convPass{p(1, open, "1", "0"), p(2, hard, "2", "0")}, "nn", 0},
		{"in added scope", []convPass{p(1, open, "1", "0"), p(2, open, "2", "0", "prior=1")}, "nn", 1},
		{"in added scope, attested", []convPass{p(1, open, "1", "0"), p(2, open, "2", "0", "prior=1", "att="+seal.AttestAttested)}, "nn", 1},
		{"in added scope, bytes moved", []convPass{p(1, open, "1", "0"), p(2, open, "2", "0", "prior=1", "att="+seal.AttestDiffers)}, "ny", 0},
		{"a pair counted once before", []convPass{p(1, open, "1", "0", "paired=1"), p(2, open, "2", "0")}, "nn", 0},
		{"more pairs than CRITICAL", []convPass{p(1, open, "1", "0", "paired=2"), p(2, open, "2", "0")}, "ny", 0},
		{"across a pass with no counts", []convPass{p(1, open, "1", "0"), p(2, open, "", ""), p(3, open, "2", "0")}, "nny", 0},
	} {
		a := convArmsJudge(c.b)
		got := ""
		for i, d := range a.Diverged {
			if d {
				got += "y"
				if !strings.Contains(a.DivergedText[i], "Fix: ") {
					t.Errorf("%s: %q", c.name, a.DivergedText[i])
				}
			} else {
				got += "n"
			}
		}
		if got != c.rises || a.ScopeGrew != c.grew {
			t.Errorf("%s: %s grew %d, want %s %d", c.name, got, a.ScopeGrew, c.rises, c.grew)
		}
	}
}

func TestConvArmsStall(t *testing.T) {
	const open = "EXIT_CONDITION_NOT_MET"
	for _, c := range []struct {
		name  string
		runs  string // CRITICAL/MAJOR pairs
		peak  int
		first string
		last  string
	}{
		{"flat", "0/4 0/4 0/4", 2, "2", "3"},
		{"rising", "0/4 0/5 0/6", 2, "2", "3"},
		{"two passes", "0/4 0/4", 1, "2", "2"},
		{"falling", "0/6 0/5 0/4", 0, "", ""},
		{"at the ceiling", "0/3 0/3 0/3", 0, "", ""},
		{"with a CRITICAL", "0/4 1/4 0/4", 1, "3", "3"},
		{"the peak is the longest run", "0/4 0/4 0/4 0/1 0/4 0/4", 2, "2", "3"},
		{"a pass with no counts breaks it", "0/4 0/4 /4 0/4", 1, "2", "2"},
	} {
		var ps []convPass
		for i, one := range strings.Split(c.runs, " ") {
			crit, major, _ := strings.Cut(one, "/")
			ps = append(ps, convArmsPass(i+1, open, crit, major))
		}
		a := convArmsJudge(ps)
		name := func(n string) string {
			if n == "" {
				return ""
			}
			return "d/x-p" + n + ".md"
		}
		if a.StallPeak != c.peak || a.StallFrom != name(c.first) || a.StallAt != name(c.last) {
			t.Errorf("%s: %d from %q at %q", c.name, a.StallPeak, a.StallFrom, a.StallAt)
		}
	}
}

func TestConvArmsCapReopenCeiling(t *testing.T) {
	const met, open, hard = "EXIT_CONDITION_MET", "EXIT_CONDITION_NOT_MET", "DIVERGENT_HARD_BLOCK"
	for _, c := range []struct {
		num, verdict string
		prov, want   bool
	}{
		{"3", open, false, true}, {"2", open, false, false}, {"3", met, false, false}, {"3", open, true, false},
		{"", open, false, false}, {"10", hard, false, true}, {"99999999999999999999", open, false, true}, {"3", "", false, true},
	} {
		if got := convCapped(convPass{Num: c.num, Verdict: c.verdict, Prov: c.prov}); got != c.want {
			t.Errorf("capped %+v: %v", c, got)
		}
	}
	ps := []convPass{{Verdict: met, Sha: "a"}, {Verdict: met, Sha: "b"}, {Verdict: open, Sha: "c"}, {Verdict: met, Sha: "d"}, {Verdict: open, Sha: "d"},
		{Verdict: met}, {Verdict: met, Sha: "e"}, {Verdict: met}, {Verdict: met, Sha: "f"}}
	if got := fmt.Sprint(convReopens(ps, func(a, b convPass) bool { return a.Sha == b.Sha })); got != "[0 1]" {
		t.Errorf("re-opens %v", got)
	}
	for _, c := range []struct {
		n                      int
		ceiling, kind, verdict string
		want                   bool
	}{
		{2, "1", "CHANGE_APPROACH", open, true}, {2, "1", "RESTART_CYCLE", hard, true}, {1, "1", "CHANGE_APPROACH", open, false},
		{2, "1", "CUT_SCOPE", open, false}, {2, "1", "REVERT_REPAIR", open, false}, {2, "1", "CHANGE_APPROACH", met, false},
		{1, "0", "CHANGE_APPROACH", open, true}, {9, "99999999999999999999", "CHANGE_APPROACH", open, false},
	} {
		if got := convCeilingOver(c.n, c.ceiling, c.verdict) && convUnchecked(c.kind); got != c.want {
			t.Errorf("ceiling %+v: %v", c, got)
		}
	}
}
