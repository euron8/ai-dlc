package checks

import (
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// heldStory is one story of the sprint with the names it answers to.
type heldStory struct {
	Key, Status string
	Dotted      string // the index with dots, "" for an index of one number or none
	Stem        string // `story-<index>`, "" when the file gives no index
	Sprint      string // <N> of the stories directory the file is in, "" when it is in none
}

var (
	heldNameRE = regexp.MustCompile(`^s([0-9]+)-([0-9]+(?:-[0-9]+)*)$`)
)

func heldStoryOf(s record.SprintStory, place record.StoriesPlace) heldStory {
	out := heldStory{Key: s.Key, Status: s.Status, Sprint: place.SprintOf(s.File)}
	if idx := record.StoryIndex(s.File[strings.LastIndexByte(s.File, '/')+1:]); idx != "" {
		out.Stem, out.Dotted = "story-"+idx, record.StoryDotted(idx)
	}
	return out
}

// dashed is the index, "" when the file gives none.
func (s heldStory) dashed() string { return strings.TrimPrefix(s.Stem, "story-") }

// record is the name of the story's lead record, `s<N>-<index>`; "" when its file does not give one.
func (s heldStory) record() string {
	if s.Sprint == "" || s.Stem == "" {
		return ""
	}
	return "s" + s.Sprint + "-" + s.dashed()
}

func (s heldStory) label() string {
	key := base.ShownName(s.Key)
	if s.Stem == "" {
		return key + " (-)"
	}
	if s.Dotted == "" {
		return key + " (" + s.dashed() + ")"
	}
	return key + " (" + s.Dotted + ")"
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

// heldOtherNames is every key and stem but the story's own: a token that only stands inside one of those is not
// this story's name.
func heldOtherNames(stories []heldStory, k int) []string {
	var out []string
	for i, s := range stories {
		if i != k {
			out = append(out, s.Key, s.Stem)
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
	for _, key := range heldOtherNames(stories, k) {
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
