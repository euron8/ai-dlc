package gate

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/record"
)

// closeStepName is a step file's name without its ending.
func closeStepName(step string) string { return strings.TrimSuffix(step, ".md") }

// closeEntryStem is the name of the project's own entry that defines a check, without directory and ending.
func closeEntryStem(entry string) string {
	name := entry[strings.LastIndexByte(entry, '/')+1:]
	if i := strings.LastIndexByte(name, '.'); i > 0 {
		name = name[:i]
	}
	return name
}

// closeSpanSizes is how many characters each check of the gate's step file has: from its CHECK_LOADED line up to
// the next one's, without the line end between them.
func closeSpanSizes(text string) map[string]int {
	sizes := map[string]int{}
	id, size := "", 0
	put := func() {
		if id != "" {
			sizes[id] = size - 1
		}
	}
	for _, l := range strings.Split(text, "\n") {
		rest, a := strings.CutPrefix(l, "<!-- CHECK_LOADED: ")
		name, b := strings.CutSuffix(strings.TrimRight(rest, " \t\r"), " -->")
		if a && b && name != "" && !strings.ContainsAny(name, " \t") {
			put()
			id, size = name, 0
		}
		size += utf8.RuneCountInString(l) + 1
	}
	put()
	return sizes
}

// closeSlice is a text's size in tokens: a quarter of its size, at least 1.
func closeSlice(size int) int { return max(1, size/4) }

// closeMetricsWord is a row's word in the metrics. A waived row is never PASS there.
func closeMetricsWord(result string) string {
	switch result {
	case resPass, resFail:
		return result
	case resSkip:
		return "NA"
	case resWaived, resFailWaived:
		return resFailWaived
	}
	return "DEFERRED"
}

// closeMetrics is the gate's rows for the metrics ledger. The rows of close's own bookkeeping, of the lead's
// restatement (13) and of the failure have none. sizes is each check's text in characters, or its entry in bytes.
func closeMetrics(run record.GateRun, rows []closeRow, titles map[string]string, sizes map[string]int, sha string) (out []record.GatelogMetric) {
	sprint, _ := strconv.Atoi(run.Sprint) // closeRecordWrong refuses one that is no number
	// Only gate 3 judges one story; a bug investigation is of the same type and judges the sprint.
	story := ""
	if run.Gate == GateImplementation3 {
		// A gate opened by hand, or before the run record carried the story, has its one story file's name.
		if story = run.Story; story == "" && len(run.Stories) == 1 {
			story = record.StoryIndexLettered(run.Stories[0][strings.LastIndexByte(run.Stories[0], '/')+1:])
		}
	}
	for _, r := range rows {
		if contains([]string{"12", "13", "14", "15", "failure"}, r.ID) {
			continue
		}
		m := record.GatelogMetric{V: 1, Sprint: sprint, Gate: run.GateType, Phase: closeStepName(run.Step), TS: run.TS, SHA: sha,
			Catalog: "core", Check: r.ID, Title: clip(closeTitle(titles, r.ID), 60), Verdict: closeMetricsWord(r.Result),
			Evidence: record.GatelogEvidence(r.Evidence), TokSlice: closeSlice(sizes[r.ID]), SuppressedBy: r.Covers, Story: story}
		if r.Entry != "" {
			m.Catalog = "extension:" + closeEntryStem(r.Entry)
		}
		if m.Verdict == resFailWaived {
			waiver := r.Waiver
			m.WaiverID = &waiver
		}
		out = append(out, m)
	}
	return out
}

// closeMetricsMissing is the rows the metrics ledger does not hold yet for this gate pass.
func closeMetricsMissing(rows, have []record.GatelogMetric) (out []record.GatelogMetric) {
	type key struct {
		ts, gate, check string
		sprint          int
	}
	at := func(m record.GatelogMetric) key { return key{m.TS, m.Gate, m.Check, m.Sprint} }
	there := map[key]bool{}
	for _, m := range have {
		there[at(m)] = true
	}
	for _, m := range rows {
		if !there[at(m)] {
			out = append(out, m)
		}
	}
	return out
}

func closeTitle(titles map[string]string, id string) string {
	if t := titles[id]; t != "" {
		return t
	}
	return id
}

// closeIsSha says whether git's answer is a commit's whole name.
func closeIsSha(s string) bool {
	return (len(s) == 40 || len(s) == 64) && strings.Trim(s, "0123456789abcdef") == ""
}
