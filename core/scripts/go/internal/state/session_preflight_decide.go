package state

import (
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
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

// sessionDone says whether a sprint status file records its sprint as done. Either of two readings is enough: status, the
// one package record's reader gives, or the first "status:" line of the bytes. The second is asked beside it because it
// can only stop more: it takes a done that record does not, such as one with a space in the word.
func sessionDone(status, raw string) bool {
	return sessionClosed(status) || sessionClosed(sessionStatusLine(raw))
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

// sessionBudgetLines is what a refusal of the budget rule says, on one line: its findings and what it prints from its
// first FAIL on with the rows below, four at most, and the remedy of that first FAIL, a paragraph it sets six blanks
// in. Of the remedies for an artifact over its budget the one for the snapshot begins with trim. A misfiled row begins a
// warning, whose remedy is not the refusal's.
func sessionBudgetLines(findings []base.Finding, printed string) string {
	var lines, remedy []string
	for _, f := range findings {
		lines = append(lines, base.FindingLine(f))
	}
	if at := strings.Index("\n"+printed, "\nFAIL"); at >= 0 {
		printed = printed[at:]
	}
	fails, reading := 0, false
	for _, l := range strings.Split(printed, "\n") {
		text := base.TrimSpaceC(l)
		switch {
		case text == "":
			reading = false
		case strings.HasPrefix(l, "SKIP"):
		case strings.HasPrefix(l, "      misfiled  "):
			fails, reading = 2, false
		case !strings.HasPrefix(l, "      "):
			reading = false
			if strings.HasPrefix(l, "FAIL") {
				fails++
			}
			lines = append(lines, text)
		case reading || fails < 2 && len(remedy) == 0 && (strings.HasPrefix(text, "Remedy") || strings.HasPrefix(text, "trim ")):
			reading = true
			remedy = append(remedy, text)
		}
	}
	return strings.Join(append(lines[:min(len(lines), 4)], remedy...), " ")
}

// sessionUnjudged is what the budget rule printed of the in-flight rows it could not judge, count of them, when it
// passed; none when it judged every row.
func sessionUnjudged(count, printed string) []string {
	if count == "" || count == "0" {
		return nil
	}
	var lines []string
	for _, l := range strings.Split(printed, "\n") {
		if strings.HasPrefix(l, "SKIP") || strings.HasPrefix(l, "UNJUDGED") {
			lines = append(lines, l)
		}
	}
	if len(lines) == 0 {
		lines = []string{count + " in-flight row(s) were not judged"}
	}
	return lines
}
