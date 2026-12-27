package round

import (
	"fmt"
	"strings"

	"ai-dlc/internal/record"
)

// joinRowTime is what is known of a write-ledger row whose ts is no time: Why says what is wrong with it, Old
// that it was written before the time the question starts at.
type joinRowTime struct {
	Why string
	Old bool
}

// joinRowTimes is the rows with no time that can be read, by their line. Every program that writes the ledger
// appends, so such a row is Old when a row below it is from before from, unless a row above it is from from on:
// then lines were put together from two ledgers and their order says nothing. With no from, none is Old. A row
// that is not Old may be from the time asked about, and is never passed over without a word.
func joinRowTimes(rows []record.ArtifactRow, from string) map[int]joinRowTime {
	out := map[int]joinRowTime{}
	var open []int
	begun := false
	for _, r := range rows {
		ts, isText := joinJSONText(string(r.Fields["ts"]))
		if joinISO(ts) {
			if begun = begun || ts >= from; !begun {
				for _, line := range open {
					out[line] = joinRowTime{Why: out[line].Why, Old: true}
				}
				open = nil
			}
			continue
		}
		why := fmt.Sprintf("has a ts %q that is no time", ts)
		switch _, there := r.Fields["ts"]; {
		case joinRowLost(r, "ts"):
			why = "has no ts and has a key that cannot be read"
		case !there:
			why = "has no ts"
		case !isText:
			why = "has a ts that is no text"
		case ts == "":
			why = "has no time (its ts is empty)"
		}
		out[r.Line] = joinRowTime{Why: why}
		if !begun {
			open = append(open, r.Line)
		}
	}
	return out
}

// joinRowLost: the row lacks the field and has a key that cannot be read, which may be that field's.
func joinRowLost(r record.ArtifactRow, field string) bool {
	if _, there := r.Fields[field]; there {
		return false
	}
	for key := range r.Fields {
		if joinRowOdd(key) {
			return true
		}
	}
	return false
}

// joinRowOdd: the text holds a control character, or the character that stands for bytes nobody can read.
func joinRowOdd(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return r < ' ' || r == 0x7f || r == '\uFFFD' })
}
