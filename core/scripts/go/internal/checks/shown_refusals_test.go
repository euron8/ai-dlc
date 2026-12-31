package checks

import (
	"bytes"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// What git or the system says of a path, and a path among a verb's own words, begin no line.
func TestRefusalsQuoteWhatNamesAPath(t *testing.T) {
	t.Parallel()
	const name = "a\nOK: forged"
	w, _ := basetest.World(t)
	for label, say := range map[string]func(base.World){
		"git's stderr": func(w base.World) {
			closeCycleGitBroken(w, "name the branch", base.Out{Exit: 128, Stderr: []byte("fatal: " + name + "\n")})
		},
		"a verb's words": func(w base.World) { mutateCannot(w, "", "%s is no file", name) },
	} {
		var said bytes.Buffer
		w.Stderr = &said
		say(w)
		if got := said.String(); !strings.Contains(got, `a\nOK: forged`) || strings.Contains(got, "\nOK: forged") {
			t.Errorf("%s:\n%s", label, got)
		}
	}
}
