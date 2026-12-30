package checks

import (
	"strings"
	"unicode/utf8"

	regexp "ai-dlc/internal/base/lazyre"
)

// The blanks a rule here takes for blanks, and nothing wider: the ASCII ones.
const (
	handoffBlanks = " \t\n\v\f\r"
	handoffS      = `[ \t\n\v\f\r]`
	handoffNotS   = `[^ \t\n\v\f\r]`
)

// handoffWide is the blanks outside ASCII that some readers take off the ends of a field and others leave on.
const handoffWide = "\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000"

// handoffEdge says whether an end of a field is in doubt: it begins or ends with one of them or with a byte that is
// not UTF-8, or it is not UTF-8 as a whole and its last byte is A0, a blank to who reads it byte by byte. No
// character begins with that byte, so the front needs no such rule.
func handoffEdge(s string) bool {
	if !utf8.ValidString(s) && strings.HasSuffix(s, "\xa0") {
		return true
	}
	first, n := utf8.DecodeRuneInString(s)
	last, m := utf8.DecodeLastRuneInString(s)
	return first == utf8.RuneError && n == 1 || last == utf8.RuneError && m == 1 ||
		s != "" && (strings.ContainsRune(handoffWide, first) || strings.ContainsRune(handoffWide, last))
}

func handoffZero(s string) bool { return strings.Contains(s, "\x00") }

// handoffLower lowers the ASCII capitals and leaves every other byte as it is.
func handoffLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + ('a' - 'A')
		}
	}
	return string(b)
}

// handoffClean is a file's text without its NUL bytes and without the line ends at its end.
func handoffClean(data []byte) string {
	return strings.TrimRight(strings.ReplaceAll(string(data), "\x00", ""), "\n")
}

// handoffShort is a commit as messages show it.
func handoffShort(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

// handoffUnder joins a path from the repository's top level lexically: empty and "." parts go, ".." takes one
// away. ok is false when nothing is left or it climbs above the top level.
func handoffUnder(p string) (string, bool) {
	var out []string
	for _, part := range strings.Split(p, "/") {
		switch part {
		case "", ".":
		case "..":
			if len(out) == 0 {
				return "", false
			}
			out = out[:len(out)-1]
		default:
			out = append(out, part)
		}
	}
	return strings.Join(out, "/"), len(out) > 0
}

// handoffQuoted says whether git prints this name in quotes, so that no plain spelling of it matches a listing.
func handoffQuoted(name string) bool {
	for i := 0; i < len(name); i++ {
		if c := name[i]; c < 0x20 || c >= 0x7f || c == '"' || c == '\\' {
			return true
		}
	}
	return false
}

func handoffBase(p string) string { return p[strings.LastIndex(p, "/")+1:] }

// handoffDir is the path without its last part; a path of one part is itself.
func handoffDir(p string) string {
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[:i]
	}
	return p
}

// handoffFence follows the simple fence of a story's prose: a line opening with three backticks or three tildes
// opens one, and the next line opening with the same three closes it. The zero value is outside any.
type handoffFence struct{ mark string }

// handoffFenceStep is what a line is to the fence.
type handoffFenceStep int

const (
	handoffOutside handoffFenceStep = iota
	handoffInside
	handoffOpens
	handoffCloses
)

func (f *handoffFence) step(line string) handoffFenceStep {
	mark, text := "", strings.TrimLeft(line, " \t")
	for _, m := range []string{"```", "~~~"} {
		if strings.HasPrefix(text, m) {
			mark = m
		}
	}
	switch {
	case f.mark == "" && mark == "":
		return handoffOutside
	case f.mark == "":
		f.mark = mark
		return handoffOpens
	case mark == f.mark:
		f.mark = ""
		return handoffCloses
	}
	return handoffInside
}

// handoffCite is a capture file a story cites.
type handoffCite struct {
	Token string // as the story spells it
	Red   bool   // the line citing it calls it a red or proven mutation run
	Bare  bool   // a name with no directory
}

var (
	handoffTokenRE   = regexp.MustCompile(`[A-Za-z0-9_./-]+`)
	handoffIDRE      = regexp.MustCompile(`[A-Z0-9]+-[A-Z0-9]+-[A-Z0-9]+(-[A-Z0-9]+)*`)
	handoffRedRE     = regexp.MustCompile(`(^|[^A-Za-z])(RED|PROVEN)([^A-Za-z]|$)`)
	handoffRedNameRE = regexp.MustCompile(`(^|[-_.])(red|mutation|mut)([-_.]|$)`)
	handoffCapRE     = regexp.MustCompile(`[^/]\.(txt|log|out)$`)
	handoffCapEndRE  = regexp.MustCompile(`\.(txt|log|out)$`)
	handoffInputRE   = regexp.MustCompile(`^((requirements|constraints)[^/]*|CMakeLists|LICENSE|robots)\.txt$`)
)

// handoffCites lists the captures the lines cite, in order: a path token ending in .txt, .log or .out, less the
// build inputs and any token with an elision in it.
func handoffCites(lines []string) []handoffCite {
	var out []handoffCite
	for _, line := range lines {
		red := handoffRedRE.MatchString(handoffIDRE.ReplaceAllString(line, " "))
		for _, t := range handoffTokenRE.FindAllString(line, -1) {
			t = strings.TrimRight(t, ".")
			if strings.Contains(t, "...") || !handoffCapRE.MatchString(t) || handoffInputRE.MatchString(handoffBase(t)) {
				continue
			}
			out = append(out, handoffCite{Token: t, Red: red, Bare: !strings.Contains(t, "/")})
		}
	}
	return out
}

// handoffRedName says whether a capture's own name calls it a red mutation run.
func handoffRedName(token string) bool {
	return handoffRedNameRE.MatchString(handoffLower(handoffBase(token)))
}

// handoffGlobRE is a run of path characters holding a star or an opening brace.
var handoffGlobRE = regexp.MustCompile(`[A-Za-z0-9_./{},*-]*[*{][A-Za-z0-9_./{},*-]*`)

// handoffGlobs lists the brace and glob tokens cited as capture paths: the last part ends as a capture does, or
// it names part of a file in a directory the story cites a capture from.
func handoffGlobs(lines []string, capDirs map[string]bool) []string {
	var out []string
	seen := map[string]bool{}
	for _, line := range lines {
		for _, g := range handoffGlobRE.FindAllString(line, -1) {
			if !strings.Contains(g, "/") {
				continue
			}
			g = strings.TrimSuffix(strings.TrimSuffix(g, "."), ",")
			last := handoffBase(g)
			named := strings.Trim(last, "*{},") != "" && capDirs[handoffDir(g)]
			if (named || handoffCapEndRE.MatchString(last)) && !seen[g] {
				seen[g] = true
				out = append(out, g)
			}
		}
	}
	return out
}

// handoffGlobMatches says whether every alternative of the token's first brace group names a listed file. Only a
// star is a pattern; it may span directories. A name git prints in quotes answers for none.
func handoffGlobMatches(g string, names []string) bool {
	alts := []string{g}
	if pre, rest, ok := strings.Cut(g, "{"); ok {
		if body, post, ok := strings.Cut(rest, "}"); ok {
			alts = nil
			for _, a := range strings.Split(body, ",") {
				alts = append(alts, pre+a+post)
			}
		}
	}
	for _, a := range alts {
		dir, found := handoffDir(a)+"/", false
		for _, n := range names {
			if strings.HasPrefix(n, dir) && !handoffQuoted(n) && handoffStar(a, n) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func handoffStar(pattern, s string) bool {
	parts := strings.Split(pattern, "*")
	if len(parts) == 1 {
		return pattern == s
	}
	first, last := parts[0], parts[len(parts)-1]
	if !strings.HasPrefix(s, first) || len(s) < len(first)+len(last) || !strings.HasSuffix(s, last) {
		return false
	}
	s = s[len(first) : len(s)-len(last)]
	for _, p := range parts[1 : len(parts)-1] {
		i := strings.Index(s, p)
		if i < 0 {
			return false
		}
		s = s[i+len(p):]
	}
	return true
}

var (
	handoffUnquotedRE    = regexp.MustCompile(`^\$ .*` + handoffS + `-k` + handoffS + `+[^ \t\n\v\f\r"']+` + handoffS + `+(or|and|not)` + handoffS)
	handoffPlaceholderRE = regexp.MustCompile(`<[A-Za-z_-]+>`)
)

// handoffUnquoted is the first line that passes -k an expression of several words with no quotes; 0 for none.
func handoffUnquoted(lines []string) int {
	for i, l := range lines {
		if handoffUnquotedRE.MatchString(l) {
			return i + 1
		}
	}
	return 0
}

// handoffPlaceholder is a `<name>` left in a command.
type handoffPlaceholder struct {
	Line int
	Text string
}

// handoffPlaceholders lists them; a secret left out and the name of the base worktree are none.
func handoffPlaceholders(lines []string) []handoffPlaceholder {
	var out []handoffPlaceholder
	for i, l := range lines {
		if !strings.HasPrefix(l, "$ ") {
			continue
		}
		for _, p := range handoffPlaceholderRE.FindAllString(l, -1) {
			if p != "<redacted>" && p != "<base-worktree>" {
				out = append(out, handoffPlaceholder{i + 1, p})
			}
		}
	}
	return out
}

func handoffBeyondASCII(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return r > 0x7f })
}
