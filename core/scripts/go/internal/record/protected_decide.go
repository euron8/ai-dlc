package record

import (
	"encoding/json"
	"strings"
	"unicode"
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
// is named in BadFile.
func protectedExtend(s ProtectedSet, file string, data []byte) ProtectedSet {
	bad := s
	bad.BadFile = file
	var doc map[string]any
	if json.Unmarshal(data, &doc) != nil || doc == nil {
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

// protectedList reads one key: absent, null and false are no patterns; anything but a list of texts is
// malformed. A text of several lines is a pattern a line; an empty one is none.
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
		if !ok {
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

// roots are the first directories the patterns name literally, in the patterns' order.
func (s ProtectedSet) roots() []string {
	var out []string
	seen := map[string]bool{}
	for _, p := range s.Patterns {
		seg, _, nested := strings.Cut(p, "/")
		if !nested || seg == "" || strings.ContainsAny(seg, "*?") || seen[seg] {
			continue
		}
		seen[seg] = true
		out = append(out, seg)
	}
	return out
}

// Normalize is the one spelling of a path that every caller compares: everything before the last known root
// segment is cut, so that a path in another worktree and a path through a linked directory read alike.
func (s ProtectedSet) Normalize(path string) ProtectedPath {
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
	return n.Excluded || protectedAny(s.Excludes, n.Norm)
}

// Protected says whether the path must be loaded verbatim. With a malformed consumer file every path is.
func (s ProtectedSet) Protected(path string) bool { return s.protected(s.Normalize(path)) }

func (s ProtectedSet) protected(n ProtectedPath) bool {
	if s.BadFile != "" {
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
	lower := strings.ToLower(n.Norm)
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

func protectedAny(patterns []string, path string) bool {
	for _, p := range patterns {
		if protectedGlob(p, path) {
			return true
		}
	}
	return false
}

// protectedGlob matches a whole text against a shell case pattern: * is any run of characters, a slash
// included; ? is one character; [...] is one of a set; a backslash takes the next character as it is.
func protectedGlob(pattern, text string) bool {
	p, s := []rune(pattern), []rune(text)
	star, from := -1, 0
	i, j := 0, 0
	for i < len(s) {
		if j < len(p) {
			if p[j] == '*' {
				star, from = j, i
				j++
				continue
			}
			if width, ok := protectedOne(p[j:], s[i]); ok {
				i++
				j += width
				continue
			}
		}
		if star < 0 {
			return false
		}
		from++
		i, j = from, star+1
	}
	for j < len(p) && p[j] == '*' {
		j++
	}
	return j == len(p)
}

// protectedOne matches one character against the first element of a pattern and says how long the element is.
func protectedOne(p []rune, c rune) (width int, ok bool) {
	switch {
	case p[0] == '?':
		return 1, true
	case p[0] == '\\' && len(p) > 1:
		return 2, p[1] == c
	case p[0] == '[':
		if width, in, closed := protectedBracket(p, c); closed {
			return width, in
		}
	}
	return 1, p[0] == c
}

// protectedBracket reads a set that starts at p[0]. closed is false when no bracket ends it: the opening
// bracket is then an ordinary character.
func protectedBracket(p []rune, c rune) (width int, in, closed bool) {
	i := 1
	negated := i < len(p) && (p[i] == '!' || p[i] == '^')
	if negated {
		i++
	}
	for first := true; i < len(p); first = false {
		if p[i] == ']' && !first {
			return i + 1, in != negated, true
		}
		if p[i] == '[' && i+1 < len(p) && p[i+1] == ':' {
			if end := strings.Index(string(p[i+2:]), ":]"); end >= 0 {
				name := string(p[i+2:])[:end]
				if class, known := protectedClasses[name]; known {
					in = in || class(c)
					i += 2 + len([]rune(name)) + 2
					continue
				}
			}
		}
		lo, next := protectedMember(p, i)
		hi := lo
		if next+1 < len(p) && p[next] == '-' && p[next+1] != ']' {
			hi, next = protectedMember(p, next+1)
		}
		in = in || lo <= c && c <= hi
		i = next
	}
	return 0, false, false
}

func protectedMember(p []rune, i int) (r rune, next int) {
	if p[i] == '\\' && i+1 < len(p) {
		return p[i+1], i + 2
	}
	return p[i], i + 1
}

var protectedClasses = map[string]func(rune) bool{
	"alpha": unicode.IsLetter,
	"digit": func(r rune) bool { return r >= '0' && r <= '9' },
	"alnum": func(r rune) bool { return unicode.IsLetter(r) || r >= '0' && r <= '9' },
	"upper": unicode.IsUpper,
	"lower": unicode.IsLower,
	"space": unicode.IsSpace,
	"punct": func(r rune) bool { return unicode.IsPunct(r) || unicode.IsSymbol(r) },
}
