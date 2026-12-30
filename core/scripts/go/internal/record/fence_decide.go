package record

import (
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
)

var (
	fenceEnd   = regexp.MustCompile("^[ \t]*(```+|~~~+)[ \t]*$")
	fenceStart = regexp.MustCompile("^[ \t]*(```+[^`]*|~~~+.*)$")
	fenceRun   = regexp.MustCompile("^(```+|~~~+)")
	fenceBlank = strings.NewReplacer(" ", "", "\t", "")
)

// Fence follows code fences down a text. A fence opens on a run of three or more backticks (no other backtick on
// the line) or tildes, and closes on a line holding nothing but a run of the same character at least as long. Blanks
// may stand before the run, and after one that closes. One carriage return at a line's end is no part of the line; any
// other is a character like the rest. The caller ends a line at its first NUL.
type Fence struct {
	char   byte
	size   int // of the run that opened the fence, 0 outside one
	opened int
}

// Skip takes the next line and says whether it is a fence line or stands inside a fence.
func (f *Fence) Skip(line string) bool { return f.At(0, line) }

// At is Skip for a caller that asks Opened: nr is the line's number.
func (f *Fence) At(nr int, line string) bool {
	line = strings.TrimSuffix(line, "\r")
	if f.size > 0 {
		if fenceEnd.MatchString(line) {
			if run := fenceBlank.Replace(line); run[0] == f.char && len(run) >= f.size {
				*f = Fence{}
			}
		}
		return true
	}
	if !fenceStart.MatchString(line) {
		return false
	}
	rest := strings.TrimLeft(line, " \t")
	*f = Fence{char: rest[0], size: len(fenceRun.FindString(rest)), opened: nr}
	return true
}

// In says whether the text now stands in a fence.
func (f *Fence) In() bool { return f.size > 0 }

// Opened is the number of the line that opened the fence the text now stands in, 0 for none.
func (f *Fence) Opened() int { return f.opened }

// FenceLines says of each line of a review whether it is a fence line or stands inside a fence, and gives the line,
// from 1, that opened a fence nothing closes, 0 for none. A line ends at its first NUL, and a last line that is
// empty but for one is no line: a caller that cuts the lines itself can hold one line more.
func FenceLines(data []byte) (fenced []bool, open int) {
	lines := strings.Split(string(data), "\n")
	for i, l := range lines {
		lines[i], _, _ = strings.Cut(l, "\x00")
	}
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	var f Fence
	for i, l := range lines {
		fenced = append(fenced, f.At(i+1, l))
	}
	return fenced, f.Opened()
}
