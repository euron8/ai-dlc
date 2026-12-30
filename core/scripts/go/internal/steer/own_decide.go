package steer

import (
	"strings"

	"ai-dlc/internal/record"
)

// ownSplit is a message's lines, each marked the operator's own or quoted from an entry of a history; an error when a
// history that could tell cannot be read. OwnLines makes one.
type ownSplit func(message string) ([]record.DecHistLine, error)

// headingLine: a line of the message starts with `## `, as a quoted entry does.
func headingLine(message string) bool {
	return strings.HasPrefix(message, "## ") || strings.Contains(message, "\n## ")
}

// allOwn is the lines of a message that quotes nothing.
func allOwn(message string) []record.DecHistLine {
	var out []record.DecHistLine
	for _, l := range strings.Split(message, "\n") {
		out = append(out, record.DecHistLine{Text: l})
	}
	return out
}

// OwnRuns is the unbroken runs of the operator's own lines, in order, each with its line ends. Lines on two sides of a
// quoted entry are in two runs.
func OwnRuns(lines []record.DecHistLine) []string {
	var out []string
	var run []string
	end := func() {
		if len(run) > 0 {
			out = append(out, strings.Join(run, "\n"))
		}
		run = nil
	}
	for _, l := range lines {
		if l.Quoted {
			end()
			continue
		}
		run = append(run, l.Text)
	}
	end()
	return out
}
