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

// ShellWord is a word of a command line as a shell reads it back. A word with a byte a terminal could act on is
// written in the form a shell opens with a dollar and a quote, each such byte by its number.
func ShellWord(s string) string {
	if ShownName(s) != s {
		out := "$'"
		for i := 0; i < len(s); i++ {
			switch c := s[i]; {
			case c < 0x20 || c >= 0x7f:
				out += fmt.Sprintf("\\%03o", c)
			case c == '\'' || c == '\\':
				out += "\\" + string(rune(c))
			default:
				out += string(rune(c))
			}
		}
		return out + "'"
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
