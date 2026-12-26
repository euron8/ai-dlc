package round

import (
	"regexp"
	"strings"
	"testing"
)

// convTestBlock is a provenance block holding the given lines.
func convTestBlock(lines ...string) string {
	return "<!-- " + mergeAdvBlockOpen + "\n" + strings.Join(lines, "\n") + "\n" + mergeAdvBlockClose + " -->\n"
}

// Must-not 1: the ceilings and the discount decide the verdict.
func TestConvBlockingMajor(t *testing.T) {
	if ConvCriticalExitCeiling != 0 || ConvMajorExitCeiling != 3 {
		t.Fatalf("ceilings %d and %d", ConvCriticalExitCeiling, ConvMajorExitCeiling)
	}
	for _, c := range []struct{ major, under, repair, want string }{
		{"5", "", "", "5"},
		{"5", "2", "", "3"},
		{"5", "", "2", "3"},
		{"5", "2", "3", "2"}, // the larger class, never the sum
		{"5", "3", "2", "2"},
		{"5", "5", "0", "0"},
		{"5", "6", "2", "5"}, // more underived than there are: nothing comes off
		{"5", "1", "6", "5"}, // more repair-introduced than there are: nothing comes off
		{"", "1", "1", ""},
		{"few", "1", "1", "few"},
		{"5", "x", "1", "5"},
		{"5", "1", "x", "4"},
		{"08", "1", "1", "08"}, // cannot be summed: nothing comes off
	} {
		if got, ok := ConvBlockingMajor(c.major, c.under, c.repair); got != c.want || ok != (c.major != "08") {
			t.Errorf("ConvBlockingMajor(%q, %q, %q) = %q %v, want %q", c.major, c.under, c.repair, got, ok, c.want)
		}
	}
}

// Must-not 9.
func TestConvProvisionalCounts(t *testing.T) {
	for _, c := range []struct {
		crit, major, under, repair string
		want, ok                   bool
	}{
		{"0", "4", "0", "1", true, true},
		{"0", "3", "0", "1", false, true}, // inside the ceiling without the discount
		{"0", "5", "0", "1", false, true}, // over it with the discount
		{"1", "4", "0", "1", false, true}, // a CRITICAL
		{"0", "4", "1", "1", false, true}, // underived alone brings it inside
		{"0", "5", "1", "2", true, true},
		{"0", "4", "", "1", false, true}, // an absent count
		{"0", "4", "0", "-1", false, true},
		{"0", "4", "08", "1", false, false}, // digits that cannot be summed decide nothing
		{"0", "09", "0", "1", false, false},
		{"0", "9", "0", "08", false, false},
	} {
		got, ok := ConvProvisionalCounts(ConvMajorExitCeiling, c.crit, c.major, c.under, c.repair)
		if got != c.want || ok != c.ok {
			t.Errorf("ConvProvisionalCounts(%q %q %q %q) = %v %v, want %v %v", c.crit, c.major, c.under, c.repair, got, ok, c.want, c.ok)
		}
	}
}

// Must-not 9: each condition alone makes the pass not provisional.
func TestConvProvisionalPass(t *testing.T) {
	good := ConvPassHeader{Merged: true, Attestation: "attested", Measure: "words", Verdict: "EXIT_CONDITION_NOT_MET",
		Critical: "0", Major: "5", Underived: "0", Repair: "2"}
	if got, ok := ConvProvisionalPass(3, good); !got || !ok {
		t.Fatal("the sound provisional pass is not provisional")
	}
	for name, change := range map[string]func(p *ConvPassHeader){
		"not merged":       func(p *ConvPassHeader) { p.Merged = false },
		"not attested":     func(p *ConvPassHeader) { p.Attestation = "differs" },
		"measured by line": func(p *ConvPassHeader) { p.Measure = "" },
		"met":              func(p *ConvPassHeader) { p.Verdict = "EXIT_CONDITION_MET" },
		"no repair count":  func(p *ConvPassHeader) { p.Repair = "" },
	} {
		p := good
		change(&p)
		if got, ok := ConvProvisionalPass(3, p); got || !ok {
			t.Errorf("%s: provisional %v, ok %v", name, got, ok)
		}
	}
}

func TestConvAtKey(t *testing.T) {
	for at, want := range map[string]string{
		"2026-01-02T03:04:19Z":            "2026-01-02T03:04:19.000000000",
		"2026-01-02T03:04:19.000Z":        "2026-01-02T03:04:19.000000000",
		"2026-01-02T03:04:19.497Z":        "2026-01-02T03:04:19.497000000",
		"2026-01-02T03:04:19.1234567899Z": "2026-01-02T03:04:19.123456789",
		"2026-01-02":                      "2026-01-02.000000000",
		"":                                ".000000000",
	} {
		if got := ConvAtKey(at); got != want {
			t.Errorf("ConvAtKey(%q) = %q, want %q", at, got, want)
		}
	}
	if !(ConvAtKey("2026-01-02T03:04:19Z") < ConvAtKey("2026-01-02T03:04:19.497Z")) {
		t.Error("a time with a fraction must come after the whole second")
	}
}

// Must-not 10: the pass a divergence is judged against is found by this key.
func TestConvOrderKey(t *testing.T) {
	for name, want := range map[string]string{
		"x-adversarial-p3.md":           "003",
		"st/x-adversarial-p13.md":       "013",
		"x-pass4-verification.md":       "004",
		"p2-x-pass11.md":                "011", // the last token
		"xpp7.md":                       "007",
		"x-p1234.md":                    "1234",
		"notes.md":                      "",
		"x-pass.md":                     "",
		"x-p08.md":                      "000", // a leading zero reads as octal, which has no 8
		"x-p010.md":                     "008",
		"x-p018.md":                     "000",
		"x-p99999999999999999999999.md": "9223372036854775807",
	} {
		if got := ConvOrderKey(name); got != want {
			t.Errorf("ConvOrderKey(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestConvDispatchID(t *testing.T) {
	re := regexp.MustCompile(ConvDispatchIDPattern)
	tool, call := "toolu"+"_", "call"+"_"
	for id, want := range map[string]bool{
		tool + strings.Repeat("a", 22) + "-_":       true,
		tool + strings.Repeat("a", 23):              false,
		tool + "1234567890123_7":                    true,
		tool + "123456789012_7":                     false,
		call + strings.Repeat("0f", 16):             true,
		call + strings.Repeat("0g", 16):             false,
		tool + "cross1_g1_dispatch":                 false,
		"x" + tool + strings.Repeat("a", 24):        false,
		tool + strings.Repeat("a", 24) + "\nsecond": false,
	} {
		if re.MatchString(id) != want {
			t.Errorf("%q: matched %v, want %v", id, !want, want)
		}
		opens := false
		for _, p := range ConvDispatchIDPrefixes {
			opens = opens || strings.HasPrefix(id, p)
		}
		if want && !opens {
			t.Errorf("%q opens with no declared prefix", id)
		}
	}
}

func TestConvBlockField(t *testing.T) {
	data := []byte("verdict: outside\n" + convTestBlock("verdict: \t first # kept ", "verdict: second", "empty:") + "late: x\n" + convTestBlock("late: y"))
	for key, want := range map[string]string{"verdict": "first # kept ", "empty": "", "late": "y", "none": "", "verdic": ""} {
		if got := ConvBlockField(data, key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

// Must-not 10.
func TestConvSeverityCount(t *testing.T) {
	for _, c := range []struct{ line, want string }{
		{"findings_critical: 4", "4"},
		{"findings_critical: 4 # was 7", "47"}, // every digit of the value
		{"findings_critical: none\nfindings: 7 critical, 6 MAJOR", "7"},
		{"findings: 14 (4  CRITICAL, 6 MAJOR)", "4"},
		{"findings: 14 total", ""},
		{"findings_major: 3", ""},
	} {
		if got := ConvSeverityCount([]byte(convTestBlock(strings.Split(c.line, "\n")...)), "CRITICAL"); got != c.want {
			t.Errorf("%q: %q, want %q", c.line, got, c.want)
		}
	}
}

func TestConvSeriesExcluded(t *testing.T) {
	for name, want := range map[string]bool{
		"x-resolution-p2.md":               true,
		"x-repair-p2.md":                   true,
		"x-adversarial-p2-repair-lane1.md": true,
		"x-adversarial-p2.md":              false,
		"x-resolution-notes.md":            false,
		"x-repair.md":                      false,
	} {
		if got := ConvSeriesExcluded(name); got != want {
			t.Errorf("%s: excluded %v, want %v", name, got, want)
		}
	}
}

func TestConvEraCompare(t *testing.T) {
	const stamp = "2026-01-02T03:04:05Z"
	for at, want := range map[string]bool{
		"2026-01-02T03:04:05Z":    true,
		"2026-01-02T03:04:05.9Z":  true,
		"2026-01-02T03:04:04.9Z":  false,
		"2027-01-02T03:04:05":     true,
		"2027-01-02 03:04:05Z":    false, // no ISO time
		"2027-01-02":              false,
		"":                        false,
		"soon, after the release": false,
	} {
		if got := ConvEraCompare(at, stamp); got != want {
			t.Errorf("%q: %v, want %v", at, got, want)
		}
	}
}
