package hooks

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

// lifeSidecarName is the file that holds what the snapshot does not say at the moment of a compaction.
const lifeSidecarName = "pipeline-snapshot.precompact.md"

// lifeCompactText is what the summarizer is told: the operator's own instructions first, then ours.
func lifeCompactText(custom string) string {
	text := `An AI/DLC pipeline is mid-sprint. The authoritative state lives on disk at
` + record.OutputName + "/" + record.SnapshotName + ` and is re-injected after compaction; do not
attempt to reconstruct it from the conversation. When summarizing, preserve
verbatim rather than paraphrasing:

- Every LOCKED_REQUIREMENTS entry and any Rule 11 user directive, exactly as worded.
- The current step file, the last gate passed, and any in-flight sub-step.
- Open adversarial findings and unresolved escalations, with their identifiers.
- Any decision the user accepted or rejected, and the stated reason.
- Exact error strings, failing test names, and file paths under discussion.

Discard freely: tool output already written to disk, file contents that can be
re-read, and narration of completed steps.`
	if custom == "" {
		return text
	}
	return custom + "\n\n" + text
}

// lifeSidecar is the first part of the file: what the repository and two files say at that moment.
type lifeSidecar struct {
	At, Trigger, Branch, Commit string
	Tree                        string // the status rows, or why there are none
	Sprint, GateLog             string // the sprint file, and the end of the gate log
	HasSprint, HasGateLog       bool
}

func lifeSidecarRender(s lifeSidecar) string {
	if s.Trigger == "" {
		s.Trigger = "unknown"
	}
	fence := func(kind, body string) string {
		if body != "" && !strings.HasSuffix(body, "\n") {
			body += "\n"
		}
		return "```" + kind + "\n" + body + "```\n"
	}
	var b strings.Builder
	b.WriteString("# Pre-Compact Sidecar\n\nMechanical state captured immediately before compaction. Covers the delta since the " +
		"snapshot's\nlast sub-step write. Overwritten on every compaction.\n\n")
	fmt.Fprintf(&b, "- captured_at: %s\n- trigger: %s\n- branch: %s\n- last_commit: %s\n", s.At, lifeOneLine(s.Trigger), s.Branch, s.Commit)
	b.WriteString("\n## Working tree (first 20 entries)\n\n" + fence("", lifeHeadLines(s.Tree, 20)))
	if s.HasSprint {
		b.WriteString("\n## sprint-status.yaml\n\n" + fence("yaml", s.Sprint))
	}
	if s.HasGateLog {
		b.WriteString("\n## gate-log.md (tail, 40 lines)\n\n" + fence("", lifeTailLines(s.GateLog, 40)))
	}
	return b.String()
}

func lifeHeadLines(s string, n int) string {
	lines := strings.SplitAfter(s, "\n")
	return strings.Join(lines[:min(n, len(lines))], "")
}

func lifeTailLines(s string, n int) string {
	lines := strings.SplitAfter(s, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines[max(0, len(lines)-n):], "")
}

// lifeSidecarEntry is a name with the time it was last changed.
type lifeSidecarEntry struct {
	Name string
	At   time.Time
}

// lifeNewest are the two newest of a list in name order; "" where there is none. Of two of one time the first
// name wins.
func lifeNewest(list []lifeSidecarEntry) (first, second string) {
	a, b := -1, -1
	for i, e := range list {
		switch {
		case a < 0 || e.At.After(list[a].At):
			a, b = i, a
		case b < 0 || e.At.After(list[b].At):
			b = i
		}
	}
	if a >= 0 {
		first = list[a].Name
	}
	if b >= 0 {
		second = list[b].Name
	}
	return first, second
}

// lifeRound is the second part of the file: the round in flight and the open escalations.
type lifeRound struct {
	Slot, Dir, Next string // the sprint's directory of rounds, the round read, and the second newest's name
	Of              int    // how many rounds it was chosen from
	Rows            []string
	Beat, BeatText  string // the wait command that names the round, and its text
	Beats           int
	BeatsErr        string // why the wait commands were not all looked at
	Pending         string
	Esc             []checks.EscRow
	Counts          checks.EscCounts
	EscErr          string // why there is no listing
}

func lifeRoundRender(r lifeRound) string {
	var b strings.Builder
	next := ""
	if r.Next != "" {
		next = "; next " + base.ShownName(r.Next)
	}
	fmt.Fprintf(&b, "\n## Round state\n\nshard dir %s (newest by mtime of %d under %s/%s)\n", base.ShownName(r.Dir), r.Of, r.Slot, next)
	for _, row := range r.Rows {
		b.WriteString(row + "\n")
	}
	switch {
	case r.BeatsErr != "":
		fmt.Fprintf(&b, "ABSENT beat command: not every directory was read (%s)\n", lifeOneLine(r.BeatsErr))
	case r.Beat == "":
		fmt.Fprintf(&b, "ABSENT join.cmd naming %s/\n", base.ShownName(r.Dir))
	default:
		text := lifeCutBytes(r.BeatText, 4000)
		if !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		fmt.Fprintf(&b, "beat command, from %s (newest by mtime of %d naming the directory):\n%s", base.ShownName(r.Beat), r.Beats, text)
	}
	fmt.Fprintf(&b, "\n## Open escalations (%s)\n\n", r.Pending)
	if r.EscErr != "" {
		fmt.Fprintf(&b, "ABSENT listing of %s (%s)\n", r.Pending, lifeOneLine(r.EscErr))
		return b.String()
	}
	for _, u := range r.Counts.Unacted {
		fmt.Fprintf(&b, "OPEN-UNACTED %s %d\n", u.Status, u.N)
	}
	fmt.Fprintf(&b, "OPEN %d of %d\n", r.Counts.Open, r.Counts.Total)
	for _, row := range lifeEscLines(r.Esc, r.Pending, 30) {
		b.WriteString(row + "\n")
	}
	return b.String()
}

// lifeEscLines lists the open entries: a hard block, then the operator's decisions, then deferrals, then the
// rest, the newest first in each. An entry written inside a text has one row for each time it stands there; its
// last one is kept. Past most, and for entries with no status, one line says how many there are.
func lifeEscLines(rows []checks.EscRow, pending string, most int) []string {
	rank := func(status string) int {
		switch status {
		case "HARD_BLOCK":
			return 1
		case "OPERATOR_DECISION":
			return 2
		case "DEFERRAL_REQUEST":
			return 3
		}
		return 4
	}
	var out []string
	open := 0
	seen := map[string]bool{}
	for r := 1; r <= 4; r++ {
		for i := len(rows) - 1; i >= 0; i-- {
			e := rows[i]
			if e.Class != checks.EscClassOpen || rank(e.Status) != r || e.Inline && seen[e.Header] {
				continue
			}
			if e.Inline {
				seen[e.Header] = true
			}
			if open++; open <= most {
				out = append(out, lifeCutRunes(fmt.Sprintf("L%d-%d %s %s", e.First, e.Last, e.Status, lifeOneLine(e.Header)), 200))
			}
		}
	}
	unclear := 0
	seen = map[string]bool{}
	for _, e := range rows {
		if e.Class == checks.EscClassUnclassified && !(e.Inline && seen[e.Header]) {
			unclear++
			seen[e.Header] = true
		}
	}
	if unclear > 0 {
		out = append(out, fmt.Sprintf("%d entry(ies) with no status, or one outside the vocabulary (read %s)", unclear, pending))
	}
	if open > most {
		out = append(out, fmt.Sprintf("%d more open entries (read %s)", open-most, pending))
	}
	return out
}

// lifeCutBytes is the first n bytes of s, less a character that the cut would split.
func lifeCutBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// lifeCutRunes is the first n characters of s.
func lifeCutRunes(s string, n int) string {
	for i := range s {
		if n == 0 {
			return s[:i]
		}
		n--
	}
	return s
}
