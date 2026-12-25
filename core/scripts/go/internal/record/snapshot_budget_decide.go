package record

import (
	"strings"
)

// snapshotMeasureTrim is what the conservation rule trims from a line before it measures it.
const snapshotMeasureTrim = " \t\r"

// snapshotLostLines counts the old snapshot's lines of at least SnapshotConservationMinBytes bytes, trimmed
// of space, tab and carriage return, that the candidate no longer holds. With none lost the conservation
// rule is not asked.
func snapshotLostLines(old, cand []string) int {
	have := map[string]bool{}
	for _, l := range cand {
		have[strings.Trim(l, snapshotMeasureTrim)] = true
	}
	n := 0
	for _, l := range old {
		if t := strings.Trim(l, snapshotMeasureTrim); len(t) >= SnapshotConservationMinBytes && !have[t] {
			n++
		}
	}
	return n
}

// snapshotSetKeys are the keys the call's scalar --set operations rewrite.
func snapshotSetKeys(ops []snapshotOp) []string {
	var keys []string
	for _, op := range ops {
		switch op.Name {
		case "set":
			keys = append(keys, op.A)
		case "set-in":
			keys = append(keys, op.B)
		}
	}
	return keys
}

// snapshotSurvivors is what the conservation rule is told survives outside the candidate: the blocks the
// call sends to the history, and the old line of every key a scalar --set rewrote (rewritten, never
// destroyed, so the step-entry write is not refused for it).
func snapshotSurvivors(staged string, old, cand []string, keys []string) []byte {
	var b strings.Builder
	b.WriteString(staged)
	have := map[string]bool{}
	for _, l := range cand {
		have[snapshotTrim(l)] = true
	}
	for _, l := range old {
		t := snapshotTrim(l)
		if have[t] {
			continue
		}
		u := t
		if u != "" && strings.ContainsRune("-*+", rune(u[0])) {
			u = strings.TrimLeft(u[1:], " \t")
		}
		u = strings.TrimLeft(u, "*")
		for _, key := range keys {
			if strings.HasPrefix(u, key) && strings.HasPrefix(strings.TrimLeft(u[len(key):], "*"), ":") {
				b.WriteString(t + "\n")
				break
			}
		}
	}
	return []byte(b.String())
}

// snapshotPayload is what the candidate added: each of its lines counted against that line's occurrences
// in the old file, blank lines left out.
func snapshotPayload(old, cand []string) []string {
	count := map[string]int{}
	for _, l := range old {
		count[l]++
	}
	var out []string
	for _, l := range cand {
		if count[l] > 0 {
			count[l]--
		} else if l != "" {
			out = append(out, l)
		}
	}
	return out
}

// snapshotWarnLines keeps the rule's lines that open with WARN, naming the snapshot where they name the
// candidate file.
func snapshotWarnLines(out []byte, candName, snapName string) []string {
	var keep []string
	for _, l := range splitLines(out) {
		if strings.HasPrefix(l, "WARN ") {
			keep = append(keep, strings.Replace(l, candName, snapName, 1))
		}
	}
	return keep
}

// snapshotBudgetMove is what the budget takes out of a candidate that is over its ceiling.
type snapshotBudgetMove struct {
	Lines   []string // the candidate without the moved entries
	Moved   int      // how many entries moved
	Staged  string   // the block for the history; "" when nothing moved
	Summary []string // one line per moved entry
}

// snapshotBudget moves Recent Activity entries out of a candidate, oldest key first (equal keys: the lower
// in the file first), until its size is at most target bytes or nothing movable is left. An entry is a line
// opening with a dash at the left margin, with its indented lines. Never moved: an entry holding a handoff
// record line, an operator source line, a line this call added (payload), or, when the entry has no stamp
// of its own, a line that reads as the recorded branch. now is the stamp the moved block carries.
func snapshotBudget(cand []string, payload []string, size, target int64, now string) snapshotBudgetMove {
	n := len(cand)
	added := map[string]bool{}
	for _, l := range payload {
		added[l] = true
	}
	inActivity := make([]bool, n)
	ra := false
	for i, l := range cand {
		if snapshotIsHeading(l) {
			ra = strings.HasPrefix(snapshotHeadText(l), SnapshotSectionActivity)
		}
		inActivity[i] = ra
	}
	// below[i]: the key of the nearest stamped entry under line i in its section; "" for none.
	below := make([]string, n)
	under := ""
	for i := n - 1; i >= 0; i-- {
		below[i] = under
		if snapshotIsHeading(cand[i]) {
			under = ""
		} else if k := SnapshotStampKey(cand[i]); k != "" {
			under = k
		}
	}
	type entry struct {
		start, end int
		key        string
		size       int64
	}
	var movable []entry
	for i := 0; i < n; i++ {
		if !inActivity[i] || !strings.HasPrefix(cand[i], "- ") {
			continue
		}
		key := SnapshotStampKey(cand[i])
		unstamped := key == ""
		if unstamped {
			key = below[i]
		}
		end := i
		for j := i + 1; j < n; j++ {
			if snapshotBlank(cand[j]) {
				continue
			}
			if snapshotIndent(cand[j]) == 0 {
				break
			}
			end = j
		}
		pinned := false
		var sz int64
		for j := i; j <= end; j++ {
			sz += int64(len(cand[j])) + 1
			l := cand[j]
			if HandoffRecordLine(l) || strings.Contains(strings.ToLower(l), "operator source:") || added[l] || (unstamped && SnapshotBranchLine(l)) {
				pinned = true
			}
		}
		if !pinned {
			movable = append(movable, entry{i, end, key, sz})
		}
		i = end
	}
	gone := make([]bool, n)
	done := make([]bool, len(movable))
	res := snapshotBudgetMove{}
	for size > target {
		b := -1
		for x := range movable {
			if !done[x] && (b < 0 || movable[x].key <= movable[b].key) {
				b = x
			}
		}
		if b < 0 {
			break
		}
		done[b] = true
		size -= movable[b].size
		res.Moved++
		for j := movable[b].start; j <= movable[b].end; j++ {
			gone[j] = true
		}
	}
	var staged strings.Builder
	if res.Moved > 0 {
		staged.WriteString(snapshotMovedHead(now, SnapshotSectionActivity+" via snapshot-update budget") + "\n\n")
	}
	for i, l := range cand {
		if !gone[i] {
			res.Lines = append(res.Lines, l)
			continue
		}
		staged.WriteString(l + "\n")
		if strings.HasPrefix(l, "- ") {
			head := l
			if len(head) > 80 {
				head = head[:80]
			}
			res.Summary = append(res.Summary, "moved to history (budget): "+SnapshotSectionActivity+": "+head)
		}
	}
	if res.Moved > 0 {
		staged.WriteString("\n")
	}
	res.Staged = staged.String()
	return res
}

// snapshotSize is the size in bytes of lines written as a file.
func snapshotSize(lines []string) int64 {
	var n int64
	for _, l := range lines {
		n += int64(len(l)) + 1
	}
	return n
}

// snapshotBudgetAccepts says whether a budget move settles the write: something moved, and what is left is
// within the ceiling or no larger than the file it replaces.
func snapshotBudgetAccepts(moved int, after, bytesPerToken, ceiling, old int64) bool {
	return moved > 0 && bytesPerToken > 0 && (after/bytesPerToken <= ceiling || after <= old)
}

// snapshotDigits says whether a value is digits only, and what number it is.
func snapshotDigits(s string) (int64, bool) {
	if s == "" || len(s) > 15 {
		return 0, false
	}
	var n int64
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int64(c-'0')
	}
	return n, true
}
