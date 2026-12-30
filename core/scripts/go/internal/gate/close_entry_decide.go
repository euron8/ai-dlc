package gate

import (
	"fmt"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

// closeEntryFacts is what a gate-log entry is made from.
type closeEntryFacts struct {
	Run     record.GateRun
	Rows    []closeRow
	Titles  map[string]string
	Stories []record.GatelogStory
	Snap    record.SnapshotDoc // as it stands once the gate is recorded in it
	Budget  string             // what the budget rule said of it
	Later   bool               // it stood at a later gate already, so this one was not written into it
}

var (
	closeWordRE     = regexp.MustCompile(`\A[A-Za-z0-9_.-]+\z`)
	closeDigitsRE   = regexp.MustCompile(`[0-9]+`)
	closeReminderRE = regexp.MustCompile(`\A- ([a-z_][a-z0-9_]*(?:\[\])?): ([A-Za-z0-9_ ,.\[\]-]{0,200})\z`)
)

// closeWord is a value's first word, "unknown" when that is no plain word. The lines above an entry's table are
// read for times and for keys, so nothing else may stand there.
func closeWord(s string) string {
	word, _, _ := strings.Cut(strings.ReplaceAll(trimBlanks(s), "\t", " "), " ")
	if !closeWordRE.MatchString(word) {
		return "unknown"
	}
	return word
}

// closeReminderFields is the project's own fields of the snapshot's reminders section: every plain "- key: value"
// but the sensor's five and the entry's own keys.
func closeReminderFields(snap record.SnapshotDoc) (out []string) {
	taken := []string{"context_reminders_sent", "last_yellow_fire_tokens", "last_yellow_fire_turns", "last_red_fire_tokens", "last_red_fire_turns",
		"nonce", "validation_intensity", "steering_violations", "hard_block_fail", "story_status"}
	span, n := snap.Section(record.SnapshotSectionReminders)
	if n == 0 {
		return nil
	}
	for _, l := range snap.Lines[span.Line+1 : span.End] {
		if m := closeReminderRE.FindStringSubmatch(strings.TrimRight(l, " \t\r")); m != nil && !contains(taken, m[1]) {
			out = append(out, m[1]+": "+m[2])
		}
	}
	return out
}

// closeSteering is the count of steering violations row 25 found, SKIP when it gave none.
func closeSteering(rows []closeRow) string {
	for _, r := range rows {
		if n := closeDigitsRE.FindString(r.Message); r.ID == "25" && r.Result == resPass && n != "" {
			return n
		}
	}
	return resSkip
}

// closeEntry is the gate log's entry of this gate pass. The snapshot check's row stands after a blank line, where
// its readers look for it.
func closeEntry(f closeEntryFacts) string {
	run := f.Run
	intensity, _ := record.SnapshotKey(f.Snap, record.SnapshotSectionSprint, "validation_intensity")
	failed := false
	for _, r := range f.Rows {
		failed = failed || r.Result == resFail
	}
	lines := []string{
		fmt.Sprintf("## Gate Log: Sprint %s — %s gate (%s)", run.Sprint, run.Gate, closeStepName(run.Step)), "",
		"Timestamp: " + run.TS,
		"Gate: " + run.Gate + " | nonce: " + run.Nonce,
		"validation_intensity: " + closeWord(intensity),
		"steering_violations: " + closeSteering(f.Rows),
		fmt.Sprintf("hard_block_fail: %t", failed),
	}
	lines = append(lines, closeReminderFields(f.Snap)...)
	if len(f.Stories) == 0 {
		lines = append(lines, "story_status: none")
	} else {
		lines = append(lines, "story_status:")
	}
	for _, s := range f.Stories {
		lines = append(lines, "  "+strings.ReplaceAll(oneLine(s.Story), ":", "-")+": "+closeWord(s.State))
	}
	lines = append(lines, "", "| Check | Result | Evidence |", "|---|---|---|")
	last := ""
	for _, r := range f.Rows {
		if line := closeTableRow(r, f); r.ID == "14" {
			last = line
		} else {
			lines = append(lines, line)
		}
	}
	return strings.Join(append(lines, "", last), "\n") + "\n"
}

// closeLastRowRE is the snapshot check's row, whole: its three cells, and the bar that ends it. No cell holds a bar.
var closeLastRowRE = regexp.MustCompile(`\A\|[ \t]*(?:\[core\][ \t]*)?14[ \t]*(?:(?:—|-)[^|]*)?\|[^|]*\|[^|]*\|[ \t\r]*\z`)

// closeLogged says whether the log has an entry of this nonce, and what is wrong with it: it lacks its end, for the
// snapshot check's row is the last line an entry has; or the words that an entry is known by stand in the log and
// not in the heading of an entry, where the writer of the log would take them for one.
func closeLogged(log []byte, nonce string) (logged bool, wrong string) {
	sections := record.GatelogSections(log)
	for _, s := range sections {
		if !s.Entry || s.Nonce != nonce {
			continue
		}
		whole := false
		for _, l := range s.Lines {
			whole = whole || closeLastRowRE.MatchString(l)
		}
		if !whole {
			return true, fmt.Sprintf("the entry of %s at line %d was cut short: remove it, from its heading on", nonce, s.Line)
		}
		logged = true
	}
	if logged || !record.GatelogHasNonce(log, nonce) {
		return logged, ""
	}
	before, _, _ := strings.Cut(string(log), "nonce: "+nonce)
	return false, fmt.Sprintf("line %d holds the words \"nonce: %s\" and is no heading of that gate's entry, so the entry would not be written: change those words",
		strings.Count(before, "\n")+1, nonce)
}

// closePassedSince says whether the snapshot's position is that of a gate opened after this one, and not in the
// future. A second write would set the position back.
func closePassedSince(snap record.SnapshotDoc, ts, now string) bool {
	passed, _ := record.SnapshotKey(snap, record.SnapshotSectionPosition, "last_gate_passed")
	m := closePassedRE.FindStringSubmatch(passed)
	return m != nil && m[1] > ts && m[1] <= now
}

var closePassedRE = regexp.MustCompile(`\(([0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z)\)\z`)

// closeTableRow is a row's line in the entry's table.
func closeTableRow(r closeRow, f closeEntryFacts) string {
	label := "[core] " + r.ID + " — " + closeTitle(f.Titles, r.ID)
	if r.Entry != "" {
		label = "[ext:" + closeEntryStem(r.Entry) + "] " + r.ID
	}
	result, text := r.Result, ""
	switch {
	case r.ID == "12":
		text = "this entry, nonce " + f.Run.Nonce
	case r.ID == "14":
		text = "snapshot updated through " + record.SnapshotUpdateVerb
		if f.Later {
			text = "the snapshot stood at a later gate and was left as it is"
		}
		text += "; " + ruleBudget + " --only " + record.SnapshotName + ": " + f.Budget
	case r.ID == "15":
		text = "the evidence rule passed on this entry before it was appended"
	case r.ID == "26":
		text = checks.AdjudVerb + " verdict " + f.Run.GateType + " " + f.Run.Nonce + record.AdjudVerdictSuffix + ": exit 0"
	case r.Kind == KindLead && r.Result == resPending:
		result, text = resSkip, "no Gate Failure was recorded at this nonce"
	case r.Kind == KindLead:
		text = closeNoted("recorded by the lead at this nonce", r.Note)
	default:
		text = r.Evidence + " " + r.Message
		if r.Examined != "-" {
			text += " examined=" + r.Examined
		}
	}
	return "| " + closeCell(label) + " | " + closeResultCell(result, text) + " | " + closeCell(text) + " |"
}

// closeResultCell is a result as the log spells it, a skipped row's reason in brackets beside it.
func closeResultCell(result, text string) string {
	word := map[string]string{resPass: "PASSED", resFail: "FAILED", resSkip: "SKIPPED"}[result]
	if word == "" {
		return closeCell(result)
	}
	if reason, ok := strings.CutPrefix(text, "reason="); ok && result == resSkip {
		reason, _, _ = strings.Cut(reason, " ")
		word += " (" + closeCell(reason) + ")"
	}
	return word
}

// closeCell is a text as one cell of the table: one line, and no bar.
func closeCell(s string) string {
	return trimBlanks(strings.ReplaceAll(oneLine(strings.ToValidUTF8(s, "?")), "|", "/"))
}
