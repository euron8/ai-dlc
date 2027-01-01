package derive

import (
	"fmt"
	"slices"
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

// laterReproduces says whether the same command stands at a later line of the file with no failure there.
func laterReproduces(all []Derivation, d Derivation) bool {
	for _, l := range all {
		if l.Line > d.Line && l.Command == d.Command && !failedKind(l.Kind) && l.Kind != KindUnrun {
			return true
		}
	}
	return false
}

// An owedCut is the first command that took all of OwedCommandWait, and where it stands; the zero value: none did.
type owedCut struct {
	file    string // the document that holds the command
	line    int    // its line there
	command string
	copies  []int    // every line of the file that holds the same command, its own with them: while one is left, it is run
	rows    []string // the owed rows that are judged by one of those lines
	judged  bool     // an owed row is judged in the document, and the next two are set
	named   bool     // the document is read only because the record names it: it is no living document
	// A living document that an owed row is judged in, and none of its commands reads an upstream-owned file: without the row the
	// limit there ends nothing.
	elsewhere bool
}

// owedCutOf is the cut among a file's derivations.
func owedCutOf(file string, all []Derivation) owedCut {
	for _, d := range all {
		if d.Limit {
			return owedCutAt(file, d.Line, d.Command, all)
		}
	}
	return owedCut{}
}

// owedCutAt is the cut at a line of a file, with every line there that holds the same command.
func owedCutAt(file string, line int, command string, all []Derivation) owedCut {
	c := owedCut{file: file, line: line, command: command}
	for _, d := range all {
		if d.Command == command {
			c.copies = append(c.copies, d.Line)
		}
	}
	return c
}

func (c *owedCut) hit() bool { return c.file != "" }

// left says whether the cut is why a derivation of the file has no verdict.
func (c *owedCut) left(file string, d Derivation) bool {
	return c.hit() && file == c.file && d.Kind == KindUnrun && d.Line >= c.line
}

// otherUnrun says whether a derivation of the file has no verdict for another reason than the cut.
func (c *owedCut) otherUnrun(file string, all []Derivation) bool {
	return slices.ContainsFunc(all, func(d Derivation) bool { return d.Kind == KindUnrun && !c.left(file, d) })
}

// laterLeft says whether the same command stands at a later line of the file where the cut left it without a verdict.
func (c *owedCut) laterLeft(file string, all []Derivation, d Derivation) bool {
	return slices.ContainsFunc(all, func(l Derivation) bool { return l.Line > d.Line && l.Command == d.Command && c.left(file, l) })
}

// row notes an owed row that the line judges, when that line holds the command of the cut.
func (c *owedCut) row(key string, line int) {
	if slices.Contains(c.copies, line) && !slices.Contains(c.rows, key) {
		c.rows = append(c.rows, key)
	}
}

// why is the refusal: the command, the limit, and what clears it. The record's own command is never started, so the block
// in the document is what clears a row's too.
func (c *owedCut) why() string {
	file := base.ShownName(c.file)
	lines := func(all []int) string {
		var out []string
		for _, l := range all {
			out = append(out, strconv.Itoa(l))
		}
		return strings.Join(out, ", ")
	}
	why := fmt.Sprintf("the command at %s:%d did not return within %s, the limit for one command, so what is still owed is unknown and nothing after it was run. It is `$ %s`. ",
		file, c.line, OwedCommandWait, base.ShownName(c.command))
	several := len(c.copies) > 1
	switch {
	case c.file == owedLedger:
		why += "No row appended to this file clears it: every block of the file is run each time, this one too. Make what the command reads small enough that it ends within the limit, then run this again. Where that cannot be done,"
		if several {
			why += fmt.Sprintf(" ask the operator for leave to edit each of the blocks at lines %s, which hold this command: put a command that returns within the limit in each and record the output it prints. While one of them is left, it is run.", lines(c.copies))
		} else {
			why += " ask the operator for leave to edit this one block: put a command that returns within the limit in it and record the output it prints."
		}
	default:
		why += fmt.Sprintf("To clear this, edit %s at line %d: put a command that returns within the limit in that derived block and record the output it prints, or remove the block; then run this again.", file, c.line)
	}
	if several && c.file != owedLedger {
		others := slices.DeleteFunc(slices.Clone(c.copies), func(l int) bool { return l == c.line })
		why += fmt.Sprintf(" The same command also stands at line %s: change or remove every copy, or the next of them is run.", lines(others))
	}
	gone := "the block is"
	if several {
		gone = "every copy is"
	}
	if len(c.rows) > 0 {
		var rows []string
		for _, k := range c.rows {
			rows = append(rows, base.ShownName(k))
		}
		why += fmt.Sprintf(" The owed row %s is judged by that command's block, not by the command in the record. When %s changed or gone the row reads MOVED; a REPOINTED row that names the new block closes it.", strings.Join(rows, ", "), gone)
	}
	if c.named {
		why += fmt.Sprintf(" Where %s may not be edited: it is read only because the record names it, so a REPOINTED row for each owed row that is judged in it, naming a block in another file, clears this too.", file)
	}
	if c.elsewhere {
		why += fmt.Sprintf(" This reading finds no command of %s that reads an ai-dlc core file, so the limit ends it only because an owed row is judged there. A REPOINTED row in the owed-derivations record, not in that document, for each owed row that is judged in it, naming a block in another file, clears this too.", file)
	}
	return why
}

// why is the refusal of a git that did not return. The cure stands first: a gate's table cuts a row's message short.
func (h *owedHung) why() string {
	return fmt.Sprintf("git did not return within %s. Run this again with GIT_DIR unset: put `env -u GIT_DIR` before the command, at a gate before `gate arms`. "+
		"Git was asked in %s whose repository GIT_DIR names, and with GIT_DIR unset that is not asked. What is still owed is unknown, and nothing after it was run.", OwedCommandWait, base.ShownName(h.dir))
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
