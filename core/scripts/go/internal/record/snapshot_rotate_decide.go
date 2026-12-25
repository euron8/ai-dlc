package record

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// snapshotRotateKeep is how many entries stay in the history when the caller names no number.
const snapshotRotateKeep = 10

const snapshotRotateUsage = "[<history>] [--apply] [--absorb <snapshot>] [--archive <path>] [--keep-entries <n>]"

// snapshotRotateArgs is a parsed command line. History and Archive are "" when not given.
type snapshotRotateArgs struct {
	History, Archive, Absorb string
	Apply                    bool
	Keep                     int
}

// snapshotRotateParse reads the arguments; a non-empty bad says what is wrong with them.
func snapshotRotateParse(args []string) (a snapshotRotateArgs, bad string) {
	a.Keep = snapshotRotateKeep
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--apply":
			a.Apply = true
		case "--archive", "--absorb", "--keep-entries":
			if i+1 >= len(args) || args[i+1] == "" {
				return a, arg + " needs a value"
			}
			i++
			v := args[i]
			if strings.HasPrefix(v, "--") {
				return a, fmt.Sprintf("%s needs a value, got the option '%s'", arg, v)
			}
			switch arg {
			case "--archive":
				a.Archive = v
			case "--absorb":
				a.Absorb = v
			default:
				n, err := strconv.Atoi(v)
				if err != nil || n < 1 || strings.Trim(v, "0123456789") != "" {
					return a, fmt.Sprintf("--keep-entries must be a positive integer, got '%s'", v)
				}
				a.Keep = n
			}
		default:
			if arg == "" || strings.HasPrefix(arg, "-") || a.History != "" {
				return a, fmt.Sprintf("unknown argument '%s'", arg)
			}
			a.History = arg
		}
	}
	return a, ""
}

// snapshotRotateSameFile returns the names of two of the files that are one file, or "" and "". Each path is
// given with every link resolved. Letter case is not told apart: on a disk that folds case two spellings are
// one file, and refusing two real files that differ only in case loses nothing.
func snapshotRotateSameFile(history, archive, absorb string) (one, other string) {
	switch {
	case strings.EqualFold(archive, history):
		return "--archive", "the history"
	case absorb != "" && strings.EqualFold(absorb, archive):
		return "--absorb", "the archive"
	case absorb != "" && strings.EqualFold(absorb, history):
		return "--absorb", "the history"
	}
	return "", ""
}

// snapshotRotateCut is what one rotation of a history does. Refuse is why it cannot be cut; otherwise Moved goes to
// the archive (empty: nothing to rotate) and Kept stays.
type snapshotRotateCut struct {
	Refuse       string
	Kept, Moved  []byte
	Entries      int // headings a cut may fall on
	MovedEntries int
	Preamble     int // lines before the first heading
}

// snapshotRotateCutHistory cuts a history at the keep-th last heading that is not one of the snapshot's seven
// sections. The text before the first heading stays. It slices bytes, so no line can be lost or changed.
func snapshotRotateCutHistory(history []byte, keep int) snapshotRotateCut {
	first := -1    // offset of the first heading of any kind
	var cuts []int // offsets of the headings a cut may fall on
	unheaded := 0  // move markers that are not headings
	for at := 0; at < len(history); {
		end := len(history)
		if i := bytes.IndexByte(history[at:], '\n'); i >= 0 {
			end = at + i + 1
		}
		line := string(history[at:end])
		if strings.HasPrefix(line, "## ") {
			if first < 0 {
				first = at
			}
			if !snapshotRotateIsSection(line) {
				cuts = append(cuts, at)
			}
		} else if strings.HasPrefix(strings.TrimLeftFunc(line, base.IsSpaceEither), "[MOVED") {
			unheaded++
		}
		at = end
	}
	c := snapshotRotateCut{Kept: history, Entries: len(cuts)}
	if len(history) == 0 {
		return c
	}
	if first < 0 {
		c.Refuse = fmt.Sprintf("has %d lines and not one '## ' heading, so there is no cut point. This is not 'nothing to rotate'. "+
			"Head each moved block '## [MOVED <timestamp> from <source> — <trigger>]'", len(splitLines(history)))
		return c
	}
	c.Preamble = snapshotRotateLines(history[:first])
	if len(cuts) == 0 {
		c.Refuse = "has no '## ' heading but the snapshot's own section names, and a cut there would tear an archived snapshot. " +
			"This is not 'nothing to rotate'. Head each moved block '## [MOVED <timestamp> from <source> — <trigger>]'"
		return c
	}
	if len(cuts) <= keep {
		if unheaded > 0 {
			c.Refuse = fmt.Sprintf("is at its cut floor (%d entr(ies), keeping %d) and carries %d move marker(s) that are not '## ' headings, "+
				"so those blocks can never be cut apart and this file cannot be bounded. "+
				"Head each moved block '## [MOVED <timestamp> from <source> — <trigger>]'", len(cuts), keep, unheaded)
		}
		return c
	}
	cut := cuts[len(cuts)-keep]
	c.MovedEntries = len(cuts) - keep
	c.Moved = history[first:cut]
	c.Kept = append(append([]byte{}, history[:first]...), history[cut:]...)
	return c
}

// snapshotRotateIsSection says whether a heading line is one of the snapshot's seven sections.
func snapshotRotateIsSection(line string) bool {
	name := strings.TrimRightFunc(strings.TrimPrefix(line, "## "), base.IsSpaceEither)
	for _, s := range SnapshotSections() {
		if name == s {
			return true
		}
	}
	return false
}

// snapshotRotateLines counts newlines, as the archive's block comments do.
func snapshotRotateLines(b []byte) int { return bytes.Count(b, []byte("\n")) }

// snapshotRotateArchiveHeading opens a new archive.
const snapshotRotateArchiveHeading = "# Pipeline snapshot — archive\n" +
	"\n" +
	"Superseded snapshot narrative, rotated out of `pipeline-snapshot-history.md` by\n" +
	"`scripts/ai-dlc/rotate-snapshot-archive" + ".s" + "h`, plus whole snapshots absorbed at a\n" +
	"fresh start. ONE file, appended forever, never rewritten.\n" +
	"\n" +
	"This is provenance, and it is load-bearing: Check 35\n" +
	"(`validate-snapshot-conservation" + ".s" + "h`) reads every tracked markdown file in the\n" +
	"working tree to decide whether content evicted from the snapshot still exists.\n" +
	"Lines in here are the evidence that a trim was a MOVE and not a deletion. Do not\n" +
	"delete it, do not gitignore it, and do not hand-edit an entry back into the live\n" +
	"history — the rotator is the only writer.\n" +
	"\n"

// snapshotRotateMovedBlock is the archive block of the cut-off part of a history.
func snapshotRotateMovedBlock(historyPath string, c snapshotRotateCut) []byte {
	head := fmt.Sprintf("\n<!-- rotated from %s: %d lines, %d entries -->\n\n", filepath.Base(historyPath), snapshotRotateLines(c.Moved), c.MovedEntries)
	return append([]byte(head), c.Moved...)
}

// snapshotRotateAbsorbedBlock is the archive block of a whole snapshot.
func snapshotRotateAbsorbedBlock(snapshotPath string, snapshot []byte) []byte {
	head := fmt.Sprintf("\n<!-- absorbed whole snapshot from %s at fresh start: %d lines -->\n\n", filepath.Base(snapshotPath), snapshotRotateLines(snapshot))
	return append([]byte(head), snapshot...)
}
