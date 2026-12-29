package update

import (
	"regexp"
	"slices"
	"strings"
)

// classifyToken is one place setup fills in.
var classifyToken = regexp.MustCompile(`\{[a-z_][a-z0-9_]*\}`)

// classifyTokenExempt says whether the changed places hold nothing but filled-in setup values. Side A is core's. A
// place is exempt when a line of core in it carries a token and every core line in it without one comes back
// unchanged; a line the project added in such a place passes unseen. No place at all is false.
func classifyTokenExempt(blocks []ClassifyBlock) bool {
	return len(blocks) > 0 && !slices.ContainsFunc(blocks, func(b ClassifyBlock) bool {
		return !slices.ContainsFunc(b.A, classifyToken.MatchString) || slices.ContainsFunc(b.A, func(line string) bool {
			return !classifyToken.MatchString(line) && !slices.Contains(b.B, line)
		})
	})
}

// classifyTokenStrict is the stricter reading: each core line stands for the one line in its place, equal but for
// its tokens, which are filled. Of the drift rows it decides none: what it does not explain is named in one (classifyUnexplained).
func classifyTokenStrict(blocks []ClassifyBlock) bool {
	return len(blocks) > 0 && !slices.ContainsFunc(blocks, func(b ClassifyBlock) bool {
		return !slices.ContainsFunc(b.A, classifyToken.MatchString) || !classifyTokenFills(b.A, b.B)
	})
}

// classifyTokenFilled is what a line reads with its tokens filled.
func classifyTokenFilled(line string) *regexp.Regexp {
	var parts []string
	for _, s := range classifyToken.Split(line, -1) {
		parts = append(parts, regexp.QuoteMeta(s))
	}
	return regexp.MustCompile(`^(?s:` + strings.Join(parts, `.+`) + `)$`)
}

// classifyTokenKept says whether a filled line still holds more than the release's line does: it reads as one of the lines that the
// release took out, and that one has more text beside its tokens.
func classifyTokenKept(line, text string, gone []string) bool {
	beside := func(l string) int { return len(classifyToken.ReplaceAllString(l, "")) }
	return slices.ContainsFunc(gone, func(old string) bool {
		return beside(old) > beside(line) && classifyTokenFilled(old).MatchString(text)
	})
}

// classifyTokenFills keeps, after each line of a, the counts of lines of b it can end at.
func classifyTokenFills(a, b []string) bool {
	ends := make([]bool, len(b)+1)
	ends[0] = true
	for _, line := range a {
		filled := classifyTokenFilled(line)
		next := make([]bool, len(b)+1)
		for n, text := range b {
			next[n+1] = ends[n] && (line == text || filled.MatchString(text))
		}
		ends = next
	}
	return ends[len(b)]
}
