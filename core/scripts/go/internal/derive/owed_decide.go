package derive

import (
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// The rules of the owed reader: where a row's derivation is now, and the lines the reader prints. Prose
// branches on the columns of those lines, so their text is fixed.

// maxRepoints bounds a chain of re-points.
const maxRepoints = 20

// splitKey is a key's file and line.
func splitKey(key string) (file string, line int) {
	i := strings.LastIndexByte(key, ':')
	if i < 0 {
		return key, 0
	}
	line, _ = strconv.Atoi(key[i+1:])
	return key[:i], line
}

// repointTarget follows a row's chain of re-points to the derivation that is judged: at each step the
// LATEST re-point naming the key. A key already visited ends the walk (the same key, a command fixed in
// place, or a cycle). ok is false when the chain runs past the bound without ending.
func repointTarget(key, command string, repoints []record.OwedRow) (tkey, tcmd string, hops int, ok bool) {
	tkey, tcmd = key, command
	seen := map[string]bool{key: true}
	for {
		var next *record.OwedRow
		for i := range repoints {
			if repoints[i].Key == tkey {
				next = &repoints[i]
			}
		}
		if next == nil {
			return tkey, tcmd, hops, true
		}
		if hops++; hops > maxRepoints {
			return "", "", hops, false
		}
		tkey, tcmd = next.NewKey, next.Command
		if seen[tkey] {
			return tkey, tcmd, hops, true
		}
		seen[tkey] = true
	}
}

// locate places a row's derivation by content, not by line number: lines are where its file carries the
// recorded command as a command the check judges. None: it moved. One: there. Several: the recorded line
// breaks the tie, and with none of them at the recorded line the row cannot be placed (ok false).
func locate(lines []int, recordedLine int) (line int, found, ok bool) {
	switch len(lines) {
	case 0:
		return 0, false, true
	case 1:
		return lines[0], true, true
	}
	for _, l := range lines {
		if l == recordedLine {
			return l, true, true
		}
	}
	return 0, false, false
}

func failedKind(kind string) bool {
	return kind == KindStale || kind == KindRefused || kind == KindReadsStdin
}

// livingReason is the reason column of a living document's broken derivation.
func livingReason(kind string) string {
	switch kind {
	case KindStale:
		return "LIVING-STALE"
	case KindRefused:
		return "LIVING-ALLOWLIST"
	case KindReadsStdin:
		return "LIVING-READS-STDIN"
	}
	return "LIVING-UNRUN"
}

func unmeasuredAbsent(rel string) string {
	return "UNMEASURED: no owed-derivations record at " + base.ShownName(rel) + "; no reconcile has recorded what it owes, so no OPEN line is not a measurement of nothing owed."
}

func unmeasuredEmpty(rel string) string {
	return "UNMEASURED: owed-derivations record at " + base.ShownName(rel) + " is present with 0 OWED rows; nothing was recorded as owed, so no OPEN line is not a measurement that a derivation was re-run and reproduced."
}

func infoLine(scope string, r record.OwedRow) string {
	tail := fmt.Sprintf(" ($ %s; %s; %s)", base.ShownLine(r.Command), base.ShownLine(r.Range), base.ShownLine(r.Log))
	if scope == ScopeHistory {
		return "INFO\thistory\t" + base.ShownName(r.Key) + " is in a history file (an archive, or an ai-dlc rotation output): unrepaired debt that is no longer enforced, NOT closed" + tail
	}
	return "INFO\tpast-sprint\t" + base.ShownName(r.Key) + " recorded in a sprint that has since finished: unrepaired debt that is no longer enforced, NOT closed" + tail
}

func openLine(key, reason, command, rng, log string) string {
	return strings.Join([]string{"OPEN", base.ShownName(key), reason, "$ " + base.ShownLine(command), base.ShownLine(rng), base.ShownLine(log)}, "\t")
}

// summaryLine is the one count line of a summary.
func summaryLine(lines []string, exit int, file string) string {
	open, past, hist, um := 0, 0, 0, 0
	for _, l := range lines {
		switch {
		case strings.HasPrefix(l, "OPEN\t"):
			open++
		case strings.HasPrefix(l, "INFO\tpast-sprint\t"):
			past++
		case strings.HasPrefix(l, "INFO\thistory\t"):
			hist++
		case strings.HasPrefix(l, "UNMEASURED:"):
			um = 1
		}
	}
	return fmt.Sprintf("owed-derivations: OPEN %d, INFO past-sprint %d, INFO history %d, UNMEASURED %d, exit %d, full output %s", open, past, hist, um, exit, base.ShownName(file))
}
