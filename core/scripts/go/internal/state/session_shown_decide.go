package state

import (
	"strings"

	"ai-dlc/internal/base"
)

// sessionLinesText is a text of several lines, each of them already safe to print: storyShown leaves it as it is.
type sessionLinesText string

// sessionShownLines is a list of names, one to a line, each as a program prints a name.
func sessionShownLines(names []string) sessionLinesText {
	shown := make([]string, len(names))
	for i, n := range names {
		shown[i] = base.ShownName(n)
	}
	return sessionLinesText(strings.Join(shown, "\n"))
}
