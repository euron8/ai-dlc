package record

import (
	"strings"
	"time"

	"ai-dlc/internal/base"
)

// The kinds of flow-log row the operator checks read back.
const (
	OperKindPause = "USER_PAUSE"
	OperKindUnadj = "ADVERSARIAL_STATE_UNADJUDICABLE"
)

// operUnadjNoPass is the reason given when the convergence rule named none.
const operUnadjNoPass = "no file in the series was a pass"

// OperLogRow is one row of the flow log: its heading's kind and time, and the lines under the heading.
type OperLogRow struct {
	Kind   string    // the heading's last part: USER_PAUSE, ACK_DENIED, ...
	Time   time.Time // the heading's UTC time
	TimeOK bool      // false: the heading's time is not a UTC time to the second
	Lines  []string  // the lines after the heading, whole, up to the next heading
}

// OperLogNewest returns the newest row of one kind in the flow log's bytes. The log only grows, so the newest
// is the last in the file, whatever the times say.
func OperLogNewest(log []byte, kind string) (row OperLogRow, found bool) {
	on := false
	for _, l := range splitLines(log) {
		if strings.HasPrefix(l, "## ") {
			on = false
			if k, at := operLogHeading(l); k == kind {
				on, found = true, true
				row = OperLogRow{Kind: k}
				if handoffTimeRE.MatchString(at) {
					if t, err := time.Parse(time.RFC3339, at); err == nil {
						row.Time, row.TimeOK = t, true
					}
				}
			}
			continue
		}
		if on {
			row.Lines = append(row.Lines, l)
		}
	}
	return row, found
}

// operLogHeading takes a heading apart: what follows its last " -- ", and its first word.
func operLogHeading(l string) (kind, at string) {
	i := strings.LastIndex(l, " -- ")
	if i < 0 {
		return "", ""
	}
	if f := base.FieldsBlank(l); len(f) > 1 {
		at = f[1]
	}
	return base.TrimRightSpaceC(l[i+len(" -- "):]), at
}

// OperOneLine puts text on one line: a line end or a NUL in it becomes a space, so that no value written into
// a row can start a heading or a field of its own.
func OperOneLine(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == 0 {
			return ' '
		}
		return r
	}, s)
}

// OperUnadjLine is the line that names one series the convergence rule could not judge, and why. Two rows
// with the same line say the same thing.
func OperUnadjLine(series, outcome, why string) string {
	if why == "" {
		why = operUnadjNoPass
	}
	return "- Series: " + base.ShownName(series) + " | outcome: " + OperOneLine(outcome) + " | " + OperOneLine(why)
}

// operUnadjSaid: the row holds the line already.
func operUnadjSaid(row OperLogRow, line string) bool {
	for _, l := range row.Lines {
		if l == line {
			return true
		}
	}
	return false
}

// operPauseLater is the later of the flag's time and the newest pause row's.
func operPauseLater(flag time.Time, row OperLogRow, found bool) time.Time {
	if found && row.TimeOK && row.Time.After(flag) {
		return row.Time
	}
	return flag
}

// OperWindowIDs is every decision id on an entry's window lines, open or closed.
func OperWindowIDs(e DecEntry) []string {
	var out []string
	for _, l := range e.Text {
		if decWindowRe.MatchString(l) {
			out = append(out, decIDRe.FindAllString(l, -1)...)
		}
	}
	return out
}
