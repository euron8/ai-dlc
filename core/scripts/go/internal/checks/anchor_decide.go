package checks

import (
	"strconv"
	"strings"
	"unicode/utf8"

	regexp "ai-dlc/internal/base/lazyre"
)

// The decisions of `check locked-anchor`: where a story's locked-requirement blocks are, what each cites,
// which part of the cited artifact a citation names, and whether a block's bullets are there.

// AnchorVerb is the verb's name after the program.
const AnchorVerb = "check locked-anchor"

// anchorBlank is every character read as a blank, written as a character class body. The list is closed:
// a character not on it is no blank.
const anchorBlank = `\t\n\x0b\f\r \x1c-\x1f\x{85}\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}`

func anchorIsBlank(r rune) bool {
	switch {
	case r >= '\t' && r <= '\r', r == ' ', r >= 0x1c && r <= 0x1f, r == 0x85, r == 0xa0, r == 0x1680,
		r >= 0x2000 && r <= 0x200a, r == 0x2028, r == 0x2029, r == 0x202f, r == 0x205f, r == 0x3000:
		return true
	}
	return false
}

// anchorIsMark says whether a character outside ASCII is one of the marks an author types beside a word and
// that belongs to no word: the dashes, the curly and angle quotes, the ellipsis, the bullets, the arrows,
// the section, paragraph and dagger signs, the copyright, registered and trade mark signs, the degree sign
// and the common signs of arithmetic and comparison. The list is closed.
func anchorIsMark(r rune) bool {
	switch {
	case r >= 0x2010 && r <= 0x2015, r == 0x2212, // dashes, the minus
		r >= 0x2018 && r <= 0x201f, r == 0xab, r == 0xbb, r == 0x2039, r == 0x203a, // quotes
		r == 0x2026,                                      // the ellipsis
		r == 0x2022, r == 0xb7, r == 0x2023, r == 0x25e6, // bullets
		r >= 0x2190 && r <= 0x2194, r == 0x21d0, r == 0x21d2, r == 0x21d4, // arrows
		r == 0xa7, r == 0xb6, r == 0x2020, r == 0x2021, // section, paragraph, daggers
		r == 0xa9, r == 0xae, r == 0x2122, r == 0xb0, // copyright, registered, trade mark, degree
		r == 0xd7, r == 0xf7, r == 0xb1, r == 0x2260, r == 0x2264, r == 0x2265, r == 0x2248: // arithmetic, comparison
		return true
	}
	return false
}

// anchorLineEnd says whether a character ends a line.
func anchorLineEnd(r rune) bool {
	switch r {
	case '\n', '\v', '\f', 0x1c, 0x1d, 0x1e, 0x85, 0x2028, 0x2029:
		return true
	}
	return false
}

// AnchorLines cuts a text into its lines. A carriage return, alone or before a newline, ends a line as a
// newline does; so do the vertical tab, the form feed, the three information separators, the next-line
// character and the two Unicode line separators. A closing line end opens no further line.
func AnchorLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	var lines []string
	start := 0
	for i, r := range text {
		if anchorLineEnd(r) {
			lines = append(lines, text[start:i])
			start = i + utf8.RuneLen(r)
		}
	}
	if start < len(text) {
		lines = append(lines, text[start:])
	}
	return lines
}

func anchorWordASCII(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// The three answers to a question a character outside ASCII can leave open.
const (
	anchorNo = iota
	anchorYes
	anchorDoubt
)

// anchorEdge says whether a word ends where rest begins: at the end of the text, or before a character that
// belongs to no word. A character outside ASCII that is no listed blank and no listed mark is not judged:
// the answer is doubt.
func anchorEdge(rest string) int {
	if rest == "" {
		return anchorYes
	}
	if rest[0] < 0x80 {
		if anchorWordASCII(rest[0]) {
			return anchorNo
		}
		return anchorYes
	}
	if r, _ := utf8.DecodeRuneInString(rest); anchorIsBlank(r) || anchorIsMark(r) {
		return anchorYes
	}
	return anchorDoubt
}

const anchorSentinel = "LOCKED_REQUIREMENTS"

// anchorOpens says whether a line opens a block: `<!--`, spaces or tabs, the sentinel word, bare or with
// `_BEGIN`, ending as a word there.
func anchorOpens(line string) int {
	rest, ok := strings.CutPrefix(line, "<!--")
	if !ok {
		return anchorNo
	}
	rest, ok = strings.CutPrefix(strings.TrimLeft(rest, " \t"), anchorSentinel)
	if !ok {
		return anchorNo
	}
	if after, begin := strings.CutPrefix(rest, "_BEGIN"); begin {
		return anchorEdge(after)
	}
	return anchorEdge(rest)
}

// anchorCloses says whether a line closes a block: an optional `<!--`, then either `END`, a blank, and the
// word LOCKED somewhere after, or the sentinel word with `_END` ending as a word there; then `-->` and
// nothing but spaces and tabs.
func anchorCloses(line string) int {
	body, ok := strings.CutSuffix(strings.TrimRight(line, " \t"), "-->")
	if !ok {
		return anchorNo
	}
	if rest, cut := strings.CutPrefix(body, "<!--"); cut {
		body = strings.TrimLeft(rest, " \t")
	}
	if rest, cut := strings.CutPrefix(body, "END"); cut {
		if after := strings.TrimLeft(rest, " \t"); after != rest && strings.Contains(after, "LOCKED") {
			return anchorYes
		}
	}
	if rest, cut := strings.CutPrefix(body, anchorSentinel+"_END"); cut {
		return anchorEdge(rest) // at its end the `-->` follows
	}
	return anchorNo
}

// AnchorBlocksOf finds the blocks of a text. bodies are the lines strictly between each opener and its
// closer, joined by newlines; openers counts the line each block opened at, from 1. dangling are the lines
// of openers that met another opener or the end before a closer. doubt are the lines that could not be
// told from an opener or a closer; with any, the other three are nil.
func AnchorBlocksOf(text string) (bodies []string, dangling, doubt []int) {
	lines := AnchorLines(text)
	opens := make([]bool, len(lines))
	closes := make([]bool, len(lines))
	for i, l := range lines {
		o, c := anchorOpens(l), anchorCloses(l)
		if o == anchorDoubt || c == anchorDoubt {
			doubt = append(doubt, i+1)
		}
		opens[i], closes[i] = o == anchorYes, c == anchorYes
	}
	if doubt != nil {
		return nil, nil, doubt
	}
	for i := 0; i < len(lines); i++ {
		if !opens[i] {
			continue
		}
		j := i + 1
		for j < len(lines) && !closes[j] && !opens[j] {
			j++
		}
		if j < len(lines) && closes[j] {
			bodies = append(bodies, strings.Join(lines[i+1:j], "\n"))
			i = j
			continue
		}
		dangling = append(dangling, i+1)
	}
	return bodies, dangling, nil
}

var (
	anchorFullTextRE = regexp.MustCompile(`^[` + anchorBlank + `]*full_text_source:[` + anchorBlank + `]*([^` + anchorBlank + `]+)[` + anchorBlank + `]*$`)
	anchorCtxRE      = regexp.MustCompile(`^[` + anchorBlank + `]*requires_context:[` + anchorBlank + `]*[^` + anchorBlank + `]`)
	anchorCtxCiteRE  = regexp.MustCompile(`^[` + anchorBlank + `]*requires_context:[` + anchorBlank + `]*([^` + anchorBlank + `]+)[` + anchorBlank + `]*$`)
	anchorBulletRE   = regexp.MustCompile(`^[` + anchorBlank + `]*[-*][` + anchorBlank + `]+(.*[^` + anchorBlank + `])[` + anchorBlank + `]*$`)
	anchorKeyRE      = regexp.MustCompile(`^[` + anchorBlank + `]*(full_text_source|requires_context|Source)[` + anchorBlank + `]*:`)
	anchorHeadingRE  = regexp.MustCompile(`^(#{1,6})[` + anchorBlank + `]`)
	anchorBlanksRE   = regexp.MustCompile(`[` + anchorBlank + `]+`)
	anchorIndexRE    = regexp.MustCompile(`locked_requirements_fidelity:[` + anchorBlank + `]*index|condensed index|indexing, not weakening`)
)

// AnchorBlock is what one block says.
type AnchorBlock struct {
	Sources  []string // the full_text_source values, in order
	Pointers []string // the requires_context values that are one word, in order
	HasCtx   bool     // a requires_context line with any value is there
	Bullets  []string // the requirement bullets: bullets that are no key line
}

// AnchorBlockOf reads a block's body.
func AnchorBlockOf(body string) AnchorBlock {
	var b AnchorBlock
	for _, l := range AnchorLines(body) {
		if m := anchorFullTextRE.FindStringSubmatch(l); m != nil {
			b.Sources = append(b.Sources, m[1])
		}
		if m := anchorCtxCiteRE.FindStringSubmatch(l); m != nil {
			b.Pointers = append(b.Pointers, m[1])
		}
		if anchorCtxRE.MatchString(l) {
			b.HasCtx = true
		}
		if m := anchorBulletRE.FindStringSubmatch(l); m != nil && !anchorKeyRE.MatchString(m[1]) {
			b.Bullets = append(b.Bullets, m[1])
		}
	}
	return b
}

// AnchorCollapse writes every run of blanks as one space and drops the blanks at both ends.
func AnchorCollapse(s string) string {
	return strings.Trim(anchorBlanksRE.ReplaceAllString(s, " "), " ")
}

// AnchorSplitCite cuts a citation into its artifact and its anchor: backticks at both ends dropped, then cut
// at the last `#`, or with none at the last `:`. The anchor is "" when it holds neither.
func AnchorSplitCite(cite string) (artifact, anchor string) {
	cite = strings.Trim(cite, "`")
	if i := strings.LastIndexByte(cite, '#'); i >= 0 {
		return cite[:i], cite[i+1:]
	}
	if i := strings.LastIndexByte(cite, ':'); i >= 0 {
		return cite[:i], cite[i+1:]
	}
	return cite, ""
}

func anchorDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// anchorNumber reads digits as a line number; one too large for a number is the largest there is, which is
// past every end.
func anchorNumber(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// anchorRangeDoubt says whether an anchor might be a line range written in digits outside ASCII: two parts
// around one `-`, holding nothing of ASCII but digits and at least one character outside it.
func anchorRangeDoubt(anchor string) bool {
	if strings.Count(anchor, "-") != 1 {
		return false
	}
	wide := false
	for i := 0; i < len(anchor); i++ {
		c := anchor[i]
		switch {
		case c >= 0x80:
			wide = true
		case c == '-' || c >= '0' && c <= '9':
		default:
			return false
		}
	}
	return wide
}

// AnchorWindow is the part of an artifact an anchor names. A line range `<from>-<to>` names those lines,
// and none when it runs past the end. Any other anchor names, for each heading line holding it, that line
// down to the next heading as deep or less deep; with no such heading, for each line holding it, that line
// down to the next heading of any depth. ok is false when the anchor names nothing. doubt is true when the
// anchor could not be read.
func AnchorWindow(source, anchor string) (window string, ok, doubt bool) {
	lines := AnchorLines(source)
	if i := strings.IndexByte(anchor, '-'); i >= 0 && anchorDigits(anchor[:i]) && anchorDigits(anchor[i+1:]) {
		lo, hi := anchorNumber(anchor[:i]), anchorNumber(anchor[i+1:])
		if lo < 1 || lo > hi || hi > len(lines) {
			return "", false, false
		}
		return strings.Join(lines[lo-1:hi], "\n"), true, false
	}
	if anchorRangeDoubt(anchor) {
		return "", false, true
	}
	depthOf := func(l string) int {
		if m := anchorHeadingRE.FindStringSubmatch(l); m != nil {
			return len(m[1])
		}
		return 0
	}
	var hits, headings []int
	for i, l := range lines {
		if strings.Contains(l, anchor) {
			hits = append(hits, i)
			if depthOf(l) > 0 {
				headings = append(headings, i)
			}
		}
	}
	if hits == nil {
		return "", false, false
	}
	if headings != nil {
		hits = headings
	}
	var sections []string
	for _, i := range hits {
		depth := depthOf(lines[i])
		end := len(lines)
		for j := i + 1; j < len(lines); j++ {
			if d := depthOf(lines[j]); d > 0 && (depth == 0 || d <= depth) {
				end = j
				break
			}
		}
		sections = append(sections, strings.Join(lines[i:end], "\n"))
	}
	return strings.Join(sections, "\n"), true, false
}

// AnchorSprint is the sprint an anchor names: the digits of its first `LR-S<digits>-` that opens a word.
// ok is false when it names none; doubt is true when a character outside ASCII leaves that open.
func AnchorSprint(anchor string) (sprint string, ok, doubt bool) {
	for from := 0; ; {
		i := strings.Index(anchor[from:], "LR-S")
		if i < 0 {
			return "", false, false
		}
		at := from + i
		from = at + 1
		rest := anchor[at+4:]
		if rest != "" && rest[0] >= 0x80 {
			return "", false, true
		}
		n := 0
		for n < len(rest) && rest[n] >= '0' && rest[n] <= '9' {
			n++
		}
		if n == 0 || n >= len(rest) {
			continue
		}
		if rest[n] >= 0x80 {
			return "", false, true
		}
		if rest[n] != '-' {
			continue
		}
		if at > 0 {
			prev, _ := utf8.DecodeLastRuneInString(anchor[:at])
			if prev >= 0x80 && !anchorIsBlank(prev) && !anchorIsMark(prev) {
				return "", false, true
			}
			if prev < 0x80 && anchorWordASCII(byte(prev)) {
				continue
			}
		}
		return rest[:n], true, false
	}
}

// anchorFold writes a text in small letters for a comparison blind to case: the ASCII capitals, and the
// four characters outside ASCII that read as `s`, `k` and `i`.
func anchorFold(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'A' && r <= 'Z':
			r += 'a' - 'A'
		case r == 0x17f:
			r = 's'
		case r == 0x212a:
			r = 'k'
		case r == 0x130 || r == 0x131:
			r = 'i'
		}
		b.WriteRune(r)
	}
	return b.String()
}

// AnchorIsIndex says whether an artifact declares itself an index and not the verbatim record.
func AnchorIsIndex(source string) bool { return anchorIndexRE.MatchString(anchorFold(source)) }

// anchorBase is a path's last part.
func anchorBase(p string) string {
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[i+1:]
	}
	return p
}

// anchorParent is the directory above a directory given without a closing slash; the root is its own.
func anchorParent(d string) string {
	i := strings.LastIndexByte(d, '/')
	switch {
	case i < 0:
		return d
	case i == 0:
		return "/"
	}
	return d[:i]
}

// AnchorCandidates lists where a cited artifact is looked for, in order. storyDir is the story's directory
// and cwd where the caller stands, both absolute. An absolute citation is looked for where it says. Any
// other: when the anchor names a sprint, first as `s<sprint>/<last part>` in the story's directory and the
// five above it; then as cited from the story's directory; as cited from where the caller stands; and by
// its last part in the story's directory and the five above it.
func AnchorCandidates(cited, storyDir, cwd, sprint string) []string {
	join := func(d, rest string) string {
		if d == "/" {
			return "/" + rest
		}
		return d + "/" + rest
	}
	if strings.HasPrefix(cited, "/") {
		return []string{cited}
	}
	var c []string
	climb := func(rest string) {
		d := storyDir
		for i := 0; i < 6; i++ {
			c = append(c, join(d, rest))
			up := anchorParent(d)
			if up == d {
				break
			}
			d = up
		}
	}
	if sprint != "" {
		climb("s" + sprint + "/" + anchorBase(cited))
	}
	c = append(c, join(storyDir, cited), join(cwd, cited))
	climb(anchorBase(cited))
	return c
}

// anchorSnippet is a bullet as a message shows it: whole up to eighty characters, cut at seventy-seven
// with three dots past that.
func anchorSnippet(s string) string {
	if utf8.RuneCountInString(s) <= 80 {
		return s
	}
	return string([]rune(s)[:77]) + "..."
}
