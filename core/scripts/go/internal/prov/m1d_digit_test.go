package prov

import "testing"

// A retro path is read beside its counterpart, not run.
func TestRetroPathDigits(t *testing.T) {
	const dir = "docs" + "/retro/"
	for p, want := range map[string]bool{
		dir + "s12/retro.md":           true,
		dir + "s\u0661\u0662/retro.md": true, // Arabic-Indic digits
		dir + "s\uff13/retro.md":       true, // a full-width digit
		dir + "s12/retro.md\n":         true,
		dir + "s12/retro.md\n\n":       false,
		dir + "s12/retro.md\r":         false,
		dir + "s\u00b2/retro.md":       false, // a superscript is no decimal digit
		dir + "s/retro.md":             false,
		dir + "sx/retro.md":            false,
		dir + "s12/retro.md.bak":       false,
	} {
		if got := IsRetroPath(p); got != want {
			t.Errorf("IsRetroPath(%q) = %v", p, got)
		}
	}
}

// A digit in a field format is 0-9 and no other.
func TestSchemaPatternDigits(t *testing.T) {
	s := tSchema(t, nil)
	for name, cases := range map[string]map[string]bool{
		"integer":     {"12": true, "\u0661\u0662": false, "\uff11": false, "\u00b2": false, "1x": false, "": false},
		"iso8601_utc": {"2030-01-02T03:04:05Z": true, "\u0662030-01-02T03:04:05Z": false, "\u212a030-01-02T03:04:05Z": false},
	} {
		re := s.Patterns[name]
		if re == nil {
			t.Fatalf("the schema has no pattern %s", name)
		}
		for v, want := range cases {
			if got := matchWhole(re, v); got != want {
				t.Errorf("%s on %q: %v", name, v, got)
			}
		}
	}
	if got := widenSpace(`[\d-]\\d`); got != `[\d-]\\d` {
		t.Errorf("widenSpace = %q", got)
	}
}
