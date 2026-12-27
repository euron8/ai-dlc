package update

import (
	"regexp"
	"strings"

	"ai-dlc/internal/base"
)

// The ledger's close grammar. Each archive rule is its close rule with the bold mark made necessary, so a line
// that archives an entry also closes it.
const (
	grammarWords = `(ADOPTED UPSTREAM|WITHDRAWN|CLOSED AS REJECTED)`
	grammarStart = `^[ \t]*(<br[ \t]*/?[ \t]*>)?[ \t]*`
	grammarBold  = "\\*\\*[^`]*"
	grammarKept  = `(original text, retained for the record)`
)

var (
	grammarBodyClose    = regexp.MustCompile(grammarStart + `(` + grammarBold + `)?` + grammarWords)
	grammarBodyArchive  = regexp.MustCompile(grammarStart + grammarBold + grammarWords)
	grammarEntryClose   = regexp.MustCompile(grammarWords)
	grammarEntryArchive = regexp.MustCompile(grammarBold + grammarWords)
)

// GrammarBodyCloses says whether a line of an entry's body closes the entry.
func GrammarBodyCloses(line string) bool { return grammarBodyClose.MatchString(sectSeen(line)) }

// GrammarEntryCloses says whether an entry's own first line closes it.
func GrammarEntryCloses(line string) bool {
	line = sectSeen(line)
	return grammarEntryClose.MatchString(line) || strings.Contains(line, grammarKept)
}

// GrammarBodyArchives says whether a line of an entry's body lets the entry be archived.
func GrammarBodyArchives(line string) bool { return grammarBodyArchive.MatchString(sectSeen(line)) }

// GrammarEntryArchives says whether an entry's own first line lets it be archived.
func GrammarEntryArchives(line string) bool {
	line = sectSeen(line)
	return grammarEntryArchive.MatchString(line) || strings.Contains(line, grammarKept)
}

// GrammarTitle joins a bold title that runs over several lines.
type GrammarTitle struct {
	open   bool
	joined string
}

// Arm starts at an entry's own first line. A line whose bold spans are all closed starts nothing.
func (t *GrammarTitle) Arm(entryLine string) {
	*t = GrammarTitle{}
	if line := sectSeen(entryLine); strings.Count(line, "**")%2 == 1 {
		*t = GrammarTitle{open: true, joined: line}
	}
}

// Next takes the following line; ok when that line ends the title, which is then joined. A blank line gives the
// title up.
func (t *GrammarTitle) Next(line string) (joined string, ok bool) {
	if !t.open {
		return "", false
	}
	line = sectSeen(line)
	rest := strings.TrimLeft(line, base.Blanks)
	if rest == "" {
		*t = GrammarTitle{}
		return "", false
	}
	if rest != line {
		rest = " " + rest
	}
	t.joined += rest
	if strings.Count(rest, "**")%2 == 0 {
		return "", false
	}
	joined = t.joined
	*t = GrammarTitle{}
	return joined, true
}
