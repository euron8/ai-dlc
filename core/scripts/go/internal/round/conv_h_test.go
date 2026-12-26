package round

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const (
	convHTestStamp = "2026-04-01T10:00:00Z"
	convHTestAfter = "2026-04-02T00:00:00Z"
	convHTestDir   = "docs/planning-artifacts/s5/"
	convHTestGood  = "- **disposition:** repaired\n- `edit`: a.md:1\n  _derivation:_ x\n"
)

// convHTestReader answers one stamp for every release and counts what it was asked.
func convHTestReader(stamp, state string, asked *[]string) func(string) (string, string) {
	return func(release string) (string, string) {
		if asked != nil {
			*asked = append(*asked, release)
		}
		return stamp, state
	}
}

// convHTestSeen is a run's findings and not-judged lines in one text.
func convHTestSeen(r *convRun) string {
	s := ""
	for _, f := range r.findings {
		s += "FAIL " + f.Rule + " " + f.Path + " " + f.Text + "\n"
	}
	return s + "UNJUDGED " + strings.Join(r.unjudged, " | ")
}

// convHTestWant fails unless seen holds every part.
func convHTestWant(t *testing.T, name, seen string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(seen, p) {
			t.Errorf("%s: no %q in\n%s", name, p, seen)
		}
	}
}

func TestConvHMissing(t *testing.T) {
	for _, c := range []struct{ name, text, want string }{
		{"all three", convHTestGood, ""},
		{"a plural", "disposition: x\nedits: y\nderivation: z\n", "edit"},
		{"a qualifier before the colon", "disposition: x\nedit: y\nderivation (why): z\n", "derivation"},
		{"a heading", "disposition: x\nedit: y\n### derivation: z\n", "derivation"},
		{"raised letters", "Disposition: x\nedit: y\nderivation: z\n", "disposition"},
		{"a no-break space before the label", "disposition: x\n\u00a0edit: y\nderivation: z\n", "edit"},
		{"a vertical tab before the label", "disposition: x\n\vedit: y\nderivation: z\n", ""},
		{"an accented letter", "disposition: x\n\u00e9dit: y\nderivation: z\n", "edit"},
		{"nothing", "", "disposition edit derivation"},
	} {
		if got := strings.Join(convHMissing([]byte(c.text)), " "); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestConvHOwes(t *testing.T) {
	pass := func(crit, major string) convPass {
		return convPass{Verdict: convVerdictNotMet, Crit: crit, Major: major}
	}
	for _, c := range []struct {
		name    string
		p, next convPass
		want    bool
	}{
		{"CRITICAL fell", pass("1", "0"), pass("0", "0"), true},
		{"MAJOR fell", pass("0", "10"), pass("0", "9"), true},
		{"MAJOR fell as CRITICAL rose", pass("0", "2"), pass("1", "1"), true},
		{"nothing fell", pass("0", "2"), pass("0", "2"), false},
		{"more", pass("0", "9"), pass("0", "10"), false},
		{"a count too long for a machine number", pass("0", "99999999999999999999999"), pass("0", "1"), true},
		{"no count", pass("", "2"), pass("0", "1"), false},
		{"no count after", pass("0", "2"), pass("0", ""), false},
		{"a hard block", convPass{Verdict: convVerdictDivergent, Crit: "2", Major: "0"}, pass("0", "0"), false},
		{"the next answers a resolution", pass("2", "0"), convPass{Crit: "0", Major: "0", Resolves: "x"}, false},
	} {
		if got := convHOwes(c.p, c.next); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

func TestConvHNames(t *testing.T) {
	for name, want := range map[string]string{
		"prd-adversarial-p3.md":                     "prd",
		"s289-rr-adversarial-pass4-verification.md": "s289-rr",
		"p1-map-adversarial-p2.md":                  "p1-map",
		"prd-p3.md":                                 "prd",
		"prd--adversarial-p3.md":                    "prd-",
		"prd-Adversarial-p3.md":                     "prd-Adversarial",
		"\u00e9tude-adversarial-p1.md":              "\u00e9tude",
		"a\xffb-adversarial-p1.md":                  "a\xffb",
		"a\nb-adversarial-p1.md":                    "a\nb",
		"p3.md":                                     "",
		"prd.md":                                    "",
	} {
		if got := convHStem(name); got != want {
			t.Errorf("%q: %q, want %q", name, got, want)
		}
	}
	for name, want := range map[string]bool{
		"prd-repair-p1.md": true, "-repair-p1.md": true, "prd-repair-p11.md": false, "prd-repair-p1.md.bak": false,
		".prd-repair-p1.md": false, "prd-repair-p01.md": false, "prd-Repair-p1.md": false, "prd-repair-p1.md\r": false,
	} {
		if got := convHNamed(name, "1"); got != want {
			t.Errorf("%q: %v", name, got)
		}
	}
	good := []byte(convHTestGood)
	if got, un := convHPick([]convHRecord{{"a", []byte("x")}, {"b", good}, {"c", good}}); got == nil || got.Name != "b" || un != nil {
		t.Errorf("the first structured record: %v %v", got, un)
	}
	if got, un := convHPick([]convHRecord{{"a", []byte("x")}, {"b", []byte("y")}, {"c", nil}}); got != nil || un == nil || un.Name != "b" {
		t.Errorf("the last that is not empty: %v %v", got, un)
	}
	for _, c := range []struct{ stem, foreign, want string }{
		{"prd", "prd-serial-repair-p1.md", "keeps its name"},
		{"prd", "prd-adversarial-repair-p1.md", "rename prd-adv"},
		{"prd", "prdx-repair-p1.md", "does not open"},
		{"prd", "Prd-x-repair-p1.md", "does not open"},
		{"", "-x-repair-p1.md", "does not open"},
	} {
		if got := convHRemedy(c.stem, c.foreign, "O"); !strings.Contains(got, c.want) {
			t.Errorf("%s for %q: %s", c.foreign, c.stem, got)
		}
	}
}

func TestConvHDate(t *testing.T) {
	for _, c := range []struct {
		name, at, stamp, state, word string
		fault                        bool
	}{
		{"after", convHTestAfter, convHTestStamp, "ok", "", false},
		{"the same second", convHTestStamp, convHTestStamp, "ok", "", false},
		{"the second before", "2026-04-01T09:59:59Z", convHTestStamp, "ok", convWhyLegacy, false},
		{"no time", "", convHTestStamp, "ok", convWhyUndated, false},
		{"a zone", "2026-04-02T00:00:00+05:00", convHTestStamp, "ok", convWhyUndated, false},
		{"a fraction", "2026-04-02T00:00:00.5Z", convHTestStamp, "ok", convWhyUndated, false},
		{"a small z", "2026-04-02T00:00:00z", convHTestStamp, "ok", convWhyUndated, false},
		{"a carriage return", convHTestAfter + "\r", convHTestStamp, "ok", convWhyUndated, false},
		{"a vertical tab in it", "2026-04-02\v00:00:00Z", convHTestStamp, "ok", convWhyUndated, false},
		{"an accented letter in it", "2026-04-02\u00c900:00:0Z", convHTestStamp, "ok", convWhyUndated, false},
		{"no stamp", convHTestAfter, "", "no-stamp", convWhyNoStamp, false},
		{"no history", convHTestAfter, "", "no-history", convWhyNoHistory, false},
		{"a history cut short", convHTestAfter, "", "shallow", convWhyNoHistory, false},
		{"cut short with a stamp before the opening", convHTestAfter, convHTestStamp, "shallow", "", false},
		{"cut short with a stamp after it", "2026-04-01T09:59:59Z", convHTestStamp, "shallow", convWhyNoHistory, false},
		{"cut short and no time", "z", convHTestStamp, "shallow", convWhyNoHistory, false},
		{"a stamp that is no time", convHTestAfter, "", "ok", "", true},
		{"an unknown state", convHTestAfter, convHTestStamp, "OK", "", true},
	} {
		got := convHDate("1.2.3", c.at, c.stamp, c.state)
		if got.Word != c.word || (got.Fault != "") != c.fault || (got.Why == "") != c.fault {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
}

// convHTestSeries writes a series whose MAJOR count falls from 2 to 1 between its two passes.
func convHTestSeries(t *testing.T, w base.World, at string) {
	t.Helper()
	convTestPut(t, w, convHTestDir+"prd-adversarial-p1.md", convTestPass("verdict: EXIT_CONDITION_NOT_MET", "findings_critical: 0", "findings_major: 2", "invoked_at: "+at))
	convTestPut(t, w, convHTestDir+"prd-adversarial-p2.md", convTestPass("verdict: EXIT_CONDITION_MET", "findings_critical: 0", "findings_major: 1"))
}

func TestConvArmH(t *testing.T) {
	basetest.Beside(t)
	type files map[string]string
	const own, other = "prd-repair-p1.md", "arch-repair-p1.md"
	for _, c := range []struct {
		name  string
		files files
		at    string
		state string // "nil" sets no reader
		want  []string
		asked int
		fault bool
	}{
		{"its own record, no reader needed", files{own: convHTestGood, other: "x"}, convHTestAfter, "nil", nil, 0, false},
		{"no record", nil, convHTestAfter, "nil", []string{"FAIL converge-h", "prd-adversarial-p1.md", "0C/2M to 0C/1M", "no repair record for pass 1", "/prd-repair-p1.md."}, 0, false},
		{"a record of another pass", files{"prd-repair-p2.md": convHTestGood}, convHTestAfter, "nil", []string{"no repair record for pass 1"}, 0, false},
		{"an empty record", files{own: ""}, convHTestAfter, "nil", []string{"no repair record for pass 1"}, 0, false},
		{"not structured", files{own: "disposition: x\nedit sites: y\n"}, convHTestAfter, "nil", []string{"prd-repair-p1.md is not structured", "`edit:`, `derivation:`"}, 0, false},
		{"a label no locale agrees on", files{own: "disposition: fixed\nedit:\xff a\nderivation: x\n"}, convHTestAfter, "nil", []string{"prd-repair-p1.md is no text: line 2 holds bytes that are not UTF-8 text"}, 0, false},
		{"another name, owed", files{other: convHTestGood}, convHTestAfter, "ok", []string{"FAIL converge-h", "is absent", "is arch-repair-p1.md", "so the exact name is owed", "does not open"}, 1, false},
		{"another name beside its own unstructured", files{other: convHTestGood, own: "x"}, convHTestAfter, "ok", []string{"FAIL", "is not a structured record;", "is arch-repair-p1.md"}, 1, false},
		{"another name beside its own of odd bytes", files{other: convHTestGood, own: "disposition: fixed\nedit:\xff a\nderivation: x\n"}, convHTestAfter, "ok", []string{"FAIL", "is no text (line 2 holds", "is arch-repair-p1.md"}, 1, false},
		{"another name, opened before", files{other: convHTestGood}, "2026-03-01T00:00:00Z", "ok", []string{"UNJUDGED H\tlegacy"}, 1, false},
		{"another name, no time", files{other: convHTestGood}, "", "ok", []string{"UNJUDGED H\tundated"}, 1, false},
		{"another name, no stamp", files{other: convHTestGood}, convHTestAfter, "no-stamp", []string{"UNJUDGED H\tno-stamp"}, 1, false},
		{"another name, no reader", files{other: convHTestGood}, convHTestAfter, "nil", nil, 0, true},
		{"another name, an unknown state", files{other: convHTestGood}, convHTestAfter, "?", nil, 1, true},
	} {
		w, ctl := basetest.World(t)
		convHTestSeries(t, w, c.at)
		for n, text := range c.files {
			convTestPut(t, w, convHTestDir+n, text)
		}
		r := convTestOpen(t, w, convModeFull, "--series", convHTestDir+"prd-adversarial-")
		var asked []string
		if c.state != "nil" {
			stamp := ""
			if c.state == "ok" {
				stamp = convHTestStamp
			}
			r.h.stamp = convHTestReader(stamp, c.state, &asked)
		}
		res := r.convArmH()
		if (res != nil) != c.fault || (res != nil && res.Exit != 2) {
			t.Errorf("%s: %+v", c.name, res)
		}
		if c.fault && !strings.Contains(ctl.Stderr(), convHRelease) {
			t.Errorf("%s: %s", c.name, ctl.Stderr())
		}
		if len(asked) != c.asked || (len(asked) > 0 && asked[0] != convHRelease) {
			t.Errorf("%s: asked %v", c.name, asked)
		}
		seen := convHTestSeen(r)
		if c.want == nil && seen != "UNJUDGED " {
			t.Errorf("%s: %s", c.name, seen)
		}
		convHTestWant(t, c.name, seen, c.want...)
		for _, f := range r.findings {
			if strings.Count(f.Text, "Fix:") != 1 {
				t.Errorf("%s: %s", c.name, f.Text)
			}
		}
	}
}

// Every pass is judged, the reader is asked once, and a directory of a record's name is no record.
func TestConvArmHSeries(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t, basetest.In("docs"))
	at := "planning-artifacts/s5/"
	for i, m := range []string{"3", "2", "1"} {
		convTestPut(t, w, "docs/"+at+"prd-p"+convItoa(i)+".md", convTestPass("verdict: EXIT_CONDITION_NOT_MET", "findings_critical: 0", "findings_major: "+m, "invoked_at: "+convHTestAfter))
	}
	convTestPut(t, w, "docs/"+at+"prd-p3.md", convTestPass("verdict: EXIT_CONDITION_MET", "findings_critical: 0", "findings_major: 0"))
	convTestPut(t, w, "docs/"+at+"x-repair-p1.md", convHTestGood)
	convTestPut(t, w, "docs/"+at+"x-repair-p2.md", convHTestGood)
	if err := os.Mkdir(w.Cwd+"/"+at+"prd-repair-p2.md", 0o755); err != nil {
		t.Fatal(err)
	}
	r := convTestOpen(t, w, convModeFull, "--series", at+"prd-p")
	var asked []string
	r.h.stamp = convHTestReader(convHTestStamp, "ok", &asked)
	if res := r.convArmH(); res != nil {
		t.Fatalf("%+v", *res)
	}
	seen := convHTestSeen(r)
	convHTestWant(t, "the series", seen, "UNJUDGED H\tambiguous", "for pass 1 is", "for pass 2 is")
	if len(r.findings) != 2 || len(asked) != 1 {
		t.Errorf("asked %v\n%s", asked, seen)
	}
}

// A record that exists and cannot be read is no answer.
func TestConvArmHUnreadable(t *testing.T) {
	basetest.Beside(t)
	if os.Getuid() == 0 {
		t.Skip("root reads every file")
	}
	for _, name := range []string{"prd-repair-p1.md", "x-repair-p1.md"} {
		w, _ := basetest.World(t)
		convHTestSeries(t, w, convHTestAfter)
		p := convTestPut(t, w, convHTestDir+name, convHTestGood)
		if err := os.Chmod(p, 0); err != nil {
			t.Fatal(err)
		}
		r := convTestOpen(t, w, convModeFull, "--series", convHTestDir+"prd-adversarial-")
		if res := r.convArmH(); res == nil || res.Exit != 2 || len(r.findings) != 0 {
			t.Errorf("%s: %+v %s", name, res, convHTestSeen(r))
		}
	}
}
