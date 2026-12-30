package prov

import "strings"

// Unfilled reports whether a field's value is a taught placeholder nobody replaced: the taught ones open
// with "<".
func Unfilled(value string) bool { return strings.HasPrefix(value, "<") }

// PartyCitation is the transcript one party-mode block cites.
type PartyCitation struct {
	Line  int    // the line the block opens on
	Value string // its transcript_path as Fields reads it: `<path>@<sha>` when it is well formed
}

// PartyCitations is what each party-mode block of a text cites, by the readers the check uses. A block that
// is malformed or names no transcript is left out: the check refuses it. Text is taken as Text returns it.
func PartyCitations(s Schema, text string) []PartyCitation {
	var out []PartyCitation
	for _, b := range Blocks(s, text) {
		f, _, ok := Fields(s, b.Body)
		if v := f.Get("transcript_path"); ok && f.Get("skill") == skillPartyMode && v != "" {
			out = append(out, PartyCitation{Line: b.Line, Value: v})
		}
	}
	return out
}
