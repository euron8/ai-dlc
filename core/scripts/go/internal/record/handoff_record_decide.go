package record

import (
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// handoffRecordWords are the two words that open a handoff record line in the snapshot, each letter in either case.
const handoffRecordWords = "[Hh][Aa][Nn][Dd][Oo][Ff][Ff]" + " " + "[Pp][Oo][Ii][Nn][Tt]"

// HandoffRecordPattern is the one grammar of a handoff record line: the record opens its own line, as a
// heading, a bold lead-in, a list item or bare, in any letter case. A mention inside prose is not a record.
// The stamp writer, the pending question and the snapshot's own writer all select record lines with it.
// Its spaces are those of either locale, so a record line is one whichever locale wrote or reads it.
const HandoffRecordPattern = `^` + base.SpaceEitherClass + `*(-` + base.SpaceEitherClass + `+)?(#{1,6}` + base.SpaceEitherClass + `*)?(\*\*)?` + handoffRecordWords

var handoffRecordRE = regexp.MustCompile(HandoffRecordPattern)

// HandoffRecordLine says whether one line (without its newline) is a handoff record line.
func HandoffRecordLine(line string) bool { return handoffRecordRE.MatchString(line) }

// HandoffRecordLines returns every record line of a snapshot, verbatim and in file order; nil for none.
func HandoffRecordLines(snapshot []byte) []string {
	var out []string
	for _, l := range splitLines(snapshot) {
		if HandoffRecordLine(l) {
			out = append(out, l)
		}
	}
	return out
}

// splitLines cuts bytes into lines at each newline. A last line with no newline is a line; the empty text
// after a final newline is not.
func splitLines(b []byte) []string {
	if len(b) == 0 {
		return nil
	}
	s := string(b)
	s = strings.TrimSuffix(s, "\n")
	return strings.Split(s, "\n")
}
