package checks

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// What an entry may be and which ids it may define. Core's ids are below the floor or do not start with the
// letter, a project's are at or above it or do, so the two can never meet.
const (
	LayerBandFloor       = 900
	LayerBandAlphaPrefix = "X"
)

// LayerKinds is every value of an entry's `kind:` that the loader routes.
var LayerKinds = []string{"check", "step-domain", "role", "qualifier"}

// LayerNorm is a heading reduced to what two headings are compared by: small ASCII letters and digits, any run of
// other characters one space, backticks and stars gone. A letter outside ASCII whose small form is inside it is
// kept apart, so it is never taken for that letter; a text of such alone is empty.
func LayerNorm(s string) string {
	s = layerMarks(s)
	if strings.Trim(s, layerSigns+" ") == "" {
		return ""
	}
	return s
}

// layerSigns is what LayerNorm keeps the two such letters as: the Kelvin sign, and the dotted capital I.
const layerSigns = "\x01\x02"

func layerMarks(s string) string {
	b := make([]byte, 0, len(s))
	for _, r := range s {
		switch {
		case r == '`' || r == '*':
		case r >= 'A' && r <= 'Z':
			b = append(b, byte(r)+'a'-'A')
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b = append(b, byte(r))
		case r == '\u212a':
			b = append(b, layerSigns[0])
		case r == '\u0130':
			b = append(b, layerSigns[1])
		case len(b) > 0 && b[len(b)-1] != ' ':
			b = append(b, ' ')
		}
	}
	return strings.Trim(string(b), " ")
}

// LayerUnquote drops one pair of quotes around a value.
func LayerUnquote(s string) string {
	if len(s) >= 2 && s[0] == s[len(s)-1] && (s[0] == '"' || s[0] == '\'') {
		return s[1 : len(s)-1]
	}
	return s
}

// LayerPart is one part of a `shadows:` or `extends:` value.
type LayerPart struct{ File, Anchor string }

// fileNamed is false for a file's name with a tab, a line end or a NUL, at which the shell cuts it: it names no file.
func (p LayerPart) fileNamed() bool { return !strings.ContainsAny(p.File, "\t\n\x00") }

// LayerUnescape is a text as awk takes one from its command line (`-v`), by the awk of macOS: an escape is the byte it
// stands for, and a backslash before any other character is gone. One digit to three are octal, 8 and 9 counted on.
// awk ends the text at a NUL; here it stays in, for the caller to refuse.
func LayerUnescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i == len(s)-1 {
			b = append(b, s[i])
			continue
		}
		i++
		if at := strings.IndexByte("abfnrtv", s[i]); at >= 0 {
			b = append(b, "\a\b\f\n\r\t\v"[at])
			continue
		}
		if !base.IsDigitC(s[i]) {
			b = append(b, s[i])
			continue
		}
		n := int(s[i] - '0')
		for more := 0; more < 2 && i+1 < len(s) && base.IsDigitC(s[i+1]); more++ {
			i++
			n = 8*n + int(s[i]-'0')
		}
		b = append(b, byte(n))
	}
	return string(b)
}

// LayerShadowParts reads "file#anchor, #anchor, file#anchor": a part that names no file has the last one named
// before it, and none when there is none. The value's escapes are read first, as the shell reads them.
func LayerShadowParts(value string) []LayerPart {
	var out []LayerPart
	last := ""
	for _, part := range strings.Split(LayerUnescape(value), ",") {
		if part = strings.Trim(part, " \t"); part == "" {
			continue
		}
		file, anchor, _ := strings.Cut(part, "#")
		if file = strings.TrimRight(file, " \t"); file != "" {
			last = file
		}
		out = append(out, LayerPart{last, strings.Trim(anchor, " \t")})
	}
	return out
}

type LayerArm int

const (
	LayerArmNone    LayerArm = iota // no heading, or one that the anchor does not name for sure
	LayerArmForward                 // a heading holds the anchor
	LayerArmReverse                 // the anchor holds a heading, so it would stand for that whole section
)

var layerAnyHead = regexp.MustCompile(`^#{2,6}[ \t]+`)

// LayerAnchorArm says how an anchor meets the headings of a text, and for a reverse one which heading. The anchor is a
// LayerPart's; its escapes are read a second time, as the shell reads them.
//
// The Kelvin sign and the dotted capital I are separators to the shell in the C locale and the letters k and i in
// UTF-8: reverse in either reading is reverse, and forward takes the sign itself in the heading too. With a tab an anchor
// is never forward, for the shell ends an `extends:` at the tab, and what is before it may name nothing; nor where an
// escape made bytes that are not UTF-8. With a line end or a NUL, which end an anchor in the shell, it meets no heading.
func LayerAnchorArm(anchor, text string) (arm LayerArm, heading string) {
	plain := LayerUnescape(anchor)
	if strings.Contains(anchor, "\n") || strings.Contains(plain, "\x00") {
		return LayerArmNone, ""
	}
	blank, named := layerArmRead(plain, text, layerSignsBlank)
	letter, other := layerArmRead(plain, text, layerSignsLetter)
	exact, _ := layerArmRead(plain, text, func(s string) string { return s })
	switch {
	case blank == LayerArmReverse:
		return blank, named
	case letter == LayerArmReverse:
		return letter, other
	case blank == LayerArmForward && exact == LayerArmForward && !strings.Contains(anchor, "\t") && utf8.ValidString(plain):
		return LayerArmForward, ""
	}
	return LayerArmNone, ""
}

func layerSignsBlank(s string) string {
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || strings.ContainsRune(layerSigns, r) }), " ")
}

func layerSignsLetter(s string) string {
	return strings.NewReplacer(layerSigns[:1], "k", layerSigns[1:], "i").Replace(s)
}

// layerArmRead is the arm the shell gives an anchor in one reading of the two signs.
func layerArmRead(anchor, text string, read func(string) string) (arm LayerArm, heading string) {
	want := read(layerMarks(anchor))
	if want == "" {
		return LayerArmNone, ""
	}
	for _, l := range strings.Split(text, "\n") {
		m := layerAnyHead.FindString(l)
		if m == "" {
			continue
		}
		h := read(layerMarks(l[len(m):]))
		if strings.Contains(h, want) {
			return LayerArmForward, ""
		}
		// a heading of three letters is in almost any anchor
		if arm == LayerArmNone && len(h) > 3 && strings.Contains(want, h) {
			arm, heading = LayerArmReverse, l[len(m):]
		}
	}
	return arm, heading
}

// LayerHead is a heading that defines an id. Form is the id with the mark its heading ends it by.
type LayerHead struct {
	ID, Form, Title string // Title is normalized, without catalog labels
	Labelled        bool   // it names its catalog: [ext:<id>] or [core]
	Raw             string // the whole line
}

const layerWS = `[ \t\v\f\r]`

var (
	layerSection = regexp.MustCompile(`^#{2,4}` + layerWS + `+(?:Check` + layerWS + `+)?(([0-9A-Za-z-]+)` + layerWS + `*(?:\.|—))(.*)$`)
	layerBold    = regexp.MustCompile(`^\*\*(?:Check[ \t]+)?(([0-9A-Za-z-]+)\.)(.*)$`)
	layerBoldID  = regexp.MustCompile(`^\*\*(?:Check[ \t]+)?([0-9]+[a-z-]*)\.`)
	layerItem    = regexp.MustCompile(`^\*\*[^*]*\*\*[ \t]*[^ \t]`)
	layerRule    = regexp.MustCompile(`^#{2,4}` + layerWS + `+Rule` + layerWS + `+([0-9]+[a-z]*)` + layerWS + `*(\[[^]]*\]` + layerWS + `*)?(--|—|:)(.*)$`)
	layerLabel   = regexp.MustCompile(`(\[ext:[A-Za-z0-9_.-]+\]|\[core\])[ \t]*`)
)

func layerHeadOf(id, form, rest, line string) LayerHead {
	return LayerHead{id, form, LayerNorm(layerLabel.ReplaceAllString(rest, "")), layerLabel.MatchString(line), line}
}

// layerHeads is every line that can be the heading of a section id, "### 5c. Title" or "**5c. Title**", in order.
func layerHeads(text string) []LayerHead {
	var out []LayerHead
	for _, l := range strings.Split(text, "\n") {
		m := layerSection.FindStringSubmatch(l)
		if m == nil {
			m = layerBold.FindStringSubmatch(l)
		}
		if m != nil {
			out = append(out, layerHeadOf(m[2], m[1], m[3], l))
		}
	}
	return out
}

// layerHeadFor is the first heading of an id.
func layerHeadFor(heads []LayerHead, id string) (LayerHead, bool) {
	i := slices.IndexFunc(heads, func(h LayerHead) bool { return h.ID == id })
	if i < 0 {
		return LayerHead{}, false
	}
	return heads[i], true
}

// LayerRuleHeads is every heading that defines a rule number, "### Rule 29 -- Title", in order.
func LayerRuleHeads(text string) []LayerHead {
	var out []LayerHead
	for _, l := range strings.Split(text, "\n") {
		if m := layerRule.FindStringSubmatch(l); m != nil {
			out = append(out, layerHeadOf(m[1], m[1], m[2]+m[4], l))
		}
	}
	return out
}

// LayerDefinedRules is the numbers of those rules, sorted, each once.
func LayerDefinedRules(text string) []string {
	var out []string
	for _, h := range LayerRuleHeads(text) {
		out = append(out, h.ID)
	}
	return layerSet(out)
}

// LayerBoldAnchors is the ids of the sections whose heading is a bold line, in order. A bold label that prose
// goes on from on its own line is a list item, not a heading.
func LayerBoldAnchors(text string) []string {
	var out []string
	for _, l := range strings.Split(text, "\n") {
		if m := layerBoldID.FindStringSubmatch(l); m != nil && !layerItem.MatchString(l) {
			out = append(out, m[1])
		}
	}
	return out
}

// LayerDefinedAnchors is every section id a text defines, sorted, each once.
func LayerDefinedAnchors(text string) []string { return layerAnchors(text, false) }

// layerAnchors: plain leaves out a heading whose blanks are not all ASCII.
func layerAnchors(text string, plain bool) []string {
	out := LayerBoldAnchors(text)
	for _, l := range strings.Split(text, "\n") {
		if id, ok := ManifestCheckHeadID(l); ok && (!plain || layerSection.MatchString(l)) {
			out = append(out, id)
		}
	}
	return layerSet(out)
}

func layerSet(s []string) []string {
	slices.Sort(s)
	return slices.Compact(s)
}

// layerWiden puts a space for every blank outside ASCII. What an entry defines is read with it, and what clears an
// entry without it.
func layerWiden(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 0x80 && manifestSpace(r) {
			return ' '
		}
		return r
	}, s)
}

// layerReadings is a text read in two ways. In the first only a space and a tab are blanks; in the second every blank
// is one. A heading that only the second sees can stand before the real one of the same id, so a judgement on "the
// first heading" is made in both, and what either finds is reported.
func layerReadings(text string) [2]string {
	var out [2]string
	for i, to := range []rune{1, ' '} {
		out[i] = strings.Map(func(r rune) rune {
			if manifestSpace(r) && r != ' ' && r != '\t' && r != '\n' {
				return to
			}
			return r
		}, text)
	}
	return out
}

// layerFirsts is the first heading of an id in each reading of a text, plain blanks first; an empty one where a reading
// has none, so what only the second sees counts as a heading with no title too.
func layerFirsts(heads func(string) []LayerHead, text string) func(id string) []LayerHead {
	var each [][]LayerHead
	for _, t := range layerReadings(text) {
		each = append(each, heads(t))
	}
	return func(id string) []LayerHead {
		var out []LayerHead
		for _, hs := range each {
			h, _ := layerHeadFor(hs, id)
			out = append(out, h)
		}
		return out
	}
}

// LayerOutOfBand says whether an id a project defines is one of core's, and what to call it instead. A numeric
// prefix keeps its order in the project's range.
func LayerOutOfBand(id string) (instead string, out bool) {
	digits := id[:len(id)-len(strings.TrimLeft(id, "0123456789"))]
	switch {
	case id == "" || digits == "" && strings.HasPrefix(id, LayerBandAlphaPrefix):
		return "", false
	case digits == "":
		return LayerBandAlphaPrefix + id, true
	}
	n, err := strconv.Atoi(digits)
	if err != nil {
		return "a shorter number from " + strconv.Itoa(LayerBandFloor) + " on", true
	}
	if n >= LayerBandFloor {
		return "", false
	}
	return layerBand(digits) + id[len(digits):], true
}

// layerBand is a number of core's, in digits, moved into the project's range. It is any number of digits long.
func layerBand(digits string) string {
	digits = strings.TrimLeft(digits, "0")
	return "9" + strings.Repeat("0", max(2-len(digits), 0)) + digits
}

var layerFill = strings.Split("the a an of and for to in on this its only gate gates", " ")

// layerSameTitle says whether two normalized titles name one thing: most of their words are shared, or nearly all
// of the shorter one's when that has two at least.
func layerSameTitle(a, b string) bool {
	words := func(s string) []string {
		return layerSet(slices.DeleteFunc(strings.Split(s, " "), func(w string) bool { return w == "" || slices.Contains(layerFill, w) }))
	}
	x, y := words(a), words(b)
	both := 0
	for _, w := range x {
		if slices.Contains(y, w) {
			both++
		}
	}
	least, all := min(len(x), len(y)), len(x)+len(y)-both
	return least > 0 && (10*both >= 6*all || least >= 2 && 4*both >= 3*least)
}

// layerField is the first value of a key in a text's frontmatter, or in the whole of a text whose frontmatter does
// not end.
func layerField(text, key string) string {
	lines := strings.Split(text, "\n")
	if lines[0] != "---" {
		return ""
	}
	for _, l := range lines[1:] {
		if l == "---" {
			break
		}
		if v, ok := strings.CutPrefix(l, key+":"); ok {
			return strings.TrimLeft(v, " \t\v\f\r")
		}
	}
	return ""
}

// layerOpen says whether a text's frontmatter begins and does not end.
func layerOpen(text string) bool {
	lines := strings.Split(text, "\n")
	return lines[0] == "---" && !slices.Contains(lines[1:], "---")
}

// layerKey is the first value of a key at the start of a line.
func layerKey(text, key string) string {
	for _, l := range strings.Split(text, "\n") {
		if v, ok := strings.CutPrefix(l, key+":"); ok {
			return strings.Trim(v, " \t\v\f\r")
		}
	}
	return ""
}

var layerFence = regexp.MustCompile("^" + layerWS + "*```")

// layerUnfenced is the lines outside fenced blocks. A blank outside ASCII before a fence is read three ways: as none,
// as a blank only when it is a no-break space, which is all that the awk of macOS takes, and as a blank whichever it
// is, for another awk. sure keeps the lines that are outside in every reading, for what clears an entry; without it a
// line that is outside in any is kept, for what is held against one.
func layerUnfenced(text string, sure bool) []string {
	lines := strings.Split(text, "\n")
	outside := make([]int, len(lines))
	readings := []string{text, strings.ReplaceAll(text, "\u00a0", " "), layerWiden(text)}
	for _, r := range readings {
		fence := false
		for i, l := range strings.Split(r, "\n") {
			mark := layerFence.MatchString(l)
			fence = fence != mark
			if !fence && !mark {
				outside[i]++
			}
		}
	}
	least := 1
	if sure {
		least = len(readings)
	}
	var out []string
	for i, l := range lines {
		if outside[i] >= least {
			out = append(out, l)
		}
	}
	return out
}

// layerRow is a row of the crosswalk: a retired id and the cells after it.
type layerRow struct {
	ID    string
	Cells []string
}

var layerRowHead = regexp.MustCompile(`^(-+|[yY][oO][uU][rR] ([nN][uU][mM][bB][eE][rR]|[iI][dD]))?$`)

// layerRows is every row of every table outside a fenced block, less headings and rulers. sure is layerUnfenced's, and
// it is for the blanks before a row too; the id and the cells are kept as they are written.
func layerRows(text string, sure bool) []layerRow {
	var out []layerRow
	for _, l := range layerUnfenced(text, sure) {
		cells := strings.Split(l, "|")
		before := cells[0]
		if !sure {
			before = layerWiden(before)
		}
		if len(cells) > 1 && strings.Trim(before, " \t\v\f\r") == "" {
			if id := strings.Trim(cells[1], " \t`*"); !layerRowHead.MatchString(id) {
				out = append(out, layerRow{id, cells[2:]})
			}
		}
	}
	return out
}

// layerVersion is a contract version, from 1 on, written in digits alone; 0 for any other text.
func layerVersion(s string) int { return max(writefmtCount(s), 0) }
