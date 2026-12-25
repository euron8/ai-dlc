package jointest

import (
	"strings"

	"ai-dlc/internal/base"
)

// RowTrouble says what is wrong with the command a Replaced row names, or "" for nothing. verb is the
// row's whole replacing invocation from the program name on ("" for a row that names no command). names
// is every verb name registered by the packages linked into the caller; starts reports whether words
// begin with one of names, by its exact name.
func RowTrouble(verb string, names []string, starts func(names, words []string) bool) string {
	if verb == "" {
		return ""
	}
	words := base.FieldsAwk(verb)
	ours := false
	for _, p := range VerbPrograms {
		if words[0] == p {
			ours = true
		}
	}
	if !ours {
		return "`" + words[0] + "` is no program of ours that takes a verb"
	}
	if len(words) == 1 {
		return "`" + verb + "` names a program and no verb"
	}
	if !starts(names, words[1:]) {
		return "`" + strings.Join(words[1:], " ") + "` starts with no registered verb"
	}
	return ""
}
