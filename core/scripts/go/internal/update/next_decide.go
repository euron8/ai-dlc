package update

import (
	"strings"

	"ai-dlc/internal/base"
)

// NextProgram is this program's entry file in a project, from the project's root.
const NextProgram = "scripts/ai-dlc/go/ai-dlc-update"

// NextStep is the whole command a verb prints for what to do next. It runs as it stands from the project's root.
// The verb is written as it is, all its words in one string; each other word is quoted when a shell would read it as
// anything but itself.
func NextStep(verb string, words ...string) string {
	out := NextProgram + " " + verb
	for _, w := range words {
		out += " " + nextQuote(w)
	}
	return out
}

func nextQuote(w string) string {
	plain := w != ""
	for i := 0; i < len(w); i++ {
		plain = plain && (base.IsAlnumC(w[i]) || strings.IndexByte("_-./:,+@%", w[i]) >= 0)
	}
	if plain {
		return w
	}
	return "'" + strings.ReplaceAll(w, "'", `'\''`) + "'"
}
