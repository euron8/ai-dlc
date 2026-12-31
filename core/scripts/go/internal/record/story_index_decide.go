package record

import (
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
)

// StoryIndex is the index a story file's base name gives: the leading run of all-digit components after `story-`,
// ended by `-` or `.md`. "" for a name with no such run.
func StoryIndex(name string) string {
	m := sprintSetIndexRE.FindStringSubmatch(name)
	if m == nil {
		return ""
	}
	return m[1]
}

// StoryDotted is an index of several components written with dots, "" for an index of one number: a bare number
// is no name of a story.
func StoryDotted(index string) string {
	if !strings.Contains(index, "-") {
		return ""
	}
	return strings.ReplaceAll(index, "-", ".")
}

var storyLetteredRE = regexp.MustCompile(`^story-([0-9]+[a-z]?(?:-[0-9]+[a-z]?)*)(?:-.*)?\.md$`)

// StoryIndexLettered is StoryIndex that keeps a component with one letter behind its digits, so that story 4-2a
// is not story 4. A gate 3 knows a story by it.
func StoryIndexLettered(name string) string {
	m := storyLetteredRE.FindStringSubmatch(name)
	if m == nil {
		return ""
	}
	return m[1]
}

// StoryKey is a story index as two are compared: a dot and a hyphen are one. The word itself is kept and
// printed as it was asked for, for the plans are filed under it.
func StoryKey(index string) string { return strings.ReplaceAll(index, ".", "-") }
