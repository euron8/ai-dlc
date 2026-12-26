package state

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// sessionStaleDays is how many days old the last passed gate may be.
const sessionStaleDays = 7

// sessionStranded is the step a closed sprint must not be resumed in.
const sessionStranded = "deploy-validate.md"

// sessionNeeded is the sections a snapshot must carry, by the opening words of their headings. The table of
// teammates in flight is not among them: it is made again on resume.
var sessionNeeded = []string{record.SnapshotSectionPosition, record.SnapshotSectionSprint, record.SnapshotSectionActivity,
	record.SnapshotSectionOpenItems, record.SnapshotSectionLocked, record.SnapshotSectionReminders}

var sessionHeadingRE = regexp.MustCompile("^#{1,6}[ \t\n\v\f\r]+[*`]*")

// sessionMissing is the needed sections that no line of the snapshot opens: a heading of any level, in any
// letter case, bold or not.
func sessionMissing(lines []string) []string {
	have := map[string]bool{}
	for _, l := range lines {
		at := sessionHeadingRE.FindStringIndex(l)
		if at == nil {
			continue
		}
		for _, s := range sessionNeeded {
			if rest := l[at[1]:]; len(rest) >= len(s) && base.EqualFoldASCII(rest[:len(s)], s) {
				have[s] = true
			}
		}
	}
	var out []string
	for _, s := range sessionNeeded {
		if !have[s] {
			out = append(out, s)
		}
	}
	return out
}

const sessionGateKey = "last_gate_passed"

var sessionDateRE = regexp.MustCompile(`[0-9]{4}-[0-9]{2}-[0-9]{2}`)

// sessionGateDate is the date on the first line that names the last passed gate, "" with none.
func sessionGateDate(lines []string) string {
	for _, l := range lines {
		if strings.Contains(base.LowerASCII(l), sessionGateKey) {
			return sessionDateRE.FindString(l)
		}
	}
	return ""
}

// sessionClosed says whether a status reads as done: its comment is cut off, and every quote and every
// space of either locale is taken out.
func sessionClosed(status string) bool {
	status, _, _ = strings.Cut(status, "#")
	return strings.Map(func(r rune) rune {
		if r == '"' || r == '\'' || base.IsSpaceEither(r) {
			return -1
		}
		return r
	}, status) == "done"
}

// sessionStatusLine is what stands behind the first "status:" that begins a line of a status file.
func sessionStatusLine(raw string) string {
	for _, l := range strings.Split(raw, "\n") {
		if v, is := strings.CutPrefix(l, "status:"); is {
			return v
		}
	}
	return ""
}

// sessionDate reads YYYY-MM-DD. A day past the end of its month runs on into the next one, as the system's
// own date command reads it.
func sessionDate(s string) (time.Time, bool) {
	if s == "" || sessionDateRE.FindString(s) != s {
		return time.Time{}, false
	}
	y, _ := strconv.Atoi(s[:4])
	m, _ := strconv.Atoi(s[5:7])
	d, _ := strconv.Atoi(s[8:])
	if m < 1 || m > 12 || d < 1 || d > 31 {
		return time.Time{}, false
	}
	return time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC), true
}

// sessionBudgetLines is the first four lines of what a rule said, its findings first, on one line. A line
// that only says something was skipped does not count.
func sessionBudgetLines(findings []base.Finding, printed string) string {
	var lines []string
	for _, f := range findings {
		lines = append(lines, base.FindingLine(f))
	}
	for _, l := range strings.Split(printed, "\n") {
		if base.TrimSpaceC(l) != "" && !strings.Contains(l, "SKIP") {
			lines = append(lines, l)
		}
	}
	if len(lines) > 4 {
		lines = lines[:4]
	}
	return strings.Join(lines, " ")
}
