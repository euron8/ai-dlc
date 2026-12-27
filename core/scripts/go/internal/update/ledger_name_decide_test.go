package update

import (
	"slices"
	"testing"

	"ai-dlc/internal/basetest"
)

func TestLedgerNameID(t *testing.T) {
	basetest.Beside(t)
	for label, want := range map[string]string{
		"PC-S1-A":               "PC-S1-A",
		"PC-S1":                 "PC-S1",
		"BL-12":                 "BL-12",
		"PC-S1-A (a remark)":    "PC-S1-A",
		"PC-S1-A:":              "PC-S1-A",
		"PC-S1-A. (a remark)":   "PC-S1-A",
		"PC-S1-A \u2014":        "PC-S1-A",
		"PC-S1-A and more":      "",
		"PC-S1-A (a) b":         "",
		"PC-S1 (a remark)":      "",
		"PC-S1-A\u00a0(remark)": "",
		"A title":               "",
		"":                      "",
	} {
		if got := ledgerNameID(label); got != want {
			t.Errorf("%q: %q, want %q", label, got, want)
		}
	}
	for label, want := range map[string]string{"PC-S12-A": "PC-S12", "PC-S12": "", "PC-Sx-A": "", "BL-12-A": ""} {
		if got := ledgerSprintOf(label); got != want {
			t.Errorf("sprint of %q: %q, want %q", label, got, want)
		}
	}
}

func TestLedgerMessageNames(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name, message string
		id, sprint    bool
	}{
		{"in the subject", "fix PC-S1-A", true, false},
		{"only not discharged", "x\n\nNot-discharged: PC-S1-A", false, false},
		{"not discharged, and named", "x PC-S1-A\n\nNot-discharged: PC-S1-A", true, false},
		{"another spelling of that line", "x\n\nnot-discharged: PC-S1-A", true, false},
		{"a space at that line's end", "x\n\nNot-discharged: PC-S1-A ", true, false},
		{"the bare sprint", "closes PC-S1, and more", false, true},
		{"the bare sprint ends a sentence", "closes PC-S1.", false, true},
		{"the bare sprint, not discharged", "x\n\nNot-discharged: PC-S1", false, false},
		{"another sprint", "closes PC-S12", false, false},
		{"a longer id with a dot", "closes PC-S1.x", false, false},
	} {
		if id, sp := ledgerMessageNames(c.message, "PC-S1-A"), ledgerMessageNamesSprint(c.message, "PC-S1"); id != c.id || sp != c.sprint {
			t.Errorf("%s: %v and %v, want %v and %v", c.name, id, sp, c.id, c.sprint)
		}
	}
}

func TestLedgerNamed(t *testing.T) {
	basetest.Beside(t)
	const names, cites = "fix PC-S1-A", "x\n\nNot-discharged: PC-S1-A"
	subj := []string{"core/scripts/a.sh"}
	for _, c := range []struct {
		name    string
		commits []ledgerCommit
		known   bool
		want    string
		ids     []string
	}{
		{"none", nil, true, "", nil},
		{"on the subject", []ledgerCommit{{ID: "1", Message: names, Files: subj}}, true, LedgerNamedUpstream, []string{"1"}},
		{"only cited", []ledgerCommit{{ID: "1", Message: cites, Files: subj}}, true, LedgerNamedCitedOnly, []string{"1"}},
		{"one cites, one names", []ledgerCommit{{ID: "1", Message: cites, Files: subj}, {ID: "2", Message: names, Files: subj}}, true, LedgerNamedUpstream, []string{"2"}},
		{"documents only", []ledgerCommit{{ID: "1", Message: names, Files: []string{"docs/a.md"}}}, true, LedgerNamedDocsOnly, []string{"1"}},
		{"a test that stays here", []ledgerCommit{{ID: "1", Message: names, Files: []string{"core/fixtures/own/run.sh"}}}, true, LedgerNamedDocsOnly, []string{"1"}},
		{"a test that ships", []ledgerCommit{{ID: "1", Message: names, Files: []string{"core/fixtures/ships/run.sh"}}}, true, LedgerNamedOffSubject, []string{"1"}},
		{"another file", []ledgerCommit{{ID: "1", Message: names, Files: []string{"core/scripts/b.sh"}}}, true, LedgerNamedOffSubject, []string{"1"}},
		{"another file, subject not known", []ledgerCommit{{ID: "1", Message: names, Files: []string{"core/scripts/b.sh"}}}, false, LedgerNamedUpstream, []string{"1"}},
		{"a release, the file in its span", []ledgerCommit{{ID: "1", Message: names, Files: []string{"VERSION"}, Span: subj}}, true, LedgerNamedUpstream, []string{"1"}},
		{"a release, the file not in its span", []ledgerCommit{{ID: "1", Message: names, Files: []string{"VERSION"}, Span: []string{"VERSION"}}}, true, LedgerNamedOffSubject, []string{"1"}},
	} {
		got := ledgerNamed("PC-S1-A", c.commits, subj, c.known, []string{"own"})
		if got.Status != c.want || !slices.Equal(got.Commits, c.ids) {
			t.Errorf("%s: %s %v, want %s %v", c.name, got.Status, got.Commits, c.want, c.ids)
		}
	}
}
