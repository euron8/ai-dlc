package update

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
)

// The statuses of ClassifySite.
const (
	ClassifySiteOK           = "SETUP-SITE-OK"
	ClassifySiteDrift        = "SETUP-SITE-DRIFT"
	ClassifySiteAbsent       = "SETUP-SITE-ABSENT"
	ClassifySiteUnreadable   = "SETUP-SITE-UNREADABLE"
	ClassifySiteUnlocatable  = "SETUP-SITE-UNLOCATABLE"
	ClassifySiteCollision    = "SETUP-SITE-COLLISION"
	ClassifySiteAnchorLost   = "SETUP-SITE-ANCHOR-LOST"
	classifySitesDetector    = "setup-sites"
	classifySiteShapeLine    = "single-line"
	classifySiteShapeHeading = "heading-block"
)

// classifySited is one place of a core file that setup fills in: the lines from heading to the line before the one
// that opens with next, or, with no heading, the one line that carries a token and matches match, the first at or
// after the only line that matches after when that is given.
type classifySited struct{ id, file, heading, next, after, match string }

func (s classifySited) shape() string {
	if s.heading != "" {
		return classifySiteShapeHeading
	}
	return classifySiteShapeLine
}

var classifySiteTable = []classifySited{
	{id: "dev-ownership-paths", file: "core/team-roles/dev.md", heading: "## Ownership", next: "## Responsibilities"},
	{id: "qa-ownership-paths", file: "core/team-roles/qa.md", heading: "## Ownership", next: "## Responsibilities"},
	{id: "deploy-command", file: "core/skills/ai-dlc/steps/deploy-validate.md",
		after: `^Run the project.s deployment command:$`, match: `^(.+)$`},
	{id: "deploy-validate-smoke-command", file: "core/skills/ai-dlc/steps/deploy-validate.md",
		match: `^(.+?) 2>&1 \| tee test-results/smoke-test-output\.txt$`},
	{id: "implementation-smoke-command", file: "core/skills/ai-dlc/steps/implementation.md",
		match: `^\s*\((.+?)\) and log output in the story file\.`},
}

// ClassifySited is the distribution paths that carry values filled in at setup, sorted.
func ClassifySited() []string {
	var out []string
	for _, s := range classifySiteTable {
		out = append(out, s.file)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

var classifySiteToken = regexp.MustCompile(`\{[A-Za-z0-9_]+\}`)

// classifySiteLines is the lines, from 1, that match pattern (with token, of those that carry one), and whether the C locale and a UTF-8 one agree on them:
// they do not on a line that is no valid text, or where only one of them takes a character for a space.
func classifySiteLines(lines []string, pattern string, token bool) (at []int, agreed bool) {
	narrow := regexp.MustCompile(strings.ReplaceAll(pattern, `\s`, `[\t-\r ]`))
	wide := regexp.MustCompile(strings.ReplaceAll(pattern, `\s`, base.SpaceEitherClass))
	agreed = true
	for i, line := range lines {
		if token && !classifySiteToken.MatchString(line) {
			continue
		}
		in := narrow.MatchString(line)
		if in {
			at = append(at, i+1)
		}
		if in != wide.MatchString(line) || in && !utf8.ValidString(line) {
			agreed = false
		}
	}
	return at, agreed
}

// classifySitePlace is where a site lies in one text, first and last line.
type classifySitePlace struct {
	site        classifySited
	first, last int
}

func (p classifySitePlace) line() bool { return p.site.heading == "" }

func classifySiteText(text []byte) []string {
	var out []string
	for _, l := range sectLines(text) {
		out = append(out, strings.TrimSuffix(string(l), "\n"))
	}
	return out
}

// classifySitePlaces finds core's sites in one text of it. A site that cannot be pinned is a failing row, never a
// guess.
func classifySitePlaces(core string, text []byte) (places []classifySitePlace, rows []ClassifySite) {
	lines := classifySiteText(text)
	if bytes.IndexByte(text, 0) >= 0 {
		return nil, []ClassifySite{{Status: ClassifySiteUnreadable, Core: core, Failing: true, Detail: "the release's copy holds a NUL, so its lines cannot be told"}}
	}
	for _, s := range classifySiteTable {
		if s.file != core {
			continue
		}
		fail := func(status, format string, args ...any) {
			rows = append(rows, ClassifySite{Status: status, Core: core, Site: s.id, Failing: true, Detail: fmt.Sprintf(format, args...)})
		}
		if !(classifySitePlace{site: s}).line() {
			first := slices.Index(lines, s.heading) + 1
			if first == 0 {
				fail(ClassifySiteAnchorLost, "the release's copy has no heading '%s'. Do not drop the value and do not guess a new place: the operator decides.", s.heading)
				continue
			}
			n := slices.IndexFunc(lines[first:], func(l string) bool { return strings.HasPrefix(l, s.next) })
			if n < 0 {
				fail(ClassifySiteAnchorLost, "the release's copy has no '%s' after '%s', so where this block ends is not known. Do not widen it and do not guess: the operator decides.", s.next, s.heading)
				continue
			}
			places = append(places, classifySitePlace{s, first, first + n})
			continue
		}
		at, agreed := classifySiteLines(lines, s.match, true)
		if s.after != "" {
			anchors, same := classifySiteLines(lines, s.after, false)
			if len(anchors) != 1 || !same {
				fail(ClassifySiteUnlocatable, "%d lines of the release's copy match the line it is looked for after, not exactly one", len(anchors))
				continue
			}
			at = slices.DeleteFunc(at, func(n int) bool { return n < anchors[0] })
			// A line whose reading is in doubt matters up to the one taken.
			if len(at) > 0 {
				_, agreed = classifySiteLines(lines[anchors[0]-1:at[0]], s.match, true)
				at = at[:1]
			}
		}
		if len(at) != 1 || !agreed {
			var found []string
			for _, n := range at {
				found = append(found, strconv.Itoa(n))
			}
			if found == nil {
				found = []string{"none"}
			}
			fail(ClassifySiteUnlocatable, "it is not one line of the release's copy (candidates: %s). A place that cannot be pinned to one line is not guessed at.", strings.Join(found, " "))
			continue
		}
		if slices.ContainsFunc(places, func(p classifySitePlace) bool { return p.line() && p.first == at[0] }) {
			fail(ClassifySiteCollision, "it is line %d of the release's copy, which another site already has: one of the two is declared wrong", at[0])
			continue
		}
		places = append(places, classifySitePlace{s, at[0], at[0]})
	}
	return places, rows
}

// classifySiteDrifts is every line of theirs outside the sites that ours does not have as it is, by the changed
// places of the two, theirs first.
func classifySiteDrifts(places []classifySitePlace, theirs []string, blocks []ClassifyBlock) (rows []ClassifySite) {
	block := func(n int) bool {
		return slices.ContainsFunc(places, func(p classifySitePlace) bool { return !p.line() && p.first <= n && n <= p.last })
	}
	line := func(n int) int {
		return slices.IndexFunc(places, func(p classifySitePlace) bool { return p.line() && p.first == n })
	}
	drift := func(n int, site, format string, args ...any) {
		rows = append(rows, ClassifySite{Status: ClassifySiteDrift, Site: site, Line: n, Failing: true, Detail: fmt.Sprintf(format, args...)})
	}
	for _, b := range blocks {
		if len(b.A) == 0 {
			if !block(b.AFirst) {
				drift(b.AFirst, "", "%d line(s) added after this one, outside every place setup fills in", len(b.B))
			}
			continue
		}
		for n := b.AFirst; n < b.AFirst+len(b.A); n++ {
			at := line(n)
			switch {
			case block(n):
			case len(b.B) == 0:
				drift(n, "", "this line is gone, outside every block setup fills in")
			case at < 0:
				drift(n, "", "differs outside every place setup fills in; the release has: %s", base.ShownName(classifySiteShort(theirs[n-1])))
			case len(b.A) != len(b.B):
				drift(n, places[at].site.id, "a filled value replaces one line; here %d line(s) of the release stand against %d", len(b.A), len(b.B))
			}
		}
	}
	return rows
}

// classifySiteFilled says whether a copy is the release's text with its values filled in, by the changed places of the two, theirs
// first: each lies in a block that setup fills in, or is the release's lines with their tokens filled. At a one-line site the value
// is all that the site's pattern takes, and it may have several lines, by classifySiteValue. A filled line that still holds text the
// release took out of it is not the release's.
func classifySiteFilled(core string, from, theirs []byte, blocks []ClassifyBlock) bool {
	places, lost := classifySitePlaces(core, theirs)
	var ranges [][2]int
	for _, p := range places {
		if !p.line() {
			ranges = append(ranges, [2]int{p.first, p.last})
		}
	}
	was, is := map[string]int{}, map[string]int{}
	for _, l := range classifySiteText(from) {
		was[l]++
	}
	for _, l := range classifySiteText(theirs) {
		is[l]++
	}
	var gone []string
	for l, n := range was {
		if n > is[l] && classifyToken.MatchString(l) {
			gone = append(gone, l)
		}
	}
	return len(lost) == 0 && !slices.ContainsFunc(blocks, func(b ClassifyBlock) bool {
		if classifySitedBlock(b, ranges) {
			return false
		}
		b.A = slices.Clone(b.A)
		for _, p := range places {
			n := p.first - b.AFirst
			if !p.line() || n < 0 || n >= len(b.A) {
				continue
			}
			v := regexp.MustCompile(strings.ReplaceAll(p.site.match, `\s`, `[\t-\r ]`)).FindStringSubmatchIndex(b.A[n])
			b.A[n] = b.A[n][:v[2]] + "{value}" + b.A[n][v[3]:]
			if more := len(b.B) - len(b.A); more > 0 {
				value := b.B[n : n+more+1]
				if !classifySiteValue(value, classifySiteFenced(classifySiteText(theirs)[:p.first-1])) || slices.ContainsFunc(value, func(l string) bool { return l != "" && was[l] > is[l] }) {
					return true
				}
				b.B = slices.Concat(b.B[:n], []string{strings.Join(value, "\n")}, b.B[n+more+1:])
			}
		}
		if !classifyTokenStrict([]ClassifyBlock{b}) {
			return true
		}
		for i, line := range b.A {
			if classifyTokenKept(line, b.B[i], gone) {
				return true
			}
		}
		return false
	})
}

// classifySiteFence is a line that opens or closes a block of code.
var classifySiteFence = regexp.MustCompile("^ {0,3}(```|~~~)")

// classifySiteFenced says whether a block of code is open after these lines.
func classifySiteFenced(before []string) (open bool) {
	for _, l := range before {
		if classifySiteFence.MatchString(l) {
			open = !open
		}
	}
	return open
}

// classifySiteValue says whether several lines can be one command: they stand inside one block of code, say something, and hold no mark
// of a conflict.
func classifySiteValue(lines []string, fenced bool) bool {
	text := strings.Join(lines, "\n")
	return fenced && strings.Trim(text, "\t\r\n ") != "" && !slices.ContainsFunc(lines, classifySiteFence.MatchString) && len(applyMarkLines([]byte(text), nil)) == 0
}

// classifySiteShort is the first hundred characters of a line.
func classifySiteShort(s string) string {
	n := 0
	for i := range s {
		if n++; n > 100 {
			return s[:i]
		}
	}
	return s
}

// classifySiteDigest is one value for the text of the sites, in their order.
func classifySiteDigest(places []classifySitePlace, text []byte) string {
	places = slices.Clone(places)
	slices.SortStableFunc(places, func(a, b classifySitePlace) int { return a.first - b.first })
	lines := classifySiteText(text)
	var all []byte
	for _, p := range places {
		body := strings.Join(lines[p.first-1:p.last], "\n")
		all = fmt.Appendf(all, "%s %d\n%s\n", p.site.id, len(body), body)
	}
	return projBlobID(all)
}

// classifySiteRanges is the first and last line of each block of core's that setup fills in, for the drift detector:
// here the closing heading is a whole line. lost names the sites whose heading is there and whose closing one is not;
// they exempt nothing.
func classifySiteRanges(core string, text []byte) (ranges [][2]int, lost []string) {
	lines := classifySiteText(text)
	for _, s := range classifySiteTable {
		if s.file != core || s.heading == "" {
			continue
		}
		first := slices.Index(lines, s.heading) + 1
		if first == 0 {
			continue
		}
		if n := slices.Index(lines[first:], s.next); n >= 0 {
			ranges = append(ranges, [2]int{first, first + n})
		} else {
			lost = append(lost, s.id)
		}
	}
	return ranges, lost
}
