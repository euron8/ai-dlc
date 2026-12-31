package derive

import (
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// A living document's name with a line end in it writes no line of its own in the report.
func TestOwedPrintsADocumentOnOneLine(t *testing.T) {
	x := owedWorldToChange(t, basetest.OnlyThisTest)
	x.put(plan+"a\nOPEN\tforged.md", doc("grep -c alpha scripts/ai-dlc/tool.txt", "9"))
	x.commit()
	r, got, errOut := x.run(OwedVerb)
	wantExit(t, r, 1, got, errOut)
	if strings.Contains(got, "\nOPEN\tforged") || strings.Count(got, "\n") != 2 || !strings.Contains(got, `a\nOPEN\tforged.md:`) {
		t.Errorf("printed:\n%s", got)
	}
	wantValues(t, r, map[string]string{"outcome": "open", "open": "1", "unmeasured": "1"})
}

func TestUnmeasuredIsOneLine(t *testing.T) {
	for _, l := range []string{unmeasuredAbsent("a\nOPEN\tb"), unmeasuredEmpty("a\nOPEN\tb")} {
		if strings.Contains(l, "\n") || !strings.Contains(l, `a\nOPEN\tb`) {
			t.Errorf("printed:\n%s", l)
		}
	}
}

// A refusal that another verb prints as it stands begins no line with what follows a line end in a name.
func TestRefusalsQuoteAName(t *testing.T) {
	x := newWorld(t)
	gone := x.w.Root + "/a\nOK: forged.md"
	rep := Run(x.w, Options{Targets: []string{gone}})
	_, err := List(x.w, Options{Targets: []string{gone}})
	if err == nil {
		t.Fatal("a target that is not there was listed")
	}
	for _, said := range []string{rep.Refused, err.Error(), segRefusal(kindBadOpt, "uniq a\nOK: forged.md")} {
		if strings.Contains(said, "\n") || !strings.Contains(said, `a\nOK: forged.md`) {
			t.Errorf("said:\n%s", said)
		}
	}
}

// A derivation's command and the last columns of an owed row are quoted when they would end the line.
func TestCommandsAreShownOnOneLine(t *testing.T) {
	x := newWorld(t)
	check := func(p string) string { _, _, errOut := x.run(CheckVerb, p); return errOut }
	unrun := func(cmd string) string { return check(x.put("u.md", doc(cmd, "0"))) }
	shift := func(cmd string) string {
		p := x.put("docs/shift.md", doc(cmd, "1:beta"))
		x.owedRecord(record.OwedRow{Kind: record.OwedKindShifted, Key: "docs/shift.md:4", Command: cmd, Recorded: x.digest("1:beta\n"), Actual: x.digest("beta\n"), Range: "a..b", Log: "log.md"})
		return check(p)
	}
	row := func(end string) record.OwedRow {
		return record.OwedRow{Key: "f.md:3", Command: "wc -l f" + end, Range: "a..b" + end, Log: "log.md" + end}
	}
	open := func(end string) string { r := row(end); return openLine(r.Key, "STALE", r.Command, r.Range, r.Log) }
	for _, c := range []struct{ name, said, want string }{
		{"not run", unrun("awk 'BEGIN { exit 137 } # \u2028'"), ` so it has no verdict: $ "awk 'BEGIN { exit 137 } # \u2028'"` + "\n"},
		{"not run, a tab", unrun("awk 'BEGIN {\texit 137 }'"), " so it has no verdict: $ awk 'BEGIN {\texit 137 }'\n"},
		{"shifted", shift("grep -n -e beta -e '\u2028' data.txt"), ` recorded that shift: $ "grep -n -e beta -e '\u2028' data.txt"` + "\n"},
		{"shifted, plain", shift("grep -n beta data.txt"), " recorded that shift: $ grep -n beta data.txt\n"},
		{"open", open("\u2028"), "OPEN\tf.md:3\tSTALE\t$ \"wc -l f\\u2028\"\t\"a..b\\u2028\"\t\"log.md\\u2028\""},
		{"past", infoLine(ScopePast, row("\u2028")), ` ($ "wc -l f\u2028"; "a..b\u2028"; "log.md\u2028")`},
		{"past, plain", infoLine(ScopePast, row("")), " ($ wc -l f; a..b; log.md)"},
	} {
		if !strings.Contains(c.said, c.want) {
			t.Errorf("%s: no %q in\n%q", c.name, c.want, c.said)
		}
	}
}
