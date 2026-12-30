package record

import (
	"strings"
	"unicode/utf8"

	regexp "ai-dlc/internal/base/lazyre"
)

// CaptureHeadLines is how many lines of a capture file make its head: a command line and a head line are
// read there and nowhere else.
const CaptureHeadLines = 25

// CaptureReplayLine is the line a mutation replay prints under its own command line.
const CaptureReplayLine = "mutation-red replay"

// captureNoTree is what stands in the head line of a capture taken outside a git work tree.
const captureNoTree = "(not a git work tree)"

// Capture is the head of a capture file: what its first CaptureHeadLines lines say of the run it holds.
type Capture struct {
	Lines      []string // the head's lines as read
	Command    string   // the first command line, whole, without trailing blanks; "" when there is none
	Head       string   // the commit the run was taken at, as written; "" when no head line gives one
	Dirty      bool     // the head line says the tree was dirty
	Replay     bool     // the head holds a replay line
	ReplayLine int      // the first replay line, counted from 1; 0 for none
	DollarLine int      // the first line opening `$ ` at or above the replay line, or anywhere with no replay; 0 for none
}

const captureBlanks = " \t\n\v\f\r"

var (
	captureCommandRE = regexp.MustCompile(`^(\$ |(# )?command:[ \t\n\v\f\r]*[^ \t\n\v\f\r]|mutation-red replay$|cmd=[^ \t\n\v\f\r])|^sha=[0-9a-f]{7,40}[ \t\n\v\f\r]+cmd=[^ \t\n\v\f\r]`)
	captureHeadRE    = regexp.MustCompile(`head:[ \t\n\v\f\r]*([0-9a-f]{7,40})([ \t\n\v\f\r]*\(\+dirty\))?`)
)

// captureWide is the blanks a wider reading of a line takes as blank, beside the six ASCII ones.
const captureWide = "\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000"

// captureArgRE is what has to follow a command label: one character that no reading takes as a blank.
var captureArgRE = regexp.MustCompile(`^(?:(?:# )?command:[ \t\n\v\f\r]*|cmd=|sha=[0-9a-f]{7,40}[ \t\n\v\f\r]+cmd=)(.*)$`)

// CaptureCommandLine says whether one line is a command line of a capture, as a capture is judged: the
// line is valid text, and what a label names does not open with a blank of any kind.
func CaptureCommandLine(line string) bool {
	if !captureCommandRE.MatchString(line) || !utf8.ValidString(line) {
		return false
	}
	if m := captureArgRE.FindStringSubmatch(line); m != nil {
		return !strings.ContainsRune(captureBlanks+captureWide, []rune(m[1])[0])
	}
	return true
}

func captureLines(data []byte, dropCR bool) []string {
	// A zero byte is dropped before the lines are cut.
	data = []byte(strings.ReplaceAll(string(data), "\x00", ""))
	if len(data) == 0 {
		return nil
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(lines) > CaptureHeadLines {
		lines = lines[:CaptureHeadLines]
	}
	if dropCR {
		for i, l := range lines {
			lines[i] = strings.ReplaceAll(l, "\r", "")
		}
	}
	return lines
}

func captureOf(lines []string, judged bool) (c Capture, ok bool) {
	c.Lines = lines
	for i, l := range lines {
		if c.DollarLine == 0 && strings.HasPrefix(l, "$ ") {
			c.DollarLine = i + 1
		}
		if l == CaptureReplayLine {
			c.Replay, c.ReplayLine = true, i+1
			break
		}
	}
	for _, l := range lines {
		if judged && CaptureCommandLine(l) || !judged && captureCommandRE.MatchString(l) {
			c.Command, ok = strings.TrimRight(l, captureBlanks), true
			break
		}
	}
	// The replay's own head line first: the first from the replay line on; else the first anywhere.
	from := 0
	if c.Replay {
		from = c.ReplayLine - 1
	}
	for _, part := range [][]string{lines[from:], lines} {
		for _, l := range part {
			if m := captureHeadRE.FindStringSubmatch(l); m != nil {
				c.Head, c.Dirty = m[1], m[2] != ""
				return c, ok
			}
		}
	}
	return c, ok
}

// CaptureParse reads a capture file's head with every carriage return taken out, which is how the head is
// shown. ok is false when the head holds no command line.
func CaptureParse(data []byte) (c Capture, ok bool) {
	return captureOf(captureLines(data, true), false)
}

// CaptureParseRaw reads the head byte for byte, which is how it is judged: a replay line that ends in a
// carriage return is not a replay line.
func CaptureParseRaw(data []byte) (c Capture, ok bool) {
	return captureOf(captureLines(data, false), true)
}

// CaptureFormat is the head a replay writes at the top of its capture: its command line, the replay line
// under it, and the head line. Command is written as given, with `$ ` put before it when it does not open
// so; an empty Head is written as a capture taken outside a work tree.
func CaptureFormat(c Capture) []byte {
	cmd := c.Command
	if !strings.HasPrefix(cmd, "$ ") {
		cmd = "$ " + cmd
	}
	head := c.Head
	if head == "" {
		head = captureNoTree
	} else if c.Dirty {
		head += " (+dirty)"
	}
	return []byte(cmd + "\n" + CaptureReplayLine + "\n" + "  head:       " + head + "\n")
}
