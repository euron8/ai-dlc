package record

import (
	"fmt"
	"strings"
	"unicode/utf8"

	regexp "ai-dlc/internal/base/lazyre"
)

// The record of derivations a pull left broken: one row a line, tab-separated, appended by the update and
// read by the derivation checks. Three kinds of row.
const (
	OwedKindOwed      = "OWED"      // a derivation the pull broke
	OwedKindShifted   = "SHIFTED"   // a derivation whose line numbers alone moved
	OwedKindRepointed = "REPOINTED" // an owed derivation, re-pointed to the one that replaces it
)

// OwedRow is one row of the record.
type OwedRow struct {
	Kind    string
	At      int    // the row's line in the record
	Key     string // <file>:<line> of the derivation, the file relative to the project root
	Command string // the derivation's command; on a REPOINTED row, the new one
	// Recorded and Actual: on an OWED row the two outputs, each joined and cut at 160 columns, either of
	// which may be empty; on a SHIFTED row the digest of the recorded output and of the matched text.
	Recorded, Actual string
	Range            string // <base>..<theirs> of the pull
	Log              string // the reconcile log that wrote the row
	NewKey           string // REPOINTED only: where the replacing derivation is
}

var (
	owedKeyRE    = regexp.MustCompile(`^.+:[0-9]+$`)
	owedDigestRE = regexp.MustCompile(`^[0-9a-f]+$`)
)

// owedShape is why a line is no row, "" when it is one.
func owedShape(f []string) string {
	switch f[0] {
	case OwedKindOwed:
		if len(f) == 7 && owedKeyRE.MatchString(f[1]) && f[2] != "" && f[5] != "" && f[6] != "" {
			return ""
		}
	case OwedKindShifted:
		if len(f) == 7 && owedKeyRE.MatchString(f[1]) && f[2] != "" && owedDigestRE.MatchString(f[3]) &&
			owedDigestRE.MatchString(f[4]) && f[5] != "" && f[6] != "" {
			return ""
		}
	case OwedKindRepointed:
		if len(f) == 4 && owedKeyRE.MatchString(f[1]) && owedKeyRE.MatchString(f[2]) &&
			strings.HasPrefix(f[3], "$ ") && len(f[3]) > 2 {
			return ""
		}
	}
	return "a row is not OWED with seven tab-separated fields (file:line, command, recorded, actual, range, log), SHIFTED with seven (file:line, command, recorded digest, text digest, range, log) or REPOINTED with four (old key, new file:line, $ command)"
}

func owedRowOf(f []string, at int) OwedRow {
	if f[0] == OwedKindRepointed {
		return OwedRow{Kind: f[0], At: at, Key: f[1], NewKey: f[2], Command: f[3][2:]}
	}
	return OwedRow{Kind: f[0], At: at, Key: f[1], Command: f[2], Recorded: f[3], Actual: f[4], Range: f[5], Log: f[6]}
}

func owedBlankLine(l string) bool { return strings.Trim(l, " \t\n\v\f\r") == "" }

// OwedParse reads the record's text: its rows in file order. A blank line is skipped; one line that is no
// row refuses the whole record, and the error names it. So does a line that is not UTF-8 text.
func OwedParse(text string) ([]OwedRow, error) {
	var rows []OwedRow
	for i, l := range owedLines(text) {
		if owedBlankLine(l) {
			continue
		}
		if !utf8.ValidString(l) {
			return nil, fmt.Errorf("line %d is malformed: it is not UTF-8 text", i+1)
		}
		f := strings.Split(l, "\t")
		if why := owedShape(f); why != "" {
			return nil, fmt.Errorf("line %d is malformed: %s", i+1, why)
		}
		rows = append(rows, owedRowOf(f, i+1))
	}
	return rows, nil
}

// OwedParseLoose is the rows of a record that may hold lines that are no row: those are left out. For a
// reader that looks for one witnessing row and must not lose it to a damaged line elsewhere.
func OwedParseLoose(text string) []OwedRow {
	var rows []OwedRow
	for i, l := range owedLines(text) {
		if owedBlankLine(l) {
			continue
		}
		if f := strings.Split(l, "\t"); owedShape(f) == "" {
			rows = append(rows, owedRowOf(f, i+1))
		}
	}
	return rows
}

func owedLines(text string) []string {
	if text == "" {
		return nil
	}
	lines := strings.Split(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// Text is the row as its line in the record, without the newline. A tab or a newline inside a field would
// make another field or another row, so each is written as a space.
func (r OwedRow) Text() string {
	flat := strings.NewReplacer("\t", " ", "\n", " ").Replace
	if r.Kind == OwedKindRepointed {
		return strings.Join([]string{r.Kind, flat(r.Key), flat(r.NewKey), "$ " + flat(r.Command)}, "\t")
	}
	return strings.Join([]string{r.Kind, flat(r.Key), flat(r.Command), flat(r.Recorded), flat(r.Actual), flat(r.Range), flat(r.Log)}, "\t")
}
