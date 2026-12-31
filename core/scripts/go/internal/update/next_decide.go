package update

import (
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
)

// NextProgram is this program's entry file in a project, from the project's root.
const NextProgram = base.UpdateProgramPath

// NextStep is the whole command a verb prints for what to do next. It runs as it stands from the project's root.
// The verb is written as it is, all its words in one string; each other word is quoted when a shell would read it as
// anything but itself.
func NextStep(verb string, words ...string) string {
	quoted := make([]string, len(words))
	for i, w := range words {
		quoted[i] = nextQuote(w)
	}
	return base.UpdateCommand(verb, quoted...)
}

func nextQuote(w string) string {
	if base.ShownName(w) != w {
		return checks.ShellControlWord(w) // quoted as below it would break the printed line
	}
	plain := w != ""
	for i := 0; i < len(w); i++ {
		plain = plain && (base.IsAlnumC(w[i]) || strings.IndexByte("_-./:,+@%", w[i]) >= 0)
	}
	if plain {
		return w
	}
	return "'" + strings.ReplaceAll(w, "'", `'\''`) + "'"
}
