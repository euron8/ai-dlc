package checks

import (
	"fmt"
	"strings"
	"time"

	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

// escRuleSlot is the finding of an authorization line that does not hold `<time> | "<quote>"`.
const escRuleSlot = "esc-slot"

// escCitedEntry is one entry as the question about a cited entry reads it: every authorization line, not the first alone.
type escCitedEntry struct {
	escEntry
	File  string
	Lines []escCitedLine
}

// escCitedLine is one operator-authorization line.
type escCitedLine struct {
	Line  int // in the file, from 1
	Slots []steer.AuthSlot
}

// escCitedKey is a heading as a caller names it, with its marker or without, as the entries' keys are.
func escCitedKey(header string) string {
	return strings.TrimRight(escNoMarker(header), escBlanksPlain)
}

// escCitedFind is the entries of one file under a heading. entries are the file's, as escParse reads them. An error is a
// line whose reading a blank or a letter outside the plain set decides.
func escCitedFind(doc record.SuppressEntryDoc, entries []escEntry, file, key string) ([]escCitedEntry, error) {
	var out []escCitedEntry
	for i, rec := range doc.Records {
		if rec.Key != key {
			continue
		}
		e := escCitedEntry{escEntry: entries[i], File: file}
		for n, l := range rec.Body {
			f, ok := EscFieldOf(l)
			if !ok {
				return nil, fmt.Errorf("line %d: a blank or a letter outside the plain set decides what it says", rec.Line+1+n)
			}
			if f.Kind == EscFieldAuth {
				e.Lines = append(e.Lines, escCitedLine{Line: rec.Line + 1 + n, Slots: steer.AuthRowSlots(f.Value)})
			}
		}
		out = append(out, e)
	}
	return out, nil
}

// escSlotTrouble says what an authorization line lacks before any citation of it is looked for; "" when nothing.
func escSlotTrouble(l escCitedLine) string {
	if len(l.Slots) == 0 {
		return "it holds no `<time> | \"<quote>\"`"
	}
	for i, s := range l.Slots {
		switch {
		case !s.Quoted:
			return fmt.Sprintf("no closed quote stands directly after the bar of citation %d", i+1)
		case s.At == "":
			return fmt.Sprintf("citation %d states no time with hours and minutes, YYYY-MM-DDTHH:MM, before its bar", i+1)
		}
	}
	return ""
}

// escEarlier is the earlier of two times, the zero time standing for none.
func escEarlier(a, b time.Time) time.Time {
	if a.IsZero() || !b.IsZero() && b.Before(a) {
		return b
	}
	return a
}
