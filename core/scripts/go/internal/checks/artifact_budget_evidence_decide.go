package checks

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// artifactBudgetGateWord is the snapshot's key for the last gate that passed.
const artifactBudgetGateWord = "last_gate" + "_passed"

var (
	// Both forms a Check 14 row is written in: the long label with its title, and the bare number.
	artifactBudgetRow14RE     = regexp.MustCompile(`^\|[\t-\r ]*(\[core\][\t-\r ]*)?14[\t-\r ]*(\||—|-)`)
	artifactBudgetRow14WideRE = regexp.MustCompile(`^\|` + base.SpaceEitherClass + `*(\[core\]` + base.SpaceEitherClass + `*)?14` + base.SpaceEitherClass + `*(\||—|-)`)
	artifactBudgetCitedRE     = regexp.MustCompile(`([0-9][0-9,]*)[\t-\r ]*tok`)
	artifactBudgetGateLineRE  = regexp.MustCompile(`^[\t-\r ]*[-*][\t-\r ].*` + artifactBudgetGateWord)
	artifactBudgetBulletAnyRE = regexp.MustCompile(`^[\t-\r ]*[-*][\t-\r ]`)
	artifactBudgetFirstDateRE = regexp.MustCompile(`[0-9]{4}-[0-9]{2}-[0-9]{2}`)
	artifactBudgetFirstTimeRE = regexp.MustCompile(`^T[0-9]{2}:[0-9]{2}(:[0-9]{2})?`)
)

// artifactBudgetEvidenceRow is the Check 14 row that is judged.
type artifactBudgetEvidenceRow struct {
	Line    int // in the log, from 1
	Text    string
	Section record.GatelogSection
	Newest  string // the greatest time of the section's heading block; "" when it is the only one with a row
}

// artifactBudgetPickRow picks the row of the newest gate. One section with a row needs no choice; of several the
// one whose heading block carries the greatest time is taken, never one by its place in the file, and a section
// without a time or two sections with the same one are refused. why is the refusal, one line or two; name is the log's, for its text.
func artifactBudgetPickRow(name string, sections []record.GatelogSection) (row artifactBudgetEvidenceRow, why []string) {
	const byTime = "      Check 15 selects the newest gate by the heading block's Timestamp (gate-validation.md step 12) and will not pick a row by position."
	var rows []artifactBudgetEvidenceRow // the last row of each section that has one
	for _, s := range sections {
		last := -1
		for i, l := range s.Lines {
			plain := artifactBudgetRow14RE.MatchString(l)
			if !plain && artifactBudgetRow14WideRE.MatchString(l) {
				return row, []string{fmt.Sprintf("%s: the Check 14 row at line %d is spaced with a character that is no plain space, so whether it is one turns on the locale.", name, s.Line+i)}
			}
			if (plain || artifactBudgetRow14WideRE.MatchString(l)) && !utf8.ValidString(l) {
				return row, []string{fmt.Sprintf("%s: the Check 14 row at line %d holds bytes that are no text, so what it cites cannot be told.", name, s.Line+i)}
			}
			if plain {
				last = i
			}
		}
		if last >= 0 {
			rows = append(rows, artifactBudgetEvidenceRow{Line: s.Line + last, Text: s.Lines[last], Section: s})
		}
	}
	switch len(rows) {
	case 0:
		return row, []string{"no Check 14 row found in " + name, "      Check 15 cannot verify an assertion that was never recorded."}
	case 1:
		return rows[0], nil
	}
	tie := -1
	for _, r := range rows {
		for _, t := range r.Section.Times {
			r.Newest = max(r.Newest, t)
		}
		switch {
		case r.Newest == "":
			return row, []string{fmt.Sprintf("%s holds Check 14 rows in more than one section, and the section at line %d carries no ISO timestamp in its heading block.", name, r.Section.Line), byTime}
		case r.Newest > row.Newest:
			row, tie = r, -1
		case r.Newest == row.Newest:
			tie = r.Section.Line
		}
	}
	if tie >= 0 {
		return row, []string{fmt.Sprintf("%s sections at lines %d and %d tie on the newest heading timestamp %s.", name, row.Section.Line, tie, row.Newest), byTime}
	}
	return row, nil
}

// artifactBudgetGateKey is the time the snapshot gives its last gate: the first date of the bullet that names it
// and of the lines that continue it, with the time that follows it, to the second. Text from `(prior)` on is
// about the gate before. "" when the snapshot gives none.
func artifactBudgetGateKey(lines []string) string {
	text, on := "", false
	for _, l := range lines {
		if on && (base.TrimSpaceC(l) == "" || !base.IsSpaceC(l[0]) || artifactBudgetBulletAnyRE.MatchString(l)) {
			break
		}
		on = on || artifactBudgetGateLineRE.MatchString(l)
		if on {
			text += " " + l
		}
	}
	text, _, _ = strings.Cut(text, "(prior)")
	m := artifactBudgetFirstDateRE.FindStringIndex(text)
	if m == nil {
		return ""
	}
	clock := artifactBudgetFirstTimeRE.FindString(text[m[1]:])
	if len(clock) == len("T03:04") {
		clock += ":00"
	}
	return text[m[0]:m[1]] + clock
}

// artifactBudgetKeyNames says whether a gate key names one of a heading block's times: by the day when the key
// has no time of day.
func artifactBudgetKeyNames(key, t string) bool {
	if len(key) == len("2030-01-02") {
		return strings.HasPrefix(t, key+"T")
	}
	return t == key
}

// artifactBudgetCrossCheck holds the snapshot's last gate against the newest section with a Check 14 row. A
// refusal names which gate the snapshot means, when the log has it.
func artifactBudgetCrossCheck(sections []record.GatelogSection, row artifactBudgetEvidenceRow, key string) []string {
	if len(key) == len("2030-01-02") {
		if artifactBudgetKeyNames(key, row.Newest) {
			return nil
		}
	} else {
		for _, t := range row.Section.Times {
			if t == key {
				return nil
			}
		}
	}
	var hit record.GatelogSection
	best := ""
	for _, s := range sections {
		for _, t := range s.Times {
			if artifactBudgetKeyNames(key, t) && t >= best {
				best, hit = t, s
			}
		}
	}
	if hit.Heading != "" {
		logged := false
		for _, l := range hit.Lines {
			logged = logged || artifactBudgetRow14RE.MatchString(l)
		}
		if !logged {
			return []string{fmt.Sprintf("the snapshot's "+artifactBudgetGateWord+" names %s, the gate whose section heads line %d: %s", key, hit.Line, artifactBudgetCut(hit.Heading, 120)),
				fmt.Sprintf("      the gate the snapshot names logged no Check 14 row. Check 15 has no evidence cell for the gate under audit; the newest section that carries one is line %d (%s).", row.Section.Line, row.Newest)}
		}
	}
	return []string{fmt.Sprintf("the snapshot's "+artifactBudgetGateWord+" names %s, which is not a heading timestamp of the newest gate section (line %d, %s).", key, row.Section.Line, row.Newest),
		"      The snapshot is stale or names a different gate than the newest entry in the live gate log; Check 15 will not verify either against the other."}
}

// artifactBudgetCited is the last measurement a row cites, `26774 tok` or `26,774 tok`. ok is false when it
// cites none; past is true when the figure is above the ceiling.
func artifactBudgetCited(row string, ceiling int64) (figure string, past, ok bool) {
	all := artifactBudgetCitedRE.FindAllStringSubmatch(row, -1)
	if all == nil {
		return "", false, false
	}
	figure = strings.ReplaceAll(all[len(all)-1][1], ",", "")
	n, err := strconv.ParseInt(figure, 10, 64)
	return figure, err != nil || n > ceiling, true
}
