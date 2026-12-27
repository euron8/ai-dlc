package state

import (
	"regexp"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// lookStoryRe is a story id as a caller writes it: `1-2`, `1.2`, `story-1-2`, `1-2a`, or a longer name that
// begins with one. A further part that opens with a digit stays in the
// id asked for, so that `1-2-3` is never answered with what is of `1-2`.
var lookStoryRe = regexp.MustCompile(`^(?:story-)?([0-9]+)[-.]([0-9]+[a-z]?(?:[-.][0-9][^-.]*)*)(?:[-.].*)?$`)

// lookIndexRe is the start of a story file's name: its index is the first two numbers, and what follows is its
// name, though that may open with a digit too (`story-4-1-903b-window.md` is of story 4-1).
var lookIndexRe = regexp.MustCompile(`^(?:story-)?([0-9]+-[0-9]+[a-z]?)(?:[-.]|$)`)

// lookStoryIndex is the index a story file's name says, "" for a name that says none.
func lookStoryIndex(name string) string {
	if m := lookIndexRe.FindStringSubmatch(name); m != nil {
		return m[1]
	}
	return ""
}

// lookGateStoryRe is a word a gate look-up takes for a story's id and not for a gate type.
var lookGateStoryRe = regexp.MustCompile(`^[0-9].*[-.][0-9]`)

// lookGateStory is the id a gate's plan is named by: the whole word, with hyphens for dots. "" is a gate type.
func lookGateStory(word string) string {
	if !lookGateStoryRe.MatchString(word) {
		return ""
	}
	return strings.ReplaceAll(word, ".", "-")
}

// lookStoryID is the parts of a story id joined by hyphens, "" for a word that is none.
func lookStoryID(word string) string {
	m := lookStoryRe.FindStringSubmatch(word)
	if m == nil {
		return ""
	}
	return m[1] + "-" + strings.ReplaceAll(m[2], ".", "-")
}

// lookNamesStory says whether a text names a story: its id, written with a hyphen or a dot, with no digit before
// it and no letter or digit after it.
func lookNamesStory(text, id string) bool {
	epic, story, _ := strings.Cut(id, "-")
	for from := 0; ; {
		i := strings.Index(text[from:], epic)
		if i < 0 {
			return false
		}
		at := from + i
		from = at + 1
		if at > 0 && base.IsDigitC(text[at-1]) {
			continue
		}
		rest := text[at+len(epic):]
		if rest == "" || rest[0] != '-' && rest[0] != '.' {
			continue
		}
		if rest, ok := strings.CutPrefix(rest[1:], story); ok && (rest == "" || !base.IsAlnumC(rest[0])) {
			return true
		}
	}
}

// lookStoryRow is the entry of the implementation view a word means: the one whose key it is, else the one whose
// file's name begins with the id. several holds the keys when more than one is.
func lookStoryRow(rows []record.SprintStory, word, id string) (row record.SprintStory, found bool, several []string) {
	var named []record.SprintStory
	for _, r := range rows {
		if r.Key == word {
			return r, true, nil
		}
		for _, file := range []string{r.Resolved, r.File} {
			base := file[strings.LastIndexByte(file, '/')+1:]
			if strings.HasPrefix(base, "story-"+id+"-") || strings.HasPrefix(base, id+"-") {
				named = append(named, r)
				break
			}
		}
	}
	if len(named) == 1 {
		return named[0], true, nil
	}
	for _, r := range named {
		several = append(several, r.Key)
	}
	return row, false, several
}

// lookOr is a value, or a hyphen for none.
func lookOr(v string) string {
	if v == "" {
		return "-"
	}
	return v
}

// lookStoryFields and lookReviewFields are the lines a story file and a review are asked for.
var (
	lookStoryFields  = lookOpens("status:", "verdict:", "Status:", "Verdict:")
	lookReviewFields = lookOpens("verdict:", "reviewed-sha:", "seat-complete:")
)

// lookHeadingNames matches a second-level heading that names a story.
func lookHeadingNames(id string) func(string) bool {
	return func(line string) bool {
		rest, ok := strings.CutPrefix(line, "## ")
		return ok && lookNamesStory(rest, id)
	}
}

// lookSpawnRows is the last few dispatches of a sprint that name a story.
func lookSpawnRows(rows []record.SpawnRow, sprint, id string) (hits []record.SpawnRow) {
	n, ok := lookNumber(sprint)
	for _, r := range rows {
		if ok && r.Sprint != nil && *r.Sprint == int64(n) && (lookNamesStory(r.Name, id) || lookNamesStory(r.Shard, id)) {
			hits = append(hits, r)
		}
	}
	return lookTail(hits, 5)
}
