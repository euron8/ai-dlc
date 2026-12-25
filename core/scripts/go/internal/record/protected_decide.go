package record

import (
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"ai-dlc/internal/base"
)

// ProtectedSet is the list of paths that must be loaded verbatim: the core patterns and exclusions, plus the
// consumer's. The patterns are shell case patterns: a star crosses a slash.
type ProtectedSet struct {
	Root               string // the project root, taken off a path that still holds it
	Patterns, Excludes []string
	BadFile            string // the consumer's file when it is malformed: every path is then protected
}

// ProtectedPath is a normalised path. Excluded is judged on the path as it stood in the project, before
// Norm lost the directories in front of its root segment.
type ProtectedPath struct {
	Norm     string
	Excluded bool
}

// protectedDocs is the directory of the two protected documents. It is joined here so that no whole path of a
// document stands in this file.
const protectedDocs = "docs" + "/"

func protectedCore(root string) ProtectedSet {
	return ProtectedSet{
		Root: root,
		Patterns: []string{
			".claude/skills/ai-dlc/*",
			".claude/skills/ai-dlc-setup/SKILL.md",
			".claude/team-roles/*.md",
			".claude/schemas/*.json",
			"CLAUDE.md",
			"*/CLAUDE.md",
			"SKILL.md",
			protectedDocs + "coding-conventions.md",
			protectedDocs + "escalations/pending.md",
			OutputName + "/pipeline-snapshot.md",
			OutputName + "/audit-anchors.md",
			OutputName + "/implementation-artifacts/gate-log.md",
			OutputName + "/implementation-artifacts/sprint-status.yaml",
			OutputName + "/planning-artifacts/sprint-status.yaml",
			// Story files wherever they sit: any stories directory, at any depth.
			"*/stories/*.md",
		},
		Excludes: []string{
			"*.archive.*",
			"*-archive.md",
			"*-archive-*.md",
			"*-history.md",
			"*/pre-ai-dlc/*",
			"*/node_modules/*",
		},
	}
}

// protectedExtend adds the consumer's file to the set. A malformed file leaves the core lists as they are and
// is named in BadFile. A file that is not UTF-8 text, that spells half a surrogate pair or that nests deeper than
// jq reads is malformed.
func protectedExtend(s ProtectedSet, file string, data []byte) ProtectedSet {
	bad := s
	bad.BadFile = file
	var doc map[string]any
	if !utf8.Valid(data) || protectedHalfPair(data) || protectedTooDeep(data) || json.Unmarshal(data, &doc) != nil || doc == nil {
		return bad
	}
	more, ok := protectedList(doc["protected_paths"])
	if !ok {
		return bad
	}
	less, ok := protectedList(doc["excluded_paths"])
	if !ok {
		return bad
	}
	s.Patterns = append(append([]string{}, s.Patterns...), more...)
	s.Excludes = append(append([]string{}, s.Excludes...), less...)
	return s
}

// protectedHalfPair says whether a JSON text spells one half of a surrogate pair without the other.
func protectedHalfPair(data []byte) bool {
	unit := func(i int) (rune, bool) {
		if i+6 > len(data) || data[i] != 0x5C || data[i+1] != 0x75 {
			return 0, false
		}
		v, err := strconv.ParseUint(string(data[i+2:i+6]), 16, 16)
		return rune(v), err == nil
	}
	for i := 0; i < len(data); i++ {
		if data[i] != 0x5C {
			continue
		}
		u, ok := unit(i)
		if !ok {
			i++ // another escape: the byte after the backslash is its own
			continue
		}
		i += 5
		if !utf16.IsSurrogate(u) {
			continue
		}
		low, ok := unit(i + 1)
		if !ok || utf16.DecodeRune(u, low) == utf8.RuneError {
			return true
		}
		i += 6
	}
	return false
}

// protectedDepth is how many places jq has for what is open at once: an array takes one, an object two, itself and
// its key.
const protectedDepth = 256

// protectedTooDeep says whether a JSON text nests deeper than jq reads, so that the hook refuses the file.
func protectedTooDeep(data []byte) bool {
	open, text := 0, false
	for i := 0; i < len(data); i++ {
		switch c := data[i]; {
		case text && c == 0x5C:
			i++ // the byte after a backslash never ends the text
		case c == 0x22:
			text = !text
		case text:
		case c == 0x5B || c == 0x7B:
			if open >= protectedDepth {
				return true
			}
			open++
			if c == 0x7B {
				open++
			}
		case c == 0x5D:
			open--
		case c == 0x7D:
			open -= 2
		}
	}
	return false
}

// protectedList reads one key: absent, null and false are no patterns; anything but a list of texts is
// malformed, and so is a text holding a NUL byte. A text of several lines is a pattern a line; an empty one is
// none.
func protectedList(v any) ([]string, bool) {
	if v == nil || v == false {
		return nil, true
	}
	list, ok := v.([]any)
	if !ok {
		return nil, false
	}
	var out []string
	for _, e := range list {
		text, ok := e.(string)
		if !ok || strings.IndexByte(text, 0) >= 0 {
			return nil, false
		}
		for _, p := range strings.Split(text, "\n") {
			if p != "" {
				out = append(out, p)
			}
		}
	}
	return out, true
}

// roots are the first directories the patterns name literally, in the patterns' order. A name holding blanks is
// the words between them, as the hook reads its list of roots.
func (s ProtectedSet) roots() []string {
	var out []string
	seen := map[string]bool{}
	for _, p := range s.Patterns {
		seg, _, nested := strings.Cut(p, "/")
		if !nested || strings.ContainsAny(seg, "*?") {
			continue
		}
		for _, w := range base.FieldsBlank(seg) {
			if !seen[w] {
				seen[w] = true
				out = append(out, w)
			}
		}
	}
	return out
}

// Normalize is the one spelling of a path that every caller compares: everything before the last known root
// segment is cut, so that a path in another worktree and a path through a linked directory read alike.
// A path holding a NUL byte is left whole: it is excluded by nothing and protected.
func (s ProtectedSet) Normalize(path string) ProtectedPath {
	if strings.IndexByte(path, 0) >= 0 {
		return ProtectedPath{Norm: path}
	}
	p := strings.TrimPrefix(path, "./")
	var out ProtectedPath
	rel := s.inProject(p)
	// A path outside the project is not judged here: a directory above it could exclude it by its name.
	if !strings.HasPrefix(rel, "/") && !strings.HasPrefix(rel, "../") && !strings.Contains(rel, "/../") && rel != ".." {
		out.Excluded = protectedAny(s.Excludes, rel)
	}
	for _, seg := range s.roots() {
		if i := strings.LastIndex(p, "/"+seg+"/"); i >= 0 {
			p = p[i+1:]
			break
		}
	}
	out.Norm = s.inProject(p)
	return out
}

func (s ProtectedSet) inProject(p string) string {
	if s.Root == "" {
		return p
	}
	return strings.TrimPrefix(p, s.Root+"/")
}

// Excluded says whether an exclusion lets the path be consolidated. With a malformed consumer file nothing is.
func (s ProtectedSet) Excluded(path string) bool {
	return s.BadFile == "" && s.excluded(s.Normalize(path))
}

func (s ProtectedSet) excluded(n ProtectedPath) bool {
	return strings.IndexByte(n.Norm, 0) < 0 && (n.Excluded || protectedAny(s.Excludes, n.Norm))
}

// Protected says whether the path must be loaded verbatim. With a malformed consumer file every path is.
func (s ProtectedSet) Protected(path string) bool { return s.protected(s.Normalize(path)) }

func (s ProtectedSet) protected(n ProtectedPath) bool {
	if s.BadFile != "" || strings.IndexByte(n.Norm, 0) >= 0 {
		return true
	}
	if s.excluded(n) {
		return false
	}
	spans := strings.ContainsAny(n.Norm, "*?")
	for _, pattern := range s.Patterns {
		switch {
		case protectedGlob(pattern, n.Norm):
			return true
		// A directory that holds protected rulebook files. Only under .claude: reading a whole artifact
		// directory is a legitimate consolidation.
		case strings.HasPrefix(pattern, ".claude/") && strings.HasPrefix(pattern, n.Norm+"/"):
			return true
		// The path is itself a pattern and covers a protected file.
		case spans && protectedGlob(n.Norm, pattern):
			return true
		}
	}
	return false
}

// protectedNotLines are the kinds of file a Read does not address by line.
var protectedNotLines = []string{".png", ".jpg", ".jpeg", ".gif", ".webp", ".pdf", ".ipynb"}

// protectedWholeDirs are the installed directories whose every file a Read must deliver whole.
var protectedWholeDirs = []string{
	OutputName + "/",
	".claude/skills/", ".claude/team-roles/", ".claude/schemas/", ".claude/agents/", ".claude/rules/",
	".claude/hooks/", ".claude/commands/",
}

// WholeRead says whether a Read of the path must deliver the file itself: every protected path, everything in
// the state directory and in the installed directories, and the same inside an agent's worktree. The archive
// exclusions do not apply to those directories, because a Read that was asked for still returns the file.
func (s ProtectedSet) WholeRead(path string) bool {
	n := s.Normalize(path)
	if rest, ok := strings.CutPrefix(n.Norm, ".claude/worktrees/"); ok {
		if _, inside, ok := strings.Cut(rest, "/"); ok {
			n.Norm = inside
		}
	}
	lower := base.LowerASCII(n.Norm)
	for _, ext := range protectedNotLines {
		if strings.HasSuffix(lower, ext) {
			return false
		}
	}
	if strings.HasPrefix(path, OutputName+"/") || strings.Contains(path, "/"+OutputName+"/") {
		return true
	}
	for _, dir := range protectedWholeDirs {
		if strings.HasPrefix(n.Norm, dir) {
			return true
		}
	}
	return s.protected(n)
}

// protectedAny says whether an exclusion covers the path, on every reading of it.
func protectedAny(patterns []string, path string) bool {
	for _, p := range patterns {
		if m1bGlob(p, path, false) {
			return true
		}
	}
	return false
}

// protectedGlob says whether a protect pattern covers a path, on any reading of it.
func protectedGlob(pattern, text string) bool { return m1bGlob(pattern, text, true) }

// m1bGlob matches a whole text against a shell case pattern: * is any run of bytes, a slash included; ? is one
// byte; [...] is one of a set; a backslash takes the next byte as it is. Where the readings of a pattern
// differ the answer is unsure, and each caller gets the one that protects the path in either reading.
func m1bGlob(pattern, text string, unsure bool) bool {
	if protectedOdd(pattern) {
		return unsure
	}
	at, next := make([]bool, len(text)+1), make([]bool, len(text)+1)
	at[0] = true
	for pattern != "" {
		clear(next)
		width, some := 1, false
		if pattern[0] == '*' {
			for i, on := range at {
				some = some || on
				next[i] = some
			}
		} else {
			for i, on := range at[:len(text)] {
				if !on {
					continue
				}
				var ok, open bool
				width, ok, open = protectedOne(pattern, text[i])
				if open {
					ok = unsure
					if _, n := utf8.DecodeRuneInString(text[i:]); unsure && n > 1 {
						next[i+n], some = true, true
					}
				}
				if ok {
					next[i+1], some = true, true
				}
			}
		}
		if !some {
			return false
		}
		pattern = pattern[width:]
		at, next = next, at
	}
	return at[len(text)]
}

// protectedOdd says whether a pattern holds a form that is not read here. The whole pattern is then unsure: it
// protects every path and excludes none.
func protectedOdd(p string) bool {
	if strings.ContainsAny(p, "\x01\x7f") {
		return true // the shell marks its own quoting with these two
	}
	for i := 0; i < len(p); i++ {
		switch p[i] {
		case 0x5C:
			i++
		case 0x5B:
			j := i + 1
			if j < len(p) && (p[j] == 0x21 || p[j] == 0x5E) {
				j++
			}
			for first := true; j < len(p) && (first || p[j] != 0x5D); first = false {
				switch {
				case p[j] == 0x5C:
					j += 2
				case strings.HasPrefix(p[j:], "[."), strings.HasPrefix(p[j:], "[="), strings.HasPrefix(p[j:], "-[:"):
					return true
				case strings.HasPrefix(p[j:], "[:"):
					name, _, ok := strings.Cut(p[j+2:], ":]")
					if _, known := protectedClasses[name]; !ok || !known {
						return true
					}
					j += 2 + len(name) + 2
				default:
					j++
				}
			}
			if j < len(p) {
				i = j // the set closed; an open bracket with no end is an ordinary character
			} else if p[len(p)-1] == 0x2D {
				return true // a range with no end: the shell matches nothing with it
			}
		}
	}
	return false
}

// protectedOne matches one byte against the first element of a pattern and says how long the element is. open
// is true when the readings of the element may differ.
func protectedOne(p string, c byte) (width int, ok, open bool) {
	switch {
	case p[0] == '?':
		return 1, true, c >= utf8.RuneSelf
	case p[0] == 0x5C && len(p) == 1:
		return 1, false, true
	case p[0] == '\\' && len(p) > 1:
		return 2, p[1] == c, false
	case p[0] == '[':
		if width, in, differ, closed := protectedBracket(p, c); closed {
			open = differ || c >= utf8.RuneSelf
			for i := range width {
				open = open || p[i] >= utf8.RuneSelf
			}
			return width, in, open
		}
	}
	return 1, p[0] == c, false
}

// protectedBracket reads a set that starts at p[0]. in is its answer for c, and differ says that its
// readings give two. closed is false when no bracket ends it: the opening
// bracket is then an ordinary character.
func protectedBracket(p string, c byte) (width int, in, differ, closed bool) {
	must, may, loose := false, false, false
	i := 1
	negated := i < len(p) && (p[i] == '!' || p[i] == '^')
	if negated {
		i++
	}
	for first := true; i < len(p); first = false {
		if p[i] == ']' && !first {
			return i + 1, may != negated, must != may || loose && negated && !must, true
		}
		if strings.HasPrefix(p[i:], "[:") {
			if name, _, ok := strings.Cut(p[i+2:], ":]"); ok {
				if class, known := protectedClasses[name]; known {
					if class(c) {
						must, may = true, true
					}
					i += 2 + len(name) + 2
					continue
				}
			}
		}
		lo, next := protectedMember(p, i)
		all, some := lo == c, lo == c
		if next+1 < len(p) && p[next] == '-' && p[next+1] != ']' {
			var hi byte
			hi, next = protectedMember(p, next+1)
			all, some = base.RangeEither(lo, hi, c)
			loose = loose || base.RangeLoose(lo, hi)
		}
		must, may = must || all, may || some
		i = next
	}
	return 0, false, false, false
}

func protectedMember(p string, i int) (b byte, next int) {
	if p[i] == '\\' && i+1 < len(p) {
		return p[i+1], i + 2
	}
	return p[i], i + 1
}

// protectedClasses are the named sets, as the C locale fills them.
var protectedClasses = map[string]func(byte) bool{
	"alpha":  base.IsAlphaC,
	"digit":  base.IsDigitC,
	"alnum":  base.IsAlnumC,
	"upper":  base.IsUpperC,
	"lower":  base.IsLowerC,
	"space":  base.IsSpaceC,
	"blank":  base.IsBlank,
	"punct":  base.IsPunctC,
	"cntrl":  base.IsCntrlC,
	"print":  base.IsPrintC,
	"graph":  base.IsGraphC,
	"xdigit": base.IsXDigitC,
	"ascii":  func(c byte) bool { return c < utf8.RuneSelf },
	"word":   func(c byte) bool { return c == '_' || base.IsAlnumC(c) },
}
