package checks

import (
	"bytes"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
)

// escText refuses a file that is not text: one holding a NUL byte or a DEL (the reader of escalation entries
// refuses the other control bytes), and with strict set one holding bytes that are no UTF-8. What such a file says cannot be told, so nothing in it is judged.
func escText(path string, text []byte, strict bool) error {
	if i := bytes.IndexByte(text, 0); i >= 0 {
		return checksErrorf("%s holds a NUL byte on line %d: it is not text", path, 1+bytes.Count(text[:i], []byte("\n")))
	}
	if i := bytes.IndexByte(text, 0x7f); i >= 0 {
		return checksErrorf("%s holds a control byte on line %d: it is not text", path, 1+bytes.Count(text[:i], []byte("\n")))
	}
	if strict && !utf8.Valid(text) {
		return checksErrorf("%s holds bytes that are no UTF-8: it is not text", path)
	}
	return nil
}

// escRule is one way of telling a blank from a letter and a capital from its small form. The escalation rules
// read every file under two of them: with only the plain blanks and the plain letters, and with the wider set
// a program reading the same bytes as characters may take. A file the two read differently is not judged.
type escRule struct {
	blanks string // every character that counts as a blank
	dotted bool   // a capital outside ASCII whose small form is a plain letter reads as that letter
}

const (
	escBlanksPlain = base.SpacesC
	escBlanksWide  = escBlanksPlain + "\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000"
)

var (
	escPlain = escRule{blanks: escBlanksPlain}
	escWide  = escRule{blanks: escBlanksWide, dotted: true}
)

// lower is the text with its capitals made small: the 26 plain letters, and under the wide rule the other capitals
// a program reading characters makes a plain small letter of.
func (r escRule) lower(s string) string {
	if r.dotted {
		return base.FoldEither(s)
	}
	return base.LowerASCII(s)
}

// escResized is every character whose small form is written in another number of bytes than the character is.
// A place found in a text with its capitals made small is not the same place in the text as written when one
// of these stands before it.
const escResized = "\u0130\u023a\u023e\u1e9e\u2126\u212a\u212b" +
	"\u2c62\u2c64\u2c6d\u2c6e\u2c6f\u2c70\u2c7e\u2c7f" +
	"\ua78d\ua7aa\ua7ab\ua7ac\ua7ad\ua7ae\ua7b0\ua7b1\ua7b2\ua7c5\ua7cb\ua7dc"

// lead is the text without the blanks, and the extra characters named, that open it.
func (r escRule) lead(s, extra string) string { return strings.TrimLeft(s, r.blanks+extra) }

// blank says whether the text holds nothing but blanks.
func (r escRule) blank(s string) bool { return strings.Trim(s, r.blanks) == "" }

// escCutRunes is the first n characters of a text; a byte that is no character counts as one.
func escCutRunes(s string, n int) string {
	seen := 0
	for i := range s {
		if seen == n {
			return s[:i]
		}
		seen++
	}
	return s
}

// escNoMarker is a heading without the marker that opens it.
func escNoMarker(header string) string {
	rest := strings.TrimLeft(header, "#")
	if len(rest) < len(header) && strings.HasPrefix(rest, " ") {
		return rest[1:]
	}
	return header
}

// escLines is a text as lines, the last one without its newline; an empty text has none.
func escLines(text []byte) []string {
	if len(text) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(text), "\n"), "\n")
}

// escArchiveBeside is the archive's path beside an escalation file.
func escArchiveBeside(pending string) string {
	return pending[:strings.LastIndexByte(pending, '/')+1] + "pending-archive" + ".md"
}

// escShownList is file names on one line, as a message prints them.
func escShownList(names []string) string {
	shown := make([]string, len(names))
	for i, n := range names {
		shown[i] = base.ShownName(n)
	}
	return strings.Join(shown, " ")
}
