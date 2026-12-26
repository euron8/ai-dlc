package record

import (
	"slices"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
)

// A repair record is the file a remediator leaves beside the review passes it answers: labelled lines, one
// field a line. This file is its reader. Letters and blanks are matched byte for byte: a blank is one of
// space, tab, newline, vertical tab, form feed and carriage return, and only the letters A to Z have a lower
// case.

// convRepairSpace says whether c is a blank.
func convRepairSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\v' || c == '\f' || c == '\r'
}

// convRepairEmph says whether c is one of the three marks a field label may be wrapped in.
func convRepairEmph(c byte) bool { return c == '*' || c == '_' || c == '`' }

// ConvRepairLabel says whether a line opens with a field label, and gives what follows its colon. The label
// opens the line after any blanks and dashes, may be wrapped in at most two of `*`, `_` and backtick on each
// side, and its colon follows at once: `- **disposition:** x` carries `disposition`; `edit sites:` does not
// carry `edit`, and `artifact_sha_before:` does not carry `artifact`. The label is matched as written.
func ConvRepairLabel(line, label string) (rest string, ok bool) {
	lead := 0
	for lead < len(line) && (convRepairSpace(line[lead]) || line[lead] == '-') {
		lead++
	}
	end := -1
	for s := lead; s >= 0; s-- {
		for e1 := 0; e1 <= 2; e1++ {
			if e1 > 0 && (s+e1 > len(line) || !convRepairEmph(line[s+e1-1])) {
				break
			}
			at := s + e1
			if !strings.HasPrefix(line[at:], label) {
				continue
			}
			at += len(label)
			for e2 := 0; e2 <= 2; e2++ {
				if e2 > 0 && (at+e2 > len(line) || !convRepairEmph(line[at+e2-1])) {
					break
				}
				if at+e2 < len(line) && line[at+e2] == ':' && at+e2+1 > end {
					end = at + e2 + 1
				}
			}
		}
	}
	if end < 0 {
		return "", false
	}
	return line[end:], true
}

// convRepairLower lowers the letters A to Z and leaves every other byte.
func convRepairLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

func convRepairTrimLeft(s string) string {
	i := 0
	for i < len(s) && convRepairSpace(s[i]) {
		i++
	}
	return s[i:]
}

func convRepairTrimRight(s string) string {
	i := len(s)
	for i > 0 && convRepairSpace(s[i-1]) {
		i--
	}
	return s[:i]
}

// convRepairDrop removes every byte of s that is in set.
func convRepairDrop(s, set string) string {
	if !strings.ContainsAny(s, set) {
		return s
	}
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if strings.IndexByte(set, s[i]) < 0 {
			b = append(b, s[i])
		}
	}
	return string(b)
}

// convRepairOpen drops a closing emphasis left at the head of a value (`**label:** x` leaves `** x`): marks
// followed by a blank go with the blanks; marks followed by anything else stay.
func convRepairOpen(v string) string {
	i := 0
	for i < len(v) && convRepairEmph(v[i]) {
		i++
	}
	if i == 0 || i >= len(v) || !convRepairSpace(v[i]) {
		return v
	}
	return convRepairTrimLeft(v[i:])
}

// ConvRepairText is the value of a label line as the record's reader takes it: the closing emphasis, every
// backtick and `*`, and the blanks before the value are gone; the rest stands, blanks at its end included.
func ConvRepairText(rest string) string {
	return convRepairTrimLeft(convRepairDrop(convRepairOpen(rest), "`*"))
}

// ConvRepairLines cuts a record into its lines: at every newline, the last line with or without one.
func ConvRepairLines(text []byte) []string {
	if len(text) == 0 {
		return nil
	}
	lines := strings.Split(string(text), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// ConvRepairTokens are the tokens of a `source:` value: cut at blanks, commas and semicolons.
func ConvRepairTokens(source string) []string {
	var out []string
	start := -1
	for i := 0; i <= len(source); i++ {
		sep := i == len(source) || convRepairSpace(source[i]) || source[i] == ',' || source[i] == ';'
		switch {
		case !sep && start < 0:
			start = i
		case sep && start >= 0:
			out = append(out, source[start:i])
			start = -1
		}
	}
	return out
}

// ConvRepairTriple is one `artifact:` line of a record with the first before and after sha lines under it.
type ConvRepairTriple struct {
	Artifact string // the value, blanks at its end dropped
	Before   string // artifact_sha_before, lower case, whole (a list stays a list); "" when the triple has none
	After    string // artifact_sha_after, the same way
	Line     int    // the artifact line, counted from 1
	Shard    int    // the shard marker it stands under, counted from 1; 0 above every marker
}

// ConvRepairEntry is one `disposition:` line and the `source:` line it closes.
type ConvRepairEntry struct {
	Triple      int    // the triple above it, counted from 1; 0 above every triple
	Source      string // the source value; "" when no source line stands between the entry's opening and here
	Disposition string // the first word of the value, as written
	Line        int    // the disposition line
}

// ConvRepairShard is one `<!-- shard: <name> -->` line, which opens the part a joined record took from one
// remediator's file.
type ConvRepairShard struct {
	Name string
	Line int
}

// ConvRepairRecord is a repair record as the convergence rule reads it. A record one remediator wrote has
// no shard markers; the record a parallel repair is joined into has its own triple first (the header) and
// then one marker per part.
type ConvRepairRecord struct {
	Triples   []ConvRepairTriple
	Entries   []ConvRepairEntry
	Shards    []ConvRepairShard
	Header    int    // the triple that stood last above the first shard marker; 0 when there is none
	Assembled string // the sha256 the record's last assembly line names, lower case; "" when it has none
	Lines     int
}

// convRepairAssembledOpen opens the line the document assembly leaves in a joined record; the sha256 of the
// assembled document follows on the same line.
const convRepairAssembledOpen = "partition-document" + ".sh" + ": ASSEMBLED: "

const convRepairShaKey = " sha256="

const convRepairMarker = "<!-- shard:"

func convRepairHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

// convRepairAssembled reads an assembly line: ok when the line is one, sha the hex after its last sha key.
func convRepairAssembled(line string) (sha string, ok bool) {
	p := strings.Index(line, convRepairAssembledOpen)
	if p < 0 {
		return "", false
	}
	tail := line[p+len(convRepairAssembledOpen):]
	for q := 0; ; {
		k := strings.Index(tail[q:], convRepairShaKey)
		if k < 0 {
			return "", false
		}
		q += k + len(convRepairShaKey)
		if q < len(tail) && convRepairHex(tail[q]) {
			break
		}
	}
	last := line[strings.LastIndex(line, convRepairShaKey)+len(convRepairShaKey):]
	n := 0
	for n < len(last) && convRepairHex(last[n]) {
		n++
	}
	return convRepairLower(last[:n]), true
}

// convRepairMarkerName is the name a shard marker line carries.
func convRepairMarkerName(line string) string {
	name := strings.TrimLeft(line[len(convRepairMarker):], " \t")
	if c := strings.Index(name, "-->"); c >= 0 {
		name = strings.TrimRight(name[:c], " \t")
	}
	return name
}

// convRepairWide says whether c is a blank outside ASCII, which some locale takes for a blank and another does not.
func convRepairWide(c rune) bool { return c >= utf8.RuneSelf && base.IsSpaceEither(c) }

// convRepairTwoWays says whether a line has such a blank ahead of a label ConvRepairParse reads, or in its value.
func convRepairTwoWays(line string) bool {
	if !strings.ContainsFunc(line, convRepairWide) {
		return false
	}
	wide := strings.Map(func(c rune) rune {
		if convRepairWide(c) {
			return ' '
		}
		return c
	}, line)
	for _, label := range []string{"artifact", "artifact_sha_before", "artifact_sha_after", "source", "disposition"} {
		if _, ok := ConvRepairLabel(wide, label); ok {
			value, plain := ConvRepairLabel(line, label)
			return !plain || strings.ContainsFunc(value, convRepairWide)
		}
	}
	return false
}

// ConvRepairParse reads a record. A `### ` heading and a shard marker both end the source line above them;
// a disposition line closes the source line above it, whatever its word. A record
// that reads two ways by locale is the empty record: one that is not UTF-8 text, that holds a NUL byte, or that
// has a blank outside ASCII ahead of one of the five labels read here or in the value of one. A letter outside
// ASCII in a sha line keeps its case.
func ConvRepairParse(text []byte) ConvRepairRecord {
	var r ConvRepairRecord
	if !utf8.Valid(text) || strings.IndexByte(string(text), 0) >= 0 {
		return r
	}
	src, inShard := "", false
	lines := ConvRepairLines(text)
	if slices.ContainsFunc(lines, convRepairTwoWays) {
		return r
	}
	r.Lines = len(lines)
	for i, line := range lines {
		no := i + 1
		if sha, ok := convRepairAssembled(line); ok {
			r.Assembled = sha
		}
		marker := strings.HasPrefix(line, convRepairMarker)
		if marker {
			if !inShard {
				inShard = true
				r.Header = len(r.Triples)
			}
			r.Shards = append(r.Shards, ConvRepairShard{Name: convRepairMarkerName(line), Line: no})
		}
		if marker || strings.HasPrefix(line, "### ") {
			src = ""
			continue
		}
		if rest, ok := ConvRepairLabel(line, "artifact"); ok {
			t := ConvRepairTriple{Artifact: convRepairTrimRight(ConvRepairText(rest)), Line: no}
			if inShard {
				t.Shard = len(r.Shards)
			}
			r.Triples = append(r.Triples, t)
			continue
		}
		if rest, ok := ConvRepairLabel(line, "artifact_sha_before"); ok {
			if n := len(r.Triples); n > 0 && r.Triples[n-1].Before == "" {
				r.Triples[n-1].Before = convRepairTrimRight(convRepairLower(ConvRepairText(rest)))
			}
			continue
		}
		if rest, ok := ConvRepairLabel(line, "artifact_sha_after"); ok {
			if n := len(r.Triples); n > 0 && r.Triples[n-1].After == "" {
				r.Triples[n-1].After = convRepairTrimRight(convRepairLower(ConvRepairText(rest)))
			}
			continue
		}
		if rest, ok := ConvRepairLabel(line, "source"); ok {
			src = ConvRepairText(rest)
			continue
		}
		if rest, ok := ConvRepairLabel(line, "disposition"); ok {
			word := ConvRepairText(rest)
			for k := 0; k < len(word); k++ {
				if convRepairSpace(word[k]) {
					word = word[:k]
					break
				}
			}
			r.Entries = append(r.Entries, ConvRepairEntry{Triple: len(r.Triples), Source: src, Disposition: word, Line: no})
			src = ""
		}
	}
	return r
}

// ConvRepairFirst is the first word of what follows a label's colon: the closing emphasis and the blanks
// before the value go, then every backtick and `*`, and the value ends at its first blank. A value that opens
// with a `*` or backtick standing alone before a blank has no first word.
func ConvRepairFirst(rest string) string {
	v := convRepairDrop(convRepairTrimLeft(convRepairOpen(rest)), "`*")
	for k := 0; k < len(v); k++ {
		if convRepairSpace(v[k]) {
			return v[:k]
		}
	}
	return v
}

// ConvRepairWords is the whole of what follows a label's colon as a list: the closing emphasis and the blanks
// before the value go, then every backtick, `*`, bracket and quote mark of either kind; the words are cut at
// commas, spaces and tabs.
func ConvRepairWords(rest string) []string {
	v := convRepairDrop(convRepairTrimLeft(convRepairOpen(rest)), "`*\"[]'")
	var out []string
	start := -1
	for i := 0; i <= len(v); i++ {
		sep := i == len(v) || v[i] == ' ' || v[i] == '\t' || v[i] == ','
		switch {
		case !sep && start < 0:
			start = i
		case sep && start >= 0:
			out = append(out, v[start:i])
			start = -1
		}
	}
	return out
}
