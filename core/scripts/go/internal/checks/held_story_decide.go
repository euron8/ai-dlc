package checks

import (
	"regexp"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// heldStory is one story of the sprint with the names it answers to.
type heldStory struct {
	Key, Status string
	Dotted      string // `<e>.<i>`, "" when the file is not story-<e>-<i>...
	Stem        string // `story-<e>-<i>`
	Sprint      string // <N> of the file's s<N>/stories/ directory, "" when it has none
}

var (
	heldStemRE   = regexp.MustCompile(`^story-([0-9]+)-([0-9]+)`)
	heldSprintRE = regexp.MustCompile(`(?:^|/)s([0-9]+)/stories/`)
	heldNameRE   = regexp.MustCompile(`^s([0-9]+)-([0-9]+-[0-9]+)$`)
)

func heldStoryOf(s record.SprintStory) heldStory {
	out := heldStory{Key: s.Key, Status: s.Status}
	if m := heldStemRE.FindStringSubmatch(s.File[strings.LastIndexByte(s.File, '/')+1:]); m != nil {
		out.Stem, out.Dotted = m[0], m[1]+"."+m[2]
	}
	if m := heldSprintRE.FindStringSubmatch(s.File); m != nil {
		out.Sprint = m[1]
	}
	return out
}

// dashed is `<e>-<i>`, "" when the file gives none.
func (s heldStory) dashed() string { return strings.TrimPrefix(s.Stem, "story-") }

// record is the name of the story's lead record, `s<N>-<e>-<i>`; "" when its file does not give one.
func (s heldStory) record() string {
	if s.Sprint == "" || s.Stem == "" {
		return ""
	}
	return "s" + s.Sprint + "-" + s.dashed()
}

func (s heldStory) label() string {
	if s.Dotted == "" {
		return s.Key + " (-)"
	}
	return s.Key + " (" + s.Dotted + ")"
}

// answers says whether an id names the story. A dispatch name of another sprint does not.
func (s heldStory) answers(id string) bool {
	if id == "" {
		return false
	}
	if id == s.Key || id == s.Dotted || id == s.Stem {
		return true
	}
	m := heldNameRE.FindStringSubmatch(id)
	return m != nil && m[2] == s.dashed() && (s.Sprint == "" || s.Sprint == m[1])
}

// heldResolve is the one story an id names, -1 when it names none, or several.
func heldResolve(stories []heldStory, id string) int {
	at := -1
	for i, s := range stories {
		if !s.answers(id) {
			continue
		}
		if at >= 0 {
			return -1
		}
		at = i
	}
	return at
}

// heldOtherKeys is every key but the story's own.
func heldOtherKeys(stories []heldStory, k int) []string {
	var out []string
	for i, s := range stories {
		if i != k {
			out = append(out, s.Key)
		}
	}
	return out
}

// heldRowNames says whether one of the table cells names story k; with wide, also beside a character outside ASCII.
func heldRowNames(cells []string, stories []heldStory, k int, wide bool) bool {
	s := stories[k]
	tokens := []string{base.LowerASCII(s.Key), s.Stem}
	if s.Dotted != "" {
		tokens = append(tokens, "story "+s.Dotted)
	}
	var longer []string
	for _, key := range heldOtherKeys(stories, k) {
		longer = append(longer, base.LowerASCII(key))
	}
	for _, c := range cells {
		for _, t := range tokens {
			if heldCellNames(base.LowerASCII(c), t, longer, wide) {
				return true
			}
		}
	}
	return false
}
