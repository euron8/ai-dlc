package base

import (
	"fmt"
	"strings"
)

// The two programs a message tells a reader to run, each as it is typed at the root of an installed project.
const (
	ProgramPath       = "scripts/ai-dlc/go/ai-dlc"
	UpdateProgramPath = "scripts/ai-dlc/go/ai-dlc-update"
)

// Command is the whole line that runs a verb of the pipeline program from a project's root. The verb is
// written as it is, all its words in one string, and the words behind it as given: the caller quotes one that
// a shell would cut.
func Command(verb string, words ...string) string {
	return commandLine(ProgramPath, verb, words)
}

// EngineCommand is Command for a reader that may stand in another tree: the program is the one of engine, a
// scripts/ai-dlc directory named by its whole path, written as a shell reads it back.
func EngineCommand(engine, verb string, words ...string) string {
	return commandLine(ShellWord(engine)+"/go/ai-dlc", verb, words)
}

// UpdateCommand is Command for a verb of the update program.
func UpdateCommand(verb string, words ...string) string {
	return commandLine(UpdateProgramPath, verb, words)
}

func commandLine(program, verb string, words []string) string {
	out := program + " " + verb
	for _, w := range words {
		out += " " + w
	}
	return out
}

// ShellControlWord is a text written as bash's $'...': on one line, with no control character in it, and read back by bash 3.2 as the
// same bytes. A byte that is a control, DEL, above ASCII or a single quote is three octal digits, a backslash is doubled, and every
// other byte stands as it is. It holds no \u and no \x, which bash 3.2 lacks or ends late. A single quote is never written \': the
// history scanner of an interactive bash 3.2 takes that as the end of the quotes, so a word that also holds a ! is history-expanded.
func ShellControlWord(w string) string {
	var b strings.Builder
	b.WriteString("$'")
	for i := 0; i < len(w); i++ {
		switch c := w[i]; {
		case c == '\\':
			b.WriteString(`\\`)
		case c < 0x20 || c >= 0x7F || c == '\'':
			fmt.Fprintf(&b, `\%03o`, c)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('\'')
	return b.String()
}

// ShellWord is a word of a command line as a shell reads it back. A word with a byte a terminal could act on is
// written in the form a shell opens with a dollar and a quote, each such byte by its number.
func ShellWord(s string) string {
	if ShownName(s) != s {
		return ShellControlWord(s)
	}
	safe := s != ""
	out := "'"
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("_-./:@%+=,", c) >= 0) {
			safe = false
		}
		if c == '\'' {
			out += `'\''`
			continue
		}
		out += s[i : i+1]
	}
	if safe {
		return s
	}
	return out + "'"
}
