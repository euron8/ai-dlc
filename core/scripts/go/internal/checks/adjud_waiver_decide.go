package checks

import (
	"strings"
	"unicode/utf8"

	regexp "ai-dlc/internal/base/lazyre"
)

// adjudBlank says whether a character is one a waiver key is stripped of: ASCII whitespace, the four
// separators 0x1c to 0x1f, the next-line character 0x85, and the space, line and paragraph separators.
func adjudBlank(r rune) bool {
	switch {
	case r >= 0x09 && r <= 0x0d, r >= 0x1c && r <= 0x20, r == 0x85, r == 0xa0, r == 0x1680,
		r >= 0x2000 && r <= 0x200a, r == 0x2028, r == 0x2029, r == 0x202f, r == 0x205f, r == 0x3000:
		return true
	}
	return false
}

// AdjudWaiverKey is a waiver id or an entry's header key as the two are compared: with its trailing blank
// characters stripped. A byte that is not valid text is never stripped.
func AdjudWaiverKey(s string) string {
	for len(s) > 0 {
		r, size := utf8.DecodeLastRuneInString(s)
		if r == utf8.RuneError && size <= 1 || !adjudBlank(r) {
			break
		}
		s = s[:len(s)-size]
	}
	return s
}

// adjudStrip strips the same characters from both ends.
func adjudStrip(s string) string {
	s = AdjudWaiverKey(s)
	for len(s) > 0 {
		r, size := utf8.DecodeRuneInString(s)
		if r == utf8.RuneError && size <= 1 || !adjudBlank(r) {
			break
		}
		s = s[size:]
	}
	return s
}

var adjudSeriesSprint = regexp.MustCompile(`-s([0-9]+)-`)

// AdjudVerdictSprint is the sprint a verdict belongs to: the digits of the first `-s<N>-` in its series
// id. ok is false for a series id that carries none.
func AdjudVerdictSprint(seriesID string) (sprint string, ok bool) {
	m := adjudSeriesSprint.FindStringSubmatch(seriesID)
	if m == nil {
		return "", false
	}
	return m[1], true
}

// adjudNamesSprint says whether text carries `S<sprint>` or `s<sprint>` with no digit after it: sprint 40
// is not named by S401.
func adjudNamesSprint(text, sprint string) bool {
	if sprint == "" {
		return false
	}
	for _, lead := range []string{"S", "s"} {
		rest := text
		for {
			i := strings.Index(rest, lead+sprint)
			if i < 0 {
				break
			}
			after := rest[i+1+len(sprint):]
			if after == "" || after[0] < '0' || after[0] > '9' {
				return true
			}
			rest = rest[i+1:]
		}
	}
	return false
}

// AdjudWaiverCovers says whether one waiver row covers a FAIL_WAIVED verdict of checkID in catalog. found
// is whether the verdict's waiver id named the row at all. The row covers when its header key names the
// verdict's sprint and the entry is OVERRIDDEN, or is SUPPRESSED naming this check in this catalog. A row
// with no catalog is a core row; the verdict's catalog is compared as written. Whether the row's operator
// citation was verified is the caller's to settle before it passes the row.
func AdjudWaiverCovers(w SuppressWaiverRow, found bool, waiverID, sprint string, sprintOK bool, catalog, checkID string) bool {
	if !found || !sprintOK || !adjudNamesSprint(waiverID, sprint) {
		return false
	}
	switch w.Status {
	case "OVERRIDDEN":
		return true
	case "SUPPRESSED":
		rowCatalog := w.Catalog
		if rowCatalog == "" {
			rowCatalog = "core"
		}
		return rowCatalog == catalog && w.Check == checkID
	}
	return false
}

// AdjudWaiverFind is the row a waiver id names: the first whose key, stripped, equals the id, stripped.
func AdjudWaiverFind(waivers []SuppressWaiverRow, waiverID string) (SuppressWaiverRow, bool) {
	id := AdjudWaiverKey(waiverID)
	for _, w := range waivers {
		if AdjudWaiverKey(w.Key) == id {
			return w, true
		}
	}
	return SuppressWaiverRow{}, false
}
