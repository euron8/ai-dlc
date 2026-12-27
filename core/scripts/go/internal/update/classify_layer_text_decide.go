package update

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
)

// classifyLayerBody is a text without its frontmatter; frontmatter that does not end leaves none.
func classifyLayerBody(text string) string {
	rest, ok := strings.CutPrefix(text, "---\n")
	if !ok {
		return text
	}
	for rest != "" {
		line, after, _ := strings.Cut(rest, "\n")
		if rest = after; line == "---" {
			return rest
		}
	}
	return ""
}

// classifyLayerCorePath is where the release keeps the file a layer entry names.
func classifyLayerCorePath(target string) string {
	if strings.HasPrefix(target, "team-roles/") {
		return "core/" + target
	}
	return "core/skills/ai-dlc/" + target
}

// classifyLayerTarget is the file an override stands on: the first one its shadows: names. "" when the first
// part names none.
func classifyLayerTarget(shadows string) string {
	file, _, _ := strings.Cut(shadows, "#")
	file, _, _ = strings.Cut(file, ",")
	return strings.ReplaceAll(file, " ", "")
}

// classifyLayerParts is the parts of a shadows: or extends: value as layer-drift.sh reads them. The awk of macOS cuts
// the text at a line end as at a comma, so an escaped line end opens another part. Each part is then a file, a tab and
// an anchor on one line, read back up to its first tab: a tab in the file's name ends the name there. The text ends at
// a NUL.
func classifyLayerParts(value string) (out []checks.LayerPart) {
	read, _, _ := strings.Cut(checks.LayerUnescape(value), "\x00")
	text := strings.NewReplacer("\n", ",", `\`, `\\`).Replace(read) // LayerShadowParts reads escapes too
	for _, p := range checks.LayerShadowParts(text) {
		file, words, _ := strings.Cut(p.File+"\t"+p.Anchor, "\t")
		out = append(out, checks.LayerPart{File: file, Anchor: words})
	}
	return out
}

// classifyLayerSpelled is false for an entry whose shadows: or extends: is no UTF-8, as it stands or with its escapes read.
func classifyLayerSpelled(text string) bool {
	return utf8.ValidString(checks.LayerUnescape(checks.LayerField(text, "shadows"))) && utf8.ValidString(checks.LayerUnescape(checks.LayerField(text, "extends")))
}

// classifyLayerSought is the words an anchor is looked for by: its escapes are read once more, as the shell reads them
// there, and a line end among them is a blank.
func classifyLayerSought(anchor string) string {
	return strings.ReplaceAll(checks.LayerUnescape(anchor), "\n", " ")
}

// classifyLayerHook is the file an extension's hooks: names, or "". A blank before it is no part of the name in one
// locale and is in the other; it is taken off, so that the entry is judged and not passed over.
func classifyLayerHook(text string) string {
	if f := base.FieldsAwk(strings.TrimLeftFunc(checks.LayerField(text, "hooks"), base.IsSpaceEither)); len(f) > 0 {
		return f[0]
	}
	return ""
}

// classifyLayerDigest is the key a verdict is recorded under: git's blob id of the two blob ids, a line each. It
// moves when the entry moves and when the core file does. Registers on disk rest on it.
func classifyLayerDigest(entry, core string) string {
	return projBlobID([]byte(entry + "\n" + core + "\n"))
}

// classifyLayerSection is the section under a heading, without the blank lines it ends in: a section that
// follows it is no change of it.
func classifyLayerSection(text, heading string) (string, bool) {
	s, ok := SectText([]byte(text), classifyLayerSought(heading))
	return strings.TrimRight(string(s), "\n"), ok
}

// classifyLayerHead is one heading that defines a number. Prefix is the line up to where a label goes; "" when
// a label written there would not be read back.
type classifyLayerHead struct {
	Line             int
	Space, ID, Title string
	Raw, Prefix      string
	Labelled         bool
}

var (
	classifyLayerNumbered = regexp.MustCompile(checks.ManifestCheckHead)
	classifyLayerLabel    = regexp.MustCompile(`(?:\[ext:[A-Za-z0-9_.-]+\]|\[core\])[ \t]*`)
	classifyLayerProse    = regexp.MustCompile(`^(#{2,4})[ \t]+(.*)$`)
	classifyLayerAnchor   = regexp.MustCompile(`^(?:Check[ \t]+)?(?:[0-9]+[a-z-]*|[A-Z]{1,3}[0-9]*)[ \t]*(?:\.|—)[ \t]*`)
	classifyLayerAnyHead  = regexp.MustCompile(`^(#{2,6})[ \t]+(.*)$`)
)

// classifyLayerHeads is every heading of a text that defines a check or rule number, in order. It is the one
// reader of them: what defines a number here has its title, its label and its line from here too.
func classifyLayerHeads(text string) []classifyLayerHead {
	var out []classifyLayerHead
	for i, l := range strings.Split(text, "\n") {
		h := classifyLayerHead{Line: i + 1, Space: ClassifySpaceCheck, Raw: l, Labelled: classifyLayerLabel.MatchString(l)}
		rest := ""
		if m := classifyLayerNumbered.FindStringSubmatchIndex(l); m != nil {
			h.ID, rest = l[m[2]:m[3]], l[m[1]:]
			h.Prefix = l[:len(l)-len(base.TrimLeftSpaceC(rest))]
		} else if ids := checks.LayerBoldAnchors(l); len(ids) > 0 {
			h.ID = ids[0]
			_, rest, _ = strings.Cut(l, h.ID+".")
		} else if rules := checks.LayerRuleHeads(classifyLayerPlain(l)); len(rules) > 0 {
			h.Space, h.ID, h.Title = ClassifySpaceRule, rules[0].ID, rules[0].Title
			_, after, _ := strings.Cut(classifyLayerPlain(l), "Rule")
			after = base.TrimLeftSpaceC(base.TrimLeftSpaceC(after)[len(h.ID):])
			if !strings.HasPrefix(after, "[") {
				// the plain line has as many characters as the line, and not as many bytes
				h.Prefix = l
				for range utf8.RuneCountInString(after) {
					_, n := utf8.DecodeLastRuneInString(h.Prefix)
					h.Prefix = h.Prefix[:len(h.Prefix)-n]
				}
			}
			out = append(out, h)
			continue
		} else {
			continue
		}
		h.Title = sectNorm(classifyLayerLabel.ReplaceAllString(rest, ""))
		out = append(out, h)
	}
	return out
}

// classifyLayerPlain is a line with a space for every character that is a blank in some locale.
func classifyLayerPlain(line string) string {
	return strings.Map(func(r rune) rune {
		if base.IsSpaceEither(r) {
			return ' '
		}
		return r
	}, line)
}

// classifyLayerFirst is the first heading of each number of a space.
func classifyLayerFirst(heads []classifyLayerHead, space string) map[string]classifyLayerHead {
	out := map[string]classifyLayerHead{}
	for _, h := range heads {
		if _, had := out[h.ID]; !had && h.Space == space {
			out[h.ID] = h
		}
	}
	return out
}

// classifyLayerSorted is the keys of a map in byte order.
func classifyLayerSorted[V any](m map[string]V) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// classifyLayerTitle is a heading's words with its number and its label taken off, and how deep it stands.
type classifyLayerTitle struct {
	Depth int
	Title string
}

func classifyLayerTitleOf(line string) (t classifyLayerTitle, bare string, ok bool) {
	m := classifyLayerProse.FindStringSubmatch(line)
	if m == nil {
		return t, "", false
	}
	words := classifyLayerAnchor.ReplaceAllString(classifyLayerLabel.ReplaceAllString(m[2], ""), "")
	t = classifyLayerTitle{len(m[1]), sectNorm(words)}
	return t, m[2], t.Title != ""
}

// classifyLayerTitles is the titles of every heading of a text, sorted, each once.
func classifyLayerTitles(text string) []string {
	var out []string
	for _, l := range strings.Split(text, "\n") {
		if t, _, ok := classifyLayerTitleOf(l); ok {
			out = append(out, t.Title)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// classifyLayerProseTitles is the headings of an entry that its numbers do not already answer for: one with a
// number's title, and one that opens with a number the entry defines, are left out.
func classifyLayerProseTitles(text string) []classifyLayerTitle {
	numbered := classifyLayerFirst(classifyLayerHeads(text), ClassifySpaceCheck)
	owned := func(bare, title string) bool {
		plain := bare
		if after, is := strings.CutPrefix(bare, "Check"); is && after != "" && base.IsSpaceC(after[0]) {
			plain = base.TrimLeftSpaceC(after)
		}
		for id, h := range numbered {
			for _, s := range []string{bare, plain} {
				rest, is := strings.CutPrefix(s, id)
				if is && (rest == "" || !base.IsAlnumC(rest[0])) || h.Title == title {
					return true
				}
			}
		}
		return false
	}
	var out []classifyLayerTitle
	for _, l := range strings.Split(text, "\n") {
		if t, bare, ok := classifyLayerTitleOf(l); ok && !owned(bare, t.Title) && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	slices.SortFunc(out, func(a, b classifyLayerTitle) int {
		if a.Depth != b.Depth {
			return a.Depth - b.Depth
		}
		return strings.Compare(a.Title, b.Title)
	})
	return out
}

// classifyLayerTicks is the words a text puts between backticks, three to sixty characters long, in small letters,
// sorted, each once.
func classifyLayerTicks(text string) []string {
	var out []string
	for _, l := range strings.Split(text, "\n") {
		parts := strings.Split(l, "`")
		for i := 1; i < len(parts)-1; i++ {
			p := parts[i]
			if n := utf8.RuneCountInString(p); len(p) >= 3 && n <= 60 {
				out = append(out, "`"+base.LowerASCII(p)+"`")
				i++ // its closing backtick opens nothing
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

var (
	classifyLayerScope = regexp.MustCompilePOSIX(`(surrounding|rest of the|remainder of the|every other part of|other parts of|rest of this) ?[a-z0-9 ]{0,20}(section|check|rule|clause).{0,250}`)
	classifyLayerClaim = regexp.MustCompile(`unchanged|untouched|still governs?|still applies|still holds?|remains in force|survives?|is core's`)
	classifyLayerGaps  = regexp.MustCompile(` +`)
)

// classifyLayerAsserts says whether a body claims that the rest of what it replaces still stands. It is read as one
// line: the claim is often broken over two.
func classifyLayerAsserts(body string) bool {
	flat := classifyLayerGaps.ReplaceAllString(strings.ReplaceAll(base.LowerASCII(body), "\n", " "), " ")
	return slices.ContainsFunc(classifyLayerScope.FindAllString(flat, -1), classifyLayerClaim.MatchString)
}

// classifyLayerUnclaimed is the headings of an override's body that no anchor of it reaches, of the levels its
// anchors do reach. A body that repeats no anchor's heading is one anchor's text as a whole.
func classifyLayerUnclaimed(body string, parts []checks.LayerPart) []string {
	type span struct{ first, last int }
	var spans []span
	for _, p := range parts {
		if first, last, ok := SectSpan([]byte(body), classifyLayerSought(p.Anchor)); ok && p.Anchor != "" {
			spans = append(spans, span{first, last})
		}
	}
	type head struct {
		level int
		text  string
	}
	var loose []head
	claimed := map[int]bool{}
	for i, l := range strings.Split(body, "\n") {
		m := classifyLayerAnyHead.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		at := i + 1
		switch {
		case slices.ContainsFunc(spans, func(s span) bool { return s.first == at }):
			claimed[len(m[1])] = true
		case !slices.ContainsFunc(spans, func(s span) bool { return s.first <= at && at <= s.last }):
			loose = append(loose, head{len(m[1]), m[2]})
		}
	}
	var out []string
	for _, h := range loose {
		if claimed[h.level] {
			out = append(out, h.text)
		}
	}
	return out
}

// classifyLayerLine is a detail as one line of a row: a character that ends a line or a field is a space.
func classifyLayerLine(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r >= 0x7F && r < 0xA0 || r == 0x2028 || r == 0x2029 {
			return ' '
		}
		return r
	}, s)
}

// classifyLayerTrim is a line as evidence is compared: its tabs spaces, its ends bare.
func classifyLayerTrim(s string) string { return base.TrimSpaceC(strings.ReplaceAll(s, "\t", " ")) }

// classifyLayerQuotes says whether a line that a verdict quotes is a whole line of a text, and says enough to
// show the text was open: twenty characters, ten of them letters or digits, and no heading.
func classifyLayerQuotes(line, text string) bool {
	line = classifyLayerTrim(strings.NewReplacer("\r", " ", "\n", " ").Replace(line))
	bare := strings.TrimLeft(line, "#")
	plain := 0
	for i := 0; i < len(line); i++ {
		if base.IsAlnumC(line[i]) {
			plain++
		}
	}
	switch {
	case plain < 10 || utf8.RuneCountInString(line) < 20 || strings.IndexByte(line, 0) >= 0,
		bare != line && strings.HasPrefix(bare, " "),
		strings.TrimFunc(line, base.IsSpaceEither) != line: // its ends are bare in one locale and not in the other
		return false
	}
	return slices.ContainsFunc(strings.Split(text, "\n"), func(l string) bool { return classifyLayerTrim(l) == line })
}

// classifyLayerMoved is the lines a patch without context took away or put in, their marks off.
func classifyLayerMoved(patch string) string {
	var out []string
	in := false
	for _, l := range strings.Split(patch, "\n") {
		switch {
		case strings.HasPrefix(l, "@@"):
			in = true
		case strings.HasPrefix(l, "diff --git "):
			in = false
		case in && l != "" && (l[0] == '-' || l[0] == '+'):
			out = append(out, l[1:])
		}
	}
	return strings.Join(out, "\n")
}

// classifyLayerHeaded says whether a line is a heading for any reader of one: any blank may follow its marks.
func classifyLayerHeaded(line string) bool {
	rest := strings.TrimLeft(line, "#")
	marks := len(line) - len(rest)
	next, _ := utf8.DecodeRuneInString(rest)
	return 2 <= marks && marks <= 6 && rest != "" && base.IsSpaceEither(next)
}
