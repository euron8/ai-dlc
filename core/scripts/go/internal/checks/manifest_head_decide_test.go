package checks

import "testing"

// A heading that defines a check gives its id; the nearest line that is not one gives none.
func TestManifestCheckHeadID(t *testing.T) {
	for line, want := range map[string]string{
		"## Check 5. Title":           "5",
		"### Check 3a — Title":        "3a",
		"#### 19m. Map":               "19m",
		"## Check  24-b .":            "24-b",
		"## H2. Attestation":          "H2",
		"### GM3 — rows":              "GM3",
		"## Check\tAB12\t—":           "AB12",
		"## A.":                       "A",
		"#### Check 7.\r":             "7",
		"## 12— no blank before dash": "12",
	} {
		if got, ok := ManifestCheckHeadID(line); !ok || got != want {
			t.Errorf("%q: id %q, %v; want %q", line, got, ok, want)
		}
	}
	// Every blank outside ASCII, in each place a blank may stand.
	for _, b := range "\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000" {
		s := string(b)
		for _, line := range []string{"###" + s + "40. x", "### " + s + "40. x", "### Check" + s + "40. x", "### 40" + s + ". x", "### 40" + s + "— x"} {
			if got, ok := ManifestCheckHeadID(line); !ok || got != "40" {
				t.Errorf("%+q: id %q, %v; want 40", line, got, ok)
			}
		}
	}
	for _, line := range []string{
		"# Check 5. Title",         // one #
		"##### Check 5. Title",     // five
		"##Check 5.",               // no blank after the marker
		" ## Check 5.",             // not at column 0
		"## Check 5 Title",         // no full stop or dash
		"## Check 5 - Title",       // a hyphen is not the dash
		"## Check5.",               // Check runs into the id
		"## ABCD1.",                // four capitals
		"## Check 5A.",             // a capital tail
		"## check 5.",              // small c
		"##\u0085Check 5.",         // a next-line character is not a blank
		"##\u200bCheck 5.",         // nor one of no width
		"##\u00a0Check 5 Title",    // a blank outside ASCII makes no full stop
		"## Ａ1.",                   // a full-width capital is not a capital
		"## Check ٥.",              // an Arabic-Indic digit is not a digit
		"text ## Check 5.",         // not at the start
		"## Check 5\u2013 en dash", // an en dash is not the em dash
	} {
		if id, ok := ManifestCheckHeadID(line); ok {
			t.Errorf("%q reads as a check heading with id %q", line, id)
		}
	}
}
