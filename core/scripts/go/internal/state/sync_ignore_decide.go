package state

import (
	"errors"
	"strings"
)

// syncIgnoreState says how a .gitignore stands against the block that is wanted.
type syncIgnoreState int

const (
	syncIgnoreMissing syncIgnoreState = iota // no block
	syncIgnoreCurrent                        // one block, and it is the wanted one
	syncIgnoreStale                          // a block that is not the wanted one, or more than one block
	syncIgnoreOpen                           // a begin line that no end line closes
)

// syncIgnoreBlock is the wanted block as lines: the begin marker, every pattern in order, the end marker.
// A marker or pattern that is empty or holds a line break is an error: such a block could not be found
// again as whole lines.
func syncIgnoreBlock(begin, end string, patterns []string) ([]string, error) {
	lines := append(append([]string{begin}, patterns...), end)
	if len(patterns) == 0 {
		return nil, errors.New("no ignore pattern is declared")
	}
	for _, l := range lines {
		if l == "" || strings.ContainsAny(l, "\n\r") {
			return nil, errors.New("a block marker or pattern is empty or holds a line break")
		}
	}
	if begin == end {
		return nil, errors.New("the two block markers are the same line")
	}
	for _, p := range patterns {
		if p == begin || p == end {
			return nil, errors.New("a pattern is one of the block markers")
		}
	}
	return lines, nil
}

// syncIgnoreSpan is one block found in a file, as line numbers from 0: its begin line and its end line.
// to is -1 for a block no end line closes.
type syncIgnoreSpan struct{ from, to int }

// syncIgnoreSplit cuts a file into lines, each without its line feed. tail is false when the last line has
// no line feed after it. A line keeps a carriage return it ends with, so a marker written with one is not
// a marker.
func syncIgnoreSplit(text string) (lines []string, tail bool) {
	if text == "" {
		return nil, true
	}
	tail = strings.HasSuffix(text, "\n")
	if tail {
		text = text[:len(text)-1]
	}
	return strings.Split(text, "\n"), tail
}

// syncIgnoreSpans finds every block: from a line that is exactly the begin marker to the next line that
// is exactly the end marker. A begin line inside an open block leaves that block open. An end line outside
// a block is left alone.
func syncIgnoreSpans(lines []string, begin, end string) []syncIgnoreSpan {
	var out []syncIgnoreSpan
	open := -1
	for i, l := range lines {
		switch {
		case open < 0 && l == begin:
			open = i
		case open >= 0 && l == begin:
			// A second begin line before any end line: the first block is not closed, and what stands
			// between the two is not known to be ours.
			return append(out, syncIgnoreSpan{open, -1})
		case open >= 0 && l == end:
			out = append(out, syncIgnoreSpan{open, i})
			open = -1
		}
	}
	if open >= 0 {
		out = append(out, syncIgnoreSpan{open, -1})
	}
	return out
}

// syncIgnoreJudge says how the file stands, and what it should hold. next is the file with the first
// block replaced where it stands by the wanted one and every later block removed; with no block, the file
// with the wanted block after it, one empty line between. Every other line is kept as it is, a last line
// with no line feed included. next is "" for a block that is not closed: nothing is cut on a guess.
func syncIgnoreJudge(text string, want []string) (state syncIgnoreState, next string) {
	begin, end := want[0], want[len(want)-1]
	block := strings.Join(want, "\n") + "\n"
	lines, tail := syncIgnoreSplit(text)
	spans := syncIgnoreSpans(lines, begin, end)
	if len(spans) == 0 {
		switch {
		case text == "":
			return syncIgnoreMissing, block
		case !tail:
			return syncIgnoreMissing, text + "\n\n" + block
		case strings.HasSuffix(text, "\n\n") || text == "\n":
			return syncIgnoreMissing, text + block
		}
		return syncIgnoreMissing, text + "\n" + block
	}
	for _, s := range spans {
		if s.to < 0 {
			return syncIgnoreOpen, ""
		}
	}
	first := spans[0]
	if len(spans) == 1 && syncAgentsSame(lines[first.from:first.to+1], want) {
		return syncIgnoreCurrent, text
	}
	return syncIgnoreStale, syncIgnoreSplice(lines, tail, spans, want)
}

// syncIgnoreSplice is the file with want in place of the first block and without any later one. No want takes every
// block out. The spans are closed.
func syncIgnoreSplice(lines []string, tail bool, spans []syncIgnoreSpan, want []string) string {
	var out []string
	at := 0
	for i, s := range spans {
		out = append(out, lines[at:s.from]...)
		if i == 0 {
			out = append(out, want...)
		}
		at = s.to + 1
	}
	out = append(out, lines[at:]...)
	next := strings.Join(out, "\n")
	if len(out) > 0 && (tail || at == len(lines)) {
		next += "\n"
	}
	return next
}

// syncIgnoreCut is the file without its blocks. found: it holds a begin line. why: it does, and what is ours cannot be
// told from what the project wrote, so nothing is cut.
func syncIgnoreCut(text, begin, end string) (next string, found bool, why string) {
	lines, tail := syncIgnoreSplit(text)
	spans := syncIgnoreSpans(lines, begin, end)
	switch {
	case len(spans) == 0:
		return text, false, ""
	case spans[len(spans)-1].to < 0:
		return "", true, "a block begins in it and no line closes it"
	case strings.Contains(text, "\x00"):
		return "", true, "it holds a NUL byte"
	}
	return syncIgnoreSplice(lines, tail, spans, nil), true, ""
}

// syncIgnoreMarkers is the two marker lines a declaration gives. Nothing else of it is judged: a block that another
// release wrote is found by its markers alone.
func syncIgnoreMarkers(declaration []byte) (begin, end string, err error) {
	v, err := syncJSONParse(declaration)
	if err != nil {
		return "", "", err
	}
	if k, twice := v.repeated(); twice {
		return "", "", errors.New("it gives the key `" + k + "` twice")
	}
	b, _ := v.get("block_begin")
	e, _ := v.get("block_end")
	if b.Kind != syncJSONString || e.Kind != syncJSONString {
		return "", "", errors.New("it gives no block_begin and block_end")
	}
	lines, err := syncIgnoreBlock(b.Text, e.Text, []string{"-"})
	if err != nil {
		return "", "", err
	}
	return lines[0], lines[2], nil
}

// syncIgnoreKeys is every key the declaration of state paths is read by.
var syncIgnoreKeys = []string{"root", "block_begin", "block_end", "paths", "out_of_root", "name", "transient",
	"producer", "ignore", "reason", "ledgers", "pattern"}

// syncIgnoreFold lowers the letters A to Z, and reads the two characters a JSON reader may take for a
// letter (U+017F for s, U+212A for k) as that letter.
func syncIgnoreFold(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'A' && r <= 'Z':
			r += 'a' - 'A'
		case r == 0x17F:
			r = 's'
		case r == 0x212A:
			r = 'k'
		}
		b.WriteRune(r)
	}
	return b.String()
}

// syncIgnoreMisspelt finds a key of the declaration that is one of its keys in another letter case: such a
// key is not the key, and a declaration holding one is not read. "" for none.
func syncIgnoreMisspelt(v syncJSON) string {
	for i, k := range v.Keys {
		for _, known := range syncIgnoreKeys {
			if k != known && syncIgnoreFold(k) == known {
				return k
			}
		}
		if bad := syncIgnoreMisspelt(v.Items[i]); bad != "" {
			return bad
		}
	}
	if v.Kind == syncJSONArray {
		for _, item := range v.Items {
			if bad := syncIgnoreMisspelt(item); bad != "" {
				return bad
			}
		}
	}
	return ""
}

// syncIgnoreRepeated finds a key that an object of the declaration gives twice: which of the two values
// counts is not for a reader to choose, so a declaration holding one is not read. The key may be the empty one.
func syncIgnoreRepeated(v syncJSON) (string, bool) {
	if k, twice := v.repeated(); twice {
		return k, true
	}
	for _, item := range v.Items {
		if k, twice := syncIgnoreRepeated(item); twice {
			return k, true
		}
	}
	return "", false
}
