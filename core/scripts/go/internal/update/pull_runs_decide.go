package update

import (
	"fmt"
	"slices"
	"strings"
)

// Which run directories under `<git dir>/ai-dlc-pull/` belong to this pull, the rows their apply.out and
// finish.out hold, and the NOTE rows a restarted report records.

// pullRunKey is a run's name up to its last "-": the time in "run-<utc>-<pid>[.n]".
func pullRunKey(name string) string {
	if i := strings.LastIndexByte(name, '-'); i >= 0 {
		return name[:i]
	}
	return name
}

// pullRunNames are the run directories' names among names that this pull reads: from the time of the run the
// dirty snapshot names, or every run when from is "". The order is kept.
func pullRunNames(names []string, from string) []string {
	var out []string
	for _, n := range names {
		if strings.HasPrefix(n, "run-") && (from == "" || pullRunKey(n) >= pullRunKey(from)) {
			out = append(out, n)
		}
	}
	return out
}

// pullRowLines are the lines of a run's output that are rows: those whose first tab field is a row's kind.
// Every other line is text the run printed. A row line that does not parse is an error that names its number.
func pullRowLines(text []byte) ([]string, error) {
	if slices.Contains(text, 0) {
		return nil, fmt.Errorf("the file holds a NUL byte")
	}
	if len(text) == 0 {
		return nil, nil
	}
	var out []string
	for i, l := range strings.Split(strings.TrimSuffix(string(text), "\n"), "\n") {
		kind, _, _ := strings.Cut(l, "\t")
		switch kind {
		case ApplyResolved, ApplyWorklist, ApplyDecide, ApplyNote:
		default:
			continue
		}
		if _, ok := ApplyRowParse(l); !ok {
			return nil, fmt.Errorf("line %d is not a row", i+1)
		}
		out = append(out, l)
	}
	return out, nil
}

// pullRowsOf are lines that pullRowLines or a record's parser has taken, as rows.
func pullRowsOf(lines []string) []ApplyRow {
	var out []ApplyRow
	for _, l := range lines {
		r, _ := ApplyRowParse(l)
		out = append(out, r)
	}
	return out
}

// pullNoteSet are the NOTE lines of the runs and of the restarted report, each once, in byte order.
func pullNoteSet(runs, restarted []string) []string {
	var out []string
	for _, l := range slices.Concat(runs, restarted) {
		if kind, _, _ := strings.Cut(l, "\t"); kind == ApplyNote {
			out = append(out, l)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// pullDeliveredWord marks a restarted report's record as the delivered pull's.
const pullDeliveredWord = "delivered"

// pullRestarted is the record of the reports this pull set aside: one NOTE row for each.
type pullRestarted struct {
	Theirs    string
	Delivered bool
	Rows      []ApplyRow
}

func pullRestartedParse(text []byte) (pullRestarted, error) {
	h, lines, err := pullRecordSplit(text, pullRestartedWord)
	if err != nil {
		return pullRestarted{}, err
	}
	marked := len(h.Rest) == 2 && h.Rest[1] == pullDeliveredWord
	if h.Version != "1" || (len(h.Rest) != 1 && !marked) || !pullIsID(h.Rest[0]) {
		return pullRestarted{}, fmt.Errorf("the first line of the %s record is not one this program knows", pullRestartedWord)
	}
	r := pullRestarted{Theirs: h.Rest[0], Delivered: marked}
	for i, l := range lines {
		row, ok := ApplyRowParse(l)
		if back, err := ApplyRowLine(row); !ok || row.Kind != ApplyNote || err != nil || back != l {
			return pullRestarted{}, fmt.Errorf("line %d is not a NOTE row", i+2)
		}
		r.Rows = append(r.Rows, row)
	}
	return r, nil
}

func pullRestartedFormat(r pullRestarted) ([]byte, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "%s 1 %s", pullRestartedWord, r.Theirs)
	if r.Delivered {
		b.WriteString(" " + pullDeliveredWord)
	}
	b.WriteString("\n")
	lines, err := pullRestartedLines(r)
	if err != nil {
		return nil, err
	}
	for _, l := range lines {
		b.WriteString(l + "\n")
	}
	return []byte(b.String()), nil
}

// pullRestartedLines are the record's rows as lines.
func pullRestartedLines(r pullRestarted) ([]string, error) {
	var out []string
	for _, row := range r.Rows {
		l, err := ApplyRowLine(row)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, nil
}
