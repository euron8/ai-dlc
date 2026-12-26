package base

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// coreManifests is where the list of core files may be, from the root, in the order they are tried.
var coreManifests = []string{
	".claude/skills/ai-dlc/core-manifest.md",
	"core/skills/ai-dlc/core-manifest.md",
	".claude/skills/ai-dlc-update/reconcile/setup-sites.md",
	"core/skills/ai-dlc-update/reconcile/setup-sites.md",
}

// coreSetupSites ends the path of a manifest that lists no fixtures: those are in a second file.
const coreSetupSites = "/reconcile/setup-sites.md"

// coreFixtureList is the file that lists the fixtures for a setup-sites manifest; ok is false for any other.
func coreFixtureList(manifest string) (path string, ok bool) {
	skill, found := strings.CutSuffix(manifest, coreSetupSites)
	if !found {
		return "", false
	}
	return skill + "/fixture-manifest.md", true
}

// coreFiles is every file the core set can be read from, given the manifests to try.
func coreFiles(manifests []string) []string {
	out := append([]string(nil), manifests...)
	for _, m := range manifests {
		if f, ok := coreFixtureList(m); ok {
			out = append(out, f)
		}
	}
	return out
}

// coreFile is what reading one of those files gave. The zero value is a file that is not there.
type coreFile struct {
	Text  string
	There bool   // it exists
	Fault string // it exists and could not be read: why
}

var (
	coreListOpen = regexp.MustCompile(`^core_manifest:[ \t]*$`)
	coreListItem = regexp.MustCompile(`^[ \t]*-[ \t]+(.*)$`)
)

// coreEntries reads the items of every core_manifest: list in a manifest. A line that starts in the first
// column and is no item ends the list; blank and indented lines do not.
func coreEntries(text string) []string {
	var out []string
	in := false
	for _, line := range strings.Split(text, "\n") {
		if coreListOpen.MatchString(line) {
			in = true
			continue
		}
		if !in {
			continue
		}
		if m := coreListItem.FindStringSubmatch(line); m != nil {
			if e := strings.TrimRight(m[1], Blanks); e != "" {
				out = append(out, e)
			}
			continue
		}
		if line != "" && !IsBlank(line[0]) {
			in = false
		}
	}
	return out
}

// coreGlob turns a manifest entry into the pattern its files have in a project with AI/DLC installed. It is
// not MapToInstalled: a manifest already writes scripts/ai-dlc/*, and an entry under no known top is a file
// of the ai-dlc skill.
func coreGlob(entry string) string {
	e := strings.TrimPrefix(entry, "core/")
	top, rest, under := strings.Cut(e, "/")
	if under {
		switch top {
		case "team-roles", "hooks", "session-driver", "schemas", "rules", "skills":
			return ".claude/" + e
		case "scripts":
			return e
		case "fixtures":
			return "tests/" + e
		case "git-hooks":
			return ".githooks/" + rest
		}
	}
	return ".claude/skills/ai-dlc/" + e
}

// coreSet picks the manifest and builds the set: the first of manifests that lists an entry wins, and a
// setup-sites manifest also takes the fixture list beside it. A non-empty why means it cannot be told what
// is core, and then there is no set.
func coreSet(manifests []string, files map[string]coreFile) (globs []string, used, why string) {
	var tried []string
	for _, m := range manifests {
		f := files[m]
		entries := coreEntries(f.Text)
		switch {
		case f.Fault != "":
			tried = append(tried, m+" (cannot be read: "+f.Fault+")")
			continue
		case !f.There:
			tried = append(tried, m+" (missing)")
			continue
		case strings.Contains(f.Text, "\r"):
			return nil, "", m + " holds a carriage return, so its entries cannot be told from their line ends"
		case len(entries) == 0:
			tried = append(tried, m+" (no core_manifest: list with an entry)")
			continue
		}
		if name, ok := coreFixtureList(m); ok {
			more := files[name]
			if more.Fault != "" {
				return nil, "", name + " cannot be read: " + more.Fault
			}
			if strings.Contains(more.Text, "\r") {
				return nil, "", name + " holds a carriage return, so its entries cannot be told from their line ends"
			}
			entries = append(entries, coreEntries(more.Text)...)
		}
		for _, e := range entries {
			if strings.Contains(e, "[:") || strings.Contains(e, "[.") || strings.Contains(e, "[=") {
				return nil, "", m + " has an entry with a named character class, which is not supported: " + ShownName(e)
			}
			globs = append(globs, coreGlob(e))
		}
		return globs, m, ""
	}
	return nil, "", "no readable manifest with a core_manifest: list; tried " + strings.Join(tried, ", ")
}

// IsCore says whether a project-relative path is upstream-owned core, and which pattern says so. A leading
// ./ is dropped.
func IsCore(globs []string, path string) (glob string, ok bool) {
	path = strings.TrimPrefix(path, "./")
	for _, g := range globs {
		if coreMatch(g, path) {
			return g, true
		}
	}
	return "", false
}

// coreMatch matches a whole path against a pattern the way a bash case pattern does: * is any run of
// characters, / included; ? is one; [...] is one of a set, with ranges, negated by a leading ! or ^; a
// backslash makes the next character plain; a [ that is never closed is plain. Where the locale would decide
// how the pattern meets the path, coreMatchWide answers.
func coreMatch(pat, s string) bool {
	if strings.ContainsAny(pat, "?[") && !(coreASCII(pat) && coreASCII(s)) {
		return coreMatchWide(pat, s)
	}
	p, i := 0, 0
	star, mark := -1, 0 // after the last * seen, and how much of s it has taken
	for i < len(s) {
		if p < len(pat) && pat[p] == '*' {
			p++
			star, mark = p, i
			continue
		}
		if p < len(pat) {
			if pn, in, ok := coreMatchOne(pat, p, s, i); ok {
				p, i = pn, in
				continue
			}
		}
		if star < 0 {
			return false
		}
		_, n := utf8.DecodeRuneInString(s[mark:])
		mark += n
		p, i = star, mark
	}
	for p < len(pat) && pat[p] == '*' {
		p++
	}
	return p == len(pat)
}

func coreASCII(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return r >= utf8.RuneSelf })
}

// coreMatchWide is coreMatch where the locale would decide the answer. A path that may be core is protected:
// it takes the reading that makes the pattern match.
func coreMatchWide(pat, s string) bool {
	at := make([]bool, len(s)+1) // the offsets of s where the pattern read so far can end
	at[0] = true
	for p := 0; p < len(pat); {
		next := make([]bool, len(s)+1)
		if pat[p] == '*' {
			for i, on := range at {
				next[i] = on || i > 0 && next[i-1]
			}
			at, p = next, p+1
			continue
		}
		end, set := p+1, pat[p] == '?'
		any := set
		if pat[p] == '[' {
			if _, e, closed := coreBracket(pat, p, 0); closed {
				end, set, any = e, true, !coreASCII(pat[p:e])
			}
		}
		if pat[p] == '\\' && end < len(pat) {
			p, end = p+1, end+1
		}
		for i := 0; i < len(s); i++ {
			switch {
			case !at[i]:
			case !set:
				next[i+1] = next[i+1] || s[i] == pat[p]
			case s[i] < utf8.RuneSelf:
				in := any
				if !in {
					in, _, _ = coreBracket(pat, p, rune(s[i]))
				}
				next[i+1] = next[i+1] || in
			default:
				_, n := utf8.DecodeRuneInString(s[i:])
				next[i+1], next[i+n] = true, true
			}
		}
		at, p = next, end
	}
	return at[len(s)]
}

// coreMatchOne matches the one-character element at pat[p:] with the character at s[i:].
func coreMatchOne(pat string, p int, s string, i int) (nextP, nextS int, ok bool) {
	r, n := utf8.DecodeRuneInString(s[i:])
	switch pat[p] {
	case '?':
		return p + 1, i + n, true
	case '[':
		if in, end, closed := coreBracket(pat, p, r); closed {
			return end, i + n, in
		}
	case '\\':
		if p+1 < len(pat) {
			p++
		}
	}
	_, pn := utf8.DecodeRuneInString(pat[p:])
	return p + pn, i + n, pat[p:p+pn] == s[i:i+n]
}

// coreBracket reads the set that opens at pat[p] and says whether r is in it. end is past the closing ].
// A range is read toward the answer that keeps a path core in either reading.
func coreBracket(pat string, p int, r rune) (in bool, end int, closed bool) {
	q := p + 1
	negate := q < len(pat) && (pat[q] == '!' || pat[q] == '^')
	must := false // every reading of the set holds r
	if negate {
		q++
	}
	next := func() (rune, bool) { // one member, a backslash dropped
		if q < len(pat) && pat[q] == '\\' {
			q++
		}
		if q >= len(pat) {
			return 0, false
		}
		c, n := utf8.DecodeRuneInString(pat[q:])
		q += n
		return c, true
	}
	for first := true; ; first = false {
		if q >= len(pat) {
			return false, 0, false
		}
		if pat[q] == ']' && !first {
			if negate {
				return !must, q + 1, true
			}
			return in, q + 1, true
		}
		lo, ok := next()
		if !ok {
			return false, 0, false
		}
		hi := lo
		if q+1 < len(pat) && pat[q] == '-' && pat[q+1] != ']' {
			q++
			if hi, ok = next(); !ok {
				return false, 0, false
			}
		}
		if lo < utf8.RuneSelf && hi < utf8.RuneSelf && r < utf8.RuneSelf && lo != hi {
			all, some := RangeEither(byte(lo), byte(hi), byte(r))
			in, must = in || some, must || all
		} else if lo <= r && r <= hi {
			in, must = true, true
		}
	}
}

// coreMapLines maps each line of text to its installed path. It stops at the first line with no installed
// place: bad is that line and ok is false; out holds the lines before it.
func coreMapLines(text string) (out []string, bad string, ok bool) {
	if text == "" {
		return nil, "", true
	}
	for _, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		to, placed := MapToInstalled(line)
		if !placed {
			return out, line, false
		}
		out = append(out, to)
	}
	return out, "", true
}
