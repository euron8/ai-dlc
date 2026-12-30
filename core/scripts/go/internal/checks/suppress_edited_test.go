package checks

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// suppressUnder is the member of a metrics row that names the entries it stood on.
func suppressUnder(entries string) string { return `,"suppressed_by":[` + entries + `]` }

// suppressJudgeTexts judges texts as the verb judges its files.
func suppressJudgeTexts(t *testing.T, pending, archive, metrics string) suppressReport {
	t.Helper()
	doc, err := record.SuppressEntriesParse([]byte(pending))
	if err != nil {
		t.Fatal(err)
	}
	old, err := suppressParseArchive([]byte(archive))
	if err != nil {
		t.Fatal(err)
	}
	rows, skipped := record.GatelogMetricsParse([]byte(metrics))
	if why := suppressMetricsDoubt(metrics, rows); skipped > 0 || why != "" {
		t.Fatalf("%d metrics rows are not read, %s", skipped, why)
	}
	c := suppressCase{Table: append(suppressTable(doc, false), suppressTable(old, true)...), Catalog: map[string]bool{"5": true, "7": true},
		Timeline: suppressTimelineOf(suppressLedger, rows), Limit: "2030-01-01T00:00:00"}
	suppressResolveTimed(c.Table, doc, old)
	return suppressJudgeAll(c, suppressPlaces{Escalations: suppressEsc, Archive: suppressOld, Metrics: suppressLedger, Map: "map"})
}

// An expired suppression may not be given more life in place: not by a larger lifetime, not by a later
// authorization time, and not after a further gate recorded the changed entry.
func TestSuppressEdited(t *testing.T) {
	const (
		was   = "2029-01-01T00:00:00"
		later = "2029-01-02T12:00:00"
	)
	fail := func(at, entries string) string {
		return suppressLine(at, "core", "5", "FAIL", suppressVerdictFile+suppressUnder(entries))
	}
	waived := func(at, id, entries string) string {
		return suppressLine(at, "core", "5", "FAIL_WAIVED", suppressBy(id)+suppressUnder(entries))
	}
	e := func(expires, auth string) string { return suppressEntry("e", "5", expires, auth+"Z") }
	const one = `["e","1","` + was + `"]`
	first := fail(suppressG1, one)
	two := first + fail(suppressG2, one)
	restored := e("1", was)
	timed := func(day string) string {
		return "## e\n" + suppressBold + "SUPPRESSED\n**Suppresses:** 5\n**Expires after:** 3\n**Timed decision:** DP-1-2\n## d\n**Veto window:** DP-1-2\n**Proceeds at:** " + day + " 10:00\n"
	}
	for _, c := range []suppressTry{
		{name: "unchanged", pending: restored, metrics: first, values: []string{"adopted_fail_rows", "1"}},
		{name: "a larger lifetime", pending: e("3", was), metrics: two, rules: SuppressRuleEdited, says: "let the failure through under it: its lifetime was 1 gates and reads 3. Write back"},
		{name: "a later time", pending: e("1", later), metrics: two, rules: SuppressRuleEdited, says: "its authorization time was " + was + " and reads " + later + ". Write back"},
		{name: "both", pending: e("2", later), metrics: two, rules: SuppressRuleEdited, says: "reads 2, and its authorization"},
		{name: "restored, it is past its lifetime", pending: restored, metrics: two, rules: SuppressRuleExpired},
		{name: "restored, with a new entry", pending: restored + suppressEntry("n", "5", "1", later+"Z"), metrics: two, says: "WARN superseded", values: []string{"superseded", "1"}},
		{name: "changed, with a new entry", pending: e("3", was) + suppressEntry("n", "5", "1", later+"Z"), metrics: two, rules: SuppressRuleEdited},
		{name: "a smaller lifetime and an earlier time", pending: e("1", "2028-12-31T00:00:00"), metrics: fail(suppressG1, `["e","2","`+was+`"]`)},
		{name: "the same lifetime written otherwise", pending: e("02", was), metrics: fail(suppressG1, `["e","2","`+was+`"]`)},
		{name: "changed before a second gate recorded it", pending: e("3", was), metrics: first + fail(suppressG2, `["e","3","`+was+`"]`), rules: SuppressRuleEdited, says: "at " + suppressG1},
		{name: "the rows out of order", pending: e("3", was), metrics: fail(suppressG2, `["e","3","`+was+`"]`) + first, rules: SuppressRuleEdited, says: "at " + suppressG1},
		{name: "the second entry of a row", pending: e("3", was), metrics: fail(suppressG1, `["x","3","`+was+`"],`+one), rules: SuppressRuleEdited},
		{name: "a row that names another entry", pending: e("3", was), metrics: fail(suppressG1, `["x","1","`+was+`"]`)},
		{name: "a row that names none", pending: e("3", was), metrics: suppressLine(suppressG1, "core", "5", "FAIL", suppressVerdictFile)},
		{name: "a row of another check", pending: e("3", was), metrics: suppressLine(suppressG1, "core", "7", "FAIL", suppressUnder(one)) + suppressLine(suppressG1, "core", "5", "FAIL", suppressVerdictFile)},
		{name: "a row of another catalog", pending: e("3", was), metrics: suppressLine(suppressG1, "ext", "5", "PASS", suppressUnder(one)) + suppressLine(suppressG1, "core", "5", "FAIL", suppressVerdictFile)},
		{name: "a timed decision, unchanged", pending: timed("2029-01-01"), metrics: fail(suppressG2, `["e","3","2029-01-01T10:00:00"]`)},
		{name: "a timed decision moved later", pending: timed("2029-01-05"), metrics: fail(suppressG2, `["e","3","2029-01-01T10:00:00"]`), rules: SuppressRuleEdited, says: "its authorization time was 2029-01-01T10:00:00 and reads 2029-01-05T10:00:00"},
		{name: "repaired since", pending: e("3", was), metrics: first + suppressLine(suppressG2, "core", "5", "PASS", "")},
		{name: "waived, unchanged", pending: restored, metrics: waived(suppressG1, "e", one), values: []string{"waived_rows", "1"}},
		{name: "waived, a larger lifetime", pending: e("3", was), metrics: waived(suppressG1, "e", one), rules: SuppressRuleEdited, says: "reads 3"},
		{name: "waived, a later time", pending: e("1", later), metrics: waived(suppressG1, "e", one), rules: SuppressRuleEdited, says: "reads " + later},
		{name: "waived, turned into an override", pending: suppressClosed("e", "OVERRIDDEN", ""), metrics: waived(suppressG1, "e", one), rules: SuppressRuleEdited, says: "its status was SUPPRESSED (1 gates, authorized " + was + ") and reads OVERRIDDEN. Write back"},
		{name: "waived, archived and turned into an override", pending: "## x\n", archive: suppressClosed("e", "OVERRIDDEN", ""), metrics: waived(suppressG1, "e", one), rules: SuppressRuleEdited, says: suppressArchiveName + " was changed"},
		{name: "waived, always an override", pending: suppressClosed("e", "OVERRIDDEN", ""), metrics: suppressLine(suppressG1, "core", "5", "FAIL_WAIVED", suppressBy("e")), values: []string{"waived_rows", "1"}},
		{name: "an override beside the changed entry's check", pending: restored + suppressClosed("o", "OVERRIDDEN", ""), metrics: waived(suppressG1, "e", one)},
		{name: "waived, archived and unchanged", pending: "## x\n", archive: restored, metrics: waived(suppressG1, "e", one), says: "is archived in"},
		{name: "waived, archived and given more gates", pending: "## x\n", archive: e("3", was), metrics: waived(suppressG1, "e", one), rules: SuppressRuleEdited, says: suppressArchiveName + " was changed"},
		{name: "an archived entry the waiver does not name", pending: suppressEntry("n", "5", "1", was+"Z"), archive: e("3", was), metrics: first + waived(suppressG2, "n", ""), rules: SuppressRuleExpired},
	} {
		rep := suppressJudgeTexts(t, c.pending, c.archive, c.metrics)
		var rules []string
		said := strings.Join(rep.Notes, "\n")
		for _, f := range rep.Findings {
			rules = append(rules, f.Rule)
			said += "\n" + base.FindingLine(f)
		}
		if got := strings.Join(rules, " "); got != c.rules || !strings.Contains(said, c.says) {
			t.Errorf("%s: findings %q, want %q; %q in:\n%s", c.name, got, c.rules, c.says, said)
		}
		counts := rep.Counts.values()
		for i := 0; i < len(c.values); i += 2 {
			if counts[c.values[i]] != c.values[i+1] {
				t.Errorf("%s: %s is %s", c.name, c.values[i], counts[c.values[i]])
			}
		}
		if rep.Counts.Adopted+rep.Counts.Waived == 0 && c.name != "repaired since" {
			t.Errorf("%s: no row needed an entry", c.name)
		}
	}
}

// Seconds written into an authorization time that a gate recorded to the minute are no later time; a later turn is.
func TestSuppressEditedToTheMinute(t *testing.T) {
	row := suppressLine(suppressG1, "core", "5", "FAIL", suppressVerdictFile+suppressUnder(`["e","1","2029-01-01T00:00"]`))
	for auth, edited := range map[string]bool{"2029-01-01T00:00Z": false, "2029-01-01T00:00:45Z": false, "2029-01-01T00:01Z": false, "2029-01-01T00:01:05Z": true, "2029-01-01T00:02Z": true, "2029-01-01T03:00Z": true} {
		r := suppressJudgeTexts(t, suppressEntry("e", "5", "1", auth), "", row)
		found := false
		for _, f := range r.Findings {
			found = found || f.Rule == SuppressRuleEdited
		}
		if found != edited {
			t.Errorf("%s: edited %v, want %v: %+v", auth, found, edited, r.Findings)
		}
	}
}
