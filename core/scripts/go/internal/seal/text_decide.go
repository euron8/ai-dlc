package seal

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
)

// oddPath says why a path is none that a seal row can be matched by, "" when it is one: it holds a control
// character, bytes that are no UTF-8, or the character those bytes are replaced by when a row is written. A row
// with such a path could be some other file's, and a file with such a name could not be told from another. The
// other texts a row is judged by, and its keys, are asked the same (rowFault).
func oddPath(p string) string {
	for i, r := range p {
		switch {
		case r == utf8.RuneError:
			if _, n := utf8.DecodeRuneInString(p[i:]); n == 1 {
				return "bytes that are not UTF-8"
			}
			return "the character U+FFFD, which stands for bytes that could not be read"
		case r < 0x20 || r >= 0x7f && r < 0xa0:
			return fmt.Sprintf("the control character U+%04X", r)
		}
	}
	return ""
}

// asciiOf is a path without its characters outside ASCII.
func asciiOf(p string) string {
	var b strings.Builder
	for i := 0; i < len(p); i++ {
		if p[i] < 0x80 {
			b.WriteByte(p[i])
		}
	}
	return b.String()
}

// nearlySame says whether two different paths are one once their characters outside ASCII are dropped.
func nearlySame(a, b string) bool { return a != b && asciiOf(a) == asciiOf(b) }

// readMarker is the completion marker a file ends in. garbled says that the line cannot be read as one text:
// the line holds bytes that are not UTF-8, or the file holds a NUL, where a reader that ends a line at a NUL
// finds another last line than one that does not. A marker that either of the two finds is garbled.
func readMarker(data []byte) (m marker, garbled bool) {
	last := LastLine(data)
	m = parseMarker(last)
	if !holdsNUL(data) {
		return m, m.Kind != "" && !utf8.ValidString(last)
	}
	if m.Kind == "" {
		lines := fileLines(data)
		for i, l := range lines {
			lines[i], _, _ = strings.Cut(l, "\x00")
		}
		m = parseMarker(LastLine([]byte(strings.Join(lines, "\n"))))
	}
	return m, m.Kind != ""
}

func holdsNUL(data []byte) bool { return strings.IndexByte(string(data), 0) >= 0 }

func garbledText(engine, file string, m marker) string {
	return fmt.Sprintf("%s ends in a %s: marker that cannot be read as text: the file holds a NUL, or the marker line holds bytes that are not UTF-8; its marker is not admitted. Write the file again without them, then run `%s`", base.ShownName(file), m.Kind, markAgain(engine, file, m))
}

// oddName is the Fault for a file whose own path is odd.
func oddName(path, odd string) *Fault {
	return fault(CauseUsage, "the path %q holds %s, so no seal row can be told to be that file's; name the file without it", path, odd)
}
